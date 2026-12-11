package fishing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/ufj/server/internal/gamedata"
)

// Bottom fishing (docs/design/phase-6-bottom-fishing.md). The float fishing
// that existed before is pinned by TestFloatGolden; these tests cover what
// bottom fishing adds.

// zoneWithMethods returns a copy of the real data whose test zone offers
// exactly the given methods.
func zoneWithMethods(t testing.TB, methods []gamedata.Method) *gamedata.Data {
	t.Helper()
	data := *loadData(t)
	zone := *data.Zones[testZone]
	zone.Methods = methods
	data.Zones = map[string]*gamedata.Zone{testZone: &zone}
	return &data
}

func configWithMethods(t testing.TB, methods []gamedata.Method) *Config {
	t.Helper()
	cfg, err := NewConfig(zoneWithMethods(t, methods), testZone, testTickRate)
	if err != nil {
		t.Fatalf("NewConfig: %v", err)
	}
	return cfg
}

// mustCastMethod is mustCast with a method.
func mustCastMethod(t testing.TB, a *Angler, power float64, method gamedata.Method) {
	t.Helper()
	for a.CastCooldown() > 0 {
		tk(a)
	}
	if r := a.Cast(bankX, bankZ, 0, power, method); r != CastAccepted {
		t.Fatalf("%s cast rejected: %v", method, r)
	}
}

// toBottomBite casts a bottom rig and ticks until a fish is at the bait.
func toBottomBite(t testing.TB, cfg *Config, seed uint32) *Angler {
	t.Helper()
	a := NewAngler(cfg, NewRNG(seed))
	mustCastMethod(t, a, 0.5, gamedata.MethodBottom)
	if ev := tickUntil(t, a, PhaseBiting); a.phase != PhaseBiting {
		t.Fatalf("seed %d: expected a bite, got event %v in phase %v", seed, ev.Kind, a.phase)
	}
	return a
}

// sampleTip returns Dy at k/tickRate for every tick of the bite, as the
// server samples it.
func sampleTip(s BiteScript, tickRate float64) []float64 {
	var out []float64
	for k := 0; float64(k)/tickRate <= s.Duration; k++ {
		out = append(out, s.PoseAt(float64(k)/tickRate).Dy)
	}
	return out
}

// countingRand counts the draws made from it.
type countingRand struct {
	r     Rand
	draws int
}

func (c *countingRand) Float64() float64 { c.draws++; return c.r.Float64() }

func TestMakeBottomBiteScript(t *testing.T) {
	data := loadData(t)
	leadIn, settle := data.Fishing.BiteLeadInS, data.Fishing.SettleS
	floatWindow := map[string]float64{"tilapia": 0.6, "common_carp": 2.0, "grass_carp": 1.8, "snakehead": 1.4}
	for _, sp := range data.Species {
		b := sp.BottomBite
		t.Run(sp.ID, func(t *testing.T) {
			counts := map[int]int{}
			for seed := uint32(1); seed <= 400; seed++ {
				rng := &countingRand{r: NewRNG(seed)}
				s := MakeBottomBiteScript(sp, leadIn, settle, rng)
				// The window is exactly as long as the float window of the
				// species: bottom fishing is neither easier nor harder.
				if got := s.WindowEnd - s.WindowStart; math.Abs(got-floatWindow[sp.ID]) > 1e-9 {
					t.Fatalf("seed %d: window %g s, want %g", seed, got, floatWindow[sp.ID])
				}
				if !(s.WindowStart >= leadIn) || !(s.WindowEnd < s.Duration) {
					t.Fatalf("seed %d: window %g..%g, lead-in %g, duration %g", seed, s.WindowStart, s.WindowEnd, leadIn, s.Duration)
				}
				// Only Dy moves; keyframes are in time order, starting and
				// ending at rest.
				for i, k := range s.Keys {
					if k.Dx != 0 || k.Tilt != 0 {
						t.Fatalf("seed %d: key %d moves the float axes: %+v", seed, i, k)
					}
					if i > 0 && k.T < s.Keys[i-1].T {
						t.Fatalf("seed %d: keys out of order at %d", seed, i)
					}
					if math.Abs(k.Dy) > data.Fishing.Methods[gamedata.MethodBottom].MaxTipDeflectM {
						t.Fatalf("seed %d: |Dy| %g beyond the bound", seed, k.Dy)
					}
				}
				if first, last := s.Keys[0], s.Keys[len(s.Keys)-1]; first != (Keyframe{}) || last.Dy != 0 || last.T != s.Duration {
					t.Fatalf("seed %d: script does not start and end at rest: %+v .. %+v", seed, first, last)
				}
				// Nothing moves during the lead-in.
				for k := 0; float64(k)/testTickRate <= leadIn; k++ {
					if dy := s.PoseAt(float64(k) / testTickRate).Dy; dy != 0 {
						t.Fatalf("seed %d: Dy %g during the lead-in", seed, dy)
					}
				}
				// No side is drawn: the draws are the count and what each
				// repetition needs, nothing more.
				var n, want int
				switch b.Kind {
				case gamedata.BottomTap:
					n = (rng.draws - 1) / 2
					want = 1 + 2*n
				case gamedata.BottomPull:
					n = rng.draws - 1
					want = 1 + n
				case gamedata.BottomDropback:
					want = 1
				}
				if rng.draws != want {
					t.Fatalf("seed %d: %d draws, want %d", seed, rng.draws, want)
				}
				counts[n]++
				// The same stream gives the same script.
				if again := MakeBottomBiteScript(sp, leadIn, settle, NewRNG(seed)); !reflect.DeepEqual(again, s) {
					t.Fatalf("seed %d: not deterministic", seed)
				}
			}
			switch b.Kind {
			case gamedata.BottomTap:
				for n := int(b.Taps[0]); n <= int(b.Taps[1]); n++ {
					if counts[n] == 0 {
						t.Errorf("never %d taps in 400 seeds: %v", n, counts)
					}
				}
			case gamedata.BottomPull:
				for n := int(b.Knocks[0]); n <= int(b.Knocks[1]); n++ {
					if counts[n] == 0 {
						t.Errorf("never %d knocks in 400 seeds: %v", n, counts)
					}
				}
			}
		})
	}
}

