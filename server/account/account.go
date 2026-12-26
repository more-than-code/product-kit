// Package account holds the sign-in rules of personal accounts (Tutored
// learners, Briefed job seekers) as functions over the product's Store:
// register, confirm an emailed link, sign in, forgot and reset, change
// password, change email, confirm the owner before a destructive step
// (an account deletion), sign in with an identity a provider proved (Google,
// GitHub), with the rule for joining it to an existing account, and list, add
// and remove the ways to sign in to an account, an address with a password
// among them.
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
//   - What a robot can make the product mail in a day is bounded per caller,
//     per address and in total (Limits), without the product setting anything.
//     With Config.HumanCheck a busy day also asks for a person.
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
//   - A person is known by the provider's number, never by the address. A new
//     identity joins an account that proved its address only when the provider
//     runs that mailbox (Identity.HostsMailbox); otherwise the person signs in
//     as before and adds it (AddIdentity).
//   - Adding or removing a way in needs a fresh proof (Proof), the last way in
//     is never removed, and the account's address is told. Accounts are never
//     merged.
//   - An account has one address of its own, which the product writes to. A
//     person who signs in with a provider can add another one with a password
//     (AddEmailSignIn): it only signs in, and the own one stays. Whether an
//     address is taken is told only by a mail to it.
//
// The kit ships no schema. Package accounttest has an in-memory Store and
// Run, the contract a product's Store must pass.
package account

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/more-than-code/product-kit/server/humancheck"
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
	// not proven yet, or such an account asked for one more way to sign in.
	ErrEmailUnverified Refusal = "email_unverified"
	// ErrEmailTaken: the address belongs to a verified account, as its own or
	// added to it.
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
	// ErrSignInFirst: a proven account has this address, and the provider
	// does not run the mailbox, so its word does not open the account. The
	// person signs in as before and adds the method. Nothing was stored.
	ErrSignInFirst Refusal = "sign_in_first"
	// ErrIdentityTaken: the identity to add signs in to another account.
	ErrIdentityTaken Refusal = "identity_taken"
	// ErrProofNeeded: the session is too old to change the ways in, and no
	// password came with the request (or the account has none: the person
	// signs in again).
	ErrProofNeeded Refusal = "proof_needed"
	// ErrHasPassword: the account to add email sign-in to has a password, so
	// it has that already.
	ErrHasPassword Refusal = "has_password"
	// ErrLastMethod: it is the only way in to the account, so it stays.
	ErrLastMethod Refusal = "last_method"
	// ErrHumanCheckNeeded: the day is busy, or this network's part of it, and the
	// request came without a token. The page shows the check and sends the form
	// again with one (WithHumanToken). This and the next two come only with
	// Config.HumanCheck, and are the same for every address.
	ErrHumanCheckNeeded Refusal = "human_check_needed"
	// ErrHumanCheckFailed: the token did not pass, was used before or expired.
	// Every try needs a new one.
	ErrHumanCheckFailed Refusal = "human_check_failed"
	// ErrHumanCheckUnavailable: the check could not be asked, so nobody gets in
	// by it. The person signs in another way, or tries later.
	ErrHumanCheckUnavailable Refusal = "human_check_unavailable"
)

// RateLimited is the refusal of a request over a limit. It never depends on
// whether an account exists.
type RateLimited struct {
	// RetryAfter is the time left in the window, at least a second.
	RetryAfter time.Duration
	// Everyone says that the whole product reached its total for the window
	// (Limits.SignUpMails, ResetMails, ChangeMails), not this caller: a page can then
	// say "Too many sign-ups right now" in place of "too many tries".
	Everyone bool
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
	Provider string // "google", "github"
	Subject  string // the provider's stable id for the person ("sub")
	Email    string
	// EmailVerified is the provider's own claim that the address is proven.
	EmailVerified bool
	// HostsMailbox says that the provider runs the mailbox of Email, so its
	// word is as good as a mail to it: Google, for Gmail and Google
	// Workspace. Only then does a sign-in join an account that proved the
	// address. A product that fills an Identity in itself leaves it false
	// unless it checked.
	HostsMailbox bool
	// Label is what the list of sign-in methods shows for the identity: the
	// Google address, the GitHub login. Empty means Email.
	Label   string
	Name    string
	Picture string
}

// LinkedIdentity is an identity on an account, as the person sees it.
type LinkedIdentity struct {
	Provider string `json:"provider"`
	// Label is "" for one linked before the store kept labels.
	Label string `json:"label"`
}

// Join is an identity to put on an account.
type Join struct {
	UserID, Provider, Subject, Label string
	// Email is the address by which a sign-in found the account; "" when the
	// account's own signed-in user adds the identity.
	Email string
	// AllowProven lets the identity join an account that proved its address.
	AllowProven bool
}

// Purpose is what an emailed link is for.
type Purpose string

const (
	// PurposeVerify proves the address of a new registration.
	PurposeVerify Purpose = "verify"
	// PurposeReset sets a new password.
	PurposeReset Purpose = "reset"
	// PurposeChangeEmail moves the account to the address the link was
	// sent to, or adds that address as one more way in (AddEmailSignIn): the
	// store treats both the same.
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
	// Email is the address the link was sent to: the account's own, the one
	// added to it, or the new address of a change.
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
	// IdentityTaken: the identity is on another account; nothing changed.
	IdentityTaken
	// IdentityProven: the account proved its address and Join.AllowProven is
	// false; nothing changed.
	IdentityProven
	// IdentityMoved: the account is gone, or no longer has Join.Email;
	// nothing changed.
	IdentityMoved
)

