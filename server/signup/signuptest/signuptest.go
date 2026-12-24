// Package signuptest has Run, the contract a product's sign-in must pass to keep the rule of package
// signup, and an in-memory product. Import it from tests only.
package signuptest

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/signup"
	"github.com/more-than-code/product-kit/server/token"
)

// Harness is how the suite reaches the product. An identity is whatever the product's sign-in proves,
// written as text. The database need not be empty, but nothing else may sign up in it meanwhile.
type Harness struct {
	// SetRule stores the rule, as an operator does.
	SetRule func(ctx context.Context, r signup.Rule) error
	// Identity returns one the product has never seen, a different one on each call.
	Identity func(t *testing.T) string
	// Invite invites the person with the identity, in one of the product's ways.
	Invite func(ctx context.Context, identity string) error
	// SignIn is the product's own sign-in, after the provider's handshake. It returns the person's id,
	// or the refusal of package signup.
	SignIn func(ctx context.Context, identity string) (personID string, err error)
	// Accounts is how many accounts the product has in all.
	Accounts func(ctx context.Context) (int, error)
	// Today is how many of them were made today, in UTC.
	Today func(ctx context.Context) (int, error)
	// Yesterday moves the time an account was made to a second before today, in UTC.
	Yesterday func(ctx context.Context, personID string) error
}

// Run checks a product's sign-in.
func Run(t *testing.T, h Harness) {
	run := func(name string, f func(*suite)) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			f(&suite{Harness: h, t: t, ctx: ctx})
		})
	}
	run("invited", (*suite).invited)
	run("open", (*suite).open)
	run("closed", (*suite).closed)
	run("people with an account always get in", (*suite).known)
	run("the cap counts today", (*suite).perDay)
	run("the last places at once", (*suite).lastPlaces)
	run("one person twice at once", (*suite).twice)
}

type suite struct {
	Harness
	t   *testing.T
	ctx context.Context
}

func (s *suite) must(what string, err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatalf("%s: %v", what, err)
	}
}

func (s *suite) rule(mode signup.Mode, perDay int) {
	s.t.Helper()
	s.must("SetRule", s.SetRule(s.ctx, signup.Rule{Mode: mode, PerDay: perDay}))
}

func (s *suite) count(f func(context.Context) (int, error)) int {
	s.t.Helper()
	n, err := f(s.ctx)
	s.must("count", err)
	return n
}

func (s *suite) in(identity string) (personID string) {
	s.t.Helper()
	id, err := s.SignIn(s.ctx, identity)
	if err != nil || id == "" {
		s.t.Fatalf("SignIn = %q, %v", id, err)
	}
	return id
}

// refused also checks that no account was made.
func (s *suite) refused(identity string, want error) {
	s.t.Helper()
	before := s.count(s.Accounts)
	if id, err := s.SignIn(s.ctx, identity); !errors.Is(err, want) || id != "" {
		s.t.Errorf("SignIn = %q, %v, want %v", id, err, want)
	}
	if n := s.count(s.Accounts); n != before {
		s.t.Errorf("a refused sign-in left %d accounts, want %d", n, before)
	}
}

func (s *suite) invited() {
	s.rule(signup.Invited, 0)
	guest, stranger := s.Identity(s.t), s.Identity(s.t)
	s.refused(guest, signup.ErrInviteOnly)
	s.must("Invite", s.Invite(s.ctx, guest))
	s.in(guest)
	s.refused(stranger, signup.ErrInviteOnly)
}

func (s *suite) open() {
	who := s.Identity(s.t)
	s.rule(signup.Invited, 0)
	s.refused(who, signup.ErrInviteOnly)
	s.rule(signup.Open, 0) // holds from the next sign-up
	before := s.count(s.Accounts)
	first := s.in(who)
	if again := s.in(who); again != first {
		s.t.Errorf("the second sign-in is another person: %q, then %q", first, again)
	}
	if other := s.in(s.Identity(s.t)); other == first {
		s.t.Error("two identities are one person")
	}
	if n := s.count(s.Accounts); n != before+2 {
		s.t.Errorf("%d new accounts, want 2", n-before)
	}
}

func (s *suite) closed() {
	s.rule(signup.Closed, 0)
	guest := s.Identity(s.t)
	s.must("Invite", s.Invite(s.ctx, guest))
	s.refused(guest, signup.ErrClosed)
	s.refused(s.Identity(s.t), signup.ErrClosed)
}

