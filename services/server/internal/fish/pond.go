package fish

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/ufj/server/internal/gamedata"
)

// Rand is the randomness the pond draws from: uniform values in [0, 1). A
// live session passes an unpredictable stream (fishing.NewSecureRand).
type Rand interface {
	Float64() float64
}

// SignKind is what a surface sign looks like.
type SignKind uint8

const (
	// SignNone is the kind of a species that shows no sign of its own
	// (gamedata.SignNone). addSign drops a sign of this kind.
	SignNone    SignKind = 0
	SignDimples SignKind = iota
	SignBubbles
	SignSwirl
)

// State is what an individual fish is doing.
type State uint8

const (
	Roaming State = iota
	Approaching
	Inspecting
	Feeding
)

// Limits on the work of one Step; see the package comment.
const (
	maxAmbientCandidatesPerSpecies = 64
	maxSignsPerStep                = 64
)

// sharedCellM is the side of the square cells over which P8 integrates the
// area of the shared water, metres. It is a technical constant (how finely
// an area is measured), not a balance value.
const sharedCellM = 1.0

// Config is the read-only setup of the ponds of one zone.
type Config struct {
	zone    *gamedata.Zone
	tune    gamedata.FishAI
	species []*gamedata.Species
	// The zone's baits (gamedata.Data.ZoneBaits): a bait's kind is its
	// index here, 0 the default bait. appeal[kind][species] is the
	// attraction of rule B1', in [0, 1]; kind 0 is 1 for every species
	// (the loader requires it, NewConfig checks it again).
	baitIDs []string
	appeal  [][]float64
	// Per species, in zone order.
	dmax    []float64
	kinds   []SignKind
	noticeP []float64 // chance to notice in one step

	// The densities of the day (docs/design/phase-6-day-night-weather.md
	// section 2). sets[set][species][region] holds every density set of the
	// zone; periods are in order of start. dmax above is the largest density
	// of a species over every set, so that the acceptance rolls of P1, P3
	// and G2 stay below 1 whatever the time of day.
	sets    [][][]float64
	periods []period
	blendS  float64
	dayS    float64

	dt       float64
	radius   float64
	discArea float64
	// Box around the water (World.Bounds), for ambient signs.
	rectX, rectZ, rectW, rectH float64
}

// period is one part of the day as the pond sees it.
type period struct {
	id     string
	startS float64
	set    int // index into Config.sets
}

// NewConfig prepares a zone's fish AI from game data.
func NewConfig(data *gamedata.Data, zoneID string) (*Config, error) {
	if data == nil || data.Fishing == nil || data.Gear == nil {
		return nil, fmt.Errorf("fish: game data is incomplete")
	}
	zone := data.Zones[zoneID]
	if zone == nil {
		return nil, fmt.Errorf("fish: unknown zone %q", zoneID)
	}
	if zone.Fishing == nil || zone.Habitats == nil || len(zone.Habitats.Regions) == 0 {
		return nil, fmt.Errorf("fish: zone %q has no habitats", zoneID)
	}
	tune := data.Fishing.FishAI
	// P8 divides by its time constant; the loader keeps it in [1, 600].
	if !(tune.CrowdBalanceTauS > 0) {
		return nil, fmt.Errorf("fish: fishAi.crowdBalanceTauS must be positive, got %v", tune.CrowdBalanceTauS)
	}
	c := &Config{
		zone:     zone,
		tune:     tune,
		dt:       1 / float64(tune.StepHz),
		radius:   tune.ActiveRadiusM,
		discArea: math.Pi * tune.ActiveRadiusM * tune.ActiveRadiusM,
	}
	// G2 draws ambient signs in the box around the water.
	c.rectX, c.rectZ, c.rectW, c.rectH = zone.World.Bounds()
	clock := data.Fishing.WorldClock
	if clock.DayLengthS <= 0 || len(clock.Periods) == 0 {
		return nil, fmt.Errorf("fish: the world clock has no day")
	}
	c.dayS = float64(clock.DayLengthS)
	c.blendS = clock.BlendS
	setIDs := zone.Habitats.DensitySets()
	setIndex := map[string]int{}
	for i, id := range setIDs {
		setIndex[id] = i
	}
	for i, pr := range clock.Periods {
		set, ok := setIndex[pr.Fish]
		if !ok {
			return nil, fmt.Errorf("fish: period %q names density set %q, which zone %q does not have", pr.ID, pr.Fish, zoneID)
		}
		if i > 0 && !(pr.StartS > c.periods[i-1].startS) || pr.StartS >= c.dayS {
			return nil, fmt.Errorf("fish: period %q does not start after the previous one within the day", pr.ID)
		}
		c.periods = append(c.periods, period{id: pr.ID, startS: pr.StartS, set: set})
	}
	if c.periods[0].startS != 0 {
		return nil, fmt.Errorf("fish: the first period must start at 0")
	}
	c.sets = make([][][]float64, len(setIDs))
	for _, id := range zone.Fishing.Species {
		sp := data.SpeciesByID(id)
		if sp == nil {
			return nil, fmt.Errorf("fish: zone %q lists unknown species %q", zoneID, id)
		}
		var kind SignKind
		switch sp.AI.Signs.Kind {
		case gamedata.SignDimples:
			kind = SignDimples
		case gamedata.SignBubbles:
			kind = SignBubbles
		case gamedata.SignSwirl:
			kind = SignSwirl
		case gamedata.SignNone:
			// The loader allows no ambient or approach sign for this kind,
			// so G2 to G4 never emit it; addSign drops it all the same.
			kind = SignNone
		default:
			return nil, fmt.Errorf("fish: species %q has unknown sign kind %q", id, sp.AI.Signs.Kind)
		}
		for set, setID := range setIDs {
			row := make([]float64, len(zone.Habitats.Regions))
			for i := range zone.Habitats.Regions {
				row[i] = zone.Habitats.Regions[i].DensityIn(setID, id)
			}
			c.sets[set] = append(c.sets[set], row)
		}
		c.species = append(c.species, sp)
		c.dmax = append(c.dmax, zone.Habitats.MaxDensityAll(id))
		c.kinds = append(c.kinds, kind)
		c.noticeP = append(c.noticeP, 1-math.Pow(1-sp.AI.NoticeChancePerS, c.dt))
	}
	// Rule B1': the zone's baits and their appeal to each species.
	for _, baitID := range data.ZoneBaits(zone) {
		b := data.Gear.BaitByID(baitID)
		if b == nil {
			return nil, fmt.Errorf("fish: zone %q offers unknown bait %q", zoneID, baitID)
		}
		row := make([]float64, len(c.species))
		for sp, species := range c.species {
			a, ok := b.Attraction[species.ID]
			// The loader keeps every value in [0, 1]; a NaN would make
			// every draw false and the fish refuse it, which is what an
			// unreadable value should do.
			if !ok || !(a >= 0) {
				a = 0
			}
			row[sp] = math.Min(1, a)
			if len(c.baitIDs) == 0 && row[sp] < 1 {
				return nil, fmt.Errorf("fish: zone %q: the first bait %q must have attraction 1 for %s", zoneID, baitID, species.ID)
			}
		}
		c.baitIDs = append(c.baitIDs, baitID)
		c.appeal = append(c.appeal, row)
	}
	if len(c.baitIDs) == 0 {
		return nil, fmt.Errorf("fish: zone %q offers no bait", zoneID)
	}
	return c, nil
}

