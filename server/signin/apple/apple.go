// Package apple runs Sign in with Apple for a product: the redirect handshake
// for its website, and the check of what its iPhone app sends. It also ends a
// person's Apple sign-in when they delete their account, as Apple asks.
//
// The website. Start sets a short-lived state cookie, as signin/google does,
// and returns Apple's URL. Apple answers with a form that the browser posts
// from Apple's own page, and a SameSite=Lax cookie does not travel with that
// post. So the callback route has two halves on one path:
//
//   - POST: Return reads the form, keeps it in a cookie for two minutes, and
//     sends the browser to the same address with a GET.
//   - GET: Callback, which does everything that matters. The browser sends the
//     state cookie with it, and the session's, so a signed-in person can add
//     Apple to their account.
//
// Return trusts nothing and decides nothing: a form that another site posts
// has no state that matches the browser's.
//
// The iPhone app gets an authorization code from the system and posts it to
// the product's API: App trades it at Apple for the person's identity.
//
// Apple's client secret is a token that lasts six months at most. This package
// makes a fresh one from the private key for every call, so nothing has to be
// renewed.
//
// The rules here are Apple's, read on 2026-12-25:
// https://developer.apple.com/documentation/signinwithapplerestapi,
// https://developer.apple.com/documentation/signinwithapple/verifying-a-user
// and https://developer.apple.com/documentation/technotes/tn3194-handling-account-deletions-and-revoking-tokens-for-sign-in-with-apple.
package apple

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/signin"
	"github.com/more-than-code/product-kit/server/token"
)

const (
	// Issuer is Apple's issuer, and the base of its endpoints.
	Issuer = "https://appleid.apple.com"
	// Provider is account.Identity.Provider for an identity from here.
	Provider = "apple"
	// StateTTL is how long a started sign-in may take.
	StateTTL = 10 * time.Minute

	returnTTL  = 2 * time.Minute // between Return and Callback, one redirect
	secretTTL  = 5 * time.Minute // Apple allows six months
	maxData    = 256
	maxForm    = 16 << 10
	maxReturn  = 3000 // bytes of the return cookie; browsers keep 4096
	maxCode    = 1024
	maxName    = 200
	maxAnswer  = 64 << 10
	httpWait   = 10 * time.Second
	signDomain = "product-kit/signin/apple|"
)

// Error is why a sign-in failed, for the product's own error page and audit
// log. Compare with errors.Is. None of them names an account or carries a
// token.
type Error string

func (e Error) Error() string { return "apple sign-in: " + string(e) }

const (
	// ErrState: no state cookie, a tampered or expired one, or an answer that
	// does not match it. Also what a replayed callback gets.
	ErrState Error = "state"
	// ErrDenied: Apple returned an error (the person cancelled).
	ErrDenied Error = "denied"
	// ErrUnavailable: Apple could not be reached or did not answer properly.
	// Try again later.
	ErrUnavailable Error = "unavailable"
	// ErrExchange: no code, or one that Apple refused: used, over five minutes
	// old, or another app's.
	ErrExchange Error = "exchange"
	// ErrCredentials: Apple refused the product itself, not the person: the
	// team id, key id, private key, client id or redirect address is wrong.
	ErrCredentials Error = "credentials"
	// ErrToken: no ID token, or one whose signature, issuer, audience or
	// expiry is wrong, or with no subject.
	ErrToken Error = "token"
	// ErrNonce: the ID token is not for this sign-in.
	ErrNonce Error = "nonce"
)

