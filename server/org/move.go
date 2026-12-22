package org

import (
	"context"
	"errors"
	"maps"

	"github.com/more-than-code/product-kit/server/role"
)

// ToolMove is the MCP tool that moves a project, named the same in every product.
const ToolMove = "move_project"

// The refusals of a move, beside ErrForbidden.
var (
	ErrSameOrg = errors.New("org: the project is in this organization already")
	// ErrProjectChanged: the project is no longer in the organization it was to be moved out of.
	ErrProjectChanged = errors.New("org: the project has moved or is gone")
)

// The refusal codes of a move, the same in every product.
const (
	CodeSameOrg        = "project_same_org"
	CodeProjectChanged = "project_changed"
	CodeMoveBlocked    = "project_move_blocked"
)

// MoveBlocked refuses a move while something holds the project where it is. Nothing has changed.
type MoveBlocked struct{ Blockers }

func (e *MoveBlocked) Error() string { return "org: something holds the project in its organization" }

// Fields are the answer's fields beside the code: what the page and an agent name to the person.
func (e *MoveBlocked) Fields() map[string]any {
	return map[string]any{"blockers": e.Counts, "name_taken": e.NameTaken}
}

// Blockers is what holds a project in its organization.
type Blockers struct {
	// Counts has how many of each kind, under the product's own names ("running_jobs"). A kind with
	// none is left out.
	Counts map[string]int `json:"blockers"`
	// NameTaken: the target has a project of this name.
	NameTaken bool `json:"name_taken"`
}

// Any reports whether anything holds the project.
func (b Blockers) Any() bool { return len(b.Counts) > 0 || b.NameTaken }

// Move is a request: PersonID moves the project from one organization into another.
type Move struct{ PersonID, ProjectID, FromOrgID, ToOrgID string }

// Leaving counts what does not follow the project.
type Leaving struct {
	// People reach the project now and will not after the move: members of the old organization and
	// people in this project only, without those who are in the new organization.
	People int `json:"people"`
	// Invites are pending invitations and live share links to the project. The move revokes them.
	Invites int `json:"invites"`
}

// Preview is what a move would do, for the dialog to show before the person confirms.
type Preview struct {
	Leaving
	Blockers
}

// Warning is something the project used that the new organization lacks. The move went through.
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Moved is what a move did.
type Moved struct {
	Leaving
	Warnings []Warning `json:"warnings"`
}

// MoveFacts are what MoveTx.Lock reads.
type MoveFacts struct {
	// FromRole and ToRole are the person's roles in the two organizations, "" for none or for an
	// organization that does not exist.
	FromRole, ToRole string
	// InFrom: the project exists and is in the organization it is to leave.
	InFrom bool
}

// MoveStore is the product's storage for moving a project. orgtest.RunMove checks a real store.
type MoveStore interface {
	// MoveTx runs f in one transaction and commits when f returns nil. On an error it rolls everything
	// back and returns that error.
	MoveTx(ctx context.Context, f func(MoveTx) error) error
}

// MoveTx is one move's transaction. Mover calls the methods in the order they are listed here.
type MoveTx interface {
	// Lock locks both organizations, always in the order of their ids so that two moves cannot wait
	// for each other, then the project, and only then reads the facts. Whatever makes a project or
	// changes a role in an organization must take the same lock.
	Lock(ctx context.Context, m Move) (MoveFacts, error)

	// Blockers returns what holds the project: the product's own kinds, such as a running job, and
	// whether the target has a project of this name.
	Blockers(ctx context.Context, m Move) (Blockers, error)

	// Leaving counts what will not follow.
	Leaving(ctx context.Context, m Move) (Leaving, error)

	// Rewrite puts the project, with its id, and every row of it that stores the organization into the
	// target. It ends the places of people who were in this project only and revokes its pending
	// invitations and share links.
	Rewrite(ctx context.Context, m Move) ([]Warning, error)

	// Audit records the move in one organization's log. It is called for each of the two.
	Audit(ctx context.Context, m Move, orgID string) error
}

// Mover moves projects between organizations. Safe for concurrent use.
type Mover struct{ store MoveStore }

// NewMover returns a Mover over the product's MoveStore.
func NewMover(store MoveStore) (*Mover, error) {
	if store == nil {
		return nil, errors.New("org: a MoveStore is required")
	}
	return &Mover{store}, nil
}

// Preview says what the move would do and what holds it, and changes nothing. A blocked move is no
// error here; the other refusals are Move's.
func (v *Mover) Preview(ctx context.Context, m Move) (Preview, error) {
	var p Preview
	err := v.store.MoveTx(ctx, func(tx MoveTx) (err error) {
		p, err = look(ctx, tx, m)
		return err
	})
	if err != nil {
		return Preview{}, err
	}
	return p, nil
}

// Move moves the project. The person must own both organizations.
func (v *Mover) Move(ctx context.Context, m Move) (Moved, error) {
	var out Moved
	err := v.store.MoveTx(ctx, func(tx MoveTx) error {
		p, err := look(ctx, tx, m)
		if err != nil {
			return err
		}
		if p.Any() {
			return &MoveBlocked{p.Blockers}
		}
		warnings, err := tx.Rewrite(ctx, m)
		if err != nil {
			return err
		}
		if warnings == nil {
			warnings = []Warning{} // [] in the answer, not null
		}
		out = Moved{Leaving: p.Leaving, Warnings: warnings}
		if err := tx.Audit(ctx, m, m.FromOrgID); err != nil {
			return err
		}
		return tx.Audit(ctx, m, m.ToOrgID)
	})
	if err != nil {
		return Moved{}, err
	}
	return out, nil
}

// look is every check before the first write.
func look(ctx context.Context, tx MoveTx, m Move) (Preview, error) {
	if m.FromOrgID == m.ToOrgID {
		return Preview{}, ErrSameOrg
	}
	f, err := tx.Lock(ctx, m)
	switch {
	case err != nil:
		return Preview{}, err
	case f.FromRole != role.Owner || f.ToRole != role.Owner:
		return Preview{}, ErrForbidden
	case !f.InFrom:
		return Preview{}, ErrProjectChanged
	}
	b, err := tx.Blockers(ctx, m)
	if err != nil {
		return Preview{}, err
	}
	counts := map[string]int{} // {} in the answer, not null
	maps.Copy(counts, b.Counts)
	maps.DeleteFunc(counts, func(_ string, n int) bool { return n <= 0 })
	b.Counts = counts
	l, err := tx.Leaving(ctx, m)
	return Preview{Leaving: l, Blockers: b}, err
}
