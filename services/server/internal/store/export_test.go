package store

import "github.com/jackc/pgx/v5/pgconn"

// SetDialFuncForTest replaces the transport dial function used by stores
// opened afterwards and returns a function that restores it.
func SetDialFuncForTest(dial pgconn.DialFunc) (restore func()) {
	old := dialFunc
	dialFunc = dial
	return func() { dialFunc = old }
}
