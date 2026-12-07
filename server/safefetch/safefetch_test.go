package safefetch_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/safefetch"
)

// fixture is a local TLS server (httptest's certificate is valid for
// example.com) reached through the guard: names resolve to the addresses the
// test gives, the guard checks them, and the dial lands on the local server
// whatever address passed.
type fixture struct {
	t       *testing.T
	srv     *httptest.Server
	plain   *httptest.Server
	mu      sync.Mutex
	hosts   map[string][]netip.Addr
	dialed  []string
	handler http.HandlerFunc
}

const public = "93.184.216.10"

func newFixture(t *testing.T) *fixture {
	f := &fixture{t: t, hosts: map[string][]netip.Addr{}}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		h := f.handler
		f.mu.Unlock()
		h(w, r)
	})
	f.srv = httptest.NewTLSServer(h)
	f.plain = httptest.NewServer(h)
	t.Cleanup(f.srv.Close)
	t.Cleanup(f.plain.Close)
	f.resolve("example.com", public)
	f.handle(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<p>hello</p>")
	})
	return f
}

func (f *fixture) handle(h http.HandlerFunc) {
	f.mu.Lock()
	f.handler = h
	f.mu.Unlock()
}

func (f *fixture) resolve(host string, addrs ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hosts[host] = nil
	for _, a := range addrs {
		f.hosts[host] = append(f.hosts[host], netip.MustParseAddr(a))
	}
}

func (f *fixture) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.hosts[host]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	return a, nil
}

func (f *fixture) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	f.mu.Lock()
	f.dialed = append(f.dialed, addr)
	f.mu.Unlock()
	target := f.srv.Listener.Addr().String()
	if strings.HasSuffix(addr, ":80") {
		target = f.plain.Listener.Addr().String()
	}
	return (&net.Dialer{}).DialContext(ctx, network, target)
}

func (f *fixture) dials() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.dialed...)
}

func (f *fixture) client(o safefetch.Options) *safefetch.Client {
	pool := x509.NewCertPool()
	pool.AddCert(f.srv.Certificate())
	o.Resolver, o.Dial, o.TLS = f, f.dial, &tls.Config{RootCAs: pool}
	return safefetch.New(o)
}

func code(err error) string {
	var e *safefetch.Error
	if errors.As(err, &e) {
		return e.Code
	}
	if err == nil {
		return ""
	}
	return "other: " + err.Error()
}

func TestGet(t *testing.T) {
	f := newFixture(t)
	res, err := f.client(safefetch.Options{ContentTypes: []string{"text/html"}, UserAgent: "Kit/1.0"}).Get(context.Background(), "https://example.com/page?x=1")
	if err != nil {
		t.Fatal(err)
	}
	if res.URL != "https://example.com/page?x=1" || res.Status != 200 || res.ContentType != "text/html" || string(res.Body) != "<p>hello</p>" {
		t.Errorf("got %+v", res)
	}
	// The connection went to the checked address, by IP.
	if d := f.dials(); len(d) != 1 || d[0] != public+":443" {
		t.Errorf("dialled %v", d)
	}
}

func TestGetSendsAcceptAndUserAgent(t *testing.T) {
	f := newFixture(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/rss+xml, text/xml" || r.Header.Get("User-Agent") != "Kit/1.0" || r.Method != "GET" {
			t.Errorf("request: %s %v", r.Method, r.Header)
		}
		w.Header().Set("Content-Type", "TEXT/XML")
	})
	if _, err := f.client(safefetch.Options{ContentTypes: []string{"application/rss+xml", "text/xml"}, UserAgent: "Kit/1.0"}).Get(context.Background(), "https://example.com/"); err != nil {
		t.Error(err)
	}
}

