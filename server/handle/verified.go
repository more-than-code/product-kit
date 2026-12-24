package handle

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// NoticePeriod is how long an organization has to pick another name once a verified one is given its
// name, before it is renamed.
const NoticePeriod = 14 * 24 * time.Hour

// Kind is how an organization proved that a name is its own. The badge says it, so a product answers
// it beside the organization's name; the evidence stays with the operators.
type Kind string

const (
	KindGitHub   Kind = "github"   // it owns the GitHub organization or account with this name
	KindOperator Kind = "operator" // one of the product's own staff checked it by hand
)

// Proof is kept with one name of one organization. The organization is verified while its current name
// has a proof: a rename to another name leaves the badge behind, and going back finds it again.
type Proof struct {
	Kind Kind
	// Evidence is for the operators and never shown to others: GitHub's numeric id of the account,
	// since a login given up on GitHub can pass to someone else, or the operator's note.
	Evidence string
}

// The refusals of a Verifier, beside those of this package. Status gives each its answer.
var (
	// ErrVerified: the name is locked. An operator settles it when two can prove one name.
	ErrVerified        = errors.New("handle: the name belongs to a verified organization")
	ErrNotProved       = errors.New("handle: the proof is not for this name")
	ErrNotOperator     = errors.New("handle: only an operator decides this")
	ErrNoOrg           = errors.New("handle: no such organization")
	ErrNotOwn          = errors.New("handle: the name is not the organization's own")
	ErrNotTaken        = errors.New("handle: no other organization has the name")
	ErrTakeoverPending = errors.New("handle: a takeover of the name has started already")
	ErrNoTakeover      = errors.New("handle: no takeover of the name has started")
)

// NotDue refuses to finish a takeover within the notice.
type NotDue struct{ Due time.Time }

func (e *NotDue) Error() string {
	return "handle: the takeover is due at " + e.Due.UTC().Format(time.RFC3339)
}

// The refusal codes of a Verifier, the same in every product.
const (
	CodeVerified        = "name_verified"
	CodeNotProved       = "name_not_proved"
	CodeNotOperator     = "forbidden"
	CodeNotFound        = "not_found"
	CodeNotOwn          = "name_not_own"
	CodeNotTaken        = "name_not_taken"
	CodeTakeoverPending = "takeover_pending"
	CodeTakeoverNotDue  = "takeover_not_due"
)

func verifyStatus(err error) (status int, code string, ok bool) {
	switch {
	case errors.Is(err, ErrVerified):
		return http.StatusConflict, CodeVerified, true
	case errors.Is(err, ErrNotProved):
		return http.StatusConflict, CodeNotProved, true
	case errors.Is(err, ErrNotOperator):
		return http.StatusForbidden, CodeNotOperator, true
	case errors.Is(err, ErrNoOrg), errors.Is(err, ErrNoTakeover):
		return http.StatusNotFound, CodeNotFound, true
	case errors.Is(err, ErrNotOwn):
		return http.StatusConflict, CodeNotOwn, true
	case errors.Is(err, ErrNotTaken):
		return http.StatusConflict, CodeNotTaken, true
	case errors.Is(err, ErrTakeoverPending):
		return http.StatusConflict, CodeTakeoverPending, true
	case errors.As(err, new(*NotDue)):
		return http.StatusConflict, CodeTakeoverNotDue, true
	}
	return 0, "", false
}

// Notice is a takeover that has started.
type Notice struct {
	// HolderOrgID is the organization to tell. It is "" for a name that no organization has any more,
	// or that Hold keeps: then there is nobody to tell and Due is now.
	HolderOrgID string
	// Due is when FinishTakeover may run.
	Due time.Time
}

// Taken is a finished takeover.
type Taken struct {
	OrgID string // the organization that has the name now
	// HolderOrgID is the organization that lost it, "" when none had it.
	HolderOrgID string
	// NewName is what the holder is called now, "" when it had picked another name itself.
	NewName string
}

// VerifyStore is a Store that keeps proofs and takeovers too. The rules of Store hold, atomicity
// included, with three additions:
//
//   - A name with a proof is locked while its organization exists. It is unlocked by RemoveProof and
//     by the organization's deletion.
//   - A name passes to another organization in one place, FinishTakeover. The holder then has nothing
//     left of it: Look says Held to it, and nothing leads from the name to it.
//   - Look and Rename do not answer *TooSoon to an organization whose current name is being taken over
//     or was given to it by FinishTakeover. The name it picks next starts the interval as always.
//     Keep with the current name whether a rename took it: the interval cannot be told by a second
//     name, which FinishTakeover may take away.
//
// handletest.RunVerified checks a real store against these rules.
type VerifyStore interface {
	Store

	// SetProof keeps p with the name, in place of an earlier proof, and ends a takeover of the name
	// that has started. It returns ErrNotOwn when the name is not one of the organization's own, now
	// or earlier.
	SetProof(ctx context.Context, orgID, name string, p Proof) error

	// RemoveProof removes the name's proof. It changes nothing when there is none.
	RemoveProof(ctx context.Context, name string) error

	// StartTakeover keeps that the organization gets the name, with p, once NoticePeriod is over, or
	// at once when no organization has the name. In this order: ErrNoOrg when there is no organization
	// with that id; ErrNotTaken when the name is Free or its own; ErrVerified when the name is locked;
	// ErrTakeoverPending when a takeover of it has started, for whichever organization.
	StartTakeover(ctx context.Context, orgID, name string, p Proof) (Notice, error)

	// CancelTakeover ends a takeover that has started, or returns ErrNoTakeover.
	CancelTakeover(ctx context.Context, name string) error

	// FinishTakeover gives the name to the organization that StartTakeover named, as its current name
	// and with its proof; its name before stays its own, and the 30 days start for it. When the name
	// is still the holder's current one, the holder is renamed to newName. It returns ErrNoTakeover
	// when none has started or the organization that asked is deleted, *NotDue before the time, and
	// ErrUnavailable when newName is needed and taken. A refusal changes nothing.
	FinishTakeover(ctx context.Context, name, newName string) (Taken, error)
}

