package gamedata_test

// Tests of the channel geometry (docs/design/phase-6-river-step0.md
// sections 1 to 3) on the flat-channel fixture, and the shared geometry
// vectors of packages/game-data/geometry.mjs. An external test package, so it
// can load fixtures through gamedatatest (which imports gamedata).

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
)

const (
	dataDir         = "../../../../packages/game-data/data"
	geometryVectors = "../../../../packages/game-data/testdata/geometry-vectors.json"
	channelZoneID   = "channel_flat_01"
	channelFixture  = "flat-channel"
)

func loadChannel(t testing.TB) *gamedata.Zone {
	t.Helper()
	data, err := gamedata.Load(gamedatatest.FixtureDir(t, dataDir, channelFixture))
	if err != nil {
		t.Fatalf("load the flat-channel fixture: %v", err)
	}
	zone := data.Zones[channelZoneID]
	if zone == nil {
		t.Fatalf("zone %s missing", channelZoneID)
	}
	return zone
}

// jsNum decodes a JSON number or "NaN", "Infinity", "-Infinity".
type jsNum float64

func (n *jsNum) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		switch s {
		case "NaN":
			*n = jsNum(math.NaN())
		case "Infinity":
			*n = jsNum(math.Inf(1))
		case "-Infinity":
			*n = jsNum(math.Inf(-1))
		default:
			return fmt.Errorf("unknown number string %q", s)
		}
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}
	*n = jsNum(f)
	return nil
}

