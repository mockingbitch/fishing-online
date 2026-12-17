package playtest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ufj/server/internal/gamedata"
)

const gameDataDir = "../../../../packages/game-data/data"

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// lockedBuffer is a log sink safe for the writer goroutine.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// stallWriter blocks every Write until release is closed, then keeps what
// it was given.
type stallWriter struct {
	release chan struct{}
	mu      sync.Mutex
	buf     bytes.Buffer
	closed  bool
}

func (w *stallWriter) Write(p []byte) (int, error) {
	<-w.release
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func (w *stallWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	return nil
}

func lines(t *testing.T, raw []byte) []map[string]any {
	t.Helper()
	var out []map[string]any
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("line %q: %v", sc.Text(), err)
		}
		out = append(out, m)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestRecordNeverBlocks: with the disk stalled, Record returns at once,
// drops what does not fit and counts it; when the disk comes back the file
// gets a dropped line with the count where the events are missing, and
// Close writes everything that was queued.
func TestRecordNeverBlocks(t *testing.T) {
	w := &stallWriter{release: make(chan struct{})}
	logs := &lockedBuffer{}
	const queue = 16
	r := start(w, "stalled.jsonl", queue, slog.New(slog.NewTextHandler(logs, nil)))

	// A big first event fills bufio's buffer so the writer blocks in Write.
	big := strings.Repeat("x", 80<<10)
	r.Record(Event{Ev: "big", TMs: 1, D: big})
	time.Sleep(50 * time.Millisecond)

	const total = 1000
	accepted := 0
	start := time.Now()
	for i := 0; i < total; i++ {
		if r.Record(Event{Ev: EvTrack, TMs: int64(i + 2), PID: 1, D: TrackData{X: float64(i)}}) {
			accepted++
		}
	}
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Fatalf("%d Records took %v with the writer stalled", total, took)
	}
	if accepted > queue+1 || accepted < queue-1 {
		t.Fatalf("%d of %d accepted with a queue of %d", accepted, total, queue)
	}
	dropped := r.Dropped()
	if dropped != uint64(total-accepted) {
		t.Fatalf("dropped %d, want %d", dropped, total-accepted)
	}
	if !strings.Contains(logs.String(), "events dropped") || strings.Count(logs.String(), "events dropped") != 1 {
		t.Fatalf("want exactly one WARN about dropped events, log:\n%s", logs)
	}
	close(w.release)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if !w.closed {
		t.Fatal("the file was not closed")
	}
	if r.Record(Event{Ev: EvTrack}) {
		t.Fatal("Record after Close accepted an event")
	}
	got := lines(t, w.buf.Bytes())
	tracks, droppedN := 0, 0.0
	for _, m := range got {
		switch m["ev"] {
		case EvTrack:
			tracks++
		case EvDropped:
			droppedN += m["d"].(map[string]any)["n"].(float64)
		}
	}
	if tracks != accepted || droppedN != float64(dropped) {
		t.Fatalf("file has %d tracks (accepted %d) and dropped n %v (dropped %d)", tracks, accepted, droppedN, dropped)
	}
	// The dropped line sits after the events that made it and before the
	// first one after the gap (here: at the end of the queue's content).
	if got[0]["ev"] != "big" {
		t.Fatalf("first line %v", got[0]["ev"])
	}
}

// failWriter fails every Write.
type failWriter struct{ n int }

func (w *failWriter) Write(p []byte) (int, error) { w.n++; return 0, errors.New("disk full") }

// TestDiskErrorLoggedOnce: a failing disk is one ERROR line; the rest is
// discarded, Record keeps returning without blocking, Close reports it.
func TestDiskErrorLoggedOnce(t *testing.T) {
	logs := &lockedBuffer{}
	w := &failWriter{}
	r := start(w, "full.jsonl", 64, slog.New(slog.NewTextHandler(logs, nil)))
	for i := 0; i < 5000; i++ {
		r.Record(Event{Ev: EvTrack, D: TrackData{X: 1}})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.Close(ctx); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("Close: %v, want the disk error", err)
	}
	if n := strings.Count(logs.String(), "cannot write its file"); n != 1 {
		t.Fatalf("%d ERROR lines about the disk, want 1:\n%s", n, logs)
	}
}

