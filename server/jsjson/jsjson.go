// Package jsjson holds JSON values the way Node's JavaScript holds them, so a Go server that
// replaces a Node one answers and stores JSON byte for byte as JSON.stringify wrote it.
//
// A value is nil (null), bool, float64 (a JS number), string, []any or *Object (keys in
// JavaScript's order: array-index keys first, ascending, then the rest in the order they were
// first set). Marshal and MarshalIndent also write float32, int, int32, int64, json.Number,
// []string and Raw. Undefined has no value here: an absent key is absent.
//
// Parse is JSON.parse; ParseBody is Fastify's body parser (JSON.parse after secure-json-parse).
// A JavaScript string can hold a lone UTF-16 surrogate, which a Go string cannot: the parsers
// keep one as its WTF-8 bytes (ED A0–BF xx, never valid UTF-8), Marshal writes it back as a
// \uXXXX escape as JSON.stringify does, and Len16 counts it as one code unit.
//
// Lifted from Tutored (ttd-backend go/internal/jsjson) and Tutored Ops (ttd-ops-backend
// server/internal/jsv).
package jsjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Object is a JavaScript object: string keys with values, in JavaScript's key order.
type Object struct {
	keys []string
	vals map[string]any
}

// NewObject returns an empty object, or one with the given key, value pairs set in order.
// It panics if a key is not a string.
func NewObject(kv ...any) *Object {
	o := &Object{vals: map[string]any{}}
	for i := 0; i+1 < len(kv); i += 2 {
		o.Set(kv[i].(string), kv[i+1])
	}
	return o
}

// Set sets key to v as a JavaScript assignment does: an existing key keeps its place, a new
// array-index key goes among the index keys in ascending order, before every other key, and any
// other new key goes last.
func (o *Object) Set(key string, v any) *Object {
	if _, ok := o.vals[key]; ok {
		o.vals[key] = v
		return o
	}
	o.vals[key] = v
	n, idx := arrayIndex(key)
	if !idx {
		o.keys = append(o.keys, key)
		return o
	}
	at := len(o.keys)
	for i, k := range o.keys {
		if m, kidx := arrayIndex(k); !kidx || m > n {
			at = i
			break
		}
	}
	o.keys = append(o.keys, "")
	copy(o.keys[at+1:], o.keys[at:])
	o.keys[at] = key
	return o
}

// Get returns the value under key and whether the key is present ("key in o").
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	v, ok := o.vals[key]
	return v, ok
}

// Value returns the value under key, nil when it is absent.
func (o *Object) Value(key string) any {
	v, _ := o.Get(key)
	return v
}

// Has reports whether key is present.
func (o *Object) Has(key string) bool {
	_, ok := o.Get(key)
	return ok
}

// Delete removes key.
func (o *Object) Delete(key string) {
	if o == nil {
		return
	}
	if _, ok := o.vals[key]; !ok {
		return
	}
	delete(o.vals, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			return
		}
	}
}

// Len is the number of keys.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Keys returns the keys in JavaScript's order (Object.keys).
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	return append([]string(nil), o.keys...)
}

// Clone returns a shallow copy ({...o}). Clone(v) is the deep copy. A nil object clones to nil.
func (o *Object) Clone() *Object {
	if o == nil {
		return nil
	}
	c := &Object{keys: append([]string(nil), o.keys...), vals: make(map[string]any, len(o.vals))}
	for k, v := range o.vals {
		c.vals[k] = v
	}
	return c
}

// MarshalJSON lets an *Object sit inside values that encoding/json writes. encoding/json then
// escapes <, > and & as \u003c and the like, so for Node's bytes call Marshal on the top value.
func (o *Object) MarshalJSON() ([]byte, error) { return Marshal(o) }

// Clone is structuredClone for a JSON value: objects and arrays are copied all the way down.
func Clone(v any) any {
	switch t := v.(type) {
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = Clone(e)
		}
		return out
	case *Object:
		if t == nil {
			return t
		}
		o := &Object{keys: append([]string(nil), t.keys...), vals: make(map[string]any, len(t.vals))}
		for k, e := range t.vals {
			o.vals[k] = Clone(e)
		}
		return o
	}
	return v
}

// arrayIndex reports whether k is a canonical array index ("0", or digits without a leading
// zero, below 2^32-1) and its value.
func arrayIndex(k string) (uint64, bool) {
	if k == "" || len(k) > 10 || (len(k) > 1 && k[0] == '0') {
		return 0, false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(k, 10, 64)
	return n, err == nil && n < math.MaxUint32
}

// ErrForbidden is secure-json-parse's refusal of a "__proto__" key, or of a "constructor"
// object with a "prototype" key, in ParseBody.
var ErrForbidden = errors.New("jsjson: forbidden prototype property")

// Parse reads one JSON value as JSON.parse does. A repeated key keeps its first place and its
// last value; a number out of range is ±Inf, as Number("1e999") is.
func Parse(b []byte) (any, error) { return parse(b, false) }

// ParseBody reads a request body as Fastify's JSON parser does: a leading byte order mark is
// dropped, then secure-json-parse refuses "__proto__" and constructor.prototype anywhere
// (ErrForbidden), then JSON.parse.
func ParseBody(b []byte) (any, error) {
	return parse(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), true)
}

