package wsapi

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"github.com/ufj/server/internal/auth"
	"github.com/ufj/server/internal/auth/authtest"
	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
	"github.com/ufj/server/internal/httpapi"
	"github.com/ufj/server/internal/origin"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/session"
	"github.com/ufj/server/internal/world"
)

const (
	gameDataDir = "../../../../packages/game-data/data"
	lakeID      = "freshwater_lake_01"
	waitFor     = 5 * time.Second
)

// testKey signs the session tokens of the test servers.
var testKey = []byte("wsapi-test-key-0123456789abcdef-0123456789")

// testAccounts numbers the accounts the test servers create.
var testAccounts atomic.Uint64

type okPinger struct{}

func (okPinger) Ping(context.Context) error { return nil }

type testServer struct {
	t       *testing.T
	wsURL   string
	httpURL string
	zone    *gamedata.Zone
	data    *gamedata.Data
	handler *Handler
	cancel  context.CancelFunc
	// accounts is the real account service over an in-memory store.
	accounts *auth.Service
	mem      *authtest.MemStore
}

// newTestServer starts the real stack: the session manager with its real
// 30 Hz ticker, the WebSocket handler and the HTTP router with its
// middleware, on a loopback listener.
func newTestServer(t *testing.T, tuneSession func(*session.Config), tune func(*Config)) *testServer {
	t.Helper()
	return newTestServerWithData(t, nil, tuneSession, tune)
}

// newTestServerWithData lets a test adjust the loaded game data first, e.g.
// to shorten the wait for a bite.
func newTestServerWithData(t *testing.T, tuneData func(*gamedata.Data), tuneSession func(*session.Config), tune func(*Config)) *testServer {
	t.Helper()
	data, err := gamedata.Load(gameDataDir)
	if err != nil {
		t.Fatalf("load game data: %v", err)
	}
	if tuneData != nil {
		tuneData(data)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, cancel := context.WithCancel(context.Background())

	scfg := session.DefaultConfig()
	if tuneSession != nil {
		tuneSession(&scfg)
	}
	mgr, err := session.NewManager(ctx, data, scfg, logger)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	mem := authtest.NewMemStore()
	svc, err := auth.NewService(mem, auth.DefaultConfig(testKey), logger)
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig(scfg.TickRateHz, []string{"http://localhost:5173"})
	cfg.Accounts = svc
	// Every test socket comes from 127.0.0.1 within milliseconds; the
	// handshake buckets have tests of their own (limits_test.go).
	cfg.HandshakeIPRate, cfg.HandshakeIPBurst = 1e6, 1_000_000
	cfg.HandshakeAccountRate, cfg.HandshakeAccountBurst = 1e6, 1_000_000
	if tune != nil {
		tune(&cfg)
	}
	h := NewHandler(ctx, mgr, cfg, logger)
	svc.SetRevoker(h)
	srv := httptest.NewServer(httpapi.NewHandler(logger, okPinger{}, httpapi.BuildInfo{Phase: "1"}, h, &httpapi.Accounts{
		Service: svc, Catches: mem, Origins: origin.New(cfg.AllowedOrigins), ClientIP: cfg.ClientIP,
	}, nil))

	t.Cleanup(func() {
		cancel()
		mgr.Wait()
		waitCtx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if err := h.Wait(waitCtx); err != nil {
			t.Errorf("handler.Wait: %v", err)
		}
		srv.Close()
	})
	return &testServer{
		t:        t,
		wsURL:    "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws",
		httpURL:  srv.URL,
		zone:     data.Zones[lakeID],
		data:     data,
		handler:  h,
		cancel:   cancel,
		accounts: svc,
		mem:      mem,
	}
}

// newAccount creates an account with the given display name and returns it
// with a valid session cookie value.
func (s *testServer) newAccount(name string) (auth.User, string) {
	s.t.Helper()
	u, err := s.mem.CreateUser(context.Background(), fmt.Sprintf("tester%d", testAccounts.Add(1)), name, "$argon2id$unused")
	if err != nil {
		s.t.Fatal(err)
	}
	return u, s.accounts.SessionToken(u)
}

// authHeader is the header of a handshake as a new account.
func (s *testServer) authHeader() http.Header {
	s.t.Helper()
	_, token := s.newAccount("Tester")
	return cookieHeader(token)
}

func cookieHeader(token string) http.Header {
	return http.Header{"Cookie": []string{auth.CookieName + "=" + token}}
}

type client struct {
	t  *testing.T
	ws *websocket.Conn
	// hash is the game data hash of the server, which joinMsg declares.
	hash string
}

func (s *testServer) dial() *client {
	s.t.Helper()
	return s.dialAs("")
}

// dialAs connects as a new account with the given display name (empty: the
// default test name).
func (s *testServer) dialAs(name string) *client {
	s.t.Helper()
	if name == "" {
		name = "Tester"
	}
	_, token := s.newAccount(name)
	return s.dialToken(token)
}

// dialToken connects with a session cookie.
func (s *testServer) dialToken(token string) *client {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, s.wsURL, &websocket.DialOptions{HTTPHeader: cookieHeader(token)})
	if err != nil {
		s.t.Fatalf("dial: %v", err)
	}
	s.t.Cleanup(func() { _ = ws.CloseNow() })
	return &client{t: s.t, ws: ws, hash: s.data.Hash}
}

func (c *client) send(msg *ufjv1.ClientMessage) {
	c.t.Helper()
	frame, err := proto.Marshal(msg)
	if err != nil {
		c.t.Fatalf("marshal: %v", err)
	}
	c.sendRaw(websocket.MessageBinary, frame)
}

func (c *client) sendRaw(typ websocket.MessageType, frame []byte) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	if err := c.ws.Write(ctx, typ, frame); err != nil {
		c.t.Fatalf("write: %v", err)
	}
}

// recv reads the next server message, failing the test on close or timeout.
func (c *client) recv() *ufjv1.ServerMessage {
	c.t.Helper()
	msg, err := c.tryRecv()
	if err != nil {
		c.t.Fatalf("read: %v", err)
	}
	return msg
}

func (c *client) tryRecv() (*ufjv1.ServerMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	typ, frame, err := c.ws.Read(ctx)
	if err != nil {
		return nil, err
	}
	if typ != websocket.MessageBinary {
		c.t.Fatalf("server sent a %v frame, want binary", typ)
	}
	msg := &ufjv1.ServerMessage{}
	if err := proto.Unmarshal(frame, msg); err != nil {
		c.t.Fatalf("server sent an undecodable frame: %v", err)
	}
	return msg, nil
}

// recvUntil skips messages until pick accepts one.
func (c *client) recvUntil(what string, pick func(*ufjv1.ServerMessage) bool) *ufjv1.ServerMessage {
	c.t.Helper()
	deadline := time.Now().Add(waitFor)
	for time.Now().Before(deadline) {
		if msg := c.recv(); pick(msg) {
			return msg
		}
	}
	c.t.Fatalf("no %s within %v", what, waitFor)
	return nil
}

