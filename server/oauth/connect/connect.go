// Package connect holds one connection from a product's server to another
// service that issues a token over OAuth 2.1 (one whose token
// only files reports into one project, say). An admin of that service approves it
// once in the browser; the token goes from server to server, is stored
// sealed, and lasts until either side ends it.
//
// It is the client of server/oauth/authserver with Config.SingleToken and no
// Config.TokenTTL:
// metadata discovery (RFC 8414), client registration (RFC 7591, no secret),
// the code flow with PKCE S256, state and RFC 8707 resource, and revocation
// (RFC 7009). There is no refresh: an answer that says the token expires is
// refused. The key that seals is the product's own (server/seal) or stays in a
// key service (Lock).
//
// The product keeps the table (Store), the routes and the page, the check
// that the caller is an owner, on every one of these methods' routes, and the
// audit. No error, log line or printed value of this package holds a token,
// a code, a state or a verifier. A service's answer is never quoted.
package connect

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/more-than-code/product-kit/server/oauth/redirect"
	"github.com/more-than-code/product-kit/server/seal"
	"github.com/more-than-code/product-kit/server/token"
)

const (
	// StartTTL is how long the owner has between Start and Callback, sign-in
	// and approval at the service included.
	StartTTL = 15 * time.Minute

	callTimeout   = 10 * time.Second // one request to the service
	lockTimeout   = 20 * time.Second // one call of Config.Lock, its retries included: a silent one must not hold a request
	finishTimeout = 40 * time.Second // Callback and Disconnect, once they can no longer be abandoned
	storeTimeout  = 10 * time.Second // storing what the service has already done
	maxAnswer     = 64 << 10
	maxValue      = 512 // a client id, code or token
	maxFieldRunes = 200

	metadataPath = "/.well-known/oauth-authorization-server"
)

// Errors. Test with errors.Is; the text is for logs.
var (
	// ErrState: no attempt matches this callback. It is unknown, over
	// StartTTL old, already used, replaced by a newer Start, or another
	// session's. The stored connection did not change; connect again.
	ErrState = errors.New("connect: no matching connection attempt")
	// ErrDenied: the person refused at the service.
	ErrDenied = errors.New("connect: refused at the service")
	// ErrService: the service could not be reached or gave an answer this
	// package does not accept.
	ErrService = errors.New("connect: the service did not complete the request")
	// ErrNotConnected: there is no token to use.
	ErrNotConnected = errors.New("connect: not connected")
	// ErrLock: Config.Lock did not answer, or refused. It says nothing about
	// the connection, which did not change: try again later. The lock's own
	// error is wrapped in it.
	ErrLock = errors.New("connect: the lock did not answer")
)

// Config describes the one connection.
type Config struct {
	// Name is the connection's own name, such as "example_tracker", for log
	// lines. The stored token is tied to Name and Issuer: change either and
	// the connection reads as Ended, so a token is never sent to another
	// service than the one that issued it.
	Name string
	// Issuer is the service's origin, such as https://api.example.com, with
	// no trailing slash. https only, or http on a loopback host for tests.
	// It comes from the product's settings, never from a user.
	Issuer string
	// ResourcePath is what the token is for: the service's
	// authserver.Config.ResourcePath, such as "/api/intake".
	ResourcePath string
	// Scope is the one scope the connection needs. An answer without it is
	// refused.
	Scope string
	// OptionalScopes are scopes to ask for as well, such as "intake:check".
	// The approver may leave any of them out: Info.Scopes says what was
	// granted. One that the service's metadata does not list is not asked
	// for, since a service refuses a request with a scope it does not know.
	// An answer with a scope that is in neither place is refused.
	OptionalScopes []string
	// ClientName is the product's name on the service's approval page.
	ClientName string
	// RedirectURL is the product's callback route, in full. Its host is what
	// the approver checks. https, or http on a loopback host.
	RedirectURL string
	// Fields are the names of extra fields to keep from the token answer
	// (authserver Result.Extra), such as the project's name. Others are
	// ignored.
	Fields []string
	// Box seals the token and the PKCE verifier under a key the product
	// holds. Required without Lock. Beside a Lock it seals nothing and only
	// opens what it sealed before, for a change-over: keep it until no stored
	// value is its own any more (Reseal).
	Box *seal.Box
	// Lock, when set, seals in place of Box, for a product that keeps the
	// key outside its server, in a key service.
	Lock Lock
	// Store is the product's storage for this connection.
	Store Store
	// Logger gets a line when a token can't be revoked, and one for each
	// stored connection that does not open (slog.Default when nil).
	Logger *slog.Logger
}

