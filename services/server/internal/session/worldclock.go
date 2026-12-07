package session

import (
	"math"
	"time"

	"github.com/ufj/server/internal/gamedata"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
)

// worldClock is where a room is in the shared day (docs/design/
// phase-6-day-night-weather.md section 3). The true phase comes from wall
// time: floorMod(now - origin, dayLength). Between readings of the wall clock
// the phase advances one tick per room tick from an anchor (refTick,
// refPhase); check compares it with wall time and re-anchors when the two
// have drifted apart by driftTicks or more, since a time.Ticker falls behind
// wall time.
//
// The clock is a plain value owned by the room goroutine. It never reads
// time itself: the room passes now in.
//
// The zero value (and any clock whose day is 0 ticks) is the safe branch: it
// stays at midday (zero for a clock that was never built), never divides by
// zero, and wire() returns nil so the client draws noon.
type worldClock struct {
	dayTicks, driftTicks uint32
	// midday is ClockTicks.Midday, the phase of the safe branch.
	midday uint32
	// refTick is the room tick at which the day was at refPhase, and
	// refUnixNs the wall time of that moment.
	refTick   uint64
	refPhase  uint32
	refUnixNs int64
	// hz is the tick rate. A tick is 1e9/hz ns, which is not a whole number
	// of nanoseconds at 30 Hz, so durations are computed as ticks*1e9/hz.
	hz int64
	// dayNs is the day in nanoseconds; originModNs is the origin of the day
	// reduced modulo the day, so that now - origin cannot overflow however
	// far the configured origin is from now.
	dayNs, originModNs int64
}

const nsPerSecond = int64(time.Second)

// newWorldClock builds the clock of a room created at room tick `tick`, wall
// time now. t comes from gamedata.WorldClock.Ticks at tickRateHz, which
// guarantees t.Day >= 1 and that the day is a whole number of seconds.
func newWorldClock(t gamedata.ClockTicks, originUnixS int64, tickRateHz int, now time.Time, tick uint64) worldClock {
	c := worldClock{dayTicks: t.Day, driftTicks: t.ResyncDrift, midday: t.Midday, hz: int64(tickRateHz)}
	if c.dayTicks == 0 || c.hz < 1 {
		c.dayTicks = 0
		return c
	}
	// Day is dayLengthS*hz with dayLengthS whole (gamedata checks both), so
	// this division is exact.
	c.dayNs = int64(c.dayTicks) * nsPerSecond / c.hz
	daySeconds := c.dayNs / nsPerSecond
	c.originModNs = floorMod(originUnixS, daySeconds) * nsPerSecond
	c.anchor(now, tick)
	return c
}

// floorMod returns a mod m in [0, m) for m > 0.
func floorMod(a, m int64) int64 {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

// wallPhase returns the true phase at wall time now, in ticks in [0, day):
// the phase in nanoseconds is reduced first and only then turned into ticks
// (rounded down).
func (c worldClock) wallPhase(now time.Time) uint32 {
	ns := floorMod(floorMod(now.UnixNano(), c.dayNs)-c.originModNs, c.dayNs)
	// ns < dayNs <= 7200 s, so ns*hz stays far below 2^63 for hz <= 1000.
	return uint32(ns * c.hz / nsPerSecond)
}

func (c *worldClock) anchor(now time.Time, tick uint64) {
	c.refTick = tick
	c.refPhase = c.wallPhase(now)
	c.refUnixNs = now.UnixNano()
}

// phaseTicks returns the phase at room tick `tick`, in [0, dayTicks). A tick
// before the anchor (never asked by the room) is treated as the anchor.
func (c worldClock) phaseTicks(tick uint64) uint32 {
	if c.dayTicks == 0 {
		return c.midday
	}
	var since uint64
	if tick > c.refTick {
		since = tick - c.refTick
	}
	return uint32((uint64(c.refPhase) + since%uint64(c.dayTicks)) % uint64(c.dayTicks))
}

// phaseS is phaseTicks in seconds, the input of fish.Pond.Step.
func (c worldClock) phaseS(tick uint64) float64 {
	if c.hz < 1 {
		return 0
	}
	return float64(c.phaseTicks(tick)) / float64(c.hz)
}

// unixNs returns the wall time of room tick `tick` as this clock sees it:
// the anchor's wall time plus the ticks since, which is what the weather is
// read at. Zero for the safe branch.
func (c worldClock) unixNs(tick uint64) int64 {
	if c.dayTicks == 0 {
		return 0
	}
	since := int64(0)
	if tick > c.refTick {
		since = int64(min(tick-c.refTick, math.MaxInt64/uint64(nsPerSecond)))
	}
	return c.refUnixNs + since/c.hz*nsPerSecond + since%c.hz*nsPerSecond/c.hz
}

// check compares the clock at room tick `tick` with wall time now and
// re-anchors it when they differ by driftTicks or more, measured around the
// day (a phase just after midnight is close to one just before). It reports
// whether it re-anchored; the room then sends the new clock to everyone.
func (c *worldClock) check(now time.Time, tick uint64) bool {
	if c.dayTicks == 0 {
		return false
	}
	day := int64(c.dayTicks)
	diff := floorMod(int64(c.wallPhase(now))-int64(c.phaseTicks(tick)), day)
	if diff > day/2 {
		diff = day - diff
	}
	if diff < int64(c.driftTicks) {
		return false
	}
	c.anchor(now, tick)
	return true
}

// wire returns the clock as sent to clients, or nil for the safe branch.
func (c worldClock) wire() *ufjv1.WorldClock {
	if c.dayTicks == 0 {
		return nil
	}
	return &ufjv1.WorldClock{RefTick: c.refTick, DayPhaseTicks: c.refPhase, DayTicks: c.dayTicks}
}
