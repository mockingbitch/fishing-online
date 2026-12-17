package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ufj/server/internal/playtest"
)

// Scenario tests: small records built in code, each checking the numbers a
// playtest script defines, cell by cell. Player pid k is account "u<k>",
// login "n<k>", code "N<k>".

const t0 = int64(1_800_000_000_000) // 2027-01-15 08:00:00 UTC

type gen struct {
	t    *testing.T
	in   *input
	f    *serverFile
	cast map[uint32]uint32
}

func testHeader() playtest.Header {
	h := playtest.Header{V: playtest.FormatVersion, Species: []string{"tilapia", "common_carp", "grass_carp", "snakehead"}, StrikeGraceS: 0.15,
		VCSRevision: "0123456789abcdef0123", VCSModified: true, Version: "0.0.0-dev", Commit: "0123456789ab-dirty"}
	h.GameData.SHA256 = "ab12"
	h.GameData.Fixtures = []string{"snakehead-lake", "long-day-clear"}
	h.Clock = playtest.ClockInfo{DayLengthS: 2400, OriginUnixS: 1_799_999_000, Periods: []playtest.PeriodInfo{{ID: "dawn", StartFrac: 0}, {ID: "day", StartFrac: 0.15}, {ID: "dusk", StartFrac: 0.55}, {ID: "night", StartFrac: 0.7}}}
	h.Zones = []playtest.ZoneInfo{{ID: "freshwater_lake_01"}}
	return h
}

func newGen(t *testing.T) *gen {
	g := &gen{t: t, in: &input{}, cast: map[uint32]uint32{}}
	g.restart(t0 - 60_000)
	return g
}

// restart starts a new server file at t.
func (g *gen) restart(t int64) {
	g.f = &serverFile{name: fmt.Sprintf("server-%d.jsonl", len(g.in.files)), header: testHeader(), headerT: t, lastT: t}
	g.in.files = append(g.in.files, g.f)
	g.cast = map[uint32]uint32{}
}

func (g *gen) ev(t int64, kind string, pid uint32, d any) {
	e := &event{Ev: kind, TMs: t, Sess: "s", PID: pid, Cast: g.cast[pid], d: d, file: len(g.in.files) - 1}
	if pid != 0 {
		e.UID = fmt.Sprintf("u%d", pid)
	}
	g.f.events = append(g.f.events, e)
	g.f.lastT = max(g.f.lastT, t)
}

func (g *gen) join(t int64, pid uint32, resumed bool) {
	g.ev(t, playtest.EvJoin, pid, playtest.JoinData{Resumed: resumed})
}

func (g *gen) leave(t int64, pid uint32, removed bool) {
	g.ev(t, playtest.EvLeave, pid, playtest.LeaveData{Reason: "left", Removed: removed})
}

func (g *gen) reject(t int64, pid uint32, reason string) {
	g.ev(t, playtest.EvCastRejected, pid, playtest.CastRejectedData{Reason: reason})
}

// cs is one cast: it lands 2 s after the cast; waitMs later comes the bite
// (species set) or, without a bite, the reel-in (or a strike on the empty
// water when emptyStrike).
type cs struct {
	method      string
	frac        float64
	region      string
	waitMs      int64
	species     string
	strike      float64 // bite time of the strike, -1: none
	outcome     string
	signal      float64 // plunge start; 0: not recorded
	winStart    float64
	winEnd      float64
	emptyStrike bool
	weightG     uint32
	pos         [2]float64 // standing x, z; zero: (-14, 6)
}

func (c cs) withDefaults() cs {
	if c.method == "" {
		c.method = "float"
	}
	if c.frac == 0 {
		c.frac = 0.2
	}
	if c.region == "" {
		c.region = "landing_bay"
	}
	if c.winEnd == 0 {
		c.winStart, c.winEnd = 1.0, 1.5
	}
	return c
}

// do plays one cast of pid from t and returns the time of its result.
func (g *gen) do(t int64, pid uint32, c cs) int64 {
	c = c.withDefaults()
	g.cast[pid]++
	if c.pos == [2]float64{} {
		c.pos = [2]float64{-14, 6}
	}
	g.ev(t, playtest.EvCast, pid, playtest.CastData{Method: c.method, Bait: "basic_bait", DayFrac: c.frac, Weather: "clear", X: c.pos[0], Z: c.pos[1]})
	land := t + 2000
	g.ev(land, playtest.EvFloatLanded, pid, playtest.FloatLandedData{FX: -14, FZ: 18, Region: c.region, ShoreM: 9})
	end := land + c.waitMs
	if c.species == "" {
		out := "RETRIEVED"
		if c.emptyStrike {
			g.ev(end, playtest.EvStrike, pid, playtest.StrikeData{Phase: "WAITING"})
		}
		g.ev(end, playtest.EvResult, pid, playtest.ResultData{Outcome: out})
		return end
	}
	bite := playtest.BiteData{Species: c.species, Method: c.method, WinStartS: c.winStart, WinEndS: c.winEnd, DurationS: 6}
	if c.signal > 0 {
		s := c.signal
		bite.SignalS = &s
	}
	g.ev(end, playtest.EvBite, pid, bite)
	if c.strike >= 0 {
		s := c.strike
		end += int64(c.strike * 1000)
		g.ev(end, playtest.EvStrike, pid, playtest.StrikeData{Phase: "BITING", BiteTS: &s})
	} else {
		end += 6000
	}
	res := playtest.ResultData{Outcome: c.outcome}
	switch c.outcome {
	case "LANDED", "LINE_BREAK", "HOOK_LOST", "ABANDONED":
		res.Species, res.FightS, res.WeightG = c.species, 20, c.weightG
		end += 20_000
	case "MISS_EARLY", "MISS_LATE":
		res.MissedSpecies = c.species
	}
	g.ev(end, playtest.EvResult, pid, res)
	return end
}

