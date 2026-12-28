package project_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/project"
	"github.com/more-than-code/product-kit/server/role"
)

func TestRank(t *testing.T) {
	for in, want := range map[string]int{"admin": 3, "member": 2, "viewer": 1, "": 0, "owner": 0, "Admin": 0} {
		if got := project.Rank(in); got != want || project.Valid(in) != (want > 0) {
			t.Errorf("Rank(%q) = %d, want %d", in, got, want)
		}
	}
	for _, c := range []struct {
		role, min string
		want      bool
	}{{"admin", "viewer", true}, {"viewer", "viewer", true}, {"viewer", "member", false}, {"", "viewer", false}, {"admin", "", false}, {"admin", "boss", false}, {"", "", false}} {
		if got := project.AtLeast(c.role, c.min); got != c.want {
			t.Errorf("AtLeast(%q, %q) = %v", c.role, c.min, got)
		}
	}
}

func TestAccess(t *testing.T) {
	const priv, view, work = project.Private, project.OrgView, project.OrgWork
	for _, c := range []struct {
		orgRole, projectRole string
		outside              bool
		visibility           string
		want                 project.Access
		manages              bool
	}{
		{"", "", false, work, project.Access{}, false},
		{"", "admin", false, work, project.Access{}, false}, // a row left behind
		{"project", "admin", false, work, project.Access{}, false},
		{"", "admin", true, priv, project.Access{Role: "admin", Source: "outside"}, false},
		{"", "viewer", true, work, project.Access{Role: "viewer", Source: "outside"}, false},
		{"", "boss", true, priv, project.Access{}, false},
		{"member", "", false, priv, project.Access{}, false},
		{"member", "", false, "", project.Access{}, false},
		{"member", "", false, "public", project.Access{}, false},
		{"member", "", false, view, project.Access{Role: "viewer", Source: "visibility"}, false},
		{"member", "", false, work, project.Access{Role: "member", Source: "visibility"}, false},
		{"member", "boss", false, priv, project.Access{}, false},
		{"member", "viewer", false, priv, project.Access{Role: "viewer", Source: "project", Own: "viewer"}, false},
		{"member", "viewer", false, view, project.Access{Role: "viewer", Source: "project", Own: "viewer"}, false},
		{"member", "viewer", false, work, project.Access{Role: "member", Source: "visibility", Own: "viewer"}, false},
		{"member", "admin", false, view, project.Access{Role: "admin", Source: "project", Own: "admin"}, true},
		// In the organization a marked role counts for nothing.
		{"member", "admin", true, priv, project.Access{}, false},
		{"member", "admin", true, work, project.Access{Role: "member", Source: "visibility"}, false},
		{"admin", "admin", true, priv, project.Access{Role: "admin", Source: "org"}, true},
		{"admin", "", false, priv, project.Access{Role: "admin", Source: "org"}, true},
		{"owner", "member", false, work, project.Access{Role: "admin", Source: "org", Own: "member"}, true},
		{"owner", "admin", false, priv, project.Access{Role: "admin", Source: "project", Own: "admin"}, true},
	} {
		p := project.Person{OrgRole: c.orgRole, ProjectRole: c.projectRole, Outside: c.outside}
		if got := p.Access(c.visibility); got != c.want || got.Manages() != c.manages {
			t.Errorf("%+v on %q = %+v, manages %v, want %+v, %v", p, c.visibility, got, got.Manages(), c.want, c.manages)
		}
	}
}

// facts of an actor and a target who are two people, on a private project.
func facts(actor, target project.Person) project.Facts {
	return project.Facts{ActorID: "a", TargetID: "t", Actor: actor, Target: target, Visibility: project.Private}
}

var (
	owner    = project.Person{OrgRole: role.Owner}
	lead     = project.Person{OrgRole: role.Member, ProjectRole: project.Admin}
	worker   = project.Person{OrgRole: role.Member, ProjectRole: project.Member}
	plain    = project.Person{OrgRole: role.Member}
	stranger = project.Person{}
	outsider = project.Person{ProjectRole: project.Admin, Outside: true}
	joined   = project.Person{OrgRole: role.Member, ProjectRole: project.Admin, Outside: true} // an outsider now in the organization
	left     = project.Person{ProjectRole: project.Admin}
)

