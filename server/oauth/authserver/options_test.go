package authserver_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/oauth/authserver"
	"github.com/more-than-code/product-kit/server/oauth/authserver/authservertest"
	"github.com/more-than-code/product-kit/server/oauth/redirect"
	"github.com/more-than-code/product-kit/server/token"
)

// newOptEnv is newEnv with the MemStore as a Revoker and mod applied to the
// config.
func newOptEnv(t *testing.T, mod func(*authserver.Config[string])) *env {
	t.Helper()
	e := &env{m: authservertest.NewMemStore[string](), access: map[string]bool{"usr_1/org_1": true}}
	e.m.Access = func(u, org string) bool { e.mu.Lock(); defer e.mu.Unlock(); return e.access[u+"/"+org] }
	c := config(e.m)
	c.Event = func(_ *http.Request, ev authserver.Event) {
		e.mu.Lock()
		e.events = append(e.events, ev)
		e.mu.Unlock()
	}
	if mod != nil {
		mod(&c)
	}
	s, err := authserver.New(c)
	if err != nil {
		t.Fatal(err)
	}
	e.s = s
	return e
}

func TestNewChecksOptions(t *testing.T) {
	m := authservertest.NewMemStore[string]()
	for name, c := range map[string]struct {
		mod func(*authserver.Config[string])
		ok  bool
	}{
		"code ttl negative":  {func(c *authserver.Config[string]) { c.CodeTTL = -time.Second }, false},
		"code ttl too long":  {func(c *authserver.Config[string]) { c.CodeTTL = 10*time.Minute + time.Nanosecond }, false},
		"code ttl 10 min":    {func(c *authserver.Config[string]) { c.CodeTTL = 10 * time.Minute }, true},
		"code ttl 60 s":      {func(c *authserver.Config[string]) { c.CodeTTL = time.Minute }, true},
		"name max negative":  {func(c *authserver.Config[string]) { c.ClientNameMax = -1 }, false},
		"name max over 100":  {func(c *authserver.Config[string]) { c.ClientNameMax = 101 }, false},
		"name max 1":         {func(c *authserver.Config[string]) { c.ClientNameMax = 1 }, true},
		"name max 100":       {func(c *authserver.Config[string]) { c.ClientNameMax = 100 }, true},
		"any https redirect": {func(c *authserver.Config[string]) { c.Redirect = redirect.AnyHTTPS }, true},
	} {
		cfg := config(m)
		c.mod(&cfg)
		if _, err := authserver.New(cfg); (err == nil) != c.ok {
			t.Errorf("%s: error %v, want ok %v", name, err, c.ok)
		}
	}
}

// Codes live CodeTTL; the default stays 5 minutes.
func TestCodeTTLOption(t *testing.T) {
	for _, c := range []struct {
		ttl, ok, late time.Duration
	}{
		{0, 4*time.Minute + 59*time.Second, 5*time.Minute + time.Second},
		{time.Minute, 59 * time.Second, 61 * time.Second},
	} {
		e := newOptEnv(t, func(cfg *authserver.Config[string]) { cfg.CodeTTL = c.ttl })
		now := time.Now()
		e.m.SetClock(func() time.Time { return now })
		id := e.register(t)
		early, late := e.approve(t, id), e.approve(t, id)
		now = now.Add(c.ok)
		if w := e.token(exchangeForm(id, early)); w.Code != http.StatusOK {
			t.Errorf("ttl %v: code at %v = %d %s", c.ttl, c.ok, w.Code, w.Body.String())
		}
		now = now.Add(c.late - c.ok)
		wantOAuthError(t, e.token(exchangeForm(id, late)), http.StatusBadRequest, "invalid_grant", "code expired")
	}
}

