package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ufj/server/internal/fishing"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"
)

// R12 of docs/design/phase-6-river-step0.md section 7: the server-wide seat
// book. Two real rooms of one Manager, each on its own goroutine with its
// own hand-stepped ticker. The second zone is a copy of the lake under
// another id (the flat-channel fixture is not needed to test the book).

const zoneB = "test_lake_b"

// seatsWatchdog fails the whole test binary, with every goroutine's stack,
// if a test is still running after d: a deadlock must not hang the run.
func seatsWatchdog(t *testing.T, d time.Duration) {
	t.Helper()
	name := t.Name()
	timer := time.AfterFunc(d, func() {
		buf := make([]byte, 4<<20)
		n := runtime.Stack(buf, true)
		fmt.Fprintf(os.Stderr, "%s: still running after %v (deadlock?)\n%s\n", name, d, buf[:n])
		os.Exit(2)
	})
	t.Cleanup(func() { timer.Stop() })
}

type zoneRig struct {
	t      *testing.T
	mgr    *Manager
	cancel context.CancelFunc
	sink   *lockedSink
	sent   atomic.Uint64

	mu      sync.Mutex
	tickers []chan time.Time
	ticker  map[string]chan time.Time
	seat    struct{ grace, away, hidden uint32 }
}

// lockedSink is a fakeSink the test may read while rooms run.
type lockedSink struct {
	mu sync.Mutex
	n  int
}

func (s *lockedSink) Submit(_ store.CatchRecord) bool {
	s.mu.Lock()
	s.n++
	s.mu.Unlock()
	return true
}

func (s *lockedSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n
}

