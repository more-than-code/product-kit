// Package authserver is the OAuth 2.1 authorization server of a product's MCP
// host: the RFC 9728 and RFC 8414 metadata, dynamic client registration
// (RFC 7591, public clients only), the authorization code flow with PKCE S256
// and RFC 8707 resource binding, refresh-token rotation with reuse revoking
// the grant, and the bearer parsing and 401 challenge of the /mcp guard.
//
// With Config.ResourcePath and Config.SingleToken the same server protects
// another path and issues one token that does not renew, for a connected
// server that only files into the product. It lasts until it is revoked, or
// for Config.TokenTTL.
//
// The kit owns the protocol; the product owns the data. Every read and write
// goes through the product's Store, which receives hashes only: a plaintext
// token or code exists only here, in one response each. The product keeps
// its tables, its access-token check (Verify) and grant type, its consent
// page and API, audit (through Config.Event), and its routes.
//
// It never resolves a browser session: Authorize sends the browser to the
// console's consent page, whose API decides who the user is and calls
// Approve.
//
// Rate limits stay in the product, which must put a per-address limit in
// front of Register, Authorize and Token, and a per-token limit on /mcp.
// Registrations are also capped at MaxRegistrationsPerHour from all
// addresses together, through the Store, whatever the product does.
//
// Source: Defect Drainer's internal/oauthsrv, which SKF Cloud's
// internal/oauth was ported from.
package authserver

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/more-than-code/product-kit/server/oauth/redirect"
	"github.com/more-than-code/product-kit/server/token"
)

// Paths the MCP host serves, and the console page Authorize sends the
// browser to.
const (
	// PathResource is the protected path when Config.ResourcePath is "".
	PathResource           = "/mcp"
	PathResourceMetadata   = "/.well-known/oauth-protected-resource"
	PathAuthServerMetadata = "/.well-known/oauth-authorization-server"
	PathAuthorize          = "/oauth/authorize"
	PathRegister           = "/oauth/register"
	PathToken              = "/oauth/token"
	PathRevoke             = "/oauth/revoke"
	ConsentPath            = "/oauth/consent"
)

// Lifetimes and limits.
const (
	// CodeTTL is a code's lifetime when Config.CodeTTL is 0.
	CodeTTL    = 5 * time.Minute
	maxCodeTTL = 10 * time.Minute
	AccessTTL  = time.Hour
	RefreshTTL = 30 * 24 * time.Hour

	// ClientPrefix starts every client id: ClientPrefix + 43 base64url.
	ClientPrefix = "mcl_"
	// MaxRegistrationsPerHour caps registrations from all addresses
	// together, so rotating addresses cannot grow the client table without
	// bound.
	MaxRegistrationsPerHour = 200

	maxBody          = 16 << 10
	maxRedirectURIs  = 5
	maxClientNameLen = 100
	maxState         = 512
	maxToken         = 128 // tokens and codes, before any lookup
	maxClientID      = 64
)

