package limits_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/limits"
)

var now = time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC)

func config() limits.Config {
	return limits.Config{
		Limits: []limits.Limit{
			{Code: "records", Max: 100, Operator: 1000, Daily: true, What: "records a day", Help: "send them again after midnight UTC"},
			{Code: "projects", Max: 20, Operator: 200, What: "projects", Help: "delete one first"},
			{Code: "proposals", Max: 3, Operator: limits.None, What: "proposals", Help: "wait for a review"},
		},
		Now: func() time.Time { return now },
	}
}

func must(t *testing.T, c limits.Config) *limits.Limits {
	t.Helper()
	l, err := limits.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestNew(t *testing.T) {
	good := limits.Limit{Code: "a", Max: 1, Operator: 1, What: "a", Help: "b"}
	with := func(f func(*limits.Limit)) []limits.Limit { l := good; f(&l); return []limits.Limit{l} }
	for name, list := range map[string][]limits.Limit{
		"empty":            nil,
		"no code":          with(func(l *limits.Limit) { l.Code = "" }),
		"no what":          with(func(l *limits.Limit) { l.What = "" }),
		"no help":          with(func(l *limits.Limit) { l.Help = "" }),
		"twice":            {good, good},
		"below 0":          with(func(l *limits.Limit) { l.Max = -1 }),
		"operator forgot":  with(func(l *limits.Limit) { l.Operator = 0 }),
		"past JavaScript":  with(func(l *limits.Limit) { l.Operator = 1<<53 + 1 }),
		"none over a hill": with(func(l *limits.Limit) { l.Max = limits.None }),
	} {
		if _, err := limits.New(limits.Config{Limits: list}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	list := []limits.Limit{good}
	l := must(t, limits.Config{Limits: list})
	list[0].Max, l.List()[0].Max = 9, 9
	if got := l.List()[0]; got != good {
		t.Errorf("the list changed from outside: %+v", got)
	}
}

func TestFor(t *testing.T) {
	list := must(t, config()).List()
	for _, c := range []struct {
		limit int
		a     limits.Allowance
		want  int64
	}{
		{1, limits.Allowance{}, 20},
		{1, limits.Allowance{Factor: -3}, 20},
		{1, limits.Allowance{Factor: 3}, 60},
		{1, limits.Allowance{Factor: 10}, 200},
		{1, limits.Allowance{Factor: 11}, 200},
		{1, limits.Allowance{Factor: math.MaxInt}, 200}, // no overflow
		{1, limits.Allowance{Operator: true, Factor: 2}, 200},
		{1, limits.Allowance{Unlimited: true}, limits.None},
		{2, limits.Allowance{Factor: 10}, 30},
		{2, limits.Allowance{Operator: true}, limits.None},
	} {
		if got := list[c.limit].For(c.a); got != c.want {
			t.Errorf("%s for %+v = %d, want %d", list[c.limit].Code, c.a, got, c.want)
		}
	}
	zero := limits.Limit{Max: 0, Operator: 5}
	if a, b := zero.For(limits.Allowance{Factor: 10}), zero.For(limits.Allowance{Operator: true}); a != 0 || b != 5 {
		t.Errorf("a limit of 0: %d and %d for an operator, want 0 and 5", a, b)
	}
	if got := (limits.Limit{Max: limits.None, Operator: limits.None}).For(limits.Allowance{Factor: 3}); got != limits.None {
		t.Errorf("three times no limit = %d", got)
	}
}

func TestLevelOf(t *testing.T) {
	for _, c := range []struct {
		used, max int64
		want      limits.Level
	}{
		{0, 20, limits.Fine}, {15, 20, limits.Fine}, {16, 20, limits.Near}, {19, 20, limits.Near}, {20, 20, limits.Full}, {30, 20, limits.Full},
		{799, 1000, limits.Fine}, {2, 3, limits.Fine}, {3, 3, limits.Full}, {0, 0, limits.Full}, {1 << 60, limits.None, limits.Fine},
		{1<<53 - 1, 1 << 53, limits.Near},
	} {
		if got := limits.LevelOf(c.used, c.max); got != c.want {
			t.Errorf("LevelOf(%d, %d) = %s, want %s", c.used, c.max, got, c.want)
		}
	}
}

// store counts what the test says and records the calls.
type store struct {
	used  map[string]int64
	err   error
	calls []string
	day   time.Time
}

func (s *store) Lock(context.Context, string) error { s.calls = append(s.calls, "lock"); return s.err }
func (s *store) Used(_ context.Context, _ string, day time.Time) (map[string]int64, error) {
	s.calls, s.day = append(s.calls, "count"), day
	return s.used, nil
}

func counts(records, projects, proposals int64) *store {
	return &store{used: map[string]int64{"records": records, "projects": projects, "proposals": proposals}}
}

func TestRoom(t *testing.T) {
	l := must(t, config())
	st := counts(0, 14, 0)
	got, err := l.Room(t.Context(), st, limits.Request{Account: "ann", By: "ann", Code: "projects", Add: 2})
	if err != nil {
		t.Fatal(err)
	}
	if b, a := got.Before, got.After; b.Used != 14 || b.Level != limits.Fine || a.Used != 16 || a.Percent != 80 || a.Level != limits.Near || *a.Max != 20 || !got.Own {
		t.Errorf("added %+v", got)
	}
	if strings.Join(st.calls, " ") != "lock count" || !st.day.Equal(time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("calls %v for day %v", st.calls, st.day)
	}

	room := func(used, add int64) error {
		got, err := l.Room(t.Context(), counts(0, used, 0), limits.Request{Account: "ann", Code: "projects", Add: add})
		if got.Own {
			t.Error("a request by nobody is the account's own")
		}
		return err
	}
	for _, c := range []struct {
		used, add int64
		fits      bool
	}{{19, 1, true}, {20, 1, false}, {19, 2, false}, {0, math.MaxInt64, false}, {25, 1, false}, {25, 0, true}} {
		if err := room(c.used, c.add); (err == nil) != c.fits {
			t.Errorf("%d and %d more: %v, want fits %v", c.used, c.add, err, c.fits)
		}
	}
}

func TestRoomWithoutALimit(t *testing.T) {
	l := must(t, config())
	for _, a := range []limits.Allowance{{Operator: true}, {Unlimited: true}} {
		st := counts(0, 0, 1000)
		got, err := l.Room(t.Context(), st, limits.Request{Account: "ann", Allowance: a, Code: "proposals", Add: 1})
		if err != nil || got != (limits.Added{}) || len(st.calls) != 0 {
			t.Errorf("%+v: %+v, %v after %v", a, got, err, st.calls)
		}
	}
}

// A mistake or a failure is an error that is not a refusal, and nothing gets through.
func TestRoomErrors(t *testing.T) {
	l := must(t, config())
	ask := limits.Request{Account: "ann", Code: "projects", Add: 1}
	down := errors.New("the database is down")
	for name, c := range map[string]struct {
		change func(*limits.Request)
		store  *store
	}{
		"unknown code":  {func(r *limits.Request) { r.Code = "x" }, counts(0, 0, 0)},
		"no account":    {func(r *limits.Request) { r.Account = "" }, counts(0, 0, 0)},
		"below 0":       {func(r *limits.Request) { r.Add = -1 }, counts(0, 0, 0)},
		"lock fails":    {nil, &store{err: down}},
		"not counted":   {nil, &store{used: map[string]int64{"records": 0, "projects": 0}}},
		"counted below": {nil, counts(0, -1, 0)},
	} {
		r := ask
		if c.change != nil {
			c.change(&r)
		}
		_, err := l.Room(t.Context(), c.store, r)
		if _, _, refused := limits.Status(err); err == nil || refused {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := l.Check(ask, -5); err == nil {
		t.Error("Check with a use below 0: no error")
	}
	if got, err := l.Summary(t.Context(), counts(0, -1, 0), "ann", limits.Allowance{}); err == nil {
		t.Errorf("Summary with a use below 0: %+v", got)
	}
	if _, err := l.Room(t.Context(), &store{err: down}, ask); !errors.Is(err, down) {
		t.Errorf("lock fails: %v", err)
	}
}

func TestRefusal(t *testing.T) {
	c := config()
	c.Across = "all your organizations together"
	l := must(t, c)
	for _, c := range []struct {
		name, by, code string
		used, add      int64
		status         int
		want, message  string
	}{
		{"her own", "ann", "projects", 20, 1, 409, `{"limit":"projects","max":20,"used":20}`,
			"you are at your limit of projects, all your organizations together; delete one first"},
		{"a member's", "bob", "projects", 20, 1, 409, `{"limit":"projects"}`,
			"this organization is at its limit of projects; delete one first"},
		{"her own, too big", "ann", "projects", 17, 5, 409, `{"limit":"projects","max":20,"used":17}`,
			"this does not fit in what is left of your limit of projects, all your organizations together; delete one first"},
		{"a member's, too big", "bob", "projects", 17, 5, 409, `{"limit":"projects"}`,
			"this does not fit in what is left of this organization's limit of projects; delete one first"},
		{"a token's", "", "records", 100, 1, 429, `{"limit":"records","resetsAt":"2026-12-26T00:00:00Z"}`,
			"this organization is at its limit of records a day; send them again after midnight UTC"},
	} {
		_, err := l.Check(limits.Request{Account: "ann", By: c.by, Code: c.code, Add: c.add}, c.used)
		var r *limits.Refusal
		if !errors.As(err, &r) {
			t.Fatalf("%s: %v", c.name, err)
		}
		status, code, ok := limits.Status(err)
		if want := map[int]string{409: "limit_reached", 429: "rate_limited"}[c.status]; !ok || status != c.status || code != want {
			t.Errorf("%s: status %d %s %v", c.name, status, code, ok)
		}
		if fields, _ := json.Marshal(r.Fields()); string(fields) != c.want {
			t.Errorf("%s: fields %s, want %s", c.name, fields, c.want)
		}
		if err.Error() != c.message {
			t.Errorf("%s: %q, want %q", c.name, err, c.message)
		}
		if want := map[bool]time.Duration{true: 6 * time.Hour}[c.status == 429]; r.RetryAfter != want {
			t.Errorf("%s: retry after %v, want %v", c.name, r.RetryAfter, want)
		}
	}
	if _, _, ok := limits.Status(errors.New("other")); ok {
		t.Error("another error has a status")
	}
}

func TestSummary(t *testing.T) {
	l := must(t, config())
	st := counts(85, 21, 1)
	got, err := l.Summary(t.Context(), st, "ann", limits.Allowance{})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	want := `[{"limit":"records","used":85,"max":100,"percent":85,"level":"near","what":"records a day","help":"send them again after midnight UTC","resetsAt":"2026-12-26T00:00:00Z"},` +
		`{"limit":"projects","used":21,"max":20,"percent":105,"level":"full","what":"projects","help":"delete one first"},` +
		`{"limit":"proposals","used":1,"max":3,"percent":33,"level":"fine","what":"proposals","help":"wait for a review"}]`
	if string(b) != want {
		t.Errorf("summary\n%s\nwant\n%s", b, want)
	}
	if strings.Join(st.calls, " ") != "count" {
		t.Errorf("calls %v", st.calls)
	}
	free, err := l.Summary(t.Context(), st, "ann", limits.Allowance{Unlimited: true})
	if err != nil || free[1].Max != nil || free[1].Used != 21 || free[1].Level != limits.Fine || free[1].Percent != 0 {
		t.Errorf("without limits: %+v, %v", free, err)
	}
	if _, err := l.Summary(t.Context(), &store{}, "ann", limits.Allowance{}); err == nil {
		t.Error("nothing counted: no error")
	}
}