func newZoneRig(t *testing.T) *zoneRig {
	t.Helper()
	seatsWatchdog(t, 3*time.Minute)
	g := &zoneRig{t: t, sink: &lockedSink{}, ticker: map[string]chan time.Time{}}
	data := loadData(t)
	b := *data.Zones[lakeID]
	b.ID = zoneB
	data.Zones[zoneB] = &b
	// Shorter seat durations keep the run short; their order is the data's
	// (presentLease < awayAfter < lostAfter, grace and hidden longest).
	data.Fishing.Session.ReconnectGraceS = 2 // 60 ticks instead of 600
	data.Fishing.Session.HiddenSeatS = 10    // 300 ticks instead of 9000

	cfg := DefaultConfig()
	cfg.Catches = g.sink
	cfg.NewTicker = func(time.Duration) (<-chan time.Time, func()) {
		ch := make(chan time.Time)
		g.mu.Lock()
		g.tickers = append(g.tickers, ch)
		g.mu.Unlock()
		return ch, func() {}
	}
	start := testStart(t, data)
	cfg.Now = func() time.Time { return tickTime(start, g.sent.Load()) }
	ctx, cancel := context.WithCancel(context.Background())
	g.cancel = cancel
	mgr, err := NewManager(ctx, data, cfg, quietLogger)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	g.mgr = mgr
	g.seat.grace, g.seat.away, g.seat.hidden = mgr.seat.ReconnectGrace, mgr.seat.AwayAfter, mgr.seat.HiddenSeat
	t.Cleanup(func() {
		cancel()
		mgr.Wait()
	})
	// Start the sessions one at a time so each ticker is known by zone.
	for i, zone := range []string{lakeID, zoneB} {
		if _, ok, err := mgr.sessionFor(zone); !ok || err != nil {
			t.Fatalf("sessionFor %s: %v %v", zone, ok, err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for {
			g.mu.Lock()
			n := len(g.tickers)
			g.mu.Unlock()
			if n == i+1 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("session %s did not start", zone)
			}
			time.Sleep(time.Millisecond)
		}
		g.ticker[zone] = g.tickers[i]
	}
	return g
}

// tick steps one zone's room by one tick and returns once the step is
// done; tryTick only hands the tick over (for other goroutines).
func (g *zoneRig) tick(zone string) {
	g.t.Helper()
	if err := g.tryTick(zone); err != nil {
		g.t.Fatal(err)
	}
	g.settle(zone)
}

// settle returns once the room has finished the tick it last took. The
// session drains the commands queued before a tick, then steps: a command
// queued after the tick was taken may still run before the step. The first
// barrier is then handled in that drain, the second, queued after it ran,
// only after the step.
func (g *zoneRig) settle(zone string) {
	g.t.Helper()
	g.run(zone, func(*room) {})
	g.run(zone, func(*room) {})
}

func (g *zoneRig) tryTick(zone string) error {
	g.sent.Add(1)
	select {
	case g.ticker[zone] <- time.Time{}:
		return nil
	case <-time.After(5 * time.Second):
		return fmt.Errorf("session %s did not take a tick within 5 s", zone)
	}
}

func (g *zoneRig) ticks(zone string, n int) {
	g.t.Helper()
	for i := 0; i < n; i++ {
		g.tick(zone)
	}
}

// run runs fn on the zone's room goroutine.
func (g *zoneRig) run(zone string, fn func(*room)) {
	g.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := g.mgr.session(zone).runOnRoom(ctx, fn); err != nil {
		g.t.Fatalf("runOnRoom %s: %v", zone, err)
	}
}

type account struct {
	id   uuid.UUID
	name string
}

func newAccount(name string) account { return account{id: testUser(), name: name} }

func (g *zoneRig) tryJoin(a account, zone string, noTakeover bool, peer *Peer) (*Member, ufjv1.JoinRejected_Reason, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return g.mgr.Join(ctx, signed(g.mgr, JoinRequest{
		ProtocolVersion: CurrentProtocolVersion, ZoneID: zone,
		UserID: a.id, DisplayName: a.name, NoTakeover: noTakeover,
	}), peer)
}

func (g *zoneRig) join(a account, zone string, noTakeover bool) (*Member, *Peer) {
	g.t.Helper()
	peer := NewPeer(4096)
	m, reason, err := g.tryJoin(a, zone, noTakeover, peer)
	if err != nil || m == nil {
		g.t.Fatalf("join %s to %s: reason=%v err=%v", a.name, zone, reason, err)
	}
	return m, peer
}

// where returns the zones whose room holds the account's player.
func (g *zoneRig) where(a account) []string {
	g.t.Helper()
	var zones []string
	for _, zone := range []string{lakeID, zoneB} {
		found := false
		g.run(zone, func(r *room) { found = r.findUser(a.id) != nil })
		if found {
			zones = append(zones, zone)
		}
	}
	return zones
}

// invariant: every account is in at most one room, and the seat book says
// exactly which room and with which token; no Join is in flight. Call it
// only when no Join is running and no tick is being sent.
func (g *zoneRig) invariant() {
	g.t.Helper()
	type at struct {
		zone  string
		token uint64
	}
	inRooms := map[uuid.UUID][]at{}
	for _, zone := range []string{lakeID, zoneB} {
		g.run(zone, func(r *room) {
			for _, p := range r.players {
				inRooms[p.userID] = append(inRooms[p.userID], at{zone, p.seatToken})
			}
		})
	}
	g.mgr.mu.Lock()
	seats := make(map[uuid.UUID]seatEntry, len(g.mgr.seats))
	for k, v := range g.mgr.seats {
		seats[k] = v
	}
	gates := len(g.mgr.gates)
	g.mgr.mu.Unlock()
	if gates != 0 {
		g.t.Errorf("invariant: %d account gates still held", gates)
	}
	for user, list := range inRooms {
		if len(list) != 1 {
			g.t.Errorf("invariant: account %v is in %d rooms: %v", user, len(list), list)
			continue
		}
		s, ok := seats[user]
		if !ok || s.zoneID != list[0].zone || s.token != list[0].token {
			g.t.Errorf("invariant: account %v is in %s with token %d, book says %+v (present %v)", user, list[0].zone, list[0].token, s, ok)
		}
	}
	for user, s := range seats {
		if len(inRooms[user]) == 0 {
			g.t.Errorf("invariant: book has %v in %+v but no room holds it", user, s)
		}
	}
}

// bookHas reports whether the seat book has an entry for the account.
func (g *zoneRig) bookHas(a account) bool {
	_, ok := g.mgr.seatOf(a.id)
	return ok
}

// waitClosed waits until a peer is closed and returns its reason.
func waitClosed(t *testing.T, p *Peer) CloseReason {
	t.Helper()
	select {
	case <-p.Done():
		return p.Reason()
	case <-time.After(5 * time.Second):
		t.Fatal("peer not closed within 5 s")
		return ReasonNone
	}
}

func leftOf(msgs []*ufjv1.ServerMessage, id uint32) int {
	n := 0
	for _, m := range msgs {
		if m.GetPlayerLeft() != nil && m.GetPlayerLeft().GetPlayerId() == id {
			n++
		}
	}
	return n
}

// 1. Joining another zone takes the seat over: the old room drops the
// player (4004 to the old connection, PlayerLeft to the others) and the new
// room seats it.
func TestSeatsTakeoverToAnotherZone(t *testing.T) {
	g := newZoneRig(t)
	u, watcher := newAccount("Uyen"), newAccount("Vu")
	mA, peerA := g.join(u, lakeID, false)
	_, wPeer := g.join(watcher, lakeID, false)
	g.tick(lakeID)
	drain(t, wPeer)
	_, peerB := g.join(u, zoneB, false)
	if w := next(t, peerB).GetWelcome(); w == nil || w.GetZoneId() != zoneB || w.GetResumed() {
		t.Fatalf("join to B: Welcome %v", w)
	}
	if r := waitClosed(t, peerA); r != ReasonReplaced {
		t.Fatalf("old connection closed with %v, want replaced (4004)", r)
	}
	g.run(lakeID, func(*room) {})
	if n := leftOf(drain(t, wPeer), mA.PlayerID()); n != 1 {
		t.Fatalf("the other player got %d PlayerLeft, want 1", n)
	}
	if z := g.where(u); len(z) != 1 || z[0] != zoneB {
		t.Fatalf("account is in %v, want [%s]", z, zoneB)
	}
	g.invariant()
}

// 2. no_takeover while the seat is actively played elsewhere: refused, and
// nothing changes.
func TestSeatsNoTakeoverWhilePlayed(t *testing.T) {
	g := newZoneRig(t)
	u := newAccount("Uyen")
	mA, peerA := g.join(u, lakeID, false)
	_ = mA.Move(context.Background(), MoveInput{Seq: 1})
	g.tick(lakeID)
	peer := NewPeer(64)
	m, reason, err := g.tryJoin(u, zoneB, true, peer)
	if m != nil || err != nil || reason != ufjv1.JoinRejected_REASON_ALREADY_PLAYING {
		t.Fatalf("no_takeover join: member=%v reason=%v err=%v, want ALREADY_PLAYING", m, reason, err)
	}
	if peerA.Reason() != ReasonNone {
		t.Fatalf("the played seat's connection was closed: %v", peerA.Reason())
	}
	if z := g.where(u); len(z) != 1 || z[0] != lakeID {
		t.Fatalf("account is in %v, want [%s]", z, lakeID)
	}
	g.invariant()
	// Without no_takeover the same join takes it.
	g.join(u, zoneB, false)
	if r := waitClosed(t, peerA); r != ReasonReplaced {
		t.Fatalf("old connection closed with %v, want replaced", r)
	}
	g.invariant()
}

// 3. no_takeover while the seat is only held (connection lost): taken.
func TestSeatsNoTakeoverWhileHeldForReconnect(t *testing.T) {
	g := newZoneRig(t)
	u, watcher := newAccount("Uyen"), newAccount("Vu")
	mA, peerA := g.join(u, lakeID, false)
	_, wPeer := g.join(watcher, lakeID, false)
	peerA.Close(ReasonGone)
	mA.Leave(ReasonGone)
	g.tick(lakeID)
	if z := g.where(u); len(z) != 1 {
		t.Fatalf("lost seat not held: %v", z)
	}
	g.invariant()
	drain(t, wPeer)
	_, peerB := g.join(u, zoneB, true)
	if w := next(t, peerB).GetWelcome(); w == nil || w.GetZoneId() != zoneB {
		t.Fatalf("Welcome %v", w)
	}
	g.run(lakeID, func(*room) {})
	if n := leftOf(drain(t, wPeer), mA.PlayerID()); n != 1 {
		t.Fatalf("PlayerLeft %d, want 1", n)
	}
	if z := g.where(u); len(z) != 1 || z[0] != zoneB {
		t.Fatalf("account is in %v", z)
	}
	g.invariant()
}

// 4. A hidden tab (connection open, no PlayerMove for awayAfter): its seat
// is not actively played, so an automatic reconnect elsewhere takes it.
func TestSeatsNoTakeoverFromHiddenTab(t *testing.T) {
	g := newZoneRig(t)
	u := newAccount("Uyen")
	mA, peerA := g.join(u, lakeID, false)
	for i := 0; i < int(g.seat.away); i++ {
		_ = mA.Ping(context.Background(), 1) // alive, not playing
		g.tick(lakeID)
	}
	if peerA.Reason() != ReasonNone {
		t.Fatalf("hidden tab closed early: %v", peerA.Reason())
	}
	g.join(u, zoneB, true)
	if r := waitClosed(t, peerA); r != ReasonReplaced {
		t.Fatalf("hidden tab closed with %v, want replaced", r)
	}
	g.invariant()
}

// fightStub is an angler hooked to a fish: Abandon ends it as ABANDONED.
type fightStub struct{ stubAngler }

func (f *fightStub) Abandon() fishing.Event {
	f.view = fishing.View{}
	return fishing.Event{Kind: fishing.EventResult, Result: fishing.Result{Outcome: fishing.OutcomeAbandoned, SpeciesID: "common_carp"}}
}

// 5. Leaving for another zone in the middle of a fight: the fish ends
// ABANDONED for everyone in the old room and nothing is recorded.
func TestSeatsFightAbandonedWhenLeavingForAnotherZone(t *testing.T) {
	g := newZoneRig(t)
	g.run(lakeID, func(r *room) {
		inner := r.newAngler
		first := true
		r.newAngler = func(rng fishing.Rand) angler {
			if first {
				first = false
				s := &fightStub{}
				s.view = fishing.View{Phase: fishing.PhaseFighting}
				return s
			}
			return inner(rng)
		}
	})
	u, watcher := newAccount("Uyen"), newAccount("Vu")
	mA, peerA := g.join(u, lakeID, false)
	_, wPeer := g.join(watcher, lakeID, false)
	drain(t, wPeer)
	g.join(u, zoneB, false)
	if r := waitClosed(t, peerA); r != ReasonReplaced {
		t.Fatalf("closed with %v", r)
	}
	g.run(lakeID, func(*room) {})
	msgs := drain(t, wPeer)
	var results []*ufjv1.FishingResult
	leftAt, resultAt := -1, -1
	for i, m := range msgs {
		if r := m.GetFishingResult(); r != nil && r.GetPlayerId() == mA.PlayerID() {
			results = append(results, r)
			resultAt = i
		}
		if l := m.GetPlayerLeft(); l != nil && l.GetPlayerId() == mA.PlayerID() {
			leftAt = i
		}
	}
	if len(results) != 1 || results[0].GetOutcome() != ufjv1.FishingResult_OUTCOME_ABANDONED || results[0].GetWeightG() != 0 {
		t.Fatalf("results %v, want one ABANDONED without weight", results)
	}
	if leftAt < resultAt {
		t.Fatalf("PlayerLeft at %d before the result at %d", leftAt, resultAt)
	}
	if n := g.sink.count(); n != 0 {
		t.Fatalf("%d catch records written for an abandoned fish", n)
	}
	g.invariant()
}

// 6. The old connection's Leave and inputs arrive after the eviction, even
// after the account came back to the first zone: they change nothing.
func TestSeatsLateLeaveOfEvictedConnection(t *testing.T) {
	g := newZoneRig(t)
	u := newAccount("Uyen")
	mA, _ := g.join(u, lakeID, false)
	g.join(u, zoneB, false)
	_ = mA.Move(context.Background(), MoveInput{Seq: 9, DirX: 1})
	mA.Leave(ReasonReplaced)
	g.tick(lakeID)
	g.invariant()
	mA2, peerA2 := g.join(u, lakeID, false)
	if mA2.PlayerID() == mA.PlayerID() {
		t.Fatal("a new seat reused the evicted player's id")
	}
	mA.Leave(ReasonGone)
	mA.Leave(ReasonLeft)
	g.tick(lakeID)
	if peerA2.Reason() != ReasonNone {
		t.Fatalf("a late Leave closed the new seat: %v", peerA2.Reason())
	}
	if z := g.where(u); len(z) != 1 || z[0] != lakeID {
		t.Fatalf("account is in %v", z)
	}
	g.invariant()
}

// 7. Two Joins of one account to the two zones at once, 200 times: the
// account ends in at most one room and the book agrees.
func TestSeatsParallelJoins(t *testing.T) {
	g := newZoneRig(t)
	for i := 0; i < 200; i++ {
		u := newAccount(fmt.Sprintf("Par%d", i))
		type res struct {
			m      *Member
			peer   *Peer
			reason ufjv1.JoinRejected_Reason
			err    error
		}
		out := make([]res, 2)
		var wg sync.WaitGroup
		for k, zone := range []string{lakeID, zoneB} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				peer := NewPeer(4096)
				// Every fourth round the second join is an automatic reconnect.
				m, reason, err := g.tryJoin(u, zone, k == 1 && i%4 == 0, peer)
				out[k] = res{m, peer, reason, err}
			}()
		}
		wg.Wait()
		open := 0
		for k, r := range out {
			if r.err != nil {
				t.Fatalf("round %d join %d: %v", i, k, r.err)
			}
			if r.m == nil {
				if r.reason != ufjv1.JoinRejected_REASON_ALREADY_PLAYING {
					t.Fatalf("round %d join %d rejected with %v", i, k, r.reason)
				}
				continue
			}
			if r.peer.Reason() == ReasonNone {
				open++
			} else if r.peer.Reason() != ReasonReplaced {
				t.Fatalf("round %d join %d closed with %v", i, k, r.peer.Reason())
			}
		}
		if open != 1 {
			t.Fatalf("round %d: %d live connections, want 1 (%+v)", i, open, out)
		}
		g.invariant()
		if z := g.where(u); len(z) != 1 {
			t.Fatalf("round %d: account in %v", i, z)
		}
		// Clear the account so the rooms never fill.
		for _, r := range out {
			if r.m != nil {
				r.m.Leave(ReasonLeft)
				g.run(r.m.session.zoneID, func(*room) {})
			}
		}
		if g.bookHas(u) {
			t.Fatalf("round %d: seat not freed after LeaveSession", i)
		}
	}
	g.invariant()
}

