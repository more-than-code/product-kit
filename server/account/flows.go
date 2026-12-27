package account

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"github.com/more-than-code/product-kit/server/password"
	"github.com/more-than-code/product-kit/server/token"
)

// MailKind is which mail the product sends.
type MailKind string

const (
	// MailVerify carries a verify link to a new registration's address.
	MailVerify MailKind = "verify"
	// MailReset carries a reset link, and in Ways how the account signs in, so
	// the mail can say that it has no password yet.
	MailReset MailKind = "reset"
	// MailChangeEmail carries a change-email link to the new address.
	MailChangeEmail MailKind = "change_email"
	// MailAlreadyRegistered carries no link. It tells the owner of a confirmed
	// account that someone, probably they, signed up with its address (or the one
	// added to it), and how the account signs in. Only with Config.TellOwner.
	MailAlreadyRegistered MailKind = "already_registered"
	// MailAddEmail carries the link of AddEmailSignIn to the address to add. Its
	// page asks for a password and calls ConfirmEmailSignIn.
	MailAddEmail MailKind = "add_email"
	// MailAddressTaken carries no link. It tells the owner of a confirmed
	// account that someone, probably they, tried to add its address to another
	// account, that this is not possible, and how the account signs in.
	MailAddressTaken MailKind = "address_taken"
)

// Mail is a mail for the product to send: it writes the text, and for a link
// builds the URL of its own page around Token. Token is shown once here;
// never log it.
type Mail struct {
	Kind  MailKind
	To    string
	Token string // "" for MailAlreadyRegistered and MailAddressTaken
	// Ways is set for MailAlreadyRegistered, MailAddressTaken and MailReset. On
	// a MailReset it is nil when it could not be read: the link works all the same.
	Ways *Ways
}

// Ways is how an account signs in, for the mail to its owner. It has no names
// of accounts at the providers.
type Ways struct {
	// Providers is "google", "github", "apple", each once. It is empty for an
	// account with only a password, and on a MailReset also for one with no way
	// in yet, neither a provider nor a password.
	Providers []string
	// Password is false when the account has none. "Forgot password" sets one,
	// also for an account that has no other way in.
	Password bool
}

// Later is the part of a flow that looks the account up and issues a link.
// The product runs it after it has sent its answer, which is the same
// whatever the address, so the answer's timing says nothing either. It
// returns the mail to send, or nil when there is nothing to send. It is
// never nil.
type Later func(ctx context.Context) (*Mail, error)

func nothing(context.Context) (*Mail, error) { return nil, nil }

// Registration is Register's outcome.
type Registration struct {
	UserID string
	Email  string // normalised
	// Mail is the verify link to send now, so the product can say when the
	// send fails. It is nil when the address has had its sign-up mails for
	// this hour or day (the answer stays the same), and with SkipVerification.
	Mail *Mail
	// SignedIn is true only with SkipVerification: open the session now.
	SignedIn bool
}

// Register creates an account for an unproven address and issues its verify
// link. The product has already checked what is its own (the age box, the
// terms, that mail can be sent). Refusals: *RateLimited, ErrInvalid,
// ErrWeakPassword, ErrEmailTaken, and with Config.HumanCheck the three
// ErrHumanCheck ones.
//
// A verified address is taken. An unverified one can be registered again:
// nothing on the account changes, and this registration's name travels on its
// own link. plain does not sign in after the confirmation: whoever confirms
// the link chooses the password then (ConfirmRegistration). A sign-up page
// that asks for no password uses RegisterWithoutPassword.
func (s *Service) Register(ctx context.Context, email, plain, name, ip string) (*Registration, error) {
	var refuse error
	if weak(plain) {
		refuse = ErrWeakPassword
	}
	email, mailable, err := s.admitRegistration(ctx, email, ip, refuse)
	if err != nil {
		return nil, err
	}
	// Before the lookup, so a taken address costs the same scrypt as a free one.
	hash, err := s.hash(plain)
	if err != nil {
		return nil, err
	}
	return s.createRegistration(ctx, email, name, hash, mailable)
}

