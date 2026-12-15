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
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/ufj/server/internal/gamedata"
)

// FastBiteDir writes a copy of the game data in realDir into a temporary
// directory, changed so that tilapia bite almost at once everywhere, and
// returns that directory. It differs from the real data in:
//
//   - every zone has a single habitat, the whole lake (or the whole width
//     of a channel), with a tilapia density of 5 and 0.01 for every other
//     species;
//   - fishAi.landingSettleS is 0;
//   - every period of worldClock uses the base density set (the one region
//     has no density sets), so the fixture bites the same at any time of day;
//   - tilapia notice a bait from 13 m with a chance of 1 per second,
//     approach at 2 m/s, inspect for 0.1-0.2 s and always take.
//
// The directory carries the fixture marker (gamedata.FixtureMarkerFile):
// the fixtures of realDir's own marker, if any, then "fast-bite". It can
// also be given to a real server as GAME_DATA_DIR together with
// GAME_DATA_ALLOW_FIXTURE=1.
func FastBiteDir(tb testing.TB, realDir string) string {
	tb.Helper()
	dir := tb.TempDir()
	source, err := gamedata.ReadFixtureMarker(realDir)
	if err != nil {
		tb.Fatalf("fixture marker of %s: %v", realDir, err)
	}
	WriteFixtureMarker(tb, dir, append(source, FastBiteFixture)...)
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
			everywhere := map[string]any{
				"id":        "everywhere",
				"nameVi":    "Fixture",
				"shoreBand": map[string]any{"distM": []any{0.0, nil}, "reedArcsOnly": false},
				"density":   density,
			}
			// A channel (Phase 6) has strips, not shore bands: one strip
			// across the whole width.
			if channel, ok := zone["world"].(map[string]any)["channel"].(map[string]any); ok {
				delete(everywhere, "shoreBand")
				everywhere["strip"] = map[string]any{"nM": []any{0.0, channel["widthM"]}}
			}
			zone["habitats"] = map[string]any{"regions": []any{everywhere}}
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

// FastBiteFixture is the name FastBiteDir adds to the fixture marker.
const FastBiteFixture = "fast-bite"

// WriteFixtureMarker writes dir/fixture.json naming the fixtures, in order,
// without repeats. It writes nothing when names is empty.
func WriteFixtureMarker(tb testing.TB, dir string, names ...string) {
	tb.Helper()
	if len(names) == 0 {
		return
	}
	seen := map[string]bool{}
	var unique []string
	for _, n := range names {
		if !seen[n] {
			seen[n] = true
			unique = append(unique, n)
		}
	}
	out, err := json.Marshal(map[string][]string{"fixtures": unique})
	if err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, gamedata.FixtureMarkerFile), append(out, '\n'), 0o600); err != nil {
		tb.Fatal(err)
	}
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

// fixtureFlag names the fixtures DataDir applies, comma-separated, in order.
// It is registered in every test binary that imports this package. Use it
// only together with -run on the measurement and golden tests: many unit
// tests assume the three species of the real lake
// (docs/design/phase-6-snakehead.md section 6).
var fixtureFlag = flag.String("data.fixture", "", "apply these packages/game-data/fixtures (comma-separated, in order) to the game data of the tests that read it through gamedatatest.DataDir")

// Fixtures returns the value of the -data.fixture flag: the fixtures DataDir
// applies, comma-separated, or "" for the real data. A golden test keys its
// file on it, so a trace recorded on a fixture never overwrites the real one.
func Fixtures() string { return *fixtureFlag }

// DataDir returns realDir, or, when the -data.fixture flag names fixtures,
// a temporary directory with the data of realDir and those fixtures
// applied in order.
func DataDir(tb testing.TB, realDir string) string {
	tb.Helper()
	if *fixtureFlag == "" {
		return realDir
	}
	names, err := FixtureNames(*fixtureFlag)
	if err != nil {
		tb.Fatalf("-data.fixture: %v", err)
	}
	return FixtureDir(tb, realDir, names...)
}

// FixtureNames splits a comma-separated list of fixture names.
func FixtureNames(list string) ([]string, error) {
	parts := strings.Split(list, ",")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
		if parts[i] == "" {
			return nil, fmt.Errorf("fixture list %q has an empty name", list)
		}
	}
	return parts, nil
}

