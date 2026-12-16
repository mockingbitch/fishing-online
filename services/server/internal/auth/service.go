// Package auth is the account system: registration and login with a name
// and an argon2id-hashed password, an HMAC-signed session token in a
// cookie, the in-memory login limiter, and logout that ends every session
// of the account (docs/design/phase-4-multiplayer.md section 2).
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/unicode/norm"

	"github.com/ufj/server/internal/names"
	"github.com/ufj/server/internal/ratelimit"
	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"
)

// User is an account as the game sees it.
type User = store.User

// Store is what the service needs from the database. *store.Store
// implements it.
type Store interface {
	CreateUser(ctx context.Context, username, displayName, hash string) (User, error) // store.ErrUsernameTaken on 23505
	UserByUsername(ctx context.Context, username string) (User, string, error)        // store.ErrNotFound
	UserByID(ctx context.Context, id uuid.UUID) (User, error)                         // store.ErrNotFound
	BumpEpoch(ctx context.Context, id uuid.UUID, expect int32) (int32, bool, error)   // false: epoch already moved
}

// Revoker ends the live connections of an account. The WebSocket handler
// implements it; MinEpoch is the lowest epoch it still admits.
type Revoker interface {
	Revoke(userID uuid.UUID, epoch int32)
	MinEpoch(userID uuid.UUID) int32
	// RaiseMinEpoch raises the lowest admitted epoch without closing any
	// connection: LoadUser calls it when the database shows that a cookie's
	// epoch is no longer the account's, so every older cookie of that
	// account is refused in memory from then on (after a restart the
	// process knows no revocation until it meets one). Connections of the
	// current epoch are not affected.
	RaiseMinEpoch(userID uuid.UUID, epoch int32)
}

// Errors. The HTTP layer maps them to status codes.
var (
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrUsernameTaken      = errors.New("auth: username taken")
	ErrInvalidUsername    = errors.New("auth: invalid username")
	ErrInvalidPassword    = errors.New("auth: invalid password")
	ErrInvalidDisplayName = errors.New("auth: invalid display name")
	// ErrBusy: no hash slot freed up in time (503).
	ErrBusy = errors.New("auth: too many password hashes in progress")
	// ErrUnavailable: the database failed (503).
	ErrUnavailable = errors.New("auth: account store unavailable")
	// ErrRevoked: the token is well signed but no longer valid (logged out,
	// account gone) (401).
	ErrRevoked = errors.New("auth: session revoked")
	// ErrInvalidToken: missing, malformed, forged or expired token (401).
	ErrInvalidToken = errors.New("auth: invalid session token")
)

// ErrRateLimited is returned while a limiter rule blocks the request (429).
type ErrRateLimited struct{ RetryAfter time.Duration }

func (e *ErrRateLimited) Error() string {
	return fmt.Sprintf("auth: rate limited, retry after %s", e.RetryAfter)
}

