package account

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/clientip"
	"github.com/more-than-code/product-kit/server/ratelimit"
)

// Rule is one fixed-window limit: a ratelimit.Rule.
type Rule = ratelimit.Rule

// Limits are the limits the flows take. A rule left unset, or a part of one,
// takes its default (DefaultLimits), so a product changes a single number with
// Limits{SignUpMails: Rule{Limit: 500}}. There is no way to switch one off:
// set a high Limit.
type Limits struct {
	// SignUpMails, ResetMails and ChangeMails are for the whole product, all
	// callers together, so a robot with many addresses cannot use up what the
	// product's mail provider sends in a day. They are counted apart: a flood
	// of sign-ups leaves password resets alone.
	//
	// The first two count requests before the address is looked up, whether
	// or not a mail goes out: a count of mails would tell a caller which
	// addresses have an account. When one is full, every address is refused
	// alike, with RateLimited.Everyone.
	//
	// SignUpMails counts registrations and requests to send the link again.
	// When it is full nothing is stored either.
	SignUpMails Rule
	// ResetMails counts requests for a reset link.
	ResetMails Rule
	// ChangeMails counts changes, not mails: a change of address or an added
	// email sign-in (up to three mails each) and an added provider (one). When it
	// is full the change itself is refused, with RateLimited.Everyone. So a change
	// that happens always has its notice, and nobody can use the day up to silence
	// it.
	ChangeMails Rule

	// SignUpUnchecked and ResetUnchecked are how many requests a day get by
	// without a check that a person is there, all callers together, with
	// Config.HumanCheck; the next one is asked for it. The first counts
	// registrations and links sent again. A request with a token counts in
	// neither. With Config.HumanCheck each must be under its total above: New
	// refuses the rest, since a passed check would then let nobody in.
	SignUpUnchecked Rule
	ResetUnchecked  Rule
	// SignUpUncheckedIP and ResetUncheckedIP are one network's part of them:
	// past it that network alone is asked, so that one robot cannot switch the
	// check on for everybody.
	SignUpUncheckedIP Rule
	ResetUncheckedIP  Rule

	Login             Rule // sign-in, per IP
	LoginEmail        Rule // sign-in, per address, so many IPs cannot guess one password
	Register          Rule // register, per IP
	SignUpHour        Rule // register and resend together, per IP
	SignUpDay         Rule // the same, over a day
	RegisterEmail     Rule // sign-up mails to one address
	Verify            Rule // inspect and confirm a link, and resend, per IP
	VerifyResendEmail Rule // resent mails to one address
	SignUpEmailDay    Rule // sign-up and resent mails together, to one address
	TakenEmailDay     Rule // MailAlreadyRegistered and MailAddressTaken together, to one address
	ForgotIP          Rule // forgot password, per IP
	ForgotDay         Rule // the same, over a day
	ForgotEmail       Rule // reset mails to one address
	ForgotEmailDay    Rule // the same, over a day
	Reset             Rule // inspect and reset, per IP
	ChangePassword    Rule // per signed-in user
	ChangeEmail       Rule // per signed-in user
	ConfirmOwner      Rule // per signed-in user
	ConfirmOwnerDay   Rule // the same, over a day: the product mails about each step
	// Methods bounds the proofs before adding or removing a sign-in method,
	// per signed-in user.
	Methods Rule
	// ChangeDay is one signed-in user's part of ChangeMails, changes of address
	// and added methods together, email sign-in among them. Keep it well under
	// that total, so that one account cannot use it up for everybody.
	ChangeDay Rule
	// MethodNoticeDay bounds, per account, the notices about a method that was
	// removed or that joined at a sign-in. Neither is refused, since removing
	// one may be how an owner puts a thief out: past the limit NoticeTo is
	// empty, after that many notices on the same day.
	MethodNoticeDay Rule
}

