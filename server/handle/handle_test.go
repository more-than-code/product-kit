package handle_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/handle"
	"github.com/more-than-code/product-kit/server/handle/handletest"
)

// env is a Service over a MemStore and a stand-in for GitHub.
type env struct {
	*handle.Service
	t        *testing.T
	orgs     *handletest.MemStore
	accounts []string // the logins GitHub knows
	down     error
	asked    int
}

func setup(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, orgs: &handletest.MemStore{}}
	svc, err := handle.New(handle.Config{Store: e.orgs, Reserved: []string{"our-word"},
		GitHub: func(_ context.Context, name string) (bool, error) {
			e.asked++
			return slices.Contains(e.accounts, name), e.down
		}})
	if err != nil {
		t.Fatal(err)
	}
	e.Service = svc
	return e
}

func (e *env) org(person, name string) string {
	e.t.Helper()
	id, err := e.orgs.NewOrg(e.t.Context(), person, name)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"a": "a", "7": "7", " Acme-Labs ": "acme-labs", "a-b-c": "a-b-c", strings.Repeat("a", 39): strings.Repeat("a", 39),
	} {
		if got, err := handle.Clean(in); err != nil || got != want {
			t.Errorf("Clean(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", " ", "two words", "-acme", "acme-", "a--b", "under_score", "a.b", "äcme", "a/b", "a\nb", "-", strings.Repeat("a", 40)} {
		if got, err := handle.Clean(in); !errors.Is(err, handle.ErrInvalid) || got != "" {
			t.Errorf("Clean(%q) = %q, %v, want ErrInvalid", in, got, err)
		}
	}
}

func TestReserved(t *testing.T) {
	for _, name := range []string{"official", "more-than-code", "skills", "default", "skill-forge", "skillforge-labs", "sk1ll-f0rge",
		"ski11-forg3", "skf", "skf-tools", "5kf-tools", "s-k-f", "skfcl0ud", "skf-cloud"} {
		if !handle.Reserved(name) {
			t.Errorf("%q is not reserved", name)
		}
	}
	for _, name := range []string{"skillful", "skftools", "my-skill-forge", "a", "7", "officials"} {
		if handle.Reserved(name) {
			t.Errorf("%q is reserved", name)
		}
	}
}

func TestCheckNewOrganization(t *testing.T) {
	e := setup(t)
	e.accounts = []string{"alice", "gitname", "skills"}
	e.org("bob", "bobs")
	if err := e.Hold(t.Context(), "GitOwner"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name     string
		login    string
		operator bool
		want     error
	}{
		{name: "Free-Name"},
		{name: "a b", want: handle.ErrInvalid},
		{name: "official", want: handle.ErrUnavailable},
		{name: "our-word", want: handle.ErrUnavailable},
		{name: "bobs", want: handle.ErrUnavailable},
		{name: "gitowner", want: handle.ErrUnavailable},
		{name: "gitname", want: handle.ErrOnGitHub},
		{name: "gitname", login: "alice", want: handle.ErrOnGitHub},
		{name: "alice", login: "Alice"},
		// A proved login opens neither a reserved name nor a held one.
		{name: "skills", login: "skills", want: handle.ErrUnavailable},
		{name: "gitowner", login: "gitowner", want: handle.ErrUnavailable},
		// An operator is past the reserved names and GitHub, never past a held name.
		{name: "official", operator: true},
		{name: "our-word", operator: true},
		{name: "gitname", operator: true},
		{name: "bobs", operator: true, want: handle.ErrUnavailable},
	} {
		got, err := e.Check(t.Context(), handle.Ask{PersonID: "p", Name: c.name, GitHubLogin: c.login, Operator: c.operator})
		wantName := ""
		if c.want == nil {
			wantName = strings.ToLower(c.name)
		}
		if !errors.Is(err, c.want) || got != wantName {
			t.Errorf("Check(%+v) = %q, %v", c, got, err)
		}
	}
}

// GitHub is asked only for a name the person could still get, and no name is given unchecked.
func TestGitHubDown(t *testing.T) {
	e := setup(t)
	org := e.org("p", "first")
	e.down = errors.New("rate limited")
	for _, name := range []string{"official", "a b"} {
		if _, err := e.Check(t.Context(), handle.Ask{PersonID: "p", Name: name}); err == nil {
			t.Errorf("%q was given", name)
		}
	}
	if _, err := e.Rename(t.Context(), handle.Ask{PersonID: "stranger", OrgID: org, Name: "free"}); !errors.Is(err, handle.ErrNotOwner) {
		t.Errorf("a stranger's rename = %v", err)
	}
	if e.asked != 0 {
		t.Errorf("GitHub was asked %d times about names nobody could get", e.asked)
	}
	_, err := e.Rename(t.Context(), handle.Ask{PersonID: "p", OrgID: org, Name: "free"})
	if !errors.Is(err, handle.ErrUnchecked) || !errors.Is(err, e.down) {
		t.Errorf("Rename with GitHub down = %v, want ErrUnchecked with the reason", err)
	}
	if state, err := e.orgs.Look(t.Context(), "p", "", "free"); err != nil || state != handle.Free {
		t.Errorf("the unchecked name = %v, %v, want Free", state, err)
	}
	e.down = nil
	if _, err := e.Rename(t.Context(), handle.Ask{PersonID: "p", OrgID: org, Name: "free"}); err != nil {
		t.Errorf("Rename once GitHub answers = %v", err)
	}
}

func TestRename(t *testing.T) {
	e := setup(t)
	org := e.org("p", "first")
	ask := func(name string) handle.Ask { return handle.Ask{PersonID: "p", OrgID: org, Name: name} }
	if got, err := e.Rename(t.Context(), ask(" Second ")); err != nil || got != "second" {
		t.Fatalf("Rename = %q, %v", got, err)
	}
	var soon *handle.TooSoon
	if _, err := e.Rename(t.Context(), ask("third")); !errors.As(err, &soon) {
		t.Errorf("a second rename = %v, want *TooSoon", err)
	}
	// Back to its own old name: allowed though it is a GitHub account and GitHub is down.
	if err := e.orgs.Age(t.Context(), org, handle.RenameInterval+time.Hour); err != nil {
		t.Fatal(err)
	}
	e.accounts, e.down, e.asked = []string{"first"}, errors.New("down"), 0
	if got, err := e.Rename(t.Context(), ask("first")); err != nil || got != "first" || e.asked != 0 {
		t.Errorf("back to the old name = %q, %v, asked GitHub %d times", got, err, e.asked)
	}
	if _, err := e.Rename(t.Context(), handle.Ask{PersonID: "p", Name: "x"}); err == nil {
		t.Error("Rename without an organization passed")
	}
}

// A reserved name an operator once gave stays the organization's own after a rename.
func TestOwnReservedName(t *testing.T) {
	e := setup(t)
	org := e.org("p", "official")
	if _, err := e.Rename(t.Context(), handle.Ask{PersonID: "p", OrgID: org, Name: "plain"}); err != nil {
		t.Fatal(err)
	}
	if err := e.orgs.Age(t.Context(), org, handle.RenameInterval+time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Rename(t.Context(), handle.Ask{PersonID: "p", OrgID: org, Name: "official"}); err != nil {
		t.Errorf("back to its reserved name = %v", err)
	}
}

func TestHoldRefusesNoName(t *testing.T) {
	if err := setup(t).Hold(t.Context(), "not a name"); !errors.Is(err, handle.ErrInvalid) {
		t.Errorf("Hold = %v, want ErrInvalid", err)
	}
}

func TestNew(t *testing.T) {
	store := &handletest.MemStore{}
	gitHub := func(context.Context, string) (bool, error) { return true, nil }
	for what, c := range map[string]handle.Config{
		"no store":             {SkipGitHub: true},
		"no choice on GitHub":  {Store: store},
		"both GitHub choices":  {Store: store, GitHub: gitHub, SkipGitHub: true},
		"reserved in capitals": {Store: store, GitHub: gitHub, Reserved: []string{"Word"}},
		"reserved not a name":  {Store: store, GitHub: gitHub, Reserved: []string{"a_b"}},
	} {
		if _, err := handle.New(c); err == nil {
			t.Errorf("%s: New passed", what)
		}
	}
	svc, err := handle.New(handle.Config{Store: store, SkipGitHub: true})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Check(t.Context(), handle.Ask{PersonID: "p", Name: "octocat"}); err != nil || got != "octocat" {
		t.Errorf("Check without GitHub = %q, %v", got, err)
	}
}

func TestStatus(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{handle.ErrInvalid, http.StatusBadRequest, "invalid_input"},
		{handle.ErrUnavailable, http.StatusConflict, "name_unavailable"},
		{handle.ErrOnGitHub, http.StatusConflict, "name_on_github"},
		{fmt.Errorf("%w: %w", handle.ErrUnchecked, errors.New("x")), http.StatusServiceUnavailable, "unavailable"},
		{handle.ErrNotOwner, http.StatusForbidden, "forbidden"},
		{&handle.TooSoon{}, http.StatusConflict, "rename_too_soon"},
	} {
		if status, code, ok := handle.Status(c.err); !ok || status != c.status || code != c.code {
			t.Errorf("Status(%v) = %d %q %v", c.err, status, code, ok)
		}
	}
	if _, _, ok := handle.Status(errors.New("database down")); ok {
		t.Error("Status knows an error that is not a refusal")
	}
}
