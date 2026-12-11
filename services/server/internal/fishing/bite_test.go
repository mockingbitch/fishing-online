package fishing

import (
	"github.com/ufj/server/internal/gamedata"
	"math"
	"reflect"
	"testing"
)

func TestPoseAt(t *testing.T) {
	script := BiteScript{Keys: []Keyframe{
		{T: 0},
		{T: 1, Dy: -0.2, Dx: 0.4, Tilt: 1},
		{T: 1, Dy: 0.1, Dx: 0.4, Tilt: 1}, // zero-length span: jump
		{T: 3, Dy: 0.1, Dx: -0.4, Tilt: 0},
	}}
	cases := []struct {
		t    float64
		want FloatPose
	}{
		{-5, FloatPose{}},
		{0, FloatPose{}},
		{0.5, FloatPose{Dy: -0.1, Dx: 0.2, Tilt: 0.5}},
		{1, FloatPose{Dy: -0.2, Dx: 0.4, Tilt: 1}},
		{2, FloatPose{Dy: 0.1, Dx: 0, Tilt: 0.5}},
		{3, FloatPose{Dy: 0.1, Dx: -0.4}},
		{99, FloatPose{Dy: 0.1, Dx: -0.4}},
		{math.Inf(1), FloatPose{Dy: 0.1, Dx: -0.4}},
		{math.NaN(), FloatPose{}},
		{math.Inf(-1), FloatPose{}},
	}
	for _, c := range cases {
		got := script.PoseAt(c.t)
		if math.Abs(got.Dy-c.want.Dy) > 1e-12 || math.Abs(got.Dx-c.want.Dx) > 1e-12 || math.Abs(got.Tilt-c.want.Tilt) > 1e-12 {
			t.Errorf("PoseAt(%v) = %+v, want %+v", c.t, got, c.want)
		}
	}
	if got := (&BiteScript{}).PoseAt(1); got != (FloatPose{}) {
		t.Errorf("empty script: %+v", got)
	}
}

func TestStrikeAt(t *testing.T) {
	script := BiteScript{WindowStart: 2, WindowEnd: 3}
	for _, c := range []struct {
		t    float64
		want StrikeResult
	}{
		{0, StrikeEarly}, {1.999, StrikeEarly}, {2, StrikeHooked}, {2.5, StrikeHooked}, {3, StrikeHooked}, {3.001, StrikeLate}, {100, StrikeLate},
	} {
		if got := script.StrikeAt(c.t); got != c.want {
			t.Errorf("StrikeAt(%v) = %v, want %v", c.t, got, c.want)
		}
	}
}

// Every real script: the window lies inside the script, after the lead-in,
// and the float is at rest at both ends.
func TestBiteScriptShape(t *testing.T) {
	data := loadData(t)
	for _, sp := range data.Species {
		for seed := uint32(1); seed <= 200; seed++ {
			s := MakeBiteScript(sp, data.Fishing.BiteLeadInS, data.Fishing.SettleS, NewRNG(seed))
			if !(s.WindowStart >= data.Fishing.BiteLeadInS) || !(s.WindowStart < s.WindowEnd) || !(s.WindowEnd < s.Duration) {
				t.Fatalf("%s seed %d: window %v..%v in a script of %v s", sp.ID, seed, s.WindowStart, s.WindowEnd, s.Duration)
			}
			if first := s.PoseAt(0); first != (FloatPose{}) {
				t.Fatalf("%s seed %d: float not at rest at the start: %+v", sp.ID, seed, first)
			}
			if last := s.PoseAt(s.Duration); last.Dy != 0 || last.Tilt != 0 {
				t.Fatalf("%s seed %d: float not upright at the end: %+v", sp.ID, seed, last)
			}
			// During the take the float is visibly away from rest.
			mid := s.PoseAt((s.WindowStart + s.WindowEnd) / 2)
			if math.Abs(mid.Dy)+math.Abs(mid.Dx) < 0.02 {
				t.Fatalf("%s seed %d: nothing to see in the middle of the window: %+v", sp.ID, seed, mid)
			}
		}
	}
}

