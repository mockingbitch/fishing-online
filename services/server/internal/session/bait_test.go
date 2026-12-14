package session

import (
	"encoding/json"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/gamedata/gamedatatest"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/uuid"
)

// The bait of a cast (docs/content/equipment/species-baits.md sections 3 and
// 12.3, TB8 and TB9): CastRequest.bait_id is an intent the room checks
// against the zone's baits; the bait follows the accepted cast into the pond
// and into the catch record.

// baitProbeData is the game data of the bait-probe fixture: corn after the
// default bait in the lake.
func baitProbeData(t *testing.T) *gamedata.Data {
	t.Helper()
	data, err := gamedata.Load(gamedatatest.FixtureDir(t, gameDataDir, "bait-probe"))
	if err != nil {
		t.Fatalf("load bait-probe: %v", err)
	}
	return data
}

// castBait sends a CastRequest (yaw 0, half power, float) with a bait id.
func (g *rig) castBait(i int, baitID string) {
	g.fish(i, FishCommand{Kind: FishCast, Yaw: 0, Power: 0.5, BaitID: baitID})
}

// pondBait is the id of player i's bait in the pond, "" when none.
func (g *rig) pondBait(i int) string {
	kind, ok := g.r.pond.BaitKindOf(g.ids[i])
	if !ok {
		return ""
	}
	return g.r.pondCfg.BaitID(kind)
}

// TB8: on the real data the lake offers the default bait only. Corn, an
// unknown id, the default bait in another spelling and a long string are
// refused with REASON_BAIT_NOT_ALLOWED and no cast starts; empty and the
// default id are the default bait.
func TestBaitOnTheRealData(t *testing.T) {
	for _, c := range []struct {
		name, bait string
		want       ufjv1.CastRejected_Reason
	}{
		{"empty", "", 0},
		{"default id", "basic_bait", 0},
		{"corn", "corn", ufjv1.CastRejected_REASON_BAIT_NOT_ALLOWED},
		{"unknown", "worm", ufjv1.CastRejected_REASON_BAIT_NOT_ALLOWED},
		{"other case", "BASIC_BAIT", ufjv1.CastRejected_REASON_BAIT_NOT_ALLOWED},
		{"padded", " basic_bait", ufjv1.CastRejected_REASON_BAIT_NOT_ALLOWED},
		{"long", strings.Repeat("x", 900), ufjv1.CastRejected_REASON_BAIT_NOT_ALLOWED},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := newRig(t, 1, 1)
			mark := len(g.got[0])
			g.castBait(0, c.bait)
			g.tick()
			got := g.rejections(0, mark)
			if c.want == 0 {
				if len(got) != 0 || g.state(0, 0) == nil {
					t.Fatalf("rejected %v, state %v", got, g.state(0, 0))
				}
				if p := g.r.find(g.ids[0]); p.castBaitID != "basic_bait" || p.castBait != 0 {
					t.Fatalf("cast bait %q (%d), want basic_bait", p.castBaitID, p.castBait)
				}
				return
			}
			if len(got) != 1 || got[0] != c.want {
				t.Fatalf("rejections %v, want [%v]", got, c.want)
			}
			if g.state(0, 0) != nil {
				t.Fatalf("a refused cast left the player fishing: %v", g.state(0, 0))
			}
		})
	}
}

