// Package appletest has a fake Apple for tests of a product's Sign in with
// Apple. Import it from tests only.
package appletest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/token"
)

// The team, the key and the two clients that the fake knows.
const (
	TeamID     = "TEAM123456"
	KeyID      = "KEY1234567"
	AppID      = "com.example.app"
	ServicesID = "com.example.web"
)

// Person is an Apple account.
type Person struct {
	Subject string
	// Email is what Apple tells the product, a private relay address included.
	// Empty is an account without one, as some schools have.
	Email string
	// First and Last are sent only with a form of Approve's.
	First, Last string
}

// Apple is a fake Apple: its keys, the code exchange and the revocation, with
// the client secret checked as Apple's documentation says. A code works once.
// Close it to test an Apple that is down.
type Apple struct {
	*httptest.Server
	// PrivateKey is the team's key, for apple.Config.
	PrivateKey string
	// Now is the clock for tokens and secrets; time.Now at first.
	Now func() time.Time
	// Edit, when set, changes the claims of each ID token before it is signed.
	Edit func(claims map[string]any)

	team *ecdsa.PrivateKey
	key  *rsa.PrivateKey

	mu     sync.Mutex
	codes  map[string]approval
	grants map[string]string // refresh token -> client id
}

type approval struct {
	Person
	client, redirect, nonce string
}

// New starts a fake Apple that ends with the test.
func New(t testing.TB) *Apple {
	t.Helper()
	team, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(team)
	if err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	a := &Apple{
		PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		Now:        time.Now, team: team, key: key,
		codes: map[string]approval{}, grants: map[string]string{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/keys", a.jwks)
	mux.HandleFunc("POST /auth/token", a.token)
	mux.HandleFunc("POST /auth/revoke", a.revoke)
	a.Server = httptest.NewServer(mux)
	t.Cleanup(a.Close)
	return a
}

// Approve is a person saying yes on Apple's page: startURL is where the product
// sent the browser, and the answer is the form that the browser then posts to
// the product's callback. The name is in it, as at a first sign-in, when p has
// one.
func (a *Apple) Approve(t testing.TB, startURL string, p Person) url.Values {
	t.Helper()
	u, err := url.Parse(startURL)
	if err != nil || !strings.HasPrefix(startURL, a.URL+"/auth/authorize?") {
		t.Fatalf("appletest: not Apple's address: %q", startURL)
	}
	q := u.Query()
	if q.Get("client_id") != ServicesID || q.Get("response_type") != "code" || q.Get("response_mode") != "form_post" || q.Get("scope") != "name email" {
		t.Fatalf("appletest: Apple would refuse %s", u.RawQuery)
	}
	form := url.Values{"state": {q.Get("state")}, "code": {a.code(approval{p, ServicesID, q.Get("redirect_uri"), q.Get("nonce")})}}
	if p.First != "" || p.Last != "" {
		b, _ := json.Marshal(map[string]any{"name": map[string]string{"firstName": p.First, "lastName": p.Last}, "email": p.Email})
		form.Set("user", string(b))
	}
	return form
}

// AppCode is the authorization code that the system gives the product's iPhone
// app when p signs in there.
func (a *Apple) AppCode(p Person) string { return a.code(approval{Person: p, client: AppID}) }

// Granted says whether a refresh token is still good.
func (a *Apple) Granted(refreshToken string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.grants[refreshToken] != ""
}

func (a *Apple) code(p approval) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := token.New("")
	a.codes[c] = p
	return c
}

func (a *Apple) token(w http.ResponseWriter, r *http.Request) {
	client, ok := a.client(w, r)
	if !ok {
		return
	}
	if r.PostForm.Get("grant_type") != "authorization_code" {
		refuse(w, "unsupported_grant_type")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	code := r.PostForm.Get("code")
	p, ok := a.codes[code]
	delete(a.codes, code)
	if !ok || p.client != client || p.redirect != r.PostForm.Get("redirect_uri") {
		refuse(w, "invalid_grant")
		return
	}
	now := a.Now()
	claims := map[string]any{
		"iss": a.URL, "aud": client, "sub": p.Subject, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "nonce_supported": true,
	}
	if p.nonce != "" {
		claims["nonce"] = p.nonce
	}
	if p.Email != "" {
		claims["email"] = p.Email
		claims["email_verified"] = "true" // Apple's documentation allows the text and the boolean
	}
	if a.Edit != nil {
		a.Edit(claims)
	}
	refresh := token.New("")
	a.grants[refresh] = client
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": token.New(""), "token_type": "Bearer", "expires_in": 3600, "refresh_token": refresh, "id_token": a.sign(claims),
	})
}

func (a *Apple) revoke(w http.ResponseWriter, r *http.Request) {
	client, ok := a.client(w, r)
	if !ok {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	t := r.PostForm.Get("token")
	if owner := a.grants[t]; owner != "" && owner != client {
		refuse(w, "invalid_client")
		return
	}
	delete(a.grants, t) // Unknown is fine: Apple answers 200 for one that was invalid already.
}

// client checks the client secret: ES256 by the team's key, for this client,
// in force and for six months at most.
func (a *Apple) client(w http.ResponseWriter, r *http.Request) (string, bool) {
	_ = r.ParseForm()
	id := r.PostForm.Get("client_id")
	if (id != AppID && id != ServicesID) || !a.goodSecret(id, r.PostForm.Get("client_secret")) {
		refuse(w, "invalid_client")
		return "", false
	}
	return id, true
}

func (a *Apple) goodSecret(id, secret string) bool {
	parts := strings.Split(secret, ".")
	if len(parts) != 3 {
		return false
	}
	var raw [3][]byte
	for i, p := range parts {
		b, err := base64.RawURLEncoding.DecodeString(p)
		if err != nil {
			return false
		}
		raw[i] = b
	}
	var head struct{ Alg, Kid string }
	var c struct {
		Iss, Aud, Sub string
		Iat, Exp      int64
	}
	if json.Unmarshal(raw[0], &head) != nil || json.Unmarshal(raw[1], &c) != nil || len(raw[2]) != 64 {
		return false
	}
	now := a.Now().Unix()
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	return head.Alg == "ES256" && head.Kid == KeyID &&
		c.Iss == TeamID && c.Sub == id && c.Aud == "https://appleid.apple.com" && c.Iat <= now && c.Exp > now && c.Exp <= now+15777000 &&
		ecdsa.Verify(&a.team.PublicKey, sum[:], new(big.Int).SetBytes(raw[2][:32]), new(big.Int).SetBytes(raw[2][32:]))
}

func refuse(w http.ResponseWriter, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func (a *Apple) jwks(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "apple-1",
		"n": b64(a.key.N.Bytes()), "e": b64(big.NewInt(int64(a.key.E)).Bytes()),
	}}})
}

func (a *Apple) sign(claims map[string]any) string {
	h, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "apple-1"})
	c, _ := json.Marshal(claims)
	in := b64(h) + "." + b64(c)
	sum := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(rand.Reader, a.key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return in + "." + b64(sig)
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
