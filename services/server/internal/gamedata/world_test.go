package gamedata

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Rules of docs/content/world/day-night-weather.md section 4, mirrored from
// validate.mjs. Each rule has a rejecting case and an accepted boundary.

func clockOf(r map[string]any) map[string]any   { return r["worldClock"].(map[string]any) }
func weatherOf(r map[string]any) map[string]any { return r["weather"].(map[string]any) }

func periodOf(r map[string]any, id string) map[string]any {
	for _, p := range clockOf(r)["periods"].([]any) {
		if p.(map[string]any)["id"] == id {
			return p.(map[string]any)
		}
	}
	panic("no period " + id)
}

func stateOf(r map[string]any, id string) map[string]any {
	for _, s := range weatherOf(r)["states"].([]any) {
		if s.(map[string]any)["id"] == id {
			return s.(map[string]any)
		}
	}
	panic("no weather state " + id)
}

func TestWorldClockAndWeatherFromFile(t *testing.T) {
	data, err := Load(realDataDir)
	if err != nil {
		t.Fatal(err)
	}
	c := data.Fishing.WorldClock
	if c.DayLengthS != 2400 || c.OriginUnixS != 0 || c.BlendS != 120 || c.ResyncDriftS != 0.5 || len(c.Periods) != 4 {
		t.Fatalf("clock = %+v", c)
	}
	want := []Period{
		{ID: "dawn", NameVi: "Bình minh", StartFrac: 0, StartS: 0, Fish: "twilight"},
		{ID: "day", NameVi: "Ban ngày", StartFrac: 0.15, StartS: 360, Fish: "base"},
		{ID: "dusk", NameVi: "Chạng vạng", StartFrac: 0.55, StartS: 0.55 * 2400, Fish: "twilight"},
		{ID: "night", NameVi: "Ban đêm", StartFrac: 0.7, StartS: 0.7 * 2400, Fish: "night"},
	}
	for i := range want {
		if c.Periods[i] != want[i] {
			t.Errorf("period %d = %+v, want %+v", i, c.Periods[i], want[i])
		}
	}
	ticks, err := c.Ticks(30)
	if err != nil {
		t.Fatal(err)
	}
	if ticks.Day != 72000 || ticks.Blend != 3600 || ticks.ResyncDrift != 15 ||
		len(ticks.PeriodStart) != 4 || ticks.PeriodStart[0] != 0 || ticks.PeriodStart[1] != 10800 || ticks.PeriodStart[2] != 39600 || ticks.PeriodStart[3] != 50400 {
		t.Fatalf("ticks = %+v", ticks)
	}
	// Middle of "day" (0.15-0.55 of 72000 ticks), the only base period.
	if ticks.Midday != 25200 {
		t.Fatalf("Midday = %d, want 25200", ticks.Midday)
	}
	allTwilight := c
	allTwilight.Periods = append([]Period(nil), c.Periods...)
	for i := range allTwilight.Periods {
		allTwilight.Periods[i].Fish = "twilight"
	}
	// No base period: the middle of the longest one (day, 0.15-0.55).
	if tw, err := allTwilight.Ticks(30); err != nil || tw.Midday != 25200 {
		t.Fatalf("Midday without a base period = %d, %v", tw.Midday, err)
	}
	onlyNightBase := allTwilight
	onlyNightBase.Periods = append([]Period(nil), c.Periods...)
	onlyNightBase.Periods[1].Fish, onlyNightBase.Periods[3].Fish = "twilight", DensitySetBase
	// night 0.7-1.0 of 72000 is ticks 50400-72000.
	if nb, err := onlyNightBase.Ticks(30); err != nil || nb.Midday != 61200 {
		t.Fatalf("Midday with night as the base period = %d, %v", nb.Midday, err)
	}

	w := data.Fishing.Weather
	if w.SlotS != 600 || w.BlendS != 90 || len(w.States) != 3 || w.States[0].ID != "clear" || w.States[2].ID != "rain" {
		t.Fatalf("weather = %+v", w)
	}
	if w.States[1].Next[2] != 0.25 || w.States[0].Next[2] != 0 || w.States[2].Intensity != [2]float64{0.3, 1} || w.States[0].Intensity != [2]float64{} {
		t.Fatalf("states = %+v", w.States)
	}
	// Spec section 3.3: clear 39 %, overcast 45 %, rain 16 % of the time.
	for i, share := range []float64{0.39, 0.45, 0.16} {
		if math.Abs(w.Stationary[i]-share) > 0.005 {
			t.Errorf("stationary[%s] = %.4f, want about %.2f", w.States[i].ID, w.Stationary[i], share)
		}
	}
	// pi P = pi exactly (to rounding), and pi sums to 1.
	sum := 0.0
	for j := range w.States {
		next := 0.0
		for i := range w.States {
			next += w.Stationary[i] * w.States[i].Next[j]
		}
		if math.Abs(next-w.Stationary[j]) > 1e-12 {
			t.Errorf("stationary not stationary at %d: %g vs %g", j, next, w.Stationary[j])
		}
		sum += w.Stationary[j]
	}
	if math.Abs(sum-1) > 1e-12 {
		t.Errorf("stationary sums to %g", sum)
	}
	if wt, err := w.Ticks(30); err != nil || wt.Slot != 18000 || wt.Blend != 2700 {
		t.Fatalf("weather ticks = %+v, %v", wt, err)
	}
}

