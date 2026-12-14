package fishing

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/ufj/server/internal/gamedata"
)

const (
	testZone     = "freshwater_lake_01"
	testTickRate = 30
	// A spot on the south bank, facing the lake at yaw 0.
	bankX, bankZ = -2.0, 6.0
)

func testConfig(t testing.TB) *Config {
	t.Helper()
	cfg, err := NewConfig(loadData(t), testZone, testTickRate)
	if err != nil {
		t.Fatalf("NewConfig: %v", err)
	}
	return cfg
}

// testWaitTicks is how long the tests' stand-in for the fish AI lets an
// angler wait before it offers a fish.
const testWaitTicks = 20

// tk is one Tick plus the tests' stand-in for the fish AI: once the angler
// has waited testWaitTicks ticks it is offered a fish, the species and the
// weight drawn from the angler's own stream so a seed still names a fish.
// The real fish AI lives in internal/fish.
func tk(a *Angler) Event {
	ev := a.Tick()
	if a.phase == PhaseWaiting && a.phaseTicks >= testWaitTicks {
		sp := a.cfg.species[int(a.rng.Float64()*float64(len(a.cfg.species)))]
		if !a.OfferBite(sp.ID, randRange(a.rng, sp.WeightKg)) {
			panic("test fish refused by a waiting angler")
		}
	}
	return ev
}

func TestCastingThenWaitingUntilOffered(t *testing.T) {
	cfg := testConfig(t)
	a := NewAngler(cfg, NewRNG(1))
	mustCast(t, a, 0.5)
	for i := uint32(1); i < cfg.CastTicks(); i++ {
		if ev := a.Tick(); ev.Kind != EventNone || a.phase != PhaseCasting || a.View().PhaseTicks != i {
			t.Fatalf("tick %d of the flight: event %v, view %+v", i, ev.Kind, a.View())
		}
	}
	if ev := a.Tick(); ev.Kind != EventNone || a.phase != PhaseWaiting || a.View().PhaseTicks != 0 {
		t.Fatalf("after %d ticks: phase %v", cfg.CastTicks(), a.phase)
	}
	// Nothing happens by itself, however long the angler waits, and waiting
	// draws nothing from the random stream.
	before := *a.rng.(*RNG)
	for i := uint32(1); i <= 30*600; i++ {
		if ev := a.Tick(); ev.Kind != EventNone || a.phase != PhaseWaiting || a.View().PhaseTicks != i {
			t.Fatalf("waiting tick %d: event %v, view %+v", i, ev.Kind, a.View())
		}
	}
	if *a.rng.(*RNG) != before {
		t.Fatal("waiting consumed randomness")
	}
	// The player can still give up.
	a.Retrieve()
	if ev := a.Tick(); ev.Result.Outcome != OutcomeRetrieved {
		t.Fatalf("retrieve after a long wait: %+v", ev)
	}
}

// TestOfferBite: the fish AI's way in.
func TestOfferBite(t *testing.T) {
	cfg := testConfig(t)
	carp := cfg.species[1]
	waiting := func() *Angler {
		a := NewAngler(cfg, NewRNG(7))
		mustCast(t, a, 0.5)
		for a.phase != PhaseWaiting {
			a.Tick()
		}
		a.Tick()
		a.Tick()
		return a
	}
	// Accepted only while waiting.
	idle := NewAngler(cfg, NewRNG(7))
	if idle.OfferBite(carp.ID, 3) || idle.phase != PhaseIdle {
		t.Fatal("an idle angler accepted a bite")
	}
	casting := NewAngler(cfg, NewRNG(7))
	mustCast(t, casting, 0.5)
	if casting.OfferBite(carp.ID, 3) || casting.phase != PhaseCasting {
		t.Fatal("an angler whose float is in the air accepted a bite")
	}
	a := waiting()
	if a.OfferBite("pike", 3) || a.OfferBite(carp.ID, math.NaN()) || a.OfferBite(carp.ID, math.Inf(1)) || a.phase != PhaseWaiting || a.species != nil {
		t.Fatal("an unknown species or a non-finite weight was accepted")
	}
	before := *a.rng.(*RNG)
	if !a.OfferBite(carp.ID, 3.25) {
		t.Fatal("a waiting angler refused a bite")
	}
	if a.phase != PhaseBiting || a.View().PhaseTicks != 0 || a.species != carp || a.weightKg != 3.25 {
		t.Fatalf("after the offer: phase %v, ticks %d, species %v, weight %v", a.phase, a.View().PhaseTicks, a.species, a.weightKg)
	}
	// The signal is the species' own, built from the angler's stream.
	want := MakeBiteScript(carp, cfg.fishing.BiteLeadInS, cfg.fishing.SettleS, &before)
	if !reflect.DeepEqual(a.script, want) || *a.rng.(*RNG) != before {
		t.Fatal("the bite script is not the species' script drawn from the angler's stream")
	}
	// A second offer during the bite, the fight or after is refused and
	// changes nothing.
	if a.OfferBite(cfg.species[0].ID, 0.5) || a.species != carp {
		t.Fatal("a biting angler accepted another fish")
	}
	tickToBiteTime(t, a, func(s float64) bool { return s >= a.script.WindowStart })
	a.Strike()
	a.Tick()
	if a.phase != PhaseFighting || a.OfferBite(cfg.species[0].ID, 0.5) || a.species != carp {
		t.Fatal("a fighting angler accepted another fish")
	}
	// The weight is clamped to the species' range, and it is the weight
	// that is landed.
	for _, c := range []struct{ offered, want float64 }{{0.01, carp.WeightKg[0]}, {500, carp.WeightKg[1]}, {2.5, 2.5}} {
		b := waiting()
		if !b.OfferBite(carp.ID, c.offered) || b.weightKg != c.want {
			t.Fatalf("offered %v kg: accepted with %v kg, want %v", c.offered, b.weightKg, c.want)
		}
	}
	// Every species of the zone can be offered and gives its own signal.
	kinds := map[gamedata.BiteKind]bool{}
	for _, sp := range cfg.species {
		b := waiting()
		if !b.OfferBite(sp.ID, sp.WeightKg[0]) {
			t.Fatalf("%s refused", sp.ID)
		}
		kinds[b.species.Bite.Kind] = true
	}
	if len(kinds) != len(cfg.species) {
		t.Fatalf("offers gave signals %v", kinds)
	}
}

func mustCast(t testing.TB, a *Angler, power float64) {
	t.Helper()
	// Wait out the spacing after a previous cast; idle ticks draw nothing
	// from the random stream.
	for a.CastCooldown() > 0 {
		tk(a)
	}
	if r := a.Cast(bankX, bankZ, 0, power, gamedata.MethodFloat); r != CastAccepted {
		t.Fatalf("cast rejected: %v", r)
	}
}

// tickUntil ticks until the angler reaches phase or produces a result, and
// returns the last event. It fails when neither happens.
func tickUntil(t testing.TB, a *Angler, phase Phase) Event {
	t.Helper()
	for i := 0; i < 30*600; i++ {
		ev := tk(a)
		if a.phase == phase || ev.Kind == EventResult {
			return ev
		}
	}
	t.Fatalf("never reached %v; stuck in %v", phase, a.phase)
	return Event{}
}

// toBite casts and runs to the tick on which the bite starts.
func toBite(t testing.TB, cfg *Config, seed uint32) (*Angler, Event) {
	t.Helper()
	a := NewAngler(cfg, NewRNG(seed))
	mustCast(t, a, 0.5)
	ev := tickUntil(t, a, PhaseBiting)
	if a.phase != PhaseBiting {
		t.Fatalf("seed %d: expected a bite, got event %v in phase %v", seed, ev.Kind, a.phase)
	}
	return a, ev
}

// tickToBiteTime advances a biting angler until its bite clock satisfies ok.
func tickToBiteTime(t testing.TB, a *Angler, ok func(seconds float64) bool) {
	t.Helper()
	for !ok(a.biteTime()) {
		if ev := tk(a); ev.Kind != EventNone || a.phase != PhaseBiting {
			t.Fatalf("bite ended while waiting for a bite time (event %v, phase %v)", ev.Kind, a.phase)
		}
	}
}

// toFight runs to a hooked fish by striking on the first tick in the window.
func toFight(t testing.TB, cfg *Config, seed uint32) *Angler {
	t.Helper()
	a, _ := toBite(t, cfg, seed)
	tickToBiteTime(t, a, func(s float64) bool { return s >= a.script.WindowStart })
	a.Strike()
	if ev := tk(a); ev.Kind != EventNone || a.phase != PhaseFighting {
		t.Fatalf("seed %d: strike in the window did not hook (event %+v, phase %v)", seed, ev, a.phase)
	}
	return a
}

func TestNewConfig(t *testing.T) {
	data := loadData(t)
	cfg, err := NewConfig(data, testZone, 30)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SubSteps() != 2 || cfg.CastTicks() != 27 {
		t.Errorf("30 Hz: %d sub-steps, %d cast ticks; want 2 and 27", cfg.SubSteps(), cfg.CastTicks())
	}
	if cfg, err := NewConfig(data, testZone, 60); err != nil || cfg.SubSteps() != 1 || cfg.CastTicks() != 54 {
		t.Errorf("60 Hz: %+v, %v", cfg, err)
	}
	for _, rate := range []int{0, -1, 25, 40, 45, 120} {
		if _, err := NewConfig(data, testZone, rate); err == nil || !strings.Contains(err.Error(), "fishing.simulation") {
			t.Errorf("tick rate %d: err = %v, want a step rate error", rate, err)
		}
	}
	if _, err := NewConfig(data, "nowhere", 30); err == nil {
		t.Error("unknown zone accepted")
	}
	if _, err := NewConfig(nil, testZone, 30); err == nil {
		t.Error("nil data accepted")
	}
	noFishing := *data
	zone := *data.Zones[testZone]
	zone.Fishing = nil
	noFishing.Zones = map[string]*gamedata.Zone{testZone: &zone}
	if _, err := NewConfig(&noFishing, testZone, 30); err == nil {
		t.Error("zone without fishing data accepted")
	}
}

