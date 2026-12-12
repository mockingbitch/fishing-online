package session

import (
	"bytes"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
)

// received is one frame a peer got, with the tick it was sent in.
type received struct {
	tick uint64
	raw  []byte
	msg  *ufjv1.ServerMessage
}

// rig drives a room with several players and keeps everything every peer
// receives. No network, no clock: one call to tick is one server tick.
type rig struct {
	t     *testing.T
	r     *room
	ids   []uint32
	peers []*Peer
	// got[i] is everything player i received since joining, in order.
	got [][]received
	// last[i] is the newest snapshot player i received.
	last []*ufjv1.WorldSnapshot
	seq  []uint32
	// before, if set, runs before every tick (presence tests use it to
	// send the PlayerMove or Ping a client sends between ticks).
	before func()
}

func newRig(t *testing.T, firstSeed uint32, players int) *rig {
	t.Helper()
	return newRigData(t, loadData(t), firstSeed, players)
}

// newRigData is newRig on the given game data.
func newRigData(t *testing.T, data *gamedata.Data, firstSeed uint32, players int) *rig {
	t.Helper()
	g := &rig{t: t, r: newSeededRoomData(t, data, firstSeed)}
	for i := 0; i < players; i++ {
		g.join()
	}
	return g
}

func (g *rig) join() int {
	g.t.Helper()
	id, peer := mustJoin(g.t, g.r, "Angler"+string(rune('A'+len(g.ids))))
	g.ids = append(g.ids, id)
	g.peers = append(g.peers, peer)
	g.got = append(g.got, nil)
	g.last = append(g.last, nil)
	g.seq = append(g.seq, 0)
	g.collect()
	return len(g.ids) - 1
}

// collect moves everything queued on the peers into the logs.
func (g *rig) collect() {
	g.t.Helper()
	for i, p := range g.peers {
		for {
			select {
			case frame := <-p.Out():
				msg := &ufjv1.ServerMessage{}
				if err := proto.Unmarshal(frame, msg); err != nil {
					g.t.Fatalf("undecodable frame: %v", err)
				}
				g.got[i] = append(g.got[i], received{tick: g.r.tick, raw: frame, msg: msg})
				if snap := msg.GetSnapshot(); snap != nil {
					g.last[i] = snap
				}
				continue
			default:
			}
			break
		}
	}
}

// tick runs one server tick and returns what player 0 received in it,
// without the surface signs (they are in g.got for the tests about them).
func (g *rig) tick() []received {
	g.t.Helper()
	before := len(g.got[0])
	if g.before != nil {
		g.before()
	}
	g.r.step()
	g.collect()
	var out []received
	for _, m := range g.got[0][before:] {
		if m.msg.GetSurfaceSign() == nil {
			out = append(out, m)
		}
	}
	return out
}

func (g *rig) fish(i int, cmd FishCommand) { g.r.fish(g.ids[i], cmd) }

func (g *rig) cast(i int) {
	// Yaw 0 points at the lake from every spawn point; half power lands
	// well inside the water.
	g.fish(i, FishCommand{Kind: FishCast, Yaw: 0, Power: 0.5})
}

// move queues one movement input for player i.
func (g *rig) move(i int, dirX, dirZ float64) {
	g.seq[i]++
	g.r.move(g.ids[i], MoveInput{Seq: g.seq[i], DirX: dirX, DirZ: dirZ})
}

// state returns player who's fishing entry in the newest snapshot seen by
// player viewer, or nil when the snapshot has none.
func (g *rig) state(viewer, who int) *ufjv1.FishingState {
	for _, fs := range g.last[viewer].GetFishing() {
		if fs.GetPlayerId() == g.ids[who] {
			return fs
		}
	}
	return nil
}

func (g *rig) pos(i int) (float32, float32, uint32) {
	for _, st := range g.last[0].GetPlayers() {
		if st.GetPlayerId() == g.ids[i] {
			return st.GetX(), st.GetZ(), st.GetLastInputSeq()
		}
	}
	g.t.Fatalf("player %d not in snapshot", i)
	return 0, 0, 0
}

// tickUntil ticks until cond holds, failing after limit ticks.
func (g *rig) tickUntil(what string, limit int, cond func(tick []received) bool) []received {
	g.t.Helper()
	for i := 0; i < limit; i++ {
		if got := g.tick(); cond(got) {
			return got
		}
	}
	g.t.Fatalf("%s did not happen within %d ticks", what, limit)
	return nil
}

func findBite(msgs []received, id uint32) *ufjv1.BiteSignal {
	for _, m := range msgs {
		if b := m.msg.GetBiteSignal(); b != nil && b.GetPlayerId() == id {
			return b
		}
	}
	return nil
}

func findResult(msgs []received, id uint32) *ufjv1.FishingResult {
	for _, m := range msgs {
		if r := m.msg.GetFishingResult(); r != nil && r.GetPlayerId() == id {
			return r
		}
	}
	return nil
}

// waitLimit is longer than a cast flight plus any wait for a bite at the
// bay, where the rig's players cast (measured: every cast there has a signal
// within 60 s).
const waitLimit = 200 * TickRateHz

// toBite casts for player i and ticks until its BiteSignal.
func (g *rig) toBite(i int) *ufjv1.BiteSignal {
	g.t.Helper()
	g.cast(i)
	got := g.tickUntil("bite", waitLimit, func(tick []received) bool { return findBite(tick, g.ids[i]) != nil })
	return findBite(got, g.ids[i])
}

// reactiveStrike is what a client can do now that the float's motion arrives
// one tick at a time: look at the pose of the current tick and decide whether
// to strike. No lookahead exists to use.
//
//   - the float lies flat (tilt >= 0.9);
//   - the float leans while being pulled down (tilt >= 0.3 and below rest);
//   - the float is clearly under water (deeper than 7 cm).
func reactiveStrike(fs *ufjv1.FishingState) bool {
	return fs.GetFloatTilt() >= 0.9 || (fs.GetFloatTilt() >= 0.3 && fs.GetFloatDy() < 0) || fs.GetFloatDy() <= -0.07
}

// strikeAtBiteTime ticks so that a strike is judged at bite time >= seconds,
// and returns the ticks of the tick that judged it. A strike applied in a
// tick is judged with the phase_ticks of the previous snapshot.
func (g *rig) strikeAtBiteTime(i int, seconds float64) []received {
	g.t.Helper()
	want := uint32(math.Ceil(seconds * TickRateHz))
	for g.state(0, i).GetPhaseTicks() < want {
		if g.state(0, i) == nil || g.state(0, i).GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_BITING {
			g.t.Fatalf("bite ended before bite time %v s", seconds)
		}
		g.tick()
	}
	g.fish(i, FishCommand{Kind: FishStrike})
	return g.tick()
}

// hook casts, waits for the bite and strikes by reacting to the float. It
// fails the test unless the fish is hooked.
func (g *rig) hook(i int) {
	g.t.Helper()
	g.toBite(i)
	for !reactiveStrike(g.state(0, i)) {
		g.tick()
		if fs := g.state(0, i); fs == nil || fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_BITING {
			g.t.Fatalf("bite ended before the float gave a signal to strike on")
		}
	}
	g.fish(i, FishCommand{Kind: FishStrike})
	g.tick()
	if fs := g.state(0, i); fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_FIGHTING {
		g.t.Fatalf("reactive strike did not hook: state %v", fs)
	}
}

// strikeLate strikes after the fish has let go: once the float, having given
// its signal, is on its way back to rest.
func (g *rig) strikeLate(i int) []received {
	g.t.Helper()
	triggered, leaned := false, false
	for {
		fs := g.state(0, i)
		if fs == nil || fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_BITING {
			g.t.Fatal("bite ended before a late strike could be made")
		}
		if reactiveStrike(fs) {
			triggered = true
		}
		if fs.GetFloatTilt() >= 0.3 {
			leaned = true
		}
		// A leaning float is letting go when it stands up again; an upright
		// one when it pops above its rest height.
		if triggered && ((leaned && fs.GetFloatTilt() < 0.25) || (!leaned && fs.GetFloatDy() > 0)) {
			g.fish(i, FishCommand{Kind: FishStrike})
			return g.tick()
		}
		g.tick()
	}
}

// maxDragSteps is input.maxDragStepsPerMessage of fishing.json, the most
// clicks one ReelInput can turn the drag.
const maxDragSteps = 5

func TestMaxDragStepsMatchesData(t *testing.T) {
	if got := loadData(t).Fishing.MaxDragStepsPerMessage; got != maxDragSteps {
		t.Fatalf("fishing.json input.maxDragStepsPerMessage = %d; the tests assume %d", got, maxDragSteps)
	}
}

type fightPlan int

const (
	planCareful   fightPlan = iota // reel, rest a third of a second whenever the line wears
	planHaulTight                  // drag to the maximum and never stop reeling
	planGiveSlack                  // never reel, drag to zero
)

// fight plays a hooked fish to its result using only the snapshot.
func (g *rig) fight(i int, plan fightPlan) *ufjv1.FishingResult {
	g.t.Helper()
	const limit = 30 * 60 * TickRateHz
	rest := 0
	reeling := false
	for tick := 0; tick < limit; tick++ {
		fs := g.state(0, i)
		want := false
		drag := int32(0)
		switch plan {
		case planCareful:
			if fs.GetWearing() {
				rest = TickRateHz / 3
			} else if rest > 0 {
				rest--
			}
			want = rest == 0
		case planHaulTight:
			want, drag = true, maxDragSteps
		case planGiveSlack:
			want, drag = false, -maxDragSteps
		}
		if want != reeling || (drag != 0 && tick < 20) {
			g.fish(i, FishCommand{Kind: FishReel, Reeling: want, DragSteps: drag})
			reeling = want
		}
		if res := findResult(g.tick(), g.ids[i]); res != nil {
			return res
		}
	}
	g.t.Fatalf("fight did not end within %d ticks", limit)
	return nil
}

