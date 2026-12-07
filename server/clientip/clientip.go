// Package clientip works out the address of the caller of an HTTP request
// when the server sits behind proxies, and the key a per-address rate limit
// counts.
//
// A header a client can set is never believed. The address is the
// connection's own peer unless that peer is a proxy the product trusts; then
// it is the nearest X-Forwarded-For hop that is not itself a trusted proxy.
package clientip

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Resolver holds what a product trusts. The zero value trusts nothing: the
// caller is always the connection's peer.
type Resolver struct {
	// Trusted are the proxies the product runs or sits behind (its reverse
	// proxy, a CDN's published ranges). With a chain of proxies list every
	// one, so the hops they added are skipped. An IPv4 range written in
	// IPv4-mapped form ("::ffff:10.0.0.0/104") counts as its IPv4 range.
	Trusted []netip.Prefix
	// Header names a header the hosting platform itself overwrites with the
	// caller's address and never passes through from the client, such as
	// "X-Vercel-Forwarded-For" on Vercel. Leave it empty anywhere else: off
	// such a platform the client can set it. When Trusted is not empty the
	// header is believed only from a trusted peer.
	Header string
}

// Addr is the caller's address, unmapped and without a zone. It is the zero
// Addr when the connection's peer address cannot be parsed, unless Header is
// set with nothing in Trusted: then the platform's header is believed
// whatever the peer is.
func (v Resolver) Addr(r *http.Request) netip.Addr {
	peer := peerAddr(r)
	trustedPeer := peer.IsValid() && contains(v.Trusted, peer)
	if v.Header != "" && (len(v.Trusted) == 0 || trustedPeer) {
		if a, ok := parse(r.Header.Get(v.Header)); ok && len(r.Header.Values(v.Header)) == 1 {
			return a
		}
	}
	if !trustedPeer {
		return peer
	}
	var hops []string
	for _, h := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(h, ",")...)
	}
	// From the right: each hop was appended by the proxy to its right, so a
	// client cannot get past a hop it does not control. A hop that is not an
	// address ends the walk at the last one that was.
	client := peer
	for i := len(hops) - 1; i >= 0; i-- {
		a, ok := parse(hops[i])
		if !ok {
			break
		}
		client = a
		if !contains(v.Trusted, a) {
			break
		}
	}
	return client
}

// Key is what a per-address limit counts for a: the address itself for IPv4
// (and IPv4-mapped IPv6), and the /64 for IPv6, where one site holds a whole
// /64 and could rotate within it. An invalid Addr gives "".
func Key(a netip.Addr) string {
	if !a.IsValid() {
		return ""
	}
	a = a.Unmap().WithZone("")
	if a.Is4() {
		return a.String()
	}
	p, _ := a.Prefix(64)
	return p.String()
}

// ParsePrefixes reads a comma-separated list of CIDRs and single addresses,
// the form of a trusted-proxies setting. Blank entries are skipped.
func ParsePrefixes(list string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.Split(list, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if !strings.Contains(f, "/") {
			a, err := netip.ParseAddr(f)
			if err != nil {
				return nil, err
			}
			a = a.Unmap()
			out = append(out, netip.PrefixFrom(a, a.BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(f)
		if err != nil {
			return nil, err
		}
		out = append(out, unmapPrefix(p).Masked())
	}
	return out, nil
}

// unmapPrefix is an IPv4-mapped IPv6 prefix as its IPv4 prefix, since every
// address here is compared unmapped; any other prefix as it is.
func unmapPrefix(p netip.Prefix) netip.Prefix {
	if a := p.Addr(); a.Is4In6() && p.Bits() >= 96 {
		return netip.PrefixFrom(a.Unmap(), p.Bits()-96)
	}
	return p
}

func peerAddr(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	a, _ := parse(host)
	return a
}

func parse(s string) (netip.Addr, bool) {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return netip.Addr{}, false
	}
	return a.Unmap().WithZone(""), true
}

func contains(ps []netip.Prefix, a netip.Addr) bool {
	for _, p := range ps {
		if unmapPrefix(p).Contains(a) {
			return true
		}
	}
	return false
}
