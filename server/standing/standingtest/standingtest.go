// Package standingtest has Run, the contract a product must pass to block people and delete accounts
// with package standing, and an in-memory product. Import it from tests only.
package standingtest

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/operator"
	"github.com/more-than-code/product-kit/server/standing"
	"github.com/more-than-code/product-kit/server/token"
)

// Person is one the harness made. Identity is what the product's sign-in proves, written as text.
type Person struct{ ID, Identity string }

// Harness is how the suite reaches the product, through the product's own code wherever it has some:
// the doors above all (SignIn, Session, Agent, Token and Join), since they are what the gate is for.
// Nobody in the database may be leaving when the suite starts, and nothing else may use it meanwhile.
type Harness struct {
	Store     standing.Store
	Operators *operator.Service
	// DeleteFiles is the product's Config.DeleteFiles. nil when it stores none, with AddFile.
	DeleteFiles func(ctx context.Context, names []string) error

	// NewPerson makes a person with no organization, an operator or not.
	NewPerson func(ctx context.Context, operator bool) (Person, error)
	// NewOrg makes an organization. The first person is an owner, and with owners set the others are
	// too; a personal one has just the one owner, and others can still be members.
	NewOrg func(ctx context.Context, personal, owners bool, people ...string) (orgID string, err error)

	// SignIn signs a person in, making the account of one it does not know, and returns the session.
	SignIn func(ctx context.Context, identity string) (session string, err error)
	// Connect connects an agent for the person and returns its access token.
	Connect func(ctx context.Context, personID string) (access string, err error)
	// NewToken makes a token of the organization.
	NewToken func(ctx context.Context, orgID string) (token string, err error)

	// Session, Agent and Token make one ordinary request each: nil when it was served, the refusal of
	// package standing, or any other error for a credential the product does not know.
	Session, Agent, Token func(ctx context.Context, credential string) error
	// Join makes the person a member, as accepting an invitation does.
	Join func(ctx context.Context, orgID, personID string) error
	// MakeOwner makes a member an owner, as a change of role does.
	MakeOwner func(ctx context.Context, orgID, personID string) error

	// AddFile stores a file of the person in the organization, and one of the person alone for "".
	AddFile func(ctx context.Context, personID, orgID string) error
	// Traces counts what is left of the person, or of the organization: rows of any table that hold
	// the id, the audit log's too, and stored files. The suite also gives it the reason of a block.
	Traces func(ctx context.Context, id string) (int, error)
	// Audited returns the audit log's entries about the person, the oldest first.
	Audited func(ctx context.Context, personID string) ([]standing.Event, error)
}

// Run checks a product.
func Run(t *testing.T, h Harness) {
	now := time.Now()
	run := func(name string, f func(*suite)) {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			now = now.Add(2 * wait) // whoever an earlier test left behind is due
			s := &suite{Harness: h, t: t, ctx: ctx, now: now}
			c := standing.Config{Store: h.Store, Operators: h.Operators, Wait: wait, Now: func() time.Time { return s.now }}
			if h.DeleteFiles != nil {
				c.DeleteFiles = func(ctx context.Context, names []string) error {
					if s.filesDown {
						return errFiles
					}
					if s.duringErase != nil {
						s.duringErase()
					}
					return h.DeleteFiles(ctx, names)
				}
			}
			svc, err := standing.New(c)
			s.must("New", err)
			s.config, s.svc = c, svc
			if _, err := svc.EraseDue(ctx, time.Minute); err != nil {
				t.Fatalf("EraseDue = %v", err)
			}
			f(s)
			now = s.now
		})
	}
	run("a blocked person is refused everywhere", (*suite).blocked)
	run("who may block whom", (*suite).protected)
	run("a leaving person is refused everywhere and can stay", (*suite).leaving)
	run("organizations at a deletion", (*suite).orgs)
	run("erased", (*suite).erased)
	run("a failure leaves the account", (*suite).failure)
	run("a block outlives the account", (*suite).remembered)
	run("an operator deletes for a person", (*suite).deleteFor)
	run("nobody", (*suite).nobody)
	run("a failed step changes nothing", (*suite).rollback)
	run("two owners leave at once", (*suite).ownersRace)
	run("someone joins as the owner leaves", (*suite).joinRace)
	run("two jobs at once", (*suite).jobsRace)
	run("a blocked person signs in as the job erases them", (*suite).signInRace)
	run("a member is made an owner as they leave", (*suite).ownerRace)
	run("one that fails does not hold up the others", (*suite).turns)
	run("one that hangs does not hold up the others", (*suite).hangs)
}

