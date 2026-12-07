package gamedata

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

// This file loads the world clock and the weather of fishing.json and the
// rules on them (docs/content/world/day-night-weather.md v2.1 section 4; the
// rule numbers below are that section's). It mirrors validate.mjs. Checks that
// need the tick rate (rule 6) are in WorldClock.Ticks and Weather.Ticks, which
// the server calls with its real rate, as it does for SessionTicks. The rules
// that tie fishing.json to zones.json (2 and 4) are in checkReferences.

// DensitySetBase is the density set every period may name: the plain density
// of each habitat region. Other sets come from regions[].densityAt.
const DensitySetBase = "base"

// WeatherKinds are the weather states the client can draw, in the order of
// WeatherKind in packages/game-protocol (WEATHER_KIND_CLEAR = 1, ...).
var WeatherKinds = []string{"clear", "overcast", "rain"}

const (
	secondsPerDay = 86400
	// tickEps is how far a duration in ticks may be from a whole number and
	// still count as whole (float rounding of the data's decimals).
	tickEps = 1e-9
	// maxSafeInteger is the largest integer a JSON number (a float64) holds
	// exactly; it bounds originUnixS like Number.isSafeInteger in validate.mjs.
	maxSafeInteger = 1<<53 - 1
)

// WorldClock is the shared day of every zone, from wall time.
type WorldClock struct {
	// DayLengthS is the length of one day, whole seconds in [120, 7200].
	DayLengthS int
	// OriginUnixS is the Unix second at which a day starts.
	OriginUnixS int64
	// BlendS is how long the fish densities take to move from one period's
	// set to the next one's, seconds in [5, 600].
	BlendS float64
	// ResyncDriftS: a room re-anchors its clock when it has drifted this far
	// from wall time, seconds in (0, 5].
	ResyncDriftS float64
	// Periods are in order of StartFrac; the first starts at 0 and the last
	// runs to the end of the day.
	Periods []Period
}

// Period is one part of the day.
type Period struct {
	ID, NameVi string
	// StartFrac is where the period starts, as a fraction of the day in
	// [0, 1); StartS is the same in seconds (StartFrac * DayLengthS).
	StartFrac, StartS float64
	// Fish names the density set of the period: DensitySetBase or a key of
	// regions[].densityAt.
	Fish string
}

// ClockTicks is WorldClock in server ticks at one tick rate.
type ClockTicks struct {
	Day, Blend, ResyncDrift uint32
	// PeriodStart holds the first tick of each period within the day,
	// parallel to WorldClock.Periods; PeriodStart[0] is 0.
	PeriodStart []uint32
	// Midday is the tick in the middle of the longest period that uses the
	// base density set (the longest period at all when none does): the
	// phase used where a phase must be chosen without the wall clock, such
	// as a clock that could not be set and tests that need plain daytime.
	Midday uint32
}

// Weather is the weather chain of fishing.json: a Markov chain over slots of
// SlotS seconds from 00:00 UTC.
type Weather struct {
	// SlotS divides a UTC day.
	SlotS int
	// BlendS is how long the client takes to blend into a new state, seconds;
	// at most a quarter of SlotS.
	BlendS float64
	States []WeatherState
	// Stationary is the long-run share of time of each state, parallel to
	// States. The first slot of a day is drawn from it. Computed by the
	// loader from the transition weights.
	Stationary []float64
}

// WeatherState is one state of the chain.
type WeatherState struct {
	// ID is one of WeatherKinds.
	ID, NameVi string
	// Next holds the transition weights to each state, parallel to
	// Weather.States; they sum to 1.
	Next []float64
	// Intensity is the range a slot of this state draws its intensity from,
	// within (0, 1]. Zero for a state without one.
	Intensity [2]float64
}

// WeatherTicks is Weather in server ticks at one tick rate.
type WeatherTicks struct {
	Slot, Blend uint32
}

// toTicks converts seconds into a whole number of ticks; ok is false when the
// result is not whole, is below min, or does not fit a uint32.
func toTicks(ticks float64, min float64) (uint32, bool) {
	whole := math.Round(ticks)
	if !(whole >= min) || math.Abs(ticks-whole) > tickEps || whole > math.MaxUint32 {
		return 0, false
	}
	return uint32(whole), true
}

