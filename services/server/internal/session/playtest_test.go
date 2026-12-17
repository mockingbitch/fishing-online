package session

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
	"github.com/ufj/server/internal/playtest"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
)

// ptCollector is a PlaytestSink that keeps every event.
type ptCollector struct {
	mu  sync.Mutex
	evs []playtest.Event
}

func (c *ptCollector) Record(ev playtest.Event) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evs = append(c.evs, ev)
	return true
}

func (c *ptCollector) events() []playtest.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]playtest.Event(nil), c.evs...)
}

// of returns the events of kind ev, of player pid when pid is not 0.
func (c *ptCollector) of(ev string, pid uint32) []playtest.Event {
	var out []playtest.Event
	for _, e := range c.events() {
		if e.Ev == ev && (pid == 0 || e.PID == pid) {
			out = append(out, e)
		}
	}
	return out
}

// enablePlaytest turns the recorder on in a room that already exists, as
// newRoom does with Config.Playtest.
func enablePlaytest(r *room) *ptCollector {
	c := &ptCollector{}
	r.pt = c
	r.ptSess = r.sessionID.String()
	return c
}

// newPtRig is newRig with the recorder on before the first join.
func newPtRig(t *testing.T, seed uint32, players int) (*rig, *ptCollector) {
	t.Helper()
	g := &rig{t: t, r: newSeededRoom(t, seed)}
	c := enablePlaytest(g.r)
	for i := 0; i < players; i++ {
		g.join()
	}
	return g, c
}

func lastOf(t *testing.T, c *ptCollector, ev string, pid uint32) playtest.Event {
	t.Helper()
	evs := c.of(ev, pid)
	if len(evs) == 0 {
		t.Fatalf("no %s event of player %d", ev, pid)
	}
	return evs[len(evs)-1]
}

