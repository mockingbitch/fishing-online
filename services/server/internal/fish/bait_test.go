package fish

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"math"
	"testing"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
)

// Rule B1' (docs/content/fish-ai/phase-3-fish-ai.md, TB6 of
// docs/content/equipment/species-baits.md section 6): a fish draws once per
// bait kind whether it eats it, only when the kind's appeal to its species
// is below 1, and then ignores every bait of a kind it refused.

// cornKind is the kind of corn on the bait-probe fixture (after the
// default bait).
const cornKind = 1

// baitProbeConfig is the lake on the bait-probe fixture.
func baitProbeConfig(tb testing.TB) *Config {
	tb.Helper()
	data, err := gamedata.Load(gamedatatest.FixtureDir(tb, gameDataDir, "bait-probe"))
	if err != nil {
		tb.Fatalf("load bait-probe: %v", err)
	}
	cfg, err := NewConfig(data, lakeID)
	if err != nil {
		tb.Fatal(err)
	}
	if k, ok := cfg.BaitKind("corn"); !ok || k != cornKind {
		tb.Fatalf("corn is kind %d (%v), want %d", k, ok, cornKind)
	}
	return cfg
}

// countingRand counts the numbers drawn from a stream.
type countingRand struct {
	r Rand
	n uint64
}

func (c *countingRand) Float64() float64 { c.n++; return c.r.Float64() }

// constRand always draws the same value.
type constRand float64

func (c constRand) Float64() float64 { return float64(c) }

func TestBaitKinds(t *testing.T) {
	real := realConfig(t)
	if k, ok := real.BaitKind(""); !ok || k != 0 {
		t.Fatalf("empty id: %d %v", k, ok)
	}
	if k, ok := real.BaitKind("basic_bait"); !ok || k != 0 {
		t.Fatalf("basic_bait: %d %v", k, ok)
	}
	if _, ok := real.BaitKind("corn"); ok {
		t.Fatal("the real lake offers corn")
	}
	if len(real.appeal) != 1 {
		t.Fatalf("the real lake has %d bait kinds, want 1", len(real.appeal))
	}
	for sp, a := range real.appeal[0] {
		if a != 1 {
			t.Fatalf("the default bait's appeal to %s is %v, want 1", real.species[sp].ID, a)
		}
	}
	probe := baitProbeConfig(t)
	if got := probe.appeal[cornKind]; got[tilapia] != 0.4 || got[carp] != 0.7 || got[grass] != 0.5 {
		t.Fatalf("corn appeal %v", got)
	}
	if probe.BaitID(cornKind) != "corn" || probe.BaitID(0) != "basic_bait" || probe.BaitID(-1) != "basic_bait" || probe.BaitID(9) != "basic_bait" {
		t.Fatal("BaitID")
	}
	// A kind the zone does not have lands as the default bait.
	p := newPond(probe, seeded(1))
	a := shelf(t)
	p.AddBaitKind(1, a.X, a.Z, 7)
	p.AddBaitKind(2, a.X+30, a.Z, -1)
	for _, owner := range []uint32{1, 2} {
		if k, ok := p.BaitKindOf(owner); !ok || k != 0 {
			t.Fatalf("owner %d: kind %d", owner, k)
		}
	}
	if _, ok := p.BaitKindOf(3); ok {
		t.Fatal("a bait for nobody")
	}
}

// A zone whose first bait is not 1 for every species is
// refused by NewConfig (the loader refuses it too).
func TestBaitConfigRefusesAFilteringDefault(t *testing.T) {
	data, err := gamedata.Load(gamedatatest.FixtureDir(t, gameDataDir, "bait-probe"))
	if err != nil {
		t.Fatal(err)
	}
	data.Zones[lakeID].Baits = []string{"corn", "basic_bait"}
	if _, err := NewConfig(data, lakeID); err == nil {
		t.Fatal("NewConfig accepted corn as the first bait")
	}
	data.Zones[lakeID].Baits = []string{"basic_bait", "worm"}
	if _, err := NewConfig(data, lakeID); err == nil {
		t.Fatal("NewConfig accepted an unknown bait")
	}
}