// Config is the setup of the service.
type Config struct {
	// TokenKey signs session tokens (AUTH_TOKEN_KEY), at least 32 bytes.
	TokenKey []byte
	Limits   LimiterConfig
	// HashConcurrency and HashWait bound argon2id work: at most 4 at once,
	// and a request waits at most 2 s for a slot before getting 503.
	HashConcurrency int
	HashWait        time.Duration
	// DBTimeout bounds each database call (2 s).
	DBTimeout time.Duration
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// DefaultConfig returns the production setup for a key.
func DefaultConfig(key []byte) Config {
	return Config{TokenKey: key, Limits: DefaultLimiterConfig(), HashConcurrency: 4, HashWait: 2 * time.Second, DBTimeout: 2 * time.Second}
}

// Service implements registration, login, logout and token checks.
type Service struct {
	cfg     Config
	store   Store
	limiter *Limiter
	ipLimit *IPLimiter
	// accountLimit is the bucket per account of the cookie endpoints.
	accountLimit *ratelimit.Buckets
	gate         *hashGate
	logger       *slog.Logger
	now          func() time.Time

	// hash and verify are HashPassword and VerifyPassword; tests replace
	// them to count or slow down hashing.
	hash   func(pw string) (string, error)
	verify func(encoded, pw string) (bool, error)
	// dummyHash is verified against when the username does not exist, so
	// both cases cost one hash.
	dummyOnce sync.Once
	dummyHash string

	mu      sync.Mutex
	revoker Revoker
}

// NewService checks the config and returns the service.
func NewService(st Store, cfg Config, logger *slog.Logger) (*Service, error) {
	if len(cfg.TokenKey) < MinTokenKeyBytes {
		return nil, fmt.Errorf("auth: token key must be at least %d bytes", MinTokenKeyBytes)
	}
	if cfg.HashConcurrency < 1 {
		cfg.HashConcurrency = 1
	}
	if cfg.DBTimeout <= 0 {
		cfg.DBTimeout = 2 * time.Second
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Service{
		cfg:          cfg,
		store:        st,
		limiter:      NewLimiter(cfg.Limits, logger),
		ipLimit:      NewIPLimiter(cfg.Limits),
		accountLimit: ratelimit.New(cfg.Limits.AccountRate, cfg.Limits.AccountBurst, cfg.Limits.MaxAccountBuckets),
		gate:         newHashGate(cfg.HashConcurrency, cfg.HashWait),
		logger:       logger,
		now:          now,
		hash:         HashPassword,
		verify:       VerifyPassword,
	}, nil
}

// SetRevoker connects the WebSocket handler. Call before serving.
func (s *Service) SetRevoker(r Revoker) {
	s.mu.Lock()
	s.revoker = r
	s.mu.Unlock()
}

func (s *Service) getRevoker() Revoker {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revoker
}

// Limiter exposes the limiter, for tests and metrics.
func (s *Service) Limiter() *Limiter { return s.limiter }

// AllowRequest is the cheap per-IP-block rate limit in front of login and
// registration; it runs before anything touches the limiter's key tables or
// the database. Cookie endpoints do not use it. ErrRateLimited when the block's bucket is empty.
func (s *Service) AllowRequest(ip string) error {
	return s.ipLimit.Allow(ip, s.now())
}

// Kinds of cookie request with a bucket of their own (AllowCookie): reads
// cannot starve a logout and the other way round.
const (
	CookieRead   = "read"   // /auth/me, /me/catches, /me/journal
	CookieLogout = "logout" // /auth/logout
)

// AllowCookie is the rate limit of the cookie endpoints that reach the
// database (security review S5). It checks the cookie's signature and
// expiry (ErrInvalidToken), refuses an epoch the process already knows is
// revoked (ErrRevoked, no database), then takes a token from the bucket of
// (kind, account, epoch) (ErrRateLimited).
//
// The bucket is keyed by the cookie's epoch, not by the account alone: a
// logged-out cookie keeps a valid signature for up to 30 days, and whoever
// holds one must not be able to spend the live session's tokens (review
// round 2026-12-16, MAJOR 3). A revoked cookie the process does not know
// about (after a restart) costs one database lookup: LoadUser then raises
// the account's minimum epoch in memory (Revoker.RaiseMinEpoch), and every
// older cookie of the account is refused here from then on.
func (s *Service) AllowCookie(cookie, kind string) error {
	id, epoch, err := s.Verify(cookie, s.now())
	if err != nil {
		return err
	}
	if r := s.getRevoker(); r != nil && epoch < r.MinEpoch(id) {
		return ErrRevoked
	}
	key := kind + ":" + id.String() + ":" + strconv.Itoa(int(epoch))
	if wait, ok := s.accountLimit.Allow(key, s.now()); !ok {
		return &ErrRateLimited{RetryAfter: wait}
	}
	return nil
}

var usernameRE = regexp.MustCompile(`^[a-z][a-z0-9_]{2,19}$`)

// NormalizeUsername trims, applies NFC and lower-cases. ok is false when
// the result does not match ^[a-z][a-z0-9_]{2,19}$.
func NormalizeUsername(raw string) (string, bool) {
	if len(raw) > 256 {
		return "", false
	}
	u := strings.ToLower(norm.NFC.String(strings.TrimSpace(raw)))
	return u, usernameRE.MatchString(u)
}

// withHash runs fn holding one of the process-wide hash slots.
func (s *Service) withHash(ctx context.Context, fn func()) error {
	leave, err := s.gate.enter(ctx)
	if err != nil {
		return err
	}
	defer leave()
	fn()
	return nil
}

func (s *Service) dbCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, s.cfg.DBTimeout)
}