// DefaultLimits are the limits a product has without setting any. The short
// windows are Tutored's numbers. The three totals are sized for a mail plan of
// 100 a day: they come to 90 mails at most, since a change of address sends up
// to three. A window of a day is a UTC day.
func DefaultLimits() Limits {
	const day = 24 * time.Hour
	return Limits{
		SignUpMails:       Rule{Kind: "auth-signup-mails", Window: day, Limit: 40},
		ResetMails:        Rule{Kind: "auth-reset-mails", Window: day, Limit: 20},
		ChangeMails:       Rule{Kind: "auth-change-mails", Window: day, Limit: 10},
		SignUpUnchecked:   Rule{Kind: "auth-signup-unchecked", Window: day, Limit: 20},
		ResetUnchecked:    Rule{Kind: "auth-reset-unchecked", Window: day, Limit: 10},
		SignUpUncheckedIP: Rule{Kind: "auth-signup-unchecked-ip", Window: day, Limit: 5},
		ResetUncheckedIP:  Rule{Kind: "auth-reset-unchecked-ip", Window: day, Limit: 3},
		Login:             Rule{Kind: "auth-login", Window: time.Minute, Limit: 10},
		LoginEmail:        Rule{Kind: "auth-login-email", Window: time.Hour, Limit: 20},
		Register:          Rule{Kind: "auth-register", Window: time.Minute, Limit: 10},
		SignUpHour:        Rule{Kind: "auth-signup-hour", Window: time.Hour, Limit: 10},
		SignUpDay:         Rule{Kind: "auth-signup-day", Window: day, Limit: 30},
		RegisterEmail:     Rule{Kind: "auth-register-email", Window: time.Hour, Limit: 3},
		Verify:            Rule{Kind: "auth-verify", Window: time.Minute, Limit: 10},
		VerifyResendEmail: Rule{Kind: "auth-verify-resend", Window: time.Hour, Limit: 3},
		SignUpEmailDay:    Rule{Kind: "auth-signup-email-day", Window: day, Limit: 5},
		TakenEmailDay:     Rule{Kind: "auth-taken-email-day", Window: day, Limit: 3},
		ForgotIP:          Rule{Kind: "auth-forgot", Window: time.Hour, Limit: 3},
		ForgotDay:         Rule{Kind: "auth-forgot-day", Window: day, Limit: 5},
		ForgotEmail:       Rule{Kind: "auth-forgot-email", Window: time.Hour, Limit: 3},
		ForgotEmailDay:    Rule{Kind: "auth-forgot-email-day", Window: day, Limit: 6},
		Reset:             Rule{Kind: "auth-reset", Window: time.Minute, Limit: 10},
		ChangePassword:    Rule{Kind: "auth-change-password", Window: time.Minute, Limit: 10},
		ChangeEmail:       Rule{Kind: "auth-change-email", Window: time.Hour, Limit: 5},
		ConfirmOwner:      Rule{Kind: "auth-confirm-owner", Window: time.Hour, Limit: 5},
		ConfirmOwnerDay:   Rule{Kind: "auth-confirm-owner-day", Window: day, Limit: 10},
		Methods:           Rule{Kind: "auth-methods", Window: time.Hour, Limit: 10},
		ChangeDay:         Rule{Kind: "auth-change-day", Window: day, Limit: 4},
		MethodNoticeDay:   Rule{Kind: "auth-method-notice-day", Window: day, Limit: 6},
	}
}

// withDefaults fills in what the product left unset, and refuses a rule that
// could not be counted.
func (l Limits) withDefaults() (Limits, error) {
	d := DefaultLimits()
	own, defaults := l.rules(), d.rules()
	for i, r := range own {
		if r.Kind == "" {
			r.Kind = defaults[i].Kind
		}
		if r.Window == 0 {
			r.Window = defaults[i].Window
		}
		if r.Limit == 0 {
			r.Limit = defaults[i].Limit
		}
		if r.Limit < 0 || r.Window < 0 || r.Window > ratelimit.PruneAfter {
			return Limits{}, fmt.Errorf("account: the limit %s needs a window of at most 24 hours and a positive number", r.Kind)
		}
	}
	return l, nil
}

// uncheckedFit is whether each total leaves room for people who pass the check
// once the unchecked places are gone.
func (l Limits) uncheckedFit() error {
	if l.SignUpUnchecked.Limit >= l.SignUpMails.Limit {
		return fmt.Errorf("account: with HumanCheck, SignUpUnchecked (%d) must be under SignUpMails (%d)", l.SignUpUnchecked.Limit, l.SignUpMails.Limit)
	}
	if l.ResetUnchecked.Limit >= l.ResetMails.Limit {
		return fmt.Errorf("account: with HumanCheck, ResetUnchecked (%d) must be under ResetMails (%d)", l.ResetUnchecked.Limit, l.ResetMails.Limit)
	}
	return nil
}

// rules is every rule of l, in an order of its own.
func (l *Limits) rules() []*Rule {
	return []*Rule{
		&l.SignUpMails, &l.ResetMails, &l.ChangeMails,
		&l.SignUpUnchecked, &l.ResetUnchecked, &l.SignUpUncheckedIP, &l.ResetUncheckedIP,
		&l.Login, &l.LoginEmail,
		&l.Register, &l.SignUpHour, &l.SignUpDay, &l.RegisterEmail,
		&l.Verify, &l.VerifyResendEmail, &l.SignUpEmailDay, &l.TakenEmailDay,
		&l.ForgotIP, &l.ForgotDay, &l.ForgotEmail, &l.ForgotEmailDay, &l.Reset,
		&l.ChangePassword, &l.ChangeEmail, &l.ConfirmOwner, &l.ConfirmOwnerDay, &l.Methods, &l.ChangeDay, &l.MethodNoticeDay,
	}
}

// LimitStore is the product's rate-limit table, a ratelimit.Store: one row
// per bucket and window start, with a count. It must count across every
// instance of the product, so never in memory in production.
type LimitStore = ratelimit.Store

// Limiter counts requests in fixed windows aligned to the epoch, through
// package ratelimit. A bucket is "<kind>:ip:<hmac>", "<kind>:email:<hmac>"
// or "<kind>:user:<id>", and "<kind>:all" for a product's total: IPs and
// addresses reach the store only as the first 32 hex digits of an HMAC-SHA-256
// with the product's salt.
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

// all takes a slot of a total: every caller of the product shares it.
func (l *Limiter) all(ctx context.Context, r Rule) error {
	return l.take(ctx, r, "all")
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
