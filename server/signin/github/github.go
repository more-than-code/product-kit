// Package github runs the GitHub sign-in handshake for a product: the redirect to GitHub and the
// callback that proves who the person is.
//
// Start sets a short-lived state cookie (state and PKCE verifier, signed with the product's key) and
// returns GitHub's URL. Callback checks the state, exchanges the code with the PKCE verifier and reads
// the person's id and login from GitHub. It asks GitHub for no permission and no email address, unless
// Config.Email is set: then it also reads the person's verified primary address.
//
// Know people by Result.ID, which never changes hands. The login is a name to show: a person can
// change it, and someone else can take the old one. Refresh it at every sign-in and match nothing on
// it.
//
// Who may make an account is the product's decision, not this package's. The product keeps its
// routes, its error page and its session.
//
// The state cookie is cleared by every callback and expires after ten minutes, so a callback URL
// replayed later finds no state. GitHub's access token is used once, for the person's id, login and
// address, and dropped. Package githubtest has a fake GitHub for a product's tests.
package github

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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/signin"
	"github.com/more-than-code/product-kit/server/token"
)

const (
	// WebURL and APIURL are GitHub's own addresses.
	WebURL = "https://github.com"
	APIURL = "https://api.github.com"
	// Provider names GitHub in operator.Identity and account.Identity.
	Provider = "github"
	// StateTTL is how long a started sign-in may take.
	StateTTL = 10 * time.Minute

	maxData    = 256
	maxCode    = 200
	maxAnswer  = 64 << 10
	httpWait   = 10 * time.Second
	signDomain = "product-kit/signin/github|"
	emailScope = "user:email"
)

// Error is why a callback failed, for the product's own error page and log. Compare with errors.Is.
// None of them names an account.
type Error string

func (e Error) Error() string { return "github sign-in: " + string(e) }

const (
	// ErrState: no state cookie, a tampered or expired one, or a state parameter that does not match
	// it. Also what a replayed callback gets.
	ErrState Error = "state"
	// ErrDenied: the person declined, or GitHub sent no code.
	ErrDenied Error = "denied"
	// ErrExchange: GitHub refused the code, or the app: its client id or secret, its callback address,
	// or because it is suspended.
	ErrExchange Error = "exchange"
	// ErrUnavailable: GitHub could not be reached, or did not answer as it should.
	ErrUnavailable Error = "unavailable"
)

// Config is what a product sets.
type Config struct {
	// ClientID and ClientSecret are the product's GitHub OAuth app, from its configuration. The
	// secret is never logged.
	ClientID, ClientSecret string
	// RedirectURL is the callback registered with the app, such as
	// "https://app.example.com/auth/github/callback".
	RedirectURL string
	// Key signs the state cookie: a secret of at least 32 bytes from the product's configuration.
	Key []byte
	// Cookie is the state cookie's name, such as "__Host-app_github". It is set with
	// signin.SetCookie (Path=/, Secure, HttpOnly, SameSite=Lax: Lax carries it on GitHub's redirect
	// back).
	Cookie string
	// Email asks for the permission user:email, which GitHub names on its consent page, and fills in
	// Result.Email. It needs an OAuth app: the token of a GitHub App has no scopes, so there Email
	// stays "" for everybody, with no error.
	Email bool
	// WebURL and APIURL are GitHub's addresses with no slash at the end; empty means github.com's. A
	// GitHub Enterprise Server has "https://github.example.com" and
	// "https://github.example.com/api/v3". Set both or neither: the ids of two GitHubs are different
	// people.
	WebURL, APIURL string
	// HTTPClient talks to GitHub; nil means a client with a 10 second timeout.
	HTTPClient *http.Client
	// Now is the clock for the state's expiry; nil means time.Now.
	Now func() time.Time
}

// Handshake runs Start and Callback. Safe for concurrent use.
type Handshake struct {
	c     Config
	oauth *oauth2.Config
}

