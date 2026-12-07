package fishing

import (
	"math"
	"reflect"
	"testing"

	"github.com/ufj/server/internal/gamedata"
)

// steady returns a behaviour that lasts for the whole test, so a scenario is
// not disturbed by a random change of mind.
func steady(mult float64) FishBehavior {
	return FishBehavior{Name: "TEST", Mult: mult, Dir: 1, TimeLeft: 1e9}
}

// fightAt builds a fight state by hand: fish at d metres with lineOut metres
// of line out, doing the given behaviour.
func fightAt(p FightParams, weightKg, d, lineOut float64, b FishBehavior) Fight {
	return Fight{
		Phase:      FightFighting,
		WeightKg:   weightKg,
		D:          d,
		LineOut:    lineOut,
		Tension:    tensionOf(d, lineOut, p.Gear),
		Stamina:    1,
		DragN:      p.Gear.InitialDragN,
		Behavior:   b,
		Awake:      true,
		LineHealth: 1,
		BreakN:     p.Gear.BreakingStrengthN,
	}
}

func run(s Fight, in FightInput, steps int, dt float64, rng *RNG, p FightParams, each func(Fight)) Fight {
	for i := 0; i < steps && s.Phase == FightFighting; i++ {
		s = StepFight(s, in, dt, rng, p)
		if each != nil {
			each(s)
		}
	}
	return s
}