func (g *gen) mark(t int64, who, kind string, extra ...string) {
	m := playtest.Mark{Ev: "mark", TMs: t, Who: who, Kind: kind}
	switch kind {
	case playtest.MarkPart:
		m.Login, m.Part = extra[0], extra[1]
		if len(extra) > 2 {
			m.Config = extra[2]
		}
	case playtest.MarkGuessSignal, playtest.MarkGuessFight:
		m.Species = extra[0]
		if len(extra) > 1 {
			part, n, _ := strings.Cut(extra[1], "#")
			m.Part = part
			fmt.Sscanf(n, "%d", &m.Cast)
		}
	default:
		if len(extra) > 0 {
			m.Text = extra[0]
		}
	}
	g.in.marks = append(g.in.marks, m)
}

func (g *gen) report(mod func(*options)) string {
	o := defaultOptions()
	o.loc = time.UTC
	if mod != nil {
		mod(&o)
	}
	uids := map[string]string{}
	for k := 1; k <= 9; k++ {
		uids[fmt.Sprintf("n%d", k)] = fmt.Sprintf("u%d", k)
	}
	return report(build(g.in, uids, o), o)
}

// tableOf parses the first markdown table under the heading that starts
// with title.
func tableOf(t *testing.T, report, title string) []map[string]string {
	t.Helper()
	i := strings.Index(report, "\n## "+title)
	if i < 0 {
		t.Fatalf("no section %q in:\n%s", title, report)
	}
	var header []string
	var rows []map[string]string
	for _, line := range strings.Split(report[i+1:], "\n")[1:] {
		if strings.HasPrefix(line, "## ") {
			break
		}
		if !strings.HasPrefix(line, "|") {
			if header != nil {
				break
			}
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), " | ")
		for k := range cells {
			cells[k] = strings.TrimSpace(cells[k])
		}
		switch {
		case header == nil:
			header = cells
		case strings.HasPrefix(line, "|---"):
		default:
			r := map[string]string{}
			for k, h := range header {
				if k < len(cells) {
					r[h] = cells[k]
				}
			}
			rows = append(rows, r)
		}
	}
	return rows
}

// rowOf is the row whose first columns equal keys (Người, then Phần).
func rowOf(t *testing.T, rows []map[string]string, keys ...string) map[string]string {
	t.Helper()
	cols := []string{"Người", "Phần", "Buổi", "Thời tiết"}
	for _, r := range rows {
		ok := true
		for k, key := range keys {
			ok = ok && r[cols[k]] == key
		}
		if ok {
			return r
		}
	}
	t.Fatalf("no row %v in %v", keys, rows)
	return nil
}

func want(t *testing.T, r map[string]string, col, value string) {
	t.Helper()
	got, ok := r[col]
	if !ok {
		t.Fatalf("no column %q in %v", col, r)
	}
	if got != value {
		t.Errorf("%s = %q, want %q (row %v)", col, got, value, r)
	}
}

func wantIn(t *testing.T, s, part string) {
	t.Helper()
	if !strings.Contains(s, part) {
		t.Errorf("report lacks %q", part)
	}
}

// P-L2 (snakehead script sections 6 and 8): only the CL-L part, from the
// 7th snakehead bite of that part, players with ≥ 10 snakehead bites,
// ABANDONED not hooked.
func TestScenarioPL2(t *testing.T) {
	g := newGen(t)
	tt := t0
	snake := func(pid uint32, strike float64, out string) {
		tt = g.do(tt, pid, cs{waitMs: 20_000, species: "snakehead", strike: strike, outcome: out}) + 3000
	}
	// N1: part 1 (CL-D), 6 early strikes, then part 2: 4 early, 6 landed.
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B2-1", "CL-D")
	tt += 1000
	for i := 0; i < 6; i++ {
		snake(1, 0.5, "MISS_EARLY")
	}
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B2-2", "CL-L")
	tt += 1000
	for i := 0; i < 10; i++ {
		if i < 4 {
			snake(1, 0.5, "MISS_EARLY")
		} else {
			snake(1, 1.2, "LANDED")
		}
	}
	g.mark(tt, "N1", playtest.MarkEnd)
	// N2: 8 snakehead bites in part 2: not counted.
	g.mark(tt, "N2", playtest.MarkPart, "n2", "B2-2", "CL-L")
	tt += 1000
	for i := 0; i < 8; i++ {
		snake(2, 1.2, "LANDED")
	}
	g.mark(tt, "N2", playtest.MarkEnd)
	// N3: 10 bites; 7–10: ABANDONED, LANDED, MISS_EARLY, LINE_BREAK.
	g.mark(tt, "N3", playtest.MarkPart, "n3", "B2-2", "CL-L")
	tt += 1000
	for i := 0; i < 6; i++ {
		snake(3, 1.2, "LANDED")
	}
	snake(3, 1.2, "ABANDONED")
	snake(3, 1.2, "LANDED")
	snake(3, 0.5, "MISS_EARLY")
	snake(3, 1.2, "LINE_BREAK")
	g.mark(tt, "N3", playtest.MarkEnd)

	rows := tableOf(t, g.report(nil), "Cá lóc: P-L1")
	want(t, rowOf(t, rows, "N1"), "P-L2: số cú cá lóc, thời gian", "10 cú, 6:20")
	want(t, rowOf(t, rows, "N1"), "P-L2: từ cú thứ 7, giật sớm / dính", "n=4: sớm 0, dính 4 (0 % / 100 %)")
	want(t, rowOf(t, rows, "N2"), "P-L2: từ cú thứ 7, giật sớm / dính", "n=2: sớm 0, dính 2 (0 % / 100 %), không tính (dưới 10 cú)")
	want(t, rowOf(t, rows, "N3"), "P-L2: từ cú thứ 7, giật sớm / dính", "n=4: sớm 1, dính 2 (25 % / 50 %)")
	want(t, rowOf(t, rows, "Tất cả"), "P-L2: từ cú thứ 7, giật sớm / dính", "n=8: sớm 13 %, dính 75 %")
}

