package auth

import (
	"container/list"
	"log/slog"
	"net/netip"
	"sync"
	"time"
)

// LimiterConfig holds the thresholds of the login and registration limits
// (docs/design/phase-4-multiplayer.md section 2.4). They are security
// engineering values, read from AUTH_* variables; development raises them.
type LimiterConfig struct {
	// Window is the sliding window of the login rules (15 min).
	Window time.Duration
	// PairMax (L1): failed logins of one username from one IP block within
	// Window before that pair is blocked (5).
	PairMax int
	// BlockMax (L2): failed logins from one IP block within Window before
	// the block is blocked, except for usernames that know the block (50).
	BlockMax int
	// AccountSlowAfter (L4): failed logins of one username from unknown
	// blocks within Window, after which unknown blocks get one attempt per
	// AccountSlowEvery for the whole account (10, 5 s).
	AccountSlowAfter int
	AccountSlowEvery time.Duration
	// KnownIPsMax and KnownIPTTL: how many blocks a username remembers after
	// a successful login, and for how long (8, 30 days).
	KnownIPsMax int
	KnownIPTTL  time.Duration
	// Registration, per IP block within RegisterWindow (1 h): at most
	// RegisterSuccessMax accounts (5) and RegisterAttemptMax attempts (20).
	RegisterWindow     time.Duration
	RegisterSuccessMax int
	RegisterAttemptMax int

	// Key budgets per kind, 100 000 in all by default. When a kind is full
	// a key that holds nothing goes first, then the oldest key that holds
	// only known blocks (losing the L2/L4 exemption, never a counted
	// failure); a key with a failure in the window or work in flight never
	// goes. If none can go, a request that needs a NEW key of that kind
	// gets 429; existing keys are not affected.
	MaxUserKeys     int // 40 000
	MaxPairKeys     int // 40 000
	MaxBlockKeys    int // 15 000
	MaxRegisterKeys int // 5 000

	// IPRate and IPBurst: the token bucket per IP block in front of login
	// and registration (2 per second, burst 20), so a flood is cut
	// before it reaches the key tables. MaxIPBuckets bounds its memory; when
	// full the idlest bucket is dropped (which only gives that block a fresh
	// burst, nobody loses a counter).
	IPRate       float64
	IPBurst      int
	MaxIPBuckets int
}

// DefaultLimiterConfig returns the production thresholds.
func DefaultLimiterConfig() LimiterConfig {
	return LimiterConfig{
		Window:             15 * time.Minute,
		PairMax:            5,
		BlockMax:           50,
		AccountSlowAfter:   10,
		AccountSlowEvery:   5 * time.Second,
		KnownIPsMax:        8,
		KnownIPTTL:         30 * 24 * time.Hour,
		RegisterWindow:     time.Hour,
		RegisterSuccessMax: 5,
		RegisterAttemptMax: 20,
		MaxUserKeys:        40_000,
		MaxPairKeys:        40_000,
		MaxBlockKeys:       15_000,
		MaxRegisterKeys:    5_000,
		IPRate:             2,
		IPBurst:            20,
		MaxIPBuckets:       100_000,
	}
}

// evictScan bounds how many of the least recently used keys one insertion
// looks at for one that can go. Keys at the old end are the likeliest to
// hold nothing any more.
const evictScan = 256

// limEntry is the state behind one key. Which fields are used depends on
// the table it lives in.
type limEntry struct {
	key  string
	elem *list.Element

	fails []time.Time // ascending; login failures, or registration attempts
	oks   []time.Time // ascending; registration successes
	// pending counts registrations that reserved a success and have not
	// ended yet.
	pending  int
	inflight bool      // a password hash for this username is running (L3)
	lastSlow time.Time // last attempt let through while slowed down (L4)
	known    map[string]time.Time
}

// table is one kind of key with its own budget, in LRU order.
type table struct {
	name    string
	max     int
	window  time.Duration // how long a failure keeps a key alive
	entries map[string]*limEntry
	lru     *list.List // front: most recently written
	refused uint64     // new keys refused because nothing could go
	evicted uint64
}

