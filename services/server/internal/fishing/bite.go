package fishing

import (
	"math"
	"sort"

	"github.com/ufj/server/internal/gamedata"
)

// Keyframe is one point of the float's motion during a bite.
type Keyframe struct {
	// T is seconds after the bite started.
	T float64
	// Dy is the vertical offset in metres, negative is down.
	Dy float64
	// Dx is the sideways offset in metres.
	Dx float64
	// Tilt is 0 for upright and 1 for lying flat.
	Tilt float64
}

// BiteScript is the float signal of one bite. Each species has its own
// signature so players can tell them apart by the float:
//
//	nibble - fast nibbles, then a short take
//	lift   - a touch or two, the float lifts and lies flat, then runs off
//	drift  - the float slides sideways steadily and sinks slowly
//	plunge - the float vanishes, stays under, comes back up and runs off
type BiteScript struct {
	Keys []Keyframe
	// A strike inside [WindowStart, WindowEnd] hooks the fish. The window is
	// server knowledge; it never goes to a client.
	WindowStart float64
	WindowEnd   float64
	Duration    float64
}

// signalStart is the time of the last keyframe at rest before the first
// one that moves: when the signal starts. A script that never moves (none
// is built) gives its last keyframe's time.
func (s BiteScript) signalStart() float64 {
	start := 0.0
	for _, k := range s.Keys {
		if k.Dy != 0 || k.Dx != 0 || k.Tilt != 0 {
			return start
		}
		start = k.T
	}
	return start
}

// FloatPose is the float's offset from rest at one moment.
type FloatPose struct {
	Dy, Dx, Tilt float64
}

// StrikeResult says how a strike relates to the take.
type StrikeResult uint8

const (
	StrikeEarly StrikeResult = iota
	StrikeHooked
	StrikeLate
)

