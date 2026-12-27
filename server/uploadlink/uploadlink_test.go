package uploadlink_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/more-than-code/product-kit/server/httpx"
	"github.com/more-than-code/product-kit/server/ratelimit"
	"github.com/more-than-code/product-kit/server/seal"
	"github.com/more-than-code/product-kit/server/uploadlink"
	"github.com/more-than-code/product-kit/server/uploadlink/uploadlinktest"
)

const notFound = `{"error":"not_found"}` + "\n"

type stored struct {
	uploadlink.Claims
	name, sum string
	body      []byte
}

// product is a small product with one kind of upload.
type product struct {
	mu     sync.Mutex
	files  []stored
	now    time.Time
	log    bytes.Buffer
	config uploadlink.Config
	links  *uploadlink.Links
	http.Handler
}

func box(t testing.TB, fill string) *seal.Box {
	t.Helper()
	b, err := seal.Parse("k1:" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat(fill, seal.KeyBytes))))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newProduct(t testing.TB, change func(*uploadlink.Config)) *product {
	t.Helper()
	p := &product{now: time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)}
	clock := func() time.Time { return p.now }
	limiter, err := ratelimit.New(ratelimit.NewMemStore(0), clock)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewJSONHandler(&p.log, nil))
	p.config = uploadlink.Config{
		Box: box(t, "a"), Purpose: "recording", URL: "https://mcp.example.com/uploads", MaxBytes: 1000,
		Allowed: func(context.Context, uploadlink.Claims) (bool, error) { return true, nil },
		Take:    p.take, Limiter: limiter, Log: logger, Now: clock,
	}
	if change != nil {
		change(&p.config)
	}
	if p.links, err = uploadlink.New(p.config); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("PUT /uploads/{name}", p.links)
	p.Handler = httpx.RequestID(httpx.AccessLog(logger, httpx.LogOptions{})(mux))
	return p
}

func (p *product) take(_ context.Context, f *uploadlink.File) (any, error) {
	body, err := f.Bytes()
	if err != nil {
		return nil, err
	}
	sum, err := f.SHA256()
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.files = append(p.files, stored{f.Link, f.Name, sum, body})
	return nil, nil
}

func (p *product) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.files)
}