func (s *suite) known() {
	s.rule(signup.Open, 0)
	who := s.Identity(s.t)
	id := s.in(who)
	for _, r := range []signup.Rule{{Mode: signup.Invited}, {Mode: signup.Closed}, {Mode: signup.Open, PerDay: 1}} {
		s.rule(r.Mode, r.PerDay)
		if again := s.in(who); again != id {
			s.t.Errorf("mode %s: signed in as %q, want %q", r.Mode, again, id)
		}
	}
}

func (s *suite) perDay() {
	s.rule(signup.Open, s.count(s.Today)+2)
	first := s.in(s.Identity(s.t))
	s.in(s.Identity(s.t))
	guest := s.Identity(s.t)
	s.must("Invite", s.Invite(s.ctx, guest))
	s.refused(guest, signup.ErrFull)
	s.refused(s.Identity(s.t), signup.ErrFull)
	s.must("Yesterday", s.Yesterday(s.ctx, first))
	s.in(guest) // yesterday's account holds no place today
	s.refused(s.Identity(s.t), signup.ErrFull)
}

func (s *suite) lastPlaces() {
	const places, people = 3, 12
	s.rule(signup.Open, s.count(s.Today)+places)
	before := s.count(s.Accounts)
	errs := make([]error, people)
	var wg sync.WaitGroup
	for i := range errs {
		who := s.Identity(s.t)
		wg.Go(func() { _, errs[i] = s.SignIn(s.ctx, who) })
	}
	wg.Wait()
	in := 0
	for _, err := range errs {
		if err == nil {
			in++
		} else if !errors.Is(err, signup.ErrFull) {
			s.t.Errorf("SignIn = %v, want nil or ErrFull", err)
		}
	}
	if n := s.count(s.Accounts); in != places || n != before+places {
		s.t.Errorf("%d got in and %d accounts were made, want %d", in, n-before, places)
	}
}

func (s *suite) twice() {
	s.rule(signup.Open, s.count(s.Today)+1) // the first request takes the last place; the other is that person
	before := s.count(s.Accounts)
	who := s.Identity(s.t)
	ids, errs := make([]string, 6), make([]error, 6)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() { ids[i], errs[i] = s.SignIn(s.ctx, who) })
	}
	wg.Wait()
	for i := range ids {
		if errs[i] != nil || ids[i] != ids[0] {
			s.t.Errorf("SignIn = %q, %v, want %q", ids[i], errs[i], ids[0])
		}
	}
	if n := s.count(s.Accounts); n != before+1 {
		s.t.Errorf("%d accounts for one person", n-before)
	}
}

// Mem is an in-memory product with a sign-in, for tests. The zero value has no rule yet, and lets
// nobody in.
type Mem struct {
	mu       sync.Mutex
	rule     signup.Rule
	invited  map[string]bool
	accounts map[string]*account // by identity
}

type account struct {
	id   string
	made time.Time
}

// Harness is m for Run.
func (m *Mem) Harness() Harness {
	return Harness{
		SetRule: m.SetRule, Invite: m.Invite, SignIn: m.SignIn,
		Identity: func(*testing.T) string { return token.New("github:") },
		Accounts: func(context.Context) (int, error) { m.mu.Lock(); defer m.mu.Unlock(); return len(m.accounts), nil },
		Today: func(context.Context) (int, error) {
			m.mu.Lock()
			defer m.mu.Unlock()
			return m.since(signup.Day(time.Now())), nil
		},
		Yesterday: func(_ context.Context, personID string) error {
			m.mu.Lock()
			defer m.mu.Unlock()
			for _, a := range m.accounts {
				if a.id == personID {
					a.made = signup.Day(time.Now()).Add(-time.Second)
				}
			}
			return nil
		},
	}
}

// SetRule stores a rule that Validates.
func (m *Mem) SetRule(_ context.Context, r signup.Rule) error {
	if err := r.Validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rule = r
	return nil
}

// Invite invites the person with the identity.
func (m *Mem) Invite(_ context.Context, identity string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.invited == nil {
		m.invited = map[string]bool{}
	}
	m.invited[identity] = true
	return nil
}

// SignIn returns the id of the person with the identity, making the account if the rule lets it.
func (m *Mem) SignIn(_ context.Context, identity string) (personID string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if a := m.accounts[identity]; a != nil {
		return a.id, nil
	}
	if err := (signup.Facts{Rule: m.rule, Invited: m.invited[identity], Today: m.since(signup.Day(now))}).Check(); err != nil {
		return "", err
	}
	if m.accounts == nil {
		m.accounts = map[string]*account{}
	}
	a := &account{token.New("usr_"), now}
	m.accounts[identity] = a
	return a.id, nil
}

func (m *Mem) since(day time.Time) (n int) {
	for _, a := range m.accounts {
		if !a.made.Before(day) {
			n++
		}
	}
	return n
}
