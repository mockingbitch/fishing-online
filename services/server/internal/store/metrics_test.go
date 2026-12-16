package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ufj/server/internal/metrics"
)

func scrape(t *testing.T, reg *metrics.Registry) string {
	t.Helper()
	var b strings.Builder
	if err := reg.WriteText(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func wantMetric(t *testing.T, out, line string) {
	t.Helper()
	if !strings.Contains(out, "\n"+line+"\n") {
		t.Errorf("missing %q in\n%s", line, out)
	}
}

// TestQueryErrorTracer runs real queries through the pool's tracer: a
// failing statement is counted; no rows, a cancelled context and a ping
// are not.
func TestQueryErrorTracer(t *testing.T) {
	s, ctx := openTestStore(t)
	if got := s.QueryErrors(); got != 0 {
		t.Fatalf("fresh store: %d errors", got)
	}
	// A table that does not exist: a real database error.
	if _, err := s.pool.Exec(ctx, "SELECT * FROM ufj_no_such_table"); err == nil {
		t.Fatal("query on a missing table succeeded")
	}
	if got := s.QueryErrors(); got != 1 {
		t.Fatalf("after a failing query: %d errors, want 1", got)
	}
	// No rows: the caller's Scan reports it, the query itself succeeded.
	var n int
	err := s.pool.QueryRow(ctx, "SELECT 1 WHERE false").Scan(&n)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("QueryRow: %v, want ErrNoRows", err)
	}
	if got := s.QueryErrors(); got != 1 {
		t.Fatalf("after ErrNoRows: %d errors, want still 1", got)
	}
	// A query whose context is cancelled while it runs.
	cctx, cancel := context.WithCancel(ctx)
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()
	_, err = s.pool.Exec(cctx, "SELECT pg_sleep(5)")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled query: %v, want context.Canceled", err)
	}
	// An already cancelled context.
	_, err = s.pool.Exec(cctx, "SELECT 1")
	if err == nil {
		t.Fatal("query on a cancelled context succeeded")
	}
	if got := s.QueryErrors(); got != 1 {
		t.Fatalf("after cancelled queries: %d errors, want still 1", got)
	}
	if err := s.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if got := s.QueryErrors(); got != 1 {
		t.Fatalf("after a ping: %d errors, want still 1", got)
	}
	// An error inside a transaction (the catch writer's path).
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO ufj_no_such_table VALUES (1)")
		return err
	})
	if err == nil {
		t.Fatal("insert into a missing table succeeded")
	}
	if got := s.QueryErrors(); got != 2 {
		t.Fatalf("after a failing statement in a transaction: %d errors, want 2", got)
	}

	reg := metrics.NewRegistry()
	s.RegisterMetrics(reg)
	out := scrape(t, reg)
	wantMetric(t, out, "ufj_db_query_errors_total 2")
	// Presence only: the pool may still hold a connection released a moment
	// ago (pgx puts a connection back asynchronously after a cancel).
	for _, name := range []string{"ufj_db_pool_max_conns ", "ufj_db_pool_acquired_conns ", "ufj_db_pool_empty_acquire_total ",
		"ufj_db_pool_empty_acquire_wait_seconds_total "} {
		if !strings.Contains(out, "\n"+name) {
			t.Errorf("missing %q in\n%s", name, out)
		}
	}
}

// TestTakenUsernameIsNotAQueryError: registering a taken name, on a real
// database, leaves ufj_db_query_errors_total alone; a real constraint
// violation still counts.
func TestTakenUsernameIsNotAQueryError(t *testing.T) {
	s, ctx := migrated(t)
	if _, err := s.CreateUser(ctx, "taken_name", "Taken", testHash); err != nil {
		t.Fatal(err)
	}
	before := s.QueryErrors()
	if _, err := s.CreateUser(ctx, "taken_name", "Again", testHash); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("second CreateUser: %v, want ErrUsernameTaken", err)
	}
	if got := s.QueryErrors(); got != before {
		t.Fatalf("taken username counted as a query error: %d -> %d", before, got)
	}
	// A CHECK violation on the same table is a real error.
	if _, err := s.pool.Exec(ctx, `INSERT INTO users (username, display_name, password_hash) VALUES ('', '', '')`); err == nil {
		t.Fatal("insert of an empty user succeeded")
	}
	if got := s.QueryErrors(); got != before+1 {
		t.Fatalf("constraint violation: %d errors, want %d", got, before+1)
	}
}

