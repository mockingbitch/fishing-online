package session

import (
	"context"
	"log/slog"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ufj/server/internal/fish"
	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
)

// Tests of the fish AI inside a session: when a bait is in the pond, who is
// sent which surface sign, and that what one player does cannot touch
// another player's bite (design rules B8, S3-S5, G1; targets T18, T20-T22,
// T24).

func (g *rig) phase(i int) ufjv1.FishingPhase { return g.state(0, i).GetPhase() }

// toWaiting casts for player i and ticks until the float has landed.
func (g *rig) toWaiting(i int) {
	g.t.Helper()
	g.cast(i)
	g.tickUntil("float landing", 100, func([]received) bool {
		return g.phase(i) == ufjv1.FishingPhase_FISHING_PHASE_WAITING
	})
}

func TestBaitIsInThePondExactlyWhileTheFloatIsOnTheWater(t *testing.T) {
	g := newRig(t, 30, 1)
	id := g.ids[0]
	pond := g.r.pond
	if pond.HasBait(id) || pond.FishCount() != 0 {
		t.Fatal("a pond without a cast has a bait or fish")
	}
	// In the air: no bait yet, no fish.
	g.cast(0)
	for g.tick(); g.phase(0) == ufjv1.FishingPhase_FISHING_PHASE_CASTING; g.tick() {
		if pond.HasBait(id) || pond.FishCount() != 0 {
			t.Fatalf("tick %d: bait or fish while the float is in the air", g.r.tick)
		}
	}
	// Landed (this very tick): the bait is in, with fish around it.
	if g.phase(0) != ufjv1.FishingPhase_FISHING_PHASE_WAITING || !pond.HasBait(id) || pond.FishCount() == 0 {
		t.Fatalf("on landing: phase %v, bait %v, %d fish", g.phase(0), pond.HasBait(id), pond.FishCount())
	}
	// A plain retrieve takes it out in the tick of the result, and the fish
	// are gone within one AI step.
	g.fish(0, FishCommand{Kind: FishRetrieve})
	if findResult(g.tick(), id) == nil || pond.HasBait(id) {
		t.Fatal("retrieve: no result, or the bait is still in the pond")
	}
	for i := 0; i < g.r.aiEveryTicks; i++ {
		g.tick()
	}
	if pond.FishCount() != 0 {
		t.Fatalf("%d fish left one AI step after the only bait was retrieved", pond.FishCount())
	}

	// Through a bite: in the pond while waiting and biting, out as soon as
	// the bite ends by a hook.
	for pond.HasBait(id) || g.r.players[0].angler.CastCooldown() > 0 {
		g.tick()
	}
	g.toBite(0)
	if !pond.HasBait(id) {
		t.Fatal("no bait in the pond during the bite")
	}
	for !reactiveStrike(g.state(0, 0)) {
		g.tick()
		if !pond.HasBait(id) {
			t.Fatal("the bait left the pond during the bite")
		}
	}
	g.fish(0, FishCommand{Kind: FishStrike})
	g.tick()
	if g.phase(0) != ufjv1.FishingPhase_FISHING_PHASE_FIGHTING || pond.HasBait(id) {
		t.Fatalf("after hooking: phase %v, bait in pond %v (want fighting, no bait)", g.phase(0), pond.HasBait(id))
	}
	// The pond steps on its own beat: fishAi.stepHz times a second.
	if want := g.r.tick * uint64(loadData(t).Fishing.FishAI.StepHz) / TickRateHz; pond.Counters.Steps != want {
		t.Fatalf("the pond stepped %d times in %d ticks, want %d", pond.Counters.Steps, g.r.tick, want)
	}
}

// T22 (S5): a player leaves with a float on the water, during a bite, and
// during a fight. The bait and the fish go; the only result is the
// abandoned cast (Phase 4: RETRIEVED, or ABANDONED for a hooked fish).
func TestLeavingTakesTheBaitOut(t *testing.T) {
	for _, when := range []string{"waiting", "biting", "fighting"} {
		t.Run(when, func(t *testing.T) {
			g := newRig(t, 31, 2)
			switch when {
			case "waiting":
				g.toWaiting(0)
				for i := 0; i < 300; i++ { // let fish lock onto the bait
					g.tick()
					if g.phase(0) != ufjv1.FishingPhase_FISHING_PHASE_WAITING {
						t.Skip("a bite started before the leave; covered by the biting case")
					}
				}
			case "biting":
				g.toBite(0)
			case "fighting":
				g.hook(0)
			}
			mark := len(g.got[1])
			g.r.leave(g.ids[0], ReasonLeft)
			if g.r.pond.HasBait(g.ids[0]) || g.r.pond.BaitCount() != 0 {
				t.Fatal("the bait of a player who left is still in the pond")
			}
			for i := 0; i < g.r.aiEveryTicks; i++ {
				g.r.step()
			}
			g.collect()
			if n := g.r.pond.FishCount(); n != 0 {
				t.Fatalf("%d orphan fish one AI step after the only angler left", n)
			}
			for _, m := range g.got[1][mark:] {
				if m.msg.GetBiteSignal() != nil {
					t.Fatalf("a player who left produced %v", m.msg)
				}
				// Leaving abandons the cast: the one result it has.
				if r := m.msg.GetFishingResult(); r != nil && r.GetOutcome() != ufjv1.FishingResult_OUTCOME_RETRIEVED &&
					r.GetOutcome() != ufjv1.FishingResult_OUTCOME_ABANDONED {
					t.Fatalf("a player who left produced %v", m.msg)
				}
			}
			// The lake goes on: the other player can fish.
			g.r.fish(g.ids[1], FishCommand{Kind: FishCast, Yaw: 0, Power: 0.5})
			for i := 0; i < 60; i++ {
				g.r.step()
			}
			if !g.r.pond.HasBait(g.ids[1]) {
				t.Fatal("the remaining player could not put a bait in the pond")
			}
		})
	}
}

