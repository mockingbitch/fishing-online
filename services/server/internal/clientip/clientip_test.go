package clientip

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func mustParse(t *testing.T, list string) *Resolver {
	t.Helper()
	r, err := Parse(list)
	if err != nil {
		t.Fatalf("Parse(%q): %v", list, err)
	}
	return r
}

func TestParse(t *testing.T) {
	if r := mustParse(t, ""); r != nil {
		t.Fatalf("empty list: %v, want nil (trust nobody)", r)
	}
	if r := mustParse(t, " , "); r != nil {
		t.Fatalf("blank items: %v, want nil", r)
	}
	r := mustParse(t, "10.0.0.0/8, 192.0.2.7 ,2001:db8::/32,::1,172.16.5.9/12,::ffff:100.64.0.0/106")
	got := strings.Join(r.Trusted(), ",")
	want := "10.0.0.0/8,192.0.2.7/32,2001:db8::/32,::1/128,172.16.0.0/12,100.64.0.0/10"
	if got != want {
		t.Fatalf("Trusted() = %s, want %s", got, want)
	}
	for _, bad := range []string{"0.0.0.0/0", "::/0", "0.0.0.0/1,128.0.0.0/1", "10.0.0.0/7", "2000::/15", "2001::/16", "2002::/16", "2001:db8::/31", "::ffff:0.0.0.0/100", "10.0.0.0/33", "proxy.example.com", "10.0.0.1:80", "fe80::1%eth0", "10.0.0.0/8,nope", "*"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
	var none *Resolver
	if none.Trusted() != nil {
		t.Fatal("nil resolver lists prefixes")
	}
}

func TestResolve(t *testing.T) {
	r := mustParse(t, "10.0.0.0/8,2001:db8:ffff::/48")
	cases := []struct {
		name   string
		remote string
		xff    []string
		want   string
	}{
		{"no header", "10.0.0.2:5000", nil, "10.0.0.2"},
		{"untrusted peer, header ignored", "203.0.113.9:5000", []string{"198.51.100.1"}, "203.0.113.9"},
		{"trusted peer, one hop", "10.0.0.2:5000", []string{"198.51.100.1"}, "198.51.100.1"},
		{"forged left part is ignored", "10.0.0.2:5000", []string{"1.2.3.4, 198.51.100.1"}, "198.51.100.1"},
		{"two trusted hops", "10.0.0.2:5000", []string{"198.51.100.1, 10.9.9.9"}, "198.51.100.1"},
		{"hops over several header lines", "10.0.0.2:5000", []string{"1.2.3.4, 198.51.100.1", "10.1.1.1"}, "198.51.100.1"},
		{"untrusted middle hop stops the walk", "10.0.0.2:5000", []string{"198.51.100.1, 203.0.113.50, 10.1.1.1"}, "203.0.113.50"},
		{"all entries trusted: left-most", "10.0.0.2:5000", []string{"10.3.3.3, 10.1.1.1"}, "10.3.3.3"},
		{"IPv6 client behind IPv4 proxy", "10.0.0.2:5000", []string{"2001:db8:1::5"}, "2001:db8:1::5"},
		{"IPv6 proxy", "[2001:db8:ffff::2]:443", []string{"198.51.100.1"}, "198.51.100.1"},
		{"IPv6 untrusted peer", "[2001:db8:1::2]:443", []string{"198.51.100.1"}, "2001:db8:1::2"},
		{"IPv4-mapped peer", "[::ffff:10.0.0.2]:443", []string{"198.51.100.1"}, "198.51.100.1"},
		{"IPv4-mapped entry", "10.0.0.2:5000", []string{"::ffff:198.51.100.1"}, "198.51.100.1"},
		{"entry with port", "10.0.0.2:5000", []string{"198.51.100.1:4711"}, "198.51.100.1"},
		{"bracketed IPv6 entry", "10.0.0.2:5000", []string{"[2001:db8:1::5]"}, "2001:db8:1::5"},
		{"bracketed IPv6 entry with port", "10.0.0.2:5000", []string{"[2001:db8:1::5]:80"}, "2001:db8:1::5"},
		{"zone dropped", "10.0.0.2:5000", []string{"fe80::1%eth0"}, "fe80::1"},
		{"malformed right-most: the peer", "10.0.0.2:5000", []string{"198.51.100.1, garbage"}, "10.0.0.2"},
		{"unknown: the peer", "10.0.0.2:5000", []string{"unknown"}, "10.0.0.2"},
		{"empty header: the peer", "10.0.0.2:5000", []string{""}, "10.0.0.2"},
		{"trailing comma: the peer", "10.0.0.2:5000", []string{"198.51.100.1,"}, "10.0.0.2"},
		{"malformed after a trusted hop: that hop", "10.0.0.2:5000", []string{"x, 10.1.1.1"}, "10.1.1.1"},
		{"malformed left of the client: not reached", "10.0.0.2:5000", []string{"%%%, 198.51.100.1"}, "198.51.100.1"},
		{"spaces", "10.0.0.2:5000", []string{"  198.51.100.1  ,   10.1.1.1 "}, "198.51.100.1"},
		{"unparseable peer kept as is", "@pipe", []string{"198.51.100.1"}, "@pipe"},
		{"bare peer address", "10.0.0.2", []string{"198.51.100.1"}, "198.51.100.1"},
	}
	for _, tc := range cases {
		if got := r.Resolve(tc.remote, tc.xff); got != tc.want {
			t.Errorf("%s: Resolve(%q, %q) = %q, want %q", tc.name, tc.remote, tc.xff, got, tc.want)
		}
	}
}

func TestNilResolverIgnoresHeader(t *testing.T) {
	var r *Resolver
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "10.0.0.2:5000"
	req.Header.Set("X-Forwarded-For", "198.51.100.1")
	if got := r.ClientIP(req); got != "10.0.0.2" {
		t.Fatalf("nil resolver: %q, want the peer", got)
	}
}

// TestLongChainIsBounded: a header of many trusted-looking hops stops at
// maxHops and answers an address a trusted proxy wrote.
func TestLongChainIsBounded(t *testing.T) {
	r := mustParse(t, "10.0.0.0/8")
	hops := make([]string, 1000)
	for i := range hops {
		hops[i] = "10.0.0.9"
	}
	hops[0] = "198.51.100.1"
	if got := r.Resolve("10.0.0.2:1", []string{strings.Join(hops, ",")}); got != "10.0.0.9" {
		t.Fatalf("got %q, want the last trusted hop within the bound", got)
	}
}

// FuzzResolve: any header never panics, and the answer is either the peer
// or an address that parses.
func FuzzResolve(f *testing.F) {
	for _, s := range []string{"", "1.2.3.4", "1.2.3.4, 10.0.0.1", "[::1]:80,,", "unknown,%,", "::ffff:1.2.3.4"} {
		f.Add(s)
	}
	r, err := Parse("10.0.0.0/8,::1")
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, xff string) {
		got := r.Resolve("10.0.0.2:5000", []string{xff})
		if _, ok := parseAddr(got); !ok {
			t.Fatalf("Resolve returned %q, not an address", got)
		}
	})
}

