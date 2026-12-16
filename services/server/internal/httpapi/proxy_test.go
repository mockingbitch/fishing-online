package httpapi

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ufj/server/internal/auth"
	"github.com/ufj/server/internal/auth/authtest"
	"github.com/ufj/server/internal/clientip"
	"github.com/ufj/server/internal/origin"
	"github.com/ufj/server/internal/uuid"
)

// newProxyRig is newAuthRig behind the given TRUSTED_PROXIES list (empty:
// no proxy trusted). The address bucket is out of the way, as in
// newAuthRig, so the tests see the login and registration rules.
func newProxyRig(t *testing.T, trusted string, tune func(*auth.Config)) *authRig {
	t.Helper()
	return newProxyRigOn(t, authtest.NewMemStore(), trusted, tune)
}

// newProxyRigOn is newProxyRig over an existing store: a second rig on the
// same store is the same database after a server restart.
func newProxyRigOn(t *testing.T, mem *authtest.MemStore, trusted string, tune func(*auth.Config)) *authRig {
	t.Helper()
	res, err := clientip.Parse(trusted)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := auth.DefaultConfig([]byte("httpapi-test-key-0123456789abcdef-0123"))
	cfg.Limits.IPRate, cfg.Limits.IPBurst = 1e6, 1e6
	if tune != nil {
		tune(&cfg)
	}
	svc, err := auth.NewService(mem, cfg, logger)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(logger, &fakePinger{}, testInfo, nil, &Accounts{
		Service: svc, Catches: mem, CookieSecure: true, Origins: origin.New([]string{"http://localhost:5173"}), ClientIP: res,
	}, nil)
	return &authRig{t: t, h: h, svc: svc, mem: mem}
}

func withRemote(addr string) reqOpt { return func(r *http.Request) { r.RemoteAddr = addr } }

// via is a request through the proxy at proxyAddr for a client whose
// X-Forwarded-For the proxy wrote as xff.
func via(proxyAddr, xff string) []reqOpt {
	return []reqOpt{withRemote(proxyAddr), withHeader("X-Forwarded-For", xff)}
}

const (
	victimLogin = `{"username":"alice","password":"correct horse battery"}`
	wrongLogin  = `{"username":"alice","password":"wrong password here"}`
)

// TestVictimNotLockedOutBehindProxy is the BLOCKER of the security review
// (S1): five wrong passwords for alice from one client behind the proxy
// lock that client out of alice (L1), not the real alice behind the same
// proxy. Without TRUSTED_PROXIES the old behaviour is kept: everyone
// behind the proxy is one address, and the victim is locked out.
func TestVictimNotLockedOutBehindProxy(t *testing.T) {
	const proxy = "10.0.0.2:51000"
	for _, tc := range []struct {
		trusted      string
		victimStatus int
	}{
		{"10.0.0.0/8", http.StatusOK},
		{"", http.StatusTooManyRequests},
	} {
		t.Run("trusted="+tc.trusted, func(t *testing.T) {
			g := newProxyRig(t, tc.trusted, nil)
			if rec := g.call(http.MethodPost, "/api/v1/auth/register", regBody, via(proxy, "203.0.113.5")...); rec.Code != http.StatusCreated {
				t.Fatalf("register: %d %s", rec.Code, rec.Body)
			}
			for i := range 5 {
				if rec := g.call(http.MethodPost, "/api/v1/auth/login", wrongLogin, via(proxy, "198.51.100.66")...); rec.Code != http.StatusUnauthorized {
					t.Fatalf("attacker attempt %d: %d", i+1, rec.Code)
				}
			}
			if rec := g.call(http.MethodPost, "/api/v1/auth/login", wrongLogin, via(proxy, "198.51.100.66")...); rec.Code != http.StatusTooManyRequests {
				t.Fatalf("attacker attempt 6: %d, want 429", rec.Code)
			}
			if rec := g.call(http.MethodPost, "/api/v1/auth/login", victimLogin, via(proxy, "203.0.113.5")...); rec.Code != tc.victimStatus {
				t.Fatalf("victim login: %d %s, want %d", rec.Code, rec.Body, tc.victimStatus)
			}
		})
	}
}

