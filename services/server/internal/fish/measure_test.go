package fish

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"testing"
)

// The measurement targets of docs/content/fish-ai/phase-3-fish-ai.md,
// section 7, run on the real game data with fixed seeds. The design's
// numbers are assumptions that were only checked by throwaway scripts; this
// is their first measurement on the real implementation.
//
// How to read a result. Every target is a range the design gives; the test
// compares the measured value with that range and adds no tolerance of its
// own. With 4 000 casts a share is known to about +-0.8 percentage points
// (one standard error at 50 %) and a median wait to about +-1 s, so a value
// that sits within that distance of a bound is reported as marginal in the
// table. Seeds are fixed, so a result does not change from run to run.
//
// A target the real data does not meet is NOT loosened and the data is not
// tuned here: it is listed in knownGaps with the measured value and what
// would fix it, the subtest is skipped with that text, and the gap shows up
// in the test output. The data belongs to packages/game-data.

// knownGaps lists the targets the current data misses. Key: target id.
var knownGaps = map[string]string{}

type measurement struct {
	id, what, target, measured string
	n                          int
	ok                         bool
}

type report struct {
	t    *testing.T
	rows []measurement
	// gaps, when set, replaces knownGaps for this report (a test whose ids
	// repeat across subtests, such as the snakehead's per period).
	gaps map[string]string
}

// knownGap returns why id is a known gap of this report, if it is one.
func (r *report) knownGap(id string) (string, bool) {
	gaps := knownGaps
	if r.gaps != nil {
		gaps = r.gaps
	}
	why, ok := gaps[id]
	return why, ok
}

// gate records one target and runs it as a subtest.
func (r *report) gate(id, what, target string, n int, measured string, ok bool) {
	r.rows = append(r.rows, measurement{id, what, target, measured, n, ok})
	r.t.Run(id, func(t *testing.T) {
		if ok {
			if why, listed := r.knownGap(id); listed {
				t.Errorf("%s (%s) now meets its target (%s, measured %s) but is still listed as a known gap: %s", id, what, target, measured, why)
			}
			return
		}
		if why, listed := r.knownGap(id); listed {
			t.Skipf("KNOWN GAP %s (%s): target %s, measured %s over %d runs. %s", id, what, target, measured, n, why)
		}
		t.Errorf("%s (%s): target %s, measured %s over %d runs", id, what, target, measured, n)
	})
}

func (r *report) between(id, what string, n int, value, lo, hi float64, unit string) {
	r.gate(id, what, fmt.Sprintf("%g-%g %s", lo, hi, unit), n, fmt.Sprintf("%.1f %s", value, unit), value >= lo && value <= hi)
}

func (r *report) atLeast(id, what string, n int, value, lo float64, unit string) {
	r.gate(id, what, fmt.Sprintf(">= %g %s", lo, unit), n, fmt.Sprintf("%.1f %s", value, unit), value >= lo)
}

func (r *report) atMost(id, what string, n int, value, hi float64, unit string) {
	r.gate(id, what, fmt.Sprintf("<= %g %s", hi, unit), n, fmt.Sprintf("%.2f %s", value, unit), value <= hi)
}

func (r *report) print() {
	var b strings.Builder
	fmt.Fprintf(&b, "\n%-6s %-58s %-22s %-22s %6s  %s\n", "id", "what", "target", "measured", "runs", "result")
	for _, m := range r.rows {
		verdict := "pass"
		if !m.ok {
			verdict = "FAIL"
			if _, listed := r.knownGap(m.id); listed {
				verdict = "KNOWN GAP"
			}
		}
		fmt.Fprintf(&b, "%-6s %-58s %-22s %-22s %6d  %s\n", m.id, m.what, m.target, m.measured, m.n, verdict)
	}
	r.t.Log(b.String())
}

func pct(v float64) float64 { return 100 * v }

// fishFull turns on the expensive part: T11c's extra sampling, and three
// times the casts for T12:
//
//	go test ./internal/fish -run TestMeasurements -v -fish.full
//
// Without it T11c is skipped, visibly, and the rest (T12 included) takes
// one to two minutes per period of the day depending on the machine and its
// load (the periods run in parallel: about four minutes in all on a loaded
// 10-core machine); -fish.full adds about a minute.
var fishFull = flag.Bool("fish.full", false, "also run the slow fish AI measurements (T11c, and T12 on a larger sample)")

// fishSeed shifts the seeds of T12 and T33-T35, the targets whose value
// sits near a bound, to see how much a result depends on its seed. 0, the
// default, is the run the gates are judged on.
var fishSeed = flag.Uint64("fish.seed", 0, "seed offset for T12 and T33-T35 (0: the gated run)")

// fishPairPonds is the number of ponds on each side of T34.
const fishPairPonds = 50000

// medianWait is the median of waiting times that are only known to the AI
// step: a wait of w means the signal came in (w - step, w]. Taking the
// middle value would move in jumps of a whole step; this spreads the waits
// of the step the median falls in evenly over it. A cast without a signal
// (+Inf) counts as longer than any other.
func medianWait(waits []float64, step float64) float64 {
	sorted := append([]float64(nil), waits...)
	sort.Float64s(sorted)
	half := float64(len(sorted)) / 2
	at := sorted[min(len(sorted)-1, int(half))]
	if math.IsInf(at, 1) {
		return at
	}
	below := sort.SearchFloat64s(sorted, at)       // waits shorter than `at`
	upTo := sort.SearchFloat64s(sorted, at+step/2) // waits up to and including it
	return at - step + step*(half-float64(below))/float64(upTo-below)
}

// fishPeriods are the periods of the day TestMeasurements runs, each at the
// settled middle of the period (after the blend), in parallel.
var fishPeriods = flag.String("fish.periods", "day,dusk,night", "periods of the day TestMeasurements runs (comma separated)")