const wait = 7 * 24 * time.Hour

var errFiles = errors.New("standingtest: the files are down")

type suite struct {
	Harness
	t         *testing.T
	ctx       context.Context
	config    standing.Config
	svc       *standing.Service
	now       time.Time
	filesDown bool
	// duringErase runs while the job deletes files, with its locks held.
	duringErase func()
}

func (s *suite) must(what string, err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatalf("%s: %v", what, err)
	}
}

func (s *suite) want(what string, err, want error) {
	s.t.Helper()
	if !errors.Is(err, want) {
		s.t.Errorf("%s = %v, want %v", what, err, want)
	}
}

// leavingAt checks that err refuses a person who is leaving, and says when.
func (s *suite) leavingAt(what string, err error, due time.Time) {
	s.t.Helper()
	var l *standing.Leaving
	if !errors.As(err, &l) || !l.Due.Equal(due) {
		s.t.Errorf("%s = %v, want *Leaving at %v", what, err, due)
	}
}

func (s *suite) person(operator bool) Person {
	s.t.Helper()
	p, err := s.NewPerson(s.ctx, operator)
	s.must("NewPerson", err)
	return p
}

func (s *suite) org(personal, owners bool, people ...Person) string {
	s.t.Helper()
	ids := make([]string, len(people))
	for i, p := range people {
		ids[i] = p.ID
	}
	id, err := s.NewOrg(s.ctx, personal, owners, ids...)
	s.must("NewOrg", err)
	return id
}

func (s *suite) token(org string) string {
	s.t.Helper()
	tok, err := s.NewToken(s.ctx, org)
	s.must("NewToken", err)
	return tok
}

func (s *suite) signIn(p Person) string {
	s.t.Helper()
	session, err := s.SignIn(s.ctx, p.Identity)
	s.must("SignIn", err)
	return session
}

// access is a session and an agent connection that work.
func (s *suite) access(p Person) (session, agent string) {
	s.t.Helper()
	session = s.signIn(p)
	agent, err := s.Connect(s.ctx, p.ID)
	s.must("Connect", err)
	s.must("Session", s.Session(s.ctx, session))
	s.must("Agent", s.Agent(s.ctx, agent))
	return session, agent
}

func (s *suite) traces(id string) int {
	s.t.Helper()
	n, err := s.Traces(s.ctx, id)
	s.must("Traces", err)
	return n
}

// audited checks the actions in the audit log, and returns the last entry.
func (s *suite) audited(p Person, want ...standing.Action) (last standing.Event) {
	s.t.Helper()
	events, err := s.Audited(s.ctx, p.ID)
	s.must("Audited", err)
	var got []standing.Action
	for _, e := range events {
		got, last = append(got, e.Action), e
	}
	if !slices.Equal(got, want) {
		s.t.Errorf("the audit log has %v, want %v", got, want)
	}
	return last
}

// eraseDue runs the job and returns why it failed for p, nil when it did not.
func (s *suite) eraseDue(p Person) error {
	s.t.Helper()
	run, err := s.svc.EraseDue(s.ctx, time.Minute)
	s.must("EraseDue", err)
	for _, f := range run.Failed {
		if f.ID == p.ID {
			return f.Err
		}
	}
	return nil
}

