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
type BiteScript struct {
	Keys []Keyframe
	// A strike inside [WindowStart, WindowEnd] hooks the fish. The window is
	// server knowledge; it never goes to a client.
	WindowStart float64
	WindowEnd   float64
	Duration    float64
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
// It follows makeBiteScript in prototypes/feel/src/sim/bite.ts operation for
// operation, including the order of the random draws.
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
	default: // gamedata.BiteDrift; the loader admits no other kind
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
