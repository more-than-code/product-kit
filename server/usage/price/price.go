// Package price turns what an AI call used into what it cost, from a table
// of dated prices.
//
// A Row prices one model from a date on, in one unit: tokens (USD per
// million), characters (USD per thousand) or minutes of audio (USD per
// minute). Claude returns Anthropic's list prices; a product adds its own
// rows (speech, transcription, another provider) and its rows for a model
// replace the kit's, so a product never waits for a kit release.
//
// Amounts are whole micro-USD (a millionth of a dollar), rounded up, so a
// call that used anything never costs 0. A price change is a new dated row,
// never an edit, so a cost worked out again later gives the same answer.
//
// Two ways to price a model the table does not have:
//
//   - Cost, for reports: it answers false, and the product shows the call as
//     unpriced (Defect Drainer, SKF Cloud).
//   - Meter, for allowances: it charges the dearest row of the model's family
//     and says which row it used, so a new model id never counts as free
//     (Briefed, Tutored).
package price

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Unit is what a row charges for.
type Unit int

// The units a row can charge for.
const (
	// UnitTokens: TokenRates, USD per million tokens.
	UnitTokens Unit = iota + 1
	// UnitChars: PerThousandChars, USD per thousand characters (speech).
	UnitChars
	// UnitMinutes: PerMinute, USD per minute of audio (transcription).
	UnitMinutes
)

// TokenRates are a model's token prices, USD per million tokens, which is
// also micro-USD per token.
type TokenRates struct {
	// Input is uncached input.
	Input float64
	// CacheRead is a prompt-cache hit or refresh.
	CacheRead float64
	// CacheWrite5m and CacheWrite1h are writes to the 5-minute and the
	// 1-hour prompt cache.
	CacheWrite5m float64
	CacheWrite1h float64
	// Output includes reasoning tokens, which providers bill as output.
	Output float64
	// PerThousandSearches is USD per thousand server-side web searches.
	PerThousandSearches float64
}

// Row prices one model from From on.
type Row struct {
	// Model is the model id; Normalize is applied to it.
	Model string
	// From is when the row starts to apply; the zero time is always. The
	// row with the latest From at or before a call's time prices it.
	From time.Time
	Unit Unit
	// Tokens, when Unit is UnitTokens.
	Tokens TokenRates
	// LongOver, when above 0, is a long-prompt tier: a call whose prompt
	// (input, cache reads and cache writes together) is over LongOver tokens
	// is priced at Long for all of its tokens. Anthropic prices Claude Haiku
	// 5.5 this way, per request, so price each model call on its own.
	LongOver int64
	Long     TokenRates
	// PerThousandChars, when Unit is UnitChars.
	PerThousandChars float64
	// PerMinute, when Unit is UnitMinutes.
	PerMinute float64
}

// Counts are what one call used, in the provider's own terms. Token counts
// do not overlap: Input is the uncached input only, as Anthropic reports it
// (a count that includes cache reads and writes, as the AI SDK gives it, has
// them taken out first). Negative counts are read as 0.
type Counts struct {
	Input        int64
	CacheRead    int64
	CacheWrite5m int64
	CacheWrite1h int64
	Output       int64
	WebSearches  int64
	// Chars is the characters spoken, for a UnitChars row.
	Chars int64
	// Audio is the audio transcribed, for a UnitMinutes row.
	Audio time.Duration
}

// Prompt is the call's prompt length, the figure a long-prompt tier reads.
func (c Counts) Prompt() int64 {
	return pos(c.Input) + pos(c.CacheRead) + pos(c.CacheWrite5m) + pos(c.CacheWrite1h)
}

// unit is the unit the counts are in, or 0 when they are all zero.
func (c Counts) unit() Unit {
	switch {
	case c.Prompt() > 0 || c.Output > 0 || c.WebSearches > 0:
		return UnitTokens
	case c.Chars > 0:
		return UnitChars
	case c.Audio > 0:
		return UnitMinutes
	}
	return 0
}

// Cost is what counts cost at r, in whole micro-USD rounded up. Only the
// counts of r's unit are read.
func (r Row) Cost(c Counts) int64 {
	var micro float64
	switch r.Unit {
	case UnitTokens:
		t := r.Tokens
		if r.LongOver > 0 && c.Prompt() > r.LongOver {
			t = r.Long
		}
		micro = float64(pos(c.Input))*t.Input +
			float64(pos(c.CacheRead))*t.CacheRead +
			float64(pos(c.CacheWrite5m))*t.CacheWrite5m +
			float64(pos(c.CacheWrite1h))*t.CacheWrite1h +
			float64(pos(c.Output))*t.Output +
			float64(pos(c.WebSearches))*t.PerThousandSearches*1e3
	case UnitChars:
		micro = float64(pos(c.Chars)) * r.PerThousandChars * 1e3
	case UnitMinutes:
		if c.Audio > 0 {
			micro = c.Audio.Seconds() * r.PerMinute * 1e6 / 60
		}
	}
	return roundUp(micro)
}

// roundUp rounds micro-USD up to a whole number, after dropping float noise
// below a thousandth, so 3.0000000001 is 3 and 3.2 is 4.
func roundUp(micro float64) int64 {
	if micro <= 0 {
		return 0
	}
	return int64(math.Ceil(math.Round(micro*1e3) / 1e3))
}

func pos(n int64) int64 {
	if n < 0 {
		return 0
	}
	return n
}

// suffix is what a model id may carry beyond the id a table keys: a context
// marker such as "[1m]" or a dated snapshot such as "-20251001".
var suffix = regexp.MustCompile(`(\[[^\]]*\]|-\d{8})$`)

