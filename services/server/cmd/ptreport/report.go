package main

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ufj/server/internal/playtest"
)

// partNames are the part names of the playtest pack
// (docs/playtests/2026-12-17-release-playtest-pack.md) that the script
// tables read: the <part> of `p <who> <login> <part> [config]`.
type partNames struct {
	a, b, c, d, e, f, g string // 3S A–G (B1-…)
	cl1, cl2, cl3       string // CL parts 1–3 (B2-1…3)
	dnQ2                []string
	dnC                 string // DN part C (Q5)
	crowd               string // B4 G1 (CROWD)
}

func defaultNames() partNames {
	return partNames{a: "B1-A", b: "B1-B", c: "B1-C", d: "B1-D", e: "B1-E", f: "B1-F", g: "B1-G",
		cl1: "B2-1", cl2: "B2-2", cl3: "B2-3", dnQ2: []string{"B3-A", "B3-B", "B3-D"}, dnC: "B3-C", crowd: "B4-G1"}
}

// set changes one name: key=value, value parts joined with + for dn-q2.
func (n *partNames) set(key, value string) error {
	fields := map[string]*string{"3s-a": &n.a, "3s-b": &n.b, "3s-c": &n.c, "3s-d": &n.d, "3s-e": &n.e, "3s-f": &n.f, "3s-g": &n.g,
		"cl-1": &n.cl1, "cl-2": &n.cl2, "cl-3": &n.cl3, "dn-c": &n.dnC, "crowd": &n.crowd}
	if key == "dn-q2" {
		n.dnQ2 = strings.Split(value, "+")
		return nil
	}
	f, ok := fields[key]
	if !ok {
		return fmt.Errorf("unknown part key %q", key)
	}
	*f = value
	return nil
}

// arcFilter: an arc of standing angles around (cx, cz), from → to in
// degrees, clockwise wrap allowed (from > to).
type arcFilter struct{ from, to, cx, cz float64 }

// options of one report.
type options struct {
	tables []string
	// parts, configs: when not empty, only parts with these names, or
	// with these configurations, are reported.
	parts, configs []string
	names          partNames
	// Sign shapes on the client (apps/web-game/src/game/signs/signField.ts):
	// how long a small ring and a wide ring stay on the water.
	signSmallS, signWideS float64
	// signSplashS is how long the small rings of a violent swirl last
	// (delay up to 0.3 s + 0.6 s); signBubblesS how long bubbles show.
	signSplashS, signBubblesS float64
	violentFrom               float64
	// markLagS: the f marks are typed this long after the player spoke.
	markLagS    float64
	snakehead   string
	t12dPeriods []string
	t12dRegions []string
	// t12dArc: when set, T12d also keeps only casts made from a standing
	// point on this arc (CL part 3 defines the reed edge so).
	t12dArc *arcFilter
	// guessSignalS: a g mark fits the bites that started at most this long
	// before it; guessFightS: a G mark the results at most this long
	// before it.
	guessSignalS, guessFightS float64
	// p1LearnS: the first seconds of 3S D are for learning, not P1.
	p1LearnS float64
	// crowdLimitS: CROWD criterion 2, a chain longer than this.
	crowdLimitS float64
	// crowdGapS: a gap with no float in the water longer than this marks
	// the chain as stretched by the player (assumed).
	crowdGapS float64
	loc       *time.Location
}

func defaultOptions() options {
	return options{
		tables:       allTables,
		names:        defaultNames(),
		signSmallS:   1.25,
		signWideS:    2.8,
		signSplashS:  0.9,
		signBubblesS: 2.7,
		violentFrom:  0.85,
		snakehead:    "snakehead",
		t12dPeriods:  []string{"dusk", "night"},
		t12dRegions:  []string{"reed_edge"},
		guessSignalS: 20,
		guessFightS:  60,
		p1LearnS:     180,
		crowdLimitS:  180,
		crowdGapS:    30,
		loc:          time.Local,
	}
}

var allTables = []string{"summary", "casts", "guess", "3s", "bottom", "cl", "snakehead", "t12d", "period", "crowd", "bait", "partc", "notes", "positions"}

// report renders the model as markdown. Players appear by their code only:
// never an account id or a login.
func report(m *model, o options) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	ps := selected(m, o)
	w("# Báo cáo playtest từ bản ghi của server\n\n")
	w("Sinh bởi `cmd/ptreport` từ %d tệp server và %d dấu của người điều phối. Giờ theo %s.", len(m.in.files), len(m.in.marks), o.loc)
	if len(o.parts) > 0 || len(o.configs) > 0 {
		w(" Chỉ các phần %s, cấu hình %s.", orDash(strings.Join(o.parts, ", ")), orDash(strings.Join(o.configs, ", ")))
	}
	w("\n\n")
	definitions(&b, o)
	warnings(&b, m, o)
	buildTable(&b, m, o)
	partsTable(&b, ps, o)
	for _, t := range o.tables {
		switch t {
		case "summary":
			summaryTable(&b, m, ps)
		case "casts":
			castsTable(&b, ps)
		case "guess":
			guessTable(&b, m, ps, o)
		case "3s":
			threeSTable(&b, m, ps, o)
		case "bottom":
			bottomTable(&b, ps, o)
		case "cl":
			clTable(&b, ps, o)
		case "snakehead":
			snakeheadTable(&b, ps, o)
		case "t12d":
			t12dTable(&b, ps, o)
		case "period":
			periodTable(&b, m, ps, o)
		case "crowd":
			crowdTable(&b, ps, o)
		case "bait":
			baitTable(&b, m, ps)
		case "partc":
			partCTable(&b, ps, o)
		case "notes":
			notesTable(&b, m, ps)
		case "positions":
			positionsTable(&b, m, ps)
		}
	}
	return b.String()
}

// selected are the parts the -parts and -configs filters keep.
func selected(m *model, o options) []*part {
	var out []*part
	for _, p := range m.parts {
		if len(o.parts) > 0 && !slices.Contains(o.parts, p.name) {
			continue
		}
		if len(o.configs) > 0 && !slices.Contains(o.configs, p.config) {
			continue
		}
		out = append(out, p)
	}
	return out
}

func named(ps []*part, names ...string) []*part {
	var out []*part
	for _, p := range ps {
		if slices.Contains(names, p.name) {
			out = append(out, p)
		}
	}
	return out
}

// whoOrder is the player codes of ps in first-seen order.
func whoOrder(ps []*part) []string {
	var out []string
	for _, p := range ps {
		if !slices.Contains(out, p.who) {
			out = append(out, p.who)
		}
	}
	return out
}

func ofWho(ps []*part, who string) []*part {
	var out []*part
	for _, p := range ps {
		if p.who == who {
			out = append(out, p)
		}
	}
	return out
}