func newTable(name string, max int, window time.Duration) *table {
	return &table{name: name, max: max, window: window, entries: map[string]*limEntry{}, lru: list.New()}
}

// lookup returns the entry or nil, without creating it or changing the order.
func (t *table) lookup(key string) *limEntry { return t.entries[key] }

// countsNothing reports whether e holds no counter: nothing in flight, no
// failure or success within the window. Its known blocks may still be live.
func (t *table) countsNothing(e *limEntry, now time.Time) bool {
	if e.inflight || e.pending > 0 {
		return false
	}
	if n := len(e.fails); n > 0 && now.Sub(e.fails[n-1]) < t.window {
		return false
	}
	if n := len(e.oks); n > 0 && now.Sub(e.oks[n-1]) < t.window {
		return false
	}
	return true
}

// holdsNothing reports whether e can be forgotten without losing anything:
// no counter and no live known block.
func (t *table) holdsNothing(e *limEntry, now time.Time, knownTTL time.Duration) bool {
	if !t.countsNothing(e, now) {
		return false
	}
	for _, seen := range e.known {
		if now.Sub(seen) < knownTTL {
			return false
		}
	}
	return true
}

// room makes space for one new key: true if the table has room or a key
// could go. First choice is a key that holds nothing; second, the oldest key
// that holds only known blocks (forgetting it costs that account its L2/L4
// exemption, never a counted failure). A key with a failure in the window,
// or with work in flight, never goes.
func (t *table) room(now time.Time, knownTTL time.Duration) bool {
	if t.lru.Len() < t.max {
		return true
	}
	var knownOnly *list.Element
	el := t.lru.Back()
	for i := 0; el != nil && i < evictScan; i++ {
		prev := el.Prev()
		e := el.Value.(*limEntry)
		if t.countsNothing(e, now) {
			if t.holdsNothing(e, now, knownTTL) {
				t.drop(el)
				return true
			}
			if knownOnly == nil {
				knownOnly = el // the oldest seen: scanning from the old end
			}
		}
		el = prev
	}
	if knownOnly != nil {
		t.drop(knownOnly)
		return true
	}
	return false
}

func (t *table) drop(el *list.Element) {
	e := el.Value.(*limEntry)
	t.lru.Remove(el)
	delete(t.entries, e.key)
	t.evicted++
}

// touch returns the entry of key, creating it, and marks it as just
// written. The caller has made room (room) for a new key.
func (t *table) touch(key string) *limEntry {
	if e, ok := t.entries[key]; ok {
		t.lru.MoveToFront(e.elem)
		return e
	}
	e := &limEntry{key: key}
	e.elem = t.lru.PushFront(e)
	t.entries[key] = e
	return e
}

// Limiter is the in-memory login and registration limiter. It is lost on
// restart. Safe for concurrent use.
type Limiter struct {
	cfg    LimiterConfig
	logger *slog.Logger

	mu       sync.Mutex
	users    *table
	pairs    *table
	blocks   *table
	register *table
	lastWarn time.Time
}

// NewLimiter returns an empty limiter.
func NewLimiter(cfg LimiterConfig, logger *slog.Logger) *Limiter {
	return &Limiter{
		cfg:      cfg,
		logger:   logger,
		users:    newTable("user", cfg.MaxUserKeys, cfg.Window),
		pairs:    newTable("pair", cfg.MaxPairKeys, cfg.Window),
		blocks:   newTable("block", cfg.MaxBlockKeys, cfg.Window),
		register: newTable("register", cfg.MaxRegisterKeys, cfg.RegisterWindow),
	}
}

func pairKey(username, block string) string { return username + "\x00" + block }

// ipBlock reduces an address ("ip" or "ip:port") to the unit the limits
// count by: the IPv4 address, or the /48 of an IPv6 address.
func ipBlock(addr string) string {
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

// Len returns the number of remembered keys of every kind.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.users.lru.Len() + l.pairs.lru.Len() + l.blocks.lru.Len() + l.register.lru.Len()
}