// Config is a product's authorization server.
type Config[R any] struct {
	// Issuer is the MCP origin, such as https://mcp.example.com, with no
	// trailing slash. The resource is Issuer + ResourcePath.
	Issuer string
	// ConsoleOrigin is where the consent page lives.
	ConsoleOrigin string
	// ResourceName is the product's name in the resource metadata.
	ResourceName string
	// BaseScope is in every grant; OptionalScopes are the consent page's
	// checkboxes.
	BaseScope      string
	OptionalScopes []string
	// AccessPrefix, RefreshPrefix and CodePrefix start the product's tokens
	// and codes (token.New). They must differ. With SingleToken there is no
	// refresh token, and RefreshPrefix must be empty.
	AccessPrefix, RefreshPrefix, CodePrefix string
	// Store is the product's storage.
	Store Store[R]
	// Event, when set, is called after a client registers, a code is
	// exchanged for tokens, a code or refresh token is reused, and a client
	// revokes its grant. For audit; it must not write to w.
	Event func(r *http.Request, e Event)

	// The fields below are for a product that moves an existing OAuth server
	// onto the kit and keeps its clients. Their zero values are the kit's
	// defaults.

	// Redirect is the redirect-URI rule. The zero value is redirect.Claude.
	Redirect redirect.Rule
	// AcceptClientID, when set, lets client ids of another shape through to
	// the Store besides ClientPrefix ones: the ids a ported server issued.
	// New clients still get ClientPrefix ids. Ids over 64 bytes are refused
	// before it is called.
	AcceptClientID func(id string) bool
	// CodeTTL is a code's lifetime: 0 means the package's CodeTTL (5
	// minutes); New refuses a negative value or more than 10 minutes.
	CodeTTL time.Duration
	// ClientNameMax is where a client's name is cut: characters stop being
	// added once it reaches this many bytes, so it holds at most this many
	// characters. 0 means 100; New refuses a negative value or more than
	// 100.
	ClientNameMax int
	// Handoff, when set, replaces Authorize's redirect to the consent page:
	// it gets the checked request and writes the response (store it,
	// redirect with its id). Cache-Control: no-store is already set. The
	// product later rebuilds the AuthRequest it stored and passes it to
	// Approve. It is never called for a refused request.
	Handoff func(w http.ResponseWriter, r *http.Request, req *AuthRequest)

	// The fields below are for a second server that protects something other
	// than /mcp. Their zero values are the kit's defaults. Two servers in one
	// product need their own Issuer and prefixes, and each Store must know
	// only its own clients and codes.

	// ResourcePath is the protected path, such as /api/intake: "" means
	// PathResource. It is in the resource, the resource metadata and the 401
	// challenge. New refuses anything but plain segments ("/a/b"; letters,
	// digits, ".", "_", "~" and "-"), with no trailing slash. The endpoint
	// paths do not change.
	ResourcePath string
	// SingleToken makes a code issue one token, under AccessPrefix, that
	// lasts until it is revoked or, with TokenTTL, until that has passed: the
	// answer has no refresh_token, the refresh_token grant is refused and
	// Store.Rotate is never called. Give the token the least it needs. The
	// Store must be a Revoker, so that a client can end the token (New
	// refuses another), and must read a NewPair with no RefreshHash as
	// NewPair says. A code whose scopes are not this server's is refused.
	SingleToken bool
	// TokenTTL is the lifetime of SingleToken's token, counted from the code
	// swap; the answer then has expires_in. 0 means no expiry and no
	// expires_in. When it ends, the client goes through Authorize again. The
	// Store and the product's Verify enforce it, not this package: before
	// setting it, run authservertest with Fixture.TokenExpires. New refuses
	// it without SingleToken, and anything but whole seconds.
	TokenTTL time.Duration
}

// EventKind names an Event.
type EventKind int

const (
	ClientRegistered EventKind = iota + 1
	TokenIssued                // a code was exchanged for the grant's first tokens
	CodeReused                 // the grant is revoked
	RefreshReused              // the grant is revoked
	TokenRevoked               // a client revoked its grant (Revoke)
)

func (k EventKind) String() string {
	switch k {
	case ClientRegistered:
		return "client_registered"
	case TokenIssued:
		return "token_issued"
	case CodeReused:
		return "code_reused"
	case RefreshReused:
		return "refresh_reused"
	case TokenRevoked:
		return "token_revoked"
	}
	return "unknown"
}

// Event is what Config.Event receives. It never holds a token or a code.
type Event struct {
	Kind                      EventKind
	ClientID, UserID, GrantID string
}

// Server is the authorization server.
type Server[R any] struct {
	c         Config[R]
	allScopes []string
	now       func() time.Time
}

// resourcePathRe is Config.ResourcePath: it goes into URLs and into a quoted
// header value as is.
var resourcePathRe = regexp.MustCompile(`^(/[A-Za-z0-9._~-]+)+$`)

