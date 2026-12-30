package storage_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/more-than-code/product-kit/server/storage"
)

func jwt(role string) string {
	return "e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"role":"`+role+`"}`)) + ".sig"
}

func config(url string) storage.Config {
	return storage.Config{URL: url, Key: "sb_publishable_x", Token: jwt("kit_storage"), Role: "kit_storage", Bucket: "kit"}
}

// open is a bucket on a server that answers with h. Every request must carry the credentials.
func open(t *testing.T, h http.HandlerFunc) *storage.Bucket {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+jwt("kit_storage") || r.Header.Get("apikey") != "sb_publishable_x" {
			t.Errorf("credentials: %v", r.Header)
		}
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	b, err := storage.New(config(srv.URL + "/"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The refusals below are what storage-api v1.112.43 answered on 2026-12-23.
const (
	noKey    = `{"statusCode":"404","error":"not_found","message":"Object not found","code":"NoSuchKey"}`
	noBucket = `{"statusCode":"404","error":"Bucket not found","message":"Bucket not found","code":"NoSuchBucket"}`
	taken    = `{"statusCode":"409","error":"Duplicate","message":"The resource already exists","code":"KeyAlreadyExists"}`
	tooLarge = `{"statusCode":"413","error":"Payload too large","message":"The object exceeded the maximum allowed size","code":"EntityTooLarge"}`
	denied   = `{"statusCode":"403","error":"Unauthorized","message":"new row violates row-level security policy","code":"AccessDenied"}`
)

func refuse(w http.ResponseWriter, body string) {
	w.WriteHeader(http.StatusBadRequest)
	_, _ = io.WriteString(w, body)
}

func TestPut(t *testing.T) {
	var got *http.Request
	var data string
	b := open(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		got, data = r, string(raw)
		_, _ = io.WriteString(w, `{"Key":"kit/a/b.mp4"}`)
	})
	ctx := context.Background()
	if err := b.Put(ctx, "a/b.mp4", strings.NewReader("film"), 4, storage.PutOptions{ContentType: "video/mp4"}); err != nil {
		t.Fatal(err)
	}
	if got.Method != "POST" || got.URL.Path != "/storage/v1/object/kit/a/b.mp4" || data != "film" || got.ContentLength != 4 ||
		len(got.TransferEncoding) != 0 || got.Header.Get("Content-Type") != "video/mp4" {
		t.Errorf("%s %s %q %d %v", got.Method, got.URL, data, got.ContentLength, got.Header)
	}
	if _, ok := got.Header["X-Upsert"]; ok || got.Header.Get("Cache-Control") != "" {
		t.Errorf("a plain Put asked for more: %v", got.Header)
	}
	if err := b.Put(ctx, "empty", strings.NewReader(""), 0, storage.PutOptions{ContentType: "text/plain", Overwrite: true, CacheControl: "no-cache"}); err != nil {
		t.Fatal(err)
	}
	if got.Header.Get("x-upsert") != "true" || got.Header.Get("Cache-Control") != "no-cache" || got.ContentLength != 0 || len(got.TransferEncoding) != 0 {
		t.Errorf("%v %d %v", got.Header, got.ContentLength, got.TransferEncoding)
	}
	got = nil
	for name, err := range map[string]error{
		"key":                     b.Put(ctx, "../x", strings.NewReader("a"), 1, storage.PutOptions{ContentType: "text/plain"}),
		"type":                    b.Put(ctx, "x", strings.NewReader("a"), 1, storage.PutOptions{}),
		"size":                    b.Put(ctx, "x", strings.NewReader("a"), -1, storage.PutOptions{ContentType: "text/plain"}),
		"zero":                    b.Put(ctx, "x", strings.NewReader("a"), 0, storage.PutOptions{ContentType: "text/plain"}),
		"type with a line break":  b.Put(ctx, "x", strings.NewReader("a"), 1, storage.PutOptions{ContentType: "text/plain\n"}),
		"cache with a line break": b.Put(ctx, "x", strings.NewReader("a"), 1, storage.PutOptions{ContentType: "text/plain", CacheControl: "no-cache\n"}),
	} {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
		if e := new(storage.Error); errors.As(err, &e) {
			t.Errorf("%s blames Storage: %v", name, err)
		}
	}
	if got != nil {
		t.Error("a refused Put was sent")
	}
}

// A body that is cut off, is not the size given, or fails must never reach Storage whole.
func TestPutBadBody(t *testing.T) {
	broken := errors.New("the uploader went away")
	for name, c := range map[string]struct {
		body io.Reader
		size int64
		want error
	}{
		"short":        {strings.NewReader("abc"), 5, storage.ErrSize},
		"long":         {strings.NewReader("abcdef"), 5, storage.ErrSize},
		"long, slowly": {iotest.OneByteReader(strings.NewReader("abcdef")), 5, storage.ErrSize},
		"long, last":   {iotest.DataErrReader(strings.NewReader("abcdef")), 5, storage.ErrSize},
		"fails":        {io.MultiReader(strings.NewReader("abc"), iotest.ErrReader(broken)), 5, broken},
		"fails at end": {io.MultiReader(strings.NewReader("abcde"), iotest.ErrReader(broken)), 5, broken},
	} {
		whole := make(chan bool, 1)
		b := open(t, func(w http.ResponseWriter, r *http.Request) {
			_, err := io.ReadAll(r.Body)
			whole <- err == nil
		})
		err := b.Put(context.Background(), "x", c.body, c.size, storage.PutOptions{ContentType: "text/plain"})
		if !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
		select {
		case ok := <-whole:
			if ok {
				t.Errorf("%s: Storage got a whole request", name)
			}
		case <-time.After(200 * time.Millisecond): // the connection was never used
		}
	}
	b := open(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(io.Discard, r.Body) })
	for name, body := range map[string]io.Reader{
		"slowly": iotest.OneByteReader(strings.NewReader("abcde")), "end with data": iotest.DataErrReader(strings.NewReader("abcde")),
	} {
		if err := b.Put(context.Background(), "x", body, 5, storage.PutOptions{ContentType: "text/plain"}); err != nil {
			t.Errorf("a good body, %s: %v", name, err)
		}
	}
}

// 50 MB goes through without being held in memory.
func TestPutStreams(t *testing.T) {
	const size = 50 << 20
	b := open(t, func(w http.ResponseWriter, r *http.Request) {
		if n, _ := io.Copy(io.Discard, r.Body); n != size {
			t.Errorf("got %d bytes", n)
		}
	})
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := b.Put(context.Background(), "big", io.LimitReader(zeros{}, size), size, storage.PutOptions{ContentType: "video/mp4"}); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; used > 5<<20 {
		t.Errorf("allocated %d bytes for a stream of %d", used, size)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestRefusals(t *testing.T) {
	var answer string
	b := open(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		refuse(w, answer)
	})
	ctx := context.Background()
	put := func() error {
		return b.Put(ctx, "secret-key", strings.NewReader("a"), 1, storage.PutOptions{ContentType: "text/plain"})
	}
	get := func() error { _, err := b.Get(ctx, "secret-key", 9); return err }
	info := func() error { _, err := b.Info(ctx, "secret-key"); return err }
	sign := func() error { _, err := b.SignDownload(ctx, "secret-key", time.Minute); return err }
	list := func() error { _, err := b.List(ctx, "secret-key"); return err }
	del := func() error { return b.Delete(ctx, "secret-key") }
	all := []error{storage.ErrNotFound, storage.ErrExists, storage.ErrTooLarge}
	for _, c := range []struct {
		name, answer string
		call         func() error
		want         error // nil: none of all
		status       int
	}{
		{"get missing", noKey, get, storage.ErrNotFound, 404},
		{"info missing", noKey, info, storage.ErrNotFound, 404},
		{"info, bad token", noBucket, info, nil, 404},
		{"sign missing", noKey, sign, storage.ErrNotFound, 404},
		{"get missing, older answer", `{"statusCode":"404","error":"not_found","message":"Object not found"}`, get, storage.ErrNotFound, 404},
		// What Get answers for an expired token. Read as "missing", it would hide that every file is out of reach.
		{"get, bad token", noBucket, get, nil, 404},
		{"put, taken", taken, put, storage.ErrExists, 409},
		{"put, too large", tooLarge, put, storage.ErrTooLarge, 413},
		{"put, denied", denied, put, nil, 403},
		{"list, denied", denied, list, nil, 403},
		{"delete, denied", denied, del, nil, 403},
		{"number", `{"statusCode":403}`, get, nil, 403},
		{"not JSON", "<html>secret-key", get, nil, 400},
		{"odd", `{"statusCode":"200","code":"secret key"}`, get, nil, 400},
	} {
		answer = c.answer
		err := c.call()
		var e *storage.Error
		if !errors.As(err, &e) || e.Status != c.status {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		for _, s := range all {
			if errors.Is(err, s) != (s == c.want) {
				t.Errorf("%s: errors.Is(%v, %v) is %v", c.name, err, s, s != c.want)
			}
		}
		tells(t, c.name, err)
	}
}

// tells fails when an error names a key, an address or a credential.
func tells(t *testing.T, name string, err error) {
	t.Helper()
	for _, private := range []string{"secret", "127.0.0.1", "sb_", "e30.", "kit"} {
		if strings.Contains(err.Error(), private) {
			t.Errorf("%s: the error tells %q: %v", name, private, err)
		}
	}
}

func TestNoAnswer(t *testing.T) {
	gone, _ := storage.New(config("http://127.0.0.1:1"))
	_, err := gone.Get(context.Background(), "secret-key", 9)
	var e *storage.Error
	if !errors.As(err, &e) || e.Status != 0 {
		t.Errorf("unreachable: %v", err)
	}
	tells(t, "unreachable", err)

	hold := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-hold }))
	defer srv.Close()
	defer close(hold)
	c := config(srv.URL)
	c.BodyTimeout = 50 * time.Millisecond
	slow, _ := storage.New(c)
	if err := slow.Put(context.Background(), "secret-key", strings.NewReader("a"), 1, storage.PutOptions{ContentType: "text/plain"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("slow: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := slow.Delete(ctx, "secret-key"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}

	// The credentials never follow a redirect.
	b := open(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			t.Error("followed the redirect")
		}
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	})
	if _, err := b.Get(context.Background(), "secret-key", 9); !errors.As(err, &e) || e.Status != 307 {
		t.Errorf("redirect: %v", err)
	}
}

func TestGet(t *testing.T) {
	chunked := false
	b := open(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/storage/v1/object/kit/a/x" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		if chunked {
			w.(http.Flusher).Flush()
		}
		_, _ = io.WriteString(w, "hello")
	})
	for _, chunked = range []bool{false, true} {
		if data, err := b.Get(context.Background(), "a/x", 5); err != nil || string(data) != "hello" {
			t.Errorf("%q %v", data, err)
		}
		if data, err := b.Get(context.Background(), "a/x", 4); err != storage.ErrTooLarge || data != nil {
			t.Errorf("over the limit: %q %v", data, err)
		}
	}
}