// eatsBait, the rule itself: no draw for the default bait or beyond the
// notice radius; one draw per kind, kept for every bait of the kind;
// separate flags per kind; no draw for a species whose appeal is 1.
func TestBaitDrawOncePerKind(t *testing.T) {
	cfg := baitProbeConfig(t)
	// A third kind, for the independence of the flags: leaf, appeal 0.5
	// to every species but grass carp (1).
	cfg.baitIDs = append(cfg.baitIDs, "leaf")
	cfg.appeal = append(cfg.appeal, []float64{0.5, 0.5, 1})
	const leaf = 2
	a := shelf(t)
	ai := &cfg.species[carp].AI
	near := ai.NoticeRadiusM / 2

	for _, c := range []struct {
		name string
		u    float64
		want bool
	}{{"draw below the appeal eats", 0.69, true}, {"draw at the appeal refuses", 0.7, false}} {
		t.Run(c.name, func(t *testing.T) {
			rng := &countingRand{r: constRand(c.u)}
			p := NewPond(cfg, rng, testPhase(cfg))
			p.baits = nil
			b0 := &bait{owner: 1, kind: 0, x: a.X, z: a.Z}
			b1 := &bait{owner: 2, kind: cornKind, x: a.X + 1, z: a.Z}
			b2 := &bait{owner: 3, kind: cornKind, x: a.X - 1, z: a.Z}
			b3 := &bait{owner: 4, kind: leaf, x: a.X, z: a.Z + 1}
			f := &fish{id: 1, sp: carp, x: a.X, z: a.Z}
			rng.n = 0

			if !p.eatsBait(f, b0, near, ai) || rng.n != 0 || f.eats != nil {
				t.Fatalf("default bait: drew %d, flags %v", rng.n, f.eats)
			}
			if !p.eatsBait(f, b1, ai.NoticeRadiusM+2*tieEps, ai) || rng.n != 0 || f.eats != nil {
				t.Fatalf("corn past the notice radius: drew %d, flags %v", rng.n, f.eats)
			}
			if got := p.eatsBait(f, b1, near, ai); got != c.want || rng.n != 1 {
				t.Fatalf("first corn: eats %v after %d draws, want %v after 1", got, rng.n, c.want)
			}
			// Every bait of the kind, and the same bait again: the answer
			// kept, nothing drawn.
			for _, b := range []*bait{b1, b2, b1} {
				if got := p.eatsBait(f, b, near, ai); got != c.want || rng.n != 1 {
					t.Fatalf("corn of owner %d: eats %v after %d draws", b.owner, got, rng.n)
				}
			}
			// A refusal of corn says nothing about leaf: its own draw.
			if got, want := p.eatsBait(f, b3, near, ai), c.u < 0.5; got != want || rng.n != 2 {
				t.Fatalf("leaf: eats %v after %d draws, want %v after 2", got, rng.n, want)
			}
			if rng.n != 2 || f.eats[cornKind] == eatsUnknown || f.eats[leaf] == eatsUnknown || f.eats[0] != eatsUnknown {
				t.Fatalf("after leaf: %d draws, flags %v", rng.n, f.eats)
			}
			// The default bait never draws, whatever the flags.
			if !p.eatsBait(f, b0, near, ai) || rng.n != 2 {
				t.Fatal("default bait after the draws")
			}
			// A grass carp: appeal of leaf 1, no draw; corn 0.5, a draw.
			g := &fish{id: 2, sp: grass, x: a.X, z: a.Z}
			if !p.eatsBait(g, b3, near, &cfg.species[grass].AI) || rng.n != 2 || g.eats != nil {
				t.Fatalf("grass carp, leaf at appeal 1: drew %d, flags %v", rng.n-2, g.eats)
			}
			p.eatsBait(g, b2, near, &cfg.species[grass].AI)
			if rng.n != 3 {
				t.Fatalf("grass carp, corn: %d draws in all", rng.n)
			}
			// The test knob switches the rule off: everything is eaten, no
			// draw.
			p.noBaitFilter = true
			h := &fish{id: 3, sp: tilapia, x: a.X, z: a.Z}
			if !p.eatsBait(h, b1, near, &cfg.species[tilapia].AI) || rng.n != 3 || h.eats != nil {
				t.Fatal("noBaitFilter")
			}
		})
	}
}

