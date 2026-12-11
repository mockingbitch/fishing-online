package session

import (
	"bytes"
	"math"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ufj/server/internal/fishing"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
)

// Privacy of FishingResult.missed_species_id (docs/design/phase-6-snakehead.md
// section 1, "Test riêng tư bắt buộc"): only the owner of the float learns
// which species let go of the bait. Everyone else receives the result with
// the field empty, byte for byte the frame the room sent before the field
// existed. Run these on the snakehead fixture too:
//
//	go test -count=1 ./internal/session -run 'Missed|ResultFrames' -data.fixture=snakehead-lake

// tickFrames is what player i received in the tick just stepped.
func (g *rig) tickFrames(i int) []received {
	var out []received
	for _, m := range g.got[i] {
		if m.tick == g.r.tick && m.msg.GetSurfaceSign() == nil {
			out = append(out, m)
		}
	}
	return out
}

// resultIn is the frame in frames that carries the FishingResult of id.
func resultIn(frames []received, id uint32) *received {
	for i := range frames {
		if res := frames[i].msg.GetFishingResult(); res != nil && res.GetPlayerId() == id {
			return &frames[i]
		}
	}
	return nil
}

// publicBytes is the frame of a FishingResult message without field 8, the
// way the room encoded it before missed_species_id existed.
func publicBytes(t *testing.T, msg *ufjv1.ServerMessage) []byte {
	t.Helper()
	clone := proto.Clone(msg).(*ufjv1.ServerMessage)
	clone.GetFishingResult().MissedSpeciesId = ""
	raw, err := proto.Marshal(clone)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// missWithOnlookerEvent plays one seed: player 0 gets a bite, player 1
// casts, and then both strike in the same tick: player 0 early or late (by
// want), player 1 at nothing (its own RETRIEVED, or whatever its cast has
// come to). It reports whether the tick holds a result of each player and
// player 0's is the wanted miss.
func missWithOnlookerEvent(g *rig, want ufjv1.FishingResult_Outcome) bool {
	g.t.Helper()
	g.toBite(0)
	g.cast(1)
	g.tick()
	strikeBoth := func() {
		g.fish(0, FishCommand{Kind: FishStrike})
		g.fish(1, FishCommand{Kind: FishStrike})
		g.tick()
	}
	if want == ufjv1.FishingResult_OUTCOME_MISS_EARLY {
		if fs := g.state(0, 0); fs == nil || fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_BITING {
			return false
		}
		strikeBoth()
	} else {
		// strikeLate, with player 1 striking in the same tick.
		triggered, leaned := false, false
		for {
			fs := g.state(0, 0)
			if fs == nil || fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_BITING {
				return false
			}
			if reactiveStrike(fs) {
				triggered = true
			}
			if fs.GetFloatTilt() >= 0.3 {
				leaned = true
			}
			if triggered && ((leaned && fs.GetFloatTilt() < 0.25) || (!leaned && fs.GetFloatDy() > 0)) {
				strikeBoth()
				break
			}
			g.tick()
		}
	}
	own := resultIn(g.tickFrames(0), g.ids[0])
	return own != nil && own.msg.GetFishingResult().GetOutcome() == want && resultIn(g.tickFrames(0), g.ids[1]) != nil
}

// TestMissedSpeciesOnlyToTheOwner: the owner's MISS_EARLY and MISS_LATE share
// their tick with an event of the onlooker. The owner's copy names the
// species in field 8; the onlooker's copy has no field 8 and is byte for byte
// the public frame. Then both players resume: the owner gets its own copy
// again, the onlooker nothing that names a species.
func TestMissedSpeciesOnlyToTheOwner(t *testing.T) {
	for _, want := range []ufjv1.FishingResult_Outcome{ufjv1.FishingResult_OUTCOME_MISS_EARLY, ufjv1.FishingResult_OUTCOME_MISS_LATE} {
		t.Run(want.String(), func(t *testing.T) {
			seeds := 0
			for seed := uint32(1); seed <= 80 && seeds < 3; seed++ {
				g := newRig(t, seed, 2)
				g.r.seat.LostAfter = 150
				if !missWithOnlookerEvent(g, want) {
					checkVisibility(t, g)
					continue
				}
				seeds++
				checkSameTickCopies(t, g)
				checkResumeCopies(t, g)
				checkVisibility(t, g)
			}
			if seeds == 0 {
				t.Fatalf("no %v sharing its tick with an onlooker's result in 80 seeds", want)
			}
		})
	}
}

// checkSameTickCopies compares what owner (0) and onlooker (1) received in
// the tick of the miss.
func checkSameTickCopies(t *testing.T, g *rig) {
	t.Helper()
	ownerTick, onlookerTick := g.tickFrames(0), g.tickFrames(1)
	mine := resultIn(ownerTick, g.ids[0])
	theirs := resultIn(onlookerTick, g.ids[0])
	if theirs == nil {
		t.Fatal("the onlooker did not get the owner's result")
	}
	missed := mine.msg.GetFishingResult().GetMissedSpeciesId()
	if missed == "" {
		t.Fatalf("owner's %v has no missed_species_id", mine.msg.GetFishingResult())
	}
	if !slices.Contains(allSpeciesIDs(t), missed) {
		t.Fatalf("missed_species_id %q is not a species", missed)
	}
	res := theirs.msg.GetFishingResult()
	if res.ProtoReflect().Has(res.ProtoReflect().Descriptor().Fields().ByName("missed_species_id")) {
		t.Fatalf("onlooker's copy carries field 8: %v", res)
	}
	if bytes.Contains(theirs.raw, []byte(missed)) {
		t.Fatalf("onlooker's frame contains %q", missed)
	}
	if want := publicBytes(t, mine.msg); !bytes.Equal(theirs.raw, want) {
		t.Fatalf("onlooker's frame %x differs from the public frame %x", theirs.raw, want)
	}
	if bytes.Equal(theirs.raw, mine.raw) {
		t.Fatal("owner's and onlooker's frames are the same bytes; the owner's should carry field 8")
	}
	// The onlooker's own result of that tick: the same bytes for both.
	a, b := resultIn(ownerTick, g.ids[1]), resultIn(onlookerTick, g.ids[1])
	if a == nil || b == nil || !bytes.Equal(a.raw, b.raw) {
		t.Fatal("the onlooker's own result did not reach both players as the same frame")
	}
	// Same frames in the same order, but for the owner's copy.
	if len(ownerTick) != len(onlookerTick) {
		t.Fatalf("owner got %d frames in the tick, onlooker %d", len(ownerTick), len(onlookerTick))
	}
	for i := range ownerTick {
		x, y := ownerTick[i].raw, onlookerTick[i].raw
		if &ownerTick[i] == mine {
			x = publicBytes(t, mine.msg)
		}
		if !bytes.Equal(x, y) {
			t.Fatalf("frame %d of the tick differs between owner and onlooker", i)
		}
	}
	if g.r.find(g.ids[0]).lastResult == nil || !bytes.Equal(g.r.find(g.ids[0]).lastResult, mine.raw) {
		t.Fatal("the owner's last result is not the owner's copy")
	}
}

// checkResumeCopies resumes the onlooker, then the owner, and checks what the
// new connections got.
func checkResumeCopies(t *testing.T, g *rig) {
	t.Helper()
	ownerFrame := resultIn(g.tickFrames(0), g.ids[0])
	for _, i := range []int{1, 0} {
		p := g.r.find(g.ids[i])
		peer := NewPeer(256)
		if _, _, reason, ok := g.r.join(JoinRequest{ProtocolVersion: CurrentProtocolVersion, ZoneID: lakeID, UserID: p.userID, DisplayName: p.name}, peer); !ok {
			t.Fatalf("resume of player %d refused: %v", i, reason)
		}
		mark := len(g.got[i])
		g.peers[i] = peer
		g.collect()
		got := g.got[i][mark:]
		if len(got) == 0 || got[0].msg.GetWelcome() == nil || !got[0].msg.GetWelcome().GetResumed() {
			t.Fatalf("player %d: resume did not start with a resumed Welcome", i)
		}
		results := 0
		for _, m := range got {
			res := m.msg.GetFishingResult()
			if res == nil {
				continue
			}
			results++
			if res.GetPlayerId() != g.ids[i] {
				t.Fatalf("player %d: resume sent someone else's result %v", i, res)
			}
			if i == 0 && !bytes.Equal(m.raw, ownerFrame.raw) {
				t.Fatalf("owner's resume sent %v, want its own copy of the miss %v", res, ownerFrame.msg.GetFishingResult())
			}
			if i == 1 && res.GetMissedSpeciesId() != "" {
				t.Fatalf("onlooker's resume sent field 8: %v", res)
			}
		}
		if results != 1 {
			t.Fatalf("player %d: resume sent %d results, want its own last one", i, results)
		}
	}
}

// TestResultFramesKeepMissedSpeciesToTheOwner drives the helper behind every
// result path (a tick and remove) with every outcome, and a MissedSpeciesID
// set even where the angler would never set it: public never has field 8,
// own has it only for the two strike misses, and the owner's copy is what a
// resume sends again. broadcastOut gives each recipient its copy.
func TestResultFramesKeepMissedSpeciesToTheOwner(t *testing.T) {
	g := newRig(t, 1, 3)
	species := allSpeciesIDs(t)[0]
	outcomes := []fishing.Outcome{fishing.OutcomeLanded, fishing.OutcomeLineBreak, fishing.OutcomeHookLost,
		fishing.OutcomeMissEarly, fishing.OutcomeMissLate, fishing.OutcomeBaitStolen, fishing.OutcomeRetrieved, fishing.OutcomeAbandoned}
	for _, o := range outcomes {
		p := g.r.find(g.ids[1])
		res := fishing.Result{Outcome: o, MissedSpeciesID: species}
		if o == fishing.OutcomeLanded || o == fishing.OutcomeLineBreak || o == fishing.OutcomeHookLost || o == fishing.OutcomeAbandoned {
			res.SpeciesID = species
		}
		public, own := g.r.resultFrames(p, res)
		pubMsg, ownMsg := &ufjv1.ServerMessage{}, &ufjv1.ServerMessage{}
		if proto.Unmarshal(public, pubMsg) != nil || proto.Unmarshal(own, ownMsg) != nil {
			t.Fatal("undecodable result frame")
		}
		if pubMsg.GetFishingResult().GetMissedSpeciesId() != "" {
			t.Fatalf("%v: public copy has missed_species_id", o)
		}
		isMiss := o == fishing.OutcomeMissEarly || o == fishing.OutcomeMissLate
		if (ownMsg.GetFishingResult().GetMissedSpeciesId() == species) != isMiss {
			t.Fatalf("%v: owner's copy %v", o, ownMsg.GetFishingResult())
		}
		if !isMiss && !bytes.Equal(public, own) {
			t.Fatalf("%v: owner's copy differs from public without a miss", o)
		}
		if !bytes.Equal(publicBytes(t, ownMsg), public) {
			t.Fatalf("%v: public copy is not the owner's copy without field 8", o)
		}
		if !bytes.Equal(p.lastResult, own) {
			t.Fatalf("%v: lastResult is not the owner's copy", o)
		}
		marks := []int{len(g.got[0]), len(g.got[1]), len(g.got[2])}
		g.r.broadcastOut(outFrame{all: public, owner: p.id, own: own})
		g.collect()
		for i := range g.ids {
			got := g.got[i][marks[i]:]
			want := public
			if i == 1 {
				want = own
			}
			if len(got) != 1 || !bytes.Equal(got[0].raw, want) {
				t.Fatalf("%v: player %d got %d frames, not its copy", o, i, len(got))
			}
		}
	}
}

// tryBite casts for player i (again and again while the cast is too soon
// after the last result) and waits for a bite, like toBite, but reports a
// cast that ended without one instead of failing.
func (g *rig) tryBite(i int) bool {
	return g.tryBiteWith(i, FishCommand{Kind: FishCast, Yaw: 0, Power: 0.5})
}

// tryBiteWith is tryBite with the given cast.
func (g *rig) tryBiteWith(i int, cast FishCommand) bool {
	for k := 0; g.r.find(g.ids[i]).angler.View().Phase == fishing.PhaseIdle; k++ {
		if k > 30*TickRateHz {
			return false
		}
		g.fish(i, cast)
		g.tick()
	}
	for n := 0; n < waitLimit; n++ {

		if findBite(g.tick(), g.ids[i]) != nil {
			return true
		}
		if g.r.find(g.ids[i]).angler.View().Phase == fishing.PhaseIdle {
			return false
		}
	}
	return false
}

// tryHook strikes on the float's signal, like hook, and reports whether the
// fish was hooked.
func (g *rig) tryHook(i int) bool {
	for !reactiveStrike(g.state(0, i)) {
		g.tick()
		if fs := g.state(0, i); fs == nil || fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_BITING {
			return false
		}
	}
	g.fish(i, FishCommand{Kind: FishStrike})
	g.tick()
	return g.state(0, i).GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_FIGHTING
}

// TestRemoveSendsNoMissedSpecies: remove() abandons a running cast through
// the same helper. After a miss of the owner, a new cast that is removed
// (biting, or fighting: ABANDONED) reaches everyone as the same frame, and
// nothing the onlooker got names the missed species.
func TestRemoveSendsNoMissedSpecies(t *testing.T) {
	for _, hookFirst := range []bool{false, true} {
		played := false
		for seed := uint32(1); seed <= 60 && !played; seed++ {
			g := newRig(t, seed, 2)
			if !missWithOnlookerEvent(g, ufjv1.FishingResult_OUTCOME_MISS_EARLY) {
				continue
			}
			for g.r.find(g.ids[0]).angler.View().Phase != fishing.PhaseIdle {
				g.tick()
			}
			if !g.tryBite(0) || hookFirst && !g.tryHook(0) {
				continue
			}
			marks := []int{len(g.got[0]), len(g.got[1])}
			if !g.r.remove(g.ids[0], ReasonLeft) {
				t.Fatal("remove did not find the player")
			}
			g.collect()
			a := resultIn(g.got[0][marks[0]:], g.ids[0])
			b := resultIn(g.got[1][marks[1]:], g.ids[0])
			if a == nil || b == nil || !bytes.Equal(a.raw, b.raw) {
				t.Fatalf("hooked=%v: remove's result did not reach owner and onlooker as the same frame", hookFirst)
			}
			wantOutcome := ufjv1.FishingResult_OUTCOME_RETRIEVED
			if hookFirst {
				wantOutcome = ufjv1.FishingResult_OUTCOME_ABANDONED
			}
			if b.msg.GetFishingResult().GetOutcome() != wantOutcome || b.msg.GetFishingResult().GetMissedSpeciesId() != "" {
				t.Fatalf("hooked=%v: remove sent %v", hookFirst, b.msg.GetFishingResult())
			}
			g.ids, g.got, g.peers = g.ids[1:], g.got[1:], g.peers[1:] // the owner is gone; check the onlooker
			checkVisibility(t, g)
			played = true
		}
		if !played {
			t.Fatalf("hooked=%v: no seed reached the remove", hookFirst)
		}
	}
}

// TestSnakeheadMissNamesItOnlyToTheOwner needs -data.fixture=snakehead-lake:
// a real snakehead miss, at dusk on the reed edge, with an onlooker in the
// room. The owner's copy names the snakehead; the onlooker's never does.
func TestSnakeheadMissNamesItOnlyToTheOwner(t *testing.T) {
	data := loadData(t)
	if !slices.Contains(data.Zones[lakeID].Fishing.Species, "snakehead") {
		t.Skip("the lake has no snakehead; run with -data.fixture=snakehead-lake")
	}
	ct, err := data.Fishing.WorldClock.Ticks(TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	// The middle of the last twilight period of the day (dusk).
	dusk := -1
	for i, per := range data.Fishing.WorldClock.Periods {
		if per.Fish == "twilight" {
			dusk = i
		}
	}
	if dusk < 0 {
		t.Fatal("no twilight period")
	}
	end := ct.Day
	if dusk+1 < len(ct.PeriodStart) {
		end = ct.PeriodStart[dusk+1]
	}
	mid := (ct.PeriodStart[dusk] + end) / 2
	start := dayStart(data, testDay).Add(time.Duration(mid) * time.Second / TickRateHz)

	cfg := DefaultConfig()
	cfg.NewRand = countingStreams(7)
	fishCfg, err := fishing.NewConfig(data, lakeID, cfg.TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	var r *room
	cfg.Now = func() time.Time {
		if r == nil {
			return start
		}
		return tickTime(start, r.tick)
	}
	r = roomForTest(t, data, data.Zones[lakeID], fishCfg, mustPond(data), cfg)
	g := &rig{t: t, r: r}
	g.join()
	g.join()
	// Player 0 on the reed edge (the reed spot of the journey measure),
	// casting 10 m out; player 1 stays at its spawn point.
	w := data.Zones[lakeID].World
	sx, sz := w.PointAt(209, -2)
	fx, fz := w.PointAt(209, 10)
	g.place(0, sx, sz)
	span := data.Zones[lakeID].Fishing.CastDistanceM
	dx, dz := fx-sx, fz-sz
	yaw := math.Atan2(dx, dz)
	power := (math.Hypot(dx, dz) - span[0]) / (span[1] - span[0])

	seen := map[string]int{}
	const maxCasts = 400
	for c := 0; c < maxCasts; c++ {
		if !g.tryBiteWith(0, FishCommand{Kind: FishCast, Yaw: yaw, Power: power}) {
			seen["no bite"]++
			continue
		}
		g.fish(0, FishCommand{Kind: FishStrike})
		g.tick()
		mine := resultIn(g.tickFrames(0), g.ids[0])
		if mine == nil {
			// Hooked: play it out and cast again.
			g.fight(0, planCareful)
			continue
		}
		res := mine.msg.GetFishingResult()
		seen[res.GetOutcome().String()+"/"+res.GetMissedSpeciesId()]++
		if res.GetMissedSpeciesId() != "snakehead" {
			for g.r.find(g.ids[0]).angler.View().Phase != fishing.PhaseIdle {
				g.tick()
			}
			continue
		}
		theirs := resultIn(g.tickFrames(1), g.ids[0])
		if theirs == nil || bytes.Contains(theirs.raw, []byte("snakehead")) || !bytes.Equal(theirs.raw, publicBytes(t, mine.msg)) {
			t.Fatalf("onlooker's copy of the snakehead miss: %v", theirs)
		}
		checkVisibility(t, g)
		t.Logf("snakehead %v after %d casts; results seen %v", res.GetOutcome(), c+1, seen)
		return
	}
	t.Fatalf("no snakehead miss in %d casts at dusk on the reed edge; seen %v", maxCasts, seen)
}
