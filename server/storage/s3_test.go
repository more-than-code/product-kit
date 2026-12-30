package storage_test

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/more-than-code/product-kit/server/storage"
)

const s3Secret = "example/secret+key"

func s3Config(url string) storage.S3Config {
	return storage.S3Config{Endpoint: url, Bucket: "example-files", AccessKeyID: "EXAMPLEKEY", SecretAccessKey: s3Secret}
}

// fakeS3 is a storage that keeps its objects in memory and, as a real one, computes each signature
// again from what arrived.
type fakeS3 struct {
	sync.Mutex
	objects map[string]string
	types   map[string]string
	pages   int                                               // entries of one page of a list
	before  func(w http.ResponseWriter, r *http.Request) bool // true when it answered
}

func openS3(t *testing.T) (*storage.Bucket, *fakeS3) {
	t.Helper()
	f := &fakeS3{objects: map[string]string{}, types: map[string]string{}, pages: 1000}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	b, err := storage.NewS3(s3Config(srv.URL + "/"))
	if err != nil {
		t.Fatal(err)
	}
	return b, f
}

func s3Refuse(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>`+code+`</Code><Message>secret detail</Message></Error>`)
}

// signed says whether the request is one that the holder of the secret signed, and still in time.
func signed(r *http.Request) bool {
	q := r.URL.Query()
	stamp, hash := r.Header.Get("X-Amz-Date"), r.Header.Get("X-Amz-Content-Sha256")
	var credential, names, sum string
	if q.Has("X-Amz-Signature") {
		credential, names, sum = q.Get("X-Amz-Credential"), q.Get("X-Amz-SignedHeaders"), q.Get("X-Amz-Signature")
		stamp, hash = q.Get("X-Amz-Date"), "UNSIGNED-PAYLOAD"
		q.Del("X-Amz-Signature")
	} else {
		if _, err := fmt.Sscanf(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=%s", &credential); err != nil {
			return false
		}
		parts := strings.Split(credential, ",")
		if len(parts) != 3 {
			return false
		}
		credential, names, sum = parts[0], strings.TrimPrefix(parts[1], "SignedHeaders="), strings.TrimPrefix(parts[2], "Signature=")
	}
	at, err := time.Parse("20060102T150405Z", stamp)
	life := 15 * time.Minute
	if s, err := strconv.Atoi(q.Get("X-Amz-Expires")); err == nil {
		life = time.Duration(s) * time.Second
	}
	if err != nil || time.Now().After(at.Add(life)) || credential != "EXAMPLEKEY/"+stamp[:8]+"/auto/s3/aws4_request" {
		return false
	}
	list := strings.Split(names, ";")
	// The storage insists on these.
	if !slices.Contains(list, "host") {
		return false
	}
	for name := range r.Header {
		if name = strings.ToLower(name); strings.HasPrefix(name, "x-amz-") && !slices.Contains(list, name) {
			return false
		}
	}
	text := r.Method + "\n" + r.URL.EscapedPath() + "\n" + strings.ReplaceAll(q.Encode(), "+", "%20") + "\n"
	for _, name := range list {
		v := r.Header.Get(name)
		switch name {
		case "host":
			v = r.Host
		case "content-length":
			v = strconv.FormatInt(r.ContentLength, 10)
		}
		text += name + ":" + v + "\n"
	}
	text += "\n" + names + "\n" + hash
	h := sha256.Sum256([]byte(text))
	key := []byte("AWS4" + s3Secret)
	for _, part := range []string{stamp[:8], "auto", "s3", "aws4_request", "AWS4-HMAC-SHA256\n" + stamp + "\n" + stamp[:8] + "/auto/s3/aws4_request\n" + hex.EncodeToString(h[:])} {
		m := hmac.New(sha256.New, key)
		m.Write([]byte(part))
		key = m.Sum(nil)
	}
	return hex.EncodeToString(key) == sum
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Lock()
	defer f.Unlock()
	if f.before != nil && f.before(w, r) {
		return
	}
	if !signed(r) {
		s3Refuse(w, http.StatusForbidden, "SignatureDoesNotMatch")
		return
	}
	bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if bucket != "example-files" {
		s3Refuse(w, http.StatusNotFound, "NoSuchBucket")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return // cut off: nothing is kept
	}
	if hash := r.Header.Get("X-Amz-Content-Sha256"); hash != "" && hash != "UNSIGNED-PAYLOAD" {
		if sum := sha256.Sum256(body); hex.EncodeToString(sum[:]) != hash {
			s3Refuse(w, http.StatusBadRequest, "XAmzContentSHA256Mismatch")
			return
		}
	}
	old, there := f.objects[key]
	switch {
	case key == "" && r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2":
		f.list(w, r.URL.Query())
	case key == "" && r.Method == http.MethodPost && r.URL.Query().Has("delete"):
		f.delete(w, r, body)
	case r.Method == http.MethodPut:
		if there && r.Header.Get("If-None-Match") == "*" {
			s3Refuse(w, http.StatusPreconditionFailed, "PreconditionFailed")
			return
		}
		f.objects[key], f.types[key] = string(body), r.Header.Get("Content-Type")
	case !there:
		s3Refuse(w, http.StatusNotFound, "NoSuchKey")
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		w.Header().Set("Content-Type", f.types[key])
		w.Header().Set("Content-Length", strconv.Itoa(len(old)))
		_, _ = io.WriteString(w, old)
	default:
		s3Refuse(w, http.StatusMethodNotAllowed, "MethodNotAllowed")
	}
}

func (f *fakeS3) list(w http.ResponseWriter, q url.Values) {
	size, _ := strconv.Atoi(q.Get("max-keys"))
	size = min(size, f.pages)
	after, _ := base64.StdEncoding.DecodeString(q.Get("continuation-token"))
	var names []string // files and folders in the order of their keys, a folder once
	for _, key := range slices.Sorted(maps.Keys(f.objects)) {
		rest, ok := strings.CutPrefix(key, q.Get("prefix"))
		if !ok {
			continue
		}
		if folder, _, cut := strings.Cut(rest, "/"); cut && q.Get("delimiter") == "/" {
			key = q.Get("prefix") + folder + "/"
		}
		if key > string(after) && !slices.Contains(names, key) {
			names = append(names, key)
		}
	}
	more := len(names) > size
	if more {
		names = names[:size]
	}
	out := `<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><IsTruncated>` + strconv.FormatBool(more) + `</IsTruncated>`
	if more {
		out += `<NextContinuationToken>` + base64.StdEncoding.EncodeToString([]byte(names[size-1])) + `</NextContinuationToken>`
	}
	for _, n := range names {
		if _, file := f.objects[n]; file {
			out += `<Contents><Key>` + n + `</Key><Size>1</Size></Contents>`
		} else {
			out += `<CommonPrefixes><Prefix>` + n + `</Prefix></CommonPrefixes>`
		}
	}
	_, _ = io.WriteString(w, out+`</ListBucketResult>`)
}

func (f *fakeS3) delete(w http.ResponseWriter, r *http.Request, body []byte) {
	var in struct {
		XMLName xml.Name `xml:"http://s3.amazonaws.com/doc/2006-03-01/ Delete"`
		Object  []struct{ Key string }
	}
	sum := md5.Sum(body)
	if r.Header.Get("Content-MD5") != base64.StdEncoding.EncodeToString(sum[:]) || xml.Unmarshal(body, &in) != nil || len(in.Object) > 1000 {
		s3Refuse(w, http.StatusBadRequest, "InvalidDigest")
		return
	}
	for _, o := range in.Object {
		delete(f.objects, o.Key)
	}
	_, _ = io.WriteString(w, `<DeleteResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"></DeleteResult>`)
}

