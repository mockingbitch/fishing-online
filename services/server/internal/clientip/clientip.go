// Package clientip finds the address of the client behind trusted reverse
// proxies. Every per-address limit of the server (login and registration in
// httpapi and auth, connection and handshake limits in wsapi) keys on the
// address this package returns, so all of them agree on who the client is.
//
// Without trusted proxies (the default) the answer is the TCP peer and
// X-Forwarded-For is ignored: any client can write that header. With
// TRUSTED_PROXIES set, the header is read only when the TCP peer is one of
// the trusted proxies, and the answer is the right-most address in it that
// is not itself a trusted proxy: the address the outermost trusted proxy
// saw. Everything to the left of that was written by the client or by
// proxies we do not trust and is never used.
//
// A request that carries X-Forwarded-For from a peer that is not trusted is
// logged (once per peer per hour, bounded memory): that is how a deployment
// learns that its proxy reaches the server from another address than the
// one in TRUSTED_PROXIES (e.g. the Docker bridge gateway instead of
// 127.0.0.1), which would silently make every player one address.
package clientip

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ufj/server/internal/ratelimit"
)

// HeaderXFF is the only forwarding header read. RFC 7239 Forwarded is not
// supported: the proxy must write X-Forwarded-For.
const HeaderXFF = "X-Forwarded-For"

// maxHops bounds how many X-Forwarded-For entries one request makes the
// resolver look at. The header size is already bounded by the server's
// MaxHeaderBytes; this keeps the walk short whatever the header holds.
const maxHops = 32

// Shortest prefixes accepted in TRUSTED_PROXIES. A wider one (0.0.0.0/0,
// or 0.0.0.0/1 plus 128.0.0.0/1) trusts a large part of the Internet, and
// any host in it could choose its own address.
const (
	minBits4 = 8
	minBits6 = 32
)

// Untrusted-header warnings: at most one per address block (Block) per
// warnEvery, remembering at most warnPeers blocks, and at most warnBurst
// in the whole process per warnWindow; the ones held back are counted and
// reported with the next warning that goes out.
const (
	warnEvery  = time.Hour
	warnPeers  = 1024
	warnBurst  = 10
	warnWindow = time.Minute
)

// Resolver maps a request to its client address. A nil *Resolver trusts no
// proxy and logs nothing. Safe for concurrent use.
type Resolver struct {
	trusted []netip.Prefix
	logger  *slog.Logger
	warned  *ratelimit.Buckets // one token per address block per warnEvery
	global  *ratelimit.Buckets // warnBurst tokens per warnWindow, one key
	held    atomic.Int64       // warnings held back by global since the last one
	now     func() time.Time
}

// New returns the resolver for trusted (from ParsePrefixes; empty: trust
// nobody). With a logger it warns when X-Forwarded-For comes from a peer
// that is not trusted. Never nil.
func New(trusted []netip.Prefix, logger *slog.Logger) *Resolver {
	r := &Resolver{trusted: trusted, logger: logger, now: time.Now}
	if logger != nil {
		r.warned = ratelimit.New(1/warnEvery.Seconds(), 1, warnPeers)
		r.global = ratelimit.New(warnBurst/warnWindow.Seconds(), warnBurst, 1)
	}
	return r
}

// Parse is ParsePrefixes then New without a logger; an empty list returns
// nil (trust nobody).
func Parse(list string) (*Resolver, error) {
	trusted, err := ParsePrefixes(list)
	if err != nil || len(trusted) == 0 {
		return nil, err
	}
	return New(trusted, nil), nil
}