func (s *suite) blocked() {
	op, p, other := s.person(true), s.person(false), s.person(false)
	own, shared := s.org(true, true, p), s.org(false, true, p, other)
	ownToken, sharedToken := s.token(own), s.token(shared)
	session, agent := s.access(p)
	s.must("Token", s.Token(s.ctx, ownToken))

	s.must("Block", s.svc.Block(s.ctx, op.ID, p.ID, " spam "))
	if s.Session(s.ctx, session) == nil {
		s.t.Error("the session still works")
	}
	if s.Agent(s.ctx, agent) == nil {
		s.t.Error("the agent connection still works")
	}
	s.want("a token of the organization they alone own", s.Token(s.ctx, ownToken), standing.ErrPaused)
	s.must("a token of an organization with another owner", s.Token(s.ctx, sharedToken))
	_, err := s.SignIn(s.ctx, p.Identity)
	s.want("SignIn", err, standing.ErrBlocked)
	s.want("Join their organization", s.Join(s.ctx, own, other.ID), standing.ErrPaused)
	if e := s.audited(p, standing.Blocked); e.ActorID != op.ID || e.Reason != "spam" {
		s.t.Errorf("the audit log has %+v", e)
	}
	s.must("Block again", s.svc.Block(s.ctx, op.ID, p.ID, "other"))
	s.audited(p, standing.Blocked)
	_, err = s.svc.Delete(s.ctx, p.ID)
	s.want("Delete", err, standing.ErrBlocked)

	// Whatever slipped in after the block is refused by the state, not by being gone.
	if late, err := s.Connect(s.ctx, p.ID); err == nil {
		s.want("a late agent connection", s.Agent(s.ctx, late), standing.ErrBlocked)
	}

	s.must("Unblock", s.svc.Unblock(s.ctx, op.ID, p.ID))
	s.must("Token after the unblock", s.Token(s.ctx, ownToken))
	if s.Session(s.ctx, session) == nil {
		s.t.Error("the unblock brought the old session back")
	}
	if s.Agent(s.ctx, agent) == nil {
		s.t.Error("the unblock brought the old agent connection back")
	}
	s.access(p)
	s.audited(p, standing.Blocked, standing.Unblocked)
	s.must("Unblock again", s.svc.Unblock(s.ctx, op.ID, p.ID))
	s.audited(p, standing.Blocked, standing.Unblocked)
}

func (s *suite) protected() {
	op, op2, p, other := s.person(true), s.person(true), s.person(false), s.person(false)
	s.want("Block oneself", s.svc.Block(s.ctx, op.ID, op.ID, "x"), standing.ErrProtected)
	s.want("Block an operator", s.svc.Block(s.ctx, op.ID, op2.ID, "x"), standing.ErrProtected)
	_, err := s.svc.DeleteFor(s.ctx, op.ID, op2.ID)
	s.want("DeleteFor an operator", err, standing.ErrProtected)
	_, err = s.svc.DeleteFor(s.ctx, op.ID, op.ID)
	s.want("DeleteFor oneself", err, standing.ErrProtected)
	for _, id := range []string{"", p.ID} {
		s.want("Block", s.svc.Block(s.ctx, id, other.ID, "x"), operator.ErrNotOperator)
		s.want("Unblock", s.svc.Unblock(s.ctx, id, other.ID), operator.ErrNotOperator)
		_, err := s.svc.DeleteFor(s.ctx, id, other.ID)
		s.want("DeleteFor", err, operator.ErrNotOperator)
	}
	s.want("Block with no reason", s.svc.Block(s.ctx, op.ID, p.ID, " \n"), standing.ErrReason)
	s.access(p)
	s.access(op2)
	s.audited(p)
	s.audited(op2)
}