func TestNewS3(t *testing.T) {
	const good = "https://account.r2.example.com"
	if _, err := storage.NewS3(s3Config(good)); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*storage.S3Config){
		"Endpoint":    func(c *storage.S3Config) { c.Endpoint = "http://storage.example.com" },
		"Endpoint ":   func(c *storage.S3Config) { c.Endpoint = good + "/example-files" },
		"Endpoint  ":  func(c *storage.S3Config) { c.Endpoint = "" },
		"Region":      func(c *storage.S3Config) { c.Region = "Wrong/Region" },
		"Bucket":      func(c *storage.S3Config) { c.Bucket = "Example_Files" },
		"Bucket ":     func(c *storage.S3Config) { c.Bucket = "a..b" },
		"Bucket  ":    func(c *storage.S3Config) { c.Bucket = "" },
		"AccessKeyID": func(c *storage.S3Config) { c.AccessKeyID = "" },
		// A line break that came along when the key was pasted.
		"SecretAccessKey": func(c *storage.S3Config) { c.SecretAccessKey = "wrongvalue\n" },
		"AccessKeyID ":    func(c *storage.S3Config) { c.AccessKeyID = "wrong/value" },
	} {
		c := s3Config(good)
		change(&c)
		_, err := storage.NewS3(c)
		if err == nil || !strings.Contains(err.Error(), strings.TrimSpace(name)) {
			t.Errorf("%q: %v", name, err)
			continue
		}
		for _, value := range []string{"wrong", "Wrong", "Example_", "a..b", "example.com", s3Secret} {
			if strings.Contains(err.Error(), value) {
				t.Errorf("%q: the error shows a value: %v", name, err)
			}
		}
	}
}

