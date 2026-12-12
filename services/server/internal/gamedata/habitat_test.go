package gamedata

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func realLake(t *testing.T) *Zone {
	t.Helper()
	data, err := Load(realDataDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	zone := data.Zones["freshwater_lake_01"]
	if zone == nil || zone.Habitats == nil {
		t.Fatal("the lake has no habitats")
	}
	return zone
}

func TestArcContains(t *testing.T) {
	plain := Arc{FromDeg: 40, ToDeg: 60}
	wrap := Arc{FromDeg: 347, ToDeg: 19}
	cases := []struct {
		arc  Arc
		deg  float64
		want bool
	}{
		{plain, 40, true}, {plain, 60, true}, {plain, 50, true}, {plain, 39.999, false}, {plain, 60.001, false},
		{plain, 400, true}, {plain, -310, true}, {plain, 220, false},
		{wrap, 347, true}, {wrap, 19, true}, {wrap, 0, true}, {wrap, 359.9, true}, {wrap, 10, true},
		{wrap, 346.9, false}, {wrap, 19.1, false}, {wrap, 180, false}, {wrap, -13, true}, {wrap, 360, true},
	}
	for _, c := range cases {
		if got := c.arc.Contains(c.deg); got != c.want {
			t.Errorf("arc %v-%v contains %v = %v, want %v", c.arc.FromDeg, c.arc.ToDeg, c.deg, got, c.want)
		}
	}
}

func TestAngleAndShoreDistance(t *testing.T) {
	// Lake 70 x 50 centred at (0, 60).
	w := realLake(t).World
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	cases := []struct {
		name            string
		x, z            float64
		wantDeg, wantSD float64
	}{
		{"centre", 0, 60, 0, 50},
		{"east, 10 m in", 60, 60, 0, 10},
		{"north (+z), 5 m in", 0, 105, 90, 5},
		{"west, on the shoreline", -70, 60, 180, 0},
		{"south (spawn side), 8 m in", 0, 18, 270, 8},
		{"south, on land 4 m back", 0, 6, 270, -4},
	}
	for _, c := range cases {
		if got := w.AngleDeg(c.x, c.z); !near(got, c.wantDeg) {
			t.Errorf("%s: angle %v, want %v", c.name, got, c.wantDeg)
		}
		if got := w.ShoreDistM(c.x, c.z); !near(got, c.wantSD) {
			t.Errorf("%s: shore distance %v, want %v", c.name, got, c.wantSD)
		}
	}
	// Angles grow from +x toward +z and stay in [0, 360).
	for _, c := range []struct{ x, z, want float64 }{{1, 61, 45}, {-1, 61, 135}, {-1, 59, 225}, {1, 59, 315}} {
		if got := w.AngleDeg(c.x, c.z); !near(got, c.want) {
			t.Errorf("angle of (%v, %v) = %v, want %v", c.x, c.z, got, c.want)
		}
	}
	// PointAt inverts both, all around the lake; the sign of the distance
	// agrees with InWater.
	for deg := 0.0; deg < 360; deg += 7.3 {
		for _, d := range []float64{-3, 0.5, 8, 22, 40} {
			x, z := w.PointAt(deg, d)
			if !near(w.ShoreDistM(x, z), d) || math.Abs(w.AngleDeg(x, z)-deg) > 1e-9 {
				t.Fatalf("PointAt(%v, %v) = (%v, %v): angle %v, distance %v", deg, d, x, z, w.AngleDeg(x, z), w.ShoreDistM(x, z))
			}
			if w.InWater(x, z) != (d > 0) {
				t.Fatalf("point at %v deg, %v m: InWater = %v", deg, d, w.InWater(x, z))
			}
		}
	}
}

// TestShoreDistAgainstPerpendicular measures how far the radial shore
// distance of the design is from the true (perpendicular) distance to the
// ellipse, which the doc comment of ShoreDistM quotes.
func TestShoreDistAgainstPerpendicular(t *testing.T) {
	w := realLake(t).World
	perpendicular := func(x, z float64) float64 {
		best := math.Inf(1)
		for i := 0; i < 20000; i++ {
			a := 2 * math.Pi * float64(i) / 20000
			sx := w.Lake.CenterX + w.Lake.RadiusX*math.Cos(a)
			sz := w.Lake.CenterZ + w.Lake.RadiusZ*math.Sin(a)
			best = math.Min(best, math.Hypot(x-sx, z-sz))
		}
		return best
	}
	worstRatio, worstAt8 := 0.0, 0.0
	for deg := 0.0; deg < 360; deg += 5 {
		for _, d := range []float64{4, 8, 14, 22} {
			x, z := w.PointAt(deg, d)
			true_ := perpendicular(x, z)
			if true_ > d+1e-6 {
				t.Fatalf("at %v deg the perpendicular distance %v exceeds the radial one %v", deg, true_, d)
			}
			worstRatio = math.Max(worstRatio, (d-true_)/d)
			if d == 8 {
				worstAt8 = math.Max(worstAt8, d-true_)
			}
		}
	}
	t.Logf("radial vs perpendicular shore distance: at most %.1f %% larger; %.2f m at 8 m", 100*worstRatio, worstAt8)
	if worstRatio > 0.085 || worstAt8 > 0.6 {
		t.Fatalf("the radial shore distance is off by %.1f %% (%.2f m at 8 m); update the ShoreDistM comment", 100*worstRatio, worstAt8)
	}
}

func TestRegionAtOnTheRealLake(t *testing.T) {
	zone := realLake(t)
	w := zone.World
	id := func(x, z float64) string {
		i := zone.RegionAt(x, z)
		if i < 0 {
			return "(land)"
		}
		return zone.Habitats.Regions[i].ID
	}
	at := func(deg, dist float64) string { return id(w.PointAt(deg, dist)) }
	cases := []struct {
		name      string
		got, want string
	}{
		{"bay centre", id(0, 24), "landing_bay"},
		{"in front of a spawn point", id(-14, 20), "landing_bay"},
		{"bay wins over margin (first match)", at(270, 3), "landing_bay"},
		{"bay edge, just inside", id(0, 24+25.99), "landing_bay"},
		{"just outside the bay circle, deep", id(0, 24+26.01), "open_water"},
		{"reeds, 5 m out, mid arc 209", at(209, 5), "reed_edge"},
		{"reeds, 13.9 m", at(209, 13.9), "reed_edge"},
		{"reeds end at 14 m: shelf beyond", at(209, 14.01), "shelf"},
		{"arc end is inclusive (219)", at(219, 5), "reed_edge"},
		{"just past the arc: margin", at(219.5, 5), "margin"},
		{"arc through zero (3 deg)", at(3, 5), "reed_edge"},
		{"arc through zero (350 deg)", at(350, 5), "reed_edge"},
		{"margin, open shore 130", at(130, 4), "margin"},
		{"margin ends at 8 m", at(130, 7.99), "margin"},
		{"shelf starts at 8 m", at(130, 8.01), "shelf"},
		{"shelf ends at 22 m", at(130, 21.99), "shelf"},
		{"open water from 22 m", at(130, 22.01), "open_water"},
		{"lake centre", id(0, 60), "open_water"},
		{"on the shoreline is land", at(130, 0), "(land)"},
		{"on the bank", at(130, -2), "(land)"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: %s, want %s", c.name, c.got, c.want)
		}
	}
	// Density lookups and maxima, from the data file.
	x, z := w.PointAt(209, 5)
	if got := zone.Density("grass_carp", x, z); got != zone.Habitats.Regions[1].Density["grass_carp"] || got <= 0 {
		t.Errorf("grass carp density in the reeds = %v", got)
	}
	if zone.Density("tilapia", w.Lake.CenterX+500, 0) != 0 || zone.Density("shark", 0, 24) != 0 {
		t.Error("density outside the water or of an unknown species is not zero")
	}
	for _, sp := range zone.Fishing.Species {
		max := zone.Habitats.MaxDensity(sp)
		found := false
		for _, r := range zone.Habitats.Regions {
			if r.Density[sp] > max {
				t.Errorf("%s: region %s is denser than the maximum", sp, r.ID)
			}
			found = found || r.Density[sp] == max
		}
		if !found || max <= 0 {
			t.Errorf("%s: max density %v", sp, max)
		}
	}
	// The whole reed band of every arc is reed_edge: no earlier region (the
	// bay) takes part of it. Brute force, independent of the loader's check.
	for _, arc := range zone.Habitats.ReedArcs {
		span := math.Mod(arc.ToDeg-arc.FromDeg+360, 360)
		// Stay 0.01 deg off the inclusive ends, where rounding in
		// PointAt/AngleDeg can land on either side.
		for deg := 0.01; deg <= span-0.01; deg += 0.1 {
			for dist := 0.05; dist < 14; dist += 0.1 {
				if got := at(arc.FromDeg+deg, dist); got != "reed_edge" {
					t.Fatalf("%s at %.1f deg, %.2f m from the shore: %s, want reed_edge", arc.ID, math.Mod(arc.FromDeg+deg, 360), dist, got)
				}
			}
		}
	}
	// Every point of the water belongs to a region.
	for xx := -75.0; xx <= 75; xx += 2.5 {
		for zz := 5.0; zz <= 115; zz += 2.5 {
			if w.InWater(xx, zz) != (zone.RegionAt(xx, zz) >= 0) {
				t.Fatalf("(%v, %v): in water %v but region %d", xx, zz, w.InWater(xx, zz), zone.RegionAt(xx, zz))
			}
		}
	}
}

func TestZoneHabitatsRejectInvalid(t *testing.T) {
	zoneOf := func(r map[string]any) map[string]any { return r["zones"].([]any)[0].(map[string]any) }
	arcs := func(r map[string]any) []any {
		return zoneOf(r)["features"].(map[string]any)["reedArcs"].([]any)
	}
	regions := func(r map[string]any) []any {
		return zoneOf(r)["habitats"].(map[string]any)["regions"].([]any)
	}
	region := func(r map[string]any, i int) map[string]any { return regions(r)[i].(map[string]any) }
	cases := []struct {
		name    string
		change  func(r map[string]any)
		wantErr string
	}{
		{"arc angle 360", func(r map[string]any) { arcs(r)[1].(map[string]any)["toDeg"] = 360.0 }, "toDeg: must be a number in [0, 360)"},
		{"arc negative angle", func(r map[string]any) { arcs(r)[1].(map[string]any)["fromDeg"] = -1.0 }, "fromDeg"},
		{"arc of zero length", func(r map[string]any) { arcs(r)[1].(map[string]any)["toDeg"] = arcs(r)[1].(map[string]any)["fromDeg"] }, "must differ"},
		{"arcs overlap", func(r map[string]any) { arcs(r)[1].(map[string]any)["fromDeg"] = 10.0 }, "overlaps reeds_east"},
		{"arc swallowed by another", func(r map[string]any) {
			arcs(r)[0].(map[string]any)["fromDeg"] = 30.0
			arcs(r)[0].(map[string]any)["toDeg"] = 70.0
		}, "overlaps"},
		{"a later arc swallowing an earlier one", func(r map[string]any) {
			arcs(r)[1].(map[string]any)["fromDeg"] = 340.0
			arcs(r)[1].(map[string]any)["toDeg"] = 30.0
		}, "overlaps reeds_east"},
		{"duplicate arc id", func(r map[string]any) { arcs(r)[1].(map[string]any)["id"] = "reeds_east" }, "duplicate id"},
		{"unknown arc key", func(r map[string]any) { arcs(r)[0].(map[string]any)["width"] = 3.0 }, `unknown field "width"`},
		{"missing features", func(r map[string]any) { delete(zoneOf(r), "features") }, "features.reedArcs"},
		{"missing habitats", func(r map[string]any) { delete(zoneOf(r), "habitats") }, "habitats: is required"},
		{"no regions", func(r map[string]any) { zoneOf(r)["habitats"].(map[string]any)["regions"] = []any{} }, "needs at least 1"},
		{"duplicate region id", func(r map[string]any) { region(r, 2)["id"] = "reed_edge" }, "duplicate id"},
		{"region with both shapes", func(r map[string]any) { region(r, 0)["shoreBand"] = region(r, 2)["shoreBand"] }, "exactly one of circle, shoreBand"},
		{"region with no shape", func(r map[string]any) { delete(region(r, 0), "circle") }, "exactly one of circle, shoreBand"},
		{"circle on land", func(r map[string]any) { region(r, 0)["circle"].(map[string]any)["z"] = 2.0 }, "the centre must be in the water"},
		{"circle too small", func(r map[string]any) { region(r, 0)["circle"].(map[string]any)["radiusM"] = 1.0 }, "radiusM: must be a number in [2, 60]"},
		{"circle too large", func(r map[string]any) { region(r, 0)["circle"].(map[string]any)["radiusM"] = 61.0 }, "radiusM"},
		{"band reversed", func(r map[string]any) { region(r, 2)["shoreBand"].(map[string]any)["distM"] = []any{8.0, 8.0} }, "shoreBand.distM"},
		{"band negative", func(r map[string]any) { region(r, 2)["shoreBand"].(map[string]any)["distM"] = []any{-1.0, 8.0} }, "shoreBand.distM"},
		{"band with one number", func(r map[string]any) { region(r, 2)["shoreBand"].(map[string]any)["distM"] = []any{1.0} }, "shoreBand.distM"},
		{"band without reedArcsOnly", func(r map[string]any) { delete(region(r, 2)["shoreBand"].(map[string]any), "reedArcsOnly") }, "reedArcsOnly: must be a boolean"},
		{"open-ended band not last", func(r map[string]any) { region(r, 2)["shoreBand"].(map[string]any)["distM"] = []any{0.0, nil} }, "only the last region may end in null"},
		{"last band not open-ended", func(r map[string]any) { region(r, 4)["shoreBand"].(map[string]any)["distM"] = []any{22.0, 80.0} }, "the last region must be a shoreBand"},
		{"last band reeds only", func(r map[string]any) { region(r, 4)["shoreBand"].(map[string]any)["reedArcsOnly"] = true }, "the last region must be a shoreBand"},
		{"reeds-only band without arcs", func(r map[string]any) { zoneOf(r)["features"].(map[string]any)["reedArcs"] = []any{} }, "reedArcsOnly needs features.reedArcs"},
		{"density missing a species", func(r map[string]any) { delete(region(r, 3)["density"].(map[string]any), "tilapia") }, "shelf.density.tilapia"},
		{"density above 10", func(r map[string]any) { region(r, 3)["density"].(map[string]any)["tilapia"] = 10.5 }, "shelf.density.tilapia: must be a number in [0, 10]"},
		{"negative density", func(r map[string]any) { region(r, 3)["density"].(map[string]any)["tilapia"] = -0.1 }, "shelf.density.tilapia"},
		{"density of a foreign species", func(r map[string]any) { region(r, 3)["density"].(map[string]any)["pike"] = 1.0 }, "pike is not a species of this zone"},
		{"species absent everywhere", func(r map[string]any) {
			for i := range regions(r) {
				region(r, i)["density"].(map[string]any)["grass_carp"] = 0.0
			}
		}, "grass_carp has no density above zero anywhere"},
		{"unknown region key", func(r map[string]any) { region(r, 0)["depthM"] = 2.0 }, `unknown field "depthM"`},
		{"unknown band key", func(r map[string]any) { region(r, 2)["shoreBand"].(map[string]any)["reeds"] = true }, `unknown field "reeds"`},
		{"bay circle over the southeast reeds (data before 2026-12-03)", func(r map[string]any) { arcs(r)[5].(map[string]any)["fromDeg"] = 296.0 }, "landing_bay is listed first and its circle covers part of the reed band of reeds_southeast"},
		{"bay circle over the southeast reeds by a little", func(r map[string]any) { arcs(r)[5].(map[string]any)["fromDeg"] = 308.0 }, "reed band of reeds_southeast"},
		{"larger bay over the southwest reeds", func(r map[string]any) { region(r, 0)["circle"].(map[string]any)["radiusM"] = 40.0 }, "reed band of reeds_southwest"},
		{"shore band listed before the reed band", func(r map[string]any) {
			rs := regions(r)
			rs[0], rs[2] = rs[2], rs[0] // margin first, landing_bay third
		}, "margin is listed first and its shoreBand overlaps distM 0-14"},
		{"removed key biteWaitS", func(r map[string]any) { zoneOf(r)["biteWaitS"] = []any{20.0, 60.0} }, `unknown field "biteWaitS"`},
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
	// Boundary values are accepted.
	ok := edit(t, "zones.json", func(r map[string]any) {
		region(r, 3)["density"].(map[string]any)["tilapia"] = 10.0
		region(r, 3)["density"].(map[string]any)["grass_carp"] = 0.0
		region(r, 0)["circle"].(map[string]any)["radiusM"] = 2.0
		arcs(r)[1].(map[string]any)["fromDeg"] = 19.5
		arcs(r)[5].(map[string]any)["fromDeg"] = 309.0 // clear of the bay from 308.37 deg
	})
	if _, err := ParseZones([]byte(ok)); err != nil {
		t.Fatalf("boundary values rejected: %v", err)
	}
}

func TestSpeciesAIRejectsInvalid(t *testing.T) {
	ai := func(sp map[string]any) map[string]any { return sp["ai"].(map[string]any) }
	sub := func(sp map[string]any, key string) map[string]any { return ai(sp)[key].(map[string]any) }
	approach := func(sp map[string]any) map[string]any { return sub(sp, "signs")["approach"].(map[string]any) }
	cases := []struct {
		name, species string
		change        func(sp map[string]any)
		wantErr       string
	}{
		{"missing ai", "tilapia", func(sp map[string]any) { delete(sp, "ai") }, "tilapia.ai"},
		{"zero cruise speed", "tilapia", func(sp map[string]any) { ai(sp)["cruiseSpeedMs"] = 0.0 }, "ai.cruiseSpeedMs: must be a number in (0, 2]"},
		{"cruise speed above 2", "tilapia", func(sp map[string]any) { ai(sp)["cruiseSpeedMs"] = 2.5 }, "ai.cruiseSpeedMs"},
		{"zero approach speed", "tilapia", func(sp map[string]any) { ai(sp)["approachSpeedMs"] = 0.0 }, "ai.approachSpeedMs"},
		{"zero notice radius", "tilapia", func(sp map[string]any) { sub(sp, "notice")["radiusM"] = 0.0 }, "notice.radiusM"},
		{"notice chance above 1", "tilapia", func(sp map[string]any) { sub(sp, "notice")["chancePerS"] = 1.5 }, "notice.chancePerS"},
		{"zero notice chance", "tilapia", func(sp map[string]any) { sub(sp, "notice")["chancePerS"] = 0.0 }, "notice.chancePerS"},
		{"inspect from zero", "tilapia", func(sp map[string]any) { sub(sp, "inspect")["durationS"] = []any{0.0, 3.0} }, "inspect.durationS"},
		{"inspect over 30 s", "tilapia", func(sp map[string]any) { sub(sp, "inspect")["durationS"] = []any{1.0, 31.0} }, "inspect.durationS"},
		{"inspect reversed", "tilapia", func(sp map[string]any) { sub(sp, "inspect")["durationS"] = []any{3.0, 1.0} }, "inspect.durationS"},
		{"zero take chance", "tilapia", func(sp map[string]any) { sub(sp, "inspect")["takeChance"] = 0.0 }, "inspect.takeChance"},
		{"still bait: zero factor", "grass_carp", func(sp map[string]any) { sub(sp, "inspect")["stillBait"].(map[string]any)["minFactor"] = 0.0 }, "stillBait.minFactor"},
		{"still bait: too slow", "grass_carp", func(sp map[string]any) { sub(sp, "inspect")["stillBait"].(map[string]any)["fullAfterS"] = 301.0 }, "stillBait.fullAfterS"},
		{"still bait: zero time", "grass_carp", func(sp map[string]any) { sub(sp, "inspect")["stillBait"].(map[string]any)["fullAfterS"] = 0.0 }, "stillBait.fullAfterS"},
		{"still bait: unknown key", "grass_carp", func(sp map[string]any) { sub(sp, "inspect")["stillBait"].(map[string]any)["x"] = 1.0 }, `unknown key "x"`},
		{"splash radius above 25", "common_carp", func(sp map[string]any) { sub(sp, "spook")["splashRadiusM"] = 26.0 }, "spook.splashRadiusM"},
		{"strike radius negative", "common_carp", func(sp map[string]any) { sub(sp, "spook")["strikeRadiusM"] = -1.0 }, "spook.strikeRadiusM"},
		{"splash not below notice radius", "common_carp", func(sp map[string]any) { sub(sp, "spook")["splashRadiusM"] = 7.0 }, "splashRadiusM: must be below notice.radiusM"},
		{"unknown sign kind", "tilapia", func(sp map[string]any) { sub(sp, "signs")["kind"] = "splash" }, "signs.kind"},
		{"ambient above 2", "tilapia", func(sp map[string]any) { sub(sp, "signs")["ambientPerFishPerMin"] = 2.1 }, "signs.ambientPerFishPerMin"},
		{"unknown approach mode", "tilapia", func(sp map[string]any) { approach(sp)["mode"] = "often" }, "approach.mode"},
		{"once: chance above 1", "tilapia", func(sp map[string]any) { approach(sp)["chance"] = 1.2 }, "approach.chance"},
		{"once: distance reversed", "tilapia", func(sp map[string]any) { approach(sp)["distM"] = []any{2.0, 0.0} }, "approach.distM"},
		{"once: distance not below notice radius", "tilapia", func(sp map[string]any) { approach(sp)["distM"] = []any{0.0, 4.0} }, "distM: must stay below notice.radiusM"},
		{"once: key of trail", "tilapia", func(sp map[string]any) { approach(sp)["everyS"] = []any{3.0, 5.0} }, `unknown key "everyS"`},
		{"once: missing chance", "tilapia", func(sp map[string]any) { delete(approach(sp), "chance") }, "approach.chance"},
		{"trail: faster than 1 s", "common_carp", func(sp map[string]any) { approach(sp)["everyS"] = []any{0.5, 5.0} }, "approach.everyS"},
		{"trail: key of once", "common_carp", func(sp map[string]any) { approach(sp)["chance"] = 0.5 }, `unknown key "chance"`},
		{"none: with extra key", "common_carp", func(sp map[string]any) {
			sub(sp, "signs")["approach"] = map[string]any{"mode": "none", "chance": 0.5}
		}, `unknown key "chance"`},
		{"unknown ai key", "tilapia", func(sp map[string]any) { ai(sp)["school"] = 3.0 }, `unknown key "school"`},
		{"unknown notice key", "tilapia", func(sp map[string]any) { sub(sp, "notice")["suitability"] = 1.0 }, `unknown key "suitability"`},
		{"removed key spawnWeight", "tilapia", func(sp map[string]any) { sp["spawnWeight"] = 4.0 }, `unknown key "spawnWeight"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := edit(t, "species.json", func(root map[string]any) { c.change(speciesOf(t, root, c.species)) })
			_, err := ParseSpecies([]byte(doc))
			if err == nil {
				t.Fatal("parse succeeded, want error")
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}
	// "none" is a valid mode, and the real values reach the structs.
	doc := edit(t, "species.json", func(root map[string]any) {
		sub(speciesOf(t, root, "common_carp"), "signs")["approach"] = map[string]any{"mode": "none"}
	})
	species, err := ParseSpecies([]byte(doc))
	if err != nil {
		t.Fatalf("approach mode none rejected: %v", err)
	}
	byID := map[string]*Species{}
	for _, sp := range species {
		byID[sp.ID] = sp
	}
	if byID["common_carp"].AI.Signs.Approach.Mode != ApproachNone {
		t.Error("approach mode none not read")
	}
	grass, tilapia := byID["grass_carp"].AI, byID["tilapia"].AI
	if grass.StillBait == nil || grass.StillBait.MinFactor != 0.2 || grass.StillBait.FullAfterS != 60 || tilapia.StillBait != nil {
		t.Errorf("stillBait: grass %+v, tilapia %+v", grass.StillBait, tilapia.StillBait)
	}
	// Every value reaches the struct as it is written in the file. The
	// expectation is read from the file itself, so a balance change does
	// not touch this test.
	var file map[string]any
	if err := json.Unmarshal([]byte(readReal(t, "species.json")), &file); err != nil {
		t.Fatal(err)
	}
	pair := func(v any) [2]float64 { l := v.([]any); return [2]float64{l[0].(float64), l[1].(float64)} }
	num := func(m map[string]any, key string) float64 { return m[key].(float64) }
	for _, sp := range species {
		raw := ai(speciesOf(t, file, sp.ID))
		notice, inspect := raw["notice"].(map[string]any), raw["inspect"].(map[string]any)
		spook, signs := raw["spook"].(map[string]any), raw["signs"].(map[string]any)
		got := sp.AI
		if got.CruiseSpeedMs != num(raw, "cruiseSpeedMs") || got.ApproachSpeedMs != num(raw, "approachSpeedMs") ||
			got.NoticeRadiusM != num(notice, "radiusM") || got.NoticeChancePerS != num(notice, "chancePerS") ||
			got.InspectDurationS != pair(inspect["durationS"]) || got.TakeChance != num(inspect, "takeChance") ||
			got.SplashRadiusM != num(spook, "splashRadiusM") || got.StrikeRadiusM != num(spook, "strikeRadiusM") ||
			got.Signs.Kind != signs["kind"].(string) || got.Signs.AmbientPerFishPerMin != num(signs, "ambientPerFishPerMin") {
			t.Errorf("%s: ai read as %+v, file says %v", sp.ID, got, raw)
		}
		if sp.ID == "common_carp" {
			continue // its approach block was replaced above
		}
		want := ApproachSign{Mode: approach(speciesOf(t, file, sp.ID))["mode"].(string)}
		rawApproach := approach(speciesOf(t, file, sp.ID))
		switch want.Mode {
		case ApproachOnce:
			want.Chance, want.DistM = num(rawApproach, "chance"), pair(rawApproach["distM"])
		case ApproachTrail:
			want.EveryS = pair(rawApproach["everyS"])
		}
		if got.Signs.Approach != want {
			t.Errorf("%s: approach read as %+v, want %+v", sp.ID, got.Signs.Approach, want)
		}
	}
	if grass.Signs.Kind != SignSwirl || tilapia.Signs.Kind != SignDimples || tilapia.Signs.Approach.Mode != ApproachOnce {
		t.Errorf("sign kinds or modes not as the design assigns them: tilapia %+v, grass %+v", tilapia.Signs, grass.Signs)
	}
}

func TestFishAIRejectsInvalid(t *testing.T) {
	block := func(r map[string]any) map[string]any { return r["fishAi"].(map[string]any) }
	signs := func(r map[string]any) map[string]any { return block(r)["signs"].(map[string]any) }
	cases := []struct {
		name    string
		change  func(r map[string]any)
		wantErr string
	}{
		{"missing block", func(r map[string]any) { delete(r, "fishAi") }, "fishing.fishAi"},
		{"step rate zero", func(r map[string]any) { block(r)["stepHz"] = 0.0 }, "fishAi.stepHz"},
		{"step rate 11", func(r map[string]any) { block(r)["stepHz"] = 11.0 }, "fishAi.stepHz"},
		{"fractional step rate", func(r map[string]any) { block(r)["stepHz"] = 2.5 }, "fishAi.stepHz"},
		{"radius below 8", func(r map[string]any) { block(r)["activeRadiusM"] = 7.0 }, "fishAi.activeRadiusM"},
		{"radius above 25", func(r map[string]any) { block(r)["activeRadiusM"] = 26.0 }, "fishAi.activeRadiusM"},
		{"cap below 8", func(r map[string]any) { block(r)["maxFishPerBait"] = 7.0 }, "fishAi.maxFishPerBait"},
		{"cap above 500", func(r map[string]any) { block(r)["maxFishPerBait"] = 501.0 }, "fishAi.maxFishPerBait"},
		{"settle negative", func(r map[string]any) { block(r)["landingSettleS"] = -1.0 }, "fishAi.landingSettleS"},
		{"settle above 15", func(r map[string]any) { block(r)["landingSettleS"] = 16.0 }, "fishAi.landingSettleS"},
		{"inspect distance zero", func(r map[string]any) { block(r)["inspectDistM"] = 0.0 }, "fishAi.inspectDistM"},
		{"inspect distance above 2", func(r map[string]any) { block(r)["inspectDistM"] = 2.5 }, "fishAi.inspectDistM"},
		{"turn below 1", func(r map[string]any) { block(r)["roamTurnEveryS"] = 0.5 }, "fishAi.roamTurnEveryS"},
		{"crowd tau missing", func(r map[string]any) { delete(block(r), "crowdBalanceTauS") }, "fishAi.crowdBalanceTauS"},
		{"crowd tau zero", func(r map[string]any) { block(r)["crowdBalanceTauS"] = 0.0 }, "fishAi.crowdBalanceTauS: must be a number in [1, 600]"},
		{"crowd tau negative", func(r map[string]any) { block(r)["crowdBalanceTauS"] = -20.0 }, "fishAi.crowdBalanceTauS"},
		{"crowd tau below 1", func(r map[string]any) { block(r)["crowdBalanceTauS"] = 0.5 }, "fishAi.crowdBalanceTauS"},
		{"crowd tau above 600", func(r map[string]any) { block(r)["crowdBalanceTauS"] = 601.0 }, "fishAi.crowdBalanceTauS"},
		{"crowd tau not a number", func(r map[string]any) { block(r)["crowdBalanceTauS"] = "20" }, "fishAi.crowdBalanceTauS"},
		{"view below 10", func(r map[string]any) { signs(r)["viewM"] = 9.0 }, "signs.viewM"},
		{"view above 100", func(r map[string]any) { signs(r)["viewM"] = 101.0 }, "signs.viewM"},
		{"float view missing", func(r map[string]any) { delete(signs(r), "floatViewM") }, "signs.floatViewM"},
		{"float view negative", func(r map[string]any) { signs(r)["floatViewM"] = -1.0 }, "signs.floatViewM: must be a number in [0, 15]"},
		{"float view above 15", func(r map[string]any) { signs(r)["floatViewM"] = 15.5 }, "signs.floatViewM"},
		{"jitter above 3", func(r map[string]any) { signs(r)["jitterM"] = 3.5 }, "signs.jitterM"},
		{"zero intensity", func(r map[string]any) { signs(r)["normalIntensity"] = 0.0 }, "signs.normalIntensity"},
		{"normal not below spook", func(r map[string]any) { signs(r)["normalIntensity"] = 1.0 }, "normalIntensity: must be below spookIntensity"},
		{"spook signs above 4", func(r map[string]any) { signs(r)["maxSpookSignsPerEvent"] = 5.0 }, "signs.maxSpookSignsPerEvent"},
		{"unknown key", func(r map[string]any) { block(r)["quietS"] = 30.0 }, `unknown key "quietS"`},
		{"unknown signs key", func(r map[string]any) { signs(r)["fadeS"] = 3.0 }, `unknown key "fadeS"`},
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
	real, err := ParseFishing([]byte(readReal(t, "fishing.json")))
	if err != nil {
		t.Fatal(err)
	}
	// As written in the file, whatever the current balance is.
	var file map[string]any
	if err := json.Unmarshal([]byte(readReal(t, "fishing.json")), &file); err != nil {
		t.Fatal(err)
	}
	raw, rawSigns := block(file), signs(file)
	num := func(m map[string]any, key string) float64 { return m[key].(float64) }
	want := FishAI{
		StepHz: int(num(raw, "stepHz")), ActiveRadiusM: num(raw, "activeRadiusM"), MaxFishPerBait: int(num(raw, "maxFishPerBait")),
		LandingSettleS: num(raw, "landingSettleS"), InspectDistM: num(raw, "inspectDistM"), RoamTurnEveryS: num(raw, "roamTurnEveryS"),
		CrowdBalanceTauS: num(raw, "crowdBalanceTauS"),
		Signs: SignTuning{ViewM: num(rawSigns, "viewM"), FloatViewM: num(rawSigns, "floatViewM"), JitterM: num(rawSigns, "jitterM"), NormalIntensity: num(rawSigns, "normalIntensity"),
			SpookIntensity: num(rawSigns, "spookIntensity"), MaxSpookSignsPerEvent: int(num(rawSigns, "maxSpookSignsPerEvent"))},
	}
	if real.FishAI != want || want.StepHz != 2 || want.Signs.ViewM <= 0 {
		t.Fatalf("fishAi = %+v, file says %+v", real.FishAI, want)
	}
	if want.CrowdBalanceTauS <= 0 {
		t.Fatalf("crowdBalanceTauS = %v, want > 0", want.CrowdBalanceTauS)
	}
	// The ends of the crowdBalanceTauS range are accepted.
	for _, v := range []float64{1, 600} {
		if f, err := ParseFishing([]byte(edit(t, "fishing.json", func(r map[string]any) { block(r)["crowdBalanceTauS"] = v }))); err != nil || f.FishAI.CrowdBalanceTauS != v {
			t.Errorf("crowdBalanceTauS %v: %v", v, err)
		}
	}
	// The ends of the floatViewM range are accepted.
	for _, v := range []float64{0, 15} {
		if f, err := ParseFishing([]byte(edit(t, "fishing.json", func(r map[string]any) { signs(r)["floatViewM"] = v }))); err != nil || f.FishAI.Signs.FloatViewM != v {
			t.Errorf("floatViewM %v: %v", v, err)
		}
	}
	if n, err := real.AISteps(30); err != nil || n != 15 {
		t.Errorf("AISteps(30) = %d, %v; want 15", n, err)
	}
	for _, bad := range []int{0, 7, 31, 45} {
		if _, err := real.AISteps(bad); err == nil {
			t.Errorf("AISteps(%d) accepted a tick rate that is not a multiple of %d", bad, real.FishAI.StepHz)
		}
	}
}

// TestFishAICrossChecks: what only Load can see.
func TestFishAICrossChecks(t *testing.T) {
	cases := []struct {
		name, file string
		change     func(r map[string]any)
		wantErr    string
	}{
		{"two species share a sign", "species.json", func(r map[string]any) {
			speciesOf(t, r, "grass_carp")["ai"].(map[string]any)["signs"].(map[string]any)["kind"] = "bubbles"
		}, `share the surface sign "bubbles"`},
		{"notice radius reaches the active radius", "fishing.json", func(r map[string]any) {
			r["fishAi"].(map[string]any)["activeRadiusM"] = 9.0
		}, "grass_carp.ai.notice.radiusM: must be below fishing.fishAi.activeRadiusM"},
		{"once sign closer than a fish ever comes", "species.json", func(r map[string]any) {
			speciesOf(t, r, "tilapia")["ai"].(map[string]any)["signs"].(map[string]any)["approach"].(map[string]any)["distM"] = []any{0.5, 2.0}
		}, "tilapia.ai.signs.approach.distM: must start at or beyond fishing.fishAi.inspectDistM"},
		{"inspect distance beyond the start of a once sign", "fishing.json", func(r map[string]any) {
			r["fishAi"].(map[string]any)["inspectDistM"] = 0.7
		}, "tilapia.ai.signs.approach.distM: must start at or beyond fishing.fishAi.inspectDistM"},
		{"bait says nothing about a species", "gear.json", func(r map[string]any) {
			delete(r["baits"].([]any)[0].(map[string]any)["attraction"].(map[string]any), "grass_carp")
		}, "basic_bait.attraction.grass_carp: must be a number in [0, 1]"},
		{"bait attraction above 1", "gear.json", func(r map[string]any) {
			r["baits"].([]any)[0].(map[string]any)["attraction"].(map[string]any)["tilapia"] = 1.5
		}, "basic_bait.attraction.tilapia: must be a number in [0, 1]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			copyRealFishingFiles(t, dir)
			copyReal(t, dir, "zones.json", readReal(t, "zones.json"))
			copyReal(t, dir, c.file, edit(t, c.file, c.change))
			_, err := Load(dir)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}
}

func copyReal(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestReedShadowSafetyMargin places a circle that cuts into the reed band only
// between two samples of the angle sweep, so that only the sweep's safety
// margin can reject it: with `gap < 0` in place of `gap < slack` the data
// would be accepted.
func TestReedShadowSafetyMargin(t *testing.T) {
	zone := realLake(t)
	w := zone.World
	var arc Arc
	for _, a := range zone.Habitats.ReedArcs {
		if a.ID == "reeds_southeast" {
			arc = a
		}
	}
	if arc.FromDeg != 310 || arc.ToDeg != 326 {
		t.Fatalf("reeds_southeast = %v-%v, the test assumes 310-326", arc.FromDeg, arc.ToDeg)
	}
	band := zone.Habitats.Regions[1].Band
	if zone.Habitats.Regions[1].ID != "reed_edge" || band == nil {
		t.Fatal("region 1 is not the reed_edge band")
	}
	to := band.ToM
	const steps = 320 // 16 deg in reedShadowStepDeg steps
	if got := int(math.Ceil((arc.ToDeg - arc.FromDeg) / reedShadowStepDeg)); got != steps {
		t.Fatalf("sweep has %d steps, want %d", got, steps)
	}
	sample := func(k float64) float64 { return arc.FromDeg + (arc.ToDeg-arc.FromDeg)*k/steps }
	mid := sample(100.5)
	const h = 1e-4
	ax, az := w.PointAt(mid-h, to)
	bx, bz := w.PointAt(mid+h, to)
	ex, ez := w.PointAt(mid, to)
	nx, nz := -(bz - az), bx-ax
	if nx*(w.Lake.CenterX-ex)+nz*(w.Lake.CenterZ-ez) < 0 {
		nx, nz = -nx, -nz
	}
	l := math.Hypot(nx, nz)
	const radius, p = 2.0, 3e-5
	cx, cz := ex+nx/l*(radius-p), ez+nz/l*(radius-p)

	// Exact gap between the circle and the band's radial segment at an angle.
	segGap := func(deg float64) float64 {
		theta := deg * math.Pi / 180
		ux, uz := math.Cos(theta), math.Sin(theta)
		s := w.ShoreRadiusM(theta)
		px, pz := cx-w.Lake.CenterX, cz-w.Lake.CenterZ
		along := math.Min(s, math.Max(s-to, px*ux+pz*uz))
		return math.Hypot(px-along*ux, pz-along*uz) - radius
	}
	if g := segGap(mid); !(g < 0 && g > -0.03) {
		t.Fatalf("the circle cuts into the band by %g m, want between 0 and 0.03", -g)
	}
	for k := 0; k <= steps; k++ {
		if g := segGap(sample(float64(k))); g <= 0 {
			t.Fatalf("sample %d already touches the circle (gap %g)", k, g)
		}
	}

	_, err := ParseZones([]byte(edit(t, "zones.json", func(r map[string]any) {
		bay := r["zones"].([]any)[0].(map[string]any)["habitats"].(map[string]any)["regions"].([]any)[0].(map[string]any)
		bay["circle"] = map[string]any{"x": cx, "z": cz, "radiusM": radius}
	})))
	if err == nil || !strings.Contains(err.Error(), "landing_bay is listed first and its circle covers part of the reed band of reeds_southeast") {
		t.Fatalf("err = %v, want the circle rejected", err)
	}
}
