// Package session holds the sessions of personal accounts (Tutored learners,
// Briefed job seekers): one kind of session for the web cookie and the mobile
// bearer alike.
//
// A session is an opaque token (package token) with the product's prefix,
// such as "ttk_". Only its SHA-256 reaches the product's Store, so a leaked
// table holds no usable session, and no signing secret is needed. The browser
// keeps the token in an HttpOnly cookie; a mobile app sends the same kind of
// token as "Authorization: Bearer". Both resolve with one lookup.
//
// The product keeps its table (through Store), its routes, and its cookie
// name and lifetime. The kit ships no schema; a table needs the columns of
// Session plus the token hash, unique, and an index on the expiry.
//
// A token is the prefix and 43 base64url characters (32 random bytes), as
// package token mints it. Anything else is refused before the lookup, so
// rows seeded by hand with another shape (a test fixture's "ttk_test-user-1")
// never resolve: seed them with token.New.
package session

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/signin"
	"github.com/more-than-code/product-kit/server/token"
)

// WebLabel is the label Start gives a browser's session.
const WebLabel = "web session"

const (
	// touchEvery bounds the "last used" write: the cookie rides on every
	// request, so an unconditional write would be one per request.
	touchEvery   = time.Hour
	maxUserAgent = 512
)

// ErrCrossSite is Resolve's refusal of a session cookie on an unsafe request
// that another site started. The product answers 403 and changes nothing.
var ErrCrossSite = errors.New("session: cross-site write with the session cookie")

// Session is one signed-in device, and the shape of the devices list. No
// token or hash is in it.
type Session struct {
	ID        string
	UserID    string
	Label     string // "web session", or what the product names a mobile sign-in
	UserAgent string // as UserAgent bounded it; "" when the client sent none
	CreatedAt time.Time
	// LastUsedAt is written at most once an hour; zero means never used.
	LastUsedAt time.Time
	// ExpiresAt zero means no expiry (a row older than the product's
	// lifetimes). Issue always sets one.
	ExpiresAt time.Time
}