// Where the bait check sits in the order of cast checks: after already
// fishing, too soon, moving and an unknown method; before the angler's own
// checks (invalid numbers, method not allowed, target not water).
func TestBaitRejectionOrder(t *testing.T) {
	cases := []struct {
		name   string
		prep   func(g *rig)
		cmd    FishCommand
		want   ufjv1.CastRejected_Reason
		probe  bool // bait-probe data, else the real data
		accept string
	}{
		{"unknown bait while already fishing", func(g *rig) { g.castBait(0, ""); g.tick() }, FishCommand{Power: 0.5, BaitID: "worm"}, ufjv1.CastRejected_REASON_ALREADY_FISHING, true, ""},
		{"unknown bait while moving", func(g *rig) { g.move(0, 1, 0) }, FishCommand{Power: 0.5, BaitID: "worm"}, ufjv1.CastRejected_REASON_MOVING, true, ""},
		{"unknown bait and unknown method", nil, FishCommand{Power: 0.5, Method: 9, BaitID: "worm"}, ufjv1.CastRejected_REASON_INVALID_INPUT, true, ""},
		{"unknown bait and NaN power", nil, FishCommand{Power: math.NaN(), BaitID: "worm"}, ufjv1.CastRejected_REASON_BAIT_NOT_ALLOWED, true, ""},
		{"corn on the real data and NaN power", nil, FishCommand{Power: math.NaN(), BaitID: "corn"}, ufjv1.CastRejected_REASON_BAIT_NOT_ALLOWED, false, ""},
		{"unknown bait and bottom in a float-only zone", nil, FishCommand{Power: 0.5, Method: mBottom, BaitID: "worm"}, ufjv1.CastRejected_REASON_BAIT_NOT_ALLOWED, true, ""},
		{"corn and NaN power", nil, FishCommand{Power: math.NaN(), BaitID: "corn"}, ufjv1.CastRejected_REASON_INVALID_INPUT, true, ""},
		{"corn into the bank", nil, FishCommand{Yaw: 3.14159, Power: 1, BaitID: "corn"}, ufjv1.CastRejected_REASON_TARGET_NOT_WATER, true, ""},
		{"corn", nil, FishCommand{Power: 0.5, BaitID: "corn"}, 0, true, "corn"},
		{"default id on the probe", nil, FishCommand{Power: 0.5, BaitID: "basic_bait"}, 0, true, "basic_bait"},
		{"empty on the probe", nil, FishCommand{Power: 0.5}, 0, true, "basic_bait"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data := loadData(t)
			if c.probe {
				data = baitProbeData(t)
			}
			g := newRigData(t, data, 1, 1)
			if c.prep != nil {
				c.prep(g)
			}
			mark := len(g.got[0])
			cmd := c.cmd
			cmd.Kind = FishCast
			g.fish(0, cmd)
			g.tick()
			got := g.rejections(0, mark)
			if c.want == 0 {
				if len(got) != 0 {
					t.Fatalf("rejected %v", got)
				}
				if p := g.r.find(g.ids[0]); p.castBaitID != c.accept {
					t.Fatalf("cast bait %q, want %q", p.castBaitID, c.accept)
				}
				return
			}
			if len(got) != 1 || got[0] != c.want {
				t.Fatalf("rejections %v, want [%v]", got, c.want)
			}
			// A refused cast, whichever check refused it, leaves the
			// player's bait as it was (the default: nothing else was
			// accepted).
			if p := g.r.find(g.ids[0]); p.castBaitID != "basic_bait" || p.castBait != 0 {
				t.Fatalf("a refused cast set the bait to %q (%d)", p.castBaitID, p.castBait)
			}
		})
	}
}

// fishIntent: the last CastRequest of a tick wins, its bait included; a
// refused last request starts nothing and keeps the earlier bait.
func TestLastCastRequestOfTheTickSetsTheBait(t *testing.T) {
	for _, c := range []struct {
		name   string
		order  []string
		reject bool
		want   string
	}{
		{"corn then empty", []string{"corn", ""}, false, "basic_bait"},
		{"empty then corn", []string{"", "corn"}, false, "corn"},
		{"default then corn", []string{"basic_bait", "corn"}, false, "corn"},
		{"unknown then corn", []string{"worm", "corn"}, false, "corn"},
		{"corn then unknown", []string{"corn", "worm"}, true, "basic_bait"},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := newRigData(t, baitProbeData(t), 1, 1)
			mark := len(g.got[0])
			for _, b := range c.order {
				g.castBait(0, b)
			}
			g.tick()
			rej := g.rejections(0, mark)
			if c.reject != (len(rej) == 1 && rej[0] == ufjv1.CastRejected_REASON_BAIT_NOT_ALLOWED) || (!c.reject && len(rej) != 0) {
				t.Fatalf("rejections %v (want rejected: %v)", rej, c.reject)
			}
			if p := g.r.find(g.ids[0]); p.castBaitID != c.want {
				t.Fatalf("cast bait %q, want %q", p.castBaitID, c.want)
			}
			if got := g.r.counters.fishMerged; got != uint64(len(c.order)-1) {
				t.Fatalf("merged %d, want %d", got, len(c.order)-1)
			}
			if c.reject {
				return
			}
			// The bait reaches the pond when the float lands.
			g.tickUntil("landing", 10*TickRateHz, func([]received) bool { return g.pondBait(0) != "" })
			if got := g.pondBait(0); got != c.want {
				t.Fatalf("pond bait %q, want %q", got, c.want)
			}
		})
	}
}

