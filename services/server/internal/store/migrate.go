package store

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

// migrationLockID is the PostgreSQL advisory lock that serialises migration
// runs, so two server processes starting together cannot both apply a step.
// The value is arbitrary and only has to stay the same.
const migrationLockID int64 = 0x75666A5F6D6967 // "ufj_mig"

// Migration is one numbered schema change.
type Migration struct {
	Version int
	Name    string
	SQL     string
}

// Checksum identifies the content of the migration. Line endings are
// normalised so a checkout with CRLF does not look like an edit.
func (m Migration) Checksum() string {
	sum := sha256.Sum256([]byte(strings.ReplaceAll(m.SQL, "\r\n", "\n")))
	return hex.EncodeToString(sum[:])
}

// appliedMigration is one row of schema_migrations.
type appliedMigration struct {
	Name     string
	Checksum string
}

var migrationFile = regexp.MustCompile(`^(\d{4})_([a-z0-9_]+)\.sql$`)

// EmbeddedMigrations returns the migrations compiled into the binary.
func EmbeddedMigrations() ([]Migration, error) {
	sub, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		return nil, fmt.Errorf("open embedded migrations: %w", err)
	}
	return LoadMigrations(sub)
}

// LoadMigrations reads every NNNN_name.sql file at the root of fsys and
// returns them ordered by version. Versions must run 1, 2, 3... without gaps
// or duplicates, which catches two branches that both added "the next" file.
func LoadMigrations(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("list migrations: %w", err)
	}

	var migrations []Migration
	for _, e := range entries {
		if e.IsDir() {
			return nil, fmt.Errorf("unexpected directory %q among migrations", e.Name())
		}
		m := migrationFile.FindStringSubmatch(e.Name())
		if m == nil {
			return nil, fmt.Errorf("migration file %q does not match NNNN_name.sql", e.Name())
		}
		version, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, fmt.Errorf("migration file %q: %w", e.Name(), err)
		}
		body, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", e.Name(), err)
		}
		if strings.TrimSpace(string(body)) == "" {
			return nil, fmt.Errorf("migration file %q is empty", e.Name())
		}
		migrations = append(migrations, Migration{Version: version, Name: m[2], SQL: string(body)})
	}

	sort.Slice(migrations, func(i, j int) bool { return migrations[i].Version < migrations[j].Version })
	for i, m := range migrations {
		if want := i + 1; m.Version != want {
			return nil, fmt.Errorf("migration versions must be 1..n without gaps or duplicates: position %d holds version %d (%s)", want, m.Version, m.Name)
		}
	}
	return migrations, nil
}

// pendingMigrations returns the migrations that still have to run, given the
// rows recorded in the database. It refuses to continue when the
// database history disagrees with the binary, because guessing there means
// running DDL against a schema nobody understands.
func pendingMigrations(all []Migration, applied map[int]appliedMigration) ([]Migration, error) {
	known := make(map[int]Migration, len(all))
	for _, m := range all {
		known[m.Version] = m
	}
	maxApplied := 0
	for version, row := range applied {
		m, ok := known[version]
		if !ok {
			return nil, fmt.Errorf("database has migration %04d_%s that this binary does not know; the binary is older than the schema", version, row.Name)
		}
		if m.Name != row.Name {
			return nil, fmt.Errorf("migration %04d is recorded as %q in the database but is %q in this binary", version, row.Name, m.Name)
		}
		if m.Checksum() != row.Checksum {
			return nil, fmt.Errorf("migration %04d_%s was edited after it was applied (checksum differs); add a new migration instead", version, m.Name)
		}
		maxApplied = max(maxApplied, version)
	}

	var pending []Migration
	for _, m := range all {
		if _, done := applied[m.Version]; done {
			continue
		}
		if m.Version < maxApplied {
			return nil, fmt.Errorf("migration %04d_%s is not applied although %04d is; the history has a hole", m.Version, m.Name, maxApplied)
		}
		pending = append(pending, m)
	}
	return pending, nil
}

// Migrate applies the embedded migrations that the database has not seen yet
// and returns how many it applied. It is safe to call on every start.
func (s *Store) Migrate(ctx context.Context, logger *slog.Logger) (int, error) {
	migrations, err := EmbeddedMigrations()
	if err != nil {
		return 0, err
	}
	return s.migrate(ctx, logger, migrations)
}

func (s *Store) migrate(ctx context.Context, logger *slog.Logger, migrations []Migration) (applied int, err error) {
	// Advisory locks belong to a session, so the whole run uses one connection.
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return 0, fmt.Errorf("acquire connection for migrations: %w", s.classifyConnectError(err))
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return 0, fmt.Errorf("take migration lock: %w", err)
	}
	defer func() {
		// Unlock even when ctx is already cancelled; otherwise the pooled
		// connection would carry the lock into its next use.
		unlockCtx := context.WithoutCancel(ctx)
		if _, unlockErr := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, migrationLockID); unlockErr != nil {
			err = errors.Join(err, fmt.Errorf("release migration lock: %w", unlockErr))
		}
	}()

	if _, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    integer     PRIMARY KEY,
			name       text        NOT NULL,
			checksum   text        NOT NULL,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
		return 0, fmt.Errorf("create schema_migrations: %w", err)
	}

	recorded, err := readApplied(ctx, conn)
	if err != nil {
		return 0, err
	}
	pending, err := pendingMigrations(migrations, recorded)
	if err != nil {
		return 0, err
	}

	for _, m := range pending {
		if err := applyOne(ctx, conn, m); err != nil {
			return applied, fmt.Errorf("apply migration %04d_%s: %w", m.Version, m.Name, err)
		}
		applied++
		logger.InfoContext(ctx, "migration applied", "version", m.Version, "name", m.Name)
	}
	return applied, nil
}

func readApplied(ctx context.Context, q *pgxpool.Conn) (map[int]appliedMigration, error) {
	rows, err := q.Query(ctx, `SELECT version, name, checksum FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	defer rows.Close()

	applied := make(map[int]appliedMigration)
	for rows.Next() {
		var (
			version int
			row     appliedMigration
		)
		if err := rows.Scan(&version, &row.Name, &row.Checksum); err != nil {
			return nil, fmt.Errorf("scan schema_migrations: %w", err)
		}
		applied[version] = row
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	return applied, nil
}

// applyOne runs one migration and records it in the same transaction, so a
// failing step leaves neither half-applied DDL nor a false record.
func applyOne(ctx context.Context, conn *pgxpool.Conn, m Migration) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	// Rollback after a successful Commit is a no-op that reports ErrTxClosed.
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	// No arguments: pgx then uses the simple protocol, which accepts the
	// several statements a migration file contains.
	if _, err := tx.Exec(ctx, m.SQL); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version, name, checksum) VALUES ($1, $2, $3)`, m.Version, m.Name, m.Checksum()); err != nil {
		return fmt.Errorf("record: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}
