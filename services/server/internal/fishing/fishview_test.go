package fishing

import (
	"flag"
	"fmt"
	"math"
	"reflect"
	"sort"
	"testing"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
)

// Measurement flags (only with ./internal/fishing, like -data.fixture):
// -fishing.r13b.full runs R13b on the full grid of spots, yaws, powers and
// every policy for every cast; -fishing.lakereport runs the lake from more
// spots, 13 m back included, and prints the runs in which the shown fish
// stays at the shore while the fight moves. Neither runs in make test.
var (
	fvFull       = flag.Bool("fishing.r13b.full", false, "R13b: the full grid (TestFishOnWaterChannelR13b)")
	fvLakeReport = flag.Bool("fishing.lakereport", false, "the lake from more spots, with static-at-shore runs (TestFishOnWaterLakeFights)")
)

// The worlds of the unit tests: the MVP lake and the flat-channel fixture
// (docs/content/world/river-reach.md v2 section D), written out so the
// expected answers can be worked out by hand.
var (
	fvLake    = gamedata.World{Lake: &gamedata.Lake{CenterX: 0, CenterZ: 60, RadiusX: 70, RadiusZ: 50}, ShoreBandM: 14}
	fvChannel = gamedata.World{
		Channel: &gamedata.Channel{OriginX: -100, OriginZ: 10, LengthM: 200, WidthM: 28},
		WalkNM:  [2]float64{-14, -0.5},
		Solids:  []gamedata.Solid{{ID: "groyne_01", SM: [2]float64{72, 75}, NM: [2]float64{0, 7}}},
	}
	fvChannelOpen = gamedata.World{
		Channel: &gamedata.Channel{OriginX: -100, OriginZ: 10, LengthM: 200, WidthM: 28},
		WalkNM:  [2]float64{-14, -0.5},
	}
)

// fvContinuityEpsM is the slack of the continuity gate on convex water: the
// inset (a raw point kept a hair from the shore, then projected 1 mm in),
// with room for rounding.
const fvContinuityEpsM = 3 * fishViewInsetM

// wetBoth is InWater as computed and as sent (float32).
func wetBoth(w gamedata.World, x, z float64) bool {
	return w.InWater(x, z) && w.InWater(float64(float32(x)), float64(float32(z)))
}

// TestFishOnWaterLakeShore: on the lake a dry raw point is shown at the nearest
// point of the shore, 1 mm inside; a wet one is returned bit for bit.
func TestFishOnWaterLakeShore(t *testing.T) {
	// The shore, sampled finely, for a brute-force nearest distance.
	const samples = 200000
	shore := make([][2]float64, samples)
	for i := range shore {
		th := 2 * math.Pi * float64(i) / samples
		shore[i] = [2]float64{70 * math.Cos(th), 60 + 50*math.Sin(th)}
	}
	for _, c := range []struct {
		name string
		x, z float64
		raw  bool
	}{
		{"in the water", -1.7, 25.3, true},
		{"south bank, on land", -2, 6, false},
		{"south bank, on the axis", 0, 4, false},
		{"east, on the axis", 85, 60, false},
		{"east, just past the shore", 70.000001, 60, false},
		{"north-west, far out", -300, 400, false},
		{"south-east, near the shore", 49.6, 24.4, false},
		{"exactly on the shore", 0, 10, false},
		{"very far", 1e6, -1e6, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			x, z, how := fishOnWater(fvLake, c.x, c.z, -2, 20)
			if c.raw {
				if how != placedRaw || math.Float64bits(x) != math.Float64bits(c.x) || math.Float64bits(z) != math.Float64bits(c.z) {
					t.Fatalf("raw point changed: (%v, %v) placed %v", x, z, how)
				}
				return
			}
			if how != placedShore || !wetBoth(fvLake, x, z) {
				t.Fatalf("(%v, %v) placed %v is not water", x, z, how)
			}
			best := math.Inf(1)
			for _, p := range shore {
				best = min(best, math.Hypot(p[0]-c.x, p[1]-c.z))
			}
			got := math.Hypot(x-c.x, z-c.z)
			// The shown point is inside the shore by the inset; the sampled
			// shore is a hair off the true one (second order in the 2 mm
			// sample spacing), relatively more at a megametre.
			tol := 1e-6 + 1e-9*best
			if got < best-tol || got > best+fishViewInsetM+tol {
				t.Errorf("shown %v m from raw, nearest shore %v m", got, best)
			}
		})
	}
}

