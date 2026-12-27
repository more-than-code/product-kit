// Package profile checks what people give a product about themselves: the name others read, and
// their picture. The product owns the routes and where both are kept (README, "A person's profile").
package profile

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/more-than-code/product-kit/server/jsjson"
)

// MaxName is the longest name, counted as a browser counts (JavaScript's String.length), so that a
// field's maxlength and the server agree.
const MaxName = 100

// ErrName refuses a name. The web card knows it as the code invalid_name.
var ErrName = errors.New("profile: a name is 1 to 100 characters on one line, with something to see in it")

// Name is a typed name as it is stored: trimmed, 1 to MaxName long. Other people read it in their
// lists, so it holds no control characters, no line breaks, no characters that nobody sees or that
// turn the direction of the text around them, and at least one that shows. Names are not unique: show the address
// beside a name wherever it matters who somebody is.
func Name(raw string) (string, error) {
	name := jsjson.Trim(raw)
	if !utf8.ValidString(name) || strings.ContainsFunc(name, refused) || !strings.ContainsFunc(name, shows) {
		return "", ErrName
	}
	length := 0
	for _, r := range name {
		length += utf16.RuneLen(r)
	}
	if length > MaxName {
		return "", ErrName
	}
	return name, nil
}

// refused says whether a character has no place in a name: controls, line breaks, and Unicode's
// format characters (direction marks, zero-width spaces, tags), but for the two joiners, which
// Persian, Indian languages and emoji need.
func refused(r rune) bool {
	return unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp, unicode.Cf) && r != '\u200c' && r != '\u200d'
}

// shows says whether a character can be seen on its own. Unicode counts four fillers as letters and
// the empty Braille cell as a symbol, and all five are blank.
func shows(r rune) bool {
	switch r {
	case '\u115f', '\u1160', '\u3164', '\uffa0', '\u2800':
		return false
	}
	return unicode.In(r, unicode.L, unicode.N, unicode.P, unicode.S)
}