// BaitKind returns the kind of the bait with the given id in the zone (its
// index among the zone's baits, 0 the default), and whether the zone
// offers it. An empty id is the default bait.
func (c *Config) BaitKind(id string) (kind int, ok bool) {
	if id == "" {
		return 0, true
	}
	for k, baitID := range c.baitIDs {
		if baitID == id {
			return k, true
		}
	}
	return 0, false
}

// BaitCount returns how many baits the zone offers (1: the default bait
// only, rule B1' then never draws).
func (c *Config) BaitCount() int { return len(c.baitIDs) }

// BaitID returns the id of a bait kind of the zone; kinds out of range are
// the default bait.
func (c *Config) BaitID(kind int) string {
	if kind < 0 || kind >= len(c.baitIDs) {
		kind = 0
	}
	return c.baitIDs[kind]
}

// DayLengthS returns the length of a day, seconds.
func (c *Config) DayLengthS() float64 { return c.dayS }

// PeriodMiddleS returns the phase in the middle of the named period, seconds;
// ok is false if the day has no such period.
func (c *Config) PeriodMiddleS(id string) (phaseS float64, ok bool) {
	for i, pr := range c.periods {
		if pr.id != id {
			continue
		}
		end := c.dayS
		if i+1 < len(c.periods) {
			end = c.periods[i+1].startS
		}
		return (pr.startS + end) / 2, true
	}
	return 0, false
}

// clampPhase brings a phase of the day into [0, dayS): any finite value is
// taken modulo the day; NaN and infinities become 0.
func (c *Config) clampPhase(phaseS float64) float64 {
	if math.IsNaN(phaseS) || math.IsInf(phaseS, 0) || !(c.dayS > 0) {
		return 0
	}
	phaseS = math.Mod(phaseS, c.dayS)
	if phaseS < 0 {
		phaseS += c.dayS
	}
	if !(phaseS >= 0 && phaseS < c.dayS) { // rounding of the line above
		return 0
	}
	return phaseS
}

// newTable returns a [species][region] table of zeros.
func (c *Config) newTable() [][]float64 {
	out := make([][]float64, len(c.species))
	for sp := range out {
		out[sp] = make([]float64, len(c.zone.Habitats.Regions))
	}
	return out
}

// densitiesAt fills out ([species][region]) with the densities at a phase
// already clamped to the day. In the first blendS seconds of a period they
// move linearly from the previous period's set (the last period's, for the
// first) to this period's.
func (c *Config) densitiesAt(phaseS float64, out [][]float64) {
	i := 0
	for i+1 < len(c.periods) && c.periods[i+1].startS <= phaseS {
		i++
	}
	to := c.sets[c.periods[i].set]
	since := phaseS - c.periods[i].startS
	if !(c.blendS > 0) || since >= c.blendS {
		for sp := range out {
			copy(out[sp], to[sp])
		}
		return
	}
	from := c.sets[c.periods[(i+len(c.periods)-1)%len(c.periods)].set]
	w := math.Max(0, since/c.blendS)
	for sp := range out {
		for r := range out[sp] {
			out[sp][r] = (1-w)*from[sp][r] + w*to[sp][r]
		}
	}
}

// densityIn returns the density of species sp at a point in a table; 0 on
// land.
func (c *Config) densityIn(tab [][]float64, sp int, x, z float64) float64 {
	region := c.zone.RegionAt(x, z)
	if region < 0 {
		return 0
	}
	return tab[sp][region]
}

// StepHz returns how many AI steps a second the pond expects.
func (c *Config) StepHz() int { return c.tune.StepHz }

// FloatViewM returns how far from their own float a player sees a sign.
func (c *Config) FloatViewM() float64 { return c.tune.Signs.FloatViewM }

// ViewM returns how far a player sees a surface sign.
func (c *Config) ViewM() float64 { return c.tune.Signs.ViewM }

// density returns the density of species sp at a point now; 0 on land.
func (p *Pond) density(sp int, x, z float64) float64 {
	return p.cfg.densityIn(p.cur, sp, x, z)
}

// Point is a position on the ground plane.
type Point struct{ X, Z float64 }

// Bite is a fish taking a bait (B5): offer it to the owner's angler.
type Bite struct {
	Owner     uint32
	SpeciesID string
	WeightKg  float64
	// FishID names the individual; like Sign.FishID it never leaves the
	// server.
	FishID uint64
}

// Sign is something showing on the water surface. X, Z, Kind and Intensity
// are what a player may be sent. FishID and Species say which individual
// caused it (FishID 0: none, an ambient sign) and never leave the server.
type Sign struct {
	X, Z      float64
	Kind      SignKind
	Intensity float64

	FishID  uint64
	Species int
}

// Counters count events worth watching.
type Counters struct {
	Steps        uint64
	Created      uint64
	CapHits      uint64 // P2 refused a fish
	TotalCapHits uint64 // the whole-pond bound refused a fish
	SignsCut     uint64 // signs or ambient candidates over the per-step bounds

	// P8. SharedRecomputes counts the times the shared water was measured
	// again (its set of counted baits changed); SharedDiscTests every test
	// of a point against a bait's disc that P8 made, in those measurements
	// and in its steps; SharedBorn and SharedRemoved the fish it created
	// and removed.
	SharedRecomputes uint64
	SharedDiscTests  uint64
	SharedBorn       uint64
	SharedRemoved    uint64
}