func (s *suite) leaving() {
	p, other := s.person(false), s.person(false)
	own := s.org(true, true, p)
	tok := s.token(own)
	session, agent := s.access(p)

	due, err := s.svc.Delete(s.ctx, p.ID)
	s.must("Delete", err)
	if d := due.Sub(s.now.Add(wait)).Abs(); d > time.Second {
		s.t.Errorf("due %v, %v off", due, d)
	}
	if s.Session(s.ctx, session) == nil {
		s.t.Error("the session still works")
	}
	if s.Agent(s.ctx, agent) == nil {
		s.t.Error("the agent connection still works")
	}
	s.want("a token of the organization that goes", s.Token(s.ctx, tok), standing.ErrPaused)
	s.want("Join", s.Join(s.ctx, own, other.ID), standing.ErrPaused)
	s.leavingAt("Session of the wait page", s.Session(s.ctx, s.signIn(p)), due)
	if late, err := s.Connect(s.ctx, p.ID); err == nil {
		s.leavingAt("a late agent connection", s.Agent(s.ctx, late), due)
	}

	s.now = s.now.Add(time.Hour)
	again, err := s.svc.Delete(s.ctx, p.ID)
	s.must("Delete again", err)
	if !again.Equal(due) {
		s.t.Errorf("asked again, the date moved from %v to %v", due, again)
	}
	s.audited(p, standing.Left)
	s.must("EraseDue before the date", s.eraseDue(p))

	s.must("Keep", s.svc.Keep(s.ctx, p.ID))
	s.must("Token after Keep", s.Token(s.ctx, tok))
	if s.Session(s.ctx, session) == nil {
		s.t.Error("Keep brought the old session back")
	}
	if s.Agent(s.ctx, agent) == nil {
		s.t.Error("Keep brought the old agent connection back")
	}
	s.access(p)
	s.must("Keep again", s.svc.Keep(s.ctx, p.ID))
	s.audited(p, standing.Left, standing.Kept)

	_, err = s.svc.Delete(s.ctx, p.ID)
	s.must("Delete", err)
	s.now = s.now.Add(wait + time.Second)
	s.want("Keep after the date", s.svc.Keep(s.ctx, p.ID), standing.ErrStarted)
}

func (s *suite) orgs() {
	p, member, owner := s.person(false), s.person(false), s.person(false)
	own := s.org(true, true, p)
	alone := s.org(false, true, p)
	s.org(false, true, p, owner)  // stays with its other owner
	s.org(false, false, owner, p) // p is only a member
	stuck := s.org(false, false, p, member)

	ids := func(orgs []standing.Org) (out []string) {
		for _, o := range orgs {
			if o.Name == "" {
				s.t.Errorf("organization %s has no name", o.ID)
			}
			out = append(out, o.ID)
		}
		slices.Sort(out)
		return out
	}
	plan, err := s.svc.Plan(s.ctx, p.ID)
	s.must("Plan", err)
	goes := []string{own, alone}
	slices.Sort(goes)
	if got := ids(plan.Goes); !slices.Equal(got, goes) {
		s.t.Errorf("goes %v, want %v", got, goes)
	}
	if got := ids(plan.NeedOwner); !slices.Equal(got, []string{stuck}) {
		s.t.Errorf("need an owner: %v, want %v", got, stuck)
	}
	refused := func() {
		s.t.Helper()
		var need *standing.NeedOwner
		if _, err := s.svc.Delete(s.ctx, p.ID); !errors.As(err, &need) || !slices.Contains(ids(need.Orgs), stuck) {
			s.t.Errorf("Delete = %v, want *NeedOwner with %s", err, stuck)
		}
		s.access(p)
	}
	refused()

	// A personal organization is never anyone else's, so other people in it are in the way too.
	host, guest := s.person(false), s.person(false)
	s.org(true, false, host, guest)
	if _, err := s.svc.Delete(s.ctx, host.ID); !errors.As(err, new(*standing.NeedOwner)) {
		s.t.Errorf("Delete with a guest in the personal organization = %v", err)
	}

	// An owner who is leaving is nobody to hand over to.
	first, second := s.person(false), s.person(false)
	handed := s.org(false, true, first, second)
	_, err = s.svc.Delete(s.ctx, first.ID)
	s.must("Delete of the first owner", err)
	if _, err := s.svc.Delete(s.ctx, second.ID); !errors.As(err, new(*standing.NeedOwner)) {
		s.t.Errorf("Delete of the last owner who may act = %v", err)
	}
	// What happens to the other owner since does not keep the first one's account from going.
	s.must("Block", s.svc.Block(s.ctx, s.person(true).ID, second.ID, "x"))
	s.now = s.now.Add(wait + time.Second)
	s.must("EraseDue", s.eraseDue(first))
	if s.traces(first.ID) != 0 || s.traces(handed) == 0 {
		s.t.Error("the account is still there, or the organization of a blocked owner is gone")
	}
}

