package session

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/progress"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/uuid"
)

// Tests of the fish journal of a seat (docs/design/phase-5-journal.md
// section 5 and section 11). The room is stepped by hand; loaders are fake:
// the test decides when and with what each flight completes.

type journalRig struct {
	t        *testing.T
	r        *room
	launched []*journalFlight
	cancels  map[*journalFlight]int
	clock    time.Time
	sink     *fakeSink
}

func newJournalRig(t *testing.T) *journalRig {
	t.Helper()
	g := &journalRig{t: t, r: newTestRoom(t), cancels: map[*journalFlight]int{}, clock: testClock, sink: &fakeSink{}}
	rules, err := progress.NewRules(loadData(t))
	if err != nil {
		t.Fatal(err)
	}
	g.r.rules = rules
	g.r.catches = g.sink
	g.r.now = func() time.Time { return g.clock }
	g.r.launch = func(f *journalFlight) {
		g.launched = append(g.launched, f)
		f.cancel = func() { g.cancels[f]++ }
	}
	return g
}

type seat struct {
	id     uint32
	userID uuid.UUID
	peer   *Peer
	stub   *stubAngler
}

func (g *journalRig) join(name string) *seat {
	g.t.Helper()
	return g.joinAs(joinReq(name))
}

func (g *journalRig) joinAs(req JoinRequest) *seat {
	g.t.Helper()
	peer := NewPeer(256)
	id, _, reason, ok := g.r.join(req, peer)
	if !ok {
		g.t.Fatalf("join rejected: %v", reason)
	}
	p := g.r.find(id)
	stub := &stubAngler{}
	p.angler = stub
	drain(g.t, peer)
	return &seat{id: id, userID: req.UserID, peer: peer, stub: stub}
}

// land makes the seat's angler land a fish in the next tick and returns
// every message each listed peer got in that tick.
func (g *journalRig) land(s *seat, species string, weightG uint32) uint64 {
	g.t.Helper()
	g.clock = g.clock.Add(time.Second)
	s.stub.event = fishing.Event{Kind: fishing.EventResult, Result: fishing.Result{Outcome: fishing.OutcomeLanded, SpeciesID: species, WeightG: weightG, FightTicks: 10, Method: gamedata.MethodFloat}}
	g.r.step()
	return g.r.tick
}

// complete finishes a flight as a loader would, from the account's history.
func (g *journalRig) complete(f *journalFlight, history []progress.Catch, err error) {
	g.t.Helper()
	if err != nil {
		g.r.applyJournal(journalResult{flight: f, err: err})
		return
	}
	j, rest := buildJournal(g.r.rules, history, f.cutoff)
	g.r.applyJournal(journalResult{flight: f, journal: j, rest: rest})
}

func newsIn(msgs []*ufjv1.ServerMessage) []*ufjv1.CatchNews {
	var out []*ufjv1.CatchNews
	for _, m := range msgs {
		if n := m.GetCatchNews(); n != nil {
			out = append(out, n)
		}
	}
	return out
}

func TestWeightClassOnTheResult(t *testing.T) {
	g := newJournalRig(t)
	a := g.join("Ana")
	for _, c := range []struct {
		g    uint32
		want string
	}{{300, "normal"}, {738, "good"}, {858, "trophy"}} {
		g.land(a, "tilapia", c.g)
		var res *ufjv1.FishingResult
		for _, m := range drain(t, a.peer) {
			if r := m.GetFishingResult(); r != nil {
				res = r
			}
		}
		if res == nil || res.GetWeightClass() != c.want {
			t.Errorf("%d g: result %v, want class %q", c.g, res, c.want)
		}
	}
	// Any other outcome carries no class.
	a.stub.event = fishing.Event{Kind: fishing.EventResult, Result: fishing.Result{Outcome: fishing.OutcomeLineBreak, SpeciesID: "tilapia", Method: gamedata.MethodFloat}}
	g.r.step()
	for _, m := range drain(t, a.peer) {
		if r := m.GetFishingResult(); r != nil && r.GetWeightClass() != "" {
			t.Errorf("line break has class %q", r.GetWeightClass())
		}
	}
}