// RegisterWithoutPassword is Register for a sign-up page that asks for no
// password: an account made here has none until the person who opens the
// emailed link chooses one (ConfirmRegistration), and until then SignIn
// answers ErrInvalidCredentials for it. An unverified account that Register
// made earlier keeps its password until a link is confirmed, so SignIn with
// that one still answers ErrEmailUnverified. Refusals:
// *RateLimited, ErrInvalid, ErrEmailTaken, the ErrHumanCheck ones as for
// Register, and ErrWeakPassword with SkipVerification, where no link follows
// to choose a password by: use Register there.
//
// It runs no scrypt, for a taken address or a free one. A free one still takes
// longer, since it writes the account and its link, and here no scrypt hides
// that. A product that does not tell people an address is taken uses
// RegisterLater.
//
// The link's Pending has an empty PasswordHash. Set
// accounttest.Fixture.WithoutPassword, so the contract checks that the store
// keeps the registration's name on such a link.
func (s *Service) RegisterWithoutPassword(ctx context.Context, email, name, ip string) (*Registration, error) {
	email, mailable, err := s.admitRegistration(ctx, email, ip, s.needsPassword())
	if err != nil {
		return nil, err
	}
	return s.createRegistration(ctx, email, name, "", mailable)
}

// RegisterLater is RegisterWithoutPassword for a product that does not tell
// people an address is taken. The refusals are *RateLimited, ErrInvalid, the
// ErrHumanCheck ones as for Register, and ErrWeakPassword with
// SkipVerification; none depends on the account.
// Otherwise the product answers the same whatever the address and runs the
// Later after it, which makes the account and returns the mail to send:
// MailVerify, or for a taken address MailAlreadyRegistered with
// Config.TellOwner and nothing without it.
func (s *Service) RegisterLater(ctx context.Context, email, name, ip string) (Later, error) {
	email, mailable, err := s.admitRegistration(ctx, email, ip, s.needsPassword())
	if err != nil {
		return nil, err
	}
	if !mailable {
		return nothing, nil
	}
	return func(ctx context.Context) (*Mail, error) {
		reg, err := s.createRegistration(ctx, email, name, "", true)
		if errors.Is(err, ErrEmailTaken) {
			u, err := s.byAddress(ctx, email)
			if err != nil || u == nil || !u.Verified {
				// Not verified: another registration of the address came
				// first a moment ago, and it sends the link.
				return nil, err
			}
			return s.alreadyRegistered(ctx, u, email)
		}
		if err != nil {
			return nil, err
		}
		return reg.Mail, nil
	}, nil
}

// needsPassword refuses a registration without a password where no link
// follows to choose one by.
func (s *Service) needsPassword() error {
	if s.c.SkipVerification {
		return ErrWeakPassword
	}
	return nil
}

// admitRegistration takes a registration's limits and returns the normalised
// address, before anything is looked up, hashed or stored: what it answers
// does not depend on the account. refuse is the caller's own refusal, which
// comes after the ones for the caller's pace and a bad address. mailable is
// false when the address had its sign-up mails for now: the product's answer
// stays the same, and nothing is sent.
func (s *Service) admitRegistration(ctx context.Context, email, ip string, refuse error) (normal string, mailable bool, err error) {
	if err := s.c.Limiter.IP(ctx, s.c.Limits.Register, ip); err != nil {
		return "", false, err
	}
	email, ok := NormalEmail(email)
	if !ok {
		return "", false, ErrInvalid
	}
	if refuse != nil {
		return "", false, refuse
	}
	if s.c.SkipVerification {
		return email, true, nil // nothing is mailed
	}
	if err := s.admitSignUp(ctx, ip); err != nil {
		return "", false, err
	}
	// Before the address's own limits, which refuse nothing: a full product
	// refuses every address alike, and stores no account.
	if err := s.total(ctx, s.c.Limits.SignUpMails); err != nil {
		return "", false, err
	}
	switch err := s.email(ctx, email, s.c.Limits.RegisterEmail, s.c.Limits.SignUpEmailDay); {
	case err == nil:
		return email, true, nil
	case limited(err):
		return email, false, nil
	default:
		return "", false, err
	}
}

