// Package httpx holds the small pieces every product's HTTP server wraps
// around its routes: the fixed safety headers of a response, a response
// writer that records the status and size, the access log built on it, an
// opt-in request id, and the JSON answer writers of the family's answer
// shape (docs/api-answers.md).
package httpx

import (
	"net/http"
	"strings"
)

// Headers are the safety headers a product sets on every response. The zero
// value sets X-Content-Type-Options: nosniff, X-Frame-Options: DENY and
// Referrer-Policy: no-referrer, and no Cache-Control. A page's
// Content-Security-Policy is package console's.
type Headers struct {
	// Referrer is the Referrer-Policy value; empty means "no-referrer".
	Referrer string
	// NoStore are the paths answered with "Cache-Control: no-store": API,
	// sign-in and token routes, whose answers no cache may keep. An entry
	// that ends in "/" matches every path under it and the path without the
	// slash ("/api/" matches "/api" and "/api/x"); any other entry matches
	// that path only ("/mcp").
	NoStore []string
	// Private are the paths answered with "Cache-Control: private,
	// no-store": signed-in data that looks like a static file, which a CDN
	// in front would otherwise cache by its extension. Matched as NoStore,
	// and checked first.
	Private []string
}

// Wrap sets the headers before h runs, so h can still replace one.
func (o Headers) Wrap(h http.Handler) http.Handler {
	referrer := o.Referrer
	if referrer == "" {
		referrer = "no-referrer"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Referrer-Policy", referrer)
		switch p := r.URL.Path; {
		case matches(o.Private, p):
			hd.Set("Cache-Control", "private, no-store")
		case matches(o.NoStore, p):
			hd.Set("Cache-Control", "no-store")
		}
		h.ServeHTTP(w, r)
	})
}

func matches(entries []string, path string) bool {
	for _, e := range entries {
		if e == path {
			return true
		}
		if strings.HasSuffix(e, "/") && (strings.HasPrefix(path, e) || path == strings.TrimSuffix(e, "/")) {
			return true
		}
	}
	return false
}

// Recorder is a ResponseWriter that records the status and counts the body
// bytes written through it. Wrap the writer, serve, then read Status and
// Bytes. It keeps streaming working: Flush is passed on, and Unwrap lets
// http.ResponseController reach the underlying writer.
type Recorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

// NewRecorder wraps w.
func NewRecorder(w http.ResponseWriter) *Recorder { return &Recorder{ResponseWriter: w} }

// Status is the status sent: the first WriteHeader's of 200 or more, 200
// once the body is written without one, and 0 while nothing has been
// written.
func (w *Recorder) Status() int { return w.status }

// Bytes is the number of body bytes written.
func (w *Recorder) Bytes() int64 { return w.bytes }

// WriteHeader records the first final status and passes every call on. An
// informational status sent first (103 Early Hints) is not the response's.
func (w *Recorder) WriteHeader(code int) {
	if w.status == 0 && code >= 200 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write counts the bytes the underlying writer took.
func (w *Recorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *Recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush passes a flush on when the underlying writer can flush.
func (w *Recorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