func (p *product) make(t testing.TB, r uploadlink.Request) uploadlink.Link {
	t.Helper()
	if r.Subject == "" {
		r.Subject = "pack:7"
	}
	link, err := p.links.Make(r)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

func secretOf(l uploadlink.Link) string {
	return strings.TrimPrefix(l.Headers["Authorization"], "Bearer ")
}

func withSecret(l uploadlink.Link, authorization string) uploadlink.Link {
	l.Headers = map[string]string{"Authorization": authorization}
	return l
}

func TestManyFilesThroughOneLink(t *testing.T) {
	p := newProduct(t, nil)
	subject := "{\"pack\":7,\"by\":\"名\"}\nsecond line"
	link := p.make(t, uploadlink.Request{Subject: subject, Life: time.Hour, MaxBytes: 500})
	if link.Method != "PUT" || link.MaxBytes != 500 || !link.ExpiresAt.Equal(p.now.Add(time.Hour)) {
		t.Fatalf("link = %v, %d bytes", link, link.MaxBytes)
	}
	for i, name := range []string{"a.mp3", "line_2-b.mp3"} {
		body := []byte(strings.Repeat("x", 100+i))
		sum := sha256.Sum256(body)
		status, answer := uploadlinktest.Send(t, p, link, name, body)
		want := fmt.Sprintf(`{"bytes":%d,"name":%q,"sha256":%q}`+"\n", len(body), name, hex.EncodeToString(sum[:]))
		if status != 200 || answer != want {
			t.Fatalf("%s: %d %s, want %s", name, status, answer, want)
		}
		got := p.files[i]
		if got.name != name || !bytes.Equal(got.body, body) || got.sum != hex.EncodeToString(sum[:]) || got.Subject != subject ||
			got.MaxBytes != 500 || !got.Expires.Equal(link.ExpiresAt) || got.ID == "" {
			t.Fatalf("stored %+v", got)
		}
	}
	if p.files[0].ID != p.files[1].ID {
		t.Error("one link has two ids")
	}
	other := p.make(t, uploadlink.Request{})
	uploadlinktest.Send(t, p, other, "a.mp3", []byte("x"))
	if p.files[2].ID == p.files[0].ID {
		t.Error("two links share an id")
	}
	if !other.ExpiresAt.Equal(p.now.Add(uploadlink.DefaultLife)) || other.MaxBytes != 1000 {
		t.Errorf("defaults: %v, %d bytes", other, other.MaxBytes)
	}
}

func TestEveryBadLinkGetsTheSameAnswer(t *testing.T) {
	allowed := true
	p := newProduct(t, func(c *uploadlink.Config) {
		c.Allowed = func(context.Context, uploadlink.Claims) (bool, error) { return allowed, nil }
	})
	good := p.make(t, uploadlink.Request{})
	otherPurpose := newProduct(t, func(c *uploadlink.Config) { c.Purpose = "picture" }).make(t, uploadlink.Request{})
	otherKey := newProduct(t, func(c *uploadlink.Config) { c.Box = box(t, "b") }).make(t, uploadlink.Request{})
	refused := func(name string, link uploadlink.Link) {
		t.Helper()
		if status, answer := uploadlinktest.Send(t, p, link, "a.mp3", []byte("x")); status != 404 || answer != notFound {
			t.Errorf("%s: %d %s", name, status, answer)
		}
	}
	secret := secretOf(good)
	refused("no header", uploadlink.Link{URL: good.URL, Method: "PUT"})
	refused("empty", withSecret(good, "Bearer "))
	refused("made up", withSecret(good, "Bearer v1.k1.AAAA"))
	refused("changed", withSecret(good, "Bearer "+secret[:len(secret)-2]+"AA"))
	refused("another scheme", withSecret(good, "Basic "+secret))
	refused("very long", withSecret(good, "Bearer "+strings.Repeat("a", 7000)))
	refused("another purpose", otherPurpose)
	refused("another key", otherKey)

	allowed = false
	refused("no longer allowed", good)
	allowed = true
	p.now = good.ExpiresAt.Add(-time.Second)
	if status, answer := uploadlinktest.Send(t, p, good, "a.mp3", []byte("x")); status != 200 {
		t.Errorf("in its last second: %d %s", status, answer)
	}
	p.now = good.ExpiresAt
	refused("expired", good)
	if p.count() != 1 {
		t.Errorf("%d files stored, want 1", p.count())
	}
}

// A bad link never shows in the answer's order of checks: a stranger is not
// told about names or sizes.
func TestTheLinkIsCheckedFirst(t *testing.T) {
	p := newProduct(t, nil)
	bad := withSecret(p.make(t, uploadlink.Request{}), "Bearer no")
	if status, _ := uploadlinktest.Send(t, p, bad, ".hidden", nil); status != 404 {
		t.Errorf("status %d, want 404", status)
	}
}

func TestNamesAndSizes(t *testing.T) {
	p := newProduct(t, nil)
	link := p.make(t, uploadlink.Request{MaxBytes: 10})
	for name, want := range map[string]int{
		"a.mp3": 200, "A_b-3.4": 200, strings.Repeat("a", 128): 200,
		strings.Repeat("a", 129): 400, ".env": 400, "a%2Fb": 400, "%2e%2e": 400, "a%20b": 400, "%E5%90%8D": 400, "a%00": 400, "a%0A": 400,
	} {
		if status, answer := uploadlinktest.Send(t, p, link, name, []byte("x")); status != want {
			t.Errorf("name %q: %d %s, want %d", name, status, answer, want)
		}
	}
	stored := p.count()
	if status, _ := uploadlinktest.Send(t, p, link, "a", bytes.Repeat([]byte("x"), 10)); status != 200 {
		t.Errorf("a file of exactly the limit: %d", status)
	}
	if status, answer := uploadlinktest.Send(t, p, link, "a", bytes.Repeat([]byte("x"), 11)); status != 413 || answer != `{"error":"too_large","max_bytes":10}`+"\n" {
		t.Errorf("one byte over: %d %s", status, answer)
	}
	if status, answer := uploadlinktest.Send(t, p, link, "a", nil); status != 400 || !strings.Contains(answer, "empty_file") {
		t.Errorf("empty: %d %s", status, answer)
	}
	if p.count() != stored+1 {
		t.Errorf("%d more files stored, want 1", p.count()-stored)
	}
}

// raw sends the request's text as it is and returns the answer. It keeps the
// connection open, as a stalled sender does, unless hangUp.
func raw(t *testing.T, h http.Handler, text string, hangUp bool) *http.Response {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, text); err != nil {
		t.Fatal(err)
	}
	if hangUp {
		_ = conn.(*net.TCPConn).CloseWrite()
	}
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func request(link uploadlink.Link, rest string) string {
	return "PUT /uploads/a.mp3 HTTP/1.1\r\nHost: x\r\nAuthorization: " + link.Headers["Authorization"] + "\r\n" + rest
}

func wantAnswer(t *testing.T, res *http.Response, status int, code string) {
	t.Helper()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != status || !strings.Contains(string(body), `"`+code+`"`) {
		t.Errorf("%d %s, want %d %s", res.StatusCode, body, status, code)
	}
}

func TestSizeMustBeStated(t *testing.T) {
	p := newProduct(t, nil)
	res := raw(t, p, request(p.make(t, uploadlink.Request{}), "Transfer-Encoding: chunked\r\n\r\n1\r\nx\r\n0\r\n\r\n"), false)
	wantAnswer(t, res, 411, "length_required")
}

func TestSlowSenderIsCutOff(t *testing.T) {
	p := newProduct(t, func(c *uploadlink.Config) { c.UploadTime = 100 * time.Millisecond })
	res := raw(t, p, request(p.make(t, uploadlink.Request{}), "Content-Length: 100\r\n\r\nonly this"), false)
	wantAnswer(t, res, 408, "too_slow")
	if p.count() != 0 {
		t.Error("part of a file was stored")
	}
}

// A refused sender that never sends its file does not hold the connection for
// as long as an upload may take.
func TestRefusedSenderCannotHoldTheConnection(t *testing.T) {
	p := newProduct(t, func(c *uploadlink.Config) { c.UploadTime = time.Minute })
	res := raw(t, p, "PUT /uploads/a.mp3 HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n", false) // gives up after 10 s
	wantAnswer(t, res, 404, "not_found")
}

// A product that reads exactly the stated size has read the whole file, over
// HTTP/2 too, where the end may arrive after the last bytes.
func TestReadingExactlyTheSize(t *testing.T) {
	p := newProduct(t, func(c *uploadlink.Config) {
		c.Take = func(_ context.Context, f *uploadlink.File) (any, error) {
			_, err := io.ReadFull(f, make([]byte, f.Size))
			return nil, err
		}
	})
	link := p.make(t, uploadlink.Request{})
	srv := httptest.NewUnstartedServer(p)
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	body, send := io.Pipe()
	req, _ := http.NewRequest("PUT", srv.URL+"/uploads/a", body)
	req.ContentLength = 3
	req.Header.Set("Authorization", link.Headers["Authorization"])
	go func() {
		_, _ = io.WriteString(send, "abc")
		time.Sleep(100 * time.Millisecond) // the end comes later
		send.Close()
	}()
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.ProtoMajor != 2 || res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("HTTP/%d, Cache-Control %q", res.ProtoMajor, res.Header.Get("Cache-Control"))
	}
	wantAnswer(t, res, 200, "sha256")
}

