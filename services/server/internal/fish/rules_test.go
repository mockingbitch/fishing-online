package fish

import (
	"math"
	"reflect"
	"testing"
)

// The rules that must hold every time (design section 7, T17-T26), each
// tested on a pond set up by hand.

// put places a roaming fish without going through P1.
func (p *Pond) put(sp int, x, z float64) *fish {
	p.nextID++
	f := &fish{id: p.nextID, sp: sp, x: x, z: z, weight: p.cfg.species[sp].WeightKg[0]}
	p.fish = append(p.fish, f)
	return f
}

// settle ages every bait past landingSettleS without stepping the fish.
func (p *Pond) settle() {
	for _, b := range p.baits {
		b.age = p.cfg.tune.LandingSettleS + 1
	}
}

// emptyPond returns a pond with baits at the given points and no fish.
func emptyPond(t *testing.T, seed uint64, baits ...Point) *Pond {
	t.Helper()
	p := newPond(realConfig(t), seeded(seed))
	for i, b := range baits {
		p.AddBait(uint32(i+1), b.X, b.Z)
	}
	p.fish = nil
	p.settle()
	return p
}

func (p *Pond) alive(f *fish) bool {
	for _, other := range p.fish {
		if other == f {
			return true
		}
	}
	return false
}

// lock makes a fish approach a bait as B1 would.
func (p *Pond) lock(f *fish, owner uint32) {
	f.state, f.bait = Approaching, p.baitOf(owner)
}

// shelf is a point on the near shelf, far from the bay and from reeds.
func shelf(t *testing.T) Point {
	t.Helper()
	cfg := realConfig(t)
	return pointAt(cfg, 130, 13)
}

// T17 (B2): a locked fish keeps its bait when another lands closer.
func TestLockedFishKeepsItsBait(t *testing.T) {
	a := shelf(t)
	p := emptyPond(t, 1, a)
	f := p.put(carp, a.X+5, a.Z)
	p.lock(f, 1)
	// A second bait lands right next to the fish, much closer than its own.
	p.AddBait(2, a.X+5.5, a.Z)
	p.fish = []*fish{f} // drop what P1 sampled around the new bait
	p.settle()
	if !p.alive(f) || f.bait != p.baitOf(1) {
		t.Fatal("the landing of a second bait changed or removed a locked fish")
	}
	for i := 0; i < 400 && f.state != Roaming && f.state != Feeding; i++ {
		before := math.Hypot(f.x-a.X, f.z-a.Z)
		p.fish = []*fish{f}
		p.stay(nil)
		if f.bait != nil && f.bait != p.baitOf(1) {
			t.Fatalf("step %d: the fish switched to the other bait", i)
		}
		if f.state == Approaching && math.Hypot(f.x-a.X, f.z-a.Z) > before+1e-9 {
			t.Fatalf("step %d: the fish moved away from its own bait", i)
		}
	}
	if f.state != Roaming && f.state != Feeding {
		t.Fatal("the fish never reached a decision")
	}
	if b2 := p.baitOf(2); b2.feeding != nil {
		t.Fatal("the fish ended up feeding on the other player's bait")
	}
}

// A roaming fish goes for the nearest settled bait, whoever owns it (B1),
// and never for one that has not settled.
func TestNoticeNearestSettledBait(t *testing.T) {
	a := shelf(t)
	for trial := uint64(0); trial < 40; trial++ {
		p := emptyPond(t, 10+trial, a, Point{a.X + 6, a.Z})
		f := p.put(carp, a.X+4, a.Z) // 4 m from bait 1, 2 m from bait 2
		for i := 0; i < 200 && f.state == Roaming && p.alive(f); i++ {
			p.fish = []*fish{f}
			f.x, f.z = a.X+4, a.Z // hold it in place: only B1 is under test
			p.stay(nil)
		}
		if f.bait != p.baitOf(2) {
			t.Fatalf("trial %d: the fish locked to the farther bait", trial)
		}
		// Same, but the near bait has just landed: it does not count.
		p = emptyPond(t, 10+trial, a, Point{a.X + 6, a.Z})
		p.baitOf(2).age = 0
		f = p.put(carp, a.X+4, a.Z)
		for i := 0; i < 2*int(p.cfg.tune.LandingSettleS)-2 && f.state == Roaming; i++ {
			p.fish = []*fish{f}
			f.x, f.z = a.X+4, a.Z
			p.stay(nil)
			if f.bait == p.baitOf(2) {
				t.Fatalf("trial %d: the fish locked to a bait %.1f s old", trial, p.baitOf(2).age)
			}
		}
	}
	// Outside the notice radius nothing happens, however long.
	p := emptyPond(t, 99, a)
	f := p.put(tilapia, a.X+p.cfg.species[tilapia].AI.NoticeRadiusM+0.01, a.Z)
	for i := 0; i < 500; i++ {
		f.x, f.z = a.X+p.cfg.species[tilapia].AI.NoticeRadiusM+0.01, a.Z
		p.fish = []*fish{f}
		p.stay(nil)
		if f.state != Roaming {
			t.Fatal("a fish noticed a bait from beyond its notice radius")
		}
	}
}

