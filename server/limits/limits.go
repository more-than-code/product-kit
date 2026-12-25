// Package limits is how much an account may keep: a named list of limits, how much of each one
// account may have, the check before something is added, one refusal, and a summary with levels.
//
// The numbers, the counting and the lock are the product's. The account is whatever id the product
// passes in; the family's rule is that it is a person, and that an organization uses the allowance of
// the owner who pays for it, so that nobody gets around a limit by making more organizations.
//
// It is not a flood guard (package ratelimit) and not the AI allowance (package usage).
package limits

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"
)

// None as a Limit's number means no limit.
const None = math.MaxInt64

// maxNumber is the largest number a Limit takes: JavaScript reads it exactly.
const maxNumber = 1 << 53

// Limit is one thing an account may have only so much of.
type Limit struct {
	// Code names it in answers, such as "projects": part of the product's API, so never change one.
	Code string
	// Max is the normal amount. Operator is an operator's, and the most a Factor gives anyone: at
	// least Max. Write Max again where operators have no more. Either may be None.
	Max, Operator int64
	// Daily is for what is counted a UTC day and starts again at midnight.
	Daily bool
	// What is what it counts, as the refusal ends "at your limit of <What>": "projects".
	What string
	// Help is what makes room, as a clause: "delete one first".
	Help string
}

// For is how much of it an account may have, or None.
func (l Limit) For(a Allowance) int64 {
	factor := int64(max(a.Factor, 1))
	switch {
	case a.Unlimited:
		return None
	case a.Operator || l.Max > 0 && factor > l.Operator/l.Max:
		return l.Operator
	}
	return l.Max * factor
}

// Allowance is what decides how much an account may have.
type Allowance struct {
	// Operator is one of the product's operators (package operator).
	Operator bool
	// Factor multiplies the normal amounts, as an operator gave it to this account. 0 is 1.
	Factor int
	// Unlimited turns every limit off, for a server that runs without limits.
	Unlimited bool
}

// Counter is the product's counting of its own tables.
type Counter interface {
	// Used is how much of each limit the account has used, by Code, with an entry for every limit in
	// the product's list. day is the start of today in UTC, for the Daily ones.
	Used(ctx context.Context, account string, day time.Time) (map[string]int64, error)
}

// Store is a Counter in the transaction that adds something. Run that transaction at read committed,
// Postgres's default: at repeatable read the count misses what was added while it waited for the lock.
type Store interface {
	Counter
	// Lock keeps every other addition to the account waiting until the transaction ends: two at once
	// must not both be the last that fits. An advisory lock or the account's own row does it.
	Lock(ctx context.Context, account string) error
}