// periodTargets are the targets that differ by period
// (docs/content/world/day-night-weather.md v2.1 section 5). Dawn uses the
// same density set as dusk and is not measured separately.
type periodTargets struct {
	// T10: id -> [lo, hi] percent.
	mix map[string][2]float64
	// T9a [lo, hi] %, T9b [lo, hi] s, T9b2 >= %.
	t9a, t9b [2]float64
	t9b2     float64
	// T28: the regions that count, and the bound.
	t28Regions []string
	t28        float64
	// T37: ambient bubbles in the margin seen from the open shore at 130
	// deg, per minute; a lower bound, or an upper one when t37AtMost.
	t37       float64
	t37AtMost bool
	// T34 lower bound, x. 1.1 in every period since P8, the shared water
	// (docs/content/fish-ai/crowding.md; chosen by the user 2026-12-11/12):
	// two floats side by side still bite more slowly than one, but P8 keeps
	// the water they share at its density integral.
	t34 float64
}

var targetsByPeriod = map[string]periodTargets{
	"day": {
		mix: map[string][2]float64{
			"T10a": {82, 92}, "T10a2": {8, 16}, "T10b": {65, 82}, "T10b2": {14, 30},
			"T10c": {58, 74}, "T10c2": {16, 32}, "T10d": {70, 86}, "T10d2": {0, 18},
			"T10e": {52, 68}, "T10e2": {23, 39}, "T10e3": {0, 15},
			"T10f": {42, 58}, "T10f2": {32, 48}, "T10g": {73, 88},
		},
		t9a: [2]float64{8, 15}, t9b: [2]float64{110, 180}, t9b2: 70,
		t28Regions: []string{"shelf", "landing_bay"}, t28: 82,
		t37: 0.15, t37AtMost: true,
		t34: 1.1,
	},
	// The specification gives no T9 targets for dusk (its column is only
	// measured, and inside the day's ranges): the day's are used.
	"dusk": {
		mix: map[string][2]float64{
			"T10a": {82, 92}, "T10a2": {8, 16}, "T10b": {50, 66}, "T10b2": {35, 50},
			"T10c": {64, 80}, "T10c2": {12, 28}, "T10d": {66, 82}, "T10d2": {0, 20},
			"T10e": {52, 68}, "T10e2": {23, 39}, "T10e3": {0, 15},
			"T10f": {36, 52}, "T10f2": {38, 54}, "T10g": {70, 85},
		},
		t9a: [2]float64{8, 15}, t9b: [2]float64{110, 180}, t9b2: 70,
		t28Regions: []string{"shelf", "landing_bay", "margin"}, t28: 88,
		t37: 0.8,
		t34: 1.1,
	},
	"night": {
		mix: map[string][2]float64{
			"T10a": {70, 84}, "T10a2": {16, 30}, "T10b": {38, 54}, "T10b2": {42, 58},
			"T10c": {70, 86}, "T10c2": {6, 20}, "T10d": {74, 88}, "T10d2": {0, 14},
			"T10e": {52, 68}, "T10e2": {24, 40}, "T10e3": {0, 15},
			"T10f": {42, 58}, "T10f2": {36, 52}, "T10g": {73, 88},
		},
		t9a: [2]float64{16, 28}, t9b: [2]float64{60, 110}, t9b2: 85,
		t28Regions: []string{"shelf", "landing_bay", "margin"}, t28: 88,
		t37: 0.5,
		t34: 1.1,
	},
}

func TestMeasurements(t *testing.T) {
	if raceEnabled {
		// One goroutine per period, nothing shared but read-only data: the
		// race detector has nothing to find here and would make the run ten
		// times slower, or the samples too small to judge a target. The rule
		// tests do run under it.
		t.Skip("statistical measurements are not run under the race detector; run without -race")
	}
	for _, period := range strings.Split(*fishPeriods, ",") {
		period = strings.TrimSpace(period)
		targets, ok := targetsByPeriod[period]
		if !ok {
			t.Fatalf("-fish.periods: no targets for period %q", period)
		}
		t.Run(period, func(t *testing.T) {
			t.Parallel()
			measurePeriod(t, period, targets)
		})
	}
}