func TestCast(t *testing.T) {
	cfg := testConfig(t)
	span := cfg.zone.CastDistanceM
	nan, inf := math.NaN(), math.Inf(1)

	t.Run("lands at origin + direction * distance", func(t *testing.T) {
		for _, c := range []struct {
			yaw, power, wantDist float64
		}{
			{0, 0, span[0]}, {0, 1, span[1]}, {0, 0.5, (span[0] + span[1]) / 2},
			{0.4, 0.25, span[0] + 0.25*(span[1]-span[0])}, {-0.4, 1, span[1]},
			// Power is clamped, not rejected.
			{0, 7, span[1]}, {0, -3, span[0]}, {0, 1e300, span[1]}, {0, -1e300, span[0]},
		} {
			a := NewAngler(cfg, NewRNG(1))
			if r := a.Cast(bankX, bankZ, c.yaw, c.power, gamedata.MethodFloat); r != CastAccepted {
				t.Fatalf("yaw %v power %v: %v", c.yaw, c.power, r)
			}
			v := a.View()
			wantX := bankX + math.Sin(c.yaw)*c.wantDist
			wantZ := bankZ + math.Cos(c.yaw)*c.wantDist
			if math.Abs(v.FloatX-wantX) > 1e-9 || math.Abs(v.FloatZ-wantZ) > 1e-9 {
				t.Errorf("yaw %v power %v: float (%v, %v), want (%v, %v)", c.yaw, c.power, v.FloatX, v.FloatZ, wantX, wantZ)
			}
			if v.Phase != PhaseCasting || v.PhaseTicks != 0 || v.Reeling {
				t.Errorf("after cast: %+v", v)
			}
			if !cfg.world.InWater(v.FloatX, v.FloatZ) {
				t.Errorf("accepted cast landed out of the water")
			}
		}
	})

	t.Run("rejections leave the angler idle", func(t *testing.T) {
		for _, c := range []struct {
			name             string
			x, z, yaw, power float64
			want             CastResult
		}{
			{"away from the lake", bankX, bankZ, math.Pi, 1, CastTargetNotWater},
			{"along the bank", bankX, bankZ, math.Pi / 2, 0, CastTargetNotWater},
			{"too short to reach the water", bankX, -3, 0, 0, CastTargetNotWater},
			{"from far outside the world", 1e6, 1e6, 0, 1, CastTargetNotWater},
			{"huge origin", 1e308, 1e308, 0, 1, CastTargetNotWater},
			{"NaN x", nan, bankZ, 0, 1, CastInvalidInput},
			{"NaN z", bankX, nan, 0, 1, CastInvalidInput},
			{"infinite x", inf, bankZ, 0, 1, CastInvalidInput},
			{"NaN yaw", bankX, bankZ, nan, 1, CastInvalidInput},
			{"infinite yaw", bankX, bankZ, -inf, 1, CastInvalidInput},
			{"NaN power", bankX, bankZ, 0, nan, CastInvalidInput},
			{"infinite power", bankX, bankZ, 0, inf, CastInvalidInput},
		} {
			a := NewAngler(cfg, NewRNG(1))
			if got := a.Cast(c.x, c.z, c.yaw, c.power, gamedata.MethodFloat); got != c.want {
				t.Errorf("%s: %v, want %v", c.name, got, c.want)
			}
			if v := a.View(); v.Phase != PhaseIdle || v.FloatX != 0 || v.FloatZ != 0 {
				t.Errorf("%s: rejected cast changed the angler: %+v", c.name, v)
			}
			if ev := tk(a); ev.Kind != EventNone {
				t.Errorf("%s: event after a rejected cast: %+v", c.name, ev)
			}
		}
	})

	t.Run("a huge finite yaw never produces NaN", func(t *testing.T) {
		for _, yaw := range []float64{1e308, -1e308, 1e17, 12345.678} {
			a := NewAngler(cfg, NewRNG(1))
			r := a.Cast(bankX, bankZ, yaw, 1, gamedata.MethodFloat)
			v := a.View()
			if !finite(v.FloatX) || !finite(v.FloatZ) {
				t.Errorf("yaw %v: float (%v, %v)", yaw, v.FloatX, v.FloatZ)
			}
			if r == CastAccepted && !cfg.world.InWater(v.FloatX, v.FloatZ) {
				t.Errorf("yaw %v: accepted out of the water", yaw)
			}
		}
	})

	t.Run("already fishing", func(t *testing.T) {
		a := NewAngler(cfg, NewRNG(1))
		mustCast(t, a, 0.5)
		before := a.View()
		if got := a.Cast(bankX, bankZ, 0.3, 1, gamedata.MethodFloat); got != CastAlreadyFishing {
			t.Errorf("second cast: %v", got)
		}
		// Even bad input reports the state first: the angler is busy.
		if got := a.Cast(nan, nan, nan, nan, gamedata.MethodFloat); got != CastAlreadyFishing {
			t.Errorf("bad second cast: %v", got)
		}
		if a.View() != before {
			t.Error("a rejected cast moved the float")
		}
	})
}

func TestBiteEvent(t *testing.T) {
	cfg := testConfig(t)
	kinds := map[gamedata.BiteKind]int{}
	for seed := uint32(1); seed <= 60; seed++ {
		a, ev := toBite(t, cfg, seed)
		kinds[a.species.Bite.Kind]++
		if ev.Kind != EventNone || len(a.script.Keys) < 4 {
			t.Fatalf("seed %d: event %+v, script with %d keys", seed, ev, len(a.script.Keys))
		}
		if ev.Result != (Result{}) {
			t.Errorf("seed %d: bite event carries a result: %+v", seed, ev.Result)
		}
		if a.weightKg < a.species.WeightKg[0] || a.weightKg > a.species.WeightKg[1] {
			t.Errorf("seed %d: weight %v outside %v", seed, a.weightKg, a.species.WeightKg)
		}
		for i := 1; i < len(a.script.Keys); i++ {
			if a.script.Keys[i].T < a.script.Keys[i-1].T {
				t.Fatalf("seed %d: keys not sorted", seed)
			}
		}
	}
	if len(kinds) != 3 {
		t.Errorf("60 bites produced only these signals: %v", kinds)
	}
}

func TestEndingsWithoutAFish(t *testing.T) {
	cfg := testConfig(t)
	cases := []struct {
		name  string
		setup func(t *testing.T) *Angler
		act   func(a *Angler)
	}{
		{"strike while the float is in the air", func(t *testing.T) *Angler {
			a := NewAngler(cfg, NewRNG(1))
			mustCast(t, a, 0.5)
			tk(a)
			return a
		}, (*Angler).Strike},
		{"retrieve while the float is in the air", func(t *testing.T) *Angler {
			a := NewAngler(cfg, NewRNG(1))
			mustCast(t, a, 0.5)
			return a
		}, (*Angler).Retrieve},
		{"strike while waiting", func(t *testing.T) *Angler {
			a := NewAngler(cfg, NewRNG(1))
			mustCast(t, a, 0.5)
			tickUntil(t, a, PhaseWaiting)
			tk(a)
			return a
		}, (*Angler).Strike},
		{"retrieve while waiting", func(t *testing.T) *Angler {
			a := NewAngler(cfg, NewRNG(1))
			mustCast(t, a, 0.5)
			tickUntil(t, a, PhaseWaiting)
			return a
		}, (*Angler).Retrieve},
		{"retrieve during a bite", func(t *testing.T) *Angler {
			a, _ := toBite(t, cfg, 1)
			tickToBiteTime(t, a, func(s float64) bool { return s >= a.script.WindowStart })
			return a
		}, (*Angler).Retrieve},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := c.setup(t)
			phase := a.phase
			c.act(a)
			if a.phase != phase {
				t.Fatalf("the command changed the phase before the tick")
			}
			ev := tk(a)
			want := Event{Kind: EventResult, Result: Result{Outcome: OutcomeRetrieved, Method: gamedata.MethodFloat}}
			if !reflect.DeepEqual(ev, want) {
				t.Fatalf("event %+v, want a bare RETRIEVED", ev)
			}
			if v := a.View(); v.Phase != PhaseIdle {
				t.Errorf("not idle afterwards: %+v", v)
			}
			if ev := tk(a); ev.Kind != EventNone {
				t.Errorf("a second event after the result: %+v", ev)
			}
		})
	}
}

func TestCommandsIgnoredWhenTheyDoNotApply(t *testing.T) {
	cfg := testConfig(t)
	idle := NewAngler(cfg, NewRNG(1))
	before := idle.View()
	idle.Strike()
	idle.Retrieve()
	idle.SetReeling(true)
	idle.AdjustDrag(3)
	for i := 0; i < 5; i++ {
		if ev := idle.Tick(); ev.Kind != EventNone {
			t.Fatalf("idle angler produced %+v", ev)
		}
	}
	after := idle.View()
	after.PhaseTicks = before.PhaseTicks
	if after != before {
		t.Errorf("idle angler changed: %+v -> %+v", before, after)
	}
	// A strike sent while idle must not fire on the next cast.
	mustCast(t, idle, 0.5)
	if ev := idle.Tick(); ev.Kind != EventNone || idle.phase != PhaseCasting {
		t.Errorf("stale strike ended the next cast: %+v", ev)
	}

	// Retrieve and strike do nothing while a fish is hooked.
	a := toFight(t, cfg, 3)
	twin := toFight(t, cfg, 3)
	for i := 0; i < 20; i++ {
		a.Retrieve()
		a.Strike()
		evA, evB := tk(a), twin.Tick()
		if !reflect.DeepEqual(evA, evB) || a.View() != twin.View() {
			t.Fatalf("tick %d: retrieve or strike changed a fight", i)
		}
		if a.phase != PhaseFighting {
			t.Fatalf("tick %d: fight ended early: %+v", i, evA)
		}
	}
	// And they are not remembered for after the fight: the next cast must
	// not be ended by a strike sent during the fight.
	a.SetReeling(false)
	for a.phase == PhaseFighting {
		a.Strike()
		a.Retrieve()
		tk(a)
	}
	a.Strike()
	a.Retrieve()
	mustCast(t, a, 0.5)
	if ev := tk(a); ev.Kind != EventNone || a.phase != PhaseCasting {
		t.Errorf("a command from before the cast ended it: %+v", ev)
	}
}