func TestFightScenarios(t *testing.T) {
	data := loadData(t)
	dt := 1 / float64(data.Fishing.StepHz)
	gear := data.Gear
	tuning := &data.Fishing.Fight
	second := data.Fishing.StepHz

	t.Run("slack line: no tension and the fish is not pulled", func(t *testing.T) {
		p := paramsFor(t, data, "common_carp")
		s := fightAt(p, 3, 10, 12, steady(0)) // two metres of slack, fish at rest
		rng := NewRNG(1)
		before := *rng
		s = run(s, FightInput{}, second/2, dt, rng, p, func(s Fight) {
			if s.Tension != 0 || s.SlipSpeed != 0 || s.Slipping || s.Wearing {
				t.Fatalf("slack line has tension %v, slip %v", s.Tension, s.SlipSpeed)
			}
			if s.V != 0 || s.D != 10 {
				t.Fatalf("resting fish on a slack line moved: v %v, d %v", s.V, s.D)
			}
		})
		if s.LineOut != 12 {
			t.Errorf("line out changed to %v with no reel and no slip", s.LineOut)
		}
		if s.SlackTimer != 0 {
			t.Errorf("slack timer ran during the hook-set grace: %v", s.SlackTimer)
		}
		if *rng != before {
			t.Error("a steady behaviour drew random numbers")
		}
	})

	t.Run("slack line: stamina recovers, then the hook falls out", func(t *testing.T) {
		p := paramsFor(t, data, "common_carp")
		s := fightAt(p, 3, 10, 12, steady(0))
		s.Stamina = 0.5
		s = run(s, FightInput{}, second, dt, NewRNG(1), p, nil)
		if !(s.Stamina > 0.5) {
			t.Errorf("stamina did not recover on a slack line: %v", s.Stamina)
		}
		limit := int((tuning.HookGraceS + p.Species.HookHoldS + 1) * float64(second))
		s = run(s, FightInput{}, limit, dt, NewRNG(1), p, nil)
		if s.Phase != FightHookLost {
			t.Fatalf("phase %v after %v s of slack, want HOOK_LOST", s.Phase, s.Time)
		}
		if want := tuning.HookGraceS + p.Species.HookHoldS; s.Time < want || s.Time > want+0.1 {
			t.Errorf("hook lost at %v s, want just after grace + hold = %v s", s.Time, want)
		}
	})

	t.Run("tight line below the drag: no line leaves the reel", func(t *testing.T) {
		p := paramsFor(t, data, "tilapia")
		// The strongest tilapia cannot reach the drag setting.
		maxForce := p.Species.ForcePerKgN * p.Species.WeightKg[1]
		if maxForce >= gear.InitialDragN {
			t.Skipf("data changed: tilapia force %v reaches the drag %v", maxForce, gear.InitialDragN)
		}
		s := fightAt(p, p.Species.WeightKg[1], 10, 9.95, steady(1))
		start := s.LineOut
		tight := 0
		s = run(s, FightInput{}, 3*second, dt, NewRNG(1), p, func(s Fight) {
			if s.SlipSpeed != 0 || s.Slipping || s.LineOut != start {
				t.Fatalf("line slipped below the drag: tension %v, drag %v, lineOut %v", s.Tension, s.DragN, s.LineOut)
			}
			if s.Tension > 0 {
				tight++
			}
			if s.Tension >= s.DragN*gear.DragStiction {
				t.Fatalf("tension %v reached the slip threshold", s.Tension)
			}
		})
		if tight < 2*second {
			t.Errorf("line was tight for only %d steps; the scenario did not test a tight line", tight)
		}
	})

	t.Run("stiction: slip starts above the setting, continues down to it", func(t *testing.T) {
		p := paramsFor(t, data, "grass_carp")
		k := stiffness(10, gear)
		// Between drag and drag*stiction: a still reel holds.
		mid := gear.InitialDragN * (1 + gear.DragStiction) / 2
		s := fightAt(p, 5, 10+mid/k, 10, steady(0))
		s.V = 0
		held := StepFight(s, FightInput{}, dt, NewRNG(1), p)
		if held.Slipping || held.LineOut != 10 {
			t.Errorf("a still reel slipped at tension %v, threshold %v", held.Tension, gear.InitialDragN*gear.DragStiction)
		}
		// The same tension on a reel that is already slipping keeps slipping.
		s.Slipping = true
		moving := StepFight(s, FightInput{}, dt, NewRNG(1), p)
		if !moving.Slipping || !(moving.LineOut > 10) {
			t.Errorf("a slipping reel stopped at tension %v above the setting %v", moving.Tension, gear.InitialDragN)
		}
	})

	t.Run("fish pulls past the drag: line slips and tension settles near the setting", func(t *testing.T) {
		p := paramsFor(t, data, "grass_carp")
		s := fightAt(p, 7, 15, 14.9, steady(1.3))
		s = run(s, FightInput{}, 2*second, dt, NewRNG(1), p, nil)
		if s.Phase != FightFighting || !s.Slipping || !(s.LineOut > 15) {
			t.Fatalf("after 2 s: phase %v slipping %v lineOut %v", s.Phase, s.Slipping, s.LineOut)
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		s = run(s, FightInput{}, second, dt, NewRNG(1), p, func(s Fight) {
			lo, hi = min(lo, s.Tension), max(hi, s.Tension)
			if !(s.SlipSpeed > 0) {
				t.Fatalf("slip stopped while the fish still runs")
			}
		})
		// The drag is a viscous clutch: tension sits above the setting by
		// slip speed / gain, far below what the fish could pull on a locked
		// reel, and below the breaking strength.
		locked := p.Species.ForcePerKgN * 7 * 1.3
		if !(lo > s.DragN) || !(hi < gear.BreakingStrengthN) || !(hi < locked/2) {
			t.Errorf("tension range [%v, %v]; drag %v, break %v, fish force %v", lo, hi, s.DragN, gear.BreakingStrengthN, locked)
		}
		if hi-lo > 1 {
			t.Errorf("tension still moving by %v N over a second; it should have settled", hi-lo)
		}
		t.Logf("settled tension %.2f..%.2f N at drag %v N (fish force %.0f N)", lo, hi, s.DragN, locked)
	})

	t.Run("line break causes", func(t *testing.T) {
		p := paramsFor(t, data, "grass_carp")
		cases := []struct {
			name  string
			setup func(s *Fight)
			in    FightInput
			want  BreakCause
		}{
			{"overload: drag tighter than the line", func(s *Fight) { s.DragN = gear.MaxDragN }, FightInput{}, BreakOverload},
			{"worn: a weakened line breaks below its rating", func(s *Fight) { s.LineHealth = 0; s.DragN = 30 }, FightInput{}, BreakWorn},
			{"worn: reeling against the run wears a new line out", func(s *Fight) { s.DragN = 30 }, FightInput{Reel: true}, BreakWorn},
			{"spool: the fish takes all the line", func(s *Fight) { s.D = gear.SpoolCapacityM + 0.1; s.LineOut = gear.SpoolCapacityM - 0.2 }, FightInput{}, BreakSpool},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				s := fightAt(p, 7, 15, 14.9, steady(1.3))
				c.setup(&s)
				if c.want == BreakOverload && gear.MaxDragN <= gear.BreakingStrengthN {
					t.Skip("data changed: max drag no longer exceeds the line")
				}
				sawWear := false
				s = run(s, c.in, 30*second, dt, NewRNG(1), p, func(s Fight) {
					sawWear = sawWear || s.Wearing
					if s.LineOut > gear.SpoolCapacityM {
						t.Fatalf("line out %v beyond the spool", s.LineOut)
					}
				})
				if s.Phase != FightLineBreak || s.BreakCause != c.want {
					t.Fatalf("ended %v cause %q after %v s, want LINE_BREAK %q", s.Phase, s.BreakCause, s.Time, c.want)
				}
				if !(s.Tension > s.BreakN) {
					t.Errorf("broke at tension %v with breakN %v", s.Tension, s.BreakN)
				}
				switch c.want {
				case BreakOverload:
					if !(s.Tension > gear.BreakingStrengthN) || s.LineHealth != 1 {
						t.Errorf("overload at tension %v, health %v", s.Tension, s.LineHealth)
					}
				case BreakWorn:
					if s.Tension > gear.BreakingStrengthN || !(s.LineHealth < 1) {
						t.Errorf("worn break at tension %v, health %v", s.Tension, s.LineHealth)
					}
					if c.in.Reel && !sawWear {
						t.Error("line broke worn without ever wearing")
					}
				case BreakSpool:
					if s.LineOut != gear.SpoolCapacityM {
						t.Errorf("spool break with %v of %v m out", s.LineOut, gear.SpoolCapacityM)
					}
				}
				if s.Wearing || s.SlipSpeed != 0 || s.ReelSpeed != 0 {
					t.Error("a finished fight still reports wear, slip or reel speed")
				}
			})
		}
	})

	t.Run("no wear without reeling, and none when the fish is not running", func(t *testing.T) {
		p := paramsFor(t, data, "grass_carp")
		s := fightAt(p, 7, 15, 14.9, steady(1.3))
		s = run(s, FightInput{}, 5*second, dt, NewRNG(1), p, nil)
		if s.LineHealth != 1 || s.BreakN != gear.BreakingStrengthN {
			t.Errorf("line wore without reeling: health %v", s.LineHealth)
		}
	})

	t.Run("exhaustion has hysteresis", func(t *testing.T) {
		p := paramsFor(t, data, "common_carp")
		step := func(stamina float64, exhausted bool) Fight {
			s := fightAt(p, 3, 10, 12, steady(0)) // slack: stamina barely moves in one step
			s.Stamina, s.Exhausted = stamina, exhausted
			if exhausted {
				s.Behavior = FishBehavior{Name: gamedata.BehaviorExhausted, Mult: tuning.ExhaustedMult, Dir: 1}
			}
			return StepFight(s, FightInput{}, dt, NewRNG(1), p)
		}
		mid := (tuning.LandStaminaMax + tuning.ReviveStamina) / 2
		if s := step(tuning.LandStaminaMax, false); !s.Exhausted || s.Behavior.Name != gamedata.BehaviorExhausted || s.Behavior.Mult != tuning.ExhaustedMult {
			t.Errorf("stamina at landStaminaMax: exhausted %v, behaviour %+v", s.Exhausted, s.Behavior)
		}
		if s := step(mid, false); s.Exhausted {
			t.Error("a fresh fish between the thresholds became exhausted")
		}
		if s := step(mid, true); !s.Exhausted || s.Behavior.Name != gamedata.BehaviorExhausted {
			t.Error("a spent fish between the thresholds revived")
		}
		if s := step(tuning.ReviveStamina, true); s.Exhausted || s.Behavior.Name == gamedata.BehaviorExhausted {
			t.Errorf("stamina at reviveStamina: still exhausted, behaviour %+v", s.Behavior)
		}
	})

	t.Run("a tired fish is exhausted, then landed only when close", func(t *testing.T) {
		p := paramsFor(t, data, "common_carp")
		// A carp pulling at half strength against a drag it cannot move
		// tires where it is, far from the bank.
		s := fightAt(p, 3, 12, 11.9, steady(0.5))
		s.DragN = 30
		rng := NewRNG(4)
		for s.Phase == FightFighting && !s.Exhausted && s.Time < 300 {
			s = StepFight(s, FightInput{}, dt, rng, p)
		}
		if !s.Exhausted || s.Phase != FightFighting {
			t.Fatalf("fish never got exhausted: phase %v stamina %v after %v s", s.Phase, s.Stamina, s.Time)
		}
		if s.Stamina > tuning.LandStaminaMax || s.Behavior.Name != gamedata.BehaviorExhausted {
			t.Errorf("exhausted at stamina %v with behaviour %q", s.Stamina, s.Behavior.Name)
		}
		if s.D <= tuning.LandDistanceM {
			t.Fatalf("scenario bug: fish already at the bank (d %v)", s.D)
		}
		exhaustedAt := s.Time
		// Spent but far away is not landed; it has to be reeled in.
		farSteps := 0
		s = run(s, FightInput{Reel: true}, 120*second, dt, rng, p, func(s Fight) {
			if s.Phase == FightFighting && s.D > tuning.LandDistanceM {
				farSteps++
			}
		})
		if s.Phase != FightLanded {
			t.Fatalf("ended %v %q at d %v, want LANDED", s.Phase, s.BreakCause, s.D)
		}
		if !s.Exhausted || s.D > tuning.LandDistanceM || farSteps == 0 {
			t.Errorf("landed with exhausted %v at d %v after %d steps of reeling in", s.Exhausted, s.D, farSteps)
		}
		t.Logf("exhausted after %.1f s at %.1f m, landed %.1f s later", exhaustedAt, 12.0, s.Time-exhaustedAt)
	})

	t.Run("a fresh fish close to the bank is not landed", func(t *testing.T) {
		p := paramsFor(t, data, "tilapia")
		s := fightAt(p, 0.5, tuning.LandDistanceM-0.2, tuning.LandDistanceM-0.2, steady(0))
		s.BoltCooldown = 10
		s = StepFight(s, FightInput{}, dt, NewRNG(1), p)
		if s.Phase != FightFighting {
			t.Errorf("fresh fish at the bank ended the fight: %v", s.Phase)
		}
	})

	t.Run("bolt near the bank, with a warning where the species has one", func(t *testing.T) {
		for _, id := range []string{"tilapia", "common_carp", "grass_carp"} {
			p := paramsFor(t, data, id)
			d := p.Species.BoltDistanceM - 0.1
			s := fightAt(p, p.Species.WeightKg[0], d, d+1, steady(0))
			s.Awake = !p.Species.DocileUntilBolt
			first := StepFight(s, FightInput{}, dt, NewRNG(1), p)
			tellSteps := 0
			s = first
			for s.Behavior.Name == gamedata.BehaviorTell {
				tellSteps++
				if s.Behavior.Mult != tuning.TellMult {
					t.Errorf("%s: tell multiplier %v", id, s.Behavior.Mult)
				}
				s = StepFight(s, FightInput{}, dt, NewRNG(2), p)
			}
			if s.Behavior.Name != gamedata.BehaviorBolt || !s.Awake || s.Behavior.Dir != 1 {
				t.Fatalf("%s: after the tell: %+v awake %v", id, s.Behavior, s.Awake)
			}
			wantTell := p.Species.Bolt.TellS * float64(data.Fishing.StepHz)
			if math.Abs(float64(tellSteps)-wantTell) > 1.5 {
				t.Errorf("%s: warned for %d steps, want about %.0f", id, tellSteps, wantTell)
			}
			if s.Behavior.Mult < p.Species.Bolt.Mult[0] || s.Behavior.Mult > p.Species.Bolt.Mult[1] {
				t.Errorf("%s: bolt multiplier %v outside %v", id, s.Behavior.Mult, p.Species.Bolt.Mult)
			}
			if !(s.BoltCooldown > tuning.BoltCooldownS) {
				t.Errorf("%s: bolt cooldown %v", id, s.BoltCooldown)
			}
		}
	})

	t.Run("reel: gains line, faster on slack, stalls under load, never below the minimum", func(t *testing.T) {
		p := paramsFor(t, data, "common_carp")
		slack := StepFight(fightAt(p, 3, 10, 12, steady(0)), FightInput{Reel: true}, dt, NewRNG(1), p)
		if want := gear.RetrieveSpeedMs * gear.SlackRetrieveBoost; math.Abs(slack.ReelSpeed-want) > 1e-9 {
			t.Errorf("slack retrieve speed %v, want %v", slack.ReelSpeed, want)
		}
		k := stiffness(10, gear)
		loaded := fightAt(p, 3, 10+10/k, 10, steady(0)) // 10 N on the line
		loaded.DragN = gear.MaxDragN
		loaded = StepFight(loaded, FightInput{Reel: true}, dt, NewRNG(1), p)
		if !(loaded.ReelSpeed > 0) || !(loaded.ReelSpeed < gear.RetrieveSpeedMs) {
			t.Errorf("loaded retrieve speed %v, want between 0 and %v", loaded.ReelSpeed, gear.RetrieveSpeedMs)
		}
		stalled := fightAt(p, 3, 10+(gear.ReelStallN+1)/k, 10, steady(0))
		stalled.DragN = gear.MaxDragN
		stalled.LineHealth = 1
		st := StepFight(stalled, FightInput{Reel: true}, dt, NewRNG(1), p)
		if st.ReelSpeed != 0 {
			t.Errorf("reel turned at %v N, stall is %v N", stalled.Tension, gear.ReelStallN)
		}
		short := fightAt(p, 3, tuning.MinDistanceM, gear.MinLineOutM+0.001, steady(0))
		short = run(short, FightInput{Reel: true}, 10, dt, NewRNG(1), p, nil)
		if short.LineOut < gear.MinLineOutM {
			t.Errorf("line out %v below the minimum %v", short.LineOut, gear.MinLineOutM)
		}
	})

	t.Run("drag input is clamped and bad values are ignored", func(t *testing.T) {
		p := paramsFor(t, data, "common_carp")
		base := fightAt(p, 3, 10, 12, steady(0))
		for _, c := range []struct {
			delta, want float64
		}{
			{0, gear.InitialDragN}, {4, gear.InitialDragN + 4}, {-4, gear.InitialDragN - 4},
			{1e300, gear.MaxDragN}, {-1e300, 0},
			{math.NaN(), gear.InitialDragN}, {math.Inf(1), gear.InitialDragN}, {math.Inf(-1), gear.InitialDragN},
		} {
			if got := StepFight(base, FightInput{DragDelta: c.delta}, dt, NewRNG(1), p).DragN; got != c.want {
				t.Errorf("drag delta %v: drag %v, want %v", c.delta, got, c.want)
			}
		}
	})

	t.Run("a finished fight does not change and draws nothing", func(t *testing.T) {
		p := paramsFor(t, data, "tilapia")
		for _, phase := range []FightPhase{FightLanded, FightLineBreak, FightHookLost} {
			s := fightAt(p, 0.5, 5, 4, FishBehavior{Name: "DART", Mult: 1, Dir: 1})
			s.Phase = phase
			rng := NewRNG(9)
			before := *rng
			if got := StepFight(s, FightInput{Reel: true, DragDelta: 5}, dt, rng, p); got != s {
				t.Errorf("%v: state changed", phase)
			}
			if *rng != before {
				t.Errorf("%v: random numbers drawn", phase)
			}
		}
	})
}

