package mail_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/more-than-code/product-kit/server/mail"
)

func brand() mail.Brand {
	return mail.Brand{
		Name: "Acme", LogoURL: "https://acme.example/logo.png", SiteURL: "https://acme.example", Support: "support@acme.example",
		Light: mail.Colors{
			Page: "#eef1f6", Card: "#ffffff", Quiet: "#f4f6fa", Text: "#181d26", Muted: "#475060", Border: "#d3d9e3",
			Primary: "#2f509c", OnPrimary: "#ffffff", Bad: "#a3231f", Warning: "#7d5200",
		},
		Dark: mail.Colors{
			Page: "#0f141a", Card: "#1c2534", Quiet: "#243044", Text: "#e8ecf4", Muted: "#a3adbd", Border: "#344055",
			Primary: "#83a8fa", OnPrimary: "#0f141a", Bad: "#ff8f8a", Warning: "#e0b06a",
		},
	}
}

func write(t *testing.T, b mail.Brand, c mail.Content) mail.Message {
	t.Helper()
	l, err := mail.NewLayout(b)
	if err != nil {
		t.Fatal(err)
	}
	m, err := l.Message(c)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func full() mail.Content {
	return mail.Content{
		To: "ada@example.com", Subject: "2 problems", Text: []string{"First.", "Second."},
		Rows: []mail.Row{
			{Level: mail.LevelBad, Title: "web-1 is offline", Text: "Quiet for 12 min.", Link: mail.Link{Label: "Open web-1", URL: "https://app.acme.example/hosts/1"}},
			{Level: mail.LevelWarning, Title: "db-1 is nearly full"},
			{Text: "And 3 more."},
		},
		Button: mail.Link{Label: "Open the app", URL: "https://app.acme.example/verify#token=a-b_c"},
		Quiet:  "If this was not you, ignore it.",
		Reason: "You run these hosts.", OptOut: mail.Link{Label: "Turn off", URL: "https://app.acme.example/emails"},
	}
}

func TestLayoutText(t *testing.T) {
	m := write(t, brand(), full())
	want := `First.

Second.

web-1 is offline
Quiet for 12 min.
Open web-1:
https://app.acme.example/hosts/1

db-1 is nearly full

And 3 more.

Open the app:
https://app.acme.example/verify#token=a-b_c

If this was not you, ignore it.

You run these hosts.

Turn off:
https://app.acme.example/emails

--
Sent by Acme to ada@example.com
https://acme.example
support@acme.example
`
	if m.Text != want {
		t.Errorf("text:\n%s\nwant:\n%s", m.Text, want)
	}
	if m.To != "ada@example.com" || m.Subject != "2 problems" {
		t.Errorf("to %q, subject %q", m.To, m.Subject)
	}
}

func TestLayoutHTMLHoldsEveryPart(t *testing.T) {
	h := write(t, brand(), full()).HTML
	last := 0
	for _, part := range []string{
		`<html lang="en">`, `prefers-color-scheme: dark`, `background-color: #0f141a !important`, `color: #83a8fa !important`,
		`src="https://acme.example/logo.png"`, `>Acme</td>`, `>2 problems</h1>`, `>First.</td>`, `>Second.</td>`,
		`m-edge-bad"`, `solid #a3231f`, `>web-1 is offline<`, `>Quiet for 12 min.<`, `href="https://app.acme.example/hosts/1"`, `>Open web-1</a>`,
		`m-edge-warning"`, `solid #7d5200`, `>db-1 is nearly full<`, `m-edge"`, `solid #d3d9e3`, `>And 3 more.<`,
		`href="https://app.acme.example/verify#token=a-b_c"`, `>Open the app</a>`, `>If this was not you, ignore it.<`,
		`Button not working? Open this link:`, `>https://app.acme.example/verify#token=a-b_c</a>`,
		`You run these hosts. <a`, `>Turn off</a>`,
		`Sent by Acme to ada@example.com`, `>acme.example</a>`, `href="mailto:support@acme.example"`,
	} {
		i := strings.Index(h[last:], part)
		if i < 0 {
			t.Fatalf("missing after byte %d: %s\n%s", last, part, h)
		}
		last += i
	}
	if strings.Contains(h, "ZgotmplZ") {
		t.Error("the template refused a value")
	}
}

func TestLayoutLeavesOutWhatIsNotGiven(t *testing.T) {
	b := brand()
	b.LogoURL, b.SiteURL, b.Support = "", "", ""
	m := write(t, b, mail.Content{To: "ada@example.com", Subject: "Hello", Text: []string{"Only this."}})
	for _, no := range []string{"<a ", "<img", "mailto:", "Button not working", `class="m-quiet`, "middot"} {
		if strings.Contains(m.HTML, no) {
			t.Errorf("HTML holds %q", no)
		}
	}
	if want := "Only this.\n\n--\nSent by Acme to ada@example.com\n"; m.Text != want {
		t.Errorf("text %q, want %q", m.Text, want)
	}
}

// A mail loads the logo and nothing else.
func TestLayoutLoadsOnlyTheLogo(t *testing.T) {
	h := strings.ToLower(write(t, brand(), full()).HTML)
	for _, no := range []string{"<script", "<link", "@import", "@font-face", "url(", "<iframe", "<form"} {
		if strings.Contains(h, no) {
			t.Errorf("HTML holds %q", no)
		}
	}
	if n := strings.Count(h, "src="); n != 1 {
		t.Errorf("%d sources, want the logo's alone", n)
	}
}

func TestLayoutEscapesEveryValue(t *testing.T) {
	const bad = "<b id=x>\"'&\r\n--\nSent by Evil"
	b := brand()
	b.Name = bad
	m := write(t, b, mail.Content{
		To: "a&b@example.com", Subject: bad, Text: []string{bad},
		Rows:   []mail.Row{{Title: bad, Text: bad, Link: mail.Link{Label: bad, URL: `https://a.example/'><b`}}},
		Button: mail.Link{Label: bad, URL: `https://a.example/?q="><b`}, Quiet: bad,
		Reason: bad, OptOut: mail.Link{Label: bad, URL: "https://a.example/"},
	})
	if regexp.MustCompile(`<b[ >]`).MatchString(m.HTML) {
		t.Errorf("markup came through:\n%s", m.HTML)
	}
	if strings.Contains(m.HTML, `q=">`) {
		t.Error("an address ended its attribute")
	}
	for _, line := range strings.Split(m.Text, "\n") {
		if line == "Sent by Evil" {
			t.Error("a value made a line of its own in the text")
		}
	}
	if strings.ContainsAny(m.Subject, "\r\n") {
		t.Errorf("subject %q", m.Subject)
	}
	if n := strings.Count(m.Text, "\n--\n"); n != 1 {
		t.Errorf("%d footers in the text", n)
	}
}

func TestLayoutLanguages(t *testing.T) {
	for _, c := range []struct{ lang, html, sent, button string }{
		{"", "en", "Sent by Acme to ada@example.com", "Button not working? Open this link:"},
		{"en-NZ", "en-NZ", "Sent by Acme to ada@example.com", "Button not working? Open this link:"},
		{"fr", "fr", "Sent by Acme to ada@example.com", "Button not working? Open this link:"},
		{"zh", "zh", "由 Acme 发送至 ada@example.com", "按钮打不开？请打开此链接："},
		{"zh-CN", "zh-CN", "由 Acme 发送至 ada@example.com", "按钮打不开？请打开此链接："},
		{"zh-TW", "zh-TW", "由 Acme 傳送至 ada@example.com", "按鈕打不開？請打開此連結："},
		{"zh-HK", "zh-HK", "由 Acme 傳送至 ada@example.com", "按鈕打不開？請打開此連結："},
		{"zh-Hant", "zh-Hant", "由 Acme 傳送至 ada@example.com", "按鈕打不開？請打開此連結："},
	} {
		t.Run(c.lang, func(t *testing.T) {
			in := full()
			in.Lang = c.lang
			m := write(t, brand(), in)
			if !strings.Contains(m.HTML, `<html lang="`+c.html+`">`) || !strings.Contains(m.HTML, c.sent) || !strings.Contains(m.HTML, c.button) {
				t.Errorf("HTML:\n%s", m.HTML)
			}
			if !strings.Contains(m.Text, "\n"+c.sent+"\n") {
				t.Errorf("text:\n%s", m.Text)
			}
		})
	}
}

func TestLayoutRefusesContent(t *testing.T) {
	l, err := mail.NewLayout(brand())
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*mail.Content){
		"no address":         func(c *mail.Content) { c.To = "" },
		"two addresses":      func(c *mail.Content) { c.To = "a@example.com,b@example.com" },
		"no subject":         func(c *mail.Content) { c.Subject = " \n" },
		"no text or row":     func(c *mail.Content) { c.Text, c.Rows = nil, nil },
		"empty paragraph":    func(c *mail.Content) { c.Text = []string{" "} },
		"empty row":          func(c *mail.Content) { c.Rows = []mail.Row{{Level: mail.LevelBad}} },
		"unknown level":      func(c *mail.Content) { c.Rows[0].Level = "loud" },
		"script link":        func(c *mail.Content) { c.Button.URL = "javascript:alert(1)" },
		"relative link":      func(c *mail.Content) { c.OptOut.URL = "/emails" },
		"link with a break":  func(c *mail.Content) { c.Button.URL = "https://a.example/ x" },
		"link with a login":  func(c *mail.Content) { c.Button.URL = "https://acme.example@evil.example/" },
		"link with no label": func(c *mail.Content) { c.Rows[0].Link.Label = "" },
		"label with no link": func(c *mail.Content) { c.Button.URL = "" },
		"unknown language":   func(c *mail.Content) { c.Lang = `en"><b>` },
	} {
		t.Run(name, func(t *testing.T) {
			c := full()
			change(&c)
			if m, err := l.Message(c); !errors.Is(err, mail.ErrInvalid) || m != (mail.Message{}) {
				t.Errorf("got %v, %v; want ErrInvalid and no message", m, err)
			}
		})
	}
}

