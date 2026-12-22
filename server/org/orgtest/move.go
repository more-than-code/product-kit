package orgtest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/role"
)

// MoveHarness is how RunMove reaches the product's store. The suite uses people and names of its own
// on each run, so the database need not be empty.
type MoveHarness struct {
	Store org.MoveStore
	// Person returns a person who exists in the store's database, a different one on each call.
	Person func(t *testing.T) string
	// NewOrg makes an organization the person owns.
	NewOrg func(ctx context.Context, personID string) (orgID string, err error)
	// Join makes the person a member with the role.
	Join func(ctx context.Context, orgID, personID, role string) error
	// NewProject makes a project the way the product does, locks included. When the organization has
	// one of this name it returns an error or that project.
	NewProject func(ctx context.Context, orgID, name string) (projectID string, err error)
	// ProjectOrg is the organization the project is in.
	ProjectOrg func(ctx context.Context, projectID string) (orgID string, err error)
	// Block gives the project something of the product's own that holds it, such as a running job. nil
	// for a product where nothing does.
	Block func(ctx context.Context, projectID string) error
	// AddPerson gives the person a place in this project only, and Invite makes a pending invitation
	// or a live share link to it. nil for a product without them.
	AddPerson func(ctx context.Context, projectID, personID string) error
	Invite    func(ctx context.Context, projectID string) error
	// Access counts the project's project-only people and its live invitations and links.
	Access func(ctx context.Context, projectID string) (people, invites int, err error)
	// Audited counts the moves of the project in the organization's log.
	Audited func(ctx context.Context, orgID, projectID string) (int, error)
}

type moveSuite struct {
	MoveHarness
	t     *testing.T
	ctx   context.Context
	mover *org.Mover
}

// RunMove checks a MoveStore against the rules org.MoveStore and org.MoveTx state.
func RunMove(t *testing.T, h MoveHarness) {
	run := func(name string, f func(*moveSuite)) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			mover, err := org.NewMover(h.Store)
			if err != nil {
				t.Fatal(err)
			}
			f(&moveSuite{h, t, ctx, mover})
		})
	}
	run("move", (*moveSuite).move)
	run("only an owner of both", (*moveSuite).owners)
	run("the same organization, another one, a project that is gone", (*moveSuite).changed)
	run("the name is taken in the target", (*moveSuite).nameTaken)
	run("people who do not follow", (*moveSuite).people)
	run("a failure undoes everything", (*moveSuite).rollback)
	run("two moves of one project at once", (*moveSuite).moveRace)
	run("two moves in opposite directions at once", (*moveSuite).opposite)
	run("a project of the same name made at once", (*moveSuite).nameRace)
	if h.Block != nil {
		run("something holds the project", (*moveSuite).blocked)
	}
	if h.AddPerson != nil {
		run("project-only people lose their place", (*moveSuite).projectPeople)
	}
	if h.Invite != nil {
		run("invitations are revoked", (*moveSuite).invites)
	}
}

func (s *moveSuite) must(id string, err error) string {
	s.t.Helper()
	if err != nil || id == "" {
		s.t.Fatalf("got %q, %v, want an id", id, err)
	}
	return id
}

func (s *moveSuite) ok(what string, err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatalf("%s: %v", what, err)
	}
}

// setup makes a person's two organizations and a project in the first.
func (s *moveSuite) setup() org.Move {
	s.t.Helper()
	person := s.Person(s.t)
	from, to := s.must(s.NewOrg(s.ctx, person)), s.must(s.NewOrg(s.ctx, person))
	return org.Move{PersonID: person, ProjectID: s.must(s.NewProject(s.ctx, from, fresh())), FromOrgID: from, ToOrgID: to}
}

// is checks where the project is and that its move is in both logs, or in neither.
func (s *moveSuite) is(m org.Move, orgID string) {
	s.t.Helper()
	if got, err := s.ProjectOrg(s.ctx, m.ProjectID); err != nil || got != orgID {
		s.t.Errorf("the project is in %q, %v, want %q", got, err, orgID)
	}
	want := 0
	if orgID == m.ToOrgID {
		want = 1
	}
	for _, id := range []string{m.FromOrgID, m.ToOrgID} {
		if got, err := s.Audited(s.ctx, id, m.ProjectID); err != nil || got != want {
			s.t.Errorf("%d moves in the log of %s, %v, want %d", got, id, err, want)
		}
	}
}

// refused checks that Preview and Move refuse alike and change nothing.
func (s *moveSuite) refused(what string, m org.Move, want error) {
	s.t.Helper()
	if _, err := s.mover.Preview(s.ctx, m); !errors.Is(err, want) {
		s.t.Errorf("%s: Preview = %v, want %v", what, err, want)
	}
	if _, err := s.mover.Move(s.ctx, m); !errors.Is(err, want) {
		s.t.Errorf("%s: Move = %v, want %v", what, err, want)
	}
}

