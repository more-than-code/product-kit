// Package google runs the Google sign-in handshake for a product: the
// redirect to Google and the callback that proves who the person is.
//
// Start sets a short-lived state cookie (state, nonce and PKCE verifier,
// signed with the product's key) and returns Google's URL. Callback checks
// the state, exchanges the code with the PKCE verifier, and checks the ID
// token's signature, issuer, audience, expiry and nonce (go-oidc). It
// returns an account.Identity: Google's stable subject, the address and
// whether Google says it is verified and runs its mailbox, the name and the
// picture.
//
// What the identity may do (sign in, link to an account, create one) is
// package account's decision (SignInWithIdentity), not this package's: an
// unverified address is returned as such, not refused here. The product
// keeps its routes, its error page and its session.
//
// The state cookie is cleared by every callback and expires after ten
// minutes, so a callback URL replayed later finds no state. Nothing here
// stores Google's tokens. For sign-in they are read once for the ID token and
// dropped. A product that also connects a Google API on the person's behalf
// sets Config.Scopes and Config.Offline: Callback then returns the OAuth token
// (Result.Token) for the product to keep as it sees fit, and Refresh and
// Revoke use it later.
//
// Verifier is for a product's own iPhone and Android apps, which get an ID
// token from Google's SDK with no redirect: Verify checks it and returns the
// same identity.
package google

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/signin"
	"github.com/more-than-code/product-kit/server/token"
)

const (
	// Issuer is Google's OpenID issuer.
	Issuer = "https://accounts.google.com"
	// Provider is account.Identity.Provider for an identity from here.
	Provider = "google"
	// StateTTL is how long a started sign-in may take.
	StateTTL = 10 * time.Minute

	maxData    = 256
	maxClaim   = 2048 // bytes kept of a name or picture URL
	httpWait   = 10 * time.Second
	signDomain = "product-kit/signin/google|"
)

// Error is why a callback failed, for the product's own error page and
// audit log. Compare with errors.Is. None of them names an account.
type Error string

func (e Error) Error() string { return "google sign-in: " + string(e) }

const (
	// ErrState: no state cookie, a tampered or expired one, or a state
	// parameter that does not match it. Also what a replayed callback gets.
	ErrState Error = "state"
	// ErrDenied: Google returned an error (the person declined).
	ErrDenied Error = "denied"
	// ErrUnavailable: Google's discovery document could not be read (or, from
	// Verifier.Verify, its keys).
	ErrUnavailable Error = "unavailable"
	// ErrExchange: the code exchange failed.
	ErrExchange Error = "exchange"
	// ErrToken: no ID token, or one whose signature, issuer, audience or
	// expiry is wrong, or with no subject (or, from Verifier.Verify, whose
	// authorized party is not one of the product's apps).
	ErrToken Error = "token"
	// ErrNonce: the ID token is not for this sign-in.
	ErrNonce Error = "nonce"
	// ErrScope: the person did not grant every scope in Config.Scopes
	// (Google lets them untick some).
	ErrScope Error = "scope"
	// ErrRefresh: Google refused the refresh token (invalid_grant: revoked,
	// expired or unknown). Only this error means the grant is gone; a passing
	// failure (Google unreachable, a 5xx, a cancelled request) is
	// ErrUnavailable.
	ErrRefresh Error = "refresh"
	// ErrRevoke: Revoke had no token, could not reach Google, or Google
	// refused the request for another reason than an unknown token.
	ErrRevoke Error = "revoke"
)

// Config is what a product sets.
type Config struct {
	// ClientID and ClientSecret are the product's Google OAuth client, from
	// its configuration. The secret is never logged.
	ClientID, ClientSecret string
	// RedirectURL is the callback registered in Google Cloud, such as
	// "https://app.example.com/api/auth/callback/google".
	RedirectURL string
	// Key signs the state cookie: a secret of at least 32 bytes from the
	// product's configuration.
	Key []byte
	// Cookie is the state cookie's name, such as "__Host-app_google". It is
	// set with signin.SetCookie (Path=/, Secure, HttpOnly, SameSite=Lax:
	// Lax carries it on Google's redirect back).
	Cookie string
	// Issuer is the OpenID issuer; empty means Issuer (Google). Tests set a
	// fake one.
	Issuer string
	// HTTPClient talks to the issuer; nil means a client with a 10 second
	// timeout.
	HTTPClient *http.Client
	// Now is the clock for the state's expiry; nil means time.Now.
	Now func() time.Time
	// Scopes are asked for beside openid, email and profile, such as
	// "https://www.googleapis.com/auth/gmail.readonly". With any set, Callback
	// fails with ErrScope unless Google granted them all, and returns
	// Result.Token. Empty for plain sign-in.
	Scopes []string
	// Offline asks for a refresh token (access_type=offline). Google returns
	// one only when the person sees the consent screen, so Start also asks
	// for prompt=consent. Callback returns Result.Token. Google can still
	// leave Token.RefreshToken empty (a reused grant): the product checks it
	// before it counts the connection as made.
	Offline bool
}