// createRegistration is the part of a registration that looks the account up
// and stores it, and its link when mailable. hash is "" for no password.
func (s *Service) createRegistration(ctx context.Context, email, name, hash string, mailable bool) (*Registration, error) {
	prior, err := s.byAddress(ctx, email)
	if err != nil {
		return nil, err
	}
	// Without verification there is no unproven state, so any match is taken.
	if prior != nil && (prior.Verified || s.c.SkipVerification) {
		return nil, ErrEmailTaken
	}
	name = displayName(name, email)
	var userID string
	if prior != nil {
		userID = prior.ID
	} else {
		id, created, err := s.c.Store.CreateUser(ctx, NewUser{Email: email, Name: name, PasswordHash: hash, Verified: s.c.SkipVerification})
		if err != nil {
			return nil, err
		}
		if !created {
			// Lost a race with another registration of the same address.
			return nil, ErrEmailTaken
		}
		userID = id
	}
	reg := &Registration{UserID: userID, Email: email}
	if s.c.SkipVerification {
		reg.SignedIn = true
		return reg, nil
	}
	if !mailable {
		return reg, nil
	}
	tok, err := s.issueLink(ctx, userID, PurposeVerify, email, &Pending{PasswordHash: hash, Name: name})
	if err != nil {
		return nil, err
	}
	reg.Mail = &Mail{Kind: MailVerify, To: email, Token: tok}
	return reg, nil
}

// alreadyRegistered is the mail that tells the owner of a confirmed account
// that someone signed up with email, an address of theirs; nil when the product
// does not want it, or as ownerMail.
func (s *Service) alreadyRegistered(ctx context.Context, u *User, email string) (*Mail, error) {
	if !s.c.TellOwner {
		return nil, nil
	}
	return s.ownerMail(ctx, u, email, MailAlreadyRegistered)
}

