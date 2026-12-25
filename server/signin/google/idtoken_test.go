package google_test

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/account/accounttest"
	"github.com/more-than-code/product-kit/server/session/sessiontest"
	"github.com/more-than-code/product-kit/server/signin/google"
)

const (
	iosClient     = "ios-client-id"
	androidClient = "android-client-id"
)

var otherKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
})

// appIssuer is an OpenID provider as a product's server sees it when its app
// posts an ID token: discovery and keys only. The keys can rotate, and either
// document can fail.
type appIssuer struct {
	t   *testing.T
	srv *httptest.Server
	now time.Time

	mu                  sync.Mutex
	keys                map[string]*rsa.PrivateKey // published, by kid
	discoveryDown       bool
	keysDown            bool
	noKeysURL           bool
	discoveries, keyGet int
}

func newAppIssuer(t *testing.T) *appIssuer {
	f := &appIssuer{t: t, now: time.Now().Truncate(time.Second), keys: map[string]*rsa.PrivateKey{"k1": testKey()}}
	mux := http.NewServeMux()
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.discoveries++
		if f.discoveryDown {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		doc := map[string]any{"issuer": f.srv.URL, "authorization_endpoint": f.srv.URL + "/authorize", "token_endpoint": f.srv.URL + "/token"}
		if !f.noKeysURL {
			doc["jwks_uri"] = f.srv.URL + "/jwks"
		}
		_ = json.NewEncoder(w).Encode(doc)
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.keyGet++
		if f.keysDown {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		set := []map[string]string{}
		for kid, k := range f.keys {
			set = append(set, map[string]string{"kty": "RSA", "alg": "RS256", "use": "sig", "kid": kid,
				"n": b64(k.N.Bytes()), "e": b64(big.NewInt(int64(k.E)).Bytes())})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": set})
	})
	return f
}

// set changes the issuer under its lock.
func (f *appIssuer) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// claims are what Google's SDK returns to the iPhone app: made out to the web
// client, requested by the app's own client.
func (f *appIssuer) claims() map[string]any {
	return map[string]any{
		"iss": f.srv.URL, "aud": clientID, "azp": iosClient, "sub": "google-sub-1",
		"iat": f.now.Unix(), "exp": f.now.Add(time.Hour).Unix(),
		"email": "Ada@Example.com", "email_verified": true,
		"name": "Ada L.", "picture": "https://lh3.example.test/a/photo.png",
	}
}

func signingInput(alg, kid string, claims map[string]any) string {
	h, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT", "kid": kid})
	c, _ := json.Marshal(claims)
	return b64(h) + "." + b64(c)
}

func signRS256(key *rsa.PrivateKey, kid string, claims map[string]any) string {
	in := signingInput("RS256", kid, claims)
	sum := sha256.Sum256([]byte(in))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return in + "." + b64(sig)
}

// token signs the app's claims, edited by mut.
func (f *appIssuer) token(mut func(map[string]any)) string {
	c := f.claims()
	if mut != nil {
		mut(c)
	}
	return signRS256(testKey(), "k1", c)
}

func (f *appIssuer) verifier() *google.Verifier {
	f.t.Helper()
	return f.verifierWith(nil)
}

// inMemoryVerifier reaches the issuer without the network, which
// synctest.Wait cannot wait for. A test that changes the issuer's keys runs
// in a synctest bubble and calls synctest.Wait after a Verify that read them:
// go-oidc hands out a fetch's result just before it ends the fetch, and a
// Verify in between would get that same, older result.
func (f *appIssuer) inMemoryVerifier() *google.Verifier {
	f.t.Helper()
	return f.verifierWith(&http.Client{Transport: handlerTransport{f.srv.Config.Handler}})
}

// handlerTransport answers requests from a handler, in the caller's goroutine.
type handlerTransport struct{ h http.Handler }

func (tr handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	rec := httptest.NewRecorder()
	tr.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

func (f *appIssuer) verifierWith(client *http.Client) *google.Verifier {
	f.t.Helper()
	v, err := google.NewVerifier(google.VerifierConfig{
		ClientID: clientID, AppClientIDs: []string{iosClient, androidClient},
		Issuer: f.srv.URL, HTTPClient: client, Now: func() time.Time { return f.now },
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}

func wantRefused(t *testing.T, v *google.Verifier, raw string, want error) {
	t.Helper()
	id, err := v.Verify(ctx, raw)
	if !errors.Is(err, want) || id != (account.Identity{}) {
		t.Fatalf("Verify = %+v, %v; want %v", id, err, want)
	}
	if raw != "" && strings.Contains(err.Error(), raw) {
		t.Error("the error carries the token")
	}
}

func TestNewVerifierChecksConfig(t *testing.T) {
	good := google.VerifierConfig{ClientID: clientID, AppClientIDs: []string{iosClient, androidClient}}
	if _, err := google.NewVerifier(good); err != nil {
		t.Fatalf("NewVerifier: %v", err)
	}
	for name, mut := range map[string]func(*google.VerifierConfig){
		"no client id":              func(c *google.VerifierConfig) { c.ClientID = "" },
		"no app client ids":         func(c *google.VerifierConfig) { c.AppClientIDs = nil },
		"an empty app client id":    func(c *google.VerifierConfig) { c.AppClientIDs = []string{iosClient, ""} },
		"a space around one":        func(c *google.VerifierConfig) { c.AppClientIDs = []string{iosClient, " " + androidClient} },
		"the web client as an app":  func(c *google.VerifierConfig) { c.AppClientIDs = []string{iosClient, clientID} },
		"only an empty app id list": func(c *google.VerifierConfig) { c.AppClientIDs = []string{} },
	} {
		c := good
		mut(&c)
		if _, err := google.NewVerifier(c); err == nil {
			t.Errorf("%s: NewVerifier succeeded", name)
		}
	}
}

func TestVerifyAppToken(t *testing.T) {
	f := newAppIssuer(t)
	v := f.verifier()
	want := account.Identity{
		Provider: "google", Subject: "google-sub-1", Email: "Ada@Example.com", EmailVerified: true,
		Label: "Ada@Example.com", Name: "Ada L.", Picture: "https://lh3.example.test/a/photo.png",
	}
	for _, app := range []string{iosClient, androidClient} {
		id, err := v.Verify(ctx, f.token(func(c map[string]any) { c["azp"] = app }))
		if err != nil || id != want {
			t.Errorf("%s: Verify = %+v, %v", app, id, err)
		}
	}
	// The plugin's own nonce, which the server never sees, changes nothing.
	if _, err := v.Verify(ctx, f.token(func(c map[string]any) { c["nonce"] = "set-by-the-app" })); err != nil {
		t.Errorf("a token with a nonce: %v", err)
	}
	if f.discoveries != 1 || f.keyGet != 1 {
		t.Errorf("read discovery %d times and the keys %d times; want each once", f.discoveries, f.keyGet)
	}
}

func TestVerifyRefusals(t *testing.T) {
	f := newAppIssuer(t)
	v := f.verifier()
	edit := func(key string, value any) string {
		return f.token(func(c map[string]any) { c[key] = value })
	}
	drop := func(key string) string {
		return f.token(func(c map[string]any) { delete(c, key) })
	}
	good := f.token(nil)
	parts := strings.Split(good, ".")
	forged := f.claims()
	forged["sub"] = "someone-else"
	hs := signingInput("HS256", "k1", f.claims())
	mac := hmac.New(sha256.New, testKey().N.Bytes())
	mac.Write([]byte(hs))

	for name, raw := range map[string]string{
		"signed by another key":           signRS256(otherKey(), "k1", f.claims()),
		"signed by an unpublished key":    signRS256(otherKey(), "k9", f.claims()),
		"claims changed after signing":    signingInput("RS256", "k1", forged) + "." + parts[2],
		"no signature":                    parts[0] + "." + parts[1] + ".",
		"alg none":                        signingInput("none", "k1", f.claims()) + ".",
		"HMAC with the public key":        hs + "." + b64(mac.Sum(nil)),
		"another issuer":                  edit("iss", "https://evil.example"),
		"no issuer":                       drop("iss"),
		"another product's audience":      edit("aud", "another-client"),
		"an app client as the audience":   edit("aud", iosClient),
		"no audience":                     drop("aud"),
		"expired":                         edit("exp", f.now.Add(-time.Second).Unix()),
		"no expiry":                       drop("exp"),
		"another app as authorized party": edit("azp", "another-app"),
		"the web client as authorized":    edit("azp", clientID),
		"no authorized party":             drop("azp"),
		"an empty authorized party":       edit("azp", ""),
		"authorized party of odd type":    edit("azp", []string{iosClient}),
		"no subject":                      drop("sub"),
		"empty":                           "",
		"not a token":                     "not-a-token",
		"over the size limit":             edit("name", strings.Repeat("a", 8192)),
	} {
		t.Run(name, func(t *testing.T) { wantRefused(t, v, raw, google.ErrToken) })
	}
	if _, err := v.Verify(ctx, good); err != nil {
		t.Errorf("the unedited token is refused too: %v", err)
	}
}

func TestVerifyExpiresWithTheClock(t *testing.T) {
	f := newAppIssuer(t)
	v := f.verifier()
	raw := f.token(nil)
	if _, err := v.Verify(ctx, raw); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Hour + time.Second)
	wantRefused(t, v, raw, google.ErrToken)
}

func TestVerifyFollowsKeyRotation(t *testing.T) {
	f := newAppIssuer(t)
	v := f.inMemoryVerifier()
	synctest.Test(t, func(t *testing.T) {
		old := f.token(nil)
		if _, err := v.Verify(ctx, old); err != nil {
			t.Fatal(err)
		}
		next := signRS256(otherKey(), "k2", f.claims())
		wantRefused(t, v, next, google.ErrToken) // not published yet

		synctest.Wait()
		f.set(func() { f.keys = map[string]*rsa.PrivateKey{"k2": otherKey()} })
		if _, err := v.Verify(ctx, next); err != nil {
			t.Fatalf("a token signed by the new key: %v", err)
		}
		synctest.Wait()
		wantRefused(t, v, old, google.ErrToken) // its key was withdrawn
	})
}

func TestVerifyUnavailable(t *testing.T) {
	t.Run("discovery down, then back", func(t *testing.T) {
		f := newAppIssuer(t)
		v := f.verifier()
		f.set(func() { f.discoveryDown = true })
		wantRefused(t, v, f.token(nil), google.ErrUnavailable)
		f.set(func() { f.discoveryDown = false })
		if _, err := v.Verify(ctx, f.token(nil)); err != nil {
			t.Errorf("after Google is back: %v", err)
		}
	})
	t.Run("keys down, then back", func(t *testing.T) {
		f := newAppIssuer(t)
		v := f.inMemoryVerifier()
		synctest.Test(t, func(t *testing.T) {
			f.set(func() { f.keysDown = true })
			wantRefused(t, v, f.token(nil), google.ErrUnavailable)
			synctest.Wait()
			f.set(func() { f.keysDown = false })
			if _, err := v.Verify(ctx, f.token(nil)); err != nil {
				t.Errorf("after Google is back: %v", err)
			}
			synctest.Wait()
			// Known keys keep working while Google's key document is down; a
			// token naming a key not seen yet can't be judged.
			f.set(func() { f.keysDown = true })
			if _, err := v.Verify(ctx, f.token(nil)); err != nil {
				t.Errorf("a known key while the document is down: %v", err)
			}
			wantRefused(t, v, signRS256(otherKey(), "k2", f.claims()), google.ErrUnavailable)
		})
	})
	t.Run("no keys address in the discovery document", func(t *testing.T) {
		f := newAppIssuer(t)
		f.noKeysURL = true
		wantRefused(t, f.verifier(), f.token(nil), google.ErrUnavailable)
	})
	t.Run("the first request is cancelled", func(t *testing.T) {
		f := newAppIssuer(t)
		v := f.inMemoryVerifier()
		synctest.Test(t, func(t *testing.T) {
			gone, cancel := context.WithCancel(ctx)
			cancel()
			if _, err := v.Verify(gone, f.token(nil)); !errors.Is(err, google.ErrUnavailable) {
				t.Fatalf("Verify = %v", err)
			}
			// A request that ends must not end the kept keys with it.
			first, cancel := context.WithCancel(ctx)
			if _, err := v.Verify(first, f.token(nil)); err != nil {
				t.Fatal(err)
			}
			cancel()
			synctest.Wait()
			f.set(func() { f.keys["k2"] = otherKey() })
			if _, err := v.Verify(ctx, signRS256(otherKey(), "k2", f.claims())); err != nil {
				t.Errorf("after the first request ended: %v", err)
			}
		})
	})
}

func TestVerifyConcurrently(t *testing.T) {
	f := newAppIssuer(t)
	v := f.verifier()
	good, bad := f.token(nil), f.token(func(c map[string]any) { c["azp"] = "another-app" })
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			if _, err := v.Verify(ctx, good); err != nil {
				t.Errorf("good: %v", err)
			}
			if _, err := v.Verify(ctx, bad); !errors.Is(err, google.ErrToken) {
				t.Errorf("bad: %v", err)
			}
		})
	}
	wg.Wait()
}

