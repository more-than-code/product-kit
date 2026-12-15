// Package redirect holds the redirect-URI rules of the products' MCP OAuth
// authorization servers: which redirect URIs a client may register (dynamic
// client registration, RFC 7591) and when an authorization request's
// redirect URI matches a registered one.
//
// There are two rules, Claude and AnyHTTPS; the package functions Valid and
// Matches are Claude's.
//
// Claude accepts exactly ClaudeCallback (claude.ai, Claude Desktop and Claude Code
// cloud sessions), or a loopback http URI on localhost or 127.0.0.1 with an
// explicit port and the path /callback (Claude Code CLI) or /oauth/callback
// (mcp-remote, which IDE clients run). Nothing else: no userinfo, query,
// fragment, encoded path or other host.
package redirect

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Rule is a redirect-URI rule: what may be registered and when a request's
// URI matches. The zero value is Claude.
type Rule struct {
	valid   func(raw string) bool
	matches func(registered []string, requested string) bool
	desc    string
}

// Valid reports whether raw may be registered.
func (r Rule) Valid(raw string) bool {
	if r.valid == nil {
		return Valid(raw)
	}
	return r.valid(raw)
}

// Matches reports whether requested matches one of the registered URIs.
func (r Rule) Matches(registered []string, requested string) bool {
	if r.matches == nil {
		return Matches(registered, requested)
	}
	return r.matches(registered, requested)
}

// Describe is the rule in words, for an invalid_redirect_uri message.
func (r Rule) Describe() string {
	if r.desc == "" {
		return claudeDesc
	}
	return r.desc
}

// claudeDesc names every form Valid accepts, loopback paths included.
const claudeDesc = "only " + ClaudeCallback + " and http://localhost:<port> or http://127.0.0.1:<port> " +
	"with the path /callback or /oauth/callback are accepted"

var (
	// Claude is the rule of Valid and Matches: Claude's callback and the
	// Claude Code and mcp-remote loopback callbacks.
	Claude = Rule{valid: Valid, matches: Matches, desc: claudeDesc}
	// AnyHTTPS accepts any https URI with a host, or an http URI on
	// localhost, 127.0.0.1 or [::1] with any port and path, at most 2000
	// bytes, ASCII only (an international host is registered in its xn--
	// form, so the consent page never shows a look-alike), with no userinfo,
	// fragment, "*", backslash, control character or port outside 1 to
	// 65535. A loopback http URI matches on any port (RFC 8252 §7.3), with
	// the same host (any case), path ("" and "/" alike) and query ("?" and
	// none alike); anything else matches exactly.
	// For a product whose MCP clients are not only Claude's (Tutored and
	// Briefed: their validRedirectUri and redirectMatches).
	AnyHTTPS = Rule{valid: anyHTTPSValid, matches: anyHTTPSMatches,
		desc: "only https URIs and http URIs on localhost, 127.0.0.1 or [::1] are accepted, " +
			"without userinfo, fragment or wildcard"}
)

func anyHTTPSValid(raw string) bool {
	_, ok := parseAnyHTTPS(raw)
	return ok
}

// parseAnyHTTPS parses raw under AnyHTTPS, and says whether it is a
// loopback http URI.
func parseAnyHTTPS(raw string) (u *url.URL, ok bool) {
	if raw == "" || len(raw) > 2000 || strings.ContainsAny(raw, "#*\\") {
		return nil, false
	}
	for i := 0; i < len(raw); i++ {
		if c := raw[i]; c < 0x20 || c >= 0x7f {
			return nil, false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Hostname() == "" {
		return nil, false
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return nil, false
		}
	}
	switch u.Scheme {
	case "https":
		return u, true
	case "http":
		return u, isLoopbackHost(u.Hostname())
	}
	return nil, false
}

func isLoopbackHost(h string) bool {
	h = strings.ToLower(h)
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

// loopbackPath is a loopback URI's path for matching: "" and "/" alike.
func loopbackPath(u *url.URL) string {
	if p := u.EscapedPath(); p != "" {
		return p
	}
	return "/"
}

func anyHTTPSMatches(registered []string, requested string) bool {
	if slices.Contains(registered, requested) {
		return true
	}
	req, ok := parseAnyHTTPS(requested)
	if !ok || req.Scheme != "http" {
		return false
	}
	for _, r := range registered {
		reg, ok := parseAnyHTTPS(r)
		if ok && reg.Scheme == "http" && strings.EqualFold(reg.Hostname(), req.Hostname()) &&
			loopbackPath(reg) == loopbackPath(req) && reg.RawQuery == req.RawQuery {
			return true
		}
	}
	return false
}

// ClaudeCallback is the one https redirect URI accepted.
const ClaudeCallback = "https://claude.ai/api/mcp/auth_callback"

// loopbackPaths are the paths a loopback redirect may have.
var loopbackPaths = []string{"/callback", "/oauth/callback"}

// Valid reports whether raw may be registered: exactly ClaudeCallback, or a
// loopback http URI with an explicit port and one of the loopback paths.
func Valid(raw string) bool {
	if raw == ClaudeCallback {
		return true
	}
	_, ok := loopback(raw)
	return ok
}

// Matches reports whether the redirect URI of an authorization request
// matches one the client registered: exactly, or for a loopback URI, with
// any port (RFC 8252 §7.3: a native client picks its port at run time). The
// host name and path must still be the same.
func Matches(registered []string, requested string) bool {
	reqLoop, isLoop := loopback(requested)
	for _, r := range registered {
		if r == requested {
			return true
		}
		if isLoop {
			if regLoop, ok := loopback(r); ok && regLoop == reqLoop {
				return true
			}
		}
	}
	return false
}

// loopback parses a loopback redirect and returns it without its port
// ("http://127.0.0.1/callback"), the form two loopback URIs are compared in.
func loopback(raw string) (string, bool) {
	if len(raw) > 200 {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		u.Opaque != "" || !slices.Contains(loopbackPaths, u.Path) || u.RawPath != "" {
		return "", false
	}
	host := u.Hostname()
	if host != "localhost" && host != "127.0.0.1" {
		return "", false
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 || strings.HasPrefix(u.Port(), "0") {
		return "", false
	}
	return "http://" + host + u.Path, true
}
