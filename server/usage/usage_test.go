package usage_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/usage"
	"github.com/more-than-code/product-kit/server/usage/price"
	"github.com/more-than-code/product-kit/server/usage/usagetest"
)

func TestMemStoreContract(t *testing.T) {
	usagetest.Run(t, func(*testing.T) usage.Store { return &usagetest.MemStore{} })
}

var t0 = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

func newMeter(t *testing.T, s usage.Store) (*usage.Meter, *bytes.Buffer) {
	t.Helper()
	prices, err := price.New(price.Claude())
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	return &usage.Meter{
		Store:  s,
		Prices: prices,
		Log:    slog.New(slog.NewTextHandler(&logs, nil)),
		Now:    func() time.Time { return t0 },
	}, &logs
}

func TestRecordPricesAndStores(t *testing.T) {
	s := &usagetest.MemStore{}
	m, logs := newMeter(t, s)
	got := m.Record(context.Background(), usage.Row{Account: "a", Model: "claude-sonnet-5-5", Counts: price.Counts{Input: 1000, Output: 500}})
	if got.CostMicroUSD != 7000 || !got.At.Equal(t0) {
		t.Errorf("row = %+v", got)
	}
	if rows := s.Rows(); len(rows) != 1 || rows[0].CostMicroUSD != 7000 {
		t.Errorf("stored = %+v", rows)
	}
	if logs.Len() != 0 {
		t.Errorf("logged: %s", logs)
	}
	// A cost the caller set is replaced by the priced one.
	if got := m.Record(context.Background(), usage.Row{Model: "claude-sonnet-5-5", Counts: price.Counts{Output: 1}, CostMicroUSD: 999}); got.CostMicroUSD != 10 {
		t.Errorf("cost = %d, want 10", got.CostMicroUSD)
	}
}

func TestRecordUnknownModelIsNotFree(t *testing.T) {
	m, logs := newMeter(t, &usagetest.MemStore{})
	got := m.Record(context.Background(), usage.Row{Model: "claude-haiku-6", Counts: price.Counts{Output: 1000}})
	if got.CostMicroUSD != 5000 {
		t.Errorf("cost = %d, want 5000 (Haiku 4.5's output)", got.CostMicroUSD)
	}
	if !strings.Contains(logs.String(), "charged_as=claude-haiku-4-5") {
		t.Errorf("log = %s", logs)
	}
}

func TestRecordWithNoPriceInTheUnit(t *testing.T) {
	m, logs := newMeter(t, &usagetest.MemStore{})
	got := m.Record(context.Background(), usage.Row{Model: "tts-9", Surface: usage.SurfaceTTS, Counts: price.Counts{Chars: 100}})
	if got.CostMicroUSD != 0 || !strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "no price in this unit") {
		t.Errorf("row = %+v, log = %s", got, logs)
	}
}

func TestRecordNeverFails(t *testing.T) {
	s := &usagetest.MemStore{Err: errors.New("pq: secret detail")}
	m, logs := newMeter(t, s)
	got := m.Record(context.Background(), usage.Row{Model: "claude-opus-5-5", Surface: usage.SurfaceLLM, Counts: price.Counts{Output: 1}})
	if got.CostMicroUSD != 20 {
		t.Errorf("row = %+v", got)
	}
	if !strings.Contains(logs.String(), "kind=store") || strings.Contains(logs.String(), "secret") {
		t.Errorf("log = %s", logs)
	}
	logs.Reset()
	s.Err = context.DeadlineExceeded
	m.Record(context.Background(), usage.Row{Model: "claude-opus-5-5", Counts: price.Counts{Output: 1}})
	if !strings.Contains(logs.String(), "kind=deadline") {
		t.Errorf("log = %s", logs)
	}
}

// ctxStore fails when its context is done, as a database driver does.
type ctxStore struct{ usagetest.MemStore }

func (s *ctxStore) Record(ctx context.Context, r usage.Row) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.MemStore.Record(ctx, r)
}