// held checks that the move is blocked, says why, and changes nothing.
func (s *moveSuite) held(m org.Move, why func(org.Blockers) bool) {
	s.t.Helper()
	p, err := s.mover.Preview(s.ctx, m)
	if err != nil || !why(p.Blockers) {
		s.t.Errorf("Preview = %+v, %v, want the blocker", p, err)
	}
	var blocked *org.MoveBlocked
	if _, err := s.mover.Move(s.ctx, m); !errors.As(err, &blocked) || !why(blocked.Blockers) {
		s.t.Errorf("Move = %v, want it blocked", err)
	}
	s.is(m, m.FromOrgID)
}

func (s *moveSuite) move() {
	m := s.setup()
	p, err := s.mover.Preview(s.ctx, m)
	if err != nil || p.Any() || p.People != 0 || p.Invites != 0 {
		s.t.Errorf("Preview = %+v, %v, want nothing in the way and nobody left behind", p, err)
	}
	s.is(m, m.FromOrgID)
	_, err = s.mover.Move(s.ctx, m)
	s.ok("Move", err)
	s.is(m, m.ToOrgID)
	_, err = s.mover.Move(s.ctx, m)
	if !errors.Is(err, org.ErrProjectChanged) {
		s.t.Errorf("the same move again = %v, want %v", err, org.ErrProjectChanged)
	}
	back := m
	back.FromOrgID, back.ToOrgID = m.ToOrgID, m.FromOrgID
	_, err = s.mover.Move(s.ctx, back)
	s.ok("the move back", err)
	if got, err := s.ProjectOrg(s.ctx, m.ProjectID); err != nil || got != m.FromOrgID {
		s.t.Errorf("after the move back the project is in %q, %v", got, err)
	}
}

func (s *moveSuite) owners() {
	m := s.setup()
	for _, roles := range [][2]string{{"", ""}, {role.Owner, ""}, {"", role.Owner}, {role.Owner, role.Admin}, {role.Admin, role.Owner}} {
		other := m
		other.PersonID = s.Person(s.t)
		for i, id := range []string{m.FromOrgID, m.ToOrgID} {
			if roles[i] != "" {
				s.ok("Join", s.Join(s.ctx, id, other.PersonID, roles[i]))
			}
		}
		s.refused("roles "+roles[0]+" and "+roles[1], other, org.ErrForbidden)
	}
	s.is(m, m.FromOrgID)
}

func (s *moveSuite) changed() {
	m := s.setup()
	same := m
	same.ToOrgID = m.FromOrgID
	s.refused("into the same organization", same, org.ErrSameOrg)
	// The project is in neither of the two organizations the person names.
	elsewhere := m
	elsewhere.FromOrgID = s.must(s.NewOrg(s.ctx, m.PersonID))
	s.refused("a project of another organization", elsewhere, org.ErrProjectChanged)
	// Somebody else's project, named by a person who owns two organizations of their own.
	theirs := s.setup()
	theirs.ProjectID = m.ProjectID
	s.refused("somebody else's project", theirs, org.ErrProjectChanged)
	s.is(m, m.FromOrgID)
}

func (s *moveSuite) nameTaken() {
	person := s.Person(s.t)
	from, to, name := s.must(s.NewOrg(s.ctx, person)), s.must(s.NewOrg(s.ctx, person)), fresh()
	m := org.Move{PersonID: person, ProjectID: s.must(s.NewProject(s.ctx, from, name)), FromOrgID: from, ToOrgID: to}
	s.must(s.NewProject(s.ctx, to, name))
	s.held(m, func(b org.Blockers) bool { return b.NameTaken })
}

func (s *moveSuite) blocked() {
	m := s.setup()
	s.ok("Block", s.Block(s.ctx, m.ProjectID))
	s.held(m, func(b org.Blockers) bool { return len(b.Counts) > 0 && !b.NameTaken })
}

func (s *moveSuite) people() {
	m := s.setup()
	left, both := s.Person(s.t), s.Person(s.t)
	s.ok("Join", s.Join(s.ctx, m.FromOrgID, left, role.Member))
	s.ok("Join", s.Join(s.ctx, m.FromOrgID, both, role.Admin))
	s.ok("Join", s.Join(s.ctx, m.ToOrgID, both, role.Member))
	s.leaves(m, org.Leaving{People: 1})
}

// leaves checks the counts before the move, in its answer, and that no access is left after it.
func (s *moveSuite) leaves(m org.Move, want org.Leaving) {
	s.t.Helper()
	if p, err := s.mover.Preview(s.ctx, m); err != nil || p.Leaving != want {
		s.t.Errorf("Preview = %+v, %v, want %+v", p.Leaving, err, want)
	}
	if done, err := s.mover.Move(s.ctx, m); err != nil || done.Leaving != want {
		s.t.Errorf("Move = %+v, %v, want %+v", done.Leaving, err, want)
	}
	s.is(m, m.ToOrgID)
	if people, invites, err := s.Access(s.ctx, m.ProjectID); err != nil || people != 0 || invites != 0 {
		s.t.Errorf("after the move: %d project-only people and %d invitations, %v, want none", people, invites, err)
	}
}

