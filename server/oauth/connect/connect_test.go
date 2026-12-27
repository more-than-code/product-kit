package connect_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/oauth/connect"
	"github.com/more-than-code/product-kit/server/oauth/connect/connecttest"
	"github.com/more-than-code/product-kit/server/seal"
)

const (
	callback = "https://product.example/connections/callback"
	keyA     = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
	keyB     = "HwECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"
	sess     = "owner-session"
)

var ctx = context.Background()

func TestMemStoreContract(t *testing.T) {
	connecttest.Run(t, func(*testing.T) connect.Store { return &connecttest.MemStore{} })
}

func box(t *testing.T, keys string) *seal.Box {
	t.Helper()
	b, err := seal.Parse(keys)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// env is a product with one connection. Everything it logs is in log.
type env struct {
	*connect.Service
	store *connecttest.MemStore
	log   *bytes.Buffer
}

func newEnv(t *testing.T, issuer string, change ...func(*connect.Config)) *env {
	t.Helper()
	e := &env{store: &connecttest.MemStore{}, log: &bytes.Buffer{}}
	c := connect.Config{
		Name: "example_tracker", Issuer: issuer, ResourcePath: connecttest.ResourcePath, Scope: connecttest.Scope,
		ClientName: "Example", RedirectURL: callback, Fields: []string{connecttest.ProjectField},
		Box: box(t, "k1:"+keyA), Store: e.store, Logger: slog.New(slog.NewTextHandler(e.log, nil)),
	}
	for _, f := range change {
		f(&c)
	}
	s, err := connect.New(c)
	if err != nil {
		t.Fatal(err)
	}
	e.Service = s
	return e
}

func (e *env) start(t *testing.T) string {
	t.Helper()
	to, err := e.Start(ctx, sess)
	if err != nil {
		t.Fatal(err)
	}
	return to
}

func (e *env) connect(t *testing.T, svc *connecttest.Service, project string) connect.Token {
	t.Helper()
	if _, err := e.Callback(ctx, sess, svc.Approve(t, e.start(t), project).Query()); err != nil {
		t.Fatal(err)
	}
	tok, err := e.Token(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func (e *env) want(t *testing.T, want connect.Status) {
	t.Helper()
	if in, err := e.Status(ctx); err != nil || in.Status != want {
		t.Fatalf("Status = %+v, %v; want %s", in, err, want)
	}
}

func TestAuthorizeURL(t *testing.T) {
	svc := connecttest.NewService(t)
	e := newEnv(t, svc.URL)
	u, err := url.Parse(e.start(t))
	if err != nil || !strings.HasPrefix(u.String(), svc.URL+"/oauth/authorize?") {
		t.Fatalf("address %s, %v", u, err)
	}
	q := u.Query()
	for k, v := range map[string]string{
		"response_type": "code", "redirect_uri": callback, "scope": connecttest.Scope,
		"resource": svc.URL + connecttest.ResourcePath, "code_challenge_method": "S256",
	} {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if len(q.Get("state")) != 43 || len(q.Get("code_challenge")) != 43 || q.Get("client_id") == "" {
		t.Errorf("query %v", q)
	}
	if q.Has("code_verifier") {
		t.Error("the verifier is in the browser's address")
	}
	if _, err := e.Start(ctx, ""); err == nil {
		t.Error("Start without a session: no error")
	}
}

func TestCallbackNeedsItsOwnAttempt(t *testing.T) {
	svc := connecttest.NewService(t)
	e := newEnv(t, svc.URL)
	refused := func(name, session string, q url.Values) {
		t.Helper()
		if _, err := e.Callback(ctx, session, q); !errors.Is(err, connect.ErrState) {
			t.Fatalf("%s: %v, want ErrState", name, err)
		}
	}
	with := func(q url.Values, k string, v ...string) url.Values {
		q = maps.Clone(q)
		q[k] = v
		return q
	}
	good := svc.Approve(t, e.start(t), "One").Query()
	state := good.Get("state")
	refused("no state", sess, with(good, "state"))
	refused("another state", sess, with(good, "state", strings.Repeat("A", 43)))
	refused("two states", sess, with(good, "state", state, state))
	refused("another session", "other", good)
	refused("no session", "", good)
	e.want(t, connect.Disconnected)

	// None of those used the attempt up; the real callback does, once.
	if _, err := e.Callback(ctx, sess, good); err != nil {
		t.Fatal(err)
	}
	tok, _ := e.Token(ctx)
	refused("callback opened again", sess, good)
	if !svc.Live(tok.Secret()) {
		t.Fatal("opening the callback again ended the connection: the code was sent twice")
	}

	old := svc.Approve(t, e.start(t), "Two").Query()
	newer := svc.Approve(t, e.start(t), "Three").Query()
	refused("replaced by a newer Start", sess, old)
	if _, err := e.Callback(ctx, sess, newer); err != nil {
		t.Fatal(err)
	}
}

// ageStore makes every attempt look older than it is.
type ageStore struct {
	*connecttest.MemStore
	by time.Duration
}

func (s ageStore) SavePending(c context.Context, p connect.Pending) error {
	p.ExpiresAt = p.ExpiresAt.Add(-s.by)
	return s.MemStore.SavePending(c, p)
}

func TestAttemptExpires(t *testing.T) {
	svc := connecttest.NewService(t)
	for by, want := range map[time.Duration]error{connect.StartTTL - time.Minute: nil, connect.StartTTL: connect.ErrState} {
		e := newEnv(t, svc.URL, func(c *connect.Config) { c.Store = ageStore{&connecttest.MemStore{}, by} })
		if _, err := e.Callback(ctx, sess, svc.Approve(t, e.start(t), "One").Query()); !errors.Is(err, want) {
			t.Errorf("after %s: %v, want %v", by, err, want)
		}
	}
}

func TestDeniedAndFailedCallbacksKeepTheConnection(t *testing.T) {
	svc := connecttest.NewService(t)
	e := newEnv(t, svc.URL)
	tok := e.connect(t, svc, "One")
	denied := svc.Deny(t, e.start(t)).Query()
	if _, err := e.Callback(ctx, sess, denied); !errors.Is(err, connect.ErrDenied) {
		t.Fatalf("denied: %v", err)
	}
	for name, change := range map[string]func(url.Values){
		"another issuer": func(q url.Values) { q.Set("iss", "https://evil.example") },
		"no issuer":      func(q url.Values) { q.Del("iss") },
		"two issuers":    func(q url.Values) { q.Add("iss", q.Get("iss")) },
		"no code":        func(q url.Values) { q.Del("code") },
		"another code":   func(q url.Values) { q.Set("code", "test_ingc_"+strings.Repeat("A", 43)) },
		"long code":      func(q url.Values) { q.Set("code", strings.Repeat("A", 600)) },
		"error text":     func(q url.Values) { q.Set("error", "SECRET-from-service") },
	} {
		q := svc.Approve(t, e.start(t), "Two").Query()
		change(q)
		_, err := e.Callback(ctx, sess, q)
		if !errors.Is(err, connect.ErrService) {
			t.Errorf("%s: %v, want ErrService", name, err)
		} else if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "evil") {
			t.Errorf("%s: the error quotes the callback: %v", name, err)
		}
	}
	if now, err := e.Token(ctx); err != nil || now.ID != tok.ID || !svc.Live(now.Secret()) {
		t.Fatalf("the earlier connection changed: %v", err)
	}
}

func TestEndedAndDisconnect(t *testing.T) {
	svc := connecttest.NewService(t)
	e := newEnv(t, svc.URL)
	if _, err := e.Token(ctx); !errors.Is(err, connect.ErrNotConnected) {
		t.Fatalf("Token before connecting: %v", err)
	}
	if _, err := e.Disconnect(ctx); !errors.Is(err, connect.ErrNotConnected) {
		t.Fatalf("Disconnect before connecting: %v", err)
	}
	tok := e.connect(t, svc, "One")
	if err := svc.Revoke(tok.Secret()); err != nil {
		t.Fatal(err)
	}
	if err := e.MarkEnded(ctx, tok.ID); err != nil {
		t.Fatal(err)
	}
	e.want(t, connect.Ended)
	if got, err := e.Token(ctx); !errors.Is(err, connect.ErrNotConnected) || got.Secret() != "" {
		t.Fatalf("Token after it ended: %v", err)
	}
	if _, err := e.Disconnect(ctx); err != nil {
		t.Fatal(err)
	}
	e.want(t, connect.Disconnected)
}

func TestBrowserGoingAwayLosesNothing(t *testing.T) {
	svc := connecttest.NewService(t)
	e := newEnv(t, svc.URL)
	q := svc.Approve(t, e.start(t), "One").Query()
	gone, cancel := context.WithCancel(ctx)
	cancel() // MemStore ignores it; the calls to the service must too
	if _, err := e.Callback(gone, sess, q); err != nil {
		t.Fatal(err)
	}
	tok, _ := e.Token(ctx)
	if revoked, err := e.Disconnect(gone); err != nil || !revoked || svc.Live(tok.Secret()) {
		t.Fatalf("Disconnect = %v, %v", revoked, err)
	}
}

// failStore refuses to store a connection, and keeps what it was given.
type failStore struct {
	*connecttest.MemStore
	got connect.Connection
}

func (s *failStore) Connect(_ context.Context, c connect.Connection) (*connect.Connection, error) {
	s.got = c
	return nil, errors.New("disk full")
}

func TestUnstoredTokenIsRevoked(t *testing.T) {
	svc := connecttest.NewService(t)
	fs := &failStore{MemStore: &connecttest.MemStore{}}
	e := newEnv(t, svc.URL, func(c *connect.Config) { c.Store = fs })
	if _, err := e.Callback(ctx, sess, svc.Approve(t, e.start(t), "One").Query()); err == nil {
		t.Fatal("no error")
	}
	_, _ = fs.MemStore.Connect(ctx, fs.got) // read the lost token back
	tok, err := e.Token(ctx)
	if err != nil || svc.Live(tok.Secret()) {
		t.Fatalf("the unstored token is still live (%v)", err)
	}
}

func TestStoredValuesAreTied(t *testing.T) {
	svc, other := connecttest.NewService(t), connecttest.NewService(t)
	e := newEnv(t, svc.URL)
	tok := e.connect(t, svc, "One")
	c, _ := e.store.Connection(ctx)
	if strings.Contains(fmt.Sprintf("%+v", c), tok.Secret()) {
		t.Fatal("the stored connection holds the token")
	}
	reopen := func(issuer string, change ...func(*connect.Config)) *env {
		return newEnv(t, issuer, append(change, func(c *connect.Config) { c.Store = e.store })...)
	}
	for name, x := range map[string]*env{
		"another issuer": reopen(other.URL),
		"another name":   reopen(svc.URL, func(c *connect.Config) { c.Name = "gmail" }),
		"another key":    reopen(svc.URL, func(c *connect.Config) { c.Box = box(t, "k1:"+keyB) }),
	} {
		x.want(t, connect.Ended)
		if _, err := x.Token(ctx); !errors.Is(err, connect.ErrNotConnected) {
			t.Errorf("%s: Token: %v", name, err)
		}
		if n := strings.Count(x.log.String(), "stored token does not open"); n != 1 {
			t.Errorf("%s: logged %d times, want once", name, n)
		}
	}
	reopen(svc.URL, func(c *connect.Config) { c.Box = box(t, "k2:"+keyB+",k1:"+keyA) }).want(t, connect.Connected)

	// The owner can still disconnect with the key lost; the token stays live
	// at the service, and the answer says so.
	lost := reopen(svc.URL, func(c *connect.Config) { c.Box = box(t, "k1:"+keyB) })
	if revoked, err := lost.Disconnect(ctx); err != nil || revoked {
		t.Fatalf("Disconnect with the key lost = %v, %v", revoked, err)
	}
	e.want(t, connect.Disconnected)
}

func TestTokenPrintsRedacted(t *testing.T) {
	svc := connecttest.NewService(t)
	e := newEnv(t, svc.URL)
	tok := e.connect(t, svc, "One")
	js, _ := json.Marshal(tok)
	var log bytes.Buffer
	slog.New(slog.NewTextHandler(&log, nil)).Info("x", "tok", tok)
	slog.New(slog.NewJSONHandler(&log, nil)).Info("x", "tok", tok)
	out := fmt.Sprintf("%v %+v %#v %s %q %x %d %v %+v", tok, tok, tok, tok, tok, tok, tok, &tok, struct{ t connect.Token }{tok}) + string(js) + log.String()
	if tok.Secret() == "" || strings.Contains(out, tok.Secret()) || strings.Contains(out, fmt.Sprintf("%x", tok.Secret())) {
		t.Fatalf("printed token: %s", out)
	}
}

// fake is a service whose every answer a test can change.
type fake struct {
	*httptest.Server
	mu       sync.Mutex
	meta     map[string]any
	register func(w http.ResponseWriter)
	token    func(w http.ResponseWriter)
	revokes  []url.Values
	swaps    []url.Values
	revoke   int
}

const fakeToken = "ex_ing_SECRETsecretSECRETsecretSECRETsecretSECRETse"

func newFake(t *testing.T) *fake {
	t.Helper()
	f := &fake{revoke: http.StatusOK}
	mux := http.NewServeMux()
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	f.meta = map[string]any{
		"issuer": f.URL, "authorization_endpoint": f.URL + "/a", "token_endpoint": f.URL + "/t",
		"registration_endpoint": f.URL + "/r", "revocation_endpoint": f.URL + "/x",
		"code_challenge_methods_supported": []string{"S256"},
	}
	f.register = answer(201, `{"client_id":"c1"}`)
	f.token = answer(200, `{"access_token":"`+fakeToken+`","token_type":"Bearer","scope":"intake:write","project_name":"One"}`)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(f.meta)
	})
	mux.HandleFunc("POST /r", func(w http.ResponseWriter, _ *http.Request) { f.register(w) })
	record := func(to *[]url.Values, then func(http.ResponseWriter)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			f.mu.Lock()
			*to = append(*to, r.PostForm)
			f.mu.Unlock()
			then(w)
		}
	}
	mux.HandleFunc("POST /t", record(&f.swaps, func(w http.ResponseWriter) { f.token(w) }))
	mux.HandleFunc("POST /x", record(&f.revokes, func(w http.ResponseWriter) { w.WriteHeader(f.revoke) }))
	return f
}

