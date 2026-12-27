package guardrail

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	redacted = "[REDACTED]"
	digits   = "0123456789"
)

// Secrets are found by shape. A secret that looks like an ordinary word
// passes, so the product still tells people not to paste one.
var (
	// shapes are secrets whole: the text of a match is replaced.
	shapes = []*regexp.Regexp{
		regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|\z)`),
		regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}(?:\.[A-Za-z0-9_-]+)?`), // JWT
		regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}|\bgithub_pat_[A-Za-z0-9_]{20,}`),
		regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{16,}|\bnpm_[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`),
		regexp.MustCompile(`\bAIza[A-Za-z0-9_-]{30,}`),
		regexp.MustCompile(`\bxox[abeoprs]-[A-Za-z0-9-]{10,}`),
	}
	// apiKey is a key of Anthropic, OpenAI or Stripe. One without a digit is a name, such as a CSS class.
	apiKey = regexp.MustCompile(`\b(?:sk|rk|pk)[-_][A-Za-z0-9_-]{16,}`)
	// address is a password in an address: postgres://user:password@host.
	address = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://[^\s:/@]*:)[^\s/@]+@`)
	// scheme is a credential after its scheme: Bearer abc123.
	scheme = regexp.MustCompile(`(?i)\b(bearer\s+|authorization["']?\s*[:=]\s*["']?(?:basic|token|bearer)\s+)([A-Za-z0-9._~+/=-]{8,})`)
	// named is a value after a secret's name: DB_PASSWORD=x, "api_key": "x".
	named = regexp.MustCompile(`(?i)([A-Za-z0-9_.-]*(?:` + secretNames + `))(["']?\s*[:=]\s*)("[^"]*"|'[^']*'|[^\s"',;&})\]{\[][^\s"',;&})\]]*)`)
	// secretField is a JSON field that holds a secret.
	secretField = regexp.MustCompile(`(?i)(?:` + secretNames + `|authorization|cookies?)$`)
	// countName is a name whose number is a count: max_tokens, inputTokens.
	countName = regexp.MustCompile(`(?i)tokens?$`)
	// pairName and pairValue are the fields of {"name": "DB_PASSWORD", "value": "x"}.
	pairName  = regexp.MustCompile(`(?i)^(?:name|key|variable|field|header)$`)
	pairValue = regexp.MustCompile(`(?i)value$`)
	// plainField says which secret it is, below a secret's name, and is not the secret.
	plainField = regexp.MustCompile(`(?i)^(?:id|name|type)$`)
	// pageToken is a place in a list, which is no secret and which a tool needs back.
	pageToken = regexp.MustCompile(`(?i)(?:next|page|continuation|cursor)`)
)

const secretNames = `(?:password|passwd|passphrase|pwd|secret|api[_-]?key|access[_-]?key|private[_-]?key|secret[_-]?key|account[_-]?key|token|credential)s?`

// redactor takes the kit's and the product's secret shapes out of text.
type redactor struct{ own []*regexp.Regexp }

// clean is text without control and invisible characters and without secrets,
// trimmed; found reports that a secret was in it.
func (r *redactor) clean(text string) (clean string, found bool) {
	text = strings.TrimSpace(visible(text))
	clean = r.redact(text)
	return clean, clean != text
}

func (r *redactor) redact(s string) string {
	for _, re := range shapes {
		s = re.ReplaceAllLiteralString(s, redacted)
	}
	s = apiKey.ReplaceAllStringFunc(s, func(m string) string {
		if !strings.ContainsAny(m, digits) {
			return m
		}
		return redacted
	})
	s = address.ReplaceAllString(s, "${1}"+redacted+"@")
	s = replaceGroups(scheme, s, func(g []string) string {
		if strings.HasPrefix(strings.ToLower(g[1]), "bearer") && !looksRandom(g[2]) {
			return g[0]
		}
		return g[1] + redacted
	})
	s = replaceGroups(named, s, func(g []string) string {
		if !secretValue(g[1], g[2], strings.Trim(g[3], `"'`)) {
			return g[0]
		}
		return g[1] + g[2] + redacted
	})
	for _, re := range r.own {
		s = re.ReplaceAllLiteralString(s, redacted)
	}
	return s
}

func replaceGroups(re *regexp.Regexp, s string, repl func(groups []string) string) string {
	return re.ReplaceAllStringFunc(s, func(m string) string { return repl(re.FindStringSubmatch(m)) })
}

// looksRandom tells a credential from a word: "Bearer authentication".
func looksRandom(s string) bool {
	return len(s) >= 20 || len(s) >= 6 && strings.ContainsAny(s, digits)
}

func secretValue(name, sep, value string) bool {
	if value == "" || strings.HasPrefix(value, "[REDACTED") || pageToken.MatchString(name) {
		return false
	}
	if _, err := strconv.Atoi(value); err == nil && countName.MatchString(name) {
		return false // A count.
	}
	// "password: incorrect" is a sentence; "password=incorrect" is a setting.
	return strings.Contains(sep, "=") || strings.ContainsAny(sep, `"'`) || looksRandom(value)
}