func definitions(b *strings.Builder, o options) {
	w := func(s string) { b.WriteString("- " + s + "\n") }
	b.WriteString("## Định nghĩa\n\n")
	w("**Phần:** một dấu `p <người> <tài khoản> <phần> [cấu hình]`, tới dấu `p` hay `e` kế tiếp của cùng người. Mọi bảng tính theo từng phần; dòng \"Tất cả\" chỉ gộp các phần nêu rõ ở bảng đó. Tên phần theo gói playtest (B1-A, B1-C, B2-1, B3-A, B4-G1…).")
	w("**Trúng:** `LANDED`, `LINE_BREAK`, `HOOK_LOST`. **Hụt:** `MISS_EARLY`, `MISS_LATE`. `ABANDONED` (rời phòng khi đang kéo) và `RETRIEVED` (thu cần) không vào tỉ lệ nào.")
	w("**TL-DN** (DN 6.2, Q2): trúng / (trúng + hụt). `BAIT_STOLEN` không tính. Dưới 10 cú giật ghi \"ít dữ liệu\".")
	w("**TL-3S** (3S phần F bước 3; P5, P6): trúng / (trúng + hụt + `BAIT_STOLEN`): mồi bị rỉa là một lần hụt.")
	w("**Vào hồ:** lần `join` đầu tiên không phải kết nối lại trong phần; kết nối lại sau khi server khởi động lại không tính lại. Nếu người chơi đã ở trong hồ khi gõ `p`, lấy lần vào trước dấu đó (có cảnh báo). **Ném đầu:** lần ném đầu tiên của phần, kể cả lần bị từ chối (`TARGET_NOT_WATER`…). **Cá đầu tiên:** con `LANDED` đầu tiên của phần.")
	w("**Chờ:** từ lúc phao (chì) chạm nước tới lúc cá cắn, chỉ lượt có cắn (như `waitS` của bộ ghi lượt câu, PLAN.md mục 2.6). **Thu không cắn:** từ lúc phao chạm nước tới lúc thu cần, ở lượt thu cần mà không có cắn và không giật.")
	w(fmt.Sprintf("**Chuỗi chờ** (CROWD, P8): từ lúc phao chạm nước ở lượt mở chuỗi (lượt đầu của phần, hoặc lượt đầu sau một lượt có cắn) tới cú cắn kế tiếp, qua mọi lần ném lại không có cắn ở giữa. Chuỗi còn dở lúc hết phần tính tới cuối phần; chuỗi dở dài hơn %s s vẫn tính là quá %s s.", num(o.crowdLimitS, 0), num(o.crowdLimitS, 0)))
	w("**Giật − đầu cửa sổ:** thời điểm server chấm cú giật trừ đầu cửa sổ giật, theo đồng hồ của cú cắn. Câu đáy kiểu kéo: đầu cửa sổ gần lúc chuông kêu nặng. Cá lóc: lúc phao nổi lại.")
	w("**Cá lóc, giật lúc nào:** trước khi chìm (lúc phao còn yên, trước khi bị kéo xuống); lúc chìm (từ lúc phao bắt đầu chìm tới lúc nổi lại); sau khi nổi lại (trong cửa sổ hoặc ân hạn); muộn.")
	w("**Giật khi không có cắn:** cú giật lúc phao đang nằm chờ (`WAITING`). Server không biết người chơi tưởng nghe chuông hay không.")
	w(fmt.Sprintf("**Đoán loài:** `g` gán cho cú cắn bắt đầu trong %s s trước dấu; khớp hơn một cú thì không gán. `G` xét các lượt có cú cắn bắt đầu trước dấu và kết thúc trong %s s trước dấu (hoặc chưa kết thúc); khi khớp nhiều lượt thì bỏ qua lượt đã có `G` (trừ khi lượt nào cũng có): còn một lượt thì gán cho lượt đó; nhiều lượt thì gán cho lượt duy nhất đã có fight (lên bờ, đứt dây, sổng), vì `G` là đoán sau fight; không có hoặc có hơn một lượt fight thì không gán. Dấu không gán được ghi ở cảnh báo; khi đó gõ lại với số lượt: `G <loài> <phần>#<số>` (lượt của phần đó, kể cả khi phần đã hết) hoặc `G <loài> #<số>` (phần đang chạy của người đó). Số lượt (#) là thứ tự lượt ném được nhận trong phần, in ở bảng từng lượt. `?` là \"không biết\": tính vào tổng, không tính là đúng.", num(o.guessSignalS, 0), num(o.guessFightS, 0)))
	w("**Buổi:** theo `day_frac` lúc ném và mốc các buổi trong header của tệp server. **Thời tiết:** ô thời tiết của server lúc ném.")
	b.WriteString("\n")
}

func warnings(b *strings.Builder, m *model, o options) {
	b.WriteString("## Cảnh báo chất lượng dữ liệu\n\n")
	var warn []string
	add := func(format string, a ...any) { warn = append(warn, fmt.Sprintf(format, a...)) }
	if m.in.noMarks {
		add("Không có `marks.jsonl`: không chia được phần, các bảng theo người trống.")
	}
	if m.dropped > 0 {
		add("Server bỏ %d sự kiện vì hàng đợi đầy (dòng `dropped`); số trong các bảng có thể thiếu.", m.dropped)
	}
	for _, f := range m.in.files {
		if f.truncated {
			add("Tệp `%s` bị cắt ở dòng cuối (server bị dừng đột ngột); dòng đó bị bỏ.", f.name)
		}
		if f.unknown > 0 {
			add("Tệp `%s` có %d dòng loại báo cáo này không biết.", f.name, f.unknown)
		}
	}
	for _, p := range m.parts {
		if len(p.files) > 1 {
			add("Phần %s của %s bị cắt bởi lần khởi động lại server (%d tệp server).", p.name, p.who, len(p.files))
		}
		if p.uid != "" && len(p.files) == 0 {
			add("Phần %s của %s không có sự kiện nào của tài khoản đã khai.", p.name, p.who)
		}
		if p.enteredOutside {
			add("Phần %s của %s: người chơi đã ở trong hồ khi gõ `p` (vào lúc %s, %s trước dấu). \"Vào hồ\" lấy lần vào đó. Gõ `p` trước khi người chơi đăng nhập.",
				p.name, p.who, clock(p.enteredT, o.loc), dur(p.start-p.enteredT))
		}
		if out := m.beforeFirst[p]; out != nil {
			add("%s: %d lần vào hồ và %d lần ném (kể cả bị từ chối) trước dấu `p` đầu tiên của tài khoản (phần %s, %s), từ %s tới %s; không tính vào phần nào.",
				p.who, out.joins, out.casts, p.name, clock(p.start, o.loc), clock(out.first, o.loc), clock(out.last, o.loc))
		}
		if out := m.afterEnd[p]; out != nil {
			how := "dấu `e`"
			if !p.ended {
				how = "dấu `p` của người khác cùng mã"
			}
			add("%s: %d lần vào hồ và %d lần ném sau khi phần %s kết thúc (%s lúc %s), từ %s tới %s, chưa có dấu `p` mới; không tính.",
				p.who, out.joins, out.casts, p.name, how, clock(p.end, o.loc), clock(out.first, o.loc), clock(out.last, o.loc))
		}
	}
	if n := len(m.loginsNotFound); n > 0 {
		add("%d tài khoản khai ở dấu `p` không có trong database (sai tên đăng nhập, hoặc chạy không có `-db`); phần đó không có số liệu.", n)
	}
	if n := len(m.unmarkedUIDs); n > 0 {
		add("%d tài khoản có sự kiện nhưng không có dấu `p` nào (tài khoản thử của người điều phối?); không tính.", n)
	}
	for _, gi := range m.guessIssues {
		mk := gi.mark
		at := fmt.Sprintf("%s `%s %s` lúc %s", mk.Who, guessCmd(mk.Kind), mk.Species, clock(mk.TMs, o.loc))
		if mk.Cast > 0 {
			at = fmt.Sprintf("%s `%s %s %s#%d` lúc %s", mk.Who, guessCmd(mk.Kind), mk.Species, mk.Part, mk.Cast, clock(mk.TMs, o.loc))
		}
		var cs []string
		for _, c := range gi.candidates {
			cs = append(cs, castLabel(c))
		}
		switch gi.why {
		case "none":
			add("Dấu đoán %s không khớp cú cắn nào; không tính.", at)
		case "ambiguous":
			add("Dấu đoán %s khớp nhiều lượt (%s); không tính. Gõ lại với số lượt: `%s <loài> <phần>#<số>`.", at, strings.Join(cs, ", "), guessCmd(mk.Kind))
		case "cast":
			if mk.Part != "" {
				add("Dấu đoán %s: %s không có phần %s bắt đầu trước dấu, hoặc phần đó không có lượt #%d; không tính.", at, mk.Who, mk.Part, mk.Cast)
			} else {
				add("Dấu đoán %s: lúc gõ không có phần nào của người đó đang chạy, hoặc phần đang chạy không có lượt #%d; không tính.", at, mk.Cast)
			}
		case "twice":
			add("Dấu đoán %s: lượt %s đã có một dấu cùng loại; lấy dấu sau.", at, strings.Join(cs, ", "))
		}
	}
	if m.openCasts > 0 {
		add("%d lượt ném không có kết quả (server dừng giữa lượt, hoặc bản ghi bị thiếu).", m.openCasts)
	}
	add("Giờ của dấu lấy từ máy chạy `ptmark`, giờ sự kiện từ máy chạy server; hai máy khác nhau thì phải đồng bộ giờ.")
	for _, s := range warn {
		b.WriteString("- " + s + "\n")
	}
	b.WriteString("\n")
}

func guessCmd(kind string) string {
	if kind == playtest.MarkGuessFight {
		return "G"
	}
	return "g"
}

func castLabel(c *castRec) string { return fmt.Sprintf("%s %s #%d", c.part.who, c.part.name, c.n) }

// buildTable is pack 5.1: one row per server run.
func buildTable(b *strings.Builder, m *model, o options) {
	b.WriteString("## Bản build và cấu hình (một dòng mỗi lần chạy server)\n\n")
	rows := [][]string{}
	for _, f := range m.in.files {
		h := f.header
		rev := orDash(short(h.VCSRevision, 12))
		if h.VCSModified {
			rev += " (có sửa chưa commit)"
		}
		origin := "—"
		if h.Clock.DayLengthS > 0 {
			origin = fmt.Sprintf("%d (%s), ngày %d s", h.Clock.OriginUnixS, time.Unix(h.Clock.OriginUnixS, 0).In(o.loc).Format("2006-01-02 15:04:05"), h.Clock.DayLengthS)
		}
		var zones []string
		for _, z := range h.Zones {
			zones = append(zones, z.ID)
		}
		rows = append(rows, []string{dateClock(f.headerT, o.loc), "`" + f.name + "`", orDash(strings.Join(h.GameData.Fixtures, ",")),
			"`" + orDash(h.GameData.SHA256) + "`", rev, orDash(h.Commit) + " / " + orDash(h.Version), origin, strings.Join(zones, ", ")})
	}
	table(b, []string{"Khởi động", "Tệp", "Fixture", "game-data sha256", "Revision (vcs)", "Commit / version", "`originUnixS`, độ dài ngày", "Khu vực"}, rows)
}