func TestClientNameMaxOption(t *testing.T) {
	e := newOptEnv(t, func(c *authserver.Config[string]) { c.ClientNameMax = 64 })
	for raw, want := range map[string]string{
		strings.Repeat("n", 100): strings.Repeat("n", 64),
		// Three-byte characters: adding stops once 64 bytes are reached, so
		// the name has 22 characters (66 bytes), within 64 characters.
		strings.Repeat("名", 40): strings.Repeat("名", 22),
	} {
		w := do(e.s.Register, "POST", "/oauth/register", `{"redirect_uris":["`+cbURI+`"],"client_name":"`+raw+`"}`, "application/json")
		if got := decode(t, w)["client_name"]; got != want {
			t.Errorf("client_name = %q, want %q", got, want)
		}
	}
}

// A ported server's bare client ids work through authorize, token and
// refresh; new clients still get ClientPrefix ids.
func TestAcceptClientIDOption(t *testing.T) {
	var calls atomic.Int32
	e := newOptEnv(t, func(c *authserver.Config[string]) {
		c.AcceptClientID = func(id string) bool { calls.Add(1); return token.WellFormed(id) }
	})
	bare := token.New("")
	if stored, err := e.m.RegisterClient(context.Background(), authserver.Client{
		ID: bare, Name: "Ported", RedirectURIs: []string{cbURI}, CreatedAt: time.Now(),
	}, authserver.MaxRegistrationsPerHour); err != nil || !stored {
		t.Fatal(stored, err)
	}
	if id := e.register(t); !strings.HasPrefix(id, authserver.ClientPrefix) {
		t.Errorf("new client id %q", id)
	}
	if c, err := e.s.Client(context.Background(), bare); err != nil || c == nil || c.Name != "Ported" {
		t.Fatalf("Client(bare) = %+v, %v", c, err)
	}
	w := do(e.s.Authorize, "GET", "/oauth/authorize?"+authQuery(bare).Encode(), "", "")
	if w.Code != http.StatusFound || !strings.HasPrefix(w.Header().Get("Location"), console+"/oauth/consent?") {
		t.Fatalf("authorize = %d %s", w.Code, w.Header().Get("Location"))
	}
	w = e.token(exchangeForm(bare, e.approve(t, bare)))
	if w.Code != http.StatusOK {
		t.Fatalf("token = %d %s", w.Code, w.Body.String())
	}
	if w = e.token(refreshForm(bare, decode(t, w)["refresh_token"].(string))); w.Code != http.StatusOK {
		t.Fatalf("refresh = %d %s", w.Code, w.Body.String())
	}

	// Another shape is still refused, and an id over 64 bytes never reaches
	// AcceptClientID.
	wantOAuthError(t, e.token(refreshForm("not-a-token", "x")), http.StatusUnauthorized, "invalid_client", "unknown client_id")
	calls.Store(0)
	if c, err := e.s.Client(context.Background(), strings.Repeat("a", 65)); c != nil || err != nil || calls.Load() != 0 {
		t.Errorf("long id: %+v, %v, %d calls", c, err, calls.Load())
	}

	// Without the option, the same bare id is unknown.
	d := newEnv(t)
	if c, err := d.s.Client(context.Background(), bare); c != nil || err != nil {
		t.Errorf("default Client(bare) = %+v, %v", c, err)
	}
}

func TestRedirectOption(t *testing.T) {
	e := newOptEnv(t, func(c *authserver.Config[string]) { c.Redirect = redirect.AnyHTTPS })
	w := do(e.s.Register, "POST", "/oauth/register", `{"redirect_uris":["https://app.example/cb","http://[::1]:5000/x"]}`, "application/json")
	if w.Code != http.StatusCreated {
		t.Fatalf("register = %d %s", w.Code, w.Body.String())
	}
	id := decode(t, w)["client_id"].(string)
	w = do(e.s.Register, "POST", "/oauth/register", `{"redirect_uris":["http://evil.example/cb"]}`, "application/json")
	wantOAuthError(t, w, http.StatusBadRequest, "invalid_redirect_uri", redirect.AnyHTTPS.Describe())

	for uri, ok := range map[string]bool{
		"https://app.example/cb": true, "http://[::1]:6000/x": true, "https://app.example/other": false,
	} {
		q := authQuery(id)
		q.Set("redirect_uri", uri)
		w := do(e.s.Authorize, "GET", "/oauth/authorize?"+q.Encode(), "", "")
		if (w.Code == http.StatusFound) != ok {
			t.Errorf("%s: %d", uri, w.Code)
		}
	}
}