// T18 (B8): once a bite has begun, nothing another player does changes it:
// landing a float next to it, retrieving, striking at nothing, leaving.
func TestABiteCannotBeDisturbedByOthers(t *testing.T) {
	// play runs the same game twice; in one the second player makes a
	// nuisance of themselves for the whole length of the first one's bite.
	play := func(disturb bool) (poses [][3]float32, result *ufjv1.FishingResult, biteTicks int) {
		g := newRig(t, 33, 2)
		g.toBite(0)
		for tick := 0; ; tick++ {
			fs := g.state(0, 0)
			if fs.GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_BITING {
				poses = append(poses, [3]float32{fs.GetFloatDy(), fs.GetFloatDx(), fs.GetFloatTilt()})
				biteTicks++
			}
			if disturb && len(g.ids) > 1 {
				switch tick {
				case 0, 40:
					g.cast(1) // lands 27 ticks later, 4 m from the bite
				case 30, 75:
					g.fish(1, FishCommand{Kind: FishRetrieve})
				case 35:
					g.fish(1, FishCommand{Kind: FishStrike})
				case 80:
					g.r.leave(g.ids[1], ReasonGone)
				}
			}
			// Player 0 strikes late in the signal, by the float alone.
			if fs.GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_BITING && reactiveStrike(fs) && tick >= 85 {
				g.fish(0, FishCommand{Kind: FishStrike})
			}
			if fs.GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_FIGHTING {
				return poses, g.fight(0, planCareful), biteTicks
			}
			if res := findResult(g.tick(), g.ids[0]); res != nil {
				return poses, res, biteTicks
			}
		}
	}
	quietPoses, quietResult, quietTicks := play(false)
	noisyPoses, noisyResult, noisyTicks := play(true)
	if quietTicks < 60 {
		t.Fatalf("the bite lasted only %d ticks; the disturbances did not all happen during it", quietTicks)
	}
	if !reflect.DeepEqual(quietPoses, noisyPoses) || quietTicks != noisyTicks {
		t.Fatalf("the float moved differently when another player interfered (%d vs %d ticks of bite)", quietTicks, noisyTicks)
	}
	if quietResult.GetOutcome() != noisyResult.GetOutcome() || quietResult.GetSpeciesId() != noisyResult.GetSpeciesId() ||
		quietResult.GetWeightG() != noisyResult.GetWeightG() || quietResult.GetFightTicks() != noisyResult.GetFightTicks() {
		t.Fatalf("the result changed: alone %v, disturbed %v", quietResult, noisyResult)
	}
}

// T21 (S4): a fight does not touch the lake. Whatever the fighting player
// does, the fish around a neighbour's bait are the same.
func TestAFightDoesNotAffectTheLake(t *testing.T) {
	trace := func(plan fightPlan) (counts []int, neighbour []ufjv1.FishingPhase) {
		g := newRig(t, 34, 2)
		g.toWaiting(1)
		g.hook(0)
		rest, reeling := 0, false
		for tick := 0; tick < 150; tick++ {
			fs := g.state(0, 0)
			if fs == nil {
				break
			}
			want, drag := false, int32(0)
			if plan == planCareful {
				if fs.GetWearing() {
					rest = TickRateHz / 3
				} else if rest > 0 {
					rest--
				}
				want = rest == 0
			} else {
				drag = -maxDragSteps
			}
			if want != reeling || drag != 0 {
				g.fish(0, FishCommand{Kind: FishReel, Reeling: want, DragSteps: drag})
				reeling = want
			}
			g.tick()
			counts = append(counts, g.r.pond.FishCount())
			neighbour = append(neighbour, g.phase(1))
		}
		return counts, neighbour
	}
	carefulCounts, carefulNeighbour := trace(planCareful)
	slackCounts, slackNeighbour := trace(planGiveSlack)
	n := min(len(carefulCounts), len(slackCounts))
	if n < 60 {
		t.Fatalf("the fights overlapped for only %d ticks", n)
	}
	if !reflect.DeepEqual(carefulCounts[:n], slackCounts[:n]) || !reflect.DeepEqual(carefulNeighbour[:n], slackNeighbour[:n]) {
		t.Fatal("how a fight was played changed the fish of the lake or the neighbour's cast")
	}
	if carefulCounts[0] == 0 {
		t.Fatal("test bug: no fish around the neighbour's bait")
	}
}

