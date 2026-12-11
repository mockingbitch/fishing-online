package fish

import (
	"testing"
	"time"
)

// BenchmarkPondStepEightBaits measures one AI step of a pond with a bait at
// each of eight spots around the lake, on the real data. The baits just sit
// there: every bite is turned away, so the population stays at its steady
// state. "fish" is the average number of individuals; "worst-ns" the
// slowest step.
//
// The clock stands at the middle of the day, where P7 never runs (D8's
// baseline). The Blend variants run the clock through the first blendS
// seconds of dusk again and again, so the densities change at every step and
// P7 runs at every step: the worst case of the time of day.
func BenchmarkPondStepEightBaits(b *testing.B) { benchmarkPond(b, 8, false) }

// BenchmarkPondStepEightBaitsReedDusk is T36 where the snakehead lives
// (docs/content/species/snakehead.md v2 section 8, L7): eight baits along
// the reeds_southwest arc, 7-13 m out, the clock at the settled middle of
// dusk. Run it with and without -data.fixture=snakehead-lake to compare.
func BenchmarkPondStepEightBaitsReedDusk(b *testing.B) {
	cfg := atPeriod(b, realConfig(b), "dusk")
	var at []Point
	for i := 0; i < 8; i++ {
		at = append(at, pointAt(cfg, 202+2*float64(i), 7+float64(i%4)*2))
	}
	runPondBench(b, cfg, at, func(int) float64 { return testPhase(cfg) })
}

// BenchmarkPondStepTwentyFourBaits is the projection for a service pond.
func BenchmarkPondStepTwentyFourBaits(b *testing.B) { benchmarkPond(b, 24, false) }

func BenchmarkPondStepEightBaitsBlend(b *testing.B)      { benchmarkPond(b, 8, true) }
func BenchmarkPondStepTwentyFourBaitsBlend(b *testing.B) { benchmarkPond(b, 24, true) }

func benchmarkPond(b *testing.B, baits int, blend bool) {
	cfg := realConfig(b)
	phase := func(int) float64 { return testPhase(cfg) }
	if blend {
		dusk := periodStart(b, cfg, "dusk")
		window := int(cfg.blendS / cfg.dt)
		phase = func(i int) float64 { return dusk + float64(i%window)*cfg.dt }
	}
	var at []Point
	for i := 0; i < baits; i++ {
		at = append(at, pointAt(cfg, 360*float64(i)/float64(baits), 12))
	}
	runPondBench(b, cfg, at, phase)
}

// runPondBench steps a pond with a bait at each point, each watched from the
// shore behind it, at the given phases.
func runPondBench(b *testing.B, cfg *Config, at []Point, phase func(int) float64) {
	p := NewPond(cfg, seeded(1), phase(0))
	viewers := make([]Point, len(at))
	for i, pt := range at {
		p.AddBait(uint32(i+1), pt.X, pt.Z)
		viewers[i] = pointAt(cfg, cfg.zone.World.AngleDeg(pt.X, pt.Z), -1)
	}
	for i := 0; i < 120; i++ { // a minute, to reach the steady state
		bites, _ := p.Step(viewers, phase(i))
		for _, bite := range bites {
			p.RejectBite(bite.Owner)
		}
	}
	var worst time.Duration
	fishSum := 0
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fishSum += p.FishCount()
		start := time.Now()
		bites, _ := p.Step(viewers, phase(120+i))
		if d := time.Since(start); d > worst {
			worst = d
		}
		for _, bite := range bites {
			p.RejectBite(bite.Owner)
		}
	}
	b.ReportMetric(float64(fishSum)/float64(b.N), "fish")
	b.ReportMetric(float64(worst.Nanoseconds()), "worst-ns")
}
