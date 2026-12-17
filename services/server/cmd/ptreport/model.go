package main

import (
	"math"
	"slices"

	"github.com/ufj/server/internal/playtest"
)

// open is the end of a part that no mark ended.
const open = math.MaxInt64

// part is one p mark: a player's part of the script.
type part struct {
	who, login, uid, name, config string
	start, end                    int64 // end: the next p or e of the player, or open
	ended                         bool  // an e mark ended it
	files                         map[int]bool
	// enteredT is when the player entered the lake for this part: the
	// first join with resumed=false in the part, or, when the player was
	// already in the lake as p was typed, that earlier join (enteredEarly
	// set; enteredOutside when that join belongs to no part of the
	// player, i.e. p came late). 0 when unknown.
	enteredT       int64
	enteredEarly   bool
	enteredOutside bool
	casts          []*castRec
	// rejected are the refused casts of the part (cast_rejected).
	rejected []*event
	tracks   []*event
	// signs are the signs sent to the player during the part.
	signs    []*event
	fishSaid []int64
	notes    []playtest.Mark
	lastT    int64
}

// castRec is one accepted cast and what followed it.
type castRec struct {
	part *part
	// n is the cast's number in its part, from 1.
	n       int
	file    int
	sess    string
	pid     uint32
	castT   int64
	cast    playtest.CastData
	landedT int64
	landed  *playtest.FloatLandedData
	biteT   int64
	bite    *playtest.BiteData
	// strike is the strike judged in the bite (phase BITING); strikeAny the
	// first strike of the cast in a phase that acts (CASTING, WAITING,
	// BITING).
	strike    *playtest.StrikeData
	strikeAny *playtest.StrikeData
	resultT   int64
	result    *playtest.ResultData
	// guesses, "" when none.
	guessSignal, guessFight string
	header                  *playtest.Header
}

type castKey struct {
	file int
	sess string
	pid  uint32
	cast uint32
}

type pidKey struct {
	file int
	sess string
	pid  uint32
}

// outside counts an account's events that fall in none of its parts.
type outside struct {
	joins, casts int
	first, last  int64
}

func (o *outside) add(ev *event) {
	if ev.Ev == playtest.EvJoin {
		o.joins++
	} else {
		o.casts++
	}
	if o.first == 0 || ev.TMs < o.first {
		o.first = ev.TMs
	}
	o.last = max(o.last, ev.TMs)
}

// guessIssue is a guess mark the report could not give to exactly one cast.
type guessIssue struct {
	mark playtest.Mark
	// why: "none", "ambiguous" (several casts fit), "cast" (the #n given
	// does not exist), "twice" (the cast already had that guess).
	why        string
	candidates []*castRec
}

// model is the record cut into parts.
type model struct {
	in    *input
	parts []*part
	// species is every species id of the headers, in first-seen order.
	species []string
	// loginsNotFound: logins of p marks the database does not know.
	loginsNotFound map[string]bool
	// unmarkedUIDs: accounts with events and no p mark at all.
	unmarkedUIDs map[string]bool
	// beforeFirst, afterEnd, between: events of marked accounts outside
	// their parts: before the account's first p, after an e (until the next
	// p), and elsewhere.
	beforeFirst, afterEnd map[*part]*outside
	guessIssues           []guessIssue
	openCasts             int
	dropped               uint64
}

// partOf is the part of account uid at time t.
func (m *model) partOf(uid string, t int64) *part {
	var best *part
	for _, p := range m.parts {
		if p.uid != "" && p.uid == uid && p.start <= t && t < p.end && (best == nil || p.start > best.start) {
			best = p
		}
	}
	return best
}

// partOfWho is the part of player code who at the time of a mark. A mark
// typed in the same millisecond as the e that follows it (o then e on one
// paste) still belongs to the part; at a p it belongs to the new part.
func (m *model) partOfWho(who string, t int64) *part {
	var best *part
	for _, p := range m.parts {
		if p.who == who && p.start <= t && t <= p.end && (best == nil || p.start > best.start) {
			best = p
		}
	}
	return best
}

