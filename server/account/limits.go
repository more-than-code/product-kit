package account

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// Rule is one fixed-window limit.
type Rule struct {
	// Kind names the limit in the bucket, such as "auth-login".
	Kind   string
	Window time.Duration
	Limit  int
}

// Limits are the limits the flows take.
type Limits struct {
	Login             Rule // sign-in, per IP
	LoginEmail        Rule // sign-in, per address, so many IPs cannot guess one password
	Register          Rule // register, per IP
	RegisterEmail     Rule // sign-up mails to one address
	Verify            Rule // confirm a link and resend, per IP
	VerifyResendEmail Rule // resent mails to one address
	ForgotIP          Rule // forgot password, per IP
	ForgotEmail       Rule // reset mails to one address
	Reset             Rule // inspect and reset, per IP
	ChangePassword    Rule // per signed-in user
	ChangeEmail       Rule // per signed-in user
}

// DefaultLimits are Tutored's limits.
func DefaultLimits() Limits {
	return Limits{
		Login:             Rule{"auth-login", time.Minute, 10},
		LoginEmail:        Rule{"auth-login-email", time.Hour, 20},
		Register:          Rule{"auth-register", time.Minute, 10},
		RegisterEmail:     Rule{"auth-register-email", time.Hour, 3},
		Verify:            Rule{"auth-verify", time.Minute, 10},
		VerifyResendEmail: Rule{"auth-verify-resend", time.Hour, 3},
		ForgotIP:          Rule{"auth-forgot", time.Hour, 3},
		ForgotEmail:       Rule{"auth-forgot-email", time.Hour, 3},
		Reset:             Rule{"auth-reset", time.Minute, 10},
		ChangePassword:    Rule{"auth-change-password", time.Minute, 10},
		ChangeEmail:       Rule{"auth-change-email", time.Hour, 5},
	}
}

// LimitStore is the product's rate-limit table: one row per bucket and
// window start, with a count. It must count across every instance of the
// product, so never in memory in production.
type LimitStore interface {
	// Take adds one to the count of (bucket, windowStart) while it is under
	// limit, creating the row at one, in one atomic step, and reports
	// whether it did.
	Take(ctx context.Context, bucket string, windowStart time.Time, limit int) (bool, error)
	// Prune deletes this limiter's windows that started before the given
	// time. The Limiter calls it at most once a minute.
	Prune(ctx context.Context, before time.Time) error
}

// Limiter counts requests in fixed windows aligned to the epoch. A bucket is
// "<kind>:ip:<hmac>", "<kind>:email:<hmac>" or "<kind>:user:<id>": IPs and
// addresses reach the store only as the first 32 hex digits of an
// HMAC-SHA-256 with the product's salt.
type Limiter struct {
	store LimitStore
	salt  []byte
	now   func() time.Time

	mu        sync.Mutex
	lastPrune time.Time
}

// pruneAfter is how old a window is when Prune may delete it; no window here
// is longer than an hour.
const pruneAfter = 24 * time.Hour

// NewLimiter returns a Limiter. salt is a secret of at least 16 bytes from
// the product's configuration (Tutored's GUEST_IP_SALT); now nil means
// time.Now.
func NewLimiter(store LimitStore, salt []byte, now func() time.Time) (*Limiter, error) {
	if store == nil {
		return nil, errors.New("account: LimitStore is required")
	}
	if len(salt) < 16 {
		return nil, errors.New("account: the limiter salt must be at least 16 bytes")
	}
	if now == nil {
		now = time.Now
	}
	return &Limiter{store: store, salt: append([]byte(nil), salt...), now: now}, nil
}

// IP takes a slot for the client address. It returns nil when allowed and a
// *RateLimited when not. IPv6 counts by /64, since one site usually holds a
// whole /64; IPv4-mapped IPv6 counts as its IPv4.
//
// The product passes the client address it trusts (the one its front end
// forwards, never a header the client can set). An empty or unparsable
// value is counted as it is, so every request without an address shares one
// bucket: that fails closed, and limits all such callers together.
func (l *Limiter) IP(ctx context.Context, r Rule, ip string) error {
	return l.take(ctx, r, "ip:"+l.mac(ipKey(ip)))
}

// Email takes a slot for a normalised address.
func (l *Limiter) Email(ctx context.Context, r Rule, email string) error {
	return l.take(ctx, r, "email:"+l.mac(email))
}

// User takes a slot for a signed-in user.
func (l *Limiter) User(ctx context.Context, r Rule, userID string) error {
	return l.take(ctx, r, "user:"+userID)
}

func (l *Limiter) mac(value string) string {
	m := hmac.New(sha256.New, l.salt)
	m.Write([]byte(value))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

func (l *Limiter) take(ctx context.Context, r Rule, key string) error {
	if r.Kind == "" || r.Window <= 0 || r.Limit <= 0 {
		return errors.New("account: a limit rule needs a kind, a window and a limit")
	}
	now := l.now()
	l.prune(ctx, now)
	start := now.Truncate(r.Window)
	ok, err := l.store.Take(ctx, r.Kind+":"+key, start, r.Limit)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	left := start.Add(r.Window).Sub(now)
	// Whole seconds, rounded up, at least one: the value of Retry-After.
	left = (left + time.Second - 1).Truncate(time.Second)
	return &RateLimited{RetryAfter: max(left, time.Second)}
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
		_ = l.store.Prune(ctx, now.Add(-pruneAfter))
	}
}

// ipKey is the address a per-IP limit counts.
func ipKey(ip string) string {
	raw := strings.ToLower(strings.TrimSpace(ip))
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		// Not an address: count the value itself. It is only ever hashed.
		return raw
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}
	prefix, _ := addr.Prefix(64)
	return prefix.String()
}