// full refuses a request that needs a new key in a table with nothing to
// forget. Called with l.mu held.
func (l *Limiter) full(t *table, now time.Time) error {
	t.refused++
	if now.Sub(l.lastWarn) >= time.Minute {
		l.lastWarn = now
		l.logger.Warn("auth limiter table is full of live keys; refusing requests that need a new key",
			"table", t.name, "max_keys", t.max, "refused_total", t.refused)
	}
	return &ErrRateLimited{RetryAfter: time.Minute}
}

// prune drops times older than window and keeps at most keep of the newest.
func prune(ts []time.Time, now time.Time, window time.Duration, keep int) []time.Time {
	i := 0
	for i < len(ts) && now.Sub(ts[i]) >= window {
		i++
	}
	ts = ts[i:]
	if keep > 0 && len(ts) > keep {
		ts = ts[len(ts)-keep:]
	}
	return ts
}

// recent counts the times of ts within window (ts is not modified).
func recent(ts []time.Time, now time.Time, window time.Duration) []time.Time {
	i := 0
	for i < len(ts) && now.Sub(ts[i]) >= window {
		i++
	}
	return ts[i:]
}

// removeTime deletes one occurrence of t, searching from the newest.
func removeTime(ts []time.Time, t time.Time) []time.Time {
	for i := len(ts) - 1; i >= 0; i-- {
		if ts[i].Equal(t) {
			return append(ts[:i], ts[i+1:]...)
		}
	}
	return ts
}

// retryAt is how long until the n-th newest of ts leaves the window.
func retryAt(ts []time.Time, n int, now time.Time, window time.Duration) time.Duration {
	if n <= 0 || len(ts) < n {
		return time.Second
	}
	return ts[len(ts)-n].Add(window).Sub(now)
}

// Attempt is one login that passed the limiter. The caller must end it with
// Succeed, Fail or Cancel; the first call wins and later ones do nothing, so
// `defer a.Fail()` is always safe.
type Attempt struct {
	l     *Limiter
	user  string
	block string
	at    time.Time
	known bool // the block was in the username's knownIPs
	ended bool
}

// BeginLogin checks the rules L1–L4 for (username, ip) without creating or
// reordering any key; only a request that may hash creates or touches its
// keys, and reserves the attempt before any hashing: a provisional failure
// for the pair, the block and (from an unknown block) the username, and the
// username's single hash slot. username must already be normalised and
// valid: a malformed name must not reach the limiter.
func (l *Limiter) BeginLogin(username, ip string, now time.Time) (*Attempt, error) {
	block := ipBlock(ip)
	l.mu.Lock()
	defer l.mu.Unlock()
	cfg := l.cfg

	// 1. The rules, read only.
	u := l.users.lookup(username)
	pair := l.pairs.lookup(pairKey(username, block))
	blk := l.blocks.lookup(block)
	known := false
	if u != nil {
		if seen, ok := u.known[block]; ok && now.Sub(seen) < cfg.KnownIPTTL {
			known = true
		}
		if u.inflight { // L3
			return nil, &ErrRateLimited{RetryAfter: time.Second}
		}
	}
	if pair != nil { // L1
		if f := recent(pair.fails, now, cfg.Window); len(f) >= cfg.PairMax {
			return nil, &ErrRateLimited{RetryAfter: retryAt(f, cfg.PairMax, now, cfg.Window)}
		}
	}
	if blk != nil && !known { // L2
		if f := recent(blk.fails, now, cfg.Window); len(f) >= cfg.BlockMax {
			return nil, &ErrRateLimited{RetryAfter: retryAt(f, cfg.BlockMax, now, cfg.Window)}
		}
	}
	slowed := false
	if u != nil && !known { // L4
		if f := recent(u.fails, now, cfg.Window); len(f) >= cfg.AccountSlowAfter {
			if since := now.Sub(u.lastSlow); since < cfg.AccountSlowEvery {
				return nil, &ErrRateLimited{RetryAfter: cfg.AccountSlowEvery - since}
			}
			slowed = true
		}
	}

	// 2. Room for every new key the attempt needs, before writing any.
	for _, need := range []struct {
		t      *table
		exists bool
	}{{l.users, u != nil}, {l.pairs, pair != nil}, {l.blocks, blk != nil}} {
		if !need.exists && !need.t.room(now, cfg.KnownIPTTL) {
			return nil, l.full(need.t, now)
		}
	}

	// 3. Reserve.
	u = l.users.touch(username)
	pair = l.pairs.touch(pairKey(username, block))
	blk = l.blocks.touch(block)
	pair.fails = append(prune(pair.fails, now, cfg.Window, cfg.PairMax), now)
	blk.fails = append(prune(blk.fails, now, cfg.Window, cfg.BlockMax), now)
	u.fails = prune(u.fails, now, cfg.Window, cfg.AccountSlowAfter)
	if !known {
		u.fails = append(u.fails, now)
	}
	if slowed {
		u.lastSlow = now
	}
	u.inflight = true
	return &Attempt{l: l, user: username, block: block, at: now, known: known}, nil
}