// TestFishOnWaterChannel: on the channel a dry raw point is clamped into the
// channel, 1 mm inside, and pushed out of the groyne to its nearest edge.
func TestFishOnWaterChannel(t *testing.T) {
	const e = fishViewInsetM
	// Channel (s, n) of x, z: s = x + 100, n = z - 10. Groyne s 72..75
	// (x -28..-25), n 0..7 (z 10..17).
	for _, c := range []struct {
		name         string
		x, z         float64
		wantX, wantZ float64
		how          fishPlacement
	}{
		{"in the water", 3, 20, 3, 20, placedRaw},
		{"past the far bank", 0, 45, 0, 38 - e, placedShore},
		{"behind the near bank", 5, 7, 5, 10 + e, placedShore},
		{"past the downstream end and the far bank", 120, 50, 100 - e, 38 - e, placedShore},
		{"past the upstream end", -130, 20, -100 + e, 20, placedShore},
		{"in the groyne, near its upstream side", -27.5, 13, -28 - e, 13, placedSolid},
		{"in the groyne, near its tip", -26.5, 16.5, -26.5, 17 + e, placedSolid},
		{"behind the groyne", -27, 8, -28 - e, 10 + e, placedSolid},
		{"behind the groyne, downstream half", -25.8, 6, -25 + e, 10 + e, placedSolid},
		{"beside the groyne on land", -24, 8, -24, 10 + e, placedShore},
	} {
		t.Run(c.name, func(t *testing.T) {
			x, z, how := fishOnWater(fvChannel, c.x, c.z, 0, 20)
			if how != c.how || !wetBoth(fvChannel, x, z) {
				t.Fatalf("(%v, %v) placed %v, want %v and water", x, z, how, c.how)
			}
			if how == placedRaw {
				if math.Float64bits(x) != math.Float64bits(c.x) || math.Float64bits(z) != math.Float64bits(c.z) {
					t.Fatalf("raw point changed: (%v, %v)", x, z)
				}
				return
			}
			if math.Abs(x-c.wantX) > 1e-9 || math.Abs(z-c.wantZ) > 1e-9 {
				t.Errorf("(%v, %v), want (%v, %v)", x, z, c.wantX, c.wantZ)
			}
		})
	}
	// In the middle of the groyne the two long sides are as near as each
	// other (to rounding): either may win, always the same one.
	x1, z1, _ := fishOnWater(fvChannel, -26.5, 13, 0, 20)
	x2, z2, _ := fishOnWater(fvChannel, -26.5, 13, 0, 20)
	if math.Float64bits(x1) != math.Float64bits(x2) || z1 != z2 || z1 != 13 || (math.Abs(x1+28+e) > 1e-9 && math.Abs(x1+25-e) > 1e-9) {
		t.Errorf("middle of the groyne: (%v, %v) then (%v, %v)", x1, z1, x2, z2)
	}
}

// TestFishOnWaterFloatFallback: when no candidate is water the float is
// shown. It takes overlapping solids that leave no water near the point
// (here none at all), which no zone of the game data has.
func TestFishOnWaterFloatFallback(t *testing.T) {
	w := fvChannel
	w.Solids = []gamedata.Solid{{ID: "a", SM: [2]float64{0, 120}, NM: [2]float64{0, 28}}, {ID: "b", SM: [2]float64{100, 200}, NM: [2]float64{0, 28}}}
	x, z, how := fishOnWater(w, -97, 20, 1, 30)
	if how != placedFloat || x != 1 || z != 30 {
		t.Errorf("(%v, %v) placed %v, want the float (1, 30)", x, z, how)
	}
}

