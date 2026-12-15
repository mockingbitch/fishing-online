package session

import (
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ufj/server/internal/fish"
	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
	"github.com/ufj/server/internal/names"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/uuid"
	"github.com/ufj/server/internal/world"
)

const (
	gameDataDir = "../../../../packages/game-data/data"
	lakeID      = "freshwater_lake_01"
)

var quietLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

func loadData(t *testing.T) *gamedata.Data {
	t.Helper()
	// -data.fixture applies fixtures to the real data (gamedatatest.DataDir).
	data, err := gamedata.Load(gamedatatest.DataDir(t, gameDataDir))
	if err != nil {
		t.Fatalf("load game data: %v", err)
	}
	return data
}

func lakeZone(t *testing.T) *gamedata.Zone {
	t.Helper()
	zone := loadData(t).Zones[lakeID]
	if zone == nil {
		t.Fatalf("zone %s missing", lakeID)
	}
	return zone
}

func newTestRoom(t *testing.T) *room {
	t.Helper()
	return newSeededRoom(t, 1)
}

// testDay is the UTC day tests start on (2024-10-04), far from the origin.
const testDay = 20000

// testStart is the wall time tests start at: the middle of the base-density
// period of the day (ClockTicks.Midday, plain daytime) on testDay. Fish
// behave as they did before Phase 6 there and no blend is running.
func testStart(tb testing.TB, data *gamedata.Data) time.Time {
	tb.Helper()
	ct, err := data.Fishing.WorldClock.Ticks(TickRateHz)
	if err != nil {
		tb.Fatal(err)
	}
	return dayStart(data, testDay).Add(time.Duration(ct.Midday) * time.Second / TickRateHz)
}

// dayStart is the wall time at which the game day containing 00:00 UTC of
// UTC day `day` begins.
func dayStart(data *gamedata.Data, day int64) time.Time {
	c := data.Fishing.WorldClock
	base := day * 86400
	phase := ((base-c.OriginUnixS)%int64(c.DayLengthS) + int64(c.DayLengthS)) % int64(c.DayLengthS)
	return time.Unix(base-phase, 0)
}

// mustWorld is the clock and weather setup the Manager would build.
func mustWorld(tb testing.TB, data *gamedata.Data, cfg Config) worldSetup {
	tb.Helper()
	ws, err := newWorldSetup(data, cfg)
	if err != nil {
		tb.Fatal(err)
	}
	return ws
}

// tickTime returns the wall time of tick n of a room created at start.
func tickTime(start time.Time, n uint64) time.Time {
	return start.Add(time.Duration(n) * time.Second / TickRateHz)
}

// roomForTest builds a room as the Manager would. Unless cfg.Now is set, the
// room's wall clock is tied to its own tick, starting at testStart: tests
// never depend on the hour they run at, and the world clock never drifts.
func roomForTest(tb testing.TB, data *gamedata.Data, zone *gamedata.Zone, fishCfg *fishing.Config, pondCfg *fish.Config, cfg Config) *room {
	tb.Helper()
	var r *room
	if cfg.Now == nil {
		start := testStart(tb, data)
		cfg.Now = func() time.Time {
			if r == nil {
				return start
			}
			return tickTime(start, r.tick)
		}
	}
	r = newRoom(zone, fishCfg, pondCfg, mustWorld(tb, data, cfg), cfg, quietLogger)
	// As the Manager does: catch records carry the data's hash.
	r.dataHash = data.Hash
	return r
}

// mustPond builds the fish AI setup of the lake.
func mustPond(data *gamedata.Data) *fish.Config {
	cfg, err := fish.NewConfig(data, lakeID)
	if err != nil {
		panic(err)
	}
	return cfg
}

// countingStreams returns a stream source for tests: the n-th angler gets
// the reference generator seeded with first+n. Reproducible, and nothing a
// live game may use.
func countingStreams(first uint32) func() fishing.Rand {
	next := first
	return func() fishing.Rand {
		seed := next
		next++
		return fishing.NewRNG(seed)
	}
}

// newSeededRoom builds a lake room whose anglers get the fixed streams
// firstSeed, firstSeed+1, ... in join order: fully deterministic.
func newSeededRoom(t *testing.T, firstSeed uint32) *room {
	t.Helper()
	return newSeededRoomData(t, loadData(t), firstSeed)
}

// newSeededRoomData is newSeededRoom on the given game data.
func newSeededRoomData(t *testing.T, data *gamedata.Data, firstSeed uint32) *room {
	t.Helper()
	cfg := DefaultConfig()
	cfg.NewRand = countingStreams(firstSeed)
	fishCfg, err := fishing.NewConfig(data, lakeID, cfg.TickRateHz)
	if err != nil {
		t.Fatalf("fishing.NewConfig: %v", err)
	}
	return roomForTest(t, data, data.Zones[lakeID], fishCfg, mustPond(data), cfg)
}

// testAccounts numbers the accounts of joinReq.
var testAccounts atomic.Uint64

// testUser returns a fresh account id, distinct from every other.
func testUser() uuid.UUID {
	var u uuid.UUID
	binary.BigEndian.PutUint64(u[8:], testAccounts.Add(1))
	u[0] = 0x7e
	return u
}

// joinReq is the JoinSession of a new account.
func joinReq(name string) JoinRequest {
	return JoinRequest{ProtocolVersion: CurrentProtocolVersion, DisplayName: name, ZoneID: lakeID, UserID: testUser()}
}