func answer(status int, body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

// finish runs Start and a callback with a code.
func (e *env) finish(t *testing.T) (connect.Info, error) {
	t.Helper()
	u, _ := url.Parse(e.start(t))
	return e.Callback(ctx, sess, url.Values{"state": {u.Query().Get("state")}, "code": {"SECRETcode"}})
}

func TestTokenAnswer(t *testing.T) {
	ok := func(more string) string {
		return `{"access_token":"` + fakeToken + `","token_type":"bearer"` + more + `}`
	}
	for name, c := range map[string]struct {
		status  int
		body    string
		ok      bool
		revoked bool // a token this package refuses is ended again
	}{
		"no scope named":      {200, ok(``), true, false},
		"unknown field":       {200, ok(`,"other":1`), true, false},
		"expires":             {200, ok(`,"expires_in":3600`), false, true},
		"refresh token":       {200, ok(`,"refresh_token":"SECRETr"`), false, true},
		"more scope":          {200, ok(`,"scope":"intake:write defects:read"`), false, true},
		"another scope":       {200, ok(`,"scope":"defects:read"`), false, true},
		"scope not a string":  {200, ok(`,"scope":["intake:write"]`), false, true},
		"another token type":  {200, `{"access_token":"` + fakeToken + `","token_type":"DPoP"}`, false, true},
		"no token":            {200, `{"token_type":"Bearer"}`, false, false},
		"token in other case": {200, `{"Access_Token":"` + fakeToken + `","token_type":"Bearer"}`, false, false},
		"token with a break":  {200, `{"access_token":"SECRET\r\nX: y","token_type":"Bearer"}`, false, false},
		"long token":          {200, `{"access_token":"` + strings.Repeat("S", 600) + `","token_type":"Bearer"}`, false, false},
		"not json":            {200, `SECRET`, false, false},
		"too large":           {200, `{"x":"` + strings.Repeat("S", 70<<10) + `"}`, false, false},
		"refused":             {400, `{"error":"invalid_grant","error_description":"SECRET"}`, false, false},
		"unknown error":       {400, `{"error":"SECRET"}`, false, false},
		"redirect":            {302, ``, false, false},
		"token with an error": {500, ok(``), false, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			f.token = answer(c.status, c.body)
			e := newEnv(t, f.URL)
			_, err := e.finish(t)
			if (err == nil) != c.ok || (err != nil && !errors.Is(err, connect.ErrService)) {
				t.Fatalf("Callback: %v, want ok %v", err, c.ok)
			}
			if out := fmt.Sprint(err) + e.log.String(); strings.Contains(out, "SECRET") || strings.Contains(out, "SSSS") {
				t.Errorf("a secret or the service's text in the error or log: %s", out)
			}
			if revoked := len(f.revokes) == 1 && f.revokes[0].Get("token") == fakeToken; revoked != c.revoked {
				t.Errorf("revoked %v, want %v", revoked, c.revoked)
			}
			if !c.ok {
				e.want(t, connect.Disconnected)
			}
		})
	}
}

