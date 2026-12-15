package authserver_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/oauth/authserver"
	"github.com/more-than-code/product-kit/server/oauth/authserver/authservertest"
	"github.com/more-than-code/product-kit/server/oauth/redirect"
)

const (
	issuer   = "https://mcp.example.test"
	console  = "https://app.example.test"
	verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	cbURI    = "http://127.0.0.1:33418/callback"
)

var challenge = func() string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}()

type env struct {
	s      *authserver.Server[string]
	m      *authservertest.MemStore[string]
	mu     sync.Mutex
	events []authserver.Event
	access map[string]bool // user/org
}

func config(m authserver.Store[string]) authserver.Config[string] {
	return authserver.Config[string]{
		Issuer: issuer, ConsoleOrigin: console, ResourceName: "Example",
		BaseScope: "a:read", OptionalScopes: []string{"a:report", "a:work"},
		AccessPrefix: "ex_mat_", RefreshPrefix: "ex_mrt_", CodePrefix: "ex_mac_",
		Store: m,
	}
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{m: authservertest.NewMemStore[string](), access: map[string]bool{"usr_1/org_1": true}}
	e.m.Access = func(u, org string) bool { e.mu.Lock(); defer e.mu.Unlock(); return e.access[u+"/"+org] }
	// The store is wrapped so it is not a Revoker: the zero-value
	// configuration, as DD and SKF run it (options_test.go covers Revoker).
	c := config(storeOnly{e.m})
	c.Event = func(_ *http.Request, ev authserver.Event) {
		e.mu.Lock()
		e.events = append(e.events, ev)
		e.mu.Unlock()
	}
	s, err := authserver.New(c)
	if err != nil {
		t.Fatal(err)
	}
	e.s = s
	return e
}

// storeOnly hides MemStore's RevokeToken.
type storeOnly struct{ authserver.Store[string] }

func (e *env) kinds() []authserver.EventKind {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []authserver.EventKind
	for _, ev := range e.events {
		out = append(out, ev.Kind)
	}
	return out
}

func do(h http.HandlerFunc, method, target string, body string, ctype string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q: %v", w.Body.String(), err)
	}
	return m
}

func wantOAuthError(t *testing.T, w *httptest.ResponseRecorder, status int, code, desc string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, want %d; body %s", w.Code, status, w.Body.String())
	}
	m := decode(t, w)
	if m["error"] != code || (desc != "" && m["error_description"] != desc) {
		t.Fatalf("body = %v, want error %q %q", m, code, desc)
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("headers = %v", w.Header())
	}
}

func (e *env) register(t *testing.T) string {
	t.Helper()
	w := do(e.s.Register, "POST", "/oauth/register", `{"redirect_uris":["`+cbURI+`"],"client_name":"Test"}`, "application/json")
	if w.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", w.Code, w.Body.String())
	}
	return decode(t, w)["client_id"].(string)
}

func authQuery(clientID string) url.Values {
	return url.Values{
		"client_id": {clientID}, "redirect_uri": {cbURI}, "state": {"st"}, "response_type": {"code"},
		"code_challenge_method": {"S256"}, "code_challenge": {challenge}, "resource": {issuer + "/mcp"},
		"scope": {"a:read a:work"},
	}
}

// approve returns a code for usr_1 reaching org_1 with a:work ticked.
func (e *env) approve(t *testing.T, clientID string) string {
	t.Helper()
	req, err := e.s.ParseAuthorize(context.Background(), authQuery(clientID))
	if err != nil {
		t.Fatal(err)
	}
	to, err := e.s.Approve(context.Background(), req, "usr_1", []string{"a:work"}, "org_1")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(to)
	return u.Query().Get("code")
}

func (e *env) token(form url.Values) *httptest.ResponseRecorder {
	return do(e.s.Token, "POST", "/oauth/token", form.Encode(), "application/x-www-form-urlencoded")
}

func exchangeForm(clientID, code string) url.Values {
	return url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"redirect_uri": {cbURI}, "code_verifier": {verifier}, "resource": {issuer + "/mcp"}}
}

func refreshForm(clientID, refresh string) url.Values {
	return url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {refresh}}
}

func (e *env) live(t *testing.T, access string) bool {
	t.Helper()
	h, ok := e.s.AccessHash(access)
	if !ok {
		t.Fatalf("AccessHash(%q) refused", access)
	}
	_, live := e.m.Lookup(h)
	return live
}

