// Package store owns the PostgreSQL connection pool and the schema
// migrations. Phase 0 has no queries beyond the readiness ping.
package store

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ufj/server/internal/metrics"
)

// Store wraps the connection pool shared by the whole process.
type Store struct {
	pool *pgxpool.Pool
	// connected is set the first time a transport connection (TCP or unix
	// socket) to a database host is established, whatever happens on it
	// afterwards. See ErrUnreachable.
	connected atomic.Bool
	// queryErrors counts failed queries of every package that uses the
	// pool (auth included), through the pool's QueryTracer.
	queryErrors atomic.Uint64
}

// dialFunc opens the transport connection. Tests replace it.
var dialFunc pgconn.DialFunc = (&net.Dialer{KeepAlive: 5 * time.Minute}).DialContext

// Open creates the pool. It does not connect: the first query does, so a
// database that is down shows up in Migrate or Ping, not here.
func Open(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// pgx already redacts the password in its parse errors.
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	// Fail a connection attempt quickly so /readyz answers within its budget.
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second

	s := &Store{}
	// Every transport connection of the pool goes through here, so the
	// store knows for certain whether anything ever answered on the port.
	dial := dialFunc
	cfg.ConnConfig.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dial(ctx, network, addr)
		if err == nil {
			s.connected.Store(true)
		}
		return conn, err
	}

	// Every query, Exec and transaction statement ends in the tracer.
	cfg.ConnConfig.Tracer = errorTracer{count: &s.queryErrors}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}
	s.pool = pool
	return s, nil
}

// Ping checks that the database answers a round trip.
func (s *Store) Ping(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return errors.New("store is not open")
	}
	return s.pool.Ping(ctx)
}

// errorTracer counts queries that ended in an error
// (ufj_db_query_errors_total). A cancelled context is not counted: that is
// the caller giving up (a client that went away, the catch writer's
// shutdown), not the database failing. A deadline is counted: the
// database was too slow. pgx.ErrNoRows never reaches the tracer: QueryRow
// reports it from Scan, after the query has ended without error
// (TestQueryErrorTracer proves both).
type errorTracer struct{ count *atomic.Uint64 }

func (errorTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

func (t errorTracer) TraceQueryEnd(_ context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	if countsAsQueryError(data.Err) {
		t.count.Add(1)
	}
}

func countsAsQueryError(err error) bool {
	return err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, pgx.ErrNoRows) && !isUsernameTaken(err)
}

// isUsernameTaken is the unique violation CreateUser turns into
// ErrUsernameTaken: an expected answer to a player picking a taken name,
// not a database fault, so it does not feed ufj_db_query_errors_total (and
// its alert).
func isUsernameTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == sqlStateUniqueViolation && pgErr.ConstraintName == usernameUniqueName
}

// QueryErrors returns the number of failed queries so far.
func (s *Store) QueryErrors() uint64 { return s.queryErrors.Load() }

// RegisterMetrics exposes the pool and the query error count.
func (s *Store) RegisterMetrics(reg *metrics.Registry) {
	reg.GaugeFunc("ufj_db_pool_max_conns", "Largest number of connections the pool opens.",
		func() float64 { return float64(s.pool.Stat().MaxConns()) })
	reg.GaugeFunc("ufj_db_pool_acquired_conns", "Connections currently handed out by the pool.",
		func() float64 { return float64(s.pool.Stat().AcquiredConns()) })
	reg.CounterFunc("ufj_db_pool_empty_acquire_total",
		"Acquires that had to wait because no idle connection was free.",
		func() uint64 { return uint64(max(s.pool.Stat().EmptyAcquireCount(), 0)) })
	reg.CounterFuncFloat("ufj_db_pool_empty_acquire_wait_seconds_total",
		"Total time acquires spent waiting for a connection.",
		func() float64 { return s.pool.Stat().EmptyAcquireWaitTime().Seconds() })
	reg.CounterFunc("ufj_db_query_errors_total",
		"Queries that ended in an error, from any package (a cancelled context is not counted).",
		s.queryErrors.Load)
}

// Close releases every connection. The Store must not be used afterwards.
func (s *Store) Close() {
	s.pool.Close()
}