// Ticks turns the clock into ticks at tickRateHz (rule 6). Every duration and
// every period start must be a whole number of ticks at that rate: rounding
// would make server and client disagree on when a period starts.
func (w WorldClock) Ticks(tickRateHz int) (ClockTicks, error) {
	if tickRateHz < 1 {
		return ClockTicks{}, fmt.Errorf("fishing.worldClock: tick rate %d must be >= 1", tickRateHz)
	}
	hz := float64(tickRateHz)
	var errs []string
	ticks := func(key string, seconds float64) uint32 {
		t, ok := toTicks(seconds*hz, 1)
		if !ok {
			errs = append(errs, fmt.Sprintf("fishing.worldClock.%s: %g s is not a whole number of ticks at %d Hz", key, seconds, tickRateHz))
		}
		return t
	}
	out := ClockTicks{
		Day:         ticks("dayLengthS", float64(w.DayLengthS)),
		Blend:       ticks("blendS", w.BlendS),
		ResyncDrift: ticks("resyncDriftS", w.ResyncDriftS),
	}
	if len(w.Periods) == 0 {
		errs = append(errs, "fishing.worldClock.periods: needs at least 1 entry")
	}
	for i, p := range w.Periods {
		// Same order of operations as validate.mjs: startFrac * dayLengthS * hz.
		t, ok := toTicks(p.StartFrac*float64(w.DayLengthS)*hz, 0)
		if !ok {
			errs = append(errs, fmt.Sprintf("fishing.worldClock.periods.%s.startFrac: starts at %g s, not a whole number of ticks at %d Hz", p.ID, p.StartS, tickRateHz))
		}
		if i == 0 && t != 0 || i > 0 && ok && t <= out.PeriodStart[i-1] {
			errs = append(errs, fmt.Sprintf("fishing.worldClock.periods.%s.startFrac: does not start after the previous period in ticks", p.ID))
		}
		out.PeriodStart = append(out.PeriodStart, t)
	}
	if len(errs) > 0 {
		return ClockTicks{}, errors.New(strings.Join(errs, "; "))
	}
	best, bestLen, bestBase := 0, uint32(0), false
	for i, p := range w.Periods {
		end := out.Day
		if i+1 < len(out.PeriodStart) {
			end = out.PeriodStart[i+1]
		}
		length, base := end-out.PeriodStart[i], p.Fish == DensitySetBase
		if base && !bestBase || base == bestBase && length > bestLen {
			best, bestLen, bestBase = i, length, base
		}
	}
	out.Midday = out.PeriodStart[best] + bestLen/2
	return out, nil
}

// Ticks turns the weather durations into ticks at tickRateHz (rule 6).
func (w Weather) Ticks(tickRateHz int) (WeatherTicks, error) {
	if tickRateHz < 1 {
		return WeatherTicks{}, fmt.Errorf("fishing.weather: tick rate %d must be >= 1", tickRateHz)
	}
	hz := float64(tickRateHz)
	var errs []string
	slot, ok := toTicks(float64(w.SlotS)*hz, 1)
	if !ok {
		errs = append(errs, fmt.Sprintf("fishing.weather.slotS: %d s is not a whole number of ticks at %d Hz", w.SlotS, tickRateHz))
	}
	blend, ok := toTicks(w.BlendS*hz, 1)
	if !ok {
		errs = append(errs, fmt.Sprintf("fishing.weather.blendS: %g s is not a whole number of ticks at %d Hz", w.BlendS, tickRateHz))
	}
	if len(errs) > 0 {
		return WeatherTicks{}, errors.New(strings.Join(errs, "; "))
	}
	return WeatherTicks{Slot: slot, Blend: blend}, nil
}

