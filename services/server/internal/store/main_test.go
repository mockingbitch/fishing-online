package store

import (
	"fmt"
	"os"
	"testing"
)

// TestMain says loudly when the PostgreSQL tests will not run, so a green
// result without a database is not mistaken for a tested store.
func TestMain(m *testing.M) {
	if os.Getenv("DATABASE_URL") == "" {
		fmt.Fprintln(os.Stderr, "WARNING: DATABASE_URL is not set: every PostgreSQL integration test of internal/store is SKIPPED "+
			"(migrations, constraints, users, catch records). Run `make db-up` and set DATABASE_URL to test them.")
	}
	os.Exit(m.Run())
}
