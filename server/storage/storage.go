// Package storage keeps a product's files in one bucket: upload, read, list, delete and signed links.
// It holds no keys, names or limits of a product; who may see a file is the product's check, made
// before it calls this package. New opens a bucket of Supabase Storage, over its REST API, and NewS3
// one of a storage with the S3 API, such as Cloudflare R2 or AWS S3. Both give the same Bucket.
//
// In Supabase the product reaches the bucket with a token of a Postgres role of its own, whose row-level
// security policies on storage.objects name that one bucket (README, "Files in Supabase Storage").
// It gives the email and password of an account with that role, and the package signs in and renews
// the token by itself, or it gives a long-lived token.
// Two of Supabase's answers cannot be told from success, so check the policies once when they are
// made: List answers nothing, and Delete answers done, for a bucket or an object that the role
// cannot see.
package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultBodyTimeout = 5 * time.Minute
	metaTimeout        = 15 * time.Second

	// MaxKey is the longest key in bytes.
	MaxKey = 512
	// MaxExpiry is the longest life of a signed link.
	MaxExpiry = 7 * 24 * time.Hour

	deleteBatch = 100
	listPage    = 1000
	listPages   = 100
	maxAnswer   = 8 << 20 // of a JSON answer; a full list page is well under 1 MB
)

var (
	// ErrKey is a key or prefix ValidKey refuses. Nothing was sent.
	ErrKey = errors.New("storage: not a valid key")
	// ErrNotFound means that the object is not there, or that the role cannot see it.
	ErrNotFound = errors.New("storage: no such object")
	// ErrExists means that the key is taken and Overwrite was not asked for.
	ErrExists = errors.New("storage: the object already exists")
	// ErrTooLarge means that the file is over the bucket's or the project's limit (Put), or over
	// the caller's limit (Get).
	ErrTooLarge = errors.New("storage: the file is too large")
	// ErrSize means that the body was shorter or longer than the size given to Put.
	ErrSize = errors.New("storage: the body is not the size given")
	// ErrNoUpload means that SignUpload was called on a Bucket of New: only NewS3 has upload links.
	ErrNoUpload = errors.New("storage: signed upload links need a bucket opened with NewS3")

	errTooMany = errors.New("storage: list: more than 100,000 entries")
)

// Error is a request that Storage refused or did not answer. It names no key, bucket, address or
// credential, so it can be logged. errors.Is finds ErrNotFound, ErrExists, ErrTooLarge and ErrSignIn in
// it, and context.Canceled or context.DeadlineExceeded when that is why there is no answer.
type Error struct {
	Op     string // put, get, info, list, delete, sign or check; or sign in, the account's own sign-in
	Status int    // the status in the answer's body, or else the HTTP status; 0 for no answer
	Code   string // the storage's code, such as AccessDenied or NoSuchBucket; may be empty
	cause  error
	from   string // who answered; empty is Supabase
}

func (e *Error) Error() string {
	from := "Supabase Storage"
	if e.Op == "sign in" {
		from = "Supabase Auth"
	}
	if e.from != "" {
		from = e.from
	}
	switch {
	case e.Status == 0 && e.cause != nil:
		return "storage: " + e.Op + ": " + e.cause.Error()
	case e.Status == 0:
		return "storage: " + e.Op + ": " + from + " could not be reached"
	case e.Code != "":
		return fmt.Sprintf("storage: %s: %s answered %d %s", e.Op, from, e.Status, e.Code)
	}
	return fmt.Sprintf("storage: %s: %s answered %d", e.Op, from, e.Status)
}

func (e *Error) Unwrap() error { return e.cause }

// Config is one bucket and the credentials for it.
type Config struct {
	// URL is the project's address, https://<ref>.supabase.co, without a path. http only on
	// loopback.
	URL string
	// Key is the project's publishable key (sb_publishable_…, or the older anon key).
	Key string
	// Email and Password are those of a Supabase Auth user of the project whose role is Role. The
	// first call signs in, and a later one renews the token before it ends. Password is secret.
	Email, Password string
	// Token is a JWT of the project for Role, instead of Email and Password: it works until it
	// expires. Secret.
	Token string
	// Role is the Postgres role the token must be for, such as example_storage. New refuses another
	// Token, so a pasted service key, which opens every bucket of the project, stops the server. A
	// product that still runs on the service key says so with "service_role", and may then give
	// that key as Key too.
	Role string
	// Bucket is the bucket's name.
	Bucket string
	// BodyTimeout is the longest one Put or Get takes; default 5 minutes. A shorter deadline of
	// the context wins. Every other request takes at most 15 seconds.
	BodyTimeout time.Duration
}

