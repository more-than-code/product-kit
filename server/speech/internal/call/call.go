// Package call is the HTTP request the speech connections share.
package call

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/more-than-code/product-kit/server/speech"
)

const (
	// maxAnswer bounds what is read: speech is a few MB at most.
	maxAnswer = 64 << 20
	// timeout is one request's, without the product's own client. A shorter deadline of the context
	// wins.
	timeout = 5 * time.Minute
)

// Client sends requests to one service.
type Client struct {
	service, base string
	header, value string // the credential
	http          *http.Client
}

var notVisible = regexp.MustCompile(`[^!-~]`)

// New checks the settings, so a mistake stops the server at start; its errors never hold the key.
// header carries key after prefix. An empty base is the service's own address.
func New(service, base, own, header, prefix, key string, hc *http.Client) (*Client, error) {
	name := strings.ToLower(service)
	// net/http refuses these in a header, and that would look like a network failure.
	if key == "" || notVisible.MatchString(key) {
		return nil, errors.New(name + ": Key is required, in visible ASCII characters without spaces or line breaks")
	}
	if base == "" {
		base = own
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname()))) {
		return nil, errors.New(name + ": BaseURL must be an https address (http only on loopback)")
	}
	c := http.Client{Timeout: timeout}
	if hc != nil {
		c = *hc
	}
	// A redirect would take the key to another host.
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{service: service, base: strings.TrimRight(base, "/"), header: header, value: prefix + key, http: &c}, nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// Do sends body (none for nil), as JSON unless headers say otherwise, and returns the answer, or a
// *speech.Refusal.
func (c *Client) Do(ctx context.Context, method, path string, body []byte, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set(c.header, c.value)
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("speech: %s did not answer: %w", c.service, err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, c.refusal(res.StatusCode, out)
	}
	if err != nil {
		return nil, fmt.Errorf("speech: %s's answer was cut off: %w", c.service, err)
	}
	if len(out) > maxAnswer {
		return nil, fmt.Errorf("speech: %s's answer is over %d bytes", c.service, maxAnswer)
	}
	return out, nil
}

var plainCode = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// refusal keeps the status and the service's code, and drops its message, which can quote the key or
// the text. OpenAI gives error.code (a word or null) and error.type; Google gives error.details[].reason
// and error.status; Azure gives error.code, the status again, or no JSON at all.
func (c *Client) refusal(status int, answer []byte) *speech.Refusal {
	var a struct {
		Error struct {
			Code, Type, Status any
			Details            []struct{ Reason any }
		}
	}
	_ = json.Unmarshal(answer, &a) // an answer that is not JSON has no code
	codes := []any{a.Error.Code}
	for _, d := range a.Error.Details {
		codes = append(codes, d.Reason)
	}
	r := &speech.Refusal{Service: c.service, Status: status}
	for _, code := range append(codes, a.Error.Status, a.Error.Type) {
		if s, ok := code.(string); ok && plainCode.MatchString(s) {
			r.Code = s
			break
		}
	}
	// Google answers 400 for a wrong key.
	r.Key = status == http.StatusUnauthorized || status == http.StatusForbidden || r.Code == "API_KEY_INVALID"
	return r
}
