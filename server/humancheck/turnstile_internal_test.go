package humancheck

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const secret, token = "very-hidden-key", "very-hidden-token"

// at is a Turnstile that asks srv.
func at(t *testing.T, srv *httptest.Server) *turnstile {
	t.Helper()
	c, err := NewTurnstile(secret, "app.example.com", "www.example.com")
	if err != nil {
		t.Fatal(err)
	}
	ts := c.(*turnstile)
	ts.url = srv.URL
	return ts
}

func TestTurnstile(t *testing.T) {
	for name, tc := range map[string]struct {
		status       int
		body         string
		passed, fail bool
		badKey       bool // the error is ErrSecretKey
	}{
		"passed":              {200, `{"success":true,"hostname":"app.example.com","action":"sign-up"}`, true, false, false},
		"second host":         {200, `{"success":true,"hostname":"WWW.example.com","action":"sign-up"}`, true, false, false},
		"another host":        {200, `{"success":true,"hostname":"evil.example","action":"sign-up"}`, false, false, false},
		"a host's suffix":     {200, `{"success":true,"hostname":"x.app.example.com","action":"sign-up"}`, false, false, false},
		"another form":        {200, `{"success":true,"hostname":"app.example.com","action":"reset"}`, false, false, false},
		"no action":           {200, `{"success":true,"hostname":"app.example.com"}`, false, false, false},
		"refused":             {200, `{"success":false,"error-codes":["invalid-input-response"]}`, false, false, false},
		"used before":         {200, `{"success":false,"error-codes":["timeout-or-duplicate"]}`, false, false, false},
		"wrong key":           {200, `{"success":false,"error-codes":["invalid-input-secret"]}`, false, true, true},
		"wrong key, 400":      {400, `{"success":false,"error-codes":["invalid-input-secret"]}`, false, true, true},
		"wrong key and token": {200, `{"success":false,"error-codes":["invalid-input-response","invalid-input-secret"]}`, false, true, true},
		"no key":              {200, `{"success":false,"error-codes":["missing-input-secret"]}`, false, true, true},
		"refused, 400":        {400, `{"success":false,"error-codes":["invalid-input-response"]}`, false, true, false},
		"bad request":         {200, `{"success":false,"error-codes":["bad-request"]}`, false, true, false},
		"Cloudflare's fault":  {200, `{"success":false,"error-codes":["internal-error"]}`, false, true, false},
		"server error":        {500, `{"success":true,"hostname":"app.example.com","action":"sign-up"}`, false, true, false},
		"not JSON":            {200, `<html>`, false, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			var sent url.Values
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.RawQuery != "" {
					t.Errorf("request = %s %s", r.Method, r.URL)
				}
				r.ParseForm()
				sent = r.PostForm
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			passed, err := at(t, srv).Check(context.Background(), "sign-up", token)
			if passed != tc.passed || (err != nil) != tc.fail {
				t.Errorf("Check = %v, %v", passed, err)
			}
			if errors.Is(err, ErrSecretKey) != tc.badKey {
				t.Errorf("Check = %v, want ErrSecretKey: %v", err, tc.badKey)
			}
			hidden(t, err)
			if len(sent) != 2 || sent.Get("secret") != secret || sent.Get("response") != token {
				t.Errorf("sent %v, want the key and the token only", sent)
			}
		})
	}
}

// hidden checks that an error that will be logged tells neither secret.
func hidden(t *testing.T, err error) {
	t.Helper()
	if err != nil && strings.Contains(err.Error(), "hidden") {
		t.Errorf("the error tells a secret: %v", err)
	}
}

func TestTurnstileDoesNotAskAboutNoToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("asked") }))
	defer srv.Close()
	for _, tok := range []string{"", strings.Repeat("x", maxToken+1)} {
		if passed, err := at(t, srv).Check(context.Background(), "sign-up", tok); passed || err != nil {
			t.Errorf("%d characters: %v, %v", len(tok), passed, err)
		}
	}
	if passed, err := at(t, srv).Check(context.Background(), "", token); passed || err == nil {
		t.Errorf("no action: %v, %v, want an error", passed, err)
	}
}

func TestTurnstileCannotAsk(t *testing.T) {
	stop := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop }))
	defer slow.Close()
	defer close(stop)
	ts := at(t, slow)
	if ts.client.Timeout != 5*time.Second {
		t.Errorf("timeout = %v", ts.client.Timeout)
	}
	ts.client.Timeout = 20 * time.Millisecond
	passed, err := ts.Check(context.Background(), "sign-up", token)
	if passed || err == nil || errors.Is(err, ErrSecretKey) {
		t.Errorf("no answer: %v, %v, want an error", passed, err)
	}
	hidden(t, err)

	// The secret key does not follow a redirect.
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("followed a redirect") }))
	defer other.Close()
	away := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer away.Close()
	if passed, err := at(t, away).Check(context.Background(), "sign-up", token); passed || err == nil {
		t.Errorf("a redirect: %v, %v, want an error", passed, err)
	}
}

func TestNewTurnstileChecksItsConfig(t *testing.T) {
	for name, tc := range map[string]struct {
		secret string
		hosts  []string
	}{
		"no key": {"", []string{"app.example.com"}}, "no host": {secret, nil}, "empty host": {secret, []string{""}},
		"an origin": {secret, []string{"https://app.example.com"}}, "a port": {secret, []string{"localhost:5173"}},
	} {
		if c, err := NewTurnstile(tc.secret, tc.hosts...); err == nil || c != nil {
			t.Errorf("%s: %v, %v, want an error and no Checker", name, c, err)
		} else {
			hidden(t, err)
		}
	}
}