// New checks c and returns a Handshake. It does not contact GitHub.
func New(c Config) (*Handshake, error) {
	switch {
	case c.ClientID == "" || c.ClientSecret == "":
		return nil, errors.New("github: ClientID and ClientSecret are required")
	case len(c.Key) < 32:
		return nil, errors.New("github: Key must be at least 32 bytes")
	case c.Cookie == "":
		return nil, errors.New("github: Cookie is required")
	case !absolute(c.RedirectURL):
		return nil, errors.New("github: RedirectURL must be an absolute http(s) URL")
	case (c.WebURL == "") != (c.APIURL == ""):
		return nil, errors.New("github: set WebURL and APIURL, or neither")
	}
	if c.WebURL == "" {
		c.WebURL, c.APIURL = WebURL, APIURL
	}
	if !absolute(c.WebURL) || !absolute(c.APIURL) || strings.HasSuffix(c.WebURL, "/") || strings.HasSuffix(c.APIURL, "/") {
		return nil, errors.New("github: WebURL and APIURL must be absolute http(s) URLs with no slash at the end")
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: httpWait}
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	c.Key = append([]byte(nil), c.Key...)
	var scopes []string
	if c.Email {
		scopes = []string{emailScope}
	}
	return &Handshake{c: c, oauth: &oauth2.Config{
		Scopes:       scopes,
		ClientID:     c.ClientID,
		ClientSecret: c.ClientSecret,
		RedirectURL:  c.RedirectURL,
		Endpoint: oauth2.Endpoint{
			AuthURL:   c.WebURL + "/login/oauth/authorize",
			TokenURL:  c.WebURL + "/login/oauth/access_token",
			AuthStyle: oauth2.AuthStyleInParams,
		},
	}}, nil
}

func absolute(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http")
}

// StartOptions travel with the sign-in and come back from Callback.
type StartOptions struct {
	// Next is where to send the browser afterwards; it is passed through signin.SafeNext, so anything
	// but a path on this origin becomes "/".
	Next string
	// Data is the product's own note for the callback, at most 256 bytes. It is signed, not
	// encrypted: the browser can read it.
	Data string
}

// Start sets the state cookie on w and returns the URL at GitHub to redirect the browser to (302),
// with state and PKCE S256. GitHub asks which account to use (prompt=select_account), so a person whose
// account was refused can choose another, and offers no new GitHub account (allow_signup=false). The
// only error is a Data that is too long.
func (h *Handshake) Start(w http.ResponseWriter, o StartOptions) (redirectTo string, err error) {
	if len(o.Data) > maxData {
		return "", errors.New("github: StartOptions.Data is over 256 bytes")
	}
	st := state{
		State:    token.New(""),
		Verifier: oauth2.GenerateVerifier(),
		Next:     signin.SafeNext(o.Next),
		Data:     o.Data,
		Exp:      h.c.Now().Add(StateTTL).Unix(),
	}
	signin.SetCookie(w, h.c.Cookie, h.encode(st), StateTTL)
	return h.oauth.AuthCodeURL(st.State, oauth2.S256ChallengeOption(st.Verifier),
		oauth2.SetAuthURLParam("allow_signup", "false"),
		oauth2.SetAuthURLParam("prompt", "select_account")), nil
}

// Result is a finished handshake.
type Result struct {
	// ID is the person's GitHub account number: who they are.
	ID int64
	// Login is what the account is called today, as GitHub writes it. Show it; match nothing on it.
	Login string
	// Email is the person's primary address when GitHub has verified it, as GitHub writes it. It is ""
	// without Config.Email, and when the address is not verified or the person withheld the permission.
	// GitHub checked it once, perhaps years ago: it says how to reach the person, not who they are.
	Email string
	// Next and Data are what Start was given (Next already made safe).
	Next string
	Data string
}

// Subject is ID as text, for operator.Identity and other code that takes any provider's id.
func (r *Result) Subject() string { return strconv.FormatInt(r.ID, 10) }