// ownerMail is a mail of kind to email, an address of u's, that tells u how
// their account signs in; nil when the address had its share for the day.
func (s *Service) ownerMail(ctx context.Context, u *User, email string, kind MailKind) (*Mail, error) {
	ways, err := s.ways(ctx, u)
	if err != nil {
		return nil, err
	}
	if err := s.c.Limiter.Email(ctx, s.c.Limits.TakenEmailDay, email); limited(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &Mail{Kind: kind, To: email, Ways: ways}, nil
}

// resetMail is the mail with a new reset link to email, an address of u's.
func (s *Service) resetMail(ctx context.Context, u *User, email string) (*Mail, error) {
	tok, err := s.issueLink(ctx, u.ID, PurposeReset, email, nil)
	if err != nil {
		return nil, err
	}
	ways, err := s.ways(ctx, u)
	if err != nil {
		// Ways only adds a sentence, and the person waits for the link.
		slog.Default().WarnContext(ctx, "account: a reset mail goes out without how the account signs in", "error", err)
	}
	return &Mail{Kind: MailReset, To: email, Token: tok, Ways: ways}, nil
}

// ways is how u signs in.
func (s *Service) ways(ctx context.Context, u *User) (*Ways, error) {
	ids, err := s.c.Store.Identities(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	ways := &Ways{Password: u.PasswordHash != ""}
	for _, id := range ids {
		// EmailProvider is the Password way; an older account may have two of one.
		if id.Provider != EmailProvider && !slices.Contains(ways.Providers, id.Provider) {
			ways.Providers = append(ways.Providers, id.Provider)
		}
	}
	return ways, nil
}

// admitSignUp is admitCaller for a sign-up mail, first or resent.
func (s *Service) admitSignUp(ctx context.Context, ip string) error {
	l := s.c.Limits
	return s.admitCaller(ctx, HumanSignUp, l.SignUpUnchecked, l.SignUpUncheckedIP, ip, l.SignUpHour, l.SignUpDay)
}

// email takes an address's slots, stopping at the first limit that is full.
func (s *Service) email(ctx context.Context, email string, rules ...Rule) error {
	for _, r := range rules {
		if err := s.c.Limiter.Email(ctx, r, email); err != nil {
			return err
		}
	}
	return nil
}

// total takes one mail of the whole product's, and tells OnFull the first time
// in a window that there is none left.
func (s *Service) total(ctx context.Context, r Rule) error {
	err := s.c.Limiter.all(ctx, r)
	var rl *RateLimited
	if !errors.As(err, &rl) {
		return err
	}
	rl.Everyone = true
	now := s.c.Now()
	s.mu.Lock()
	first := !now.Before(s.full[r.Kind])
	if first {
		s.full[r.Kind] = now.Add(rl.RetryAfter)
	}
	s.mu.Unlock()
	if first {
		s.c.OnFull(r, rl.RetryAfter)
	}
	return rl
}

// Confirmed is the outcome of ConfirmRegistration, ConfirmLink and
// ConfirmEmailChange.
type Confirmed struct {
	Purpose Purpose // PurposeVerify or PurposeChangeEmail
	UserID  string
	// Email is the address now proven: the account's own, or its new one.
	Email string
	// NoticeTo is the account's old address after PurposeChangeEmail, which
	// the product tells that the change is done; "" otherwise.
	NoticeTo string
}

// InspectVerify returns the address a verify link is for, a registration's or
// a resent one, without using the link up (the confirm page's "for
// you@example.com"). Refusals: *RateLimited (it shares ConfirmRegistration's
// per-IP limit), ErrInvalidToken (used, expired, or a link of another purpose).
func (s *Service) InspectVerify(ctx context.Context, tok, ip string) (email string, err error) {
	return s.inspect(ctx, s.c.Limits.Verify, PurposeVerify, tok, ip)
}

// ConfirmRegistration uses a verify link up, a registration's or a resent
// one, and sets newPlain as the account's password. The emailed link opens a
// page of the product with a password field, and the page posts the token and
// the password here. Refusals: *RateLimited, ErrWeakPassword (the link stays
// usable), ErrInvalidToken (also for a change-email link, which stays usable
// and goes to ConfirmEmailChange).
//
// Holding the link proves the address, not who registered it, so the password
// given at registration is dropped, whether or not it is the same. The page
// asks the person to choose a password, and does not say that it must match.
//
// Every earlier session of the account is gone, and the product opens a new
// one for this browser.
func (s *Service) ConfirmRegistration(ctx context.Context, tok, newPlain, ip string) (*Confirmed, error) {
	if err := s.c.Limiter.IP(ctx, s.c.Limits.Verify, ip); err != nil {
		return nil, err
	}
	// Checked before the link is used, so a weak password does not burn it.
	if weak(newPlain) {
		return nil, ErrWeakPassword
	}
	link, err := s.consumeVerify(ctx, tok)
	if err != nil {
		return nil, err
	}
	hash, err := s.hash(newPlain)
	if err != nil {
		return nil, err
	}
	var pending *Pending
	if link.Pending != nil {
		pending = &Pending{PasswordHash: hash, Name: link.Pending.Name}
	}
	ok, err := s.c.Store.ConfirmRegistration(ctx, link.UserID, link.Email, pending)
	if err != nil {
		return nil, err
	}
	if ok && pending == nil {
		// A resent link has no name to apply, so the store cleared the
		// password. If this second step fails the account has none, and a
		// reset link sets one.
		ok, err = s.c.Store.ResetPassword(ctx, link.UserID, link.Email, hash)
		if err != nil {
			return nil, err
		}
	}
	if !ok {
		// Verified already, or moved to another address, since the link was sent.
		return nil, ErrInvalidToken
	}
	return &Confirmed{Purpose: PurposeVerify, UserID: link.UserID, Email: link.Email}, nil
}

// ConfirmLink uses a verify link up with no password to set: it clears the
// account's password, which may be a stranger's, and the person sets one by a
// reset link. Use ConfirmRegistration, so they choose it on the spot.
// Refusals: *RateLimited, ErrInvalidToken (also for a change-email link, which
// stays usable and goes to ConfirmEmailChange).
//
// The emailed link opens a page of the product, and that page posts the token
// here, so a mail scanner that opens the link does not use it up. Every
// earlier session of the account is gone, and the product opens a new one for
// this browser: whoever confirmed owns the address.
func (s *Service) ConfirmLink(ctx context.Context, tok, ip string) (*Confirmed, error) {
	if err := s.c.Limiter.IP(ctx, s.c.Limits.Verify, ip); err != nil {
		return nil, err
	}
	link, err := s.consumeVerify(ctx, tok)
	if err != nil {
		return nil, err
	}
	ok, err := s.c.Store.ConfirmRegistration(ctx, link.UserID, link.Email, nil)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Verified already, or moved to another address, since the link was sent.
		return nil, ErrInvalidToken
	}
	return &Confirmed{Purpose: PurposeVerify, UserID: link.UserID, Email: link.Email}, nil
}

// ConfirmEmailChange uses a change-email link up and moves the account to the
// new address. userID is the session's user, never a value from the request:
// only the account that asked can finish the change. The product's route needs
// a signed-in user; a person who opens the link signed out signs in, with the
// current address, and comes back to it. Refusals: *RateLimited,
// ErrInvalidToken, ErrWrongAccount (the link stays usable), ErrEmailTaken.
//
// Every session of the account but keepSessionID (the one making the request;
// "" keeps none) is signed out with the change. The product mails
// Confirmed.NoticeTo that the change is done and how to reach support: a
// reset link asked for with the old address no longer finds the account.
func (s *Service) ConfirmEmailChange(ctx context.Context, userID, keepSessionID, tok, ip string) (*Confirmed, error) {
	if err := s.c.Limiter.IP(ctx, s.c.Limits.Verify, ip); err != nil {
		return nil, err
	}
	u, _, err := s.changeLink(ctx, userID, tok, "")
	if err != nil {
		return nil, err
	}
	link, err := s.consume(ctx, tok, PurposeChangeEmail)
	if err != nil {
		return nil, err
	}
	if added, err := s.addedElsewhere(ctx, link.Email, userID); err != nil {
		return nil, err
	} else if added {
		return nil, ErrEmailTaken
	}
	res, err := s.c.Store.ConfirmEmailChange(ctx, link.UserID, link.Email, keepSessionID)
	if err != nil {
		return nil, err
	}
	if res == EmailTaken {
		return nil, ErrEmailTaken
	}
	return &Confirmed{Purpose: PurposeChangeEmail, UserID: link.UserID, Email: link.Email, NoticeTo: u.Email}, nil
}

// changeLink reads a change-email link that belongs to userID, and its user,
// without using it up, so another account does not burn it. A link's user never
// changes, so the check still holds when the link is used. mark is as in
// issueMarked.
func (s *Service) changeLink(ctx context.Context, userID, tok, mark string) (*User, *Link, error) {
	if !token.WellFormed(tok, s.c.LinkPrefix) {
		return nil, nil, ErrInvalidToken
	}
	link, err := s.c.Store.PeekLink(ctx, token.Hash(mark+tok), PurposeChangeEmail, s.c.Now())
	if err != nil {
		return nil, nil, err
	}
	if link == nil {
		return nil, nil, ErrInvalidToken
	}
	if link.UserID != userID {
		return nil, nil, ErrWrongAccount
	}
	u, err := s.c.Store.UserByID(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	if u == nil {
		return nil, nil, ErrInvalidToken
	}
	return u, link, nil
}

// ResendVerification is "send the link again". The only refusals are
// *RateLimited, per IP or for everyone, and with Config.HumanCheck the three
// ErrHumanCheck ones, as for Register; a bad address, an address with no account, a
// verified one and one over its own limit all return a Later with nothing
// to send, and the product answers the same. With Config.TellOwner a verified
// one gets a MailAlreadyRegistered. A resent link carries no
// registration, and is confirmed like any verify link.
func (s *Service) ResendVerification(ctx context.Context, email, ip string) (Later, error) {
	if err := s.c.Limiter.IP(ctx, s.c.Limits.Verify, ip); err != nil {
		return nil, err
	}
	email, ok := NormalEmail(email)
	if !ok {
		return nothing, nil
	}
	if err := s.admitSignUp(ctx, ip); err != nil {
		return nil, err
	}
	if err := s.total(ctx, s.c.Limits.SignUpMails); err != nil {
		return nil, err
	}
	if err := s.email(ctx, email, s.c.Limits.VerifyResendEmail, s.c.Limits.SignUpEmailDay); err != nil {
		return quiet(err)
	}
	return func(ctx context.Context) (*Mail, error) {
		u, err := s.byAddress(ctx, email)
		if err != nil || u == nil {
			return nil, err
		}
		if u.Verified {
			return s.alreadyRegistered(ctx, u, email)
		}
		tok, err := s.issueLink(ctx, u.ID, PurposeVerify, email, nil)
		if err != nil {
			return nil, err
		}
		return &Mail{Kind: MailVerify, To: email, Token: tok}, nil
	}, nil
}

// Forgot is "forgot password". The only refusals are *RateLimited, per IP or
// for everyone, and with Config.HumanCheck the three ErrHumanCheck ones;
// otherwise the product answers the same whatever the address and runs the
// Later after it. The address may also be the one added to an account
// (AddEmailSignIn): the link goes there.
func (s *Service) Forgot(ctx context.Context, email, ip string) (Later, error) {
	l := s.c.Limits
	email, ok := NormalEmail(email)
	if !ok {
		if err := s.c.Limiter.IP(ctx, l.ForgotIP, ip); err != nil {
			return nil, err
		}
		return nothing, nil
	}
	if err := s.admitCaller(ctx, HumanReset, l.ResetUnchecked, l.ResetUncheckedIP, ip, l.ForgotIP, l.ForgotDay); err != nil {
		return nil, err
	}
	if err := s.total(ctx, s.c.Limits.ResetMails); err != nil {
		return nil, err
	}
	if err := s.email(ctx, email, s.c.Limits.ForgotEmail, s.c.Limits.ForgotEmailDay); err != nil {
		return quiet(err)
	}
	return func(ctx context.Context) (*Mail, error) {
		u, err := s.byAddress(ctx, email)
		if err != nil || u == nil {
			return nil, err
		}
		return s.resetMail(ctx, u, email)
	}, nil
}

// InspectReset returns the address a reset link is for, without using the
// link up (the reset page's "for you@example.com"). Refusals: *RateLimited,
// ErrInvalidToken.
func (s *Service) InspectReset(ctx context.Context, tok, ip string) (email string, err error) {
	return s.inspect(ctx, s.c.Limits.Reset, PurposeReset, tok, ip)
}

// Reset sets a new password with a reset link and returns the user id. It
// proves the address, signs out every device, and voids every pending link,
// so a change of email started from a stolen session cannot complete after
// the owner resets. It opens no session: the person signs in with the new
// password. Refusals: *RateLimited, ErrWeakPassword, ErrInvalidToken.
func (s *Service) Reset(ctx context.Context, tok, newPlain, ip string) (userID string, err error) {
	if err := s.c.Limiter.IP(ctx, s.c.Limits.Reset, ip); err != nil {
		return "", err
	}
	// Checked before the link is used, so a weak password does not burn it.
	if weak(newPlain) {
		return "", ErrWeakPassword
	}
	link, err := s.consume(ctx, tok, PurposeReset)
	if err != nil {
		return "", err
	}
	hash, err := s.hash(newPlain)
	if err != nil {
		return "", err
	}
	email, err := s.resetEmail(ctx, link)
	if err != nil {
		return "", err
	}
	ok, err := s.c.Store.ResetPassword(ctx, link.UserID, email, hash)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrInvalidToken
	}
	return link.UserID, nil
}

// ChangePassword sets a signed-in user's password after checking the current
// one, and voids any outstanding reset link, which would undo the change.
// With signOutOthers every session but keepSessionID (the one making the
// request) is signed out; it returns how many went. Refusals: *RateLimited,
// ErrInvalid, ErrNoAccount, ErrNoPassword, ErrWrongPassword,
// ErrWeakPassword.
func (s *Service) ChangePassword(ctx context.Context, userID, current, newPlain, keepSessionID string, signOutOthers bool) (signedOut int, err error) {
	if err := s.c.Limiter.User(ctx, s.c.Limits.ChangePassword, userID); err != nil {
		return 0, err
	}
	if tooLong(current) || tooLong(newPlain) {
		return 0, ErrInvalid
	}
	u, err := s.c.Store.UserByID(ctx, userID)
	if err != nil {
		return 0, err
	}
	if u == nil {
		return 0, ErrNoAccount
	}
	if u.PasswordHash == "" {
		return 0, ErrNoPassword
	}
	if !s.verify(current, u.PasswordHash) {
		return 0, ErrWrongPassword
	}
	if weak(newPlain) {
		return 0, ErrWeakPassword
	}
	hash, err := s.hash(newPlain)
	if err != nil {
		return 0, err
	}
	return s.c.Store.ChangePassword(ctx, userID, hash, keepSessionID, signOutOthers)
}

// EmailChangeRequest is ChangeEmail's outcome. The product answers the same
// whether or not Mail is set.
type EmailChangeRequest struct {
	PendingEmail string // normalised
	// Mail is the link to send to the new address; nil when a verified
	// account already holds it, which the answer must not reveal.
	Mail *Mail
	// NoticeTo is the account's current address, which the product tells at
	// once that a change was asked for, whatever the new address is.
	NoticeTo string
}

// ChangeEmail starts a signed-in user's change of address. Nothing changes
// until this user confirms the link sent to the new address
// (ConfirmEmailChange). An account with a password must give it; one without
// (it signs in with a provider) passes current "". Refusals: *RateLimited,
// ErrInvalid, ErrNoAccount, ErrWrongPassword, ErrSameEmail.
func (s *Service) ChangeEmail(ctx context.Context, userID, newEmail, current string) (*EmailChangeRequest, error) {
	if err := s.c.Limiter.User(ctx, s.c.Limits.ChangeEmail, userID); err != nil {
		return nil, err
	}
	newEmail, ok := NormalEmail(newEmail)
	if !ok || tooLong(current) {
		return nil, ErrInvalid
	}
	u, err := s.c.Store.UserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, ErrNoAccount
	}
	if u.PasswordHash != "" && !s.verify(current, u.PasswordHash) {
		return nil, ErrWrongPassword
	}
	if newEmail == u.Email {
		return nil, ErrSameEmail
	}
	if err := s.c.Limiter.User(ctx, s.c.Limits.ChangeDay, userID); err != nil {
		return nil, err
	}
	// Also for an address that is taken, so the answer does not tell.
	if err := s.total(ctx, s.c.Limits.ChangeMails); err != nil {
		return nil, err
	}
	holder, err := s.byAddress(ctx, newEmail)
	if err != nil {
		return nil, err
	}
	tok, err := s.issueLink(ctx, userID, PurposeChangeEmail, newEmail, nil)
	if err != nil {
		return nil, err
	}
	req := &EmailChangeRequest{PendingEmail: newEmail, NoticeTo: u.Email}
	if holder == nil || !holder.Verified || holder.ID == userID {
		req.Mail = &Mail{Kind: MailChangeEmail, To: newEmail, Token: tok}
	}
	return req, nil
}