func TestOneShortAuthorizationHeader(t *testing.T) {
	p := newProduct(t, nil)
	link := p.make(t, uploadlink.Request{})
	res := raw(t, p, request(link, "Authorization: Bearer other\r\nContent-Length: 1\r\n\r\nx"), false)
	wantAnswer(t, res, 404, "not_found")
	// A genuine seal, but longer than any Make returns.
	huge := box(t, "a").Seal(`{"id":"x","exp":4000000000,"max":9}`+"\n"+strings.Repeat("x", 6000), "uploadlink/recording")
	if status, _ := uploadlinktest.Send(t, p, withSecret(link, "Bearer "+huge), "a", []byte("x")); status != 404 {
		t.Errorf("a header over the limit: %d", status)
	}
}

// buckets notes which keys the limiter counts under.
type buckets struct {
	*ratelimit.MemStore
	seen []string
}

func (b *buckets) Take(ctx context.Context, bucket string, start time.Time, limit int) (bool, error) {
	b.seen = append(b.seen, bucket)
	return b.MemStore.Take(ctx, bucket, start, limit)
}

func TestSaltHidesTheAddress(t *testing.T) {
	store := &buckets{MemStore: ratelimit.NewMemStore(0)}
	p := newProduct(t, func(c *uploadlink.Config) {
		c.Salt = []byte("salt")
		c.Limiter, _ = ratelimit.New(store, c.Now)
	})
	uploadlinktest.Send(t, p, withSecret(p.make(t, uploadlink.Request{}), "Bearer no"), "a", []byte("x"))
	if want := "uploadlink-bad:" + ratelimit.Hash([]byte("salt"), "127.0.0.1"); len(store.seen) != 1 || store.seen[0] != want {
		t.Errorf("counted under %q, want %q", store.seen, want)
	}
}

