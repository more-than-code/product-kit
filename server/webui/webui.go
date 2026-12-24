// Package webui serves a product's web UI, a SvelteKit single-page app built
// with adapter-static and embedded in the server binary. Web UI is the one
// name for every product's front end.
//
// The rules every product shares:
//
//   - GET and HEAD only; anything else is 405 with Allow: GET, HEAD.
//   - A build file is served as it is, with a fixed Content-Type for the
//     usual web types. Files under _app/immutable/ are content-hashed and
//     cached for a year; other files are revalidated (no-cache).
//   - A path with a dot segment (/.env, /a/.git/config) is never a file: it
//     is a page like any other path (Skill Forge has pages such as
//     /repos/owner/.github).
//   - A missing file under _app/ is 404, never the page, so a script tag
//     never gets HTML.
//   - Every other path gets the page (the SPA fallback), revalidated.
//
// A signed-in app sets Options.NoIndex, which keeps it out of search engines.
//
// A product with public pages built as HTML beside the app (Briefed, Tutored)
// adds, per host: Options.Prerendered to serve those pages, Options.NotFound
// with Redirect for a host that has no app, and ByHost to choose the handler
// by the request's host.
//
// Policy headers (Content-Security-Policy, Referrer-Policy) differ per
// product and come in Options. X-Content-Type-Options: nosniff is always set.
package webui

import (
	"bytes"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

const (
	appDir          = "_app/"
	immutableDir    = "_app/immutable/"
	cacheImmutable  = "public, max-age=31536000, immutable"
	cacheRevalidate = "no-cache"
	// noIndexRobots allows crawling, so that crawlers see the noindex.
	noIndexRobots = "User-agent: *\nAllow: /\n"
)

// Options are a product's choices. The zero value serves index.html as the
// page with only the nosniff header.
type Options struct {
	// Header is set on every response, error responses included: the
	// product's Content-Security-Policy, Referrer-Policy and the like.
	Header http.Header
	// Pages are the fallback page files, the first that exists wins. Nil
	// means index.html. Deploybot's build has 200.html, then index.html.
	Pages []string
	// PageCacheControl is the page's Cache-Control. Empty means no-cache;
	// Deploybot sends no-store.
	PageCacheControl string
	// Page, when set, returns the page to send for r, given the page file's
	// bytes; it must not change them in place. Defect Drainer adds
	// link-preview tags for the request's query here.
	Page func(r *http.Request, page []byte) []byte
	// Prerendered serves a page the build wrote as HTML: /privacy gets
	// privacy.html or privacy/index.html, and / gets index.html, when the
	// file exists and is not listed in Pages. It is sent with
	// PageCacheControl; the Page hook is not applied. Set Pages to the app's
	// fallback file (200.html) on every handler of a build that has one, so
	// that file is never served as a file or as a prerendered page.
	Prerendered bool
	// NotFound, when set, answers a path that is neither a file nor a
	// prerendered page, in place of the fallback page: for a host with no
	// app. A missing file under _app/ is still 404.
	NotFound http.Handler
	// NoIndex keeps a signed-in app out of search engines: every response,
	// error responses included, has "X-Robots-Tag: noindex", /robots.txt lets
	// crawlers read the pages and /sitemap.xml is 404, whatever files the
	// build has. The two go together: a crawler that robots.txt keeps out
	// never sees the noindex, and can still list the address. Leave it off
	// for a host with public pages.
	NoIndex bool
	// ImmutableCacheControl is the Cache-Control of files under
	// _app/immutable/. Empty means "public, max-age=31536000, immutable". A
	// product behind a CDN that caches only on s-maxage adds it here.
	ImmutableCacheControl string
}

// contentTypes are set explicitly so the result does not depend on the
// host's MIME tables (slim images have none). Other extensions fall back to
// net/http's own detection.
var contentTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".json":        "application/json",
	".webmanifest": "application/manifest+json",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".ico":         "image/x-icon",
	".webp":        "image/webp",
	".jpg":         "image/jpeg",
	".jpeg":        "image/jpeg",
	".gif":         "image/gif",
	".woff2":       "font/woff2",
	".woff":        "font/woff",
	".txt":         "text/plain; charset=utf-8",
	".xml":         "application/xml",
	".map":         "application/json",
}