// B1 with B1': a fish that refused corn goes for the default bait although
// the corn is nearer; one that eats corn goes for the corn; one that
// refused corn with only corn around stays roaming.
func TestBaitRefusedFishPicksTheBaitItEats(t *testing.T) {
	cfg := *baitProbeConfig(t)
	cfg.noticeP = append([]float64(nil), cfg.noticeP...)
	for sp := range cfg.noticeP {
		cfg.noticeP[sp] = 1 // notice at once
	}
	a := shelf(t)
	for _, c := range []struct {
		name    string
		eats    int8
		withDef bool
		want    uint32 // owner of the bait the fish locks to, 0: none
	}{
		{"refused corn, default further", eatsNo, true, 2},
		{"eats corn", eatsYes, true, 1},
		{"refused corn, corn alone", eatsNo, false, 0},
		{"not drawn, eats", eatsUnknown, true, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := NewPond(&cfg, constRand(0.5), testPhase(&cfg)) // 0.5 < 0.7: a carp draws "eats"
			p.AddBaitKind(1, a.X, a.Z, cornKind)
			if c.withDef {
				p.AddBaitKind(2, a.X+3, a.Z, 0)
			}
			p.fish = nil
			p.settle()
			f := p.put(carp, a.X+1, a.Z) // 1 m from the corn, 2 m from the default bait
			if c.eats != eatsUnknown {
				f.eats = make([]int8, len(cfg.baitIDs))
				f.eats[cornKind] = c.eats
			}
			p.roam(f, &cfg.species[carp].AI)
			switch {
			case c.want == 0 && f.state != Roaming:
				t.Fatalf("state %d, locked to %v", f.state, f.bait)
			case c.want != 0 && (f.state != Approaching || f.bait == nil || f.bait.owner != c.want):
				t.Fatalf("state %d bait %+v, want approaching owner %d", f.state, f.bait, c.want)
			}
		})
	}
}

// Mồi trùng điểm with B1': a corn float and a default float on one spot.
// A fish that refused corn goes to the default float whatever its id (the
// tie is broken by id among the baits it eats only); one that eats corn
// splits by id as before.
func TestBaitTieOnOneSpot(t *testing.T) {
	cfg := *baitProbeConfig(t)
	cfg.noticeP = append([]float64(nil), cfg.noticeP...)
	for sp := range cfg.noticeP {
		cfg.noticeP[sp] = 1
	}
	a := shelf(t)
	for _, eats := range []int8{eatsNo, eatsYes} {
		owners := map[uint32]bool{}
		for id := uint64(1); id <= 4; id++ {
			p := NewPond(&cfg, constRand(0.5), testPhase(&cfg))
			p.AddBaitKind(1, a.X, a.Z, cornKind)
			p.AddBaitKind(2, a.X, a.Z, 0)
			p.fish = nil
			p.settle()
			f := &fish{id: id, sp: carp, x: a.X + 1, z: a.Z, eats: make([]int8, len(cfg.baitIDs))}
			f.eats[cornKind] = eats
			p.fish = []*fish{f}
			p.roam(f, &cfg.species[carp].AI)
			if f.state != Approaching || f.bait == nil {
				t.Fatalf("eats %d, fish %d: state %d", eats, id, f.state)
			}
			owners[f.bait.owner] = true
			if eats == eatsNo && f.bait.owner != 2 {
				t.Fatalf("fish %d refused corn but locked to the corn float", id)
			}
		}
		if eats == eatsYes && len(owners) != 2 {
			t.Fatalf("fish that eat corn all went to %v; the tie should split them by id", owners)
		}
	}
}