func TestCastRejections(t *testing.T) {
	g := newRig(t, 100, 2)
	rejection := func(tick []received) (ufjv1.CastRejected_Reason, bool) {
		for _, m := range tick {
			if cr := m.msg.GetCastRejected(); cr != nil {
				return cr.GetReason(), true
			}
		}
		return 0, false
	}
	expect := func(what string, want ufjv1.CastRejected_Reason) {
		t.Helper()
		before := len(g.got[1])
		reason, ok := rejection(g.tick())
		if !ok || reason != want {
			t.Fatalf("%s: got rejection %v (present=%v), want %v", what, reason, ok, want)
		}
		if g.state(0, 0) != nil && want != ufjv1.CastRejected_REASON_ALREADY_FISHING {
			t.Fatalf("%s: a rejected cast left the player fishing: %v", what, g.state(0, 0))
		}
		for _, m := range g.got[1][before:] {
			if m.msg.GetCastRejected() != nil {
				t.Fatalf("%s: another player received the CastRejected", what)
			}
		}
	}

	// Target not on water: yaw Pi points away from the lake.
	g.fish(0, FishCommand{Kind: FishCast, Yaw: math.Pi, Power: 0.5})
	expect("cast away from the lake", ufjv1.CastRejected_REASON_TARGET_NOT_WATER)

	// Not finite.
	for _, cmd := range []FishCommand{
		{Kind: FishCast, Yaw: math.NaN(), Power: 0.5},
		{Kind: FishCast, Yaw: 0, Power: math.Inf(1)},
		{Kind: FishCast, Yaw: math.Inf(-1), Power: math.NaN()},
	} {
		g.fish(0, cmd)
		expect("non-finite cast", ufjv1.CastRejected_REASON_INVALID_INPUT)
	}

	// Moving, case 1: an input that will move the player is still queued.
	g.move(0, 1, 0)
	g.move(0, 1, 0)
	g.cast(0)
	expect("cast with a movement input queued", ufjv1.CastRejected_REASON_MOVING)
	g.tick() // second input applied; the queue is now empty
	// Moving, case 2: nothing queued, but the previous tick moved the player.
	g.cast(0)
	expect("cast right after moving", ufjv1.CastRejected_REASON_MOVING)
	// Moving wins over bad input and bad target, as documented.
	g.move(0, 1, 0)
	g.fish(0, FishCommand{Kind: FishCast, Yaw: math.NaN(), Power: 0.5})
	expect("moving and invalid", ufjv1.CastRejected_REASON_MOVING)
	g.tick()

	// One tick standing still is enough, although the cosmetic moving flag
	// of the snapshot is still held: that flag must not block a cast.
	g.tick()
	moving := false
	for _, st := range g.last[0].GetPlayers() {
		if st.GetPlayerId() == g.ids[0] {
			moving = st.GetMoving()
		}
	}
	if !moving {
		t.Fatal("test bug: the moving flag should still be held at this point")
	}
	// A queued input with zero direction is not movement either.
	g.move(0, 0, 0)
	g.cast(0)
	if reason, ok := rejection(g.tick()); ok {
		t.Fatalf("cast while standing still rejected with %v", reason)
	}
	if fs := g.state(0, 0); fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_CASTING {
		t.Fatalf("after an accepted cast: %v, want CASTING", fs)
	}

	// Already fishing; it also wins over every other problem.
	g.cast(0)
	expect("second cast", ufjv1.CastRejected_REASON_ALREADY_FISHING)
	g.move(0, 1, 0)
	g.fish(0, FishCommand{Kind: FishCast, Yaw: math.NaN(), Power: math.NaN()})
	expect("second cast, moving and invalid", ufjv1.CastRejected_REASON_ALREADY_FISHING)
}

// TestCastTimelineOnTheWire pins what a client sees at each transition.
func TestCastTimelineOnTheWire(t *testing.T) {
	g := newRig(t, 7, 2)
	castTicks := uint32(math.Round(0.9 * TickRateHz)) // cast.flightS in fishing.json

	g.cast(0)
	castTick := g.r.tick + 1
	g.tick()
	// The tick that accepts the cast already counts as the first tick of
	// CASTING, and both players see it.
	for viewer := 0; viewer < 2; viewer++ {
		fs := g.state(viewer, 0)
		if fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_CASTING || fs.GetPhaseTicks() != 1 {
			t.Fatalf("viewer %d, cast tick: %v, want CASTING with phase_ticks 1", viewer, fs)
		}
		if fs.GetFloatZ() <= 6 || fs.GetDragN() <= 0 || fs.GetTensionN() != 0 || fs.GetFishX() != 0 {
			t.Fatalf("viewer %d: unexpected cast state %v", viewer, fs)
		}
		if g.state(viewer, 1) != nil {
			t.Fatalf("viewer %d: the idle player has a fishing entry", viewer)
		}
	}

	// WAITING starts with phase_ticks 0, castTicks ticks after the cast.
	g.tickUntil("waiting", 100, func([]received) bool {
		return g.state(0, 0).GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_WAITING
	})
	if fs := g.state(0, 0); fs.GetPhaseTicks() != 0 || g.r.tick != castTick+uint64(castTicks)-1 {
		t.Fatalf("WAITING began at tick %d with phase_ticks %d; cast at %d, flight %d ticks", g.r.tick, fs.GetPhaseTicks(), castTick, castTicks)
	}

	// The bite: BiteSignal comes before the snapshot of the same tick, its
	// start_tick is that tick, and the snapshot shows BITING at 0.
	got := g.tickUntil("bite", waitLimit, func(tick []received) bool { return findBite(tick, g.ids[0]) != nil })
	if len(got) != 2 || got[0].msg.GetBiteSignal() == nil || got[1].msg.GetSnapshot() == nil {
		t.Fatalf("bite tick delivered %d messages, want BiteSignal then WorldSnapshot", len(got))
	}
	bite := got[0].msg.GetBiteSignal()
	if bite.GetStartTick() != g.r.tick || got[1].msg.GetSnapshot().GetServerTick() != g.r.tick {
		t.Fatalf("BiteSignal.start_tick = %d, snapshot tick %d, room tick %d", bite.GetStartTick(), got[1].msg.GetSnapshot().GetServerTick(), g.r.tick)
	}
	if fs := g.state(0, 0); fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_BITING || fs.GetPhaseTicks() != 0 {
		t.Fatalf("bite tick snapshot: %v, want BITING with phase_ticks 0", fs)
	}
	// The signal is the moment and nothing else: two small varints.
	if raw := got[0].raw; len(raw) > 16 || len(bite.ProtoReflect().GetUnknown()) != 0 {
		t.Fatalf("BiteSignal frame is %d bytes; it may carry only player_id and start_tick", len(raw))
	}
	// The other player got the very same signal.
	other := g.got[1][len(g.got[1])-2].msg
	if !proto.Equal(other.GetBiteSignal(), bite) {
		t.Fatalf("other player got %v, want the same BiteSignal", other)
	}

	// The strike: the tick that judges it shows FIGHTING at 0 with a line.
	for !reactiveStrike(g.state(0, 0)) {
		g.tick()
	}
	g.fish(0, FishCommand{Kind: FishStrike})
	got = g.tick()
	fs := g.state(0, 0)
	if fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_FIGHTING || fs.GetPhaseTicks() != 0 {
		t.Fatalf("after the strike: %v, want FIGHTING with phase_ticks 0", fs)
	}
	if len(got) != 1 || findResult(got, g.ids[0]) != nil {
		t.Fatalf("a hooking strike produced %d messages, want only the snapshot", len(got))
	}
	if fs.GetBreakN() <= 0 || fs.GetLineOutM() <= 0 || fs.GetSpoolCapacityM() <= 0 {
		t.Fatalf("fight state lacks line data: %v", fs)
	}

	// The result: FishingResult before the snapshot, and that snapshot no
	// longer has an entry for the player.
	g.fish(0, FishCommand{Kind: FishReel, Reeling: true, DragSteps: maxDragSteps})
	fightStart := g.r.tick
	got = g.tickUntil("result", 30*60*TickRateHz, func(tick []received) bool { return findResult(tick, g.ids[0]) != nil })
	if len(got) != 2 || got[0].msg.GetFishingResult() == nil || got[1].msg.GetSnapshot() == nil {
		t.Fatalf("result tick delivered %d messages, want FishingResult then WorldSnapshot", len(got))
	}
	if g.state(0, 0) != nil || g.state(1, 0) != nil {
		t.Fatalf("the snapshot of the result tick still has a fishing entry: %v", g.state(0, 0))
	}
	res := got[0].msg.GetFishingResult()
	if uint64(res.GetFightTicks()) != g.r.tick-fightStart {
		t.Fatalf("fight_ticks = %d, want %d", res.GetFightTicks(), g.r.tick-fightStart)
	}
	if !proto.Equal(g.got[1][len(g.got[1])-2].msg.GetFishingResult(), res) {
		t.Fatal("other player did not get the same FishingResult")
	}
}

// outcomeHunt plays casts with one plan over many seeds and returns the
// first result with the wanted outcome, checking every result on the way.
func outcomeHunt(t *testing.T, want ufjv1.FishingResult_Outcome, play func(g *rig) *ufjv1.FishingResult) *ufjv1.FishingResult {
	t.Helper()
	seen := map[ufjv1.FishingResult_Outcome]int{}
	for seed := uint32(1); seed <= 40; seed++ {
		g := newRig(t, seed, 2)
		res := play(g)
		seen[res.GetOutcome()]++
		checkVisibility(t, g)
		if res.GetOutcome() == want {
			// Both players received it, identical but for the owner-only
			// missed_species_id (checkVisibility checks who has it).
			other := findResult(g.got[1], g.ids[0])
			public := proto.Clone(res).(*ufjv1.FishingResult)
			public.MissedSpeciesId = ""
			if !proto.Equal(other, public) {
				t.Fatalf("seed %d: other player got %v, want %v", seed, other, public)
			}
			if g.state(0, 0) != nil {
				t.Fatalf("seed %d: fishing entry still present after the result", seed)
			}
			return res
		}
	}
	t.Fatalf("no %v in 40 seeds; outcomes seen: %v", want, seen)
	return nil
}