type bait struct {
	owner   uint32
	kind    int // index into Config.baitIDs (rule B1')
	x, z    float64
	age     float64 // seconds since landing, in whole AI steps
	feeding *fish
	// counted: settled (age >= landingSettleS), so its disc counts for the
	// shared water of P8. cluster is its index in Pond.shared.clusters, or
	// -1 when no other counted disc overlaps it; valid while the shared
	// water is not dirty.
	counted bool
	cluster int
	rank    int // index in its cluster's landing order
}

type fish struct {
	id      uint64
	sp      int
	x, z    float64
	heading float64
	weight  float64
	state   State
	bait    *bait
	dead    bool
	shared  bool // in the shared water of P8; set by sharedStep for its own use
	// eats is rule B1': per bait kind, whether this fish has drawn for
	// baits of that kind and with what result (eatsUnknown, eatsYes,
	// eatsNo). Nil until the fish first draws; every fish starts without
	// a draw, whichever rule (P1, P3, P7, P8) created it.
	eats []int8

	inspectLeft float64 // INSPECTING: seconds left
	// Approach signs (G4).
	onceEmit  bool
	onceDist  float64
	trailWait float64
}

// The values of fish.eats.
const (
	eatsUnknown int8 = iota
	eatsYes
	eatsNo
)

// Pond is the fish of one session. It is not safe for concurrent use.
type Pond struct {
	cfg *Config
	rng Rand

	baits  []*bait
	fish   []*fish
	nextID uint64

	// phase is the last phase of the day the pond was given, clamped; cur
	// the densities at it and prev those of the step before
	// ([species][region]).
	phase     float64
	cur, prev [][]float64

	bites []Bite
	signs []Sign

	shared sharedWater

	Counters Counters

	// Test knobs: measurements that need a rule switched off or observed.
	noNotice      bool
	noSplash      bool
	noShared      bool // P8 off: the rule before it (docs/content/fish-ai/crowding.md)
	noBaitFilter  bool // B1' off: every fish eats every bait, nothing is drawn
	onDecision    func(species int, baitAgeS float64, took bool)
	onSharedBirth func(owner uint32, x, z float64) // a fish P8 created, and the bait it was drawn for
}

// NewPond returns an empty pond drawing from rng, at phase dayPhaseS of the
// day (seconds; clamped like Step's).
func NewPond(cfg *Config, rng Rand, dayPhaseS float64) *Pond {
	p := &Pond{cfg: cfg, rng: rng, cur: cfg.newTable(), prev: cfg.newTable()}
	p.shared.area = make([]float64, len(cfg.zone.Habitats.Regions))
	p.shared.count = make([]int, len(cfg.species))
	p.shared.roaming = make([]int, len(cfg.species))
	p.phase = cfg.clampPhase(dayPhaseS)
	cfg.densitiesAt(p.phase, p.cur)
	for sp := range p.cur {
		copy(p.prev[sp], p.cur[sp])
	}
	return p
}

// FishCount returns the number of individuals that exist.
func (p *Pond) FishCount() int { return len(p.fish) }

// BaitCount returns the number of baits in the water.
func (p *Pond) BaitCount() int { return len(p.baits) }

// HasBait reports whether the owner has a bait in the water.
func (p *Pond) HasBait(owner uint32) bool { return p.baitOf(owner) != nil }

// BaitKindOf returns the kind of the owner's bait in the water
// (Config.BaitKind); ok is false when the owner has none.
func (p *Pond) BaitKindOf(owner uint32) (kind int, ok bool) {
	if b := p.baitOf(owner); b != nil {
		return b.kind, true
	}
	return 0, false
}

func (p *Pond) baitOf(owner uint32) *bait {
	for _, b := range p.baits {
		if b.owner == owner {
			return b
		}
	}
	return nil
}

func (p *Pond) uniform(lo, hi float64) float64 {
	return lo + (hi-lo)*p.rng.Float64()
}

// poisson draws a Poisson number with the given mean (Knuth's method, in
// chunks so that a large mean cannot underflow).
func (p *Pond) poisson(mean float64) int {
	n := 0
	for mean > 0 {
		chunk := math.Min(mean, 30)
		mean -= chunk
		limit := math.Exp(-chunk)
		for product := p.rng.Float64(); product > limit; product *= p.rng.Float64() {
			n++
		}
	}
	return n
}

func (p *Pond) inDisc(b *bait, x, z float64) bool {
	return math.Hypot(x-b.x, z-b.z) < p.cfg.radius
}

// tieEps is the distance below which two lengths count as equal. It only
// matters when floats sit on the very same spot: without it, rounding would
// decide which of them a point on their common edge belongs to.
const tieEps = 1e-9

// edgeTaken reports whether a point on the edge of b's disc is water that
// already belongs to a disc: it lies inside another bait's disc, or on the
// edge of the disc of a bait that landed earlier. Two floats on one spot
// share one edge, and the inflow over it (P3) is counted once, for the
// earlier of them.
func (p *Pond) edgeTaken(b *bait, x, z float64) bool {
	earlier := true
	for _, other := range p.baits {
		if other == b {
			earlier = false
			continue
		}
		d := math.Hypot(x-other.x, z-other.z)
		if d < p.cfg.radius-tieEps || (earlier && d <= p.cfg.radius+tieEps) {
			return true
		}
	}
	return false
}

func (p *Pond) inOtherDisc(except *bait, x, z float64) bool {
	for _, b := range p.baits {
		if b != except && p.inDisc(b, x, z) {
			return true
		}
	}
	return false
}

// create adds a roaming fish for a bait's disc, unless a cap forbids it.
func (p *Pond) create(b *bait, sp int, x, z, heading float64) {
	inDisc := 0
	for _, f := range p.fish {
		if !f.dead && p.inDisc(b, f.x, f.z) {
			inDisc++
		}
	}
	if inDisc >= p.cfg.tune.MaxFishPerBait {
		p.Counters.CapHits++
		return
	}
	if len(p.fish) >= p.cfg.tune.MaxFishPerBait*len(p.baits) {
		p.Counters.TotalCapHits++
		return
	}
	p.nextID++
	p.Counters.Created++
	p.fish = append(p.fish, &fish{
		id: p.nextID, sp: sp, x: x, z: z, heading: heading,
		weight: p.uniform(p.cfg.species[sp].WeightKg[0], p.cfg.species[sp].WeightKg[1]),
	})
}