// Normalize is the id a table keys a model by: lower case, with any dated
// snapshot suffix and context marker removed ("claude-opus-4-8[1m]" and
// "claude-haiku-4-5-20251001" are "claude-opus-4-8" and "claude-haiku-4-5").
func Normalize(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	for {
		next := suffix.ReplaceAllString(m, "")
		if next == m {
			return m
		}
		m = next
	}
}

// prefix is a normalized id up to its nth dash, or the whole id when it has
// fewer: n 1 is the family ("claude", "gpt"), n 2 the line ("claude-haiku",
// "gpt-5.6"). Meter looks for a fallback in the line, then the family.
func prefix(model string, n int) string {
	i := 0
	for j, ch := range model {
		if ch == '-' {
			i++
			if i == n {
				return model[:j]
			}
		}
	}
	return model
}

// Table is a set of price rows. It is safe for concurrent use.
type Table struct {
	rows map[string][]Row // by normalized model, oldest From first
}

// New builds a table from lists of rows, such as New(price.Claude(),
// productRows). A model in a later list takes all its rows from that list,
// replacing an earlier list's. It refuses a row with no model, no or an
// unknown unit, a negative or non-finite rate, a long-prompt tier with no
// rates, a model with two units, or two rows of one model from the same
// time. A model whose rows all start in the future is unpriced until then.
func New(lists ...[]Row) (*Table, error) {
	t := &Table{rows: map[string][]Row{}}
	for _, list := range lists {
		own := map[string][]Row{}
		for i, r := range list {
			r.Model = Normalize(r.Model)
			if err := check(r); err != nil {
				return nil, fmt.Errorf("price: row %d (%q): %w", i, r.Model, err)
			}
			for _, o := range own[r.Model] {
				if o.Unit != r.Unit {
					return nil, fmt.Errorf("price: row %d (%q): a model has one unit", i, r.Model)
				}
				if o.From.Equal(r.From) {
					return nil, fmt.Errorf("price: row %d (%q): two rows from %s", i, r.Model, r.From.Format(time.RFC3339))
				}
			}
			own[r.Model] = append(own[r.Model], r)
		}
		for m, rows := range own {
			sort.Slice(rows, func(i, j int) bool { return rows[i].From.Before(rows[j].From) })
			t.rows[m] = rows
		}
	}
	return t, nil
}

func check(r Row) error {
	if r.Model == "" {
		return errors.New("no model")
	}
	if r.Unit < UnitTokens || r.Unit > UnitMinutes {
		return errors.New("no unit")
	}
	if r.LongOver < 0 {
		return errors.New("negative LongOver")
	}
	if r.LongOver > 0 && r.Long == (TokenRates{}) {
		return errors.New("a LongOver with no Long rates")
	}
	for _, v := range []float64{
		r.Tokens.Input, r.Tokens.CacheRead, r.Tokens.CacheWrite5m, r.Tokens.CacheWrite1h, r.Tokens.Output, r.Tokens.PerThousandSearches,
		r.Long.Input, r.Long.CacheRead, r.Long.CacheWrite5m, r.Long.CacheWrite1h, r.Long.Output, r.Long.PerThousandSearches,
		r.PerThousandChars, r.PerMinute,
	} {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			return errors.New("a rate is negative or not a number")
		}
	}
	return nil
}

// Lookup is the row that prices model at time at, and false when the table
// has none for it then.
func (t *Table) Lookup(model string, at time.Time) (Row, bool) {
	return t.lookup(Normalize(model), at)
}

func (t *Table) lookup(model string, at time.Time) (Row, bool) {
	var out Row
	ok := false
	for _, r := range t.rows[model] {
		if r.From.After(at) {
			break
		}
		out, ok = r, true
	}
	return out, ok
}

// Cost is what model's call cost at time at, for reports. A model the table
// does not have costs 0 and answers false: show it as unpriced.
func (t *Table) Cost(model string, c Counts, at time.Time) (microUSD int64, priced bool) {
	r, ok := t.Lookup(model, at)
	if !ok {
		return 0, false
	}
	return r.Cost(c), true
}

// Meter is what model's call cost at time at, for allowances. A model the
// table does not have is charged as the row in the counts' unit that makes
// this call dearest, from the model's line (the id up to its second dash,
// such as "claude-haiku"), else its family (up to the first dash, such as
// "claude"), else the whole table; exact is false then, and the product
// logs it. used is the row that priced the call; it is the zero Row when the
// table has no row in that unit.
func (t *Table) Meter(model string, c Counts, at time.Time) (microUSD int64, used Row, exact bool) {
	m := Normalize(model)
	if r, ok := t.lookup(m, at); ok {
		return r.Cost(c), r, true
	}
	u := c.unit()
	if u == 0 {
		return 0, Row{}, false
	}
	var best [3]Row // in the line, in the family, anywhere
	var cost [3]int64
	for _, name := range t.models() {
		r, ok := t.lookup(name, at)
		if !ok || r.Unit != u {
			continue
		}
		v := r.Cost(c)
		for i, match := range []bool{prefix(name, 2) == prefix(m, 2), prefix(name, 1) == prefix(m, 1), true} {
			if match && (best[i].Model == "" || v > cost[i]) {
				best[i], cost[i] = r, v
			}
		}
	}
	for i := range best {
		if best[i].Model != "" {
			return cost[i], best[i], false
		}
	}
	return 0, Row{}, false
}

// models lists the table's models in order, so a tie between two dearest
// rows always goes the same way.
func (t *Table) models() []string {
	out := make([]string, 0, len(t.rows))
	for m := range t.rows {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}
