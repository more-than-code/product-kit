// Package account holds the sign-in rules of personal accounts (Tutored
// learners, Briefed job seekers) as functions over the product's Store:
// register, confirm an emailed link, sign in, forgot and reset, change
// password, change email, confirm the owner before a destructive step
// (an account deletion), and sign in with an identity a provider proved (Google), with the
// rule for linking it to an existing account.
//
// The product keeps its routes, request bodies, error and status codes, its
// tables, the mail it sends and its text, the age box and terms, and the
// session cookie. A flow returns a user id, or a Refusal the product turns
// into its own answer, and the mail to send; it never sends mail, sets a
// cookie or writes a response. The product then opens the session with
// package session.
//
// The rules that matter and live here once:
//
//   - A sign-in costs one scrypt whatever the outcome, answers "no account"
//     and "wrong password" alike, and says "unverified" only after the
//     password matched.
//   - Limits count every address, existing or not, so a refusal says nothing
//     about whether an account exists. Addresses and IPs are stored only as
//     an HMAC.
//   - Emailed links are single use, stored as a SHA-256, and bounded in shape
//     before hashing. The page the link opens posts the token, so a mail
//     scanner opening the link does not use it up.
//   - Registering an unverified address again changes nothing on the account:
//     the new name travels on its own link and applies only when that link
//     is confirmed with ConfirmRegistration.
//   - A password given at registration does not outlive the confirmation. The
//     person who confirms chooses the password then (ConfirmRegistration), or
//     the account has none until a reset link sets one (ConfirmLink).
//   - A change of address needs both the link sent to the new address and the
//     account's own signed-in user (ConfirmEmailChange). It signs the other
//     devices out, and the old address is told, when the change is asked for
//     and when it is done.
//   - A provider's proof of an address takes an unverified account over: its
//     password, sessions and pending links go.
//
// The kit ships no schema. Package accounttest has an in-memory Store and
// Run, the contract a product's Store must pass.
package account

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/more-than-code/product-kit/server/password"
)

// Refusal is a flow's "no" that the product answers with its own code and
// status. Compare with errors.Is. Any other error is a failure (the store,
// the limiter), not an answer about the request.
type Refusal string

func (r Refusal) Error() string { return "account: " + string(r) }

const (
	// ErrInvalid: a field is missing, malformed or over its bound.
	ErrInvalid Refusal = "invalid"
	// ErrWeakPassword: a new password outside password.MinLength to
	// password.MaxLength.
	ErrWeakPassword Refusal = "weak_password"
	// ErrInvalidCredentials: no such account, no password on it, or the
	// wrong password. One answer for all three.
	ErrInvalidCredentials Refusal = "invalid_credentials"
	// ErrEmailUnverified: the password matched an account whose address is
	// not proven yet.
	ErrEmailUnverified Refusal = "email_unverified"
	// ErrEmailTaken: the address belongs to a verified account.
	ErrEmailTaken Refusal = "email_taken"
	// ErrInvalidToken: the link is unknown, used, expired, of another
	// purpose, or the account moved to another address or was verified
	// since it was sent.
	ErrInvalidToken Refusal = "invalid_token"
	// ErrWrongAccount: the change-email link belongs to another account than
	// the signed-in one.
	ErrWrongAccount Refusal = "wrong_account"
	// ErrNoPassword: the account has no password to check (it signs in with
	// a provider); it sets one by a reset link.
	ErrNoPassword Refusal = "no_password"
	// ErrWrongPassword: the current password of a signed-in user is wrong.
	ErrWrongPassword Refusal = "wrong_password"
	// ErrSameEmail: the new address is the account's own.
	ErrSameEmail Refusal = "same_email"
	// ErrNoAccount: the signed-in user's account is gone; or, from
	// SignInWithIdentity, there is no account yet and the product did not
	// allow creating one.
	ErrNoAccount Refusal = "no_account"
	// ErrIdentityUnverified: the provider does not vouch for the address, so
	// it can neither create nor link an account.
	ErrIdentityUnverified Refusal = "identity_unverified"
	// ErrIdentityConflict: the account with this address is already linked
	// to another identity of the same provider.
	ErrIdentityConflict Refusal = "identity_conflict"
)

// RateLimited is the refusal of a request over a limit. It never depends on
// whether an account exists.
type RateLimited struct {
	// RetryAfter is the time left in the window, at least a second.
	RetryAfter time.Duration
}

