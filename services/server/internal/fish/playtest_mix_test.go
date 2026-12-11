package fish

import (
	"flag"
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"
)

// TestPlaytestMix measures what a playtest player meets at one fixed spot
// of a playtest fixture (docs/playtests/2026-12-09-three-species-script.md,
// docs/playtests/2026-12-09-snakehead-script.md): the share of each species
// among ALL the bites of a session, not only the first signal of a cast,
// and how many bites a session of a given length gives.
//
// It is a measurement, not a gate, and runs only when -fish.playtest names
// a spot (the fixture comes from -data.fixture):
//
//	go test -count=1 ./internal/fish -run TestPlaytestMix -v \
//	  -data.fixture=three-species-balanced -fish.playtest=bay
//	go test -count=1 ./internal/fish -run TestPlaytestMix -v \
//	  -data.fixture=snakehead-lake,snakehead-d -fish.playtest=reed -fish.playtest.minutes=12
//
// The player model (assumed, a stand-in for a person, not a person): the
// float lands at a random point of the spot; every bite is struck in the
// step it starts (EndBite: S2 scares the fish around the float, the bait
// leaves the water); the float is on the water again -fish.playtest.handle
// seconds later (fight, landing, rebait, cast), at a new random point of
// the spot; a cast without a bite for 120 s is retrieved and cast again 2 s
// later. The Fish AI is the same for float and bottom fishing (C', PLAN.md
// section 16), so the mix holds for both methods.
var (
	playtestSpot    = flag.String("fish.playtest", "", "spot of TestPlaytestMix: bay, reed, margin, shelf, offreed (empty: skip)")
	playtestPeriods = flag.String("fish.playtest.periods", "day,dusk,night", "periods TestPlaytestMix runs at (settled middle of each)")
	playtestMinutes = flag.Float64("fish.playtest.minutes", 10, "length of one simulated session, minutes")
	playtestHandleS = flag.Float64("fish.playtest.handle", 25, "seconds from a bite to the next float on the water (fight, rebait, cast)")
	playtestRuns    = flag.Int("fish.playtest.runs", 2000, "simulated sessions per period")
)

func playtestPlace(spot string) (place, bool) {
	switch spot {
	case "bay":
		return atBay, true
	case "reed":
		return placeReed, true
	case "offreed":
		return placeOffReed, true
	case "margin":
		return placeMargin, true
	case "shelf":
		return placeShelfNear, true
	}
	return nil, false
}

// playtestSession plays one session and returns the species of every bite,
// in order, and the wait of every cast that ended in a bite.
func playtestSession(cfg *Config, rng Rand, at place, lengthS, handleS float64) (bites []int, waits []float64) {
	p := newPond(cfg, rng)
	pt := at(cfg, rng)
	p.AddBait(1, pt.X, pt.Z)
	landed, nextLanding := 0.0, math.Inf(1)
	for step := 1; float64(step)*cfg.dt <= lengthS; step++ {
		now := float64(step) * cfg.dt
		if !p.HasBait(1) && now >= nextLanding {
			pt = at(cfg, rng)
			p.AddBait(1, pt.X, pt.Z)
			landed = now
		}
		got, _ := p.stay(nil)
		if len(got) > 0 {
			bites = append(bites, speciesIndex(cfg, got[0].SpeciesID))
			waits = append(waits, now-landed)
			p.EndBite(1)
			nextLanding = now + handleS
			continue
		}
		if p.HasBait(1) && now-landed >= 120 {
			p.RemoveBait(1)
			nextLanding = now + 2
		}
	}
	return bites, waits
}

func TestPlaytestMix(t *testing.T) {
	if *playtestSpot == "" {
		t.Skip("a measurement for the playtest fixtures: run with -fish.playtest=<spot> and -data.fixture=<fixture>")
	}
	if raceEnabled {
		t.Skip("statistical measurements are not run under the race detector; run without -race")
	}
	at, ok := playtestPlace(*playtestSpot)
	if !ok {
		t.Fatalf("-fish.playtest: unknown spot %q", *playtestSpot)
	}
	lengthS := *playtestMinutes * 60
	for _, period := range strings.Split(*playtestPeriods, ",") {
		period = strings.TrimSpace(period)
		cfg := atPeriod(t, realConfig(t), period)
		rng := seeded(20261209)
		var mix [maxSpecies]int
		var first [maxSpecies]int
		var perSession []int
		var perSessionSpecies [maxSpecies][]int
		var waits []float64
		total, firstTotal := 0, 0
		for i := 0; i < *playtestRuns; i++ {
			bites, w := playtestSession(cfg, rng, at, lengthS, *playtestHandleS)
			waits = append(waits, w...)
			perSession = append(perSession, len(bites))
			var own [maxSpecies]int
			for k, sp := range bites {
				mix[sp]++
				own[sp]++
				total++
				if k == 0 {
					first[sp]++
					firstTotal++
				}
			}
			for sp := range cfg.species {
				perSessionSpecies[sp] = append(perSessionSpecies[sp], own[sp])
			}
		}
		sort.Float64s(waits)
		sort.Ints(perSession)
		quantInt := func(v []int, q float64) int { return v[min(len(v)-1, int(q*float64(len(v))))] }
		var b strings.Builder
		fmt.Fprintf(&b, "\nTestPlaytestMix spot=%s period=%s session=%.0f min handle=%.0f s runs=%d fixture species=%d\n",
			*playtestSpot, period, *playtestMinutes, *playtestHandleS, *playtestRuns, len(cfg.species))
		fmt.Fprintf(&b, "  bites: %d in all, per session p10/median/p90 = %d/%d/%d\n",
			total, quantInt(perSession, 0.1), quantInt(perSession, 0.5), quantInt(perSession, 0.9))
		if len(waits) > 0 {
			fmt.Fprintf(&b, "  wait from landing to bite: median %.1f s, p90 %.1f s\n", waits[len(waits)/2], waits[min(len(waits)-1, int(0.9*float64(len(waits))))])
		}
		for sp := range cfg.species {
			share := float64(mix[sp]) / float64(max(total, 1))
			// 95 % interval of one session's share is wide; this is the pooled share.
			se := math.Sqrt(share * (1 - share) / float64(max(total, 1)))
			own := append([]int(nil), perSessionSpecies[sp]...)
			sort.Ints(own)
			fmt.Fprintf(&b, "  %-12s all bites %5.1f %% (±%.1f)   first bite of session %5.1f %%   per session p10/median/p90 %d/%d/%d\n",
				cfg.species[sp].ID, pct(share), pct(1.96*se), pct(float64(first[sp])/float64(max(firstTotal, 1))),
				quantInt(own, 0.1), quantInt(own, 0.5), quantInt(own, 0.9))
		}
		t.Log(b.String())
	}
}
