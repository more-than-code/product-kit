package authserver_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/oauth/authserver"
	"github.com/more-than-code/product-kit/server/oauth/authserver/authservertest"
	"github.com/more-than-code/product-kit/server/token"
)

// recStore records what the server passes to RedeemCode and RevokeToken, and
// refuses Rotate.
type recStore struct {
	*authservertest.MemStore[string]
	pairs   []authserver.NewPair
	revokes int
}

func (s *recStore) RedeemCode(ctx context.Context, h []byte, p authserver.NewPair) (authserver.Result, error) {
	s.pairs = append(s.pairs, p)
	return s.MemStore.RedeemCode(ctx, h, p)
}

func (s *recStore) RevokeToken(ctx context.Context, h []byte, clientID string) (authserver.Result, error) {
	s.revokes++
	return s.MemStore.RevokeToken(ctx, h, clientID)
}

func (s *recStore) Rotate(context.Context, []byte, string, authserver.NewPair) (authserver.Result, error) {
	return authserver.Result{}, errors.New("Rotate called with SingleToken")
}

const intake = "/api/intake"

// newSingleEnv is a server as Defect Drainer runs it for report-only tokens.
func newSingleEnv(t *testing.T) (*env, *recStore) {
	t.Helper()
	return newSingleTTLEnv(t, 0)
}

func newSingleTTLEnv(t *testing.T, ttl time.Duration) (*env, *recStore) {
	t.Helper()
	var rec *recStore
	e := newOptEnv(t, func(c *authserver.Config[string]) {
		rec = &recStore{MemStore: c.Store.(*authservertest.MemStore[string])}
		rec.Extra = func(string) map[string]string { return map[string]string{"project_name": "Tutored"} }
		c.Store = rec
		c.BaseScope, c.OptionalScopes = "intake:write", nil
		c.AccessPrefix, c.RefreshPrefix = "ex_ing_", ""
		c.ResourcePath, c.SingleToken, c.TokenTTL = intake, true, ttl
	})
	return e, rec
}