// B1' on the edge of the notice radius: a default bait just inside it and
// a corn bait just past it, closer than tieEps to each other's distance,
// tie in B1. A fish that refused corn must not lock to the corn whatever
// its id and whichever float landed first; it goes to the default bait.
// A fish that eats corn may go to either.
func TestBaitTieOnTheNoticeEdge(t *testing.T) {
	cfg := *baitProbeConfig(t)
	cfg.noticeP = append([]float64(nil), cfg.noticeP...)
	for sp := range cfg.noticeP {
		cfg.noticeP[sp] = 1
	}
	a := shelf(t)
	r := cfg.species[carp].AI.NoticeRadiusM
	for _, cornFirst := range []bool{false, true} {
		for _, eats := range []int8{eatsNo, eatsYes} {
			owners := map[uint32]bool{}
			for id := uint64(1); id <= 4; id++ {
				p := NewPond(&cfg, constRand(0.5), testPhase(&cfg))
				def := func() { p.AddBaitKind(2, a.X+r-1e-10, a.Z, 0) }
				corn := func() { p.AddBaitKind(1, a.X, a.Z+r+4e-10, cornKind) }
				if cornFirst {
					corn()
					def()
				} else {
					def()
					corn()
				}
				p.fish = nil
				p.settle()
				f := &fish{id: id, sp: carp, x: a.X, z: a.Z, eats: make([]int8, len(cfg.baitIDs))}
				f.eats[cornKind] = eats
				p.fish = []*fish{f}
				p.roam(f, &cfg.species[carp].AI)
				if eats == eatsNo && (f.state != Approaching || f.bait == nil || f.bait.owner != 2) {
					owner := uint32(0)
					if f.bait != nil {
						owner = f.bait.owner
					}
					t.Fatalf("corn first %v, fish %d refused corn: state %d, locked to owner %d, want the default bait (2)", cornFirst, id, f.state, owner)
				}
				if f.bait != nil {
					owners[f.bait.owner] = true
				}
			}
			t.Logf("corn first %v, eats %d: owners %v", cornFirst, eats, owners)
		}
	}
}

// A fish that refused corn keeps its flag through B7: locked to a default
// bait that is taken out (RemoveBait), it roams again, does not draw for
// corn again and does not go to the corn float next to it. The draws of
// its next step are those of a fish that never was locked.
func TestBaitFlagSurvivesB7(t *testing.T) {
	cfg := *baitProbeConfig(t)
	cfg.noticeP = append([]float64(nil), cfg.noticeP...)
	for sp := range cfg.noticeP {
		cfg.noticeP[sp] = 1
	}
	a := shelf(t)
	ai := &cfg.species[carp].AI
	step := func(viaB7 bool) (*fish, uint64) {
		rng := &countingRand{r: constRand(0.5)} // 0.5 < 0.7: a new draw would eat corn
		p := NewPond(&cfg, rng, testPhase(&cfg))
		p.AddBaitKind(1, a.X, a.Z, cornKind)
		if viaB7 {
			p.AddBaitKind(2, a.X+3, a.Z, 0)
		}
		p.fish = nil
		p.settle()
		f := p.put(carp, a.X+1, a.Z)
		f.eats = make([]int8, len(cfg.baitIDs))
		f.eats[cornKind] = eatsNo
		if viaB7 {
			f.state, f.bait = Approaching, p.baitOf(2)
			p.RemoveBait(2)
			if f.state != Roaming || f.bait != nil {
				t.Fatalf("after B7: state %d, bait %v", f.state, f.bait)
			}
			if f.eats == nil || f.eats[cornKind] != eatsNo {
				t.Fatalf("B7 lost the corn flag: %v", f.eats)
			}
		}
		rng.n = 0
		p.roam(f, ai)
		return f, rng.n
	}
	f, n := step(true)
	ref, nRef := step(false)
	if f.state != Roaming || f.bait != nil {
		t.Fatalf("after B7 the fish that refused corn went to it: state %d", f.state)
	}
	if f.eats[cornKind] != eatsNo || n != nRef || ref.state != Roaming {
		t.Fatalf("after B7: flag %d, %d draws in the step, a fish never locked draws %d", f.eats[cornKind], n, nRef)
	}
}

