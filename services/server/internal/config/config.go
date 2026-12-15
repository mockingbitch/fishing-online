// Package config reads the server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
)

// Config is the full runtime configuration of the server process.
type Config struct {
	// Addr is the TCP listen address of the HTTP server (SERVER_ADDR).
	Addr string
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
	WSAllowedOrigins string
	// WSMaxConnsPerIP is the largest number of open /ws connections from
	// one remote address (WS_MAX_CONNS_PER_IP).
	WSMaxConnsPerIP int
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

	// AuthTokenKey signs session cookies (AUTH_TOKEN_KEY, required, at
	// least MinAuthTokenKeyBytes bytes). Anyone who has it can forge a
	// session for every account.
	AuthTokenKey []byte
	// AuthCookieSecure sets the Secure attribute of the session cookie
	// (AUTH_COOKIE_SECURE, default on). Development over plain HTTP turns
	// it off.
	AuthCookieSecure bool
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
}

// DevAuthTokenKey is the public development key of the Makefile and
// .env.example. A server that sends Secure cookies (i.e. is not plain-HTTP
// development) refuses to start with it: anyone could forge sessions.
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
)

// Load builds a Config from getenv, which has the signature of os.Getenv.
// DATABASE_URL has no default on purpose: a server that silently falls back
// to development credentials is worse than one that refuses to start.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Addr:        valueOr(getenv("SERVER_ADDR"), defaultAddr),
		DatabaseURL: strings.TrimSpace(getenv("DATABASE_URL")),
		LogFormat:   strings.ToLower(valueOr(getenv("LOG_FORMAT"), defaultLogFormat)),

		GameDataDir:      valueOr(getenv("GAME_DATA_DIR"), defaultGameDataDir),
		WSAllowedOrigins: valueOr(getenv("WS_ALLOWED_ORIGINS"), defaultWSAllowedOrigins),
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

	perIP := valueOr(getenv("WS_MAX_CONNS_PER_IP"), defaultWSMaxConnsPerIP)
	cfg.WSMaxConnsPerIP, err = strconv.Atoi(perIP)
	if err != nil || cfg.WSMaxConnsPerIP < 1 || cfg.WSMaxConnsPerIP > 1024 {
		return Config{}, fmt.Errorf("WS_MAX_CONNS_PER_IP %q is not an integer in [1, 1024]", perIP)
	}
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
	if key == DevAuthTokenKey && cfg.AuthCookieSecure {
		return Config{}, errors.New("AUTH_TOKEN_KEY is the public development key while AUTH_COOKIE_SECURE is on: " +
			"set a secret key of your own (development over plain HTTP sets AUTH_COOKIE_SECURE=0)")
	}
	for _, lim := range []struct {
		env string
		dst *int
	}{
		{"AUTH_IP_BURST", &cfg.AuthIPBurst},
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
	if raw := strings.TrimSpace(getenv("AUTH_IP_RATE_PER_SECOND")); raw != "" {
		r, err := strconv.ParseFloat(raw, 64)
		if err != nil || !(r >= 0.01 && r <= 1_000_000) {
			return Config{}, fmt.Errorf("AUTH_IP_RATE_PER_SECOND %q is not a number in [0.01, 1000000]", raw)
		}
		cfg.AuthIPRatePerSecond = r
	}
	return cfg, nil
}

func valueOr(v, fallback string) string {
	if v = strings.TrimSpace(v); v == "" {
		return fallback
	}
	return v
}