// expectClose reads until the server closes and checks the close code.
func (c *client) expectClose(want websocket.StatusCode) {
	c.t.Helper()
	for {
		_, err := c.tryRecv()
		if err == nil {
			continue
		}
		if got := websocket.CloseStatus(err); got != want {
			c.t.Fatalf("connection ended with %v (close code %d), want close code %d", err, got, want)
		}
		return
	}
}

// joinMsg is the JoinSession of a current client built with the server's
// game data.
func (c *client) joinMsg() *ufjv1.ClientMessage {
	return joinSessionMsg(session.CurrentProtocolVersion, c.hash, lakeID, false)
}

func joinSessionMsg(version uint32, hash, zone string, noTakeover bool) *ufjv1.ClientMessage {
	return &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_JoinSession{JoinSession: &ufjv1.JoinSession{
		ProtocolVersion: version,
		ZoneId:          zone,
		NoTakeover:      noTakeover,
		GameDataSha256:  hash,
	}}}
}

func moveMsg(seq uint32, dirX, dirZ float32, run bool, yaw float32) *ufjv1.ClientMessage {
	return &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_PlayerMove{PlayerMove: &ufjv1.PlayerMove{
		Seq: seq, DirX: dirX, DirZ: dirZ, Run: run, Yaw: yaw,
	}}}
}

func (c *client) join() *ufjv1.Welcome {
	c.t.Helper()
	c.send(c.joinMsg())
	msg := c.recv()
	if msg.GetWelcome() == nil {
		c.t.Fatalf("first message after join = %v, want Welcome", msg)
	}
	return msg.GetWelcome()
}

func snapshotState(snap *ufjv1.WorldSnapshot, id uint32) *ufjv1.PlayerState {
	for _, s := range snap.GetPlayers() {
		if s.GetPlayerId() == id {
			return s
		}
	}
	return nil
}

// TestEndToEndMovementFollowsReference drives a real WebSocket: two clients
// join, one sends inputs, and every snapshot both clients see must equal the
// reference movement applied to exactly the inputs the server says it used.
func TestEndToEndMovementFollowsReference(t *testing.T) {
	s := newTestServer(t, nil, nil)
	mover, watcher := s.dial(), s.dialAs("Watcher")

	w := mover.join()
	if w.GetTickRateHz() != session.TickRateHz || int(w.GetMaxPlayers()) != s.zone.MaxPlayers || w.GetZoneId() != lakeID {
		t.Fatalf("unexpected Welcome: %v", w)
	}
	id := w.GetPlayerId()
	spawn := s.zone.World.SpawnPoints[0]
	if w.GetSelf().GetX() != float32(spawn.X) || w.GetSelf().GetZ() != float32(spawn.Z) {
		t.Fatalf("spawned at (%v, %v), want spawn point 0 (%v, %v)", w.GetSelf().GetX(), w.GetSelf().GetZ(), spawn.X, spawn.Z)
	}

	ww := watcher.join()
	if len(ww.GetPlayers()) != 2 || ww.GetPlayerId() == id {
		t.Fatalf("watcher Welcome = %v, want two players and a different id", ww)
	}
	pj := mover.recvUntil("PlayerJoined", func(m *ufjv1.ServerMessage) bool { return m.GetPlayerJoined() != nil }).GetPlayerJoined()
	if pj.GetPlayer().GetPlayerId() != ww.GetPlayerId() || pj.GetPlayer().GetDisplayName() != "Watcher" {
		t.Fatalf("PlayerJoined = %v", pj)
	}

	// Inputs: walk east, run diagonally (over-long vector, must be clamped),
	// then run into the lake until the shoreline stops the player.
	type input struct {
		dirX, dirZ float32
		run        bool
		yaw        float32
	}
	var inputs []input
	for i := 0; i < 15; i++ {
		inputs = append(inputs, input{1, 0, false, 0.25})
	}
	for i := 0; i < 15; i++ {
		inputs = append(inputs, input{-3, -3, true, -1})
	}
	for i := 0; i < 90; i++ {
		inputs = append(inputs, input{0.1, 1, true, 2})
	}

	dt := 1.0 / float64(w.GetTickRateHz())
	expected := world.State{X: spawn.X, Z: spawn.Z, Yaw: world.WrapYaw(spawn.Yaw)}
	applied := uint32(0) // highest seq folded into expected
	sent := uint32(0)
	sawMoving, sawBlocked := false, false
	idleTicks := 0 // consecutive snapshots without a newly applied input

	// check folds the inputs the server reports as applied into the
	// reference state and compares.
	check := func(who string, snap *ufjv1.WorldSnapshot) {
		st := snapshotState(snap, id)
		if st == nil {
			t.Fatalf("%s: mover missing from snapshot %v", who, snap)
		}
		seq := st.GetLastInputSeq()
		if seq > sent {
			t.Fatalf("%s: server applied seq %d but only %d were sent", who, seq, sent)
		}
		if seq > applied+1 {
			t.Fatalf("%s: last_input_seq jumped from %d to %d in one snapshot; want at most one input per tick", who, applied, seq)
		}
		if seq == applied+1 {
			in := inputs[seq-1]
			expected = world.Step(expected, world.Input{DirX: float64(in.dirX), DirZ: float64(in.dirZ), Run: in.run, Yaw: float64(in.yaw)}, s.zone, dt)
			applied = seq
			idleTicks = 0
		} else {
			idleTicks++
		}
		// The flags are those of the last applied input, held for a few
		// ticks without input; the position never moves on such a tick.
		wantMoving := expected.Moving && idleTicks <= session.MovingHoldTicks
		if st.GetX() != float32(expected.X) || st.GetZ() != float32(expected.Z) || st.GetYaw() != float32(expected.Yaw) ||
			st.GetMoving() != wantMoving || st.GetRunning() != (wantMoving && expected.Running) {
			t.Fatalf("%s: tick %d seq %d: state %v, want x=%v z=%v yaw=%v moving=%v",
				who, snap.GetServerTick(), seq, st, float32(expected.X), float32(expected.Z), float32(expected.Yaw), wantMoving)
		}
		if st.GetMoving() {
			sawMoving = true
		}
	}

	// One input per received snapshot, which is how a client paces itself.
	var lastTick uint64
	for applied < uint32(len(inputs)) {
		if sent < uint32(len(inputs)) {
			in := inputs[sent]
			sent++
			mover.send(moveMsg(sent, in.dirX, in.dirZ, in.run, in.yaw))
		}
		snap := mover.recvUntil("snapshot", func(m *ufjv1.ServerMessage) bool { return m.GetSnapshot() != nil }).GetSnapshot()
		if lastTick != 0 && snap.GetServerTick() != lastTick+1 {
			t.Fatalf("snapshot ticks not consecutive: %d after %d", snap.GetServerTick(), lastTick)
		}
		lastTick = snap.GetServerTick()
		before := applied
		check("mover", snap)
		if applied > before && !expected.Moving {
			sawBlocked = true
		}
	}
	if !sawMoving || !sawBlocked {
		t.Fatalf("test did not cover both cases: moving=%v blocked-at-shoreline=%v", sawMoving, sawBlocked)
	}
	if !s.zone.World.Walkable(expected.X, expected.Z) {
		t.Fatalf("reference ended in the water at (%v, %v)", expected.X, expected.Z)
	}

	// The other client sees the same authoritative position.
	final := watcher.recvUntil("snapshot with the final position", func(m *ufjv1.ServerMessage) bool {
		st := snapshotState(m.GetSnapshot(), id)
		return st != nil && st.GetLastInputSeq() == uint32(len(inputs))
	}).GetSnapshot()
	if st := snapshotState(final, id); st.GetX() != float32(expected.X) || st.GetZ() != float32(expected.Z) {
		t.Fatalf("watcher sees mover at (%v, %v), want (%v, %v)", st.GetX(), st.GetZ(), float32(expected.X), float32(expected.Z))
	}

	// Ping is answered with the same client time.
	mover.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_Ping{Ping: &ufjv1.Ping{ClientTimeMs: 777}}})
	pong := mover.recvUntil("Pong", func(m *ufjv1.ServerMessage) bool { return m.GetPong() != nil }).GetPong()
	if pong.GetClientTimeMs() != 777 || pong.GetServerTick() < lastTick {
		t.Fatalf("pong = %v", pong)
	}

	// LeaveSession: normal close for the leaver, PlayerLeft for the other.
	mover.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_LeaveSession{LeaveSession: &ufjv1.LeaveSession{}}})
	mover.expectClose(websocket.StatusNormalClosure)
	left := watcher.recvUntil("PlayerLeft", func(m *ufjv1.ServerMessage) bool { return m.GetPlayerLeft() != nil }).GetPlayerLeft()
	if left.GetPlayerId() != id {
		t.Fatalf("PlayerLeft = %v, want player %d", left, id)
	}
	snap := watcher.recvUntil("snapshot", func(m *ufjv1.ServerMessage) bool { return m.GetSnapshot() != nil }).GetSnapshot()
	if len(snap.GetPlayers()) != 1 {
		t.Fatalf("snapshot after leave still lists %d players", len(snap.GetPlayers()))
	}
}

