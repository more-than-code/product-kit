package github_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/signin/github"
	"github.com/more-than-code/product-kit/server/signin/github/githubtest"
)

const (
	cookie   = "__Host-app_github"
	callback = "https://app.example/auth/github/callback"
)

var key = []byte(strings.Repeat("k", 32))

func config(web string) github.Config {
	return github.Config{ClientID: githubtest.ClientID, ClientSecret: githubtest.ClientSecret,
		RedirectURL: callback, Key: key, Cookie: cookie, WebURL: web, APIURL: web}
}

func handshake(t *testing.T, c github.Config) *github.Handshake {
	t.Helper()
	h, err := github.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// start is a browser on the product's start route: where it is sent, and the cookie it keeps.
func start(t *testing.T, h *github.Handshake, o github.StartOptions) (string, *http.Cookie) {
	t.Helper()
	w := httptest.NewRecorder()
	to, err := h.Start(w, o)
	if err != nil {
		t.Fatal(err)
	}
	cs := w.Result().Cookies()
	if len(cs) != 1 || cs[0].Name != cookie || !cs[0].Secure || !cs[0].HttpOnly || cs[0].SameSite != http.SameSiteLaxMode || cs[0].MaxAge != 600 {
		t.Fatalf("state cookie: %+v", cs)
	}
	return to, cs[0]
}

// finish is the browser on the callback, with its cookie unless c is nil.
func finish(t *testing.T, h *github.Handshake, to string, c *http.Cookie) (*github.Result, error) {
	t.Helper()
	r := httptest.NewRequest("GET", to, nil)
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	res, err := h.Callback(t.Context(), w, r)
	if cs := w.Result().Cookies(); len(cs) != 1 || cs[0].Name != cookie || cs[0].MaxAge >= 0 || cs[0].Value != "" {
		t.Errorf("the callback did not clear the state cookie: %+v", cs)
	}
	if (res == nil) != (err != nil) {
		t.Errorf("Callback = %v, %v", res, err)
	}
	return res, err
}

func refused(t *testing.T, h *github.Handshake, to string, c *http.Cookie, want error) {
	t.Helper()
	if _, err := finish(t, h, to, c); !errors.Is(err, want) {
		t.Errorf("Callback = %v, want %v", err, want)
	}
}

func TestSignIn(t *testing.T) {
	gh := githubtest.New(t)
	h := handshake(t, config(gh.URL))
	to, c := start(t, h, github.StartOptions{Next: "/projects?x=1", Data: "note"})
	u, _ := url.Parse(to)
	if q := u.Query(); q.Get("redirect_uri") != callback || q.Get("allow_signup") != "false" || q.Get("prompt") != "select_account" || q.Has("scope") || strings.Contains(to, githubtest.ClientSecret) {
		t.Errorf("GitHub's URL: %s", to)
	}
	back := gh.Approve(t, to, 101, "Alice-1")
	res, err := finish(t, h, back, c)
	if err != nil {
		t.Fatal(err)
	}
	if *res != (github.Result{ID: 101, Login: "Alice-1", Next: "/projects?x=1", Data: "note"}) || res.Subject() != "101" {
		t.Errorf("Result = %+v", res)
	}
	// GitHub gives a code once, so the same callback with a kept cookie is refused too.
	refused(t, h, back, c, github.ErrExchange)
	refused(t, h, back, nil, github.ErrState)

	// A renamed account is the same id.
	to, c = start(t, h, github.StartOptions{Next: "https://evil.example/"})
	if res, err := finish(t, h, gh.Approve(t, to, 101, "alice_acme"), c); err != nil || res.ID != 101 || res.Login != "alice_acme" || res.Next != "/" {
		t.Errorf("after a rename: %+v, %v", res, err)
	}
}

func TestEmail(t *testing.T) {
	gh := githubtest.New(t)
	cfg := config(gh.URL)
	cfg.Email = true
	h := handshake(t, cfg)
	signIn := func(h *github.Handshake) *github.Result {
		t.Helper()
		to, c := start(t, h, github.StartOptions{})
		res, err := finish(t, h, gh.Approve(t, to, 101, "Alice-1"), c)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	to, _ := start(t, h, github.StartOptions{})
	if u, _ := url.Parse(to); u.Query().Get("scope") != "user:email" {
		t.Errorf("GitHub's URL: %s", to)
	}

	other := githubtest.Email{Email: "old@example.com", Verified: true}
	gh.SetEmails(101, other, githubtest.Email{Email: "Alice@example.com", Primary: true, Verified: true})
	res := signIn(h)
	if res.Email != "Alice@example.com" {
		t.Errorf("Email = %q", res.Email)
	}
	if want := (account.Identity{Provider: "github", Subject: "101", Email: "Alice@example.com", EmailVerified: true, Name: "Alice-1", Label: "Alice-1"}); res.Identity() != want {
		t.Errorf("Identity = %+v", res.Identity())
	}
	// Not asked for: not read.
	if res := signIn(handshake(t, config(gh.URL))); res.Email != "" {
		t.Errorf("without Config.Email the address is %q", res.Email)
	}

	// Another verified address never stands in for a primary one GitHub has not verified.
	for name, emails := range map[string][]githubtest.Email{
		"primary not verified": {other, {Email: "alice@example.com", Primary: true}},
		"no primary":           {other},
		"no address":           nil,
	} {
		gh.SetEmails(101, emails...)
		if res := signIn(h); res.Email != "" || res.ID != 101 || res.Identity().EmailVerified {
			t.Errorf("%s: %+v", name, res)
		}
	}
}

// TestEmailAnswers: what GitHub grants and answers decides, not what was asked.
func TestEmailAnswers(t *testing.T) {
	const alice = `[{"email":"alice@example.com","primary":true,"verified":true}]`
	for name, a := range map[string]struct {
		scope  string
		status int
		emails string
		want   string
		err    error
	}{
		"granted":            {"user:email", 200, alice, "alice@example.com", nil},
		"wider":              {"repo,user", 200, alice, "alice@example.com", nil},
		"withheld":           {"", 200, alice, "", nil},
		"another permission": {"user:follow", 200, alice, "", nil},
		"rate limited":       {"user:email", 403, `{"message":"limit"}`, "", github.ErrUnavailable},
		"down":               {"user:email", 500, ``, "", github.ErrUnavailable},
		"not a list":         {"user:email", 200, `{"email":"alice@example.com"}`, "", github.ErrUnavailable},
		"endless":            {"user:email", 200, `[{"email":"` + strings.Repeat("a", 70<<10) + `"}]`, "", github.ErrUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/user":
					w.Write([]byte(`{"id":4,"login":"alice"}`)) //nolint:errcheck
				case "/user/emails":
					w.WriteHeader(a.status)
					w.Write([]byte(a.emails)) //nolint:errcheck
				default:
					w.Write([]byte(`{"access_token":"gho_x","token_type":"bearer","scope":"` + a.scope + `"}`)) //nolint:errcheck
				}
			}))
			defer srv.Close()
			cfg := config(srv.URL)
			cfg.Email = true
			h := handshake(t, cfg)
			to, c := start(t, h, github.StartOptions{})
			u, _ := url.Parse(to)
			res, err := finish(t, h, callback+"?code=x&state="+u.Query().Get("state"), c)
			if !errors.Is(err, a.err) || (err == nil && (res.Email != a.want || res.ID != 4)) {
				t.Errorf("Callback = %+v, %v", res, err)
			}
		})
	}
}