// readWorldClock reads fishing.worldClock (rules 1 and 2, without the
// reference from fish to zones.json).
func readWorldClock(o *object) WorldClock {
	out := WorldClock{
		DayLengthS:   o.integer("dayLengthS", 120, 7200),
		BlendS:       o.numIn("blendS", 5, 600, false),
		ResyncDriftS: o.numIn("resyncDriftS", 0, 5, true),
	}
	raw, _ := o.get("originUnixS")
	if v, isNum := raw.(float64); !isNum || v != math.Trunc(v) || math.Abs(v) > maxSafeInteger {
		o.fail("originUnixS", "must be an integer")
	} else {
		out.OriginUnixS = int64(v)
	}
	ids := map[string]bool{}
	fracOK := true
	for _, po := range o.list("periods", "id", 1) {
		p := Period{ID: po.id("id"), NameVi: po.str("nameVi"), Fish: po.id("fish")}
		rawFrac, _ := po.get("startFrac")
		if v, isNum := rawFrac.(float64); !isNum || !(v >= 0 && v < 1) {
			po.fail("startFrac", "must be a number in [0, 1)")
			fracOK = false
		} else {
			p.StartFrac = v
			p.StartS = v * float64(out.DayLengthS)
		}
		po.done()
		if p.ID != "" && ids[p.ID] {
			o.p.add("%s: duplicate id", po.where)
		}
		ids[p.ID] = true
		out.Periods = append(out.Periods, p)
	}
	o.done()
	if !fracOK || len(out.Periods) == 0 {
		return out
	}
	where := o.where + ".periods."
	if out.Periods[0].StartFrac != 0 {
		o.p.add("%s%s.startFrac: the first period must start at 0", where, out.Periods[0].ID)
	}
	for i, p := range out.Periods {
		next := 1.0
		if i+1 < len(out.Periods) {
			next = out.Periods[i+1].StartFrac
		}
		if i > 0 && !(p.StartFrac > out.Periods[i-1].StartFrac) {
			o.p.add("%s%s.startFrac: must be above the previous period's startFrac", where, p.ID)
		}
		// A period must hold a whole blend into it and leave room after it.
		if out.DayLengthS > 0 && out.BlendS > 0 && next > p.StartFrac {
			if length := (next - p.StartFrac) * float64(out.DayLengthS); length < 2*out.BlendS-tickEps {
				o.p.add("%s%s: lasts %.3f s, less than twice worldClock.blendS (%g s)", where, p.ID, length, out.BlendS)
			}
		}
	}
	return out
}

// readWeather reads fishing.weather (rule 5) and computes the stationary
// distribution of the chain.
func readWeather(o *object) Weather {
	out := Weather{BlendS: o.numIn("blendS", 0, 3600, true)}
	raw, _ := o.get("slotS")
	if v, isNum := raw.(float64); !isNum || v != math.Trunc(v) || v < 1 || v > secondsPerDay || secondsPerDay%int(v) != 0 {
		o.fail("slotS", fmt.Sprintf("must be a whole number of seconds that divides %d", secondsPerDay))
	} else {
		out.SlotS = int(v)
	}
	if out.SlotS > 0 && out.BlendS > 0 && float64(out.SlotS) < 4*out.BlendS {
		o.fail("slotS", "must be at least 4 times blendS")
	}
	type rawState struct {
		where string
		next  map[string]any
	}
	var raws []rawState
	index := map[string]int{}
	for _, so := range o.list("states", "id", 1) {
		st := WeatherState{ID: so.oneOf("id", WeatherKinds...), NameVi: so.str("nameVi")}
		if so.has("intensity") {
			st.Intensity = so.span("intensity", 0, true, false, 1)
		}
		nextRaw, _ := so.get("next")
		next, isObj := nextRaw.(map[string]any)
		if !isObj || len(next) == 0 {
			so.fail("next", "must be an object of state id to weight")
		}
		so.done()
		if st.ID != "" {
			if _, dup := index[st.ID]; dup {
				o.p.add("%s: duplicate id", so.where)
				continue
			}
			index[st.ID] = len(out.States)
		}
		out.States = append(out.States, st)
		raws = append(raws, rawState{where: so.where, next: next})
	}
	o.done()
	if len(out.States) == 0 || len(index) != len(out.States) {
		return out
	}
	n := len(out.States)
	ok := true
	for i, rs := range raws {
		row := make([]float64, n)
		sum := 0.0
		for _, to := range sortedKeys(rs.next) {
			j, known := index[to]
			if !known {
				o.p.add("%s.next: %s is not a state of the weather", rs.where, to)
				ok = false
			}
			w, isNum := rs.next[to].(float64)
			if !isNum || !(w > 0) {
				o.p.add("%s.next.%s: must be a number > 0", rs.where, to)
				ok = false
				continue
			}
			sum += w
			if known {
				row[j] = w
			}
		}
		if rs.next != nil && math.Abs(sum-1) > tickEps {
			o.p.add("%s.next: weights sum to %g, not 1", rs.where, sum)
			ok = false
		}
		out.States[i].Next = row
	}
	if !ok {
		return out
	}
	if !irreducible(out.States) {
		o.p.add("%s.states: every state must be reachable from every other one", o.where)
		return out
	}
	out.Stationary = stationary(out.States)
	return out
}

