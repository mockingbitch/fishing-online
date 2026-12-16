package wsapi

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/ufj/server/internal/auth"
	"github.com/ufj/server/internal/clientip"
	"github.com/ufj/server/internal/uuid"
)

// tryHandshake dials with header and returns the socket (nil on refusal)
// and the HTTP status (101 on success).
func (s *testServer) tryHandshake(header http.Header) (*websocket.Conn, *http.Response) {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	ws, resp, err := websocket.Dial(ctx, s.wsURL, &websocket.DialOptions{HTTPHeader: header})
	if err == nil {
		s.t.Cleanup(func() { _ = ws.CloseNow() })
		return ws, resp
	}
	if resp == nil {
		s.t.Fatalf("dial failed without an HTTP response: %v", err)
	}
	return nil, resp
}

// waitOpen waits until the handler counts n open sockets: a release runs
// after the client's close, asynchronously.
func (s *testServer) waitOpen(n int) {
	s.t.Helper()
	deadline := time.Now().Add(waitFor)
	for {
		s.handler.mu.Lock()
		open := s.handler.open
		s.handler.mu.Unlock()
		if open == n {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("%d sockets open, want %d", open, n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestConnectionsPerAccount: an account holds at most MaxConnsPerAccount
// sockets, joined or not; the next handshake is refused with 429 before
// the upgrade, and a closed socket gives its place back (security review
// S2). Other accounts from the same address are not affected.
func TestConnectionsPerAccount(t *testing.T) {
	s := newTestServer(t, nil, nil)
	if got := s.handler.cfg.MaxConnsPerAccount; got != 2 {
		t.Fatalf("default MaxConnsPerAccount = %d, want 2", got)
	}
	_, token := s.newAccount("Tester")
	first := s.dialToken(token)
	first.join() // a joined socket counts
	s.dialToken(token)
	ws, resp := s.tryHandshake(cookieHeader(token))
	if ws != nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("third socket of one account: %v, want 429", resp.Status)
	}
	// Another account from the same address still gets in.
	s.dial()

	_ = first.ws.Close(websocket.StatusNormalClosure, "")
	s.waitOpen(2)
	if ws, resp := s.tryHandshake(cookieHeader(token)); ws == nil {
		t.Fatalf("after one socket closed: %v, want 101", resp.Status)
	}
	if n := s.handler.perAccountLen(); n != 2 {
		t.Fatalf("%d accounts counted, want 2", n)
	}
}

func (h *Handler) perAccountLen() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.perAccount)
}

// TestPerAccountCountIsReleased: every socket of an account, refused or
// not, gives its count back; no entry is left behind.
func TestPerAccountCountIsReleased(t *testing.T) {
	s := newTestServer(t, nil, nil)
	_, token := s.newAccount("Tester")
	a, b := s.dialToken(token), s.dialToken(token)
	_ = a.ws.Close(websocket.StatusNormalClosure, "")
	_ = b.ws.Close(websocket.StatusNormalClosure, "")
	s.waitOpen(0)
	if n := s.handler.perAccountLen(); n != 0 {
		t.Fatalf("%d accounts still counted after every socket closed", n)
	}
}

// TestHandshakeRatePerAccount: the account's handshake bucket refuses with
// 429 and Retry-After once its burst is spent, whatever the address; other
// accounts are not affected (security review S2, S5).
func TestHandshakeRatePerAccount(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.HandshakeAccountRate, c.HandshakeAccountBurst = 0.01, 3
	})
	_, token := s.newAccount("Tester")
	for i := range 3 {
		ws, resp := s.tryHandshake(cookieHeader(token))
		if ws == nil {
			t.Fatalf("handshake %d within the burst: %v", i+1, resp.Status)
		}
		_ = ws.Close(websocket.StatusNormalClosure, "")
		s.waitOpen(0)
	}
	ws, resp := s.tryHandshake(cookieHeader(token))
	if ws != nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("handshake over the burst: %v, want 429", resp.Status)
	}
	if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err != nil || secs < 1 {
		t.Fatalf("Retry-After = %q, want whole seconds >= 1", resp.Header.Get("Retry-After"))
	}
	s.dial() // another account
}