// P-L1 needs 3S C and CL part 1 apart, with the gap between them; the
// guess table has one row per part.
func TestScenarioGuessPerPart(t *testing.T) {
	g := newGen(t)
	tt := t0
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B1-C", "K2")
	tt += 1000
	for i := 0; i < 6; i++ {
		tt = g.do(tt, 1, cs{waitMs: 20_000, species: "tilapia", strike: 1.2, outcome: "LANDED"})
		g.mark(tt+1000, "N1", playtest.MarkGuessFight, "tilapia")
		tt += 3000
	}
	g.mark(tt, "N1", playtest.MarkEnd)
	tt += 86_400_000 + 2*3_600_000
	g.restart(tt - 30_000)
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B2-1", "CL-D")
	tt += 1000
	for i := 0; i < 8; i++ {
		sp, guess := "common_carp", "tilapia"
		if i == 0 {
			guess = "common_carp"
		}
		if i >= 6 {
			sp, guess = "snakehead", "snakehead"
		}
		tt = g.do(tt, 1, cs{waitMs: 20_000, species: sp, strike: 1.2, outcome: "LANDED"})
		if i != 7 {
			g.mark(tt+1000, "N1", playtest.MarkGuessFight, guess)
		}
		tt += 3000
	}
	out := g.report(nil)
	cl := rowOf(t, tableOf(t, out, "Cá lóc: P-L1"), "N1")
	want(t, cl, "Đoán ba loài cũ sau fight, B1-C", "6 / 6")
	want(t, cl, "P-L1: đoán ba loài cũ sau fight, B2-1", "1 / 6")
	want(t, cl, "P-L1: chênh", "−83 điểm")
	want(t, cl, "Từ B1-C tới B2-1", "1 ngày 2:05")
	want(t, cl, "P-L3: cá lóc đúng sau fight / tổng", "1 / 1, 1 cú chưa đoán")
	gs := tableOf(t, out, "Đoán loài")
	want(t, rowOf(t, gs, "N1", "B1-C"), "Sau fight: đúng / tổng", "6 / 6")
	want(t, rowOf(t, gs, "N1", "B2-1"), "Sau fight: đúng / tổng", "2 / 7")
	parts := tableOf(t, out, "Các phần")
	want(t, rowOf(t, parts, "N1", "B2-1"), "Dấu `p` (ngày giờ)", "2027-01-16 10:04:38")
}

// 3S F (P6) and P5 count BAIT_STOLEN as a miss; DN 6.2 does not. Muted
// bottom fishing: 3 landed, 1 late, 4 stolen; float 2 landed, 1 early.
func TestScenarioHitRates(t *testing.T) {
	g := newGen(t)
	tt := t0
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B1-F", "K2")
	tt += 1000
	b := func(c cs) { c.method = "bottom"; tt = g.do(tt, 1, c) + 3000 }
	for i := 0; i < 3; i++ {
		b(cs{waitMs: 20_000, species: "tilapia", strike: 1.2, outcome: "LANDED"})
	}
	b(cs{waitMs: 20_000, species: "tilapia", strike: 2.5, outcome: "MISS_LATE"})
	for i := 0; i < 4; i++ {
		b(cs{waitMs: 20_000, species: "tilapia", strike: -1, outcome: "BAIT_STOLEN"})
	}
	for i := 0; i < 2; i++ {
		tt = g.do(tt, 1, cs{waitMs: 20_000, species: "tilapia", strike: 1.2, outcome: "LANDED"}) + 3000
	}
	tt = g.do(tt, 1, cs{waitMs: 20_000, species: "tilapia", strike: 0.3, outcome: "MISS_EARLY"}) + 3000
	out := g.report(nil)
	s := rowOf(t, tableOf(t, out, "Tổng hợp theo phần"), "N1", "B1-F")
	want(t, s, "TL-DN", "71 % (5/7) ít dữ liệu")
	want(t, s, "TL-3S", "45 % (5/11)")
	p6 := rowOf(t, tableOf(t, out, "Câu đáy"), "N1")["P6 (B1-F): trúng đáy / phao (TL-3S), chênh"]
	if p6 != "38 % (3/8) / 67 % (2/3) (−29 điểm)" {
		t.Errorf("P6 %q", p6)
	}
	wantIn(t, out, "**TL-3S** (3S phần F")
}

