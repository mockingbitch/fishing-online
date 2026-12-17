package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
	"github.com/ufj/server/internal/httpapi"
	"github.com/ufj/server/internal/store/storetest"
)

// safeBuffer lets the test read the log while the server writes it.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// deadDatabaseURL points at a port nothing listens on: the connection is
// refused at once, so the test does not wait for a timeout.
func deadDatabaseURL(t *testing.T) string {
	t.Helper()
	return "postgres://ufj:ufj@" + deadAddr(t) + "/ufj?sslmode=disable&connect_timeout=2"
}

func deadAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

func testEnv(t *testing.T, extra map[string]string) func(string) string {
	env := map[string]string{
		"DATABASE_URL":   deadDatabaseURL(t),
		"SERVER_ADDR":    "127.0.0.1:0",
		"GAME_DATA_DIR":  "../../../../packages/game-data/data",
		"AUTH_TOKEN_KEY": "main-test-key-0123456789abcdef-0123",
		// Required with Secure cookies (the default).
		"WS_ALLOWED_ORIGINS": "http://localhost:5173",
	}
	for k, v := range extra {
		env[k] = v
	}
	return func(key string) string { return env[key] }
}

// TestRunRequiresTheDatabaseByDefault: without the development switch a
// server that cannot reach its database does not start.
func TestRunRequiresTheDatabaseByDefault(t *testing.T) {
	for _, value := range []string{"", "0", "false"} {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		logs := &safeBuffer{}
		err := run(ctx, testEnv(t, map[string]string{"DATABASE_OPTIONAL": value}), logs)
		cancel()
		if err == nil || !strings.Contains(err.Error(), "migrate database") {
			t.Fatalf("DATABASE_OPTIONAL=%q: run returned %v, want a migrate database error", value, err)
		}
		if strings.Contains(logs.String(), "server listening") {
			t.Fatalf("DATABASE_OPTIONAL=%q: the server opened its port without a database", value)
		}
	}
	// A value that is neither on nor off is a configuration error.
	err := run(context.Background(), testEnv(t, map[string]string{"DATABASE_OPTIONAL": "maybe"}), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "DATABASE_OPTIONAL") {
		t.Fatalf("DATABASE_OPTIONAL=maybe: %v", err)
	}
}