// TestPlaytestRoomStartFromConfig: Config.Playtest turns the recorder on
// from the room's creation, with the game session id.
func TestPlaytestRoomStartFromConfig(t *testing.T) {
	data := loadData(t)
	c := &ptCollector{}
	cfg := DefaultConfig()
	cfg.NewRand = countingStreams(1)
	cfg.Playtest = c
	fishCfg, err := fishing.NewConfig(data, lakeID, cfg.TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	r := roomForTest(t, data, data.Zones[lakeID], fishCfg, mustPond(data), cfg)
	evs := c.events()
	if len(evs) != 1 || evs[0].Ev != playtest.EvRoomStart || evs[0].Sess != r.sessionID.String() || evs[0].Zone != lakeID {
		t.Fatalf("room start events: %+v", evs)
	}
	d := evs[0].D.(playtest.RoomStartData)
	if d.MaxPlayers != data.Zones[lakeID].MaxPlayers || !(d.DayFrac >= 0 && d.DayFrac < 1) || d.Weather == "" {
		t.Fatalf("room start: %+v", d)
	}
	id, _ := mustJoin(t, r, "Angler")
	j := c.of(playtest.EvJoin, id)
	if len(j) != 1 || j[0].D.(playtest.JoinData).Resumed || j[0].UID != r.find(id).userID.String() {
		t.Fatalf("join: %+v", j)
	}
}

// TestPlaytestStrikeOutsideBiteAndResume: strikes while the float is in the
// air and on the water are recorded with their phase and no bite time; a
// refused cast is recorded; a resume is a join with resumed set and keeps
// the cast counter.
func TestPlaytestStrikeOutsideBiteAndResume(t *testing.T) {
	g, c := newPtRig(t, 3, 1)
	id := g.ids[0]

	// Cast 1, struck in the air.
	g.cast(0)
	g.tick()
	if e := lastOf(t, c, playtest.EvCast, id); e.Cast != 1 {
		t.Fatalf("first cast numbered %d", e.Cast)
	}
	g.fish(0, FishCommand{Kind: FishStrike})
	g.tick()
	s := lastOf(t, c, playtest.EvStrike, id)
	if d := s.D.(playtest.StrikeData); d.Phase != "CASTING" || d.BiteTS != nil || s.Cast != 1 {
		t.Fatalf("strike in the air: %+v %+v", s, d)
	}
	res := lastOf(t, c, playtest.EvResult, id)
	if d := res.D.(playtest.ResultData); d.Outcome != "RETRIEVED" || d.PhaseBefore != "CASTING" || res.Cast != 1 || d.Bait == "" || d.Method != "float" {
		t.Fatalf("result: %+v %+v", res, d)
	}

	// Too soon: refused and recorded.
	g.cast(0)
	g.tick()
	rej := lastOf(t, c, playtest.EvCastRejected, id)
	if d := rej.D.(playtest.CastRejectedData); d.Reason != ufjv1.CastRejected_REASON_TOO_SOON.String() || d.Method != "FISHING_METHOD_UNSPECIFIED" {
		t.Fatalf("rejected: %+v", d)
	}

	// Cast 2, struck on the water.
	for g.r.find(id).angler.CastCooldown() > 0 {
		g.tick()
	}
	g.cast(0)
	g.tickUntil("float landed", 10*TickRateHz, func([]received) bool { return len(c.of(playtest.EvFloatLanded, id)) > 0 })
	fl := lastOf(t, c, playtest.EvFloatLanded, id)
	if d := fl.D.(playtest.FloatLandedData); fl.Cast != 2 || d.Region == "" || !(d.ShoreM > 0) {
		t.Fatalf("float landed: %+v %+v", fl, d)
	}
	g.fish(0, FishCommand{Kind: FishStrike})
	g.tick()
	s = lastOf(t, c, playtest.EvStrike, id)
	if d := s.D.(playtest.StrikeData); d.Phase != "WAITING" || d.BiteTS != nil || s.Cast != 2 {
		t.Fatalf("strike on the water: %+v %+v", s, d)
	}
	if d := lastOf(t, c, playtest.EvResult, id).D.(playtest.ResultData); d.Outcome != "RETRIEVED" || d.PhaseBefore != "WAITING" {
		t.Fatalf("result: %+v", d)
	}
	// The JSON of a strike outside a bite has bite_t_s null.
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if want := `"d":{"phase":"WAITING","bite_t_s":null}`; !strings.Contains(string(raw), want) {
		t.Fatalf("strike JSON %s lacks %s", raw, want)
	}

	// The connection drops and the account comes back.
	user := g.r.find(id).userID
	g.r.leave(id, ReasonGone)
	if l := lastOf(t, c, playtest.EvLeave, id).D.(playtest.LeaveData); l.Removed || l.Reason != "gone" {
		t.Fatalf("leave: %+v", l)
	}
	peer := NewPeer(256)
	req := joinReq("Angler")
	req.UserID = user
	if got, _, reason, ok := g.r.join(req, peer); !ok || got != id {
		t.Fatalf("resume refused: %v", reason)
	}
	g.peers[0] = peer
	if j := lastOf(t, c, playtest.EvJoin, id); !j.D.(playtest.JoinData).Resumed || j.Cast != 2 {
		t.Fatalf("resume: %+v", j)
	}
	for g.r.find(id).angler.CastCooldown() > 0 {
		g.tick()
	}
	g.cast(0)
	g.tick()
	if e := lastOf(t, c, playtest.EvCast, id); e.Cast != 3 {
		t.Fatalf("cast after resume numbered %d, want 3", e.Cast)
	}
	for _, e := range c.events() {
		if e.Zone != lakeID || e.Sess != g.r.sessionID.String() || e.TMs == 0 {
			t.Fatalf("event without zone, session or time: %+v", e)
		}
	}
}

// TestPlaytestBiteTimeIsTheJudgedTime strikes at the ticks around both
// edges of the strike window and checks that the recorded bite time is the
// one the angler judged: the outcome follows from it and the recorded
// window exactly, at the edges included. A hooked fish is then abandoned
// by leaving, which is recorded as ABANDONED before the leave.
func TestPlaytestBiteTimeIsTheJudgedTime(t *testing.T) {
	grace := loadData(t).Fishing.StrikeGraceS
	hz := float64(TickRateHz)
	type run struct {
		bite   playtest.BiteData
		t      float64
		result playtest.ResultData
	}
	strikeAt := func(seed uint32, j int) run {
		g, c := newPtRig(t, seed, 1)
		id := g.ids[0]
		g.toBite(0)
		for k := 0; k < j; k++ {
			g.tick()
		}
		bite := lastOf(t, c, playtest.EvBite, id)
		g.fish(0, FishCommand{Kind: FishStrike})
		g.tick()
		s := lastOf(t, c, playtest.EvStrike, id)
		d := s.D.(playtest.StrikeData)
		if d.Phase != "BITING" || d.BiteTS == nil || s.Cast != bite.Cast {
			t.Fatalf("seed %d j %d: strike %+v", seed, j, d)
		}
		if *d.BiteTS != float64(j)/hz {
			t.Fatalf("seed %d j %d: bite time %v, want %v", seed, j, *d.BiteTS, float64(j)/hz)
		}
		if g.r.find(id).angler.View().Phase == fishing.PhaseFighting {
			g.r.leave(id, ReasonLeft)
			evs := c.events()
			n := len(evs)
			if n < 2 || evs[n-2].Ev != playtest.EvResult || evs[n-1].Ev != playtest.EvLeave || !evs[n-1].D.(playtest.LeaveData).Removed {
				t.Fatalf("seed %d j %d: leave during a fight recorded as %+v", seed, j, evs[max(0, n-2):])
			}
		}
		return run{bite: bite.D.(playtest.BiteData), t: *d.BiteTS, result: lastOf(t, c, playtest.EvResult, id).D.(playtest.ResultData)}
	}
	check := func(seed uint32, r run, want string) {
		b := r.bite
		got := "hooked"
		switch r.result.Outcome {
		case "MISS_EARLY":
			got = "early"
		case "MISS_LATE":
			got = "late"
		case "ABANDONED":
		default:
			t.Fatalf("seed %d: outcome %s", seed, r.result.Outcome)
		}
		byT := "hooked"
		if r.t < b.WinStartS {
			byT = "early"
		} else if r.t > b.WinEndS+grace {
			byT = "late"
		}
		if got != byT || got != want {
			t.Fatalf("seed %d: strike at %v s in window %v..%v (+%v): outcome %s, recorded times say %s, want %s",
				seed, r.t, b.WinStartS, b.WinEndS, grace, r.result.Outcome, byT, want)
		}
		if missed := r.result.MissedSpecies + r.result.Species; missed != b.Species {
			t.Fatalf("seed %d: result species %q, bite %q", seed, missed, b.Species)
		}
	}
	for seed := uint32(1); seed <= 3; seed++ {
		probe := strikeAt(seed, 0)
		b := probe.bite
		if !(b.WinStartS > 0 && b.WinStartS <= b.WinEndS && b.WinEndS < b.DurationS) {
			t.Fatalf("seed %d: window %+v", seed, b)
		}
		jIn := 0
		for float64(jIn)/hz < b.WinStartS {
			jIn++
		}
		jLast := jIn
		for float64(jLast+1)/hz <= b.WinEndS+grace {
			jLast++
		}
		if float64(jLast+1)/hz >= b.DurationS {
			t.Fatalf("seed %d: the bite ends inside the grace", seed)
		}
		check(seed, strikeAt(seed, jIn-1), "early")
		check(seed, strikeAt(seed, jIn), "hooked")
		check(seed, strikeAt(seed, jLast), "hooked")
		check(seed, strikeAt(seed, jLast+1), "late")
	}
}

// TestPlaytestRecorderGolden runs the golden trace of float fishing twice,
// recorder off and on. With it on the trace must still equal the golden
// file (the recorder takes nothing from any random stream) and every frame
// any client received must be byte for byte the same (it changes and adds
// nothing on the wire). The recorded stream is then checked against what
// the clients were sent.
func TestPlaytestRecorderGolden(t *testing.T) {
	off := runRoomGolden(t, floatGoldenSpec(t))
	spec := floatGoldenSpec(t)
	sinks := map[uint32]*ptCollector{}
	seen := map[string]int{}
	spec.onRoom = func(seed uint32, g *rig) { sinks[seed] = enablePlaytest(g.r) }
	spec.afterSeed = func(seed uint32, g *rig) { checkPlaytestStream(t, seed, g, sinks[seed].events(), seen) }
	on := runRoomGolden(t, spec)

	raw, err := os.ReadFile(roomGoldenPath)
	if err != nil {
		t.Fatal(err)
	}
	var want roomGoldenFile
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if on.Total != want.Total || off.Total != want.Total {
		t.Fatalf("golden total with the recorder on %s, off %s, file %s", on.Total, off.Total, want.Total)
	}
	t.Logf("golden total with the recorder on: %s (file %s)", on.Total, want.Total)
	for i := range on.PerSeed {
		if on.PerSeed[i].rawSHA256 != off.PerSeed[i].rawSHA256 {
			t.Errorf("seed %d: the frames sent to clients differ with the recorder on", on.PerSeed[i].Seed)
		}
	}
	for _, k := range []string{"LANDED", "LINE_BREAK", "HOOK_LOST", "MISS_EARLY", "MISS_LATE", "BAIT_STOLEN", "RETRIEVED", "ABANDONED",
		"strike:BITING", "cast_rejected", "track", "sign", "float_landed"} {
		if seen[k] == 0 {
			t.Errorf("the recorded golden run has no %s (seen %v)", k, seen)
		}
	}
	t.Logf("recorded: %v", seen)
}

type ptKey struct {
	pid  uint32
	cast uint32
}

// checkPlaytestStream checks one golden room's events against the frames
// its clients received.
func checkPlaytestStream(t *testing.T, seed uint32, g *rig, evs []playtest.Event, seen map[string]int) {
	t.Helper()
	grace := loadData(t).Fishing.StrikeGraceS
	hz := float64(TickRateHz)

	// What the wire said: each player's results in order (every result
	// goes to everyone, so the union of what the peers got, by tick and
	// player), and the sign deliveries.
	type tp struct {
		tick uint64
		pid  uint32
	}
	wireSeen := map[tp]bool{}
	wire := map[uint32][]*ufjv1.FishingResult{}
	wireSigns := 0
	for i := range g.got {
		for _, m := range g.got[i] {
			if res := m.msg.GetFishingResult(); res != nil && !wireSeen[tp{m.tick, res.GetPlayerId()}] {
				wireSeen[tp{m.tick, res.GetPlayerId()}] = true
				wire[res.GetPlayerId()] = append(wire[res.GetPlayerId()], res)
			}
			if m.msg.GetSurfaceSign() != nil {
				wireSigns++
			}
		}
	}
	wireResults := len(wireSeen)
	nth := map[uint32]int{}

	casts := map[ptKey]bool{}
	landed := map[ptKey]bool{}
	bites := map[ptKey]playtest.BiteData{}
	strikes := map[ptKey]*float64{}
	results, recSigns := 0, 0
	for i, e := range evs {
		if e.Zone != lakeID || e.Sess == "" || e.TMs == 0 {
			t.Fatalf("seed %d: event without zone, session or time: %+v", seed, e)
		}
		k := ptKey{e.PID, e.Cast}
		switch d := e.D.(type) {
		case playtest.CastData:
			casts[k] = true
		case playtest.CastRejectedData:
			seen["cast_rejected"]++
		case playtest.FloatLandedData:
			if !casts[k] || d.Region == "" {
				t.Fatalf("seed %d: float landed %+v without a cast or region", seed, e)
			}
			landed[k] = true
			seen["float_landed"]++
		case playtest.BiteData:
			if !landed[k] || !(d.WinStartS <= d.WinEndS && d.WinEndS < d.DurationS) || d.Species == "" {
				t.Fatalf("seed %d: bite %+v", seed, e)
			}
			bites[k] = d
		case playtest.StrikeData:
			seen["strike:"+d.Phase]++
			if d.Phase == "BITING" {
				if d.BiteTS == nil {
					t.Fatalf("seed %d: strike in a bite without a time", seed)
				}
				strikes[k] = d.BiteTS
			} else if d.BiteTS != nil {
				t.Fatalf("seed %d: strike in %s with a bite time", seed, d.Phase)
			}
		case playtest.TrackData:
			seen["track"]++
		case playtest.SignData:
			if len(d.To) == 0 {
				t.Fatalf("seed %d: sign sent to nobody recorded", seed)
			}
			recSigns += len(d.To)
			seen["sign"]++
		case playtest.ResultData:
			results++
			seen[d.Outcome]++
			var w *ufjv1.FishingResult
			if n := nth[e.PID]; n < len(wire[e.PID]) {
				w = wire[e.PID][n]
			}
			nth[e.PID]++
			if w == nil || w.GetOutcome().String() != "OUTCOME_"+d.Outcome || w.GetSpeciesId() != d.Species || w.GetWeightG() != d.WeightG ||
				math.Abs(float64(w.GetFightTicks())/hz-d.FightS) > 1e-9 || w.GetWeightClass() != d.Class {
				t.Fatalf("seed %d: result %+v, wire %v", seed, d, w)
			}
			if !casts[k] {
				t.Fatalf("seed %d: result of cast %d of player %d that was never cast", seed, e.Cast, e.PID)
			}
			b, hasBite := bites[k]
			st := strikes[k]
			switch d.Outcome {
			case "LANDED", "LINE_BREAK", "HOOK_LOST", "MISS_EARLY", "MISS_LATE", "ABANDONED":
				if !hasBite || st == nil {
					t.Fatalf("seed %d: %s without a bite or a strike in it", seed, d.Outcome)
				}
				class := "hooked"
				if *st < b.WinStartS {
					class = "MISS_EARLY"
				} else if *st > b.WinEndS+grace {
					class = "MISS_LATE"
				}
				hooked := d.Outcome != "MISS_EARLY" && d.Outcome != "MISS_LATE"
				if (hooked && class != "hooked") || (!hooked && class != d.Outcome) {
					t.Fatalf("seed %d: %s but the strike at %v s against window %v..%v (+%v) says %s",
						seed, d.Outcome, *st, b.WinStartS, b.WinEndS, grace, class)
				}
				if d.Species+d.MissedSpecies != b.Species {
					t.Fatalf("seed %d: %s species %q/%q, bite %q", seed, d.Outcome, d.Species, d.MissedSpecies, b.Species)
				}
				if d.Outcome == "ABANDONED" {
					if i+1 >= len(evs) || evs[i+1].Ev != playtest.EvLeave || evs[i+1].PID != e.PID || !evs[i+1].D.(playtest.LeaveData).Removed {
						t.Fatalf("seed %d: ABANDONED not followed by the player's leave", seed)
					}
				}
			case "BAIT_STOLEN":
				if !hasBite || st != nil || d.PhaseBefore != "BITING" {
					t.Fatalf("seed %d: BAIT_STOLEN with bite %v, strike %v, phase %s", seed, hasBite, st, d.PhaseBefore)
				}
			case "RETRIEVED":
				if d.PhaseBefore != "CASTING" && d.PhaseBefore != "WAITING" && d.PhaseBefore != "BITING" {
					t.Fatalf("seed %d: RETRIEVED from %s", seed, d.PhaseBefore)
				}
			default:
				t.Fatalf("seed %d: outcome %s", seed, d.Outcome)
			}
		}
	}
	if results != wireResults {
		t.Fatalf("seed %d: %d results recorded, %d on the wire", seed, results, wireResults)
	}
	if recSigns != wireSigns {
		t.Fatalf("seed %d: signs recorded for %d deliveries, %d sent", seed, recSigns, wireSigns)
	}
}

// BenchmarkRoomStepPlaytest measures room.step with six anglers fishing,
// recorder off and on (a real Recorder writing to a temporary file).
func BenchmarkRoomStepPlaytest(b *testing.B) {
	for _, on := range []bool{false, true} {
		b.Run(fmt.Sprintf("recorder=%v", on), func(b *testing.B) {
			data, err := gamedata.Load(gamedatatest.DataDir(b, gameDataDir))
			if err != nil {
				b.Fatal(err)
			}
			cfg := DefaultConfig()
			cfg.NewRand = countingStreams(1)
			var rec *playtest.Recorder
			if on {
				rec, err = playtest.Open(filepath.Join(b.TempDir(), "rec"), playtest.NewHeader(data, "bench", TickRateHz), quietLogger)
				if err != nil {
					b.Fatal(err)
				}
				cfg.Playtest = rec
			}
			fishCfg, err := fishing.NewConfig(data, lakeID, cfg.TickRateHz)
			if err != nil {
				b.Fatal(err)
			}
			r := roomForTest(b, data, data.Zones[lakeID], fishCfg, mustPond(data), cfg)
			var peers []*Peer
			var ids []uint32
			for i := 0; i < 6; i++ {
				peer := NewPeer(1 << 12)
				id, _, reason, ok := r.join(joinReq(fmt.Sprintf("Bench%d", i)), peer)
				if !ok {
					b.Fatalf("join: %v", reason)
				}
				peers, ids = append(peers, peer), append(ids, id)
			}
			drive := func() {
				for _, id := range ids {
					p := r.find(id)
					v := p.angler.View()
					switch {
					case v.Phase == fishing.PhaseIdle && p.angler.CastCooldown() == 0:
						r.fish(id, FishCommand{Kind: FishCast, Yaw: 0, Power: 0.5})
					case v.Phase == fishing.PhaseBiting && v.PhaseTicks == 30:
						r.fish(id, FishCommand{Kind: FishStrike})
					case v.Phase == fishing.PhaseFighting:
						r.fish(id, FishCommand{Kind: FishReel, Reeling: true})
					}
				}
				r.step()
				for _, p := range peers {
					for len(p.Out()) > 0 {
						<-p.Out()
					}
				}
			}
			for i := 0; i < 600; i++ {
				drive()
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				drive()
			}
			b.StopTimer()
			if rec != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := rec.Close(ctx); err != nil {
					b.Fatal(err)
				}
				b.ReportMetric(float64(rec.Dropped()), "dropped")
			}
		})
	}
}

