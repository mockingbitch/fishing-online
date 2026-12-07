package store

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/ufj/server/internal/progress"
	"github.com/ufj/server/internal/uuid"
)

func newID(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.New()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func userRecord(t *testing.T, user uuid.UUID, g uint32, at time.Time) CatchRecord {
	t.Helper()
	return CatchRecord{CatchID: newID(t), UserID: user, SpeciesID: "tilapia", WeightG: g, CaughtAt: at}
}

func pendingIDs(w *CatchWriter, user uuid.UUID) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, r := range w.Pending(user) {
		out[r.CatchID] = true
	}
	return out
}

// waitPendingEmpty waits until the writer is done with every record of user.
func waitPendingEmpty(t *testing.T, w *CatchWriter, user uuid.UUID) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(w.Pending(user)) > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("pending still holds %d records", len(w.Pending(user)))
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPendingHoldsRecordsUntilTheWriteEnds(t *testing.T) {
	db := &fakeInserter{block: make(chan struct{})}
	w, _ := testWriter(t, db, 8)
	alice, bob := newID(t), newID(t)
	a1, a2, b1 := userRecord(t, alice, 500, time.Unix(1, 0)), userRecord(t, alice, 600, time.Unix(2, 0)), userRecord(t, bob, 700, time.Unix(3, 0))
	for _, r := range []CatchRecord{a1, a2, b1} {
		if !w.Submit(r) {
			t.Fatal("Submit refused")
		}
	}
	if got := pendingIDs(w, alice); len(got) != 2 || !got[a1.CatchID] || !got[a2.CatchID] {
		t.Fatalf("alice pending = %v", got)
	}
	if got := pendingIDs(w, bob); len(got) != 1 || !got[b1.CatchID] {
		t.Fatalf("bob pending = %v", got)
	}
	if got := w.Pending(newID(t)); len(got) != 0 {
		t.Fatalf("stranger pending = %v", got)
	}
	close(db.block) // let every write through
	waitPendingEmpty(t, w, alice)
	waitPendingEmpty(t, w, bob)
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, written := db.snapshot(); len(written) != 3 {
		t.Fatalf("written %d", len(written))
	}
}

func TestPendingClearedOnEveryEnding(t *testing.T) {
	user := newID(t)
	cases := []struct {
		name string
		db   *fakeInserter
	}{
		{"written", &fakeInserter{}},
		{"permanent drop", &fakeInserter{forever: pgErr("23503")}},
		{"attempts exhausted", &fakeInserter{forever: errors.New("unable to encode value")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, _ := testWriter(t, c.db, 4)
			w.Submit(userRecord(t, user, 500, time.Unix(1, 0)))
			if err := closeWithin(t, w, 5*time.Second); err != nil {
				t.Fatal(err)
			}
			if got := w.Pending(user); len(got) != 0 {
				t.Fatalf("pending after %s: %v", c.name, got)
			}
		})
	}
	t.Run("aborted at shutdown", func(t *testing.T) {
		db := &fakeInserter{forever: pgErr("08006")}
		w, _ := testWriter(t, db, 8)
		for range 3 {
			w.Submit(userRecord(t, user, 500, time.Unix(1, 0)))
		}
		if err := closeWithin(t, w, 50*time.Millisecond); err == nil {
			t.Fatal("Close = nil, want the dropped records reported")
		}
		if got := w.Pending(user); len(got) != 0 {
			t.Fatalf("pending after abort: %v", got)
		}
	})
	t.Run("refused submit is never pending", func(t *testing.T) {
		db := &fakeInserter{block: make(chan struct{})}
		w, _ := testWriter(t, db, 1)
		accepted := 0
		for range 5 {
			if w.Submit(userRecord(t, user, 500, time.Unix(1, 0))) {
				accepted++
			}
		}
		if n := len(w.Pending(user)); n != accepted {
			t.Fatalf("pending %d, accepted %d", n, accepted)
		}
		close(db.block)
		if err := closeWithin(t, w, 5*time.Second); err != nil {
			t.Fatal(err)
		}
	})
}

func TestPendingConcurrentSubmitPendingAndClose(t *testing.T) {
	db := &fakeInserter{}
	w, _ := testWriter(t, db, 64)
	users := []uuid.UUID{newID(t), newID(t), newID(t)}
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				w.Submit(userRecord(t, users[i%3], 500, time.Unix(1, 0)))
				w.Pending(users[(i+1)%3])
			}
		}()
	}
	wg.Wait()
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	for _, u := range users {
		if got := w.Pending(u); len(got) != 0 {
			t.Fatalf("pending after Close: %d", len(got))
		}
	}
}

