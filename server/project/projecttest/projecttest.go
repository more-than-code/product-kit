// Package projecttest has Run, the contract every product's project.Store must pass, and an in-memory
// Store. Import it from tests only.
package projecttest

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/project"
	"github.com/more-than-code/product-kit/server/role"
	"github.com/more-than-code/product-kit/server/token"
)

// Harness is how the suite reaches the product's stores. The suite uses people and names of its own on
// each run, so the database need not be empty.
type Harness struct {
	Store project.Store
	// Orgs is the product's org.Store over the same database.
	Orgs org.Store
	// Offers are the visibilities the product offers, nil for all of them.
	Offers []string
	// Person returns a person who exists in the database, a different one on each call.
	Person func(t *testing.T) string
	// JoinOrg makes the person a member of the organization with the role, as an accepted invitation to
	// the organization alone does. It may write the row directly.
	JoinOrg func(ctx context.Context, orgID, personID, role string) error
	// NewProject makes a project in the organization the way the product does for the person.
	NewProject func(ctx context.Context, orgID, personID string) (projectID string, err error)
	// Invite makes an invitation to the project from the person with the role, as stored: it may write
	// the row directly.
	Invite func(ctx context.Context, fromID, projectID, role string) (inviteID string, err error)
	// MarkOutside gives the person a role marked Outside, as an operator does by hand.
	MarkOutside func(ctx context.Context, projectID, personID, role string) error
	// Access is how the product's routes and tools ask what the person may do on the project; no
	// access for a project that does not exist.
	Access func(ctx context.Context, personID, projectID string) (project.Access, error)
	// List is every project of the organization that the product's project list shows the person.
	List func(ctx context.Context, personID, orgID string) (projectIDs []string, err error)
	// Move moves the project as the product does. nil for a product whose projects never move.
	Move func(ctx context.Context, m org.Move) error
}

type suite struct {
	Harness
	t   *testing.T
	ctx context.Context
}

// Run checks a Store, and the product's reads beside it, against the rules of package project.
func Run(t *testing.T, h Harness) {
	if h.Offers == nil {
		h.Offers = project.Visibilities
	}
	run := func(name string, f func(*suite)) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			f(&suite{Harness: h, t: t, ctx: ctx})
		})
	}
	run("who can open a project", (*suite).access)
	run("add", (*suite).add)
	run("set a role", (*suite).setRole)
	run("remove", (*suite).remove)
	run("visibility", (*suite).visibility)
	run("an outside person", (*suite).outside)
	run("an outside person who joins the organization", (*suite).outsideJoins)
	run("accept an invitation", (*suite).join)
	run("an invitation that no longer holds", (*suite).invite)
	run("a project in somebody's account", (*suite).account)
	run("removal from the organization ends project roles", (*suite).leaveOrg)
	run("add and removal from the organization at once", (*suite).leaveRace)
	run("accept and removal of the inviter at once", (*suite).inviterRace)
	if h.Move != nil {
		run("a project that moves", (*suite).move)
	}
}

func (s *suite) must(id string, err error) string {
	s.t.Helper()
	if err != nil || id == "" {
		s.t.Fatalf("got %q, %v, want an id", id, err)
	}
	return id
}

func (s *suite) ok(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *suite) want(what string, err, want error) {
	s.t.Helper()
	if !errors.Is(err, want) {
		s.t.Errorf("%s = %v, want %v", what, err, want)
	}
}

// org makes an organization and returns it with its owner.
func (s *suite) org() (orgID, owner string) {
	s.t.Helper()
	owner = s.Person(s.t)
	return s.must(s.Orgs.Create(s.ctx, owner, "t-"+token.HashHex(token.New(""))[:20])), owner
}

func (s *suite) joinOrg(orgID, newRole string) string {
	s.t.Helper()
	person := s.Person(s.t)
	s.ok(s.JoinOrg(s.ctx, orgID, person, newRole))
	return person
}

// member adds a new member of the organization to the project.
func (s *suite) member(orgID, owner, projectID, newRole string) string {
	s.t.Helper()
	person := s.joinOrg(orgID, role.Member)
	s.ok(s.Store.Add(s.ctx, owner, projectID, person, newRole))
	return person
}

