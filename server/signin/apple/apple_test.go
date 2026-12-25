package apple_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/account"
	"github.com/more-than-code/product-kit/server/signin/apple"
	"github.com/more-than-code/product-kit/server/signin/apple/appletest"
)

const (
	cookieName = "__Host-test_apple"
	callback   = "https://app.example.test/api/auth/callback/apple"
)

var (
	ctx = context.Background()
	ada = appletest.Person{Subject: "001.ada", Email: "ada@example.com", First: "Ada", Last: "Lovelace"}
)

func config(a *appletest.Apple) apple.Config {
	return apple.Config{
		TeamID: appletest.TeamID, KeyID: appletest.KeyID, PrivateKey: a.PrivateKey,
		AppID: appletest.AppID, ServicesID: appletest.ServicesID, RedirectURL: callback,
		Key: []byte(strings.Repeat("k", 32)), Cookie: cookieName, Issuer: a.URL,
	}
}

func setup(t *testing.T, change func(*apple.Config)) (*appletest.Apple, *apple.Client) {
	t.Helper()
	fake := appletest.New(t)
	c := config(fake)
	if change != nil {
		change(&c)
	}
	client, err := apple.New(c)
	if err != nil {
		t.Fatal(err)
	}
	return fake, client
}

// browser keeps the product's cookies, and sends them as a browser does:
// SameSite=Lax ones stay home on a post from Apple's site.
type browser map[string]*http.Cookie

func (b browser) keep(t *testing.T, res *http.Response) {
	t.Helper()
	for _, c := range res.Cookies() {
		if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" {
			t.Errorf("cookie %s = %+v", c.Name, c)
		}
		if c.MaxAge < 0 {
			delete(b, c.Name)
		} else {
			b[c.Name] = c
		}
	}
}

func (b browser) start(t *testing.T, a *apple.Client, o apple.StartOptions) string {
	t.Helper()
	w := httptest.NewRecorder()
	to, err := a.Start(w, o)
	if err != nil {
		t.Fatal(err)
	}
	b.keep(t, w.Result())
	return to
}