// Verifier marks organizations as verified and gives them their names. Safe for concurrent use.
//
// The product decides who may call it: Verify is for an owner of the organization or an operator,
// everything else is an operator's or the product's own job.
type Verifier struct{ store VerifyStore }

// NewVerifier returns a Verifier over the store that the product's Service uses.
func NewVerifier(store VerifyStore) (*Verifier, error) {
	if store == nil {
		return nil, errors.New("handle: a VerifyStore is required")
	}
	return &Verifier{store}, nil
}

// Claim is an organization's proof that a name is its own.
type Claim struct {
	OrgID string
	Name  string
	Proof Proof
	// GitHubAccount is the GitHub organization or account that the person proved to own, for
	// KindGitHub. Take it from GitHub's answer, never from the request.
	GitHubAccount string
	// Operator is one of the product's own staff, deciding this themselves.
	Operator bool
}

// check returns the claimed name clean when the proof is good for it.
func (c Claim) check() (string, error) {
	name, err := Clean(c.Name)
	if err != nil {
		return "", err
	}
	if c.OrgID == "" || strings.TrimSpace(c.Proof.Evidence) == "" {
		return "", errors.New("handle: a claim needs an organization and its evidence")
	}
	switch c.Proof.Kind {
	case KindGitHub:
		if !strings.EqualFold(c.GitHubAccount, name) {
			return "", ErrNotProved
		}
	case KindOperator:
		if !c.Operator {
			return "", ErrNotOperator
		}
	default:
		return "", fmt.Errorf("handle: unknown kind of proof %q", c.Proof.Kind)
	}
	return name, nil
}

// Verify keeps the proof for a name the organization has. From then on nobody else gets the name.
// It replaces an earlier proof, so do not call it for an owner whose name an operator verified: the
// check by hand would be lost, and the badge would then hang on GitHub.
func (v *Verifier) Verify(ctx context.Context, c Claim) error {
	name, err := c.check()
	if err != nil {
		return err
	}
	return v.store.SetProof(ctx, c.OrgID, name, c.Proof)
}

// Unverify removes the proof of a name. The organization keeps the name, like any unverified one.
func (v *Verifier) Unverify(ctx context.Context, name string) error {
	name, err := Clean(name)
	if err != nil {
		return err
	}
	return v.store.RemoveProof(ctx, name)
}

// StartTakeover gives notice that the claiming organization gets a name that an unverified one has.
// It needs an operator's yes for every kind of proof. The product then tells the holder's owners who
// was verified, by which proof, and the day. For a free name there is nothing to take: Rename, then
// Verify.
func (v *Verifier) StartTakeover(ctx context.Context, c Claim) (Notice, error) {
	name, err := c.check()
	if err != nil {
		return Notice{}, err
	}
	if !c.Operator {
		return Notice{}, ErrNotOperator
	}
	return v.store.StartTakeover(ctx, c.OrgID, name, c.Proof)
}

// CancelTakeover stops a takeover before it is finished. Starting it again gives the whole notice again.
func (v *Verifier) CancelTakeover(ctx context.Context, name string) error {
	name, err := Clean(name)
	if err != nil {
		return err
	}
	return v.store.CancelTakeover(ctx, name)
}

// FinishTakeover gives the name over once the notice has ended. The product runs it for each takeover
// that is due, and first checks the proof again: when it no longer holds, it calls CancelTakeover.
func (v *Verifier) FinishTakeover(ctx context.Context, name string) (Taken, error) {
	name, err := Clean(name)
	if err != nil {
		return Taken{}, err
	}
	for range 5 {
		taken, err := v.store.FinishTakeover(ctx, name, forcedName(name))
		if !errors.Is(err, ErrUnavailable) {
			return taken, err
		}
	}
	return Taken{}, errors.New("handle: no free name found for the organization that loses its name")
}

// forcedLetters has no vowels, which could spell a word, and no digit that passes for a letter.
const forcedLetters = "bcdfghjkmnpqrstvwxz2346789"

// forcedName is name with a hyphen and four random characters, cut to fit MaxLen.
func forcedName(name string) string {
	if longest := MaxLen - 5; len(name) > longest {
		name = strings.TrimRight(name[:longest], "-")
	}
	end := make([]byte, 0, 4)
	var b [1]byte
	for len(end) < 4 {
		rand.Read(b[:])
		// Below 234, a multiple of 26, so that every character is as likely.
		if n := len(forcedLetters); int(b[0]) < 256/n*n {
			end = append(end, forcedLetters[int(b[0])%n])
		}
	}
	return name + "-" + string(end)
}