func TestCutOffFileIsRefused(t *testing.T) {
	p := newProduct(t, func(c *uploadlink.Config) {
		// Even when the product takes what it got for the whole file.
		c.Take = func(_ context.Context, f *uploadlink.File) (any, error) {
			_, _ = f.Bytes()
			if _, err := f.SHA256(); err == nil {
				t.Error("a hash for half a file")
			}
			return "stored", nil
		}
	})
	res := raw(t, p, request(p.make(t, uploadlink.Request{}), "Content-Length: 100\r\n\r\nonly this"), true)
	wantAnswer(t, res, 400, "incomplete_file")
}

// Storing may take longer than the upload was allowed to: the sender's
// deadline must not cancel it, and the connection still works afterwards.
func TestStoringMayTakeLongerThanTheUpload(t *testing.T) {
	const upload = 100 * time.Millisecond
	p := newProduct(t, nil)
	take := p.config.Take
	p = newProduct(t, func(c *uploadlink.Config) {
		c.UploadTime = upload
		c.Take = func(ctx context.Context, f *uploadlink.File) (any, error) {
			if _, err := take(ctx, f); err != nil {
				return nil, err
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(3 * upload):
				return nil, nil
			}
		}
	})
	srv := httptest.NewUnstartedServer(p)
	srv.Config.WriteTimeout = upload // would cut the answer off
	srv.Start()
	defer srv.Close()
	link := p.make(t, uploadlink.Request{})
	for range 2 {
		req, _ := http.NewRequest("PUT", srv.URL+"/uploads/a", strings.NewReader("x"))
		req.Header.Set("Authorization", link.Headers["Authorization"])
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		wantAnswer(t, res, 200, "sha256")
		res.Body.Close()
	}
}

func TestWhatTakeAnswers(t *testing.T) {
	answer, err := any(map[string]int{"missing": 3}), error(nil)
	read := true
	p := newProduct(t, func(c *uploadlink.Config) {
		c.Take = func(_ context.Context, f *uploadlink.File) (any, error) {
			if read {
				_, _ = io.Copy(io.Discard, f)
			}
			return answer, err
		}
	})
	link := p.make(t, uploadlink.Request{})
	check := func(name string, status int, want string) {
		t.Helper()
		if gotStatus, got := uploadlinktest.Send(t, p, link, "a", []byte("x")); gotStatus != status || got != want+"\n" {
			t.Errorf("%s: %d %s, want %d %s", name, gotStatus, got, status, want)
		}
	}
	check("the product's answer", 200, `{"missing":3}`)
	err = fmt.Errorf("take: %w", &uploadlink.Refusal{Status: 409, Code: "already_used", Fields: map[string]any{"line": 2}})
	check("a refusal", 409, `{"error":"already_used","line":2}`)
	read = false
	check("a refusal before the file is read", 409, `{"error":"already_used","line":2}`)
	err = nil
	check("an answer before the file is read", 500, `{"error":"internal"}`)
	read, err = true, errors.New("the disk is full")
	check("a failure", 500, `{"error":"internal"}`)
	if !strings.Contains(p.log.String(), "the disk is full") {
		t.Error("the failure is not in the log")
	}
	err = &uploadlink.Refusal{Status: 200, Code: "odd"}
	check("a refusal that is none", 500, `{"error":"internal"}`)
}

