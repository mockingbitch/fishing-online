package gamedata

import (
	"errors"
	"fmt"
	"math"
)

// This file loads species.json, gear.json and fishing.json. Unlike the zone
// loader it mirrors validate.mjs field for field: every field is required,
// checked for its domain, and unknown keys are rejected, because the fishing
// simulation divides by many of these numbers and trusts their signs.

// Behaviour names the fight model creates by itself. A species file may not
// use them: the model tells its own states apart by these names.
const (
	BehaviorInit      = "INIT"
	BehaviorExhausted = "EXHAUSTED"
	BehaviorBolt      = "BOLT"
	BehaviorTell      = "TELL"
)

// Lateral says how a behaviour picks its sideways direction.
type Lateral string

const (
	LateralNone   Lateral = "none"
	LateralRandom Lateral = "random"
	LateralFlip   Lateral = "flip"
)

// BiteKind selects the float signal of a species.
type BiteKind string

const (
	BiteNibble BiteKind = "nibble"
	BiteLift   BiteKind = "lift"
	BiteDrift  BiteKind = "drift"
	// BitePlunge: the float is dragged under, stays under for a drawn time,
	// comes back up and only then runs (Phase 6,
	// docs/design/phase-6-snakehead.md section 4).
	BitePlunge BiteKind = "plunge"
)

// PlungeMinUnderS is the shortest a plunge may stay under, seconds
// (validate.mjs PLUNGE_MIN_UNDER_S, assumed): long enough that "do not
// strike yet" is a decision a player can make.
const PlungeMinUnderS = 0.6

// Method is a fishing method a zone may offer (zones.json methods,
// fishing.json methods).
type Method string

const (
	MethodFloat  Method = "float"
	MethodBottom Method = "bottom"
)

// MethodInfo is what fishing.json says about one method. The bell of bottom
// fishing is presentation only and is not read by the server.
type MethodInfo struct {
	NameVi string
	// MaxTipDeflectM bounds |Dy| of every rod tip signal (bottom only).
	MaxTipDeflectM float64
}

// BottomKind selects the rod tip signal of a species when bottom fishing.
type BottomKind string

const (
	BottomTap      BottomKind = "tap"
	BottomPull     BottomKind = "pull"
	BottomDropback BottomKind = "dropback"
)

// Species is the profile of one fish species.
type Species struct {
	ID              string
	WeightKg        [2]float64
	ForcePerKgN     float64
	EnduranceS      float64
	HookHoldS       float64
	BoltDistanceM   float64
	Bolt            Bolt
	DocileUntilBolt bool
	DocileBehaviors []Behavior
	Behaviors       []Behavior
	Bite            Bite
	// BottomBite is the rod tip signal when bottom fishing; nil when the
	// species has none (it then cannot live in a zone that offers bottom).
	BottomBite *BottomBite
	// AI is how the species finds and approaches a bait before it bites.
	AI AI
}

// BottomBite holds the rod tip signal parameters of bottom fishing
// (docs/design/phase-6-bottom-fishing.md section 3). Only the fields of Kind
// are set. Only the tip deflection Dy moves, metres, negative is down. It is
// comparable, so two species with the same signal are caught.
type BottomBite struct {
	Kind BottomKind

	// tap: taps, then a take held still, then the tip springs up.
	Taps         [2]float64
	TapDownS     float64
	TapUpS       float64
	TapDepthM    [2]float64
	GapS         [2]float64
	TakeRampS    float64
	TakeDepthM   float64
	TakeHoldS    float64
	ReleaseKickM float64

	// pull: knocks, then a slow pull, a hold and a hard run.
	Knocks      [2]float64
	KnockS      float64
	KnockDepthM float64
	KnockGapS   [2]float64
	RunS        float64
	RunDepthM   float64

	// dropback: a twitch, a pause, the tip springs up (slack line) and
	// then is pulled down.
	TwitchS float64
	TwitchM float64
	PauseS  [2]float64
	RiseS   float64
	RiseM   float64
	SlackS  float64

	// pull and dropback
	PullS      float64
	PullDepthM float64
	HoldS      float64
	// pull only: the window opens WindowDelayS into the pull.
	WindowDelayS float64

	// every kind
	ReleaseS float64
}

// BottomMinSegmentTicks is the shortest a segment of a rod tip signal may
// last, in server ticks (rule 4): shorter ones could fall between two
// samples.
const BottomMinSegmentTicks = 3

// bottomWindowToleranceS is how far the bottom strike window may differ
// from the float window of the same species (rule 6).
const bottomWindowToleranceS = 0.05

