package fishing

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
)

const (
	gameDataDir = "../../../../packages/game-data/data"
	vectorsPath = "../../../../packages/game-data/testdata/fight-vectors.json"
)

func loadData(t testing.TB) *gamedata.Data {
	t.Helper()
	// -data.fixture applies fixtures to the real data (gamedatatest.DataDir).
	data, err := gamedata.Load(gamedatatest.DataDir(t, gameDataDir))
	if err != nil {
		t.Fatalf("load game data: %v", err)
	}
	return data
}

func paramsFor(t testing.TB, data *gamedata.Data, speciesID string) FightParams {
	t.Helper()
	sp := data.SpeciesByID(speciesID)
	if sp == nil {
		t.Fatalf("species %q missing", speciesID)
	}
	return FightParams{Species: sp, Gear: data.Gear, Tuning: &data.Fishing.Fight}
}

type vecState struct {
	Step             int     `json:"step"`
	Phase            string  `json:"phase"`
	D                float64 `json:"d"`
	V                float64 `json:"v"`
	Phi              float64 `json:"phi"`
	LineOut          float64 `json:"lineOut"`
	Tension          float64 `json:"tension"`
	Stamina          float64 `json:"stamina"`
	DragN            float64 `json:"dragN"`
	Behavior         string  `json:"behavior"`
	BehaviorMult     float64 `json:"behaviorMult"`
	BehaviorDir      float64 `json:"behaviorDir"`
	BehaviorLateral  float64 `json:"behaviorLateral"`
	BehaviorTimeLeft float64 `json:"behaviorTimeLeft"`
	Exhausted        bool    `json:"exhausted"`
	Awake            bool    `json:"awake"`
	BoltCooldown     float64 `json:"boltCooldown"`
	SlackTimer       float64 `json:"slackTimer"`
	LineHealth       float64 `json:"lineHealth"`
	BreakN           float64 `json:"breakN"`
	BreakCause       *string `json:"breakCause"`
	Wearing          bool    `json:"wearing"`
	Slipping         bool    `json:"slipping"`
	SlipSpeed        float64 `json:"slipSpeed"`
	ReelSpeed        float64 `json:"reelSpeed"`
	Time             float64 `json:"time"`
}

type vecFight struct {
	SpeciesID string             `json:"speciesId"`
	RngSeed   uint32             `json:"rngSeed"`
	Policy    string             `json:"policy"`
	WeightKg  float64            `json:"weightKg"`
	DistanceM float64            `json:"distanceM"`
	Start     vecState           `json:"start"`
	Reel      string             `json:"reel"`
	Drag      map[string]float64 `json:"drag"`
	Steps     int                `json:"steps"`
	Samples   []vecState         `json:"samples"`
	Final     vecState           `json:"final"`
}

type vecBite struct {
	SpeciesID   string       `json:"speciesId"`
	RngSeed     uint32       `json:"rngSeed"`
	Keys        [][4]float64 `json:"keys"`
	WindowStart float64      `json:"windowStart"`
	WindowEnd   float64      `json:"windowEnd"`
	Duration    float64      `json:"duration"`
}

type vecFile struct {
	Dt          float64 `json:"dt"`
	SampleEvery int     `json:"sampleEvery"`
	RngStreams  []struct {
		Seed   uint32    `json:"seed"`
		Values []float64 `json:"values"`
	} `json:"rngStreams"`
	Fights []vecFight `json:"fights"`
	Bites  []vecBite  `json:"bites"`
}

func loadVectors(t testing.TB) *vecFile {
	t.Helper()
	raw, err := os.ReadFile(vectorsPath)
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var file vecFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("decode vectors: %v", err)
	}
	return &file
}

// vecCompare compares states with exact equality. JSON cannot carry the sign
// of zero (JSON.stringify(-0) is "0"), so a negative zero on our side against
// a recorded 0 is the one tolerated difference; it is counted and reported.
type vecCompare struct {
	t           *testing.T
	numbers     int
	states      int
	signedZeros int
	failures    int
}