// compact drops dead fish, keeping the order of the rest.
func (p *Pond) compact() {
	kept := p.fish[:0]
	for _, f := range p.fish {
		if !f.dead {
			kept = append(kept, f)
		}
	}
	for i := len(kept); i < len(p.fish); i++ {
		p.fish[i] = nil
	}
	p.fish = kept
}

func (p *Pond) addSign(s Sign) {
	// A species without a sign of its own has nothing to show; the caller
	// has drawn its random numbers already, so dropping it here keeps every
	// stream unchanged.
	if s.Kind == SignNone {
		return
	}
	if len(p.signs) >= maxSignsPerStep {
		p.Counters.SignsCut++
		return
	}
	p.signs = append(p.signs, s)
}

// fishSign puts a sign at a fish's position plus the jitter of G6.
func (p *Pond) fishSign(f *fish, kind SignKind, intensity float64) {
	r := p.cfg.tune.Signs.JitterM * math.Sqrt(p.rng.Float64())
	a := 2 * math.Pi * p.rng.Float64()
	p.addSign(Sign{X: f.x + r*math.Cos(a), Z: f.z + r*math.Sin(a), Kind: kind, Intensity: intensity, FishID: f.id, Species: f.sp})
}

// spook removes the given fish and gives the swirls of G5 for the ones
// closest to (x, z).
func (p *Pond) spook(scared []*fish, x, z float64) {
	if len(scared) == 0 {
		return
	}
	sort.SliceStable(scared, func(i, j int) bool {
		return math.Hypot(scared[i].x-x, scared[i].z-z) < math.Hypot(scared[j].x-x, scared[j].z-z)
	})
	for i, f := range scared {
		if i < p.cfg.tune.Signs.MaxSpookSignsPerEvent {
			p.fishSign(f, SignSwirl, p.cfg.tune.Signs.SpookIntensity)
		}
		f.dead = true
	}
	p.compact()
}

// AddBait puts the owner's default bait (kind 0) in the water at (x, z):
// see AddBaitKind.
func (p *Pond) AddBait(owner uint32, x, z float64) []Sign { return p.AddBaitKind(owner, x, z, 0) }

// AddBaitKind puts the owner's bait of the given kind (Config.BaitKind) in
// the water at (x, z): the float has landed. It samples the fish around it
// (P1) and scares the roaming ones near the splash (S1). A kind the zone
// does not have is taken as the default bait. The returned signs are valid
// until the next call.
func (p *Pond) AddBaitKind(owner uint32, x, z float64, kind int) []Sign {
	p.signs = p.signs[:0]
	p.RemoveBait(owner)
	if kind < 0 || kind >= len(p.cfg.baitIDs) {
		kind = 0
	}
	b := &bait{owner: owner, kind: kind, x: x, z: z, cluster: -1}
	p.baits = append(p.baits, b)
	cfg := p.cfg

	// P1.
	for sp := range cfg.species {
		if cfg.dmax[sp] <= 0 {
			continue
		}
		for k := p.poisson(cfg.dmax[sp] / 100 * cfg.discArea); k > 0; k-- {
			r := cfg.radius * math.Sqrt(p.rng.Float64())
			a := 2 * math.Pi * p.rng.Float64()
			fx, fz := x+r*math.Cos(a), z+r*math.Sin(a)
			if p.inOtherDisc(b, fx, fz) {
				continue
			}
			if p.rng.Float64() >= p.density(sp, fx, fz)/cfg.dmax[sp] {
				continue
			}
			p.create(b, sp, fx, fz, 2*math.Pi*p.rng.Float64())
		}
	}

	// S1: only roaming fish, of anyone's disc.
	if !p.noSplash {
		var scared []*fish
		for _, f := range p.fish {
			if f.state == Roaming && math.Hypot(f.x-x, f.z-z) < cfg.species[f.sp].AI.SplashRadiusM {
				scared = append(scared, f)
			}
		}
		p.spook(scared, x, z)
	}
	return p.signs
}

// RemoveBait takes the owner's bait out of the water without a bite having
// ended (S3, S5): only B7 applies. It does nothing if the owner has no bait.
func (p *Pond) RemoveBait(owner uint32) {
	b := p.baitOf(owner)
	if b == nil {
		return
	}
	if b.counted {
		p.shared.dirty = true
	}
	for _, f := range p.fish {
		if f.bait != b {
			continue
		}
		if f.state == Feeding {
			f.dead = true
			continue
		}
		// B7: back to roaming, going the way it was going.
		f.heading = math.Atan2(b.z-f.z, b.x-f.x)
		f.state, f.bait = Roaming, nil
	}
	p.compact()
	for i, other := range p.baits {
		if other == b {
			p.baits = append(p.baits[:i], p.baits[i+1:]...)
			break
		}
	}
}

// EndBite is RemoveBait for a cast whose bite has ended (hooked, missed,
// stolen, retrieved during the bite): first S2 scares the fish around the
// float, then B7 applies. The returned signs are valid until the next call.
func (p *Pond) EndBite(owner uint32) []Sign {
	p.signs = p.signs[:0]
	b := p.baitOf(owner)
	if b == nil {
		return p.signs
	}
	// S2, with the ruling: roaming fish and fish locked to this bait only.
	var scared []*fish
	for _, f := range p.fish {
		if f.state == Feeding || (f.state != Roaming && f.bait != b) {
			continue
		}
		if math.Hypot(f.x-b.x, f.z-b.z) < p.cfg.species[f.sp].AI.StrikeRadiusM {
			scared = append(scared, f)
		}
	}
	p.spook(scared, b.x, b.z)
	p.RemoveBait(owner)
	return p.signs
}

// RejectBite undoes an offered bite the owner's angler could not take: the
// feeding fish turns away as if it had refused (B6).
func (p *Pond) RejectBite(owner uint32) {
	b := p.baitOf(owner)
	if b == nil || b.feeding == nil {
		return
	}
	p.refuse(b.feeding)
	b.feeding = nil
}

// refuse sends a fish away from its bait (B6).
func (p *Pond) refuse(f *fish) {
	f.heading = math.Atan2(f.z-f.bait.z, f.x-f.bait.x)
	f.state, f.bait = Roaming, nil
}

