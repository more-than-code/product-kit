// Package standing says whether a person may act in a product, and has the two things that change it: an
// operator blocks a person, and a person deletes their account.
//
// A person is active, blocked, or leaving: their deletion was asked for and is not due yet. Someone can
// be blocked and leaving. State is the one gate for it. A product asks it wherever it accepts a person:
//
//   - at sign-in: State.SignIn. A leaving person gets in, to a page that offers to keep the account.
//   - on every session, agent connection and personal token: State.Act.
//   - on every token of an organization, and when someone joins one: OrgActs, over its owners.
//
// Blocking and leaving also end the sessions and agent connections in the same database step, so the
// very next request is refused. Tokens stay, refused, and work again after an unblock or an undo.
//
// The product owns the tables and their SQL (a Store, checked by standingtest.Run), what an account is
// made of, the schedule of the erase job, the routes and the pages.
package standing

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/operator"
)

// State is where a person stands. The zero value is active. Read it with the session, in the same
// query, and never from a cache.
type State struct {
	Blocked bool
	// Due is when the account is erased, zero for a person who is not leaving.
	Due time.Time
}

// The refusals. Leaving and NeedOwner are refusals too.
var (
	ErrBlocked = errors.New("standing: the account is blocked")
	// ErrPaused: none of the organization's owners may act now.
	ErrPaused = errors.New("standing: the organization is paused")
	// ErrStarted: the date has passed, so the account can no longer be kept.
	ErrStarted = errors.New("standing: the deletion has started")
	// ErrProtected: the person is an operator, or the operator themselves.
	ErrProtected = errors.New("standing: an operator cannot be blocked or deleted by an operator")
	ErrNoPerson  = errors.New("standing: no such person")
	ErrReason    = errors.New("standing: a reason of 1 to 500 characters is required")
	ErrConfirm   = errors.New("standing: what was typed is not the account's name")
)

// Leaving refuses a person whose account is about to be erased.
type Leaving struct{ Due time.Time }

func (e *Leaving) Error() string { return "standing: the account is being deleted" }

// Fields are the answer's fields beside the code.
func (e *Leaving) Fields() map[string]any {
	return map[string]any{"deletion_at": e.Due.UTC().Format(time.RFC3339)}
}

// NeedOwner refuses a deletion while the person owns organizations with other people in them.
type NeedOwner struct{ Orgs []Org }

func (e *NeedOwner) Error() string { return "standing: organizations with other people need an owner" }

// Fields are the answer's fields beside the code: the organizations to hand over or delete first.
func (e *NeedOwner) Fields() map[string]any { return map[string]any{"organizations": e.Orgs} }

// The refusal codes, the same in every product.
const (
	CodeBlocked   = "account_blocked"
	CodeLeaving   = "account_leaving"
	CodePaused    = "organization_paused"
	CodeStarted   = "deletion_started"
	CodeNeedOwner = "organizations_need_owner"
	CodeProtected = "operator_protected"
	CodeNoPerson  = "not_found"
	CodeInvalid   = "invalid_input"
)

// Status is the HTTP status and error code for a refusal of this package or of server/operator; ok is
// false for any other error, which is the server's own fault (a 500).
func Status(err error) (status int, code string, ok bool) {
	switch {
	case errors.Is(err, ErrBlocked):
		return http.StatusForbidden, CodeBlocked, true
	case errors.As(err, new(*Leaving)):
		return http.StatusForbidden, CodeLeaving, true
	case errors.Is(err, ErrPaused):
		return http.StatusForbidden, CodePaused, true
	case errors.Is(err, ErrStarted):
		return http.StatusConflict, CodeStarted, true
	case errors.As(err, new(*NeedOwner)):
		return http.StatusConflict, CodeNeedOwner, true
	case errors.Is(err, ErrProtected):
		return http.StatusConflict, CodeProtected, true
	case errors.Is(err, ErrNoPerson):
		return http.StatusNotFound, CodeNoPerson, true
	case errors.Is(err, ErrReason), errors.Is(err, ErrConfirm):
		return http.StatusBadRequest, CodeInvalid, true
	}
	return operator.Status(err)
}