func TestNewChecksConfig(t *testing.T) {
	m := authservertest.NewMemStore[string]()
	for name, mod := range map[string]func(*authserver.Config[string]){
		"no issuer":         func(c *authserver.Config[string]) { c.Issuer = "" },
		"trailing slash":    func(c *authserver.Config[string]) { c.Issuer += "/" },
		"no console":        func(c *authserver.Config[string]) { c.ConsoleOrigin = "" },
		"console slash":     func(c *authserver.Config[string]) { c.ConsoleOrigin += "/" },
		"no resource name":  func(c *authserver.Config[string]) { c.ResourceName = "" },
		"no base scope":     func(c *authserver.Config[string]) { c.BaseScope = "" },
		"scope with space":  func(c *authserver.Config[string]) { c.OptionalScopes = []string{"a b"} },
		"scope with quote":  func(c *authserver.Config[string]) { c.BaseScope = `a"` },
		"base listed again": func(c *authserver.Config[string]) { c.OptionalScopes = []string{"a:read"} },
		"no prefix":         func(c *authserver.Config[string]) { c.CodePrefix = "" },
		"same prefixes":     func(c *authserver.Config[string]) { c.RefreshPrefix = c.AccessPrefix },
		"no store":          func(c *authserver.Config[string]) { c.Store = nil },
	} {
		c := config(m)
		mod(&c)
		if _, err := authserver.New(c); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := authserver.New(config(m)); err != nil {
		t.Fatal(err)
	}
}

// The metadata documents and the 401 challenge are pinned to the byte: a
// change locks clients out of every product.
func TestMetadataAndChallengeText(t *testing.T) {
	e := newEnv(t)
	w := do(e.s.ProtectedResourceMetadata, "GET", "/.well-known/oauth-protected-resource/mcp", "", "")
	want := `{"authorization_servers":["https://mcp.example.test"],"bearer_methods_supported":["header"],"resource":"https://mcp.example.test/mcp","resource_name":"Example","scopes_supported":["a:read","a:report","a:work"]}` + "\n"
	if w.Code != 200 || w.Body.String() != want || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("resource metadata = %d %s", w.Code, w.Body.String())
	}
	w = do(e.s.AuthServerMetadata, "GET", "/.well-known/oauth-authorization-server", "", "")
	want = `{"authorization_endpoint":"https://mcp.example.test/oauth/authorize","authorization_response_iss_parameter_supported":true,"code_challenge_methods_supported":["S256"],"grant_types_supported":["authorization_code","refresh_token"],"issuer":"https://mcp.example.test","registration_endpoint":"https://mcp.example.test/oauth/register","response_types_supported":["code"],"scopes_supported":["a:read","a:report","a:work"],"token_endpoint":"https://mcp.example.test/oauth/token","token_endpoint_auth_methods_supported":["none"]}` + "\n"
	if w.Code != 200 || w.Body.String() != want {
		t.Errorf("auth server metadata = %d %s", w.Code, w.Body.String())
	}
	if e.s.Resource() != "https://mcp.example.test/mcp" || e.s.ResourceMetadataURL() != "https://mcp.example.test/.well-known/oauth-protected-resource/mcp" {
		t.Errorf("Resource %s, ResourceMetadataURL %s", e.s.Resource(), e.s.ResourceMetadataURL())
	}

	rec := httptest.NewRecorder()
	e.s.SetChallenge(rec, "")
	if got := rec.Header().Get("WWW-Authenticate"); got != `Bearer resource_metadata="https://mcp.example.test/.well-known/oauth-protected-resource/mcp", scope="a:read"` {
		t.Errorf("challenge = %s", got)
	}
	rec = httptest.NewRecorder()
	e.s.SetChallenge(rec, "invalid_token")
	if got := rec.Header().Get("WWW-Authenticate"); got != `Bearer resource_metadata="https://mcp.example.test/.well-known/oauth-protected-resource/mcp", scope="a:read", error="invalid_token"` {
		t.Errorf("challenge = %s", got)
	}
	if rec.Code != 200 || rec.Body.Len() != 0 {
		t.Error("SetChallenge wrote a status or body")
	}
}