// roomScript drives a pond the way a room of anglers does: four floats in
// and around the bay, a cast again 5 s after a bite and every 45 s
// otherwise, with the given bait kinds. It hashes every bite and sign and
// the fish count of every step.
func roomScript(cfg *Config, rng Rand, kinds []uint32, steps int, filterOff bool, check func(p *Pond)) (sum string, bites [maxSpecies]int) {
	p := newPond(cfg, rng)
	p.noBaitFilter = filterOff
	spots := []Point{{-4, 22}, {0, 24}, {4, 23}, pointAt(cfg, 130, 12)}
	next := make([]float64, len(kinds))
	landed := make([]float64, len(kinds))
	h := sha256.New()
	w := func(h hash.Hash, vs ...float64) {
		var b [8]byte
		for _, v := range vs {
			binary.LittleEndian.PutUint64(b[:], math.Float64bits(v))
			h.Write(b[:])
		}
	}
	for step := 1; step <= steps; step++ {
		now := float64(step) * cfg.dt
		for i := range kinds {
			owner := uint32(i + 1)
			if !p.HasBait(owner) && now >= next[i] {
				for _, s := range p.AddBaitKind(owner, spots[i].X, spots[i].Z, int(kinds[i])) {
					w(h, s.X, s.Z, float64(s.Kind), s.Intensity)
				}
				landed[i] = now
			} else if p.HasBait(owner) && now-landed[i] >= 45 {
				p.RemoveBait(owner)
				next[i] = now + 2
			}
		}
		bs, signs := p.stay([]Point{{0, 18}})
		for _, s := range signs {
			w(h, s.X, s.Z, float64(s.Kind), s.Intensity, float64(s.FishID))
		}
		for _, b := range bs {
			sp := speciesIndex(cfg, b.SpeciesID)
			bites[sp]++
			w(h, float64(b.Owner), float64(sp), b.WeightKg, float64(b.FishID))
			for _, s := range p.EndBite(b.Owner) {
				w(h, s.X, s.Z, float64(s.Kind))
			}
			next[b.Owner-1] = now + 5
		}
		w(h, float64(len(p.fish)))
		if check != nil {
			check(p)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), bites
}

// TB6, no draw when the appeal is 1: a room fishing the default bait gives
// the same trace, from the same number of random draws, with rule B1'
// switched off by the test knob, on the real data and on the bait-probe
// fixture (where corn exists but nobody casts it). With corn in the water
// the knob does change the trace: it is not a no-op.
func TestBaitNoDrawForTheDefaultBait(t *testing.T) {
	steps := 4000 // not scaled under -race: the script must show enough bites
	for _, c := range []struct {
		name  string
		cfg   *Config
		kinds []uint32
		same  bool
	}{
		{"real data", realConfig(t), []uint32{0, 0, 0, 0}, true},
		{"bait-probe, default bait only", baitProbeConfig(t), []uint32{0, 0, 0, 0}, true},
		{"bait-probe, two anglers on corn", baitProbeConfig(t), []uint32{0, cornKind, 0, cornKind}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			on := &countingRand{r: seeded(4242)}
			off := &countingRand{r: seeded(4242)}
			hOn, bitesOn := roomScript(c.cfg, on, c.kinds, steps, false, nil)
			hOff, _ := roomScript(c.cfg, off, c.kinds, steps, true, nil)
			if c.same && (hOn != hOff || on.n != off.n) {
				t.Fatalf("B1' changed a room on the default bait: trace %s vs %s, draws %d vs %d", hOn, hOff, on.n, off.n)
			}
			if !c.same && hOn == hOff {
				t.Fatal("with corn in the water B1' changed nothing: the knob or the rule does nothing")
			}
			total := 0
			for _, n := range bitesOn {
				total += n
			}
			if total < 20 {
				t.Fatalf("only %d bites in the script; it does not exercise B1", total)
			}
			t.Logf("%s: %d bites %v, %d draws, trace %s", c.name, total, bitesOn, on.n, hOn[:16])
		})
	}
}

