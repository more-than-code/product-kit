package httpx_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/more-than-code/product-kit/server/httpx"
)

func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("line %q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

func testMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", nil)
	})
	mux.HandleFunc("POST /api/items", func(w http.ResponseWriter, r *http.Request) {})
	return mux
}

func TestAccessLog(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	h := httpx.RequestID(httpx.AccessLog(logger, httpx.LogOptions{})(testMux()))

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/items/secret-id?token=qwerty-zz", nil)
	req.Header.Set("Cookie", "s=cookie-value")
	h.ServeHTTP(w, req)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/items", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/nowhere", nil))

	lines := logLines(t, &buf)
	if len(lines) != 3 {
		t.Fatalf("%d lines: %s", len(lines), buf.String())
	}
	first := lines[0]
	for k, want := range map[string]any{"msg": "request", "level": "INFO", "method": "GET", "route": "GET /api/items/{id}", "status": float64(404), "request_id": w.Header().Get("X-Request-Id")} {
		if first[k] != want {
			t.Errorf("%s = %v, want %v", k, first[k], want)
		}
	}
	if _, ok := first["ms"].(float64); !ok {
		t.Errorf("ms missing: %v", first)
	}
	for _, leak := range []string{"secret-id", "token", "qwerty-zz", "cookie-value"} {
		if strings.Contains(buf.String(), leak) {
			t.Errorf("log holds %q: %s", leak, buf.String())
		}
	}
	if lines[1]["status"] != float64(200) || lines[1]["route"] != "POST /api/items" {
		t.Errorf("nothing-written line: %v", lines[1])
	}
	if lines[2]["route"] != "-" || lines[2]["status"] != float64(404) {
		t.Errorf("unmatched line: %v", lines[2])
	}
}

func TestAccessLogWithoutRequestID(t *testing.T) {
	var buf bytes.Buffer
	h := httpx.AccessLog(slog.New(slog.NewJSONHandler(&buf, nil)), httpx.LogOptions{})(testMux())
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/items", nil))
	line := logLines(t, &buf)[0]
	if _, ok := line["request_id"]; ok {
		t.Fatalf("request_id without RequestID: %v", line)
	}
}

func TestAccessLogOptions(t *testing.T) {
	var buf bytes.Buffer
	h := httpx.AccessLog(slog.New(slog.NewJSONHandler(&buf, nil)), httpx.LogOptions{
		Message: "http",
		Skip:    func(r *http.Request) bool { return r.URL.Path == "/healthz" },
		Fields: func(r *http.Request, rec *httpx.Recorder) []slog.Attr {
			return []slog.Attr{slog.Int64("bytes", rec.Bytes()), slog.String("ip", "203.0.113.7")}
		},
	})(testMux())
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/healthz", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/items/1", nil))
	lines := logLines(t, &buf)
	if len(lines) != 1 {
		t.Fatalf("%d lines: %s", len(lines), buf.String())
	}
	l := lines[0]
	if l["msg"] != "http" || l["ip"] != "203.0.113.7" || l["bytes"] != float64(len("{\"error\":\"not_found\"}\n")) {
		t.Fatalf("line %v", l)
	}
}

// A single route's handler wrapped inside HandleFunc sees the pattern too.
func TestAccessLogPerRoute(t *testing.T) {
	var buf bytes.Buffer
	log := httpx.AccessLog(slog.New(slog.NewJSONHandler(&buf, nil)), httpx.LogOptions{})
	mux := http.NewServeMux()
	mux.Handle("DELETE /api/items/{id}", log(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("DELETE", "/api/items/7", nil))
	l := logLines(t, &buf)[0]
	if l["route"] != "DELETE /api/items/{id}" || l["status"] != float64(204) {
		t.Fatalf("line %v", l)
	}
}

// Streaming still works through the log's recorder.
func TestAccessLogKeepsFlush(t *testing.T) {
	h := httpx.AccessLog(slog.New(slog.DiscardHandler), httpx.LogOptions{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("flush: %v", err)
		}
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if !w.Flushed {
		t.Fatal("not flushed")
	}
}

func TestAccessLogPanic(t *testing.T) {
	var buf bytes.Buffer
	h := httpx.AccessLog(slog.New(slog.NewJSONHandler(&buf, nil)), httpx.LogOptions{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed")
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	}()
	if l := logLines(t, &buf)[0]; l["status"] != float64(500) {
		t.Fatalf("line %v", l)
	}
}

func TestAccessLogMethod(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	h := httpx.AccessLog(logger, httpx.LogOptions{})(testMux())
	long := strings.Repeat("A", 100000)
	for _, m := range []string{"DELETE", "PATCH", "PROPFIND", "get", long} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(m, "/api/items", nil))
	}
	want := []string{"DELETE", "PATCH", "other", "other", "other"}
	lines := logLines(t, &buf)
	if len(lines) != len(want) {
		t.Fatalf("%d lines: %s", len(lines), buf.String())
	}
	for i, l := range lines {
		if l["method"] != want[i] {
			t.Errorf("line %d method = %v, want %s", i, l["method"], want[i])
		}
	}
	if buf.Len() > 2000 {
		t.Errorf("log is %d bytes; the method must not reach it", buf.Len())
	}
}
