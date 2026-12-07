package session

import (
	"math"
	"math/big"
	"testing"
	"time"

	"github.com/ufj/server/internal/gamedata"
)

// The real clock: a 2400 s day at 30 Hz, resync at 0.5 s (15 ticks).
var testClockTicks = gamedata.ClockTicks{Day: 72000, Blend: 3600, ResyncDrift: 15, PeriodStart: []uint32{0, 10800, 39600, 50400}, Midday: 25200}

// tickDur is the wall time of n ticks at 30 Hz.
func tickDur(n int64) time.Duration { return time.Duration(n * int64(time.Second) / 30) }

func TestWorldClockPhaseFromWallTime(t *testing.T) {
	day := int64(2400)
	cases := []struct {
		name   string
		origin int64
		now    time.Time
		want   uint32
	}{
		{"epoch", 0, time.Unix(0, 0), 0},
		{"1000.5 s into a day", 0, time.Unix(86400*5+1000, 5e8), 30015},
		{"rounds down within a tick", 0, time.Unix(1000, 33333332), 30000},
		{"last tick of the day", 0, time.Unix(2399, 999999999), 71999},
		{"origin shifts the day", 100, time.Unix(50, 0), uint32((2400 - 50) * 30)},
		{"negative origin", -7, time.Unix(0, 0), 7 * 30},
		{"before 1970", 0, time.Unix(-1, 0), 2399 * 30},
		{"origin far from now", maxSafeInt, time.Unix(1796256000, 0), 0}, // set below
	}
	// Expected phase of the far origin, computed with big integers.
	far := new(big.Int).Sub(big.NewInt(1796256000), big.NewInt(maxSafeInt))
	far.Mod(far, big.NewInt(day))
	cases[len(cases)-1].want = uint32(far.Int64() * 30)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clock := newWorldClock(testClockTicks, c.origin, 30, c.now, 500)
			if got := clock.phaseTicks(500); got != c.want {
				t.Fatalf("phase = %d, want %d", got, c.want)
			}
			w := clock.wire()
			if w.RefTick != 500 || w.DayPhaseTicks != c.want || w.DayTicks != 72000 {
				t.Fatalf("wire = %+v", w)
			}
		})
	}
}

func TestWorldClockAdvancesWithTicks(t *testing.T) {
	start := time.Unix(2399, 0) // phase 71970
	c := newWorldClock(testClockTicks, 0, 30, start, 10)
	for _, k := range []struct {
		tick uint64
		want uint32
	}{{10, 71970}, {39, 71999}, {40, 0}, {41, 1}, {40 + 72000, 0}, {9, 71970}} {
		if got := c.phaseTicks(k.tick); got != k.want {
			t.Errorf("phaseTicks(%d) = %d, want %d", k.tick, got, k.want)
		}
	}
	if got := c.phaseS(40 + 30*60); got != 60 {
		t.Errorf("phaseS one minute past midnight = %g", got)
	}
	if got := c.unixNs(10 + 30); got != start.UnixNano()+1e9 {
		t.Errorf("unixNs one second later = %d", got-start.UnixNano())
	}
	if got := c.unixNs(10 + 1); got != start.UnixNano()+33333333 {
		t.Errorf("unixNs one tick later = %d", got-start.UnixNano())
	}
	if got := c.unixNs(10 + 31); got != start.UnixNano()+1033333333 {
		t.Errorf("unixNs 31 ticks later = %d", got-start.UnixNano())
	}
}

