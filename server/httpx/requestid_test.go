package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/more-than-code/product-kit/server/httpx"
)

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestRequestID(t *testing.T) {
	var inCtx string
	h := httpx.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inCtx = httpx.RequestIDFrom(r.Context())
	}))
	seen := map[string]bool{}
	for range 50 {
		req := httptest.NewRequest("GET", "/api/x", nil)
		req.Header.Set("X-Request-Id", "client-chosen")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		id := w.Header().Get("X-Request-Id")
		if !uuidV4.MatchString(id) {
			t.Fatalf("id %q is not a UUIDv4", id)
		}
		if inCtx != id {
			t.Fatalf("context id %q, header %q", inCtx, id)
		}
		if seen[id] {
			t.Fatalf("id %q repeated", id)
		}
		seen[id] = true
	}
}

func TestRequestIDFromWithoutMiddleware(t *testing.T) {
	if id := httpx.RequestIDFrom(httptest.NewRequest("GET", "/", nil).Context()); id != "" {
		t.Fatalf("got %q", id)
	}
}