// SessionToken signs a session token for an account at its current epoch.
// The service calls it after a successful login or registration; tests use
// it to skip the password hash. It must never be given an account that was
// not authenticated.
func (s *Service) SessionToken(u User) string {
	return signToken(s.cfg.TokenKey, u.ID, u.Epoch, s.now().Add(TokenTTL))
}

// Register creates an account and returns it with a session token.
func (s *Service) Register(ctx context.Context, username, password, displayName, ip string) (User, string, error) {
	username, ok := NormalizeUsername(username)
	if !ok {
		return User{}, "", ErrInvalidUsername
	}
	pw, ok := normalizePassword(password)
	if !ok || strings.ToLower(pw) == username {
		return User{}, "", ErrInvalidPassword
	}
	name, ok := names.NormalizeDisplayName(displayName)
	if !ok {
		return User{}, "", ErrInvalidDisplayName
	}
	attempt, err := s.limiter.BeginRegister(ip, s.now())
	if err != nil {
		return User{}, "", err
	}
	defer attempt.Fail()

	var hash string
	var hashErr error
	if err := s.withHash(ctx, func() { hash, hashErr = s.hash(pw) }); err != nil {
		return User{}, "", err
	}
	if hashErr != nil {
		s.logger.Error("hash password", "err", hashErr)
		return User{}, "", ErrUnavailable
	}
	dctx, cancel := s.dbCtx(ctx)
	defer cancel()
	u, err := s.store.CreateUser(dctx, username, name, hash)
	if errors.Is(err, store.ErrUsernameTaken) {
		return User{}, "", ErrUsernameTaken
	}
	if err != nil {
		s.logger.Error("create user", "err", err)
		return User{}, "", ErrUnavailable
	}
	attempt.Succeed(s.now())
	s.logger.Info("account registered", "user_id", u.ID.String())
	return u, s.SessionToken(u), nil
}

func (s *Service) dummy() string {
	s.dummyOnce.Do(func() {
		h, err := s.hash("not a password of anyone")
		if err != nil {
			s.logger.Error("dummy hash", "err", err)
		}
		s.dummyHash = h
	})
	return s.dummyHash
}