// place moves a player to a point of the bank; the tests about who sees
// what need players farther apart than the spawn points are.
func (g *rig) place(i int, x, z float64) {
	g.r.players[i].state.X, g.r.players[i].state.Z = x, z
}

// T24 (G1): a surface sign is sent to the players closer than viewM to it
// and to nobody else. Player 0 fishes at the south bank; player 1 stands on
// the north bank, more than 100 m away.
func TestSurfaceSignsGoOnlyToThoseWhoCanSeeThem(t *testing.T) {
	g := newRig(t, 35, 3)
	view := g.r.viewM
	north := g.r.zone.World.Lake.CenterZ + g.r.zone.World.Lake.RadiusZ + 2
	g.place(1, 0, north)
	g.toWaiting(0)
	floatX, floatZ := float64(g.state(0, 0).GetFloatX()), float64(g.state(0, 0).GetFloatZ())
	if math.Hypot(floatX-0, floatZ-north) < view+14 {
		t.Fatalf("test bug: the far player is within sight of the bait's disc")
	}

	type seen struct{ near, far, all int }
	counts := make([]seen, 3)
	nearBait := 0
	for tick := 0; tick < 240*TickRateHz; tick++ {
		marks := []int{len(g.got[0]), len(g.got[1]), len(g.got[2])}
		g.r.step()
		g.collect()
		for i := range g.ids {
			player := g.r.players[i].state
			for _, m := range g.got[i][marks[i]:] {
				s := m.msg.GetSurfaceSign()
				if s == nil {
					continue
				}
				d := math.Hypot(float64(s.GetX())-player.X, float64(s.GetZ())-player.Z)
				own := g.r.players[i]
				byOwnFloat := own.floatOut && math.Hypot(float64(s.GetX())-own.floatX, float64(s.GetZ())-own.floatZ) < g.r.floatViewM+1e-3
				if d >= view && !byOwnFloat {
					t.Fatalf("player %d was sent a sign %.1f m away (view %.0f m) that is not by their own float: %v", i, d, view, s)
				}
				if s.GetTick() != g.r.tick || s.GetKind() == ufjv1.SurfaceSign_KIND_UNSPECIFIED || s.GetIntensity() <= 0 || s.GetIntensity() > 1 {
					t.Fatalf("bad sign at tick %d: %v", g.r.tick, s)
				}
				counts[i].all++
				if i == 0 && math.Hypot(float64(s.GetX())-floatX, float64(s.GetZ())-floatZ) < 14 {
					nearBait++
				}
			}
			// Order: the signs of a tick come before its snapshot.
			sawSnapshot := false
			for _, m := range g.got[i][marks[i]:] {
				if m.msg.GetSnapshot() != nil {
					sawSnapshot = true
				} else if m.msg.GetSurfaceSign() != nil && sawSnapshot {
					t.Fatalf("player %d got a sign after the snapshot of tick %d", i, g.r.tick)
				}
			}
		}
		// Keep player 0 fishing: recast after every bite.
		if g.state(0, 0) == nil && g.r.players[0].angler.CastCooldown() == 0 {
			g.cast(0)
		}
	}
	if counts[0].all < 5 || nearBait == 0 {
		t.Fatalf("the fishing player saw %d signs, %d of them near the bait; the test saw too little", counts[0].all, nearBait)
	}
	if counts[1].all == 0 {
		t.Fatal("the player on the far bank saw no sign at all in four minutes (ambient signs should reach them)")
	}
	// Players 0 and 2 stand 4 m apart: they see the same water.
	if counts[2].all < counts[0].all/2 {
		t.Fatalf("the neighbour saw %d signs, the angler %d", counts[2].all, counts[0].all)
	}
	// Nothing but position, kind, intensity and tick is in a sign.
	fields := (&ufjv1.SurfaceSign{}).ProtoReflect().Descriptor().Fields()
	var names []string
	for i := 0; i < fields.Len(); i++ {
		names = append(names, string(fields.Get(i).Name()))
	}
	if strings.Join(names, ",") != "x,z,kind,intensity,tick" {
		t.Fatalf("SurfaceSign carries %v; it may carry only x, z, kind, intensity, tick", names)
	}
}

// TestSpeciesStaysHiddenUntilTheResult now that fish are real: neither the
// bite offer nor a sign names the species.
func TestBiteOfferRevealsNothing(t *testing.T) {
	g := newRig(t, 36, 2)
	g.toBite(0)
	for i := 0; i < 20; i++ {
		g.tick()
	}
	checkVisibility(t, g)
	for player := range g.ids {
		for _, m := range g.got[player] {
			if b := m.msg.GetBiteSignal(); b != nil && len(m.raw) > 16 {
				t.Fatalf("a BiteSignal of %d bytes: %v", len(m.raw), b)
			}
		}
	}
}

