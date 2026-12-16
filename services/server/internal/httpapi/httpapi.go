// Package httpapi holds the HTTP router and handlers of the server.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/ufj/server/internal/clientip"
	"github.com/ufj/server/internal/metrics"
)

// readyTimeout bounds how long /readyz waits for the database.
const readyTimeout = 2 * time.Second

// Pinger reports whether a dependency is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

// BuildInfo is what /api/v1/version reports. The Go version is not in it
// on purpose (security review N1): it tells an attacker which runtime
// advisories apply and nobody else needs it.
type BuildInfo struct {
	Version string `json:"version"`
	Phase   string `json:"phase"`
	// Commit is the source revision of the binary (set at build time with
	// -ldflags -X), "unknown" when the build did not say.
	Commit string `json:"commit"`
	// GameDataSHA256 is the hash of the game data the server runs on
	// (gamedata.Data.Hash), for a deploy to compare with the client build.
	GameDataSHA256 string `json:"gameDataSha256"`
	// GameDataFixtures lists the fixtures of that data; empty (never null)
	// for the shipped data.
	GameDataFixtures []string `json:"gameDataFixtures"`
}

type api struct {
	logger *slog.Logger
	ready  *Readiness
	info   BuildInfo
	// clientIP is the client address resolver of the account endpoints,
	// used for the request log; nil logs the TCP peer only.
	clientIP *clientip.Resolver
}

// NewHandler returns the root handler: routes wrapped in panic recovery and
// request logging, with a request id on every request. db is wrapped in a
// Readiness unless it is one already (then shared, e.g. with ufj_db_up). ws serves the
// realtime endpoint at /ws; nil leaves the route out. accounts serves the
// account endpoints; nil makes them answer 503 (a server started without a
// database). reg receives ufj_http_*; nil turns them off.
func NewHandler(logger *slog.Logger, db Pinger, info BuildInfo, ws http.Handler, accounts *Accounts, reg *metrics.Registry) http.Handler {
	if info.GameDataFixtures == nil {
		info.GameDataFixtures = []string{}
	}
	ready, shared := db.(*Readiness)
	if !shared {
		ready = NewReadiness(db, logger)
	}
	a := &api{logger: logger, ready: ready, info: info}
	if accounts != nil {
		a.clientIP = accounts.ClientIP
	}

	mux := http.NewServeMux()
	mux.Handle("/healthz", getOnly(a.handleHealthz))
	mux.Handle("/readyz", getOnly(a.handleReadyz))
	mux.Handle("/api/v1/version", getOnly(a.handleVersion))
	(&accountsAPI{a: accounts, api: a}).routes(mux)
	if ws != nil {
		// Not wrapped in getOnly: the WebSocket handshake does its own
		// method and header checks and answers in plain text.
		mux.Handle("/ws", ws)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, errorBody{Error: "not_found"})
	})

	return logRequests(logger, a.clientIP, newHTTPMetrics(reg), recoverPanics(logger, mux))
}

type errorBody struct {
	Error string `json:"error"`
}

type healthBody struct {
	Status string `json:"status"`
}

type readyBody struct {
	Status string `json:"status"`
	DB     string `json:"db"`
}

func (a *api) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthBody{Status: "ok"})
}

// handleReadyz answers from the cached ping (readiness): at most one
// database ping per readyCacheTTL however often it is asked.
func (a *api) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()

	if err := a.ready.Ping(ctx); err != nil {
		// The full error is logged once per ping (readiness.ping); the
		// response only carries a coarse reason so it cannot leak hosts or
		// credentials.
		writeJSON(w, http.StatusServiceUnavailable, readyBody{Status: "unavailable", DB: pingReason(err)})
		return
	}
	writeJSON(w, http.StatusOK, readyBody{Status: "ok", DB: "ok"})
}

func (a *api) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, a.info)
}

// ErrNotMigrated is what a Pinger returns when the process started without
// checking or migrating the database schema (the development switch
// DATABASE_OPTIONAL). Such a process is never ready, whether or not the
// database answers now: only a restart runs the migrations.
var ErrNotMigrated = errors.New("database schema was not verified at startup")

// pingReason maps a ping error to one of three stable strings.
func pingReason(err error) string {
	if errors.Is(err, ErrNotMigrated) {
		return "not_migrated"
	}
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return "timeout"
	}
	return "unreachable"
}

// getOnly answers GET and HEAD and rejects every other method with 405.
func getOnly(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeJSON(w, http.StatusMethodNotAllowed, errorBody{Error: "method_not_allowed"})
			return
		}
		h(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		// Only reachable with a programming error in a response type.
		status = http.StatusInternalServerError
		body = []byte(`{"error":"internal"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	// A failed write means the client went away; there is nobody to tell.
	_, _ = w.Write(append(body, '\n'))
}