// fakeLister serves PlayerCatches from a slice, with an optional hook that
// runs first.
type fakeLister struct {
	mu     sync.Mutex
	stored []progress.Catch
	err    error
}

func (f *fakeLister) PlayerCatches(context.Context, uuid.UUID) ([]progress.Catch, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]progress.Catch(nil), f.stored...), f.err
}

func TestJournalReaderMergesDedupsAndSorts(t *testing.T) {
	user := newID(t)
	base := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	db := &fakeInserter{block: make(chan struct{})}
	w, _ := testWriter(t, db, 8)
	defer func() {
		close(db.block)
		if err := closeWithin(t, w, 5*time.Second); err != nil {
			t.Error(err)
		}
	}()
	early := userRecord(t, user, 400, base.Add(-time.Minute)) // pending, older than the stored one
	both := userRecord(t, user, 500, base)                    // pending and stored
	w.Submit(early)
	w.Submit(both)
	w.Submit(userRecord(t, newID(t), 900, base)) // someone else's

	// Two stored catches at the same instant sort by catch id.
	sameA := progress.Catch{CatchID: uuid.UUID{15: 1}, SpeciesID: "tilapia", WeightG: 1, CaughtAt: base.Add(time.Minute)}
	sameB := progress.Catch{CatchID: uuid.UUID{15: 2}, SpeciesID: "tilapia", WeightG: 2, CaughtAt: base.Add(time.Minute)}
	lister := &fakeLister{stored: []progress.Catch{
		sameB,
		{CatchID: both.CatchID, SpeciesID: "tilapia", WeightG: 500, CaughtAt: base},
		sameA,
	}}
	got, err := JournalReader{DB: lister, Writer: w}.Catches(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}
	want := []uuid.UUID{early.CatchID, both.CatchID, sameA.CatchID, sameB.CatchID}
	if len(got) != len(want) {
		t.Fatalf("got %d catches: %+v", len(got), got)
	}
	for i := range want {
		if got[i].CatchID != want[i] {
			t.Fatalf("order at %d: %+v", i, got)
		}
	}

	lister.err = errors.New("db down")
	if _, err := (JournalReader{DB: lister, Writer: w}).Catches(context.Background(), user); err == nil {
		t.Fatal("database error swallowed")
	}
	// Without a writer only the database is read.
	lister.err = nil
	if got, err := (JournalReader{DB: lister}).Catches(context.Background(), user); err != nil || len(got) != 3 {
		t.Fatalf("no writer: %d, %v", len(got), err)
	}
}

// TestJournalReaderReadsPendingFirst: a record committed between the two
// reads is still found, because it was in Pending when Pending was read.
func TestJournalReaderReadsPendingFirst(t *testing.T) {
	user := newID(t)
	db := &fakeInserter{block: make(chan struct{})}
	w, _ := testWriter(t, db, 4)
	rec := userRecord(t, user, 500, time.Unix(100, 0))
	w.Submit(rec)
	lister := &fakeLister{}
	r := JournalReader{DB: lister, Writer: w, betweenReads: func() {
		// The write commits and the record leaves Pending.
		close(db.block)
		waitPendingEmpty(t, w, user)
		lister.mu.Lock()
		lister.stored = append(lister.stored, progress.Catch{CatchID: rec.CatchID, SpeciesID: rec.SpeciesID, WeightG: rec.WeightG, CaughtAt: rec.CaughtAt})
		lister.mu.Unlock()
	}}
	got, err := r.Catches(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].CatchID != rec.CatchID {
		t.Fatalf("got %+v", got)
	}
	if err := closeWithin(t, w, 5*time.Second); err != nil {
		t.Fatal(err)
	}
}