func TestState(t *testing.T) {
	gh := githubtest.New(t)
	now := time.Now()
	cfg := config(gh.URL)
	cfg.Now = func() time.Time { return now }
	h := handshake(t, cfg)
	to, c := start(t, h, github.StartOptions{})
	back := gh.Approve(t, to, 101, "alice")

	_, other := start(t, h, github.StartOptions{})
	refused(t, h, back, other, github.ErrState) // another sign-in's cookie
	refused(t, h, callback+"?code=x", c, github.ErrState)
	payload, sig, _ := strings.Cut(c.Value, ".")
	for _, v := range []string{"", payload, payload + ".", payload + "." + sig[:len(sig)-2] + "AA", "A" + payload + "." + sig, strings.Repeat("a", 5000)} {
		refused(t, h, back, &http.Cookie{Name: cookie, Value: v}, github.ErrState)
	}

	// A cookie signed with another key, or for another cookie name, is not this product's.
	for _, change := range []func(*github.Config){
		func(c *github.Config) { c.Key = []byte(strings.Repeat("x", 32)) },
		func(c *github.Config) { c.Cookie = "__Host-other" },
	} {
		cfg := cfg
		change(&cfg)
		w := httptest.NewRecorder()
		to, err := handshake(t, cfg).Start(w, github.StartOptions{})
		if err != nil {
			t.Fatal(err)
		}
		refused(t, h, gh.Approve(t, to, 101, "alice"), &http.Cookie{Name: cookie, Value: w.Result().Cookies()[0].Value}, github.ErrState)
	}

	now = now.Add(github.StateTTL - time.Second)
	if _, err := finish(t, h, back, c); err != nil { // none of the refusals used the code
		t.Errorf("just before the state expires: %v", err)
	}
	now = now.Add(time.Second)
	refused(t, h, back, c, github.ErrState)
}

func TestDeniedAndRefused(t *testing.T) {
	gh := githubtest.New(t)
	h := handshake(t, config(gh.URL))
	to, c := start(t, h, github.StartOptions{})
	u, _ := url.Parse(to)
	with := func(q string) string { return callback + "?state=" + u.Query().Get("state") + q }
	refused(t, h, with("&error=access_denied"), c, github.ErrDenied)
	refused(t, h, with(""), c, github.ErrDenied)
	// A fault in how the app is set up is not the person saying no.
	for _, e := range []string{"redirect_uri_mismatch", "application_suspended", "unknown"} {
		refused(t, h, with("&error="+e), c, github.ErrExchange)
	}
	refused(t, h, with("&code=unknown"), c, github.ErrExchange)
	refused(t, h, with("&code="+strings.Repeat("a", 201)), c, github.ErrExchange)

	// A code given to one sign-in does not finish another: PKCE.
	stolen, _ := url.Parse(gh.Approve(t, to, 101, "alice"))
	to2, c2 := start(t, h, github.StartOptions{})
	u2, _ := url.Parse(to2)
	refused(t, h, callback+"?state="+u2.Query().Get("state")+"&code="+stolen.Query().Get("code"), c2, github.ErrExchange)

	cfg := config(gh.URL)
	cfg.ClientSecret = "wrong"
	h = handshake(t, cfg)
	to, c = start(t, h, github.StartOptions{})
	refused(t, h, gh.Approve(t, to, 101, "alice"), c, github.ErrExchange)

	if _, err := h.Start(httptest.NewRecorder(), github.StartOptions{Data: strings.Repeat("a", 257)}); err == nil {
		t.Error("Start took a Data over 256 bytes")
	}
}