func optional(c *connect.Config) { c.OptionalScopes = []string{connecttest.OptionalScope} }

func TestOptionalScope(t *testing.T) {
	svc := connecttest.NewService(t)
	e := newEnv(t, svc.URL, optional)
	for _, c := range []struct{ ticked, want []string }{
		{nil, []string{"intake:write"}},
		{[]string{"intake:check"}, []string{"intake:write", "intake:check"}},
		{nil, []string{"intake:write"}}, // connected again without it: gone
	} {
		in, err := e.Callback(ctx, sess, svc.Approve(t, e.start(t), "One", c.ticked...).Query())
		if err != nil || !slices.Equal(in.Scopes, c.want) {
			t.Fatalf("ticked %v: %+v, %v", c.ticked, in, err)
		}
		in, err = e.Status(ctx)
		if err != nil || !slices.Equal(in.Scopes, c.want) || !maps.Equal(in.Fields, map[string]string{connecttest.ProjectField: "One"}) {
			t.Fatalf("Status after %v: %+v, %v", c.ticked, in, err)
		}
	}
}

func TestOptionalScopeAnswers(t *testing.T) {
	for name, c := range map[string]struct {
		supported any    // the metadata's scopes_supported
		scope     string // in the answer; "" for none
		asked     string
		want      []string // nil: refused
	}{
		"older service":        {nil, "intake:write", "intake:write", []string{"intake:write"}},
		"does not know it":     {[]string{"intake:write"}, "intake:write", "intake:write", []string{"intake:write"}},
		"granted":              {[]string{"intake:write", "intake:check"}, "intake:check intake:write", "intake:write intake:check", []string{"intake:write", "intake:check"}},
		"left out":             {[]string{"intake:write", "intake:check"}, "intake:write", "intake:write intake:check", []string{"intake:write"}},
		"not named":            {[]string{"intake:write", "intake:check"}, "", "intake:write intake:check", []string{"intake:write"}},
		"only the optional":    {[]string{"intake:write", "intake:check"}, "intake:check", "intake:write intake:check", nil},
		"one more than asked":  {[]string{"intake:write", "intake:check"}, "intake:write intake:check defects:read", "intake:write intake:check", nil},
		"empty scope answered": {[]string{"intake:write", "intake:check"}, " ", "intake:write intake:check", nil},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			if c.supported != nil {
				f.meta["scopes_supported"] = c.supported
			}
			scope := ""
			if c.scope != "" {
				scope = `,"scope":"` + c.scope + `"`
			}
			f.token = answer(200, `{"access_token":"`+fakeToken+`","token_type":"Bearer"`+scope+`}`)
			e := newEnv(t, f.URL, optional)
			u, _ := url.Parse(e.start(t))
			if got := u.Query().Get("scope"); got != c.asked {
				t.Errorf("asked for %q, want %q", got, c.asked)
			}
			in, err := e.finish(t)
			if c.want == nil {
				if !errors.Is(err, connect.ErrService) || len(f.revokes) != 1 {
					t.Errorf("%v with %d revokes, want ErrService and 1", err, len(f.revokes))
				}
				e.want(t, connect.Disconnected)
				return
			}
			if err != nil || !slices.Equal(in.Scopes, c.want) {
				t.Errorf("Scopes %v, %v; want %v", in.Scopes, err, c.want)
			}
		})
	}
}

