package session

import (
	"flag"
	"fmt"
	"math"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ufj/server/internal/fish"
	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
	"github.com/ufj/server/internal/progress"
)

// TestJourneyMeasure measures the whole loop of docs/design/phase-5-journal.md
// step 8: wait for a bite, strike, fight, land, cast again; on a real room
// (step() called directly, no network, no clock), the real game data and the
// real weight classes. It answers two questions of
// docs/content/progression/phase-5-journal-and-hooks.md (sections 2 and 7):
//
//   - how many minutes of play until the first trophy-class fish, per spot;
//   - the share of each weight class among fish that are LANDED, next to the
//     share among fish that are HOOKED (they differ if heavy fish break the
//     line more often).
//
// The bot is better than any person, so every time is a LOWER BOUND:
//
//   - it strikes at the first tick of the take window, read from the bite
//     script the server holds (strikeAngler below), so no bite is missed;
//   - it fights with the policy "reel unless the drag slips" at the initial
//     drag, which is known to win nearly every fight (docs/content/backlog.md);
//   - between a result and the next cast it adds only a fixed human handling
//     time (journeyHandlingS, assumed) on top of the server's cast cooldown;
//   - it never moves: it stands on its spot and casts the same distance.
//
// Not run under -race (one goroutine per room, nothing shared to race on;
// the detector would make it ten times slower). Seeds are fixed: the same
// flags give the same table.
//
//	go test ./internal/session -run TestJourneyMeasure -v -count=1
//	go test ./internal/session -run TestJourneyMeasure -v -count=1 -journey.seeds=400 -journey.seed=7
//	go test ./internal/session -run TestJourneyMeasure -v -count=1 -journey.start=night
//
// -journey.start picks the time of day the runs start at (docs/content/
// backlog.md, "Bài đo người mới vào ban đêm"): a newcomer arriving at dawn,
// dusk or night. Without it the runs start at noon and the output is the
// Phase 5 table unchanged; with it (noon included) the output adds the start
// phase and a block on the time to the first fish landed.
var (
	journeySeeds   = flag.Int("journey.seeds", 200, "runs per spot of TestJourneyMeasure")
	journeySeedOff = flag.Uint("journey.seed", 0, "seed offset of TestJourneyMeasure (0: the reported run)")
	journeyStart   = flag.String("journey.start", "", "start time of TestJourneyMeasure: noon (the default start, ClockTicks.Midday), a period id such as dawn, day, dusk, night (the settled middle of the period: the middle of its part after the density blend, as -fish.crowd.periods), or a fraction of the day in [0, 1); when set, the first-fish block is printed too")
)

// journeyFirstFishMin is the newcomer target the first-fish block counts
// against: PLAN.md section 2.6, "Người chơi mới phải câu được con cá đầu
// tiên trong vòng 3 phút" (also day-night-weather.md section 11 for a
// newcomer at night). The bot strikes perfectly, so reaching it here is
// necessary, not sufficient.
const journeyFirstFishMin = 3.0

const (
	// journeyHandlingS is the human handling time added before every cast,
	// after the cast cooldown has run out: unhook, look, aim. Assumed
	// (2026-12-03), not measured on a person.
	journeyHandlingS = 3.0
	// journeyRateMin: every run plays at least this long; the per-minute
	// rates and the class shares count only what happened in this window,
	// so a run's length never depends on its own catches.
	journeyRateMin = 30.0
	// journeyCapMin: after the window a run goes on only until it has a
	// trophy of its spot's species and of any species, and at most this
	// long. A run without one by then is censored (counts as > cap).
	journeyCapMin = 240.0
)

type journeySpot struct {
	region  string // habitat region the float lands in
	target  string // species whose trophy this spot is about
	standX  float64
	standZ  float64
	floatX  float64
	floatZ  float64
	yaw     float64
	power   float64
	distM   float64
	species []string
}

// strikeAngler is the real angler with one addition: at OfferBite it builds
// the very bite script the angler is about to build, from a copy of the
// angler's random stream, so the bot knows when the take window opens.
// Everything else, the strike verdict included, is the real angler's.
type strikeAngler struct {
	*fishing.Angler
	rng  *fishing.RNG
	data *gamedata.Data

	windowStart float64 // take window start of the current bite, seconds
	species     string
	weightG     uint32 // the hooked fish's weight, also when it is lost
	last        fishing.Event
}

func (a *strikeAngler) OfferBite(speciesID string, weightKg float64) bool {
	if a.Angler.View().Phase == fishing.PhaseWaiting {
		if sp := a.data.SpeciesByID(speciesID); sp != nil && !math.IsNaN(weightKg) && !math.IsInf(weightKg, 0) {
			clone := *a.rng
			script := fishing.MakeBiteScript(sp, a.data.Fishing.BiteLeadInS, a.data.Fishing.SettleS, &clone)
			a.windowStart = script.WindowStart
			w := min(max(weightKg, sp.WeightKg[0]), sp.WeightKg[1])
			a.species, a.weightG = speciesID, uint32(math.Round(w*1000))
		}
	}
	return a.Angler.OfferBite(speciesID, weightKg)
}

func (a *strikeAngler) Tick() fishing.Event {
	ev := a.Angler.Tick()
	if ev.Kind == fishing.EventResult {
		a.last = ev
	}
	return ev
}

type journeyCatch struct {
	species string
	class   string
	outcome fishing.Outcome
	cause   fishing.BreakCause
	atS     float64 // game time of the result
	fightS  float64
}

type journeyRun struct {
	catches   []journeyCatch
	lengthS   float64
	misses    int // strikes that did not hook: must stay 0
	other     int // results other than a hooked fish (should be 0)
	firstTrop map[string]float64
	firstAny  float64
	// firstFish is the time of the first fish landed, of any species and
	// class; firstFishSp its species. firstOwn is the first fish landed of
	// each species. Recorded only: they never change what the bot does.
	firstFish   float64
	firstFishSp string
	firstOwn    map[string]float64
}