// Config is what a product sets. AppID is for an iPhone app; ServicesID,
// RedirectURL, Key and Cookie, all together, for a website. A product sets one
// of the two or both.
type Config struct {
	// TeamID and KeyID are the Apple developer team's 10-character id and the
	// id of its Sign in with Apple key.
	TeamID, KeyID string
	// PrivateKey is that key: the text of the .p8 file, a secret. A setting
	// that holds it on one line with "\n" for the line ends works too.
	PrivateKey string

	// AppID is the iPhone app's bundle id. Empty: App refuses.
	AppID string

	// ServicesID is the website's id at Apple. Empty: Start refuses.
	ServicesID string
	// RedirectURL is the callback registered with the Services ID, such as
	// "https://app.example.com/api/auth/callback/apple". Apple takes only
	// https and a domain name, so there is no local one.
	RedirectURL string
	// Key signs the state cookie: a secret of at least 32 bytes from the
	// product's configuration.
	Key []byte
	// Cookie is the state cookie's name, such as "__Host-app_apple", set with
	// signin.SetCookie. Return's cookie has the same name and "_return".
	Cookie string

	// Issuer is Apple's address; empty means Issuer. Tests set a fake one
	// (package appletest).
	Issuer string
	// HTTPClient talks to Apple; nil means a client with a 10 second timeout.
	HTTPClient *http.Client
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Client is Sign in with Apple for one product. It is safe for concurrent use;
// keep one, since it caches Apple's keys.
type Client struct {
	c    Config
	key  *ecdsa.PrivateKey
	keys *oidc.RemoteKeySet
}

// New checks c and returns a Client. It does not contact Apple. An error never
// carries the private key.
func New(c Config) (*Client, error) {
	key, err := parseKey(c.PrivateKey)
	if err != nil {
		return nil, err
	}
	c.PrivateKey = ""
	web := c.ServicesID != ""
	switch {
	case c.TeamID == "" || c.KeyID == "":
		return nil, errors.New("apple: TeamID and KeyID are required")
	case c.AppID == "" && !web:
		return nil, errors.New("apple: AppID or ServicesID is required")
	case !web && (c.RedirectURL != "" || c.Cookie != "" || len(c.Key) > 0):
		return nil, errors.New("apple: RedirectURL, Key and Cookie need a ServicesID")
	case web && len(c.Key) < 32:
		return nil, errors.New("apple: Key must be at least 32 bytes")
	case web && c.Cookie == "":
		return nil, errors.New("apple: Cookie is required")
	}
	if web {
		if u, err := url.Parse(c.RedirectURL); err != nil || u.Host == "" || u.Scheme != "https" || u.Fragment != "" {
			return nil, errors.New("apple: RedirectURL must be an absolute https URL with no fragment")
		}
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
	return &Client{
		c:   c,
		key: key,
		// Not a request's context: the keys outlive it.
		keys: oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), c.HTTPClient), c.Issuer+"/auth/keys"),
	}, nil
}

func parseKey(s string) (*ecdsa.PrivateKey, error) {
	bad := errors.New("apple: PrivateKey must be the text of Apple's .p8 file")
	block, _ := pem.Decode([]byte(strings.ReplaceAll(s, `\n`, "\n")))
	if block == nil {
		return nil, bad
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, bad
	}
	key, ok := k.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, bad
	}
	return key, nil
}

// StartOptions travel with the sign-in and come back from Callback.
type StartOptions struct {
	// Next is where to send the browser afterwards; it is passed through
	// signin.SafeNext, so anything but a path on this origin becomes "/".
	Next string
	// Data is the product's own note for the callback, at most 256 bytes, such
	// as "age=1" or account.AddData. It is signed, not encrypted: the browser
	// can read it.
	Data string
}

// Start sets the state cookie on w and returns the URL at Apple to redirect
// the browser to (302). It asks for the name and the address. Errors: a Client
// without a ServicesID, or a Data that is too long.
func (a *Client) Start(w http.ResponseWriter, o StartOptions) (redirectTo string, err error) {
	if a.c.ServicesID == "" {
		return "", errors.New("apple: Start needs Config.ServicesID")
	}
	if len(o.Data) > maxData {
		return "", errors.New("apple: StartOptions.Data is over 256 bytes")
	}
	st := state{
		State: token.New(""),
		Nonce: token.New(""),
		Next:  signin.SafeNext(o.Next),
		Data:  o.Data,
		Exp:   a.c.Now().Add(StateTTL).Unix(),
	}
	signin.SetCookie(w, a.c.Cookie, a.encode(st), StateTTL)
	q := url.Values{
		"client_id":     {a.c.ServicesID},
		"redirect_uri":  {a.c.RedirectURL},
		"response_type": {"code"},
		// Apple takes no other mode when the name or the address is asked for.
		"response_mode": {"form_post"},
		"scope":         {"name email"},
		"state":         {st.State},
		"nonce":         {st.Nonce},
	}
	// Apple's own examples write the space in scope as %20, not "+".
	return a.c.Issuer + "/auth/authorize?" + strings.ReplaceAll(q.Encode(), "+", "%20"), nil
}