func (e *env) approveSingle(t *testing.T, clientID string) string {
	t.Helper()
	q := authQuery(clientID)
	q.Set("resource", issuer+intake)
	q.Set("scope", "intake:write")
	req, err := e.s.ParseAuthorize(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	to, err := e.s.Approve(context.Background(), req, "usr_1", nil, "org_1")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(to)
	return u.Query().Get("code")
}

func singleForm(clientID, code string) url.Values {
	f := exchangeForm(clientID, code)
	f.Set("resource", issuer+intake)
	return f
}

func TestNewChecksSingleTokenAndPath(t *testing.T) {
	m := authservertest.NewMemStore[string]()
	single := func(c *authserver.Config[string]) { c.SingleToken, c.RefreshPrefix = true, "" }
	for name, c := range map[string]struct {
		mod func(*authserver.Config[string])
		ok  bool
	}{
		"single":                     {single, true},
		"single with refresh prefix": {func(c *authserver.Config[string]) { c.SingleToken = true }, false},
		"single, no access prefix":   {func(c *authserver.Config[string]) { single(c); c.AccessPrefix = "" }, false},
		"single, no code prefix":     {func(c *authserver.Config[string]) { single(c); c.CodePrefix = "" }, false},
		"single, same prefixes":      {func(c *authserver.Config[string]) { single(c); c.CodePrefix = c.AccessPrefix }, false},
		"single, 180 days":           {func(c *authserver.Config[string]) { single(c); c.TokenTTL = 180 * 24 * time.Hour }, true},
		"single, negative lifetime":  {func(c *authserver.Config[string]) { single(c); c.TokenTTL = -time.Second }, false},
		"single, part of a second":   {func(c *authserver.Config[string]) { single(c); c.TokenTTL = 1500 * time.Millisecond }, false},
		"pair with a lifetime":       {func(c *authserver.Config[string]) { c.TokenTTL = time.Hour }, false},
		"pair, no refresh prefix":    {func(c *authserver.Config[string]) { c.RefreshPrefix = "" }, false},
	} {
		cfg := config(m)
		c.mod(&cfg)
		if _, err := authserver.New(cfg); (err == nil) != c.ok {
			t.Errorf("%s: error %v, want ok %v", name, err, c.ok)
		}
	}
	cfg := config(storeOnly{m}) // not a Revoker
	single(&cfg)
	if _, err := authserver.New(cfg); err == nil || !strings.Contains(err.Error(), "Revoker") {
		t.Errorf("SingleToken with a Store that cannot revoke: error %v", err)
	}
	for path, ok := range map[string]bool{
		"": true, "/mcp": true, "/api/intake": true, "/v1.0/a_b~c-d": true,
		"/": false, "api": false, "/api/": false, "//api": false, "/api//x": false, "/api/../x": false, "/.": false,
		"/a?b": false, "/a#b": false, `/a"b`: false, "/a b": false, "/a%2fb": false, "/a\nb": false, "/a\n": false,
		"https://x.test/a": false,
	} {
		cfg := config(m)
		cfg.ResourcePath = path
		if _, err := authserver.New(cfg); (err == nil) != ok {
			t.Errorf("ResourcePath %q: error %v, want ok %v", path, err, ok)
		}
	}
}

// The path is in the resource, both documents and the challenge, and is the
// only resource either endpoint accepts.
func TestResourcePathOption(t *testing.T) {
	e := newOptEnv(t, func(c *authserver.Config[string]) { c.ResourcePath = intake })
	if got := e.s.Resource(); got != issuer+intake {
		t.Errorf("Resource = %q", got)
	}
	meta := issuer + "/.well-known/oauth-protected-resource" + intake
	if got := e.s.ResourceMetadataURL(); got != meta {
		t.Errorf("ResourceMetadataURL = %q", got)
	}
	w := do(e.s.ProtectedResourceMetadata, "GET", authserver.PathResourceMetadata+intake, "", "")
	if got := decode(t, w)["resource"]; got != issuer+intake {
		t.Errorf("metadata resource = %v", got)
	}
	w = do(func(w http.ResponseWriter, _ *http.Request) { e.s.SetChallenge(w, "invalid_token") }, "GET", intake, "", "")
	if got, want := w.Header().Get("WWW-Authenticate"), `Bearer resource_metadata="`+meta+`", scope="a:read", error="invalid_token"`; got != want {
		t.Errorf("challenge = %s\nwant %s", got, want)
	}
	id := e.register(t)
	var ae *authserver.AuthError
	if _, err := e.s.ParseAuthorize(context.Background(), authQuery(id)); !errors.As(err, &ae) || ae.Code != "invalid_target" {
		t.Errorf("authorize for /mcp = %v, want invalid_target", err)
	}
	q := authQuery(id)
	q.Set("resource", issuer+intake)
	if _, err := e.s.ParseAuthorize(context.Background(), q); err != nil {
		t.Errorf("authorize for %s = %v", intake, err)
	}
	wantOAuthError(t, e.token(exchangeForm(id, "ex_mac_x")), http.StatusBadRequest, "invalid_target", "resource must be "+issuer+intake)
}

func TestSingleTokenMetadataAndRegister(t *testing.T) {
	e, _ := newSingleEnv(t)
	codeOnly := []any{"authorization_code"}
	w := do(e.s.AuthServerMetadata, "GET", authserver.PathAuthServerMetadata, "", "")
	if got := decode(t, w)["grant_types_supported"]; !reflect.DeepEqual(got, codeOnly) {
		t.Errorf("grant_types_supported = %v", got)
	}
	w = do(e.s.Register, "POST", authserver.PathRegister,
		`{"redirect_uris":["`+cbURI+`"],"grant_types":["authorization_code","refresh_token"]}`, "application/json")
	if got := decode(t, w)["grant_types"]; w.Code != http.StatusCreated || !reflect.DeepEqual(got, codeOnly) {
		t.Errorf("register = %d, grant_types %v", w.Code, got)
	}
}

// One token, with no refresh token and no lifetime in the answer or the
// store, that works until it is revoked.
func TestSingleTokenFlow(t *testing.T) {
	e, rec := newSingleEnv(t)
	now := time.Now()
	e.m.SetClock(func() time.Time { return now })
	id := e.register(t)
	w := e.token(singleForm(id, e.approveSingle(t, id)))
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("token = %d %s", w.Code, w.Body.String())
	}
	got := decode(t, w)
	access, _ := got["access_token"].(string)
	if !token.WellFormed(access, "ex_ing_") {
		t.Fatalf("access_token has the wrong shape")
	}
	delete(got, "access_token")
	if want := map[string]any{"token_type": "Bearer", "scope": "intake:write", "project_name": "Tutored"}; !reflect.DeepEqual(got, want) {
		t.Errorf("answer = %v, want %v", got, want)
	}
	if want := []authserver.NewPair{{AccessHash: token.Hash(access)}}; !reflect.DeepEqual(rec.pairs, want) {
		t.Errorf("RedeemCode got %+v, want the access hash alone", rec.pairs)
	}

	now = now.AddDate(10, 0, 0)
	e.register(t) // prunes
	if !e.live(t, access) {
		t.Error("the token expired")
	}

	// The refresh grant does not exist, whatever is sent.
	for _, refresh := range []string{"", access, "ex_mrt_x"} {
		wantOAuthError(t, e.token(refreshForm(id, refresh)), http.StatusBadRequest, "unsupported_grant_type", "grant_type must be authorization_code")
	}

	// With no refresh prefix, only an access token's shape reaches the store.
	revoke := func(tok string) {
		w := do(e.s.Revoke, "POST", authserver.PathRevoke, url.Values{"token": {tok}, "client_id": {id}}.Encode(), "application/x-www-form-urlencoded")
		if w.Code != http.StatusOK {
			t.Fatalf("revoke = %d", w.Code)
		}
	}
	revoke("anything")
	revoke("")
	if rec.revokes != 0 || !e.live(t, access) {
		t.Errorf("revoke of another shape reached the store %d times", rec.revokes)
	}
	revoke(access)
	if rec.revokes != 1 || e.live(t, access) {
		t.Error("the token is still live after revoke")
	}
	if want := []authserver.EventKind{authserver.ClientRegistered, authserver.TokenIssued, authserver.ClientRegistered, authserver.TokenRevoked}; !reflect.DeepEqual(e.kinds(), want) {
		t.Errorf("events = %v, want %v", e.kinds(), want)
	}
}

