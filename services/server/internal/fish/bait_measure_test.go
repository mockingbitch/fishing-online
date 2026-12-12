package fish

import (
	"flag"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"testing"
)

// Measurements TB1-TB5 of the bait probe (docs/content/equipment/
// species-baits.md sections 6 and 12.3), on the bait-probe fixture: corn
// against the default bait at the same spots, one angler, bots that strike
// every bite at once. Not part of make test (minutes to an hour on a
// many-core machine). Every value is a mean over independent seed blocks,
// written mean ± SE; the targets sit at least 2 SE from the proposal's
// measurement.
//
//	cd services/server && go test -count=1 -timeout 180m ./internal/fish -run TestBaitMeasure -v -fish.bait=tb1,tb3,tb4,tb5 [-fish.bait.blocks=10]
//
// Scenarios:
//
//	tb1  the bay, day/dusk/night: share of common carp in the first bite,
//	     corn minus default (TB1, >= +18 points), and the median wait for
//	     the first bite with corn (TB2, <= 32 s); 1 000 casts per block.
//	tb3  the near and the far shelf: common carp landed per minute, corn
//	     over default, 30-minute sessions with fights x1, x2, x3 of the
//	     Phase 5 bot medians and with an angler who misses every bite but
//	     a carp's on purpose (TB3, <= 0.987: the largest ratio measured,
//	     0.966 at dusk on the far shelf x3, plus 2 SE); 60 sessions per
//	     block.
//	tb4  corn at the bay and the shallow margin over the default bait on
//	     the near and the far shelf, <= 0.98, reported, not gated. TB4
//	     divides by the better shelf, TB4' by the worse one: corn must lose
//	     to each shelf, which is the comparison of section 12 M6 of the
//	     proposal and the one that counts. The 10-block run of 2026-12-12
//	     met TB4 everywhere (largest 0.953) and missed TB4' at the bay at
//	     night with fights x1, x2, x3 (0.987, 1.003, 0.998) and at the
//	     shallow margin at dusk with fights x2, x3 (1.027, 1.014). That
//	     blocks the full version, not the probe.
//	tb5  T12 with corn: time to the first common carp when the angler
//	     casts again every 15/30/60 s while nothing bites, over leaving the
//	     float (TB5, <= 105.5 %); 400 runs per block.
var (
	baitMeasure = flag.String("fish.bait", "", "TestBaitMeasure scenarios, comma separated: tb1, tb3, tb4, tb5 (empty: skip)")
	baitBlocks  = flag.Int("fish.bait.blocks", 10, "TestBaitMeasure: independent seed blocks for the SE")
)

// baitFightS: medians of the fights of the Phase 5 journey bot, seconds
// (tilapia, common carp, grass carp, snakehead). A measurement assumption
// of the proposal (section 5), not a balance value.
var baitFightS = [maxSpecies]float64{8.9, 60.7, 87.6, 22}

// baitPolicy is what follows a bite: rest scales the fight; skip: a bite
// of a species other than want is missed on purpose (the 5 s cooldown and
// 3 s of the human).
type baitPolicy struct {
	fight float64
	skip  bool
	want  int
}

func (pl baitPolicy) rest(sp int) float64 {
	if pl.skip && sp != pl.want {
		return 8
	}
	return baitFightS[sp]*pl.fight + 8
}

func (pl baitPolicy) String() string {
	if pl.skip {
		return "bỏ cá khác chép"
	}
	return fmt.Sprintf("fight x%g", pl.fight)
}

// baitLoop: one angler at one spot for lengthS, casting the given kind
// again after every bite and its rest.
func baitLoop(cfg *Config, rng Rand, at place, kind int, lengthS float64, pl baitPolicy) (mix [maxSpecies]int) {
	p := newPond(cfg, rng)
	pt := at(cfg, rng)
	p.AddBaitKind(1, pt.X, pt.Z, kind)
	next := math.Inf(1)
	for step := 1; float64(step)*cfg.dt <= lengthS; step++ {
		now := float64(step) * cfg.dt
		if !p.HasBait(1) && now >= next {
			p.AddBaitKind(1, pt.X, pt.Z, kind)
		}
		bites, _ := p.stay(nil)
		if len(bites) > 0 {
			sp := speciesIndex(cfg, bites[0].SpeciesID)
			mix[sp]++
			p.EndBite(1)
			next = now + pl.rest(sp)
		}
	}
	return mix
}