// setup makes an organization, its owner and a project.
func (s *suite) setup() (orgID, owner, projectID string) {
	s.t.Helper()
	orgID, owner = s.org()
	return orgID, owner, s.must(s.NewProject(s.ctx, orgID, owner))
}

// is checks the person's access, and that the list has the project exactly when they can open it.
func (s *suite) is(orgID, projectID, person, wantRole, source, own string) {
	s.t.Helper()
	want := project.Access{Role: wantRole, Source: source, Own: own}
	if got, err := s.Access(s.ctx, person, projectID); err != nil || got != want {
		s.t.Errorf("access = %+v, %v, want %+v", got, err, want)
	}
	list, err := s.List(s.ctx, person, orgID)
	if listed := slices.Contains(list, projectID); err != nil || listed != (wantRole != "") {
		s.t.Errorf("in the list: %v, %v, want %v", listed, err, wantRole != "")
	}
}

func (s *suite) none(orgID, projectID, person string) {
	s.t.Helper()
	s.is(orgID, projectID, person, "", "", "")
}

// given checks a role the person was given on the project, and nothing higher.
func (s *suite) given(orgID, projectID, person, r string) {
	s.t.Helper()
	s.is(orgID, projectID, person, r, project.SourceProject, r)
}

func (s *suite) access() {
	id, owner, p := s.setup()
	_, elsewhere := s.org()
	admin, plain := s.joinOrg(id, role.Admin), s.joinOrg(id, role.Member)
	given := map[string]string{}
	for _, r := range []string{project.Admin, project.Member, project.Viewer} {
		given[r] = s.member(id, owner, p, r)
	}
	// A new project is private. Then every visibility the product offers, and back.
	for _, v := range append([]string{""}, append(slices.Clone(s.Offers), project.Private)...) {
		if v != "" {
			s.ok(s.Store.SetVisibility(s.ctx, owner, p, v))
		}
		s.is(id, p, admin, project.Admin, project.SourceOrg, "")
		if got, err := s.Access(s.ctx, owner, p); err != nil || got.Role != project.Admin {
			s.t.Errorf("the owner on %q = %+v, %v", v, got, err)
		}
		s.none(id, p, elsewhere)
		if want := (project.Person{OrgRole: role.Member}).Access(v); want.Role == "" {
			s.none(id, p, plain)
		} else {
			s.is(id, p, plain, want.Role, project.SourceVisibility, "")
		}
		for r, person := range given {
			want := project.Person{OrgRole: role.Member, ProjectRole: r}.Access(v)
			s.is(id, p, person, want.Role, want.Source, want.Own)
		}
	}
	if got, err := s.Access(s.ctx, owner, "no-such-project"); err != nil || got != (project.Access{}) {
		s.t.Errorf("a project that does not exist = %+v, %v", got, err)
	}
}

func (s *suite) add() {
	id, owner, p := s.setup()
	lead, worker := s.member(id, owner, p, project.Admin), s.member(id, owner, p, project.Member)
	plain, stranger := s.joinOrg(id, role.Member), s.Person(s.t)
	_, elsewhere := s.org()
	for _, c := range []struct {
		what, actor, target, role string
		err                       error
	}{
		{"a project member adds", worker, plain, project.Viewer, project.ErrForbidden},
		{"a member without a role adds", plain, plain, project.Admin, project.ErrNotFound},
		{"a stranger adds", stranger, stranger, project.Admin, project.ErrNotFound},
		{"another organization's owner adds", elsewhere, plain, project.Viewer, project.ErrNotFound},
		{"an unknown role", owner, plain, "boss", project.ErrInvalidRole},
		{"an organization role", owner, plain, role.Owner, project.ErrInvalidRole},
		{"somebody outside the organization", owner, stranger, project.Viewer, project.ErrNotInOrg},
		{"the same, from a project admin", lead, stranger, project.Viewer, project.ErrNotInOrg},
		{"somebody with a role", owner, worker, project.Viewer, project.ErrAlready},
	} {
		s.want(c.what, s.Store.Add(s.ctx, c.actor, p, c.target, c.role), c.err)
	}
	s.none(id, p, plain)
	s.none(id, p, stranger)
	s.given(id, p, worker, project.Member)
	s.want("a project that does not exist", s.Store.Add(s.ctx, owner, "no-such-project", plain, project.Viewer), project.ErrNotFound)
	s.want("a project admin adds", s.Store.Add(s.ctx, lead, p, plain, project.Viewer), nil)
	s.given(id, p, plain, project.Viewer)
	// A role on one project is none on the next.
	other := s.must(s.NewProject(s.ctx, id, owner))
	s.none(id, other, lead)
	s.want("an admin of another project adds", s.Store.Add(s.ctx, lead, other, lead, project.Admin), project.ErrNotFound)
}