// build cuts the record into parts. uids maps the logins of the p marks to
// account ids.
func build(in *input, uids map[string]string, o options) *model {
	m := &model{in: in, loginsNotFound: map[string]bool{}, unmarkedUIDs: map[string]bool{},
		beforeFirst: map[*part]*outside{}, afterEnd: map[*part]*outside{}}
	for _, f := range in.files {
		for _, sp := range f.header.Species {
			if !slices.Contains(m.species, sp) {
				m.species = append(m.species, sp)
			}
		}
		m.dropped += f.dropped
	}

	marks := slices.Clone(in.marks)
	slices.SortStableFunc(marks, func(a, b playtest.Mark) int { return cmpInt(a.TMs, b.TMs) })
	for _, mk := range marks {
		if mk.Kind != playtest.MarkPart {
			continue
		}
		p := &part{who: mk.Who, login: mk.Login, uid: uids[mk.Login], name: mk.Part, config: mk.Config, start: mk.TMs, end: open, files: map[int]bool{}}
		if p.uid == "" {
			m.loginsNotFound[mk.Login] = true
		}
		m.parts = append(m.parts, p)
	}
	// A part ends at the player's next p or e.
	for _, p := range m.parts {
		for _, mk := range marks {
			if mk.Who == p.who && mk.TMs > p.start && (mk.Kind == playtest.MarkPart || mk.Kind == playtest.MarkEnd) {
				p.end, p.ended = mk.TMs, mk.Kind == playtest.MarkEnd
				break
			}
		}
	}
	marked := map[string][]*part{}
	for _, p := range m.parts {
		if p.uid != "" {
			marked[p.uid] = append(marked[p.uid], p)
		}
	}

	// Who a pid is, per file and session: from every event that carries
	// both.
	pidUID := map[pidKey]string{}
	for _, f := range in.files {
		for _, ev := range f.events {
			if ev.UID != "" && ev.PID != 0 {
				pidUID[pidKey{ev.file, ev.Sess, ev.PID}] = ev.UID
			}
		}
	}

	casts := map[castKey]*castRec{}
	for fi, f := range in.files {
		for _, ev := range f.events {
			key := castKey{ev.file, ev.Sess, ev.PID, ev.Cast}
			if sd, ok := ev.d.(playtest.SignData); ok {
				for _, pid := range sd.To {
					if p := m.partOf(pidUID[pidKey{ev.file, ev.Sess, pid}], ev.TMs); p != nil {
						p.signs = append(p.signs, ev)
					}
				}
				continue
			}
			if ev.UID == "" {
				continue
			}
			p := m.partOf(ev.UID, ev.TMs)
			if p != nil {
				p.files[fi] = true
				p.lastT = max(p.lastT, ev.TMs)
			} else if ev.Ev == playtest.EvJoin || ev.Ev == playtest.EvCast || ev.Ev == playtest.EvCastRejected {
				m.noteOutside(marked[ev.UID], ev)
			}
			switch d := ev.d.(type) {
			case playtest.JoinData:
				if p != nil && !d.Resumed && p.enteredT == 0 {
					p.enteredT = ev.TMs
				}
			case playtest.TrackData:
				if p != nil {
					p.tracks = append(p.tracks, ev)
				}
			case playtest.CastRejectedData:
				if p != nil {
					p.rejected = append(p.rejected, ev)
				}
			case playtest.CastData:
				if p == nil {
					continue
				}
				c := &castRec{part: p, n: len(p.casts) + 1, file: fi, sess: ev.Sess, pid: ev.PID, castT: ev.TMs, cast: d, header: &f.header}
				casts[key] = c
				p.casts = append(p.casts, c)
			case playtest.FloatLandedData:
				if c := casts[key]; c != nil && c.landed == nil {
					c.landedT, c.landed = ev.TMs, &d
				}
			case playtest.BiteData:
				if c := casts[key]; c != nil && c.bite == nil {
					c.biteT, c.bite = ev.TMs, &d
				}
			case playtest.StrikeData:
				c := casts[key]
				if c == nil || c.result != nil {
					continue
				}
				switch d.Phase {
				case "CASTING", "WAITING", "BITING":
					if c.strikeAny == nil {
						c.strikeAny = &d
					}
					if d.Phase == "BITING" && c.strike == nil {
						c.strike = &d
					}
				}
			case playtest.ResultData:
				if c := casts[key]; c != nil && c.result == nil {
					c.resultT, c.result = ev.TMs, &d
				}
			}
		}
	}
	for _, p := range m.parts {
		m.enteredBefore(p)
		for _, c := range p.casts {
			if c.result == nil {
				m.openCasts++
			}
		}
	}

	// Marks that belong to a player's part.
	for _, mk := range marks {
		switch mk.Kind {
		case playtest.MarkFishSaid:
			if p := m.partOfWho(mk.Who, mk.TMs); p != nil {
				p.fishSaid = append(p.fishSaid, mk.TMs)
			}
		case playtest.MarkRemark, playtest.MarkHint, playtest.MarkNote:
			if p := m.partOfWho(mk.Who, mk.TMs); p != nil {
				p.notes = append(p.notes, mk)
			}
		case playtest.MarkGuessSignal, playtest.MarkGuessFight:
			m.attribute(mk, o)
		}
	}
	return m
}