func journeySpots(t *testing.T, data *gamedata.Data) []journeySpot {
	t.Helper()
	zone := data.Zones[lakeID]
	w := zone.World
	span := zone.Fishing.CastDistanceM
	mk := func(region, target string, standX, standZ, floatX, floatZ float64) journeySpot {
		dx, dz := floatX-standX, floatZ-standZ
		d := math.Hypot(dx, dz)
		s := journeySpot{region: region, target: target, standX: standX, standZ: standZ,
			yaw: math.Atan2(dx, dz), power: (d - span[0]) / (span[1] - span[0]), distM: d}
		// The float lands where Cast puts it, not exactly on the aim point.
		s.floatX, s.floatZ = standX+math.Sin(s.yaw)*d, standZ+math.Cos(s.yaw)*d
		if s.power < 0 || s.power > 1 {
			t.Fatalf("%s: cast distance %.1f m outside %v", region, d, span)
		}
		if w.InWater(standX, standZ) {
			t.Fatalf("%s: stand point (%.1f, %.1f) is in the water", region, standX, standZ)
		}
		if ri := zone.RegionAt(s.floatX, s.floatZ); ri < 0 || zone.Habitats.Regions[ri].ID != region {
			t.Fatalf("%s: float (%.1f, %.1f) lands in region %d, not %s", region, s.floatX, s.floatZ, ri, region)
		}
		return s
	}
	shelfSX, shelfSZ := w.PointAt(130, -2)
	shelfFX, shelfFZ := w.PointAt(130, 12)
	reedSX, reedSZ := w.PointAt(209, -2)
	reedFX, reedFZ := w.PointAt(209, 10)
	return []journeySpot{
		// The bay: from the middle of the spawn line straight out, 15 m.
		mk("landing_bay", "tilapia", 0, 6, 0, 21),
		// Near shelf: 130 deg, float 12 m from the shore (fish T3: 10-15 m).
		mk("shelf", "common_carp", shelfSX, shelfSZ, shelfFX, shelfFZ),
		// Reed edge: on the reeds_southwest arc, float 10 m out (fish T5: 7-13 m).
		mk("reed_edge", "grass_carp", reedSX, reedSZ, reedFX, reedFZ),
	}
}

// playJourney runs one room with one bot on one spot. The room's wall clock
// starts at start and turns with the ticks: the day goes round while the bot
// fishes (Phase 6).
func playJourney(t *testing.T, data *gamedata.Data, fishCfg *fishing.Config, rules *progress.Rules, spot journeySpot, seed uint32, start time.Time) journeyRun {
	return playJourneyFor(t, data, fishCfg, rules, spot, seed, start, journeyRateMin, journeyCapMin)
}

// playJourneyFor is playJourney with the rate window and the cap in minutes.
func playJourneyFor(t *testing.T, data *gamedata.Data, fishCfg *fishing.Config, rules *progress.Rules, spot journeySpot, seed uint32, start time.Time, rateMin, capMin float64) journeyRun {
	pondCfg, err := fish.NewConfig(data, lakeID)
	if err != nil {
		panic(err)
	}
	cfg := DefaultConfig()
	cfg.NewRand = countingStreams(seed)
	var tick uint64
	// Fake clock tied to the tick: catch records carry game time, never the
	// wall clock, and the world clock turns at exactly game speed.
	cfg.Now = func() time.Time { return tickTime(start, tick) }
	r := newRoom(data.Zones[lakeID], fishCfg, pondCfg, mustWorld(t, data, cfg), cfg, quietLogger)
	r.dataHash = data.Hash
	var sa *strikeAngler
	r.newAngler = func(rng fishing.Rand) angler {
		sa = &strikeAngler{Angler: fishing.NewAngler(fishCfg, rng), rng: rng.(*fishing.RNG), data: data}
		return sa
	}
	peer := NewPeer(256)
	id, _, reason, ok := r.join(joinReq("Bot"), peer)
	if !ok {
		panic(fmt.Sprintf("join rejected: %v", reason))
	}
	p := r.find(id)
	p.state.X, p.state.Z = spot.standX, spot.standZ

	hz := float64(TickRateHz)
	handling := uint64(math.Round(journeyHandlingS * hz))
	rateTicks := uint64(rateMin * 60 * hz)
	capTicks := uint64(capMin * 60 * hz)

	run := journeyRun{firstTrop: map[string]float64{}, firstAny: math.Inf(1), firstFish: math.Inf(1), firstOwn: map[string]float64{}}
	readyAt := uint64(0) // tick at which the handling of the next cast is over
	castable := false
	reeling := false
	struck := false
	for tick = 1; ; tick++ {
		if tick > rateTicks {
			_, haveTarget := run.firstTrop[spot.target]
			if (haveTarget && !math.IsInf(run.firstAny, 1)) || tick > capTicks {
				break
			}
		}
		v := sa.View()
		switch v.Phase {
		case fishing.PhaseIdle:
			// Handling starts when the cooldown has run out.
			if sa.CastCooldown() == 0 && !castable {
				castable, readyAt = true, tick+handling
			}
			if castable && tick >= readyAt {
				r.fish(id, FishCommand{Kind: FishCast, Yaw: spot.yaw, Power: spot.power})
				castable = false
			}
		case fishing.PhaseBiting:
			if !struck && float64(v.PhaseTicks)/hz >= sa.windowStart {
				r.fish(id, FishCommand{Kind: FishStrike})
				struck = true
			}
		case fishing.PhaseFighting:
			want := v.SlipSpeedMs <= 0
			if want != reeling {
				r.fish(id, FishCommand{Kind: FishReel, Reeling: want})
				reeling = want
			}
		}
		sa.last = fishing.Event{}
		r.step()
		for drained := false; !drained; {
			select {
			case <-peer.Out():
			default:
				drained = true
			}
		}
		if r.find(id) == nil {
			panic("bot lost its seat")
		}
		ev := sa.last
		if ev.Kind != fishing.EventResult {
			continue
		}
		res := ev.Result
		reeling, struck, castable = false, false, false
		atS := float64(tick) / hz
		switch res.Outcome {
		case fishing.OutcomeLanded, fishing.OutcomeLineBreak, fishing.OutcomeHookLost:
			sp := data.SpeciesByID(sa.species)
			c := journeyCatch{species: sa.species, class: data.Progression.ClassOf(sp, sa.weightG), outcome: res.Outcome,
				cause: res.BreakCause, atS: atS, fightS: float64(res.FightTicks) / hz}
			if res.Outcome == fishing.OutcomeLanded {
				if res.WeightG != sa.weightG || res.SpeciesID != sa.species {
					panic(fmt.Sprintf("landed %s %d g, bot saw %s %d g", res.SpeciesID, res.WeightG, sa.species, sa.weightG))
				}
				if math.IsInf(run.firstFish, 1) {
					run.firstFish, run.firstFishSp = atS, c.species
				}
				if _, seen := run.firstOwn[c.species]; !seen {
					run.firstOwn[c.species] = atS
				}
				if got := rules.ClassID(res.SpeciesID, res.WeightG); got != c.class {
					panic(fmt.Sprintf("progress.Rules class %q, gamedata class %q", got, c.class))
				}
				if c.class == "trophy" {
					if _, seen := run.firstTrop[c.species]; !seen {
						run.firstTrop[c.species] = atS
					}
					run.firstAny = min(run.firstAny, atS)
				}
			}
			if tick <= rateTicks {
				run.catches = append(run.catches, c)
			}
		case fishing.OutcomeMissEarly, fishing.OutcomeMissLate:
			run.misses++
		default:
			run.other++
		}
	}
	run.lengthS = float64(min(tick-1, capTicks)) / hz
	return run
}