// mustJoin joins a player with a roomy peer and returns both.
func mustJoin(t *testing.T, r *room, name string) (uint32, *Peer) {
	t.Helper()
	peer := NewPeer(256)
	id, _, reason, ok := r.join(joinReq(name), peer)
	if !ok {
		t.Fatalf("join %q rejected: %v", name, reason)
	}
	return id, peer
}

// drain decodes and removes everything queued on a peer.
func drain(t *testing.T, p *Peer) []*ufjv1.ServerMessage {
	t.Helper()
	var msgs []*ufjv1.ServerMessage
	for {
		select {
		case frame := <-p.Out():
			msg := &ufjv1.ServerMessage{}
			if err := proto.Unmarshal(frame, msg); err != nil {
				t.Fatalf("server sent an undecodable frame: %v", err)
			}
			msgs = append(msgs, msg)
		default:
			return msgs
		}
	}
}

// withoutSigns drops the surface signs, which the lake produces on its own
// and which most tests are not about.
func withoutSigns(msgs []*ufjv1.ServerMessage) []*ufjv1.ServerMessage {
	kept := msgs[:0]
	for _, m := range msgs {
		if m.GetSurfaceSign() == nil {
			kept = append(kept, m)
		}
	}
	return kept
}

// stepSnapshot runs one tick and returns the snapshot a peer received,
// requiring that it is the only message.
func stepSnapshot(t *testing.T, r *room, p *Peer) *ufjv1.WorldSnapshot {
	t.Helper()
	r.step()
	msgs := withoutSigns(drain(t, p))
	if len(msgs) != 1 || msgs[0].GetSnapshot() == nil {
		t.Fatalf("after one tick got %d messages %v, want exactly one snapshot", len(msgs), msgs)
	}
	return msgs[0].GetSnapshot()
}

func stateOf(t *testing.T, snap *ufjv1.WorldSnapshot, id uint32) *ufjv1.PlayerState {
	t.Helper()
	for _, s := range snap.GetPlayers() {
		if s.GetPlayerId() == id {
			return s
		}
	}
	t.Fatalf("player %d not in snapshot %v", id, snap)
	return nil
}

func TestJoinSendsWelcomeAndTellsOthers(t *testing.T) {
	r := newTestRoom(t)
	zone := r.zone

	id1, p1 := mustJoin(t, r, "  An  ")
	msgs := drain(t, p1)
	if len(msgs) != 1 || msgs[0].GetWelcome() == nil {
		t.Fatalf("first player got %v, want one Welcome", msgs)
	}
	w := msgs[0].GetWelcome()
	if id1 != 1 || w.GetPlayerId() != 1 {
		t.Errorf("first player id = %d / %d, want 1", id1, w.GetPlayerId())
	}
	if w.GetZoneId() != lakeID || w.GetTickRateHz() != TickRateHz || int(w.GetMaxPlayers()) != zone.MaxPlayers || w.GetServerTick() != 0 {
		t.Errorf("unexpected Welcome header: %v", w)
	}
	sp := zone.World.SpawnPoints[0]
	if self := w.GetSelf(); self.GetPlayerId() != 1 || self.GetX() != float32(sp.X) || self.GetZ() != float32(sp.Z) ||
		self.GetLastInputSeq() != 0 || self.GetMoving() || self.GetRunning() {
		t.Errorf("Welcome.self = %v, want player 1 standing at spawn 0 (%v, %v)", self, sp.X, sp.Z)
	}
	if len(w.GetPlayers()) != 1 || w.GetPlayers()[0].GetPlayerId() != 1 || w.GetPlayers()[0].GetDisplayName() != "An" {
		t.Errorf("Welcome.players = %v, want only player 1 named An (trimmed)", w.GetPlayers())
	}

	r.step()
	r.step()
	drain(t, p1)

	id2, p2 := mustJoin(t, r, "Bình")
	if id2 != 2 {
		t.Fatalf("second player id = %d, want 2", id2)
	}
	// The player already in the room hears about the newcomer.
	msgs = drain(t, p1)
	if len(msgs) != 1 || msgs[0].GetPlayerJoined() == nil {
		t.Fatalf("existing player got %v, want one PlayerJoined", msgs)
	}
	pj := msgs[0].GetPlayerJoined()
	sp2 := zone.World.SpawnPoints[1]
	if pj.GetPlayer().GetPlayerId() != 2 || pj.GetPlayer().GetDisplayName() != "Bình" ||
		pj.GetState().GetPlayerId() != 2 || pj.GetState().GetX() != float32(sp2.X) || pj.GetState().GetZ() != float32(sp2.Z) {
		t.Errorf("PlayerJoined = %v, want player 2 at spawn 1", pj)
	}
	// The newcomer gets a Welcome listing everyone and no PlayerJoined for itself.
	msgs = drain(t, p2)
	if len(msgs) != 1 || msgs[0].GetWelcome() == nil {
		t.Fatalf("joiner got %v, want exactly one Welcome", msgs)
	}
	w2 := msgs[0].GetWelcome()
	if w2.GetServerTick() != 2 {
		t.Errorf("Welcome.server_tick = %d, want 2", w2.GetServerTick())
	}
	if got := w2.GetPlayers(); len(got) != 2 || got[0].GetPlayerId() != 1 || got[1].GetPlayerId() != 2 {
		t.Errorf("Welcome.players = %v, want players 1 and 2", got)
	}
}

