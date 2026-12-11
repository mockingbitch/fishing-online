package fish

import (
	"math"
	mrand "math/rand/v2"
	"sort"
	"sync"
	"testing"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
)

const (
	gameDataDir = "../../../../packages/game-data/data"
	lakeID      = "freshwater_lake_01"
)

// Species indices in the lake's zone order.
const (
	tilapia = iota
	carp
	grass
	// snake is the snakehead, the fourth species of the snakehead-lake
	// fixture (-data.fixture=snakehead-lake); the real lake has three.
	snake
)

// maxSpecies sizes the per-species tallies: the real lake's three species
// and the snakehead of the fixture.
const maxSpecies = 4

// hasSnakehead tells whether cfg is the snakehead-lake fixture.
func hasSnakehead(cfg *Config) bool {
	return len(cfg.species) > snake && cfg.species[snake].ID == "snakehead"
}

func loadData(tb testing.TB) *gamedata.Data {
	tb.Helper()
	// -data.fixture applies fixtures to the real data (gamedatatest.DataDir).
	data, err := gamedata.Load(gamedatatest.DataDir(tb, gameDataDir))
	if err != nil {
		tb.Fatalf("load game data: %v", err)
	}
	return data
}

func realConfig(tb testing.TB) *Config {
	tb.Helper()
	cfg, err := NewConfig(loadData(tb), lakeID)
	if err != nil {
		tb.Fatalf("NewConfig: %v", err)
	}
	n := len(cfg.species)
	if n == 4 && cfg.species[snake].ID != "snakehead" {
		tb.Fatalf("a fourth species must be the snakehead of the snakehead-lake fixture, got %q", cfg.species[snake].ID)
	}
	if (n != 3 && n != 4) || cfg.species[tilapia].ID != "tilapia" || cfg.species[carp].ID != "common_carp" || cfg.species[grass].ID != "grass_carp" {
		tb.Fatalf("the tests assume the species order tilapia, common_carp, grass_carp (then snakehead with -data.fixture=snakehead-lake)")
	}
	return cfg
}

// The helpers below build ponds at a phase of the day that belongs to their
// Config: the settled middle (settledMiddle) of the period registered for it
// with atPeriod, or of "day" when none is. Tests that are not about the time
// of day run at the middle of the day; TestMeasurements runs each period on
// a Config of its own, in parallel, so the registry is a sync.Map.
var configPhases sync.Map // *Config -> float64

// atPeriod registers the period whose settled middle cfg's ponds start at.
func atPeriod(tb testing.TB, cfg *Config, id string) *Config {
	tb.Helper()
	configPhases.Store(cfg, settledMiddle(tb, cfg, id))
	return cfg
}

// settledMiddle is the phase in the middle of a period's part after the
// blend: the densities there are the period's own set.
func settledMiddle(tb testing.TB, cfg *Config, id string) float64 {
	tb.Helper()
	for i, pr := range cfg.periods {
		if pr.id != id {
			continue
		}
		end := cfg.dayS
		if i+1 < len(cfg.periods) {
			end = cfg.periods[i+1].startS
		}
		return (pr.startS + cfg.blendS + end) / 2
	}
	tb.Fatalf("no period %q", id)
	return 0
}

// periodStart is the phase at which a period starts.
func periodStart(tb testing.TB, cfg *Config, id string) float64 {
	tb.Helper()
	for _, pr := range cfg.periods {
		if pr.id == id {
			return pr.startS
		}
	}
	tb.Fatalf("no period %q", id)
	return 0
}

// testPhase is the phase cfg's ponds are built at.
func testPhase(cfg *Config) float64 {
	if v, ok := configPhases.Load(cfg); ok {
		return v.(float64)
	}
	mid, ok := cfg.PeriodMiddleS("day")
	if !ok {
		panic("the test data has no period \"day\"")
	}
	return mid
}

// newPond is NewPond at the test phase.
func newPond(cfg *Config, rng Rand) *Pond { return NewPond(cfg, rng, testPhase(cfg)) }

// stay is a Step that keeps the phase of the pond's last step: the time of
// day stands still.
func (p *Pond) stay(viewers []Point) ([]Bite, []Sign) { return p.Step(viewers, p.phase) }

// tableAt returns the densities at a phase ([species][region]).
func (c *Config) tableAt(phaseS float64) [][]float64 {
	out := c.newTable()
	c.densitiesAt(c.clampPhase(phaseS), out)
	return out
}

type phaseTable struct {
	phase float64
	tab   [][]float64
}

// densityTables caches tableAt(testPhase) per Config for density.
var densityTables sync.Map // *Config -> phaseTable

// density is the density of a species at a point at the test phase.
func (c *Config) density(sp int, x, z float64) float64 {
	phase := testPhase(c)
	cached, ok := densityTables.Load(c)
	if !ok || cached.(phaseTable).phase != phase {
		cached = phaseTable{phase, c.tableAt(phase)}
		densityTables.Store(c, cached)
	}
	return c.densityIn(cached.(phaseTable).tab, sp, x, z)
}

// seeded returns a deterministic ChaCha8 stream, the generator a live pond
// uses, with a fixed key.
func seeded(seed uint64) Rand {
	var key [32]byte
	for i := 0; i < 8; i++ {
		key[i] = byte(seed >> (8 * i))
	}
	key[31] = 0xf1
	return mrand.New(mrand.NewChaCha8(key))
}

// runs scales a run count down under the race detector.
func runs(n int) int {
	if raceEnabled {
		return max(n/10, 100)
	}
	return n
}

// place is where a scenario casts.
type place func(cfg *Config, r Rand) Point

