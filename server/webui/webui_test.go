package webui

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

func TestNoIndex(t *testing.T) {
	fsys := build()
	fsys["robots.txt"] = &fstest.MapFile{Data: []byte("User-agent: *\nDisallow: /\nSitemap: https://example.com/sitemap.xml\n")}
	fsys["sitemap.xml"] = &fstest.MapFile{Data: []byte("<urlset/>")}
	hdr := policy.Clone()
	hdr.Set("X-Robots-Tag", "all") // the option wins over the product's header
	h := Handler(fsys, Options{Header: hdr, NoIndex: true})
	for _, c := range []struct {
		method, path string
		code         int
		body         string
	}{
		{"GET", "/", 200, indexHTML},
		{"GET", "/jobs/42", 200, indexHTML},
		{"GET", "/favicon.svg", 200, "<svg/>"},
		{"GET", "/_app/gone.js", 404, "404 page not found\n"},
		{"POST", "/", 405, "method not allowed\n"},
		{"GET", "/robots.txt", 200, "User-agent: *\nAllow: /\n"},
		{"HEAD", "/robots.txt", 200, ""},
		{"POST", "/robots.txt", 405, "method not allowed\n"},
		{"GET", "/sitemap.xml", 404, "404 page not found\n"},
	} {
		rec := serve(t, h, c.method, c.path)
		if rec.Code != c.code || rec.Body.String() != c.body {
			t.Errorf("%s %s: %d %q", c.method, c.path, rec.Code, rec.Body)
		}
		if got := rec.Header().Values("X-Robots-Tag"); len(got) != 1 || got[0] != "noindex" {
			t.Errorf("%s %s: X-Robots-Tag %q", c.method, c.path, got)
		}
		wantPolicy(t, rec)
	}
	rec := serve(t, h, "GET", "/robots.txt")
	if rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("robots.txt headers %v", rec.Header())
	}

	// A build with neither file: the page is never sent in their place.
	bare := Handler(build(), Options{NoIndex: true})
	if got := serve(t, bare, "GET", "/robots.txt").Body.String(); got != noIndexRobots {
		t.Errorf("robots.txt without a file: %q", got)
	}
	if got := serve(t, bare, "GET", "/sitemap.xml").Code; got != 404 {
		t.Errorf("sitemap.xml without a file: %d", got)
	}
}

func TestNoIndexOffByDefault(t *testing.T) {
	fsys := build()
	fsys["robots.txt"] = &fstest.MapFile{Data: []byte("mine")}
	fsys["sitemap.xml"] = &fstest.MapFile{Data: []byte("<urlset/>")}
	h := Handler(fsys, Options{})
	for path, body := range map[string]string{"/": indexHTML, "/robots.txt": "mine", "/sitemap.xml": "<urlset/>"} {
		rec := serve(t, h, "GET", path)
		if rec.Code != 200 || rec.Body.String() != body || rec.Header().Get("X-Robots-Tag") != "" {
			t.Errorf("%s: %d %q %v", path, rec.Code, rec.Body, rec.Header())
		}
	}
}

// site is a build with pages written as HTML beside the app's fallback page.
func site() fstest.MapFS {
	fsys := build()
	fsys["200.html"] = &fstest.MapFile{Data: []byte("<!doctype html><title>app</title>")}
	fsys["index.html"] = &fstest.MapFile{Data: []byte("<!doctype html><title>landing</title>")}
	fsys["privacy.html"] = &fstest.MapFile{Data: []byte("<!doctype html><title>privacy</title>")}
	fsys["plans/index.html"] = &fstest.MapFile{Data: []byte("<!doctype html><title>plans</title>")}
	fsys[".well-known.html"] = &fstest.MapFile{Data: []byte("secret")}
	return fsys
}