func (s *suite) setRole() {
	id, owner, p := s.setup()
	lead, worker, plain := s.member(id, owner, p, project.Admin), s.member(id, owner, p, project.Member), s.joinOrg(id, role.Member)
	for _, c := range []struct {
		what, actor, target, role string
		err                       error
	}{
		{"a role for oneself", worker, worker, project.Admin, project.ErrForbidden},
		{"a member without a role asks", plain, worker, project.Admin, project.ErrNotFound},
		{"an unknown role", owner, worker, "", project.ErrInvalidRole},
		{"somebody without a role", owner, plain, project.Viewer, project.ErrNotMember},
	} {
		s.want(c.what, s.Store.SetRole(s.ctx, c.actor, p, c.target, c.role), c.err)
	}
	s.given(id, p, worker, project.Member)
	s.none(id, p, plain)
	for _, actor := range []string{owner, lead} {
		for _, next := range []string{project.Viewer, project.Viewer, project.Admin, project.Member} {
			s.want("a role from an admin", s.Store.SetRole(s.ctx, actor, p, worker, next), nil)
			s.given(id, p, worker, next)
		}
	}
	s.given(id, p, lead, project.Admin)
}

func (s *suite) remove() {
	id, owner, p := s.setup()
	lead, worker, viewer := s.member(id, owner, p, project.Admin), s.member(id, owner, p, project.Member), s.member(id, owner, p, project.Viewer)
	plain := s.joinOrg(id, role.Member)
	other := s.must(s.NewProject(s.ctx, id, owner))
	s.ok(s.Store.Add(s.ctx, owner, other, worker, project.Member))
	for _, c := range []struct {
		what, actor, target string
		err                 error
	}{
		{"a project member removes another", worker, viewer, project.ErrForbidden},
		{"a member without a role removes", plain, viewer, project.ErrNotFound},
		{"somebody without a role", owner, plain, project.ErrNotMember},
	} {
		s.want(c.what, s.Store.Remove(s.ctx, c.actor, p, c.target), c.err)
	}
	s.given(id, p, viewer, project.Viewer)
	s.want("a project admin removes", s.Store.Remove(s.ctx, lead, p, worker), nil)
	s.none(id, p, worker)
	s.given(id, other, worker, project.Member) // they stay in the organization and on other projects
	s.want("a viewer leaves", s.Store.Remove(s.ctx, viewer, p, viewer), nil)
	s.none(id, p, viewer)
	s.want("the last project admin leaves", s.Store.Remove(s.ctx, lead, p, lead), nil)
	s.none(id, p, lead)
}

func (s *suite) visibility() {
	id, owner, p := s.setup()
	lead, worker, plain := s.member(id, owner, p, project.Admin), s.member(id, owner, p, project.Member), s.joinOrg(id, role.Member)
	for _, v := range append(slices.Clone(project.Visibilities), "public", "") {
		if !slices.Contains(s.Offers, v) {
			s.want("a visibility that is not offered", s.Store.SetVisibility(s.ctx, owner, p, v), project.ErrInvalidVisibility)
			s.none(id, p, plain)
			continue
		}
		s.want("a project member", s.Store.SetVisibility(s.ctx, worker, p, v), project.ErrForbidden)
		s.want("a member without a role", s.Store.SetVisibility(s.ctx, plain, p, v), project.ErrNotFound)
		s.want("a project admin", s.Store.SetVisibility(s.ctx, lead, p, v), nil)
		s.want("the owner makes it private", s.Store.SetVisibility(s.ctx, owner, p, project.Private), nil)
	}
	s.none(id, p, plain)
}