// P5: the strikes with no bite in G, per part and per 10 minutes, and the
// hit rate of D against G.
func TestScenarioP5(t *testing.T) {
	g := newGen(t)
	tt := t0
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B1-D", "K2")
	tt += 1000
	for i := 0; i < 4; i++ {
		tt = g.do(tt, 1, cs{method: "bottom", waitMs: 20_000, species: "grass_carp", strike: 1.2, outcome: "LANDED"}) + 3000
	}
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B1-G", "K5")
	start := tt
	tt += 1000
	for i := 0; i < 2; i++ {
		tt = g.do(tt, 1, cs{method: "bottom", waitMs: 20_000, species: "tilapia", strike: 1.2, outcome: "LANDED"}) + 3000
	}
	tt = g.do(tt, 1, cs{method: "bottom", waitMs: 20_000, species: "tilapia", strike: -1, outcome: "BAIT_STOLEN"}) + 3000
	for i := 0; i < 3; i++ {
		tt = g.do(tt, 1, cs{method: "bottom", waitMs: 8_000, emptyStrike: true}) + 3000
	}
	g.mark(start+300_000, "N1", playtest.MarkEnd)
	r := rowOf(t, tableOf(t, g.report(nil), "Câu đáy"), "N1")
	want(t, r, "P5: trúng B1-D / B1-G (đáy, TL-3S), chênh", "100 % (4/4) / 67 % (2/3) (−33 điểm)")
	want(t, r, "P5: giật khi không có cắn (B1-G)", "3 (6,0 / 10 phút)")
}

// CROWD criterion 2: waits per chain of recasts, not per cast. The middle
// seat recasts every 50 s without a bite, five times, then a bite: every
// chain is 300 s although no single cast waited 180 s.
func TestScenarioCrowdChains(t *testing.T) {
	g := newGen(t)
	tt := t0
	g.mark(tt, "N3", playtest.MarkPart, "n3", "B4-G1", "K1")
	g.mark(tt, "N4", playtest.MarkPart, "n4", "B4-G1", "K1")
	tt += 1000
	for k := 0; k < 4; k++ {
		for i := 0; i < 5; i++ {
			tt = g.do(tt, 3, cs{waitMs: 50_000}) + 2000
		}
		tt = g.do(tt, 3, cs{waitMs: 30_000, species: "tilapia", strike: 1.2, outcome: "LANDED"}) + 3000
	}
	// N4: one bite after 100 s, then a chain still open at the end, 250 s.
	t4 := t0 + 1000
	t4 = g.do(t4, 4, cs{waitMs: 100_000, species: "tilapia", strike: 1.2, outcome: "LANDED"}) + 3000
	openStart := t4 + 2000 // the landing of N4's second cast
	t4 = g.do(t4, 4, cs{waitMs: 120_000}) + 2000
	g.do(t4, 4, cs{waitMs: 100_000})
	g.mark(tt, "N3", playtest.MarkEnd)
	g.mark(openStart+250_000, "N4", playtest.MarkEnd)
	rows := tableOf(t, g.report(nil), "Đông người")
	n3 := rowOf(t, rows, "N3")
	want(t, n3, "Chuỗi xong", "4")
	want(t, n3, "Chờ chuỗi, trung vị (s)", "300 (n=4)")
	want(t, n3, "Quá 180 s / tổng", "100 % (4/4)")
	want(t, n3, "Thu không cắn, trung vị (s)", "50,0 (n=20)")
	n4 := rowOf(t, rows, "N4")
	want(t, n4, "Chuỗi dở lúc hết phần (s)", "250")
	want(t, n4, "Quá 180 s / tổng", "50 % (1/2)")
	want(t, rowOf(t, rows, "Tất cả"), "Quá 180 s / tổng", "83 % (5/6)")
	// No float between a reel-in and the next landing: 4 s per recast, and
	// for N4 the 26 s from the last reel-in to the end of the part.
	want(t, n3, "Không phao trong chuỗi (s)", "80")
	want(t, n3, "Chuỗi có khoảng > 30 s", "0 / 4")
	want(t, n4, "Không phao trong chuỗi (s)", "30")
	want(t, n4, "Chuỗi có khoảng > 30 s", "0 / 2")
	want(t, rowOf(t, rows, "Tất cả"), "Không phao trong chuỗi (s)", "110")
}

// A player who leaves the float on the bank for 90 s between casts: the
// chain is over 180 s by the measure's definition, and the idle columns
// show that the player, not the fish, made it long.
func TestScenarioCrowdIdle(t *testing.T) {
	g := newGen(t)
	g.mark(t0, "N3", playtest.MarkPart, "n3", "B4-G1", "K1")
	tt := g.do(t0+1000, 3, cs{waitMs: 60_000}) + 90_000
	tt = g.do(tt, 3, cs{waitMs: 40_000, species: "tilapia", strike: 1.2, outcome: "LANDED"})
	g.mark(tt+1000, "N3", playtest.MarkEnd)
	r := rowOf(t, tableOf(t, g.report(nil), "Đông người"), "N3")
	want(t, r, "Chờ chuỗi, trung vị (s)", "192 (n=1)")
	want(t, r, "Quá 180 s / tổng", "100 % (1/1)")
	want(t, r, "Không phao trong chuỗi (s)", "92")
	want(t, r, "Chuỗi có khoảng > 30 s", "1 / 1")
	r = rowOf(t, tableOf(t, g.report(func(o *options) { o.crowdGapS = 100 }), "Đông người"), "N3")
	want(t, r, "Chuỗi có khoảng > 100 s", "0 / 1")
}

