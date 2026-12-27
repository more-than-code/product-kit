package mail

import (
	"fmt"
	"html/template"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/language"
)

// Brand is what a Layout takes from the product: its name, addresses and
// colours. Name and both sets of colours are required; an address left empty
// is left out of the mail.
type Brand struct {
	Name string
	// LogoURL is a square PNG at a public https address, drawn at 36 x 36
	// (so at least 72 x 72). The name stands beside it, so the header reads
	// with pictures off. Many mail apps do not draw SVG.
	LogoURL string
	// SiteURL is the product's site, shown by its host name.
	SiteURL string
	// Support is the address people write to for help.
	Support string
	// Dark is used by the mail apps that follow the device's dark mode.
	// Others show Light, or recolour it themselves.
	Light, Dark Colors
}

// Colors is one set of colours, each as #rrggbb.
type Colors struct {
	Page, Card, Quiet  string // backgrounds; Quiet is behind a row and Content.Quiet
	Text, Muted        string
	Border             string
	Primary, OnPrimary string // the button and every link; the button's words
	Bad, Warning       string // the edge of a Row, by its Level
}

// Content is one mail in the layout. Every value is plain text: the layout
// escapes it for HTML and puts it on one line, so a name that a person typed
// can add neither markup nor a line of its own. Leave out what the mail does
// not need, but give a Text or a Row.
type Content struct {
	To string
	// Lang is the mail's language, such as "zh-CN"; "" is English. The
	// layout's own few words are in English, Simplified and Traditional
	// Chinese, and in English for any other language.
	Lang string
	// Subject is the mail's subject and its title.
	Subject string
	Text    []string // paragraphs
	Rows    []Row
	Button  Link
	// Quiet is the box for what to do when the mail was not expected.
	Quiet string
	// Reason says why the person gets this mail, and OptOut is where they
	// turn it off.
	Reason string
	OptOut Link
}

// Link is a label and an absolute http or https address. The zero Link is
// none.
type Link struct {
	Label, URL string
}

// Row is one thing the mail lists, such as a problem. Level only colours its
// edge, so Title or Text must say what is wrong.
type Row struct {
	Level       Level
	Title, Text string
	Link        Link
}

// Level is how serious a Row is.
type Level string

// The levels. A Row without one has a plain edge.
const (
	LevelNone    Level = ""
	LevelBad     Level = "bad"
	LevelWarning Level = "warning"
)

// Layout writes a product's mails in one look, as HTML and as plain text.
// Safe for concurrent use.
type Layout struct {
	brand Brand
	site  string // SiteURL's host
}

// NewLayout checks the brand: its addresses, and that every text and link
// reads on its background in both sets of colours (WCAG AA). Call it once at
// startup; a wrong brand is a mistake in the product's code.
func NewLayout(b Brand) (*Layout, error) {
	b.Name = oneLine(b.Name)
	if b.Name == "" {
		return nil, fmt.Errorf("mail: a brand needs a name")
	}
	if b.LogoURL != "" && (!webURL(b.LogoURL) || !strings.HasPrefix(b.LogoURL, "https://")) {
		return nil, fmt.Errorf("mail: the brand's logo needs an https address")
	}
	l := &Layout{brand: b}
	if b.SiteURL != "" {
		if !webURL(b.SiteURL) {
			return nil, fmt.Errorf("mail: the brand's site needs an absolute http or https address")
		}
		u, _ := url.Parse(b.SiteURL)
		l.site = u.Host
	}
	if b.Support != "" && !validAddress(b.Support) {
		return nil, fmt.Errorf("mail: the brand's support address is not one bare address")
	}
	if err := b.Light.check(); err != nil {
		return nil, fmt.Errorf("mail: light colours: %w", err)
	}
	if err := b.Dark.check(); err != nil {
		return nil, fmt.Errorf("mail: dark colours: %w", err)
	}
	return l, nil
}

