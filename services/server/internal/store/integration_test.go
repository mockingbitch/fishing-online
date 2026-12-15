package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ufj/server/internal/uuid"
)

// openTestStore connects to DATABASE_URL and confines the test to a schema
// of its own, so it never touches the tables of the development database.
// The test is skipped when DATABASE_URL is not set.
func openTestStore(t *testing.T) (*Store, context.Context) {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL is not set; skipping PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatalf("random schema name: %v", err)
	}
	schema := "ufj_test_" + hex.EncodeToString(suffix)

	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect to DATABASE_URL: %v", err)
	}
	ident := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+ident); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanupCtx, "DROP SCHEMA "+ident+" CASCADE"); err != nil {
			t.Errorf("drop schema %s: %v", schema, err)
		}
		if err := admin.Close(cleanupCtx); err != nil {
			t.Errorf("close admin connection: %v", err)
		}
	})

	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	s, err := Open(ctx, u.String())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(s.Close)
	return s, ctx
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestIntegrationPing(t *testing.T) {
	s, ctx := openTestStore(t)
	if err := s.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

func TestIntegrationMigrateIsIdempotent(t *testing.T) {
	s, ctx := openTestStore(t)
	want, err := EmbeddedMigrations()
	if err != nil {
		t.Fatalf("EmbeddedMigrations: %v", err)
	}

	applied, err := s.Migrate(ctx, discardLogger())
	if err != nil {
		t.Fatalf("first Migrate: %v", err)
	}
	if applied != len(want) {
		t.Errorf("first Migrate applied %d, want %d", applied, len(want))
	}

	applied, err = s.Migrate(ctx, discardLogger())
	if err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	if applied != 0 {
		t.Errorf("second Migrate applied %d, want 0", applied)
	}

	var recorded int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&recorded); err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}
	if recorded != len(want) {
		t.Errorf("schema_migrations has %d rows, want %d", recorded, len(want))
	}

	for _, table := range []string{"users", "game_sessions", "catch_records", "schema_migrations"} {
		var exists bool
		err := s.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1)`,
			table).Scan(&exists)
		if err != nil {
			t.Fatalf("look up table %s: %v", table, err)
		}
		if !exists {
			t.Errorf("table %s does not exist after Migrate", table)
		}
	}
}

func TestIntegrationConcurrentMigrateAppliesOnce(t *testing.T) {
	s, ctx := openTestStore(t)
	want, err := EmbeddedMigrations()
	if err != nil {
		t.Fatalf("EmbeddedMigrations: %v", err)
	}

	const runners = 4
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		total int
	)
	for range runners {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := s.Migrate(ctx, discardLogger())
			if err != nil {
				t.Errorf("concurrent Migrate: %v", err)
				return
			}
			mu.Lock()
			total += n
			mu.Unlock()
		}()
	}
	wg.Wait()
	if total != len(want) {
		t.Errorf("%d runners applied %d migrations in total, want %d", runners, total, len(want))
	}
}

func TestIntegrationFailedMigrationRollsBack(t *testing.T) {
	s, ctx := openTestStore(t)
	broken := []Migration{
		{Version: 1, Name: "ok", SQL: `CREATE TABLE kept (id integer PRIMARY KEY);`},
		{Version: 2, Name: "broken", SQL: `CREATE TABLE half_done (id integer PRIMARY KEY); SELECT * FROM table_that_does_not_exist;`},
	}

	applied, err := s.migrate(ctx, discardLogger(), broken)
	if err == nil {
		t.Fatal("migrate succeeded, want error from the broken step")
	}
	if applied != 1 {
		t.Errorf("applied = %d, want 1", applied)
	}

	var versions []int
	rows, err := s.pool.Query(ctx, `SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	versions, err = pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		t.Fatalf("collect versions: %v", err)
	}
	if len(versions) != 1 || versions[0] != 1 {
		t.Errorf("recorded versions = %v, want [1]", versions)
	}

	var halfDone bool
	if err := s.pool.QueryRow(ctx, `SELECT to_regclass('half_done') IS NOT NULL`).Scan(&halfDone); err != nil {
		t.Fatalf("look up half_done: %v", err)
	}
	if halfDone {
		t.Error("table from the failed migration survived; the step was not rolled back")
	}

	// An applied migration whose SQL changed must stop the run.
	edited := []Migration{{Version: 1, Name: "ok", SQL: `CREATE TABLE kept (id bigint PRIMARY KEY);`}}
	if _, err := s.migrate(ctx, discardLogger(), edited); err == nil || !strings.Contains(err.Error(), "edited after") {
		t.Errorf("migrate with an edited migration: error = %v, want a checksum mismatch", err)
	}

	// The lock must be free again, or the next start would hang.
	if _, err := s.migrate(ctx, discardLogger(), broken[:1]); err != nil {
		t.Errorf("migrate after a failed run: %v", err)
	}
}