func (s *suite) erased() {
	p, other := s.person(false), s.person(false)
	own, shared := s.org(true, true, p), s.org(false, true, p, other)
	s.token(own)
	sharedToken := s.token(shared)
	s.access(p)
	if s.AddFile != nil {
		for _, org := range []string{"", own, shared} {
			s.must("AddFile", s.AddFile(s.ctx, p.ID, org))
		}
		s.must("AddFile", s.AddFile(s.ctx, other.ID, shared))
	}
	kept := s.traces(other.ID)
	_, err := s.svc.Delete(s.ctx, p.ID)
	s.must("Delete", err)
	s.signIn(p) // a session on the wait page goes too
	s.now = s.now.Add(wait + time.Second)

	s.must("EraseDue", s.eraseDue(p))
	s.must("EraseDue twice", s.eraseDue(p))
	if n := s.traces(p.ID); n != 0 {
		s.t.Errorf("%d traces of the person", n)
	}
	if n := s.traces(own); n != 0 {
		s.t.Errorf("%d traces of their organization", n)
	}
	if n := s.traces(other.ID); n != kept {
		s.t.Errorf("the other person had %d traces, and has %d", kept, n)
	}
	s.must("a token of the organization that stays", s.Token(s.ctx, sharedToken))
	s.want("Keep", s.svc.Keep(s.ctx, p.ID), standing.ErrNoPerson)
	s.must("signing up again", s.Session(s.ctx, s.signIn(p)))
}

func (s *suite) failure() {
	p, guest := s.person(false), s.person(false)
	own := s.org(false, true, p)
	_, err := s.svc.Delete(s.ctx, p.ID)
	s.must("Delete", err)
	s.now = s.now.Add(wait + time.Second)
	if s.AddFile != nil {
		s.must("AddFile", s.AddFile(s.ctx, p.ID, own))
		before := s.traces(p.ID)
		s.filesDown = true
		s.want("EraseDue with the files down", s.eraseDue(p), errFiles)
		if n := s.traces(p.ID); n != before {
			s.t.Errorf("a failed run left %d of %d traces", n, before)
		}
		s.filesDown = false
	}
	s.must("the next run", s.eraseDue(p))
	if n := s.traces(p.ID) + s.traces(own); n != 0 {
		s.t.Errorf("the next run left %d traces", n)
	}

	// People who came in on some other way are never deleted with the organization.
	p = s.person(false)
	_, err = s.svc.Delete(s.ctx, p.ID)
	s.must("Delete", err)
	late := s.org(false, false, p, guest)
	s.now = s.now.Add(wait + time.Second)
	if err := s.eraseDue(p); !errors.As(err, new(*standing.NeedOwner)) {
		s.t.Errorf("EraseDue with a guest in the organization = %v", err)
	}
	if s.traces(late) == 0 {
		s.t.Error("an organization with another person in it is gone")
	}
}

