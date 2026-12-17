package session

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"math"
	"os"
	"sort"
	"strconv"
	"testing"

	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
)

// TestFloatGoldenRoom is the session half of the M0 evidence of
// docs/design/phase-6-bottom-fishing.md (section 7 step 0): a golden trace
// of float fishing through a real room (no network, no database), first
// recorded from the code as it was before bottom fishing was added.
//
// Regenerated on 2026-12-12 for rule P8 of the fish AI, the shared water
// (docs/content/fish-ai/crowding.md): three anglers in one lake share water,
// so P8 changes their fish. The total before it,
// c81fd49c8149f3508f81426fe4e24f64a87856524e62d2c446eaed983990c4bb, was
// checked to be reproduced exactly with P8 switched off; the new total is
// 6a6026b0a99dd923f5055c241b67d12e8d9221feff7e4c7c81e7f3b307df80cc.
//
// Regenerated on 2026-12-14 for the fish shown on the water (PLAN.md
// section 16, "Fight ở nước hẹp (Phase 6)"; fishing/fishview.go): View
// now shows the water point nearest to origin + D·(sin, cos)(yaw + Phi)
// when that point is on land. The total before it,
// 6a6026b0a99dd923f5055c241b67d12e8d9221feff7e4c7c81e7f3b307df80cc (HEAD 50c1cbc),
// was checked to be reproduced exactly by putting the raw point back in View
// (v.FishX, v.FishZ = a.rawFish()); a field-by-field comparison of the full
// traces showed that only fish_x/fish_z changed, only on the 3865 of 42005 FIGHTING
// states whose raw point was dry, and that every new point is water. The new
// total is a314a97cba743d726e422a6b8eff03afbe36151e944829da78f7ae9ad020c508.
//
// Regenerated on 2026-12-14 for rule P4 of the fish AI: a refused step now
// turns the fish around instead of drawing a new heading (pond.go, roam;
// docs/content/fish-ai/phase-3-fish-ai.md), which takes one draw less from
// the pond's stream, so every room diverges. With P4 the script no longer
// broke a line in any of the six rooms (it had in one): a haul bot of this
// golden now keeps hauling for up to two more casts while its room has not
// broken a line (roomGoldenSpec.haulKeep; five rooms of six break one, three
// with P4 as before), and
// the coverage list requires every plan and OUTCOME_BAIT_STOLEN so that a
// change of the script cannot starve one unnoticed. With that script change
// alone (P4 as before) the total is
// 6832d48e5a1ec5fcb49e9a31611efbc47fbda661443c44363cd8e212554cb546; with P4
// as well it is 3e95b60ff6976e62290073a037505154a4f584582db8173a78de49e20623689e.
//
// Three scripted players fish the same lake, with the shared fish AI, for a
// fixed number of ticks per seed. Each tick records what reaches the wire
// about float fishing: every FishingState of the snapshot (and the player
// positions), BiteSignal, FishingResult, PlayerLeft, every CastRejected and
// SurfaceSign each player receives, and every catch record the room hands
// its sink. Only fields that exist today are recorded, in a fixed order with
// exact floats, then hashed.
//
// Regenerate (only when a change of float behaviour is intended):
//
//	cd services/server && GEN_FLOAT_GOLDEN=1 go test -count=1 ./internal/session -run TestFloatGoldenRoom
const (
	roomGoldenPath = "testdata/float-golden-room.json"
	// roomGoldenSeeds rooms; the anglers of room s get streams 1000*s+1..3,
	// the pond 1000*s.
	roomGoldenSeeds   = 6
	roomGoldenTicks   = 300 * TickRateHz
	roomGoldenPlayers = 3
)

type roomGoldenSeed struct {
	Seed     uint32         `json:"seed"`
	Lines    int            `json:"lines"`
	SHA256   string         `json:"sha256"`
	Outcomes map[string]int `json:"outcomes"`
	// rawSHA256 hashes every frame every peer received, in order, byte
	// for byte (not in the file: playtest_test compares two runs with it).
	rawSHA256 string
}