func short(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func partsTable(b *strings.Builder, ps []*part, o options) {
	b.WriteString("## Các phần\n\n")
	rows := [][]string{}
	for _, p := range ps {
		entered := "—"
		if p.enteredT != 0 {
			entered = clock(p.enteredT, o.loc) + " (" + signedDur(p.enteredT-p.start) + ")"
		}
		end := "chưa kết thúc"
		if p.end != open {
			end = clock(p.end, o.loc)
			if !p.ended {
				end += " (dấu `p` sau)"
			}
		}
		rows = append(rows, []string{p.who, p.name, orDash(p.config), dateClock(p.start, o.loc), entered, end,
			durOrDash(p.start, partEnd(p)), strconv.Itoa(len(p.casts)), strconv.Itoa(len(p.rejected)), strconv.Itoa(len(p.files))})
	}
	table(b, []string{"Người", "Phần", "Cấu hình", "Dấu `p` (ngày giờ)", "Vào hồ", "Kết thúc", "Thời lượng", "Lượt ném", "Ném bị từ chối", "Tệp server"}, rows)
}

type tally struct {
	casts, landed, lineBreak, hookLost, early, late, stolen, retrieved, abandoned int
}

func (t *tally) add(c *castRec) {
	t.casts++
	if c.result == nil {
		return
	}
	switch c.result.Outcome {
	case "LANDED":
		t.landed++
	case "LINE_BREAK":
		t.lineBreak++
	case "HOOK_LOST":
		t.hookLost++
	case "MISS_EARLY":
		t.early++
	case "MISS_LATE":
		t.late++
	case "BAIT_STOLEN":
		t.stolen++
	case "RETRIEVED":
		t.retrieved++
	case "ABANDONED":
		t.abandoned++
	}
}

func (t *tally) hits() int    { return t.landed + t.lineBreak + t.hookLost }
func (t *tally) strikes() int { return t.hits() + t.early + t.late }

func (t *tally) rateDN() string { return rate(t.hits(), t.strikes(), 10) }
func (t *tally) rate3S() string { return rate(t.hits(), t.strikes()+t.stolen, 0) }

// value3S is TL-3S as a fraction; ok false without any bite.
func (t *tally) value3S() (float64, bool) {
	d := t.strikes() + t.stolen
	if d == 0 {
		return 0, false
	}
	return float64(t.hits()) / float64(d), true
}

// rate is "67 % (6/9)", with "ít dữ liệu" under low.
func rate(n, d, low int) string {
	if d == 0 {
		return "—"
	}
	s := fmt.Sprintf("%s (%d/%d)", pct(float64(n)/float64(d)), n, d)
	if d < low {
		s += " ít dữ liệu"
	}
	return s
}

func tallyOf(casts []*castRec, keep func(*castRec) bool) tally {
	var t tally
	for _, c := range casts {
		if keep == nil || keep(c) {
			t.add(c)
		}
	}
	return t
}

func allCasts(ps []*part) []*castRec {
	var out []*castRec
	for _, p := range ps {
		out = append(out, p.casts...)
	}
	return out
}

func medianCell(v []float64, decimals int) string {
	m, ok := median(v)
	if !ok {
		return "—"
	}
	return fmt.Sprintf("%s (n=%d)", num(m, decimals), len(v))
}

func waitsOf(casts []*castRec) (waits, retrieves []float64) {
	for _, c := range casts {
		if v, ok := waitS(c); ok {
			waits = append(waits, v)
		}
		if v, ok := retrieveS(c); ok {
			retrieves = append(retrieves, v)
		}
	}
	return waits, retrieves
}

func emptyStrikes(casts []*castRec) int {
	n := 0
	for _, c := range casts {
		if c.bite == nil && c.strikeAny != nil && c.strikeAny.Phase == "WAITING" {
			n++
		}
	}
	return n
}

func refusedLabel(reason string) string {
	if reason == "" {
		return "vào nước"
	}
	return "bị từ chối: " + strings.TrimPrefix(reason, "REASON_")
}

// lateP marks the first-fish cells of a part whose p mark came after the
// player was already in the lake or had already cast: the times may be
// shorter than what the player lived through (see the warnings).
const latePTag = " ⚠ dấu p trễ"

func lateP(m *model, p *part) bool { return p.enteredOutside || m.beforeFirst[p] != nil }

func summaryTable(b *strings.Builder, m *model, ps []*part) {
	b.WriteString("## Tổng hợp theo phần\n\n")
	rows := [][]string{}
	for _, p := range ps {
		t := tallyOf(p.casts, nil)
		first, refused := firstAttempt(p)
		fish := firstLanded(p)
		enterToFish, castToFish, firstCast := "—", "—", "—"
		if first != 0 {
			firstCast = refusedLabel(refused)
		}
		if fish != 0 {
			if p.enteredT != 0 {
				enterToFish = dur(fish - p.enteredT)
			}
			castToFish = dur(fish - first)
		}
		if lateP(m, p) {
			enterToFish, castToFish = enterToFish+latePTag, castToFish+latePTag
		}
		waits, retrieves := waitsOf(p.casts)
		rows = append(rows, []string{p.who, p.name, orDash(p.config), enterToFish, castToFish, firstCast, strconv.Itoa(t.casts), strconv.Itoa(len(p.rejected)),
			strconv.Itoa(t.landed), strconv.Itoa(t.lineBreak), strconv.Itoa(t.hookLost), strconv.Itoa(t.early), strconv.Itoa(t.late),
			strconv.Itoa(t.stolen), strconv.Itoa(t.retrieved), strconv.Itoa(t.abandoned), strconv.Itoa(emptyStrikes(p.casts)),
			t.rateDN(), t.rate3S(), medianCell(waits, 1), medianCell(retrieves, 1)})
	}
	table(b, []string{"Người", "Phần", "Cấu hình", "Vào hồ → cá đầu tiên", "Ném đầu → cá đầu tiên", "Lần ném đầu", "Lượt ném", "Bị từ chối",
		"Lên bờ", "Đứt dây", "Sổng", "Giật sớm", "Giật muộn", "Mất mồi", "Thu cần", "Bỏ dở", "Giật khi không có cắn",
		"TL-DN", "TL-3S", "Chờ trung vị (s)", "Thu không cắn, trung vị (s)"}, rows)
	latePNote(b, m, ps)
}

// latePNote explains the tag under a table that used it.
func latePNote(b *strings.Builder, m *model, ps []*part) {
	for _, p := range ps {
		if lateP(m, p) {
			b.WriteString("\"" + strings.TrimSpace(latePTag) + "\": dấu `p` gõ sau khi người chơi đã vào hồ hoặc đã ném (xem phần cảnh báo); thời gian tới cá đầu tiên có thể ngắn hơn thực tế, không dùng làm bằng chứng cho ngưỡng.\n\n")
			return
		}
	}
}

func castsTable(b *strings.Builder, ps []*part) {
	b.WriteString("## Từng lượt\n\n")
	b.WriteString("Đứng: vị trí người chơi lúc ném. Phao: chỗ phao (chì) chạm nước, vùng và khoảng cách tới bờ. Dấu hiệu: số dấu hiệu mặt nước server gửi cho người này từ lúc phao chạm nước tới lúc cắn (server không biết người chơi có thấy không).\n\n")
	rows := [][]string{}
	for _, p := range ps {
		for _, c := range p.casts {
			region, float, shore, wait, retr, outcome, fight, weight, after, class := "—", "—", "—", "—", "—", "chưa có", "—", "—", "—", ""
			if c.landed != nil {
				region = orDash(c.landed.Region)
				float = fmt.Sprintf("%s; %s", num(c.landed.FX, 1), num(c.landed.FZ, 1))
				shore = num(c.landed.ShoreM, 1)
			}
			if v, ok := waitS(c); ok {
				wait = num(v, 1)
			}
			if v, ok := retrieveS(c); ok {
				retr = num(v, 1)
			}
			species := speciesOf(c)
			if c.result != nil {
				outcome = c.result.Outcome
				if c.result.FightS > 0 {
					fight = num(c.result.FightS, 1)
				}
				if c.result.WeightG > 0 {
					weight = num(float64(c.result.WeightG)/1000, 2)
				}
				if struckEmpty(c) {
					outcome += " (giật lúc " + c.strikeAny.Phase + ")"
				}
			}
			if v, ok := strikeAfterWindowMs(c); ok {
				after = num(v, 0)
				class = strikeClass(c)
			}
			rows = append(rows, []string{p.who, p.name, strconv.Itoa(c.n), signedDur(c.castT - p.start),
				fmt.Sprintf("%s; %s", num(c.cast.X, 1), num(c.cast.Z, 1)), region, float, shore, c.cast.Method, c.cast.Bait,
				periodOf(c.header, c.cast.DayFrac) + " / " + weatherLabel(c.cast.Weather, c.cast.WeatherInt), wait, retr,
				counts(signsBefore(c), []string{"dimples", "bubbles", "swirl"}), outcome, orDash(species), weight, fight, after, orDash(class),
				orDash(c.guessSignal), orDash(c.guessFight)})
		}
	}
	table(b, []string{"Người", "Phần", "#", "Lúc", "Đứng (x; z)", "Vùng phao", "Phao (x; z)", "Phao cách bờ (m)", "Kỹ thuật", "Mồi",
		"Buổi / thời tiết", "Chờ (s)", "Thu không cắn (s)", "Dấu hiệu trước cắn", "Kết quả", "Loài", "Cân (kg)", "Fight (s)",
		"Giật − đầu cửa sổ (ms)", "Giật so với cửa sổ", "Đoán sau tín hiệu", "Đoán sau fight"}, rows)
}

type frac struct{ right, total, unknown int }

func (f frac) String() string {
	if f.total == 0 {
		return "—"
	}
	s := fmt.Sprintf("%d / %d", f.right, f.total)
	if f.unknown > 0 {
		s += fmt.Sprintf(" (%d không biết)", f.unknown)
	}
	return s
}

func (f frac) value() (float64, bool) {
	if f.total == 0 {
		return 0, false
	}
	return float64(f.right) / float64(f.total), true
}

func (f *frac) add(guess, truth string) {
	if guess == "" {
		return
	}
	f.total++
	switch guess {
	case truth:
		f.right++
	case playtest.GuessUnknown:
		f.unknown++
	}
}

// guessAcc is the guesses of a set of casts.
type guessAcc struct {
	bites, noSignal, noFight int
	signal, fight            frac
	bySpecies                map[string]*[2]frac
}

func guessesOf(casts []*castRec, keep func(*castRec) bool) guessAcc {
	a := guessAcc{bySpecies: map[string]*[2]frac{}}
	for _, c := range casts {
		if c.bite == nil || (keep != nil && !keep(c)) {
			continue
		}
		a.bites++
		truth := c.bite.Species
		a.signal.add(c.guessSignal, truth)
		a.fight.add(c.guessFight, truth)
		if c.guessSignal == "" {
			a.noSignal++
		}
		if c.guessFight == "" {
			a.noFight++
		}
		if a.bySpecies[truth] == nil {
			a.bySpecies[truth] = &[2]frac{}
		}
		a.bySpecies[truth][0].add(c.guessSignal, truth)
		a.bySpecies[truth][1].add(c.guessFight, truth)
	}
	return a
}

func (a guessAcc) speciesCell(sp string) string {
	f := a.bySpecies[sp]
	if f == nil {
		return "—"
	}
	return f[0].String() + "; " + f[1].String()
}

func guessTable(b *strings.Builder, m *model, ps []*part, o options) {
	b.WriteString("## Đoán loài\n\n")
	b.WriteString("Mỗi phần, mỗi kỹ thuật một dòng; chỉ các phần có dấu đoán. Cột loài: sau tín hiệu; sau fight. Dòng \"Tất cả\" gộp các phần cùng tên.\n\n")
	headers := []string{"Người", "Phần", "Cấu hình", "Kỹ thuật", "Cú cắn", "Sau tín hiệu: đúng / tổng", "Sau fight: đúng / tổng", "Cú cắn chưa đoán (tín hiệu; fight)"}
	for _, sp := range m.species {
		headers = append(headers, sp)
	}
	rows := [][]string{}
	row := func(who, name, config, method string, a guessAcc) {
		r := []string{who, name, config, method, strconv.Itoa(a.bites), a.signal.String(), a.fight.String(), fmt.Sprintf("%d; %d", a.noSignal, a.noFight)}
		for _, sp := range m.species {
			r = append(r, a.speciesCell(sp))
		}
		rows = append(rows, r)
	}
	type key struct{ name, method string }
	var pooled []key
	for _, p := range ps {
		for _, method := range methodsOf(p.casts) {
			a := guessesOf(p.casts, func(c *castRec) bool { return c.cast.Method == method })
			if a.signal.total+a.fight.total == 0 {
				continue
			}
			row(p.who, p.name, orDash(p.config), method, a)
			if k := (key{p.name, method}); !slices.Contains(pooled, k) {
				pooled = append(pooled, k)
			}
		}
	}
	for _, k := range pooled {
		a := guessesOf(allCasts(named(ps, k.name)), func(c *castRec) bool { return c.cast.Method == k.method })
		row("Tất cả", k.name, "", k.method, a)
	}
	table(b, headers, rows)

	// 3S section 8, first row: float fishing in C, after the fight.
	c := guessesOf(allCasts(named(ps, o.names.c)), func(c *castRec) bool { return c.cast.Method == "float" })
	if v, ok := c.fight.value(); ok {
		lowest, lowestV := "", 2.0
		for _, sp := range m.species {
			if f := c.bySpecies[sp]; f != nil {
				if x, ok := f[1].value(); ok && x < lowestV {
					lowest, lowestV = sp, x
				}
			}
		}
		fmt.Fprintf(b, "3S C (%s, câu phao, sau fight, gộp mọi người; nhãn **fixture**, gói mục 0): %s đúng (%s), cần ≥ 2/3. Loài thấp nhất: %s %s, cần ≥ 1/2.\n\n",
			o.names.c, c.fight.String(), pct(v), lowest, pct(lowestV))
	}
}

func methodsOf(casts []*castRec) []string {
	var out []string
	for _, c := range casts {
		if !slices.Contains(out, c.cast.Method) {
			out = append(out, c.cast.Method)
		}
	}
	return out
}

// threeSTable: 3S section 8, the rows about part A and the waits of A, B.
func threeSTable(b *strings.Builder, m *model, ps []*part, o options) {
	n := o.names
	fmt.Fprintf(b, "## 3S: cá đầu tiên và thời gian chờ (%s, %s)\n\n", n.a, n.b)
	b.WriteString("Ngưỡng 3S mục 8: ≥ 4/5 người có cá trong 3 phút tính từ lần ném đầu (A); trung vị chờ mọi lượt của A, B trong 20–45 s.\n\n")
	rows := [][]string{}
	within, people := 0, 0
	var allWaits, allRetr []float64
	for _, who := range whoOrder(named(ps, n.a, n.b)) {
		toFish, fromCast, firstCast, ok3 := "—", "—", "—", "—"
		if as := ofWho(named(ps, n.a), who); len(as) > 0 {
			p := as[0]
			people++
			first, refused := firstAttempt(p)
			if first != 0 {
				firstCast = refusedLabel(refused)
			}
			ok3 = "không"
			if fish := firstLanded(p); fish != 0 && first != 0 {
				if p.enteredT != 0 {
					toFish = dur(fish - p.enteredT)
				}
				fromCast = dur(fish - first)
				if fish-first <= 180_000 {
					ok3 = "có"
					within++
				}
			}
			if lateP(m, p) {
				toFish, fromCast, ok3 = toFish+latePTag, fromCast+latePTag, ok3+latePTag
			}
		}
		waits, retr := waitsOf(allCasts(ofWho(named(ps, n.a, n.b), who)))
		allWaits, allRetr = append(allWaits, waits...), append(allRetr, retr...)
		rows = append(rows, []string{who, toFish, fromCast, firstCast, ok3, medianCell(waits, 1), medianCell(retr, 1)})
	}
	if people > 0 {
		rows = append(rows, []string{"Tất cả", "", "", "", fmt.Sprintf("%d / %d", within, people), medianCell(allWaits, 1), medianCell(allRetr, 1)})
	}
	table(b, []string{"Người", "A: vào hồ → cá đầu tiên", "A: ném đầu → cá đầu tiên", "A: lần ném đầu", "A: cá trong 3 phút từ ném đầu",
		"A+B: chờ trung vị (s)", "A+B: thu không cắn, trung vị (s)"}, rows)
	latePNote(b, m, named(ps, n.a))
}

// bottomTable: 3S bottom fishing, P1, P2, P4, P5, P6 (3S sections 1, 6, 8).
func bottomTable(b *strings.Builder, ps []*part, o options) {
	n := o.names
	b.WriteString("## Câu đáy (3S D, E, F, G)\n\n")
	fmt.Fprintf(b, "P1: đoán sau tín hiệu (`g`) ở %s, bỏ %s s đầu (học), chỉ người có ≥ 9 cú cắn được tính. P4: `MISS_EARLY` của trắm ở nửa đầu / nửa sau %s. P5, P6 dùng **TL-3S**. P5: giật khi không có cắn ở %s, số lần và số lần mỗi 10 phút. P3 (inset, ngọn cần, keng → giật) chỉ bộ ghi lượt câu ở trình duyệt có.\n\n",
		n.d, num(o.p1LearnS, 0), n.d, n.g)
	rows := [][]string{}
	var p1 []float64
	var d5, g5, fb, ff tally
	isBottom := func(c *castRec) bool { return c.cast.Method == "bottom" }
	for _, who := range whoOrder(named(ps, n.d, n.e, n.f, n.g)) {
		ds, es, fs, gs := ofWho(named(ps, n.d), who), ofWho(named(ps, n.e), who), ofWho(named(ps, n.f), who), ofWho(named(ps, n.g), who)
		// P1.
		p1Cell, eligible := "—", "—"
		if len(ds) > 0 {
			a := guessesOf(allCasts(ds), func(c *castRec) bool {
				return isBottom(c) && c.biteT >= c.part.start+int64(o.p1LearnS*1000)
			})
			var cells []string
			for _, sp := range speciesKeys(a.bySpecies) {
				cells = append(cells, sp+" "+a.bySpecies[sp][0].String())
			}
			p1Cell = a.signal.String()
			if len(cells) > 0 {
				p1Cell += " (" + strings.Join(cells, ", ") + ")"
			}
			eligible = fmt.Sprintf("không (%d cú)", a.bites)
			if a.bites >= 9 {
				eligible = fmt.Sprintf("có (%d cú)", a.bites)
				if v, ok := a.signal.value(); ok {
					p1 = append(p1, v)
				}
			}
		}
		// P2.
		p2 := "—"
		if len(es) > 0 {
			fl, bt := 0, 0
			for _, c := range allCasts(es) {
				if isBottom(c) {
					bt++
				} else {
					fl++
				}
			}
			p2 = fmt.Sprintf("%d / %d", fl, bt)
		}
		// P4.
		p4 := "—"
		if len(ds) > 0 {
			var h [2]int
			for _, p := range ds {
				mid := p.start + (partEnd(p)-p.start)/2
				for _, c := range p.casts {
					if c.result != nil && c.result.Outcome == "MISS_EARLY" && speciesOf(c) == "grass_carp" {
						h[btoi(c.castT >= mid)]++
					}
				}
			}
			p4 = fmt.Sprintf("%d / %d", h[0], h[1])
		}
		// P5.
		td, tg := tallyOf(allCasts(ds), isBottom), tallyOf(allCasts(gs), isBottom)
		d5, g5 = addTally(d5, td), addTally(g5, tg)
		p5 := td.rate3S() + " / " + tg.rate3S() + delta(td, tg)
		p5empty := "—"
		if len(gs) > 0 {
			var span int64
			for _, p := range gs {
				span += partEnd(p) - p.start
			}
			e := emptyStrikes(allCasts(gs))
			p5empty = strconv.Itoa(e)
			if span > 0 {
				p5empty += " (" + num(float64(e)/(float64(span)/600_000), 1) + " / 10 phút)"
			}
		}
		// P6.
		tfb := tallyOf(allCasts(fs), isBottom)
		tff := tallyOf(allCasts(fs), func(c *castRec) bool { return !isBottom(c) })
		fb, ff = addTally(fb, tfb), addTally(ff, tff)
		p6 := tfb.rate3S() + " / " + tff.rate3S() + delta(tff, tfb)
		rows = append(rows, []string{who, p1Cell, eligible, p2, p4, p5, p5empty, p6})
	}
	if len(rows) > 0 {
		p1All := "—"
		if v, ok := median(p1); ok {
			p1All = fmt.Sprintf("trung vị %s trên %d người", pct(v), len(p1))
		}
		rows = append(rows, []string{"Tất cả", p1All, "", "", "", d5.rate3S() + " / " + g5.rate3S() + delta(d5, g5), "", fb.rate3S() + " / " + ff.rate3S() + delta(ff, fb)})
	}
	table(b, []string{"Người", "P1 (" + n.d + "): đúng / tổng (theo loài)", "P1: tính vào trung vị", "P2 (" + n.e + "): ném phao / đáy",
		"P4 (" + n.d + "): giật sớm trắm, nửa đầu / nửa sau", "P5: trúng " + n.d + " / " + n.g + " (đáy, TL-3S), chênh",
		"P5: giật khi không có cắn (" + n.g + ")", "P6 (" + n.f + "): trúng đáy / phao (TL-3S), chênh"}, rows)
	b.WriteString("Ngưỡng 3S mục 8: P1 trung vị ≥ 70 %; P5 đêm mưa không thấp hơn ngày quang quá 15 điểm, giật nhầm do âm nền ≤ 1 lần mỗi người mỗi 10 phút (server chỉ đếm cú giật khi không có cắn; vì sao giật thì người điều phối ghi); P6 đáy không thấp hơn phao quá 10 điểm.\n\n")
}

// delta is " (−12 điểm)": b minus a in points, when both have bites.
func delta(a, b tally) string {
	x, ok1 := a.value3S()
	y, ok2 := b.value3S()
	if !ok1 || !ok2 {
		return ""
	}
	return " (" + signedNum((y-x)*100, 0) + " điểm)"
}

func addTally(a, b tally) tally {
	return tally{a.casts + b.casts, a.landed + b.landed, a.lineBreak + b.lineBreak, a.hookLost + b.hookLost, a.early + b.early,
		a.late + b.late, a.stolen + b.stolen, a.retrieved + b.retrieved, a.abandoned + b.abandoned}
}

func btoi(v bool) int {
	if v {
		return 1
	}
	return 0
}

func speciesKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// clTable: the snakehead script's table "Theo người" and its section 8.
func clTable(b *strings.Builder, ps []*part, o options) {
	n, sh := o.names, o.snakehead
	fmt.Fprintf(b, "## Cá lóc: P-L1, P-L2, P-L3 (%s, %s, %s)\n\n", n.c, n.cl1, n.cl2)
	fmt.Fprintf(b, "P-L1: đoán ba loài cũ sau fight (`G`), %s so với %s của cùng người; khoảng cách tính từ dấu `p` của %s tới dấu `p` của %s. P-L3: đoán đúng cá lóc sau fight trên các cú cá lóc của %s. P-L2: chỉ phần %s, từ cú cá lóc thứ 7 của phần, chỉ người có ≥ 10 cú cá lóc trong phần; dính = `LANDED`, `LINE_BREAK`, `HOOK_LOST` (không tính `ABANDONED`).\n\n",
		n.cl1, n.c, n.c, n.cl1, n.cl1, n.cl2)
	old := func(c *castRec) bool { return c.bite != nil && c.bite.Species != sh }
	rows := [][]string{}
	var diffs []float64
	var pl3 frac
	var pooledN, pooledEarly, pooledHooked int
	for _, who := range whoOrder(named(ps, n.c, n.cl1, n.cl2)) {
		cs, c1, c2 := ofWho(named(ps, n.c), who), ofWho(named(ps, n.cl1), who), ofWho(named(ps, n.cl2), who)
		base := guessesOf(allCasts(cs), old).fight
		now := guessesOf(allCasts(c1), old).fight
		diff, gap := "—", "—"
		if x, ok := base.value(); ok {
			if y, ok := now.value(); ok {
				diff = signedNum((y-x)*100, 0) + " điểm"
				diffs = append(diffs, (y-x)*100)
			}
		}
		if len(cs) > 0 && len(c1) > 0 {
			gap = longDur(c1[0].start - cs[0].start)
		}
		pl1Bites, pl1Time := 0, int64(0)
		for _, p := range c1 {
			pl1Time += partEnd(p) - p.start
			for _, c := range p.casts {
				if c.bite != nil {
					pl1Bites++
				}
			}
		}
		snake := guessesOf(allCasts(c1), func(c *castRec) bool { return c.bite != nil && c.bite.Species == sh })
		f3 := frac{}
		if s := snake.bySpecies[sh]; s != nil {
			f3 = s[1]
		}
		pl3.right, pl3.total, pl3.unknown = pl3.right+f3.right, pl3.total+f3.total, pl3.unknown+f3.unknown
		pl3Cell := f3.String()
		if snake.noFight > 0 {
			pl3Cell += fmt.Sprintf(", %d cú chưa đoán", snake.noFight)
		}
		// P-L2.
		var bites []*castRec
		var pl2Time int64
		for _, p := range c2 {
			pl2Time += partEnd(p) - p.start
			for _, c := range p.casts {
				if c.bite != nil && c.bite.Species == sh {
					bites = append(bites, c)
				}
			}
		}
		slices.SortStableFunc(bites, func(a, b *castRec) int { return cmpInt(a.biteT, b.biteT) })
		pl2 := "—"
		if len(c2) > 0 {
			nn, early, hooked := 0, 0, 0
			for i, c := range bites {
				if i < 6 || c.result == nil {
					continue
				}
				nn++
				if c.result.Outcome == "MISS_EARLY" {
					early++
				}
				if isHit(c.result.Outcome) {
					hooked++
				}
			}
			pl2 = fmt.Sprintf("n=%d: sớm %d, dính %d", nn, early, hooked)
			if nn > 0 {
				pl2 += fmt.Sprintf(" (%s / %s)", pct(float64(early)/float64(nn)), pct(float64(hooked)/float64(nn)))
			}
			if len(bites) >= 10 {
				pooledN, pooledEarly, pooledHooked = pooledN+nn, pooledEarly+early, pooledHooked+hooked
			} else {
				pl2 += ", không tính (dưới 10 cú)"
			}
		}
		rows = append(rows, []string{who, base.String(), now.String(), diff, gap, fmt.Sprintf("%d cú, %s", pl1Bites, durOrDash(0, pl1Time)),
			pl3Cell, fmt.Sprintf("%d cú, %s", len(bites), durOrDash(0, pl2Time)), pl2})
	}
	if len(rows) > 0 {
		pl1 := "—"
		if v, ok := median(diffs); ok {
			pl1 = "trung vị " + signedNum(v, 0) + " điểm"
		}
		pl3Cell := pl3.String()
		if v, ok := pl3.value(); ok {
			pl3Cell += " = " + pct(v)
		}
		pl2 := "—"
		if pooledN > 0 {
			pl2 = fmt.Sprintf("n=%d: sớm %s, dính %s", pooledN, pct(float64(pooledEarly)/float64(pooledN)), pct(float64(pooledHooked)/float64(pooledN)))
		}
		rows = append(rows, []string{"Tất cả", "", "", pl1, "", "", pl3Cell, "", pl2})
	}
	table(b, []string{"Người", "Đoán ba loài cũ sau fight, " + n.c, "P-L1: đoán ba loài cũ sau fight, " + n.cl1, "P-L1: chênh",
		"Từ " + n.c + " tới " + n.cl1, "P-L1: số cú, thời gian", "P-L3: cá lóc đúng sau fight / tổng", "P-L2: số cú cá lóc, thời gian",
		"P-L2: từ cú thứ 7, giật sớm / dính"}, rows)
	b.WriteString("Ngưỡng CL mục 8: P-L1 chênh không thấp hơn −10 điểm (trung vị); P-L2 giật sớm ≤ 35 % và dính ≥ 50 % (gộp); P-L3 ≥ 80 %. P-L1 có thể bị đánh giá lạc quan vì người chơi đã câu ba loài ở B3 giữa hai lần đo (gói mục 0).\n\n")
}

// snakeheadTable classifies the snakehead strikes of every part by the
// plunge's phases.
func snakeheadTable(b *strings.Builder, ps []*part, o options) {
	fmt.Fprintf(b, "## Cá lóc: giật lúc nào (`%s`)\n\n", o.snakehead)
	b.WriteString("Mỗi phần có cú cá lóc một dòng. Chỉ xếp loại cú cắn ở câu phao (lao phao, chìm, nổi lại); cú cắn ở câu đáy đếm riêng, không xếp. Nổi lại → giật: giật trừ lúc phao nổi lại (đầu cửa sổ), theo giờ server; bộ ghi lượt câu đo `surfaceToStrikeMs` theo tiếng \"lóc\" ở client.\n\n")
	rows := [][]string{}
	for _, p := range ps {
		cnt := map[string]int{}
		bites, bottom := 0, 0
		var after []float64
		for _, c := range p.casts {
			if c.bite == nil || c.bite.Species != o.snakehead {
				continue
			}
			if c.cast.Method != "float" {
				bottom++
				continue
			}
			bites++
			k := plungeClass(c)
			cnt[k]++
			if k == plungeAfter || k == plungeLate {
				if v, ok := strikeAfterWindowMs(c); ok {
					after = append(after, v)
				}
			}
		}
		if bites+bottom == 0 {
			continue
		}
		rows = append(rows, []string{p.who, p.name, orDash(p.config), strconv.Itoa(bites), strconv.Itoa(cnt[plungeBefore]), strconv.Itoa(cnt[plungeUnder]),
			strconv.Itoa(cnt[plungeAfter]), strconv.Itoa(cnt[plungeLate]), strconv.Itoa(cnt[plungeNone]), medianCell(after, 0), strconv.Itoa(bottom)})
	}
	table(b, []string{"Người", "Phần", "Cấu hình", "Cú cá lóc (phao)", "Giật trước khi chìm", "Giật lúc chìm", "Giật sau khi nổi lại", "Giật muộn", "Không giật", "Nổi lại → giật, trung vị (ms)", "Cú cá lóc ở câu đáy (không xếp)"}, rows)
}

// standAngle is the angle of the standing point around the arc's center,
// degrees in [0, 360), as World.PointAt measures it (x = cx + r cos θ,
// z = cz + r sin θ).
func standAngle(x, z float64, a arcFilter) float64 {
	d := math.Atan2(z-a.cz, x-a.cx) * 180 / math.Pi
	return math.Mod(d+360, 360)
}

func (a arcFilter) holds(x, z float64) bool {
	d := standAngle(x, z, a)
	if a.from <= a.to {
		return d >= a.from && d <= a.to
	}
	return d >= a.from || d <= a.to
}

// t12dTable: the snakehead script, part 3.
func t12dTable(b *strings.Builder, ps []*part, o options) {
	n := o.names
	fmt.Fprintf(b, "## T12d (%s)\n\n", n.cl3)
	fmt.Fprintf(b, "Lượt ném trong buổi %s, phao rơi ở vùng %s. Kịch bản CL phần 3 định nghĩa mép sậy bằng chỗ đứng (cung 200–219° quanh tâm hồ (0; 60)); báo cáo lọc theo vùng phao rơi, nên lượt đứng đúng cung mà phao rơi ra ngoài vùng bị bỏ (cột \"Bỏ: phao ngoài vùng\"). Lọc thêm theo chỗ đứng: `-t12d-arc=200,219`. ",
		strings.Join(o.t12dPeriods, ", "), strings.Join(o.t12dRegions, ", "))
	if o.t12dArc != nil {
		a := o.t12dArc
		fmt.Fprintf(b, "Thêm lọc chỗ đứng (`-t12d-arc`): góc chỗ đứng lúc ném quanh (%s; %s) trong %s–%s°; lượt ngoài cung ở cột \"Bỏ: đứng ngoài cung\". ", num(a.cx, 1), num(a.cz, 1), num(a.from, 0), num(a.to, 0))
	}
	b.WriteString("Bỏ lượt kết thúc vì giật khi không có cắn. Thu cần không cắn: `RETRIEVED` không có cắn và không giật; thời gian tính từ lúc phao chạm nước. Chỉ quan sát, không có ngưỡng.\n\n")
	rows := [][]string{}
	var allN, allR, allX, allOut, allArc int
	var allS []float64
	for _, who := range whoOrder(named(ps, n.cl3)) {
		nn, r, x, out, arc := 0, 0, 0, 0, 0
		var secs []float64
		for _, c := range allCasts(ofWho(named(ps, n.cl3), who)) {
			if c.result == nil || c.landed == nil || !slices.Contains(o.t12dPeriods, periodOf(c.header, c.cast.DayFrac)) {
				continue
			}
			if o.t12dArc != nil && !o.t12dArc.holds(c.cast.X, c.cast.Z) {
				arc++
				continue
			}
			if !slices.Contains(o.t12dRegions, c.landed.Region) {
				out++
				continue
			}
			if struckEmpty(c) {
				x++
				continue
			}
			nn++
			if v, ok := retrieveS(c); ok {
				r++
				secs = append(secs, v)
			}
		}
		allN, allR, allX, allS = allN+nn, allR+r, allX+x, append(allS, secs...)
		allOut, allArc = allOut+out, allArc+arc
		row := []string{who, strconv.Itoa(nn), rate(r, nn, 0), medianCell(secs, 1), strconv.Itoa(x), strconv.Itoa(out)}
		if o.t12dArc != nil {
			row = append(row, strconv.Itoa(arc))
		}
		rows = append(rows, row)
	}
	if len(rows) > 0 {
		row := []string{"Tất cả", strconv.Itoa(allN), rate(allR, allN, 0), medianCell(allS, 1), strconv.Itoa(allX), strconv.Itoa(allOut)}
		if o.t12dArc != nil {
			row = append(row, strconv.Itoa(allArc))
		}
		rows = append(rows, row)
	}
	head := []string{"Người", "Lượt tính", "Thu cần không cắn / tổng", "Phao chạm nước → thu, trung vị (s)", "Bỏ: giật khi không có cắn", "Bỏ: phao ngoài vùng"}
	if o.t12dArc != nil {
		head = append(head, "Bỏ: đứng ngoài cung")
	}
	table(b, head, rows)
}

func periodTable(b *strings.Builder, m *model, ps []*part, o options) {
	b.WriteString("## Theo buổi và thời tiết (TL-DN)\n\n")
	fmt.Fprintf(b, "Một dòng mỗi phần × buổi × thời tiết. Các dòng Q2 gộp mọi người, chỉ các phần %s (DN 6.2), kèm chênh so với day / clear. Cường độ là trung bình của các lượt.\n\n", strings.Join(o.names.dnQ2, ", "))
	type key struct {
		p               *part
		period, weather string
	}
	type acc struct {
		t      tally
		inten  []float64
		landed map[string]int
	}
	accs := map[key]*acc{}
	var keys []key
	addTo := func(k key, c *castRec) {
		a := accs[k]
		if a == nil {
			a = &acc{landed: map[string]int{}}
			accs[k] = a
			keys = append(keys, k)
		}
		a.t.add(c)
		a.inten = append(a.inten, c.cast.WeatherInt)
		if c.result != nil && c.result.Outcome == "LANDED" {
			a.landed[c.result.Species]++
		}
	}
	for _, p := range ps {
		for _, c := range p.casts {
			addTo(key{p, periodOf(c.header, c.cast.DayFrac), orDash(c.cast.Weather)}, c)
		}
	}
	nPart := len(keys)
	for _, c := range allCasts(named(ps, o.names.dnQ2...)) {
		addTo(key{nil, periodOf(c.header, c.cast.DayFrac), orDash(c.cast.Weather)}, c)
	}
	var base *acc
	for _, k := range keys[nPart:] {
		if k.period == "day" && k.weather == "clear" {
			base = accs[k]
		}
	}
	rows := [][]string{}
	for i, k := range keys {
		a := accs[k]
		var sum float64
		for _, v := range a.inten {
			sum += v
		}
		who, name, d := "Q2: tất cả", "", ""
		if i < nPart {
			who, name = k.p.who, k.p.name
		} else if base != nil && base.t.strikes() > 0 && a.t.strikes() > 0 {
			x := float64(base.t.hits()) / float64(base.t.strikes())
			y := float64(a.t.hits()) / float64(a.t.strikes())
			d = signedNum((y-x)*100, 0) + " điểm"
		}
		rows = append(rows, []string{who, name, k.period, k.weather, num(sum/float64(len(a.inten)), 2), strconv.Itoa(a.t.casts),
			strconv.Itoa(a.t.strikes()), strconv.Itoa(a.t.hits()), strconv.Itoa(a.t.early), strconv.Itoa(a.t.late),
			strconv.Itoa(a.t.stolen), a.t.rateDN(), orDash(d), counts(a.landed, m.species)})
	}
	table(b, []string{"Người", "Phần", "Buổi", "Thời tiết", "Cường độ", "Lượt ném", "Giật", "Trúng", "Hụt sớm", "Hụt muộn", "Mồi bị rỉa", "TL-DN", "Chênh so với day / clear", "Lên bờ"}, rows)
	b.WriteString("Ngưỡng DN Q2: đêm và mưa chênh ≤ 10 điểm so với ngày quang.\n\n")
}

// crowdTable: CROWD criterion 2 (docs/content/fish-ai/crowding.md).
func crowdTable(b *strings.Builder, ps []*part, o options) {
	n := o.names
	lim := num(o.crowdLimitS, 0)
	gap := num(o.crowdGapS, 0)
	fmt.Fprintf(b, "## Đông người: chuỗi chờ (%s, CROWD)\n\n", n.crowd)
	fmt.Fprintf(b, "Chuỗi chờ như định nghĩa ở trên. Quá %s s / tổng: chuỗi xong dài hơn %s s, cộng chuỗi dở đã dài hơn %s s, trên tổng chuỗi xong cộng các chuỗi dở đó (chuỗi dở ngắn hơn chưa biết kết cục, không tính); đây là số chính, đúng định nghĩa của bài đo. Đứng: trung vị vị trí lúc ném. Người điều phối ghi ai ngồi giữa (gói G1 bước 2). Ngưỡng: ghế giữa quá %s s ≤ 12 %%.\n\n", lim, lim, lim, lim)
	fmt.Fprintf(b, "Bài đo cho bot ném lại ngay; người thật có lúc để phao trên bờ. Không phao: tổng thời gian trong các chuỗi từ lúc thu dây tới lúc phao sau chạm nước. Chuỗi có khoảng > %s s: số chuỗi có ít nhất một khoảng không phao dài hơn %s s (`-crowd-gap-s`, giả định). Các chuỗi này dài ra vì người chơi, không vì cá; đọc số chính cùng hai cột này.\n\n", gap, gap)
	rows := [][]string{}
	var all []chain
	for _, who := range whoOrder(named(ps, n.crowd)) {
		var cs []chain
		var xs, zs, retr []float64
		for _, p := range ofWho(named(ps, n.crowd), who) {
			cs = append(cs, chains(p)...)
			for _, cr := range p.casts {
				xs, zs = append(xs, cr.cast.X), append(zs, cr.cast.Z)
			}
			_, r := waitsOf(p.casts)
			retr = append(retr, r...)
		}
		all = append(all, cs...)
		x, _ := median(xs)
		z, _ := median(zs)
		pos := "—"
		if len(xs) > 0 {
			pos = num(x, 1) + "; " + num(z, 1)
		}
		rows = append(rows, crowdRow(who, pos, cs, retr, o))
	}
	if len(rows) > 1 {
		rows = append(rows, crowdRow("Tất cả", "", all, nil, o))
	}
	table(b, []string{"Người", "Đứng (x; z)", "Chuỗi xong", "Chờ chuỗi, trung vị (s)", "Dài nhất (s)", "Chuỗi dở lúc hết phần (s)", "Quá " + lim + " s / tổng", "Không phao trong chuỗi (s)", "Chuỗi có khoảng > " + gap + " s", "Thu không cắn, trung vị (s)"}, rows)
}

func crowdRow(who, pos string, cs []chain, retr []float64, o options) []string {
	over, total := 0, 0
	longest, idle := 0.0, 0.0
	gaps := 0
	var closed []float64
	var op []string
	for _, c := range cs {
		idle += c.idleS
		if c.maxGapS > o.crowdGapS {
			gaps++
		}
		if c.open {
			op = append(op, num(c.waitS, 0))
			if c.waitS > o.crowdLimitS {
				over++
				total++
			}
			continue
		}
		closed = append(closed, c.waitS)
		total++
		if c.waitS > o.crowdLimitS {
			over++
		}
		longest = max(longest, c.waitS)
	}
	long := "—"
	if len(closed) > 0 {
		long = num(longest, 0)
	}
	idleCell, gapCell := "—", "—"
	if len(cs) > 0 {
		idleCell, gapCell = num(idle, 0), strconv.Itoa(gaps)+" / "+strconv.Itoa(len(cs))
	}
	return []string{who, pos, strconv.Itoa(len(closed)), medianCell(closed, 0), long, orDash(strings.Join(op, ", ")), rate(over, total, 0), idleCell, gapCell, medianCell(retr, 1)}
}

func baitTable(b *strings.Builder, m *model, ps []*part) {
	b.WriteString("## Theo mồi\n\n")
	b.WriteString("Cá cắn gồm cả cú mất mồi và giật trượt (loài của cú cắn).\n\n")
	rows := [][]string{}
	for _, p := range ps {
		var baits []string
		casts, bites := map[string]int{}, map[string]map[string]int{}
		landed := map[string]map[string]int{}
		for _, c := range p.casts {
			bt := c.cast.Bait
			if casts[bt] == 0 {
				baits = append(baits, bt)
				bites[bt], landed[bt] = map[string]int{}, map[string]int{}
			}
			casts[bt]++
			if c.bite != nil {
				bites[bt][c.bite.Species]++
			}
			if c.result != nil && c.result.Outcome == "LANDED" {
				landed[bt][c.result.Species]++
			}
		}
		for _, bt := range baits {
			nb := 0
			for _, k := range bites[bt] {
				nb += k
			}
			rows = append(rows, []string{p.who, p.name, orDash(p.config), bt, strconv.Itoa(casts[bt]), strconv.Itoa(nb),
				counts(bites[bt], m.species), counts(landed[bt], m.species)})
		}
	}
	table(b, []string{"Người", "Phần", "Cấu hình", "Mồi", "Lượt ném", "Cá cắn", "Cắn theo loài", "Lên bờ theo loài"}, rows)
}

func partCTable(b *strings.Builder, ps []*part, o options) {
	fmt.Fprintf(b, "## Phần C của DN (%s): nói \"cá\", nguồn phụ\n\n", o.names.dnC)
	fmt.Fprintf(b, "**Nguồn chính của Q5 là bộ đánh dấu DN 4.5 (`__dnmarks`, phím Insert, cùng đồng hồ với trang).** Bảng này chỉ là ước lượng phụ: dấu `f` gõ ở terminal chậm hơn lời người chơi, còn vòng nhỏ chỉ hiện %s s. Mỗi dấu `f` được lùi %s s (`-mark-lag-s`). Vòng nhỏ = lăn tăn trong %s s trước đó, hoặc cá quẫy mạnh (cường độ ≥ %s) trong %s s; vòng rộng = cá quẫy trong %s s; bọt hiện %s s (thời gian hiện theo `signField.ts`).\n\n",
		num(o.signSmallS, 2), num(o.markLagS, 1), num(o.signSmallS, 2), num(o.violentFrom, 2), num(o.signSplashS, 1), num(o.signWideS, 1), num(o.signBubblesS, 1))
	rows := [][]string{}
	for _, p := range ps {
		if len(p.fishSaid) == 0 {
			continue
		}
		var small, wideOnly, bubblesOnly, none int
		for _, t := range p.fishSaid {
			s, wd, bb := signsAt(p.signs, t-int64(o.markLagS*1000), o)
			switch {
			case s:
				small++
			case wd:
				wideOnly++
			case bb:
				bubblesOnly++
			default:
				none++
			}
		}
		end := partEnd(p)
		rows = append(rows, []string{p.who, p.name, strconv.Itoa(len(p.fishSaid)), strconv.Itoa(small), strconv.Itoa(wideOnly),
			strconv.Itoa(bubblesOnly), strconv.Itoa(none), num(signSeconds(p.signs, p.start, end, o), 0) + " / " + num(float64(end-p.start)/1000, 0)})
	}
	table(b, []string{"Người", "Phần", "Số lần nói \"cá\"", "Lúc đó có vòng nhỏ", "Chỉ có vòng rộng", "Chỉ có bọt", "Không có dấu hiệu nào", "Giây có dấu hiệu / thời lượng phần"}, rows)
}

// signsAt says which shapes were showing to the player at t.
func signsAt(signs []*event, t int64, o options) (small, wide, bubbles bool) {
	for _, ev := range signs {
		s := ev.d.(playtest.SignData)
		age := float64(t-ev.TMs) / 1000
		if age < 0 {
			continue
		}
		switch s.Kind {
		case "dimples":
			small = small || age <= o.signSmallS
		case "swirl":
			wide = wide || age <= o.signWideS
			small = small || (s.Intensity >= o.violentFrom && age <= o.signSplashS)
		case "bubbles":
			bubbles = bubbles || age <= o.signBubblesS
		}
	}
	return
}

// signSeconds is how long at least one sign showed between from and to.
func signSeconds(signs []*event, from, to int64, o options) float64 {
	type span struct{ a, b int64 }
	var spans []span
	for _, ev := range signs {
		s := ev.d.(playtest.SignData)
		life := o.signBubblesS
		switch s.Kind {
		case "dimples":
			life = o.signSmallS
		case "swirl":
			life = o.signWideS
		}
		a, z := ev.TMs, ev.TMs+int64(life*1000)
		a, z = max(a, from), min(z, to)
		if z > a {
			spans = append(spans, span{a, z})
		}
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].a < spans[j].a })
	var total, curA, curB int64
	for i, s := range spans {
		if i == 0 || s.a > curB {
			total += curB - curA
			curA, curB = s.a, s.b
			continue
		}
		curB = max(curB, s.b)
	}
	total += curB - curA
	return float64(total) / 1000
}