func (s *suite) remembered() {
	op, p := s.person(true), s.person(false)
	_, err := s.svc.Delete(s.ctx, p.ID)
	s.must("Delete", err)
	reason := token.New("reason ")
	s.must("Block", s.svc.Block(s.ctx, op.ID, p.ID, reason))
	if s.traces(reason) == 0 {
		s.t.Error("Traces does not find the reason of a block")
	}
	s.want("Keep while blocked", s.svc.Keep(s.ctx, p.ID), standing.ErrBlocked)
	undone := errors.New("undone")
	s.want("KeepBlock twice", s.Store.Tx(s.ctx, func(tx standing.Tx) error {
		_, err := tx.Lock(s.ctx, p.ID)
		return cmp.Or(err, tx.KeepBlock(s.ctx, p.ID), tx.KeepBlock(s.ctx, p.ID), undone)
	}), undone)
	s.now = s.now.Add(wait + time.Second)
	s.must("EraseDue", s.eraseDue(p))
	if n := s.traces(p.ID); n != 0 {
		s.t.Errorf("%d traces of the person", n)
	}
	if n := s.traces(reason); n != 0 {
		s.t.Errorf("%d traces of the block's reason", n)
	}
	for range 2 { // the refusal makes no account
		_, err = s.SignIn(s.ctx, p.Identity)
		s.want("SignIn after the account is gone", err, standing.ErrBlocked)
	}
}

func (s *suite) deleteFor() {
	op, p, guest := s.person(true), s.person(false), s.person(false)
	session, _ := s.access(p)
	due, err := s.svc.DeleteFor(s.ctx, op.ID, p.ID)
	s.must("DeleteFor", err)
	if s.Session(s.ctx, session) == nil {
		s.t.Error("the session still works")
	}
	if e := s.audited(p, standing.Left); e.ActorID != op.ID {
		s.t.Errorf("the audit log has %+v", e)
	}
	s.leavingAt("Session", s.Session(s.ctx, s.signIn(p)), due)
	s.must("Keep", s.svc.Keep(s.ctx, p.ID))
	s.org(false, false, p, guest)
	if _, err := s.svc.DeleteFor(s.ctx, op.ID, p.ID); !errors.As(err, new(*standing.NeedOwner)) {
		s.t.Errorf("DeleteFor the only owner = %v", err)
	}
}

func (s *suite) nobody() {
	op, gone := s.person(true), s.person(false)
	_, err := s.svc.Delete(s.ctx, gone.ID)
	s.must("Delete", err)
	s.now = s.now.Add(wait + time.Second)
	s.must("EraseDue", s.eraseDue(gone))

	s.want("Block", s.svc.Block(s.ctx, op.ID, gone.ID, "x"), standing.ErrNoPerson)
	s.want("Unblock", s.svc.Unblock(s.ctx, op.ID, gone.ID), standing.ErrNoPerson)
	_, err = s.svc.Delete(s.ctx, gone.ID)
	s.want("Delete", err, standing.ErrNoPerson)
	_, err = s.svc.Plan(s.ctx, gone.ID)
	s.want("Plan", err, standing.ErrNoPerson)
}

func (s *suite) rollback() {
	p := s.person(false)
	session, agent := s.access(p)
	boom := errors.New("boom")
	err := s.Store.Tx(s.ctx, func(tx standing.Tx) error {
		if _, err := tx.Lock(s.ctx, p.ID); err != nil {
			return err
		}
		e := standing.Event{Action: standing.Blocked, ActorID: p.ID, PersonID: p.ID, Reason: "x"}
		return errors.Join(tx.SetBlocked(s.ctx, p.ID, &e), tx.SetDue(s.ctx, p.ID, s.now),
			tx.EndAccess(s.ctx, p.ID), tx.Audit(s.ctx, e), boom)
	})
	s.want("Tx", err, boom)
	s.must("Session", s.Session(s.ctx, session))
	s.must("Agent", s.Agent(s.ctx, agent))
	s.audited(p)
}

const races = 10

func (s *suite) ownersRace() {
	for range races {
		a, b, member := s.person(false), s.person(false), s.person(false)
		org := s.org(false, true, a, b)
		s.must("Join", s.Join(s.ctx, org, member.ID))
		var errs [2]error
		var wg sync.WaitGroup
		for i, p := range []Person{a, b} {
			wg.Go(func() { _, errs[i] = s.svc.Delete(s.ctx, p.ID) })
		}
		wg.Wait()
		left := 0
		for _, err := range errs {
			if err == nil {
				left++
			} else if !errors.As(err, new(*standing.NeedOwner)) {
				s.t.Errorf("Delete = %v", err)
			}
		}
		if left != 1 {
			s.t.Fatalf("%d of the two owners left, want 1", left)
		}
	}
}

