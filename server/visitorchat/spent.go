package visitorchat

import (
	"context"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/usage"
)

// spent is what a chat's model calls cost, in memory. A restart starts the
// day's budget again; the limit of the key at the provider holds either way.
type spent struct {
	mu   sync.Mutex
	rows []cost
}

type cost struct {
	account, plan string
	micro         int64
	at            time.Time
}

// spentKeep is longer than any window the guardrail asks a visitors' chat about.
const spentKeep = 48 * time.Hour

func (s *spent) Record(_ context.Context, r usage.Row) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := 0
	for old < len(s.rows) && r.At.Sub(s.rows[old].at) > spentKeep {
		old++
	}
	s.rows = append(s.rows[old:], cost{r.Account, r.Plan, r.CostMicroUSD, r.At})
	return nil
}

func (s *spent) SpentSince(_ context.Context, account string, since time.Time) (int64, error) {
	return s.sum(since, func(c cost) bool { return c.account == account }), nil
}

func (s *spent) GroupSpentSince(_ context.Context, plan string, since time.Time) (int64, error) {
	return s.sum(since, func(c cost) bool { return c.plan == plan }), nil
}

func (s *spent) sum(since time.Time, of func(cost) bool) (total int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.rows {
		if of(c) && !c.at.Before(since) {
			total += c.micro
		}
	}
	return total
}
