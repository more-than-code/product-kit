// Package project has the rules for who may open a project, and with which role.
//
// A project belongs to one organization of server/org. A person's role on it is the highest of three:
// the role they were given on the project, the role its visibility gives every member of the
// organization, and admin for the organization's owners and admins. Whoever is not in the
// organization has none, whatever row a table still holds. A person without a role gets ErrNotFound,
// so the project's name does not leak.
//
// The product owns the tables and their SQL (a Store, checked by projecttest.Run), what each role may
// do, how an invitation is sent, the routes and the pages.
package project

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/role"
)

// The project roles, from most to least privileged. What each may do is the product's to say, but a
// viewer only reads, and never a secret.
const (
	Admin  = "admin"
	Member = "member"
	Viewer = "viewer"
)

// Rank orders the project roles: Admin 3, Member 2, Viewer 1, and 0 for anything else.
func Rank(role string) int {
	switch role {
	case Admin:
		return 3
	case Member:
		return 2
	case Viewer:
		return 1
	}
	return 0
}

// AtLeast reports whether role is a project role at least as privileged as min. It is false when
// either is not a project role.
func AtLeast(role, min string) bool {
	r, m := Rank(role), Rank(min)
	return r > 0 && m > 0 && r >= m
}

// Valid reports whether role is one of the project roles.
func Valid(role string) bool { return Rank(role) > 0 }

// A project's visibility: what it gives every member of its organization. A new project is Private.
const (
	Private = "private"  // nothing
	OrgView = "org_view" // Viewer
	OrgWork = "org_work" // Member
)

// Visibilities are all of them. A product may offer fewer, Private always among them.
var Visibilities = []string{Private, OrgView, OrgWork}

// open is the role a visibility gives every member. An unknown one gives nothing.
func open(visibility string) string {
	switch visibility {
	case OrgView:
		return Viewer
	case OrgWork:
		return Member
	}
	return ""
}

// Person is what the product has stored about one person for one project.
type Person struct {
	// OrgRole is their role of server/role in the project's organization, "" for none.
	OrgRole string
	// ProjectRole is the role they were given on the project, "" for none.
	ProjectRole string
	// Outside marks a ProjectRole that counts without the organization. Only an operator sets it, by
	// hand in the database: no page, tool or invitation may. Pages show it as "Outside". Once the
	// person is in the organization a marked role counts for nothing: what an operator gave for one case
	// does not become a role of their own there.
	Outside bool
}

// own is the role the person was given on the project as a member of its organization, "" for none.
func (p Person) own() string {
	if !role.Valid(p.OrgRole) || p.Outside || !Valid(p.ProjectRole) {
		return ""
	}
	return p.ProjectRole
}

// Where a role comes from.
const (
	SourceProject    = "project"    // the role they were given on the project
	SourceOrg        = "org"        // they are an owner or admin of the organization
	SourceVisibility = "visibility" // the project is open to the organization
	SourceOutside    = "outside"    // a role marked Outside
)

// Access is what a person may do on a project. The zero value is no access.
type Access struct {
	// Role is the project role that holds, "" for none.
	Role string `json:"role"`
	// Source is where Role comes from. When two sources give the same role it is the first of the
	// list above.
	Source string `json:"source"`
	// Own is the role the person was given on this project, also when Role is higher, and "" for none
	// or for one marked Outside. A product may ask for it, not Role, before its most sensitive actions.
	Own string `json:"own"`
}

// Access is the person's access to the project with this visibility.
func (p Person) Access(visibility string) Access {
	if !role.Valid(p.OrgRole) {
		if p.Outside && Valid(p.ProjectRole) {
			return Access{Role: p.ProjectRole, Source: SourceOutside}
		}
		return Access{}
	}
	var a Access
	if own := p.own(); own != "" {
		a = Access{Role: own, Source: SourceProject, Own: own}
	}
	if role.AtLeast(p.OrgRole, role.Admin) && a.Role != Admin {
		a.Role, a.Source = Admin, SourceOrg
	}
	if o := open(visibility); Rank(o) > Rank(a.Role) {
		a.Role, a.Source = o, SourceVisibility
	}
	return a
}

// Manages reports whether the person may change the project's people and visibility, and see its
// people's email addresses: an admin who is not Outside.
func (a Access) Manages() bool { return a.Role == Admin && a.Source != SourceOutside }