// Every kind, pinned at the keyframes the design gives (section 3.2 of the
// content spec), on one seed.
func TestBottomBiteShapes(t *testing.T) {
	data := loadData(t)
	leadIn, settle := data.Fishing.BiteLeadInS, data.Fishing.SettleS
	at := func(s BiteScript, tm float64) float64 { return s.PoseAt(tm).Dy }
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

	tap := data.SpeciesByID("tilapia").BottomBite
	s := MakeBottomBiteScript(data.SpeciesByID("tilapia"), leadIn, settle, NewRNG(3))
	ws, we := s.WindowStart, s.WindowEnd
	if !near(at(s, ws), 0) || !near(at(s, ws+tap.TakeRampS), -tap.TakeDepthM) || !near(at(s, we), -tap.TakeDepthM) ||
		!near(at(s, we+tap.ReleaseS), tap.ReleaseKickM) || !near(at(s, s.Duration), 0) || !near(s.Duration, we+tap.ReleaseS+settle) {
		t.Errorf("tap shape wrong: %+v", s)
	}
	// Every tap before the take is shallower than the take.
	for tm := 0.0; tm < ws; tm += 0.001 {
		if d := at(s, tm); d < -tap.TapDepthM[1]-1e-12 || d > 0 {
			t.Fatalf("tap at %g s: Dy %g outside [-%g, 0]", tm, d, tap.TapDepthM[1])
		}
	}

	pull := data.SpeciesByID("common_carp").BottomBite
	s = MakeBottomBiteScript(data.SpeciesByID("common_carp"), leadIn, settle, NewRNG(3))
	start := s.WindowStart - pull.WindowDelayS // the pull starts here
	pullEnd, holdEnd, runEnd := start+pull.PullS, start+pull.PullS+pull.HoldS, start+pull.PullS+pull.HoldS+pull.RunS
	if !near(s.WindowEnd, runEnd) || !near(at(s, start), 0) || !near(at(s, pullEnd), -pull.PullDepthM) || !near(at(s, holdEnd), -pull.PullDepthM) ||
		!near(at(s, runEnd), -pull.RunDepthM) || !near(at(s, runEnd+pull.ReleaseS), 0) || !near(s.Duration, runEnd+pull.ReleaseS+settle) {
		t.Errorf("pull shape wrong: %+v", s)
	}

	drop := data.SpeciesByID("grass_carp").BottomBite
	s = MakeBottomBiteScript(data.SpeciesByID("grass_carp"), leadIn, settle, NewRNG(3))
	riseStart := s.WindowStart - drop.SlackS - drop.RiseS
	if !near(at(s, leadIn+drop.TwitchS/2), -drop.TwitchM) || !near(at(s, leadIn+drop.TwitchS), 0) ||
		!near(at(s, riseStart), 0) || !near(at(s, riseStart+drop.RiseS), drop.RiseM) || !near(at(s, s.WindowStart), drop.RiseM) ||
		!near(at(s, s.WindowStart+drop.PullS), -drop.PullDepthM) || !near(at(s, s.WindowEnd), -drop.PullDepthM) ||
		!near(s.WindowEnd, s.WindowStart+drop.PullS+drop.HoldS) || !near(at(s, s.WindowEnd+drop.ReleaseS), 0) {
		t.Errorf("dropback shape wrong: %+v", s)
	}
	pause := riseStart - (leadIn + drop.TwitchS)
	if pause < drop.PauseS[0]-1e-9 || pause > drop.PauseS[1] {
		t.Errorf("dropback pause %g outside %v", pause, drop.PauseS)
	}
}

