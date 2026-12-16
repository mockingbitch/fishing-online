package fish

import (
	"flag"
	"fmt"
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
)

// Measurements of P8, the shared water (docs/content/fish-ai/crowding.md),
// with crowds of bots that strike every bite at once. They are not part of
// make test: each scenario takes minutes, the whole set about an hour on a
// many-core machine. Every case runs twice on the same seeds, with P8
// ("P8") and without it ("old", the rule before P8), and compares the
// waits with those of one angler alone at the very same seats. A wait runs
// from the landing that starts a sequence of casts (the first cast, or the
// first after a bite) to the bite; waits of the first 10 minutes are left
// out.
//
//	cd services/server && go test -count=1 -timeout 180m ./internal/fish -run TestCrowdMeasure -v \
//	    -fish.crowd=c1,c1r,c1k,bay,c3,c4,c5,cpu [-fish.crowd.periods=day,dusk,night] [-fish.crowd.seeds=N] [-fish.crowd.seed=K]
//	cd services/server && go test -count=1 -timeout 60m ./internal/fish -run TestCrowdMeasure -v -fish.crowd=snake -data.fixture=snakehead-lake
//
// With -fish.crowd.gate the test also fails when a P8 row misses its target
// in crowdTargets (the "old" rows are never checked). Without it the test
// only prints, as before.
//
// Scenarios:
//
//	c1    lake, 130 deg, floats 6 and 12 m from the shore, 2.9 m apart,
//	      2/4/8 anglers, 30 s between a bite and the next cast.
//	c1r   c1 with 4 and 8 anglers who all cast again when nothing bit
//	      15/30/45/60 s after landing (out of the water 2 s).
//	c1k   flat-channel fixture, 24 anglers 4.5 m apart, floats 4/14/24 m
//	      from the near bank.
//	bay   the landing bay: 4 and 8 spawn points, cast 15 m, 5 s between a
//	      bite and the next cast.
//	snake snakehead-lake fixture at dusk: 4 anglers 3 m apart on the reed
//	      edge (209 deg, 7 m).
//	c3    two anglers 3/8/14/20 m apart, 6 and 12 m out; mean wait ratio
//	      with a 95 % interval over seeds.
//	c4    one angler and a helper 3/8/14/20 m away who casts again every
//	      7/10/15/25/40 s; the angler's mean wait vs alone.
//	c5    in a crowd of 2 or 8, the middle angler casts again every
//	      15/30/60 s when nothing bit; mean wait vs leaving the float.
//	cpu   P8's work: disc tests per AI step and step time; 24 floats on the
//	      channel, the same 24 casting again every 15 s, 12 pairs spread
//	      around the lake.
var (
	crowdScenarios = flag.String("fish.crowd", "", "TestCrowdMeasure scenarios, comma separated: c1, c1r, c1k, bay, snake, c3, c4, c5, cpu (empty: skip)")
	crowdSeeds     = flag.Int("fish.crowd.seeds", 0, "TestCrowdMeasure: seeds per case (0: the scenario's default)")
	crowdHours     = flag.Float64("fish.crowd.hours", 2, "TestCrowdMeasure: simulated hours per run")
	crowdPeriods   = flag.String("fish.crowd.periods", "day", "TestCrowdMeasure: periods of the day for c1, c1r, c1k, bay, c3 (settled middle of each)")
	crowdSeedBase  = flag.Uint64("fish.crowd.seed", 0, "TestCrowdMeasure: seed offset")
	crowdGate      = flag.Bool("fish.crowd.gate", false, "TestCrowdMeasure: fail when a P8 row misses its target in crowdTargets (off: only print)")
)

const crowdWarmS = 600.0

// crowdTarget bounds one statistic of the P8 rows, both ends inclusive.
type crowdTarget struct {
	stat     string
	min, max float64
}

