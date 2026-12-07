package fishing

import (
	"math"

	"github.com/ufj/server/internal/gamedata"
)

// FightPhase is where a fight stands. Everything but FightFighting is final.
type FightPhase uint8

const (
	FightFighting FightPhase = iota
	FightLanded
	FightLineBreak
	FightHookLost
)

func (p FightPhase) String() string {
	switch p {
	case FightFighting:
		return "FIGHTING"
	case FightLanded:
		return "LANDED"
	case FightLineBreak:
		return "LINE_BREAK"
	case FightHookLost:
		return "HOOK_LOST"
	}
	return "UNKNOWN"
}

// BreakCause says why the line broke.
type BreakCause uint8

const (
	BreakNone BreakCause = iota
	// BreakOverload: tension beat the strength of a sound line.
	BreakOverload
	// BreakWorn: the line had been weakened by reeling against runs.
	BreakWorn
	// BreakSpool: no line was left on the spool.
	BreakSpool
)

func (c BreakCause) String() string {
	switch c {
	case BreakOverload:
		return "overload"
	case BreakWorn:
		return "worn"
	case BreakSpool:
		return "spool"
	}
	return ""
}

// spoolEpsilonM decides whether a break happened with the spool empty. It is
// a floating-point tolerance, not balance; every balance number of the model
// comes from game data.
const spoolEpsilonM = 1e-6

// FishBehavior is what the fish is doing right now.
type FishBehavior struct {
	Name string
	Mult float64
	// Dir is +1 when the fish swims away from the angler, -1 toward.
	Dir float64
	// Lateral is -1 left, 0 none, +1 right.
	Lateral  float64
	TimeLeft float64
}

// Fight is the complete state of one fight. It is a plain value; StepFight
// returns a new one and never keeps a reference.
//
// One dimension decides the outcome: distance along the line.
//
//	D       distance from rod tip to fish
//	LineOut line out of the reel
//	stretch = D - LineOut, tension = stiffness(LineOut) * max(0, stretch)
type Fight struct {
	Phase    FightPhase
	WeightKg float64
	// D is the distance rod tip -> fish, metres.
	D float64
	// V is the fish speed along the line, m/s. Positive is away.
	V float64
	// Phi is the angle of the fish left/right of straight ahead, radians.
	Phi     float64
	LineOut float64
	Tension float64
	// Stamina is 1 for a fresh fish and 0 for a spent one.
	Stamina  float64
	DragN    float64
	Behavior FishBehavior
	// Exhausted fish stay spent until stamina climbs above reviveStamina.
	Exhausted bool
	// Awake is false while a docile species has not bolted yet.
	Awake        bool
	BoltCooldown float64
	SlackTimer   float64
	// LineHealth is 1 for a new line and 0 for a fully worn one.
	LineHealth float64
	// BreakN is the tension at which the line breaks right now, after wear.
	BreakN     float64
	BreakCause BreakCause
	// Wearing: the player reels against a running fish, weakening the line.
	Wearing  bool
	Slipping bool
	// SlipSpeed is line leaving through the drag, m/s.
	SlipSpeed float64
	// ReelSpeed is line gained by reeling, m/s.
	ReelSpeed float64
	Time      float64
}

// FightInput is the player's input for one step.
type FightInput struct {
	Reel bool
	// DragDelta is the change of the drag setting during this step, newtons.
	// Non-finite values are ignored and the result is clamped.
	DragDelta float64
}

// FightParams is the read-only data a fight runs on.
type FightParams struct {
	Species *gamedata.Species
	Gear    *gamedata.Gear
	Tuning  *gamedata.FightTuning
}

// stiffness is the spring constant of line and rod in series, N/m.
func stiffness(lineOut float64, gear *gamedata.Gear) float64 {
	lineK := gear.LineStiffnessNm / max(lineOut, gear.MinStiffnessLengthM)
	return 1 / (1/lineK + 1/gear.RodStiffnessNpm)
}

func tensionOf(d, lineOut float64, gear *gamedata.Gear) float64 {
	return float64(stiffness(lineOut, gear) * max(0, d-lineOut))
}

func coinSide(rng Rand) float64 {
	if rng.Float64() < 0.5 {
		return -1
	}
	return 1
}

func pickBehavior(s *Fight, sp *gamedata.Species, rng Rand) FishBehavior {
	set := sp.Behaviors
	if sp.DocileUntilBolt && !s.Awake {
		set = sp.DocileBehaviors
	}
	def := &set[pickWeighted(rng, len(set), func(i int) float64 { return set[i].Weight })]
	lateral := 0.0
	switch def.Lateral {
	case gamedata.LateralRandom:
		lateral = coinSide(rng)
	case gamedata.LateralFlip:
		if s.Behavior.Lateral >= 0 {
			lateral = -1
		} else {
			lateral = 1
		}
	}
	dir := 1.0
	if def.Toward {
		dir = -1
	}
	// The draws below keep the reference order: multiplier, then duration.
	mult := randRange(rng, def.Mult)
	return FishBehavior{Name: def.Name, Mult: mult, Dir: dir, Lateral: lateral, TimeLeft: randRange(rng, def.DurS)}
}