func TestJoinRejections(t *testing.T) {
	cases := []struct {
		name string
		req  JoinRequest
		want ufjv1.JoinRejected_Reason
	}{
		{"version zero", JoinRequest{ProtocolVersion: 0, DisplayName: "An", ZoneID: lakeID}, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"future version", JoinRequest{ProtocolVersion: CurrentProtocolVersion + 1, DisplayName: "An", ZoneID: lakeID}, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"V1 client", JoinRequest{ProtocolVersion: uint32(ufjv1.ProtocolVersion_PROTOCOL_VERSION_V1), DisplayName: "An", ZoneID: lakeID}, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"unknown zone", JoinRequest{ProtocolVersion: CurrentProtocolVersion, DisplayName: "An", ZoneID: "sea_99"}, ufjv1.JoinRejected_REASON_UNKNOWN_ZONE},
		{"empty zone", JoinRequest{ProtocolVersion: CurrentProtocolVersion, DisplayName: "An"}, ufjv1.JoinRejected_REASON_UNKNOWN_ZONE},
		{"empty name", joinReq(""), ufjv1.JoinRejected_REASON_INVALID_NAME},
		{"blank name", joinReq("   \t "), ufjv1.JoinRejected_REASON_INVALID_NAME},
		{"control character", joinReq("An\nBinh"), ufjv1.JoinRejected_REASON_INVALID_NAME},
		{"too long", joinReq(strings.Repeat("a", names.MaxNameRunes+1)), ufjv1.JoinRejected_REASON_INVALID_NAME},
		// Several problems at once: the version wins, then the zone.
		{"bad version and bad everything", JoinRequest{ProtocolVersion: 7, DisplayName: "", ZoneID: "nope"}, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"bad zone and bad name", JoinRequest{ProtocolVersion: CurrentProtocolVersion, DisplayName: "", ZoneID: "nope"}, ufjv1.JoinRejected_REASON_UNKNOWN_ZONE},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newTestRoom(t)
			peer := NewPeer(8)
			id, _, reason, ok := r.join(c.req, peer)
			if ok || id != 0 {
				t.Fatalf("join accepted (id %d), want rejection", id)
			}
			if reason != c.want {
				t.Fatalf("reason = %v, want %v", reason, c.want)
			}
			if len(r.players) != 0 || r.nextID != 1 {
				t.Errorf("a rejected join changed the room: %d players, nextID %d", len(r.players), r.nextID)
			}
			if got := drain(t, peer); len(got) != 0 || peer.Reason() != ReasonNone {
				t.Errorf("room touched the peer of a rejected join: %v, reason %v", got, peer.Reason())
			}
		})
	}
}

func TestSessionFullAndIDsNeverReused(t *testing.T) {
	r := newTestRoom(t)
	max := r.zone.MaxPlayers
	peers := make(map[uint32]*Peer)
	for i := 0; i < max; i++ {
		id, p := mustJoin(t, r, fmt.Sprintf("p%d", i))
		if id != uint32(i+1) {
			t.Fatalf("player %d got id %d, want %d", i, id, i+1)
		}
		peers[id] = p
	}

	// Everyone stands on a spawn point of their own.
	seen := map[[2]float64]uint32{}
	for _, p := range r.players {
		key := [2]float64{p.state.X, p.state.Z}
		if other, dup := seen[key]; dup {
			t.Fatalf("players %d and %d share spawn point %v", other, p.id, key)
		}
		seen[key] = p.id
	}

	extra := NewPeer(8)
	if id, _, reason, ok := r.join(joinReq("late"), extra); ok || reason != ufjv1.JoinRejected_REASON_SESSION_FULL {
		t.Fatalf("join into a full room: ok=%v id=%d reason=%v, want SESSION_FULL", ok, id, reason)
	}
	if len(r.players) != max {
		t.Fatalf("room has %d players, want %d", len(r.players), max)
	}

	// Two leave and two join, twice over: no id may ever come back.
	issued := map[uint32]bool{}
	for id := range peers {
		issued[id] = true
	}
	for round := 0; round < 2; round++ {
		r.leave(r.players[0].id, ReasonLeft)
		r.leave(r.players[len(r.players)-1].id, ReasonLeft)
		for i := 0; i < 2; i++ {
			id, _ := mustJoin(t, r, "again")
			if issued[id] {
				t.Fatalf("player id %d was issued twice", id)
			}
			issued[id] = true
		}
	}
	max = len(issued) // ids issued so far; the next one must be max+1
	if len(r.players) != r.zone.MaxPlayers {
		t.Fatalf("room has %d players, want it full again", len(r.players))
	}

	// A slot frees up: the next player gets a fresh id and the freed spawn.
	leaver := r.players[2]
	freed := [2]float64{leaver.state.X, leaver.state.Z}
	r.leave(leaver.id, ReasonLeft)
	id, _ := mustJoin(t, r, "next")
	if id != uint32(max+1) {
		t.Fatalf("id after a leave = %d, want %d (ids are never reused)", id, max+1)
	}
	if p := r.find(id); p.state.X != freed[0] || p.state.Z != freed[1] {
		t.Errorf("new player at (%v, %v), want the freed spawn %v", p.state.X, p.state.Z, freed)
	}
	if _, _, reason, ok := r.join(joinReq("late"), NewPeer(8)); ok || reason != ufjv1.JoinRejected_REASON_SESSION_FULL {
		t.Fatalf("room should be full again, got ok=%v reason=%v", ok, reason)
	}
}