func TestEveryOutcomeReachesTheWire(t *testing.T) {
	hooked := func(plan fightPlan) func(g *rig) *ufjv1.FishingResult {
		return func(g *rig) *ufjv1.FishingResult {
			g.hook(0)
			return g.fight(0, plan)
		}
	}

	t.Run("landed", func(t *testing.T) {
		res := outcomeHunt(t, ufjv1.FishingResult_OUTCOME_LANDED, hooked(planCareful))
		if res.GetSpeciesId() == "" || res.GetWeightG() == 0 || res.GetFightTicks() == 0 ||
			res.GetBreakCause() != ufjv1.FishingResult_BREAK_CAUSE_UNSPECIFIED {
			t.Fatalf("landed result: %v", res)
		}
	})
	t.Run("line break", func(t *testing.T) {
		res := outcomeHunt(t, ufjv1.FishingResult_OUTCOME_LINE_BREAK, hooked(planHaulTight))
		if res.GetSpeciesId() == "" || res.GetWeightG() != 0 || res.GetFightTicks() == 0 ||
			res.GetBreakCause() == ufjv1.FishingResult_BREAK_CAUSE_UNSPECIFIED {
			t.Fatalf("line break result: %v", res)
		}
	})
	t.Run("hook lost", func(t *testing.T) {
		res := outcomeHunt(t, ufjv1.FishingResult_OUTCOME_HOOK_LOST, hooked(planGiveSlack))
		if res.GetSpeciesId() == "" || res.GetWeightG() != 0 || res.GetFightTicks() == 0 ||
			res.GetBreakCause() != ufjv1.FishingResult_BREAK_CAUSE_UNSPECIFIED {
			t.Fatalf("hook lost result: %v", res)
		}
	})

	noFish := func(t *testing.T, res *ufjv1.FishingResult) {
		t.Helper()
		if res.GetSpeciesId() != "" || res.GetWeightG() != 0 || res.GetFightTicks() != 0 ||
			res.GetBreakCause() != ufjv1.FishingResult_BREAK_CAUSE_UNSPECIFIED {
			t.Fatalf("a result without a hooked fish reveals something: %v", res)
		}
	}
	t.Run("miss early", func(t *testing.T) {
		noFish(t, outcomeHunt(t, ufjv1.FishingResult_OUTCOME_MISS_EARLY, func(g *rig) *ufjv1.FishingResult {
			g.toBite(0)
			return findResult(g.strikeAtBiteTime(0, 0), g.ids[0])
		}))
	})
	t.Run("miss late", func(t *testing.T) {
		noFish(t, outcomeHunt(t, ufjv1.FishingResult_OUTCOME_MISS_LATE, func(g *rig) *ufjv1.FishingResult {
			g.toBite(0)
			return findResult(g.strikeLate(0), g.ids[0])
		}))
	})
	t.Run("bait stolen", func(t *testing.T) {
		noFish(t, outcomeHunt(t, ufjv1.FishingResult_OUTCOME_BAIT_STOLEN, func(g *rig) *ufjv1.FishingResult {
			g.toBite(0)
			got := g.tickUntil("result", 30*TickRateHz, func(tick []received) bool { return findResult(tick, g.ids[0]) != nil })
			return findResult(got, g.ids[0])
		}))
	})
	t.Run("retrieved by retrieve", func(t *testing.T) {
		noFish(t, outcomeHunt(t, ufjv1.FishingResult_OUTCOME_RETRIEVED, func(g *rig) *ufjv1.FishingResult {
			g.cast(0)
			for i := 0; i < 60; i++ {
				g.tick()
			}
			g.fish(0, FishCommand{Kind: FishRetrieve})
			return findResult(g.tick(), g.ids[0])
		}))
	})
	t.Run("retrieved by striking at nothing", func(t *testing.T) {
		noFish(t, outcomeHunt(t, ufjv1.FishingResult_OUTCOME_RETRIEVED, func(g *rig) *ufjv1.FishingResult {
			g.cast(0)
			g.tick()
			g.fish(0, FishCommand{Kind: FishStrike})
			return findResult(g.tick(), g.ids[0])
		}))
	})
	t.Run("retrieve is ignored during a fight", func(t *testing.T) {
		g := newRig(t, 3, 1)
		g.hook(0)
		g.fish(0, FishCommand{Kind: FishRetrieve})
		g.fish(0, FishCommand{Kind: FishStrike})
		if res := findResult(g.tick(), g.ids[0]); res != nil {
			t.Fatalf("retrieve or strike ended a fight: %v", res)
		}
		if g.state(0, 0).GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_FIGHTING {
			t.Fatal("fight did not continue")
		}
	})
}

// allSpeciesIDs is every species id of the game data, the ones in no zone
// (the snakehead before the three-species playtest) included: none of them
// may leak.
func allSpeciesIDs(t *testing.T) []string {
	t.Helper()
	var ids []string
	for _, sp := range loadData(t).Species {
		ids = append(ids, sp.ID)
	}
	if len(ids) < 3 {
		t.Fatalf("only %d species in the data", len(ids))
	}
	return ids
}

// checkVisibility scans everything every player of a rig has received, per
// recipient (docs/design/phase-6-snakehead.md section 1).
//
//   - A species id may appear in exactly two kinds of frame: a FishingResult
//     whose outcome means a fish was hooked (species_id, sent to everyone),
//     and a MISS_EARLY or MISS_LATE FishingResult of the recipient's own
//     cast (missed_species_id, field 8, sent to its owner only).
//   - missed_species_id is set exactly in the recipient's own strike misses,
//     to a species of the game data, and nowhere else: never in a copy that
//     reached anyone but the owner.
//   - A weight may appear only in a landed FishingResult.
//   - No frame carries fields the receiver's generated code does not know.
func checkVisibility(t *testing.T, g *rig) {
	t.Helper()
	speciesIDs := allSpeciesIDs(t)
	known := map[string]bool{}
	for _, id := range speciesIDs {
		known[id] = true
	}
	for player, log := range g.got {
		recipient := g.ids[player]
		for _, m := range log {
			res := m.msg.GetFishingResult()
			hooked, missed := false, false
			switch res.GetOutcome() {
			case ufjv1.FishingResult_OUTCOME_LANDED, ufjv1.FishingResult_OUTCOME_LINE_BREAK, ufjv1.FishingResult_OUTCOME_HOOK_LOST,
				ufjv1.FishingResult_OUTCOME_ABANDONED:
				hooked = true
			case ufjv1.FishingResult_OUTCOME_MISS_EARLY, ufjv1.FishingResult_OUTCOME_MISS_LATE:
				missed = true
			}
			ownMiss := res != nil && missed && res.GetPlayerId() == recipient
			// What the frame says outside field 8: the frame itself, or for
			// the recipient's own miss the same message without that field.
			rest := m.raw
			if ownMiss {
				clone := proto.Clone(m.msg).(*ufjv1.ServerMessage)
				clone.GetFishingResult().MissedSpeciesId = ""
				var err error
				if rest, err = proto.Marshal(clone); err != nil {
					t.Fatal(err)
				}
			}
			for _, id := range speciesIDs {
				if bytes.Contains(rest, []byte(id)) && !hooked {
					t.Fatalf("player %d, tick %d: frame names species %q but is neither the result of a hooked fish nor field 8 of the player's own miss: %v", player, m.tick, id, m.msg)
				}
			}
			if res != nil {
				hasMissed := res.ProtoReflect().Has(res.ProtoReflect().Descriptor().Fields().ByName("missed_species_id"))
				if ownMiss != hasMissed {
					t.Fatalf("player %d (id %d), tick %d: result %v: missed_species_id must be set exactly in the recipient's own MISS_EARLY/MISS_LATE", player, recipient, m.tick, res)
				}
				if hasMissed && !known[res.GetMissedSpeciesId()] {
					t.Fatalf("player %d: result %v: missed_species_id is not a species of the game data", player, res)
				}
				if hooked == (res.GetSpeciesId() == "") {
					t.Fatalf("player %d: result %v: species must be set exactly when a fish was hooked", player, res)
				}
				if (res.GetOutcome() == ufjv1.FishingResult_OUTCOME_LANDED) != (res.GetWeightG() != 0) {
					t.Fatalf("player %d: result %v: weight must be set exactly when the fish was landed", player, res)
				}
				if (res.GetOutcome() == ufjv1.FishingResult_OUTCOME_LINE_BREAK) != (res.GetBreakCause() != ufjv1.FishingResult_BREAK_CAUSE_UNSPECIFIED) {
					t.Fatalf("player %d: result %v: break cause must be set exactly for a line break", player, res)
				}
				if !hooked && res.GetFightTicks() != 0 {
					t.Fatalf("player %d: result %v: fight_ticks without a fight", player, res)
				}
			}
			if len(m.msg.ProtoReflect().GetUnknown()) != 0 {
				t.Fatalf("player %d: frame with unknown fields", player)
			}
		}
	}
}

// TestNothingLeaksBeforeTheResult plays two anglers through whole fights and
// checks every frame both of them received.
func TestNothingLeaksBeforeTheResult(t *testing.T) {
	results := 0
	for seed := uint32(1); seed <= 6; seed++ {
		g := newRig(t, seed*10, 2)
		g.cast(1) // the second player fishes too and never strikes
		g.hook(0)
		// During the fight neither player may have seen a species yet.
		for i := 0; i < 20; i++ {
			g.tick()
		}
		checkVisibility(t, g)
		if g.state(1, 0).GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_FIGHTING {
			continue // fight already over; covered by the final check
		}
		res := g.fight(0, planCareful)
		results++
		checkVisibility(t, g)
		// The onlooker saw the species only in that one frame.
		named := 0
		ids := allSpeciesIDs(t)
		for _, m := range g.got[1] {
			for _, id := range ids {
				if bytes.Contains(m.raw, []byte(id)) {
					named++
				}
			}
		}
		if named != 1 || res.GetSpeciesId() == "" {
			t.Fatalf("seed %d: the onlooker saw a species id in %d frames, want exactly the result", seed, named)
		}
	}
	if results == 0 {
		t.Fatal("no fight was played to its result")
	}
}