func TestAllowedFailing(t *testing.T) {
	p := newProduct(t, func(c *uploadlink.Config) {
		c.Allowed = func(context.Context, uploadlink.Claims) (bool, error) { return true, errors.New("no database") }
	})
	if status, _ := uploadlinktest.Send(t, p, p.make(t, uploadlink.Request{}), "a", []byte("x")); status != 500 || p.count() != 0 {
		t.Errorf("status %d, %d files", status, p.count())
	}
}

func TestFloods(t *testing.T) {
	p := newProduct(t, func(c *uploadlink.Config) { c.PerLink, c.BadPerAddress, c.Salt = 2, 3, []byte("salt") })
	first, second := p.make(t, uploadlink.Request{}), p.make(t, uploadlink.Request{})
	bad := withSecret(first, "Bearer no")
	send := func(link uploadlink.Link, want int) {
		t.Helper()
		if status, answer := uploadlinktest.Send(t, p, link, "a", []byte("x")); status != want {
			t.Errorf("%d %s, want %d", status, answer, want)
		}
	}
	for _, want := range []int{404, 404, 404, 429} {
		send(bad, want)
	}
	send(first, 200) // from the same address
	send(first, 200)
	send(first, 429)
	send(second, 200)
	p.now = p.now.Add(time.Minute)
	send(first, 200)
	send(bad, 404)
}

func TestUploadsAtOnce(t *testing.T) {
	in, out := make(chan struct{}), make(chan struct{})
	p := newProduct(t, func(c *uploadlink.Config) {
		c.AtOnce = 2
		c.Take = func(_ context.Context, f *uploadlink.File) (any, error) {
			in <- struct{}{}
			<-out
			_, err := f.Bytes()
			return nil, err
		}
	})
	link := p.make(t, uploadlink.Request{})
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Go(func() {
			if status, answer := uploadlinktest.Send(t, p, link, fmt.Sprint(i), []byte("x")); status != 200 {
				t.Errorf("upload %d: %d %s", i, status, answer)
			}
		})
		<-in
	}
	res := raw(t, p, request(link, "Content-Length: 1\r\n\r\nx"), false)
	wantAnswer(t, res, 503, "busy")
	if res.Header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
	close(out)
	wg.Wait()
	go func() { <-in }()
	if status, _ := uploadlinktest.Send(t, p, link, "c", []byte("x")); status != 200 {
		t.Errorf("after both are done: %d", status)
	}
}

func TestNotUsableFromAWebPage(t *testing.T) {
	p := newProduct(t, nil)
	link := p.make(t, uploadlink.Request{})
	h := http.NewServeMux()
	h.Handle("/uploads/{name}", p.links) // mounted for every method
	for _, method := range []string{"OPTIONS", "POST", "GET"} {
		res := raw(t, h, method+" /uploads/a HTTP/1.1\r\nHost: x\r\nOrigin: https://evil.example\r\nAccess-Control-Request-Method: PUT\r\n"+
			"Authorization: "+link.Headers["Authorization"]+"\r\nContent-Length: 0\r\n\r\n", false)
		if res.StatusCode != 405 {
			t.Errorf("%s: %d", method, res.StatusCode)
		}
		for k := range res.Header {
			if strings.HasPrefix(k, "Access-Control-") {
				t.Errorf("%s answers %s", method, k)
			}
		}
	}
	res := raw(t, p, "PUT /uploads/a?token="+secretOf(link)+" HTTP/1.1\r\nHost: x\r\nCookie: token="+secretOf(link)+"\r\nContent-Length: 1\r\n\r\nx", false)
	wantAnswer(t, res, 404, "not_found") // only the header counts
}