func (s *suite) joinRace() {
	for range races {
		p, guest := s.person(false), s.person(false)
		org := s.org(false, true, p)
		var left, joined error
		var wg sync.WaitGroup
		wg.Go(func() { _, left = s.svc.Delete(s.ctx, p.ID) })
		wg.Go(func() { joined = s.Join(s.ctx, org, guest.ID) })
		wg.Wait()
		switch {
		case left == nil && errors.Is(joined, standing.ErrPaused):
		case joined == nil && errors.As(left, new(*standing.NeedOwner)):
		default:
			s.t.Fatalf("Delete = %v and Join = %v, want one of them refused", left, joined)
		}
	}
}

func (s *suite) jobsRace() {
	var people []Person
	for range races {
		p := s.person(false)
		s.org(true, true, p)
		if s.AddFile != nil {
			s.must("AddFile", s.AddFile(s.ctx, p.ID, ""))
		}
		_, err := s.svc.Delete(s.ctx, p.ID)
		s.must("Delete", err)
		people = append(people, p)
	}
	s.now = s.now.Add(wait + time.Second)
	runs, errs := make([]standing.Run, 3), make([]error, 3)
	var wg sync.WaitGroup
	for i := range runs {
		wg.Go(func() { runs[i], errs[i] = s.svc.EraseDue(s.ctx, time.Minute) })
	}
	wg.Wait()
	erased := 0
	for i, r := range runs {
		s.must("EraseDue", errs[i])
		for _, f := range r.Failed {
			if !slices.ContainsFunc(people, func(p Person) bool { return p.ID == f.ID }) {
				continue // left by an earlier test
			}
			s.t.Errorf("%s failed: %v", f.ID, f.Err)
		}
		erased += r.Erased
	}
	if erased != len(people) {
		s.t.Errorf("the runs say they erased %d accounts, want %d", erased, len(people))
	}
	for _, p := range people {
		if n := s.traces(p.ID); n != 0 {
			s.t.Errorf("%d traces of %s", n, p.ID)
		}
	}
}

// settle is long enough for a request to reach a lock that the suite holds.
const settle = 100 * time.Millisecond

func (s *suite) signInRace() {
	op := s.person(true)
	for range 3 {
		p := s.person(false)
		_, err := s.svc.Delete(s.ctx, p.ID)
		s.must("Delete", err)
		s.must("Block", s.svc.Block(s.ctx, op.ID, p.ID, "spam"))
		s.now = s.now.Add(wait + time.Second)

		errs := make([]error, 8)
		var wg sync.WaitGroup
		signIns := sync.OnceFunc(func() {
			for i := range errs {
				wg.Go(func() { _, errs[i] = s.SignIn(s.ctx, p.Identity) })
			}
		})
		if s.AddFile != nil {
			s.must("AddFile", s.AddFile(s.ctx, p.ID, ""))
			s.duringErase = func() { signIns(); time.Sleep(settle) }
		} else {
			signIns()
		}
		s.must("EraseDue", s.eraseDue(p))
		s.duringErase = nil
		wg.Wait()
		for _, err := range errs {
			s.want("SignIn during the erase", err, standing.ErrBlocked)
		}
		_, err = s.SignIn(s.ctx, p.Identity)
		s.want("SignIn after the erase", err, standing.ErrBlocked)
	}
}