// The three species give clearly different rod tip series with the same
// seed: different lengths, different extremes, different shapes.
func TestBottomSpeciesSignalsDiffer(t *testing.T) {
	data := loadData(t)
	type stats struct {
		minDy, maxDy, window float64
		ticksBelowHeavy      int
	}
	const heavy = -0.03
	summary := func(sp *gamedata.Species, seed uint32) stats {
		s := MakeBottomBiteScript(sp, data.Fishing.BiteLeadInS, data.Fishing.SettleS, NewRNG(seed))
		st := stats{window: s.WindowEnd - s.WindowStart}
		for _, dy := range sampleTip(s, testTickRate) {
			st.minDy = math.Min(st.minDy, dy)
			st.maxDy = math.Max(st.maxDy, dy)
			if dy <= heavy {
				st.ticksBelowHeavy++
			}
		}
		return st
	}
	for seed := uint32(1); seed <= 50; seed++ {
		tap := summary(data.SpeciesByID("tilapia"), seed)
		pull := summary(data.SpeciesByID("common_carp"), seed)
		drop := summary(data.SpeciesByID("grass_carp"), seed)
		// Tilapia: shallow take (5 cm), short time heavy; carp: deep run
		// (22 cm); grass carp: the only one whose tip rises well above rest.
		if !(tap.minDy > -0.06 && pull.minDy < -0.2 && drop.minDy < -0.09 && drop.minDy > -0.11) {
			t.Errorf("seed %d: extremes tap %v, pull %v, dropback %v", seed, tap.minDy, pull.minDy, drop.minDy)
		}
		if !(drop.maxDy >= 0.049 && tap.maxDy <= 0.011 && pull.maxDy == 0) {
			t.Errorf("seed %d: highest tip tap %v, pull %v, dropback %v", seed, tap.maxDy, pull.maxDy, drop.maxDy)
		}
		if !(tap.ticksBelowHeavy < pull.ticksBelowHeavy && tap.ticksBelowHeavy < drop.ticksBelowHeavy) {
			t.Errorf("seed %d: ticks heavy tap %d, pull %d, dropback %d", seed, tap.ticksBelowHeavy, pull.ticksBelowHeavy, drop.ticksBelowHeavy)
		}
	}
}

func TestCastMethod(t *testing.T) {
	both := testConfig(t) // the real zone offers float and bottom
	floatOnly := configWithMethods(t, []gamedata.Method{gamedata.MethodFloat})
	nan := math.NaN()
	cases := []struct {
		name   string
		cfg    *Config
		prep   func(a *Angler)
		yaw    float64
		power  float64
		method gamedata.Method
		want   CastResult
	}{
		{"float in a float-only zone", floatOnly, nil, 0, 0.5, gamedata.MethodFloat, CastAccepted},
		{"bottom in a float-only zone", floatOnly, nil, 0, 0.5, gamedata.MethodBottom, CastMethodNotAllowed},
		{"bottom where offered", both, nil, 0, 0.5, gamedata.MethodBottom, CastAccepted},
		{"float where bottom is offered too", both, nil, 0, 0.5, gamedata.MethodFloat, CastAccepted},
		{"empty method", both, nil, 0, 0.5, "", CastMethodNotAllowed},
		{"unknown method", both, nil, 0, 0.5, "spinning", CastMethodNotAllowed},
		// The fixed order: invalid input before the method, the method
		// before the target.
		{"NaN with bottom in a float-only zone", floatOnly, nil, nan, 0.5, gamedata.MethodBottom, CastInvalidInput},
		{"NaN power with an empty method", both, nil, 0, nan, "", CastInvalidInput},
		{"bottom into the bank in a float-only zone", floatOnly, nil, math.Pi, 1, gamedata.MethodBottom, CastMethodNotAllowed},
		{"bottom into the bank", both, nil, math.Pi, 1, gamedata.MethodBottom, CastTargetNotWater},
		{"bottom while already fishing", both, func(a *Angler) { mustCastMethod(t, a, 0.5, gamedata.MethodFloat) }, 0, 0.5, gamedata.MethodBottom, CastAlreadyFishing},
		{"bottom in a float-only zone while already fishing", floatOnly, func(a *Angler) { mustCastMethod(t, a, 0.5, gamedata.MethodFloat) }, 0, 0.5, gamedata.MethodBottom, CastAlreadyFishing},
		{"bottom in a float-only zone too soon", floatOnly, func(a *Angler) {
			mustCastMethod(t, a, 0.5, gamedata.MethodFloat)
			a.Retrieve()
			a.Tick()
		}, 0, 0.5, gamedata.MethodBottom, CastTooSoon},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := NewAngler(c.cfg, NewRNG(1))
			if c.prep != nil {
				c.prep(a)
			}
			before := a.View()
			got := a.Cast(bankX, bankZ, c.yaw, c.power, c.method)
			if got != c.want {
				t.Fatalf("Cast = %v, want %v", got, c.want)
			}
			if got == CastAccepted {
				if v := a.View(); v.Phase != PhaseCasting || v.Method != c.method {
					t.Fatalf("accepted cast: view %+v", v)
				}
			} else if a.View() != before {
				t.Fatalf("a rejected cast changed the angler: %+v -> %+v", before, a.View())
			}
		})
	}
	if CastMethodNotAllowed == CastAccepted || CastMethodNotAllowed == CastInvalidInput {
		t.Fatal("CastMethodNotAllowed collides with another result")
	}
}