// TB6, a fish that refused a kind never comes to a bait of that kind, and
// one flag serves every bait of the kind (two anglers on corn). New fish
// (P1, P3, P7, P8 all create through Pond.create) start without a flag: a
// fish never within the notice radius of a settled corn bait has none.
func TestBaitRefusedFishNeverComes(t *testing.T) {
	cfg := baitProbeConfig(t)
	refused, ate, cornBites := map[uint64]bool{}, map[uint64]bool{}, 0
	newUnflagged, maxID := 0, uint64(0)
	check := func(p *Pond) {
		for _, f := range p.fish {
			if f.eats != nil && f.eats[cornKind] == eatsNo {
				refused[f.id] = true
			}
			if f.eats != nil && f.eats[cornKind] == eatsYes {
				ate[f.id] = true
			}
			if f.bait != nil && f.bait.kind == cornKind {
				if f.eats == nil || f.eats[cornKind] != eatsYes {
					t.Fatalf("fish %d (%s) is %d at a corn bait with flags %v", f.id, cfg.species[f.sp].ID, f.state, f.eats)
				}
				if f.state == Inspecting {
					cornBites++ // steps of a fish inspecting a corn bait
				}
			}
			if f.id > maxID {
				nearCorn := false
				for _, b := range p.baits {
					if b.kind == cornKind && b.age >= cfg.tune.LandingSettleS && math.Hypot(f.x-b.x, f.z-b.z) < cfg.species[f.sp].AI.NoticeRadiusM+cfg.species[f.sp].AI.CruiseSpeedMs*cfg.dt {
						nearCorn = true
					}
				}
				if !nearCorn {
					if f.eats != nil {
						t.Fatalf("new fish %d far from any corn already has flags %v", f.id, f.eats)
					}
					newUnflagged++
				}
			}
		}
		for _, f := range p.fish {
			maxID = max(maxID, f.id)
		}
	}
	// Owners 2 and 4 on corn, 3 m and 4 m from the default floats.
	roomScript(cfg, seeded(77), []uint32{0, cornKind, 0, cornKind}, 6000, false, check)
	if len(refused) < 20 || len(ate) < 20 || cornBites == 0 || newUnflagged < 50 {
		t.Fatalf("too little happened: %d refused, %d ate, %d inspecting steps at corn, %d new fish unflagged", len(refused), len(ate), cornBites, newUnflagged)
	}
	t.Logf("%d fish refused corn, %d ate it, %d inspecting steps at corn, %d new fish checked unflagged", len(refused), len(ate), cornBites, newUnflagged)
}

// B4 no longer applies the attraction (it filters in B1'): a carp that
// inspects a corn bait takes it with its own take chance, not 0.7 of it.
func TestBaitNotInB4(t *testing.T) {
	cfg := baitProbeConfig(t)
	a := shelf(t)
	ai := cfg.species[carp].AI
	if ai.StillBait != nil {
		t.Fatal("the test assumes common carp has no stillBait")
	}
	const trials = 20000
	p := newPond(cfg, seeded(31))
	p.AddBaitKind(1, a.X, a.Z, cornKind)
	took := 0
	p.onDecision = func(_ int, _ float64, t bool) {
		if t {
			took++
		}
	}
	for i := 0; i < trials; i++ {
		p.fish = nil
		b := p.baitOf(1)
		b.age, b.feeding = 30, nil
		f := p.put(carp, a.X+0.6, a.Z)
		p.lock(f, 1)
		f.state, f.inspectLeft = Inspecting, 0.1
		p.stay(nil)
	}
	if got := float64(took) / trials; math.Abs(got-ai.TakeChance) > 0.015 {
		t.Fatalf("%.3f of carp take corn after inspecting it, want the take chance %.3f", got, ai.TakeChance)
	}
}
