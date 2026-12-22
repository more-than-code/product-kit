package connecttest

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	"github.com/more-than-code/product-kit/server/oauth/authserver"
	"github.com/more-than-code/product-kit/server/oauth/authserver/authservertest"
	"github.com/more-than-code/product-kit/server/oauth/redirect"
	"github.com/more-than-code/product-kit/server/token"
)

// What a Service protects and answers: use them in connect.Config.
const (
	ResourcePath = "/api/intake"
	Scope        = "intake:write"
	// OptionalScope is granted only when it is asked for and passed to Approve.
	OptionalScope = "intake:check"
	// ProjectField is the extra field of the token answer; its value is the
	// project given to Approve.
	ProjectField = "project_name"
)

// Service stands in for the other service (Defect Drainer) on a loopback
// address: the kit's authserver in single-token mode, over an in-memory
// store, with Approve and Deny in place of its approval page.
type Service struct {
	// URL is the issuer.
	URL string

	as    *authserver.Server[string]
	store *authservertest.MemStore[string]
}

// NewService starts a Service and stops it when the test ends.
func NewService(t testing.TB) *Service {
	t.Helper()
	mux := http.NewServeMux()
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	s := &Service{URL: ts.URL, store: authservertest.NewMemStore[string]()}
	s.store.Extra = func(project string) map[string]string { return map[string]string{ProjectField: project} }
	as, err := authserver.New(authserver.Config[string]{
		Issuer: ts.URL, ConsoleOrigin: ts.URL, ResourceName: "Test service", BaseScope: Scope, OptionalScopes: []string{OptionalScope},
		AccessPrefix: "test_ing_", CodePrefix: "test_ingc_", Store: s.store,
		Redirect: redirect.AnyHTTPS, ResourcePath: ResourcePath, SingleToken: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.as = as
	mux.HandleFunc("GET "+authserver.PathAuthServerMetadata, as.AuthServerMetadata)
	mux.HandleFunc("GET "+authserver.PathAuthorize, as.Authorize)
	mux.HandleFunc("POST "+authserver.PathRegister, as.Register)
	mux.HandleFunc("POST "+authserver.PathToken, as.Token)
	mux.HandleFunc("POST "+authserver.PathRevoke, as.Revoke)
	return s
}

// Approve plays the browser and an admin who approves project, and ticks the
// optional scopes given (which must have been asked for): it opens the
// address connect.Service.Start returned and gives the address the service
// sends the browser back to, with the code and state in its query.
func (s *Service) Approve(t testing.TB, authorizeURL, project string, optional ...string) *url.URL {
	t.Helper()
	req := s.open(t, authorizeURL)
	for _, o := range optional {
		if !slices.Contains(req.Scopes, o) {
			t.Fatalf("approve: %s was not asked for", o)
		}
	}
	to, err := s.as.Approve(context.Background(), req, "usr_admin", optional, project)
	if err != nil {
		t.Fatal(err)
	}
	return mustParse(t, to)
}

// Deny is Approve with the admin refusing.
func (s *Service) Deny(t testing.TB, authorizeURL string) *url.URL {
	t.Helper()
	return mustParse(t, s.as.ErrorRedirect(s.open(t, authorizeURL), "access_denied", ""))
}

// open requests the authorize address as a browser does, and reads the
// request back from the approval page's address.
func (s *Service) open(t testing.TB, authorizeURL string) *authserver.AuthRequest {
	t.Helper()
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Get(authorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	to, err := res.Location()
	if err != nil || res.StatusCode != http.StatusFound || to.Path != authserver.ConsentPath {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 1000))
		t.Fatalf("authorize: status %d, %s", res.StatusCode, b)
	}
	req, err := s.as.ParseAuthorize(context.Background(), to.Query())
	if err != nil {
		t.Fatal(err)
	}
	return req
}

// Live reports whether the service still takes this token.
func (s *Service) Live(plain string) bool {
	h, ok := s.as.AccessHash(plain)
	if !ok {
		return false
	}
	_, live := s.store.Lookup(h)
	return live
}

// Revoke ends a token from the service's side, as its admin would.
func (s *Service) Revoke(plain string) error {
	res, err := s.store.RevokeToken(context.Background(), token.Hash(plain), "")
	if err == nil && res.Outcome != authserver.OK {
		err = errors.New("connecttest: no such token")
	}
	return err
}

func mustParse(t testing.TB, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
