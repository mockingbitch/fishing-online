package wsapi

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/coder/websocket"

	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
)

// handshakeStatus dials with header and returns the HTTP status (101 on
// success, the socket then closed).
func (s *testServer) handshakeStatus(header http.Header) int {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitFor)
	defer cancel()
	ws, resp, err := websocket.Dial(ctx, s.wsURL, &websocket.DialOptions{HTTPHeader: header})
	if ws != nil {
		_ = ws.CloseNow()
	}
	if resp == nil {
		s.t.Fatalf("dial: no HTTP response: %v", err)
	}
	return resp.StatusCode
}

func (s *testServer) openSlots() int {
	s.handler.mu.Lock()
	defer s.handler.mu.Unlock()
	return s.handler.open
}

// Logout closes every connection of the account with 4005: one that never
// joined and one that did (its seat goes at once, with PlayerLeft).
func TestLogoutClosesJoinedAndUnjoinedConnections(t *testing.T) {
	s := newTestServer(t, nil, nil)
	watcher := s.dial()
	watcher.join()
	_, token := s.newAccount("Leaver")
	unjoined := s.dialToken(token)
	joined := s.dialToken(token)
	id := joined.join().GetPlayerId()

	if err := s.accounts.Logout(context.Background(), token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		unjoined.expectClose(CloseLoggedOut)
	}()
	joined.expectClose(CloseLoggedOut)
	<-done
	left := watcher.recvUntil("PlayerLeft", func(m *ufjv1.ServerMessage) bool { return m.GetPlayerLeft() != nil })
	if left.GetPlayerLeft().GetPlayerId() != id {
		t.Fatalf("PlayerLeft = %v, want %d", left, id)
	}
	// The old cookie no longer opens a socket.
	if st := s.handshakeStatus(cookieHeader(token)); st != http.StatusUnauthorized {
		t.Fatalf("handshake with the logged-out cookie: %d, want 401", st)
	}
}

func TestMinEpochNeverDecreases(t *testing.T) {
	s := newTestServer(t, nil, nil)
	u, _ := s.newAccount("Epochs")
	s.handler.Revoke(u.ID, 5)
	s.handler.Revoke(u.ID, 3)
	s.handler.Revoke(u.ID, 4)
	if got := s.handler.MinEpoch(u.ID); got != 5 {
		t.Fatalf("minEpoch = %d after revokes 5, 3, 4; want 5", got)
	}
}

// A cookie whose epoch the database still has, but below the handler's
// minimum (a logout that raced the lookup), is refused at registration.
func TestRevokedEpochIsRefusedAtRegistration(t *testing.T) {
	s := newTestServer(t, nil, nil)
	u, token := s.newAccount("Racer")
	s.handler.Revoke(u.ID, 1)
	if st := s.handshakeStatus(cookieHeader(token)); st != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", st)
	}
	if n, open := s.handler.registered(), s.openSlots(); n != 0 || open != 0 {
		t.Fatalf("registry %d, slots %d after a refused handshake; want 0 and 0", n, open)
	}
}

func TestHandshakeAccountErrors(t *testing.T) {
	s := newTestServer(t, nil, nil)
	_, token := s.newAccount("Someone")
	// A database that does not answer: 503, and the slot comes back.
	s.mem.SetErr(errors.New("connection refused"))
	if st := s.handshakeStatus(cookieHeader(token)); st != http.StatusServiceUnavailable {
		t.Fatalf("database down: status %d, want 503", st)
	}
	s.mem.SetErr(nil)
	if open := s.openSlots(); open != 0 {
		t.Fatalf("%d slots held after a database error", open)
	}
	// The epoch moved (a logout elsewhere): 401.
	u, old := s.newAccount("Moved")
	if _, ok, err := s.mem.BumpEpoch(context.Background(), u.ID, u.Epoch); !ok || err != nil {
		t.Fatal("test bug: bump failed")
	}
	if st := s.handshakeStatus(cookieHeader(old)); st != http.StatusUnauthorized {
		t.Fatalf("stale epoch: status %d, want 401", st)
	}
	// A forged signature never reaches the database.
	calls := s.mem.Calls["UserByID"]
	if st := s.handshakeStatus(cookieHeader(token[:len(token)-2] + "AA")); st != http.StatusUnauthorized {
		t.Fatalf("forged cookie: status %d, want 401", st)
	}
	if s.mem.Calls["UserByID"] != calls {
		t.Fatal("a forged cookie cost a database lookup")
	}
}

// The join uses the account of the cookie: its display name, and one seat
// per account.
func TestJoinUsesTheAccount(t *testing.T) {
	s := newTestServer(t, nil, nil)
	_, token := s.newAccount("Cá Chép")
	cl := s.dialToken(token)
	w := cl.join()
	for _, p := range w.GetPlayers() {
		if p.GetPlayerId() == w.GetPlayerId() && p.GetDisplayName() != "Cá Chép" {
			t.Fatalf("display name %q, want the account's", p.GetDisplayName())
		}
	}
	// A reconnect with no_takeover while this tab is playing is refused.
	cl.send(moveMsg(1, 0, 0, false, 0))
	other := s.dialToken(token)
	other.send(&ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_JoinSession{JoinSession: &ufjv1.JoinSession{
		ProtocolVersion: uint32(ufjv1.ProtocolVersion_PROTOCOL_VERSION_V2), ZoneId: lakeID, NoTakeover: true,
	}}})
	if rej := other.recv().GetJoinRejected(); rej.GetReason() != ufjv1.JoinRejected_REASON_ALREADY_PLAYING {
		t.Fatalf("got %v, want ALREADY_PLAYING", rej)
	}
	other.expectClose(CloseJoinRejected)
}