// testHash is a syntactically valid argon2id PHC string; the schema checks
// only the prefix.
const testHash = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0c2FsdA$aGFzaGhhc2hoYXNoaGFzaGhhc2hoYXNoaGFzaGhhc2g"

func migrated(t *testing.T) (*Store, context.Context) {
	t.Helper()
	s, ctx := openTestStore(t)
	if _, err := s.Migrate(ctx, discardLogger()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return s, ctx
}

func wantSQLState(t *testing.T, err error, codes ...string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("error = %v, want a PostgreSQL error with code %v", err, codes)
	}
	for _, c := range codes {
		if pgErr.Code == c {
			return
		}
	}
	t.Fatalf("SQLSTATE = %s (%s, constraint %q), want one of %v", pgErr.Code, pgErr.Message, pgErr.ConstraintName, codes)
}

func schemaVersion(t *testing.T, s *Store, ctx context.Context) int {
	t.Helper()
	var v int
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(max(version), 0) FROM schema_migrations`).Scan(&v); err != nil {
		t.Fatalf("read schema version: %v", err)
	}
	return v
}

func TestIntegrationMigration0002RefusesNonEmptyTables(t *testing.T) {
	all, err := EmbeddedMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"users", "catch_records"} {
		t.Run(table, func(t *testing.T) {
			s, ctx := openTestStore(t)
			if _, err := s.migrate(ctx, discardLogger(), all[:1]); err != nil {
				t.Fatalf("migrate to 0001: %v", err)
			}
			var userID string
			if err := s.pool.QueryRow(ctx, `INSERT INTO users (display_name) VALUES ('old') RETURNING id`).Scan(&userID); err != nil {
				t.Fatalf("insert v1 user: %v", err)
			}
			if table == "catch_records" {
				// Only catch_records has rows when 0002 runs.
				var sessionID string
				if err := s.pool.QueryRow(ctx, `INSERT INTO game_sessions (location_id) VALUES ('l') RETURNING id`).Scan(&sessionID); err != nil {
					t.Fatal(err)
				}
				if _, err := s.pool.Exec(ctx, `
					INSERT INTO catch_records (player_id, session_id, fish_species_id, weight, length, bait_id, rod_id,
						reel_id, fishing_method, location_id, caught_at, validation_status)
					VALUES ($1, $2, 'c', 1, 1, 'b', 'r', 'e', 'float', 'l', now(), 'v')`, userID, sessionID); err != nil {
					t.Fatal(err)
				}
				// users must be empty for this case, so the check on
				// catch_records is what fires: detach the row first.
				if _, err := s.pool.Exec(ctx, `ALTER TABLE catch_records DROP CONSTRAINT catch_records_player_id_fkey`); err != nil {
					t.Fatal(err)
				}
				if _, err := s.pool.Exec(ctx, `DELETE FROM users`); err != nil {
					t.Fatal(err)
				}
			}

			_, err := s.Migrate(ctx, discardLogger())
			if err == nil {
				t.Fatal("Migrate succeeded on a non-empty table")
			}
			if !strings.Contains(err.Error(), "0002_auth_and_catches requires empty users and catch_records") {
				t.Fatalf("error = %v, want the 0002 refusal", err)
			}
			if v := schemaVersion(t, s, ctx); v != 1 {
				t.Errorf("schema version after the refusal = %d, want 1", v)
			}
			var hasUsername bool
			if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
				WHERE table_schema = current_schema() AND table_name = 'users' AND column_name = 'username')`).Scan(&hasUsername); err != nil {
				t.Fatal(err)
			}
			if hasUsername {
				t.Error("users.username exists after the refused migration: 0002 was not rolled back")
			}
		})
	}
}