func TestNewFight(t *testing.T) {
	data := loadData(t)
	tuning := &data.Fishing.Fight
	for _, sp := range data.Species {
		p := FightParams{Species: sp, Gear: data.Gear, Tuning: tuning}
		s := NewFight(p, sp.WeightKg[0], 15, NewRNG(3))
		if s.Phase != FightFighting || s.Stamina != 1 || s.LineHealth != 1 || s.DragN != data.Gear.InitialDragN || s.BreakN != data.Gear.BreakingStrengthN {
			t.Errorf("%s: bad start %+v", sp.ID, s)
		}
		if !(s.Tension > 0) || !(s.Tension <= tuning.HookSetTensionN*1.05) || !(s.LineOut < s.D) {
			t.Errorf("%s: hook set tension %v, line %v, d %v", sp.ID, s.Tension, s.LineOut, s.D)
		}
		if s.Awake == sp.DocileUntilBolt {
			t.Errorf("%s: awake %v with docileUntilBolt %v", sp.ID, s.Awake, sp.DocileUntilBolt)
		}
		set := sp.Behaviors
		if sp.DocileUntilBolt {
			set = sp.DocileBehaviors
		}
		known := false
		for _, b := range set {
			known = known || b.Name == s.Behavior.Name
		}
		if !known {
			t.Errorf("%s: first behaviour %q is not in the expected table", sp.ID, s.Behavior.Name)
		}
	}

	// Bad arguments are sanitised instead of producing NaN.
	p := paramsFor(t, data, "common_carp")
	sp := p.Species
	for _, c := range []struct {
		name             string
		weight, distance float64
	}{
		{"NaN weight", math.NaN(), 15}, {"zero weight", 0, 15}, {"negative weight", -3, 15}, {"infinite weight", math.Inf(1), 15},
		{"NaN distance", 3, math.NaN()}, {"infinite distance", 3, math.Inf(1)}, {"negative distance", 3, -50}, {"zero distance", 3, 0},
	} {
		s := NewFight(p, c.weight, c.distance, NewRNG(1))
		assertSane(t, c.name, s, p)
		if c.weight != 3 && s.WeightKg != sp.WeightKg[0] {
			t.Errorf("%s: weight %v, want the species minimum", c.name, s.WeightKg)
		}
		if c.distance != 15 && s.D != tuning.MinDistanceM+tuning.HookSetMarginM {
			t.Errorf("%s: distance %v, want the shortest", c.name, s.D)
		}
		s = run(s, FightInput{Reel: true}, 600, 1.0/60, NewRNG(1), p, func(s Fight) { assertSane(t, c.name, s, p) })
	}
}

