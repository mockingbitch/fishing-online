package session

import (
	"math"
	"testing"
	"time"

	"github.com/ufj/server/internal/fish"
	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
)

// Bottom fishing in a room (docs/design/phase-6-bottom-fishing.md section 4
// and the required tests of section 7). Float fishing as it was is pinned
// by TestFloatGoldenRoom.

const (
	mFloat  = ufjv1.FishingMethod_FISHING_METHOD_FLOAT
	mBottom = ufjv1.FishingMethod_FISHING_METHOD_BOTTOM
)

// newRigMethods is newRig in a lake that offers exactly the given methods.
func newRigMethods(t *testing.T, firstSeed uint32, players int, methods []gamedata.Method) *rig {
	t.Helper()
	data := loadData(t)
	zone := *data.Zones[lakeID]
	zone.Methods = methods
	data.Zones[lakeID] = &zone
	cfg := DefaultConfig()
	cfg.NewRand = countingStreams(firstSeed)
	fishCfg, err := fishing.NewConfig(data, lakeID, cfg.TickRateHz)
	if err != nil {
		t.Fatalf("fishing.NewConfig: %v", err)
	}
	g := &rig{t: t, r: roomForTest(t, data, &zone, fishCfg, mustPond(data), cfg)}
	for i := 0; i < players; i++ {
		g.join()
	}
	return g
}

// castWith sends a CastRequest with the given method for player i.
func (g *rig) castWith(i int, power float64, method ufjv1.FishingMethod) {
	g.fish(i, FishCommand{Kind: FishCast, Yaw: 0, Power: power, Method: method})
}

// rejections returns the CastRejected reasons player i got since mark.
func (g *rig) rejections(i, mark int) []ufjv1.CastRejected_Reason {
	var out []ufjv1.CastRejected_Reason
	for _, m := range g.got[i][mark:] {
		if r := m.msg.GetCastRejected(); r != nil {
			out = append(out, r.GetReason())
		}
	}
	return out
}

// reactiveTipStrike is the bottom counterpart of reactiveStrike: the tip is
// pulled down at least 4 cm (every take, pull or run; taps and knocks stay
// within 2 cm).
func reactiveTipStrike(fs *ufjv1.FishingState) bool { return fs.GetTipDy() <= -0.04 }

func TestCastRejectionOrderWithMethod(t *testing.T) {
	both := []gamedata.Method{gamedata.MethodFloat, gamedata.MethodBottom}
	floatOnly := []gamedata.Method{gamedata.MethodFloat}
	cases := []struct {
		name    string
		methods []gamedata.Method
		prep    func(g *rig)
		power   float64
		method  ufjv1.FishingMethod
		want    ufjv1.CastRejected_Reason // UNSPECIFIED: accepted
		wantWir ufjv1.FishingMethod       // method in the snapshot when accepted
	}{
		{"unspecified is float", both, nil, 0.5, ufjv1.FishingMethod_FISHING_METHOD_UNSPECIFIED, 0, mFloat},
		{"float", both, nil, 0.5, mFloat, 0, mFloat},
		{"bottom where offered", both, nil, 0.5, mBottom, 0, mBottom},
		{"unknown enum value", both, nil, 0.5, 3, ufjv1.CastRejected_REASON_INVALID_INPUT, 0},
		{"negative enum value", both, nil, 0.5, -1, ufjv1.CastRejected_REASON_INVALID_INPUT, 0},
		{"bottom in a float-only zone", floatOnly, nil, 0.5, mBottom, ufjv1.CastRejected_REASON_METHOD_NOT_ALLOWED, 0},
		{"unspecified in a float-only zone", floatOnly, nil, 0.5, ufjv1.FishingMethod_FISHING_METHOD_UNSPECIFIED, 0, mFloat},
		{"NaN with bottom in a float-only zone", floatOnly, nil, math.NaN(), mBottom, ufjv1.CastRejected_REASON_INVALID_INPUT, 0},
		{"bottom while already fishing", both, func(g *rig) { g.castWith(0, 0.5, mFloat); g.tick() }, 0.5, mBottom, ufjv1.CastRejected_REASON_ALREADY_FISHING, 0},
		{"bottom in a float-only zone while already fishing", floatOnly, func(g *rig) { g.castWith(0, 0.5, mFloat); g.tick() }, 0.5, mBottom, ufjv1.CastRejected_REASON_ALREADY_FISHING, 0},
		{"unknown enum while already fishing", both, func(g *rig) { g.castWith(0, 0.5, mFloat); g.tick() }, 0.5, 7, ufjv1.CastRejected_REASON_ALREADY_FISHING, 0},
		{"unknown enum while moving", both, func(g *rig) { g.move(0, 1, 0) }, 0.5, 7, ufjv1.CastRejected_REASON_MOVING, 0},
		{"bottom in a float-only zone too soon", floatOnly, func(g *rig) {
			g.castWith(0, 0.5, mFloat)
			g.tick()
			g.fish(0, FishCommand{Kind: FishRetrieve})
			g.tick()
		}, 0.5, mBottom, ufjv1.CastRejected_REASON_TOO_SOON, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := newRigMethods(t, 1, 1, c.methods)
			if c.prep != nil {
				c.prep(g)
			}
			mark := len(g.got[0])
			g.castWith(0, c.power, c.method)
			g.tick()
			got := g.rejections(0, mark)
			if c.want == ufjv1.CastRejected_REASON_UNSPECIFIED {
				if len(got) != 0 {
					t.Fatalf("rejected: %v", got)
				}
				if fs := g.state(0, 0); fs == nil || fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_CASTING || fs.GetMethod() != c.wantWir {
					t.Fatalf("accepted cast shows %v, want CASTING with %v", fs, c.wantWir)
				}
				return
			}
			if len(got) != 1 || got[0] != c.want {
				t.Fatalf("rejections %v, want [%v]", got, c.want)
			}
		})
	}
}