// TestSpoofedForwardedForIsIgnored: a peer that is not a trusted proxy
// cannot pick its address with X-Forwarded-For, even when proxies are
// configured: a fresh forged address per attempt still counts as one.
func TestSpoofedForwardedForIsIgnored(t *testing.T) {
	g := newProxyRig(t, "10.0.0.0/8", nil)
	g.register()
	for i := range 5 {
		rec := g.call(http.MethodPost, "/api/v1/auth/login", wrongLogin, via("192.0.2.50:4000", fmt.Sprintf("198.51.100.%d", i+1))...)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i+1, rec.Code)
		}
	}
	rec := g.call(http.MethodPost, "/api/v1/auth/login", wrongLogin, via("192.0.2.50:4000", "198.51.100.99")...)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("attempt 6 with yet another forged address: %d, want 429", rec.Code)
	}
}

// TestRegistrationLimitPerForwardedClient: the five registrations per hour
// are per client behind the proxy, not for the whole server. A chain of two
// trusted proxies (CDN, then nginx) and IPv6 clients (per /48) included.
func TestRegistrationLimitPerForwardedClient(t *testing.T) {
	g := newProxyRig(t, "10.0.0.0/8,2001:db8:ffff::/48", nil)
	n := 0
	register := func(opts ...reqOpt) int {
		n++
		body := fmt.Sprintf(`{"username":"user%d","password":"correct horse battery","displayName":"P%d"}`, n, n)
		return g.call(http.MethodPost, "/api/v1/auth/register", body, opts...).Code
	}
	for i := range 5 {
		if code := register(via("10.0.0.2:1", "198.51.100.7")...); code != http.StatusCreated {
			t.Fatalf("registration %d: %d", i+1, code)
		}
	}
	if code := register(via("10.0.0.2:1", "198.51.100.7")...); code != http.StatusTooManyRequests {
		t.Fatalf("registration 6 of one client: %d, want 429", code)
	}
	// Another client through a CDN hop (trusted) and then nginx.
	if code := register(via("10.0.0.2:1", "198.51.100.8, 2001:db8:ffff::10")...); code != http.StatusCreated {
		t.Fatalf("another client through two proxies: %d", code)
	}
	// IPv6 clients: five from one /48, the sixth from another /64 of it is
	// refused; another /48 is not.
	for i := range 5 {
		if code := register(via("10.0.0.2:1", fmt.Sprintf("2001:db8:1:%x::1", i))...); code != http.StatusCreated {
			t.Fatalf("IPv6 registration %d: %d", i+1, code)
		}
	}
	if code := register(via("10.0.0.2:1", "2001:db8:1:ff::1")...); code != http.StatusTooManyRequests {
		t.Fatalf("sixth from the same /48: %d, want 429", code)
	}
	if code := register(via("[2001:db8:ffff::2]:443", "2001:db8:2::1")...); code != http.StatusCreated {
		t.Fatalf("another /48 through an IPv6 proxy: %d", code)
	}
}

