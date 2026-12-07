package usage

import (
	"context"
	"time"
)

// CycleLength is an allowance cycle.
const CycleLength = 30 * 24 * time.Hour

// Period is a span of time that counts together.
type Period struct {
	// From is where it counts from.
	From time.Time
	// ResetsAt is when the next one starts.
	ResetsAt time.Time
}

// Cycle is the 30-day cycle now falls in, counted from anchor. A clock
// before the anchor reads as the first cycle.
func Cycle(anchor, now time.Time) Period {
	elapsed := max(now.Sub(anchor), 0)
	start := anchor.Add(elapsed / CycleLength * CycleLength)
	return Period{From: start, ResetsAt: start.Add(CycleLength)}
}

// Window is what an allowance counts in now: the cycle, but from
// countedFrom when that falls later in the same cycle (a reset). A reset from
// an earlier cycle is ignored, and the renewal date never moves.
func Window(anchor, countedFrom, now time.Time) Period {
	p := Cycle(anchor, now)
	if countedFrom.After(p.From) {
		p.From = countedFrom
	}
	return p
}

// Day is the UTC day now falls in: the breaker's window.
func Day(now time.Time) Period {
	u := now.UTC()
	start := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	return Period{From: start, ResetsAt: start.AddDate(0, 0, 1)}
}

// Account is what Check and Summary need to know about an account.
type Account struct {
	ID   string
	Plan string
	// Anchor starts the account's 30-day cycles.
	Anchor time.Time
	// CountedFrom is the last reset, or zero.
	CountedFrom time.Time
}

// Limits are the account's plan limits, in micro-USD.
type Limits struct {
	// Allowance is what a cycle may spend. 0 allows nothing.
	Allowance int64
	// Breaker turns on the plan group's day budget: once every row of the
	// account's plan together spent DayBudget in the UTC day, the plan's
	// requests are Busy until the next day.
	Breaker   bool
	DayBudget int64
}

// Verdict is Check's answer.
type Verdict int

// Check's answers.
const (
	// Allowed: start the request.
	Allowed Verdict = iota
	// AllowanceUsed: the cycle's allowance is spent until ResetsAt.
	AllowanceUsed
	// Busy: the plan group's day budget is spent; retry after RetryAfter.
	Busy
)

// Decision is Check's answer. The product writes the HTTP answer its
// contract fixes (Tutored's and Briefed's 402 and 429 bodies differ).
type Decision struct {
	Verdict Verdict
	// ResetsAt is the cycle's renewal for AllowanceUsed and the next UTC
	// day for Busy; zero when Allowed.
	ResetsAt time.Time
	// RetryAfter is the wait for Busy, in whole seconds rounded up, at
	// least one.
	RetryAfter time.Duration
	// Spent is what the account spent in its window; set for every
	// verdict.
	Spent int64
}

// Check says whether the account may start an AI request now: first its
// cycle's allowance, then, with Limits.Breaker, its plan group's day budget.
// Nothing is reserved. A store error is returned for the product to answer.
func (m *Meter) Check(ctx context.Context, a Account, l Limits) (Decision, error) {
	now := m.now()
	w := Window(a.Anchor, a.CountedFrom, now)
	spent, err := m.Store.SpentSince(ctx, a.ID, w.From)
	if err != nil {
		return Decision{}, err
	}
	if spent >= l.Allowance {
		return Decision{Verdict: AllowanceUsed, ResetsAt: w.ResetsAt, Spent: spent}, nil
	}
	if l.Breaker {
		day := Day(now)
		group, err := m.Store.GroupSpentSince(ctx, a.Plan, day.From)
		if err != nil {
			return Decision{}, err
		}
		if group >= l.DayBudget {
			wait := day.ResetsAt.Sub(now)
			secs := max((wait+time.Second-1)/time.Second, 1)
			return Decision{Verdict: Busy, ResetsAt: day.ResetsAt, RetryAfter: secs * time.Second, Spent: spent}, nil
		}
	}
	return Decision{Verdict: Allowed, Spent: spent}, nil
}

// Summary is an account's use of its allowance, for a usage page.
type Summary struct {
	// Used and Limit are micro-USD.
	Used  int64
	Limit int64
	// Percent is Used of Limit in whole percent, rounded down so the page
	// never shows the limit before it is reached, and not capped at 100:
	// the last request may overshoot. A zero Limit reads as 100.
	Percent  int64
	ResetsAt time.Time
}

// Summary is the account's use of an allowance of limit micro-USD in its
// current window.
func (m *Meter) Summary(ctx context.Context, a Account, limit int64) (Summary, error) {
	w := Window(a.Anchor, a.CountedFrom, m.now())
	used, err := m.Store.SpentSince(ctx, a.ID, w.From)
	if err != nil {
		return Summary{}, err
	}
	pct := int64(100)
	if limit > 0 {
		pct = used * 100 / limit
	}
	return Summary{Used: used, Limit: limit, Percent: pct, ResetsAt: w.ResetsAt}, nil
}
