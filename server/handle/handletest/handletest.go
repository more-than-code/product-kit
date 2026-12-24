// Package handletest has Run, the contract every product's handle.Store must pass, RunVerified, the
// further one for a handle.VerifyStore, and an in-memory store. Import it from tests only.
package handletest

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/handle"
	"github.com/more-than-code/product-kit/server/token"
)

// Harness is how the suite reaches the product's store and its organizations. The suite uses names of
// its own on each run, so the database need not be empty.
type Harness struct {
	Store handle.Store
	// Person returns a person who exists in the store's database, a different one on each call.
	Person func(t *testing.T) string
	// NewOrg is the product's own code that makes an organization the person owns, with its name in the
	// same transaction, or without a name for "". It makes nothing and returns handle.ErrUnavailable
	// when the name is taken.
	NewOrg func(ctx context.Context, personID, name string) (orgID string, err error)
	// DeleteOrg deletes an organization as the product does.
	DeleteOrg func(ctx context.Context, orgID string) error
	// Age moves the times the organization's names were taken back by d.
	Age func(ctx context.Context, orgID string, d time.Duration) error

	// The rest is for RunVerified only.

	// Current reads the organization's current name and its proof as the product's pages do: "" for no
	// name, a zero Proof for none.
	Current func(ctx context.Context, orgID string) (name string, p handle.Proof, err error)
	// AgeNotice moves the day the name's takeover is due back by d.
	AgeNotice func(ctx context.Context, name string, d time.Duration) error
}

const day = 24 * time.Hour

type suite struct {
	Harness
	t   *testing.T
	ctx context.Context
}

// Run checks a Store against the rules handle.Store states.
func Run(t *testing.T, h Harness) {
	run := func(name string, f func(*suite)) { h.run(t, name, f) }
	run("a name is one organization's", (*suite).taken)
	run("owner only", (*suite).ownerOnly)
	run("one rename in the interval", (*suite).interval)
	run("first name is not a rename", (*suite).firstName)
	run("old names are kept", (*suite).kept)
	run("a deleted organization's names stay taken", (*suite).deleted)
	run("a refusal changes nothing", (*suite).refused)
	run("Hold", (*suite).hold)
	run("two people make organizations with one name", (*suite).createRace)
	run("two organizations rename to one name", (*suite).renameRace)
	run("one organization renamed twice at once", (*suite).doubleRename)
}

func (h Harness) run(t *testing.T, name string, f func(*suite)) {
	t.Run(name, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		f(&suite{Harness: h, t: t, ctx: ctx})
	})
}

// fresh is a name nobody has.
func fresh() string { return "t-" + token.HashHex(token.New(""))[:20] }

func (s *suite) org(name string) (person, org string) {
	s.t.Helper()
	person = s.Person(s.t)
	return person, s.orgOf(person, name)
}

func (s *suite) orgOf(person, name string) string {
	s.t.Helper()
	org, err := s.NewOrg(s.ctx, person, name)
	if err != nil || org == "" {
		s.t.Fatalf("NewOrg(%q) = %q, %v", name, org, err)
	}
	return org
}

func (s *suite) look(person, org, name string, want handle.State) {
	s.t.Helper()
	if got, err := s.Store.Look(s.ctx, person, org, name); err != nil || got != want {
		s.t.Errorf("Look(org %q, %q) = %v, %v, want %v", org, name, got, err, want)
	}
}

func (s *suite) rename(person, org, name string) {
	s.t.Helper()
	if err := s.Store.Rename(s.ctx, person, org, name); err != nil {
		s.t.Fatalf("Rename to %q: %v", name, err)
	}
}

func (s *suite) refuse(person, org, name string, want error) {
	s.t.Helper()
	if err := s.Store.Rename(s.ctx, person, org, name); !errors.Is(err, want) {
		s.t.Errorf("Rename to %q = %v, want %v", name, err, want)
	}
}