func TestJoinRejectedThenClosed(t *testing.T) {
	s := newTestServer(t, nil, nil)
	cases := []struct {
		name string
		msg  *ufjv1.ClientMessage
		want ufjv1.JoinRejected_Reason
	}{
		{"protocol version V1", joinSessionMsg(1, "", lakeID, false), ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		// A client from before V3 has no hash; it must hear "out of date",
		// which it understands, not the reason it does not know.
		{"protocol version V2", joinSessionMsg(2, "", lakeID, false), ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"protocol version V2 with the right hash", joinSessionMsg(2, s.data.Hash, lakeID, false), ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"protocol version from the future", joinSessionMsg(session.CurrentProtocolVersion+1, s.data.Hash, lakeID, false), ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"no game data hash", joinSessionMsg(session.CurrentProtocolVersion, "", lakeID, false), ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"other game data", joinSessionMsg(session.CurrentProtocolVersion, strings.Repeat("0", 64), lakeID, false), ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"game data hash in upper case", joinSessionMsg(session.CurrentProtocolVersion, strings.ToUpper(s.data.Hash), lakeID, false), ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"other game data and an unknown zone", joinSessionMsg(session.CurrentProtocolVersion, "junk", "nowhere", false), ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"unknown zone", joinSessionMsg(session.CurrentProtocolVersion, s.data.Hash, "nowhere", false), ufjv1.JoinRejected_REASON_UNKNOWN_ZONE},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cl := s.dial()
			cl.t = t
			cl.send(c.msg)
			msg := cl.recv()
			if msg.GetJoinRejected() == nil || msg.GetJoinRejected().GetReason() != c.want {
				t.Fatalf("got %v, want JoinRejected(%v)", msg, c.want)
			}
			cl.expectClose(CloseJoinRejected)
		})
	}
}

func TestSessionFullOverWebSocket(t *testing.T) {
	s := newTestServer(t, nil, nil)
	ids := map[uint32]bool{}
	for i := 0; i < s.zone.MaxPlayers; i++ {
		w := s.dial().join()
		ids[w.GetPlayerId()] = true
	}
	if len(ids) != s.zone.MaxPlayers {
		t.Fatalf("%d distinct ids for %d players", len(ids), s.zone.MaxPlayers)
	}
	late := s.dial()
	late.send(late.joinMsg())
	msg := late.recv()
	if msg.GetJoinRejected().GetReason() != ufjv1.JoinRejected_REASON_SESSION_FULL {
		t.Fatalf("extra client got %v, want JoinRejected(SESSION_FULL)", msg)
	}
	late.expectClose(CloseJoinRejected)
}

func TestMessagesBeforeJoinAreIgnored(t *testing.T) {
	s := newTestServer(t, nil, nil)
	cl := s.dial()
	cl.send(moveMsg(1, 1, 0, true, 0))
	cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_Ping{Ping: &ufjv1.Ping{ClientTimeMs: 1}}})
	cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_LeaveSession{LeaveSession: &ufjv1.LeaveSession{}}})
	cl.send(&ufjv1.ClientMessage{}) // empty payload

	// The connection is still usable and the first thing sent is the Welcome
	// (no Pong for the pre-join ping); the pre-join move was not applied.
	w := cl.join()
	cl.send(cl.joinMsg()) // a second join is ignored too
	snap := cl.recvUntil("snapshot", func(m *ufjv1.ServerMessage) bool {
		if m.GetPong() != nil || m.GetWelcome() != nil || m.GetJoinRejected() != nil {
			t.Fatalf("unexpected %v after join", m)
		}
		return m.GetSnapshot() != nil
	}).GetSnapshot()
	st := snapshotState(snap, w.GetPlayerId())
	if st.GetLastInputSeq() != 0 || st.GetX() != w.GetSelf().GetX() {
		t.Fatalf("pre-join move was applied: %v", st)
	}
	if len(snap.GetPlayers()) != 1 {
		t.Fatalf("second join created another player: %v", snap)
	}
}

func TestBadFramesCloseTheConnection(t *testing.T) {
	s := newTestServer(t, nil, nil)
	garbage := []byte{0xff, 0xff, 0xff, 0xff, 0xff}
	if err := proto.Unmarshal(garbage, &ufjv1.ClientMessage{}); err == nil {
		t.Fatal("test bug: garbage decodes as a ClientMessage")
	}

	t.Run("garbage before join", func(t *testing.T) {
		cl := s.dial()
		cl.t = t
		cl.sendRaw(websocket.MessageBinary, garbage)
		cl.expectClose(websocket.StatusInvalidFramePayloadData)
	})
	t.Run("text frame", func(t *testing.T) {
		cl := s.dial()
		cl.t = t
		cl.sendRaw(websocket.MessageText, []byte("hello"))
		cl.expectClose(websocket.StatusInvalidFramePayloadData)
	})
	t.Run("oversized frame", func(t *testing.T) {
		cl := s.dial()
		cl.t = t
		cl.sendRaw(websocket.MessageBinary, bytes.Repeat([]byte{0}, int(s.handler.cfg.MaxMessageBytes)+1))
		cl.expectClose(websocket.StatusMessageTooBig)
	})
	t.Run("largest allowed frame is read", func(t *testing.T) {
		cl := s.dial()
		cl.t = t
		// Exactly at the limit; not a valid message, so the answer is the
		// malformed close, which proves the frame was read, not cut off.
		cl.sendRaw(websocket.MessageBinary, bytes.Repeat([]byte{0xff}, int(s.handler.cfg.MaxMessageBytes)))
		cl.expectClose(websocket.StatusInvalidFramePayloadData)
	})
	t.Run("garbage after join removes the player", func(t *testing.T) {
		watcher := s.dial()
		watcher.t = t
		watcher.join()
		cl := s.dial()
		cl.t = t
		id := cl.join().GetPlayerId()
		cl.sendRaw(websocket.MessageBinary, garbage)
		cl.expectClose(websocket.StatusInvalidFramePayloadData)
		left := watcher.recvUntil("PlayerLeft", func(m *ufjv1.ServerMessage) bool { return m.GetPlayerLeft() != nil })
		if left.GetPlayerLeft().GetPlayerId() != id {
			t.Fatalf("PlayerLeft = %v, want %d", left, id)
		}
	})
}