// IdentityUnlink is the outcome of Store.UnlinkIdentity.
type IdentityUnlink int

const (
	// IdentityUnlinked: the provider no longer signs in to the account.
	IdentityUnlinked IdentityUnlink = iota
	// IdentityMissing: the account has no identity of that provider, or is
	// gone; nothing changed.
	IdentityMissing
	// IdentityLast: it is the only way in; nothing changed.
	IdentityLast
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
// ConfirmLink, ConfirmRegistration, ConfirmEmailChange, ConfirmEmailSignIn and
// Reset use a link up (ConsumeLink) and then run the step
// (Store.ConfirmRegistration, ConfirmEmailChange, ResetPassword) as a second
// call (ConfirmEmailSignIn: LinkIdentity and ChangePassword): if that call
// fails, the link is spent and the person asks for a new one. A store may run
// both in one transaction when its ConsumeLink opens one that the step's method
// commits; the kit does not require it.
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
	// ChangePassword sets the password, also of an account that has none, and
	// deletes the user's unused reset links. With signOutOthers it also
	// deletes every session of the user except keepSessionID and returns how
	// many went.
	ChangePassword(ctx context.Context, userID, passwordHash, keepSessionID string, signOutOthers bool) (signedOut int, err error)
	// LinkIdentity puts j's identity on j.UserID, deciding under a lock on
	// the account, in this order:
	//
	//   - the account is gone, or j.Email is set and is not its address:
	//     IdentityMoved;
	//   - the identity (provider and subject) is on another account:
	//     IdentityTaken, also when that happens mid-step;
	//   - it is on this account already: IdentityLinked, with the label set;
	//   - the account has another subject of that provider: IdentityConflict;
	//   - the account is verified and j.AllowProven is false: IdentityProven;
	//   - otherwise it is stored: IdentityLinked.
	//
	// When the identity is stored on an unverified account and j.Email is set,
	// the provider just proved who owns the address: in the same step the
	// password is cleared, the account marked verified, and every session and
	// unused link of the user deleted. In every other case the account keeps
	// its password, sessions and links.
	LinkIdentity(ctx context.Context, j Join) (IdentityLink, error)
	// Identities returns the identities on userID's account in an order that
	// does not change between calls; none for no such user. A password is not
	// an identity, whatever table the product keeps it in.
	Identities(ctx context.Context, userID string) ([]LinkedIdentity, error)
	// UnlinkIdentity takes every identity of provider off userID's account
	// (an older account may have two) and deletes every session of the user
	// except keepSessionID ("" keeps none). When the account would have
	// neither a password nor another identity left it changes nothing and
	// returns IdentityLast: decided under a lock on the account, so two
	// requests at once cannot remove the last two ways in.
	UnlinkIdentity(ctx context.Context, userID, provider, keepSessionID string) (IdentityUnlink, error)
	// LabelIdentity sets the label of an identity, since a person can rename
	// their account at the provider. It runs at every sign-in with one, so a
	// store writes only when the label differs. No such identity is no error.
	LabelIdentity(ctx context.Context, provider, subject, label string) error
}

// Config is what a product sets.
type Config struct {
	Store   Store
	Limiter *Limiter
	// Limits are the limits each flow takes; what is unset is as in
	// DefaultLimits.
	Limits Limits
	// OnFull is told when a total of the whole product (Limits.SignUpMails,
	// Limits.ResetMails, Limits.ChangeMails) first turns a mail away: once in each window and
	// process, during the request, so it must not block. Nil writes a warning
	// to slog.Default. Either a robot is at work or the product has outgrown
	// the limit.
	OnFull func(r Rule, retryAfter time.Duration)
	// TellOwner makes RegisterLater and ResendVerification return a
	// MailAlreadyRegistered for an address that has a confirmed account, so
	// its owner is not left waiting for a link. Set it once the product has a
	// text for that kind: code that treats every mail as a verify link would
	// send one without a token.
	TellOwner bool
	// HumanCheck asks for a check that a person is there once a day is busy:
	// for sign-ups and links sent again after Limits.SignUpUnchecked requests
	// without one, and for password resets after Limits.ResetUnchecked. Nil
	// never asks. Set it once the product's page shows the check and its routes
	// call WithHumanToken, or a busy day refuses everybody. With SkipVerification
	// a registration sends no mail and is never asked.
	HumanCheck humancheck.Checker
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

	mu   sync.Mutex
	full map[string]time.Time // by Rule.Kind: until when OnFull has been told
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
	var err error
	if c.Limits, err = c.Limits.withDefaults(); err != nil {
		return nil, err
	}
	if c.HumanCheck != nil {
		if err := c.Limits.uncheckedFit(); err != nil {
			return nil, err
		}
	}
	if c.OnFull == nil {
		c.OnFull = func(r Rule, retryAfter time.Duration) {
			slog.Default().Warn("account: the product's limit is reached, mails are held back", "limit", r.Kind, "max", r.Limit, "retry_after", retryAfter)
		}
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return &Service{c: c, hash: password.Hash, verify: password.Verify, full: map[string]time.Time{}}, nil
}
