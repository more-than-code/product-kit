package org_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/more-than-code/product-kit/server/handle"
	"github.com/more-than-code/product-kit/server/org"
	"github.com/more-than-code/product-kit/server/org/orgtest"
	"github.com/more-than-code/product-kit/server/role"
)

func service(t *testing.T, m *orgtest.MemStore, store org.Store) *org.Service {
	t.Helper()
	names, err := handle.New(handle.Config{Store: &m.Names, SkipGitHub: true})
	if err != nil {
		t.Fatal(err)
	}
	s, err := org.New(store, names)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func look(t *testing.T, m *orgtest.MemStore, person, orgID, name string, want handle.State) {
	t.Helper()
	if got, err := m.Names.Look(t.Context(), person, orgID, name); err != nil || got != want {
		t.Errorf("name %q = %v, %v, want %v", name, got, err, want)
	}
}

func TestNew(t *testing.T) {
	if _, err := org.New(nil, nil); err == nil {
		t.Error("New without a store = nil error")
	}
}

func TestSignUp(t *testing.T) {
	m := &orgtest.MemStore{}
	s, ctx := service(t, m, m), t.Context()
	id, err := s.SignUp(ctx, "ann", "Ann-Lee")
	if err != nil {
		t.Fatal(err)
	}
	look(t, m, "ann", id, "ann-lee", handle.Own)
	if again, err := s.SignUp(ctx, "ann", "Ann-Lee"); err != nil || again != id {
		t.Errorf("the next sign-in = %q, %v, want %q", again, err, id)
	}
	// Taken, reserved, no login at all: an account without a name.
	for person, login := range map[string]string{"bob": "ann-lee", "cy": "admin", "di": ""} {
		id, err := s.SignUp(ctx, person, login)
		if err != nil {
			t.Errorf("SignUp with %q: %v", login, err)
			continue
		}
		if err := m.Names.Rename(ctx, person, id, person+"-picked"); err != nil {
			t.Errorf("the first name after %q: %v", login, err)
		}
	}
}

// racing takes the name between Check and the store's step, or fails.
type racing struct {
	*orgtest.MemStore
	err error
}

func (r racing) Account(ctx context.Context, personID, name string) (string, error) {
	if name != "" {
		return "", r.err
	}
	return r.MemStore.Account(ctx, personID, name)
}

func TestSignUpRace(t *testing.T) {
	m := &orgtest.MemStore{}
	if id, err := service(t, m, racing{m, handle.ErrUnavailable}).SignUp(t.Context(), "ann", "ann"); err != nil || id == "" {
		t.Errorf("a name taken meanwhile = %q, %v, want an account", id, err)
	}
	down := errors.New("database down")
	if _, err := service(t, m, racing{m, down}).SignUp(t.Context(), "bob", "bob"); !errors.Is(err, down) {
		t.Errorf("a store failure = %v, want it returned", err)
	}
}

type brokenNames struct{ handle.Store }

func (brokenNames) Look(context.Context, string, string, string) (handle.State, error) {
	return handle.Held, errors.New("database down")
}

func TestSignUpNamesFail(t *testing.T) {
	m := &orgtest.MemStore{}
	names, err := handle.New(handle.Config{Store: brokenNames{&m.Names}, SkipGitHub: true})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := org.New(m, names)
	if _, err := s.SignUp(t.Context(), "ann", "ann"); err == nil {
		t.Error("a failed name lookup made a nameless account, want the error")
	}
}

func TestCreate(t *testing.T) {
	m := &orgtest.MemStore{}
	s, ctx := service(t, m, m), t.Context()
	id, name, err := s.Create(ctx, handle.Ask{PersonID: "ann", Name: "Acme"})
	if err != nil || name != "acme" {
		t.Fatalf("Create = %q, %v", name, err)
	}
	look(t, m, "ann", id, "acme", handle.Own)
	for name, want := range map[string]error{"acme": handle.ErrUnavailable, "a--b": handle.ErrInvalid, "admin": handle.ErrUnavailable} {
		if _, _, err := s.Create(ctx, handle.Ask{PersonID: "bob", Name: name}); !errors.Is(err, want) {
			t.Errorf("Create %q = %v, want %v", name, err, want)
		}
	}
	if _, _, err := s.Create(ctx, handle.Ask{PersonID: "ann", OrgID: id, Name: "other"}); err == nil {
		t.Error("Create with an organization id = nil error")
	}
	if err := s.SetRole(ctx, "ann", id, "ann", "boss"); !errors.Is(err, org.ErrInvalidRole) {
		t.Errorf("SetRole boss = %v", err)
	}
	if err := s.SetRole(ctx, "ann", id, "ann", role.Member); !errors.Is(err, org.ErrLastOwner) {
		t.Errorf("SetRole = %v", err)
	}
	if err := s.Remove(ctx, "ann", id, "ann"); !errors.Is(err, org.ErrLastOwner) {
		t.Errorf("Remove = %v", err)
	}
}

// A role of the product's own ranks below a member.
func TestProductRole(t *testing.T) {
	f := func(actor, target string) org.Facts {
		return org.Facts{ActorID: "a", TargetID: "t", ActorRole: actor, TargetRole: target, Owners: 1}
	}
	if err := f(role.Admin, "project").Remove(); err != nil {
		t.Errorf("an admin removes a project person = %v", err)
	}
	if err := f("project", role.Member).Remove(); !errors.Is(err, org.ErrForbidden) {
		t.Errorf("a project person removes a member = %v", err)
	}
	leave := f("project", "project")
	leave.TargetID = "a"
	if err := leave.Remove(); err != nil {
		t.Errorf("a project person leaves = %v", err)
	}
	if err := f(role.Owner, "project").SetRole(role.Admin); !errors.Is(err, org.ErrNotMember) {
		t.Errorf("SetRole for a project person = %v", err)
	}
}

func TestStatus(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{org.ErrLimit, http.StatusConflict, "org_limit"},
		{org.ErrForbidden, http.StatusForbidden, "forbidden"},
		{org.ErrNotMember, http.StatusNotFound, "not_found"},
		{org.ErrInvalidRole, http.StatusBadRequest, "invalid_input"},
		{org.ErrLastOwner, http.StatusConflict, "last_owner"},
		{org.ErrPersonal, http.StatusConflict, "personal_org"},
		{org.ErrNotAccount, http.StatusConflict, "not_personal_org"},
		{handle.ErrUnavailable, http.StatusConflict, "name_unavailable"},
	} {
		status, code, ok := org.Status(fmt.Errorf("wrapped: %w", c.err))
		if status != c.status || code != c.code || !ok {
			t.Errorf("Status(%v) = %d, %q, %v", c.err, status, code, ok)
		}
	}
	if _, _, ok := org.Status(errors.New("other")); ok {
		t.Error("Status(other) ok")
	}
}
