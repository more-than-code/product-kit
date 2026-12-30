package storage

import (
	"bytes"
	"cmp"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// S3Config is one bucket of a storage that speaks the S3 API, such as Cloudflare R2 or AWS S3, and
// the access key for it. Give each product a key that opens its own bucket only.
type S3Config struct {
	// Endpoint is the storage's address without the bucket and without a path, such as
	// https://<account id>.r2.cloudflarestorage.com or https://s3.eu-west-1.amazonaws.com. http
	// only on loopback. Signed links are on this address too, so browsers must reach it.
	Endpoint string
	// Region is the bucket's region; empty is auto, which is right for R2.
	Region string
	// Bucket is the bucket's name.
	Bucket string
	// AccessKeyID and SecretAccessKey are the key. SecretAccessKey is secret.
	AccessKeyID, SecretAccessKey string
	// BodyTimeout is as in Config.
	BodyTimeout time.Duration
}

// s3 is the part of a Bucket that speaks the S3 API.
type s3 struct {
	base, bucket string // https://host, and the name
	signer       signer
	client       *http.Client
}

var (
	s3BucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	regionName   = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)
)

// NewS3 is New for a storage with the S3 API: the same Bucket, with the same calls and errors. It
// checks c, its errors name the field and never the value, and it sends nothing. What differs from
// Supabase: List and every key tell upper from lower case, and SignUpload works.
func NewS3(c S3Config) (*Bucket, error) {
	base, err := origin(c.Endpoint)
	if err != nil {
		return nil, errors.New("storage: Endpoint must be the storage's https address without a path")
	}
	c.Region = cmp.Or(c.Region, "auto")
	switch {
	case !regionName.MatchString(c.Region):
		return nil, errors.New("storage: Region must be a region name (lower-case letters, digits and -), or empty")
	case !s3BucketName.MatchString(c.Bucket) || strings.Contains(c.Bucket, ".."):
		return nil, errors.New("storage: Bucket must be a bucket name (3 to 63 lower-case letters, digits, - and .)")
	case c.AccessKeyID == "" || c.SecretAccessKey == "":
		return nil, errors.New("storage: AccessKeyID and SecretAccessKey are required")
	case notVisible.MatchString(c.AccessKeyID) || strings.ContainsAny(c.AccessKeyID, "/,") || notVisible.MatchString(c.SecretAccessKey):
		return nil, errors.New("storage: AccessKeyID and SecretAccessKey must hold visible ASCII characters only, without spaces or line breaks")
	}
	if c.BodyTimeout <= 0 {
		c.BodyTimeout = defaultBodyTimeout
	}
	client := newClient()
	return &Bucket{
		base: base, name: c.Bucket, bodyTimeout: c.BodyTimeout, client: client,
		s3: &s3{
			base: base, bucket: c.Bucket, client: client,
			signer: signer{id: c.AccessKeyID, secret: c.SecretAccessKey, region: c.Region},
		},
	}, nil
}

// Upload is a signed upload: one PUT of the file to URL, with every header of Header as it is.
type Upload struct {
	URL    string
	Header map[string]string
}

// UploadOptions say what one signed upload may store. What is set here is part of the signature, and
// the storage refuses an upload that differs from it. It does not refuse a header that was not signed:
// without CacheControl, the sender may add a Cache-Control of its own, and always a Content-Encoding,
// and both are stored with the file. Set CacheControl where it matters.
type UploadOptions struct {
	// Size is the file's exact size in bytes.
	Size int64
	// Expires is how long the upload may start, from 1 second to MaxExpiry in whole seconds. Until
	// then the link may be used again: without Overwrite, only while the key is free.
	Expires time.Duration
	PutOptions
}

// SignUpload is a link with which someone else, such as a browser, uploads one file to key straight
// into the storage. Check first that the person may, and that size and type are allowed. The link is
// a credential: never log it. It sends nothing, so it does not say whether the key is taken; the
// upload then answers 412. Look at what arrived before the product relies on it: Info says whether it
// is there, and the storage checks the size and the declared type, not what is in the file.
//
// A browser needs a CORS rule on the bucket (README, "Files in S3 storage"). It sets Content-Length
// by itself, which is why Header leaves it out. Only a Bucket of NewS3 can do this; one of New
// answers ErrNoUpload.
func (b *Bucket) SignUpload(key string, o UploadOptions) (Upload, error) {
	if b.s3 == nil {
		return Upload{}, ErrNoUpload
	}
	if !ValidKey(key) {
		return Upload{}, ErrKey
	}
	if err := o.check(); err != nil {
		return Upload{}, err
	}
	if o.Size < 0 {
		return Upload{}, ErrSize
	}
	if err := checkExpiry(o.Expires); err != nil {
		return Upload{}, err
	}
	header := putHeader(o.PutOptions)
	signed := header.Clone()
	signed.Set("Content-Length", strconv.FormatInt(o.Size, 10))
	link, err := b.s3.link(http.MethodPut, key, signed, o.Expires)
	if err != nil {
		return Upload{}, err
	}
	up := Upload{URL: link, Header: map[string]string{}}
	for name := range header {
		up.Header[name] = header.Get(name)
	}
	return up, nil
}