// fishIntent: the last CastRequest of a tick wins, its method included.
func TestLastCastRequestOfTheTickSetsTheMethod(t *testing.T) {
	for _, c := range []struct {
		name  string
		order []ufjv1.FishingMethod
		want  ufjv1.FishingMethod
	}{
		{"bottom then float", []ufjv1.FishingMethod{mBottom, mFloat}, mFloat},
		{"float then bottom", []ufjv1.FishingMethod{mFloat, mBottom}, mBottom},
		{"bottom then unspecified", []ufjv1.FishingMethod{mBottom, ufjv1.FishingMethod_FISHING_METHOD_UNSPECIFIED}, mFloat},
		{"unknown then bottom", []ufjv1.FishingMethod{9, mBottom}, mBottom},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := newRig(t, 1, 1)
			mark := len(g.got[0])
			for _, m := range c.order {
				g.castWith(0, 0.5, m)
			}
			g.tick()
			if rej := g.rejections(0, mark); len(rej) != 0 {
				t.Fatalf("rejected: %v", rej)
			}
			if fs := g.state(0, 0); fs.GetMethod() != c.want {
				t.Fatalf("method %v, want %v", fs.GetMethod(), c.want)
			}
			if g.r.counters.fishMerged != uint64(len(c.order)-1) {
				t.Fatalf("fishMerged %d", g.r.counters.fishMerged)
			}
		})
	}
	// An unknown method last in the tick rejects the cast, even after a
	// valid one: the last request is the player's current choice.
	g := newRig(t, 1, 1)
	mark := len(g.got[0])
	g.castWith(0, 0.5, mBottom)
	g.castWith(0, 0.5, 9)
	g.tick()
	if rej := g.rejections(0, mark); len(rej) != 1 || rej[0] != ufjv1.CastRejected_REASON_INVALID_INPUT {
		t.Fatalf("rejections %v, want [INVALID_INPUT]", rej)
	}
}

// A bottom cast on the wire: method in every phase, tip_dy only while
// biting and equal to the angler's pose of that tick, no float pose ever.
// Everyone in the room gets the same entry.
func TestBottomStateOnTheWire(t *testing.T) {
	for seed := uint32(1); seed <= 3; seed++ {
		g := newRig(t, seed, 2)
		g.castWith(0, 0.5, mBottom)
		phases := map[ufjv1.FishingPhase]int{}
		moved := 0
		hooked := false
		for i := 0; i < waitLimit && !hooked; i++ {
			g.tick()
			fs := g.state(0, 0)
			if fs == nil {
				t.Fatalf("seed %d: the cast ended before a hook", seed)
			}
			phases[fs.GetPhase()]++
			if fs.GetMethod() != mBottom {
				t.Fatalf("seed %d: %v entry with method %v", seed, fs.GetPhase(), fs.GetMethod())
			}
			if fs.GetFloatDy() != 0 || fs.GetFloatDx() != 0 || fs.GetFloatTilt() != 0 {
				t.Fatalf("seed %d: float pose on a bottom cast: %v", seed, fs)
			}
			view := g.r.players[0].angler.View()
			if fs.GetTipDy() != float32(view.TipDy) {
				t.Fatalf("seed %d: tip_dy %v, angler's pose of this tick %v", seed, fs.GetTipDy(), view.TipDy)
			}
			if fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_BITING && fs.GetTipDy() != 0 {
				t.Fatalf("seed %d: tip_dy %v in %v", seed, fs.GetTipDy(), fs.GetPhase())
			}
			if fs.GetTipDy() != 0 {
				moved++
			}
			if other := g.state(1, 0); other == nil || other.GetTipDy() != fs.GetTipDy() || other.GetMethod() != fs.GetMethod() {
				t.Fatalf("seed %d: the neighbour sees %v, the angler %v", seed, other, fs)
			}
			if fs.GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_BITING && reactiveTipStrike(fs) {
				g.fish(0, FishCommand{Kind: FishStrike})
				g.tick()
				hooked = true
			}
		}
		if !hooked || moved == 0 || phases[ufjv1.FishingPhase_FISHING_PHASE_CASTING] == 0 || phases[ufjv1.FishingPhase_FISHING_PHASE_WAITING] == 0 {
			t.Fatalf("seed %d: hooked %v, moving ticks %d, phases %v", seed, hooked, moved, phases)
		}
		for i := 0; i < 60; i++ {
			fs := g.state(0, 0)
			if fs == nil {
				break
			}
			if fs.GetPhase() != ufjv1.FishingPhase_FISHING_PHASE_FIGHTING || fs.GetMethod() != mBottom || fs.GetTipDy() != 0 || fs.GetFloatDy() != 0 {
				t.Fatalf("seed %d: fight entry %v", seed, fs)
			}
			g.tick()
		}
	}
}

