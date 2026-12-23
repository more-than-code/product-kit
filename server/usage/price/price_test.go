package price

import (
	"strings"
	"testing"
	"time"
)

// The Claude rows as printed on Anthropic's pricing page on 2026-12-23:
// base input, 5m cache write, 1h cache write, cache hit, output.
func TestClaudeMatchesPricingPage(t *testing.T) {
	page := map[string][5]float64{
		"claude-fable-5-2":  {8, 10, 16, 0.20, 40},
		"claude-mythos-5-2": {8, 10, 16, 0.20, 40},
		"claude-fable-5-1":  {10, 12.50, 20, 0.25, 50},
		"claude-mythos-5-1": {10, 12.50, 20, 0.25, 50},
		"claude-fable-5":    {10, 12.50, 20, 1, 50},
		"claude-mythos-5":   {10, 12.50, 20, 1, 50},
		"claude-opus-5-6":   {4, 5, 8, 0.20, 20},
		"claude-opus-5-5":   {4, 5, 8, 0.20, 20},
		"claude-opus-5":     {5, 6.25, 10, 0.50, 25},
		"claude-opus-4-8":   {5, 6.25, 10, 0.50, 25},
		"claude-opus-4-7":   {5, 6.25, 10, 0.50, 25},
		"claude-opus-4-6":   {5, 6.25, 10, 0.50, 25},
		"claude-opus-4-5":   {5, 6.25, 10, 0.50, 25},
		"claude-sonnet-5-6": {2, 2.50, 4, 0.10, 10},
		"claude-sonnet-5-5": {2, 2.50, 4, 0.10, 10},
		"claude-sonnet-5":   {2, 2.50, 4, 0.20, 10},
		"claude-sonnet-4-6": {3, 3.75, 6, 0.30, 15},
		"claude-haiku-5-5":  {0.10, 0.125, 0.20, 0.01, 0.50},
		"claude-haiku-4-5":  {1, 1.25, 2, 0.10, 5},
	}
	rows := Claude()
	if len(rows) != len(page) {
		t.Fatalf("Claude() has %d rows, the page %d", len(rows), len(page))
	}
	for _, r := range rows {
		want, ok := page[r.Model]
		if !ok {
			t.Errorf("%s is not on the page", r.Model)
			continue
		}
		got := [5]float64{r.Tokens.Input, r.Tokens.CacheWrite5m, r.Tokens.CacheWrite1h, r.Tokens.CacheRead, r.Tokens.Output}
		if got != want {
			t.Errorf("%s = %v, page %v", r.Model, got, want)
		}
		if r.Unit != UnitTokens || r.Tokens.PerThousandSearches != 10 || !r.From.IsZero() {
			t.Errorf("%s: unit %d, searches %v, from %v", r.Model, r.Unit, r.Tokens.PerThousandSearches, r.From)
		}
	}
	h := rows[len(rows)-2]
	long := [5]float64{h.Long.Input, h.Long.CacheWrite5m, h.Long.CacheWrite1h, h.Long.CacheRead, h.Long.Output}
	if h.Model != "claude-haiku-5-5" || h.LongOver != 100_000 || long != [5]float64{0.50, 0.625, 1, 0.05, 2.50} {
		t.Errorf("Haiku 5.5 long prompts: over %d, %v", h.LongOver, long)
	}
	rows[0].Model = "changed"
	if Claude()[0].Model != "claude-fable-5-2" {
		t.Error("Claude() shares its slice")
	}
}