func (c *vecCompare) num(where, field string, got, want float64) {
	c.numbers++
	if got != want { // NaN fails here too
		c.failures++
		if c.failures <= 20 {
			c.t.Errorf("%s: %s = %v (%#x), want %v (%#x)", where, field, got, math.Float64bits(got), want, math.Float64bits(want))
		}
		return
	}
	if got == 0 && math.Signbit(got) {
		c.signedZeros++
	}
}

func (c *vecCompare) same(where, field string, got, want any) {
	if got != want {
		c.failures++
		if c.failures <= 20 {
			c.t.Errorf("%s: %s = %v, want %v", where, field, got, want)
		}
	}
}

func (c *vecCompare) state(where string, got Fight, want vecState) {
	c.states++
	c.same(where, "phase", got.Phase.String(), want.Phase)
	c.num(where, "d", got.D, want.D)
	c.num(where, "v", got.V, want.V)
	c.num(where, "phi", got.Phi, want.Phi)
	c.num(where, "lineOut", got.LineOut, want.LineOut)
	c.num(where, "tension", got.Tension, want.Tension)
	c.num(where, "stamina", got.Stamina, want.Stamina)
	c.num(where, "dragN", got.DragN, want.DragN)
	c.same(where, "behavior", got.Behavior.Name, want.Behavior)
	c.num(where, "behaviorMult", got.Behavior.Mult, want.BehaviorMult)
	c.num(where, "behaviorDir", got.Behavior.Dir, want.BehaviorDir)
	c.num(where, "behaviorLateral", got.Behavior.Lateral, want.BehaviorLateral)
	c.num(where, "behaviorTimeLeft", got.Behavior.TimeLeft, want.BehaviorTimeLeft)
	c.same(where, "exhausted", got.Exhausted, want.Exhausted)
	c.same(where, "awake", got.Awake, want.Awake)
	c.num(where, "boltCooldown", got.BoltCooldown, want.BoltCooldown)
	c.num(where, "slackTimer", got.SlackTimer, want.SlackTimer)
	c.num(where, "lineHealth", got.LineHealth, want.LineHealth)
	c.num(where, "breakN", got.BreakN, want.BreakN)
	wantCause := ""
	if want.BreakCause != nil {
		wantCause = *want.BreakCause
	}
	c.same(where, "breakCause", got.BreakCause.String(), wantCause)
	c.same(where, "wearing", got.Wearing, want.Wearing)
	c.same(where, "slipping", got.Slipping, want.Slipping)
	c.num(where, "slipSpeed", got.SlipSpeed, want.SlipSpeed)
	c.num(where, "reelSpeed", got.ReelSpeed, want.ReelSpeed)
	c.num(where, "time", got.Time, want.Time)
}

func TestRNGMatchesReference(t *testing.T) {
	file := loadVectors(t)
	if len(file.RngStreams) == 0 {
		t.Fatal("no rng streams in the vectors")
	}
	values := 0
	for _, stream := range file.RngStreams {
		rng := NewRNG(stream.Seed)
		for i, want := range stream.Values {
			values++
			if got := rng.Float64(); got != want {
				t.Errorf("seed %d value %d = %v, want %v", stream.Seed, i, got, want)
			}
		}
	}
	t.Logf("rng: %d streams, %d values, all bit-exact", len(file.RngStreams), values)
}

