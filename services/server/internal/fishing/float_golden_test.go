package fishing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"math"
	"os"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
)

// TestFloatGolden is the M0 evidence of docs/design/phase-6-bottom-fishing.md
// (section 7 step 0): a golden trace of float fishing, recorded from the code
// as it was before bottom fishing was added. Every seed plays the same fixed
// sequence of commands through every branch of the angler (rejected casts,
// cooldown, waiting, offers of all three species, early, hooked, late and
// in-grace strikes, stolen bait, retrieves, fights to every ending, frozen
// fights, abandon). Every tick's View, CastCooldown and Event, and the answer
// to every command, are written as text with exact floats and hashed. A
// change that moves any float cast by one bit fails this test.
//
// The trace also depends on packages/game-data: a deliberate balance change
// regenerates it in the same change, and says so.
//
// Regenerated on 2026-12-14 for the fish shown on the water (PLAN.md
// section 16, "Fight ở nước hẹp (Phase 6)"; fishing/fishview.go): View
// now shows the water point nearest to origin + D·(sin, cos)(yaw + Phi)
// when that point is on land. The total before it,
// 925acf7238244034253e883077ae2d04bb6adadb785e32a5bd8b1370288b35bc (HEAD 50c1cbc),
// was checked to be reproduced exactly by putting the raw point back in View
// (v.FishX, v.FishZ = a.rawFish()); a field-by-field comparison of the full
// traces showed that only fish_x/fish_z changed, only on the 85030 of 1035301 FIGHTING
// states whose raw point was dry, and that every new point is water. The new
// total is bf2b01c4587b117a4691399d35cb37549a0cb3995e10a2634fb348639176837e.
//
// Regenerate (only when a change of float behaviour is intended):
//
//	cd services/server && GEN_FLOAT_GOLDEN=1 go test -count=1 ./internal/fishing -run TestFloatGolden
const (
	floatGoldenPath  = "testdata/float-golden.json"
	floatGoldenSeeds = 64
	// floatGoldenSampleSeeds is how many seeds keep their result lines in
	// the file, to show what changed when a hash differs.
	floatGoldenSampleSeeds = 4
)

type goldenSeed struct {
	Seed     uint32         `json:"seed"`
	Lines    int            `json:"lines"`
	SHA256   string         `json:"sha256"`
	Outcomes map[string]int `json:"outcomes"`
}

type floatGoldenFile struct {
	Comment    string       `json:"comment"`
	Regenerate string       `json:"regenerate"`
	Seeds      int          `json:"seeds"`
	Total      string       `json:"total"`
	Coverage   []string     `json:"coverage"`
	PerSeed    []goldenSeed `json:"perSeed"`
	// Samples holds, for the first seeds, every line that is not a plain
	// tick: commands, their answers and the results.
	Samples map[string][]string `json:"samples"`
}

// goldenRecorder plays one seed and hashes its trace.
type goldenRecorder struct {
	t     *testing.T
	a     *Angler
	in    *RNG // the script's own choices; never the angler's stream
	seed  uint32
	h     hash.Hash
	buf   []byte
	lines int
	tick  int
	// keep: when set, non-tick lines are kept as samples.
	keep    bool
	samples []string
	// cover counts the branches the trace went through.
	cover    map[string]int
	outcomes map[string]int
}

func (g *goldenRecorder) f(v float64) {
	g.buf = strconv.AppendFloat(g.buf, v, 'g', -1, 64)
	g.buf = append(g.buf, ' ')
}

func (g *goldenRecorder) u(v uint64) {
	g.buf = strconv.AppendUint(g.buf, v, 10)
	g.buf = append(g.buf, ' ')
}

func (g *goldenRecorder) b(v bool) {
	if v {
		g.buf = append(g.buf, "1 "...)
	} else {
		g.buf = append(g.buf, "0 "...)
	}
}

func (g *goldenRecorder) flush(sample bool) {
	g.buf = append(g.buf, '\n')
	g.h.Write(g.buf)
	if sample && g.keep {
		g.samples = append(g.samples, strings.TrimSuffix(string(g.buf), "\n"))
	}
	g.lines++
	g.buf = g.buf[:0]
}

// note writes a command or its answer.
func (g *goldenRecorder) note(format string, args ...any) {
	g.buf = append(g.buf, fmt.Sprintf("%d ", g.tick)...)
	g.buf = append(g.buf, fmt.Sprintf(format, args...)...)
	g.flush(true)
}