func TestBearerAndAccessHash(t *testing.T) {
	for h, want := range map[string]string{
		"Bearer abc":                         "abc",
		"bearer abc":                         "abc",
		"BEARER  abc ":                       "abc",
		"Bearer " + strings.Repeat("a", 128): strings.Repeat("a", 128),
		"Bearer " + strings.Repeat("a", 129): "",
		"Bearer ":                            "",
		"Bearer":                             "",
		"Basic abc":                          "",
		"":                                   "",
	} {
		r := httptest.NewRequest("GET", "/mcp", nil)
		if h != "" {
			r.Header.Set("Authorization", h)
		}
		got, ok := authserver.Bearer(r)
		if got != want || ok != (want != "") {
			t.Errorf("Bearer(%q) = %q, %v; want %q", h, got, ok, want)
		}
	}
	e := newEnv(t)
	for plain, ok := range map[string]bool{
		"ex_mat_abc": true, "ex_mrt_abc": false, "abc": false, "ex_mat_" + strings.Repeat("a", 122): false,
	} {
		if _, got := e.s.AccessHash(plain); got != ok {
			t.Errorf("AccessHash(%q) = %v, want %v", plain, got, ok)
		}
	}
}

func TestRegister(t *testing.T) {
	e := newEnv(t)
	w := do(e.s.Register, "POST", "/oauth/register",
		`{"redirect_uris":["`+redirect.ClaudeCallback+`","`+cbURI+`"],"client_name":" My\u0007 agent ","grant_types":["authorization_code","refresh_token"],"response_types":["code"],"token_endpoint_auth_method":"client_secret_basic"}`, "application/json")
	if w.Code != http.StatusCreated || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("register = %d %s", w.Code, w.Body.String())
	}
	m := decode(t, w)
	id, _ := m["client_id"].(string)
	if !strings.HasPrefix(id, authserver.ClientPrefix) || len(id) != len(authserver.ClientPrefix)+43 ||
		m["client_name"] != "My agent" || m["token_endpoint_auth_method"] != "none" {
		t.Fatalf("register body = %v", m)
	}
	c, err := e.s.Client(context.Background(), id)
	if err != nil || c == nil || c.Name != "My agent" || len(c.RedirectURIs) != 2 {
		t.Fatalf("stored client = %+v, %v", c, err)
	}
	if k := e.kinds(); len(k) != 1 || k[0] != authserver.ClientRegistered {
		t.Errorf("events = %v", k)
	}

	for name, body := range map[string]string{
		"not json":       `nope`,
		"no uris":        `{"redirect_uris":[]}`,
		"six uris":       `{"redirect_uris":["` + strings.Repeat(cbURI+`","`, 5) + cbURI + `"]}`,
		"bad uri":        `{"redirect_uris":["https://evil.example/callback"]}`,
		"bad grant":      `{"redirect_uris":["` + cbURI + `"],"grant_types":["client_credentials"]}`,
		"bad response":   `{"redirect_uris":["` + cbURI + `"],"response_types":["token"]}`,
		"oversized body": `{"redirect_uris":["` + cbURI + `"],"client_name":"` + strings.Repeat("a", 17<<10) + `"}`,
	} {
		w := do(e.s.Register, "POST", "/oauth/register", body, "application/json")
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d %s", name, w.Code, w.Body.String())
		}
	}

	for raw, want := range map[string]string{
		"":                       "Unnamed client",
		"\u0000\u0001":           "Unnamed client",
		strings.Repeat("é", 120): strings.Repeat("é", 50),
	} {
		w := do(e.s.Register, "POST", "/oauth/register", `{"redirect_uris":["`+cbURI+`"],"client_name":`+string(must(json.Marshal(raw)))+`}`, "application/json")
		if got := decode(t, w)["client_name"]; got != want {
			t.Errorf("name %q = %q, want %q", raw, got, want)
		}
	}
}