// TestPlaytestRecorderLeavesFramesAlone covers the paths the float golden
// does not: bottom fishing on the real lake, and the snakehead-lake fixture
// at dusk on the reed edge (the plunge, and misses whose species only the
// owner may learn). Each scenario runs twice on the same seeds, recorder on
// and off, and every frame every client received must be the same bytes:
// the recorder adds, removes and reorders nothing on the wire, and takes
// nothing from a random stream. With it on, the bites carry the signal
// start (the plunge for the snakehead).
func TestPlaytestRecorderLeavesFramesAlone(t *testing.T) {
	leadIn := loadData(t).Fishing.BiteLeadInS
	t.Run("bottom", func(t *testing.T) {
		cast := FishCommand{Kind: FishCast, Yaw: 0, Power: 0.5, Method: ufjv1.FishingMethod_FISHING_METHOD_BOTTOM}
		mk := func(record bool) (*rig, *ptCollector) {
			g := &rig{t: t, r: newSeededRoom(t, 11)}
			var c *ptCollector
			if record {
				c = enablePlaytest(g.r)
			}
			g.join()
			g.join()
			return g, c
		}
		comparePtFrames(t, mk, cast, 12, func(c *ptCollector) bool {
			bites, early := 0, 0
			for _, e := range c.of(playtest.EvBite, 0) {
				d := e.D.(playtest.BiteData)
				if d.Method != "bottom" || d.SignalS == nil || *d.SignalS != leadIn {
					t.Fatalf("bottom bite %+v (signal %v, lead-in %v)", d, d.SignalS, leadIn)
				}
				bites++
			}
			for _, e := range c.of(playtest.EvResult, 0) {
				if e.D.(playtest.ResultData).Outcome == "MISS_EARLY" {
					early++
				}
			}
			return bites >= 6 && early >= 1
		})
	})
	t.Run("snakehead", func(t *testing.T) {
		data, err := gamedata.Load(gamedatatest.FixtureDir(t, gameDataDir, "snakehead-lake"))
		if err != nil {
			t.Fatal(err)
		}
		var cast FishCommand
		mk := func(record bool) (*rig, *ptCollector) {
			g, c, cmd := snakeheadDuskRig(t, data, record)
			cast = cmd
			return g, c
		}
		_, _ = mk(false) // sets cast
		comparePtFrames(t, mk, cast, 120, func(c *ptCollector) bool {
			plunges, missed := 0, 0
			for _, e := range c.of(playtest.EvBite, 0) {
				d := e.D.(playtest.BiteData)
				if d.SignalS == nil || *d.SignalS != data.Fishing.BiteLeadInS || *d.SignalS > d.WinStartS {
					t.Fatalf("bite %+v: signal %v, lead-in %v", d, d.SignalS, data.Fishing.BiteLeadInS)
				}
				if d.Species == "snakehead" {
					plunges++
				}
			}
			for _, e := range c.of(playtest.EvResult, 0) {
				if e.D.(playtest.ResultData).MissedSpecies == "snakehead" {
					missed++
				}
			}
			return plunges >= 3 && missed >= 1
		})
	})
}