// notesTable: pack 5.5, the facilitator's o, h and n marks with the time
// in the part and the period and weather the server had then.
func notesTable(b *strings.Builder, m *model, ps []*part) {
	b.WriteString("## Ghi chú (dấu `o`, `h`, `n`)\n\n")
	kinds := map[string]string{playtest.MarkRemark: "người chơi nói", playtest.MarkHint: "gợi ý", playtest.MarkNote: "ghi chú"}
	rows := [][]string{}
	for _, p := range ps {
		for _, mk := range p.notes {
			when := "—"
			for _, ev := range p.tracks {
				if ev.TMs <= mk.TMs {
					d := ev.d.(playtest.TrackData)
					when = periodOf(&m.in.files[ev.file].header, d.DayFrac) + " / " + weatherLabel(d.Weather, d.WeatherInt)
				}
			}
			rows = append(rows, []string{p.who, p.name, signedDur(mk.TMs - p.start), when, kinds[mk.Kind], mk.Text})
		}
	}
	table(b, []string{"Người", "Phần", "Lúc", "Buổi / thời tiết", "Loại", "Nội dung"}, rows)
}

func positionsTable(b *strings.Builder, m *model, ps []*part) {
	b.WriteString("## Vị trí theo phút\n\n")
	b.WriteString("Vị trí (x; z, mét) và pha câu ở lần ghi đầu tiên (5 s một lần) trong mỗi phút kể từ dấu `p`, theo từng tên phần.\n\n")
	var names []string
	byName := map[string][]*part{}
	for _, p := range ps {
		if byName[p.name] == nil {
			names = append(names, p.name)
		}
		byName[p.name] = append(byName[p.name], p)
	}
	for _, name := range names {
		parts := byName[name]
		cells := map[int]map[*part]string{}
		periods := map[int]string{}
		maxMin := -1
		for _, p := range parts {
			for _, ev := range p.tracks {
				if ev.TMs < p.start || ev.TMs > partEnd(p) {
					continue
				}
				minute := int((ev.TMs - p.start) / 60_000)
				if cells[minute] == nil {
					cells[minute] = map[*part]string{}
				}
				if _, ok := cells[minute][p]; ok {
					continue
				}
				d := ev.d.(playtest.TrackData)
				cells[minute][p] = fmt.Sprintf("%s; %s (%s)", num(d.X, 1), num(d.Z, 1), d.Phase)
				if periods[minute] == "" {
					periods[minute] = periodOf(&m.in.files[ev.file].header, d.DayFrac) + " / " + weatherLabel(d.Weather, d.WeatherInt)
				}
				maxMin = max(maxMin, minute)
			}
		}
		if maxMin < 0 {
			continue
		}
		fmt.Fprintf(b, "### Phần %s\n\n", name)
		headers := []string{"Phút", "Buổi / thời tiết"}
		for _, p := range parts {
			headers = append(headers, p.who)
		}
		rows := [][]string{}
		for minute := 0; minute <= maxMin; minute++ {
			row := []string{strconv.Itoa(minute + 1), orDash(periods[minute])}
			for _, p := range parts {
				row = append(row, orDash(cells[minute][p]))
			}
			rows = append(rows, row)
		}
		table(b, headers, rows)
	}
}