// Message writes one mail. It returns ErrInvalid, with what is wrong but
// none of the mail's words, for content that cannot go out.
func (l *Layout) Message(c Content) (Message, error) {
	c = c.oneLined()
	if err := c.check(); err != nil {
		return Message{}, err
	}
	tag := language.English
	if c.Lang != "" {
		var err error
		if tag, err = language.Parse(c.Lang); err != nil {
			return Message{}, fmt.Errorf("%w: unknown language", ErrInvalid)
		}
	}
	_, i, _ := wordTags.Match(tag)
	w := allWords[i]
	w.Sent = strings.NewReplacer("{product}", l.brand.Name, "{address}", c.To).Replace(w.Sent)

	var html strings.Builder
	if err := layoutHTML.Execute(&html, layoutData{
		Content: c, Brand: l.brand, Site: l.site, Lang: tag.String(), Words: w,
		OutlookOpen: outlookOpen, OutlookClose: outlookClose,
	}); err != nil {
		return Message{}, err
	}
	m := Message{To: c.To, Subject: c.Subject, Text: l.text(c, w), HTML: html.String()}
	return m, m.Valid()
}

// text is the mail for the people and apps that read no HTML. Each address
// has a line of its own, so that an app can make a link of it.
func (l *Layout) text(c Content, w words) string {
	link := func(k Link) string { return k.Label + w.Colon + "\n" + k.URL }
	blocks := append([]string(nil), c.Text...)
	for _, r := range c.Rows {
		var lines []string
		for _, s := range []string{r.Title, r.Text} {
			if s != "" {
				lines = append(lines, s)
			}
		}
		if r.Link != (Link{}) {
			lines = append(lines, link(r.Link))
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	if c.Button != (Link{}) {
		blocks = append(blocks, link(c.Button))
	}
	if c.Quiet != "" {
		blocks = append(blocks, c.Quiet)
	}
	if c.Reason != "" {
		blocks = append(blocks, c.Reason)
	}
	if c.OptOut != (Link{}) {
		blocks = append(blocks, link(c.OptOut))
	}
	foot := []string{"--", w.Sent}
	for _, s := range []string{l.brand.SiteURL, l.brand.Support} {
		if s != "" {
			foot = append(foot, s)
		}
	}
	blocks = append(blocks, strings.Join(foot, "\n"))
	return strings.Join(blocks, "\n\n") + "\n"
}

// oneLined is c with each value on one line. It copies the slices, which are
// the caller's.
func (c Content) oneLined() Content {
	c.To, c.Subject, c.Quiet, c.Reason = strings.TrimSpace(c.To), oneLine(c.Subject), oneLine(c.Quiet), oneLine(c.Reason)
	c.Button.Label, c.OptOut.Label = oneLine(c.Button.Label), oneLine(c.OptOut.Label)
	text := make([]string, len(c.Text))
	for i, s := range c.Text {
		text[i] = oneLine(s)
	}
	rows := make([]Row, len(c.Rows))
	for i, r := range c.Rows {
		r.Title, r.Text, r.Link.Label = oneLine(r.Title), oneLine(r.Text), oneLine(r.Link.Label)
		rows[i] = r
	}
	c.Text, c.Rows = text, rows
	return c
}

func (c Content) check() error {
	links := []Link{c.Button, c.OptOut}
	for _, s := range c.Text {
		if s == "" {
			return fmt.Errorf("%w: an empty paragraph", ErrInvalid)
		}
	}
	for _, r := range c.Rows {
		if r.Title == "" && r.Text == "" {
			return fmt.Errorf("%w: a row needs a title or a text", ErrInvalid)
		}
		if r.Level != LevelNone && r.Level != LevelBad && r.Level != LevelWarning {
			return fmt.Errorf("%w: a row's level is not one of the layout's", ErrInvalid)
		}
		links = append(links, r.Link)
	}
	if len(c.Text)+len(c.Rows) == 0 {
		return fmt.Errorf("%w: neither a text nor a row", ErrInvalid)
	}
	for _, k := range links {
		if k != (Link{}) && (k.Label == "" || !webURL(k.URL)) {
			return fmt.Errorf("%w: a link needs a label and an absolute http or https address", ErrInvalid)
		}
	}
	// The address and the subject are checked before they are written out.
	return Message{To: c.To, Subject: c.Subject, Text: "-"}.Valid()
}

// oneLine turns each run of spaces, line breaks and control characters into
// one space, and drops the characters that change the text's direction: one
// in a typed name would turn round the words after it.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if (r >= '\u202a' && r <= '\u202e') || (r >= '\u2066' && r <= '\u2069') {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}

func webURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil &&
		!strings.ContainsFunc(s, unicode.IsSpace)
}

func validAddress(s string) bool {
	return strings.TrimSpace(s) == s && Message{To: s, Subject: "-", Text: "-"}.Valid() == nil
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Contrast WCAG 2 AA asks for: text, and a coloured edge.
const (
	textContrast = 4.5
	edgeContrast = 3.0
)

func (c Colors) check() error {
	type color struct{ name, hex string }
	page, card, quiet := color{"Page", c.Page}, color{"Card", c.Card}, color{"Quiet", c.Quiet}
	text, muted, primary := color{"Text", c.Text}, color{"Muted", c.Muted}, color{"Primary", c.Primary}
	onPrimary, bad, warning := color{"OnPrimary", c.OnPrimary}, color{"Bad", c.Bad}, color{"Warning", c.Warning}
	for _, k := range []color{page, card, quiet, text, muted, {"Border", c.Border}, primary, onPrimary, bad, warning} {
		if !hexColor.MatchString(k.hex) {
			return fmt.Errorf("%s is not a #rrggbb colour", k.name)
		}
	}
	for _, p := range []struct {
		on, back color
		min      float64
	}{
		{text, page, textContrast}, {text, card, textContrast}, {text, quiet, textContrast},
		{muted, page, textContrast}, {muted, card, textContrast}, {muted, quiet, textContrast},
		{primary, page, textContrast}, {primary, card, textContrast}, {primary, quiet, textContrast},
		{onPrimary, primary, textContrast},
		{bad, quiet, edgeContrast}, {warning, quiet, edgeContrast},
	} {
		if got := contrast(p.on.hex, p.back.hex); got < p.min {
			return fmt.Errorf("%s on %s has a contrast of %.2f, below %.1f", p.on.name, p.back.name, got, p.min)
		}
	}
	return nil
}

// contrast is WCAG 2's contrast ratio of two #rrggbb colours.
func contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func luminance(hex string) float64 {
	n, _ := strconv.ParseUint(hex[1:], 16, 32) // hexColor has matched
	channel := func(v uint64) float64 {
		c := float64(v&0xff) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(n>>16) + 0.7152*channel(n>>8) + 0.0722*channel(n)
}

// words is the text the layout adds, in one language, and the fonts that draw
// it.
type words struct {
	NotWorking, Sent, Colon string
	Fonts                   template.CSS
}

const (
	latinFonts       = "-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial"
	simplifiedFonts  = latinFonts + ",'PingFang SC','Hiragino Sans GB','Microsoft YaHei',sans-serif"
	traditionalFonts = latinFonts + ",'PingFang TC','Hiragino Sans CNS','Microsoft JhengHei',sans-serif"
)

// allWords is in wordTags' order; the first is for any other language.
var allWords = []words{
	{"Button not working? Open this link:", "Sent by {product} to {address}", ":", simplifiedFonts},
	{"按钮打不开？请打开此链接：", "由 {product} 发送至 {address}", "：", simplifiedFonts},
	{"按鈕打不開？請打開此連結：", "由 {product} 傳送至 {address}", "：", traditionalFonts},
}

var wordTags = language.NewMatcher([]language.Tag{language.English, language.SimplifiedChinese, language.TraditionalChinese})
