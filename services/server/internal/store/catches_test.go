package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ufj/server/internal/uuid"
)

// fakeInserter answers InsertCatch from a script of errors, one per call;
// after the script it succeeds (or keeps failing with forever, if set).
type fakeInserter struct {
	mu      sync.Mutex
	script  []error
	forever error
	calls   int
	written []CatchRecord
	block   chan struct{} // if set, every call waits for it or ctx
}

func (f *fakeInserter) InsertCatch(ctx context.Context, r CatchRecord) error {
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if len(f.script) > 0 {
		err := f.script[0]
		f.script = f.script[1:]
		if err != nil {
			return err
		}
	} else if f.forever != nil {
		return f.forever
	}
	f.written = append(f.written, r)
	return nil
}

func (f *fakeInserter) snapshot() (calls int, written []CatchRecord) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, append([]CatchRecord(nil), f.written...)
}

// syncBuffer is a log sink safe for the writer goroutine and the test.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func testWriter(t *testing.T, db catchInserter, queueLen int) (*CatchWriter, *syncBuffer) {
	t.Helper()
	logs := &syncBuffer{}
	w := newCatchWriter(db, slog.New(slog.NewTextHandler(logs, nil)), queueLen)
	w.backoffMin, w.backoffMax = time.Millisecond, 4*time.Millisecond
	return w, logs
}

func record(t *testing.T) CatchRecord {
	t.Helper()
	id, err := uuid.New()
	if err != nil {
		t.Fatal(err)
	}
	return CatchRecord{CatchID: id, SpeciesID: "common_carp", WeightG: 2300}
}

func closeWithin(t *testing.T, w *CatchWriter, d time.Duration) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	return w.Close(ctx)
}