func (e *RateLimited) Error() string {
	return fmt.Sprintf("account: rate_limited, retry after %s", e.RetryAfter)
}

// User is what the flows read of the product's user row.
type User struct {
	ID string
	// Email is stored as NormalEmail returns it: trimmed, lower case.
	Email string
	// PasswordHash is package password's stored form; "" when the account
	// has no password.
	PasswordHash string
	// Verified says the address is proven (a confirmed link, or a provider).
	Verified bool
}

// NewUser is an account to create.
type NewUser struct {
	Email string
	Name  string
	// PasswordHash is "" for an account created by a provider or by
	// RegisterWithoutPassword.
	PasswordHash string
	Verified     bool
	// Picture is the provider's picture URL, "" for none.
	Picture string
	// Identity is set when a provider's proof creates the account; it is
	// stored with the user in the same step.
	Identity *Identity
}

// Identity is who a provider says the person is. Package signin/google
// returns one after checking the ID token.
type Identity struct {
	Provider string // "google"
	Subject  string // the provider's stable id for the person ("sub")
	Email    string
	// EmailVerified is the provider's own claim that the address is proven.
	EmailVerified bool
	Name          string
	Picture       string
}

// Purpose is what an emailed link is for.
type Purpose string

const (
	// PurposeVerify proves the address of a new registration.
	PurposeVerify Purpose = "verify"
	// PurposeReset sets a new password.
	PurposeReset Purpose = "reset"
	// PurposeChangeEmail moves the account to the address the link was
	// sent to.
	PurposeChangeEmail Purpose = "change_email"
)

// Link lifetimes.
const (
	VerifyTTL      = 24 * time.Hour
	ResetTTL       = time.Hour
	ChangeEmailTTL = 24 * time.Hour
)

// Pending is a registration that travels on its own verify link, so that
// confirming the link sets that registration's name and no other's.
type Pending struct {
	// PasswordHash, on a stored link, is the password given at registration;
	// no flow applies it, and it is "" from RegisterWithoutPassword, where the
	// store still keeps the Name. Passed to Store.ConfirmRegistration, it is the
	// password the confirmer just chose, which the store sets.
	PasswordHash string
	Name         string
}