func TestURLRules(t *testing.T) {
	f := newFixture(t)
	c := f.client(safefetch.Options{})
	for u, want := range map[string]string{
		"http://example.com/":             safefetch.CodeScheme,
		"ftp://example.com/":              safefetch.CodeScheme,
		"file:///etc/passwd":              safefetch.CodeScheme,
		"example.com/page":                safefetch.CodeScheme,
		"//example.com/":                  safefetch.CodeScheme,
		"https://":                        safefetch.CodeInvalidURL,
		"https://user:pw@example.com/":    safefetch.CodeInvalidURL,
		"https://user@example.com/":       safefetch.CodeInvalidURL,
		"https://example.com:8443/":       safefetch.CodeInvalidURL,
		"https://example.com:80/":         safefetch.CodeInvalidURL,
		"https://[fe80::1%25eth0]/":       safefetch.CodeInvalidURL,
		"https://exa mple.com/":           safefetch.CodeInvalidURL,
		"https://example.com:443/":        "",
		"https://EXAMPLE.com/":            safefetch.CodeDNSFailed, // the fixture knows only the lower-case name
		"https://unknown.example/":        safefetch.CodeDNSFailed,
		"https://127.0.0.1/":              safefetch.CodeBlockedAddress,
		"https://10.0.0.1/":               safefetch.CodeBlockedAddress,
		"https://[::1]/":                  safefetch.CodeBlockedAddress,
		"https://[::ffff:127.0.0.1]/":     safefetch.CodeBlockedAddress,
		"https://169.254.169.254/latest/": safefetch.CodeBlockedAddress,
	} {
		_, err := c.Get(context.Background(), u)
		if got := code(err); got != want {
			t.Errorf("%s: %q, want %q", u, got, want)
		}
	}
	// Nothing but the one good URL reached a socket.
	if d := f.dials(); len(d) != 1 {
		t.Errorf("dialled %v", d)
	}
}

// The addresses of Deploybot's hostile-resolution test, and the union of the
// three products' block lists.
func TestGuardRefusesHostileResolutions(t *testing.T) {
	for _, addr := range []string{
		"127.0.0.1", "10.0.0.1", "169.254.169.254", "::1", "100.64.0.1", "::ffff:127.0.0.1",
		"0.0.0.0", "::", "224.0.0.1", "ff02::1", "172.16.0.1", "192.168.1.1", "fd00::1",
		"64:ff9b::a9fe:a9fe", "::7f00:1", "2002:7f00:1::", "168.63.129.16",
		"64:ff9b::a9fe:a9fe%x", "::a00:1%1", "2002:7f00:1::%x", "fec0::1%x", "fe80::1%eth0",
		"192.88.99.1", "2001:0:4136:e378:8000:63bf:3fff:fdd2", "2001:db8::1", "2001:10::1", "fd00:ec2::254",
	} {
		f := newFixture(t)
		f.resolve("example.com", addr)
		_, err := f.client(safefetch.Options{}).Get(context.Background(), "https://example.com/")
		if code(err) != safefetch.CodeBlockedAddress {
			t.Errorf("%s: %v", addr, err)
		}
		if d := f.dials(); len(d) != 0 {
			t.Errorf("%s: dialled %v", addr, d)
		}
	}
}

// One blocked address among public ones refuses the host: whoever answers
// the lookup chooses the order.
func TestGuardRefusesAMixedAnswer(t *testing.T) {
	for _, addrs := range [][]string{{public, "10.0.0.1"}, {"127.0.0.1", public}, {public, "2606:4700::1", "fe80::1"}} {
		f := newFixture(t)
		f.resolve("example.com", addrs...)
		_, err := f.client(safefetch.Options{}).Get(context.Background(), "https://example.com/")
		if code(err) != safefetch.CodeBlockedAddress || len(f.dials()) != 0 {
			t.Errorf("%v: %v, dialled %v", addrs, err, f.dials())
		}
	}
}

// A name that answers with a public address for the first request and a
// private one for the next connection (DNS rebinding) is refused at the
// second connect: the check is at dial time, not before it.
func TestGuardPublicThenPrivate(t *testing.T) {
	f := newFixture(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Connection", "close")
		fmt.Fprint(w, "ok")
	})
	c := f.client(safefetch.Options{})
	if _, err := c.Get(context.Background(), "https://example.com/"); err != nil {
		t.Fatal(err)
	}
	f.resolve("example.com", "169.254.169.254")
	if _, err := c.Get(context.Background(), "https://example.com/"); code(err) != safefetch.CodeBlockedAddress {
		t.Errorf("after the answer changed: %v", err)
	}
	if d := f.dials(); len(d) != 1 {
		t.Errorf("dialled %v", d)
	}
}

func TestBlocked(t *testing.T) {
	for _, a := range []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1",
		"0.0.0.0", "0.1.2.3", "224.0.0.1", "255.255.255.255", "::1", "::", "fe80::1", "fc00::1", "fd12::1",
		"ff02::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254",
		"192.0.0.8", "192.0.2.1", "198.18.0.1", "198.19.255.1", "198.51.100.1", "203.0.113.10", "240.0.0.1",
		"168.63.129.16", "64:ff9b::a9fe:a9fe", "64:ff9b:1::1", "::7f00:1", "::ffff:0:127.0.0.1", "::ffff:0:a9fe:a9fe", "2002:7f00:1::", "100::1", "fec0::1",
		"::ffff:192.0.2.1", "192.88.99.2", "2001::1", "2001:10::1", "2001:db8:1::1",
		"64:ff9b::a9fe:a9fe%x", "::a00:1%1", "2002:7f00:1::%x", "fec0::1%x", "fe80::1%eth0", "2606:4700::1%x",
	} {
		if !safefetch.Blocked(netip.MustParseAddr(a)) {
			t.Errorf("%s is not blocked", a)
		}
	}
	for _, a := range []string{"93.184.216.10", "140.82.112.33", "2606:4700::1", "100.128.0.1", "168.63.129.17", "64:ff9b:2::1", "2003::1", "::ffff:93.184.216.10", "192.88.98.1", "2001:1::1"} {
		if safefetch.Blocked(netip.MustParseAddr(a)) {
			t.Errorf("%s is blocked", a)
		}
	}
	if !safefetch.Blocked(netip.Addr{}) {
		t.Error("the zero Addr is not blocked")
	}
}