// TestFishOnWaterNonFinite: a raw point that is not finite is passed on as
// it is, so the session resets the angler (wireFishingState) instead of a
// broken fight being drawn at the shore.
func TestFishOnWaterNonFinite(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	for _, w := range []gamedata.World{fvLake, fvChannel} {
		for _, p := range [][2]float64{{nan, 20}, {0, nan}, {inf, 20}, {0, -inf}} {
			x, z, how := fishOnWater(w, p[0], p[1], 0, 20)
			if how != placedNonFinite || (finite(x) && finite(z)) {
				t.Errorf("(%v, %v) gave (%v, %v) placed %v", p[0], p[1], x, z, how)
			}
		}
	}
	// Through the angler: a fight with a NaN distance shows a NaN fish.
	a := NewAngler(testConfig(t), NewRNG(1))
	if r := a.Cast(bankX, bankZ, 0, 0.5, gamedata.MethodFloat); r != CastAccepted {
		t.Fatal(r)
	}
	a.phase, a.fight.D = PhaseFighting, nan
	if v := a.View(); !math.IsNaN(v.FishX) || !math.IsNaN(v.FishZ) {
		t.Errorf("NaN D shown at (%v, %v)", v.FishX, v.FishZ)
	}
}

// TestFishOnWaterLipschitz: on convex water (the lake, the channel without
// its groyne) the shown point never moves farther than the raw one, up to
// the inset; the same input gives the same bits.
func TestFishOnWaterLipschitz(t *testing.T) {
	rng := NewRNG(11)
	for _, c := range []struct {
		name string
		w    gamedata.World
		x, z float64
	}{
		{"lake", fvLake, 0, 0},
		{"channel", fvChannelOpen, 0, 8},
	} {
		x, z := c.x, c.z
		px, pz, _ := fishOnWater(c.w, x, z, 0, 20)
		worst := 0.0
		for i := 0; i < 200000; i++ {
			step := 0.02 + 3*rng.Float64()*rng.Float64()
			ang := 2 * math.Pi * rng.Float64()
			nx, nz := x+step*math.Sin(ang), z+step*math.Cos(ang)
			// Wander around the shore: pull back toward the start when far.
			if math.Hypot(nx-c.x, nz-c.z) > 60 {
				nx, nz = x-step*math.Sin(ang), z-step*math.Cos(ang)
			}
			sx, sz, _ := fishOnWater(c.w, nx, nz, 0, 20)
			ax, az, _ := fishOnWater(c.w, nx, nz, 0, 20)
			if math.Float64bits(sx) != math.Float64bits(ax) || math.Float64bits(sz) != math.Float64bits(az) {
				t.Fatalf("%s: not deterministic at (%v, %v)", c.name, nx, nz)
			}
			if !wetBoth(c.w, sx, sz) {
				t.Fatalf("%s: (%v, %v) not water", c.name, sx, sz)
			}
			excess := math.Hypot(sx-px, sz-pz) - math.Hypot(nx-x, nz-z)
			worst = max(worst, excess)
			if excess > fvContinuityEpsM {
				t.Fatalf("%s: raw moved %v, shown %v", c.name, math.Hypot(nx-x, nz-z), math.Hypot(sx-px, sz-pz))
			}
			x, z, px, pz = nx, nz, sx, sz
		}
		t.Logf("%s: worst |Δshown| - |Δraw| over 200000 steps: %.3g m", c.name, worst)
	}
}

// fvSpot is a place to fish from.
type fvSpot struct {
	name   string
	x, z   float64
	yawOff float64
}

// fvPolicy is how the simulated player handles the fight.
type fvPolicy int

const (
	// fvCareful reels unless the line is wearing (then rests a third of a
	// second), backs the drag off a click near breaking and tightens it a
	// click when the fish has taken no line at low tension for a while.
	fvCareful fvPolicy = iota
	// fvPassive never reels for the first minute, then plays carefully.
	fvPassive
	// fvSlack opens the drag fully, freezes the fight for 3 s (nobody at
	// the controls), lets the line hang for 30 s, then plays carefully.
	fvSlack
	fvPolicies
)

func (p fvPolicy) String() string { return [...]string{"careful", "passive", "slack"}[p] }

// fvTick is one FIGHTING tick of a measured fight.
type fvTick struct {
	rawX, rawZ, x, z float64
	how              fishPlacement
}