func (s *suite) outside() {
	id, owner, p := s.setup()
	other := s.must(s.NewProject(s.ctx, id, owner))
	demo, worker := s.Person(s.t), s.member(id, owner, p, project.Member)
	s.ok(s.MarkOutside(s.ctx, p, demo, project.Admin))
	if got, err := s.Access(s.ctx, demo, p); err != nil || got != (project.Access{Role: project.Admin, Source: project.SourceOutside}) {
		s.t.Errorf("an outside admin = %+v, %v", got, err)
	}
	// The mark is for one project only, whatever the other one's visibility.
	s.ok(s.Store.SetVisibility(s.ctx, owner, other, s.Offers[len(s.Offers)-1]))
	s.none(id, other, demo)
	s.want("an outside admin adds", s.Store.Add(s.ctx, demo, p, s.joinOrg(id, role.Member), project.Viewer), project.ErrForbidden)
	s.want("an outside admin gives a role", s.Store.SetRole(s.ctx, demo, p, worker, project.Viewer), project.ErrForbidden)
	s.want("an outside admin removes", s.Store.Remove(s.ctx, demo, p, worker), project.ErrForbidden)
	s.want("an outside admin opens the project", s.Store.SetVisibility(s.ctx, demo, p, project.Private), project.ErrForbidden)
	s.want("another role for an outside person", s.Store.SetRole(s.ctx, owner, p, demo, project.Viewer), project.ErrNotInOrg)
	s.want("an outside person is removed", s.Store.Remove(s.ctx, owner, p, demo), nil)
	if got, err := s.Access(s.ctx, demo, p); err != nil || got != (project.Access{}) {
		s.t.Errorf("after removal = %+v, %v", got, err)
	}
	// Joining ends the mark: they are in the organization, and leave with it.
	s.ok(s.MarkOutside(s.ctx, p, demo, project.Admin))
	s.accept(demo, s.must(s.Invite(s.ctx, owner, p, project.Viewer)), p)
	s.given(id, p, demo, project.Viewer)
	s.ok(s.Orgs.Remove(s.ctx, owner, id, demo))
	s.none(id, p, demo)
}

// outsideJoins: in the organization, a marked role is no role of their own.
func (s *suite) outsideJoins() {
	id, owner, p := s.setup()
	worker := s.member(id, owner, p, project.Member)
	marked := func() string {
		s.t.Helper()
		person := s.Person(s.t)
		s.ok(s.MarkOutside(s.ctx, p, person, project.Admin))
		s.ok(s.JoinOrg(s.ctx, id, person, role.Member))
		s.none(id, p, person)
		return person
	}
	first, second, third := marked(), marked(), marked()
	s.want("they remove somebody", s.Store.Remove(s.ctx, first, p, worker), project.ErrNotFound)
	s.want("they open the project", s.Store.SetVisibility(s.ctx, first, p, project.Private), project.ErrNotFound)
	s.want("another role for them", s.Store.SetRole(s.ctx, owner, p, first, project.Viewer), project.ErrNotMember)
	s.none(id, p, first)
	s.want("they are added", s.Store.Add(s.ctx, owner, p, first, project.Viewer), nil)
	s.given(id, p, first, project.Viewer)
	s.want("then their role changes", s.Store.SetRole(s.ctx, owner, p, first, project.Member), nil)
	s.given(id, p, first, project.Member)
	s.accept(second, s.must(s.Invite(s.ctx, owner, p, project.Viewer)), p)
	s.given(id, p, second, project.Viewer)
	s.want("the marked role is removed", s.Store.Remove(s.ctx, owner, p, third), nil)
	s.want("and is gone", s.Store.Remove(s.ctx, owner, p, third), project.ErrNotMember)
}

func (s *suite) accept(person, inviteID, projectID string) {
	s.t.Helper()
	if got, err := s.Store.Join(s.ctx, person, inviteID); err != nil || got != projectID {
		s.t.Errorf("Join = %q, %v, want %q", got, err, projectID)
	}
}