// Handshake runs Start and Callback.
type Handshake struct {
	c Config

	mu       sync.Mutex
	provider *oidc.Provider
}

// New checks c and returns a Handshake. It does not contact Google: the
// discovery document is read on first use and kept.
func New(c Config) (*Handshake, error) {
	switch {
	case c.ClientID == "" || c.ClientSecret == "":
		return nil, errors.New("google: ClientID and ClientSecret are required")
	case len(c.Key) < 32:
		return nil, errors.New("google: Key must be at least 32 bytes")
	case c.Cookie == "":
		return nil, errors.New("google: Cookie is required")
	}
	if u, err := url.Parse(c.RedirectURL); err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("google: RedirectURL must be an absolute http(s) URL")
	}
	if c.Issuer == "" {
		c.Issuer = Issuer
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: httpWait}
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	c.Key = append([]byte(nil), c.Key...)
	for _, sc := range c.Scopes {
		if sc == "" || strings.ContainsAny(sc, " \t\r\n") {
			return nil, errors.New("google: each of Scopes must be one non-empty scope")
		}
	}
	c.Scopes = append([]string(nil), c.Scopes...)
	return &Handshake{c: c}, nil
}

// StartOptions travel with the sign-in and come back from Callback.
type StartOptions struct {
	// Next is where to send the browser afterwards; it is passed through
	// signin.SafeNext, so anything but a path on this origin becomes "/".
	Next string
	// Data is the product's own note for the callback, at most 256 bytes,
	// such as "age=1" when the sign-up age box was ticked. It is signed, not
	// encrypted: the browser can read it.
	Data string
}

// Start sets the state cookie on w and returns the URL at Google to
// redirect the browser to (302), with state, nonce, PKCE S256 and
// prompt=select_account. Errors: ErrUnavailable, or a Data that is too
// long.
func (h *Handshake) Start(ctx context.Context, w http.ResponseWriter, o StartOptions) (redirectTo string, err error) {
	if len(o.Data) > maxData {
		return "", errors.New("google: StartOptions.Data is over 256 bytes")
	}
	p, err := h.discover(ctx)
	if err != nil {
		return "", ErrUnavailable
	}
	st := state{
		State:    token.New(""),
		Verifier: oauth2.GenerateVerifier(),
		Nonce:    token.New(""),
		Next:     signin.SafeNext(o.Next),
		Data:     o.Data,
		Exp:      h.c.Now().Add(StateTTL).Unix(),
	}
	signin.SetCookie(w, h.c.Cookie, h.encode(st), StateTTL)
	opts := []oauth2.AuthCodeOption{
		oidc.Nonce(st.Nonce),
		oauth2.S256ChallengeOption(st.Verifier),
		oauth2.SetAuthURLParam("prompt", "select_account"),
	}
	if h.c.Offline {
		opts[2] = oauth2.SetAuthURLParam("prompt", "consent select_account")
		opts = append(opts, oauth2.AccessTypeOffline)
	}
	return h.oauth(p).AuthCodeURL(st.State, opts...), nil
}

// Result is a finished handshake.
type Result struct {
	// Identity is who Google says the person is. Pass it to
	// account.SignInWithIdentity; check EmailVerified there, not here.
	Identity account.Identity
	// Next and Data are what Start was given (Next already made safe).
	Next string
	Data string
	// Token is Google's OAuth token, set only when Config.Scopes or
	// Config.Offline is: the product keeps it (the refresh token encrypted)
	// or drops it. Never log it.
	Token *Token
}

