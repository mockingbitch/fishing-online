package config

import (
	"log/slog"
	"strings"
	"testing"
)

const testTokenKey = "config-test-key-0123456789abcdef-xyz"

// env serves m; AUTH_TOKEN_KEY, unless m sets it (even to ""), is a valid key.
func env(m map[string]string) func(string) string {
	return func(k string) string {
		if v, ok := m[k]; ok {
			return v
		}
		if k == "AUTH_TOKEN_KEY" {
			return testTokenKey
		}
		return ""
	}
}

func TestAuthSettings(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db"}
	with := func(extra map[string]string) map[string]string {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	for _, key := range []string{"", "short", strings.Repeat("k", MinAuthTokenKeyBytes-1)} {
		if _, err := Load(env(with(map[string]string{"AUTH_TOKEN_KEY": key}))); err == nil || !strings.Contains(err.Error(), "AUTH_TOKEN_KEY") {
			t.Errorf("AUTH_TOKEN_KEY of %d bytes: %v, want an error naming it", len(key), err)
		} else if key != "" && strings.Contains(err.Error(), key) {
			t.Errorf("the key leaked into the error: %v", err)
		}
	}
	cfg, err := Load(env(base))
	if err != nil {
		t.Fatal(err)
	}
	if string(cfg.AuthTokenKey) != testTokenKey || !cfg.AuthCookieSecure || cfg.AuthLoginPairMax != 0 {
		t.Errorf("defaults: %+v", cfg)
	}
	cfg, err = Load(env(with(map[string]string{"AUTH_COOKIE_SECURE": "0", "AUTH_LOGIN_PAIR_MAX": "1000", "AUTH_REGISTER_PER_HOUR": "500"})))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AuthCookieSecure || cfg.AuthLoginPairMax != 1000 || cfg.AuthRegisterPerHour != 500 {
		t.Errorf("overrides: %+v", cfg)
	}
	// The public development key is refused unless cookies are plain-HTTP.
	for _, secure := range []string{"", "1", "true"} {
		_, err := Load(env(with(map[string]string{"AUTH_TOKEN_KEY": DevAuthTokenKey, "AUTH_COOKIE_SECURE": secure})))
		if err == nil || !strings.Contains(err.Error(), "development key") {
			t.Errorf("dev key with AUTH_COOKIE_SECURE=%q: %v, want a refusal", secure, err)
		}
	}
	if _, err := Load(env(with(map[string]string{"AUTH_TOKEN_KEY": DevAuthTokenKey, "AUTH_COOKIE_SECURE": "0"}))); err != nil {
		t.Errorf("dev key with plain-HTTP cookies: %v", err)
	}
	cfg, err = Load(env(with(map[string]string{"AUTH_IP_RATE_PER_SECOND": "0.5", "AUTH_IP_BURST": "7"})))
	if err != nil || cfg.AuthIPRatePerSecond != 0.5 || cfg.AuthIPBurst != 7 {
		t.Errorf("IP bucket settings: %+v %v", cfg, err)
	}
	for _, bad := range []map[string]string{{"AUTH_COOKIE_SECURE": "maybe"}, {"AUTH_LOGIN_IP_MAX": "0"}, {"AUTH_LOGIN_ACCOUNT_SLOW_AFTER": "x"},
		{"AUTH_IP_RATE_PER_SECOND": "0"}, {"AUTH_IP_RATE_PER_SECOND": "NaN"}, {"AUTH_IP_BURST": "-1"}} {
		if _, err := Load(env(with(bad))); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != ":8080" {
		t.Errorf("Addr = %q, want :8080", cfg.Addr)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want info", cfg.LogLevel)
	}
	if cfg.LogFormat != "text" {
		t.Errorf("LogFormat = %q, want text", cfg.LogFormat)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DATABASE_URL": "postgresql://u:p@db:5432/db",
		"SERVER_ADDR":  "127.0.0.1:9000",
		"LOG_LEVEL":    "debug",
		"LOG_FORMAT":   "JSON",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != "127.0.0.1:9000" || cfg.LogLevel != slog.LevelDebug || cfg.LogFormat != "json" {
		t.Errorf("unexpected config: %+v", cfg)
	}
}

func TestLoadErrors(t *testing.T) {
	const secret = "s3cret"
	cases := map[string]map[string]string{
		"missing database url": {},
		"wrong scheme":         {"DATABASE_URL": "mysql://u:" + secret + "@localhost/db"},
		"unparsable url":       {"DATABASE_URL": "postgres://u:" + secret + "@local host/%zz"},
		"bad log level":        {"DATABASE_URL": "postgres://localhost/db", "LOG_LEVEL": "loud"},
		"bad log format":       {"DATABASE_URL": "postgres://localhost/db", "LOG_FORMAT": "xml"},
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load(env(vars))
			if err == nil {
				t.Fatal("Load succeeded, want error")
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("error leaks the database password: %v", err)
			}
		})
	}
}

func TestLoadGameDefaultsAndOverrides(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.GameDataDir != "../../packages/game-data/data" {
		t.Errorf("GameDataDir = %q, want the path relative to services/server", cfg.GameDataDir)
	}
	if cfg.WSAllowedOrigins != "http://localhost:5173,http://127.0.0.1:5173" {
		t.Errorf("WSAllowedOrigins = %q, want only the Vite dev server", cfg.WSAllowedOrigins)
	}
	if string(cfg.WeatherSalt) != DevWeatherSalt {
		t.Errorf("WeatherSalt = %q, want the development default", cfg.WeatherSalt)
	}

	cfg, err = Load(env(map[string]string{
		"DATABASE_URL":       "postgres://u:p@localhost:5433/db",
		"GAME_DATA_DIR":      " /srv/game-data ",
		"WS_ALLOWED_ORIGINS": "https://play.example.com",
		"WEATHER_SALT":       " s3cret ",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if string(cfg.WeatherSalt) != "s3cret" {
		t.Errorf("WeatherSalt = %q", cfg.WeatherSalt)
	}
	if cfg.GameDataDir != "/srv/game-data" || cfg.WSAllowedOrigins != "https://play.example.com" {
		t.Errorf("unexpected config: %+v", cfg)
	}
}

func TestLoadWSMaxConnsPerIP(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db"}
	cfg, err := Load(env(base))
	if err != nil || cfg.WSMaxConnsPerIP != 16 {
		t.Fatalf("default: %d, %v; want 16", cfg.WSMaxConnsPerIP, err)
	}
	base["WS_MAX_CONNS_PER_IP"] = " 40 "
	if cfg, err = Load(env(base)); err != nil || cfg.WSMaxConnsPerIP != 40 {
		t.Fatalf("override: %d, %v; want 40", cfg.WSMaxConnsPerIP, err)
	}
	for _, bad := range []string{"0", "-1", "many", "1.5", "5000"} {
		base["WS_MAX_CONNS_PER_IP"] = bad
		if _, err := Load(env(base)); err == nil {
			t.Errorf("WS_MAX_CONNS_PER_IP=%q accepted", bad)
		}
	}
}

func TestLoadDatabaseOptional(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db"}
	cfg, err := Load(env(base))
	if err != nil || cfg.DatabaseOptional {
		t.Fatalf("default: %v, %v; the switch must be off unless set", cfg.DatabaseOptional, err)
	}
	for value, want := range map[string]bool{"1": true, "true": true, "TRUE": true, " 1 ": true, "0": false, "false": false} {
		base["DATABASE_OPTIONAL"] = value
		cfg, err := Load(env(base))
		if err != nil || cfg.DatabaseOptional != want {
			t.Errorf("DATABASE_OPTIONAL=%q: %v, %v; want %v", value, cfg.DatabaseOptional, err, want)
		}
	}
	for _, bad := range []string{"yes", "on", "2"} {
		base["DATABASE_OPTIONAL"] = bad
		if _, err := Load(env(base)); err == nil {
			t.Errorf("DATABASE_OPTIONAL=%q accepted", bad)
		}
	}
}

func TestLoadGameDataAllowFixture(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db"}
	cfg, err := Load(env(base))
	if err != nil || cfg.GameDataAllowFixture {
		t.Fatalf("default: %v, %v; fixture data must be refused unless allowed", cfg.GameDataAllowFixture, err)
	}
	for value, want := range map[string]bool{"1": true, "true": true, "TRUE": true, " 1 ": true, "0": false, "false": false, "": false} {
		base["GAME_DATA_ALLOW_FIXTURE"] = value
		cfg, err := Load(env(base))
		if err != nil || cfg.GameDataAllowFixture != want {
			t.Errorf("GAME_DATA_ALLOW_FIXTURE=%q: %v, %v; want %v", value, cfg.GameDataAllowFixture, err, want)
		}
	}
	for _, bad := range []string{"yes", "on", "2"} {
		base["GAME_DATA_ALLOW_FIXTURE"] = bad
		if _, err := Load(env(base)); err == nil {
			t.Errorf("GAME_DATA_ALLOW_FIXTURE=%q accepted", bad)
		}
	}
}
