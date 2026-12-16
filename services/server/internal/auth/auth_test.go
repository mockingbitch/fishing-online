package auth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ufj/server/internal/auth/authtest"
	"github.com/ufj/server/internal/uuid"
)

var (
	testKey = []byte("auth-test-key-0123456789abcdef-0123456789")
	t0      = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	quiet   = slog.New(slog.NewTextHandler(io.Discard, nil))
)

// fakeHash stands in for argon2id in service tests: same shape, no cost.
func fakeHash(pw string) (string, error) { return "$argon2id$fake$" + pw, nil }
func fakeVerify(enc, pw string) (bool, error) {
	if !strings.HasPrefix(enc, "$argon2id$fake$") {
		return false, errBadHash
	}
	return enc == "$argon2id$fake$"+pw, nil
}

type revokeLog struct {
	mu    sync.Mutex
	calls []int32
	min   map[uuid.UUID]int32
}

func (r *revokeLog) Revoke(id uuid.UUID, epoch int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, epoch)
	if r.min == nil {
		r.min = map[uuid.UUID]int32{}
	}
	r.min[id] = max(r.min[id], epoch)
}

func (r *revokeLog) RaiseMinEpoch(id uuid.UUID, epoch int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.min == nil {
		r.min = map[uuid.UUID]int32{}
	}
	r.min[id] = max(r.min[id], epoch)
}

func (r *revokeLog) MinEpoch(id uuid.UUID) int32 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.min[id]
}

func newTestService(t *testing.T, tune func(*Config)) (*Service, *authtest.MemStore, *authtest.FixedClock, *revokeLog) {
	t.Helper()
	mem := authtest.NewMemStore()
	clock := authtest.NewClock(t0)
	cfg := DefaultConfig(testKey)
	cfg.Now = clock.Now
	if tune != nil {
		tune(&cfg)
	}
	s, err := NewService(mem, cfg, quiet)
	if err != nil {
		t.Fatal(err)
	}
	s.hash, s.verify = fakeHash, fakeVerify
	rev := &revokeLog{}
	s.SetRevoker(rev)
	return s, mem, clock, rev
}

const goodPassword = "correct horse battery"

func mustRegister(t *testing.T, s *Service, username string) (User, string) {
	t.Helper()
	u, token, err := s.Register(context.Background(), username, goodPassword, "Name "+username, "198.51.100.1:5000")
	if err != nil {
		t.Fatalf("register %s: %v", username, err)
	}
	return u, token
}

func isLimited(err error) bool {
	var rl *ErrRateLimited
	return errors.As(err, &rl)
}

func TestHashPasswordRoundTrip(t *testing.T) {
	enc, err := HashPassword("mật khẩu đủ dài")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("PHC string %q", enc)
	}
	if ok, err := VerifyPassword(enc, "mật khẩu đủ dài"); !ok || err != nil {
		t.Fatalf("right password: %v %v", ok, err)
	}
	if ok, err := VerifyPassword(enc, "mật khẩu đủ dàI"); ok || err != nil {
		t.Fatalf("wrong password: %v %v", ok, err)
	}
	other, _ := HashPassword("mật khẩu đủ dài")
	if other == enc {
		t.Fatal("two hashes of one password are equal: the salt is not random")
	}
	for _, bad := range []string{"", "$argon2i$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0$a2V5", "$argon2id$v=18$m=19456,t=2,p=1$c2FsdHNhbHQ$a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=19$m=1,t=2,p=1$c2FsdHNhbHQ$a2V5a2V5a2V5a2V5a2V5", "$argon2id$v=19$m=19456,t=2,p=1$!!$a2V5"} {
		if _, err := VerifyPassword(bad, "x"); err == nil {
			t.Errorf("VerifyPassword accepted %q", bad)
		}
	}
}

func TestTokens(t *testing.T) {
	random, _ := uuid.New()
	// Fixed ids too: the payload starts with the id, and an id whose first
	// byte happens to equal a tampered value must still be caught (a fixed
	// "set the first byte to 1" once left a random id unchanged, 1 in 256).
	var low, high uuid.UUID
	low[0], high[0] = 0x01, 0xfe
	for _, id := range []uuid.UUID{random, low, high} {
		tok := signToken(testKey, id, 7, t0.Add(time.Hour))
		gotID, epoch, err := parseToken(testKey, tok, t0)
		if err != nil || gotID != id || epoch != 7 {
			t.Fatalf("parse = %v %d %v", gotID, epoch, err)
		}
		parts := strings.Split(tok, ".")
		flipped := mustDecode(t, parts[1])
		flipped[0] ^= 0xff // always a different byte
		tampered := []string{
			"",
			"v2." + parts[1] + "." + parts[2],
			parts[0] + "." + parts[1] + "A." + parts[2],
			parts[0] + "." + parts[1],
			parts[0] + "." + b64url.EncodeToString(flipped) + "." + parts[2],
			tok + ".x",
			strings.Repeat("v", 300),
		}
		for _, bad := range tampered {
			if bad == tok {
				t.Fatalf("test bug: a tampered token equals the original %q", tok)
			}
			if _, _, err := parseToken(testKey, bad, t0); err == nil {
				t.Errorf("accepted %q", bad)
			}
		}
		if _, _, err := parseToken([]byte("another-key-0123456789abcdef-0123456789"), tok, t0); err == nil {
			t.Error("accepted a token signed with another key")
		}
		if _, _, err := parseToken(testKey, tok, t0.Add(time.Hour)); err == nil {
			t.Error("accepted an expired token")
		}
	}
}

