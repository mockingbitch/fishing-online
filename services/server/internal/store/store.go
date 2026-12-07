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

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store wraps the connection pool shared by the whole process.
type Store struct {
	pool *pgxpool.Pool
	// connected is set the first time a transport connection (TCP or unix
	// socket) to a database host is established, whatever happens on it
	// afterwards. See ErrUnreachable.
	connected atomic.Bool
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

// Close releases every connection. The Store must not be used afterwards.
func (s *Store) Close() {
	s.pool.Close()
}