func TestInfo(t *testing.T) {
	answer := ""
	b := open(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/storage/v1/object/info/kit/a/x" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		_, _ = io.WriteString(w, answer)
	})
	ctx := context.Background()
	for body, want := range map[string]storage.Info{
		`{"name":"a/x","size":5,"content_type":"video/mp4","etag":"x"}`: {Size: 5, ContentType: "video/mp4"},
		`{"size":0,"content_type":null}`:                                {},
	} {
		answer = body
		if got, err := b.Info(ctx, "a/x"); err != nil || got != want {
			t.Errorf("%s: %+v %v", body, got, err)
		}
	}
	// A size that is not known must not read as an empty file.
	for _, answer = range []string{`{}`, `{"size":null}`, `{"size":-1}`, `<html>`} {
		if got, err := b.Info(ctx, "a/x"); err == nil {
			t.Errorf("%s: %+v", answer, got)
		}
	}
	if _, err := b.Info(ctx, "../x"); !errors.Is(err, storage.ErrKey) {
		t.Errorf("key: %v", err)
	}
}

// An answer without a length that breaks off is not a file, wherever it breaks.
func TestGetCutOff(t *testing.T) {
	b := open(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "film")
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	})
	for _, limit := range []int64{3, 4, 5} {
		data, err := b.Get(context.Background(), "x", limit)
		if limit == 3 {
			if !errors.Is(err, storage.ErrTooLarge) {
				t.Errorf("limit 3: %q %v", data, err)
			}
			continue
		}
		if e := new(storage.Error); !errors.As(err, &e) || e.Status != 0 || data != nil {
			t.Errorf("limit %d: %q %v", limit, data, err)
		}
	}
}