// CancelEmailChange voids a signed-in user's pending change of address, so
// its link no longer works.
func (s *Service) CancelEmailChange(ctx context.Context, userID string) error {
	return s.c.Store.VoidLinks(ctx, userID, PurposeChangeEmail)
}

// ConfirmOwner asks a signed-in user to confirm a destructive step, such as
// scheduling the account's deletion, and returns the account's address. It
// changes nothing and issues nothing: the product takes its step only when err
// is nil, in the same request. Refusals: *RateLimited, ErrInvalid,
// ErrNoAccount, ErrWrongPassword.
//
// userID is the session's user, never a value from the request. An account
// with a password must give it, also when it signs in with a provider as
// well: typedEmail is then ignored, right or wrong. Only an account without a
// password types its own address instead, compared as NormalEmail returns it;
// any other address is ErrInvalid, and current is ignored (over
// password.MaxLength it is ErrInvalid for every account).
//
// The typed address is no proof of ownership. It stops an accident, not a
// thief: whoever holds the session can usually read it on the settings page.
// So the product keeps the step reversible for a while and mails the returned
// address about it.
//
// Every call takes a slot of Limits.ConfirmOwner and ConfirmOwnerDay, before
// anything is checked and whatever the outcome.
func (s *Service) ConfirmOwner(ctx context.Context, userID, current, typedEmail string) (email string, err error) {
	for _, r := range []Rule{s.c.Limits.ConfirmOwner, s.c.Limits.ConfirmOwnerDay} {
		if err := s.c.Limiter.User(ctx, r, userID); err != nil {
			return "", err
		}
	}
	if tooLong(current) {
		return "", ErrInvalid
	}
	u, err := s.c.Store.UserByID(ctx, userID)
	if err != nil {
		return "", err
	}
	if u == nil {
		return "", ErrNoAccount
	}
	if u.PasswordHash != "" {
		if !s.verify(current, u.PasswordHash) {
			return "", ErrWrongPassword
		}
		return u.Email, nil
	}
	// The stored address is normalised too: a row from before the product's
	// port may not be, and its owner could never confirm.
	if typed, ok := NormalEmail(typedEmail); !ok || typed != lowerTrim(u.Email) {
		return "", ErrInvalid
	}
	return u.Email, nil
}

