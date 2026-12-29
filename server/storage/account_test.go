package storage

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testEmail    = "files@example.com"
	testPassword = "a secret pass"
)

// supabase stands in for a project: Auth hands out numbered tokens, and Storage takes only the
// newest one.
type supabase struct {
	t       *testing.T
	answer  func(w http.ResponseWriter, n int64) // of Auth; nil: a token for one hour
	signIns atomic.Int64
	stored  atomic.Int64
}

func roleToken(role string, n int64) string {
	return "e30." + base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"role":%q,"n":%d}`, role, n)) + ".sig"
}

func grant(w io.Writer, role string, n int64, seconds int) {
	_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"bearer","expires_in":%d,"refresh_token":"r"}`, roleToken(role, n), seconds)
}

func (s *supabase) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("apikey") != "sb_publishable_x" {
		s.t.Errorf("%s: no key", r.URL.Path)
	}
	if r.URL.Path == "/auth/v1/token" {
		var in map[string]string
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in) != 2 || in["email"] != testEmail || in["password"] != testPassword ||
			r.Method != "POST" || r.URL.RawQuery != "grant_type=password" || r.Header.Get("Authorization") != "" {
			s.t.Errorf("sign-in: %s %s %v %v", r.Method, r.URL, in, err)
		}
		n := s.signIns.Add(1)
		if s.answer != nil {
			s.answer(w, n)
			return
		}
		grant(w, "kit_storage", n, 3600)
		return
	}
	s.stored.Add(1)
	if want := "Bearer " + roleToken("kit_storage", s.signIns.Load()); r.Header.Get("Authorization") != want {
		s.t.Errorf("%s: not the newest token", r.URL.Path)
	}
	_, _ = io.WriteString(w, "{}")
}

func (s *supabase) open() *Bucket {
	s.t.Helper()
	srv := httptest.NewServer(s)
	s.t.Cleanup(srv.Close)
	b, err := New(Config{URL: srv.URL, Key: "sb_publishable_x", Email: testEmail, Password: testPassword, Role: "kit_storage", Bucket: "kit"})
	if err != nil {
		s.t.Fatal(err)
	}
	if s.signIns.Load() != 0 {
		s.t.Error("New signed in")
	}
	return b
}

// private fails when an error names the account, the token or an address.
func private(t *testing.T, name string, err error) {
	t.Helper()
	for _, s := range []string{"files@", "secret", "e30.", "127.0.0.1", "sb_"} {
		if strings.Contains(fmt.Sprintf("%v %+v", err, err), s) {
			t.Errorf("%s: the error tells %q: %v", name, s, err)
		}
	}
}

func TestAccountSharesOneSignIn(t *testing.T) {
	s := &supabase{t: t, answer: func(w http.ResponseWriter, n int64) {
		time.Sleep(50 * time.Millisecond)
		grant(w, "kit_storage", n, 3600)
	}}
	b := s.open()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if err := b.Check(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err := b.Put(context.Background(), "x", strings.NewReader("a"), 1, PutOptions{ContentType: "text/plain"}); err != nil {
		t.Error(err)
	}
	if s.signIns.Load() != 1 || s.stored.Load() != 21 {
		t.Errorf("%d sign-ins, %d requests", s.signIns.Load(), s.stored.Load())
	}
}

// The call that began the sign-in may go away; the others still get its token.
func TestAccountOutlivesItsFirstCall(t *testing.T) {
	began, release := make(chan struct{}), make(chan struct{})
	s := &supabase{t: t, answer: func(w http.ResponseWriter, n int64) {
		close(began)
		<-release
		grant(w, "kit_storage", n, 3600)
	}}
	b := s.open()
	ctx, cancel := context.WithCancel(context.Background())
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- b.Check(ctx) }()
	<-began
	go func() { second <- b.Check(context.Background()) }()
	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Errorf("first: %v", err)
	}
	close(release)
	if err := <-second; err != nil || s.signIns.Load() != 1 {
		t.Errorf("second: %v after %d sign-ins", err, s.signIns.Load())
	}
}

