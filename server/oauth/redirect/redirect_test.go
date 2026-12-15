package redirect

import (
	"strings"
	"testing"
)

// Exactly claude.ai's callback, or loopback /callback or /oauth/callback
// (mcp-remote) on an explicit port; nothing else registers.
func TestValid(t *testing.T) {
	good := []string{ClaudeCallback, "http://localhost:3000/callback", "http://127.0.0.1:65535/callback",
		"http://localhost:48591/oauth/callback", "http://127.0.0.1:3000/oauth/callback"} // mcp-remote
	bad := []string{
		"", "https://claude.ai/api/mcp/auth_callback?x=1", "https://claude.ai/api/mcp/auth_callback/",
		"https://claude.ai.evil.example/api/mcp/auth_callback", "https://localhost:3000/callback",
		"http://localhost/callback", "http://localhost:0/callback", "http://localhost:65536/callback",
		"http://localhost:03000/callback", "http://localhost:3000/callback/", "http://localhost:3000/Callback",
		"http://localhost:3000/%63allback", "http://127.0.0.2:3000/callback", "http://[::1]:3000/callback",
		"http://a@localhost:3000/callback", "http://localhost:3000/callback?", "http://localhost:3000/callback#x",
		"http:localhost:3000/callback", "http://localhost:3000/oauth/callback/", "http://localhost:3000/oauth/Callback",
		"http://localhost:3000/x/callback", "http://localhost:3000/oauth/callback?x=1",
		// Encodings, dot segments and host tricks on the /oauth/callback path.
		"http://localhost:3000/oauth%2Fcallback", "http://localhost:3000/%6Fauth/callback",
		"http://localhost:3000//oauth/callback", "http://localhost:3000/oauth/./callback",
		"http://localhost:3000/oauth/../callback", "http://localhost.:3000/oauth/callback",
		"http://[::1]:3000/oauth/callback", "http://localhost:3000@evil.com/oauth/callback",
	}
	for _, u := range good {
		if !Valid(u) {
			t.Errorf("%q refused", u)
		}
	}
	for _, u := range bad {
		if Valid(u) {
			t.Errorf("%q accepted", u)
		}
	}
}

func TestMatches(t *testing.T) {
	reg := []string{"http://127.0.0.1:3000/callback", ClaudeCallback}
	for u, want := range map[string]bool{
		"http://127.0.0.1:4000/callback": true,  // RFC 8252 §7.3: any port
		"http://localhost:3000/callback": false, // another host name
		ClaudeCallback:                   true,
		ClaudeCallback + "?a=b":          false,
		"https://evil.example/callback":  false,
	} {
		if got := Matches(reg, u); got != want {
			t.Errorf("%q: %v, want %v", u, got, want)
		}
	}
	// The path is part of the match: only the port may change.
	reg = []string{"http://localhost:48591/oauth/callback"}
	for u, want := range map[string]bool{
		"http://localhost:50000/oauth/callback": true,
		"http://localhost:48591/callback":       false,
		"http://127.0.0.1:48591/oauth/callback": false, // another host name
	} {
		if got := Matches(reg, u); got != want {
			t.Errorf("%q: %v, want %v", u, got, want)
		}
	}
}

// Claude and the zero Rule are today's package functions, message included.
func TestClaudeRule(t *testing.T) {
	uris := []string{ClaudeCallback, "http://localhost:3000/callback", "http://127.0.0.1:3000/oauth/callback",
		"https://evil.example/callback", "http://[::1]:3000/callback", "http://localhost/callback", ""}
	reg := []string{"http://127.0.0.1:3000/callback", ClaudeCallback}
	for _, r := range []Rule{Claude, {}} {
		for _, u := range uris {
			if r.Valid(u) != Valid(u) || r.Matches(reg, u) != Matches(reg, u) {
				t.Errorf("%q: rule and package functions differ", u)
			}
		}
		want := "only " + ClaudeCallback + " and http://localhost:<port> or http://127.0.0.1:<port> " +
			"with the path /callback or /oauth/callback are accepted"
		if r.Describe() != want {
			t.Errorf("Describe = %q", r.Describe())
		}
	}
}