// Token is an OAuth token from Google.
type Token struct {
	// AccessToken is short-lived; Expiry says until when.
	AccessToken string
	Expiry      time.Time
	// RefreshToken is set on a Callback with Config.Offline. Refresh returns
	// the one to keep: the same unless Google rotated it. Keep it encrypted
	// at rest.
	RefreshToken string
	// Scopes are the scopes Google granted, as it reported them.
	Scopes []string
}

func tokenFrom(t *oauth2.Token) *Token {
	out := &Token{AccessToken: t.AccessToken, RefreshToken: t.RefreshToken, Expiry: t.Expiry}
	if s, _ := t.Extra("scope").(string); s != "" {
		out.Scopes = strings.Fields(s)
	}
	return out
}

// Callback finishes the sign-in on the redirect back from Google. It clears
// the state cookie whatever happens, so a replayed callback finds no state.
// On failure it returns one of the Errors above and the product redirects
// to its sign-in page with its own code; it has written nothing but the
// cleared cookie.
func (h *Handshake) Callback(ctx context.Context, w http.ResponseWriter, r *http.Request) (*Result, error) {
	var st state
	var ok bool
	if c, err := r.Cookie(h.c.Cookie); err == nil {
		st, ok = h.decode(c.Value)
	}
	signin.ClearCookie(w, h.c.Cookie)
	q := r.URL.Query()
	switch {
	case !ok:
		return nil, ErrState
	case !token.Equal([]byte(q.Get("state")), []byte(st.State)):
		return nil, ErrState
	case q.Get("error") != "":
		return nil, ErrDenied
	case q.Get("code") == "":
		return nil, ErrExchange
	}
	ctx = oidc.ClientContext(ctx, h.c.HTTPClient)
	p, err := h.discover(ctx)
	if err != nil {
		return nil, ErrUnavailable
	}
	tok, err := h.oauth(p).Exchange(ctx, q.Get("code"), oauth2.VerifierOption(st.Verifier))
	if err != nil {
		return nil, ErrExchange
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return nil, ErrToken
	}
	idt, err := p.Verifier(&oidc.Config{ClientID: h.c.ClientID, Now: h.c.Now}).Verify(ctx, raw)
	if err != nil || idt.Subject == "" {
		return nil, ErrToken
	}
	if !token.Equal([]byte(idt.Nonce), []byte(st.Nonce)) {
		return nil, ErrNonce
	}
	who, err := identity(idt)
	if err != nil {
		return nil, err
	}
	var granted *Token
	if len(h.c.Scopes) > 0 || h.c.Offline {
		granted = tokenFrom(tok)
		for _, want := range h.c.Scopes {
			if !slices.Contains(granted.Scopes, want) {
				return nil, ErrScope
			}
		}
	}
	return &Result{Identity: who, Next: st.Next, Data: st.Data, Token: granted}, nil
}

// identity reads who a checked ID token is about, for Callback and
// Verifier.Verify. Errors: ErrToken.
func identity(idt *oidc.IDToken) (account.Identity, error) {
	var cl struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Picture       string `json:"picture"`
		HostedDomain  string `json:"hd"`
	}
	if err := idt.Claims(&cl); err != nil || idt.Subject == "" {
		return account.Identity{}, ErrToken
	}
	return account.Identity{
		// The constant, not idt.Issuer: go-oidc also accepts Google's
		// scheme-less "accounts.google.com", and one person must not
		// become two identities.
		Provider:      Provider,
		Subject:       idt.Subject,
		Email:         cl.Email,
		EmailVerified: cl.EmailVerified,
		HostsMailbox:  hostsMailbox(cl.Email, cl.EmailVerified, cl.HostedDomain),
		Label:         bound(cl.Email),
		Name:          bound(cl.Name),
		Picture:       pictureURL(cl.Picture),
	}, nil
}

// hostsMailbox is Google's own rule for when its word on an address is
// authoritative: a Gmail address, or a verified one of a Google Workspace
// organisation (the token names its domain). For any other address Google only
// checked it once, and it may be someone else's by now.
// https://developers.google.com/identity/gsi/web/guides/verify-google-id-token
func hostsMailbox(email string, verified bool, hostedDomain string) bool {
	return strings.HasSuffix(strings.ToLower(email), "@gmail.com") || (verified && hostedDomain != "")
}