// crowdTargets are the targets of docs/content/fish-ai/crowding.md, section
// "Mục tiêu sau khi cài" (the settled rule: tau 20 s, bait counted once
// settled). Every number is assumed: set from measurements of these bots on
// the real code (48 seeds x 2 h, day / dusk / night) to catch regressions,
// not from a playtest, which may change them. Keep them in step with that
// table. Only the P8 rows are checked, and only with -fish.crowd.gate.
//
// Not checked: c1r rows with X = 0 (the same crowd as C1 on other seeds; the
// C1r target is about casting again), the waits > 180 s of c1r and c1k (no
// target, see the backlog), T34 (TestMeasurements, not this test).
var crowdTargets = map[string]crowdTarget{
	"C1":      {"median wait / alone", math.Inf(-1), 1.9},
	"C1t":     {"inner seats, % of waits > 180 s", math.Inf(-1), 15},
	"C1r":     {"median wait / alone (X > 0)", math.Inf(-1), 2.6},
	"C1k":     {"median wait / alone", math.Inf(-1), 2.2},
	"Bay":     {"median wait / alone", math.Inf(-1), 1.7},
	"C2":      {"C1 rows: largest |share with company - share alone| of a species, points", math.Inf(-1), 10},
	"C2 top":  {"C1 rows: share of the species most common alone minus the largest other share, points (>= 0: still the most common)", 0, math.Inf(1)},
	"C2s":     {"snakehead share of bites, %", 15, 35},
	"C2s med": {"median wait / alone", math.Inf(-1), 1.5},
	"C3":      {"apart >= 14 m: mean over seeds of (mean wait / alone)", 0.95, 1.10},
	"C4":      {"the angler's pooled mean wait / alone (the \"mean x\" column)", 0.85, math.Inf(1)},
	"C5":      {"rc > 0: mean wait, % of leaving the float", 100, math.Inf(1)},
	"CPU p99": {"AI step p99, us (depends on the machine and its load)", math.Inf(-1), 2000},
}

// crowdGateChecks and crowdGateFails count the checks of one TestCrowdMeasure.
var crowdGateChecks, crowdGateFails int

// crowdCheck fails the test when v misses target code; where names the row.
// A NaN (no bites) misses every target.
func crowdCheck(t *testing.T, code, where string, v float64) {
	t.Helper()
	if !*crowdGate {
		return
	}
	tg, ok := crowdTargets[code]
	if !ok {
		t.Fatalf("crowd gate: no target %q", code)
	}
	crowdGateChecks++
	if v >= tg.min && v <= tg.max {
		return
	}
	crowdGateFails++
	var want string
	switch {
	case math.IsInf(tg.min, -1):
		want = fmt.Sprintf("<= %g", tg.max)
	case math.IsInf(tg.max, 1):
		want = fmt.Sprintf(">= %g", tg.min)
	default:
		want = fmt.Sprintf("%g to %g", tg.min, tg.max)
	}
	t.Errorf("crowd gate %s, %s: %s = %.3f, target %s (crowding.md, Mục tiêu sau khi cài; assumed)", code, where, tg.stat, v, want)
}

// medianRatio is the median wait with company over the median alone.
func medianRatio(c, solo *waitStats) float64 {
	return quantileOf(c.all, 0.5) / quantileOf(solo.all, 0.5)
}

// mixShares returns each species' share of the bites in points.
func mixShares(cfg *Config, mix [maxSpecies]int) []float64 {
	tot := 0
	for _, c := range mix {
		tot += c
	}
	out := make([]float64, len(cfg.species))
	for sp := range out {
		out[sp] = 100 * float64(mix[sp]) / float64(max(tot, 1))
	}
	return out
}

// checkMix checks C2 on one C1 row: no species' share moves more than the
// target, and the species most common alone stays the most common.
func checkMix(t *testing.T, cfg *Config, where string, c, solo *waitStats) {
	t.Helper()
	with, alone := mixShares(cfg, c.mix), mixShares(cfg, solo.mix)
	worst, top := 0.0, 0
	for sp := range with {
		worst = math.Max(worst, math.Abs(with[sp]-alone[sp]))
		if alone[sp] > alone[top] {
			top = sp
		}
	}
	other := math.Inf(-1)
	for sp := range with {
		if sp != top {
			other = math.Max(other, with[sp])
		}
	}
	crowdCheck(t, "C2", where, worst)
	crowdCheck(t, "C2 top", where+" ("+cfg.species[top].ID+")", with[top]-other)
}

// crowdRules are the two rules every case runs with.
var crowdRules = []struct {
	name   string
	shared bool
}{{"P8", true}, {"old", false}}

// seatResult is what one seat of a run saw.
type seatResult struct {
	waits []float64
	mix   [maxSpecies]int
}