func mustDecode(t *testing.T, s string) []byte {
	t.Helper()
	b, err := b64url.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestUsernameAndPasswordRules(t *testing.T) {
	for in, want := range map[string]string{"  Alice ": "alice", "BOB_99": "bob_99", "abc": "abc"} {
		if got, ok := NormalizeUsername(in); !ok || got != want {
			t.Errorf("NormalizeUsername(%q) = %q, %v", in, got, ok)
		}
	}
	for _, bad := range []string{"ab", "9lives", "_x_", "a-b-c", "ábc", strings.Repeat("a", 21), "a b c", ""} {
		if _, ok := NormalizeUsername(bad); ok {
			t.Errorf("NormalizeUsername(%q) accepted", bad)
		}
	}
	for _, bad := range []string{"short", strings.Repeat("x", 129), strings.Repeat("ế", 129), "abc\xffdefghij", strings.Repeat("😀", 129)} {
		if _, ok := normalizePassword(bad); ok {
			t.Errorf("password of %d bytes accepted", len(bad))
		}
	}
	if _, ok := normalizePassword(strings.Repeat("😀", 128)); !ok {
		t.Error("128 code points in exactly 512 bytes refused")
	}
	s, _, _, _ := newTestService(t, nil)
	ctx := context.Background()
	if _, _, err := s.Register(ctx, "alicealice", "AliceAlice", "Alice", "1.2.3.4:1"); !errors.Is(err, ErrInvalidPassword) {
		t.Errorf("password equal to the username (case-insensitive): %v", err)
	}
	if _, _, err := s.Register(ctx, "alice", goodPassword, "​", "1.2.3.4:1"); !errors.Is(err, ErrInvalidDisplayName) {
		t.Errorf("invisible display name: %v", err)
	}
	if _, _, err := s.Register(ctx, "1x", goodPassword, "A", "1.2.3.4:1"); !errors.Is(err, ErrInvalidUsername) {
		t.Errorf("bad username: %v", err)
	}
}

func TestRegisterLoginAuthenticate(t *testing.T) {
	s, mem, clock, _ := newTestService(t, nil)
	ctx := context.Background()
	u, token := mustRegister(t, s, "Alice")
	if _, _, err := s.Register(ctx, "alice", goodPassword, "Other", "198.51.100.2:1"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("second alice: %v", err)
	}
	got, err := s.Authenticate(ctx, token)
	if err != nil || got.ID != u.ID || got.DisplayName != "Name Alice" {
		t.Fatalf("Authenticate = %+v, %v", got, err)
	}
	lu, ltoken, err := s.Login(ctx, " ALICE ", goodPassword, "198.51.100.3:9")
	if err != nil || lu.ID != u.ID || ltoken == "" {
		t.Fatalf("login: %+v %v", lu, err)
	}
	// Wrong password and unknown name are the same error.
	_, _, e1 := s.Login(ctx, "alice", "wrong password!", "198.51.100.3:9")
	_, _, e2 := s.Login(ctx, "nobody", goodPassword, "198.51.100.3:9")
	if !errors.Is(e1, ErrInvalidCredentials) || !errors.Is(e2, ErrInvalidCredentials) {
		t.Fatalf("wrong password %v, unknown name %v", e1, e2)
	}
	// Expired after 30 days.
	clock.Advance(TokenTTL)
	if _, err := s.Authenticate(ctx, token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("30-day-old token: %v", err)
	}
	// Database down: 503, not 401.
	clock.Advance(-TokenTTL)
	mem.SetErr(errors.New("connection refused"))
	if _, err := s.Authenticate(ctx, token); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Authenticate with the database down: %v", err)
	}
	if _, _, err := s.Login(ctx, "alice", goodPassword, "198.51.100.3:9"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Login with the database down: %v", err)
	}
	if err := s.Logout(ctx, token); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Logout with the database down: %v", err)
	}
	if _, _, err := s.Register(ctx, "carol", goodPassword, "Carol", "198.51.100.4:1"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Register with the database down: %v", err)
	}
}