// With TokenTTL the answer and the store carry the lifetime, the token ends
// with it, and there is still nothing to renew it with.
func TestSingleTokenTTL(t *testing.T) {
	const ttl = 180 * 24 * time.Hour
	e, rec := newSingleTTLEnv(t, ttl)
	now := time.Now()
	e.m.SetClock(func() time.Time { return now })
	rec.Extra = func(string) map[string]string { return map[string]string{"expires_in": "1"} }
	id := e.register(t)
	w := e.token(singleForm(id, e.approveSingle(t, id)))
	if w.Code != http.StatusOK {
		t.Fatalf("token = %d %s", w.Code, w.Body.String())
	}
	got := decode(t, w)
	access, _ := got["access_token"].(string)
	delete(got, "access_token")
	if want := map[string]any{"token_type": "Bearer", "scope": "intake:write", "expires_in": 15552000.0}; !reflect.DeepEqual(got, want) {
		t.Errorf("answer = %v, want %v", got, want)
	}
	if want := []authserver.NewPair{{AccessHash: token.Hash(access), AccessTTL: ttl}}; !reflect.DeepEqual(rec.pairs, want) {
		t.Errorf("RedeemCode got %+v, want the access hash and its lifetime", rec.pairs)
	}
	wantOAuthError(t, e.token(refreshForm(id, access)), http.StatusBadRequest, "unsupported_grant_type", "grant_type must be authorization_code")

	now = now.Add(ttl - time.Second)
	if !e.live(t, access) {
		t.Error("the token ended early")
	}
	now = now.Add(time.Second)
	if e.live(t, access) {
		t.Error("the token outlived its lifetime")
	}
}