// baitFirst: n casts of the given kind, each on a fresh pond, until the
// first bite or 180 s.
func baitFirst(cfg *Config, at place, n int, seed uint64, kind int) *stats {
	rng := seeded(seed)
	out := &stats{minWait: math.Inf(1)}
	for i := 0; i < n; i++ {
		p := newPond(cfg, rng)
		pt := at(cfg, rng)
		p.AddBaitKind(1, pt.X, pt.Z, kind)
		wait, bite, ok := waitForBite(p, 1, 180)
		if !ok {
			out.waits = append(out.waits, math.Inf(1))
			continue
		}
		out.waits = append(out.waits, wait)
		out.signals++
		out.mix[speciesIndex(cfg, bite.SpeciesID)]++
		out.minWait = math.Min(out.minWait, wait)
	}
	return out
}

// baitTimeTo is timeToSignal with a bait kind: seconds to the first bite of
// species want, casting again recastEveryS after landing while nothing
// bites (2 s out of the water), and 5 s after a bite of another species.
func baitTimeTo(cfg *Config, rng Rand, at place, kind int, recastEveryS float64, want int, capS float64) float64 {
	p := newPond(cfg, rng)
	pt := at(cfg, rng)
	p.AddBaitKind(1, pt.X, pt.Z, kind)
	landed, next := 0.0, math.Inf(1)
	for step := 1; float64(step)*cfg.dt <= capS; step++ {
		now := float64(step) * cfg.dt
		if !p.HasBait(1) && now >= next {
			p.AddBaitKind(1, pt.X, pt.Z, kind)
			landed = now
		}
		bites, _ := p.stay(nil)
		if len(bites) > 0 {
			if speciesIndex(cfg, bites[0].SpeciesID) == want {
				return now
			}
			p.EndBite(1)
			next = now + 5
			continue
		}
		if p.HasBait(1) && now-landed >= recastEveryS {
			p.RemoveBait(1)
			next = now + 2
		}
	}
	return capS
}

func meanSE(v []float64) (m, se float64) {
	m = mean(v)
	if len(v) < 2 {
		return m, math.NaN()
	}
	s := 0.0
	for _, x := range v {
		s += (x - m) * (x - m)
	}
	return m, math.Sqrt(s / float64(len(v)-1) / float64(len(v)))
}

func fmtSE(v []float64, scale float64, prec int) string {
	m, se := meanSE(v)
	return fmt.Sprintf("%.*f ± %.*f", prec, m*scale, prec, se*scale)
}

