package guardrail

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/usage"
)

// payer is who a turn's model calls are charged to.
type payer struct {
	account string
	trusted bool
	caps    Limits    // as the turn started with them
	base    usage.Row // CallSite, Action and RunKey
}

// ledger keeps the spend caps: before a call it holds Spend.PerCall, and
// starts it only when that fits under every cap beside what is spent and what
// the other running calls hold.
type ledger struct {
	meter *usage.Meter
	name  string
	each  bool // each person has caps of their own
	// perCall is Spend.PerCall.
	perCall int64
	// shared is the budget over several chats, or nil.
	shared *Budget
	now    func() time.Time
	log    *slog.Logger

	mu   sync.Mutex
	held map[string]int64 // by account, for calls that run now
	// lost is what could not be recorded today: it still counts, so a store
	// that answers but does not save cannot leave the chat without a cap.
	lost    map[string]int64
	lostDay time.Time
}

func newLedger(m *usage.Meter, r Rules, now func() time.Time, log *slog.Logger) *ledger {
	return &ledger{meter: m, name: r.Name, perCall: r.Spend.PerCall, each: !r.Visitors, now: now, log: log, held: map[string]int64{}, lost: map[string]int64{}}
}

// check says whether one call could start now.
func (l *ledger) check(ctx context.Context, p payer) error {
	release, err := l.hold(ctx, p)
	if err != nil {
		return err
	}
	release()
	return nil
}

// hold sets one call's cost aside, or returns a *Refused when a cap is
// reached. The caller records the call before it releases, so that at every
// moment its cost is held or spent.
func (l *ledger) hold(ctx context.Context, p payer) (release func(), err error) {
	now := l.now()
	day := usage.Day(now)
	// Read what is held before what is spent: a call that ends in between is counted twice, never missed.
	mine, all := l.take(p.account, day.From)
	release = func() { l.give(p.account) }
	if l.shared != nil {
		release = func() { l.give(p.account); l.shared.give(l.perCall) }
	}
	undo := release
	defer func() {
		if err != nil { // release is nil here: the return has set it.
			undo()
		}
	}()

	if l.shared != nil {
		if err := l.shared.take(ctx, l.perCall, day); err != nil {
			return nil, err
		}
	}
	var spent int64
	if p.caps.Day > 0 { // Rules.check lets it be missing only beside a shared budget.
		limit := p.caps.Day
		if !p.trusted {
			limit -= p.caps.KeepForTrusted
		}
		if spent, err = l.meter.Store.GroupSpentSince(ctx, l.name, day.From); err != nil {
			return nil, err
		}
		if spent+all > limit {
			return nil, &Refused{Code: CodeSpend, ResetsAt: day.ResetsAt}
		}
	}
	if !l.each {
		return release, nil
	}
	if spent, err = l.meter.Store.SpentSince(ctx, p.account, day.From); err != nil {
		return nil, err
	}
	if spent+mine > p.caps.PersonDay {
		return nil, &Refused{Code: CodeSpend, ResetsAt: day.ResetsAt}
	}
	if p.caps.Person30Days > 0 {
		if spent, err = l.meter.Store.SpentSince(ctx, p.account, now.Add(-30*24*time.Hour)); err != nil {
			return nil, err
		}
		if spent+mine > p.caps.Person30Days {
			return nil, &Refused{Code: CodeSpend}
		}
	}
	return release, nil
}

// take adds one call to what is held and returns what is held and lost, for
// the account and for the whole chat.
func (l *ledger) take(account string, day time.Time) (mine, all int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.held[account] += l.perCall
	if !l.lostDay.Equal(day) {
		l.lostDay = day
		clear(l.lost)
	}
	for _, m := range []map[string]int64{l.held, l.lost} {
		mine += m[account]
		for _, v := range m {
			all += v
		}
	}
	return mine, all
}

func (l *ledger) give(account string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.held[account] -= l.perCall; l.held[account] <= 0 {
		delete(l.held, account)
	}
}

// estimated gives a call that Stop or a deadline ended before the provider
// said what it used the tokens of its input, of which only the bytes are
// known. A call that failed otherwise stays at nothing: a provider that is
// down must not use up the day.
func estimated(ctx context.Context, call agent.ModelCall, input int) agent.ModelCall {
	u := &call.Usage
	if call.CutOff && ctx.Err() != nil && u.InputTokens+u.CacheReadTokens+u.CacheWriteTokens == 0 {
		u.InputTokens = int64(input)/usage.EstimateBytesPerToken + 1
	}
	return call
}

// record prices and stores one model call.
func (l *ledger) record(ctx context.Context, p payer, call agent.ModelCall) {
	base := p.base
	base.Account, base.Plan = p.account, l.name
	saver := &saver{Store: l.meter.Store}
	meter := *l.meter
	meter.Store = saver
	for _, row := range usage.TurnRows(base, agent.Outcome{Calls: []agent.ModelCall{call}}) {
		row = meter.Record(ctx, row)
		cost := row.CostMicroUSD
		if _, used, _ := l.meter.Prices.Meter(row.Model, row.Counts, row.At); used.Model == "" {
			cost, saver.failed = l.perCall, true // No price at all: the meter has logged it.
		}
		if !saver.failed {
			continue
		}
		l.log.Error("guardrail: a model call's cost is not in the usage table; it counts here until the day ends", "chat", l.name)
		l.mu.Lock()
		l.lost[p.account] += cost
		l.mu.Unlock()
		if l.shared != nil {
			l.shared.lose(cost, usage.Day(l.now()).From)
		}
	}
}

// saver tells whether a row was stored, which Meter.Record only logs.
type saver struct {
	usage.Store
	failed bool
}

func (s *saver) Record(ctx context.Context, r usage.Row) error {
	err := s.Store.Record(ctx, r)
	s.failed = err != nil
	return err
}