// A connection that drops without a close frame keeps its seat (section
// 7): the others see the player away, not leaving, and the same account
// reconnecting with no_takeover resumes the very seat.
func TestAbruptDisconnectHoldsTheSeat(t *testing.T) {
	s := newTestServer(t, nil, nil)
	watcher := s.dial()
	watcher.join()
	_, token := s.newAccount("Gone")
	gone := s.dialToken(token)
	id := gone.join().GetPlayerId()
	_ = gone.ws.CloseNow() // drop the TCP connection without a close frame

	watcher.recvUntil("the dropped player shown away", func(m *ufjv1.ServerMessage) bool {
		if m.GetPlayerLeft() != nil {
			t.Fatalf("seat released at once: %v", m)
		}
		st := snapshotState(m.GetSnapshot(), id)
		return st != nil && st.GetAway()
	})
	back := s.dialToken(token)
	back.send(joinSessionMsg(session.CurrentProtocolVersion, back.hash, lakeID, true))
	w := back.recv().GetWelcome()
	if w == nil || !w.GetResumed() || w.GetPlayerId() != id {
		t.Fatalf("reconnect got %v, want a resumed Welcome for player %d", w, id)
	}
}

// A second tab of the same account takes the seat over: the first gets 4004.
func TestSecondConnectionReplacesTheFirst(t *testing.T) {
	s := newTestServer(t, nil, nil)
	_, token := s.newAccount("Twice")
	first := s.dialToken(token)
	id := first.join().GetPlayerId()
	second := s.dialToken(token)
	w := second.join()
	if w.GetPlayerId() != id || !w.GetResumed() {
		t.Fatalf("second tab got %v, want the seat of player %d", w, id)
	}
	first.expectClose(CloseReplaced)
	// The first connection's end does not cost the second its seat.
	second.send(moveMsg(1, 0, 0, false, 0))
	second.recvUntil("snapshot with the input applied", func(m *ufjv1.ServerMessage) bool {
		st := snapshotState(m.GetSnapshot(), id)
		return st != nil && st.GetLastInputSeq() == 1
	})
}

func TestRateLimitClosesTheConnection(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.RatePerSecond = 1
		c.RateBurst = 5
	})
	cl := s.dial()
	cl.join() // 1 token
	for seq := uint32(1); seq <= 10; seq++ {
		// Writes can fail once the server has closed; that is the point.
		frame, _ := proto.Marshal(moveMsg(seq, 1, 0, false, 0))
		ctx, cancel := context.WithTimeout(context.Background(), waitFor)
		err := cl.ws.Write(ctx, websocket.MessageBinary, frame)
		cancel()
		if err != nil {
			break
		}
	}
	cl.expectClose(websocket.StatusPolicyViolation)
}

func TestJoinTimeout(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) { c.JoinTimeout = 100 * time.Millisecond })
	cl := s.dial()
	start := time.Now()
	cl.expectClose(CloseJoinTimeout)
	if d := time.Since(start); d < 80*time.Millisecond {
		t.Fatalf("closed after %v, before the join timeout", d)
	}
}

func TestIdleTimeoutHoldsTheSeat(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.JoinTimeout = 50 * time.Millisecond
		c.IdleTimeout = 300 * time.Millisecond
	})
	watcher := s.dial()
	watcher.join()
	// The watcher stays alive by sending pings.
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		ping, _ := proto.Marshal(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_Ping{Ping: &ufjv1.Ping{}}})
		for {
			select {
			case <-stop:
				return
			case <-time.After(50 * time.Millisecond):
				_ = watcher.ws.Write(context.Background(), websocket.MessageBinary, ping)
			}
		}
	}()

	idle := s.dial()
	id := idle.join().GetPlayerId()
	start := time.Now()
	idle.expectClose(CloseIdleTimeout)
	if d := time.Since(start); d < 250*time.Millisecond {
		t.Fatalf("idle connection closed after only %v", d)
	}
	// An idle timeout is a lost connection: the seat is held, shown away.
	watcher.recvUntil("the idle player shown away", func(m *ufjv1.ServerMessage) bool {
		if m.GetPlayerLeft() != nil {
			t.Fatalf("seat released at once: %v", m)
		}
		st := snapshotState(m.GetSnapshot(), id)
		return st != nil && st.GetAway()
	})
}

func TestOriginCheck(t *testing.T) {
	s := newTestServer(t, nil, nil)
	host := strings.TrimPrefix(s.httpURL, "http://")
	cases := []struct {
		origin string
		want   int
	}{
		{"", http.StatusSwitchingProtocols},                      // not a browser
		{"http://localhost:5173", http.StatusSwitchingProtocols}, // configured
		{"HTTP://LOCALHOST:5173", http.StatusSwitchingProtocols}, // case-insensitive
		{"http://" + host, http.StatusSwitchingProtocols},        // same origin
		{"http://evil.example", http.StatusForbidden},
		{"https://localhost:5173", http.StatusForbidden}, // scheme matters
		{"http://localhost:5174", http.StatusForbidden},  // port matters
		{"http://localhost:5173.evil.example", http.StatusForbidden},
		{"null", http.StatusForbidden},
	}
	for _, c := range cases {
		opts := &websocket.DialOptions{HTTPHeader: s.authHeader()}
		if c.origin != "" {
			opts.HTTPHeader.Set("Origin", c.origin)
		}
		ctx, cancel := context.WithTimeout(context.Background(), waitFor)
		ws, resp, err := websocket.Dial(ctx, s.wsURL, opts)
		cancel()
		if ws != nil {
			_ = ws.CloseNow()
		}
		if resp == nil {
			t.Fatalf("origin %q: no HTTP response: %v", c.origin, err)
		}
		if resp.StatusCode != c.want {
			t.Errorf("origin %q: status %d, want %d", c.origin, resp.StatusCode, c.want)
		}
	}
}

func TestPlainHTTPRequestToWSIsRefused(t *testing.T) {
	s := newTestServer(t, nil, nil)
	req, _ := http.NewRequest(http.MethodGet, s.httpURL+"/ws", nil)
	req.Header = s.authHeader()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("GET /ws without upgrade: status %d, want 426", resp.StatusCode)
	}
	// The failed upgrade happened after registration: the connection is
	// out of the registry again, and its slot is free.
	if n := s.handler.registered(); n != 0 {
		t.Fatalf("%d connections left in the registry after a failed upgrade", n)
	}
	s.handler.mu.Lock()
	open := s.handler.open
	s.handler.mu.Unlock()
	if open != 0 {
		t.Fatalf("%d slots held after a failed upgrade", open)
	}
}