func TestLayoutKeepsTheCallersContent(t *testing.T) {
	c := full()
	c.Text[0], c.Rows[0].Title = "a\nb", "c\nd"
	write(t, brand(), c)
	if c.Text[0] != "a\nb" || c.Rows[0].Title != "c\nd" {
		t.Error("the caller's slices were changed")
	}
}

func TestNewLayoutRefusesABrand(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*mail.Brand)
		says   string
	}{
		"no name":          {func(b *mail.Brand) { b.Name = " " }, "name"},
		"http logo":        {func(b *mail.Brand) { b.LogoURL = "http://acme.example/logo.png" }, "logo"},
		"data logo":        {func(b *mail.Brand) { b.LogoURL = "data:image/png;base64,AA" }, "logo"},
		"site has no host": {func(b *mail.Brand) { b.SiteURL = "acme.example" }, "site"},
		"support":          {func(b *mail.Brand) { b.Support = "Acme <a@acme.example>" }, "support"},
		"no dark colours":  {func(b *mail.Brand) { b.Dark = mail.Colors{} }, "dark colours: Page"},
		"not a colour":     {func(b *mail.Brand) { b.Light.Border = "red;}" }, "light colours: Border"},
		"pale text":        {func(b *mail.Brand) { b.Light.Muted = "#999999" }, "light colours: Muted on Page"},
		"button's words":   {func(b *mail.Brand) { b.Dark.OnPrimary = "#ffffff" }, "dark colours: OnPrimary on Primary"},
		"level's edge":     {func(b *mail.Brand) { b.Light.Warning = "#ffcc00" }, "light colours: Warning on Quiet"},
	} {
		t.Run(name, func(t *testing.T) {
			b := brand()
			c.change(&b)
			if _, err := mail.NewLayout(b); err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("got %v, want an error with %q", err, c.says)
			}
		})
	}
}