// post is Apple's form arriving, with no cookies.
func (b browser) post(t *testing.T, a *apple.Client, form url.Values) {
	t.Helper()
	r := httptest.NewRequest("POST", callback, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.Return(w, r)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != callback {
		t.Fatalf("Return = %d to %q", w.Code, w.Header().Get("Location"))
	}
	b.keep(t, w.Result())
}

func (b browser) get(t *testing.T, a *apple.Client) (*apple.Result, error) {
	t.Helper()
	r := httptest.NewRequest("GET", callback, nil)
	for _, c := range b {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	res, err := a.Callback(ctx, w, r)
	b.keep(t, w.Result())
	if len(b) != 0 {
		t.Errorf("cookies after the callback: %v", b)
	}
	return res, err
}

func TestWebSignIn(t *testing.T) {
	fake, a := setup(t, nil)
	b := browser{}
	to := b.start(t, a, apple.StartOptions{Next: "/words?x=1", Data: "age=1"})
	if strings.Contains(to, "+") {
		t.Errorf("a space as + in %s", to)
	}
	b.post(t, a, fake.Approve(t, to, ada))
	res, err := b.get(t, a)
	if err != nil {
		t.Fatal(err)
	}
	want := account.Identity{Provider: "apple", Subject: "001.ada", Email: "ada@example.com", EmailVerified: true, Label: "ada@example.com", Name: "Ada Lovelace"}
	if res.Identity != want || res.Next != "/words?x=1" || res.Data != "age=1" {
		t.Errorf("Result = %+v", res)
	}
	if res.Grant.ClientID != appletest.ServicesID || !fake.Granted(res.Grant.RefreshToken) {
		t.Errorf("Grant = %+v", res.Grant)
	}

	// A later sign-in brings no name.
	b.post(t, a, fake.Approve(t, b.start(t, a, apple.StartOptions{Next: "https://evil.example"}), appletest.Person{Subject: "001.ada", Email: "ada@example.com"}))
	if res, err = b.get(t, a); err != nil || res.Identity.Name != "" || res.Next != "/" {
		t.Errorf("a later sign-in = %+v, %v", res, err)
	}
}

func TestCallbackRefusals(t *testing.T) {
	fake, a := setup(t, nil)
	other := func(claim string, v any) func(map[string]any) { return func(c map[string]any) { c[claim] = v } }
	cases := map[string]struct {
		form func(url.Values)
		edit func(map[string]any)
		jar  func(browser)
		want error
	}{
		"cancelled":              {form: func(f url.Values) { f.Del("code"); f.Set("error", "user_cancelled_authorize") }, want: apple.ErrDenied},
		"another state":          {form: func(f url.Values) { f.Set("state", "x") }, want: apple.ErrState},
		"an error with no state": {form: func(f url.Values) { f.Del("state"); f.Set("error", "x") }, want: apple.ErrState},
		"no state cookie":        {jar: func(b browser) { delete(b, cookieName) }, want: apple.ErrState},
		"a changed state cookie": {jar: func(b browser) {
			p, sig, _ := strings.Cut(b[cookieName].Value, ".")
			raw, _ := base64.RawURLEncoding.DecodeString(p)
			p = base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(raw), `"x":"/"`, `"x":"/evil"`, 1)))
			b[cookieName].Value = p + "." + sig
		}, want: apple.ErrState},
		"no form cookie":         {jar: func(b browser) { delete(b, cookieName+"_return") }, want: apple.ErrState},
		"a broken form cookie":   {jar: func(b browser) { b[cookieName+"_return"].Value = "%" }, want: apple.ErrState},
		"a form that is too big": {form: func(f url.Values) { f.Set("pad", strings.Repeat("x", 20<<10)) }, want: apple.ErrState},
		"a code that is too big": {form: func(f url.Values) { f.Set("code", strings.Repeat("x", 4000)) }, want: apple.ErrState},
		"no code":                {form: func(f url.Values) { f.Del("code") }, want: apple.ErrExchange},
		"an unknown code":        {form: func(f url.Values) { f.Set("code", "x") }, want: apple.ErrExchange},
		"the app's code":         {form: func(f url.Values) { f.Set("code", fake.AppCode(ada)) }, want: apple.ErrExchange},
		"another nonce":          {edit: other("nonce", "x"), want: apple.ErrNonce},
		"no nonce":               {edit: func(c map[string]any) { delete(c, "nonce") }, want: apple.ErrNonce},
		"another audience":       {edit: other("aud", "com.example.other"), want: apple.ErrToken},
		"another issuer":         {edit: other("iss", "https://evil.example"), want: apple.ErrToken},
		"an expired token":       {edit: other("exp", time.Now().Add(-time.Minute).Unix()), want: apple.ErrToken},
		"no subject":             {edit: other("sub", ""), want: apple.ErrToken},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			fake.Edit = c.edit
			b := browser{}
			form := fake.Approve(t, b.start(t, a, apple.StartOptions{}), ada)
			if c.form != nil {
				c.form(form)
			}
			b.post(t, a, form)
			if c.jar != nil {
				c.jar(b)
			}
			if res, err := b.get(t, a); err != c.want || res != nil {
				t.Errorf("Callback = %+v, %v, want %v", res, err, c.want)
			}
		})
	}
}

// An answer in the address is not Apple's form.
func TestReturnReadsTheBodyOnly(t *testing.T) {
	fake, a := setup(t, nil)
	b := browser{}
	form := fake.Approve(t, b.start(t, a, apple.StartOptions{}), ada)
	r := httptest.NewRequest("POST", callback+"?"+form.Encode(), nil)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.Return(w, r)
	b.keep(t, w.Result())
	if _, err := b.get(t, a); !errors.Is(err, apple.ErrState) {
		t.Errorf("an answer in the address = %v", err)
	}
}

func TestStateExpires(t *testing.T) {
	now := time.Now()
	fake, a := setup(t, func(c *apple.Config) { c.Now = func() time.Time { return now } })
	b := browser{}
	form := fake.Approve(t, b.start(t, a, apple.StartOptions{}), ada)
	now = now.Add(apple.StateTTL)
	b.post(t, a, form)
	if _, err := b.get(t, a); err != apple.ErrState {
		t.Errorf("after StateTTL: %v", err)
	}
}