// A bite the angler cannot take is handed back to the pond, counted, and
// produces no BiteSignal.
func TestRefusedBiteOfferIsReleased(t *testing.T) {
	g := newRig(t, 37, 1)
	g.toWaiting(0)
	// The angler is swapped for one that refuses everything.
	stub := &stubAngler{view: fishing.View{Phase: fishing.PhaseWaiting, FloatX: -14, FloatZ: 23.5, Method: gamedata.MethodFloat}}
	g.r.players[0].angler = stub
	for i := 0; i < 200*TickRateHz && g.r.counters.bitesRefused == 0; i++ {
		for _, m := range g.tick() {
			if m.msg.GetBiteSignal() != nil {
				t.Fatal("a refused bite was announced")
			}
		}
	}
	if g.r.counters.bitesRefused == 0 {
		t.Fatal("no bite was offered in 200 s at the bay")
	}
	if !g.r.pond.HasBait(g.ids[0]) {
		t.Fatal("the bait left the pond because a bite was refused")
	}
}

func TestManagerRejectsTickRateTheFishAICannotKeep(t *testing.T) {
	data := loadData(t)
	data.Fishing.FishAI.StepHz = 4 // 30 Hz is not a whole multiple of 4
	_, err := NewManager(context.Background(), data, DefaultConfig(), quietLogger)
	if err == nil || !strings.Contains(err.Error(), "fishAi.stepHz") {
		t.Fatalf("err = %v, want a fishAi.stepHz error", err)
	}
}

// The per-tick bound on signs.
func TestSignsPerTickAreBounded(t *testing.T) {
	g := newRig(t, 38, 1)
	many := make([]fish.Sign, MaxSignsPerTick+10)
	for i := range many {
		many[i] = fish.Sign{X: -14, Z: 10, Kind: fish.SignDimples, Intensity: 0.6}
	}
	g.r.addSigns(many)
	before := len(g.got[0])
	g.r.sendSigns()
	g.collect()
	if got := len(g.got[0]) - before; got != MaxSignsPerTick || g.r.counters.signsCut != 10 {
		t.Fatalf("%d signs sent, %d counted as cut; want %d and 10", got, g.r.counters.signsCut, MaxSignsPerTick)
	}
	// A sign that cannot go on the wire is dropped, not sent as NaN.
	g.r.addSigns([]fish.Sign{{X: math.NaN(), Z: 10, Kind: fish.SignSwirl, Intensity: 1}, {X: -14, Z: 10, Kind: fish.SignKind(9), Intensity: 1}})
	before = len(g.got[0])
	g.r.sendSigns()
	g.collect()
	if len(g.got[0]) != before {
		t.Fatal("a sign with a NaN or an unknown kind was sent")
	}
}

// BenchmarkTickEightWaiting measures a tick with every seat of the lake
// waiting for a bite at a different spot, the fish AI's busiest state
// (design target T36). One tick in fifteen is an AI step; "worst-ns" is the
// slowest single tick, which is one of those.
func BenchmarkTickEightWaiting(b *testing.B) { benchmarkWaiting(b, 8) }

// BenchmarkTickTwentyFourWaiting is the projection for a service pond.
func BenchmarkTickTwentyFourWaiting(b *testing.B) { benchmarkWaiting(b, 24) }

func benchmarkWaiting(b *testing.B, players int) {
	data, err := gamedata.Load(gameDataDir)
	if err != nil {
		b.Fatal(err)
	}
	cfg := DefaultConfig() // production streams
	zone := *data.Zones[lakeID]
	zone.MaxPlayers = players
	for len(zone.World.SpawnPoints) < players {
		zone.World.SpawnPoints = append(zone.World.SpawnPoints, zone.World.SpawnPoints[0])
	}
	fishCfg, err := fishing.NewConfig(data, lakeID, cfg.TickRateHz)
	if err != nil {
		b.Fatal(err)
	}
	r := roomForTest(b, data, &zone, fishCfg, mustPond(data), cfg)
	peers := make([]*Peer, players)
	for i := range peers {
		peers[i] = NewPeer(4096)
		if _, _, _, ok := r.join(joinReq("Bench"), peers[i]); !ok {
			b.Fatal("join failed")
		}
	}
	// Spread the players around the lake, each facing the water.
	for i, p := range r.players {
		deg := 360 * float64(i) / float64(players)
		p.state.X, p.state.Z = zone.World.PointAt(deg, -1)
	}
	clear := func() {
		for _, p := range peers {
			for len(p.Out()) > 0 {
				<-p.Out()
			}
		}
	}
	// allWaiting brings every player back to waiting with a float out.
	allWaiting := func() {
		for guard := 0; ; guard++ {
			if guard > 20000 {
				b.Fatal("the players could not all be brought to waiting within 20000 ticks")
			}
			done := true
			for _, p := range r.players {
				switch p.angler.View().Phase {
				case fishing.PhaseWaiting:
				case fishing.PhaseIdle:
					done = false
					if p.angler.CastCooldown() == 0 {
						// Toward the lake centre: yaw is measured from +z.
						yaw := math.Atan2(zone.World.Lake.CenterX-p.state.X, zone.World.Lake.CenterZ-p.state.Z)
						r.fish(p.id, FishCommand{Kind: FishCast, Yaw: yaw, Power: 0.5})
					}
				case fishing.PhaseBiting:
					done = false
					r.fish(p.id, FishCommand{Kind: FishRetrieve})
				default:
					done = false
				}
			}
			if done {
				return
			}
			r.step()
			clear()
		}
	}
	allWaiting()
	var worst time.Duration
	fishSum := 0
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		waiting := 0
		for _, p := range r.players {
			if p.angler.View().Phase == fishing.PhaseWaiting {
				waiting++
			}
		}
		if waiting != players {
			b.StopTimer()
			allWaiting()
			b.StartTimer()
		}
		fishSum += r.pond.FishCount()
		start := time.Now()
		r.step()
		if d := time.Since(start); d > worst {
			worst = d
		}
		clear()
	}
	b.ReportMetric(float64(fishSum)/float64(b.N), "fish")
	b.ReportMetric(float64(worst.Nanoseconds()), "worst-ns")
}