// MakeBiteScript builds the float signal of one bite of the given species.
// leadInS is the quiet time before anything moves and settleS the time the
// float takes to come to rest at the end. Every shape number comes from the
// species' bite data.
//
// For nibble, lift and drift it follows makeBiteScript in
// prototypes/feel/src/sim/bite.ts operation for operation, including the
// order of the random draws. plunge exists only here (PLAN.md 16, "Cá lóc
// (Phase 6)"). The loader admits no other kind; an unknown kind would give
// an empty window that no strike can hit.
func MakeBiteScript(sp *gamedata.Species, leadInS, settleS float64, rng Rand) BiteScript {
	keys := []Keyframe{{}}
	side := coinSide(rng)
	b := &sp.Bite
	var windowStart, windowEnd float64
	t := leadInS

	switch b.Kind {
	case gamedata.BiteNibble:
		count := randInt(rng, b.Nibbles)
		half := b.NibbleWidthS / 2
		for i := 0; i < count; i++ {
			depth := randRange(rng, b.NibbleDepthM)
			keys = append(keys, Keyframe{T: t}, Keyframe{T: t + half, Dy: -depth}, Keyframe{T: t + float64(2*half)})
			t += b.NibbleWidthS + randRange(rng, b.GapS)
		}
		windowStart = t
		windowEnd = t + b.TakeRampS + b.TakeHoldS
		keys = append(keys, Keyframe{T: t}, Keyframe{T: t + b.TakeRampS, Dy: -b.TakeDepthM}, Keyframe{T: windowEnd, Dy: -b.TakeDepthM})
		// The fish lets go: the float pops back up and the bait is gone.
		keys = append(keys, Keyframe{T: windowEnd + b.ReleasePopDelayS, Dy: b.ReleasePopHeightM}, Keyframe{T: windowEnd + settleS})
	case gamedata.BiteLift:
		count := randInt(rng, b.Touches)
		for i := 0; i < count; i++ {
			keys = append(keys, Keyframe{T: t}, Keyframe{T: t + b.TouchS/2, Dy: -b.TouchDepthM}, Keyframe{T: t + b.TouchS})
			t += b.TouchS + randRange(rng, b.TouchGapS)
		}
		liftEnd := t + b.LiftS
		holdEnd := liftEnd + b.HoldS
		runEnd := holdEnd + b.RunS
		windowStart = t + b.WindowDelayS
		windowEnd = runEnd
		keys = append(keys,
			Keyframe{T: t},
			Keyframe{T: liftEnd, Dy: b.LiftHeightM, Tilt: 1},
			Keyframe{T: holdEnd, Dy: b.LiftHeightM, Dx: float64(b.HoldSideM * side), Tilt: 1},
			Keyframe{T: runEnd, Dy: -b.RunDepthM, Dx: float64(b.RunDistM * side), Tilt: b.RunTilt},
			Keyframe{T: runEnd + settleS, Dx: float64(b.RunDistM * side)},
		)
	case gamedata.BitePlunge:
		// Phase 6, docs/design/phase-6-snakehead.md section 4. The float is
		// dragged under and shifted sideways in the same plunge, then lies
		// perfectly still for the drawn underS: a float drifting while
		// under would tell its remaining time through the slope of Dx
		// before the window opens. It comes back up (the window opens at
		// the surface) and runs. Draws: side above, then underS.
		under := randRange(rng, b.UnderS)
		plungeEnd := t + b.PlungeS
		underEnd := plungeEnd + under
		riseEnd := underEnd + b.RiseS
		runEnd := riseEnd + b.RunS
		drift := float64(b.UnderDriftM * side)
		windowStart = riseEnd
		windowEnd = runEnd
		keys = append(keys,
			Keyframe{T: t},
			Keyframe{T: plungeEnd, Dy: -b.PlungeDepthM, Dx: drift},
			Keyframe{T: underEnd, Dy: -b.PlungeDepthM, Dx: drift},
			Keyframe{T: riseEnd, Dx: drift},
			Keyframe{T: runEnd, Dy: -b.RunDepthM, Dx: float64(b.RunDistM * side), Tilt: b.RunTilt},
			Keyframe{T: runEnd + settleS, Dx: float64(b.RunDistM * side)},
		)
	case gamedata.BiteDrift:
		keys = append(keys, Keyframe{T: t}, Keyframe{T: t + b.TwitchS/2, Dx: float64(b.TwitchM * side), Tilt: b.TwitchTilt}, Keyframe{T: t + b.TwitchS})
		t += b.TwitchS + randRange(rng, b.PauseS)
		sinkStart := t + b.SinkStartS
		driftEnd := t + b.DriftS
		sinkAtStart := float64(b.DriftDistM * side * math.Pow(b.SinkStartS/b.DriftS, b.DriftCurve))
		windowStart = t + b.WindowDelayS
		windowEnd = driftEnd
		keys = append(keys,
			Keyframe{T: t},
			Keyframe{T: sinkStart, Dy: -b.SinkStartDepthM, Dx: sinkAtStart, Tilt: b.SinkStartTilt},
			Keyframe{T: driftEnd, Dy: -b.SinkDepthM, Dx: float64(b.DriftDistM * side), Tilt: b.EndTilt},
			Keyframe{T: driftEnd + settleS, Dx: float64(b.DriftDistM * side)},
		)
	}

	sort.SliceStable(keys, func(i, j int) bool { return keys[i].T < keys[j].T })
	return BiteScript{
		Keys:        keys,
		WindowStart: windowStart,
		WindowEnd:   windowEnd,
		Duration:    keys[len(keys)-1].T,
	}
}

// PoseAt returns the float's offset at time t, linear between keyframes.
func (s *BiteScript) PoseAt(t float64) FloatPose {
	keys := s.Keys
	if len(keys) == 0 {
		return FloatPose{}
	}
	if !(t > keys[0].T) { // also catches NaN
		return FloatPose{Dy: keys[0].Dy, Dx: keys[0].Dx, Tilt: keys[0].Tilt}
	}
	for i := 1; i < len(keys); i++ {
		b := keys[i]
		if t <= b.T {
			a := keys[i-1]
			span := b.T - a.T
			u := 1.0
			if span > 0 {
				u = (t - a.T) / span
			}
			return FloatPose{
				Dy:   a.Dy + float64((b.Dy-a.Dy)*u),
				Dx:   a.Dx + float64((b.Dx-a.Dx)*u),
				Tilt: a.Tilt + float64((b.Tilt-a.Tilt)*u),
			}
		}
	}
	last := keys[len(keys)-1]
	return FloatPose{Dy: last.Dy, Dx: last.Dx, Tilt: last.Tilt}
}

// StrikeAt judges a strike at time t against the exact window.
func (s *BiteScript) StrikeAt(t float64) StrikeResult {
	if t < s.WindowStart {
		return StrikeEarly
	}
	if t > s.WindowEnd {
		return StrikeLate
	}
	return StrikeHooked
}