// TestUnencodableEventSkipped: a NaN is a bug in a hook, not a disk error:
// the event is skipped and the following ones are written.
func TestUnencodableEventSkipped(t *testing.T) {
	var buf lockedBuffer
	r := start(&buf, "nan.jsonl", 8, quiet)
	r.Record(Event{Ev: EvTrack, D: TrackData{X: math.NaN()}})
	r.Record(Event{Ev: EvWeather, D: WeatherData{Kind: "rain", Intensity: 0.5}})
	if err := r.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := lines(t, []byte(buf.String()))
	if len(got) != 1 || got[0]["ev"] != EvWeather {
		t.Fatalf("lines %v", got)
	}
}

// TestOpen: the file is private, named after the start time and the pid,
// starts with the header (game data, clock, zones) and holds every event
// recorded before Close, numbers that are zero included.
func TestOpen(t *testing.T) {
	data, err := gamedata.Load(gameDataDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open("relative/dir", NewHeader(data, gameDataDir, 30), quiet); err == nil {
		t.Fatal("a relative dir was accepted")
	}
	dir := filepath.Join(t.TempDir(), "a", "record")
	r, err := Open(dir, NewHeader(data, gameDataDir, 30), quiet)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(filepath.Base(r.Path()), "server-") || !strings.HasSuffix(r.Path(), "-"+itoa(os.Getpid())+".jsonl") {
		t.Fatalf("path %s", r.Path())
	}
	r.Record(Event{Ev: EvCast, TMs: 5, Tick: 7, Zone: "z", Sess: "s", PID: 1, UID: "u", Cast: 1,
		D: CastData{Method: "float", Bait: "basic_bait", Yaw: 0, Power: 0, X: 0, Z: 0, DayFrac: 0}})
	bite := 1.5
	r.Record(Event{Ev: EvStrike, TMs: 6, D: StrikeData{Phase: "BITING", BiteTS: &bite}})
	if err := r.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{dir: DirMode, r.Path(): FileMode} {
		st, err := os.Stat(path)
		if err != nil || st.Mode().Perm() != want {
			t.Fatalf("%s: %v %v, want %v", path, st.Mode().Perm(), err, want)
		}
	}
	raw, err := os.ReadFile(r.Path())
	if err != nil {
		t.Fatal(err)
	}
	got := lines(t, raw)
	if len(got) != 3 {
		t.Fatalf("%d lines", len(got))
	}
	h := got[0]
	if h["ev"] != EvHeader {
		t.Fatalf("first line %v", h)
	}
	d := h["d"].(map[string]any)
	gd := d["game_data"].(map[string]any)
	if d["v"].(float64) != FormatVersion || d["tick_hz"].(float64) != 30 || gd["sha256"] != data.Hash || gd["dir"] != gameDataDir {
		t.Fatalf("header %v", d)
	}
	if _, ok := d["vcs_revision"]; !ok {
		t.Fatal("header without vcs_revision")
	}
	clock := d["clock"].(map[string]any)
	if clock["day_length_s"].(float64) != float64(data.Fishing.WorldClock.DayLengthS) || len(clock["periods"].([]any)) != len(data.Fishing.WorldClock.Periods) {
		t.Fatalf("clock %v", clock)
	}
	zones := d["zones"].([]any)
	if len(zones) != len(data.Zones) {
		t.Fatalf("zones %v", zones)
	}
	lake := zones[0].(map[string]any)
	for _, k := range []string{"id", "max_players", "species", "baits", "regions", "methods"} {
		if _, ok := lake[k]; !ok {
			t.Fatalf("zone without %s: %v", k, lake)
		}
	}
	if len(lake["regions"].([]any)) == 0 || len(lake["species"].([]any)) == 0 {
		t.Fatalf("zone %v", lake)
	}
	cast := got[1]["d"].(map[string]any)
	for _, k := range []string{"yaw", "power", "x", "z", "day_frac", "weather_int"} {
		if v, ok := cast[k]; !ok || v.(float64) != 0 {
			t.Fatalf("cast %v: zero %s left out", cast, k)
		}
	}
	if got[1]["uid"] != "u" || got[1]["cast"].(float64) != 1 {
		t.Fatalf("cast line %v", got[1])
	}
	if got[2]["d"].(map[string]any)["bite_t_s"].(float64) != 1.5 {
		t.Fatalf("strike %v", got[2])
	}
	// A second recorder in the same second does not overwrite the first.
	if r2, err := Open(dir, NewHeader(data, gameDataDir, 30), quiet); err == nil {
		if r2.Path() == r.Path() {
			t.Fatal("same path twice")
		}
		_ = r2.Close(context.Background())
	} else if !errors.Is(err, os.ErrExist) {
		t.Fatalf("second Open: %v", err)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
