// Package settingstest has Run, the contract every product's settings.Store must pass, and an in-memory
// Store. Import it from tests only.
package settingstest

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/settings"
)

// Harness is how the suite reaches the product's store.
type Harness struct {
	Store settings.Store
	// By is someone who may save, in the product's form. The suite saves as them.
	By string
	// Keys are two that the table takes. nil means "kit.first" and "kit.second". Run deletes their rows.
	Keys []string
}

// Run checks a Store against the rules settings.Store states.
func Run(t *testing.T, h Harness) {
	if h.Keys == nil {
		h.Keys = []string{"kit.first", "kit.second"}
	}
	if len(h.Keys) != 2 || h.Keys[0] >= h.Keys[1] {
		t.Fatal("settingstest: Keys needs two, in order")
	}
	for name, f := range map[string]func(*suite){
		"saves, changes and deletes":         (*suite).basics,
		"a row that changed stops all of it": (*suite).allOrNone,
		"two saves at once":                  (*suite).race,
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			s := &suite{Harness: h, t: t, ctx: ctx, a: h.Keys[0], b: h.Keys[1]}
			s.clear()
			f(s)
			s.clear()
		})
	}
}

type suite struct {
	Harness
	t    *testing.T
	ctx  context.Context
	a, b string
}

func (s *suite) rows() map[string]settings.Saved {
	s.t.Helper()
	list, err := s.Store.Saved(s.ctx)
	if err != nil {
		s.t.Fatalf("Saved: %v", err)
	}
	rows := map[string]settings.Saved{}
	for _, r := range list {
		if r.Key != s.a && r.Key != s.b {
			continue
		}
		if _, twice := rows[r.Key]; twice {
			s.t.Errorf("Saved has %q twice", r.Key)
		}
		rows[r.Key] = r
	}
	return rows
}

func (s *suite) save(at time.Time, writes ...settings.Write) error {
	return s.Store.Save(s.ctx, s.By, at, writes)
}

func (s *suite) clear() {
	s.t.Helper()
	rows := s.rows()
	for _, key := range s.Keys {
		if r, ok := rows[key]; ok {
			if err := s.save(time.Now(), settings.Write{Key: key, Old: &r.Value}); err != nil {
				s.t.Fatalf("delete %s: %v", key, err)
			}
		}
	}
}

// want checks both rows; "" is no row.
func (s *suite) want(what, a, b string) {
	s.t.Helper()
	rows := s.rows()
	for key, text := range map[string]string{s.a: a, s.b: b} {
		r, ok := rows[key]
		if ok != (text != "") || r.Value != text {
			s.t.Errorf("%s: %s is %q (there: %v), want %q", what, key, r.Value, ok, text)
		}
	}
}

func (s *suite) must(what string, err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatalf("%s: %v", what, err)
	}
}

func (s *suite) basics() {
	at := time.Now().UTC().Truncate(time.Second)
	one, two, odd := "1", "2", `it's "5" % – 预算`
	s.must("save two", s.save(at, settings.Write{Key: s.a, New: &one}, settings.Write{Key: s.b, New: &odd}))
	s.want("after a save", one, odd)
	if got := s.rows()[s.a].At; !got.Equal(at) {
		s.t.Errorf("At is %v, want %v", got, at)
	}
	later := at.Add(time.Hour)
	s.must("change one and delete one", s.save(later, settings.Write{Key: s.a, Old: &one, New: &two}, settings.Write{Key: s.b, Old: &odd}))
	s.want("after a change and a delete", two, "")
	if got := s.rows()[s.a].At; !got.Equal(later) {
		s.t.Errorf("At after a change is %v, want %v", got, later)
	}
}

func (s *suite) allOrNone() {
	now := time.Now()
	one, two, other := "1", "2", "other"
	s.must("save", s.save(now, settings.Write{Key: s.a, New: &one}, settings.Write{Key: s.b, New: &one}))
	for what, stale := range map[string]settings.Write{
		"a change of another text": {Key: s.b, Old: &other, New: &two},
		"a delete of another text": {Key: s.b, Old: &other},
		"a new row that is there":  {Key: s.b, New: &two},
	} {
		if err := s.save(now, settings.Write{Key: s.a, Old: &one, New: &two}, stale); !errors.Is(err, settings.ErrChanged) {
			s.t.Errorf("%s: %v, want ErrChanged", what, err)
		}
		s.want(what, one, one)
	}
	s.must("delete", s.save(now, settings.Write{Key: s.b, Old: &one}))
	for what, stale := range map[string]settings.Write{
		"a change of a row that is gone": {Key: s.b, Old: &one, New: &two},
		"a delete of a row that is gone": {Key: s.b, Old: &one},
	} {
		if err := s.save(now, settings.Write{Key: s.a, Old: &one, New: &two}, stale); !errors.Is(err, settings.ErrChanged) {
			s.t.Errorf("%s: %v, want ErrChanged", what, err)
		}
		s.want(what, one, "")
	}
}

// race: of several saves that saw the same row, or no row, one wins.
func (s *suite) race() {
	const atOnce = 6
	var old *string
	for round, first := range []bool{true, false} {
		texts := make([]string, atOnce)
		errs := make([]error, atOnce)
		var wg sync.WaitGroup
		for i := range texts {
			texts[i] = string(rune('a'+i)) + string(rune('0'+round))
			wg.Go(func() {
				errs[i] = s.save(time.Now(), settings.Write{Key: s.a, Old: old, New: &texts[i]})
			})
		}
		wg.Wait()
		won := ""
		for i, err := range errs {
			switch {
			case err == nil && won == "":
				won = texts[i]
			case err == nil:
				s.t.Errorf("two saves at once both went through (no row before: %v)", first)
			case !errors.Is(err, settings.ErrChanged):
				s.t.Errorf("a save that lost: %v, want ErrChanged", err)
			}
		}
		if won == "" {
			s.t.Fatal("no save went through")
		}
		s.want("after the race", won, "")
		old = &won
	}
}

// Mem is an in-memory settings.Store, for tests. The zero value is ready.
type Mem struct {
	mu   sync.Mutex
	rows map[string]settings.Saved
	// Err, when set, is what both methods answer.
	Err error
}

// Saved implements settings.Store.
func (m *Mem) Saved(context.Context) ([]settings.Saved, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return nil, m.Err
	}
	var list []settings.Saved
	for _, r := range m.rows {
		list = append(list, r)
	}
	return list, nil
}

// Save implements settings.Store.
func (m *Mem) Save(_ context.Context, _ string, at time.Time, writes []settings.Write) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return m.Err
	}
	for _, w := range writes {
		r, ok := m.rows[w.Key]
		if ok != (w.Old != nil) || ok && r.Value != *w.Old {
			return settings.ErrChanged
		}
	}
	if m.rows == nil {
		m.rows = map[string]settings.Saved{}
	}
	for _, w := range writes {
		if w.New == nil {
			delete(m.rows, w.Key)
			continue
		}
		m.rows[w.Key] = settings.Saved{Key: w.Key, Value: *w.New, At: at}
	}
	return nil
}