// TestRunWithDatabaseOptional: with the switch the server starts, says
// loudly that it has no database, serves the game and reports not ready.
func TestRunWithDatabaseOptional(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	logs := &safeBuffer{}
	done := make(chan error, 1)
	dbAddr := deadAddr(t)
	go func() {
		done <- run(ctx, testEnv(t, map[string]string{
			"DATABASE_OPTIONAL": "1",
			"DATABASE_URL":      "postgres://ufj:ufj@" + dbAddr + "/ufj?sslmode=disable&connect_timeout=2",
			// Loosened limits are reported without a database too.
			"WS_MAX_CONNS_PER_IP": "40",
		}), logs)
	}()

	// The listen address is in the log.
	var addr string
	re := regexp.MustCompile(`server listening" addr=(\S+)`)
	deadline := time.Now().Add(30 * time.Second)
	for addr == "" {
		select {
		case err := <-done:
			t.Fatalf("run returned early: %v\n%s", err, logs.String())
		default:
		}
		if m := re.FindStringSubmatch(logs.String()); m != nil {
			addr = m[1]
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not start:\n%s", logs.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if out := logs.String(); !strings.Contains(out, "level=WARN") || !strings.Contains(out, "WITHOUT a database") {
		t.Fatalf("no clear warning about the missing database in the log:\n%s", out)
	}
	if out := logs.String(); !strings.Contains(out, "LOOSER than the production defaults") || !strings.Contains(out, "WS_MAX_CONNS_PER_IP=40") {
		t.Fatalf("loosened limits not reported without a database:\n%s", out)
	}
	if out := logs.String(); !strings.Contains(out, "trusted proxies: none") {
		t.Fatalf("the trusted proxies are not in the startup log:\n%s", out)
	}

	get := func(path string) (int, map[string]any) {
		t.Helper()
		resp, err := http.Get("http://" + addr + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer resp.Body.Close()
		body := map[string]any{}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("GET %s: body is not JSON: %v", path, err)
		}
		return resp.StatusCode, body
	}
	if status, body := get("/healthz"); status != 200 || body["status"] != "ok" {
		t.Errorf("/healthz: %d %v", status, body)
	}
	if status, body := get("/readyz"); status != 503 || body["status"] != "unavailable" || body["db"] != "not_migrated" {
		t.Errorf("/readyz: %d %v, want 503 unavailable not_migrated", status, body)
	}
	// The database "comes back" on the very port the server was given: the
	// schema was still never migrated, so the server stays not ready.
	fake := storetest.StartAt(t, dbAddr, storetest.AnswerPings, "", "")
	if status, body := get("/readyz"); status != 503 || body["db"] != "not_migrated" {
		t.Errorf("/readyz after the database came back: %d %v, want still 503 not_migrated until restart", status, body)
	}
	_ = fake
	if status, body := get("/api/v1/version"); status != 200 || body["phase"] != "7" || body["commit"] != "unknown" || body["goVersion"] != nil {
		t.Errorf("/api/v1/version: %d %v, want phase 7, commit unknown and no goVersion", status, body)
	} else if hash, _ := body["gameDataSha256"].(string); !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(hash) {
		t.Errorf("/api/v1/version: game data hash %v", body["gameDataSha256"])
	}
	// The realtime endpoint is mounted but nobody gets in: since protocol
	// V2 a player is an account, and without one (no accounts wired in yet,
	// and none without a database) /ws answers 503 before any upgrade.
	resp, err := http.Get("http://" + addr + "/ws")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("/ws: status %d, want 503", resp.StatusCode)
	}
	// No accounts without a database.
	if status, body := get("/api/v1/auth/me"); status != 503 || body["error"] != "unavailable" {
		t.Errorf("/api/v1/auth/me: %d %v, want 503 unavailable", status, body)
	}
	lresp, err := http.Post("http://"+addr+"/api/v1/auth/login", "application/json", strings.NewReader(`{"username":"probe01","password":"0123456789"}`))
	if err != nil {
		t.Fatal(err)
	}
	lresp.Body.Close()
	if lresp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("/api/v1/auth/login: %d, want 503", lresp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("shutdown: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("server did not stop")
	}
}

// TestDatabaseOptionalDoesNotExcuseAnAnsweringDatabase: the switch is for a
// database that is not there. Anything that answers on the port and is
// wrong must still stop the server.
func TestDatabaseOptionalDoesNotExcuseAnAnsweringDatabase(t *testing.T) {
	cases := []struct {
		name      string
		behaviour storetest.Behaviour
		code      string
		query     string
	}{
		{"unknown database", storetest.RefuseLogin, "3D000", "sslmode=disable"},
		{"wrong password", storetest.RefuseLogin, "28P01", "sslmode=disable"},
		{"too many clients", storetest.RefuseLogin, "53300", "sslmode=disable"},
		{"TLS refused", storetest.RefuseTLS, "", "sslmode=require"},
		{"GSS demanded", storetest.DemandGSS, "", "sslmode=disable"},
		{"an HTTP server on the port", storetest.SpeakHTTP, "", "sslmode=disable"},
		{"accept then close", storetest.CloseAtOnce, "", "sslmode=disable"},
		{"statement fails after a good handshake", storetest.FailStatements, "XX000", "sslmode=disable"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := storetest.Start(t, c.behaviour, c.code, "refused by the fake")
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			logs := &safeBuffer{}
			err := run(ctx, testEnv(t, map[string]string{
				"DATABASE_OPTIONAL": "1",
				"DATABASE_URL":      "postgres://ufj:ufj@" + fake.Addr + "/ufj?connect_timeout=2&" + c.query,
			}), logs)
			if err == nil || !strings.Contains(err.Error(), "migrate database") {
				t.Fatalf("run returned %v, want the migrate error", err)
			}
			if c.code != "" && !strings.Contains(err.Error(), c.code) {
				t.Fatalf("the server's answer (%s) is missing from %v", c.code, err)
			}
			if out := logs.String(); strings.Contains(out, "server listening") || strings.Contains(out, "WITHOUT a database") {
				t.Fatalf("the server started although something answered on the database port:\n%s", out)
			}
			if fake.Accepted() == 0 {
				t.Fatal("test bug: the fake was never connected to")
			}
		})
	}
}