// assertSane checks that no number in the state is NaN or infinite and that
// every bounded quantity is inside its bounds.
func assertSane(t *testing.T, where string, s Fight, p FightParams) {
	t.Helper()
	v := reflect.ValueOf(s)
	var walk func(name string, v reflect.Value)
	walk = func(name string, v reflect.Value) {
		switch v.Kind() {
		case reflect.Float64:
			if !finite(v.Float()) {
				t.Fatalf("%s: %s = %v", where, name, v.Float())
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				walk(name+"."+v.Type().Field(i).Name, v.Field(i))
			}
		}
	}
	walk("Fight", v)
	gear, tuning := p.Gear, p.Tuning
	switch {
	case s.Stamina < 0 || s.Stamina > 1:
		t.Fatalf("%s: stamina %v", where, s.Stamina)
	case s.LineHealth < 0 || s.LineHealth > 1:
		t.Fatalf("%s: line health %v", where, s.LineHealth)
	case s.DragN < 0 || s.DragN > gear.MaxDragN:
		t.Fatalf("%s: drag %v", where, s.DragN)
	case s.LineOut < gear.MinLineOutM || s.LineOut > gear.SpoolCapacityM:
		t.Fatalf("%s: line out %v", where, s.LineOut)
	case s.D < tuning.MinDistanceM:
		t.Fatalf("%s: distance %v", where, s.D)
	case math.Abs(s.Phi) > tuning.MaxPhiRad:
		t.Fatalf("%s: phi %v", where, s.Phi)
	case s.Tension < 0 || s.SlipSpeed < 0 || s.ReelSpeed < 0 || s.SlackTimer < 0 || s.BoltCooldown < 0:
		t.Fatalf("%s: negative quantity in %+v", where, s)
	case s.BreakN < gear.BreakingStrengthN*gear.WornStrength-1e-9 || s.BreakN > gear.BreakingStrengthN:
		t.Fatalf("%s: breakN %v", where, s.BreakN)
	case s.SlipSpeed > gear.MaxSlipSpeedMs+1e-9:
		t.Fatalf("%s: slip speed %v", where, s.SlipSpeed)
	}
}