// TB8: the bait goes with the cast: into the pond when the float lands,
// through refused CastRequests and a resume in the middle of the cast, and
// into the catch record; a CastRequest refused after the cast ended does
// not change it either.
func TestBaitFollowsTheCast(t *testing.T) {
	data := baitProbeData(t)
	for seed := uint32(300); seed < 340; seed++ {
		g := newRigData(t, data, seed, 2)
		sink := &fakeSink{}
		g.r.catches, g.r.gear = sink, data.Gear
		g.castBait(0, "corn")
		g.castBait(1, "") // the other player keeps the default bait
		g.tick()
		g.tickUntil("landing", 10*TickRateHz, func([]received) bool { return g.pondBait(0) != "" && g.pondBait(1) != "" })
		if a, b := g.pondBait(0), g.pondBait(1); a != "corn" || b != "basic_bait" {
			t.Fatalf("seed %d: pond baits %q and %q, want corn and basic_bait", seed, a, b)
		}
		// Refused while the cast is out: neither the player's bait nor the
		// pond's changes.
		mark := len(g.got[0])
		g.castBait(0, "basic_bait")
		g.tick()
		g.castBait(0, "worm")
		g.tick()
		if rej := g.rejections(0, mark); len(rej) != 2 || rej[0] != ufjv1.CastRejected_REASON_ALREADY_FISHING || rej[1] != ufjv1.CastRejected_REASON_ALREADY_FISHING {
			t.Fatalf("seed %d: rejections %v", seed, rej)
		}
		if p := g.r.find(g.ids[0]); p.castBaitID != "corn" || g.pondBait(0) != "corn" {
			t.Fatalf("seed %d: a refused CastRequest changed the bait: %q, pond %q", seed, p.castBaitID, g.pondBait(0))
		}
		// A resume in the middle of the cast keeps it.
		p := g.r.find(g.ids[0])
		peer := NewPeer(256)
		id, _, reason, ok := g.r.join(JoinRequest{ProtocolVersion: CurrentProtocolVersion, ZoneID: lakeID, UserID: p.userID, DisplayName: p.name}, peer)
		if !ok || id != g.ids[0] {
			t.Fatalf("seed %d: resume refused: %v", seed, reason)
		}
		g.collect()
		g.peers[0], g.seq[0] = peer, 0
		g.collect()
		if p := g.r.find(g.ids[0]); p.castBaitID != "corn" || g.pondBait(0) != "corn" {
			t.Fatalf("seed %d: the resume changed the bait: %q, pond %q", seed, p.castBaitID, g.pondBait(0))
		}
		// Wait for a bite, strike on the float and fight.
		g.tickUntil("bite", waitLimit, func(tick []received) bool { return findBite(tick, g.ids[0]) != nil })
		hooked := false
		for g.state(0, 0) != nil && g.state(0, 0).GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_BITING {
			if reactiveStrike(g.state(0, 0)) {
				g.fish(0, FishCommand{Kind: FishStrike})
				g.tick()
				hooked = g.state(0, 0) != nil && g.state(0, 0).GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_FIGHTING
				break
			}
			g.tick()
		}
		if !hooked {
			continue
		}
		res := g.fight(0, planCareful)
		// Refused right after the result (too soon): the record already
		// has its bait, and the player's bait stays the last cast's.
		mark = len(g.got[0])
		g.castBait(0, "basic_bait")
		g.tick()
		if rej := g.rejections(0, mark); len(rej) != 1 || rej[0] != ufjv1.CastRejected_REASON_TOO_SOON {
			t.Fatalf("seed %d: rejections after the result %v", seed, rej)
		}
		if p := g.r.find(g.ids[0]); p.castBaitID != "corn" {
			t.Fatalf("seed %d: a refused CastRequest after the result changed the bait to %q", seed, p.castBaitID)
		}
		if res.GetOutcome() != ufjv1.FishingResult_OUTCOME_LANDED {
			continue
		}
		var mine []string
		for _, rec := range sink.recs {
			if rec.UserID == p.userID {
				mine = append(mine, rec.BaitID)
				if rec.CatchID == uuid.Nil || rec.SpeciesID != res.GetSpeciesId() || rec.Method != "float" || rec.HookID != data.Gear.HookID {
					t.Fatalf("seed %d: record %+v", seed, rec)
				}
			}
		}
		if len(mine) != 1 || mine[0] != "corn" {
			t.Fatalf("seed %d: catch records of the corn angler have baits %v, want [corn]", seed, mine)
		}
		t.Logf("seed %d: landed a %s of %d g on corn after a resume; record bait %q", seed, res.GetSpeciesId(), res.GetWeightG(), mine[0])
		return
	}
	t.Fatal("no seed in 40 landed a fish on corn")
}