// T19 (S1): a landing float scares roaming fish within their species' splash
// radius and no fish that is locked, whoever to.
func TestLandingSplash(t *testing.T) {
	a := shelf(t)
	p := emptyPond(t, 2, a)
	cfg := p.cfg
	land := Point{a.X + 6, a.Z}
	carpR, grassR := cfg.species[carp].AI.SplashRadiusM, cfg.species[grass].AI.SplashRadiusM
	if cfg.species[tilapia].AI.SplashRadiusM != 0 || carpR <= 0 || grassR <= carpR {
		t.Fatalf("test assumes splash radii 0 < carp < grass, tilapia 0; got %v %v", carpR, grassR)
	}
	roamNear := p.put(carp, land.X+carpR-0.1, land.Z)
	roamEdge := p.put(carp, land.X+carpR+0.1, land.Z)
	grassNear := p.put(grass, land.X, land.Z+grassR-0.1)
	grassFar := p.put(grass, land.X, land.Z+grassR+0.1)
	tilapiaOnTop := p.put(tilapia, land.X+0.05, land.Z)
	approaching := p.put(carp, land.X+0.5, land.Z)
	p.lock(approaching, 1)
	inspecting := p.put(grass, land.X-0.5, land.Z)
	p.lock(inspecting, 1)
	inspecting.state, inspecting.inspectLeft = Inspecting, 99
	feeding := p.put(carp, land.X, land.Z+0.3)
	p.lock(feeding, 1)
	feeding.state = Feeding
	p.baitOf(1).feeding = feeding
	mine := []*fish{roamNear, roamEdge, grassNear, grassFar, tilapiaOnTop, approaching, inspecting, feeding}

	signs := p.AddBait(2, land.X, land.Z)

	want := map[*fish]bool{roamNear: false, roamEdge: true, grassNear: false, grassFar: true, tilapiaOnTop: true, approaching: true, inspecting: true, feeding: true}
	for i, f := range mine {
		if p.alive(f) != want[f] {
			t.Errorf("fish %d (species %d, state %d): alive = %v, want %v", i, f.sp, f.state, p.alive(f), want[f])
		}
	}
	if approaching.bait != p.baitOf(1) || approaching.state != Approaching || inspecting.state != Inspecting || feeding.state != Feeding {
		t.Error("the splash changed a locked fish")
	}
	// G5: a swirl for each scared fish, strong, near where it was.
	if len(signs) != 2 {
		t.Fatalf("%d spook signs, want 2", len(signs))
	}
	for _, s := range signs {
		if s.Kind != SignSwirl || s.Intensity != cfg.tune.Signs.SpookIntensity {
			t.Errorf("spook sign %+v, want a swirl at spook intensity", s)
		}
		f := roamNear
		if s.FishID == grassNear.id {
			f = grassNear
		}
		if s.FishID != f.id || math.Hypot(s.X-f.x, s.Z-f.z) > cfg.tune.Signs.JitterM {
			t.Errorf("spook sign %+v is not at a scared fish", s)
		}
	}
}

// G5: at most maxSpookSignsPerEvent signs, for the fish nearest the float.
func TestSpookSignsAreCapped(t *testing.T) {
	a := shelf(t)
	p := emptyPond(t, 3)
	cfg := p.cfg
	var scared []*fish
	for i := 0; i < 6; i++ {
		scared = append(scared, p.put(carp, a.X+0.5+0.5*float64(5-i), a.Z)) // the last is nearest
	}
	// Keep them alive through AddBait's own sampling by adding them after.
	saved := p.fish
	p.fish = nil
	p.rng = seeded(31)
	p.baits = nil
	p.noSplash = true
	p.AddBait(1, a.X, a.Z)
	p.noSplash = false
	p.fish = saved
	p.settle()
	signs := p.AddBait(2, a.X, a.Z+0.01)
	_ = signs
	// The second landing scared all six; only the cap's worth of signs.
	for _, f := range scared {
		if p.alive(f) {
			t.Fatal("a roaming carp half a metre from the splash survived")
		}
	}
	fromScared := 0
	nearest := map[uint64]bool{scared[5].id: true, scared[4].id: true}
	for _, s := range signs {
		for _, f := range scared {
			if s.FishID == f.id {
				fromScared++
				if !nearest[f.id] {
					t.Errorf("a spook sign came from a fish that was not among the nearest")
				}
			}
		}
	}
	if fromScared != cfg.tune.Signs.MaxSpookSignsPerEvent {
		t.Fatalf("%d spook signs for six scared fish, want %d", fromScared, cfg.tune.Signs.MaxSpookSignsPerEvent)
	}
}

// S2 with the ruling: the end of a bite scares roaming fish and fish locked
// to that bait within the species' strike radius, and nothing that is busy
// with another player's bait.
func TestEndOfBiteScare(t *testing.T) {
	a := shelf(t)
	other := Point{a.X + 3, a.Z}
	p := emptyPond(t, 4, a, other)
	cfg := p.cfg
	carpR := cfg.species[carp].AI.StrikeRadiusM
	if cfg.species[tilapia].AI.StrikeRadiusM != 0 || carpR <= 3 {
		t.Fatalf("test assumes strike radius 0 for tilapia and > 3 m for carp")
	}
	roamNear := p.put(carp, a.X-carpR+0.2, a.Z)
	roamFar := p.put(carp, a.X-carpR-0.2, a.Z)
	tilapiaNear := p.put(tilapia, a.X+0.2, a.Z)
	mineApproaching := p.put(carp, a.X, a.Z+2)
	p.lock(mineApproaching, 1)
	mineFarApproaching := p.put(carp, a.X-carpR-0.5, a.Z+1)
	p.lock(mineFarApproaching, 1)
	myFeeding := p.put(carp, a.X, a.Z-0.3)
	p.lock(myFeeding, 1)
	myFeeding.state = Feeding
	p.baitOf(1).feeding = myFeeding
	theirApproaching := p.put(carp, a.X+1, a.Z)
	p.lock(theirApproaching, 2)
	theirInspecting := p.put(grass, a.X+2.5, a.Z)
	p.lock(theirInspecting, 2)
	theirInspecting.state, theirInspecting.inspectLeft = Inspecting, 99
	theirFeeding := p.put(carp, a.X+3, a.Z+0.3)
	p.lock(theirFeeding, 2)
	theirFeeding.state = Feeding
	p.baitOf(2).feeding = theirFeeding

	signs := p.EndBite(1)

	cases := []struct {
		name string
		f    *fish
		want bool
	}{
		{"roaming carp inside the radius", roamNear, false},
		{"roaming carp outside the radius", roamFar, true},
		{"tilapia (radius 0)", tilapiaNear, true},
		{"carp approaching the bait whose bite ended", mineApproaching, false},
		{"carp approaching that bait from outside the radius", mineFarApproaching, true},
		{"the fish that was feeding on it", myFeeding, false},
		{"carp approaching the OTHER bait", theirApproaching, true},
		{"grass carp inspecting the OTHER bait", theirInspecting, true},
		{"fish feeding on the OTHER bait", theirFeeding, true},
	}
	for _, c := range cases {
		if p.alive(c.f) != c.want {
			t.Errorf("%s: alive = %v, want %v", c.name, p.alive(c.f), c.want)
		}
	}
	if theirApproaching.bait != p.baitOf(2) || theirApproaching.state != Approaching || theirInspecting.state != Inspecting ||
		theirFeeding.state != Feeding || p.baitOf(2).feeding != theirFeeding {
		t.Error("the end of a bite changed a fish busy with another player's bait")
	}
	// B7: what was locked to the gone bait and survived roams again.
	if mineFarApproaching.state != Roaming || mineFarApproaching.bait != nil {
		t.Error("a fish locked to a bait that left the water is not roaming")
	}
	if p.HasBait(1) || !p.HasBait(2) {
		t.Error("EndBite must remove exactly the owner's bait")
	}
	if len(signs) != cfg.tune.Signs.MaxSpookSignsPerEvent {
		t.Errorf("%d spook signs, want %d", len(signs), cfg.tune.Signs.MaxSpookSignsPerEvent)
	}
	for _, s := range signs {
		if s.FishID == myFeeding.id || s.Kind != SignSwirl || s.Intensity != cfg.tune.Signs.SpookIntensity {
			t.Errorf("bad spook sign %+v", s)
		}
	}
}

