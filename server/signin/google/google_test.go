package google_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/signin/google"
)

const (
	cookieName  = "__Host-test_google"
	redirectURL = "https://app.example.test/api/auth/callback/google"
	clientID    = "client-id"
)

var ctx = context.Background()

// fakeIssuer is an OpenID provider on httptest, as Defect Drainer's tests
// use: discovery, JWKS, and a token endpoint that checks the PKCE verifier
// and returns an RS256 ID token. Nothing here talks to Google.
type fakeIssuer struct {
	srv *httptest.Server
	key *rsa.PrivateKey
	now func() time.Time

	mu   sync.Mutex
	auth map[string]authReq // code -> what the authorize URL asked for
	// mutate edits the claims of the next token (tamper cases); signWith
	// signs it with another key; omitIDToken leaves it out.
	mutate      func(map[string]any)
	signWith    *rsa.PrivateKey
	omitIDToken bool
	exchanges   int
	// wantPrompt and wantScope are what the authorize URL must ask for
	// (empty: sign-in's); offline makes it also require access_type=offline
	// and the token answer carry a refresh token. grantScope is the token
	// answer's scope field (empty: none). revokeStatus answers /revoke
	// (0: 200) with revokeError as its error code, and revoked lists the
	// tokens sent there. refreshStatus, when set, answers every refresh grant
	// with that status and no token.
	wantPrompt, wantScope string
	offline               bool
	grantScope            string
	revokeStatus          int
	revokeError           string
	revoked               []string
	refreshStatus         int
}

type authReq struct{ challenge, nonce string }

var testKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
})

func newFakeIssuer(t *testing.T, now func() time.Time) *fakeIssuer {
	t.Helper()
	f := &fakeIssuer{key: testKey(), now: now, auth: map[string]authReq{}}
	mux := http.NewServeMux()
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                f.srv.URL,
			"authorization_endpoint":                f.srv.URL + "/authorize",
			"token_endpoint":                        f.srv.URL + "/token",
			"jwks_uri":                              f.srv.URL + "/jwks",
			"revocation_endpoint":                   f.srv.URL + "/revoke",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
			"n": b64(f.key.N.Bytes()), "e": b64(big.NewInt(int64(f.key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		f.exchanges++
		w.Header().Set("Content-Type", "application/json")
		if r.PostForm.Get("grant_type") == "refresh_token" {
			if f.refreshStatus != 0 {
				w.WriteHeader(f.refreshStatus)
				return
			}
			if r.PostForm.Get("refresh_token") != "rt-1" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at-2", "token_type": "Bearer", "expires_in": 3600, "scope": f.grantScope})
			return
		}
		code := r.PostForm.Get("code")
		req, ok := f.auth[code]
		delete(f.auth, code) // codes are single use
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !ok || b64(sum[:]) != req.challenge || r.PostForm.Get("redirect_uri") != redirectURL {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		claims := map[string]any{
			"iss": f.srv.URL, "aud": clientID, "sub": "google-sub-1",
			"iat": f.now().Unix(), "exp": f.now().Add(time.Hour).Unix(),
			"nonce": req.nonce, "email": "Ada@Example.com", "email_verified": true,
			"name": "Ada L.", "picture": "https://lh3.example.test/a/photo.png",
		}
		if f.mutate != nil {
			f.mutate(claims)
		}
		body := map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600}
		if f.offline {
			body["refresh_token"] = "rt-1"
		}
		if f.grantScope != "" {
			body["scope"] = f.grantScope
		}
		if !f.omitIDToken {
			body["id_token"] = f.sign(claims)
		}
		_ = json.NewEncoder(w).Encode(body)
	})
	mux.HandleFunc("POST /revoke", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		f.revoked = append(f.revoked, r.PostForm.Get("token"))
		if f.revokeStatus != 0 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(f.revokeStatus)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": f.revokeError})
		}
	})
	return f
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (f *fakeIssuer) sign(claims map[string]any) string {
	key := f.key
	if f.signWith != nil {
		key = f.signWith
	}
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "k1"})
	c, _ := json.Marshal(claims)
	in := b64(h) + "." + b64(c)
	sum := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return in + "." + b64(sig)
}

