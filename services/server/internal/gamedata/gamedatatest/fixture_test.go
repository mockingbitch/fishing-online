package gamedatatest

import (
	"encoding/json"
	"os"
	"path/filepath"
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

// The shared cases of packages/game-data/testdata/merge-patch-cases.json,
// which validate.test.mjs runs against fixtures.mjs too.
func TestMergePatchCases(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(realDir, "..", "testdata", "merge-patch-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []struct {
			Name   string `json:"name"`
			Target any    `json:"target"`
			Patch  any    `json:"patch"`
			Want   any    `json:"want"`
			Error  bool   `json:"error"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) < 10 {
		t.Fatalf("only %d cases", len(file.Cases))
	}
	for _, c := range file.Cases {
		got, err := MergePatch(c.Target, c.Patch)
		switch {
		case c.Error && err == nil:
			t.Errorf("%s: no error, got %v", c.Name, got)
		case !c.Error && err != nil:
			t.Errorf("%s: %v", c.Name, err)
		case !c.Error && !reflect.DeepEqual(got, c.Want):
			t.Errorf("%s: got %v, want %v", c.Name, got, c.Want)
		}
	}
}

func TestFixtureNames(t *testing.T) {
	if got, err := FixtureNames("a, b-c"); err != nil || !reflect.DeepEqual(got, []string{"a", "b-c"}) {
		t.Fatalf("FixtureNames = %v, %v", got, err)
	}
	if _, err := FixtureNames("a,,b"); err == nil {
		t.Fatal("an empty name was accepted")
	}
}

// The fixtures compose: ten-minute-day on top of snakehead-lake changes the
// clock and keeps the fourth species.
func TestFixturesCompose(t *testing.T) {
	data, err := gamedata.Load(FixtureDir(t, realDir, "snakehead-lake", "ten-minute-day"))
	if err != nil {
		t.Fatalf("snakehead-lake,ten-minute-day is not valid game data: %v", err)
	}
	if data.Fishing.WorldClock.DayLengthS != 600 {
		t.Fatalf("day %d s, want 600", data.Fishing.WorldClock.DayLengthS)
	}
	zone := data.Zones["freshwater_lake_01"]
	if got := zone.Fishing.Species; !reflect.DeepEqual(got, []string{"tilapia", "common_carp", "grass_carp", "snakehead"}) {
		t.Fatalf("zone species %v", got)
	}
}

// The fast-bite fixture also applies to a channel zone (Phase 6): one strip
// across the whole width instead of one shore band.
func TestFastBiteFixtureOnAChannel(t *testing.T) {
	data := LoadFastBites(t, FixtureDir(t, realDir, "flat-channel"))
	zone := data.Zones["channel_flat_01"]
	if zone == nil || len(zone.Habitats.Regions) != 1 || zone.Habitats.Regions[0].Strip == nil {
		t.Fatalf("fixture not applied to the channel: %+v", zone)
	}
	if got := zone.Density("tilapia", 0, 24); got != 5 {
		t.Fatalf("tilapia density mid channel %v, want 5", got)
	}
}

// The bait probe (docs/content/equipment/species-baits.md section 12.1): K6 is
// bait-probe then long-day-clear. Corn comes after the default bait in the
// lake; the default bait, the species and the clock length of each fixture
// are as on their own.
func TestBaitProbeFixture(t *testing.T) {
	real, err := gamedata.Load(realDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, names := range [][]string{{"bait-probe"}, {"bait-probe", "long-day-clear"}} {
		data, err := gamedata.Load(FixtureDir(t, realDir, names...))
		if err != nil {
			t.Fatalf("%v is not valid game data: %v", names, err)
		}
		lake := data.Zones["freshwater_lake_01"]
		if got := data.ZoneBaits(lake); !reflect.DeepEqual(got, []string{"basic_bait", "corn"}) {
			t.Fatalf("%v: lake baits %v", names, got)
		}
		corn := data.Gear.BaitByID("corn")
		want := map[string]float64{"tilapia": 0.4, "common_carp": 0.7, "grass_carp": 0.5, "snakehead": 0.1}
		if corn == nil || !reflect.DeepEqual(corn.Attraction, want) {
			t.Fatalf("%v: corn %+v", names, corn)
		}
		if data.Gear.BaitID != real.Gear.BaitID || !reflect.DeepEqual(data.Gear.BaitAttraction, real.Gear.BaitAttraction) {
			t.Fatalf("%v: the default bait changed", names)
		}
		if !reflect.DeepEqual(lake.Fishing, real.Zones["freshwater_lake_01"].Fishing) || !reflect.DeepEqual(data.Species, real.Species) {
			t.Fatalf("%v: species changed", names)
		}
		wantDay := real.Fishing.WorldClock.DayLengthS
		if len(names) == 2 {
			wantDay = 7200
		}
		if data.Fishing.WorldClock.DayLengthS != wantDay {
			t.Fatalf("%v: day %d s, want %d", names, data.Fishing.WorldClock.DayLengthS, wantDay)
		}
	}
}

// Every directory the helpers write is marked as fixture data, and a
// fast-bite copy of a fixture keeps the names of its source.
func TestFixtureMarkers(t *testing.T) {
	loadFixtures := func(dir string) []string {
		t.Helper()
		data, err := gamedata.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if !gamedata.ValidHash(data.Hash) {
			t.Errorf("hash %q", data.Hash)
		}
		return data.Fixtures
	}
	if got := loadFixtures(ShortDayDir(t, realDir)); !reflect.DeepEqual(got, []string{"short-day"}) {
		t.Errorf("short day: %v", got)
	}
	twice := FixtureDir(t, realDir, "short-day", "weather-clear")
	if got := loadFixtures(twice); !reflect.DeepEqual(got, []string{"short-day", "weather-clear"}) {
		t.Errorf("two fixtures: %v", got)
	}
	if got := loadFixtures(FastBiteDir(t, realDir)); !reflect.DeepEqual(got, []string{FastBiteFixture}) {
		t.Errorf("fast bite: %v", got)
	}
	if got := loadFixtures(FastBiteDir(t, twice)); !reflect.DeepEqual(got, []string{"short-day", "weather-clear", FastBiteFixture}) {
		t.Errorf("fast bite over two fixtures: %v", got)
	}
	if _, err := os.Stat(filepath.Join(FixtureDir(t, realDir), gamedata.FixtureMarkerFile)); !os.IsNotExist(err) {
		t.Errorf("no fixture applied, yet a marker: %v", err)
	}
}