func parse(b []byte, secure bool) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	v, err := parseValue(dec, b, secure)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("jsjson: unexpected data after the JSON value")
	}
	return v, nil
}

func parseValue(dec *json.Decoder, b []byte, secure bool) (any, error) {
	tok, err := token(dec, b)
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := NewObject()
			for dec.More() {
				kt, err := token(dec, b)
				if err != nil {
					return nil, err
				}
				key, ok := kt.(string)
				if !ok {
					return nil, errors.New("jsjson: object key")
				}
				if secure && key == "__proto__" {
					return nil, ErrForbidden
				}
				v, err := parseValue(dec, b, secure)
				if err != nil {
					return nil, err
				}
				o.Set(key, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			if c, ok := o.vals["constructor"].(*Object); secure && ok && c.Has("prototype") {
				return nil, ErrForbidden
			}
			return o, nil
		case '[':
			arr := []any{}
			for dec.More() {
				v, err := parseValue(dec, b, secure)
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return arr, nil
		}
		return nil, errors.New("jsjson: unexpected delimiter")
	case json.Number:
		f, err := strconv.ParseFloat(string(t), 64)
		if err != nil && !errors.Is(err, strconv.ErrRange) {
			return nil, err
		}
		return f, nil
	default:
		return t, nil // string, bool or nil
	}
}

// token is dec.Token, with a string that holds a \u escape read again from the input:
// encoding/json turns a lone surrogate into U+FFFD, JSON.parse keeps it (here as WTF-8).
func token(dec *json.Decoder, b []byte) (json.Token, error) {
	start := dec.InputOffset()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if _, ok := tok.(string); ok {
		raw := b[start:dec.InputOffset()]
		if bytes.Contains(raw, []byte(`\u`)) {
			return unquote(raw[bytes.IndexByte(raw, '"'):]), nil
		}
	}
	return tok, nil
}

// unquote decodes a JSON string literal the decoder has already checked, keeping a lone
// surrogate escape as WTF-8.
func unquote(raw []byte) string {
	var out strings.Builder
	hex := func(i int) uint16 {
		n, _ := strconv.ParseUint(string(raw[i:i+4]), 16, 16)
		return uint16(n)
	}
	for i := 1; i < len(raw)-1; {
		c := raw[i]
		if c != '\\' {
			r, size := utf8.DecodeRune(raw[i:])
			out.WriteRune(r)
			i += size
			continue
		}
		switch raw[i+1] {
		case 'b':
			out.WriteByte('\b')
		case 'f':
			out.WriteByte('\f')
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		case 'u':
			u := hex(i + 2)
			i += 6
			switch {
			case u >= 0xD800 && u < 0xDC00 && i+6 <= len(raw)-1 && raw[i] == '\\' && raw[i+1] == 'u':
				if lo := hex(i + 2); lo >= 0xDC00 && lo < 0xE000 {
					out.WriteRune(utf16.DecodeRune(rune(u), rune(lo)))
					i += 6
					continue
				}
				out.WriteString(wtf8(u))
			case u >= 0xD800 && u < 0xE000:
				out.WriteString(wtf8(u))
			default:
				out.WriteRune(rune(u))
			}
			continue
		default: // " \ /
			out.WriteByte(raw[i+1])
		}
		i += 2
	}
	return out.String()
}

// Raw is JSON text written as it is.
type Raw []byte

// Marshal writes v as JSON.stringify(v) does.
func Marshal(v any) ([]byte, error) { return MarshalIndent(v, "") }

// MarshalIndent writes v as JSON.stringify(v, null, indent) does: indent "" is the compact
// form, and only its first 10 characters count, as in JavaScript. Raw is written as it is.
func MarshalIndent(v any, indent string) ([]byte, error) {
	if len(indent) > 10 {
		indent = indent[:10]
	}
	var b bytes.Buffer
	if err := write(&b, v, indent, ""); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// MustMarshal is Marshal for values built in code, which always encode.
func MustMarshal(v any) []byte {
	b, err := Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func write(b *bytes.Buffer, v any, indent, at string) error {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(t))
	case float64:
		writeNumber(b, t)
	case float32:
		writeNumber(b, float64(t))
	case int:
		writeNumber(b, float64(t))
	case int32:
		writeNumber(b, float64(t))
	case int64:
		writeNumber(b, float64(t))
	case json.Number:
		f, err := strconv.ParseFloat(string(t), 64)
		if err != nil && !errors.Is(err, strconv.ErrRange) {
			return err
		}
		writeNumber(b, f)
	case string:
		writeString(b, t)
	case []string:
		list := make([]any, len(t))
		for i, s := range t {
			list[i] = s
		}
		return write(b, list, indent, at)
	case []any:
		if len(t) == 0 {
			b.WriteString("[]")
			return nil
		}
		inner := at + indent
		b.WriteByte('[')
		for i, e := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			if indent != "" {
				b.WriteString("\n" + inner)
			}
			if err := write(b, e, indent, inner); err != nil {
				return err
			}
		}
		if indent != "" {
			b.WriteString("\n" + at)
		}
		b.WriteByte(']')
	case *Object:
		if t == nil {
			b.WriteString("null")
			return nil
		}
		if len(t.keys) == 0 {
			b.WriteString("{}")
			return nil
		}
		inner := at + indent
		b.WriteByte('{')
		for i, k := range t.keys {
			if i > 0 {
				b.WriteByte(',')
			}
			if indent != "" {
				b.WriteString("\n" + inner)
			}
			writeString(b, k)
			b.WriteByte(':')
			if indent != "" {
				b.WriteByte(' ')
			}
			if err := write(b, t.vals[k], indent, inner); err != nil {
				return err
			}
		}
		if indent != "" {
			b.WriteString("\n" + at)
		}
		b.WriteByte('}')
	case Raw:
		b.Write(t)
	default:
		return fmt.Errorf("jsjson: cannot write %T", v)
	}
	return nil
}

