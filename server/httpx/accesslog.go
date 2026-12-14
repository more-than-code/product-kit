package httpx

import (
	"log/slog"
	"net/http"
	"time"
)

// LogOptions shapes AccessLog's line. The zero value logs the fixed fields
// only.
type LogOptions struct {
	// Message is the line's message; empty means "request".
	Message string
	// Skip, when it returns true, writes no line for the request: a worker
	// socket that logs its own connection, or a health check.
	Skip func(r *http.Request) bool
	// Fields adds the product's own attributes after the fixed ones, read
	// when the request is done: a client address, database counts. It must
	// never add a path, query, header, cookie or body.
	Fields func(r *http.Request, rec *Recorder) []slog.Attr
}

// AccessLog writes one line per request at Info level, when the request is
// done:
//
//	msg=request method=GET route="GET /api/items/{id}" status=200 ms=12 request_id=…
//
// method is one of the methods net/http names (GET, HEAD, POST, PUT, PATCH,
// DELETE, CONNECT, OPTIONS, TRACE) and "other" for any other token, so a
// client cannot choose the field's text or make it long.
//
// route is the pattern the http.ServeMux matched (r.Pattern), never the path
// or its query, and "-" when no pattern matched; request_id is present only
// under RequestID. Headers, cookies and bodies are never logged. A handler
// that panics before writing is logged as 500; AccessLog does not recover
// the panic.
//
// The ServeMux sets r.Pattern on the request it is given, so wrap the mux (or
// a single route's handler) directly: a middleware between them that calls
// r.WithContext hides the pattern from this log. Middleware that adds to the
// context, RequestID included, goes outside AccessLog.
func AccessLog(logger *slog.Logger, o LogOptions) func(http.Handler) http.Handler {
	msg := o.Message
	if msg == "" {
		msg = "request"
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if o.Skip != nil && o.Skip(r) {
				next.ServeHTTP(w, r)
				return
			}
			start := time.Now()
			rec := NewRecorder(w)
			returned := false
			defer func() {
				status := rec.Status()
				switch {
				case status != 0:
				case returned:
					status = http.StatusOK // net/http sends 200 for an empty answer
				default:
					// The handler panicked before writing: the line
					// still goes out, as a 500, and the panic goes on.
					status = http.StatusInternalServerError
				}
				route := r.Pattern
				if route == "" {
					route = "-"
				}
				attrs := []slog.Attr{
					slog.String("method", logMethod(r.Method)),
					slog.String("route", route),
					slog.Int("status", status),
					slog.Int64("ms", time.Since(start).Milliseconds()),
				}
				if id := RequestIDFrom(r.Context()); id != "" {
					attrs = append(attrs, slog.String("request_id", id))
				}
				if o.Fields != nil {
					attrs = append(attrs, o.Fields(r, rec)...)
				}
				logger.LogAttrs(r.Context(), slog.LevelInfo, msg, attrs...)
			}()
			next.ServeHTTP(rec, r)
			returned = true
		})
	}
}

// logMethod returns m when it is a method net/http names, else "other".
func logMethod(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodConnect,
		http.MethodOptions, http.MethodTrace:
		return m
	}
	return "other"
}