func (s *suite) join() {
	id, owner, p := s.setup()
	admin := s.joinOrg(id, role.Admin)
	invite := func(r string) string { return s.must(s.Invite(s.ctx, admin, p, r)) }
	// Somebody new is an ordinary member of the organization with a role on this project only.
	open := s.must(s.NewProject(s.ctx, id, owner))
	closed := s.must(s.NewProject(s.ctx, id, owner))
	s.ok(s.Store.SetVisibility(s.ctx, owner, open, s.Offers[len(s.Offers)-1]))
	person := s.Person(s.t)
	s.accept(person, invite(project.Viewer), p)
	s.given(id, p, person, project.Viewer)
	s.none(id, closed, person)
	want := project.Person{OrgRole: role.Member}.Access(s.Offers[len(s.Offers)-1])
	s.is(id, open, person, want.Role, want.Source, "")
	// A higher role goes up, a lower one changes nothing.
	s.accept(person, invite(project.Admin), p)
	s.given(id, p, person, project.Admin)
	s.accept(person, invite(project.Viewer), p)
	s.given(id, p, person, project.Admin)
	// An organization admin stays one.
	second := s.joinOrg(id, role.Admin)
	s.accept(second, invite(project.Viewer), p)
	s.is(id, p, second, project.Admin, project.SourceOrg, project.Viewer)
}

func (s *suite) invite() {
	id, owner, p := s.setup()
	refused := func(what, inviteID string) {
		s.t.Helper()
		person := s.Person(s.t)
		_, err := s.Store.Join(s.ctx, person, inviteID)
		s.want(what, err, project.ErrInvite)
		s.none(id, p, person)
		// Nor did it leave them in the organization.
		s.ok(s.Store.SetVisibility(s.ctx, owner, p, s.Offers[len(s.Offers)-1]))
		s.none(id, p, person)
		s.ok(s.Store.SetVisibility(s.ctx, owner, p, project.Private))
	}
	refused("an unknown invitation", "no-such-invitation")
	refused("an invitation from a project admin", s.must(s.Invite(s.ctx, s.member(id, owner, p, project.Admin), p, project.Viewer)))
	demoted, gone := s.joinOrg(id, role.Admin), s.joinOrg(id, role.Admin)
	first, second := s.must(s.Invite(s.ctx, demoted, p, project.Viewer)), s.must(s.Invite(s.ctx, gone, p, project.Viewer))
	s.ok(s.Orgs.SetRole(s.ctx, owner, id, demoted, role.Member))
	s.ok(s.Orgs.Remove(s.ctx, owner, id, gone))
	refused("an invitation from somebody no longer an admin", first)
	refused("an invitation from somebody who left", second)
}

func (s *suite) account() {
	person := s.Person(s.t)
	id := s.must(s.Orgs.Account(s.ctx, person, ""))
	p := s.must(s.NewProject(s.ctx, id, person))
	stranger := s.Person(s.t)
	s.want("somebody else is added", s.Store.Add(s.ctx, person, p, stranger, project.Viewer), org.ErrPersonal)
	s.want("a role changes", s.Store.SetRole(s.ctx, person, p, person, project.Viewer), org.ErrPersonal)
	for _, v := range s.Offers {
		if v != project.Private {
			s.want("the project is opened", s.Store.SetVisibility(s.ctx, person, p, v), org.ErrPersonal)
		}
	}
	_, err := s.Store.Join(s.ctx, stranger, s.must(s.Invite(s.ctx, person, p, project.Viewer)))
	s.want("an invitation to it", err, project.ErrInvite)
	s.none(id, p, stranger)
	if got, err := s.Access(s.ctx, person, p); err != nil || got.Role != project.Admin {
		s.t.Errorf("the person = %+v, %v", got, err)
	}
}

func (s *suite) leaveOrg() {
	id, owner, p := s.setup()
	second := s.must(s.NewProject(s.ctx, id, owner))
	person := s.member(id, owner, p, project.Admin)
	s.ok(s.Store.Add(s.ctx, owner, second, person, project.Viewer))
	elsewhere, boss, third := s.setup()
	s.ok(s.JoinOrg(s.ctx, elsewhere, person, role.Member))
	s.ok(s.Store.Add(s.ctx, boss, third, person, project.Member))
	for _, actor := range []string{owner, person} { // removed, then leaving
		s.ok(s.Orgs.Remove(s.ctx, actor, id, person))
		s.none(id, p, person)
		s.none(id, second, person)
		// Back in the organization, their old roles must not come back.
		s.ok(s.JoinOrg(s.ctx, id, person, role.Member))
		s.none(id, p, person)
		s.none(id, second, person)
		s.want("add again", s.Store.Add(s.ctx, owner, p, person, project.Viewer), nil)
	}
	s.given(elsewhere, third, person, project.Member)
}

