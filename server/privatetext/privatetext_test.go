package privatetext

import (
	"regexp"
	"strings"
	"testing"
)

func cleaner(t testing.TB) *Cleaner {
	t.Helper()
	c, err := New(Options{
		Sites: []string{"example.com", "docs.example.com"}, Hosts: []string{"github.com"},
		Own: []*regexp.Regexp{regexp.MustCompile(`seat-[0-9]+`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClean(t *testing.T) {
	c := cleaner(t)
	for in, want := range map[string]string{
		// Secrets, in a shape, as a setting and in a sentence.
		"use ghp_" + strings.Repeat("a1", 18): "use [REDACTED]",
		"DB_PASSWORD=sunshine":                "DB_PASSWORD=[REDACTED]",
		"My password is sunshine, why?":       "My password is [REDACTED] why?",
		"the API key is: abc":                 "the API key is: [REDACTED]",
		"password hunter22 does not work":     "password [REDACTED] does not work",
		`my password is "two words" ok`:       "my password is [REDACTED] ok",
		"my PIN is 4821":                      "my PIN is [REDACTED]",
		"seed phrase: one two three":          "seed phrase: [REDACTED]",
		"我的密码是sunshine怎么办":                    "我的密码是[REDACTED]怎么办",
		"我的密碼是：sunshine":                      "我的密碼是：[REDACTED]",
		"密钥 abc123 不能用":                       "密钥 [REDACTED] 不能用",
		"驗證碼為 482913":                         "驗證碼為 [REDACTED]",
		"我的token是abcd":                        "我的token是[REDACTED]",
		"on seat-12 now":                      "on [REDACTED] now",

		// Email addresses.
		"иван@пример.рф":                     "[email]",
		"write to jose\u0301@example.org":    "write to [email]",
		"找张伟@example.org谢谢":                  "[email]谢谢",
		"write to sam.b+x@mail.example.org.": "write to [email]",
		"我的邮箱是sam@example.org谢谢":             "我的邮箱是[email]谢谢",
		"ｊｏｅ＠ｅｘａｍｐｌｅ．ｏｒｇ":                    "[email]",
		"sam@pi:~$ ls":                       "[email]$ ls",
		"git@github.com:acme/app.git fails":  "[email] fails",

		// Web addresses and hosts.
		"see https://shop.acme.co/orders?id=7, please": "see [address], please",
		"访问https://acme.co/x然后怎么办":                     "访问[address]然后怎么办",
		"my site acme.co is down":                      "my site [address] is down",
		"db1.internal.acme.co:5432":                    "[address]",
		"müller.de":                                    "[address]",
		"nas.local":                                    "[address]",
		"example.com.evil.co":                          "[address]",
		"https://example.com@evil.co/a":                "[address]",
		"https://sam:pw1@example.com/a":                "[address]",
		"a.example.com":                                "[address]",
		"http://10.0.0.7:8080/admin":                   "[address]",
		"read https://Example.com/pricing?ref=me#top.": "read https://Example.com/pricing.",
		"docs.example.com/start":                       "docs.example.com/start",
		"https://github.com/acme/app":                  "https://github.com/[path]",
		"on github.com.":                               "on github.com.",

		// IP addresses.
		"ping 192.168.1.10 fails":  "ping [IP address] fails",
		"net 10.0.0.0/8":           "net [IP address]/8",
		"[2001:db8::1]:443":        "[[IP address]]:443",
		"it is fe80::1%eth0.":      "it is [IP address].",
		"::ffff:203.0.113.9 there": "[IP address] there",

		// Long numbers.
		"call +64 21 555 01 23":         "call [number]",
		"(021) 555-0123 now":            "[number] now",
		"card 4111-1111-1111-1111":      "card [number]",
		"电话１３８００１３８０００谢谢":               "电话[number]谢谢",
		"身份证11010519491231002X":         "身份证[number]",
		"/home/sam/app.yml":             "/home/[name]/app.yml",
		"/Users/sam.smith":              "/Users/[name]",
		`C:\Users\Sam Hill\app`:         `C:\Users\[name]\app`,
		`C:\Users\sam is it`:            `C:\Users\[name] is it`,
		"a\u202eb and \u200bsk":         "ab and sk",
		"  What does it cost?\n":        "What does it cost?",
		"[email] and [REDACTED] stays.": "[email] and [REDACTED] stays.",
	} {
		got := c.Clean(in)
		if got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
		if again := c.Clean(got); again != got {
			t.Errorf("cleaned again, %q became %q", got, again)
		}
	}
}

func TestCleanLeavesOrdinaryText(t *testing.T) {
	c := cleaner(t)
	for _, s := range []string{
		"Do I need Kubernetes, or does Docker with docker-compose.yml do?",
		"It costs $20 a month for 3 servers, about 200,000 requests.",
		"At 12:30:45 the deploy stopped with exit code 137.",
		"My password is wrong. What is a token? The token is not accepted.",
		"Is a passwordless sign-in safe? Which password rules do you have?",
		"In C++ std::string, and main.go:12 fails.",
		"v1.25.0 works, e.g. on Node.js 22.",
		"密码忘了怎么办？令牌是什么？",
		"Family 👨‍👩‍👧 says hi",
	} {
		if got := c.Clean(s); got != s {
			t.Errorf("%q became %q", s, got)
		}
	}
}

func TestNewRefusesWhatIsNoHost(t *testing.T) {
	for _, h := range []string{"", "https://example.com", "example.com/docs", "Example.com", "example", "example.com:443", "*.example.com"} {
		if _, err := New(Options{Sites: []string{h}}); err == nil {
			t.Errorf("%q was taken", h)
		}
		if _, err := New(Options{Hosts: []string{h}}); err == nil {
			t.Errorf("%q was taken", h)
		}
	}
	if _, err := New(Options{Own: []*regexp.Regexp{nil}}); err == nil {
		t.Error("a nil pattern was taken")
	}
}