func TestTheSecretStaysOutOfLogsAndErrors(t *testing.T) {
	var failure error
	p := newProduct(t, func(c *uploadlink.Config) {
		c.Take = func(_ context.Context, f *uploadlink.File) (any, error) {
			_, _ = f.Bytes()
			return nil, failure
		}
	})
	link := p.make(t, uploadlink.Request{Subject: "a private note"})
	secret := secretOf(link)
	if strings.Contains(secret, base64.RawURLEncoding.EncodeToString([]byte("private"))) {
		t.Error("the link shows its subject")
	}
	var answers strings.Builder
	send := func(l uploadlink.Link, name string) {
		_, a := uploadlinktest.Send(t, p, l, name, []byte("x"))
		answers.WriteString(a)
	}
	send(link, "a")
	send(link, ".b")
	failure = errors.New("storing failed")
	send(link, "c")
	send(withSecret(link, "Bearer "+secret+"x"), "a")

	slog.New(slog.NewJSONHandler(&p.log, nil)).Info("made", "link", link)
	slog.New(slog.NewTextHandler(&p.log, nil)).Info("made", "link", link, "in", struct{ L uploadlink.Link }{link})
	printed := fmt.Sprintf("%v %+v %#v %s", link, link, link, []uploadlink.Link{link})
	if !strings.Contains(p.log.String(), "storing failed") || !strings.Contains(p.log.String(), "PUT /uploads/{name}") {
		t.Fatalf("the log is not the one this test is about: %s", p.log.String())
	}
	for name, text := range map[string]string{"log": p.log.String(), "answers": answers.String(), "printed": printed, "address": link.URL} {
		if strings.Contains(text, secret[len(secret)-20:]) || strings.Contains(text, secret[:20]) {
			t.Errorf("the secret is in the %s: %s", name, text)
		}
	}
}

func TestTheToolsAnswer(t *testing.T) {
	link := newProduct(t, nil).make(t, uploadlink.Request{})
	raw, err := json.Marshal(link)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	auth := link.Headers["Authorization"]
	want := map[string]any{
		"upload_url": "https://mcp.example.com/uploads", "method": "PUT", "headers": map[string]any{"Authorization": auth},
		"expires_at": "2026-12-27T09:15:00Z", "max_bytes": 1000.0,
		"example": "curl -sS --fail-with-body -T FILE -H 'Authorization: " + auth + "' 'https://mcp.example.com/uploads/FILE'",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

// The longest subject still makes a link that opens.
func TestMakeRefuses(t *testing.T) {
	p := newProduct(t, nil)
	long := strings.Repeat("\"", uploadlink.MaxSubject)
	link := p.make(t, uploadlink.Request{Subject: long})
	if status, _ := uploadlinktest.Send(t, p, link, "a", []byte("x")); status != 200 || p.files[0].Subject != long {
		t.Errorf("the longest subject: %d", status)
	}
	for name, r := range map[string]uploadlink.Request{
		"no subject":        {},
		"too long subject":  {Subject: long + "x"},
		"over an hour":      {Subject: "x", Life: time.Hour + 1},
		"life under zero":   {Subject: "x", Life: -time.Minute},
		"over the limit":    {Subject: "x", MaxBytes: 1001},
		"a limit below one": {Subject: "x", MaxBytes: -1},
	} {
		if _, err := p.links.Make(r); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestNewRefuses(t *testing.T) {
	for name, change := range map[string]func(*uploadlink.Config){
		"no box":       func(c *uploadlink.Config) { c.Box = nil },
		"no purpose":   func(c *uploadlink.Config) { c.Purpose = "" },
		"no Allowed":   func(c *uploadlink.Config) { c.Allowed = nil },
		"no Take":      func(c *uploadlink.Config) { c.Take = nil },
		"no Limiter":   func(c *uploadlink.Config) { c.Limiter = nil },
		"no limit":     func(c *uploadlink.Config) { c.MaxBytes = 0 },
		"below zero":   func(c *uploadlink.Config) { c.AtOnce = -1 },
		"no address":   func(c *uploadlink.Config) { c.URL = "" },
		"plain http":   func(c *uploadlink.Config) { c.URL = "http://mcp.example.com/uploads" },
		"a query":      func(c *uploadlink.Config) { c.URL += "?a=b" },
		"a quote":      func(c *uploadlink.Config) { c.URL += "'" },
		"a last slash": func(c *uploadlink.Config) { c.URL += "/" },
		"a password":   func(c *uploadlink.Config) { c.URL = "https://a:b@mcp.example.com/uploads" },
	} {
		c := newProduct(t, nil).config
		change(&c)
		if _, err := uploadlink.New(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for _, u := range []string{"http://localhost:8080/u", "http://127.0.0.1/u", "http://[::1]:9/u"} {
		c := newProduct(t, nil).config
		c.URL = u
		if _, err := uploadlink.New(c); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
}