// crowdOutcome is one run.
type crowdOutcome struct {
	seats    []seatResult
	counters Counters
	steps    int
	// cpu only: per AI step after the warm-up, its duration and P8's disc
	// tests.
	stepUs, discTests []float64
}

// runSeats plays bots on one pond for hours and returns their waits. A bot
// strikes a bite in the step it comes; its float is back restS seconds
// later; with recastS > 0 it takes the float out when nothing bit recastS
// seconds after landing and casts again 2 s later.
func runSeats(cfg *Config, seats []crowdSeat, hours float64, seed uint64, shared, timing bool) crowdOutcome {
	p := newPond(cfg, seeded(seed))
	p.noShared = !shared
	n := len(seats)
	out := crowdOutcome{seats: make([]seatResult, n)}
	in := make([]bool, n)
	next := make([]float64, n)
	landed := make([]float64, n)
	seqStart := make([]float64, n)
	for i := range next {
		next[i] = float64(i) * 1.3
		seqStart[i] = -1
	}
	steps := int(hours * 3600 / cfg.dt)
	owners := make([]uint32, 0, n)
	for step := 1; step <= steps; step++ {
		t := float64(step) * cfg.dt
		for i, s := range seats {
			switch {
			case !in[i] && t >= next[i]:
				p.AddBait(uint32(i+1), s.at.X, s.at.Z)
				in[i], landed[i] = true, t
				if seqStart[i] < 0 {
					seqStart[i] = t
				}
			case in[i] && s.recastS > 0 && t-landed[i] >= s.recastS:
				p.RemoveBait(uint32(i + 1))
				in[i], next[i] = false, t+2
			}
		}
		var t0 time.Time
		tests := p.Counters.SharedDiscTests
		if timing {
			t0 = time.Now()
		}
		bites, _ := p.stay(nil)
		if timing && t > crowdWarmS {
			out.stepUs = append(out.stepUs, float64(time.Since(t0).Nanoseconds())/1e3)
			out.discTests = append(out.discTests, float64(p.Counters.SharedDiscTests-tests))
		}
		owners = owners[:0]
		for _, b := range bites {
			i := int(b.Owner - 1)
			if t > crowdWarmS {
				out.seats[i].waits = append(out.seats[i].waits, t-seqStart[i])
				out.seats[i].mix[speciesIndex(cfg, b.SpeciesID)]++
			}
			seqStart[i] = -1
			owners = append(owners, b.Owner)
		}
		for _, o := range owners {
			p.EndBite(o)
			in[o-1], next[o-1] = false, t+seats[o-1].restS
		}
	}
	out.counters, out.steps = p.Counters, steps
	return out
}

// jobs runs functions on every core and waits for them.
func jobs(fns []func()) {
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for _, fn := range fns {
		wg.Add(1)
		sem <- struct{}{}
		go func(fn func()) {
			defer func() { <-sem; wg.Done() }()
			fn()
		}(fn)
	}
	wg.Wait()
}

// lakeSeats returns n points at shore distance d around angle deg of the
// lake, centred on it, `space` metres apart (chord).
func lakeSeats(cfg *Config, deg, d float64, n int, space float64) []Point {
	w := cfg.zone.World
	step := 0.01
	for k := 0; k < 60; k++ {
		x0, z0 := w.PointAt(deg, d)
		x1, z1 := w.PointAt(deg+step, d)
		step *= space / math.Hypot(x1-x0, z1-z0)
	}
	out := make([]Point, n)
	for i := range out {
		x, z := w.PointAt(deg+(float64(i)-float64(n-1)/2)*step, d)
		out[i] = Point{x, z}
	}
	return out
}

// lakeSeatAt returns the point at shore distance d that is `along` metres
// (chord) from the point at angle deg.
func lakeSeatAt(cfg *Config, deg, d, along float64) Point {
	w := cfg.zone.World
	x0, z0 := w.PointAt(deg, d)
	if along == 0 {
		return Point{x0, z0}
	}
	step := 0.01
	for k := 0; k < 60; k++ {
		x1, z1 := w.PointAt(deg+step, d)
		step *= along / math.Hypot(x1-x0, z1-z0)
	}
	x, z := w.PointAt(deg+step, d)
	return Point{x, z}
}

func seatsOf(at []Point, restS, recastS float64) []crowdSeat {
	out := make([]crowdSeat, len(at))
	for i, a := range at {
		out[i] = crowdSeat{a, restS, recastS}
	}
	return out
}

