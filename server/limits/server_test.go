package limits_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/limits"
	"github.com/more-than-code/product-kit/server/pgdb/pgtest"
	"github.com/more-than-code/product-kit/server/signup"
)

// clock is a time the test moves.
type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func server(t *testing.T, c *clock, log *bytes.Buffer, m ...limits.Measure) *limits.Server {
	t.Helper()
	s, err := limits.NewServer(slog.New(slog.NewTextHandler(log, nil)), c.now, m...)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNewServer(t *testing.T) {
	ok := limits.Database(1, "x", func(context.Context) (int64, error) { return 0, nil })
	bad := ok
	bad.Help = ""
	for name, m := range map[string][]limits.Measure{"twice": {ok, ok}, "no help": {bad}, "no read": {{Code: "a", What: "b", Help: "c"}}} {
		if _, err := limits.NewServer(nil, nil, m...); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if s, err := limits.NewServer(nil, nil); err != nil || len(s.Summary(t.Context())) != 0 {
		t.Errorf("no measures: %v", err)
	}
}

func TestServerReadings(t *testing.T) {
	c, log := &clock{now}, &bytes.Buffer{}
	size, reads, down := int64(50), 0, error(nil)
	s := server(t, c, log, limits.Database(100, "delete usage nobody needs", func(ctx context.Context) (int64, error) {
		reads++
		if ctx.Err() != nil {
			t.Error("the reading ends with the request")
		}
		if d, ok := ctx.Deadline(); !ok || time.Until(d) > 6*time.Second {
			t.Error("the reading has no timeout")
		}
		return size, down
	}))
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	check := func(what string, after time.Duration, wantUsed int64, wantReads int, full bool) {
		t.Helper()
		c.at = c.at.Add(after)
		got := s.Summary(gone)
		if len(got) != 1 || got[0].Limit != "database_bytes" || got[0].Used != wantUsed || *got[0].Max != 100 || got[0].Help != "delete usage nobody needs" {
			t.Fatalf("%s: %+v", what, got)
		}
		if s.Full(gone, "database_bytes") != full || reads != wantReads {
			t.Errorf("%s: full %v after %d reads, want %v after %d", what, !full, reads, full, wantReads)
		}
	}
	down = errors.New("connection refused")
	if got := s.Summary(gone); len(got) != 0 || s.Full(gone, "database_bytes") {
		t.Errorf("never read: %+v", got)
	}
	down = nil
	check("first", time.Minute, 50, 2, false)
	size = 100
	check("within the minute", 59*time.Second, 50, 2, false)
	check("a minute later", time.Second, 100, 3, true)
	size, down = 0, errors.New("timeout")
	check("a failed reading keeps the last", time.Minute, 100, 4, true)
	if n := strings.Count(log.String(), "measure=database"); n != 2 {
		t.Errorf("%d failures logged, want 2", n)
	}
	if s.Full(gone, "disk") {
		t.Error("a measure nobody has is full")
	}
}

// While one caller reads, the others get the last answer.
func TestSlowReadingHoldsUpOne(t *testing.T) {
	c := &clock{now}
	started, finish := make(chan bool), make(chan int64)
	s := server(t, c, &bytes.Buffer{}, limits.Database(100, "x", func(context.Context) (int64, error) {
		started <- true
		return <-finish, nil
	}))
	done := make(chan bool)
	go func() { done <- s.Full(t.Context(), "database_bytes") }()
	<-started
	if s.Full(t.Context(), "database_bytes") {
		t.Error("full before it was read")
	}
	finish <- 100
	if !<-done || !s.Full(t.Context(), "database_bytes") {
		t.Error("not full once read")
	}
}

func TestSignUps(t *testing.T) {
	c := &clock{now}
	rule, made := signup.Rule{Mode: signup.Open, PerDay: 10}, map[time.Time]int{signup.Day(now): 10}
	s := server(t, c, &bytes.Buffer{}, limits.SignUps("raise the number on the People page", func(_ context.Context, day time.Time) (signup.Rule, int, error) {
		return rule, made[day], nil
	}))
	if got := s.Summary(t.Context()); got[0].Level != limits.Full || !got[0].ResetsAt.Equal(signup.Day(now).AddDate(0, 0, 1)) {
		t.Errorf("used up: %+v", got)
	}
	c.at = signup.Day(now).AddDate(0, 0, 1).Add(-time.Second)
	s.Summary(t.Context()) // read a second before midnight
	c.at = c.at.Add(time.Second)
	if got := s.Summary(t.Context()); got[0].Used != 0 || got[0].Level != limits.Fine {
		t.Errorf("at midnight: %+v", got)
	}
	for _, r := range []signup.Rule{{Mode: signup.Open}, {Mode: signup.Invited, PerDay: 1}, {Mode: signup.Closed}} {
		rule = r
		c.at = c.at.Add(time.Minute)
		if got := s.Summary(t.Context()); got[0].Max != nil || got[0].Level != limits.Fine {
			t.Errorf("%+v has a cap: %+v", r, got)
		}
	}
}

func TestDatabaseSize(t *testing.T) {
	pool := pgtest.Schema(t, pgtest.Config(t, "KIT_TEST_DATABASE_URL", nil))
	s := server(t, &clock{now}, &bytes.Buffer{}, limits.Database(1, "x", func(ctx context.Context) (n int64, err error) {
		err = pool.QueryRow(ctx, limits.DatabaseSizeSQL).Scan(&n)
		return n, err
	}))
	if got := s.Summary(t.Context()); len(got) != 1 || got[0].Used < 1<<20 || !s.Full(t.Context(), "database_bytes") {
		t.Errorf("database: %+v", got)
	}
}

// A product that has not set the size has no stop, so nothing may be refused.
func TestDatabaseWithoutStop(t *testing.T) {
	for _, most := range []int64{0, -1} {
		s := server(t, &clock{now}, &bytes.Buffer{}, limits.Database(most, "x", func(context.Context) (int64, error) { return 5 << 30, nil }))
		if got := s.Summary(t.Context()); got[0].Max != nil || got[0].Level != limits.Fine || s.Full(t.Context(), "database_bytes") {
			t.Errorf("a stop at %d: %+v", most, got)
		}
	}
}