// TestFightMatchesReference replays every recorded fight: the state right
// after NewFight, every sample and the final state must equal the reference
// exactly.
func TestFightMatchesReference(t *testing.T) {
	data := loadData(t)
	file := loadVectors(t)
	if want := 1 / float64(data.Fishing.StepHz); file.Dt != want {
		t.Fatalf("vectors use dt %v, game data gives %v", file.Dt, want)
	}
	if len(file.Fights) != 36 {
		t.Fatalf("expected 36 recorded fights, found %d", len(file.Fights))
	}
	cmp := &vecCompare{t: t}
	steps := 0
	ended := map[string]int{}
	for i, vf := range file.Fights {
		where := fmt.Sprintf("fight %d (%s seed %d %s)", i, vf.SpeciesID, vf.RngSeed, vf.Policy)
		p := paramsFor(t, data, vf.SpeciesID)
		rng := NewRNG(vf.RngSeed)
		s := NewFight(p, vf.WeightKg, vf.DistanceM, rng)
		if s.WeightKg != vf.WeightKg {
			t.Fatalf("%s: weight changed by NewFight", where)
		}
		cmp.state(where+" start", s, vf.Start)
		if len(vf.Reel) != vf.Steps {
			t.Fatalf("%s: %d reel inputs for %d steps", where, len(vf.Reel), vf.Steps)
		}
		sample := 0
		for step := 0; step < vf.Steps; step++ {
			if s.Phase != FightFighting {
				t.Fatalf("%s: ended at step %d, reference ran %d steps", where, step, vf.Steps)
			}
			in := FightInput{Reel: vf.Reel[step] == '1', DragDelta: vf.Drag[fmt.Sprint(step)]}
			s = StepFight(s, in, file.Dt, rng, p)
			steps++
			if (step+1)%file.SampleEvery == 0 {
				if sample >= len(vf.Samples) || vf.Samples[sample].Step != step+1 {
					t.Fatalf("%s: no sample recorded for step %d", where, step+1)
				}
				cmp.state(fmt.Sprintf("%s step %d", where, step+1), s, vf.Samples[sample])
				sample++
			}
		}
		if sample != len(vf.Samples) {
			t.Fatalf("%s: used %d of %d samples", where, sample, len(vf.Samples))
		}
		cmp.state(where+" final", s, vf.Final)
		ended[s.Phase.String()+"/"+s.BreakCause.String()]++
	}
	t.Logf("fights: %d cases, %d steps replayed, %d states and %d numbers compared exactly, %d mismatches; %d negative zeros on our side against a recorded 0 (the only tolerated difference); endings: %v",
		len(file.Fights), steps, cmp.states, cmp.numbers, cmp.failures, cmp.signedZeros, ended)
}

func TestBiteScriptsMatchReference(t *testing.T) {
	data := loadData(t)
	file := loadVectors(t)
	if len(file.Bites) != 24 {
		t.Fatalf("expected 24 recorded bites, found %d", len(file.Bites))
	}
	numbers, signedZeros := 0, 0
	check := func(where string, got, want float64) {
		numbers++
		if got != want {
			t.Errorf("%s = %v (%#x), want %v (%#x)", where, got, math.Float64bits(got), want, math.Float64bits(want))
		} else if got == 0 && math.Signbit(got) {
			signedZeros++
		}
	}
	for i, vb := range file.Bites {
		where := fmt.Sprintf("bite %d (%s seed %d)", i, vb.SpeciesID, vb.RngSeed)
		script := MakeBiteScript(data.SpeciesByID(vb.SpeciesID), data.Fishing.BiteLeadInS, data.Fishing.SettleS, NewRNG(vb.RngSeed))
		if len(script.Keys) != len(vb.Keys) {
			t.Errorf("%s: %d keys, want %d", where, len(script.Keys), len(vb.Keys))
			continue
		}
		for k, want := range vb.Keys {
			got := script.Keys[k]
			check(fmt.Sprintf("%s key %d t", where, k), got.T, want[0])
			check(fmt.Sprintf("%s key %d dy", where, k), got.Dy, want[1])
			check(fmt.Sprintf("%s key %d dx", where, k), got.Dx, want[2])
			check(fmt.Sprintf("%s key %d tilt", where, k), got.Tilt, want[3])
		}
		check(where+" windowStart", script.WindowStart, vb.WindowStart)
		check(where+" windowEnd", script.WindowEnd, vb.WindowEnd)
		check(where+" duration", script.Duration, vb.Duration)
	}
	t.Logf("bites: %d cases, %d numbers compared exactly; %d negative zeros on our side against a recorded 0", len(file.Bites), numbers, signedZeros)
}
