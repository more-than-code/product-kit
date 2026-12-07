package writecheck_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/more-than-code/product-kit/server/writecheck"
)

type req struct {
	method, host string
	headers      map[string][]string
}

func (q req) build() *http.Request {
	m := q.method
	if m == "" {
		m = "POST"
	}
	r := httptest.NewRequest(m, "/api/x", nil)
	if q.host != "" {
		r.Host = q.host
	}
	for k, vs := range q.headers {
		for _, v := range vs {
			r.Header.Add(k, v)
		}
	}
	return r
}

func h(kv ...string) map[string][]string {
	m := map[string][]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = append(m[kv[i]], kv[i+1])
	}
	return m
}

// A console: its own header, its one origin, same-origin fetches only. The
// cases of Deploybot's, Defect Drainer's and Skill Forge's checks.
func TestConsolePolicy(t *testing.T) {
	p := writecheck.Policy{Header: "X-Kit-Console", Origins: []string{"https://console.example"}, SameOriginOnly: true}
	for _, c := range []struct {
		name string
		q    req
		want bool
	}{
		{"header and origin", req{headers: h("X-Kit-Console", "1", "Origin", "https://console.example")}, true},
		{"origin in another case", req{headers: h("X-Kit-Console", "1", "Origin", "HTTPS://Console.Example")}, true},
		{"with Sec-Fetch-Site same-origin", req{headers: h("X-Kit-Console", "1", "Origin", "https://console.example", "Sec-Fetch-Site", "same-origin")}, true},
		{"no header", req{headers: h("Origin", "https://console.example")}, false},
		{"header with another value", req{headers: h("X-Kit-Console", "true", "Origin", "https://console.example")}, false},
		{"another origin", req{headers: h("X-Kit-Console", "1", "Origin", "https://evil.example")}, false},
		{"same host over http", req{headers: h("X-Kit-Console", "1", "Origin", "http://console.example")}, false},
		{"origin with a port", req{headers: h("X-Kit-Console", "1", "Origin", "https://console.example:8443")}, false},
		{"origin null", req{headers: h("X-Kit-Console", "1", "Origin", "null")}, false},
		{"no origin", req{headers: h("X-Kit-Console", "1")}, false},
		{"a Referer is not an Origin", req{headers: h("X-Kit-Console", "1", "Referer", "https://console.example/page")}, false},
		{"two Origin headers", req{headers: h("X-Kit-Console", "1", "Origin", "https://console.example", "Origin", "https://evil.example")}, false},
		{"Sec-Fetch-Site same-site", req{headers: h("X-Kit-Console", "1", "Origin", "https://console.example", "Sec-Fetch-Site", "same-site")}, false},
		{"Sec-Fetch-Site cross-site", req{headers: h("X-Kit-Console", "1", "Origin", "https://console.example", "Sec-Fetch-Site", "cross-site")}, false},
		{"the request's own host is not enough without SameHost", req{host: "other.example", headers: h("X-Kit-Console", "1", "Origin", "https://other.example")}, false},
		{"GET passes", req{method: "GET"}, true},
		{"HEAD passes", req{method: "HEAD"}, true},
		{"OPTIONS passes", req{method: "OPTIONS"}, true},
		{"PUT is a write", req{method: "PUT"}, false},
		{"PATCH is a write", req{method: "PATCH"}, false},
		{"DELETE is a write", req{method: "DELETE"}, false},
		{"an unknown method is a write", req{method: "PURGE"}, false},
	} {
		if got := p.Allowed(c.q.build()); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// A personal app: listed origins or its own host, and callers with no
// Origin (native apps). The cases of session.CrossSiteWrite.
func TestSameHostPolicy(t *testing.T) {
	p := writecheck.Policy{Origins: []string{"https://web.example"}, SameHost: true, NoOrigin: true}
	for _, c := range []struct {
		name string
		q    req
		want bool
	}{
		{"no origin", req{host: "app.example"}, true},
		{"listed origin", req{host: "api.example", headers: h("Origin", "https://web.example")}, true},
		{"listed origin is not held to Sec-Fetch-Site", req{host: "api.example", headers: h("Origin", "https://web.example", "Sec-Fetch-Site", "same-site")}, true},
		{"own host over https", req{host: "app.example", headers: h("Origin", "https://app.example")}, true},
		{"own host, default port written out", req{host: "app.example", headers: h("Origin", "https://app.example:443")}, true},
		{"own host, host in another case", req{host: "App.Example", headers: h("Origin", "https://app.example")}, true},
		{"own host, default port on the host", req{host: "app.example:443", headers: h("Origin", "https://app.example")}, true},
		{"own host, default port on both", req{host: "app.example:443", headers: h("Origin", "https://app.example:443")}, true},
		{"own host, http's port on the host", req{host: "app.example:80", headers: h("Origin", "https://app.example")}, false},
		{"own host over http", req{host: "app.example", headers: h("Origin", "http://app.example")}, false},
		{"own host on another port", req{host: "app.example", headers: h("Origin", "https://app.example:8443")}, false},
		{"another site", req{host: "app.example", headers: h("Origin", "https://evil.example")}, false},
		{"a look-alike prefix", req{host: "app.example", headers: h("Origin", "https://app.example.evil.test")}, false},
		{"origin null", req{host: "app.example", headers: h("Origin", "null")}, false},
		{"not a URL", req{host: "app.example", headers: h("Origin", "app.example")}, false},
		{"two Origin headers", req{host: "app.example", headers: h("Origin", "https://app.example", "Origin", "https://app.example")}, false},
		{"loopback to loopback, any ports", req{host: "localhost:8788", headers: h("Origin", "http://localhost:5174")}, true},
		{"loopback names mix", req{host: "127.0.0.1:8788", headers: h("Origin", "http://[::1]:5174")}, true},
		{"loopback origin to a real host", req{host: "app.example", headers: h("Origin", "http://localhost:5174")}, false},
		{"real origin to a loopback host", req{host: "localhost:8788", headers: h("Origin", "https://evil.example")}, false},
		{"localhost look-alike", req{host: "localhost:8788", headers: h("Origin", "http://localhost.evil.test")}, false},
	} {
		if got := p.Allowed(c.q.build()); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}

	// A forwarded host replaces r.Host.
	fwd := writecheck.Policy{SameHost: true, Host: func(r *http.Request) string { return r.Header.Get("X-Test-Host") }}
	q := req{host: "internal:3000", headers: h("Origin", "https://app.example", "X-Test-Host", "app.example")}
	if !fwd.Allowed(q.build()) {
		t.Error("the forwarded host was not used")
	}
	q.headers["X-Test-Host"] = []string{"other.example"}
	if fwd.Allowed(q.build()) {
		t.Error("r.Host was used although Host is set")
	}
}

func TestZeroPolicyRefusesEveryWrite(t *testing.T) {
	var p writecheck.Policy
	for _, q := range []req{
		{},
		{host: "app.example", headers: h("Origin", "https://app.example")},
		{host: "localhost", headers: h("Origin", "http://localhost")},
	} {
		if p.Allowed(q.build()) {
			t.Errorf("the zero Policy allowed %+v", q)
		}
	}
	if !p.Allowed(req{method: "GET"}.build()) {
		t.Error("the zero Policy refused a GET")
	}
}