// answer is Apple's form, in the cookie between Return and Callback.
type answer struct {
	State string `json:"s"`
	Code  string `json:"c,omitempty"`
	Error bool   `json:"e,omitempty"`
	Name  string `json:"n,omitempty"`
}

// Return answers the POST on RedirectURL: it puts the form in a cookie and
// redirects to the same address with a GET (303), which Callback answers. A
// check against posts from other sites (net/http's CrossOriginProtection, or
// the product's own) must let this one route through: the post comes from
// Apple's site. It is safe there, since Return signs nobody in and changes
// nothing but its cookie.
func (a *Client) Return(w http.ResponseWriter, r *http.Request) {
	if a.c.ServicesID == "" {
		http.NotFound(w, r)
		return
	}
	var ans answer
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if r.ParseForm() == nil {
		f := r.PostForm
		ans = answer{State: f.Get("state"), Code: f.Get("code"), Error: f.Get("error") != "", Name: formName(f.Get("user"))}
	}
	b, _ := json.Marshal(ans)
	v := base64.RawURLEncoding.EncodeToString(b)
	if len(v) > maxReturn {
		v = ""
	}
	signin.SetCookie(w, a.returnCookie(), v, returnTTL)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, a.c.RedirectURL, http.StatusSeeOther)
}

func (a *Client) returnCookie() string { return a.c.Cookie + "_return" }

// formName is the name in Apple's "user" field, which comes at the person's
// first sign-in only. It passes through the browser, so it is what the person
// typed and proves nothing.
func formName(user string) string {
	var u struct {
		Name struct {
			First string `json:"firstName"`
			Last  string `json:"lastName"`
		} `json:"name"`
	}
	if json.Unmarshal([]byte(user), &u) != nil {
		return ""
	}
	return bound(u.Name.First + " " + u.Name.Last)
}

// bound trims a name, drops control characters and cuts it to maxName bytes.
func bound(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	s = strings.TrimSpace(s)
	if len(s) > maxName {
		s = strings.ToValidUTF8(s[:maxName], "")
	}
	return s
}

// Grant is what ends a person's Apple sign-in (Revoke). The product keeps it
// with the account, the refresh token encrypted (package seal), and never logs
// it.
type Grant struct {
	// ClientID is the app or the website the person signed in to: AppID or
	// ServicesID. Apple takes the token back only from that one.
	ClientID string
	// RefreshToken is empty if Apple's answer had none. Keep the stored grant
	// then: an empty one can't be revoked.
	RefreshToken string
}

// Result is a finished sign-in.
type Result struct {
	// Identity is who Apple says the person is. Pass it to
	// account.SignInWithIdentity; check EmailVerified there, not here.
	//
	// Name is set at the person's first sign-in only. Email can be a private
	// address that Apple forwards ("Hide My Email"), and is empty for some
	// school accounts. HostsMailbox stays false: Apple checked the address
	// once, and it may be someone else's now.
	Identity account.Identity
	// Grant is this sign-in's: a newer one replaces the account's older one
	// for the same ClientID.
	Grant Grant
	// Next and Data are what Start was given (Next already made safe); empty
	// from App.
	Next string
	Data string
}