// TestHandshakeRatePerAddress: the address's handshake bucket counts every
// handshake from it with a valid cookie signature, of any account. A bad
// cookie is refused without spending a token.
func TestHandshakeRatePerAddress(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.HandshakeIPRate, c.HandshakeIPBurst = 0.01, 3
	})
	for range 10 {
		if _, resp := s.tryHandshake(cookieHeader("forged")); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("forged cookie: %v, want 401", resp.Status)
		}
	}
	s.dial()
	s.dial()
	s.dial()
	ws, resp := s.tryHandshake(s.authHeader())
	if ws != nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("fourth handshake from one address: %v, want 429", resp.Status)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
}

// TestRevokedCookieDoesNotSpendLiveSession (review round 2026-12-16,
// MAJOR 3): whoever holds a logged-out cookie of an account cannot use up
// the handshake allowance of the owner's current session. A cookie the
// process knows is revoked is refused before any bucket or database; one
// it does not know about (as after a restart) spends only the bucket of
// its own epoch, so its database lookups stay bounded.
func TestRevokedCookieDoesNotSpendLiveSession(t *testing.T) {
	const burst = 3
	s := newTestServer(t, nil, func(c *Config) {
		c.HandshakeAccountRate, c.HandshakeAccountBurst = 0.01, burst
		// Attacker and owner share the address here (127.0.0.1): the flood
		// must not empty the address's bucket either. 100 refused
		// handshakes below; the address needs only 2 + burst tokens.
		c.HandshakeIPRate, c.HandshakeIPBurst = 0.01, burst+4
	})
	ctx := context.Background()

	// Known to the process: logged out through the service.
	u, old := s.newAccount("Owner")
	if err := s.accounts.Logout(ctx, old); err != nil {
		t.Fatal(err)
	}
	u.Epoch++
	live := s.accounts.SessionToken(u)
	lookups := s.mem.Calls["UserByID"]
	for range 50 {
		if ws, resp := s.tryHandshake(cookieHeader(old)); ws != nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("logged-out cookie: %v, want 401", resp.Status)
		}
	}
	if n := s.mem.Calls["UserByID"] - lookups; n != 0 {
		t.Fatalf("a cookie known to be revoked reached the database %d times", n)
	}
	if ws, resp := s.tryHandshake(cookieHeader(live)); ws == nil {
		t.Fatalf("owner's live cookie after the flood: %v, want 101", resp.Status)
	}

	// Not known to the process (as after a restart): the epoch moved in
	// the database only, five times. The first stale handshake costs one
	// lookup, which teaches the handler the account's epoch; every other
	// stale cookie of the account is then refused in memory.
	v, _ := s.newAccount("Owner2")
	var stale []string
	for range 5 {
		stale = append(stale, s.accounts.SessionToken(v))
		if _, ok, err := s.mem.BumpEpoch(ctx, v.ID, v.Epoch); err != nil || !ok {
			t.Fatalf("bump: %v %v", ok, err)
		}
		v.Epoch++
	}
	fresh := s.accounts.SessionToken(v)
	lookups = s.mem.Calls["UserByID"]
	for _, cookie := range stale {
		for range 10 {
			if ws, resp := s.tryHandshake(cookieHeader(cookie)); ws != nil || resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("stale cookie: %v, want 401", resp.Status)
			}
		}
	}
	if n := s.mem.Calls["UserByID"] - lookups; n != 1 {
		t.Fatalf("5 stale epochs x 10 handshakes: %d database lookups, want 1", n)
	}
	if got := s.handler.MinEpoch(v.ID); got != v.Epoch {
		t.Fatalf("handler's minimum epoch %d, want the account's %d", got, v.Epoch)
	}
	if ws, resp := s.tryHandshake(cookieHeader(fresh)); ws == nil {
		t.Fatalf("owner's fresh cookie after the flood: %v, want 101", resp.Status)
	}
}

// slowStale delays the account lookup of one epoch, as a slow database
// would for a stale cookie.
type slowStale struct {
	Accounts
	epoch int32
	delay time.Duration
}