// The bottom version of TestViewShowsOnlyTheCurrentPose and
// TestViewAndEventHideServerKnowledge: tip_dy is the script's Dy of the
// current tick in BITING and zero everywhere else, and no float field ever
// moves when bottom fishing.
func TestBottomViewShowsOnlyTheCurrentPose(t *testing.T) {
	cfg := testConfig(t)
	kinds := map[gamedata.BottomKind]int{}
	moved := 0
	floatZero := func(v View) bool { return v.FloatDy == 0 && v.FloatDx == 0 && v.FloatTilt == 0 }
	for seed := uint32(1); seed <= 40; seed++ {
		a := NewAngler(cfg, NewRNG(seed))
		mustCastMethod(t, a, 0.5, gamedata.MethodBottom)
		for a.phase != PhaseBiting {
			if v := a.View(); v.TipDy != 0 || !floatZero(v) || v.Method != gamedata.MethodBottom {
				t.Fatalf("seed %d: %v view %+v before the bite", seed, v.Phase, v)
			}
			tk(a)
		}
		kinds[a.species.BottomBite.Kind]++
		script := a.script
		for a.phase == PhaseBiting {
			v := a.View()
			want := script.PoseAt(float64(v.PhaseTicks) / testTickRate)
			if v.TipDy != want.Dy || !floatZero(v) || v.Method != gamedata.MethodBottom {
				t.Fatalf("seed %d, bite tick %d: view %+v, want tip %v and no float pose", seed, v.PhaseTicks, v, want.Dy)
			}
			if want.Dy != 0 {
				moved++
			}
			tk(a)
		}
		if v := a.View(); v.TipDy != 0 || !floatZero(v) {
			t.Fatalf("seed %d: pose %+v after the bite", seed, v)
		}
	}
	if len(kinds) != 3 || moved == 0 {
		t.Fatalf("test covered signals %v with %d moving ticks", kinds, moved)
	}
	// In a fight the tip is zero, on every tick of it.
	for seed := uint32(1); seed <= 6; seed++ {
		a := toBottomBite(t, cfg, seed)
		tickToBiteTime(t, a, func(s float64) bool { return s >= a.script.WindowStart })
		a.Strike()
		if tk(a); a.phase != PhaseFighting {
			t.Fatalf("seed %d: strike in the window did not hook", seed)
		}
		for i := 0; i < 120 && a.phase == PhaseFighting; i++ {
			if v := a.View(); v.TipDy != 0 || !floatZero(v) || v.Method != gamedata.MethodBottom {
				t.Fatalf("seed %d: view %+v on fight tick %d", seed, v, i)
			}
			tk(a)
		}
	}
	// Float fishing never sets the tip.
	for seed := uint32(1); seed <= 20; seed++ {
		a, _ := toBite(t, cfg, seed)
		for a.phase == PhaseBiting {
			if v := a.View(); v.TipDy != 0 || v.Method != gamedata.MethodFloat {
				t.Fatalf("seed %d: float view %+v", seed, v)
			}
			tk(a)
		}
	}
}