// The MCP tools, named the same in every product.
const (
	ToolList       = "list_project_members"
	ToolAdd        = "add_project_member"
	ToolSetRole    = "update_project_member_role"
	ToolRemove     = "remove_project_member"
	ToolVisibility = "set_project_visibility"
)

// The refusals, beside those of server/org.
var (
	// ErrNotFound: there is no such project, or the person may not know of it.
	ErrNotFound  = errors.New("project: no such project")
	ErrForbidden = errors.New("project: the person may not do this in the project")
	ErrNotMember = errors.New("project: the person has no role of their own on the project")
	// ErrNotInOrg: a project role needs the organization first. An owner or admin of the organization
	// can invite the person.
	ErrNotInOrg          = errors.New("project: the person is not in the project's organization")
	ErrAlready           = errors.New("project: the person has a role on the project already")
	ErrInvalidRole       = errors.New("project: a role is admin, member or viewer")
	ErrInvalidVisibility = errors.New("project: not a visibility this product offers")
	// ErrInvite: the invitation is unknown, used, revoked or expired, or whoever sent it may no longer
	// invite. The person is not told which.
	ErrInvite = errors.New("project: the invitation is no longer valid")
)

// The refusal codes, the same in every product.
const (
	CodeNotFound  = "not_found"
	CodeForbidden = "forbidden"
	CodeNotMember = "not_project_member"
	CodeNotInOrg  = "not_in_org"
	CodeAlready   = "already_project_member"
	CodeInvalid   = "invalid_input"
	CodeInvite    = "invite_invalid"
)

// Status is the HTTP status and error code for a refusal of this package or of server/org; ok is false
// for any other error, which is the server's own fault (a 500).
func Status(err error) (status int, code string, ok bool) {
	switch {
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound, CodeNotFound, true
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden, CodeForbidden, true
	case errors.Is(err, ErrNotMember):
		return http.StatusNotFound, CodeNotMember, true
	case errors.Is(err, ErrNotInOrg):
		return http.StatusConflict, CodeNotInOrg, true
	case errors.Is(err, ErrAlready):
		return http.StatusConflict, CodeAlready, true
	case errors.Is(err, ErrInvalidRole), errors.Is(err, ErrInvalidVisibility):
		return http.StatusBadRequest, CodeInvalid, true
	case errors.Is(err, ErrInvite):
		return http.StatusNotFound, CodeInvite, true
	}
	return org.Status(err)
}

// Facts are what a Store reads, with the organization and the project locked, before it changes
// anything.
type Facts struct {
	ActorID, TargetID string
	// Actor is who asks: for Join, whoever sent the invitation. Target is whose role changes; Invite
	// and SetVisibility do not read it.
	Actor, Target Person
	Visibility    string
	// AccountOf is the person whose account the project is in, "" for any other organization. An account
	// is that person's alone, so nobody else gets a role there and nothing is opened to others
	// (org.ErrPersonal): to share it, they turn it into an organization with an org.Converter.
	AccountOf string
}

// manage says whether the actor may change the project's people and visibility.
func (f Facts) manage() error {
	a := f.Actor.Access(f.Visibility)
	switch {
	case a.Role == "":
		return ErrNotFound
	case !a.Manages():
		return ErrForbidden
	}
	return nil
}

// Add says whether the actor may give the target, who has none of their own yet, a role. It takes the
// place of one marked Outside.
func (f Facts) Add(newRole string) error {
	if err := f.manage(); err != nil {
		return err
	}
	switch {
	case !Valid(newRole):
		return ErrInvalidRole
	case f.AccountOf != "":
		return org.ErrPersonal
	case !role.Valid(f.Target.OrgRole):
		return ErrNotInOrg
	case f.Target.own() != "":
		return ErrAlready
	}
	return nil
}

// SetRole says whether the actor may give the target another role. One marked Outside is not theirs to
// change, in the organization or not: Add or Remove takes its place. In an account no role changes.
func (f Facts) SetRole(newRole string) error {
	if err := f.manage(); err != nil {
		return err
	}
	switch {
	case !Valid(newRole):
		return ErrInvalidRole
	case f.AccountOf != "":
		return org.ErrPersonal
	case f.Target.ProjectRole == "":
		return ErrNotMember
	case !role.Valid(f.Target.OrgRole):
		return ErrNotInOrg
	case f.Target.own() == "":
		return ErrNotMember
	}
	return nil
}