// Callback answers the GET on RedirectURL, after Return. It clears both
// cookies whatever happens, so a replayed callback finds no state. On failure
// it returns one of the Errors above and the product redirects to its sign-in
// page with its own code; it has written nothing but the cleared cookies.
func (a *Client) Callback(ctx context.Context, w http.ResponseWriter, r *http.Request) (*Result, error) {
	if a.c.ServicesID == "" {
		return nil, ErrState
	}
	var st state
	var ok bool
	if c, err := r.Cookie(a.c.Cookie); err == nil {
		st, ok = a.decode(c.Value)
	}
	var ans answer
	if c, err := r.Cookie(a.returnCookie()); err == nil {
		if b, err := base64.RawURLEncoding.DecodeString(c.Value); err == nil {
			_ = json.Unmarshal(b, &ans)
		}
	}
	signin.ClearCookie(w, a.c.Cookie)
	signin.ClearCookie(w, a.returnCookie())
	switch {
	case !ok || !token.Equal([]byte(ans.State), []byte(st.State)):
		return nil, ErrState
	case ans.Error:
		return nil, ErrDenied
	}
	res, nonce, err := a.exchange(ctx, a.c.ServicesID, ans.Code, a.c.RedirectURL)
	if err != nil {
		return nil, err
	}
	if !token.Equal([]byte(nonce), []byte(st.Nonce)) {
		return nil, ErrNonce
	}
	res.Identity.Name = bound(ans.Name)
	res.Next, res.Data = st.Next, st.Data
	return res, nil
}

// App signs in a person from the product's iPhone app. code is the
// authorizationCode of the credential that the system gave the app, and name
// the full name in it, which is there at the first sign-in only ("" after).
//
// The identity comes from Apple's answer to the code, not from the app, so the
// app need not send its identity token. A code works once and for five
// minutes, which is why there is no nonce to check. Rate limit the route per
// address: each call asks Apple.
//
// Errors: ErrExchange, ErrCredentials, ErrToken, ErrUnavailable, or that the
// Client has no AppID.
func (a *Client) App(ctx context.Context, code, name string) (*Result, error) {
	if a.c.AppID == "" {
		return nil, errors.New("apple: App needs Config.AppID")
	}
	res, _, err := a.exchange(ctx, a.c.AppID, code, "")
	if err != nil {
		return nil, err
	}
	res.Identity.Name = bound(name)
	return res, nil
}

// exchange trades a code at Apple and checks the ID token it gets.
func (a *Client) exchange(ctx context.Context, clientID, code, redirect string) (res *Result, nonce string, err error) {
	if code == "" || len(code) > maxCode {
		return nil, "", ErrExchange
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}}
	if redirect != "" {
		form.Set("redirect_uri", redirect)
	}
	var tok struct {
		IDToken      string `json:"id_token"`
		RefreshToken string `json:"refresh_token"`
	}
	refusal, err := a.post(ctx, "/auth/token", clientID, form, &tok)
	switch {
	case err != nil:
		return nil, "", err
	case refusal == "invalid_grant":
		return nil, "", ErrExchange
	case refusal != "":
		return nil, "", ErrCredentials
	case tok.IDToken == "":
		return nil, "", ErrToken
	}
	keys := &callKeys{remote: a.keys}
	idt, err := oidc.NewVerifier(a.c.Issuer, keys, &oidc.Config{ClientID: clientID, Now: a.c.Now}).Verify(ctx, tok.IDToken)
	if keys.unread {
		return nil, "", ErrUnavailable
	}
	if err != nil || idt.Subject == "" {
		return nil, "", ErrToken
	}
	var cl struct {
		Email         string   `json:"email"`
		EmailVerified flexBool `json:"email_verified"`
	}
	if idt.Claims(&cl) != nil {
		return nil, "", ErrToken
	}
	return &Result{
		Identity: account.Identity{
			Provider:      Provider,
			Subject:       idt.Subject,
			Email:         cl.Email,
			EmailVerified: bool(cl.EmailVerified) && cl.Email != "",
			Label:         cl.Email,
		},
		Grant: Grant{ClientID: clientID, RefreshToken: tok.RefreshToken},
	}, idt.Nonce, nil
}

// Revoke ends a person's sign-in with Apple. A product with an iPhone app must
// do so when the person deletes their account, and it should when they remove
// Apple from it. A grant that Apple no longer knows counts as ended. Delete the
// account whatever the answer: Apple asks for that too.
//
// Errors: ErrUnavailable (try again later), or ErrCredentials when Apple
// refused, an empty grant or one of another client included.
func (a *Client) Revoke(ctx context.Context, g Grant) error {
	if g.RefreshToken == "" || g.ClientID == "" {
		return ErrCredentials
	}
	refusal, err := a.post(ctx, "/auth/revoke", g.ClientID, url.Values{
		"token": {g.RefreshToken}, "token_type_hint": {"refresh_token"},
	}, nil)
	if err != nil {
		return err
	}
	if refusal != "" {
		return ErrCredentials
	}
	return nil
}