// A browser leaves the scheme's own port out of the Host it sends, so a link may not hold it.
func TestS3LinkWithoutDefaultPort(t *testing.T) {
	for endpoint, want := range map[string]string{
		"https://account.r2.example.com:443":  "https://account.r2.example.com/",
		"https://account.r2.example.com:8443": "https://account.r2.example.com:8443/",
		"http://127.0.0.1:80":                 "http://127.0.0.1/",
		"https://[2001:db8::443]:443":         "https://[2001:db8::443]/",
	} {
		b, err := storage.NewS3(s3Config(endpoint))
		if err != nil {
			t.Fatal(err)
		}
		up, err := b.SignUpload("a.txt", storage.UploadOptions{Size: 1, Expires: time.Minute, PutOptions: storage.PutOptions{ContentType: "text/plain"}})
		if err != nil || !strings.HasPrefix(up.URL, want) {
			t.Errorf("%s: %s, %v", endpoint, up.URL, err)
		}
	}
}

func TestS3PutAndGet(t *testing.T) {
	b, f := openS3(t)
	ctx := context.Background()
	text := storage.PutOptions{ContentType: "text/plain"}
	put := func(key, body string, o storage.PutOptions) error {
		return b.Put(ctx, key, strings.NewReader(body), int64(len(body)), o)
	}
	for _, k := range []string{"a/b.txt", "empty", "Org/A.b_c-9"} {
		body := "text of " + k
		if k == "empty" {
			body = ""
		}
		if err := put(k, body, text); err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		if got, err := b.Get(ctx, k, 100); err != nil || string(got) != body {
			t.Errorf("%s: %q %v", k, got, err)
		}
	}
	if err := put("a/b.txt", "other", text); !errors.Is(err, storage.ErrExists) || f.objects["a/b.txt"] != "text of a/b.txt" {
		t.Errorf("taken: %v", err)
	}
	if err := put("a/b.txt", "new", storage.PutOptions{ContentType: "video/mp4", CacheControl: "no-cache", Overwrite: true}); err != nil ||
		f.objects["a/b.txt"] != "new" || f.types["a/b.txt"] != "video/mp4" {
		t.Errorf("overwrite: %v", err)
	}
	if _, err := b.Get(ctx, "gone", 10); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("gone: %v", err)
	}
	if _, err := b.Get(ctx, "a/b.txt", 2); !errors.Is(err, storage.ErrTooLarge) {
		t.Errorf("limit: %v", err)
	}
	if err := put("x", "a", storage.PutOptions{}); err == nil {
		t.Error("a Put without a type was accepted")
	}

	// A body that is not the size given is never kept.
	broken := errors.New("the uploader went away")
	for name, c := range map[string]struct {
		body io.Reader
		want error
	}{
		"short": {strings.NewReader("abc"), storage.ErrSize},
		"long":  {strings.NewReader("abcdef"), storage.ErrSize},
		"fails": {io.MultiReader(strings.NewReader("abc"), iotest.ErrReader(broken)), broken},
	} {
		if err := b.Put(ctx, "bad", c.body, 5, text); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := b.Get(ctx, "bad", 10); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("%s: something was kept: %v", name, err)
		}
	}
}