// A late p: the join and the first casts come before the mark. They are
// reported, "Vào hồ" is the join before the mark, and a rejoin after a
// server restart does not reset it. Events after e are reported too.
func TestScenarioLateMark(t *testing.T) {
	g := newGen(t)
	g.join(t0, 1, false)
	tt := t0 + 10_000
	for i := 0; i < 3; i++ {
		tt = g.do(tt, 1, cs{waitMs: 30_000}) + 2000
	}
	g.mark(tt-30_000, "N1", playtest.MarkPart, "n1", "B1-A", "K1")
	tt = g.do(tt, 1, cs{waitMs: 60_000, species: "tilapia", strike: 1.2, outcome: "LANDED"})
	// The server restarts; the player comes back.
	g.restart(tt + 5000)
	g.join(tt+20_000, 1, false)
	g.mark(tt+60_000, "N1", playtest.MarkRemark, "hết giờ rồi à")
	g.mark(tt+60_000, "N1", playtest.MarkEnd)
	g.join(tt+90_000, 1, false)
	g.do(tt+100_000, 1, cs{waitMs: 10_000})
	out := g.report(nil)
	wantIn(t, out, "Phần B1-A của N1: người chơi đã ở trong hồ khi gõ `p` (vào lúc 08:00:00, 1:22 trước dấu)")
	wantIn(t, out, "N1: 1 lần vào hồ và 3 lần ném (kể cả bị từ chối) trước dấu `p` đầu tiên của tài khoản (phần B1-A, 08:01:22), từ 08:00:00 tới 08:01:18")
	wantIn(t, out, "N1: 1 lần vào hồ và 1 lần ném sau khi phần B1-A kết thúc (dấu `e`")
	s := rowOf(t, tableOf(t, out, "Tổng hợp theo phần"), "N1", "B1-A")
	// Join at 08:00:00, fish landed at 08:00:00 + 10 s + 3 × 34 s + 2 s + 60 s + 1,2 s + 20 s.
	// Both first-fish cells carry the tag: the casts before p are not counted.
	want(t, s, "Vào hồ → cá đầu tiên", "3:15 ⚠ dấu p trễ")
	want(t, s, "Ném đầu → cá đầu tiên", "1:23 ⚠ dấu p trễ")
	want(t, s, "Lượt ném", "1")
	a := rowOf(t, tableOf(t, out, "3S: cá đầu tiên"), "N1")
	want(t, a, "A: vào hồ → cá đầu tiên", "3:15 ⚠ dấu p trễ")
	want(t, a, "A: ném đầu → cá đầu tiên", "1:23 ⚠ dấu p trễ")
	want(t, a, "A: cá trong 3 phút từ ném đầu", "có ⚠ dấu p trễ")
	wantIn(t, out, "\"⚠ dấu p trễ\": dấu `p` gõ sau khi người chơi đã vào hồ hoặc đã ném")
	// A remark typed in the same millisecond as the e still belongs to the part.
	want(t, rowOf(t, tableOf(t, out, "Ghi chú"), "N1", "B1-A"), "Nội dung", "hết giờ rồi à")
}

// 3S A: the first cast counts even when it was refused; the median wait
// is landing → bite over bites only, reel-ins apart.
func TestScenarioFirstCastAndWaits(t *testing.T) {
	g := newGen(t)
	tt := t0
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B1-A", "K1")
	g.join(tt+5000, 1, false)
	g.reject(tt+20_000, 1, "REASON_TARGET_NOT_WATER")
	tt = g.do(tt+25_000, 1, cs{waitMs: 10_000, species: "tilapia", strike: 1.2, outcome: "MISS_LATE"}) + 3000
	tt = g.do(tt, 1, cs{waitMs: 50_000}) + 3000
	tt = g.do(tt, 1, cs{waitMs: 20_000, species: "tilapia", strike: 1.2, outcome: "LANDED"})
	out := g.report(nil)
	s := rowOf(t, tableOf(t, out, "Tổng hợp theo phần"), "N1", "B1-A")
	want(t, s, "Lần ném đầu", "bị từ chối: TARGET_NOT_WATER")
	want(t, s, "Bị từ chối", "1")
	want(t, s, "Chờ trung vị (s)", "15,0 (n=2)")
	want(t, s, "Thu không cắn, trung vị (s)", "50,0 (n=1)")
	// First attempt at +20 s; the fish lands at +25 + 2 + 10 + 2,5 + 3 + 2 + 50 + 3 + 2 + 20 + 1,2 + 20 s.
	a := rowOf(t, tableOf(t, out, "3S: cá đầu tiên"), "N1")
	want(t, a, "A: ném đầu → cá đầu tiên", "1:59")
	want(t, a, "A: cá trong 3 phút từ ném đầu", "có")
	want(t, a, "A: lần ném đầu", "bị từ chối: TARGET_NOT_WATER")
}