// tooSoon checks that Look and Rename both refuse name until about 30 days after now.
func (s *suite) tooSoon(person, org, name string) {
	s.t.Helper()
	_, lookErr := s.Store.Look(s.ctx, person, org, name)
	for what, err := range map[string]error{"Look": lookErr, "Rename": s.Store.Rename(s.ctx, person, org, name)} {
		var soon *handle.TooSoon
		if !errors.As(err, &soon) {
			s.t.Errorf("%s %q = %v, want *TooSoon", what, name, err)
		} else if left := time.Until(soon.After); left < handle.RenameInterval-time.Hour || left > handle.RenameInterval+time.Hour {
			s.t.Errorf("%s %q: next rename in %v, want about %v", what, name, left, handle.RenameInterval)
		}
	}
}

func (s *suite) age(org string, d time.Duration) {
	s.t.Helper()
	if err := s.Age(s.ctx, org, d); err != nil {
		s.t.Fatalf("Age: %v", err)
	}
}

func (s *suite) taken() {
	name := fresh()
	person := s.Person(s.t)
	s.look(person, "", name, handle.Free)
	org := s.orgOf(person, name)
	s.look(person, "", name, handle.Held) // also for the same person's next organization
	s.look(person, org, name, handle.Own)
	other, otherOrg := s.org(fresh())
	s.look(other, "", name, handle.Held)
	s.look(other, otherOrg, name, handle.Held)
	s.look(other, otherOrg, fresh(), handle.Free)
	s.refuse(other, otherOrg, name, handle.ErrUnavailable)
	if _, err := s.NewOrg(s.ctx, other, name); !errors.Is(err, handle.ErrUnavailable) {
		s.t.Errorf("NewOrg with a taken name = %v, want ErrUnavailable", err)
	}
}

func (s *suite) ownerOnly() {
	name := fresh()
	person, org := s.org(name)
	stranger, gone := s.org(fresh())
	if err := s.DeleteOrg(s.ctx, gone); err != nil {
		s.t.Fatalf("DeleteOrg: %v", err)
	}
	for _, c := range []struct{ person, org, name string }{{stranger, org, fresh()}, {stranger, org, name}, {stranger, gone, fresh()}} {
		if _, err := s.Store.Look(s.ctx, c.person, c.org, c.name); !errors.Is(err, handle.ErrNotOwner) {
			s.t.Errorf("Look by someone who does not own it = %v, want ErrNotOwner", err)
		}
		s.refuse(c.person, c.org, c.name, handle.ErrNotOwner)
	}
	s.look(person, org, name, handle.Own)
}

func (s *suite) interval() {
	first, second := fresh(), fresh()
	person, org := s.org(first)
	s.rename(person, org, first) // the current name: no change, and not a rename
	s.rename(person, org, second)
	s.tooSoon(person, org, fresh())
	s.tooSoon(person, org, first) // going back is a rename too
	s.look(person, org, second, handle.Own)
	s.rename(person, org, second)

	s.age(org, handle.RenameInterval-day)
	if err := s.Store.Rename(s.ctx, person, org, first); err == nil {
		s.t.Error("renamed a day before the interval was over")
	}
	s.age(org, 2*day)
	s.look(person, org, first, handle.Own)
	s.rename(person, org, first)
	s.tooSoon(person, org, second) // and the interval starts again
}

func (s *suite) firstName() {
	first, second := fresh(), fresh()
	person, org := s.org("")
	s.look(person, org, first, handle.Free)
	s.rename(person, org, first)
	s.look(person, org, first, handle.Own)
	s.rename(person, org, second) // no wait after the first name
	s.tooSoon(person, org, fresh())
}