// waitStats is a pool of waits.
type waitStats struct {
	all   []float64
	inner []float64 // seats other than the two ends of a row (all seats for two or fewer)
	mix   [maxSpecies]int
	seed  []float64 // mean wait of each seed's run
}

func (w *waitStats) add(o crowdOutcome) {
	n := len(o.seats)
	var run []float64
	for i, s := range o.seats {
		w.all = append(w.all, s.waits...)
		run = append(run, s.waits...)
		if n <= 2 || (i > 0 && i < n-1) {
			w.inner = append(w.inner, s.waits...)
		}
		for sp := range s.mix {
			w.mix[sp] += s.mix[sp]
		}
	}
	w.seed = append(w.seed, mean(run))
}

func quantileOf(v []float64, q float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[min(len(s)-1, int(q*float64(len(s))))]
}

func overS(v []float64, lim float64) float64 {
	n := 0
	for _, x := range v {
		if x > lim {
			n++
		}
	}
	return 100 * float64(n) / float64(max(len(v), 1))
}

// seedRatio is the mean over seeds of (mean wait with company / mean wait
// alone) and the half width of its 95 % interval (normal, over seeds).
func seedRatio(with, alone []float64) (m, half float64) {
	var r []float64
	for i := range with {
		if i < len(alone) && alone[i] > 0 && !math.IsNaN(with[i]) {
			r = append(r, with[i]/alone[i])
		}
	}
	if len(r) < 2 {
		return math.NaN(), math.NaN()
	}
	m = mean(r)
	ss := 0.0
	for _, x := range r {
		ss += (x - m) * (x - m)
	}
	return m, 1.96 * math.Sqrt(ss/float64(len(r)-1)/float64(len(r)))
}

func mixString(cfg *Config, mix [maxSpecies]int) string {
	tot := 0
	for _, c := range mix {
		tot += c
	}
	var parts []string
	for sp := range cfg.species {
		parts = append(parts, fmt.Sprintf("%.0f", 100*float64(mix[sp])/float64(max(tot, 1))))
	}
	return strings.Join(parts, "/")
}

func seedsOr(def int) int {
	if *crowdSeeds > 0 {
		return *crowdSeeds
	}
	return def
}

func crowdSeed(parts ...float64) uint64 {
	s := 1000 + *crowdSeedBase*1_000_003
	for i, v := range parts {
		s = s*31 + uint64(int64(v*10)) + uint64(i)*7919
	}
	return s
}

// soloStats runs every seat alone (P8 cannot act with one float) and pools
// the waits; seed s of the result is the mean over the seats' runs.
func soloStats(cfg *Config, seats []crowdSeat, seeds int, tag float64) *waitStats {
	runsOf := make([][]crowdOutcome, seeds)
	var fns []func()
	for s := 0; s < seeds; s++ {
		runsOf[s] = make([]crowdOutcome, len(seats))
		for i := range seats {
			fns = append(fns, func() {
				runsOf[s][i] = runSeats(cfg, seats[i:i+1], *crowdHours, crowdSeed(tag, float64(s), float64(i), 1), true, false)
			})
		}
	}
	jobs(fns)
	st := &waitStats{}
	for s := range runsOf {
		var seedAll []float64
		for i, o := range runsOf[s] {
			sr := o.seats[0]
			st.all = append(st.all, sr.waits...)
			seedAll = append(seedAll, sr.waits...)
			if len(seats) <= 2 || (i > 0 && i < len(seats)-1) {
				st.inner = append(st.inner, sr.waits...)
			}
			for sp := range sr.mix {
				st.mix[sp] += sr.mix[sp]
			}
		}
		st.seed = append(st.seed, mean(seedAll))
	}
	return st
}

// crowdStats runs the seats together under both rules.
func crowdStats(cfg *Config, seats []crowdSeat, seeds int, tag float64) map[string]*waitStats {
	out := map[string]*waitStats{}
	runsOf := map[string][]crowdOutcome{}
	var fns []func()
	for _, rule := range crowdRules {
		rs := make([]crowdOutcome, seeds)
		runsOf[rule.name] = rs
		for s := 0; s < seeds; s++ {
			fns = append(fns, func() {
				rs[s] = runSeats(cfg, seats, *crowdHours, crowdSeed(tag, float64(s), 2), rule.shared, false)
			})
		}
	}
	jobs(fns)
	for _, rule := range crowdRules {
		st := &waitStats{}
		for _, o := range runsOf[rule.name] {
			st.add(o)
		}
		out[rule.name] = st
	}
	return out
}