// SignIn checks an address and password and returns the user id. The address is
// the account's own or the one added to it (AddEmailSignIn). The product
// then opens the session (the web cookie, or a mobile bearer). Refusals:
// *RateLimited, ErrInvalid, ErrInvalidCredentials, ErrEmailUnverified.
//
// It runs one scrypt whatever the outcome, so the answer's timing does not
// say whether the account exists; "no account", "no password" and "wrong
// password" are one refusal; and ErrEmailUnverified comes only after the
// password matched, so it tells a stranger nothing. The per-address limit
// counts every address, existing or not.
func (s *Service) SignIn(ctx context.Context, email, plain, ip string) (userID string, err error) {
	email = lowerTrim(email)
	if email == "" || len(email) > maxEmail || tooLong(plain) {
		return "", ErrInvalid
	}
	if err := s.c.Limiter.IP(ctx, s.c.Limits.Login, ip); err != nil {
		return "", err
	}
	if err := s.c.Limiter.Email(ctx, s.c.Limits.LoginEmail, email); err != nil {
		return "", err
	}
	u, err := s.byAddress(ctx, email)
	if err != nil {
		return "", err
	}
	stored := ""
	if u != nil {
		stored = u.PasswordHash
	}
	// password.Verify checks an empty stored hash against its dummy: still
	// one scrypt, never a match.
	if !s.verify(plain, stored) || u == nil || stored == "" {
		return "", ErrInvalidCredentials
	}
	if !u.Verified && !s.c.SkipVerification {
		return "", ErrEmailUnverified
	}
	return u.ID, nil
}