func TestConnectionLimit(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) { c.MaxConnections = 2 })
	a, b := s.dial(), s.dial()
	a.join()
	b.join()

	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	ws, resp, err := websocket.Dial(ctx, s.wsURL, &websocket.DialOptions{HTTPHeader: s.authHeader()})
	if err == nil {
		_ = ws.CloseNow()
		t.Fatal("third connection accepted, want 503")
	}
	if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("third connection: resp %v err %v, want 503", resp, err)
	}

	// Closing one frees the slot.
	_ = a.ws.CloseNow()
	deadline := time.Now().Add(waitFor)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), waitFor)
		ws, _, err := websocket.Dial(ctx, s.wsURL, &websocket.DialOptions{HTTPHeader: s.authHeader()})
		cancel()
		if err == nil {
			_ = ws.CloseNow()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("slot not freed after a disconnect: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestShutdownClosesConnections(t *testing.T) {
	s := newTestServer(t, nil, nil)
	joined := s.dial()
	joined.join()
	unjoined := s.dial()

	s.cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		unjoined.expectClose(websocket.StatusGoingAway)
	}()
	joined.expectClose(websocket.StatusGoingAway)
	<-done

	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	if err := s.handler.Wait(ctx); err != nil {
		t.Fatalf("connections still open after shutdown: %v", err)
	}
	// New connections are refused while shutting down.
	dctx, dcancel := context.WithTimeout(context.Background(), waitFor)
	defer dcancel()
	if ws, resp, err := websocket.Dial(dctx, s.wsURL, &websocket.DialOptions{HTTPHeader: s.authHeader()}); err == nil {
		_ = ws.CloseNow()
		t.Fatal("connection accepted after shutdown")
	} else if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("dial after shutdown: resp %v err %v, want 503", resp, err)
	}
}

func TestRateLimiter(t *testing.T) {
	t0 := time.Unix(1000, 0)
	l := newRateLimiter(10, 3, t0)
	for i := 0; i < 3; i++ {
		if !l.allow(t0) {
			t.Fatalf("burst message %d refused", i)
		}
	}
	if l.allow(t0) {
		t.Fatal("message beyond the burst allowed")
	}
	if l.allow(t0.Add(50 * time.Millisecond)) { // half a token
		t.Fatal("allowed before a full token was refilled")
	}
	if !l.allow(t0.Add(100 * time.Millisecond)) {
		t.Fatal("refused after a token was refilled")
	}
	// A long pause refills only up to the burst.
	later := t0.Add(time.Hour)
	for i := 0; i < 3; i++ {
		if !l.allow(later) {
			t.Fatalf("message %d after pause refused", i)
		}
	}
	if l.allow(later) {
		t.Fatal("bucket refilled beyond the burst")
	}
	// A clock that steps backwards must not mint tokens.
	if l.allow(later.Add(-time.Minute)) {
		t.Fatal("tokens minted when time went backwards")
	}
}

func TestParseOrigins(t *testing.T) {
	got, err := ParseOrigins(" http://localhost:5173 , HTTPS://Play.Example.com ,")
	if err != nil {
		t.Fatalf("ParseOrigins: %v", err)
	}
	if len(got) != 2 || got[0] != "http://localhost:5173" || got[1] != "https://play.example.com" {
		t.Fatalf("got %v", got)
	}
	for _, bad := range []string{"*", "localhost:5173", "http://", "http://a/b", "ws://localhost", "http://*.example.com", "http://u:p@host", "http://host?x=1"} {
		if _, err := ParseOrigins(bad); err == nil {
			t.Errorf("ParseOrigins(%q) accepted", bad)
		}
	}
	if got, err := ParseOrigins(""); err != nil || len(got) != 0 {
		t.Errorf("empty list: %v, %v", got, err)
	}
}

// dialStatus tries to open a socket and returns the HTTP status of the
// handshake (101 on success). The socket, if any, is returned open.
func (s *testServer) dialStatus() (*websocket.Conn, int) {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	_, token := s.newAccount("Tester")
	ws, resp, err := websocket.Dial(ctx, s.wsURL, &websocket.DialOptions{HTTPHeader: cookieHeader(token)})
	if resp == nil {
		s.t.Fatalf("dial: no HTTP response: %v", err)
	}
	if ws != nil {
		s.t.Cleanup(func() { _ = ws.CloseNow() })
	}
	return ws, resp.StatusCode
}

// eventuallyDials retries until a socket opens: the server frees a slot a
// moment after the client sees the effect that frees it.
func (s *testServer) eventuallyDials(why string) {
	s.t.Helper()
	deadline := time.Now().Add(waitFor)
	for {
		ws, status := s.dialStatus()
		if ws != nil {
			_ = ws.CloseNow()
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("%s: still refused with %d", why, status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPerAddressConnectionLimit(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.MaxConnsPerIP = 3
		c.MaxUnjoinedPerIP = 3
	})
	// Every test connection comes from 127.0.0.1, i.e. one address.
	clients := []*client{s.dial(), s.dial(), s.dial()}
	for i, c := range clients {
		c.join() // joined sockets count against the address total too
		_ = i
	}
	if ws, status := s.dialStatus(); ws != nil || status != http.StatusTooManyRequests {
		t.Fatalf("4th connection from one address: status %d, want 429", status)
	}
	// The limit is per address, not global: the server as a whole has room.
	if s.handler.cfg.MaxConnections <= 3 {
		t.Fatal("test bug: global limit would explain the refusal")
	}
	_ = clients[0].ws.CloseNow()
	s.eventuallyDials("after one of the address's sockets closed")
}

func TestUnjoinedConnectionLimitPerAddress(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.MaxConnsPerIP = 5
		c.MaxUnjoinedPerIP = 2
	})
	a, _ := s.dial(), s.dial() // two sockets that have not joined
	if ws, status := s.dialStatus(); ws != nil || status != http.StatusTooManyRequests {
		t.Fatalf("3rd unjoined connection: status %d, want 429", status)
	}
	// Joining moves a socket out of the unjoined allowance.
	a.join()
	s.eventuallyDials("after one socket joined")
}

func TestHandlerClampsUnjoinedLimit(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.MaxConnsPerIP = 1
		c.MaxUnjoinedPerIP = 8
	})
	if got := s.handler.cfg.MaxUnjoinedPerIP; got != 1 {
		t.Fatalf("MaxUnjoinedPerIP = %d, want it clamped to MaxConnsPerIP (1)", got)
	}
}