func TestStrikeTiming(t *testing.T) {
	cfg := testConfig(t)
	grace := cfg.fishing.StrikeGraceS
	tick := 1.0 / testTickRate
	if grace < tick {
		t.Skipf("strike grace %v s is shorter than a tick; the edge cases below need at least one tick", grace)
	}
	cases := []struct {
		name string
		at   func(s *BiteScript) func(sec float64) bool
		want Outcome // OutcomeNone means the fish is hooked
	}{
		{"at once", func(s *BiteScript) func(float64) bool { return func(sec float64) bool { return true } }, OutcomeMissEarly},
		{"one tick before the window, inside the grace length", func(s *BiteScript) func(float64) bool {
			return func(sec float64) bool { return sec+tick >= s.WindowStart }
		}, OutcomeMissEarly},
		{"first tick of the window", func(s *BiteScript) func(float64) bool {
			return func(sec float64) bool { return sec >= s.WindowStart }
		}, OutcomeNone},
		{"last tick of the window", func(s *BiteScript) func(float64) bool {
			return func(sec float64) bool { return sec+tick > s.WindowEnd }
		}, OutcomeNone},
		{"first tick after the window, inside the grace", func(s *BiteScript) func(float64) bool {
			return func(sec float64) bool { return sec > s.WindowEnd }
		}, OutcomeNone},
		{"last tick of the grace", func(s *BiteScript) func(float64) bool {
			return func(sec float64) bool { return sec+tick > s.WindowEnd+grace }
		}, OutcomeNone},
		{"first tick after the grace", func(s *BiteScript) func(float64) bool {
			return func(sec float64) bool { return sec > s.WindowEnd+grace }
		}, OutcomeMissLate},
	}
	seen := map[gamedata.BiteKind]bool{}
	for seed := uint32(1); seed <= 40; seed++ {
		for _, c := range cases {
			a, _ := toBite(t, cfg, seed)
			seen[a.species.Bite.Kind] = true
			script := a.script
			speciesID := a.species.ID
			where := fmt.Sprintf("seed %d (%s) %s", seed, speciesID, c.name)
			if script.Duration <= script.WindowEnd+grace+tick {
				t.Fatalf("%s: script ends inside the grace; the late case cannot be tested", where)
			}
			tickToBiteTime(t, a, c.at(&script))
			at := a.biteTime()
			// Guard the test itself: the tick must sit where the case says.
			switch c.name {
			case "one tick before the window, inside the grace length":
				if !(at < script.WindowStart && at >= script.WindowStart-grace) {
					t.Fatalf("%s: test bug, t=%v window starts %v", where, at, script.WindowStart)
				}
			case "first tick after the window, inside the grace", "last tick of the grace":
				if !(at > script.WindowEnd-tick && at <= script.WindowEnd+grace) {
					t.Fatalf("%s: test bug, t=%v window ends %v", where, at, script.WindowEnd)
				}
			}
			a.Strike()
			ev := tk(a)
			if c.want == OutcomeNone {
				if ev.Kind != EventNone || a.phase != PhaseFighting {
					t.Errorf("%s: strike at %.3f s (window %.3f..%.3f) gave %+v in phase %v, want a hooked fish", where, at, script.WindowStart, script.WindowEnd, ev, a.phase)
				}
				continue
			}
			// A miss names the fish that let go, to its owner, and nothing else.
			want := Event{Kind: EventResult, Result: Result{Outcome: c.want, MissedSpeciesID: speciesID, Method: gamedata.MethodFloat}}
			if !reflect.DeepEqual(ev, want) || a.phase != PhaseIdle {
				t.Errorf("%s: strike at %.3f s (window %.3f..%.3f) gave %+v, want a bare %v naming %s", where, at, script.WindowStart, script.WindowEnd, ev, c.want, speciesID)
			}
		}
	}
	if len(seen) != 3 {
		t.Errorf("only these signals were tested: %v", seen)
	}
}

func TestBaitStolen(t *testing.T) {
	cfg := testConfig(t)
	for seed := uint32(1); seed <= 20; seed++ {
		a, _ := toBite(t, cfg, seed)
		duration := a.script.Duration
		var ev Event
		ticks := 0
		for a.phase == PhaseBiting {
			ev = tk(a)
			ticks++
		}
		want := Event{Kind: EventResult, Result: Result{Outcome: OutcomeBaitStolen, Method: gamedata.MethodFloat}}
		if !reflect.DeepEqual(ev, want) {
			t.Fatalf("seed %d: %+v, want a bare BAIT_STOLEN", seed, ev)
		}
		// It ends on the first tick past the end of the script.
		sec := float64(ticks) / testTickRate
		if !(sec > duration) || sec-1.0/testTickRate > duration {
			t.Errorf("seed %d: bait stolen after %.3f s, script lasts %.3f s", seed, sec, duration)
		}
	}
}

func TestFightStartAndSubSteps(t *testing.T) {
	data := loadData(t)
	cfg := testConfig(t)
	dt := 1 / float64(data.Fishing.StepHz)
	for seed := uint32(1); seed <= 10; seed++ {
		a, _ := toBite(t, cfg, seed)
		a.AdjustDrag(2)
		wantDrag := a.dragN
		tickToBiteTime(t, a, func(s float64) bool { return s >= a.script.WindowStart })
		a.Strike()
		// What the fight must start as: NewFight on the same rng state.
		rng := *a.rng.(*RNG)
		p := a.params()
		want := NewFight(p, a.weightKg, a.distanceM, &rng)
		want.DragN = wantDrag
		tk(a)
		if a.fight != want || *a.rng.(*RNG) != rng {
			t.Fatalf("seed %d: fight did not start as NewFight at the cast distance with the player's drag", seed)
		}
		if a.fight.D != a.distanceM || a.View().PhaseTicks != 0 || a.fight.Time != 0 {
			t.Errorf("seed %d: d %v (cast %v), view %+v", seed, a.fight.D, a.distanceM, a.View())
		}

		// One tick is exactly SubSteps fight steps with the input held.
		a.SetReeling(seed%2 == 0)
		for i := 0; i < 30 && a.phase == PhaseFighting; i++ {
			ref, refRng := a.fight, *a.rng.(*RNG)
			for k := 0; k < cfg.SubSteps() && ref.Phase == FightFighting; k++ {
				ref = StepFight(ref, FightInput{Reel: a.reeling}, dt, &refRng, p)
			}
			ev := tk(a)
			if ev.Kind == EventResult {
				break
			}
			if a.fight != ref || *a.rng.(*RNG) != refRng {
				t.Fatalf("seed %d tick %d: a tick is not %d held fight steps", seed, i, cfg.SubSteps())
			}
			if got, want := a.fight.Time, float64(a.phaseTicks*uint32(cfg.SubSteps()))*dt; math.Abs(got-want) > 1e-9 {
				t.Fatalf("seed %d: fight time %v after %d ticks, want %v", seed, got, a.phaseTicks, want)
			}
		}
	}
}

func TestDrag(t *testing.T) {
	cfg := testConfig(t)
	gear := cfg.gear
	a := NewAngler(cfg, NewRNG(5))
	if a.View().DragN != gear.InitialDragN {
		t.Fatalf("initial drag %v", a.View().DragN)
	}
	mustCast(t, a, 0.5)

	a.AdjustDrag(1)
	if got, want := a.View().DragN, gear.InitialDragN+gear.DragStepN; got != want {
		t.Errorf("one click: %v, want %v", got, want)
	}
	a.AdjustDrag(-1)
	a.AdjustDrag(0)
	if a.View().DragN != gear.InitialDragN {
		t.Errorf("back one click: %v", a.View().DragN)
	}
	// One call turns at most input.maxDragStepsPerMessage clicks. The
	// numbers are written out from the data files on purpose: 16 N initial
	// drag, 2 N per click, 5 clicks per call, 45 N maximum.
	if gear.InitialDragN != 16 || gear.DragStepN != 2 || gear.MaxDragN != 45 || cfg.MaxDragSteps() != 5 {
		t.Fatalf("data changed (initial %v, step %v, max %v, clicks %d); update the numbers in this test", gear.InitialDragN, gear.DragStepN, gear.MaxDragN, cfg.MaxDragSteps())
	}
	a.AdjustDrag(1 << 40)
	if got := a.View().DragN; got != 26 {
		t.Errorf("huge positive: %v, want 26 (16 + 5 clicks of 2)", got)
	}
	a.AdjustDrag(math.MinInt)
	if got := a.View().DragN; got != 16 {
		t.Errorf("huge negative: %v, want 16 (26 - 5 clicks of 2)", got)
	}
	a.AdjustDrag(6)
	if got := a.View().DragN; got != 26 {
		t.Errorf("six clicks: %v, want 26 (clamped to five)", got)
	}
	a.AdjustDrag(-5)
	// The setting stays in [0, maxDragN].
	for i := 0; i < 100; i++ {
		a.AdjustDrag(5)
	}
	if a.View().DragN != 45 {
		t.Errorf("top: %v, want 45", a.View().DragN)
	}
	for i := 0; i < 100; i++ {
		a.AdjustDrag(-5)
	}
	if a.View().DragN != 0 {
		t.Errorf("bottom: %v", a.View().DragN)
	}
	// The limit is read from the data, not built in.
	data := loadData(t)
	data.Fishing.MaxDragStepsPerMessage = 2
	two, err := NewConfig(data, testZone, testTickRate)
	if err != nil {
		t.Fatal(err)
	}
	b := NewAngler(two, NewRNG(1))
	mustCast(t, b, 0.5)
	b.AdjustDrag(40)
	if got := b.View().DragN; got != 20 {
		t.Errorf("with maxDragStepsPerMessage 2: %v, want 20", got)
	}
	a.AdjustDrag(5)
	a.AdjustDrag(5)
	a.AdjustDrag(3) // back to a known setting: 26

	// The setting survives the end of a cast and is used by the next fight.
	a.AdjustDrag(3)
	want := a.View().DragN
	a.Retrieve()
	if ev := tk(a); ev.Result.Outcome != OutcomeRetrieved {
		t.Fatalf("retrieve: %+v", ev)
	}
	if got := a.View().DragN; got != want {
		t.Errorf("drag after the cast ended: %v, want %v", got, want)
	}
	a.AdjustDrag(5) // idle: ignored
	if got := a.View().DragN; got != want {
		t.Errorf("drag changed while idle: %v", got)
	}
	mustCast(t, a, 0.5)
	if got := a.View().DragN; got != want {
		t.Errorf("drag after a new cast: %v, want %v", got, want)
	}

	// During a fight a change reaches the model on the next tick.
	f := toFight(t, cfg, 2)
	f.AdjustDrag(-2)
	want = f.View().DragN
	f.Tick()
	if f.phase == PhaseFighting && f.fight.DragN != want {
		t.Errorf("fight drag %v, want %v", f.fight.DragN, want)
	}
	// Reeling is forgotten when the cast ends; the drag is not.
	f.SetReeling(true)
	if !f.View().Reeling {
		t.Error("reeling flag not shown")
	}
	for f.phase == PhaseFighting {
		f.Tick()
	}
	if v := f.View(); v.Reeling || v.DragN != want {
		t.Errorf("after the fight: %+v, want drag %v and not reeling", v, want)
	}
}