// The name passes through the browser, so it can be anything.
func TestNameIsBounded(t *testing.T) {
	fake, a := setup(t, nil)
	for user, want := range map[string]string{
		`{"name":{"firstName":" Ada\u0000\n","lastName":""}}`:                      "Ada",
		`{"name":{"firstName":"` + strings.Repeat("é", 150) + `","lastName":"x"}}`: strings.Repeat("é", 100),
		`{"name":"Ada"}`: "",
		`nonsense`:       "",
	} {
		b := browser{}
		form := fake.Approve(t, b.start(t, a, apple.StartOptions{}), ada)
		form.Set("user", user)
		b.post(t, a, form)
		if res, err := b.get(t, a); err != nil || res.Identity.Name != want {
			t.Errorf("%.40s: %+v, %v", user, res, err)
		}
	}
}

func TestApp(t *testing.T) {
	fake, a := setup(t, nil)
	code := fake.AppCode(appletest.Person{Subject: "001.ada", Email: "x1@privaterelay.appleid.com"})
	res, err := a.App(ctx, code, " Ada Lovelace ")
	if err != nil {
		t.Fatal(err)
	}
	if res.Identity.Subject != "001.ada" || !res.Identity.EmailVerified || res.Identity.HostsMailbox || res.Identity.Name != "Ada Lovelace" {
		t.Errorf("Identity = %+v", res.Identity)
	}
	if res.Grant.ClientID != appletest.AppID || !fake.Granted(res.Grant.RefreshToken) {
		t.Errorf("Grant = %+v", res.Grant)
	}
	web := fake.Approve(t, browser{}.start(t, a, apple.StartOptions{}), ada).Get("code")
	for name, c := range map[string]string{"used": code, "none": "", "too long": strings.Repeat("x", 2000), "the website's": web} {
		if _, err := a.App(ctx, c, ""); err != apple.ErrExchange {
			t.Errorf("a code, %s: %v", name, err)
		}
	}
}

func TestEmailClaims(t *testing.T) {
	fake, a := setup(t, nil)
	for name, c := range map[string]struct {
		email    string
		verified any
		want     bool
	}{
		"the text true":  {"a@example.com", "true", true},
		"true":           {"a@example.com", true, true},
		"the text false": {"a@example.com", "false", false},
		"false":          {"a@example.com", false, false},
		"left out":       {"a@example.com", nil, false},
		"no address":     {"", true, false},
	} {
		fake.Edit = func(cl map[string]any) { cl["email"], cl["email_verified"] = c.email, c.verified }
		res, err := a.App(ctx, fake.AppCode(ada), "")
		if err != nil || res.Identity.EmailVerified != c.want || res.Identity.Email != c.email {
			t.Errorf("%s: %+v, %v", name, res, err)
		}
	}
}

func TestRevoke(t *testing.T) {
	fake, a := setup(t, nil)
	res, err := a.App(ctx, fake.AppCode(ada), "")
	if err != nil {
		t.Fatal(err)
	}
	// Another client's id: Apple would refuse it.
	if err := a.Revoke(ctx, apple.Grant{ClientID: appletest.ServicesID, RefreshToken: res.Grant.RefreshToken}); err != apple.ErrCredentials {
		t.Errorf("as the website: %v", err)
	}
	for _, g := range []apple.Grant{{}, {ClientID: appletest.AppID}, {RefreshToken: "x"}, {ClientID: "com.other", RefreshToken: "x"}} {
		if err := a.Revoke(ctx, g); err != apple.ErrCredentials {
			t.Errorf("Revoke(%+v) = %v", g, err)
		}
	}
	if !fake.Granted(res.Grant.RefreshToken) {
		t.Fatal("a refused revocation ended the grant")
	}
	for range 2 { // The second finds it gone, which is fine.
		if err := a.Revoke(ctx, res.Grant); err != nil || fake.Granted(res.Grant.RefreshToken) {
			t.Errorf("Revoke = %v", err)
		}
	}
}

