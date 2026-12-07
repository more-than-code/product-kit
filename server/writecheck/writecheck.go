// Package writecheck decides whether a browser's write (any request but GET,
// HEAD, OPTIONS and TRACE) came from the product's own page.
//
// A session cookie rides on every request the browser makes to the product,
// including one that another site starts. A product therefore refuses the
// cookie on a write unless the request shows where it came from: an Origin
// the product knows, and for a console a header only its own script sets.
package writecheck

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Policy is what a product accepts on a write. The zero value refuses every
// write.
type Policy struct {
	// Header, when set, must be on the write with the value "1". A page of
	// another origin cannot add a header without a CORS preflight, which the
	// product never grants. The console sets it with the web kit's withCsrf.
	Header string
	// Origins are the origins whose pages may write, as a browser sends them:
	// scheme, host and any non-default port, no path ("https://app.example").
	Origins []string
	// SameHost also accepts the origin of the host the browser used (Host,
	// else r.Host) over https, and loopback to loopback on any scheme and
	// ports for local development. An http origin of the product's own host
	// is another site: anyone on the network path can serve it.
	SameHost bool
	// Host returns the host the browser used, when a front end forwards it
	// in a header the product trusts, with or without the default port.
	// Only read with SameHost.
	Host func(r *http.Request) string
	// SameOriginOnly also refuses a write whose Sec-Fetch-Site header, when
	// the browser sends one, is not "same-origin". For a console served from
	// the API's own origin; not with Origins of other sites.
	SameOriginOnly bool
	// NoOrigin accepts a write with no Origin header. Browsers send Origin
	// on every write a page makes with fetch or a form, so a request without
	// one is a native client or a server; allow it only where those are
	// expected callers and Header is not the only other check.
	NoOrigin bool
}

// Allowed reports whether r may proceed: it is not a write, or it meets the
// policy. Exactly one Origin header is accepted; "null" and anything that is
// not an absolute URL are never the product's.
func (p Policy) Allowed(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	}
	if p.Header != "" && r.Header.Get(p.Header) != "1" {
		return false
	}
	if p.SameOriginOnly {
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
			return false
		}
	}
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return p.NoOrigin
	}
	if len(origins) > 1 {
		return false
	}
	origin := strings.ToLower(origins[0])
	if slices.ContainsFunc(p.Origins, func(o string) bool { return strings.ToLower(o) == origin }) {
		return true
	}
	if !p.SameHost {
		return false
	}
	originHost, secure := hostOf(origin)
	if originHost == "" {
		return false
	}
	host := r.Host
	if p.Host != nil {
		host = p.Host(r)
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if loopback(originHost) && loopback(host) {
		return true
	}
	// A front end may forward the host with the default port written out;
	// the origin's was dropped the same way.
	return secure && originHost == strings.TrimSuffix(host, ":443")
}

// hostOf is an origin's host[:port] in lower case, without the scheme's
// default port, as a browser writes the Host header, and whether its scheme
// is https; "" when origin is not an absolute URL with a host.
func hostOf(origin string) (host string, secure bool) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", false
	}
	host = strings.ToLower(u.Host)
	switch {
	case u.Scheme == "https" && u.Port() == "443":
		host = strings.TrimSuffix(host, ":443")
	case u.Scheme == "http" && u.Port() == "80":
		host = strings.TrimSuffix(host, ":80")
	}
	return host, u.Scheme == "https"
}

func loopback(hostport string) bool {
	host := hostport
	if i := strings.LastIndexByte(hostport, ':'); i >= 0 && !strings.HasSuffix(hostport, "]") {
		port := hostport[i+1:]
		if len(port) < 1 || len(port) > 5 || strings.Trim(port, "0123456789") != "" {
			return false
		}
		host = hostport[:i]
	}
	return host == "localhost" || host == "127.0.0.1" || host == "[::1]"
}