// TestOnlyMoveAndPingCountAsActivity: a joined socket that sends frames which
// decode but do nothing (empty messages, repeated joins) is idle and loses
// its player slot.
func TestOnlyMoveAndPingCountAsActivity(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.JoinTimeout = 50 * time.Millisecond
		c.IdleTimeout = 400 * time.Millisecond
	})
	squatter := s.dial()
	squatter.join()
	start := time.Now()

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		empty, _ := proto.Marshal(&ufjv1.ClientMessage{})
		again, _ := proto.Marshal(squatter.joinMsg())
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			case <-time.After(40 * time.Millisecond):
				frame := empty
				if i%2 == 1 {
					frame = again
				}
				ctx, cancel := context.WithTimeout(context.Background(), waitFor)
				err := squatter.ws.Write(ctx, websocket.MessageBinary, frame)
				cancel()
				if err != nil {
					return
				}
			}
		}
	}()
	squatter.expectClose(CloseIdleTimeout)
	if d := time.Since(start); d < 350*time.Millisecond || d > 3*time.Second {
		t.Fatalf("closed after %v, want about the 400 ms idle timeout", d)
	}
}

func TestMoveKeepsConnectionAlive(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.JoinTimeout = 50 * time.Millisecond
		c.IdleTimeout = 300 * time.Millisecond
	})
	cl := s.dial()
	id := cl.join().GetPlayerId()
	deadline := time.Now().Add(1200 * time.Millisecond) // four idle timeouts
	for seq := uint32(1); time.Now().Before(deadline); seq++ {
		cl.send(moveMsg(seq, 0, 0, false, 0))
		snap := cl.recvUntil("snapshot", func(m *ufjv1.ServerMessage) bool { return m.GetSnapshot() != nil })
		if snapshotState(snap.GetSnapshot(), id) == nil {
			t.Fatal("active player disappeared from the snapshot")
		}
	}
}

func TestIPKey(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:51234":                        "127.0.0.1",
		"203.0.113.9:80":                         "203.0.113.9",
		"[::ffff:203.0.113.9]:80":                "203.0.113.9", // IPv4-mapped
		"[::1]:8080":                             "::/48",
		"[2001:db8:1:2:aaaa:bbbb:cccc:dddd]:443": "2001:db8:1::/48",
		"[2001:db8:1:2::1]:443":                  "2001:db8:1::/48",
		"[2001:db8:1:3::1]:443":                  "2001:db8:1::/48", // another /64 of the same /48 (security review S2)
		"[2001:db8:2::1]:443":                    "2001:db8:2::/48",
		"[fe80::1%en0]:443":                      "fe80::/48",
		"198.51.100.7":                           "198.51.100.7", // a bare address from clientip
		"2001:db8:1:ff::9":                       "2001:db8:1::/48",
		"not-an-address":                         "not-an-address",
	}
	for in, want := range cases {
		if got := ipKey(in); got != want {
			t.Errorf("ipKey(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestForwardedHeaderIsNotTrusted: a client cannot dodge the per-address
// limit by claiming another address in a header.
func TestForwardedHeaderIsNotTrusted(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.MaxConnsPerIP = 1
		c.MaxUnjoinedPerIP = 1
	})
	s.dial()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	header := s.authHeader()
	header.Set("X-Forwarded-For", "198.51.100.7")
	header.Set("X-Real-IP", "198.51.100.7")
	header.Set("Forwarded", "for=198.51.100.7")
	ws, resp, _ := websocket.Dial(ctx, s.wsURL, &websocket.DialOptions{HTTPHeader: header})
	if ws != nil {
		_ = ws.CloseNow()
		t.Fatal("a forged forwarding header got around the per-address limit")
	}
	if resp == nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("resp = %v, want 429", resp)
	}
}

func fishingOf(snap *ufjv1.WorldSnapshot, id uint32) *ufjv1.FishingState {
	for _, fs := range snap.GetFishing() {
		if fs.GetPlayerId() == id {
			return fs
		}
	}
	return nil
}