func TestOneInputPerTickInOrder(t *testing.T) {
	r := newTestRoom(t)
	id, peer := mustJoin(t, r, "An")
	drain(t, peer)

	inputs := []MoveInput{
		{Seq: 1, DirX: 1, DirZ: 0, Run: false, Yaw: 0.5},
		{Seq: 2, DirX: 0, DirZ: -1, Run: true, Yaw: 1},
		{Seq: 3, DirX: -1, DirZ: 0, Run: true, Yaw: -2},
	}
	for _, in := range inputs {
		r.move(id, in)
	}

	// The reference: the same inputs through world.Step, one per tick.
	want := r.find(id).state
	for i, in := range inputs {
		want = world.Step(want, world.Input{DirX: in.DirX, DirZ: in.DirZ, Run: in.Run, Yaw: in.Yaw}, r.zone, r.dt)
		snap := stepSnapshot(t, r, peer)
		if snap.GetServerTick() != uint64(i+1) {
			t.Fatalf("tick %d: snapshot.server_tick = %d", i+1, snap.GetServerTick())
		}
		got := stateOf(t, snap, id)
		if got.GetLastInputSeq() != in.Seq {
			t.Fatalf("tick %d: last_input_seq = %d, want %d (exactly one input per tick)", i+1, got.GetLastInputSeq(), in.Seq)
		}
		if got.GetX() != float32(want.X) || got.GetZ() != float32(want.Z) || got.GetYaw() != float32(want.Yaw) ||
			got.GetMoving() != want.Moving || got.GetRunning() != want.Running {
			t.Fatalf("tick %d: state %v, want %+v", i+1, got, want)
		}
		if !want.Moving {
			t.Fatalf("test bug: input %d should move the player", i)
		}
	}

	// Queue empty: the player stands still and keeps the last seq.
	snap := stepSnapshot(t, r, peer)
	got := stateOf(t, snap, id)
	if got.GetLastInputSeq() != 3 || got.GetX() != float32(want.X) || got.GetZ() != float32(want.Z) {
		t.Fatalf("idle tick: state %v, want unchanged position and seq 3", got)
	}
}

// TestMovingFlagHoldsThroughShortGaps: a tick without input never moves the
// player, but the cosmetic moving/running flags survive a short gap.
func TestMovingFlagHoldsThroughShortGaps(t *testing.T) {
	r := newTestRoom(t)
	id, peer := mustJoin(t, r, "An")
	idleID, _ := mustJoin(t, r, "Idle")
	drain(t, peer)
	hold := r.cfg.MovingHoldTicks
	if hold < 1 {
		t.Fatalf("MovingHoldTicks = %d; the test needs a hold of at least one tick", hold)
	}

	r.move(id, MoveInput{Seq: 1, DirX: 1, Run: true})
	moved := stateOf(t, stepSnapshot(t, r, peer), id)
	if !moved.GetMoving() || !moved.GetRunning() {
		t.Fatalf("after a run input: %v", moved)
	}
	for i := 1; i <= hold; i++ {
		snap := stepSnapshot(t, r, peer)
		got := stateOf(t, snap, id)
		if !got.GetMoving() || !got.GetRunning() {
			t.Fatalf("gap tick %d of %d: flags dropped early: %v", i, hold, got)
		}
		if got.GetX() != moved.GetX() || got.GetZ() != moved.GetZ() || got.GetLastInputSeq() != 1 {
			t.Fatalf("gap tick %d: player moved without input: %v", i, got)
		}
		if other := stateOf(t, snap, idleID); other.GetMoving() || other.GetRunning() {
			t.Fatalf("a player who never moved shows as moving: %v", other)
		}
	}
	got := stateOf(t, stepSnapshot(t, r, peer), id)
	if got.GetMoving() || got.GetRunning() || got.GetX() != moved.GetX() {
		t.Fatalf("after the hold expired: %v, want standing at the same place", got)
	}

	// An input that arrives during the hold resets it.
	r.move(id, MoveInput{Seq: 2, DirX: 1})
	stepSnapshot(t, r, peer)
	stepSnapshot(t, r, peer) // gap tick 1
	r.move(id, MoveInput{Seq: 3, DirX: 1})
	stepSnapshot(t, r, peer)
	for i := 1; i <= hold; i++ {
		if got := stateOf(t, stepSnapshot(t, r, peer), id); !got.GetMoving() {
			t.Fatalf("hold was not restarted by a new input (gap tick %d): %v", i, got)
		}
	}

	// A real stop (zero direction) drops the flags on that very tick.
	r.move(id, MoveInput{Seq: 4, DirX: 1, Run: true})
	stepSnapshot(t, r, peer)
	r.move(id, MoveInput{Seq: 5})
	if got := stateOf(t, stepSnapshot(t, r, peer), id); got.GetMoving() || got.GetRunning() {
		t.Fatalf("zero-direction input left the flags set: %v", got)
	}
}

// lagTrace drives one player and records, after every tick, how many sent
// inputs the server has not consumed yet (the input latency in ticks) and
// checks that no tick moves the player further than one step.
type lagTrace struct {
	t    *testing.T
	r    *room
	id   uint32
	peer *Peer
	sent uint32
	lag  []int
}

func (l *lagTrace) send(n int) {
	for i := 0; i < n; i++ {
		l.sent++
		l.r.move(l.id, MoveInput{Seq: l.sent, DirX: 1, Run: true})
	}
}