// TestCookieEndpointsArePerAccountLimited: /auth/me, /me/catches and
// /me/journal share one bucket per account in front of the database
// (security review S5). Refused requests cost no query; another account
// is not affected; a bad cookie is a 401, never a 429; logout still works.
func TestCookieEndpointsArePerAccountLimited(t *testing.T) {
	stopped := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	g := newProxyRig(t, "", func(c *auth.Config) {
		c.Now = func() time.Time { return stopped }
		c.Limits.AccountRate, c.Limits.AccountBurst = 1, 3
	})
	token := g.register()
	other, _ := g.mem.CreateUser(t.Context(), "bob", "Bob", "$argon2id$unused")
	otherToken := g.svc.SessionToken(other)

	for i, path := range []string{"/api/v1/auth/me", "/api/v1/me/catches", "/api/v1/auth/me"} {
		if rec := g.call(http.MethodGet, path, "", withCookie(token)); rec.Code != http.StatusOK {
			t.Fatalf("request %d (%s) within the burst: %d", i+1, path, rec.Code)
		}
	}
	lookups := g.mem.Calls["UserByID"]
	for _, path := range []string{"/api/v1/auth/me", "/api/v1/me/catches", "/api/v1/me/journal"} {
		rec := g.call(http.MethodGet, path, "", withCookie(token))
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
			t.Fatalf("%s over the burst: %d Retry-After %q", path, rec.Code, rec.Header().Get("Retry-After"))
		}
	}
	if g.mem.Calls["UserByID"] != lookups {
		t.Fatal("a rate-limited request reached the database")
	}
	if rec := g.call(http.MethodGet, "/api/v1/auth/me", "", withCookie(otherToken)); rec.Code != http.StatusOK {
		t.Fatalf("another account: %d", rec.Code)
	}
	if rec := g.call(http.MethodGet, "/api/v1/auth/me", "", withCookie(strings.Repeat("x", 40))); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad cookie: %d, want 401", rec.Code)
	}
	if rec := g.call(http.MethodPost, "/api/v1/auth/logout", "", withCookie(token)); rec.Code != http.StatusNoContent {
		t.Fatalf("logout with the account's bucket empty: %d", rec.Code)
	}
	stopped = stopped.Add(time.Second)
	if rec := g.call(http.MethodGet, "/api/v1/auth/me", "", withCookie(token)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("/me after logout and a refill: %d, want 401", rec.Code)
	}
}

// minEpochs is the WebSocket handler's side of auth.Revoker in these tests:
// it only remembers the lowest epoch still admitted.
type minEpochs struct {
	mu  sync.Mutex
	min map[uuid.UUID]int32
}

func (m *minEpochs) Revoke(id uuid.UUID, epoch int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if epoch > m.min[id] {
		m.min[id] = epoch
	}
}

func (m *minEpochs) RaiseMinEpoch(id uuid.UUID, epoch int32) { m.Revoke(id, epoch) }

func (m *minEpochs) MinEpoch(id uuid.UUID) int32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.min[id]
}

// TestRevokedCookieCannotSpendLiveSession (review round 2026-12-16, MAJOR 2
// and 3): an old, logged-out cookie keeps a valid signature for 30 days.
// Flooding /me, /me/journal and /auth/logout with it neither locks the
// owner's live cookie out nor reaches the database without bound.
func TestRevokedCookieCannotSpendLiveSession(t *testing.T) {
	const burst = 3
	for _, known := range []bool{true, false} {
		t.Run(fmt.Sprintf("revocation known to the process=%v", known), func(t *testing.T) {
			stopped := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
			g := newProxyRig(t, "", func(c *auth.Config) {
				c.Now = func() time.Time { return stopped }
				c.Limits.AccountRate, c.Limits.AccountBurst = 0.01, burst
			})
			// The process always has a revoker (the WebSocket handler); in
			// the unknown case it simply has not seen the logout.
			g.svc.SetRevoker(&minEpochs{min: map[uuid.UUID]int32{}})
			old := g.register()
			if known {
				if rec := g.call(http.MethodPost, "/api/v1/auth/logout", "", withCookie(old)); rec.Code != http.StatusNoContent {
					t.Fatalf("logout: %d", rec.Code)
				}
			} else {
				// As after a restart: the epoch moved in the database only.
				id, epoch, err := g.svc.Verify(old, stopped)
				if err != nil {
					t.Fatal(err)
				}
				if _, ok, err := g.mem.BumpEpoch(t.Context(), id, epoch); err != nil || !ok {
					t.Fatalf("bump: %v %v", ok, err)
				}
			}
			login := g.call(http.MethodPost, "/api/v1/auth/login", victimLogin)
			if login.Code != http.StatusOK {
				t.Fatalf("login: %d", login.Code)
			}
			live := sessionOf(t, login).Value

			lookups := g.mem.Calls["UserByID"]
			for _, path := range []string{"/api/v1/auth/me", "/api/v1/me/journal", "/api/v1/me/catches"} {
				for range 40 {
					rec := g.call(http.MethodGet, path, "", withCookie(old))
					if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusTooManyRequests {
						t.Fatalf("old cookie on %s: %d", path, rec.Code)
					}
				}
			}
			for range 40 {
				rec := g.call(http.MethodPost, "/api/v1/auth/logout", "", withCookie(old))
				if rec.Code != http.StatusUnauthorized && rec.Code != http.StatusTooManyRequests {
					t.Fatalf("old cookie on logout: %d", rec.Code)
				}
				if !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
					t.Fatal("a refused logout did not clear the cookie")
				}
			}
			want := 0
			if !known {
				want = 1 // the first lookup teaches the process the account's epoch
			}
			if n := g.mem.Calls["UserByID"] - lookups; n != want {
				t.Fatalf("160 requests with the old cookie made %d account lookups, want %d", n, want)
			}
			// (No journal in this rig: /me/journal would answer 503.)
			for _, path := range []string{"/api/v1/auth/me", "/api/v1/me/catches"} {
				if rec := g.call(http.MethodGet, path, "", withCookie(live)); rec.Code != http.StatusOK {
					t.Fatalf("live cookie on %s after the flood: %d, want 200", path, rec.Code)
				}
			}
			if rec := g.call(http.MethodPost, "/api/v1/auth/logout", "", withCookie(live)); rec.Code != http.StatusNoContent {
				t.Fatalf("live logout after the flood: %d, want 204", rec.Code)
			}
		})
	}
}