// Fuzzed input must never produce NaN, Inf or an out-of-range value.
func TestFightFuzzStaysFinite(t *testing.T) {
	data := loadData(t)
	dt := 1 / float64(data.Fishing.StepHz)
	odd := []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e308, -1e308, 5e-324, -0.0, 0, 2, -2, 1e9, -1e9}
	fights, steps := 0, 0
	endings := map[FightPhase]int{}
	for seed := uint32(1); seed <= 150; seed++ {
		input := NewRNG(seed*2654435761 + 1)
		sp := data.Species[int(seed)%len(data.Species)]
		p := FightParams{Species: sp, Gear: data.Gear, Tuning: &data.Fishing.Fight}
		weight := randRange(input, sp.WeightKg)
		distance := randRange(input, [2]float64{0, 49})
		rng := NewRNG(seed)
		s := NewFight(p, weight, distance, rng)
		assertSane(t, "start", s, p)
		fights++
		for i := 0; i < 60*90 && s.Phase == FightFighting; i++ {
			in := FightInput{Reel: input.Float64() < 0.5}
			if input.Float64() < 0.2 {
				in.DragDelta = odd[int(input.Float64()*float64(len(odd)))]
			}
			s = StepFight(s, in, dt, rng, p)
			steps++
			assertSane(t, sp.ID, s, p)
		}
		endings[s.Phase]++
	}
	t.Logf("fuzz: %d fights, %d steps, all finite and in range; endings %v", fights, steps, endings)
}