func TestAccountRenews(t *testing.T) {
	fail := false
	s := &supabase{t: t}
	s.answer = func(w http.ResponseWriter, n int64) {
		if fail {
			s.signIns.Add(-1) // so Storage still wants the old token
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		grant(w, "kit_storage", n, 3600)
	}
	b := s.open()
	ctx, a := context.Background(), b.account
	check := func(name string, signIns int64) {
		t.Helper()
		if err := b.Check(ctx); err != nil || s.signIns.Load() != signIns {
			t.Errorf("%s: %v after %d sign-ins", name, err, s.signIns.Load())
		}
	}
	check("first", 1)
	if left := time.Until(a.renew); left < 53*time.Minute || left > 54*time.Minute {
		t.Errorf("a token of an hour is renewed in %v", left)
	}
	check("in its life", 1)
	a.renew = time.Now()
	check("before its end", 2)
	fail = true
	a.renew = time.Now()
	check("renewal fails", 2)
	if !time.Now().Before(a.retry) {
		t.Error("the failed renewal is tried again at once")
	}
	check("before the next try", 2)
	a.end = time.Now()
	var e *Error
	if err := b.Check(ctx); !errors.As(err, &e) || e.Status != 502 || errors.Is(err, ErrSignIn) {
		t.Errorf("ended, and no new one: %v", err)
	}
	fail = false
	a.retry = time.Now()
	check("Auth is back", 3)
}

// A renewal without an answer must not hold up, or fail, calls whose token is still good.
func TestAccountRenewalHangs(t *testing.T) {
	hang := make(chan struct{})
	s := &supabase{t: t}
	s.answer = func(w http.ResponseWriter, n int64) {
		if n > 1 {
			s.signIns.Add(-1) // so Storage still wants the old token
			<-hang
			return
		}
		grant(w, "kit_storage", n, 3600)
	}
	b := s.open()
	t.Cleanup(func() { close(hang) }) // before the server closes
	a := b.account
	if err := b.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	a.renew = time.Now()
	for i, most := range []time.Duration{renewalWait + time.Second, time.Second} {
		ctx, cancel := context.WithTimeout(context.Background(), renewalWait+2*time.Second)
		start := time.Now()
		if err := b.Check(ctx); err != nil || time.Since(start) > most {
			t.Errorf("call %d: %v after %v", i+1, err, time.Since(start))
		}
		cancel()
	}
	// Once the old token has ended, a call waits for the new one and never sends the old.
	a.mu.Lock()
	a.end = time.Now()
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	stored := s.stored.Load()
	if err := b.Check(ctx); !errors.Is(err, context.DeadlineExceeded) || s.stored.Load() != stored {
		t.Errorf("ended: %v", err)
	}
}

func TestAccountRefused(t *testing.T) {
	const wrong = `{"code":400,"error_code":"invalid_credentials","msg":"Invalid login credentials for files@example.com"}`
	for _, c := range []struct {
		name   string
		answer func(w http.ResponseWriter, n int64)
		want   error // nil: neither ErrSignIn nor ErrRole
		status int   // 0: not an *Error
		code   string
		wait   time.Duration
	}{
		{"wrong password", func(w http.ResponseWriter, _ int64) { w.WriteHeader(400); _, _ = io.WriteString(w, wrong) }, ErrSignIn, 400, "invalid_credentials", waitRefused},
		{"odd code", func(w http.ResponseWriter, _ int64) {
			w.WriteHeader(401)
			_, _ = io.WriteString(w, `{"error_code":"files@example.com"}`)
		}, ErrSignIn, 401, "", waitRefused},
		{"too many", func(w http.ResponseWriter, _ int64) {
			w.WriteHeader(429)
			_, _ = io.WriteString(w, `{"error_code":"over_request_rate_limit"}`)
		}, nil, 429, "over_request_rate_limit", waitRefused},
		{"broken", func(w http.ResponseWriter, _ int64) { w.WriteHeader(500) }, nil, 500, "", waitNoAnswer},
		{"redirect", func(w http.ResponseWriter, _ int64) {
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(307)
		}, nil, 307, "", waitRefused},
		{"another role", func(w http.ResponseWriter, n int64) { grant(w, "secret_storage", n, 3600) }, ErrRole, 0, "", waitRefused},
		{"service role", func(w http.ResponseWriter, n int64) { grant(w, "service_role", n, 3600) }, ErrRole, 0, "", waitRefused},
		{"no life", func(w http.ResponseWriter, n int64) { grant(w, "kit_storage", n, 0) }, nil, 0, "", waitRefused},
		{"no token", func(w http.ResponseWriter, _ int64) { _, _ = io.WriteString(w, `{"expires_in":3600}`) }, nil, 0, "", waitRefused},
		{"not JSON", func(w http.ResponseWriter, _ int64) { _, _ = io.WriteString(w, "secret") }, nil, 0, "", waitRefused},
	} {
		s := &supabase{t: t, answer: c.answer}
		b := s.open()
		ctx := context.Background()
		_, get := b.Get(ctx, "x", 9)
		put := b.Put(ctx, "x", strings.NewReader("a"), 1, PutOptions{ContentType: "text/plain"})
		_, list := b.List(ctx, "")
		_, sign := b.SignDownload(ctx, "x", time.Minute)
		for op, err := range map[string]error{"get": get, "put": put, "list": list, "sign": sign, "delete": b.Delete(ctx, "x"), "check": b.Check(ctx)} {
			name := c.name + ", " + op
			if err == nil {
				t.Errorf("%s: no error", name)
				continue
			}
			for _, sentinel := range []error{ErrSignIn, ErrRole, ErrNotFound, ErrExists, ErrTooLarge} {
				if errors.Is(err, sentinel) != (sentinel == c.want) {
					t.Errorf("%s: errors.Is(%v, %v) is %v", name, err, sentinel, sentinel != c.want)
				}
			}
			var e *Error
			if errors.As(err, &e) != (c.status != 0) || e != nil && (e.Status != c.status || e.Code != c.code || e.Op != "sign in") {
				t.Errorf("%s: %#v", name, err)
			}
			private(t, name, err)
		}
		if s.signIns.Load() != 1 || s.stored.Load() != 0 {
			t.Errorf("%s: %d sign-ins and %d requests to Storage", c.name, s.signIns.Load(), s.stored.Load())
		}
		if left := time.Until(b.account.retry); left > c.wait || left < c.wait-4*time.Second {
			t.Errorf("%s: the next try is in %v", c.name, left)
		}
	}
}

func TestAccountNoAnswer(t *testing.T) {
	c := Config{URL: "http://127.0.0.1:1", Key: "sb_publishable_x", Email: testEmail, Password: testPassword, Role: "kit_storage", Bucket: "kit"}
	b, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	err = b.Check(context.Background())
	var e *Error
	if !errors.As(err, &e) || e.Status != 0 || errors.Is(err, ErrSignIn) || err.Error() != "storage: sign in: Supabase Auth could not be reached" {
		t.Errorf("unreachable: %v", err)
	}
	private(t, "unreachable", err)
}

func TestNewChecksTheAccount(t *testing.T) {
	for name, change := range map[string]func(*Config){
		"no password":             func(c *Config) { c.Password = "" },
		"no email":                func(c *Config) { c.Email = "" },
		"token too":               func(c *Config) { c.Token = roleToken("kit_storage", 1) },
		"service role":            func(c *Config) { c.Role = "service_role" },
		"email with a space":      func(c *Config) { c.Email += " " },
		"password with a newline": func(c *Config) { c.Password += "\n" },
		"plain http":              func(c *Config) { c.URL = "http://ref.supabase.co" },
	} {
		c := Config{URL: "https://ref.supabase.co", Key: "sb_publishable_x", Email: testEmail, Password: testPassword, Role: "kit_storage", Bucket: "kit"}
		change(&c)
		if _, err := New(c); err == nil {
			t.Errorf("%s was accepted", name)
		} else {
			private(t, name, err)
		}
	}
}