// Bucket is one bucket, opened with New or NewS3. It is safe for concurrent use.
type Bucket struct {
	base        string // https://<ref>.supabase.co
	name        string
	key         string
	token       string   // or account
	account     *account // nil with a fixed token
	bodyTimeout time.Duration
	client      *http.Client
	s3          *s3 // nil for Supabase
}

var (
	bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	notVisible = regexp.MustCompile(`[^!-~]`)
	control    = regexp.MustCompile(`[\x00-\x1f\x7f]`)
)

// New checks c, so a mistake stops the server at start. Its errors name the field and never the
// value. It sends nothing.
func New(c Config) (*Bucket, error) {
	base, err := origin(c.URL)
	if err != nil {
		return nil, errors.New("storage: URL must be the project's https address without a path")
	}
	if !bucketName.MatchString(c.Bucket) {
		return nil, errors.New("storage: Bucket must be a bucket name (lower-case letters, digits, - and _)")
	}
	if c.Role == "" {
		return nil, errors.New("storage: Role is required")
	}
	signsIn := c.Email != "" || c.Password != ""
	switch {
	case signsIn && c.Token != "":
		return nil, errors.New("storage: give Token, or Email and Password, not both")
	case signsIn && (c.Email == "" || c.Password == ""):
		return nil, errors.New("storage: Email and Password go together")
	case signsIn && c.Role == "service_role":
		return nil, errors.New("storage: an account must have a role of its own, not service_role")
	case signsIn && (notVisible.MatchString(c.Email) || control.MatchString(c.Password)):
		return nil, errors.New("storage: Email must hold no spaces, and neither it nor Password a line break")
	case !signsIn && tokenRole(c.Token) != c.Role:
		return nil, errors.New("storage: Token must be a token for Role")
	}
	if c.Key == "" {
		return nil, errors.New("storage: Key is required")
	}
	// net/http refuses these in a header, and that would look like a network failure.
	if notVisible.MatchString(c.Token) || notVisible.MatchString(c.Key) {
		return nil, errors.New("storage: Token and Key must hold visible ASCII characters only, without spaces or line breaks")
	}
	if secretKey(c.Key) && c.Role != "service_role" {
		return nil, errors.New("storage: Key must be the publishable key, not a secret one")
	}
	if c.BodyTimeout <= 0 {
		c.BodyTimeout = defaultBodyTimeout
	}
	b := &Bucket{
		base: base, name: c.Bucket, key: c.Key, token: c.Token, bodyTimeout: c.BodyTimeout,
		client: newClient(),
	}
	if signsIn {
		b.account = &account{client: b.client, url: b.base + "/auth/v1/token?grant_type=password",
			key: c.Key, email: c.Email, password: c.Password, role: c.Role}
	}
	return b, nil
}

// origin is raw as scheme://host, when it is no more than that: https, or http on loopback. The
// scheme's own port is left out: browsers never send it, and a signed link holds the host as sent.
func origin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname()))) {
		return "", errors.New("storage: not an address")
	}
	port := map[string]string{"https": ":443", "http": ":80"}[u.Scheme]
	return u.Scheme + "://" + strings.TrimSuffix(strings.ToLower(u.Host), port), nil
}

// newClient follows no redirect, so the credentials go nowhere else.
func newClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Check asks Storage for the bucket itself, signing in first when the Bucket has an account: for a
// settings form, or once after the setup. The role needs the read policy on storage.buckets (README).
// ErrSignIn is a refused account and ErrRole one with another role; Error.Code NoSuchBucket is a wrong
// bucket name, a missing policy or, with a fixed Token, one that has expired. It does not try the
// policies on the files. On S3 storage it lists one file, so it finds a wrong key, bucket or region, and
// does not try whether the key may write.
func (b *Bucket) Check(ctx context.Context) error {
	if b.s3 != nil {
		return b.s3.check(ctx, "check")
	}
	return b.call(ctx, "check", http.MethodGet, "bucket/"+b.name, nil, nil)
}

var keySegment = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// ValidKey says whether key is one this package sends: segments of A-Z a-z 0-9 . _ - joined with
// single slashes, none of them . or .., at most MaxKey bytes. A name a person typed belongs in the
// product's table, not in a key.
func ValidKey(key string) bool {
	if len(key) > MaxKey {
		return false
	}
	for s := range strings.SplitSeq(key, "/") {
		if !keySegment.MatchString(s) || s == "." || s == ".." {
			return false
		}
	}
	return true
}