// TestGeometryVectors replays geometry-vectors.json, generated from
// geometry.mjs: Walkable and InWater at points a few ulps around every edge,
// Bounds and Channel.Coords, bit for bit.
func TestGeometryVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.FromSlash(geometryVectors))
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var file struct {
		Worlds []struct {
			ZoneID  string  `json:"zoneId"`
			Fixture *string `json:"fixture"`
			Bounds  struct {
				MinX, MinZ, SizeX, SizeZ float64
			} `json:"bounds"`
			Probes []struct {
				X        jsNum `json:"x"`
				Z        jsNum `json:"z"`
				Walkable bool  `json:"walkable"`
				InWater  bool  `json:"inWater"`
			} `json:"probes"`
			Coords []struct {
				X, Z, S, N float64
			} `json:"coords"`
		} `json:"worlds"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("decode vectors: %v", err)
	}
	if len(file.Worlds) != 2 {
		t.Fatalf("%d worlds, want a lake and a channel", len(file.Worlds))
	}
	kinds := map[string]bool{}
	for _, wv := range file.Worlds {
		dir := dataDir
		if wv.Fixture != nil {
			dir = gamedatatest.FixtureDir(t, dataDir, *wv.Fixture)
		}
		data, err := gamedata.Load(dir)
		if err != nil {
			t.Fatalf("%s: load: %v", wv.ZoneID, err)
		}
		zone := data.Zones[wv.ZoneID]
		if zone == nil {
			t.Fatalf("zone %s missing", wv.ZoneID)
		}
		w := zone.World
		if w.Lake != nil {
			kinds["lake"] = true
		} else {
			kinds["channel"] = true
		}
		if len(wv.Probes) < 1000 {
			t.Fatalf("%s: %d probes, want at least 1000", wv.ZoneID, len(wv.Probes))
		}
		walk, water, wrong := 0, 0, 0
		for i, p := range wv.Probes {
			x, z := float64(p.X), float64(p.Z)
			gw, gi := w.Walkable(x, z), w.InWater(x, z)
			if gw != p.Walkable || gi != p.InWater {
				wrong++
				if wrong <= 5 {
					t.Errorf("%s probe %d (%v, %v): walkable %v inWater %v, want %v %v", wv.ZoneID, i, x, z, gw, gi, p.Walkable, p.InWater)
				}
			}
			if p.Walkable {
				walk++
			}
			if p.InWater {
				water++
			}
		}
		if wrong > 0 {
			t.Fatalf("%s: %d of %d probes differ from the reference", wv.ZoneID, wrong, len(wv.Probes))
		}
		if walk == 0 || water == 0 || walk+water == len(wv.Probes) {
			t.Fatalf("%s: %d walkable, %d water of %d; the probes must cover land, water and neither", wv.ZoneID, walk, water, len(wv.Probes))
		}
		minX, minZ, sizeX, sizeZ := w.Bounds()
		if b := wv.Bounds; minX != b.MinX || minZ != b.MinZ || sizeX != b.SizeX || sizeZ != b.SizeZ {
			t.Errorf("%s: Bounds = %v %v %v %v, want %+v", wv.ZoneID, minX, minZ, sizeX, sizeZ, b)
		}
		for i, c := range wv.Coords {
			s, n := w.Channel.Coords(c.X, c.Z)
			if s != c.S || n != c.N {
				t.Errorf("%s coords %d: (%v, %v) -> (%v, %v), want (%v, %v)", wv.ZoneID, i, c.X, c.Z, s, n, c.S, c.N)
			}
		}
	}
	if !kinds["lake"] || !kinds["channel"] {
		t.Fatalf("vectors cover %v, want both a lake and a channel", kinds)
	}
}

// TestChannelInWater: the open rectangle less the closed groyne. Origin
// (-100, 10), 200 x 28 m, groyne s 72-75, n 0-7 (x -28..-25, z 10..17).
func TestChannelInWater(t *testing.T) {
	w := loadChannel(t).World
	nan, inf := math.NaN(), math.Inf(1)
	for _, c := range []struct {
		name string
		x, z float64
		want bool
	}{
		{"mid channel", 0, 24, true},
		{"just inside the upstream end", -99.999, 24, true},
		{"upstream end", -100, 24, false},
		{"past the upstream end", -101, 24, false},
		{"just inside the downstream end", 99.999, 24, true},
		{"downstream end", 100, 24, false},
		{"past the downstream end", 130, 24, false},
		{"near bank line", 0, 10, false},
		{"far bank line", 0, 38, false},
		{"beyond the far bank", 0, 40, false},
		{"on the bank", 0, 8, false},
		{"inside the groyne", -26.5, 13, false},
		{"groyne upstream face", -28, 12, false},
		{"groyne downstream face", -25, 12, false},
		{"groyne tip", -26.5, 17, false},
		{"groyne corner", -25, 17, false},
		{"just upstream of the groyne", -28.001, 12, true},
		{"just downstream of the groyne", -24.999, 12, true},
		{"just past the groyne tip", -26.5, 17.001, true},
		{"NaN x", nan, 24, false},
		{"NaN z", 0, nan, false},
		{"infinite x", inf, 24, false},
		{"infinite z", 0, -inf, false},
	} {
		if got := w.InWater(c.x, c.z); got != c.want {
			t.Errorf("%s: InWater(%v, %v) = %v, want %v", c.name, c.x, c.z, got, c.want)
		}
		if w.InWater(c.x, c.z) && w.Walkable(c.x, c.z) {
			t.Errorf("%s: both water and walkable", c.name)
		}
	}
	for _, c := range []struct {
		name string
		x, z float64
		want bool
	}{
		{"spawn line", 0, 8, true},
		{"bank edge", 0, 9.5, true},
		{"between bank and water", 0, 9.75, false},
		{"outer edge", 0, -4, true},
		{"beyond the outer edge", 0, -4.001, false},
		{"upstream end", -100, 8, true},
		{"past the upstream end", -100.001, 8, false},
		{"downstream end", 100, 8, true},
		{"past the downstream end", 100.001, 8, false},
		{"NaN", nan, 8, false},
	} {
		if got := w.Walkable(c.x, c.z); got != c.want {
			t.Errorf("%s: Walkable(%v, %v) = %v, want %v", c.name, c.x, c.z, got, c.want)
		}
	}
}

// TestChannelRegionAt: the rect is listed first and wins over the strips it
// overlaps; the groyne and land are -1; strips and rects are half-open.
func TestChannelRegionAt(t *testing.T) {
	zone := loadChannel(t)
	id := func(x, z float64) string {
		i := zone.RegionAt(x, z)
		if i < 0 {
			return "-"
		}
		return zone.Habitats.Regions[i].ID
	}
	// s = x + 100, n = z - 10. Rect groyne_pocket s [66, 92), n [0, 9).
	for _, c := range []struct {
		name string
		x, z float64
		want string
	}{
		{"rect wins over slack_margin", -30, 12, "groyne_pocket"},
		{"rect wins over seam", -30, 18, "groyne_pocket"},
		{"rect start is inside (s 66)", -34, 12, "groyne_pocket"},
		{"rect end is outside (s 92)", -8, 12, "slack_margin"},
		{"rect top is outside (n 9)", -30, 19, "seam"},
		{"just under the rect top", -30, 18.999, "groyne_pocket"},
		{"on the groyne", -26.5, 13, "-"},
		{"on the bank", -30, 8, "-"},
		{"past the downstream end", 120, 20, "-"},
		{"slack_margin", 0, 12, "slack_margin"},
		{"strip boundary 4.6 goes up", 0, 14.6, "seam"},
		{"strip boundary 10 goes up", 0, 20, "main_current"},
		{"strip boundary 23 goes up", 0, 33, "far_bamboo"},
		{"just under the far bank", 0, 37.999, "far_bamboo"},
		{"NaN", math.NaN(), 20, "-"},
	} {
		if got := id(c.x, c.z); got != c.want {
			t.Errorf("%s: RegionAt(%v, %v) = %s, want %s", c.name, c.x, c.z, got, c.want)
		}
	}
	if d := zone.Density("grass_carp", 0, 35); d != 1.4 {
		t.Errorf("far bamboo grass carp density %v, want 1.4", d)
	}
	if d := zone.Density("grass_carp", -26.5, 13); d != 0 {
		t.Errorf("density on the groyne %v, want 0", d)
	}
}

func TestChannelCheckTickRate(t *testing.T) {
	zone := loadChannel(t)
	if err := zone.CheckTickRate(30); err != nil {
		t.Fatalf("channel at 30 Hz: %v", err)
	}
	narrow := *zone
	narrow.World.WalkNM = [2]float64{-1, -0.5} // 0.5 m band: 0.05 m per tick allowed
	if err := narrow.CheckTickRate(30); err == nil || !strings.Contains(err.Error(), "walkNM") {
		t.Errorf("narrow walkable band: err = %v, want a walkNM error", err)
	}
	thin := *zone
	ch := *zone.World.Channel
	ch.WidthM = 1 // 0.1 m per tick allowed; 3.6 m/s at 30 Hz is 0.12 m
	thin.World.Channel = &ch
	if err := thin.CheckTickRate(30); err == nil || !strings.Contains(err.Error(), "width") {
		t.Errorf("thin channel: err = %v, want a width error", err)
	}
}

// channelZonesJSON returns zones.json of the flat-channel fixture, decoded,
// and the channel and lake zones in it.
func channelZonesJSON(t *testing.T) (root map[string]any, channel, lake map[string]any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(gamedatatest.FixtureDir(t, dataDir, channelFixture), "zones.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	for _, z := range root["zones"].([]any) {
		zm := z.(map[string]any)
		switch zm["id"] {
		case channelZoneID:
			channel = zm
		case "freshwater_lake_01":
			lake = zm
		}
	}
	if channel == nil || lake == nil {
		t.Fatal("fixture zones missing")
	}
	return root, channel, lake
}

// TestChannelZoneRules mirrors the channel cases of geometry.test.mjs: each
// rule of docs/design/phase-6-river-step0.md section 2 (1 to 6) has a case
// that breaks it, and the fixture itself passes.
func TestChannelZoneRules(t *testing.T) {
	obj := func(v any) map[string]any { return v.(map[string]any) }
	list := func(v any) []any { return v.([]any) }
	world := func(z map[string]any) map[string]any { return obj(z["world"]) }
	regions := func(z map[string]any) []any { return list(obj(z["habitats"])["regions"]) }
	region := func(z map[string]any, i int) map[string]any { return obj(regions(z)[i]) }
	solid := func(z map[string]any) map[string]any { return obj(list(world(z)["solids"])[0]) }
	type change func(channel, lake map[string]any)
	cases := []struct {
		name   string
		change change
		want   string // "" = accepted
	}{
		{"the fixture", func(c, l map[string]any) {}, ""},
		// Rule 1.
		{"both lake and channel", func(c, l map[string]any) { world(c)["lake"] = world(l)["lake"] }, "needs exactly one of lake, channel"},
		{"neither lake nor channel", func(c, l map[string]any) { delete(world(c), "channel") }, "needs exactly one of lake, channel"},
		{"a lake with neither", func(c, l map[string]any) { delete(world(l), "lake") }, "needs exactly one of lake, channel"},
		// Rule 2.
		{"a lake without shoreBandM", func(c, l map[string]any) { delete(world(l), "shoreBandM") }, "shoreBandM"},
		{"a channel with shoreBandM", func(c, l map[string]any) { world(c)["shoreBandM"] = 14.0 }, "shoreBandM"},
		{"a lake with walkNM", func(c, l map[string]any) { world(l)["walkNM"] = []any{-14.0, -0.5} }, "walkNM"},
		{"a channel without walkNM", func(c, l map[string]any) { delete(world(c), "walkNM") }, "walkNM"},
		{"walkNM reaching into the water", func(c, l map[string]any) { world(c)["walkNM"] = []any{-14.0, 0.5} }, "walkNM"},
		{"walkNM reversed", func(c, l map[string]any) { world(c)["walkNM"] = []any{-0.5, -14.0} }, "walkNM"},
		{"zero lengthM", func(c, l map[string]any) { obj(world(c)["channel"])["lengthM"] = 0.0 }, "lengthM"},
		{"negative widthM", func(c, l map[string]any) { obj(world(c)["channel"])["widthM"] = -1.0 }, "widthM"},
		{"no solids", func(c, l map[string]any) { delete(world(c), "solids") }, ""},
		{"walkNM ending on the bank line", func(c, l map[string]any) { world(c)["walkNM"] = []any{-14.0, 0.0} }, ""},
		// A null inside a span must not decode as 0 (review 2026-12-11: Go accepted [-14, null] as [-14, 0]; validate.mjs rejects it).
		{"walkNM with a null", func(c, l map[string]any) { world(c)["walkNM"] = []any{-14.0, nil} }, "walkNM"},
		{"solid span with a null", func(c, l map[string]any) { obj(solid(c)["rect"])["nM"] = []any{nil, 7.0} }, "rect.nM"},
		{"strip span with a null", func(c, l map[string]any) { obj(region(c, 4)["strip"])["nM"] = []any{nil, 28.0} }, "strip.nM"},
		// Rule 3.
		{"duplicate solid id", func(c, l map[string]any) {
			world(c)["solids"] = append(list(world(c)["solids"]), map[string]any{"id": "groyne_01", "rect": map[string]any{"sM": []any{120.0, 122.0}, "nM": []any{0.0, 5.0}}})
		}, "duplicate id"},
		{"solid past the downstream end", func(c, l map[string]any) { obj(solid(c)["rect"])["sM"] = []any{190.0, 210.0} }, "inside the channel"},
		{"solid on the bank", func(c, l map[string]any) { obj(solid(c)["rect"])["nM"] = []any{-2.0, 7.0} }, "rect.nM"},
		{"solid with an empty span", func(c, l map[string]any) { obj(solid(c)["rect"])["sM"] = []any{72.0, 72.0} }, "rect.sM"},
		{"solid with an unknown key", func(c, l map[string]any) { solid(c)["height"] = 2.0 }, "height"},
		// Rule 4.
		{"a channel with reed arcs", func(c, l map[string]any) { c["features"] = map[string]any{"reedArcs": []any{}} }, "a channel has no reed arcs"},
		{"a lake without features", func(c, l map[string]any) { delete(l, "features") }, "features"},
		{"a channel with empty features", func(c, l map[string]any) { c["features"] = map[string]any{} }, ""},
		// Rule 5.
		{"a circle in a channel", func(c, l map[string]any) {
			r := region(c, 0)
			delete(r, "rect")
			r["circle"] = map[string]any{"x": -20.0, "z": 14.0, "radiusM": 5.0}
		}, "circle: a channel region uses strip or rect"},
		{"a strip in a lake", func(c, l map[string]any) { region(l, 0)["strip"] = map[string]any{"nM": []any{0.0, 4.0}} }, "strip: a lake region uses circle or shoreBand"},
		{"a region with both strip and rect", func(c, l map[string]any) { region(c, 0)["strip"] = map[string]any{"nM": []any{0.0, 4.0}} }, "needs exactly one of strip, rect"},
		{"strips leaving a gap", func(c, l map[string]any) { obj(region(c, 2)["strip"])["nM"] = []any{5.0, 10.0} }, "nM 4.6 is not covered"},
		{"strips not reaching the far bank", func(c, l map[string]any) { obj(region(c, 4)["strip"])["nM"] = []any{23.0, 27.0} }, "nM 27 is not covered"},
		{"a strip beyond the far bank", func(c, l map[string]any) { obj(region(c, 4)["strip"])["nM"] = []any{23.0, 29.0} }, "strip.nM"},
		{"a rect outside the channel", func(c, l map[string]any) { obj(region(c, 0)["rect"])["sM"] = []any{190.0, 201.0} }, "rect.sM"},
		{"the last region a rect", func(c, l map[string]any) {
			r := map[string]any{}
			for k, v := range region(c, 0) {
				r[k] = v
			}
			r["id"] = "tail"
			obj(c["habitats"])["regions"] = append(regions(c), r)
		}, "the last region of a channel must be a strip"},
		{"a shoreBand in a channel", func(c, l map[string]any) {
			r := region(c, 4)
			delete(r, "strip")
			r["shoreBand"] = map[string]any{"distM": []any{0.0, nil}, "reedArcsOnly": false}
		}, "shoreBand: a channel region uses strip or rect"},
		{"overlapping strips", func(c, l map[string]any) { obj(region(c, 2)["strip"])["nM"] = []any{4.0, 10.0} }, ""},
		{"strips in any order", func(c, l map[string]any) {
			r := regions(c)
			r[1], r[3] = r[3], r[1]
		}, ""},
		// Rule 6.
		{"a spawn point in the water", func(c, l map[string]any) {
			list(world(c)["spawnPoints"])[0] = map[string]any{"x": -70.0, "z": 20.0, "yaw": 0.0}
		}, "walkable"},
		{"a spawn point past the end", func(c, l map[string]any) {
			list(world(c)["spawnPoints"])[0] = map[string]any{"x": 101.0, "z": 8.0, "yaw": 0.0}
		}, "walkable"},
		{"a spawn point between bank and water", func(c, l map[string]any) {
			list(world(c)["spawnPoints"])[0] = map[string]any{"x": -70.0, "z": 9.8, "yaw": 0.0}
		}, "walkable"},
	}
	for _, c := range cases {
		root, channel, lake := channelZonesJSON(t)
		c.change(channel, lake)
		raw, err := json.Marshal(root)
		if err != nil {
			t.Fatal(err)
		}
		_, err = gamedata.ParseZones(raw)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: rejected: %v", c.name, err)
		case c.want != "" && err == nil:
			t.Errorf("%s: accepted, want an error mentioning %q", c.name, c.want)
		case c.want != "" && !strings.Contains(err.Error(), c.want):
			t.Errorf("%s: error does not mention %q:\n%v", c.name, c.want, err)
		}
	}
}