// Handoff gets every good request, and never a refused one.
func TestHandoffOption(t *testing.T) {
	var got []*authserver.AuthRequest
	e := newOptEnv(t, func(c *authserver.Config[string]) {
		c.Handoff = func(w http.ResponseWriter, _ *http.Request, req *authserver.AuthRequest) {
			got = append(got, req)
			http.Redirect(w, &http.Request{}, console+"/oauth/consent?request=req_1", http.StatusSeeOther)
		}
	})
	id := e.register(t)
	w := do(e.s.Authorize, "GET", "/oauth/authorize?"+authQuery(id).Encode(), "", "")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != console+"/oauth/consent?request=req_1" ||
		w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("authorize = %d %v", w.Code, w.Header())
	}
	if len(got) != 1 || got[0].Client.ID != id || got[0].RedirectURI != cbURI || got[0].State != "st" ||
		got[0].Challenge != challenge || strings.Join(got[0].Scopes, " ") != "a:read a:work" {
		t.Fatalf("handoff got %+v", got)
	}
	bad := authQuery(id)
	bad.Set("response_type", "token")
	for _, q := range []url.Values{{"client_id": {"mcl_nope"}, "redirect_uri": {cbURI}}, bad} {
		w := do(e.s.Authorize, "GET", "/oauth/authorize?"+q.Encode(), "", "")
		if w.Code == http.StatusSeeOther {
			t.Errorf("refused request handed off: %d", w.Code)
		}
	}
	if len(got) != 1 {
		t.Errorf("handoff called %d times", len(got))
	}
	// The stored request, rebuilt, goes to Approve as usual.
	if to, err := e.s.Approve(context.Background(), got[0], "usr_1", nil, "org_1"); err != nil || !strings.HasPrefix(to, cbURI+"?code=") {
		t.Errorf("Approve = %s, %v", to, err)
	}
}

// countingRevoker records whether RevokeToken was called.
type countingRevoker struct {
	*authservertest.MemStore[string]
	calls atomic.Int32
}

func (c *countingRevoker) RevokeToken(ctx context.Context, h []byte, clientID string) (authserver.Result, error) {
	c.calls.Add(1)
	return c.MemStore.RevokeToken(ctx, h, clientID)
}