func TestS3ListAndDelete(t *testing.T) {
	b, f := openS3(t)
	ctx := context.Background()
	names := func(folder string) string {
		entries, err := b.List(ctx, folder)
		if err != nil {
			return err.Error()
		}
		var out []string
		for _, e := range entries {
			if e.Folder {
				e.Name += "/"
			}
			out = append(out, e.Name)
		}
		return strings.Join(out, " ")
	}
	for _, k := range []string{"org/c", "org/a", "org/b/1", "org/b/2", "org/", "org2/x", "Org/y", "top"} {
		f.objects[k] = "x"
	}
	for _, pages := range []int{1000, 1} {
		f.pages = pages
		for folder, want := range map[string]string{"": "Org/ org/ org2/ top", "org": "a b/ c", "org/b": "1 2", "nothing": ""} {
			if got := names(folder); got != want {
				t.Errorf("%d a page, %q: %q, want %q", pages, folder, got, want)
			}
		}
	}
	f.pages = 1000
	var many []string
	for i := range 250 {
		k := fmt.Sprintf("many/%d", i)
		f.objects[k] = "x"
		many = append(many, k)
	}
	if err := b.Delete(ctx, append(many, "never-there")...); err != nil || names("many") != "" || names("org") != "a b/ c" {
		t.Errorf("delete: %v, left %q and %q", err, names("many"), names("org"))
	}

	// A storage that keeps saying "more" must not hold the caller for ever.
	asked := 0
	f.before = func(w http.ResponseWriter, _ *http.Request) bool {
		asked++
		_, _ = io.WriteString(w, `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>x</NextContinuationToken></ListBucketResult>`)
		return true
	}
	if _, err := b.List(ctx, ""); err == nil || asked != 100 {
		t.Errorf("endless: %v after %d", err, asked)
	}
	for name, body := range map[string]string{
		"a web page":       `<html><body>Sign in</body></html>`,
		"nothing":          ``,
		"more, but no way": `<ListBucketResult><IsTruncated>true</IsTruncated></ListBucketResult>`,
	} {
		f.before = func(w http.ResponseWriter, _ *http.Request) bool { _, _ = io.WriteString(w, body); return true }
		if _, err := b.List(ctx, ""); err == nil {
			t.Errorf("list took %s", name)
		}
		if err := b.Delete(ctx, "x"); err == nil {
			t.Errorf("delete took %s", name)
		}
	}
	// The answer to a delete is 200 also when a file stayed.
	f.before = func(w http.ResponseWriter, _ *http.Request) bool {
		_, _ = io.WriteString(w, `<DeleteResult><Error><Key>org/a</Key><Code>AccessDenied</Code><Message>no</Message></Error></DeleteResult>`)
		return true
	}
	e := new(storage.Error)
	if err := b.Delete(ctx, "org/a"); !errors.As(err, &e) || e.Code != "AccessDenied" || e.Status != http.StatusForbidden || strings.Contains(err.Error(), "org/a") {
		t.Errorf("a file that stayed: %v", err)
	}
}

func fetch(t *testing.T, method, link, body string, header map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, link, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw)
}