// authorize plays the person approving at the provider: it records what the
// redirect asked for and returns a code.
func (f *fakeIssuer) authorize(t *testing.T, location string) (code, state string) {
	t.Helper()
	u, err := url.Parse(location)
	if err != nil || !strings.HasPrefix(location, f.srv.URL+"/authorize?") {
		t.Fatalf("start redirects to %q", location)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("nonce") == "" || q.Get("state") == "" {
		t.Fatalf("the authorize URL lacks PKCE S256, a nonce or a state: %s", u.RawQuery)
	}
	if q.Get("redirect_uri") != redirectURL || q.Get("client_id") != clientID || q.Get("response_type") != "code" {
		t.Fatalf("redirect_uri %q client_id %q response_type %q", q.Get("redirect_uri"), q.Get("client_id"), q.Get("response_type"))
	}
	wantPrompt, wantScope := "select_account", "openid email profile"
	if f.wantPrompt != "" {
		wantPrompt = f.wantPrompt
	}
	if f.wantScope != "" {
		wantScope = f.wantScope
	}
	if q.Get("prompt") != wantPrompt || q.Get("scope") != wantScope {
		t.Fatalf("prompt %q scope %q", q.Get("prompt"), q.Get("scope"))
	}
	if wantOffline := map[bool]string{true: "offline"}[f.offline]; q.Get("access_type") != wantOffline {
		t.Fatalf("access_type %q", q.Get("access_type"))
	}
	if strings.Contains(location, "client-secret") {
		t.Fatal("the client secret is in the redirect")
	}
	code = "code-" + q.Get("state")[:8]
	f.mu.Lock()
	f.auth[code] = authReq{challenge: q.Get("code_challenge"), nonce: q.Get("nonce")}
	f.mu.Unlock()
	return code, q.Get("state")
}

type env struct {
	t   *testing.T
	f   *fakeIssuer
	h   *google.Handshake
	now time.Time
}

func setup(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, now: time.Now().Truncate(time.Second)}
	clock := func() time.Time { return e.now }
	e.f = newFakeIssuer(t, clock)
	e.h = e.handshake(nil)
	return e
}

func (e *env) handshake(mut func(*google.Config)) *google.Handshake {
	e.t.Helper()
	c := google.Config{
		ClientID: clientID, ClientSecret: "client-secret-value", RedirectURL: redirectURL,
		Key: []byte("0123456789abcdef0123456789abcdef"), Cookie: cookieName,
		Issuer: e.f.srv.URL, Now: func() time.Time { return e.now },
	}
	if mut != nil {
		mut(&c)
	}
	h, err := google.New(c)
	if err != nil {
		e.t.Fatal(err)
	}
	return h
}

// start runs Start and the approval at the provider, and returns the
// callback request the browser would make.
func (e *env) start(o google.StartOptions) *http.Request {
	e.t.Helper()
	rec := httptest.NewRecorder()
	location, err := e.h.Start(ctx, rec, o)
	if err != nil {
		e.t.Fatalf("Start: %v", err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		e.t.Fatalf("Start set %d cookies", len(cookies))
	}
	c := cookies[0]
	if c.Name != cookieName || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" || c.MaxAge != 600 {
		e.t.Fatalf("state cookie %+v", c)
	}
	code, state := e.f.authorize(e.t, location)
	r := httptest.NewRequest("GET", "/api/auth/callback/google?code="+url.QueryEscape(code)+"&state="+url.QueryEscape(state), nil)
	r.AddCookie(&http.Cookie{Name: cookieName, Value: c.Value})
	return r
}

func (e *env) callback(r *http.Request) (*google.Result, error) {
	e.t.Helper()
	rec := httptest.NewRecorder()
	res, err := e.h.Callback(ctx, rec, r)
	cleared := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == cookieName && c.MaxAge < 0 && c.Value == "" {
			cleared = true
		}
	}
	if !cleared {
		e.t.Error("the callback did not clear the state cookie")
	}
	return res, err
}

func wantErr(t *testing.T, res *google.Result, err, want error) {
	t.Helper()
	if !errors.Is(err, want) || res != nil {
		t.Fatalf("Callback = %+v, %v; want %v", res, err, want)
	}
}

func setQuery(r *http.Request, key, value string) {
	q := r.URL.Query()
	q.Set(key, value)
	r.URL.RawQuery = q.Encode()
}

func cookieValue(r *http.Request) string {
	c, _ := r.Cookie(cookieName)
	return c.Value
}

