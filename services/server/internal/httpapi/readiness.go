package httpapi

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// readyCacheTTL is how long one database ping answers /readyz. /readyz is
// open to browsers (the client polls it every 5 s to tell "database
// unavailable" from "online"), so without the cache every request would
// be a ping: with it the database sees at most one ping per TTL whatever
// the request rate. ASSUMPTION, not measured: 1 s is far below the
// client's poll interval and any orchestrator's probe period.
const readyCacheTTL = time.Second

// Readiness caches the result of the database ping. Concurrent callers
// while a ping is running wait for that ping instead of starting their own.
// One instance answers both /readyz and the ufj_db_up metric, so neither
// browsers nor scrapes can make the database see more than one ping per
// readyCacheTTL. It is itself a Pinger: NewHandler uses a *Readiness it is
// given as it is, instead of wrapping it in a second cache.
type Readiness struct {
	db     Pinger
	logger *slog.Logger
	ttl    time.Duration
	now    func() time.Time

	mu       sync.Mutex
	at       time.Time // when the cached result was taken; zero: none
	err      error
	inflight chan struct{} // closed when the running ping ends; nil: none
}

// NewReadiness returns the cached, single-flight check of db.
func NewReadiness(db Pinger, logger *slog.Logger) *Readiness {
	return &Readiness{db: db, logger: logger, ttl: readyCacheTTL, now: time.Now}
}

// Ping returns the cached result, or pings once for every caller that
// arrives while no fresh result exists. The ping runs on its own context
// (readyTimeout), so a caller that gives up does not cancel it for the
// others; ctx only bounds how long this caller waits.
func (r *Readiness) Ping(ctx context.Context) error {
	r.mu.Lock()
	if !r.at.IsZero() && r.now().Sub(r.at) < r.ttl {
		err := r.err
		r.mu.Unlock()
		return err
	}
	wait := r.inflight
	if wait == nil {
		wait = make(chan struct{})
		r.inflight = wait
		go r.ping(wait)
	}
	r.mu.Unlock()

	select {
	case <-wait:
	case <-ctx.Done():
		return ctx.Err()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}

// ping runs one database ping and publishes its result. The failure is
// logged here, once per ping, not once per request.
func (r *Readiness) ping(done chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), readyTimeout)
	err := r.db.Ping(ctx)
	cancel()
	if err != nil {
		r.logger.Warn("readiness check failed", "err", err)
	}
	r.mu.Lock()
	r.err = err
	r.at = r.now()
	r.inflight = nil
	r.mu.Unlock()
	close(done)
}
