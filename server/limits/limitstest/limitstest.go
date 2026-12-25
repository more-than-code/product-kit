// Package limitstest has Run, the contract a product's counting and its additions must pass to keep
// the limits of package limits, and an in-memory product. Import it from tests only.
package limitstest

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/limits"
)

// Harness is how the suite reaches the product.
type Harness struct {
	Limits *limits.Limits
	// Counter is the product's counting.
	Counter limits.Counter
	// Account returns one with nothing in it and no more than the normal amounts, a different one on
	// each call.
	Account func(t *testing.T) string
	// Fill makes the account have n of a limit, today's for a Daily one, in the shortest way there is,
	// such as one large row or a counter. It asks for no room. n is at most the normal amount.
	Fill func(ctx context.Context, account, code string, n int64) error
	// Add is the product's own code that adds one of a limit for the account (one byte, one record), the
	// check included. It returns the refusal of package limits.
	Add func(ctx context.Context, account, code string) error
	// Codes are the limits to check; nil for all. Leave one out only when its additions refuse in
	// another package's way.
	Codes []string
	// Unlocked are the Codes the product checks with Limits.Check, where several at once may pass.
	Unlocked []string
}

const (
	// atOnce is how many additions race for the last place.
	atOnce = 8
	// timeout is for one subtest.
	timeout = 30 * time.Second
)

// Run checks a product's counting and additions, limit by limit.
func Run(t *testing.T, h Harness) {
	checked := 0
	for _, l := range h.Limits.List() {
		most := l.For(limits.Allowance{})
		if h.Codes != nil && !slices.Contains(h.Codes, l.Code) || most == limits.None || most == 0 {
			continue
		}
		checked++
		t.Run(l.Code, func(t *testing.T) {
			run := func(name string, f func(*suite)) {
				t.Run(name, func(t *testing.T) {
					ctx, cancel := context.WithTimeout(t.Context(), timeout)
					defer cancel()
					f(&suite{Harness: h, t: t, ctx: ctx, limit: l, most: most})
				})
			}
			run("counts", (*suite).counts)
			run("the last place", (*suite).lastPlace)
			if !slices.Contains(h.Unlocked, l.Code) {
				run("the last place at once", (*suite).race)
			}
		})
	}
	if checked == 0 || h.Codes != nil && checked != len(h.Codes) {
		t.Errorf("limitstest: checked %d limits of %d in Codes; a code is not in the list, or has no limit", checked, len(h.Codes))
	}
}

type suite struct {
	Harness
	t     *testing.T
	ctx   context.Context
	limit limits.Limit
	most  int64
}

func (s *suite) fill(account string, n int64) {
	s.t.Helper()
	if err := s.Fill(s.ctx, account, s.limit.Code, n); err != nil {
		s.t.Fatalf("Fill to %d: %v", n, err)
	}
}

// used counts the account on a day so many days from now.
func (s *suite) used(account string, days int) map[string]int64 {
	s.t.Helper()
	day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, days)
	used, err := s.Counter.Used(s.ctx, account, day)
	if err != nil {
		s.t.Fatalf("Used: %v", err)
	}
	for _, l := range s.Limits.List() {
		if _, ok := used[l.Code]; !ok {
			s.t.Fatalf("Used has no %q", l.Code)
		}
	}
	return used
}

func (s *suite) want(what string, account string, days int, n int64) {
	s.t.Helper()
	if got := s.used(account, days)[s.limit.Code]; got != n {
		s.t.Errorf("%s: used %d, want %d", what, got, n)
	}
}

func (s *suite) counts() {
	account, other := s.Account(s.t), s.Account(s.t)
	s.want("a new account", account, 0, 0)
	n := max(s.most/2, 1)
	s.fill(account, n)
	s.want("after filling", account, 0, n)
	s.want("another account", other, 0, 0)
	tomorrow := n
	if s.limit.Daily {
		tomorrow = 0
	}
	s.want("tomorrow", account, 1, tomorrow)
}

func (s *suite) lastPlace() {
	account, other := s.Account(s.t), s.Account(s.t)
	s.fill(account, s.most-1)
	if err := s.Add(s.ctx, account, s.limit.Code); err != nil {
		s.t.Fatalf("the last that fits: %v", err)
	}
	s.want("at the limit", account, 0, s.most)
	s.refused(s.Add(s.ctx, account, s.limit.Code))
	s.want("after a refusal", account, 0, s.most)
	if err := s.Add(s.ctx, other, s.limit.Code); err != nil {
		s.t.Errorf("another account's addition: %v", err)
	}
}

func (s *suite) refused(err error) {
	s.t.Helper()
	var r *limits.Refusal
	if !errors.As(err, &r) || r.Limit.Code != s.limit.Code {
		s.t.Errorf("past the limit: %v, want a refusal of %q", err, s.limit.Code)
	}
}

func (s *suite) race() {
	account := s.Account(s.t)
	s.fill(account, s.most-1)
	errs := make([]error, atOnce)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { errs[i] = s.Add(s.ctx, account, s.limit.Code) })
	}
	wg.Wait()
	in := 0
	for _, err := range errs {
		if err == nil {
			in++
		} else {
			s.refused(err)
		}
	}
	if in != 1 {
		s.t.Errorf("%d of %d took the last place, want 1", in, atOnce)
	}
	s.want("after the race", account, 0, s.most)
}

// Mem is an in-memory product that keeps numbers only, for tests. Set Limits first.
type Mem struct {
	Limits *limits.Limits

	mu   sync.Mutex
	last int
	used map[memKey]int64
}

type memKey struct {
	account, code string
	day           time.Time // zero but for a Daily limit
}

// Harness is m for Run.
func (m *Mem) Harness() Harness {
	return Harness{Limits: m.Limits, Counter: m, Account: m.Account, Fill: m.Fill, Add: m.Add}
}

// Account is a new account.
func (m *Mem) Account(*testing.T) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.last++
	return "account-" + strconv.Itoa(m.last)
}

func (m *Mem) key(account, code string, day time.Time) memKey {
	for _, l := range m.Limits.List() {
		if l.Code == code && l.Daily {
			return memKey{account, code, day}
		}
	}
	return memKey{account: account, code: code}
}

func today() time.Time { return time.Now().UTC().Truncate(24 * time.Hour) }

// Fill sets how much the account has, with no check.
func (m *Mem) Fill(_ context.Context, account, code string, n int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.set(m.key(account, code, today()), n)
	return nil
}

func (m *Mem) set(k memKey, n int64) {
	if m.used == nil {
		m.used = map[memKey]int64{}
	}
	m.used[k] = n
}

// Used counts the account.
func (m *Mem) Used(ctx context.Context, account string, day time.Time) (map[string]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return memTx{m}.Used(ctx, account, day)
}

// Add adds one, when there is room.
func (m *Mem) Add(ctx context.Context, account, code string) error {
	m.mu.Lock() // the transaction
	defer m.mu.Unlock()
	if _, err := m.Limits.Room(ctx, memTx{m}, limits.Request{Account: account, By: account, Code: code, Add: 1}); err != nil {
		return err
	}
	k := m.key(account, code, today())
	m.set(k, m.used[k]+1)
	return nil
}

// memTx is the store within Add, which holds the lock.
type memTx struct{ m *Mem }

func (memTx) Lock(context.Context, string) error { return nil }

func (t memTx) Used(_ context.Context, account string, day time.Time) (map[string]int64, error) {
	used := map[string]int64{}
	for _, l := range t.m.Limits.List() {
		used[l.Code] = t.m.used[t.m.key(account, l.Code, day)]
	}
	return used, nil
}
