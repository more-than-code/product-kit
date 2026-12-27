// Package uploadlink lets an agent send files to a product without typing
// them into a tool call: the product's tool answers a temporary link, and the
// agent sends each file to it with an ordinary HTTP PUT.
//
// A link is sealed (server/seal), so no table holds it and nobody can read or
// forge it. It takes files until it expires and can do nothing else. Its
// secret travels in the Authorization header, never in the address, because
// addresses end up in the logs of proxies and hosts.
//
// Which files are accepted, checking what is in them, storing them and who
// may ask for a link stay the product's.
package uploadlink

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/clientip"
	"github.com/more-than-code/product-kit/server/ratelimit"
	"github.com/more-than-code/product-kit/server/seal"
)

const (
	// DefaultLife is how long a link works when Request.Life is zero.
	DefaultLife = 15 * time.Minute
	// MaxLife is the longest a link may work. An agent that needs longer
	// asks for a new one.
	MaxLife = time.Hour
	// MaxSubject is the most bytes a Request.Subject may have: the sealed
	// link must fit in a header behind any proxy.
	MaxSubject = 4096

	defaultUploadTime = 2 * time.Minute
	defaultAtOnce     = 8
	defaultPerLink    = 120
	defaultBad        = 20

	// maxSecret is longer than any secret Make returns (MaxSubject, the
	// claims beside it, the seal and base64).
	maxSecret = 6 << 10
)

// Config is one kind of upload. A product with two kinds makes two Links,
// each with its own Purpose.
type Config struct {
	// Box seals the links. Give it a key of its own: changing that key ends
	// every link that is out.
	Box *seal.Box
	// Purpose says what the uploads are, such as "library-file". A link made
	// for one purpose is refused by every other.
	Purpose string
	// URL is where the handler is mounted, without the file's name:
	// "https://mcp.example.com/uploads" for "PUT /uploads/{name}". It must be
	// https, or http to this machine.
	URL string
	// MaxBytes is the most bytes one file may have. A Request may ask for
	// less.
	MaxBytes int64

	// Allowed says whether the link's files may still be taken: the person
	// who asked for it is not blocked, still has the role, and has not
	// disconnected the agent. It runs for every file, before the file is
	// read, and it is required. False answers as a link that never existed.
	Allowed func(ctx context.Context, c Claims) (bool, error)
	// Take checks and stores one file. It must read the file to its end, or
	// return an error. What it returns is the sender's answer, as JSON; nil
	// answers the file's name, size and SHA-256. A *Refusal is told to the
	// sender; any other error is logged and answers 500.
	Take func(ctx context.Context, f *File) (answer any, err error)

	// Limiter counts the uploads of each link and the bad links from each
	// address.
	Limiter *ratelimit.Limiter
	// Client works out the sender's address.
	Client clientip.Resolver
	// Salt, when set, has addresses counted under a ratelimit.Hash. Set it
	// when the Limiter's store is a database.
	Salt []byte

	// UploadTime is how long one file may take to arrive; default 2 minutes.
	// A slower sender is cut off.
	UploadTime time.Duration
	// AtOnce is how many files this process takes at the same time; default 8.
	AtOnce int
	// PerLink is how many files a minute one link may send; default 120.
	PerLink int
	// BadPerAddress is how many bad links a minute one address may try before
	// it is told to wait; default 20. It never holds up a good link.
	BadPerAddress int

	// Log gets a line for each upload that fails on the product's side;
	// default slog.Default(). It is never told a link's secret.
	Log *slog.Logger
	// Now is the clock; default time.Now.
	Now func() time.Time
}

// Request is what one link is for.
type Request struct {
	// Subject is the product's own note, which comes back with every file:
	// who asked, over which connection, and where the files go. The sender
	// cannot read it. At most MaxSubject bytes, and not empty.
	Subject string
	// Life is how long the link works: DefaultLife when zero, MaxLife at most.
	Life time.Duration
	// MaxBytes is this link's own size limit for one file: Config.MaxBytes
	// when zero, and never more.
	MaxBytes int64
}

// Link is what the product's tool answers. It is a credential: anyone who has
// it can send files until it expires. Printing or logging it shows only the
// address, but its JSON holds the secret, so never log a tool's answer.
type Link struct {
	// URL is where files go, after a slash and the file's name.
	URL    string `json:"upload_url"`
	Method string `json:"method"`
	// Headers go with every file. Authorization holds the secret.
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
	MaxBytes  int64             `json:"max_bytes"`
	// Example is a ready command that sends one file.
	Example string `json:"example"`
}

// String is the link without its secret.
func (l Link) String() string {
	return fmt.Sprintf("upload link to %s until %s", l.URL, l.ExpiresAt.Format(time.RFC3339))
}

// GoString is the link without its secret.
func (l Link) GoString() string { return l.String() }

// LogValue is the link without its secret.
func (l Link) LogValue() slog.Value { return slog.StringValue(l.String()) }

// Claims are what a link says. They are the product's to log: they hold no
// secret.
type Claims struct {
	// ID is random and names this one link. A product whose links take one
	// file records it with that file, under a unique index, and refuses the
	// second.
	ID       string
	Subject  string
	Expires  time.Time
	MaxBytes int64
}

// sealedClaims is the sealed form's first line. The subject follows it as it
// is, so its length in the link does not depend on JSON's escapes.
type sealedClaims struct {
	ID       string `json:"id"`
	Expires  int64  `json:"exp"`
	MaxBytes int64  `json:"max"`
}