// Result.Method is the method of the cast that ended, for every outcome,
// abandon included; the method does not outlive the cast.
func TestResultCarriesMethod(t *testing.T) {
	cfg := testConfig(t)
	for _, method := range []gamedata.Method{gamedata.MethodFloat, gamedata.MethodBottom} {
		seen := map[Outcome]int{}
		check := func(where string, a *Angler, ev Event) {
			t.Helper()
			if ev.Kind != EventResult || ev.Result.Method != method {
				t.Fatalf("%s %s: event %+v, want a result with method %s", method, where, ev, method)
			}
			if a.method != "" || a.View().Method != "" {
				t.Fatalf("%s %s: method %q kept after the result", method, where, a.method)
			}
			seen[ev.Result.Outcome]++
		}
		for seed := uint32(1); seed <= 60; seed++ {
			a := NewAngler(cfg, NewRNG(seed))
			mustCastMethod(t, a, 0.5, method)
			if seed%6 == 0 { // retrieved in the air
				a.Retrieve()
				check("retrieve", a, tk(a))
				continue
			}
			tickUntil(t, a, PhaseBiting)
			script := a.script
			var ev Event
			switch seed % 6 {
			case 1:
				a.Strike()
				ev = tk(a)
			case 2:
				tickToBiteTime(t, a, func(s float64) bool { return s > script.WindowEnd+cfg.fishing.StrikeGraceS })
				a.Strike()
				ev = tk(a)
			case 3:
				for ev.Kind == EventNone {
					ev = tk(a)
				}
			case 4:
				ev = a.Abandon()
			case 5:
				tickToBiteTime(t, a, func(s float64) bool { return s >= script.WindowStart })
				a.Strike()
				tk(a)
				for i := 0; i < 30; i++ {
					tk(a)
				}
				ev = a.Abandon() // a hooked fish: ABANDONED
			}
			check(fmt.Sprintf("seed %d", seed), a, ev)
		}
		for _, o := range []Outcome{OutcomeMissEarly, OutcomeMissLate, OutcomeBaitStolen, OutcomeRetrieved, OutcomeAbandoned} {
			if seen[o] == 0 {
				t.Errorf("%s: outcome %v not covered: %v", method, o, seen)
			}
		}
	}
	// An idle abandon produces nothing.
	if ev := NewAngler(cfg, NewRNG(1)).Abandon(); ev != (Event{}) {
		t.Fatalf("idle abandon: %+v", ev)
	}
	// A bottom cast followed by a float cast: the second is float.
	a := NewAngler(cfg, NewRNG(2))
	mustCastMethod(t, a, 0.5, gamedata.MethodBottom)
	a.Retrieve()
	tk(a)
	mustCastMethod(t, a, 0.5, gamedata.MethodFloat)
	tickUntil(t, a, PhaseBiting)
	if a.View().Method != gamedata.MethodFloat || a.script.Keys[0] != (Keyframe{}) {
		t.Fatalf("second cast: %+v", a.View())
	}
}

func TestOfferBiteBottom(t *testing.T) {
	cfg := testConfig(t)
	a := NewAngler(cfg, NewRNG(1))
	mustCastMethod(t, a, 0.5, gamedata.MethodBottom)
	for a.phase != PhaseWaiting {
		a.Tick()
	}
	// A species without a rod tip signal is refused when bottom fishing,
	// and nothing changes. (The loader forbids it in a bottom zone; the
	// angler does not rely on that.)
	tilapia := cfg.species[0]
	saved := tilapia.BottomBite
	tilapia.BottomBite = nil
	before := *a
	if a.OfferBite(tilapia.ID, 0.5) {
		t.Fatal("bottom angler took a species without bottomBite")
	}
	tilapia.BottomBite = saved
	if a.phase != PhaseWaiting || a.species != nil || !reflect.DeepEqual(a.script, before.script) {
		t.Fatalf("refused offer changed the angler: phase %v", a.phase)
	}
	if !a.OfferBite(tilapia.ID, 0.5) || a.phase != PhaseBiting {
		t.Fatal("bottom angler refused tilapia")
	}
	// The script is the rod tip script of the species.
	want := MakeBottomBiteScript(tilapia, cfg.fishing.BiteLeadInS, cfg.fishing.SettleS, NewRNG(1))
	if len(a.script.Keys) == 0 || a.script.WindowEnd-a.script.WindowStart != want.WindowEnd-want.WindowStart {
		t.Fatalf("script %+v is not a tap script", a.script)
	}
	for _, k := range a.script.Keys {
		if k.Dx != 0 || k.Tilt != 0 {
			t.Fatalf("bottom bite moved a float axis: %+v", k)
		}
	}
}

func TestNewConfigMethods(t *testing.T) {
	for _, c := range []struct {
		name    string
		methods []gamedata.Method
		wantErr string
	}{
		{"nil methods", nil, "lists no fishing method"},
		{"empty methods", []gamedata.Method{}, "lists no fishing method"},
		{"float only", []gamedata.Method{gamedata.MethodFloat}, ""},
		{"float and bottom", []gamedata.Method{gamedata.MethodFloat, gamedata.MethodBottom}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg, err := NewConfig(zoneWithMethods(t, c.methods), testZone, testTickRate)
			if c.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				for _, m := range c.methods {
					if !cfg.Allows(m) {
						t.Errorf("%s not allowed", m)
					}
				}
				if cfg.Allows("") {
					t.Error("empty method allowed")
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want %q", err, c.wantErr)
			}
		})
	}
	// A bottom zone whose species has no rod tip signal.
	data := zoneWithMethods(t, []gamedata.Method{gamedata.MethodFloat, gamedata.MethodBottom})
	species := make([]*gamedata.Species, len(data.Species))
	for i, sp := range data.Species {
		cp := *sp
		species[i] = &cp
	}
	species[1].BottomBite = nil
	data.Species = species
	if _, err := NewConfig(data, testZone, testTickRate); err == nil || !strings.Contains(err.Error(), "has no bottomBite") {
		t.Fatalf("err = %v, want a missing bottomBite error", err)
	}
	// The same species is fine in a float-only zone.
	data.Zones[testZone].Methods = []gamedata.Method{gamedata.MethodFloat}
	if _, err := NewConfig(data, testZone, testTickRate); err != nil {
		t.Fatalf("float-only zone: %v", err)
	}
	// At 20 Hz a 0.1 s segment is two ticks: rule 4 fails for a bottom zone.
	if _, err := NewConfig(zoneWithMethods(t, []gamedata.Method{gamedata.MethodFloat, gamedata.MethodBottom}), testZone, 20); err == nil || !strings.Contains(err.Error(), "shorter than 3 ticks at 20 Hz") {
		t.Fatalf("20 Hz: err = %v, want a segment length error", err)
	}
	if _, err := NewConfig(zoneWithMethods(t, []gamedata.Method{gamedata.MethodFloat}), testZone, 20); err != nil {
		t.Fatalf("20 Hz float-only: %v", err)
	}
}

