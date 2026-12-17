// Package config reads the server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ufj/server/internal/clientip"
	"github.com/ufj/server/internal/gamedata"
)

// Config is the full runtime configuration of the server process.
type Config struct {
	// Addr is the TCP listen address of the HTTP server (SERVER_ADDR).
	Addr string
	// MetricsAddr is the listen address of the Prometheus endpoint
	// GET /metrics (METRICS_ADDR). Empty (the default) turns it off. It is
	// a listener of its own, never the game port: nginx never proxies to it
	// (docs/design/phase-7-monitoring.md section 2.5). On a host use a
	// loopback address (127.0.0.1:9464); in a container ":9464" without
	// publishing the port.
	MetricsAddr string
	// DatabaseURL is the PostgreSQL connection URL (DATABASE_URL).
	DatabaseURL string
	// LogLevel is the minimum level that gets logged (LOG_LEVEL).
	LogLevel slog.Level
	// LogFormat is "text" or "json" (LOG_FORMAT).
	LogFormat string
	// GameDataDir is the directory holding zones.json and the other game
	// data files (GAME_DATA_DIR).
	GameDataDir string
	// WSAllowedOrigins is a comma-separated list of browser origins that may
	// open the /ws WebSocket, besides the server's own origin
	// (WS_ALLOWED_ORIGINS). The format is checked by wsapi.ParseOrigins.
	// Required when AUTH_COOKIE_SECURE is on (a deployment); the Vite dev
	// server is the default only with plain-HTTP cookies (development).
	WSAllowedOrigins string
	// WSMaxConnsPerIP is the largest number of open /ws connections from
	// one remote address (WS_MAX_CONNS_PER_IP).
	WSMaxConnsPerIP int
	// WSMaxConnections bounds open /ws sockets of the whole server
	// (WS_MAX_CONNECTIONS, default 128).
	WSMaxConnections int
	// WSMaxConnsPerAccount bounds open /ws sockets of one account
	// (WS_MAX_CONNS_PER_ACCOUNT, default 2).
	WSMaxConnsPerAccount int
	// Handshake buckets of /ws per address and per account; zero keeps the
	// wsapi default (2/s burst 30; 0.5/s burst 10). Assumptions, see
	// wsapi.Config.
	WSHandshakeIPRate       float64 // WS_HANDSHAKE_IP_RATE_PER_SECOND
	WSHandshakeIPBurst      int     // WS_HANDSHAKE_IP_BURST
	WSHandshakeAccountRate  float64 // WS_HANDSHAKE_ACCOUNT_RATE_PER_SECOND
	WSHandshakeAccountBurst int     // WS_HANDSHAKE_ACCOUNT_BURST
	// TrustedProxies are the reverse proxies whose X-Forwarded-For is
	// believed (TRUSTED_PROXIES, comma-separated CIDRs, see
	// clientip.ParsePrefixes). Empty: trust nobody, every limit counts the
	// TCP peer.
	TrustedProxies []netip.Prefix
	// WeatherSalt keys the weather of every zone (WEATHER_SALT; default
	// DevWeatherSalt). See DevWeatherSalt for why a public default is fine
	// for now.
	WeatherSalt []byte
	// DatabaseOptional lets the server start although the database cannot
	// be reached (DATABASE_OPTIONAL). Development only; off by default.
	DatabaseOptional bool
	// GameDataAllowFixture lets the server start on game data marked as a
	// fixture (GAME_DATA_ALLOW_FIXTURE; gamedata.FixtureMarkerFile).
	// Development only; off by default, set only on the command line of the
	// Makefile's fixture targets.
	GameDataAllowFixture bool
	// GameDataExpectedSHA256 pins the game data hash the server must load
	// (GAME_DATA_EXPECTED_SHA256, 64 characters of lowercase hex). A
	// release sets it to the client build's dist/game-data.sha256, so a
	// server started with other data refuses to start instead of refusing
	// every join (docs/deployment/README.md, "Phát hành"). Empty: no check
	// (development).
	GameDataExpectedSHA256 string

	// AuthTokenKey signs session cookies (AUTH_TOKEN_KEY, required, at
	// least MinAuthTokenKeyBytes bytes). Anyone who has it can forge a
	// session for every account.
	AuthTokenKey []byte
	// AuthCookieSecure sets the Secure attribute of the session cookie
	// (AUTH_COOKIE_SECURE, default on). Development over plain HTTP turns
	// it off. It is also what tells a deployment from development: with
	// it on, WS_ALLOWED_ORIGINS has no default and the public development
	// key is refused.
	AuthCookieSecure bool
	// AuthAllowDevKey lets the public development key through
	// (AUTH_ALLOW_DEV_KEY). Development only; the Makefile's server targets
	// set it on their command line, nothing else does.
	AuthAllowDevKey bool
	// Login and registration limits (docs/design/phase-4-multiplayer.md
	// section 2.4); zero keeps the design's default.
	AuthLoginPairMax            int // AUTH_LOGIN_PAIR_MAX (5)
	AuthLoginIPMax              int // AUTH_LOGIN_IP_MAX (50)
	AuthLoginAccountSlowAfter   int // AUTH_LOGIN_ACCOUNT_SLOW_AFTER (10)
	AuthRegisterPerHour         int // AUTH_REGISTER_PER_HOUR (5)
	AuthRegisterAttemptsPerHour int // AUTH_REGISTER_ATTEMPTS_PER_HOUR (20)
	// Token bucket per IP block in front of every /api/v1/auth/* request;
	// zero keeps the default (2 per second, burst 20).
	AuthIPRatePerSecond float64 // AUTH_IP_RATE_PER_SECOND
	AuthIPBurst         int     // AUTH_IP_BURST
	// Token bucket per account in front of the cookie endpoints that read
	// the database (/auth/me, /me/catches, /me/journal); zero keeps the
	// default (1 per second, burst 30; an assumption, see
	// auth.LimiterConfig).
	AuthAccountRatePerSecond float64 // AUTH_ACCOUNT_RATE_PER_SECOND
	AuthAccountBurst         int     // AUTH_ACCOUNT_BURST

	// PlaytestRecordDir turns on the playtest recorder (internal/playtest,
	// PLAYTEST_RECORD_DIR): every room writes its fishing events as JSON
	// lines under this absolute directory. Empty (the default) is off. A
	// playtest tool, never a deployment's: refused with AUTH_COOKIE_SECURE.
	PlaytestRecordDir string
}