// Segments returns the durations rule 4 bounds, by name.
func (b *BottomBite) Segments() []NamedValue {
	switch b.Kind {
	case BottomTap:
		return []NamedValue{{"tapDownS", b.TapDownS}, {"tapUpS", b.TapUpS}, {"gapS[0]", b.GapS[0]}, {"takeRampS", b.TakeRampS}, {"takeHoldS", b.TakeHoldS}, {"releaseS", b.ReleaseS}}
	case BottomPull:
		return []NamedValue{{"knockS/2", b.KnockS / 2}, {"knockGapS[0]", b.KnockGapS[0]}, {"pullS", b.PullS}, {"holdS", b.HoldS}, {"runS", b.RunS}, {"releaseS", b.ReleaseS}}
	case BottomDropback:
		return []NamedValue{{"twitchS/2", b.TwitchS / 2}, {"pauseS[0]", b.PauseS[0]}, {"riseS", b.RiseS}, {"slackS", b.SlackS}, {"pullS", b.PullS}, {"holdS", b.HoldS}, {"releaseS", b.ReleaseS}}
	}
	return nil
}

// Amplitudes returns the largest |Dy| of each part of the signal (rule 5).
func (b *BottomBite) Amplitudes() []NamedValue {
	switch b.Kind {
	case BottomTap:
		return []NamedValue{{"tapDepthM[1]", b.TapDepthM[1]}, {"takeDepthM", b.TakeDepthM}, {"releaseKickM", b.ReleaseKickM}}
	case BottomPull:
		return []NamedValue{{"knockDepthM", b.KnockDepthM}, {"pullDepthM", b.PullDepthM}, {"runDepthM", b.RunDepthM}}
	case BottomDropback:
		return []NamedValue{{"twitchM", b.TwitchM}, {"riseM", b.RiseM}, {"pullDepthM", b.PullDepthM}}
	}
	return nil
}

// WindowS is the length of the strike window before the grace (rule 6).
func (b *BottomBite) WindowS() float64 {
	switch b.Kind {
	case BottomTap:
		return b.TakeRampS + b.TakeHoldS
	case BottomPull:
		return b.PullS + b.HoldS + b.RunS - b.WindowDelayS
	case BottomDropback:
		return b.PullS + b.HoldS
	}
	return math.NaN()
}

// WindowS is the length of the float strike window before the grace.
func (b *Bite) WindowS() float64 {
	switch b.Kind {
	case BiteNibble:
		return b.TakeRampS + b.TakeHoldS
	case BiteLift:
		return b.LiftS + b.HoldS + b.RunS - b.WindowDelayS
	case BiteDrift:
		return b.DriftS - b.WindowDelayS
	case BitePlunge:
		return b.RunS
	}
	return math.NaN()
}

// Segments returns the durations of a float signal that must each last
// BottomMinSegmentTicks ticks, by name. Only the plunge has the rule: the
// three older signals were tuned before it and are covered by their own
// shape tests.
func (b *Bite) Segments() []NamedValue {
	if b.Kind != BitePlunge {
		return nil
	}
	return []NamedValue{{"plungeS", b.PlungeS}, {"underS[0]", b.UnderS[0]}, {"riseS", b.RiseS}, {"runS", b.RunS}}
}

// CheckFloatTicks verifies at the real tick rate that every segment of
// Segments, and the settle time when there is any segment, lasts at least
// BottomMinSegmentTicks ticks, so the tick sampling cannot cut a part of
// the plunge away (docs/design/phase-6-snakehead.md section 2).
func (b *Bite) CheckFloatTicks(tickRateHz int, settleS float64) error {
	if tickRateHz < 1 {
		return fmt.Errorf("bite: tick rate %d must be >= 1", tickRateHz)
	}
	segments := b.Segments()
	if len(segments) == 0 {
		return nil
	}
	var errs []error
	check := func(name string, seconds float64) {
		if !(seconds*float64(tickRateHz) >= BottomMinSegmentTicks-1e-9) {
			errs = append(errs, fmt.Errorf("%s: %g s is shorter than %d ticks at %d Hz", name, seconds, BottomMinSegmentTicks, tickRateHz))
		}
	}
	for _, seg := range segments {
		check("bite."+seg.Name, seg.Value)
	}
	check("fishing.bite.settleS", settleS)
	return errors.Join(errs...)
}

// NamedValue is a number with the data key it came from, for messages.
type NamedValue struct {
	Name  string
	Value float64
}

// CheckBottomTicks verifies rule 4 at the real tick rate: every segment of
// the rod tip signal, and the settle time, lasts at least
// BottomMinSegmentTicks ticks.
func (b *BottomBite) CheckBottomTicks(tickRateHz int, settleS float64) error {
	if tickRateHz < 1 {
		return fmt.Errorf("bottomBite: tick rate %d must be >= 1", tickRateHz)
	}
	var errs []error
	check := func(name string, seconds float64) {
		if !(seconds*float64(tickRateHz) >= BottomMinSegmentTicks-1e-9) {
			errs = append(errs, fmt.Errorf("%s: %g s is shorter than %d ticks at %d Hz", name, seconds, BottomMinSegmentTicks, tickRateHz))
		}
	}
	for _, seg := range b.Segments() {
		check("bottomBite."+seg.Name, seg.Value)
	}
	check("fishing.bite.settleS", settleS)
	return errors.Join(errs...)
}