// T20 (S3) at the session level: retrieving, or striking at nothing, while
// no fish is at the bait is a plain retrieve. It scares nothing, so no
// startled-fish sign appears, however many carp are around.
func TestPlainRetrieveScaresNothing(t *testing.T) {
	spook := float32(loadData(t).Fishing.FishAI.Signs.SpookIntensity)
	for seed := uint32(40); seed < 70; seed++ {
		for _, how := range []FishKind{FishRetrieve, FishStrike} {
			g := newRig(t, seed, 2)
			g.toWaiting(0)
			for i := 0; i < 90; i++ {
				g.tick()
			}
			if g.phase(0) != ufjv1.FishingPhase_FISHING_PHASE_WAITING {
				continue // a bite began; not the case under test
			}
			mark := len(g.got[0])
			g.fish(0, FishCommand{Kind: how})
			if res := findResult(g.tick(), g.ids[0]); res.GetOutcome() != ufjv1.FishingResult_OUTCOME_RETRIEVED {
				t.Fatalf("seed %d: result %v, want RETRIEVED", seed, res)
			}
			for _, m := range g.got[0][mark:] {
				if s := m.msg.GetSurfaceSign(); s != nil && s.GetIntensity() == spook {
					t.Fatalf("seed %d: a plain retrieve startled a fish: %v", seed, s)
				}
			}
		}
	}
	// The same lake does startle fish when a bite ends, so the check above
	// can fail: over these seeds at least one bite ending shows a swirl.
	seen := false
	for seed := uint32(40); seed < 70 && !seen; seed++ {
		g := newRig(t, seed, 1)
		g.toBite(0)
		mark := len(g.got[0])
		g.fish(0, FishCommand{Kind: FishStrike})
		g.tick()
		for _, m := range g.got[0][mark:] {
			if s := m.msg.GetSurfaceSign(); s != nil && s.GetIntensity() == spook {
				seen = true
			}
		}
	}
	if !seen {
		t.Fatal("no bite ending in 30 seeds startled a fish; the test above proves nothing")
	}
}

