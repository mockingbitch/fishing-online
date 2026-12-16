package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ufj/server/internal/auth"
	"github.com/ufj/server/internal/auth/authtest"
	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/origin"
	"github.com/ufj/server/internal/progress"
	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"
)

const gameDataDir = "../../../../packages/game-data/data"

func testRules(t *testing.T) *progress.Rules {
	t.Helper()
	data, err := gamedata.Load(gameDataDir)
	if err != nil {
		t.Fatal(err)
	}
	r, err := progress.NewRules(data)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// fakeJournalSource serves catches per user; gate, if set, holds every read
// until it is closed or the read's context ends.
type fakeJournalSource struct {
	mu      sync.Mutex
	catches map[uuid.UUID][]progress.Catch
	err     error
	gate    chan struct{}
	calls   atomic.Int32
}

func (f *fakeJournalSource) Catches(ctx context.Context, userID uuid.UUID) ([]progress.Catch, error) {
	f.calls.Add(1)
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return append([]progress.Catch(nil), f.catches[userID]...), nil
}

func (f *fakeJournalSource) add(user uuid.UUID, c progress.Catch) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.catches == nil {
		f.catches = map[uuid.UUID][]progress.Catch{}
	}
	f.catches[user] = append(f.catches[user], c)
}

type journalRig struct {
	*authRig
	src     *fakeJournalSource
	journal *Journal
}

func newJournalRig(t *testing.T) *journalRig {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mem := authtest.NewMemStore()
	cfg := auth.DefaultConfig([]byte("httpapi-test-key-0123456789abcdef-0123"))
	cfg.Limits.IPRate, cfg.Limits.IPBurst = 1e6, 1e6
	svc, err := auth.NewService(mem, cfg, logger)
	if err != nil {
		t.Fatal(err)
	}
	src := &fakeJournalSource{}
	j := NewJournal(src, testRules(t))
	h := NewHandler(logger, &fakePinger{}, testInfo, nil, &Accounts{
		Service: svc, Catches: mem, Journal: j, Origins: origin.New([]string{"http://localhost:5173"}),
	}, nil)
	return &journalRig{authRig: &authRig{t: t, h: h, svc: svc, mem: mem}, src: src, journal: j}
}

func (g *journalRig) user(token string) uuid.UUID {
	g.t.Helper()
	u, err := g.svc.Authenticate(context.Background(), token)
	if err != nil {
		g.t.Fatal(err)
	}
	return u.ID
}

func TestJournalNeedsACookie(t *testing.T) {
	g := newJournalRig(t)
	if rec := g.call(http.MethodGet, "/api/v1/me/journal", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: %d", rec.Code)
	}
	if rec := g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie("forged")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad cookie: %d", rec.Code)
	}
	if rec := g.call(http.MethodPost, "/api/v1/me/journal", "{}"); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", rec.Code)
	}
	if g.src.calls.Load() != 0 {
		t.Fatal("source read without an account")
	}
}

func TestJournalJSONShape(t *testing.T) {
	g := newJournalRig(t)
	token := g.register()
	at := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	g.src.add(g.user(token), progress.Catch{CatchID: uuid.UUID{15: 1}, SpeciesID: "common_carp", WeightG: 4810, CaughtAt: at})

	rec := g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(token))
	want := `{"species":[{"id":"common_carp","count":1,"bestG":4810,"bestClass":"trophy","bestAt":"2026-12-03T10:00:00Z","firstAt":"2026-12-03T10:00:00Z","classesSeen":["trophy"]}],` +
		`"stamps":[{"id":"first_common_carp","at":"2026-12-03T10:00:00Z"},{"id":"trophy_common_carp","at":"2026-12-03T10:00:00Z"}],` +
		`"stats":{"totalCatches":1,"totalG":4810}}` + "\n"
	if rec.Code != 200 || rec.Body.String() != want {
		t.Fatalf("%d\n got %s\nwant %s", rec.Code, rec.Body, want)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control %q", cc)
	}

	// Another account with nothing: empty lists, not null.
	other := g.call(http.MethodPost, "/api/v1/auth/register", `{"username":"bob","password":"correct horse battery","displayName":"Bob"}`)
	rec = g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(sessionOf(t, other).Value))
	if rec.Code != 200 || rec.Body.String() != `{"species":[],"stamps":[],"stats":{"totalCatches":0,"totalG":0}}`+"\n" {
		t.Fatalf("empty journal: %d %s", rec.Code, rec.Body)
	}
}