func (l *lagTrace) tick() {
	l.t.Helper()
	before := l.r.find(l.id).state
	st := stateOf(l.t, stepSnapshot(l.t, l.r, l.peer), l.id)
	after := l.r.find(l.id).state
	maxStep := l.r.zone.Movement.RunSpeedMs*l.r.dt + 1e-9
	if d := after.X - before.X; d < 0 || d > maxStep || after.Z != before.Z {
		l.t.Fatalf("tick %d: moved %v m in x (z %v -> %v); one tick may move at most one step (%v m)", len(l.lag)+1, d, before.Z, after.Z, maxStep)
	}
	if st.GetLastInputSeq() > l.sent {
		l.t.Fatalf("last_input_seq %d is ahead of the %d inputs sent", st.GetLastInputSeq(), l.sent)
	}
	l.lag = append(l.lag, int(l.sent-st.GetLastInputSeq()))
}

func TestBacklogAfterBurstDrainsToTarget(t *testing.T) {
	r := newTestRoom(t)
	id, peer := mustJoin(t, r, "An")
	drain(t, peer)
	l := &lagTrace{t: t, r: r, id: id, peer: peer}
	target, after := r.cfg.InputTargetDepth, r.cfg.InputDrainAfterTicks
	start := r.find(id).state

	// Steady play: one input per tick, nothing waits.
	for i := 0; i < 10; i++ {
		l.send(1)
		l.tick()
	}
	if got := l.lag[len(l.lag)-1]; got != 0 {
		t.Fatalf("baseline lag = %d ticks, want 0", got)
	}

	// The connection stalls for 8 ticks, then everything arrives at once and
	// the client carries on at one input per tick.
	const stall = 8
	for i := 0; i < stall; i++ {
		l.tick()
	}
	l.send(stall)
	burstAt := len(l.lag)
	for i := 0; i < after+30; i++ {
		l.send(1)
		l.tick()
	}

	if got := l.lag[burstAt]; got != stall {
		t.Fatalf("lag right after the burst = %d, want %d", got, stall)
	}
	// Bounded recovery: on the InputDrainAfterTicks-th tick of backlog the
	// lag is back at the target (last_input_seq has skipped the discarded
	// inputs on that very tick), and it stays there.
	for i := burstAt + after - 1; i < len(l.lag); i++ {
		if l.lag[i] > target {
			t.Fatalf("lag %d ticks at %d ticks after the burst, want <= target %d (trace %v)", l.lag[i], i-burstAt, target, l.lag[burstAt:])
		}
	}
	if l.lag[burstAt+after-2] != stall {
		t.Fatalf("backlog was cut before %d ticks had passed (trace %v)", after, l.lag[burstAt:])
	}
	if want := uint64(stall - target); r.counters.inputsDrained != want || r.counters.inputsDropped != 0 {
		t.Fatalf("inputsDrained = %d, inputsDropped = %d, want %d and 0", r.counters.inputsDrained, r.counters.inputsDropped, want)
	}

	// Discarded inputs bought no distance: the player moved exactly one step
	// for every tick that consumed an input.
	consumed := int(l.sent) - (stall - target) - l.lag[len(l.lag)-1]
	want := start
	for i := 0; i < consumed; i++ {
		want = world.Step(want, world.Input{DirX: 1, Run: true}, r.zone, r.dt)
	}
	if got := r.find(id).state; got.X != want.X || got.Z != want.Z {
		t.Fatalf("position x=%v after %d consumed inputs, want x=%v", got.X, consumed, want.X)
	}
}

// TestJitteredSteadyClientIsNotDrained: a client that sends one input per
// tick whose packets arrive up to one tick early or late must never lose an
// input to the jitter buffer.
func TestJitteredSteadyClientIsNotDrained(t *testing.T) {
	r := newTestRoom(t)
	id, peer := mustJoin(t, r, "An")
	drain(t, peer)

	const total = 3000
	seed := uint32(99)
	// arrival[i] is the tick on which input i+1 arrives: its own tick plus a
	// jitter of -1, 0 or +1, never before an earlier input (TCP keeps order).
	arrival := make([]int, total)
	for i := range arrival {
		seed = seed*1664525 + 1013904223
		arrival[i] = i + 1 + int(seed>>16)%3 - 1
		if i > 0 && arrival[i] < arrival[i-1] {
			arrival[i] = arrival[i-1]
		}
	}
	next, maxDepth := 0, 0
	for tick := 0; tick <= total+2; tick++ {
		for next < total && arrival[next] <= tick {
			r.move(id, MoveInput{Seq: uint32(next + 1), DirX: 1})
			next++
		}
		stepSnapshot(t, r, peer)
		if d := len(r.find(id).queue); d > maxDepth {
			maxDepth = d
		}
	}
	c := r.counters
	if c.inputsDrained != 0 || c.inputsDropped != 0 || c.inputsStale != 0 {
		t.Fatalf("a well-behaved jittery client lost inputs: drained=%d dropped=%d stale=%d (max depth %d)", c.inputsDrained, c.inputsDropped, c.inputsStale, maxDepth)
	}
	if maxDepth == 0 {
		t.Fatal("test bug: the jitter never queued anything")
	}
	if got := r.find(id).lastAppliedSeq; got != total {
		t.Fatalf("applied up to seq %d, want all %d", got, total)
	}
}

