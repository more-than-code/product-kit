// Package ownertest has Run, the contract every product's owner.Lookup and accounts table must pass,
// and an in-memory product. Import it from tests only.
package ownertest

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/owner"
	"github.com/more-than-code/product-kit/server/token"
)

// Harness is how the suite reaches the product's accounts. Its database is one for tests, with the
// product's real migrations: the suite takes the ownership from whoever has it.
type Harness struct {
	Lookup owner.Lookup
	// Account makes an account as a sign-up does, a different one on each call, and returns its id.
	Account func(t *testing.T) string
	// NoAccount is an id of the product's form that nobody has.
	NoAccount string
	// Set is the statement that is run by hand and nothing around it:
	//	UPDATE users SET is_owner = true WHERE id = $1
	// It takes the ownership from nobody, so a second owner is an error of the database.
	Set func(ctx context.Context, accountID string) error
	// Clear leaves the product with no owner:
	//	UPDATE users SET is_owner = false WHERE is_owner
	Clear func(ctx context.Context) error
}

// Run checks that a new account is never the owner, that Lookup finds the owner and nobody else, and
// that the database refuses a second one.
func Run(t *testing.T, h Harness) {
	run := func(name string, f func(*suite)) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			s := &suite{Harness: h, t: t, ctx: ctx}
			s.clear()
			t.Cleanup(func() {
				if err := h.Clear(context.Background()); err != nil {
					t.Errorf("Clear: %v", err)
				}
			})
			f(s)
		})
	}
	run("signing up does not make an owner", func(s *suite) {
		for range 3 { // not even the first account of a product with no owner
			s.owner(s.Account(s.t), false)
		}
	})
	run("only the owner passes", func(s *suite) {
		alex, mira := s.Account(s.t), s.Account(s.t)
		s.set(alex)
		s.owner(alex, true)
		s.owner(mira, false)
		s.owner(s.Account(s.t), false) // who signs up afterwards
		s.set(alex)                    // and again changes nothing
		s.owner(alex, true)
	})
	run("the database refuses a second owner", func(s *suite) {
		alex, mira := s.Account(s.t), s.Account(s.t)
		s.set(alex)
		if err := s.Set(s.ctx, mira); err == nil {
			s.t.Error("the database took a second owner: it needs a unique index over the rows where is_owner is true")
		}
		s.owner(alex, true)
		s.owner(mira, false)
	})
	run("several at once make one owner", (*suite).race)
	run("the ownership moves", func(s *suite) {
		alex, mira := s.Account(s.t), s.Account(s.t)
		s.set(alex)
		s.clear()
		s.owner(alex, false)
		s.set(mira)
		s.owner(alex, false)
		s.owner(mira, true)
	})
	run("an account that does not exist", func(s *suite) {
		s.owner(s.NoAccount, false)
		s.set(s.Account(s.t))
		s.owner(s.NoAccount, false)
	})
}

type suite struct {
	Harness
	t   *testing.T
	ctx context.Context
}

func (s *suite) clear() {
	s.t.Helper()
	if err := s.Clear(s.ctx); err != nil {
		s.t.Fatalf("Clear: %v", err)
	}
}

func (s *suite) set(account string) {
	s.t.Helper()
	if err := s.Set(s.ctx, account); err != nil {
		s.t.Fatalf("Set: %v", err)
	}
}

func (s *suite) owner(account string, want bool) {
	s.t.Helper()
	if got, err := s.Lookup.Is(s.ctx, account); err != nil || got != want {
		s.t.Errorf("Is = %v, %v, want %v", got, err, want)
	}
}

// race: a rule that reads first and writes afterwards lets two through.
func (s *suite) race() {
	for range 10 {
		s.clear()
		accounts := make([]string, 4)
		for i := range accounts {
			accounts[i] = s.Account(s.t)
		}
		var wg sync.WaitGroup
		for _, a := range accounts {
			wg.Go(func() { _ = s.Set(s.ctx, a) }) // all but one are refused
		}
		wg.Wait()
		owners := 0
		for _, a := range accounts {
			is, err := s.Lookup.Is(s.ctx, a)
			if err != nil {
				s.t.Fatalf("Is: %v", err)
			}
			if is {
				owners++
			}
		}
		if owners != 1 {
			s.t.Fatalf("%d owners after four statements at once, want 1", owners)
		}
	}
}

// Mem is an in-memory product with accounts, for tests. The zero value is ready.
type Mem struct {
	mu       sync.Mutex
	accounts map[string]bool // by id; true is the owner
}

// NewAccount makes an account that is not the owner.
func (m *Mem) NewAccount() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.accounts == nil {
		m.accounts = map[string]bool{}
	}
	id := token.New("usr_")
	m.accounts[id] = false
	return id
}

// IsOwner is the product's owner.Lookup.
func (m *Mem) IsOwner(_ context.Context, accountID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.accounts[accountID], nil
}

// Set makes the account the owner, and is an error when another one is.
func (m *Mem) Set(_ context.Context, accountID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[accountID]; !ok {
		return nil // an UPDATE that finds no row
	}
	for id, is := range m.accounts {
		if is && id != accountID {
			return errors.New("ownertest: there is an owner already")
		}
	}
	m.accounts[accountID] = true
	return nil
}

// Clear leaves the product with no owner.
func (m *Mem) Clear(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id := range m.accounts {
		m.accounts[id] = false
	}
	return nil
}