// TestManyStaleEpochsAfterRestartCostOneLookup (review round 3,
// 2026-12-16): one account, 20 cookies harvested by logging in and out,
// then the server restarts (a new service on the same database, nothing
// revoked in memory). Flooding every old cookie at the same instant costs
// one account lookup in all, not a bucket's worth per cookie; the live
// session keeps working.
func TestManyStaleEpochsAfterRestartCostOneLookup(t *testing.T) {
	mem := authtest.NewMemStore()
	stopped := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	clock := func(c *auth.Config) { c.Now = func() time.Time { return stopped } }
	before := newProxyRigOn(t, mem, "", clock)
	before.svc.SetRevoker(&minEpochs{min: map[uuid.UUID]int32{}})
	cookies := []string{before.register()}
	for range 20 {
		last := cookies[len(cookies)-1]
		if rec := before.call(http.MethodPost, "/api/v1/auth/logout", "", withCookie(last)); rec.Code != http.StatusNoContent {
			t.Fatalf("logout: %d", rec.Code)
		}
		rec := before.call(http.MethodPost, "/api/v1/auth/login", victimLogin)
		if rec.Code != http.StatusOK {
			t.Fatalf("login: %d", rec.Code)
		}
		cookies = append(cookies, sessionOf(t, rec).Value)
	}
	live, stale := cookies[len(cookies)-1], cookies[:len(cookies)-1]

	after := newProxyRigOn(t, mem, "", clock) // the restart
	after.svc.SetRevoker(&minEpochs{min: map[uuid.UUID]int32{}})
	lookups := mem.Calls["UserByID"]
	for _, c := range stale {
		for _, path := range []string{"/api/v1/auth/me", "/api/v1/me/catches", "/api/v1/me/journal"} {
			for range 10 {
				if rec := after.call(http.MethodGet, path, "", withCookie(c)); rec.Code != http.StatusUnauthorized {
					t.Fatalf("stale cookie on %s: %d, want 401", path, rec.Code)
				}
			}
		}
		for range 10 {
			if rec := after.call(http.MethodPost, "/api/v1/auth/logout", "", withCookie(c)); rec.Code != http.StatusUnauthorized {
				t.Fatalf("stale cookie on logout: %d, want 401", rec.Code)
			}
		}
	}
	if n := mem.Calls["UserByID"] - lookups; n != 1 {
		t.Fatalf("20 stale cookies x 40 requests after a restart: %d account lookups, want 1", n)
	}
	if rec := after.call(http.MethodGet, "/api/v1/auth/me", "", withCookie(live)); rec.Code != http.StatusOK {
		t.Fatalf("live cookie after the flood: %d, want 200", rec.Code)
	}
}