// SignIn is nil when the person may sign in, else ErrBlocked. A leaving person may, and then reaches
// only what lets them keep the account: Act refuses the rest.
func (s State) SignIn() error {
	if s.Blocked {
		return ErrBlocked
	}
	return nil
}

// Act is nil when the person may act, else ErrBlocked or *Leaving. A session of a leaving person may
// still do three things, so ask SignIn on their routes instead: say who is signed in, keep the account
// (Service.Keep), and sign out.
func (s State) Act() error {
	if s.Blocked {
		return ErrBlocked
	}
	if !s.Due.IsZero() {
		return &Leaving{s.Due}
	}
	return nil
}

// OrgActs is nil when an organization's tokens work and people can join it: at least one of its owners
// may act. Else it is ErrPaused. With no owner at all it is paused too.
func OrgActs(owners ...State) error {
	for _, o := range owners {
		if o.Act() == nil {
			return nil
		}
	}
	return ErrPaused
}

// ConfirmName is nil when typed is the account's name, such as a GitHub login, in any case. It stops an
// accident, not a thief. An account with a password or an email address confirms with
// account.ConfirmOwner instead.
func ConfirmName(typed, name string) error {
	if name == "" || !strings.EqualFold(strings.TrimSpace(typed), name) {
		return ErrConfirm
	}
	return nil
}

// Org is an organization the person owns.
type Org struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Personal bool   `json:"personal"` // the person's own account, which nobody else can own
	// Others is how many other people reach it, those in one of its projects only included, whatever
	// their state.
	Others int `json:"-"`
	// Owners is how many of them own it, and ActiveOwners how many of those may act.
	Owners, ActiveOwners int `json:"-"`
}

// Plan is what deleting an account does to the organizations the person owns, for the page to show
// before they confirm. Their places in other organizations end.
type Plan struct {
	// Goes are deleted with the account: nobody else is in them.
	Goes []Org `json:"goes"`
	// NeedOwner have other people and no other owner who may act. The person hands each to another
	// owner, or deletes it, first. A personal one cannot be handed over: they remove its people.
	NeedOwner []Org `json:"need_owner"`
}

// plan sorts the organizations. When the account is erased, another owner of any state is enough: what
// happened to them since must not keep this account from going.
func plan(orgs []Org, erasing bool) Plan {
	p := Plan{Goes: []Org{}, NeedOwner: []Org{}} // [] in the answer, not null
	for _, o := range orgs {
		owners := o.ActiveOwners
		if erasing {
			owners = o.Owners
		}
		switch {
		case o.Others == 0:
			p.Goes = append(p.Goes, o)
		case o.Personal || owners == 0:
			p.NeedOwner = append(p.NeedOwner, o)
		}
	}
	return p
}

// Action names what happened, for the product's audit log.
type Action string

const (
	Blocked   Action = "person.blocked"
	Unblocked Action = "person.unblocked"
	Left      Action = "person.deletion_asked"
	Kept      Action = "person.deletion_undone"
	Erased    Action = "person.erased"
)

// Event is one entry of the audit log.
type Event struct {
	Action Action
	// ActorID is the operator, or the person themselves; "" for the erase job.
	ActorID, PersonID string
	// Reason of a block, for operators to read: never shown to the person, nor in an audit log that an
	// organization can read.
	Reason string
}

// Facts are what Tx.Lock reads.
type Facts struct {
	State
	Exists   bool
	Operator bool // the flag of server/operator
}

