// Package authserver is the OAuth 2.1 authorization server of a product's MCP
// host: the RFC 9728 and RFC 8414 metadata, dynamic client registration
// (RFC 7591, public clients only), the authorization code flow with PKCE S256
// and RFC 8707 resource binding, refresh-token rotation with reuse revoking
// the grant, and the bearer parsing and 401 challenge of the /mcp guard.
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
	"net/http"
	"net/url"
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
	PathResource           = "/mcp"
	PathResourceMetadata   = "/.well-known/oauth-protected-resource"
	PathAuthServerMetadata = "/.well-known/oauth-authorization-server"
	PathAuthorize          = "/oauth/authorize"
	PathRegister           = "/oauth/register"
	PathToken              = "/oauth/token"
	ConsentPath            = "/oauth/consent"
)

// Lifetimes and limits.
const (
	CodeTTL    = 5 * time.Minute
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
	// trailing slash. The resource is Issuer + PathResource.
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
	// and codes (token.New). They must differ.
	AccessPrefix, RefreshPrefix, CodePrefix string
	// Store is the product's storage.
	Store Store[R]
	// Event, when set, is called after a client registers, a code is
	// exchanged for tokens, and a code or refresh token is reused. For audit;
	// it must not write to w.
	Event func(r *http.Request, e Event)
}

// EventKind names an Event.
type EventKind int

const (
	ClientRegistered EventKind = iota + 1
	TokenIssued                // a code was exchanged for the grant's first pair
	CodeReused                 // the grant is revoked
	RefreshReused              // the grant is revoked
)

// redirectRule is the invalid_redirect_uri message: the URIs redirect.Valid
// accepts, loopback paths included (TestRegisterRedirectRule keeps the two
// in step).
const redirectRule = "only " + redirect.ClaudeCallback + " and http://localhost:<port> or http://127.0.0.1:<port> " +
	"with the path /callback or /oauth/callback are accepted"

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

// New checks the configuration and returns the server.
func New[R any](c Config[R]) (*Server[R], error) {
	switch {
	case c.Issuer == "" || strings.HasSuffix(c.Issuer, "/"):
		return nil, errors.New("authserver: Issuer must be an origin with no trailing slash")
	case c.ConsoleOrigin == "" || strings.HasSuffix(c.ConsoleOrigin, "/"):
		return nil, errors.New("authserver: ConsoleOrigin must be an origin with no trailing slash")
	case c.ResourceName == "":
		return nil, errors.New("authserver: ResourceName is required")
	case c.AccessPrefix == "" || c.RefreshPrefix == "" || c.CodePrefix == "":
		return nil, errors.New("authserver: AccessPrefix, RefreshPrefix and CodePrefix are required")
	case c.AccessPrefix == c.RefreshPrefix || c.AccessPrefix == c.CodePrefix || c.RefreshPrefix == c.CodePrefix:
		return nil, errors.New("authserver: AccessPrefix, RefreshPrefix and CodePrefix must differ")
	case c.Store == nil:
		return nil, errors.New("authserver: Store is required")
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
func (s *Server[R]) Resource() string { return s.c.Issuer + PathResource }

// ResourceMetadataURL is the RFC 9728 document for Resource: the well-known
// path with the resource's path appended (§3.1).
func (s *Server[R]) ResourceMetadataURL() string {
	return s.c.Issuer + PathResourceMetadata + PathResource
}

// ---- metadata ----

// ProtectedResourceMetadata is GET PathResourceMetadata, and the same with
// PathResource appended.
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
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         s.c.Issuer,
		"authorization_endpoint":                         s.c.Issuer + PathAuthorize,
		"token_endpoint":                                 s.c.Issuer + PathToken,
		"registration_endpoint":                          s.c.Issuer + PathRegister,
		"scopes_supported":                               s.allScopes,
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"authorization_response_iss_parameter_supported": true,
	})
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
// §3.2.1 allows.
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
		if !redirect.Valid(u) {
			oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", redirectRule)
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
	c := Client{ID: token.New(ClientPrefix), Name: cleanName(req.ClientName), RedirectURIs: req.RedirectURIs, CreatedAt: now}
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
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

// cleanName keeps a client name printable and short: the consent page shows
// it (as text, never HTML).
func cleanName(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		}
		if b.Len() >= maxClientNameLen {
			break
		}
	}
	if b.Len() == 0 {
		return "Unnamed client"
	}
	return b.String()
}

// Client returns a registered client, or nil when id is unknown or not a
// client id's shape. For the consent API (the client's name).
func (s *Server[R]) Client(ctx context.Context, id string) (*Client, error) {
	if !strings.HasPrefix(id, ClientPrefix) || len(id) > maxClientID {
		return nil, nil
	}
	return s.c.Store.Client(ctx, id)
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
	if ru == "" || !redirect.Matches(c.RedirectURIs, ru) {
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
// again with ParseAuthorize.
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
		RedirectURI: req.RedirectURI, Challenge: req.Challenge, TTL: CodeTTL,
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
// form-encoded, public clients only.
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
	switch f.Get("grant_type") {
	case "authorization_code":
		s.exchangeCode(w, r, c, f)
	case "refresh_token":
		s.refresh(w, r, c, f)
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "grant_type must be authorization_code or refresh_token")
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
	case code == nil || code.ClientID != c.ID:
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
	access, refresh := token.New(s.c.AccessPrefix), token.New(s.c.RefreshPrefix)
	res, err := s.c.Store.RedeemCode(ctx, codeHash, s.newPair(access, refresh))
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	switch res.Outcome {
	case OK:
		s.event(r, Event{Kind: TokenIssued, ClientID: c.ID, UserID: res.UserID, GrantID: res.GrantID})
		writeTokens(w, access, refresh, code.Scopes)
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
	access, refresh := token.New(s.c.AccessPrefix), token.New(s.c.RefreshPrefix)
	res, err := s.c.Store.Rotate(r.Context(), token.Hash(plain), c.ID, s.newPair(access, refresh))
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	switch res.Outcome {
	case OK:
		writeTokens(w, access, refresh, res.Scopes)
	case Reused:
		s.event(r, Event{Kind: RefreshReused, ClientID: c.ID, UserID: res.UserID, GrantID: res.GrantID})
		oauthError(w, http.StatusBadRequest, "invalid_grant", "refresh token already used; every token of this grant is revoked")
	case Gone:
		oauthError(w, http.StatusBadRequest, "invalid_grant", descGone)
	default:
		oauthError(w, http.StatusBadRequest, "invalid_grant", descBadRefresh)
	}
}

func (s *Server[R]) newPair(access, refresh string) NewPair {
	return NewPair{AccessHash: token.Hash(access), RefreshHash: token.Hash(refresh), AccessTTL: AccessTTL, RefreshTTL: RefreshTTL}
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

func writeTokens(w http.ResponseWriter, access, refresh string, scopes []string) {
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"token_type":    "Bearer",
		"expires_in":    int(AccessTTL / time.Second),
		"refresh_token": refresh,
		"scope":         strings.Join(scopes, " "),
	})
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
