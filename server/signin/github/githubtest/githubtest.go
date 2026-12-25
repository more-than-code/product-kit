// Package githubtest has a fake GitHub for tests of a product's GitHub sign-in. Import it from tests
// only.
package githubtest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"golang.org/x/oauth2"

	"github.com/more-than-code/product-kit/server/token"
)

// The OAuth app the fake knows.
const (
	ClientID     = "test-client"
	ClientSecret = "test-secret"
)

// GitHub is a fake GitHub: the code exchange, with the client secret, the redirect address and PKCE
// checked as GitHub does, GET /user and GET /user/emails. A code works once. Give the product's github.Config its URL
// as WebURL and as APIURL. Close it to test a GitHub that is down.
type GitHub struct {
	*httptest.Server

	mu     sync.Mutex
	codes  map[string]approval
	tokens map[string]approval
	emails map[int64][]Email
}

// Email is one address of a GitHub account.
type Email struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

type user struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

type approval struct {
	user
	redirect, challenge, scope string
}

// New starts a fake GitHub that ends with the test.
func New(t testing.TB) *GitHub {
	g := &GitHub{codes: map[string]approval{}, tokens: map[string]approval{}, emails: map[int64][]Email{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login/oauth/access_token", g.exchange)
	mux.HandleFunc("GET /user", g.user)
	mux.HandleFunc("GET /user/emails", g.userEmails)
	g.Server = httptest.NewServer(mux)
	t.Cleanup(g.Close)
	return g
}

// SetEmails gives the account id its addresses; until then it has none.
func (g *GitHub) SetEmails(id int64, emails ...Email) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.emails[id] = emails
}

// Approve is a person saying yes on GitHub's page: startURL is where the product sent the browser,
// and the answer is the callback URL GitHub sends it back to. The same id with another login is an
// account that was renamed.
func (g *GitHub) Approve(t testing.TB, startURL string, id int64, login string) (callbackURL string) {
	t.Helper()
	u, err := url.Parse(startURL)
	if err != nil {
		t.Fatalf("githubtest: %v", err)
	}
	q := u.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	switch {
	case !strings.HasPrefix(startURL, g.URL+"/login/oauth/authorize?"):
		t.Fatalf("githubtest: the browser was sent to %s://%s%s, not to this GitHub's sign-in page", u.Scheme, u.Host, u.Path)
	case q.Get("client_id") != ClientID:
		t.Fatalf("githubtest: client_id %q, want ClientID", q.Get("client_id"))
	case err != nil || back.Host == "" || q.Get("state") == "":
		t.Fatal("githubtest: no redirect_uri or no state")
	case q.Get("scope") != "" && q.Get("scope") != "user:email":
		t.Fatalf("githubtest: sign-in asks for the scope %q, want none or user:email", q.Get("scope"))
	case q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256":
		t.Fatal("githubtest: no PKCE S256 challenge")
	}
	code := token.New("")
	g.mu.Lock()
	g.codes[code] = approval{user{id, login}, q.Get("redirect_uri"), q.Get("code_challenge"), q.Get("scope")}
	g.mu.Unlock()
	back.RawQuery = url.Values{"code": {code}, "state": {q.Get("state")}}.Encode()
	return back.String()
}

func (g *GitHub) exchange(w http.ResponseWriter, r *http.Request) {
	code := r.PostFormValue("code")
	g.mu.Lock()
	a, ok := g.codes[code]
	delete(g.codes, code)
	g.mu.Unlock()
	refusal := ""
	switch {
	case r.PostFormValue("client_id") != ClientID || r.PostFormValue("client_secret") != ClientSecret:
		refusal = "incorrect_client_credentials"
	case !ok || oauth2.S256ChallengeFromVerifier(r.PostFormValue("code_verifier")) != a.challenge:
		refusal = "bad_verification_code"
	case r.PostFormValue("redirect_uri") != a.redirect:
		refusal = "redirect_uri_mismatch"
	}
	if refusal != "" {
		exchanged(w, r, url.Values{"error": {refusal}}) // with 200, as GitHub does
		return
	}
	access := token.New("gho_")
	g.mu.Lock()
	g.tokens[access] = a
	g.mu.Unlock()
	exchanged(w, r, url.Values{"access_token": {access}, "token_type": {"bearer"}, "scope": {a.scope}})
}

func (g *GitHub) user(w http.ResponseWriter, r *http.Request) {
	if a, ok := g.approved(w, r); ok {
		answer(w, a.user)
	}
}

func (g *GitHub) userEmails(w http.ResponseWriter, r *http.Request) {
	a, ok := g.approved(w, r)
	if !ok {
		return
	}
	if a.scope != "user:email" {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		return
	}
	g.mu.Lock()
	emails := append([]Email{}, g.emails[a.ID]...)
	g.mu.Unlock()
	answer(w, emails)
}

// approved is what the request's token stands for; it answers 401 to an unknown one.
func (g *GitHub) approved(w http.ResponseWriter, r *http.Request) (approval, bool) {
	g.mu.Lock()
	a, ok := g.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	g.mu.Unlock()
	if !ok {
		http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
	}
	return a, ok
}

// exchanged answers as a form, as GitHub does unless the request asks for JSON.
func exchanged(w http.ResponseWriter, r *http.Request, v url.Values) {
	if !strings.Contains(r.Header.Get("Accept"), "application/json") {
		w.Header().Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		_, _ = w.Write([]byte(v.Encode()))
		return
	}
	m := map[string]string{}
	for k := range v {
		m[k] = v.Get(k)
	}
	answer(w, m)
}

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}
