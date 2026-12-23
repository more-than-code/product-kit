// Package operatortest has Run, the contract every product's operator.Store must pass, and an
// in-memory Store. Import it from tests only.
package operatortest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/operator"
	"github.com/more-than-code/product-kit/server/token"
)

// Harness is how the suite reaches the product's store and its people.
type Harness struct {
	Store operator.Store
	// Person makes a person as a sign-up does, a different one on each call, and returns their id.
	Person func(t *testing.T) string
	// NoPerson is an id of the product's form that nobody has.
	NoPerson string
	// TakeAway takes the flag from a person, as the product or its owner does: it sets it to false.
	TakeAway func(ctx context.Context, personID string) error
}

// Run checks a Store against the rules operator.Store states.
func Run(t *testing.T, h Harness) {
	run := func(name string, f func(*suite)) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			f(&suite{Harness: h, t: t, ctx: ctx})
		})
	}
	run("a new person is no operator", func(s *suite) {
		s.is(s.Person(s.t), false)
	})
	run("Grant makes one person an operator", func(s *suite) {
		person, other := s.Person(s.t), s.Person(s.t)
		s.grant(person, true)
		s.is(person, true)
		s.is(other, false)
		s.grant(person, true) // and again changes nothing
		s.is(person, true)
	})
	run("there can be several", func(s *suite) {
		first, second := s.Person(s.t), s.Person(s.t)
		s.grant(first, true)
		s.grant(second, true)
		s.is(first, true)
		s.is(second, true)
	})
	run("a flag taken away stays away", func(s *suite) {
		person := s.Person(s.t)
		s.grant(person, true)
		s.takeAway(person)
		s.is(person, false)
		s.grant(person, false)
		s.is(person, false)
	})
	run("a flag refused beforehand stays away", func(s *suite) {
		person := s.Person(s.t)
		s.takeAway(person)
		s.grant(person, false)
		s.is(person, false)
	})
	run("a person who does not exist", func(s *suite) {
		s.is(s.NoPerson, false)
		s.grant(s.NoPerson, false)
		s.is(s.NoPerson, false)
	})
	run("granted and taken away at once", (*suite).race)
}

type suite struct {
	Harness
	t   *testing.T
	ctx context.Context
}

func (s *suite) grant(person string, want bool) {
	s.t.Helper()
	if got, err := s.Store.Grant(s.ctx, person); err != nil || got != want {
		s.t.Errorf("Grant = %v, %v, want %v", got, err, want)
	}
}

func (s *suite) is(person string, want bool) {
	s.t.Helper()
	if got, err := s.Store.Is(s.ctx, person); err != nil || got != want {
		s.t.Errorf("Is = %v, %v, want %v", got, err, want)
	}
}

func (s *suite) takeAway(person string) {
	s.t.Helper()
	if err := s.TakeAway(s.ctx, person); err != nil {
		s.t.Fatalf("TakeAway: %v", err)
	}
}

// race: whichever comes first, the flag is away afterwards. A Grant that reads and then writes in two
// steps gives it back.
func (s *suite) race() {
	for range 20 {
		person := s.Person(s.t)
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				if _, err := s.Store.Grant(s.ctx, person); err != nil {
					s.t.Errorf("Grant: %v", err)
				}
			})
		}
		wg.Go(func() {
			if err := s.TakeAway(s.ctx, person); err != nil {
				s.t.Errorf("TakeAway: %v", err)
			}
		})
		wg.Wait()
		s.is(person, false)
	}
}

// MemStore is an in-memory operator.Store with its people, for tests. The zero value is ready.
type MemStore struct {
	mu    sync.Mutex
	flags map[string]*bool // by person; nil is unset
}

// NewPerson makes a person whose flag is unset.
func (m *MemStore) NewPerson() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.flags == nil {
		m.flags = map[string]*bool{}
	}
	id := token.New("usr_")
	m.flags[id] = nil
	return id
}

// TakeAway sets the person's flag to false.
func (m *MemStore) TakeAway(_ context.Context, personID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.flags[personID]; ok {
		m.flags[personID] = new(bool)
	}
	return nil
}

// Grant implements operator.Store.
func (m *MemStore) Grant(_ context.Context, personID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	flag, ok := m.flags[personID]
	if !ok {
		return false, nil
	}
	if flag == nil {
		on := true
		flag = &on
		m.flags[personID] = flag
	}
	return *flag, nil
}

// Is implements operator.Store.
func (m *MemStore) Is(_ context.Context, personID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	flag := m.flags[personID]
	return flag != nil && *flag, nil
}