func TestAnyHTTPSValid(t *testing.T) {
	good := []string{
		ClaudeCallback, "https://example.com", "https://example.com/cb?x=1", "https://a.example:8443/oauth/callback",
		"http://localhost/cb", "http://localhost:3000/anything", "http://127.0.0.1:65535/callback?x=1",
		"http://[::1]:3000/callback", "http://[::1]/", "https://example.com/" + strings.Repeat("a", 2000-len("https://example.com/")),
		"https://xn--r8jz45g.jp/cb", "http://LOCALHOST:3000/cb", "https://example.com/caf%C3%A9", "https://example.com:65535/cb",
	}
	bad := []string{
		"", "example.com/cb", "ftp://example.com/cb", "javascript:alert(1)", "https:example.com", "https:///cb",
		"http://example.com/cb", "http://127.0.0.2:3000/cb", "http://localhost.evil.example/cb",
		"https://user@example.com/cb", "https://user:pw@example.com/cb", "https://example.com/cb#x", "https://example.com/cb#",
		"https://*.example.com/cb", "https://example.com/*", "https://example.com\\@evil.example/cb",
		"https://example.com/c\nb", "https://example.com/c\tb", "https://example.com/c\u0085b",
		"https://example.com/" + strings.Repeat("a", 2001-len("https://example.com/")),
		"custom.scheme:/callback",
		// Non-ASCII: an IDN host must be in its xn-- form; no invisible or bidi characters.
		"https://例え.jp/cb", "https://exa\u00a0mple.com/cb", "https://example.com/c\u202eb", "https://еxample.com/cb",
		"https://example.com/café", "https://example.com:0/cb", "https://example.com:65536/cb", "https://example.com:99999/cb",
	}
	for _, u := range good {
		if !AnyHTTPS.Valid(u) {
			t.Errorf("%q refused", u)
		}
	}
	for _, u := range bad {
		if AnyHTTPS.Valid(u) {
			t.Errorf("%q accepted", u)
		}
	}
	if AnyHTTPS.Describe() == Claude.Describe() || !strings.Contains(AnyHTTPS.Describe(), "https") {
		t.Errorf("Describe = %q", AnyHTTPS.Describe())
	}
}

func TestAnyHTTPSMatches(t *testing.T) {
	reg := []string{"http://127.0.0.1:3000/callback?x=1", "http://[::1]:3000/cb", "https://app.example/cb", "http://localhost/cb"}
	for u, want := range map[string]bool{
		"http://127.0.0.1:3000/callback?x=1": true,
		"http://127.0.0.1:4000/callback?x=1": true,  // any port
		"http://127.0.0.1:4000/callback":     false, // query kept
		"http://127.0.0.1:4000/callback?x=2": false,
		"http://127.0.0.1:4000/other?x=1":    false, // path kept
		"http://localhost:4000/callback?x=1": false, // another host name
		"http://[::1]:5000/cb":               true,
		"http://localhost:5000/cb":           true,
		"http://u@localhost:5000/cb":         false,
		"http://localhost:5000/cb#f":         false,
		"https://app.example/cb":             true,
		"https://app.example:443/cb":         false, // exact only for https
		"https://app.example/cb?a=b":         false,
		"https://evil.example/cb":            false,
		"":                                   false,
	} {
		if got := AnyHTTPS.Matches(reg, u); got != want {
			t.Errorf("%q: %v, want %v", u, got, want)
		}
	}
	// What WHATWG URL parsing (the Node rule) treats as the same loopback URI.
	reg = []string{"http://127.0.0.1:3000", "http://localhost:3000/cb?"}
	for u, want := range map[string]bool{
		"http://127.0.0.1:4000/":    true, // "" and "/" alike
		"http://127.0.0.1:4000":     true,
		"http://LOCALHOST:4000/cb":  true, // host in any case
		"http://localhost:4000/cb":  true, // "?" and none alike
		"http://localhost:4000/cb?": true,
		"http://127.0.0.1:4000/x":   false,
	} {
		if got := AnyHTTPS.Matches(reg, u); got != want {
			t.Errorf("%q: %v, want %v", u, got, want)
		}
	}
}