func TestFightIsDeterministic(t *testing.T) {
	data := loadData(t)
	dt := 1 / float64(data.Fishing.StepHz)
	trace := func(seed uint32, id string) []Fight {
		p := paramsFor(t, data, id)
		rng := NewRNG(seed)
		s := NewFight(p, p.Species.WeightKg[1], 18, rng)
		out := []Fight{s}
		for i := 0; i < 1200 && s.Phase == FightFighting; i++ {
			s = StepFight(s, FightInput{Reel: i%90 < 60}, dt, rng, p)
			out = append(out, s)
		}
		return out
	}
	for _, sp := range data.Species {
		a, b := trace(7, sp.ID), trace(7, sp.ID)
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s: the same seed and input gave different fights", sp.ID)
		}
		if c := trace(8, sp.ID); reflect.DeepEqual(a, c) {
			t.Errorf("%s: a different seed gave the same fight", sp.ID)
		}
	}
}

// speciesProfile is what a player feels of one fight with the reel held.
type speciesProfile struct {
	durationS     float64
	peakN         float64
	meanN         float64
	lineTakenM    float64   // line out beyond the starting length
	slipShare     float64   // share of the fight spent with the drag slipping
	changesPerS   float64   // behaviour changes per second
	force10       []float64 // tension over the first 10 s with the reel untouched
	phase         FightPhase
	idleLineTaken float64 // line taken when the player never reels
}