func TestBaitMeasure(t *testing.T) {
	if *baitMeasure == "" {
		t.Skip("set -fish.bait=tb1,tb3,tb4,tb5 to run")
	}
	periods := []string{"day", "dusk", "night"}
	// One Config per period: atPeriod registers the phase by pointer.
	cfgs := map[string]*Config{}
	for _, pr := range periods {
		cfgs[pr] = atPeriod(t, baitProbeConfig(t), pr)
	}
	B := *baitBlocks
	places := map[string]place{"bay": atBay, "margin": placeMargin, "shelfN": placeShelfNear, "shelfF": placeShelfFar}

	var mu sync.Mutex
	type row struct {
		id, what, target, measured string
		ok, gated                  bool
	}
	var rows []row
	add := func(r row) {
		mu.Lock()
		rows = append(rows, r)
		mu.Unlock()
	}
	var fns []func()

	// carpPerMin: per block, common carp per minute with the default bait
	// and with corn, and their ratio, for one period, place and policy.
	type rates struct{ def, corn, ratio []float64 }
	rateCache := map[string]*rates{}
	var rateMu sync.Mutex
	rateOf := func(pi int, pr, pl string, li int, pol baitPolicy, polIdx int) func() *rates {
		key := fmt.Sprintf("%s %s %d", pr, pl, polIdx)
		return func() *rates {
			rateMu.Lock()
			if r, ok := rateCache[key]; ok {
				rateMu.Unlock()
				return r
			}
			rateMu.Unlock()
			cfg := cfgs[pr]
			r := &rates{}
			for b := 0; b < B; b++ {
				var md, mc [maxSpecies]int
				rd := seeded(uint64(400000 + 1000*pi + 100*li + b))
				rc := seeded(uint64(500000 + 1000*pi + 100*li + b))
				const sessions, lengthS = 60, 1800.0
				for i := 0; i < sessions; i++ {
					m := baitLoop(cfg, rd, places[pl], 0, lengthS, pol)
					for sp := range m {
						md[sp] += m[sp]
					}
					m = baitLoop(cfg, rc, places[pl], cornKind, lengthS, pol)
					for sp := range m {
						mc[sp] += m[sp]
					}
				}
				mins := sessions * lengthS / 60
				r.def = append(r.def, float64(md[carp])/mins)
				r.corn = append(r.corn, float64(mc[carp])/mins)
				r.ratio = append(r.ratio, float64(mc[carp])/math.Max(1, float64(md[carp])))
			}
			rateMu.Lock()
			rateCache[key] = r
			rateMu.Unlock()
			return r
		}
	}
	policies := []baitPolicy{{1, false, -1}, {2, false, -1}, {3, false, -1}, {1, true, carp}}
	placeIndex := map[string]int{"bay": 0, "margin": 1, "shelfN": 2, "shelfF": 3}

	scen := map[string]bool{}
	for _, s := range strings.Split(*baitMeasure, ",") {
		scen[strings.TrimSpace(s)] = true
	}
	if scen["tb1"] {
		for pi, pr := range periods {
			pi, pr := pi, pr
			fns = append(fns, func() {
				cfg := cfgs[pr]
				var diff, waitC, shareD, shareC []float64
				for b := 0; b < B; b++ {
					sd := baitFirst(cfg, atBay, 1000, uint64(200000+1000*pi+b), 0)
					sc := baitFirst(cfg, atBay, 1000, uint64(300000+1000*pi+b), cornKind)
					shareD = append(shareD, sd.share(carp))
					shareC = append(shareC, sc.share(carp))
					diff = append(diff, sc.share(carp)-sd.share(carp))
					waitC = append(waitC, sc.quantile(0.5))
				}
				d, _ := meanSE(diff)
				w, _ := meanSE(waitC)
				add(row{"TB1 " + pr, "bến: phần chép của cú cắn đầu, ngô − cám (cám " + fmtSE(shareD, 100, 1) + " %, ngô " + fmtSE(shareC, 100, 1) + " %)", ">= +18 điểm", fmtSE(diff, 100, 1) + " điểm", 100*d >= 18, true})
				add(row{"TB2 " + pr, "bến: trung vị chờ cú cắn đầu với ngô", "<= 32 s", fmtSE(waitC, 1, 1) + " s", w <= 32, true})
			})
		}
	}
	if scen["tb3"] || scen["tb4"] {
		for pi, pr := range periods {
			for _, pl := range []string{"shelfN", "shelfF"} {
				for k, pol := range policies {
					pi, pr, pl, k, pol := pi, pr, pl, k, pol
					get := rateOf(pi, pr, pl, placeIndex[pl], pol, k)
					fns = append(fns, func() {
						r := get()
						m, _ := meanSE(r.ratio)
						if scen["tb3"] {
							add(row{fmt.Sprintf("TB3 %s %s %s", pr, pl, pol), "chép/phút ngô / cám (cám " + fmtSE(r.def, 1, 3) + ", ngô " + fmtSE(r.corn, 1, 3) + ")", "<= 0.987", fmtSE(r.ratio, 1, 3), m <= 0.987, true})
						}
					})
				}
			}
		}
	}
	if scen["tb4"] {
		for pi, pr := range periods {
			for _, pl := range []string{"bay", "margin"} {
				for k, pol := range policies {
					pi, pr, pl, k, pol := pi, pr, pl, k, pol
					get := rateOf(pi, pr, pl, placeIndex[pl], pol, k)
					fns = append(fns, func() { get() })
				}
			}
		}
	}
	if scen["tb5"] {
		for pi, pr := range periods {
			for li, pl := range []string{"bay", "margin", "shelfN"} {
				pi, li, pr, pl := pi, li, pr, pl
				fns = append(fns, func() {
					cfg := cfgs[pr]
					var stay []float64
					ratios := map[float64][]float64{}
					for xi, X := range []float64{math.Inf(1), 15, 30, 60} {
						for b := 0; b < B; b++ {
							rng := seeded(uint64(950000 + 1000*pi + 100*li + b))
							sum := 0.0
							for i := 0; i < 400; i++ {
								sum += baitTimeTo(cfg, rng, places[pl], cornKind, X, carp, 1800)
							}
							if xi == 0 {
								stay = append(stay, sum/400)
							} else {
								ratios[X] = append(ratios[X], stay[b]/(sum/400))
							}
						}
					}
					for _, X := range []float64{15, 30, 60} {
						m, _ := meanSE(ratios[X])
						add(row{fmt.Sprintf("TB5 %s %s X%.0f", pr, pl, X), "T12 với ngô: tới chép đầu, để yên (" + fmtSE(stay, 1, 1) + " s) / ném lại", "<= 105.5 %", fmtSE(ratios[X], 100, 1) + " %", 100*m <= 105.5, true})
					}
				})
			}
		}
	}
	jobs(fns)

	if scen["tb4"] {
		// The cached rates are complete now.
		for pi, pr := range periods {
			for _, pl := range []string{"bay", "margin"} {
				for k, pol := range policies {
					corn := rateOf(pi, pr, pl, placeIndex[pl], pol, k)().corn
					near := rateOf(pi, pr, "shelfN", placeIndex["shelfN"], pol, k)().def
					far := rateOf(pi, pr, "shelfF", placeIndex["shelfF"], pol, k)().def
					var best, each []float64
					for b := range corn {
						best = append(best, corn[b]/math.Max(near[b], far[b]))
						each = append(each, corn[b]/math.Min(near[b], far[b]))
					}
					m, _ := meanSE(best)
					add(row{fmt.Sprintf("TB4 %s %s %s", pr, pl, pol), "chép/phút ngô ở đây / cám ở thềm tốt hơn (gần, xa)", "<= 0.98 (chỉ báo cáo)", fmtSE(best, 1, 3), m <= 0.98, false})
					m, _ = meanSE(each)
					add(row{fmt.Sprintf("TB4' %s %s %s", pr, pl, pol), "chép/phút ngô ở đây / cám ở thềm kém hơn (so với từng thềm)", "<= 0.98 (chỉ báo cáo)", fmtSE(each, 1, 3), m <= 0.98, false})
				}
			}
		}
	}

	sort.Slice(rows, func(i, j int) bool { return rows[i].id < rows[j].id })
	var b strings.Builder
	fmt.Fprintf(&b, "\nbait-probe, %d seed blocks\n%-32s %-22s %-20s %s\n", B, "id", "target", "measured", "result / what")
	failed := 0
	for _, r := range rows {
		verdict := "ĐẠT"
		switch {
		case !r.ok && r.gated:
			verdict = "KHÔNG ĐẠT"
			failed++
		case !r.ok:
			verdict = "không đạt (chỉ báo cáo)"
		}
		fmt.Fprintf(&b, "%-32s %-22s %-20s %s  %s\n", r.id, r.target, r.measured, verdict, r.what)
	}
	t.Log(b.String())
	if failed > 0 {
		t.Errorf("%d gated bait-probe targets not met", failed)
	}
}