// Lock is a product's own way to seal a value, such as a key service. Safe for
// concurrent use. connecttest.RunLock checks what is asked of it here.
//
// Both methods stop when ctx ends. Their errors may reach a log, so they hold
// no secret, sealed value or key.
type Lock interface {
	// Seal returns secret sealed and tied to binding, as text for a column of
	// the product's table. The binding says what the value belongs to; it is
	// not secret, and may hold any character, NUL included.
	Seal(ctx context.Context, secret, binding string) (sealed string, err error)
	// Open returns what Seal was given. A value that will never open (changed,
	// not this lock's, or sealed with another binding) is seal.ErrOpen, which
	// reads as Ended. Every other error means that the lock could not tell,
	// such as a key service that does not answer or refuses the caller; the
	// methods of Service then answer ErrLock.
	Open(ctx context.Context, sealed, binding string) (secret string, err error)
}

// Status is a connection's state. The words are those of the web package's
// connection panel.
type Status string

const (
	Disconnected Status = "disconnected"
	Connected    Status = "connected"
	// Ended: the service no longer takes the token, or it can't be opened
	// (another key, Name or Issuer). Connecting again repairs it.
	Ended Status = "ended"
)

// Info is what a page may show. It holds nothing secret.
type Info struct {
	Status      Status
	ConnectedAt time.Time         // zero when Disconnected
	Fields      map[string]string // Config.Fields the service sent; plain text from the service
	// Scopes are what the connection may do: Config.Scope, then the granted
	// ones of Config.OptionalScopes, in that order; nil when Disconnected.
	// To get one that is missing, the owner connects again.
	Scopes []string
}

// Token is the connection's token, for the Authorization header of a call to
// the service. It prints as "[redacted]"; only Secret returns it.
type Token struct {
	// ID names the connection the token belongs to, for MarkEnded. Not
	// secret.
	ID     string
	secret *string // a pointer, so printing a struct around it shows no secret
}

// Secret is the token itself. Never log it or send it to a browser.
func (t Token) Secret() string {
	if t.secret == nil {
		return ""
	}
	return *t.secret
}

// Format keeps the token out of every fmt verb.
func (t Token) Format(w fmt.State, _ rune) { _, _ = io.WriteString(w, "[redacted]") }

// Service is one connection. Safe for concurrent use, on any number of
// instances over one Store.
type Service struct {
	c    Config
	http *http.Client
	now  func() time.Time
	// unopened is the id of the connection last logged as not opening, so a
	// lost key is one line and not one for each Status and Token.
	unopened atomic.Pointer[string]
}