// PutOptions are what Storage keeps beside the bytes.
type PutOptions struct {
	// ContentType is what Storage serves the file as. Required; the product decides it from the
	// bytes, not from what the uploader says.
	ContentType string
	// Overwrite replaces an object that is already there. Without it, a taken key is ErrExists.
	// The role then needs an update policy too.
	Overwrite bool
	// CacheControl is the Cache-Control that Storage serves, such as no-cache; empty leaves
	// Supabase's default, and none on S3 storage.
	CacheControl string
}

func (o PutOptions) check() error {
	if o.ContentType == "" {
		return errors.New("storage: ContentType is required")
	}
	if control.MatchString(o.ContentType) || control.MatchString(o.CacheControl) {
		return errors.New("storage: ContentType and CacheControl must hold no line breaks or other control characters")
	}
	return nil
}

// Put uploads size bytes of body under key, without holding them in memory. A body that fails, ends
// early or goes on past size is an error (its own, or ErrSize), and Storage keeps nothing of it.
//
// After an error with no answer (Error.Status is 0) the object may be there all the same: Delete it,
// or Put it again with Overwrite. When Storage refuses early, body may still be read for a moment
// after Put returns.
func (b *Bucket) Put(ctx context.Context, key string, body io.Reader, size int64, o PutOptions) error {
	if !ValidKey(key) {
		return ErrKey
	}
	if err := o.check(); err != nil {
		return err
	}
	if size < 0 {
		return ErrSize
	}
	ctx, cancel := context.WithTimeout(ctx, b.bodyTimeout)
	defer cancel()
	src := &source{r: body, left: size}
	var send io.Reader = src
	if size == 0 {
		// net/http reads a length of 0 with a body as an unknown length.
		if _, err := io.Copy(io.Discard, src); err != nil {
			return bodyError(err)
		}
		send = http.NoBody
	}
	if b.s3 != nil {
		return b.s3.put(ctx, key, src, send, size, o)
	}
	req, err := b.request(ctx, http.MethodPost, "object/"+b.name+"/"+key, send)
	if err != nil {
		return err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", o.ContentType)
	if o.CacheControl != "" {
		req.Header.Set("Cache-Control", o.CacheControl)
	}
	if o.Overwrite {
		req.Header.Set("x-upsert", "true")
	}
	res, err := b.client.Do(req)
	if err != nil {
		if bad := src.failed(); bad != nil {
			return bodyError(bad)
		}
		return noAnswer("put", ctx)
	}
	defer drain(res)
	return refused("put", res)
}

// Get reads the object at key, at most limit bytes of it: a larger one is ErrTooLarge.
func (b *Bucket) Get(ctx context.Context, key string, limit int64) ([]byte, error) {
	if !ValidKey(key) {
		return nil, ErrKey
	}
	ctx, cancel := context.WithTimeout(ctx, b.bodyTimeout)
	defer cancel()
	res, err := b.open(ctx, key)
	if err != nil {
		return nil, err
	}
	defer drain(res)
	if res.ContentLength > limit {
		return nil, ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit))
	if err != nil {
		return nil, b.noAnswer("get", ctx)
	}
	switch n, err := io.ReadFull(res.Body, make([]byte, 1)); {
	case n > 0:
		return nil, ErrTooLarge
	case err != io.EOF: // cut off after exactly limit bytes
		return nil, b.noAnswer("get", ctx)
	}
	return data, nil
}

// open asks for the object at key; the answer is a good one, and open.
func (b *Bucket) open(ctx context.Context, key string) (*http.Response, error) {
	if b.s3 != nil {
		return b.s3.get(ctx, key)
	}
	req, err := b.request(ctx, http.MethodGet, "object/"+b.name+"/"+key, nil)
	if err != nil {
		return nil, err
	}
	res, err := b.client.Do(req)
	if err != nil {
		return nil, noAnswer("get", ctx)
	}
	if err := refused("get", res); err != nil {
		drain(res)
		return nil, err
	}
	return res, nil
}

func (b *Bucket) noAnswer(op string, ctx context.Context) error {
	if b.s3 != nil {
		return noAnswerS3(op, ctx)
	}
	return noAnswer(op, ctx)
}

// Info is what Storage says about an object, without its bytes.
type Info struct {
	Size int64 // in bytes
	// ContentType is the one the object was uploaded with, not one read from its bytes. Empty when
	// Storage has none.
	ContentType string
}

