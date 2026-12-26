package account

import "context"

// EmailSignInRequest is AddEmailSignIn's outcome.
type EmailSignInRequest struct {
	Email string // normalised, as given
	// NoticeTo is the account's current address, which the product tells at
	// once that another address was asked for, whatever that one is. "" means
	// that there is nobody else to tell: Email is the account's own address. A
	// notice is never held back: without room for it the request is refused.
	NoticeTo string
	// Later looks the address up and returns the mail to send to it:
	// MailAddEmail, MailAddressTaken, MailReset for the account's own address,
	// or nil when a taken one had its mails for the day (Limits.TakenEmailDay).
	// The product answers first, the same in every case.
	Later Later
}

// AddEmailSignIn starts giving a signed-in user who has no password (they sign
// in with a provider) an address and a password as one more way in. The
// address need not be the provider's. An account has one address: once
// ConfirmEmailSignIn has run, the added one is it, and it is where the product
// writes to and where a reset link goes. Until then nothing changes.
//
// An address with a confirmed account is never added, and accounts are never
// merged. Only the mail to that address says so (MailAddressTaken), so the
// answer tells nobody which addresses have an account. An address that was
// registered and never confirmed can be added.
//
// userID is the session's user, never a value from the request, and p is
// checked as in ProveOwner. Refusals: *RateLimited (Limits.Methods, ChangeDay,
// or ChangeMails with Everyone set), ErrNoAccount, ErrProofNeeded, ErrInvalid,
// ErrHasPassword (such an account moves its address with ChangeEmail),
// ErrEmailUnverified (its own address is not proven yet), and ErrWrongPassword.
//
// The link is stored with PurposeChangeEmail, so a request voids the user's
// pending change of address and CancelEmailChange voids this one.
func (s *Service) AddEmailSignIn(ctx context.Context, userID, email string, p Proof) (*EmailSignInRequest, error) {
	u, err := s.prove(ctx, userID, p)
	if err != nil {
		return nil, err
	}
	email, ok := NormalEmail(email)
	if !ok {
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
	if email == lowerTrim(u.Email) {
		return &EmailSignInRequest{Email: email, Later: func(ctx context.Context) (*Mail, error) {
			tok, err := s.issueLink(ctx, userID, PurposeReset, u.Email, nil)
			if err != nil {
				return nil, err
			}
			return &Mail{Kind: MailReset, To: u.Email, Token: tok}, nil
		}}, nil
	}
	return &EmailSignInRequest{Email: email, NoticeTo: u.Email, Later: func(ctx context.Context) (*Mail, error) {
		holder, err := s.c.Store.UserByEmail(ctx, email)
		if err != nil {
			return nil, err
		}
		// Also for an address that is taken: a new link voids the user's older
		// one, and an older one that still worked would tell them.
		tok, err := s.issueLink(ctx, userID, PurposeChangeEmail, email, nil)
		if err != nil {
			return nil, err
		}
		if holder != nil && holder.Verified {
			return s.ownerMail(ctx, holder, MailAddressTaken)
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

// ConfirmEmailSignIn uses a MailAddEmail link up: the account moves to the
// link's address, and newPlain becomes its password. userID is the session's
// user: only the account that asked can finish. The product's route needs a
// signed-in user; a person who opens the link signed out signs in as before
// and comes back to it. Refusals: *RateLimited (Limits.Verify),
// ErrWeakPassword, ErrInvalidToken, ErrWrongAccount and ErrHasPassword (after
// these the link stays usable, unless it was no longer), ErrEmailTaken (the
// address got a confirmed account since the link was sent; nothing changed).
//
// Every session of the account but keepSessionID (the one making the request;
// "" keeps none) is signed out. The product mails Confirmed.NoticeTo, the
// address the account had, that it is done and how to reach support.
//
// The address and the password are two steps of the store. When only the
// second fails, both results are set: the error, and a Confirmed whose NoticeTo
// is still to be told. The person sets the password with "forgot password".
func (s *Service) ConfirmEmailSignIn(ctx context.Context, userID, keepSessionID, tok, newPlain, ip string) (*Confirmed, error) {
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
	done, err := s.moveEmail(ctx, u, keepSessionID, tok)
	if err != nil {
		return nil, err
	}
	_, err = s.c.Store.ChangePassword(ctx, userID, hash, keepSessionID, false)
	return done, err
}

// addLink is changeLink for an account that has no password: setting one here
// must never replace one without asking for it.
func (s *Service) addLink(ctx context.Context, userID, tok string) (*User, *Link, error) {
	u, link, err := s.changeLink(ctx, userID, tok)
	if err != nil {
		return nil, nil, err
	}
	if u.PasswordHash != "" {
		return nil, nil, ErrHasPassword
	}
	return u, link, nil
}