type roomGoldenFile struct {
	Comment    string           `json:"comment"`
	Regenerate string           `json:"regenerate"`
	Seeds      int              `json:"seeds"`
	Ticks      int              `json:"ticks"`
	Total      string           `json:"total"`
	Coverage   []string         `json:"coverage"`
	PerSeed    []roomGoldenSeed `json:"perSeed"`
	// Samples: the event lines (everything but snapshots) of the first seed.
	Samples []string `json:"samples"`
}

type goldenPlan int

const (
	rpCareful goldenPlan = iota
	rpEarly
	rpHaul
	rpNoStrike
	rpRetrieveWaiting
	rpLate
	rpSlack
	rpFrozen
	rpRetrieveBite
	rpCount
)

// goldenBot is one scripted player. It sees only what a client sees: the
// snapshots, its results and its rejections.
type goldenBot struct {
	i       int
	cycle   int
	plan    goldenPlan
	idle    int // ticks since the player was last seen idle-started
	rest    int
	reeling bool
	// silent: no PlayerMove this tick (the fight freezes after the lease).
	silent bool
	// silentLeft counts the ticks of silence still to come; froze marks
	// the cast whose fight has been frozen already.
	silentLeft int
	froze      bool
	// trig, leaned: what the float has shown in this bite (rpLate).
	trig, leaned bool
	left         bool
	haulKept     int // extra haul casts in a row (roomGoldenSpec.haulKeep)
	in           *fishing.RNG
}

type roomRecorder struct {
	t *testing.T
	// bait is the bait id of bot b's next CastRequest.
	bait     func(b *goldenBot) string
	haulKeep int // roomGoldenSpec.haulKeep
	g        *rig
	sink     *fakeSink
	sunk     int
	h        hash.Hash
	buf      []byte
	lines    int
	keep     bool
	samples  []string
	cover    map[string]int
	outcomes map[string]int
	seen     []int // per player, frames of g.got already recorded
	userIdx  map[string]int
	// fightTicks: phase_ticks of each fight in the previous snapshot.
	fightTicks map[uint32]uint32
}

func (r *roomRecorder) f32(v float32) {
	r.buf = strconv.AppendFloat(r.buf, float64(v), 'g', -1, 32)
	r.buf = append(r.buf, ' ')
}

func (r *roomRecorder) u(v uint64) {
	r.buf = strconv.AppendUint(r.buf, v, 10)
	r.buf = append(r.buf, ' ')
}

func (r *roomRecorder) b(v bool) {
	if v {
		r.buf = append(r.buf, "1 "...)
	} else {
		r.buf = append(r.buf, "0 "...)
	}
}

func (r *roomRecorder) s(v string) {
	r.buf = strconv.AppendQuote(r.buf, v)
	r.buf = append(r.buf, ' ')
}

func (r *roomRecorder) flush(sample bool) {
	r.buf = append(r.buf, '\n')
	r.h.Write(r.buf)
	if sample && r.keep {
		r.samples = append(r.samples, string(r.buf[:len(r.buf)-1]))
	}
	r.lines++
	r.buf = r.buf[:0]
}

func (r *roomRecorder) head(tick uint64, viewer int, what string) {
	r.u(tick)
	r.u(uint64(viewer))
	r.buf = append(r.buf, what...)
	r.buf = append(r.buf, ' ')
}

// fishingState writes every FishingState field that exists for float
// fishing, in a fixed order.
func (r *roomRecorder) fishingState(fs *ufjv1.FishingState) {
	r.u(uint64(fs.GetPlayerId()))
	r.u(uint64(fs.GetPhase()))
	r.u(uint64(fs.GetPhaseTicks()))
	r.f32(fs.GetFloatX())
	r.f32(fs.GetFloatZ())
	r.f32(fs.GetDragN())
	r.b(fs.GetReeling())
	r.f32(fs.GetFishX())
	r.f32(fs.GetFishZ())
	r.f32(fs.GetTensionN())
	r.f32(fs.GetBreakN())
	r.f32(fs.GetLineOutM())
	r.f32(fs.GetSpoolCapacityM())
	r.f32(fs.GetSlipSpeedMs())
	r.f32(fs.GetReelSpeedMs())
	r.b(fs.GetWearing())
	r.b(fs.GetExhausted())
	r.b(fs.GetThrashing())
	r.f32(fs.GetFloatDy())
	r.f32(fs.GetFloatDx())
	r.f32(fs.GetFloatTilt())
}