// Info asks for the size and the content type of the object at key, without downloading it. An object
// that is not there is ErrNotFound. Use it to check what a signed upload left, or that a file exists.
func (b *Bucket) Info(ctx context.Context, key string) (Info, error) {
	if !ValidKey(key) {
		return Info{}, ErrKey
	}
	if b.s3 != nil {
		return b.s3.info(ctx, key)
	}
	var answer struct {
		Size        *int64 `json:"size"`
		ContentType string `json:"content_type"`
	}
	// Not HEAD on the object: a refusal of that has no body, so nothing tells a missing object from
	// a token that expired.
	if err := b.call(ctx, "info", http.MethodGet, "object/info/"+b.name+"/"+key, nil, &answer); err != nil {
		return Info{}, err
	}
	if answer.Size == nil || *answer.Size < 0 {
		return Info{}, errors.New("storage: info: unreadable answer")
	}
	return Info{Size: *answer.Size, ContentType: answer.ContentType}, nil
}

// Delete deletes the objects at keys, 100 to a request. One that is not there is not an error, and
// neither is one the role cannot see, so the role needs a read policy as well as a delete policy. It
// stops at the first failure; calling it again with the same keys finishes the work.
func (b *Bucket) Delete(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		if !ValidKey(k) {
			return ErrKey
		}
	}
	for batch := range slices.Chunk(keys, deleteBatch) {
		if b.s3 != nil {
			if err := b.s3.deleteBatch(ctx, batch); err != nil {
				return err
			}
			continue
		}
		if err := b.call(ctx, "delete", http.MethodDelete, "object/"+b.name, map[string]any{"prefixes": batch}, nil); err != nil {
			return err
		}
	}
	return nil
}

// Entry is one row of a List: a file, or a folder that holds files.
type Entry struct {
	Name   string // the last segment only
	Folder bool
}

// List is what is directly under a folder, by name; folder "" is the whole bucket's top level. An
// empty folder, and one that is not there, list nothing. Supabase compares the folder without regard
// to case, so keep keys that differ only in case out of one bucket. More than 100,000 entries are an
// error, never a cut-off list.
func (b *Bucket) List(ctx context.Context, folder string) ([]Entry, error) {
	prefix := ""
	if folder != "" {
		if !ValidKey(folder) {
			return nil, ErrKey
		}
		prefix = folder + "/"
	}
	if b.s3 != nil {
		return b.s3.list(ctx, prefix)
	}
	entries := []Entry{}
	for page := range listPages {
		var rows []struct {
			Name string  `json:"name"`
			ID   *string `json:"id"` // null for a folder
		}
		if err := b.call(ctx, "list", http.MethodPost, "object/list/"+b.name, map[string]any{
			"prefix": prefix, "limit": listPage, "offset": page * listPage,
			"sortBy": map[string]string{"column": "name", "order": "asc"},
		}, &rows); err != nil {
			return nil, err
		}
		for _, r := range rows {
			entries = append(entries, Entry{Name: r.Name, Folder: r.ID == nil})
		}
		if len(rows) < listPage {
			return entries, nil
		}
	}
	return nil, errTooMany
}

// SignDownload is a link that downloads the object at key, with no sign-in, until expires has passed
// (whole seconds, from 1 second to MaxExpiry). It answers byte ranges, so a player can seek. Check
// that the person may have the file first. The link is a credential and cannot be taken back alone:
// never log it, and keep expires short. An object that is not there is ErrNotFound.
func (b *Bucket) SignDownload(ctx context.Context, key string, expires time.Duration) (string, error) {
	if !ValidKey(key) {
		return "", ErrKey
	}
	if err := checkExpiry(expires); err != nil {
		return "", err
	}
	if b.s3 != nil {
		return b.s3.signDownload(ctx, key, expires)
	}
	var answer struct {
		SignedURL string `json:"signedURL"`
	}
	path := "object/sign/" + b.name + "/" + key
	if err := b.call(ctx, "sign", http.MethodPost, path, map[string]any{"expiresIn": int(expires / time.Second)}, &answer); err != nil {
		return "", err
	}
	// The answer is /object/sign/<bucket>/<key>?token=…, relative to /storage/v1. Only its token is
	// used, so an odd answer can never send a person to another address.
	u, err := url.Parse(answer.SignedURL)
	if err != nil || u.Query().Get("token") == "" {
		return "", errors.New("storage: sign: unreadable answer")
	}
	return b.base + "/storage/v1/" + path + "?token=" + url.QueryEscape(u.Query().Get("token")), nil
}