func TestPrerendered(t *testing.T) {
	hooked := false
	h := Handler(site(), Options{
		Header: policy, Pages: []string{"200.html"}, Prerendered: true, PageCacheControl: "no-store",
		Page: func(_ *http.Request, page []byte) []byte { hooked = true; return page },
	})
	for _, c := range []struct{ path, title string }{
		{"/", "landing"},
		{"/privacy", "privacy"},
		{"/privacy/", "privacy"},
		{"/plans", "plans"},
		{"/plans/", "plans"},
	} {
		rec := serve(t, h, http.MethodGet, c.path)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>"+c.title+"</title>") {
			t.Fatalf("%s: %d %q", c.path, rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Errorf("%s: content-type %q", c.path, got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: cache-control %q", c.path, got)
		}
		wantPolicy(t, rec)
	}
	if hooked {
		t.Error("Page hook ran on a prerendered page")
	}
	// Not a prerendered page: the fallback, with the hook. A dot path and
	// the fallback page's own name are never served as prerendered pages.
	for _, p := range []string{"/chats/42", "/.well-known", "/200"} {
		rec := serve(t, h, http.MethodGet, p)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>app</title>") {
			t.Errorf("%s: %d %q", p, rec.Code, rec.Body)
		}
	}
	if !hooked {
		t.Error("Page hook did not run on the fallback page")
	}
}

func TestPrerenderedOffByDefault(t *testing.T) {
	h := Handler(site(), Options{Pages: []string{"200.html"}})
	for _, p := range []string{"/", "/privacy", "/plans"} {
		rec := serve(t, h, http.MethodGet, p)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>app</title>") {
			t.Errorf("%s: %d %q", p, rec.Code, rec.Body)
		}
	}
}

func TestNotFound(t *testing.T) {
	to, err := Redirect("https://app.example.com")
	if err != nil {
		t.Fatal(err)
	}
	h := Handler(site(), Options{Header: policy, Pages: []string{"200.html"}, Prerendered: true, NotFound: to})
	for path, want := range map[string]string{
		"/chats/42?tab=notes&q=a%20b": "https://app.example.com/chats/42?tab=notes&q=a%20b",
		"/login":                      "https://app.example.com/login",
		"/a%2Fb":                      "https://app.example.com/a%2Fb",
		"/.env":                       "https://app.example.com/.env",
	} {
		rec := serve(t, h, http.MethodGet, path)
		if rec.Code != http.StatusPermanentRedirect || rec.Header().Get("Location") != want {
			t.Errorf("%s: %d %q, want 308 %q", path, rec.Code, rec.Header().Get("Location"), want)
		}
		wantPolicy(t, rec)
	}
	// Files and prerendered pages are still served, a missing file under
	// _app/ is still 404, and other methods are still refused.
	if rec := serve(t, h, http.MethodGet, "/privacy"); rec.Code != 200 {
		t.Errorf("/privacy: %d", rec.Code)
	}
	if rec := serve(t, h, http.MethodGet, "/favicon.svg"); rec.Code != 200 {
		t.Errorf("/favicon.svg: %d", rec.Code)
	}
	if rec := serve(t, h, http.MethodGet, "/_app/immutable/gone.js"); rec.Code != 404 {
		t.Errorf("missing _app file: %d", rec.Code)
	}
	if rec := serve(t, h, http.MethodPost, "/login"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
}

// TestApexAsDocumented builds the two handlers exactly as the README shows.
func TestApexAsDocumented(t *testing.T) {
	fsys := site()
	app := Handler(fsys, Options{Pages: []string{"200.html"}, Header: policy})
	toApp, err := Redirect("https://app.example.com")
	if err != nil {
		t.Fatal(err)
	}
	apex := Handler(fsys, Options{Pages: []string{"200.html"}, Prerendered: true, NotFound: toApp, Header: policy})
	root := ByHost(map[string]http.Handler{"example.com": apex, "www.example.com": apex}, app)
	get := func(host, target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Host = host
		rec := httptest.NewRecorder()
		root.ServeHTTP(rec, req)
		return rec
	}
	for _, host := range []string{"example.com", "www.example.com"} {
		if rec := get(host, "/"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>landing</title>") {
			t.Errorf("%s /: %d %q", host, rec.Code, rec.Body)
		}
		if rec := get(host, "/privacy"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>privacy</title>") {
			t.Errorf("%s /privacy: %d %q", host, rec.Code, rec.Body)
		}
		// The app's fallback file is never served on the apex.
		for _, p := range []string{"/200.html", "/200", "/chats"} {
			rec := get(host, p)
			if rec.Code != http.StatusPermanentRedirect || rec.Header().Get("Location") != "https://app.example.com"+p {
				t.Errorf("%s %s: %d %q %q", host, p, rec.Code, rec.Header().Get("Location"), rec.Body)
			}
		}
	}
	for _, p := range []string{"/", "/chats", "/200.html", "/200"} {
		if rec := get("app.example.com", p); rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>app</title>") {
			t.Errorf("app %s: %d %q", p, rec.Code, rec.Body)
		}
	}
}

