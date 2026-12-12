package gamedata

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The baits of a zone (rule 10 of docs/content/fish-ai/phase-3-fish-ai.md
// section 6, docs/content/equipment/species-baits.md section 4).

// addCorn adds a second bait as the bait-probe fixture adds it.
func addCorn(attraction map[string]any) func(r map[string]any) {
	return func(r map[string]any) {
		r["baits"] = append(r["baits"].([]any), map[string]any{"id": "corn", "nameVi": "Ngô hạt", "attraction": attraction})
	}
}

var cornAttraction = map[string]any{"tilapia": 0.4, "common_carp": 0.7, "grass_carp": 0.5, "snakehead": 0.1}

// lakeBaits sets the bait list of the lake in a decoded zones.json.
func lakeBaits(list ...any) func(r map[string]any) {
	if list == nil {
		list = []any{} // an empty list, not a JSON null
	}
	return func(r map[string]any) {
		for _, z := range r["zones"].([]any) {
			if zone := z.(map[string]any); zone["id"] == "freshwater_lake_01" {
				zone["baits"] = list
			}
		}
	}
}

func loadEdited(t *testing.T, gear, zones func(r map[string]any)) (*Data, error) {
	t.Helper()
	dir := t.TempDir()
	copyRealFishingFiles(t, dir)
	zonesJSON, gearJSON := readReal(t, "zones.json"), readReal(t, "gear.json")
	if zones != nil {
		zonesJSON = edit(t, "zones.json", zones)
	}
	if gear != nil {
		gearJSON = edit(t, "gear.json", gear)
	}
	if err := os.WriteFile(filepath.Join(dir, "zones.json"), []byte(zonesJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gear.json"), []byte(gearJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(dir)
}

func TestZoneBaitsReal(t *testing.T) {
	data, err := Load(realDataDir)
	if err != nil {
		t.Fatal(err)
	}
	// The real data has the default bait only, and no zone lists baits.
	if len(data.Gear.Baits) != 1 || data.Gear.Baits[0].ID != data.Gear.BaitID {
		t.Fatalf("gear baits %+v, want the default bait %q only", data.Gear.Baits, data.Gear.BaitID)
	}
	for id, zone := range data.Zones {
		if zone.Baits != nil {
			t.Errorf("zone %s lists baits %v; the real data must not (PLAN.md 16, bait probe)", id, zone.Baits)
		}
		if got := data.ZoneBaits(zone); !slices.Equal(got, []string{data.Gear.BaitID}) {
			t.Errorf("ZoneBaits(%s) = %v, want the default bait alone", id, got)
		}
	}
}

func TestZoneBaitsAccepted(t *testing.T) {
	data, err := loadEdited(t, addCorn(cornAttraction), lakeBaits("basic_bait", "corn"))
	if err != nil {
		t.Fatal(err)
	}
	lake := data.Zones["freshwater_lake_01"]
	if got := data.ZoneBaits(lake); !slices.Equal(got, []string{"basic_bait", "corn"}) {
		t.Fatalf("ZoneBaits = %v", got)
	}
	if ids := []string{data.Gear.Baits[0].ID, data.Gear.Baits[1].ID}; !slices.Equal(ids, []string{"basic_bait", "corn"}) {
		t.Fatalf("gear baits in file order: %v", ids)
	}
	if corn := data.Gear.BaitByID("corn"); corn == nil || corn.Attraction["common_carp"] != 0.7 || corn.Attraction["tilapia"] != 0.4 {
		t.Fatalf("corn = %+v", corn)
	}
	if data.Gear.BaitByID("leaf") != nil {
		t.Fatal("BaitByID found a bait that does not exist")
	}
	// The default bait stays the default bait.
	if data.Gear.BaitID != "basic_bait" || data.Gear.BaitAttraction["tilapia"] != 1 {
		t.Fatalf("default bait %q %v", data.Gear.BaitID, data.Gear.BaitAttraction)
	}
	// Attraction 0 and 1 are inside the range; a bait may ignore species
	// as long as it attracts one of the zone's.
	only := map[string]any{"tilapia": 0, "common_carp": 1, "grass_carp": 0, "snakehead": 0}
	if _, err := loadEdited(t, addCorn(only), lakeBaits("basic_bait", "corn")); err != nil {
		t.Fatalf("corn for carp only: %v", err)
	}
	// A bait in gear.json that no zone offers is fine.
	if _, err := loadEdited(t, addCorn(cornAttraction), nil); err != nil {
		t.Fatalf("corn offered nowhere: %v", err)
	}
}

func TestZoneBaitsRejected(t *testing.T) {
	cases := []struct {
		name        string
		gear, zones func(r map[string]any)
		want        string
	}{
		{"empty list", nil, lakeBaits(), "freshwater_lake_01.baits: must be a non-empty list"},
		{"null", nil, func(r map[string]any) {
			for _, z := range r["zones"].([]any) {
				z.(map[string]any)["baits"] = nil
			}
		}, "freshwater_lake_01.baits: must be a non-empty list"},
		{"not a list", nil, func(r map[string]any) {
			for _, z := range r["zones"].([]any) {
				z.(map[string]any)["baits"] = "corn"
			}
		}, "freshwater_lake_01.baits: must be a non-empty list"},
		{"duplicate", addCorn(cornAttraction), lakeBaits("basic_bait", "corn", "corn"), `duplicate entry "corn"`},
		{"not an id", nil, lakeBaits("basic_bait", "Corn!"), `invalid or duplicate entry "Corn!"`},
		{"unknown bait", nil, lakeBaits("basic_bait", "corn"), `zones.freshwater_lake_01.baits: unknown bait "corn"`},
		{"first is not the default", addCorn(cornAttraction), lakeBaits("corn", "basic_bait"), "the first bait must be gear.defaultLoadout.bait (basic_bait)"},
		{"default below 1", func(r map[string]any) {
			r["baits"].([]any)[0].(map[string]any)["attraction"].(map[string]any)["common_carp"] = 0.9
		}, nil, "the first bait basic_bait must have attraction 1 for common_carp"},
		{"attraction above 1", addCorn(map[string]any{"tilapia": 1.2, "common_carp": 1, "grass_carp": 1, "snakehead": 1}), lakeBaits("basic_bait", "corn"), "corn.attraction.tilapia: must be a number in [0, 1]"},
		{"attraction below 0", addCorn(map[string]any{"tilapia": -0.1, "common_carp": 1, "grass_carp": 1, "snakehead": 1}), lakeBaits("basic_bait", "corn"), "corn.attraction.tilapia: must be a number in [0, 1]"},
		{"missing a species of the zone", addCorn(map[string]any{"tilapia": 0.4, "common_carp": 0.7, "snakehead": 0.1}), nil, "gear.baits.corn.attraction.grass_carp: must be a number in [0, 1]"},
		{"attracts no species of the zone", addCorn(map[string]any{"tilapia": 0, "common_carp": 0, "grass_carp": 0, "snakehead": 1}), lakeBaits("basic_bait", "corn"), "zones.freshwater_lake_01.baits: corn attracts no species of the zone"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := loadEdited(t, c.gear, c.zones)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to mention %q", err, c.want)
			}
		})
	}
}