func checkExpiry(d time.Duration) error {
	if d < time.Second || d > MaxExpiry {
		return errors.New("storage: expires must be from 1 second to 7 days")
	}
	return nil
}

func (b *Bucket) request(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	token := b.token
	if b.account != nil {
		var err error
		if token, err = b.account.current(ctx); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, b.base+"/storage/v1/"+path, body)
	if err != nil {
		return nil, errors.New("storage: could not make the request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("apikey", b.key)
	return req, nil
}

// call sends one JSON request, without a body when in is nil, and reads its JSON answer into out, unless out is nil.
func (b *Bucket) call(ctx context.Context, op, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, metaTimeout)
	defer cancel()
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := b.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := b.client.Do(req)
	if err != nil {
		return noAnswer(op, ctx)
	}
	defer drain(res)
	if err := refused(op, res); err != nil || out == nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return noAnswer(op, ctx)
	}
	if json.Unmarshal(raw, out) != nil {
		return errors.New("storage: " + op + ": unreadable answer")
	}
	return nil
}

func noAnswer(op string, ctx context.Context) error { return &Error{Op: op, cause: ctx.Err()} }

func drain(res *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10)) // so the connection is reused
	res.Body.Close()
}

var codeWord = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)

// refused is nil for a 2xx answer. Storage answers most refusals with HTTP 400 and the real status
// in the body: {"statusCode":"404","error":"not_found","message":"Object not found","code":"NoSuchKey"}.
func refused(op string, res *http.Response) error {
	if res.StatusCode/100 == 2 {
		return nil
	}
	e := &Error{Op: op, Status: res.StatusCode}
	var body struct {
		StatusCode any    `json:"statusCode"`
		Error      string `json:"error"`
		Code       string `json:"code"`
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<10))
	if json.Unmarshal(raw, &body) == nil {
		if n, err := strconv.Atoi(fmt.Sprint(body.StatusCode)); err == nil && n >= 400 && n <= 599 {
			e.Status = n
		}
		if codeWord.MatchString(body.Code) {
			e.Code = body.Code
		}
	}
	switch {
	// Not every 404 is a missing object: Get answers an expired token with 404 NoSuchBucket.
	case e.Code == "NoSuchKey" || e.Code == "" && body.Error == "not_found":
		e.cause = ErrNotFound
	case e.Status == http.StatusConflict:
		e.cause = ErrExists
	case e.Status == http.StatusRequestEntityTooLarge:
		e.cause = ErrTooLarge
	}
	return e
}

// source is the body of a Put. It checks the size and keeps the first failure, which net/http
// reports only inside an error of its own.
type source struct {
	r    io.Reader
	left int64
	mu   sync.Mutex
	err  error
}

func (s *source) Read(p []byte) (int, error) {
	if s.left == 0 {
		// The last byte is out only once the body has ended too.
		return 0, s.keep(s.end())
	}
	if int64(len(p)) > s.left {
		p = p[:s.left]
	}
	n, err := s.r.Read(p)
	s.left -= int64(n)
	if err == io.EOF && s.left > 0 {
		err = ErrSize
	}
	if s.left == 0 && (err == nil || err == io.EOF) {
		// Checked before the last bytes go out: after them Storage would keep the file.
		if err == nil {
			err = s.end()
		}
		if err != io.EOF {
			n = 0
		}
	}
	return n, s.keep(err)
}

// end reads past the last expected byte: io.EOF when the body ends there.
func (s *source) end() error {
	n, err := io.ReadFull(s.r, make([]byte, 1))
	if n > 0 {
		return ErrSize
	}
	return err
}

func (s *source) keep(err error) error {
	if err != nil && err != io.EOF {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.err == nil {
			s.err = err
		}
	}
	return err
}

func (s *source) failed() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

func bodyError(err error) error {
	if errors.Is(err, ErrSize) {
		return ErrSize
	}
	return fmt.Errorf("storage: put: reading the body: %w", err)
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// secretKey says whether key is one that passes row-level security: a secret key, or a JWT whose
// role is anything but anon.
func secretKey(key string) bool {
	if strings.HasPrefix(key, "sb_") {
		return !strings.HasPrefix(key, "sb_publishable_")
	}
	return strings.Count(key, ".") == 2 && tokenRole(key) != "anon"
}

// tokenRole is the role a JWT is for, or "". The signature does not matter here: Supabase checks
// it, and this only catches a pasted mistake.
func tokenRole(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return ""
	}
	var claims struct {
		Role string `json:"role"`
	}
	if json.Unmarshal(raw, &claims) != nil {
		return ""
	}
	return claims.Role
}
