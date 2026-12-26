package account

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/jsjson"
)

// ProofTTL is how long after signing in a person may change the ways to sign
// in without giving the password again.
const ProofTTL = 10 * time.Minute

// addPrefix starts the note an "add this method" handshake carries.
const addPrefix = "account-add:"

// maxSubject bounds an identity's subject, for the store.
const maxSubject = 255

// IdentitySignIn is SignInWithIdentity's outcome.
type IdentitySignIn struct {
	UserID string
	// Created says the account is new; Linked that the identity was just
	// attached to an account that existed.
	Created, Linked bool
	// NoticeTo is the account's address when an account that had proved it
	// just gained this way in, which the product tells; "" otherwise, and once
	// it had Limits.MethodNoticeDay notices today.
	NoticeTo string
}

// SignInWithIdentity signs in the person a provider identified (package
// signin/google checked the ID token) and returns the user id. Refusals:
// ErrInvalid, ErrIdentityUnverified, ErrIdentityConflict, ErrSignInFirst,
// ErrNoAccount.
//
// An identity seen before signs in to its account, found by provider and
// subject, never by address. A new one needs the provider's own word that
// the address is proven. Then:
//
//   - No account has the address: one is created when allowCreate says the
//     product's conditions for a new account (the age box) are met.
//   - An account has it but never proved it: whoever registered it may not own
//     the address, so the identity takes it over, and its password, sessions
//     and pending links go (Store.LinkIdentity).
//   - An account proved it: the identity joins only when the provider runs the
//     mailbox (Identity.HostsMailbox), and the product mails NoticeTo about it.
//     Otherwise it is ErrSignInFirst: a provider can have checked an address
//     years ago that is someone else's now. The address added to an account
//     (AddEmailSignIn) counts as one it proved.
//
// An account already linked to another subject of the same provider is not
// linked again: an address can pass to another person at the provider, and
// the subject, not the address, says who someone is.
//
// The callback of a handshake that adds a method (IsAdd) goes to AddIdentity
// instead, never here.
func (s *Service) SignInWithIdentity(ctx context.Context, id Identity, allowCreate bool) (*IdentitySignIn, error) {
	if !id.wellFormed() {
		return nil, ErrInvalid
	}
	label := id.label()
	// More than one pass only after losing a race: the account was created,
	// proved, moved or linked by another request between two steps.
	for range 3 {
		u, err := s.c.Store.UserByIdentity(ctx, id.Provider, id.Subject)
		if err != nil {
			return nil, err
		}
		if u != nil {
			if label != "" {
				if err := s.c.Store.LabelIdentity(ctx, id.Provider, id.Subject, label); err != nil {
					return nil, err
				}
			}
			return &IdentitySignIn{UserID: u.ID}, nil
		}
		if !id.EmailVerified {
			return nil, ErrIdentityUnverified
		}
		email, ok := NormalEmail(id.Email)
		if !ok {
			return nil, ErrInvalid
		}
		u, err = s.byAddress(ctx, email)
		if err != nil {
			return nil, err
		}
		if u == nil {
			if !allowCreate {
				return nil, ErrNoAccount
			}
			newID, created, err := s.c.Store.CreateUser(ctx, NewUser{
				Email: email, Name: displayName(id.Name, email), Verified: true, Picture: id.Picture,
				Identity: &Identity{Provider: id.Provider, Subject: id.Subject, Label: label},
			})
			if err != nil {
				return nil, err
			}
			if created {
				return &IdentitySignIn{UserID: newID, Created: true}, nil
			}
			continue
		}
		found := email
		if u.Verified && email != lowerTrim(u.Email) {
			// Found by the address added to it (AddEmailSignIn), which is proven
			// too; the store knows the account by its own.
			if !id.HostsMailbox {
				return nil, ErrSignInFirst
			}
			found = u.Email
		}
		res, err := s.c.Store.LinkIdentity(ctx, Join{
			UserID: u.ID, Provider: id.Provider, Subject: id.Subject, Label: label, Email: found,
			// Only for an account read as proven: one proved since then comes
			// back as IdentityProven, so NoticeTo is never missed.
			AllowProven: id.HostsMailbox && u.Verified,
		})
		if err != nil {
			return nil, err
		}
		switch res {
		case IdentityLinked:
			in := &IdentitySignIn{UserID: u.ID, Linked: true}
			if u.Verified {
				in.NoticeTo = s.noticeTo(ctx, u)
			}
			return in, nil
		case IdentityConflict:
			return nil, ErrIdentityConflict
		case IdentityProven:
			if !id.HostsMailbox {
				return nil, ErrSignInFirst
			}
		}
	}
	return nil, errors.New("account: the account for this identity could be neither created nor found")
}