// New checks the configuration and returns the server.
func New[R any](c Config[R]) (*Server[R], error) {
	if c.ResourcePath == "" {
		c.ResourcePath = PathResource
	}
	switch {
	case c.Issuer == "" || strings.HasSuffix(c.Issuer, "/"):
		return nil, errors.New("authserver: Issuer must be an origin with no trailing slash")
	case c.ConsoleOrigin == "" || strings.HasSuffix(c.ConsoleOrigin, "/"):
		return nil, errors.New("authserver: ConsoleOrigin must be an origin with no trailing slash")
	case c.ResourceName == "":
		return nil, errors.New("authserver: ResourceName is required")
	case !resourcePathRe.MatchString(c.ResourcePath) || path.Clean(c.ResourcePath) != c.ResourcePath:
		return nil, errors.New("authserver: ResourcePath must be empty (the default) or a path such as /api/intake")
	case c.SingleToken && c.RefreshPrefix != "":
		return nil, errors.New("authserver: RefreshPrefix must be empty with SingleToken")
	case c.SingleToken && (c.AccessPrefix == "" || c.CodePrefix == ""):
		return nil, errors.New("authserver: AccessPrefix and CodePrefix are required")
	case !c.SingleToken && (c.AccessPrefix == "" || c.RefreshPrefix == "" || c.CodePrefix == ""):
		return nil, errors.New("authserver: AccessPrefix, RefreshPrefix and CodePrefix are required")
	case c.AccessPrefix == c.RefreshPrefix || c.AccessPrefix == c.CodePrefix || c.RefreshPrefix == c.CodePrefix:
		return nil, errors.New("authserver: AccessPrefix, RefreshPrefix and CodePrefix must differ")
	case c.TokenTTL != 0 && !c.SingleToken:
		return nil, errors.New("authserver: TokenTTL is only for SingleToken")
	case c.TokenTTL < 0 || c.TokenTTL%time.Second != 0:
		return nil, errors.New("authserver: TokenTTL must be 0 (no expiry) or whole seconds")
	case c.Store == nil:
		return nil, errors.New("authserver: Store is required")
	case c.CodeTTL < 0 || c.CodeTTL > maxCodeTTL:
		return nil, errors.New("authserver: CodeTTL must be 0 (the default) or at most 10 minutes")
	case c.ClientNameMax < 0 || c.ClientNameMax > maxClientNameLen:
		return nil, errors.New("authserver: ClientNameMax must be 0 (the default) or 1 to 100")
	}
	if _, ok := c.Store.(Revoker); c.SingleToken && !ok {
		return nil, errors.New("authserver: SingleToken needs a Store that is a Revoker, so that a client can end its token")
	}
	if c.CodeTTL == 0 {
		c.CodeTTL = CodeTTL
	}
	if c.ClientNameMax == 0 {
		c.ClientNameMax = maxClientNameLen
	}
	all := []string{c.BaseScope}
	for _, s := range append([]string{c.BaseScope}, c.OptionalScopes...) {
		if s == "" || strings.ContainsAny(s, " \t\r\n\"\\") {
			return nil, fmt.Errorf("authserver: scope %q is empty or holds a space or quote", s)
		}
	}
	for _, s := range c.OptionalScopes {
		if slices.Contains(all, s) {
			return nil, fmt.Errorf("authserver: scope %q is listed twice", s)
		}
		all = append(all, s)
	}
	c.OptionalScopes = slices.Clone(c.OptionalScopes)
	return &Server[R]{c: c, allScopes: all, now: time.Now}, nil
}

// Resource is the protected resource's URL, the only RFC 8707 resource a
// token is issued for.
func (s *Server[R]) Resource() string { return s.c.Issuer + s.c.ResourcePath }

// ResourceMetadataURL is the RFC 9728 document for Resource: the well-known
// path with the resource's path appended (§3.1).
func (s *Server[R]) ResourceMetadataURL() string {
	return s.c.Issuer + PathResourceMetadata + s.c.ResourcePath
}

// grantTypes are the grants the token endpoint takes.
func (s *Server[R]) grantTypes() []string {
	if s.c.SingleToken {
		return []string{"authorization_code"}
	}
	return []string{"authorization_code", "refresh_token"}
}

// ---- metadata ----

// ProtectedResourceMetadata is GET PathResourceMetadata, and the same with
// the protected path (Config.ResourcePath) appended.
func (s *Server[R]) ProtectedResourceMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 s.Resource(),
		"authorization_servers":    []string{s.c.Issuer},
		"scopes_supported":         s.allScopes,
		"bearer_methods_supported": []string{"header"},
		"resource_name":            s.c.ResourceName,
	})
}