func TestNoJournalWithoutSource(t *testing.T) {
	g := newJournalRig(t)
	g.r.launch = nil // Config.Journal nil
	a := g.join("Ana")
	g.land(a, "tilapia", 858)
	msgs := drain(t, a.peer)
	if n := newsIn(msgs); len(n) != 0 {
		t.Fatalf("news without a journal: %v", n)
	}
	if len(g.launched) != 0 {
		t.Fatal("a loader started without a source")
	}
	if g.r.find(a.id).jstate != journalNone || len(g.r.find(a.id).backlog) != 0 {
		t.Fatal("seat keeps journal state without a journal")
	}
}

func TestCatchNewsGoesToTheOwnerOnlyAfterItsResult(t *testing.T) {
	g := newJournalRig(t)
	a, b := g.join("Ana"), g.join("Bo")
	if len(g.launched) != 2 {
		t.Fatalf("flights %d, want one per seat", len(g.launched))
	}
	g.complete(g.launched[0], nil, nil)
	g.complete(g.launched[1], nil, nil)

	tick := g.land(a, "tilapia", 500)
	msgs := drain(t, a.peer)
	var order []string
	for _, m := range msgs {
		switch {
		case m.GetFishingResult() != nil:
			order = append(order, "result")
		case m.GetCatchNews() != nil:
			order = append(order, "news")
		case m.GetSnapshot() != nil:
			order = append(order, "snapshot")
		}
	}
	if !reflect.DeepEqual(order, []string{"result", "news", "snapshot"}) {
		t.Fatalf("order %v", order)
	}
	news := newsIn(msgs)[0]
	if news.GetSpeciesId() != "tilapia" || news.GetWeightG() != 500 || news.GetPersonalBest() || news.GetCatchTick() != tick ||
		!reflect.DeepEqual(news.GetNewStamps(), []string{"first_tilapia"}) {
		t.Fatalf("news %v", news)
	}
	if n := newsIn(drain(t, b.peer)); len(n) != 0 {
		t.Fatalf("another player got CatchNews: %v", n)
	}

	// Nothing new: no news at all.
	g.land(a, "tilapia", 400)
	if n := newsIn(drain(t, a.peer)); len(n) != 0 {
		t.Fatalf("news for nothing new: %v", n)
	}
	// A heavier one: a personal best.
	g.land(a, "tilapia", 600)
	n := newsIn(drain(t, a.peer))
	if len(n) != 1 || !n[0].GetPersonalBest() || n[0].GetPreviousBestG() != 500 || len(n[0].GetNewStamps()) != 0 {
		t.Fatalf("personal best news %v", n)
	}
	// Bo's own fish, while Ana watches: Ana gets nothing of it.
	g.land(b, "common_carp", 4800)
	if n := newsIn(drain(t, a.peer)); len(n) != 0 {
		t.Fatalf("Ana got Bo's news: %v", n)
	}
	if n := newsIn(drain(t, b.peer)); len(n) != 1 || !reflect.DeepEqual(n[0].GetNewStamps(), []string{"first_common_carp", "trophy_common_carp"}) {
		t.Fatalf("Bo's news %v", n)
	}
}

