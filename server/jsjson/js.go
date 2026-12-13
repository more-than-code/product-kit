package jsjson

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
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
