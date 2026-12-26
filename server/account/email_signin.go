package account

import "context"

// EmailProvider is the provider name of an address that AddEmailSignIn put on
// an account: a row beside "google" and "github" in the product's identities,
// with the address as its subject and its label. The password is the
// account's. No Identity from outside may use the name.
const EmailProvider = "email"

// addMark tells an AddEmailSignIn link from a ChangeEmail one, which has the
// same purpose. Posted to ConfirmEmailChange it would move the account's own
// address, which AddEmailSignIn never does.
const addMark = "add-email:"

// EmailSignInRequest is AddEmailSignIn's outcome.
type EmailSignInRequest struct {
	Email string // normalised, as given
	// NoticeTo is the account's own address, which the product tells at once
	// that another address was asked for, whatever that one is. "" means that
	// there is nobody else to tell: Email is the account's own address. A
	// notice is never held back: without room for it the request is refused.
	NoticeTo string
	// Later looks the address up and returns the mail to send to it:
	// MailAddEmail, MailAddressTaken, MailReset for an address the account has
	// already, or nil when a taken one had its mails for the day
	// (Limits.TakenEmailDay). The product answers first, the same in every case.
	Later Later
}

// AddEmailSignIn starts giving a signed-in user who has no password (they sign
// in with a provider) an address and a password as one more way in. The
// address need not be the provider's.
//
// The account's own address never changes by it: the product goes on writing
// there, and finds the person by it. The added one only signs in, and gets a
// reset link when "forgot password" is asked with it. The password is the
// account's, so it signs in with either address.
//
// An address that a confirmed account has, as its own or added, is never
// added, and accounts are never merged. Only the mail to that address says so
// (MailAddressTaken), so the answer tells nobody which addresses have an
// account. An address that was registered and never confirmed can be added.
//
// userID is the session's user, never a value from the request, and p is
// checked as in ProveOwner. Refusals: *RateLimited (Limits.Methods, ChangeDay,
// or ChangeMails with Everyone set), ErrNoAccount, ErrProofNeeded, ErrInvalid,
// ErrHasPassword (such an account signs in with an address already),
// ErrEmailUnverified (its own address is not proven yet), and ErrWrongPassword.
//
// The link is stored with PurposeChangeEmail, so a request voids the user's
// pending change of address and CancelEmailChange voids this one. The address
// is stored as an identity of EmailProvider: a product whose table allows only
// some providers allows this one first, and sets
// accounttest.Fixture.EmailSignIn.
func (s *Service) AddEmailSignIn(ctx context.Context, userID, email string, p Proof) (*EmailSignInRequest, error) {
	u, err := s.prove(ctx, userID, p)
	if err != nil {
		return nil, err
	}
	email, ok := NormalEmail(email)
	if !ok || len(email) > maxSubject {
		return nil, ErrInvalid
	}
	if u.PasswordHash != "" {
		return nil, ErrHasPassword
	}
	if !u.Verified {
		return nil, ErrEmailUnverified
	}
	if err := s.c.Limiter.User(ctx, s.c.Limits.ChangeDay, userID); err != nil {
		return nil, err
	}
	// Also for an address that is taken, so the answer does not tell.
	if err := s.total(ctx, s.c.Limits.ChangeMails); err != nil {
		return nil, err
	}
	// For an address of the account, which is proven: only a password is missing.
	reset := func(ctx context.Context, email string) (*Mail, error) {
		tok, err := s.issueLink(ctx, userID, PurposeReset, email, nil)
		if err != nil {
			return nil, err
		}
		return &Mail{Kind: MailReset, To: email, Token: tok}, nil
	}
	if email == lowerTrim(u.Email) {
		return &EmailSignInRequest{Email: email, Later: func(ctx context.Context) (*Mail, error) {
			return reset(ctx, u.Email)
		}}, nil
	}
	return &EmailSignInRequest{Email: email, NoticeTo: u.Email, Later: func(ctx context.Context) (*Mail, error) {
		holder, err := s.byAddress(ctx, email)
		if err != nil {
			return nil, err
		}
		if holder != nil && holder.ID == userID {
			// Added before, and its password was not stored (ConfirmEmailSignIn).
			return reset(ctx, email)
		}
		// Also for an address that is taken: a new link voids the user's older
		// one, and an older one that still worked would tell them.
		tok, err := s.issueMarked(ctx, addMark, userID, PurposeChangeEmail, email, nil)
		if err != nil {
			return nil, err
		}
		if holder != nil && holder.Verified {
			return s.ownerMail(ctx, holder, email, MailAddressTaken)
		}
		return &Mail{Kind: MailAddEmail, To: email, Token: tok}, nil
	}}, nil
}

// InspectEmailSignIn returns the address a MailAddEmail link is for, without
// using the link up, so the page can show it beside the password field.
// userID is the session's user. Refusals: *RateLimited (Limits.Verify),
// ErrInvalidToken, ErrWrongAccount, ErrHasPassword.
func (s *Service) InspectEmailSignIn(ctx context.Context, userID, tok, ip string) (email string, err error) {
	if err := s.c.Limiter.IP(ctx, s.c.Limits.Verify, ip); err != nil {
		return "", err
	}
	_, link, err := s.addLink(ctx, userID, tok)
	if err != nil {
		return "", err
	}
	return link.Email, nil
}

