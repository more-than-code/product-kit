package feedbacktest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

// DD is a stand-in for Defect Drainer's intake push v1 on a loopback address, so no report leaves
// the machine. A new Idempotency-Key answers 202 with an item id made from the key; a key seen
// before answers 200 with the same item; a wrong token answers 401.
type DD struct {
	URL   string
	Token string // the token it accepts

	mu     sync.Mutex
	answer http.HandlerFunc
	filed  map[string]bool
	posts  []Post
}

// Post is one request DD got, refused ones too.
type Post struct {
	Key, Authorization, ContentType string
	Body                            []byte
}

// NewDD starts a DD that stops when the test ends.
func NewDD(t testing.TB) *DD {
	d := &DD{Token: "dd_ing_test", filed: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/intake/json", d.intake)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	d.URL = srv.URL
	return d
}

// Answer makes h answer the next requests with the right token; nil goes back to filing them.
func (d *DD) Answer(h http.HandlerFunc) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.answer = h
}

// Posts are the requests so far, oldest first.
func (d *DD) Posts() []Post {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.posts)
}

// ItemID is the item DD files for a key.
func ItemID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "DEF-test-" + hex.EncodeToString(sum[:6])
}

func (d *DD) intake(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	p := Post{Key: r.Header.Get("Idempotency-Key"), Authorization: r.Header.Get("Authorization"), ContentType: r.Header.Get("Content-Type"), Body: body}
	d.mu.Lock()
	d.posts = append(d.posts, p)
	answer := d.answer
	d.mu.Unlock()
	switch {
	case p.Authorization != "Bearer "+d.Token:
		reply(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	case answer != nil:
		answer(w, r)
		return
	case !json.Valid(body):
		reply(w, http.StatusBadRequest, map[string]any{"error": "invalid_json"})
		return
	}
	d.mu.Lock()
	seen := d.filed[p.Key]
	d.filed[p.Key] = true
	d.mu.Unlock()
	job := map[string]any{"id": "job-1", "defectId": ItemID(p.Key)}
	if seen {
		reply(w, http.StatusOK, map[string]any{"job": job, "duplicate": true})
		return
	}
	reply(w, http.StatusAccepted, map[string]any{"job": job})
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
