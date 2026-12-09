package fishing

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/ufj/server/internal/gamedata"
)

// anglerSnap is everything an angler is: its own fields plus the position of
// its random stream (the stream is held through a pointer, so a plain copy
// of the struct would not see draws).
type anglerSnap struct {
	a   Angler
	rng RNG
}

func snapAngler(t testing.TB, a *Angler) anglerSnap {
	t.Helper()
	r, ok := a.rng.(*RNG)
	if !ok {
		t.Fatalf("test angler does not use *RNG")
	}
	return anglerSnap{a: *a, rng: *r}
}

// moving reports whether a fight view shows the reel, the drag and the wear
// warning all active at once.
func moving(v View) bool { return v.ReelSpeedMs > 0 && v.SlipSpeedMs > 0 && v.Wearing }

// toMovingFight finds a fight and a tick in it where the reel turns while the
// drag slips and the line wears, so freezing has something to hide.
func toMovingFight(t *testing.T, cfg *Config) *Angler {
	t.Helper()
	for seed := uint32(1); seed <= 60; seed++ {
		a := toFight(t, cfg, seed)
		a.SetReeling(true)
		for i := 0; i < 60*testTickRate && a.phase == PhaseFighting; i++ {
			if tk(a).Kind == EventResult {
				break
			}
			if moving(a.View()) {
				return a
			}
		}
	}
	t.Fatal("no seed gave a fight with reel, slip and wear at once")
	return nil
}

func TestFrozenFightStandsStill(t *testing.T) {
	cfg := testConfig(t)
	a := toMovingFight(t, cfg)
	live := a.View()

	a.SetFrozen(true)
	before := snapAngler(t, a)
	frozenView := a.View()

	// The view hides the motion and nothing else.
	if frozenView.ReelSpeedMs != 0 || frozenView.SlipSpeedMs != 0 || frozenView.Wearing {
		t.Fatalf("frozen view still moves: reel %.3f slip %.3f wearing %v", frozenView.ReelSpeedMs, frozenView.SlipSpeedMs, frozenView.Wearing)
	}
	want := live
	want.ReelSpeedMs, want.SlipSpeedMs, want.Wearing = 0, 0, false
	if !reflect.DeepEqual(frozenView, want) {
		t.Fatalf("frozen view changed more than the motion:\n got %+v\nwant %+v", frozenView, want)
	}

	// Ten seconds frozen, the reel handle turned and released meanwhile:
	// nothing about the angler changes, the random stream included.
	for i := 0; i < 10*testTickRate; i++ {
		a.SetReeling(i%2 == 0)
		if ev := a.Tick(); ev.Kind != EventNone {
			t.Fatalf("frozen tick %d produced %+v", i, ev)
		}
		a.SetReeling(true) // as before the freeze, so the snapshot compares
		if got := snapAngler(t, a); !reflect.DeepEqual(got, before) {
			t.Fatalf("frozen tick %d changed the angler:\n got %+v\nwant %+v", i, got, before)
		}
		if v := a.View(); !reflect.DeepEqual(v, frozenView) {
			t.Fatalf("frozen tick %d changed the view:\n got %+v\nwant %+v", i, v, frozenView)
		}
	}

	// Unfrozen, the view shows the live motion again and the fight moves.
	a.SetFrozen(false)
	if v := a.View(); !reflect.DeepEqual(v, live) {
		t.Fatalf("unfrozen view differs from the view before the freeze:\n got %+v\nwant %+v", v, live)
	}
	a.Tick()
	if got := snapAngler(t, a); reflect.DeepEqual(got, before) {
		t.Fatal("unfrozen tick changed nothing")
	}
}

type tickRecord struct {
	ev Event
	v  View
}

// playFight plays one fight from the bite to its result with an input that
// depends only on the count of live ticks. freezeAt maps a live tick count to
// the number of frozen ticks inserted before it. Inputs are applied on live
// ticks only, as from a player who is away. It returns one record per live
// tick.
func playFight(t *testing.T, cfg *Config, seed uint32, freezeAt map[int]int) []tickRecord {
	t.Helper()
	a := toFight(t, cfg, seed)
	var out []tickRecord
	for live := 0; live < 30*60*testTickRate; live++ {
		if n := freezeAt[live]; n > 0 {
			a.SetFrozen(true)
			for i := 0; i < n; i++ {
				if ev := a.Tick(); ev.Kind != EventNone {
					t.Fatalf("seed %d: frozen tick produced %+v", seed, ev)
				}
			}
			a.SetFrozen(false)
		}
		// A fixed input script: reel in spells, now and then turn the drag.
		a.SetReeling((live/45)%3 != 2)
		switch live % 97 {
		case 13:
			a.AdjustDrag(2)
		case 61:
			a.AdjustDrag(-1)
		}
		ev := a.Tick()
		out = append(out, tickRecord{ev, a.View()})
		if ev.Kind == EventResult {
			return out
		}
	}
	t.Fatalf("seed %d: fight never ended", seed)
	return nil
}