func TestViewDuringFight(t *testing.T) {
	cfg := testConfig(t)
	yaw := 0.3
	sawPhi, sawThrash, sawBolt := false, false, false
	species := map[string]bool{}
	for seed := uint32(1); seed <= 12; seed++ {
		a := NewAngler(cfg, NewRNG(seed))
		if r := a.Cast(bankX, bankZ, yaw, 0.6, gamedata.MethodFloat); r != CastAccepted {
			t.Fatal(r)
		}
		// Outside a fight the fight fields are zero.
		for a.phase != PhaseBiting {
			tk(a)
			fightPart := a.View()
			fightPart.Phase, fightPart.PhaseTicks, fightPart.FloatX, fightPart.FloatZ, fightPart.DragN, fightPart.Reeling, fightPart.Method = 0, 0, 0, 0, 0, false, ""
			if fightPart != (View{}) {
				t.Fatalf("fight fields set in %v: %+v", a.phase, a.View())
			}
		}
		tickToBiteTime(t, a, func(s float64) bool { return s >= a.script.WindowStart })
		a.Strike()
		tk(a)
		species[a.species.ID] = true
		rest := 0
		for a.phase == PhaseFighting {
			// Reel carefully so the fight reaches the bank, where fish bolt.
			if a.View().Wearing {
				rest = 10
			} else if rest > 0 {
				rest--
			}
			a.SetReeling(rest == 0)
			if ev := tk(a); ev.Kind == EventResult {
				break
			}
			v, f := a.View(), a.fight
			// The fish is shown at origin + D·(sin, cos)(yaw + Phi) when that
			// is water, and moved onto the water otherwise (fishview.go).
			wantX := bankX + f.D*math.Sin(yaw+f.Phi)
			wantZ := bankZ + f.D*math.Cos(yaw+f.Phi)
			if cfg.world.InWater(wantX, wantZ) {
				if math.Abs(v.FishX-wantX) > 1e-9 || math.Abs(v.FishZ-wantZ) > 1e-9 {
					t.Fatalf("fish at (%v, %v), want (%v, %v)", v.FishX, v.FishZ, wantX, wantZ)
				}
			} else if !cfg.world.InWater(v.FishX, v.FishZ) {
				t.Fatalf("fish shown out of the water at (%v, %v)", v.FishX, v.FishZ)
			}
			if v.TensionN != f.Tension || v.BreakN != f.BreakN || v.LineOutM != f.LineOut || v.SpoolCapacityM != cfg.gear.SpoolCapacityM ||
				v.SlipSpeedMs != f.SlipSpeed || v.ReelSpeedMs != f.ReelSpeed || v.Wearing != f.Wearing || v.Exhausted != f.Exhausted ||
				v.DragN != f.DragN || v.Reeling != a.reeling || v.Phase != PhaseFighting || v.PhaseTicks != a.phaseTicks {
				t.Fatalf("view %+v does not match the fight %+v", v, f)
			}
			if v.Thrashing != (f.Behavior.Name == gamedata.BehaviorTell) {
				t.Fatalf("thrashing %v with behaviour %q", v.Thrashing, f.Behavior.Name)
			}
			sawThrash = sawThrash || v.Thrashing
			sawBolt = sawBolt || f.Behavior.Name == gamedata.BehaviorBolt
			sawPhi = sawPhi || f.Phi != 0
		}
	}
	if !sawPhi || !sawThrash || !sawBolt || len(species) != 3 {
		t.Errorf("the fights did not cover enough: sideways %v, thrash %v, bolt %v, species %v", sawPhi, sawThrash, sawBolt, species)
	}
}

// The public surface must not be able to carry what a client may not know.
func TestViewAndEventHideServerKnowledge(t *testing.T) {
	forbidden := []string{"stamina", "species", "weight", "window", "health", "awake", "behavior", "script", "duration", "wait"}
	check := func(typ reflect.Type, allow ...string) {
		for i := 0; i < typ.NumField(); i++ {
			name := strings.ToLower(typ.Field(i).Name)
		next:
			for _, bad := range forbidden {
				for _, ok := range allow {
					if name == ok {
						continue next
					}
				}
				if strings.Contains(name, bad) {
					t.Errorf("%s has a field named %s", typ.Name(), typ.Field(i).Name)
				}
			}
		}
	}
	check(reflect.TypeOf(View{}))
	check(reflect.TypeOf(Keyframe{}))
	check(reflect.TypeOf(Event{}))
	// A Result names the species and the weight, and a missed strike the
	// fish that let go, under the rules of checkResultVisibility.
	check(reflect.TypeOf(Result{}), "speciesid", "weightg", "missedspeciesid")

	// Two different fish behind the same cast look the same until the bite:
	// the view before the bite does not depend on what will bite.
	cfg := testConfig(t)
	a, b := NewAngler(cfg, NewRNG(1)), NewAngler(cfg, NewRNG(1))
	mustCast(t, a, 0.5)
	mustCast(t, b, 0.5)
	for a.phase != PhaseBiting {
		tk(a)
		tk(b)
	}
	// Same seed gives the same fish; swap b's for another species and
	// weight. Nothing in the view may change.
	other := cfg.species[0]
	if other == a.species {
		other = cfg.species[1]
	}
	b.species, b.weightKg = other, other.WeightKg[1]
	for i := 0; i < 5; i++ {
		tk(a)
		tk(b)
		if a.View() != b.View() {
			t.Fatalf("the view during a bite depends on the fish: %+v vs %+v", a.View(), b.View())
		}
	}
}

// playScripted drives one angler with commands from its own generator and
// records everything it shows.
func playScripted(cfg *Config, seed uint32, inputSeed uint32, ticks int) ([]Event, []View) {
	a := NewAngler(cfg, NewRNG(seed))
	input := NewRNG(inputSeed)
	events := make([]Event, 0, ticks)
	views := make([]View, 0, ticks)
	for i := 0; i < ticks; i++ {
		switch roll := input.Float64(); {
		case roll < 0.02:
			a.Cast(bankX, bankZ, input.Float64()-0.5, input.Float64(), gamedata.MethodFloat)
		case roll < 0.021:
			a.Retrieve()
		case roll < 0.05:
			a.SetReeling(input.Float64() < 0.7)
		case roll < 0.06:
			a.AdjustDrag(int(input.Float64()*9) - 4)
		}
		if a.phase == PhaseBiting && a.biteTime() >= a.script.WindowStart && input.Float64() < 0.2 {
			a.Strike()
		}
		events = append(events, tk(a))
		views = append(views, a.View())
	}
	return events, views
}

func TestAnglerIsDeterministic(t *testing.T) {
	cfg := testConfig(t)
	const ticks = 30 * 600
	e1, v1 := playScripted(cfg, 11, 99, ticks)
	e2, v2 := playScripted(cfg, 11, 99, ticks)
	if !reflect.DeepEqual(e1, e2) || !reflect.DeepEqual(v1, v2) {
		t.Fatal("the same seed and calls gave different events or views")
	}
	results, bites, fighting := 0, 0, 0
	for i, ev := range e1 {
		if ev.Kind == EventResult {
			results++
		}
		if v1[i].Phase == PhaseBiting && v1[i].PhaseTicks == 0 {
			bites++
		}
		if v1[i].Phase == PhaseFighting {
			fighting++
		}
	}
	if results < 3 || bites < 2 || fighting < 100 {
		t.Errorf("the scripted session was too quiet to prove anything: %d results, %d bites, %d fighting ticks", results, bites, fighting)
	}
	e3, v3 := playScripted(cfg, 12, 99, ticks)
	if reflect.DeepEqual(e1, e3) && reflect.DeepEqual(v1, v3) {
		t.Error("a different seed gave the same session")
	}
	// A second config from the same data behaves the same: nothing hides in
	// the config.
	e4, v4 := playScripted(testConfig(t), 11, 99, ticks)
	if !reflect.DeepEqual(e1, e4) || !reflect.DeepEqual(v1, v4) {
		t.Error("a fresh config changed the session")
	}
}

// Fuzzed commands, including hostile values, never leave the angler in a bad
// state or let a non-finite number into a view or an event.
func TestAnglerFuzzStaysSane(t *testing.T) {
	cfg := testConfig(t)
	odd := []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e308, -1e308, 0, 0.5, 1, -1, 3, 1e-320}
	oddSteps := []int{0, 1, -1, 3, -3, math.MaxInt, math.MinInt, 1 << 31, -(1 << 31)}
	for seed := uint32(1); seed <= 40; seed++ {
		a := NewAngler(cfg, NewRNG(seed))
		input := NewRNG(seed + 5000)
		pick := func() float64 { return odd[int(input.Float64()*float64(len(odd)))] }
		for i := 0; i < 30*240; i++ {
			switch roll := input.Float64(); {
			case roll < 0.03:
				a.Cast(bankX, bankZ, input.Float64()-0.5, input.Float64(), gamedata.MethodFloat)
			case roll < 0.04:
				a.Cast(pick(), pick(), pick(), pick(), gamedata.MethodFloat)
			case roll < 0.045:
				a.Retrieve()
			case roll < 0.08:
				a.SetReeling(input.Float64() < 0.5)
			case roll < 0.12:
				a.AdjustDrag(oddSteps[int(input.Float64()*float64(len(oddSteps)))])
			case roll < 0.125:
				a.Strike()
			}
			if a.phase == PhaseBiting && a.biteTime() >= a.script.WindowStart && input.Float64() < 0.3 {
				a.Strike()
			}
			ev := tk(a)
			v := a.View()
			rv := reflect.ValueOf(v)
			for f := 0; f < rv.NumField(); f++ {
				if rv.Field(f).Kind() == reflect.Float64 && !finite(rv.Field(f).Float()) {
					t.Fatalf("seed %d tick %d: view.%s = %v", seed, i, rv.Type().Field(f).Name, rv.Field(f).Float())
				}
			}
			if v.DragN < 0 || v.DragN > cfg.gear.MaxDragN {
				t.Fatalf("seed %d: drag %v", seed, v.DragN)
			}
			if v.Phase == PhaseFighting {
				assertSane(t, "angler fight", a.fight, a.params())
			} else if v.Phase != PhaseIdle && !cfg.world.InWater(v.FloatX, v.FloatZ) {
				t.Fatalf("seed %d: float out of the water at (%v, %v)", seed, v.FloatX, v.FloatZ)
			}
			if !finite(v.FloatDy) || !finite(v.FloatDx) || !finite(v.FloatTilt) {
				t.Fatalf("seed %d: bad float pose %+v", seed, v)
			}
			if ev.Kind == EventResult && v.Phase != PhaseIdle {
				t.Fatalf("seed %d: result without returning to idle", seed)
			}
		}
	}
}