// G1, bottom version: a bottom angler gets no signs through the "own float"
// rule, also not on the tick the bite ends; signs in sight from the bank
// still come; float fishing is unchanged.
func TestBottomBaitGetsNoSignsByTheLead(t *testing.T) {
	for _, c := range []struct {
		method   ufjv1.FishingMethod
		wantNear int // frames for the owner, sign by the bait and out of sight
	}{
		{mFloat, 1},
		{mBottom, 0},
	} {
		t.Run(c.method.String(), func(t *testing.T) {
			g := newRig(t, 60, 2)
			g.castWith(0, 1, c.method) // as far as the zone allows
			g.tickUntil("landing", 100, func([]received) bool {
				return g.phase(0) == ufjv1.FishingPhase_FISHING_PHASE_WAITING
			})
			me := g.r.players[0]
			fx, fz := float64(g.state(0, 0).GetFloatX()), float64(g.state(0, 0).GetFloatZ())
			if d := math.Hypot(fx-me.state.X, fz-me.state.Z); d < g.r.viewM {
				t.Fatalf("test bug: the longest cast lands %.1f m away, inside viewM", d)
			}
			deliver := func(x, z float64) [2]int {
				g.collect()
				marks := [2]int{len(g.got[0]), len(g.got[1])}
				g.r.addSigns([]fish.Sign{{X: x, Z: z, Kind: fish.SignBubbles, Intensity: 0.6}})
				g.r.sendSigns()
				g.collect()
				var n [2]int
				for i := range n {
					for _, m := range g.got[i][marks[i]:] {
						if m.msg.GetSurfaceSign() != nil {
							n[i]++
						}
					}
				}
				return n
			}
			if got := deliver(fx, fz+1); got != [2]int{c.wantNear, 0} {
				t.Errorf("sign 1 m beyond the bait: frames %v, want [%d 0]", got, c.wantNear)
			}
			// In sight from the bank: everyone near gets it, bottom or not.
			if got := deliver(me.state.X, me.state.Z+3); got[0] != 1 {
				t.Errorf("sign 3 m in front of the angler: frames %v, want one for the angler", got)
			}

			// The tick the bite ends: the bait still counts as out (from the
			// view before the angler's Tick) and keeps the method of the
			// cast that ended, not the idle view's empty one.
			g.tickUntil("a bite on the long cast", 240*TickRateHz, func([]received) bool {
				if g.state(0, 0) == nil {
					t.Fatal("cast ended before a bite")
				}
				return g.phase(0) == ufjv1.FishingPhase_FISHING_PHASE_BITING
			})
			g.fish(0, FishCommand{Kind: FishStrike})
			g.fish(0, FishCommand{Kind: FishRetrieve})
			mark := len(g.got[0])
			g.tick()
			ended := false
			for _, m := range g.got[0][mark:] {
				if r := m.msg.GetFishingResult(); r != nil && r.GetPlayerId() == g.ids[0] {
					ended = true
				}
				// No sign out of sight from the bank reached a bottom angler
				// through the bait in the real bite-end tick either.
				if s := m.msg.GetSurfaceSign(); s != nil && c.method == mBottom &&
					math.Hypot(float64(s.GetX())-me.state.X, float64(s.GetZ())-me.state.Z) >= g.r.viewM {
					t.Fatalf("bottom angler got a sign %v out of sight on the bite-end tick", s)
				}
			}
			if !ended {
				t.Fatalf("the bite did not end on the strike tick")
			}
			wantMethod := gamedata.MethodFloat
			if c.method == mBottom {
				wantMethod = gamedata.MethodBottom
			}
			if !me.floatOut || me.baitMethod != wantMethod || me.angler.View().Method != "" {
				t.Fatalf("bite-end tick: floatOut %v, baitMethod %q, view method %q", me.floatOut, me.baitMethod, me.angler.View().Method)
			}
			if got := deliver(fx, fz+1); got != [2]int{c.wantNear, 0} {
				t.Errorf("bite-end tick, sign by the bait: frames %v, want [%d 0]", got, c.wantNear)
			}
			g.tick()
			if me.floatOut || me.baitMethod != "" {
				t.Fatalf("after the cast: floatOut %v, baitMethod %q", me.floatOut, me.baitMethod)
			}
		})
	}
}

