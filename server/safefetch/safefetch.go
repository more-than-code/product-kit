// Package safefetch fetches a web address that a user gave the product,
// without letting it reach anything but the public internet.
//
// A server that fetches user-given URLs can be pointed at its own network:
// loopback services, private ranges, the cloud metadata address. Every
// connection here goes through one guard:
//
//   - https only (http too with AllowHTTP), the scheme's default port, no
//     user name or password in the URL, and optionally only hosts the product
//     allows;
//   - a host is refused when any address it resolves to is not public
//     (Blocked), and the connection is made to the checked address itself,
//     with a second check on the socket, so a name that changes its answer
//     between the check and the connect gets nowhere;
//   - redirects are limited and every hop is checked the same way;
//   - no proxy from the environment.
//
// Get reads one page under a deadline, a size cap and a list of content
// types. HTTP is the guarded *http.Client for a caller with its own protocol.
package safefetch

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The codes of an Error.
const (
	CodeInvalidURL      = "invalid_url"      // not a URL, or one with a user name, a port or a zone
	CodeScheme          = "scheme"           // not https (or http with AllowHTTP)
	CodeBlockedAddress  = "blocked_address"  // a host, address or port the guard refuses
	CodeDNSFailed       = "dns_failed"       // the host has no address
	CodeRedirectLimit   = "redirect_limit"   // more redirects than MaxRedirects
	CodeRedirectInvalid = "redirect_invalid" // a redirect with no usable Location
	CodeHTTPError       = "http_error"       // a status outside 200 to 299
	CodeContentType     = "content_type"     // a content type not in ContentTypes
	CodeTooLarge        = "too_large"        // a body over MaxBytes
	CodeTimeout         = "timeout"          // the deadline passed
	CodeNetwork         = "network"          // any other failure to connect or read
)

// Error is every refusal and failure of this package. Code is one of the
// constants above, stable for a product's own answers; Detail is for logs
// and never holds the URL.
type Error struct {
	Code   string
	Detail string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return "safefetch: " + e.Code
	}
	return "safefetch: " + e.Code + ": " + e.Detail
}

// Defaults of Options.
const (
	DefaultMaxRedirects = 5
	DefaultTimeout      = 10 * time.Second
	DefaultMaxBytes     = 2 << 20
)

// Options configure a Client. The zero value is the production setting:
// https only, five redirects, ten seconds, 2 MiB, any content type, any
// public host.
type Options struct {
	// AllowHTTP also allows http URLs, on port 80. That includes a redirect
	// from an https page down to http.
	AllowHTTP bool
	// MaxRedirects is the most redirects one request follows; 0 means
	// DefaultMaxRedirects, a negative value refuses every redirect.
	MaxRedirects int
	// Timeout bounds one Get from the first lookup to the last body byte,
	// and each wait for a connection (the lookup and every address tried,
	// together) or for response headers on HTTP's client; 0 means
	// DefaultTimeout.
	Timeout time.Duration
	// MaxBytes caps the body Get reads, after decompression; 0 means
	// DefaultMaxBytes.
	MaxBytes int64
	// ContentTypes are the media types Get accepts ("text/html"), compared
	// without parameters; empty accepts any. They are also sent as Accept.
	ContentTypes []string
	// UserAgent is the User-Agent Get sends; empty sends Go's default.
	UserAgent string
	// AllowHost, when set, is asked for the lower-case host name of the
	// first URL and of every redirect; false refuses it. Use it to keep a
	// fetch on a known set of sites; a refused host is a blocked_address.
	// The address checks still apply.
	AllowHost func(host string) bool
	// AllowPrivate lifts the address and port checks, for development
	// against a local server only. The scheme, user name, redirect and
	// AllowHost rules still apply.
	AllowPrivate bool

	// Resolver replaces net.DefaultResolver. Tests feed hostile answers here.
	Resolver Resolver
	// Dial replaces the TCP dial to one checked IP:port. Tests use it to
	// reach a local server while the guard checks the resolved address; it
	// bypasses the socket check, so never set it in production.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// TLS replaces the TLS settings (tests supply their own roots).
	TLS *tls.Config
}

// Client fetches under one set of Options. Safe for concurrent use; make one
// and keep it, so connections are reused.
type Client struct {
	opts  Options
	guard *guard
	rt    http.RoundTripper // Get: one hop at a time, redirects handled here
	auto  *http.Client      // HTTP: redirects followed under CheckRedirect
}