func TestCountsAsQueryError(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{nil, false},
		{context.Canceled, false},
		{pgx.ErrNoRows, false},
		{context.DeadlineExceeded, true}, // the database was too slow
		{errors.New("boom"), true},
		{pgErr("23505"), true},
		// A taken username is an answer to the player, not a fault.
		{fmt.Errorf("insert user: %w", &pgconn.PgError{Code: "23505", ConstraintName: usernameUniqueName}), false},
		{&pgconn.PgError{Code: "23505", ConstraintName: "catch_records_pkey"}, true},
	} {
		if got := countsAsQueryError(c.err); got != c.want {
			t.Errorf("%v: %v, want %v", c.err, got, c.want)
		}
	}
}

// TestCatchWriterMetrics: every way a record is dropped is counted under
// its cause; retries and the queue depth are visible.
func TestCatchWriterMetrics(t *testing.T) {
	// rejected, retries_exhausted, retries.
	db := &fakeInserter{script: []error{
		pgErr("23503"), // first record: rejected at once
		pgErr("57P01"), // second: transient, retried...
		// ...then "other" errors until attempt catchOtherAttempts (5,
		// counted from the first attempt) gives up.
		errors.New("x"), errors.New("x"), errors.New("x"), errors.New("x"),
	}}
	w, _ := testWriter(t, db, 4)
	reg := metrics.NewRegistry()
	w.RegisterMetrics(reg)
	w.Submit(record(t))
	w.Submit(record(t))
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatalf("Close: %v", err)
	}
	w.Submit(record(t)) // after Close: closed
	out := scrape(t, reg)
	wantMetric(t, out, `ufj_catch_writer_dropped_total{cause="rejected"} 1`)
	wantMetric(t, out, `ufj_catch_writer_dropped_total{cause="retries_exhausted"} 1`)
	wantMetric(t, out, `ufj_catch_writer_dropped_total{cause="closed"} 1`)
	wantMetric(t, out, `ufj_catch_writer_dropped_total{cause="queue_full"} 0`)
	wantMetric(t, out, `ufj_catch_writer_dropped_total{cause="shutdown"} 0`)
	// Attempts 1-4 of the second record are retried; the fifth gives up.
	wantMetric(t, out, "ufj_catch_writer_retries_total 4")
	wantMetric(t, out, "ufj_catch_writer_queue_depth 0")

	// queue_full and shutdown: a hanging insert, a queue of 2.
	hang := &fakeInserter{block: make(chan struct{})}
	w2, _ := testWriter(t, hang, 2)
	w2.attemptTimeout = time.Hour
	reg2 := metrics.NewRegistry()
	w2.RegisterMetrics(reg2)
	w2.Submit(record(t)) // taken by run, hangs
	deadline := time.Now().Add(5 * time.Second)
	for len(w2.queue) != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	w2.Submit(record(t))
	w2.Submit(record(t))
	if ok := w2.Submit(record(t)); ok {
		t.Fatal("a full queue accepted a record")
	}
	wantMetric(t, scrape(t, reg2), "ufj_catch_writer_queue_depth 2")
	if err := closeWithin(t, w2, 50*time.Millisecond); err == nil {
		t.Fatal("Close = nil with three records unwritten")
	}
	out = scrape(t, reg2)
	wantMetric(t, out, `ufj_catch_writer_dropped_total{cause="queue_full"} 1`)
	wantMetric(t, out, `ufj_catch_writer_dropped_total{cause="shutdown"} 3`)
	if w2.droppedFor(dropShutdown) != uint64(w2.dropped) {
		t.Fatalf("shutdown counter %d, dropped %d", w2.droppedFor(dropShutdown), w2.dropped)
	}
}