// Handler serves the build in fsys (its root holds the page and _app/).
func Handler(fsys fs.FS, opt Options) http.Handler {
	pages := opt.Pages
	if pages == nil {
		pages = []string{"index.html"}
	}
	pageCache := opt.PageCacheControl
	if pageCache == "" {
		pageCache = cacheRevalidate
	}
	immutable := opt.ImmutableCacheControl
	if immutable == "" {
		immutable = cacheImmutable
	}
	// listed is true for a file the product named in Pages. The default
	// index.html is not listed: with Prerendered it is the page for /.
	listed := func(name string) bool {
		for _, p := range opt.Pages {
			if name == p {
				return true
			}
		}
		return false
	}
	isPage := func(name string) bool {
		for _, p := range pages {
			if name == p {
				return true
			}
		}
		return false
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		for k, v := range opt.Header {
			h[k] = append([]string(nil), v...)
		}
		h.Set("X-Content-Type-Options", "nosniff")
		if opt.NoIndex {
			h.Set("X-Robots-Tag", "noindex")
		}

		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// Checked on the raw path: cleaning first would turn
		// /_app/../.env into /.env and /a/../_app/x into _app/x.
		dotted := false
		for _, seg := range strings.Split(r.URL.Path, "/") {
			if strings.HasPrefix(seg, ".") {
				dotted = true
				break
			}
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if opt.NoIndex && name == "robots.txt" {
			h.Set("Content-Type", contentTypes[".txt"])
			h.Set("Cache-Control", cacheRevalidate)
			http.ServeContent(w, r, name, time.Time{}, strings.NewReader(noIndexRobots))
			return
		}
		if opt.NoIndex && name == "sitemap.xml" {
			http.NotFound(w, r)
			return
		}
		if !dotted && name != "" && !isPage(name) && serveFile(w, r, fsys, name, immutable) {
			return
		}
		if strings.HasPrefix(name, appDir) {
			http.NotFound(w, r)
			return
		}
		if opt.Prerendered && !dotted {
			for _, p := range prerendered(name) {
				if listed(p) {
					continue
				}
				if body, ok := readFile(fsys, p); ok {
					h.Set("Content-Type", "text/html; charset=utf-8")
					h.Set("Cache-Control", pageCache)
					http.ServeContent(w, r, p, time.Time{}, bytes.NewReader(body))
					return
				}
			}
		}
		if opt.NotFound != nil {
			opt.NotFound.ServeHTTP(w, r)
			return
		}
		for _, p := range pages {
			body, err := fs.ReadFile(fsys, p)
			if err != nil {
				continue
			}
			if opt.Page != nil {
				body = opt.Page(r, body)
			}
			h.Set("Content-Type", "text/html; charset=utf-8")
			h.Set("Cache-Control", pageCache)
			http.ServeContent(w, r, p, time.Time{}, bytes.NewReader(body))
			return
		}
		http.NotFound(w, r)
	})
}

// prerendered lists the files adapter-static may have written for the page
// at name (the cleaned path, no leading slash).
func prerendered(name string) []string {
	if name == "" {
		return []string{"index.html"}
	}
	return []string{name + ".html", name + "/index.html"}
}

// readFile returns name's bytes if it is a regular file in fsys.
func readFile(fsys fs.FS, name string) ([]byte, bool) {
	if !fs.ValidPath(name) {
		return nil, false
	}
	st, err := fs.Stat(fsys, name)
	if err != nil || !st.Mode().IsRegular() {
		return nil, false
	}
	body, err := fs.ReadFile(fsys, name)
	return body, err == nil
}

// serveFile writes name if it is a regular file in fsys and reports whether
// it did. immutable is the Cache-Control for a file under _app/immutable/.
func serveFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, name, immutable string) bool {
	body, ok := readFile(fsys, name)
	if !ok {
		return false
	}
	h := w.Header()
	if ct, ok := contentTypes[strings.ToLower(path.Ext(name))]; ok {
		h.Set("Content-Type", ct)
	}
	if strings.HasPrefix(name, immutableDir) {
		h.Set("Cache-Control", immutable)
	} else {
		h.Set("Cache-Control", cacheRevalidate)
	}
	// Embedded files have a zero ModTime, so no Last-Modified is sent.
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
	return true
}

// Redirect answers every request with 308 to origin plus the request's path
// and query: the app's old addresses on a host that no longer serves it.
// The answer is sent no-cache, so a browser asks again and the redirect can
// be changed or withdrawn.
// origin is "https://host" or "http://host" with an optional port and
// nothing else, so the target host never comes from the request.
func Redirect(origin string) (http.Handler, error) {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || origin != u.Scheme+"://"+u.Host {
		return nil, errors.New("webui: Redirect origin must be scheme://host with no path")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The path always starts with one slash after the fixed origin, so
		// a path such as //other.example stays a path on origin.
		target := origin + "/" + strings.TrimLeft(r.URL.EscapedPath(), "/")
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		w.Header().Set("Location", target)
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusPermanentRedirect)
	}), nil
}

// ByHost sends a request to the handler listed for its Host and any other
// host to other. Keys are host names without a port; the request's host is
// compared in lower case with its port and a trailing dot dropped. Matching
// is exact: list every name a handler serves (www too). ByHost panics if
// other is nil.
func ByHost(hosts map[string]http.Handler, other http.Handler) http.Handler {
	if other == nil {
		panic("webui: ByHost needs a handler for other hosts")
	}
	byName := make(map[string]http.Handler, len(hosts))
	for name, h := range hosts {
		byName[strings.ToLower(name)] = h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.ToLower(strings.TrimSuffix(host, "."))
		if h, ok := byName[host]; ok {
			h.ServeHTTP(w, r)
			return
		}
		other.ServeHTTP(w, r)
	})
}
