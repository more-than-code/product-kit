// Package orgtest has Run, the contract every product's org.Store must pass, and an in-memory Store.
// Import it from tests only.
package orgtest

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/handle"
	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/role"
	"github.com/more-than-code/product-kit/server/token"
)

// Harness is how the suite reaches the product's store. The suite uses people and names of its own on
// each run, so the database need not be empty.
type Harness struct {
	Store org.Store
	// Names is the product's handle.Store over the same tables.
	Names handle.Store
	// Person returns a person who exists in the store's database and has no account yet, a different
	// one on each call.
	Person func(t *testing.T) string
	// Join makes the person a member with the role, as an accepted invitation does: it asks org.Facts.Join
	// and returns its error. For the role owner it may write the row directly after that.
	Join func(ctx context.Context, orgID, personID, role string) error
	// Before writes the membership row directly, also into an account: people who came in before accounts
	// refused them. nil for a product that never let anybody into an account.
	Before func(ctx context.Context, orgID, personID, role string) error
	// Role reads the person's role in the organization, "" for none.
	Role func(ctx context.Context, orgID, personID string) (string, error)
}

type suite struct {
	Harness
	t   *testing.T
	ctx context.Context
}

// Run checks a Store against the rules org.Store states.
func Run(t *testing.T, h Harness) {
	run := func(name string, f func(*suite)) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			f(&suite{Harness: h, t: t, ctx: ctx})
		})
	}
	run("one account a person", (*suite).account)
	run("an account without a name", (*suite).nameless)
	run("an account is its person's alone", (*suite).accountAlone)
	if h.Before != nil {
		run("people in an account from before", (*suite).accountBefore)
	}
	run("create", (*suite).create)
	run("the limit on owned organizations", (*suite).limit)
	run("set a role", (*suite).setRole)
	run("remove", (*suite).remove)
	run("the last owner stays", (*suite).lastOwner)
	run("two sign-ups of one person at once", (*suite).accountRace)
	run("two people make organizations with one name", (*suite).createRace)
	run("two at once at the limit", (*suite).limitRace)
	run("two owners demote or remove each other", (*suite).ownerRace)
}

// fresh is a name nobody has.
func fresh() string { return "t-" + token.HashHex(token.New(""))[:20] }

func (s *suite) must(id string, err error) string {
	s.t.Helper()
	if err != nil || id == "" {
		s.t.Fatalf("got %q, %v, want an organization", id, err)
	}
	return id
}

func (s *suite) want(what string, err, want error) {
	s.t.Helper()
	if !errors.Is(err, want) {
		s.t.Errorf("%s = %v, want %v", what, err, want)
	}
}

func (s *suite) role(orgID, person, want string) {
	s.t.Helper()
	if got, err := s.Role(s.ctx, orgID, person); err != nil || got != want {
		s.t.Errorf("role = %q, %v, want %q", got, err, want)
	}
}

func (s *suite) join(orgID, newRole string) string {
	s.t.Helper()
	person := s.Person(s.t)
	if err := s.Join(s.ctx, orgID, person, newRole); err != nil {
		s.t.Fatalf("Join as %s: %v", newRole, err)
	}
	return person
}

// org makes an organization and returns it with its owner.
func (s *suite) org() (orgID, owner string) {
	s.t.Helper()
	owner = s.Person(s.t)
	return s.must(s.Store.Create(s.ctx, owner, fresh())), owner
}

func (s *suite) name(orgID, person, name string, want handle.State) {
	s.t.Helper()
	if got, err := s.Names.Look(s.ctx, person, orgID, name); err != nil || got != want {
		s.t.Errorf("name %q = %v, %v, want %v", name, got, err, want)
	}
}

func (s *suite) account() {
	person, name := s.Person(s.t), fresh()
	id := s.must(s.Store.Account(s.ctx, person, name))
	s.role(id, person, role.Owner)
	s.name(id, person, name, handle.Own)
	unused := fresh()
	for _, next := range []string{name, unused, ""} { // the account they have, whatever is asked
		if again := s.must(s.Store.Account(s.ctx, person, next)); again != id {
			s.t.Errorf("a second account %q beside %q", again, id)
		}
	}
	s.name("", person, unused, handle.Free)
	other := s.Person(s.t)
	_, err := s.Store.Account(s.ctx, other, name)
	s.want("an account with a taken name", err, handle.ErrUnavailable)
	if got := s.must(s.Store.Account(s.ctx, other, "")); got == id {
		s.t.Error("two people share an account")
	}
	// An organization the person made or joined is not their account.
	third := s.Person(s.t)
	made := s.must(s.Store.Create(s.ctx, third, fresh()))
	if s.must(s.Store.Account(s.ctx, third, "")) == made {
		s.t.Error("an organization the person made became their account")
	}
}

