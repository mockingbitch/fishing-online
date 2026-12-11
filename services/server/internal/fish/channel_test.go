package fish

import (
	"testing"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
)

func channelConfig(tb testing.TB) (*Config, *gamedata.Zone) {
	tb.Helper()
	data, err := gamedata.Load(gamedatatest.FixtureDir(tb, gameDataDir, "flat-channel"))
	if err != nil {
		tb.Fatalf("load the flat-channel fixture: %v", err)
	}
	cfg, err := NewConfig(data, "channel_flat_01")
	if err != nil {
		tb.Fatalf("NewConfig: %v", err)
	}
	return cfg, data.Zones["channel_flat_01"]
}

// TestChannelPond: on a channel (the flat-channel fixture,
// docs/design/phase-6-river-step0.md section 1) the G2 box is the channel's
// rectangle, ambient signs appear only in the water (never on the groyne or
// past the ends), and fish are created only in the water, also next to the
// groyne.
func TestChannelPond(t *testing.T) {
	cfg, zone := channelConfig(t)
	if cfg.rectX != -100 || cfg.rectZ != 10 || cfg.rectW != 200 || cfg.rectH != 28 {
		t.Fatalf("G2 box %v %v %v %v, want the channel -100 10 200 28", cfg.rectX, cfg.rectZ, cfg.rectW, cfg.rectH)
	}
	// Viewers everywhere around the box, so every ambient candidate that
	// passes the density draw is seen.
	var viewers []Point
	for x := -110.0; x <= 110; x += 10 {
		for z := 0.0; z <= 48; z += 8 {
			viewers = append(viewers, Point{x, z})
		}
	}
	p := NewPond(cfg, seeded(3), testPhase(cfg))
	ambient := 0
	for i := 0; i < cfg.StepHz()*600; i++ {
		_, signs := p.Step(viewers, p.phase)
		for _, s := range signs {
			if s.FishID != 0 {
				t.Fatalf("step %d: a fish sign without any bait: %+v", i, s)
			}
			if !zone.World.InWater(s.X, s.Z) {
				t.Fatalf("step %d: ambient sign out of the water at (%v, %v)", i, s.X, s.Z)
			}
			ambient++
		}
	}
	if ambient < 50 {
		t.Fatalf("%d ambient signs in 10 minutes; the test checks too little", ambient)
	}

	// Baits around the groyne (x -28..-25, z 10..17), near both ends and
	// across the channel: every fish they bring is in the water.
	baits := []Point{{-30, 12}, {-23, 12}, {-26.5, 18}, {-24.5, 10.5}, {-99, 20}, {99, 20}, {0, 10.2}, {0, 37.8}, {40, 24}}
	created := 0
	for i, b := range baits {
		if !zone.World.InWater(b.X, b.Z) {
			t.Fatalf("bait %d (%v, %v) is not in the water", i, b.X, b.Z)
		}
		p := NewPond(cfg, seeded(uint64(100+i)), testPhase(cfg))
		for k := 0; k < 20; k++ {
			p.AddBait(uint32(k+1), b.X, b.Z)
			for _, f := range p.fish {
				if !zone.World.InWater(f.x, f.z) {
					t.Fatalf("bait %d at (%v, %v): fish created out of the water at (%v, %v)", i, b.X, b.Z, f.x, f.z)
				}
			}
			created += len(p.fish)
		}
	}
	if created == 0 {
		t.Fatal("no fish created; the test checks nothing")
	}
}
