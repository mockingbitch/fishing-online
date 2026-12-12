package fish

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"testing"
)

// Rule tests of P8, the shared water (docs/content/fish-ai/crowding.md).
// The measurements of P8 in a crowd are in crowd_measure_test.go.

// crowdSeat is one angler of a scripted session: where the float goes, and
// how the angler plays. A bite is struck at once (the bite ends in the step
// it starts); the float is back on the water restS seconds later. With
// recastS > 0 the angler takes the float out when nothing has bitten
// recastS seconds after it landed and casts it again 2 s later.
type crowdSeat struct {
	at      Point
	restS   float64
	recastS float64
}

// crowdScript runs anglers on one pond for the given number of seconds and
// calls observe after every step (nil: nothing).
func crowdScript(p *Pond, seats []crowdSeat, seconds float64, observe func(step int, bites []Bite, signs []Sign)) {
	cfg := p.cfg
	n := len(seats)
	in := make([]bool, n)
	next := make([]float64, n)
	landed := make([]float64, n)
	for i := range next {
		next[i] = float64(i) * 1.3
	}
	for step := 1; float64(step)*cfg.dt <= seconds; step++ {
		t := float64(step) * cfg.dt
		var landSigns []Sign
		for i, s := range seats {
			switch {
			case !in[i] && t >= next[i]:
				landSigns = append(landSigns, p.AddBait(uint32(i+1), s.at.X, s.at.Z)...)
				in[i], landed[i] = true, t
			case in[i] && s.recastS > 0 && t-landed[i] >= s.recastS:
				p.RemoveBait(uint32(i + 1))
				in[i], next[i] = false, t+2
			}
		}
		bites, signs := p.stay(nil)
		if observe != nil {
			observe(step, bites, append(landSigns, signs...))
		}
		owners := make([]uint32, 0, len(bites))
		for _, b := range bites {
			owners = append(owners, b.Owner)
		}
		for _, o := range owners {
			p.EndBite(o)
			in[o-1], next[o-1] = false, t+seats[o-1].restS
		}
	}
}

// pondHash plays a script and hashes everything a pond shows or holds after
// every step: bites, signs, and every fish's id, species, position, heading
// and state. P8's own counters are left out.
func pondHash(cfg *Config, seed uint64, seats []crowdSeat, seconds float64, noShared bool) (sum uint64, bites int, c Counters) {
	h := fnv.New64a()
	p := newPond(cfg, seeded(seed))
	p.noShared = noShared
	put := func(vs ...float64) {
		var buf [8]byte
		for _, v := range vs {
			binary.LittleEndian.PutUint64(buf[:], math.Float64bits(v))
			h.Write(buf[:])
		}
	}
	crowdScript(p, seats, seconds, func(step int, bs []Bite, signs []Sign) {
		put(float64(step))
		for _, b := range bs {
			put(float64(b.Owner), float64(b.FishID), b.WeightKg, float64(speciesIndex(cfg, b.SpeciesID)))
			bites++
		}
		for _, s := range signs {
			put(s.X, s.Z, float64(s.Kind), s.Intensity, float64(s.FishID))
		}
		for _, f := range p.fish {
			put(float64(f.id), float64(f.sp), f.x, f.z, f.heading, float64(f.state))
		}
	})
	return h.Sum64(), bites, p.Counters
}