// Methods are the ways to sign in to an account. It encodes to the JSON the
// kit's web card reads.
type Methods struct {
	// Password says the account has one.
	Password bool `json:"password"`
	// AddedEmail is the address added as one more way in (AddEmailSignIn),
	// which signs in with the same password as the account's own; "" for none.
	AddedEmail string `json:"added_email,omitempty"`
	// Identities are the providers, without EmailProvider. Never nil.
	Identities []LinkedIdentity `json:"identities"`
	// Fresh says that this session is itself the proof a change needs, so the
	// page asks for no password.
	Fresh bool `json:"fresh"`
}

// Methods lists the ways to sign in to a signed-in user's account. signedInAt
// is Proof.SignedInAt. The only refusal is ErrNoAccount.
func (s *Service) Methods(ctx context.Context, userID string, signedInAt time.Time) (*Methods, error) {
	u, err := s.c.Store.UserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, ErrNoAccount
	}
	ids, err := s.c.Store.Identities(ctx, userID)
	if err != nil {
		return nil, err
	}
	m := &Methods{Password: u.PasswordHash != "", Identities: []LinkedIdentity{}, Fresh: s.fresh(signedInAt)}
	for _, id := range ids {
		if id.Provider == EmailProvider {
			m.AddedEmail = id.Label
		} else {
			m.Identities = append(m.Identities, id)
		}
	}
	return m, nil
}

// Proof is what a signed-in person shows before a change to the ways in:
// whoever holds a stolen session or an unlocked computer has neither.
type Proof struct {
	// SignedInAt is when the person signed in: the session's CreatedAt, not
	// its last use. A product that replaces a session without asking the
	// person to sign in passes the first one's.
	SignedInAt time.Time
	// Password is the account's, from the request; "" when none was given.
	Password string
}

// ProveOwner checks a signed-in user's proof: they signed in within ProofTTL,
// or the password is right. The product calls it before it starts a handshake
// to add a method (with AddData), or before AddIdentity when a phone app sends
// the provider's token in the same request. RemoveIdentity calls it itself.
// Refusals: *RateLimited, ErrInvalid, ErrNoAccount, ErrProofNeeded,
// ErrWrongPassword.
//
// userID is the session's user, never a value from the request. Every call
// takes a slot of Limits.Methods, whatever the outcome.
func (s *Service) ProveOwner(ctx context.Context, userID string, p Proof) error {
	_, err := s.prove(ctx, userID, p)
	return err
}

func (s *Service) prove(ctx context.Context, userID string, p Proof) (*User, error) {
	if err := s.c.Limiter.User(ctx, s.c.Limits.Methods, userID); err != nil {
		return nil, err
	}
	if tooLong(p.Password) {
		return nil, ErrInvalid
	}
	u, err := s.c.Store.UserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	switch {
	case u == nil:
		return nil, ErrNoAccount
	case s.fresh(p.SignedInAt):
		return u, nil
	case u.PasswordHash == "" || p.Password == "":
		return nil, ErrProofNeeded
	case !s.verify(p.Password, u.PasswordHash):
		return nil, ErrWrongPassword
	}
	return u, nil
}

func (s *Service) fresh(signedInAt time.Time) bool {
	return s.c.Now().Sub(signedInAt) <= ProofTTL
}

// AddData is the note (StartOptions.Data) of a handshake that adds a method
// to userID's account. The handshake signs it, so the callback knows that this
// browser proved its owner a few minutes ago. Start one only after ProveOwner.
func AddData(userID string) string { return addPrefix + userID }

// IsAdd says whether a finished handshake was started to add a method
// (AddData). Its callback calls AddIdentity, also when no one is signed in any
// more, and never SignInWithIdentity.
func IsAdd(data string) bool { return strings.HasPrefix(data, addPrefix) }