func mustTable(t *testing.T, lists ...[]Row) *Table {
	t.Helper()
	tb, err := New(lists...)
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func TestCost(t *testing.T) {
	tb := mustTable(t, Claude(), []Row{
		{Model: "gpt-4o-mini-tts", Unit: UnitChars, PerThousandChars: 0.0167},
		{Model: "whisper-1", Unit: UnitMinutes, PerMinute: 0.006},
	})
	at := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		model string
		c     Counts
		want  int64
	}{
		{"nothing used", "claude-opus-5-5", Counts{}, 0},
		// 1000*2 + 500*10 = 7000 micro-USD.
		{"input and output", "claude-sonnet-5-5", Counts{Input: 1000, Output: 500}, 7000},
		// Each kind at its own rate: 10*4 + 1000*0.20 + 100*5 + 100*8 + 10*20 + 2 searches*10000.
		{"every kind", "claude-opus-5-5", Counts{Input: 10, CacheRead: 1000, CacheWrite5m: 100, CacheWrite1h: 100, Output: 10, WebSearches: 2}, 40 + 200 + 500 + 800 + 200 + 20000},
		// 40 + 200 + 500 + 800 + 200, and half of that for Sonnet; then the searches.
		{"Opus 5.6", "claude-opus-5-6", Counts{Input: 10, CacheRead: 1000, CacheWrite5m: 100, CacheWrite1h: 100, Output: 10, WebSearches: 2}, 1740 + 20000},
		{"Opus 5.6 dated", "claude-opus-5-6-20261201", Counts{Input: 10, CacheRead: 1000, CacheWrite5m: 100, CacheWrite1h: 100, Output: 10, WebSearches: 2}, 1740 + 20000},
		{"Opus 5.6 with the 1M suffix", "claude-opus-5-6[1m]", Counts{Input: 10, CacheRead: 1000, CacheWrite5m: 100, CacheWrite1h: 100, Output: 10, WebSearches: 2}, 1740 + 20000},
		{"Sonnet 5.6", "claude-sonnet-5-6", Counts{Input: 10, CacheRead: 1000, CacheWrite5m: 100, CacheWrite1h: 100, Output: 10, WebSearches: 2}, 870 + 20000},
		{"Sonnet 5.6 dated with the 1M suffix", "claude-sonnet-5-6-20261201[1m]", Counts{Input: 10, CacheRead: 1000, CacheWrite5m: 100, CacheWrite1h: 100, Output: 10, WebSearches: 2}, 870 + 20000},
		// 1 cache-read token of Sonnet 5.5 is 0.1 micro-USD: rounded up.
		{"rounds up", "claude-sonnet-5-5", Counts{CacheRead: 1}, 1},
		// 30 Haiku 5.5 input tokens at 0.10 are 3, not 3.0000000000000004 rounded up to 4.
		{"no float noise", "claude-haiku-5-5", Counts{Input: 30}, 3},
		{"negative counts read as 0", "claude-sonnet-5-5", Counts{Input: -5, Output: 1}, 10},
		// Exactly 100,000 is not over: 100000*0.10 = 10000.
		{"Haiku at the threshold", "claude-haiku-5-5", Counts{Input: 60_000, CacheRead: 40_000}, 6000 + 400},
		// Over it, every token takes the long price: 60000*0.5 + 40001*0.05 + 100*2.5.
		{"Haiku over the threshold", "claude-haiku-5-5", Counts{Input: 60_000, CacheRead: 40_001, Output: 100}, 30000 + 2001 + 250},
		{"dated id and marker", "Claude-Opus-4-8-20260101[1m]", Counts{Output: 1}, 25},
		// 1500 chars at $0.0167 per thousand = 25050 micro-USD.
		{"characters", "gpt-4o-mini-tts", Counts{Chars: 1500}, 25050},
		// 90 s at $0.006 a minute = 9000 micro-USD.
		{"minutes", "whisper-1", Counts{Audio: 90 * time.Second}, 9000},
		{"other units ignored", "whisper-1", Counts{Input: 1000}, 0},
	}
	for _, tc := range cases {
		got, ok := tb.Cost(tc.model, tc.c, at)
		if !ok || got != tc.want {
			t.Errorf("%s: Cost = %d, %v; want %d, true", tc.name, got, ok, tc.want)
		}
	}
	if got, ok := tb.Cost("claude-opus-9", Counts{Input: 1}, at); ok || got != 0 {
		t.Errorf("unknown model: Cost = %d, %v; want 0, false", got, ok)
	}
}

func TestDatedRowsAndProductRowsWin(t *testing.T) {
	change := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	tb := mustTable(t, Claude(), []Row{
		{Model: "claude-haiku-5-5", Unit: UnitTokens, Tokens: TokenRates{Input: 1, Output: 1}},
		{Model: "gemini-3.6-flash", From: change, Unit: UnitTokens, Tokens: TokenRates{Input: 1.5, Output: 7.5}},
		{Model: "gemini-3.6-flash", Unit: UnitTokens, Tokens: TokenRates{Input: 0.75, Output: 3.75}},
	})
	before, after := change.Add(-time.Second), change
	if got, _ := tb.Cost("gemini-3.6-flash", Counts{Input: 4}, before); got != 3 {
		t.Errorf("before the change = %d, want 3", got)
	}
	if got, _ := tb.Cost("gemini-3.6-flash", Counts{Input: 4}, after); got != 6 {
		t.Errorf("from the change = %d, want 6", got)
	}
	// The product's row replaces the kit's, long tier included.
	r, ok := tb.Lookup("claude-haiku-5-5", after)
	if !ok || r.Tokens.Input != 1 || r.LongOver != 0 {
		t.Errorf("product row = %+v, %v", r, ok)
	}
	if got, _ := tb.Cost("claude-haiku-5-5", Counts{Input: 200_000}, after); got != 200_000 {
		t.Errorf("product Haiku = %d, want 200000", got)
	}
	// A row from after the call does not price it.
	tb2 := mustTable(t, []Row{{Model: "m-1", From: change, Unit: UnitTokens, Tokens: TokenRates{Input: 1}}})
	if _, ok := tb2.Cost("m-1", Counts{Input: 1}, before); ok {
		t.Error("a row from the future priced a call")
	}
}