func TestFrozenFightResumesExactly(t *testing.T) {
	cfg := testConfig(t)
	freezes := map[int]int{
		0:   15, // right after the hook is set
		7:   1,
		40:  45,
		200: 10 * testTickRate,
		201: 3,
		300: 30,
		900: 90,
	}
	outcomes := map[Outcome]int{}
	species := map[string]bool{}
	for seed := uint32(1); seed <= 15; seed++ {
		t.Run(fmt.Sprint("seed", seed), func(t *testing.T) {
			ref := playFight(t, cfg, seed, nil)
			got := playFight(t, cfg, seed, freezes)
			if len(got) != len(ref) {
				t.Fatalf("paused fight lasted %d live ticks, unpaused %d (results %+v / %+v)",
					len(got), len(ref), got[len(got)-1].ev, ref[len(ref)-1].ev)
			}
			for i := range ref {
				if !reflect.DeepEqual(got[i], ref[i]) {
					t.Fatalf("live tick %d differs:\n got %+v\nwant %+v", i, got[i], ref[i])
				}
			}
			last := ref[len(ref)-1].ev.Result
			t.Logf("%v %s after %d live ticks", last.Outcome, last.SpeciesID, len(ref))
			outcomes[last.Outcome]++
			species[last.SpeciesID] = true
		})
	}
	// The comparison is only worth something if fights ran long enough to
	// cross the freezes and ended in more than one way.
	if len(outcomes) < 2 || len(species) < 2 {
		t.Errorf("too little variety to trust the comparison: outcomes %v, species %v", outcomes, species)
	}
}

// TestFrozenFightLongerThanTheTimeLimit: the fight clock stands still while
// frozen, so a freeze longer than limits.maxFightS ends nothing.
func TestFrozenFightLongerThanTheTimeLimit(t *testing.T) {
	cfg := testConfig(t)
	a := toFight(t, cfg, 3)
	a.SetFrozen(true)
	for i := uint32(0); i < cfg.MaxFightTicks()+10; i++ {
		if ev := a.Tick(); ev.Kind != EventNone {
			t.Fatalf("frozen tick %d ended the fight: %+v", i, ev)
		}
	}
	if a.phase != PhaseFighting || a.phaseTicks != 0 {
		t.Fatalf("after the freeze: phase %v, phase ticks %d", a.phase, a.phaseTicks)
	}
}

// playBite runs a cast to the end of its bite with an optional strike at a
// bite time, and records every tick.
func playBite(t *testing.T, cfg *Config, seed uint32, frozen bool, strikeAt func(a *Angler) bool) []tickRecord {
	t.Helper()
	a := NewAngler(cfg, NewRNG(seed))
	a.SetFrozen(frozen)
	mustCast(t, a, 0.5)
	var out []tickRecord
	for i := 0; i < 30*600; i++ {
		if a.phase == PhaseBiting && strikeAt != nil && strikeAt(a) {
			a.Strike()
		}
		ev := tk(a)
		out = append(out, tickRecord{ev, a.View()})
		if ev.Kind == EventResult || a.phase == PhaseFighting {
			return out
		}
	}
	t.Fatalf("seed %d: the cast never ended", seed)
	return nil
}

func TestFreezeDoesNotTouchWaitingOrBiting(t *testing.T) {
	cfg := testConfig(t)
	grace := cfg.fishing.StrikeGraceS
	cases := []struct {
		name     string
		strikeAt func(a *Angler) bool
		want     Outcome // OutcomeNone: the fish is hooked
	}{
		{"bait stolen", nil, OutcomeBaitStolen},
		{"miss late", func(a *Angler) bool { return a.biteTime() > a.script.WindowEnd+grace }, OutcomeMissLate},
		{"miss early", func(a *Angler) bool { return a.biteTime() > 0 && a.biteTime() < a.script.WindowStart }, OutcomeMissEarly},
		{"hooked", func(a *Angler) bool { return a.biteTime() >= a.script.WindowStart }, OutcomeNone},
	}
	for _, c := range cases {
		for seed := uint32(1); seed <= 10; seed++ {
			live := playBite(t, cfg, seed, false, c.strikeAt)
			frozen := playBite(t, cfg, seed, true, c.strikeAt)
			if !reflect.DeepEqual(frozen, live) {
				t.Fatalf("%s, seed %d: a frozen angler waited or bit differently (%d vs %d ticks)", c.name, seed, len(frozen), len(live))
			}
			last := live[len(live)-1]
			if c.want == OutcomeNone {
				if last.v.Phase != PhaseFighting {
					t.Fatalf("%s, seed %d: not hooked, last %+v", c.name, seed, last.ev)
				}
			} else if last.ev.Result.Outcome != c.want {
				t.Fatalf("%s, seed %d: %v, want %v", c.name, seed, last.ev.Result.Outcome, c.want)
			}
		}
	}
}