// Each pair that a mail draws is checked: here every other pair reads.
func TestNewLayoutChecksEveryPair(t *testing.T) {
	for _, c := range []struct {
		says   string
		change func(*mail.Colors)
	}{
		{"Text on Page", func(c *mail.Colors) { c.Text, c.Page = "#767676", "#eeeeee" }},
		{"Text on Card", func(c *mail.Colors) { c.Text, c.Card = "#767676", "#eeeeee" }},
		{"Text on Quiet", func(c *mail.Colors) { c.Text, c.Quiet = "#767676", "#eeeeee" }},
		{"Muted on Page", func(c *mail.Colors) { c.Muted, c.Page = "#767676", "#eeeeee" }},
		{"Muted on Card", func(c *mail.Colors) { c.Muted, c.Card = "#767676", "#eeeeee" }},
		{"Muted on Quiet", func(c *mail.Colors) { c.Muted, c.Quiet = "#767676", "#eeeeee" }},
		{"Primary on Page", func(c *mail.Colors) { c.Primary, c.Page = "#767676", "#eeeeee" }},
		{"Primary on Card", func(c *mail.Colors) { c.Primary, c.Card = "#767676", "#eeeeee" }},
		{"Primary on Quiet", func(c *mail.Colors) { c.Primary, c.Quiet = "#767676", "#eeeeee" }},
		{"OnPrimary on Primary", func(c *mail.Colors) { c.OnPrimary = "#666666" }},
		{"Bad on Quiet", func(c *mail.Colors) { c.Bad, c.Quiet = "#949494", "#eeeeee" }},
		{"Warning on Quiet", func(c *mail.Colors) { c.Warning, c.Quiet = "#949494", "#eeeeee" }},
	} {
		t.Run(c.says, func(t *testing.T) {
			colors := mail.Colors{
				Page: "#ffffff", Card: "#ffffff", Quiet: "#ffffff", Text: "#000000", Muted: "#000000", Border: "#ffffff",
				Primary: "#000000", OnPrimary: "#ffffff", Bad: "#000000", Warning: "#000000",
			}
			b := brand()
			b.Light, b.Dark = colors, colors
			if _, err := mail.NewLayout(b); err != nil {
				t.Fatal(err)
			}
			c.change(&b.Dark)
			if _, err := mail.NewLayout(b); err == nil || !strings.Contains(err.Error(), "dark colours: "+c.says+" ") {
				t.Errorf("got %v, want an error with %q", err, c.says)
			}
		})
	}
}