// recordCatch stores the method of the cast that landed the fish, and never
// writes a record without one.
func TestRecordCatchStoresTheMethod(t *testing.T) {
	g := newJournalRig(t)
	a := g.join("Ana")
	for _, m := range []gamedata.Method{gamedata.MethodBottom, gamedata.MethodFloat} {
		g.clock = g.clock.Add(time.Second)
		a.stub.event = fishing.Event{Kind: fishing.EventResult, Result: fishing.Result{Outcome: fishing.OutcomeLanded, SpeciesID: "tilapia", WeightG: 500, FightTicks: 10, Method: m}}
		g.r.step()
		if n := len(g.sink.recs); n == 0 || g.sink.recs[n-1].Method != string(m) {
			t.Fatalf("record for %s: %+v", m, g.sink.recs)
		}
	}
	lost, queued := g.r.counters.catchesLost, len(g.sink.recs)
	a.stub.event = fishing.Event{Kind: fishing.EventResult, Result: fishing.Result{Outcome: fishing.OutcomeLanded, SpeciesID: "tilapia", WeightG: 500, FightTicks: 10}}
	g.r.step()
	if len(g.sink.recs) != queued || g.r.counters.catchesLost != lost+1 {
		t.Fatalf("a result without a method: %d records (want %d), catchesLost %d (want %d)", len(g.sink.recs), queued, g.r.counters.catchesLost, lost+1)
	}
	// The player still gets the result.
	sawResult := false
	for _, msg := range drain(t, a.peer) {
		if r := msg.GetFishingResult(); r != nil && r.GetOutcome() == ufjv1.FishingResult_OUTCOME_LANDED {
			sawResult = true
		}
	}
	if !sawResult {
		t.Fatal("no FishingResult for the landed fish")
	}
}

// A view of a cast in progress without a method is never sent, in any
// phase: the angler is reset.
func TestViewWithoutMethodResetsTheAngler(t *testing.T) {
	for _, phase := range []fishing.Phase{fishing.PhaseCasting, fishing.PhaseWaiting, fishing.PhaseBiting, fishing.PhaseFighting} {
		r := newTestRoom(t)
		var stubs []*stubAngler
		r.newAngler = func(fishing.Rand) angler {
			s := &stubAngler{}
			stubs = append(stubs, s)
			return s
		}
		_, peer := mustJoin(t, r, "An")
		drain(t, peer)
		stubs[0].view = fishing.View{Phase: phase, FloatX: 1, FloatZ: 30, DragN: 16, Method: gamedata.MethodBottom}
		if snap := stepSnapshot(t, r, peer); len(snap.GetFishing()) != 1 || snap.GetFishing()[0].GetMethod() != mBottom {
			t.Fatalf("%v: a healthy bottom view was not sent: %v", phase, snap)
		}
		stubs[0].view.Method = ""
		if snap := stepSnapshot(t, r, peer); len(snap.GetFishing()) != 0 || r.counters.fishResets != 1 || len(stubs) != 2 {
			t.Fatalf("%v: a view without a method: %v, resets %d", phase, snap.GetFishing(), r.counters.fishResets)
		}
	}
}

// Resume: the snapshot after a resume still carries the method of the cast
// in progress, so a client can start its selection from it.
func TestResumeKeepsTheMethod(t *testing.T) {
	s := newSeatRig(t, 3, 2)
	s.castWith(0, 0.5, mBottom)
	s.tickUntil("landing", 100, func([]received) bool {
		return s.phase(0) == ufjv1.FishingPhase_FISHING_PHASE_WAITING
	})
	// A new connection takes the seat over (a reload of the page).
	if _, _, reason, ok := s.rejoin(0, false); !ok {
		t.Fatalf("resume refused: %v", reason)
	}
	s.tick()
	fs := s.state(0, 0)
	if fs == nil || fs.GetMethod() != mBottom {
		t.Fatalf("after the resume the angler's entry is %v, want method BOTTOM", fs)
	}
}