func TestJourneyMeasure(t *testing.T) {
	if raceEnabled {
		t.Skip("full-loop measurement is not run under the race detector; run without -race")
	}
	if testing.Short() {
		t.Skip("full-loop measurement skipped in -short")
	}
	data := loadData(t)
	fishCfg, err := fishing.NewConfig(data, lakeID, TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := progress.NewRules(data)
	if err != nil {
		t.Fatal(err)
	}
	spots := journeySpots(t, data)
	n := *journeySeeds
	if n < 1 {
		t.Fatal("-journey.seeds must be >= 1")
	}

	// Every run starts at midday unless -journey.start says otherwise (Phase
	// 6: before, 00:00 UTC, which is now dawn); the day then turns while the
	// bot fishes.
	start, startPhaseS := journeyStartAt(t, data)
	began := time.Now()
	runs := make([][]journeyRun, len(spots))
	type job struct{ si, i int }
	jobs := make(chan job)
	var wg sync.WaitGroup
	for w := 0; w < runtime.GOMAXPROCS(0); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				seed := uint32(1_000_000*(j.si+1)) + uint32(*journeySeedOff)*10_000 + uint32(j.i)*8 + 1
				runs[j.si][j.i] = playJourney(t, data, fishCfg, rules, spots[j.si], seed, start)
			}
		}()
	}
	for si := range spots {
		runs[si] = make([]journeyRun, n)
		for i := 0; i < n; i++ {
			jobs <- job{si, i}
		}
	}
	close(jobs)
	wg.Wait()

	var b strings.Builder
	fmt.Fprintf(&b, "\nFull loop, %d runs per spot, seed offset %d, handling %.0f s per cast (assumed), perfect strike, policy reel-unless-slipping. Wall time %s.\n",
		n, *journeySeedOff, journeyHandlingS, time.Since(began).Round(time.Second))
	fmt.Fprintf(&b, "Rates and shares: first %.0f min of every run. First trophy: runs go on to %.0f min at most; '>cap' = not reached.\n", journeyRateMin, journeyCapMin)
	if *journeyStart != "" {
		b.WriteString(journeyStartNote(data, *journeyStart, startPhaseS))
	}

	quant := func(xs []float64, q float64) string {
		s := append([]float64(nil), xs...)
		sort.Float64s(s)
		v := s[min(len(s)-1, int(math.Ceil(q*float64(len(s))))-1)]
		if math.IsInf(v, 1) {
			return ">cap"
		}
		return fmt.Sprintf("%.1f", v/60)
	}
	for si, spot := range spots {
		rs := runs[si]
		fmt.Fprintf(&b, "\n== %s (stand %.1f,%.1f; float %.1f,%.1f; cast %.1f m) ==\n", spot.region, spot.standX, spot.standZ, spot.floatX, spot.floatZ, spot.distM)
		misses, other := 0, 0
		var trop = map[string][]float64{}
		var anyT []float64
		for _, sp := range data.Species {
			trop[sp.ID] = nil
		}
		type tally struct {
			hooked, landed     int
			hookedBy, landedBy map[string]int
			lostBy             map[string]int
			breaks, hookLost   int
			fightLanded        []float64
		}
		bySp := map[string]*tally{}
		for _, sp := range data.Species {
			bySp[sp.ID] = &tally{hookedBy: map[string]int{}, landedBy: map[string]int{}, lostBy: map[string]int{}}
		}
		casts := 0
		for _, r := range rs {
			misses += r.misses
			other += r.other
			for id := range trop {
				if v, ok := r.firstTrop[id]; ok {
					trop[id] = append(trop[id], v)
				} else {
					trop[id] = append(trop[id], math.Inf(1))
				}
			}
			anyT = append(anyT, r.firstAny)
			for _, c := range r.catches {
				casts++
				tl := bySp[c.species]
				tl.hooked++
				tl.hookedBy[c.class]++
				switch c.outcome {
				case fishing.OutcomeLanded:
					tl.landed++
					tl.landedBy[c.class]++
					tl.fightLanded = append(tl.fightLanded, c.fightS)
				case fishing.OutcomeLineBreak:
					tl.breaks++
					tl.lostBy[c.class]++
				case fishing.OutcomeHookLost:
					tl.hookLost++
					tl.lostBy[c.class]++
				}
			}
		}
		if misses > 0 {
			t.Errorf("%s: %d strikes at the window start did not hook; the strike bot is out of step with the angler", spot.region, misses)
		}
		if other > 0 {
			t.Errorf("%s: %d results that were neither a hooked fish nor a missed strike", spot.region, other)
		}
		minutes := float64(n) * journeyRateMin
		landedAll := 0
		for _, tl := range bySp {
			landedAll += tl.landed
		}
		fmt.Fprintf(&b, "hooked fish %d, landed %d in %.0f run-minutes: %.2f landed/min\n", casts, landedAll, minutes, float64(landedAll)/minutes)
		fmt.Fprintf(&b, "%-12s %8s %8s %8s %8s %8s\n", "first trophy", "median", "p90", "reached", "", "")
		order := []string{spot.target}
		for _, sp := range data.Species {
			if sp.ID != spot.target {
				order = append(order, sp.ID)
			}
		}
		// Only the spot's species: a run stops once it has that trophy, so
		// the first trophy of another species is censored by design.
		for _, id := range order[:1] {
			reached := 0
			for _, v := range trop[id] {
				if !math.IsInf(v, 1) {
					reached++
				}
			}
			fmt.Fprintf(&b, "  %-12s %6s m %6s m %5d/%d\n", id, quant(trop[id], 0.5), quant(trop[id], 0.9), reached, n)
		}
		reachedAny := 0
		for _, v := range anyT {
			if !math.IsInf(v, 1) {
				reachedAny++
			}
		}
		fmt.Fprintf(&b, "  %-12s %6s m %6s m %5d/%d\n", "any species", quant(anyT, 0.5), quant(anyT, 0.9), reachedAny, n)
		if *journeyStart != "" {
			b.WriteString(journeyFirstFishBlock(rs, spot, n, quant))
		}

		fmt.Fprintf(&b, "%-12s %7s %7s %9s %9s %9s %9s %8s %8s %10s %10s\n", "species", "hooked", "landed", "good+ hk", "trophy hk", "good+ ld", "trophy ld", "breaks", "hk lost", "lost n/g/t", "fight med")
		for _, id := range order {
			tl := bySp[id]
			if tl.hooked == 0 {
				continue
			}
			pc := func(a, bb int) string {
				if bb == 0 {
					return "-"
				}
				return fmt.Sprintf("%.1f%%", 100*float64(a)/float64(bb))
			}
			fm := "-"
			if len(tl.fightLanded) > 0 {
				s := append([]float64(nil), tl.fightLanded...)
				sort.Float64s(s)
				fm = fmt.Sprintf("%.1f s", s[len(s)/2])
			}
			lost := fmt.Sprintf("%d/%d/%d", tl.lostBy["normal"], tl.lostBy["good"], tl.lostBy["trophy"])
			fmt.Fprintf(&b, "%-12s %7d %7d %9s %9s %9s %9s %8d %8d %10s %10s\n", id, tl.hooked, tl.landed,
				pc(tl.hookedBy["good"]+tl.hookedBy["trophy"], tl.hooked), pc(tl.hookedBy["trophy"], tl.hooked),
				pc(tl.landedBy["good"]+tl.landedBy["trophy"], tl.landed), pc(tl.landedBy["trophy"], tl.landed),
				tl.breaks, tl.hookLost, lost, fm)
		}
	}
	t.Log(b.String())
}