func TestStaleAndDuplicateSeqIgnored(t *testing.T) {
	r := newTestRoom(t)
	id, peer := mustJoin(t, r, "An")
	drain(t, peer)
	start := r.find(id).state

	r.move(id, MoveInput{Seq: 0, DirX: 1})             // seq 0 is never valid
	r.move(id, MoveInput{Seq: 5, DirX: 1})             // accepted; gaps are fine
	r.move(id, MoveInput{Seq: 3, DirX: -1, Run: true}) // older than 5
	r.move(id, MoveInput{Seq: 5, DirX: -1, Run: true}) // duplicate
	r.move(id, MoveInput{Seq: 6, DirZ: -1})            // accepted

	if n := len(r.find(id).queue); n != 2 {
		t.Fatalf("queue holds %d inputs, want 2 (seq 5 and 6)", n)
	}
	if r.counters.inputsStale != 3 {
		t.Errorf("inputsStale = %d, want 3", r.counters.inputsStale)
	}

	want := world.Step(start, world.Input{DirX: 1}, r.zone, r.dt)
	got := stateOf(t, stepSnapshot(t, r, peer), id)
	if got.GetLastInputSeq() != 5 || got.GetX() != float32(want.X) || got.GetZ() != float32(want.Z) {
		t.Fatalf("after tick 1: %v, want seq 5 at x=%v (the first seq-5 input, not the duplicate)", got, want.X)
	}
	want = world.Step(want, world.Input{DirZ: -1}, r.zone, r.dt)
	got = stateOf(t, stepSnapshot(t, r, peer), id)
	if got.GetLastInputSeq() != 6 || got.GetX() != float32(want.X) || got.GetZ() != float32(want.Z) {
		t.Fatalf("after tick 2: %v, want seq 6 at (%v, %v)", got, want.X, want.Z)
	}

	// Replaying an already applied seq after the queue drained changes nothing.
	r.move(id, MoveInput{Seq: 6, DirX: 1, Run: true})
	r.move(id, MoveInput{Seq: 1, DirX: 1, Run: true})
	got = stateOf(t, stepSnapshot(t, r, peer), id)
	if got.GetLastInputSeq() != 6 || got.GetX() != float32(want.X) || got.GetZ() != float32(want.Z) {
		t.Fatalf("replayed seq moved the player: %v", got)
	}
}

func TestInputQueueOverflowDropsOldest(t *testing.T) {
	r := newTestRoom(t)
	id, peer := mustJoin(t, r, "An")
	drain(t, peer)
	start := r.find(id).state
	limit := r.cfg.InputQueueLen
	const extra = 5

	// Flood: the first `extra` inputs run west, the rest walk east. Only the
	// newest `limit` inputs may survive.
	for seq := 1; seq <= limit+extra; seq++ {
		in := MoveInput{Seq: uint32(seq), DirX: 1}
		if seq <= extra {
			in = MoveInput{Seq: uint32(seq), DirX: -1, Run: true}
		}
		r.move(id, in)
	}
	if n := len(r.find(id).queue); n != limit {
		t.Fatalf("queue holds %d inputs, want the bound %d", n, limit)
	}
	if r.counters.inputsDropped != extra {
		t.Errorf("inputsDropped = %d, want %d", r.counters.inputsDropped, extra)
	}

	want := start
	for i := 0; i < limit; i++ {
		want = world.Step(want, world.Input{DirX: 1}, r.zone, r.dt)
		got := stateOf(t, stepSnapshot(t, r, peer), id)
		if wantSeq := uint32(extra + 1 + i); got.GetLastInputSeq() != wantSeq {
			t.Fatalf("tick %d: last_input_seq = %d, want %d (oldest inputs dropped)", i+1, got.GetLastInputSeq(), wantSeq)
		}
		if got.GetX() != float32(want.X) {
			t.Fatalf("tick %d: x = %v, want %v", i+1, got.GetX(), float32(want.X))
		}
	}
	// A flood buys no extra distance: `limit` ticks moved `limit` walk steps.
	got := stateOf(t, stepSnapshot(t, r, peer), id)
	if got.GetX() != float32(want.X) {
		t.Fatalf("player kept moving after the queue drained: %v", got)
	}
}

func TestLeaveCleansUp(t *testing.T) {
	r := newTestRoom(t)
	id1, p1 := mustJoin(t, r, "An")
	id2, p2 := mustJoin(t, r, "Binh")
	id3, p3 := mustJoin(t, r, "Chi")
	drain(t, p1)
	drain(t, p2)
	drain(t, p3)

	r.leave(id2, ReasonLeft)

	if p2.Reason() != ReasonLeft {
		t.Errorf("leaver's peer reason = %v, want left", p2.Reason())
	}
	if got := drain(t, p2); len(got) != 0 {
		t.Errorf("leaver received %v after leaving", got)
	}
	for _, p := range []*Peer{p1, p3} {
		msgs := drain(t, p)
		if len(msgs) != 1 || msgs[0].GetPlayerLeft().GetPlayerId() != id2 {
			t.Fatalf("remaining player got %v, want PlayerLeft(%d)", msgs, id2)
		}
	}

	// Inputs and pings of a removed player are ignored; leaving twice is a no-op.
	r.move(id2, MoveInput{Seq: 1, DirX: 1})
	r.ping(id2, 1)
	r.leave(id2, ReasonLeft)
	r.leave(999, ReasonLeft)

	snap := stepSnapshot(t, r, p1)
	if len(snap.GetPlayers()) != 2 || snap.GetPlayers()[0].GetPlayerId() != id1 || snap.GetPlayers()[1].GetPlayerId() != id3 {
		t.Fatalf("snapshot after leave lists %v, want players %d and %d", snap.GetPlayers(), id1, id3)
	}
	if got := drain(t, p2); len(got) != 0 {
		t.Errorf("leaver received %v after leaving", got)
	}
	if got := drain(t, p3); len(got) != 1 {
		t.Errorf("player 3 got %d messages, want just the snapshot (no second PlayerLeft)", len(got))
	}
}