// Store is the product's storage. standingtest.Run checks a real one.
type Store interface {
	// Tx runs f in one transaction and commits when f returns nil. On an error it rolls everything back
	// and returns that error. The transaction runs at read committed, Postgres's default: what is read
	// after a lock then holds what the lock's last holder did.
	Tx(ctx context.Context, f func(Tx) error) error

	// Due returns the people whose Due is not after now, at most limit: those never tried first, then
	// the one tried longest ago, and among equals the oldest Due.
	Due(ctx context.Context, now time.Time, limit int) ([]Person, error)

	// Tried stores when the erase job last began on the person, outside any transaction of it, so that
	// it stays when the erase fails. A person who does not exist is no error.
	Tried(ctx context.Context, personID string, at time.Time) error
}

// Person is one whose account is due.
type Person struct {
	ID  string
	Due time.Time
}

// Tx is one transaction. Service calls Lock first, and everything else for that same person.
type Tx interface {
	// Lock locks the person's row for writing and reads the facts. A person who does not exist is no
	// error. Whatever stores a row that names the person must wait for the lock: a foreign key does.
	Lock(ctx context.Context, personID string) (Facts, error)

	// SetBlocked marks the person blocked, with the event's operator and reason, or for nil clears it.
	SetBlocked(ctx context.Context, personID string, by *Event) error

	// SetDue stores when the account goes, or for the zero time clears it, with what Tried stored.
	SetDue(ctx context.Context, personID string, due time.Time) error

	// EndAccess deletes the person's sessions and agent connections, with every code and refresh token
	// of them, mailed link and push device.
	EndAccess(ctx context.Context, personID string) error

	// Orgs locks the organizations the person owns, in the order of their ids, and returns them.
	// Whatever adds a person to an organization or changes a role takes the same lock. Whatever makes a
	// person an owner locks that person first, as Lock does, then the organization, and refuses one who
	// may not act (State.Act).
	Orgs(ctx context.Context, personID string) ([]Org, error)

	// Files names every stored file of the person and of the organizations. Nothing may add one while
	// the locks are held.
	Files(ctx context.Context, personID string, orgIDs []string) ([]string, error)

	// KeepBlock remembers the block of a person about to be erased: the id each of their sign-in
	// providers knows them by and the date, nothing else. A later sign-in with that id is ErrBlocked. One that is remembered already is no
	// error.
	//
	// The sign-in is one transaction at read committed, that of a sign-up included: it makes or finds the
	// account first, then reads the remembered blocks in a statement of its own, and rolls back.
	KeepBlock(ctx context.Context, personID string) error

	// Erase deletes the organizations and the person, with every row that belongs to them or names the
	// person. A row others still need keeps no trace of who the person was.
	Erase(ctx context.Context, personID string, orgIDs []string) error

	// Audit records the event. The entry for Erased must not say who the person was.
	Audit(ctx context.Context, e Event) error
}