var fixtureName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// FixtureDir applies packages/game-data/fixtures/<name>.patch.json for each
// name in order, each a JSON merge patch (RFC 7386, with the "$byId" list
// extension of MergePatch) keyed by data file name without .json, to the
// data in realDir and writes every data file into a temporary directory.
// The top level "note" of a patch is documentation and is not applied.
// packages/game-data/fixtures.mjs applies the same files the same way. The
// directory carries the fixture marker naming the fixtures (none when names
// is empty). Its bytes differ from what make-fixture.mjs writes, so its
// game data hash does too.
func FixtureDir(tb testing.TB, realDir string, names ...string) string {
	tb.Helper()
	files := gamedata.DataFiles
	known := map[string]bool{"note": true}
	docs := map[string]any{}
	for _, f := range files {
		known[f] = true
		raw, err := os.ReadFile(filepath.Join(realDir, f+".json"))
		if err != nil {
			tb.Fatalf("read %s.json: %v", f, err)
		}
		var doc any
		if err := json.Unmarshal(raw, &doc); err != nil {
			tb.Fatalf("decode %s.json: %v", f, err)
		}
		docs[f] = doc
	}
	for _, name := range names {
		if !fixtureName.MatchString(name) {
			tb.Fatalf("fixture name %q is not kebab-case", name)
		}
		raw, err := os.ReadFile(filepath.Join(realDir, "..", "fixtures", name+".patch.json"))
		if err != nil {
			tb.Fatalf("read fixture %s: %v", name, err)
		}
		var patch map[string]any
		if err := json.Unmarshal(raw, &patch); err != nil {
			tb.Fatalf("decode fixture %s: %v", name, err)
		}
		for key := range patch {
			if !known[key] {
				tb.Fatalf("fixture %s patches unknown data file %q", name, key)
			}
		}
		for _, f := range files {
			if p, ok := patch[f]; ok {
				doc, err := MergePatch(docs[f], p)
				if err != nil {
					tb.Fatalf("fixture %s, %s: %v", name, f, err)
				}
				docs[f] = doc
			}
		}
	}
	dir := tb.TempDir()
	WriteFixtureMarker(tb, dir, names...)
	for _, f := range files {
		out, err := json.MarshalIndent(docs[f], "", "  ")
		if err != nil {
			tb.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f+".json"), out, 0o600); err != nil {
			tb.Fatal(err)
		}
	}
	return dir
}

// ByID is the key of the list patch: {"$byId": {"<id>": <patch>, ...}}
// applied to a list of objects with an "id" patches entries by id. An entry
// with that id is merge-patched (the patch may not change its id); null
// removes it (an absent id is an error); an absent id is appended as
// {"id": "<id>", ...patch}, new entries in ascending id order. "$byId" must
// be the only key of its object, its target a list, absent or null, and each
// value an object or null. The list keeps its order.
const ByID = "$byId"

// MergePatch applies an RFC 7386 merge patch, with the ByID list
// extension, to target and returns the result: objects merge key by key,
// null deletes a key, anything else replaces. target may be changed in
// place. It mirrors mergePatch of packages/game-data/fixtures.mjs; the
// shared cases are packages/game-data/testdata/merge-patch-cases.json.
func MergePatch(target, patch any) (any, error) {
	return mergePatch(target, patch, "")
}

func mergePatch(target, patch any, where string) (any, error) {
	p, isObj := patch.(map[string]any)
	if !isObj {
		return patch, nil
	}
	if _, byID := p[ByID]; byID {
		return patchByID(target, p, where)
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
		v, err := mergePatch(t[key], value, where+"."+key)
		if err != nil {
			return nil, err
		}
		t[key] = v
	}
	return t, nil
}

func patchByID(target any, p map[string]any, where string) (any, error) {
	at := where
	if at == "" {
		at = "(root)"
	}
	if len(p) != 1 {
		return nil, fmt.Errorf("merge patch %s: %q must be the only key of its object", at, ByID)
	}
	byID, ok := p[ByID].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("merge patch %s.%s: must be an object of id to patch", at, ByID)
	}
	var out []any
	switch t := target.(type) {
	case nil:
	case []any:
		out = t
	default:
		return nil, fmt.Errorf("merge patch %s: %q needs a list to patch", at, ByID)
	}
	indexOf := func(id string) int {
		for i, e := range out {
			if m, ok := e.(map[string]any); ok && m["id"] == id {
				return i
			}
		}
		return -1
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	// Applied in ascending id order: the result cannot depend on the order
	// of the keys (a Go map has none). Distinct ids touch distinct entries,
	// so the order only matters for the appended ones, which the rule puts
	// in ascending id order on both sides.
	sort.Strings(ids)
	var added []string
	for _, id := range ids {
		ew := at + "." + ByID + "." + id
		entry := byID[id]
		m, isObj := entry.(map[string]any)
		if entry != nil && !isObj {
			return nil, fmt.Errorf("merge patch %s: must be an object or null", ew)
		}
		if isObj {
			if own, has := m["id"]; has && own != id {
				return nil, fmt.Errorf("merge patch %s: may not change the id", ew)
			}
		}
		i := indexOf(id)
		switch {
		case entry == nil && i < 0:
			return nil, fmt.Errorf("merge patch %s: no entry with this id to remove", ew)
		case entry == nil:
			out = append(out[:i:i], out[i+1:]...)
		case i >= 0:
			v, err := mergePatch(out[i], m, ew)
			if err != nil {
				return nil, err
			}
			out[i] = v
		default:
			added = append(added, id)
		}
	}
	for _, id := range added {
		v, err := mergePatch(map[string]any{"id": id}, byID[id], at+"."+ByID+"."+id)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if out == nil {
		out = []any{}
	}
	return out, nil
}
