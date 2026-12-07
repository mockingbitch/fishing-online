package gamedatatest

import (
	"reflect"
	"testing"

	"github.com/ufj/server/internal/fish"
	"github.com/ufj/server/internal/gamedata"
)

const realDir = "../../../../../packages/game-data/data"

// The fixture is valid game data and really does what it is for: at any
// cast distance a fish bites within a few seconds.
func TestFastBiteFixture(t *testing.T) {
	data := LoadFastBites(t, realDir)
	zone := data.Zones["freshwater_lake_01"]
	if zone == nil || len(zone.Habitats.Regions) != 1 || data.Fishing.FishAI.LandingSettleS != 0 {
		t.Fatalf("fixture not applied: %+v", zone)
	}
	cfg, err := fish.NewConfig(data, zone.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Every period of the fixture names the base set, so the phase does not
	// matter; the middle of the day is the explicit choice.
	midday, ok := cfg.PeriodMiddleS("day")
	if !ok {
		t.Fatal("the fixture has no period \"day\"")
	}
	slowest := 0
	for seed := 0; seed < 200; seed++ {
		pond := fish.NewPond(cfg, &lcg{state: uint64(seed)*2654435761 + 1}, midday)
		spawn := zone.World.SpawnPoints[seed%len(zone.World.SpawnPoints)]
		span := zone.Fishing.CastDistanceM
		pond.AddBait(1, spawn.X, spawn.Z+span[0]+(span[1]-span[0])*float64(seed%10)/10)
		steps := 0
		for bitten := false; !bitten; steps++ {
			if steps > 60 {
				t.Fatalf("seed %d: no bite within 30 s with the fast-bite fixture", seed)
			}
			bites, _ := pond.Step(nil, midday)
			bitten = len(bites) > 0
		}
		slowest = max(slowest, steps)
	}
	if slowest > 30 {
		t.Fatalf("the slowest of 200 fixture casts took %d AI steps (%.0f s); the fixture is meant to bite within a few seconds", slowest, float64(slowest)/float64(cfg.StepHz()))
	}
}

// lcg is a small deterministic stream for this test.
type lcg struct{ state uint64 }

func (l *lcg) Float64() float64 {
	l.state = l.state*6364136223846793005 + 1442695040888963407
	return float64(l.state>>11) / (1 << 53)
}

// The short-day fixture is valid game data, shortens only the clock and the
// weather, and still has whole-tick durations at the server's 30 Hz.
func TestShortDayFixture(t *testing.T) {
	dir := ShortDayDir(t, realDir)
	data, err := gamedata.Load(dir)
	if err != nil {
		t.Fatalf("the short-day fixture is not valid game data: %v", err)
	}
	real, err := gamedata.Load(realDir)
	if err != nil {
		t.Fatal(err)
	}
	c, w := data.Fishing.WorldClock, data.Fishing.Weather
	if c.DayLengthS != 120 || c.BlendS != 5 || w.SlotS != 40 || w.BlendS != 5 {
		t.Fatalf("fixture not applied: clock %+v, weather slot %d blend %g", c, w.SlotS, w.BlendS)
	}
	if len(c.Periods) != len(real.Fishing.WorldClock.Periods) || c.Periods[2].StartFrac != 0.55 || c.Periods[2].Fish != "twilight" {
		t.Fatalf("periods changed: %+v", c.Periods)
	}
	ticks, err := c.Ticks(30)
	if err != nil {
		t.Fatal(err)
	}
	if ticks.Day != 3600 || ticks.Blend != 150 || ticks.PeriodStart[1] != 540 || ticks.PeriodStart[3] != 2520 {
		t.Fatalf("ticks = %+v", ticks)
	}
	if wt, err := w.Ticks(30); err != nil || wt.Slot != 1200 || wt.Blend != 150 {
		t.Fatalf("weather ticks = %+v, %v", wt, err)
	}
	if len(data.Zones["freshwater_lake_01"].Habitats.Regions[0].DensityAt) == 0 {
		t.Fatal("fixture lost the density sets")
	}
}

func TestMergePatch(t *testing.T) {
	got := MergePatch(map[string]any{"a": 1.0, "b": map[string]any{"c": 2.0, "d": 3.0}},
		map[string]any{"b": map[string]any{"c": nil, "e": 4.0}, "f": []any{1.0}})
	want := map[string]any{"a": 1.0, "b": map[string]any{"d": 3.0, "e": 4.0}, "f": []any{1.0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MergePatch = %v, want %v", got, want)
	}
}