// issueLink stores a new link and returns its token.
func (s *Service) issueLink(ctx context.Context, userID string, p Purpose, email string, pending *Pending) (string, error) {
	return s.issueMarked(ctx, "", userID, p, email, pending)
}

// issueMarked is issueLink with a mark in the stored hash. The mark is not in
// the token, so only the flow that knows it finds the link: two flows can share
// a purpose, and the store, and neither takes the other's links.
func (s *Service) issueMarked(ctx context.Context, mark, userID string, p Purpose, email string, pending *Pending) (string, error) {
	ttl := VerifyTTL
	switch p {
	case PurposeReset:
		ttl = ResetTTL
	case PurposeChangeEmail:
		ttl = ChangeEmailTTL
	}
	plain := token.New(s.c.LinkPrefix)
	now := s.c.Now()
	err := s.c.Store.IssueLink(ctx, NewLink{
		UserID: userID, Purpose: p, TokenHash: token.Hash(mark + plain), Email: email, Pending: pending,
		CreatedAt: now, ExpiresAt: now.Add(ttl),
	})
	if err != nil {
		return "", err
	}
	return plain, nil
}

// inspect is the address of a link of purpose p, which stays usable.
func (s *Service) inspect(ctx context.Context, r Rule, p Purpose, tok, ip string) (email string, err error) {
	if err := s.c.Limiter.IP(ctx, r, ip); err != nil {
		return "", err
	}
	if !token.WellFormed(tok, s.c.LinkPrefix) {
		return "", ErrInvalidToken
	}
	link, err := s.c.Store.PeekLink(ctx, token.Hash(tok), p, s.c.Now())
	if err != nil {
		return "", err
	}
	if link == nil {
		return "", ErrInvalidToken
	}
	return link.Email, nil
}