// NewLink is an emailed link to store.
type NewLink struct {
	UserID    string
	Purpose   Purpose
	TokenHash []byte // token.Hash of the link token; unique
	// Email is the address the link was sent to: the account's own, or the
	// new address of a change.
	Email     string
	Pending   *Pending // verify links of a registration only
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Link is a stored link, as ConsumeLink and PeekLink return it.
type Link struct {
	UserID  string
	Purpose Purpose
	Email   string
	Pending *Pending
}

// EmailChange is the outcome of Store.ConfirmEmailChange.
type EmailChange int

const (
	// EmailChanged: the account now has the new address, verified.
	EmailChanged EmailChange = iota
	// EmailTaken: a verified account holds the address; nothing changed.
	EmailTaken
)

// IdentityLink is the outcome of Store.LinkIdentity.
type IdentityLink int

const (
	// IdentityLinked: the identity now signs in to the account.
	IdentityLinked IdentityLink = iota
	// IdentityConflict: the account already has another identity of that
	// provider; nothing changed.
	IdentityConflict
)

// Store is the product's storage: its user table, its link table, and its
// session table (package session), which the steps below that sign devices
// out delete from. Every method is one atomic step (one statement or one
// transaction); the contract tests in accounttest check a product's store
// against these rules.
//
// Emails arrive normalised. Token hashes are SHA-256 (token.Hash); the store
// never sees a link token or a password.
//
// ConfirmLink, ConfirmRegistration, ConfirmEmailChange and Reset use a link up
// (ConsumeLink) and then run the step (Store.ConfirmRegistration,
// ConfirmEmailChange, ResetPassword) as a second call: if that call fails, the link is spent and the person asks for a
// new one. A store may run both in one transaction when its ConsumeLink
// opens one that the step's method commits; the kit does not require it.
type Store interface {
	// UserByEmail, UserByID and UserByIdentity return nil when there is no
	// such user.
	UserByEmail(ctx context.Context, email string) (*User, error)
	UserByID(ctx context.Context, id string) (*User, error)
	UserByIdentity(ctx context.Context, provider, subject string) (*User, error)
	// CreateUser stores u, and its Identity when set, and returns the new
	// id. When the address already has an account, or the identity already
	// has one, it stores nothing and returns created false.
	CreateUser(ctx context.Context, u NewUser) (id string, created bool, err error)

	// IssueLink stores l. For PurposeReset and PurposeChangeEmail it first
	// deletes the user's unused links of the same purpose, so only the
	// newest works. Verify links are kept: each carries its own
	// registration. It may also delete the user's links that expired or
	// were used over 7 days before l.CreatedAt.
	IssueLink(ctx context.Context, l NewLink) error
	// ConsumeLink uses the link up when it is unused, unexpired at now, and
	// of one of purposes, and returns it; otherwise nil. Of two concurrent
	// calls with one token, exactly one gets the link.
	ConsumeLink(ctx context.Context, tokenHash []byte, purposes []Purpose, now time.Time) (*Link, error)
	// PeekLink is the same check for one purpose without using the link up.
	PeekLink(ctx context.Context, tokenHash []byte, purpose Purpose, now time.Time) (*Link, error)
	// VoidLinks deletes the user's unused links of the given purposes; with
	// none given, all of them.
	VoidLinks(ctx context.Context, userID string, purposes ...Purpose) error

	// ConfirmRegistration proves userID's address, if the account still has
	// email and is not verified yet; otherwise it changes nothing and
	// returns false. A verify link can outlive the confirmation that should
	// have voided it (it was issued a moment after), and must not set a
	// stranger's password on, or clear the password of, an account its
	// owner already proved. With pending
	// it sets that password and name; without, it clears the password, which
	// may be a stranger's earlier registration. It marks
	// the account verified, deletes the user's unused verify links and
	// every session of the user.
	ConfirmRegistration(ctx context.Context, userID, email string, pending *Pending) (bool, error)
	// ConfirmEmailChange moves userID to newEmail, verified, and deletes
	// the user's unused change-email and verify links. An unverified
	// account holding newEmail is deleted first: it never signed in. A
	// verified one makes it EmailTaken, also when it appears mid-step. With
	// the change it deletes every session of the user except keepSessionID
	// ("" keeps none); EmailTaken deletes nothing.
	ConfirmEmailChange(ctx context.Context, userID, newEmail, keepSessionID string) (EmailChange, error)
	// ResetPassword sets the password, if the account still has email;
	// otherwise it changes nothing and returns false. It marks the account
	// verified, deletes every session of the user and every unused link,
	// and disconnects whatever else the product lets a password guard (MCP
	// grants), all or nothing.
	ResetPassword(ctx context.Context, userID, email, passwordHash string) (bool, error)
	// ChangePassword sets the password and deletes the user's unused reset
	// links. With signOutOthers it also deletes every session of the user
	// except keepSessionID and returns how many went.
	ChangePassword(ctx context.Context, userID, passwordHash, keepSessionID string, signOutOthers bool) (signedOut int, err error)
	// LinkIdentity lets the identity sign in to userID. If the account
	// already has another subject of that provider it changes nothing and
	// returns IdentityConflict. If the account is unverified, the provider
	// just proved who owns its address: the password is cleared, the
	// account marked verified, and every session and unused link of the
	// user deleted, in the same step. A verified account keeps its
	// password and sessions.
	LinkIdentity(ctx context.Context, userID, provider, subject string) (IdentityLink, error)
}

// Config is what a product sets.
type Config struct {
	Store   Store
	Limiter *Limiter
	// Limits are the limits each flow takes; the zero value means
	// DefaultLimits.
	Limits Limits
	// LinkPrefix starts every link token, such as "tte_". It must differ
	// from the session prefix and every other token prefix the product has.
	LinkPrefix string
	// SkipVerification is for local development and tests only, where no
	// mail can be sent: a registration is verified at once, and an
	// unverified account may sign in. Never set it in production.
	SkipVerification bool
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Service runs the flows.
type Service struct {
	c      Config
	hash   func(plain string) (string, error)
	verify func(plain, stored string) bool
}

// New checks c and returns a Service.
func New(c Config) (*Service, error) {
	if c.Store == nil {
		return nil, errors.New("account: Store is required")
	}
	if c.Limiter == nil {
		return nil, errors.New("account: Limiter is required")
	}
	if c.LinkPrefix == "" {
		return nil, errors.New("account: LinkPrefix is required")
	}
	if c.Limits == (Limits{}) {
		c.Limits = DefaultLimits()
	}
	if c.Limits.ConfirmOwner == (Rule{}) {
		c.Limits.ConfirmOwner = DefaultLimits().ConfirmOwner
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return &Service{c: c, hash: password.Hash, verify: password.Verify}, nil
}
