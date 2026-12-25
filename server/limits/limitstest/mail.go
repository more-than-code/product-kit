package limitstest

import (
	"context"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/limits"
)

// RunMails checks a product's limits.MailStore. account returns one that exists, a different one on
// each call. The store may hold other records, but none of the server's own under "limitstest".
func RunMails(t *testing.T, store limits.MailStore, account func(t *testing.T) string) {
	at := time.Date(2026, 12, 25, 10, 30, 0, 123456000, time.UTC)
	claimed := limits.Mailed{Level: limits.Near, At: at}
	sent := limits.Mailed{Level: limits.Near, At: at, Sent: true}
	full := limits.Mailed{Level: limits.Full, At: at.Add(time.Hour), Sent: true}
	fell := limits.Mailed{Level: limits.Full, At: full.At, Sent: true, Fell: true}
	const code = "limitstest"

	swap := func(t *testing.T, who string, old, new limits.Mailed, want bool) {
		t.Helper()
		if got, err := store.Swap(t.Context(), who, code, old, new); err != nil || got != want {
			t.Errorf("Swap %+v for %+v = %v, %v, want %v", old, new, got, err, want)
		}
	}
	has := func(t *testing.T, who string, want limits.Mailed) {
		t.Helper()
		all, err := store.Mailed(t.Context(), who)
		if err != nil {
			t.Fatalf("Mailed: %v", err)
		}
		got, ok := all[code]
		if got.Level != want.Level || !got.At.Equal(want.At) || got.Sent != want.Sent || got.Fell != want.Fell || ok != (want != limits.Mailed{}) {
			t.Errorf("Mailed has %+v (%v), want %+v", got, ok, want)
		}
	}
	for name, who := range map[string]func(*testing.T) string{"an account": account, "the server": func(*testing.T) string { return "" }} {
		t.Run(name, func(t *testing.T) {
			me, other := who(t), account(t)
			has(t, me, limits.Mailed{})
			swap(t, me, sent, full, false) // there is none to replace
			has(t, me, limits.Mailed{})
			swap(t, me, limits.Mailed{}, claimed, true)
			has(t, me, claimed)
			swap(t, me, limits.Mailed{}, full, false) // there is one already
			swap(t, me, claimed, sent, true)
			for _, old := range []limits.Mailed{claimed, {Level: limits.Full, At: at, Sent: true}, {Level: limits.Near, At: at.Add(time.Microsecond), Sent: true}, {Level: limits.Near, At: at, Sent: true, Fell: true}} {
				swap(t, me, old, full, false)
			}
			has(t, me, sent)
			has(t, other, limits.Mailed{})
			swap(t, me, sent, full, true)
			swap(t, me, sent, limits.Mailed{}, false)
			has(t, me, full)
			swap(t, me, fell, limits.Mailed{}, false)
			swap(t, me, full, fell, true)
			has(t, me, fell)
			swap(t, me, full, limits.Mailed{}, false)
			swap(t, me, fell, limits.Mailed{}, true)
			has(t, me, limits.Mailed{})
		})
	}
	for name, old := range map[string]limits.Mailed{"the first at once": {}, "the next at once": sent} {
		t.Run(name, func(t *testing.T) {
			me := account(t)
			if old != (limits.Mailed{}) {
				swap(t, me, limits.Mailed{}, old, true)
			}
			won, errs := make([]bool, atOnce), make([]error, atOnce)
			var wg sync.WaitGroup
			for i := range won {
				wg.Go(func() { won[i], errs[i] = store.Swap(t.Context(), me, code, old, full) })
			}
			wg.Wait()
			n := 0
			for i := range won {
				if errs[i] != nil {
					t.Errorf("Swap: %v", errs[i])
				}
				if won[i] {
					n++
				}
			}
			if n != 1 {
				t.Errorf("%d of %d replaced it, want 1", n, atOnce)
			}
			has(t, me, full)
		})
	}
}

// MemMails is an in-memory limits.MailStore, for tests. The zero value is ready.
type MemMails struct {
	mu sync.Mutex
	m  map[string]map[string]limits.Mailed
}

// Mailed is the account's records.
func (s *MemMails) Mailed(_ context.Context, account string) (map[string]limits.Mailed, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.m[account]), nil
}

// Swap replaces a record.
func (s *MemMails) Swap(_ context.Context, account, code string, old, new limits.Mailed) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m[account][code] != old {
		return false, nil
	}
	if s.m == nil {
		s.m = map[string]map[string]limits.Mailed{}
	}
	if s.m[account] == nil {
		s.m[account] = map[string]limits.Mailed{}
	}
	if new == (limits.Mailed{}) {
		delete(s.m[account], code)
	} else {
		s.m[account][code] = new
	}
	return true, nil
}