// New returns a Client.
func New(opts Options) *Client {
	if opts.MaxRedirects == 0 {
		opts.MaxRedirects = DefaultMaxRedirects
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = DefaultMaxBytes
	}
	g := &guard{allowHTTP: opts.AllowHTTP, allowPrivate: opts.AllowPrivate, allowHost: opts.AllowHost, resolver: opts.Resolver, dial: opts.Dial, timeout: opts.Timeout}
	if g.resolver == nil {
		g.resolver = net.DefaultResolver
	}
	if g.dial == nil {
		d := g.dialer()
		d.Timeout = opts.Timeout
		g.dial = d.DialContext
	}
	tlsConf := opts.TLS
	if tlsConf == nil {
		tlsConf = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	rt := &checked{guard: g, next: &http.Transport{
		Proxy:                  nil,
		DialContext:            g.dialContext,
		TLSClientConfig:        tlsConf,
		TLSHandshakeTimeout:    opts.Timeout,
		ResponseHeaderTimeout:  opts.Timeout,
		MaxResponseHeaderBytes: 32 << 10,
		MaxIdleConns:           16,
		IdleConnTimeout:        30 * time.Second,
		ForceAttemptHTTP2:      true,
	}}
	c := &Client{opts: opts, guard: g, rt: rt}
	c.auto = &http.Client{Transport: rt, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if opts.MaxRedirects < 0 || len(via) > opts.MaxRedirects {
			return &Error{Code: CodeRedirectLimit}
		}
		// Go keeps Authorization and Cookie on a redirect to a subdomain;
		// drop them on any change of host.
		if req.URL.Host != via[0].URL.Host {
			req.Header.Del("Authorization")
			req.Header.Del("Cookie")
		}
		return nil
	}}
	return c
}

// checked refuses a request whose URL breaks the rule before anything is
// sent. It sees the first request and every redirect of both clients.
type checked struct {
	guard *guard
	next  http.RoundTripper
}

func (t *checked) RoundTrip(r *http.Request) (*http.Response, error) {
	if e := t.guard.checkURL(r.URL); e != nil {
		return nil, e
	}
	return t.next.RoundTrip(r)
}

// HTTP is the guarded client, for a caller that speaks its own protocol
// (a container registry's, say). Every request and redirect goes through the
// URL and address checks; redirects stop at MaxRedirects and lose
// Authorization and Cookie when the host changes. A refusal is an *Error inside the
// *url.Error the client returns (errors.As finds it). The size cap, the
// content types and the overall deadline are Get's: here the caller bounds
// the body and passes a context with a deadline.
func (c *Client) HTTP() *http.Client { return c.auto }

// Result is a page Get read.
type Result struct {
	// URL is the address the body came from, after redirects.
	URL string
	// Status is the response status, 200 to 299.
	Status int
	// ContentType is the media type without parameters, in lower case.
	ContentType string
	Body        []byte
}

// Get reads rawURL with a GET. Every failure is an *Error with a code,
// except a cancelled ctx, which is returned as ctx's own error.
func (c *Client) Get(ctx context.Context, rawURL string) (*Result, error) {
	ctx, cancel := context.WithTimeout(ctx, c.opts.Timeout)
	defer cancel()
	res, err := c.get(ctx, rawURL)
	if err == nil {
		return res, nil
	}
	var e *Error
	switch {
	case errors.As(err, &e):
		return nil, e
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, &Error{Code: CodeTimeout}
	case ctx.Err() != nil:
		return nil, ctx.Err()
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return nil, &Error{Code: CodeTimeout}
	}
	return nil, &Error{Code: CodeNetwork, Detail: detail(err)}
}

func (c *Client) get(ctx context.Context, rawURL string) (*Result, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, &Error{Code: CodeInvalidURL}
	}
	for redirects := 0; ; redirects++ {
		if e := c.guard.checkURL(u); e != nil {
			return nil, e
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, &Error{Code: CodeInvalidURL}
		}
		if len(c.opts.ContentTypes) > 0 {
			req.Header.Set("Accept", strings.Join(c.opts.ContentTypes, ", "))
		}
		if c.opts.UserAgent != "" {
			req.Header.Set("User-Agent", c.opts.UserAgent)
		}
		res, err := c.rt.RoundTrip(req)
		if err != nil {
			return nil, err
		}
		switch res.StatusCode {
		case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			res.Body.Close()
			if c.opts.MaxRedirects < 0 || redirects >= c.opts.MaxRedirects {
				return nil, &Error{Code: CodeRedirectLimit}
			}
			loc := res.Header.Get("Location")
			if loc == "" {
				return nil, &Error{Code: CodeRedirectInvalid}
			}
			next, err := u.Parse(loc)
			if err != nil {
				return nil, &Error{Code: CodeRedirectInvalid}
			}
			u = next
			continue
		}
		defer res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode > 299 {
			return nil, &Error{Code: CodeHTTPError, Detail: "status " + strconv.Itoa(res.StatusCode)}
		}
		ct, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
		if len(c.opts.ContentTypes) > 0 && !slices.ContainsFunc(c.opts.ContentTypes, func(t string) bool { return strings.EqualFold(t, ct) }) {
			return nil, &Error{Code: CodeContentType}
		}
		if res.ContentLength > c.opts.MaxBytes {
			return nil, &Error{Code: CodeTooLarge}
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, c.opts.MaxBytes+1))
		if err != nil {
			return nil, err
		}
		// A read cut short by the deadline or a cancel can end without an
		// error (seen on a chunked HTTP/1.1 body): never hand that back as
		// a whole page.
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if int64(len(body)) > c.opts.MaxBytes {
			return nil, &Error{Code: CodeTooLarge}
		}
		return &Result{URL: u.String(), Status: res.StatusCode, ContentType: ct, Body: body}, nil
	}
}

// detail is err for a log line, without the URL a *url.Error carries.
func detail(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	s := err.Error()
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}