// Without shared water (fewer than two settled baits whose discs overlap)
// P8 draws no random number and changes nothing: a lone angler, two anglers
// more than two radii apart, and two anglers side by side of whom one never
// lets the float settle play the same game, bit for bit, with P8 on and off.
// Two settled floats side by side do differ: the knob does switch P8.
func TestSharedWaterNeedsTwoSettledDiscs(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	settle := cfg.tune.LandingSettleS
	if settle < 1 {
		t.Fatalf("landingSettleS %v: the test needs a float that is out again before it settles", settle)
	}
	far := pointAt(cfg, 130+40, 13)
	if d := math.Hypot(far.X-a.X, far.Z-a.Z); d <= 2*cfg.radius {
		t.Fatalf("test bug: the far float is only %.1f m away", d)
	}
	cases := []struct {
		name  string
		seats []crowdSeat
		same  bool
	}{
		{"one float", []crowdSeat{{a, 30, 0}}, true},
		{"one float recasting", []crowdSeat{{a, 5, 45}}, true},
		{"two floats more than two radii apart", []crowdSeat{{a, 30, 0}, {far, 30, 0}}, true},
		// Out again before it is settled: its disc never counts.
		{"two floats 3 m apart, one never settled", []crowdSeat{{a, 30, 0}, {Point{a.X + 3, a.Z}, 0.5, settle - 1}}, true},
		{"two settled floats 3 m apart", []crowdSeat{{a, 30, 0}, {Point{a.X + 3, a.Z}, 30, 0}}, false},
	}
	const seconds = 1800.0
	for i, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			on, bitesOn, counters := pondHash(cfg, uint64(8100+i), c.seats, seconds, false)
			off, bitesOff, _ := pondHash(cfg, uint64(8100+i), c.seats, seconds, true)
			t.Logf("P8 on %x (%d bites), off %x (%d bites); P8 born %d, removed %d, measurements %d", on, bitesOn, off, bitesOff, counters.SharedBorn, counters.SharedRemoved, counters.SharedRecomputes)
			if bitesOn < 5 {
				t.Fatalf("only %d bites: the script proves too little", bitesOn)
			}
			if c.same && (on != off || counters.SharedBorn != 0 || counters.SharedRemoved != 0) {
				t.Fatalf("P8 changed a game without shared water")
			}
			if !c.same && (on == off || counters.SharedBorn == 0) {
				t.Fatalf("two settled floats side by side played the same game with P8 on and off")
			}
		})
	}
}

// P8 never touches a fish locked to a bait (approaching, inspecting or
// feeding: B2, B8), however far its species is above the density integral
// of the shared water, and removes only roaming fish in that water.
func TestSharedWaterLeavesLockedFish(t *testing.T) {
	a := shelf(t)
	b := Point{a.X + 3, a.Z}
	p := emptyPond(t, 8200, a, b)
	p.noNotice, p.noSplash = true, true
	for _, bt := range p.baits {
		bt.counted = true
	}
	p.shared.dirty = true
	var locked, roamingIn []*fish
	// Far more carp in the shared water than its densities give.
	for k := 0; k < 120; k++ {
		ang := 2 * math.Pi * float64(k) / 120
		f := p.put(carp, a.X+1.5+4*math.Cos(ang), a.Z+4*math.Sin(ang))
		switch k % 3 {
		case 0:
			p.lock(f, 1)
		case 1:
			p.lock(f, 2)
			f.state, f.inspectLeft = Inspecting, 1e9
		default:
			roamingIn = append(roamingIn, f)
			continue
		}
		locked = append(locked, f)
	}
	feeder := p.put(carp, a.X+0.5, a.Z)
	p.lock(feeder, 1)
	feeder.state, p.baitOf(1).feeding = Feeding, feeder
	locked = append(locked, feeder)
	// A roaming carp in one disc only: not in the shared water.
	alone := p.put(carp, a.X-p.cfg.radius+1, a.Z)
	for step := 0; step < 400; step++ {
		p.sharedStep()
	}
	for _, f := range locked {
		if !p.alive(f) {
			t.Fatalf("P8 removed fish %d, locked to a bait in state %d", f.id, f.state)
		}
	}
	for _, f := range roamingIn {
		if p.alive(f) {
			t.Fatalf("roaming carp %d is still in the shared water, %d locked carp above the integral", f.id, len(locked))
		}
	}
	if !p.alive(alone) {
		t.Fatal("P8 removed a roaming fish outside the shared water")
	}
	if p.Counters.SharedRemoved != uint64(len(roamingIn)) {
		t.Fatalf("P8 removed %d fish, want the %d roaming carp", p.Counters.SharedRemoved, len(roamingIn))
	}
}