func TestDelete(t *testing.T) {
	var batches []int
	b := open(t, func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Prefixes []string }
		if json.NewDecoder(r.Body).Decode(&in) != nil || r.Method != "DELETE" || r.URL.Path != "/storage/v1/object/kit" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		batches = append(batches, len(in.Prefixes))
		_, _ = io.WriteString(w, "[]") // none was there
	})
	keys := make([]string, 250)
	for i := range keys {
		keys[i] = fmt.Sprintf("a/%d", i)
	}
	if err := b.Delete(context.Background(), keys...); err != nil || fmt.Sprint(batches) != "[100 100 50]" {
		t.Errorf("%v %v", batches, err)
	}
	batches = nil
	if err := b.Delete(context.Background()); err != nil || batches != nil {
		t.Errorf("no keys: %v %v", batches, err)
	}
	if err := b.Delete(context.Background(), "ok", "a//b"); err != storage.ErrKey || batches != nil {
		t.Errorf("a bad key among good ones: %v %v", batches, err)
	}
}

func TestList(t *testing.T) {
	total := 1001
	b := open(t, func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Prefix        string
			Limit, Offset int
			SortBy        struct{ Column, Order string }
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if r.Method != "POST" || r.URL.Path != "/storage/v1/object/list/kit" || in.Prefix != "a/b/" || in.SortBy.Column != "name" || in.SortBy.Order != "asc" {
			t.Errorf("%s %s %+v", r.Method, r.URL, in)
		}
		rows := []map[string]any{}
		for i := in.Offset; i < min(total, in.Offset+in.Limit); i++ {
			row := map[string]any{"name": fmt.Sprint(i), "id": "x"}
			if i == 0 {
				row["id"] = nil
			}
			rows = append(rows, row)
		}
		_ = json.NewEncoder(w).Encode(rows)
	})
	got, err := b.List(context.Background(), "a/b")
	if err != nil || len(got) != total || got[0] != (storage.Entry{Name: "0", Folder: true}) || got[1000] != (storage.Entry{Name: "1000"}) {
		t.Errorf("%d %v", len(got), err)
	}
	total = 0
	if got, err := b.List(context.Background(), "a/b"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("empty: %v %v", got, err)
	}
	total = 100_000
	if got, err := b.List(context.Background(), "a/b"); err == nil {
		t.Errorf("a cut-off list of %d", len(got))
	}
	if _, err := b.List(context.Background(), "a/b/"); err != storage.ErrKey {
		t.Errorf("a trailing slash: %v", err)
	}
}