// A player sees the signs around their OWN float even when the float is
// farther away than they can otherwise see (a long cast), and never because
// of someone else's float.
func TestSignsAroundTheOwnFloat(t *testing.T) {
	g := newRig(t, 60, 4)
	view, floatView := g.r.viewM, g.r.floatViewM
	if floatView <= 1 || floatView >= view {
		t.Fatalf("test assumes 1 < floatViewM (%v) < viewM (%v)", floatView, view)
	}
	// Player 0 casts as far as the zone allows; player 2 casts short;
	// players 1 and 3 do not fish. Player 3 will still be casting (float in
	// the air) when the signs are sent.
	g.fish(0, FishCommand{Kind: FishCast, Yaw: 0, Power: 1})
	g.fish(2, FishCommand{Kind: FishCast, Yaw: 0, Power: 0})
	g.tickUntil("both floats landing", 100, func([]received) bool {
		return g.phase(0) == ufjv1.FishingPhase_FISHING_PHASE_WAITING && g.phase(2) == ufjv1.FishingPhase_FISHING_PHASE_WAITING
	})
	g.fish(3, FishCommand{Kind: FishCast, Yaw: 0, Power: 1})
	g.tick()
	if g.phase(3) != ufjv1.FishingPhase_FISHING_PHASE_CASTING {
		t.Fatal("test bug: player 3 should have a float in the air")
	}
	me := g.r.players[0]
	fx, fz := float64(g.state(0, 0).GetFloatX()), float64(g.state(0, 0).GetFloatZ())
	// The signs below are placed on the far side of the float, so they are
	// out of sight from the bank as soon as the float itself is.
	if d := math.Hypot(fx-me.state.X, fz-me.state.Z); d < view {
		t.Fatalf("test bug: the longest cast lands %.1f m away; it must be beyond viewM (%v)", d, view)
	}
	// Where player 3's float will land: also a long cast. A point next to
	// it that nobody sees from the bank and that is not by player 0's float.
	air := g.r.players[3].angler.View()
	airX, airZ, found := 0.0, 0.0, false
	for deg := 0.0; deg < 360 && !found; deg += 15 {
		airX = air.FloatX + (floatView-0.5)*math.Cos(deg*math.Pi/180)
		airZ = air.FloatZ + (floatView-0.5)*math.Sin(deg*math.Pi/180)
		found = math.Hypot(airX-fx, airZ-fz) >= floatView+0.5
		for _, p := range g.r.players {
			found = found && math.Hypot(airX-p.state.X, airZ-p.state.Z) >= view+0.5
		}
	}
	if !found {
		t.Fatal("test bug: no point by player 3's landing spot is out of everyone's sight")
	}

	// deliver sends one sign and returns how many frames each player got.
	deliver := func(x, z float64) [4]int {
		g.collect()
		marks := [4]int{len(g.got[0]), len(g.got[1]), len(g.got[2]), len(g.got[3])}
		g.r.addSigns([]fish.Sign{{X: x, Z: z, Kind: fish.SignBubbles, Intensity: 0.6}})
		g.r.sendSigns()
		g.collect()
		var n [4]int
		for i := range n {
			for _, m := range g.got[i][marks[i]:] {
				if m.msg.GetSurfaceSign() != nil {
					n[i]++
				}
			}
		}
		return n
	}
	cases := []struct {
		name string
		x, z float64
		want [4]int
	}{
		// Beyond everyone's sight from the bank; only its owner sees it.
		{"1 m from player 0's far float", fx, fz + 1, [4]int{1, 0, 0, 0}},
		{"just inside floatViewM", fx, fz + floatView - 0.05, [4]int{1, 0, 0, 0}},
		{"exactly floatViewM away (strict)", fx, fz + floatView, [4]int{0, 0, 0, 0}},
		{"1 m outside floatViewM", fx, fz + floatView + 1, [4]int{0, 0, 0, 0}},
		// Where player 3's float will land: it is still in the air.
		{"by the landing point of a float still in the air", airX, airZ, [4]int{0, 0, 0, 0}},
	}
	for _, c := range cases {
		if got := deliver(c.x, c.z); got != c.want {
			t.Errorf("%s: frames per player %v, want %v", c.name, got, c.want)
		}
	}
	// Player 2's short cast: the float is in sight of everyone on the bank
	// AND within floatViewM of its owner. Everyone gets the sign once.
	sx, sz := float64(g.state(0, 2).GetFloatX()), float64(g.state(0, 2).GetFloatZ())
	if got := deliver(sx, sz+1); got != [4]int{1, 1, 1, 1} {
		t.Errorf("a sign next to a near float: frames per player %v, want one each (and one, not two, for its owner)", got)
	}
	// Once the cast is over the float no longer counts.
	g.fish(0, FishCommand{Kind: FishRetrieve})
	g.tick() // the result tick: the float was still out at its start
	g.tick()
	if got := deliver(fx, fz+1); got != [4]int{0, 0, 0, 0} {
		t.Errorf("after the cast ended: frames per player %v, want none", got)
	}
}

