package session

import (
	"log/slog"
	"math"
	"sync/atomic"
	"time"

	"github.com/ufj/server/internal/metrics"
)

// tickBuckets are the bounds of ufj_room_tick_seconds: from well under a
// millisecond to two tick periods at 30 Hz. 16 ms is half the budget (the
// TickSlow warning), 33.3 ms the whole of it.
var tickBuckets = []time.Duration{
	500 * time.Microsecond,
	time.Millisecond,
	2 * time.Millisecond,
	4 * time.Millisecond,
	8 * time.Millisecond,
	16 * time.Millisecond,
	33333 * time.Microsecond,
	66667 * time.Microsecond,
}

// roomMetrics are the Prometheus series of one zone
// (docs/design/phase-7-monitoring.md section 2.2). The Manager creates them
// for every zone at startup, so a scrape never touches a map that changes.
// The session goroutine writes them with atomics only; the scrape only
// loads them. Nothing flows back into the room.
type roomMetrics struct {
	ticks   *metrics.Counter
	tick    *metrics.Histogram
	players atomic.Int64
	// resets and lost are copies of the room's own plain counters
	// (roomCounters.fishResets, catchesLost), stored every tick. The room
	// stays free of atomics; one room per zone per process keeps them
	// monotonic.
	resets atomic.Uint64
	lost   atomic.Uint64
}

func newRoomMetrics(reg *metrics.Registry, zoneID string, capacity int) *roomMetrics {
	zone := metrics.Label{Name: "zone", Value: zoneID}
	m := &roomMetrics{
		ticks: reg.Counter("ufj_room_ticks_total",
			"Ticks the room ran. Below 30 per second the game clock runs slow: the ticker drops ticks when the room is late.", zone),
		tick: reg.Histogram("ufj_room_tick_seconds",
			"Busy time of the room goroutine per tick: every command it handled since the previous tick (between ticks or queued at the tick) plus room.step. Above the 33.3 ms period ticks are late.",
			tickBuckets, zone),
	}
	reg.GaugeFunc("ufj_room_players",
		"Seats held in the room, including those of players whose connection was lost.",
		func() float64 { return float64(m.players.Load()) }, zone)
	reg.GaugeFunc("ufj_room_capacity", "maxPlayers of the zone.",
		func() float64 { return float64(capacity) }, zone)
	reg.CounterFunc("ufj_room_angler_resets_total",
		"Casts reset because the angler state was not finite: the player lost the cast without a result. A bug; see the log.",
		m.resets.Load, zone)
	reg.CounterFunc("ufj_room_catches_lost_total",
		"Landed fish that never reached the write queue: lost for good. Includes the records CatchWriter.Submit refused, which ufj_catch_writer_dropped_total also counts (cause queue_full or closed): do not add the two.",
		m.lost.Load, zone)
	return m
}

// observeTick records one tick. It runs on the tick: a handful of
// uncontended atomic operations, no lock, no allocation. A nil receiver
// (metrics off) does nothing.
func (m *roomMetrics) observeTick(busy time.Duration, players int, c *roomCounters) {
	if m == nil {
		return
	}
	m.ticks.Inc()
	m.tick.Observe(busy)
	m.players.Store(int64(players))
	m.resets.Store(c.fishResets)
	m.lost.Store(c.catchesLost)
}

// roomSummary aggregates the Info-level "room summary" line
// (design section 3): one line per window when the room has players, a
// tick overran its period, or the player count changed since the last
// window. It is readable without Prometheus and when going through the log
// of an incident.
//
// A window holds the ticks that started in [start, the start of the tick
// that closes it). The closing tick opens the next window.
type roomSummary struct {
	interval time.Duration // 0: off
	period   time.Duration
	capacity int

	started     bool
	start       time.Time
	ticks       int
	busyMax     time.Duration
	overruns    int
	lastPlayers int
	// base holds the room's counters when the window opened.
	baseQueued, baseLost, baseResets uint64
}

// summaryLine is one closed window, ready to log.
type summaryLine struct {
	players, capacity int
	ticks, missed     int
	busyMax           time.Duration
	overruns          int
	queued, lost      uint64
	resets            uint64
}

func newRoomSummary(interval, period time.Duration, capacity int) *roomSummary {
	return &roomSummary{interval: interval, period: period, capacity: capacity}
}

// tick adds one tick that started at t0 and was busy for busy, with the
// player count and counters after it. When the tick closes a window that
// is worth logging it returns the line and true. It does not allocate.
func (s *roomSummary) tick(t0 time.Time, busy time.Duration, players int, c *roomCounters) (summaryLine, bool) {
	if s.interval <= 0 {
		return summaryLine{}, false
	}
	if !s.started {
		s.started = true
		s.open(t0, players, c)
	} else if elapsed := t0.Sub(s.start); elapsed >= s.interval {
		missed := int(math.Round(float64(elapsed)/float64(s.period))) - s.ticks
		line := summaryLine{
			players:  players,
			capacity: s.capacity,
			ticks:    s.ticks,
			missed:   max(missed, 0),
			busyMax:  s.busyMax,
			overruns: s.overruns,
			queued:   c.catchesQueued - s.baseQueued,
			lost:     c.catchesLost - s.baseLost,
			resets:   c.fishResets - s.baseResets,
		}
		emit := players > 0 || s.overruns > 0 || players != s.lastPlayers
		s.open(t0, players, c)
		s.add(busy)
		return line, emit
	}
	s.add(busy)
	return summaryLine{}, false
}

func (s *roomSummary) open(t0 time.Time, players int, c *roomCounters) {
	s.start = t0
	s.ticks, s.busyMax, s.overruns = 0, 0, 0
	s.lastPlayers = players
	s.baseQueued, s.baseLost, s.baseResets = c.catchesQueued, c.catchesLost, c.fishResets
}

func (s *roomSummary) add(busy time.Duration) {
	s.ticks++
	s.busyMax = max(s.busyMax, busy)
	if busy > s.period {
		s.overruns++
	}
}

func (l summaryLine) log(logger *slog.Logger) {
	logger.Info("room summary",
		"players", l.players,
		"capacity", l.capacity,
		"ticks", l.ticks,
		"ticks_missed", l.missed,
		"busy_max_ms", float64(l.busyMax.Microseconds())/1000,
		"overruns", l.overruns,
		"catches_queued", l.queued,
		"catches_lost", l.lost,
		"angler_resets", l.resets,
	)
}