// post sends a form to Apple as clientID and reads the answer into out. refusal
// is Apple's error code on a 400. The error is ErrUnavailable for anything that
// is neither.
func (a *Client) post(ctx context.Context, path, clientID string, form url.Values, out any) (refusal string, err error) {
	secret, err := a.secret(clientID)
	if err != nil {
		return "", ErrUnavailable
	}
	form.Set("client_id", clientID)
	form.Set("client_secret", secret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.c.Issuer+path, strings.NewReader(form.Encode()))
	if err != nil {
		return "", ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := a.c.HTTPClient.Do(req)
	if err != nil {
		return "", ErrUnavailable
	}
	defer res.Body.Close()
	body := json.NewDecoder(io.LimitReader(res.Body, maxAnswer))
	switch res.StatusCode {
	case http.StatusOK:
		if out != nil && body.Decode(out) != nil {
			return "", ErrUnavailable
		}
		return "", nil
	case http.StatusBadRequest:
		var e struct {
			Error string `json:"error"`
		}
		if body.Decode(&e) != nil || e.Error == "" {
			return "", ErrUnavailable
		}
		return e.Error, nil
	}
	return "", ErrUnavailable
}

// secret makes Apple's client secret: an ES256 token signed with the team's
// key (https://developer.apple.com/documentation/accountorganizationaldatasharing/creating-a-client-secret).
func (a *Client) secret(clientID string) (string, error) {
	now := a.c.Now()
	head, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": a.c.KeyID})
	claims, _ := json.Marshal(map[string]any{
		"iss": a.c.TeamID, "iat": now.Unix(), "exp": now.Add(secretTTL).Unix(), "aud": Issuer, "sub": clientID,
	})
	in := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(claims)
	sum := sha256.Sum256([]byte(in))
	r, s, err := ecdsa.Sign(rand.Reader, a.key, sum[:])
	if err != nil {
		return "", err
	}
	// JWS wants the two numbers side by side, 32 bytes each, not ASN.1.
	var sig [64]byte
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return in + "." + base64.RawURLEncoding.EncodeToString(sig[:]), nil
}

// flexBool reads a claim that Apple sends as true or as "true".
type flexBool bool

func (b *flexBool) UnmarshalJSON(raw []byte) error {
	*b = string(raw) == "true" || string(raw) == `"true"`
	return nil
}

// callKeys is the key set for one check. It notes when the keys could not be
// read, which oidc's Verify reports like a bad signature.
type callKeys struct {
	remote *oidc.RemoteKeySet
	unread bool
}

func (k *callKeys) VerifySignature(ctx context.Context, jwt string) ([]byte, error) {
	payload, err := k.remote.VerifySignature(ctx, jwt)
	// RemoteKeySet wraps the cause when it could not fetch the keys; a
	// signature that no key matches is a bare error.
	k.unread = errors.Unwrap(err) != nil
	return payload, err
}

// state is the signed round-trip cookie.
type state struct {
	State string `json:"s"`
	Nonce string `json:"n"`
	Next  string `json:"x"`
	Data  string `json:"d,omitempty"`
	Exp   int64  `json:"e"`
}

func (a *Client) sign(payload string) string {
	m := hmac.New(sha256.New, a.c.Key)
	m.Write([]byte(signDomain + a.c.Cookie + "|" + payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *Client) encode(st state) string {
	b, _ := json.Marshal(st)
	p := base64.RawURLEncoding.EncodeToString(b)
	return p + "." + a.sign(p)
}

// decode returns the state when its signature is valid and it has not expired.
func (a *Client) decode(v string) (state, bool) {
	p, sig, ok := strings.Cut(v, ".")
	if !ok || len(v) > 4096 || !hmac.Equal([]byte(sig), []byte(a.sign(p))) {
		return state{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil {
		return state{}, false
	}
	var st state
	if json.Unmarshal(b, &st) != nil || st.State == "" || st.Nonce == "" || a.c.Now().Unix() >= st.Exp {
		return state{}, false
	}
	return st, true
}