func TestRepeatedIssuerIsRefusedEvenWhenNotPromised(t *testing.T) {
	f := newFake(t) // its metadata does not promise iss
	e := newEnv(t, f.URL)
	for _, iss := range [][]string{{f.URL, "https://evil.example"}, {"https://evil.example"}, {""}} {
		u, _ := url.Parse(e.start(t))
		q := url.Values{"state": {u.Query().Get("state")}, "code": {"c"}, "iss": iss}
		if _, err := e.Callback(ctx, sess, q); !errors.Is(err, connect.ErrService) {
			t.Errorf("iss %q: %v, want ErrService", iss, err)
		}
	}
	if len(f.swaps) != 0 {
		t.Error("the code was sent")
	}
}

func TestFields(t *testing.T) {
	f := newFake(t)
	long := strings.Repeat("é", 300)
	b, _ := json.Marshal(map[string]any{
		"access_token": fakeToken, "token_type": "Bearer", "project_name": " One\n\u202eTwo ", "long": long,
		"echo": "x " + fakeToken, "number": 3, "unasked": "no",
	})
	f.token = answer(200, string(b))
	e := newEnv(t, f.URL, func(c *connect.Config) { c.Fields = []string{"project_name", "long", "echo", "number", "missing"} })
	in, err := e.finish(t)
	want := map[string]string{"project_name": "OneTwo", "long": strings.Repeat("é", 200)}
	if err != nil || !maps.Equal(in.Fields, want) {
		t.Fatalf("Fields = %q, %v; want %q", in.Fields, err, want)
	}
}