func TestRedirects(t *testing.T) {
	f := newFixture(t)
	f.resolve("other.example.com", "140.82.112.33")
	f.resolve("inside.example.com", "10.0.0.5")
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a":
			http.Redirect(w, r, "/b", http.StatusFound)
		case "/b":
			http.Redirect(w, r, "https://other.example.com/c", http.StatusMovedPermanently)
		case "/c":
			fmt.Fprint(w, "done at "+r.Host)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusTemporaryRedirect)
		case "/to-private":
			http.Redirect(w, r, "https://inside.example.com/", http.StatusFound)
		case "/to-literal":
			http.Redirect(w, r, "https://169.254.169.254/latest/meta-data/", http.StatusFound)
		case "/to-http":
			http.Redirect(w, r, "http://example.com/c", http.StatusFound)
		case "/to-port":
			http.Redirect(w, r, "https://example.com:8443/c", http.StatusFound)
		case "/to-user":
			http.Redirect(w, r, "https://u:p@example.com/c", http.StatusFound)
		case "/to-file":
			w.Header().Set("Location", "file:///etc/passwd")
			w.WriteHeader(http.StatusFound)
		case "/no-location":
			w.WriteHeader(http.StatusFound)
		case "/bad-location":
			w.Header().Set("Location", "https://exa mple.com/%zz")
			w.WriteHeader(http.StatusFound)
		}
	})
	c := f.client(safefetch.Options{})
	res, err := c.Get(context.Background(), "https://example.com/a")
	if err != nil || string(res.Body) != "done at other.example.com" || res.URL != "https://other.example.com/c" {
		t.Fatalf("followed: %+v, %v", res, err)
	}
	for path, want := range map[string]string{
		"/loop":         safefetch.CodeRedirectLimit,
		"/to-private":   safefetch.CodeBlockedAddress,
		"/to-literal":   safefetch.CodeBlockedAddress,
		"/to-http":      safefetch.CodeScheme,
		"/to-port":      safefetch.CodeInvalidURL,
		"/to-user":      safefetch.CodeInvalidURL,
		"/to-file":      safefetch.CodeScheme,
		"/no-location":  safefetch.CodeRedirectInvalid,
		"/bad-location": safefetch.CodeRedirectInvalid,
	} {
		if _, err := c.Get(context.Background(), "https://example.com"+path); code(err) != want {
			t.Errorf("%s: %v, want %s", path, err, want)
		}
	}
	for _, d := range f.dials() {
		if !strings.HasPrefix(d, public+":") && !strings.HasPrefix(d, "140.82.112.33:") {
			t.Errorf("dialled %s", d)
		}
	}

	// The limit counts redirects: two are followed with MaxRedirects 2, not
	// with 1; a negative value follows none.
	if _, err := f.client(safefetch.Options{MaxRedirects: 2}).Get(context.Background(), "https://example.com/a"); err != nil {
		t.Errorf("MaxRedirects 2: %v", err)
	}
	if _, err := f.client(safefetch.Options{MaxRedirects: 1}).Get(context.Background(), "https://example.com/a"); code(err) != safefetch.CodeRedirectLimit {
		t.Errorf("MaxRedirects 1: %v", err)
	}
	if _, err := f.client(safefetch.Options{MaxRedirects: -1}).Get(context.Background(), "https://example.com/b"); code(err) != safefetch.CodeRedirectLimit {
		t.Errorf("MaxRedirects -1: %v", err)
	}
}

