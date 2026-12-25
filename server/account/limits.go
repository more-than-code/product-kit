package account

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/clientip"
	"github.com/more-than-code/product-kit/server/ratelimit"
)

// Rule is one fixed-window limit: a ratelimit.Rule.
type Rule = ratelimit.Rule

// Limits are the limits the flows take.
type Limits struct {
	Login             Rule // sign-in, per IP
	LoginEmail        Rule // sign-in, per address, so many IPs cannot guess one password
	Register          Rule // register, per IP
	RegisterEmail     Rule // sign-up mails to one address
	Verify            Rule // inspect and confirm a link, and resend, per IP
	VerifyResendEmail Rule // resent mails to one address
	ForgotIP          Rule // forgot password, per IP
	ForgotEmail       Rule // reset mails to one address
	Reset             Rule // inspect and reset, per IP
	ChangePassword    Rule // per signed-in user
	ChangeEmail       Rule // per signed-in user
	// ConfirmOwner is per signed-in user. New gives it the default when it
	// is unset, so limits written before the flow existed still bound it.
	ConfirmOwner Rule
	// Methods bounds the proofs before adding or removing a sign-in method,
	// per signed-in user. New gives it the default when it is unset.
	Methods Rule
}

// DefaultLimits are Tutored's limits.
func DefaultLimits() Limits {
	return Limits{
		Login:             Rule{Kind: "auth-login", Window: time.Minute, Limit: 10},
		LoginEmail:        Rule{Kind: "auth-login-email", Window: time.Hour, Limit: 20},
		Register:          Rule{Kind: "auth-register", Window: time.Minute, Limit: 10},
		RegisterEmail:     Rule{Kind: "auth-register-email", Window: time.Hour, Limit: 3},
		Verify:            Rule{Kind: "auth-verify", Window: time.Minute, Limit: 10},
		VerifyResendEmail: Rule{Kind: "auth-verify-resend", Window: time.Hour, Limit: 3},
		ForgotIP:          Rule{Kind: "auth-forgot", Window: time.Hour, Limit: 3},
		ForgotEmail:       Rule{Kind: "auth-forgot-email", Window: time.Hour, Limit: 3},
		Reset:             Rule{Kind: "auth-reset", Window: time.Minute, Limit: 10},
		ChangePassword:    Rule{Kind: "auth-change-password", Window: time.Minute, Limit: 10},
		ChangeEmail:       Rule{Kind: "auth-change-email", Window: time.Hour, Limit: 5},
		ConfirmOwner:      Rule{Kind: "auth-confirm-owner", Window: time.Hour, Limit: 5},
		Methods:           Rule{Kind: "auth-methods", Window: time.Hour, Limit: 10},
	}
}

// LimitStore is the product's rate-limit table, a ratelimit.Store: one row
// per bucket and window start, with a count. It must count across every
// instance of the product, so never in memory in production.
type LimitStore = ratelimit.Store

// Limiter counts requests in fixed windows aligned to the epoch, through
// package ratelimit. A bucket is "<kind>:ip:<hmac>", "<kind>:email:<hmac>"
// or "<kind>:user:<id>": IPs and addresses reach the store only as the first
// 32 hex digits of an HMAC-SHA-256 with the product's salt.
type Limiter struct {
	inner *ratelimit.Limiter
	salt  []byte
}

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
	inner, err := ratelimit.New(store, now)
	if err != nil {
		return nil, err
	}
	return &Limiter{inner: inner, salt: append([]byte(nil), salt...)}, nil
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
	return l.take(ctx, r, "ip:"+ratelimit.Hash(l.salt, ipKey(ip)))
}

// Email takes a slot for a normalised address.
func (l *Limiter) Email(ctx context.Context, r Rule, email string) error {
	return l.take(ctx, r, "email:"+ratelimit.Hash(l.salt, email))
}

// User takes a slot for a signed-in user.
func (l *Limiter) User(ctx context.Context, r Rule, userID string) error {
	return l.take(ctx, r, "user:"+userID)
}

func (l *Limiter) take(ctx context.Context, r Rule, key string) error {
	ok, wait, err := l.inner.Allow(ctx, r, key)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	return &RateLimited{RetryAfter: wait}
}

// ipKey is the address a per-IP limit counts.
func ipKey(ip string) string {
	raw := strings.ToLower(strings.TrimSpace(ip))
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		// Not an address: count the value itself. It is only ever hashed.
		return raw
	}
	return clientip.Key(addr)
}