// makeBolt starts a bolt. It wakes the fish and sets the cooldown.
func makeBolt(s *Fight, sp *gamedata.Species, tuning *gamedata.FightTuning, rng Rand) FishBehavior {
	dur := randRange(rng, sp.Bolt.DurS)
	s.Awake = true
	s.BoltCooldown = dur + tuning.BoltCooldownS
	mult := randRange(rng, sp.Bolt.Mult)
	return FishBehavior{Name: gamedata.BehaviorBolt, Mult: mult, Dir: 1, Lateral: coinSide(rng), TimeLeft: dur}
}

// NewFight returns the state right after the hook is set: the line is already
// tight and the fish has picked its first behaviour. The drag starts at the
// reel's initial setting; a caller with its own setting overwrites DragN.
//
// weightKg and distanceM come from the server, never from a client. They are
// still sanitised so that a bad caller cannot produce NaN: a weight that is
// not a positive finite number becomes the species' minimum, and a non-finite
// distance becomes the shortest possible one.
func NewFight(p FightParams, weightKg, distanceM float64, rng Rand) Fight {
	sp, gear, tuning := p.Species, p.Gear, p.Tuning
	if !finite(weightKg) || !(weightKg > 0) {
		weightKg = sp.WeightKg[0]
	}
	if !finite(distanceM) {
		distanceM = 0
	}
	d := max(distanceM, tuning.MinDistanceM+tuning.HookSetMarginM)
	k0 := stiffness(d, gear)
	setN := min(tuning.HookSetTensionN, sp.ForcePerKgN*weightKg*tuning.HookSetMaxForceFraction)
	lineOut := max(gear.MinLineOutM, d-setN/k0)
	s := Fight{
		Phase:      FightFighting,
		WeightKg:   weightKg,
		D:          d,
		LineOut:    lineOut,
		Tension:    tensionOf(d, lineOut, gear),
		Stamina:    1,
		DragN:      gear.InitialDragN,
		Behavior:   FishBehavior{Name: gamedata.BehaviorInit, Dir: 1, Lateral: 1},
		Awake:      !sp.DocileUntilBolt,
		LineHealth: 1,
		BreakN:     gear.BreakingStrengthN,
	}
	s.Behavior = pickBehavior(&s, sp, rng)
	return s
}