func TestFreezeOutsideAFightChangesNothingInTheView(t *testing.T) {
	cfg := testConfig(t)
	a, _ := toBite(t, cfg, 2)
	v := a.View()
	a.SetFrozen(true)
	if got := a.View(); !reflect.DeepEqual(got, v) {
		t.Fatalf("frozen biting view changed:\n got %+v\nwant %+v", got, v)
	}
	if !a.Frozen() {
		t.Fatal("Frozen() does not report the flag")
	}
}

func TestAbandon(t *testing.T) {
	cfg := testConfig(t)

	t.Run("idle", func(t *testing.T) {
		a := NewAngler(cfg, NewRNG(1))
		mustCast(t, a, 0.5)
		a.Retrieve()
		tk(a)
		before := snapAngler(t, a)
		if ev := a.Abandon(); ev.Kind != EventNone {
			t.Fatalf("idle abandon produced %+v", ev)
		}
		if got := snapAngler(t, a); !reflect.DeepEqual(got, before) {
			t.Fatal("idle abandon changed the angler (cooldown, drag or stream)")
		}
	})

	bare := Event{Kind: EventResult, Result: Result{Outcome: OutcomeRetrieved, Method: gamedata.MethodFloat}}
	afterResult := func(t *testing.T, a *Angler, rngBefore RNG) {
		t.Helper()
		if a.phase != PhaseIdle || a.species != nil || a.reeling {
			t.Fatalf("after abandon: phase %v, species %v, reeling %v", a.phase, a.species, a.reeling)
		}
		if a.CastCooldown() != cfg.CooldownTicks()-1 {
			t.Fatalf("after abandon the cast cooldown is %d, want %d", a.CastCooldown(), cfg.CooldownTicks()-1)
		}
		if *a.rng.(*RNG) != rngBefore {
			t.Fatal("abandon drew from the random stream")
		}
		// Nothing is left pending for the next tick.
		if ev := a.Tick(); ev.Kind != EventNone {
			t.Fatalf("tick after abandon produced %+v", ev)
		}
	}

	t.Run("casting", func(t *testing.T) {
		a := NewAngler(cfg, NewRNG(1))
		mustCast(t, a, 0.5)
		a.Strike()
		r := *a.rng.(*RNG)
		if ev := a.Abandon(); !reflect.DeepEqual(ev, bare) {
			t.Fatalf("%+v, want a bare RETRIEVED", ev)
		}
		afterResult(t, a, r)
	})

	t.Run("waiting", func(t *testing.T) {
		a := NewAngler(cfg, NewRNG(1))
		mustCast(t, a, 0.5)
		for a.phase != PhaseWaiting {
			a.Tick()
		}
		r := *a.rng.(*RNG)
		if ev := a.Abandon(); !reflect.DeepEqual(ev, bare) {
			t.Fatalf("%+v, want a bare RETRIEVED", ev)
		}
		afterResult(t, a, r)
	})

	t.Run("biting", func(t *testing.T) {
		a, _ := toBite(t, cfg, 4)
		tk(a)
		a.Strike() // pending, must not survive
		r := *a.rng.(*RNG)
		if ev := a.Abandon(); !reflect.DeepEqual(ev, bare) {
			t.Fatalf("%+v, want a bare RETRIEVED (no species: no fish was hooked)", ev)
		}
		afterResult(t, a, r)
	})

	for _, frozen := range []bool{false, true} {
		t.Run(fmt.Sprintf("fighting frozen=%v", frozen), func(t *testing.T) {
			a := toFight(t, cfg, 5)
			for i := 0; i < 40; i++ {
				if tk(a).Kind == EventResult {
					t.Fatal("fight ended before the abandon")
				}
			}
			a.SetFrozen(frozen)
			sp, ticks, kg := a.species, a.phaseTicks, a.weightKg
			r := *a.rng.(*RNG)
			want := Event{Kind: EventResult, Result: Result{Outcome: OutcomeAbandoned, SpeciesID: sp.ID, FightTicks: ticks, Method: gamedata.MethodFloat}}
			ev := a.Abandon()
			if !reflect.DeepEqual(ev, want) {
				t.Fatalf("%+v, want %+v", ev, want)
			}
			checkResultVisibility(t, "abandon", ev.Result, sp, kg)
			afterResult(t, a, r)
		})
	}

	if OutcomeAbandoned.String() != "ABANDONED" {
		t.Errorf("OutcomeAbandoned.String() = %q", OutcomeAbandoned.String())
	}
}