// Formatting. Numbers use a decimal comma, as the playtest documents do.

func table(b *strings.Builder, headers []string, rows [][]string) {
	if len(rows) == 0 {
		b.WriteString("Không có dữ liệu.\n\n")
		return
	}
	b.WriteString("| " + strings.Join(escape(headers), " | ") + " |\n")
	b.WriteString("|" + strings.Repeat("---|", len(headers)) + "\n")
	for _, r := range rows {
		b.WriteString("| " + strings.Join(escape(r), " | ") + " |\n")
	}
	b.WriteString("\n")
}

func escape(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = strings.ReplaceAll(strings.ReplaceAll(c, "|", `\|`), "\n", " ")
	}
	return out
}

func num(v float64, decimals int) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	// Half away from zero (FormatFloat alone rounds 12.5 to 12).
	scale := math.Pow(10, float64(decimals))
	v = math.Round(v*scale) / scale
	if v == 0 {
		v = 0 // no "-0"
	}
	return strings.Replace(strconv.FormatFloat(v, 'f', decimals, 64), ".", ",", 1)
}

func signedNum(v float64, decimals int) string {
	s := num(v, decimals)
	if !strings.HasPrefix(s, "-") && s != num(0, decimals) {
		s = "+" + s
	}
	return strings.Replace(s, "-", "−", 1)
}