// AuthServerMetadata is GET PathAuthServerMetadata.
func (s *Server[R]) AuthServerMetadata(w http.ResponseWriter, _ *http.Request) {
	m := map[string]any{
		"issuer":                                         s.c.Issuer,
		"authorization_endpoint":                         s.c.Issuer + PathAuthorize,
		"token_endpoint":                                 s.c.Issuer + PathToken,
		"registration_endpoint":                          s.c.Issuer + PathRegister,
		"scopes_supported":                               s.allScopes,
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          s.grantTypes(),
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"authorization_response_iss_parameter_supported": true,
	}
	if _, ok := s.c.Store.(Revoker); ok {
		m["revocation_endpoint"] = s.c.Issuer + PathRevoke
	}
	writeJSON(w, http.StatusOK, m)
}

// ---- registration (RFC 7591) ----

type registerRequest struct {
	RedirectURIs  []string `json:"redirect_uris"`
	ClientName    string   `json:"client_name"`
	GrantTypes    []string `json:"grant_types"`
	ResponseTypes []string `json:"response_types"`
}

// Register is POST PathRegister. Every client is public (PKCE, no secret): a
// requested auth method other than "none" is answered as "none", as RFC 7591
// §3.2.1 allows. In the same way, with SingleToken a client that asks for the
// refresh_token grant is registered without it.
func (s *Server[R]) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "body must be a JSON client metadata document")
		return
	}
	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > maxRedirectURIs {
		oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uris must list 1 to 5 URIs")
		return
	}
	for _, u := range req.RedirectURIs {
		if !s.c.Redirect.Valid(u) {
			oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", s.c.Redirect.Describe())
			return
		}
	}
	for _, g := range req.GrantTypes {
		if g != "authorization_code" && g != "refresh_token" {
			oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "grant_types may hold authorization_code and refresh_token only")
			return
		}
	}
	for _, rt := range req.ResponseTypes {
		if rt != "code" {
			oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "response_types may hold code only")
			return
		}
	}
	now := s.now()
	c := Client{ID: token.New(ClientPrefix), Name: cleanName(req.ClientName, s.c.ClientNameMax), RedirectURIs: req.RedirectURIs, CreatedAt: now}
	stored, err := s.c.Store.RegisterClient(r.Context(), c, MaxRegistrationsPerHour)
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	if !stored {
		w.Header().Set("Retry-After", "3600")
		oauthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "too many client registrations; try again later")
		return
	}
	s.event(r, Event{Kind: ClientRegistered, ClientID: c.ID})
	writeJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  c.ID,
		"client_id_issued_at":        now.Unix(),
		"client_name":                c.Name,
		"redirect_uris":              c.RedirectURIs,
		"grant_types":                s.grantTypes(),
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

// cleanName keeps a client name printable and short: the consent page shows
// it (as text, never HTML). Runes stop being added once it reaches max bytes.
func cleanName(raw string, max int) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		}
		if b.Len() >= max {
			break
		}
	}
	if b.Len() == 0 {
		return "Unnamed client"
	}
	return b.String()
}

// Client returns a registered client, or nil when id is unknown or not a
// client id's shape (ClientPrefix, or one AcceptClientID accepts). For the
// consent API (the client's name).
func (s *Server[R]) Client(ctx context.Context, id string) (*Client, error) {
	if !s.clientIDShape(id) {
		return nil, nil
	}
	return s.c.Store.Client(ctx, id)
}

// clientIDShape reports whether id may be looked up: at most 64 bytes, and
// ClientPrefix or accepted by AcceptClientID.
func (s *Server[R]) clientIDShape(id string) bool {
	if len(id) > maxClientID {
		return false
	}
	return strings.HasPrefix(id, ClientPrefix) || (s.c.AcceptClientID != nil && s.c.AcceptClientID(id))
}

// ---- authorization ----

// AuthRequest is a validated authorization request.
type AuthRequest struct {
	Client      *Client
	RedirectURI string
	State       string
	Challenge   string
	Scopes      []string
}

// AuthError is a refused authorization request. When Redirect is false the
// redirect URI could not be trusted, so the error is shown to the browser
// and never sent to the client.
type AuthError struct {
	Code, Description string
	Redirect          bool
}

func (e *AuthError) Error() string { return e.Code + ": " + e.Description }