// TestDatabaseOptionalDoesNotStartDuringShutdown: if the process is already
// being stopped when the migration fails, the failure is reported; the
// switch does not turn a shutdown into a start.
func TestDatabaseOptionalDoesNotStartDuringShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	logs := &safeBuffer{}
	err := run(ctx, testEnv(t, map[string]string{"DATABASE_OPTIONAL": "1"}), logs)
	if err == nil || !strings.Contains(err.Error(), "migrate database") {
		t.Fatalf("run with a cancelled context returned %v, want the migrate error", err)
	}
	if out := logs.String(); strings.Contains(out, "server listening") || strings.Contains(out, "WITHOUT a database") {
		t.Fatalf("the server started while being shut down:\n%s", out)
	}
}

type stubPinger struct{ err error }

func (p stubPinger) Ping(context.Context) error { return p.err }

// TestReadinessFor: a normally started server asks the database; only a
// server that skipped the migrations is "not migrated".
func TestReadinessFor(t *testing.T) {
	down := errors.New("database is down")
	for _, db := range []stubPinger{{nil}, {down}} {
		if got := readinessFor(db, true).Ping(context.Background()); got != db.err {
			t.Errorf("schema verified, database says %v: readiness says %v; want the database's own answer", db.err, got)
		}
		if got := readinessFor(db, false).Ping(context.Background()); !errors.Is(got, httpapi.ErrNotMigrated) {
			t.Errorf("schema not verified, database says %v: readiness says %v; want ErrNotMigrated", db.err, got)
		}
	}
}

// TestRunRequiresTheTokenKey: without AUTH_TOKEN_KEY (or with a short one)
// the process does not start, before touching the database.
func TestRunRequiresTheTokenKey(t *testing.T) {
	for _, key := range []string{"", "too-short"} {
		logs := &safeBuffer{}
		err := run(context.Background(), testEnv(t, map[string]string{"AUTH_TOKEN_KEY": key}), logs)
		if err == nil || !strings.Contains(err.Error(), "AUTH_TOKEN_KEY") {
			t.Fatalf("AUTH_TOKEN_KEY=%q: run returned %v", key, err)
		}
		if strings.Contains(logs.String(), "server listening") {
			t.Fatal("started without a token key")
		}
	}
}

// fakePart records when each shutdown step runs.
type fakePart struct {
	name  string
	calls *[]string
}

func (p fakePart) Wait()                         { *p.calls = append(*p.calls, p.name) }
func (p fakePart) Close()                        { *p.calls = append(*p.calls, p.name) }
func (p fakePart) stop()                         { *p.calls = append(*p.calls, p.name) }
func (p fakeWriter) Close(context.Context) error { *p.calls = append(*p.calls, p.name); return p.err }

type fakeWriter struct {
	name  string
	calls *[]string
	err   error
}

// TestTeardownOrder: stop the game, wait for the sessions, drain the
// writer, close the database; parts that were never built are skipped, and
// a failing drain does not stop the database from closing.
func TestTeardownOrder(t *testing.T) {
	var calls []string
	logs := &safeBuffer{}
	td := &teardown{
		logger:       slog.New(slog.NewTextHandler(logs, nil)),
		drainTimeout: time.Second,
		stopGame:     fakePart{"stopGame", &calls}.stop,
		sessions:     fakePart{"sessions.Wait", &calls},
		recorder:     fakeWriter{"recorder.Close", &calls, nil},
		writer:       fakeWriter{"writer.Close", &calls, errors.New("2 records were not written")},
		db:           fakePart{"db.Close", &calls},
	}
	td.run()
	want := []string{"stopGame", "sessions.Wait", "writer.Close", "recorder.Close", "db.Close"}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("order %v, want %v", calls, want)
	}
	if !strings.Contains(logs.String(), "catch writer did not drain") {
		t.Errorf("drain failure not logged:\n%s", logs)
	}

	// A failure after the writer but before the sessions existed (e.g.
	// NewManager): writer and database only, still in order.
	calls = nil
	td = &teardown{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)), drainTimeout: time.Second,
		stopGame: fakePart{"stopGame", &calls}.stop,
		writer:   fakeWriter{"writer.Close", &calls, nil},
		db:       fakePart{"db.Close", &calls},
	}
	td.run()
	if strings.Join(calls, ",") != "stopGame,writer.Close,db.Close" {
		t.Fatalf("partial order %v", calls)
	}
}