func TestSnapshotContents(t *testing.T) {
	r := newTestRoom(t)
	id1, p1 := mustJoin(t, r, "An")
	id2, p2 := mustJoin(t, r, "Binh")
	drain(t, p1)
	drain(t, p2)

	r.move(id1, MoveInput{Seq: 1, DirX: -1, Run: true, Yaw: 1.25})
	r.step()

	m1, m2 := drain(t, p1), drain(t, p2)
	if len(m1) != 1 || len(m2) != 1 {
		t.Fatalf("one tick produced %d and %d messages, want one snapshot each", len(m1), len(m2))
	}
	if !proto.Equal(m1[0], m2[0]) {
		t.Fatalf("players received different snapshots:\n%v\n%v", m1[0], m2[0])
	}
	snap := m1[0].GetSnapshot()
	if snap.GetServerTick() != 1 || len(snap.GetPlayers()) != 2 {
		t.Fatalf("snapshot = %v, want tick 1 with two players", snap)
	}

	spawn1, spawn2 := r.zone.World.SpawnPoints[0], r.zone.World.SpawnPoints[1]
	want := world.Step(world.State{X: spawn1.X, Z: spawn1.Z}, world.Input{DirX: -1, Run: true, Yaw: 1.25}, r.zone, r.dt)
	s1 := stateOf(t, snap, id1)
	if s1.GetX() != float32(want.X) || s1.GetZ() != float32(want.Z) || s1.GetYaw() != float32(1.25) ||
		s1.GetLastInputSeq() != 1 || !s1.GetMoving() || !s1.GetRunning() {
		t.Errorf("mover state = %v, want %+v with seq 1", s1, want)
	}
	if s1.GetX() >= float32(spawn1.X) {
		t.Errorf("mover did not move west: x = %v", s1.GetX())
	}
	s2 := stateOf(t, snap, id2)
	if s2.GetX() != float32(spawn2.X) || s2.GetZ() != float32(spawn2.Z) || s2.GetLastInputSeq() != 0 || s2.GetMoving() || s2.GetRunning() {
		t.Errorf("idle player state = %v, want standing at spawn 1", s2)
	}

	// An empty room still counts ticks but sends nothing.
	r.leave(id1, ReasonLeft)
	r.leave(id2, ReasonLeft)
	r.step()
	if r.tick != 2 {
		t.Errorf("tick = %d, want 2", r.tick)
	}
}

func TestRunIntoWaterStopsAtShoreline(t *testing.T) {
	r := newTestRoom(t)
	id, peer := mustJoin(t, r, "An")
	drain(t, peer)
	start := r.find(id).state

	seq := uint32(0)
	var last *ufjv1.PlayerState
	for i := 0; i < 5*TickRateHz; i++ {
		seq++
		r.move(id, MoveInput{Seq: seq, DirZ: 1, Run: true}) // towards the lake centre
		last = stateOf(t, stepSnapshot(t, r, peer), id)
		p := r.find(id).state
		if !r.zone.World.Walkable(p.X, p.Z) {
			t.Fatalf("tick %d: player at (%v, %v) is in the water", i, p.X, p.Z)
		}
	}
	end := r.find(id).state
	if !(end.Z > start.Z) {
		t.Fatalf("player did not move towards the lake: z %v -> %v", start.Z, end.Z)
	}
	if last.GetMoving() {
		t.Fatalf("player still moving after 5 s of running into the lake: %v", last)
	}
	// One more step in that direction would be in the water.
	stepLen := r.zone.Movement.RunSpeedMs * r.dt
	if r.zone.World.Walkable(end.X, end.Z+stepLen) {
		t.Fatalf("player stopped at z=%v but the next step is still walkable", end.Z)
	}
}

func TestSlowPeerIsDetachedAndTickDoesNotBlock(t *testing.T) {
	r := newTestRoom(t)
	id1, healthy := mustJoin(t, r, "An")

	// A peer nobody drains, with room for the Welcome and two more frames.
	stuck := NewPeer(3)
	id2, _, _, ok := r.join(joinReq("Slow"), stuck)
	if !ok {
		t.Fatal("slow peer could not join")
	}
	drain(t, healthy)

	r.step() // stuck: Welcome + 1 snapshot
	r.step() // stuck: full
	if stuck.Reason() != ReasonNone {
		t.Fatalf("peer closed too early: %v", stuck.Reason())
	}
	drain(t, healthy)

	r.step() // snapshot does not fit: the peer is closed, the tick goes on
	if stuck.Reason() != ReasonSlow {
		t.Fatalf("stuck peer reason = %v, want slow_consumer", stuck.Reason())
	}
	// A slow consumer is a lost connection: detached, seat held.
	p2 := r.find(id2)
	if p2 == nil || p2.peer != nil || !p2.lost || r.counters.peersSlow != 1 {
		t.Fatalf("slow player not detached with its seat held (player %+v, peersSlow=%d)", p2, r.counters.peersSlow)
	}
	msgs := drain(t, healthy)
	if len(msgs) != 1 || msgs[0].GetSnapshot() == nil {
		t.Fatalf("healthy player got %v, want just the snapshot", msgs)
	}

	// The healthy player keeps receiving snapshots; the held seat shows as
	// away.
	snap := stepSnapshot(t, r, healthy)
	if len(snap.GetPlayers()) != 2 || !stateOf(t, snap, id2).GetAway() || stateOf(t, snap, id1).GetAway() {
		t.Fatalf("snapshot = %v, want both players, only %d away", snap, id2)
	}
}

