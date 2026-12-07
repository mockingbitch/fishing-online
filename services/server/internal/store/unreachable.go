package store

import (
	"errors"
	"fmt"
)

// ErrUnreachable marks a failed connection attempt during which nobody
// answered at the transport level: every dial failed (connection refused,
// no route, name not resolved, timeout while dialling) and no TCP or unix
// socket connection to a database host was ever established.
//
// It is deliberately narrow. As soon as a transport connection exists,
// something is listening on the configured address, and whatever goes wrong
// after that - TLS refused, any authentication failure, bytes that are not
// PostgreSQL, the peer closing during startup, a failed statement, a lost
// connection - is a database (or a misconfiguration) that is present and
// wrong, never an absent one.
//
// The distinction matters to the development switch DATABASE_OPTIONAL, which
// may excuse an absent database and nothing else.
var ErrUnreachable = errors.New("database unreachable")

// classifyConnectError wraps the error of a failed pool.Acquire with
// ErrUnreachable when no transport connection has ever been established by
// this store. It does not look at the error's type or text: the store's own
// dial function is the witness (see Open).
func (s *Store) classifyConnectError(err error) error {
	if err == nil {
		return nil
	}
	if s.connected.Load() {
		return err
	}
	return fmt.Errorf("%w: %w", ErrUnreachable, err)
}