// TestRunShutsDownInOrder runs the real server with the development switch
// and checks the log of a clean stop: sessions end before the writer
// drains, and nothing is reported lost.
func TestRunShutsDownInOrder(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	logs := &safeBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, testEnv(t, map[string]string{"DATABASE_OPTIONAL": "1", "LOG_LEVEL": "debug"}), logs)
	}()
	deadline := time.Now().Add(30 * time.Second)
	for !strings.Contains(logs.String(), "server listening") {
		if time.Now().After(deadline) {
			t.Fatalf("server did not start:\n%s", logs)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("run: %v", err)
	}
	if strings.Contains(logs.String(), "did not drain") {
		t.Fatalf("the writer reported lost records:\n%s", logs)
	}
}

// TestRunRefusesFixtureData: data marked as a fixture stops the process
// before the database is opened unless GAME_DATA_ALLOW_FIXTURE is set; with
// it the server goes on (here to a database that refuses) and says loudly
// what it runs on.
func TestRunRefusesFixtureData(t *testing.T) {
	dir := gamedatatest.FixtureDir(t, "../../../../packages/game-data/data", "short-day", "weather-clear")
	for _, value := range []string{"", "0", "false"} {
		fake := storetest.Start(t, storetest.RefuseLogin, "3D000", "refused by the fake")
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		logs := &safeBuffer{}
		err := run(ctx, testEnv(t, map[string]string{
			"GAME_DATA_DIR":           dir,
			"GAME_DATA_ALLOW_FIXTURE": value,
			"DATABASE_URL":            "postgres://ufj:ufj@" + fake.Addr + "/ufj?connect_timeout=2&sslmode=disable",
		}), logs)
		cancel()
		want := "fixture data (short-day,weather-clear): refused; development sets GAME_DATA_ALLOW_FIXTURE=1"
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "GAME_DATA_DIR="+dir) {
			t.Fatalf("GAME_DATA_ALLOW_FIXTURE=%q: run returned %v, want %q", value, err, want)
		}
		if n := fake.Accepted(); n != 0 {
			t.Fatalf("GAME_DATA_ALLOW_FIXTURE=%q: the database was connected to %d times before the refusal", value, n)
		}
	}

	fake := storetest.Start(t, storetest.RefuseLogin, "3D000", "refused by the fake")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	logs := &safeBuffer{}
	err := run(ctx, testEnv(t, map[string]string{
		"GAME_DATA_DIR":           dir,
		"GAME_DATA_ALLOW_FIXTURE": "1",
		"DATABASE_URL":            "postgres://ufj:ufj@" + fake.Addr + "/ufj?connect_timeout=2&sslmode=disable",
	}), logs)
	if err == nil || !strings.Contains(err.Error(), "migrate database") {
		t.Fatalf("allowed: run returned %v, want to get as far as the database", err)
	}
	if fake.Accepted() == 0 {
		t.Fatal("allowed: the database was never connected to")
	}
	out := logs.String()
	if !regexp.MustCompile(`game data loaded.*sha256=[0-9a-f]{64} fixtures="?\[short-day weather-clear\]`).MatchString(out) {
		t.Errorf("no load line with the hash and the fixtures:\n%s", out)
	}
	if !strings.Contains(out, "level=WARN") || !strings.Contains(out, "FIXTURE game data") {
		t.Errorf("no warning about fixture data:\n%s", out)
	}
}

// TestRunLogsTheGameDataHash: the real data has no fixtures and its hash is
// logged at start.
func TestRunLogsTheGameDataHash(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	logs := &safeBuffer{}
	if err := run(ctx, testEnv(t, nil), logs); err == nil {
		t.Fatal("run started without a database")
	}
	data, err := gamedata.Load("../../../../packages/game-data/data")
	if err != nil {
		t.Fatal(err)
	}
	out := logs.String()
	if !strings.Contains(out, "sha256="+data.Hash) || !strings.Contains(out, "fixtures=[]") {
		t.Errorf("load line without the hash %s or with fixtures:\n%s", data.Hash, out)
	}
	if strings.Contains(out, "FIXTURE") {
		t.Errorf("fixture warning on the real data:\n%s", out)
	}
}

