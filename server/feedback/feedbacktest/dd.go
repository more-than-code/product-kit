package feedbacktest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

// DD is a stand-in for Defect Drainer's intake push v1 on a loopback address, so no report leaves
// the machine. It takes JSON, and a form for a report with pictures. A new Idempotency-Key answers
// 202 with an item id and a report code made from the key; a key seen before answers 200 with the
// same two; a wrong token answers 401.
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
	// Fields and Pictures are what a form held; nil for JSON.
	Fields   map[string]string
	Pictures []Picture
}

// Picture is one file DD got.
type Picture struct {
	Name string
	Data []byte
}

// NewDD starts a DD that stops when the test ends.
func NewDD(t testing.TB) *DD {
	d := &DD{Token: "dd_ing_test", filed: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/intake/json", d.intake)
	mux.HandleFunc("POST /api/intake", d.intake)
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

// Reference is the code DD gives the report with this key. The real one is random.
func Reference(key string) string {
	const digits = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	sum := sha256.Sum256([]byte("reference " + key))
	code := make([]byte, 8)
	for i := range code {
		code[i] = digits[sum[i]%32]
	}
	return string(code[:4]) + "-" + string(code[4:])
}

func (d *DD) intake(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	p := Post{Key: r.Header.Get("Idempotency-Key"), Authorization: r.Header.Get("Authorization"), ContentType: r.Header.Get("Content-Type"), Body: body}
	valid, refusal := json.Valid(body), "invalid_json"
	if r.URL.Path == "/api/intake" {
		valid, refusal = p.readForm(), "invalid_multipart"
	}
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
	case !valid:
		reply(w, http.StatusBadRequest, map[string]any{"error": refusal})
		return
	}
	d.mu.Lock()
	seen := d.filed[p.Key]
	d.filed[p.Key] = true
	d.mu.Unlock()
	job := map[string]any{"id": "job-1", "defectId": ItemID(p.Key)}
	answered := map[string]any{"job": job, "report_ref": Reference(p.Key)}
	if seen {
		answered["duplicate"] = true
		reply(w, http.StatusOK, answered)
		return
	}
	reply(w, http.StatusAccepted, answered)
}

// readForm fills in Fields and Pictures, and says whether the body is a form Defect Drainer takes.
func (p *Post) readForm() bool {
	_, params, err := mime.ParseMediaType(p.ContentType)
	if err != nil || len(p.Body) > 32<<20 {
		return false
	}
	p.Fields = map[string]string{}
	for form := multipart.NewReader(bytes.NewReader(p.Body), params["boundary"]); ; {
		part, err := form.NextPart()
		if err != nil {
			return err == io.EOF && json.Valid([]byte(p.Fields["context"]))
		}
		data, err := io.ReadAll(part)
		if err != nil {
			return false
		}
		if part.FileName() == "" {
			p.Fields[part.FormName()] = string(data)
		} else {
			p.Pictures = append(p.Pictures, Picture{part.FileName(), data})
		}
	}
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
