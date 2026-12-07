package account

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	maxEmail = 320
	maxName  = 200
)

// Plain addresses only: no quotes, angle brackets, commas or spaces, which a
// mail API could read as a display name or a list. A dot-atom local part and
// a domain of letter, digit and hyphen labels.
var emailRE = regexp.MustCompile(`^[A-Za-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$`)

// NormalEmail returns the address trimmed and in lower case, the form the
// Store keeps and looks up, or false when it is not a plain address of at
// most 320 bytes.
func NormalEmail(raw string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if len(email) > maxEmail || !emailRE.MatchString(email) {
		return "", false
	}
	return email, true
}

// displayName is the name a registration stores: trimmed, at most 200
// characters, and the address's local part when empty.
func displayName(raw, email string) string {
	name := strings.TrimSpace(raw)
	if utf8.RuneCountInString(name) > maxName {
		name = string([]rune(name)[:maxName])
	}
	if name == "" {
		name, _, _ = strings.Cut(email, "@")
	}
	return name
}

func lowerTrim(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