// D3 of docs/content/world/day-night-weather.md section 5: a 60-minute
// session started at any time of day lands about as many fish of a spot's
// own species per minute. The room's clock turns for real (Now tied to the
// tick); 8 start phases spread over the day. Gate: (best - worst) / mean of
// the 8 rates <= 10 % at the three spots of a main species. Reported too, not
// gated: the rate per period (instantaneous) and the same spread over a
// 20-minute session.
//
// Below journeyD3MinSeeds runs per spot and phase the spread is mostly noise
// (4 runs: 14-24 %; 80 runs: tilapia 7.6 %, 100 runs: 7.1 %), so the test
// refuses to judge with fewer instead of passing or failing by chance.
//
//	go test ./internal/session -run TestJourneyD3 -v -count=1 -timeout 30m -journey.d3seeds=100
var journeyD3Seeds = flag.Int("journey.d3seeds", 0, "runs per spot and start phase of TestJourneyD3 (0: skip the test; at least 80)")

const (
	journeyD3Phases   = 8
	journeyD3MinSeeds = 80
	journeyD3Min      = 60.0
	journeyD3ShortS   = 20 * 60.0
	journeyD3MaxGap   = 0.10
	journeyD3PhaseHz  = 1.0 // resolution of the time-per-period tally, samples per second
)