// The invalid_redirect_uri message names every redirect URI form that
// redirect.Valid accepts, the /oauth/callback loopback path (mcp-remote)
// included, and nothing that it refuses.
func TestRegisterRedirectRule(t *testing.T) {
	e := newEnv(t)
	w := do(e.s.Register, "POST", "/oauth/register", `{"redirect_uris":["https://evil.example/callback"]}`, "application/json")
	want := "only " + redirect.ClaudeCallback + " and http://localhost:<port> or http://127.0.0.1:<port> " +
		"with the path /callback or /oauth/callback are accepted"
	wantOAuthError(t, w, http.StatusBadRequest, "invalid_redirect_uri", want)
	for _, host := range []string{"localhost", "127.0.0.1"} {
		for _, path := range []string{"/callback", "/oauth/callback"} {
			if uri := "http://" + host + ":33418" + path; !redirect.Valid(uri) {
				t.Errorf("message names %s, which redirect.Valid refuses", uri)
			}
		}
	}
	if redirect.Valid("http://127.0.0.1:33418/other") {
		t.Error("redirect.Valid accepts a loopback path the message does not name")
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

// MaxRegistrationsPerHour holds through the store, from every address.
func TestRegisterCap(t *testing.T) {
	e := newEnv(t)
	for range authserver.MaxRegistrationsPerHour - 1 {
		e.register(t)
	}
	e.register(t)
	w := do(e.s.Register, "POST", "/oauth/register", `{"redirect_uris":["`+cbURI+`"]}`, "application/json")
	wantOAuthError(t, w, http.StatusTooManyRequests, "temporarily_unavailable", "")
	if w.Header().Get("Retry-After") != "3600" {
		t.Errorf("Retry-After = %q", w.Header().Get("Retry-After"))
	}
}

func TestAuthorize(t *testing.T) {
	e := newEnv(t)
	id := e.register(t)

	// The client and redirect URI are checked first, and never redirected to.
	for name, q := range map[string]url.Values{
		"unknown client":     {"client_id": {"mcl_nope"}, "redirect_uri": {cbURI}},
		"client id too long": {"client_id": {"mcl_" + strings.Repeat("a", 61)}, "redirect_uri": {cbURI}},
		"no redirect":        {"client_id": {id}},
		"other redirect":     {"client_id": {id}, "redirect_uri": {"http://127.0.0.1:1/other"}},
	} {
		w := do(e.s.Authorize, "GET", "/oauth/authorize?"+q.Encode(), "", "")
		if w.Code != http.StatusBadRequest || w.Header().Get("Location") != "" {
			t.Errorf("%s: %d %s", name, w.Code, w.Header().Get("Location"))
		}
	}

	// After that, errors go back to the client with iss and state.
	for name, c := range map[string]struct {
		set, val, code string
	}{
		"long state":    {"state", strings.Repeat("s", 513), "invalid_request"},
		"response type": {"response_type", "token", "unsupported_response_type"},
		"plain pkce":    {"code_challenge_method", "plain", "invalid_request"},
		"bad challenge": {"code_challenge", "short", "invalid_request"},
		"resource":      {"resource", issuer + "/other", "invalid_target"},
		"no resource":   {"resource", "", "invalid_target"},
		"scope":         {"scope", "a:read admin", "invalid_scope"},
	} {
		q := authQuery(id)
		q.Set(c.set, c.val)
		w := do(e.s.Authorize, "GET", "/oauth/authorize?"+q.Encode(), "", "")
		loc, _ := url.Parse(w.Header().Get("Location"))
		if w.Code != http.StatusFound || !strings.HasPrefix(loc.String(), cbURI+"?") ||
			loc.Query().Get("error") != c.code || loc.Query().Get("iss") != issuer || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %s", name, w.Code, loc)
		}
		if c.set != "state" && loc.Query().Get("state") != "st" {
			t.Errorf("%s: state = %q", name, loc.Query().Get("state"))
		}
	}
	q := authQuery(id)
	q.Set("scope", "nope")
	_, err := e.s.ParseAuthorize(context.Background(), q)
	var ae *authserver.AuthError
	if !errors.As(err, &ae) || ae.Description != "scope may hold a:read, a:report and a:work" {
		t.Errorf("scope error = %v", err)
	}

	// A good request goes to the consent page with the same query.
	q = authQuery(id)
	w := do(e.s.Authorize, "GET", "/oauth/authorize?"+q.Encode(), "", "")
	if w.Code != http.StatusFound || w.Header().Get("Location") != console+"/oauth/consent?"+q.Encode() {
		t.Errorf("authorize = %d %s", w.Code, w.Header().Get("Location"))
	}

	for raw, want := range map[string]string{"": "a:read", "a:work a:read a:work": "a:read a:work"} {
		q := authQuery(id)
		q.Set("scope", raw)
		req, err := e.s.ParseAuthorize(context.Background(), q)
		if err != nil || strings.Join(req.Scopes, " ") != want {
			t.Errorf("scope %q = %v, %v; want %q", raw, req.Scopes, err, want)
		}
	}
}

func TestGrantScopesAndApprove(t *testing.T) {
	e := newEnv(t)
	if got, err := e.s.GrantScopes([]string{"a:work", "a:read", "a:work"}); err != nil || strings.Join(got, " ") != "a:read a:work" {
		t.Errorf("GrantScopes = %v, %v", got, err)
	}
	if _, err := e.s.GrantScopes([]string{"admin"}); !errors.Is(err, authserver.ErrForgedScope) {
		t.Errorf("forged scope = %v", err)
	}

	id := e.register(t)
	req, err := e.s.ParseAuthorize(context.Background(), authQuery(id))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.Approve(context.Background(), req, "usr_1", []string{"admin"}, "org_1"); !errors.Is(err, authserver.ErrForgedScope) {
		t.Errorf("Approve forged = %v", err)
	}
	// The store's own check passes through unchanged.
	if _, err := e.s.Approve(context.Background(), req, "usr_1", nil, "org_2"); !errors.Is(err, authservertest.ErrNoAccess) {
		t.Errorf("Approve without access = %v", err)
	}
	to, err := e.s.Approve(context.Background(), req, "usr_1", nil, "org_1")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(to)
	if !strings.HasPrefix(to, cbURI+"?") || !strings.HasPrefix(u.Query().Get("code"), "ex_mac_") ||
		u.Query().Get("iss") != issuer || u.Query().Get("state") != "st" {
		t.Errorf("Approve = %s", to)
	}
	if got := e.s.ErrorRedirect(req, "access_denied", ""); got != cbURI+"?error=access_denied&iss=https%3A%2F%2Fmcp.example.test&state=st" {
		t.Errorf("ErrorRedirect = %s", got)
	}
}

// The whole flow: code exchange, rotation, and a reused refresh token
// revoking the grant.
func TestTokenFlow(t *testing.T) {
	e := newEnv(t)
	id := e.register(t)
	w := e.token(exchangeForm(id, e.approve(t, id)))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("exchange = %d %s", w.Code, w.Body.String())
	}
	m := decode(t, w)
	access, refresh := m["access_token"].(string), m["refresh_token"].(string)
	if !strings.HasPrefix(access, "ex_mat_") || !strings.HasPrefix(refresh, "ex_mrt_") || m["token_type"] != "Bearer" ||
		m["expires_in"] != float64(3600) || m["scope"] != "a:read a:work" {
		t.Fatalf("tokens = %v", m)
	}
	if !e.live(t, access) {
		t.Fatal("access token not live")
	}

	w = e.token(refreshForm(id, refresh))
	if w.Code != 200 {
		t.Fatalf("refresh = %d %s", w.Code, w.Body.String())
	}
	m = decode(t, w)
	access2, refresh2 := m["access_token"].(string), m["refresh_token"].(string)
	if m["scope"] != "a:read a:work" || access2 == access || refresh2 == refresh || !e.live(t, access2) {
		t.Fatalf("refreshed = %v", m)
	}

	wantOAuthError(t, e.token(refreshForm(id, refresh)), 400, "invalid_grant", "refresh token already used; every token of this grant is revoked")
	if e.live(t, access2) {
		t.Error("reuse left the grant's access token live")
	}
	wantOAuthError(t, e.token(refreshForm(id, refresh2)), 400, "invalid_grant", "unknown, expired or revoked refresh token")
	k := e.kinds()
	if len(k) != 3 || k[1] != authserver.TokenIssued || k[2] != authserver.RefreshReused {
		t.Errorf("events = %v", k)
	}
}

