package gamedata

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const realDataDir = "../../../../packages/game-data/data"

func TestLoadRealGameData(t *testing.T) {
	data, err := Load(realDataDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	zone := data.Zones["freshwater_lake_01"]
	if zone == nil {
		t.Fatalf("freshwater_lake_01 missing; zones: %v", data.Zones)
	}
	if zone.MaxPlayers < 1 || len(zone.World.SpawnPoints) < zone.MaxPlayers {
		t.Errorf("maxPlayers %d with %d spawn points", zone.MaxPlayers, len(zone.World.SpawnPoints))
	}
	if !(zone.Movement.WalkSpeedMs > 0) || !(zone.Movement.RunSpeedMs > 0) {
		t.Errorf("speeds not positive: %+v", zone.Movement)
	}
	for i, p := range zone.World.SpawnPoints {
		if !zone.World.Walkable(p.X, p.Z) {
			t.Errorf("spawn point %d (%v, %v) is not walkable", i, p.X, p.Z)
		}
	}
	if len(zone.Methods) != 2 || zone.Methods[0] != MethodFloat || zone.Methods[1] != MethodBottom {
		t.Errorf("methods = %v, want [float bottom]", zone.Methods)
	}
	if data.Gear.HookID != "basic_hook" {
		t.Errorf("gear hook id = %q, want basic_hook", data.Gear.HookID)
	}
}

func TestLoadMissingDirectory(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "nope"))
	if err == nil || !strings.Contains(err.Error(), "zones.json") {
		t.Fatalf("err = %v, want an error naming zones.json", err)
	}
}