func TestJourneyD3(t *testing.T) {
	if raceEnabled {
		t.Skip("full-loop measurement is not run under the race detector; run without -race")
	}
	n := *journeyD3Seeds
	if n == 0 {
		t.Skip("D3 is slow (about 5 min at 100 runs); run it with -journey.d3seeds=100")
	}
	if n < journeyD3MinSeeds {
		t.Fatalf("D3 not verified: -journey.d3seeds=%d is below %d, where the spread between start phases is noise, not a measurement", n, journeyD3MinSeeds)
	}
	data := loadData(t)
	fishCfg, err := fishing.NewConfig(data, lakeID, TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := progress.NewRules(data)
	if err != nil {
		t.Fatal(err)
	}
	clock := data.Fishing.WorldClock
	periods := clock.Periods
	day0 := dayStart(data, testDay)
	periodAt := func(at time.Time) int {
		phase := float64(((at.Unix()-clock.OriginUnixS)%int64(clock.DayLengthS)+int64(clock.DayLengthS))%int64(clock.DayLengthS)) +
			float64(at.Nanosecond())/1e9
		i := 0
		for j, p := range periods {
			if p.StartS <= phase {
				i = j
			}
		}
		return i
	}
	spots := journeySpots(t, data)
	type result struct {
		landed60, landed20 int
		byPeriod           []int
	}
	results := make([][][]result, len(spots)) // [spot][phase][seed]
	type job struct{ si, k, i int }
	jobs := make(chan job)
	var wg sync.WaitGroup
	began := time.Now()
	for w := 0; w < runtime.GOMAXPROCS(0); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				start := day0.Add(time.Duration(float64(clock.DayLengthS) * float64(j.k) / journeyD3Phases * float64(time.Second)))
				seed := uint32(3_000_000*(j.si+1)) + uint32(*journeySeedOff)*10_000 + uint32(j.i)*8 + 1
				run := playJourneyFor(t, data, fishCfg, rules, spots[j.si], seed, start, journeyD3Min, journeyD3Min)
				res := result{byPeriod: make([]int, len(periods))}
				for _, c := range run.catches {
					if c.species != spots[j.si].target || c.outcome != fishing.OutcomeLanded {
						continue
					}
					res.landed60++
					if c.atS <= journeyD3ShortS {
						res.landed20++
					}
					res.byPeriod[periodAt(start.Add(time.Duration(c.atS*float64(time.Second))))]++
				}
				results[j.si][j.k][j.i] = res
			}
		}()
	}
	for si := range spots {
		results[si] = make([][]result, journeyD3Phases)
		for k := range results[si] {
			results[si][k] = make([]result, n)
		}
	}
	for si := range spots {
		for k := 0; k < journeyD3Phases; k++ {
			for i := 0; i < n; i++ {
				jobs <- job{si, k, i}
			}
		}
	}
	close(jobs)
	wg.Wait()

	// Seconds of every period inside a session of the given length started
	// at phase k: the denominators of the per-period rates.
	periodSeconds := func(k int, lengthS float64) []float64 {
		out := make([]float64, len(periods))
		start := day0.Add(time.Duration(float64(clock.DayLengthS) * float64(k) / journeyD3Phases * float64(time.Second)))
		for s := 0.0; s < lengthS; s += 1 / journeyD3PhaseHz {
			out[periodAt(start.Add(time.Duration(s*float64(time.Second))))] += 1 / journeyD3PhaseHz
		}
		return out
	}
	spread := func(rates []float64) (lo, hi, mean, gap float64) {
		lo, hi = math.Inf(1), math.Inf(-1)
		for _, r := range rates {
			lo, hi, mean = min(lo, r), max(hi, r), mean+r/float64(len(rates))
		}
		if mean > 0 {
			gap = (hi - lo) / mean
		}
		return
	}

	var b strings.Builder
	fmt.Fprintf(&b, "\nD3: %d runs per spot and start phase, %d start phases over the %d s day, %.0f-minute sessions, clock turning with the ticks. Wall time %s.\n",
		n, journeyD3Phases, clock.DayLengthS, journeyD3Min, time.Since(began).Round(time.Second))
	for si, spot := range spots {
		rates60 := make([]float64, journeyD3Phases)
		rates20 := make([]float64, journeyD3Phases)
		perCatch := make([]int, len(periods))
		perSec := make([]float64, len(periods))
		for k := 0; k < journeyD3Phases; k++ {
			l60, l20 := 0, 0
			for _, r := range results[si][k] {
				l60 += r.landed60
				l20 += r.landed20
				for p, c := range r.byPeriod {
					perCatch[p] += c
				}
			}
			rates60[k] = float64(l60) / (float64(n) * journeyD3Min)
			rates20[k] = float64(l20) / (float64(n) * journeyD3ShortS / 60)
			for p, s := range periodSeconds(k, journeyD3Min*60) {
				perSec[p] += s * float64(n)
			}
		}
		lo, hi, mean, gap := spread(rates60)
		lo20, hi20, mean20, gap20 := spread(rates20)
		fmt.Fprintf(&b, "\n== %s, %s landed per minute ==\n", spot.region, spot.target)
		fmt.Fprintf(&b, "60 min by start phase:")
		for _, r := range rates60 {
			fmt.Fprintf(&b, " %.3f", r)
		}
		fmt.Fprintf(&b, "\n  mean %.3f, worst %.3f, best %.3f, spread %.1f %% (gate <= %.0f %%)\n", mean, lo, hi, 100*gap, 100*journeyD3MaxGap)
		fmt.Fprintf(&b, "20 min by start phase:")
		for _, r := range rates20 {
			fmt.Fprintf(&b, " %.3f", r)
		}
		fmt.Fprintf(&b, "\n  mean %.3f, worst %.3f, best %.3f, spread %.1f %% (reported)\n", mean20, lo20, hi20, 100*gap20)
		dayRate := 0.0
		for p, per := range periods {
			if per.Fish == gamedata.DensitySetBase && perSec[p] > 0 {
				dayRate = float64(perCatch[p]) / (perSec[p] / 60)
			}
		}
		fmt.Fprintf(&b, "by period (instantaneous):")
		for p, per := range periods {
			if perSec[p] == 0 {
				continue
			}
			rate := float64(perCatch[p]) / (perSec[p] / 60)
			rel := ""
			if dayRate > 0 {
				rel = fmt.Sprintf(" (%+.0f %%)", 100*(rate/dayRate-1))
			}
			fmt.Fprintf(&b, " %s %.3f%s;", per.ID, rate, rel)
		}
		b.WriteString("\n")
		if gap > journeyD3MaxGap {
			t.Errorf("%s: 60-minute sessions differ by %.1f %% between start phases, gate %.0f %%", spot.region, 100*gap, 100*journeyD3MaxGap)
		}
	}
	t.Log(b.String())
}