func (s *moveSuite) projectPeople() {
	m := s.setup()
	left, member := s.Person(s.t), s.Person(s.t)
	s.ok("AddPerson", s.AddPerson(s.ctx, m.ProjectID, left))
	s.ok("AddPerson", s.AddPerson(s.ctx, m.ProjectID, member))
	s.ok("Join", s.Join(s.ctx, m.ToOrgID, member, role.Member))
	s.leaves(m, org.Leaving{People: 1})
}

func (s *moveSuite) invites() {
	m := s.setup()
	s.ok("Invite", s.Invite(s.ctx, m.ProjectID))
	s.ok("Invite", s.Invite(s.ctx, m.ProjectID))
	s.leaves(m, org.Leaving{Invites: 2})
}

var errLog = errors.New("orgtest: the second log entry fails")

// failing is the product's store whose move fails at its last step.
type failing struct{ org.MoveStore }

func (f failing) MoveTx(ctx context.Context, g func(org.MoveTx) error) error {
	return f.MoveStore.MoveTx(ctx, func(tx org.MoveTx) error { return g(failingTx{tx}) })
}

type failingTx struct{ org.MoveTx }

func (f failingTx) Audit(ctx context.Context, m org.Move, orgID string) error {
	if orgID == m.ToOrgID {
		return errLog
	}
	return f.MoveTx.Audit(ctx, m, orgID)
}

func (s *moveSuite) rollback() {
	m := s.setup()
	people := 0
	if s.AddPerson != nil {
		s.ok("AddPerson", s.AddPerson(s.ctx, m.ProjectID, s.Person(s.t)))
		people = 1
	}
	mover, err := org.NewMover(failing{s.Store})
	s.ok("NewMover", err)
	if _, err := mover.Move(s.ctx, m); !errors.Is(err, errLog) {
		s.t.Errorf("Move = %v, want %v", err, errLog)
	}
	s.is(m, m.FromOrgID)
	if got, _, err := s.Access(s.ctx, m.ProjectID); err != nil || got != people {
		s.t.Errorf("%d project-only people after a failed move, %v, want %d", got, err, people)
	}
}

func (s *moveSuite) moveRace() {
	for range 5 {
		m := s.setup()
		moves := [2]org.Move{m, m}
		moves[1].ToOrgID = s.must(s.NewOrg(s.ctx, m.PersonID))
		errs := both(func(i int) error {
			_, err := s.mover.Move(s.ctx, moves[i])
			return err
		})
		won := 0
		if errs[0] != nil {
			won = 1
		}
		if errs[won] != nil || !errors.Is(errs[1-won], org.ErrProjectChanged) {
			s.t.Fatalf("at once: %v and %v, want one to win and the other %v", errs[0], errs[1], org.ErrProjectChanged)
		}
		if got, err := s.ProjectOrg(s.ctx, m.ProjectID); err != nil || got != moves[won].ToOrgID {
			s.t.Errorf("the project is in %q, %v, want the winner's %q", got, err, moves[won].ToOrgID)
		}
	}
}

func (s *moveSuite) opposite() {
	for range 5 {
		m := s.setup()
		back := org.Move{PersonID: m.PersonID, ProjectID: s.must(s.NewProject(s.ctx, m.ToOrgID, fresh())), FromOrgID: m.ToOrgID, ToOrgID: m.FromOrgID}
		moves := [2]org.Move{m, back}
		errs := both(func(i int) error {
			_, err := s.mover.Move(s.ctx, moves[i])
			return err
		})
		if errs[0] != nil || errs[1] != nil {
			s.t.Fatalf("at once: %v and %v, want both to go through", errs[0], errs[1])
		}
		s.is(m, m.ToOrgID)
		s.is(back, back.ToOrgID)
	}
}

func (s *moveSuite) nameRace() {
	for range 5 {
		person := s.Person(s.t)
		from, to, name := s.must(s.NewOrg(s.ctx, person)), s.must(s.NewOrg(s.ctx, person)), fresh()
		m := org.Move{PersonID: person, ProjectID: s.must(s.NewProject(s.ctx, from, name)), FromOrgID: from, ToOrgID: to}
		var made string
		errs := both(func(i int) (err error) {
			if i == 0 {
				_, err = s.mover.Move(s.ctx, m)
			} else {
				made, err = s.NewProject(s.ctx, to, name)
			}
			return err
		})
		if errs[0] == nil && errs[1] == nil && made != m.ProjectID {
			s.t.Error("a move and a new project at once left two projects of one name in the organization")
		}
		if errs[0] != nil && !errors.As(errs[0], new(*org.MoveBlocked)) {
			s.t.Errorf("Move = %v, want nil or blocked", errs[0])
		}
	}
}
