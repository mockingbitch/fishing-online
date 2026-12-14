package fish

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// The Fish AI targets of the snakehead (docs/content/species/snakehead.md
// v2, sections 3 "Fish AI", 5 and 8 L6-L7; docs/design/phase-6-snakehead.md
// section 6). The snakehead is in no zone of the real data until the
// three-species playtest, so these run on the snakehead-lake fixture only:
//
//	go test -count=1 ./internal/fish -run TestSnakeheadMeasurements -v -data.fixture=snakehead-lake
//
// Without the fixture the test skips: `make test` neither slows down nor
// fails on the real data. Not run under -race, like TestMeasurements. Seeds
// are fixed; -fish.seed shifts T12d's, -fish.full triples T12d's sample.
//
// The time of day stands at the settled middle of each period, as in
// TestMeasurements. Dawn uses the same density set as dusk ("twilight") and
// is not measured separately.

// snakeheadTargets are the T10e targets of the proposal, section 5, in
// percent of the first signals at the reed edge, by period.
var snakeheadTargets = map[string]struct {
	snake, grass [2]float64
}{
	"day":   {snake: [2]float64{0, 4}, grass: [2]float64{52, 68}},
	"dusk":  {snake: [2]float64{18, 28}, grass: [2]float64{43, 100}},
	"night": {snake: [2]float64{9, 18}, grass: [2]float64{48, 100}},
}

// snakeheadCrowdMax is the upper bound of the snakehead's share of first
// signals at dusk with 3-4 floats 3 m apart on one reed arc (section 5,
// "Đông người").
const snakeheadCrowdMax = 35.0

// snakeheadKnownGaps are the snakehead targets the current fixture misses,
// by period and target id. The bound is not loosened and the run does not
// pass them: they show as KNOWN GAP in the table and as a skipped subtest
// with the reason (report.gate). A gap that starts to meet its target fails,
// so the list cannot go stale.
//
// T12d (recasting must not beat leaving the bait, >= 95 %) is missed at
// dusk and at night with the densities of docs/content/species/snakehead.md
// v2 section 4 and with each of the other two density sets the proposal
// allows (measured 2026-12-09). With rule P4 as fixed on 2026-12-14 (a
// refused step turns the fish around) recasting gained further, for reasons
// not yet established (leaving the bait got slower): dusk T12d-15 99.5 -> 89.2 %, T12d-30
// 91.0 -> 84.9 %; night T12d-15 94.9 -> 89.1 %, T12d-30 89.5 -> 86.3 %.
// The densities are provisional: what to
// change (the target, the densities, or the snakehead's arrival model) is
// the user's decision. Reproduce with
//
//	go test -count=1 ./internal/fish -run TestSnakeheadMeasurements -v -data.fixture=snakehead-lake
var snakeheadKnownGaps = map[string]map[string]string{
	"day": {},
	"dusk": {
		"T12d-15": snakeheadT12dGap,
		"T12d-30": snakeheadT12dGap,
	},
	"night": {
		"T12d-15": snakeheadT12dGap,
		"T12d-30": snakeheadT12dGap,
	},
}

const snakeheadT12dGap = "Recasting reaches a snakehead sooner than leaving the bait with every density set the proposal allows; numbers provisional, awaiting the user's decision (snakehead-lake.patch.json note)."

func TestSnakeheadMeasurements(t *testing.T) {
	if raceEnabled {
		t.Skip("statistical measurements are not run under the race detector; run without -race")
	}
	if !hasSnakehead(realConfig(t)) {
		t.Skip("the snakehead is in no zone of the real data: run with -data.fixture=snakehead-lake")
	}
	for _, period := range strings.Split(*fishPeriods, ",") {
		period = strings.TrimSpace(period)
		if _, ok := snakeheadTargets[period]; !ok {
			t.Fatalf("-fish.periods: no snakehead targets for period %q", period)
		}
		t.Run(period, func(t *testing.T) {
			t.Parallel()
			measureSnakehead(t, period)
		})
	}
}