// noteOutside files an event of an account that is in none of its parts.
func (m *model) noteOutside(parts []*part, ev *event) {
	if len(parts) == 0 {
		m.unmarkedUIDs[ev.UID] = true
		return
	}
	// The latest part that started before the event.
	var prev *part
	for _, p := range parts {
		if p.start <= ev.TMs && (prev == nil || p.start > prev.start) {
			prev = p
		}
	}
	var bucket map[*part]*outside
	var key *part
	switch {
	case prev == nil:
		// Before the account's first p: filed under that part.
		key = parts[0]
		for _, p := range parts {
			if p.start < key.start {
				key = p
			}
		}
		bucket = m.beforeFirst
	default:
		key, bucket = prev, m.afterEnd
	}
	if bucket[key] == nil {
		bucket[key] = &outside{}
	}
	bucket[key].add(ev)
}

// enteredBefore handles a player already in the lake when p was typed:
// the latest join (resumed=false) of the account before the mark, in a
// server run still going at the mark, not followed by a removal before it.
func (m *model) enteredBefore(p *part) {
	if p.uid == "" {
		return
	}
	var join *event
	for _, f := range m.in.files {
		if f.lastT < p.start {
			continue
		}
		for _, ev := range f.events {
			if ev.UID != p.uid || ev.TMs > p.start {
				continue
			}
			switch d := ev.d.(type) {
			case playtest.JoinData:
				if !d.Resumed {
					join = ev
				}
			case playtest.LeaveData:
				if d.Removed {
					join = nil
				}
			}
		}
	}
	if join == nil {
		return
	}
	p.enteredT, p.enteredEarly = join.TMs, true
	p.enteredOutside = m.partOf(p.uid, join.TMs) == nil
}