// T20 (S3): a plain retrieve scares nothing and gives no sign.
func TestPlainRetrieveHasNoEffectOnOthers(t *testing.T) {
	a := shelf(t)
	other := Point{a.X + 3, a.Z}
	p := emptyPond(t, 5, a, other)
	roaming := p.put(carp, a.X+0.5, a.Z)
	grassRoaming := p.put(grass, a.X-1, a.Z)
	theirs := p.put(carp, a.X+1, a.Z)
	p.lock(theirs, 2)
	mine := p.put(carp, a.X, a.Z+2)
	p.lock(mine, 1)
	before := len(p.signs)
	p.signs = p.signs[:0]

	p.RemoveBait(1)

	if len(p.signs) != 0 || before < 0 {
		t.Fatalf("a plain retrieve produced %d signs", len(p.signs))
	}
	for _, f := range []*fish{roaming, grassRoaming, theirs, mine} {
		if !p.alive(f) {
			t.Fatal("a plain retrieve removed a fish that is in another bait's disc")
		}
	}
	if theirs.state != Approaching || theirs.bait != p.baitOf(2) {
		t.Error("a plain retrieve disturbed a fish locked to another bait")
	}
	if mine.state != Roaming || mine.bait != nil {
		t.Error("B7: a fish locked to the retrieved bait must roam again")
	}
	// Its heading is the way it was going: toward where the bait was.
	if want := math.Atan2(a.Z-mine.z, a.X-mine.x); mine.heading != want {
		t.Errorf("heading %v after B7, want %v", mine.heading, want)
	}
	// Removing a bait that is not there, or twice, does nothing.
	p.RemoveBait(1)
	p.RemoveBait(77)
	if len(p.EndBite(77)) != 0 || p.BaitCount() != 1 {
		t.Error("removing a missing bait had an effect")
	}
}

// T23 (P5): when the last bait of an area leaves, its fish are gone within
// one AI step; fish inside another bait's disc stay.
func TestFishVanishWithTheLastBait(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	far := pointAt(cfg, 300, 12) // another part of the lake
	p := newPond(cfg, seeded(6))
	p.AddBait(1, a.X, a.Z)
	p.AddBait(2, far.X, far.Z)
	for i := 0; i < 60; i++ {
		p.stay(nil)
	}
	nearA, nearB := fishInDisc(p, a), fishInDisc(p, far)
	if nearA == 0 || nearB == 0 {
		t.Fatalf("test needs fish around both baits, has %d and %d", nearA, nearB)
	}
	p.RemoveBait(1)
	p.stay(nil)
	if got := fishInDisc(p, a); got != 0 {
		t.Fatalf("%d fish remain where the bait was, one step after it left", got)
	}
	if got := fishInDisc(p, far); got == 0 {
		t.Fatal("the fish of the other bait vanished too")
	}
	p.RemoveBait(2)
	p.stay(nil)
	if p.FishCount() != 0 || p.BaitCount() != 0 {
		t.Fatalf("%d fish and %d baits left in an empty lake", p.FishCount(), p.BaitCount())
	}
	// And an empty pond stays empty: no bait, no fish.
	for i := 0; i < 200; i++ {
		p.stay([]Point{a})
	}
	if p.FishCount() != 0 {
		t.Fatal("fish appeared without any bait in the water")
	}
}

// B5/B6: one feeding fish per bait; RejectBite lets it go.
func TestOneFeedingFishPerBait(t *testing.T) {
	a := shelf(t)
	p := emptyPond(t, 7, a)
	p.cfg = fixtureTake(t, 1) // every decision is a take
	first := p.put(carp, a.X+0.6, a.Z)
	second := p.put(carp, a.X-0.6, a.Z)
	for _, f := range []*fish{first, second} {
		p.lock(f, 1)
		f.state, f.inspectLeft = Inspecting, 0.1
	}
	bites, _ := p.stay(nil)
	if len(bites) != 1 || bites[0].Owner != 1 || bites[0].FishID != first.id || bites[0].SpeciesID != "common_carp" || bites[0].WeightKg != first.weight {
		t.Fatalf("bites = %+v, want exactly the first fish with its own weight", bites)
	}
	if first.state != Feeding || second.state != Roaming || second.bait != nil {
		t.Fatalf("states %d and %d, want feeding and roaming", first.state, second.state)
	}
	// The refused fish heads straight away from the bait.
	if want := math.Atan2(second.z-a.Z, second.x-a.X); math.Abs(second.heading-want) > 1e-9 && second.state == Roaming {
		// it may have moved one step; the heading was set before
		t.Logf("heading %v, want about %v", second.heading, want)
	}
	// The angler could not take it: the fish is let go and the bait is free.
	p.RejectBite(1)
	if first.state != Roaming || first.bait != nil || p.baitOf(1).feeding != nil || !p.alive(first) {
		t.Fatal("RejectBite did not release the fish")
	}
	p.RejectBite(1) // nothing to reject: no effect
	p.RejectBite(9)
}

// A fish that refuses heads straight away from the bait (B6).
func TestRefusalHeadsAway(t *testing.T) {
	a := shelf(t)
	p := emptyPond(t, 8, a)
	p.cfg = fixtureTake(t, 0) // every decision is a refusal
	// West of the bait, and north of it: away is pi, and pi/2.
	for _, c := range []struct{ dx, dz, want float64 }{{-0.6, 0, math.Pi}, {0, 0.6, math.Pi / 2}} {
		f := p.put(grass, a.X+c.dx, a.Z+c.dz)
		p.lock(f, 1)
		f.state, f.inspectLeft = Inspecting, 0.1
		p.fish = []*fish{f}
		bites, _ := p.stay(nil)
		if len(bites) != 0 || f.state != Roaming || f.bait != nil || math.Abs(f.heading-c.want) > 1e-9 {
			t.Fatalf("after a refusal at (%v, %v) from the bait: bites %v, state %d, heading %v (want roaming, heading %v, straight away)", c.dx, c.dz, bites, f.state, f.heading, c.want)
		}
	}
}

