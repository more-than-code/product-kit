package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/more-than-code/product-kit/server/httpx"
)

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"id": "a1"})
	if w.Code != http.StatusCreated {
		t.Fatalf("status %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("content type %q", ct)
	}
	if got := w.Body.String(); got != "{\"id\":\"a1\"}\n" {
		t.Fatalf("body %q", got)
	}
}

func TestWriteError(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		code   string
		fields map[string]any
		want   string
	}{
		{"code only", http.StatusNotFound, "not_found", nil, `{"error":"not_found"}`},
		{"extra fields", http.StatusTooManyRequests, "rate_limited", map[string]any{"resetsAt": "2026-12-07T13:00:00Z"}, `{"error":"rate_limited","resetsAt":"2026-12-07T13:00:00Z"}`},
		{"code wins", http.StatusBadRequest, "invalid_input", map[string]any{"error": "other", "field": "name"}, `{"error":"invalid_input","field":"name"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			httpx.WriteError(w, c.status, c.code, c.fields)
			if w.Code != c.status {
				t.Fatalf("status %d", w.Code)
			}
			if got := w.Body.String(); got != c.want+"\n" {
				t.Fatalf("body %q, want %q", got, c.want)
			}
		})
	}
}

func TestWriteErrorKeepsCallerFields(t *testing.T) {
	fields := map[string]any{"error": "mine"}
	httpx.WriteError(httptest.NewRecorder(), http.StatusBadRequest, "invalid_input", fields)
	if fields["error"] != "mine" {
		t.Fatal("WriteError changed the caller's map")
	}
}
