// Package privatetext takes private details out of what people wrote, before a
// product keeps it: a chat with visitors, a question sent by a form.
//
// It finds what has a shape: secrets, also when a sentence gives them ("my
// password is ..." in English and Chinese), email addresses, web addresses and
// host names, IP addresses, long numbers such as a phone or card number, and the
// name in a home folder. Each is replaced by a word in brackets that says what
// stood there, so the text still reads.
//
// It does not find a person's name, a street, a password said in other words, or
// a detail split over two messages. Of an email address that mixes Chinese with
// other letters a part can stay, and a host name in another alphabet than the
// Latin one stays outside an email address. Tell people so, and keep the text no longer
// than it is needed. Where a detail and an ordinary word look the same, the word
// goes too.
package privatetext

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/more-than-code/product-kit/server/guardrail"
)

// What stands in place of a detail.
const (
	markSecret  = "[REDACTED]" // package guardrail's
	markEmail   = "[email]"
	markAddress = "[address]"
	markPath    = "[path]"
	markIP      = "[IP address]"
	markNumber  = "[number]"
	markName    = "[name]"
)

// Options are what a product knows about its own text.
type Options struct {
	// Sites are the product's own public websites, such as "example.com". An
	// address there stays with its path, and without its query and fragment. A
	// name is taken as it stands: list "www.example.com" and
	// "docs.example.com" too, and leave out a host that is one person's.
	Sites []string
	// Hosts are names that say nothing about a person, such as "github.com". The
	// name stays, and what follows it goes: it can be somebody's account.
	Hosts []string
	// Own are the product's own private shapes. A match is replaced whole.
	Own []*regexp.Regexp
}

// Cleaner takes the details out. Safe for concurrent use.
type Cleaner struct {
	keeps map[string]bool // by host: whether its path stays too
	own   []*regexp.Regexp
}

// New checks the options and returns their Cleaner.
func New(o Options) (*Cleaner, error) {
	c := &Cleaner{keeps: map[string]bool{}, own: slices.Clone(o.Own)}
	if slices.Contains(c.own, nil) {
		return nil, errors.New("privatetext: Own holds a nil pattern")
	}
	for i, h := range slices.Concat(o.Sites, o.Hosts) {
		if h == "" || h != strings.ToLower(h) || bareHost.FindString(h) != h || strings.ContainsAny(h, ":/?#") {
			return nil, fmt.Errorf(`privatetext: %q is not a host name such as "www.example.com"`, h)
		}
		c.keeps[h] = c.keeps[h] || i < len(o.Sites)
	}
	return c, nil
}

const (
	// rest is what an address is written with. It ends at a Chinese character,
	// since a sentence in Chinese goes on without a space, and at a bracket.
	rest  = "[!#-&(-;=?-Z_a-~\\p{Latin}\\p{N}]"
	label = `[\p{Latin}\p{N}_-]+`
	// mailbox is a letter or digit of an email address, in a script that puts
	// spaces between words: in Chinese it could be the sentence's.
	mailbox = `\p{Latin}\p{Cyrillic}\p{Greek}\p{Arabic}\p{Hebrew}\p{M}\p{N}`

	englishSecret = `password|passwd|passcode|pwd|pin code|pin|secret|api[ _-]?key|access[ _-]?key|private[ _-]?key|secret[ _-]?key|token|credential`
	chineseSecret = `密码|密碼|口令|密钥|密鑰|金鑰|秘钥|令牌|權杖|权杖|凭证|憑證|验证码|驗證碼`
	quoted        = `"[^"\n]+"|'[^'\n]+'|“[^”\n]+”|‘[^’\n]+’|「[^」\n]+」`
)

var (
	webAddress = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://(?:` + rest + `|\[REDACTED\])*`)
	// email is name@host, also without a dot (a shell's prompt), and with the path of git@host:owner/name.
	email    = regexp.MustCompile(`(?:[` + mailbox + `._%+'-]+|\p{Han}{1,4})@[` + mailbox + `][` + mailbox + `_.-]*(?::[A-Za-z0-9_~/][A-Za-z0-9_.~/-]*)?`)
	bareHost = regexp.MustCompile(`(?i)(?:` + label + `\.)+(?:xn--[a-z0-9-]+|\p{Latin}{2,})(?::[0-9]{1,5})?(?:[/?#]` + rest + `*)?`)
	// colons is what may be an IPv6 address, or a time.
	colons = regexp.MustCompile(`[0-9A-Za-z.]*:[0-9A-Za-z.:]*:[0-9A-Za-z.:]*(?:%[0-9A-Za-z]+)?`)
	ipv4   = regexp.MustCompile(`[0-9]{1,3}(?:\.[0-9]{1,3}){3}`)
	number = regexp.MustCompile(`\+?\(?\p{Nd}(?:[ .()\x{2010}-\x{2015}-]{0,3}\p{Nd}){6,}[Xx]?`)

	unixHome    = regexp.MustCompile(`(?i)(/(?:home|users)/)[^/\s"'<>:;,|]+`)
	windowsHome = regexp.MustCompile(`(?i)(\\users\\+)(?:[^\\\n"'<>|:]{1,64}(\\)|[^\\\s"'<>|:]+)`)

	// spoken is a secret given in a sentence: its word, what joins them, the secret.
	spoken = regexp.MustCompile(`(?i)(\b(?:` + englishSecret + `)s?|` + chineseSecret + `)` +
		`(\s*(?:就是|是|设为|設為|为|為|\bis\b|\bwas\b|\bare\b)?\s*[:：=]?\s*)` +
		`(` + quoted + `|[!-~\p{Latin}]+)`)
	phrase = regexp.MustCompile(`(?i)(\b(?:pass|seed |recovery )phrase|\bmnemonic|助记词|助記詞)(\s*(?:是|为|為|\bis\b|[:：=])\s*)[^\n]+`)

	// fileType ends a file's name, and no host's.
	fileType = regexp.MustCompile(`(?i)\.(?:ya?ml|json|txt|jsx?|tsx?|html?|s?css|go|toml|conf|cfg|ini|env|lock|log|xml|sql|service|svelte|java|php|rb|exe|jpe?g|png|gif|svg|pdf|docx?|xlsx?|csv|gz|tgz)$`)
)