// view writes every field of View that exists for float fishing, in a fixed
// order. Fields added later are deliberately not part of the trace; the M0
// test of the new code checks them separately.
func (g *goldenRecorder) view(v View) {
	g.buf = append(g.buf, "v "...)
	g.u(uint64(v.Phase))
	g.u(uint64(v.PhaseTicks))
	g.f(v.FloatX)
	g.f(v.FloatZ)
	g.f(v.DragN)
	g.b(v.Reeling)
	g.f(v.FloatDy)
	g.f(v.FloatDx)
	g.f(v.FloatTilt)
	g.f(v.FishX)
	g.f(v.FishZ)
	g.f(v.TensionN)
	g.f(v.BreakN)
	g.f(v.LineOutM)
	g.f(v.SpoolCapacityM)
	g.f(v.SlipSpeedMs)
	g.f(v.ReelSpeedMs)
	g.b(v.Wearing)
	g.b(v.Exhausted)
	g.b(v.Thrashing)
}

func (g *goldenRecorder) event(ev Event, how string) {
	if ev.Kind != EventResult {
		return
	}
	r := ev.Result
	g.note("%s result %s %q %d %s %d", how, r.Outcome, r.SpeciesID, r.WeightG, r.BreakCause, r.FightTicks)
	g.outcomes[r.Outcome.String()]++
	g.cover["outcome:"+r.Outcome.String()]++
	if r.Outcome == OutcomeHookLost && r.FightTicks >= g.a.cfg.MaxFightTicks() {
		g.cover["outcome:HOOK_LOST:timeout"]++
	}
	if r.Outcome == OutcomeLineBreak {
		g.cover["break:"+r.BreakCause.String()]++
	}
}

// step runs one Tick and records the tick line.
func (g *goldenRecorder) step() Event {
	g.tick++
	ev := g.a.Tick()
	g.buf = strconv.AppendInt(g.buf, int64(g.tick), 10)
	g.buf = append(g.buf, " t "...)
	g.u(uint64(ev.Kind))
	g.u(uint64(g.a.CastCooldown()))
	g.b(g.a.Frozen())
	g.view(g.a.View())
	g.flush(false)
	g.event(ev, "tick")
	return ev
}

func (g *goldenRecorder) cast(x, z, yaw, power float64) CastResult {
	r := g.a.Cast(x, z, yaw, power, gamedata.MethodFloat)
	g.note("cast %s %s %s %s -> %d", fs(x), fs(z), fs(yaw), fs(power), r)
	g.cover[fmt.Sprintf("cast:%d", r)]++
	return r
}

func (g *goldenRecorder) offer(id string, w float64) bool {
	ok := g.a.OfferBite(id, w)
	g.note("offer %q %s -> %v", id, fs(w), ok)
	if ok {
		g.cover["offer:"+id]++
	} else {
		g.cover["offer:refused"]++
	}
	return ok
}

func (g *goldenRecorder) strike()                     { g.note("strike"); g.a.Strike() }
func (g *goldenRecorder) retrieve()                   { g.note("retrieve"); g.a.Retrieve() }
func (g *goldenRecorder) reel(on bool)                { g.note("reel %v", on); g.a.SetReeling(on) }
func (g *goldenRecorder) drag(steps int)              { g.note("drag %d", steps); g.a.AdjustDrag(steps) }
func (g *goldenRecorder) freeze(frozen bool)          { g.note("frozen %v", frozen); g.a.SetFrozen(frozen) }
func (g *goldenRecorder) abandon()                    { g.note("abandon"); g.event(g.a.Abandon(), "abandon") }
func (g *goldenRecorder) pick(lo, hi float64) float64 { return lo + (hi-lo)*g.in.Float64() }