func (s *suite) kept() {
	old, now := fresh(), fresh()
	person, org := s.org(old)
	s.rename(person, org, now)
	s.age(org, 400*day)
	s.look(person, org, old, handle.Own)
	s.look(person, "", old, handle.Held) // not even for the same person's other organization
	second := s.orgOf(person, fresh())
	s.refuse(person, second, old, handle.ErrUnavailable)
	if _, err := s.NewOrg(s.ctx, s.Person(s.t), old); !errors.Is(err, handle.ErrUnavailable) {
		s.t.Errorf("NewOrg with an old name = %v, want ErrUnavailable", err)
	}
}

func (s *suite) deleted() {
	old, now := fresh(), fresh()
	person, org := s.org(old)
	s.rename(person, org, now)
	if err := s.DeleteOrg(s.ctx, org); err != nil {
		s.t.Fatalf("DeleteOrg: %v", err)
	}
	next := s.orgOf(person, fresh())
	for _, name := range []string{old, now} {
		s.look(person, "", name, handle.Held)
		s.refuse(person, next, name, handle.ErrUnavailable)
	}
}

func (s *suite) refused() {
	theirs := fresh()
	s.org(theirs)
	first := fresh()
	person, org := s.org(first)
	s.refuse(person, org, theirs, handle.ErrUnavailable)
	s.look(person, org, first, handle.Own)
	s.rename(person, org, fresh()) // the refused one did not start the interval
	free := fresh()
	s.tooSoon(person, org, free)
	s.look(person, "", free, handle.Free)
}

func (s *suite) hold() {
	held, mine := fresh(), fresh()
	person, org := s.org(mine)
	for _, name := range []string{held, held, mine} {
		if err := s.Store.Hold(s.ctx, name); err != nil {
			s.t.Fatalf("Hold(%q): %v", name, err)
		}
	}
	s.look(person, "", held, handle.Held)
	s.refuse(person, org, held, handle.ErrUnavailable)
	if _, err := s.NewOrg(s.ctx, person, held); !errors.Is(err, handle.ErrUnavailable) {
		s.t.Errorf("NewOrg with a held name = %v, want ErrUnavailable", err)
	}
	s.look(person, org, mine, handle.Own)
	s.rename(person, org, fresh()) // Hold was not a rename
}

// both runs f twice at once and returns the two errors.
func both(f func(i int) error) [2]error {
	var errs [2]error
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { errs[i] = f(i) })
	}
	wg.Wait()
	return errs
}

// oneWins checks that one of the two got through and the other was refused as lost says.
func (s *suite) oneWins(errs [2]error, lost func(error) bool) {
	s.t.Helper()
	if (errs[0] == nil) == (errs[1] == nil) || !lost(errors.Join(errs[:]...)) {
		s.t.Errorf("at once: %v and %v, want one to win and the other refused", errs[0], errs[1])
	}
}

func unavailable(err error) bool { return errors.Is(err, handle.ErrUnavailable) }

func (s *suite) createRace() {
	people := [2]string{s.Person(s.t), s.Person(s.t)}
	for range 5 {
		name := fresh()
		s.oneWins(both(func(i int) error {
			_, err := s.NewOrg(s.ctx, people[i], name)
			return err
		}), unavailable)
	}
}

func (s *suite) renameRace() {
	for range 5 {
		var people, orgs [2]string
		for i := range orgs {
			people[i], orgs[i] = s.org(fresh())
		}
		name := fresh()
		s.oneWins(both(func(i int) error { return s.Store.Rename(s.ctx, people[i], orgs[i], name) }), unavailable)
	}
}

func (s *suite) doubleRename() {
	for range 5 {
		person, org := s.org(fresh())
		names := [2]string{fresh(), fresh()}
		errs := both(func(i int) error { return s.Store.Rename(s.ctx, person, org, names[i]) })
		s.oneWins(errs, func(err error) bool {
			var soon *handle.TooSoon
			return errors.As(err, &soon)
		})
		for i, err := range errs {
			if err != nil {
				s.look(person, "", names[i], handle.Free)
			}
		}
	}
}
