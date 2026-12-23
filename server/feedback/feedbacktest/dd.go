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
	"strings"
	"sync"
	"testing"

	"github.com/more-than-code/product-kit/server/feedback"
)

// DD is a stand-in for Defect Drainer's intake push v1 on a loopback address, so no report leaves
// the machine. It takes JSON, and a form for a report with pictures. A new Idempotency-Key answers
// 202 with an item id and a report code made from the key; a key seen before answers 200 with the
// same two; a wrong token answers 401.
//
// It also takes additions to a report it filed, its delete, the check for a similar item, which
// finds what Similar says, and the list of approved lines, which Approved sets.
type DD struct {
	URL   string
	Token string // the token it accepts

	mu     sync.Mutex
	answer http.HandlerFunc
	filed  map[string]string // the item of each report's key, "" once joined
	added  map[string]bool   // the keys of additions
	gone   map[string]bool   // deleted reports, by key
	match  [2]string         // the id and summary the check finds
	lines  []feedback.Summary
	posts  []Post
}

// Post is one request DD got, refused ones too.
type Post struct {
	Path                            string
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
	d := &DD{Token: "dd_ing_test", filed: map[string]string{}, added: map[string]bool{}, gone: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/intake/json", d.intake)
	mux.HandleFunc("POST /api/intake", d.intake)
	mux.HandleFunc("POST /api/intake/reports/additions", d.intake)
	mux.HandleFunc("POST /api/intake/reports/delete", d.intake)
	mux.HandleFunc("POST /api/intake/check", d.intake)
	mux.HandleFunc("POST /api/intake/summaries", d.intake)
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

// Similar makes the check find an open item: matchID is its code for "Me too", and summary its
// approved line, or "". With matchID "" the check finds nothing, and earlier codes no longer hold.
func (d *DD) Similar(matchID, summary string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.match = [2]string{matchID, summary}
}

// Approved sets the lines that anyone who uses the product may read, the newest item's first.
func (d *DD) Approved(lines ...feedback.Summary) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lines = lines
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
	p := Post{Path: r.URL.Path, Key: r.Header.Get("Idempotency-Key"), Authorization: r.Header.Get("Authorization"), ContentType: r.Header.Get("Content-Type"), Body: body}
	valid, refusal := json.Valid(body), "invalid_json"
	if r.URL.Path == "/api/intake" || strings.HasPrefix(p.ContentType, "multipart/") {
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
	status, answered := d.take(p)
	reply(w, status, answered)
}

// take does what Defect Drainer does with a valid request.
func (d *DD) take(p Post) (int, map[string]any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	field := func(name string) string {
		if p.Fields != nil {
			return p.Fields[name]
		}
		var body map[string]any
		_ = json.Unmarshal(p.Body, &body)
		s, _ := body[name].(string)
		return s
	}
	refuse := func(status int, code string) (int, map[string]any) { return status, map[string]any{"error": code} }
	report := field("report_key")
	_, known := d.filed[report]
	switch p.Path {
	case "/api/intake/check":
		switch {
		case d.match[0] == "":
			return http.StatusOK, map[string]any{"match": "none"}
		case d.match[1] == "":
			return http.StatusOK, map[string]any{"match": "exists", "match_id": d.match[0]}
		}
		return http.StatusOK, map[string]any{"match": "summary", "match_id": d.match[0], "summary": d.match[1]}
	case "/api/intake/summaries":
		kind := field("kind")
		list := []any{}
		for _, l := range d.lines {
			if kind == "" || kind == l.Kind {
				list = append(list, map[string]any{"kind": l.Kind, "summary": l.Line})
			}
		}
		return http.StatusOK, map[string]any{"summaries": list}
	case "/api/intake/reports/delete":
		if !known {
			return refuse(http.StatusConflict, "report_unknown")
		}
		d.gone[report] = true
		if d.filed[report] == "" { // the item is another report's too
			return http.StatusOK, map[string]any{"result": "erased"}
		}
		return http.StatusOK, map[string]any{"result": "removed"}
	case "/api/intake/reports/additions":
		switch {
		case !known || d.gone[report]:
			return refuse(http.StatusConflict, "report_unknown")
		case p.Key == "":
			return refuse(http.StatusBadRequest, "invalid_idempotency_key")
		case field("note") == "" && len(p.Pictures) == 0:
			return refuse(http.StatusBadRequest, "invalid_addition")
		}
		answer := map[string]any{"addition": map[string]any{"id": "add-1", "created_at": "2026-01-02T03:04:05Z"}}
		if d.added[p.Key] {
			answer["duplicate"] = true
			return http.StatusOK, answer
		}
		d.added[p.Key] = true
		return http.StatusCreated, answer
	}
	if d.gone[p.Key] {
		return refuse(http.StatusGone, "report_deleted")
	}
	item, seen := d.filed[p.Key]
	if !seen {
		item = ItemID(p.Key)
		if id := field("match_id"); id != "" {
			switch {
			case p.Key == "":
				return refuse(http.StatusBadRequest, "invalid_idempotency_key")
			case id != d.match[0]:
				return refuse(http.StatusConflict, "match_gone")
			}
			item = ""
		}
		d.filed[p.Key] = item
	}
	answer := map[string]any{"report_ref": Reference(p.Key)}
	if item == "" {
		answer["joined"] = true
	} else {
		answer["job"] = map[string]any{"id": "job-1", "defectId": item}
	}
	if seen {
		answer["duplicate"] = true
		return http.StatusOK, answer
	}
	return http.StatusAccepted, answer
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
			return err == io.EOF && (p.Path != "/api/intake" || json.Valid([]byte(p.Fields["context"])))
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