func (s *suite) ownerRace() {
	owner, p := s.person(false), s.person(false)
	org := s.org(false, false, owner, p)
	// The steps of Delete for p, with the change of role in the middle.
	made := make(chan error, 1)
	due := s.now.Add(wait).UTC().Truncate(time.Second)
	s.must("leaving", s.Store.Tx(s.ctx, func(tx standing.Tx) error {
		if _, err := tx.Lock(s.ctx, p.ID); err != nil {
			return err
		}
		if _, err := tx.Orgs(s.ctx, p.ID); err != nil {
			return err
		}
		go func() { made <- s.MakeOwner(s.ctx, org, p.ID) }()
		time.Sleep(settle)
		return tx.SetDue(s.ctx, p.ID, due)
	}))
	s.leavingAt("MakeOwner of a leaving person", <-made, due)
	if _, err := s.svc.Delete(s.ctx, owner.ID); !errors.As(err, new(*standing.NeedOwner)) {
		s.t.Errorf("Delete of the only owner who may act = %v", err)
	}

	blocked := s.person(false)
	s.must("Join", s.Join(s.ctx, org, blocked.ID))
	s.must("Block", s.svc.Block(s.ctx, s.person(true).ID, blocked.ID, "x"))
	s.want("MakeOwner of a blocked person", s.MakeOwner(s.ctx, org, blocked.ID), standing.ErrBlocked)

	next := s.person(false)
	s.must("Join", s.Join(s.ctx, org, next.ID))
	s.must("MakeOwner", s.MakeOwner(s.ctx, org, next.ID))
	_, err := s.svc.Delete(s.ctx, owner.ID)
	s.must("Delete with another owner", err)
}

// oneAtATime is a Store whose every run takes one account.
type oneAtATime struct{ standing.Store }

func (o oneAtATime) Due(ctx context.Context, now time.Time, _ int) ([]standing.Person, error) {
	return o.Store.Due(ctx, now, 1)
}

func (s *suite) turns() {
	stuck, p := s.person(false), s.person(false)
	_, err := s.svc.Delete(s.ctx, stuck.ID)
	s.must("Delete", err)
	s.org(false, false, stuck, s.person(false)) // cannot be erased
	s.now = s.now.Add(time.Minute)
	_, err = s.svc.Delete(s.ctx, p.ID)
	s.must("Delete", err)
	s.now = s.now.Add(wait + time.Second)

	c := s.config
	c.Store = oneAtATime{c.Store}
	one, err := standing.New(c)
	s.must("New", err)
	for range 20 { // those that earlier tests left take their turn too
		_, err := one.EraseDue(s.ctx, time.Minute)
		s.must("EraseDue", err)
		s.now = s.now.Add(time.Second)
	}
	if s.traces(p.ID) != 0 {
		s.t.Error("20 runs did not reach the second account")
	}
	if s.traces(stuck.ID) == 0 {
		s.t.Error("an account that cannot be erased is gone")
	}
}

func (s *suite) hangs() {
	if s.AddFile == nil {
		return // nothing in a run waits for anything but the database
	}
	p, other := s.person(false), s.person(false)
	s.must("AddFile", s.AddFile(s.ctx, p.ID, ""))
	_, err := s.svc.Delete(s.ctx, p.ID)
	s.must("Delete", err)
	s.now = s.now.Add(time.Minute)
	_, err = s.svc.Delete(s.ctx, other.ID)
	s.must("Delete", err)
	s.now = s.now.Add(wait + time.Second)

	c := s.config
	c.DeleteFiles = func(ctx context.Context, _ []string) error { <-ctx.Done(); return ctx.Err() }
	hanging, err := standing.New(c)
	s.must("New", err)
	run, err := hanging.EraseDue(s.ctx, 4*time.Second)
	s.must("EraseDue", err)
	if !slices.ContainsFunc(run.Failed, func(f standing.Failure) bool { return f.ID == p.ID }) {
		s.t.Errorf("the account whose files hang is not in %+v", run.Failed)
	}
	if s.traces(p.ID) == 0 || s.traces(other.ID) != 0 {
		s.t.Error("the account whose files hang is gone, or the other one is not")
	}
	s.must("the next run", s.eraseDue(p))
}