func TestRecordAfterTheRequestEnded(t *testing.T) {
	s := &ctxStore{}
	m, _ := newMeter(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m.Record(ctx, usage.Row{Model: "claude-opus-5-5", Counts: price.Counts{Output: 1}})
	if len(s.Rows()) != 1 {
		t.Error("a cancelled request context dropped the row")
	}
}

func TestTurnRows(t *testing.T) {
	base := usage.Row{Account: "a", Plan: "pro", Model: "claude-sonnet-5-5", Action: "chat_turn", RunKey: "r1"}
	out := agent.Outcome{Calls: []agent.ModelCall{
		// Finished, answered by the fallback model, with both cache writes.
		{Model: "claude-sonnet-5", Usage: agent.Usage{InputTokens: 10, CacheReadTokens: 100, CacheWriteTokens: 50, CacheWrite1hTokens: 20, OutputTokens: 30, WebSearches: 1}, Bytes: 90},
		// A pause_turn call that used nothing.
		{},
		// Cut off after streaming 10 bytes: output estimated as 4 tokens.
		{Usage: agent.Usage{InputTokens: 200, OutputTokens: 1}, CutOff: true, Bytes: 10},
		// Cut off before streaming anything (thinking not shown): its
		// reported input is billed, marked estimated.
		{Usage: agent.Usage{InputTokens: 300, CacheReadTokens: 150_000}, CutOff: true},
		// Cut off before the provider reported anything: not billed.
		{CutOff: true},
		// Cut off, the provider's count already above the estimate.
		{Usage: agent.Usage{InputTokens: 5, OutputTokens: 9}, CutOff: true, Bytes: 3},
	}}
	rows := usage.TurnRows(base, out)
	if len(rows) != 4 {
		t.Fatalf("rows = %+v", rows)
	}
	want0 := price.Counts{Input: 10, CacheRead: 100, CacheWrite5m: 30, CacheWrite1h: 20, Output: 30, WebSearches: 1}
	if r := rows[0]; r.Model != "claude-sonnet-5" || r.Counts != want0 || r.Estimated || r.Surface != usage.SurfaceLLM || r.RunKey != "r1" || r.Plan != "pro" {
		t.Errorf("row 0 = %+v", r)
	}
	if r := rows[1]; r.Model != "claude-sonnet-5-5" || r.Counts != (price.Counts{Input: 200, Output: 4}) || !r.Estimated {
		t.Errorf("row 1 = %+v", r)
	}
	if r := rows[2]; r.Counts != (price.Counts{Input: 300, CacheRead: 150_000}) || !r.Estimated {
		t.Errorf("row 2 = %+v", r)
	}
	if r := rows[3]; r.Counts.Output != 9 || !r.Estimated {
		t.Errorf("row 3 = %+v", r)
	}

	m, _ := newMeter(t, &usagetest.MemStore{})
	priced := m.RecordTurn(context.Background(), base, out)
	// Sonnet 5: 10*2 + 100*0.20 + 30*2.50 + 20*4 + 30*10 + 1 search = 10495.
	if len(priced) != 4 || priced[0].CostMicroUSD != 10495 || priced[1].CostMicroUSD != 200*2+4*10 {
		t.Errorf("priced = %+v", priced)
	}
}

func TestCycleWindowDay(t *testing.T) {
	anchor := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	cases := []struct {
		name      string
		now       time.Time
		from, end time.Time
	}{
		{"before the anchor", anchor.Add(-day), anchor, anchor.Add(30 * day)},
		{"at the anchor", anchor, anchor, anchor.Add(30 * day)},
		{"last instant of cycle 1", anchor.Add(30*day - time.Nanosecond), anchor, anchor.Add(30 * day)},
		{"start of cycle 2", anchor.Add(30 * day), anchor.Add(30 * day), anchor.Add(60 * day)},
		{"cycle 4", anchor.Add(100 * day), anchor.Add(90 * day), anchor.Add(120 * day)},
	}
	for _, tc := range cases {
		if p := usage.Cycle(anchor, tc.now); !p.From.Equal(tc.from) || !p.ResetsAt.Equal(tc.end) {
			t.Errorf("%s: Cycle = %v", tc.name, p)
		}
	}
	now := anchor.Add(40 * day)
	reset := anchor.Add(35 * day)
	if p := usage.Window(anchor, reset, now); !p.From.Equal(reset) || !p.ResetsAt.Equal(anchor.Add(60*day)) {
		t.Errorf("reset in this cycle: %v", p)
	}
	if p := usage.Window(anchor, anchor.Add(5*day), now); !p.From.Equal(anchor.Add(30 * day)) {
		t.Errorf("reset from an earlier cycle: %v", p)
	}
	if p := usage.Window(anchor, time.Time{}, now); !p.From.Equal(anchor.Add(30 * day)) {
		t.Errorf("no reset: %v", p)
	}
	nz := time.FixedZone("NZDT", 13*3600)
	d := usage.Day(time.Date(2026, 12, 8, 9, 0, 0, 0, nz)) // 2026-12-07 20:00 UTC
	if !d.From.Equal(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)) || !d.ResetsAt.Equal(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("Day = %v", d)
	}
}

