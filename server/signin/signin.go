// Package signin holds the browser sign-in plumbing the products share: the
// session and sign-in state cookies, and the check on where to send the
// browser after sign-in. The sign-in provider (Google OIDC, GitHub OAuth) and
// the session store stay in each product.
package signin

import (
	"net/http"
	"strings"
	"time"
)

// SetCookie sets a host-only cookie for the whole site: Path=/, Secure,
// HttpOnly, SameSite=Lax. It suits the __Host- cookie names the products use
// (__Host-dd_session, __Host-skf_session). maxAge is rounded down to whole
// seconds; zero or less deletes the cookie, as ClearCookie does.
func SetCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	secs := int(maxAge / time.Second)
	if secs <= 0 {
		secs = -1
		value = ""
	}
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   secs,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearCookie deletes a cookie SetCookie set.
func ClearCookie(w http.ResponseWriter, name string) { SetCookie(w, name, "", 0) }

// SafeNext returns next when it is a path on this origin to send the browser
// to after sign-in, else "/". It refuses anything empty or over 2048 bytes,
// anything not starting with one "/" (so no scheme, host or
// protocol-relative "//host"), a backslash anywhere (browsers read "/\host"
// as "//host"), and control characters. A query and fragment are kept.
//
// A product with more rules (Deploybot also decodes and resolves the path,
// and refuses its own sign-in routes) applies them after this check.
func SafeNext(next string) string {
	if next == "" || len(next) > 2048 || next[0] != '/' || strings.HasPrefix(next, "//") || strings.Contains(next, `\`) {
		return "/"
	}
	for _, c := range next {
		if c < 0x20 || c == 0x7f {
			return "/"
		}
	}
	return next
}
