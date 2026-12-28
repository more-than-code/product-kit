// Package org has the rules for accounts, organizations and their members.
//
// There is one kind of owner, the organization. An account is the
// organization a person gets at sign-up, marked personal; pages call it "Your
// account". It is its person's alone: nobody else joins it. In every other way it
// is an ordinary organization, and a Converter turns it into one, which is how a
// person shares what is in it. A person makes further
// organizations and owns them, MaxOwned in all. An organization always keeps
// an owner.
//
// Names come from server/handle; rename an organization with its Rename. The
// product owns the tables and their SQL (a Store, checked by orgtest.Run), how
// people are invited, the routes and the pages.
package org

import (
	"context"
	"errors"
	"net/http"

	"github.com/more-than-code/product-kit/server/handle"
	"github.com/more-than-code/product-kit/server/role"
)

// MaxOwned is how many organizations one person may own, their account included, and still make
// another. Being made an owner of somebody else's organization is not refused.
const MaxOwned = 20

// The MCP tools, named the same in every product.
const (
	ToolList   = "list_orgs"
	ToolCreate = "create_org"
	ToolRename = "rename_org"
)

// The refusals, beside those of server/handle.
var (
	ErrLimit       = errors.New("org: the person owns the most organizations allowed")
	ErrForbidden   = errors.New("org: the person may not do this in the organization")
	ErrNotMember   = errors.New("org: no such member")
	ErrInvalidRole = errors.New("org: a role is owner, admin or member")
	ErrLastOwner   = errors.New("org: the last owner stays")
	// ErrPersonal: the organization is somebody's account, which is that person's alone.
	ErrPersonal = errors.New("org: an account is its person's alone")
)

// The refusal codes, the same in every product.
const (
	CodeLimit       = "org_limit"
	CodeForbidden   = "forbidden"
	CodeNotMember   = "not_found"
	CodeInvalidRole = "invalid_input"
	CodeLastOwner   = "last_owner"
	CodePersonal    = "personal_org"
)

// Status is the HTTP status and error code for a refusal of this package or of server/handle; ok is
// false for any other error, which is the server's own fault (a 500).
func Status(err error) (status int, code string, ok bool) {
	switch {
	case errors.Is(err, ErrLimit):
		return http.StatusConflict, CodeLimit, true
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden, CodeForbidden, true
	case errors.Is(err, ErrNotMember):
		return http.StatusNotFound, CodeNotMember, true
	case errors.Is(err, ErrInvalidRole):
		return http.StatusBadRequest, CodeInvalidRole, true
	case errors.Is(err, ErrLastOwner):
		return http.StatusConflict, CodeLastOwner, true
	case errors.Is(err, ErrPersonal):
		return http.StatusConflict, CodePersonal, true
	case errors.Is(err, ErrNotAccount):
		return http.StatusConflict, CodeNotAccount, true
	case errors.Is(err, ErrSameOrg):
		return http.StatusBadRequest, CodeSameOrg, true
	case errors.Is(err, ErrProjectChanged):
		return http.StatusConflict, CodeProjectChanged, true
	case errors.As(err, new(*MoveBlocked)):
		return http.StatusConflict, CodeMoveBlocked, true
	}
	return handle.Status(err)
}

// Facts are what a Store reads, with the organization locked, before it changes a member.
type Facts struct {
	ActorID, TargetID string
	// ActorRole and TargetRole are their roles of server/role, "" for someone outside the
	// organization. A role of the product's own, such as a person in one project only, ranks below a
	// member: SetRole does not see them, Remove does.
	ActorRole, TargetRole string
	// AccountOf is the person whose account the organization is, "" for any other organization.
	AccountOf string
	Owners    int
}

// Join says whether somebody new may come into the organization with newRole: not into an account. Ask
// it, with the organization locked, before every way in: an invitation accepted, an invite link, a
// person added by hand. Only AccountOf is read. Whether the invitation holds is the product's to say.
func (f Facts) Join(newRole string) error {
	switch {
	case !role.Valid(newRole):
		return ErrInvalidRole
	case f.AccountOf != "":
		return ErrPersonal
	}
	return nil
}

// SetRole says whether the actor may give the target newRole: owners only, and never in an account.
func (f Facts) SetRole(newRole string) error {
	switch {
	case f.ActorRole != role.Owner:
		return ErrForbidden
	case !role.Valid(newRole):
		return ErrInvalidRole
	case !role.Valid(f.TargetRole):
		return ErrNotMember
	case f.TargetRole == newRole:
		return nil
	case f.AccountOf != "":
		return ErrPersonal
	case f.TargetRole == role.Owner && f.Owners <= 1:
		return ErrLastOwner
	}
	return nil
}