// TB9: a golden trace of the bait-probe fixture: two scripted players fish
// the lake as in TestFloatGoldenRoom, one with the default bait (bait_id
// empty or basic_bait), one with corn. It shows that a room with corn in it
// stays deterministic run after run, and catches any later change of how
// corn fishes.
//
// Regenerated on 2026-12-14 for the fish shown on the water (PLAN.md
// section 16, "Fight ở nước hẹp (Phase 6)"; fishing/fishview.go): View
// now shows the water point nearest to origin + D·(sin, cos)(yaw + Phi)
// when that point is on land. The total before it,
// 5219f662b73fc2ad0236e81999bfb05646b785460b41a84cfe04eaa2ab0af1da (HEAD 50c1cbc),
// was checked to be reproduced exactly by putting the raw point back in View
// (v.FishX, v.FishZ = a.rawFish()); a field-by-field comparison of the full
// traces showed that only fish_x/fish_z changed, only on the 2268 of 32621 FIGHTING
// states whose raw point was dry, and that every new point is water. The new
// total is 9a6666ce05fbd4823d236910d90efa12d511b5b9651f2fda0a4124c0ed1607e2.
//
// Regenerated on 2026-12-14 for rule P4 of the fish AI (a refused step turns
// the fish around instead of drawing a new heading: pond.go, roam;
// docs/content/fish-ai/phase-3-fish-ai.md). The script of this golden did
// not change (haulKeep 0): with P4 as before the test reproduces the previous
// total 9a6666ce05fbd4823d236910d90efa12d511b5b9651f2fda0a4124c0ed1607e2
// exactly. The new total is
// f3386810fe297217c8d81dc8b763ecb3ec620c51c3fca59ccfaa0b3391db0395.
//
// Generate (only when a change of corn fishing is intended):
//
//	cd services/server && GEN_BAIT_GOLDEN=1 go test -count=1 ./internal/session -run TestBaitProbeGoldenRoom
const baitGoldenPath = "testdata/float-golden-room-bait-probe.json"

func baitProbeSpec(t *testing.T) roomGoldenSpec {
	return roomGoldenSpec{
		data:    baitProbeData(t),
		players: 2,
		bait: func(b *goldenBot) string {
			if b.i == 1 {
				return "corn"
			}
			return defaultBaits(b)
		},
		comment: "Golden trace of float fishing through a real room on the bait-probe fixture (TB9 of docs/content/equipment/species-baits.md section 12.3): " +
			"player 0 casts the default bait (bait_id empty or basic_bait), player 1 corn. First recorded 2026-12-12; " +
			"regenerated 2026-12-14 for the fish shown on the water (fishing/fishview.go), whose previous total 5219f662b73fc2ad0236e81999bfb05646b785460b41a84cfe04eaa2ab0af1da was reproduced exactly with the raw point in View; regenerated again 2026-12-14 for rule P4 (a refused step turns the fish around), whose previous total was reproduced exactly with P4 as before. " +
			"Do not regenerate to make a failure go away: a mismatch means fishing with corn (rule B1') changed.",
		regenerate: "cd services/server && GEN_BAIT_GOLDEN=1 go test -count=1 ./internal/session -run TestBaitProbeGoldenRoom",
	}
}