// writeNumber writes a number as JSON.stringify does: NaN and ±Infinity are null.
func writeNumber(b *bytes.Buffer, f float64) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		b.WriteString("null")
		return
	}
	b.WriteString(Number(f))
}

// Number formats a JS number as Number.prototype.toString does ("NaN", "Infinity", "1e+21",
// "1.5e-7", "-0" as "0").
func Number(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}
	sign := ""
	if f < 0 {
		sign, f = "-", -f
	}
	// Shortest round-trip digits and the decimal exponent n (value = 0.digits × 10^n).
	mant, exp, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
	digits := strings.Replace(mant, ".", "", 1)
	x, _ := strconv.Atoi(exp)
	k, n := len(digits), x+1
	switch {
	case k <= n && n <= 21:
		return sign + digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		return sign + digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		return sign + "0." + strings.Repeat("0", -n) + digits
	}
	out := digits[:1]
	if k > 1 {
		out += "." + digits[1:]
	}
	if n-1 >= 0 {
		return sign + out + "e+" + strconv.Itoa(n-1)
	}
	return sign + out + "e-" + strconv.Itoa(1-n)
}

// Quote is JSON.stringify of a string.
func Quote(s string) string {
	var b bytes.Buffer
	writeString(&b, s)
	return b.String()
}

const hexDigits = "0123456789abcdef"

// writeString escapes as JSON.stringify does: ", \ and control characters only (so <, >, &,
// U+2028 and U+2029 stay as they are), and a lone surrogate as \uXXXX. A byte that is not UTF-8
// becomes U+FFFD.
func writeString(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			switch c {
			case '"':
				b.WriteString(`\"`)
			case '\\':
				b.WriteString(`\\`)
			case '\b':
				b.WriteString(`\b`)
			case '\f':
				b.WriteString(`\f`)
			case '\n':
				b.WriteString(`\n`)
			case '\r':
				b.WriteString(`\r`)
			case '\t':
				b.WriteString(`\t`)
			default:
				if c < 0x20 {
					b.WriteString(`\u00`)
					b.WriteByte(hexDigits[c>>4])
					b.WriteByte(hexDigits[c&0xf])
				} else {
					b.WriteByte(c)
				}
			}
			i++
			continue
		}
		if u, ok := loneSurrogate(s[i:]); ok {
			// A high half followed by a low half (two JS strings joined) is one character.
			if lo, ok := loneSurrogate(s[i+3:]); ok && u < 0xDC00 && lo >= 0xDC00 {
				b.WriteString(string(utf16.DecodeRune(rune(u), rune(lo))))
				i += 6
				continue
			}
			b.WriteString(`\u`)
			b.WriteByte(hexDigits[u>>12])
			b.WriteByte(hexDigits[(u>>8)&0xf])
			b.WriteByte(hexDigits[(u>>4)&0xf])
			b.WriteByte(hexDigits[u&0xf])
			i += 3
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteString("\uFFFD")
		} else {
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	b.WriteByte('"')
}

// loneSurrogate reads a WTF-8 lone surrogate at the start of s.
func loneSurrogate(s string) (uint16, bool) {
	if len(s) < 3 || s[0] != 0xED || s[1] < 0xA0 || s[1] > 0xBF || s[2] < 0x80 || s[2] > 0xBF {
		return 0, false
	}
	return 0xD000 | uint16(s[1]&0x3F)<<6 | uint16(s[2]&0x3F), true
}

func wtf8(u uint16) string {
	return string([]byte{0xED, 0x80 | byte(u>>6&0x3F), 0x80 | byte(u&0x3F)})
}