// release ends the reservation: the hash slot always, the provisional
// failures of block and user if undo, the pair's if undoPair. The entries
// still exist: entries with work in flight are never forgotten. Called with
// l.mu held.
func (a *Attempt) release(undo, undoPair bool) {
	l := a.l
	if u := l.users.lookup(a.user); u != nil {
		u.inflight = false
		if undo && !a.known {
			u.fails = removeTime(u.fails, a.at)
		}
	}
	if !undo {
		return
	}
	if blk := l.blocks.lookup(a.block); blk != nil {
		blk.fails = removeTime(blk.fails, a.at)
	}
	if undoPair {
		if pair := l.pairs.lookup(pairKey(a.user, a.block)); pair != nil {
			pair.fails = removeTime(pair.fails, a.at)
		}
	}
}

// Succeed: the password was right. The pair's counter is reset, the
// provisional failures are taken back and the block becomes known to the
// username.
func (a *Attempt) Succeed(now time.Time) {
	l := a.l
	l.mu.Lock()
	defer l.mu.Unlock()
	if a.ended {
		return
	}
	a.ended = true
	a.release(true, true)
	if pair := l.pairs.lookup(pairKey(a.user, a.block)); pair != nil {
		pair.fails = nil
	}
	u := l.users.lookup(a.user)
	if u == nil { // cannot happen: an entry in flight is never forgotten
		return
	}
	l.users.touch(a.user)
	if u.known == nil {
		u.known = map[string]time.Time{}
	}
	u.known[a.block] = now
	for len(u.known) > l.cfg.KnownIPsMax {
		oldest, first := "", true
		var at time.Time
		for b, t := range u.known {
			if first || t.Before(at) {
				oldest, at, first = b, t, false
			}
		}
		delete(u.known, oldest)
	}
}

// Fail: the password was wrong or the username unknown. The provisional
// failures stay.
func (a *Attempt) Fail() {
	l := a.l
	l.mu.Lock()
	defer l.mu.Unlock()
	if a.ended {
		return
	}
	a.ended = true
	a.release(false, false)
}

// Cancel: the attempt could not be judged. The provisional failures of the
// block and the username are taken back, without making the block known.
// countPair keeps the pair's: a full hash queue (ErrBusy) still counts as a
// try of that name from that block (L1), so hammering a busy server is not
// free; a database error counts as nothing. Not in the design's original
// interface (added and tested after the step 2 review).
func (a *Attempt) Cancel(countPair bool) {
	l := a.l
	l.mu.Lock()
	defer l.mu.Unlock()
	if a.ended {
		return
	}
	a.ended = true
	a.release(true, !countPair)
}

// RegisterAttempt is one registration that passed the limiter; end it with
// Succeed or Fail (first call wins).
type RegisterAttempt struct {
	l     *Limiter
	block string
	ended bool
}