// 8. A Join to the other zone in the very tick the held seat's reconnect
// grace runs out: whichever comes first, the account ends in one room.
func TestSeatsJoinOnTheGraceExpiryTick(t *testing.T) {
	g := newZoneRig(t)
	for round := 0; round < 30; round++ {
		u := newAccount(fmt.Sprintf("Exp%d", round))
		target := zoneB
		if round%3 == 2 {
			target = lakeID // a resume in the same zone on the same tick
		}
		mA, peerA := g.join(u, lakeID, false)
		peerA.Close(ReasonGone)
		mA.Leave(ReasonGone)
		g.tick(lakeID)
		// Step to one tick before expiry: the seat goes in the tick where
		// tick - lostSince reaches the grace.
		var left int
		g.run(lakeID, func(r *room) {
			p := r.findUser(u.id)
			if p == nil || !p.lost {
				t.Errorf("round %d: seat not held", round)
				return
			}
			left = int(p.lostSince + uint64(r.seat.ReconnectGrace) - r.tick)
		})
		g.ticks(lakeID, left-1)
		g.run(lakeID, func(r *room) {
			if r.findUser(u.id) == nil {
				t.Errorf("round %d: seat expired a tick early", round)
			}
		})
		var wg sync.WaitGroup
		var m *Member
		var reason ufjv1.JoinRejected_Reason
		var jerr, terr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			m, reason, jerr = g.tryJoin(u, target, true, NewPeer(4096))
		}()
		go func() {
			defer wg.Done()
			terr = g.tryTick(lakeID)
		}()
		wg.Wait()
		g.settle(lakeID)
		if jerr != nil || terr != nil || m == nil {
			t.Fatalf("round %d: join %v %v %v, tick %v", round, m, reason, jerr, terr)
		}
		g.invariant()
		if z := g.where(u); len(z) != 1 || z[0] != target {
			t.Fatalf("round %d: account in %v, want [%s]", round, z, target)
		}
		m.Leave(ReasonLeft)
		g.run(target, func(*room) {})
		g.invariant()
	}
}