// atBay: from a random spawn point, straight ahead (the spawn's yaw is 0,
// which is +z), a random distance of the zone's cast range.
func atBay(cfg *Config, r Rand) Point {
	spawns := cfg.zone.World.SpawnPoints
	sp := spawns[int(r.Float64()*float64(len(spawns)))]
	span := cfg.zone.Fishing.CastDistanceM
	return Point{sp.X, sp.Z + span[0] + (span[1]-span[0])*r.Float64()}
}

// ring casts at a random angle of one of the given arcs and a random shore
// distance of the given range.
func ring(distLo, distHi float64, arcs ...[2]float64) place {
	return func(cfg *Config, r Rand) Point {
		arc := arcs[int(r.Float64()*float64(len(arcs)))]
		deg := arc[0] + (arc[1]-arc[0])*r.Float64()
		x, z := cfg.zone.World.PointAt(deg, distLo+(distHi-distLo)*r.Float64())
		return Point{x, z}
	}
}

var (
	placeMargin    = ring(4, 7, [2]float64{120, 140})
	placeShelfNear = ring(10, 15, [2]float64{120, 140})
	placeShelfFar  = ring(16, 21, [2]float64{120, 140})
	placeReed      = ring(7, 13, [2]float64{203, 216})
	placeOffReed   = ring(16, 21, [2]float64{203, 216})
	placeOpen      = ring(24, 25, [2]float64{120, 140}, [2]float64{65, 90})
)

// waitForBite steps the pond until the owner is offered a bite or limitS
// seconds have passed, and returns the seconds waited.
func waitForBite(p *Pond, owner uint32, limitS float64) (seconds float64, bite Bite, ok bool) {
	steps := int(limitS / p.cfg.dt)
	for i := 1; i <= steps; i++ {
		bites, _ := p.stay(nil)
		for _, b := range bites {
			if b.Owner == owner {
				return float64(i) * p.cfg.dt, b, true
			}
		}
	}
	return limitS, Bite{}, false
}

func speciesIndex(cfg *Config, id string) int {
	for i, sp := range cfg.species {
		if sp.ID == id {
			return i
		}
	}
	return -1
}

// stats summarises waiting times; a cast without a signal counts as limitS.
type stats struct {
	waits   []float64
	mix     [maxSpecies]int
	signals int
	minWait float64
}

func (s *stats) quantile(q float64) float64 {
	sorted := append([]float64(nil), s.waits...)
	sort.Float64s(sorted)
	return sorted[min(len(sorted)-1, int(q*float64(len(sorted))))]
}

func (s *stats) within(seconds float64) float64 {
	n := 0
	for _, w := range s.waits {
		if w <= seconds {
			n++
		}
	}
	return float64(n) / float64(len(s.waits))
}

func (s *stats) share(sp int) float64 {
	if s.signals == 0 {
		return 0
	}
	return float64(s.mix[sp]) / float64(s.signals)
}

func mean(values []float64) float64 {
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// firstSignals casts n times at a place, each on a fresh pond, and records
// the wait for the first signal (limit 180 s) and its species.
func firstSignals(cfg *Config, at place, n int, seed uint64, tally *totals) *stats {
	rng := seeded(seed)
	out := &stats{minWait: math.Inf(1)}
	for i := 0; i < n; i++ {
		p := newPond(cfg, rng)
		tally.attach(p)
		pt := at(cfg, rng)
		p.AddBait(1, pt.X, pt.Z)
		wait, bite, ok := waitForBite(p, 1, 180)
		tally.add(p)
		if !ok {
			out.waits = append(out.waits, math.Inf(1))
			continue
		}
		out.waits = append(out.waits, wait)
		out.signals++
		out.mix[speciesIndex(cfg, bite.SpeciesID)]++
		out.minWait = math.Min(out.minWait, wait)
	}
	return out
}

// totals accumulates what several measurements share: counters and the
// decisions of B4.
type totals struct {
	steps, capHits uint64
	decisions      [maxSpecies]int
	refusals       [maxSpecies]int
	// Grass carp decisions by bait age: under 25 s, 25-45 s, from 60 s.
	grassByAge  [3]int
	grassRefuse [3]int
}

func (t *totals) attach(p *Pond) {
	p.onDecision = func(sp int, age float64, took bool) {
		t.decisions[sp]++
		if !took {
			t.refusals[sp]++
		}
		if sp != grass {
			return
		}
		bucket := -1
		switch {
		case age < 25:
			bucket = 0
		case age < 45:
			bucket = 1
		case age >= 60:
			bucket = 2
		}
		if bucket >= 0 {
			t.grassByAge[bucket]++
			if !took {
				t.grassRefuse[bucket]++
			}
		}
	}
}

func (t *totals) add(p *Pond) {
	t.steps += p.Counters.Steps
	t.capHits += p.Counters.CapHits + p.Counters.TotalCapHits
}

// discIntegral is the expected number of fish of all species in a disc
// around a point: the integral of the densities over the disc.
func discIntegral(cfg *Config, c Point) float64 {
	const cell = 0.5
	total := 0.0
	for x := -cfg.radius + cell/2; x < cfg.radius; x += cell {
		for z := -cfg.radius + cell/2; z < cfg.radius; z += cell {
			if math.Hypot(x, z) >= cfg.radius {
				continue
			}
			for sp := range cfg.species {
				total += cfg.density(sp, c.X+x, c.Z+z) / 100 * cell * cell
			}
		}
	}
	return total
}

// fishInDisc counts the individuals within the active radius of a point.
func fishInDisc(p *Pond, c Point) int {
	n := 0
	for _, f := range p.fish {
		if math.Hypot(f.x-c.X, f.z-c.Z) < p.cfg.radius {
			n++
		}
	}
	return n
}