// challengeRe is a PKCE S256 challenge: base64url of a SHA-256, 43
// characters. verifierRe is RFC 7636 §4.1's code_verifier.
var (
	challengeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	verifierRe  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

// ParseAuthorize validates an authorization request's query. The client and
// redirect URI are checked first; after that every error may go back to the
// client's redirect URI (AuthError.Redirect).
func (s *Server[R]) ParseAuthorize(ctx context.Context, q url.Values) (*AuthRequest, error) {
	c, err := s.Client(ctx, q.Get("client_id"))
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, &AuthError{Code: "invalid_client", Description: "unknown client_id"}
	}
	ru := q.Get("redirect_uri")
	if ru == "" || !s.c.Redirect.Matches(c.RedirectURIs, ru) {
		return nil, &AuthError{Code: "invalid_request", Description: "redirect_uri is not registered for this client"}
	}
	req := &AuthRequest{Client: c, RedirectURI: ru, State: q.Get("state")}
	fail := func(code, desc string) (*AuthRequest, error) {
		return req, &AuthError{Code: code, Description: desc, Redirect: true}
	}
	if len(req.State) > maxState {
		return fail("invalid_request", "state is too long")
	}
	if q.Get("response_type") != "code" {
		return fail("unsupported_response_type", "response_type must be code")
	}
	if q.Get("code_challenge_method") != "S256" || !challengeRe.MatchString(q.Get("code_challenge")) {
		return fail("invalid_request", "PKCE with code_challenge_method S256 is required")
	}
	req.Challenge = q.Get("code_challenge")
	if q.Get("resource") != s.Resource() {
		return fail("invalid_target", "resource must be "+s.Resource())
	}
	scopes, ok := s.parseScopes(q.Get("scope"))
	if !ok {
		return fail("invalid_scope", "scope may hold "+joinAnd(s.allScopes))
	}
	req.Scopes = scopes
	return req, nil
}

// parseScopes returns the requested scopes, sorted and de-duplicated, or the
// base scope alone when none is asked for. They decide only which of the
// consent page's boxes start ticked; the grant is what the user ticks
// (GrantScopes).
func (s *Server[R]) parseScopes(raw string) ([]string, bool) {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return []string{s.c.BaseScope}, true
	}
	out := []string{}
	for _, f := range fields {
		if !slices.Contains(s.allScopes, f) {
			return nil, false
		}
		if !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return out, true
}

// ownScopes reports whether scopes are ones Approve here could have granted.
// It is a second line of defence for SingleToken: if a product's stores
// overlap, a code another server issued must not become a token with no
// expiry.
func (s *Server[R]) ownScopes(scopes []string) bool {
	return slices.Contains(scopes, s.c.BaseScope) &&
		!slices.ContainsFunc(scopes, func(x string) bool { return !slices.Contains(s.allScopes, x) })
}

// ErrForgedScope is a consent decision naming a scope that is not one of the
// consent page's boxes.
var ErrForgedScope = errors.New("scope is not one of the consent page's choices")

