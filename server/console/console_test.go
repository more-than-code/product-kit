package console

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const indexHTML = "<!doctype html><title>console</title>"

func build() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                         {Data: []byte(indexHTML)},
		"favicon.svg":                        {Data: []byte("<svg/>")},
		"manifest.webmanifest":               {Data: []byte("{}")},
		"_app/version.json":                  {Data: []byte(`{"version":"1"}`)},
		"_app/immutable/entry/start.Ab12.js": {Data: []byte("console.log(2)")},
		"_app/immutable/assets/app.Cd34.css": {Data: []byte("body{}")},
		".env":                               {Data: []byte("secret")},
		"repos/.hidden":                      {Data: []byte("secret")},
		"_app/.x.js":                         {Data: []byte("secret")},
	}
}

var policy = http.Header{
	"Content-Security-Policy": {"frame-ancestors 'none'"},
	"Referrer-Policy":         {"no-referrer"},
}

func serve(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func wantPolicy(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	h := rec.Header()
	if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != "frame-ancestors 'none'" ||
		h.Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("policy headers %v", h)
	}
}

func TestFiles(t *testing.T) {
	h := Handler(build(), Options{Header: policy})
	for _, c := range []struct{ path, body, ctype, cache string }{
		{"/favicon.svg", "<svg/>", "image/svg+xml", "no-cache"},
		{"/manifest.webmanifest", "{}", "application/manifest+json", "no-cache"},
		{"/_app/version.json", `{"version":"1"}`, "application/json", "no-cache"},
		{"/_app/immutable/entry/start.Ab12.js", "console.log(2)", "text/javascript; charset=utf-8", cacheImmutable},
		{"/_app/immutable/assets/app.Cd34.css", "body{}", "text/css; charset=utf-8", cacheImmutable},
	} {
		rec := serve(t, h, http.MethodGet, c.path)
		if rec.Code != 200 || rec.Body.String() != c.body {
			t.Fatalf("%s: %d %q", c.path, rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Content-Type"); got != c.ctype {
			t.Errorf("%s: content-type %q, want %q", c.path, got, c.ctype)
		}
		if got := rec.Header().Get("Cache-Control"); got != c.cache {
			t.Errorf("%s: cache-control %q, want %q", c.path, got, c.cache)
		}
		if rec.Header().Get("Last-Modified") != "" {
			t.Errorf("%s: Last-Modified sent", c.path)
		}
		wantPolicy(t, rec)
	}
}

func TestPageFallback(t *testing.T) {
	h := Handler(build(), Options{Header: policy})
	for _, p := range []string{"/", "/index.html", "/jobs", "/jobs/42?tab=log", "/repos/owner/.github",
		"/.env", "/repos/.hidden", "/a/./b", "/../index.html", "/_app/../.env", "/favicon.svg/x"} {
		rec := serve(t, h, http.MethodGet, p)
		if rec.Code != 200 || rec.Body.String() != indexHTML {
			t.Fatalf("%s: %d %q", p, rec.Code, rec.Body)
		}
		if rec.Header().Get("Content-Type") != "text/html; charset=utf-8" || rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: headers %v", p, rec.Header())
		}
		wantPolicy(t, rec)
	}
}

func TestAppMissIs404(t *testing.T) {
	h := Handler(build(), Options{Header: policy})
	for _, p := range []string{"/_app/immutable/nope.js", "/_app/immutable/chunks/nope.js", "/_app/env.js", "/_app/nope",
		"/_app/.x.js", "/_app/immutable/../.x.js", "/_app/immutable"} {
		rec := serve(t, h, http.MethodGet, p)
		if rec.Code != 404 {
			t.Fatalf("%s: %d %q", p, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), indexHTML) || strings.Contains(rec.Body.String(), "secret") {
			t.Fatalf("%s: body %q", p, rec.Body)
		}
		if rec.Header().Get("Cache-Control") != "" {
			t.Fatalf("%s: a 404 must not be cached", p)
		}
		wantPolicy(t, rec)
	}
}

func TestMethods(t *testing.T) {
	h := Handler(build(), Options{Header: policy})
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions} {
		rec := serve(t, h, m, "/jobs")
		if rec.Code != 405 || rec.Header().Get("Allow") != "GET, HEAD" {
			t.Fatalf("%s: %d allow %q", m, rec.Code, rec.Header().Get("Allow"))
		}
		wantPolicy(t, rec)
	}
	rec := serve(t, h, http.MethodHead, "/jobs")
	if rec.Code != 200 || rec.Body.Len() != 0 || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("head: %d len %d %v", rec.Code, rec.Body.Len(), rec.Header())
	}
}

func TestOptions(t *testing.T) {
	fsys := build()
	fsys["200.html"] = &fstest.MapFile{Data: []byte("<p>200</p>")}
	var seen string
	h := Handler(fsys, Options{
		Pages:            []string{"200.html", "index.html"},
		PageCacheControl: "no-store",
		Page: func(r *http.Request, page []byte) []byte {
			seen = r.URL.RawQuery
			return bytes.Replace(page, []byte("200"), []byte("two hundred"), 1)
		},
	})
	for _, p := range []string{"/jobs?id=7", "/200.html?id=7", "/index.html?id=7"} {
		rec := serve(t, h, http.MethodGet, p)
		if rec.Code != 200 || rec.Body.String() != "<p>two hundred</p>" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %q %v", p, rec.Code, rec.Body, rec.Header())
		}
		if seen != "id=7" {
			t.Fatalf("%s: Page saw %q", p, seen)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Content-Security-Policy") != "" {
			t.Fatalf("%s: headers %v", p, rec.Header())
		}
	}
	// The page file stays as it was.
	if string(fsys["200.html"].Data) != "<p>200</p>" {
		t.Fatal("page file changed")
	}
	// Only the first page that exists is used.
	delete(fsys, "200.html")
	if rec := serve(t, h, http.MethodGet, "/jobs"); rec.Body.String() != indexHTML {
		t.Fatalf("fallback to index.html: %q", rec.Body)
	}
}

func TestNoPageIs404(t *testing.T) {
	rec := serve(t, Handler(fstest.MapFS{}, Options{}), http.MethodGet, "/jobs")
	if rec.Code != 404 || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
}

// The product's header map is copied, not shared, so a handler that adds to
// a response's header cannot change the next response's.
func TestHeaderNotShared(t *testing.T) {
	hdr := http.Header{"Referrer-Policy": {"no-referrer"}}
	h := Handler(build(), Options{Header: hdr})
	rec := serve(t, h, http.MethodGet, "/")
	rec.Header().Add("Referrer-Policy", "unsafe-url")
	if got := hdr.Values("Referrer-Policy"); len(got) != 1 {
		t.Fatalf("options header changed: %v", got)
	}
}
