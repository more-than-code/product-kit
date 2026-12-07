package httpx_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/more-than-code/product-kit/server/httpx"
)

func TestHeaders(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/own" {
			w.Header().Set("Cache-Control", "max-age=60")
		}
	})
	h := httpx.Headers{
		NoStore: []string{"/api/", "/auth/", "/mcp", "/oauth/"},
		Private: []string{"/evidence/", "/api/files/"},
	}.Wrap(ok)
	for path, cache := range map[string]string{
		"/api":              "no-store",
		"/api/defects":      "no-store",
		"/apiary":           "",
		"/auth/google":      "no-store",
		"/mcp":              "no-store",
		"/mcp/uploads/1":    "",
		"/oauth/token":      "no-store",
		"/evidence/a/b.png": "private, no-store",
		"/api/files/1":      "private, no-store",
		"/":                 "",
		"/assets/app.js":    "",
		"/own":              "max-age=60",
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		hd := w.Header()
		if hd.Get("X-Content-Type-Options") != "nosniff" || hd.Get("X-Frame-Options") != "DENY" || hd.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s: fixed headers are %v", path, hd)
		}
		if got := hd.Get("Cache-Control"); got != cache {
			t.Errorf("%s: Cache-Control %q, want %q", path, got, cache)
		}
	}

	w := httptest.NewRecorder()
	httpx.Headers{Referrer: "same-origin"}.Wrap(ok).ServeHTTP(w, httptest.NewRequest("GET", "/api/x", nil))
	if w.Header().Get("Referrer-Policy") != "same-origin" || w.Header().Get("Cache-Control") != "" {
		t.Errorf("custom referrer, no paths: %v", w.Header())
	}
}

func TestRecorder(t *testing.T) {
	// A status, then a body.
	rec := httpx.NewRecorder(httptest.NewRecorder())
	if rec.Status() != 0 {
		t.Errorf("status before any write: %d", rec.Status())
	}
	rec.WriteHeader(http.StatusTeapot)
	rec.WriteHeader(http.StatusOK)
	io.WriteString(rec, "hello")
	io.WriteString(rec, ", world")
	if rec.Status() != http.StatusTeapot || rec.Bytes() != 12 {
		t.Errorf("got %d, %d bytes", rec.Status(), rec.Bytes())
	}
	// An informational status first is not the response's status.
	rec = httpx.NewRecorder(httptest.NewRecorder())
	rec.WriteHeader(http.StatusEarlyHints)
	rec.WriteHeader(http.StatusNotFound)
	if rec.Status() != http.StatusNotFound {
		t.Errorf("after 103 then 404: %d", rec.Status())
	}
	rec = httpx.NewRecorder(httptest.NewRecorder())
	rec.WriteHeader(http.StatusEarlyHints)
	io.WriteString(rec, "x")
	if rec.Status() != http.StatusOK {
		t.Errorf("after 103 then a body: %d", rec.Status())
	}
	// A body with no WriteHeader is a 200.
	rec = httpx.NewRecorder(httptest.NewRecorder())
	io.WriteString(rec, "x")
	if rec.Status() != http.StatusOK {
		t.Errorf("implicit status: %d", rec.Status())
	}
}

// A streaming handler behind the Recorder still flushes, through the Flusher
// interface and through http.ResponseController.
func TestRecorderKeepsStreaming(t *testing.T) {
	var rec *httpx.Recorder
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec = httpx.NewRecorder(w)
		io.WriteString(rec, "one\n")
		rec.Flush()
		io.WriteString(rec, "two\n")
		if err := http.NewResponseController(rec).Flush(); err != nil {
			t.Errorf("ResponseController.Flush: %v", err)
		}
	}))
	defer srv.Close()
	res, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(body) != "one\ntwo\n" || rec.Bytes() != 8 || rec.Status() != http.StatusOK {
		t.Errorf("body %q, %d bytes, status %d", body, rec.Bytes(), rec.Status())
	}
	var _ http.Flusher = rec
}
