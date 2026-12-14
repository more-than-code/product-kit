// Package ratelimit counts requests in fixed windows behind a product's
// store, and refuses the ones over a limit.
//
// A window is aligned to the clock (a one-minute window starts on the
// minute), so every instance of a product counts in the same window and the
// time left in it is what a refused caller waits. Up to twice the limit can
// pass across a window's edge: these limits are flood guards, not quotas.
//
// The numbers and the routes are the product's. A one-process server counts
// in a MemStore; a product that runs several instances counts in its
// database.
package ratelimit

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/clientip"
)

// Rule is one fixed-window limit.
type Rule struct {
	// Kind names the limit in the bucket, such as "auth-login".
	Kind string
	// Window is the window's length, at most PruneAfter. Windows are counted
	// from the Unix epoch: the window of time t starts at
	// floor(t / Window) * Window, the same in every instance and in the
	// apps' SQL.
	Window time.Duration
	Limit  int
}

func (r Rule) check() error {
	if r.Kind == "" || r.Window <= 0 || r.Window > PruneAfter || r.Limit <= 0 {
		return errors.New("ratelimit: a rule needs a kind, a window of at most 24 hours and a limit")
	}
	return nil
}

// Store is the product's count of each bucket's current window: one row per
// bucket and window start. It must count across every instance of the
// product: a MemStore only where one process serves.
type Store interface {
	// Take adds one to the count of (bucket, windowStart) while it is under
	// limit, creating the row at one, in one atomic step, and reports
	// whether it did.
	Take(ctx context.Context, bucket string, windowStart time.Time, limit int) (bool, error)
	// Prune deletes the windows that started before the given time. The
	// Limiter calls it at most once a minute.
	Prune(ctx context.Context, before time.Time) error
}

// Counter is a Store that can also read a count without changing it, which
// Limiter.Blocked needs. MemStore is one; a product's database Store adds
// Count to use Blocked. Allow does not need it.
type Counter interface {
	// Count is the count of (bucket, windowStart): zero when there is no
	// row. It never adds one.
	Count(ctx context.Context, bucket string, windowStart time.Time) (int, error)
}

// ErrNoCount is Blocked's error when the Limiter's Store is not a Counter.
var ErrNoCount = errors.New("ratelimit: Blocked needs a Store that is a Counter")

// Limiter takes slots from a Store. Safe for concurrent use.
type Limiter struct {
	store Store
	now   func() time.Time

	mu        sync.Mutex
	lastPrune time.Time
}

// PruneAfter is how old a window is when the Limiter lets the Store delete
// it. No Rule may have a longer window.
const PruneAfter = 24 * time.Hour

// New returns a Limiter over store. now nil means time.Now.
func New(store Store, now func() time.Time) (*Limiter, error) {
	if store == nil {
		return nil, errors.New("ratelimit: a Store is required")
	}
	if now == nil {
		now = time.Now
	}
	return &Limiter{store: store, now: now}, nil
}

// Allow takes one slot of rule for key and reports whether there was one.
// When there was not, retryAfter is the time left in the window in whole
// seconds, rounded up, at least one: the value of Retry-After. A refused
// call is not counted. An error is the Store's, or a rule without a kind, a
// window (at most PruneAfter) or a limit; the caller decides whether that
// lets the request through.
//
// The bucket is "<kind>:<key>". Pass a key that is safe to store: Hash an
// address before it reaches a database.
func (l *Limiter) Allow(ctx context.Context, rule Rule, key string) (ok bool, retryAfter time.Duration, err error) {
	if err := rule.check(); err != nil {
		return false, 0, err
	}
	now := l.now()
	l.prune(ctx, now)
	start := windowStart(now, rule.Window)
	if m, isMem := l.store.(*MemStore); isMem {
		ok = m.takeWindow(rule.Kind+":"+key, now, start, rule.Window, rule.Limit)
	} else {
		ok, err = l.store.Take(ctx, rule.Kind+":"+key, start, rule.Limit)
	}
	if err != nil || ok {
		return ok, 0, err
	}
	return false, timeLeft(now, start, rule.Window), nil
}