// record writes what every player received in the tick just run and the
// catch records submitted in it.
func (r *roomRecorder) record() {
	for i := range r.g.peers {
		for _, m := range r.g.got[i][r.seen[i]:] {
			msg := m.msg
			switch {
			case msg.GetSnapshot() != nil && i == 0:
				snap := msg.GetSnapshot()
				r.head(m.tick, i, "snap")
				r.u(snap.GetServerTick())
				for _, p := range snap.GetPlayers() {
					r.u(uint64(p.GetPlayerId()))
					r.f32(p.GetX())
					r.f32(p.GetZ())
				}
				r.buf = append(r.buf, "| "...)
				for _, fs := range snap.GetFishing() {
					r.fishingState(fs)
					r.buf = append(r.buf, "; "...)
					r.cover["phase:"+fs.GetPhase().String()]++
					if fs.GetPhase() == ufjv1.FishingPhase_FISHING_PHASE_FIGHTING {
						if last, ok := r.fightTicks[fs.GetPlayerId()]; ok && last == fs.GetPhaseTicks() {
							r.cover["fight:frozen"]++
						}
						r.fightTicks[fs.GetPlayerId()] = fs.GetPhaseTicks()
					} else {
						delete(r.fightTicks, fs.GetPlayerId())
					}
				}
				r.flush(false)
			case msg.GetBiteSignal() != nil && i == 0:
				b := msg.GetBiteSignal()
				r.head(m.tick, i, "bite")
				r.u(uint64(b.GetPlayerId()))
				r.u(b.GetStartTick())
				r.flush(true)
				r.cover["bite"]++
			case msg.GetFishingResult() != nil && i == 0:
				res := msg.GetFishingResult()
				r.head(m.tick, i, "result")
				r.u(uint64(res.GetPlayerId()))
				r.u(uint64(res.GetOutcome()))
				r.s(res.GetSpeciesId())
				r.u(uint64(res.GetWeightG()))
				r.u(uint64(res.GetBreakCause()))
				r.u(uint64(res.GetFightTicks()))
				r.s(res.GetWeightClass())
				r.flush(true)
				r.outcomes[res.GetOutcome().String()]++
				r.cover["outcome:"+res.GetOutcome().String()]++
			case msg.GetPlayerLeft() != nil && i == 0:
				r.head(m.tick, i, "left")
				r.u(uint64(msg.GetPlayerLeft().GetPlayerId()))
				r.flush(true)
			case msg.GetCastRejected() != nil:
				r.head(m.tick, i, "rejected")
				r.u(uint64(msg.GetCastRejected().GetReason()))
				r.flush(true)
				r.cover["rejected:"+msg.GetCastRejected().GetReason().String()]++
			case msg.GetSurfaceSign() != nil:
				sg := msg.GetSurfaceSign()
				r.head(m.tick, i, "sign")
				r.f32(sg.GetX())
				r.f32(sg.GetZ())
				r.u(uint64(sg.GetKind()))
				r.f32(sg.GetIntensity())
				r.u(sg.GetTick())
				r.flush(true)
				r.cover["sign:"+sg.GetKind().String()]++
			}
		}
		r.seen[i] = len(r.g.got[i])
	}
	for _, rec := range r.sink.recs[r.sunk:] {
		r.head(r.g.r.tick, 0, "catch")
		r.u(uint64(r.userIdx[rec.UserID.String()]))
		r.s(rec.SpeciesID)
		r.u(uint64(rec.WeightG))
		r.s(rec.BaitID)
		r.s(rec.RodID)
		r.s(rec.ReelID)
		r.s(rec.LineID)
		r.s(rec.HookID)
		r.s(rec.Method)
		r.s(rec.LocationID)
		r.u(uint64(rec.CaughtAt.UnixNano()))
		r.u(uint64(rec.SessionStartedAt.UnixNano()))
		r.flush(true)
		r.cover["catch"]++
	}
	r.sunk = len(r.sink.recs)
}

