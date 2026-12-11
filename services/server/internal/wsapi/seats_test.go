package wsapi

import (
	"testing"

	"github.com/ufj/server/internal/gamedata"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
)

// The server-wide seat (docs/design/phase-6-river-step0.md section 4) over
// real WebSockets. The second zone is a copy of the lake under another id.

const otherZoneID = "test_lake_b"

func twoZoneServer(t *testing.T) *testServer {
	t.Helper()
	return newTestServerWithData(t, func(d *gamedata.Data) {
		b := *d.Zones[lakeID]
		b.ID = otherZoneID
		d.Zones[otherZoneID] = &b
	}, nil, nil)
}

func joinZoneMsg(zone string, noTakeover bool) *ufjv1.ClientMessage {
	return &ufjv1.ClientMessage{Payload: &ufjv1.ClientMessage_JoinSession{JoinSession: &ufjv1.JoinSession{
		ProtocolVersion: uint32(ufjv1.ProtocolVersion_PROTOCOL_VERSION_V2),
		ZoneId:          zone,
		NoTakeover:      noTakeover,
	}}}
}

// Joining the other zone closes the first zone's connection with 4004 and
// tells the players there the account left.
func TestJoinOtherZoneClosesTheFirstWith4004(t *testing.T) {
	s := twoZoneServer(t)
	_, token := s.newAccount("Wanderer")
	first := s.dialToken(token)
	firstID := first.join().GetPlayerId()
	watcher := s.dialAs("Watcher")
	watcher.join()

	second := s.dialToken(token)
	second.send(joinZoneMsg(otherZoneID, false))
	w := second.recv().GetWelcome()
	if w == nil || w.GetZoneId() != otherZoneID || w.GetResumed() {
		t.Fatalf("join to the other zone: %v", w)
	}
	first.expectClose(CloseReplaced)
	watcher.recvUntil("PlayerLeft of the account", func(m *ufjv1.ServerMessage) bool {
		return m.GetPlayerLeft().GetPlayerId() == firstID
	})
	// The new seat is live.
	second.send(moveMsg(1, 0, 0, false, 0))
	second.recvUntil("snapshot with the input applied", func(m *ufjv1.ServerMessage) bool {
		st := snapshotState(m.GetSnapshot(), w.GetPlayerId())
		return st != nil && st.GetLastInputSeq() == 1
	})
}

// An automatic reconnect (no_takeover) to another zone while the seat is
// played in the first one is refused with ALREADY_PLAYING; the first
// connection keeps playing.
func TestNoTakeoverToOtherZoneWhilePlayed(t *testing.T) {
	s := twoZoneServer(t)
	_, token := s.newAccount("Stayer")
	first := s.dialToken(token)
	id := first.join().GetPlayerId()
	first.send(moveMsg(1, 0, 0, false, 0))

	second := s.dialToken(token)
	second.send(joinZoneMsg(otherZoneID, true))
	msg := second.recv()
	if msg.GetJoinRejected().GetReason() != ufjv1.JoinRejected_REASON_ALREADY_PLAYING {
		t.Fatalf("got %v, want JoinRejected(ALREADY_PLAYING)", msg)
	}
	second.expectClose(CloseJoinRejected)

	first.send(moveMsg(2, 0, 0, false, 0))
	first.recvUntil("snapshot with the second input applied", func(m *ufjv1.ServerMessage) bool {
		st := snapshotState(m.GetSnapshot(), id)
		return st != nil && st.GetLastInputSeq() == 2
	})
}
