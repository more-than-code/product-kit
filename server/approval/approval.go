// Package approval holds a write an assistant asked for until the signed-in
// person approves or declines it in the product's web UI.
//
// A product lists its write tools in a Gate. For each call Gate.Decide says,
// from the person's Settings, whether it runs now or is held. Service.Hold
// stores a held call as a pending Change, and the tool answers
// CodeApprovalRequired with the change's id, the approve link and when it
// expires. The assistant reads the outcome with the tool ToolGetChange.
//
// Service.Approve runs the product's own code for the stored call and writes
// the change's status in the same database transaction, so a change is never
// half done: it is approved and saved, failed with nothing saved, or still
// pending. Two approvals of one change run it once.
//
// The product owns the table and its SQL (a Store, checked by
// approvaltest.Run), the tools, the lists, the routes, the page and its words.
// Everything here is scoped by user id, but it does not check who is calling:
// approve, decline, list, read and the settings' route must take the signed-in
// session only, never an agent's token. The change id is not a credential.
package approval

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/more-than-code/product-kit/server/token"
)

// Errors of Service and Store. None carries a change's arguments or result.
var (
	ErrNotFound = errors.New("approval: change not found")
	ErrDecided  = errors.New("approval: change already decided")
	ErrExpired  = errors.New("approval: change expired")
	ErrTooMany  = errors.New("approval: too many changes waiting")
	ErrTooLarge = errors.New("approval: arguments too large")
)

// Status is where a change stands.
type Status string

const (
	Pending  Status = "pending"
	Approved Status = "approved"
	Declined Status = "declined"
	Failed   Status = "failed"  // approved, but the product's code refused it; nothing was saved
	Expired  Status = "expired" // computed: pending at or past ExpiresAt. A store never returns it.
)

// Requester is who asked. For an MCP client ClientID is the product's client key and Name the
// client's display name. A product's own agent passes its own values.
type Requester struct {
	ClientID, GrantID, Name string
	// Unverified: the client named itself (dynamic registration). The page shows a warning.
	Unverified bool
}

// Change is one held write.
type Change struct {
	// ID is token.New(prefix): 32 random bytes. It is no credential, so it is stored as it is; every
	// read and decision is scoped by UserID.
	ID        string
	UserID    string
	Requester Requester
	Tool      string
	Kind      Kind
	Args      json.RawMessage // the parsed, validated arguments as the tool will get them
	ArgsHash  []byte          // SHA-256 of Args as held
	Status    Status
	Result    json.RawMessage // approved: what the tool answered. failed: its refusal. else nil
	CreatedAt time.Time
	ExpiresAt time.Time
	DecidedAt time.Time // zero while pending
}

// State is Status, or Expired for a pending change at or past ExpiresAt.
func (c Change) State(now time.Time) Status {
	if c.Status == Pending && !now.Before(c.ExpiresAt) {
		return Expired
	}
	return c.Status
}

// Store is the product's storage: its table and its SQL. Tx is the product's transaction type
// (pgx.Tx). Every method is one atomic step, also against other calls running at the same time.
// approvaltest.Run checks a real store against these rules.
type Store[Tx any] interface {
	// Hold stores c (Status Pending), unless a pending change with ExpiresAt after now exists for the
	// same UserID, Requester.ClientID, Tool and ArgsHash: then it stores nothing and returns that one.
	// When the user already has maxOpen pending changes with ExpiresAt after now, it stores nothing
	// and returns ErrTooMany. Two concurrent Holds of the same call leave one row.
	Hold(ctx context.Context, c Change, now time.Time, maxOpen int) (Change, error)

	// Get returns the user's change, or nil when no change with that id is that user's.
	Get(ctx context.Context, userID, id string) (*Change, error)

	// List returns the user's changes, newest first (CreatedAt, then ID in the store's own order), at
	// most limit.
	List(ctx context.Context, userID string, limit int) ([]Change, error)

	// Decide runs one transaction:
	//   1. lock the user's change row (SELECT ... FOR UPDATE). None: return ErrNotFound.
	//   2. open a savepoint and call fn with it and the row as stored.
	//   3. fn returned an error: roll the whole transaction back and return that error.
	//   4. d.Undo: roll back to the savepoint. Otherwise release it.
	//   5. write d.Status, d.Result and d.At (as DecidedAt) to the row, commit, and return the row
	//      as written.
	// A panic in fn rolls the whole transaction back and continues up.
	Decide(ctx context.Context, userID, id string,
		fn func(ctx context.Context, tx Tx, c Change) (Decision, error)) (Change, error)
}

