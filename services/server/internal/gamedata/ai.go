package gamedata

import (
	"fmt"
	"math"
)

// This file loads the fish AI data: the "ai" block of a species and the
// "fishAi" block of fishing.json. The rules are in
// docs/content/fish-ai/phase-3-fish-ai.md, sections 4 to 6.

// Surface sign kinds.
const (
	SignDimples = "dimples"
	SignBubbles = "bubbles"
	SignSwirl   = "swirl"
	// SignNone: the species shows no surface sign of its own (Phase 6,
	// docs/design/phase-6-snakehead.md section 2). It needs
	// ambientPerFishPerMin 0 and approach mode none, and rule 9 (one kind
	// per species of a zone) skips it. Spooked fish of every species still
	// give the swirl of G5.
	SignNone = "none"
)

// Approach sign modes.
const (
	ApproachNone  = "none"
	ApproachOnce  = "once"
	ApproachTrail = "trail"
)

// AI is how one species behaves before it bites.
type AI struct {
	// CruiseSpeedMs is the roaming speed.
	CruiseSpeedMs float64
	// A roaming fish closer than NoticeRadiusM to a settled bait starts to
	// approach it with probability NoticeChancePerS per second.
	NoticeRadiusM    float64
	NoticeChancePerS float64
	ApproachSpeedMs  float64
	// InspectDurationS is how long the fish looks at the bait; TakeChance
	// is the base chance that it then takes it.
	InspectDurationS [2]float64
	TakeChance       float64
	// StillBait, when set, scales the take chance by how long the bait has
	// been lying still.
	StillBait *StillBait
	// A float landing removes roaming fish of this species within
	// SplashRadiusM; the end of a bite removes them within StrikeRadiusM.
	SplashRadiusM float64
	StrikeRadiusM float64
	Signs         SpeciesSigns
}

// StillBait makes a species prefer a bait that has not moved: the factor
// grows linearly from MinFactor at landing to 1 at FullAfterS.
type StillBait struct {
	MinFactor  float64
	FullAfterS float64
}

// SpeciesSigns is what a species shows on the surface.
type SpeciesSigns struct {
	Kind                 string
	AmbientPerFishPerMin float64
	Approach             ApproachSign
}

// ApproachSign says what a fish shows while it swims to a bait. Mode "once":
// with probability Chance, one sign when it first comes within a distance
// drawn from DistM. Mode "trail": a sign every EveryS seconds.
type ApproachSign struct {
	Mode   string
	Chance float64
	DistM  [2]float64
	EveryS [2]float64
}

// FishAI holds the species-independent constants of the fish AI.
type FishAI struct {
	// StepHz is how often the fish AI runs per second.
	StepHz int
	// ActiveRadiusM is the radius of the disc around a bait in which
	// individual fish exist.
	ActiveRadiusM  float64
	MaxFishPerBait int
	// LandingSettleS is how long after landing a bait starts to be noticed.
	LandingSettleS float64
	// InspectDistM is how close to the bait a fish stops to look at it.
	InspectDistM   float64
	RoamTurnEveryS float64
	// CrowdBalanceTauS is the time constant of P8: in water shared by the
	// discs of two or more settled baits, the count of fish of a species
	// moves towards its density integral at (integral - count) / tau fish a
	// second (docs/content/fish-ai/crowding.md). It must be positive: P8
	// divides by it.
	CrowdBalanceTauS float64
	Signs            SignTuning
}

// SignTuning holds the constants of surface signs.
type SignTuning struct {
	// ViewM is how far a player sees a sign.
	ViewM float64
	// FloatViewM is how far from their own float a player sees a sign,
	// wherever they stand: watching the float, they see the water around it.
	FloatViewM            float64
	JitterM               float64
	NormalIntensity       float64
	SpookIntensity        float64
	MaxSpookSignsPerEvent int
}