// The swirl of a fish that bolts when a far cast's bite ends reaches the
// player who made that cast, although it is beyond what they see from the
// bank, and reaches nobody standing next to them.
func TestOwnBiteEndingIsSeenOnALongCast(t *testing.T) {
	spook := float32(loadData(t).Fishing.FishAI.Signs.SpookIntensity)
	seen := 0
	for seed := uint32(70); seed < 130 && seen < 3; seed++ {
		g := newRig(t, seed, 2)
		g.fish(0, FishCommand{Kind: FishCast, Yaw: 0, Power: 1})
		bitten := false
		for i := 0; i < 240*TickRateHz && !bitten; i++ {
			bitten = findBite(g.tick(), g.ids[0]) != nil
		}
		if !bitten {
			continue
		}
		marks := [2]int{len(g.got[0]), len(g.got[1])}
		g.fish(0, FishCommand{Kind: FishStrike})
		g.tick()
		me, other := g.r.players[0], g.r.players[1]
		for _, m := range g.got[0][marks[0]:] {
			s := m.msg.GetSurfaceSign()
			if s == nil || s.GetIntensity() != spook {
				continue
			}
			fromMe := math.Hypot(float64(s.GetX())-me.state.X, float64(s.GetZ())-me.state.Z)
			fromFloat := math.Hypot(float64(s.GetX())-me.floatX, float64(s.GetZ())-me.floatZ)
			if fromMe < g.r.viewM {
				continue // seen from the bank anyway
			}
			if fromFloat >= g.r.floatViewM {
				t.Fatalf("seed %d: a sign %.1f m from the float and %.1f m from the player was delivered", seed, fromFloat, fromMe)
			}
			seen++
			for _, om := range g.got[1][marks[1]:] {
				if os := om.msg.GetSurfaceSign(); os != nil && os.GetX() == s.GetX() && os.GetZ() == s.GetZ() &&
					math.Hypot(float64(os.GetX())-other.state.X, float64(os.GetZ())-other.state.Z) >= g.r.viewM {
					t.Fatalf("seed %d: the neighbour received the swirl by someone else's float", seed)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("in 60 seeds no startled fish near a far float was shown to its owner")
	}
}

// The float is on the water for the whole cast, the fight included: a sign
// by the float of a player who is playing a fish still reaches that player.
func TestOwnFloatCountsDuringTheFight(t *testing.T) {
	g := newRig(t, 61, 2)
	g.hook(0)
	g.tick()
	me := g.r.players[0]
	if g.phase(0) != ufjv1.FishingPhase_FISHING_PHASE_FIGHTING || !me.floatOut {
		t.Fatalf("phase %v, floatOut %v; want a fight with the float out", g.phase(0), me.floatOut)
	}
	// On the far side of the float: out of sight from the bank.
	x, z := me.floatX, me.floatZ+g.r.floatViewM-0.5
	if math.Hypot(x-me.state.X, z-me.state.Z) < g.r.viewM {
		t.Fatal("test bug: the sign is in sight from the bank")
	}
	g.collect()
	marks := [2]int{len(g.got[0]), len(g.got[1])}
	g.r.addSigns([]fish.Sign{{X: x, Z: z, Kind: fish.SignSwirl, Intensity: 0.6}})
	g.r.sendSigns()
	g.collect()
	count := func(i int) int {
		n := 0
		for _, m := range g.got[i][marks[i]:] {
			if m.msg.GetSurfaceSign() != nil {
				n++
			}
		}
		return n
	}
	if count(0) != 1 || count(1) != 0 {
		t.Fatalf("a sign by the float during a fight: %d frames for its owner, %d for the neighbour; want 1 and 0", count(0), count(1))
	}
}

// The pond steps fishAi.stepHz times a second, whatever else happens in the
// room: with nobody in it, and with a float on the water.
func TestThePondStepsAtTheDataRate(t *testing.T) {
	stepHz := uint64(loadData(t).Fishing.FishAI.StepHz)
	g := newRig(t, 62, 1)
	const seconds = 20
	for i := 0; i < seconds*TickRateHz/2; i++ {
		g.tick()
	}
	g.cast(0)
	for i := 0; i < seconds*TickRateHz/2; i++ {
		g.tick()
	}
	if got := g.r.pond.Counters.Steps; g.r.tick != seconds*TickRateHz || got != seconds*stepHz {
		t.Fatalf("the pond stepped %d times in %d ticks, want %d steps in %d ticks (stepHz %d)", got, g.r.tick, seconds*stepHz, seconds*TickRateHz, stepHz)
	}
}

// S1 on the wire: the swirl of a fish that bolts from a landing float is
// sent in the tick the float lands.
func TestLandingSwirlsAreSent(t *testing.T) {
	data := loadData(t)
	spook := float32(data.Fishing.FishAI.Signs.SpookIntensity)
	reach := data.Fishing.FishAI.Signs.JitterM
	for _, sp := range data.Species {
		reach = math.Max(reach, sp.AI.SplashRadiusM+data.Fishing.FishAI.Signs.JitterM)
	}
	landings, seen := 0, 0
	for seed := uint32(200); seed < 400 && seen < 5; seed++ {
		g := newRig(t, seed, 1)
		g.cast(0)
		var landing []received
		for landing == nil {
			mark := len(g.got[0])
			g.tick()
			if g.phase(0) == ufjv1.FishingPhase_FISHING_PHASE_WAITING {
				landing = g.got[0][mark:]
			}
		}
		landings++
		fs := g.state(0, 0)
		for _, m := range landing {
			s := m.msg.GetSurfaceSign()
			if s == nil || s.GetIntensity() != spook {
				continue
			}
			seen++
			if d := math.Hypot(float64(s.GetX()-fs.GetFloatX()), float64(s.GetZ()-fs.GetFloatZ())); d > reach+1e-3 || s.GetKind() != ufjv1.SurfaceSign_KIND_SWIRL || s.GetTick() != g.r.tick {
				t.Fatalf("seed %d: landing sign %v is %.2f m from the float (splash reach %.2f m) at tick %d", seed, s, d, reach, g.r.tick)
			}
		}
	}
	if seen < 5 {
		t.Fatalf("%d landings startled fish %d times as far as the player was told; want at least 5", landings, seen)
	}
	t.Logf("%d swirls of startled fish over %d landings", seen, landings)
}

// An angler that had to be reset no longer has a bait in the pond, and the
// player can cast again.
func TestAnglerResetTakesTheBaitOut(t *testing.T) {
	g := newRig(t, 63, 1)
	g.toWaiting(0)
	p := g.r.players[0]
	if !g.r.pond.HasBait(p.id) {
		t.Fatal("test bug: no bait in the pond while waiting")
	}
	g.r.resetAngler(p, "test")
	if g.r.pond.HasBait(p.id) || g.r.pond.BaitCount() != 0 {
		t.Fatal("the bait of a reset angler is still in the pond")
	}
	g.tick()
	if g.state(0, 0) != nil || p.floatOut {
		t.Fatalf("after the reset: fishing state %v, floatOut %v; want idle", g.state(0, 0), p.floatOut)
	}
	for i := 0; i < g.r.aiEveryTicks; i++ {
		g.tick()
	}
	if n := g.r.pond.FishCount(); n != 0 {
		t.Fatalf("%d fish left around a bait that is gone", n)
	}
	g.toWaiting(0)
	if !g.r.pond.HasBait(p.id) {
		t.Fatal("the player could not put a bait in the pond after the reset")
	}
}

// speciesSpy is an angler that notes which species it was offered. Only a
// test can know that: nothing on the wire says it before the catch.
type speciesSpy struct {
	angler
	offered *string
}

func (s speciesSpy) OfferBite(speciesID string, weightKg float64) bool {
	*s.offered = speciesID
	return s.angler.OfferBite(speciesID, weightKg)
}

// What the owner of a far float is told before a carp bites: the trail of
// bubbles toward the float (G4) arrives over the wire although the float is
// farther out than the player sees from the bank. The player casts at full
// power, lets every bite pass and casts again.
func TestCarpBubblesReachTheOwnerOfAFarFloat(t *testing.T) {
	const wantCarpBites = 40
	carpBites, announced, casts := 0, 0, 0
	var view, floatView float64
	for seed := uint32(300); seed < 340 && carpBites < wantCarpBites; seed++ {
		g := &rig{t: t, r: newSeededRoom(t, seed)}
		var offered string
		inner := g.r.newAngler
		g.r.newAngler = func(rng fishing.Rand) angler { return speciesSpy{inner(rng), &offered} }
		g.join()
		view, floatView = g.r.viewM, g.r.floatViewM
		me := g.r.players[0]
		for round := 0; round < 12 && carpBites < wantCarpBites; round++ {
			for me.angler.View().Phase != fishing.PhaseIdle || me.angler.CastCooldown() > 0 {
				g.tick()
			}
			g.fish(0, FishCommand{Kind: FishCast, Yaw: 0, Power: 1})
			casts++
			bubbles, bitten := 0, false
			for i := 0; i < 240*TickRateHz && !bitten; i++ {
				mark := len(g.got[0])
				g.r.step()
				g.collect()
				for _, m := range g.got[0][mark:] {
					if s := m.msg.GetSurfaceSign(); s != nil && s.GetKind() == ufjv1.SurfaceSign_KIND_BUBBLES && me.floatOut &&
						math.Hypot(float64(s.GetX())-me.floatX, float64(s.GetZ())-me.floatZ) < floatView {
						bubbles++
					}
					bitten = bitten || m.msg.GetBiteSignal().GetPlayerId() == me.id
				}
			}
			if !bitten {
				g.fish(0, FishCommand{Kind: FishRetrieve})
				continue
			}
			if d := math.Hypot(me.floatX-me.state.X, me.floatZ-me.state.Z); d <= view {
				t.Fatalf("test bug: the float is %.1f m out, within sight (%v m)", d, view)
			}
			if offered == "common_carp" {
				carpBites++
				if bubbles >= 2 {
					announced++
				}
			}
			g.fish(0, FishCommand{Kind: FishRetrieve})
		}
	}
	if carpBites < wantCarpBites {
		t.Fatalf("only %d carp bites in %d casts; the test saw too little", carpBites, casts)
	}
	share := float64(announced) / float64(carpBites)
	t.Logf("%d of %d carp bites (%d casts) came after at least two bubble signs by the float were sent to its owner", announced, carpBites, casts)
	// The design's target for a carp announcing itself is 60 % (T32).
	if share < 0.6 {
		t.Errorf("%.0f %% of %d carp bites were announced to the owner by two or more bubble signs, want at least 60 %%", 100*share, carpBites)
	}
}

// The counters of the pond are part of the "tick stats" debug line.
func TestTickStatsReportThePondCounters(t *testing.T) {
	var out strings.Builder
	logger := slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	stats := &tickStats{n: 1}
	stats.log(logger, 2, roomCounters{signsCut: 4}, fish.Counters{CapHits: 5, TotalCapHits: 6, SignsCut: 7, SharedRecomputes: 8, SharedDiscTests: 9, SharedBorn: 10, SharedRemoved: 11})
	for _, want := range []string{"signs_cut_total=4", "pond_cap_hits_total=5", "pond_total_cap_hits_total=6", "pond_signs_cut_total=7",
		"pond_shared_recomputes_total=8", "pond_shared_disc_tests_total=9", "pond_shared_born_total=10", "pond_shared_removed_total=11"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("tick stats line lacks %q: %s", want, out.String())
		}
	}
}
