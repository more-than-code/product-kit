package safefetch

import (
	"context"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// blockedRanges are refused on top of the netip predicates in Blocked: the
// union of the lists Deploybot, Briefed and Tutored kept.
var blockedRanges = prefixes(
	"0.0.0.0/8",        // "this network"
	"100.64.0.0/10",    // carrier-grade NAT
	"192.0.0.0/24",     // IETF protocol assignments
	"192.0.2.0/24",     // documentation
	"192.88.99.0/24",   // 6to4 relay anycast
	"198.18.0.0/15",    // benchmarking
	"198.51.100.0/24",  // documentation
	"203.0.113.0/24",   // documentation
	"240.0.0.0/4",      // reserved, including broadcast
	"168.63.129.16/32", // Azure's host address
	"::/96",            // IPv4-compatible (deprecated)
	"::ffff:0:0:0/96",  // IPv4-translated (SIIT): embeds an IPv4 address
	"64:ff9b::/96",     // NAT64: reaches any IPv4 address
	"64:ff9b:1::/48",   // local NAT64
	"100::/64",         // discard
	"2001::/32",        // Teredo (embeds an IPv4 address)
	"2001:10::/28",     // ORCHID
	"2001:db8::/32",    // documentation
	"2002::/16",        // 6to4 (embeds an IPv4 address)
	"fec0::/10",        // site-local (deprecated)
)

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, p := range list {
		out[i] = netip.MustParsePrefix(p)
	}
	return out
}

// Blocked reports whether the guard refuses to connect to addr: anything
// that is not a public unicast address. Loopback, private, link-local (which
// holds the cloud metadata address), unique-local, multicast and unspecified
// addresses, the ranges above, and every address with a zone are refused. An
// IPv4-mapped IPv6 address is judged as its IPv4 address.
func Blocked(addr netip.Addr) bool {
	if addr.Zone() != "" {
		return true
	}
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() ||
		addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	for _, p := range blockedRanges {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// Resolver looks up the addresses of a host name. *net.Resolver satisfies it.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// guard is the connection rule shared by both clients of a Client.
type guard struct {
	allowHTTP    bool
	allowPrivate bool
	allowHost    func(host string) bool
	timeout      time.Duration // bounds one dialContext, lookup and every dial together; 0 is no bound
	resolver     Resolver
	dial         func(ctx context.Context, network, addr string) (net.Conn, error)
}

// checkURL is the rule for every URL requested, the first and each
// redirect's: https (or http with AllowHTTP), a host, no user name or
// password, no IPv6 zone, the scheme's default port, and a host the product
// allows. AllowPrivate lifts only the port rule.
func (g *guard) checkURL(u *url.URL) *Error {
	switch {
	case u.Scheme == "https", u.Scheme == "http" && g.allowHTTP:
	default:
		return &Error{Code: CodeScheme}
	}
	host := u.Hostname()
	if host == "" || u.User != nil || u.Opaque != "" || strings.Contains(host, "%") {
		return &Error{Code: CodeInvalidURL}
	}
	if port := u.Port(); port != "" && port != defaultPort(u.Scheme) && !g.allowPrivate {
		return &Error{Code: CodeInvalidURL}
	}
	if g.allowHost != nil && !g.allowHost(strings.ToLower(host)) {
		return &Error{Code: CodeBlockedAddress, Detail: "host not allowed"}
	}
	return nil
}

func defaultPort(scheme string) string {
	if scheme == "http" {
		return "80"
	}
	return "443"
}

func (g *guard) portAllowed(port string) bool {
	return g.allowPrivate || port == "443" || (g.allowHTTP && port == "80")
}

// dialContext resolves the host, refuses it when any of its addresses is
// blocked (whoever answers the lookup chooses their order), and dials the
// checked addresses by IP in order, so the address checked is the address
// connected. The lookup and all the dials share one timeout, so a host with
// many dead addresses cannot hold a caller for a timeout each.
func (g *guard) dialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if g.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, g.timeout)
		defer cancel()
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, &Error{Code: CodeInvalidURL}
	}
	if !g.portAllowed(port) {
		return nil, &Error{Code: CodeBlockedAddress, Detail: "port not allowed"}
	}
	var addrs []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{ip}
	} else if addrs, err = g.resolver.LookupNetIP(ctx, "ip", host); err != nil || len(addrs) == 0 {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &Error{Code: CodeDNSFailed}
	}
	if !g.allowPrivate {
		for _, ip := range addrs {
			if Blocked(ip) {
				return nil, &Error{Code: CodeBlockedAddress}
			}
		}
	}
	var lastErr error
	for _, ip := range addrs {
		conn, err := g.dial(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

// dialer is the production TCP dialer. Control sees the socket address the
// kernel connects to, so a later change to dialContext cannot skip the
// address check.
func (g *guard) dialer() *net.Dialer {
	return &net.Dialer{Control: g.control}
}

func (g *guard) control(_, address string, _ syscall.RawConn) error {
	if g.allowPrivate {
		return nil
	}
	ap, err := netip.ParseAddrPort(address)
	if err != nil || Blocked(ap.Addr()) || !g.portAllowed(strconv.Itoa(int(ap.Port()))) {
		return &Error{Code: CodeBlockedAddress}
	}
	return nil
}