func pct(v float64) string { return num(v*100, 0) + " %" }

// dur formats a duration in ms as m:ss, rounded to the nearest second.
func dur(ms int64) string {
	if ms < 0 {
		return "-" + dur(-ms)
	}
	s := (ms + 500) / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// longDur formats a long gap as "2 ngày 3:05" (hours:minutes).
func longDur(ms int64) string {
	if ms < 0 {
		return "-" + longDur(-ms)
	}
	m := (ms + 30_000) / 60_000
	d, h, mm := m/(24*60), m/60%24, m%60
	if d > 0 {
		return fmt.Sprintf("%d ngày %d:%02d", d, h, mm)
	}
	return fmt.Sprintf("%d:%02d", h, mm)
}

func signedDur(ms int64) string {
	if ms < 0 {
		return dur(ms)
	}
	return "+" + dur(ms)
}

func durOrDash(a, b int64) string {
	if b <= a {
		return "—"
	}
	return dur(b - a)
}

func clock(ms int64, loc *time.Location) string {
	return time.UnixMilli(ms).In(loc).Format("15:04:05")
}

func dateClock(ms int64, loc *time.Location) string {
	return time.UnixMilli(ms).In(loc).Format("2006-01-02 15:04:05")
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func weatherLabel(kind string, intensity float64) string {
	if kind == "" {
		return "—"
	}
	if intensity > 0 {
		return kind + " " + num(intensity, 1)
	}
	return kind
}

func counts(c map[string]int, order []string) string {
	var out []string
	for _, sp := range order {
		if n := c[sp]; n > 0 {
			out = append(out, fmt.Sprintf("%s %d", sp, n))
		}
	}
	var extra []string
	for sp, n := range c {
		if !slices.Contains(order, sp) && n > 0 {
			extra = append(extra, fmt.Sprintf("%s %d", sp, n))
		}
	}
	slices.Sort(extra)
	out = append(out, extra...)
	return orDash(strings.Join(out, ", "))
}