func TestLoadReadsFromDirectory(t *testing.T) {
	// Load needs every data file; the fishing files come from the real data
	// and the zone gets the fishing fields Load requires.
	dir := t.TempDir()
	copyRealFishingFiles(t, dir)
	zones := strings.Replace(validZones, `"maxPlayers":2,`, `"maxPlayers":2,`+zoneFishingFields, 1)
	if err := os.WriteFile(filepath.Join(dir, "zones.json"), []byte(zones), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if z := data.Zones["z1"]; z == nil || z.MaxPlayers != 2 || z.World.Lake.RadiusX != 10 || z.Movement.RunSpeedMs != 3 {
		t.Fatalf("unexpected zone: %+v", z)
	}
}

// A 10 x 10 lake at the origin with a 5 m band: walkable radius 10..15.
const validZones = `{"zones":[{"id":"z1","maxPlayers":2,
 "world":{"lake":{"centerX":0,"centerZ":0,"radiusX":10,"radiusZ":10},"shoreBandM":5,
  "spawnPoints":[{"x":12,"z":0,"yaw":0},{"x":-12,"z":0,"yaw":1}]},
 "movement":{"walkSpeedMs":1,"runSpeedMs":3}}]}`

func TestParseZonesRejectsInvalid(t *testing.T) {
	if _, err := ParseZones([]byte(validZones)); err != nil {
		t.Fatalf("baseline document is invalid: %v", err)
	}
	cases := []struct {
		name, old, new, wantErr string
	}{
		{"zero radius", `"radiusX":10`, `"radiusX":0`, "radiusX"},
		{"negative radius", `"radiusZ":10`, `"radiusZ":-1`, "radiusZ"},
		{"missing radius", `"radiusX":10,`, ``, "radiusX"},
		{"missing centre", `"centerX":0,`, ``, "centerX"},
		{"zero shore band", `"shoreBandM":5`, `"shoreBandM":0`, "shoreBandM"},
		{"zero walk speed", `"walkSpeedMs":1`, `"walkSpeedMs":0`, "walkSpeedMs"},
		{"negative run speed", `"runSpeedMs":3`, `"runSpeedMs":-3`, "runSpeedMs"},
		{"missing movement", `"movement":{"walkSpeedMs":1,"runSpeedMs":3}`, `"nameVi":"x"`, "movement"},
		{"unknown zone key", `"maxPlayers":2,`, `"maxPlayers":2,"maxPlayer":2,`, `unknown field "maxPlayer"`},
		{"run slower than walk", `"runSpeedMs":3`, `"runSpeedMs":0.5`, "must not be below walkSpeedMs"},
		{"run faster than a sprinter", `"runSpeedMs":3`, `"runSpeedMs":12.5`, "runSpeedMs: must be <= 12"},
		{"zero max players", `"maxPlayers":2`, `"maxPlayers":0`, "maxPlayers"},
		{"fractional max players", `"maxPlayers":2`, `"maxPlayers":2.5`, "decode"},
		{"huge max players", `"maxPlayers":2`, `"maxPlayers":65`, "maxPlayers"},
		{"too few spawn points", `"maxPlayers":2`, `"maxPlayers":3`, "spawnPoints"},
		{"spawn in the water", `{"x":12,"z":0,"yaw":0}`, `{"x":1,"z":0,"yaw":0}`, "walkable"},
		{"spawn beyond the band", `{"x":12,"z":0,"yaw":0}`, `{"x":40,"z":0,"yaw":0}`, "walkable"},
		{"duplicate spawn", `{"x":-12,"z":0,"yaw":1}`, `{"x":12,"z":0,"yaw":1}`, "duplicate position"},
		{"spawn without yaw", `{"x":12,"z":0,"yaw":0}`, `{"x":12,"z":0}`, "needs x, z and yaw"},
		{"empty id", `"id":"z1"`, `"id":""`, "id"},
		{"no zones", validZones, `{"zones":[]}`, "at least one zone"},
		{"not json", validZones, `{"zones":`, "decode"},
		{"trailing data", validZones, validZones + `{}`, "trailing"},
		{"number overflow", `"radiusX":10`, `"radiusX":1e999`, "decode"},
		{"no method", `"maxPlayers":2,`, `"maxPlayers":2,"methods":[],`, "methods: must be a non-empty list"},
		{"method listed twice", `"maxPlayers":2,`, `"maxPlayers":2,"methods":["float","float"],`, `"float" is listed twice`},
		{"bottom listed twice", `"maxPlayers":2,`, `"maxPlayers":2,"methods":["float","bottom","bottom"],`, `"bottom" is listed twice`},
		{"method of a later phase", `"maxPlayers":2,`, `"maxPlayers":2,"methods":["spinning"],`, `"spinning" is not supported`},
		{"first method is not float", `"maxPlayers":2,`, `"maxPlayers":2,"methods":["bottom","float"],`, `the first method must be "float"`},
		{"bottom without float", `"maxPlayers":2,`, `"maxPlayers":2,"methods":["bottom"],`, `the first method must be "float"`},
		{"empty method name", `"maxPlayers":2,`, `"maxPlayers":2,"methods":["float",""],`, `"" is not supported`},
		{"methods not a list", `"maxPlayers":2,`, `"maxPlayers":2,"methods":"float",`, "decode"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !strings.Contains(validZones, c.old) {
				t.Fatalf("test bug: %q not in baseline", c.old)
			}
			doc := strings.Replace(validZones, c.old, c.new, 1)
			_, err := ParseZones([]byte(doc))
			if err == nil {
				t.Fatal("ParseZones succeeded, want error")
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}
}

func TestParseZonesDuplicateID(t *testing.T) {
	one := strings.TrimSuffix(strings.TrimPrefix(validZones, `{"zones":[`), `]}`)
	_, err := ParseZones([]byte(`{"zones":[` + one + `,` + one + `]}`))
	if err == nil || !strings.Contains(err.Error(), "duplicate id") {
		t.Fatalf("err = %v, want duplicate id", err)
	}
}

func TestWalkable(t *testing.T) {
	// Lake radii 20 x 10 centred at (5, -3); band 4 m. Along the x axis the
	// shore is at dx = 20 and the outer edge at dx = 24; along z, 10 and 14.
	w := World{Lake: &Lake{CenterX: 5, CenterZ: -3, RadiusX: 20, RadiusZ: 10}, ShoreBandM: 4}
	cases := []struct {
		name string
		x, z float64
		want bool
	}{
		{"lake centre", 5, -3, false},
		{"in the water", 20, -3, false},
		{"just inside the shoreline", 24.999, -3, false},
		{"exactly on the shoreline (x)", 25, -3, true},
		{"on the band (x)", 27, -3, true},
		{"exactly on the outer edge (x)", 29, -3, true},
		{"just past the outer edge", 29.001, -3, false},
		{"exactly on the shoreline (z)", 5, 7, true},
		{"exactly on the outer edge (z)", 5, 11, true},
		{"past the outer edge (z)", 5, 11.01, false},
		{"west side of the band", -17, -3, true},
		{"south side of the band", 5, -15, true},
		{"diagonal on the band", 5 + 22*math.Sqrt2/2, -3 + 12*math.Sqrt2/2, true},
		{"diagonal in the water", 5 + 19*math.Sqrt2/2, -3 + 9*math.Sqrt2/2, false},
		{"far away", 1000, 1000, false},
		{"NaN x", math.NaN(), -3, false},
		{"NaN z", 27, math.NaN(), false},
		{"infinite", math.Inf(1), -3, false},
	}
	for _, c := range cases {
		if got := w.Walkable(c.x, c.z); got != c.want {
			t.Errorf("%s: Walkable(%v, %v) = %v, want %v", c.name, c.x, c.z, got, c.want)
		}
	}
}

func TestParseZonesAcceptsSpeedLimits(t *testing.T) {
	for _, doc := range []string{
		strings.Replace(validZones, `"runSpeedMs":3`, `"runSpeedMs":1`, 1),  // run == walk
		strings.Replace(validZones, `"runSpeedMs":3`, `"runSpeedMs":12`, 1), // exactly the cap
	} {
		if _, err := ParseZones([]byte(doc)); err != nil {
			t.Errorf("boundary value rejected: %v", err)
		}
	}
}

func TestCheckTickRate(t *testing.T) {
	zones, err := ParseZones([]byte(validZones)) // band 5 m, lake diameter 20 m, run 3 m/s
	if err != nil {
		t.Fatal(err)
	}
	zone := zones["z1"]
	if err := zone.CheckTickRate(30); err != nil {
		t.Errorf("30 Hz (0.1 m per tick) rejected: %v", err)
	}
	if err := zone.CheckTickRate(6); err != nil { // 0.5 m: exactly a tenth of the band
		t.Errorf("step equal to the limit rejected: %v", err)
	}
	if err := zone.CheckTickRate(5); err == nil || !strings.Contains(err.Error(), "shoreBandM") { // 0.6 m
		t.Errorf("step above a tenth of the band: err = %v, want a shoreBandM error", err)
	}
	if err := zone.CheckTickRate(0); err == nil {
		t.Error("tick rate 0 accepted")
	}

	// A wide band around a tiny lake: the lake diameter is the binding limit.
	tiny := *zone
	lake := *zone.World.Lake // World.Lake is a pointer: copy it, not the zone's
	tiny.World.Lake = &lake
	tiny.World.Lake.RadiusX, tiny.World.Lake.RadiusZ = 40, 1 // smaller diameter 2 m
	tiny.World.ShoreBandM = 100
	if err := tiny.CheckTickRate(10); err == nil || !strings.Contains(err.Error(), "smaller diameter") { // 0.3 m > 0.2 m
		t.Errorf("step above a tenth of the lake diameter: err = %v, want a diameter error", err)
	}
	if err := tiny.CheckTickRate(30); err != nil { // 0.1 m <= 0.2 m
		t.Errorf("tiny lake at 30 Hz rejected: %v", err)
	}

	real, err := Load(realDataDir)
	if err != nil {
		t.Fatal(err)
	}
	for id, z := range real.Zones {
		if err := z.CheckTickRate(30); err != nil {
			t.Errorf("real zone %s fails at 30 Hz: %v", id, err)
		}
	}
}