// EmailSignInAdded is ConfirmEmailSignIn's outcome.
type EmailSignInAdded struct {
	Email string // the address that signs in now
	// NoticeTo is the account's own address, which the product tells about it
	// and how to reach support.
	NoticeTo string
}

// ConfirmEmailSignIn uses a MailAddEmail link up: the link's address becomes
// one more way in to the account, and newPlain the account's password. userID
// is the session's user: only the account that asked can finish. The product's
// route needs a signed-in user; a person who opens the link signed out signs
// in as before and comes back to it. Refusals: *RateLimited (Limits.Verify),
// ErrWeakPassword, ErrInvalidToken, ErrWrongAccount and ErrHasPassword (after
// these the link stays usable, unless it was no longer), ErrEmailTaken (another
// account got the address since the link was sent; nothing changed), and
// ErrIdentityConflict (the account has another added address: remove it first,
// with RemoveIdentity and EmailProvider).
//
// Every session of the account but keepSessionID (the one making the request;
// "" keeps none) is signed out.
//
// The address and the password are two steps of the store. When only the
// second fails, both results are set: the error, and an EmailSignInAdded whose
// NoticeTo is still to be told. The person sets the password with "forgot
// password".
func (s *Service) ConfirmEmailSignIn(ctx context.Context, userID, keepSessionID, tok, newPlain, ip string) (*EmailSignInAdded, error) {
	if err := s.c.Limiter.IP(ctx, s.c.Limits.Verify, ip); err != nil {
		return nil, err
	}
	// Checked before the link is used, so a weak password does not burn it.
	if weak(newPlain) {
		return nil, ErrWeakPassword
	}
	u, _, err := s.addLink(ctx, userID, tok)
	if err != nil {
		return nil, err
	}
	hash, err := s.hash(newPlain)
	if err != nil {
		return nil, err
	}
	link, err := s.consumeMarked(ctx, addMark, tok, PurposeChangeEmail)
	if err != nil {
		return nil, err
	}
	holder, err := s.byAddress(ctx, link.Email)
	if err != nil {
		return nil, err
	}
	if holder != nil && holder.Verified && holder.ID != userID {
		return nil, ErrEmailTaken
	}
	res, err := s.c.Store.LinkIdentity(ctx, Join{
		UserID: userID, Provider: EmailProvider, Subject: link.Email, Label: link.Email, AllowProven: true,
	})
	if err != nil {
		return nil, err
	}
	switch res {
	case IdentityLinked:
	case IdentityTaken:
		return nil, ErrEmailTaken
	case IdentityConflict:
		return nil, ErrIdentityConflict
	default: // the account is gone
		return nil, ErrInvalidToken
	}
	_, err = s.c.Store.ChangePassword(ctx, userID, hash, keepSessionID, true)
	return &EmailSignInAdded{Email: link.Email, NoticeTo: u.Email}, err
}

// addLink is changeLink for an AddEmailSignIn link and an account that has no
// password: setting one here must never replace one without asking for it.
func (s *Service) addLink(ctx context.Context, userID, tok string) (*User, *Link, error) {
	u, link, err := s.changeLink(ctx, userID, tok, addMark)
	if err != nil {
		return nil, nil, err
	}
	if u.PasswordHash != "" {
		return nil, nil, ErrHasPassword
	}
	return u, link, nil
}

// byAddress is the account that signs in with a normalised address, or nil: the
// one that proved it as its own, the one it was added to, or the one that
// registered it and never confirmed. In that order: a proven address is never
// shadowed by a registration that proves nothing.
//
// It always asks the store both ways, so its time says nothing about which one
// matched.
func (s *Service) byAddress(ctx context.Context, email string) (*User, error) {
	own, err := s.c.Store.UserByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	added, err := s.c.Store.UserByIdentity(ctx, EmailProvider, email)
	if err != nil {
		return nil, err
	}
	if added == nil || own != nil && own.Verified {
		return own, nil
	}
	return added, nil
}

// addedElsewhere says whether email was added to another account than userID.
func (s *Service) addedElsewhere(ctx context.Context, email, userID string) (bool, error) {
	u, err := s.c.Store.UserByIdentity(ctx, EmailProvider, email)
	return u != nil && u.ID != userID, err
}

// resetEmail is the own address of the account a reset link is for, by which
// the store knows it: the link may have gone to the added one.
func (s *Service) resetEmail(ctx context.Context, link *Link) (string, error) {
	added, err := s.c.Store.UserByIdentity(ctx, EmailProvider, link.Email)
	if err != nil || added == nil {
		return link.Email, err
	}
	if added.ID == link.UserID {
		return added.Email, nil
	}
	// A reset also proves the address, which another account has by now: as in
	// consumeVerify.
	u, err := s.c.Store.UserByID(ctx, link.UserID)
	if err != nil {
		return "", err
	}
	if u == nil || !u.Verified {
		return "", ErrInvalidToken
	}
	return link.Email, nil
}