// logCompare prints one line per rule: the crowd against the same seats alone.
func logCompare(t *testing.T, cfg *Config, label string, crowd map[string]*waitStats, solo *waitStats) {
	t.Helper()
	for _, rule := range crowdRules {
		c := crowd[rule.name]
		mr, half := seedRatio(c.seed, solo.seed)
		t.Logf("%-28s %-3s bites %6d | median %6.1f s x%.2f | p90 %6.1f s x%.2f | inner >180 s %5.1f %% (same seats alone %4.1f %%), inner p90 x%.2f | mean x%.2f (seeds %.2f +-%.2f) | mix %s (alone %s)",
			label, rule.name, len(c.all), quantileOf(c.all, 0.5), quantileOf(c.all, 0.5)/quantileOf(solo.all, 0.5),
			quantileOf(c.all, 0.9), quantileOf(c.all, 0.9)/quantileOf(solo.all, 0.9),
			overS(c.inner, 180), overS(solo.inner, 180), quantileOf(c.inner, 0.9)/quantileOf(solo.inner, 0.9),
			mean(c.all)/mean(solo.all), mr, half, mixString(cfg, c.mix), mixString(cfg, solo.mix))
	}
}

func TestCrowdMeasure(t *testing.T) {
	if *crowdScenarios == "" {
		t.Skip("P8 crowd measurements: run with -fish.crowd=<scenarios> (see crowd_measure_test.go)")
	}
	if raceEnabled {
		t.Skip("statistical measurement: run without -race")
	}
	t.Logf("hours %.1f per run, seed offset %d, warm-up %.0f s; ratios are against the same seats alone", *crowdHours, *crowdSeedBase, crowdWarmS)
	crowdGateChecks, crowdGateFails = 0, 0
	if *crowdGate {
		defer func() {
			t.Logf("crowd gate: %d checks of P8 rows, %d missed their target (crowdTargets, assumed)", crowdGateChecks, crowdGateFails)
		}()
	}
	for _, sc := range strings.Split(*crowdScenarios, ",") {
		sc = strings.TrimSpace(sc)
		start := time.Now()
		switch sc {
		case "c1":
			forPeriods(t, crowdC1)
		case "c1r":
			forPeriods(t, crowdC1Recast)
		case "c1k":
			forPeriods(t, crowdChannel)
		case "bay":
			forPeriods(t, crowdBay)
		case "snake":
			crowdSnake(t)
		case "c3":
			forPeriods(t, crowdC3)
		case "c4":
			crowdHelper(t)
		case "c5":
			crowdRecastInCrowd(t)
		case "cpu":
			crowdCPU(t)
		default:
			t.Fatalf("-fish.crowd: unknown scenario %q", sc)
		}
		t.Logf("scenario %s took %s", sc, time.Since(start).Round(time.Second))
	}
}

func forPeriods(t *testing.T, fn func(t *testing.T, period string)) {
	for _, period := range strings.Split(*crowdPeriods, ",") {
		fn(t, strings.TrimSpace(period))
	}
}

func lakeAt(t *testing.T, period string) *Config {
	return atPeriod(t, realConfig(t), period)
}

func crowdC1(t *testing.T, period string) {
	cfg := lakeAt(t, period)
	seeds := seedsOr(12)
	t.Logf("== C1 %s: lake 130 deg, 2.9 m apart, rest 30 s, %d seeds", period, seeds)
	for _, d := range []float64{6, 12} {
		for _, n := range []int{2, 4, 8} {
			seats := seatsOf(lakeSeats(cfg, 130, d, n, 2.9), 30, 0)
			solo := soloStats(cfg, seats, seeds, 100+d*10+float64(n))
			crowd := crowdStats(cfg, seats, seeds, 100+d*10+float64(n))
			logCompare(t, cfg, fmt.Sprintf("C1 %s d=%2.0f n=%d", period, d, n), crowd, solo)
			where := fmt.Sprintf("C1 period=%s d=%g m n=%d", period, d, n)
			crowdCheck(t, "C1", where, medianRatio(crowd["P8"], solo))
			crowdCheck(t, "C1t", where, overS(crowd["P8"].inner, 180))
			checkMix(t, cfg, where, crowd["P8"], solo)
		}
	}
}

