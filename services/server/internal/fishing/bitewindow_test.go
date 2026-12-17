package fishing

import (
	"testing"

	"github.com/ufj/server/internal/gamedata"
)

// TestBiteWindow: the getters of the playtest recorder (BiteWindow,
// BiteSignalStart) return the numbers of the bite script in progress, are
// false outside a bite, and draw nothing from the stream (the RNG order of
// a game with the recorder on is the one without it). The snakehead-lake
// fixture adds the plunge: its signal starts when the float goes under.
func TestBiteWindow(t *testing.T) {
	t.Run("real", func(t *testing.T) { checkBiteWindow(t, testConfig(t)) })
	t.Run("snakehead-lake", func(t *testing.T) {
		cfg := snakeheadConfig(t)
		plunge := false
		for _, sp := range cfg.species {
			plunge = plunge || sp.Bite.Kind == gamedata.BitePlunge
		}
		if !plunge {
			t.Fatal("the snakehead-lake fixture has no plunge bite")
		}
		checkBiteWindow(t, cfg)
	})
}

func checkBiteWindow(t *testing.T, cfg *Config) {
	t.Helper()
	for _, method := range []gamedata.Method{gamedata.MethodFloat, gamedata.MethodBottom} {
		if !cfg.Allows(method) {
			continue
		}
		for _, sp := range cfg.species {
			if method == gamedata.MethodBottom && sp.BottomBite == nil {
				continue
			}
			for seed := uint32(1); seed <= 20; seed++ {
				rng := &countingRand{r: NewRNG(seed)}
				a := NewAngler(cfg, rng)
				if _, _, _, ok := a.BiteWindow(); ok {
					t.Fatal("an idle angler has a bite window")
				}
				if _, ok := a.BiteSignalStart(); ok {
					t.Fatal("an idle angler has a bite signal")
				}
				if r := a.Cast(bankX, bankZ, 0, 0.5, method); r != CastAccepted {
					t.Fatalf("cast: %v", r)
				}
				for a.phase != PhaseWaiting {
					a.Tick()
					if _, _, _, ok := a.BiteWindow(); ok && a.phase != PhaseBiting {
						t.Fatalf("bite window in phase %v", a.phase)
					}
				}
				// The script the offer makes, rebuilt from a twin stream at
				// the same position.
				twin := NewRNG(seed)
				for i := 0; i < rng.draws; i++ {
					twin.Float64()
				}
				var want BiteScript
				if method == gamedata.MethodBottom {
					want = MakeBottomBiteScript(sp, cfg.fishing.BiteLeadInS, cfg.fishing.SettleS, twin)
				} else {
					want = MakeBiteScript(sp, cfg.fishing.BiteLeadInS, cfg.fishing.SettleS, twin)
				}
				if !a.OfferBite(sp.ID, sp.WeightKg[0]) {
					t.Fatalf("%s %s refused", method, sp.ID)
				}
				draws := rng.draws
				for k := 0; a.phase == PhaseBiting && k < 10; k++ {
					start, end, dur, ok := a.BiteWindow()
					if !ok {
						t.Fatal("no bite window while biting")
					}
					if start != want.WindowStart || end != want.WindowEnd || dur != want.Duration {
						t.Fatalf("%s %s seed %d: window %v..%v dur %v, script %v..%v dur %v",
							method, sp.ID, seed, start, end, dur, want.WindowStart, want.WindowEnd, want.Duration)
					}
					if !(start <= end && end < dur) {
						t.Fatalf("%s seed %d: window %v..%v not inside the bite of %v s", sp.ID, seed, start, end, dur)
					}
					signal, ok := a.BiteSignalStart()
					if !ok || signal != want.signalStart() || signal != cfg.fishing.BiteLeadInS || signal > start {
						t.Fatalf("%s %s seed %d: signal start %v (ok %v), script %v, lead-in %v, window %v",
							method, sp.ID, seed, signal, ok, want.signalStart(), cfg.fishing.BiteLeadInS, start)
					}
					if method == gamedata.MethodFloat && sp.Bite.Kind == gamedata.BitePlunge {
						// The float is at rest at the signal start and under
						// water from the end of the plunge until it rises.
						if p := want.PoseAt(signal); p.Dy != 0 {
							t.Fatalf("snakehead seed %d: float at %v before the plunge", seed, p)
						}
						if p := want.PoseAt(signal + sp.Bite.PlungeS); !(p.Dy < 0) {
							t.Fatalf("snakehead seed %d: float at %v after the plunge", seed, p)
						}
					}
					before := a.View()
					a.BiteWindow()
					a.BiteSignalStart()
					if rng.draws != draws {
						t.Fatalf("BiteWindow drew %d numbers", rng.draws-draws)
					}
					if after := a.View(); after != before {
						t.Fatalf("BiteWindow changed the view: %+v -> %+v", before, after)
					}
					a.Tick()
					draws = rng.draws
				}
				a.Abandon()
				if _, _, _, ok := a.BiteWindow(); ok {
					t.Fatal("bite window after the cast ended")
				}
				if _, ok := a.BiteSignalStart(); ok {
					t.Fatal("bite signal after the cast ended")
				}
			}
		}
	}
}