func setCookie(r *http.Request, value string) {
	r.Header.Del("Cookie")
	r.AddCookie(&http.Cookie{Name: cookieName, Value: value})
}

func TestNewChecksConfig(t *testing.T) {
	good := google.Config{ClientID: "id", ClientSecret: "secret", RedirectURL: redirectURL, Key: make([]byte, 32), Cookie: cookieName}
	if _, err := google.New(good); err != nil {
		t.Fatalf("New: %v", err)
	}
	for name, mut := range map[string]func(*google.Config){
		"no client id":      func(c *google.Config) { c.ClientID = "" },
		"no client secret":  func(c *google.Config) { c.ClientSecret = "" },
		"short key":         func(c *google.Config) { c.Key = make([]byte, 31) },
		"no cookie":         func(c *google.Config) { c.Cookie = "" },
		"relative redirect": func(c *google.Config) { c.RedirectURL = "/api/auth/callback/google" },
		"odd scheme":        func(c *google.Config) { c.RedirectURL = "javascript://app.example.test/x" },
	} {
		c := good
		mut(&c)
		if _, err := google.New(c); err == nil {
			t.Errorf("%s: New succeeded", name)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	e := setup(t)
	res, err := e.callback(e.start(google.StartOptions{Next: "/study?deck=1", Data: "age=1"}))
	if err != nil {
		t.Fatal(err)
	}
	want := account.Identity{
		Provider: "google", Subject: "google-sub-1", Email: "Ada@Example.com", EmailVerified: true,
		Label: "Ada@Example.com", Name: "Ada L.", Picture: "https://lh3.example.test/a/photo.png",
	}
	if res.Identity != want {
		t.Errorf("identity = %+v", res.Identity)
	}
	if res.Next != "/study?deck=1" || res.Data != "age=1" {
		t.Errorf("next %q data %q", res.Next, res.Data)
	}
}

func TestNextIsMadeSafe(t *testing.T) {
	e := setup(t)
	for _, next := range []string{"https://evil.example/", "//evil.example", `/\evil.example`, ""} {
		res, err := e.callback(e.start(google.StartOptions{Next: next}))
		if err != nil || res.Next != "/" {
			t.Errorf("next %q came back as %q, %v", next, res.Next, err)
		}
	}
	if _, err := e.h.Start(ctx, httptest.NewRecorder(), google.StartOptions{Data: strings.Repeat("a", 257)}); err == nil {
		t.Error("Start accepted 257 bytes of Data")
	}
}

// An unverified address is returned as such: package account refuses it.
func TestUnverifiedAddressIsReportedNotRefused(t *testing.T) {
	e := setup(t)
	e.f.mutate = func(c map[string]any) { c["email_verified"] = false }
	res, err := e.callback(e.start(google.StartOptions{}))
	if err != nil || res.Identity.EmailVerified || res.Identity.Email == "" {
		t.Fatalf("Callback = %+v, %v", res, err)
	}
}

// Only for a mailbox Google runs may its word open an existing account.
func TestHostsMailbox(t *testing.T) {
	for name, c := range map[string]struct {
		email    string
		verified bool
		hd       string
		want     bool
	}{
		"Gmail":                       {"Ada@Gmail.com", true, "", true},
		"Google Workspace":            {"ada@corp.example", true, "corp.example", true},
		"a second Workspace domain":   {"ada@brand.example", true, "corp.example", true},
		"Workspace, not verified":     {"ada@corp.example", false, "corp.example", false},
		"an outside address":          {"ada@example.com", true, "", false},
		"Gmail in a longer domain":    {"ada@gmail.com.example", true, "", false},
		"a domain that ends in Gmail": {"ada@notgmail.com", true, "", false},
	} {
		e, app := setup(t), newAppIssuer(t)
		set := func(cl map[string]any) {
			cl["email"], cl["email_verified"] = c.email, c.verified
			if c.hd != "" {
				cl["hd"] = c.hd
			}
		}
		e.f.mutate = set
		res, err := e.callback(e.start(google.StartOptions{}))
		if err != nil || res.Identity.HostsMailbox != c.want || res.Identity.Label != c.email {
			t.Errorf("%s: Callback = %+v, %v; want HostsMailbox %v", name, res, err, c.want)
		}
		if id, err := app.verifier().Verify(ctx, app.token(set)); err != nil || id.HostsMailbox != c.want || id.Label != c.email {
			t.Errorf("%s: Verify = %+v, %v; want HostsMailbox %v", name, id, err, c.want)
		}
	}
}

func TestClaimsAreBounded(t *testing.T) {
	e := setup(t)
	for picture, want := range map[string]string{
		"http://lh3.example.test/a.png":                         "",
		"javascript:alert(1)":                                   "",
		"https://lh3.example.test/" + strings.Repeat("a", 3000): "",
		"https://lh3.example.test/a.png":                        "https://lh3.example.test/a.png",
	} {
		e.f.mutate = func(c map[string]any) { c["picture"] = picture; c["name"] = "  " + strings.Repeat("é", 2000) + "  " }
		res, err := e.callback(e.start(google.StartOptions{}))
		if err != nil {
			t.Fatal(err)
		}
		if res.Identity.Picture != want {
			t.Errorf("picture %.40q kept as %.40q", picture, res.Identity.Picture)
		}
		if res.Identity.Name != strings.Repeat("é", 1024) {
			t.Errorf("name kept as %d bytes", len(res.Identity.Name))
		}
	}
}

func TestTokenRefusals(t *testing.T) {
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		set  func(f *fakeIssuer)
		want error
	}{
		{"wrong audience", func(f *fakeIssuer) { f.mutate = func(c map[string]any) { c["aud"] = "another-client" } }, google.ErrToken},
		{"wrong issuer", func(f *fakeIssuer) { f.mutate = func(c map[string]any) { c["iss"] = "https://evil.example" } }, google.ErrToken},
		{"expired token", func(f *fakeIssuer) {
			f.mutate = func(c map[string]any) { c["exp"] = f.now().Add(-time.Minute).Unix() }
		}, google.ErrToken},
		{"signed by another key", func(f *fakeIssuer) { f.signWith = other }, google.ErrToken},
		{"no subject", func(f *fakeIssuer) { f.mutate = func(c map[string]any) { delete(c, "sub") } }, google.ErrToken},
		{"no ID token", func(f *fakeIssuer) { f.omitIDToken = true }, google.ErrToken},
		{"wrong nonce", func(f *fakeIssuer) { f.mutate = func(c map[string]any) { c["nonce"] = "another-sign-in" } }, google.ErrNonce},
		{"no nonce", func(f *fakeIssuer) { f.mutate = func(c map[string]any) { delete(c, "nonce") } }, google.ErrNonce},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := setup(t)
			c.set(e.f)
			res, err := e.callback(e.start(google.StartOptions{}))
			wantErr(t, res, err, c.want)
		})
	}
}

