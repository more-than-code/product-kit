// Package console serves a product's console, a SvelteKit single-page app
// built with adapter-static and embedded in the server binary.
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
// Policy headers (Content-Security-Policy, Referrer-Policy) differ per
// product and come in Options. X-Content-Type-Options: nosniff is always set.
package console

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

const (
	appDir          = "_app/"
	immutableDir    = "_app/immutable/"
	cacheImmutable  = "public, max-age=31536000, immutable"
	cacheRevalidate = "no-cache"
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
		if !dotted && name != "" && !isPage(name) && serveFile(w, r, fsys, name) {
			return
		}
		if strings.HasPrefix(name, appDir) {
			http.NotFound(w, r)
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

// serveFile writes name if it is a regular file in fsys and reports whether
// it did.
func serveFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	st, err := fs.Stat(fsys, name)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	body, err := fs.ReadFile(fsys, name)
	if err != nil {
		return false
	}
	h := w.Header()
	if ct, ok := contentTypes[strings.ToLower(path.Ext(name))]; ok {
		h.Set("Content-Type", ct)
	}
	if strings.HasPrefix(name, immutableDir) {
		h.Set("Cache-Control", cacheImmutable)
	} else {
		h.Set("Cache-Control", cacheRevalidate)
	}
	// Embedded files have a zero ModTime, so no Last-Modified is sent.
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
	return true
}
