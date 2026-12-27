package limits

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/signup"
)

const (
	// readingAge is how old a reading may be.
	readingAge = time.Minute
	// readTimeout is for one reading.
	readTimeout = 5 * time.Second
)

// Measure is something of the server's own that can fill up, which the product reads itself: its
// database, today's sign-ups, a file store. A host's memory and disk are for the tool that watches the host.
type Measure struct {
	// Code, Daily, What and Help are as a Limit's.
	Code       string
	Daily      bool
	What, Help string
	// Read is how much is used and how much there may be, or None. day is the start of today in UTC.
	Read func(ctx context.Context, day time.Time) (used, most int64, err error)
}

// DatabaseSizeSQL is the size in bytes of the database the product is connected to. Other products may
// share the database, so it is their size too.
const DatabaseSizeSQL = `SELECT pg_database_size(current_database())`

// Database measures the product's database against most, the size at which the product stops taking
// data; 0 or less means it never does. size runs DatabaseSizeSQL.
func Database(most int64, help string, size func(ctx context.Context) (int64, error)) Measure {
	if most <= 0 {
		most = None
	}
	return Measure{Code: "database_bytes", What: "database space", Help: help,
		Read: func(ctx context.Context, _ time.Time) (int64, int64, error) {
			n, err := size(ctx)
			return n, most, err
		}}
}

// SignUps measures today's new accounts against the cap of package signup. facts reads the rule and
// how many accounts were made since day.
func SignUps(help string, facts func(ctx context.Context, day time.Time) (rule signup.Rule, today int, err error)) Measure {
	return Measure{Code: "signups", Daily: true, What: "new accounts today", Help: help,
		Read: func(ctx context.Context, day time.Time) (int64, int64, error) {
			rule, today, err := facts(ctx, day)
			if rule.Mode != signup.Open || rule.PerDay <= 0 {
				return int64(today), None, err
			}
			return int64(today), int64(rule.PerDay), err
		}}
}

// Server is the product's measures of itself, each read at most once a minute. Show them to operators
// only (package operator). Safe for concurrent use.
type Server struct {
	log    *slog.Logger
	now    func() time.Time
	gauges []*gauge
}

// gauge is a Measure and its last reading.
type gauge struct {
	Measure

	mu   sync.Mutex // never held while it is read
	at   time.Time  // when the last reading started
	last *Use       // nil before the first that succeeded
}

// NewServer checks the measures. A reading that fails is written to log, nil for slog.Default; now nil
// is time.Now.
func NewServer(log *slog.Logger, now func() time.Time, measures ...Measure) (*Server, error) {
	if log == nil {
		log = slog.Default()
	}
	if now == nil {
		now = time.Now
	}
	s := &Server{log: log, now: now}
	seen := map[string]bool{}
	for _, m := range measures {
		if m.Code == "" || m.What == "" || m.Help == "" || m.Read == nil || seen[m.Code] {
			return nil, fmt.Errorf("limits: measure %q needs a Code of its own, What, Help and Read", m.Code)
		}
		seen[m.Code] = true
		s.gauges = append(s.gauges, &gauge{Measure: m})
	}
	return s, nil
}

// Summary is how full each measure is, in the order given to NewServer. One that was never read is
// left out.
func (s *Server) Summary(ctx context.Context) []Use {
	out := []Use{}
	for _, g := range s.gauges {
		if u := s.read(ctx, g); u != nil {
			out = append(out, *u)
		}
	}
	return out
}

// Full reports whether a measure is Full, for refusing more. It never fails a request: a measure that
// cannot be read keeps its last answer, and one that was never read, or is not known, is not full.
func (s *Server) Full(ctx context.Context, code string) bool {
	for _, g := range s.gauges {
		if g.Code == code {
			u := s.read(ctx, g)
			return u != nil && u.Level == Full
		}
	}
	return false
}

// read is the last reading, or a new one when it is too old. The caller that finds it too old reads it;
// the others go by the last one meanwhile, so a slow reading holds up one.
func (s *Server) read(ctx context.Context, g *gauge) *Use {
	now := s.now()
	g.mu.Lock()
	last := g.last
	if last != nil && last.ResetsAt != nil && !now.Before(*last.ResetsAt) {
		last, g.last, g.at = nil, nil, time.Time{} // yesterday's
	}
	stale := g.at.IsZero() || now.Sub(g.at) >= readingAge
	if stale {
		g.at = now
	}
	g.mu.Unlock()
	if !stale {
		return last
	}
	// Not the request's own end: a caller that hangs up must not leave it unread.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readTimeout)
	defer cancel()
	used, most, err := g.Read(ctx, day(now))
	if err == nil && (used < 0 || most < 0) {
		err = errors.New("a number below 0")
	}
	if err != nil {
		s.log.ErrorContext(ctx, "limits: a measure could not be read", "measure", g.Code, "err", err)
		return last
	}
	u := use(Limit{Code: g.Code, Daily: g.Daily, What: g.What, Help: g.Help}, used, most, now)
	g.mu.Lock()
	g.last = &u
	g.mu.Unlock()
	return &u
}