// MakeBottomBiteScript builds the rod tip signal of one bite of the given
// species when bottom fishing (docs/design/phase-6-bottom-fishing.md section
// 4, docs/content/techniques/bottom-fishing.md section 3.2). Only Dy moves: the
// tip deflection in metres, negative is down. leadInS is the quiet time
// before anything moves and settleS the time the tip takes to come to rest at
// the end; every shape number comes from sp.BottomBite, which the caller has
// checked is set.
//
//	tap      - small taps, then a take held still; the tip springs up when the bait is gone
//	pull     - a knock or two, a slow pull, a hold, then a hard run
//	dropback - a twitch, a pause, the tip springs up (slack line), then is pulled down
//
// The strike window is as long as the float window of the same species
// (validated), so bottom fishing is neither easier nor harder. Unlike
// MakeBiteScript it draws no side: there is no sideways axis.
func MakeBottomBiteScript(sp *gamedata.Species, leadInS, settleS float64, rng Rand) BiteScript {
	keys := []Keyframe{{}}
	b := sp.BottomBite
	var windowStart, windowEnd float64
	t := leadInS

	switch b.Kind {
	case gamedata.BottomTap:
		n := randInt(rng, b.Taps)
		for i := 0; i < n; i++ {
			d := randRange(rng, b.TapDepthM)
			keys = append(keys, Keyframe{T: t}, Keyframe{T: t + b.TapDownS, Dy: -d}, Keyframe{T: t + b.TapDownS + b.TapUpS})
			t += b.TapDownS + b.TapUpS + randRange(rng, b.GapS)
		}
		windowStart = t
		windowEnd = t + b.TakeRampS + b.TakeHoldS
		keys = append(keys,
			Keyframe{T: t},
			Keyframe{T: t + b.TakeRampS, Dy: -b.TakeDepthM},
			Keyframe{T: windowEnd, Dy: -b.TakeDepthM},
			// The bait is gone: the tip springs up past rest.
			Keyframe{T: windowEnd + b.ReleaseS, Dy: b.ReleaseKickM},
			Keyframe{T: windowEnd + b.ReleaseS + settleS},
		)
	case gamedata.BottomPull:
		n := randInt(rng, b.Knocks)
		for i := 0; i < n; i++ {
			keys = append(keys, Keyframe{T: t}, Keyframe{T: t + b.KnockS/2, Dy: -b.KnockDepthM}, Keyframe{T: t + b.KnockS})
			t += b.KnockS + randRange(rng, b.KnockGapS)
		}
		pullEnd := t + b.PullS
		holdEnd := pullEnd + b.HoldS
		runEnd := holdEnd + b.RunS
		// The window opens when the bell turns heavy (validate.mjs checks
		// where the pull crosses the heavy threshold).
		windowStart = t + b.WindowDelayS
		windowEnd = runEnd
		keys = append(keys,
			Keyframe{T: t},
			Keyframe{T: pullEnd, Dy: -b.PullDepthM},
			Keyframe{T: holdEnd, Dy: -b.PullDepthM},
			Keyframe{T: runEnd, Dy: -b.RunDepthM},
			Keyframe{T: runEnd + b.ReleaseS},
			Keyframe{T: runEnd + b.ReleaseS + settleS},
		)
	default: // gamedata.BottomDropback; the loader admits no other kind
		keys = append(keys, Keyframe{T: t}, Keyframe{T: t + b.TwitchS/2, Dy: -b.TwitchM}, Keyframe{T: t + b.TwitchS})
		t += b.TwitchS + randRange(rng, b.PauseS)
		slackEnd := t + b.RiseS + b.SlackS
		pullEnd := slackEnd + b.PullS
		// The window opens when the bell starts again after the silence.
		windowStart = slackEnd
		windowEnd = pullEnd + b.HoldS
		keys = append(keys,
			Keyframe{T: t},
			Keyframe{T: t + b.RiseS, Dy: b.RiseM},
			Keyframe{T: slackEnd, Dy: b.RiseM},
			Keyframe{T: pullEnd, Dy: -b.PullDepthM},
			Keyframe{T: windowEnd, Dy: -b.PullDepthM},
			Keyframe{T: windowEnd + b.ReleaseS},
			Keyframe{T: windowEnd + b.ReleaseS + settleS},
		)
	}

	sort.SliceStable(keys, func(i, j int) bool { return keys[i].T < keys[j].T })
	return BiteScript{
		Keys:        keys,
		WindowStart: windowStart,
		WindowEnd:   windowEnd,
		Duration:    keys[len(keys)-1].T,
	}
}