// ParsePrefixes reads a comma-separated list of CIDR prefixes
// ("10.0.0.0/8", "2001:db8::/32") or single addresses ("192.0.2.7", taken
// as /32 or /128). An empty list is valid and trusts nobody. A prefix
// shorter than /8 (IPv4) or /32 (IPv6) is refused.
func ParsePrefixes(list string) ([]netip.Prefix, error) {
	var trusted []netip.Prefix
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		var p netip.Prefix
		if strings.Contains(item, "/") {
			var err error
			if p, err = netip.ParsePrefix(item); err != nil {
				return nil, fmt.Errorf("%q is not a CIDR prefix such as 10.0.0.0/8 or 2001:db8::/32", item)
			}
		} else {
			a, err := netip.ParseAddr(item)
			if err != nil {
				return nil, fmt.Errorf("%q is not an IP address or a CIDR prefix", item)
			}
			if a.Zone() != "" {
				return nil, fmt.Errorf("%q: zoned addresses are not supported", item)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		if !p.IsValid() {
			return nil, fmt.Errorf("%q is not a valid prefix", item)
		}
		p = unmapPrefix(p).Masked()
		minBits := minBits6
		if p.Addr().Is4() {
			minBits = minBits4
		}
		if p.Bits() < minBits {
			return nil, fmt.Errorf("%q is wider than /%d: any client in it could forge X-Forwarded-For; list the proxies' own addresses", item, minBits)
		}
		trusted = append(trusted, p)
	}
	return trusted, nil
}

// unmapPrefix turns an IPv4-mapped IPv6 prefix (::ffff:10.0.0.0/104) into
// the IPv4 prefix it means, since peer addresses are unmapped before they
// are matched.
func unmapPrefix(p netip.Prefix) netip.Prefix {
	if a := p.Addr(); a.Is4In6() && p.Bits() >= 96 {
		return netip.PrefixFrom(a.Unmap(), p.Bits()-96)
	}
	return p
}

// Trusted returns the trusted prefixes as text, for the startup log. Empty
// for a nil Resolver or one that trusts nobody.
func (r *Resolver) Trusted() []string {
	if r == nil || len(r.trusted) == 0 {
		return nil
	}
	out := make([]string, len(r.trusted))
	for i, p := range r.trusted {
		out[i] = p.String()
	}
	return out
}

// PeerTrusted reports whether the TCP peer ("ip:port") is a trusted proxy,
// so headers only a proxy may set (X-Request-ID) can be believed. A nil
// Resolver trusts nobody. It never logs.
func (r *Resolver) PeerTrusted(remoteAddr string) bool {
	peer, ok := parseAddr(remoteAddr)
	return ok && r.isTrusted(peer)
}

func (r *Resolver) isTrusted(a netip.Addr) bool {
	if r == nil {
		return false
	}
	for _, p := range r.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ClientIP returns the client address of r: an IP address without port
// ("203.0.113.5", "2001:db8::1"). When the TCP peer cannot be parsed (never
// the case for a TCP listener) r.RemoteAddr is returned as it is, so such
// peers still share one bucket in every limiter.
func (r *Resolver) ClientIP(req *http.Request) string {
	return r.Resolve(req.RemoteAddr, req.Header.Values(HeaderXFF))
}

// Resolve is ClientIP on its parts: the TCP peer ("ip:port") and every
// X-Forwarded-For header line, in the order received.
//
// The walk goes from the right-most entry to the left, starting at the
// peer. While the current address is a trusted proxy, the next entry to its
// left is the address that proxy saw. The first address that is not a
// trusted proxy is the client. A malformed or empty entry ends the walk at
// the last good address (possibly the peer itself): the safe answer is one
// that only a trusted proxy could have produced. Never panics.
func (r *Resolver) Resolve(remoteAddr string, xff []string) string {
	peer, ok := parseAddr(remoteAddr)
	if !ok {
		return remoteAddr
	}
	if len(xff) == 0 {
		return peer.String()
	}
	if !r.isTrusted(peer) {
		r.warnUntrusted(peer)
		return peer.String()
	}
	current := peer
	hops := 0
	// Header lines are one list: the last line holds the right-most
	// entries.
	for line := len(xff) - 1; line >= 0; line-- {
		rest := xff[line]
		for {
			var item string
			if i := strings.LastIndexByte(rest, ','); i >= 0 {
				item, rest = rest[i+1:], rest[:i]
			} else {
				item, rest = rest, ""
			}
			hops++
			if hops > maxHops {
				return current.String()
			}
			next, ok := parseAddr(strings.TrimSpace(item))
			if !ok {
				return current.String()
			}
			current = next
			if !r.isTrusted(current) {
				return current.String()
			}
			if rest == "" {
				break
			}
		}
	}
	// Every entry was a trusted proxy (e.g. a health check from inside the
	// proxy network): the left-most one is as far as the chain goes.
	return current.String()
}

// parseAddr reads "ip", "ip:port", "[ipv6]" or "[ipv6]:port" and returns
// the address without zone, IPv4-mapped addresses unmapped.
func parseAddr(s string) (netip.Addr, bool) {
	if s == "" {
		return netip.Addr{}, false
	}
	if a, err := netip.ParseAddr(s); err == nil {
		return a.Unmap().WithZone(""), true
	}
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap().WithZone(""), true
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		if a, err := netip.ParseAddr(s[1 : len(s)-1]); err == nil && a.Is6() {
			return a.Unmap().WithZone(""), true
		}
	}
	return netip.Addr{}, false
}

// warnUntrusted logs that a peer sent X-Forwarded-For without being a
// trusted proxy: at most once per address block (an IPv6 host rotating its
// source address within its /48 is one block) per warnEvery, and at most
// warnBurst per warnWindow in all. A client writing the header itself is
// harmless (it is ignored); a real proxy missing from TRUSTED_PROXIES is the
// case this is for, and it shows up in the first warnings.
func (r *Resolver) warnUntrusted(peer netip.Addr) {
	if r == nil || r.logger == nil {
		return
	}
	now := r.now()
	if _, ok := r.warned.Allow(Block(peer.String()), now); !ok {
		return
	}
	if _, ok := r.global.Allow("", now); !ok {
		r.held.Add(1)
		return
	}
	r.logger.Warn("X-Forwarded-For ignored: the peer is not in TRUSTED_PROXIES. If this peer is your reverse proxy, "+
		"every client behind it is counted as this one address by every per-address limit; add the address the proxy "+
		"connects from (behind Docker: the bridge gateway, not 127.0.0.1). Logged once per address block per hour, "+
		"at most 10 a minute",
		"peer", peer.String(), "trusted_proxies", r.Trusted(), "held_back_since_last", r.held.Swap(0))
}

// Block reduces an address ("ip" or "ip:port") to the unit every
// per-address limit counts by: the IPv4 address, or the /48 prefix of an
// IPv6 address (one subscriber can hold a whole /48, so a smaller unit
// would let one host spread over many keys). Anything else is returned as
// it is, so unparseable peers share one key instead of escaping a limit.
func Block(addr string) string {
	var ip netip.Addr
	if ap, err := netip.ParseAddrPort(addr); err == nil {
		ip = ap.Addr()
	} else if a, err := netip.ParseAddr(addr); err == nil {
		ip = a
	} else {
		return addr
	}
	ip = ip.Unmap().WithZone("")
	if ip.Is4() {
		return ip.String()
	}
	if p, err := ip.Prefix(48); err == nil {
		return p.String()
	}
	return ip.String()
}
