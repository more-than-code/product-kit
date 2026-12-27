package uploadlink

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"regexp"
	"time"

	"github.com/more-than-code/product-kit/server/clientip"
	"github.com/more-than-code/product-kit/server/httpx"
	"github.com/more-than-code/product-kit/server/ratelimit"
)

// busyWait is what a sender waits when this process reads its limit of files.
const busyWait = 5 * time.Second

// refusedTime is how long a refused sender may still hold the connection.
// Go reads the rest of a small body before it sends the answer.
const refusedTime = 2 * time.Second

// nameRe has no leading dot, so no name is a hidden file, "." or "..".
var nameRe = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,127}$`)

var (
	errSlow = errors.New("uploadlink: the file took too long to arrive")
	errCut  = errors.New("uploadlink: the file did not arrive whole")
)

// Refusal is an answer of the product's own to a file it does not take.
type Refusal struct {
	Status int            // 400 to 599
	Code   string         // snake_case, such as "unsupported_type"
	Fields map[string]any // more members of the answer; may be nil
}

func (r *Refusal) Error() string { return fmt.Sprintf("uploadlink: refused, %d %s", r.Status, r.Code) }

// File is one file on its way in. It is read once, from its start to its end.
type File struct {
	// Name is what the sender called it: letters, digits, dot, dash and
	// underscore, 128 at most, with no dot in front. Look the product's own
	// record up by it, and do not make a path of it.
	Name string
	// Size is the size the sender stated. A file that turns out shorter ends
	// in an error.
	Size int64
	// Link is the link it was sent to.
	Link Claims

	body io.Reader
	sum  hash.Hash
	read int64
	err  error // io.EOF once the file is whole
}

// Read is io.Reader. It answers io.EOF only for a whole file: a sender that
// stops early or is too slow gives another error, and nothing of that file
// may be kept.
func (f *File) Read(p []byte) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	n, err := f.body.Read(p)
	f.sum.Write(p[:n])
	f.read += int64(n)
	switch {
	case f.read == f.Size && (err == nil || errors.Is(err, io.EOF)):
		// Without waiting for the end to be told: HTTP/2 may tell it apart
		// from the last bytes, and a reader of exactly Size bytes never asks.
		f.err = io.EOF
	case err == nil:
	case errors.Is(err, os.ErrDeadlineExceeded):
		f.err = errSlow
	default:
		f.err = errCut
	}
	return n, f.err
}

// Bytes reads the whole file into memory.
func (f *File) Bytes() ([]byte, error) { return io.ReadAll(f) }

// SHA256 is the file's hash in hex. It is an error before the file was read
// to its end.
func (f *File) SHA256() (string, error) {
	if !f.whole() {
		return "", errors.New("uploadlink: the file has not been read to its end")
	}
	return hex.EncodeToString(f.sum.Sum(nil)), nil
}

func (f *File) whole() bool { return errors.Is(f.err, io.EOF) }

// ServeHTTP takes one file. Mount it as "PUT <path>/{name}", with the path of
// Config.URL and that wildcard's name, and without a session or CORS around
// it: the link is the only credential, and no web page can send to it.
//
// Every bad link gets the same 404 {"error":"not_found"}.
func (l *Links) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", http.MethodPut)
		httpx.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	// First, so that a refused sender can't hold the connection either. The
	// server's own write deadline would run out during a long upload.
	conn := http.NewResponseController(w)
	if err := errors.Join(conn.SetReadDeadline(time.Now().Add(l.c.UploadTime)), conn.SetWriteDeadline(time.Time{})); err != nil {
		l.failed(w, r, "this server can't cut off a slow sender", err)
		return
	}
	refused := func() { _ = conn.SetReadDeadline(time.Now().Add(min(refusedTime, l.c.UploadTime))) }
	claims, ok := l.admit(w, r)
	if !ok || !l.fits(w, r, claims) {
		refused()
		return
	}
	select {
	case l.slots <- struct{}{}:
		defer func() { <-l.slots }()
	default:
		tooMany(w, http.StatusServiceUnavailable, "busy", busyWait)
		refused()
		return
	}
	f := &File{
		Name: r.PathValue("name"), Size: r.ContentLength, Link: claims, sum: sha256.New(),
		body: http.MaxBytesReader(w, r.Body, r.ContentLength),
	}
	answer, err := l.c.Take(r.Context(), f)
	l.answer(w, r, f, answer, err)
}

// admit opens the link and asks whether it still counts. It has answered when
// ok is false.
func (l *Links) admit(w http.ResponseWriter, r *http.Request) (c Claims, ok bool) {
	c, ok = l.open(r)
	if !ok {
		l.notFound(w, r)
		return c, false
	}
	free, wait, err := l.c.Limiter.Allow(r.Context(), l.link, c.ID)
	if err != nil {
		l.failed(w, r, "the limit could not be read", err)
		return c, false
	}
	if !free {
		tooMany(w, http.StatusTooManyRequests, "rate_limited", wait)
		return c, false
	}
	ok, err = l.c.Allowed(r.Context(), c)
	if err != nil {
		l.failed(w, r, "whether the link still counts is not known", err)
		return c, false
	}
	if !ok {
		l.notFound(w, r)
	}
	return c, ok
}

// fits checks the name and the stated size, before a byte of the file is
// read. It has answered when it is false.
func (l *Links) fits(w http.ResponseWriter, r *http.Request, c Claims) bool {
	switch {
	case !nameRe.MatchString(r.PathValue("name")):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_name", nil)
	case r.ContentLength < 0:
		httpx.WriteError(w, http.StatusLengthRequired, "length_required", nil)
	case r.ContentLength == 0:
		httpx.WriteError(w, http.StatusBadRequest, "empty_file", nil)
	case r.ContentLength > c.MaxBytes:
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "too_large", map[string]any{"max_bytes": c.MaxBytes})
	default:
		return true
	}
	return false
}

// notFound is the one answer to every bad link. Each counts against the
// sender's address; a good link from that address is not held up by them.
func (l *Links) notFound(w http.ResponseWriter, r *http.Request) {
	addr := clientip.Key(l.c.Client.Addr(r))
	if len(l.c.Salt) > 0 {
		addr = ratelimit.Hash(l.c.Salt, addr)
	}
	free, wait, err := l.c.Limiter.Allow(r.Context(), l.bad, addr)
	switch {
	case err != nil:
		l.failed(w, r, "the limit could not be read", err)
	case !free:
		tooMany(w, http.StatusTooManyRequests, "rate_limited", wait)
	default:
		httpx.WriteError(w, http.StatusNotFound, "not_found", nil)
	}
}

// answer tells the sender how it went. A file that did not arrive whole is
// refused as that, whatever Take made of it.
func (l *Links) answer(w http.ResponseWriter, r *http.Request, f *File, answer any, err error) {
	var refusal *Refusal
	switch {
	case errors.Is(f.err, errSlow):
		httpx.WriteError(w, http.StatusRequestTimeout, "too_slow", nil)
	case errors.Is(f.err, errCut):
		httpx.WriteError(w, http.StatusBadRequest, "incomplete_file", nil)
	case errors.As(err, &refusal) && refusal.Status >= 400 && refusal.Status < 600:
		httpx.WriteError(w, refusal.Status, refusal.Code, refusal.Fields)
	case err != nil:
		l.failed(w, r, "the file was not stored", err)
	case !f.whole():
		l.failed(w, r, "the file was not stored", errors.New("Take answered before it had read the file"))
	case answer != nil:
		httpx.WriteJSON(w, http.StatusOK, answer)
	default:
		sum, _ := f.SHA256() // the file is whole
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"name": f.Name, "bytes": f.Size, "sha256": sum})
	}
}

// failed logs what went wrong on the product's side and tells the sender only
// that something did.
func (l *Links) failed(w http.ResponseWriter, r *http.Request, what string, err error) {
	if !errors.Is(err, context.Canceled) { // the sender left
		l.c.Log.ErrorContext(r.Context(), "upload link: "+what, "purpose", l.c.Purpose, "err", err)
	}
	httpx.WriteError(w, http.StatusInternalServerError, "internal", nil)
}

func tooMany(w http.ResponseWriter, status int, code string, wait time.Duration) {
	w.Header().Set("Retry-After", ratelimit.RetryAfter(wait))
	httpx.WriteError(w, status, code, nil)
}