func TestJournalUnavailable(t *testing.T) {
	g := newJournalRig(t)
	token := g.register()
	g.src.err = errors.New("connection refused")
	if rec := g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(token)); rec.Code != http.StatusServiceUnavailable || errorOf(t, rec) != "unavailable" {
		t.Fatalf("source error: %d %s", rec.Code, rec.Body)
	}
	// A read that hangs answers 503 after the timeout.
	g.src.err = nil
	g.src.gate = make(chan struct{})
	start := time.Now()
	rec := g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(token))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("hanging read: %d", rec.Code)
	}
	if d := time.Since(start); d < journalTimeout-100*time.Millisecond || d > journalTimeout+2*time.Second {
		t.Errorf("answered after %v, want about %v", d, journalTimeout)
	}
	close(g.src.gate)

	// No journal service at all (no database): 503.
	h := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), &fakePinger{}, testInfo, nil, &Accounts{Service: g.svc, Catches: g.mem}, nil)
	g2 := &authRig{t: t, h: h, svc: g.svc, mem: g.mem}
	if rec := g2.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(token)); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("without a journal: %d", rec.Code)
	}
}

// TestJournalIncludesPendingRecords goes through store.JournalReader with a
// CatchWriter whose database never answers: the fish is only pending.
func TestJournalIncludesPendingRecords(t *testing.T) {
	g := newJournalRig(t)
	token := g.register()
	user := g.user(token)
	stored := &listerFunc{catches: []progress.Catch{{CatchID: uuid.UUID{15: 9}, SpeciesID: "tilapia", WeightG: 500, CaughtAt: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)}}}
	// A store whose database never answers: the record stays pending while
	// the writer retries. Open does not connect.
	db, err := store.Open(context.Background(), "postgres://ufj:x@127.0.0.1:1/ufj?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	writer := store.NewCatchWriter(db, slog.New(slog.NewTextHandler(io.Discard, nil)), 4)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		_ = writer.Close(ctx)
	})
	id, _ := uuid.New()
	writer.Submit(store.CatchRecord{CatchID: id, UserID: user, SpeciesID: "tilapia", WeightG: 600, CaughtAt: time.Date(2026, 12, 3, 9, 5, 0, 0, time.UTC)})
	g.journal.source = store.JournalReader{DB: stored, Writer: writer}

	rec := g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(token))
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	want := `{"species":[{"id":"tilapia","count":2,"bestG":600,"bestClass":"normal","bestAt":"2026-12-03T09:05:00Z","firstAt":"2026-12-03T09:00:00Z","classesSeen":["normal"]}],` +
		`"stamps":[{"id":"first_tilapia","at":"2026-12-03T09:00:00Z"}],"stats":{"totalCatches":2,"totalG":1100}}` + "\n"
	if rec.Body.String() != want {
		t.Fatalf("\n got %s\nwant %s", rec.Body, want)
	}
}

type listerFunc struct{ catches []progress.Catch }

func (l *listerFunc) PlayerCatches(context.Context, uuid.UUID) ([]progress.Catch, error) {
	return append([]progress.Catch(nil), l.catches...), nil
}