// With Pages left nil, index.html is still the page for / on a host with no
// app: only a file the product listed is kept from being a prerendered page.
func TestPrerenderedRootWithDefaultPages(t *testing.T) {
	toApp, _ := Redirect("https://app.example.com")
	h := Handler(site(), Options{Prerendered: true, NotFound: toApp})
	if rec := serve(t, h, http.MethodGet, "/"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>landing</title>") {
		t.Errorf("/: %d %q", rec.Code, rec.Body)
	}
}

func TestImmutableCacheControl(t *testing.T) {
	const shared = "public, max-age=31536000, s-maxage=31536000, immutable"
	h := Handler(build(), Options{ImmutableCacheControl: shared})
	if got := serve(t, h, http.MethodGet, "/_app/immutable/entry/start.Ab12.js").Header().Get("Cache-Control"); got != shared {
		t.Errorf("immutable file: %q", got)
	}
	if got := serve(t, h, http.MethodGet, "/_app/version.json").Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("other file: %q", got)
	}
	if got := serve(t, h, http.MethodGet, "/").Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("page: %q", got)
	}
}

func TestRedirect(t *testing.T) {
	for _, bad := range []string{
		"", "app.example.com", "//app.example.com", "ftp://app.example.com", "https://",
		"https://app.example.com/", "https://app.example.com/x", "https://app.example.com?x=1",
		"https://app.example.com#x", "https://user@app.example.com", "https:app.example.com",
	} {
		if _, err := Redirect(bad); err == nil {
			t.Errorf("Redirect(%q): no error", bad)
		}
	}
	h, err := Redirect("http://localhost:8080")
	if err != nil {
		t.Fatal(err)
	}
	// The request cannot choose the host: a path that looks like another
	// origin stays a path on the fixed one.
	for target, want := range map[string]string{
		"/":                        "http://localhost:8080/",
		"/x?next=https://evil.org": "http://localhost:8080/x?next=https://evil.org",
		"//evil.org/x":             "http://localhost:8080/evil.org/x",
		"/%2F%2Fevil.org":          "http://localhost:8080/%2F%2Fevil.org",
		"/\\evil.org":              "http://localhost:8080/%5Cevil.org",
	} {
		req := httptest.NewRequest(http.MethodPost, "http://old.example"+target, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusPermanentRedirect || rec.Header().Get("Location") != want {
			t.Errorf("%s: %d %q, want 308 %q", target, rec.Code, rec.Header().Get("Location"), want)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("%s: cache-control %q", target, got)
		}
	}
}

func TestByHostNeedsOther(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("ByHost(nil other) did not panic")
		}
	}()
	ByHost(nil, nil)
}

func TestByHost(t *testing.T) {
	name := func(s string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(s)) })
	}
	h := ByHost(map[string]http.Handler{"Example.com": name("site")}, name("app"))
	for host, want := range map[string]string{
		"example.com":          "site",
		"EXAMPLE.COM":          "site",
		"example.com:443":      "site",
		"example.com.":         "site",
		"example.com.:8443":    "site",
		"app.example.com":      "app",
		"example.com.evil.org": "app",
		"notexample.com":       "app",
		"preview-abc.host.app": "app",
		"":                     "app",
		"[::1]:8080":           "app",
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Body.String() != want {
			t.Errorf("host %q: %q, want %q", host, rec.Body, want)
		}
	}
}
