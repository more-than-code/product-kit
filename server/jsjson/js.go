package jsjson

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Truthy is JavaScript's ToBoolean for a JSON value (a missing property is the caller's to treat
// as undefined, which is falsy too).
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case json.Number:
		f, _ := strconv.ParseFloat(string(x), 64)
		return f != 0
	case string:
		return x != ""
	}
	return true
}

// String is String(v) for a JSON value: arrays join their elements with "," (null elements are
// empty), objects are "[object Object]".
func String(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return Number(x)
	case json.Number:
		f, _ := strconv.ParseFloat(string(x), 64)
		return Number(f)
	case string:
		return x
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e != nil {
				parts[i] = String(e)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

// IsSpace is JavaScript white space and line terminators: what String.prototype.trim removes and
// a regular expression's \s matches. It includes U+FEFF and leaves out U+0085, unlike
// unicode.IsSpace.
func IsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// Trim is String.prototype.trim.
func Trim(s string) string { return strings.TrimFunc(s, IsSpace) }

// ToLower is String.prototype.toLowerCase: Unicode's full lower-case mapping without a locale.
// It differs from strings.ToLower in two places: U+0130 (İ) becomes "i\u0307", two characters,
// not "i"; and a capital sigma that ends a word becomes the final form ς, not σ (Unicode's
// Final_Sigma rule). Characters Go and the JavaScript engine map alike are left to
// strings.ToLower, which uses Go's Unicode 15 tables, so letters that Unicode 16 and later added
// or changed are not covered.
func ToLower(s string) string {
	if !strings.ContainsAny(s, "\u0130\u03a3") {
		return strings.ToLower(s)
	}
	var b strings.Builder
	b.Grow(len(s) + 2)
	for i, r := range s {
		switch {
		case r == 0x130:
			b.WriteString("i\u0307")
		case r == 0x3a3 && finalSigma(s, i):
			b.WriteRune(0x3c2)
		default:
			b.WriteString(strings.ToLower(string(r)))
		}
	}
	return b.String()
}

// finalSigma is Unicode's Final_Sigma condition for the character at byte i: a cased letter
// comes before it, past any case-ignorable characters, and none comes after it in the same way.
func finalSigma(s string, i int) bool {
	before := false
	for j := i; j > 0; {
		r, size := utf8.DecodeLastRuneInString(s[:j])
		j -= size
		if caseIgnorable(r) {
			continue
		}
		before = cased(r)
		break
	}
	if !before {
		return false
	}
	for _, r := range s[i+utf8.RuneLen(0x3a3):] {
		if caseIgnorable(r) {
			continue
		}
		return !cased(r)
	}
	return true
}

// cased is Unicode's Cased property: Lowercase, Uppercase or a title-case letter.
func cased(r rune) bool {
	return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) ||
		unicode.Is(unicode.Other_Lowercase, r) || unicode.Is(unicode.Other_Uppercase, r)
}

// caseIgnorable is Unicode's Case_Ignorable property: marks, format characters, modifier letters
// and symbols, and the Word_Break MidLetter, MidNumLet and Single_Quote characters.
func caseIgnorable(r rune) bool {
	switch r {
	case '\'', '.', ':', 0xb7, 0x387, 0x55f, 0x5f4, 0x2018, 0x2019, 0x2024, 0x2027,
		0xfe13, 0xfe52, 0xfe55, 0xff07, 0xff0e, 0xff1a:
		return true
	}
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk)
}

// Len16 is a string's .length: its UTF-16 code units (a WTF-8 lone surrogate is one).
func Len16(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if _, ok := loneSurrogate(s[i:]); ok {
			n++
			i += 3
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
		i += size
	}
	return n
}
