package handle_test

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/handle"
	"github.com/more-than-code/product-kit/server/handle/handletest"
)

func verifier(t *testing.T, s handle.VerifyStore) *handle.Verifier {
	t.Helper()
	v, err := handle.NewVerifier(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func gitHub(org, name string) handle.Claim {
	return handle.Claim{OrgID: org, Name: name, GitHubAccount: name, Operator: true,
		Proof: handle.Proof{Kind: handle.KindGitHub, Evidence: "6154722"}}
}

func TestNewVerifierNeedsAStore(t *testing.T) {
	if _, err := handle.NewVerifier(nil); err == nil {
		t.Error("made without a store")
	}
}

func TestClaim(t *testing.T) {
	e := setup(t)
	v := verifier(t, e.orgs)
	mine, theirs := e.org("ann", "acme"), e.org("bob", "contoso")
	for _, c := range []struct {
		name     string
		change   func(*handle.Claim)
		verify   error // nil: it goes through
		takeover error
	}{
		{"good", func(*handle.Claim) {}, nil, nil},
		{"GitHub's own spelling", func(c *handle.Claim) { c.GitHubAccount = strings.ToUpper(c.Name) }, nil, nil},
		{"another account", func(c *handle.Claim) { c.GitHubAccount = "acme-inc" }, handle.ErrNotProved, handle.ErrNotProved},
		{"no account", func(c *handle.Claim) { c.GitHubAccount = "" }, handle.ErrNotProved, handle.ErrNotProved},
		{"not a name", func(c *handle.Claim) { c.Name = "a--b" }, handle.ErrInvalid, handle.ErrInvalid},
		{"GitHub proof without an operator", func(c *handle.Claim) { c.Operator = false }, nil, handle.ErrNotOperator},
		{"by hand", func(c *handle.Claim) { c.Proof.Kind, c.GitHubAccount = handle.KindOperator, "" }, nil, nil},
		{"by hand without an operator", func(c *handle.Claim) { c.Proof.Kind, c.Operator = handle.KindOperator, false },
			handle.ErrNotOperator, handle.ErrNotOperator},
	} {
		t.Run(c.name, func(t *testing.T) {
			own := gitHub(mine, "acme")
			c.change(&own)
			if err := v.Verify(t.Context(), own); !errors.Is(err, c.verify) {
				t.Errorf("Verify = %v, want %v", err, c.verify)
			}
			other := gitHub(mine, "contoso")
			c.change(&other)
			n, err := v.StartTakeover(t.Context(), other)
			if !errors.Is(err, c.takeover) {
				t.Errorf("StartTakeover = %v, want %v", err, c.takeover)
			}
			if err == nil {
				if n.HolderOrgID != theirs {
					t.Errorf("Notice = %+v, want holder %q", n, theirs)
				}
				if err := v.CancelTakeover(t.Context(), "Contoso"); err != nil {
					t.Error(err)
				}
			}
		})
	}
	for _, change := range []func(*handle.Claim){
		func(c *handle.Claim) { c.OrgID = "" },
		func(c *handle.Claim) { c.Proof.Evidence = " " },
		func(c *handle.Claim) { c.Proof.Kind = "domain" },
	} {
		claim := gitHub(mine, "acme")
		change(&claim)
		err := v.Verify(t.Context(), claim)
		if _, _, ok := handle.Status(err); err == nil || ok {
			t.Errorf("Verify(%+v) = %v, want the server's own fault", claim, err)
		}
	}
}

func TestUnverify(t *testing.T) {
	e := setup(t)
	v := verifier(t, e.orgs)
	mine, other := e.org("ann", "acme"), e.org("bob", "")
	if err := v.Verify(t.Context(), gitHub(mine, "ACME")); err != nil {
		t.Fatal(err)
	}
	if _, err := v.StartTakeover(t.Context(), gitHub(other, "acme")); !errors.Is(err, handle.ErrVerified) {
		t.Errorf("StartTakeover of a verified name = %v, want ErrVerified", err)
	}
	if err := v.Unverify(t.Context(), "Acme"); err != nil {
		t.Fatal(err)
	}
	if name, p, _ := e.orgs.Current(t.Context(), mine); name != "acme" || p != (handle.Proof{}) {
		t.Errorf("Current = %q, %+v, want acme with no proof", name, p)
	}
}

// crowded refuses the first names it is offered.
type crowded struct {
	*handletest.MemStore
	taken   int
	offered []string
}

func (c *crowded) FinishTakeover(ctx context.Context, name, newName string) (handle.Taken, error) {
	c.offered = append(c.offered, newName)
	if len(c.offered) <= c.taken {
		return handle.Taken{}, handle.ErrUnavailable
	}
	return c.MemStore.FinishTakeover(ctx, name, newName)
}

func TestFinishTakeover(t *testing.T) {
	long := strings.Repeat("a", 33) + "-" + strings.Repeat("b", 5) // cut right after the hyphen
	for name, form := range map[string]string{"microsoft": `^microsoft-[^aeiou015-]{4}$`, long: `^a{33}-[^aeiou015-]{4}$`} {
		e := setup(t)
		store := &crowded{MemStore: e.orgs, taken: 2}
		v := verifier(t, store)
		holder, org := e.org("ann", name), e.org("bob", "")
		if _, err := v.StartTakeover(t.Context(), gitHub(org, name)); err != nil {
			t.Fatal(err)
		}
		if _, err := v.FinishTakeover(t.Context(), name); !errors.As(err, new(*handle.NotDue)) {
			t.Errorf("within the notice = %v, want *NotDue", err)
		}
		store.offered = nil
		if err := e.orgs.AgeNotice(t.Context(), name, handle.NoticePeriod); err != nil {
			t.Fatal(err)
		}
		got, err := v.FinishTakeover(t.Context(), name)
		if err != nil || got.HolderOrgID != holder || got.OrgID != org || len(store.offered) != 3 {
			t.Fatalf("FinishTakeover = %+v, %v after %q", got, err, store.offered)
		}
		clean, err := handle.Clean(got.NewName)
		if err != nil || clean != got.NewName || !regexp.MustCompile(form).MatchString(got.NewName) {
			t.Errorf("new name %q, want %s", got.NewName, form)
		}
		if store.offered[0] == store.offered[1] {
			t.Errorf("offered %q twice", store.offered[0])
		}
	}

	e := setup(t)
	v := verifier(t, &crowded{MemStore: e.orgs, taken: 100})
	if _, err := v.FinishTakeover(t.Context(), "acme"); err == nil || errors.Is(err, handle.ErrUnavailable) {
		t.Errorf("with every new name taken = %v, want the server's own fault", err)
	}
}

func TestVerifierStatus(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{handle.ErrVerified, http.StatusConflict, "name_verified"},
		{handle.ErrNotProved, http.StatusConflict, "name_not_proved"},
		{handle.ErrNotOperator, http.StatusForbidden, "forbidden"},
		{handle.ErrNoOrg, http.StatusNotFound, "not_found"},
		{handle.ErrNoTakeover, http.StatusNotFound, "not_found"},
		{handle.ErrNotOwn, http.StatusConflict, "name_not_own"},
		{handle.ErrNotTaken, http.StatusConflict, "name_not_taken"},
		{handle.ErrTakeoverPending, http.StatusConflict, "takeover_pending"},
		{&handle.NotDue{Due: time.Now()}, http.StatusConflict, "takeover_not_due"},
	} {
		if status, code, ok := handle.Status(c.err); !ok || status != c.status || code != c.code {
			t.Errorf("Status(%v) = %d, %q, %v", c.err, status, code, ok)
		}
	}
}