// attribute gives a guess mark to one cast of its player.
//
//   - With a cast number: cast n of the part the mark names
//     (G <species> B1-C#2: the player's latest part B1-C started before the
//     mark, ended or not), or of the player's part at the mark (#2).
//   - g: the casts whose bite started at most o.guessSignalS before the
//     mark (and not after it). One fits: that one. Several: ambiguous.
//   - G: the casts with a bite that started before the mark and that ended
//     at most o.guessFightS before it (or not yet); when several fit,
//     casts that already have a G are passed over (unless all have one).
//     One fits: that one. Several: the one fish
//     that was fought (hooked: LANDED, LINE_BREAK, HOOK_LOST), since G is
//     the guess after the fight; with no fought one, or more than one,
//     the mark is ambiguous.
func (m *model) attribute(mk playtest.Mark, o options) {
	var playerCasts []*castRec
	for _, p := range m.parts {
		if p.who == mk.Who {
			playerCasts = append(playerCasts, p.casts...)
		}
	}
	slices.SortStableFunc(playerCasts, func(a, b *castRec) int { return cmpInt(a.castT, b.castT) })
	var pick *castRec
	switch {
	case mk.Cast > 0:
		var p *part
		if mk.Part != "" {
			for _, q := range m.parts {
				if q.who == mk.Who && q.name == mk.Part && q.start <= mk.TMs && (p == nil || q.start > p.start) {
					p = q
				}
			}
		} else {
			p = m.partOfWho(mk.Who, mk.TMs)
		}
		if p == nil || mk.Cast > len(p.casts) {
			m.guessIssues = append(m.guessIssues, guessIssue{mark: mk, why: "cast"})
			return
		}
		pick = p.casts[mk.Cast-1]
	case mk.Kind == playtest.MarkGuessSignal:
		var fit []*castRec
		for _, c := range playerCasts {
			if c.bite != nil && c.biteT <= mk.TMs && float64(mk.TMs-c.biteT) <= o.guessSignalS*1000 {
				fit = append(fit, c)
			}
		}
		switch len(fit) {
		case 0:
			m.guessIssues = append(m.guessIssues, guessIssue{mark: mk, why: "none"})
			return
		case 1:
			pick = fit[0]
		default:
			m.guessIssues = append(m.guessIssues, guessIssue{mark: mk, why: "ambiguous", candidates: fit})
			return
		}
	default:
		var fit, fresh, fought []*castRec
		for _, c := range playerCasts {
			if c.bite == nil || c.biteT > mk.TMs {
				continue
			}
			if c.result != nil && (c.resultT > mk.TMs || float64(mk.TMs-c.resultT) > o.guessFightS*1000) {
				continue
			}
			fit = append(fit, c)
			if c.guessFight == "" {
				fresh = append(fresh, c)
			}
		}
		if len(fit) > 1 && len(fresh) > 0 {
			fit = fresh
		}
		for _, c := range fit {
			if c.result != nil && isHit(c.result.Outcome) {
				fought = append(fought, c)
			}
		}
		switch {
		case len(fit) == 0:
			m.guessIssues = append(m.guessIssues, guessIssue{mark: mk, why: "none"})
			return
		case len(fit) == 1:
			pick = fit[0]
		case len(fought) == 1:
			pick = fought[0]
		default:
			m.guessIssues = append(m.guessIssues, guessIssue{mark: mk, why: "ambiguous", candidates: fit})
			return
		}
	}
	slot := &pick.guessSignal
	if mk.Kind == playtest.MarkGuessFight {
		slot = &pick.guessFight
	}
	if *slot != "" {
		m.guessIssues = append(m.guessIssues, guessIssue{mark: mk, why: "twice", candidates: []*castRec{pick}})
	}
	*slot = mk.Species
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// Outcome groups.
func isHit(o string) bool  { return o == "LANDED" || o == "LINE_BREAK" || o == "HOOK_LOST" }
func isMiss(o string) bool { return o == "MISS_EARLY" || o == "MISS_LATE" }

// periodOf names the period of a day fraction from the header's clock.
func periodOf(h *playtest.Header, frac float64) string {
	if frac < 0 || h == nil || len(h.Clock.Periods) == 0 {
		return "?"
	}
	id := h.Clock.Periods[0].ID
	for _, p := range h.Clock.Periods {
		if p.StartFrac <= frac {
			id = p.ID
		}
	}
	return id
}

// strikeClass is where a strike in the bite fell against the window.
func strikeClass(c *castRec) string {
	if c.strike == nil || c.strike.BiteTS == nil || c.bite == nil {
		return ""
	}
	t, b := *c.strike.BiteTS, c.bite
	switch {
	case t < b.WinStartS:
		return "sớm"
	case t <= b.WinEndS:
		return "trong cửa sổ"
	case t <= b.WinEndS+c.header.StrikeGraceS:
		return "ân hạn"
	}
	return "muộn"
}

// Classes of a snakehead strike by the plunge's own phases.
const (
	plungeNone   = "không giật"
	plungeBefore = "trước khi chìm"
	plungeUnder  = "lúc chìm"
	plungeAfter  = "sau khi nổi lại"
	plungeLate   = "muộn"
)

// plungeClass places a strike in a plunge bite: before the float went
// under (the lead-in), while it was under (from the plunge to the window
// start, when it is back up), after it came back up (window and grace),
// or late. Without the plunge start in the record (an older server) a
// strike before the window counts as under.
func plungeClass(c *castRec) string {
	if c.strike == nil || c.strike.BiteTS == nil || c.bite == nil {
		return plungeNone
	}
	t, b := *c.strike.BiteTS, c.bite
	switch {
	case b.SignalS != nil && t < *b.SignalS:
		return plungeBefore
	case t < b.WinStartS:
		return plungeUnder
	case t <= b.WinEndS+c.header.StrikeGraceS:
		return plungeAfter
	}
	return plungeLate
}

// strikeAfterWindowMs is strike time minus window start, ms; ok false
// without a strike in a bite.
func strikeAfterWindowMs(c *castRec) (float64, bool) {
	if c.strike == nil || c.strike.BiteTS == nil || c.bite == nil {
		return 0, false
	}
	return (*c.strike.BiteTS - c.bite.WinStartS) * 1000, true
}

// waitS is the time from the float landing to the bite; ok false for a
// cast without a bite (bite-logger.js waitS, PLAN.md 2.6).
func waitS(c *castRec) (float64, bool) {
	if c.landed == nil || c.bite == nil {
		return 0, false
	}
	return float64(c.biteT-c.landedT) / 1000, true
}

// struckEmpty: the player struck with no bite (in the air or on the
// water); the cast ended as RETRIEVED because of it.
func struckEmpty(c *castRec) bool {
	return c.bite == nil && c.strikeAny != nil && c.strikeAny.Phase != "BITING"
}

// retrieveS is the time from the float landing to reeling in, for a cast
// the player wound in with no bite and no strike; ok false otherwise.
func retrieveS(c *castRec) (float64, bool) {
	if c.landed == nil || c.bite != nil || c.result == nil || c.result.Outcome != "RETRIEVED" || c.strikeAny != nil {
		return 0, false
	}
	return float64(c.resultT-c.landedT) / 1000, true
}

// speciesOf is the fish of a cast as the server knew it: the bite's.
func speciesOf(c *castRec) string {
	if c.bite != nil {
		return c.bite.Species
	}
	if c.result != nil {
		return c.result.Species
	}
	return ""
}

// firstAttempt is the first cast of the part, refused ones included: its
// time and whether it was accepted ("" ) or the refusal reason.
func firstAttempt(p *part) (t int64, refused string) {
	if len(p.casts) > 0 {
		t = p.casts[0].castT
	}
	for _, ev := range p.rejected {
		if t == 0 || ev.TMs < t {
			t, refused = ev.TMs, ev.d.(playtest.CastRejectedData).Reason
		}
	}
	return t, refused
}

// firstLanded is the time of the part's first LANDED, 0 when none.
func firstLanded(p *part) int64 {
	for _, c := range p.casts {
		if c.result != nil && c.result.Outcome == "LANDED" {
			return c.resultT
		}
	}
	return 0
}

// chain is one chain of casts counted as CROWD and P8 do
// (docs/content/fish-ai/crowding.md, internal/fish/crowd_measure_test.go):
// from the landing that starts it (the part's first cast that landed, or
// the first after a cast with a bite) to the next bite, across any recasts
// in between. A chain still running when the part ends is open, its
// length up to the part's end. idleS is the time inside the chain with no
// float in the water (from a reel-in to the next landing), maxGapS the
// longest such gap.
type chain struct {
	waitS, idleS, maxGapS float64
	open                  bool
}

func chains(p *part) []chain {
	var out []chain
	start, lastEnd := int64(-1), int64(-1)
	var cur chain
	for _, c := range p.casts {
		if c.landed == nil {
			continue
		}
		if start < 0 {
			start, cur = c.landedT, chain{}
		} else if lastEnd >= 0 && c.landedT > lastEnd {
			gap := float64(c.landedT-lastEnd) / 1000
			cur.idleS += gap
			cur.maxGapS = max(cur.maxGapS, gap)
		}
		if c.bite != nil {
			cur.waitS = float64(c.biteT-start) / 1000
			out = append(out, cur)
			start, lastEnd = -1, -1
			continue
		}
		lastEnd = -1
		if c.result != nil {
			lastEnd = c.resultT
		}
	}
	if start >= 0 {
		cur.waitS, cur.open = float64(partEnd(p)-start)/1000, true
		if lastEnd >= 0 && partEnd(p) > lastEnd {
			gap := float64(partEnd(p)-lastEnd) / 1000
			cur.idleS += gap
			cur.maxGapS = max(cur.maxGapS, gap)
		}
		out = append(out, cur)
	}
	return out
}

// signsBefore counts, by kind, the signs sent to the player between the
// float landing and the bite of c.
func signsBefore(c *castRec) map[string]int {
	if c.landed == nil || c.bite == nil {
		return nil
	}
	out := map[string]int{}
	for _, ev := range c.part.signs {
		if ev.file == c.file && ev.TMs >= c.landedT && ev.TMs <= c.biteT {
			out[ev.d.(playtest.SignData).Kind]++
		}
	}
	return out
}

// partEnd is the end of a part for durations: its end mark, else its last
// event.
func partEnd(p *part) int64 {
	if p.end != open {
		return p.end
	}
	return max(p.lastT, p.start)
}

func median(v []float64) (float64, bool) {
	if len(v) == 0 {
		return 0, false
	}
	s := slices.Clone(v)
	slices.Sort(s)
	if len(s)%2 == 1 {
		return s[len(s)/2], true
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2, true
}