// BeginRegister reserves a registration for ip before hashing: an attempt
// is counted, and a success slot is held until the attempt ends. The rules
// are read without creating a key.
func (l *Limiter) BeginRegister(ip string, now time.Time) (*RegisterAttempt, error) {
	block := ipBlock(ip)
	l.mu.Lock()
	defer l.mu.Unlock()
	cfg := l.cfg
	if r := l.register.lookup(block); r != nil {
		oks := recent(r.oks, now, cfg.RegisterWindow)
		if len(oks)+r.pending >= cfg.RegisterSuccessMax {
			retry := time.Second
			if len(oks) >= cfg.RegisterSuccessMax {
				retry = retryAt(oks, cfg.RegisterSuccessMax, now, cfg.RegisterWindow)
			}
			return nil, &ErrRateLimited{RetryAfter: retry}
		}
		if f := recent(r.fails, now, cfg.RegisterWindow); len(f) >= cfg.RegisterAttemptMax {
			return nil, &ErrRateLimited{RetryAfter: retryAt(f, cfg.RegisterAttemptMax, now, cfg.RegisterWindow)}
		}
	} else if !l.register.room(now, cfg.KnownIPTTL) {
		return nil, l.full(l.register, now)
	}
	r := l.register.touch(block)
	r.fails = append(prune(r.fails, now, cfg.RegisterWindow, cfg.RegisterAttemptMax), now)
	r.oks = prune(r.oks, now, cfg.RegisterWindow, cfg.RegisterSuccessMax)
	r.pending++
	return &RegisterAttempt{l: l, block: block}, nil
}

// Succeed: the account was created.
func (a *RegisterAttempt) Succeed(now time.Time) { a.finish(now, true) }

// Fail: no account was created.
func (a *RegisterAttempt) Fail() { a.finish(time.Time{}, false) }

func (a *RegisterAttempt) finish(now time.Time, ok bool) {
	l := a.l
	l.mu.Lock()
	defer l.mu.Unlock()
	if a.ended {
		return
	}
	a.ended = true
	r := l.register.lookup(a.block) // kept while pending
	if r == nil {
		return
	}
	if r.pending > 0 {
		r.pending--
	}
	if ok {
		r.oks = append(r.oks, now)
	}
}

// IPLimiter is the cheap token bucket per IP block in front of every
// /api/v1/auth/* request. Safe for concurrent use.
type IPLimiter struct {
	rate  float64
	burst float64
	max   int

	mu      sync.Mutex
	buckets map[string]*ipBucket
	lru     *list.List
}

type ipBucket struct {
	block  string
	tokens float64
	last   time.Time
	elem   *list.Element
}

// NewIPLimiter returns the bucket set of cfg.
func NewIPLimiter(cfg LimiterConfig) *IPLimiter {
	return &IPLimiter{rate: cfg.IPRate, burst: float64(cfg.IPBurst), max: cfg.MaxIPBuckets, buckets: map[string]*ipBucket{}, lru: list.New()}
}

// Allow takes one token for the block of ip; ErrRateLimited when empty.
func (l *IPLimiter) Allow(ip string, now time.Time) error {
	block := ipBlock(ip)
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[block]
	if !ok {
		for l.lru.Len() >= l.max && l.lru.Len() > 0 {
			old := l.lru.Remove(l.lru.Back()).(*ipBucket)
			delete(l.buckets, old.block)
		}
		b = &ipBucket{block: block, tokens: l.burst, last: now}
		b.elem = l.lru.PushFront(b)
		l.buckets[block] = b
	} else {
		l.lru.MoveToFront(b.elem)
		if dt := now.Sub(b.last).Seconds(); dt > 0 {
			b.tokens = min(l.burst, b.tokens+dt*l.rate)
			b.last = now
		}
	}
	if b.tokens < 1 {
		wait := time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
		return &ErrRateLimited{RetryAfter: max(wait, time.Second)}
	}
	b.tokens--
	return nil
}