func TestLateNewsAfterTheJournalLoads(t *testing.T) {
	g := newJournalRig(t)
	a := g.join("Ana")
	f := g.launched[0]
	// History from before the seat: a 600 g tilapia.
	before := progress.Catch{CatchID: uuid.UUID{15: 1}, SpeciesID: "tilapia", WeightG: 600, CaughtAt: testClock.Add(-time.Hour)}

	tick1 := g.land(a, "tilapia", 700)
	tick2 := g.land(a, "grass_carp", 3500)
	if n := newsIn(drain(t, a.peer)); len(n) != 0 {
		t.Fatalf("news before the journal loaded: %v", n)
	}
	p := g.r.find(a.id)
	if len(p.backlog) != 2 {
		t.Fatalf("backlog %d", len(p.backlog))
	}
	// The loader saw the first fish already (pending in the writer): it is
	// in the history and in the backlog, and must still make its news.
	dup := progress.Catch{CatchID: g.sink.recs[0].CatchID, SpeciesID: "tilapia", WeightG: 700, CaughtAt: g.sink.recs[0].CaughtAt}
	g.complete(f, []progress.Catch{before, dup}, nil)
	n := newsIn(drain(t, a.peer))
	if len(n) != 2 {
		t.Fatalf("late news %v", n)
	}
	if !n[0].GetPersonalBest() || n[0].GetPreviousBestG() != 600 || n[0].GetCatchTick() != tick1 || len(n[0].GetNewStamps()) != 0 {
		t.Fatalf("first late news %v", n[0])
	}
	if n[1].GetCatchTick() != tick2 || !reflect.DeepEqual(n[1].GetNewStamps(), []string{"first_grass_carp"}) || n[1].GetPersonalBest() {
		t.Fatalf("second late news %v", n[1])
	}
	if p.jstate != journalLoaded || len(p.backlog) != 0 {
		t.Fatalf("state %d backlog %d", p.jstate, len(p.backlog))
	}
	if v := p.journal.View(); v.Stats.TotalCatches != 3 {
		t.Fatalf("journal counts %d catches, want 3 (no duplicate)", v.Stats.TotalCatches)
	}
}

func TestResumeKeepsTheJournalAndResendsNews(t *testing.T) {
	g := newJournalRig(t)
	g.r.seat.LostAfter = 150
	a := g.join("Ana")
	g.complete(g.launched[0], nil, nil)
	g.land(a, "tilapia", 500) // news: first_tilapia
	drain(t, a.peer)
	g.r.find(a.id).present = false
	peer := NewPeer(256)
	if _, _, _, ok := g.r.join(JoinRequest{ProtocolVersion: CurrentProtocolVersion, ZoneID: lakeID, UserID: a.userID, DisplayName: "Ana"}, peer); !ok {
		t.Fatal("resume refused")
	}
	if len(g.launched) != 1 {
		t.Fatalf("resume loaded the journal again (%d flights)", len(g.launched))
	}
	msgs := drain(t, peer)
	n := newsIn(msgs)
	if len(n) != 1 || !reflect.DeepEqual(n[0].GetNewStamps(), []string{"first_tilapia"}) {
		t.Fatalf("news on resume %v", n)
	}
	if msgs[0].GetWelcome() == nil || msgs[1].GetFishingResult() == nil {
		t.Fatalf("resume order: welcome, result, news; got %v", msgs)
	}
}

func TestLastNewsKeepsEight(t *testing.T) {
	g := newJournalRig(t)
	a := g.join("Ana")
	g.complete(g.launched[0], nil, nil)
	for i := range 12 {
		g.land(a, "tilapia", uint32(400+i)) // each one a new best after the first
	}
	p := g.r.find(a.id)
	if len(p.lastNews) != MaxLastNews {
		t.Fatalf("lastNews %d", len(p.lastNews))
	}
}

func TestRejoinAfterReleaseLoadsAgain(t *testing.T) {
	g := newJournalRig(t)
	req := joinReq("Ana")
	a := g.joinAs(req)
	g.complete(g.launched[0], nil, nil)
	g.r.remove(a.id, ReasonLeft)
	g.joinAs(req)
	if len(g.launched) != 2 {
		t.Fatalf("flights %d, want a new load for the new seat", len(g.launched))
	}
}

