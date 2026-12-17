// Command server is the single backend process of Ultimate Fishing Journey.
// It serves the health and version endpoints, owns the database schema and,
// since Phase 1, hosts the game sessions behind the /ws WebSocket endpoint.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ufj/server/internal/auth"
	"github.com/ufj/server/internal/clientip"
	"github.com/ufj/server/internal/config"
	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/httpapi"
	"github.com/ufj/server/internal/logging"
	"github.com/ufj/server/internal/metrics"
	"github.com/ufj/server/internal/origin"
	"github.com/ufj/server/internal/playtest"
	"github.com/ufj/server/internal/progress"
	"github.com/ufj/server/internal/session"
	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"
	"github.com/ufj/server/internal/wsapi"
)

// version and commit are set at build time (Makefile build target,
// Dockerfile build args VERSION and COMMIT):
//
//	go build -ldflags "-X main.version=1.2.3 -X main.commit=abc123" ./cmd/server
var (
	version = "0.0.0-dev"
	commit  = "unknown"
)

const (
	phase = "7"

	migrateTimeout  = 30 * time.Second
	shutdownTimeout = 10 * time.Second
	// catchDrainTimeout bounds how long shutdown waits for queued catch
	// records to reach the database. It has its own clock: the HTTP
	// shutdown may already have used up shutdownTimeout.
	catchDrainTimeout = 10 * time.Second
	// dbUpTimeout bounds the database ping of one scrape (ufj_db_up).
	dbUpTimeout = 2 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// After the first signal, hand signals back to the runtime so a second
	// Ctrl+C kills a shutdown that is taking too long.
	context.AfterFunc(ctx, stop)
	err := run(ctx, os.Getenv, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "server:", err)
		os.Exit(1)
	}
}

// notMigrated is the readiness check of a process that started without a
// database: never ready, with a reason of its own.
type notMigrated struct{}

func (notMigrated) Ping(context.Context) error { return httpapi.ErrNotMigrated }

// readinessFor picks what /readyz asks: the database itself when its schema
// was verified at startup, otherwise the check that is never ready.
func readinessFor(db httpapi.Pinger, schemaVerified bool) httpapi.Pinger {
	if !schemaVerified {
		return notMigrated{}
	}
	return db
}

// teardown is the shutdown of the process, in the order of the Phase 4
// design (section 3): stop the game, wait for the sessions (no landing can
// be submitted after that), drain the catch writer with a clock of its
// own, close the database. run defers it once and fills it in as the parts
// are built, so every return path, early or late, runs exactly the steps
// for what exists, in this order.
type teardown struct {
	logger       *slog.Logger
	drainTimeout time.Duration

	stopGame func()
	sessions interface{ Wait() }
	// recorder is the playtest recorder (PLAYTEST_RECORD_DIR); closed once
	// the rooms have stopped and the catch writer has drained (the order of
	// .claude/rules/server.md), so it gets the rooms' last events and is
	// never what holds up the catches.
	recorder interface {
		Close(ctx context.Context) error
	}
	writer interface {
		Close(ctx context.Context) error
	}
	db interface{ Close() }
}

func (t *teardown) run() {
	if t.stopGame != nil {
		t.stopGame()
	}
	if t.sessions != nil {
		t.sessions.Wait()
	}
	if t.writer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), t.drainTimeout)
		if err := t.writer.Close(ctx); err != nil {
			t.logger.Error("catch writer did not drain", "err", err)
		}
		cancel()
	}
	if t.recorder != nil {
		ctx, cancel := context.WithTimeout(context.Background(), t.drainTimeout)
		if err := t.recorder.Close(ctx); err != nil {
			t.logger.Error("playtest recorder did not finish", "err", err)
		}
		cancel()
	}
	if t.db != nil {
		t.db.Close()
	}
}