func (s *suite) nameless() {
	person, name := s.Person(s.t), fresh()
	id := s.must(s.Store.Account(s.ctx, person, ""))
	if err := s.Names.Rename(s.ctx, person, id, name); err != nil {
		s.t.Fatalf("the first name: %v", err)
	}
	s.name(id, person, name, handle.Own)
}

func (s *suite) accountAlone() {
	person, other := s.Person(s.t), s.Person(s.t)
	id := s.must(s.Store.Account(s.ctx, person, ""))
	for _, r := range []string{role.Owner, role.Admin, role.Member} {
		s.want("somebody joins as "+r, s.Join(s.ctx, id, other, r), org.ErrPersonal)
		s.role(id, other, "")
	}
	s.want("the person steps down", s.Store.SetRole(s.ctx, person, id, person, role.Admin), org.ErrPersonal)
	s.want("the person leaves", s.Store.Remove(s.ctx, person, id, person), org.ErrPersonal)
	s.role(id, person, role.Owner)
}

// accountBefore: they can go, and can't take the account over.
func (s *suite) accountBefore() {
	person := s.Person(s.t)
	id := s.must(s.Store.Account(s.ctx, person, ""))
	before := map[string]string{}
	for _, r := range []string{role.Owner, role.Admin, role.Member} {
		before[r] = s.Person(s.t)
		if err := s.Before(s.ctx, id, before[r], r); err != nil {
			s.t.Fatal(err)
		}
	}
	for _, actor := range []string{person, before[role.Owner]} {
		s.want("a member goes up", s.Store.SetRole(s.ctx, actor, id, before[role.Member], role.Admin), org.ErrPersonal)
	}
	s.want("a second owner lowers the person", s.Store.SetRole(s.ctx, before[role.Owner], id, person, role.Member), org.ErrPersonal)
	s.want("a second owner removes the person", s.Store.Remove(s.ctx, before[role.Owner], id, person), org.ErrPersonal)
	s.want("the person leaves", s.Store.Remove(s.ctx, person, id, person), org.ErrPersonal)
	s.role(id, person, role.Owner)
	s.role(id, before[role.Member], role.Member)
	s.want("a member leaves", s.Store.Remove(s.ctx, before[role.Member], id, before[role.Member]), nil)
	for _, r := range []string{role.Admin, role.Owner} {
		s.want("the person removes the "+r, s.Store.Remove(s.ctx, person, id, before[r]), nil)
		s.role(id, before[r], "")
	}
	s.role(id, person, role.Owner)
}

func (s *suite) create() {
	person, name := s.Person(s.t), fresh()
	id := s.must(s.Store.Create(s.ctx, person, name))
	s.role(id, person, role.Owner)
	s.name(id, person, name, handle.Own)
	_, err := s.Store.Create(s.ctx, s.Person(s.t), name)
	s.want("a taken name", err, handle.ErrUnavailable)
}

func (s *suite) limit() {
	person := s.Person(s.t)
	s.must(s.Store.Account(s.ctx, person, "")) // counts too
	for range org.MaxOwned - 1 {
		s.must(s.Store.Create(s.ctx, person, fresh()))
	}
	name := fresh()
	_, err := s.Store.Create(s.ctx, person, name)
	s.want("one more than the limit", err, org.ErrLimit)
	s.name("", person, name, handle.Free)
	// Only owned organizations count.
	other, _ := s.org()
	busy := s.join(other, role.Admin)
	s.must(s.Store.Create(s.ctx, busy, fresh()))
}

func (s *suite) setRole() {
	id, owner := s.org()
	admin, member, stranger := s.join(id, role.Admin), s.join(id, role.Member), s.Person(s.t)
	for _, actor := range []string{admin, member, stranger} {
		s.want("a role from someone who is no owner", s.Store.SetRole(s.ctx, actor, id, member, role.Admin), org.ErrForbidden)
		s.want("a role for oneself", s.Store.SetRole(s.ctx, actor, id, actor, role.Owner), org.ErrForbidden)
	}
	s.want("a role for a stranger", s.Store.SetRole(s.ctx, owner, id, stranger, role.Admin), org.ErrNotMember)
	s.want("an unknown role", s.Store.SetRole(s.ctx, owner, id, member, "boss"), org.ErrInvalidRole)
	s.role(id, stranger, "")
	s.role(id, member, role.Member)
	for _, next := range []string{role.Admin, role.Admin, role.Owner, role.Member} {
		s.want("a role from the owner", s.Store.SetRole(s.ctx, owner, id, member, next), nil)
		s.role(id, member, next)
	}
	// An owner elsewhere is nobody here.
	_, elsewhere := s.org()
	s.want("another organization's owner", s.Store.SetRole(s.ctx, elsewhere, id, member, role.Admin), org.ErrForbidden)
}

