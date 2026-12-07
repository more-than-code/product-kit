package httpx

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
)

// RequestIDHeader is the response header that carries the request id.
const RequestIDHeader = "X-Request-Id"

type requestIDKey struct{}

// RequestID gives every request a new id: a random UUID (version 4), set as
// the X-Request-Id response header and put in the request's context, where
// RequestIDFrom reads it. An id the client sends is ignored, so a log line or
// a stored row can trust it. It is opt-in: a product that sends no id leaves
// it out.
//
// Put it outside AccessLog, so the log line carries the id:
//
//	h := httpx.RequestID(httpx.AccessLog(logger, httpx.LogOptions{})(mux))
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID()
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// RequestIDFrom returns the id RequestID put in ctx, or "" when there is none.
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// newRequestID returns a random UUID, version 4, in its lower-case text form.
func newRequestID() string {
	var b [16]byte
	rand.Read(b[:]) // never fails (crypto/rand, Go 1.24+)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