// playMirroredFight plays one cast twice from the same seed with the same
// inputs, calling View on every tick of the first angler only, and checks
// after every tick that the two anglers are equal, random streams included:
// the projection must not leak into the fight. It returns every FIGHTING
// tick of the first.
func playMirroredFight(t *testing.T, cfg *Config, seed uint32, ox, oz, yaw, power float64, method gamedata.Method, species string, weight float64, policy fvPolicy) (Result, []fvTick, bool) {
	t.Helper()
	a, b := NewAngler(cfg, NewRNG(seed)), NewAngler(cfg, NewRNG(seed))
	choices := NewRNG(seed ^ 0x5bd1e995) // the player's choices; never the angler's stream
	ra := a.Cast(ox, oz, yaw, power, method)
	if rb := b.Cast(ox, oz, yaw, power, method); ra != rb {
		t.Fatalf("casts differ: %v and %v", ra, rb)
	}
	if ra != CastAccepted {
		return Result{}, nil, false
	}
	both := func() (Event, Event) { return a.Tick(), b.Tick() }
	for a.phase != PhaseWaiting {
		both()
	}
	if !a.OfferBite(species, weight) {
		return Result{}, nil, false // e.g. no rod tip signal for bottom fishing
	}
	if !b.OfferBite(species, weight) {
		t.Fatal("the mirror refused the offer")
	}
	for a.biteTime() < a.script.WindowStart {
		both()
	}
	a.Strike()
	b.Strike()
	both()
	if a.phase != PhaseFighting || b.phase != PhaseFighting {
		t.Fatalf("strike in the window did not hook: %v, %v", a.phase, b.phase)
	}
	steps := int(choices.Float64()*7) - 3
	if policy == fvSlack {
		steps = -1 << 20 // clamped to the lowest drag
	}
	a.AdjustDrag(steps)
	b.AdjustDrag(steps)
	var ticks []fvTick
	rest, calm, lastDrag := 0, 0, 0
	for n := 0; ; n++ {
		f := a.fight
		careful := policy == fvCareful || (policy == fvPassive && n >= 60*testTickRate) || (policy == fvSlack && n >= 30*testTickRate)
		frozen := policy == fvSlack && n >= 3*testTickRate && n < 6*testTickRate
		a.SetFrozen(frozen)
		b.SetFrozen(frozen)
		reel := false
		if careful {
			if f.Wearing {
				rest = testTickRate / 3
			} else if rest > 0 {
				rest--
			}
			reel = rest == 0
			if f.Slipping || f.Tension > 0.3*f.BreakN {
				calm = 0
			} else {
				calm++
			}
			click := 0
			switch {
			case f.Tension > 0.85*f.BreakN && n-lastDrag >= testTickRate:
				click = -1
			case calm >= 2*testTickRate && n-lastDrag >= 2*testTickRate:
				click = 1
			}
			if click != 0 {
				a.AdjustDrag(click)
				b.AdjustDrag(click)
				lastDrag, calm = n, 0
			}
		}
		a.SetReeling(reel)
		b.SetReeling(reel)
		ea, eb := both()
		if ea != eb || !reflect.DeepEqual(*a, *b) {
			t.Fatalf("seed %d tick %d: the angler whose View was read went its own way: %+v / %+v", seed, n, a.fight, b.fight)
		}
		if ea.Kind == EventResult {
			return ea.Result, ticks, true
		}
		v := a.View()
		rx, rz := a.rawFish()
		_, _, how := a.fishOnWater()
		ticks = append(ticks, fvTick{rawX: rx, rawZ: rz, x: v.FishX, z: v.FishZ, how: how})
	}
}

// fvStats is what the fights from one spot showed.
type fvStats struct {
	fights, refused, movedFights int
	ticks                        int
	placed                       [5]int
	outcomes                     map[string]int
	// The largest move of the shown and of the raw point in one tick, and
	// the largest excess of the shown move over the raw one: on convex
	// water and across a solid's edge.
	maxShown, maxRaw, maxExcessConvex, maxExcessSolid float64
	// static: durations, s, of the runs in which the shown point moved less
	// than 0.3 m in total while the raw point moved 0.3 m or more.
	static []float64
}

// fvStaticRuns cuts a fight into runs: a run grows while the shown point's
// path stays under 0.3 m; a run whose raw path reached 0.3 m is one in
// which the fish looked stuck while the fight moved it.
func fvStaticRuns(ticks []fvTick) []float64 {
	var out []float64
	for i := 0; i < len(ticks); {
		shown, raw := 0.0, 0.0
		j := i + 1
		for ; j < len(ticks); j++ {
			ds := math.Hypot(ticks[j].x-ticks[j-1].x, ticks[j].z-ticks[j-1].z)
			if shown+ds >= 0.3 {
				break
			}
			shown += ds
			raw += math.Hypot(ticks[j].rawX-ticks[j-1].rawX, ticks[j].rawZ-ticks[j-1].rawZ)
		}
		if raw >= 0.3 {
			out = append(out, float64(j-1-i)/testTickRate)
		}
		i = j
	}
	return out
}