// Bolt is the run a fish makes when it gets close to the bank.
type Bolt struct {
	Mult  [2]float64
	DurS  [2]float64
	TellS float64
}

// Behavior is one entry of a species' behaviour table.
type Behavior struct {
	Name    string
	Weight  float64
	Mult    [2]float64
	DurS    [2]float64
	Toward  bool
	Lateral Lateral
}

// Bite holds the float signal parameters. Only the fields of Kind are set.
type Bite struct {
	Kind BiteKind

	// nibble
	Nibbles      [2]float64
	GapS         [2]float64
	NibbleDepthM [2]float64
	NibbleWidthS float64
	TakeDepthM   float64
	TakeHoldS    float64
	TakeRampS    float64
	// After the fish lets go the float pops up by ReleasePopHeightM,
	// ReleasePopDelayS later.
	ReleasePopDelayS  float64
	ReleasePopHeightM float64

	// lift
	Touches     [2]float64
	TouchGapS   [2]float64
	TouchDepthM float64
	LiftHeightM float64
	LiftS       float64
	HoldS       float64
	RunS        float64
	RunDistM    float64
	// TouchS is the length of one touch; HoldSideM the sideways creep while
	// the float lies flat; RunDepthM and RunTilt the pose at the end of the run.
	TouchS    float64
	HoldSideM float64
	RunDepthM float64
	RunTilt   float64

	// drift
	TwitchM    float64
	PauseS     [2]float64
	DriftS     float64
	DriftDistM float64
	SinkStartS float64
	SinkDepthM float64
	// TwitchS and TwitchTilt shape the opening twitch; SinkStartDepthM and
	// SinkStartTilt the pose when the float starts to sink; EndTilt the lean
	// at the end of the drift.
	TwitchS float64
	// DriftCurve is the exponent of the sideways ease-in during the drift.
	DriftCurve      float64
	TwitchTilt      float64
	SinkStartDepthM float64
	SinkStartTilt   float64
	EndTilt         float64

	// lift and drift
	WindowDelayS float64

	// plunge. RunS, RunDistM, RunDepthM and RunTilt are shared with lift.
	// PlungeS takes the float to PlungeDepthM and shifts it UnderDriftM to
	// the side; it stays there, still, for a time drawn from UnderS; RiseS
	// brings it back to the surface, where the window opens.
	PlungeS      float64
	PlungeDepthM float64
	UnderS       [2]float64
	UnderDriftM  float64
	RiseS        float64
}

// Gear is one loadout flattened into the constants the fight model reads.
type Gear struct {
	RodID, ReelID, LineID, HookID string

	// rod
	RodPowerN       float64
	RodStiffnessNpm float64

	// reel
	MaxDragN           float64
	InitialDragN       float64
	DragStepN          float64
	RetrieveSpeedMs    float64
	ReelStallN         float64
	SpoolCapacityM     float64
	DragStiction       float64
	DragSlipGain       float64
	MaxSlipSpeedMs     float64
	SlackRetrieveBoost float64

	// line
	BreakingStrengthN   float64
	LineStiffnessNm     float64
	MinStiffnessLengthM float64
	MinLineOutM         float64
	ReelWearPerS        float64
	WearMinFishSpeedMs  float64
	WornStrength        float64

	// bait: the default bait (defaultLoadout.bait) and how attractive it is
	// to each species. The loader requires 1 for every species of every
	// zone, so the default bait never filters a fish (rule B1' of
	// docs/content/fish-ai/phase-3-fish-ai.md).
	BaitID         string
	BaitAttraction map[string]float64
	// Baits is every bait of gear.json in file order, the default one
	// included. A zone offers some of them (Data.ZoneBaits).
	Baits []Bait
}

// Bait is one bait of gear.json. Attraction is, per species id, the chance
// in [0, 1] that a fish of that species is willing to eat this kind of bait
// (rule B1'): 1 means every fish is, and no number is drawn for it.
type Bait struct {
	ID         string
	Attraction map[string]float64
}

// BaitByID returns the bait with the given id, or nil.
func (g *Gear) BaitByID(id string) *Bait {
	for i := range g.Baits {
		if g.Baits[i].ID == id {
			return &g.Baits[i]
		}
	}
	return nil
}

// FightTuning holds the species-independent constants of the fight model.
type FightTuning struct {
	SlackTensionN           float64
	LandDistanceM           float64
	MinDistanceM            float64
	LandStaminaMax          float64
	ReviveStamina           float64
	StaminaFloor            float64
	ExhaustedMult           float64
	EffortDrain             float64
	TensionDrain            float64
	RecoverPerS             float64
	WaterDragPerKg          float64
	WaterDragBase           float64
	AddedMassFactor         float64
	AddedMassBase           float64
	BoltCooldownS           float64
	LateralSpeedMs          float64
	MaxPhiRad               float64
	HookSetTensionN         float64
	HookSetMaxForceFraction float64
	HookGraceS              float64
	SlackDecay              float64
	TellMult                float64
	// HookSetMarginM keeps a new fight clear of the minimum distance.
	HookSetMarginM float64
	// TellCooldownMarginS keeps the bolt cooldown running just past the tell.
	TellCooldownMarginS float64
	// LateralMinRadiusM bounds the angular speed of a fish close to the bank.
	LateralMinRadiusM float64
}