// Config is what a product sets.
type Config struct {
	Store     Store
	Operators *operator.Service
	// Wait is how long a person can still keep an account they deleted.
	Wait time.Duration
	// DeleteFiles deletes stored files by the names Tx.Files gave, and stops when ctx ends. A file that
	// is not there is no error. nil for a product that stores none.
	DeleteFiles func(ctx context.Context, names []string) error
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Service blocks people and deletes accounts. Safe for concurrent use.
type Service struct{ c Config }

// New checks c and returns its Service.
func New(c Config) (*Service, error) {
	switch {
	case c.Store == nil || c.Operators == nil:
		return nil, errors.New("standing: a Store and the Operators are required")
	case c.Wait < 24*time.Hour:
		return nil, errors.New("standing: Wait is at least a day")
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return &Service{c}, nil
}

// person runs f with the person locked; one who does not exist is ErrNoPerson.
func (s *Service) person(ctx context.Context, personID string, f func(Tx, Facts) error) error {
	return s.c.Store.Tx(ctx, func(tx Tx) error {
		p, err := tx.Lock(ctx, personID)
		if err != nil {
			return err
		}
		if !p.Exists {
			return ErrNoPerson
		}
		return f(tx, p)
	})
}

// Block refuses the person everywhere from their next request on. operatorID is the signed-in operator;
// anyone else is operator.ErrNotOperator. A person who is blocked already stays blocked, with the first
// reason.
func (s *Service) Block(ctx context.Context, operatorID, personID, reason string) error {
	reason = strings.TrimSpace(reason)
	if err := s.c.Operators.Check(ctx, operatorID); err != nil {
		return err
	}
	if n := len([]rune(reason)); n == 0 || n > 500 {
		return ErrReason
	}
	return s.person(ctx, personID, func(tx Tx, p Facts) error {
		switch {
		case p.Operator || operatorID == personID:
			return ErrProtected
		case p.Blocked:
			return nil
		}
		e := Event{Action: Blocked, ActorID: operatorID, PersonID: personID, Reason: reason}
		if err := tx.SetBlocked(ctx, personID, &e); err != nil {
			return err
		}
		if err := tx.EndAccess(ctx, personID); err != nil {
			return err
		}
		return tx.Audit(ctx, e)
	})
}

// Unblock lets the person in again. They sign in and connect their agents anew; tokens work at once.
func (s *Service) Unblock(ctx context.Context, operatorID, personID string) error {
	if err := s.c.Operators.Check(ctx, operatorID); err != nil {
		return err
	}
	return s.person(ctx, personID, func(tx Tx, p Facts) error {
		if !p.Blocked {
			return nil
		}
		if err := tx.SetBlocked(ctx, personID, nil); err != nil {
			return err
		}
		return tx.Audit(ctx, Event{Action: Unblocked, ActorID: operatorID, PersonID: personID})
	})
}

// Plan says what deleting the account would do now, and changes nothing.
func (s *Service) Plan(ctx context.Context, personID string) (Plan, error) {
	var out Plan
	err := s.person(ctx, personID, func(tx Tx, _ Facts) error {
		orgs, err := tx.Orgs(ctx, personID)
		out = plan(orgs, false)
		return err
	})
	if err != nil {
		return Plan{}, err
	}
	return out, nil
}

// Delete starts the deletion of the signed-in person's own account and returns when it is erased. Take
// their confirmation first, in the same request (account.ConfirmOwner or ConfirmName). It refuses with
// *NeedOwner. Asked again, it keeps the first date.
func (s *Service) Delete(ctx context.Context, personID string) (due time.Time, err error) {
	return s.leave(ctx, personID, personID)
}

// DeleteFor is Delete by an operator, for a person who asked for it and cannot sign in. The wait and
// the refusal are the same. The person can still keep the account, unless they are blocked.
func (s *Service) DeleteFor(ctx context.Context, operatorID, personID string) (due time.Time, err error) {
	if err := s.c.Operators.Check(ctx, operatorID); err != nil {
		return time.Time{}, err
	}
	if operatorID == personID {
		return time.Time{}, ErrProtected
	}
	return s.leave(ctx, operatorID, personID)
}

func (s *Service) leave(ctx context.Context, actorID, personID string) (due time.Time, err error) {
	err = s.person(ctx, personID, func(tx Tx, p Facts) error {
		if actorID != personID && p.Operator {
			return ErrProtected
		}
		if actorID == personID && p.Blocked {
			return ErrBlocked
		}
		if due = p.Due; !due.IsZero() {
			return tx.EndAccess(ctx, personID)
		}
		orgs, err := tx.Orgs(ctx, personID)
		if err != nil {
			return err
		}
		if in := plan(orgs, false).NeedOwner; len(in) > 0 {
			return &NeedOwner{in}
		}
		due = s.c.Now().Add(s.c.Wait).UTC().Truncate(time.Second)
		if err := tx.SetDue(ctx, personID, due); err != nil {
			return err
		}
		if err := tx.EndAccess(ctx, personID); err != nil {
			return err
		}
		return tx.Audit(ctx, Event{Action: Left, ActorID: actorID, PersonID: personID})
	})
	if err != nil {
		return time.Time{}, err
	}
	return due, nil
}

// Keep undoes a deletion that is not due yet: everything is as it was, and the person's other devices
// and agents sign in again. After the date it is ErrStarted, also while the job has not run.
func (s *Service) Keep(ctx context.Context, personID string) error {
	return s.person(ctx, personID, func(tx Tx, p Facts) error {
		switch {
		case p.Blocked:
			return ErrBlocked
		case p.Due.IsZero():
			return nil
		case !s.c.Now().Before(p.Due):
			return ErrStarted
		}
		if err := tx.SetDue(ctx, personID, time.Time{}); err != nil {
			return err
		}
		return tx.Audit(ctx, Event{Action: Kept, ActorID: personID, PersonID: personID})
	})
}

const (
	eraseLimit = 50 // how many accounts one run takes
	eraseShare = 4  // one account may take this part of a run's budget: a quarter
)

// Run is what one EraseDue did.
type Run struct {
	Erased int
	// Failed are still there, for the next run. Log each, louder the older its Due: the product
	// promised a date.
	Failed []Failure
	// More: some due accounts were not looked at yet.
	More bool
}

// Failure is an account that could not be erased. Err can be a *NeedOwner, which needs a person: other
// people came into an organization of theirs, or its other owners left it.
type Failure struct {
	Person
	Err error
}

// EraseDue erases the accounts whose date has passed, and starts no further one once budget has gone by.
// Run it on a schedule, at least once a day; two runs at once do no harm. Each account is one
// transaction: the person and their organizations are locked, the files go before the rows that name
// them, and a failure leaves the account for a later run without stopping this one.
//
// One account cannot hold up the others: it fails when it takes more than a quarter of budget, and one
// that failed goes behind those not tried since. So budget is over four times what the largest account
// needs.
func (s *Service) EraseDue(ctx context.Context, budget time.Duration) (Run, error) {
	stop := time.Now().Add(budget)
	due, err := s.c.Store.Due(ctx, s.c.Now(), eraseLimit+1)
	if err != nil {
		return Run{}, err
	}
	run := Run{More: len(due) > eraseLimit}
	for i, p := range due[:min(len(due), eraseLimit)] {
		if i > 0 && !time.Now().Before(stop) {
			run.More = true
			break
		}
		gone, err := s.try(ctx, p.ID, budget/eraseShare)
		if err != nil {
			run.Failed = append(run.Failed, Failure{p, err})
		} else if gone {
			run.Erased++
		}
	}
	return run, nil
}

// try is erase with a time limit, after noting that the person had their turn.
func (s *Service) try(ctx context.Context, personID string, limit time.Duration) (gone bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if err := s.c.Store.Tried(ctx, personID, s.c.Now()); err != nil {
		return false, err
	}
	return s.erase(ctx, personID)
}

// erase reports false for an account that was kept, or that another run erased.
func (s *Service) erase(ctx context.Context, personID string) (gone bool, err error) {
	err = s.c.Store.Tx(ctx, func(tx Tx) error {
		p, err := tx.Lock(ctx, personID)
		if err != nil || !p.Exists || p.Due.IsZero() || s.c.Now().Before(p.Due) {
			return err
		}
		orgs, err := tx.Orgs(ctx, personID)
		if err != nil {
			return err
		}
		todo := plan(orgs, true)
		if len(todo.NeedOwner) > 0 {
			return &NeedOwner{todo.NeedOwner}
		}
		ids := make([]string, len(todo.Goes))
		for i, o := range todo.Goes {
			ids[i] = o.ID
		}
		files, err := tx.Files(ctx, personID, ids)
		if err != nil {
			return err
		}
		if len(files) > 0 {
			if s.c.DeleteFiles == nil {
				return errors.New("standing: there are files, and Config has no DeleteFiles")
			}
			if err := s.c.DeleteFiles(ctx, files); err != nil {
				return err
			}
		}
		if p.Blocked {
			if err := tx.KeepBlock(ctx, personID); err != nil {
				return err
			}
		}
		if err := tx.Erase(ctx, personID, ids); err != nil {
			return err
		}
		gone = true
		return tx.Audit(ctx, Event{Action: Erased, PersonID: personID})
	})
	return gone && err == nil, err
}