func TestStateRefusals(t *testing.T) {
	e := setup(t)

	t.Run("replay: the callback again, the cookie cleared", func(t *testing.T) {
		r := e.start(google.StartOptions{})
		if _, err := e.callback(r); err != nil {
			t.Fatal(err)
		}
		replay := httptest.NewRequest("GET", r.URL.String(), nil)
		res, err := e.callback(replay)
		wantErr(t, res, err, google.ErrState)
	})

	t.Run("replay: the callback again with the old cookie", func(t *testing.T) {
		r := e.start(google.StartOptions{})
		if _, err := e.callback(r); err != nil {
			t.Fatal(err)
		}
		// A browser that kept the cookie anyway: the provider's code is spent.
		res, err := e.callback(r)
		wantErr(t, res, err, google.ErrExchange)
	})

	t.Run("expired state", func(t *testing.T) {
		r := e.start(google.StartOptions{})
		e.now = e.now.Add(google.StateTTL)
		before := e.f.exchanges
		res, err := e.callback(r)
		wantErr(t, res, err, google.ErrState)
		if e.f.exchanges != before {
			t.Error("the code was exchanged for an expired state")
		}
	})

	t.Run("no cookie", func(t *testing.T) {
		r := e.start(google.StartOptions{})
		r.Header.Del("Cookie")
		res, err := e.callback(r)
		wantErr(t, res, err, google.ErrState)
	})

	t.Run("state parameter of another sign-in", func(t *testing.T) {
		mine := e.start(google.StartOptions{})
		theirs := e.start(google.StartOptions{})
		// Login CSRF: the attacker's code and state, the victim's cookie.
		setCookie(theirs, cookieValue(mine))
		before := e.f.exchanges
		res, err := e.callback(theirs)
		wantErr(t, res, err, google.ErrState)
		if e.f.exchanges != before {
			t.Error("the code was exchanged before the state was checked")
		}
	})

	t.Run("missing state parameter", func(t *testing.T) {
		r := e.start(google.StartOptions{})
		setQuery(r, "state", "")
		res, err := e.callback(r)
		wantErr(t, res, err, google.ErrState)
	})

	t.Run("tampered cookie", func(t *testing.T) {
		r := e.start(google.StartOptions{Next: "/study"})
		payload, sig, _ := strings.Cut(cookieValue(r), ".")
		raw, _ := base64.RawURLEncoding.DecodeString(payload)
		forged := b64([]byte(strings.Replace(string(raw), "/study", "/admin", 1)))
		for name, v := range map[string]string{
			"edited payload": forged + "." + sig,
			"no signature":   payload,
			"empty":          "",
			"garbage":        "not-a-state",
			"huge":           strings.Repeat("a", 5000) + "." + sig,
		} {
			setCookie(r, v)
			res, err := e.callback(r)
			if !errors.Is(err, google.ErrState) || res != nil {
				t.Errorf("%s: %+v, %v", name, res, err)
			}
		}
	})

	t.Run("cookie signed with another key or for another cookie name", func(t *testing.T) {
		r := e.start(google.StartOptions{})
		for name, h := range map[string]*google.Handshake{
			"another key":  e.handshake(func(c *google.Config) { c.Key = []byte("another-key-another-key-another-key") }),
			"another name": e.handshake(func(c *google.Config) { c.Cookie = "__Host-other_google" }),
		} {
			req := httptest.NewRequest("GET", r.URL.String(), nil)
			req.AddCookie(&http.Cookie{Name: cookieName, Value: cookieValue(r)})
			req.AddCookie(&http.Cookie{Name: "__Host-other_google", Value: cookieValue(r)})
			res, err := h.Callback(ctx, httptest.NewRecorder(), req)
			if !errors.Is(err, google.ErrState) || res != nil {
				t.Errorf("%s: %+v, %v", name, res, err)
			}
		}
	})
}

