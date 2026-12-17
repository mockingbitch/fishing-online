package config

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const testTokenKey = "config-test-key-0123456789abcdef-xyz"

const testOrigins = "https://play.example.com"

// env serves m; AUTH_TOKEN_KEY, unless m sets it (even to ""), is a valid
// key, and WS_ALLOWED_ORIGINS a valid list (required with Secure cookies).
func env(m map[string]string) func(string) string {
	return func(k string) string {
		if v, ok := m[k]; ok {
			return v
		}
		switch k {
		case "AUTH_TOKEN_KEY":
			return testTokenKey
		case "WS_ALLOWED_ORIGINS":
			return testOrigins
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
	if _, err := Load(env(with(map[string]string{"AUTH_TOKEN_KEY": DevAuthTokenKey, "AUTH_COOKIE_SECURE": "0", "AUTH_ALLOW_DEV_KEY": "1"}))); err != nil {
		t.Errorf("dev key with plain-HTTP cookies and the flag: %v", err)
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
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db", "AUTH_COOKIE_SECURE": "0", "WS_ALLOWED_ORIGINS": ""}))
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

// TestDevKeyNeedsTheFlag: the public development key is accepted only
// with plain-HTTP cookies and the explicit AUTH_ALLOW_DEV_KEY (security
// review S4). A loopback address is no exception: production behind nginx
// on the same host listens on 127.0.0.1 too, and .env.example once put the
// dev key, plain-HTTP cookies and 127.0.0.1:8080 side by side.
func TestDevKeyNeedsTheFlag(t *testing.T) {
	base := func(addr, allow string) map[string]string {
		return map[string]string{
			"DATABASE_URL": "postgres://u:p@localhost:5433/db", "AUTH_TOKEN_KEY": DevAuthTokenKey,
			"AUTH_COOKIE_SECURE": "0", "SERVER_ADDR": addr, "AUTH_ALLOW_DEV_KEY": allow,
		}
	}
	for _, addr := range []string{"127.0.0.1:8080", "[::1]:8080", "localhost:8080", "", ":8080", "0.0.0.0:8080", "192.168.1.5:8080"} {
		for _, off := range []string{"", "0", "false"} {
			_, err := Load(env(base(addr, off)))
			if err == nil || !strings.Contains(err.Error(), "development key") || !strings.Contains(err.Error(), "AUTH_ALLOW_DEV_KEY") {
				t.Errorf("dev key on %q, AUTH_ALLOW_DEV_KEY=%q: %v, want a refusal naming the flag", addr, off, err)
			}
		}
		for _, on := range []string{"1", "true", "TRUE"} {
			cfg, err := Load(env(base(addr, on)))
			if err != nil || !cfg.AuthAllowDevKey {
				t.Errorf("dev key on %q with AUTH_ALLOW_DEV_KEY=%s: %v", addr, on, err)
			}
		}
	}
	// The flag does not lift the Secure-cookie rule.
	m := base("127.0.0.1:8080", "1")
	m["AUTH_COOKIE_SECURE"] = "1"
	if _, err := Load(env(m)); err == nil {
		t.Error("dev key with Secure cookies accepted because of AUTH_ALLOW_DEV_KEY")
	}
	if _, err := Load(env(base(":8080", "yes"))); err == nil {
		t.Error("AUTH_ALLOW_DEV_KEY=yes accepted")
	}
	// A real key needs no flag.
	if _, err := Load(env(map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db", "AUTH_COOKIE_SECURE": "0", "SERVER_ADDR": ":8080"})); err != nil {
		t.Errorf("own key on :8080: %v", err)
	}
}

// TestOriginsRequiredInProduction: with Secure cookies (a deployment)
// WS_ALLOWED_ORIGINS has no default and the server refuses to start
// without it (security review S7); development keeps the Vite default.
func TestOriginsRequiredInProduction(t *testing.T) {
	for _, origins := range []string{"", "  "} {
		_, err := Load(env(map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db", "WS_ALLOWED_ORIGINS": origins}))
		if err == nil || !strings.Contains(err.Error(), "WS_ALLOWED_ORIGINS is required") {
			t.Errorf("Secure cookies, WS_ALLOWED_ORIGINS=%q: %v, want a refusal", origins, err)
		}
	}
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db"}))
	if err != nil || cfg.WSAllowedOrigins != testOrigins {
		t.Errorf("Secure cookies with origins: %q, %v", cfg.WSAllowedOrigins, err)
	}
}

func TestTrustedProxies(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db"}
	cfg, err := Load(env(base))
	if err != nil || len(cfg.TrustedProxies) != 0 {
		t.Fatalf("default: %v, %v; want no trusted proxy", cfg.TrustedProxies, err)
	}
	base["TRUSTED_PROXIES"] = " 10.0.0.0/8, 2001:db8::/32 ,127.0.0.1"
	cfg, err = Load(env(base))
	if err != nil || fmt.Sprint(cfg.TrustedProxies) != "[10.0.0.0/8 2001:db8::/32 127.0.0.1/32]" {
		t.Fatalf("list: %v, %v", cfg.TrustedProxies, err)
	}
	for _, bad := range []string{"0.0.0.0/0", "10.0.0.0/8,nonsense", "::/0", "0.0.0.0/1,128.0.0.0/1"} {
		base["TRUSTED_PROXIES"] = bad
		if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
			t.Errorf("TRUSTED_PROXIES=%q: %v, want an error naming it", bad, err)
		}
	}
}

func TestWSAndAccountLimits(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db"}
	cfg, err := Load(env(base))
	if err != nil || cfg.WSMaxConnections != 128 || cfg.WSMaxConnsPerAccount != 2 ||
		cfg.WSHandshakeIPRate != 0 || cfg.AuthAccountRatePerSecond != 0 || cfg.AuthAccountBurst != 0 {
		t.Fatalf("defaults: %+v, %v", cfg, err)
	}
	for k, v := range map[string]string{
		"WS_MAX_CONNECTIONS": "500", "WS_MAX_CONNS_PER_ACCOUNT": "3",
		"WS_HANDSHAKE_IP_RATE_PER_SECOND": "5", "WS_HANDSHAKE_IP_BURST": "50",
		"WS_HANDSHAKE_ACCOUNT_RATE_PER_SECOND": "0.25", "WS_HANDSHAKE_ACCOUNT_BURST": "4",
		"AUTH_ACCOUNT_RATE_PER_SECOND": "2", "AUTH_ACCOUNT_BURST": "40",
	} {
		base[k] = v
	}
	cfg, err = Load(env(base))
	if err != nil || cfg.WSMaxConnections != 500 || cfg.WSMaxConnsPerAccount != 3 || cfg.WSHandshakeIPRate != 5 ||
		cfg.WSHandshakeIPBurst != 50 || cfg.WSHandshakeAccountRate != 0.25 || cfg.WSHandshakeAccountBurst != 4 ||
		cfg.AuthAccountRatePerSecond != 2 || cfg.AuthAccountBurst != 40 {
		t.Fatalf("overrides: %+v, %v", cfg, err)
	}
	for _, bad := range []map[string]string{{"WS_MAX_CONNECTIONS": "0"}, {"WS_MAX_CONNECTIONS": "many"}, {"WS_MAX_CONNECTIONS": "100001"},
		{"WS_MAX_CONNS_PER_ACCOUNT": "0"}, {"WS_MAX_CONNS_PER_ACCOUNT": "65"}, {"WS_HANDSHAKE_IP_RATE_PER_SECOND": "0"},
		{"WS_HANDSHAKE_ACCOUNT_BURST": "-2"}, {"AUTH_ACCOUNT_RATE_PER_SECOND": "Inf"}, {"AUTH_ACCOUNT_BURST": "x"}} {
		m := map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db"}
		for k, v := range bad {
			m[k] = v
		}
		if _, err := Load(env(m)); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestMetricsAddr(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db"}
	cfg, err := Load(env(base))
	if err != nil || cfg.MetricsAddr != "" {
		t.Fatalf("default: %q, %v; want off (empty)", cfg.MetricsAddr, err)
	}
	for _, good := range []string{"127.0.0.1:9464", ":9464", " [::1]:9464 ", "127.0.0.1:0"} {
		base["METRICS_ADDR"] = good
		cfg, err := Load(env(base))
		if err != nil || cfg.MetricsAddr != strings.TrimSpace(good) {
			t.Errorf("METRICS_ADDR=%q: %q, %v", good, cfg.MetricsAddr, err)
		}
	}
	for _, bad := range []string{"9464", "127.0.0.1", "127.0.0.1:http", "127.0.0.1:70000", "localhost:"} {
		base["METRICS_ADDR"] = bad
		if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), "METRICS_ADDR") {
			t.Errorf("METRICS_ADDR=%q: %v, want an error naming it", bad, err)
		}
	}
	base["METRICS_ADDR"] = "127.0.0.1:18080"
	base["SERVER_ADDR"] = "127.0.0.1:18080"
	if _, err := Load(env(base)); err == nil || !strings.Contains(err.Error(), "SERVER_ADDR") {
		t.Errorf("same address as the game port: %v, want an error", err)
	}
}

// TestGameDataExpectedSHA256: empty means no check; a value must have the
// form of a game data hash, and a wrong form names the variable.
func TestGameDataExpectedSHA256(t *testing.T) {
	const hash = "4544f6b724a94cec4a04afe1b02bfeb34718cc01f6217ec648406a822d8b27b3"
	db := "postgres://u:p@localhost:5433/db"
	for _, tc := range []struct{ value, want string }{
		{"", ""},
		{"   ", ""},
		{hash, hash},
		{" " + hash + "\n", hash},
	} {
		cfg, err := Load(env(map[string]string{"DATABASE_URL": db, "GAME_DATA_EXPECTED_SHA256": tc.value}))
		if err != nil {
			t.Fatalf("%q: %v", tc.value, err)
		}
		if cfg.GameDataExpectedSHA256 != tc.want {
			t.Errorf("%q: got %q, want %q", tc.value, cfg.GameDataExpectedSHA256, tc.want)
		}
	}
	for _, bad := range []string{
		strings.ToUpper(hash),
		hash[:63],
		hash + "0",
		"sha256:" + hash,
		strings.Replace(hash, "4", "g", 1),
		"yes",
	} {
		_, err := Load(env(map[string]string{"DATABASE_URL": db, "GAME_DATA_EXPECTED_SHA256": bad}))
		if err == nil || !strings.Contains(err.Error(), "GAME_DATA_EXPECTED_SHA256") || !strings.Contains(err.Error(), "lowercase hex") {
			t.Errorf("%q: %v, want a format error naming GAME_DATA_EXPECTED_SHA256", bad, err)
		}
	}
}

func TestPlaytestRecordDir(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://u:p@localhost:5433/db", "AUTH_COOKIE_SECURE": "0"}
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
	cfg, err := Load(env(base))
	if err != nil || cfg.PlaytestRecordDir != "" {
		t.Fatalf("default: %q %v", cfg.PlaytestRecordDir, err)
	}
	cfg, err = Load(env(with(map[string]string{"PLAYTEST_RECORD_DIR": " /tmp/pt/record/ "})))
	if err != nil || cfg.PlaytestRecordDir != "/tmp/pt/record" {
		t.Fatalf("absolute dir: %q %v", cfg.PlaytestRecordDir, err)
	}
	for _, secure := range []string{"", "1", "true"} {
		_, err := Load(env(with(map[string]string{"PLAYTEST_RECORD_DIR": "/tmp/pt", "AUTH_COOKIE_SECURE": secure})))
		if err == nil || !strings.Contains(err.Error(), "PLAYTEST_RECORD_DIR") || !strings.Contains(err.Error(), "AUTH_COOKIE_SECURE") {
			t.Errorf("recorder with AUTH_COOKIE_SECURE=%q: %v, want a refusal", secure, err)
		}
	}
	for _, rel := range []string{"record", "./record", "../pt/record"} {
		_, err := Load(env(with(map[string]string{"PLAYTEST_RECORD_DIR": rel})))
		if err == nil || !strings.Contains(err.Error(), "absolute") {
			t.Errorf("relative dir %q: %v, want a refusal", rel, err)
		}
	}
}
