package gamedata

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// zoneFishingFields completes validZones (a 10 m round lake with a 5 m band)
// into a zone that Load accepts.
const zoneFishingFields = `"methods":["float"],"species":["tilapia"],"castDistanceM":[3,8],` + zoneHabitatFields

// The region defines the density sets the real fishing.json periods name
// (rule 2 of docs/content/world/day-night-weather.md section 4).
const zoneHabitatFields = `"features":{"reedArcs":[]},"habitats":{"regions":[{"id":"all","nameVi":"x","shoreBand":{"distM":[0,null],"reedArcsOnly":false},"density":{"tilapia":1},"densityAt":{"twilight":{"tilapia":1},"night":{"tilapia":1}}}]},`

func readReal(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(realDataDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func copyRealFishingFiles(t *testing.T, dir string) {
	t.Helper()
	for _, name := range []string{"species.json", "gear.json", "fishing.json", "progression.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(readReal(t, name)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLoadRealFishingData(t *testing.T) {
	data, err := Load(realDataDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(data.Species) != 4 || data.Species[0].ID != "tilapia" || data.Species[2].ID != "grass_carp" || data.Species[3].ID != "snakehead" {
		t.Fatalf("species not in file order: %+v", data.Species)
	}
	// The snakehead (Phase 6): in species.json, in no zone of the real data.
	snake := data.SpeciesByID("snakehead")
	if snake.Bite.Kind != BitePlunge || snake.Bite.UnderS != [2]float64{0.7, 1.3} || snake.Bite.WindowS() != 1.4 ||
		snake.AI.Signs.Kind != SignNone || snake.BottomBite == nil || snake.BottomBite.Knocks != [2]float64{0, 0} {
		t.Errorf("snakehead decoded wrong: %+v", snake)
	}
	for id, zone := range data.Zones {
		for _, sp := range zone.Fishing.Species {
			if sp == "snakehead" {
				t.Errorf("zone %s lists the snakehead; it reaches a zone only through a fixture until the three-species playtest", id)
			}
		}
	}
	carp := data.SpeciesByID("common_carp")
	if carp == nil || carp.Bolt.TellS != 0.4 || carp.Bite.Kind != BiteLift || carp.Bite.RunDistM != 0.8 || len(carp.Behaviors) != 3 {
		t.Errorf("common_carp decoded wrong: %+v", carp)
	}
	if grass := data.SpeciesByID("grass_carp"); !grass.DocileUntilBolt || len(grass.DocileBehaviors) != 1 || grass.Behaviors[0].Lateral != LateralRandom {
		t.Errorf("grass_carp decoded wrong: %+v", grass)
	}
	if data.SpeciesByID("shark") != nil {
		t.Error("unknown species found")
	}
	g := data.Gear
	if g.RodID != "basic_rod" || g.RodStiffnessNpm != 120 || g.MaxDragN != 45 || g.DragStepN != 2 ||
		g.BreakingStrengthN != 42 || g.LineStiffnessNm != 600 || g.WornStrength != 0.5 || g.SpoolCapacityM != 50 {
		t.Errorf("gear decoded wrong: %+v", g)
	}
	f := data.Fishing
	if f.StepHz != 60 || f.CastFlightS != 0.9 || f.BiteLeadInS != 0.3 || f.StrikeGraceS != 0.1 || f.Fight.TellMult != 0.3 || f.Fight.SlackTensionN != 2 {
		t.Errorf("fishing decoded wrong: %+v", f)
	}
	zf := data.Zones["freshwater_lake_01"].Fishing
	if zf == nil || len(zf.Species) != 3 || zf.CastDistanceM != [2]float64{10, 25} {
		t.Errorf("zone fishing decoded wrong: %+v", zf)
	}
}

func TestSubSteps(t *testing.T) {
	f := &Fishing{StepHz: 60}
	for _, c := range []struct {
		tick, want int
		ok         bool
	}{{30, 2, true}, {60, 1, true}, {20, 3, true}, {1, 60, true}, {0, 0, false}, {-30, 0, false}, {40, 0, false}, {120, 0, false}, {45, 0, false}} {
		got, err := f.SubSteps(c.tick)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("SubSteps(%d) = %d, %v; want %d, ok=%v", c.tick, got, err, c.want, c.ok)
		}
	}
}

func TestInWater(t *testing.T) {
	w := World{Lake: &Lake{CenterX: 5, CenterZ: -3, RadiusX: 20, RadiusZ: 10}, ShoreBandM: 4}
	nan := math.NaN()
	cases := []struct {
		name string
		x, z float64
		want bool
	}{
		{"centre", 5, -3, true},
		{"just inside (x)", 24.999, -3, true},
		{"exactly on the shoreline is ground", 25, -3, false},
		{"on the band", 27, -3, false},
		{"just inside (z)", 5, 6.999, true},
		{"on the shoreline (z)", 5, 7, false},
		{"far away", 1e300, 0, false},
		{"NaN", nan, -3, false},
		{"NaN z", 5, nan, false},
		{"inf", math.Inf(1), 0, false},
	}
	for _, c := range cases {
		if got := w.InWater(c.x, c.z); got != c.want {
			t.Errorf("%s: InWater(%v, %v) = %v, want %v", c.name, c.x, c.z, got, c.want)
		}
		// Water and ground never overlap.
		if w.InWater(c.x, c.z) && w.Walkable(c.x, c.z) {
			t.Errorf("%s: both water and walkable", c.name)
		}
	}
}

// Every case edits one spot of a real data file and must be rejected with a
// message naming the field.
func TestFishingFilesRejectInvalid(t *testing.T) {
	species := readReal(t, "species.json")
	gear := readReal(t, "gear.json")
	fishing := readReal(t, "fishing.json")
	ids := map[string]bool{"tilapia": true, "common_carp": true, "grass_carp": true, "snakehead": true}
	parse := map[string]func(string) error{
		"species": func(doc string) error { _, err := ParseSpecies([]byte(doc)); return err },
		"gear":    func(doc string) error { _, err := ParseGear([]byte(doc), ids); return err },
		"fishing": func(doc string) error { _, err := ParseFishing([]byte(doc)); return err },
	}
	docs := map[string]string{"species": species, "gear": gear, "fishing": fishing}
	for name, doc := range docs {
		if err := parse[name](doc); err != nil {
			t.Fatalf("real %s.json rejected: %v", name, err)
		}
	}
	cases := []struct {
		file, name, old, new, wantErr string
	}{
		{"species", "zero force", `"forcePerKgN": 16`, `"forcePerKgN": 0`, "tilapia.forcePerKgN"},
		{"species", "missing endurance", `"enduranceS": 8,`, ``, "tilapia.enduranceS"},
		{"species", "negative hook hold", `"hookHoldS": 1.8`, `"hookHoldS": -1`, "hookHoldS"},
		{"species", "string where number", `"enduranceS": 8`, `"enduranceS": "8"`, "enduranceS"},
		{"species", "unknown key", `"enduranceS": 8,`, `"enduranceS": 8, "enduranceZ": 1,`, `unknown key "enduranceZ"`},
		{"species", "removed key spawnWeight", `"enduranceS": 8,`, `"enduranceS": 8, "spawnWeight": 4,`, `unknown key "spawnWeight"`},
		{"species", "unknown top key", `"balanceStatus": "assumed",`, `"balanceStatus": "assumed", "extra": 1,`, `unknown key "extra"`},
		{"species", "bad status", `"balanceStatus": "assumed"`, `"balanceStatus": "final"`, "balanceStatus"},
		{"species", "playtested without date", `"balanceStatus": "assumed"`, `"balanceStatus": "playtested"`, "playtestedOn"},
		{"species", "duplicate id", `"id": "common_carp"`, `"id": "tilapia"`, "duplicate id"},
		{"species", "bad id", `"id": "tilapia"`, `"id": "Tilapia"`, "snake_case"},
		{"species", "negative tell", `"tellS": 0.4`, `"tellS": -0.4`, "bolt.tellS"},
		{"species", "duplicate behaviour", `"name": "DART_IN"`, `"name": "DART"`, "duplicate behaviour name"},
		{"species", "reserved behaviour name", `"name": "PAUSE"`, `"name": "TELL"`, "reserved"},
		{"species", "bad bite kind", `"kind": "nibble"`, `"kind": "gulp"`, "bite.kind"},
		{"species", "bite key of another kind", `"takeRampS": 0.1`, `"takeRampS": 0.1, "liftS": 1`, `unknown key "liftS"`},
		{"species", "zero drift time", `"driftS": 2.4`, `"driftS": 0`, "bite.driftS"},
		{"species", "plunge under shorter than 0.6 s", `"underS": [
          0.7,`, `"underS": [
          0.5,`, "snakehead.bite.underS: must start at 0.6 s or later"},
		{"species", "plunge without riseS", `"riseS": 0.2,`, ``, "snakehead.bite.riseS"},
		{"species", "plunge run as deep as the plunge", `"runDepthM": 0.1,
        "runTilt": 0.8`, `"runDepthM": 0.5,
        "runTilt": 0.8`, "snakehead.bite.runDepthM: must be above plungeDepthM"},
		{"species", "plunge key of another kind", `"underDriftM": 0.15,`, `"underDriftM": 0.15, "windowDelayS": 0.2,`, `unknown key "windowDelayS"`},
		{"species", "sign none with ambient signs", `"kind": "none",
          "ambientPerFishPerMin": 0,`, `"kind": "none",
          "ambientPerFishPerMin": 0.1,`, `ambientPerFishPerMin: must be 0 when kind is "none"`},
		{"species", "sign none with an approach sign", `"approach": {
            "mode": "none"
          }
        }
      }
    }
  ]`, `"approach": {
            "mode": "trail", "everyS": [2, 4]
          }
        }
      }
    }
  ]`, `mode: must be none when kind is "none"`},
		{"species", "missing window delay", `"runDistM": 0.8,
        "windowDelayS": 0.4`, `"runDistM": 0.8`, "bite.windowDelayS"},
		{"species", "bad bottom bite kind", `"kind": "tap"`, `"kind": "wobble"`, "bottomBite.kind"},
		{"species", "bottom key of another kind", `"releaseKickM": 0.01`, `"releaseKickM": 0.01, "knockS": 0.3`, `unknown key "knockS"`},
		{"species", "missing bottom key", `"runDepthM": 0.22,`, ``, "bottomBite.runDepthM"},
		{"species", "fractional tap count", `"taps": [
          3,`, `"taps": [
          2.5,`, "bottomBite.taps"},
		{"species", "negative release kick", `"releaseKickM": 0.01`, `"releaseKickM": -0.01`, "bottomBite.releaseKickM"},
		{"species", "bottom window longer than the float", `"takeHoldS": 0.5,
        "releaseS"`, `"takeHoldS": 0.6,
        "releaseS"`, "they must match within 0.05 s"},
		{"species", "pull window opening after the take", `"windowDelayS": 0.4,
        "releaseS"`, `"windowDelayS": 2.4,
        "releaseS"`, "the strike window would open after the take has ended"},
		{"species", "bottom bite not an object", `"bottomBite": {
        "kind": "tap"`, `"bottomBite": 1, "x": {
        "kind": "tap"`, "bottomBite: must be an object"},
		{"species", "empty list", `"species": [`, `"species": [], "x": [`, "at least 1"},
		{"species", "not json", species, `{`, "decode"},
		{"species", "trailing", species, species + `{}`, "trailing"},
		{"species", "array", species, `[]`, "must be an object"},

		{"gear", "zero rod stiffness", `"stiffnessNpm": 120`, `"stiffnessNpm": 0`, "basic_rod.stiffnessNpm"},
		{"gear", "zero max drag", `"maxDragN": 45`, `"maxDragN": 0`, "maxDragN"},
		{"gear", "initial drag above max", `"initialDragN": 16`, `"initialDragN": 46`, "exceeds maxDragN"},
		{"gear", "zero drag step", `"dragStepN": 2`, `"dragStepN": 0`, "dragStepN"},
		{"gear", "zero stall", `"reelStallN": 45`, `"reelStallN": 0`, "reelStallN"},
		{"gear", "stiction below one", `"dragStiction": 1.2`, `"dragStiction": 0.9`, "dragStiction"},
		{"gear", "missing spool", `"spoolCapacityM": 50,`, ``, "spoolCapacityM"},
		{"gear", "zero line stiffness", `"stiffnessNm": 600`, `"stiffnessNm": 0`, "basic_line.stiffnessNm"},
		{"gear", "zero min stiffness length", `"minStiffnessLengthM": 3`, `"minStiffnessLengthM": 0`, "minStiffnessLengthM"},
		{"gear", "worn strength above one", `"wornStrength": 0.5`, `"wornStrength": 1.5`, "wornStrength"},
		{"gear", "worn strength zero", `"wornStrength": 0.5`, `"wornStrength": 0`, "wornStrength"},
		{"gear", "negative wear", `"reelWearPerS": 0.1`, `"reelWearPerS": -0.1`, "reelWearPerS"},
		{"gear", "unknown reel key", `"dragStepN": 2,`, `"dragStepN": 2, "dragStepM": 2,`, `unknown key "dragStepM"`},
		{"gear", "unknown loadout id", `"reel": "basic_reel"`, `"reel": "big_reel"`, "defaultLoadout.reel"},
		{"gear", "missing loadout slot", `"line": "basic_line",`, ``, "defaultLoadout.line"},
		{"gear", "no rods", `"rods": [`, `"rods": [], "x": [`, "gear.rods"},
		{"gear", "hook size", `"size": 6`, `"size": 0`, "basic_hook.size"},
		{"gear", "bait for unknown species", `"tilapia": 1,`, `"tilapia": 1, "shark": 1,`, "unknown species shark"},
		{"gear", "number overflow", `"maxDragN": 45`, `"maxDragN": 1e999`, "decode"},

		{"fishing", "step rate too low", `"stepHz": 60`, `"stepHz": 20`, "simulation.stepHz"},
		{"fishing", "fractional step rate", `"stepHz": 60`, `"stepHz": 60.5`, "simulation.stepHz"},
		{"fishing", "missing simulation", `"simulation": {
    "stepHz": 60
  },`, ``, "fishing.simulation"},
		{"fishing", "zero flight", `"flightS": 0.9`, `"flightS": 0`, "cast.flightS"},
		{"fishing", "negative lead in", `"leadInS": 0.3`, `"leadInS": -0.3`, "bite.leadInS"},
		{"fishing", "grace too long", `"strikeGraceS": 0.1`, `"strikeGraceS": 0.6`, "strikeGraceS"},
		{"fishing", "missing grace", `"leadInS": 0.3,
    "strikeGraceS": 0.1`, `"leadInS": 0.3`, "bite.strikeGraceS"},
		{"fishing", "zero slack tension", `"slackTensionN": 2`, `"slackTensionN": 0`, "fight.slackTensionN"},
		{"fishing", "revive not above land", `"reviveStamina": 0.3`, `"reviveStamina": 0.12`, "must be above landStaminaMax"},
		{"fishing", "land not above min distance", `"landDistanceM": 2.2`, `"landDistanceM": 1`, "must be above minDistanceM"},
		{"fishing", "stamina floor zero", `"staminaFloor": 0.15`, `"staminaFloor": 0`, "fight.staminaFloor"},
		{"fishing", "added mass below one", `"addedMassFactor": 1.3`, `"addedMassFactor": 0.5`, "fight.addedMassFactor"},
		{"fishing", "zero water drag", `"waterDragPerKg": 4`, `"waterDragPerKg": 0`, "fight.waterDragPerKg"},
		{"fishing", "phi a quarter turn", `"maxPhiRad": 0.85`, `"maxPhiRad": 1.6`, "quarter turn"},
		{"fishing", "missing tell mult", `"slackDecay": 2,
    "tellMult": 0.3`, `"slackDecay": 2`, "fight.tellMult"},
		{"fishing", "unknown fight key", `"slackDecay": 2,`, `"slackDecay": 2, "slackDecai": 2,`, `unknown key "slackDecai"`},
		{"fishing", "unknown section", `"cast": {`, `"casting": {}, "cast": {`, `unknown key "casting"`},
		{"fishing", "missing methods", `"methods": {`, `"methodz": {`, "fishing.methods: must be an object"},
		{"fishing", "methods without float", `"float": {
      "nameVi": "Câu phao",
      "plungeCueDepthM": 0.3,
      "surfaceCueM": 0.02
    },`, ``, "methods.float: is required"},
		{"fishing", "unknown method", `"float": {`, `"spinning": {"nameVi": "x"}, "float": {`, `unknown key "spinning"`},
		{"fishing", "zero tip deflection", `"maxTipDeflectM": 0.3`, `"maxTipDeflectM": 0`, "methods.bottom.maxTipDeflectM"},
		{"fishing", "method without a name", `"nameVi": "Câu phao"`, `"nameVi": ""`, "methods.float.nameVi"},
		{"fishing", "unknown float key", `"surfaceCueM": 0.02`, `"surfaceCueM": 0.02, "plipCueM": 0.1`, `unknown key "plipCueM"`},
	}
	for _, c := range cases {
		t.Run(c.file+"/"+c.name, func(t *testing.T) {
			if !strings.Contains(docs[c.file], c.old) {
				t.Fatalf("test bug: %q not in %s.json", c.old, c.file)
			}
			err := parse[c.file](strings.Replace(docs[c.file], c.old, c.new, 1))
			if err == nil {
				t.Fatal("parse succeeded, want error")
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}
}

func TestLoadCrossChecks(t *testing.T) {
	zonesWith := func(fields string) string {
		return strings.Replace(validZones, `"maxPlayers":2,`, `"maxPlayers":2,"methods":["float"],`+fields, 1)
	}
	cases := []struct {
		name, zones, wantErr string
	}{
		{"zone without fishing fields", validZones, "species and castDistanceM are required"},
		{"zone without habitats", strings.Replace(validZones, `"maxPlayers":2,`, `"maxPlayers":2,"methods":["float"],"species":["tilapia"],"castDistanceM":[3,8],`, 1), "features and habitats are required"},
		{"zone without methods", strings.Replace(validZones, `"maxPlayers":2,`, `"maxPlayers":2,`+strings.Replace(zoneFishingFields, `"methods":["float"],`, "", 1), 1), "methods is required"},
		{"removed key biteWaitS", zonesWith(`"species":["tilapia"],"biteWaitS":[2,4],"castDistanceM":[3,8],` + zoneHabitatFields), `unknown field "biteWaitS"`},
		{"unknown species", zonesWith(`"species":["shark"],"castDistanceM":[3,8],` + strings.ReplaceAll(zoneHabitatFields, "tilapia", "shark")), `unknown value "shark"`},
		{"duplicate species", zonesWith(`"species":["tilapia","tilapia"],"castDistanceM":[3,8],` + zoneHabitatFields), "duplicate"},
		{"empty species", zonesWith(`"species":[],"castDistanceM":[3,8],` + zoneHabitatFields), "species"},
		{"reversed cast", zonesWith(`"species":["tilapia"],"castDistanceM":[8,3],` + zoneHabitatFields), "castDistanceM"},
		{"three numbers", zonesWith(`"species":["tilapia"],"castDistanceM":[3,8,9],` + zoneHabitatFields), "castDistanceM"},
		{"cast beyond the spool", zonesWith(`"species":["tilapia"],"castDistanceM":[3,50],` + zoneHabitatFields), "spool capacity"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			copyRealFishingFiles(t, dir)
			if err := os.WriteFile(filepath.Join(dir, "zones.json"), []byte(c.zones), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load(dir)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}

	// Each fishing file is required.
	for _, missing := range []string{"species.json", "gear.json", "fishing.json", "progression.json"} {
		dir := t.TempDir()
		copyRealFishingFiles(t, dir)
		if err := os.WriteFile(filepath.Join(dir, "zones.json"), []byte(strings.Replace(validZones, `"maxPlayers":2,`, `"maxPlayers":2,`+zoneFishingFields, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err != nil {
			t.Fatalf("complete directory rejected: %v", err)
		}
		if err := os.Remove(filepath.Join(dir, missing)); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), missing) {
			t.Errorf("without %s: err = %v", missing, err)
		}
	}
}

// edit applies a structural change to a real data file and returns the new
// document. Unlike a text replacement it does not depend on how the file is
// formatted.
func edit(t *testing.T, file string, change func(root map[string]any)) string {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal([]byte(readReal(t, file)), &root); err != nil {
		t.Fatalf("decode %s: %v", file, err)
	}
	change(root)
	out, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// speciesOf returns one species object of a decoded species.json.
func speciesOf(t *testing.T, root map[string]any, id string) map[string]any {
	t.Helper()
	for _, item := range root["species"].([]any) {
		if sp := item.(map[string]any); sp["id"] == id {
			return sp
		}
	}
	t.Fatalf("species %s not in the file", id)
	return nil
}

func TestSpeciesFileRejectsInvalid(t *testing.T) {
	bite := func(sp map[string]any) map[string]any { return sp["bite"].(map[string]any) }
	behaviour := func(sp map[string]any, i int) map[string]any {
		return sp["behaviors"].([]any)[i].(map[string]any)
	}
	cases := []struct {
		name, species string
		change        func(sp map[string]any)
		wantErr       string
	}{
		{"zero min weight", "tilapia", func(sp map[string]any) { sp["weightKg"] = []any{0.0, 0.9} }, "weightKg"},
		{"reversed weight", "tilapia", func(sp map[string]any) { sp["weightKg"] = []any{0.9, 0.3} }, "weightKg"},
		{"weight typo", "grass_carp", func(sp map[string]any) { sp["weightKg"] = []any{3.0, 700.0} }, "weightKg"},
		{"missing bolt", "tilapia", func(sp map[string]any) { delete(sp, "bolt") }, "tilapia.bolt"},
		{"zero bolt duration", "tilapia", func(sp map[string]any) { sp["bolt"].(map[string]any)["durS"] = []any{0.0, 0.7} }, "bolt.durS"},
		{"no behaviours", "tilapia", func(sp map[string]any) { sp["behaviors"] = []any{} }, "behaviors: needs at least 1"},
		{"docile without docile behaviours", "grass_carp", func(sp map[string]any) { sp["docileBehaviors"] = []any{} }, "docileBehaviors: needs at least 1"},
		{"zero behaviour weight", "tilapia", func(sp map[string]any) { behaviour(sp, 0)["weight"] = 0.0 }, "DART.weight"},
		{"zero behaviour duration", "tilapia", func(sp map[string]any) { behaviour(sp, 0)["durS"] = []any{0.0, 0.7} }, "DART.durS"},
		{"missing toward", "tilapia", func(sp map[string]any) { delete(behaviour(sp, 2), "toward") }, "PAUSE.toward"},
		{"bad lateral", "tilapia", func(sp map[string]any) { behaviour(sp, 1)["lateral"] = "left" }, "DART_IN.lateral"},
		{"fractional nibbles", "tilapia", func(sp map[string]any) { bite(sp)["nibbles"] = []any{3.0, 6.5} }, "bite.nibbles"},
		{"zero nibbles", "tilapia", func(sp map[string]any) { bite(sp)["nibbles"] = []any{0.0, 6.0} }, "bite.nibbles"},

		// The shape numbers that used to be Go constants.
		{"nibble: missing pop delay", "tilapia", func(sp map[string]any) { delete(bite(sp), "releasePopDelayS") }, "bite.releasePopDelayS"},
		{"nibble: zero pop delay", "tilapia", func(sp map[string]any) { bite(sp)["releasePopDelayS"] = 0.0 }, "bite.releasePopDelayS"},
		{"nibble: negative pop height", "tilapia", func(sp map[string]any) { bite(sp)["releasePopHeightM"] = -0.01 }, "bite.releasePopHeightM"},
		{"nibble: key of another kind", "tilapia", func(sp map[string]any) { bite(sp)["touchS"] = 0.4 }, `unknown key "touchS"`},
		{"lift: missing touchS", "common_carp", func(sp map[string]any) { delete(bite(sp), "touchS") }, "bite.touchS"},
		{"lift: zero touchS", "common_carp", func(sp map[string]any) { bite(sp)["touchS"] = 0.0 }, "bite.touchS"},
		{"lift: negative hold side", "common_carp", func(sp map[string]any) { bite(sp)["holdSideM"] = -1.0 }, "bite.holdSideM"},
		{"lift: zero run depth", "common_carp", func(sp map[string]any) { bite(sp)["runDepthM"] = 0.0 }, "bite.runDepthM"},
		{"lift: run tilt above one", "common_carp", func(sp map[string]any) { bite(sp)["runTilt"] = 1.2 }, "bite.runTilt"},
		{"drift: missing twitchS", "grass_carp", func(sp map[string]any) { delete(bite(sp), "twitchS") }, "bite.twitchS"},
		{"drift: twitch tilt below zero", "grass_carp", func(sp map[string]any) { bite(sp)["twitchTilt"] = -0.1 }, "bite.twitchTilt"},
		{"drift: negative sink start depth", "grass_carp", func(sp map[string]any) { bite(sp)["sinkStartDepthM"] = -0.1 }, "bite.sinkStartDepthM"},
		{"drift: sink start tilt above one", "grass_carp", func(sp map[string]any) { bite(sp)["sinkStartTilt"] = 2.0 }, "bite.sinkStartTilt"},
		{"drift: end tilt above one", "grass_carp", func(sp map[string]any) { bite(sp)["endTilt"] = 1.5 }, "bite.endTilt"},
		{"drift: missing curve", "grass_carp", func(sp map[string]any) { delete(bite(sp), "driftCurve") }, "bite.driftCurve"},
		{"drift: curve below one", "grass_carp", func(sp map[string]any) { bite(sp)["driftCurve"] = 0.5 }, "bite.driftCurve"},
		{"lift: drift key", "common_carp", func(sp map[string]any) { bite(sp)["driftCurve"] = 2.0 }, `unknown key "driftCurve"`},
		{"drift: misspelt key", "grass_carp", func(sp map[string]any) { bite(sp)["endTlit"] = 0.6 }, `unknown key "endTlit"`},

		// The strike window must be reachable.
		{"lift: window opens when the take ends", "common_carp", func(sp map[string]any) {
			b := bite(sp)
			b["windowDelayS"] = b["liftS"].(float64) + b["holdS"].(float64) + b["runS"].(float64)
		}, "strike window would open after the take has ended"},
		{"lift: window opens after the take", "common_carp", func(sp map[string]any) { bite(sp)["windowDelayS"] = 99.0 }, "strike window would open after the take has ended"},
		{"drift: window opens when the drift ends", "grass_carp", func(sp map[string]any) {
			b := bite(sp)
			b["windowDelayS"] = b["driftS"]
		}, "strike window would open after the take has ended"},
		{"drift: sink starts when the drift ends", "grass_carp", func(sp map[string]any) {
			b := bite(sp)
			b["sinkStartS"] = b["driftS"]
		}, "sinkStartS: must be before the end of the drift"},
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
	// The untouched file, re-encoded the same way, is accepted: the edits
	// above fail for their own reason, not because of the re-encoding.
	if _, err := ParseSpecies([]byte(edit(t, "species.json", func(map[string]any) {}))); err != nil {
		t.Fatalf("re-encoded species.json rejected: %v", err)
	}
	// Just inside the limits is accepted.
	ok := edit(t, "species.json", func(root map[string]any) {
		b := bite(speciesOf(t, root, "common_carp"))
		b["windowDelayS"] = b["liftS"].(float64) + b["holdS"].(float64) + b["runS"].(float64) - 0.01
		b["runTilt"] = 1.0
		// The float window is now 0.01 s, which the rod tip signal of the
		// same species would have to match (rule 6); species.json on its own
		// does not require a bottomBite.
		delete(speciesOf(t, root, "common_carp"), "bottomBite")
		d := bite(speciesOf(t, root, "grass_carp"))
		d["twitchTilt"] = 0.0
		d["sinkStartDepthM"] = 0.0
	})
	if _, err := ParseSpecies([]byte(ok)); err != nil {
		t.Fatalf("boundary values rejected: %v", err)
	}
}

func TestFishingFileNewFields(t *testing.T) {
	section := func(root map[string]any, name string) map[string]any { return root[name].(map[string]any) }
	cases := []struct {
		name    string
		change  func(root map[string]any)
		wantErr string
	}{
		{"missing cast cooldown", func(r map[string]any) { delete(section(r, "cast"), "cooldownS") }, "cast.cooldownS"},
		{"negative cast cooldown", func(r map[string]any) { section(r, "cast")["cooldownS"] = -1.0 }, "cast.cooldownS"},
		{"unknown cast key", func(r map[string]any) { section(r, "cast")["cooldown"] = 1.0 }, `unknown key "cooldown"`},
		{"missing settleS", func(r map[string]any) { delete(section(r, "bite"), "settleS") }, "bite.settleS"},
		{"zero settleS", func(r map[string]any) { section(r, "bite")["settleS"] = 0.0 }, "bite.settleS"},
		{"grace longer than the settle", func(r map[string]any) {
			section(r, "bite")["settleS"] = 0.2
			section(r, "bite")["strikeGraceS"] = 0.3
		}, "strikeGraceS: must not exceed settleS"},
		{"negative hook set margin", func(r map[string]any) { section(r, "fight")["hookSetMarginM"] = -0.5 }, "fight.hookSetMarginM"},
		{"missing hook set margin", func(r map[string]any) { delete(section(r, "fight"), "hookSetMarginM") }, "fight.hookSetMarginM"},
		{"negative tell cooldown margin", func(r map[string]any) { section(r, "fight")["tellCooldownMarginS"] = -0.1 }, "fight.tellCooldownMarginS"},
		{"zero lateral radius", func(r map[string]any) { section(r, "fight")["lateralMinRadiusM"] = 0.0 }, "fight.lateralMinRadiusM"},
		{"missing input section", func(r map[string]any) { delete(r, "input") }, "fishing.input"},
		{"zero drag steps", func(r map[string]any) { section(r, "input")["maxDragStepsPerMessage"] = 0.0 }, "input.maxDragStepsPerMessage"},
		{"too many drag steps", func(r map[string]any) { section(r, "input")["maxDragStepsPerMessage"] = 51.0 }, "input.maxDragStepsPerMessage"},
		{"fractional drag steps", func(r map[string]any) { section(r, "input")["maxDragStepsPerMessage"] = 2.5 }, "input.maxDragStepsPerMessage"},
		{"unknown input key", func(r map[string]any) { section(r, "input")["maxDragSteps"] = 5.0 }, `unknown key "maxDragSteps"`},
		{"missing limits section", func(r map[string]any) { delete(r, "limits") }, "fishing.limits"},
		{"fight limit too short", func(r map[string]any) { section(r, "limits")["maxFightS"] = 59.0 }, "limits.maxFightS"},
		{"fight limit zero", func(r map[string]any) { section(r, "limits")["maxFightS"] = 0.0 }, "limits.maxFightS"},
		{"unknown limits key", func(r map[string]any) { section(r, "limits")["maxFightTicks"] = 5.0 }, `unknown key "maxFightTicks"`},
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
	// Boundary values are accepted, and the values reach the struct.
	f, err := ParseFishing([]byte(edit(t, "fishing.json", func(r map[string]any) {
		section(r, "bite")["settleS"] = 0.25
		section(r, "bite")["strikeGraceS"] = 0.25
		section(r, "limits")["maxFightS"] = 60.0
		section(r, "input")["maxDragStepsPerMessage"] = 50.0
		section(r, "fight")["hookSetMarginM"] = 0.0
		section(r, "fight")["tellCooldownMarginS"] = 0.0
		section(r, "fight")["lateralMinRadiusM"] = 4.5
	})))
	if err != nil {
		t.Fatalf("boundary values rejected: %v", err)
	}
	if zero, err := ParseFishing([]byte(edit(t, "fishing.json", func(r map[string]any) { section(r, "cast")["cooldownS"] = 0.0 }))); err != nil || zero.CastCooldownS != 0 {
		t.Fatalf("cooldownS 0 (no cooldown): %v", err)
	}
	if f.SettleS != 0.25 || f.MaxFightS != 60 || f.MaxDragStepsPerMessage != 50 || f.Fight.LateralMinRadiusM != 4.5 || f.Fight.HookSetMarginM != 0 {
		t.Fatalf("values not read: %+v", f)
	}
	// The real file carries the values the vectors were recorded with.
	real, err := ParseFishing([]byte(readReal(t, "fishing.json")))
	if err != nil {
		t.Fatal(err)
	}
	if real.SettleS != 0.4 || real.Fight.HookSetMarginM != 0.5 || real.Fight.TellCooldownMarginS != 0.1 || real.Fight.LateralMinRadiusM != 3 ||
		real.MaxDragStepsPerMessage != 5 || real.MaxFightS != 600 || real.CastCooldownS != 1 {
		t.Fatalf("fishing.json no longer holds the recorded values: %+v", real)
	}
}

// TestZonesRejectUnknownKeys: a misspelt key in zones.json must stop the
// server, as it stops validate.mjs.
func TestZonesRejectUnknownKeys(t *testing.T) {
	cases := map[string]func(root map[string]any){
		"top level": func(r map[string]any) { r["zonez"] = []any{} },
		"zone":      func(r map[string]any) { r["zones"].([]any)[0].(map[string]any)["maxPlayer"] = 8.0 },
		"world": func(r map[string]any) {
			r["zones"].([]any)[0].(map[string]any)["world"].(map[string]any)["shoreBand"] = 14.0
		},
		"lake": func(r map[string]any) {
			r["zones"].([]any)[0].(map[string]any)["world"].(map[string]any)["lake"].(map[string]any)["radius"] = 1.0
		},
		"spawn point": func(r map[string]any) {
			r["zones"].([]any)[0].(map[string]any)["world"].(map[string]any)["spawnPoints"].([]any)[0].(map[string]any)["y"] = 0.0
		},
		"movement": func(r map[string]any) {
			r["zones"].([]any)[0].(map[string]any)["movement"].(map[string]any)["sprintSpeedMs"] = 5.0
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseZones([]byte(edit(t, "zones.json", change)))
			if err == nil || !strings.Contains(err.Error(), "unknown field") {
				t.Fatalf("err = %v, want an unknown-field error", err)
			}
		})
	}
	if _, err := ParseZones([]byte(edit(t, "zones.json", func(map[string]any) {}))); err != nil {
		t.Fatalf("the real zones.json, re-encoded, is rejected: %v", err)
	}
}

func TestLoadRealBottomData(t *testing.T) {
	data, err := Load(realDataDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := data.Fishing.Methods; len(got) != 2 || got[MethodFloat].NameVi == "" || got[MethodBottom].MaxTipDeflectM != 0.3 {
		t.Errorf("fishing.methods decoded wrong: %+v", got)
	}
	want := map[string]BottomKind{"tilapia": BottomTap, "common_carp": BottomPull, "grass_carp": BottomDropback}
	for id, kind := range want {
		sp := data.SpeciesByID(id)
		if sp.BottomBite == nil || sp.BottomBite.Kind != kind {
			t.Fatalf("%s.bottomBite = %+v, want kind %s", id, sp.BottomBite, kind)
		}
		// Rule 6, on the shipped data: the same window as the float.
		if d := math.Abs(sp.BottomBite.WindowS() - sp.Bite.WindowS()); d > 1e-9 {
			t.Errorf("%s: bottom window %g, float window %g", id, sp.BottomBite.WindowS(), sp.Bite.WindowS())
		}
		if err := sp.BottomBite.CheckBottomTicks(30, data.Fishing.SettleS); err != nil {
			t.Errorf("%s: %v", id, err)
		}
	}
	carp := data.SpeciesByID("common_carp").BottomBite
	if carp.Knocks != [2]float64{1, 2} || carp.PullDepthM != 0.12 || carp.RunDepthM != 0.22 || carp.WindowDelayS != 0.4 || carp.ReleaseS != 0.15 {
		t.Errorf("common_carp bottomBite decoded wrong: %+v", carp)
	}
}

func TestCheckBottomTicks(t *testing.T) {
	tap := BottomBite{Kind: BottomTap, TapDownS: 0.1, TapUpS: 0.1, GapS: [2]float64{0.2, 0.45}, TakeRampS: 0.1, TakeHoldS: 0.5, ReleaseS: 0.1}
	pull := BottomBite{Kind: BottomPull, KnockS: 0.3, KnockGapS: [2]float64{0.8, 1.5}, PullS: 1.2, HoldS: 0.6, RunS: 0.6, ReleaseS: 0.15}
	drop := BottomBite{Kind: BottomDropback, TwitchS: 0.3, PauseS: [2]float64{0.6, 1}, RiseS: 0.1, SlackS: 0.5, PullS: 1.2, HoldS: 0.6, ReleaseS: 0.15}
	cases := []struct {
		name    string
		b       BottomBite
		tickHz  int
		settleS float64
		wantErr string
	}{
		{"tap at 30 Hz", tap, 30, 0.4, ""},
		{"pull at 30 Hz", pull, 30, 0.4, ""},
		{"dropback at 30 Hz", drop, 30, 0.4, ""},
		{"tap at 20 Hz: 0.1 s is two ticks", tap, 20, 0.4, "tapDownS: 0.1 s is shorter than 3 ticks at 20 Hz"},
		{"knock half too short", func() BottomBite { b := pull; b.KnockS = 0.18; return b }(), 30, 0.4, "knockS/2"},
		{"pause too short", func() BottomBite { b := drop; b.PauseS = [2]float64{0.05, 1}; return b }(), 30, 0.4, "pauseS[0]"},
		{"settle too short", tap, 30, 0.05, "fishing.bite.settleS"},
		{"no tick rate", tap, 0, 0.4, "tick rate 0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.b.CheckBottomTicks(c.tickHz, c.settleS)
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("err = %v, want none", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}
}

func TestLoadBottomCrossChecks(t *testing.T) {
	zone := strings.Replace(validZones, `"maxPlayers":2,`, `"maxPlayers":2,`+strings.Replace(zoneFishingFields, `"methods":["float"]`, `"methods":["float","bottom"]`, 1), 1)
	// edit changes one decoded data file.
	edit := func(name string, change func(root map[string]any)) func(t *testing.T, dir string) {
		return func(t *testing.T, dir string) {
			var root map[string]any
			if err := json.Unmarshal([]byte(readReal(t, name)), &root); err != nil {
				t.Fatal(err)
			}
			change(root)
			out, err := json.Marshal(root)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), out, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	species := func(root map[string]any, id string) map[string]any {
		for _, s := range root["species"].([]any) {
			if sp := s.(map[string]any); sp["id"] == id {
				return sp
			}
		}
		panic(id)
	}
	cases := []struct {
		name    string
		change  func(t *testing.T, dir string)
		wantErr string
	}{
		{"species of a bottom zone without bottomBite", edit("species.json", func(root map[string]any) {
			delete(species(root, "tilapia"), "bottomBite")
		}), "species.tilapia.bottomBite: is required, zone z1 offers bottom fishing"},
		{"zone method not described", edit("fishing.json", func(root map[string]any) {
			delete(root["methods"].(map[string]any), "bottom")
		}), `zones.z1.methods: "bottom" is not described in fishing.methods`},
		{"tip beyond the bound", edit("species.json", func(root map[string]any) {
			species(root, "common_carp")["bottomBite"].(map[string]any)["runDepthM"] = 0.35
		}), "species.common_carp.bottomBite.runDepthM: 0.35 m exceeds fishing.methods.bottom.maxTipDeflectM"},
		{"two species with the same rod tip signal", edit("species.json", func(root map[string]any) {
			species(root, "grass_carp")["bottomBite"] = species(root, "common_carp")["bottomBite"]
		}), "own rod tip signal"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			copyRealFishingFiles(t, dir)
			if err := os.WriteFile(filepath.Join(dir, "zones.json"), []byte(zone), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(dir); err != nil {
				t.Fatalf("baseline rejected: %v", err)
			}
			c.change(t, dir)
			_, err := Load(dir)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}

	// A species without bottomBite is fine in a float-only zone.
	dir := t.TempDir()
	copyRealFishingFiles(t, dir)
	edit("species.json", func(root map[string]any) { delete(species(root, "tilapia"), "bottomBite") })(t, dir)
	floatOnly := strings.Replace(validZones, `"maxPlayers":2,`, `"maxPlayers":2,`+zoneFishingFields, 1)
	if err := os.WriteFile(filepath.Join(dir, "zones.json"), []byte(floatOnly), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := Load(dir)
	if err != nil {
		t.Fatalf("float-only zone with a species without bottomBite rejected: %v", err)
	}
	if data.SpeciesByID("tilapia").BottomBite != nil {
		t.Error("tilapia has a bottomBite after it was removed")
	}
}