func fs(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// The angler's origin for the golden trace: the south bank, facing the lake.
const goldenX, goldenZ = -2.0, 6.0

// stepUntil ticks until done holds or the cast ends; it reports whether the
// cast ended.
func (g *goldenRecorder) stepUntil(done func() bool) bool {
	for i := 0; i < 40*60*testTickRate; i++ {
		if done() {
			return false
		}
		if g.step().Kind == EventResult {
			return true
		}
	}
	g.t.Fatalf("seed %d: stuck in %v", g.seed, g.a.phase)
	return true
}

// newCast waits out the cooldown (trying once too soon) and casts until a
// cast is accepted, then ticks to the waiting float and waits a little.
func (g *goldenRecorder) newCast() {
	if g.a.CastCooldown() > 0 {
		g.cast(goldenX, goldenZ, 0, 0.5) // TooSoon
	}
	for g.a.CastCooldown() > 0 {
		g.step()
	}
	if g.cast(goldenX, goldenZ, g.pick(-0.6, 0.6), g.pick(-0.1, 1.1)) != CastAccepted {
		g.cast(goldenX, goldenZ, 0, 0.5)
	}
	g.stepUntil(func() bool { return g.a.phase == PhaseWaiting })
	for n := int(g.pick(0, 40)); n > 0; n-- {
		g.step()
	}
}

type goldenPlan int

const (
	gpEarly goldenPlan = iota
	gpLate
	gpGrace
	gpStolen
	gpRetrieveBite
	gpStrikeAndRetrieve
	gpCareful
	gpHaul
	gpSlack
	gpAbandon
	gpFrozen
	gpCount
)

// fight plays a hooked fish with one policy until it ends.
func (g *goldenRecorder) fight(plan goldenPlan) {
	rest := 0
	reeling := false
	setReel := func(on bool) {
		if on != reeling {
			g.reel(on)
			reeling = on
		}
	}
	// Reeling is false at the start of every cast.
	g.drag(int(g.pick(-4, 5)))
	slackUntimed := g.seed%16 == 0 // a few seeds let the fight run into limits.maxFightS
	for n := 0; g.a.phase == PhaseFighting; n++ {
		v := g.a.View()
		switch {
		case plan == gpHaul:
			g.drag(g.a.cfg.MaxDragSteps())
			setReel(true)
		case plan == gpSlack && (slackUntimed || n < 900):
			if n == 0 {
				g.drag(-1 << 40) // clamped
			}
			setReel(false)
		default: // careful
			if v.Wearing {
				rest = testTickRate / 3
			} else if rest > 0 {
				rest--
			}
			setReel(rest == 0)
		}
		if plan == gpAbandon && n == 45 {
			g.abandon()
			return
		}
		if plan == gpFrozen {
			switch n {
			case 30:
				g.freeze(true)
			case 40:
				// Commands while frozen.
				g.drag(2)
				g.strike()
				g.retrieve()
			case 90:
				g.freeze(false)
			}
		}
		if n > 40*60*testTickRate {
			g.t.Fatalf("seed %d: fight never ended", g.seed)
		}
		g.step()
	}
}

// play runs one cast with a bite of the given species and plan.
func (g *goldenRecorder) play(speciesID string, weight float64, plan goldenPlan) {
	g.newCast()
	if !g.offer(speciesID, weight) {
		g.t.Fatalf("seed %d: offer refused", g.seed)
	}
	g.offer(speciesID, weight) // refused: already biting
	s := &g.a.script
	grace := g.a.cfg.fishing.StrikeGraceS
	switch plan {
	case gpEarly:
		g.strike()
		g.step()
		g.cover["verdict:early"]++
	case gpLate:
		if !g.stepUntil(func() bool { return g.a.biteTime() > s.WindowEnd+grace }) {
			g.strike()
			g.step()
			g.cover["verdict:late"]++
		}
	case gpGrace:
		if !g.stepUntil(func() bool { return g.a.biteTime() > s.WindowEnd }) {
			if g.a.biteTime() <= s.WindowEnd+grace {
				g.cover["verdict:grace"]++
			}
			g.strike()
			g.step()
			if g.a.phase == PhaseFighting {
				g.fight(gpCareful)
			}
		}
	case gpStolen:
		// Freezing does nothing outside a fight.
		g.freeze(true)
		g.stepUntil(func() bool { return false })
		g.freeze(false)
	case gpRetrieveBite:
		for i := 0; i < 5 && g.a.phase == PhaseBiting; i++ {
			g.step()
		}
		if g.a.phase == PhaseBiting {
			g.retrieve()
			g.step()
		}
	default:
		if g.stepUntil(func() bool { return g.a.biteTime() >= s.WindowStart }) {
			return
		}
		g.strike()
		if plan == gpStrikeAndRetrieve {
			g.retrieve()
		}
		g.step()
		if g.a.phase == PhaseFighting {
			g.cover["verdict:hooked"]++
			if plan == gpStrikeAndRetrieve {
				plan = gpCareful
			}
			g.fight(plan)
		}
	}
	if g.a.phase != PhaseIdle {
		g.t.Fatalf("seed %d plan %d: cast did not end (%v)", g.seed, plan, g.a.phase)
	}
}

// playSeed runs the whole fixed script for one seed.
func (g *goldenRecorder) playSeed() {
	cfg := g.a.cfg
	nan, inf := math.NaN(), math.Inf(1)

	// Commands that do not apply to an idle angler.
	g.reel(true)
	g.drag(3)
	g.strike()
	g.retrieve()
	g.offer(cfg.species[0].ID, 1)
	g.step()
	g.abandon()

	// Rejected casts.
	g.cast(goldenX, goldenZ, math.Pi, 1) // onto the bank
	g.cast(goldenX, -3, 0, 0)            // too short to reach the water
	g.cast(nan, goldenZ, 0, 0.5)         // invalid
	g.cast(goldenX, goldenZ, inf, 0.5)   // invalid
	g.cast(goldenX, goldenZ, 1e17, 1)    // huge yaw: lands somewhere
	if g.a.phase != PhaseIdle {
		g.retrieve()
		g.step()
	}

	// Retrieve while casting; an offer to a float in the air.
	g.newCastNoWait()
	g.offer(cfg.species[1].ID, 2)
	g.step()
	g.cast(goldenX, goldenZ, 0, 0.5) // already fishing
	g.retrieve()
	g.step()

	// Wait a long time, offers that are refused, then retrieve.
	g.newCast()
	g.cast(goldenX, goldenZ, 0, 0.5) // already fishing
	g.offer("pike", 3)               // not a species of the zone
	g.offer(cfg.species[0].ID, nan)  // not finite
	g.offer(cfg.species[0].ID, -inf) // not finite
	for i := 0; i < 300; i++ {
		g.step()
	}
	g.reel(true) // reeling while waiting
	g.step()
	g.retrieve()
	g.step()

	// Every plan with every species, the species order turning with the
	// seed.
	n := len(cfg.species)
	for k := 0; k < n; k++ {
		sp := cfg.species[(int(g.seed)+k)%n]
		for plan := goldenPlan(0); plan < gpCount; plan++ {
			w := g.pick(sp.WeightKg[0], sp.WeightKg[1])
			switch (int(plan) + k) % 7 {
			case 0:
				w = sp.WeightKg[0] / 10 // clamped up
			case 1:
				w = sp.WeightKg[1] * 10 // clamped down
			}
			g.play(sp.ID, w, plan)
		}
	}
	// The trailing cooldown.
	for g.a.CastCooldown() > 0 {
		g.step()
	}
}

// newCastNoWait casts without ticking.
func (g *goldenRecorder) newCastNoWait() {
	for g.a.CastCooldown() > 0 {
		g.step()
	}
	if g.cast(goldenX, goldenZ, 0, 0.5) != CastAccepted {
		g.t.Fatalf("seed %d: plain cast rejected", g.seed)
	}
	g.step()
}

// goldenPath is the golden file of the data the test runs on: the real data,
// or the fixtures of -data.fixture (testdata/float-golden.<fixtures>.json,
// docs/design/phase-6-snakehead.md section 3), each with its own trace.
func goldenPath() string {
	if f := gamedatatest.Fixtures(); f != "" {
		return "testdata/float-golden." + strings.ReplaceAll(f, ",", "+") + ".json"
	}
	return floatGoldenPath
}

// goldenRegenerate is the command that regenerates goldenPath.
func goldenRegenerate() string {
	cmd := "cd services/server && GEN_FLOAT_GOLDEN=1 go test -count=1 ./internal/fishing -run TestFloatGolden"
	if f := gamedatatest.Fixtures(); f != "" {
		cmd += " -data.fixture=" + f
	}
	return cmd
}

func runFloatGolden(t *testing.T) floatGoldenFile {
	cfg := testConfig(t)
	comment := "Golden trace of float fishing at the Angler level (M0 of docs/design/phase-6-bottom-fishing.md). " +
		"Recorded from the code before bottom fishing; regenerated 2026-12-14 for the fish shown on the water (fishing/fishview.go), " +
		"whose previous total 925acf7238244034253e883077ae2d04bb6adadb785e32a5bd8b1370288b35bc was reproduced exactly with the raw point in View. " +
		"Do not regenerate to make a failure go away: a mismatch means float fishing changed."
	if f := gamedatatest.Fixtures(); f != "" {
		comment = "Golden trace of float fishing at the Angler level on the game data with fixture(s) " + f + " applied " +
			"(docs/design/phase-6-snakehead.md section 3: the second golden, recorded once the snakehead numbers were settled). " +
			"Do not regenerate to make a failure go away: a mismatch means float fishing on this data changed."
	}
	out := floatGoldenFile{
		Comment:    comment,
		Regenerate: goldenRegenerate(),
		Seeds:      floatGoldenSeeds,
		Samples:    map[string][]string{},
	}
	total := sha256.New()
	cover := map[string]int{}
	for seed := uint32(1); seed <= floatGoldenSeeds; seed++ {
		g := &goldenRecorder{
			t: t, a: NewAngler(cfg, NewRNG(seed)), in: NewRNG(seed ^ 0x9e3779b9), seed: seed,
			h: sha256.New(), keep: seed <= floatGoldenSampleSeeds,
			cover: cover, outcomes: map[string]int{},
		}
		g.playSeed()
		sum := hex.EncodeToString(g.h.Sum(nil))
		total.Write([]byte(sum))
		out.PerSeed = append(out.PerSeed, goldenSeed{Seed: seed, Lines: g.lines, SHA256: sum, Outcomes: g.outcomes})
		if g.keep {
			out.Samples[fmt.Sprintf("seed%d", seed)] = g.samples
		}
	}
	out.Total = hex.EncodeToString(total.Sum(nil))
	for k := range cover {
		out.Coverage = append(out.Coverage, k)
	}
	sort.Strings(out.Coverage)
	return out
}

func TestFloatGolden(t *testing.T) {
	got := runFloatGolden(t)

	// The script must keep reaching every branch it was written for.
	for _, want := range []string{
		"cast:0", "cast:1", "cast:2", "cast:3", "cast:4",
		"offer:refused", "offer:tilapia", "offer:common_carp", "offer:grass_carp",
		"verdict:early", "verdict:late", "verdict:grace", "verdict:hooked",
		"outcome:LANDED", "outcome:LINE_BREAK", "outcome:HOOK_LOST", "outcome:MISS_EARLY",
		"outcome:MISS_LATE", "outcome:BAIT_STOLEN", "outcome:RETRIEVED", "outcome:ABANDONED",
		"outcome:HOOK_LOST:timeout", "break:overload", "break:worn", "break:spool",
	} {
		found := false
		for _, c := range got.Coverage {
			found = found || c == want
		}
		if !found {
			t.Errorf("the golden script never reached %s (reached %v)", want, got.Coverage)
		}
	}

	// On a fixture whose lake has the snakehead, its plunge must be reached.
	if gamedatatest.Fixtures() != "" && slices.Contains(loadData(t).Zones[testZone].Fishing.Species, "snakehead") {
		if !slices.Contains(got.Coverage, "offer:snakehead") {
			t.Errorf("the golden script never offered a snakehead on fixture %s (reached %v)", gamedatatest.Fixtures(), got.Coverage)
		}
	}

	if os.Getenv("GEN_FLOAT_GOLDEN") == "1" {
		raw, err := json.MarshalIndent(got, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath(), append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s: total %s", goldenPath(), got.Total)
		return
	}

	raw, err := os.ReadFile(goldenPath())
	if err != nil {
		t.Fatalf("read %s: %v (generate with %s)", goldenPath(), err, goldenRegenerate())
	}
	var want floatGoldenFile
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("parse %s: %v", goldenPath(), err)
	}
	if got.Total == want.Total && want.Seeds == floatGoldenSeeds {
		return
	}
	t.Errorf("float fishing no longer matches the golden trace recorded before bottom fishing (%s)", goldenPath())
	t.Errorf("total sha256 %s, golden %s", got.Total, want.Total)
	bad := 0
	for i := range got.PerSeed {
		if i >= len(want.PerSeed) {
			break
		}
		g, w := got.PerSeed[i], want.PerSeed[i]
		if g.SHA256 != w.SHA256 {
			bad++
			if bad <= 5 {
				t.Errorf("seed %d: %d lines (golden %d), outcomes %v (golden %v)", g.Seed, g.Lines, w.Lines, g.Outcomes, w.Outcomes)
			}
		}
	}
	t.Errorf("%d of %d seeds differ", bad, len(got.PerSeed))
	for name, lines := range want.Samples {
		gl := got.Samples[name]
		if reflect.DeepEqual(gl, lines) {
			continue
		}
		for j := 0; j < len(lines) || j < len(gl); j++ {
			var a, b string
			if j < len(gl) {
				a = gl[j]
			}
			if j < len(lines) {
				b = lines[j]
			}
			if a != b {
				t.Errorf("%s: first differing command or result line %d:\n  got    %s\n  golden %s", name, j, a, b)
				break
			}
		}
	}
	t.Error("if the change of float behaviour is intended and reviewed, regenerate: " + want.Regenerate)
}