func TestS3SignDownload(t *testing.T) {
	b, f := openS3(t)
	ctx := context.Background()
	f.objects["org/a"] = "film"
	link, err := b.SignDownload(ctx, "org/a", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if status, body := fetch(t, "GET", link, "", nil); status != 200 || body != "film" {
		t.Errorf("%d %q", status, body)
	}
	for name, other := range map[string]string{
		"another file":  strings.Replace(link, "org/a", "org/b", 1),
		"a longer life": strings.Replace(link, "X-Amz-Expires=60", "X-Amz-Expires=6000", 1),
	} {
		if status, _ := fetch(t, "GET", other, "", nil); other == link || status != 403 {
			t.Errorf("%s: %d", name, status)
		}
	}
	if status, _ := fetch(t, "PUT", link, "other", nil); status != 403 || f.objects["org/a"] != "film" {
		t.Errorf("a download link that writes: %d", status)
	}
	if _, err := b.SignDownload(ctx, "gone", time.Minute); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("gone: %v", err)
	}
	for _, d := range []time.Duration{0, 8 * 24 * time.Hour} {
		if _, err := b.SignDownload(ctx, "org/a", d); err == nil {
			t.Errorf("%s was accepted", d)
		}
	}
	// A bucket that is not there answers HEAD with the same bare 404 as a missing file.
	f.before = func(w http.ResponseWriter, _ *http.Request) bool { s3Refuse(w, 404, "NoSuchBucket"); return true }
	e := new(storage.Error)
	if _, err := b.SignDownload(ctx, "org/a", time.Minute); errors.Is(err, storage.ErrNotFound) || !errors.As(err, &e) || e.Code != "NoSuchBucket" {
		t.Errorf("no bucket: %v", err)
	}
}

func TestS3Info(t *testing.T) {
	b, f := openS3(t)
	ctx := context.Background()
	f.objects["org/a"], f.types["org/a"] = "film", "video/mp4"
	f.objects["empty"], f.types["empty"] = "", "text/plain"
	var methods []string
	f.before = func(_ http.ResponseWriter, r *http.Request) bool { methods = append(methods, r.Method); return false }
	for key, want := range map[string]storage.Info{"org/a": {Size: 4, ContentType: "video/mp4"}, "empty": {ContentType: "text/plain"}} {
		if got, err := b.Info(ctx, key); err != nil || got != want {
			t.Errorf("%s: %+v %v", key, got, err)
		}
	}
	if !slices.Equal(methods, []string{"HEAD", "HEAD"}) {
		t.Errorf("asked with %v", methods)
	}
	if _, err := b.Info(ctx, "gone"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("gone: %v", err)
	}
	if _, err := b.Info(ctx, "../a"); !errors.Is(err, storage.ErrKey) {
		t.Errorf("key: %v", err)
	}
	// Without a length the file may have any size, so it must not read as empty.
	f.before = func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(200); return true }
	if got, err := b.Info(ctx, "org/a"); err == nil {
		t.Errorf("no length: %+v", got)
	}
	e := new(storage.Error)
	for code, status := range map[string]int{"NoSuchBucket": 404, "": 403} {
		f.before = func(w http.ResponseWriter, _ *http.Request) bool { s3Refuse(w, status, code); return true }
		if _, err := b.Info(ctx, "org/a"); errors.Is(err, storage.ErrNotFound) || !errors.As(err, &e) || e.Op != "info" || e.Status != status || e.Code != code {
			t.Errorf("%d: %v", status, err)
		}
	}
}