func TestLogoutRevokesEveryTokenOfTheAccount(t *testing.T) {
	s, _, _, rev := newTestService(t, nil)
	ctx := context.Background()
	_, token := mustRegister(t, s, "alice")
	_, second, err := s.Login(ctx, "alice", goodPassword, "198.51.100.9:1")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Logout(ctx, token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if len(rev.calls) != 1 || rev.calls[0] != 1 {
		t.Fatalf("Revoke calls %v, want one with epoch 1", rev.calls)
	}
	for _, tok := range []string{token, second} {
		if _, err := s.Authenticate(ctx, tok); !errors.Is(err, ErrRevoked) {
			t.Errorf("token after logout: %v, want ErrRevoked", err)
		}
		// A revoked cookie cannot log the owner out again.
		if err := s.Logout(ctx, tok); !errors.Is(err, ErrRevoked) {
			t.Errorf("logout with a revoked cookie: %v", err)
		}
	}
	if len(rev.calls) != 1 {
		t.Fatalf("a revoked cookie reached Revoke: %v", rev.calls)
	}
	// A fresh login works and is at the new epoch.
	u, fresh, err := s.Login(ctx, "alice", goodPassword, "198.51.100.9:1")
	if err != nil || u.Epoch != 1 {
		t.Fatalf("login after logout: %+v %v", u, err)
	}
	if _, err := s.Authenticate(ctx, fresh); err != nil {
		t.Fatal(err)
	}
}

// Two logouts with the same cookie at once: one wins, the other gets 401.
func TestConcurrentLogouts(t *testing.T) {
	s, _, _, rev := newTestService(t, nil)
	_, token := mustRegister(t, s, "alice")
	var ok, revoked atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			switch err := s.Logout(context.Background(), token); {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, ErrRevoked):
				revoked.Add(1)
			default:
				t.Errorf("logout: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if ok.Load() != 1 || revoked.Load() != 1 || len(rev.calls) != 1 {
		t.Fatalf("ok %d revoked %d revokes %v; want 1, 1, one revoke", ok.Load(), revoked.Load(), rev.calls)
	}
}

func TestAuthenticateHonoursMinEpoch(t *testing.T) {
	s, _, _, rev := newTestService(t, nil)
	u, token := mustRegister(t, s, "alice")
	// The handler raised the minimum (a logout racing a lookup) while the
	// database still says epoch 0.
	rev.Revoke(u.ID, 1)
	if _, err := s.Authenticate(context.Background(), token); !errors.Is(err, ErrRevoked) {
		t.Fatalf("token below minEpoch: %v", err)
	}
}

// TestLoadUserTeachesTheEpoch: a lookup that finds the account at a newer
// epoch raises the revoker's minimum (without Revoke, which would close the
// live connections), so AllowCookie refuses every older cookie in memory.
func TestLoadUserTeachesTheEpoch(t *testing.T) {
	s, mem, _, rev := newTestService(t, nil)
	u, old := mustRegister(t, s, "alice")
	for range 3 {
		if _, ok, err := mem.BumpEpoch(context.Background(), u.ID, u.Epoch); err != nil || !ok {
			t.Fatal(ok, err)
		}
		u.Epoch++
	}
	if _, err := s.Authenticate(context.Background(), old); !errors.Is(err, ErrRevoked) {
		t.Fatalf("stale cookie: %v", err)
	}
	if got := rev.MinEpoch(u.ID); got != u.Epoch || len(rev.calls) != 0 {
		t.Fatalf("min epoch %d (want %d), Revoke calls %v (want none)", got, u.Epoch, rev.calls)
	}
	lookups := mem.Calls["UserByID"]
	if err := s.AllowCookie(old, CookieRead); !errors.Is(err, ErrRevoked) {
		t.Fatalf("AllowCookie with the stale cookie: %v", err)
	}
	if mem.Calls["UserByID"] != lookups {
		t.Fatal("AllowCookie reached the database")
	}
	if err := s.AllowCookie(s.SessionToken(u), CookieRead); err != nil {
		t.Fatalf("live cookie: %v", err)
	}
}

// 300 concurrent logins for one account cost one password hash: L3.
func TestConcurrentLoginsHashOnce(t *testing.T) {
	s, _, _, _ := newTestService(t, func(c *Config) {
		c.Limits.PairMax, c.Limits.BlockMax, c.Limits.AccountSlowAfter = 1000, 1000, 1000
	})
	mustRegister(t, s, "alice")
	var hashes atomic.Int32
	release := make(chan struct{})
	s.verify = func(enc, pw string) (bool, error) {
		hashes.Add(1)
		<-release
		return fakeVerify(enc, pw)
	}
	var wg sync.WaitGroup
	var limited atomic.Int32
	start := make(chan struct{})
	for i := range 300 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, err := s.Login(context.Background(), "alice", goodPassword, fmt.Sprintf("10.0.%d.%d:1", i/250, i%250))
			if isLimited(err) {
				limited.Add(1)
			}
		}()
	}
	close(start)
	// All but the one hashing are refused at once; then let it finish.
	deadline := time.Now().Add(10 * time.Second)
	for limited.Load() < 299 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	close(release)
	wg.Wait()
	if hashes.Load() != 1 || limited.Load() != 299 {
		t.Fatalf("%d hashes, %d refused; want 1 and 299", hashes.Load(), limited.Load())
	}
}