// Config is what New needs.
type Config struct {
	// Limits is the list, in the order of the summary.
	Limits []Limit
	// Across ends the owner's refusal after What when several things share one allowance, such as "all
	// your organizations together". Optional.
	Across string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Limits is a product's list of limits. Safe for concurrent use.
type Limits struct {
	list   []Limit
	byCode map[string]Limit
	across string
	now    func() time.Time
}

// New checks the list. Call it at start: an error is a mistake in the list.
func New(c Config) (*Limits, error) {
	s := &Limits{list: append([]Limit(nil), c.Limits...), byCode: map[string]Limit{}, across: c.Across, now: c.Now}
	if s.now == nil {
		s.now = time.Now
	}
	if len(s.list) == 0 {
		return nil, errors.New("limits: the list is empty")
	}
	for _, l := range s.list {
		_, twice := s.byCode[l.Code]
		switch {
		case l.Code == "" || l.What == "" || l.Help == "":
			return nil, fmt.Errorf("limits: limit %q needs a Code, What and Help", l.Code)
		case twice:
			return nil, fmt.Errorf("limits: %q is in the list twice", l.Code)
		case !valid(l.Max) || !valid(l.Operator) || l.Operator < l.Max:
			return nil, fmt.Errorf("limits: %q needs 0 <= Max <= Operator, each at most 2^53 or None", l.Code)
		}
		s.byCode[l.Code] = l
	}
	return s, nil
}

func valid(n int64) bool { return n == None || n >= 0 && n <= maxNumber }

// List is the product's limits, in order.
func (s *Limits) List() []Limit { return append([]Limit(nil), s.list...) }

// Request asks for room to add something.
type Request struct {
	// Account is whose allowance it uses, and Allowance what decides how much that is.
	Account   string
	Allowance Allowance
	// By is the account that asks. Only when it is Account does a refusal say how much is used: a
	// member of an organization, or a token that speaks for one ("" here), must not learn what its
	// owner has elsewhere. So leave it empty too for a connection that covers only part of the
	// account, such as some of its projects: the numbers add up all of it.
	By string
	// Code is the limit, and Add how much more of it: 0 always fits. For a replacement it is the
	// difference, or 0 when the new one is smaller.
	Code string
	Add  int64
}

// Added is an account's use of one limit before and after an addition that fits. It is zero when the
// account has no such limit.
type Added struct {
	Before, After Use
	// Own: the account itself asked. When false, show Before and After to nobody: they add up everything
	// on the account's allowance.
	Own bool

	across string
}

// Room locks the account's allowance, counts, and refuses with a *Refusal when Add does not fit. Call
// it in the transaction that adds, after every other lock and before the addition. With no limit for
// the account it neither locks nor counts.
func (s *Limits) Room(ctx context.Context, store Store, r Request) (Added, error) {
	most, err := s.ask(r)
	if err != nil || most == None {
		return Added{}, err
	}
	if err := store.Lock(ctx, r.Account); err != nil {
		return Added{}, err
	}
	now := s.now() // after the lock, which may have waited past midnight
	used, err := s.used(ctx, store, r.Account, now)
	if err != nil {
		return Added{}, err
	}
	return s.fits(r, used[r.Code], most, now)
}

// Check is Room for a use the product has counted already, with no lock: for a busy path where a
// little over the limit does no harm. With Add 1 it refuses only once the limit is reached, so the
// addition that crosses it is still taken.
func (s *Limits) Check(r Request, used int64) (Added, error) {
	most, err := s.ask(r)
	if err != nil || most == None {
		return Added{}, err
	}
	return s.fits(r, used, most, s.now())
}

// ask is how much the account may have.
func (s *Limits) ask(r Request) (int64, error) {
	l, ok := s.byCode[r.Code]
	if !ok {
		return 0, fmt.Errorf("limits: no limit %q", r.Code)
	}
	if r.Account == "" || r.Add < 0 {
		return 0, fmt.Errorf("limits: a request for %q needs an account and nothing below 0 to add", r.Code)
	}
	return l.For(r.Allowance), nil
}

func (s *Limits) fits(r Request, used, most int64, now time.Time) (Added, error) {
	l := s.byCode[r.Code]
	if used < 0 {
		return Added{}, fmt.Errorf("limits: a use of %q below 0", r.Code)
	}
	own := r.By == r.Account
	if r.Add > 0 && used > most-r.Add {
		f := &Refusal{Limit: l, Own: own, Used: used, Max: most, across: s.across}
		if l.Daily {
			f.ResetsAt = nextDay(now)
			f.RetryAfter = f.ResetsAt.Sub(now)
		}
		return Added{}, f
	}
	return Added{Before: use(l, used, most, now), After: use(l, used+r.Add, most, now), Own: own, across: s.across}, nil
}

// used is the product's count, with every limit in it.
func (s *Limits) used(ctx context.Context, c Counter, account string, now time.Time) (map[string]int64, error) {
	used, err := c.Used(ctx, account, day(now))
	if err != nil {
		return nil, err
	}
	for _, l := range s.list {
		if n, ok := used[l.Code]; !ok || n < 0 {
			return nil, fmt.Errorf("limits: the product did not count %q", l.Code)
		}
	}
	return used, nil
}

func day(now time.Time) time.Time     { return now.UTC().Truncate(24 * time.Hour) }
func nextDay(now time.Time) time.Time { return day(now).Add(24 * time.Hour) }

// Level is how near a limit is.
type Level string

// The levels, the same on a page, in an email and for an agent.
const (
	Fine Level = "fine"
	Near Level = "near" // NearPercent used
	Full Level = "full"
)

// NearPercent is from how much of a limit used it is Near.
const NearPercent = 80

// LevelOf is the level of used out of most, which may be None. A most of 0 is Full.
func LevelOf(used, most int64) Level {
	switch {
	case used >= most:
		return Full
	case percent(used, most) >= NearPercent:
		return Near
	}
	return Fine
}

// percent is rounded down, so it says 100 only when the limit is reached, and may be over 100. It
// caps used where the multiplication would overflow, at more than ten times the largest limit.
func percent(used, most int64) int64 {
	switch most {
	case None:
		return 0
	case 0:
		return 100
	}
	return min(used, math.MaxInt64/100) * 100 / most
}

// Use is one limit and how much of it an account has used, as the summary shows it.
type Use struct {
	Limit string `json:"limit"` // its Code
	Used  int64  `json:"used"`
	Max   *int64 `json:"max"` // null for no limit
	// Percent is Used of Max in whole percent, rounded down; over 100 when the limit was lowered.
	Percent int64 `json:"percent"`
	Level   Level `json:"level"`
	// What and Help are the Limit's words, in English: what fills up, and what would help.
	What string `json:"what"`
	Help string `json:"help"`
	// ResetsAt is when a Daily limit starts again.
	ResetsAt *time.Time `json:"resetsAt,omitempty"`
}

func use(l Limit, used, most int64, now time.Time) Use {
	u := Use{Limit: l.Code, Used: used, Percent: percent(used, most), Level: LevelOf(used, most), What: l.What, Help: l.Help}
	if most != None {
		u.Max = &most
	}
	if l.Daily {
		at := nextDay(now)
		u.ResetsAt = &at
	}
	return u
}

// Summary is an account's use of every limit, in the order of the list. It takes no lock. Show it only
// to the account itself and to operators: it adds up everything on that allowance.
func (s *Limits) Summary(ctx context.Context, c Counter, account string, a Allowance) ([]Use, error) {
	now := s.now()
	used, err := s.used(ctx, c, account, now)
	if err != nil {
		return nil, err
	}
	out := make([]Use, len(s.list))
	for i, l := range s.list {
		out[i] = use(l, used[l.Code], l.For(a), now)
	}
	return out, nil
}

// The refusal codes, the same in every product.
const (
	CodeReached = "limit_reached" // 409
	CodeDaily   = "rate_limited"  // 429, a Daily limit
)

// Refusal is the error when an addition does not fit.
type Refusal struct {
	Limit Limit
	// Own: the account itself asked. When false, Used and Max are for the product's log only.
	Own       bool
	Used, Max int64
	// ResetsAt is when a Daily limit starts again, and RetryAfter the wait until then; zero for others.
	ResetsAt   time.Time
	RetryAfter time.Duration

	across string
}

// Error is the refusal as a sentence for a person or an agent. It holds no numbers.
func (r *Refusal) Error() string {
	start, whose, what := "this organization is at its limit of ", "this organization's", r.Limit.What
	if r.Own {
		start, whose, what = "you are at your limit of ", "your", whole(what, r.across)
	}
	if r.Used < r.Max { // some room, but too little
		return "this does not fit in what is left of " + whose + " limit of " + what + "; " + r.Limit.Help
	}
	return start + what + "; " + r.Limit.Help
}

// whole is what a limit counts, and over what.
func whole(what, across string) string {
	if across != "" {
		what += ", " + across
	}
	return what
}

// Fields is what the answer says beside the error code: "limit"; "used" and "max" when the account
// itself asked; "resetsAt" for a Daily limit.
func (r *Refusal) Fields() map[string]any {
	f := map[string]any{"limit": r.Limit.Code}
	if r.Own {
		f["used"], f["max"] = r.Used, r.Max
	}
	if r.Limit.Daily {
		f["resetsAt"] = r.ResetsAt
	}
	return f
}

// Status is the HTTP status and error code for a *Refusal; ok is false for any other error, which is
// the server's own fault (a 500).
func Status(err error) (status int, code string, ok bool) {
	var r *Refusal
	if !errors.As(err, &r) {
		return 0, "", false
	}
	if r.Limit.Daily {
		return http.StatusTooManyRequests, CodeDaily, true
	}
	return http.StatusConflict, CodeReached, true
}