// A class with no dark rule keeps its light colour among dark ones.
func TestLayoutHasADarkRuleForEveryClass(t *testing.T) {
	head, body, _ := strings.Cut(write(t, brand(), full()).HTML, "</head>")
	seen := map[string]bool{}
	for _, attr := range regexp.MustCompile(`class="([^"]*)"`).FindAllStringSubmatch(body, -1) {
		for _, class := range strings.Fields(attr[1]) {
			seen[class] = true
			if !strings.Contains(head, "."+class+" {") {
				t.Errorf("no dark rule for %s", class)
			}
		}
	}
	if len(seen) != 11 {
		t.Errorf("%d classes: %v, want the 11 the layout has", len(seen), seen)
	}
}

func TestLayoutHasWhatOnlySomeAppsShow(t *testing.T) {
	h := write(t, brand(), full()).HTML
	for _, part := range []string{
		`<!--[if mso]><table role="presentation" width="560"`, `<!--[if mso]></td></tr></table><![endif]-->`,
		`<div style="display:none;max-height:0;overflow:hidden;mso-hide:all;">First.</div>`,
	} {
		if strings.Count(h, part) != 1 {
			t.Errorf("want one %s", part)
		}
	}
}

func TestLayoutCleansTypedText(t *testing.T) {
	const typed = "a\u202eb\u2066c\u2069\x00d\x1b \u2028e \U0001f469\u200d\U0001f52c"
	const want = "abc d e \U0001f469\u200d\U0001f52c" // the joiner stays: emoji need it
	m := write(t, brand(), mail.Content{To: "ada@example.com", Subject: typed, Text: []string{typed}})
	if m.Subject != want || !strings.HasPrefix(m.Text, want+"\n\n--\n") || !strings.Contains(m.HTML, ">"+want+"</h1>") {
		t.Errorf("subject %q, text %q", m.Subject, m.Text)
	}
}