func TestStatusTypeAndSize(t *testing.T) {
	f := newFixture(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/404":
			http.NotFound(w, r)
		case "/500":
			w.WriteHeader(500)
		case "/pdf":
			w.Header().Set("Content-Type", "application/pdf")
		case "/none":
			w.Header()["Content-Type"] = nil
		case "/declared":
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Length", "2000")
			w.Write(make([]byte, 2000))
		case "/chunked":
			w.Header().Set("Content-Type", "text/html")
			for range 20 {
				w.Write(make([]byte, 100))
				w.(http.Flusher).Flush()
			}
		case "/exact":
			w.Header().Set("Content-Type", "text/html")
			w.Write(make([]byte, 1000))
		}
	})
	c := f.client(safefetch.Options{ContentTypes: []string{"text/html"}, MaxBytes: 1000})
	for path, want := range map[string]string{
		"/404":      safefetch.CodeHTTPError,
		"/500":      safefetch.CodeHTTPError,
		"/pdf":      safefetch.CodeContentType,
		"/none":     safefetch.CodeContentType,
		"/declared": safefetch.CodeTooLarge,
		"/chunked":  safefetch.CodeTooLarge,
		"/exact":    "",
	} {
		_, err := c.Get(context.Background(), "https://example.com"+path)
		if code(err) != want {
			t.Errorf("%s: %v, want %q", path, err, want)
		}
	}
	var e *safefetch.Error
	_, err := c.Get(context.Background(), "https://example.com/404")
	if !errors.As(err, &e) || e.Detail != "status 404" || strings.Contains(e.Error(), "example.com") {
		t.Errorf("http_error detail: %v", err)
	}
	// No ContentTypes: any type passes.
	if _, err := f.client(safefetch.Options{}).Get(context.Background(), "https://example.com/pdf"); err != nil {
		t.Errorf("any type: %v", err)
	}
}

func TestTimeoutAndCancel(t *testing.T) {
	f := newFixture(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow-body" {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("start"))
			w.(http.Flusher).Flush()
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	c := f.client(safefetch.Options{Timeout: 150 * time.Millisecond})
	for _, path := range []string{"/slow-headers", "/slow-body"} {
		start := time.Now()
		_, err := c.Get(context.Background(), "https://example.com"+path)
		if code(err) != safefetch.CodeTimeout || time.Since(start) > 2*time.Second {
			t.Errorf("%s: %v after %v", path, err, time.Since(start))
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(30 * time.Millisecond); cancel() }()
	if _, err := c.Get(ctx, "https://example.com/slow-headers"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	// A cancel while the body is arriving is an error too, never the part
	// of the page that got here.
	ctx, cancel = context.WithCancel(context.Background())
	go func() { time.Sleep(30 * time.Millisecond); cancel() }()
	if res, err := c.Get(ctx, "https://example.com/slow-body"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled in the body: %v %v", res, err)
	}
}

func TestAllowHTTP(t *testing.T) {
	f := newFixture(t)
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/up" {
			http.Redirect(w, r, "https://example.com/done", http.StatusFound)
			return
		}
		fmt.Fprint(w, "ok")
	})
	c := f.client(safefetch.Options{AllowHTTP: true})
	if res, err := c.Get(context.Background(), "http://example.com/up"); err != nil || res.URL != "https://example.com/done" {
		t.Errorf("http then https: %+v, %v", res, err)
	}
	if d := f.dials(); len(d) != 2 || d[0] != public+":80" || d[1] != public+":443" {
		t.Errorf("dialled %v", d)
	}
	for u, want := range map[string]string{
		"http://example.com:8080/": safefetch.CodeInvalidURL,
		"http://example.com:443/":  safefetch.CodeInvalidURL,
		"https://example.com:80/":  safefetch.CodeInvalidURL,
		"ftp://example.com/":       safefetch.CodeScheme,
		"http://127.0.0.1/":        safefetch.CodeBlockedAddress,
	} {
		if _, err := c.Get(context.Background(), u); code(err) != want {
			t.Errorf("%s: %v, want %s", u, err, want)
		}
	}
}

func TestAllowHost(t *testing.T) {
	f := newFixture(t)
	f.resolve("other.example.com", "140.82.112.33")
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/away" {
			http.Redirect(w, r, "https://other.example.com/", http.StatusFound)
			return
		}
		fmt.Fprint(w, "ok")
	})
	var asked []string
	c := f.client(safefetch.Options{AllowHost: func(h string) bool {
		asked = append(asked, h)
		return h == "example.com"
	}})
	if _, err := c.Get(context.Background(), "https://example.com/"); err != nil {
		t.Error(err)
	}
	if _, err := c.Get(context.Background(), "https://other.example.com/"); code(err) != safefetch.CodeBlockedAddress {
		t.Errorf("another host: %v", err)
	}
	if _, err := c.Get(context.Background(), "https://example.com/away"); code(err) != safefetch.CodeBlockedAddress {
		t.Errorf("redirect to another host: %v", err)
	}
	for _, d := range f.dials() {
		if !strings.HasPrefix(d, public+":") {
			t.Errorf("dialled %s", d)
		}
	}
	if len(asked) == 0 || asked[0] != "example.com" {
		t.Errorf("asked %v", asked)
	}
	// An allowed host that resolves to a private address is still refused.
	f.resolve("example.com", "10.0.0.1")
	if _, err := f.client(safefetch.Options{AllowHost: func(string) bool { return true }}).Get(context.Background(), "https://example.com/"); code(err) != safefetch.CodeBlockedAddress {
		t.Errorf("allowed host, private address: %v", err)
	}
}