func crowdC1Recast(t *testing.T, period string) {
	cfg := lakeAt(t, period)
	seeds := seedsOr(12)
	t.Logf("== C1r %s: lake 130 deg, 2.9 m apart, rest 30 s, everybody casts again after X s without a bite (0: never), %d seeds", period, seeds)
	for _, d := range []float64{6, 12} {
		for _, n := range []int{4, 8} {
			for _, x := range []float64{0, 15, 30, 45, 60} {
				seats := seatsOf(lakeSeats(cfg, 130, d, n, 2.9), 30, x)
				solo := soloStats(cfg, seats, seeds, 200+d*10+float64(n)+x*100)
				crowd := crowdStats(cfg, seats, seeds, 200+d*10+float64(n)+x*100)
				logCompare(t, cfg, fmt.Sprintf("C1r %s d=%2.0f n=%d X=%2.0f", period, d, n, x), crowd, solo)
				if x > 0 {
					crowdCheck(t, "C1r", fmt.Sprintf("C1r period=%s d=%g m n=%d X=%g s", period, d, n, x), medianRatio(crowd["P8"], solo))
				}
			}
		}
	}
}

func channelAt(t *testing.T, period string) *Config {
	data, err := gamedata.Load(gamedatatest.FixtureDir(t, gameDataDir, "flat-channel"))
	if err != nil {
		t.Fatalf("load the flat-channel fixture: %v", err)
	}
	cfg, err := NewConfig(data, "channel_flat_01")
	if err != nil {
		t.Fatal(err)
	}
	return atPeriod(t, cfg, period)
}

// channelSeats: n floats `space` apart, centred on x = 0, d metres from the
// near bank (z = 10).
func channelSeats(n int, d, space float64) []Point {
	out := make([]Point, n)
	for i := range out {
		out[i] = Point{(float64(i) - float64(n-1)/2) * space, 10 + d}
	}
	return out
}

func crowdChannel(t *testing.T, period string) {
	cfg := channelAt(t, period)
	seeds := seedsOr(12)
	t.Logf("== C1k %s: flat-channel fixture, 24 anglers 4.5 m apart, rest 30 s, %d seeds", period, seeds)
	for _, d := range []float64{4, 14, 24} {
		seats := seatsOf(channelSeats(24, d, 4.5), 30, 0)
		solo := soloStats(cfg, seats, seeds, 300+d)
		crowd := crowdStats(cfg, seats, seeds, 300+d)
		logCompare(t, cfg, fmt.Sprintf("C1k %s d=%2.0f n=24", period, d), crowd, solo)
		crowdCheck(t, "C1k", fmt.Sprintf("C1k period=%s d=%g m n=24", period, d), medianRatio(crowd["P8"], solo))
	}
}

func crowdBay(t *testing.T, period string) {
	cfg := lakeAt(t, period)
	seeds := seedsOr(12)
	spawns := cfg.zone.World.SpawnPoints
	t.Logf("== Bay %s: spawn points, cast 15 m straight ahead, rest 5 s, %d seeds", period, seeds)
	for _, n := range []int{4, 8} {
		if n > len(spawns) {
			t.Fatalf("only %d spawn points", len(spawns))
		}
		from := (len(spawns) - n) / 2
		var at []Point
		for _, s := range spawns[from : from+n] {
			at = append(at, Point{s.X, s.Z + 15})
		}
		seats := seatsOf(at, 5, 0)
		solo := soloStats(cfg, seats, seeds, 400+float64(n))
		crowd := crowdStats(cfg, seats, seeds, 400+float64(n))
		logCompare(t, cfg, fmt.Sprintf("Bay %s n=%d", period, n), crowd, solo)
		crowdCheck(t, "Bay", fmt.Sprintf("Bay period=%s cast 15 m n=%d", period, n), medianRatio(crowd["P8"], solo))
	}
}