// Decision is what Decide's fn answers.
type Decision struct {
	Status Status
	Result json.RawMessage
	At     time.Time
	Undo   bool // drop what fn wrote through tx, keep the decision
}

// Refusal is Apply's error when the product's code refused the change (a stale base, a record that is
// gone). Result is what the assistant and the person are told.
type Refusal struct{ Result json.RawMessage }

func (r *Refusal) Error() string { return "approval: change refused" }

// Event is something that happened to a change.
type Event struct {
	Type   string // "held", "approved", "declined", "failed"
	Change Change // Args and Result cleared
}

// NewChange is a call to hold.
type NewChange struct {
	UserID    string
	Requester Requester
	Tool      string
	Kind      Kind
	Args      json.RawMessage
}

// What a Service's zero fields mean.
const (
	defaultLife         = 7 * 24 * time.Hour
	defaultMaxOpen      = 50
	defaultMaxArgs      = 256 << 10
	defaultApplyTimeout = 30 * time.Second
)

// Service holds changes and decides them.
type Service[Tx any] struct {
	Store Store[Tx] // required
	// Apply runs an approved change's own code through tx, with every check it has: the arguments
	// parsed again, ownership, stale base, locks. Required.
	//   - result, nil: saved. The change becomes Approved with result.
	//   - a *Refusal: the product's code refused it. The change becomes Failed with the refusal's
	//     Result, and everything Apply wrote through tx is undone.
	//   - any other error: nothing is written at all, the change stays Pending, Approve returns it.
	// Apply must write only through tx. Work outside the database (files, mail, a model call) is
	// done after Approve returns, by the caller.
	Apply func(ctx context.Context, tx Tx, c Change) (json.RawMessage, error)

	Life         time.Duration    // how long a change waits; default 7 days
	MaxOpen      int              // pending changes a user may have; default 50
	MaxArgs      int              // bytes of Args; default 256 KiB
	ApplyTimeout time.Duration    // the deadline Apply's context gets; default 30 s
	IDPrefix     string           // passed to token.New; default ""
	Now          func() time.Time // default time.Now
	// Event is told what happened, for the product's audit log, once it is stored. It never carries
	// Args or Result. A retry that found its waiting change is no event.
	Event func(Event)
}

// Hold stores the call as a pending change, or returns the one a retry of it left waiting
// (existing true). It makes the id and the hash and sets the times.
func (s *Service[Tx]) Hold(ctx context.Context, n NewChange) (c Change, existing bool, err error) {
	switch {
	case n.UserID == "":
		return Change{}, false, errors.New("approval: a change needs a user")
	case n.Requester.ClientID == "":
		return Change{}, false, errors.New("approval: a change needs a client")
	case n.Tool == "":
		return Change{}, false, errors.New("approval: a change needs a tool")
	case !n.Kind.known():
		return Change{}, false, errors.New("approval: unknown kind of change")
	case len(n.Args) > or(s.MaxArgs, defaultMaxArgs):
		return Change{}, false, ErrTooLarge
	case !json.Valid(n.Args):
		return Change{}, false, errors.New("approval: arguments are not JSON")
	}
	now := s.now()
	sum := sha256.Sum256(n.Args)
	c = Change{
		ID:        token.New(s.IDPrefix),
		UserID:    n.UserID,
		Requester: n.Requester,
		Tool:      n.Tool,
		Kind:      n.Kind,
		Args:      slices.Clone(n.Args),
		ArgsHash:  sum[:],
		Status:    Pending,
		CreatedAt: now,
		ExpiresAt: now.Add(or(s.Life, defaultLife)),
	}
	stored, err := s.Store.Hold(ctx, c, now, or(s.MaxOpen, defaultMaxOpen))
	if err != nil {
		return Change{}, false, err
	}
	if stored.ID != c.ID {
		return stored, true, nil
	}
	s.event("held", stored)
	return stored, false, nil
}

