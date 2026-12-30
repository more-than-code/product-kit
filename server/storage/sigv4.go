package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// signer signs requests with AWS Signature Version 4, which every storage with the S3 API reads.
// https://docs.aws.amazon.com/AmazonS3/latest/API/sig-v4-authenticating-requests.html
type signer struct {
	id, secret, region string
}

const (
	unsignedPayload = "UNSIGNED-PAYLOAD"
	emptyHash       = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" // SHA-256 of nothing
	algorithm       = "AWS4-HMAC-SHA256"
	stampLayout     = "20060102T150405Z"
)

// sign adds the Authorization header. It covers the method, the path, the query and every header
// that req holds now. hash is that of the body, or unsignedPayload.
func (s signer) sign(req *http.Request, hash string, now time.Time) {
	stamp := now.UTC().Format(stampLayout)
	req.Header.Set("X-Amz-Date", stamp)
	req.Header.Set("X-Amz-Content-Sha256", hash)
	names, lines := canonicalHeaders(req)
	scope, sum := s.signature(req, names, lines, hash, stamp)
	req.Header.Set("Authorization", algorithm+" Credential="+s.id+"/"+scope+",SignedHeaders="+names+",Signature="+sum)
}

// presign is req's address with the signature in the query: whoever has it can send that request,
// with the headers that req holds, until expires has passed.
func (s signer) presign(req *http.Request, expires time.Duration, now time.Time) string {
	stamp := now.UTC().Format(stampLayout)
	names, lines := canonicalHeaders(req)
	q := req.URL.Query()
	q.Set("X-Amz-Algorithm", algorithm)
	q.Set("X-Amz-Credential", s.id+"/"+s.scope(stamp))
	q.Set("X-Amz-Date", stamp)
	q.Set("X-Amz-Expires", strconv.FormatInt(int64(expires/time.Second), 10))
	q.Set("X-Amz-SignedHeaders", names)
	req.URL.RawQuery = canonicalQuery(q)
	_, sum := s.signature(req, names, lines, unsignedPayload, stamp)
	return req.URL.String() + "&X-Amz-Signature=" + sum
}

func (s signer) scope(stamp string) string { return stamp[:8] + "/" + s.region + "/s3/aws4_request" }

func (s signer) signature(req *http.Request, names, lines, hash, stamp string) (scope, sum string) {
	scope = s.scope(stamp)
	canonical := strings.Join([]string{req.Method, req.URL.EscapedPath(), canonicalQuery(req.URL.Query()), lines, names, hash}, "\n")
	key := []byte("AWS4" + s.secret)
	for _, part := range strings.Split(scope, "/") {
		key = mac(key, part)
	}
	return scope, hex.EncodeToString(mac(key, strings.Join([]string{algorithm, stamp, scope, sha256Hex([]byte(canonical))}, "\n")))
}

func canonicalHeaders(req *http.Request) (names, lines string) {
	values := map[string]string{"host": req.URL.Host}
	for name, v := range req.Header {
		values[strings.ToLower(name)] = strings.Join(strings.Fields(strings.Join(v, ",")), " ")
	}
	var list []string
	for name := range values {
		list = append(list, name)
	}
	slices.Sort(list)
	for _, name := range list {
		lines += name + ":" + values[name] + "\n"
	}
	return strings.Join(list, ";"), lines
}

// canonicalQuery is q in the order and the escaping that are signed: a space is %20, not +.
func canonicalQuery(q url.Values) string { return strings.ReplaceAll(q.Encode(), "+", "%20") }

func mac(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