// GrantScopes is what a consent decision grants: the base scope always, plus
// each ticked box. A ticked scope must be one of OptionalScopes (the base
// scope is accepted and changes nothing); anything else is ErrForgedScope.
// The result is sorted and de-duplicated.
func (s *Server[R]) GrantScopes(ticked []string) ([]string, error) {
	out := []string{s.c.BaseScope}
	for _, t := range ticked {
		if t != s.c.BaseScope && !slices.Contains(s.c.OptionalScopes, t) {
			return nil, ErrForgedScope
		}
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	slices.Sort(out)
	return out, nil
}

// Authorize is GET PathAuthorize on the MCP host. It cannot see the console
// session, so after checking the request it sends the browser to the
// console's consent page with the same query, which the consent API checks
// again with ParseAuthorize. With Config.Handoff set, the checked request
// goes to Handoff instead.
func (s *Server[R]) Authorize(w http.ResponseWriter, r *http.Request) {
	req, err := s.ParseAuthorize(r.Context(), r.URL.Query())
	var ae *AuthError
	switch {
	case errors.As(err, &ae) && !ae.Redirect:
		oauthError(w, http.StatusBadRequest, ae.Code, ae.Description)
		return
	case errors.As(err, &ae):
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, s.ErrorRedirect(req, ae.Code, ae.Description), http.StatusFound)
		return
	case err != nil:
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if s.c.Handoff != nil {
		s.c.Handoff(w, r, req)
		return
	}
	http.Redirect(w, r, s.c.ConsoleOrigin+ConsentPath+"?"+r.URL.RawQuery, http.StatusFound)
}

// ErrorRedirect is the client's redirect URI carrying an error (RFC 6749
// §4.1.2.1), with state and iss (RFC 9207). Use it only with a request
// ParseAuthorize returned, whose redirect URI is verified.
func (s *Server[R]) ErrorRedirect(req *AuthRequest, code, desc string) string {
	v := url.Values{"error": {code}, "iss": {s.c.Issuer}}
	if desc != "" {
		v.Set("error_description", desc)
	}
	if req.State != "" {
		v.Set("state", req.State)
	}
	return withQuery(req.RedirectURI, v)
}

// Approve issues a code for userID reaching reach, holding the base scope
// plus the ticked ones (GrantScopes, checked here again so no caller can
// store anything else), and returns the redirect URI carrying it. The caller
// has checked that the user may have reach; the Store checks again, and its
// errors are returned unchanged.
func (s *Server[R]) Approve(ctx context.Context, req *AuthRequest, userID string, ticked []string, reach R) (string, error) {
	scopes, err := s.GrantScopes(ticked)
	if err != nil {
		return "", err
	}
	code := token.New(s.c.CodePrefix)
	if err := s.c.Store.IssueCode(ctx, NewCode{
		Hash: token.Hash(code), ClientID: req.Client.ID, UserID: userID, Scopes: scopes,
		RedirectURI: req.RedirectURI, Challenge: req.Challenge, TTL: s.c.CodeTTL,
	}, reach); err != nil {
		return "", err
	}
	v := url.Values{"code": {code}, "iss": {s.c.Issuer}}
	if req.State != "" {
		v.Set("state", req.State)
	}
	return withQuery(req.RedirectURI, v), nil
}

func withQuery(base string, v url.Values) string {
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + v.Encode()
}

// ---- token ----

// Token is POST PathToken: grant_type authorization_code or refresh_token,
// form-encoded, public clients only. With SingleToken, authorization_code
// only.
func (s *Server[R]) Token(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "body must be form-encoded")
		return
	}
	f := r.PostForm
	c, err := s.Client(r.Context(), f.Get("client_id"))
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	if c == nil {
		oauthError(w, http.StatusUnauthorized, "invalid_client", "unknown client_id")
		return
	}
	if res := f.Get("resource"); res != "" && res != s.Resource() {
		oauthError(w, http.StatusBadRequest, "invalid_target", "resource must be "+s.Resource())
		return
	}
	switch gt := f.Get("grant_type"); {
	case gt == "authorization_code":
		s.exchangeCode(w, r, c, f)
	case gt == "refresh_token" && !s.c.SingleToken:
		s.refresh(w, r, c, f)
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "grant_type must be "+strings.Join(s.grantTypes(), " or "))
	}
}

const (
	descBadCode    = "unknown or used code"
	descBadRefresh = "unknown, expired or revoked refresh token"
	descGone       = "the user no longer has access to anything this connection covers"
)