// AddIdentity puts the identity on the signed-in user's account. userID is the
// session's user ("" for none), and data the handshake's note; a phone app's
// route, which has no handshake, passes AddData(userID) after ProveOwner.
// Refusals: *RateLimited (Limits.ChangeDay, or Limits.ChangeMails with
// Everyone set, for a method that is not on the account yet), ErrWrongAccount
// (the handshake was started by another account, or
// to sign in), ErrInvalid, ErrNoAccount, ErrEmailUnverified, ErrIdentityTaken,
// ErrIdentityConflict (the account has another identity of that provider:
// remove it first).
//
// An account whose own address is not proven gets no new way in
// (ErrEmailUnverified): it would stay when the address's owner takes the
// account over. This matters to a product that opens a session before the
// address is confirmed.
//
// The provider's address need not be the account's, nor be verified: the
// person proved both ends. The account's address stays as it is, and no
// device is signed out.
//
// noticeTo is the account's address, which the product tells about the new way
// in; "" when the identity was on the account already.
func (s *Service) AddIdentity(ctx context.Context, userID, data string, id Identity) (noticeTo string, err error) {
	if userID == "" || data != AddData(userID) {
		return "", ErrWrongAccount
	}
	if !id.wellFormed() {
		return "", ErrInvalid
	}
	u, err := s.c.Store.UserByID(ctx, userID)
	if err != nil {
		return "", err
	}
	if u == nil {
		return "", ErrNoAccount
	}
	if !u.Verified {
		return "", ErrEmailUnverified
	}
	prior, err := s.c.Store.UserByIdentity(ctx, id.Provider, id.Subject)
	if err != nil {
		return "", err
	}
	if prior == nil {
		// The product mails about each new way in, so a robot that adds and
		// removes one is stopped here: the notice itself is never held back.
		if err := s.c.Limiter.User(ctx, s.c.Limits.ChangeDay, userID); err != nil {
			return "", err
		}
		if err := s.total(ctx, s.c.Limits.ChangeMails); err != nil {
			return "", err
		}
	}
	res, err := s.c.Store.LinkIdentity(ctx, Join{
		UserID: userID, Provider: id.Provider, Subject: id.Subject, Label: id.label(), AllowProven: true,
	})
	if err != nil {
		return "", err
	}
	switch res {
	case IdentityLinked:
		if prior != nil {
			return "", nil
		}
		return u.Email, nil
	case IdentityTaken:
		return "", ErrIdentityTaken
	case IdentityConflict:
		return "", ErrIdentityConflict
	case IdentityMoved:
		return "", ErrNoAccount
	}
	return "", errors.New("account: the store refused to add an identity for its signed-in user")
}

// RemoveIdentity takes a provider's sign-in off the signed-in user's account,
// after the same proof as ProveOwner. Refusals: ProveOwner's, and
// ErrLastMethod when it is the only way in.
//
// Every session but keepSessionID (the one making the request) is signed out,
// so whoever used that method does not stay in. A provider that runs the
// mailbox of the account's own address can join again at the next sign-in with
// it (SignInWithIdentity): removing a method does not take the mailbox away.
//
// noticeTo is the account's address, which the product tells about it; ""
// when the account had no such method, or had Limits.MethodNoticeDay notices
// today.
func (s *Service) RemoveIdentity(ctx context.Context, userID, provider, keepSessionID string, p Proof) (noticeTo string, err error) {
	u, err := s.prove(ctx, userID, p)
	if err != nil {
		return "", err
	}
	res, err := s.c.Store.UnlinkIdentity(ctx, userID, provider, keepSessionID)
	if err != nil {
		return "", err
	}
	switch res {
	case IdentityUnlinked:
		return s.noticeTo(ctx, u), nil
	case IdentityLast:
		return "", ErrLastMethod
	}
	return "", nil
}

// noticeTo is where a change of the ways in that has happened is told: the
// account's address, or "" once it had its notices for the day. A limit that
// cannot be counted holds no notice back.
func (s *Service) noticeTo(ctx context.Context, u *User) string {
	if limited(s.c.Limiter.User(ctx, s.c.Limits.MethodNoticeDay, u.ID)) {
		return ""
	}
	return u.Email
}

func (id Identity) wellFormed() bool {
	// EmailProvider is AddEmailSignIn's own: no provider speaks for it.
	return id.Provider != "" && id.Provider != EmailProvider && id.Subject != "" && len(id.Provider) <= 64 && len(id.Subject) <= maxSubject
}

// label is what the list of methods shows, bounded for the store.
func (id Identity) label() string {
	l := jsjson.Trim(id.Label)
	if l == "" {
		l = jsjson.Trim(id.Email)
	}
	return cut16(strings.ToValidUTF8(l, ""), maxLabel)
}