func TestJournalResultIgnoresConnectionGeneration(t *testing.T) {
	g := newJournalRig(t)
	req := joinReq("Ana")
	a := g.joinAs(req)
	f := g.launched[0]
	// A new connection takes the seat while the load runs.
	if _, gen, _, ok := g.r.join(req, NewPeer(256)); !ok || gen < 2 {
		t.Fatalf("resume: ok %v gen %d", ok, gen)
	}
	g.complete(f, nil, nil)
	if p := g.r.find(a.id); p.jstate != journalLoaded {
		t.Fatalf("state %d, want loaded", p.jstate)
	}
	// A result of a flight nobody waits on is dropped.
	g.r.applyJournal(journalResult{flight: &journalFlight{userID: req.UserID}, err: errors.New("stale")})
	if p := g.r.find(a.id); p.jstate != journalLoaded {
		t.Fatalf("stale result changed the state to %d", p.jstate)
	}
}

func TestFailedJournalRetriesOnALaterFish(t *testing.T) {
	g := newJournalRig(t)
	a := g.join("Ana")
	g.complete(g.launched[0], nil, errors.New("db down"))
	p := g.r.find(a.id)
	if p.jstate != journalFailed {
		t.Fatalf("state %d", p.jstate)
	}
	g.land(a, "tilapia", 500)
	if len(g.launched) != 1 {
		t.Fatal("retried sooner than JournalRetryAfter")
	}
	if g.r.journalRetryTicks != 60*TickRateHz {
		t.Fatalf("retry after %d ticks, want 60 s", g.r.journalRetryTicks)
	}
	for g.r.tick-p.journalFailedTick < g.r.journalRetryTicks {
		g.r.step()
		drain(t, a.peer) // keep the peer's queue from filling
	}
	if len(g.launched) != 1 {
		t.Fatal("retried without a fish landing")
	}
	g.land(a, "tilapia", 600)
	if len(g.launched) != 2 || p.jstate != journalLoading {
		t.Fatalf("flights %d state %d, want a retry on the fish after %d ticks", len(g.launched), p.jstate, g.r.journalRetryTicks)
	}
	// Both fish are in the backlog and make their news once loaded.
	g.complete(g.launched[1], nil, nil)
	n := newsIn(drain(t, a.peer))
	if len(n) != 2 || !reflect.DeepEqual(n[0].GetNewStamps(), []string{"first_tilapia"}) || !n[1].GetPersonalBest() {
		t.Fatalf("news after retry %v", n)
	}
}

func TestBacklogDropsOldest(t *testing.T) {
	g := newJournalRig(t)
	g.r.journalBacklogLen = 3
	a := g.join("Ana")
	for i := range 5 {
		g.land(a, "tilapia", uint32(400+i))
	}
	p := g.r.find(a.id)
	if len(p.backlog) != 3 || p.backlog[0].c.WeightG != 402 || g.r.counters.journalBacklogDropped != 2 {
		t.Fatalf("backlog %+v dropped %d", p.backlog, g.r.counters.journalBacklogDropped)
	}
}

func TestJoinLeaveChurnSharesOneFlight(t *testing.T) {
	g := newJournalRig(t)
	req := joinReq("Ana")
	for range 10 {
		s := g.joinAs(req)
		g.r.remove(s.id, ReasonLeft)
	}
	if len(g.launched) != 1 {
		t.Fatalf("%d flights for one account", len(g.launched))
	}
	f := g.launched[0]
	if g.cancels[f] != 1 || !f.cancelled {
		t.Fatalf("flight cancelled %d times (cancelled=%v)", g.cancels[f], f.cancelled)
	}
	// A seat waits again on the cancelled flight; when it reports, a new
	// one starts for that seat.
	s := g.joinAs(req)
	if len(g.launched) != 1 {
		t.Fatal("a second flight while the first still runs")
	}
	g.complete(f, nil, context.Canceled)
	if len(g.launched) != 2 || g.r.find(s.id).jstate != journalLoading {
		t.Fatalf("flights %d, state %d", len(g.launched), g.r.find(s.id).jstate)
	}
	g.complete(g.launched[1], nil, nil)
	if g.r.find(s.id).jstate != journalLoaded {
		t.Fatal("not loaded")
	}
}