func TestIntegrationSchemaConstraints(t *testing.T) {
	s, ctx := migrated(t)
	if v := schemaVersion(t, s, ctx); v != 3 {
		t.Fatalf("schema version = %d, want 3", v)
	}

	// Named constraints of 0002.
	rows, err := s.pool.Query(ctx, `
		SELECT conname, pg_get_constraintdef(c.oid)
		FROM pg_constraint c JOIN pg_class r ON r.oid = c.conrelid JOIN pg_namespace n ON n.oid = r.relnamespace
		WHERE n.nspname = current_schema() AND r.relname IN ('users', 'catch_records')`)
	if err != nil {
		t.Fatal(err)
	}
	defs := map[string]string{}
	for rows.Next() {
		var name, def string
		if err := rows.Scan(&name, &def); err != nil {
			t.Fatal(err)
		}
		defs[name] = def
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for name, wantIn := range map[string]string{
		"users_username_key":                    "UNIQUE (username)",
		"catch_records_catch_id_key":            "UNIQUE (catch_id)",
		"catch_records_validation_status_check": "'validated'",
	} {
		if def, ok := defs[name]; !ok || !strings.Contains(def, wantIn) {
			t.Errorf("constraint %s = %q (present %v), want it to contain %q", name, def, ok, wantIn)
		}
	}

	var userID, sessionID string
	if err := s.pool.QueryRow(ctx,
		`INSERT INTO users (username, display_name, password_hash) VALUES ('tester', 'Tester', $1) RETURNING id`, testHash).Scan(&userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := s.pool.QueryRow(ctx,
		`INSERT INTO game_sessions (location_id) VALUES ($1) RETURNING id`, "test_lake").Scan(&sessionID); err != nil {
		t.Fatalf("insert game session: %v", err)
	}

	const insertCatch = `
		INSERT INTO catch_records
			(catch_id, player_id, session_id, fish_species_id, weight_g, bait_id, rod_id, reel_id, line_id, hook_id,
			 fishing_method, location_id, validation_status, caught_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, now())
		RETURNING id`
	catchArgs := func(catchID string, changes map[int]any) []any {
		args := []any{catchID, userID, sessionID, "common_carp", 2350, "corn", "rod_a", "reel_a", "line_a", "hook_a", "float", "test_lake", "validated"}
		for i, v := range changes {
			args[i] = v
		}
		return args
	}
	const firstCatch = "11111111-1111-4111-8111-111111111111"
	var rowID int64
	if err := s.pool.QueryRow(ctx, insertCatch, catchArgs(firstCatch, nil)...).Scan(&rowID); err != nil {
		t.Fatalf("insert catch record: %v", err)
	}

	const (
		foreignKeyViolation = "23503"
		checkViolation      = "23514"
		uniqueViolation     = "23505"
		notNullViolation    = "23502"
		unknownID           = "00000000-0000-0000-0000-000000000000"
	)
	fresh := func(n int) string { return fmt.Sprintf("22222222-2222-4222-8222-%012d", n) }
	rejected := []struct {
		name string
		args []any
		code string
	}{
		{"duplicate catch_id", catchArgs(firstCatch, nil), uniqueViolation},
		{"validation status x", catchArgs(fresh(1), map[int]any{12: "x"}), checkViolation},
		{"empty validation status", catchArgs(fresh(2), map[int]any{12: ""}), checkViolation},
		{"unknown player", catchArgs(fresh(3), map[int]any{1: unknownID}), foreignKeyViolation},
		{"unknown session", catchArgs(fresh(4), map[int]any{2: unknownID}), foreignKeyViolation},
		{"zero weight", catchArgs(fresh(5), map[int]any{4: 0}), checkViolation},
		{"empty species", catchArgs(fresh(6), map[int]any{3: ""}), checkViolation},
		{"empty line", catchArgs(fresh(7), map[int]any{8: ""}), checkViolation},
		{"empty hook", catchArgs(fresh(8), map[int]any{9: ""}), checkViolation},
		{"null catch_id", catchArgs(fresh(9), map[int]any{0: nil}), notNullViolation},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			var id int64
			wantSQLState(t, s.pool.QueryRow(ctx, insertCatch, tc.args...).Scan(&id), tc.code)
		})
	}

	users := []struct {
		name, username, hash, code string
	}{
		{"duplicate username", "tester", testHash, uniqueViolation},
		{"upper case username", "Tester2", testHash, checkViolation},
		{"short username", "ab", testHash, checkViolation},
		{"username starting with a digit", "1abc", testHash, checkViolation},
		{"username too long", strings.Repeat("a", 21), testHash, checkViolation},
		{"hash that is not argon2id", "tester3", "$2b$10$abcdefghijklmnopqrstuv", checkViolation},
	}
	for _, tc := range users {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.pool.Exec(ctx, `INSERT INTO users (username, display_name, password_hash) VALUES ($1, 'X', $2)`, tc.username, tc.hash)
			wantSQLState(t, err, tc.code)
		})
	}
	if _, err := s.pool.Exec(ctx, `UPDATE users SET session_epoch = -1 WHERE id = $1`, userID); err == nil {
		t.Error("negative session_epoch accepted")
	}

	// A user with catch records cannot be deleted from under them. ON DELETE
	// RESTRICT reports restrict_violation since PostgreSQL 18 and
	// foreign_key_violation before that.
	const restrictViolation = "23001"
	_, err = s.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	wantSQLState(t, err, restrictViolation, foreignKeyViolation)
}