// DevAuthTokenKey is the public development key of the Makefile and
// .env.example. Anyone could forge sessions with it, so the server accepts
// it only for development: with AUTH_COOKIE_SECURE=0 and the explicit
// AUTH_ALLOW_DEV_KEY=1 (security review S4). A loopback listen address is
// no sign of development: production behind nginx on the same host
// listens on 127.0.0.1 too.
const DevAuthTokenKey = "dev-only-session-key-never-use-in-production-0123"

// DevWeatherSalt is the default WEATHER_SALT, kept in the repository on
// purpose (docs/design/phase-6-day-night-weather.md, product decision 3):
// in v1 the weather does not affect fish, so knowing the weather ahead is
// worth nothing. Once the weather affects fish the salt must become a secret
// and this default must go (recorded in docs/content/backlog.md).
const DevWeatherSalt = "ufj-weather-v1-public-salt"

// MinAuthTokenKeyBytes is the shortest AUTH_TOKEN_KEY accepted.
const MinAuthTokenKeyBytes = 32

const (
	defaultAddr      = ":8080"
	defaultLogLevel  = "info"
	defaultLogFormat = "text"
	// defaultGameDataDir works when the server is started from
	// services/server, which is what `make server` and `go run ./cmd/server`
	// do.
	defaultGameDataDir = "../../packages/game-data/data"
	// defaultWSAllowedOrigins is the Vite dev server, which proxies /ws here.
	// A deployment must set its real origin; nothing wider is allowed by
	// default.
	// defaultWSMaxConnsPerIP leaves room for local multi-tab testing, where
	// every tab reaches the server from 127.0.0.1 through the Vite proxy.
	defaultWSMaxConnsPerIP  = "16"
	defaultWSAllowedOrigins = "http://localhost:5173,http://127.0.0.1:5173"
	// defaultWSMaxConnections and defaultWSMaxConnsPerAccount match
	// wsapi.DefaultMaxConnections and wsapi.DefaultMaxConnsPerAccount.
	defaultWSMaxConnections     = "128"
	defaultWSMaxConnsPerAccount = "2"
)