// TestProtocolHasNoFieldForHiddenKnowledge walks every message a server can
// send and fails on a field that could carry the strike window, the stamina,
// or a species or weight outside FishingResult.
func TestProtocolHasNoFieldForHiddenKnowledge(t *testing.T) {
	allowed := map[string]bool{
		"ufj.v1.FishingResult.species_id": true,
		"ufj.v1.FishingResult.weight_g":   true,
		// Phase 5: derived from weight_g of a fish that has already landed.
		"ufj.v1.FishingResult.weight_class": true,
		// Phase 6 (docs/design/phase-6-snakehead.md section 1): the species
		// that let go of the bait, in a MISS_EARLY or MISS_LATE only, sent in
		// the tick the fish has already left and only in the owner's copy.
		// It names the past, not a fish still at the bait; checkVisibility
		// and privacy_test.go check that no one else ever receives it.
		"ufj.v1.FishingResult.missed_species_id": true,
		// CatchNews follows a landed fish's FishingResult and repeats its
		// species and weight to its owner only.
		"ufj.v1.CatchNews.species_id": true,
		"ufj.v1.CatchNews.weight_g":   true,
	}
	forbidden := []string{"stamina", "window", "species", "weight", "strike", "seed", "endurance", "behavior", "behaviour", "bolt", "hook_hold", "force",
		"key", "frame", "future", "script", "duration", "next", "until", "remaining", "eta"}
	// Lists are how a future could be smuggled out (keyframes were one).
	// These are the only repeated fields a server message may have.
	lists := map[string]bool{
		"ufj.v1.Welcome.players":       true,
		"ufj.v1.WorldSnapshot.players": true,
		"ufj.v1.WorldSnapshot.fishing": true,
		// Stamp ids earned by a fish that has already landed: the past only.
		"ufj.v1.CatchNews.new_stamps": true,
	}
	seen := map[protoreflect.FullName]bool{}
	fields := 0
	var walk func(md protoreflect.MessageDescriptor)
	walk = func(md protoreflect.MessageDescriptor) {
		if seen[md.FullName()] {
			return
		}
		seen[md.FullName()] = true
		for i := 0; i < md.Fields().Len(); i++ {
			fd := md.Fields().Get(i)
			fields++
			name := string(fd.FullName())
			for _, word := range forbidden {
				if strings.Contains(strings.ToLower(string(fd.Name())), word) && !allowed[name] {
					t.Errorf("server message field %s could carry hidden knowledge (%q)", name, word)
				}
			}
			if (fd.IsList() || fd.IsMap()) && !lists[name] {
				t.Errorf("server message field %s is a list; nothing about more than the current tick may be sent", name)
			}
			if fd.Message() != nil {
				walk(fd.Message())
			}
		}
	}
	walk((&ufjv1.ServerMessage{}).ProtoReflect().Descriptor())
	// BiteSignal marks a moment and carries nothing else.
	bite := (&ufjv1.BiteSignal{}).ProtoReflect().Descriptor().Fields()
	if bite.Len() != 2 || bite.ByName("player_id") == nil || bite.ByName("start_tick") == nil {
		t.Errorf("BiteSignal has %d fields; it may have exactly player_id and start_tick", bite.Len())
	}
	if !seen["ufj.v1.FishingState"] || !seen["ufj.v1.BiteSignal"] || !seen["ufj.v1.FishingResult"] || fields < 40 {
		t.Fatalf("walk did not reach the fishing messages (%d fields, %v)", fields, seen)
	}
}

func TestMovementIsFrozenWhileFishing(t *testing.T) {
	g := newRig(t, 5, 1)
	x0, z0, _ := g.pos0()

	// The cast is accepted in a tick with no movement queued. In that same
	// tick, after the cast was applied, a movement input arrives late: it
	// must already be frozen. From then on the player holds a direction key.
	g.cast(0)
	g.r.applyFishIntent(g.r.players[0]) // what step does first
	g.move(0, 1, 0)
	g.tick()
	if g.state(0, 0) == nil {
		t.Fatal("cast was not accepted")
	}
	g.move(0, 1, 0)
	g.tick()
	for i := 0; i < 50; i++ {
		x, z, seq := g.pos(0)
		if x != x0 || z != z0 {
			t.Fatalf("tick %d: player moved to (%v, %v) while fishing", g.r.tick, x, z)
		}
		if seq != g.seq[0] {
			t.Fatalf("tick %d: last_input_seq = %d, want %d (inputs are still consumed)", g.r.tick, seq, g.seq[0])
		}
		for _, st := range g.last[0].GetPlayers() {
			if st.GetMoving() || st.GetRunning() {
				t.Fatalf("tick %d: a fishing player shows as moving", g.r.tick)
			}
		}
		g.move(0, 1, 0)
		g.tick()
	}

	// The result tick is still frozen; the tick after it moves.
	g.fish(0, FishCommand{Kind: FishRetrieve})
	g.move(0, 1, 0)
	got := g.tick()
	if findResult(got, g.ids[0]) == nil {
		t.Fatal("retrieve produced no result")
	}
	if x, z, seq := g.pos(0); x != x0 || z != z0 || seq != g.seq[0] {
		t.Fatalf("result tick: position (%v, %v) seq %d, want still frozen at (%v, %v) with seq %d", x, z, seq, x0, z0, g.seq[0])
	}
	g.move(0, 1, 0)
	g.tick()
	if x, _, _ := g.pos(0); !(x > x0) {
		t.Fatalf("tick after the result: x = %v, want the player to move again from %v", x, x0)
	}
}

func (g *rig) pos0() (float32, float32, uint32) {
	g.tick()
	return g.pos(0)
}

// TestReelMessagesAreMergedNotDropped: whatever a connection sends within one
// tick, the tick applies its meaning and loses none of it.
func TestReelMessagesAreMergedNotDropped(t *testing.T) {
	gear := loadData(t).Gear
	click := float32(gear.DragStepN)
	g := newRig(t, 5, 1)
	g.cast(0)
	g.tick()
	start := g.state(0, 0).GetDragN()

	// The burst a real client produced: press the reel, three drag clicks,
	// release the reel, all inside one tick. The player has let go.
	g.fish(0, FishCommand{Kind: FishReel, Reeling: true})
	for i := 0; i < 3; i++ {
		g.fish(0, FishCommand{Kind: FishReel, Reeling: true, DragSteps: 1})
	}
	g.fish(0, FishCommand{Kind: FishReel, Reeling: false})
	g.tick()
	fs := g.state(0, 0)
	if fs.GetReeling() {
		t.Fatal("after press, three clicks, release in one tick the server still believes the reel is turning")
	}
	if want := start + 3*click; fs.GetDragN() != want {
		t.Fatalf("drag after three clicks in one tick = %v, want %v (all three applied)", fs.GetDragN(), want)
	}
	if g.r.counters.fishMerged != 4 {
		t.Errorf("fishMerged = %d, want 4 (five messages, one intent)", g.r.counters.fishMerged)
	}

	// The last flag wins, whatever came before.
	for _, last := range []bool{true, false, true} {
		for i := 0; i < 40; i++ {
			g.fish(0, FishCommand{Kind: FishReel, Reeling: i%2 == 0})
		}
		g.fish(0, FishCommand{Kind: FishReel, Reeling: last})
		g.tick()
		if g.state(0, 0).GetReeling() != last {
			t.Fatalf("after a flood ending with reeling=%v the state is %v", last, g.state(0, 0).GetReeling())
		}
	}

	// Drag steps add up within a tick, also across signs...
	before := g.state(0, 0).GetDragN()
	for _, steps := range []int32{2, 2, -1, -5, 4} { // sum +2
		g.fish(0, FishCommand{Kind: FishReel, DragSteps: steps})
	}
	g.tick()
	if got, want := g.state(0, 0).GetDragN(), before+2*click; got != want {
		t.Fatalf("drag after steps summing to +2 = %v, want %v", got, want)
	}
	// ...and the sum is clamped to what one message may do, both ways.
	before = g.state(0, 0).GetDragN()
	for i := 0; i < 50; i++ {
		g.fish(0, FishCommand{Kind: FishReel, DragSteps: 1})
	}
	g.tick()
	if got, want := g.state(0, 0).GetDragN(), before+maxDragSteps*click; got != want {
		t.Fatalf("drag after 50 clicks in one tick = %v, want %v (%d clicks, the per-message bound)", got, want, maxDragSteps)
	}
	before = g.state(0, 0).GetDragN()
	g.fish(0, FishCommand{Kind: FishReel, DragSteps: math.MinInt32})
	g.fish(0, FishCommand{Kind: FishReel, DragSteps: math.MinInt32})
	g.fish(0, FishCommand{Kind: FishReel, DragSteps: 3})
	g.tick()
	if got, want := g.state(0, 0).GetDragN(), before-maxDragSteps*click; got != want {
		t.Fatalf("drag after two MinInt32 and +3 = %v, want %v", got, want)
	}
	// Nothing is carried into the next tick.
	before = g.state(0, 0).GetDragN()
	g.tick()
	if g.state(0, 0).GetDragN() != before {
		t.Fatal("drag kept moving in a tick without messages")
	}
}

// TestStrikeSurvivesAnyFlood: a strike is never lost to other messages of
// its tick, wherever it sits among them.
func TestStrikeSurvivesAnyFlood(t *testing.T) {
	for _, position := range []string{"first", "middle", "last"} {
		g := newRig(t, 3, 1)
		g.toBite(0)
		for !reactiveStrike(g.state(0, 0)) {
			g.tick()
		}
		if position == "first" {
			g.fish(0, FishCommand{Kind: FishStrike})
		}
		for i := 0; i < 60; i++ {
			g.fish(0, FishCommand{Kind: FishReel, Reeling: i%2 == 0, DragSteps: 1})
			if i == 30 && position == "middle" {
				g.fish(0, FishCommand{Kind: FishStrike})
			}
		}
		if position == "last" {
			g.fish(0, FishCommand{Kind: FishStrike})
		}
		g.tick()
		if fs := g.state(0, 0); fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_FIGHTING {
			t.Fatalf("strike %s among 60 reel messages did not hook the fish: %v", position, fs)
		}
	}
}

// TestCastFloodGetsOneAnswer: many CastRequests in a tick are one request.
func TestCastFloodGetsOneAnswer(t *testing.T) {
	g := newRig(t, 5, 1)
	for i := 0; i < 50; i++ {
		g.fish(0, FishCommand{Kind: FishCast, Yaw: math.Pi, Power: 0.5}) // dry land
	}
	rejections := 0
	for _, m := range g.tick() {
		if m.msg.GetCastRejected() != nil {
			rejections++
		}
	}
	if rejections != 1 {
		t.Fatalf("50 casts in one tick got %d CastRejected, want exactly 1", rejections)
	}
	for _, m := range g.tick() {
		if m.msg.GetCastRejected() != nil {
			t.Fatal("a cast of the previous tick was answered again")
		}
	}
	// The last cast of the tick is the one that counts.
	g.fish(0, FishCommand{Kind: FishCast, Yaw: math.Pi, Power: 0.5})
	g.fish(0, FishCommand{Kind: FishCast, Yaw: 0, Power: 0.5})
	if got := g.tick(); len(got) != 1 || g.state(0, 0) == nil {
		t.Fatalf("land-then-lake casts: %d messages, state %v; want the lake cast accepted", len(got), g.state(0, 0))
	}
}