// fixtureTake returns the real config with every species' take chance set
// so that the decision is certain: 1 always takes, 0 never (a roll is never
// below 0). The bait's attraction no longer enters B4 (it filters in B1'),
// so the take chance itself is set.
func fixtureTake(t *testing.T, chance float64) *Config {
	t.Helper()
	data := loadData(t)
	for _, sp := range data.Species {
		sp.AI.StillBait = nil
		sp.AI.TakeChance = chance
	}
	cfg, err := NewConfig(data, lakeID)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// B4: the still-bait factor of the grass carp follows the bait's age.
func TestStillBaitFactor(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	ai := cfg.species[grass].AI
	if ai.StillBait == nil {
		t.Fatal("grass carp has no stillBait")
	}
	for _, age := range []float64{12, 30, 60, 200} {
		const trials = 20000
		p := newPond(cfg, seeded(uint64(900+age)))
		p.AddBait(1, a.X, a.Z)
		took := 0
		p.onDecision = func(_ int, _ float64, t bool) {
			if t {
				took++
			}
		}
		for i := 0; i < trials; i++ {
			p.fish = nil
			b := p.baitOf(1)
			b.age, b.feeding = age-cfg.dt, nil
			f := p.put(grass, a.X+0.6, a.Z)
			p.lock(f, 1)
			f.state, f.inspectLeft = Inspecting, 0.1
			p.stay(nil)
		}
		still := ai.StillBait.MinFactor + (1-ai.StillBait.MinFactor)*math.Min(1, age/ai.StillBait.FullAfterS)
		want := ai.TakeChance * still // B4 has no attraction since B1'
		if got := float64(took) / trials; math.Abs(got-want) > 0.015 {
			t.Errorf("bait %v s old: %.3f of grass carp take it, want %.3f", age, got, want)
		}
	}
}

// P2: a full disc refuses new fish, and counts it.
func TestCapPerBait(t *testing.T) {
	a := Point{0, 24} // the bay: the densest place
	p := emptyPond(t, 11, a)
	max := p.cfg.tune.MaxFishPerBait
	for i := 0; i < max; i++ {
		p.put(tilapia, a.X+float64(i%7)-3, a.Z+float64(i/7)-3)
	}
	p.noNotice = true
	for i := 0; i < 200; i++ {
		p.stay(nil)
		if n := fishInDisc(p, a); n > max {
			t.Fatalf("step %d: %d fish in the disc, cap %d", i, n, max)
		}
	}
	if p.Counters.CapHits == 0 {
		t.Fatal("a full disc for 100 s never refused a fish; the cap counter does not work")
	}
	// P1 respects it too.
	q := emptyPond(t, 12)
	q.baits = nil
	for i := 0; i < max; i++ {
		q.put(tilapia, a.X+float64(i%7)-3, a.Z+float64(i/7)-3)
	}
	q.noSplash = true
	q.AddBait(1, a.X, a.Z)
	if n := fishInDisc(q, a); n != max || q.Counters.CapHits == 0 {
		t.Fatalf("landing on a full disc: %d fish (cap %d), cap hits %d", n, max, q.Counters.CapHits)
	}
}

// One bait per owner.
func TestOneBaitPerOwner(t *testing.T) {
	a := shelf(t)
	p := newPond(realConfig(t), seeded(13))
	p.AddBait(1, a.X, a.Z)
	p.AddBait(1, a.X+20, a.Z)
	if p.BaitCount() != 1 || p.baitOf(1).x != a.X+20 {
		t.Fatalf("%d baits for one owner", p.BaitCount())
	}
}

// T25 (G3-G5): every sign inside a bait's disc comes from a real fish of
// the species that makes that kind of sign, within the jitter of where it
// was. Ambient signs (G2) never fall inside a disc.
func TestNearBaitSignsComeFromRealFish(t *testing.T) {
	cfg := realConfig(t)
	viewers := []Point{{0, 6}, {40, 20}, {-40, 20}, {0, 110}, {60, 60}, {-60, 60}}
	checked, perKind := 0, map[SignKind]int{}
	for run := uint64(0); run < 30; run++ {
		rng := seeded(1000 + run)
		p := newPond(cfg, rng)
		spots := []Point{atBay(cfg, rng), placeShelfNear(cfg, rng), placeReed(cfg, rng)}
		for i, s := range spots {
			p.AddBait(uint32(i+1), s.X, s.Z)
		}
		for step := 0; step < 600; step++ {
			// Where every fish is before the step: a sign is placed at the
			// fish's position at the moment it is made, which is either
			// before or after its move of this step.
			type where struct {
				sp   int
				x, z float64
			}
			before := map[uint64]where{}
			for _, f := range p.fish {
				before[f.id] = where{f.sp, f.x, f.z}
			}
			bites, signs := p.stay(viewers)
			after := map[uint64]where{}
			for _, f := range p.fish {
				after[f.id] = where{f.sp, f.x, f.z}
			}
			for _, s := range signs {
				inDisc := false
				for _, b := range p.baits {
					if math.Hypot(s.X-b.x, s.Z-b.z) < cfg.radius-cfg.tune.Signs.JitterM {
						inDisc = true
					}
				}
				if s.FishID == 0 {
					for _, b := range p.baits {
						if p.inDisc(b, s.X, s.Z) {
							t.Fatalf("an ambient sign fell inside a bait's disc")
						}
					}
					continue
				}
				if !inDisc {
					continue
				}
				checked++
				perKind[s.Kind]++
				w, known := before[s.FishID]
				w2, known2 := after[s.FishID]
				if !known && !known2 {
					t.Fatalf("run %d step %d: sign %+v names a fish that does not exist", run, step, s)
				}
				if !known {
					w = w2
				}
				if s.Kind != cfg.kinds[w.sp] || s.Species != w.sp {
					t.Fatalf("run %d: a %d sign from a fish of species %d", run, s.Kind, w.sp)
				}
				near := math.Hypot(s.X-w.x, s.Z-w.z) <= cfg.tune.Signs.JitterM+1e-9
				if known2 && math.Hypot(s.X-w2.x, s.Z-w2.z) <= cfg.tune.Signs.JitterM+1e-9 {
					near = true
				}
				if !near {
					t.Fatalf("run %d step %d: sign %+v is farther than the jitter from its fish (%v / %v)", run, step, s, w, w2)
				}
				if s.Intensity != cfg.tune.Signs.NormalIntensity {
					t.Fatalf("a normal sign with intensity %v", s.Intensity)
				}
			}
			for _, b := range bites {
				p.EndBite(b.Owner)
				s := spots[b.Owner-1]
				p.AddBait(b.Owner, s.X, s.Z)
			}
		}
	}
	if checked < 300 || perKind[SignDimples] == 0 || perKind[SignBubbles] == 0 || perKind[SignSwirl] == 0 {
		t.Fatalf("only %d near-bait signs checked (%v); the test saw too little", checked, perKind)
	}
}

// G4: what a fish shows on its way to the bait.
func TestApproachSigns(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	// Trail (carp): signs at intervals within everyS, none once inspecting.
	every := cfg.species[carp].AI.Signs.Approach.EveryS
	for trial := uint64(0); trial < 20; trial++ {
		p := emptyPond(t, 40+trial, a)
		f := p.put(carp, a.X+6.5, a.Z)
		p.lock(f, 1)
		f.trailWait = p.uniform(every[0], every[1])
		var times []float64
		for step := 1; f.state == Approaching; step++ {
			p.fish = []*fish{f}
			_, signs := p.stay(nil)
			for _, s := range signs {
				if s.FishID == f.id && s.Kind == SignBubbles {
					times = append(times, float64(step)*cfg.dt)
				}
			}
		}
		if len(times) < 2 {
			t.Fatalf("trial %d: %d bubble signs over a 6 m approach", trial, len(times))
		}
		for i := 1; i < len(times); i++ {
			gap := times[i] - times[i-1]
			if gap < every[0]-1e-9 || gap > every[1]+cfg.dt+1e-9 {
				t.Fatalf("trial %d: %v s between two bubble signs, want %v (+ one step)", trial, gap, every)
			}
		}
		for i := 0; i < 40 && f.state == Inspecting; i++ {
			p.fish = []*fish{f}
			if _, signs := p.stay(nil); len(signs) != 0 {
				t.Fatalf("trial %d: a sign from an inspecting fish", trial)
			}
		}
	}
	// Once (grass carp): at most one sign, on the first step within the
	// drawn distance; none when the roll said no.
	for trial := uint64(0); trial < 40; trial++ {
		p := emptyPond(t, 70+trial, a)
		f := p.put(grass, a.X+8, a.Z)
		p.lock(f, 1)
		f.onceEmit, f.onceDist = trial%2 == 0, 4
		count := 0
		for f.state == Approaching {
			p.fish = []*fish{f}
			_, signs := p.stay(nil)
			for _, s := range signs {
				if s.FishID == f.id {
					count++
					if d := math.Hypot(f.x-a.X, f.z-a.Z); d > 4+1e-9 || d < 4-cfg.species[grass].AI.ApproachSpeedMs*cfg.dt-1e-9 {
						t.Fatalf("trial %d: the swirl came at %.2f m, want the first step within 4 m", trial, d)
					}
				}
			}
		}
		if want := map[bool]int{true: 1, false: 0}[trial%2 == 0]; count != want {
			t.Fatalf("trial %d: %d approach signs, want %d", trial, count, want)
		}
	}
}

// B3: the approach is a straight line at approachSpeedMs and ends at
// inspectDistM from the bait.
func TestApproachPath(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	p := emptyPond(t, 14, a)
	f := p.put(carp, a.X+3, a.Z+4) // 5 m away
	p.lock(f, 1)
	speed := cfg.species[carp].AI.ApproachSpeedMs
	prev := 5.0
	steps := 0
	for f.state == Approaching {
		p.fish = []*fish{f}
		p.stay(nil)
		steps++
		d := math.Hypot(f.x-a.X, f.z-a.Z)
		if f.state == Approaching && math.Abs((prev-d)-speed*cfg.dt) > 1e-9 {
			t.Fatalf("step %d: moved %v m, want %v", steps, prev-d, speed*cfg.dt)
		}
		// Still on the line from its start to the bait (direction 3:4).
		if math.Abs((f.x-a.X)*4-(f.z-a.Z)*3) > 1e-9 {
			t.Fatalf("step %d: off the straight line", steps)
		}
		prev = d
	}
	if math.Abs(prev-cfg.tune.InspectDistM) > 1e-9 || f.state != Inspecting {
		t.Fatalf("stopped %v m from the bait in state %d, want %v m, inspecting", prev, f.state, cfg.tune.InspectDistM)
	}
	if want := int(math.Ceil((5 - cfg.tune.InspectDistM) / (speed * cfg.dt))); steps != want {
		t.Fatalf("the approach took %d steps, want %d", steps, want)
	}
	d := cfg.species[carp].AI.InspectDurationS
	if f.inspectLeft < d[0] || f.inspectLeft >= d[1] {
		t.Fatalf("inspection of %v s, want within %v", f.inspectLeft, d)
	}
}

// T26: the same stream and calls give the same bites and signs, bit for bit.
func TestPondIsDeterministic(t *testing.T) {
	cfg := realConfig(t)
	play := func(seed uint64) ([]Bite, []Sign, Counters) {
		rng := seeded(seed)
		p := newPond(cfg, rng)
		script := seeded(seed + 7777)
		spots := []Point{atBay(cfg, script), placeShelfNear(cfg, script), placeReed(cfg, script), placeMargin(cfg, script)}
		viewers := []Point{{0, 6}, {-40, 30}}
		var allBites []Bite
		var allSigns []Sign
		for step := 0; step < 4000; step++ {
			owner := uint32(1 + int(script.Float64()*float64(len(spots))))
			switch roll := script.Float64(); {
			case roll < 0.01:
				allSigns = append(allSigns, p.AddBait(owner, spots[owner-1].X, spots[owner-1].Z)...)
			case roll < 0.013:
				p.RemoveBait(owner)
			case roll < 0.016:
				allSigns = append(allSigns, p.EndBite(owner)...)
			}
			bites, signs := p.stay(viewers)
			allBites = append(allBites, bites...)
			allSigns = append(allSigns, signs...)
			for _, b := range bites {
				if script.Float64() < 0.5 {
					allSigns = append(allSigns, p.EndBite(b.Owner)...)
				} else {
					p.RejectBite(b.Owner)
				}
			}
		}
		return allBites, allSigns, p.Counters
	}
	b1, s1, c1 := play(5)
	b2, s2, c2 := play(5)
	if !reflect.DeepEqual(b1, b2) || !reflect.DeepEqual(s1, s2) || c1 != c2 {
		t.Fatal("the same seed and calls gave a different game")
	}
	if len(b1) < 20 || len(s1) < 100 {
		t.Fatalf("the scripted game was too quiet to prove anything: %d bites, %d signs", len(b1), len(s1))
	}
	if b3, s3, _ := play(6); reflect.DeepEqual(b1, b3) && reflect.DeepEqual(s1, s3) {
		t.Fatal("a different seed gave the same game")
	}
	for _, s := range s1 {
		if math.IsNaN(s.X) || math.IsInf(s.X, 0) || math.IsNaN(s.Z) || math.IsInf(s.Z, 0) || s.Intensity <= 0 || s.Intensity > 1 || s.Kind < SignDimples || s.Kind > SignSwirl {
			t.Fatalf("bad sign %+v", s)
		}
	}
	for _, b := range b1 {
		if math.IsNaN(b.WeightKg) || b.WeightKg <= 0 || b.SpeciesID == "" || b.FishID == 0 {
			t.Fatalf("bad bite %+v", b)
		}
	}
}

// Weights are drawn when a fish is created, uniformly in the species range.
func TestWeightsComeFromTheSpeciesRange(t *testing.T) {
	cfg := realConfig(t)
	rng := seeded(15)
	sums, counts := [3]float64{}, [3]int{}
	for i := 0; i < 400; i++ {
		p := newPond(cfg, rng)
		at := []place{atBay, placeShelfNear, placeReed}[i%3](cfg, rng)
		p.AddBait(1, at.X, at.Z)
		for _, f := range p.fish {
			r := cfg.species[f.sp].WeightKg
			if f.weight < r[0] || f.weight >= r[1] {
				t.Fatalf("a %s of %v kg, range %v", cfg.species[f.sp].ID, f.weight, r)
			}
			sums[f.sp] += f.weight
			counts[f.sp]++
		}
	}
	for sp, species := range cfg.species {
		mid := (species.WeightKg[0] + species.WeightKg[1]) / 2
		if counts[sp] < 200 || math.Abs(sums[sp]/float64(counts[sp])-mid) > 0.05*(species.WeightKg[1]-species.WeightKg[0]) {
			t.Errorf("%s: mean weight %.3f over %d fish, want about %.3f", species.ID, sums[sp]/float64(counts[sp]), counts[sp], mid)
		}
	}
}

// The per-step bound on signs holds and what is cut is counted.
func TestSignsPerStepAreBounded(t *testing.T) {
	a := Point{0, 24}
	p := emptyPond(t, 16, a)
	p.noNotice = true
	// Every roaming fish gives a sign every step.
	data := loadData(t)
	for _, sp := range data.Species {
		sp.AI.Signs.AmbientPerFishPerMin = 2
	}
	cfg, err := NewConfig(data, lakeID)
	if err != nil {
		t.Fatal(err)
	}
	cfg.dt = 60 // dt/60 x 2 per minute = certain
	p.cfg = cfg
	for i := 0; i < 200; i++ {
		p.put(tilapia, a.X+float64(i%10)-5, a.Z+float64(i/10)-5)
	}
	_, signs := p.stay(nil)
	if len(signs) != maxSignsPerStep || p.Counters.SignsCut == 0 {
		t.Fatalf("%d signs in one step (bound %d), %d counted as cut", len(signs), maxSignsPerStep, p.Counters.SignsCut)
	}
}

func TestNewConfigRejectsIncompleteData(t *testing.T) {
	data := loadData(t)
	if _, err := NewConfig(nil, lakeID); err == nil {
		t.Error("nil data accepted")
	}
	if _, err := NewConfig(data, "nowhere"); err == nil {
		t.Error("unknown zone accepted")
	}
	zone := *data.Zones[lakeID]
	zone.Habitats = nil
	data.Zones["bare"] = &zone
	if _, err := NewConfig(data, "bare"); err == nil {
		t.Error("a zone without habitats accepted")
	}
	cfg, err := NewConfig(data, lakeID)
	if err != nil || cfg.StepHz() != data.Fishing.FishAI.StepHz || cfg.ViewM() != data.Fishing.FishAI.Signs.ViewM {
		t.Fatalf("config: %v", err)
	}
}

// unionIntegral is discIntegral for the union of the discs around several
// points: the number of fish the densities put in the water the baits keep
// alive together.
func unionIntegral(cfg *Config, centres ...Point) float64 {
	const cell = 0.5
	lo, hi := Point{math.Inf(1), math.Inf(1)}, Point{math.Inf(-1), math.Inf(-1)}
	for _, c := range centres {
		lo = Point{math.Min(lo.X, c.X-cfg.radius), math.Min(lo.Z, c.Z-cfg.radius)}
		hi = Point{math.Max(hi.X, c.X+cfg.radius), math.Max(hi.Z, c.Z+cfg.radius)}
	}
	total := 0.0
	for x := lo.X + cell/2; x < hi.X; x += cell {
		for z := lo.Z + cell/2; z < hi.Z; z += cell {
			in := false
			for _, c := range centres {
				in = in || math.Hypot(x-c.X, z-c.Z) < cfg.radius
			}
			if !in {
				continue
			}
			for sp := range cfg.species {
				total += cfg.density(sp, x, z) / 100 * cell * cell
			}
		}
	}
	return total
}

// restingPopulation is the mean number of fish over minutes 1 to 10 around
// baits that just sit there, with noticing and the landing splash off, over
// several ponds.
func restingPopulation(cfg *Config, seed uint64, ponds int, baits ...Point) float64 {
	rng := seeded(seed)
	sum, samples := 0.0, 0
	for i := 0; i < ponds; i++ {
		p := newPond(cfg, rng)
		p.noNotice, p.noSplash = true, true
		for owner, b := range baits {
			p.AddBait(uint32(owner+1), b.X, b.Z)
		}
		for step := 1; step <= 600*cfg.tune.StepHz; step++ {
			p.stay(nil)
			if step >= 60*cfg.tune.StepHz {
				sum += float64(p.FishCount())
				samples++
			}
		}
	}
	return sum / float64(samples)
}

// P3 with more than one bait: the water two discs share takes inflow once.
// (P1 is not what this tests: the count starts a minute after landing, when
// the fish of the landing have been replaced by the inflow.)
//
//   - Floats on the very same spot keep the same water alive as one float,
//     so they must hold as many fish as one float does: compared with the
//     single float itself, within 6 %.
//   - Floats some metres apart hold what the densities put in the union of
//     their discs, within 12 %. That bound is wide because a single disc on
//     the shelf already holds some 5-9 % less than its integral (T13b).
func TestOverlappingDiscsHoldTheDensity(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	single := restingPopulation(cfg, 900, 400, a)
	t.Logf("%-26s %.2f fish on average, the densities give %.2f (%+.1f %%)", "one float", single, unionIntegral(cfg, a), 100*(single/unionIntegral(cfg, a)-1))
	for i, n := range []int{2, 3} {
		baits := make([]Point, n)
		for k := range baits {
			baits[k] = a
		}
		got := restingPopulation(cfg, uint64(901+i), 400, baits...)
		t.Logf("%d floats on one spot        %.2f fish on average, one float holds %.2f (%+.1f %%)", n, got, single, 100*(got/single-1))
		if math.Abs(got/single-1) > 0.06 {
			t.Errorf("%d floats on one spot hold %.2f fish on average over minutes 1-10, one float holds %.2f; want within 6 %%", n, got, single)
		}
	}
	for i, apart := range []float64{3, 10} {
		baits := []Point{a, {a.X + apart, a.Z}}
		want := unionIntegral(cfg, baits...)
		got := restingPopulation(cfg, uint64(905+i), 200, baits...)
		t.Logf("two floats %2.0f m apart       %.2f fish on average, the densities give %.2f (%+.1f %%)", apart, got, want, 100*(got/want-1))
		if math.Abs(got/want-1) > 0.12 {
			t.Errorf("two floats %v m apart: %.2f fish on average over minutes 1-10, want %.2f +-12 %%", apart, got, want)
		}
	}
}

// Floats on one spot share the fish: neither is starved because it landed
// second. Which of them gets the first bite is close to even.
func TestFloatsOnOneSpotBothGetBites(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	rng := seeded(910)
	first := [3]int{}
	const ponds = 300
	for i := 0; i < ponds; i++ {
		p := newPond(cfg, rng)
		p.AddBait(1, a.X, a.Z)
		p.AddBait(2, a.X, a.Z)
		for step := 0; step < 600*cfg.tune.StepHz; step++ {
			if bites, _ := p.stay(nil); len(bites) > 0 {
				first[bites[0].Owner]++
				break
			}
		}
	}
	total := first[1] + first[2]
	if total < ponds*9/10 {
		t.Fatalf("only %d of %d ponds had a bite within 10 minutes", total, ponds)
	}
	for owner := 1; owner <= 2; owner++ {
		if share := float64(first[owner]) / float64(total); share < 0.35 || share > 0.65 {
			t.Errorf("the float that landed %s got the first bite in %.0f %% of %d ponds, want about half", []string{"", "first", "second"}[owner], 100*share, total)
		}
	}
}

// B1 among baits at the same distance: every one of them is some fish's
// choice, and a fish's choice does not change while nothing else does.
func TestTiedBaitsAreChosenByFishID(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	p := newPond(cfg, always(0)) // every roll succeeds: a fish notices at once
	p.noSplash = true
	for owner := uint32(1); owner <= 3; owner++ {
		p.AddBait(owner, a.X, a.Z)
	}
	p.fish = nil
	p.settle()
	chosen := map[uint32]int{}
	for i := 0; i < 30; i++ {
		f := p.put(carp, a.X+3, a.Z)
		p.roam(f, &cfg.species[carp].AI)
		if f.state != Approaching || f.bait == nil {
			t.Fatalf("fish %d did not lock onto a bait 3 m away", f.id)
		}
		chosen[f.bait.owner]++
	}
	if chosen[1] != 10 || chosen[2] != 10 || chosen[3] != 10 {
		t.Fatalf("30 fish with consecutive ids chose the three tied baits %v, want 10 each", chosen)
	}
	// A bait that is strictly nearer still wins, wherever it is in the list.
	p.AddBait(4, a.X+2, a.Z)
	p.fish = nil
	p.settle()
	for i := 0; i < 6; i++ {
		f := p.put(carp, a.X+3, a.Z)
		p.roam(f, &cfg.species[carp].AI)
		if f.bait == nil || f.bait.owner != 4 {
			t.Fatalf("fish %d ignored the nearest bait", f.id)
		}
	}
}

// always is a stream that returns one value for ever.
type always float64

func (a always) Float64() float64 { return float64(a) }

// G4 "once": the share of approaches that show a sign is the species'
// approach.chance. The fish notice the bait by themselves (B1), from farther
// away than any distance the sign can be drawn for.
func TestApproachOnceChance(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	for _, sp := range []int{tilapia, grass} {
		ai := &cfg.species[sp].AI
		ap := ai.Signs.Approach
		if ap.Mode != "once" || ap.Chance <= 0.1 || ap.Chance >= 0.9 {
			t.Fatalf("%s: the test needs a once sign with a chance well inside (0, 1), got %+v", cfg.species[sp].ID, ap)
		}
		start := (ap.DistM[1] + ai.NoticeRadiusM) / 2
		p := newPond(cfg, seeded(uint64(920+sp)))
		p.AddBait(1, a.X, a.Z)
		p.settle()
		approaches, shown := 0, 0
		for approaches < 1500 {
			f := p.put(sp, a.X+start, a.Z)
			signs := 0
			for step := 0; step < 2000 && f.state != Inspecting; step++ {
				p.fish = []*fish{f}
				wasApproaching := f.state == Approaching
				_, out := p.stay(nil)
				if !p.alive(f) {
					break
				}
				for _, s := range out {
					// A sign of a fish that was still roaming is its own
					// ambient sign (G3), not the approach sign.
					if s.FishID == f.id && wasApproaching {
						signs++
					}
				}
			}
			if f.state != Inspecting {
				continue // wandered off without noticing
			}
			if signs > 1 {
				t.Fatalf("%s: %d signs on one approach", cfg.species[sp].ID, signs)
			}
			approaches++
			shown += signs
		}
		share := float64(shown) / float64(approaches)
		t.Logf("%s: %.1f %% of %d approaches showed a sign (approach.chance %.2f)", cfg.species[sp].ID, 100*share, approaches, ap.Chance)
		if math.Abs(share-ap.Chance) > 0.05 {
			t.Errorf("%s: %.1f %% of %d approaches showed a sign, want approach.chance = %.0f %% +-5", cfg.species[sp].ID, 100*share, approaches, 100*ap.Chance)
		}
	}
}

// G4 "trail": a sign that falls due in the very step the fish arrives is
// not given; the trail ends where the inspection begins.
func TestTrailStopsOnArrival(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	p := emptyPond(t, 17, a)
	ai := &cfg.species[carp].AI
	// Half a step short of the stopping distance.
	f := p.put(carp, a.X+cfg.tune.InspectDistM+ai.ApproachSpeedMs*cfg.dt/2, a.Z)
	p.lock(f, 1)
	f.trailWait = 0
	p.fish = []*fish{f}
	_, signs := p.stay(nil)
	if f.state != Inspecting {
		t.Fatalf("test bug: the fish is in state %d, want inspecting", f.state)
	}
	for _, s := range signs {
		if s.FishID == f.id {
			t.Fatal("a bubble sign in the step the carp arrived at the bait")
		}
	}
}

// B3 for a fish that is exactly at the bait when it locks: it still ends
// inspectDistM away from it, not on it.
func TestApproachFromTheBaitItself(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	p := emptyPond(t, 18, a)
	f := p.put(carp, a.X, a.Z)
	p.lock(f, 1)
	p.fish = []*fish{f}
	p.stay(nil)
	if d := math.Hypot(f.x-a.X, f.z-a.Z); f.state != Inspecting || math.Abs(d-cfg.tune.InspectDistM) > 1e-9 {
		t.Fatalf("a fish that started on the bait is %v m from it in state %d, want %v m, inspecting", d, f.state, cfg.tune.InspectDistM)
	}
}

// The whole-pond bound: however the fish are spread, a pond never holds
// more than maxFishPerBait per bait, and a fish refused for it is counted.
func TestCapOnTheWholePond(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	p := emptyPond(t, 19, a)
	b := p.baitOf(1)
	// All of them outside the disc, so the per-bait cap (P2) has no say.
	for i := 0; i < cfg.tune.MaxFishPerBait; i++ {
		p.put(tilapia, a.X+cfg.radius+5+float64(i), a.Z)
	}
	p.create(b, tilapia, a.X, a.Z, 0)
	if p.FishCount() != cfg.tune.MaxFishPerBait || p.Counters.TotalCapHits != 1 || p.Counters.CapHits != 0 {
		t.Fatalf("%d fish, %d whole-pond refusals, %d per-bait refusals; want %d, 1, 0", p.FishCount(), p.Counters.TotalCapHits, p.Counters.CapHits, cfg.tune.MaxFishPerBait)
	}
}

// B1 and landingSettleS: a bait is left alone until it has been in the
// water for landingSettleS, and can be noticed from the step in which its
// age reaches exactly that.
func TestBaitIsNoticedOnceSettled(t *testing.T) {
	cfg := realConfig(t)
	a := shelf(t)
	p := newPond(cfg, always(0)) // every roll succeeds
	p.noSplash = true
	p.AddBait(1, a.X, a.Z)
	p.fish = nil
	b := p.baitOf(1)
	b.age = cfg.tune.LandingSettleS - 2*cfg.dt
	f := p.put(carp, a.X+3, a.Z)
	p.stay(nil)
	if b.age >= cfg.tune.LandingSettleS || f.state != Roaming {
		t.Fatalf("bait aged %v s (settles at %v): fish state %d, want still roaming", b.age, cfg.tune.LandingSettleS, f.state)
	}
	p.stay(nil)
	if b.age != cfg.tune.LandingSettleS || f.state != Approaching || f.bait != b {
		t.Fatalf("bait aged %v s (settles at %v): fish state %d, want approaching it", b.age, cfg.tune.LandingSettleS, f.state)
	}
}

// P4: a refused roaming step leaves the fish where it is and turns it
// around (heading + pi). With the heading kept between turns, this is what
// makes the walk keep each species at its data density (a lifted Metropolis
// chain); drawing a fresh heading instead, the rule until 2026-12-14, left
// the species owning a region some 10 % short near its border
// (docs/content/fish-ai/phase-3-fish-ai.md, P4).
func TestRefusedStepTurnsAround(t *testing.T) {
	cfg := *realConfig(t)
	cfg.tune.RoamTurnEveryS = math.Inf(1) // no random turn in this test
	lake := cfg.zone.World.Lake
	for _, deg := range []float64{0, 130, 209, 300} {
		at := pointAt(&cfg, deg, 0.01)
		out := math.Mod(math.Atan2(at.Z-lake.CenterZ, at.X-lake.CenterX)+2*math.Pi, 2*math.Pi)
		for sp := range cfg.species {
			p := newPond(&cfg, seeded(9))
			p.fish, p.noNotice = nil, true
			ai := &cfg.species[sp].AI
			step := ai.CruiseSpeedMs * cfg.dt
			if p.density(sp, at.X, at.Z) <= 0 || p.density(sp, at.X+step*math.Cos(out), at.Z+step*math.Sin(out)) != 0 {
				t.Fatalf("%v deg, %s: the set-up must have the fish in water and its next step on land", deg, cfg.species[sp].ID)
			}
			f := p.put(sp, at.X, at.Z)
			f.heading = out
			p.roam(f, ai)
			want := math.Mod(out+math.Pi, 2*math.Pi)
			if f.x != at.X || f.z != at.Z || math.Abs(f.heading-want) > 1e-12 {
				t.Errorf("%v deg, %s: after a refused step at (%v, %v) heading %v: at (%v, %v) heading %v (want unmoved, heading %v)", deg, cfg.species[sp].ID, at.X, at.Z, out, f.x, f.z, f.heading, want)
			}
		}
	}
}
