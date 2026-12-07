package clientip_test

import (
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/more-than-code/product-kit/server/clientip"
)

// The cases of Skill Forge's and Defect Drainer's ClientIP tests, which this
// package replaces.
func TestAddr(t *testing.T) {
	trusted, err := clientip.ParsePrefixes("10.0.0.0/8, 173.245.48.0/20, 172.20.0.5")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, peer string
		xff        []string
		want       string
	}{
		{"no proxy", "203.0.113.9:1", nil, "203.0.113.9"},
		{"untrusted peer ignores the header", "203.0.113.9:1", []string{"198.51.100.1"}, "203.0.113.9"},
		{"trusted peer, no header", "10.0.0.2:1", nil, "10.0.0.2"},
		{"one proxy", "10.0.0.2:1", []string{"198.51.100.1"}, "198.51.100.1"},
		{"CDN node skipped", "10.0.0.2:1", []string{"198.51.100.1, 173.245.48.7"}, "198.51.100.1"},
		{"forged left entry ignored", "10.0.0.2:1", []string{"6.6.6.6, 198.51.100.1, 173.245.48.7"}, "198.51.100.1"},
		{"forged left entries, one proxy", "10.0.0.2:1", []string{"10.0.0.1, 6.6.6.6, 198.51.100.1"}, "198.51.100.1"},
		{"every hop trusted: leftmost", "10.0.0.2:1", []string{"173.245.48.8, 173.245.48.7"}, "173.245.48.8"},
		{"a hop that is no address stops the walk", "10.0.0.2:1", []string{"junk, 173.245.48.7"}, "173.245.48.7"},
		{"only garbage: the peer", "10.0.0.2:1", []string{"not-an-ip"}, "10.0.0.2"},
		{"two headers read as one list", "10.0.0.2:1", []string{"6.6.6.6", "198.51.100.2"}, "198.51.100.2"},
		{"IPv4-mapped peer", "[::ffff:172.20.0.5]:443", []string{"198.51.100.3"}, "198.51.100.3"},
		{"IPv4-mapped hop", "10.0.0.2:1", []string{"::ffff:198.51.100.4"}, "198.51.100.4"},
		{"IPv6 caller", "10.0.0.2:1", []string{"2001:db8::1"}, "2001:db8::1"},
		{"peer without a port", "203.0.113.9", nil, "203.0.113.9"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.peer
		for _, v := range c.xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := (clientip.Resolver{Trusted: trusted}).Addr(r).String(); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}

	// Nothing trusted: always the peer.
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "172.20.0.5:443"
	r.Header.Set("X-Forwarded-For", "198.51.100.1")
	if got := (clientip.Resolver{}).Addr(r).String(); got != "172.20.0.5" {
		t.Errorf("nothing trusted: got %s", got)
	}

	// A peer that is no address gives the zero Addr, never a header value.
	r.RemoteAddr = "@"
	if got := (clientip.Resolver{Trusted: trusted}).Addr(r); got.IsValid() {
		t.Errorf("unparsable peer: got %s", got)
	}
}

func TestPlatformHeader(t *testing.T) {
	const h = "X-Vercel-Forwarded-For"
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, c := range []struct {
		name    string
		v       clientip.Resolver
		peer    string
		headers []string
		xff     string
		want    string
	}{
		{"believed on the platform", clientip.Resolver{Header: h}, "192.0.2.1:1", []string{"198.51.100.7"}, "", "198.51.100.7"},
		{"wins over X-Forwarded-For", clientip.Resolver{Header: h}, "192.0.2.1:1", []string{"198.51.100.7"}, "6.6.6.6", "198.51.100.7"},
		{"absent: the peer", clientip.Resolver{Header: h}, "192.0.2.1:1", nil, "6.6.6.6", "192.0.2.1"},
		{"a list is not one address: the peer", clientip.Resolver{Header: h}, "192.0.2.1:1", []string{"6.6.6.6, 198.51.100.7"}, "", "192.0.2.1"},
		{"sent twice: the peer", clientip.Resolver{Header: h}, "192.0.2.1:1", []string{"6.6.6.6", "198.51.100.7"}, "", "192.0.2.1"},
		{"with Trusted, an untrusted peer is not believed", clientip.Resolver{Header: h, Trusted: trusted}, "192.0.2.1:1", []string{"6.6.6.6"}, "", "192.0.2.1"},
		{"with Trusted, a trusted peer is believed", clientip.Resolver{Header: h, Trusted: trusted}, "10.0.0.2:1", []string{"198.51.100.7"}, "", "198.51.100.7"},
		{"with Trusted, a bad header falls back to the hops", clientip.Resolver{Header: h, Trusted: trusted}, "10.0.0.2:1", []string{"junk"}, "198.51.100.8", "198.51.100.8"},
		{"nothing trusted: believed whatever the peer is", clientip.Resolver{Header: h}, "@", []string{"198.51.100.7"}, "", "198.51.100.7"},
		{"with Trusted, an unparsable peer is not believed", clientip.Resolver{Header: h, Trusted: trusted}, "@", []string{"198.51.100.7"}, "", "invalid IP"},
		{"no Header set: the header is ignored", clientip.Resolver{}, "192.0.2.1:1", []string{"6.6.6.6"}, "", "192.0.2.1"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.peer
		for _, v := range c.headers {
			r.Header.Add(h, v)
		}
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := c.v.Addr(r).String(); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

// A trusted range written in IPv4-mapped form matches, parsed or built by hand.
func TestMappedTrustedPrefix(t *testing.T) {
	parsed, _ := clientip.ParsePrefixes("::ffff:10.0.0.0/104")
	for name, trusted := range map[string][]netip.Prefix{
		"parsed": parsed,
		"built":  {netip.MustParsePrefix("::ffff:10.0.0.0/104")},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "10.0.0.2:1"
		r.Header.Set("X-Forwarded-For", "198.51.100.1")
		if got := (clientip.Resolver{Trusted: trusted}).Addr(r).String(); got != "198.51.100.1" {
			t.Errorf("%s: got %s", name, got)
		}
	}
}

func TestKey(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.9":          "203.0.113.9",
		"::ffff:203.0.113.9":   "203.0.113.9",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
		"2001:db8:1:2::1":      "2001:db8:1:2::/64",
		"fe80::1%eth0":         "fe80::/64",
	} {
		if got := clientip.Key(netip.MustParseAddr(in)); got != want {
			t.Errorf("Key(%s) = %s, want %s", in, got, want)
		}
	}
	if got := clientip.Key(netip.Addr{}); got != "" {
		t.Errorf("Key of the zero Addr = %q", got)
	}
}

func TestParsePrefixes(t *testing.T) {
	got, err := clientip.ParsePrefixes(" 10.0.0.0/8 ,, 192.0.2.7, 2001:db8::1, 10.1.2.3/16, ::ffff:172.16.0.0/108, ::ffff:192.0.2.9 ")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"10.0.0.0/8", "192.0.2.7/32", "2001:db8::1/128", "10.1.0.0/16", "172.16.0.0/12", "192.0.2.9/32"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i].String() != want[i] {
			t.Errorf("entry %d: %s, want %s", i, got[i], want[i])
		}
	}
	if got, err := clientip.ParsePrefixes(""); err != nil || len(got) != 0 {
		t.Errorf("empty list: %v, %v", got, err)
	}
	for _, bad := range []string{"nope", "10.0.0.0/99"} {
		if _, err := clientip.ParsePrefixes(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