func (a slowStale) LoadUser(ctx context.Context, id uuid.UUID, epoch int32) (auth.User, error) {
	if epoch == a.epoch {
		time.Sleep(a.delay)
	}
	return a.Accounts.LoadUser(ctx, id, epoch)
}

// TestStaleLookupsDoNotTakeOwnersSockets: the account's sockets are counted
// once the database has confirmed the cookie's epoch, so stale-cookie
// handshakes whose lookups are still running do not take the owner's place
// (review round 3, 2026-12-16).
func TestStaleLookupsDoNotTakeOwnersSockets(t *testing.T) {
	const staleEpoch = 0
	s := newTestServer(t, nil, func(c *Config) {
		c.Accounts = slowStale{Accounts: c.Accounts, epoch: staleEpoch, delay: 500 * time.Millisecond}
	})
	u, stale := s.newAccount("Owner")
	if _, ok, err := s.mem.BumpEpoch(context.Background(), u.ID, u.Epoch); err != nil || !ok {
		t.Fatalf("bump: %v %v", ok, err)
	}
	u.Epoch++
	fresh := s.accounts.SessionToken(u)

	done := make(chan int, 2)
	for range 2 {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), waitFor)
			defer cancel()
			ws, resp, _ := websocket.Dial(ctx, s.wsURL, &websocket.DialOptions{HTTPHeader: cookieHeader(stale)})
			if ws != nil {
				_ = ws.CloseNow()
				done <- http.StatusSwitchingProtocols
				return
			}
			if resp == nil {
				done <- 0
				return
			}
			done <- resp.StatusCode
		}()
	}
	// Wait until both stale lookups hold their slots.
	deadline := time.Now().Add(waitFor)
	for {
		s.handler.mu.Lock()
		open := s.handler.open
		s.handler.mu.Unlock()
		if open == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the stale handshakes did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if ws, resp := s.tryHandshake(cookieHeader(fresh)); ws == nil {
		t.Fatalf("owner's fresh cookie while 2 stale lookups run: %v, want 101", resp.Status)
	}
	if ws, resp := s.tryHandshake(cookieHeader(fresh)); ws == nil {
		t.Fatalf("owner's second socket: %v, want 101", resp.Status)
	}
	for range 2 {
		if code := <-done; code != http.StatusUnauthorized {
			t.Fatalf("stale handshake: %d, want 401", code)
		}
	}
}

// TestTrustedProxyKeysOnForwardedAddress: behind a trusted proxy (here the
// loopback peer of the test server) the per-address limits count the
// address the proxy forwarded: two clients behind the same proxy do not
// share an allowance, one client cannot exceed its own (security review S1).
func TestTrustedProxyKeysOnForwardedAddress(t *testing.T) {
	proxies, err := clientip.Parse("127.0.0.0/8,::1")
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t, nil, func(c *Config) {
		c.ClientIP = proxies
		c.MaxConnsPerIP = 1
		c.MaxUnjoinedPerIP = 1
	})
	from := func(xff string) http.Header {
		h := s.authHeader()
		h.Set("X-Forwarded-For", xff)
		return h
	}
	if ws, resp := s.tryHandshake(from("198.51.100.7")); ws == nil {
		t.Fatalf("first client behind the proxy: %v", resp.Status)
	}
	// The client wrote its own X-Forwarded-For; the proxy appended the
	// address it saw. The forged left part is never used.
	if ws, resp := s.tryHandshake(from("203.0.113.99, 198.51.100.7")); ws != nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("same client with a forged entry on the left: %v, want 429", resp.Status)
	}
	if ws, resp := s.tryHandshake(from("198.51.100.8")); ws == nil {
		t.Fatalf("another client behind the same proxy: %v, want 101", resp.Status)
	}
	// IPv6 clients count per /48.
	if ws, resp := s.tryHandshake(from("2001:db8:7:1::1")); ws == nil {
		t.Fatalf("IPv6 client: %v", resp.Status)
	}
	if ws, resp := s.tryHandshake(from("2001:db8:7:2::1")); ws != nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("another /64 of the same /48: %v, want 429", resp.Status)
	}
}