// TestActionsOfOneTick pins what happens when several different fishing
// messages share a tick. The outcome does not depend on their order.
func TestActionsOfOneTick(t *testing.T) {
	both := func(a, b FishCommand, play func(g *rig, first, second FishCommand)) {
		play(newRig(t, 5, 1), a, b)
		play(newRig(t, 5, 1), b, a)
	}
	cast := FishCommand{Kind: FishCast, Yaw: 0, Power: 0.5}
	strike, retrieve := FishCommand{Kind: FishStrike}, FishCommand{Kind: FishRetrieve}

	// Idle: a strike or retrieve next to a cast refers to no cast and does
	// nothing; the new cast stands.
	for _, other := range []FishCommand{strike, retrieve} {
		both(cast, other, func(g *rig, first, second FishCommand) {
			g.fish(0, first)
			g.fish(0, second)
			got := g.tick()
			if findResult(got, g.ids[0]) != nil || g.state(0, 0).GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_CASTING {
				t.Fatalf("idle, %v+%v in one tick: result %v, state %v; want a running cast", first.Kind, second.Kind, findResult(got, g.ids[0]), g.state(0, 0))
			}
		})
	}
	// Fishing: the retrieve ends the cast; the cast of the same tick is
	// refused because the line was still out when it was made.
	both(cast, retrieve, func(g *rig, first, second FishCommand) {
		g.cast(0)
		g.tick()
		g.fish(0, first)
		g.fish(0, second)
		got := g.tick()
		rejected := false
		for _, m := range got {
			if m.msg.GetCastRejected().GetReason() == ufjv1.CastRejected_REASON_ALREADY_FISHING {
				rejected = true
			}
		}
		if res := findResult(got, g.ids[0]); res.GetOutcome() != ufjv1.FishingResult_OUTCOME_RETRIEVED || !rejected || g.state(0, 0) != nil {
			t.Fatalf("fishing, cast+retrieve: result %v, rejected %v, state %v", res, rejected, g.state(0, 0))
		}
	})
	// Biting: strike and retrieve together are a strike.
	both(strike, retrieve, func(g *rig, first, second FishCommand) {
		g.toBite(0)
		g.fish(0, first)
		g.fish(0, second)
		if res := findResult(g.tick(), g.ids[0]); res.GetOutcome() != ufjv1.FishingResult_OUTCOME_MISS_EARLY {
			t.Fatalf("biting, strike+retrieve at once: %v, want the strike judged (MISS_EARLY)", res)
		}
	})
	// Fishing messages of an idle player change nothing.
	g := newRig(t, 5, 1)
	g.fish(0, FishCommand{Kind: FishReel, Reeling: true, DragSteps: 3})
	g.fish(0, retrieve)
	g.fish(0, strike)
	if got := g.tick(); len(got) != 1 || g.state(0, 0) != nil {
		t.Fatalf("idle player's reel/retrieve/strike produced %d messages", len(got))
	}
}

// TestCastCooldownOnTheWire: after any result a new cast is refused with
// TOO_SOON until the cooldown has passed, at the exact tick, and a client
// that spams cast and retrieve produces about one result per second.
func TestCastCooldownOnTheWire(t *testing.T) {
	g := newRig(t, 5, 2)
	cooldown := uint64(math.Ceil(loadData(t).Fishing.CastCooldownS * TickRateHz))
	if cooldown < 2 {
		t.Fatalf("cast.cooldownS gives %d ticks; the test needs at least 2", cooldown)
	}
	reason := func(tick []received) (ufjv1.CastRejected_Reason, bool) {
		for _, m := range tick {
			if cr := m.msg.GetCastRejected(); cr != nil {
				return cr.GetReason(), true
			}
		}
		return 0, false
	}
	// First cast: not delayed.
	g.cast(0)
	if _, rejected := reason(g.tick()); rejected {
		t.Fatal("the first cast after joining was rejected")
	}
	g.fish(0, FishCommand{Kind: FishRetrieve})
	if findResult(g.tick(), g.ids[0]) == nil {
		t.Fatal("no result")
	}
	resultTick := g.r.tick
	// Ticks R+1 .. R+cooldown-1: TOO_SOON, and it wins over moving, bad
	// input and a bad target.
	for g.r.tick+1 < resultTick+cooldown {
		switch (g.r.tick - resultTick) % 3 {
		case 0:
			g.cast(0)
		case 1:
			g.move(0, 1, 0)
			g.fish(0, FishCommand{Kind: FishCast, Yaw: math.NaN(), Power: 0.5})
		case 2:
			g.fish(0, FishCommand{Kind: FishCast, Yaw: math.Pi, Power: 0.5})
		}
		got, rejected := reason(g.tick())
		if !rejected || got != ufjv1.CastRejected_REASON_TOO_SOON {
			t.Fatalf("cast in tick R+%d: rejection %v (present=%v), want TOO_SOON", g.r.tick-resultTick, got, rejected)
		}
		if g.state(0, 0) != nil {
			t.Fatal("a cast refused as too soon started anyway")
		}
	}
	// Let the movement of the loop above come to rest before the spam part.
	for g.r.isMoving(g.r.players[0]) {
		g.tick()
	}

	// The exact boundary, without movement in the way.
	h := newRig(t, 6, 1)
	h.cast(0)
	h.tick()
	h.fish(0, FishCommand{Kind: FishRetrieve})
	h.tick()
	r0 := h.r.tick
	for h.r.tick+1 < r0+cooldown {
		h.cast(0)
		if got, rejected := reason(h.tick()); !rejected || got != ufjv1.CastRejected_REASON_TOO_SOON {
			t.Fatalf("tick R+%d: %v, want TOO_SOON", h.r.tick-r0, got)
		}
	}
	h.cast(0)
	if got, rejected := reason(h.tick()); rejected || h.state(0, 0) == nil || h.r.tick != r0+cooldown {
		t.Fatalf("tick R+%d: rejected=%v (%v), state %v; want the cast accepted exactly here", h.r.tick-r0, rejected, got, h.state(0, 0))
	}

	// Spam: cast and retrieve in every tick for 20 seconds. The bystander
	// (player 1 of rig g) counts what the session broadcasts.
	mark := len(g.got[1])
	const seconds = 20
	for i := 0; i < seconds*TickRateHz; i++ {
		g.cast(0)
		g.fish(0, FishCommand{Kind: FishRetrieve})
		g.tick()
	}
	// What the bystander was sent, by kind. The test is about results:
	// about one per second, however fast the other connection spams.
	results, snapshots, signs := 0, 0, 0
	bystander := g.r.players[1].state
	for _, m := range g.got[1][mark:] {
		switch {
		case m.msg.GetFishingResult() != nil:
			results++
		case m.msg.GetSnapshot() != nil:
			snapshots++
		case m.msg.GetSurfaceSign() != nil:
			// The lake goes on showing signs; each one must be in sight.
			signs++
			sg := m.msg.GetSurfaceSign()
			if d := math.Hypot(float64(sg.GetX())-bystander.X, float64(sg.GetZ())-bystander.Z); d >= g.r.viewM {
				t.Fatalf("the bystander was sent a sign %.1f m away (view %.0f m)", d, g.r.viewM)
			}
		case m.msg.GetCastRejected() != nil:
			t.Fatal("the bystander received someone else's CastRejected")
		default:
			t.Fatalf("the bystander received an unexpected %v", m.msg)
		}
	}
	if results < seconds-2 || results > seconds+1 {
		t.Fatalf("%d FishingResult in %d s of cast/retrieve spam, want about one per second", results, seconds)
	}
	if snapshots != seconds*TickRateHz {
		t.Fatalf("%d snapshots in %d ticks, want exactly one per tick", snapshots, seconds*TickRateHz)
	}
	// Signs are few: a handful a minute, not a flood caused by the spam.
	if signs > seconds {
		t.Fatalf("%d surface signs in %d s; the spam must not multiply them", signs, seconds)
	}
}

// A player who leaves (LeaveSession) mid-cast is removed at once and the
// cast is abandoned: one result for everyone, then PlayerLeft.
func TestLeaveWhileFishingAbandonsTheCast(t *testing.T) {
	for _, phase := range []string{"waiting", "fighting"} {
		t.Run(phase, func(t *testing.T) {
			g := newRig(t, 3, 2)
			if phase == "fighting" {
				g.hook(0)
			} else {
				g.cast(0)
			}
			// The one who stays also fishes. Their float lands only now, so
			// no fish can bite it within the few ticks this test looks at
			// (a bait is left alone for fishAi.landingSettleS first).
			g.toWaiting(1)
			want := map[string]ufjv1.FishingPhase{"waiting": ufjv1.FishingPhase_FISHING_PHASE_WAITING, "fighting": ufjv1.FishingPhase_FISHING_PHASE_FIGHTING}[phase]
			if fs := g.state(1, 0); fs == nil || fs.GetPhase() != want {
				t.Fatalf("test bug: the leaver is in state %v, want phase %v", fs, want)
			}
			stayer := g.state(1, 1)
			if stayer == nil || stayer.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_WAITING {
				t.Fatalf("test bug: the one who stays is in state %v, want a float on the water", stayer)
			}
			mark := len(g.got[1])

			g.r.leave(g.ids[0], ReasonLeft)
			g.collect()
			for i := 0; i < 5; i++ {
				g.r.step()
				g.collect()
			}
			left, results := 0, 0
			wantOutcome := map[string]ufjv1.FishingResult_Outcome{
				"waiting": ufjv1.FishingResult_OUTCOME_RETRIEVED, "fighting": ufjv1.FishingResult_OUTCOME_ABANDONED}[phase]
			for _, m := range g.got[1][mark:] {
				if m.msg.GetBiteSignal().GetPlayerId() == g.ids[0] {
					t.Fatalf("a player who left produced %v", m.msg)
				}
				if r := m.msg.GetFishingResult(); r != nil {
					// The cast is abandoned, once, before PlayerLeft; a
					// hooked fish shows its species and never its weight.
					results++
					if r.GetPlayerId() != g.ids[0] || r.GetOutcome() != wantOutcome || r.GetWeightG() != 0 || left != 0 ||
						(phase == "fighting") != (r.GetSpeciesId() != "") {
						t.Fatalf("result of the leaver = %v (after %d PlayerLeft), want %v", r, left, wantOutcome)
					}
				}
				if m.msg.GetPlayerLeft() != nil {
					left++
				}
				for _, fs := range m.msg.GetSnapshot().GetFishing() {
					if fs.GetPlayerId() == g.ids[0] {
						t.Fatalf("snapshot after leave still has the leaver's fishing entry")
					}
				}
			}
			if left != 1 || results != 1 {
				t.Fatalf("PlayerLeft received %d times and results %d, want 1 and 1", left, results)
			}
			// The other angler carries on untouched.
			now := g.state(1, 1)
			if now == nil || now.GetPhase() != stayer.GetPhase() || now.GetFloatX() != stayer.GetFloatX() || now.GetFloatZ() != stayer.GetFloatZ() {
				t.Fatalf("the remaining angler was disturbed: before %v, after %v", stayer, now)
			}
		})
	}
}