func TestIntegrationUsers(t *testing.T) {
	s, ctx := migrated(t)

	u, err := s.CreateUser(ctx, "angler_01", "Anh Câu", testHash)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.ID == uuid.Nil || u.DisplayName != "Anh Câu" || u.Epoch != 0 {
		t.Fatalf("CreateUser = %+v", u)
	}
	if _, err := s.CreateUser(ctx, "angler_01", "Other", testHash); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("second CreateUser: %v, want ErrUsernameTaken", err)
	}
	// Display names need not be unique.
	if _, err := s.CreateUser(ctx, "angler_02", "Anh Câu", testHash); err != nil {
		t.Fatalf("CreateUser with a shared display name: %v", err)
	}
	if _, err := s.CreateUser(ctx, "Bad Name", "X", testHash); err == nil || errors.Is(err, ErrUsernameTaken) {
		t.Errorf("CreateUser with an invalid username: %v, want a non-taken error", err)
	}

	got, hash, err := s.UserByUsername(ctx, "angler_01")
	if err != nil || got != u || hash != testHash {
		t.Fatalf("UserByUsername = %+v, %q, %v; want %+v", got, hash, err, u)
	}
	if _, _, err := s.UserByUsername(ctx, "nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("UserByUsername(nobody): %v, want ErrNotFound", err)
	}
	if got, err := s.UserByID(ctx, u.ID); err != nil || got != u {
		t.Fatalf("UserByID = %+v, %v", got, err)
	}
	if _, err := s.UserByID(ctx, uuid.Nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("UserByID(nil): %v, want ErrNotFound", err)
	}

	// BumpEpoch moves only from the expected value.
	epoch, ok, err := s.BumpEpoch(ctx, u.ID, 0)
	if err != nil || !ok || epoch != 1 {
		t.Fatalf("BumpEpoch(0) = %d, %v, %v; want 1, true", epoch, ok, err)
	}
	if epoch, ok, err := s.BumpEpoch(ctx, u.ID, 0); err != nil || ok || epoch != 0 {
		t.Fatalf("stale BumpEpoch(0) = %d, %v, %v; want 0, false, nil", epoch, ok, err)
	}
	if got, _ := s.UserByID(ctx, u.ID); got.Epoch != 1 {
		t.Errorf("epoch after a stale bump = %d, want 1", got.Epoch)
	}
	if _, ok, err := s.BumpEpoch(ctx, uuid.Nil, 0); err != nil || ok {
		t.Errorf("BumpEpoch(unknown) = %v, %v; want false, nil", ok, err)
	}

	// Two logouts racing on the same epoch: exactly one wins.
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		wins int
	)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, ok, err := s.BumpEpoch(ctx, u.ID, 1)
			if err != nil {
				t.Errorf("concurrent BumpEpoch: %v", err)
			}
			if ok {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Errorf("%d concurrent bumps from epoch 1 succeeded, want 1", wins)
	}
}