// StepFight advances the fight by one fixed step of dt seconds and returns
// the new state. It is pure: the only inputs are its arguments, and the only
// thing it changes besides the returned value is the position of rng.
// A fight that has ended is returned unchanged and draws nothing.
//
// The arithmetic follows prototypes/feel/src/sim/fight.ts operation for
// operation; packages/game-data/testdata/fight-vectors.json pins it.
func StepFight(prev Fight, in FightInput, dt float64, rng Rand, p FightParams) Fight {
	if prev.Phase != FightFighting {
		return prev
	}
	sp, gear, tuning := p.Species, p.Gear, p.Tuning
	s := prev
	s.Time += dt

	// 1. Player input, clamped. Never trust the raw value.
	dragDelta := in.DragDelta
	if !finite(dragDelta) {
		dragDelta = 0
	}
	s.DragN = clamp(s.DragN+dragDelta, 0, gear.MaxDragN)

	// 2. Behaviour selection.
	s.BoltCooldown = max(0, s.BoltCooldown-dt)
	if s.Stamina <= tuning.LandStaminaMax {
		s.Exhausted = true
	} else if s.Stamina >= tuning.ReviveStamina {
		s.Exhausted = false
	}
	switch {
	case s.Exhausted:
		if s.Behavior.Name != gamedata.BehaviorExhausted {
			s.Behavior = FishBehavior{Name: gamedata.BehaviorExhausted, Mult: tuning.ExhaustedMult, Dir: 1}
		}
	case s.Behavior.Name == gamedata.BehaviorTell:
		s.Behavior.TimeLeft -= dt
		if s.Behavior.TimeLeft <= 0 {
			s.Behavior = makeBolt(&s, sp, tuning, rng)
		}
	case s.D < sp.BoltDistanceM && s.BoltCooldown <= 0 && s.Behavior.Name != gamedata.BehaviorBolt:
		if sp.Bolt.TellS > 0 {
			// Thrash on the surface first so the player gets a warning.
			s.Behavior = FishBehavior{Name: gamedata.BehaviorTell, Mult: tuning.TellMult, Dir: 1, Lateral: coinSide(rng), TimeLeft: sp.Bolt.TellS}
			s.BoltCooldown = sp.Bolt.TellS + tuning.TellCooldownMarginS
		} else {
			s.Behavior = makeBolt(&s, sp, tuning, rng)
		}
	default:
		s.Behavior.TimeLeft -= dt
		if s.Behavior.TimeLeft <= 0 || s.Behavior.Name == gamedata.BehaviorExhausted {
			s.Behavior = pickBehavior(&s, sp, rng)
		}
	}

	// 3. Fish thrust.
	maxForce := float64(sp.ForcePerKgN * s.WeightKg)
	staminaFactor := tuning.StaminaFloor + float64((1-tuning.StaminaFloor)*s.Stamina)
	thrust := float64(maxForce * s.Behavior.Mult * staminaFactor * s.Behavior.Dir)

	// 4. Fish motion along the line (semi-implicit Euler).
	mass := float64(s.WeightKg*tuning.AddedMassFactor) + tuning.AddedMassBase
	waterDrag := float64(tuning.WaterDragPerKg*s.WeightKg) + tuning.WaterDragBase
	tensionBefore := tensionOf(s.D, s.LineOut, gear)
	accel := (thrust - tensionBefore - float64(waterDrag*s.V)) / mass
	s.V += float64(accel * dt)
	s.D += float64(s.V * dt)
	if s.D < tuning.MinDistanceM {
		s.D = tuning.MinDistanceM
		if s.V < 0 {
			s.V = 0
		}
	}

	// 5. Reel.
	s.ReelSpeed = 0
	if in.Reel {
		t := tensionOf(s.D, s.LineOut, gear)
		boost := 1.0
		if t < tuning.SlackTensionN {
			boost = gear.SlackRetrieveBoost
		}
		speed := float64(gear.RetrieveSpeedMs * boost * clamp(1-t/gear.ReelStallN, 0, 1))
		next := max(gear.MinLineOutM, s.LineOut-float64(speed*dt))
		s.ReelSpeed = (s.LineOut - next) / dt
		s.LineOut = next
	}

	// 6. Drag: slips once tension beats the setting (with stiction on start-up).
	tension := tensionOf(s.D, s.LineOut, gear)
	threshold := s.DragN
	if !s.Slipping {
		threshold = float64(s.DragN * gear.DragStiction)
	}
	s.SlipSpeed = 0
	if tension > threshold && s.LineOut < gear.SpoolCapacityM {
		want := min(float64((tension-s.DragN)*gear.DragSlipGain), gear.MaxSlipSpeedMs)
		next := min(s.LineOut+float64(want*dt), gear.SpoolCapacityM)
		s.SlipSpeed = (next - s.LineOut) / dt
		s.LineOut = next
		tension = tensionOf(s.D, s.LineOut, gear)
	}
	s.Slipping = s.SlipSpeed > 0
	s.Tension = tension

	// 7. Line wear and break. Reeling while the fish is running weakens the
	// line. Hauling a heavy fish that is not running may slip the drag, but
	// does not wear.
	s.Wearing = in.Reel && s.Slipping && s.V > gear.WearMinFishSpeedMs
	if s.Wearing {
		s.LineHealth = max(0, s.LineHealth-float64(gear.ReelWearPerS*dt))
	}
	s.BreakN = float64(gear.BreakingStrengthN * (gear.WornStrength + float64((1-gear.WornStrength)*s.LineHealth)))
	if tension > s.BreakN {
		s.Phase = FightLineBreak
		switch {
		case s.LineOut >= gear.SpoolCapacityM-spoolEpsilonM:
			s.BreakCause = BreakSpool
		case tension <= gear.BreakingStrengthN:
			s.BreakCause = BreakWorn
		default:
			s.BreakCause = BreakOverload
		}
		return endFight(s)
	}

	// 8. Stamina: effort and tension tire the fish, slack lets it recover.
	drain := float64(math.Abs(s.Behavior.Mult)*(tuning.EffortDrain+float64(tuning.TensionDrain*(tension/maxForce)))) / sp.EnduranceS
	s.Stamina -= float64(drain * dt)
	if tension < tuning.SlackTensionN {
		s.Stamina += float64(tuning.RecoverPerS * dt)
	}
	s.Stamina = clamp(s.Stamina, 0, 1)

	// 9. Slack line lets the hook fall out.
	if tension < tuning.SlackTensionN {
		if s.Time > tuning.HookGraceS {
			s.SlackTimer += dt
		}
	} else {
		s.SlackTimer = max(0, s.SlackTimer-float64(tuning.SlackDecay*dt))
	}
	if s.SlackTimer > sp.HookHoldS {
		s.Phase = FightHookLost
		return endFight(s)
	}

	// 10. Landing: close to the bank and spent.
	if s.D <= tuning.LandDistanceM && s.Exhausted {
		s.Phase = FightLanded
		return endFight(s)
	}

	// 11. Sideways movement. It does not affect the outcome.
	if s.Behavior.Lateral != 0 {
		effort := min(1, math.Abs(s.Behavior.Mult))
		s.Phi += float64(s.Behavior.Lateral*tuning.LateralSpeedMs*effort*dt) / max(s.D, tuning.LateralMinRadiusM)
		if math.Abs(s.Phi) > tuning.MaxPhiRad {
			s.Phi = clamp(s.Phi, -tuning.MaxPhiRad, tuning.MaxPhiRad)
			if s.Behavior.Lateral == 1 {
				s.Behavior.Lateral = -1
			} else {
				s.Behavior.Lateral = 1
			}
		}
	}

	return s
}

func endFight(s Fight) Fight {
	s.Wearing = false
	s.SlipSpeed = 0
	s.ReelSpeed = 0
	return s
}