func TestMeter(t *testing.T) {
	tb := mustTable(t, Claude(), []Row{
		{Model: "gpt-5.6-luna", Unit: UnitTokens, Tokens: TokenRates{Input: 0.2, Output: 1.2}},
		{Model: "gpt-5.6-terra", Unit: UnitTokens, Tokens: TokenRates{Input: 2, Output: 12}},
		{Model: "gpt-4o-mini-tts", Unit: UnitChars, PerThousandChars: 0.0167},
		{Model: "whisper-1", Unit: UnitMinutes, PerMinute: 0.006},
	})
	at := time.Now()
	cases := []struct {
		name, model string
		c           Counts
		want        int64
		used        string
		exact       bool
	}{
		{"known", "claude-sonnet-5-5", Counts{Output: 1}, 10, "claude-sonnet-5-5", true},
		// The dearest row of the line for this call; ties go to the first by name.
		{"unknown Opus stays in its line", "claude-opus-9", Counts{Output: 1}, 25, "claude-opus-4-5", false},
		// 1M in and 100k out: Haiku 4.5 ($1.50) is dearer than Haiku 5.5 at its long price ($0.75).
		{"unknown Haiku stays in its line", "claude-haiku-6", Counts{Input: 1_000_000, Output: 100_000}, 1_500_000, "claude-haiku-4-5", false},
		// No claude-zeta line: the dearest Claude row (Fable 5, 5.1 and their Mythos twins tie).
		{"unknown Claude line", "claude-zeta-1", Counts{Output: 1}, 50, "claude-fable-5", false},
		{"unknown gpt stays in its family", "gpt-7", Counts{Output: 1}, 12, "gpt-5.6-terra", false},
		{"unknown family takes the dearest of the unit", "gemini-4", Counts{Output: 1}, 50, "claude-fable-5", false},
		{"unknown speech model", "tts-9", Counts{Chars: 1000}, 16700, "gpt-4o-mini-tts", false},
		{"unknown transcription model", "gpt-transcribe-9", Counts{Audio: time.Minute}, 6000, "whisper-1", false},
		{"unknown and nothing used", "claude-opus-9", Counts{}, 0, "", false},
	}
	for _, tc := range cases {
		got, used, exact := tb.Meter(tc.model, tc.c, at)
		if got != tc.want || used.Model != tc.used || exact != tc.exact {
			t.Errorf("%s: Meter = %d, %q, %v; want %d, %q, %v", tc.name, got, used.Model, exact, tc.want, tc.used, tc.exact)
		}
	}
	empty := mustTable(t)
	if got, used, exact := empty.Meter("claude-opus-9", Counts{Input: 1}, at); got != 0 || used.Model != "" || exact {
		t.Errorf("empty table: Meter = %d, %q, %v", got, used.Model, exact)
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"claude-opus-5-5":                "claude-opus-5-5",
		" Claude-Opus-4-8[1m] ":          "claude-opus-4-8",
		"claude-haiku-4-5-20251001":      "claude-haiku-4-5",
		"claude-sonnet-4-6-20260101[1m]": "claude-sonnet-4-6",
		"gpt-5.6-luna":                   "gpt-5.6-luna",
		"claude-opus-5-5-2026":           "claude-opus-5-5-2026",
	} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNewRefuses(t *testing.T) {
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	tok := TokenRates{Input: 1}
	cases := []struct {
		name string
		rows []Row
		want string
	}{
		{"no model", []Row{{Unit: UnitTokens}}, "no model"},
		{"no unit", []Row{{Model: "m"}}, "no unit"},
		{"bad unit", []Row{{Model: "m", Unit: 9}}, "no unit"},
		{"negative rate", []Row{{Model: "m", Unit: UnitTokens, Tokens: TokenRates{Output: -1}}}, "negative"},
		{"negative long rate", []Row{{Model: "m", Unit: UnitTokens, LongOver: 1, Long: TokenRates{Input: -1}}}, "negative"},
		{"negative LongOver", []Row{{Model: "m", Unit: UnitTokens, LongOver: -1}}, "LongOver"},
		{"long tier with no rates", []Row{{Model: "m", Unit: UnitTokens, Tokens: tok, LongOver: 100}}, "no Long"},
		{"two units", []Row{{Model: "m", Unit: UnitTokens, Tokens: tok}, {Model: "m", From: day, Unit: UnitChars}}, "one unit"},
		{"same time", []Row{{Model: "m", Unit: UnitTokens}, {Model: "M[1m]", Unit: UnitTokens}}, "two rows"},
	}
	for _, tc := range cases {
		if _, err := New(tc.rows); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	// One model in two lists is a replacement, not a clash.
	if _, err := New([]Row{{Model: "m", Unit: UnitTokens}}, []Row{{Model: "m", Unit: UnitChars}}); err != nil {
		t.Errorf("replacement refused: %v", err)
	}
}
