package console

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/more-than-code/product-kit/server/webui"
)

// The alias must answer exactly as webui does.
func TestAliasMatchesWebui(t *testing.T) {
	build := fstest.MapFS{
		"index.html":                         {Data: []byte("<!doctype html>")},
		"privacy.html":                       {Data: []byte("privacy")},
		"_app/immutable/entry/start.Ab12.js": {Data: []byte("x")},
	}
	opt := Options{Prerendered: true, ImmutableCacheControl: "public, max-age=31536000, s-maxage=31536000, immutable"}
	redirect, err := Redirect("https://app.example")
	if err != nil {
		t.Fatal(err)
	}
	wantRedirect, _ := webui.Redirect("https://app.example")
	alias := ByHost(map[string]http.Handler{"app.example": Handler(build, opt)}, redirect)
	want := webui.ByHost(map[string]http.Handler{"app.example": webui.Handler(build, opt)}, wantRedirect)

	for _, c := range []struct{ host, path string }{
		{"app.example", "/"},
		{"app.example", "/privacy"},
		{"app.example", "/some/page"},
		{"app.example", "/_app/immutable/entry/start.Ab12.js"},
		{"app.example", "/_app/missing.js"},
		{"example.com", "/old?x=1"},
	} {
		got, exp := serve(alias, c.host, c.path), serve(want, c.host, c.path)
		if got.Code != exp.Code || got.Body.String() != exp.Body.String() ||
			got.Header().Get("Cache-Control") != exp.Header().Get("Cache-Control") ||
			got.Header().Get("Location") != exp.Header().Get("Location") {
			t.Errorf("%s%s: alias %d %q %v, webui %d %q %v", c.host, c.path,
				got.Code, got.Body, got.Header(), exp.Code, exp.Body, exp.Header())
		}
	}
	if _, err := Redirect("https://app.example/path"); err == nil {
		t.Error("Redirect accepted an origin with a path")
	}
}

func serve(h http.Handler, host, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Host = host
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