func TestBaitProbeGoldenRoom(t *testing.T) {
	got := runRoomGolden(t, baitProbeSpec(t))
	for _, want := range []string{
		"bait:", "bait:basic_bait", "bait:corn", "bite", "catch",
		"outcome:OUTCOME_LANDED", "outcome:OUTCOME_BAIT_STOLEN", "rejected:REASON_TOO_SOON", "rejected:REASON_INVALID_INPUT",
		"plan:0", "plan:1", "plan:2", "plan:3", "plan:4", "plan:5", "plan:6", "plan:7", "plan:8",
	} {
		found := false
		for _, c := range got.Coverage {
			found = found || c == want
		}
		if !found {
			t.Errorf("the bait golden never reached %s (reached %v)", want, got.Coverage)
		}
	}
	// Both players landed something with their own bait.
	baits := map[string]bool{}
	for _, line := range got.Samples {
		if strings.Contains(line, " catch ") {
			for _, b := range []string{`"corn"`, `"basic_bait"`} {
				if strings.Contains(line, b) {
					baits[b] = true
				}
			}
		}
	}
	if !baits[`"corn"`] || !baits[`"basic_bait"`] {
		t.Errorf("seed 1 catch records carry baits %v, want both corn and basic_bait", baits)
	}
	// The same run twice gives the same trace.
	if again := runRoomGolden(t, baitProbeSpec(t)); again.Total != got.Total {
		t.Fatalf("two runs differ: %s, then %s", got.Total, again.Total)
	}

	if os.Getenv("GEN_BAIT_GOLDEN") == "1" {
		raw, err := json.MarshalIndent(got, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(baitGoldenPath, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s: total %s", baitGoldenPath, got.Total)
		return
	}
	raw, err := os.ReadFile(baitGoldenPath)
	if err != nil {
		t.Fatalf("read %s: %v (generate with GEN_BAIT_GOLDEN=1)", baitGoldenPath, err)
	}
	var want roomGoldenFile
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("parse %s: %v", baitGoldenPath, err)
	}
	if got.Total != want.Total || want.Seeds != roomGoldenSeeds || want.Ticks != roomGoldenTicks {
		t.Errorf("total sha256 %s, golden %s", got.Total, want.Total)
		for i := range got.PerSeed {
			if i < len(want.PerSeed) && got.PerSeed[i].SHA256 != want.PerSeed[i].SHA256 {
				t.Errorf("seed %d: %d lines (golden %d), outcomes %v (golden %v)", got.PerSeed[i].Seed, got.PerSeed[i].Lines, want.PerSeed[i].Lines, got.PerSeed[i].Outcomes, want.PerSeed[i].Outcomes)
			}
		}
		t.Error("if the change is intended and reviewed, regenerate: " + want.Regenerate)
	}
}

// The default bait of a new player, before any cast, is the zone's first.
func TestNewPlayerHasTheDefaultBait(t *testing.T) {
	g := newRigData(t, baitProbeData(t), 1, 1)
	if p := g.r.find(g.ids[0]); p.castBaitID != "basic_bait" || p.castBait != 0 {
		t.Fatalf("new player bait %q (%d)", p.castBaitID, p.castBait)
	}
}

// The bait lines of the server log (for the bait playtest, P-B1): on a zone
// with more than one bait every accepted cast and every bite is logged with
// the bait and, for a bite, the species; on the real lake (one bait) neither
// line is written.
func TestBaitLogLines(t *testing.T) {
	for _, c := range []struct {
		name  string
		data  *gamedata.Data
		baits []string
		logs  bool
	}{
		{"real data", loadData(t), []string{"", "basic_bait"}, false},
		{"bait-probe", baitProbeData(t), []string{"corn", ""}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := newRigData(t, c.data, 300, len(c.baits))
			var out strings.Builder
			g.r.logger = slog.New(slog.NewTextHandler(&out, nil)).With("zone", lakeID)
			for i, b := range c.baits {
				g.castBait(i, b)
			}
			g.tick()
			var biter int = -1
			g.tickUntil("bite", waitLimit, func(tick []received) bool {
				for i := range c.baits {
					if findBite(tick, g.ids[i]) != nil {
						biter = i
						return true
					}
				}
				return false
			})
			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			var casts, bites []string
			for _, l := range lines {
				switch {
				case strings.Contains(l, `msg="cast accepted"`):
					casts = append(casts, l)
				case strings.Contains(l, "msg=bite "):
					bites = append(bites, l)
				}
			}
			if !c.logs {
				if len(casts)+len(bites) != 0 {
					t.Fatalf("a one-bait zone logged bait lines:\n%s", out.String())
				}
				return
			}
			if len(casts) != len(c.baits) || len(bites) != 1 {
				t.Fatalf("%d cast lines, %d bite lines; log:\n%s", len(casts), len(bites), out.String())
			}
			for i, b := range c.baits {
				want := b
				if want == "" {
					want = "basic_bait"
				}
				if !strings.Contains(casts[i], " bait_id="+want+" ") || !strings.Contains(casts[i], " method=float ") {
					t.Fatalf("cast line %d: %s", i, casts[i])
				}
			}
			p := g.r.find(g.ids[biter])
			for _, want := range []string{"zone=" + lakeID, " player_id=" + strconv.Itoa(int(p.id)) + " ", " user_id=" + p.userID.String(), " bait_id=" + p.castBaitID + " "} {
				if !strings.Contains(bites[0], want) {
					t.Fatalf("bite line lacks %q: %s", want, bites[0])
				}
			}
			species := ""
			if _, rest, ok := strings.Cut(bites[0], " species="); ok {
				species, _, _ = strings.Cut(rest, " ")
			}
			if c.data.SpeciesByID(species) == nil {
				t.Fatalf("bite line has species %q: %s", species, bites[0])
			}
			t.Logf("%s", bites[0])
		})
	}
}