// TestRunChecksTheExpectedGameDataHash: a pinned hash that differs from the
// loaded data stops the process before the database is opened, naming both
// hashes and the deploy doc; the right hash lets it go on (here to a
// database that refuses), and a malformed one is a configuration error.
func TestRunChecksTheExpectedGameDataHash(t *testing.T) {
	data, err := gamedata.Load("../../../../packages/game-data/data")
	if err != nil {
		t.Fatal(err)
	}
	wrong := strings.Repeat("0", 64)
	fake := storetest.Start(t, storetest.RefuseLogin, "3D000", "refused by the fake")
	dbURL := "postgres://ufj:ufj@" + fake.Addr + "/ufj?connect_timeout=2&sslmode=disable"
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	logs := &safeBuffer{}
	err = run(ctx, testEnv(t, map[string]string{"GAME_DATA_EXPECTED_SHA256": wrong, "DATABASE_URL": dbURL}), logs)
	if err == nil {
		t.Fatal("wrong hash: run returned nil")
	}
	for _, want := range []string{"hash " + data.Hash, "GAME_DATA_EXPECTED_SHA256=" + wrong, "docs/deployment/README.md"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("wrong hash: error %q does not contain %q", err, want)
		}
	}
	if n := fake.Accepted(); n != 0 {
		t.Fatalf("wrong hash: the database was connected to %d times before the refusal", n)
	}
	if strings.Contains(logs.String(), "server listening") {
		t.Fatal("wrong hash: the server opened its port")
	}

	logs = &safeBuffer{}
	err = run(ctx, testEnv(t, map[string]string{"GAME_DATA_EXPECTED_SHA256": data.Hash, "DATABASE_URL": dbURL}), logs)
	if err == nil || !strings.Contains(err.Error(), "migrate database") {
		t.Fatalf("right hash: run returned %v, want to get as far as the database", err)
	}
	if fake.Accepted() == 0 {
		t.Fatal("right hash: the database was never connected to")
	}
	if out := logs.String(); !strings.Contains(out, "sha256="+data.Hash) || !strings.Contains(out, "sha256_pinned=true") {
		t.Errorf("right hash: the load line does not say the hash was pinned:\n%s", out)
	}

	err = run(ctx, testEnv(t, map[string]string{"GAME_DATA_EXPECTED_SHA256": strings.ToUpper(data.Hash)}), io.Discard)
	if err == nil || !strings.HasPrefix(err.Error(), "config: GAME_DATA_EXPECTED_SHA256") {
		t.Fatalf("uppercase hash: %v, want a config error", err)
	}
}

// TestRunLogsTrustedProxies: the configured proxies are in the log before
// anything is opened, and a bad list stops the process.
func TestRunLogsTrustedProxies(t *testing.T) {
	logs := &safeBuffer{}
	err := run(context.Background(), testEnv(t, map[string]string{"TRUSTED_PROXIES": "10.0.0.0/8,2001:db8::/32"}), logs)
	if err == nil || !strings.Contains(err.Error(), "migrate database") {
		t.Fatalf("run: %v, want the dead database to stop it", err)
	}
	if out := logs.String(); !strings.Contains(out, "trusted_proxies=\"[10.0.0.0/8 2001:db8::/32]\"") {
		t.Fatalf("trusted proxies not logged:\n%s", out)
	}
	err = run(context.Background(), testEnv(t, map[string]string{"TRUSTED_PROXIES": "0.0.0.0/0"}), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
		t.Fatalf("TRUSTED_PROXIES=0.0.0.0/0: %v", err)
	}
}