// checkResultVisibility enforces what a Result may reveal for its outcome.
func checkResultVisibility(t *testing.T, where string, r Result, sp *gamedata.Species, weightKg float64) {
	t.Helper()
	hooked := r.Outcome == OutcomeLanded || r.Outcome == OutcomeLineBreak || r.Outcome == OutcomeHookLost || r.Outcome == OutcomeAbandoned
	switch {
	case hooked && (sp == nil || r.SpeciesID != sp.ID):
		t.Errorf("%s: %v names species %q", where, r.Outcome, r.SpeciesID)
	case !hooked && r.SpeciesID != "":
		t.Errorf("%s: %v leaks species %q", where, r.Outcome, r.SpeciesID)
	}
	// Only a strike that missed names the fish that let go, and only that
	// fish (docs/design/phase-6-snakehead.md section 1).
	missed := r.Outcome == OutcomeMissEarly || r.Outcome == OutcomeMissLate
	switch {
	case missed && (sp == nil || r.MissedSpeciesID != sp.ID):
		t.Errorf("%s: %v names missed species %q", where, r.Outcome, r.MissedSpeciesID)
	case !missed && r.MissedSpeciesID != "":
		t.Errorf("%s: %v leaks missed species %q", where, r.Outcome, r.MissedSpeciesID)
	}
	if r.Outcome == OutcomeLanded {
		if want := uint32(math.Round(weightKg * 1000)); r.WeightG != want || want == 0 {
			t.Errorf("%s: landed weight %d g, want %d", where, r.WeightG, want)
		}
	} else if r.WeightG != 0 {
		t.Errorf("%s: %v leaks weight %d g", where, r.Outcome, r.WeightG)
	}
	if (r.Outcome == OutcomeLineBreak) != (r.BreakCause != BreakNone) {
		t.Errorf("%s: %v with break cause %q", where, r.Outcome, r.BreakCause)
	}
	if hooked != (r.FightTicks > 0) {
		t.Errorf("%s: %v with %d fight ticks", where, r.Outcome, r.FightTicks)
	}
	if r.Outcome == OutcomeNone {
		t.Errorf("%s: result without an outcome", where)
	}
}

// Simulated players. They see only the View, like a client; the test harness
// alone uses server knowledge, to strike inside the window.
type fightPolicy struct {
	name string
	// act sets the reel for this tick from what the player can see.
	act func(a *Angler, v View, memory *int)
}

var fightPolicies = []fightPolicy{
	// Reels, and backs off for a third of a second whenever the HUD shows
	// the line wearing (the fish is taking line against the reel).
	{"reel unless the fish takes line", func(a *Angler, v View, rest *int) {
		if v.Wearing {
			*rest = testTickRate / 3
		} else if *rest > 0 {
			*rest--
		}
		a.SetReeling(*rest == 0)
	}},
	{"always reel", func(a *Angler, v View, _ *int) { a.SetReeling(true) }},
	{"never reel", func(a *Angler, v View, _ *int) { a.SetReeling(false) }},
}

type outcomeRow struct {
	hooked, landed, lineBreak, hookLost, unfinished int
	causes                                          map[BreakCause]int
	fightTicks                                      uint64
}

func TestOutcomesOverManyCasts(t *testing.T) {
	cfg := testConfig(t)
	const casts = 240
	// A fight that is still running after this long is reported, not hidden.
	const fightCapTicks = 30 * 60 * 30
	table := map[string]map[string]*outcomeRow{}
	for _, policy := range fightPolicies {
		rows := map[string]*outcomeRow{}
		table[policy.name] = rows
		for seed := uint32(1); seed <= casts; seed++ {
			a, _ := toBite(t, cfg, seed)
			sp, weight := a.species, a.weightKg
			row := rows[sp.ID]
			if row == nil {
				row = &outcomeRow{causes: map[BreakCause]int{}}
				rows[sp.ID] = row
			}
			tickToBiteTime(t, a, func(s float64) bool { return s >= a.script.WindowStart })
			a.Strike()
			if ev := tk(a); ev.Kind != EventNone || a.phase != PhaseFighting {
				t.Fatalf("seed %d: strike in the window did not hook", seed)
			}
			row.hooked++
			memory := 0
			var result *Result
			for tick := 1; tick <= fightCapTicks; tick++ {
				policy.act(a, a.View(), &memory)
				if ev := tk(a); ev.Kind == EventResult {
					result = &ev.Result
					if int(result.FightTicks) != tick {
						t.Fatalf("seed %d: fight took %d ticks, result says %d", seed, tick, result.FightTicks)
					}
					break
				}
			}
			if result == nil {
				row.unfinished++
				continue
			}
			checkResultVisibility(t, fmt.Sprintf("%s seed %d", policy.name, seed), *result, sp, weight)
			row.fightTicks += uint64(result.FightTicks)
			switch result.Outcome {
			case OutcomeLanded:
				row.landed++
			case OutcomeLineBreak:
				row.lineBreak++
				row.causes[result.BreakCause]++
			case OutcomeHookLost:
				row.hookLost++
			default:
				t.Fatalf("seed %d: a fight ended with %v", seed, result.Outcome)
			}
		}
	}

	t.Logf("%-32s %-12s %6s %6s %6s %6s %6s %9s  %s", "player", "species", "hooked", "landed", "break", "lost", "open", "mean s", "break causes")
	for _, policy := range fightPolicies {
		for _, sp := range cfg.species {
			row := table[policy.name][sp.ID]
			if row == nil || row.hooked < 20 {
				t.Fatalf("%s: too few %s hooked to judge", policy.name, sp.ID)
			}
			done := row.hooked - row.unfinished
			mean := 0.0
			if done > 0 {
				mean = float64(row.fightTicks) / float64(done) / testTickRate
			}
			causes := ""
			for _, c := range []BreakCause{BreakOverload, BreakWorn, BreakSpool} {
				if n := row.causes[c]; n > 0 {
					causes += fmt.Sprintf("%s=%d ", c, n)
				}
			}
			t.Logf("%-32s %-12s %6d %6d %6d %6d %6d %9.1f  %s", policy.name, sp.ID, row.hooked, row.landed, row.lineBreak, row.hookLost, row.unfinished, mean, causes)

			share := float64(row.landed) / float64(row.hooked)
			switch policy.name {
			case "reel unless the fish takes line":
				if share < 0.7 {
					t.Errorf("a careful player lands only %.0f%% of %s", 100*share, sp.ID)
				}
				if row.unfinished != 0 {
					t.Errorf("%d careful %s fights never ended", row.unfinished, sp.ID)
				}
			case "never reel":
				if row.landed != 0 {
					t.Errorf("a player who never reels landed %d %s", row.landed, sp.ID)
				}
			}
		}
	}
	// Holding the reel down against the carps must cost fish: that is the
	// lesson the wear mechanic teaches.
	for _, id := range []string{"common_carp", "grass_carp"} {
		careful, careless := table["reel unless the fish takes line"][id], table["always reel"][id]
		if !(careless.lineBreak > careless.hooked/3) || !(careless.landed < careful.landed) {
			t.Errorf("%s: always reeling breaks %d of %d and lands %d (careful lands %d)", id, careless.lineBreak, careless.hooked, careless.landed, careful.landed)
		}
		if careless.causes[BreakWorn] != careless.lineBreak {
			t.Errorf("%s: expected every break from always reeling to be a worn line: %v", id, careless.causes)
		}
	}
	if tilapia := table["always reel"]["tilapia"]; tilapia.landed != tilapia.hooked {
		t.Errorf("tilapia should forgive always reeling: %d of %d landed", tilapia.landed, tilapia.hooked)
	}
}

// Every miss, steal and retrieve over many casts: nothing about the fish
// leaks, and the angler always ends idle.
func TestResultsNeverLeakWithoutAHook(t *testing.T) {
	cfg := testConfig(t)
	counts := map[Outcome]int{}
	for seed := uint32(1); seed <= 150; seed++ {
		a, _ := toBite(t, cfg, seed)
		sp, weight := a.species, a.weightKg
		script := a.script
		var ev Event
		switch seed % 5 {
		case 0: // too early
			a.Strike()
			ev = tk(a)
		case 1: // too late
			tickToBiteTime(t, a, func(s float64) bool { return s > script.WindowEnd+cfg.fishing.StrikeGraceS })
			a.Strike()
			ev = tk(a)
		case 2: // never
			for ev.Kind == EventNone {
				ev = tk(a)
			}
		case 3: // gives up
			a.Retrieve()
			ev = tk(a)
		case 4: // hooks it, then lets the line go slack
			tickToBiteTime(t, a, func(s float64) bool { return s >= script.WindowStart })
			a.Strike()
			for i := 0; ev.Kind == EventNone && i < 30*1800; i++ {
				ev = tk(a)
			}
		}
		if ev.Kind != EventResult {
			t.Fatalf("seed %d: no result: %+v", seed, ev)
		}
		counts[ev.Result.Outcome]++
		checkResultVisibility(t, fmt.Sprintf("seed %d", seed), ev.Result, sp, weight)
		if a.species != nil || a.weightKg != 0 || len(a.script.Keys) != 0 || a.fight != (Fight{}) || a.View() != (View{DragN: a.dragN}) {
			t.Fatalf("seed %d: the angler kept something of the fish after %v", seed, ev.Result.Outcome)
		}
	}
	for _, o := range []Outcome{OutcomeMissEarly, OutcomeMissLate, OutcomeBaitStolen, OutcomeRetrieved, OutcomeHookLost} {
		if counts[o] < 10 {
			t.Errorf("only %d %v results; the test did not cover it", counts[o], o)
		}
	}
	t.Logf("outcomes: %v", counts)
}