func TestLimiterPairRuleL1(t *testing.T) {
	l := NewLimiter(DefaultLimiterConfig(), quiet)
	now := t0
	for i := range 5 {
		a, err := l.BeginLogin("alice", "203.0.113.5:1000", now)
		if err != nil {
			t.Fatalf("attempt %d refused: %v", i+1, err)
		}
		a.Fail()
		now = now.Add(time.Second)
	}
	_, err := l.BeginLogin("alice", "203.0.113.5:2000", now)
	var rl *ErrRateLimited
	if !errors.As(err, &rl) || rl.RetryAfter <= 0 || rl.RetryAfter > 15*time.Minute {
		t.Fatalf("6th attempt: %v", err)
	}
	// Another IP, or another name from this IP, is not blocked by L1.
	if a, err := l.BeginLogin("alice", "203.0.113.6:1", now); err != nil {
		t.Fatalf("other IP: %v", err)
	} else {
		a.Fail()
	}
	if a, err := l.BeginLogin("bob", "203.0.113.5:1", now); err != nil {
		t.Fatalf("other name: %v", err)
	} else {
		a.Cancel(false)
	}
	// The window slides: 15 minutes after the first failure one more try.
	if a, err := l.BeginLogin("alice", "203.0.113.5:1", t0.Add(15*time.Minute)); err != nil {
		t.Fatalf("after the window: %v", err)
	} else {
		a.Succeed(t0.Add(15 * time.Minute))
	}
	// Success resets the pair.
	for i := range 5 {
		a, err := l.BeginLogin("alice", "203.0.113.5:1", t0.Add(16*time.Minute))
		if err != nil {
			t.Fatalf("after success, attempt %d: %v", i+1, err)
		}
		a.Fail()
	}
}