func (s *Server[R]) exchangeCode(w http.ResponseWriter, r *http.Request, c *Client, f url.Values) {
	ctx := r.Context()
	plain := f.Get("code")
	if !strings.HasPrefix(plain, s.c.CodePrefix) || len(plain) > maxToken {
		oauthError(w, http.StatusBadRequest, "invalid_grant", descBadCode)
		return
	}
	codeHash := token.Hash(plain)
	code, err := s.c.Store.Code(ctx, codeHash)
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	// Everything the code's holder must prove is checked before the code is
	// touched, so a leaked code alone can neither spend it nor revoke what it
	// issued.
	switch {
	case code == nil || code.ClientID != c.ID || (s.c.SingleToken && !s.ownScopes(code.Scopes)):
		oauthError(w, http.StatusBadRequest, "invalid_grant", descBadCode)
		return
	case f.Get("redirect_uri") != code.RedirectURI:
		oauthError(w, http.StatusBadRequest, "invalid_grant", "redirect_uri does not match the authorization request")
		return
	case !verifierRe.MatchString(f.Get("code_verifier")) || !pkceOK(f.Get("code_verifier"), code.Challenge):
		oauthError(w, http.StatusBadRequest, "invalid_grant", "code_verifier does not match the code_challenge")
		return
	case code.Expired && !code.Used:
		oauthError(w, http.StatusBadRequest, "invalid_grant", "code expired")
		return
	}
	access, refresh, pair := s.mint()
	res, err := s.c.Store.RedeemCode(ctx, codeHash, pair)
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	switch res.Outcome {
	case OK:
		s.event(r, Event{Kind: TokenIssued, ClientID: c.ID, UserID: res.UserID, GrantID: res.GrantID})
		writeTokens(w, access, refresh, pair.AccessTTL, code.Scopes, res.Extra)
	case Expired:
		oauthError(w, http.StatusBadRequest, "invalid_grant", "code expired")
	case Gone:
		oauthError(w, http.StatusBadRequest, "invalid_grant", descGone)
	case Reused:
		// A replayed code, with the right verifier: what it issued is revoked
		// (RFC 6749 §4.1.2).
		s.event(r, Event{Kind: CodeReused, ClientID: c.ID, UserID: res.UserID, GrantID: res.GrantID})
		oauthError(w, http.StatusBadRequest, "invalid_grant", descBadCode)
	default:
		oauthError(w, http.StatusBadRequest, "invalid_grant", descBadCode)
	}
}

func (s *Server[R]) refresh(w http.ResponseWriter, r *http.Request, c *Client, f url.Values) {
	plain := f.Get("refresh_token")
	if !strings.HasPrefix(plain, s.c.RefreshPrefix) || len(plain) > maxToken {
		oauthError(w, http.StatusBadRequest, "invalid_grant", descBadRefresh)
		return
	}
	access, refresh, pair := s.mint()
	res, err := s.c.Store.Rotate(r.Context(), token.Hash(plain), c.ID, pair)
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	switch res.Outcome {
	case OK:
		writeTokens(w, access, refresh, pair.AccessTTL, res.Scopes, res.Extra)
	case Reused:
		s.event(r, Event{Kind: RefreshReused, ClientID: c.ID, UserID: res.UserID, GrantID: res.GrantID})
		oauthError(w, http.StatusBadRequest, "invalid_grant", "refresh token already used; every token of this grant is revoked")
	case Gone:
		oauthError(w, http.StatusBadRequest, "invalid_grant", descGone)
	default:
		oauthError(w, http.StatusBadRequest, "invalid_grant", descBadRefresh)
	}
}

// ---- revocation (RFC 7009) ----

// Revoke is POST PathRevoke, served when the Store is a Revoker (else 404):
// a client revokes the grant of an access or refresh token it holds. Holding
// the token is the proof, as RFC 7009 allows for public clients; with a
// client_id, only that client's token is revoked. Every form request is 200
// with an empty body, whether or not anything was revoked; a body that is
// not a form is 400 invalid_request. token_type_hint is ignored. The store
// is called only for a token of this server's access or refresh shape. Put
// a per-address limit in front, as with the other endpoints.
func (s *Server[R]) Revoke(w http.ResponseWriter, r *http.Request) {
	rv, ok := s.c.Store.(Revoker)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/x-www-form-urlencoded" {
		oauthError(w, http.StatusBadRequest, "invalid_request", "body must be form-encoded")
		return
	}
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "body must be form-encoded")
		return
	}
	f := r.PostForm
	plain, clientID := f.Get("token"), f.Get("client_id")
	shaped := len(plain) <= maxToken &&
		(token.HasPrefix(plain, s.c.AccessPrefix) || token.HasPrefix(plain, s.c.RefreshPrefix)) // an empty RefreshPrefix (SingleToken) matches nothing
	if shaped && (clientID == "" || s.clientIDShape(clientID)) {
		res, err := rv.RevokeToken(r.Context(), token.Hash(plain), clientID)
		if err != nil {
			oauthError(w, http.StatusInternalServerError, "server_error", "")
			return
		}
		if res.Outcome == OK {
			s.event(r, Event{Kind: TokenRevoked, ClientID: clientID, UserID: res.UserID, GrantID: res.GrantID})
		}
	}
	w.WriteHeader(http.StatusOK)
}