// Links makes the links of one purpose and, as an http.Handler, takes the
// files sent to them. Safe for concurrent use.
type Links struct {
	c     Config
	slots chan struct{}
	link  ratelimit.Rule
	bad   ratelimit.Rule
}

// New checks the settings; it sends nothing.
func New(c Config) (*Links, error) {
	c.UploadTime = or(c.UploadTime, defaultUploadTime)
	c.AtOnce = or(c.AtOnce, defaultAtOnce)
	c.PerLink = or(c.PerLink, defaultPerLink)
	c.BadPerAddress = or(c.BadPerAddress, defaultBad)
	if c.Log == nil {
		c.Log = slog.Default()
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	switch {
	case c.Box == nil:
		return nil, errors.New("uploadlink: Config.Box is required")
	case c.Purpose == "":
		return nil, errors.New("uploadlink: Config.Purpose is required")
	case c.Allowed == nil:
		return nil, errors.New("uploadlink: Config.Allowed is required: who may still send files?")
	case c.Take == nil:
		return nil, errors.New("uploadlink: Config.Take is required")
	case c.Limiter == nil:
		return nil, errors.New("uploadlink: Config.Limiter is required")
	case c.MaxBytes <= 0:
		return nil, errors.New("uploadlink: Config.MaxBytes must be more than zero")
	case c.UploadTime < 0 || c.AtOnce < 0 || c.PerLink < 0 || c.BadPerAddress < 0:
		return nil, errors.New("uploadlink: a limit in Config is less than zero")
	}
	if err := checkURL(c.URL); err != nil {
		return nil, err
	}
	return &Links{
		c:     c,
		slots: make(chan struct{}, c.AtOnce),
		link:  ratelimit.Rule{Kind: "uploadlink", Window: time.Minute, Limit: c.PerLink},
		bad:   ratelimit.Rule{Kind: "uploadlink-bad", Window: time.Minute, Limit: c.BadPerAddress},
	}, nil
}

func or[T comparable](v, fallback T) T {
	var zero T
	if v == zero {
		return fallback
	}
	return v
}

func checkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("uploadlink: Config.URL is not an address")
	}
	ip := net.ParseIP(u.Hostname())
	local := u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	switch {
	case u.Host == "" || u.Scheme != "https" && !(u.Scheme == "http" && local):
		return errors.New("uploadlink: Config.URL must be https, or http to this machine")
	case u.User != nil || strings.ContainsAny(raw, "?#'\"\\ ") || strings.HasSuffix(raw, "/"):
		return errors.New("uploadlink: Config.URL must be a plain address without a query, quotes or a slash at its end")
	}
	return nil
}

// Make returns a new link.
func (l *Links) Make(r Request) (Link, error) {
	r.Life = or(r.Life, DefaultLife)
	r.MaxBytes = or(r.MaxBytes, l.c.MaxBytes)
	switch {
	case r.Subject == "":
		return Link{}, errors.New("uploadlink: Request.Subject is empty")
	case len(r.Subject) > MaxSubject:
		return Link{}, fmt.Errorf("uploadlink: Request.Subject is over %d bytes", MaxSubject)
	case r.Life < time.Second || r.Life > MaxLife:
		return Link{}, fmt.Errorf("uploadlink: Request.Life must be from a second to %s", MaxLife)
	case r.MaxBytes < 0 || r.MaxBytes > l.c.MaxBytes:
		return Link{}, errors.New("uploadlink: Request.MaxBytes must be from 1 to Config.MaxBytes")
	}
	expires := l.c.Now().Add(r.Life).UTC().Truncate(time.Second)
	head, err := json.Marshal(sealedClaims{ID: rand.Text(), Expires: expires.Unix(), MaxBytes: r.MaxBytes})
	if err != nil {
		return Link{}, err
	}
	auth := "Bearer " + l.c.Box.Seal(string(head)+"\n"+r.Subject, l.binding())
	return Link{
		URL: l.c.URL, Method: http.MethodPut, Headers: map[string]string{"Authorization": auth},
		ExpiresAt: expires, MaxBytes: r.MaxBytes,
		Example: "curl -sS --fail-with-body -T FILE -H 'Authorization: " + auth + "' '" + l.c.URL + "/FILE'",
	}, nil
}

func (l *Links) binding() string { return "uploadlink/" + l.c.Purpose }

// open returns the claims of the link whose secret r carries; ok is false for
// a missing, forged or expired one, and for another purpose's.
func (l *Links) open(r *http.Request) (c Claims, ok bool) {
	headers := r.Header.Values("Authorization")
	if len(headers) != 1 || len(headers[0]) > maxSecret {
		return Claims{}, false
	}
	scheme, secret, _ := strings.Cut(headers[0], " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return Claims{}, false
	}
	plain, err := l.c.Box.Open(secret, l.binding())
	if err != nil {
		return Claims{}, false
	}
	head, subject, _ := strings.Cut(plain, "\n")
	var s sealedClaims
	if json.Unmarshal([]byte(head), &s) != nil {
		return Claims{}, false
	}
	c = Claims{ID: s.ID, Subject: subject, Expires: time.Unix(s.Expires, 0).UTC(), MaxBytes: s.MaxBytes}
	return c, l.c.Now().Before(c.Expires)
}