// fvGrid plays fights of the given species and methods from every spot,
// yaw and power, the policies taking turns (or every policy for every cast
// when all is set), checks every FIGHTING tick with check and the
// continuity of the shown point, and returns the stats per spot.
type fvGrid struct {
	cfg     *Config
	spots   []fvSpot
	yaws    []float64
	powers  []float64
	species []string
	methods []gamedata.Method
	all     bool
	// solidJumpM bounds the excess of a shown move over the raw one when a
	// solid's edge is involved; 0 when the zone has no solid.
	solidJumpM float64
}

func (g fvGrid) run(t *testing.T) map[string]*fvStats {
	stats := map[string]*fvStats{}
	weights := NewRNG(7)
	seed, cast := uint32(1), 0
	dry, jumps := 0, 0
	for _, spot := range g.spots {
		st := &fvStats{outcomes: map[string]int{}}
		stats[spot.name] = st
		for _, species := range g.species {
			var sp *gamedata.Species
			for _, s := range g.cfg.species {
				if s.ID == species {
					sp = s
				}
			}
			if sp == nil {
				t.Fatalf("the zone has no %s", species)
			}
			for _, yaw := range g.yaws {
				for _, power := range g.powers {
					policies := []fvPolicy{fvPolicy(cast % int(fvPolicies))}
					if g.all {
						policies = []fvPolicy{fvCareful, fvPassive, fvSlack}
					}
					method := g.methods[cast%len(g.methods)]
					cast++
					for _, policy := range policies {
						seed++
						res, ticks, ok := playMirroredFight(t, g.cfg, seed, spot.x, spot.z, yaw+spot.yawOff, power, method, species, randRange(weights, sp.WeightKg), policy)
						if !ok {
							st.refused++
							continue
						}
						st.fights++
						st.outcomes[res.Outcome.String()]++
						moved := false
						for i, tk := range ticks {
							st.ticks++
							st.placed[tk.how]++
							moved = moved || tk.how != placedRaw
							if !wetBoth(g.cfg.world, tk.x, tk.z) || !finite(tk.x) || !finite(tk.z) {
								if dry < 5 {
									t.Errorf("%s, %s, %s: fish shown out of the water at (%v, %v), raw (%v, %v), placed %v", spot.name, species, policy, tk.x, tk.z, tk.rawX, tk.rawZ, tk.how)
								}
								dry++
							}
							if i == 0 {
								continue
							}
							p := ticks[i-1]
							dShown := math.Hypot(tk.x-p.x, tk.z-p.z)
							dRaw := math.Hypot(tk.rawX-p.rawX, tk.rawZ-p.rawZ)
							st.maxShown, st.maxRaw = max(st.maxShown, dShown), max(st.maxRaw, dRaw)
							solid := tk.how == placedSolid || p.how == placedSolid
							bound := dRaw + fvContinuityEpsM
							if solid {
								st.maxExcessSolid = max(st.maxExcessSolid, dShown-dRaw)
								bound += g.solidJumpM
							} else {
								st.maxExcessConvex = max(st.maxExcessConvex, dShown-dRaw)
							}
							if dShown > bound {
								if jumps < 5 {
									t.Errorf("%s, %s, %s: shown moved %v m in a tick, raw %v m (placed %v then %v)", spot.name, species, policy, dShown, dRaw, p.how, tk.how)
								}
								jumps++
							}
						}
						if moved {
							st.movedFights++
						}
						st.static = append(st.static, fvStaticRuns(ticks)...)
					}
				}
			}
		}
		if st.fights == 0 {
			t.Errorf("%s: no fight was played", spot.name)
		}
	}
	if dry > 0 || jumps > 0 {
		t.Errorf("out of the water on %d ticks, jumps beyond the bound on %d ticks", dry, jumps)
	}
	return stats
}