func TestPingGetsPongWithServerTick(t *testing.T) {
	r := newTestRoom(t)
	id, peer := mustJoin(t, r, "An")
	_, other := mustJoin(t, r, "Binh")
	r.step()
	r.step()
	r.step()
	drain(t, peer)
	drain(t, other)

	r.ping(id, 1234567890123)
	msgs := drain(t, peer)
	if len(msgs) != 1 || msgs[0].GetPong().GetClientTimeMs() != 1234567890123 || msgs[0].GetPong().GetServerTick() != 3 {
		t.Fatalf("got %v, want Pong(1234567890123, tick 3)", msgs)
	}
	if got := drain(t, other); len(got) != 0 {
		t.Errorf("another player received someone else's Pong: %v", got)
	}
}

func TestCloseAll(t *testing.T) {
	r := newTestRoom(t)
	_, p1 := mustJoin(t, r, "An")
	_, p2 := mustJoin(t, r, "Binh")
	r.closeAll(ReasonShutdown)
	if p1.Reason() != ReasonShutdown || p2.Reason() != ReasonShutdown {
		t.Fatalf("reasons = %v, %v, want server_shutdown", p1.Reason(), p2.Reason())
	}
	if len(r.players) != 0 {
		t.Fatalf("%d players left after closeAll", len(r.players))
	}
	r.step() // must not panic or send
}

func TestPeerSendNeverBlocks(t *testing.T) {
	p := NewPeer(2)
	if !p.Send([]byte{1}) || !p.Send([]byte{2}) {
		t.Fatal("sends within capacity failed")
	}
	if p.Send([]byte{3}) {
		t.Fatal("send beyond capacity succeeded")
	}
	p.Close(ReasonSlow)
	p.Close(ReasonLeft) // the first reason wins
	if p.Reason() != ReasonSlow {
		t.Fatalf("reason = %v, want slow_consumer", p.Reason())
	}
	<-p.Out()
	if p.Send([]byte{4}) {
		t.Fatal("send on a closed peer succeeded")
	}
}

// TestCapacityComesFromMaxPlayersNotSpawnPoints uses a zone with more spawn
// points than player slots: the limit must be maxPlayers.
func TestCapacityComesFromMaxPlayersNotSpawnPoints(t *testing.T) {
	r := newTestRoom(t)
	small := *r.zone
	small.MaxPlayers = 2
	if len(small.World.SpawnPoints) <= small.MaxPlayers {
		t.Fatalf("test needs more spawn points than players, has %d", len(small.World.SpawnPoints))
	}
	r.zone = &small
	for i := 0; i < 2; i++ {
		if _, _, reason, ok := r.join(joinReq("p"), NewPeer(8)); !ok {
			t.Fatalf("join %d rejected: %v", i+1, reason)
		}
	}
	if _, _, reason, ok := r.join(joinReq("p"), NewPeer(8)); ok || reason != ufjv1.JoinRejected_REASON_SESSION_FULL {
		t.Fatalf("third join into a 2-player zone: ok=%v reason=%v, want SESSION_FULL", ok, reason)
	}
}

// TestShortBacklogsDoNotAddUp: backlogs that empty by themselves must never
// be cut, however often they happen. Only an unbroken run of ticks above the
// target counts.
func TestShortBacklogsDoNotAddUp(t *testing.T) {
	r := newTestRoom(t)
	id, peer := mustJoin(t, r, "An")
	drain(t, peer)
	l := &lagTrace{t: t, r: r, id: id, peer: peer}
	bunch := r.cfg.InputTargetDepth + 4 // above target for several ticks, below the hard cap
	if bunch > r.cfg.InputQueueLen {
		t.Fatalf("test bug: bunch %d exceeds the queue length", bunch)
	}
	// Each cycle: a bunch arrives early, then the client is silent while the
	// queue empties. Far more cycles than InputDrainAfterTicks.
	for cycle := 0; cycle < 4*r.cfg.InputDrainAfterTicks; cycle++ {
		l.send(bunch)
		for i := 0; i < bunch; i++ {
			l.tick()
		}
		if got := l.lag[len(l.lag)-1]; got != 0 {
			t.Fatalf("cycle %d: lag %d after the queue should have emptied", cycle, got)
		}
	}
	if c := r.counters; c.inputsDrained != 0 || c.inputsDropped != 0 {
		t.Fatalf("self-emptying backlogs lost inputs: drained=%d dropped=%d", c.inputsDrained, c.inputsDropped)
	}
	if got := r.find(id).lastAppliedSeq; got != l.sent {
		t.Fatalf("applied up to seq %d, want all %d", got, l.sent)
	}
}