// consumeVerify uses a verify link up. Its address may since have been added to
// another account, whose owner proved it: the registration then stays
// unconfirmed, or two accounts would have the address.
func (s *Service) consumeVerify(ctx context.Context, tok string) (*Link, error) {
	link, err := s.consume(ctx, tok, PurposeVerify)
	if err != nil {
		return nil, err
	}
	if added, err := s.addedElsewhere(ctx, link.Email, link.UserID); err != nil {
		return nil, err
	} else if added {
		return nil, ErrInvalidToken
	}
	return link, nil
}

// consume uses a link up; the token's shape is checked before it is hashed.
func (s *Service) consume(ctx context.Context, tok string, purposes ...Purpose) (*Link, error) {
	return s.consumeMarked(ctx, "", tok, purposes...)
}

// consumeMarked is consume for a link of issueMarked.
func (s *Service) consumeMarked(ctx context.Context, mark, tok string, purposes ...Purpose) (*Link, error) {
	if !token.WellFormed(tok, s.c.LinkPrefix) {
		return nil, ErrInvalidToken
	}
	link, err := s.c.Store.ConsumeLink(ctx, token.Hash(mark+tok), purposes, s.c.Now())
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, ErrInvalidToken
	}
	return link, nil
}

func weak(plain string) bool {
	n := password.Len(plain)
	return n < password.MinLength || n > password.MaxLength
}

func tooLong(plain string) bool { return password.Len(plain) > password.MaxLength }

func limited(err error) bool {
	var rl *RateLimited
	return errors.As(err, &rl)
}

// quiet turns a per-address refusal into "nothing to send": the answer
// stays the same, so the limit reveals nothing. Other errors pass.
func quiet(err error) (Later, error) {
	if limited(err) {
		return nothing, nil
	}
	return nil, err
}