// irreducible reports whether every state reaches every other one through
// transitions of positive weight.
func irreducible(states []WeatherState) bool {
	n := len(states)
	for from := 0; from < n; from++ {
		seen := make([]bool, n)
		seen[from] = true
		stack := []int{from}
		count := 1
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for j, w := range states[i].Next {
				if w > 0 && !seen[j] {
					seen[j] = true
					count++
					stack = append(stack, j)
				}
			}
		}
		if count != n {
			return false
		}
	}
	return true
}

// stationary solves pi P = pi with sum(pi) = 1 by Gaussian elimination with
// partial pivoting. The chain is irreducible, so the solution is unique and
// strictly positive.
func stationary(states []WeatherState) []float64 {
	n := len(states)
	// Rows are the equations sum_i pi_i (P_ij - delta_ij) = 0 for j < n-1,
	// and the last row is sum_i pi_i = 1.
	a := make([][]float64, n)
	for j := 0; j < n; j++ {
		a[j] = make([]float64, n+1)
		for i := 0; i < n; i++ {
			if j == n-1 {
				a[j][i] = 1
				continue
			}
			a[j][i] = states[i].Next[j]
			if i == j {
				a[j][i]--
			}
		}
	}
	a[n-1][n] = 1
	for col := 0; col < n; col++ {
		pivot := col
		for r := col + 1; r < n; r++ {
			if math.Abs(a[r][col]) > math.Abs(a[pivot][col]) {
				pivot = r
			}
		}
		a[col], a[pivot] = a[pivot], a[col]
		for r := 0; r < n; r++ {
			if r == col || a[r][col] == 0 {
				continue
			}
			f := a[r][col] / a[col][col]
			for c := col; c <= n; c++ {
				a[r][c] -= f * a[col][c]
			}
		}
	}
	pi := make([]float64, n)
	for i := range pi {
		pi[i] = a[i][n] / a[i][i]
	}
	return pi
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// SlotsPerDay is the number of weather slots in a UTC day (144 for 600 s).
func (w Weather) SlotsPerDay() int64 {
	return secondsPerDay / int64(w.SlotS)
}

// AbsSlot is the absolute weather slot number of a Unix second:
// day * SlotsPerDay + index within the day, counted from 1970-01-01 00:00 UTC.
// Slots tile each day exactly (SlotS divides 86400), so it is floor(unixS /
// SlotS); it rounds towards minus infinity before 1970 and never goes back as
// time goes forward. SlotS must be > 0 (validated data).
func (w Weather) AbsSlot(unixS int64) int64 {
	s := int64(w.SlotS)
	q := unixS / s
	if unixS%s != 0 && unixS < 0 {
		q--
	}
	return q
}

// SplitSlot turns an absolute slot number into the UTC day number and the
// index of the slot within that day, in [0, SlotsPerDay).
func (w Weather) SplitSlot(abs int64) (day int64, index int) {
	n := w.SlotsPerDay()
	day = abs / n
	r := abs % n
	if r < 0 {
		day--
		r += n
	}
	return day, int(r)
}

// SlotStartUnixS is the Unix second at which an absolute slot starts.
func (w Weather) SlotStartUnixS(abs int64) int64 {
	return abs * int64(w.SlotS)
}