// Floats on the very same spot share the whole of their discs, so P8 makes
// that water hold its density integral instead of what one float holds (a
// lone disc on the shelf holds some 5-9 % less, T13b). It must not hold
// more: two and three floats on one spot hold at most the integral (+4 %
// for sampling noise), and a third float adds nothing to two (within 4 %).
// That is the whole of what stacking floats gains: the logged figure with
// P8 off shows the rule before it.
func TestSharedWaterOnOneSpotHoldsNoMore(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	ponds := runs(300)
	resting := func(seed uint64, noShared bool, baits ...Point) float64 {
		rng := seeded(seed)
		sum, samples := 0.0, 0
		for i := 0; i < ponds; i++ {
			p := newPond(cfg, rng)
			p.noNotice, p.noSplash, p.noShared = true, true, noShared
			for owner, b := range baits {
				p.AddBait(uint32(owner+1), b.X, b.Z)
			}
			for step := 1; step <= 600*cfg.tune.StepHz; step++ {
				p.stay(nil)
				if step >= 60*cfg.tune.StepHz {
					sum += float64(fishInDisc(p, a))
					samples++
				}
			}
		}
		return sum / float64(samples)
	}
	integral := unionIntegral(cfg, a)
	single := resting(8300, false, a)
	t.Logf("one float: %.2f fish, the densities give %.2f (%+.1f %%)", single, integral, 100*(single/integral-1))
	held := map[int]float64{}
	for _, n := range []int{2, 3} {
		baits := make([]Point, n)
		for k := range baits {
			baits[k] = a
		}
		on := resting(uint64(8300+n), false, baits...)
		off := resting(uint64(8300+n), true, baits...)
		held[n] = on
		t.Logf("%d floats on one spot: %.2f fish with P8 (%+.1f %% of the integral, %+.1f %% of one float), %.2f without P8", n, on, 100*(on/integral-1), 100*(on/single-1), off)
		if on > 1.04*integral {
			t.Errorf("%d floats on one spot hold %.2f fish with P8, above the density integral %.2f +4 %%", n, on, integral)
		}
	}
	if math.Abs(held[3]/held[2]-1) > 0.04 {
		t.Errorf("a third float on the spot changes the fish held from %.2f to %.2f, more than 4 %%", held[2], held[3])
	}
}

// wholeSharedArea measures the shared water over the whole pond at once, on
// the same grid as measureShared: every counted bait is tested for every
// cell of the box around all of them.
func wholeSharedArea(p *Pond) []float64 {
	cfg := p.cfg
	area := make([]float64, len(cfg.zone.Habitats.Regions))
	minX, maxX, minZ, maxZ := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	var counted []*bait
	for _, b := range p.baits {
		if b.counted {
			counted = append(counted, b)
			minX, maxX = math.Min(minX, b.x-cfg.radius), math.Max(maxX, b.x+cfg.radius)
			minZ, maxZ = math.Min(minZ, b.z-cfg.radius), math.Max(maxZ, b.z+cfg.radius)
		}
	}
	if len(counted) < 2 {
		return area
	}
	x0, z0 := math.Floor(minX/sharedCellM)*sharedCellM, math.Floor(minZ/sharedCellM)*sharedCellM
	for i := 0; x0+(float64(i)+0.5)*sharedCellM < maxX; i++ {
		x := x0 + (float64(i)+0.5)*sharedCellM
		for j := 0; z0+(float64(j)+0.5)*sharedCellM < maxZ; j++ {
			z := z0 + (float64(j)+0.5)*sharedCellM
			n := 0
			for _, b := range counted {
				if p.inDisc(b, x, z) {
					n++
				}
			}
			if n < 2 {
				continue
			}
			if r := cfg.zone.RegionAt(x, z); r >= 0 {
				area[r] += sharedCellM * sharedCellM
			}
		}
	}
	return area
}