// method is the wire method of bot b's casts: on alternate cycles (and
// out of step between bots) a cast sends FISHING_METHOD_FLOAT, as a Phase 6
// client does, or leaves it UNSPECIFIED, as a client from before Phase 6
// did. Both must be float fishing, byte for byte the trace recorded before
// bottom fishing existed.
func (r *roomRecorder) method(b *goldenBot) ufjv1.FishingMethod {
	m := ufjv1.FishingMethod_FISHING_METHOD_UNSPECIFIED
	if (b.i+b.cycle)%2 == 1 {
		m = ufjv1.FishingMethod_FISHING_METHOD_FLOAT
	}
	r.cover["method:"+m.String()]++
	return m
}

// baitOf is the bait id of bot b's cast, counted in the coverage.
func (r *roomRecorder) baitOf(b *goldenBot) string {
	id := r.bait(b)
	r.cover["bait:"+id]++
	return id
}

// defaultBaits is the bait of the float golden's casts: on alternate pairs
// of cycles (and out of step between bots) a cast leaves bait_id empty, as
// every client before the bait probe did, or names the default bait. Both
// are the default bait, byte for byte the trace recorded before baits
// existed (TB8 of docs/content/equipment/species-baits.md section 12.3).
func defaultBaits(b *goldenBot) string {
	if (b.i+b.cycle/2)%2 == 1 {
		return "basic_bait"
	}
	return ""
}

// cast is rig.cast (yaw 0, half power) with bot b's method and bait.
func (r *roomRecorder) cast(b *goldenBot) {
	r.g.fish(b.i, FishCommand{Kind: FishCast, Yaw: 0, Power: 0.5, Method: r.method(b), BaitID: r.baitOf(b)})
}