// reactiveBottomStrike is a bot that reacts to the rod tip as a player
// hears the bell: the tip of this tick and of the one before (the bell's
// stroke rate is the tip's speed). It strikes
//
//   - once the tip is pulled down at least 4 cm (every take, pull or run;
//     taps and knocks stay within 2 cm), or
//   - when the tip is 2.5 cm down and dropped more than 1 cm in one tick:
//     a fast take (the tilapia's), which no tap, knock or slow pull
//     matches. 2.5 cm is half the tilapia's take, as the float bot's 7 cm
//     is half the float take, so for the tilapia both bots notice the take
//     at the same moment (edge 19 ticks both). For the two carps they do
//     not: this bot notices the common carp earlier and the grass carp
//     later than the float bot does (TestBottomReactiveBotHookRates logs
//     the edges). The bot is a proxy, not a listener of the bell.
//
// It knows nothing of the species or of the window.
func reactiveBottomStrike(prev, v View) bool {
	return v.TipDy <= -0.04 || (v.TipDy <= -0.025 && prev.TipDy-v.TipDy > 0.01)
}

// playReactiveMethod is playReactive for either method.
func playReactiveMethod(t testing.TB, cfg *Config, rng Rand, delay int, method gamedata.Method) (string, Outcome) {
	a := NewAngler(cfg, rng)
	mustCastMethod(t, a, 0.5, method)
	for a.phase != PhaseBiting {
		tk(a)
	}
	species := a.species.ID
	countdown := -1
	prev := a.View()
	for {
		v := a.View()
		trigger := reactiveStrike(v)
		if method == gamedata.MethodBottom {
			trigger = reactiveBottomStrike(prev, v)
		}
		prev = v
		if countdown < 0 && trigger {
			countdown = delay
		}
		if countdown == 0 {
			a.Strike()
		}
		if countdown >= 0 {
			countdown--
		}
		ev := tk(a)
		if ev.Kind == EventResult {
			return species, ev.Result.Outcome
		}
		if a.phase == PhaseFighting {
			return species, OutcomeNone
		}
	}
}

