package signin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{
		"":                              "/",
		"/":                             "/",
		"/defects?x=1#y":                "/defects?x=1#y",
		"//evil":                        "/",
		"https://evil":                  "/",
		`/\evil`:                        "/",
		"/ok\\":                         "/",
		"evil":                          "/",
		"/a\nb":                         "/",
		"/a\tb":                         "/",
		"/a\x7fb":                       "/",
		"/%2F%2Fevil.com":               "/%2F%2Fevil.com", // stays a path on this origin
		"/" + strings.Repeat("a", 2047): "/" + strings.Repeat("a", 2047),
		"/" + strings.Repeat("a", 2048): "/",
	} {
		if got := SafeNext(in); got != want {
			t.Errorf("SafeNext(%.40q) = %.40q, want %.40q", in, got, want)
		}
	}
}

func TestSetCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	SetCookie(rec, "__Host-x_session", "v", 90*time.Minute)
	c := cookie(t, rec)
	if c.Name != "__Host-x_session" || c.Value != "v" || c.Path != "/" || c.MaxAge != 5400 || c.Domain != "" ||
		!c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie %+v", c)
	}
}

func TestClearCookie(t *testing.T) {
	for _, set := range []func(http.ResponseWriter){
		func(w http.ResponseWriter) { ClearCookie(w, "__Host-x_session") },
		func(w http.ResponseWriter) { SetCookie(w, "__Host-x_session", "v", 0) },
		func(w http.ResponseWriter) { SetCookie(w, "__Host-x_session", "v", 500*time.Millisecond) },
	} {
		rec := httptest.NewRecorder()
		set(rec)
		c := cookie(t, rec)
		if c.Value != "" || c.MaxAge != -1 || c.Path != "/" || !c.Secure || !c.HttpOnly {
			t.Fatalf("cookie %+v", c)
		}
		if !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
			t.Fatalf("Set-Cookie %q does not delete", rec.Header().Get("Set-Cookie"))
		}
	}
}

func cookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	cs := rec.Result().Cookies()
	if len(cs) != 1 {
		t.Fatalf("%d cookies", len(cs))
	}
	return cs[0]
}
