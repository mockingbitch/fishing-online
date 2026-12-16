package session

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ufj/server/internal/fishing"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/world"
)

// harness runs a real Manager and Session goroutine with a tick the test
// steps by hand: no wall clock decides anything.
type harness struct {
	t      *testing.T
	mgr    *Manager
	cancel context.CancelFunc
	ticks  chan time.Time
	// sent counts the ticks handed to the session. Unless the test sets
	// Config.Now, the session's wall clock is testStart plus that many
	// ticks, so nothing depends on the hour the test runs at.
	sent atomic.Uint64
}

func newHarness(t *testing.T, mutate func(*Config)) *harness {
	t.Helper()
	return newHarnessLogging(t, mutate, quietLogger)
}

// newHarnessLogging is newHarness with the manager logging to logger.
func newHarnessLogging(t *testing.T, mutate func(*Config), logger *slog.Logger) *harness {
	t.Helper()
	h := &harness{t: t, ticks: make(chan time.Time)}
	cfg := DefaultConfig()
	cfg.NewTicker = func(time.Duration) (<-chan time.Time, func()) { return h.ticks, func() {} }
	if mutate != nil {
		mutate(&cfg)
	}
	data := loadData(t)
	if cfg.Now == nil {
		start := testStart(t, data)
		cfg.Now = func() time.Time { return tickTime(start, h.sent.Load()) }
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	mgr, err := NewManager(ctx, data, cfg, logger)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	h.mgr = mgr
	t.Cleanup(func() {
		cancel()
		mgr.Wait()
	})
	return h
}

// tick makes the session run one tick. The send completes only when the
// session goroutine takes it, and commands submitted before it are applied
// first, so the outcome does not depend on scheduling.
func (h *harness) tick() {
	h.t.Helper()
	h.sent.Add(1)
	select {
	case h.ticks <- time.Time{}:
	case <-time.After(5 * time.Second):
		h.t.Fatal("session did not take a tick within 5 s")
	}
}

func (h *harness) join(name string) (*Member, *Peer) {
	h.t.Helper()
	peer := h.mgr.NewPeer()
	m, reason, err := h.mgr.Join(context.Background(), signed(h.mgr, joinReq(name)), peer)
	if err != nil || m == nil {
		h.t.Fatalf("join %q: member=%v reason=%v err=%v", name, m, reason, err)
	}
	return m, peer
}

// next waits for the next message on a peer.
func next(t *testing.T, p *Peer) *ufjv1.ServerMessage {
	t.Helper()
	select {
	case frame := <-p.Out():
		msg := &ufjv1.ServerMessage{}
		if err := proto.Unmarshal(frame, msg); err != nil {
			t.Fatalf("undecodable frame: %v", err)
		}
		return msg
	case <-time.After(5 * time.Second):
		t.Fatal("no message within 5 s")
		return nil
	}
}

func TestSessionAppliesOneQueuedInputPerTick(t *testing.T) {
	h := newHarness(t, nil)
	m, peer := h.join("An")
	w := next(t, peer).GetWelcome()
	if w == nil || w.GetPlayerId() != m.PlayerID() || w.GetTickRateHz() != TickRateHz {
		t.Fatalf("first message = %v, want Welcome for player %d", w, m.PlayerID())
	}
	zone := lakeZone(t)
	want := world.State{X: float64(w.GetSelf().GetX()), Z: float64(w.GetSelf().GetZ())}

	// Three inputs arrive in one burst before any tick.
	ctx := context.Background()
	for seq := uint32(1); seq <= 3; seq++ {
		if err := m.Move(ctx, MoveInput{Seq: seq, DirX: 1, Run: true}); err != nil {
			t.Fatalf("Move: %v", err)
		}
	}
	for tick := uint64(1); tick <= 4; tick++ {
		h.tick()
		snap := next(t, peer).GetSnapshot()
		if snap == nil || snap.GetServerTick() != tick || len(snap.GetPlayers()) != 1 {
			t.Fatalf("tick %d: got %v", tick, snap)
		}
		st := snap.GetPlayers()[0]
		if tick <= 3 {
			want = world.Step(want, world.Input{DirX: 1, Run: true}, zone, 1.0/TickRateHz)
			if st.GetLastInputSeq() != uint32(tick) || !st.GetMoving() {
				t.Fatalf("tick %d: %v, want seq %d and moving", tick, st, tick)
			}
		} else if st.GetLastInputSeq() != 3 {
			t.Fatalf("tick 4 (no input): %v, want seq 3", st)
		}
		if st.GetX() != float32(want.X) || st.GetZ() != float32(want.Z) {
			t.Fatalf("tick %d: position (%v, %v), want (%v, %v)", tick, st.GetX(), st.GetZ(), float32(want.X), float32(want.Z))
		}
	}
}

// signed fills in the game data hash the manager expects, as a client built
// with the same data does.
func signed(m *Manager, req JoinRequest) JoinRequest {
	req.GameDataSHA256 = m.DataHash()
	return req
}

func TestManagerRejectsBeforeReachingASession(t *testing.T) {
	h := newHarness(t, nil)
	hash := h.mgr.DataHash()
	other := strings.Repeat("0", 64)
	cases := []struct {
		name string
		req  JoinRequest
		want ufjv1.JoinRejected_Reason
	}{
		{"unknown zone", JoinRequest{ProtocolVersion: CurrentProtocolVersion, GameDataSHA256: hash, DisplayName: "An", ZoneID: "sea_99"}, ufjv1.JoinRejected_REASON_UNKNOWN_ZONE},
		{"bad version", JoinRequest{ProtocolVersion: 99, GameDataSHA256: hash, DisplayName: "An", ZoneID: lakeID}, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"bad version wins over unknown zone", JoinRequest{ProtocolVersion: 0, GameDataSHA256: hash, DisplayName: "An", ZoneID: "sea_99"}, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		// Order of design phase-7 section 5: version, hash, zone.
		{"V2 client without a hash", JoinRequest{ProtocolVersion: CurrentProtocolVersion - 1, DisplayName: "An", ZoneID: lakeID}, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"bad version wins over other data", JoinRequest{ProtocolVersion: 0, GameDataSHA256: other, DisplayName: "An", ZoneID: lakeID}, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"no hash", JoinRequest{ProtocolVersion: CurrentProtocolVersion, DisplayName: "An", ZoneID: lakeID}, ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"other data", JoinRequest{ProtocolVersion: CurrentProtocolVersion, GameDataSHA256: other, DisplayName: "An", ZoneID: lakeID}, ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"hash in upper case", JoinRequest{ProtocolVersion: CurrentProtocolVersion, GameDataSHA256: strings.ToUpper(hash), DisplayName: "An", ZoneID: lakeID}, ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"hash with a newline", JoinRequest{ProtocolVersion: CurrentProtocolVersion, GameDataSHA256: hash + "\n", DisplayName: "An", ZoneID: lakeID}, ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"other data wins over unknown zone", JoinRequest{ProtocolVersion: CurrentProtocolVersion, GameDataSHA256: "junk", DisplayName: "An", ZoneID: "sea_99"}, ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"bad name", signed(h.mgr, joinReq("\x00")), ufjv1.JoinRejected_REASON_INVALID_NAME},
	}
	for _, c := range cases {
		peer := h.mgr.NewPeer()
		m, reason, err := h.mgr.Join(context.Background(), c.req, peer)
		if err != nil || m != nil || reason != c.want {
			t.Errorf("%s: member=%v reason=%v err=%v, want rejection %v", c.name, m, reason, err, c.want)
		}
		if len(peer.Out()) != 0 || peer.Reason() != ReasonNone {
			t.Errorf("%s: a rejected join touched the peer", c.name)
		}
	}
	// An unknown zone must not create a session.
	h.mgr.mu.Lock()
	n := len(h.mgr.sessions)
	h.mgr.mu.Unlock()
	if n != 1 { // only the lake, created by the bad-name case
		t.Errorf("manager holds %d sessions, want 1", n)
	}
}

func TestOneSessionPerZoneAndFull(t *testing.T) {
	h := newHarness(t, nil)
	max := lakeZone(t).MaxPlayers
	for i := 1; i <= max; i++ {
		m, _ := h.join("p")
		if m.PlayerID() != uint32(i) {
			t.Fatalf("join %d got id %d: players are not in one shared session", i, m.PlayerID())
		}
	}
	m, reason, err := h.mgr.Join(context.Background(), signed(h.mgr, joinReq("late")), h.mgr.NewPeer())
	if err != nil || m != nil || reason != ufjv1.JoinRejected_REASON_SESSION_FULL {
		t.Fatalf("join into full session: member=%v reason=%v err=%v", m, reason, err)
	}
}

func TestLeaveThroughSession(t *testing.T) {
	h := newHarness(t, nil)
	m1, p1 := h.join("An")
	m2, p2 := h.join("Binh")
	next(t, p1) // Welcome
	if pj := next(t, p1).GetPlayerJoined(); pj.GetPlayer().GetPlayerId() != m2.PlayerID() {
		t.Fatalf("want PlayerJoined(%d), got %v", m2.PlayerID(), pj)
	}
	next(t, p2) // Welcome

	p2.Close(ReasonLeft) // as the connection does on LeaveSession
	m2.Leave(ReasonLeft)
	m2.Leave(ReasonLeft) // twice is fine
	if pl := next(t, p1).GetPlayerLeft(); pl == nil || pl.GetPlayerId() != m2.PlayerID() {
		t.Fatalf("want PlayerLeft(%d), got %v", m2.PlayerID(), pl)
	}
	select {
	case <-p2.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("leaver's peer was not closed")
	}
	if p2.Reason() != ReasonLeft {
		t.Fatalf("reason = %v, want left", p2.Reason())
	}

	h.tick()
	snap := next(t, p1).GetSnapshot()
	if len(snap.GetPlayers()) != 1 || snap.GetPlayers()[0].GetPlayerId() != m1.PlayerID() {
		t.Fatalf("snapshot after leave = %v", snap)
	}
	// The freed slot can be taken, with a new id.
	if m3, _ := h.join("Chi"); m3.PlayerID() != 3 {
		t.Fatalf("id after leave = %d, want 3", m3.PlayerID())
	}
}

func TestPingThroughSession(t *testing.T) {
	h := newHarness(t, nil)
	m, peer := h.join("An")
	next(t, peer)
	h.tick()
	next(t, peer)
	if err := m.Ping(context.Background(), 42); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if pong := next(t, peer).GetPong(); pong.GetClientTimeMs() != 42 || pong.GetServerTick() != 1 {
		t.Fatalf("pong = %v, want (42, tick 1)", pong)
	}
}

func TestStuckPeerDoesNotStallTheSession(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.OutboundQueueLen = 4 })
	_, stuck := h.join("Slow") // never drained
	m, healthy := h.join("An")
	next(t, healthy) // Welcome

	// Far more ticks than the stuck queue holds. Each h.tick returns only
	// when the session is back at its select, so a blocked send would hang
	// the test here.
	// The stuck connection is closed as slow; its seat is held (a slow
	// consumer is a lost connection), so the healthy player sees it away
	// rather than leaving.
	away := false
	for i := 0; i < 20; i++ {
		h.tick()
		for {
			msg := next(t, healthy)
			if msg.GetPlayerLeft() != nil {
				t.Fatal("a slow consumer lost its seat at once; it must be held")
			}
			if snap := msg.GetSnapshot(); snap != nil {
				for _, ps := range snap.GetPlayers() {
					if ps.GetPlayerId() == 1 && ps.GetAway() {
						away = true
					}
				}
				break
			}
		}
	}
	if !away {
		t.Fatal("the stuck player never showed as away")
	}
	if stuck.Reason() != ReasonSlow {
		t.Fatalf("stuck peer reason = %v, want slow_consumer", stuck.Reason())
	}
	if m.PlayerID() != 2 {
		t.Fatalf("healthy player id = %d, want 2", m.PlayerID())
	}
}