// TestBottomReactiveBotHookRates is M3 of the design. What it asserts is
// narrow:
//
//   - the strike window of every species lasts as long when bottom fishing
//     as when float fishing (within 0.05 s, validator rule 6), on the scripts
//     the server really builds;
//   - a proxy bot reacting to the rod tip hooks at least 90 % with an
//     instant reaction (1 tick), as the float bot does;
//   - the delay range reaches past every species' edge (no saturation), so
//     the edges below are measured, not clipped.
//
// It does NOT show that bottom fishing is as hard for a person as float
// fishing. The bots strike on thresholds of the pose (reactiveStrike,
// reactiveBottomStrike), not on what a person hears or sees, so the edge
// of each bot (the last delay at which it still hooks) says when that bot
// notices the take, not when a player does. Measured 2026-12-09: tilapia
// edges are equal (19 ticks both); the common carp's bottom bot notices at
// windowStart (the tip reaches 4 cm when the bell turns heavy) and its edge
// is about 7 ticks later than the float bot's; the grass carp's bottom bot
// notices 0.7 s into the window (4 cm below rest on a pull that starts
// 5 cm above it) and its edge is about 8 ticks earlier. The edges are
// logged, not asserted. How hard each method is for people is for the
// playtest (docs/content/techniques/bottom-fishing.md section 8, P1, P3,
// P6); the bell's reflex budget (from the stroke that calls the strike to
// the end of the window) is measured on the same rod tip signal in
// packages/game-data/bell.test.mjs.
func TestBottomReactiveBotHookRates(t *testing.T) {
	cfg := testConfig(t)
	data := loadData(t)
	const (
		casts = 2000
		// Past the longest window with grace (common carp 2.1 s = 63 ticks).
		maxDelay = 72
	)
	tick := 1 / float64(testTickRate)
	for _, sp := range cfg.species {
		for seed := uint32(1); seed <= 50; seed++ {
			fs := MakeBiteScript(sp, data.Fishing.BiteLeadInS, data.Fishing.SettleS, NewRNG(seed))
			bs := MakeBottomBiteScript(sp, data.Fishing.BiteLeadInS, data.Fishing.SettleS, NewRNG(seed))
			fw, bw := fs.WindowEnd-fs.WindowStart, bs.WindowEnd-bs.WindowStart
			if math.Abs(fw-bw) > 0.05+1e-9 {
				t.Fatalf("%s seed %d: bottom window %.3f s, float window %.3f s; want within 0.05 s", sp.ID, seed, bw, fw)
			}
			if float64(maxDelay)*tick <= bw+data.Fishing.StrikeGraceS {
				t.Fatalf("%s: the delay range (%d ticks) does not reach past the window with grace (%.3f s)", sp.ID, maxDelay, bw+data.Fishing.StrikeGraceS)
			}
		}
	}
	rate := func(method gamedata.Method, delay int) map[string][2]int {
		rows := map[string][2]int{}
		rng := NewChaCha8Rand([32]byte{byte(delay), 7})
		for i := 0; i < casts; i++ {
			species, outcome := playReactiveMethod(t, cfg, rng, delay, method)
			r := rows[species]
			r[0]++
			if outcome == OutcomeNone {
				r[1]++
			}
			rows[species] = r
		}
		return rows
	}
	pct := func(r [2]int) float64 { return 100 * float64(r[1]) / float64(r[0]) }
	methods := []gamedata.Method{gamedata.MethodFloat, gamedata.MethodBottom}
	// edge: last delay hooking >= 50 %; full: last delay hooking >= 90 %.
	edge := map[gamedata.Method]map[string]int{gamedata.MethodFloat: {}, gamedata.MethodBottom: {}}
	full := map[gamedata.Method]map[string]int{gamedata.MethodFloat: {}, gamedata.MethodBottom: {}}
	last := map[gamedata.Method]map[string]float64{gamedata.MethodFloat: {}, gamedata.MethodBottom: {}}
	t.Logf("%-8s %-12s %8s %8s %7s", "delay", "species", "float", "bottom", "diff")
	for delay := 1; delay <= maxDelay; delay++ {
		rows := map[gamedata.Method]map[string][2]int{}
		for _, m := range methods {
			rows[m] = rate(m, delay)
		}
		for _, sp := range cfg.species {
			f, b := rows[gamedata.MethodFloat][sp.ID], rows[gamedata.MethodBottom][sp.ID]
			if f[0] < 50 || b[0] < 50 {
				t.Fatalf("delay %d: too few %s bites (%d float, %d bottom)", delay, sp.ID, f[0], b[0])
			}
			pf, pb := pct(f), pct(b)
			t.Logf("%-8s %-12s %7.1f%% %7.1f%% %+6.1f", fmt.Sprintf("%d ticks", delay), sp.ID, pf, pb, pb-pf)
			if delay == 1 && (pb < 90 || pf < 90) {
				t.Errorf("an instant reaction hooks only %.1f %% (bottom) / %.1f %% (float) of %s", pb, pf, sp.ID)
			}
			for m, p := range map[gamedata.Method]float64{gamedata.MethodFloat: pf, gamedata.MethodBottom: pb} {
				if p >= 50 {
					edge[m][sp.ID] = delay
				}
				if p >= 90 {
					full[m][sp.ID] = delay
				}
				last[m][sp.ID] = p
			}
		}
	}
	t.Logf("delay edges of the proxy bots (last delay hooking >= 90 %% / >= 50 %%); they measure the bots' thresholds, not the players:")
	for _, sp := range cfg.species {
		ef, eb := edge[gamedata.MethodFloat][sp.ID], edge[gamedata.MethodBottom][sp.ID]
		t.Logf("  %-12s float %2d / %2d ticks (%.2f / %.2f s), bottom %2d / %2d ticks (%.2f / %.2f s), bottom - float %+d ticks",
			sp.ID, full[gamedata.MethodFloat][sp.ID], ef, float64(full[gamedata.MethodFloat][sp.ID])*tick, float64(ef)*tick,
			full[gamedata.MethodBottom][sp.ID], eb, float64(full[gamedata.MethodBottom][sp.ID])*tick, float64(eb)*tick, eb-ef)
		for _, m := range methods {
			if last[m][sp.ID] >= 50 {
				t.Errorf("%s, %s: still hooks %.1f %% at %d ticks; the edge is outside the measured range", sp.ID, m, last[m][sp.ID], maxDelay)
			}
		}
	}
}

// ---- bottom-tip-vectors.json

const (
	bottomVectorsPath  = "../../../../packages/game-data/testdata/bottom-tip-vectors.json"
	bottomVectorsBites = 500
)

type bottomVectorBite struct {
	Species      string  `json:"species"`
	Seed         uint32  `json:"seed"`
	WindowStartS float64 `json:"windowStartS"`
	WindowEndS   float64 `json:"windowEndS"`
	DurationS    float64 `json:"durationS"`
	// DyUm is the rod tip deflection at k / tickRateHz seconds after the
	// bite started, k = 0, 1, ... while that time is within the script, in
	// whole micrometres (negative is down).
	DyUm []int64 `json:"dyUm"`
}