// Step advances the pond by one AI step. viewers are the positions of the
// players, used to skip ambient signs nobody could see. dayPhaseS is the
// phase of the day in seconds, from the room's clock; any value is accepted
// (taken modulo the day, NaN or infinite: 0). The returned bites and signs
// are valid until the next call.
func (p *Pond) Step(viewers []Point, dayPhaseS float64) ([]Bite, []Sign) {
	cfg := p.cfg
	dt := cfg.dt
	p.bites, p.signs = p.bites[:0], p.signs[:0]
	p.Counters.Steps++

	// The densities of this step; P7 when they changed.
	p.phase = cfg.clampPhase(dayPhaseS)
	p.prev, p.cur = p.cur, p.prev
	cfg.densitiesAt(p.phase, p.cur)
	if !sameTable(p.prev, p.cur) {
		p.track()
	}

	for _, b := range p.baits {
		b.age += dt
		if !b.counted && b.age >= cfg.tune.LandingSettleS {
			b.counted = true
			p.shared.dirty = true
		}
	}

	// P3: inflow over the edge of every disc.
	for _, b := range p.baits {
		for sp, species := range cfg.species {
			if cfg.dmax[sp] <= 0 {
				continue
			}
			mean := dt * species.AI.CruiseSpeedMs * 2 * cfg.radius * cfg.dmax[sp] / 100
			for k := p.poisson(mean); k > 0; k-- {
				phi := 2 * math.Pi * p.rng.Float64()
				fx, fz := b.x+cfg.radius*math.Cos(phi), b.z+cfg.radius*math.Sin(phi)
				if p.edgeTaken(b, fx, fz) {
					continue
				}
				if p.rng.Float64() >= p.density(sp, fx, fz)/cfg.dmax[sp] {
					continue
				}
				// Inward, distributed like the flux through the edge.
				heading := phi + math.Pi + math.Asin(2*p.rng.Float64()-1)
				p.create(b, sp, fx, fz, heading)
			}
		}
	}

	// P8: the water shared by two or more settled baits.
	if !p.noShared {
		p.sharedStep()
	}

	for _, f := range p.fish {
		ai := &cfg.species[f.sp].AI
		switch f.state {
		case Roaming:
			p.roam(f, ai)
		case Approaching:
			p.approach(f, ai)
		case Inspecting:
			f.inspectLeft -= dt
			if f.inspectLeft <= 0 {
				p.decide(f, ai)
			}
		}
	}

	// P5.
	removed := false
	for _, f := range p.fish {
		if f.state == Roaming && !p.inOtherDisc(nil, f.x, f.z) {
			f.dead, removed = true, true
		}
	}
	if removed {
		p.compact()
	}

	// G2: ambient signs away from every bait.
	view := cfg.tune.Signs.ViewM
	for sp, species := range cfg.species {
		mean := dt / 60 * species.AI.Signs.AmbientPerFishPerMin * cfg.dmax[sp] / 100 * cfg.rectW * cfg.rectH
		k := p.poisson(mean)
		if k > maxAmbientCandidatesPerSpecies {
			p.Counters.SignsCut += uint64(k - maxAmbientCandidatesPerSpecies)
			k = maxAmbientCandidatesPerSpecies
		}
		for ; k > 0; k-- {
			x := cfg.rectX + cfg.rectW*p.rng.Float64()
			z := cfg.rectZ + cfg.rectH*p.rng.Float64()
			roll := p.rng.Float64()
			if cfg.dmax[sp] <= 0 || roll >= p.density(sp, x, z)/cfg.dmax[sp] || p.inOtherDisc(nil, x, z) {
				continue
			}
			seen := false
			for _, v := range viewers {
				if math.Hypot(v.X-x, v.Z-z) < view {
					seen = true
					break
				}
			}
			if seen {
				p.addSign(Sign{X: x, Z: z, Kind: cfg.kinds[sp], Intensity: cfg.tune.Signs.NormalIntensity, Species: sp})
			}
		}
	}
	return p.bites, p.signs
}

func sameTable(a, b [][]float64) bool {
	for sp := range a {
		for r := range a[sp] {
			if a[sp][r] != b[sp][r] {
				return false
			}
		}
	}
	return true
}

// track is P7: the fish around the baits follow a change of the densities
// from p.prev to p.cur. Where a density fell, a roaming fish is removed,
// silently, with probability 1 - now/before. Where it rose, every bait draws
// points in its disc as P1 does and keeps one with probability
// increase/dmax; a point that also lies in the disc of a bait that landed
// earlier is that bait's to fill, so that water two discs share is filled
// once. Fish locked to a bait are never touched.
func (p *Pond) track() {
	cfg := p.cfg
	removed := false
	for _, f := range p.fish {
		if f.state != Roaming || !rose(p.cur[f.sp], p.prev[f.sp]) {
			continue
		}
		region := cfg.zone.RegionAt(f.x, f.z)
		if region < 0 {
			continue
		}
		d0, d1 := p.prev[f.sp][region], p.cur[f.sp][region]
		if d0 > 0 && d1 < d0 && p.rng.Float64() < 1-d1/d0 {
			f.dead, removed = true, true
		}
	}
	if removed {
		p.compact()
	}
	for _, b := range p.baits {
		for sp := range cfg.species {
			if cfg.dmax[sp] <= 0 || !rose(p.prev[sp], p.cur[sp]) {
				continue
			}
			for k := p.poisson(cfg.dmax[sp] / 100 * cfg.discArea); k > 0; k-- {
				r := cfg.radius * math.Sqrt(p.rng.Float64())
				a := 2 * math.Pi * p.rng.Float64()
				x, z := b.x+r*math.Cos(a), b.z+r*math.Sin(a)
				inc := 0.0
				if region := cfg.zone.RegionAt(x, z); region >= 0 {
					inc = p.cur[sp][region] - p.prev[sp][region]
				}
				if inc <= 0 || p.ownedByEarlier(b, x, z) || p.rng.Float64() >= inc/cfg.dmax[sp] {
					continue
				}
				p.create(b, sp, x, z, 2*math.Pi*p.rng.Float64())
			}
		}
	}
}

// rose reports whether a species' density rose in some region from before
// to now (with the arguments swapped: whether it fell somewhere).
func rose(before, now []float64) bool {
	for r := range now {
		if now[r] > before[r] {
			return true
		}
	}
	return false
}

// ownedByEarlier reports whether a point lies in the disc of a bait that
// landed before b (one ahead of it in p.baits).
func (p *Pond) ownedByEarlier(b *bait, x, z float64) bool {
	for _, o := range p.baits {
		if o == b {
			return false
		}
		if math.Hypot(x-o.x, z-o.z) < p.cfg.radius {
			return true
		}
	}
	return false
}