// Refresh trades a refresh token from Result.Token for a new access token.
// It fails with ErrRefresh only when Google refuses the refresh token
// (invalid_grant), and the product then treats the connection as gone. Any
// other failure (Google unreachable, a 5xx, a cancelled context, another
// error code) is ErrUnavailable: keep the connection and try again later.
// The error never carries the token.
func (h *Handshake) Refresh(ctx context.Context, refreshToken string) (*Token, error) {
	if refreshToken == "" {
		return nil, ErrRefresh
	}
	ctx = oidc.ClientContext(ctx, h.c.HTTPClient)
	p, err := h.discover(ctx)
	if err != nil {
		return nil, ErrUnavailable
	}
	t, err := h.oauth(p).TokenSource(ctx, &oauth2.Token{RefreshToken: refreshToken}).Token()
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) && re.ErrorCode == "invalid_grant" {
			return nil, ErrRefresh
		}
		return nil, ErrUnavailable
	}
	if t.AccessToken == "" {
		return nil, ErrUnavailable
	}
	return tokenFrom(t), nil
}

// Revoke asks Google to revoke a token (a refresh token revokes the whole
// grant), at the discovery document's revocation_endpoint. A token Google no
// longer knows (400 invalid_token) counts as revoked. Errors: ErrUnavailable
// or ErrRevoke (an empty token included).
func (h *Handshake) Revoke(ctx context.Context, tok string) error {
	if tok == "" {
		return ErrRevoke
	}
	ctx = oidc.ClientContext(ctx, h.c.HTTPClient)
	p, err := h.discover(ctx)
	if err != nil {
		return ErrUnavailable
	}
	var meta struct {
		Revocation string `json:"revocation_endpoint"`
	}
	if err := p.Claims(&meta); err != nil || meta.Revocation == "" {
		return ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, meta.Revocation,
		strings.NewReader(url.Values{"token": {tok}}.Encode()))
	if err != nil {
		return ErrRevoke
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := h.c.HTTPClient.Do(req)
	if err != nil {
		return ErrRevoke
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusBadRequest:
		// Google answers 400 invalid_token for a token it no longer holds;
		// any other 400 (invalid_request) is a refusal.
		var body struct {
			Error string `json:"error"`
		}
		if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&body) == nil && body.Error == "invalid_token" {
			return nil
		}
	}
	return ErrRevoke
}

func (h *Handshake) discover(ctx context.Context) (*oidc.Provider, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.provider != nil {
		return h.provider, nil
	}
	p, err := oidc.NewProvider(oidc.ClientContext(ctx, h.c.HTTPClient), h.c.Issuer)
	if err != nil {
		return nil, err
	}
	h.provider = p
	return p, nil
}

func (h *Handshake) oauth(p *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     h.c.ClientID,
		ClientSecret: h.c.ClientSecret,
		Endpoint:     p.Endpoint(),
		RedirectURL:  h.c.RedirectURL,
		Scopes:       append([]string{oidc.ScopeOpenID, "email", "profile"}, h.c.Scopes...),
	}
}

// state is the signed round-trip cookie.
type state struct {
	State    string `json:"s"`
	Verifier string `json:"v"`
	Nonce    string `json:"n"`
	Next     string `json:"x"`
	Data     string `json:"d,omitempty"`
	Exp      int64  `json:"e"`
}

func (h *Handshake) sign(payload string) string {
	m := hmac.New(sha256.New, h.c.Key)
	m.Write([]byte(signDomain + h.c.Cookie + "|" + payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (h *Handshake) encode(st state) string {
	b, _ := json.Marshal(st)
	p := base64.RawURLEncoding.EncodeToString(b)
	return p + "." + h.sign(p)
}

// decode returns the state when its signature is valid and it has not
// expired.
func (h *Handshake) decode(v string) (state, bool) {
	p, sig, ok := strings.Cut(v, ".")
	if !ok || len(v) > 4096 || !hmac.Equal([]byte(sig), []byte(h.sign(p))) {
		return state{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil {
		return state{}, false
	}
	var st state
	if json.Unmarshal(b, &st) != nil || st.State == "" || st.Verifier == "" || st.Nonce == "" {
		return state{}, false
	}
	if h.c.Now().Unix() >= st.Exp {
		return state{}, false
	}
	return st, true
}

func bound(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > maxClaim {
		s = s[:maxClaim]
	}
	return strings.ToValidUTF8(s, "")
}

// pictureURL keeps a picture only when it is an https URL of sane length;
// the product stores it and a page later loads it.
func pictureURL(s string) string {
	if len(s) > maxClaim {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return s
}
