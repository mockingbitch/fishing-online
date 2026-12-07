// Package gamedatatest provides game data for tests that cannot wait for
// the real lake: a fixture in which a fish bites within a few seconds of the
// float landing. It is a set of data files, not a switch in the server
// (docs/content/fish-ai/phase-3-fish-ai.md, end of section 5.5), and it goes
// through the same loader and the same validation as the real data.
//
// The package is imported by tests only.
package gamedatatest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ufj/server/internal/gamedata"
)

// FastBiteDir writes a copy of the game data in realDir into a temporary
// directory, changed so that tilapia bite almost at once everywhere, and
// returns that directory. It differs from the real data in:
//
//   - every zone has a single habitat, the whole lake, with a tilapia
//     density of 5 and 0.01 for every other species;
//   - fishAi.landingSettleS is 0;
//   - every period of worldClock uses the base density set (the one region
//     has no density sets), so the fixture bites the same at any time of day;
//   - tilapia notice a bait from 13 m with a chance of 1 per second,
//     approach at 2 m/s, inspect for 0.1-0.2 s and always take.
//
// The directory can also be given to a real server as GAME_DATA_DIR.
func FastBiteDir(tb testing.TB, realDir string) string {
	tb.Helper()
	dir := tb.TempDir()
	edit := func(name string, change func(root map[string]any)) {
		raw, err := os.ReadFile(filepath.Join(realDir, name))
		if err != nil {
			tb.Fatalf("read %s: %v", name, err)
		}
		var root map[string]any
		if err := json.Unmarshal(raw, &root); err != nil {
			tb.Fatalf("decode %s: %v", name, err)
		}
		if change != nil {
			change(root)
		}
		out, err := json.MarshalIndent(root, "", "  ")
		if err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), out, 0o600); err != nil {
			tb.Fatal(err)
		}
	}
	edit("gear.json", nil)
	edit("progression.json", nil)
	edit("zones.json", func(root map[string]any) {
		for _, z := range root["zones"].([]any) {
			zone := z.(map[string]any)
			density := map[string]any{}
			for _, id := range zone["species"].([]any) {
				density[id.(string)] = 0.01
			}
			density["tilapia"] = 5.0
			zone["habitats"] = map[string]any{"regions": []any{map[string]any{
				"id":        "everywhere",
				"nameVi":    "Fixture",
				"shoreBand": map[string]any{"distM": []any{0.0, nil}, "reedArcsOnly": false},
				"density":   density,
			}}}
		}
	})
	edit("species.json", func(root map[string]any) {
		for _, s := range root["species"].([]any) {
			sp := s.(map[string]any)
			if sp["id"] != "tilapia" {
				continue
			}
			ai := sp["ai"].(map[string]any)
			ai["notice"] = map[string]any{"radiusM": 13.0, "chancePerS": 1.0}
			ai["approachSpeedMs"] = 2.0
			ai["inspect"] = map[string]any{"durationS": []any{0.1, 0.2}, "takeChance": 1.0}
		}
	})
	edit("fishing.json", func(root map[string]any) {
		root["fishAi"].(map[string]any)["landingSettleS"] = 0.0
		for _, p := range root["worldClock"].(map[string]any)["periods"].([]any) {
			p.(map[string]any)["fish"] = gamedata.DensitySetBase
		}
	})
	return dir
}

// LoadFastBites loads the fixture of FastBiteDir.
func LoadFastBites(tb testing.TB, realDir string) *gamedata.Data {
	tb.Helper()
	data, err := gamedata.Load(FastBiteDir(tb, realDir))
	if err != nil {
		tb.Fatalf("the fast-bite fixture is not valid game data: %v", err)
	}
	return data
}

// ShortDayDir writes the game data in realDir with the short-day fixture
// applied (packages/game-data/fixtures/short-day.patch.json: a 120 s day,
// 5 s blends, 40 s weather slots) into a temporary directory and returns it.
// realDir must be packages/game-data/data, whose sibling fixtures/ holds the
// patch. `make server-short-day` builds the same directory with
// packages/game-data/make-fixture.mjs.
func ShortDayDir(tb testing.TB, realDir string) string {
	tb.Helper()
	return FixtureDir(tb, realDir, "short-day")
}

// FixtureDir applies packages/game-data/fixtures/<name>.patch.json, a JSON
// merge patch (RFC 7386) keyed by data file name without .json, to the data
// in realDir and writes every data file into a temporary directory. The top
// level "note" of the patch is documentation and is not applied.
func FixtureDir(tb testing.TB, realDir, name string) string {
	tb.Helper()
	raw, err := os.ReadFile(filepath.Join(realDir, "..", "fixtures", name+".patch.json"))
	if err != nil {
		tb.Fatalf("read fixture %s: %v", name, err)
	}
	var patch map[string]any
	if err := json.Unmarshal(raw, &patch); err != nil {
		tb.Fatalf("decode fixture %s: %v", name, err)
	}
	files := []string{"species", "gear", "zones", "fishing", "progression"}
	known := map[string]bool{"note": true}
	for _, f := range files {
		known[f] = true
	}
	for key := range patch {
		if !known[key] {
			tb.Fatalf("fixture %s patches unknown data file %q", name, key)
		}
	}
	dir := tb.TempDir()
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(realDir, f+".json"))
		if err != nil {
			tb.Fatalf("read %s.json: %v", f, err)
		}
		var doc any
		if err := json.Unmarshal(raw, &doc); err != nil {
			tb.Fatalf("decode %s.json: %v", f, err)
		}
		if p, ok := patch[f]; ok {
			doc = MergePatch(doc, p)
		}
		out, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f+".json"), out, 0o600); err != nil {
			tb.Fatal(err)
		}
	}
	return dir
}

// MergePatch applies an RFC 7386 merge patch to target and returns the
// result: objects merge key by key, null deletes a key, anything else
// replaces. target may be changed in place.
func MergePatch(target, patch any) any {
	p, isObj := patch.(map[string]any)
	if !isObj {
		return patch
	}
	t, isObj := target.(map[string]any)
	if !isObj {
		t = map[string]any{}
	}
	for key, value := range p {
		if value == nil {
			delete(t, key)
			continue
		}
		t[key] = MergePatch(t[key], value)
	}
	return t
}