func TestFacts(t *testing.T) {
	for _, c := range []struct {
		what          string
		actor, target project.Person
		add, set, rem error
	}{
		{"owner, plain member", owner, plain, nil, project.ErrNotMember, project.ErrNotMember},
		{"owner, project member", owner, worker, project.ErrAlready, nil, nil},
		{"project admin, project admin", lead, lead, project.ErrAlready, nil, nil},
		{"project admin, stranger", lead, stranger, project.ErrNotInOrg, project.ErrNotMember, project.ErrNotMember},
		{"owner, outsider", owner, outsider, project.ErrNotInOrg, project.ErrNotInOrg, nil},
		{"owner, outsider who joined", owner, joined, nil, project.ErrNotMember, nil},
		{"outsider who joined", joined, worker, project.ErrNotFound, project.ErrNotFound, project.ErrNotFound},
		{"owner, row left behind", owner, left, project.ErrNotInOrg, project.ErrNotInOrg, nil},
		{"project member", worker, plain, project.ErrForbidden, project.ErrForbidden, project.ErrForbidden},
		{"outsider", outsider, worker, project.ErrForbidden, project.ErrForbidden, project.ErrForbidden},
		{"plain member", plain, worker, project.ErrNotFound, project.ErrNotFound, project.ErrNotFound},
		{"stranger", stranger, worker, project.ErrNotFound, project.ErrNotFound, project.ErrNotFound},
		{"row left behind acts", left, worker, project.ErrNotFound, project.ErrNotFound, project.ErrNotFound},
	} {
		f := facts(c.actor, c.target)
		if err := f.Add(project.Viewer); !errors.Is(err, c.add) {
			t.Errorf("%s: Add = %v, want %v", c.what, err, c.add)
		}
		if err := f.SetRole(project.Viewer); !errors.Is(err, c.set) {
			t.Errorf("%s: SetRole = %v, want %v", c.what, err, c.set)
		}
		if err := f.Remove(); !errors.Is(err, c.rem) {
			t.Errorf("%s: Remove = %v, want %v", c.what, err, c.rem)
		}
	}
	for _, r := range []string{"", "owner", "boss"} {
		f := facts(owner, plain)
		if f.Add(r) != project.ErrInvalidRole || facts(owner, worker).SetRole(r) != project.ErrInvalidRole || f.Invite(r) != project.ErrInvalidRole {
			t.Errorf("role %q accepted", r)
		}
	}
}

func TestLeave(t *testing.T) {
	for _, c := range []struct {
		who  project.Person
		want error
	}{{worker, nil}, {lead, nil}, {outsider, nil}, {owner, project.ErrNotMember}, {plain, project.ErrNotFound}, {left, project.ErrNotFound}} {
		f := facts(c.who, c.who)
		f.TargetID = f.ActorID
		if err := f.Remove(); !errors.Is(err, c.want) {
			t.Errorf("%+v leaves = %v, want %v", c.who, err, c.want)
		}
	}
	// A viewer through the visibility has nothing of their own to leave.
	f := facts(plain, plain)
	f.TargetID, f.Visibility = f.ActorID, project.OrgView
	if err := f.Remove(); !errors.Is(err, project.ErrNotMember) {
		t.Errorf("leaves an open project = %v", err)
	}
}

func TestSetVisibility(t *testing.T) {
	two := []string{project.Private, project.OrgView}
	for _, c := range []struct {
		who     project.Person
		to      string
		offered []string
		want    error
	}{
		{owner, project.OrgWork, project.Visibilities, nil}, {lead, project.OrgView, two, nil}, {lead, project.OrgWork, two, project.ErrInvalidVisibility},
		{owner, "public", []string{"public"}, project.ErrInvalidVisibility}, {owner, "", nil, project.ErrInvalidVisibility},
		{worker, project.OrgView, two, project.ErrForbidden}, {outsider, project.OrgView, two, project.ErrForbidden}, {plain, project.OrgView, two, project.ErrNotFound},
	} {
		if err := facts(c.who, stranger).SetVisibility(c.to, c.offered); !errors.Is(err, c.want) {
			t.Errorf("%+v to %q = %v, want %v", c.who, c.to, err, c.want)
		}
	}
}