// redactJSON takes the secrets out of a JSON value: out of its strings by
// shape, and whatever stands under a secret's name. That is a field's name
// ("password": …, with all that is inside it) or the name in a pair, such as
// {"name": "DB_PASSWORD", "value": …}. The rest keeps its bytes and its
// order. Its input is compact, as encode writes it; what is not JSON comes
// back as null.
func (r *redactor) redactJSON(in []byte) []byte {
	if !json.Valid(in) {
		return []byte("null")
	}
	var out bytes.Buffer
	r.value(&out, bytes.TrimSpace(in), "", false)
	return out.Bytes()
}

// value writes one valid JSON value; under is set below a secret's name, and
// name is that name.
func (r *redactor) value(out *bytes.Buffer, in []byte, name string, under bool) {
	switch c := in[0]; {
	case c == '{':
		r.object(out, in, name, under)
	case c == '[':
		out.WriteByte('[')
		for i, item := range items(in) {
			if i > 0 {
				out.WriteByte(',')
			}
			r.value(out, item, name, under)
		}
		out.WriteByte(']')
	case c == '"':
		s := text(in)
		clean := s
		// Redact what a reader sees, so an invisible letter inside a secret does not hide it.
		if seen := visible(s); r.redact(seen) != seen {
			clean = r.redact(seen)
		}
		if under && s != "" {
			clean = redacted
		}
		if clean != s {
			in = quote(clean)
		}
		out.Write(in)
	case under && (c == '-' || c >= '0' && c <= '9') && !countName.MatchString(name):
		out.Write(quote(redacted))
	default:
		out.Write(in)
	}
}

func (r *redactor) object(out *bytes.Buffer, in []byte, name string, under bool) {
	parts := items(in) // name, value, name, value
	pair := ""         // the secret this object names, as {"name": …, "value": …} does
	for i := 0; i < len(parts); i += 2 {
		if v := parts[i+1]; v[0] == '"' && pairName.MatchString(text(parts[i])) && isSecretField(text(v)) {
			pair = text(v)
		}
	}
	out.WriteByte('{')
	for i := 0; i < len(parts); i += 2 {
		if i > 0 {
			out.WriteByte(',')
		}
		out.Write(parts[i])
		out.WriteByte(':')
		field := text(parts[i])
		switch {
		case isSecretField(field):
			r.value(out, parts[i+1], field, true)
		case pair != "" && pairValue.MatchString(field):
			r.value(out, parts[i+1], pair, true)
		default:
			r.value(out, parts[i+1], name, under && !plainField.MatchString(field))
		}
	}
	out.WriteByte('}')
}

func isSecretField(name string) bool {
	return secretField.MatchString(name) && !pageToken.MatchString(name)
}

// items are the values of a JSON array, or the names and values of an object
// in turn, each as its own bytes.
func items(in []byte) (out [][]byte) {
	depth, start, quoted := 0, 1, false
	add := func(end int) {
		if item := bytes.TrimSpace(in[start:end]); len(item) > 0 {
			out = append(out, item)
		}
		start = end + 1
	}
	for i := 1; i < len(in)-1; i++ {
		switch c := in[i]; {
		case quoted && c == '\\':
			i++
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			depth--
		case depth == 0 && (c == ',' || c == ':'):
			add(i)
		}
	}
	add(len(in) - 1)
	return out
}

func text(literal []byte) string {
	var s string
	_ = json.Unmarshal(literal, &s) // It is a valid string.
	return s
}

// quote is s as a JSON string, without HTML escaping.
func quote(s string) []byte {
	b, _ := encode(s) // A string always encodes.
	return b
}

// encode is json.Marshal without HTML escaping, as package agent writes a
// tool's result.
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// visible drops what a person would not see and a model would still read:
// control characters, text direction overrides, zero-width spaces and the
// invisible "tag" letters. Joiners stay, for emoji and for Persian.
func visible(s string) string {
	return strings.Map(func(c rune) rune {
		switch {
		case c == '\n' || c == '\t':
			return c
		case c == utf8.RuneError, unicode.IsControl(c),
			c >= 0x202A && c <= 0x202E, c >= 0x2060 && c <= 0x2069,
			c == 0x200B, c == 0x200E, c == 0x200F, c == 0xFEFF, c == 0x00AD,
			c >= 0xE0000 && c <= 0xE0FFF:
			return -1
		}
		return c
	}, s)
}

// cut is s in at most n characters, saying how many are left out.
func cut(s string, n int) string {
	count := utf8.RuneCountInString(s)
	if count <= n {
		return s
	}
	note := "\n[cut: " + strconv.Itoa(count-n) + " more characters]"
	at := 0
	for range n {
		_, size := utf8.DecodeRuneInString(s[at:])
		at += size
	}
	return s[:at] + note
}