func crowdSnake(t *testing.T) {
	cfg := realConfig(t)
	if !hasSnakehead(cfg) {
		t.Skip("scenario snake needs -data.fixture=snakehead-lake")
	}
	cfg = atPeriod(t, cfg, "dusk")
	seeds := seedsOr(12)
	t.Logf("== Snakehead: snakehead-lake fixture, dusk, reed edge 209 deg 7 m, 3 m apart, rest 30 s, %d seeds (mix: tilapia/carp/grass/snakehead %%)", seeds)
	for _, n := range []int{4} {
		seats := seatsOf(lakeSeats(cfg, 209, 7, n, 3), 30, 0)
		solo := soloStats(cfg, seats, seeds, 500+float64(n))
		crowd := crowdStats(cfg, seats, seeds, 500+float64(n))
		logCompare(t, cfg, fmt.Sprintf("Snake dusk n=%d", n), crowd, solo)
		where := fmt.Sprintf("C2s period=dusk d=7 m n=%d", n)
		crowdCheck(t, "C2s", where, mixShares(cfg, crowd["P8"].mix)[snake])
		crowdCheck(t, "C2s med", where, medianRatio(crowd["P8"], solo))
	}
}

func crowdC3(t *testing.T, period string) {
	cfg := lakeAt(t, period)
	seeds := seedsOr(48)
	t.Logf("== C3 %s: two anglers, rest 30 s, %d seeds; mean ratio = mean over seeds of (mean wait of the pair / mean wait of the same seats alone), 95 %% interval over seeds", period, seeds)
	for _, d := range []float64{6, 12} {
		for _, space := range []float64{3, 8, 14, 20} {
			seats := seatsOf(lakeSeats(cfg, 130, d, 2, space), 30, 0)
			solo := soloStats(cfg, seats, seeds, 600+d*10+space)
			crowd := crowdStats(cfg, seats, seeds, 600+d*10+space)
			for _, rule := range crowdRules {
				c := crowd[rule.name]
				m, half := seedRatio(c.seed, solo.seed)
				t.Logf("C3 %s d=%2.0f apart %2.0f m %-3s bites %6d | mean ratio %.3f +-%.3f | pooled mean x%.3f | median x%.3f",
					period, d, space, rule.name, len(c.all), m, half, mean(c.all)/mean(solo.all), quantileOf(c.all, 0.5)/quantileOf(solo.all, 0.5))
				if rule.name == "P8" && space >= 14 {
					crowdCheck(t, "C3", fmt.Sprintf("C3 period=%s d=%g m n=2 apart %g m", period, d, space), m)
				}
			}
		}
	}
}

func crowdHelper(t *testing.T) {
	cfg := lakeAt(t, "day")
	seeds := seedsOr(24)
	t.Logf("== C4 day: one angler (rest 30 s) at 130 deg and a helper along the shore who casts again every E s (and 2 s after a bite of its own); the angler's mean wait vs alone, %d seeds", seeds)
	for _, d := range []float64{6, 12} {
		angler := lakeSeatAt(cfg, 130, d, 0)
		alone := soloStats(cfg, []crowdSeat{{angler, 30, 0}}, seeds, 700+d)
		for _, every := range []float64{7, 10, 15, 25, 40} {
			for _, h := range []float64{3, 8, 14, 20} {
				helper := lakeSeatAt(cfg, 130, d, h)
				seats := []crowdSeat{{angler, 30, 0}, {helper, 2, every}}
				runsOf := map[string][]crowdOutcome{}
				var fns []func()
				for _, rule := range crowdRules {
					rs := make([]crowdOutcome, seeds)
					runsOf[rule.name] = rs
					for s := 0; s < seeds; s++ {
						fns = append(fns, func() {
							rs[s] = runSeats(cfg, seats, *crowdHours, crowdSeed(700+d, float64(s), 2, every, h), rule.shared, false)
						})
					}
				}
				jobs(fns)
				line := fmt.Sprintf("C4 d=%2.0f every %2.0f s helper at %2.0f m:", d, every, h)
				var gate float64
				for _, rule := range crowdRules {
					var all, seedMeans []float64
					for _, o := range runsOf[rule.name] {
						all = append(all, o.seats[0].waits...)
						seedMeans = append(seedMeans, mean(o.seats[0].waits))
					}
					m, half := seedRatio(seedMeans, alone.seed)
					line += fmt.Sprintf(" %s mean x%.3f (seeds %.3f +-%.3f), median x%.3f, bites %d;", rule.name, mean(all)/mean(alone.all), m, half, quantileOf(all, 0.5)/quantileOf(alone.all, 0.5), len(all))
					if rule.name == "P8" {
						gate = mean(all) / mean(alone.all)
					}
				}
				t.Log(line)
				crowdCheck(t, "C4", fmt.Sprintf("C4 period=day d=%g m n=2 helper at %g m casts every %g s", d, h, every), gate)
			}
		}
	}
}

