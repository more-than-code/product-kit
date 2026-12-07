// Package usagetest has an in-memory usage.Store for tests and Run, the
// contract every product's Store must pass.
package usagetest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/usage"
)

// MemStore is a usage.Store in memory, safe for concurrent use.
type MemStore struct {
	mu   sync.Mutex
	rows []usage.Row
	// Err, when set, is returned by every method.
	Err error
}

// Record stores r.
func (s *MemStore) Record(_ context.Context, r usage.Row) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	s.rows = append(s.rows, r)
	return nil
}

// SpentSince sums the account's costs at or after since.
func (s *MemStore) SpentSince(_ context.Context, account string, since time.Time) (int64, error) {
	return s.sum(func(r usage.Row) bool { return r.Account == account }, since)
}

// GroupSpentSince sums the costs of the plan's rows at or after since.
func (s *MemStore) GroupSpentSince(_ context.Context, plan string, since time.Time) (int64, error) {
	return s.sum(func(r usage.Row) bool { return r.Plan == plan }, since)
}

func (s *MemStore) sum(match func(usage.Row) bool, since time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return 0, s.Err
	}
	var total int64
	for _, r := range s.rows {
		if match(r) && !r.At.Before(since) {
			total += r.CostMicroUSD
		}
	}
	return total, nil
}

// Rows returns a copy of the stored rows, oldest first.
func (s *MemStore) Rows() []usage.Row {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]usage.Row(nil), s.rows...)
}

// Run is the usage.Store contract. newStore is called once per subtest and
// must return a fresh, isolated store.
//
// It checks: a row's cost counts from its own time on (at since, not
// before); SpentSince counts only the named account; GroupSpentSince counts
// every account's rows of the named plan by the plan stored on the row;
// both are 0 with no rows; and an estimated row with every field set is
// stored without error.
func Run(t *testing.T, newStore func(t *testing.T) usage.Store) {
	ctx := context.Background()
	t0 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	row := func(account, plan string, cost int64, at time.Time) usage.Row {
		return usage.Row{Account: account, Surface: usage.SurfaceLLM, Model: "claude-haiku-5-5", Plan: plan, CostMicroUSD: cost, At: at}
	}
	record := func(t *testing.T, s usage.Store, rows ...usage.Row) {
		t.Helper()
		for _, r := range rows {
			if err := s.Record(ctx, r); err != nil {
				t.Fatalf("Record: %v", err)
			}
		}
	}
	t.Run("empty", func(t *testing.T) {
		s := newStore(t)
		if n, err := s.SpentSince(ctx, "a", t0); err != nil || n != 0 {
			t.Errorf("SpentSince = %d, %v", n, err)
		}
		if n, err := s.GroupSpentSince(ctx, "free", t0); err != nil || n != 0 {
			t.Errorf("GroupSpentSince = %d, %v", n, err)
		}
	})
	t.Run("since is inclusive", func(t *testing.T) {
		s := newStore(t)
		record(t, s, row("a", "free", 1, t0.Add(-time.Second)), row("a", "free", 10, t0), row("a", "free", 100, t0.Add(time.Hour)))
		if n, err := s.SpentSince(ctx, "a", t0); err != nil || n != 110 {
			t.Errorf("SpentSince = %d, %v; want 110", n, err)
		}
		if n, err := s.GroupSpentSince(ctx, "free", t0); err != nil || n != 110 {
			t.Errorf("GroupSpentSince = %d, %v; want 110", n, err)
		}
	})
	t.Run("by account and by plan", func(t *testing.T) {
		s := newStore(t)
		// Account b changed plan: its old row stays in the plan it ran on.
		record(t, s, row("a", "free", 10, t0), row("b", "free", 20, t0), row("b", "pro", 40, t0), row("c", "pro", 80, t0))
		if n, _ := s.SpentSince(ctx, "b", t0); n != 60 {
			t.Errorf("SpentSince(b) = %d, want 60", n)
		}
		if n, _ := s.GroupSpentSince(ctx, "free", t0); n != 30 {
			t.Errorf("GroupSpentSince(free) = %d, want 30", n)
		}
		if n, _ := s.GroupSpentSince(ctx, "pro", t0); n != 120 {
			t.Errorf("GroupSpentSince(pro) = %d, want 120", n)
		}
	})
	t.Run("every field", func(t *testing.T) {
		s := newStore(t)
		r := row("a", "pro", 7, t0)
		r.CallSite, r.Action, r.RunKey, r.Estimated = "chat.turn", "chat_turn", "req-1", true
		r.Counts.Input, r.Counts.CacheRead, r.Counts.CacheWrite5m, r.Counts.CacheWrite1h, r.Counts.Output, r.Counts.WebSearches = 1, 2, 3, 4, 5, 6
		record(t, s, r)
		if n, _ := s.SpentSince(ctx, "a", t0); n != 7 {
			t.Errorf("SpentSince = %d, want 7", n)
		}
	})
}