// The bite script leaves the angler only as the pose of the current tick.
func TestViewShowsOnlyTheCurrentPose(t *testing.T) {
	// An Event cannot carry keyframes or anything else about the future.
	ev := reflect.TypeOf(Event{})
	if ev.NumField() != 2 || ev.Field(0).Name != "Kind" || ev.Field(1).Name != "Result" {
		t.Fatalf("Event has fields beyond Kind and Result: %v", ev)
	}
	// Nothing in a View is a list, a pointer or a nested value: it is one
	// moment in time.
	view := reflect.TypeOf(View{})
	for i := 0; i < view.NumField(); i++ {
		switch view.Field(i).Type.Kind() {
		case reflect.Float64, reflect.Bool, reflect.Uint32, reflect.Uint8:
		case reflect.String:
			// The method of the cast, chosen by the player; nothing else.
			if view.Field(i).Name != "Method" {
				t.Errorf("View.%s is a string; only the method may be", view.Field(i).Name)
			}
		default:
			t.Errorf("View.%s is a %v; a view may hold plain scalars only", view.Field(i).Name, view.Field(i).Type)
		}
	}

	cfg := testConfig(t)
	kinds := map[gamedata.BiteKind]int{}
	moved := 0
	for seed := uint32(1); seed <= 40; seed++ {
		a := NewAngler(cfg, NewRNG(seed))
		mustCast(t, a, 0.5)
		for a.phase != PhaseBiting {
			tk(a)
			if v := a.View(); v.FloatDy != 0 || v.FloatDx != 0 || v.FloatTilt != 0 {
				t.Fatalf("seed %d: float pose %+v before the bite", seed, v)
			}
		}
		kinds[a.species.Bite.Kind]++
		script := a.script
		for a.phase == PhaseBiting {
			v := a.View()
			want := script.PoseAt(float64(v.PhaseTicks) / testTickRate)
			if v.FloatDy != want.Dy || v.FloatDx != want.Dx || v.FloatTilt != want.Tilt {
				t.Fatalf("seed %d, bite tick %d: pose (%v, %v, %v), want the script at this tick %+v", seed, v.PhaseTicks, v.FloatDy, v.FloatDx, v.FloatTilt, want)
			}
			if want != (FloatPose{}) {
				moved++
			}
			tk(a)
		}
		if v := a.View(); v.FloatDy != 0 || v.FloatDx != 0 || v.FloatTilt != 0 {
			t.Fatalf("seed %d: float pose %+v after the bite", seed, v)
		}
	}
	if len(kinds) != 3 || moved == 0 {
		t.Fatalf("test covered signals %v with %d moving ticks", kinds, moved)
	}
	// In a fight the pose is zero too, on every tick of it.
	for seed := uint32(1); seed <= 6; seed++ {
		a := toFight(t, cfg, seed)
		for i := 0; i < 120 && a.phase == PhaseFighting; i++ {
			if v := a.View(); v.FloatDy != 0 || v.FloatDx != 0 || v.FloatTilt != 0 {
				t.Fatalf("seed %d: float pose %+v on fight tick %d", seed, v, i)
			}
			tk(a)
		}
	}
}

func TestSecureRand(t *testing.T) {
	a, b := NewSecureRand(), NewSecureRand()
	same := 0
	for i := 0; i < 1000; i++ {
		x, y := a.Float64(), b.Float64()
		if x < 0 || x >= 1 || y < 0 || y >= 1 {
			t.Fatalf("value outside [0, 1): %v %v", x, y)
		}
		if x == y {
			same++
		}
	}
	if same > 2 {
		t.Fatalf("two secure streams agree on %d of 1000 values", same)
	}
	// It is not mulberry32 under another name.
	if _, ok := NewSecureRand().(*RNG); ok {
		t.Fatal("NewSecureRand returned the 32-bit generator")
	}
	// A fixed key gives a fixed stream; another key another stream.
	k1, k2 := [32]byte{1}, [32]byte{2}
	x, y, z := NewChaCha8Rand(k1), NewChaCha8Rand(k1), NewChaCha8Rand(k2)
	diff := 0
	for i := 0; i < 100; i++ {
		v := x.Float64()
		if v != y.Float64() {
			t.Fatal("the same key gave different streams")
		}
		if v != z.Float64() {
			diff++
		}
	}
	if diff < 98 {
		t.Fatalf("different keys gave nearly the same stream (%d of 100 differ)", diff)
	}
}

// reactiveStrike is a bot that can only react: it sees the float's pose of
// the current tick and decides whether to strike now.
//
//   - the float lies flat (tilt >= 0.9);
//   - the float leans while being pulled down (tilt >= 0.3 and below rest);
//   - the float is clearly under water (deeper than 7 cm; nibbles and touches
//     are shallower).
func reactiveStrike(v View) bool {
	return v.FloatTilt >= 0.9 || (v.FloatTilt >= 0.3 && v.FloatDy < 0) || v.FloatDy <= -0.07
}

// playReactive runs anglers on a given stream until the bite and lets the
// reactive bot strike, the strike taking effect `delay` ticks after the pose
// that triggered it. It returns the species and whether the fish was hooked.
func playReactive(t testing.TB, cfg *Config, rng Rand, delay int) (string, Outcome) {
	a := NewAngler(cfg, rng)
	mustCast(t, a, 0.5)
	for a.phase != PhaseBiting {
		tk(a)
	}
	species := a.species.ID
	countdown := -1
	for {
		if countdown < 0 && reactiveStrike(a.View()) {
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
			return species, OutcomeNone // hooked
		}
	}
}

// TestReactiveBotHookRates measures how often a bot that only reacts to the
// current pose hooks each species, at several reaction delays. It is the
// honest measure of how readable each signal is now that nothing is sent
// ahead of time.
func TestReactiveBotHookRates(t *testing.T) {
	cfg := testConfig(t)
	const casts = 3000
	type row struct{ bites, hooked, early, late, stolen int }
	// Delays in ticks at 30 Hz: 1 is the fastest any client can be (the
	// strike is applied in the tick after it arrives); 6 is 200 ms; 9 is
	// 300 ms; 21 and 30 (0.7 s, 1 s) are slower than an attentive human.
	delays := []int{1, 3, 6, 9, 15, 21, 30}
	t.Logf("%-8s %-12s %6s %7s %6s %6s %6s", "delay", "species", "bites", "hooked", "early", "late", "stolen")
	for _, delay := range delays {
		rows := map[string]*row{}
		key := [32]byte{byte(delay), 7}
		rng := NewChaCha8Rand(key) // one stream reused: the casts are independent draws
		for i := 0; i < casts; i++ {
			species, outcome := playReactive(t, cfg, rng, delay)
			r := rows[species]
			if r == nil {
				r = &row{}
				rows[species] = r
			}
			r.bites++
			switch outcome {
			case OutcomeNone:
				r.hooked++
			case OutcomeMissEarly:
				r.early++
			case OutcomeMissLate:
				r.late++
			case OutcomeBaitStolen:
				r.stolen++
			default:
				t.Fatalf("unexpected outcome %v", outcome)
			}
		}
		for _, sp := range cfg.species {
			r := rows[sp.ID]
			if r == nil || r.bites < 50 {
				t.Fatalf("delay %d: too few %s bites to judge", delay, sp.ID)
			}
			t.Logf("%-8s %-12s %6d %6.1f%% %6d %6d %6d", fmt.Sprintf("%d ticks", delay), sp.ID, r.bites, 100*float64(r.hooked)/float64(r.bites), r.early, r.late, r.stolen)
			// A bot reacting as fast as the protocol allows must be able to
			// hook every species most of the time: the signal is readable.
			if delay == 1 && float64(r.hooked) < 0.9*float64(r.bites) {
				t.Errorf("an instant reaction hooks only %d of %d %s", r.hooked, r.bites, sp.ID)
			}
		}
	}
}

// TestAnglerOnSecureStream: the angler behaves on the production stream as
// on the reference one: deterministic for a fixed key, sane for random keys.
func TestAnglerOnSecureStream(t *testing.T) {
	cfg := testConfig(t)
	play := func(rng Rand, inputSeed uint32, ticks int) ([]Event, []View) {
		a := NewAngler(cfg, rng)
		input := NewRNG(inputSeed)
		var events []Event
		var views []View
		for i := 0; i < ticks; i++ {
			switch int(input.Float64() * 40) {
			case 0:
				a.Cast(0, 6, 0, input.Float64(), gamedata.MethodFloat)
			case 1:
				a.Strike()
			case 2:
				a.SetReeling(input.Float64() < 0.7)
			case 3:
				a.AdjustDrag(int(input.Float64()*7) - 3)
			}
			ev := tk(a)
			v := a.View()
			for _, f := range []float64{v.FloatX, v.FloatZ, v.DragN, v.FloatDy, v.FloatDx, v.FloatTilt, v.FishX, v.FishZ, v.TensionN, v.BreakN, v.LineOutM, v.SlipSpeedMs, v.ReelSpeedMs} {
				if !finite(f) {
					t.Fatalf("tick %d: non-finite value in view %+v", i, v)
				}
			}
			if v.Phase == PhaseFighting {
				assertSane(t, "secure stream fight", a.fight, a.params())
			}
			events = append(events, ev)
			views = append(views, v)
		}
		return events, views
	}
	key := [32]byte{9, 9, 9}
	e1, v1 := play(NewChaCha8Rand(key), 5, 20000)
	e2, v2 := play(NewChaCha8Rand(key), 5, 20000)
	if !reflect.DeepEqual(e1, e2) || !reflect.DeepEqual(v1, v2) {
		t.Fatal("the same ChaCha8 key and inputs gave different games")
	}
	results := 0
	for _, ev := range e1 {
		if ev.Kind == EventResult {
			results++
		}
	}
	if results < 3 {
		t.Fatalf("only %d results in 20000 ticks; the run exercised too little", results)
	}
	for i := uint32(0); i < 6; i++ {
		play(NewSecureRand(), 100+i, 20000)
	}
}

// ---- timing boundaries and small rules, pinned at the exact tick

// bitingAngler returns an angler in the middle of a bite with a script the
// test wrote itself, so every boundary is known exactly.
func bitingAngler(t *testing.T, cfg *Config, script BiteScript) *Angler {
	t.Helper()
	a, _ := toBite(t, cfg, 1)
	a.script = script
	return a
}