// Fishing is fishing.json.
type Fishing struct {
	// StepHz is the fixed rate of the fight model.
	StepHz      int
	CastFlightS float64
	// CastCooldownS is the minimum time between the end of one cast and the
	// start of the next.
	CastCooldownS float64
	BiteLeadInS   float64
	StrikeGraceS  float64
	// FishAI holds the species-independent constants of the fish AI.
	FishAI FishAI
	// Session holds presence and seat-keeping durations (seconds).
	Session Session
	// SettleS is how long the float takes to come to rest after a take.
	SettleS float64
	// Methods describes every fishing method a zone may offer; float is
	// always there.
	Methods map[Method]MethodInfo
	Fight   FightTuning
	// MaxDragStepsPerMessage bounds how far one message can turn the drag
	// knob, in clicks.
	MaxDragStepsPerMessage int
	// MaxFightS is the longest a fight may last, seconds. The fish gets
	// away when it is reached.
	MaxFightS float64
	// WorldClock is the shared day; Weather the weather chain (world.go).
	WorldClock WorldClock
	Weather    Weather
}

// SubSteps returns how many fight steps one server tick runs. The step rate
// must be a whole multiple of the tick rate: a fractional count would make
// the fight run at a different speed from the one it was tuned at.
func (f *Fishing) SubSteps(tickRateHz int) (int, error) {
	if tickRateHz < 1 {
		return 0, fmt.Errorf("fishing.simulation: tick rate %d must be >= 1", tickRateHz)
	}
	if f.StepHz < tickRateHz || f.StepHz%tickRateHz != 0 {
		return 0, fmt.Errorf("fishing.simulation.stepHz: %d is not a whole multiple of the session tick rate %d", f.StepHz, tickRateHz)
	}
	return f.StepHz / tickRateHz, nil
}

// ParseSpecies decodes species.json. The result keeps the file's order, which
// matters: weighted picks walk the list in order.
func ParseSpecies(raw []byte) ([]*Species, error) {
	doc, err := decodeDocument(raw, "species")
	if err != nil {
		return nil, err
	}
	p := &problems{}
	file := newObject(p, "species", doc)
	file.header()
	var out []*Species
	ids := map[string]bool{}
	signatures := map[Bite]string{}
	bottomSignatures := map[BottomBite]string{}
	for _, o := range file.list("species", "id", 1) {
		sp := readSpecies(o)
		if !o.ok {
			continue
		}
		if sp.ID != "" && ids[sp.ID] {
			p.add("%s: duplicate id", o.where)
		}
		ids[sp.ID] = true
		// Each species must be recognisable by its float signal (PLAN.md 3.2).
		if sp.Bite.Kind != "" {
			if other, dup := signatures[sp.Bite]; dup {
				p.add("%s.bite: identical to %s; each species needs its own float signal", o.where, other)
			}
			signatures[sp.Bite] = o.where
		}
		if sp.BottomBite != nil && sp.BottomBite.Kind != "" {
			if other, dup := bottomSignatures[*sp.BottomBite]; dup {
				p.add("%s.bottomBite: identical to %s; each species needs its own rod tip signal", o.where, other)
			}
			bottomSignatures[*sp.BottomBite] = o.where
		}
		out = append(out, sp)
	}
	file.done()
	if err := p.err(); err != nil {
		return nil, err
	}
	return out, nil
}

func readSpecies(o *object) *Species {
	sp := &Species{
		ID:            o.id("id"),
		WeightKg:      o.span("weightKg", 0, true, false, 200), // upper bound: typo guard from validate.mjs
		ForcePerKgN:   o.num("forcePerKgN", positive),
		EnduranceS:    o.num("enduranceS", positive),
		HookHoldS:     o.num("hookHoldS", positive),
		BoltDistanceM: o.num("boltDistanceM", positive),
	}
	o.str("nameVi")
	o.str("nameEn")
	sp.DocileUntilBolt = o.boolean("docileUntilBolt")
	sp.AI = readAI(o.child("ai"))

	bolt := o.child("bolt")
	sp.Bolt = Bolt{Mult: bolt.positiveSpan("mult"), DurS: bolt.positiveSpan("durS"), TellS: bolt.num("tellS", nonNegative)}
	bolt.done()

	sp.Behaviors = readBehaviors(o, "behaviors", 1)
	docileMin := 0
	if sp.DocileUntilBolt {
		docileMin = 1
	}
	sp.DocileBehaviors = readBehaviors(o, "docileBehaviors", docileMin)

	bite := o.child("bite")
	sp.Bite = readBite(bite)
	bite.done()
	if o.ok && o.has("bottomBite") {
		bottom := o.child("bottomBite")
		bb := readBottomBite(bottom)
		bottom.done()
		if bottom.ok {
			sp.BottomBite = &bb
			// Rule 6: bottom fishing is neither easier nor harder than the
			// float for the same species.
			if bb.Kind != "" && sp.Bite.Kind != "" {
				if bw, fw := bb.WindowS(), sp.Bite.WindowS(); !(math.Abs(bw-fw) <= bottomWindowToleranceS+1e-9) {
					bottom.p.add("%s: the strike window lasts %g s, the float window %g s; they must match within %g s", bottom.where, bw, fw, bottomWindowToleranceS)
				}
			}
		}
	}
	o.done()
	return sp
}