// both runs f and g at once and returns their errors.
func both(f, g func() error) (first, second error) {
	var wg sync.WaitGroup
	wg.Go(func() { first = f() })
	wg.Go(func() { second = g() })
	wg.Wait()
	return first, second
}

func (s *suite) leaveRace() {
	id, owner, p := s.setup()
	for range 10 {
		person := s.joinOrg(id, role.Member)
		added, removed := both(
			func() error { return s.Store.Add(s.ctx, owner, p, person, project.Member) },
			func() error { return s.Orgs.Remove(s.ctx, owner, id, person) })
		if removed != nil || added != nil && !errors.Is(added, project.ErrNotInOrg) {
			s.t.Errorf("at once: add %v, remove %v", added, removed)
		}
		s.ok(s.JoinOrg(s.ctx, id, person, role.Member))
		s.none(id, p, person) // no row was left behind
	}
}

func (s *suite) inviterRace() {
	id, owner, p := s.setup()
	for range 10 {
		admin, person := s.joinOrg(id, role.Admin), s.Person(s.t)
		inviteID := s.must(s.Invite(s.ctx, admin, p, project.Viewer))
		joined, removed := both(
			func() error { _, err := s.Store.Join(s.ctx, person, inviteID); return err },
			func() error { return s.Orgs.Remove(s.ctx, owner, id, admin) })
		if removed != nil || joined != nil && !errors.Is(joined, project.ErrInvite) {
			s.t.Errorf("at once: join %v, remove %v", joined, removed)
		}
		if joined == nil {
			s.given(id, p, person, project.Viewer)
		} else {
			s.none(id, p, person)
		}
	}
}

func (s *suite) move() {
	id, owner, p := s.setup()
	to := s.must(s.Orgs.Create(s.ctx, owner, "t-"+token.HashHex(token.New(""))[:20]))
	stays, follows, there := s.member(id, owner, p, project.Admin), s.member(id, owner, p, project.Member), s.joinOrg(to, role.Member)
	s.ok(s.JoinOrg(s.ctx, to, follows, role.Member))
	demo := s.Person(s.t)
	s.ok(s.MarkOutside(s.ctx, p, demo, project.Viewer))
	s.ok(s.Store.SetVisibility(s.ctx, owner, p, s.Offers[len(s.Offers)-1]))
	invited := s.must(s.Invite(s.ctx, owner, p, project.Viewer))
	other := s.must(s.NewProject(s.ctx, id, owner))
	kept := s.must(s.Invite(s.ctx, owner, other, project.Viewer))
	s.ok(s.Move(s.ctx, org.Move{PersonID: owner, ProjectID: p, FromOrgID: id, ToOrgID: to}))
	s.none(to, p, there) // private again
	s.given(to, p, follows, project.Member)
	s.none(to, p, stays)
	s.none(to, p, demo) // the mark was given in the old organization
	s.ok(s.JoinOrg(s.ctx, to, stays, role.Member))
	s.none(to, p, stays) // the old role is gone, not asleep
	// An invitation was into the old organization, though the same person owns the new one. It must not
	// bring anybody into the new one, whose open projects they would see.
	guest, open := s.Person(s.t), s.must(s.NewProject(s.ctx, to, owner))
	s.ok(s.Store.SetVisibility(s.ctx, owner, open, s.Offers[len(s.Offers)-1]))
	_, err := s.Store.Join(s.ctx, guest, invited)
	s.want("an invitation from before the move", err, project.ErrInvite)
	s.none(to, p, guest)
	s.none(to, open, guest)
	s.accept(guest, kept, other) // another project's invitation is not touched
	s.given(id, other, guest, project.Viewer)
}