var (
	resourcePathRe = regexp.MustCompile(`^(/[A-Za-z0-9._~-]+)+$`)
	fieldRe        = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	scopeRe        = regexp.MustCompile(`^[!#-\[\]-~]+$`)         // RFC 6749 scope-token
	bearerRe       = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`) // RFC 6750 b64token
	visibleRe      = regexp.MustCompile(`^[!-~]+$`)               // visible ASCII
	standardFields = []string{"access_token", "token_type", "expires_in", "refresh_token", "scope", "id_token"}
)

// New checks the configuration. It does not contact the service.
func New(c Config) (*Service, error) {
	iss, err := url.Parse(c.Issuer)
	switch {
	case c.Name == "":
		return nil, errors.New("connect: Name is required")
	case err != nil || iss.Host == "" || c.Issuer != iss.Scheme+"://"+iss.Host || !secureOrLoopback(iss):
		return nil, errors.New("connect: Issuer must be an https origin with no trailing slash")
	case !resourcePathRe.MatchString(c.ResourcePath) || path.Clean(c.ResourcePath) != c.ResourcePath:
		return nil, errors.New("connect: ResourcePath must be a path such as /api/intake")
	case !scopeRe.MatchString(c.Scope):
		return nil, errors.New("connect: Scope must be one scope")
	case c.ClientName == "":
		return nil, errors.New("connect: ClientName is required")
	case !redirect.AnyHTTPS.Valid(c.RedirectURL):
		return nil, errors.New("connect: RedirectURL is not accepted: " + redirect.AnyHTTPS.Describe())
	case c.Box == nil && c.Lock == nil || c.Store == nil:
		return nil, errors.New("connect: Store and one of Box and Lock are required")
	}
	for _, f := range c.Fields {
		if !fieldRe.MatchString(f) || slices.Contains(standardFields, f) {
			return nil, fmt.Errorf("connect: field %q can't be kept", f)
		}
	}
	for i, o := range c.OptionalScopes {
		if !scopeRe.MatchString(o) || o == c.Scope || slices.Contains(c.OptionalScopes[:i], o) {
			return nil, errors.New("connect: OptionalScopes must be single scopes, each named once")
		}
	}
	c.Fields = slices.Clone(c.Fields)
	c.OptionalScopes = slices.Clone(c.OptionalScopes)
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
	return &Service{c: c, now: time.Now, http: &http.Client{
		Timeout: callTimeout,
		// A redirect could carry a code or token to another place.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func secureOrLoopback(u *url.URL) bool {
	if u.Scheme == "https" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "http" && (u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()))
}

// Start begins a connection for the owner's browser session and returns the
// service's address to send the browser to. session is any value that stays
// the same for that browser session and that no one else can present (the
// session's id or token hash); only a hash made with it is stored. A newer
// Start replaces an unfinished one. A live connection keeps working until
// Callback replaces it.
//
// Call it from a POST route behind the product's write check, as Disconnect:
// SameSite=Lax cookies come with a GET link from another site, which could
// then replace an unfinished attempt and register clients at the service.
//
// Each Start registers the product at the service again: a server may forget
// a client that holds no live token, and an address built for a forgotten
// client is an error page the owner can't get past.
func (s *Service) Start(ctx context.Context, session string) (string, error) {
	if session == "" {
		return "", errors.New("connect: Start needs the caller's session")
	}
	m, err := s.discover(ctx)
	if err != nil {
		return "", err
	}
	clientID, err := s.register(ctx, m)
	if err != nil {
		return "", err
	}
	state, verifier := token.New(""), token.New("")
	sealed, err := s.seal(ctx, verifier, s.binding("verifier", clientID))
	if err != nil {
		return "", err
	}
	h := stateHash(state, session)
	if err := s.c.Store.SavePending(ctx, Pending{
		StateHash: h, ClientID: clientID, SealedVerifier: sealed,
		ExpiresAt: s.now().Add(StartTTL),
	}); err != nil {
		return "", fmt.Errorf("connect: save the attempt: %w", err)
	}
	scopes := []string{s.c.Scope}
	for _, o := range s.c.OptionalScopes {
		if slices.Contains(m.scopes, o) {
			scopes = append(scopes, o)
		}
	}
	sum := sha256.Sum256([]byte(verifier))
	u := *m.authorize
	q := u.Query()
	for k, v := range map[string]string{
		"response_type": "code", "client_id": clientID, "redirect_uri": s.c.RedirectURL,
		"scope": strings.Join(scopes, " "), "resource": s.resource(), "state": state,
		"code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "code_challenge_method": "S256",
	} {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Callback finishes what Start began, from the query the service sent the
// browser back with. session is the same value Start got. On success the
// token is stored sealed and an earlier connection's token is revoked at the
// service. Every error leaves an earlier connection as it was, and after any
// of them the owner starts again.
//
// Redirect the browser after it in every case, so the code does not stay in
// the address bar, and keep this route's query out of the request log.
func (s *Service) Callback(ctx context.Context, session string, query url.Values) (Info, error) {
	state, ok := single(query, "state")
	if !ok || session == "" || !token.WellFormed(state) {
		return Info{}, ErrState
	}
	p, err := s.c.Store.TakePending(ctx, stateHash(state, session))
	if err != nil {
		return Info{}, fmt.Errorf("connect: read the attempt: %w", err)
	}
	if p == nil || !s.now().Before(p.ExpiresAt) {
		return Info{}, ErrState
	}
	// The attempt is spent, and the service may issue a token at any moment:
	// from here a browser that goes away must not lose it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
	defer cancel()
	verifier, err := s.unseal(ctx, p.SealedVerifier, s.binding("verifier", p.ClientID))
	if errors.Is(err, ErrLock) {
		return Info{}, err
	}
	if err != nil {
		return Info{}, ErrState // the key, Name or Issuer changed since Start
	}
	m, err := s.discover(ctx)
	if err != nil {
		return Info{}, err
	}
	// RFC 9207: the answer comes from the service this attempt went to.
	if iss, _ := single(query, "iss"); (query.Has("iss") || m.sendsIss) && iss != s.c.Issuer {
		return Info{}, fmt.Errorf("%w: the callback names another issuer", ErrService)
	}
	if query.Has("error") {
		if e, _ := single(query, "error"); e == "access_denied" {
			return Info{}, ErrDenied
		}
		return Info{}, fmt.Errorf("%w: authorization failed (%s)", ErrService, knownCode(query.Get("error")))
	}
	code, ok := single(query, "code")
	if !ok || len(code) > maxValue || !visibleRe.MatchString(code) {
		return Info{}, fmt.Errorf("%w: the callback has no code", ErrService)
	}
	plain, fields, err := s.exchange(ctx, m, p.ClientID, code, verifier)
	if err != nil {
		return Info{}, err
	}
	c := Connection{ID: token.New(""), ClientID: p.ClientID, Fields: fields, ConnectedAt: s.now().UTC().Truncate(time.Second)}
	// The service has issued the token: it is stored or revoked, however long
	// the steps before took. Each step from here has its own limit.
	ctx = context.WithoutCancel(ctx)
	if c.SealedToken, err = s.seal(ctx, plain, s.binding("token", c.ID)); err != nil {
		s.revoke(ctx, m, p.ClientID, plain, "unstored")
		return Info{}, err
	}
	storeCtx, cancelStore := context.WithTimeout(ctx, storeTimeout)
	defer cancelStore()
	previous, err := s.c.Store.Connect(storeCtx, c)
	if err != nil {
		// Nobody can use or see this token any more: end it.
		s.revoke(ctx, m, p.ClientID, plain, "unstored")
		return Info{}, fmt.Errorf("connect: store the connection: %w", err)
	}
	if previous != nil {
		if old, err := s.open(ctx, previous); err == nil {
			s.revoke(ctx, m, previous.ClientID, old, "replaced")
		} else if errors.Is(err, ErrLock) {
			s.warn("token not revoked", "replaced", err)
		}
	}
	return s.info(&c, Connected), nil
}

// Status is the connection's state for the product's page. It does not ask
// the service. ErrLock when Config.Lock can't open the token now: the
// connection is then neither known to work nor Ended.
func (s *Service) Status(ctx context.Context) (Info, error) {
	c, err := s.c.Store.Connection(ctx)
	if err != nil {
		return Info{}, fmt.Errorf("connect: read the connection: %w", err)
	}
	if c == nil {
		return Info{Status: Disconnected}, nil
	}
	if c.Ended {
		return s.info(c, Ended), nil
	}
	if _, err := s.open(ctx, c); errors.Is(err, ErrLock) {
		return Info{}, err
	} else if err != nil {
		return s.info(c, Ended), nil
	}
	return s.info(c, Connected), nil
}

// Token is the token to call the service with, or ErrNotConnected when there
// is none or it has ended, or ErrLock when Config.Lock can't open it now: then
// try the call again later. When the service answers 401 to it, call MarkEnded
// with its ID.
func (s *Service) Token(ctx context.Context) (Token, error) {
	c, err := s.c.Store.Connection(ctx)
	if err != nil {
		return Token{}, fmt.Errorf("connect: read the connection: %w", err)
	}
	if c == nil || c.Ended {
		return Token{}, ErrNotConnected
	}
	plain, err := s.open(ctx, c)
	if errors.Is(err, ErrLock) {
		return Token{}, err
	}
	if err != nil {
		return Token{}, ErrNotConnected
	}
	return Token{ID: c.ID, secret: &plain}, nil
}

// MarkEnded records that the service refused the token of the connection id
// (Token.ID) with a 401. A connection made since then is left alone.
func (s *Service) MarkEnded(ctx context.Context, id string) error {
	if err := s.c.Store.End(ctx, id); err != nil {
		return fmt.Errorf("connect: end the connection: %w", err)
	}
	return nil
}

// Disconnect revokes the token at the service and deletes the stored copy.
// The copy is deleted whether or not the service confirms, so the product
// always stops using it; revoked is false when the service did not, or when
// Config.Lock could not open the token, and then an admin can still revoke it
// there. ErrNotConnected when there is nothing
// to disconnect.
func (s *Service) Disconnect(ctx context.Context) (revoked bool, err error) {
	c, err := s.c.Store.Connection(ctx)
	if err != nil {
		return false, fmt.Errorf("connect: read the connection: %w", err)
	}
	if c == nil {
		return false, ErrNotConnected
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishTimeout)
	defer cancel()
	// Revoked first: if this process dies in between, the stored copy is
	// already useless, and disconnecting again finishes the job.
	if plain, err := s.open(ctx, c); errors.Is(err, ErrLock) {
		s.warn("token not revoked", "disconnected", err)
	} else if err == nil {
		if m, err := s.discover(ctx); err != nil {
			s.warn("token not revoked", "disconnected", err)
		} else {
			revoked = s.revoke(ctx, m, c.ClientID, plain, "disconnected")
		}
	}
	storeCtx, cancelStore := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
	defer cancelStore()
	if err := s.c.Store.Delete(storeCtx, c.ID); err != nil {
		return revoked, fmt.Errorf("connect: delete the connection: %w", err)
	}
	return revoked, nil
}

// Reseal returns the token of a connection read from the product's table sealed
// anew, by Config.Lock or, without one, the first key of Config.Box, so that
// an older key can be removed without connecting again. The connection does not
// change. The product stores the result in place of c.SealedToken, only where
// the row still holds that ID and SealedToken: a newer connection wins.
//
// seal.ErrOpen when the token does not open: it is lost either way. ErrLock
// when Config.Lock can't tell now.
func (s *Service) Reseal(ctx context.Context, c Connection) (sealed string, err error) {
	plain, err := s.open(ctx, &c)
	if err != nil {
		return "", err
	}
	return s.seal(ctx, plain, s.binding("token", c.ID))
}

// ---- the service's endpoints ----

type metadata struct {
	authorize               *url.URL
	register, token, revoke string // revoke may be ""
	sendsIss                bool
	scopes                  []string // scopes_supported
}

// discover reads the service's RFC 8414 document. Every endpoint must be on
// the issuer's own origin.
func (s *Service) discover(ctx context.Context) (*metadata, error) {
	status, body, err := s.call(ctx, http.MethodGet, s.c.Issuer+metadataPath, "", "")
	if err != nil {
		return nil, fmt.Errorf("%w: metadata: %v", ErrService, err)
	}
	var d struct {
		Issuer    string   `json:"issuer"`
		Authorize string   `json:"authorization_endpoint"`
		Token     string   `json:"token_endpoint"`
		Register  string   `json:"registration_endpoint"`
		Revoke    string   `json:"revocation_endpoint"`
		PKCE      []string `json:"code_challenge_methods_supported"`
		Scopes    []string `json:"scopes_supported"`
		SendsIss  bool     `json:"authorization_response_iss_parameter_supported"`
	}
	if status != http.StatusOK || json.Unmarshal(body, &d) != nil {
		return nil, fmt.Errorf("%w: metadata: status %d or not a metadata document", ErrService, status)
	}
	if d.Issuer != s.c.Issuer {
		return nil, fmt.Errorf("%w: metadata names another issuer", ErrService)
	}
	if !slices.Contains(d.PKCE, "S256") {
		return nil, fmt.Errorf("%w: metadata does not offer PKCE S256", ErrService)
	}
	m := &metadata{register: d.Register, token: d.Token, revoke: d.Revoke, sendsIss: d.SendsIss, scopes: d.Scopes}
	for name, e := range map[string]string{"authorization": d.Authorize, "token": d.Token, "registration": d.Register, "revocation": d.Revoke} {
		if name == "revocation" && e == "" {
			continue
		}
		u, err := url.Parse(e)
		if err != nil || u.User != nil || u.Fragment != "" || u.Scheme+"://"+u.Host != s.c.Issuer {
			return nil, fmt.Errorf("%w: metadata: the %s endpoint is missing or not on the issuer", ErrService, name)
		}
		if name == "authorization" {
			m.authorize = u
		}
	}
	return m, nil
}

// register makes the product a public client of the service.
func (s *Service) register(ctx context.Context, m *metadata) (string, error) {
	req, err := json.Marshal(map[string]any{
		"client_name": s.c.ClientName, "redirect_uris": []string{s.c.RedirectURL},
		"grant_types": []string{"authorization_code"}, "response_types": []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	if err != nil {
		return "", err
	}
	status, body, err := s.call(ctx, http.MethodPost, m.register, "application/json", string(req))
	if err != nil {
		return "", fmt.Errorf("%w: registration: %v", ErrService, err)
	}
	if status != http.StatusCreated && status != http.StatusOK {
		return "", fmt.Errorf("%w: registration: status %d (%s)", ErrService, status, errorCode(body))
	}
	var d struct {
		ClientID string `json:"client_id"`
		Method   string `json:"token_endpoint_auth_method"`
	}
	if json.Unmarshal(body, &d) != nil || len(d.ClientID) > maxValue || !visibleRe.MatchString(d.ClientID) ||
		(d.Method != "" && d.Method != "none") {
		return "", fmt.Errorf("%w: registration: no public client in the answer", ErrService)
	}
	return d.ClientID, nil
}

// exchange swaps the code for the token. A token whose answer is not what
// was asked for is revoked again.
func (s *Service) exchange(ctx context.Context, m *metadata, clientID, code, verifier string) (string, map[string]string, error) {
	status, body, err := s.form(ctx, m.token, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"redirect_uri": {s.c.RedirectURL}, "code_verifier": {verifier}, "resource": {s.resource()},
	})
	if err != nil {
		return "", nil, fmt.Errorf("%w: code swap: %v", ErrService, err)
	}
	if status != http.StatusOK {
		return "", nil, fmt.Errorf("%w: code swap: status %d (%s)", ErrService, status, errorCode(body))
	}
	// A map, not a struct: Go matches struct fields in any letter case, and
	// "Access_Token" is not the token.
	var d map[string]json.RawMessage
	if json.Unmarshal(body, &d) != nil {
		return "", nil, fmt.Errorf("%w: code swap: the answer is not JSON", ErrService)
	}
	plain := text(d, "access_token")
	if len(plain) > maxValue || !bearerRe.MatchString(plain) {
		return "", nil, fmt.Errorf("%w: code swap: no token in the answer", ErrService)
	}
	refuse := func(why string) (string, map[string]string, error) {
		// Not under ctx's deadline: the steps before may have used it up.
		s.revoke(context.WithoutCancel(ctx), m, clientID, plain, "refused")
		return "", nil, fmt.Errorf("%w: code swap: %s", ErrService, why)
	}
	_, expires := d["expires_in"]
	_, refresh := d["refresh_token"]
	granted := []string{s.c.Scope}
	if _, named := d["scope"]; named {
		granted = strings.Fields(text(d, "scope"))
	} // not named: RFC 6749 §5.1 reads it as all that was asked for; only the needed one is counted on
	switch {
	case !strings.EqualFold(text(d, "token_type"), "Bearer"):
		return refuse("not a bearer token")
	case expires || refresh:
		return refuse("the token expires, and this package does not renew one")
	case !slices.Contains(granted, s.c.Scope) || slices.ContainsFunc(granted, func(g string) bool {
		return g != s.c.Scope && !slices.Contains(s.c.OptionalScopes, g)
	}):
		return refuse("the token has another scope")
	}
	fields := map[string]string{}
	for _, f := range s.c.Fields {
		if v := clean(text(d, f)); v != "" && !strings.Contains(v, plain) {
			fields[f] = v
		}
	}
	if len(granted) > 1 {
		fields[scopeField] = strings.Join(granted, " ")
	}
	return plain, fields, nil
}

// revoke ends a token at the service (RFC 7009) and reports whether the
// service confirmed it.
func (s *Service) revoke(ctx context.Context, m *metadata, clientID, plain, which string) bool {
	if m.revoke == "" {
		s.warn("token not revoked", which, errors.New("the service has no revocation endpoint"))
		return false
	}
	status, _, err := s.form(ctx, m.revoke, url.Values{"token": {plain}, "token_type_hint": {"access_token"}, "client_id": {clientID}})
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("status %d", status)
	}
	if err != nil {
		s.warn("token not revoked", which, err)
		return false
	}
	return true
}

func (s *Service) form(ctx context.Context, endpoint string, f url.Values) (int, []byte, error) {
	return s.call(ctx, http.MethodPost, endpoint, "application/x-www-form-urlencoded", f.Encode())
}

// call makes one request and reads a bounded answer. Its errors are fixed
// words: net/http's may quote the address or the answer.
func (s *Service) call(ctx context.Context, method, to, contentType, body string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, to, strings.NewReader(body))
	if err != nil {
		return 0, nil, errors.New("bad endpoint")
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := s.http.Do(req)
	if err != nil {
		return 0, nil, reason(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return 0, nil, reason(err)
	}
	if len(b) > maxAnswer {
		return 0, nil, errors.New("the answer is too large")
	}
	return res.StatusCode, b, nil
}

func reason(err error) error {
	var ne net.Error
	var op *net.OpError
	switch {
	case errors.Is(err, context.Canceled):
		return errors.New("cancelled")
	case errors.As(err, &ne) && ne.Timeout():
		return errors.New("timed out")
	case errors.As(err, &op):
		return errors.New("no connection")
	}
	return errors.New("no usable answer")
}

// ---- helpers ----

func (s *Service) resource() string { return s.c.Issuer + s.c.ResourcePath }

// binding ties a sealed value to this connection, this service, its kind and
// its row.
func (s *Service) binding(kind, id string) string {
	return strings.Join([]string{"connect", s.c.Name, s.c.Issuer, kind, id}, "\x00")
}

// seal seals under Config.Lock, else Config.Box. Its error is ErrLock.
func (s *Service) seal(ctx context.Context, secret, binding string) (string, error) {
	if s.c.Lock == nil {
		return s.c.Box.Seal(secret, binding), nil
	}
	ctx, cancel := context.WithTimeout(ctx, lockTimeout)
	defer cancel()
	sealed, err := s.c.Lock.Seal(ctx, secret, binding)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrLock, err)
	}
	return sealed, nil
}

// unseal opens what seal returned, or what Config.Box sealed before there was
// a Lock. Its error is ErrLock or seal.ErrOpen.
func (s *Service) unseal(ctx context.Context, sealed, binding string) (string, error) {
	if s.c.Box != nil {
		// First, whatever the value looks like: it costs no call, and only a
		// value the Box sealed for this binding opens.
		if plain, err := s.c.Box.Open(sealed, binding); err == nil || s.c.Lock == nil {
			return plain, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, lockTimeout)
	defer cancel()
	plain, err := s.c.Lock.Open(ctx, sealed, binding)
	switch {
	case errors.Is(err, seal.ErrOpen):
		return "", err
	case err != nil:
		return "", fmt.Errorf("%w: %w", ErrLock, err)
	}
	return plain, nil
}

func (s *Service) open(ctx context.Context, c *Connection) (string, error) {
	plain, err := s.unseal(ctx, c.SealedToken, s.binding("token", c.ID))
	if err != nil && !errors.Is(err, ErrLock) {
		if last := s.unopened.Swap(&c.ID); last == nil || *last != c.ID {
			s.warn("stored token does not open", "stored", err)
		}
	}
	return plain, err
}

func (s *Service) warn(msg, which string, err error) {
	s.c.Logger.Warn("connect: "+msg, "connection", s.c.Name, "token", which, "reason", err.Error())
}

// scopeField keeps the granted scopes with the stored fields, so a product's
// table needs no change. No Config.Fields can have this name (standardFields),
// and Info shows it as Scopes.
const scopeField = "scope"

func (s *Service) info(c *Connection, st Status) Info {
	in := Info{Status: st, ConnectedAt: c.ConnectedAt, Fields: maps.Clone(c.Fields), Scopes: []string{s.c.Scope}}
	granted := strings.Fields(in.Fields[scopeField])
	delete(in.Fields, scopeField)
	for _, o := range s.c.OptionalScopes {
		if slices.Contains(granted, o) {
			in.Scopes = append(in.Scopes, o)
		}
	}
	return in
}

// stateHash is what the Store keeps of an attempt: it matches only the same
// state in the same session. state has a fixed length, so the two can't run
// into each other.
func stateHash(state, session string) []byte { return token.Hash(state + session) }

// single is a query parameter sent exactly once (RFC 6749 §3.1 forbids
// repeats).
func single(q url.Values, name string) (string, bool) {
	if len(q[name]) != 1 {
		return "", false
	}
	return q[name][0], true
}

func text(d map[string]json.RawMessage, name string) string {
	var v string
	if json.Unmarshal(d[name], &v) != nil {
		return ""
	}
	return v
}

// clean keeps a field printable and short; the page shows it as text.
func clean(v string) string {
	r := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, v)))
	return string(r[:min(len(r), maxFieldRunes)])
}

// knownCodes are the OAuth error codes an error of this package may name;
// anything else the service sent is "other", so its text never reaches a log.
var knownCodes = []string{
	"access_denied", "invalid_client", "invalid_client_metadata", "invalid_grant", "invalid_redirect_uri",
	"invalid_request", "invalid_scope", "invalid_target", "server_error", "temporarily_unavailable",
	"unauthorized_client", "unsupported_grant_type", "unsupported_response_type",
}

func knownCode(code string) string {
	if slices.Contains(knownCodes, code) {
		return code
	}
	return "other"
}

func errorCode(body []byte) string {
	var d map[string]json.RawMessage
	_ = json.Unmarshal(body, &d)
	return knownCode(text(d, "error"))
}