// Get returns the user's change, or nil. Use Change.State for what to show.
func (s *Service[Tx]) Get(ctx context.Context, userID, id string) (*Change, error) {
	return s.Store.Get(ctx, userID, id)
}

// List returns the user's changes, newest first, at most limit. Use Change.State for what to show.
func (s *Service[Tx]) List(ctx context.Context, userID string, limit int) ([]Change, error) {
	return s.Store.List(ctx, userID, limit)
}

// Approve runs Apply on the stored arguments and records the outcome, in one transaction
// (Store.Decide). The returned change is Approved, or Failed when Apply refused it; it holds Result,
// and the caller decides what of it to show.
//
// Not the user's: ErrNotFound. Not pending: ErrDecided. At or past ExpiresAt: ErrExpired. These and
// any other error of Apply write nothing. When the database fails while committing, the outcome is
// unknown until the change is read again.
func (s *Service[Tx]) Approve(ctx context.Context, userID, id string) (Change, error) {
	return s.decide(ctx, userID, id, func(ctx context.Context, tx Tx, c Change) (Decision, error) {
		ctx, cancel := context.WithTimeout(ctx, or(s.ApplyTimeout, defaultApplyTimeout))
		defer cancel()
		result, err := s.Apply(ctx, tx, c)
		var refusal *Refusal
		if errors.As(err, &refusal) {
			return Decision{Status: Failed, Result: refusal.Result, Undo: true}, nil
		}
		if err != nil {
			return Decision{}, err
		}
		return Decision{Status: Approved, Result: result}, nil
	})
}

// Decline records Declined. Same refusals as Approve. Apply is not called.
func (s *Service[Tx]) Decline(ctx context.Context, userID, id string) (Change, error) {
	return s.decide(ctx, userID, id, func(context.Context, Tx, Change) (Decision, error) {
		return Decision{Status: Declined}, nil
	})
}

// decide checks the change under the store's row lock, so of two decisions at once only the first
// runs fn.
func (s *Service[Tx]) decide(ctx context.Context, userID, id string, fn func(context.Context, Tx, Change) (Decision, error)) (Change, error) {
	c, err := s.Store.Decide(ctx, userID, id, func(ctx context.Context, tx Tx, c Change) (Decision, error) {
		now := s.now()
		switch c.State(now) {
		case Pending:
		case Expired:
			return Decision{}, ErrExpired
		default:
			return Decision{}, ErrDecided
		}
		d, err := fn(ctx, tx, c)
		d.At = now
		return d, err
	})
	if err != nil {
		return Change{}, err
	}
	s.event(string(c.Status), c)
	return c, nil
}

// now is in whole microseconds, as Postgres keeps time, so a change reads back with the times Hold
// answered.
func (s *Service[Tx]) now() time.Time {
	if s.Now != nil {
		return s.Now().Truncate(time.Microsecond)
	}
	return time.Now().Truncate(time.Microsecond)
}

func (s *Service[Tx]) event(typ string, c Change) {
	if s.Event == nil {
		return
	}
	c.Args, c.Result = nil, nil
	s.Event(Event{Type: typ, Change: c})
}

func or[T int | time.Duration](v, def T) T {
	if v > 0 {
		return v
	}
	return def
}