func putHeader(o PutOptions) http.Header {
	h := http.Header{"Content-Type": {o.ContentType}}
	if o.CacheControl != "" {
		h.Set("Cache-Control", o.CacheControl)
	}
	if !o.Overwrite {
		h.Set("If-None-Match", "*")
	}
	return h
}

func (s *s3) url(key string) string {
	u := s.base + "/" + s.bucket
	if key != "" {
		u += "/" + key // ValidKey holds nothing that needs escaping
	}
	return u
}

func (s *s3) link(method, key string, h http.Header, expires time.Duration) (string, error) {
	req, err := http.NewRequest(method, s.url(key), nil)
	if err != nil {
		return "", errors.New("storage: could not make the request")
	}
	if h != nil {
		req.Header = h
	}
	return s.signer.presign(req, expires, time.Now()), nil
}

// do signs and sends one request. The answer is open; a refusal is an error and closed.
func (s *s3) do(ctx context.Context, op, method, key string, q url.Values, h http.Header, body io.Reader, size int64, hash string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, s.url(key), body)
	if err != nil {
		return nil, errors.New("storage: could not make the request")
	}
	req.URL.RawQuery = q.Encode()
	if h != nil {
		req.Header = h
	}
	req.ContentLength = size
	s.signer.sign(req, hash, time.Now())
	// Not signed, because a proxy may change it. It keeps net/http from asking for gzip and
	// unpacking what the storage then sends.
	req.Header.Set("Accept-Encoding", "identity")
	res, err := s.client.Do(req)
	if err != nil {
		return nil, noAnswerS3(op, ctx)
	}
	if err := refusedS3(op, res); err != nil {
		drain(res)
		return nil, err
	}
	return res, nil
}

// call is do for a small request, and reads the XML answer into out, whose root element must be the
// expected one: a page of something else that answers 200 is an error.
func (s *s3) call(ctx context.Context, op, method string, q url.Values, h http.Header, in []byte, out any) error {
	ctx, cancel := context.WithTimeout(ctx, metaTimeout)
	defer cancel()
	var body io.Reader
	if in != nil {
		body = bytes.NewReader(in)
	}
	res, err := s.do(ctx, op, method, "", q, h, body, int64(len(in)), sha256Hex(in))
	if err != nil {
		return err
	}
	defer drain(res)
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return noAnswerS3(op, ctx)
	}
	if xml.Unmarshal(raw, out) != nil {
		return errors.New("storage: " + op + ": unreadable answer")
	}
	return nil
}

func (s *s3) check(ctx context.Context, op string) error {
	return s.call(ctx, op, http.MethodGet, url.Values{"list-type": {"2"}, "max-keys": {"1"}}, nil, nil, &listAnswer{})
}

func (s *s3) put(ctx context.Context, key string, src *source, body io.Reader, size int64, o PutOptions) error {
	// Over https the connection already protects the bytes, so they need no hash of their own and
	// can be streamed.
	res, err := s.do(ctx, "put", http.MethodPut, key, nil, putHeader(o), body, size, unsignedPayload)
	if err == nil {
		drain(res)
		return nil
	}
	if e := (*Error)(nil); errors.As(err, &e) && e.Status == 0 {
		if bad := src.failed(); bad != nil {
			return bodyError(bad)
		}
	}
	return err
}

func (s *s3) get(ctx context.Context, key string) (*http.Response, error) {
	return s.do(ctx, "get", http.MethodGet, key, nil, nil, nil, 0, emptyHash)
}

type deleteRequest struct {
	XMLName xml.Name `xml:"http://s3.amazonaws.com/doc/2006-03-01/ Delete"`
	Quiet   bool
	Object  []struct{ Key string }
}