func TestSignDownload(t *testing.T) {
	answer := `{"signedURL":"/object/sign/kit/a/x?token=t.o-k_1"}`
	var in map[string]any
	host := ""
	b := open(t, func(w http.ResponseWriter, r *http.Request) {
		host = r.Host
		if r.Method != "POST" || r.URL.Path != "/storage/v1/object/sign/kit/a/x" {
			t.Errorf("%s %s", r.Method, r.URL)
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		_, _ = io.WriteString(w, answer)
	})
	ctx := context.Background()
	link, err := b.SignDownload(ctx, "a/x", time.Hour+time.Millisecond)
	if err != nil || link != "http://"+host+"/storage/v1/object/sign/kit/a/x?token=t.o-k_1" || in["expiresIn"] != 3600.0 {
		t.Errorf("%q %v %v", link, in, err)
	}
	answer = `{"signedURL":"https://elsewhere.example/x?token=t1"}`
	if link, err := b.SignDownload(ctx, "a/x", time.Hour); err != nil || !strings.HasPrefix(link, "http://"+host+"/storage/v1/object/sign/kit/a/x?") {
		t.Errorf("another host: %q %v", link, err)
	}
	for _, answer = range []string{`{}`, `{"signedURL":"/object/sign/kit/a/x"}`, `nope`} {
		if link, err := b.SignDownload(ctx, "a/x", time.Hour); err == nil || link != "" {
			t.Errorf("%s gave %q", answer, link)
		}
	}
	for _, d := range []time.Duration{0, -time.Hour, time.Second - 1, storage.MaxExpiry + 1} {
		if _, err := b.SignDownload(ctx, "a/x", d); err == nil {
			t.Errorf("%s was accepted", d)
		}
	}
}

func TestNewChecksItsConfig(t *testing.T) {
	const url = "https://ref.supabase.co"
	for name, change := range map[string]func(*storage.Config){
		"plain http":         func(c *storage.Config) { c.URL = "http://ref.supabase.co" },
		"path":               func(c *storage.Config) { c.URL += "/storage/v1" },
		"no scheme":          func(c *storage.Config) { c.URL = "ref.supabase.co" },
		"credentials":        func(c *storage.Config) { c.URL = "https://secret:x@ref.supabase.co" },
		"no URL":             func(c *storage.Config) { c.URL = "" },
		"no bucket":          func(c *storage.Config) { c.Bucket = "" },
		"bucket with a path": func(c *storage.Config) { c.Bucket = "secret/x" },
		"no role":            func(c *storage.Config) { c.Role = "" },
		"no token":           func(c *storage.Config) { c.Token = "" },
		"service key":        func(c *storage.Config) { c.Token = jwt("service_role") },
		"another's token":    func(c *storage.Config) { c.Token = jwt("secret_storage") },
		"secret as token":    func(c *storage.Config) { c.Token = "sb_secret_x" },
		"no key":             func(c *storage.Config) { c.Key = "" },
		"secret key":         func(c *storage.Config) { c.Key = "sb_secret_x" },
		"service key as key": func(c *storage.Config) { c.Key = jwt("service_role") },
		"token as key":       func(c *storage.Config) { c.Key = c.Token },
		"token, line break":  func(c *storage.Config) { c.Token += "\n" },
		"token, space first": func(c *storage.Config) { c.Token = " " + c.Token },
		"key, line break":    func(c *storage.Config) { c.Key += "\r\n" },
	} {
		c := config(url)
		change(&c)
		if _, err := storage.New(c); err == nil {
			t.Errorf("%s was accepted", name)
		} else if strings.Contains(err.Error(), "secret_") || strings.Contains(err.Error(), "ref.") {
			t.Errorf("%s: the error tells a value: %v", name, err)
		}
	}
	anon, service := config(url), config(url)
	anon.Key = jwt("anon")
	service.Role, service.Token, service.Key = "service_role", jwt("service_role"), jwt("service_role")
	for name, c := range map[string]storage.Config{"anon key": anon, "service key, said so": service, "loopback": config("http://127.0.0.1:54321")} {
		if _, err := storage.New(c); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestValidKey(t *testing.T) {
	for _, k := range []string{"a", "3f/9c-1_x.mp4", "static/courses/x/pack.json", ".hidden", strings.Repeat("a", storage.MaxKey)} {
		if !storage.ValidKey(k) {
			t.Errorf("%q refused", k)
		}
	}
	for _, k := range []string{"", "/a", "a/", "a//b", "..", "a/../b", "a/.", "a b", "a?x", "a#x", "a%2e", "a\\b", "a\n", "é", strings.Repeat("a", storage.MaxKey+1)} {
		if storage.ValidKey(k) {
			t.Errorf("%q accepted", k)
		}
	}
}