// roam is one step of a ROAMING fish: G3, then B1, then P4.
func (p *Pond) roam(f *fish, ai *gamedata.AI) {
	cfg := p.cfg
	dt := cfg.dt
	// G3.
	if p.rng.Float64() < dt/60*ai.Signs.AmbientPerFishPerMin {
		p.fishSign(f, cfg.kinds[f.sp], cfg.tune.Signs.NormalIntensity)
	}
	// B1: the nearest settled bait, whoever owns it, among those the fish
	// eats (B1').
	if !p.noNotice {
		best, tied := math.Inf(1), 0
		for _, b := range p.baits {
			if b.age < cfg.tune.LandingSettleS {
				continue
			}
			d := math.Hypot(f.x-b.x, f.z-b.z)
			if !p.eatsBait(f, b, d, ai) {
				continue
			}
			switch {
			case d < best-tieEps:
				best, tied = d, 1
			case d <= best+tieEps:
				tied++
			}
		}
		// Baits at the same distance (floats on one spot) share the fish:
		// which of them a fish goes for follows from its id, not from the
		// order in which the floats landed. No random number is drawn.
		var nearest *bait
		if tied > 0 {
			skip := int(f.id % uint64(tied))
			for _, b := range p.baits {
				if b.age < cfg.tune.LandingSettleS {
					continue
				}
				if d := math.Hypot(f.x-b.x, f.z-b.z); math.Abs(d-best) > tieEps || !p.eatsBait(f, b, d, ai) {
					continue
				}
				if skip == 0 {
					nearest = b
					break
				}
				skip--
			}
		}
		if nearest != nil && best < ai.NoticeRadiusM && p.rng.Float64() < cfg.noticeP[f.sp] {
			f.state, f.bait = Approaching, nearest
			switch ai.Signs.Approach.Mode {
			case gamedata.ApproachOnce:
				f.onceEmit = p.rng.Float64() < ai.Signs.Approach.Chance
				f.onceDist = p.uniform(ai.Signs.Approach.DistM[0], ai.Signs.Approach.DistM[1])
			case gamedata.ApproachTrail:
				f.trailWait = p.uniform(ai.Signs.Approach.EveryS[0], ai.Signs.Approach.EveryS[1])
			}
			return
		}
	}
	// P4.
	if p.rng.Float64() < dt/cfg.tune.RoamTurnEveryS {
		f.heading = 2 * math.Pi * p.rng.Float64()
	}
	nx := f.x + ai.CruiseSpeedMs*dt*math.Cos(f.heading)
	nz := f.z + ai.CruiseSpeedMs*dt*math.Sin(f.heading)
	here := p.density(f.sp, f.x, f.z)
	roll := p.rng.Float64()
	if here <= 0 || roll < p.density(f.sp, nx, nz)/here {
		f.x, f.z = nx, nz
	} else {
		// A refused step turns the fish around. With the heading kept between
		// turns the walk is a lifted Metropolis chain: reversing on refusal
		// keeps density × uniform heading stationary, so a resting bait sees
		// each species at its data density. A fresh U(0, 2π) here (the rule
		// until 2026-12-14) sent a fish facing a lower-density region back at
		// the border about half the time, so it crossed with 2q/(1+q) instead
		// of q and the species owning a region came out ~10 % short near its
		// border (docs/content/fish-ai/phase-3-fish-ai.md, P4).
		f.heading = math.Mod(f.heading+math.Pi, 2*math.Pi)
	}
}

// eatsBait is rule B1' for a roaming fish and a settled bait at distance d:
// whether the fish counts the bait in B1. A bait whose appeal to the fish's
// species is 1 (the default bait, for every species) and a bait beyond the
// notice radius count without a draw. Otherwise the first time the fish is
// within the notice radius of a bait of that kind it draws once,
// U < appeal, and keeps the answer for every bait of the kind.
//
// "Within" reaches tieEps past the radius: B1 takes the baits within tieEps
// of the nearest one as tied, so a bait just past the radius can tie with
// one just inside it and be picked. It must not be picked unflagged, or a
// fish that refused its kind would lock to it. Baits further out never
// tie with a noticed bait and keep counting without a draw.
func (p *Pond) eatsBait(f *fish, b *bait, d float64, ai *gamedata.AI) bool {
	cfg := p.cfg
	appeal := cfg.appeal[b.kind][f.sp]
	if p.noBaitFilter || appeal >= 1 || !(d < ai.NoticeRadiusM+tieEps) {
		return true
	}
	if f.eats == nil {
		f.eats = make([]int8, len(cfg.baitIDs))
	}
	switch f.eats[b.kind] {
	case eatsYes:
		return true
	case eatsNo:
		return false
	}
	if p.rng.Float64() < appeal {
		f.eats[b.kind] = eatsYes
		return true
	}
	f.eats[b.kind] = eatsNo
	return false
}

// approach is one step of an APPROACHING fish: B3 and G4.
func (p *Pond) approach(f *fish, ai *gamedata.AI) {
	cfg := p.cfg
	b := f.bait
	dx, dz := b.x-f.x, b.z-f.z
	dist := math.Hypot(dx, dz)
	left := dist - ai.ApproachSpeedMs*cfg.dt
	stop := cfg.tune.InspectDistM
	arrived := left <= stop
	if arrived {
		left = stop
	}
	if dist > 0 {
		// Along the line to the bait, to `left` metres from it.
		f.x, f.z = b.x-dx/dist*left, b.z-dz/dist*left
	} else {
		f.x, f.z = b.x+left, b.z
	}
	if arrived {
		f.state = Inspecting
		f.inspectLeft = p.uniform(ai.InspectDurationS[0], ai.InspectDurationS[1])
	}
	switch ai.Signs.Approach.Mode {
	case gamedata.ApproachOnce:
		if f.onceEmit && left <= f.onceDist {
			f.onceEmit = false
			p.fishSign(f, cfg.kinds[f.sp], cfg.tune.Signs.NormalIntensity)
		}
	case gamedata.ApproachTrail:
		if arrived {
			return
		}
		f.trailWait -= cfg.dt
		if f.trailWait <= 0 {
			p.fishSign(f, cfg.kinds[f.sp], cfg.tune.Signs.NormalIntensity)
			f.trailWait = p.uniform(ai.Signs.Approach.EveryS[0], ai.Signs.Approach.EveryS[1])
		}
	}
}

