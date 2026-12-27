// Package uploadlinktest is a pretend sender: it sends files to a product's
// upload links as an agent does. Import it from tests only.
package uploadlinktest

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/more-than-code/product-kit/server/uploadlink"
)

// Send sends body as the file name to link and returns the answer's status and
// body. product is the product's whole handler, so the test covers the route
// too: it is served on this machine, whatever host the link names.
func Send(t testing.TB, product http.Handler, link uploadlink.Link, name string, body []byte) (status int, answer string) {
	t.Helper()
	u, err := url.Parse(link.URL)
	if err != nil {
		t.Fatal(err)
	}
	host := u.Host
	// A real server: a recorder has no connection to cut a slow sender off.
	srv := httptest.NewServer(product)
	defer srv.Close()
	req, err := http.NewRequest(link.Method, srv.URL+u.EscapedPath()+"/"+name, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host // for a product that routes by host
	for k, v := range link.Headers {
		req.Header.Set(k, v)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(got)
}