func pgErr(code string) error {
	return fmt.Errorf("insert catch record: %w", &pgconn.PgError{Code: code, Message: "test " + code})
}

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestClassifyWriteError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want errorClass
	}{
		{"connection exception 08006", pgErr("08006"), errTransient},
		{"admin shutdown 57P01", pgErr("57P01"), errTransient},
		{"crash shutdown 57P02", pgErr("57P02"), errTransient},
		{"cannot connect now 57P03", pgErr("57P03"), errTransient},
		{"serialization failure", pgErr("40001"), errTransient},
		{"deadlock", pgErr("40P01"), errTransient},
		{"too many connections", pgErr("53300"), errTransient},
		{"disk full 53100", pgErr("53100"), errTransient},
		{"out of memory 53200", pgErr("53200"), errTransient},
		{"read-only transaction during failover 25006", pgErr("25006"), errTransient},
		{"lock not available 55P03", pgErr("55P03"), errTransient},
		{"statement cancelled 57014", pgErr("57014"), errTransient},
		{"net.Error", &net.OpError{Op: "read", Err: timeoutErr{}}, errTransient},
		{"deadline", context.DeadlineExceeded, errTransient},
		{"EOF", fmt.Errorf("read: %w", io.EOF), errTransient},
		{"unexpected EOF", io.ErrUnexpectedEOF, errTransient},
		{"closed network connection", net.ErrClosed, errTransient},
		{"pgconn closed", fmt.Errorf("x: %w", pgconn.ErrConnClosed), errTransient},

		{"numeric out of range", pgErr("22003"), errPermanent},
		{"foreign key", pgErr("23503"), errPermanent},
		{"check", pgErr("23514"), errPermanent},
		{"undefined column", pgErr("42703"), errPermanent},
		{"syntax error", pgErr("42601"), errPermanent},

		{"insufficient privilege 42501", pgErr("42501"), errOther},
		{"undefined table 42P01", pgErr("42P01"), errOther},
		{"other 25xxx (invalid transaction state)", pgErr("25001"), errOther},
		{"other 55xxx (object in use)", pgErr("55006"), errOther},
		{"other 57xxx (query canceled is 57014 only)", pgErr("57000"), errOther},

		{"feature not supported", pgErr("0A000"), errOther},
		{"program limit", pgErr("54000"), errOther},
		{"internal error", pgErr("XX000"), errOther},
		{"encode error", errors.New("unable to encode"), errOther},
	}
	for _, c := range cases {
		if got := classifyWriteError(c.err); got != c.want {
			t.Errorf("%s: class %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCatchWriterWritesQueuedRecords(t *testing.T) {
	db := &fakeInserter{}
	w, _ := testWriter(t, db, 16)
	var want []uuid.UUID
	for range 10 {
		r := record(t)
		want = append(want, r.CatchID)
		if !w.Submit(r) {
			t.Fatal("Submit refused with room in the queue")
		}
	}
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, written := db.snapshot()
	if len(written) != len(want) {
		t.Fatalf("wrote %d records, want %d", len(written), len(want))
	}
	if w.Submit(record(t)) {
		t.Error("Submit accepted after Close")
	}
	if err := closeWithin(t, w, time.Second); err != nil {
		t.Errorf("second Close: %v", err)
	}
}

func TestCatchWriterOtherErrorsTryFiveTimes(t *testing.T) {
	db := &fakeInserter{forever: errors.New("unable to encode value")}
	w, logs := testWriter(t, db, 4)
	w.Submit(record(t))
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if calls, written := db.snapshot(); calls != 5 || len(written) != 0 {
		t.Fatalf("calls %d, written %d; want 5 attempts and nothing written", calls, len(written))
	}
	if !strings.Contains(logs.String(), "write failed repeatedly") || !strings.Contains(logs.String(), "species_id=common_carp") {
		t.Errorf("drop not logged with the record:\n%s", logs)
	}
}

func TestCatchWriterOtherErrorThenSuccess(t *testing.T) {
	db := &fakeInserter{script: []error{pgErr("XX000"), pgErr("54000")}}
	w, _ := testWriter(t, db, 4)
	w.Submit(record(t))
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if calls, written := db.snapshot(); calls != 3 || len(written) != 1 {
		t.Fatalf("calls %d, written %d; want 3 and 1", calls, len(written))
	}
}

func TestCatchWriterPermanentErrorDropsAtOnce(t *testing.T) {
	db := &fakeInserter{script: []error{pgErr("23503")}}
	w, logs := testWriter(t, db, 4)
	w.Submit(record(t))
	second := record(t)
	w.Submit(second)
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatalf("Close: %v", err)
	}
	calls, written := db.snapshot()
	if calls != 2 || len(written) != 1 || written[0].CatchID != second.CatchID {
		t.Fatalf("calls %d, written %v; want the first dropped after one try and the second written", calls, written)
	}
	if !strings.Contains(logs.String(), "rejected by the database") {
		t.Errorf("drop not logged:\n%s", logs)
	}
}

func TestCatchWriterRetriesTransientErrors(t *testing.T) {
	// More transient failures than the "other" limit: they must not count.
	script := make([]error, 12)
	for i := range script {
		if i%2 == 0 {
			script[i] = pgErr("57P01")
		} else {
			script[i] = &net.OpError{Op: "dial", Err: timeoutErr{}}
		}
	}
	db := &fakeInserter{script: script}
	w, _ := testWriter(t, db, 4)
	w.Submit(record(t))
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if calls, written := db.snapshot(); calls != 13 || len(written) != 1 {
		t.Fatalf("calls %d, written %d; want 13 and 1", calls, len(written))
	}
}

func TestCatchWriterCloseDeadlineLogsLeftovers(t *testing.T) {
	db := &fakeInserter{forever: pgErr("08006")} // database down for good
	w, logs := testWriter(t, db, 8)
	for range 3 {
		w.Submit(record(t))
	}
	start := time.Now()
	err := closeWithin(t, w, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "3 records") {
		t.Fatalf("Close = %v, want an error naming 3 records", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Close took %v after its deadline", elapsed)
	}
	if n := strings.Count(logs.String(), "shutdown deadline"); n != 3 {
		t.Errorf("logged %d leftovers, want 3:\n%s", n, logs)
	}
}

func TestCatchWriterCloseAbortsARunningAttempt(t *testing.T) {
	db := &fakeInserter{block: make(chan struct{})} // the insert hangs
	w, _ := testWriter(t, db, 4)
	w.attemptTimeout = time.Hour
	w.Submit(record(t))
	start := time.Now()
	if err := closeWithin(t, w, 50*time.Millisecond); err == nil {
		t.Fatal("Close = nil, want the unwritten record reported")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Close took %v", elapsed)
	}
}

func TestCatchWriterSubmitNeverBlocks(t *testing.T) {
	db := &fakeInserter{block: make(chan struct{})}
	w, logs := testWriter(t, db, 2)
	accepted := 0
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 10 {
			if w.Submit(record(t)) {
				accepted++
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Submit blocked on a full queue")
	}
	// Two queued plus at most one taken by the writer.
	if accepted < 2 || accepted > 3 {
		t.Errorf("accepted %d of 10 with a queue of 2", accepted)
	}
	if !strings.Contains(logs.String(), "write queue is full") {
		t.Errorf("full queue not logged:\n%s", logs)
	}
	close(db.block)
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, written := db.snapshot(); len(written) != accepted {
		t.Errorf("wrote %d, want the %d accepted", len(written), accepted)
	}
}

func TestCatchWriterConcurrentSubmitAndClose(t *testing.T) {
	db := &fakeInserter{}
	w, _ := testWriter(t, db, 64)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				w.Submit(CatchRecord{})
			}
		}()
	}
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatalf("Close: %v", err)
	}
	wg.Wait()
}

// The classes of section 3 + 17 as the writer applies them: an operational
// error (full disk) is retried past the "other" limit; a missing privilege
// or table gets the five tries of "other".
func TestCatchWriterAppliesTheClassesOfSection17(t *testing.T) {
	script := make([]error, 8)
	for i := range script {
		script[i] = pgErr([]string{"53100", "25006", "55P03", "57014"}[i%4])
	}
	db := &fakeInserter{script: script}
	w, _ := testWriter(t, db, 4)
	w.Submit(record(t))
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if calls, written := db.snapshot(); calls != 9 || len(written) != 1 {
		t.Fatalf("transient: calls %d written %d; want 9 and 1", calls, len(written))
	}
	for _, code := range []string{"42501", "42P01"} {
		db := &fakeInserter{forever: pgErr(code)}
		w, logs := testWriter(t, db, 4)
		w.Submit(record(t))
		if err := closeWithin(t, w, 5*time.Second); err != nil {
			t.Fatal(err)
		}
		if calls, _ := db.snapshot(); calls != 5 || !strings.Contains(logs.String(), "write failed repeatedly") {
			t.Fatalf("%s: %d calls, want 5 then a drop:\n%s", code, calls, logs)
		}
	}
}