// act queues bot b's messages for the coming tick.
func (r *roomRecorder) act(b *goldenBot) {
	g := r.g
	if b.left {
		return
	}
	b.silent = false
	fs := g.state(0, b.i)
	if fs == nil { // idle
		b.idle++
		switch {
		case b.idle == 1 && b.cycle > 0:
			r.cast(b) // TOO_SOON: the cooldown of the cast that just ended
		case b.idle == 34 && b.cycle%3 == 1:
			g.fish(b.i, FishCommand{Kind: FishCast, Yaw: math.Pi, Power: 1, Method: r.method(b), BaitID: r.baitOf(b)}) // TARGET_NOT_WATER
		case b.idle == 34 && b.cycle%3 == 2:
			g.fish(b.i, FishCommand{Kind: FishCast, Yaw: 0, Power: math.NaN(), Method: r.method(b), BaitID: r.baitOf(b)}) // INVALID_INPUT
		case b.idle == 36 && b.cycle%4 == 3:
			// A step, then a cast in the same tick: MOVING. The step
			// alternates direction so the player stays put over cycles.
			dir := 1.0
			if b.cycle%8 == 7 {
				dir = -1
			}
			g.move(b.i, dir, 0)
			r.cast(b)
			return
		case b.idle == 40:
			// A haul ends in a line break only with a fish strong enough
			// to pull past the breaking strength: a bot of a spec with
			// haulKeep keeps hauling for up to that many more casts while
			// its room has not broken a line.
			if b.plan == rpHaul && b.haulKept < r.haulKeep && r.outcomes[ufjv1.FishingResult_OUTCOME_LINE_BREAK.String()] == 0 {
				b.haulKept++
			} else {
				b.plan = goldenPlan((b.i*4 + b.cycle) % int(rpCount))
				b.haulKept = 0
			}
			b.rest, b.reeling, b.froze = 0, false, false
			yaw := -0.3 + 0.6*b.in.Float64()
			power := 0.2 + 0.7*b.in.Float64()
			g.fish(b.i, FishCommand{Kind: FishCast, Yaw: yaw, Power: power, Method: r.method(b), BaitID: r.baitOf(b)})
			if b.cycle%2 == 0 {
				// A ReelInput sent with the cast.
				g.fish(b.i, FishCommand{Kind: FishReel, Reeling: false, DragSteps: int32(b.in.Float64()*7) - 3})
			}
		case b.idle > 40 && b.idle%15 == 0:
			r.cast(b) // the aimed cast was refused: plain cast
		}
		g.move(b.i, 0, 0)
		return
	}
	if b.idle > 0 {
		b.idle = 0
		b.cycle++
		r.cover[fmt.Sprintf("plan:%d", b.plan)]++
	}
	pt := fs.GetPhaseTicks()
	switch fs.GetPhase() {
	case ufjv1.FishingPhase_FISHING_PHASE_CASTING:
		if pt == 5 && b.cycle%5 == 0 {
			r.cast(b) // ALREADY_FISHING
		}
	case ufjv1.FishingPhase_FISHING_PHASE_WAITING:
		if pt == 10 && b.cycle%2 == 1 {
			g.fish(b.i, FishCommand{Kind: FishReel, Reeling: true, DragSteps: 1})
		}
		if b.plan == rpRetrieveWaiting && pt == 60 {
			g.fish(b.i, FishCommand{Kind: FishRetrieve})
		}
	case ufjv1.FishingPhase_FISHING_PHASE_BITING:
		switch b.plan {
		case rpEarly:
			if pt == 0 {
				g.fish(b.i, FishCommand{Kind: FishStrike})
			}
		case rpNoStrike, rpRetrieveWaiting:
		case rpLate:
			// Strike once the float, having given its signal, is on its
			// way back to rest (as rig.strikeLate).
			if pt == 0 {
				b.trig, b.leaned = false, false
			}
			b.trig = b.trig || reactiveStrike(fs)
			b.leaned = b.leaned || fs.GetFloatTilt() >= 0.3
			if b.trig && ((b.leaned && fs.GetFloatTilt() < 0.25) || (!b.leaned && fs.GetFloatDy() > 0)) {
				g.fish(b.i, FishCommand{Kind: FishStrike})
				b.trig = false
				b.leaned = true
			}
		case rpRetrieveBite:
			if pt == 3 {
				g.fish(b.i, FishCommand{Kind: FishRetrieve})
			}
		default:
			if reactiveStrike(fs) {
				g.fish(b.i, FishCommand{Kind: FishStrike})
				if b.plan == rpFrozen {
					g.fish(b.i, FishCommand{Kind: FishRetrieve}) // strike wins
				}
			}
		}
	case ufjv1.FishingPhase_FISHING_PHASE_FIGHTING:
		want, drag := b.reeling, int32(0)
		switch {
		case b.plan == rpHaul:
			want, drag = true, maxDragSteps
		case b.plan == rpSlack && pt < 900:
			want, drag = false, -maxDragSteps
		default:
			if fs.GetWearing() {
				b.rest = TickRateHz / 3
			} else if b.rest > 0 {
				b.rest--
			}
			want = b.rest == 0
		}
		if want != b.reeling || (drag != 0 && pt < 10) {
			g.fish(b.i, FishCommand{Kind: FishReel, Reeling: want, DragSteps: drag})
			b.reeling = want
		}
		if b.plan == rpFrozen && pt == 30 && !b.froze {
			// No PlayerMove for longer than the presence lease (but less
			// than the away limit): the fight freezes, then resumes.
			b.froze, b.silentLeft = true, 40
		}
		if b.silentLeft > 0 {
			b.silentLeft--
			b.silent = true
		}
		if b.i == 2 && b.cycle >= 6 && pt == 40 {
			g.r.leave(g.ids[b.i], ReasonLeft) // ABANDONED, then PlayerLeft
			b.left = true
			r.cover["leave"]++
			return
		}
	}
	if !b.silent {
		g.move(b.i, 0, 0)
	}
}