// TestJourneySnakeheadGates measures the full-loop targets of the snakehead
// (docs/content/species/snakehead.md v2 section 5, "Bảo vệ trắm" and J1;
// docs/design/phase-6-snakehead.md section 6) by comparing the real data
// with the snakehead-lake fixture, both loaded here (no -data.fixture):
//
//   - the instantaneous grass carp gate: grass carp landed per minute at
//     the reed edge, in the settled part of each period (after the blend),
//     fixture / real >= 0.80;
//   - the first snakehead at the reed edge: sessions of 60 minutes started
//     at phases spread evenly over the day (run i at i/N of the day, the
//     same starts for both data sets); median time to the first snakehead
//     landed <= 20 minutes (a run without one counts as > 60);
//   - J1: the first trophy grass carp at the reed edge, as TestJourneyMeasure
//     measures it (start at midday, its seeds and its window), median on the
//     fixture <= 37.4 x 1.2 minutes; the real data's value is logged too;
//   - D3 is not gated here (reported by TestJourneyD3 -data.fixture=...).
//
// The bot is TestJourneyMeasure's (perfect strike, reel unless slipping),
// so every time is a lower bound. Skipped unless -journey.snakehead=N (runs
// per data set) is given:
//
//	go test -count=1 -timeout 60m ./internal/session -run TestJourneySnakeheadGates -v -journey.snakehead=400
var journeySnakehead = flag.Int("journey.snakehead", 0, "runs per data set of TestJourneySnakeheadGates (0: skip)")

const (
	snakeheadGrassGate     = 0.80
	snakeheadFirstMaxMin   = 20.0
	snakeheadSessionMin    = 60.0
	snakeheadJ1BaselineMin = 37.4 // TestJourneyMeasure, reed edge, real data (Phase 5 report)
	snakeheadJ1Slack       = 1.2
)