func TestJournalSingleflightAndCache(t *testing.T) {
	g := newJournalRig(t)
	token := g.register()
	user := g.user(token)
	g.src.gate = make(chan struct{})

	const n = 8
	var wg sync.WaitGroup
	codes := make([]int, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(token)).Code
		}()
	}
	// Wait until the one read is running, then let it finish.
	deadline := time.Now().Add(2 * time.Second)
	for g.src.calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // let the other requests join it
	close(g.src.gate)
	wg.Wait()
	for i, c := range codes {
		if c != 200 {
			t.Fatalf("request %d: %d", i, c)
		}
	}
	if c := g.src.calls.Load(); c != 1 {
		t.Fatalf("%d concurrent requests made %d reads, want 1", n, c)
	}
	// Cached: no new read within the TTL.
	g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(token))
	if c := g.src.calls.Load(); c != 1 {
		t.Fatalf("cached request read again (%d reads)", c)
	}
	// A landed fish drops the cache.
	g.src.add(user, progress.Catch{CatchID: uuid.UUID{15: 3}, SpeciesID: "tilapia", WeightG: 500, CaughtAt: time.Now()})
	g.journal.Invalidate(user)
	rec := g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(token))
	if c := g.src.calls.Load(); c != 2 || rec.Code != 200 {
		t.Fatalf("after Invalidate: %d reads, %d", c, rec.Code)
	}
	// After the TTL the cache is stale.
	g.journal.mu.Lock()
	g.journal.now = func() time.Time { return time.Now().Add(JournalCacheTTL) }
	g.journal.mu.Unlock()
	g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(token))
	if c := g.src.calls.Load(); c != 3 {
		t.Fatalf("after the TTL: %d reads", c)
	}
}

// TestJournalInvalidateDuringARead: a read that started before a landing is
// not cached, so the next request reads again.
func TestJournalInvalidateDuringARead(t *testing.T) {
	g := newJournalRig(t)
	token := g.register()
	user := g.user(token)
	g.src.gate = make(chan struct{})
	done := make(chan int)
	go func() { done <- g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(token)).Code }()
	deadline := time.Now().Add(2 * time.Second)
	for g.src.calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	g.journal.Invalidate(user)
	close(g.src.gate)
	if c := <-done; c != 200 {
		t.Fatalf("%d", c)
	}
	g.call(http.MethodGet, "/api/v1/me/journal", "", withCookie(token))
	if c := g.src.calls.Load(); c != 2 {
		t.Fatalf("reads %d, want 2 (the first was not cached)", c)
	}
}

// snapSource takes its snapshot when the read starts, like a SQL statement,
// then waits on gate (a slow database).
type snapSource struct {
	mu    sync.Mutex
	rows  []progress.Catch
	gate  chan struct{}
	calls atomic.Int32
}

func (s *snapSource) Catches(ctx context.Context, _ uuid.UUID) ([]progress.Catch, error) {
	s.calls.Add(1)
	s.mu.Lock()
	snap := append([]progress.Catch(nil), s.rows...)
	s.mu.Unlock()
	select {
	case <-s.gate:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return snap, nil
}

// TestJournalRequestAfterInvalidateDoesNotJoinAnOlderRead: a request that
// arrives after a landing must not share a read that started before it.
func TestJournalRequestAfterInvalidateDoesNotJoinAnOlderRead(t *testing.T) {
	src := &snapSource{gate: make(chan struct{})}
	j := NewJournal(src, testRules(t))
	user := uuid.UUID{1}
	ctx := context.Background()
	done1 := make(chan progress.View, 1)
	go func() { v, _ := j.View(ctx, user); done1 <- v }() // the panel opens
	for src.calls.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	// A fish lands: queued (pending), then Invalidate; the client refetches.
	src.mu.Lock()
	src.rows = append(src.rows, progress.Catch{CatchID: uuid.UUID{9}, SpeciesID: "tilapia", WeightG: 500, CaughtAt: time.Now()})
	src.mu.Unlock()
	j.Invalidate(user)
	done2 := make(chan progress.View, 1)
	go func() { v, _ := j.View(ctx, user); done2 <- v }()
	for src.calls.Load() < 2 {
		time.Sleep(time.Millisecond)
	}
	close(src.gate)
	if v := <-done1; v.Stats.TotalCatches != 0 {
		t.Fatalf("first read %d", v.Stats.TotalCatches)
	}
	if v := <-done2; v.Stats.TotalCatches != 1 {
		t.Fatalf("refetch after the landing sees %d catches, want 1", v.Stats.TotalCatches)
	}
	// The newer read is the one cached.
	if v, err := j.View(ctx, user); err != nil || v.Stats.TotalCatches != 1 || src.calls.Load() != 2 {
		t.Fatalf("cached view %d (%v), reads %d", v.Stats.TotalCatches, err, src.calls.Load())
	}
}