// Login checks a name and password and returns a session token. A wrong
// name and a wrong password give the same error after the same work.
func (s *Service) Login(ctx context.Context, username, password, ip string) (User, string, error) {
	username, validName := NormalizeUsername(username)
	pw, validPw := normalizePassword(password)
	if !validName {
		// No account can have this name, and the rule is public, so a fast
		// answer reveals nothing. It costs no hash (a flood of junk names
		// must not take the hash slots from real logins) and creates no
		// limiter key (nor fill the tables). A well-formed name that does not
		// exist still goes through the database and the dummy hash below.
		return User{}, "", ErrInvalidCredentials
	}
	attempt, err := s.limiter.BeginLogin(username, ip, s.now())
	if err != nil {
		return User{}, "", err
	}
	defer attempt.Fail()

	var (
		u    User
		hash string
	)
	if validPw {
		dctx, cancel := s.dbCtx(ctx)
		u, hash, err = s.store.UserByUsername(dctx, username)
		cancel()
		switch {
		case errors.Is(err, store.ErrNotFound):
			hash = ""
		case err != nil:
			attempt.Cancel(false) // an outage is not a guess

			s.logger.Error("load user for login", "err", err)
			return User{}, "", ErrUnavailable
		}
	}
	if !validPw {
		// Too short, too long or not UTF-8 can never match: no hashing.
		return User{}, "", ErrInvalidCredentials
	}
	target := hash
	if target == "" {
		target = s.dummy()
	}
	var match bool
	var verifyErr error
	if err := s.withHash(ctx, func() { match, verifyErr = s.verify(target, pw) }); err != nil {
		attempt.Cancel(true) // busy: still a try of this name from this block
		return User{}, "", err
	}
	if verifyErr != nil {
		if hash != "" {
			s.logger.Error("verify password", "err", verifyErr, "user_id", u.ID.String())
		}
		return User{}, "", ErrInvalidCredentials
	}
	if hash == "" || !match {
		return User{}, "", ErrInvalidCredentials
	}
	attempt.Succeed(s.now())
	return u, s.SessionToken(u), nil
}

// Verify checks the token's signature and expiry only; no database.
func (s *Service) Verify(cookie string, now time.Time) (uuid.UUID, int32, error) {
	return parseToken(s.cfg.TokenKey, cookie, now)
}

// LoadUser reads the account of a verified token and checks its epoch:
// ErrRevoked when the account is gone or the epoch moved, ErrUnavailable
// on a database error.
func (s *Service) LoadUser(ctx context.Context, id uuid.UUID, epoch int32) (User, error) {
	dctx, cancel := s.dbCtx(ctx)
	defer cancel()
	u, err := s.store.UserByID(dctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return User{}, ErrRevoked
	}
	if err != nil {
		s.logger.Error("load user", "err", err)
		return User{}, ErrUnavailable
	}
	if u.Epoch != epoch {
		// Remember what the database said: the next cookie of an older
		// epoch is refused without a lookup (AllowCookie, wsapi). Without
		// this, every old cookie of an account would get its own bucket
		// of lookups after a restart (review round 3, 2026-12-16).
		if r := s.getRevoker(); r != nil && u.Epoch > epoch {
			r.RaiseMinEpoch(id, u.Epoch)
		}
		return User{}, ErrRevoked
	}
	return u, nil
}

// Authenticate is Verify, then the account from the database, then the
// epoch: equal to the account's and not below the revoker's minimum.
func (s *Service) Authenticate(ctx context.Context, cookie string) (User, error) {
	id, epoch, err := s.Verify(cookie, s.now())
	if err != nil {
		return User{}, err
	}
	u, err := s.LoadUser(ctx, id, epoch)
	if err != nil {
		return User{}, err
	}
	if r := s.getRevoker(); r != nil && epoch < r.MinEpoch(id) {
		return User{}, ErrRevoked
	}
	return u, nil
}

// Logout ends every session of the cookie's account: the epoch moves on
// only if it is still the cookie's (so a revoked cookie cannot log the
// owner out again), then every live connection is closed.
func (s *Service) Logout(ctx context.Context, cookie string) error {
	u, err := s.Authenticate(ctx, cookie)
	if err != nil {
		return err
	}
	dctx, cancel := s.dbCtx(ctx)
	defer cancel()
	epoch, ok, err := s.store.BumpEpoch(dctx, u.ID, u.Epoch)
	if err != nil {
		s.logger.Error("bump session epoch", "err", err, "user_id", u.ID.String())
		return ErrUnavailable
	}
	if !ok {
		return ErrRevoked
	}
	if r := s.getRevoker(); r != nil {
		r.Revoke(u.ID, epoch)
	}
	s.logger.Info("account logged out", "user_id", u.ID.String(), "epoch", epoch)
	return nil
}