// g and G attribution: a G after a quick recast still goes to the fought
// fish; a g typed after a newer bite is ambiguous and not counted; the
// same guess with #n goes where it is told.
func TestScenarioAttribution(t *testing.T) {
	g := newGen(t)
	g.mark(t0, "N1", playtest.MarkPart, "n1", "B1-C", "K2")
	end := g.do(t0+1000, 1, cs{waitMs: 20_000, species: "grass_carp", strike: 1.2, outcome: "LANDED"})
	g.mark(end+6000, "N1", playtest.MarkGuessFight, "grass_carp")
	end2 := g.do(end+3000, 1, cs{waitMs: 20_000, species: "tilapia", strike: 0.3, outcome: "MISS_EARLY"})
	biteT := end2 - 300
	g.do(end2+1000, 1, cs{waitMs: 6000, species: "common_carp", strike: 1.2, outcome: "LANDED"})
	g.mark(biteT+11_000, "N1", playtest.MarkGuessSignal, "tilapia")
	out := g.report(nil)
	casts := tableOf(t, out, "Từng lượt")
	want(t, casts[0], "Đoán sau fight", "grass_carp")
	want(t, casts[1], "Đoán sau tín hiệu", "—")
	wantIn(t, out, "khớp nhiều lượt (N1 B1-C #2, N1 B1-C #3); không tính. Gõ lại với số lượt: `g <loài> <phần>#<số>`")

	g.mark(biteT+15_000, "N1", playtest.MarkGuessSignal, "tilapia", "#2")
	casts = tableOf(t, g.report(nil), "Từng lượt")
	want(t, casts[1], "#", "2")
	want(t, casts[1], "Đoán sau tín hiệu", "tilapia")
	want(t, casts[2], "Đoán sau tín hiệu", "—")
}

// Snakehead strikes by the plunge's phases: before the float goes under,
// while under, after it is back up, late, none.
func TestScenarioPlunge(t *testing.T) {
	g := newGen(t)
	tt := t0
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B2-2", "CL-L")
	for _, s := range []struct {
		strike float64
		out    string
	}{{0.5, "MISS_EARLY"}, {2.0, "MISS_EARLY"}, {3.2, "LANDED"}, {3.6, "LANDED"}, {3.8, "MISS_LATE"}, {-1, "BAIT_STOLEN"}} {
		tt = g.do(tt+1000, 1, cs{waitMs: 10_000, species: "snakehead", strike: s.strike, outcome: s.out, signal: 1.0, winStart: 3.0, winEnd: 3.5}) + 2000
	}
	r := rowOf(t, tableOf(t, g.report(nil), "Cá lóc: giật lúc nào"), "N1", "B2-2")
	want(t, r, "Giật trước khi chìm", "1")
	want(t, r, "Giật lúc chìm", "1")
	want(t, r, "Giật sau khi nổi lại", "2")
	want(t, r, "Giật muộn", "1")
	want(t, r, "Không giật", "1")
	want(t, r, "Nổi lại → giật, trung vị (ms)", "600 (n=3)")
	want(t, r, "Cú cá lóc ở câu đáy (không xếp)", "0")
}

// A snakehead taken on the bottom rig has no plunge: it is counted apart,
// not classed by the float's phases.
func TestScenarioSnakeBottom(t *testing.T) {
	g := newGen(t)
	g.mark(t0, "N1", playtest.MarkPart, "n1", "B4-G2", "CL-N")
	g.do(t0+1000, 1, cs{method: "bottom", waitMs: 10_000, species: "snakehead", strike: 2.0, outcome: "MISS_EARLY", signal: 1.0, winStart: 3.0, winEnd: 3.5})
	r := rowOf(t, tableOf(t, g.report(nil), "Cá lóc: giật lúc nào"), "N1", "B4-G2")
	want(t, r, "Cú cá lóc (phao)", "0")
	want(t, r, "Giật lúc chìm", "0")
	want(t, r, "Cú cá lóc ở câu đáy (không xếp)", "1")
}