// run starts the server and blocks until ctx is cancelled or the listener
// fails. It returns nil after a clean shutdown.
func run(ctx context.Context, getenv func(string) string, logOut io.Writer) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	logger := logging.New(logOut, cfg.LogLevel, cfg.LogFormat)

	// Game data and the origin list are checked before anything is opened:
	// a bad file or setting must stop the process, not surface mid-game.
	data, err := gamedata.Load(cfg.GameDataDir)
	if err != nil {
		return fmt.Errorf("game data (GAME_DATA_DIR=%s): %w", cfg.GameDataDir, err)
	}
	// Fixture data is refused before the database is opened: a fixture can
	// change what a catch means (snakehead-lake puts a fourth species into
	// the real lake id) and catches and stamps are permanent.
	if len(data.Fixtures) > 0 && !cfg.GameDataAllowFixture {
		return fmt.Errorf("game data (GAME_DATA_DIR=%s): fixture data (%s): refused; development sets GAME_DATA_ALLOW_FIXTURE=1",
			cfg.GameDataDir, strings.Join(data.Fixtures, ","))
	}
	// A pinned hash is checked before the database is opened too: a server
	// on other data than the released client refuses every join, so it
	// must not start at all.
	if cfg.GameDataExpectedSHA256 != "" && data.Hash != cfg.GameDataExpectedSHA256 {
		return fmt.Errorf("game data (GAME_DATA_DIR=%s): hash %s differs from GAME_DATA_EXPECTED_SHA256=%s: "+
			"the server and the client build must ship the same game data (docs/deployment/README.md, section \"Phát hành\")",
			cfg.GameDataDir, data.Hash, cfg.GameDataExpectedSHA256)
	}
	origins, err := wsapi.ParseOrigins(cfg.WSAllowedOrigins)
	if err != nil {
		return fmt.Errorf("WS_ALLOWED_ORIGINS: %w", err)
	}
	// One resolver for every per-address limit; it also warns about
	// X-Forwarded-For arriving from a peer that is not trusted.
	clientIP := clientip.New(cfg.TrustedProxies, logger)
	if len(cfg.TrustedProxies) > 0 {
		logger.Info("trusted proxies: X-Forwarded-For is read from these peers only; every per-address limit counts the forwarded client",
			"trusted_proxies", clientIP.Trusted())
	} else {
		logger.Info("trusted proxies: none; X-Forwarded-For is ignored and every per-address limit counts the TCP peer " +
			"(behind a reverse proxy set TRUSTED_PROXIES)")
	}
	logger.Info("game data loaded", "dir", cfg.GameDataDir, "zones", len(data.Zones), "sha256", data.Hash, "fixtures", data.Fixtures,
		"sha256_pinned", cfg.GameDataExpectedSHA256 != "")
	if len(data.Fixtures) > 0 {
		logger.Warn("GAME_DATA_ALLOW_FIXTURE is set: running on FIXTURE game data. Development only; "+
			"clients must be built with the same data (UFJ_GAME_DATA_DIR) or every join is refused",
			"fixtures", data.Fixtures, "sha256", data.Hash)
	}

	td := &teardown{logger: logger, drainTimeout: catchDrainTimeout}
	defer td.run()

	// Metrics exist only with METRICS_ADDR; reg nil turns every part off.
	var reg *metrics.Registry
	if cfg.MetricsAddr != "" {
		reg = metrics.NewRegistry()
		metrics.RegisterProcess(reg, metrics.BuildInfo{Version: version, Commit: commit, GameDataSHA256: data.Hash})
	}

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	td.db = db
	if reg != nil {
		db.RegisterMetrics(reg)
	}

	schemaVerified := true
	migrateCtx, cancel := context.WithTimeout(ctx, migrateTimeout)
	applied, err := db.Migrate(migrateCtx, logger)
	cancel()
	switch {
	case err == nil:
		logger.Info("database schema is up to date", "migrations_applied", applied)
	case cfg.DatabaseOptional && errors.Is(err, store.ErrUnreachable) && ctx.Err() == nil:
		// Development switch, and no database server answered. Only that
		// is excused: a server that answers and refuses, a failed
		// migration, a checksum mismatch or a lost connection still stop
		// the process below. The game runs from memory, so /ws works;
		// /readyz keeps answering 503 and nothing is persisted. The schema
		// was NOT checked or migrated: restart without the switch once the
		// database is back.
		logger.Warn("DATABASE_OPTIONAL is set: starting WITHOUT a database. Development only; "+
			"migrations were not applied, /readyz reports 503 (not_migrated) until restart and nothing will be persisted",
			"err", err)
		schemaVerified = false
	default:
		return fmt.Errorf("migrate database: %w", err)
	}

	// Listen before serving so a taken port is reported as a startup error.
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Addr, err)
	}
	// Serve closes it too; this covers the returns before Serve starts.
	defer ln.Close()
	// The metrics listener is opened here too, so a taken port is a
	// startup error as well. It is a listener of its own: the game port
	// never serves /metrics (docs/design/phase-7-monitoring.md 2.5).
	var metricsLn net.Listener
	if reg != nil {
		metricsLn, err = net.Listen("tcp", cfg.MetricsAddr)
		if err != nil {
			return fmt.Errorf("listen on METRICS_ADDR %s: %w", cfg.MetricsAddr, err)
		}
		defer metricsLn.Close()
	}

	// The rooms submit every landed fish here; it writes off the tick.
	catches := store.NewCatchWriter(db, logger, store.DefaultCatchQueueLen)
	td.writer = catches
	if reg != nil {
		catches.RegisterMetrics(reg)
	}

	// gameCtx ends the sessions and the WebSocket connections. It is
	// cancelled on the shutdown signal (via ctx) or when run returns.
	gameCtx, stopGame := context.WithCancel(ctx)
	td.stopGame = stopGame
	sessionCfg := session.DefaultConfig()
	sessionCfg.Catches = catches
	sessionCfg.WeatherSalt = cfg.WeatherSalt
	sessionCfg.Metrics = reg
	if cfg.PlaytestRecordDir != "" {
		header := playtest.NewHeader(data, cfg.GameDataDir, sessionCfg.TickRateHz)
		header.Version, header.Commit = version, commit
		rec, err := playtest.Open(cfg.PlaytestRecordDir, header, logger)
		if err != nil {
			return fmt.Errorf("PLAYTEST_RECORD_DIR: %w", err)
		}
		td.recorder = rec
		sessionCfg.Playtest = rec
		logger.Warn("PLAYTEST_RECORD_DIR is set: every room records account ids, positions and fishing actions to a local file. "+
			"Playtest only (cmd/ptreport reads it)", "path", rec.Path())
	}
	// The fish journal reads the database plus the records still queued.
	// Without a verified database there is no journal (and no CatchNews).
	var journal *httpapi.Journal
	if schemaVerified {
		reader := store.JournalReader{DB: db, Writer: catches}
		sessionCfg.Journal = reader
		rules, err := progress.NewRules(data)
		if err != nil {
			return fmt.Errorf("game data progression: %w", err)
		}
		journal = httpapi.NewJournal(reader, rules)
		// A landed fish drops the account's cached journal right after the
		// record is queued, so the next read includes it.
		sessionCfg.Catches = invalidatingSink{sink: catches, journal: journal}
	}
	sessions, err := session.NewManager(gameCtx, data, sessionCfg, logger)
	if err != nil {
		return err
	}
	td.sessions = sessions
	wsCfg := wsapi.DefaultConfig(sessionCfg.TickRateHz, origins)
	wsCfg.MaxConnsPerIP = cfg.WSMaxConnsPerIP
	wsCfg.MaxConnections = cfg.WSMaxConnections
	wsCfg.MaxConnsPerAccount = cfg.WSMaxConnsPerAccount
	wsCfg.ClientIP = clientIP
	wsCfg.Metrics = reg
	if cfg.WSHandshakeIPRate > 0 {
		wsCfg.HandshakeIPRate = cfg.WSHandshakeIPRate
	}
	setLimit(&wsCfg.HandshakeIPBurst, cfg.WSHandshakeIPBurst)
	if cfg.WSHandshakeAccountRate > 0 {
		wsCfg.HandshakeAccountRate = cfg.WSHandshakeAccountRate
	}
	setLimit(&wsCfg.HandshakeAccountBurst, cfg.WSHandshakeAccountBurst)

	// Accounts exist only with a verified database. Without one
	// (DATABASE_OPTIONAL) every account endpoint and /ws answer 503.
	var (
		accounts *auth.Service
		httpAcc  *httpapi.Accounts
	)
	authCfg := auth.DefaultConfig(cfg.AuthTokenKey)
	setLimit(&authCfg.Limits.PairMax, cfg.AuthLoginPairMax)
	setLimit(&authCfg.Limits.BlockMax, cfg.AuthLoginIPMax)
	setLimit(&authCfg.Limits.AccountSlowAfter, cfg.AuthLoginAccountSlowAfter)
	setLimit(&authCfg.Limits.RegisterSuccessMax, cfg.AuthRegisterPerHour)
	setLimit(&authCfg.Limits.RegisterAttemptMax, cfg.AuthRegisterAttemptsPerHour)
	setLimit(&authCfg.Limits.IPBurst, cfg.AuthIPBurst)
	if cfg.AuthIPRatePerSecond > 0 {
		authCfg.Limits.IPRate = cfg.AuthIPRatePerSecond
	}
	setLimit(&authCfg.Limits.AccountBurst, cfg.AuthAccountBurst)
	if cfg.AuthAccountRatePerSecond > 0 {
		authCfg.Limits.AccountRate = cfg.AuthAccountRatePerSecond
	}
	// Logged with or without a database: a configuration copied into a
	// deployment shows itself either way.
	warnLoosened(logger, authCfg.Limits, wsCfg)
	if !cfg.AuthCookieSecure {
		logger.Warn("AUTH_COOKIE_SECURE is off: the session cookie is sent over plain HTTP. Development only")
	}
	if string(cfg.AuthTokenKey) == config.DevAuthTokenKey {
		logger.Warn("AUTH_TOKEN_KEY is the PUBLIC development key (AUTH_ALLOW_DEV_KEY is set): anyone can sign in as any account. Development only",
			"addr", cfg.Addr)
	}
	if schemaVerified {
		accounts, err = auth.NewService(db, authCfg, logger)
		if err != nil {
			return err
		}
		wsCfg.Accounts = accounts
		// The catch history also lists fish still waiting to be written.
		recent := store.RecentReader{DB: db, Writer: catches}
		httpAcc = &httpapi.Accounts{Service: accounts, Catches: recent, Journal: journal, CookieSecure: cfg.AuthCookieSecure, Origins: origin.New(origins), ClientIP: clientIP}
	}
	ws := wsapi.NewHandler(gameCtx, sessions, wsCfg, logger)
	if accounts != nil {
		accounts.SetRevoker(ws)
	}

	// A process that skipped the migrations must not report ready when the
	// database comes back later: its schema was never checked. One cached,
	// single-flight check answers /readyz and ufj_db_up: at most one
	// database ping per second whatever the request and scrape rates.
	readiness := httpapi.NewReadiness(readinessFor(db, schemaVerified), logger)
	if reg != nil {
		// Asked at scrape time on the scrape's goroutine, never on a tick.
		// Same answer as /readyz: a process that skipped the migrations
		// reports 0 even when the database answers.
		reg.GaugeFunc("ufj_db_up", "1 when the database answered its last ping (cached 1 s, shared with /readyz, 2 s timeout) and the schema was verified at startup.",
			func() float64 {
				pctx, cancel := context.WithTimeout(context.Background(), dbUpTimeout)
				defer cancel()
				if readiness.Ping(pctx) != nil {
					return 0
				}
				return 1
			})
	}

	srv := &http.Server{
		Handler: httpapi.NewHandler(logger, readiness, httpapi.BuildInfo{
			Version:          version,
			Phase:            phase,
			Commit:           commit,
			GameDataSHA256:   data.Hash,
			GameDataFixtures: data.Fixtures,
		}, ws, httpAcc, reg),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 16,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	if metricsLn != nil {
		stopMetrics := serveMetrics(metricsLn, reg, logger)
		// Deferred after td.run, so it runs before it: the scrape's
		// database ping ends before the database is closed.
		defer stopMetrics()
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	logger.Info("server listening", "addr", ln.Addr().String(), "version", version, "commit", commit, "phase", phase)

	select {
	case err := <-serveErr:
		// Serve only returns on its own when the listener broke.
		stopGame()
		sessions.Wait()
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", err)
	}
	// http.Server.Shutdown does not track hijacked (WebSocket) connections.
	// gameCtx is already cancelled, so sessions have closed their peers and
	// each connection is sending its close frame; wait for them here.
	sessions.Wait()
	if err := ws.Wait(shutdownCtx); err != nil {
		return err
	}
	logger.Info("server stopped")
	return nil
}

// serveMetrics serves GET /metrics, and nothing else, on ln with a server
// of its own. A failure of this listener is logged and does not stop the
// game: the scraper's "up" goes to 0, which is the alert. The returned
// function shuts the server down and waits for it.
func serveMetrics(ln net.Listener, reg *metrics.Registry, logger *slog.Logger) (stop func()) {
	mux := http.NewServeMux()
	mux.Handle("/metrics", reg.Handler())
	msrv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 14,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := msrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server stopped; the game keeps running without /metrics", "err", err)
		}
	}()
	logger.Info("metrics listening", "addr", ln.Addr().String())
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := msrv.Shutdown(ctx); err != nil {
			logger.Warn("metrics server shutdown", "err", err)
		}
		<-done
	}
}