func TestJourneySnakeheadGates(t *testing.T) {
	if raceEnabled {
		t.Skip("full-loop measurement is not run under the race detector; run without -race")
	}
	n := *journeySnakehead
	if n == 0 {
		t.Skip("slow; run with -journey.snakehead=N (N runs per data set, e.g. 400)")
	}
	type dataset struct {
		name    string
		data    *gamedata.Data
		fishCfg *fishing.Config
		rules   *progress.Rules
		reed    journeySpot
	}
	load := func(name, dir string) *dataset {
		data, err := gamedata.Load(dir)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		fishCfg, err := fishing.NewConfig(data, lakeID, TickRateHz)
		if err != nil {
			t.Fatal(err)
		}
		rules, err := progress.NewRules(data)
		if err != nil {
			t.Fatal(err)
		}
		ds := &dataset{name: name, data: data, fishCfg: fishCfg, rules: rules}
		for _, s := range journeySpots(t, data) {
			if s.region == "reed_edge" {
				ds.reed = s
			}
		}
		return ds
	}
	real := load("real", gameDataDir)
	fixture := load("snakehead-lake", gamedatatest.FixtureDir(t, gameDataDir, "snakehead-lake"))
	if fixture.data.SpeciesByID("snakehead") == nil || !slices.Contains(fixture.data.Zones[lakeID].Fishing.Species, "snakehead") {
		t.Fatal("the snakehead-lake fixture does not put the snakehead in the lake")
	}
	if slices.Contains(real.data.Zones[lakeID].Fishing.Species, "snakehead") {
		t.Fatal("the real lake has the snakehead: this comparison needs a baseline without it")
	}

	clock := real.data.Fishing.WorldClock
	periods := clock.Periods
	day0 := dayStart(real.data, testDay)
	dayS := float64(clock.DayLengthS)
	blendS := float64(clock.BlendS)
	// settledPeriod returns the period index of a phase, or -1 inside a blend.
	settledPeriod := func(phase float64) int {
		phase = math.Mod(math.Mod(phase, dayS)+dayS, dayS)
		i := 0
		for j, p := range periods {
			if p.StartFrac*dayS <= phase {
				i = j
			}
		}
		if phase-periods[i].StartFrac*dayS < blendS {
			return -1
		}
		return i
	}
	phaseOf := func(at time.Time) float64 {
		return float64(((at.Unix()-clock.OriginUnixS)%int64(clock.DayLengthS)+int64(clock.DayLengthS))%int64(clock.DayLengthS)) + float64(at.Nanosecond())/1e9
	}

	type sessionResult struct {
		grassByPeriod []int
		firstSnakeS   float64
	}
	type j1Result struct{ firstTrophy float64 }
	began := time.Now()
	sessions := map[*dataset][]sessionResult{real: make([]sessionResult, n), fixture: make([]sessionResult, n)}
	j1 := map[*dataset][]j1Result{real: make([]j1Result, n), fixture: make([]j1Result, n)}
	type job struct {
		ds   *dataset
		i    int
		isJ1 bool
	}
	jobs := make(chan job)
	var wg sync.WaitGroup
	for w := 0; w < runtime.GOMAXPROCS(0); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				ds := j.ds
				if j.isJ1 {
					// TestJourneyMeasure's seeds for the reed edge (spot index 2).
					seed := uint32(1_000_000*3) + uint32(*journeySeedOff)*10_000 + uint32(j.i)*8 + 1
					run := playJourney(t, ds.data, ds.fishCfg, ds.rules, ds.reed, seed, testStart(t, ds.data))
					v, ok := run.firstTrop["grass_carp"]
					if !ok {
						v = math.Inf(1)
					}
					j1[ds][j.i] = j1Result{v}
					continue
				}
				start := day0.Add(time.Duration(dayS * float64(j.i) / float64(n) * float64(time.Second)))
				seed := uint32(5_000_000) + uint32(*journeySeedOff)*10_000 + uint32(j.i)*8 + 1
				run := playJourneyFor(t, ds.data, ds.fishCfg, ds.rules, ds.reed, seed, start, snakeheadSessionMin, snakeheadSessionMin)
				res := sessionResult{grassByPeriod: make([]int, len(periods)), firstSnakeS: math.Inf(1)}
				for _, c := range run.catches {
					if c.outcome != fishing.OutcomeLanded {
						continue
					}
					switch c.species {
					case "grass_carp":
						if p := settledPeriod(phaseOf(start.Add(time.Duration(c.atS * float64(time.Second))))); p >= 0 {
							res.grassByPeriod[p]++
						}
					case "snakehead":
						res.firstSnakeS = math.Min(res.firstSnakeS, c.atS)
					}
				}
				sessions[ds][j.i] = res
			}
		}()
	}
	for _, ds := range []*dataset{real, fixture} {
		for i := 0; i < n; i++ {
			jobs <- job{ds, i, false}
			jobs <- job{ds, i, true}
		}
	}
	close(jobs)
	wg.Wait()

	// Seconds of each settled period over all sessions (the same starts for
	// both data sets).
	settledSec := make([]float64, len(periods))
	for i := 0; i < n; i++ {
		startPhase := dayS * float64(i) / float64(n)
		for s := 0.5; s < snakeheadSessionMin*60; s++ {
			if p := settledPeriod(startPhase + s); p >= 0 {
				settledSec[p]++
			}
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "\nSnakehead full-loop gates: %d runs per data set; reed edge spot; perfect strike; handling %.0f s. Wall time %s.\n",
		n, journeyHandlingS, time.Since(began).Round(time.Second))
	fmt.Fprintf(&b, "\nInstantaneous grass carp gate: grass carp landed per minute in the settled part of each period, %.0f-min sessions from evenly spread starts.\n", snakeheadSessionMin)
	fmt.Fprintf(&b, "%-8s %10s %12s %12s %10s %10s\n", "period", "minutes", "real /min", "fixture /min", "ratio", "gate")
	for p, per := range periods {
		count := func(ds *dataset) int {
			c := 0
			for _, r := range sessions[ds] {
				c += r.grassByPeriod[p]
			}
			return c
		}
		cr, cf := count(real), count(fixture)
		mins := settledSec[p] / 60
		rr, rf := float64(cr)/mins, float64(cf)/mins
		ratio := rf / rr
		// Relative standard error of the ratio from the catch counts
		// (Poisson), for reading the margin.
		se := ratio * math.Sqrt(1/float64(max(cr, 1))+1/float64(max(cf, 1)))
		verdict := "pass"
		if !(ratio >= snakeheadGrassGate) {
			verdict = "FAIL"
			t.Errorf("instantaneous grass carp gate, %s: fixture/real %.3f (+-%.3f) < %.2f (%d vs %d landed in %.0f min)", per.ID, ratio, se, snakeheadGrassGate, cf, cr, mins)
		}
		fmt.Fprintf(&b, "%-8s %10.0f %12.3f %12.3f %6.3f+-%.3f %6s (%d vs %d landed)\n", per.ID, mins, rr, rf, ratio, se, verdict, cr, cf)
	}

	median := func(xs []float64) float64 {
		s := append([]float64(nil), xs...)
		sort.Float64s(s)
		return s[(len(s)-1)/2]
	}
	firsts := make([]float64, n)
	byStart := make([]int, len(periods))
	reachedBy := make([]int, len(periods))
	for i, r := range sessions[fixture] {
		firsts[i] = r.firstSnakeS / 60
		// Reported by the period the session started in (raw, blends
		// included).
		ph := dayS * float64(i) / float64(n)
		k := 0
		for j, p := range periods {
			if p.StartFrac*dayS <= ph {
				k = j
			}
		}
		byStart[k]++
		if r.firstSnakeS <= snakeheadFirstMaxMin*60 {
			reachedBy[k]++
		}
	}
	med := median(firsts)
	within := 0
	for _, f := range firsts {
		if f <= snakeheadFirstMaxMin {
			within++
		}
	}
	fmt.Fprintf(&b, "\nFirst snakehead landed, reed edge, start phases spread over the day: median %s min, within %.0f min %d/%d (%.1f %%)\n",
		fmtMin(med), snakeheadFirstMaxMin, within, n, 100*float64(within)/float64(n))
	for p, per := range periods {
		fmt.Fprintf(&b, "  started in %-6s: %d/%d within %.0f min\n", per.ID, reachedBy[p], byStart[p], snakeheadFirstMaxMin)
	}
	if !(med <= snakeheadFirstMaxMin) {
		t.Errorf("first snakehead at the reed edge: median %s min > %.0f", fmtMin(med), snakeheadFirstMaxMin)
	}

	j1Med := func(ds *dataset) (float64, int) {
		xs := make([]float64, n)
		reached := 0
		for i, r := range j1[ds] {
			xs[i] = r.firstTrophy / 60
			if !math.IsInf(r.firstTrophy, 1) {
				reached++
			}
		}
		return median(xs), reached
	}
	jr, rr := j1Med(real)
	jf, rf := j1Med(fixture)
	bound := snakeheadJ1BaselineMin * snakeheadJ1Slack
	fmt.Fprintf(&b, "\nJ1 first trophy grass carp, reed edge, start at midday (TestJourneyMeasure seeds): real median %s min (%d/%d reached), fixture %s min (%d/%d); gate fixture <= %.1f min (%.1f x %.1f)\n",
		fmtMin(jr), rr, n, fmtMin(jf), rf, n, bound, snakeheadJ1BaselineMin, snakeheadJ1Slack)
	if !(jf <= bound) {
		t.Errorf("J1: first trophy grass carp on the fixture, median %s min > %.1f", fmtMin(jf), bound)
	}
	t.Log(b.String())
}