// decide is B4 to B6 for a fish whose inspection is over.
func (p *Pond) decide(f *fish, ai *gamedata.AI) {
	cfg := p.cfg
	b := f.bait
	still := 1.0
	if s := ai.StillBait; s != nil {
		still = s.MinFactor + (1-s.MinFactor)*math.Min(1, b.age/s.FullAfterS)
	}
	// The bait's attraction is not applied here: it filters in B1'.
	chance := math.Min(1, ai.TakeChance*still)
	took := p.rng.Float64() < chance
	if p.onDecision != nil {
		p.onDecision(f.sp, b.age, took)
	}
	if took && b.feeding == nil {
		f.state = Feeding
		b.feeding = f
		p.bites = append(p.bites, Bite{Owner: b.owner, SpeciesID: cfg.species[f.sp].ID, WeightKg: f.weight, FishID: f.id})
		return
	}
	p.refuse(f)
}

// sharedWater is P8's view of the shared water O: the water under the discs
// of two or more counted (settled) baits. The area of O in every habitat
// region depends on the positions of the counted baits only, so it is
// measured again only when that set changes (dirty), and only cluster by
// cluster: a cluster is a set of counted baits whose discs overlap, one to
// the next. Discs of two clusters never overlap, so every point of O lies
// in the discs of one cluster alone. All slices are kept between steps.
type sharedWater struct {
	dirty    bool
	clusters []sharedCluster // the clusters of two or more baits, ordered by their first bait
	area     []float64       // [region]: area of O, m^2

	// Scratch.
	counted []*bait // the counted baits, in landing order
	parent  []int   // union-find over counted
	index   []int   // [root]: index in clusters, or -1
	size    []int   // [root]: baits in the cluster
	cover   []int32 // a cluster's cells: how many of its discs hold the cell's centre
	count   []int   // [species]: C, fish in O
	roaming []int   // [species]: the roaming ones among them
}

// sharedCluster is a cluster of counted baits and the box around their
// discs. baits is in landing order (a bait's rank is its index there); byX
// holds the same baits by x, and xs their x, so that a point is tested only
// against the discs that can reach it.
type sharedCluster struct {
	baits                  []*bait
	byX                    []*bait
	xs                     []float64
	minX, maxX, minZ, maxZ float64
}

// resizeInts returns s with length n, reusing its array when it can.
func resizeInts(s []int, n int) []int {
	if cap(s) < n {
		return make([]int, n)
	}
	return s[:n]
}

// nextCluster appends an empty cluster to w.clusters, reusing the arrays of
// one that was there before, and returns it.
func (w *sharedWater) nextCluster() *sharedCluster {
	if len(w.clusters) < cap(w.clusters) {
		w.clusters = w.clusters[:len(w.clusters)+1]
	} else {
		w.clusters = append(w.clusters, sharedCluster{})
	}
	cl := &w.clusters[len(w.clusters)-1]
	cl.baits, cl.byX, cl.xs = cl.baits[:0], cl.byX[:0], cl.xs[:0]
	cl.minX, cl.maxX, cl.minZ, cl.maxZ = math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	return cl
}

// measureShared finds the clusters of the counted baits and the area of O
// in every region. The area is the number of cells of sharedCellM whose
// centre lies in two or more discs of one cluster and in water, by region.
// The cells sit on one grid whatever the cluster (centres at whole numbers
// of cells plus one half), so the result is the same as measuring the whole
// pond at once; every disc marks the cells of its own square only.
func (p *Pond) measureShared() {
	cfg := p.cfg
	w := &p.shared
	w.dirty = false
	p.Counters.SharedRecomputes++
	for r := range w.area {
		w.area[r] = 0
	}
	w.clusters = w.clusters[:0]
	w.counted = w.counted[:0]
	for _, b := range p.baits {
		b.cluster = -1
		if b.counted {
			w.counted = append(w.counted, b)
		}
	}
	n := len(w.counted)
	w.parent, w.index, w.size = resizeInts(w.parent, n), resizeInts(w.index, n), resizeInts(w.size, n)
	for i := range w.parent {
		w.parent[i], w.index[i], w.size[i] = i, -1, 0
	}
	find := func(i int) int {
		for w.parent[i] != i {
			w.parent[i] = w.parent[w.parent[i]]
			i = w.parent[i]
		}
		return i
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			a, b := w.counted[i], w.counted[j]
			if math.Hypot(a.x-b.x, a.z-b.z) < 2*cfg.radius {
				w.parent[find(i)] = find(j)
			}
		}
	}
	for i := 0; i < n; i++ {
		w.size[find(i)]++
	}
	// Clusters in the order of their first bait, baits in landing order.
	for i, b := range w.counted {
		root := find(i)
		if w.size[root] < 2 {
			continue
		}
		if w.index[root] < 0 {
			w.index[root] = len(w.clusters)
			w.nextCluster()
		}
		cl := &w.clusters[w.index[root]]
		b.cluster, b.rank = w.index[root], len(cl.baits)
		cl.baits = append(cl.baits, b)
		cl.byX = append(cl.byX, b)
		cl.minX, cl.maxX = math.Min(cl.minX, b.x-cfg.radius), math.Max(cl.maxX, b.x+cfg.radius)
		cl.minZ, cl.maxZ = math.Min(cl.minZ, b.z-cfg.radius), math.Max(cl.maxZ, b.z+cfg.radius)
	}
	for c := range w.clusters {
		cl := &w.clusters[c]
		slices.SortStableFunc(cl.byX, func(a, b *bait) int { return cmp.Compare(a.x, b.x) })
		for _, b := range cl.byX {
			cl.xs = append(cl.xs, b.x)
		}
		p.measureCluster(cl)
	}
}