func TestMetadataIsChecked(t *testing.T) {
	for name, change := range map[string]func(map[string]any){
		"another issuer":            func(m map[string]any) { m["issuer"] = "https://evil.example" },
		"no PKCE":                   func(m map[string]any) { m["code_challenge_methods_supported"] = []string{"plain"} },
		"token on another host":     func(m map[string]any) { m["token_endpoint"] = "https://evil.example/t" },
		"authorize on another host": func(m map[string]any) { m["authorization_endpoint"] = "https://evil.example/a" },
		"revoke on another host":    func(m map[string]any) { m["revocation_endpoint"] = "https://evil.example/x" },
		"script address":            func(m map[string]any) { m["authorization_endpoint"] = "javascript:alert(1)" },
		"user name in address": func(m map[string]any) {
			m["token_endpoint"] = strings.Replace(m["token_endpoint"].(string), "//", "//u@", 1)
		},
		"no registration": func(m map[string]any) { delete(m, "registration_endpoint") },
	} {
		f := newFake(t)
		change(f.meta)
		if _, err := newEnv(t, f.URL).Start(ctx, sess); !errors.Is(err, connect.ErrService) {
			t.Errorf("%s: %v, want ErrService", name, err)
		}
	}
	f := newFake(t)
	f.register = answer(201, `{"client_id":"c1","token_endpoint_auth_method":"client_secret_basic","client_secret":"SECRET"}`)
	if _, err := newEnv(t, f.URL).Start(ctx, sess); !errors.Is(err, connect.ErrService) {
		t.Errorf("a client with a secret: %v", err)
	}
	f.Close()
	if _, err := newEnv(t, f.URL).Start(ctx, sess); !errors.Is(err, connect.ErrService) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("service down: %v", err)
	}
}