func TestS3SignUpload(t *testing.T) {
	b, f := openS3(t)
	o := storage.UploadOptions{Size: 4, Expires: time.Minute, PutOptions: storage.PutOptions{ContentType: "video/mp4"}}
	up, err := b.SignUpload("org/a", o)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"Content-Type": "video/mp4", "If-None-Match": "*"}; !maps.Equal(up.Header, want) {
		t.Errorf("header: %v", up.Header)
	}
	with := func(name, value string) map[string]string {
		h := maps.Clone(up.Header)
		if h[name] = value; value == "" {
			delete(h, name)
		}
		return h
	}
	for name, c := range map[string]struct {
		body   string
		header map[string]string
	}{
		"a bigger file":     {"films", up.Header},
		"another type":      {"film", with("Content-Type", "text/html")},
		"without the guard": {"film", with("If-None-Match", "")},
	} {
		if status, _ := fetch(t, "PUT", up.URL, c.body, c.header); status != 403 {
			t.Errorf("%s: %d", name, status)
		}
	}
	if len(f.objects) != 0 {
		t.Errorf("kept: %v", f.objects)
	}
	if status, body := fetch(t, "PUT", up.URL, "film", up.Header); status != 200 || f.objects["org/a"] != "film" || f.types["org/a"] != "video/mp4" {
		t.Errorf("%d %s", status, body)
	}
	if status, _ := fetch(t, "PUT", up.URL, "play", up.Header); status != 412 || f.objects["org/a"] != "film" {
		t.Errorf("used again: %d", status)
	}
	o.Overwrite, o.CacheControl = true, "no-cache"
	if up, err = b.SignUpload("org/a", o); err != nil || up.Header["Cache-Control"] != "no-cache" || up.Header["If-None-Match"] != "" {
		t.Fatal(up.Header, err)
	}
	if status, _ := fetch(t, "PUT", up.URL, "play", up.Header); status != 200 || f.objects["org/a"] != "play" {
		t.Errorf("overwrite: %d", status)
	}

	for name, change := range map[string]func(*storage.UploadOptions){
		"size":    func(o *storage.UploadOptions) { o.Size = -1 },
		"type":    func(o *storage.UploadOptions) { o.ContentType = "" },
		"expires": func(o *storage.UploadOptions) { o.Expires = 0 },
	} {
		bad := o
		change(&bad)
		if _, err := b.SignUpload("org/a", bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := b.SignUpload("../a", o); !errors.Is(err, storage.ErrKey) {
		t.Errorf("key: %v", err)
	}
	supabase, err := storage.New(config("https://example.com"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := supabase.SignUpload("org/a", o); !errors.Is(err, storage.ErrNoUpload) {
		t.Errorf("Supabase: %v", err)
	}
}

func TestS3Errors(t *testing.T) {
	b, f := openS3(t)
	ctx := context.Background()
	if err := b.Check(ctx); err != nil {
		t.Fatal(err)
	}
	put := func() error {
		return b.Put(ctx, "org/a", strings.NewReader("film"), 4, storage.PutOptions{ContentType: "video/mp4"})
	}
	for name, c := range map[string]struct {
		status int
		code   string
		want   error
	}{
		"too large":        {400, "EntityTooLarge", storage.ErrTooLarge},
		"too large, plain": {413, "", storage.ErrTooLarge},
		"no bucket":        {404, "NoSuchBucket", nil},
		"wrong key":        {403, "InvalidAccessKeyId", nil},
		"two at once":      {409, "ConditionalRequestConflict", nil},
		"redirect":         {307, "TemporaryRedirect", nil},
		"broken":           {503, "SlowDown", nil},
		"odd code":         {500, "org/a is \n secret", nil},
	} {
		f.before = func(w http.ResponseWriter, _ *http.Request) bool {
			w.Header().Set("Location", "/elsewhere")
			s3Refuse(w, c.status, c.code)
			return true
		}
		for op, err := range map[string]error{"put": put(), "check": b.Check(ctx)} {
			e := new(storage.Error)
			if !errors.As(err, &e) || e.Op != op || e.Status != c.status || (name != "odd code" && e.Code != c.code) {
				t.Errorf("%s, %s: %v", name, op, err)
				continue
			}
			for _, known := range []error{storage.ErrTooLarge, storage.ErrNotFound, storage.ErrExists} {
				if errors.Is(err, known) != (known == c.want) {
					t.Errorf("%s, %s: is %v: %v", name, op, known, errors.Is(err, known))
				}
			}
			for _, hidden := range []string{"org/a", "secret", "EXAMPLEKEY", "example-files", "127.0.0.1", "Supabase"} {
				if strings.Contains(err.Error(), hidden) {
					t.Errorf("%s: the error shows %q: %v", name, hidden, err)
				}
			}
		}
	}

	f.before = func(w http.ResponseWriter, _ *http.Request) bool { panic(http.ErrAbortHandler) }
	e := new(storage.Error)
	if err := b.Check(ctx); !errors.As(err, &e) || e.Status != 0 || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("no answer: %v", err)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := b.Get(stopped, "org/a", 10); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped: %v", err)
	}
}