// TestEndToEndFishing plays casts to their FishingResult over a real
// WebSocket with a second client watching.
func TestEndToEndFishing(t *testing.T) {
	s := newTestServerWithData(t, func(d *gamedata.Data) {
		// On the real lake a bite takes 15 to 40 s; a test uses the
		// fast-bite fixture, a set of data files, instead.
		*d = *gamedatatest.LoadFastBites(t, gameDataDir)
	}, nil, nil)
	angler, watcher := s.dial(), s.dial()
	w := angler.join()
	id := w.GetPlayerId()
	watcher.join()
	isSnap := func(m *ufjv1.ServerMessage) bool { return m.GetSnapshot() != nil }

	cast := func(yaw, power float32) {
		angler.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Yaw: yaw, Power: power}}})
	}
	// Where a cast straight at the lake (yaw 0 is +z) lands for a power:
	// the zone's cast distance range, scaled.
	span := s.data.Zones[lakeID].Fishing.CastDistanceM
	landsAt := func(z, power float32) float32 {
		return float32(float64(z) + span[0] + float64(power)*(span[1]-span[0]))
	}
	near := func(a, b float32) bool { return a-b < 1e-3 && b-a < 1e-3 }

	// A cast at dry land is refused, and only the caster is told.
	cast(3.14159, 0.5)
	rej := angler.recvUntil("CastRejected", func(m *ufjv1.ServerMessage) bool { return m.GetCastRejected() != nil })
	if rej.GetCastRejected().GetReason() != ufjv1.CastRejected_REASON_TARGET_NOT_WATER {
		t.Fatalf("cast away from the lake: %v", rej)
	}

	// A cast at the lake: both clients see the float fly, then sit.
	const firstPower, secondPower = 0.8, 0.2
	cast(0, firstPower)
	seq := uint32(0)
	var bite *ufjv1.BiteSignal
	sawCasting, sawWaiting := false, false
	for bite == nil {
		// Stand still until the cast is accepted (a movement input queued
		// in the same tick would get it rejected as MOVING), then hold a
		// direction key all the while: the position must not change.
		seq++
		dir := float32(0)
		if sawCasting {
			dir = 1
		}
		angler.send(moveMsg(seq, dir, 0, true, 0))
		msg := angler.recv()
		if msg.GetCastRejected() != nil || msg.GetFishingResult() != nil {
			t.Fatalf("unexpected %v while waiting for a bite", msg)
		}
		if b := msg.GetBiteSignal(); b != nil {
			bite = b
			break
		}
		snap := msg.GetSnapshot()
		if snap == nil {
			continue
		}
		fs := fishingOf(snap, id)
		switch fs.GetPhase() {
		case ufjv1.FishingPhase_FISHING_PHASE_CASTING:
			sawCasting = true
		case ufjv1.FishingPhase_FISHING_PHASE_WAITING:
			sawWaiting = true
		}
		if fs != nil {
			st := snapshotState(snap, id)
			if st.GetX() != w.GetSelf().GetX() || st.GetZ() != w.GetSelf().GetZ() {
				t.Fatalf("player moved to (%v, %v) while fishing", st.GetX(), st.GetZ())
			}
			if want := landsAt(w.GetSelf().GetZ(), firstPower); !near(fs.GetFloatZ(), want) || !near(fs.GetFloatX(), w.GetSelf().GetX()) {
				t.Fatalf("float at (%v, %v), want (%v, %v) for power %v", fs.GetFloatX(), fs.GetFloatZ(), w.GetSelf().GetX(), want, firstPower)
			}
		}
	}
	if !sawCasting || !sawWaiting {
		t.Fatalf("phases seen before the bite: casting=%v waiting=%v", sawCasting, sawWaiting)
	}
	if bite.GetPlayerId() != id || bite.GetStartTick() == 0 {
		t.Fatalf("bite signal: %v", bite)
	}
	// The snapshot right after the signal shows BITING for that tick.
	snap := angler.recvUntil("snapshot", isSnap).GetSnapshot()
	if fs := fishingOf(snap, id); fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_BITING || snap.GetServerTick() != bite.GetStartTick() || fs.GetPhaseTicks() != 0 {
		t.Fatalf("snapshot after BiteSignal(start %d): tick %d, %v", bite.GetStartTick(), snap.GetServerTick(), fs)
	}

	// Striking at once is always too early (every signal has a lead-in).
	angler.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_StrikeRequest{StrikeRequest: &ufjv1.StrikeRequest{}}})
	res := angler.recvUntil("FishingResult", func(m *ufjv1.ServerMessage) bool { return m.GetFishingResult() != nil }).GetFishingResult()
	if res.GetPlayerId() != id || res.GetOutcome() != ufjv1.FishingResult_OUTCOME_MISS_EARLY ||
		res.GetSpeciesId() != "" || res.GetWeightG() != 0 || res.GetFightTicks() != 0 {
		t.Fatalf("result = %v, want a bare MISS_EARLY", res)
	}
	// Only the angler learns which fish let go (missed_species_id).
	if res.GetMissedSpeciesId() == "" {
		t.Fatalf("result = %v: the angler's copy of a MISS_EARLY names no missed species", res)
	}
	// The snapshot that follows the result has no fishing entry any more.
	if fs := fishingOf(angler.recvUntil("snapshot", isSnap).GetSnapshot(), id); fs != nil {
		t.Fatalf("fishing entry after the result: %v", fs)
	}

	// The watcher got the same signal and the same result, in that order,
	// and never a CastRejected.
	var watchedBite *ufjv1.BiteSignal
	watchedRes := watcher.recvUntil("FishingResult", func(m *ufjv1.ServerMessage) bool {
		if m.GetCastRejected() != nil {
			t.Fatalf("watcher received %v", m)
		}
		if b := m.GetBiteSignal(); b != nil {
			watchedBite = b
		}
		return m.GetFishingResult() != nil
	}).GetFishingResult()
	// The watcher's copy is the angler's without missed_species_id.
	publicRes := proto.Clone(res).(*ufjv1.FishingResult)
	publicRes.MissedSpeciesId = ""
	if !proto.Equal(watchedBite, bite) || !proto.Equal(watchedRes, publicRes) || watchedRes.GetMissedSpeciesId() != "" {
		t.Fatalf("watcher saw bite %v and result %v", watchedBite, watchedRes)
	}

	// Movement works again after the result.
	moved := angler.recvUntil("movement after the result", func(m *ufjv1.ServerMessage) bool {
		seq++
		angler.send(moveMsg(seq, 1, 0, true, 0))
		st := snapshotState(m.GetSnapshot(), id)
		return st != nil && st.GetX() > w.GetSelf().GetX()
	})
	_ = moved

	// Stop and cast again. The cast is refused while the last movement
	// inputs are still queued (MOVING) and until the spacing after the
	// previous result has passed (TOO_SOON); a client simply asks again.
	asked, tooSoon := false, false
	var state *ufjv1.FishingState
	angler.recvUntil("accepted second cast", func(m *ufjv1.ServerMessage) bool {
		switch m.GetCastRejected().GetReason() {
		case ufjv1.CastRejected_REASON_TOO_SOON:
			tooSoon = true
			asked = false
		case ufjv1.CastRejected_REASON_MOVING:
			asked = false
		}
		if m.GetSnapshot() == nil {
			return false
		}
		if state = fishingOf(m.GetSnapshot(), id); state != nil {
			return true
		}
		if !asked {
			asked = true
			cast(0, secondPower)
		}
		return false
	})
	if !tooSoon {
		t.Fatal("a cast right after a result was never refused as TOO_SOON")
	}
	gear := s.data.Gear
	initial := float32(gear.InitialDragN)
	// A different power lands the float at a different distance.
	if want := landsAt(w.GetSelf().GetZ(), secondPower); !near(state.GetFloatZ(), want) || near(state.GetFloatZ(), landsAt(w.GetSelf().GetZ(), firstPower)) {
		t.Fatalf("second cast: float z = %v, want %v for power %v", state.GetFloatZ(), want, secondPower)
	}
	if state.GetReeling() || state.GetDragN() != initial {
		t.Fatalf("fresh cast: reeling=%v drag=%v, want false and %v", state.GetReeling(), state.GetDragN(), initial)
	}

	// ReelInput with both a flag and drag steps: both must arrive.
	reel := func(reeling bool, steps int32) {
		angler.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_ReelInput{ReelInput: &ufjv1.ReelInput{Reeling: reeling, DragSteps: steps}}})
	}
	bitten := false // the second bite may begin while the reel is being checked
	awaitReel := func(what string, reeling bool, drag float32) {
		t.Helper()
		var last *ufjv1.FishingState
		deadline := time.Now().Add(waitFor)
		for time.Now().Before(deadline) {
			msg := angler.recv()
			if msg.GetFishingResult() != nil {
				t.Fatalf("%s: the cast ended (%v) before the reel state was seen", what, msg.GetFishingResult())
			}
			if msg.GetBiteSignal() != nil && msg.GetBiteSignal().GetPlayerId() == id {
				bitten = true
			}
			if fs := fishingOf(msg.GetSnapshot(), id); fs != nil {
				last = fs
				if fs.GetReeling() == reeling && fs.GetDragN() == drag {
					return
				}
			}
		}
		t.Fatalf("%s: last state reeling=%v drag=%v, want reeling=%v drag=%v", what, last.GetReeling(), last.GetDragN(), reeling, drag)
	}
	step := float32(gear.DragStepN)
	reel(true, 2)
	awaitReel("ReelInput{reeling: true, drag_steps: 2}", true, initial+2*step)
	reel(false, -1)
	awaitReel("ReelInput{reeling: false, drag_steps: -1}", false, initial+step)
	reel(true, 0)
	awaitReel("ReelInput{reeling: true}", true, initial+step)

	// RetrieveRequest during a bite ends the cast as RETRIEVED. A strike at
	// this moment would be a MISS_EARLY, so the two cannot be confused.
	if !bitten {
		angler.recvUntil("second BiteSignal", func(m *ufjv1.ServerMessage) bool {
			return m.GetBiteSignal() != nil && m.GetBiteSignal().GetPlayerId() == id
		})
	}
	angler.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_RetrieveRequest{RetrieveRequest: &ufjv1.RetrieveRequest{}}})
	res = angler.recvUntil("FishingResult", func(m *ufjv1.ServerMessage) bool { return m.GetFishingResult() != nil }).GetFishingResult()
	if res.GetOutcome() != ufjv1.FishingResult_OUTCOME_RETRIEVED {
		t.Fatalf("retrieve during a bite: %v, want RETRIEVED", res)
	}
}

