package standing_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/operator"
	"github.com/more-than-code/product-kit/server/standing"
	"github.com/more-than-code/product-kit/server/standing/standingtest"
)

var due = time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)

func TestState(t *testing.T) {
	var leaving *standing.Leaving
	for _, c := range []struct {
		state          standing.State
		signIn         error
		acts, isLeaver bool
	}{
		{standing.State{}, nil, true, false},
		{standing.State{Due: due}, nil, false, true},
		{standing.State{Blocked: true}, standing.ErrBlocked, false, false},
		{standing.State{Blocked: true, Due: due}, standing.ErrBlocked, false, false},
	} {
		if err := c.state.SignIn(); !errors.Is(err, c.signIn) {
			t.Errorf("%+v: SignIn = %v, want %v", c.state, err, c.signIn)
		}
		err := c.state.Act()
		if (err == nil) != c.acts || errors.As(err, &leaving) != c.isLeaver {
			t.Errorf("%+v: Act = %v", c.state, err)
		}
	}
	if leaving.Fields()["deletion_at"] != "2026-12-31T10:00:00Z" {
		t.Errorf("Fields = %v", leaving.Fields())
	}
}

func TestOrgActs(t *testing.T) {
	active, blocked, leaving := standing.State{}, standing.State{Blocked: true}, standing.State{Due: due}
	if err := standing.OrgActs(blocked, leaving, active); err != nil {
		t.Errorf("with an active owner: %v", err)
	}
	for _, owners := range [][]standing.State{nil, {blocked}, {blocked, leaving}} {
		if err := standing.OrgActs(owners...); !errors.Is(err, standing.ErrPaused) {
			t.Errorf("%+v: %v", owners, err)
		}
	}
}

func TestConfirmName(t *testing.T) {
	if err := standing.ConfirmName(" Octo-Cat ", "octo-cat"); err != nil {
		t.Error(err)
	}
	for _, c := range [][2]string{{"octocat", "octo-cat"}, {"", "octo-cat"}, {"", ""}} {
		if err := standing.ConfirmName(c[0], c[1]); !errors.Is(err, standing.ErrConfirm) {
			t.Errorf("%q: %v", c, err)
		}
	}
}

func TestStatus(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{standing.ErrBlocked, 403, "account_blocked"},
		{&standing.Leaving{Due: due}, 403, "account_leaving"},
		{standing.ErrPaused, 403, "organization_paused"},
		{standing.ErrStarted, 409, "deletion_started"},
		{&standing.NeedOwner{}, 409, "organizations_need_owner"},
		{standing.ErrProtected, 409, "operator_protected"},
		{standing.ErrNoPerson, 404, "not_found"},
		{standing.ErrReason, 400, "invalid_input"},
		{standing.ErrConfirm, 400, "invalid_input"},
		{operator.ErrNotOperator, 403, "forbidden"},
	} {
		if status, code, ok := standing.Status(fmt.Errorf("x: %w", c.err)); status != c.status || code != c.code || !ok {
			t.Errorf("Status(%v) = %d %q %v", c.err, status, code, ok)
		}
	}
	for _, err := range []error{nil, errors.New("down")} {
		if _, _, ok := standing.Status(err); ok {
			t.Errorf("Status(%v) is a refusal", err)
		}
	}
}

func TestNew(t *testing.T) {
	h := standingtest.NewMem().Harness()
	for _, c := range []standing.Config{
		{Operators: h.Operators, Wait: 24 * time.Hour},
		{Store: h.Store, Wait: 24 * time.Hour},
		{Store: h.Store, Operators: h.Operators},
	} {
		if _, err := standing.New(c); err == nil {
			t.Errorf("New(%+v) is fine", c)
		}
	}
}

// leavers is a product with n people whose accounts are due.
func leavers(t *testing.T, n int) (standingtest.Harness, standing.Config, []standingtest.Person) {
	h := standingtest.NewMem().Harness()
	c := standing.Config{Store: h.Store, Operators: h.Operators, Wait: 24 * time.Hour}
	svc, err := standing.New(c)
	if err != nil {
		t.Fatal(err)
	}
	people := make([]standingtest.Person, n)
	for i := range people {
		if people[i], err = h.NewPerson(t.Context(), false); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Delete(t.Context(), people[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	c.Now = func() time.Time { return time.Now().Add(48 * time.Hour) }
	return h, c, people
}

func eraseDue(t *testing.T, c standing.Config, budget time.Duration) standing.Run {
	t.Helper()
	svc, err := standing.New(c)
	if err != nil {
		t.Fatal(err)
	}
	run, err := svc.EraseDue(t.Context(), budget)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func TestEraseDueInParts(t *testing.T) {
	_, c, _ := leavers(t, 52)
	// Out of time from the start, a run still does one: a slow account never stops the job for good.
	if run := eraseDue(t, c, 0); run.Erased != 1 || !run.More {
		t.Errorf("no time: %+v", run)
	}
	if run := eraseDue(t, c, time.Minute); run.Erased != 50 || !run.More {
		t.Errorf("first full run: %+v", run)
	}
	if run := eraseDue(t, c, time.Minute); run.Erased != 1 || run.More {
		t.Errorf("last run: %+v", run)
	}
}

// Files that Config cannot delete keep the account, and do not stop the others.
func TestEraseDueWithoutDeleteFiles(t *testing.T) {
	h, c, people := leavers(t, 2)
	if err := h.AddFile(t.Context(), people[0].ID, ""); err != nil {
		t.Fatal(err)
	}
	run := eraseDue(t, c, time.Minute)
	if run.Erased != 1 || len(run.Failed) != 1 || run.Failed[0].ID != people[0].ID || run.Failed[0].Due.IsZero() {
		t.Errorf("%+v", run)
	}
}

// broken is a database that is down.
type broken struct{}

var errDown = errors.New("down")

func (broken) Tx(context.Context, func(standing.Tx) error) error { return errDown }
func (broken) Due(context.Context, time.Time, int) ([]standing.Person, error) {
	return nil, errDown
}
func (broken) Tried(context.Context, string, time.Time) error { return errDown }

func TestStoreDown(t *testing.T) {
	h := standingtest.NewMem().Harness()
	op, err := h.NewPerson(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := standing.New(standing.Config{Store: broken{}, Operators: h.Operators, Wait: 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	at, deleteErr := svc.Delete(t.Context(), "p")
	if !at.IsZero() {
		t.Errorf("a date beside an error: %v", at)
	}
	_, planErr := svc.Plan(t.Context(), "p")
	_, runErr := svc.EraseDue(t.Context(), time.Minute)
	for _, err := range []error{deleteErr, planErr, runErr, svc.Keep(t.Context(), "p"), svc.Block(t.Context(), op.ID, "p", "x")} {
		if !errors.Is(err, errDown) {
			t.Errorf("%v, want %v", err, errDown)
		}
	}
}