func TestDisconnectWhenTheServiceCannotRevoke(t *testing.T) {
	for name, change := range map[string]func(*fake){
		"service error": func(f *fake) { f.revoke = 503 },
		"no endpoint":   func(f *fake) { delete(f.meta, "revocation_endpoint") },
		"service down":  func(f *fake) { f.Close() },
	} {
		f := newFake(t)
		e := newEnv(t, f.URL)
		if _, err := e.finish(t); err != nil {
			t.Fatal(err)
		}
		change(f)
		if revoked, err := e.Disconnect(ctx); err != nil || revoked {
			t.Errorf("%s: Disconnect = %v, %v; want false, nil", name, revoked, err)
		}
		e.want(t, connect.Disconnected)
		if out := e.log.String(); !strings.Contains(out, "token not revoked") || strings.Contains(out, "SECRET") {
			t.Errorf("%s: log %q", name, out)
		}
	}
}

func TestStoreErrors(t *testing.T) {
	svc := connecttest.NewService(t)
	e := newEnv(t, svc.URL)
	q := svc.Approve(t, e.start(t), "One").Query()
	down := errors.New("database down")
	e.store.Err = down
	_, startErr := e.Start(ctx, sess)
	_, callbackErr := e.Callback(ctx, sess, q)
	_, statusErr := e.Status(ctx)
	_, tokenErr := e.Token(ctx)
	_, disconnectErr := e.Disconnect(ctx)
	for name, err := range map[string]error{
		"Start": startErr, "Callback": callbackErr, "Status": statusErr, "Token": tokenErr,
		"Disconnect": disconnectErr, "MarkEnded": e.MarkEnded(ctx, "x"),
	} {
		if !errors.Is(err, down) || errors.Is(err, connect.ErrNotConnected) {
			t.Errorf("%s: %v, want the store's error", name, err)
		}
	}
}