func TestWorldClockAndWeatherRejectInvalid(t *testing.T) {
	cases := []struct {
		name    string
		change  func(r map[string]any)
		wantErr string
	}{
		// Rule 1.
		{"missing worldClock", func(r map[string]any) { delete(r, "worldClock") }, "fishing.worldClock"},
		{"misspelt worldClock key", func(r map[string]any) { clockOf(r)["dayLength"] = 2400.0 }, `unknown key "dayLength"`},
		{"day too short", func(r map[string]any) { clockOf(r)["dayLengthS"] = 119.0 }, "worldClock.dayLengthS"},
		{"day too long", func(r map[string]any) { clockOf(r)["dayLengthS"] = 7201.0 }, "worldClock.dayLengthS"},
		{"fractional day", func(r map[string]any) { clockOf(r)["dayLengthS"] = 2400.5 }, "worldClock.dayLengthS"},
		{"clock blend too short", func(r map[string]any) { clockOf(r)["blendS"] = 4.0 }, "worldClock.blendS"},
		{"clock blend too long", func(r map[string]any) { clockOf(r)["blendS"] = 601.0 }, "worldClock.blendS"},
		{"resync drift zero", func(r map[string]any) { clockOf(r)["resyncDriftS"] = 0.0 }, "worldClock.resyncDriftS"},
		{"resync drift above 5", func(r map[string]any) { clockOf(r)["resyncDriftS"] = 5.1 }, "worldClock.resyncDriftS"},
		{"fractional origin", func(r map[string]any) { clockOf(r)["originUnixS"] = 0.5 }, "worldClock.originUnixS"},
		{"origin beyond 2^53", func(r map[string]any) { clockOf(r)["originUnixS"] = 1e17 }, "worldClock.originUnixS"},
		// Rule 2 (fish against zones.json is in TestDensitySetCrossChecks).
		{"duplicate period id", func(r map[string]any) { periodOf(r, "dusk")["id"] = "dawn" }, "duplicate id"},
		{"first period not at 0", func(r map[string]any) { periodOf(r, "dawn")["startFrac"] = 0.05 }, "the first period must start at 0"},
		{"periods out of order", func(r map[string]any) { periodOf(r, "dusk")["startFrac"] = 0.1 }, "above the previous period's startFrac"},
		{"equal period starts", func(r map[string]any) { periodOf(r, "dusk")["startFrac"] = 0.15 }, "above the previous period's startFrac"},
		{"period start at 1", func(r map[string]any) { periodOf(r, "night")["startFrac"] = 1.0 }, "startFrac: must be a number in [0, 1)"},
		{"period shorter than two blends", func(r map[string]any) { periodOf(r, "dusk")["startFrac"] = 0.61 }, "dusk: lasts 216.000 s, less than twice worldClock.blendS"},
		{"last period shorter than two blends", func(r map[string]any) { periodOf(r, "night")["startFrac"] = 0.95 }, "night: lasts 120.000 s"},
		{"period fish not snake_case", func(r map[string]any) { periodOf(r, "day")["fish"] = "Base" }, "periods.day.fish"},
		{"no periods", func(r map[string]any) { clockOf(r)["periods"] = []any{} }, "worldClock.periods: needs at least 1"},
		{"unknown period key", func(r map[string]any) { periodOf(r, "day")["endFrac"] = 0.5 }, `unknown key "endFrac"`},
		// Rule 5.
		{"missing weather", func(r map[string]any) { delete(r, "weather") }, "fishing.weather"},
		{"state the client cannot draw", func(r map[string]any) { stateOf(r, "rain")["id"] = "snow" }, "id: must be one of clear, overcast, rain"},
		{"duplicate state", func(r map[string]any) { stateOf(r, "overcast")["id"] = "clear" }, "duplicate id"},
		{"transition to an unknown state", func(r map[string]any) {
			stateOf(r, "clear")["next"] = map[string]any{"clear": 0.6, "fog": 0.4}
		}, "fog is not a state of the weather"},
		{"zero transition weight", func(r map[string]any) {
			stateOf(r, "clear")["next"] = map[string]any{"clear": 1.0, "overcast": 0.0}
		}, "clear.next.overcast: must be a number > 0"},
		{"weights not summing to 1", func(r map[string]any) { stateOf(r, "clear")["next"].(map[string]any)["clear"] = 0.61 }, "weights sum to"},
		{"empty next", func(r map[string]any) { stateOf(r, "clear")["next"] = map[string]any{} }, "clear.next: must be an object"},
		{"a state nobody can reach", func(r map[string]any) {
			stateOf(r, "overcast")["next"] = map[string]any{"clear": 0.6, "overcast": 0.4}
		}, "every state must be reachable from every other one"},
		{"a state that cannot leave", func(r map[string]any) { stateOf(r, "rain")["next"] = map[string]any{"rain": 1.0} }, "every state must be reachable"},
		{"slot shorter than four blends", func(r map[string]any) { weatherOf(r)["blendS"] = 151.0 }, "weather.slotS: must be at least 4 times blendS"},
		{"slot that does not divide a day", func(r map[string]any) { weatherOf(r)["slotS"] = 700.0 }, "weather.slotS: must be a whole number of seconds that divides 86400"},
		{"fractional slot", func(r map[string]any) { weatherOf(r)["slotS"] = 600.5 }, "weather.slotS"},
		{"intensity of 0", func(r map[string]any) { stateOf(r, "rain")["intensity"] = []any{0.0, 1.0} }, "rain.intensity"},
		{"intensity above 1", func(r map[string]any) { stateOf(r, "rain")["intensity"] = []any{0.3, 1.1} }, "rain.intensity"},
		{"reversed intensity", func(r map[string]any) { stateOf(r, "rain")["intensity"] = []any{0.8, 0.3} }, "rain.intensity"},
		{"unknown state key", func(r map[string]any) { stateOf(r, "rain")["windMs"] = 3.0 }, `unknown key "windMs"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseFishing([]byte(edit(t, "fishing.json", c.change)))
			if err == nil {
				t.Fatal("parse succeeded, want error")
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}

	accepted := []struct {
		name   string
		change func(r map[string]any)
	}{
		{"day of 7200 s", func(r map[string]any) { clockOf(r)["dayLengthS"] = 7200.0 }},
		{"resync drift 5 s", func(r map[string]any) { clockOf(r)["resyncDriftS"] = 5.0 }},
		{"origin in 2026", func(r map[string]any) { clockOf(r)["originUnixS"] = 1796256000.0 }},
		// dusk 0.6-0.7 of 2400 s is 240 s, exactly twice the 120 s blend.
		{"period exactly two blends long", func(r map[string]any) { periodOf(r, "dusk")["startFrac"] = 0.6 }},
		{"weights summing to 1 within rounding", func(r map[string]any) {
			stateOf(r, "overcast")["next"] = map[string]any{"clear": 0.1, "overcast": 0.2, "rain": 0.7}
		}},
		{"slot exactly four blends", func(r map[string]any) { weatherOf(r)["blendS"] = 150.0 }},
		{"intensity at its bounds, and on another state", func(r map[string]any) {
			stateOf(r, "rain")["intensity"] = []any{0.001, 1.0}
			stateOf(r, "overcast")["intensity"] = []any{1.0, 1.0}
		}},
		{"weather with two states", func(r map[string]any) {
			weatherOf(r)["states"] = []any{
				map[string]any{"id": "clear", "nameVi": "Quang", "next": map[string]any{"clear": 0.5, "overcast": 0.5}},
				map[string]any{"id": "overcast", "nameVi": "Âm u", "next": map[string]any{"clear": 1.0}},
			}
		}},
	}
	for _, c := range accepted {
		t.Run("accepts "+c.name, func(t *testing.T) {
			if _, err := ParseFishing([]byte(edit(t, "fishing.json", c.change))); err != nil {
				t.Fatalf("rejected: %v", err)
			}
		})
	}
}

// Rule 6: Ticks demands whole ticks at the real rate.
func TestWorldTicks(t *testing.T) {
	base, err := ParseFishing([]byte(readReal(t, "fishing.json")))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		change  func(c *WorldClock, w *Weather)
		hz      int
		wantErr string
	}{
		{"clock blend not whole ticks", func(c *WorldClock, _ *Weather) { c.BlendS = 120.01 }, 30, "worldClock.blendS: 120.01 s is not a whole number of ticks at 30 Hz"},
		{"resync drift not whole ticks", func(c *WorldClock, _ *Weather) { c.ResyncDriftS = 0.51 }, 30, "worldClock.resyncDriftS"},
		{"period start not whole ticks", func(c *WorldClock, _ *Weather) { c.Periods[2].StartFrac = 0.5500001 }, 30, "dusk.startFrac: starts at"},
		{"drift of half a tick at 1 Hz", func(c *WorldClock, _ *Weather) {}, 1, "worldClock.resyncDriftS"},
		{"zero rate", func(c *WorldClock, _ *Weather) {}, 0, "tick rate 0"},
		{"weather blend not whole ticks", func(_ *WorldClock, w *Weather) { w.BlendS = 90.01 }, 30, "weather.blendS"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clock, weather := base.WorldClock, base.Weather
			clock.Periods = append([]Period(nil), clock.Periods...)
			c.change(&clock, &weather)
			_, errC := clock.Ticks(c.hz)
			_, errW := weather.Ticks(c.hz)
			var msgs []string
			for _, err := range []error{errC, errW} {
				if err != nil {
					msgs = append(msgs, err.Error())
				}
			}
			if all := strings.Join(msgs, "; "); !strings.Contains(all, c.wantErr) {
				t.Fatalf("errors = %q, want one mentioning %q", all, c.wantErr)
			}
		})
	}
	// Accepted: rounding error only, and one-tick blends.
	clock, weather := base.WorldClock, base.Weather
	clock.Periods = append([]Period(nil), clock.Periods...)
	clock.Periods[2].StartFrac = 0.55 + 1e-17
	weather.BlendS = 1.0 / 30
	if _, err := clock.Ticks(30); err != nil {
		t.Errorf("rounding error rejected: %v", err)
	}
	if wt, err := weather.Ticks(30); err != nil || wt.Blend != 1 {
		t.Errorf("one-tick blend: %+v, %v", wt, err)
	}
	if ct, err := base.WorldClock.Ticks(60); err != nil || ct.ResyncDrift != 30 || ct.PeriodStart[3] != 100800 {
		t.Errorf("60 Hz: %+v, %v", ct, err)
	}
}

func TestDensitySets(t *testing.T) {
	zone := realLake(t)
	h := zone.Habitats
	if got := h.DensitySets(); strings.Join(got, ",") != "base,night,twilight" {
		t.Fatalf("DensitySets = %v", got)
	}
	region := func(id string) *Region {
		for i := range h.Regions {
			if h.Regions[i].ID == id {
				return &h.Regions[i]
			}
		}
		t.Fatalf("no region %s", id)
		return nil
	}
	shelf, margin := region("shelf"), region("margin")
	for _, c := range []struct {
		r            *Region
		set, species string
		want         float64
	}{
		{shelf, "twilight", "common_carp", 0.75},
		{shelf, "twilight", "tilapia", 0.08}, // not in the set: plain density
		{shelf, "night", "tilapia", 0.04},
		{shelf, DensitySetBase, "common_carp", 1.0},
		{shelf, "no_such_set", "common_carp", 1.0},
		{margin, "twilight", "common_carp", 1.6},
		{margin, "night", "grass_carp", 0.05},
		{region("landing_bay"), "night", "tilapia", 1.26},
		{region("reed_edge"), "night", "grass_carp", 2.4},
		{region("open_water"), "night", "common_carp", 0.2},
	} {
		if got := c.r.DensityIn(c.set, c.species); got != c.want {
			t.Errorf("%s.DensityIn(%s, %s) = %g, want %g", c.r.ID, c.set, c.species, got, c.want)
		}
	}
	// Spec: dmax of carp rises from 1.0 to 1.6 (margin at twilight).
	if h.MaxDensity("common_carp") != 1.0 || h.MaxDensityAll("common_carp") != 1.6 {
		t.Errorf("carp max density %g, over all sets %g", h.MaxDensity("common_carp"), h.MaxDensityAll("common_carp"))
	}
	if h.MaxDensityAll("tilapia") != 1.8 || h.MaxDensityAll("grass_carp") != 2.8 {
		t.Errorf("tilapia %g, grass carp %g", h.MaxDensityAll("tilapia"), h.MaxDensityAll("grass_carp"))
	}
}

func TestDensityAtRejectsInvalid(t *testing.T) {
	zoneOf := func(r map[string]any) map[string]any { return r["zones"].([]any)[0].(map[string]any) }
	regionOf := func(r map[string]any, id string) map[string]any {
		for _, x := range zoneOf(r)["habitats"].(map[string]any)["regions"].([]any) {
			if x.(map[string]any)["id"] == id {
				return x.(map[string]any)
			}
		}
		panic(id)
	}
	setOf := func(r map[string]any, region, set string) map[string]any {
		return regionOf(r, region)["densityAt"].(map[string]any)[set].(map[string]any)
	}
	cases := []struct {
		name    string
		change  func(r map[string]any)
		wantErr string
	}{
		{"set called base", func(r map[string]any) {
			regionOf(r, "shelf")["densityAt"].(map[string]any)["base"] = map[string]any{"tilapia": 1.0}
		}, `densityAt: "base" is not a valid density set id`},
		{"set id not snake_case", func(r map[string]any) {
			regionOf(r, "shelf")["densityAt"].(map[string]any)["Night"] = map[string]any{"tilapia": 1.0}
		}, `densityAt: "Night" is not a valid density set id`},
		{"foreign species", func(r map[string]any) { setOf(r, "shelf", "night")["pike"] = 1.0 }, "shelf.densityAt.night: pike is not a species of this zone"},
		{"value above 10", func(r map[string]any) { setOf(r, "shelf", "night")["tilapia"] = 10.5 }, "shelf.densityAt.night.tilapia: must be a number in [0, 10]"},
		{"negative value", func(r map[string]any) { setOf(r, "shelf", "night")["tilapia"] = -0.1 }, "shelf.densityAt.night.tilapia"},
		{"null set", func(r map[string]any) { regionOf(r, "shelf")["densityAt"].(map[string]any)["night"] = nil }, "shelf.densityAt.night: must be an object"},
		{"set given as a list", func(r map[string]any) { regionOf(r, "shelf")["densityAt"].(map[string]any)["night"] = []any{1.0} }, "decode zones"},
		{"species absent everywhere in one set", func(r map[string]any) {
			for _, x := range zoneOf(r)["habitats"].(map[string]any)["regions"].([]any) {
				reg := x.(map[string]any)
				da, _ := reg["densityAt"].(map[string]any)
				if da == nil {
					da = map[string]any{}
					reg["densityAt"] = da
				}
				night, _ := da["night"].(map[string]any)
				if night == nil {
					night = map[string]any{}
					da["night"] = night
				}
				night["grass_carp"] = 0.0
			}
		}, "grass_carp has no density above zero anywhere in density set night"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseZones([]byte(edit(t, "zones.json", c.change)))
			if err == nil {
				t.Fatal("parse succeeded, want error")
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}
	for name, change := range map[string]func(r map[string]any){
		"values 0 and 10": func(r map[string]any) {
			setOf(r, "shelf", "night")["tilapia"] = 0.0
			setOf(r, "shelf", "night")["common_carp"] = 10.0
		},
		"a species no override lists still lives in the set through base": func(r map[string]any) {
			delete(setOf(r, "reed_edge", "night"), "grass_carp")
		},
		"no density sets at all": func(r map[string]any) {
			for _, x := range zoneOf(r)["habitats"].(map[string]any)["regions"].([]any) {
				delete(x.(map[string]any), "densityAt")
			}
		},
	} {
		t.Run("accepts "+name, func(t *testing.T) {
			if _, err := ParseZones([]byte(edit(t, "zones.json", change))); err != nil {
				t.Fatalf("rejected: %v", err)
			}
		})
	}
}

// Rules 2 and 4 tie fishing.json to zones.json; Load checks them.
func TestDensitySetCrossChecks(t *testing.T) {
	load := func(t *testing.T, fishing, zones string) error {
		dir := t.TempDir()
		copyRealFishingFiles(t, dir)
		copyReal(t, dir, "fishing.json", fishing)
		copyReal(t, dir, "zones.json", zones)
		_, err := Load(dir)
		return err
	}
	realZones := readReal(t, "zones.json")
	realFishing := readReal(t, "fishing.json")
	noSets := edit(t, "zones.json", func(r map[string]any) {
		for _, x := range r["zones"].([]any)[0].(map[string]any)["habitats"].(map[string]any)["regions"].([]any) {
			delete(x.(map[string]any), "densityAt")
		}
	})
	allBase := edit(t, "fishing.json", func(r map[string]any) {
		for _, p := range clockOf(r)["periods"].([]any) {
			p.(map[string]any)["fish"] = DensitySetBase
		}
	})
	withStorm := edit(t, "zones.json", func(r map[string]any) {
		shelf := r["zones"].([]any)[0].(map[string]any)["habitats"].(map[string]any)["regions"].([]any)[3].(map[string]any)
		shelf["densityAt"].(map[string]any)["storm"] = map[string]any{"tilapia": 1.0}
	})
	cases := []struct {
		name, fishing, zones, wantErr string
	}{
		{"period names a set no zone defines", realFishing, noSets, `periods.dawn.fish: "twilight" is neither base nor a density set of any zone`},
		{"period names an unknown set", edit(t, "fishing.json", func(r map[string]any) { periodOf(r, "day")["fish"] = "dusk_feed" }), realZones, `periods.day.fish: "dusk_feed"`},
		{"set used by no period", allBase, realZones, "density set night is used by no period"},
		{"new set used by no period", realFishing, withStorm, "density set storm is used by no period"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := load(t, c.fishing, c.zones); err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}
	t.Run("accepts every period on base once the sets are gone", func(t *testing.T) {
		if err := load(t, allBase, noSets); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("accepts a new set once a period uses it", func(t *testing.T) {
		fishing := edit(t, "fishing.json", func(r map[string]any) {
			clockOf(r)["periods"] = append(clockOf(r)["periods"].([]any),
				map[string]any{"id": "storm_hour", "nameVi": "Bão", "startFrac": 0.9, "fish": "storm"})
		})
		if err := load(t, fishing, withStorm); err != nil {
			t.Fatal(err)
		}
	})
}

// The data directory used by the cmd/server test exists and holds the
// fixtures directory next to it, which gamedatatest reads.
func TestFixturesNextToData(t *testing.T) {
	if _, err := os.Stat(filepath.Join(realDataDir, "..", "fixtures", "short-day.patch.json")); err != nil {
		t.Fatal(err)
	}
}

func TestWeatherSlots(t *testing.T) {
	w := Weather{SlotS: 600}
	if w.SlotsPerDay() != 144 {
		t.Fatalf("SlotsPerDay = %d", w.SlotsPerDay())
	}
	for _, c := range []struct {
		unixS, abs, day int64
		index           int
	}{
		{0, 0, 0, 0},
		{599, 0, 0, 0},
		{600, 1, 0, 1},
		{86399, 143, 0, 143},
		{86400, 144, 1, 0}, // 00:00 UTC: next day, first slot
		{-1, -1, -1, 143},
		{-600, -1, -1, 143},
		{-601, -2, -1, 142},
		{1796256000 + 3*600 + 5, 1796256000/600 + 3, 1796256000 / 86400, 3},
	} {
		abs := w.AbsSlot(c.unixS)
		day, index := w.SplitSlot(abs)
		if abs != c.abs || day != c.day || index != c.index {
			t.Errorf("unix %d: abs %d day %d index %d, want %d %d %d", c.unixS, abs, day, index, c.abs, c.day, c.index)
		}
		if start := w.SlotStartUnixS(abs); start > c.unixS || c.unixS-start >= 600 {
			t.Errorf("unix %d: slot starts at %d", c.unixS, start)
		}
		if day*w.SlotsPerDay()+int64(index) != abs {
			t.Errorf("unix %d: day*144+index != abs", c.unixS)
		}
	}
	// Never goes back as time goes forward.
	prev := w.AbsSlot(-100000)
	for u := int64(-100000); u < 200000; u += 7 {
		if a := w.AbsSlot(u); a < prev {
			t.Fatalf("slot went back at %d", u)
		} else {
			prev = a
		}
	}
}