// Remove says whether the actor may take the target's role away: an admin anyone's, and everyone
// their own, which is leaving. A project needs no last admin, as the organization's owners are always
// admin. What the visibility gives stays.
func (f Facts) Remove() error {
	if err := f.manage(); err != nil && (errors.Is(err, ErrNotFound) || f.ActorID != f.TargetID) {
		return err
	}
	if f.Target.ProjectRole == "" {
		return ErrNotMember
	}
	return nil
}

// SetVisibility says whether the actor may give the project this visibility, one of those the product
// offers.
func (f Facts) SetVisibility(visibility string, offered []string) error {
	if err := f.manage(); err != nil {
		return err
	}
	if !slices.Contains(Visibilities, visibility) || !slices.Contains(offered, visibility) {
		return ErrInvalidVisibility
	}
	if f.AccountOf != "" && visibility != Private {
		return org.ErrPersonal
	}
	return nil
}

// Invite says whether the actor may make an invitation, or an invite link, to the project with this
// role. It brings people into the organization, so only the organization's owners and admins may; a
// project admin adds people who are in the organization already.
func (f Facts) Invite(newRole string) error {
	switch {
	case f.Actor.Access(f.Visibility).Role == "":
		return ErrNotFound
	case !role.AtLeast(f.Actor.OrgRole, role.Admin):
		return ErrForbidden
	case !Valid(newRole):
		return ErrInvalidRole
	case f.AccountOf != "":
		return org.ErrPersonal
	}
	return nil
}

// Join says whether the target may accept the actor's invitation with this role now, and with which
// roles they are then in the organization and the project. The actor must still be allowed to invite.
// Somebody in the organization already keeps the higher of their role and the invitation's; a row left
// from before they joined, or one marked Outside, counts for nothing.
func (f Facts) Join(invited string) (orgRole, projectRole string, err error) {
	if f.Invite(invited) != nil {
		return "", "", ErrInvite
	}
	if !role.Valid(f.Target.OrgRole) {
		return role.Member, invited, nil
	}
	if own := f.Target.own(); Rank(own) > Rank(invited) {
		invited = own
	}
	return f.Target.OrgRole, invited, nil
}

// Store is the product's storage: its tables and its SQL. Every method is one atomic step, also
// against other calls running at the same time, and a refusal changes nothing. projecttest.Run checks
// a real store against these rules.
//
// Each method locks the project's organization, with the lock org.Store takes, then the project, and
// only then reads the Facts. When the project has moved to another organization between the first look
// and the lock, or does not exist, it returns ErrNotFound.
//
// Two rules bind the product's other code. org.Store's Remove deletes the person's roles on every
// project of the organization in its own transaction, also one marked Outside. And moving a project to
// another organization (org.MoveTx.Rewrite) deletes the roles of everybody who is not in the new one,
// those marked Outside too, makes the project Private, so that nobody can open it who could not before,
// and ends its open invitations and invite links: they were made for the organization it was in, and
// would bring people into the new one. An operator who still wants an Outside role sets it again.
type Store interface {
	// Add gives a member of the organization a role on the project when Facts.Add allows it, else
	// returns that error. It replaces a row marked Outside and clears the mark.
	Add(ctx context.Context, actorID, projectID, personID, role string) error

	// SetRole gives the person another role when Facts.SetRole allows it.
	SetRole(ctx context.Context, actorID, projectID, personID, role string) error

	// Remove takes the person's role on the project away when Facts.Remove allows it. They stay in the
	// organization.
	Remove(ctx context.Context, actorID, projectID, personID string) error

	// SetVisibility changes who in the organization can open the project when Facts.SetVisibility
	// allows it.
	SetVisibility(ctx context.Context, actorID, projectID, visibility string) error

	// Join accepts the invitation for the person: it stores both roles Facts.Join answers, clears an
	// Outside mark, and settles the invitation, in one transaction. The product decides beforehand
	// whether the invitation is for this person. An unknown, used, revoked or expired one, or one to a
	// project that is gone, is ErrInvite.
	Join(ctx context.Context, personID, inviteID string) (projectID string, err error)
}