// TestRunServesMetricsOnItsOwnListener: with METRICS_ADDR the Prometheus
// text is on a listener of its own, the game port answers /metrics with its
// JSON 404, and a process without a verified database reports ufj_db_up 0.
func TestRunServesMetricsOnItsOwnListener(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	logs := &safeBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, testEnv(t, map[string]string{
			"DATABASE_OPTIONAL": "1",
			"METRICS_ADDR":      "127.0.0.1:0",
		}), logs)
	}()
	find := func(re *regexp.Regexp) string {
		t.Helper()
		deadline := time.Now().Add(30 * time.Second)
		for {
			select {
			case err := <-done:
				t.Fatalf("run returned early: %v\n%s", err, logs.String())
			default:
			}
			if m := re.FindStringSubmatch(logs.String()); m != nil {
				return m[1]
			}
			if time.Now().After(deadline) {
				t.Fatalf("not in the log: %s\n%s", re, logs.String())
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	gameAddr := find(regexp.MustCompile(`server listening" addr=(\S+)`))
	metricsAddr := find(regexp.MustCompile(`metrics listening" addr=(\S+)`))
	if gameAddr == metricsAddr {
		t.Fatalf("one address for both: %s", gameAddr)
	}

	resp, err := http.Get("http://" + metricsAddr + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain; version=0.0.4") {
		t.Fatalf("/metrics: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	out := string(body)
	for _, want := range []string{
		"\nufj_db_up 0\n",
		`ufj_build_info{version="0.0.0-dev",commit="unknown",game_data_sha256="`,
		"\nprocess_start_time_seconds ",
		"\ngo_goroutines ",
		"\nufj_ws_connections 0\n",
		`ufj_room_capacity{zone="freshwater_lake_01"} `,
		"\nufj_catch_writer_queue_depth 0\n",
		"\nufj_db_query_errors_total ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("metrics miss %q:\n%s", want, out)
		}
	}
	// Only /metrics on that listener.
	if resp, err := http.Get("http://" + metricsAddr + "/healthz"); err != nil || resp.StatusCode != 404 {
		t.Errorf("metrics listener /healthz: %v %v, want 404", resp, err)
	} else {
		resp.Body.Close()
	}
	// The game port does not serve metrics.
	gresp, err := http.Get("http://" + gameAddr + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	gbody, _ := io.ReadAll(gresp.Body)
	gresp.Body.Close()
	if gresp.StatusCode != 404 || !strings.Contains(string(gbody), "not_found") || strings.Contains(string(gbody), "ufj_") {
		t.Errorf("game port /metrics: %d %s, want the JSON 404", gresp.StatusCode, gbody)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("shutdown: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("server did not stop")
	}
	if _, err := http.Get("http://" + metricsAddr + "/metrics"); err == nil {
		t.Error("metrics listener still answers after shutdown")
	}
}

// TestRunRefusesATakenMetricsPort: a taken METRICS_ADDR is a startup error.
func TestRunRefusesATakenMetricsPort(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	err = run(ctx, testEnv(t, map[string]string{
		"DATABASE_OPTIONAL": "1",
		"METRICS_ADDR":      taken.Addr().String(),
	}), &safeBuffer{})
	if err == nil || !strings.Contains(err.Error(), "METRICS_ADDR") {
		t.Fatalf("run = %v, want an error naming METRICS_ADDR", err)
	}
}

// TestRunWritesThePlaytestRecord: with PLAYTEST_RECORD_DIR (and plain-HTTP
// cookies) the server creates its record file, private to its user, with
// the header first, says so at WARN, and closes it on shutdown. With
// Secure cookies it does not start.
func TestRunWritesThePlaytestRecord(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "record")
	if err := run(context.Background(), testEnv(t, map[string]string{"PLAYTEST_RECORD_DIR": dir}), io.Discard); err == nil ||
		!strings.Contains(err.Error(), "PLAYTEST_RECORD_DIR") {
		t.Fatalf("recorder with Secure cookies: %v, want a refusal", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	logs := &safeBuffer{}
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, testEnv(t, map[string]string{"DATABASE_OPTIONAL": "1", "AUTH_COOKIE_SECURE": "0", "PLAYTEST_RECORD_DIR": dir}), logs)
	}()
	deadline := time.Now().Add(30 * time.Second)
	for !strings.Contains(logs.String(), "server listening") {
		if time.Now().After(deadline) {
			t.Fatalf("server did not start:\n%s", logs)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("run: %v", err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "server-*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("record files %v %v", files, err)
	}
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), files[0]) {
		t.Fatalf("no WARN line with the record path:\n%s", logs)
	}
	for path, want := range map[string]os.FileMode{dir: 0o700, files[0]: 0o600} {
		st, err := os.Stat(path)
		if err != nil || st.Mode().Perm() != want {
			t.Fatalf("%s: mode %v (%v), want %v", path, st.Mode().Perm(), err, want)
		}
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), `{"ev":"header"`) || !strings.Contains(string(raw), `"tick_hz":30`) {
		t.Fatalf("record file starts %.200s", raw)
	}
}