// What the code's holder must prove is checked before the code is touched:
// a wrong client, redirect URI or verifier spends nothing.
func TestProofBeforeEffect(t *testing.T) {
	e := newEnv(t)
	id, other := e.register(t), e.register(t)
	code := e.approve(t, id)
	for name, c := range map[string]struct {
		key, val, desc string
	}{
		"other client":   {"client_id", other, "unknown or used code"},
		"redirect":       {"redirect_uri", "http://127.0.0.1:1/callback", "redirect_uri does not match the authorization request"},
		"verifier":       {"code_verifier", strings.Repeat("x", 43), "code_verifier does not match the code_challenge"},
		"short verifier": {"code_verifier", verifier[:42], "code_verifier does not match the code_challenge"},
		"verifier shape": {"code_verifier", verifier + "!", "code_verifier does not match the code_challenge"},
		"no verifier":    {"code_verifier", "", "code_verifier does not match the code_challenge"},
		"code prefix":    {"code", strings.Replace(code, "ex_mac_", "ex_mrt_", 1), "unknown or used code"},
		"code too long":  {"code", code + strings.Repeat("a", 129-len(code)), "unknown or used code"},
		"unknown code":   {"code", "ex_mac_nope", "unknown or used code"},
	} {
		t.Run(name, func(t *testing.T) {
			f := exchangeForm(id, code)
			f.Set(c.key, c.val)
			wantOAuthError(t, e.token(f), 400, "invalid_grant", c.desc)
		})
	}
	w := e.token(exchangeForm(id, code))
	if w.Code != 200 {
		t.Fatalf("the code was spent by a failed attempt: %d %s", w.Code, w.Body.String())
	}
	access := decode(t, w)["access_token"].(string)

	// A replay without the proof revokes nothing either.
	for name, c := range map[string]struct{ key, val string }{
		"other client": {"client_id", other},
		"redirect":     {"redirect_uri", "http://127.0.0.1:1/callback"},
		"verifier":     {"code_verifier", strings.Repeat("x", 43)},
	} {
		f := exchangeForm(id, code)
		f.Set(c.key, c.val)
		if w := e.token(f); w.Code != 400 {
			t.Errorf("replay with wrong %s: %d", name, w.Code)
		}
		if !e.live(t, access) {
			t.Fatalf("replay with wrong %s revoked the grant", name)
		}
	}
	if k := e.kinds(); slices.Contains(k, authserver.CodeReused) {
		t.Errorf("events = %v", k)
	}
	// The replay with the proof revokes.
	wantOAuthError(t, e.token(exchangeForm(id, code)), 400, "invalid_grant", "unknown or used code")
	if e.live(t, access) {
		t.Error("replay with the proof left the grant live")
	}
}