// A replayed code revokes the token it issued; without the proof it does not.
func TestSingleTokenCodeReplay(t *testing.T) {
	e, _ := newSingleEnv(t)
	id := e.register(t)
	form := singleForm(id, e.approveSingle(t, id))
	access := decode(t, e.token(form))["access_token"].(string)

	bad := singleForm(id, form.Get("code"))
	bad.Set("code_verifier", strings.Repeat("x", 43))
	wantOAuthError(t, e.token(bad), http.StatusBadRequest, "invalid_grant", "")
	if !e.live(t, access) {
		t.Fatal("a replay without the verifier revoked the token")
	}
	wantOAuthError(t, e.token(form), http.StatusBadRequest, "invalid_grant", "unknown or used code")
	if e.live(t, access) {
		t.Error("the token survived a replayed code")
	}
}

// If stores overlap, a code with scopes this server does not grant is refused
// as unknown, and is not spent.
func TestSingleTokenForeignCode(t *testing.T) {
	e, rec := newSingleEnv(t)
	id := e.register(t)
	for _, scopes := range [][]string{{"a:read"}, {"intake:write", "a:read"}, {}, nil} {
		code := token.New("ex_mac_")
		if err := e.m.IssueCode(context.Background(), authserver.NewCode{
			Hash: token.Hash(code), ClientID: id, UserID: "usr_1", Scopes: scopes,
			RedirectURI: cbURI, Challenge: challenge, TTL: time.Minute,
		}, "org_1"); err != nil {
			t.Fatal(err)
		}
		wantOAuthError(t, e.token(singleForm(id, code)), http.StatusBadRequest, "invalid_grant", "unknown or used code")
	}
	if len(rec.pairs) != 0 {
		t.Errorf("RedeemCode was called %d times", len(rec.pairs))
	}
}

// Result.Extra adds to the answer in both modes and never replaces or adds a
// standard field, in any letter case.
func TestExtraTokenFields(t *testing.T) {
	extra := map[string]string{
		"project_name": "P", "access_token": "evil", "Access_Token": "evil", "TOKEN_TYPE": "evil", "expires_in": "1",
		"refresh_token": "evil", "ſcope": "evil", "error": "evil", "id_token": "evil", "state": "evil",
	}
	e, rec := newSingleEnv(t)
	rec.Extra = func(string) map[string]string { return extra }
	id := e.register(t)
	got := decode(t, e.token(singleForm(id, e.approveSingle(t, id))))
	if len(got) != 4 || got["project_name"] != "P" || got["token_type"] != "Bearer" || got["scope"] != "intake:write" ||
		!strings.HasPrefix(got["access_token"].(string), "ex_ing_") {
		t.Errorf("single answer = %v", got)
	}

	e = newOptEnv(t, nil)
	e.m.Extra = func(string) map[string]string { return extra }
	id = e.register(t)
	got = decode(t, e.token(exchangeForm(id, e.approve(t, id))))
	for _, step := range []string{"code", "refresh"} {
		refresh, _ := got["refresh_token"].(string)
		if len(got) != 6 || got["project_name"] != "P" || got["expires_in"] != 3600.0 || !strings.HasPrefix(refresh, "ex_mrt_") ||
			!strings.HasPrefix(got["access_token"].(string), "ex_mat_") {
			t.Errorf("%s answer = %v", step, got)
		}
		got = decode(t, e.token(refreshForm(id, refresh)))
	}
}