func TestCheck(t *testing.T) {
	anchor := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	acct := usage.Account{ID: "a", Plan: "free", Anchor: anchor}
	rows := func(rs ...usage.Row) *usagetest.MemStore {
		s := &usagetest.MemStore{}
		for _, r := range rs {
			_ = s.Record(context.Background(), r)
		}
		return s
	}
	cases := []struct {
		name    string
		store   *usagetest.MemStore
		acct    usage.Account
		limits  usage.Limits
		verdict usage.Verdict
		resets  time.Time
		retry   time.Duration
		spent   int64
	}{
		{"under", rows(usage.Row{Account: "a", Plan: "free", CostMicroUSD: 99, At: t0}), acct, usage.Limits{Allowance: 100}, usage.Allowed, time.Time{}, 0, 99},
		{"at the allowance", rows(usage.Row{Account: "a", Plan: "free", CostMicroUSD: 100, At: t0}), acct, usage.Limits{Allowance: 100}, usage.AllowanceUsed, anchor.Add(usage.CycleLength), 0, 100},
		{"a reset forgives earlier rows", rows(usage.Row{Account: "a", Plan: "free", CostMicroUSD: 100, At: t0.Add(-time.Hour)}), usage.Account{ID: "a", Plan: "free", Anchor: anchor, CountedFrom: t0.Add(-time.Minute)}, usage.Limits{Allowance: 100}, usage.Allowed, time.Time{}, 0, 0},
		{"no allowance", rows(), acct, usage.Limits{}, usage.AllowanceUsed, anchor.Add(usage.CycleLength), 0, 0},
		// t0 is 10:00 UTC: 14 hours to the next day.
		{"group budget spent", rows(usage.Row{Account: "b", Plan: "free", CostMicroUSD: 500, At: t0}), acct, usage.Limits{Allowance: 100, Breaker: true, DayBudget: 500}, usage.Busy, time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC), 14 * time.Hour, 0},
		{"breaker off", rows(usage.Row{Account: "b", Plan: "free", CostMicroUSD: 500, At: t0}), acct, usage.Limits{Allowance: 100, DayBudget: 500}, usage.Allowed, time.Time{}, 0, 0},
		{"other plans do not count", rows(usage.Row{Account: "b", Plan: "pro", CostMicroUSD: 500, At: t0}), acct, usage.Limits{Allowance: 100, Breaker: true, DayBudget: 500}, usage.Allowed, time.Time{}, 0, 0},
		{"yesterday does not count", rows(usage.Row{Account: "b", Plan: "free", CostMicroUSD: 500, At: t0.Add(-11 * time.Hour)}), acct, usage.Limits{Allowance: 100, Breaker: true, DayBudget: 500}, usage.Allowed, time.Time{}, 0, 0},
		{"allowance before the breaker", rows(usage.Row{Account: "a", Plan: "free", CostMicroUSD: 500, At: t0}), acct, usage.Limits{Allowance: 100, Breaker: true, DayBudget: 500}, usage.AllowanceUsed, anchor.Add(usage.CycleLength), 0, 500},
	}
	for _, tc := range cases {
		m, _ := newMeter(t, tc.store)
		d, err := m.Check(context.Background(), tc.acct, tc.limits)
		if err != nil || d.Verdict != tc.verdict || !d.ResetsAt.Equal(tc.resets) || d.RetryAfter != tc.retry || d.Spent != tc.spent {
			t.Errorf("%s: Check = %+v, %v", tc.name, d, err)
		}
	}

	m, _ := newMeter(t, &usagetest.MemStore{})
	m.Now = func() time.Time { return time.Date(2026, 12, 7, 23, 59, 59, 500e6, time.UTC) }
	m.Store = rows(usage.Row{Plan: "free", CostMicroUSD: 1, At: t0})
	if d, _ := m.Check(context.Background(), acct, usage.Limits{Allowance: 100, Breaker: true, DayBudget: 1}); d.Verdict != usage.Busy || d.RetryAfter != time.Second {
		t.Errorf("half a second to midnight: %+v", d)
	}
	m.Store = &usagetest.MemStore{Err: errors.New("down")}
	if _, err := m.Check(context.Background(), acct, usage.Limits{Allowance: 100}); err == nil {
		t.Error("a store error was not returned")
	}
}

func TestSummary(t *testing.T) {
	anchor := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	acct := usage.Account{ID: "a", Anchor: anchor}
	for _, tc := range []struct {
		spent, limit, pct int64
	}{{0, 1000, 0}, {999, 1000, 99}, {1000, 1000, 100}, {1500, 1000, 150}, {5, 0, 100}} {
		s := &usagetest.MemStore{}
		_ = s.Record(context.Background(), usage.Row{Account: "a", CostMicroUSD: tc.spent, At: t0})
		m, _ := newMeter(t, s)
		got, err := m.Summary(context.Background(), acct, tc.limit)
		if err != nil || got.Used != tc.spent || got.Limit != tc.limit || got.Percent != tc.pct || !got.ResetsAt.Equal(anchor.Add(usage.CycleLength)) {
			t.Errorf("spent %d of %d: %+v, %v", tc.spent, tc.limit, got, err)
		}
	}
}