// In somebody's account nobody else gets a role and nothing is opened to others.
func TestAccount(t *testing.T) {
	f := facts(owner, stranger)
	f.AccountOf = f.ActorID
	for what, err := range map[string]error{
		"add": f.Add(project.Viewer), "set a role": f.SetRole(project.Viewer), "invite": f.Invite(project.Viewer), "open": f.SetVisibility(project.OrgView, project.Visibilities),
	} {
		if !errors.Is(err, org.ErrPersonal) {
			t.Errorf("%s = %v", what, err)
		}
	}
	if err := f.SetVisibility(project.Private, project.Visibilities); err != nil {
		t.Errorf("private = %v", err)
	}
	if _, _, err := f.Join(project.Viewer); !errors.Is(err, project.ErrInvite) {
		t.Errorf("an old invitation = %v", err)
	}
	f.Actor = stranger // told nothing about whose it is
	if err := f.Add(project.Viewer); !errors.Is(err, project.ErrNotFound) {
		t.Errorf("a stranger adds = %v", err)
	}
}

func TestInviteAndJoin(t *testing.T) {
	admin := project.Person{OrgRole: role.Admin}
	for _, c := range []struct {
		who  project.Person
		want error
	}{{owner, nil}, {admin, nil}, {lead, project.ErrForbidden}, {worker, project.ErrForbidden}, {outsider, project.ErrForbidden}, {plain, project.ErrNotFound}, {stranger, project.ErrNotFound}} {
		if err := facts(c.who, stranger).Invite(project.Member); !errors.Is(err, c.want) {
			t.Errorf("%+v invites = %v, want %v", c.who, err, c.want)
		}
		// The same rule when it is accepted, but the person is not told why.
		if _, _, err := facts(c.who, stranger).Join(project.Member); (err == nil) != (c.want == nil) || err != nil && !errors.Is(err, project.ErrInvite) {
			t.Errorf("an invitation from %+v accepted = %v", c.who, err)
		}
	}
	if _, _, err := facts(owner, stranger).Join("boss"); !errors.Is(err, project.ErrInvite) {
		t.Errorf("an unknown role accepted = %v", err)
	}
	for _, c := range []struct {
		target             project.Person
		invited, org, proj string
	}{
		{stranger, project.Viewer, role.Member, project.Viewer},
		{left, project.Viewer, role.Member, project.Viewer},
		{outsider, project.Viewer, role.Member, project.Viewer},
		{joined, project.Viewer, role.Member, project.Viewer},
		{plain, project.Member, role.Member, project.Member},
		{worker, project.Viewer, role.Member, project.Member},
		{worker, project.Admin, role.Member, project.Admin},
		{owner, project.Viewer, role.Owner, project.Viewer},
	} {
		if o, p, err := facts(owner, c.target).Join(c.invited); err != nil || o != c.org || p != c.proj {
			t.Errorf("%+v joins as %s = %q, %q, %v", c.target, c.invited, o, p, err)
		}
	}
}

func TestStatus(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{project.ErrNotFound, http.StatusNotFound, "not_found"},
		{project.ErrForbidden, http.StatusForbidden, "forbidden"},
		{project.ErrNotMember, http.StatusNotFound, "not_project_member"},
		{project.ErrNotInOrg, http.StatusConflict, "not_in_org"},
		{project.ErrAlready, http.StatusConflict, "already_project_member"},
		{project.ErrInvalidRole, http.StatusBadRequest, "invalid_input"},
		{project.ErrInvalidVisibility, http.StatusBadRequest, "invalid_input"},
		{project.ErrInvite, http.StatusNotFound, "invite_invalid"},
		{org.ErrPersonal, http.StatusConflict, "personal_org"},
	} {
		if status, code, ok := project.Status(fmt.Errorf("wrapped: %w", c.err)); status != c.status || code != c.code || !ok {
			t.Errorf("Status(%v) = %d, %q, %v", c.err, status, code, ok)
		}
	}
	if _, _, ok := project.Status(errors.New("other")); ok {
		t.Error("Status(other) ok")
	}
}