func (s *s3) deleteBatch(ctx context.Context, keys []string) error {
	in := deleteRequest{Quiet: true}
	for _, k := range keys {
		in.Object = append(in.Object, struct{ Key string }{k})
	}
	raw, err := xml.Marshal(in)
	if err != nil {
		return err
	}
	// The S3 API requires this header here. It only finds a damaged request; the signature, with
	// SHA-256, is what proves who sent it.
	sum := md5.Sum(raw)
	h := http.Header{"Content-Type": {"application/xml"}, "Content-Md5": {base64.StdEncoding.EncodeToString(sum[:])}}
	var out struct {
		XMLName xml.Name `xml:"DeleteResult"`
		Error   []struct{ Code string }
	}
	if err := s.call(ctx, "delete", http.MethodPost, url.Values{"delete": {""}}, h, raw, &out); err != nil {
		return err
	}
	for _, f := range out.Error {
		if f.Code == "NoSuchKey" {
			continue
		}
		e := &Error{Op: "delete", Status: http.StatusInternalServerError, from: s3Name}
		if f.Code == "AccessDenied" {
			e.Status = http.StatusForbidden
		}
		if codeWord.MatchString(f.Code) {
			e.Code = f.Code
		}
		return e
	}
	return nil
}

type listAnswer struct {
	XMLName               xml.Name `xml:"ListBucketResult"`
	IsTruncated           bool
	NextContinuationToken string
	Contents              []struct{ Key string }
	CommonPrefixes        []struct{ Prefix string }
}

func (s *s3) list(ctx context.Context, prefix string) ([]Entry, error) {
	entries := []Entry{}
	q := url.Values{"list-type": {"2"}, "delimiter": {"/"}, "max-keys": {strconv.Itoa(listPage)}, "prefix": {prefix}}
	for range listPages {
		var page listAnswer
		if err := s.call(ctx, "list", http.MethodGet, q, nil, nil, &page); err != nil {
			return nil, err
		}
		for _, c := range page.Contents {
			// A key that is the folder itself is a mark some tools leave, not a file.
			if name := strings.TrimPrefix(c.Key, prefix); name != "" {
				entries = append(entries, Entry{Name: name})
			}
		}
		for _, c := range page.CommonPrefixes {
			entries = append(entries, Entry{Name: strings.TrimSuffix(strings.TrimPrefix(c.Prefix, prefix), "/"), Folder: true})
		}
		if !page.IsTruncated {
			// The storage sends files and folders apart.
			slices.SortStableFunc(entries, func(a, b Entry) int { return strings.Compare(a.Name, b.Name) })
			return entries, nil
		}
		if page.NextContinuationToken == "" {
			return nil, errors.New("storage: list: unreadable answer")
		}
		q.Set("continuation-token", page.NextContinuationToken)
	}
	return nil, errTooMany
}

func (s *s3) signDownload(ctx context.Context, key string, expires time.Duration) (string, error) {
	if _, err := s.head(ctx, "sign", key); err != nil {
		return "", err
	}
	return s.link(http.MethodGet, key, nil, expires)
}

func (s *s3) info(ctx context.Context, key string) (Info, error) {
	res, err := s.head(ctx, "info", key)
	if err != nil {
		return Info{}, err
	}
	if res.ContentLength < 0 { // no length in the answer, which must not read as an empty file
		return Info{}, errors.New("storage: info: unreadable answer")
	}
	return Info{Size: res.ContentLength, ContentType: res.Header.Get("Content-Type")}, nil
}

// head asks for the object at key without its bytes. The answer is a good one, and closed.
func (s *s3) head(ctx context.Context, op, key string) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, metaTimeout)
	defer cancel()
	res, err := s.do(ctx, op, http.MethodHead, key, nil, nil, nil, 0, emptyHash)
	if err == nil {
		drain(res)
		return res, nil
	}
	if e := (*Error)(nil); errors.As(err, &e) && e.Status == http.StatusNotFound {
		// The answer to HEAD has no body, so a missing bucket looks like a missing object.
		if err := s.check(ctx, op); err != nil {
			return nil, err
		}
		e.cause = ErrNotFound
	}
	return nil, err
}

const s3Name = "the S3 storage"

func noAnswerS3(op string, ctx context.Context) error {
	return &Error{Op: op, cause: ctx.Err(), from: s3Name}
}

// refusedS3 is nil for a 2xx answer. A refusal is <Error><Code>NoSuchKey</Code>…</Error>.
func refusedS3(op string, res *http.Response) error {
	if res.StatusCode/100 == 2 {
		return nil
	}
	e := &Error{Op: op, Status: res.StatusCode, from: s3Name}
	var body struct {
		XMLName xml.Name `xml:"Error"`
		Code    string
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<10))
	if xml.Unmarshal(raw, &body) == nil && codeWord.MatchString(body.Code) {
		e.Code = body.Code
	}
	switch {
	case e.Code == "NoSuchKey":
		e.cause = ErrNotFound
	case op == "put" && e.Status == http.StatusPreconditionFailed:
		e.cause = ErrExists
	case e.Status == http.StatusRequestEntityTooLarge || e.Code == "EntityTooLarge":
		e.cause = ErrTooLarge
	}
	return e
}