func TestDeniedAndExchangeFailures(t *testing.T) {
	e := setup(t)

	r := e.start(google.StartOptions{})
	setQuery(r, "error", "access_denied")
	res, err := e.callback(r)
	wantErr(t, res, err, google.ErrDenied)

	r = e.start(google.StartOptions{})
	setQuery(r, "code", "")
	res, err = e.callback(r)
	wantErr(t, res, err, google.ErrExchange)

	r = e.start(google.StartOptions{})
	setQuery(r, "code", "a-code-the-provider-never-issued")
	res, err = e.callback(r)
	wantErr(t, res, err, google.ErrExchange)
}

func TestUnavailableProvider(t *testing.T) {
	e := setup(t)
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	h := e.handshake(func(c *google.Config) { c.Issuer = down.URL })
	rec := httptest.NewRecorder()
	if _, err := h.Start(ctx, rec, google.StartOptions{}); !errors.Is(err, google.ErrUnavailable) {
		t.Fatalf("Start = %v", err)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Error("a failed Start set a cookie")
	}
}

// The identity goes to package account as is.
func TestIdentityFeedsAccount(t *testing.T) {
	e := setup(t)
	res, err := e.callback(e.start(google.StartOptions{}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Identity.Provider != google.Provider {
		t.Errorf("provider = %q", res.Identity.Provider)
	}
	if email, ok := account.NormalEmail(res.Identity.Email); !ok || email != "ada@example.com" {
		t.Errorf("the address does not normalise: %q", res.Identity.Email)
	}
}

const gmailRead = "https://www.googleapis.com/auth/gmail.readonly"

// connect is setup with a handshake that asks for Gmail read access offline.
func connect(t *testing.T) *env {
	t.Helper()
	e := setup(t)
	e.f.wantPrompt, e.f.wantScope, e.f.offline = "consent select_account", "openid email profile "+gmailRead, true
	e.f.grantScope = "openid " + gmailRead + " https://www.googleapis.com/auth/userinfo.email"
	e.h = e.handshake(func(c *google.Config) { c.Scopes, c.Offline = []string{gmailRead}, true })
	return e
}

func TestNewChecksScopes(t *testing.T) {
	for _, bad := range []string{"", "a b", "a\tb"} {
		c := google.Config{ClientID: "id", ClientSecret: "secret", RedirectURL: redirectURL, Key: make([]byte, 32), Cookie: cookieName, Scopes: []string{bad}}
		if _, err := google.New(c); err == nil {
			t.Errorf("scope %q: New succeeded", bad)
		}
	}
}

func TestSignInReturnsNoToken(t *testing.T) {
	e := setup(t)
	res, err := e.callback(e.start(google.StartOptions{}))
	if err != nil || res.Token != nil {
		t.Fatalf("Callback = %+v, %v; want no token", res, err)
	}
}

func TestOfflineScopesReturnTheToken(t *testing.T) {
	e := connect(t)
	res, err := e.callback(e.start(google.StartOptions{Next: "/settings"}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Identity.Subject != "google-sub-1" || res.Next != "/settings" {
		t.Errorf("identity %+v next %q", res.Identity, res.Next)
	}
	tok := res.Token
	if tok == nil || tok.AccessToken != "at" || tok.RefreshToken != "rt-1" || !tok.Expiry.After(time.Now()) {
		t.Fatalf("token = %+v", tok)
	}
	if !slices.Contains(tok.Scopes, gmailRead) || len(tok.Scopes) != 3 {
		t.Errorf("scopes = %v", tok.Scopes)
	}
}

func TestScopeNotGrantedIsRefused(t *testing.T) {
	e := connect(t)
	e.f.grantScope = "openid https://www.googleapis.com/auth/userinfo.email"
	res, err := e.callback(e.start(google.StartOptions{}))
	wantErr(t, res, err, google.ErrScope)
	e.f.grantScope = ""
	res, err = e.callback(e.start(google.StartOptions{}))
	wantErr(t, res, err, google.ErrScope)
}

func TestRefresh(t *testing.T) {
	e := connect(t)
	tok, err := e.h.Refresh(ctx, "rt-1")
	if err != nil || tok.AccessToken != "at-2" || tok.RefreshToken != "rt-1" || !slices.Contains(tok.Scopes, gmailRead) {
		t.Fatalf("Refresh = %+v, %v", tok, err)
	}
	for _, bad := range []string{"", "rt-gone"} {
		if tok, err := e.h.Refresh(ctx, bad); !errors.Is(err, google.ErrRefresh) || tok != nil {
			t.Errorf("Refresh(%q) = %+v, %v", bad, tok, err)
		}
		if err != nil && strings.Contains(err.Error(), "rt-") {
			t.Errorf("the error carries the token: %v", err)
		}
	}
}

// A passing failure must not read as a lost grant: the product would drop
// a connection that still works.
func TestRefreshPassingFailureIsUnavailable(t *testing.T) {
	e := connect(t)
	e.f.refreshStatus = http.StatusServiceUnavailable
	if tok, err := e.h.Refresh(ctx, "rt-1"); !errors.Is(err, google.ErrUnavailable) || tok != nil {
		t.Errorf("Refresh on a 503 = %+v, %v; want ErrUnavailable", tok, err)
	}
	e.f.refreshStatus = 0
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if tok, err := e.h.Refresh(cancelled, "rt-1"); !errors.Is(err, google.ErrUnavailable) || tok != nil {
		t.Errorf("Refresh with a cancelled context = %+v, %v; want ErrUnavailable", tok, err)
	}
}

func TestRevoke(t *testing.T) {
	e := connect(t)
	for _, c := range []struct {
		status int
		code   string
		want   error
	}{
		{0, "", nil},
		{http.StatusBadRequest, "invalid_token", nil}, // Google no longer holds it
		{http.StatusBadRequest, "invalid_request", google.ErrRevoke},
		{http.StatusServiceUnavailable, "", google.ErrRevoke},
	} {
		e.f.revokeStatus, e.f.revokeError = c.status, c.code
		if err := e.h.Revoke(ctx, "rt-1"); !errors.Is(err, c.want) {
			t.Errorf("status %d %q: Revoke = %v, want %v", c.status, c.code, err, c.want)
		}
	}
	if len(e.f.revoked) != 4 || e.f.revoked[0] != "rt-1" {
		t.Errorf("revoked %v", e.f.revoked)
	}
	if err := e.h.Revoke(ctx, ""); !errors.Is(err, google.ErrRevoke) || len(e.f.revoked) != 4 {
		t.Errorf("Revoke of an empty token = %v, sent %v", err, e.f.revoked)
	}
}
