package progress

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/uuid"
)

const realDataDir = "../../../../packages/game-data/data"

func realRules(t *testing.T) *Rules {
	t.Helper()
	d, err := gamedata.Load(realDataDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	r, err := NewRules(d)
	if err != nil {
		t.Fatalf("NewRules: %v", err)
	}
	return r
}

var t0 = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)

// at returns t0 plus n minutes.
func at(n int) time.Time { return t0.Add(time.Duration(n) * time.Minute) }

func id(n byte) uuid.UUID { return uuid.UUID{15: n} }

func catch(n byte, species string, g uint32, minute int) Catch {
	return Catch{CatchID: id(n), SpeciesID: species, WeightG: g, CaughtAt: at(minute)}
}

func TestClassIDAndHighlight(t *testing.T) {
	r := realRules(t)
	cases := []struct {
		species string
		g       uint32
		want    string
	}{
		{"tilapia", 300, "normal"},
		{"tilapia", 737, "normal"},
		{"tilapia", 738, "good"},
		{"tilapia", 858, "trophy"},
		{"tilapia", 1, "normal"},     // below the range: clamped
		{"tilapia", 99999, "trophy"}, // above the range: clamped
		{"common_carp", 4054, "normal"},
		{"common_carp", 4055, "good"},
		{"common_carp", 4752, "trophy"},
		{"grass_carp", 5919, "normal"},
		{"grass_carp", 5920, "good"},
		{"grass_carp", 6715, "good"},
		{"grass_carp", 6716, "trophy"},
		{"pike", 1000, ""},
	}
	for _, c := range cases {
		if got := r.ClassID(c.species, c.g); got != c.want {
			t.Errorf("ClassID(%s, %d) = %q, want %q", c.species, c.g, got, c.want)
		}
	}
	for class, want := range map[string]bool{"normal": false, "good": false, "trophy": true, "monster": false, "": false} {
		if got := r.Highlight(class); got != want {
			t.Errorf("Highlight(%q) = %v, want %v", class, got, want)
		}
	}
}

func TestNewRulesRejects(t *testing.T) {
	sp := &gamedata.Species{ID: "tilapia", WeightKg: [2]float64{0.3, 0.9}}
	classes := []gamedata.WeightClass{{ID: "normal"}, {ID: "trophy", FromFrac: 0.9}}
	cases := []struct {
		name string
		d    *gamedata.Data
		want string
	}{
		{"nil data", nil, "no progression"},
		{"no progression", &gamedata.Data{Species: []*gamedata.Species{sp}}, "no progression"},
		{"no classes", &gamedata.Data{Species: []*gamedata.Species{sp}, Progression: &gamedata.Progression{}}, "no weight classes"},
		{"unknown species", &gamedata.Data{Species: []*gamedata.Species{sp}, Progression: &gamedata.Progression{WeightClasses: classes,
			Stamps: []gamedata.Stamp{{ID: "s", When: gamedata.StampRule{Species: "pike", MinCount: 1, MinClass: "normal"}}}}}, `unknown species "pike"`},
		{"unknown class", &gamedata.Data{Species: []*gamedata.Species{sp}, Progression: &gamedata.Progression{WeightClasses: classes,
			Stamps: []gamedata.Stamp{{ID: "s", When: gamedata.StampRule{Species: "tilapia", MinCount: 1, MinClass: "good"}}}}}, `unknown weight class "good"`},
		{"zero count", &gamedata.Data{Species: []*gamedata.Species{sp}, Progression: &gamedata.Progression{WeightClasses: classes,
			Stamps: []gamedata.Stamp{{ID: "s", When: gamedata.StampRule{Species: "tilapia", MinClass: "normal"}}}}}, "minCount 0"},
		{"both species keys", &gamedata.Data{Species: []*gamedata.Species{sp}, Progression: &gamedata.Progression{WeightClasses: classes,
			Stamps: []gamedata.Stamp{{ID: "s", When: gamedata.StampRule{Species: "tilapia", SpeciesAll: []string{"tilapia"}, MinCount: 1, MinClass: "normal"}}}}}, "exactly one"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := NewRules(c.d); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to mention %q", err, c.want)
			}
		})
	}
}