// Measuring the shared water cluster by cluster gives the very same area,
// bit for bit, as measuring the whole pond at once, for layouts with several
// clusters, chains, floats on one spot, floats far apart and floats that do
// not count; and a cluster holds exactly the counted baits linked by
// overlapping discs.
func TestSharedClustersMatchTheWholePond(t *testing.T) {
	cfg := realConfig(t)
	script := seeded(8400)
	nonEmpty, multi := 0, 0
	for layout := 0; layout < 300; layout++ {
		p := newPond(cfg, seeded(uint64(layout)))
		n := 2 + int(script.Float64()*23)
		for i := 0; i < n; i++ {
			var at Point
			switch k := script.Float64(); {
			case k < 0.15 && i > 0: // on the spot of an earlier float
				prev := p.baits[int(script.Float64()*float64(len(p.baits)))]
				at = Point{prev.x, prev.z}
			case k < 0.5 && i > 0: // near an earlier float
				prev := p.baits[int(script.Float64()*float64(len(p.baits)))]
				at = Point{prev.x + 30*(script.Float64()-0.5), prev.z + 30*(script.Float64()-0.5)}
			default:
				x, z := cfg.zone.World.PointAt(360*script.Float64(), 2+30*script.Float64())
				at = Point{x, z}
			}
			p.AddBait(uint32(i+1), at.X, at.Z)
		}
		for _, b := range p.baits {
			b.counted = script.Float64() < 0.8
		}
		p.measureShared()
		want := wholeSharedArea(p)
		for r := range want {
			if p.shared.area[r] != want[r] {
				t.Fatalf("layout %d (%d floats): region %d has %v m^2 of shared water by cluster, %v over the whole pond", layout, n, r, p.shared.area[r], want[r])
			}
			if want[r] > 0 {
				nonEmpty++
			}
		}
		if len(p.shared.clusters) > 1 {
			multi++
		}
		// Clusters: counted baits whose discs overlap share one; a bait in
		// no cluster overlaps no other counted bait.
		for i, a := range p.baits {
			for _, b := range p.baits[i+1:] {
				overlap := a.counted && b.counted && math.Hypot(a.x-b.x, a.z-b.z) < 2*cfg.radius
				if overlap && (a.cluster < 0 || a.cluster != b.cluster) {
					t.Fatalf("layout %d: overlapping counted baits in clusters %d and %d", layout, a.cluster, b.cluster)
				}
			}
			if a.cluster >= 0 && !a.counted {
				t.Fatalf("layout %d: a bait that does not count is in cluster %d", layout, a.cluster)
			}
		}
		for c, cl := range p.shared.clusters {
			if len(cl.baits) < 2 {
				t.Fatalf("layout %d: cluster %d has %d baits", layout, c, len(cl.baits))
			}
			for k := 1; k < len(cl.baits); k++ {
				if indexOf(p, cl.baits[k-1]) >= indexOf(p, cl.baits[k]) {
					t.Fatalf("layout %d: cluster %d is not in landing order", layout, c)
				}
			}
		}
	}
	if nonEmpty < 100 || multi < 30 {
		t.Fatalf("the layouts were too plain: %d regions with shared water, %d layouts with several clusters", nonEmpty, multi)
	}
}

func indexOf(p *Pond, b *bait) int {
	for i, o := range p.baits {
		if o == b {
			return i
		}
	}
	return -1
}

