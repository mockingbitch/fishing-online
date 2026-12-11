package fish

import (
	"fmt"
	"math"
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

// Config is the read-only setup of the ponds of one zone.
type Config struct {
	zone    *gamedata.Zone
	tune    gamedata.FishAI
	species []*gamedata.Species
	// Per species, in zone order.
	attraction []float64
	dmax       []float64
	kinds      []SignKind
	noticeP    []float64 // chance to notice in one step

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
	// Bounding rectangle of the lake, for ambient signs.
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
	c := &Config{
		zone:     zone,
		tune:     tune,
		dt:       1 / float64(tune.StepHz),
		radius:   tune.ActiveRadiusM,
		discArea: math.Pi * tune.ActiveRadiusM * tune.ActiveRadiusM,
		rectX:    zone.World.Lake.CenterX - zone.World.Lake.RadiusX,
		rectZ:    zone.World.Lake.CenterZ - zone.World.Lake.RadiusZ,
		rectW:    2 * zone.World.Lake.RadiusX,
		rectH:    2 * zone.World.Lake.RadiusZ,
	}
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
		c.attraction = append(c.attraction, data.Gear.BaitAttraction[id])
		c.dmax = append(c.dmax, zone.Habitats.MaxDensityAll(id))
		c.kinds = append(c.kinds, kind)
		c.noticeP = append(c.noticeP, 1-math.Pow(1-sp.AI.NoticeChancePerS, c.dt))
	}
	return c, nil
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
}

type bait struct {
	owner   uint32
	x, z    float64
	age     float64 // seconds since landing, in whole AI steps
	feeding *fish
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

	inspectLeft float64 // INSPECTING: seconds left
	// Approach signs (G4).
	onceEmit  bool
	onceDist  float64
	trailWait float64
}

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

	Counters Counters

	// Test knobs: measurements that need a rule switched off or observed.
	noNotice   bool
	noSplash   bool
	onDecision func(species int, baitAgeS float64, took bool)
}

// NewPond returns an empty pond drawing from rng, at phase dayPhaseS of the
// day (seconds; clamped like Step's).
func NewPond(cfg *Config, rng Rand, dayPhaseS float64) *Pond {
	p := &Pond{cfg: cfg, rng: rng, cur: cfg.newTable(), prev: cfg.newTable()}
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

// AddBait puts the owner's bait in the water at (x, z): the float has
// landed. It samples the fish around it (P1) and scares the roaming ones
// near the splash (S1). The returned signs are valid until the next call.
func (p *Pond) AddBait(owner uint32, x, z float64) []Sign {
	p.signs = p.signs[:0]
	p.RemoveBait(owner)
	b := &bait{owner: owner, x: x, z: z}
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
	// B1: the nearest settled bait, whoever owns it.
	if !p.noNotice {
		best, tied := math.Inf(1), 0
		for _, b := range p.baits {
			if b.age < cfg.tune.LandingSettleS {
				continue
			}
			switch d := math.Hypot(f.x-b.x, f.z-b.z); {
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
				if b.age < cfg.tune.LandingSettleS || math.Abs(math.Hypot(f.x-b.x, f.z-b.z)-best) > tieEps {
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
		f.heading = 2 * math.Pi * p.rng.Float64()
	}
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
	chance := math.Min(1, ai.TakeChance*cfg.attraction[f.sp]*still)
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