func fmtMin(v float64) string {
	if math.IsInf(v, 1) {
		return ">cap"
	}
	return fmt.Sprintf("%.1f", v)
}

// journeyStartAt returns the wall time TestJourneyMeasure's runs start at,
// and its phase within the day in seconds: testStart (noon) unless
// -journey.start names another time.
func journeyStartAt(t *testing.T, data *gamedata.Data) (time.Time, float64) {
	t.Helper()
	clock := data.Fishing.WorldClock
	day0 := dayStart(data, testDay)
	arg := strings.TrimSpace(*journeyStart)
	if arg == "" || arg == "noon" {
		start := testStart(t, data)
		return start, start.Sub(day0).Seconds()
	}
	for i, p := range clock.Periods {
		if p.ID != arg {
			continue
		}
		// The settled middle, as settledMiddle of internal/fish: the
		// middle of the part of the period after the density blend.
		end := float64(clock.DayLengthS)
		if i+1 < len(clock.Periods) {
			end = clock.Periods[i+1].StartS
		}
		phase := (p.StartS + clock.BlendS + end) / 2
		return day0.Add(time.Duration(phase * float64(time.Second))), phase
	}
	frac, err := strconv.ParseFloat(arg, 64)
	if err != nil || !(frac >= 0 && frac < 1) {
		t.Fatalf("-journey.start=%q: want noon, a period id or a day fraction in [0, 1)", arg)
	}
	// A whole number of ticks, as every clock time of the game data.
	ticks := math.Round(frac * float64(clock.DayLengthS) * float64(TickRateHz))
	return day0.Add(time.Duration(ticks) * time.Second / TickRateHz), ticks / float64(TickRateHz)
}

// journeyStartNote describes the start phase and how the rate window at the
// beginning of every run falls on the periods of the day.
func journeyStartNote(data *gamedata.Data, arg string, phaseS float64) string {
	clock := data.Fishing.WorldClock
	dayS := float64(clock.DayLengthS)
	periodAt := func(ph float64) int {
		ph = math.Mod(ph, dayS)
		i := 0
		for j, p := range clock.Periods {
			if p.StartS <= ph {
				i = j
			}
		}
		return i
	}
	pi := periodAt(phaseS)
	p := clock.Periods[pi]
	end := dayS
	if pi+1 < len(clock.Periods) {
		end = clock.Periods[pi+1].StartS
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Start -journey.start=%s: phase %.0f s of the %d s day (%.3f), in %s (%.0f-%.0f s, blend %.0f s): %.0f s into it, %.0f s to its end.\n",
		arg, phaseS, clock.DayLengthS, phaseS/dayS, p.ID, p.StartS, end, clock.BlendS, phaseS-p.StartS, end-phaseS)
	secs := make([]float64, len(clock.Periods))
	for s := 0.0; s < journeyRateMin*60; s++ {
		secs[periodAt(phaseS+s)]++
	}
	fmt.Fprintf(&b, "First %.0f min of a run by period:", journeyRateMin)
	for i, per := range clock.Periods {
		fmt.Fprintf(&b, " %s %.1f min;", per.ID, secs[i]/60)
	}
	b.WriteString("\n")
	return b.String()
}

// journeyFirstFishBlock reports, for one spot, the time to the first fish
// landed (of any species, and of the spot's species) next to the first
// trophies, with their spread, and the share of runs that land a fish
// within the newcomer target. A run lands its spot's trophy before it
// stops, so neither first-fish time is censored by the stop rule.
func journeyFirstFishBlock(rs []journeyRun, spot journeySpot, n int, quant func([]float64, float64) string) string {
	var first, own, trop, anyT []float64
	firstSp := map[string]int{}
	within := 0
	for _, r := range rs {
		first = append(first, r.firstFish)
		if !math.IsInf(r.firstFish, 1) {
			firstSp[r.firstFishSp]++
			if r.firstFish <= journeyFirstFishMin*60 {
				within++
			}
		}
		if v, ok := r.firstOwn[spot.target]; ok {
			own = append(own, v)
		} else {
			own = append(own, math.Inf(1))
		}
		if v, ok := r.firstTrop[spot.target]; ok {
			trop = append(trop, v)
		} else {
			trop = append(trop, math.Inf(1))
		}
		anyT = append(anyT, r.firstAny)
	}
	reached := func(xs []float64) int {
		k := 0
		for _, v := range xs {
			if !math.IsInf(v, 1) {
				k++
			}
		}
		return k
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%-26s %6s %6s %6s %6s %6s %9s\n", "spread (min)", "p10", "p25", "median", "p75", "p90", "reached")
	row := func(name string, xs []float64) {
		fmt.Fprintf(&b, "  %-24s %6s %6s %6s %6s %6s %5d/%d\n", name, quant(xs, 0.1), quant(xs, 0.25), quant(xs, 0.5), quant(xs, 0.75), quant(xs, 0.9), reached(xs), n)
	}
	row("first fish, any", first)
	row("first "+spot.target, own)
	row("first trophy "+spot.target, trop)
	row("first trophy, any", anyT)
	ids := make([]string, 0, len(firstSp))
	for id := range firstSp {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	fmt.Fprintf(&b, "  first fish within %.0f min: %d/%d (%.1f %%); first fish by species:", journeyFirstFishMin, within, n, 100*float64(within)/float64(n))
	for _, id := range ids {
		fmt.Fprintf(&b, " %s %d;", id, firstSp[id])
	}
	b.WriteString("\n")
	return b.String()
}