func readBottomBite(o *object) BottomBite {
	kind := BottomKind(o.oneOf("kind", string(BottomTap), string(BottomPull), string(BottomDropback)))
	b := BottomBite{Kind: kind}
	switch kind {
	case BottomTap:
		b.Taps = o.span("taps", 1, false, true, math.Inf(1))
		b.TapDownS = o.num("tapDownS", positive)
		b.TapUpS = o.num("tapUpS", positive)
		b.TapDepthM = o.positiveSpan("tapDepthM")
		b.GapS = o.positiveSpan("gapS")
		b.TakeRampS = o.num("takeRampS", positive)
		b.TakeDepthM = o.num("takeDepthM", positive)
		b.TakeHoldS = o.num("takeHoldS", positive)
		b.ReleaseS = o.num("releaseS", positive)
		b.ReleaseKickM = o.num("releaseKickM", nonNegative)
	case BottomPull:
		b.Knocks = o.span("knocks", 0, false, true, math.Inf(1))
		b.KnockS = o.num("knockS", positive)
		b.KnockDepthM = o.num("knockDepthM", positive)
		b.KnockGapS = o.positiveSpan("knockGapS")
		b.PullS = o.num("pullS", positive)
		b.PullDepthM = o.num("pullDepthM", positive)
		b.HoldS = o.num("holdS", positive)
		b.RunS = o.num("runS", positive)
		b.RunDepthM = o.num("runDepthM", positive)
		b.WindowDelayS = o.num("windowDelayS", positive)
		b.ReleaseS = o.num("releaseS", positive)
		// Rule 7: the window must open before the take ends.
		if b.WindowDelayS > 0 && b.PullS > 0 && b.HoldS > 0 && b.RunS > 0 &&
			b.WindowDelayS >= b.PullS+b.HoldS+b.RunS {
			o.fail("windowDelayS", "the strike window would open after the take has ended")
		}
	case BottomDropback:
		b.TwitchS = o.num("twitchS", positive)
		b.TwitchM = o.num("twitchM", positive)
		b.PauseS = o.positiveSpan("pauseS")
		b.RiseS = o.num("riseS", positive)
		b.RiseM = o.num("riseM", positive)
		b.SlackS = o.num("slackS", positive)
		b.PullS = o.num("pullS", positive)
		b.PullDepthM = o.num("pullDepthM", positive)
		b.HoldS = o.num("holdS", positive)
		b.ReleaseS = o.num("releaseS", positive)
	default:
		for key := range o.m {
			o.ignore(key)
		}
	}
	return b
}

func readBehaviors(o *object, key string, min int) []Behavior {
	var out []Behavior
	names := map[string]bool{}
	for _, b := range o.list(key, "name", min) {
		behavior := Behavior{
			Name:    b.str("name"),
			Weight:  b.num("weight", positive),
			Mult:    b.span("mult", 0, false, false, math.Inf(1)),
			DurS:    b.positiveSpan("durS"),
			Toward:  b.boolean("toward"),
			Lateral: Lateral(b.oneOf("lateral", string(LateralNone), string(LateralRandom), string(LateralFlip))),
		}
		b.done()
		if !b.ok {
			continue
		}
		switch behavior.Name {
		case BehaviorInit, BehaviorExhausted, BehaviorBolt, BehaviorTell:
			b.p.add("%s.name: %q is reserved for the fight model", b.where, behavior.Name)
		}
		if behavior.Name != "" && names[behavior.Name] {
			b.p.add("%s: duplicate behaviour name", b.where)
		}
		names[behavior.Name] = true
		out = append(out, behavior)
	}
	return out
}

