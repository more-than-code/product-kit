package session_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/session"
	"github.com/more-than-code/product-kit/server/session/sessiontest"
	"github.com/more-than-code/product-kit/server/token"
)

const cookieName = "__Host-test_session"

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

type touchCounter struct {
	session.Store
	touches int
}

func (s *touchCounter) Touch(ctx context.Context, id string, at time.Time) error {
	s.touches++
	return s.Store.Touch(ctx, id, at)
}

func setup(t *testing.T, mut func(*session.Config)) (*session.Manager, *clock, *touchCounter) {
	t.Helper()
	ck := &clock{t: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)}
	st := &touchCounter{Store: sessiontest.NewMemStore()}
	c := session.Config{Store: st, Prefix: "ttk_", Cookie: cookieName, Now: ck.now}
	if mut != nil {
		mut(&c)
	}
	m, err := session.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return m, ck, st
}

func issue(t *testing.T, m *session.Manager, userID string) string {
	t.Helper()
	plain, err := m.Issue(context.Background(), userID, session.IssueOptions{Label: "phone", TTL: 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	return plain
}

func withCookie(method, plain string) *http.Request {
	r := httptest.NewRequest(method, "https://api.example.test/api/thing", nil)
	r.AddCookie(&http.Cookie{Name: cookieName, Value: plain})
	return r
}

func withBearer(plain string) *http.Request {
	r := httptest.NewRequest("GET", "https://api.example.test/api/thing", nil)
	r.Header.Set("Authorization", "Bearer "+plain)
	return r
}

func resolve(t *testing.T, m *session.Manager, r *http.Request) *session.Session {
	t.Helper()
	s, err := m.Resolve(context.Background(), r)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return s
}

func TestNewRequiresStoreAndPrefix(t *testing.T) {
	if _, err := session.New(session.Config{Prefix: "ttk_"}); err == nil {
		t.Error("New accepted a nil Store")
	}
	if _, err := session.New(session.Config{Store: sessiontest.NewMemStore()}); err == nil {
		t.Error("New accepted an empty Prefix")
	}
}

func TestIssueStoresOnlyTheHash(t *testing.T) {
	m, _, st := setup(t, nil)
	plain := issue(t, m, "u1")
	if !token.WellFormed(plain, "ttk_") {
		t.Fatalf("token %q is not a ttk_ token", plain)
	}
	s, _ := st.ByTokenHash(context.Background(), token.Hash(plain))
	if s == nil || s.UserID != "u1" || s.Label != "phone" {
		t.Fatalf("stored session %+v", s)
	}
	if _, err := m.Issue(context.Background(), "u1", session.IssueOptions{}); err == nil {
		t.Error("Issue accepted a zero TTL")
	}
	if _, err := m.Issue(context.Background(), "", session.IssueOptions{TTL: time.Hour}); err == nil {
		t.Error("Issue accepted an empty user id")
	}
}

func TestCookieAndBearerResolveTheSameSession(t *testing.T) {
	m, _, _ := setup(t, nil)
	plain := issue(t, m, "u1")
	a := resolve(t, m, withCookie("GET", plain))
	b := resolve(t, m, withBearer(plain))
	if a == nil || b == nil || a.ID != b.ID || a.UserID != "u1" {
		t.Fatalf("cookie %+v, bearer %+v", a, b)
	}
	r := withBearer(plain)
	r.Header.Set("Authorization", "bearer   "+plain+" ")
	if resolve(t, m, r) == nil {
		t.Error("the Bearer scheme in lower case with extra spaces is a guest")
	}
}

func TestGuests(t *testing.T) {
	m, ck, _ := setup(t, nil)
	plain := issue(t, m, "u1")
	other := token.New("ttk_")
	cases := map[string]*http.Request{
		"no credential":         httptest.NewRequest("GET", "/", nil),
		"unknown token, bearer": withBearer(other),
		"unknown token, cookie": withCookie("GET", other),
		"malformed bearer":      withBearer("ttk_short"),
		"malformed cookie":      withCookie("GET", "ttk_short"),
		"another prefix":        withBearer(strings.Replace(plain, "ttk_", "mcp_", 1)),
		"no prefix":             withBearer(strings.TrimPrefix(plain, "ttk_")),
		"basic auth":            func() *http.Request { r := withBearer(plain); r.SetBasicAuth("u", plain); return r }(),
		"bearer with no token":  func() *http.Request { r := withBearer(""); return r }(),
		"token in another cookie": func() *http.Request {
			r := httptest.NewRequest("GET", "/", nil)
			r.AddCookie(&http.Cookie{Name: "other", Value: plain})
			return r
		}(),
	}
	for name, r := range cases {
		if s := resolve(t, m, r); s != nil {
			t.Errorf("%s: resolved %+v", name, *s)
		}
	}

	// Any other Authorization value wins over a valid cookie: no fallback.
	r := withCookie("GET", plain)
	r.Header.Set("Authorization", "Bearer "+strings.Replace(other, "ttk_", "mcp_", 1))
	if s := resolve(t, m, r); s != nil {
		t.Errorf("a cookie was read beside another bearer: %+v", *s)
	}

	// Expired exactly at its lifetime's end.
	ck.t = ck.t.Add(24 * time.Hour)
	if s := resolve(t, m, withBearer(plain)); s != nil {
		t.Errorf("an expired session resolved: %+v", *s)
	}
}

func TestRevoke(t *testing.T) {
	m, _, _ := setup(t, nil)
	ctx := context.Background()
	a, b, c := issue(t, m, "u1"), issue(t, m, "u1"), issue(t, m, "u1")
	other := issue(t, m, "u2")
	sa := resolve(t, m, withBearer(a))
	sb := resolve(t, m, withBearer(b))

	if ok, _ := m.Revoke(ctx, "u2", sa.ID); ok {
		t.Fatal("another user revoked the session")
	}
	if ok, _ := m.Revoke(ctx, "u1", ""); ok {
		t.Fatal("Revoke with an empty id reported true")
	}
	if ok, err := m.Revoke(ctx, "u1", sa.ID); err != nil || !ok {
		t.Fatalf("Revoke = %v, %v", ok, err)
	}
	if resolve(t, m, withBearer(a)) != nil {
		t.Fatal("a revoked session still resolves")
	}

	n, err := m.RevokeOthers(ctx, "u1", sb.ID)
	if err != nil || n != 1 {
		t.Fatalf("RevokeOthers = %d, %v; want 1", n, err)
	}
	if resolve(t, m, withBearer(c)) != nil || resolve(t, m, withBearer(b)) == nil || resolve(t, m, withBearer(other)) == nil {
		t.Fatal("RevokeOthers kept or removed the wrong sessions")
	}
	if n, _ := m.RevokeOthers(ctx, "", ""); n != 0 || resolve(t, m, withBearer(other)) == nil {
		t.Fatal("RevokeOthers with an empty user id removed sessions")
	}
}

func TestLastUsedIsWrittenAtMostHourly(t *testing.T) {
	m, ck, st := setup(t, nil)
	plain := issue(t, m, "u1")
	start := ck.t
	if s := resolve(t, m, withBearer(plain)); !s.LastUsedAt.Equal(start) {
		t.Fatalf("first use: LastUsedAt = %v", s.LastUsedAt)
	}
	ck.t = start.Add(time.Hour)
	resolve(t, m, withCookie("GET", plain))
	if st.touches != 1 {
		t.Fatalf("touches within the hour = %d, want 1", st.touches)
	}
	ck.t = start.Add(time.Hour + time.Second)
	s := resolve(t, m, withBearer(plain))
	if st.touches != 2 || !s.LastUsedAt.Equal(ck.t) {
		t.Fatalf("after the hour: touches = %d, LastUsedAt = %v", st.touches, s.LastUsedAt)
	}
}

func TestListIsLiveSessionsMostRecentlyUsedFirst(t *testing.T) {
	m, ck, _ := setup(t, nil)
	ctx := context.Background()
	old := issue(t, m, "u1")
	ck.t = ck.t.Add(10 * time.Minute)
	newer := issue(t, m, "u1")
	issue(t, m, "u2")
	// Expired by the time of the list, and no later Issue prunes it.
	if _, err := m.Issue(ctx, "u1", session.IssueOptions{TTL: time.Minute}); err != nil {
		t.Fatal(err)
	}
	ck.t = ck.t.Add(10 * time.Minute)
	oldS := resolve(t, m, withBearer(old)) // used now, so it leads

	got, err := m.List(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	newerS := resolve(t, m, withBearer(newer))
	if len(got) != 2 || got[0].ID != oldS.ID || got[1].ID != newerS.ID {
		t.Fatalf("List = %+v", got)
	}
	if !got[1].LastUsedAt.IsZero() {
		t.Error("a session never used has a LastUsedAt")
	}
}

func TestStartAndEnd(t *testing.T) {
	m, _, _ := setup(t, nil)
	ctx := context.Background()
	r := httptest.NewRequest("POST", "/api/login", nil)
	r.Header.Set("User-Agent", "  "+strings.Repeat("é", 400)+"  ")
	w := httptest.NewRecorder()
	if err := m.Start(ctx, w, r, "u1", 30*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %v", cookies)
	}
	c := cookies[0]
	if c.Name != cookieName || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 30*24*3600 {
		t.Errorf("cookie = %+v", c)
	}
	s := resolve(t, m, withCookie("GET", c.Value))
	if s == nil || s.Label != session.WebLabel {
		t.Fatalf("session = %+v", s)
	}
	if len(s.UserAgent) != 512 || strings.ContainsRune(s.UserAgent, '�') || s.UserAgent != strings.Repeat("é", 256) {
		t.Errorf("User-Agent kept as %d bytes", len(s.UserAgent))
	}

	w = httptest.NewRecorder()
	if err := m.End(ctx, w, s); err != nil {
		t.Fatal(err)
	}
	if got := w.Result().Cookies(); len(got) != 1 || got[0].MaxAge >= 0 || got[0].Value != "" {
		t.Errorf("End did not clear the cookie: %+v", got)
	}
	if resolve(t, m, withCookie("GET", c.Value)) != nil {
		t.Error("the session survives End")
	}
	if err := m.End(ctx, httptest.NewRecorder(), nil); err != nil {
		t.Errorf("End for a guest: %v", err)
	}

	bearerOnly, _, _ := setup(t, func(c *session.Config) { c.Cookie = "" })
	if err := bearerOnly.Start(ctx, httptest.NewRecorder(), r, "u1", time.Hour); err == nil {
		t.Error("Start with no cookie name succeeded")
	}
	plain := issue(t, bearerOnly, "u1")
	if resolve(t, bearerOnly, withCookie("GET", plain)) != nil {
		t.Error("a bearer-only manager read a cookie")
	}
}

// The table from ttd-backend test/auth.test.ts ("cross-site cookie writes",
// DD oq8h), with the cases its unit rules add.
func TestCrossSiteWrite(t *testing.T) {
	forwarded := func(r *http.Request) string {
		if h := r.Header.Get("X-Forwarded-Host-Test"); h != "" {
			return h
		}
		return r.Host
	}
	m, _, _ := setup(t, func(c *session.Config) {
		c.Origins = []string{"https://partner.example", "http://devbox:3000"}
		c.Host = forwarded
	})
	plain := issue(t, m, "u1")

	cases := []struct {
		name      string
		method    string
		host      string
		origin    []string
		forwarded string
		cross     bool
	}{
		{name: "another site", method: "POST", host: "api.tutored.test", origin: []string{"https://evil.example"}, cross: true},
		{name: "Origin null", method: "POST", host: "api.tutored.test", origin: []string{"null"}, cross: true},
		{name: "the web app, forwarded by the front end", method: "POST", host: "api.tutored.test", origin: []string{"https://app.tutored.test"}, forwarded: "app.tutored.test"},
		{name: "another site through the front end", method: "POST", host: "api.tutored.test", origin: []string{"https://evil.example"}, forwarded: "app.tutored.test", cross: true},
		{name: "no Origin (native client, server fetch)", method: "POST", host: "api.tutored.test"},
		{name: "same host", method: "DELETE", host: "api.tutored.test", origin: []string{"https://api.tutored.test"}},
		{name: "same host over http", method: "POST", host: "api.tutored.test", origin: []string{"http://api.tutored.test"}, cross: true},
		{name: "same host over http, forwarded by the front end", method: "POST", host: "api.tutored.test", origin: []string{"http://app.tutored.test"}, forwarded: "app.tutored.test", cross: true},
		{name: "same host on another scheme", method: "POST", host: "api.tutored.test", origin: []string{"ftp://api.tutored.test"}, cross: true},
		{name: "a listed http origin", method: "POST", host: "devbox:3000", origin: []string{"http://devbox:3000"}},
		{name: "same loopback host over http", method: "POST", host: "localhost:3000", origin: []string{"http://localhost:3000"}},
		{name: "same host, default port and upper case", method: "PUT", host: "api.tutored.test", origin: []string{"https://API.tutored.test:443"}},
		{name: "same host, another port", method: "PATCH", host: "api.tutored.test", origin: []string{"https://api.tutored.test:8443"}, cross: true},
		{name: "a subdomain of ours", method: "POST", host: "tutored.test", origin: []string{"https://evil.tutored.test"}, cross: true},
		{name: "our host as userinfo", method: "POST", host: "api.tutored.test", origin: []string{"https://api.tutored.test@evil.example"}, cross: true},
		{name: "a listed origin", method: "POST", host: "api.tutored.test", origin: []string{"https://partner.example"}},
		{name: "a listed origin's host on another scheme", method: "POST", host: "api.tutored.test", origin: []string{"http://partner.example"}, cross: true},
		{name: "loopback to loopback, any ports", method: "POST", host: "localhost:3000", origin: []string{"http://127.0.0.1:5173"}},
		{name: "loopback origin, real host", method: "POST", host: "api.tutored.test", origin: []string{"http://localhost:5173"}, cross: true},
		{name: "real origin, loopback host", method: "POST", host: "localhost:3000", origin: []string{"https://evil.example"}, cross: true},
		{name: "a host that starts like loopback", method: "POST", host: "localhost:3000", origin: []string{"http://localhost.evil.example"}, cross: true},
		{name: "empty Origin", method: "POST", host: "api.tutored.test", origin: []string{""}, cross: true},
		{name: "not a URL", method: "POST", host: "api.tutored.test", origin: []string{"api.tutored.test"}, cross: true},
		{name: "two Origin headers", method: "POST", host: "api.tutored.test", origin: []string{"https://api.tutored.test", "https://evil.example"}, cross: true},
		{name: "GET from another site", method: "GET", host: "api.tutored.test", origin: []string{"https://evil.example"}},
		{name: "HEAD from another site", method: "HEAD", host: "api.tutored.test", origin: []string{"https://evil.example"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := withCookie(c.method, plain)
			r.Host = c.host
			for _, o := range c.origin {
				r.Header.Add("Origin", o)
			}
			if c.forwarded != "" {
				r.Header.Set("X-Forwarded-Host-Test", c.forwarded)
			}
			if got := m.CrossSiteWrite(r); got != c.cross {
				t.Fatalf("CrossSiteWrite = %v, want %v", got, c.cross)
			}
			s, err := m.Resolve(context.Background(), r)
			if c.cross {
				if !errors.Is(err, session.ErrCrossSite) || s != nil {
					t.Fatalf("Resolve = %+v, %v; want ErrCrossSite", s, err)
				}
			} else if err != nil || s == nil {
				t.Fatalf("Resolve = %+v, %v; want the session", s, err)
			}
		})
	}

	// The check guards the cookie only: a bearer cannot be sent by another
	// site's page, and a request with no session cookie has nothing to guard.
	r := withBearer(plain)
	r.Method = "POST"
	r.Header.Set("Origin", "https://evil.example")
	if s, err := m.Resolve(context.Background(), r); err != nil || s == nil {
		t.Errorf("a cross-site bearer write: %+v, %v", s, err)
	}
	r = httptest.NewRequest("POST", "https://api.tutored.test/api/login", nil)
	r.Header.Set("Origin", "https://evil.example")
	if s, err := m.Resolve(context.Background(), r); err != nil || s != nil {
		t.Errorf("a cross-site write with no cookie: %+v, %v", s, err)
	}
}
