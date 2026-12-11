package gamedata

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

const realLockPath = "../../../../packages/game-data/progression.lock.json"

func realSpeciesIDs(t *testing.T) map[string]bool {
	t.Helper()
	species, err := ParseSpecies([]byte(readReal(t, "species.json")))
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, sp := range species {
		ids[sp.ID] = true
	}
	return ids
}

func TestLoadRealProgression(t *testing.T) {
	data, err := Load(realDataDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	p := data.Progression
	var classes []string
	for _, c := range p.WeightClasses {
		classes = append(classes, c.ID)
	}
	if strings.Join(classes, ",") != "normal,good,trophy" {
		t.Fatalf("classes = %v", classes)
	}
	trophy := p.WeightClasses[2]
	if trophy.FromFrac != 0.929 || !trophy.Highlight || trophy.NameEn != "Trophy" || trophy.NameVi != "Cúp" {
		t.Errorf("trophy = %+v", trophy)
	}
	if p.WeightClasses[1].Highlight {
		t.Error("good must not be highlighted")
	}
	// Seven of the three-species lake, three of the snakehead (Phase 6).
	if len(p.Stamps) != 10 {
		t.Fatalf("stamps = %d, want 10", len(p.Stamps))
	}
	byID := map[string]Stamp{}
	for _, s := range p.Stamps {
		byID[s.ID] = s
		if s.NameVi == "" || s.NameEn == "" {
			t.Errorf("stamp %s has no names", s.ID)
		}
	}
	if r := byID["first_tilapia"].When; r.Species != "tilapia" || r.MinCount != 1 || r.MinClass != "normal" || r.SpeciesAll != nil {
		t.Errorf("first_tilapia = %+v", r)
	}
	if r := byID["journal_complete"].When; strings.Join(r.SpeciesAll, ",") != "tilapia,common_carp,grass_carp" || r.Species != "" || r.MinClass != "normal" {
		t.Errorf("journal_complete = %+v", r)
	}
	if r := byID["trophy_grass_carp"].When; r.Species != "grass_carp" || r.MinClass != "trophy" || r.MinCount != 1 {
		t.Errorf("trophy_grass_carp = %+v", r)
	}
	if r := byID["journal_complete_snakehead"].When; strings.Join(r.SpeciesAll, ",") != "tilapia,common_carp,grass_carp,snakehead" || r.MinClass != "normal" {
		t.Errorf("journal_complete_snakehead = %+v", r)
	}
	if r := byID["trophy_snakehead"].When; r.Species != "snakehead" || r.MinClass != "trophy" {
		t.Errorf("trophy_snakehead = %+v", r)
	}
}

func TestParseProgressionRejects(t *testing.T) {
	ids := realSpeciesIDs(t)
	classes := func(r map[string]any) []any { return r["weightClasses"].([]any) }
	class := func(r map[string]any, i int) map[string]any { return classes(r)[i].(map[string]any) }
	stamp := func(r map[string]any, id string) map[string]any {
		for _, s := range r["stamps"].([]any) {
			if m := s.(map[string]any); m["id"] == id {
				return m
			}
		}
		panic(id)
	}
	when := func(r map[string]any, id string) map[string]any { return stamp(r, id)["when"].(map[string]any) }
	cases := []struct {
		name    string
		change  func(r map[string]any)
		wantErr string
	}{
		{"unknown top-level key", func(r map[string]any) { r["levels"] = []any{} }, `unknown key "levels"`},
		{"bad balance status", func(r map[string]any) { r["balanceStatus"] = "vibes" }, "balanceStatus"},
		{"one class", func(r map[string]any) { r["weightClasses"] = classes(r)[:1] }, "needs at least 2"},
		{"first class above 0", func(r map[string]any) { class(r, 0)["fromFrac"] = 0.1 }, "start at 0"},
		{"not increasing", func(r map[string]any) { class(r, 2)["fromFrac"] = 0.73 }, "above the previous"},
		{"fromFrac of 1", func(r map[string]any) { class(r, 2)["fromFrac"] = 1.0 }, "[0, 1)"},
		{"duplicate class", func(r map[string]any) { class(r, 1)["id"] = "normal" }, "duplicate id"},
		{"missing nameEn", func(r map[string]any) { delete(class(r, 1), "nameEn") }, "nameEn"},
		{"highlight string", func(r map[string]any) { class(r, 2)["highlight"] = "yes" }, "highlight"},
		{"unknown class key", func(r map[string]any) { class(r, 2)["sound"] = "ding" }, `unknown key "sound"`},
		{"duplicate stamp", func(r map[string]any) { stamp(r, "first_grass_carp")["id"] = "first_tilapia" }, "duplicate id"},
		{"unknown species", func(r map[string]any) { when(r, "first_tilapia")["species"] = "pike" }, "unknown species pike"},
		{"both species keys", func(r map[string]any) { when(r, "first_tilapia")["speciesAll"] = []any{"tilapia"} }, "exactly one of species, speciesAll"},
		{"no species key", func(r map[string]any) { delete(when(r, "first_tilapia"), "species") }, "exactly one of species, speciesAll"},
		{"allSpecies flag", func(r map[string]any) { stamp(r, "journal_complete")["when"] = map[string]any{"allSpecies": true} }, `unknown key "allSpecies"`},
		{"empty speciesAll", func(r map[string]any) { when(r, "journal_complete")["speciesAll"] = []any{} }, "non-empty list"},
		{"speciesAll duplicate", func(r map[string]any) {
			when(r, "journal_complete")["speciesAll"] = []any{"tilapia", "tilapia"}
		}, "has duplicates"},
		{"minCount zero", func(r map[string]any) { when(r, "first_tilapia")["minCount"] = 0.0 }, "minCount"},
		{"minCount fraction", func(r map[string]any) { when(r, "first_tilapia")["minCount"] = 1.5 }, "minCount"},
		{"unknown minClass", func(r map[string]any) { when(r, "trophy_tilapia")["minClass"] = "monster" }, "unknown weight class monster"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseProgression([]byte(edit(t, "progression.json", c.change)), ids)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}
}

func TestLoadRejectsSingleGramRange(t *testing.T) {
	dir := t.TempDir()
	copyRealFishingFiles(t, dir)
	copyReal(t, dir, "zones.json", readReal(t, "zones.json"))
	copyReal(t, dir, "species.json", edit(t, "species.json", func(r map[string]any) {
		r["species"].([]any)[0].(map[string]any)["weightKg"] = []any{0.5, 0.5}
	}))
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "more than one gram") {
		t.Fatalf("err = %v", err)
	}
}

func TestClassOfBoundaries(t *testing.T) {
	data, err := Load(realDataDir)
	if err != nil {
		t.Fatal(err)
	}
	p := data.Progression
	tilapia := data.SpeciesByID("tilapia") // 0.3-0.9 kg: 300-900 g
	for _, c := range []struct {
		g    uint32
		want string
	}{{0, "normal"}, {300, "normal"}, {737, "normal"}, {738, "good"}, {857, "good"}, {858, "trophy"}, {900, "trophy"}, {5000, "trophy"}} {
		if got := p.ClassOf(tilapia, c.g); got != c.want {
			t.Errorf("ClassOf(tilapia, %d) = %q, want %q", c.g, got, c.want)
		}
	}
	for _, c := range []struct {
		class string
		want  uint32
	}{{"normal", 300}, {"good", 738}, {"trophy", 858}} {
		if got, ok := p.ClassFloorG(tilapia, c.class); !ok || got != c.want {
			t.Errorf("ClassFloorG(tilapia, %s) = %d, %v; want %d", c.class, got, ok, c.want)
		}
	}
	if _, ok := p.ClassFloorG(tilapia, "monster"); ok {
		t.Error("unknown class must not have a floor")
	}
	// The floor is exact for every species and class.
	for _, sp := range data.Species {
		for i, c := range p.WeightClasses {
			floor, ok := p.ClassFloorG(sp, c.ID)
			if !ok {
				t.Fatalf("%s %s: no floor", sp.ID, c.ID)
			}
			if p.ClassIndex(p.ClassOf(sp, floor)) < i {
				t.Errorf("%s %s: floor %d does not reach the class", sp.ID, c.ID, floor)
			}
			if minG, _ := SpeciesRangeG(sp); floor > minG && p.ClassIndex(p.ClassOf(sp, floor-1)) >= i {
				t.Errorf("%s %s: floor %d is not the smallest", sp.ID, c.ID, floor)
			}
		}
	}
}

// TestClassFloorsMatchLock: the server must never demand more grams for a
// class than progression.lock.json records, or a player could lose a class
// or a stamp the build-time lock check promised to keep.
func TestClassFloorsMatchLock(t *testing.T) {
	data, err := Load(realDataDir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(realLockPath)
	if err != nil {
		t.Fatal(err)
	}
	var lock struct {
		ClassOrder []string                     `json:"classOrder"`
		FloorsG    map[string]map[string]uint32 `json:"floorsG"`
	}
	if err := json.Unmarshal(raw, &lock); err != nil {
		t.Fatal(err)
	}
	if len(lock.FloorsG) == 0 {
		t.Fatal("lock has no floors")
	}
	for spID, floors := range lock.FloorsG {
		sp := data.SpeciesByID(spID)
		if sp == nil {
			t.Errorf("lock species %s is not in species.json", spID)
			continue
		}
		for classID, locked := range floors {
			// The lowest class's floor is minG and every fish reaches that
			// class; the JS lock check skips it as well.
			if data.Progression.ClassIndex(classID) == 0 {
				continue
			}
			got, ok := data.Progression.ClassFloorG(sp, classID)
			if !ok {
				t.Errorf("%s %s: class in the lock is unknown to the server", spID, classID)
				continue
			}
			if got > locked {
				t.Errorf("%s %s: server floor %d g is above the locked %d g", spID, classID, got, locked)
			}
			if got != locked {
				t.Logf("%s %s: server floor %d g, lock %d g (looser than the lock; run check.mjs --update-lock)", spID, classID, got, locked)
			}
		}
	}
}

// TestClassShares computes, exactly, the share of hooked fish in each class.
// The fish pond draws weightKg uniformly over the species range (fish.Pond)
// and a landed fish is rounded to grams with uint32(math.Round(kg*1000))
// (fishing.Angler.stepFight). So gram g has the probability of the part of
// [g-0.5, g+0.5) that lies in [kg0*1000, kg1*1000], over the length of that
// range. Every gram of the range is walked; nothing is sampled.
//
// The design's shares are cumulative: "good or better" (frac >= 0.73) is
// 27 % ± 1 and "trophy" (frac >= 0.929) is 7 % ± 0.5. "Good" alone is
// therefore about 20 %.
func TestClassShares(t *testing.T) {
	data, err := Load(realDataDir)
	if err != nil {
		t.Fatal(err)
	}
	p := data.Progression
	good, trophy := p.ClassIndex("good"), p.ClassIndex("trophy")
	if good < 0 || trophy < 0 {
		t.Fatal("classes good and trophy are required")
	}
	for _, sp := range data.Species {
		lo, hi := sp.WeightKg[0]*1000, sp.WeightKg[1]*1000
		minG, maxG := SpeciesRangeG(sp)
		var goodOrBetter, trophyUp float64
		for g := minG; g <= maxG; g++ {
			part := min(hi, float64(g)+0.5) - max(lo, float64(g)-0.5)
			if part <= 0 {
				continue
			}
			rank := p.ClassIndex(p.ClassOf(sp, g))
			if rank >= good {
				goodOrBetter += part
			}
			if rank >= trophy {
				trophyUp += part
			}
		}
		goodOrBetter *= 100 / (hi - lo)
		trophyUp *= 100 / (hi - lo)
		t.Logf("%s: good or better %.2f %%, trophy %.2f %% (%d-%d g)", sp.ID, goodOrBetter, trophyUp, minG, maxG)
		if math.Abs(goodOrBetter-27) > 1 {
			t.Errorf("%s: good-or-better share %.2f %%, want 27 ± 1", sp.ID, goodOrBetter)
		}
		if math.Abs(trophyUp-7) > 0.5 {
			t.Errorf("%s: trophy share %.2f %%, want 7 ± 0.5", sp.ID, trophyUp)
		}
	}
}