func readBite(o *object) Bite {
	kind := BiteKind(o.oneOf("kind", string(BiteNibble), string(BiteLift), string(BiteDrift), string(BitePlunge)))
	bite := Bite{Kind: kind}
	switch kind {
	case BiteNibble:
		bite.Nibbles = o.span("nibbles", 1, false, true, math.Inf(1))
		bite.GapS = o.positiveSpan("gapS")
		bite.NibbleDepthM = o.positiveSpan("nibbleDepthM")
		bite.NibbleWidthS = o.num("nibbleWidthS", positive)
		bite.TakeDepthM = o.num("takeDepthM", positive)
		bite.TakeHoldS = o.num("takeHoldS", positive)
		bite.TakeRampS = o.num("takeRampS", positive)
		bite.ReleasePopDelayS = o.num("releasePopDelayS", positive)
		bite.ReleasePopHeightM = o.num("releasePopHeightM", nonNegative)
	case BiteLift:
		bite.Touches = o.span("touches", 0, false, true, math.Inf(1))
		bite.TouchGapS = o.positiveSpan("touchGapS")
		bite.TouchDepthM = o.num("touchDepthM", positive)
		bite.LiftHeightM = o.num("liftHeightM", positive)
		bite.LiftS = o.num("liftS", positive)
		bite.HoldS = o.num("holdS", positive)
		bite.RunS = o.num("runS", positive)
		bite.RunDistM = o.num("runDistM", positive)
		bite.WindowDelayS = o.num("windowDelayS", positive)
		bite.TouchS = o.num("touchS", positive)
		bite.HoldSideM = o.num("holdSideM", nonNegative)
		bite.RunDepthM = o.num("runDepthM", positive)
		bite.RunTilt = o.num("runTilt", unit)
		// The strike window opens windowDelayS into the take and must open
		// before the take ends, or the fish could never be hooked.
		if bite.WindowDelayS > 0 && bite.LiftS > 0 && bite.HoldS > 0 && bite.RunS > 0 &&
			bite.WindowDelayS >= bite.LiftS+bite.HoldS+bite.RunS {
			o.fail("windowDelayS", "the strike window would open after the take has ended")
		}
	case BiteDrift:
		bite.TwitchM = o.num("twitchM", positive)
		bite.PauseS = o.positiveSpan("pauseS")
		bite.DriftS = o.num("driftS", positive)
		bite.DriftDistM = o.num("driftDistM", positive)
		bite.SinkStartS = o.num("sinkStartS", positive)
		bite.SinkDepthM = o.num("sinkDepthM", positive)
		bite.WindowDelayS = o.num("windowDelayS", positive)
		bite.TwitchS = o.num("twitchS", positive)
		bite.TwitchTilt = o.num("twitchTilt", unit)
		bite.SinkStartDepthM = o.num("sinkStartDepthM", nonNegative)
		bite.SinkStartTilt = o.num("sinkStartTilt", unit)
		bite.EndTilt = o.num("endTilt", unit)
		bite.DriftCurve = o.num("driftCurve", atLeastOne)
		if bite.WindowDelayS > 0 && bite.DriftS > 0 && bite.WindowDelayS >= bite.DriftS {
			o.fail("windowDelayS", "the strike window would open after the take has ended")
		}
		if bite.SinkStartS > 0 && bite.DriftS > 0 && bite.SinkStartS >= bite.DriftS {
			o.fail("sinkStartS", "must be before the end of the drift")
		}
	case BitePlunge:
		bite.PlungeS = o.num("plungeS", positive)
		bite.PlungeDepthM = o.num("plungeDepthM", positive)
		bite.UnderS = o.positiveSpan("underS")
		bite.UnderDriftM = o.num("underDriftM", nonNegative)
		bite.RiseS = o.num("riseS", positive)
		bite.RunS = o.num("runS", positive)
		bite.RunDistM = o.num("runDistM", positive)
		bite.RunDepthM = o.num("runDepthM", positive)
		bite.RunTilt = o.num("runTilt", unit)
		if bite.UnderS[0] > 0 && bite.UnderS[0] < PlungeMinUnderS-1e-9 {
			o.fail("underS", fmt.Sprintf("must start at %g s or later", PlungeMinUnderS))
		}
		// The window opens when the float is back at the surface, so the
		// run must not go as deep as the plunge.
		if bite.RunDepthM > 0 && bite.PlungeDepthM > 0 && bite.RunDepthM >= bite.PlungeDepthM {
			o.fail("runDepthM", "must be above plungeDepthM")
		}
	default:
		// The kind is unknown, so the remaining keys cannot be judged.
		for key := range o.m {
			o.ignore(key)
		}
	}
	return bite
}