// 9. The new zone is full: the join is refused and the old seat is gone all
// the same (the accepted cost of design section 4).
func TestSeatsNewZoneFullLosesTheOldSeat(t *testing.T) {
	g := newZoneRig(t)
	maxB := g.mgr.zones[zoneB].MaxPlayers
	for i := 0; i < maxB; i++ {
		g.join(newAccount(fmt.Sprintf("Full%d", i)), zoneB, false)
	}
	u := newAccount("Uyen")
	_, peerA := g.join(u, lakeID, false)
	m, reason, err := g.tryJoin(u, zoneB, false, NewPeer(64))
	if m != nil || err != nil || reason != ufjv1.JoinRejected_REASON_SESSION_FULL {
		t.Fatalf("join to a full zone: %v %v %v", m, reason, err)
	}
	if r := waitClosed(t, peerA); r != ReasonReplaced {
		t.Fatalf("old seat closed with %v, want replaced", r)
	}
	if z := g.where(u); len(z) != 0 || g.bookHas(u) {
		t.Fatalf("account still in %v (book %v)", z, g.bookHas(u))
	}
	g.invariant()
	// The account can come back to the first zone as a new player.
	g.join(u, lakeID, false)
	g.invariant()
}

// 10. Every way out of a room frees the seat; a held seat keeps it.
func TestSeatsEveryRemovalFreesTheSeat(t *testing.T) {
	g := newZoneRig(t)
	for _, reason := range []CloseReason{ReasonLeft, ReasonLoggedOut, ReasonRateLimited, ReasonMalformed} {
		u := newAccount("Gone")
		m, peer := g.join(u, lakeID, false)
		peer.Close(reason)
		m.Leave(reason)
		g.run(lakeID, func(*room) {})
		if g.bookHas(u) || len(g.where(u)) != 0 {
			t.Fatalf("%v: seat not freed", reason)
		}
		g.invariant()
	}
	// Held: lost connection and slow consumer keep the seat, then the grace
	// runs out.
	lost, slow := newAccount("Lost"), newAccount("Slow")
	mL, peerL := g.join(lost, lakeID, false)
	peerL.Close(ReasonGone)
	mL.Leave(ReasonGone)
	slowPeer := NewPeer(1)
	mS, reason, err := g.tryJoin(slow, lakeID, false, slowPeer)
	if mS == nil || err != nil {
		t.Fatalf("slow join: %v %v", reason, err)
	}
	g.tick(lakeID) // the snapshot overflows the slow peer
	if r := slowPeer.Reason(); r != ReasonSlow {
		t.Fatalf("slow peer: %v", r)
	}
	if !g.bookHas(lost) || !g.bookHas(slow) {
		t.Fatal("a held seat was freed")
	}
	g.invariant()
	g.ticks(lakeID, int(g.seat.grace)+1)
	if g.bookHas(lost) || g.bookHas(slow) {
		t.Fatal("expired seats not freed")
	}
	g.invariant()
	// Hidden too long: connected, pinging, never moving.
	hidden := newAccount("Hidden")
	mH, peerH := g.join(hidden, lakeID, false)
	for i := 0; i <= int(g.seat.hidden) && peerH.Reason() == ReasonNone; i++ {
		_ = mH.Ping(context.Background(), 1)
		g.tick(lakeID)
		drain(t, peerH)
	}
	if peerH.Reason() != ReasonSeatReleased || g.bookHas(hidden) {
		t.Fatalf("hidden seat: peer %v, book %v", peerH.Reason(), g.bookHas(hidden))
	}
	g.invariant()
	// A join the room cannot even send a Welcome to leaves no reservation.
	dead := newAccount("Dead")
	deadPeer := NewPeer(1)
	deadPeer.Close(ReasonGone)
	if m, _, err := g.tryJoin(dead, zoneB, false, deadPeer); m != nil || err != nil {
		t.Fatalf("join on a closed peer: %v %v", m, err)
	}
	if g.bookHas(dead) {
		t.Fatal("failed join left its reservation")
	}
	// Evicted to the other zone: the old room's release matches the old
	// token only.
	ev := newAccount("Evicted")
	g.join(ev, lakeID, false)
	g.join(ev, zoneB, false)
	if s, _ := g.mgr.seatOf(ev.id); s.zoneID != zoneB {
		t.Fatalf("book %+v after eviction", s)
	}
	g.invariant()
}