// G typed after a quick recast whose bite already ended: two casts fit,
// one was fought, G is the guess after a fight, so it goes there. Two
// fought fish in the window stay ambiguous.
func TestScenarioGAfterQuickMiss(t *testing.T) {
	g := newGen(t)
	g.mark(t0, "N1", playtest.MarkPart, "n1", "B1-C", "K2")
	end := g.do(t0+1000, 1, cs{waitMs: 20_000, species: "grass_carp", strike: 1.2, outcome: "LANDED"})
	g.do(end+3000, 1, cs{waitMs: 3000, species: "tilapia", strike: 0.3, outcome: "MISS_EARLY"})
	g.mark(end+15_000, "N1", playtest.MarkGuessFight, "grass_carp")
	out := g.report(nil)
	casts := tableOf(t, out, "Từng lượt")
	want(t, casts[0], "Đoán sau fight", "grass_carp")
	want(t, casts[1], "Đoán sau fight", "—")
	if strings.Contains(out, "Dấu đoán") {
		t.Errorf("a warning about the guess:\n%s", out)
	}
	if i := strings.Index(out, "3S C ("); i >= 0 {
		t.Log(out[i : i+300])
	}
	wantIn(t, out, "gói mục 0): 1 / 1 đúng (100 %)")

	g = newGen(t)
	g.mark(t0, "N1", playtest.MarkPart, "n1", "B1-C", "K2")
	end = g.do(t0+1000, 1, cs{waitMs: 20_000, species: "grass_carp", strike: 1.2, outcome: "LANDED"})
	end2 := g.do(end+3000, 1, cs{waitMs: 3000, species: "tilapia", strike: 1.2, outcome: "LANDED"})
	g.mark(end2+5000, "N1", playtest.MarkGuessFight, "grass_carp")
	out = g.report(nil)
	wantIn(t, out, "khớp nhiều lượt (N1 B1-C #1, N1 B1-C #2); không tính")
	// A G already given to the first fish: the next G goes to the other.
	g.mark(end+2000, "N1", playtest.MarkGuessFight, "grass_carp")
	casts = tableOf(t, g.report(nil), "Từng lượt")
	want(t, casts[0], "Đoán sau fight", "grass_carp")
	want(t, casts[1], "Đoán sau fight", "grass_carp")
}

// A cast number with a part names that part's cast even when it is typed
// in a later part or after e; #n alone counts in the part running.
func TestScenarioCastRefLaterPart(t *testing.T) {
	g := newGen(t)
	g.mark(t0, "N1", playtest.MarkPart, "n1", "B1-C", "K2")
	tt := t0 + 1000
	for i := 0; i < 3; i++ {
		tt = g.do(tt, 1, cs{waitMs: 10_000, species: "grass_carp", strike: 1.2, outcome: "LANDED"}) + 2000
	}
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B1-D", "K2")
	tt += 1000
	for i := 0; i < 3; i++ {
		tt = g.do(tt, 1, cs{method: "bottom", waitMs: 10_000, species: "tilapia", strike: 1.2, outcome: "LANDED"}) + 2000
	}
	g.mark(tt, "N1", playtest.MarkGuessFight, "grass_carp", "B1-C#2")
	g.mark(tt+500, "N1", playtest.MarkGuessFight, "common_carp", "#1")
	g.mark(tt+1000, "N1", playtest.MarkEnd)
	g.mark(tt+5000, "N1", playtest.MarkGuessFight, "grass_carp", "B1-C#3")
	g.mark(tt+6000, "N1", playtest.MarkGuessFight, "tilapia", "#2") // after e: no part running
	g.mark(tt+7000, "N1", playtest.MarkGuessFight, "tilapia", "B1-E#1")
	out := g.report(nil)
	casts := tableOf(t, out, "Từng lượt")
	got := []string{}
	for _, r := range casts {
		got = append(got, r["Phần"]+" #"+r["#"]+" "+r["Đoán sau fight"])
	}
	if strings.Join(got, ", ") != "B1-C #1 —, B1-C #2 grass_carp, B1-C #3 grass_carp, B1-D #1 common_carp, B1-D #2 —, B1-D #3 —" {
		t.Errorf("guesses %v", got)
	}
	want(t, rowOf(t, tableOf(t, out, "Đoán loài"), "N1", "B1-C"), "Sau fight: đúng / tổng", "2 / 2")
	if i := strings.Index(out, "## Cảnh báo"); i >= 0 {
		t.Log(out[i : i+2500])
	}
	wantIn(t, out, "N1 `G tilapia #2` lúc 08:03:39: lúc gõ không có phần nào của người đó đang chạy, hoặc phần đang chạy không có lượt #2; không tính.")
	wantIn(t, out, "N1 `G tilapia B1-E#1` lúc 08:03:40: N1 không có phần B1-E bắt đầu trước dấu, hoặc phần đó không có lượt #1; không tính.")
}

// T12d: dusk and night casts on the reed edge, minus the reel-ins after a
// strike with no bite, timed from the landing.
func TestScenarioT12d(t *testing.T) {
	g := newGen(t)
	tt := t0
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B2-3", "CL-T")
	reed := func(c cs) { c.region = "reed_edge"; tt = g.do(tt+1000, 1, c) + 2000 }
	reed(cs{frac: 0.6, waitMs: 20_000})
	reed(cs{frac: 0.6, waitMs: 40_000})
	reed(cs{frac: 0.6, waitMs: 5_000, emptyStrike: true})
	reed(cs{frac: 0.72, waitMs: 30_000, species: "snakehead", strike: 3.2, outcome: "LANDED", winStart: 3.0, winEnd: 3.5})
	reed(cs{frac: 0.3, waitMs: 20_000})                                    // day
	tt = g.do(tt+1000, 1, cs{frac: 0.6, waitMs: 20_000, region: "margin"}) // not on the reeds
	r := rowOf(t, tableOf(t, g.report(nil), "T12d"), "N1")
	want(t, r, "Lượt tính", "3")
	want(t, r, "Thu cần không cắn / tổng", "67 % (2/3)")
	want(t, r, "Phao chạm nước → thu, trung vị (s)", "30,0 (n=2)")
	want(t, r, "Bỏ: giật khi không có cắn", "1")
	want(t, r, "Bỏ: phao ngoài vùng", "1")
	wantIn(t, g.report(nil), "cung 200–219° quanh tâm hồ")
}