// mint returns a fresh access and refresh token and what the Store keeps of
// them. With SingleToken there is no refresh token (""), and the
// lifetime is Config.TokenTTL.
func (s *Server[R]) mint() (access, refresh string, p NewPair) {
	access = token.New(s.c.AccessPrefix)
	if s.c.SingleToken {
		return access, "", NewPair{AccessHash: token.Hash(access), AccessTTL: s.c.TokenTTL}
	}
	refresh = token.New(s.c.RefreshPrefix)
	return access, refresh, NewPair{AccessHash: token.Hash(access), RefreshHash: token.Hash(refresh), AccessTTL: AccessTTL, RefreshTTL: RefreshTTL}
}

func (s *Server[R]) event(r *http.Request, e Event) {
	if s.c.Event != nil {
		s.c.Event(r, e)
	}
}

// pkceOK is RFC 7636 S256: base64url(SHA-256(verifier)) == challenge, in
// constant time.
func pkceOK(verifier, challenge string) bool {
	sum := sha256.Sum256([]byte(verifier))
	return token.Equal([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge))
}

// standardFields are the token answer's own names (RFC 6749 §5.1 and §5.2,
// and the other registered ones a client acts on). Result.Extra cannot set
// them.
var standardFields = []string{
	"access_token", "token_type", "expires_in", "refresh_token", "scope", "state", "iss",
	"error", "error_description", "error_uri", "id_token", "issued_token_type", "authorization_details",
}

// standardField compares names in any letter case, because some JSON readers
// (Go's among them) match field names that way.
func standardField(name string) bool {
	return slices.ContainsFunc(standardFields, func(f string) bool { return strings.EqualFold(f, name) })
}

// writeTokens answers with the tokens. With SingleToken there is no refresh
// token (""), and a ttl of 0 is a token with no expiry: the answer names
// neither.
func writeTokens(w http.ResponseWriter, access, refresh string, ttl time.Duration, scopes []string, extra map[string]string) {
	m := map[string]any{
		"access_token": access,
		"token_type":   "Bearer",
		"scope":        strings.Join(scopes, " "),
	}
	if ttl > 0 {
		m["expires_in"] = int64(ttl / time.Second)
	}
	if refresh != "" {
		m["refresh_token"] = refresh
	}
	for k, v := range extra {
		if !standardField(k) {
			m[k] = v
		}
	}
	writeJSON(w, http.StatusOK, m)
}

// ---- the /mcp guard ----

// Bearer is the request's Authorization: Bearer value, the scheme in any
// case, 1 to 128 bytes after trimming. Which kind of token it is, the
// product's Verify decides (AccessHash first).
func Bearer(r *http.Request) (plain string, ok bool) {
	scheme, tok, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	tok = strings.TrimSpace(tok)
	if !ok || !strings.EqualFold(scheme, "Bearer") || tok == "" || len(tok) > maxToken {
		return "", false
	}
	return tok, true
}

// AccessHash is the hash the Store keeps for plain, or false when plain is
// not this server's access-token shape (prefix, at most 128 bytes): then
// look nothing up.
func (s *Server[R]) AccessHash(plain string) ([]byte, bool) {
	if !strings.HasPrefix(plain, s.c.AccessPrefix) || len(plain) > maxToken {
		return nil, false
	}
	return token.Hash(plain), true
}

// SetChallenge sets the 401's WWW-Authenticate: the resource metadata (RFC
// 9728 §5.1), the base scope and, for a bad token, error="invalid_token"
// (errCode; "" for a request with no token). errCode is written into the
// header as is: pass only a fixed RFC 6750 code, never request data. The
// product writes the status and body.
func (s *Server[R]) SetChallenge(w http.ResponseWriter, errCode string) {
	v := `Bearer resource_metadata="` + s.ResourceMetadataURL() + `", scope="` + s.c.BaseScope + `"`
	if errCode != "" {
		v += `, error="` + errCode + `"`
	}
	w.Header().Set("WWW-Authenticate", v)
}

// ---- helpers ----

// joinAnd is "a, b and c".
func joinAnd(xs []string) string {
	if len(xs) <= 1 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// oauthError is an RFC 6749 §5.2 error body.
func oauthError(w http.ResponseWriter, code int, errCode, desc string) {
	body := map[string]string{"error": errCode}
	if desc != "" {
		body["error_description"] = desc
	}
	writeJSON(w, code, body)
}