// 11. Shutdown in the middle of an eviction: the Join waiting on the old
// room and a Join waiting on the account gate both return, and every
// session goroutine ends.
func TestSeatsShutdownDuringEviction(t *testing.T) {
	g := newZoneRig(t)
	u := newAccount("Uyen")
	g.join(u, lakeID, false)
	block, blocked := make(chan struct{}), make(chan struct{})
	go func() {
		_ = g.mgr.session(lakeID).runOnRoom(context.Background(), func(*room) {
			close(blocked)
			<-block
		})
	}()
	<-blocked
	errs := make(chan error, 2)
	go func() {
		_, _, err := g.tryJoin(u, zoneB, false, NewPeer(64)) // waits on the evict
		errs <- err
	}()
	// Let the first Join take the gate and queue its evict.
	deadline := time.Now().Add(5 * time.Second)
	for {
		var queued int
		s := g.mgr.session(lakeID)
		queued = len(s.cmds)
		if queued > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("evict never queued")
		}
		time.Sleep(time.Millisecond)
	}
	go func() {
		_, _, err := g.tryJoin(u, lakeID, false, NewPeer(64)) // waits on the gate
		errs <- err
	}()
	time.Sleep(20 * time.Millisecond)
	g.cancel()
	close(block)
	for i := 0; i < 2; i++ {
		select {
		case err := <-errs:
			// The evict may run before the session sees the cancel; then
			// its Join fails on the stopped zone or the stopped manager.
			if err != nil && !errors.Is(err, ErrClosed) {
				t.Fatalf("join during shutdown: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("a Join did not return after shutdown")
		}
	}
	done := make(chan struct{})
	go func() { g.mgr.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("sessions did not stop")
	}
	// A Join after shutdown is refused at the gate.
	if _, _, err := g.tryJoin(newAccount("Late"), lakeID, false, NewPeer(8)); !errors.Is(err, ErrClosed) {
		t.Fatalf("join after shutdown: %v", err)
	}
}

// A Join waiting on another Join of the same account gives up with its
// own context, and the gate is not left held.
func TestSeatsGateHonoursCallerContext(t *testing.T) {
	g := newZoneRig(t)
	u := newAccount("Uyen")
	unlock, err := g.mgr.lockUser(context.Background(), u.id)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, _, err := g.mgr.Join(ctx, signed(g.mgr, JoinRequest{ProtocolVersion: CurrentProtocolVersion, ZoneID: lakeID, UserID: u.id, DisplayName: u.name}), NewPeer(8)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("join behind a held gate: %v", err)
	}
	unlock()
	g.join(u, lakeID, false)
	g.invariant()
}

// A no_takeover resume refused in the same zone must not drop the seat the playing
// connection holds (review 2026-12-11: without the token check in releaseSeat, or with
// reserveSeat overwriting, the book lost the entry and a join elsewhere left the account
// in two rooms).
func TestSeatsSameZoneRefusedResumeKeepsTheBook(t *testing.T) {
	g := newZoneRig(t)
	u := newAccount("Uyen")
	mA, peerA := g.join(u, lakeID, false)
	_ = mA.Move(context.Background(), MoveInput{Seq: 1})
	g.tick(lakeID)
	m, reason, err := g.tryJoin(u, lakeID, true, NewPeer(64))
	if m != nil || err != nil || reason != ufjv1.JoinRejected_REASON_ALREADY_PLAYING {
		t.Fatalf("got %v %v %v", m, reason, err)
	}
	g.invariant()
	g.join(u, zoneB, false)
	if peerA.Reason() == 0 {
		t.Logf("old peer still open")
	}
	if z := g.where(u); len(z) != 1 {
		t.Fatalf("account in %v", z)
	}
	g.invariant()
}

// A join refused for its protocol version, its game data hash or its zone
// is decided before the account's gate and before any eviction (design
// phase-7 section 5): the seat in the other zone stays, its connection
// stays open, and the refusal does not even wait for a held gate.
func TestSeatsRefusedJoinKeepsTheOtherZoneSeat(t *testing.T) {
	g := newZoneRig(t)
	u := newAccount("Uyen")
	_, peerA := g.join(u, lakeID, false)
	g.tick(lakeID)
	hash := g.mgr.DataHash()
	cases := []struct {
		name string
		req  JoinRequest
		want ufjv1.JoinRejected_Reason
	}{
		{"V2 client", JoinRequest{ProtocolVersion: CurrentProtocolVersion - 1, ZoneID: zoneB}, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION},
		{"no hash", JoinRequest{ProtocolVersion: CurrentProtocolVersion, ZoneID: zoneB}, ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"other data", JoinRequest{ProtocolVersion: CurrentProtocolVersion, ZoneID: zoneB, GameDataSHA256: strings.Repeat("f", 64)}, ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH},
		{"unknown zone", JoinRequest{ProtocolVersion: CurrentProtocolVersion, ZoneID: "sea_99", GameDataSHA256: hash}, ufjv1.JoinRejected_REASON_UNKNOWN_ZONE},
	}
	// The account's gate is held throughout: a check after it would block.
	unlock, err := g.mgr.lockUser(context.Background(), u.id)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		c.req.UserID, c.req.DisplayName = u.id, u.name
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		peer := NewPeer(8)
		m, reason, err := g.mgr.Join(ctx, c.req, peer)
		cancel()
		if m != nil || err != nil || reason != c.want {
			t.Fatalf("%s: member=%v reason=%v err=%v, want %v", c.name, m, reason, err, c.want)
		}
		if len(peer.Out()) != 0 || peer.Reason() != ReasonNone {
			t.Fatalf("%s: the refused join touched its peer", c.name)
		}
	}
	unlock()
	g.tick(lakeID)
	g.tick(zoneB)
	if peerA.Reason() != ReasonNone {
		t.Fatalf("the seat's connection was closed: %v", peerA.Reason())
	}
	if z := g.where(u); len(z) != 1 || z[0] != lakeID {
		t.Fatalf("account is in %v, want [%s]", z, lakeID)
	}
	g.invariant()
	// Every room the Manager made writes the data's hash into its catches.
	for _, zone := range []string{lakeID, zoneB} {
		g.run(zone, func(r *room) {
			if r.dataHash != hash {
				t.Errorf("room %s has hash %q, want %q", zone, r.dataHash, hash)
			}
		})
	}
}