// TestFishingMessagesBeforeJoinAreIgnored: like every other message.
func TestFishingMessagesBeforeJoinAreIgnored(t *testing.T) {
	s := newTestServer(t, nil, nil)
	cl := s.dial()
	cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Power: 0.5}}})
	cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_StrikeRequest{StrikeRequest: &ufjv1.StrikeRequest{}}})
	cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_ReelInput{ReelInput: &ufjv1.ReelInput{Reeling: true}}})
	cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_RetrieveRequest{RetrieveRequest: &ufjv1.RetrieveRequest{}}})
	w := cl.join()
	for i := 0; i < 5; i++ {
		snap := cl.recvUntil("snapshot", func(m *ufjv1.ServerMessage) bool {
			if m.GetCastRejected() != nil || m.GetFishingResult() != nil {
				t.Fatalf("a pre-join fishing message had an effect: %v", m)
			}
			return m.GetSnapshot() != nil
		}).GetSnapshot()
		if fishingOf(snap, w.GetPlayerId()) != nil {
			t.Fatal("a pre-join cast was applied")
		}
	}
}

// TestFishingMessagesCountAsActivity: an angler waiting for a bite sends no
// movement, so reel input must keep the connection alive.
func TestFishingMessagesCountAsActivity(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.JoinTimeout = 50 * time.Millisecond
		c.IdleTimeout = 300 * time.Millisecond
	})
	cl := s.dial()
	id := cl.join().GetPlayerId()
	cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Power: 0.5}}})
	deadline := time.Now().Add(1200 * time.Millisecond) // four idle timeouts
	last := time.Now()
	for time.Now().Before(deadline) {
		if time.Since(last) > 100*time.Millisecond {
			last = time.Now()
			cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_ReelInput{ReelInput: &ufjv1.ReelInput{}}})
		}
		snap := cl.recvUntil("snapshot", func(m *ufjv1.ServerMessage) bool { return m.GetSnapshot() != nil }).GetSnapshot()
		if snapshotState(snap, id) == nil {
			t.Fatal("angler disappeared from the snapshot")
		}
	}
}

// TestFishingFloodIsRateLimited: fishing messages draw from the same token
// bucket as everything else.
func TestFishingFloodIsRateLimited(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) {
		c.RatePerSecond = 1
		c.RateBurst = 5
	})
	cl := s.dial()
	cl.join()
	frame, _ := proto.Marshal(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_ReelInput{ReelInput: &ufjv1.ReelInput{Reeling: true, DragSteps: 1}}})
	for i := 0; i < 10; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), waitFor)
		err := cl.ws.Write(ctx, websocket.MessageBinary, frame)
		cancel()
		if err != nil {
			break
		}
	}
	cl.expectClose(websocket.StatusPolicyViolation)
}

// Without an identity source (the production server until accounts are
// wired in) nobody gets in: there is no anonymous way to join.
func TestNoIdentitySourceRefusesEveryHandshake(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) { c.Accounts = nil })
	ws, status := s.dialStatus()
	if ws != nil {
		_ = ws.CloseNow()
		t.Fatal("handshake succeeded without an identity source")
	}
	if status != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", status)
	}
}

// An unauthenticated handshake is refused with 401 before it takes a slot.
func TestUnauthenticatedHandshakeTakesNoSlot(t *testing.T) {
	s := newTestServer(t, nil, func(c *Config) { c.MaxConnections = 1 })
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	for n := range 4 {
		var hdr http.Header // no cookie, then a forged one
		if n%2 == 1 {
			hdr = cookieHeader("v1.AAAA.BBBB")
		}
		ws, resp, err := websocket.Dial(ctx, s.wsURL, &websocket.DialOptions{HTTPHeader: hdr})
		if err == nil {
			_ = ws.CloseNow()
			t.Fatal("unauthenticated handshake succeeded")
		}
		if resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("response %v, want 401", resp)
		}
	}
	// The single slot is still free.
	s.dial().join()
}

func TestCloseCodesOfSeatReasons(t *testing.T) {
	cases := []struct {
		reason session.CloseReason
		code   websocket.StatusCode
		text   string
	}{
		{session.ReasonReplaced, 4004, "replaced"},
		{session.ReasonLoggedOut, 4005, "logged_out"},
		{session.ReasonSeatReleased, 4006, "seat_released"},
	}
	for _, c := range cases {
		code, ok := closeCode(c.reason)
		if !ok || code != c.code || c.reason.String() != c.text {
			t.Errorf("%v: closeCode = %d, %v; String = %q; want %d, true, %q", c.reason, code, ok, c.reason.String(), c.code, c.text)
		}
	}
}

// TestCastMethodReachesTheRoom: the method of a CastRequest goes through the
// handler unchanged; the room accepts BOTTOM in the lake (which offers it)
// and rejects a value it does not know.
func TestCastMethodReachesTheRoom(t *testing.T) {
	s := newTestServer(t, nil, nil)
	cl := s.dial()
	id := cl.join().GetPlayerId()
	cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Power: 0.5, Method: 42}}})
	rej := cl.recvUntil("CastRejected", func(m *ufjv1.ServerMessage) bool { return m.GetCastRejected() != nil }).GetCastRejected()
	if rej.GetReason() != ufjv1.CastRejected_REASON_INVALID_INPUT {
		t.Fatalf("unknown method: %v, want INVALID_INPUT", rej)
	}
	cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Power: 0.5, Method: ufjv1.FishingMethod_FISHING_METHOD_BOTTOM}}})
	snap := cl.recvUntil("snapshot with the cast", func(m *ufjv1.ServerMessage) bool {
		if r := m.GetCastRejected(); r != nil {
			t.Fatalf("bottom cast rejected: %v", r)
		}
		return m.GetSnapshot() != nil && fishingOf(m.GetSnapshot(), id) != nil
	}).GetSnapshot()
	if fs := fishingOf(snap, id); fs.GetMethod() != ufjv1.FishingMethod_FISHING_METHOD_BOTTOM {
		t.Fatalf("cast shows method %v, want BOTTOM", fs.GetMethod())
	}
}

// TestCastBaitReachesTheRoom: the bait id of a CastRequest goes through the
// handler unchanged: on the real data the lake refuses corn
// (REASON_BAIT_NOT_ALLOWED) and accepts its default bait by name.
func TestCastBaitReachesTheRoom(t *testing.T) {
	s := newTestServer(t, nil, nil)
	cl := s.dial()
	id := cl.join().GetPlayerId()
	cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Power: 0.5, BaitId: "corn"}}})
	rej := cl.recvUntil("CastRejected", func(m *ufjv1.ServerMessage) bool { return m.GetCastRejected() != nil }).GetCastRejected()
	if rej.GetReason() != ufjv1.CastRejected_REASON_BAIT_NOT_ALLOWED {
		t.Fatalf("corn on the real data: %v, want BAIT_NOT_ALLOWED", rej)
	}
	cl.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_CastRequest{CastRequest: &ufjv1.CastRequest{Power: 0.5, BaitId: "basic_bait"}}})
	cl.recvUntil("snapshot with the cast", func(m *ufjv1.ServerMessage) bool {
		if r := m.GetCastRejected(); r != nil {
			t.Fatalf("default bait cast rejected: %v", r)
		}
		return m.GetSnapshot() != nil && fishingOf(m.GetSnapshot(), id) != nil
	})
}