// The app list is copied: a caller that edits its slice changes nothing.
func TestVerifierKeepsItsAppList(t *testing.T) {
	f := newAppIssuer(t)
	apps := []string{iosClient}
	v, err := google.NewVerifier(google.VerifierConfig{ClientID: clientID, AppClientIDs: apps, Issuer: f.srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	apps[0] = "another-app"
	if _, err := v.Verify(ctx, f.token(nil)); err != nil {
		t.Errorf("Verify = %v", err)
	}
}

// The identity takes account's rules as Callback's does: an address Google
// has not verified creates nothing, and the same person on the web and in
// the app is one account.
func TestAppIdentityFeedsAccount(t *testing.T) {
	f := newAppIssuer(t)
	v := f.verifier()
	store := accounttest.NewMemStore(sessiontest.NewMemStore())
	limiter, err := account.NewLimiter(store, []byte("0123456789abcdef"), nil)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := account.New(account.Config{Store: store, Limiter: limiter, LinkPrefix: "tst_"})
	if err != nil {
		t.Fatal(err)
	}

	id, err := v.Verify(ctx, f.token(func(c map[string]any) { c["email_verified"] = false }))
	if err != nil || id.EmailVerified {
		t.Fatalf("Verify = %+v, %v", id, err)
	}
	if _, err := svc.SignInWithIdentity(ctx, id, true); !errors.Is(err, account.ErrIdentityUnverified) {
		t.Fatalf("an unverified address: %v", err)
	}

	e := setup(t)
	web, err := e.callback(e.start(google.StartOptions{}))
	if err != nil {
		t.Fatal(err)
	}
	app, err := v.Verify(ctx, f.token(nil))
	if err != nil {
		t.Fatal(err)
	}
	if app != web.Identity {
		t.Fatalf("app %+v, web %+v", app, web.Identity)
	}
	var users []string
	for _, id := range []account.Identity{web.Identity, app} {
		in, err := svc.SignInWithIdentity(ctx, id, true)
		if err != nil {
			t.Fatal(err)
		}
		users = append(users, in.UserID)
	}
	if len(slices.Compact(users)) != 1 {
		t.Errorf("web and app signed in to %v", users)
	}
}
