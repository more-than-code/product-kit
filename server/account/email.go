package account

import (
	"regexp"
	"strings"

	"github.com/more-than-code/product-kit/server/jsjson"
)

const (
	maxEmail = 320
	maxName  = 200
	maxLabel = 320
)

// Plain addresses only: no quotes, angle brackets, commas or spaces, which a
// mail API could read as a display name or a list. A dot-atom local part and
// a domain of letter, digit and hyphen labels.
var emailRE = regexp.MustCompile(`^[A-Za-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$`)

// NormalEmail returns the address trimmed and in lower case, the form the
// Store keeps and looks up, or false when it is not a plain address of at
// most 320 bytes. It trims and lower-cases as JavaScript's
// value.trim().toLowerCase() does, so a port keeps the Node server's answers:
// a leading or trailing U+FEFF is trimmed (U+0085 is not), and "İ" lower-cases
// to "i" plus a combining dot, which the pattern refuses.
func NormalEmail(raw string) (string, bool) {
	email := lowerTrim(raw)
	if len(email) > maxEmail || !emailRE.MatchString(email) {
		return "", false
	}
	return email, true
}

// displayName is the name a registration stores, as Node's
// raw.trim().slice(0, 200) || local part stored it: trimmed as JavaScript
// trims, cut at 200 UTF-16 code units, and the address's local part when
// empty. Where the cut halves a surrogate pair (an emoji, say), the half is
// stored as U+FFFD, as node-pg sent it to Postgres.
func displayName(raw, email string) string {
	name := cut16(jsjson.Trim(raw), maxName)
	if name == "" {
		name, _, _ = strings.Cut(email, "@")
	}
	return name
}

// lowerTrim is JavaScript's s.trim().toLowerCase().
func lowerTrim(s string) string { return jsjson.ToLower(jsjson.Trim(s)) }

// cut16 is s.slice(0, n) counted in UTF-16 code units, with a halved
// surrogate pair as U+FFFD.
func cut16(s string, n int) string {
	units := 0
	for i, r := range s {
		w := 1
		if r >= 0x10000 {
			w = 2
		}
		if units+w > n {
			if units < n {
				return s[:i] + "\uFFFD"
			}
			return s[:i]
		}
		units += w
	}
	return s
}