// TestIntegrationJournalReaderCommitBetweenReads does the same against
// PostgreSQL: the writer's insert is held until Pending has been read, then
// committed for real before the database query.
func TestIntegrationJournalReaderCommitBetweenReads(t *testing.T) {
	s, ctx := migrated(t)
	alice, err := s.CreateUser(ctx, "alice", "Alice", testHash)
	if err != nil {
		t.Fatal(err)
	}
	sessionID := newID(t)
	started := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	rec := func(g uint32, minute int) CatchRecord {
		return CatchRecord{
			CatchID: newID(t), UserID: alice.ID, SessionID: sessionID, SessionStartedAt: started,
			SpeciesID: "tilapia", WeightG: g,
			BaitID: "corn", RodID: "basic_rod", ReelID: "basic_reel", LineID: "basic_line", HookID: "basic_hook",
			Method: "float", LocationID: "freshwater_lake_01",
			CaughtAt: started.Add(time.Duration(minute) * time.Minute),
		}
	}
	stored := rec(400, 1)
	if err := s.InsertCatch(ctx, stored); err != nil {
		t.Fatal(err)
	}
	gate := &gatedInserter{real: s, release: make(chan struct{})}
	w := newCatchWriter(gate, slog.New(slog.NewTextHandler(&syncBuffer{}, nil)), 8)
	late := rec(600, 2)
	w.Submit(late)

	r := JournalReader{DB: s, Writer: w, betweenReads: func() {
		close(gate.release)
		waitPendingEmpty(t, w, alice.ID)
	}}
	got, err := r.Catches(ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].CatchID != stored.CatchID || got[1].CatchID != late.CatchID {
		t.Fatalf("got %+v", got)
	}
	if got[1].WeightG != 600 || got[1].SpeciesID != "tilapia" || !got[1].CaughtAt.Equal(late.CaughtAt) {
		t.Fatalf("late catch = %+v", got[1])
	}
	closeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := w.Close(closeCtx); err != nil {
		t.Fatal(err)
	}
	// Now only the database has them; the reader returns the same.
	again, err := JournalReader{DB: s, Writer: w}.Catches(ctx, alice.ID)
	if err != nil || len(again) != 2 {
		t.Fatalf("after close: %d, %v", len(again), err)
	}
	if none, err := s.PlayerCatches(ctx, newID(t)); err != nil || len(none) != 0 {
		t.Fatalf("stranger: %v, %v", none, err)
	}
}

// gatedInserter holds every insert until release is closed.
type gatedInserter struct {
	real    *Store
	release chan struct{}
}

func (g *gatedInserter) InsertCatch(ctx context.Context, r CatchRecord) error {
	select {
	case <-g.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	return g.real.InsertCatch(ctx, r)
}

type fakeRecent struct {
	rows []CatchSummary
	err  error
}

func (f *fakeRecent) RecentCatches(_ context.Context, _ uuid.UUID, limit int) ([]CatchSummary, error) {
	if f.err != nil {
		return nil, f.err
	}
	return append([]CatchSummary(nil), f.rows[:min(limit, len(f.rows))]...), nil
}

func TestRecentReaderMergesPending(t *testing.T) {
	user := newID(t)
	base := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	db := &fakeInserter{block: make(chan struct{})}
	w, _ := testWriter(t, db, 8)
	defer func() {
		close(db.block)
		if err := closeWithin(t, w, 5*time.Second); err != nil {
			t.Error(err)
		}
	}()
	fresh := CatchRecord{CatchID: newID(t), UserID: user, SpeciesID: "grass_carp", WeightG: 6800, CaughtAt: base.Add(2 * time.Minute), LocationID: "freshwater_lake_01"}
	both := CatchRecord{CatchID: newID(t), UserID: user, SpeciesID: "tilapia", WeightG: 500, CaughtAt: base.Add(time.Minute), LocationID: "freshwater_lake_01"}
	w.Submit(fresh)
	w.Submit(both)
	w.Submit(CatchRecord{CatchID: newID(t), UserID: newID(t), SpeciesID: "tilapia", WeightG: 1, CaughtAt: base.Add(time.Hour)})
	stored := &fakeRecent{rows: []CatchSummary{
		{CatchID: both.CatchID, SpeciesID: "tilapia", WeightG: 500, CaughtAt: both.CaughtAt, LocationID: "freshwater_lake_01"},
		{CatchID: newID(t), SpeciesID: "common_carp", WeightG: 2000, CaughtAt: base, LocationID: "freshwater_lake_01"},
	}}
	r := RecentReader{DB: stored, Writer: w}
	got, err := r.RecentCatches(context.Background(), user, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].CatchID != fresh.CatchID || got[0].WeightG != 6800 || got[0].LocationID != "freshwater_lake_01" ||
		got[1].CatchID != both.CatchID || got[2].SpeciesID != "common_carp" {
		t.Fatalf("got %+v", got)
	}
	// The limit holds after the merge, newest first.
	if got, err := r.RecentCatches(context.Background(), user, 1); err != nil || len(got) != 1 || got[0].CatchID != fresh.CatchID {
		t.Fatalf("limit 1: %+v %v", got, err)
	}
	// Clamped like Store.RecentCatches.
	if got, _ := r.RecentCatches(context.Background(), user, 0); len(got) != MinRecentCatches {
		t.Fatalf("limit 0: %d", len(got))
	}
	stored.err = errors.New("db down")
	if _, err := r.RecentCatches(context.Background(), user, 20); err == nil {
		t.Fatal("database error swallowed")
	}
}