func TestShutdownClosesPeersAndStopsSessions(t *testing.T) {
	h := newHarness(t, nil)
	m, peer := h.join("An")
	next(t, peer)

	h.cancel()
	h.mgr.Wait() // returns only when the session goroutine has exited

	if peer.Reason() != ReasonShutdown {
		t.Fatalf("peer reason = %v, want server_shutdown", peer.Reason())
	}
	if err := m.Move(context.Background(), MoveInput{Seq: 1}); !errors.Is(err, ErrClosed) {
		t.Errorf("Move after shutdown: %v, want ErrClosed", err)
	}
	m.Leave(ReasonGone) // must not block
	if _, _, err := h.mgr.Join(context.Background(), signed(h.mgr, joinReq("late")), h.mgr.NewPeer()); !errors.Is(err, ErrClosed) {
		t.Errorf("Join after shutdown: %v, want ErrClosed", err)
	}
}

func TestSubmitHonoursCallerContext(t *testing.T) {
	// A command channel of one, and a session that is never ticked or read
	// because its goroutine is blocked: simulate by filling the channel of a
	// session that is not running.
	cfg := DefaultConfig()
	cfg.CommandQueueLen = 1
	fishCfg, err := fishing.NewConfig(loadData(t), lakeID, cfg.TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	s := newSession(lakeZone(t), fishCfg, mustPond(loadData(t)), mustWorld(t, loadData(t), cfg), nil, cfg, quietLogger)
	m := &Member{session: s, id: 1}
	if err := m.Move(context.Background(), MoveInput{Seq: 1}); err != nil {
		t.Fatalf("first Move: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.Move(ctx, MoveInput{Seq: 2}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Move with a full channel and cancelled ctx: %v, want context.Canceled", err)
	}
}

// CurrentProtocolVersion is the highest value of the generated enum, as the
// proto requires: a new value without switching the constant (or the other
// way round) fails here.
func TestCurrentProtocolVersionIsTheHighest(t *testing.T) {
	highest := int32(0)
	for _, v := range ufjv1.ProtocolVersion_value {
		highest = max(highest, v)
	}
	if CurrentProtocolVersion != uint32(highest) {
		t.Fatalf("CurrentProtocolVersion = %d, highest ProtocolVersion = %d", CurrentProtocolVersion, highest)
	}
}

// NewManager refuses data without a well-formed hash: an empty one would
// match every client that sends none.
func TestNewManagerNeedsTheDataHash(t *testing.T) {
	for _, hash := range []string{"", "abc", strings.Repeat("A", 64), strings.Repeat("0", 63) + "g", strings.Repeat("0", 65)} {
		data := loadData(t)
		data.Hash = hash
		if _, err := NewManager(context.Background(), data, DefaultConfig(), quietLogger); err == nil || !strings.Contains(err.Error(), "game data hash") {
			t.Errorf("hash %q: NewManager returned %v, want a game data hash error", hash, err)
		}
	}
	data := loadData(t)
	mgr, err := NewManager(context.Background(), data, DefaultConfig(), quietLogger)
	if err != nil {
		t.Fatal(err)
	}
	if mgr.DataHash() != data.Hash {
		t.Errorf("DataHash %q, want %q", mgr.DataHash(), data.Hash)
	}
}

func TestConfigValidation(t *testing.T) {
	bad := []func(*Config){
		func(c *Config) { c.TickRateHz = 0 },
		func(c *Config) { c.InputQueueLen = 0 },
		func(c *Config) { c.OutboundQueueLen = 0 },
		func(c *Config) { c.CommandQueueLen = 0 },
		func(c *Config) { c.InputTargetDepth = c.InputQueueLen },
		func(c *Config) { c.InputDrainAfterTicks = 0 },
		func(c *Config) { c.MovingHoldTicks = -1 },
	}
	for i, mutate := range bad {
		cfg := DefaultConfig()
		mutate(&cfg)
		if _, err := NewManager(context.Background(), loadData(t), cfg, quietLogger); err == nil {
			t.Errorf("case %d: NewManager accepted an invalid config", i)
		}
	}
}

// TestConcurrentClients lets the race detector watch many connections
// joining, moving, pinging and leaving while the session ticks.
func TestConcurrentClients(t *testing.T) {
	h := newHarness(t, nil)
	ctx := context.Background()

	stopTicks := make(chan struct{})
	var ticker sync.WaitGroup
	ticker.Add(1)
	go func() {
		defer ticker.Done()
		for {
			select {
			case h.ticks <- time.Time{}:
			case <-stopTicks:
				return
			}
		}
	}()

	var wg sync.WaitGroup
	for c := 0; c < 16; c++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for round := 0; round < 20; round++ {
				peer := h.mgr.NewPeer()
				m, _, err := h.mgr.Join(ctx, signed(h.mgr, joinReq("bot")), peer)
				if err != nil {
					t.Errorf("Join: %v", err)
					return
				}
				if m == nil {
					continue // full: 16 clients compete for the zone's slots
				}
				for seq := uint32(1); seq <= 30; seq++ {
					_ = m.Move(ctx, MoveInput{Seq: seq, DirX: 1, Run: seq%2 == 0})
					if seq%10 == 0 {
						_ = m.Ping(ctx, uint64(seq))
					}
					// Drain so this peer is not removed as slow.
					for len(peer.Out()) > 0 {
						<-peer.Out()
					}
				}
				m.Leave(ReasonLeft)
				<-peer.Done()
			}
		}()
	}
	wg.Wait()
	close(stopTicks)
	ticker.Wait()
}

func TestManagerRejectsZoneThatDoesNotFitTickRate(t *testing.T) {
	cfg := DefaultConfig()
	cfg.TickRateHz = 1 // one tick at run speed is then metres long
	_, err := NewManager(context.Background(), loadData(t), cfg, quietLogger)
	if err == nil {
		t.Fatal("NewManager accepted a tick rate at which one step is too long for the zone")
	}
}
