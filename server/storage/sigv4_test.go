package storage

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// The examples of AWS's own documentation, with the key and the secret that it publishes for them:
// https://docs.aws.amazon.com/AmazonS3/latest/API/sig-v4-header-based-auth.html
// https://docs.aws.amazon.com/AmazonS3/latest/API/sigv4-query-string-auth.html
func TestSignatureExamples(t *testing.T) {
	s := signer{id: "AKIAIOSFODNN7EXAMPLE", secret: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", region: "us-east-1"}
	now := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	const host = "https://examplebucket.s3.amazonaws.com"
	for name, c := range map[string]struct {
		method, path, body string
		header             map[string]string
		names, want        string
	}{
		"get": {"GET", "/test.txt", "", map[string]string{"Range": "bytes=0-9"},
			"host;range;x-amz-content-sha256;x-amz-date", "f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"},
		"put": {"PUT", "/test%24file.text", "Welcome to Amazon S3.",
			map[string]string{"Date": "Fri, 24 May 2013 00:00:00 GMT", "X-Amz-Storage-Class": "REDUCED_REDUNDANCY"},
			"date;host;x-amz-content-sha256;x-amz-date;x-amz-storage-class", "98ad721746da40c64f1a55b78f14c238d841ea1380cd77a1b5971af0ece108bd"},
		"lifecycle": {"GET", "/?lifecycle", "", nil,
			"host;x-amz-content-sha256;x-amz-date", "fea454ca298b7da1c68078a5d1bdbfbbe0d65c699e0f91ac7a200a0136783543"},
		"list": {"GET", "/?prefix=J&max-keys=2", "", nil,
			"host;x-amz-content-sha256;x-amz-date", "34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7"},
	} {
		req, err := http.NewRequest(c.method, host+c.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range c.header {
			req.Header.Set(k, v)
		}
		s.sign(req, sha256Hex([]byte(c.body)), now)
		want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request,SignedHeaders=" + c.names + ",Signature=" + c.want
		if got := req.Header.Get("Authorization"); got != want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, want)
		}
	}
	if sha256Hex(nil) != emptyHash {
		t.Error("emptyHash is not the hash of nothing")
	}

	req, err := http.NewRequest("GET", host+"/test.txt", nil)
	if err != nil {
		t.Fatal(err)
	}
	link := s.presign(req, 24*time.Hour, now)
	if !strings.HasSuffix(link, "&X-Amz-Signature=aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404") ||
		!strings.HasPrefix(link, host+"/test.txt?X-Amz-Algorithm=AWS4-HMAC-SHA256&") {
		t.Errorf("link: %s", link)
	}
}

func TestCanonicalQuery(t *testing.T) {
	req, _ := http.NewRequest("GET", "https://s3.example.com/b?prefix=a+b%2Fc%2Bd&delete=", nil)
	if got := canonicalQuery(req.URL.Query()); got != "delete=&prefix=a%20b%2Fc%2Bd" {
		t.Error(got)
	}
}