// ordinary follows "password is" in a sentence that gives none.
var ordinary = func() map[string]bool {
	m := map[string]bool{}
	for w := range strings.FieldsSeq(`a about accepted all already also always an any asked at being by case changed correct
		created different empty encrypted expired for from given good hashed hidden how in incorrect invalid it its just kept
		lost made missing my needed never no not of ok on only optional or our out read rejected required safe same saved secret
		sent set shown so still stored strong that the their there this to too unique used valid visible weak what when where
		which who why with working wrong your`) {
		m[w] = true
	}
	return m
}()

// Clean is text without the details, and without control and invisible
// characters. Text that was cleaned before can be cleaned again.
func (c *Cleaner) Clean(text string) string {
	s := guardrail.Redact(narrow(text), c.own...)
	s = phrase.ReplaceAllString(s, "${1}${2}"+markSecret)
	s = replace(spoken, s, sayNoSecret)
	s = webAddress.ReplaceAllStringFunc(s, c.address)
	s = replace(unixHome, s, func(g []string) string { return g[1] + markName })
	s = replace(windowsHome, s, func(g []string) string { return g[1] + markName + g[2] })
	s = email.ReplaceAllLiteralString(s, markEmail)
	s = bareHost.ReplaceAllStringFunc(s, c.address)
	s = colons.ReplaceAllStringFunc(s, func(m string) string {
		for _, end := range []string{"", ".", ":"} { // of the sentence
			if ip, cut := strings.CutSuffix(m, end); cut && len(ip) > len("::") {
				if _, err := netip.ParseAddr(ip); err == nil {
					return markIP + end
				}
			}
		}
		return m
	})
	s = ipv4.ReplaceAllLiteralString(s, markIP)
	return number.ReplaceAllLiteralString(s, markNumber)
}

func replace(re *regexp.Regexp, s string, with func(groups []string) string) string {
	return re.ReplaceAllStringFunc(s, func(m string) string { return with(re.FindStringSubmatch(m)) })
}

func sayNoSecret(g []string) string {
	value := strings.ToLower(strings.TrimRight(g[3], ".,;:!?)"))
	switch {
	case strings.HasPrefix(value, "[") || ordinary[value]:
		return g[0]
	case strings.TrimSpace(g[2]) == "" && (len(value) < 4 || !strings.ContainsAny(value, "0123456789")):
		return g[0] // "password rules": nothing says that a secret follows.
	}
	return g[1] + g[2] + markSecret
}

// address is one web address or host name, or what may stay of it.
func (c *Cleaner) address(m string) string {
	whole := strings.TrimRight(m, ".,;:!?)]}*_")
	after := m[len(whole):]
	_, name, web := strings.Cut(whole, "://")
	if !web {
		name = whole
	}
	path := ""
	if i := strings.IndexAny(name, `/?#\`); i >= 0 {
		name, path = name[:i], name[i:]
	}
	host, _, _ := strings.Cut(name, ":")
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if !web && path == "" && fileType.MatchString(host) {
		return m
	}
	pages, known := c.keeps[host]
	if !known || strings.Contains(name, "@") {
		return markAddress + after
	}
	whole = whole[:len(whole)-len(path)]
	if pages {
		path, _, _ = strings.Cut(path, "?")
		path, _, _ = strings.Cut(path, "#")
		return whole + path + after
	}
	if strings.Trim(path, "/") != "" {
		path = "/" + markPath
	}
	return whole + path + after
}

// narrow writes the wide letters, digits, at signs and dots of a Chinese or
// Japanese keyboard as the plain ones, which the shapes above are made of.
func narrow(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '０' && r <= '９', r >= 'Ａ' && r <= 'Ｚ', r >= 'ａ' && r <= 'ｚ', r == '＠', r == '．':
			return r - '０' + '0'
		case r == utf8.RuneError:
			return -1
		}
		return r
	}, s)
}
