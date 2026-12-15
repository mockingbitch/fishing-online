package session

import (
	"bytes"
	"context"
	"reflect"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"
)

// Tests of section 4 and 7 of docs/design/phase-4-multiplayer.md: one seat
// per account, the four presence states, the frozen fight, seat expiry,
// resume and the catch records. No network, no clock: ticks are stepped
// by hand.

// fakeSink records the catch records the room submits.
type fakeSink struct {
	recs   []store.CatchRecord
	refuse bool
}

func (f *fakeSink) Submit(r store.CatchRecord) bool {
	if f.refuse {
		return false
	}
	f.recs = append(f.recs, r)
	return true
}

var testClock = time.Date(2026, 12, 3, 9, 30, 0, 0, time.UTC)

// seatRig is a rig with the game data's seat durations, the default gear and
// a catch sink. Before every tick, player i sends a standing-still
// PlayerMove when moving[i], else a Ping when pinging[i], else nothing.
type seatRig struct {
	*rig
	moving, pinging []bool
	sink            *fakeSink
	seat            gamedata.SessionTicks
	gear            *gamedata.Gear
	// dataHash is the hash of the rig's game data, which its room's catch
	// records carry.
	dataHash string
}

func newSeatRig(t *testing.T, seed uint32, players int) *seatRig {
	t.Helper()
	g := newRig(t, seed, players)
	data := loadData(t)
	seat, err := data.Fishing.SessionTicks(TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	s := &seatRig{rig: g, moving: make([]bool, players), pinging: make([]bool, players), sink: &fakeSink{}, seat: seat, gear: data.Gear, dataHash: data.Hash}
	for i := range s.moving {
		s.moving[i] = true
	}
	g.r.seat = seat
	g.r.gear = data.Gear
	g.r.catches = s.sink
	g.r.now = func() time.Time { return testClock }
	g.before = func() {
		for i, id := range s.ids {
			if s.r.find(id) == nil {
				continue
			}
			switch {
			case s.moving[i]:
				s.move(i, 0, 0)
			case s.pinging[i]:
				s.r.ping(id, 1)
			}
		}
	}
	if seat.PresentLease != 15 || seat.AwayAfter != 90 || seat.LostAfter != 150 || seat.ReconnectGrace != 600 || seat.HiddenSeat != 9000 {
		t.Fatalf("the tests assume the design's durations at 30 Hz; got %+v", seat)
	}
	return s
}

func (s *seatRig) player(i int) *player {
	s.t.Helper()
	p := s.r.find(s.ids[i])
	if p == nil {
		s.t.Fatalf("player %d is gone", i)
	}
	return p
}

// rejoin joins again as player i's account on a fresh peer.
func (s *seatRig) rejoin(i int, noTakeover bool) (*Peer, uint64, ufjv1.JoinRejected_Reason, bool) {
	s.t.Helper()
	return s.rejoinOn(i, noTakeover, NewPeer(256))
}

func (s *seatRig) rejoinOn(i int, noTakeover bool, peer *Peer) (*Peer, uint64, ufjv1.JoinRejected_Reason, bool) {
	s.t.Helper()
	p := s.player(i)
	id, gen, reason, ok := s.r.join(JoinRequest{
		ProtocolVersion: CurrentProtocolVersion, ZoneID: lakeID,
		UserID: p.userID, DisplayName: p.name, NoTakeover: noTakeover,
	}, peer)
	if ok {
		if id != s.ids[i] {
			s.t.Fatalf("resume gave id %d, want the seat's %d", id, s.ids[i])
		}
		s.collect() // what the old peer still holds
		s.peers[i] = peer
		s.seq[i] = 0
		s.collect()
	}
	return peer, gen, reason, ok
}

// ticks runs n ticks.
func (s *seatRig) ticks(n int) {
	for range n {
		s.tick()
	}
}

func resultsIn(msgs []received, id uint32) []*ufjv1.FishingResult {
	var out []*ufjv1.FishingResult
	for _, m := range msgs {
		if r := m.msg.GetFishingResult(); r != nil && r.GetPlayerId() == id {
			out = append(out, r)
		}
	}
	return out
}

func leftIn(msgs []received, id uint32) int {
	n := 0
	for _, m := range msgs {
		if m.msg.GetPlayerLeft().GetPlayerId() == id && m.msg.GetPlayerLeft() != nil {
			n++
		}
	}
	return n
}

func TestSilentSeatIsTakenOverDespiteNoTakeover(t *testing.T) {
	for _, silence := range []string{"hidden", "lost"} {
		t.Run(silence, func(t *testing.T) {
			s := newSeatRig(t, 51, 2)
			s.ticks(5)
			// Player 0's network dies silently: nothing arrives, and the
			// server still holds the old peer.
			s.moving[0] = false
			n := int(s.seat.AwayAfter)
			if silence == "lost" {
				n = int(s.seat.LostAfter)
			}
			s.ticks(n)
			p0 := s.player(0)
			if p0.peer == nil || p0.peer.Reason() != ReasonNone {
				t.Fatal("test bug: the old peer should still be attached")
			}
			if p0.lost != (silence == "lost") || !stateOf(t, s.last[1], s.ids[0]).GetAway() {
				t.Fatalf("lost=%v away=%v after %d silent ticks", p0.lost, stateOf(t, s.last[1], s.ids[0]).GetAway(), n)
			}
			old := s.peers[0]
			mark1 := len(s.got[1])
			mark0 := len(s.got[0])
			_, gen, reason, ok := s.rejoin(0, true)
			if !ok {
				t.Fatalf("automatic reconnect refused: %v", reason)
			}
			if gen != 2 || old.Reason() != ReasonReplaced {
				t.Fatalf("gen %d, old peer %v; want 2 and replaced", gen, old.Reason())
			}
			w := s.got[0][mark0:]
			var welcome *ufjv1.Welcome
			for _, m := range w {
				if m.msg.GetWelcome() != nil {
					welcome = m.msg.GetWelcome()
				}
			}
			if welcome == nil || !welcome.GetResumed() || welcome.GetPlayerId() != s.ids[0] || welcome.GetSelf().GetLastInputSeq() != 0 {
				t.Fatalf("welcome = %v, want resumed for player %d with last_input_seq 0", welcome, s.ids[0])
			}
			s.moving[0] = true
			s.tick()
			for _, m := range s.got[1][mark1:] {
				if m.msg.GetPlayerJoined() != nil || m.msg.GetPlayerLeft() != nil {
					t.Fatalf("a resume was announced: %v", m.msg)
				}
			}
			if p := s.player(0); p.lost || stateOf(t, s.last[1], s.ids[0]).GetAway() {
				t.Fatal("still lost or away after the resume")
			}
		})
	}
}

func TestNoTakeoverIsRefusedWhileTheSeatIsPlayed(t *testing.T) {
	s := newSeatRig(t, 52, 2)
	s.ticks(10)
	old := s.peers[0]
	peer, _, reason, ok := s.rejoin(0, true)
	if ok || reason != ufjv1.JoinRejected_REASON_ALREADY_PLAYING {
		t.Fatalf("no_takeover on a played seat: ok=%v reason=%v", ok, reason)
	}
	if old.Reason() != ReasonNone || s.player(0).gen != 1 || len(peer.Out()) != 0 {
		t.Fatal("a refused takeover changed something")
	}
	// Without no_takeover the other connection replaces this one.
	_, gen, _, ok := s.rejoin(0, false)
	if !ok || gen != 2 || old.Reason() != ReasonReplaced {
		t.Fatalf("explicit takeover: ok=%v gen=%d old=%v", ok, gen, old.Reason())
	}
	// Right after the resume, before any PlayerMove, the seat counts as
	// played: an automatic reconnect of the replaced tab must not win it
	// back.
	s.moving[0], s.pinging[0] = false, true
	s.ticks(3)
	if _, _, reason, ok := s.rejoin(0, true); ok || reason != ufjv1.JoinRejected_REASON_ALREADY_PLAYING {
		t.Fatalf("no_takeover just after a resume: ok=%v reason=%v", ok, reason)
	}
	// awayAfter later, without a PlayerMove, it may be taken.
	s.ticks(int(s.seat.AwayAfter))
	if _, gen, reason, ok := s.rejoin(0, true); !ok || gen != 3 {
		t.Fatalf("no_takeover on a hidden seat: ok=%v gen=%d reason=%v", ok, gen, reason)
	}
}

func TestPingOnlySeatIsHeldForHiddenSeatThenReleased(t *testing.T) {
	s := newSeatRig(t, 53, 2)
	s.moving[0], s.pinging[0] = false, true
	// The seat was joined at tick 0 and never moved.
	for s.r.tick < uint64(s.seat.HiddenSeat)-1 {
		s.tick()
	}
	p0 := s.player(0)
	if p0.lost || !p0.away || p0.present || p0.peer.Reason() != ReasonNone {
		t.Fatalf("hidden player: lost=%v away=%v present=%v", p0.lost, p0.away, p0.present)
	}
	old := s.peers[0]
	mark := len(s.got[1])
	s.tick()
	if s.r.find(s.ids[0]) != nil {
		t.Fatalf("seat still held at tick %d", s.r.tick)
	}
	if old.Reason() != ReasonSeatReleased {
		t.Fatalf("peer closed with %v, want seat_released (4006)", old.Reason())
	}
	got := s.got[1][mark:]
	if leftIn(got, s.ids[0]) != 1 {
		t.Fatalf("PlayerLeft not sent once: %v", got)
	}
	// Idle when released: Abandon produces nothing.
	if r := resultsIn(got, s.ids[0]); len(r) != 0 {
		t.Fatalf("an idle player's release produced %v", r)
	}
	if s.r.spawnTaken[p0.spawn] || s.r.counters.seatsReleased != 1 {
		t.Fatal("spawn not freed or release not counted")
	}
}

func TestLostSeatIsHeldThenTheFightIsAbandoned(t *testing.T) {
	s := newSeatRig(t, 54, 2)
	s.hook(0)
	s.fish(0, FishCommand{Kind: FishReel, Reeling: true})
	s.ticks(3)
	s.moving[0] = false // nothing arrives any more
	var lostAt uint64
	var frozen fishing.View
	for k := 0; k <= int(s.seat.LostAfter)+1; k++ {
		s.tick()
		p0 := s.player(0)
		if !p0.present && frozen.Phase == fishing.PhaseIdle {
			frozen = p0.angler.View()
		}
		if p0.lost {
			lostAt = s.r.tick
			break
		}
	}
	if lostAt == 0 {
		t.Fatal("player never became lost")
	}
	if frozen.Phase != fishing.PhaseFighting {
		t.Fatalf("frozen view %v, want FIGHTING", frozen.Phase)
	}
	old := s.peers[0]
	mark := len(s.got[1])
	for s.r.find(s.ids[0]) != nil {
		if v := s.player(0).angler.View(); !reflect.DeepEqual(v, frozen) {
			t.Fatalf("the fight moved while the player was away:\n%+v\n%+v", v, frozen)
		}
		s.tick()
		if s.r.tick > lostAt+uint64(s.seat.ReconnectGrace)+1 {
			t.Fatal("seat held past the reconnect grace")
		}
	}
	if s.r.tick != lostAt+uint64(s.seat.ReconnectGrace) {
		t.Fatalf("released at tick %d, want %d", s.r.tick, lostAt+uint64(s.seat.ReconnectGrace))
	}
	got := s.got[1][mark:]
	res := resultsIn(got, s.ids[0])
	if len(res) != 1 || res[0].GetOutcome() != ufjv1.FishingResult_OUTCOME_ABANDONED || res[0].GetSpeciesId() == "" || res[0].GetWeightG() != 0 {
		t.Fatalf("results %v, want one ABANDONED with species and no weight", res)
	}
	if leftIn(got, s.ids[0]) != 1 || old.Reason() != ReasonSeatReleased {
		t.Fatalf("PlayerLeft %d, peer %v", leftIn(got, s.ids[0]), old.Reason())
	}
	// The result comes before PlayerLeft.
	for _, m := range got {
		if m.msg.GetPlayerLeft() != nil {
			t.Fatal("PlayerLeft before the result")
		}
		if m.msg.GetFishingResult() != nil {
			break
		}
	}
	if len(s.sink.recs) != 0 {
		t.Fatalf("an abandoned fish was recorded: %v", s.sink.recs)
	}
}

func TestFightFreezesWithoutPlayerMoveAndResumesExactly(t *testing.T) {
	for seed := uint32(1); seed <= 40; seed++ {
		s := newSeatRig(t, seed, 2)
		s.hook(0)
		s.fish(0, FishCommand{Kind: FishReel, Reeling: true})
		s.ticks(5)
		// Tab hidden: Pings only.
		s.moving[0], s.pinging[0] = false, true
		for s.player(0).present {
			s.tick()
		}
		p0 := s.player(0)
		frozen := p0.angler.View()
		if frozen.Phase != fishing.PhaseFighting {
			continue // the fish got away within the lease; try another
		}
		if frozen.ReelSpeedMs != 0 || frozen.SlipSpeedMs != 0 || frozen.Wearing || !frozen.Reeling {
			t.Fatalf("frozen view shows motion: %+v", frozen)
		}
		entry := s.state(1, 0)
		for range int(s.seat.AwayAfter) {
			s.tick()
			if v := s.player(0).angler.View(); !reflect.DeepEqual(v, frozen) {
				t.Fatalf("seed %d: fight moved while frozen:\n%+v\n%+v", seed, v, frozen)
			}
			if !proto.Equal(s.state(1, 0), entry) {
				t.Fatalf("seed %d: snapshot entry changed while frozen", seed)
			}
		}
		// A resume alone does not restart the fight: the first PlayerMove does.
		if _, _, reason, ok := s.rejoin(0, true); !ok {
			t.Fatalf("resume refused: %v", reason)
		}
		s.ticks(10)
		// The resume drops the old connection's reel wish; nothing else moves.
		resumed := frozen
		resumed.Reeling = false
		if v := s.player(0).angler.View(); !reflect.DeepEqual(v, resumed) || s.player(0).reelWanted {
			t.Fatalf("seed %d: the fight moved after the resume, before a PlayerMove", seed)
		}
		s.moving[0] = true
		s.tick()
		if v := s.player(0).angler.View(); v.PhaseTicks != frozen.PhaseTicks+1 {
			t.Fatalf("seed %d: phase ticks %d after the first move, want %d", seed, v.PhaseTicks, frozen.PhaseTicks+1)
		}
		res := s.fight(0, planCareful)
		if res.GetOutcome() != ufjv1.FishingResult_OUTCOME_LANDED {
			if len(s.sink.recs) != 0 {
				t.Fatalf("%v recorded a catch", res.GetOutcome())
			}
			continue
		}
		if len(s.sink.recs) != 1 {
			t.Fatalf("landed, %d records", len(s.sink.recs))
		}
		rec := s.sink.recs[0]
		want := store.CatchRecord{
			CatchID: rec.CatchID, UserID: s.player(0).userID, SessionID: s.r.sessionID, SessionStartedAt: s.r.startedAt,
			SpeciesID: res.GetSpeciesId(), WeightG: res.GetWeightG(),
			BaitID: s.gear.BaitID, RodID: s.gear.RodID, ReelID: s.gear.ReelID, LineID: s.gear.LineID, HookID: s.gear.HookID,
			Method: "float", LocationID: lakeID, CaughtAt: testClock,
			GameDataSHA256: s.dataHash,
		}
		if rec != want || rec.CatchID == uuid.Nil || rec.SessionID == uuid.Nil || rec.HookID == "" || !gamedata.ValidHash(rec.GameDataSHA256) {
			t.Fatalf("record\n%+v\nwant\n%+v", rec, want)
		}
		if s.player(0).reelWanted {
			t.Fatal("reelWanted survived the result")
		}
		return
	}
	t.Fatal("no seed in 40 landed a fish after a frozen stretch")
}

func TestWaitingAndBitingRunWhileNotPresent(t *testing.T) {
	t.Run("bite and bait stolen", func(t *testing.T) {
		s := newSeatRig(t, 55, 2)
		s.moving[0], s.pinging[0] = false, true
		s.toBite(0) // a bite reaches a float whose owner is not present
		res := findResult(s.tickUntil("end of the bite", 30*TickRateHz, func(tk []received) bool {
			return findResult(tk, s.ids[0]) != nil
		}), s.ids[0])
		if res.GetOutcome() != ufjv1.FishingResult_OUTCOME_BAIT_STOLEN {
			t.Fatalf("unstruck bite while away ended as %v", res.GetOutcome())
		}
	})
	t.Run("late strike", func(t *testing.T) {
		s := newSeatRig(t, 56, 2)
		s.moving[0], s.pinging[0] = false, true
		s.toBite(0)
		if res := findResult(s.strikeLate(0), s.ids[0]); res.GetOutcome() != ufjv1.FishingResult_OUTCOME_MISS_LATE {
			t.Fatalf("late strike while away: %v", res)
		}
	})
}

func TestSeveralSeatsExpireInOneTick(t *testing.T) {
	s := newSeatRig(t, 57, 3)
	s.toWaiting(1) // one of them with a float out
	s.r.leave(s.ids[0], ReasonGone)
	s.r.leave(s.ids[1], ReasonIdle)
	for _, i := range []int{0, 1} {
		if p := s.player(i); p.peer != nil || !p.lost {
			t.Fatalf("player %d not detached", i)
		}
	}
	start := s.r.tick
	mark := len(s.got[2])
	for s.r.tick < start+uint64(s.seat.ReconnectGrace)-1 {
		s.tick()
	}
	if len(s.r.players) != 3 {
		t.Fatal("seats released early")
	}
	s.tick()
	if len(s.r.players) != 1 || s.r.players[0].id != s.ids[2] {
		t.Fatalf("players after expiry: %d", len(s.r.players))
	}
	got := s.got[2][mark:]
	if leftIn(got, s.ids[0]) != 1 || leftIn(got, s.ids[1]) != 1 {
		t.Fatal("PlayerLeft missing")
	}
	if s.r.spawnTaken[0] || s.r.spawnTaken[1] || s.r.pond.HasBait(s.ids[1]) {
		t.Fatal("spawn or bait of a released seat left behind")
	}
	// Shutdown with nobody detached left is trivially fine; with detached
	// players see TestShutdownWithDetachedPlayers.
}

func TestCloseReasonDecidesDetachOrRemove(t *testing.T) {
	cases := map[CloseReason]bool{ // true: removed at once
		ReasonGone: false, ReasonSlow: false, ReasonIdle: false,
		ReasonLeft: true, ReasonLoggedOut: true, ReasonRateLimited: true, ReasonMalformed: true,
	}
	for reason, removed := range cases {
		s := newSeatRig(t, 58, 2)
		s.peers[0].Close(reason)
		s.r.leave(s.ids[0], reason)
		if got := s.r.find(s.ids[0]) == nil; got != removed {
			t.Errorf("%v: removed=%v, want %v", reason, got, removed)
		}
	}
}

func TestShutdownWithDetachedPlayers(t *testing.T) {
	s := newSeatRig(t, 59, 2)
	s.r.leave(s.ids[0], ReasonGone)
	s.tick()
	s.r.closeAll(ReasonShutdown) // must not touch the nil peer
	if s.peers[1].Reason() != ReasonShutdown || len(s.r.players) != 0 {
		t.Fatal("shutdown did not close the connected player")
	}

	h := newHarness(t, nil)
	req := joinReq("An")
	peer := h.mgr.NewPeer()
	m, _, err := h.mgr.Join(context.Background(), signed(h.mgr, req), peer)
	if err != nil || m == nil {
		t.Fatal(err)
	}
	peer.Close(ReasonGone)
	m.Leave(ReasonGone)
	h.tick()
	h.cancel()
	h.mgr.Wait()
}

func TestReelWantedIsClearedByResultsAndNewCasts(t *testing.T) {
	s := newSeatRig(t, 60, 2)
	// A ReelInput while idle is kept as the wish...
	s.fish(0, FishCommand{Kind: FishReel, Reeling: true})
	s.tick()
	if !s.player(0).reelWanted {
		t.Fatal("test bug: reel wish not stored")
	}
	// ...and a cast accepted in a later tick starts with the reel still.
	s.cast(0)
	s.tick()
	if s.player(0).reelWanted || s.player(0).angler.View().Reeling {
		t.Fatal("a new cast started with the reel turning")
	}
	// A ReelInput in the same tick as the cast still counts.
	s.fish(0, FishCommand{Kind: FishRetrieve})
	s.tick()
	s.tickUntil("cooldown", 5*TickRateHz, func([]received) bool { return s.player(0).angler.CastCooldown() == 0 })
	s.cast(0)
	s.fish(0, FishCommand{Kind: FishReel, Reeling: true})
	s.tick()
	if !s.player(0).reelWanted || !s.player(0).angler.View().Reeling {
		t.Fatal("the ReelInput sent with the cast was lost")
	}
	// Every result clears it.
	s.fish(0, FishCommand{Kind: FishRetrieve})
	s.tick()
	if s.player(0).reelWanted {
		t.Fatal("reelWanted survived a result")
	}
}

func TestFlushSlowWithDuplicatesAndNilPeers(t *testing.T) {
	s := newSeatRig(t, 61, 3)
	s.r.leave(s.ids[1], ReasonGone) // detached: nil peer
	// send never lists a player twice.
	tiny := NewPeer(1)
	p2 := s.player(2)
	p2.peer = tiny
	s.r.send(p2, []byte{1})
	s.r.send(p2, []byte{2})
	s.r.send(p2, []byte{3})
	if len(s.r.slow) != 1 {
		t.Fatalf("slow lists %v", s.r.slow)
	}
	// Even if it did, and with a nil peer and an unknown id in the list,
	// flushSlow does not panic.
	s.r.slow = append(s.r.slow, s.ids[2], s.ids[1], s.ids[1], 999)
	s.r.flushSlow()
	if tiny.Reason() != ReasonSlow || s.player(2).peer != nil || s.player(1).peer != nil || len(s.r.slow) != 0 {
		t.Fatal("flushSlow did not detach the slow player")
	}
}

func TestFailedWelcomeChangesNothing(t *testing.T) {
	s := newSeatRig(t, 62, 2)
	s.moving[0] = false
	s.ticks(int(s.seat.AwayAfter) + 1)
	p0 := s.player(0)
	before := *p0
	dead := NewPeer(4)
	dead.Close(ReasonGone)
	if _, _, reason, ok := s.rejoinOn(0, true, dead); ok || reason != ufjv1.JoinRejected_REASON_UNSPECIFIED {
		t.Fatalf("join on a dead peer: ok=%v reason=%v", ok, reason)
	}
	if p0.gen != before.gen || p0.peer != before.peer || p0.peer.Reason() != ReasonNone || p0.joinedTick != before.joinedTick ||
		p0.lastMsgTick != before.lastMsgTick || p0.lost != before.lost {
		t.Fatal("a failed Welcome changed the seat")
	}
}

func TestLastResultIsSentAgainOnlyIfItMayHaveBeenMissed(t *testing.T) {
	resent := func(s *seatRig) []*ufjv1.FishingResult {
		s.t.Helper()
		mark := len(s.got[0])
		if _, _, reason, ok := s.rejoin(0, true); !ok {
			s.t.Fatalf("resume refused: %v", reason)
		}
		return resultsIn(s.got[0][mark:], s.ids[0])
	}
	t.Run("result while away", func(t *testing.T) {
		s := newSeatRig(t, 63, 2)
		s.moving[0], s.pinging[0] = false, true
		s.toBite(0)
		s.tickUntil("bait stolen", 30*TickRateHz, func(tk []received) bool { return findResult(tk, s.ids[0]) != nil })
		last := s.player(0).lastResult
		got := resent(s)
		if len(got) != 1 || got[0].GetOutcome() != ufjv1.FishingResult_OUTCOME_BAIT_STOLEN {
			t.Fatalf("resent %v, want the bait stolen result", got)
		}
		if !bytes.Equal(s.got[0][len(s.got[0])-1].raw, last) {
			t.Fatal("resent frame differs from the original")
		}
	})
	t.Run("result just before the connection died", func(t *testing.T) {
		s := newSeatRig(t, 64, 2)
		s.cast(0)
		s.ticks(3)
		s.fish(0, FishCommand{Kind: FishRetrieve})
		s.tick()
		s.moving[0] = false // the socket dies right after
		s.ticks(int(s.seat.LostAfter) + 30)
		if got := resent(s); len(got) != 1 || got[0].GetOutcome() != ufjv1.FishingResult_OUTCOME_RETRIEVED {
			t.Fatalf("resent %v, want the retrieve", got)
		}
	})
	t.Run("reload long after a result seen while present", func(t *testing.T) {
		s := newSeatRig(t, 65, 2)
		s.cast(0)
		s.ticks(3)
		s.fish(0, FishCommand{Kind: FishRetrieve})
		s.ticks(int(s.seat.LostAfter) + 10) // still present, well after it
		s.moving[0], s.pinging[0] = false, true
		s.ticks(3 * 60 * TickRateHz)
		if got := resent(s); len(got) != 0 {
			t.Fatalf("an old result came back after a reload: %v", got)
		}
	})
}

func TestAbandonWhileBitingEndsTheBite(t *testing.T) {
	s := newSeatRig(t, 66, 2)
	s.toBite(0)
	if !s.r.pond.HasBait(s.ids[0]) {
		t.Fatal("test bug: no bait during the bite")
	}
	mark := len(s.got[1])
	s.r.leave(s.ids[0], ReasonLeft)
	s.collect()
	if s.r.pond.HasBait(s.ids[0]) {
		t.Fatal("bait still in the pond after leaving mid-bite")
	}
	if res := resultsIn(s.got[1][mark:], s.ids[0]); len(res) != 1 || res[0].GetOutcome() != ufjv1.FishingResult_OUTCOME_RETRIEVED {
		t.Fatalf("results %v, want one RETRIEVED", res)
	}
}

func TestLeaveOfAReplacedConnectionIsIgnored(t *testing.T) {
	h := newHarness(t, nil)
	req := joinReq("An")
	p1 := h.mgr.NewPeer()
	m1, _, err := h.mgr.Join(context.Background(), signed(h.mgr, req), p1)
	if err != nil || m1 == nil {
		t.Fatal(err)
	}
	p2 := h.mgr.NewPeer()
	m2, _, err := h.mgr.Join(context.Background(), signed(h.mgr, req), p2)
	if err != nil || m2 == nil {
		t.Fatalf("takeover: %v", err)
	}
	if m2.PlayerID() != m1.PlayerID() || p1.Reason() != ReasonReplaced {
		t.Fatalf("ids %d/%d, old peer %v", m1.PlayerID(), m2.PlayerID(), p1.Reason())
	}
	// The replaced connection ends and says so with the old gen: ignored.
	m1.Leave(ReasonLeft)
	h.tick()
	next(t, p2) // Welcome
	if snap := next(t, p2).GetSnapshot(); len(snap.GetPlayers()) != 1 || p2.Reason() != ReasonNone {
		t.Fatalf("the old connection's Leave removed the seat: %v, peer %v", snap, p2.Reason())
	}
	// Its moves are ignored too; the new connection's count.
	if err := m1.Move(context.Background(), MoveInput{Seq: 1, DirX: 1}); err != nil {
		t.Fatal(err)
	}
	h.tick()
	if st := next(t, p2).GetSnapshot().GetPlayers()[0]; st.GetLastInputSeq() != 0 {
		t.Fatalf("a replaced connection's move was applied: %v", st)
	}
}