// TestAddSequence walks one player's catches and checks each Change.
func TestAddSequence(t *testing.T) {
	r := realRules(t)
	j := NewJournal(r)
	steps := []struct {
		name string
		c    Catch
		want Change
	}{
		{"first tilapia: stamp, not a personal best", catch(1, "tilapia", 500, 0), Change{NewStamps: []string{"first_tilapia"}}},
		{"lighter tilapia: nothing", catch(2, "tilapia", 400, 1), Change{}},
		{"equal to the best: nothing", catch(3, "tilapia", 500, 2), Change{}},
		{"one gram heavier: personal best", catch(4, "tilapia", 501, 3), Change{PersonalBest: true, PreviousBestG: 500}},
		{"same catch again: nothing", catch(4, "tilapia", 501, 3), Change{}},
		{"same id, other data: still a duplicate", catch(4, "tilapia", 900, 3), Change{}},
		{"first carp: stamp only", catch(5, "common_carp", 4800, 4), Change{NewStamps: []string{"first_common_carp", "trophy_common_carp"}}},
		{"trophy tilapia: best and stamp", catch(6, "tilapia", 858, 5), Change{PersonalBest: true, PreviousBestG: 501, NewStamps: []string{"trophy_tilapia"}}},
		{"second trophy tilapia, heavier: best only", catch(7, "tilapia", 880, 6), Change{PersonalBest: true, PreviousBestG: 858}},
		{"first grass carp completes the journal", catch(8, "grass_carp", 3200, 7), Change{NewStamps: []string{"first_grass_carp", "journal_complete"}}},
		{"good grass carp is not a trophy", catch(9, "grass_carp", 6715, 8), Change{PersonalBest: true, PreviousBestG: 3200}},
		{"trophy grass carp", catch(10, "grass_carp", 6716, 9), Change{PersonalBest: true, PreviousBestG: 6715, NewStamps: []string{"trophy_grass_carp"}}},
		{"unknown species ignored", catch(11, "pike", 2000, 10), Change{}},
	}
	for _, s := range steps {
		got := j.Add(s.c)
		if !reflect.DeepEqual(got, s.want) {
			t.Errorf("%s: got %+v, want %+v", s.name, got, s.want)
		}
		if got.Empty() != s.want.Empty() {
			t.Errorf("%s: Empty() = %v", s.name, got.Empty())
		}
	}

	v := j.View()
	want := View{
		Species: []SpeciesView{
			{ID: "tilapia", Count: 6, BestG: 880, BestClass: "trophy", BestAt: at(6), FirstAt: at(0), ClassesSeen: []string{"normal", "trophy"}},
			{ID: "common_carp", Count: 1, BestG: 4800, BestClass: "trophy", BestAt: at(4), FirstAt: at(4), ClassesSeen: []string{"trophy"}},
			{ID: "grass_carp", Count: 3, BestG: 6716, BestClass: "trophy", BestAt: at(9), FirstAt: at(7), ClassesSeen: []string{"normal", "good", "trophy"}},
		},
		Stamps: []StampView{
			{"first_tilapia", at(0)},
			{"first_common_carp", at(4)},
			{"trophy_common_carp", at(4)},
			{"trophy_tilapia", at(5)},
			{"first_grass_carp", at(7)},
			{"journal_complete", at(7)},
			{"trophy_grass_carp", at(9)},
		},
		Stats: Stats{TotalCatches: 10, TotalG: 500 + 400 + 500 + 501 + 4800 + 858 + 880 + 3200 + 6715 + 6716},
	}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("View:\n got %+v\nwant %+v", v, want)
	}
}

func TestNilCatchIDIsNeverDeduplicated(t *testing.T) {
	j := NewJournal(realRules(t))
	c := Catch{SpeciesID: "tilapia", WeightG: 500, CaughtAt: t0}
	if ch := j.Add(c); !reflect.DeepEqual(ch.NewStamps, []string{"first_tilapia"}) {
		t.Fatalf("first: %+v", ch)
	}
	j.Add(c)
	c.WeightG = 600
	if ch := j.Add(c); !ch.PersonalBest || ch.PreviousBestG != 500 {
		t.Fatalf("third: %+v", ch)
	}
	if v := j.View(); v.Stats.TotalCatches != 3 || v.Species[0].Count != 3 {
		t.Fatalf("view: %+v", v)
	}
}

func TestEmptyJournalView(t *testing.T) {
	v := NewJournal(realRules(t)).View()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); got != `{"species":[],"stamps":[],"stats":{"totalCatches":0,"totalG":0}}` {
		t.Fatalf("JSON = %s", got)
	}
}