// roomGoldenSpec is what a room golden runs: the game data, the number of
// scripted players and the bait each of them casts with.
type roomGoldenSpec struct {
	data    *gamedata.Data
	players int
	bait    func(b *goldenBot) string
	// haulKeep: how many casts in a row past its turn a bot keeps the haul
	// plan while its room has not broken a line (0: never).
	haulKeep   int
	comment    string
	regenerate string
	// onRoom, when set, runs once per seed after the players joined and
	// before the first tick; afterSeed after the last tick
	// (playtest_test.go turns the recorder on and checks its events).
	onRoom    func(seed uint32, g *rig)
	afterSeed func(seed uint32, g *rig)
}

// floatGoldenSpec is TestFloatGoldenRoom's: the game data of the tests
// (the real data unless -data.fixture), three players, the default bait.
func floatGoldenSpec(t *testing.T) roomGoldenSpec {
	return roomGoldenSpec{
		data:    loadData(t),
		players: roomGoldenPlayers,
		bait:    defaultBaits,
		// With rule P4 as fixed on 2026-12-14, one haul cast in nine broke
		// a line in none of the six rooms; up to two more casts reach it in
		// five rooms and every plan still runs (the coverage list of
		// TestFloatGoldenRoom fails if a later change starves one).
		haulKeep: 2,
		comment: "Golden trace of float fishing through a real room (M0 of docs/design/phase-6-bottom-fishing.md). " +
			"Recorded from the code before bottom fishing; regenerated 2026-12-12 for fish AI rule P8 (docs/content/fish-ai/crowding.md), " +
			"whose previous total c81fd49c8149f3508f81426fe4e24f64a87856524e62d2c446eaed983990c4bb was reproduced exactly with P8 switched off; " +
			"regenerated 2026-12-14 for the fish shown on the water (fishing/fishview.go), whose previous total 6a6026b0a99dd923f5055c241b67d12e8d9221feff7e4c7c81e7f3b307df80cc was reproduced exactly with the raw point in View; " +
			"regenerated again 2026-12-14 for fish AI rule P4 (a refused step turns the fish around) and haul bots that keep hauling up to two more casts until their room breaks a line " +
			"(script change alone: 6832d48e5a1ec5fcb49e9a31611efbc47fbda661443c44363cd8e212554cb546). " +
			"Do not regenerate to make a failure go away: a mismatch means float fishing changed.",
		regenerate: "cd services/server && GEN_FLOAT_GOLDEN=1 go test -count=1 ./internal/session -run TestFloatGoldenRoom",
	}
}