// floatTrace is what one bite looks like to a client: the tick offset of the
// BiteSignal from the cast and the pose of every tick of the bite.
type floatTrace struct {
	biteAfter uint64
	poses     [][3]float32
	outcome   ufjv1.FishingResult_Outcome
}

// watch casts for the given players in the same tick and records each one's
// first bite to its result, nobody striking.
func watch(g *rig, players ...int) []floatTrace {
	g.t.Helper()
	start := g.r.tick
	traces := make([]floatTrace, len(players))
	done := 0
	for _, i := range players {
		g.cast(i)
	}
	for tick := 0; tick < waitLimit+30*TickRateHz && done < len(players); tick++ {
		got := g.tick()
		for n, i := range players {
			if traces[n].outcome != 0 {
				continue
			}
			if b := findBite(got, g.ids[i]); b != nil {
				traces[n].biteAfter = b.GetStartTick() - start
			}
			if fs := g.state(0, i); fs.GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_BITING {
				traces[n].poses = append(traces[n].poses, [3]float32{fs.GetFloatDy(), fs.GetFloatDx(), fs.GetFloatTilt()})
			}
			if r := findResult(got, g.ids[i]); r != nil {
				traces[n].outcome = r.GetOutcome()
				done++
			}
		}
	}
	if done != len(players) {
		g.t.Fatalf("only %d of %d casts ended", done, len(players))
	}
	return traces
}

// TestRoomIsDeterministic: with the streams injected, the same play gives
// the same bites, poses and results; the room adds no randomness of its own.
// (Anglers are no longer independent of each other: they share the fish of
// the lake, which is the point of T33-T35.)
func TestRoomIsDeterministic(t *testing.T) {
	first := watch(newRig(t, 20, 2), 0, 1)
	if again := watch(newRig(t, 20, 2), 0, 1); !reflect.DeepEqual(again, first) {
		t.Fatal("two rooms with the same injected streams played differently")
	}
	for i := 0; i < 2; i++ {
		if len(first[i].poses) < 30 {
			t.Fatalf("player %d: only %d poses recorded", i, len(first[i].poses))
		}
	}
	if other := watch(newRig(t, 21, 2), 0, 1); reflect.DeepEqual(other, first) {
		t.Fatal("different streams played identically")
	}
}

// TestFloatPoseIsTheCurrentTickOnly: over a whole bite, the pose every
// player receives is the angler's pose of that same tick, nothing is sent
// outside the bite, and the pose really moves.
func TestFloatPoseIsTheCurrentTickOnly(t *testing.T) {
	moved := 0
	for seed := uint32(1); seed <= 12; seed++ {
		g := newRig(t, seed, 2)
		g.cast(0)
		for ticks := 0; ; ticks++ {
			got := g.tick()
			view := g.r.players[0].angler.View()
			for viewer := 0; viewer < 2; viewer++ {
				fs := g.state(viewer, 0)
				if fs == nil {
					continue
				}
				if fs.GetFloatDy() != float32(view.FloatDy) || fs.GetFloatDx() != float32(view.FloatDx) || fs.GetFloatTilt() != float32(view.FloatTilt) {
					t.Fatalf("seed %d tick %d viewer %d: pose on the wire (%v, %v, %v) is not the angler's pose of this tick (%v, %v, %v)",
						seed, g.r.tick, viewer, fs.GetFloatDy(), fs.GetFloatDx(), fs.GetFloatTilt(), view.FloatDy, view.FloatDx, view.FloatTilt)
				}
				biting := fs.GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_BITING
				if !biting && (fs.GetFloatDy() != 0 || fs.GetFloatDx() != 0 || fs.GetFloatTilt() != 0) {
					t.Fatalf("seed %d: float pose sent outside a bite: %v", seed, fs)
				}
				if biting && viewer == 0 && (fs.GetFloatDy() != 0 || fs.GetFloatDx() != 0 || fs.GetFloatTilt() != 0) {
					moved++
				}
			}
			// Every frame of a tick is small: a snapshot with one fishing
			// entry and two players has no room for a script.
			for _, m := range got {
				if len(m.raw) > 200 {
					t.Fatalf("seed %d: a %d-byte frame during a bite: %v", seed, len(m.raw), m.msg)
				}
			}
			if findResult(got, g.ids[0]) != nil {
				break
			}
			if ticks > waitLimit+30*TickRateHz {
				t.Fatal("cast never ended")
			}
		}
	}
	if moved < 100 {
		t.Fatalf("the float moved in only %d ticks over 12 bites", moved)
	}
}