// TestWarnsOnUntrustedForwardedFor: a peer that sends X-Forwarded-For
// without being trusted is logged once per address block per hour, naming the peer and the
// setting (the Docker bridge case: TRUSTED_PROXIES=127.0.0.1/32 while
// nginx reaches the container from 172.17.0.1).
func TestWarnsOnUntrustedForwardedFor(t *testing.T) {
	var logs bytes.Buffer
	prefixes, err := ParsePrefixes("127.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}
	r := New(prefixes, slog.New(slog.NewTextHandler(&logs, nil)))
	now := time.Unix(1000, 0)
	r.now = func() time.Time { return now }

	for range 50 {
		if got := r.Resolve("172.17.0.1:40000", []string{"203.0.113.5"}); got != "172.17.0.1" {
			t.Fatalf("untrusted peer: %q", got)
		}
	}
	r.Resolve("172.17.0.1:40000", nil)                   // no header: nothing to warn about
	r.Resolve("127.0.0.1:1", []string{"203.0.113.5"})    // trusted: no warning
	r.Resolve("198.51.100.3:1", []string{"203.0.113.5"}) // another peer: its own warning
	out := logs.String()
	if n := strings.Count(out, "X-Forwarded-For ignored"); n != 2 {
		t.Fatalf("%d warnings, want one per peer:\n%s", n, out)
	}
	if !strings.Contains(out, "peer=172.17.0.1") || !strings.Contains(out, "trusted_proxies=[127.0.0.1/32]") || !strings.Contains(out, "level=WARN") {
		t.Fatalf("warning does not name the peer and the setting:\n%s", out)
	}
	now = now.Add(time.Hour)
	r.Resolve("172.17.0.1:40000", []string{"203.0.113.5"})
	if n := strings.Count(logs.String(), "X-Forwarded-For ignored"); n != 3 {
		t.Fatalf("after an hour: %d warnings, want 3", n)
	}
	// Without proxies the same header still warns (nothing trusted at all).
	logs.Reset()
	New(nil, slog.New(slog.NewTextHandler(&logs, nil))).Resolve("192.0.2.1:1", []string{"203.0.113.5"})
	if !strings.Contains(logs.String(), "X-Forwarded-For ignored") {
		t.Fatalf("no warning without TRUSTED_PROXIES:\n%s", logs.String())
	}
	// Memory stays bounded whatever the number of peers.
	for i := range 5000 {
		r.Resolve(netip.AddrFrom4([4]byte{10, 9, byte(i >> 8), byte(i)}).String()+":1", []string{"203.0.113.5"})
	}
	if n := r.warned.Len(); n > warnPeers {
		t.Fatalf("%d peers remembered, max %d", n, warnPeers)
	}
}

// TestUntrustedWarningsAreBounded (review round 3): an IPv6 host rotating
// its source address within its /48 is one block, and the whole process
// logs at most warnBurst such warnings per minute, reporting how many it
// held back with the next one.
func TestUntrustedWarningsAreBounded(t *testing.T) {
	var logs bytes.Buffer
	r := New(nil, slog.New(slog.NewTextHandler(&logs, nil)))
	now := time.Unix(1000, 0)
	r.now = func() time.Time { return now }
	for i := range 5000 {
		a := netip.AddrFrom16([16]byte{0x20, 0x01, 0x0d, 0xb8, 0, 5, byte(i >> 8), byte(i), 15: 1})
		r.Resolve(netip.AddrPortFrom(a, 443).String(), []string{"203.0.113.5"})
	}
	if n := strings.Count(logs.String(), "X-Forwarded-For ignored"); n != 1 {
		t.Fatalf("one IPv6 /48 rotating addresses: %d warnings, want 1", n)
	}
	logs.Reset()
	for i := range 50 {
		r.Resolve(netip.AddrFrom4([4]byte{198, 51, 100, byte(i)}).String()+":1", []string{"203.0.113.5"})
	}
	if n := strings.Count(logs.String(), "X-Forwarded-For ignored"); n != warnBurst-1 {
		t.Fatalf("50 IPv4 peers in one instant: %d warnings, want %d (the burst less the IPv6 one)", n, warnBurst-1)
	}
	logs.Reset()
	now = now.Add(warnWindow)
	r.Resolve("192.0.2.200:1", []string{"203.0.113.5"})
	if out := logs.String(); !strings.Contains(out, "held_back_since_last=41") {
		t.Fatalf("next warning does not report the 41 held back:\n%s", out)
	}
}

func TestPeerTrusted(t *testing.T) {
	r, err := Parse("10.0.0.0/8,2001:db8::/32")
	if err != nil {
		t.Fatal(err)
	}
	for addr, want := range map[string]bool{
		"10.1.2.3:443":         true,
		"[2001:db8::1]:80":     true,
		"[::ffff:10.0.0.1]:80": true,
		"192.0.2.1:1234":       false,
		"garbage":              false,
		"":                     false,
	} {
		if got := r.PeerTrusted(addr); got != want {
			t.Errorf("PeerTrusted(%q) = %v, want %v", addr, got, want)
		}
	}
	var none *Resolver
	if none.PeerTrusted("10.1.2.3:443") {
		t.Error("nil resolver trusts a peer")
	}
}