func TestIntegrationCatchWriterAndRecentCatches(t *testing.T) {
	s, ctx := migrated(t)
	alice, err := s.CreateUser(ctx, "alice", "Alice", testHash)
	if err != nil {
		t.Fatal(err)
	}
	bob, err := s.CreateUser(ctx, "bob", "Bob", testHash)
	if err != nil {
		t.Fatal(err)
	}
	sessionID, _ := uuid.New()
	started := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	rec := func(user uuid.UUID, species string, weight uint32, minute int) CatchRecord {
		id, err := uuid.New()
		if err != nil {
			t.Fatal(err)
		}
		return CatchRecord{
			CatchID: id, UserID: user, SessionID: sessionID, SessionStartedAt: started,
			SpeciesID: species, WeightG: weight,
			BaitID: "corn", RodID: "basic_rod", ReelID: "basic_reel", LineID: "basic_line", HookID: "basic_hook",
			Method: "float", LocationID: "freshwater_lake_01",
			CaughtAt:       started.Add(time.Duration(minute) * time.Minute),
			GameDataSHA256: testDataHash,
		}
	}

	logs := &syncBuffer{}
	first := rec(alice.ID, "common_carp", 2300, 1)
	// ON CONFLICT for real: the same record inserted twice is two
	// successes and one row.
	for i := range 2 {
		if err := s.InsertCatch(ctx, first); err != nil {
			t.Fatalf("InsertCatch #%d of the same record: %v", i+1, err)
		}
	}
	var dup int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM catch_records WHERE catch_id = $1`, first.CatchID.String()).Scan(&dup); err != nil || dup != 1 {
		t.Fatalf("rows for one catch_id after two inserts: %d (%v), want 1", dup, err)
	}
	w := NewCatchWriter(s, slog.New(slog.NewTextHandler(logs, nil)), 0)
	w.Submit(first)
	w.Submit(first) // the same landing submitted twice: stored once
	for i := 2; i <= 60; i++ {
		w.Submit(rec(alice.ID, "tilapia", uint32(100+i), i))
	}
	w.Submit(rec(bob.ID, "grass_carp", 4000, 5))
	unknownUser, _ := uuid.New()
	w.Submit(rec(unknownUser, "tilapia", 150, 7)) // FK violation: permanent, dropped
	closeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := w.Close(closeCtx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !strings.Contains(logs.String(), "rejected by the database") || !strings.Contains(logs.String(), unknownUser.String()) {
		t.Errorf("rejected record not logged with its fields:\n%s", logs)
	}
	// The duplicates were not "rejected": only the unknown user's record was.
	if n := strings.Count(logs.String(), "rejected by the database"); n != 1 || strings.Contains(logs.String(), "catch_id="+first.CatchID.String()) {
		t.Errorf("a duplicate submit was treated as an error (%d rejections):\n%s", n, logs)
	}

	var sessions, catches int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM game_sessions WHERE id = $1 AND ended_at IS NULL AND started_at = $2`,
		sessionID.String(), started).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM catch_records`).Scan(&catches); err != nil {
		t.Fatal(err)
	}
	if sessions != 1 || catches != 61 {
		t.Fatalf("game_sessions %d, catch_records %d; want 1 and 61 (60 Alice, 1 Bob)", sessions, catches)
	}
	var lineID, hookID, method, status string
	var weight int32
	if err := s.pool.QueryRow(ctx, `SELECT line_id, hook_id, fishing_method, validation_status, weight_g FROM catch_records WHERE catch_id = $1`,
		first.CatchID.String()).Scan(&lineID, &hookID, &method, &status, &weight); err != nil {
		t.Fatal(err)
	}
	if lineID != "basic_line" || hookID != "basic_hook" || method != "float" || status != "validated" || weight != 2300 {
		t.Errorf("stored row: %s %s %s %s %d", lineID, hookID, method, status, weight)
	}

	for _, c := range []struct{ limit, want int }{{-5, 1}, {0, 1}, {1, 1}, {20, 20}, {50, 50}, {51, 50}, {1000, 50}} {
		got, err := s.RecentCatches(ctx, alice.ID, c.limit)
		if err != nil {
			t.Fatalf("RecentCatches(%d): %v", c.limit, err)
		}
		if len(got) != c.want {
			t.Errorf("RecentCatches(limit %d) returned %d, want %d", c.limit, len(got), c.want)
		}
		for i := 1; i < len(got); i++ {
			if got[i].CaughtAt.After(got[i-1].CaughtAt) {
				t.Fatalf("not newest first at %d", i)
			}
		}
	}
	latest, _ := s.RecentCatches(ctx, alice.ID, 1)
	if latest[0].SpeciesID != "tilapia" || latest[0].WeightG != 160 || !latest[0].CaughtAt.Equal(started.Add(60*time.Minute)) ||
		latest[0].LocationID != "freshwater_lake_01" {
		t.Errorf("latest catch = %+v", latest[0])
	}
	bobs, _ := s.RecentCatches(ctx, bob.ID, 20)
	if len(bobs) != 1 || bobs[0].SpeciesID != "grass_carp" {
		t.Errorf("Bob's catches = %+v", bobs)
	}
	nobody, err := s.RecentCatches(ctx, unknownUser, 20)
	if err != nil || nobody == nil || len(nobody) != 0 {
		t.Errorf("RecentCatches(unknown) = %v, %v; want an empty, non-nil slice", nobody, err)
	}
}

// testDataHash is a well-formed game data hash.
var testDataHash = strings.Repeat("0123456789abcdef", 4)

// 0003 adds game_sessions.game_data_sha256 to a database that already holds
// sessions and catches: the old rows stay, with NULL.
func TestIntegrationMigration0003KeepsOldSessions(t *testing.T) {
	all, err := EmbeddedMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 3 || all[2].Name != "game_data_hash" {
		t.Fatalf("migration 3 is %+v, want game_data_hash", all[2])
	}
	s, ctx := openTestStore(t)
	if _, err := s.migrate(ctx, discardLogger(), all[:2]); err != nil {
		t.Fatalf("migrate to 0002: %v", err)
	}
	user, err := s.CreateUser(ctx, "olduser", "Old", testHash)
	if err != nil {
		t.Fatal(err)
	}
	sessionID, _ := uuid.New()
	catchID, _ := uuid.New()
	started := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	// The insert of 0002's schema, without the new column.
	if _, err := s.pool.Exec(ctx, `INSERT INTO game_sessions (id, location_id, started_at) VALUES ($1, 'freshwater_lake_01', $2)`,
		sessionID.String(), started); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO catch_records (catch_id, player_id, session_id, fish_species_id, weight_g, bait_id, rod_id, reel_id,
			line_id, hook_id, fishing_method, location_id, caught_at, validation_status)
		VALUES ($1, $2, $3, 'tilapia', 300, 'b', 'r', 'e', 'l', 'h', 'float', 'freshwater_lake_01', $4, 'validated')`,
		catchID.String(), user.ID.String(), sessionID.String(), started); err != nil {
		t.Fatal(err)
	}
	if applied, err := s.Migrate(ctx, discardLogger()); err != nil || applied != 1 {
		t.Fatalf("Migrate over 0002 data: applied %d, %v; want 1", applied, err)
	}
	var hash *string
	if err := s.pool.QueryRow(ctx, `SELECT game_data_sha256 FROM game_sessions WHERE id = $1`, sessionID.String()).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if hash != nil {
		t.Errorf("old session has game data hash %q, want NULL", *hash)
	}
	var catches int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM catch_records`).Scan(&catches); err != nil || catches != 1 {
		t.Fatalf("catches after 0003: %d (%v), want 1", catches, err)
	}
}

// The session row of a catch records the game data hash; a record without a
// valid one still lands, its session with NULL, and the writer says so. The
// column itself refuses anything but 64 lowercase hex characters.
func TestIntegrationGameDataHash(t *testing.T) {
	s, ctx := migrated(t)
	user, err := s.CreateUser(ctx, "hasher", "Hasher", testHash)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	newRec := func(hash string) CatchRecord {
		catchID, _ := uuid.New()
		sessionID, _ := uuid.New()
		return CatchRecord{
			CatchID: catchID, UserID: user.ID, SessionID: sessionID, SessionStartedAt: started,
			SpeciesID: "tilapia", WeightG: 400,
			BaitID: "bran", RodID: "basic_rod", ReelID: "basic_reel", LineID: "basic_line", HookID: "basic_hook",
			Method: "float", LocationID: "freshwater_lake_01", CaughtAt: started.Add(time.Minute),
			GameDataSHA256: hash,
		}
	}
	stored := func(rec CatchRecord) *string {
		t.Helper()
		var hash *string
		if err := s.pool.QueryRow(ctx, `
			SELECT g.game_data_sha256 FROM catch_records c JOIN game_sessions g ON g.id = c.session_id
			WHERE c.catch_id = $1`, rec.CatchID.String()).Scan(&hash); err != nil {
			t.Fatalf("catch %s (hash %q) not stored: %v", rec.CatchID, rec.GameDataSHA256, err)
		}
		return hash
	}

	good := newRec(testDataHash)
	if err := s.InsertCatch(ctx, good); err != nil {
		t.Fatal(err)
	}
	if h := stored(good); h == nil || *h != testDataHash {
		t.Errorf("stored hash %v, want %s", h, testDataHash)
	}
	for _, bad := range []string{"", "ABC", strings.ToUpper(testDataHash)} {
		rec := newRec(bad)
		if err := s.InsertCatch(ctx, rec); err != nil {
			t.Fatalf("hash %q: %v; the fish must not be lost to the hash", bad, err)
		}
		if h := stored(rec); h != nil {
			t.Errorf("hash %q stored as %q, want NULL", bad, *h)
		}
	}

	// Through the writer: written, with a warning.
	logs := &syncBuffer{}
	w := NewCatchWriter(s, slog.New(slog.NewTextHandler(logs, nil)), 0)
	empty := newRec("")
	w.Submit(empty)
	w.Submit(newRec(testDataHash))
	closeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := w.Close(closeCtx); err != nil {
		t.Fatal(err)
	}
	if h := stored(empty); h != nil {
		t.Errorf("writer stored %q for an empty hash", *h)
	}
	if n := strings.Count(logs.String(), "catch without game data hash"); n != 1 || strings.Contains(logs.String(), "rejected by the database") {
		t.Errorf("want exactly one warning and no rejection:\n%s", logs)
	}

	// The CHECK of 0003.
	for _, bad := range []string{"", "abc", strings.ToUpper(testDataHash), testDataHash + "0"} {
		id, _ := uuid.New()
		_, err := s.pool.Exec(ctx, `INSERT INTO game_sessions (id, location_id, game_data_sha256) VALUES ($1, 'l', $2)`, id.String(), bad)
		wantSQLState(t, err, "23514")
	}
}
