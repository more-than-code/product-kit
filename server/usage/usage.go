// Package usage meters what each account's AI calls cost and checks an
// account's allowance before the next call.
//
// The product keeps the table: Store is three methods it implements on its
// own usage rows, as with sessions and turns, and the kit ships no schema.
// Prices come from package price. Amounts are micro-USD everywhere; credits
// or a percentage are how a product shows them.
//
// The rules, shared by Tutored and Briefed:
//
//   - One row per model, speech or transcription call, priced when it ends
//     and frozen: a later price change does not rewrite it.
//   - Recording never fails the request: a reply the person already has must
//     not fail on bookkeeping. A failure is logged by its kind only.
//   - An allowance runs in 30-day cycles from the account's anchor, with
//     nothing written at rollover. A reset (CountedFrom) counts from later in
//     the cycle and keeps the renewal date.
//   - Check before an AI call, with no reservation: a request that starts
//     under the limit finishes, so an account overshoots by at most one
//     request.
//   - A plan group's day budget (the breaker, in UTC days) protects the bill,
//     not the plan: once the group passes it, the group's requests wait for
//     the next day.
//   - A turn is priced call by call. A call cut off by Stop, the deadline or
//     an error pays what the provider reported (its input exactly) and at
//     least an estimate of its output (one token per 3 bytes streamed,
//     rounded up), marked Estimated, so pressing Stop is never cheaper than
//     letting the answer finish. A call that reported and streamed nothing
//     is not billed.
package usage

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/more-than-code/product-kit/server/agent"
	"github.com/more-than-code/product-kit/server/usage/price"
)

// Surfaces a row can be on.
const (
	SurfaceLLM = "llm"
	SurfaceTTS = "tts"
	SurfaceSTT = "stt"
)

// Row is one metered call.
type Row struct {
	Account string
	// Surface is SurfaceLLM, SurfaceTTS or SurfaceSTT.
	Surface string
	// Model is the model that answered.
	Model string
	// CallSite, Action and RunKey are the product's: where in the code the
	// call was made, which product action it served (such as "chat_turn"),
	// and a key that groups the rows of one request or job.
	CallSite string
	Action   string
	RunKey   string
	// Plan is the account's plan when the call ran; the breaker sums rows
	// by it.
	Plan string
	// Counts are in Anthropic's terms: Input is uncached input only, and
	// cache reads and writes are counted apart. A table whose input column
	// includes cache reads and writes (Tutored's and Briefed's usage rows,
	// the AI SDK's convention) stores Input + CacheRead + CacheWrite5m +
	// CacheWrite1h there.
	Counts price.Counts
	// Estimated is set when part of the counts was estimated (a cut-off
	// call's output).
	Estimated bool
	// CostMicroUSD is set by Meter.Record from the counts.
	CostMicroUSD int64
	At           time.Time
}

// Store is the product's usage table.
type Store interface {
	// Record stores one row.
	Record(ctx context.Context, r Row) error
	// SpentSince is the sum of an account's costs at or after since.
	SpentSince(ctx context.Context, account string, since time.Time) (int64, error)
	// GroupSpentSince is the sum of the costs of every row with that plan
	// at or after since.
	GroupSpentSince(ctx context.Context, plan string, since time.Time) (int64, error)
}

// Meter records and checks usage. Store and Prices are required. Its
// methods are safe for concurrent use when the Store's are.
type Meter struct {
	Store  Store
	Prices *price.Table
	// Log receives a line when recording fails and when a model has no
	// price of its own; nil uses slog.Default.
	Log *slog.Logger
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
}

func (m *Meter) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *Meter) log() *slog.Logger {
	if m.Log != nil {
		return m.Log
	}
	return slog.Default()
}

// Record prices r from its counts with price.Table.Meter, so an unknown
// model is never free, sets At when it is zero, and stores it. It never
// fails: a store error is logged with its kind only (the error text can
// carry data), and the row is returned as priced either way. It stores the
// row even when ctx has been cancelled, so ctx's deadline is dropped too:
// Store.Record must bound its own time.
func (m *Meter) Record(ctx context.Context, r Row) Row {
	if r.At.IsZero() {
		r.At = m.now()
	}
	cost, used, exact := m.Prices.Meter(r.Model, r.Counts, r.At)
	switch {
	case !exact && used.Model == "" && r.Counts != (price.Counts{}):
		m.log().Error("usage: no price in this unit at all, recorded at 0", "model", r.Model, "surface", r.Surface)
	case !exact && used.Model != "":
		m.log().Warn("usage: no price for model, charged at the dearest row", "model", r.Model, "charged_as", used.Model)
	}
	r.CostMicroUSD = cost
	if err := m.Store.Record(context.WithoutCancel(ctx), r); err != nil {
		m.log().Error("usage: recording failed", "kind", errorKind(err), "surface", r.Surface, "model", r.Model)
	}
	return r
}

func errorKind(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	case errors.Is(err, context.Canceled):
		return "canceled"
	}
	return "store"
}

// EstimateBytesPerToken is how many streamed bytes count as one output token
// when a cut-off call's output is estimated.
const EstimateBytesPerToken = 3

// TurnRows are the rows of a chat turn, one per model call, from base (the
// account, plan, action and the rest). A call's Model, when the provider
// named it, replaces base.Model. A cut-off call pays what the provider
// reported and at least one output token per EstimateBytesPerToken bytes
// streamed, and is marked Estimated; a call that used nothing is left out.
// The rows are not priced: pass each to Record.
func TurnRows(base Row, out agent.Outcome) []Row {
	if base.Surface == "" {
		base.Surface = SurfaceLLM
	}
	var rows []Row
	for _, c := range out.Calls {
		r := base
		if c.Model != "" {
			r.Model = c.Model
		}
		u := c.Usage
		r.Counts = price.Counts{
			Input:        u.InputTokens,
			CacheRead:    u.CacheReadTokens,
			CacheWrite5m: u.CacheWriteTokens - u.CacheWrite1hTokens,
			CacheWrite1h: u.CacheWrite1hTokens,
			Output:       u.OutputTokens,
			WebSearches:  u.WebSearches,
		}
		if c.CutOff {
			if est := (c.Bytes + EstimateBytesPerToken - 1) / EstimateBytesPerToken; est > r.Counts.Output {
				r.Counts.Output = est
			}
			r.Estimated = true
		}
		if r.Counts == (price.Counts{}) {
			continue
		}
		rows = append(rows, r)
	}
	return rows
}

// RecordTurn records TurnRows(base, out) and returns them priced.
func (m *Meter) RecordTurn(ctx context.Context, base Row, out agent.Outcome) []Row {
	rows := TurnRows(base, out)
	for i, r := range rows {
		rows[i] = m.Record(ctx, r)
	}
	return rows
}
