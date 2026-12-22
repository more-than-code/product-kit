package org_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/role"
)

// stepStore records the steps a move takes and fails at one of them.
type stepStore struct {
	facts    org.MoveFacts
	blockers map[string]int
	warnings []org.Warning
	failAt   string
	steps    []string
}

var errStep = errors.New("step failed")

func (s *stepStore) step(name string) error {
	s.steps = append(s.steps, name)
	if name == s.failAt {
		return errStep
	}
	return nil
}
func (s *stepStore) MoveTx(_ context.Context, f func(org.MoveTx) error) error { return f(s) }
func (s *stepStore) Lock(context.Context, org.Move) (org.MoveFacts, error) {
	return s.facts, s.step("lock")
}
func (s *stepStore) Blockers(context.Context, org.Move) (org.Blockers, error) {
	return org.Blockers{Counts: s.blockers}, s.step("blockers")
}
func (s *stepStore) Leaving(context.Context, org.Move) (org.Leaving, error) {
	return org.Leaving{People: 2, Invites: 1}, s.step("leaving")
}
func (s *stepStore) Rewrite(context.Context, org.Move) ([]org.Warning, error) {
	return s.warnings, s.step("rewrite")
}
func (s *stepStore) Audit(_ context.Context, _ org.Move, orgID string) error {
	return s.step("audit " + orgID)
}

var (
	owner = org.MoveFacts{FromRole: role.Owner, ToRole: role.Owner, InFrom: true}
	aToB  = org.Move{PersonID: "p", ProjectID: "x", FromOrgID: "a", ToOrgID: "b"}
)

func TestMoveStepsFail(t *testing.T) {
	if _, err := org.NewMover(nil); err == nil {
		t.Error("NewMover(nil) = nil error")
	}
	all := []string{"lock", "blockers", "leaving", "rewrite", "audit a", "audit b"}
	for i, at := range all {
		s := &stepStore{facts: owner, failAt: at}
		v, _ := org.NewMover(s)
		if got, err := v.Move(t.Context(), aToB); !errors.Is(err, errStep) || got.People != 0 || len(s.steps) != i+1 {
			t.Errorf("failing at %s: %+v, %v after %v", at, got, err, s.steps)
		}
	}
	// No refusal gets as far as a write.
	for _, s := range []*stepStore{{}, {facts: owner, blockers: map[string]int{"jobs": 1}}} {
		v, _ := org.NewMover(s)
		if _, err := v.Move(t.Context(), aToB); err == nil || len(s.steps) > 3 {
			t.Errorf("Move = %v after %v", err, s.steps)
		}
	}
}

func TestMoveAnswers(t *testing.T) {
	asJSON := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	s := &stepStore{facts: owner, blockers: map[string]int{"jobs": 0}}
	v, _ := org.NewMover(s)
	p, err := v.Preview(t.Context(), aToB)
	if got, want := asJSON(p), `{"people":2,"invites":1,"blockers":{},"name_taken":false}`; err != nil || got != want {
		t.Errorf("Preview = %s, %v, want %s", got, err, want)
	}
	done, err := v.Move(t.Context(), aToB)
	if got, want := asJSON(done), `{"people":2,"invites":1,"warnings":[]}`; err != nil || got != want {
		t.Errorf("Move = %s, %v, want %s", got, err, want)
	}
	s.blockers = map[string]int{"jobs": 2, "tokens": 0}
	_, err = v.Move(t.Context(), aToB)
	var blocked *org.MoveBlocked
	if !errors.As(err, &blocked) {
		t.Fatalf("Move = %v, want it blocked", err)
	}
	if got, want := asJSON(blocked.Fields()), `{"blockers":{"jobs":2},"name_taken":false}`; got != want {
		t.Errorf("Fields = %s, want %s", got, want)
	}
	for err, want := range map[error]string{err: "project_move_blocked", org.ErrProjectChanged: "project_changed"} {
		if status, code, ok := org.Status(err); status != http.StatusConflict || code != want || !ok {
			t.Errorf("Status(%v) = %d, %q, %v", err, status, code, ok)
		}
	}
	if status, code, _ := org.Status(org.ErrSameOrg); status != http.StatusBadRequest || code != "project_same_org" {
		t.Errorf("Status(ErrSameOrg) = %d, %q", status, code)
	}
}