// ParseGear decodes gear.json and returns the default loadout flattened.
// speciesIDs is used to check bait attraction tables.
func ParseGear(raw []byte, speciesIDs map[string]bool) (*Gear, error) {
	doc, err := decodeDocument(raw, "gear")
	if err != nil {
		return nil, err
	}
	p := &problems{}
	file := newObject(p, "gear", doc)
	file.header()

	// collect reads one group, keyed by id, and reports duplicates. order
	// holds the ids of the valid entries in file order.
	var order []string
	collect := func(group string, read func(o *object) Gear) map[string]Gear {
		items := map[string]Gear{}
		order = order[:0]
		for _, o := range file.list(group, "id", 1) {
			id := o.id("id")
			o.str("nameVi")
			part := read(o)
			o.done()
			if !o.ok {
				continue
			}
			if _, dup := items[id]; dup && id != "" {
				p.add("%s: duplicate id", o.where)
			} else {
				order = append(order, id)
			}
			items[id] = part
		}
		return items
	}

	rods := collect("rods", func(o *object) Gear {
		return Gear{RodPowerN: o.num("powerN", positive), RodStiffnessNpm: o.num("stiffnessNpm", positive)}
	})
	reels := collect("reels", func(o *object) Gear {
		g := Gear{
			MaxDragN:           o.num("maxDragN", positive),
			InitialDragN:       o.num("initialDragN", nonNegative),
			DragStepN:          o.num("dragStepN", positive),
			RetrieveSpeedMs:    o.num("retrieveSpeedMs", positive),
			ReelStallN:         o.num("reelStallN", positive),
			SpoolCapacityM:     o.num("spoolCapacityM", positive),
			DragStiction:       o.num("dragStiction", atLeastOne),
			DragSlipGain:       o.num("dragSlipGain", positive),
			MaxSlipSpeedMs:     o.num("maxSlipSpeedMs", positive),
			SlackRetrieveBoost: o.num("slackRetrieveBoost", atLeastOne),
		}
		if g.InitialDragN > g.MaxDragN && g.MaxDragN > 0 {
			o.fail("initialDragN", "exceeds maxDragN")
		}
		return g
	})
	lines := collect("lines", func(o *object) Gear {
		return Gear{
			BreakingStrengthN:   o.num("breakingStrengthN", positive),
			LineStiffnessNm:     o.num("stiffnessNm", positive),
			MinStiffnessLengthM: o.num("minStiffnessLengthM", positive),
			MinLineOutM:         o.num("minLineOutM", positive),
			ReelWearPerS:        o.num("reelWearPerS", nonNegative),
			WearMinFishSpeedMs:  o.num("wearMinFishSpeedMs", nonNegative),
			WornStrength:        o.num("wornStrength", fraction),
		}
	})
	// Hooks have no gameplay effect yet; they are checked so the file stays
	// valid, and only the id is kept (catch records store it). A bait
	// contributes its attraction table (rule B1').
	hooks := collect("hooks", func(o *object) Gear {
		o.integer("size", 1, 20)
		return Gear{}
	})
	baits := collect("baits", func(o *object) Gear {
		raw, _ := o.get("attraction")
		table, isObj := raw.(map[string]any)
		if !isObj {
			o.fail("attraction", "must be an object of species id to weight")
			return Gear{}
		}
		attractsSomething := false
		attraction := make(map[string]float64, len(table))
		for id, value := range table {
			if !speciesIDs[id] {
				o.fail("attraction", "unknown species "+id)
			}
			weight, isNum := value.(float64)
			if !isNum || weight < 0 || weight > 1 {
				o.fail("attraction."+id, "must be a number in [0, 1]")
			} else {
				attraction[id] = weight
				if weight > 0 {
					attractsSomething = true
				}
			}
		}
		if !attractsSomething {
			o.fail("attraction", "attracts no species")
		}
		return Gear{BaitAttraction: attraction}
	})
	baitOrder := append([]string(nil), order...)

	gear := &Gear{}
	loadout := file.child("defaultLoadout")
	pick := func(slot string, group map[string]Gear) (Gear, string) {
		id := loadout.str(slot)
		part, known := group[id]
		if !known && id != "" {
			loadout.fail(slot, "unknown id")
		}
		return part, id
	}
	rod, rodID := pick("rod", rods)
	reel, reelID := pick("reel", reels)
	line, lineID := pick("line", lines)
	_, hookID := pick("hook", hooks)
	bait, baitID := pick("bait", baits)
	loadout.done()
	file.done()
	if err := p.err(); err != nil {
		return nil, err
	}

	*gear = reel
	gear.RodID, gear.ReelID, gear.LineID, gear.HookID = rodID, reelID, lineID, hookID
	gear.RodPowerN, gear.RodStiffnessNpm = rod.RodPowerN, rod.RodStiffnessNpm
	gear.BreakingStrengthN = line.BreakingStrengthN
	gear.LineStiffnessNm = line.LineStiffnessNm
	gear.MinStiffnessLengthM = line.MinStiffnessLengthM
	gear.MinLineOutM = line.MinLineOutM
	gear.ReelWearPerS = line.ReelWearPerS
	gear.WearMinFishSpeedMs = line.WearMinFishSpeedMs
	gear.WornStrength = line.WornStrength
	gear.BaitID, gear.BaitAttraction = baitID, bait.BaitAttraction
	for _, id := range baitOrder {
		gear.Baits = append(gear.Baits, Bait{ID: id, Attraction: baits[id].BaitAttraction})
	}
	return gear, nil
}

// readMethods reads fishing.json methods: float is required, bottom may come
// on top of it. The bell of bottom fishing drives the client's bell only.
func readMethods(o *object) map[Method]MethodInfo {
	out := map[Method]MethodInfo{}
	if !o.ok {
		return out
	}
	if !o.has(string(MethodFloat)) {
		o.fail(string(MethodFloat), "is required; every other method comes on top of it")
	} else {
		f := o.child(string(MethodFloat))
		info := MethodInfo{NameVi: f.str("nameVi")}
		// The thresholds of the plunge and surface cues are read by the
		// client only (docs/design/phase-6-snakehead.md section 2);
		// validate.mjs checks them.
		f.ignore("plungeCueDepthM", "surfaceCueM")
		f.done()
		out[MethodFloat] = info
	}
	if o.has(string(MethodBottom)) {
		b := o.child(string(MethodBottom))
		info := MethodInfo{NameVi: b.str("nameVi"), MaxTipDeflectM: b.num("maxTipDeflectM", positive)}
		b.ignore("bell")
		b.done()
		out[MethodBottom] = info
	}
	o.done()
	return out
}