// measurePeriod runs every measurement with the time of day standing at the
// settled middle of one period.
func measurePeriod(t *testing.T, period string, tg periodTargets) {
	cfg := atPeriod(t, realConfig(t), period)
	t.Logf("period %s: phase %.0f s of %.0f", period, testPhase(cfg), cfg.DayLengthS())
	rep := &report{t: t}
	defer rep.print()
	tally := &totals{}
	n := runs(4000)

	// ---- T1-T7, T10: the first signal of a cast, by place.
	scenarios := []struct {
		id, name string
		at       place
	}{
		{"T1", "bay: from a spawn point, straight, 10-25 m", atBay},
		{"T2", "margin: 120-140 deg, 4-7 m", placeMargin},
		{"T3", "near shelf: 120-140 deg, 10-15 m", placeShelfNear},
		{"T4", "far shelf: 120-140 deg, 16-21 m", placeShelfFar},
		{"T5", "reed edge: 203-216 deg, 7-13 m", placeReed},
		{"T10f", "beyond the reeds: 203-216 deg, 16-21 m", placeOffReed},
		{"T6", "open water: 120-140 and 65-90 deg, 24-25 m", placeOpen},
	}
	first := map[string]*stats{}
	earliest := math.Inf(1)
	for i, sc := range scenarios {
		s := firstSignals(cfg, sc.at, n, uint64(100+i), tally)
		first[sc.id] = s
		earliest = math.Min(earliest, s.minWait)
		t.Logf("%-5s %-46s median %5.1f s (P10 %4.1f, P90 %5.1f)  <=60 s %5.1f %%  <=180 s %5.1f %%  earliest %4.1f s  mix %2.0f/%2.0f/%2.0f",
			sc.id, sc.name, s.quantile(0.5), s.quantile(0.1), s.quantile(0.9), pct(s.within(60)), pct(s.within(180)), s.minWait,
			pct(s.share(tilapia)), pct(s.share(carp)), pct(s.share(grass)))
	}
	rep.between("T1", "bay: median wait", n, first["T1"].quantile(0.5), 12, 20, "s")
	rep.between("T2", "margin: median wait", n, first["T2"].quantile(0.5), 20, 45, "s")
	rep.between("T3", "near shelf: median wait", n, first["T3"].quantile(0.5), 20, 45, "s")
	rep.between("T4", "far shelf: median wait", n, first["T4"].quantile(0.5), 20, 45, "s")
	rep.between("T5", "reed edge: median wait", n, first["T5"].quantile(0.5), 20, 45, "s")
	rep.atLeast("T6", "open water: casts with a signal within 180 s", n, pct(first["T6"].within(180)), 80, "%")
	rep.atLeast("T7", "earliest signal after landing, any scenario", n*len(scenarios), earliest, 7, "s")

	rep.atLeast("T1b", "bay: casts with a signal within 60 s", n, pct(first["T1"].within(60)), 98, "%")

	mix := func(id, from string, sp int, name string) {
		r := tg.mix[id]
		if id == "T10e" && hasSnakehead(cfg) {
			// With the snakehead in the zone the grass carp's bound is the
			// one of docs/content/species/snakehead.md section 5, as in
			// TestSnakeheadMeasurements, not the three-species one. The
			// snakehead takes its share from the three species in proportion
			// (measured: grass and carp both keep about 1 - snakehead share),
			// so T10e2 keeps the three-species bound, which the
			// specification does not change; at dusk it is near its floor.
			r = snakeheadTargets[period].grass
			name += " (snakehead in the zone)"
		}
		rep.between(id, name, first[from].signals, pct(first[from].share(sp)), r[0], r[1], "%")
	}
	mix("T10a", "T1", tilapia, "bay: first signal is tilapia")
	mix("T10a2", "T1", carp, "bay: first signal is carp")
	mix("T10b", "T2", tilapia, "margin: first signal is tilapia")
	mix("T10b2", "T2", carp, "margin: first signal is carp")
	mix("T10c", "T3", carp, "near shelf: first signal is carp")
	mix("T10c2", "T3", tilapia, "near shelf: first signal is tilapia")
	mix("T10d", "T4", carp, "far shelf: first signal is carp")
	mix("T10d2", "T4", tilapia, "far shelf: first signal is tilapia")
	mix("T10e", "T5", grass, "reed edge: first signal is grass carp")
	mix("T10e2", "T5", carp, "reed edge: first signal is carp")
	mix("T10e3", "T5", tilapia, "reed edge: first signal is tilapia")
	mix("T10f", "T10f", carp, "beyond the reeds: first signal is carp")
	mix("T10f2", "T10f", grass, "beyond the reeds: first signal is grass carp")
	mix("T10g", "T6", carp, "open water: first signal is carp")
	if hasSnakehead(cfg) {
		// Reported only: the reed-edge shares with the snakehead taken out,
		// against the three-species T10e/T10e2 bounds. A drop here with the
		// snakehead's share unchanged is a grass carp or carp regression that
		// the snakehead's wide T10e bound would not catch.
		reed := first["T5"]
		rest := 1 - reed.share(snake)
		if rest > 0 {
			t.Logf("T10e without the snakehead (report only): grass %.1f %% (three-species %v), carp %.1f %% (%v); snakehead %.1f %%",
				pct(reed.share(grass)/rest), tg.mix["T10e"], pct(reed.share(carp)/rest), tg.mix["T10e2"], pct(reed.share(snake)))
		}
	}

	// ---- T8, T9: a beginner at the bay who strikes and recasts.
	{
		rng := seeded(200)
		enough, signals, carpSignals := 0, 0, 0
		var firstCarp []float64
		for i := 0; i < n; i++ {
			count, carps, _ := baySession(cfg, rng, 180, tally)
			if count >= 5 {
				enough++
			}
			signals += count
			carpSignals += carps
		}
		// T9b needs a longer look: the first carp signal within 10 minutes.
		for i := 0; i < n; i++ {
			_, _, when := baySession(cfg, rng, 600, tally)
			firstCarp = append(firstCarp, when)
		}
		sort.Float64s(firstCarp)
		within300 := 0
		for _, w := range firstCarp {
			if w <= 300 {
				within300++
			}
		}
		t.Logf("bay session: %.2f signals per 180 s; first carp signal median %.0f s, within 180 s %.0f %%", float64(signals)/float64(n), firstCarp[len(firstCarp)/2], pct(float64(sort.SearchFloat64s(firstCarp, 180.0001))/float64(n)))
		rep.atLeast("T8", "bay, strike and recast: sessions with >= 5 signals in 180 s", n, pct(float64(enough)/float64(n)), 90, "%")
		rep.between("T9a", "bay sessions: share of signals that are carp", signals, pct(float64(carpSignals)/float64(signals)), tg.t9a[0], tg.t9a[1], "%")
		rep.between("T9b", "bay sessions: median time to the first carp signal", n, firstCarp[len(firstCarp)/2], tg.t9b[0], tg.t9b[1], "s")
		rep.atLeast("T9b2", "bay sessions: first carp signal within 300 s", n, pct(float64(within300)/float64(n)), tg.t9b2, "%")
	}

	// ---- T12: recasting must never beat leaving the bait alone.
	//
	// The four policies of a case are compared on the same casts: run i of
	// every policy has the same seed, so the float lands on the same spot
	// among the same fish and the runs only part ways at the first recast.
	// That takes most of the luck of the draw out of the comparison. At the
	// margin recasting every 60 s is nearly the same as leaving the bait
	// (most casts get a signal sooner), so the two means are within a few
	// percent and that case needs many casts to be judged against 95 %;
	// they are short ones. The other two cases are far from the bound and
	// their casts are long (up to the 1800 s cap), so they get fewer.
	// -fish.full triples every sample.
	{
		scale := 1
		if *fishFull {
			scale = 3
		}
		cases := []struct {
			id, name string
			at       place
			want     int
			casts    int
		}{
			{"T12a", "margin", placeMargin, -1, 6000},
			{"T12b", "near shelf", placeShelfNear, -1, 500},
			{"T12c", "reed edge, first GRASS CARP signal", placeReed, grass, 500},
		}
		for ci, c := range cases {
			m := c.casts * scale
			means := map[float64]float64{}
			for _, every := range []float64{math.Inf(1), 15, 30, 60} {
				times := make([]float64, m)
				for i := range times {
					rng := seeded(uint64(300+ci)<<32 + *fishSeed<<20 + uint64(i))
					times[i] = timeToSignal(cfg, rng, c.at, every, c.want, 1800, tally)
				}
				means[every] = mean(times)
			}
			leave := means[math.Inf(1)]
			t.Logf("%s %-36s mean time to signal: leave %.0f s; recast every 15 s %.0f, 30 s %.0f, 60 s %.0f (capped at 1800 s)", c.id, c.name, leave, means[15], means[30], means[60])
			best := math.Min(means[15], math.Min(means[30], means[60]))
			rep.gate(c.id, c.name+": fastest recasting policy vs leaving the bait", ">= 95 % of leaving", 4*m,
				fmt.Sprintf("%.0f %% (%.0f s vs %.0f s)", 100*best/leave, best, leave), best >= 0.95*leave)
		}
	}

	// Young baits are rare among the decisions above (a grass carp needs at
	// least 12 s to reach a decision), so T11c gets casts of its own: reed
	// edge, watched for the first 26 s only.
	if *fishFull {
		rng := seeded(350)
		for i := 0; i < runs(300000); i++ {
			p := newPond(cfg, rng)
			tally.attach(p)
			at := placeReed(cfg, rng)
			p.AddBait(1, at.X, at.Z)
			waitForBite(p, 1, 26)
			tally.add(p)
		}
	}

	// ---- T11: refusals (B4), from every decision made in the runs above.
	refusal := func(sp int) float64 { return pct(float64(tally.refusals[sp]) / float64(max(tally.decisions[sp], 1))) }
	rep.between("T11a", "tilapia: decisions that are refusals", tally.decisions[tilapia], refusal(tilapia), 7, 13, "%")
	rep.between("T11b", "carp: decisions that are refusals", tally.decisions[carp], refusal(carp), 27, 33, "%")
	grassRefusal := func(bucket int) float64 {
		return pct(float64(tally.grassRefuse[bucket]) / float64(max(tally.grassByAge[bucket], 1)))
	}
	if *fishFull {
		rep.between("T11c", "grass carp refusals, bait younger than 25 s", tally.grassByAge[0], grassRefusal(0), 66, 80, "%")
	} else {
		t.Run("T11c", func(t *testing.T) {
			t.Skipf("needs more samples than the default run collects (%d decisions so far): run with -fish.full", tally.grassByAge[0])
		})
	}
	rep.between("T11d", "grass carp refusals, bait 25-45 s old", tally.grassByAge[1], grassRefusal(1), 52, 64, "%")
	rep.between("T11e", "grass carp refusals, bait 60 s or older", tally.grassByAge[2], grassRefusal(2), 37, 43, "%")

	// ---- T13: the population around a bait that just sits there.
	{
		m := runs(300)
		// owner is the species that holds the spot's habitat, gated on its
		// own (-1: none).
		spots := []struct {
			id, name string
			at       Point
			owner    int
		}{
			{"T13a", "bay", Point{0, 24}, -1},
			{"T13b", "shelf", pointAt(cfg, 130, 15), carp},
			{"T13c", "reed edge", pointAt(cfg, 209, 7), grass},
			{"T13d", "margin", pointAt(cfg, 130, 4), -1},
			{"T13e", "open water", pointAt(cfg, 130, 30), -1},
		}
		for si, spot := range spots {
			rng := seeded(uint64(400 + si))
			expected := discIntegral(cfg, spot.at)
			sum, samples, atLanding := 0.0, 0, 0.0
			var bySpecies [maxSpecies]float64
			for i := 0; i < m; i++ {
				p := newPond(cfg, rng)
				p.noNotice, p.noSplash = true, true
				p.AddBait(1, spot.at.X, spot.at.Z)
				atLanding += float64(fishInDisc(p, spot.at))
				for step := 1; step <= 600*cfg.tune.StepHz; step++ {
					p.stay(nil)
					if step >= 60*cfg.tune.StepHz {
						sum += float64(fishInDisc(p, spot.at))
						samples++
						for _, f := range p.fish {
							if math.Hypot(f.x-spot.at.X, f.z-spot.at.Z) < cfg.radius {
								bySpecies[f.sp]++
							}
						}
					}
				}
				tally.add(p)
			}
			measured := sum / float64(samples)
			// The same per species, logged. The total can be right while the
			// species that owns the place is short and the others are over:
			// that was rule P4 until 2026-12-14 (a refused step drew a new
			// heading), which left the owner 10-13 % short at the shelf and
			// the reed edge in this measurement. The owner is gated at
			// +-9 %: with P4 turning the fish around it measures -7.5 to
			// +1.9 % over the three periods (300 runs, sampling error of a
			// few per cent), with the old rule -10.2 to -12.6 % for the reed
			// edge's grass carp and -10.9 % for the shelf's carp by day.
			for sp, species := range cfg.species {
				want := speciesIntegral(cfg, spot.at, sp)
				got := bySpecies[sp] / float64(samples)
				t.Logf("%s %-10s   %-12s %5.2f fish, the density gives %5.2f (%+.1f %%)", spot.id, spot.name, species.ID, got, want, 100*(got/want-1))
				if sp == spot.owner {
					rep.gate(spot.id+"-own", spot.name+": "+species.ID+" (owner) in the disc vs its density integral", "within +-9 %", m,
						fmt.Sprintf("%+.1f %% (%.2f vs %.2f)", 100*(got/want-1), got, want), math.Abs(got/want-1) <= 0.09)
				}
			}
			t.Logf("%s %-10s integral of density %.2f; at landing %.2f; mean over minutes 1-10 %.2f", spot.id, spot.name, expected, atLanding/float64(m), measured)
			rep.gate(spot.id, spot.name+": fish in the disc of a resting bait vs the density integral", "within +-15 %", m,
				fmt.Sprintf("%+.1f %% (%.2f vs %.2f)", 100*(measured/expected-1), measured, expected), math.Abs(measured/expected-1) <= 0.15)
		}
	}

	// ---- T15: no place in the lake expects more than 25 fish in a disc.
	{
		most, where := 0.0, Point{}
		lake := cfg.zone.World.Lake
		for x := lake.CenterX - lake.RadiusX; x <= lake.CenterX+lake.RadiusX; x += 3 {
			for z := lake.CenterZ - lake.RadiusZ; z <= lake.CenterZ+lake.RadiusZ; z += 3 {
				if !cfg.zone.World.InWater(x, z) {
					continue
				}
				if v := discIntegral(cfg, Point{x, z}); v > most {
					most, where = v, Point{x, z}
				}
			}
		}
		t.Logf("T15 largest expected count %.1f at (%.0f, %.0f)", most, where.X, where.Z)
		rep.atMost("T15", "largest expected number of fish in one disc, whole lake", 1, most, 25, "fish")
	}

	// ---- T16: recasting on one spot does not pump fish in.
	{
		m := runs(1000)
		rng := seeded(500)
		const casts = 20
		sums := make([]float64, casts)
		for i := 0; i < m; i++ {
			p := newPond(cfg, rng)
			at := atBay(cfg, rng)
			for c := 0; c < casts; c++ {
				p.AddBait(1, at.X, at.Z)
				sums[c] += float64(fishInDisc(p, at))
				for s := 0; s < 10*cfg.tune.StepHz; s++ {
					p.stay(nil)
				}
				p.RemoveBait(1)
				for s := 0; s < 2*cfg.tune.StepHz; s++ {
					p.stay(nil)
				}
			}
			tally.add(p)
		}
		firstCast, late := sums[0]/float64(m), mean(sums[casts/2:])/float64(m)
		rep.gate("T16", "bay: fish right after landing, casts 11-20 vs the first cast", "<= +5 %", m,
			fmt.Sprintf("%+.1f %% (%.2f vs %.2f)", 100*(late/firstCast-1), late, firstCast), late <= 1.05*firstCast)
	}

	// ---- T27-T30: ambient signs.
	{
		// Viewers everywhere, so every ambient sign is produced.
		var everywhere []Point
		lake := cfg.zone.World.Lake
		for x := lake.CenterX - lake.RadiusX; x <= lake.CenterX+lake.RadiusX; x += 20 {
			for z := lake.CenterZ - lake.RadiusZ; z <= lake.CenterZ+lake.RadiusZ; z += 20 {
				everywhere = append(everywhere, Point{x, z})
			}
		}
		steps := runs(400000)
		p := newPond(cfg, seeded(600))
		byKind := map[SignKind]map[string]int{SignDimples: {}, SignBubbles: {}, SignSwirl: {}}
		total := map[SignKind]int{}
		ringTotal, ringHit := 0, 0
		for i := 0; i < steps; i++ {
			_, signs := p.stay(everywhere)
			for _, s := range signs {
				region := cfg.zone.Habitats.Regions[cfg.zone.RegionAt(s.X, s.Z)].ID
				byKind[s.Kind][region]++
				total[s.Kind]++
				// The design's own figure for T28 was computed on the ring a
				// cast can reach (0-25 m from the shore), not the whole lake.
				if s.Kind == SignBubbles && cfg.zone.World.ShoreDistM(s.X, s.Z) < 25 {
					ringTotal++
					if slices.Contains(tg.t28Regions, region) {
						ringHit++
					}
				}
			}
		}
		share := func(kind SignKind, regions ...string) float64 {
			hit := 0
			for _, r := range regions {
				hit += byKind[kind][r]
			}
			return pct(float64(hit) / float64(max(total[kind], 1)))
		}
		rep.atLeast("T27", "ambient dimples in margin or landing_bay", total[SignDimples], share(SignDimples, "margin", "landing_bay"), 85, "%")
		// T28 is stated for the ring a cast can reach (within 25 m of the
		// shore), which is where a player on the bank sees signs. The
		// lake-wide share is lower, because the wide middle of the lake has
		// some carp too; it is logged for information.
		rep.atLeast("T28", "ambient bubbles in "+strings.Join(tg.t28Regions, " or ")+", within 25 m of the shore", ringTotal, pct(float64(ringHit)/float64(max(ringTotal, 1))), tg.t28, "%")
		t.Logf("T28 over the whole lake (for information): %.1f %% of %d ambient bubble signs are in shelf or landing_bay", share(SignBubbles, "shelf", "landing_bay"), total[SignBubbles])
		rep.atLeast("T29", "ambient swirls in reed_edge", total[SignSwirl], share(SignSwirl, "reed_edge"), 85, "%")

		stands := []struct {
			name string
			at   Point
		}{
			{"spawn side 270 deg, 4 m back", pointAt(cfg, 270, -4)},
			{"open shore 130 deg", pointAt(cfg, 130, -1)},
			{"reed arc 209 deg", pointAt(cfg, 209, -1)},
			{"reed arc 3 deg", pointAt(cfg, 3, -1)},
			{"open shore 75 deg", pointAt(cfg, 75, -1)},
			{"open shore 240 deg", pointAt(cfg, 240, -1)},
		}
		lo, hi := math.Inf(1), 0.0
		marginBubbles := 0.0 // T37: per minute, from the open shore at 130 deg
		for i, stand := range stands {
			p := newPond(cfg, seeded(uint64(610+i)))
			seen, bubbles := 0, 0
			for s := 0; s < steps; s++ {
				_, signs := p.stay([]Point{stand.at})
				for _, sg := range signs {
					if math.Hypot(sg.X-stand.at.X, sg.Z-stand.at.Z) >= cfg.ViewM() {
						t.Fatalf("an ambient sign %.1f m from the only viewer was produced", math.Hypot(sg.X-stand.at.X, sg.Z-stand.at.Z))
					}
					seen++
					if sg.Kind == SignBubbles && cfg.zone.Habitats.Regions[cfg.zone.RegionAt(sg.X, sg.Z)].ID == "margin" {
						bubbles++
					}
				}
			}
			minutes := float64(steps) * cfg.dt / 60
			perMin := float64(seen) / minutes
			t.Logf("T30 %-30s %.2f ambient signs per minute within view, %.2f of them bubbles in the margin", stand.name, perMin, float64(bubbles)/minutes)
			lo, hi = math.Min(lo, perMin), math.Max(hi, perMin)
			if stand.name == "open shore 130 deg" {
				marginBubbles = float64(bubbles) / minutes
			}
		}
		rep.gate("T30", fmt.Sprintf("ambient signs per minute seen from the bank, six places (viewM %g)", cfg.ViewM()), "2-6 per min at each", 6,
			fmt.Sprintf("%.1f-%.1f per min", lo, hi), lo >= 2 && hi <= 6)
		const t37What = "ambient bubbles in the margin per minute, seen from the open shore at 130 deg"
		if tg.t37AtMost {
			rep.atMost("T37", t37What, steps, marginBubbles, tg.t37, "per min")
		} else {
			rep.gate("T37", t37What, fmt.Sprintf(">= %g per min", tg.t37), steps, fmt.Sprintf("%.2f per min", marginBubbles), marginBubbles >= tg.t37)
		}

		// For information: what the same player is sent with a float out,
		// 22 m from where they stand. The signs around the float (within
		// fishAi.signs.floatViewM of it) come on top of what they see from
		// the bank. The player fishes as in T8: every bite ends at once and
		// the float is back on the same spot 5 s later.
		{
			floatView := cfg.tune.Signs.FloatViewM
			lo, hi, loNear, hiNear := math.Inf(1), 0.0, math.Inf(1), 0.0
			for i, stand := range stands {
				deg := cfg.zone.World.AngleDeg(stand.at.X, stand.at.Z)
				bait := pointAt(cfg, deg, 22+cfg.zone.World.ShoreDistM(stand.at.X, stand.at.Z))
				p := newPond(cfg, seeded(uint64(630+i)))
				p.AddBait(1, bait.X, bait.Z)
				sent, nearFloat := 0, 0
				span := steps / 4
				nextLanding := math.Inf(1)
				count := func(signs []Sign) {
					for _, sg := range signs {
						inSight := math.Hypot(sg.X-stand.at.X, sg.Z-stand.at.Z) < cfg.ViewM()
						byFloat := math.Hypot(sg.X-bait.X, sg.Z-bait.Z) < floatView
						if inSight || byFloat {
							sent++
						}
						if byFloat {
							nearFloat++
						}
					}
				}
				for s := 0; s < span; s++ {
					now := float64(s) * cfg.dt
					if !p.HasBait(1) && now >= nextLanding {
						count(p.AddBait(1, bait.X, bait.Z))
					}
					bites, signs := p.stay([]Point{stand.at})
					count(signs)
					if len(bites) > 0 {
						count(p.EndBite(1))
						nextLanding = now + 5
					}
				}
				minutes := float64(span) * cfg.dt / 60
				perMin, nearPerMin := float64(sent)/minutes, float64(nearFloat)/minutes
				t.Logf("T30 with a float 22 m out, %-30s %.2f signs per minute delivered, %.2f of them within %g m of the float", stand.name, perMin, nearPerMin, floatView)
				lo, hi = math.Min(lo, perMin), math.Max(hi, perMin)
				loNear, hiNear = math.Min(loNear, nearPerMin), math.Max(hiNear, nearPerMin)
			}
			t.Logf("T30 with a float 22 m out (for information): %.1f-%.1f signs per minute at the six places, of which %.1f-%.1f around the float", lo, hi, loNear, hiNear)
		}

		// For information, not a gate: the same with a shorter sight. The
		// camera may make signs hard to see beyond about 20 m.
		for _, viewM := range []float64{20, 30} {
			if viewM == cfg.ViewM() {
				continue
			}
			data := loadData(t)
			data.Fishing.FishAI.Signs.ViewM = viewM
			other, err := NewConfig(data, lakeID)
			if err != nil {
				t.Fatal(err)
			}
			atPeriod(t, other, period)
			lo, hi := math.Inf(1), 0.0
			for i, stand := range stands {
				p := newPond(other, seeded(uint64(610+i)))
				seen := 0
				for s := 0; s < steps; s++ {
					_, signs := p.stay([]Point{stand.at})
					seen += len(signs)
				}
				perMin := float64(seen) / (float64(steps) * other.dt / 60)
				lo, hi = math.Min(lo, perMin), math.Max(hi, perMin)
			}
			t.Logf("T30 with fishAi.signs.viewM = %g (for information): %.1f-%.1f ambient signs per minute at the six places (target 2-6)", viewM, lo, hi)
		}
	}

	// ---- T32: a carp announces itself with a trail of bubbles.
	{
		rng := seeded(700)
		carpBites, announced := 0, 0
		for i := 0; i < n; i++ {
			p := newPond(cfg, rng)
			at := placeShelfNear(cfg, rng)
			p.AddBait(1, at.X, at.Z)
			bubbles := map[uint64]int{}
			for step := 0; step < 180*cfg.tune.StepHz; step++ {
				bites, signs := p.stay(nil)
				for _, s := range signs {
					if s.Kind == SignBubbles && s.FishID != 0 {
						bubbles[s.FishID]++
					}
				}
				if len(bites) > 0 {
					if speciesIndex(cfg, bites[0].SpeciesID) == carp {
						carpBites++
						if bubbles[bites[0].FishID] >= 2 {
							announced++
						}
					}
					break
				}
			}
			tally.add(p)
		}
		rep.atLeast("T32", "carp bites preceded by >= 2 bubble signs of that very fish", carpBites, pct(float64(announced)/float64(max(carpBites, 1))), 60, "%")
	}

	// ---- T32b: a grass carp shows one swirl on its way in, in the share of
	// approaches its data says (signs.approach.chance). The design gives no
	// number for this; the range is that chance +-10 points, so that the
	// value in the data is what a player gets.
	{
		rng := seeded(710)
		chance := cfg.species[grass].AI.Signs.Approach.Chance
		grassBites, announced := 0, 0
		for i := 0; i < n; i++ {
			p := newPond(cfg, rng)
			at := placeReed(cfg, rng)
			p.AddBait(1, at.X, at.Z)
			swirled := map[uint64]bool{}
			approaching := map[uint64]bool{}
			for step := 0; step < 180*cfg.tune.StepHz; step++ {
				clear(approaching)
				for _, f := range p.fish {
					if f.state == Approaching {
						approaching[f.id] = true
					}
				}
				bites, signs := p.stay(nil)
				for _, s := range signs {
					// Only a sign given during the approach: a roaming fish's
					// own swirl (G3) is not what announces it.
					if s.Kind == SignSwirl && approaching[s.FishID] {
						swirled[s.FishID] = true
					}
				}
				if len(bites) > 0 {
					if speciesIndex(cfg, bites[0].SpeciesID) == grass {
						grassBites++
						if swirled[bites[0].FishID] {
							announced++
						}
					}
					break
				}
			}
			tally.add(p)
		}
		rep.between("T32b", "reed edge: grass carp bites preceded by that fish's approach swirl", grassBites, pct(float64(announced)/float64(max(grassBites, 1))), 100*chance-10, 100*chance+10, "%")
	}

	// ---- T33-T35: two players.
	//
	// Each target is a ratio of two median waits, and each median is
	// measured here, in the same way: the same place, the same limit of
	// 180 s, the same number of ponds. A wait is only known to the AI step
	// (0.5 s), so the median is interpolated inside the step it falls in
	// (medianWait). T34's value was close to its bound before P8, so it takes many
	// more ponds than the other two: with 4 000 the ratio moved by +-0.04
	// from seed to seed, more than its distance from the bound.
	{
		// alone: the median wait for the first signal of a single float.
		alone := func(at place, seed uint64, ponds int) float64 {
			rng := seeded(seed + *fishSeed<<20)
			waits := make([]float64, 0, ponds)
			for i := 0; i < ponds; i++ {
				p := newPond(cfg, rng)
				a := at(cfg, rng)
				p.AddBait(1, a.X, a.Z)
				wait, _, ok := waitForBite(p, 1, 180)
				if !ok {
					wait = math.Inf(1)
				}
				tally.add(p)
				waits = append(waits, wait)
			}
			return medianWait(waits, cfg.dt)
		}
		// pair: the same with a second float; both waits count when both
		// floats are in the same water.
		pair := func(at place, second func(cfg *Config, a Point, r Rand) Point, seed uint64, both bool, ponds int) float64 {
			rng := seeded(seed + *fishSeed<<20)
			var waits []float64
			for i := 0; i < ponds; i++ {
				p := newPond(cfg, rng)
				a := at(cfg, rng)
				b := second(cfg, a, rng)
				p.AddBait(1, a.X, a.Z)
				p.AddBait(2, b.X, b.Z)
				// Indexed by owner; bites end in the order the pond gave
				// them, so a run does not depend on anything but its seed.
				got := [3]float64{1: math.Inf(1), 2: math.Inf(1)}
				left := 2
				for step := 1; step <= 180*cfg.tune.StepHz && left > 0; step++ {
					bites, _ := p.stay(nil)
					var ended []uint32
					for _, bite := range bites {
						got[bite.Owner] = float64(step) * cfg.dt
						left--
						ended = append(ended, bite.Owner)
					}
					for _, owner := range ended {
						p.EndBite(owner)
					}
				}
				tally.add(p)
				waits = append(waits, got[1])
				if both {
					waits = append(waits, got[2])
				}
			}
			return medianWait(waits, cfg.dt)
		}
		beside := func(cfg *Config, a Point, r Rand) Point { return Point{a.X + 3, a.Z} }
		far := func(cfg *Config, a Point, r Rand) Point {
			deg := cfg.zone.World.AngleDeg(a.X, a.Z) - 55
			x, z := cfg.zone.World.PointAt(deg, cfg.zone.World.ShoreDistM(a.X, a.Z))
			if math.Hypot(x-a.X, z-a.Z) < 28 {
				panic("test bug: the far bait is closer than 28 m")
			}
			return Point{x, z}
		}
		if *fishSeed != 0 {
			t.Logf("T12 and T33-T35 with seed offset %d", *fishSeed)
		}
		many := runs(fishPairPonds)
		soloBay, bay := alone(atBay, 810, n), pair(atBay, beside, 800, true, n)
		soloShelf, shelf := alone(placeShelfNear, 811, many), pair(placeShelfNear, beside, 801, true, many)
		soloApart, apart := alone(placeShelfNear, 812, n), pair(placeShelfNear, far, 802, false, n)
		rep.gate("T33", "bay, two floats 3 m apart: median wait vs alone", "<= 1.4 x", 3*n, fmt.Sprintf("%.3f x (%.2f s vs %.2f s)", bay/soloBay, bay, soloBay), bay <= 1.4*soloBay)
		rep.gate("T34", "near shelf, two floats 3 m apart: median wait vs alone", fmt.Sprintf(">= %g x", tg.t34), 3*many, fmt.Sprintf("%.3f x (%.2f s vs %.2f s)", shelf/soloShelf, shelf, soloShelf), shelf >= tg.t34*soloShelf)
		rep.gate("T35", "near shelf, a second float >= 28 m away: median wait vs alone", "within +-10 %", 2*n, fmt.Sprintf("%+.1f %% (%.2f s vs %.2f s)", 100*(apart/soloApart-1), apart, soloApart), math.Abs(apart/soloApart-1) <= 0.10)
	}

	// ---- T14: the cap of P2 is a safety net, not a rule that shapes play.
	rep.gate("T14", "AI steps in which a cap refused a fish", "< 0.1 %", int(tally.steps),
		fmt.Sprintf("%.4f %% (%d of %d)", pct(float64(tally.capHits)/float64(max(tally.steps, 1))), tally.capHits, tally.steps),
		float64(tally.capHits) < 0.001*float64(tally.steps))
}