func TestRevoke(t *testing.T) {
	cr := &countingRevoker{}
	e := newOptEnv(t, func(c *authserver.Config[string]) {
		cr.MemStore = c.Store.(*authservertest.MemStore[string])
		c.Store = cr
	})
	w := do(e.s.AuthServerMetadata, "GET", "/.well-known/oauth-authorization-server", "", "")
	if got := decode(t, w)["revocation_endpoint"]; got != issuer+"/oauth/revoke" || authserver.PathRevoke != "/oauth/revoke" {
		t.Errorf("revocation_endpoint = %v", got)
	}
	a, b := e.register(t), e.register(t)
	w = e.token(exchangeForm(a, e.approve(t, a)))
	tok := decode(t, w)
	access, refresh := tok["access_token"].(string), tok["refresh_token"].(string)

	revoke := func(form url.Values, ctype string) *http.Response {
		rec := do(e.s.Revoke, "POST", "/oauth/revoke", form.Encode(), ctype)
		return rec.Result()
	}
	empty200 := func(name string, form url.Values, wantCall bool) {
		t.Helper()
		cr.calls.Store(0)
		rec := do(e.s.Revoke, "POST", "/oauth/revoke", form.Encode(), "application/x-www-form-urlencoded")
		if rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %q %v", name, rec.Code, rec.Body.String(), rec.Header())
		}
		if (cr.calls.Load() > 0) != wantCall {
			t.Errorf("%s: store called %d times", name, cr.calls.Load())
		}
	}
	empty200("unknown", url.Values{"token": {token.New("ex_mat_")}}, true)
	empty200("wrong prefix", url.Values{"token": {token.New("other_")}}, false)
	empty200("code prefix", url.Values{"token": {token.New("ex_mac_")}}, false)
	empty200("too long", url.Values{"token": {"ex_mat_" + strings.Repeat("a", 122)}}, false)
	empty200("no token", url.Values{}, false)
	empty200("bad client id", url.Values{"token": {access}, "client_id": {"nope"}}, false)
	empty200("other client", url.Values{"token": {refresh}, "client_id": {b}, "token_type_hint": {"refresh_token"}}, true)
	if !e.live(t, access) || len(e.kinds()) != 3 {
		t.Fatalf("revoked too early: live %v, events %v", e.live(t, access), e.kinds())
	}

	if res := revoke(url.Values{"token": {access}}, "application/json"); res.StatusCode != http.StatusBadRequest {
		t.Errorf("json body = %d", res.StatusCode)
	}
	wantOAuthError(t, do(e.s.Revoke, "POST", "/oauth/revoke", `{"token":"x"}`, "application/json"), http.StatusBadRequest, "invalid_request", "body must be form-encoded")
	wantOAuthError(t, do(e.s.Revoke, "POST", "/oauth/revoke", "token=x", ""), http.StatusBadRequest, "invalid_request", "body must be form-encoded")

	big := url.Values{"token": {access}, "pad": {strings.Repeat("p", 16<<10)}}
	wantOAuthError(t, do(e.s.Revoke, "POST", "/oauth/revoke", big.Encode(), "application/x-www-form-urlencoded"),
		http.StatusBadRequest, "invalid_request", "body must be form-encoded")
	if !e.live(t, access) {
		t.Fatal("a body over 16 KiB revoked the grant")
	}

	empty200("revoke", url.Values{"token": {refresh}, "client_id": {a}, "token_type_hint": {"access_token"}}, true)
	if e.live(t, access) {
		t.Error("access token still live after revoke")
	}
	wantOAuthError(t, e.token(refreshForm(a, refresh)), http.StatusBadRequest, "invalid_grant", "")
	e.mu.Lock()
	last := e.events[len(e.events)-1]
	e.mu.Unlock()
	if last.Kind != authserver.TokenRevoked || last.ClientID != a || last.UserID != "usr_1" || last.GrantID == "" || last.Kind.String() != "token_revoked" {
		t.Errorf("event = %+v", last)
	}
}

// Revoking by access token, with no client_id, revokes the whole grant.
func TestRevokeByAccessToken(t *testing.T) {
	e := newOptEnv(t, nil)
	id := e.register(t)
	tok := decode(t, e.token(exchangeForm(id, e.approve(t, id))))
	access, refresh := tok["access_token"].(string), tok["refresh_token"].(string)
	w := do(e.s.Revoke, "POST", "/oauth/revoke", url.Values{"token": {access}}.Encode(), "application/x-www-form-urlencoded; charset=utf-8")
	if w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Fatalf("revoke = %d %q", w.Code, w.Body.String())
	}
	if e.live(t, access) {
		t.Error("access token still live")
	}
	wantOAuthError(t, e.token(refreshForm(id, refresh)), http.StatusBadRequest, "invalid_grant", "")
}

// Without a Revoker, Revoke is 404 and the metadata has no revocation_endpoint.
func TestRevokeWithoutRevoker(t *testing.T) {
	e := newEnv(t)
	w := do(e.s.Revoke, "POST", "/oauth/revoke", "token=x", "application/x-www-form-urlencoded")
	if w.Code != http.StatusNotFound {
		t.Errorf("revoke = %d", w.Code)
	}
	w = do(e.s.AuthServerMetadata, "GET", "/.well-known/oauth-authorization-server", "", "")
	if strings.Contains(w.Body.String(), "revocation") {
		t.Errorf("metadata = %s", w.Body.String())
	}
}
