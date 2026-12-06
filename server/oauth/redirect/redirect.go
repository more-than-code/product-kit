// Package redirect holds the redirect-URI rules of the products' MCP OAuth
// authorization servers: which redirect URIs a client may register (dynamic
// client registration, RFC 7591) and when an authorization request's
// redirect URI matches a registered one.
//
// Accepted: exactly ClaudeCallback (claude.ai, Claude Desktop and Claude Code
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