// Still 429 while blocked, whatever the password.
func TestBlockedEvenWithTheRightPassword(t *testing.T) {
	s, _, _, _ := newTestService(t, nil)
	mustRegister(t, s, "alice")
	ctx := context.Background()
	for range 5 {
		if _, _, err := s.Login(ctx, "alice", "wrong password!", "203.0.113.7:1"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Login(ctx, "alice", goodPassword, "203.0.113.7:1"); !isLimited(err) {
		t.Fatalf("right password while blocked: %v, want 429", err)
	}
}

func TestLimiterBlockRuleL2(t *testing.T) {
	l := NewLimiter(DefaultLimiterConfig(), quiet)
	now := t0
	// Alice logged in from this block before: it is known to her.
	a, _ := l.BeginLogin("alice", "2001:db8:1:5::1", now)
	a.Succeed(now)
	for i := range 50 {
		a, err := l.BeginLogin(fmt.Sprintf("user%d", i), fmt.Sprintf("2001:db8:1:%x::9", i), now) // same /48
		if err != nil {
			t.Fatalf("failure %d refused: %v", i+1, err)
		}
		a.Fail()
	}
	if _, err := l.BeginLogin("newcomer", "2001:db8:1:ffff::1", now); !isLimited(err) {
		t.Fatalf("51st from the /48: %v, want 429", err)
	}
	if a, err := l.BeginLogin("alice", "2001:db8:1:77::1", now); err != nil {
		t.Fatalf("a name that knows the block is exempt from L2: %v", err)
	} else {
		a.Cancel(false)
	}
	if a, err := l.BeginLogin("newcomer", "2001:db8:2::1", now); err != nil {
		t.Fatalf("another /48: %v", err)
	} else {
		a.Cancel(false)
	}
	// IPv4 counts per address.
	if ipBlock("203.0.113.1:5") == ipBlock("203.0.113.2:5") || ipBlock("[2001:db8:1:2::1]:80") != ipBlock("2001:db8:1:3::7") {
		t.Fatal("ipBlock groups wrongly")
	}
}

func TestLimiterAccountSlowdownL4(t *testing.T) {
	l := NewLimiter(DefaultLimiterConfig(), quiet)
	now := t0
	a, _ := l.BeginLogin("alice", "198.51.100.200:1", now) // her home block
	a.Succeed(now)
	for i := range 10 { // a spread guess from ten unknown addresses
		a, err := l.BeginLogin("alice", fmt.Sprintf("192.0.2.%d:1", i), now)
		if err != nil {
			t.Fatalf("guess %d refused: %v", i+1, err)
		}
		a.Fail()
	}
	a, err := l.BeginLogin("alice", "192.0.2.100:1", now)
	if err != nil {
		t.Fatalf("first slowed attempt: %v", err)
	}
	a.Fail()
	if _, err := l.BeginLogin("alice", "192.0.2.101:1", now.Add(4*time.Second)); !isLimited(err) {
		t.Fatalf("second attempt within 5 s: %v, want 429", err)
	}
	if a, err := l.BeginLogin("alice", "192.0.2.102:1", now.Add(5*time.Second)); err != nil {
		t.Fatalf("after 5 s: %v", err)
	} else {
		a.Fail()
	}
	// Her own block is not slowed: no lockout of the owner.
	if a, err := l.BeginLogin("alice", "198.51.100.200:9", now.Add(5*time.Second)); err != nil {
		t.Fatalf("known block slowed down: %v", err)
	} else {
		a.Cancel(false)
	}
}

// A full table forgets only keys that hold nothing, and refuses a request
// that needs a new key when there is none; it never refuses keys that exist.
func TestLimiterFullTableKeepsLiveKeys(t *testing.T) {
	cfg := DefaultLimiterConfig()
	cfg.MaxUserKeys, cfg.MaxPairKeys, cfg.MaxBlockKeys = 20, 20, 20
	var logs bytes.Buffer
	var mu sync.Mutex
	l := NewLimiter(cfg, slog.New(slog.NewTextHandler(&lockedWriter{&mu, &logs}, nil)))
	now := t0
	// 20 failed logins fill every table with live keys.
	for i := range 20 {
		a, err := l.BeginLogin(fmt.Sprintf("user%d", i), fmt.Sprintf("10.0.0.%d:1", i), now)
		if err != nil {
			t.Fatalf("login %d: %v", i, err)
		}
		a.Fail()
	}
	if _, err := l.BeginLogin("newcomer", "10.0.1.1:1", now); !isLimited(err) {
		t.Fatalf("new keys with every table full of live keys: %v, want 429", err)
	}
	// Existing keys still work: user3 from its block has its key.
	if a, err := l.BeginLogin("user3", "10.0.0.3:1", now); err != nil {
		t.Fatalf("an existing key was refused: %v", err)
	} else {
		a.Fail()
	}
	mu.Lock()
	warned := strings.Contains(logs.String(), "full of live keys")
	mu.Unlock()
	if !warned {
		t.Error("refusal not logged")
	}
	// Once the failures leave the window the keys hold nothing and go.
	later := now.Add(cfg.Window)
	for i := range 40 {
		a, err := l.BeginLogin(fmt.Sprintf("late%d", i), fmt.Sprintf("10.1.0.%d:1", i), later.Add(time.Duration(i)*cfg.Window))
		if err != nil {
			t.Fatalf("late login %d with expired keys around: %v", i, err)
		}
		a.Fail()
	}
}

// The attack of the step 2 review: a flood of logins from another block
// tries to push the victim's counters, known blocks and hash slot out of
// the tables. Tables are small here; the flood is ten times their size.
func TestFloodCannotEraseAVictimsCounters(t *testing.T) {
	s, _, clock, _ := newTestService(t, func(c *Config) {
		c.Limits.MaxUserKeys, c.Limits.MaxPairKeys, c.Limits.MaxBlockKeys = 50, 50, 50
		c.Limits.IPRate, c.Limits.IPBurst = 1e9, 1e9 // the limiter alone
	})
	ctx := context.Background()
	mustRegister(t, s, "victim")
	// The victim logs in from home: the block becomes known to the account.
	if _, _, err := s.Login(ctx, "victim", goodPassword, "198.51.100.77:1"); err != nil {
		t.Fatal(err)
	}
	// The attacker guesses five times from 127.0.0.1: L1 blocks the pair.
	for range 5 {
		if _, _, err := s.Login(ctx, "victim", "guess guess guess", "127.0.0.1:1"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Login(ctx, "victim", "guess number six", "127.0.0.1:1"); !isLimited(err) {
		t.Fatalf("6th guess: %v, want 429", err)
	}
	// The flood from another block: malformed names (which make no key)
	// and well-formed random names (which do, until the tables are full).
	for i := range 500 {
		clock.Advance(time.Millisecond)
		_, _, _ = s.Login(ctx, fmt.Sprintf("!junk%d", i), goodPassword, "::1")
		_, _, _ = s.Login(ctx, fmt.Sprintf("rand%d", i), goodPassword, fmt.Sprintf("2001:db8:%x::1", i))
	}
	// The pair is still blocked: guesses 7-9 get 429, not 401.
	for i := 7; i <= 9; i++ {
		if _, _, err := s.Login(ctx, "victim", fmt.Sprintf("guess number %d", i), "127.0.0.1:1"); !isLimited(err) {
			t.Fatalf("guess %d after the flood: %v, want 429", i, err)
		}
	}
	// The victim's account entry kept its known home block (exempt from L2
	// and L4) and its hash slot (L3) is free. (With tables this small and
	// full of the flood's live keys, a request that needs a NEW empty key
	// gets 429 until the flood's failures leave the window; that is the
	// design's price, and it never lets a guess through.)
	s.limiter.mu.Lock()
	u := s.limiter.users.lookup("victim")
	known := u != nil && !u.known["198.51.100.77"].IsZero()
	inflight := u != nil && u.inflight
	s.limiter.mu.Unlock()
	if !known || inflight {
		t.Fatalf("victim's entry after the flood: known=%v inflight=%v", known, inflight)
	}
	clock.Advance(15 * time.Minute)
	if _, _, err := s.Login(ctx, "victim", goodPassword, "198.51.100.77:2"); err != nil {
		t.Fatalf("victim once the flood's failures expired: %v", err)
	}
}

// A flood of the victim's own name from many blocks cannot hold its hash
// slot: L1 stops each block, L4 lets one try in 5 s through, and the
// victim's known block is not slowed.
func TestFloodCannotHoldTheVictimsHashSlot(t *testing.T) {
	s, _, clock, _ := newTestService(t, func(c *Config) { c.Limits.IPRate, c.Limits.IPBurst = 1e9, 1e9 })
	ctx := context.Background()
	mustRegister(t, s, "victim")
	if _, _, err := s.Login(ctx, "victim", goodPassword, "198.51.100.77:1"); err != nil {
		t.Fatal(err)
	}
	passed := 0
	for i := range 300 {
		clock.Advance(10 * time.Millisecond)
		if _, _, err := s.Login(ctx, "victim", "guess guess guess", fmt.Sprintf("203.0.%d.%d:1", i/200, i%200)); !isLimited(err) {
			passed++
		}
		if i%50 == 0 {
			if _, _, err := s.Login(ctx, "victim", goodPassword, "198.51.100.77:1"); err != nil {
				t.Fatalf("victim during the flood (step %d): %v", i, err)
			}
		}
	}
	// 3 s of flood: 10 free guesses, then one every 5 s.
	if passed > 11 {
		t.Fatalf("%d guesses got through in 3 s", passed)
	}
}

// The per-block bucket in front of everything.
func TestIPBucket(t *testing.T) {
	cfg := DefaultLimiterConfig()
	cfg.IPRate, cfg.IPBurst, cfg.MaxIPBuckets = 2, 5, 3
	l := NewIPLimiter(cfg)
	for i := range 5 {
		if err := l.Allow("192.0.2.1:1", t0); err != nil {
			t.Fatalf("request %d within the burst: %v", i, err)
		}
	}
	if err := l.Allow("192.0.2.1:9", t0); !isLimited(err) {
		t.Fatalf("over the burst: %v", err)
	}
	if err := l.Allow("192.0.2.1:9", t0.Add(500*time.Millisecond)); err != nil {
		t.Fatalf("after one token refilled: %v", err)
	}
	// IPv6 counts per /48.
	for i := range 5 {
		_ = l.Allow(fmt.Sprintf("[2001:db8:5:%x::1]:1", i), t0)
	}
	if err := l.Allow("[2001:db8:5:ff::9]:1", t0); !isLimited(err) {
		t.Fatalf("same /48 over the burst: %v", err)
	}
	if err := l.Allow("[2001:db8:6::1]:1", t0); err != nil {
		t.Fatalf("another /48: %v", err)
	}
	if n := l.b.Len(); n > 3 {
		t.Fatalf("%d buckets, max 3", n)
	}
}

// Malformed names make no key at all, but still cost a (dummy) hash.
func TestMalformedNamesMakeNoKeysAndNoHashes(t *testing.T) {
	s, _, _, _ := newTestService(t, nil)
	var hashes atomic.Int32
	s.verify = func(enc, pw string) (bool, error) { hashes.Add(1); return fakeVerify(enc, pw) }
	before := s.limiter.Len()
	for i := range 100 {
		if _, _, err := s.Login(context.Background(), fmt.Sprintf("!x%d", i), goodPassword, "::1"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}
	if s.limiter.Len() != before || hashes.Load() != 0 {
		t.Fatalf("keys %d -> %d, hashes %d; want no new key and no hash", before, s.limiter.Len(), hashes.Load())
	}
}

// The MAJOR of the second review: many blocks sending malformed names must
// not take the hash slots from real logins. One slot, a short wait, 40
// blocks flooding while the owner logs in 20 times: every login succeeds,
// and the only hashes are the owner's.
func TestMalformedNamesDoNotTakeTheHashSlots(t *testing.T) {
	s, _, _, _ := newTestService(t, func(c *Config) {
		c.HashConcurrency = 1
		c.HashWait = 20 * time.Millisecond
	})
	mustRegister(t, s, "alice")
	var hashes atomic.Int32
	s.verify = func(enc, pw string) (bool, error) {
		hashes.Add(1)
		time.Sleep(5 * time.Millisecond) // a hash takes time
		return fakeVerify(enc, pw)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for b := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				_, _, _ = s.Login(context.Background(), fmt.Sprintf("9bad name %d", i), goodPassword, fmt.Sprintf("2001:db8:%x::1", b))
			}
		}()
	}
	for i := range 20 {
		if _, _, err := s.Login(context.Background(), "alice", goodPassword, "198.51.100.5:1"); err != nil {
			close(stop)
			wg.Wait()
			t.Fatalf("login %d during the flood: %v", i+1, err)
		}
	}
	close(stop)
	wg.Wait()
	if n := hashes.Load(); n != 20 {
		t.Fatalf("%d hashes, want only the owner's 20", n)
	}
}

// Which keys a full table gives up, in order: one that holds nothing, then
// the oldest that holds only known blocks; one with a failure in the window
// never.
func TestTableEvictionOrder(t *testing.T) {
	ttl := 30 * 24 * time.Hour
	tb := newTable("user", 3, 15*time.Minute)
	now := t0
	failing := tb.touch("failing")
	failing.fails = []time.Time{now}
	knownOnly := tb.touch("known")
	knownOnly.known = map[string]time.Time{"198.51.100.1": now}
	tb.touch("empty")
	if !tb.room(now, ttl) || tb.lookup("empty") != nil || tb.lookup("known") == nil || tb.lookup("failing") == nil {
		t.Fatalf("first eviction: want the empty key gone, keys %v", keysOf(tb))
	}
	tb.touch("fresh-empty")
	// Now: failing (oldest), known, fresh-empty. The empty one goes first
	// although it is the newest.
	if !tb.room(now, ttl) || tb.lookup("fresh-empty") != nil || tb.lookup("known") == nil {
		t.Fatalf("second eviction: want the empty key gone before the known one, keys %v", keysOf(tb))
	}
	failing2 := tb.touch("failing2")
	failing2.fails = []time.Time{now}
	// failing, known, failing2: only the known-only key may go.
	if !tb.room(now, ttl) || tb.lookup("known") != nil || tb.lookup("failing") == nil || tb.lookup("failing2") == nil {
		t.Fatalf("third eviction: want the known-only key gone, keys %v", keysOf(tb))
	}
	inflight := tb.touch("inflight")
	inflight.inflight = true
	// failing, failing2, inflight: nothing may go.
	if tb.room(now, ttl) {
		t.Fatalf("a key with a failure or in flight was given up, keys %v", keysOf(tb))
	}
	// When the failures leave the window, they may go.
	if !tb.room(now.Add(15*time.Minute), ttl) {
		t.Fatal("expired failures still hold their keys")
	}
}

func keysOf(tb *table) []string {
	var out []string
	for k := range tb.entries {
		out = append(out, k)
	}
	return out
}

// With the user table full of accounts that logged in this month (known
// blocks only), a new account can still be tried: the oldest known-only
// entry goes.
func TestKnownOnlyKeysDoNotLockTheTable(t *testing.T) {
	cfg := DefaultLimiterConfig()
	cfg.MaxUserKeys, cfg.MaxPairKeys, cfg.MaxBlockKeys = 30, 1000, 1000
	l := NewLimiter(cfg, quiet)
	now := t0
	for i := range 30 {
		a, err := l.BeginLogin(fmt.Sprintf("user%d", i), "198.51.100.1:1", now)
		if err != nil {
			t.Fatal(err)
		}
		a.Succeed(now)
	}
	later := now.Add(24 * time.Hour)
	a, err := l.BeginLogin("newcomer", "198.51.100.2:1", later)
	if err != nil {
		t.Fatalf("new account a day later with the table full of known-only keys: %v", err)
	}
	a.Fail()
	if l.users.lookup("user0") != nil || l.users.lookup("user29") == nil {
		t.Fatal("the oldest known-only key should have gone, and only it")
	}
}

// The three branches of Cancel: a database error counts nothing; a busy
// hash queue counts the try for the pair only; neither makes the block
// known.
func TestAttemptCancel(t *testing.T) {
	s, mem, _, _ := newTestService(t, func(c *Config) {
		c.HashConcurrency = 1
		c.HashWait = 10 * time.Millisecond
	})
	ctx := context.Background()
	mustRegister(t, s, "alice")
	pairFails := func() (pair, blk, user int) {
		s.limiter.mu.Lock()
		defer s.limiter.mu.Unlock()
		if e := s.limiter.pairs.lookup(pairKey("alice", "192.0.2.50")); e != nil {
			pair = len(e.fails)
		}
		if e := s.limiter.blocks.lookup("192.0.2.50"); e != nil {
			blk = len(e.fails)
		}
		if e := s.limiter.users.lookup("alice"); e != nil {
			user = len(e.fails)
		}
		return
	}
	// Database down: nothing counted, ten times over.
	mem.SetErr(errors.New("connection refused"))
	for range 10 {
		if _, _, err := s.Login(ctx, "alice", goodPassword, "192.0.2.50:1"); !errors.Is(err, ErrUnavailable) {
			t.Fatal(err)
		}
	}
	mem.SetErr(nil)
	if p, b, u := pairFails(); p != 0 || b != 0 || u != 0 {
		t.Fatalf("after database errors: pair %d block %d user %d failures; want none", p, b, u)
	}
	// Hash queue busy: the pair counts the try, block and user do not.
	release := make(chan struct{})
	entered := make(chan struct{})
	s.verify = func(enc, pw string) (bool, error) { close(entered); <-release; return fakeVerify(enc, pw) }
	go func() { _, _, _ = s.Login(ctx, "bob", goodPassword, "192.0.2.99:1") }()
	<-entered
	if _, _, err := s.Login(ctx, "alice", goodPassword, "192.0.2.50:1"); !errors.Is(err, ErrBusy) {
		t.Fatalf("with the queue full: %v", err)
	}
	if p, b, u := pairFails(); p != 1 || b != 0 || u != 0 {
		t.Fatalf("after ErrBusy: pair %d block %d user %d; want 1, 0, 0", p, b, u)
	}
	close(release)
	s.verify = fakeVerify
	// The block did not become known: Cancel is not Succeed.
	s.limiter.mu.Lock()
	known := s.limiter.users.lookup("alice").known["192.0.2.50"]
	s.limiter.mu.Unlock()
	if !known.IsZero() {
		t.Fatal("a cancelled attempt made the block known")
	}
	// A pair hammered while busy is blocked by L1 like any other.
	l := s.limiter
	for range 4 {
		a, err := l.BeginLogin("alice", "192.0.2.50:1", t0)
		if err != nil {
			t.Fatal(err)
		}
		a.Cancel(true)
	}
	if _, err := l.BeginLogin("alice", "192.0.2.50:1", t0); !isLimited(err) {
		t.Fatalf("5 busy tries then: %v, want 429", err)
	}
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func TestRegisterLimits(t *testing.T) {
	s, _, clock, _ := newTestService(t, nil)
	ctx := context.Background()
	for i := range 5 {
		if _, _, err := s.Register(ctx, fmt.Sprintf("user%d", i), goodPassword, "U", "192.0.2.1:1"); err != nil {
			t.Fatalf("account %d: %v", i+1, err)
		}
	}
	if _, _, err := s.Register(ctx, "user5", goodPassword, "U", "192.0.2.1:2"); !isLimited(err) {
		t.Fatalf("6th account in an hour: %v", err)
	}
	if _, _, err := s.Register(ctx, "user5", goodPassword, "U", "192.0.2.2:1"); err != nil {
		t.Fatalf("another address: %v", err)
	}
	// Attempts that fail count too: 20 per hour.
	for i := range 19 {
		if _, _, err := s.Register(ctx, "user0", goodPassword, "U", "192.0.2.3:1"); !errors.Is(err, ErrUsernameTaken) {
			t.Fatalf("taken attempt %d: %v", i+1, err)
		}
	}
	if _, _, err := s.Register(ctx, "user0", goodPassword, "U", "192.0.2.3:1"); !errors.Is(err, ErrUsernameTaken) {
		t.Fatal("20th attempt refused early")
	}
	if _, _, err := s.Register(ctx, "fresh", goodPassword, "U", "192.0.2.3:1"); !isLimited(err) {
		t.Fatalf("21st attempt: %v", err)
	}
	clock.Advance(time.Hour)
	if _, _, err := s.Register(ctx, "fresh", goodPassword, "U", "192.0.2.3:1"); err != nil {
		t.Fatalf("an hour later: %v", err)
	}
}

func TestHashQueueFullIsBusy(t *testing.T) {
	s, _, _, _ := newTestService(t, func(c *Config) {
		c.HashConcurrency = 1
		c.HashWait = 20 * time.Millisecond
	})
	mustRegister(t, s, "alice")
	mustRegister(t, s, "bob")
	release := make(chan struct{})
	entered := make(chan struct{})
	s.verify = func(enc, pw string) (bool, error) {
		close(entered)
		<-release
		return fakeVerify(enc, pw)
	}
	go func() { _, _, _ = s.Login(context.Background(), "alice", goodPassword, "192.0.2.9:1") }()
	<-entered
	if _, _, err := s.Login(context.Background(), "bob", goodPassword, "192.0.2.9:1"); !errors.Is(err, ErrBusy) {
		t.Fatalf("second hash with the gate full: %v, want ErrBusy", err)
	}
	close(release)
	// A busy refusal is not a wrong password: bob is not a step closer to L1.
	s.verify = fakeVerify
	for range 5 {
		if _, _, err := s.Login(context.Background(), "bob", goodPassword, "192.0.2.9:1"); err != nil {
			t.Fatalf("bob after the busy refusal: %v", err)
		}
	}
}

func TestNewServiceNeedsAKey(t *testing.T) {
	if _, err := NewService(authtest.NewMemStore(), DefaultConfig([]byte("short")), quiet); err == nil {
		t.Fatal("a short key was accepted")
	}
}