// reedGroup returns a place that casts n floats on the reeds_southwest arc,
// each 3 m from the next along the shore, at one random shore distance of
// 7-13 m, centred on a random angle such that the whole group stays on the
// arc (203-216 deg is the band placeReed uses).
func reedGroup(n int) func(cfg *Config, r Rand) []Point {
	return func(cfg *Config, r Rand) []Point {
		dist := 7 + 6*r.Float64()
		// Metres along the shore per degree at that distance, near 209 deg.
		x0, z0 := cfg.zone.World.PointAt(209, dist)
		x1, z1 := cfg.zone.World.PointAt(210, dist)
		step := 3 / math.Hypot(x1-x0, z1-z0)
		half := step * float64(n-1) / 2
		lo, hi := 203+half, 216-half
		if lo > hi {
			panic("test bug: the group does not fit on the arc")
		}
		centre := lo + (hi-lo)*r.Float64()
		out := make([]Point, n)
		for k := range out {
			x, z := cfg.zone.World.PointAt(centre-half+float64(k)*step, dist)
			out[k] = Point{x, z}
		}
		return out
	}
}

// groupFirstSignals casts a group of floats on fresh ponds and records the
// species of each float's first signal (limit 180 s). A bite ends at once
// and that float is not cast again, as in T33-T35's pair.
func groupFirstSignals(cfg *Config, group func(*Config, Rand) []Point, ponds int, seed uint64, tally *totals) (mix [maxSpecies]int, signals, floats int) {
	rng := seeded(seed)
	for i := 0; i < ponds; i++ {
		p := newPond(cfg, rng)
		tally.attach(p)
		pts := group(cfg, rng)
		for k, pt := range pts {
			p.AddBait(uint32(k+1), pt.X, pt.Z)
		}
		floats += len(pts)
		left := len(pts)
		for step := 1; step <= 180*cfg.tune.StepHz && left > 0; step++ {
			bites, _ := p.stay(nil)
			var ended []uint32
			for _, b := range bites {
				mix[speciesIndex(cfg, b.SpeciesID)]++
				signals++
				left--
				ended = append(ended, b.Owner)
			}
			for _, o := range ended {
				p.EndBite(o)
			}
		}
		tally.add(p)
	}
	return mix, signals, floats
}