func runRoomGolden(t *testing.T, spec roomGoldenSpec) roomGoldenFile {
	data := spec.data
	seat, err := data.Fishing.SessionTicks(TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	out := roomGoldenFile{
		Comment:    spec.comment,
		Regenerate: spec.regenerate,
		Seeds:      roomGoldenSeeds,
		Ticks:      roomGoldenTicks,
	}
	total := sha256.New()
	cover := map[string]int{}
	for seed := uint32(1); seed <= roomGoldenSeeds; seed++ {
		g := newRigData(t, data, 1000*seed, spec.players)
		sink := &fakeSink{}
		g.r.catches, g.r.seat, g.r.gear = sink, seat, data.Gear
		rec := &roomRecorder{
			t: t, g: g, sink: sink, h: sha256.New(), keep: seed == 1, bait: spec.bait, haulKeep: spec.haulKeep,
			cover: cover, outcomes: map[string]int{}, seen: make([]int, spec.players),
			userIdx: map[string]int{}, fightTicks: map[uint32]uint32{},
		}
		bots := make([]*goldenBot, spec.players)
		for i := range bots {
			bots[i] = &goldenBot{i: i, in: fishing.NewRNG(seed*7919 + uint32(i))}
			rec.userIdx[g.r.find(g.ids[i]).userID.String()] = i
		}
		// The joins' welcome frames are not part of the trace.
		for i := range rec.seen {
			rec.seen[i] = len(g.got[i])
		}
		if spec.onRoom != nil {
			spec.onRoom(seed, g)
		}
		for n := 0; n < roomGoldenTicks; n++ {
			for _, b := range bots {
				rec.act(b)
			}
			g.r.step()
			g.collect()
			rec.record()
		}
		if spec.afterSeed != nil {
			spec.afterSeed(seed, g)
		}
		raw := sha256.New()
		for i := range g.got {
			fmt.Fprintf(raw, "peer %d\n", i)
			for _, m := range g.got[i] {
				fmt.Fprintf(raw, "%d %d\n", m.tick, len(m.raw))
				raw.Write(m.raw)
			}
		}
		sum := hex.EncodeToString(rec.h.Sum(nil))
		total.Write([]byte(sum))
		out.PerSeed = append(out.PerSeed, roomGoldenSeed{Seed: seed, Lines: rec.lines, SHA256: sum, Outcomes: rec.outcomes,
			rawSHA256: hex.EncodeToString(raw.Sum(nil))})
		if rec.keep {
			out.Samples = rec.samples
		}
	}
	out.Total = hex.EncodeToString(total.Sum(nil))
	for k := range cover {
		out.Coverage = append(out.Coverage, k)
	}
	sort.Strings(out.Coverage)
	return out
}

func TestFloatGoldenRoom(t *testing.T) {
	got := runRoomGolden(t, floatGoldenSpec(t))

	for _, want := range []string{
		"rejected:REASON_TOO_SOON", "rejected:REASON_TARGET_NOT_WATER", "rejected:REASON_INVALID_INPUT",
		"rejected:REASON_MOVING", "rejected:REASON_ALREADY_FISHING",
		"bite", "catch", "leave",
		"outcome:OUTCOME_LANDED", "outcome:OUTCOME_LINE_BREAK", "outcome:OUTCOME_MISS_EARLY", "outcome:OUTCOME_MISS_LATE", "outcome:OUTCOME_BAIT_STOLEN",
		"outcome:OUTCOME_RETRIEVED", "outcome:OUTCOME_ABANDONED",
		"phase:FISHING_PHASE_FIGHTING", "fight:frozen", "sign:KIND_SWIRL",
		"method:FISHING_METHOD_UNSPECIFIED", "method:FISHING_METHOD_FLOAT",
		"bait:", "bait:basic_bait",
		"plan:0", "plan:1", "plan:2", "plan:3", "plan:4", "plan:5", "plan:6", "plan:7", "plan:8",
	} {
		found := false
		for _, c := range got.Coverage {
			found = found || c == want
		}
		if !found {
			t.Errorf("the golden script never reached %s (reached %v)", want, got.Coverage)
		}
	}

	if os.Getenv("GEN_FLOAT_GOLDEN") == "1" {
		raw, err := json.MarshalIndent(got, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(roomGoldenPath, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s: total %s", roomGoldenPath, got.Total)
		return
	}

	raw, err := os.ReadFile(roomGoldenPath)
	if err != nil {
		t.Fatalf("read %s: %v (generate with GEN_FLOAT_GOLDEN=1)", roomGoldenPath, err)
	}
	var want roomGoldenFile
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatalf("parse %s: %v", roomGoldenPath, err)
	}
	if got.Total == want.Total && want.Seeds == roomGoldenSeeds && want.Ticks == roomGoldenTicks {
		return
	}
	t.Errorf("float fishing in the room no longer matches the golden trace (%s)", roomGoldenPath)
	t.Errorf("total sha256 %s, golden %s", got.Total, want.Total)
	for i := range got.PerSeed {
		if i < len(want.PerSeed) && got.PerSeed[i].SHA256 != want.PerSeed[i].SHA256 {
			g, w := got.PerSeed[i], want.PerSeed[i]
			t.Errorf("seed %d: %d lines (golden %d), outcomes %v (golden %v)", g.Seed, g.Lines, w.Lines, g.Outcomes, w.Outcomes)
		}
	}
	for j := 0; j < len(want.Samples) || j < len(got.Samples); j++ {
		var a, b string
		if j < len(got.Samples) {
			a = got.Samples[j]
		}
		if j < len(want.Samples) {
			b = want.Samples[j]
		}
		if a != b {
			t.Errorf("seed 1: first differing event line %d:\n  got    %s\n  golden %s", j, a, b)
			break
		}
	}
	t.Error("if the change of float behaviour is intended and reviewed, regenerate: " + want.Regenerate)
}