func TestAllowPrivate(t *testing.T) {
	f := newFixture(t)
	f.resolve("example.com", "127.0.0.1")
	c := f.client(safefetch.Options{AllowPrivate: true})
	if _, err := c.Get(context.Background(), "https://example.com:8443/"); err != nil {
		t.Errorf("private address and port: %v", err)
	}
	// The scheme and user-name rules stay.
	if _, err := c.Get(context.Background(), "http://example.com/"); code(err) != safefetch.CodeScheme {
		t.Errorf("http: %v", err)
	}
	if _, err := c.Get(context.Background(), "https://u@example.com/"); code(err) != safefetch.CodeInvalidURL {
		t.Errorf("user name: %v", err)
	}
}

// The guarded client for a caller's own protocol: the same URL and address
// checks on the first request and on redirects, a redirect limit, and no
// Authorization on another host.
func TestHTTPClient(t *testing.T) {
	f := newFixture(t)
	f.resolve("sub.example.com", "140.82.112.33")
	f.resolve("inside.example.com", "192.168.1.1")
	var auth []string
	f.handle(func(w http.ResponseWriter, r *http.Request) {
		auth = append(auth, r.Host+" "+r.Header.Get("Authorization")+r.Header.Get("Cookie"))
		switch r.URL.Path {
		case "/sub":
			http.Redirect(w, r, "https://sub.example.com/end", http.StatusTemporaryRedirect)
		case "/same":
			http.Redirect(w, r, "/end", http.StatusTemporaryRedirect)
		case "/inside":
			http.Redirect(w, r, "https://inside.example.com/", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			fmt.Fprint(w, "ok")
		}
	})
	hc := f.client(safefetch.Options{MaxRedirects: 3}).HTTP()
	do := func(u string) error {
		req, _ := http.NewRequest("GET", u, nil)
		req.Header.Set("Authorization", "Bearer secret")
		req.Header.Set("Cookie", ";c=1")
		res, err := hc.Do(req)
		if err == nil {
			res.Body.Close()
		}
		return err
	}
	if err := do("https://example.com/same"); err != nil {
		t.Fatal(err)
	}
	if err := do("https://example.com/sub"); err != nil {
		t.Fatal(err)
	}
	want := []string{"example.com Bearer secret;c=1", "example.com Bearer secret;c=1", "example.com Bearer secret;c=1", "sub.example.com "}
	if fmt.Sprint(auth) != fmt.Sprint(want) {
		t.Errorf("Authorization seen: %q", auth)
	}
	for u, wantCode := range map[string]string{
		"https://example.com/inside":     safefetch.CodeBlockedAddress,
		"https://example.com/loop":       safefetch.CodeRedirectLimit,
		"http://example.com/":            safefetch.CodeScheme,
		"https://example.com:8443/":      safefetch.CodeInvalidURL,
		"https://u:p@example.com/":       safefetch.CodeInvalidURL,
		"https://10.0.0.1/":              safefetch.CodeBlockedAddress,
		"https://inside.example.com/v2/": safefetch.CodeBlockedAddress,
		"https://unknown.example/v2/":    safefetch.CodeDNSFailed,
		"https://[fe80::1%25eth0]/v2/":   safefetch.CodeInvalidURL,
	} {
		if got := code(do(u)); got != wantCode {
			t.Errorf("%s: %s, want %s", u, got, wantCode)
		}
	}
	for _, d := range f.dials() {
		if !strings.HasPrefix(d, public+":443") && !strings.HasPrefix(d, "140.82.112.33:443") {
			t.Errorf("dialled %s", d)
		}
	}
}

// The environment's proxy is never used: a proxy could reach anything.
func TestNoProxyFromTheEnvironment(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	f := newFixture(t)
	if _, err := f.client(safefetch.Options{}).Get(context.Background(), "https://example.com/"); err != nil {
		t.Errorf("with a proxy in the environment: %v", err)
	}
	if d := f.dials(); len(d) != 1 || d[0] != public+":443" {
		t.Errorf("dialled %v", d)
	}
}