func TestBaitStolenBoundary(t *testing.T) {
	cfg := testConfig(t)
	// A script exactly one second long: bite time 1.0 is tick 30 and is
	// still part of the bite; the bait is gone on the first tick after.
	a := bitingAngler(t, cfg, BiteScript{Keys: []Keyframe{{}, {T: 1}}, WindowStart: 0.4, WindowEnd: 0.6, Duration: 1})
	for tick := 1; tick <= testTickRate; tick++ {
		if ev := tk(a); ev.Kind != EventNone || a.phase != PhaseBiting {
			t.Fatalf("tick %d of a %d-tick script: bite ended early with %+v", tick, testTickRate, ev)
		}
	}
	if ev := tk(a); ev.Result.Outcome != OutcomeBaitStolen {
		t.Fatalf("tick %d: %+v, want BAIT_STOLEN", testTickRate+1, ev)
	}
}

func TestStrikeGraceBoundary(t *testing.T) {
	cfg := testConfig(t)
	grace := cfg.fishing.StrikeGraceS
	script := BiteScript{Keys: []Keyframe{{}, {T: 3}}, WindowStart: 0.5, WindowEnd: 1, Duration: 3}
	// The last tick inside window + grace, computed the way the angler does.
	last := 0
	for float64(last+1)/testTickRate <= script.WindowEnd+grace {
		last++
	}
	if grace <= 0 || float64(last)/testTickRate != script.WindowEnd+grace {
		t.Fatalf("test needs the grace (%v s) to end exactly on a tick; it ends between ticks %d and %d", grace, last, last+1)
	}
	strikeAt := func(tick int) *Angler {
		a := bitingAngler(t, cfg, script)
		for a.phaseTicks < uint32(tick) {
			tk(a)
		}
		a.Strike()
		return a
	}
	// Exactly at the end of the grace: hooked.
	a := strikeAt(last)
	if ev := tk(a); ev.Kind != EventNone || a.phase != PhaseFighting {
		t.Fatalf("strike at tick %d (window end + grace exactly): %+v in %v, want a hooked fish", last, ev, a.phase)
	}
	// One tick later: late.
	a = strikeAt(last + 1)
	if ev := tk(a); ev.Result.Outcome != OutcomeMissLate {
		t.Fatalf("strike at tick %d: %+v, want MISS_LATE", last+1, ev)
	}
	// The grace is not given at the start: one tick before the window is early.
	first := int(math.Ceil(script.WindowStart * testTickRate))
	a = strikeAt(first - 1)
	if ev := tk(a); ev.Result.Outcome != OutcomeMissEarly {
		t.Fatalf("strike at tick %d: %+v, want MISS_EARLY", first-1, ev)
	}
	a = strikeAt(first)
	if ev := tk(a); ev.Kind != EventNone || a.phase != PhaseFighting {
		t.Fatalf("strike at tick %d (window start): %+v, want a hooked fish", first, ev)
	}
}

func TestLeadInComesFromData(t *testing.T) {
	for _, leadIn := range []float64{0.3, 1.25} {
		data := loadData(t)
		data.Fishing.BiteLeadInS = leadIn
		cfg, err := NewConfig(data, testZone, testTickRate)
		if err != nil {
			t.Fatal(err)
		}
		for seed := uint32(1); seed <= 12; seed++ {
			a, _ := toBite(t, cfg, seed)
			// Nothing moves before the lead-in is over.
			if a.script.Keys[0] != (Keyframe{}) || a.script.Keys[1].T != leadIn {
				t.Fatalf("lead-in %v, seed %d: first keys %+v", leadIn, seed, a.script.Keys[:2])
			}
			for float64(a.phaseTicks+1)/testTickRate <= leadIn {
				if v := a.View(); v.FloatDy != 0 || v.FloatDx != 0 || v.FloatTilt != 0 {
					t.Fatalf("lead-in %v, seed %d: float moved at bite tick %d", leadIn, seed, a.phaseTicks)
				}
				tk(a)
			}
		}
	}
}

func TestSettleComesFromData(t *testing.T) {
	data := loadData(t)
	data.Fishing.SettleS = 0.25
	cfg, err := NewConfig(data, testZone, testTickRate)
	if err != nil {
		t.Fatal(err)
	}
	for seed := uint32(1); seed <= 12; seed++ {
		a, _ := toBite(t, cfg, seed)
		if got := a.script.Duration - a.script.WindowEnd; math.Abs(got-0.25) > 1e-12 {
			t.Fatalf("seed %d: the float settles for %v s after the take, want 0.25", seed, got)
		}
	}
}

// TestStrikeBeatsRetrieveInTheSameTick: both arriving in one tick during a
// bite, the strike is judged and the retrieve is dropped.
func TestStrikeBeatsRetrieveInTheSameTick(t *testing.T) {
	cfg := testConfig(t)
	for _, order := range []string{"strike first", "retrieve first"} {
		press := func(a *Angler) {
			if order == "strike first" {
				a.Strike()
				a.Retrieve()
			} else {
				a.Retrieve()
				a.Strike()
			}
		}
		// In the window: the fish is hooked, the cast is not thrown away.
		a, _ := toBite(t, cfg, 4)
		tickToBiteTime(t, a, func(s float64) bool { return s >= a.script.WindowStart })
		press(a)
		if ev := tk(a); ev.Kind != EventNone || a.phase != PhaseFighting {
			t.Fatalf("%s, in the window: %+v in %v, want a hooked fish", order, ev, a.phase)
		}
		// Before the window: a miss, not a quiet retrieve.
		a, _ = toBite(t, cfg, 4)
		press(a)
		if ev := tk(a); ev.Result.Outcome != OutcomeMissEarly {
			t.Fatalf("%s, before the window: %+v, want MISS_EARLY", order, ev)
		}
		// And the dropped retrieve does not linger into the next cast.
		mustCast(t, a, 0.5)
		if ev := tk(a); ev.Kind != EventNone || a.phase != PhaseCasting {
			t.Fatalf("%s: a command from the previous cast ended the next one: %+v", order, ev)
		}
	}
}

// TestReelingDoesNotCarryOver: the reel flag is cleared when a cast ends, so
// a fight never starts with the handle already turning.
func TestReelingDoesNotCarryOver(t *testing.T) {
	cfg := testConfig(t)
	// Ended by a retrieve.
	a := NewAngler(cfg, NewRNG(6))
	mustCast(t, a, 0.5)
	a.SetReeling(true)
	if !a.View().Reeling {
		t.Fatal("reel flag not shown while fishing")
	}
	a.Retrieve()
	tk(a)
	if a.reeling {
		t.Fatal("reel flag survived the end of the cast")
	}
	a.SetReeling(true) // idle: ignored
	if a.reeling {
		t.Fatal("reel flag set while idle")
	}
	mustCast(t, a, 0.5)
	if a.View().Reeling {
		t.Fatal("a new cast starts with the reel flag set")
	}

	// Ended by a fight: reel through it, then hook the next fish and let go.
	for seed := uint32(1); seed <= 5; seed++ {
		a := toFight(t, cfg, seed)
		a.SetReeling(true)
		for i := 0; a.phase == PhaseFighting; i++ {
			tk(a)
		}
		if a.reeling {
			t.Fatalf("seed %d: reel flag survived the fight", seed)
		}
		mustCast(t, a, 0.5)
		tickUntil(t, a, PhaseBiting)
		tickToBiteTime(t, a, func(s float64) bool { return s >= a.script.WindowStart })
		a.Strike()
		tk(a)
		if a.phase != PhaseFighting {
			t.Fatalf("seed %d: second fish not hooked", seed)
		}
		for i := 0; i < 20 && a.phase == PhaseFighting; i++ {
			tk(a)
			if v := a.View(); v.Reeling || v.ReelSpeedMs != 0 {
				t.Fatalf("seed %d: the second fight reels by itself: %+v", seed, v)
			}
		}
	}
}

// TestFightTimeLimit: the fight model has states that never end. An exhausted
// heavy grass carp that nobody reels in holds the line just taut for ever;
// limits.maxFightS turns that into a lost fish.
func TestFightTimeLimit(t *testing.T) {
	cfg := testConfig(t)
	limit := cfg.MaxFightTicks()
	if want := uint32(math.Ceil(cfg.fishing.MaxFightS * testTickRate)); limit != want || limit < 60*testTickRate {
		t.Fatalf("MaxFightTicks = %d, want %d", limit, want)
	}
	found := 0
	for seed := uint32(1); seed <= 600 && found < 3; seed++ {
		a, _ := toBite(t, cfg, seed)
		if a.species.ID != "grass_carp" || a.weightKg < 5.3 {
			continue
		}
		tickToBiteTime(t, a, func(s float64) bool { return s >= a.script.WindowStart })
		a.Strike()
		tk(a)
		// Never reel. Run to one tick before the limit.
		var early *Event
		for a.phaseTicks < limit-1 {
			if ev := tk(a); ev.Kind == EventResult {
				early = &ev
				break
			}
		}
		if early != nil {
			continue // this one got away by itself
		}
		found++
		if a.phase != PhaseFighting {
			t.Fatalf("seed %d: not fighting one tick before the limit", seed)
		}
		ev := tk(a)
		if ev.Kind != EventResult || ev.Result.Outcome != OutcomeHookLost || ev.Result.FightTicks != limit {
			t.Fatalf("seed %d: at the limit got %+v, want HOOK_LOST after %d ticks", seed, ev, limit)
		}
		if ev.Result.SpeciesID != "grass_carp" || ev.Result.WeightG != 0 || ev.Result.BreakCause != BreakNone {
			t.Fatalf("seed %d: result of a timed-out fight: %+v", seed, ev.Result)
		}
		if a.phase != PhaseIdle || a.View() != (View{DragN: a.dragN}) {
			t.Fatalf("seed %d: angler not idle after the limit: %+v", seed, a.View())
		}
	}
	if found == 0 {
		t.Fatal("no heavy grass carp was still on the line at the limit; the reproduced case is gone, review the test")
	}

	// The limit comes from the data.
	data := loadData(t)
	data.Fishing.MaxFightS = 60
	short, err := NewConfig(data, testZone, testTickRate)
	if err != nil {
		t.Fatal(err)
	}
	if short.MaxFightTicks() != 60*testTickRate {
		t.Fatalf("MaxFightTicks with maxFightS 60 = %d", short.MaxFightTicks())
	}

	// A fight that is played is nowhere near the limit.
	longest := uint32(0)
	for seed := uint32(1); seed <= 120; seed++ {
		a := toFight(t, cfg, seed)
		rest := 0
		for a.phase == PhaseFighting {
			fightPolicies[0].act(a, a.View(), &rest)
			if ev := tk(a); ev.Kind == EventResult && ev.Result.FightTicks > longest {
				longest = ev.Result.FightTicks
			}
		}
	}
	if longest == 0 || longest > limit/2 {
		t.Fatalf("the longest played fight took %d ticks; the limit of %d must not come near real play", longest, limit)
	}
	t.Logf("longest fight of a careful player over 120 casts: %.0f s; limit %.0f s", float64(longest)/testTickRate, cfg.fishing.MaxFightS)
}