// Load builds a Config from getenv, which has the signature of os.Getenv.
// DATABASE_URL has no default on purpose: a server that silently falls back
// to development credentials is worse than one that refuses to start.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Addr:        valueOr(getenv("SERVER_ADDR"), defaultAddr),
		MetricsAddr: strings.TrimSpace(getenv("METRICS_ADDR")),
		DatabaseURL: strings.TrimSpace(getenv("DATABASE_URL")),
		LogFormat:   strings.ToLower(valueOr(getenv("LOG_FORMAT"), defaultLogFormat)),

		GameDataDir:      valueOr(getenv("GAME_DATA_DIR"), defaultGameDataDir),
		WSAllowedOrigins: strings.TrimSpace(getenv("WS_ALLOWED_ORIGINS")),
		WeatherSalt:      []byte(valueOr(getenv("WEATHER_SALT"), DevWeatherSalt)),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required (see .env.example)")
	}
	// The URL is not echoed in errors because it carries the password.
	u, err := url.Parse(cfg.DatabaseURL)
	if err != nil {
		return Config{}, errors.New("DATABASE_URL is not a valid URL")
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return Config{}, errors.New("DATABASE_URL must use the postgres:// scheme")
	}

	level := valueOr(getenv("LOG_LEVEL"), defaultLogLevel)
	if err := cfg.LogLevel.UnmarshalText([]byte(level)); err != nil {
		return Config{}, fmt.Errorf("LOG_LEVEL %q is not one of debug, info, warn, error", level)
	}
	switch optional := strings.ToLower(strings.TrimSpace(getenv("DATABASE_OPTIONAL"))); optional {
	case "", "0", "false":
	case "1", "true":
		cfg.DatabaseOptional = true
	default:
		return Config{}, fmt.Errorf("DATABASE_OPTIONAL %q is not one of 1, true, 0, false", optional)
	}
	switch allow := strings.ToLower(strings.TrimSpace(getenv("GAME_DATA_ALLOW_FIXTURE"))); allow {
	case "", "0", "false":
	case "1", "true":
		cfg.GameDataAllowFixture = true
	default:
		return Config{}, fmt.Errorf("GAME_DATA_ALLOW_FIXTURE %q is not one of 1, true, 0, false", allow)
	}

	// The value is not secret: it is echoed so a typo is easy to spot.
	if expected := strings.TrimSpace(getenv("GAME_DATA_EXPECTED_SHA256")); expected != "" {
		if !gamedata.ValidHash(expected) {
			return Config{}, fmt.Errorf("GAME_DATA_EXPECTED_SHA256 %q is not 64 characters of lowercase hex "+
				"(the content of the client build's dist/game-data.sha256)", expected)
		}
		cfg.GameDataExpectedSHA256 = expected
	}

	perIP := valueOr(getenv("WS_MAX_CONNS_PER_IP"), defaultWSMaxConnsPerIP)
	cfg.WSMaxConnsPerIP, err = strconv.Atoi(perIP)
	if err != nil || cfg.WSMaxConnsPerIP < 1 || cfg.WSMaxConnsPerIP > 1024 {
		return Config{}, fmt.Errorf("WS_MAX_CONNS_PER_IP %q is not an integer in [1, 1024]", perIP)
	}
	for _, lim := range []struct {
		env, value string
		max        int
		dst        *int
	}{
		{"WS_MAX_CONNECTIONS", defaultWSMaxConnections, 100_000, &cfg.WSMaxConnections},
		{"WS_MAX_CONNS_PER_ACCOUNT", defaultWSMaxConnsPerAccount, 64, &cfg.WSMaxConnsPerAccount},
	} {
		raw := valueOr(getenv(lim.env), lim.value)
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > lim.max {
			return Config{}, fmt.Errorf("%s %q is not an integer in [1, %d]", lim.env, raw, lim.max)
		}
		*lim.dst = n
	}
	if cfg.MetricsAddr != "" {
		if err := checkListenAddr(cfg.MetricsAddr); err != nil {
			return Config{}, fmt.Errorf("METRICS_ADDR %q: %w", cfg.MetricsAddr, err)
		}
		// Port 0 (tests: any free port) gives two different ports anyway.
		if _, port, _ := net.SplitHostPort(cfg.MetricsAddr); cfg.MetricsAddr == cfg.Addr && port != "0" {
			return Config{}, fmt.Errorf("METRICS_ADDR %q must differ from SERVER_ADDR: metrics are never served on the game port", cfg.MetricsAddr)
		}
	}
	trusted, err := clientip.ParsePrefixes(getenv("TRUSTED_PROXIES"))
	if err != nil {
		return Config{}, fmt.Errorf("TRUSTED_PROXIES: %w", err)
	}
	cfg.TrustedProxies = trusted
	if cfg.LogFormat != "text" && cfg.LogFormat != "json" {
		return Config{}, fmt.Errorf("LOG_FORMAT %q is not one of text, json", cfg.LogFormat)
	}

	// The key is not echoed in errors.
	key := getenv("AUTH_TOKEN_KEY")
	if len(key) < MinAuthTokenKeyBytes {
		return Config{}, fmt.Errorf("AUTH_TOKEN_KEY is required and must be at least %d bytes (see .env.example)", MinAuthTokenKeyBytes)
	}
	cfg.AuthTokenKey = []byte(key)
	switch secure := strings.ToLower(strings.TrimSpace(getenv("AUTH_COOKIE_SECURE"))); secure {
	case "", "1", "true":
		cfg.AuthCookieSecure = true
	case "0", "false":
	default:
		return Config{}, fmt.Errorf("AUTH_COOKIE_SECURE %q is not one of 1, true, 0, false", secure)
	}
	switch allow := strings.ToLower(strings.TrimSpace(getenv("AUTH_ALLOW_DEV_KEY"))); allow {
	case "", "0", "false":
	case "1", "true":
		cfg.AuthAllowDevKey = true
	default:
		return Config{}, fmt.Errorf("AUTH_ALLOW_DEV_KEY %q is not one of 1, true, 0, false", allow)
	}
	if key == DevAuthTokenKey {
		if cfg.AuthCookieSecure {
			return Config{}, errors.New("AUTH_TOKEN_KEY is the public development key while AUTH_COOKIE_SECURE is on: " +
				"set a secret key of your own (development over plain HTTP sets AUTH_COOKIE_SECURE=0)")
		}
		if !cfg.AuthAllowDevKey {
			return Config{}, errors.New("AUTH_TOKEN_KEY is the public development key: set a secret key of your own " +
				"(e.g. openssl rand -base64 48); development runs through make server, which sets AUTH_ALLOW_DEV_KEY=1")
		}
	}
	// Production (Secure cookies) has no default origin: a forgotten
	// setting must not leave the Vite dev server's origins allowed.
	if cfg.WSAllowedOrigins == "" {
		if cfg.AuthCookieSecure {
			return Config{}, errors.New("WS_ALLOWED_ORIGINS is required when AUTH_COOKIE_SECURE is on: " +
				"set the browser origin(s) of the game, e.g. https://play.example.com " +
				"(development over plain HTTP sets AUTH_COOKIE_SECURE=0 and gets the Vite dev server by default)")
		}
		cfg.WSAllowedOrigins = defaultWSAllowedOrigins
	}
	// The recorder writes account ids and positions to local files for a
	// playtest; a deployment (Secure cookies) must not run it, like the
	// public development key.
	if dir := strings.TrimSpace(getenv("PLAYTEST_RECORD_DIR")); dir != "" {
		if cfg.AuthCookieSecure {
			return Config{}, errors.New("PLAYTEST_RECORD_DIR is set while AUTH_COOKIE_SECURE is on: the playtest recorder is a " +
				"development and playtest tool, never a deployment's (development over plain HTTP sets AUTH_COOKIE_SECURE=0)")
		}
		if !filepath.IsAbs(dir) {
			return Config{}, fmt.Errorf("PLAYTEST_RECORD_DIR %q is not an absolute path", dir)
		}
		cfg.PlaytestRecordDir = filepath.Clean(dir)
	}
	for _, lim := range []struct {
		env string
		dst *int
	}{
		{"AUTH_IP_BURST", &cfg.AuthIPBurst},
		{"AUTH_ACCOUNT_BURST", &cfg.AuthAccountBurst},
		{"WS_HANDSHAKE_IP_BURST", &cfg.WSHandshakeIPBurst},
		{"WS_HANDSHAKE_ACCOUNT_BURST", &cfg.WSHandshakeAccountBurst},
		{"AUTH_LOGIN_PAIR_MAX", &cfg.AuthLoginPairMax},
		{"AUTH_LOGIN_IP_MAX", &cfg.AuthLoginIPMax},
		{"AUTH_LOGIN_ACCOUNT_SLOW_AFTER", &cfg.AuthLoginAccountSlowAfter},
		{"AUTH_REGISTER_PER_HOUR", &cfg.AuthRegisterPerHour},
		{"AUTH_REGISTER_ATTEMPTS_PER_HOUR", &cfg.AuthRegisterAttemptsPerHour},
	} {
		raw := strings.TrimSpace(getenv(lim.env))
		if raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 1_000_000 {
			return Config{}, fmt.Errorf("%s %q is not an integer in [1, 1000000]", lim.env, raw)
		}
		*lim.dst = n
	}
	for _, rate := range []struct {
		env string
		dst *float64
	}{
		{"AUTH_IP_RATE_PER_SECOND", &cfg.AuthIPRatePerSecond},
		{"AUTH_ACCOUNT_RATE_PER_SECOND", &cfg.AuthAccountRatePerSecond},
		{"WS_HANDSHAKE_IP_RATE_PER_SECOND", &cfg.WSHandshakeIPRate},
		{"WS_HANDSHAKE_ACCOUNT_RATE_PER_SECOND", &cfg.WSHandshakeAccountRate},
	} {
		raw := strings.TrimSpace(getenv(rate.env))
		if raw == "" {
			continue
		}
		r, err := strconv.ParseFloat(raw, 64)
		if err != nil || !(r >= 0.01 && r <= 1_000_000) {
			return Config{}, fmt.Errorf("%s %q is not a number in [0.01, 1000000]", rate.env, raw)
		}
		*rate.dst = r
	}
	return cfg, nil
}

// checkListenAddr accepts "host:port" or ":port" with a numeric port.
func checkListenAddr(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return errors.New("not host:port (e.g. 127.0.0.1:9464, or :9464 inside a container)")
	}
	if n, err := strconv.Atoi(port); err != nil || n < 0 || n > 65535 {
		return errors.New("the port must be a number in [0, 65535]")
	}
	return nil
}

func valueOr(v, fallback string) string {
	if v = strings.TrimSpace(v); v == "" {
		return fallback
	}
	return v
}