func fvQuantile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[min(len(sorted)-1, int(q*float64(len(sorted))))]
}

func fvReport(t *testing.T, label string, spots []fvSpot, stats map[string]*fvStats) {
	for _, sp := range spots {
		st := stats[sp.name]
		moved := st.ticks - st.placed[placedRaw]
		sort.Float64s(st.static)
		t.Logf("%s, %s: fights %d (casts refused %d), moved in %d fights (%.0f %%); FIGHTING ticks %d, moved %d (%.1f %%): shore %d, solid %d, float %d, non-finite %d; "+
			"max move per tick shown %.3f m, raw %.3f m; max excess shown-raw convex %.2g m, solid %.3f m; static runs %d, median %.1f s, p90 %.1f s, max %.1f s; outcomes %v",
			label, sp.name, st.fights, st.refused, st.movedFights, 100*float64(st.movedFights)/float64(max(1, st.fights)),
			st.ticks, moved, 100*float64(moved)/float64(max(1, st.ticks)),
			st.placed[placedShore], st.placed[placedSolid], st.placed[placedFloat], st.placed[placedNonFinite],
			st.maxShown, st.maxRaw, st.maxExcessConvex, st.maxExcessSolid,
			len(st.static), fvQuantile(st.static, 0.5), fvQuantile(st.static, 0.9), fvQuantile(st.static, 1),
			st.outcomes)
	}
}

// TestFishOnWaterChannelR13b is R13b of docs/content/world/river-reach.md:
// on the flat channel, carp, grass carp and tilapia fought from floats
// spread across the channel, near the near bank included, by careful,
// passive and slack (frozen) players, show the fish in the water on every
// FIGHTING tick; the shown point moves no farther in a tick than the raw one
// (plus the inset) except across the groyne's edges, where the extra is
// bounded by the groyne's diagonal; and the fight runs the same, bit for
// bit, whether or not its View is read. make test runs a smaller grid with
// the policies taking turns; -fishing.r13b.full runs the whole one:
//
//	cd services/server && go test -count=1 ./internal/fishing -run TestFishOnWaterChannelR13b -v -fishing.r13b.full
func TestFishOnWaterChannelR13b(t *testing.T) {
	data, err := gamedata.Load(gamedatatest.FixtureDir(t, gameDataDir, "flat-channel"))
	if err != nil {
		t.Fatalf("load the flat-channel fixture: %v", err)
	}
	cfg, err := NewConfig(data, "channel_flat_01", testTickRate)
	if err != nil {
		t.Fatal(err)
	}
	// Near bank at z = 10 (n = 0), far bank at z = 38. Players stand on
	// n in [-14, -0.5]. The cast distance is 6 to 25 m.
	spots := []fvSpot{
		{name: "bank edge, upstream", x: -60, z: 9.5},
		{name: "bank edge, mid", x: 0, z: 9.5},
		{name: "spawn line, mid", x: 20, z: 8},
		{name: "spawn line, downstream", x: 60, z: 8},
		{name: "4 m back", x: -40, z: 6},
		{name: "behind the groyne", x: -26.5, z: 8},
	}
	g := fvGrid{
		cfg: cfg, spots: spots,
		yaws: []float64{-0.7, 0, 0.7}, powers: []float64{0, 0.5, 1},
		species: []string{"common_carp", "grass_carp", "tilapia"},
		methods: []gamedata.Method{gamedata.MethodFloat, gamedata.MethodBottom},
	}
	for _, sd := range cfg.world.Solids {
		// Inside a solid the shown point is on its nearest edge. Where two
		// edges are equally near the point switches edge: across the middle
		// of the shorter side it goes to the opposite edge, a jump of that
		// side; across a corner's bisector, at depth d <= half that side, the
		// jump is d*sqrt(2), less. So the bound is the shorter side plus the
		// inset on both edges (2026-12-14 review: the diagonal let a
		// regression of 7.6 m pass).
		g.solidJumpM = max(g.solidJumpM, min(sd.SM[1]-sd.SM[0], sd.NM[1]-sd.NM[0])+2*fishViewInsetM)
	}
	if *fvFull {
		g.yaws = []float64{-0.7, -0.35, 0, 0.35, 0.7}
		g.powers = []float64{0, 0.2, 0.5, 0.75, 1}
		g.all = true
	}
	fvReport(t, "channel", spots, g.run(t))
	t.Logf("channel: bound on the extra move across the groyne's edges %.3f m (its shorter side)", g.solidJumpM)
}