func crowdRecastInCrowd(t *testing.T) {
	cfg := lakeAt(t, "day")
	seeds := seedsOr(48)
	t.Logf("== C5 day: the middle angler of a row 2.9 m apart casts again after rc s without a bite (others rest 30 s and never do); the middle angler's mean wait from the first cast of a sequence, vs rc = 0, %d seeds", seeds)
	for _, d := range []float64{6, 12} {
		for _, n := range []int{2, 8} {
			at := lakeSeats(cfg, 130, d, n, 2.9)
			who := n / 2
			base := map[string]float64{}
			for _, rc := range []float64{0, 15, 30, 60} {
				seats := seatsOf(at, 30, 0)
				seats[who].recastS = rc
				runsOf := map[string][]crowdOutcome{}
				var fns []func()
				for _, rule := range crowdRules {
					rs := make([]crowdOutcome, seeds)
					runsOf[rule.name] = rs
					for s := 0; s < seeds; s++ {
						fns = append(fns, func() {
							rs[s] = runSeats(cfg, seats, *crowdHours, crowdSeed(800+d*10+float64(n), float64(s), rc), rule.shared, false)
						})
					}
				}
				jobs(fns)
				line := fmt.Sprintf("C5 d=%2.0f n=%d rc=%2.0f:", d, n, rc)
				for _, rule := range crowdRules {
					var all []float64
					for _, o := range runsOf[rule.name] {
						all = append(all, o.seats[who].waits...)
					}
					if rc == 0 {
						base[rule.name] = mean(all)
					}
					line += fmt.Sprintf(" %s mean %.1f s (%.0f %% of leaving it, n=%d);", rule.name, mean(all), 100*mean(all)/base[rule.name], len(all))
					if rule.name == "P8" && rc > 0 {
						crowdCheck(t, "C5", fmt.Sprintf("C5 period=day d=%g m n=%d rc=%g s", d, n, rc), 100*mean(all)/base[rule.name])
					}
				}
				t.Log(line)
			}
		}
	}
}

func crowdCPU(t *testing.T) {
	type cpuCase struct {
		name  string
		cfg   *Config
		seats []crowdSeat
	}
	channel := channelAt(t, "day")
	lake := lakeAt(t, "day")
	var pairs []Point
	for k := 0; k < 12; k++ {
		a := lakeSeatAt(lake, float64(k)*30, 10, 0)
		pairs = append(pairs, a, Point{a.X + 3, a.Z})
	}
	cases := []cpuCase{
		{"channel 24 floats 4.5 m apart, d 14", channel, seatsOf(channelSeats(24, 14, 4.5), 30, 0)},
		{"channel 24 floats, all cast again every 15 s", channel, seatsOf(channelSeats(24, 14, 4.5), 30, 15)},
		{"lake 12 pairs 3 m apart around the lake", lake, seatsOf(pairs, 30, 0)},
		{"lake 8 floats 2.9 m apart, d 12", lake, seatsOf(lakeSeats(lake, 130, 12, 8, 2.9), 30, 0)},
	}
	t.Logf("== CPU: one hour each, seed 42; disc tests are all of P8's (measurements, fish in O, births); times depend on the machine and its load")
	for _, c := range cases {
		for _, rule := range crowdRules {
			o := runSeats(c.cfg, c.seats, 1, crowdSeed(42), rule.shared, true)
			sort.Float64s(o.stepUs)
			maxTests := 0.0
			for _, v := range o.discTests {
				maxTests = math.Max(maxTests, v)
			}
			t.Logf("CPU %-46s %-3s step mean %6.1f us p99 %6.1f max %7.1f | P8 disc tests per AI step mean %7.0f max %7.0f | measurements %d/h | born %d removed %d",
				c.name, rule.name, mean(o.stepUs), quantileOf(o.stepUs, 0.99), o.stepUs[len(o.stepUs)-1],
				mean(o.discTests), maxTests, o.counters.SharedRecomputes, o.counters.SharedBorn, o.counters.SharedRemoved)
			if rule.name == "P8" {
				crowdCheck(t, "CPU p99", "CPU period=day "+c.name, quantileOf(o.stepUs, 0.99))
			}
		}
	}
}