// Remove says whether the actor may take the target out: an owner anyone, an admin everyone below
// an admin, and everyone themselves, which is leaving. That holds in an account too, for people who
// came in before accounts refused them.
func (f Facts) Remove() error {
	switch {
	case f.ActorRole == "":
		return ErrForbidden
	case f.TargetRole == "":
		return ErrNotMember
	case f.ActorID != f.TargetID && f.ActorRole != role.Owner && (f.ActorRole != role.Admin || role.AtLeast(f.TargetRole, role.Admin)):
		return ErrForbidden
	case f.TargetID == f.AccountOf:
		return ErrPersonal
	case f.TargetRole == role.Owner && f.Owners <= 1:
		return ErrLastOwner
	}
	return nil
}

// Store is the product's storage: its tables and its SQL. Every method is one atomic step, also
// against other calls running at the same time, and a refusal changes nothing. orgtest.Run checks a
// real store against these rules.
type Store interface {
	// Account returns the person's account, and makes it when they have none: an organization marked
	// personal that they own, with name, or without one for "". It returns handle.ErrUnavailable when
	// it would make one and the name is taken. Two calls at once for one person make one account.
	Account(ctx context.Context, personID, name string) (orgID string, err error)

	// Create makes an organization the person owns, with its name. It returns handle.ErrUnavailable
	// when the name is taken, and ErrLimit when the person owns MaxOwned already.
	Create(ctx context.Context, personID, name string) (orgID string, err error)

	// SetRole gives the person a role when Facts.SetRole allows it, else returns that error. It locks
	// the organization before it reads the Facts: two owners who demote each other at once must not
	// both succeed. An organization that does not exist is ErrForbidden, as for anyone outside it.
	SetRole(ctx context.Context, actorID, orgID, personID, role string) error

	// Remove takes the person out, with what they reach through the organization, when Facts.Remove
	// allows it. The lock and the unknown organization are as in SetRole.
	Remove(ctx context.Context, actorID, orgID, personID string) error
}

// Service makes organizations and changes their members. Safe for concurrent use.
type Service struct {
	store Store
	names *handle.Service
}

// New returns a Service over the product's Store and its names.
func New(store Store, names *handle.Service) (*Service, error) {
	if store == nil || names == nil {
		return nil, errors.New("org: a Store and the names are required")
	}
	return &Service{store: store, names: names}, nil
}

// SignUp returns the person's account and makes it the first time, so it can run at every sign-in. The
// account is named after gitHubLogin, the login the person proved by signing in with GitHub (see
// handle.Ask). When there is none, or it is no name they can take, the account has no name until they
// pick one.
func (s *Service) SignUp(ctx context.Context, personID, gitHubLogin string) (orgID string, err error) {
	name := ""
	if gitHubLogin != "" {
		name, err = s.names.Check(ctx, handle.Ask{PersonID: personID, Name: gitHubLogin, GitHubLogin: gitHubLogin})
		if _, _, refused := handle.Status(err); err != nil && !refused {
			return "", err
		}
	}
	orgID, err = s.store.Account(ctx, personID, name)
	if name != "" && errors.Is(err, handle.ErrUnavailable) { // taken since Check
		return s.store.Account(ctx, personID, "")
	}
	return orgID, err
}

// Create makes an organization a.PersonID owns under a.Name, and returns its name as stored. Leave
// a.OrgID empty, and take a slot of handle.CheckRule first.
func (s *Service) Create(ctx context.Context, a handle.Ask) (orgID, name string, err error) {
	if a.OrgID != "" {
		return "", "", errors.New("org: Create takes no organization id")
	}
	name, err = s.names.Check(ctx, a)
	if err != nil {
		return "", "", err
	}
	orgID, err = s.store.Create(ctx, a.PersonID, name)
	if err != nil {
		return "", "", err
	}
	return orgID, name, nil
}

// SetRole gives a member another role of server/role.
func (s *Service) SetRole(ctx context.Context, actorID, orgID, personID, newRole string) error {
	if !role.Valid(newRole) {
		return ErrInvalidRole
	}
	return s.store.SetRole(ctx, actorID, orgID, personID, newRole)
}

// Remove takes a member out of the organization. Removing yourself is leaving.
func (s *Service) Remove(ctx context.Context, actorID, orgID, personID string) error {
	return s.store.Remove(ctx, actorID, orgID, personID)
}