// TestFishOnWaterLakeFights plays the real lake (and the fixture's, with
// -data.fixture=snakehead-lake: the snakehead too) with float and bottom
// fishing, from the bank edge and 4 m back: the fish is shown in the water
// on every FIGHTING tick and never moves farther in a tick than the raw
// point (the lake is convex). -fishing.lakereport plays more spots (0.5, 2,
// 4, 8 and 13 m back, the band being 14 m) and reports the static runs:
//
//	cd services/server && go test -count=1 ./internal/fishing -run TestFishOnWaterLakeFights -v -fishing.lakereport
func TestFishOnWaterLakeFights(t *testing.T) {
	cfg := testConfig(t)
	w := cfg.world
	var species []string
	for _, sp := range cfg.species {
		species = append(species, sp.ID)
	}
	backs, degs := []float64{0.5, 4}, []float64{90, 270}
	yaws, powers := []float64{-0.5, 0.5}, []float64{0.3, 1}
	if *fvLakeReport {
		backs, degs = []float64{0.5, 2, 4, 8, 13}, []float64{0, 90, 180, 270}
		yaws, powers = []float64{-0.6, 0, 0.6}, []float64{0, 0.5, 1}
	}
	for _, back := range backs {
		var spots []fvSpot
		for _, deg := range degs {
			x, z := w.PointAt(deg, -back)
			spots = append(spots, fvSpot{name: fmt.Sprintf("%v°", deg), x: x, z: z, yawOff: math.Atan2(w.Lake.CenterX-x, w.Lake.CenterZ-z)})
		}
		g := fvGrid{
			cfg: cfg, spots: spots, yaws: yaws, powers: powers, species: species,
			methods: []gamedata.Method{gamedata.MethodFloat, gamedata.MethodBottom},
			all:     *fvLakeReport,
		}
		stats := g.run(t)
		fvReport(t, fmt.Sprintf("lake, %v m back", back), spots, stats)
		var all []float64
		for _, st := range stats {
			all = append(all, st.static...)
		}
		sort.Float64s(all)
		t.Logf("lake, %v m back: static-at-shore runs %d, median %.1f s, p90 %.1f s, max %.1f s", back, len(all), fvQuantile(all, 0.5), fvQuantile(all, 0.9), fvQuantile(all, 1))
	}
}

// BenchmarkViewFishDry: View during a fight whose raw point is on land.
func BenchmarkViewFishDry(b *testing.B) {
	lake := testConfig(b)
	data, err := gamedata.Load(gamedatatest.FixtureDir(b, gameDataDir, "flat-channel"))
	if err != nil {
		b.Fatal(err)
	}
	channel, err := NewConfig(data, "channel_flat_01", testTickRate)
	if err != nil {
		b.Fatal(err)
	}
	for _, c := range []struct {
		name            string
		cfg             *Config
		ox, oz, yaw, d  float64
		phi             float64
		how             fishPlacement
		castYaw, castPw float64
	}{
		{"lake, raw in the water", lake, -2, 6, 0, 20, 0.3, placedRaw, 0, 0.5},
		{"lake, 4 m back, fish at the rod", lake, -2, 6, 0, 2, 0.5, placedShore, 0, 0.5},
		{"channel, past the far bank", channel, 0, 8, 0, 40, 0.2, placedShore, 0, 0.5},
		{"channel, into the groyne", channel, -26.5, 8, 0, 6, 0.1, placedSolid, 0, 1},
	} {
		b.Run(c.name, func(b *testing.B) {
			a := NewAngler(c.cfg, NewRNG(1))
			if r := a.Cast(c.ox, c.oz, c.castYaw, c.castPw, gamedata.MethodFloat); r != CastAccepted {
				b.Fatal(r)
			}
			a.phase, a.fight.D, a.fight.Phi = PhaseFighting, c.d, c.phi
			if _, _, how := a.fishOnWater(); how != c.how {
				b.Fatalf("placed %v, want %v", how, c.how)
			}
			var v View
			for i := 0; i < b.N; i++ {
				v = a.View()
			}
			_ = v
		})
	}
}