// makeBottomVectors writes the vector file's content: bottomVectorsBites
// bites of every species, sampled exactly as the server samples them.
func makeBottomVectors(t testing.TB) []byte {
	data := loadData(t)
	f := data.Fishing
	var buf bytes.Buffer
	head := map[string]any{
		"comment":    "Rod tip signal of bottom fishing, written by the Go server (internal/fishing TestBottomTipVectors). Each bite is MakeBottomBiteScript(species, leadInS, settleS, mulberry32(seed)) sampled at k / tickRateHz s from the start of the bite, as the server samples View.TipDy. dyUm is in whole micrometres, negative down. Windows exclude strikeGraceS. packages/game-data/bell.test.mjs (npm test) runs the bell rules M1, M2 of docs/design/phase-6-bottom-fishing.md and the reflex budget on it; validate.mjs (bellCadenceProblems) checks the bell cadence on the data alone, before any vector is written.",
		"regenerate": "cd services/server && GEN_BOTTOM_VECTORS=1 go test -count=1 ./internal/fishing -run TestBottomTipVectors",
		"tickRateHz": testTickRate,
		"leadInS":    f.BiteLeadInS,
		"settleS":    f.SettleS,
	}
	headJSON, err := json.MarshalIndent(head, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	// The bites go last, one per line, so a diff shows which ones changed.
	buf.Write(bytes.TrimSuffix(headJSON, []byte("\n}")))
	buf.WriteString(",\n  \"bites\": [\n")
	first := true
	for _, sp := range data.Species {
		if sp.BottomBite == nil {
			continue
		}
		for i := 1; i <= bottomVectorsBites; i++ {
			seed := uint32(i)
			s := MakeBottomBiteScript(sp, f.BiteLeadInS, f.SettleS, NewRNG(seed))
			b := bottomVectorBite{Species: sp.ID, Seed: seed, WindowStartS: s.WindowStart, WindowEndS: s.WindowEnd, DurationS: s.Duration}
			for _, dy := range sampleTip(s, testTickRate) {
				b.DyUm = append(b.DyUm, int64(math.Round(dy*1e6)))
			}
			line, err := json.Marshal(b)
			if err != nil {
				t.Fatal(err)
			}
			if !first {
				buf.WriteString(",\n")
			}
			first = false
			buf.WriteString("    ")
			buf.Write(line)
		}
	}
	buf.WriteString("\n  ]\n}\n")
	return buf.Bytes()
}

// TestBottomTipVectors keeps packages/game-data/testdata/bottom-tip-vectors.json
// equal to what the server produces. The bell rules (M1, M2) and the reflex
// budget are checked on that file by packages/game-data/bell.test.mjs
// (JavaScript, npm test -w @ufj/game-data), so the rod tip signal exists only
// here, in Go (PLAN.md 16). The data-only part of the bell rules (cadence:
// quiet moves stay light and slow, clunks are fast) is in validate.mjs
// (bellCadenceProblems); the Go loader ignores fishing.methods.bottom.bell
// and cannot check it.
func TestBottomTipVectors(t *testing.T) {
	got := makeBottomVectors(t)
	if os.Getenv("GEN_BOTTOM_VECTORS") == "1" {
		if err := os.WriteFile(bottomVectorsPath, got, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s (%d bytes)", bottomVectorsPath, len(got))
		return
	}
	want, err := os.ReadFile(bottomVectorsPath)
	if err != nil {
		t.Fatalf("read %s: %v (regenerate with GEN_BOTTOM_VECTORS=1)", bottomVectorsPath, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is out of date: the rod tip signal or its data changed. Regenerate with GEN_BOTTOM_VECTORS=1 in the same change, and rerun bell.test.mjs", bottomVectorsPath)
	}
	// The file parses and holds what it says.
	var file struct {
		TickRateHz int                `json:"tickRateHz"`
		Bites      []bottomVectorBite `json:"bites"`
	}
	if err := json.Unmarshal(want, &file); err != nil {
		t.Fatal(err)
	}
	perSpecies := map[string]int{}
	for _, b := range file.Bites {
		perSpecies[b.Species]++
		if want := int(math.Floor(b.DurationS*float64(file.TickRateHz))) + 1; len(b.DyUm) != want && len(b.DyUm) != want-1 && len(b.DyUm) != want+1 {
			t.Fatalf("%s seed %d: %d samples for %g s", b.Species, b.Seed, len(b.DyUm), b.DurationS)
		}
	}
	// Every species with a rod tip signal, the snakehead included (in no
	// zone of the real data, but bell.test.mjs classifies all four).
	if file.TickRateHz != testTickRate || len(perSpecies) != 4 || perSpecies["tilapia"] != bottomVectorsBites || perSpecies["common_carp"] != bottomVectorsBites || perSpecies["grass_carp"] != bottomVectorsBites || perSpecies["snakehead"] != bottomVectorsBites {
		t.Fatalf("file holds %d Hz, %v", file.TickRateHz, perSpecies)
	}
}