func readAI(o *object) AI {
	ai := AI{
		CruiseSpeedMs:   o.numIn("cruiseSpeedMs", 0, 2, true),
		ApproachSpeedMs: o.numIn("approachSpeedMs", 0, 2, true),
	}
	notice := o.child("notice")
	ai.NoticeRadiusM = notice.num("radiusM", positive)
	ai.NoticeChancePerS = notice.num("chancePerS", fraction)
	notice.done()

	inspect := o.child("inspect")
	ai.InspectDurationS = inspect.span("durationS", 0, true, false, 30)
	ai.TakeChance = inspect.num("takeChance", fraction)
	if inspect.has("stillBait") {
		still := inspect.child("stillBait")
		ai.StillBait = &StillBait{
			MinFactor:  still.num("minFactor", fraction),
			FullAfterS: still.numIn("fullAfterS", 0, 300, true),
		}
		still.done()
	}
	inspect.done()

	spook := o.child("spook")
	ai.SplashRadiusM = spook.numIn("splashRadiusM", 0, 25, false)
	ai.StrikeRadiusM = spook.numIn("strikeRadiusM", 0, 25, false)
	// A fish that survives a float landing must still be able to get close
	// enough to notice the bait.
	if ai.NoticeRadiusM > 0 && ai.SplashRadiusM >= ai.NoticeRadiusM {
		spook.fail("splashRadiusM", "must be below notice.radiusM")
	}
	spook.done()

	signs := o.child("signs")
	ai.Signs.Kind = signs.oneOf("kind", SignDimples, SignBubbles, SignSwirl, SignNone)
	ai.Signs.AmbientPerFishPerMin = signs.numIn("ambientPerFishPerMin", 0, 2, false)
	if ai.Signs.Kind == SignNone && ai.Signs.AmbientPerFishPerMin != 0 {
		signs.fail("ambientPerFishPerMin", `must be 0 when kind is "none"`)
	}
	approach := signs.child("approach")
	ai.Signs.Approach.Mode = approach.oneOf("mode", ApproachNone, ApproachOnce, ApproachTrail)
	if ai.Signs.Kind == SignNone && ai.Signs.Approach.Mode != "" && ai.Signs.Approach.Mode != ApproachNone {
		approach.fail("mode", `must be none when kind is "none"`)
	}
	switch ai.Signs.Approach.Mode {
	case ApproachOnce:
		ai.Signs.Approach.Chance = approach.num("chance", unit)
		ai.Signs.Approach.DistM = approach.span("distM", 0, false, false, math.Inf(1))
		if ai.NoticeRadiusM > 0 && ai.Signs.Approach.DistM[1] >= ai.NoticeRadiusM {
			approach.fail("distM", "must stay below notice.radiusM")
		}
	case ApproachTrail:
		ai.Signs.Approach.EveryS = approach.span("everyS", 1, false, false, math.Inf(1))
	}
	approach.done()
	signs.done()
	o.done()
	return ai
}

func readFishAI(o *object) FishAI {
	out := FishAI{
		StepHz:         o.integer("stepHz", 1, 10),
		ActiveRadiusM:  o.numIn("activeRadiusM", 8, 25, false),
		MaxFishPerBait: o.integer("maxFishPerBait", 8, 500),
		LandingSettleS: o.numIn("landingSettleS", 0, 15, false),
		InspectDistM:   o.numIn("inspectDistM", 0, 2, true),
		RoamTurnEveryS: o.numIn("roamTurnEveryS", 1, 60, false),
		// At least 1 s: below that P8 would create or remove most of the
		// shared water's fish in one step. At most 10 minutes: slower than
		// that, the rule would no longer keep a crowd from emptying the water.
		CrowdBalanceTauS: o.numIn("crowdBalanceTauS", 1, 600, false),
	}
	signs := o.child("signs")
	out.Signs = SignTuning{
		ViewM:                 signs.numIn("viewM", 10, 100, false),
		FloatViewM:            signs.numIn("floatViewM", 0, 15, false),
		JitterM:               signs.numIn("jitterM", 0, 3, false),
		NormalIntensity:       signs.num("normalIntensity", fraction),
		SpookIntensity:        signs.num("spookIntensity", fraction),
		MaxSpookSignsPerEvent: signs.integer("maxSpookSignsPerEvent", 0, 4),
	}
	if out.Signs.NormalIntensity > 0 && out.Signs.SpookIntensity > 0 && out.Signs.NormalIntensity >= out.Signs.SpookIntensity {
		signs.fail("normalIntensity", "must be below spookIntensity")
	}
	signs.done()
	o.done()
	return out
}

// AISteps returns how many server ticks one fish AI step lasts. The tick
// rate must be a whole multiple of fishAi.stepHz.
func (f *Fishing) AISteps(tickRateHz int) (int, error) {
	if tickRateHz < 1 || f.FishAI.StepHz < 1 || tickRateHz%f.FishAI.StepHz != 0 {
		return 0, fmt.Errorf("fishing.fishAi.stepHz: the session tick rate %d is not a whole multiple of %d", tickRateHz, f.FishAI.StepHz)
	}
	return tickRateHz / f.FishAI.StepHz, nil
}