// TestBiteShapeComesFromData: every shape number of a float signal is read
// from the species, so changing any one of them changes the script.
func TestBiteShapeComesFromData(t *testing.T) {
	data := loadData(t)
	fields := map[string][]struct {
		name   string
		change func(b *gamedata.Bite)
	}{
		"tilapia": {
			{"releasePopDelayS", func(b *gamedata.Bite) { b.ReleasePopDelayS *= 1.5 }},
			{"releasePopHeightM", func(b *gamedata.Bite) { b.ReleasePopHeightM += 0.01 }},
		},
		"common_carp": {
			{"touchS", func(b *gamedata.Bite) { b.TouchS *= 1.5 }},
			{"holdSideM", func(b *gamedata.Bite) { b.HoldSideM += 0.02 }},
			{"runDepthM", func(b *gamedata.Bite) { b.RunDepthM += 0.05 }},
			{"runTilt", func(b *gamedata.Bite) { b.RunTilt -= 0.2 }},
		},
		"grass_carp": {
			{"twitchS", func(b *gamedata.Bite) { b.TwitchS *= 1.5 }},
			{"twitchTilt", func(b *gamedata.Bite) { b.TwitchTilt += 0.1 }},
			{"sinkStartDepthM", func(b *gamedata.Bite) { b.SinkStartDepthM += 0.02 }},
			{"sinkStartTilt", func(b *gamedata.Bite) { b.SinkStartTilt += 0.1 }},
			{"endTilt", func(b *gamedata.Bite) { b.EndTilt += 0.1 }},
		},
		// Every number of the plunge (Phase 6): the snakehead is in
		// species.json, though in no zone of the real data.
		"snakehead": {
			{"plungeS", func(b *gamedata.Bite) { b.PlungeS *= 1.5 }},
			{"plungeDepthM", func(b *gamedata.Bite) { b.PlungeDepthM += 0.05 }},
			{"underS", func(b *gamedata.Bite) { b.UnderS[0] += 0.1; b.UnderS[1] += 0.1 }},
			{"underDriftM", func(b *gamedata.Bite) { b.UnderDriftM += 0.05 }},
			{"riseS", func(b *gamedata.Bite) { b.RiseS *= 1.5 }},
			{"runS", func(b *gamedata.Bite) { b.RunS *= 1.5 }},
			{"runDistM", func(b *gamedata.Bite) { b.RunDistM += 0.2 }},
			{"runDepthM", func(b *gamedata.Bite) { b.RunDepthM += 0.05 }},
			{"runTilt", func(b *gamedata.Bite) { b.RunTilt -= 0.2 }},
		},
	}
	checked := 0
	for id, list := range fields {
		sp := data.SpeciesByID(id)
		if sp == nil {
			t.Fatalf("species %s missing", id)
		}
		base := MakeBiteScript(sp, data.Fishing.BiteLeadInS, data.Fishing.SettleS, NewRNG(11))
		for _, f := range list {
			changed := *sp
			f.change(&changed.Bite)
			got := MakeBiteScript(&changed, data.Fishing.BiteLeadInS, data.Fishing.SettleS, NewRNG(11))
			if reflect.DeepEqual(got.Keys, base.Keys) {
				t.Errorf("%s: changing bite.%s does not change the float signal", id, f.name)
			}
			checked++
		}
	}
	if checked != 20 {
		t.Fatalf("checked %d shape numbers, want all 20", checked)
	}
	// touchS and twitchS also place the half-way keyframe: exactly half, for
	// a value other than the recorded one.
	carp := *data.SpeciesByID("common_carp")
	carp.Bite.TouchS = 0.6
	script := MakeBiteScript(&carp, 0, data.Fishing.SettleS, NewRNG(11))
	if got := script.Keys[2].T - script.Keys[1].T; got != 0.3 || script.Keys[3].T-script.Keys[1].T != 0.6 {
		t.Errorf("with touchS 0.6 the touch is deepest %v s in and ends %v s in, want 0.3 and 0.6", got, script.Keys[3].T-script.Keys[1].T)
	}
	grass := *data.SpeciesByID("grass_carp")
	grass.Bite.TwitchS = 0.5
	script = MakeBiteScript(&grass, 0, data.Fishing.SettleS, NewRNG(11))
	if got := script.Keys[2].T - script.Keys[1].T; got != 0.25 || script.Keys[3].T-script.Keys[1].T != 0.5 {
		t.Errorf("with twitchS 0.5 the twitch peaks %v s in and ends %v s in, want 0.25 and 0.5", got, script.Keys[3].T-script.Keys[1].T)
	}
}