func TestWrongCredentials(t *testing.T) {
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(other)
	for name, change := range map[string]func(*apple.Config){
		"team":   func(c *apple.Config) { c.TeamID = "OTHER" },
		"key id": func(c *apple.Config) { c.KeyID = "OTHER" },
		"key": func(c *apple.Config) {
			c.PrivateKey = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
		},
		"app": func(c *apple.Config) { c.AppID = "com.other" },
	} {
		fake, a := setup(t, change)
		if _, err := a.App(ctx, fake.AppCode(ada), ""); err != apple.ErrCredentials {
			t.Errorf("another %s: %v", name, err)
		}
	}
}

func TestAppleIsDown(t *testing.T) {
	fake, a := setup(t, nil)
	code := fake.AppCode(ada)
	fake.Close()
	if _, err := a.App(ctx, code, ""); err != apple.ErrUnavailable {
		t.Errorf("App: %v", err)
	}
	if err := a.Revoke(ctx, apple.Grant{ClientID: appletest.AppID, RefreshToken: "x"}); err != apple.ErrUnavailable {
		t.Errorf("Revoke: %v", err)
	}
}

// The answer to a code was good, but its keys, or the answer itself, were not
// to be had: nobody's fault but Apple's.
func TestAppleHalfDown(t *testing.T) {
	for name, path := range map[string]string{"keys": "/auth/keys", "token": "/auth/token"} {
		fake, a := setup(t, func(c *apple.Config) { c.HTTPClient = &http.Client{Transport: broken(path)} })
		if _, err := a.App(ctx, fake.AppCode(ada), ""); err != apple.ErrUnavailable {
			t.Errorf("no %s: %v", name, err)
		}
	}
}

type broken string

func (b broken) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Path == string(b) {
		w := httptest.NewRecorder()
		w.WriteHeader(http.StatusBadGateway)
		return w.Result(), nil
	}
	return http.DefaultTransport.RoundTrip(r)
}

func TestNew(t *testing.T) {
	fake := appletest.New(t)
	for name, change := range map[string]func(*apple.Config){
		"no team":            func(c *apple.Config) { c.TeamID = "" },
		"no key id":          func(c *apple.Config) { c.KeyID = "" },
		"no private key":     func(c *apple.Config) { c.PrivateKey = "" },
		"not a private key":  func(c *apple.Config) { c.PrivateKey = "secret-text" },
		"neither client":     func(c *apple.Config) { *c = apple.Config{TeamID: "t", KeyID: "k", PrivateKey: c.PrivateKey} },
		"web without its id": func(c *apple.Config) { c.ServicesID = "" },
		"short key":          func(c *apple.Config) { c.Key = []byte("short") },
		"no cookie":          func(c *apple.Config) { c.Cookie = "" },
		"http":               func(c *apple.Config) { c.RedirectURL = "http://app.example.test/x" },
		"relative":           func(c *apple.Config) { c.RedirectURL = "/x" },
	} {
		c := config(fake)
		change(&c)
		if _, err := apple.New(c); err == nil || strings.Contains(err.Error(), "secret-text") {
			t.Errorf("%s: %v", name, err)
		}
	}
	// One line, as an environment setting often holds it.
	c := config(fake)
	c.PrivateKey = strings.ReplaceAll(c.PrivateKey, "\n", `\n`)
	if _, err := apple.New(c); err != nil {
		t.Errorf("a key on one line: %v", err)
	}
}

func TestOneHalfOnly(t *testing.T) {
	_, web := setup(t, func(c *apple.Config) { c.AppID = "" })
	if _, err := web.App(ctx, "x", ""); err == nil {
		t.Error("App without an AppID")
	}
	_, app := setup(t, func(c *apple.Config) { c.ServicesID, c.RedirectURL, c.Cookie, c.Key = "", "", "", nil })
	if _, err := app.Start(httptest.NewRecorder(), apple.StartOptions{}); err == nil {
		t.Error("Start without a ServicesID")
	}
	w := httptest.NewRecorder()
	app.Return(w, httptest.NewRequest("POST", callback, nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("Return without a ServicesID = %d", w.Code)
	}
	if _, err := app.Callback(ctx, httptest.NewRecorder(), httptest.NewRequest("GET", callback, nil)); err != apple.ErrState {
		t.Errorf("Callback without a ServicesID: %v", err)
	}
	if _, err := web.Start(httptest.NewRecorder(), apple.StartOptions{Data: strings.Repeat("x", 257)}); err == nil {
		t.Error("Data over 256 bytes")
	}
}