// The clock re-anchors when it has drifted 0.5 s (15 ticks) or more from wall
// time, in either direction and across midnight, and not below that.
func TestWorldClockResync(t *testing.T) {
	start := time.Unix(1796256000+1000, 0)
	cases := []struct {
		name     string
		start    time.Time
		ticks    int64
		lag      time.Duration // how far wall time ran ahead of the ticks
		resync   bool
		wantWall bool
	}{
		{"in step", start, 1800, 0, false, false},
		{"14 ticks behind", start, 1800, tickDur(14), false, false},
		{"just under 0.5 s behind", start, 1800, 499 * time.Millisecond, false, false},
		{"0.5 s behind", start, 1800, 500 * time.Millisecond, true, true},
		{"2 s behind", start, 1800, 2 * time.Second, true, true},
		{"0.5 s ahead", start, 1800, -500 * time.Millisecond, true, true},
		{"14 ticks ahead", start, 1800, -tickDur(14), false, false},
		{"across midnight, 10 ticks behind", time.Unix(2399, 0), 20, tickDur(10), false, false},
		{"across midnight, 20 ticks behind", time.Unix(2399, 0), 20, tickDur(20), true, true},
		{"a whole day behind is in step", start, 1800, 2400 * time.Second, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clock := newWorldClock(testClockTicks, 0, 30, c.start, 100)
			tick := uint64(100 + c.ticks)
			now := c.start.Add(tickDur(c.ticks) + c.lag)
			before := clock.phaseTicks(tick)
			if got := clock.check(now, tick); got != c.resync {
				t.Fatalf("check = %v, want %v", got, c.resync)
			}
			after := clock.phaseTicks(tick)
			fresh := newWorldClock(testClockTicks, 0, 30, now, tick)
			if c.wantWall {
				if after != fresh.phaseTicks(tick) || clock.refTick != tick || clock.unixNs(tick) != now.UnixNano() {
					t.Fatalf("after resync phase %d (wall %d), ref %d", after, fresh.phaseTicks(tick), clock.refTick)
				}
				if w := clock.wire(); w.RefTick != tick || w.DayPhaseTicks != after {
					t.Fatalf("wire after resync = %+v", w)
				}
			} else if after != before {
				t.Fatalf("phase moved without a resync: %d -> %d", before, after)
			}
		})
	}
}

// A slow ticker: the clock stays within the drift bound of wall time and every
// value it hands out is in range.
func TestWorldClockStaysNearWallTime(t *testing.T) {
	start := time.Unix(1796256000, 123456789)
	clock := newWorldClock(testClockTicks, 0, 30, start, 0)
	now := start
	resyncs := 0
	for tick := uint64(1); tick <= 30*3600*3; tick++ {
		now = now.Add(tickDur(1) + 40*time.Microsecond) // the ticker runs 0.12 % slow
		resynced := tick%(30*60) == 0 && clock.check(now, tick)
		if resynced {
			resyncs++
		}
		p := clock.phaseTicks(tick)
		if p >= 72000 {
			t.Fatalf("phase %d out of range", p)
		}
		if tick%(30*60) == 0 {
			truth := newWorldClock(testClockTicks, 0, 30, now, tick).phaseTicks(tick)
			d := (int64(truth) - int64(p) + 72000) % 72000
			if d > 36000 {
				d = 72000 - d
			}
			if resynced && d != 0 || d >= 15 {
				t.Fatalf("tick %d: off by %d ticks after a check (resynced %v)", tick, d, resynced)
			}
		}
	}
	// 3 h at 0.12 % is 13 s of drift: re-anchored roughly every 7 minutes.
	if resyncs < 20 || resyncs > 30 {
		t.Fatalf("%d resyncs in 3 h", resyncs)
	}
}

func TestWorldClockOverflowAndSafeBranch(t *testing.T) {
	c := newWorldClock(testClockTicks, 0, 30, time.Unix(0, 0), 0)
	huge := uint64(math.MaxUint64)
	want := uint32(huge % 72000)
	if got := c.phaseTicks(huge); got != want {
		t.Fatalf("phaseTicks(max) = %d, want %d", got, want)
	}
	if ns := c.unixNs(huge); ns < 0 {
		t.Fatalf("unixNs(max) = %d", ns)
	}
	if c.phaseS(huge) < 0 {
		t.Fatal("negative phaseS")
	}

	var zero worldClock
	if zero.phaseTicks(5) != 0 || zero.phaseS(5) != 0 || zero.wire() != nil || zero.check(time.Now(), 5) || zero.unixNs(5) != 0 {
		t.Fatal("zero clock is not the safe branch")
	}
	noDay := newWorldClock(gamedata.ClockTicks{Midday: 25200}, 0, 30, time.Now(), 9)
	if noDay.phaseTicks(9) != 25200 || noDay.phaseS(1e6) != 840 || noDay.wire() != nil || noDay.check(time.Now(), 10) {
		t.Fatalf("a clock with a 0-tick day must stay at midday: %+v", noDay)
	}
}

// The real data gives the clock the test above assumes.
func TestWorldClockFromRealData(t *testing.T) {
	data, err := gamedata.Load(gameDataDir)
	if err != nil {
		t.Fatal(err)
	}
	ticks, err := data.Fishing.WorldClock.Ticks(TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	if ticks.Day != testClockTicks.Day || ticks.ResyncDrift != testClockTicks.ResyncDrift || ticks.Midday != testClockTicks.Midday {
		t.Fatalf("real clock ticks %+v differ from the test's %+v", ticks, testClockTicks)
	}
}

// maxSafeInt is the largest originUnixS the data may hold (2^53 - 1).
const maxSafeInt = 1<<53 - 1
