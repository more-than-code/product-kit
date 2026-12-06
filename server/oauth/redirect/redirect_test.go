package redirect

import "testing"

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