// TestProductionStreamsAreSecure: without an injected source every angler
// gets its own unpredictable stream, never the 32-bit reference generator.
func TestProductionStreamsAreSecure(t *testing.T) {
	data := loadData(t)
	cfg := DefaultConfig()
	if cfg.NewRand != nil {
		t.Fatal("the default config injects a stream source")
	}
	fishCfg, err := fishing.NewConfig(data, lakeID, cfg.TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	r := roomForTest(t, data, data.Zones[lakeID], fishCfg, mustPond(data), cfg)
	a, b := r.newRand(), r.newRand()
	if _, weak := a.(*fishing.RNG); weak {
		t.Fatal("the production stream is the 32-bit reference generator")
	}
	same := 0
	for i := 0; i < 200; i++ {
		if a.Float64() == b.Float64() {
			same++
		}
	}
	if same > 1 {
		t.Fatalf("two production streams agree on %d of 200 values", same)
	}

	// Eight anglers cast in the same tick: with independent streams their
	// bites do not come in the same tick.
	g := &rig{t: t, r: r}
	for i := 0; i < 8; i++ {
		g.join()
	}
	for i := 0; i < 8; i++ {
		g.cast(i)
	}
	biteTicks := map[uint64]bool{}
	for tick := 0; tick < waitLimit && len(biteTicks) < 3; tick++ {
		for _, m := range g.tick() {
			if b := m.msg.GetBiteSignal(); b != nil {
				biteTicks[b.GetStartTick()] = true
			}
		}
	}
	if len(biteTicks) < 3 {
		t.Fatalf("bites of eight anglers fell on %d distinct ticks", len(biteTicks))
	}
}

// TestAnglerKeepsItsStreamAndDrag: one stream per angler for its whole life
// (no reseeding between casts), and the drag setting survives a result.
func TestAnglerKeepsItsStreamAndDrag(t *testing.T) {
	g := newRig(t, 50, 1)
	made := 0
	inner := g.r.newRand
	g.r.newRand = func() fishing.Rand { made++; return inner() }
	g.cast(0)
	g.tick()
	g.fish(0, FishCommand{Kind: FishReel, DragSteps: 3})
	g.tick()
	drag := g.state(0, 0).GetDragN()
	g.fish(0, FishCommand{Kind: FishRetrieve})
	if findResult(g.tick(), g.ids[0]) == nil {
		t.Fatal("no result")
	}
	for cast := 0; cast < 3; cast++ {
		for g.r.players[0].angler.CastCooldown() > 0 {
			g.tick()
		}
		g.cast(0)
		g.tick()
		if got := g.state(0, 0).GetDragN(); got != drag {
			t.Fatalf("drag %v after a result, want the %v the player set", got, drag)
		}
		g.fish(0, FishCommand{Kind: FishRetrieve})
		g.tick()
	}
	if made != 0 {
		t.Fatalf("%d new streams were created after the join; an angler keeps its stream", made)
	}
	// A player who joins later gets a stream of their own.
	g.join()
	if made != 1 {
		t.Fatalf("a new player caused %d new streams, want 1", made)
	}
}

// TestNoWeakGeneratorOnTheProductionPath reads the source: outside tests and
// outside the file that defines it, nothing may construct the mulberry32
// generator or import math/rand directly.
func TestNoWeakGeneratorOnTheProductionPath(t *testing.T) {
	root := filepath.Join("..", "..")
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if filepath.ToSlash(path) == "../../internal/fishing/rng.go" {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		for _, bad := range []string{"NewRNG(", "RNG{", "fishing.RNG", "\"math/rand"} {
			if bytes.Contains(src, []byte(bad)) {
				t.Errorf("%s uses %s: a predictable generator on a non-test path", path, bad)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 20 {
		t.Fatalf("only %d source files checked; the walk is looking in the wrong place", checked)
	}
}

// stubAngler is an angler that reports whatever view it is told to.
type stubAngler struct {
	view  fishing.View
	event fishing.Event
	ticks int
}

func (s *stubAngler) Cast(_, _, _, _ float64, _ gamedata.Method) fishing.CastResult {
	return fishing.CastAccepted
}
func (s *stubAngler) CastCooldown() uint32           { return 0 }
func (s *stubAngler) OfferBite(string, float64) bool { return false }
func (s *stubAngler) Strike()                        {}
func (s *stubAngler) Retrieve()                      {}
func (s *stubAngler) SetReeling(bool)                {}
func (s *stubAngler) AdjustDrag(int)                 {}
func (s *stubAngler) SetFrozen(bool)                 {}
func (s *stubAngler) Abandon() fishing.Event         { return fishing.Event{} }
func (s *stubAngler) Tick() fishing.Event {
	s.ticks++
	ev := s.event
	s.event = fishing.Event{}
	return ev
}
func (s *stubAngler) View() fishing.View { return s.view }

func TestEveryAnglerTicksExactlyOncePerTick(t *testing.T) {
	r := newTestRoom(t)
	var stubs []*stubAngler
	r.newAngler = func(fishing.Rand) angler {
		s := &stubAngler{}
		stubs = append(stubs, s)
		return s
	}
	_, p1 := mustJoin(t, r, "An")
	mustJoin(t, r, "Binh")
	mustJoin(t, r, "Chi")
	stubs[1].view = fishing.View{Phase: fishing.PhaseWaiting, Method: gamedata.MethodFloat} // one fishing, two idle
	for i := 0; i < 25; i++ {
		r.step()
	}
	drain(t, p1)
	for i, s := range stubs {
		if s.ticks != 25 {
			t.Fatalf("angler %d ticked %d times in 25 ticks", i, s.ticks)
		}
	}
}

func TestNonFiniteViewIsNeverSent(t *testing.T) {
	bad := map[string]func(v *fishing.View){
		"NaN tension":       func(v *fishing.View) { v.TensionN = math.NaN() },
		"infinite fish x":   func(v *fishing.View) { v.FishX = math.Inf(1) },
		"-infinite line":    func(v *fishing.View) { v.LineOutM = math.Inf(-1) },
		"beyond float32":    func(v *fishing.View) { v.BreakN = 1e300 },
		"NaN float z":       func(v *fishing.View) { v.FloatZ = math.NaN() },
		"NaN drag":          func(v *fishing.View) { v.DragN = math.NaN() },
		"NaN slip":          func(v *fishing.View) { v.SlipSpeedMs = math.NaN() },
		"NaN reel speed":    func(v *fishing.View) { v.ReelSpeedMs = math.NaN() },
		"NaN spool":         func(v *fishing.View) { v.SpoolCapacityM = math.NaN() },
		"NaN fish z":        func(v *fishing.View) { v.FishZ = math.NaN() },
		"NaN float x":       func(v *fishing.View) { v.FloatX = math.NaN() },
		"NaN float dy":      func(v *fishing.View) { v.FloatDy = math.NaN() },
		"infinite float dx": func(v *fishing.View) { v.FloatDx = math.Inf(1) },
		"NaN float tilt":    func(v *fishing.View) { v.FloatTilt = math.NaN() },
		"unknown phase":     func(v *fishing.View) { v.Phase = fishing.Phase(99) },
		"NaN tip dy":        func(v *fishing.View) { v.TipDy = math.NaN() },
		"no method":         func(v *fishing.View) { v.Method = "" },
		"unknown method":    func(v *fishing.View) { v.Method = "spinning" },
	}
	for name, corrupt := range bad {
		t.Run(name, func(t *testing.T) {
			r := newTestRoom(t)
			var stubs []*stubAngler
			r.newAngler = func(fishing.Rand) angler {
				s := &stubAngler{}
				stubs = append(stubs, s)
				return s
			}
			id, peer := mustJoin(t, r, "An")
			drain(t, peer)
			stubs[0].view = fishing.View{Phase: fishing.PhaseFighting, TensionN: 10, BreakN: 42, LineOutM: 12, SpoolCapacityM: 50, FloatX: 1, FloatZ: 30, DragN: 16, Method: gamedata.MethodFloat}
			if snap := stepSnapshot(t, r, peer); len(snap.GetFishing()) != 1 {
				t.Fatalf("a healthy view was not sent: %v", snap)
			}
			corrupt(&stubs[0].view)
			snap := stepSnapshot(t, r, peer)
			if len(snap.GetFishing()) != 0 {
				t.Fatalf("a corrupt view reached the wire: %v", snap.GetFishing())
			}
			if r.counters.fishResets != 1 || len(stubs) != 2 || r.find(id).angler != angler(stubs[1]) {
				t.Fatalf("angler was not replaced: resets=%d, anglers created=%d", r.counters.fishResets, len(stubs))
			}
			// The player and the session carry on.
			if snap := stepSnapshot(t, r, peer); len(snap.GetPlayers()) != 1 || len(snap.GetFishing()) != 0 {
				t.Fatalf("session did not carry on: %v", snap)
			}
		})
	}

}

// TestWireFishingStateMapsEveryField fills every field of a View with its
// own value and requires every field of the wire message to carry it.
func TestWireFishingStateMapsEveryField(t *testing.T) {
	v := fishing.View{
		Phase: fishing.PhaseFighting, PhaseTicks: 77,
		FloatX: 1.5, FloatZ: 2.5, DragN: 3.5, Reeling: true,
		FishX: 4.5, FishZ: 5.5, TensionN: 6.5, BreakN: 7.5, LineOutM: 8.5, SpoolCapacityM: 9.5,
		SlipSpeedMs: 10.5, ReelSpeedMs: 11.5, Wearing: true, Exhausted: true, Thrashing: true,
		FloatDy: -12.5, FloatDx: 13.5, FloatTilt: 0.5,
		Method: gamedata.MethodBottom, TipDy: -14.5,
	}
	// Guard: a field added to View must be added to this test and the mapping.
	if n := reflect.TypeOf(v).NumField(); n != 22 {
		t.Fatalf("fishing.View has %d fields; this test and wireFishingState know 22", n)
	}
	fs, ok := wireFishingState(9, v)
	if !ok {
		t.Fatal("a finite view was refused")
	}
	want := &ufjv1.FishingState{
		PlayerId: 9, Phase: ufjv1.FishingPhase_FISHING_PHASE_FIGHTING, PhaseTicks: 77,
		FloatX: 1.5, FloatZ: 2.5, DragN: 3.5, Reeling: true,
		FishX: 4.5, FishZ: 5.5, TensionN: 6.5, BreakN: 7.5, LineOutM: 8.5, SpoolCapacityM: 9.5,
		SlipSpeedMs: 10.5, ReelSpeedMs: 11.5, Wearing: true, Exhausted: true, Thrashing: true,
		FloatDy: -12.5, FloatDx: 13.5, FloatTilt: 0.5,
		Method: ufjv1.FishingMethod_FISHING_METHOD_BOTTOM, TipDy: -14.5,
	}
	if !proto.Equal(fs, want) {
		t.Fatalf("got  %v\nwant %v", fs, want)
	}
	// Every field of the wire message is set, so none was forgotten.
	fields := fs.ProtoReflect().Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		if !fs.ProtoReflect().Has(fields.Get(i)) {
			t.Errorf("FishingState.%s is not filled from the view", fields.Get(i).Name())
		}
	}
}

func TestWireEnumMappings(t *testing.T) {
	phases := map[fishing.Phase]ufjv1.FishingPhase{
		fishing.PhaseCasting:  ufjv1.FishingPhase_FISHING_PHASE_CASTING,
		fishing.PhaseWaiting:  ufjv1.FishingPhase_FISHING_PHASE_WAITING,
		fishing.PhaseBiting:   ufjv1.FishingPhase_FISHING_PHASE_BITING,
		fishing.PhaseFighting: ufjv1.FishingPhase_FISHING_PHASE_FIGHTING,
	}
	for in, want := range phases {
		if got, ok := wirePhase(in); !ok || got != want {
			t.Errorf("wirePhase(%v) = %v, %v; want %v", in, got, ok, want)
		}
	}
	if _, ok := wirePhase(fishing.PhaseIdle); ok {
		t.Error("idle has no wire phase")
	}
	// Methods: the server never sends UNSPECIFIED, and reads it as float.
	for in, want := range map[gamedata.Method]ufjv1.FishingMethod{
		gamedata.MethodFloat:  ufjv1.FishingMethod_FISHING_METHOD_FLOAT,
		gamedata.MethodBottom: ufjv1.FishingMethod_FISHING_METHOD_BOTTOM,
	} {
		if got, ok := wireMethod(in); !ok || got != want {
			t.Errorf("wireMethod(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, in := range []gamedata.Method{"", "spinning"} {
		if _, ok := wireMethod(in); ok {
			t.Errorf("wireMethod(%q) has a wire value", in)
		}
	}
	for in, want := range map[ufjv1.FishingMethod]gamedata.Method{
		ufjv1.FishingMethod_FISHING_METHOD_UNSPECIFIED: gamedata.MethodFloat,
		ufjv1.FishingMethod_FISHING_METHOD_FLOAT:       gamedata.MethodFloat,
		ufjv1.FishingMethod_FISHING_METHOD_BOTTOM:      gamedata.MethodBottom,
	} {
		if got, ok := methodFromWire(in); !ok || got != want {
			t.Errorf("methodFromWire(%v) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []ufjv1.FishingMethod{3, 99, -1, math.MaxInt32, math.MinInt32} {
		if got, ok := methodFromWire(in); ok || got != "" {
			t.Errorf("methodFromWire(%d) = %q, %v; want no method", in, got, ok)
		}
	}
	outcomes := map[fishing.Outcome]ufjv1.FishingResult_Outcome{
		fishing.OutcomeNone:       ufjv1.FishingResult_OUTCOME_UNSPECIFIED,
		fishing.OutcomeLanded:     ufjv1.FishingResult_OUTCOME_LANDED,
		fishing.OutcomeLineBreak:  ufjv1.FishingResult_OUTCOME_LINE_BREAK,
		fishing.OutcomeHookLost:   ufjv1.FishingResult_OUTCOME_HOOK_LOST,
		fishing.OutcomeMissEarly:  ufjv1.FishingResult_OUTCOME_MISS_EARLY,
		fishing.OutcomeMissLate:   ufjv1.FishingResult_OUTCOME_MISS_LATE,
		fishing.OutcomeBaitStolen: ufjv1.FishingResult_OUTCOME_BAIT_STOLEN,
		fishing.OutcomeRetrieved:  ufjv1.FishingResult_OUTCOME_RETRIEVED,
		fishing.Outcome(200):      ufjv1.FishingResult_OUTCOME_UNSPECIFIED,
	}
	for in, want := range outcomes {
		if got := wireOutcome(in); got != want {
			t.Errorf("wireOutcome(%v) = %v, want %v", in, got, want)
		}
	}
	causes := map[fishing.BreakCause]ufjv1.FishingResult_BreakCause{
		fishing.BreakNone:     ufjv1.FishingResult_BREAK_CAUSE_UNSPECIFIED,
		fishing.BreakOverload: ufjv1.FishingResult_BREAK_CAUSE_OVERLOAD,
		fishing.BreakWorn:     ufjv1.FishingResult_BREAK_CAUSE_WORN,
		fishing.BreakSpool:    ufjv1.FishingResult_BREAK_CAUSE_SPOOL,
	}
	for in, want := range causes {
		if got := wireBreakCause(in); got != want {
			t.Errorf("wireBreakCause(%v) = %v, want %v", in, got, want)
		}
	}
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e39, -1e39} {
		if _, ok := wireFloat(v); ok {
			t.Errorf("wireFloat(%v) accepted", v)
		}
	}
	for _, v := range []float64{0, -1.5, math.MaxFloat32, -math.MaxFloat32, 1e-60} {
		if got, ok := wireFloat(v); !ok || got != float32(v) {
			t.Errorf("wireFloat(%v) = %v, %v", v, got, ok)
		}
	}
}

// BenchmarkTickEightFighting measures one tick with every seat of the lake
// in a fight: 8 anglers x the fight sub-steps, plus encoding the snapshot.
func BenchmarkTickEightFighting(b *testing.B) { benchmarkFighting(b, 8) }

// BenchmarkTickTwentyFourFighting is the projection for a service pond.
func BenchmarkTickTwentyFourFighting(b *testing.B) { benchmarkFighting(b, 24) }

func benchmarkFighting(b *testing.B, players int) {
	data, err := gamedata.Load(gameDataDir)
	if err != nil {
		b.Fatal(err)
	}
	cfg := DefaultConfig()
	// The production stream: the benchmark measures what a live tick costs.
	cfg.NewRand = nil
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
	ids := make([]uint32, players)
	for i := range peers {
		peers[i] = NewPeer(256)
		id, _, _, ok := r.join(joinReq("Bench"), peers[i])
		if !ok {
			b.Fatal("join failed")
		}
		ids[i] = id
	}
	clear := func() {
		for _, p := range peers {
			for len(p.Out()) > 0 {
				<-p.Out()
			}
		}
	}
	// hookAll brings every angler that is not fighting into a fight. It
	// drives the anglers directly and plays the fish AI's part itself (the
	// benchmark measures fight ticks, not the lake), offering the heaviest
	// grass carp, whose fights last longest. Every loop is bounded.
	heavy := data.SpeciesByID("grass_carp")
	hookAll := func() {
		for _, p := range r.players {
			a := p.angler
			for guard := 0; a.View().Phase != fishing.PhaseFighting; guard++ {
				if guard > 5000 {
					b.Fatalf("player %d could not be brought into a fight (phase %v)", p.id, a.View().Phase)
				}
				switch v := a.View(); v.Phase {
				case fishing.PhaseIdle:
					if a.CastCooldown() == 0 {
						a.Cast(p.state.X, p.state.Z, 0, 0.5, gamedata.MethodFloat)
					}
				case fishing.PhaseWaiting:
					if !a.OfferBite(heavy.ID, heavy.WeightKg[1]) {
						b.Fatal("a waiting angler refused the benchmark's fish")
					}
					continue
				case fishing.PhaseBiting:
					if v.FloatTilt >= 0.9 || (v.FloatTilt >= 0.3 && v.FloatDy < 0) || v.FloatDy <= -0.07 {
						a.Strike()
					}
				}
				a.Tick()
			}
		}
	}
	if len(r.players) != players {
		b.Fatalf("%d of %d players in the room", len(r.players), players)
	}
	hookAll()
	clear()
	fighting := func() int {
		n := 0
		for _, p := range r.players {
			if p.angler.View().Phase == fishing.PhaseFighting {
				n++
			}
		}
		return n
	}
	var worst time.Duration
	total := 0
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Every seat must be in a fight before the tick is timed; a fight
		// that just ended is replaced outside the timer.
		if fighting() != players {
			b.StopTimer()
			hookAll()
			b.StartTimer()
		}
		total += fighting()
		start := time.Now()
		r.step()
		if d := time.Since(start); d > worst {
			worst = d
		}
		clear()
	}
	b.ReportMetric(float64(total)/float64(b.N), "fighting/tick")
	b.ReportMetric(float64(worst.Nanoseconds()), "worst-ns")
}

// TestEveryPlayerGetsTheirOwnStream: each join asks the source for a new
// stream and hands exactly that one to the player's angler. A room that
// shared one stream among its players would let one angler's observations
// say something about another's fish.
func TestEveryPlayerGetsTheirOwnStream(t *testing.T) {
	data := loadData(t)
	cfg := DefaultConfig() // production source
	fishCfg, err := fishing.NewConfig(data, lakeID, cfg.TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	r := roomForTest(t, data, data.Zones[lakeID], fishCfg, mustPond(data), cfg)

	var made, given []fishing.Rand
	source, build := r.newRand, r.newAngler
	r.newRand = func() fishing.Rand {
		rng := source()
		made = append(made, rng)
		return rng
	}
	r.newAngler = func(rng fishing.Rand) angler {
		given = append(given, rng)
		return build(rng)
	}
	const players = 4
	for i := 0; i < players; i++ {
		mustJoin(t, r, "p")
	}
	if len(made) != players || len(given) != players {
		t.Fatalf("%d streams made and %d anglers built for %d players", len(made), len(given), players)
	}
	for i := range given {
		if given[i] != made[i] {
			t.Fatalf("player %d's angler was not given the stream made for it", i)
		}
		for j := 0; j < i; j++ {
			if given[i] == given[j] {
				t.Fatalf("players %d and %d share one random stream", j, i)
			}
		}
	}
	// The streams are independent objects with independent output: drawing
	// from one does not advance another.
	first := make([]float64, players)
	for i, rng := range given {
		first[i] = rng.Float64()
	}
	for i := range first {
		for j := 0; j < i; j++ {
			if first[i] == first[j] {
				t.Fatalf("streams of players %d and %d start with the same value", j, i)
			}
		}
	}
}

// TestProductionSourceMakesANewStreamEachTime: the default source itself
// must not hand out one stream twice.
func TestProductionSourceMakesANewStreamEachTime(t *testing.T) {
	data := loadData(t)
	cfg := DefaultConfig()
	fishCfg, err := fishing.NewConfig(data, lakeID, cfg.TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	r := roomForTest(t, data, data.Zones[lakeID], fishCfg, mustPond(data), cfg)
	seen := map[fishing.Rand]bool{}
	for i := 0; i < 16; i++ {
		rng := r.newRand()
		if seen[rng] {
			t.Fatal("the production source returned the same stream object twice")
		}
		seen[rng] = true
	}
}

// TestOutOfRangeDragStepsDoNotDependOnTickBoundaries: an out-of-range
// drag_steps counts as the per-message maximum, in whichever tick its
// neighbours arrive.
func TestOutOfRangeDragStepsDoNotDependOnTickBoundaries(t *testing.T) {
	click := float32(loadData(t).Gear.DragStepN)
	play := func(sameTick bool, steps ...int32) float32 {
		g := newRig(t, 5, 1)
		g.cast(0)
		g.tick()
		start := g.state(0, 0).GetDragN()
		for _, n := range steps {
			g.fish(0, FishCommand{Kind: FishReel, DragSteps: n})
			if !sameTick {
				g.tick()
			}
		}
		g.tick()
		return (g.state(0, 0).GetDragN() - start) / click
	}
	for _, c := range []struct {
		steps []int32
		want  float32 // clicks
	}{
		{[]int32{1000, -3}, 2},  // +5 then -3
		{[]int32{-3, 1000}, 2},  // the other order
		{[]int32{-1000, 4}, -1}, // -5 then +4
		{[]int32{4, -1000}, -1},
		{[]int32{math.MaxInt32, math.MinInt32, 2}, 2},
	} {
		together, apart := play(true, c.steps...), play(false, c.steps...)
		if together != c.want || apart != c.want {
			t.Errorf("drag_steps %v: %v clicks in one tick, %v clicks one per tick; want %v both ways", c.steps, together, apart, c.want)
		}
	}
}

// TestReelInputSentWithTheCast: a ReelInput in the same tick as the cast
// that starts the fishing applies to that cast, in either order, exactly as
// if it had arrived one tick later.
func TestReelInputSentWithTheCast(t *testing.T) {
	gear := loadData(t).Gear
	want := float32(gear.InitialDragN + 2*gear.DragStepN)
	for _, order := range []string{"cast first", "reel first", "one tick apart"} {
		g := newRig(t, 5, 1)
		reel := FishCommand{Kind: FishReel, Reeling: true, DragSteps: 2}
		switch order {
		case "cast first":
			g.cast(0)
			g.fish(0, reel)
		case "reel first":
			g.fish(0, reel)
			g.cast(0)
		case "one tick apart":
			g.cast(0)
			g.tick()
			g.fish(0, reel)
		}
		g.tick()
		fs := g.state(0, 0)
		if fs == nil || !fs.GetReeling() || fs.GetDragN() != want {
			t.Errorf("%s: state %v, want reeling with drag %v", order, fs, want)
		}
		// Applied once, not twice.
		g.tick()
		if got := g.state(0, 0).GetDragN(); got != want {
			t.Errorf("%s: drag moved again to %v", order, got)
		}
	}
	// While already fishing, a refused cast in the tick does not make the
	// reel input count twice.
	g := newRig(t, 5, 1)
	g.cast(0)
	g.tick()
	g.cast(0)
	g.fish(0, FishCommand{Kind: FishReel, Reeling: true, DragSteps: 2})
	g.tick()
	if got := g.state(0, 0).GetDragN(); got != want {
		t.Errorf("reel input next to a refused cast: drag %v, want %v", got, want)
	}
	// A cast refused while idle (dry land) leaves the reel input without
	// effect: there is no cast for it to apply to.
	g = newRig(t, 5, 1)
	g.fish(0, FishCommand{Kind: FishCast, Yaw: math.Pi, Power: 0.5})
	g.fish(0, FishCommand{Kind: FishReel, Reeling: true, DragSteps: 2})
	g.tick()
	for g.r.players[0].angler.CastCooldown() > 0 {
		g.tick()
	}
	g.cast(0)
	g.tick()
	if fs := g.state(0, 0); fs.GetReeling() || fs.GetDragN() != float32(gear.InitialDragN) {
		t.Errorf("reel input next to a cast refused while idle leaked into the next cast: %v", fs)
	}
}
