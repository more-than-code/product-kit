package mail_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/mail"
	"github.com/more-than-code/product-kit/server/mail/mailtest"
)

const (
	addr = "learner@example.com"
	link = "https://app.example.com/verify-email#t=secret-token"
	key  = "re_test_key"
)

func msg() mail.Message {
	return mail.Message{To: addr, Subject: "Confirm your email", Text: "Open " + link, HTML: "<a href=\"" + link + "\">Confirm</a>"}
}

func TestNewResendNotConfigured(t *testing.T) {
	for _, c := range []mail.Config{
		{},
		{APIKey: key},
		{From: "no-reply@example.com"},
		{APIKey: "  ", From: "no-reply@example.com"},
		{APIKey: key, From: " \t"},
	} {
		if _, err := mail.NewResend(c); !errors.Is(err, mail.ErrNotConfigured) {
			t.Errorf("NewResend(%+v) = %v, want ErrNotConfigured", c, err)
		}
	}
}

func TestResendSendsOneMessage(t *testing.T) {
	var got map[string]any
	var auth, ctype, method string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, auth, ctype = r.Method, r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &got); err != nil {
			t.Errorf("body is not JSON: %v", err)
		}
		_, _ = w.Write([]byte(`{"id":"abc"}`))
	}))
	defer srv.Close()

	s, err := mail.NewResend(mail.Config{APIKey: " " + key + " ", From: "Tutored <no-reply@example.com>", ReplyTo: "help@example.com", Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send(context.Background(), msg()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if method != http.MethodPost || auth != "Bearer "+key || ctype != "application/json" {
		t.Errorf("request: %s, auth %q, type %q", method, auth, ctype)
	}
	want := map[string]any{
		"from":     "Tutored <no-reply@example.com>",
		"to":       []any{addr},
		"reply_to": "help@example.com",
		"subject":  "Confirm your email",
		"text":     msg().Text,
		"html":     msg().HTML,
	}
	for k, v := range want {
		if gb, _ := json.Marshal(got[k]); string(gb) != mustJSON(v) {
			t.Errorf("%s = %s, want %s", k, gb, mustJSON(v))
		}
	}
	if len(got) != len(want) {
		t.Errorf("body has %d fields, want %d: %v", len(got), len(want), got)
	}
}

func TestResendOmitsEmptyReplyToAndHTML(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
	}))
	defer srv.Close()
	s, _ := mail.NewResend(mail.Config{APIKey: key, From: "no-reply@example.com", Endpoint: srv.URL})
	m := msg()
	m.HTML = ""
	if err := s.Send(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["reply_to"]; ok {
		t.Error("reply_to sent when not configured")
	}
	if _, ok := got["html"]; ok {
		t.Error("html sent when empty")
	}
}

func TestResendRefusalSaysOnlyTheStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"Invalid to: ` + addr + `"}`))
	}))
	defer srv.Close()
	s, _ := mail.NewResend(mail.Config{APIKey: key, From: "no-reply@example.com", Endpoint: srv.URL})
	err := s.Send(context.Background(), msg())
	var se *mail.StatusError
	if !errors.As(err, &se) || se.Status != http.StatusUnprocessableEntity {
		t.Fatalf("Send = %v, want StatusError 422", err)
	}
	noSecrets(t, err)
}

func TestResendTransportErrorHasNoSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	s, _ := mail.NewResend(mail.Config{APIKey: key, From: "no-reply@example.com", Endpoint: url})
	err := s.Send(context.Background(), msg())
	if err == nil {
		t.Fatal("Send to a closed server succeeded")
	}
	noSecrets(t, err)
}

func TestResendTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	s, _ := mail.NewResend(mail.Config{APIKey: key, From: "no-reply@example.com", Endpoint: srv.URL, Timeout: 50 * time.Millisecond})
	start := time.Now()
	err := s.Send(context.Background(), msg())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Send = %v, want deadline exceeded", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("timeout not applied")
	}
	noSecrets(t, err)
}

func TestInvalidMessagesAreNotSent(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	defer srv.Close()
	s, _ := mail.NewResend(mail.Config{APIKey: key, From: "no-reply@example.com", Endpoint: srv.URL})
	bad := []func(*mail.Message){
		func(m *mail.Message) { m.To = "" },
		func(m *mail.Message) { m.To = "a@example.com, b@example.com" },
		func(m *mail.Message) { m.To = "a@example.com\r\nBcc: b@example.com" },
		func(m *mail.Message) { m.To = "Name <a@example.com>" },
		func(m *mail.Message) { m.To = "no-at-sign" },
		func(m *mail.Message) { m.To = "<a@example.com>" },
		func(m *mail.Message) { m.To = "\"a\"@example.com" },
		func(m *mail.Message) { m.To = strings.Repeat("a", 1000) + "@example.com" },
		func(m *mail.Message) { m.Subject = " " },
		func(m *mail.Message) { m.Subject = "Hi\nBcc: x@example.com" },
		func(m *mail.Message) { m.Text = "" },
	}
	for i, f := range bad {
		m := msg()
		f(&m)
		if err := s.Send(context.Background(), m); !errors.Is(err, mail.ErrInvalid) {
			t.Errorf("case %d: Send = %v, want ErrInvalid", i, err)
		}
	}
	if calls != 0 {
		t.Errorf("provider called %d times for invalid messages", calls)
	}
}

func TestRecorder(t *testing.T) {
	var r mailtest.Recorder
	var s mail.Sender = &r
	if _, ok := r.Last(); ok {
		t.Fatal("Last on an empty recorder")
	}
	if err := s.Send(context.Background(), msg()); err != nil {
		t.Fatal(err)
	}
	if err := s.Send(context.Background(), mail.Message{}); !errors.Is(err, mail.ErrInvalid) {
		t.Errorf("invalid message: %v", err)
	}
	r.Err = errors.New("down")
	if err := s.Send(context.Background(), msg()); err == nil {
		t.Error("Err not returned")
	}
	sent := r.Sent()
	if len(sent) != 1 || sent[0] != msg() {
		t.Fatalf("Sent = %+v", sent)
	}
	if last, ok := r.Last(); !ok || last.To != addr {
		t.Errorf("Last = %+v, %v", last, ok)
	}
}

func noSecrets(t *testing.T, err error) {
	t.Helper()
	for _, s := range []string{addr, link, key, "secret-token"} {
		if strings.Contains(err.Error(), s) {
			t.Errorf("error %q contains %q", err, s)
		}
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