// Blocked reports whether rule's window for key is full, without taking a
// slot; when it is, retryAfter is as Allow's. It lets a product count only
// failures: refuse a caller when Blocked says so, before the work (such as
// a token lookup), and call Allow only for an attempt that failed, so good
// requests from the same key never spend its budget.
//
// The Store must be a Counter, or the error is ErrNoCount. Other errors are
// the Store's or a bad rule, as Allow's; the caller decides whether that
// lets the request through. Between Blocked and a later Allow other
// requests can fill the window: a few failures past the limit can then be
// worked on, never counted past it.
func (l *Limiter) Blocked(ctx context.Context, rule Rule, key string) (blocked bool, retryAfter time.Duration, err error) {
	if err := rule.check(); err != nil {
		return false, 0, err
	}
	c, ok := l.store.(Counter)
	if !ok {
		return false, 0, ErrNoCount
	}
	now := l.now()
	l.prune(ctx, now)
	start := windowStart(now, rule.Window)
	n, err := c.Count(ctx, rule.Kind+":"+key, start)
	if err != nil || n < rule.Limit {
		return false, 0, err
	}
	return true, timeLeft(now, start, rule.Window), nil
}

// windowStart is the start of the window of length w that holds now. From
// the Unix epoch, not time.Truncate's year 1: the two differ for a window
// that does not divide a day.
func windowStart(now time.Time, w time.Duration) time.Time {
	ns := now.UnixNano()
	return time.Unix(0, ns-ns%int64(w)).UTC()
}

// timeLeft is the time left in the window in whole seconds, rounded up, at
// least one.
func timeLeft(now, start time.Time, w time.Duration) time.Duration {
	left := start.Add(w).Sub(now)
	left = (left + time.Second - 1).Truncate(time.Second)
	return max(left, time.Second)
}

// prune never fails the request that triggered it.
func (l *Limiter) prune(ctx context.Context, now time.Time) {
	l.mu.Lock()
	due := now.Sub(l.lastPrune) >= time.Minute
	if due {
		l.lastPrune = now
	}
	l.mu.Unlock()
	if due {
		_ = l.store.Prune(ctx, now.Add(-PruneAfter))
	}
}

// Hash is value as a product stores it in a bucket: the first 32 hex digits
// of an HMAC-SHA-256 with the product's salt, so an address or an email
// never reaches the table.
func Hash(salt []byte, value string) string {
	m := hmac.New(sha256.New, salt)
	m.Write([]byte(value))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// RetryAfter is d as the value of a Retry-After header: whole seconds,
// rounded up, at least 1.
func RetryAfter(d time.Duration) string {
	return strconv.FormatInt(max(1, int64((d+time.Second-1)/time.Second)), 10)
}

// PerIP wraps a handler with rule counted per caller address (per /64 for
// IPv6), as who resolves it. A request over the limit gets refuse, which
// writes the product's own 429; Retry-After is already set. Every request
// whose address cannot be told shares one bucket. A Store error answers a
// bare 503, so a broken store never lets a flood through.
//
// The address is the bucket key as it is: with a database Store, call Allow
// with a Hash instead.
//
// PerIP panics on a nil Limiter, a nil refuse or a rule Allow would refuse,
// so a wiring mistake fails at start and not on a request.
func PerIP(l *Limiter, rule Rule, who clientip.Resolver, refuse func(w http.ResponseWriter, r *http.Request, retryAfter time.Duration)) func(http.Handler) http.Handler {
	if l == nil || refuse == nil {
		panic("ratelimit: PerIP needs a Limiter and a refuse function")
	}
	if err := rule.check(); err != nil {
		panic(err.Error())
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ok, wait, err := l.Allow(r.Context(), rule, "ip:"+clientip.Key(who.Addr(r)))
			switch {
			case err != nil:
				w.WriteHeader(http.StatusServiceUnavailable)
			case !ok:
				w.Header().Set("Retry-After", RetryAfter(wait))
				refuse(w, r, wait)
			default:
				next.ServeHTTP(w, r)
			}
		})
	}
}