// snakeheadDuskRig is the room of TestSnakeheadMissNamesItOnlyToTheOwner:
// the snakehead-lake fixture in the middle of dusk, player 0 on the reed
// edge, player 1 an onlooker at its spawn point. It returns the cast that
// lands 10 m out.
func snakeheadDuskRig(t *testing.T, data *gamedata.Data, record bool) (*rig, *ptCollector, FishCommand) {
	t.Helper()
	ct, err := data.Fishing.WorldClock.Ticks(TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	dusk := -1
	for i, per := range data.Fishing.WorldClock.Periods {
		if per.Fish == "twilight" {
			dusk = i
		}
	}
	if dusk < 0 {
		t.Fatal("no twilight period")
	}
	end := ct.Day
	if dusk+1 < len(ct.PeriodStart) {
		end = ct.PeriodStart[dusk+1]
	}
	start := dayStart(data, testDay).Add(time.Duration((ct.PeriodStart[dusk]+end)/2) * time.Second / TickRateHz)
	cfg := DefaultConfig()
	cfg.NewRand = countingStreams(7)
	fishCfg, err := fishing.NewConfig(data, lakeID, cfg.TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	var r *room
	cfg.Now = func() time.Time {
		if r == nil {
			return start
		}
		return tickTime(start, r.tick)
	}
	r = roomForTest(t, data, data.Zones[lakeID], fishCfg, mustPond(data), cfg)
	g := &rig{t: t, r: r}
	var c *ptCollector
	if record {
		c = enablePlaytest(r)
	}
	g.join()
	g.join()
	w := data.Zones[lakeID].World
	sx, sz := w.PointAt(209, -2)
	fx, fz := w.PointAt(209, 10)
	g.place(0, sx, sz)
	span := data.Zones[lakeID].Fishing.CastDistanceM
	dx, dz := fx-sx, fz-sz
	power := (math.Hypot(dx, dz) - span[0]) / (span[1] - span[0])
	return g, c, FishCommand{Kind: FishCast, Yaw: math.Atan2(dx, dz), Power: power}
}

// comparePtFrames runs the scripted session of mk with the recorder on
// until enough holds (at most maxCasts casts), then again with it off for
// the same number of casts, and compares every frame of every peer.
func comparePtFrames(t *testing.T, mk func(record bool) (*rig, *ptCollector), cast FishCommand, maxCasts int, enough func(*ptCollector) bool) {
	t.Helper()
	on, c := mk(true)
	n := 0
	for n < maxCasts {
		ptDrive(on, cast, n)
		n++
		if enough(c) {
			break
		}
	}
	if !enough(c) {
		t.Fatalf("the recorded run did not cover its paths in %d casts", maxCasts)
	}
	off, _ := mk(false)
	for k := 0; k < n; k++ {
		ptDrive(off, cast, k)
	}
	if a, b := framesSHA256(on), framesSHA256(off); a != b {
		t.Fatalf("frames differ with the recorder on (%d casts)", n)
	}
	counts := map[string]int{}
	for _, e := range c.events() {
		counts[e.Ev]++
		if r, ok := e.D.(playtest.ResultData); ok {
			counts[r.Outcome+"/"+r.MissedSpecies+r.Species]++
		}
	}
	t.Logf("%d casts, frames identical; recorded %v", n, counts)
}

// ptDrive plays cast number n of player 0: cast, wait for the bite, then
// strike after a delay that cycles through early, in time, late and never.
func ptDrive(g *rig, cast FishCommand, n int) {
	phase := func() fishing.Phase { return g.r.find(g.ids[0]).angler.View().Phase }
	if g.tryBiteWith(0, cast) {
		waits := []int{2, 25, 45, 70, 110, -1}
		if k := waits[n%len(waits)]; k >= 0 {
			for j := 0; j < k && phase() == fishing.PhaseBiting; j++ {
				g.tick()
			}
			if phase() == fishing.PhaseBiting {
				g.fish(0, FishCommand{Kind: FishStrike})
			}
			g.tick()
			if phase() == fishing.PhaseFighting {
				g.fight(0, planCareful)
			}
		}
	}
	for k := 0; phase() != fishing.PhaseIdle && k < waitLimit; k++ {
		g.tick()
	}
}

// framesSHA256 hashes every frame every peer received, in order.
func framesSHA256(g *rig) string {
	h := sha256.New()
	for i := range g.got {
		fmt.Fprintf(h, "peer %d\n", i)
		for _, m := range g.got[i] {
			fmt.Fprintf(h, "%d %d\n", m.tick, len(m.raw))
			h.Write(m.raw)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}