// speciesIntegral is discIntegral for one species.
func speciesIntegral(cfg *Config, c Point, sp int) float64 {
	const cell = 0.5
	total := 0.0
	for x := -cfg.radius + cell/2; x < cfg.radius; x += cell {
		for z := -cfg.radius + cell/2; z < cfg.radius; z += cell {
			if math.Hypot(x, z) < cfg.radius {
				total += cfg.density(sp, c.X+x, c.Z+z) / 100 * cell * cell
			}
		}
	}
	return total
}

func pointAt(cfg *Config, deg, shoreDist float64) Point {
	x, z := cfg.zone.World.PointAt(deg, shoreDist)
	return Point{x, z}
}

// baySession plays a beginner at the bay for lengthS seconds: every signal
// is struck at once (the bite ends in the step it starts) and the float is
// on the water again 5 s later, on the same spot. It returns the number of
// signals, how many were carp, and when the first carp signal came (+Inf if
// none).
func baySession(cfg *Config, rng Rand, lengthS float64, tally *totals) (signals, carpSignals int, firstCarp float64) {
	p := newPond(cfg, rng)
	tally.attach(p)
	at := atBay(cfg, rng)
	p.AddBait(1, at.X, at.Z)
	firstCarp = math.Inf(1)
	nextLanding := math.Inf(1)
	for step := 1; float64(step)*cfg.dt <= lengthS; step++ {
		now := float64(step) * cfg.dt
		if !p.HasBait(1) && now >= nextLanding {
			p.AddBait(1, at.X, at.Z)
		}
		bites, _ := p.stay(nil)
		if len(bites) > 0 {
			signals++
			if speciesIndex(cfg, bites[0].SpeciesID) == carp {
				carpSignals++
				firstCarp = math.Min(firstCarp, now)
			}
			p.EndBite(1)
			nextLanding = now + 5
		}
	}
	tally.add(p)
	return signals, carpSignals, firstCarp
}