func TestViewJSONShape(t *testing.T) {
	j := NewJournal(realRules(t))
	// A time in another zone is reported in UTC.
	j.Add(Catch{CatchID: id(1), SpeciesID: "common_carp", WeightG: 4810, CaughtAt: t0.In(time.FixedZone("ICT", 7*3600))})
	raw, err := json.Marshal(j.View())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"species":[{"id":"common_carp","count":1,"bestG":4810,"bestClass":"trophy","bestAt":"2026-12-03T10:00:00Z","firstAt":"2026-12-03T10:00:00Z","classesSeen":["trophy"]}],` +
		`"stamps":[{"id":"first_common_carp","at":"2026-12-03T10:00:00Z"},{"id":"trophy_common_carp","at":"2026-12-03T10:00:00Z"}],` +
		`"stats":{"totalCatches":1,"totalG":4810}}`
	if got := string(raw); got != want {
		t.Fatalf("JSON\n got %s\nwant %s", got, want)
	}
}

// TestStampRules exercises minCount, minClass and speciesAll on synthetic
// data, including the time a stamp records.
func TestStampRules(t *testing.T) {
	a := &gamedata.Species{ID: "a", WeightKg: [2]float64{1, 2}} // 1000-2000 g
	b := &gamedata.Species{ID: "b", WeightKg: [2]float64{1, 2}}
	prog := &gamedata.Progression{
		WeightClasses: []gamedata.WeightClass{{ID: "small"}, {ID: "mid", FromFrac: 0.5}, {ID: "big", FromFrac: 0.9, Highlight: true}},
		Stamps: []gamedata.Stamp{
			{ID: "three_a", When: gamedata.StampRule{Species: "a", MinCount: 3, MinClass: "small"}},
			{ID: "two_mid_a", When: gamedata.StampRule{Species: "a", MinCount: 2, MinClass: "mid"}},
			{ID: "big_both", When: gamedata.StampRule{SpeciesAll: []string{"a", "b"}, MinCount: 1, MinClass: "big"}},
			{ID: "two_each", When: gamedata.StampRule{SpeciesAll: []string{"a", "b"}, MinCount: 2, MinClass: "small"}},
		},
	}
	r, err := NewRules(&gamedata.Data{Species: []*gamedata.Species{a, b}, Progression: prog})
	if err != nil {
		t.Fatal(err)
	}
	j := NewJournal(r)
	steps := []struct {
		c    Catch
		want []string
	}{
		{catch(1, "a", 1000, 0), nil},
		{catch(2, "a", 1600, 1), nil},                                          // one mid
		{catch(3, "b", 1950, 2), nil},                                          // big b, but a has no big yet
		{catch(4, "a", 1950, 3), []string{"three_a", "two_mid_a", "big_both"}}, // big counts as mid or better
		{catch(5, "a", 1000, 4), nil},
		{catch(6, "b", 1000, 5), []string{"two_each"}},
	}
	for i, s := range steps {
		if got := j.Add(s.c).NewStamps; !reflect.DeepEqual(got, s.want) {
			t.Errorf("step %d: stamps %v, want %v", i, got, s.want)
		}
	}
	got := j.View().Stamps
	want := []StampView{{"three_a", at(3)}, {"two_mid_a", at(3)}, {"big_both", at(3)}, {"two_each", at(5)}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("stamps %+v, want %+v", got, want)
	}
}

// TestReplayMatchesLive: adding history and then a backlog with overlapping
// ids gives the same journal as adding each fish once.
func TestReplayMatchesLive(t *testing.T) {
	r := realRules(t)
	all := []Catch{
		catch(1, "tilapia", 500, 0),
		catch(2, "common_carp", 2000, 1),
		catch(3, "tilapia", 870, 2),
		catch(4, "grass_carp", 6800, 3),
	}
	live := NewJournal(r)
	for _, c := range all {
		live.Add(c)
	}
	replay := NewJournal(r)
	for _, c := range all[:3] {
		replay.Add(c)
	}
	for _, c := range all[2:] { // catch 3 is in both
		replay.Add(c)
	}
	if !reflect.DeepEqual(live.View(), replay.View()) {
		t.Fatalf("live %+v\nreplay %+v", live.View(), replay.View())
	}
}
