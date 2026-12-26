package call

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/speech"
)

func do(t *testing.T, h http.HandlerFunc) ([]byte, error) {
	t.Helper()
	srv := httptest.NewServer(h)
	defer srv.Close()
	c, err := New("OpenAI", srv.URL, "", "Authorization", "Bearer ", "k", nil)
	if err != nil {
		t.Fatal(err)
	}
	return c.Do(t.Context(), http.MethodGet, "/", nil, nil)
}

func TestAnswerLimit(t *testing.T) {
	send := func(n int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.Write(bytes.Repeat([]byte("a"), n)) }
	}
	if out, err := do(t, send(maxAnswer)); err != nil || len(out) != maxAnswer {
		t.Errorf("the longest answer: %d bytes, %v", len(out), err)
	}
	if out, err := do(t, send(maxAnswer+1)); err == nil || out != nil {
		t.Errorf("a longer one: %d bytes, %v", len(out), err)
	}
}

func TestCutOffAnswer(t *testing.T) {
	out, err := do(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write([]byte("half"))
	})
	if err == nil || out != nil || errors.Is(err, speech.ErrRefused) {
		t.Errorf("%q %v", out, err)
	}
}

func TestRefusal(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		body   string
		code   string
		key    bool
	}{
		{"OpenAI's code", 401, `{"error":{"code":"invalid_api_key","type":"invalid_request_error"}}`, "invalid_api_key", true},
		{"OpenAI's type without a code", 500, `{"error":{"code":null,"type":"server_error"}}`, "server_error", false},
		{"a key that may not", 403, `{"error":{"code":403,"status":"PERMISSION_DENIED"}}`, "PERMISSION_DENIED", true},
		{"Google's reason", 400, `{"error":{"code":400,"status":"INVALID_ARGUMENT","details":[{},{"reason":"API_KEY_INVALID"}]}}`, "API_KEY_INVALID", true},
		{"Google's status without a reason", 400, `{"error":{"code":400,"status":"INVALID_ARGUMENT"}}`, "INVALID_ARGUMENT", false},
		{"a sentence is no code", 400, `{"error":{"code":"you said: hello","type":"bad_request"}}`, "bad_request", false},
		{"nor is a long word", 400, `{"error":{"code":"` + strings.Repeat("a", 65) + `"}}`, "", false},
		{"Azure's code", 401, `{"error":{"code":"401","message":"Access denied"}}`, "401", true},
		{"not JSON", 502, `<html>k</html>`, "", false},
	} {
		_, err := do(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			w.Write([]byte(c.body))
		})
		var r *speech.Refusal
		if !errors.As(err, &r) || *r != (speech.Refusal{Service: "OpenAI", Status: c.status, Code: c.code, Key: c.key}) {
			t.Errorf("%s: %+v", c.name, err)
		}
	}
}

func TestNew(t *testing.T) {
	c, err := New("Google", "", "https://example.com/", "X", "", "k", nil)
	if err != nil || c.http.Timeout != 5*time.Minute || c.base != "https://example.com" {
		t.Errorf("%+v %v", c, err)
	}
	if c, _ := New("Google", "", "https://example.com", "X", "", "k", &http.Client{Timeout: time.Second}); c.http.Timeout != time.Second {
		t.Error("the product's own time limit is lost")
	}
	if _, err := New("Google", "https://example.com/#part", "", "X", "", "k", nil); err == nil {
		t.Error("a fragment in the address")
	}
}