// timeToSignal measures a policy: cast at one spot; if nothing has bitten
// recastEveryS seconds after the float landed, retrieve and have the float
// on the water again 2 s later (+Inf: never retrieve). It returns the time
// to the first signal of the wanted species (-1: any), at most capS. A
// signal of another species ends that cast like any bite and the float
// lands again 5 s later, for every policy alike.
func timeToSignal(cfg *Config, rng Rand, at place, recastEveryS float64, want int, capS float64, tally *totals) float64 {
	p := newPond(cfg, rng)
	tally.attach(p)
	defer tally.add(p)
	pt := at(cfg, rng)
	p.AddBait(1, pt.X, pt.Z)
	landed, nextLanding := 0.0, math.Inf(1)
	for step := 1; float64(step)*cfg.dt <= capS; step++ {
		now := float64(step) * cfg.dt
		if !p.HasBait(1) && now >= nextLanding {
			p.AddBait(1, pt.X, pt.Z)
			landed = now
		}
		bites, _ := p.stay(nil)
		if len(bites) > 0 {
			if want < 0 || speciesIndex(cfg, bites[0].SpeciesID) == want {
				return now
			}
			p.EndBite(1)
			nextLanding = now + 5
			continue
		}
		if p.HasBait(1) && now-landed >= recastEveryS {
			p.RemoveBait(1)
			nextLanding = now + 2
		}
	}
	return capS
}