// measureCluster adds the area of O in one cluster to p.shared.area.
func (p *Pond) measureCluster(cl *sharedCluster) {
	cfg := p.cfg
	w := &p.shared
	const cell = sharedCellM
	x0 := math.Floor(cl.minX/cell) * cell
	z0 := math.Floor(cl.minZ/cell) * cell
	centre := func(origin float64, i int) float64 { return origin + (float64(i)+0.5)*cell }
	nx, nz := 0, 0
	for centre(x0, nx) < cl.maxX {
		nx++
	}
	for centre(z0, nz) < cl.maxZ {
		nz++
	}
	if cap(w.cover) < nx*nz {
		w.cover = make([]int32, nx*nz)
	}
	w.cover = w.cover[:nx*nz]
	for i := range w.cover {
		w.cover[i] = 0
	}
	// The cells a disc can hold: those whose centre is within radius of its
	// centre along each axis, one cell of margin on each side.
	span := func(origin, at float64, size int) (lo, hi int) {
		lo = max(0, int(math.Floor((at-cfg.radius-origin)/cell-0.5))-1)
		hi = min(size-1, int(math.Ceil((at+cfg.radius-origin)/cell-0.5))+1)
		return lo, hi
	}
	for _, b := range cl.baits {
		iLo, iHi := span(x0, b.x, nx)
		jLo, jHi := span(z0, b.z, nz)
		for i := iLo; i <= iHi; i++ {
			x := centre(x0, i)
			for j := jLo; j <= jHi; j++ {
				p.Counters.SharedDiscTests++
				if p.inDisc(b, x, centre(z0, j)) {
					w.cover[i*nz+j]++
				}
			}
		}
	}
	for i := 0; i < nx; i++ {
		for j := 0; j < nz; j++ {
			if w.cover[i*nz+j] < 2 {
				continue
			}
			if r := cfg.zone.RegionAt(centre(x0, i), centre(z0, j)); r >= 0 {
				w.area[r] += cell * cell
			}
		}
	}
}

// sharedCover returns how many discs of the cluster's baits contain (x, z)
// and the earliest-landed of them (nil if none). With needFirst false it
// stops counting at two and first may be any of them.
func (p *Pond) sharedCover(cl *sharedCluster, x, z float64, needFirst bool) (n int, first *bait) {
	// Only a bait less than radius away along x can hold the point; the
	// window is a hair wider so that rounding cannot drop one.
	reach := p.cfg.radius + 1e-6
	for k := sort.SearchFloat64s(cl.xs, x-reach); k < len(cl.xs) && cl.xs[k] <= x+reach; k++ {
		b := cl.byX[k]
		p.Counters.SharedDiscTests++
		if !p.inDisc(b, x, z) {
			continue
		}
		n++
		if first == nil || b.rank < first.rank {
			first = b
		}
		if n == 2 && !needFirst {
			break
		}
	}
	return n, first
}

// inShared reports whether a point lies in O.
func (p *Pond) inShared(x, z float64) bool {
	for c := range p.shared.clusters {
		cl := &p.shared.clusters[c]
		if x <= cl.minX || x >= cl.maxX || z <= cl.minZ || z >= cl.maxZ {
			continue
		}
		if n, _ := p.sharedCover(cl, x, z, false); n >= 2 {
			return true
		}
	}
	return false
}

// sharedExpected is E for species sp: the area of O in every region times
// the density there now (P7's blend included), / 100.
func (p *Pond) sharedExpected(sp int) float64 {
	e := 0.0
	for r, a := range p.shared.area {
		e += a * p.cur[sp][r] / 100
	}
	return e
}

// sharedStep is P8 (docs/content/fish-ai/crowding.md): in the shared water
// O, the number of fish of each species returns to its density integral
// with the time constant tau = fishAi.crowdBalanceTauS. For species s, C is
// the number of its fish in O, in any state, and E the sum over regions of
// the area of O there times the density now (P7's blend included) / 100.
//
//   - C < E: fish are born, (E - C) dt / tau of them on average, placed
//     like the density. Every bait of a cluster draws a Poisson number of
//     points uniformly in its disc, (E - C) dt / (tau E) times the number
//     P1 draws; a point is kept if it lies in O, the bait is the
//     earliest-landed counted bait whose disc contains it, and a uniform
//     roll is below density / dmax. Each point of O so has one bait to fill
//     it, and the kept points have a mean of (E - C) dt / tau. A new fish
//     is ROAMING with a random heading.
//   - C > E: every roaming fish of the species in O is removed, silently,
//     with probability min(1, dt (C - E) / (tau R)), R the number of them:
//     (C - E) dt / tau on average. A fish locked to a bait (approaching,
//     inspecting, feeding) is never touched, and no sign is given.
//
// Without O (fewer than two counted baits whose discs overlap) the step
// draws no random number, so a lone angler's pond is the same, bit for bit,
// as before the rule.
func (p *Pond) sharedStep() {
	cfg := p.cfg
	w := &p.shared
	if w.dirty {
		p.measureShared()
	}
	if len(w.clusters) == 0 {
		return
	}
	for sp := range w.count {
		w.count[sp], w.roaming[sp] = 0, 0
	}
	for _, f := range p.fish {
		f.shared = p.inShared(f.x, f.z)
		if f.shared {
			w.count[f.sp]++
			if f.state == Roaming {
				w.roaming[f.sp]++
			}
		}
	}
	dt, tau := cfg.dt, cfg.tune.CrowdBalanceTauS
	for sp := range cfg.species {
		if cfg.dmax[sp] <= 0 {
			continue
		}
		e := p.sharedExpected(sp)
		if !(e > 0) {
			continue
		}
		c := float64(w.count[sp])
		switch {
		case c < e:
			mean := dt * (e - c) / (tau * e) * cfg.dmax[sp] / 100 * cfg.discArea
			for _, b := range p.baits {
				if b.cluster < 0 {
					continue
				}
				cl := &w.clusters[b.cluster]
				for k := p.poisson(mean); k > 0; k-- {
					r := cfg.radius * math.Sqrt(p.rng.Float64())
					a := 2 * math.Pi * p.rng.Float64()
					x, z := b.x+r*math.Cos(a), b.z+r*math.Sin(a)
					if n, first := p.sharedCover(cl, x, z, true); n < 2 || first != b {
						continue
					}
					if p.rng.Float64() >= p.density(sp, x, z)/cfg.dmax[sp] {
						continue
					}
					before := p.Counters.Created
					p.create(b, sp, x, z, 2*math.Pi*p.rng.Float64())
					if born := p.Counters.Created - before; born > 0 {
						p.Counters.SharedBorn += born
						if p.onSharedBirth != nil {
							p.onSharedBirth(b.owner, x, z)
						}
					}
				}
			}
		case c > e && w.roaming[sp] > 0:
			q := math.Min(1, dt*(c-e)/(tau*float64(w.roaming[sp])))
			removed := false
			for _, f := range p.fish {
				if f.sp == sp && f.state == Roaming && f.shared && p.rng.Float64() < q {
					f.dead, removed = true, true
					p.Counters.SharedRemoved++
				}
			}
			if removed {
				p.compact()
			}
		}
	}
}