// T12d with -t12d-arc: casts made standing off the 200–219° arc around
// the lake center are dropped before the region filter, and counted.
func TestScenarioT12dArc(t *testing.T) {
	g := newGen(t)
	tt := t0
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B2-3", "CL-T")
	at := func(deg float64) [2]float64 {
		r := deg * math.Pi / 180
		return [2]float64{70 * math.Cos(r), 60 + 70*math.Sin(r)}
	}
	cast := func(c cs) { c.frac = 0.6; tt = g.do(tt+1000, 1, c) + 2000 }
	cast(cs{waitMs: 20_000, region: "reed_edge", pos: at(205)})
	cast(cs{waitMs: 30_000, region: "reed_edge", pos: at(219)})
	cast(cs{waitMs: 30_000, region: "margin", pos: at(210)}) // on the arc, float off the reeds
	cast(cs{waitMs: 30_000, region: "reed_edge", pos: at(230)})
	cast(cs{waitMs: 30_000, region: "reed_edge"}) // (-14, 6): 255,5°
	r := rowOf(t, tableOf(t, g.report(func(o *options) { o.t12dArc = &arcFilter{from: 200, to: 219, cx: 0, cz: 60} }), "T12d"), "N1")
	want(t, r, "Lượt tính", "2")
	want(t, r, "Bỏ: phao ngoài vùng", "1")
	want(t, r, "Bỏ: đứng ngoài cung", "2")
	if _, ok := rowOf(t, tableOf(t, g.report(nil), "T12d"), "N1")["Bỏ: đứng ngoài cung"]; ok {
		t.Error("the arc column shows without -t12d-arc")
	}
	if a, err := parseArc("350,10", "0,60"); err != nil || !a.holds(70, 59) || !a.holds(70, 61) || a.holds(-70, 60) {
		t.Errorf("wrapping arc %+v %v", a, err)
	}
	if _, err := parseArc("200", "0,60"); err == nil {
		t.Error("one number accepted")
	}
}

// DN Q2: pooled over the B3 parts only, against day / clear.
func TestScenarioQ2(t *testing.T) {
	g := newGen(t)
	tt := t0
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B3-A", "DN-1")
	day := func(out string, strike float64, frac float64) {
		tt = g.do(tt+1000, 1, cs{frac: frac, waitMs: 10_000, species: "tilapia", strike: strike, outcome: out}) + 1000
	}
	for i := 0; i < 3; i++ {
		day("LANDED", 1.2, 0.3)
	}
	day("MISS_EARLY", 0.3, 0.3)
	day("BAIT_STOLEN", -1, 0.3)
	day("LANDED", 1.2, 0.8)
	day("MISS_LATE", 2.5, 0.8)
	g.mark(tt, "N1", playtest.MarkPart, "n1", "B1-A", "K1") // not a DN part
	day("MISS_EARLY", 0.3, 0.3)
	rows := tableOf(t, g.report(nil), "Theo buổi")
	want(t, rowOf(t, rows, "N1", "B3-A", "day", "clear"), "TL-DN", "75 % (3/4) ít dữ liệu")
	q2day := rowOf(t, rows, "Q2: tất cả", "", "day", "clear")
	want(t, q2day, "TL-DN", "75 % (3/4) ít dữ liệu")
	want(t, q2day, "Mồi bị rỉa", "1")
	want(t, rowOf(t, rows, "Q2: tất cả", "", "night", "clear"), "Chênh so với day / clear", "−25 điểm")
}

// -parts and -configs keep only the parts asked for; the build table
// carries the header's fixtures, hash, revision and clock.
func TestScenarioFiltersAndBuild(t *testing.T) {
	g := newGen(t)
	g.mark(t0, "N1", playtest.MarkPart, "n1", "B1-A", "K1")
	g.do(t0+1000, 1, cs{waitMs: 59_600})
	g.mark(t0+100_000, "N1", playtest.MarkPart, "n1", "B1-C", "K2")
	g.do(t0+101_000, 1, cs{waitMs: 10_000})
	out := g.report(func(o *options) { o.parts = []string{"B1-C"} })
	parts := tableOf(t, out, "Các phần")
	if len(parts) != 1 || parts[0]["Phần"] != "B1-C" {
		t.Fatalf("parts %v", parts)
	}
	out = g.report(func(o *options) { o.configs = []string{"K1"} })
	s := tableOf(t, out, "Tổng hợp theo phần")
	if len(s) != 1 || s[0]["Phần"] != "B1-A" {
		t.Fatalf("summary %v", s)
	}
	want(t, s[0], "Thu không cắn, trung vị (s)", "59,6 (n=1)")
	want(t, rowOf(t, tableOf(t, out, "Các phần"), "N1"), "Thời lượng", "1:40")
	b := tableOf(t, out, "Bản build")[0]
	want(t, b, "Fixture", "snakehead-lake,long-day-clear")
	want(t, b, "game-data sha256", "`ab12`")
	want(t, b, "Revision (vcs)", "0123456789ab (có sửa chưa commit)")
	want(t, b, "`originUnixS`, độ dài ngày", "1799999000 (2027-01-15 07:43:20), ngày 2400 s")
	if d := dur(59_600); d != "1:00" {
		t.Errorf("dur(59,6 s) = %s, want 1:00 (rounded)", d)
	}
}