// Identity is the person for account.SignInWithIdentity and AddIdentity, named and labelled by their
// login. With no Email the first signs in a person it knows, and refuses a new one
// (account.ErrIdentityUnverified). HostsMailbox stays false: GitHub runs nobody's mailbox.
func (r *Result) Identity() account.Identity {
	return account.Identity{Provider: Provider, Subject: r.Subject(), Email: r.Email, EmailVerified: r.Email != "", Name: r.Login, Label: r.Login}
}

// Callback finishes the sign-in on the redirect back from GitHub. It clears the state cookie whatever
// happens, so a replayed callback finds no state. On failure it returns one of the Errors above and
// the product redirects to its sign-in page with its own code; it has written nothing but the cleared
// cookie.
func (h *Handshake) Callback(ctx context.Context, w http.ResponseWriter, r *http.Request) (*Result, error) {
	var st state
	var ok bool
	if c, err := r.Cookie(h.c.Cookie); err == nil {
		st, ok = h.decode(c.Value)
	}
	signin.ClearCookie(w, h.c.Cookie)
	q := r.URL.Query()
	code := q.Get("code")
	switch {
	case !ok, !token.Equal([]byte(q.Get("state")), []byte(st.State)):
		return nil, ErrState
	case q.Get("error") != "" && q.Get("error") != "access_denied", len(code) > maxCode:
		return nil, ErrExchange
	case q.Get("error") != "", code == "":
		return nil, ErrDenied
	}
	tok, err := h.oauth.Exchange(context.WithValue(ctx, oauth2.HTTPClient, h.c.HTTPClient), code, oauth2.VerifierOption(st.Verifier))
	if err != nil {
		// GitHub refuses a code with 200 and an error in the body.
		var re *oauth2.RetrieveError
		if errors.As(err, &re) && re.Response != nil && re.Response.StatusCode < 500 && re.Response.StatusCode != http.StatusTooManyRequests {
			return nil, ErrExchange
		}
		return nil, ErrUnavailable
	}
	id, login, err := h.user(ctx, tok.AccessToken)
	if err != nil {
		return nil, err
	}
	email := ""
	if h.c.Email && emailGranted(tok) {
		if email, err = h.email(ctx, tok.AccessToken); err != nil {
			return nil, err
		}
	}
	return &Result{ID: id, Login: login, Email: email, Next: st.Next, Data: st.Data}, nil
}

// emailGranted reports whether the token may read addresses. A person can grant less than was asked,
// and GitHub names only the wider "user" when an app has both.
func emailGranted(t *oauth2.Token) bool {
	granted, _ := t.Extra("scope").(string)
	return slices.ContainsFunc(strings.FieldsFunc(granted, func(r rune) bool { return r == ',' || r == ' ' }),
		func(s string) bool { return s == emailScope || s == "user" })
}

// loginForm allows the underscore of GitHub's managed users ("alice_acme").
var loginForm = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$`)

func (h *Handshake) user(ctx context.Context, accessToken string) (int64, string, error) {
	var u struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	if !h.get(ctx, "/user", accessToken, &u) || u.ID <= 0 || !loginForm.MatchString(u.Login) {
		return 0, "", ErrUnavailable
	}
	return u.ID, u.Login, nil
}

// email is the verified primary address, or "" when there is none.
func (h *Handshake) email(ctx context.Context, accessToken string) (string, error) {
	var all []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if !h.get(ctx, "/user/emails?per_page=100", accessToken, &all) {
		return "", ErrUnavailable
	}
	for _, e := range all {
		if e.Primary && e.Verified {
			return e.Email, nil
		}
	}
	return "", nil
}

// get reads a JSON answer of GitHub's API into v, and reports whether it could.
func (h *Handshake) get(ctx context.Context, path, accessToken string, v any) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.c.APIURL+path, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := h.c.HTTPClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(v) == nil
}

// state is the signed round-trip cookie.
type state struct {
	State    string `json:"s"`
	Verifier string `json:"v"`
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

// decode returns the state when its signature is valid and it has not expired.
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
	if json.Unmarshal(b, &st) != nil || st.State == "" || st.Verifier == "" || h.c.Now().Unix() >= st.Exp {
		return state{}, false
	}
	return st, true
}
