package fishing

import (
	"math"
	"testing"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
)

// TestChannelCastTargets: on a channel (the flat-channel fixture,
// docs/design/phase-6-river-step0.md section 1) a cast onto the groyne or
// past either end of the channel is refused as not water, like a cast onto
// land; a cast into the water is accepted and lands in the water.
func TestChannelCastTargets(t *testing.T) {
	data, err := gamedata.Load(gamedatatest.FixtureDir(t, gameDataDir, "flat-channel"))
	if err != nil {
		t.Fatalf("load the flat-channel fixture: %v", err)
	}
	cfg, err := NewConfig(data, "channel_flat_01", testTickRate)
	if err != nil {
		t.Fatalf("NewConfig: %v", err)
	}
	// Origin (-100, 10), 200 x 28 m; groyne x -28..-25, z 10..17. The bank
	// is at z <= 9.5. Cast distance [6, 25] m: power 0 lands 6 m out.
	for _, c := range []struct {
		name             string
		x, z, yaw, power float64
		want             CastResult
	}{
		{"straight out into the water", 0, 8, 0, 0.5, CastAccepted},
		{"onto the groyne", -26.5, 8, 0, 0, CastTargetNotWater},
		{"over the groyne", -26.5, 8, 0, 1, CastAccepted},
		{"past the downstream end", 95, 8, math.Pi / 2, 0, CastTargetNotWater},
		{"past the upstream end", -95, 8, -math.Pi / 2, 1, CastTargetNotWater},
		{"downstream, still in the channel", 85, 8, math.Pi / 4, 0.4, CastAccepted},
		{"over the far bank", 0, 8, 0, 1.5, CastAccepted}, // power is clamped to 1: 25 m reaches n = 23
		{"away from the water", 0, 8, math.Pi, 1, CastTargetNotWater},
		{"NaN origin", math.NaN(), 8, 0, 1, CastInvalidInput},
	} {
		a := NewAngler(cfg, NewRNG(1))
		got := a.Cast(c.x, c.z, c.yaw, c.power, gamedata.MethodFloat)
		if got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
			continue
		}
		v := a.View()
		if got == CastAccepted && !cfg.world.InWater(v.FloatX, v.FloatZ) {
			t.Errorf("%s: accepted, but the float is out of the water at (%v, %v)", c.name, v.FloatX, v.FloatZ)
		}
		if got != CastAccepted && v.Phase != PhaseIdle {
			t.Errorf("%s: refused, but the angler is %v", c.name, v.Phase)
		}
	}
	// The longest cast from the bank edge (n = -0.5) reaches n = 24.5, short
	// of the far bank at 28.
	a := NewAngler(cfg, NewRNG(1))
	if r := a.Cast(0, 9.5, 0, 1, gamedata.MethodBottom); r != CastAccepted {
		t.Errorf("bottom cast from the bank edge: %v", r)
	}
}