func profile(t *testing.T, data *gamedata.Data, id string, seed uint32) speciesProfile {
	p := paramsFor(t, data, id)
	dt := 1 / float64(data.Fishing.StepHz)
	// The same seed, distance, drag and input for every species. The weight
	// is the middle of each species' own range: weight is part of what a
	// species is.
	weight := (p.Species.WeightKg[0] + p.Species.WeightKg[1]) / 2
	rng := NewRNG(seed)
	s := NewFight(p, weight, 18, rng)
	start := s.LineOut
	var out speciesProfile
	sum, steps, slip, changes := 0.0, 0, 0, 0
	last := s.Behavior
	for s.Phase == FightFighting && steps < 60*300 {
		s = StepFight(s, FightInput{Reel: true}, dt, rng, p)
		steps++
		sum += s.Tension
		out.peakN = max(out.peakN, s.Tension)
		out.lineTakenM = max(out.lineTakenM, s.LineOut-start)
		if s.Slipping {
			slip++
		}
		if s.Behavior.Name != last.Name || s.Behavior.Mult != last.Mult {
			changes++
		}
		last = s.Behavior
	}
	out.durationS, out.phase = s.Time, s.Phase
	out.meanN = sum / float64(steps)
	out.slipShare = float64(slip) / float64(steps)
	out.changesPerS = float64(changes) / s.Time

	rng = NewRNG(seed)
	s = NewFight(p, weight, 18, rng)
	for i := 0; i < 60*20 && s.Phase == FightFighting; i++ {
		s = StepFight(s, FightInput{}, dt, rng, p)
		out.idleLineTaken = max(out.idleLineTaken, s.LineOut-start)
		if i < 600 {
			out.force10 = append(out.force10, s.Tension)
		}
	}
	return out
}

