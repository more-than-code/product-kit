// Package humancheck asks whether a person, and not a robot, filled in a form.
// The page shows the check and gets a token when it passes; the server asks the
// check's provider about that token. A widget whose token nobody asks about
// protects nothing.
//
// NewTurnstile asks Cloudflare Turnstile. Package account takes a Checker for its
// sign-up and reset forms (account.Config.HumanCheck); a form of the product's own
// calls Check with an action name of its own. Package humanchecktest has checkers
// for tests.
package humancheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Checker says whether a token is a fresh pass of the form named action, such as
// "sign-up". An error means that it could not ask: refuse the request then, since a
// check that lets everybody in when it is down is no check. The error never holds
// the token or a key, so it can be logged.
type Checker interface {
	Check(ctx context.Context, action, token string) (passed bool, err error)
}

// ErrSecretKey is in Check's error when Cloudflare does not know the secret key: it
// is wrong, or the widget was deleted or got a new one. Asking again does not help.
// Every other error of Check means that Cloudflare could not be asked, or could not
// answer.
var ErrSecretKey = errors.New("humancheck: Turnstile does not know the secret key")

const (
	siteverify = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	timeout    = 5 * time.Second
	maxToken   = 2048 // Cloudflare's own bound
	maxAnswer  = 64 << 10
)

type turnstile struct {
	url, secret string
	hosts       []string
	client      *http.Client
}

// NewTurnstile returns a Checker that asks Cloudflare's Siteverify. secret is the
// widget's secret key; hosts are the host names that the product's pages are served
// from, without a scheme or a port. A token passes only for one of them and for
// the action its page gave the widget. Cloudflare takes a token once, for five
// minutes.
//
// It waits five seconds at most, and sends the token and the key only: not the
// visitor's address, nor what they typed. A secret key that Cloudflare does not
// know is an error (ErrSecretKey) and not a failed check, so that it shows in the
// log and the visitor is not told to try again.
//
// To check a key before it is saved, call Check with a made-up token and look for
// ErrSecretKey. That Cloudflare names a wrong key beside a made-up token is not in its
// documentation and was not tried here: try it with one wrong key before you rely on it.
//
// Cloudflare's test keys answer for another host name and with no action, so
// nothing passes with them: use humanchecktest.
func NewTurnstile(secret string, hosts ...string) (Checker, error) {
	if secret == "" {
		return nil, errors.New("humancheck: the Turnstile secret key is required")
	}
	if len(hosts) == 0 {
		return nil, errors.New("humancheck: at least one host name is required")
	}
	for _, h := range hosts {
		if h == "" || strings.ContainsAny(h, "/:* ") {
			return nil, fmt.Errorf("humancheck: %q is not a host name; give it without a scheme or a port", h)
		}
	}
	return &turnstile{url: siteverify, secret: secret, hosts: slices.Clone(hosts), client: &http.Client{
		Timeout: timeout,
		// A redirect would carry the secret key to wherever it points.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (t *turnstile) Check(ctx context.Context, action, token string) (bool, error) {
	if action == "" {
		return false, errors.New("humancheck: an action is required")
	}
	if token == "" || len(token) > maxToken {
		return false, nil
	}
	form := url.Values{"secret": {t.secret}, "response": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.url, strings.NewReader(form.Encode()))
	if err != nil {
		return false, errors.New("humancheck: the request to Turnstile could not be made")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := t.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("humancheck: Turnstile did not answer: %w", err)
	}
	defer res.Body.Close()
	var out struct {
		Success  bool     `json:"success"`
		Hostname string   `json:"hostname"`
		Action   string   `json:"action"`
		Codes    []string `json:"error-codes"`
	}
	unread := json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(&out)
	// Looked for first: Cloudflare does not document the status that comes with these.
	if unread == nil && !out.Success {
		for _, code := range []string{"invalid-input-secret", "missing-input-secret"} {
			if slices.Contains(out.Codes, code) {
				return false, fmt.Errorf("%w: %s", ErrSecretKey, code)
			}
		}
	}
	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("humancheck: Turnstile answered with status %d", res.StatusCode)
	}
	if unread != nil {
		return false, errors.New("humancheck: Turnstile's answer could not be read")
	}
	if !out.Success {
		// These say that the product or Cloudflare is at fault, not the visitor.
		for _, code := range []string{"bad-request", "internal-error"} {
			if slices.Contains(out.Codes, code) {
				return false, errors.New("humancheck: Turnstile refused to check: " + code)
			}
		}
		return false, nil
	}
	ours := slices.ContainsFunc(t.hosts, func(h string) bool { return strings.EqualFold(h, out.Hostname) })
	return ours && out.Action == action, nil
}