// ---- through a real Session goroutine

// blockingSource answers only when released, or fails with the context.
type blockingSource struct {
	calls   atomic.Int32
	running atomic.Int32
	maxRun  atomic.Int32
	release chan struct{}
	mu      sync.Mutex
	history []progress.Catch
}

func (b *blockingSource) Catches(ctx context.Context, _ uuid.UUID) ([]progress.Catch, error) {
	b.calls.Add(1)
	n := b.running.Add(1)
	defer b.running.Add(-1)
	for {
		old := b.maxRun.Load()
		if n <= old || b.maxRun.CompareAndSwap(old, n) {
			break
		}
	}
	select {
	case <-b.release:
		b.mu.Lock()
		defer b.mu.Unlock()
		return append([]progress.Catch(nil), b.history...), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestShutdownWhileALoaderRuns(t *testing.T) {
	src := &blockingSource{release: make(chan struct{})}
	cfg := DefaultConfig()
	ticks := make(chan time.Time)
	cfg.NewTicker = func(time.Duration) (<-chan time.Time, func()) { return ticks, func() {} }
	cfg.Journal = src
	ctx, cancel := context.WithCancel(context.Background())
	mgr, err := NewManager(ctx, loadData(t), cfg, quietLogger)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := mgr.Join(context.Background(), signed(mgr, joinReq("Ana")), mgr.NewPeer()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for src.calls.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("loader never called the source")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	done := make(chan struct{})
	go func() { mgr.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("session did not stop while its loader ran")
	}
}

func TestSessionLoadsOncePerAccountThroughChurn(t *testing.T) {
	src := &blockingSource{release: make(chan struct{})}
	h := newHarness(t, func(c *Config) { c.Journal = src })
	req := joinReq("Ana")
	for range 5 {
		peer := h.mgr.NewPeer()
		m, _, err := h.mgr.Join(context.Background(), signed(h.mgr, req), peer)
		if err != nil || m == nil {
			t.Fatalf("join: %v", err)
		}
		m.Leave(ReasonLeft)
		h.tick()
	}
	// Each seat's flight is cancelled when it leaves; a new seat waits on
	// the old flight until it has reported. Never two at once.
	if n := src.maxRun.Load(); n != 1 {
		t.Fatalf("%d loads of one account ran at the same time", n)
	}
}

// TestCancelledFlightResultIsNeverApplied: a flight cancelled when seat A
// left still completes successfully (its read was over before the cancel).
// It must not be applied to the account's new seat B: A's landed fish are
// in neither its result nor B's backlog, so B would get a false "first".
func TestCancelledFlightResultIsNeverApplied(t *testing.T) {
	g := newJournalRig(t)
	req := joinReq("Ana")
	a := g.joinAs(req)
	f := g.launched[0]
	g.land(a, "common_carp", 4800) // a trophy carp, in A's backlog
	drain(t, a.peer)
	g.r.remove(a.id, ReasonLeft)
	b := g.joinAs(req)
	if len(g.launched) != 1 {
		t.Fatal("a second flight while the cancelled one still runs")
	}
	g.complete(f, nil, nil) // the read happened before A's fish was stored
	if len(g.launched) != 2 || g.r.find(b.id).jstate != journalLoading {
		t.Fatalf("flights %d state %d: the cancelled result was applied", len(g.launched), g.r.find(b.id).jstate)
	}
	// The new flight sees A's fish (now stored).
	g.complete(g.launched[1], []progress.Catch{landedCatch(g.sink.recs[0])}, nil)
	g.land(b, "common_carp", 2000)
	if n := newsIn(drain(t, b.peer)); len(n) != 0 {
		t.Fatalf("B got news for a fish that is neither a best nor a first: %v", n)
	}
}