// The shared water is measured again only when its set of counted baits
// changes: floats settling, a counted float leaving. A float that lands
// changes nothing until it settles, and steps in between measure nothing.
func TestSharedWaterIsMeasuredOnChange(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	p := newPond(cfg, seeded(8500))
	p.noNotice, p.noSplash = true, true
	settleSteps := int(math.Ceil(cfg.tune.LandingSettleS/cfg.dt - 1e-9))
	steps := func(n int) {
		for i := 0; i < n; i++ {
			p.stay(nil)
		}
	}
	expect := func(what string, recomputes uint64, clusters int) {
		t.Helper()
		if p.Counters.SharedRecomputes != recomputes || len(p.shared.clusters) != clusters {
			t.Fatalf("%s: %d measurements and %d clusters, want %d and %d", what, p.Counters.SharedRecomputes, len(p.shared.clusters), recomputes, clusters)
		}
	}
	p.AddBait(1, a.X, a.Z)
	p.AddBait(2, a.X+3, a.Z)
	steps(settleSteps - 1)
	expect("before the floats settle", 0, 0)
	steps(1)
	expect("the step both floats settle", 1, 1)
	steps(100)
	expect("100 steps later", 1, 1)
	p.AddBait(3, a.X+6, a.Z)
	steps(settleSteps - 1)
	expect("a third float, not yet settled", 1, 1)
	steps(1)
	expect("the third float settled", 2, 1)
	if n := len(p.shared.clusters[0].baits); n != 3 {
		t.Fatalf("the cluster has %d baits, want 3", n)
	}
	p.RemoveBait(1)
	expect("right after a counted float left", 2, 1)
	steps(1)
	expect("the step after a counted float left", 3, 1)
	p.RemoveBait(2)
	steps(1)
	expect("one float left", 4, 0)
}

// The same seed and calls give the same game, bit for bit, with P8 at work:
// eight anglers in a row, some casting again often, one leaving and coming
// back, so that the shared water is measured again many times.
func TestSharedWaterIsDeterministic(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	var seats []crowdSeat
	for i := 0; i < 8; i++ {
		recast := 0.0
		if i%3 == 1 {
			recast = 20 + 5*float64(i)
		}
		seats = append(seats, crowdSeat{Point{a.X + 2.9*float64(i), a.Z}, 30, recast})
	}
	h1, bites, c1 := pondHash(cfg, 8600, seats, 1800, false)
	h2, _, c2 := pondHash(cfg, 8600, seats, 1800, false)
	h3, _, _ := pondHash(cfg, 8601, seats, 1800, false)
	t.Logf("hash %x, %d bites; P8 born %d, removed %d, measurements %d", h1, bites, c1.SharedBorn, c1.SharedRemoved, c1.SharedRecomputes)
	if h1 != h2 || c1 != c2 {
		t.Fatal("the same seed and calls gave a different game")
	}
	if h1 == h3 {
		t.Fatal("a different seed gave the same game")
	}
	if c1.SharedBorn < 50 || c1.SharedRemoved < 10 || c1.SharedRecomputes < 50 || bites < 50 {
		t.Fatalf("P8 did too little to prove anything: born %d, removed %d, measurements %d, bites %d", c1.SharedBorn, c1.SharedRemoved, c1.SharedRecomputes, bites)
	}
}

// countedPond returns a pond at phase phaseS with baits at the given points,
// in that landing order, all counted, the shared water measured, no fish.
func countedPond(cfg *Config, seed uint64, phaseS float64, at ...Point) *Pond {
	p := NewPond(cfg, seeded(seed), phaseS)
	for i, a := range at {
		p.AddBait(uint32(i+1), a.X, a.Z)
	}
	p.fish = nil
	for _, b := range p.baits {
		b.age, b.counted = cfg.tune.LandingSettleS, true
	}
	p.measureShared()
	return p
}

// earliestCover returns the owner of the earliest-landed counted bait whose
// disc holds the point, and how many counted discs hold it.
func earliestCover(p *Pond, x, z float64) (owner uint32, n int) {
	for _, b := range p.baits {
		if b.counted && p.inDisc(b, x, z) {
			if n++; n == 1 {
				owner = b.owner
			}
		}
	}
	return owner, n
}