// Create is a session to store.
type Create struct {
	UserID    string
	TokenHash []byte // token.Hash of the token; unique
	Label     string
	UserAgent string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Store is the product's session table. Every method is one atomic step; the
// contract tests in sessiontest check a product's store against these rules.
// It receives the token's SHA-256 (token.Hash), never the token.
type Store interface {
	// Create stores a session and returns its id. It also deletes every
	// session, of any user, that expired before c.CreatedAt, so the expiry
	// column wants an index. A zero c.ExpiresAt means no expiry: store it
	// as NULL, read it back as the zero time, and never prune it. A token
	// hash already stored is an error.
	Create(ctx context.Context, c Create) (id string, err error)
	// ByTokenHash returns the session with this token hash, or nil when
	// there is none. It may return an expired one: the caller checks.
	ByTokenHash(ctx context.Context, tokenHash []byte) (*Session, error)
	// Touch sets a session's LastUsedAt. An unknown id is not an error.
	Touch(ctx context.Context, id string, at time.Time) error
	// Delete removes the session id if it belongs to userID, and reports
	// whether it did. Another user's session is left alone.
	Delete(ctx context.Context, userID, id string) (bool, error)
	// DeleteOthers removes every session of userID except keepID ("" keeps
	// none) and returns how many went.
	DeleteOthers(ctx context.Context, userID, keepID string) (int, error)
	// List returns userID's sessions, newest id first. It may include
	// expired ones.
	List(ctx context.Context, userID string) ([]Session, error)
}

// Config is what a product sets.
type Config struct {
	Store Store
	// Prefix starts every session token, such as "ttk_". It keeps a session
	// token and any other bearer (an MCP access token, an API token) from
	// being taken for each other, so it must differ from their prefixes.
	Prefix string
	// Cookie is the session cookie's name. Empty means bearer only: Resolve
	// reads no cookie and Start fails. New deployments use a __Host- name.
	Cookie string
	// Origins are the other origins whose pages may write with the cookie
	// (the product's CORS list), compared exactly with the Origin header,
	// for example "https://app.example.com".
	Origins []string
	// Host returns the host the browser used, when a front end forwards it
	// in a header of its own. Nil means r.Host. Only trust a header the
	// front end always overwrites.
	Host func(r *http.Request) string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Manager issues, resolves and revokes sessions.
type Manager struct{ c Config }

// New checks c and returns a Manager.
func New(c Config) (*Manager, error) {
	if c.Store == nil {
		return nil, errors.New("session: Store is required")
	}
	if c.Prefix == "" {
		return nil, errors.New("session: Prefix is required")
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return &Manager{c: c}, nil
}

// IssueOptions describe a new session.
type IssueOptions struct {
	Label     string
	UserAgent string        // UserAgent(r)
	TTL       time.Duration // must be positive
}

// Issue stores a new session for userID and returns its token, which is
// shown once: set it as the cookie or return it to the mobile app, and never
// log it.
func (m *Manager) Issue(ctx context.Context, userID string, o IssueOptions) (plain string, err error) {
	if userID == "" {
		return "", errors.New("session: empty user id")
	}
	if o.TTL <= 0 {
		return "", errors.New("session: TTL must be positive")
	}
	plain, hash := token.NewHashed(m.c.Prefix)
	now := m.c.Now()
	_, err = m.c.Store.Create(ctx, Create{
		UserID:    userID,
		TokenHash: hash,
		Label:     o.Label,
		UserAgent: o.UserAgent,
		CreatedAt: now,
		ExpiresAt: now.Add(o.TTL),
	})
	if err != nil {
		return "", err
	}
	return plain, nil
}

// Start opens a web session for this browser: Issue with WebLabel and the
// request's User-Agent, then the cookie (signin.SetCookie: Path=/, Secure,
// HttpOnly, SameSite=Lax) for ttl. A product that needs other cookie
// attributes calls Issue and sets its own.
func (m *Manager) Start(ctx context.Context, w http.ResponseWriter, r *http.Request, userID string, ttl time.Duration) error {
	if m.c.Cookie == "" {
		return errors.New("session: no Cookie name configured")
	}
	plain, err := m.Issue(ctx, userID, IssueOptions{Label: WebLabel, UserAgent: UserAgent(r), TTL: ttl})
	if err != nil {
		return err
	}
	signin.SetCookie(w, m.c.Cookie, plain, ttl)
	return nil
}

// End signs this browser or device out: it revokes s (nil is allowed, for a
// guest) and clears the cookie when one is configured.
func (m *Manager) End(ctx context.Context, w http.ResponseWriter, s *Session) error {
	if m.c.Cookie != "" {
		signin.ClearCookie(w, m.c.Cookie)
	}
	if s == nil {
		return nil
	}
	_, err := m.c.Store.Delete(ctx, s.UserID, s.ID)
	return err
}

// Resolve returns the request's session, or nil for a guest.
//
// An Authorization header wins: a bearer token with the session prefix is
// looked up, and any other Authorization value (an MCP token, Basic, a
// malformed bearer) makes the request a guest without reading the cookie, so
// no other credential is ever taken for a session. Otherwise the cookie is
// read; a cookie on a cross-site write (CrossSiteWrite) is refused with
// ErrCrossSite before any lookup.
//
// An unknown, revoked or expired token is a guest, not an error. Resolve
// writes LastUsedAt when it is more than an hour old; if that write fails,
// Resolve fails with the store's error rather than returning the session.
func (m *Manager) Resolve(ctx context.Context, r *http.Request) (*Session, error) {
	if auth := r.Header.Get("Authorization"); auth != "" {
		plain, ok := m.bearer(auth)
		if !ok {
			return nil, nil
		}
		return m.lookup(ctx, plain)
	}
	if m.c.Cookie == "" {
		return nil, nil
	}
	ck, err := r.Cookie(m.c.Cookie)
	if err != nil || !token.WellFormed(ck.Value, m.c.Prefix) {
		return nil, nil
	}
	if m.CrossSiteWrite(r) {
		return nil, ErrCrossSite
	}
	return m.lookup(ctx, ck.Value)
}

// bearer is the session token in an Authorization value: the Bearer scheme
// in any case, then a well-formed token with this manager's prefix.
func (m *Manager) bearer(auth string) (string, bool) {
	scheme, tok, ok := strings.Cut(strings.TrimSpace(auth), " ")
	tok = strings.TrimSpace(tok)
	if !ok || !strings.EqualFold(scheme, "Bearer") || !token.WellFormed(tok, m.c.Prefix) {
		return "", false
	}
	return tok, true
}

func (m *Manager) lookup(ctx context.Context, plain string) (*Session, error) {
	s, err := m.c.Store.ByTokenHash(ctx, token.Hash(plain))
	if err != nil || s == nil {
		return nil, err
	}
	now := m.c.Now()
	if expired(s, now) {
		return nil, nil
	}
	if s.LastUsedAt.IsZero() || now.Sub(s.LastUsedAt) > touchEvery {
		if err := m.c.Store.Touch(ctx, s.ID, now); err != nil {
			return nil, err
		}
		s.LastUsedAt = now
	}
	return s, nil
}

func expired(s *Session, now time.Time) bool {
	return !s.ExpiresAt.IsZero() && !s.ExpiresAt.After(now)
}

// List is the devices list: userID's live sessions, most recently used
// first (a session never used counts from its creation). The current one is
// the entry whose ID equals the resolved session's.
func (m *Manager) List(ctx context.Context, userID string) ([]Session, error) {
	all, err := m.c.Store.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := m.c.Now()
	live := all[:0:0]
	for i := range all {
		if !expired(&all[i], now) {
			live = append(live, all[i])
		}
	}
	slices.SortStableFunc(live, func(a, b Session) int { return lastSeen(b).Compare(lastSeen(a)) })
	return live, nil
}

func lastSeen(s Session) time.Time {
	if s.LastUsedAt.IsZero() {
		return s.CreatedAt
	}
	return s.LastUsedAt
}

// Revoke signs one device out. It reports false when id is not a session of
// userID, which the product answers as not found.
func (m *Manager) Revoke(ctx context.Context, userID, id string) (bool, error) {
	if userID == "" || id == "" {
		return false, nil
	}
	return m.c.Store.Delete(ctx, userID, id)
}

// RevokeOthers signs out every session of userID, web and mobile, except
// keepID, and returns how many went. An empty keepID keeps none: use it
// after a password reset.
func (m *Manager) RevokeOthers(ctx context.Context, userID, keepID string) (int, error) {
	if userID == "" {
		return 0, nil
	}
	return m.c.Store.DeleteOthers(ctx, userID, keepID)
}

// CrossSiteWrite reports whether a browser sent an unsafe request (POST, PUT,
// PATCH, DELETE) from another site. The session cookie rides on any request
// the browser makes, including one another site starts, so Resolve refuses
// the cookie on such a request.
//
// A request with no Origin header is allowed: native clients and server-side
// fetches send none. A present Origin must be a Config.Origins entry, the
// host the browser used (Config.Host, else r.Host) over https, or loopback
// to loopback on any scheme and ports for local development. An http origin
// of our own host is another site: anyone on the network path can serve it.
// "Origin: null" and anything unparsable are never ours. A deployment served
// over plain http on a name that is not loopback lists its origin in
// Config.Origins.
func (m *Manager) CrossSiteWrite(r *http.Request) bool {
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return false
	}
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return false
	}
	if len(origins) > 1 {
		return true
	}
	origin := origins[0]
	if slices.Contains(m.c.Origins, origin) {
		return false
	}
	originHost, secure := hostOf(origin)
	if originHost == "" {
		return true
	}
	host := r.Host
	if m.c.Host != nil {
		host = m.c.Host(r)
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if loopback(originHost) && loopback(host) {
		return false
	}
	return !(secure && originHost == host)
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

// UserAgent is the request's User-Agent for the devices list: trimmed, cut
// to 512 bytes of valid UTF-8, "" when absent.
func UserAgent(r *http.Request) string {
	ua := strings.TrimSpace(r.UserAgent())
	if len(ua) > maxUserAgent {
		ua = ua[:maxUserAgent]
	}
	return strings.ToValidUTF8(ua, "")
}