// TestCastCooldown pins the minimum spacing between casts at the exact tick.
func TestCastCooldown(t *testing.T) {
	cfg := testConfig(t)
	n := cfg.CooldownTicks()
	if want := uint32(math.Ceil(cfg.fishing.CastCooldownS * testTickRate)); n != want || n < 2 {
		t.Fatalf("CooldownTicks = %d, want %d (and at least 2 for this test)", n, want)
	}
	tryCast := func(a *Angler) CastResult { return a.Cast(bankX, bankZ, 0, 0.5, gamedata.MethodFloat) }

	// The first cast of an angler is not delayed.
	a := NewAngler(cfg, NewRNG(1))
	if a.CastCooldown() != 0 || tryCast(a) != CastAccepted {
		t.Fatal("the first cast was delayed")
	}
	// End it in tick R (the Tick below). Ticks R+1 .. R+n-1 refuse a cast;
	// tick R+n accepts it. A cast is applied before the tick's Tick.
	a.Retrieve()
	if ev := tk(a); ev.Result.Outcome != OutcomeRetrieved {
		t.Fatalf("retrieve: %+v", ev)
	}
	for k := uint32(1); k < n; k++ {
		if got := tryCast(a); got != CastTooSoon {
			t.Fatalf("cast in tick R+%d: %v, want CastTooSoon (cooldown %d ticks)", k, got, n)
		}
		if left := a.CastCooldown(); left != n-k {
			t.Fatalf("tick R+%d: CastCooldown = %d, want %d", k, left, n-k)
		}
		if ev := tk(a); ev.Kind != EventNone || a.phase != PhaseIdle {
			t.Fatalf("an idle tick during the cooldown produced %+v", ev)
		}
	}
	if a.CastCooldown() != 0 {
		t.Fatalf("tick R+%d: CastCooldown = %d, want 0", n, a.CastCooldown())
	}
	if got := tryCast(a); got != CastAccepted {
		t.Fatalf("cast in tick R+%d: %v, want accepted", n, got)
	}

	// A refused cast changes nothing and other problems do not hide it.
	a.Retrieve()
	tk(a)
	if got := a.Cast(bankX, bankZ, math.NaN(), 0.5, gamedata.MethodFloat); got != CastTooSoon {
		t.Fatalf("too soon and invalid: %v, want CastTooSoon first", got)
	}
	if got := a.Cast(bankX, bankZ, math.Pi, 0.5, gamedata.MethodFloat); got != CastTooSoon {
		t.Fatalf("too soon and aimed at land: %v, want CastTooSoon first", got)
	}
	if a.phase != PhaseIdle || a.View() != (View{DragN: a.dragN}) {
		t.Fatalf("a refused cast changed the angler: %+v", a.View())
	}

	// Every kind of ending starts the cooldown. Each entry plays casts
	// until one ends the wanted way.
	short := func() *Config { // a fight limit short enough to be reached
		data := loadData(t)
		data.Fishing.MaxFightS = 60
		c, err := NewConfig(data, testZone, testTickRate)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}()
	endings := []struct {
		want Outcome
		cfg  *Config
		play func(a *Angler) Event
	}{
		{OutcomeRetrieved, cfg, func(a *Angler) Event { a.Retrieve(); return tk(a) }},
		{OutcomeMissEarly, cfg, func(a *Angler) Event {
			tickUntil(t, a, PhaseBiting)
			a.Strike()
			return tk(a)
		}},
		{OutcomeMissLate, cfg, func(a *Angler) Event {
			tickUntil(t, a, PhaseBiting)
			tickToBiteTime(t, a, func(s float64) bool { return s > a.script.WindowEnd+a.cfg.fishing.StrikeGraceS+0.05 })
			a.Strike()
			return tk(a)
		}},
		{OutcomeBaitStolen, cfg, func(a *Angler) Event { tickUntil(t, a, PhaseBiting); return tickUntil(t, a, PhaseIdle) }},
		{OutcomeLanded, cfg, func(a *Angler) Event { return fightOut(t, a, 0, 0) }},
		{OutcomeLineBreak, cfg, func(a *Angler) Event { return fightOut(t, a, 1, 5) }},
		{OutcomeHookLost, cfg, func(a *Angler) Event { return fightOut(t, a, 2, -5) }},
		// HOOK_LOST by the fight time limit: nobody reels, the limit is 60 s.
		{OutcomeHookLost, short, func(a *Angler) Event {
			ev := fightOut(t, a, 2, 0)
			if ev.Result.FightTicks != a.cfg.maxFightTicks {
				return Event{} // got away by itself: not the case wanted here
			}
			return ev
		}},
	}
	for i, e := range endings {
		found := false
		for seed := uint32(1); seed <= 80 && !found; seed++ {
			a := NewAngler(e.cfg, NewRNG(seed))
			mustCast(t, a, 0.5)
			ev := e.play(a)
			if ev.Kind != EventResult || ev.Result.Outcome != e.want {
				continue
			}
			found = true
			if a.phase != PhaseIdle || a.CastCooldown() != n-1 || tryCast(a) != CastTooSoon {
				t.Errorf("ending %d (%v, fight %d ticks): phase %v, cooldown %d after the result, want idle with %d and a refused cast",
					i, e.want, ev.Result.FightTicks, a.phase, a.CastCooldown(), n-1)
			}
		}
		if !found {
			t.Errorf("ending %d: no cast in 80 seeds ended as %v", i, e.want)
		}
	}

	// The spacing comes from the data: none, and a fraction rounded up.
	for seconds, want := range map[float64]uint32{0: 0, 0.01: 1, 2.51: 76} {
		data := loadData(t)
		data.Fishing.CastCooldownS = seconds
		c, err := NewConfig(data, testZone, testTickRate)
		if err != nil {
			t.Fatal(err)
		}
		if c.CooldownTicks() != want {
			t.Errorf("cooldownS %v: %d ticks, want %d", seconds, c.CooldownTicks(), want)
		}
		b := NewAngler(c, NewRNG(1))
		if got := b.Cast(bankX, bankZ, 0, 0.5, gamedata.MethodFloat); got != CastAccepted {
			t.Fatalf("cooldownS %v: first cast %v", seconds, got)
		}
		for round := 0; round < 3; round++ {
			b.Retrieve()
			tk(b) // tick R
			for k := uint32(1); k < want; k++ {
				if got := b.Cast(bankX, bankZ, 0, 0.5, gamedata.MethodFloat); got != CastTooSoon {
					t.Fatalf("cooldownS %v: cast in tick R+%d: %v, want CastTooSoon", seconds, k, got)
				}
				tk(b)
			}
			if got := b.Cast(bankX, bankZ, 0, 0.5, gamedata.MethodFloat); got != CastAccepted {
				t.Fatalf("cooldownS %v: cast in tick R+%d: %v, want accepted", seconds, max(want, 1), got)
			}
		}
	}
}

// TestCastSpamIsBounded: a client that casts and retrieves as fast as it can
// gets at most one result per cooldown.
func TestCastSpamIsBounded(t *testing.T) {
	cfg := testConfig(t)
	a := NewAngler(cfg, NewRNG(1))
	const seconds = 20
	results, refused := 0, 0
	for tick := 0; tick < seconds*testTickRate; tick++ {
		switch a.Cast(bankX, bankZ, 0, 0.5, gamedata.MethodFloat) {
		case CastTooSoon:
			refused++
		case CastAccepted:
			a.Retrieve()
		}
		if ev := tk(a); ev.Kind == EventResult {
			results++
		}
	}
	// One cast per cooldown period, give or take the first.
	limit := seconds*testTickRate/int(cfg.CooldownTicks()) + 1
	if results > limit || results < limit-2 {
		t.Fatalf("%d results in %d s of cast spam, want about %d (one per cooldown)", results, seconds, limit)
	}
	if refused < seconds*testTickRate/2 {
		t.Fatalf("only %d casts were refused", refused)
	}
}

func TestDriftCurveComesFromData(t *testing.T) {
	data := loadData(t)
	grass := *data.SpeciesByID("grass_carp")
	base := MakeBiteScript(&grass, data.Fishing.BiteLeadInS, data.Fishing.SettleS, NewRNG(3))
	grass.Bite.DriftCurve = 3
	cubic := MakeBiteScript(&grass, data.Fishing.BiteLeadInS, data.Fishing.SettleS, NewRNG(3))
	differs := 0
	for i := range base.Keys {
		if base.Keys[i].Dx != cubic.Keys[i].Dx {
			differs++
			// The key at the start of the sink: dx = dist * (sinkStart/drift)^curve.
			ratio := grass.Bite.SinkStartS / grass.Bite.DriftS
			if want := grass.Bite.DriftDistM * math.Pow(ratio, 3); math.Abs(math.Abs(cubic.Keys[i].Dx)-want) > 1e-12 {
				t.Errorf("key %d: |dx| = %v with driftCurve 3, want %v", i, math.Abs(cubic.Keys[i].Dx), want)
			}
		}
	}
	if differs != 1 {
		t.Fatalf("changing driftCurve changed %d keyframes, want exactly the sink-start key", differs)
	}
}

// fightOut takes a cast to a hooked fish and plays the fight with one of the
// fightPolicies, turning the drag by dragSteps every tick. It returns the
// result event, or a zero Event if the fish was not hooked.
func fightOut(t testing.TB, a *Angler, policy int, dragSteps int) Event {
	t.Helper()
	tickUntil(t, a, PhaseBiting)
	tickToBiteTime(t, a, func(s float64) bool { return s >= a.script.WindowStart })
	a.Strike()
	if ev := tk(a); ev.Kind != EventNone || a.phase != PhaseFighting {
		return Event{}
	}
	memory := 0
	for i := 0; i < 30*60*testTickRate; i++ {
		fightPolicies[policy].act(a, a.View(), &memory)
		a.AdjustDrag(dragSteps)
		if ev := tk(a); ev.Kind == EventResult {
			return ev
		}
	}
	t.Fatal("fight never ended")
	return Event{}
}