// P8 creates a fish only in the shared water, for the earliest-landed bait
// whose disc holds the point: never in water one disc alone holds, and
// never twice for one point. The middle float of the row landed last: every
// point of the shared water in its disc is also in an earlier disc, so it
// must never be given a fish.
func TestSharedBirthsLandInTheSharedWater(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	births, inO := 0, 0
	byOwner := map[uint32]int{}
	for seed := uint64(0); seed < 50; seed++ {
		p := countedPond(cfg, 8700+seed, testPhase(cfg), a, Point{a.X + 16, a.Z}, Point{a.X + 8, a.Z})
		p.onSharedBirth = func(owner uint32, x, z float64) {
			births++
			first, n := earliestCover(p, x, z)
			if n < 2 || !p.inShared(x, z) {
				t.Fatalf("P8 created a fish at (%.2f, %.2f), under %d counted discs: not in the shared water", x, z, n)
			}
			inO++
			if owner != first {
				t.Fatalf("P8 created a fish at (%.2f, %.2f) for bait %d; the earliest-landed bait holding it is %d", x, z, owner, first)
			}
			byOwner[owner]++
		}
		// No fish are kept, so C stays 0 and P8 keeps creating them.
		for step := 0; step < 200; step++ {
			p.sharedStep()
			p.fish = p.fish[:0]
		}
	}
	t.Logf("%d births, all in the shared water; by bait %v", births, byOwner)
	if byOwner[3] != 0 {
		t.Fatalf("the float that landed last was given %d fish", byOwner[3])
	}
	if births < 1000 || byOwner[1] == 0 || byOwner[2] == 0 {
		t.Fatalf("too few births to prove anything: %d, by bait %v", births, byOwner)
	}
}

// Two floats 20 m apart share a lens of water. P8 brings the lens to its
// density integral and leaves the water each disc holds alone as the rule
// before it does: at rest (no noticing, no splash), the fish in the private
// part of each disc are the same with P8 on and off (within 8 %), and the
// lens holds its integral (within 8 %).
func TestSharedWaterKeepsPrivateWater(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	b := Point{a.X + 20, a.Z}
	ponds := runs(200)
	type held struct{ private, lens float64 }
	resting := func(seed uint64, noShared bool) held {
		rng := seeded(seed)
		var sum held
		samples := 0
		for i := 0; i < ponds; i++ {
			p := newPond(cfg, rng)
			p.noNotice, p.noSplash, p.noShared = true, true, noShared
			p.AddBait(1, a.X, a.Z)
			p.AddBait(2, b.X, b.Z)
			for step := 1; step <= 600*cfg.tune.StepHz; step++ {
				p.stay(nil)
				if step < 60*cfg.tune.StepHz || step%4 != 0 {
					continue
				}
				samples++
				for _, f := range p.fish {
					inA := math.Hypot(f.x-a.X, f.z-a.Z) < cfg.radius
					inB := math.Hypot(f.x-b.X, f.z-b.Z) < cfg.radius
					switch {
					case inA && inB:
						sum.lens++
					case inA || inB:
						sum.private++
					}
				}
			}
		}
		return held{sum.private / float64(samples), sum.lens / float64(samples)}
	}
	// The lens integral: the union of the discs counts it once, the two
	// discs apart twice.
	lens := unionIntegral(cfg, a) + unionIntegral(cfg, b) - unionIntegral(cfg, a, b)
	on, off := resting(8800, false), resting(8800, true)
	t.Logf("private water: %.2f fish with P8, %.2f without; lens: %.2f with P8, %.2f without, the densities give %.2f", on.private, off.private, on.lens, off.lens, lens)
	if math.Abs(on.private/off.private-1) > 0.08 {
		t.Errorf("the water one disc alone holds has %.2f fish with P8, %.2f without: P8 must not change it (+-8 %%)", on.private, off.private)
	}
	if math.Abs(on.lens/lens-1) > 0.08 {
		t.Errorf("the shared lens holds %.2f fish with P8, the densities give %.2f (+-8 %%)", on.lens, lens)
	}
}