func TestNewChecksConfig(t *testing.T) {
	good := connect.Config{
		Name: "tracker", Issuer: "https://api.example.com", ResourcePath: "/api/intake", Scope: "intake:write",
		ClientName: "Example", RedirectURL: callback, Box: box(t, "k1:"+keyA), Store: &connecttest.MemStore{},
	}
	if _, err := connect.New(good); err != nil {
		t.Fatal(err)
	}
	set := func(f func(*connect.Config)) connect.Config { c := good; f(&c); return c }
	bad := map[string]connect.Config{
		"no name":       set(func(c *connect.Config) { c.Name = "" }),
		"no client":     set(func(c *connect.Config) { c.ClientName = "" }),
		"two scopes":    set(func(c *connect.Config) { c.Scope = "a b" }),
		"no scope":      set(func(c *connect.Config) { c.Scope = "" }),
		"optional two":  set(func(c *connect.Config) { c.OptionalScopes = []string{"a b"} }),
		"optional same": set(func(c *connect.Config) { c.OptionalScopes = []string{c.Scope} }),
		"optional dup":  set(func(c *connect.Config) { c.OptionalScopes = []string{"a", "a"} }),
		"no box":        set(func(c *connect.Config) { c.Box = nil }),
		"no store":      set(func(c *connect.Config) { c.Store = nil }),
		"path":          set(func(c *connect.Config) { c.ResourcePath = "api" }),
		"dot path":      set(func(c *connect.Config) { c.ResourcePath = "/a/../b" }),
		"http callback": set(func(c *connect.Config) { c.RedirectURL = "http://product.example/cb" }),
		"token field":   set(func(c *connect.Config) { c.Fields = []string{"access_token"} }),
		"odd field":     set(func(c *connect.Config) { c.Fields = []string{"Access_Token"} }),
	}
	for _, iss := range []string{
		"", "api.example.com", "http://api.example.com", "https://api.example.com/", "https://api.example.com/x",
		"https://u:p@api.example.com", "https://api.example.com?x", "ftp://127.0.0.1", "http://127.0.0.1.example.com",
	} {
		bad["issuer "+iss] = set(func(c *connect.Config) { c.Issuer = iss })
	}
	for name, c := range bad {
		if _, err := connect.New(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