// A code presented twice revokes every token it issued.
func TestCodeReplay(t *testing.T) {
	e := newEnv(t)
	id := e.register(t)
	code := e.approve(t, id)
	w := e.token(exchangeForm(id, code))
	access := decode(t, w)["access_token"].(string)
	wantOAuthError(t, e.token(exchangeForm(id, code)), 400, "invalid_grant", "unknown or used code")
	if e.live(t, access) {
		t.Error("replay left the access token live")
	}
	if k := e.kinds(); k[len(k)-1] != authserver.CodeReused {
		t.Errorf("events = %v", k)
	}
}

func TestTokenErrors(t *testing.T) {
	e := newEnv(t)
	id := e.register(t)

	f := exchangeForm("mcl_nope", "x")
	wantOAuthError(t, e.token(f), http.StatusUnauthorized, "invalid_client", "unknown client_id")
	f = exchangeForm(id, "x")
	f.Set("resource", issuer+"/other")
	wantOAuthError(t, e.token(f), 400, "invalid_target", "resource must be https://mcp.example.test/mcp")
	f = exchangeForm(id, "x")
	f.Set("grant_type", "password")
	wantOAuthError(t, e.token(f), 400, "unsupported_grant_type", "")
	w := do(e.s.Token, "POST", "/oauth/token", "client_id="+id+"&x="+strings.Repeat("a", 17<<10), "application/x-www-form-urlencoded")
	wantOAuthError(t, w, 400, "invalid_request", "body must be form-encoded")
	wantOAuthError(t, e.token(refreshForm(id, "ex_mat_abc")), 400, "invalid_grant", "unknown, expired or revoked refresh token")

	// An expired code.
	now := time.Now()
	e.m.SetClock(func() time.Time { return now })
	code := e.approve(t, id)
	e.m.SetClock(func() time.Time { return now.Add(authserver.CodeTTL + time.Second) })
	wantOAuthError(t, e.token(exchangeForm(id, code)), 400, "invalid_grant", "code expired")
	e.m.SetClock(time.Now)

	// A user who lost access: the code and the refresh token are refused.
	code = e.approve(t, id)
	refresh := decode(t, e.token(exchangeForm(id, e.approve(t, id))))["refresh_token"].(string)
	e.mu.Lock()
	delete(e.access, "usr_1/org_1")
	e.mu.Unlock()
	gone := "the user no longer has access to anything this connection covers"
	wantOAuthError(t, e.token(exchangeForm(id, code)), 400, "invalid_grant", gone)
	wantOAuthError(t, e.token(refreshForm(id, refresh)), 400, "invalid_grant", gone)
}