// When a species has more fish in the shared water than its integral, P8
// removes (C - E) dt / tau of its roaming fish there per step on average,
// whatever their number R, and none of the locked ones.
func TestSharedRemovalRate(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	p := countedPond(cfg, 8900, testPhase(cfg), a, Point{a.X + 3, a.Z})
	p.noNotice, p.noSplash = true, true
	e := p.sharedExpected(carp)
	if e < 1 {
		t.Fatalf("test bug: the carp integral of the lens is only %.2f", e)
	}
	mid := Point{a.X + 1.5, a.Z}
	script := seeded(8901)
	put := func() *fish {
		r, ang := 2*math.Sqrt(script.Float64()), 2*math.Pi*script.Float64()
		return p.put(carp, mid.X+r*math.Cos(ang), mid.Z+r*math.Sin(ang))
	}
	trials := 8000
	if raceEnabled {
		trials = 3000
	}
	for _, c := range []struct{ roaming, excess int }{{10, 20}, {30, 30}, {40, 40}, {5, 3}} {
		locked := int(math.Ceil(e)) + c.excess - c.roaming
		if locked < 0 {
			t.Fatalf("test bug: %d roaming carp already exceed E + %d", c.roaming, c.excess)
		}
		total := float64(c.roaming + locked)
		want := cfg.dt * (total - e) / cfg.tune.CrowdBalanceTauS
		removed := 0
		for trial := 0; trial < trials; trial++ {
			p.fish = p.fish[:0]
			var roaming []*fish
			for k := 0; k < c.roaming; k++ {
				roaming = append(roaming, put())
			}
			for k := 0; k < locked; k++ {
				p.lock(put(), 1)
			}
			p.sharedStep()
			for _, f := range roaming {
				if !p.alive(f) {
					removed++
				}
			}
			alive := 0
			for _, f := range p.fish {
				if f.sp == carp && f.state != Roaming {
					alive++
				}
			}
			if alive != locked {
				t.Fatalf("P8 removed a locked carp: %d of %d left", alive, locked)
			}
		}
		got := float64(removed) / float64(trials)
		t.Logf("R %d, C %.0f, E %.2f: %.4f carp removed per step, dt (C - E) / tau = %.4f", c.roaming, total, e, got, want)
		if math.Abs(got/want-1) > 0.08 {
			t.Errorf("R %d, C - E %.2f: %.4f roaming carp removed per step, want %.4f (+-8 %%)", c.roaming, total-e, got, want)
		}
	}
}

// E follows the clock: the integral P8 balances to is the area of the
// shared water times the densities of the moment, at the settled middle of
// the night and in the middle of the blend into dusk alike.
func TestSharedExpectationFollowsTheClock(t *testing.T) {
	cfg := realConfig(t)
	at := []Point{pointAt(cfg, 130, 5.5), pointAt(cfg, 130, 8), pointAt(cfg, 130, 12)}
	phases := map[string]float64{
		"middle of the night": settledMiddle(t, cfg, "night"),
		"blend into dusk":     periodStart(t, cfg, "dusk") + cfg.blendS/2,
	}
	for name, phase := range phases {
		p := countedPond(cfg, 9000, phase, at...)
		area := wholeSharedArea(p)
		tab := cfg.tableAt(phase)
		differs := false
		for sp := range cfg.species {
			hand, base := 0.0, 0.0
			for r, a := range area {
				hand += a * tab[sp][r] / 100
				base += a * cfg.sets[0][sp][r] / 100
			}
			got := p.sharedExpected(sp)
			t.Logf("%s, %s: E %.4f, by hand %.4f (the base set would give %.4f)", name, cfg.species[sp].ID, got, hand, base)
			if math.Abs(got-hand) > 1e-9*math.Max(1, hand) {
				t.Errorf("%s, %s: E = %v, want %v", name, cfg.species[sp].ID, got, hand)
			}
			differs = differs || math.Abs(base-hand) > 0.01*math.Max(1, hand)
		}
		if !differs {
			t.Fatalf("%s: the densities of the moment equal the base set here, so the test proves nothing", name)
		}
	}
}
