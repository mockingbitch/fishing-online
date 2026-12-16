package session

import (
	"bytes"
	"context"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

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

func wantLine(t *testing.T, out, line string) {
	t.Helper()
	if !strings.Contains(out, "\n"+line+"\n") {
		t.Errorf("missing line %q in\n%s", line, out)
	}
}

// TestRoomMetrics drives a real session with a hand-stepped ticker and
// reads the series the way Prometheus would.
func TestRoomMetrics(t *testing.T) {
	reg := metrics.NewRegistry()
	h := newHarness(t, func(c *Config) { c.Metrics = reg })
	zone := lakeZone(t)
	z := `{zone="` + zone.ID + `"}`

	// Every zone is there before anyone joins, with its capacity.
	out := scrape(t, reg)
	for id, zd := range loadData(t).Zones {
		wantLine(t, out, `ufj_room_players{zone="`+id+`"} 0`)
		wantLine(t, out, `ufj_room_capacity{zone="`+id+`"} `+itoa(zd.MaxPlayers))
		wantLine(t, out, `ufj_room_ticks_total{zone="`+id+`"} 0`)
	}

	m, _ := h.join("An")
	const n = 7
	for i := 0; i < n; i++ {
		h.tick()
	}
	s := h.mgr.session(zone.ID)
	afterTick(t, s)
	out = scrape(t, reg)
	wantLine(t, out, "ufj_room_ticks_total"+z+" "+itoa(n))
	wantLine(t, out, "ufj_room_tick_seconds_count"+z+" "+itoa(n))
	wantLine(t, out, `ufj_room_tick_seconds_bucket{zone="`+zone.ID+`",le="+Inf"} `+itoa(n))
	wantLine(t, out, "ufj_room_players"+z+" 1")
	wantLine(t, out, "ufj_room_angler_resets_total"+z+" 0")
	wantLine(t, out, "ufj_room_catches_lost_total"+z+" 0")

	// The room's own counters are copied out on the next tick.
	if err := s.runOnRoom(context.Background(), func(r *room) {
		r.counters.fishResets = 3
		r.counters.catchesLost = 2
	}); err != nil {
		t.Fatal(err)
	}
	m.Leave(ReasonLeft)
	h.tick()
	afterTick(t, s)
	out = scrape(t, reg)
	wantLine(t, out, "ufj_room_angler_resets_total"+z+" 3")
	wantLine(t, out, "ufj_room_catches_lost_total"+z+" 2")
	wantLine(t, out, "ufj_room_players"+z+" 0")
	wantLine(t, out, "ufj_room_ticks_total"+z+" "+itoa(n+1))
}

// TestCommandBetweenTicksCountsAsBusy: a command the session handles while
// it waits for the next tick (not in the drain at tick time) is part of
// that tick's busy time, in the histogram and in the room summary.
func TestCommandBetweenTicksCountsAsBusy(t *testing.T) {
	reg := metrics.NewRegistry()
	logs := &syncBuf{}
	// Every tick after the first closes a summary window, so the busy time
	// of each tick shows up as busy_max_ms of the next line.
	h := newHarnessLogging(t, func(c *Config) {
		c.Metrics = reg
		c.SummaryInterval = time.Nanosecond
	}, slog.New(slog.NewTextHandler(logs, nil)))
	zone := lakeZone(t)
	z := `{zone="` + zone.ID + `"}`
	h.join("An")
	s := h.mgr.session(zone.ID)
	h.tick()
	afterTick(t, s)

	// The session is idle: no tick is pending, so this command goes
	// through the between-ticks case and runOnRoom returns after it.
	const slow = 50 * time.Millisecond
	if err := s.runOnRoom(context.Background(), func(*room) { time.Sleep(slow) }); err != nil {
		t.Fatal(err)
	}
	h.tick() // carries the slow command
	afterTick(t, s)
	h.tick() // closes the summary window of the previous tick
	afterTick(t, s)

	out := scrape(t, reg)
	wantLine(t, out, "ufj_room_tick_seconds_count"+z+" 3")
	// The slow tick is above the 33.3 ms bucket (the two others normally
	// are under it; not asserted, a loaded machine may stretch them).
	within := regexp.MustCompile(`\nufj_room_tick_seconds_bucket\{zone="` + regexp.QuoteMeta(zone.ID) + `",le="0.033333"\} (\d+)\n`).FindStringSubmatch(out)
	if within == nil || within[1] == "3" {
		t.Fatalf("no tick above 33.3 ms: %v\n%s", within, out)
	}
	m := regexp.MustCompile(`\nufj_room_tick_seconds_sum` + regexp.QuoteMeta(z) + ` (\S+)\n`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no _sum in\n%s", out)
	}
	if sum, err := strconv.ParseFloat(m[1], 64); err != nil || sum < slow.Seconds() {
		t.Fatalf("tick _sum %q, want >= %v", m[1], slow.Seconds())
	}

	busyMax := regexp.MustCompile(`busy_max_ms=(\S+)`)
	found := false
	for _, l := range strings.Split(logs.String(), "\n") {
		if !strings.Contains(l, `msg="room summary"`) {
			continue
		}
		bm := busyMax.FindStringSubmatch(l)
		if bm == nil {
			t.Fatalf("no busy_max_ms in %s", l)
		}
		if ms, err := strconv.ParseFloat(bm[1], 64); err == nil && ms >= 50 && !strings.Contains(l, "overruns=0") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no room summary line with busy_max_ms >= 50 and an overrun:\n%s", logs.String())
	}
}

// afterTick returns once the session has finished the tick the test just
// handed it (metrics stored, summary logged). One command round trip is not
// enough: harness.tick returns when the session takes the tick, and a
// command sent then can still be applied by that tick's drain, before
// room.step. The second round trip is submitted after the first ran, so it
// is applied after the tick is done.
func afterTick(t *testing.T, s *Session) {
	t.Helper()
	for range 2 {
		if err := s.runOnRoom(context.Background(), func(*room) {}); err != nil {
			t.Fatal(err)
		}
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// TestObserveTickDoesNotAllocate: the per-tick work added by monitoring,
// metrics and summary together, allocates nothing. The design's promise for
// the tick (section 4).
func TestObserveTickDoesNotAllocate(t *testing.T) {
	reg := metrics.NewRegistry()
	m := newRoomMetrics(reg, "lake", 8)
	sum := newRoomSummary(time.Minute, time.Second/30, 8)
	var c roomCounters
	now := time.Unix(1_700_000_000, 0)
	busy := 3 * time.Millisecond
	allocs := testing.AllocsPerRun(10_000, func() {
		now = now.Add(time.Second / 30)
		c.fishResets++
		m.observeTick(busy, 4, &c)
		sum.tick(now, busy, 4, &c) // windows close too: every 1800 runs
	})
	if allocs != 0 {
		t.Fatalf("observeTick + summary.tick allocate %v times per tick", allocs)
	}
	var off *roomMetrics
	if a := testing.AllocsPerRun(1000, func() { off.observeTick(busy, 4, &c) }); a != 0 {
		t.Fatalf("nil observeTick allocates %v", a)
	}
}

func BenchmarkObserveTick(b *testing.B) {
	reg := metrics.NewRegistry()
	m := newRoomMetrics(reg, "lake", 8)
	sum := newRoomSummary(time.Minute, time.Second/30, 8)
	var c roomCounters
	now := time.Unix(1_700_000_000, 0)
	busy := 3 * time.Millisecond
	b.ReportAllocs()
	for b.Loop() {
		now = now.Add(time.Second / 30)
		m.observeTick(busy, 4, &c)
		sum.tick(now, busy, 4, &c)
	}
}

// BenchmarkTickClock is the other cost the change adds to a tick: one more
// time.Now.
func BenchmarkTickClock(b *testing.B) {
	for b.Loop() {
		_ = time.Now()
	}
}

func TestRoomSummaryWindows(t *testing.T) {
	period := time.Second / 30
	type step struct {
		players int
		busy    time.Duration
		skip    int // ticks the ticker dropped before this one
		lost    uint64
	}
	run := func(steps []step) []summaryLine {
		// A window of exactly 30 periods (period is time.Second/30
		// rounded down, so 30 of them fall 10 ns short of a second).
		s := newRoomSummary(30*period, period, 8)
		var c roomCounters
		at := time.Unix(1_700_000_000, 0)
		var lines []summaryLine
		for _, st := range steps {
			at = at.Add(time.Duration(st.skip) * period)
			c.catchesLost += st.lost
			if line, ok := s.tick(at, st.busy, st.players, &c); ok {
				lines = append(lines, line)
			}
			at = at.Add(period)
		}
		return lines
	}
	repeat := func(n int, st step) []step {
		out := make([]step, n)
		for i := range out {
			out[i] = st
		}
		return out
	}

	// Empty room, nothing happening: no line at all.
	if lines := run(repeat(100, step{})); len(lines) != 0 {
		t.Fatalf("empty quiet room logged %d lines: %+v", len(lines), lines)
	}

	// Players present: one line per full window (30 ticks per second).
	lines := run(repeat(91, step{players: 2, busy: time.Millisecond}))
	if len(lines) != 3 {
		t.Fatalf("occupied room: %d lines, want 3: %+v", len(lines), lines)
	}
	for _, l := range lines {
		if l.players != 2 || l.capacity != 8 || l.ticks != 30 || l.missed != 0 || l.overruns != 0 || l.busyMax != time.Millisecond {
			t.Fatalf("line %+v", l)
		}
	}

	// The last player leaves: the window closed by the first empty tick
	// logs players 0 (changed from 1), then silence.
	steps := append(repeat(30, step{players: 1}), repeat(100, step{})...)
	lines = run(steps)
	if len(lines) != 1 || lines[0].players != 0 || lines[0].ticks != 30 {
		t.Fatalf("leaving room: %+v", lines)
	}

	// An overrun in an empty room is logged; so are dropped ticks and lost fish.
	steps = repeat(40, step{})
	steps[5].busy = 50 * time.Millisecond
	steps[6].skip = 4
	steps[7].lost = 1
	lines = run(steps)
	if len(lines) != 1 {
		t.Fatalf("overrun: %+v", lines)
	}
	if l := lines[0]; l.overruns != 1 || l.busyMax != 50*time.Millisecond || l.missed != 4 || l.ticks != 26 || l.lost != 1 {
		t.Fatalf("overrun line %+v", l)
	}

	// Off.
	off := newRoomSummary(0, period, 8)
	var c roomCounters
	if _, ok := off.tick(time.Now(), time.Second, 3, &c); ok {
		t.Fatal("summary off still logs")
	}
}

func TestRoomSummaryLogLine(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil)).With("zone", "freshwater_lake_01")
	summaryLine{players: 3, capacity: 8, ticks: 1795, missed: 5, busyMax: 1234 * time.Microsecond,
		overruns: 0, queued: 2, lost: 0, resets: 0}.log(logger)
	got := buf.String()
	for _, want := range []string{
		"level=INFO", `msg="room summary"`, "zone=freshwater_lake_01", "players=3", "capacity=8", "ticks=1795",
		"ticks_missed=5", "busy_max_ms=1.234", "overruns=0", "catches_queued=2", "catches_lost=0", "angler_resets=0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

// syncBuf lets the test read what the session goroutine logs.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// TestSessionLogsRoomSummary: Session.run feeds every tick to the summary
// and logs the line when a window closes. The summary windows run on the
// wall clock, so the test waits out a short interval between ticks.
func TestSessionLogsRoomSummary(t *testing.T) {
	logs := &syncBuf{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	const interval = 20 * time.Millisecond
	h := newHarnessLogging(t, func(c *Config) { c.SummaryInterval = interval }, logger)
	zone := lakeZone(t)
	h.join("An")
	s := h.mgr.session(zone.ID)
	// Tick until a window has closed: the first tick opens it, a tick
	// started interval later closes it. Bounded; the scheduler of a loaded
	// machine may stretch the gaps but never shortens them.
	deadline := time.Now().Add(5 * time.Second)
	out := ""
	for !strings.Contains(out, `msg="room summary"`) {
		if time.Now().After(deadline) {
			t.Fatalf("no room summary line within 5 s:\n%s", out)
		}
		h.tick()
		afterTick(t, s)
		out = logs.String()
		time.Sleep(interval / 2)
	}
	if !strings.Contains(out, "zone="+zone.ID) || !strings.Contains(out, "players=1") ||
		!strings.Contains(out, "capacity="+itoa(zone.MaxPlayers)) || !strings.Contains(out, "overruns=0") {
		t.Fatalf("room summary line lacks its fields:\n%s", out)
	}

	// Off: no line however long the room runs.
	quiet := &syncBuf{}
	h2 := newHarnessLogging(t, func(c *Config) { c.SummaryInterval = 0 }, slog.New(slog.NewTextHandler(quiet, nil)))
	h2.join("Bo")
	for range 4 {
		h2.tick()
		time.Sleep(interval)
	}
	afterTick(t, h2.mgr.session(zone.ID))
	if strings.Contains(quiet.String(), "room summary") {
		t.Fatalf("summary logged with SummaryInterval 0:\n%s", quiet.String())
	}
}