// TestUnavailable: GitHub down, or answering what it never should.
func TestUnavailable(t *testing.T) {
	gh := githubtest.New(t)
	h := handshake(t, config(gh.URL))
	to, c := start(t, h, github.StartOptions{})
	back := gh.Approve(t, to, 101, "alice")
	gh.Close()
	refused(t, h, back, c, github.ErrUnavailable)

	const okToken = `{"access_token":"gho_x","token_type":"bearer"}`
	for name, a := range map[string]struct {
		tokenStatus int
		token       string
		userStatus  int
		user        string
	}{
		"exchange 500":   {500, `{}`, 200, `{}`},
		"exchange 429":   {429, `{}`, 200, `{}`},
		"no token":       {200, `{}`, 200, `{"id":1,"login":"a"}`},
		"not JSON":       {200, `<html>`, 200, `{"id":1,"login":"a"}`},
		"user 401":       {200, okToken, 401, `{"id":1,"login":"a"}`},
		"user 500":       {200, okToken, 500, ``},
		"no id":          {200, okToken, 200, `{"login":"alice"}`},
		"id 0":           {200, okToken, 200, `{"id":0,"login":"alice"}`},
		"negative id":    {200, okToken, 200, `{"id":-4,"login":"alice"}`},
		"id as text":     {200, okToken, 200, `{"id":"4","login":"alice"}`},
		"no login":       {200, okToken, 200, `{"id":4}`},
		"login is HTML":  {200, okToken, 200, `{"id":4,"login":"<b>"}`},
		"endless answer": {200, okToken, 200, `{"x":"` + strings.Repeat("a", 70<<10) + `","id":4,"login":"alice"}`},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/user" {
					w.WriteHeader(a.userStatus)
					w.Write([]byte(a.user)) //nolint:errcheck
					return
				}
				w.WriteHeader(a.tokenStatus)
				w.Write([]byte(a.token)) //nolint:errcheck
			}))
			defer srv.Close()
			h := handshake(t, config(srv.URL))
			to, c := start(t, h, github.StartOptions{})
			u, _ := url.Parse(to)
			refused(t, h, callback+"?code=x&state="+u.Query().Get("state"), c, github.ErrUnavailable)
		})
	}
}

// TestErrorsSayNothing: no error holds the code, the state or a token.
func TestErrorsSayNothing(t *testing.T) {
	gh := githubtest.New(t)
	h := handshake(t, config(gh.URL))
	to, c := start(t, h, github.StartOptions{})
	back := gh.Approve(t, to, 101, "alice")
	r := httptest.NewRequest("GET", back, nil)
	r.AddCookie(c)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := h.Callback(ctx, httptest.NewRecorder(), r)
	if err == nil || err.Error() != "github sign-in: unavailable" {
		t.Errorf("Callback of a cancelled request = %v", err)
	}
}

func TestNew(t *testing.T) {
	good := config("")
	h := handshake(t, good)
	if to, _ := start(t, h, github.StartOptions{}); !strings.HasPrefix(to, "https://github.com/login/oauth/authorize?") {
		t.Errorf("GitHub's URL: %s", to)
	}
	for name, change := range map[string]func(*github.Config){
		"no client id": func(c *github.Config) { c.ClientID = "" },
		"no secret":    func(c *github.Config) { c.ClientSecret = "" },
		"short key":    func(c *github.Config) { c.Key = key[:31] },
		"no cookie":    func(c *github.Config) { c.Cookie = "" },
		"relative":     func(c *github.Config) { c.RedirectURL = "/auth/github/callback" },
		"web alone":    func(c *github.Config) { c.WebURL = "https://github.example" },
		"api alone":    func(c *github.Config) { c.APIURL = "https://github.example/api/v3" },
		"slash at end": func(c *github.Config) {
			c.WebURL, c.APIURL = "https://github.example/", "https://github.example/api/v3"
		},
		"not an http URL": func(c *github.Config) { c.WebURL, c.APIURL = "github.example", "github.example" },
	} {
		c := good
		change(&c)
		if _, err := github.New(c); err == nil {
			t.Errorf("%s: New took it", name)
		} else if strings.Contains(err.Error(), githubtest.ClientSecret) {
			t.Errorf("%s: the error holds the secret", name)
		}
	}
}