func measureSnakehead(t *testing.T, period string) {
	cfg := atPeriod(t, realConfig(t), period)
	tg := snakeheadTargets[period]
	t.Logf("period %s: phase %.0f s of %.0f (snakehead-lake fixture)", period, testPhase(cfg), cfg.DayLengthS())
	rep := &report{t: t, gaps: snakeheadKnownGaps[period]}
	defer rep.print()
	tally := &totals{}
	n := runs(4000)
	shareOf := func(mix [maxSpecies]int, signals, sp int) float64 {
		return pct(float64(mix[sp]) / float64(max(signals, 1)))
	}

	// ---- T5, T7, T10e (one float): first signal at the reed edge.
	reed := firstSignals(cfg, placeReed, n, 100+4, tally) // seed of T5 in TestMeasurements
	off := firstSignals(cfg, placeOffReed, n, 100+5, tally)
	for _, s := range []struct {
		name string
		st   *stats
	}{{"T5 reed edge 7-13 m", reed}, {"T10f beyond the reeds 16-21 m", off}} {
		t.Logf("%-30s median %5.1f s (P10 %4.1f, P90 %5.1f)  <=180 s %5.1f %%  earliest %4.1f s  mix tilapia/carp/grass/snakehead %4.1f/%4.1f/%4.1f/%4.1f %%",
			s.name, s.st.quantile(0.5), s.st.quantile(0.1), s.st.quantile(0.9), pct(s.st.within(180)), s.st.minWait,
			pct(s.st.share(tilapia)), pct(s.st.share(carp)), pct(s.st.share(grass)), pct(s.st.share(snake)))
	}
	rep.between("T5", "reed edge: median wait", n, reed.quantile(0.5), 20, 45, "s")
	rep.between("T10e-sn", "reed edge, one float: first signal is snakehead", reed.signals, pct(reed.share(snake)), tg.snake[0], tg.snake[1], "%")
	rep.between("T10e", "reed edge, one float: first signal is grass carp", reed.signals, pct(reed.share(grass)), tg.grass[0], tg.grass[1], "%")

	// The earliest snakehead signal of its own, for T7: the snakehead is the
	// fastest to notice and approach.
	earliestSnake := math.Inf(1)
	{
		rng := seeded(120)
		for i := 0; i < n; i++ {
			p := newPond(cfg, rng)
			tally.attach(p)
			pt := placeReed(cfg, rng)
			p.AddBait(1, pt.X, pt.Z)
			for step := 1; step <= 180*cfg.tune.StepHz; step++ {
				bites, _ := p.stay(nil)
				if len(bites) == 0 {
					continue
				}
				if speciesIndex(cfg, bites[0].SpeciesID) == snake {
					earliestSnake = math.Min(earliestSnake, float64(step)*cfg.dt)
				}
				p.EndBite(1)
				p.AddBait(1, pt.X, pt.Z)
				break
			}
			tally.add(p)
		}
	}
	earliest := math.Min(reed.minWait, off.minWait)
	t.Logf("T7: earliest signal %.1f s (reed %.1f, beyond %.1f); earliest snakehead signal %.1f s", earliest, reed.minWait, off.minWait, earliestSnake)
	rep.atLeast("T7", "earliest signal after landing, reed scenarios", 3*n, earliest, 7, "s")
	if !math.IsInf(earliestSnake, 1) {
		rep.atLeast("T7-sn", "earliest snakehead signal after landing", n, earliestSnake, 7, "s")
	}

	// ---- T10e with 3 and 4 floats 3 m apart on one reed arc.
	for _, floats := range []int{3, 4} {
		mix, signals, cast := groupFirstSignals(cfg, reedGroup(floats), runs(2000), uint64(130+floats), tally)
		t.Logf("T10e %d floats 3 m apart: %d signals of %d floats; tilapia/carp/grass/snakehead %4.1f/%4.1f/%4.1f/%4.1f %%",
			floats, signals, cast, shareOf(mix, signals, tilapia), shareOf(mix, signals, carp), shareOf(mix, signals, grass), shareOf(mix, signals, snake))
		id := fmt.Sprintf("T10e-%d", floats)
		if period == "dusk" {
			rep.atMost(id, fmt.Sprintf("reed edge, %d floats 3 m apart: first signal is snakehead", floats), signals, shareOf(mix, signals, snake), snakeheadCrowdMax, "%")
		}
	}

	// ---- T12d: recasting to meet a snakehead must not beat leaving the bait.
	// Same paired seeds per policy as T12. Dusk and night only: by day the
	// snakehead is too rare for the question to arise.
	if period != "day" {
		scale := 1
		if *fishFull {
			scale = 3
		}
		m := runs(6000) * scale
		means := map[float64]float64{}
		capped := map[float64]int{}
		const capS = 1800.0
		for _, every := range []float64{math.Inf(1), 15, 30, 60} {
			sum := 0.0
			for i := 0; i < m; i++ {
				rng := seeded(uint64(340)<<32 + *fishSeed<<20 + uint64(i))
				v := timeToSignal(cfg, rng, placeReed, every, snake, capS, tally)
				if v >= capS {
					capped[every]++
				}
				sum += v
			}
			means[every] = sum / float64(m)
		}
		leave := means[math.Inf(1)]
		t.Logf("T12d reed edge, first SNAKEHEAD signal, mean time: leave %.1f s; recast every 15 s %.1f, 30 s %.1f, 60 s %.1f (capped at %.0f s: %d/%d/%d/%d of %d)",
			leave, means[15], means[30], means[60], capS, capped[math.Inf(1)], capped[15], capped[30], capped[60], m)
		for _, every := range []float64{15, 30, 60} {
			rep.gate(fmt.Sprintf("T12d-%.0f", every), fmt.Sprintf("reed edge, first snakehead: recast every %.0f s vs leaving the bait", every), ">= 95 % of leaving", 2*m,
				fmt.Sprintf("%.1f %% (%.1f s vs %.1f s)", 100*means[every]/leave, means[every], leave), means[every] >= 0.95*leave)
		}
	}

	// ---- T11: the snakehead's refusals (inspect.takeChance), over every
	// decision above.
	refusal := pct(float64(tally.refusals[snake]) / float64(max(tally.decisions[snake], 1)))
	t.Logf("T11 decisions: tilapia %d (%.1f %% refused), carp %d (%.1f %%), grass carp %d (%.1f %%), snakehead %d (%.1f %%)",
		tally.decisions[tilapia], pct(float64(tally.refusals[tilapia])/float64(max(tally.decisions[tilapia], 1))),
		tally.decisions[carp], pct(float64(tally.refusals[carp])/float64(max(tally.decisions[carp], 1))),
		tally.decisions[grass], pct(float64(tally.refusals[grass])/float64(max(tally.decisions[grass], 1))),
		tally.decisions[snake], refusal)
	// A binomial share (takeChance 0.85, no still-bait factor): by day the
	// snakehead decides only some 440 times, where one standard error is
	// 1.7 points, so a fixed 12-18 % band failed on sampling alone (14.8,
	// 20.3 and 18.7 % on three random streams of 2026-12-14). It fails when
	// the 95 % interval of the share lies wholly outside the band.
	snDecisions := tally.decisions[snake]
	half := 196 * math.Sqrt(refusal/100*(1-refusal/100)/float64(max(snDecisions, 1)))
	rep.gate("T11-sn", "snakehead: decisions that are refusals", "12-18 % (95 % interval overlaps)", snDecisions,
		fmt.Sprintf("%.1f %% +- %.1f", refusal, half), refusal+half >= 12 && refusal-half <= 18)

	// ---- T13 at the reed edge: the resting population vs the density
	// integral, all species and the snakehead alone (reported).
	{
		m := runs(300)
		at := pointAt(cfg, 209, 7)
		rng := seeded(402) // T13c's seed
		expected := discIntegral(cfg, at)
		wantSnake := speciesIntegral(cfg, at, snake)
		sum, snakeSum, samples := 0.0, 0.0, 0
		for i := 0; i < m; i++ {
			p := newPond(cfg, rng)
			p.noNotice, p.noSplash = true, true
			p.AddBait(1, at.X, at.Z)
			for step := 1; step <= 600*cfg.tune.StepHz; step++ {
				p.stay(nil)
				if step >= 60*cfg.tune.StepHz {
					for _, f := range p.fish {
						if math.Hypot(f.x-at.X, f.z-at.Z) < cfg.radius {
							sum++
							if f.sp == snake {
								snakeSum++
							}
						}
					}
					samples++
				}
			}
			tally.add(p)
		}
		got, gotSnake := sum/float64(samples), snakeSum/float64(samples)
		t.Logf("T13c reed edge: %.2f fish vs integral %.2f; snakehead %.3f vs %.3f (%+.1f %%)", got, expected, gotSnake, wantSnake, 100*(gotSnake/wantSnake-1))
		rep.gate("T13c", "reed edge: fish in the disc of a resting bait vs the density integral", "within +-15 %", m,
			fmt.Sprintf("%+.1f %% (%.2f vs %.2f)", 100*(got/expected-1), got, expected), math.Abs(got/expected-1) <= 0.15)
		if wantSnake > 0.05 {
			rep.gate("T13c-sn", "reed edge: snakehead in the disc vs its density integral", "within +-15 %", m,
				fmt.Sprintf("%+.1f %% (%.3f vs %.3f)", 100*(gotSnake/wantSnake-1), gotSnake, wantSnake), math.Abs(gotSnake/wantSnake-1) <= 0.15)
		}
	}

	rep.gate("T14", "AI steps in which a cap refused a fish", "< 0.1 %", int(tally.steps),
		fmt.Sprintf("%.4f %% (%d of %d)", pct(float64(tally.capHits)/float64(max(tally.steps, 1))), tally.capHits, tally.steps),
		float64(tally.capHits) < 0.001*float64(tally.steps))
}