func (s *suite) remove() {
	id, owner := s.org()
	admin, admin2 := s.join(id, role.Admin), s.join(id, role.Admin)
	member, member2, stranger := s.join(id, role.Member), s.join(id, role.Member), s.Person(s.t)
	for _, c := range []struct {
		what, actor, target string
		err                 error
	}{
		{"a stranger removes a member", stranger, member, org.ErrForbidden},
		{"a stranger leaves", stranger, stranger, org.ErrForbidden},
		{"a member removes a member", member, member2, org.ErrForbidden},
		{"an admin removes an admin", admin, admin2, org.ErrForbidden},
		{"an admin removes the owner", admin, owner, org.ErrForbidden},
		{"the owner removes a stranger", owner, stranger, org.ErrNotMember},
	} {
		s.want(c.what, s.Store.Remove(s.ctx, c.actor, id, c.target), c.err)
	}
	s.role(id, member2, role.Member)
	s.role(id, admin2, role.Admin)
	s.role(id, owner, role.Owner)
	for _, c := range []struct{ what, actor, target string }{
		{"an admin removes a member", admin, member}, {"a member leaves", member2, member2},
		{"the owner removes an admin", owner, admin}, {"an admin leaves", admin2, admin2},
	} {
		s.want(c.what, s.Store.Remove(s.ctx, c.actor, id, c.target), nil)
		s.role(id, c.target, "")
	}
}

func (s *suite) lastOwner() {
	id, owner := s.org()
	s.join(id, role.Admin)
	s.want("the last owner leaves", s.Store.Remove(s.ctx, owner, id, owner), org.ErrLastOwner)
	s.want("the last owner steps down", s.Store.SetRole(s.ctx, owner, id, owner, role.Admin), org.ErrLastOwner)
	s.role(id, owner, role.Owner)
	second := s.join(id, role.Owner)
	s.want("one of two owners leaves", s.Store.Remove(s.ctx, owner, id, owner), nil)
	s.want("then the other leaves", s.Store.Remove(s.ctx, second, id, second), org.ErrLastOwner)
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

func (s *suite) accountRace() {
	for range 5 {
		person := s.Person(s.t)
		var ids [2]string
		errs := both(func(i int) (err error) {
			ids[i], err = s.Store.Account(s.ctx, person, "")
			return err
		})
		if errs[0] != nil || errs[1] != nil || ids[0] == "" || ids[0] != ids[1] {
			s.t.Errorf("two sign-ups made %q, %v and %q, %v, want one account", ids[0], errs[0], ids[1], errs[1])
		}
	}
}

func (s *suite) createRace() {
	people := [2]string{s.Person(s.t), s.Person(s.t)}
	for range 5 {
		name := fresh()
		errs := both(func(i int) error {
			_, err := s.Store.Create(s.ctx, people[i], name)
			return err
		})
		if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs[:]...), handle.ErrUnavailable) {
			s.t.Errorf("at once: %v and %v, want one to win and the other refused", errs[0], errs[1])
		}
	}
}

func (s *suite) limitRace() {
	person := s.Person(s.t)
	for range org.MaxOwned - 1 {
		s.must(s.Store.Create(s.ctx, person, fresh()))
	}
	errs := both(func(int) error {
		_, err := s.Store.Create(s.ctx, person, fresh())
		return err
	})
	if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs[:]...), org.ErrLimit) {
		s.t.Errorf("the last two at once: %v and %v, want one made and the other refused", errs[0], errs[1])
	}
}

func (s *suite) ownerRace() {
	for round := range 10 {
		id, first := s.org()
		owners := [2]string{first, s.join(id, role.Owner)}
		errs := both(func(i int) error {
			if round%2 == 0 {
				return s.Store.Remove(s.ctx, owners[i], id, owners[1-i])
			}
			return s.Store.SetRole(s.ctx, owners[i], id, owners[1-i], role.Member)
		})
		if (errs[0] == nil) == (errs[1] == nil) {
			s.t.Errorf("at once: %v and %v, want exactly one to win", errs[0], errs[1])
		}
		left := 0
		for _, owner := range owners {
			got, err := s.Role(s.ctx, id, owner)
			if err != nil {
				s.t.Fatal(err)
			}
			if got == role.Owner {
				left++
			}
		}
		if left != 1 {
			s.t.Fatalf("%d owners left, want 1", left)
		}
	}
}