// ParseFishing decodes fishing.json.
func ParseFishing(raw []byte) (*Fishing, error) {
	doc, err := decodeDocument(raw, "fishing")
	if err != nil {
		return nil, err
	}
	p := &problems{}
	file := newObject(p, "fishing", doc)
	file.header()
	out := &Fishing{}

	sim := file.child("simulation")
	// The fight model was tuned at 60 steps per second; much coarser steps
	// make the line spring unstable.
	out.StepHz = sim.integer("stepHz", 30, 240)
	sim.done()

	cast := file.child("cast")
	out.CastFlightS = cast.num("flightS", positive)
	out.CastCooldownS = cast.num("cooldownS", nonNegative)
	cast.done()

	bite := file.child("bite")
	out.BiteLeadInS = bite.num("leadInS", nonNegative)
	out.StrikeGraceS = bite.num("strikeGraceS", nonNegative)
	if out.StrikeGraceS > 0.5 {
		bite.fail("strikeGraceS", "must be <= 0.5")
	}
	out.SettleS = bite.num("settleS", positive)
	// The float settles for settleS after the take; a grace longer than
	// that could never be used.
	if out.SettleS > 0 && out.StrikeGraceS > out.SettleS {
		bite.fail("strikeGraceS", "must not exceed settleS")
	}
	bite.done()

	out.Methods = readMethods(file.child("methods"))

	input := file.child("input")
	out.MaxDragStepsPerMessage = input.integer("maxDragStepsPerMessage", 1, 50)
	input.done()

	limits := file.child("limits")
	out.MaxFightS = limits.num("maxFightS", positive)
	if out.MaxFightS > 0 && out.MaxFightS < 60 {
		limits.fail("maxFightS", "must be a number >= 60")
	}
	limits.done()

	out.FishAI = readFishAI(file.child("fishAi"))
	out.Session = readSession(file.child("session"))
	out.WorldClock = readWorldClock(file.child("worldClock"))
	out.Weather = readWeather(file.child("weather"))

	f := file.child("fight")
	out.Fight = FightTuning{
		SlackTensionN:           f.num("slackTensionN", positive),
		LandDistanceM:           f.num("landDistanceM", positive),
		MinDistanceM:            f.num("minDistanceM", positive),
		LandStaminaMax:          f.num("landStaminaMax", fraction),
		ReviveStamina:           f.num("reviveStamina", fraction),
		StaminaFloor:            f.num("staminaFloor", fraction),
		ExhaustedMult:           f.num("exhaustedMult", nonNegative),
		EffortDrain:             f.num("effortDrain", nonNegative),
		TensionDrain:            f.num("tensionDrain", nonNegative),
		RecoverPerS:             f.num("recoverPerS", nonNegative),
		WaterDragPerKg:          f.num("waterDragPerKg", positive),
		WaterDragBase:           f.num("waterDragBase", nonNegative),
		AddedMassFactor:         f.num("addedMassFactor", atLeastOne),
		AddedMassBase:           f.num("addedMassBase", nonNegative),
		BoltCooldownS:           f.num("boltCooldownS", nonNegative),
		LateralSpeedMs:          f.num("lateralSpeedMs", nonNegative),
		MaxPhiRad:               f.num("maxPhiRad", positive),
		HookSetTensionN:         f.num("hookSetTensionN", positive),
		HookSetMaxForceFraction: f.num("hookSetMaxForceFraction", fraction),
		HookGraceS:              f.num("hookGraceS", nonNegative),
		SlackDecay:              f.num("slackDecay", positive),
		TellMult:                f.num("tellMult", nonNegative),
		HookSetMarginM:          f.num("hookSetMarginM", nonNegative),
		TellCooldownMarginS:     f.num("tellCooldownMarginS", nonNegative),
		LateralMinRadiusM:       f.num("lateralMinRadiusM", positive),
	}
	t := out.Fight
	if t.ReviveStamina > 0 && t.LandStaminaMax > 0 && t.ReviveStamina <= t.LandStaminaMax {
		f.fail("reviveStamina", "must be above landStaminaMax")
	}
	if t.LandDistanceM > 0 && t.MinDistanceM > 0 && t.LandDistanceM <= t.MinDistanceM {
		f.fail("landDistanceM", "must be above minDistanceM")
	}
	if t.MaxPhiRad >= math.Pi/2 {
		f.fail("maxPhiRad", "must be below a quarter turn")
	}
	f.done()
	file.done()
	if err := p.err(); err != nil {
		return nil, err
	}
	return out, nil
}