// The three species must feel clearly different under the same seed and the
// same input: the tilapia is a short, twitchy fight that never moves the
// drag; the common carp runs and takes line by itself; the grass carp comes
// in quietly and then pulls hardest.
func TestSpeciesFightDifferently(t *testing.T) {
	data := loadData(t)
	for seed := uint32(1); seed <= 12; seed++ {
		til := profile(t, data, "tilapia", seed)
		carp := profile(t, data, "common_carp", seed)
		grass := profile(t, data, "grass_carp", seed)
		if seed <= 3 {
			for _, row := range []struct {
				id string
				p  speciesProfile
			}{{"tilapia", til}, {"common_carp", carp}, {"grass_carp", grass}} {
				t.Logf("seed %d %-11s end %-10v %5.1f s  peak %4.1f N  mean %4.1f N  slip %3.0f%%  line taken %4.1f m (idle %4.1f m)  changes %.2f/s",
					seed, row.id, row.p.phase, row.p.durationS, row.p.peakN, row.p.meanN, 100*row.p.slipShare, row.p.lineTakenM, row.p.idleLineTaken, row.p.changesPerS)
			}
		}

		// Tilapia: never beats the drag, changes its mind several times as
		// often as the carps.
		if til.slipShare != 0 || til.lineTakenM != 0 {
			t.Errorf("seed %d: tilapia moved the drag (slip %v, line %v m)", seed, til.slipShare, til.lineTakenM)
		}
		if !(til.changesPerS > 3*carp.changesPerS) || !(til.changesPerS > 3*grass.changesPerS) {
			t.Errorf("seed %d: tilapia changes %.2f/s, carp %.2f/s, grass carp %.2f/s", seed, til.changesPerS, carp.changesPerS, grass.changesPerS)
		}
		if !(til.peakN < carp.peakN-4) || !(til.meanN < carp.meanN/2) {
			t.Errorf("seed %d: tilapia peak %.1f mean %.1f against carp peak %.1f mean %.1f", seed, til.peakN, til.meanN, carp.peakN, carp.meanN)
		}
		// Both carps beat the drag for most of a reeled fight.
		if !(carp.slipShare > 0.4) || !(grass.slipShare > 0.4) {
			t.Errorf("seed %d: slip share carp %.2f, grass carp %.2f", seed, carp.slipShare, grass.slipShare)
		}
		// Common carp runs by itself; a grass carp left alone follows.
		if !(carp.idleLineTaken > 3) || grass.idleLineTaken != 0 {
			t.Errorf("seed %d: line taken with the reel untouched: carp %.1f m, grass carp %.1f m", seed, carp.idleLineTaken, grass.idleLineTaken)
		}
		// Grass carp pulls hardest once it is awake.
		if !(grass.peakN > carp.peakN+2) {
			t.Errorf("seed %d: grass carp peak %.1f N, carp %.1f N", seed, grass.peakN, carp.peakN)
		}
		// The force sequences themselves differ, not just their summaries.
		// Compared with the reel untouched: with the reel held both carps
		// sit on the drag, which hides the fish behind the drag setting.
		for _, pair := range []struct {
			name string
			a, b []float64
		}{{"tilapia/carp", til.force10, carp.force10}, {"carp/grass carp", carp.force10, grass.force10}, {"tilapia/grass carp", til.force10, grass.force10}} {
			n := min(len(pair.a), len(pair.b))
			diff := 0.0
			for i := 0; i < n; i++ {
				diff += math.Abs(pair.a[i] - pair.b[i])
			}
			if seed <= 3 {
				t.Logf("seed %d %s: mean tension difference %.2f N over %d steps", seed, pair.name, diff/float64(max(n, 1)), n)
			}
			if n < 120 || diff/float64(n) < 3 {
				t.Errorf("seed %d: %s tension differs by only %.2f N on average over %d steps", seed, pair.name, diff/float64(max(n, 1)), n)
			}
		}
	}
}

// TestFightMarginsComeFromData: the three numbers that used to be constants
// in this file are read from the tuning, so changing the data changes the
// model.
func TestFightMarginsComeFromData(t *testing.T) {
	data := loadData(t)
	grass := data.SpeciesByID("grass_carp")
	tuning := data.Fishing.Fight // a copy
	p := FightParams{Species: grass, Gear: data.Gear, Tuning: &tuning}
	const dt = 1.0 / 60

	// hookSetMarginM: how far a fight that starts too close is pushed out.
	tuning.HookSetMarginM = 2.75
	if s := NewFight(p, 4, 0, NewRNG(1)); s.D != tuning.MinDistanceM+2.75 {
		t.Errorf("a fight started at distance 0 begins at %v, want minDistanceM + hookSetMarginM = %v", s.D, tuning.MinDistanceM+2.75)
	}

	// tellCooldownMarginS: the bolt cooldown set when the warning starts.
	tuning.TellCooldownMarginS = 0.77
	found := false
	for seed := uint32(1); seed <= 20 && !found; seed++ {
		rng := NewRNG(seed)
		s := NewFight(p, 5, 15, rng)
		for i := 0; i < 60*120 && s.Phase == FightFighting; i++ {
			prev := s.Behavior.Name
			s = StepFight(s, FightInput{Reel: true}, dt, rng, p)
			if s.Behavior.Name == gamedata.BehaviorTell && prev != gamedata.BehaviorTell {
				found = true
				if want := grass.Bolt.TellS + 0.77; s.BoltCooldown > want || s.BoltCooldown < want-dt-1e-9 {
					t.Errorf("bolt cooldown at the start of the warning = %v, want tellS + tellCooldownMarginS = %v", s.BoltCooldown, want)
				}
				break
			}
		}
	}
	if !found {
		t.Error("no grass carp gave its warning; the cooldown margin was not exercised")
	}

	// lateralMinRadiusM: bounds how fast a close fish swings sideways.
	swing := func(radius float64) float64 {
		tuning.LateralMinRadiusM = radius
		b := steady(0.5)
		b.Lateral = 1
		s := fightAt(p, 4, 2.5, 2.5, b)
		return StepFight(s, FightInput{}, dt, NewRNG(1), p).Phi
	}
	if tight, wide := swing(1), swing(10); !(math.Abs(tight) > math.Abs(wide)) || wide == 0 {
		t.Errorf("sideways swing at 2.5 m: %v with a 1 m radius floor, %v with 10 m; the larger floor must swing less", tight, wide)
	}
}
