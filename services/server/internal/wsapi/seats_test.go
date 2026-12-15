package wsapi

import (
	"testing"

	"github.com/ufj/server/internal/gamedata"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/session"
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

func (c *client) joinZoneMsg(zone string, noTakeover bool) *ufjv1.ClientMessage {
	return joinSessionMsg(session.CurrentProtocolVersion, c.hash, zone, noTakeover)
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
	second.send(second.joinZoneMsg(otherZoneID, false))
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
	second.send(second.joinZoneMsg(otherZoneID, true))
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

// A join refused for its protocol version or its game data hash never
// touches the account's seat in another zone (design phase-7 section 4):
// the first connection keeps playing, nothing is closed with 4004.
func TestRefusedJoinKeepsTheSeatInTheOtherZone(t *testing.T) {
	s := twoZoneServer(t)
	_, token := s.newAccount("Keeper")
	first := s.dialToken(token)
	id := first.join().GetPlayerId()
	seq := uint32(0)
	for _, c := range []struct {
		name string
		msg  func(c *client) *ufjv1.ClientMessage
		want ufjv1.JoinRejected_Reason
	}{
		{"old client", func(c *client) *ufjv1.ClientMessage { return joinSessionMsg(2, "", otherZoneID, false) }, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"other game data", func(c *client) *ufjv1.ClientMessage {
			other := "0" + c.hash[1:]
			if other == c.hash {
				other = "1" + c.hash[1:]
			}
			return joinSessionMsg(session.CurrentProtocolVersion, other, otherZoneID, false)
		}, ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"no game data hash", func(c *client) *ufjv1.ClientMessage {
			return joinSessionMsg(session.CurrentProtocolVersion, "", otherZoneID, false)
		}, ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
	} {
		second := s.dialToken(token)
		second.send(c.msg(second))
		if msg := second.recv(); msg.GetJoinRejected().GetReason() != c.want {
			t.Fatalf("%s: got %v, want JoinRejected(%v)", c.name, msg, c.want)
		}
		second.expectClose(CloseJoinRejected)

		seq++
		want := seq
		first.send(moveMsg(want, 0, 0, false, 0))
		first.recvUntil(c.name+": the first seat still plays", func(m *ufjv1.ServerMessage) bool {
			st := snapshotState(m.GetSnapshot(), id)
			return st != nil && st.GetLastInputSeq() == want
		})
	}
}