// invalidatingSink queues a landed fish, then drops the account's cached
// journal. It runs on the tick: both calls are non-blocking.
type invalidatingSink struct {
	sink    session.CatchSink
	journal interface{ Invalidate(userID uuid.UUID) }
}

func (s invalidatingSink) Submit(rec store.CatchRecord) bool {
	ok := s.sink.Submit(rec)
	s.journal.Invalidate(rec.UserID)
	return ok
}

// warnLoosened logs every abuse limit set looser than its production
// default, so a deployment that copied the development values (the
// Makefile raises them a thousandfold) shows it in its first log lines.
func warnLoosened(logger *slog.Logger, got auth.LimiterConfig, ws wsapi.Config) {
	def := auth.DefaultLimiterConfig()
	wdef := wsapi.DefaultConfig(session.TickRateHz, nil)
	var loose []any
	add := func(name string, value, limit float64) {
		if value > limit {
			loose = append(loose, name, value)
		}
	}
	add("AUTH_LOGIN_PAIR_MAX", float64(got.PairMax), float64(def.PairMax))
	add("AUTH_LOGIN_IP_MAX", float64(got.BlockMax), float64(def.BlockMax))
	add("AUTH_LOGIN_ACCOUNT_SLOW_AFTER", float64(got.AccountSlowAfter), float64(def.AccountSlowAfter))
	add("AUTH_REGISTER_PER_HOUR", float64(got.RegisterSuccessMax), float64(def.RegisterSuccessMax))
	add("AUTH_REGISTER_ATTEMPTS_PER_HOUR", float64(got.RegisterAttemptMax), float64(def.RegisterAttemptMax))
	add("AUTH_IP_RATE_PER_SECOND", got.IPRate, def.IPRate)
	add("AUTH_IP_BURST", float64(got.IPBurst), float64(def.IPBurst))
	add("AUTH_ACCOUNT_RATE_PER_SECOND", got.AccountRate, def.AccountRate)
	add("AUTH_ACCOUNT_BURST", float64(got.AccountBurst), float64(def.AccountBurst))
	add("WS_HANDSHAKE_IP_RATE_PER_SECOND", ws.HandshakeIPRate, wdef.HandshakeIPRate)
	add("WS_HANDSHAKE_IP_BURST", float64(ws.HandshakeIPBurst), float64(wdef.HandshakeIPBurst))
	add("WS_HANDSHAKE_ACCOUNT_RATE_PER_SECOND", ws.HandshakeAccountRate, wdef.HandshakeAccountRate)
	add("WS_HANDSHAKE_ACCOUNT_BURST", float64(ws.HandshakeAccountBurst), float64(wdef.HandshakeAccountBurst))
	add("WS_MAX_CONNS_PER_ACCOUNT", float64(ws.MaxConnsPerAccount), float64(wdef.MaxConnsPerAccount))
	add("WS_MAX_CONNS_PER_IP", float64(ws.MaxConnsPerIP), float64(wdef.MaxConnsPerIP))
	if len(loose) > 0 {
		logger.Warn("abuse limits are LOOSER than the production defaults (the Makefile's development values?)", loose...)
	}
}

// setLimit replaces a limiter threshold when the setting is given.
func setLimit(dst *int, v int) {
	if v > 0 {
		*dst = v
	}
}
