package fishing

import (
	"fmt"
	"math"

	"github.com/ufj/server/internal/gamedata"
)

// Phase is where an angler's fishing session stands.
type Phase uint8

const (
	// PhaseIdle: not fishing.
	PhaseIdle Phase = iota
	// PhaseCasting: the float is in the air.
	PhaseCasting
	// PhaseWaiting: the float is on the water and nothing is happening.
	PhaseWaiting
	// PhaseBiting: a fish is at the bait.
	PhaseBiting
	// PhaseFighting: a fish is hooked.
	PhaseFighting
)

func (p Phase) String() string {
	switch p {
	case PhaseIdle:
		return "IDLE"
	case PhaseCasting:
		return "CASTING"
	case PhaseWaiting:
		return "WAITING"
	case PhaseBiting:
		return "BITING"
	case PhaseFighting:
		return "FIGHTING"
	}
	return "UNKNOWN"
}

// CastResult is the answer to a cast.
type CastResult uint8

const (
	CastAccepted CastResult = iota
	// CastAlreadyFishing: the angler is not idle.
	CastAlreadyFishing
	// CastTargetNotWater: the float would not land in the water.
	CastTargetNotWater
	// CastTooSoon: the previous cast ended less than cast.cooldownS ago.
	CastTooSoon
	// CastInvalidInput: a position, the yaw or the power is NaN or infinite.
	// A well-behaved client never causes this.
	CastInvalidInput
	// CastMethodNotAllowed: the zone does not offer the requested fishing
	// method (an empty method included).
	CastMethodNotAllowed
)

// Outcome is how a cast ended.
type Outcome uint8

const (
	OutcomeNone Outcome = iota
	OutcomeLanded
	OutcomeLineBreak
	OutcomeHookLost
	// OutcomeMissEarly: struck before the take.
	OutcomeMissEarly
	// OutcomeMissLate: struck after the take.
	OutcomeMissLate
	// OutcomeBaitStolen: never struck; the fish left with the bait.
	OutcomeBaitStolen
	// OutcomeRetrieved: struck or retrieved with no fish hooked.
	OutcomeRetrieved
	// OutcomeAbandoned: the player left, or lost their seat, while a fish
	// was hooked. Nothing is recorded; the species is public, the weight is
	// not.
	OutcomeAbandoned
)

func (o Outcome) String() string {
	switch o {
	case OutcomeLanded:
		return "LANDED"
	case OutcomeLineBreak:
		return "LINE_BREAK"
	case OutcomeHookLost:
		return "HOOK_LOST"
	case OutcomeMissEarly:
		return "MISS_EARLY"
	case OutcomeMissLate:
		return "MISS_LATE"
	case OutcomeBaitStolen:
		return "BAIT_STOLEN"
	case OutcomeRetrieved:
		return "RETRIEVED"
	case OutcomeAbandoned:
		return "ABANDONED"
	}
	return "NONE"
}

// Result is the end of one cast. Every field except MissedSpeciesID may be
// public. MissedSpeciesID may go only to the owner of the cast: the session
// sends it in the owner's copy of FishingResult and leaves it out of the copy
// everyone else gets (session.resultFrames), so a Result must not be
// broadcast as it is.
type Result struct {
	Outcome Outcome
	// SpeciesID is set only when a fish was hooked (landed, line break, hook
	// lost, abandoned).
	SpeciesID string
	// MissedSpeciesID is set only for OutcomeMissEarly and OutcomeMissLate:
	// the species that let go of the bait (docs/design/phase-6-snakehead.md
	// section 1). Only the owner of the float may learn it; the fish has
	// already left the bait in the tick that reports it. On the wire as
	// FishingResult.missed_species_id, in the owner's copy only.
	MissedSpeciesID string
	// WeightG is set only for OutcomeLanded, grams.
	WeightG uint32
	// BreakCause is set only for OutcomeLineBreak.
	BreakCause BreakCause
	// FightTicks is the length of the fight in server ticks; zero when no
	// fish was hooked.
	FightTicks uint32
	// Method is the fishing method of the cast that ended; every Result
	// has it. The method was chosen by the player, so it is public.
	Method gamedata.Method
}

// EventKind tells what a Tick produced.
type EventKind uint8

const (
	EventNone EventKind = iota
	// EventResult: the cast ended; the angler is idle again.
	EventResult
)

// Event is what one Tick produced for the caller to broadcast.
//
// A Tick never starts a bite: bites come from the fish AI through OfferBite.
// What the float does is revealed one tick at a time through View, never
// ahead of time.
type Event struct {
	Kind EventKind
	// Result is set for EventResult.
	Result Result
}

// View is the public state of an angler, for the snapshot.
type View struct {
	Phase Phase
	// PhaseTicks counts server ticks since the phase began.
	PhaseTicks uint32
	// FloatX, FloatZ: where the float lands or sits. Zero when idle.
	FloatX, FloatZ float64
	DragN          float64
	Reeling        bool

	// Method is the fishing method of the cast; empty when idle.
	Method gamedata.Method

	// FloatDy, FloatDx, FloatTilt: the float's offset from rest at this very
	// tick. Zero outside PhaseBiting and always zero when bottom fishing.
	// This (or TipDy) is the only form in which the bite script ever leaves
	// the angler: the pose of now, never of later.
	FloatDy, FloatDx, FloatTilt float64
	// TipDy: the rod tip deflection at this very tick, metres, negative is
	// down. Non-zero only in PhaseBiting when bottom fishing.
	TipDy float64

	// The fields below are zero outside PhaseFighting.
	// FishX, FishZ: where the line enters the water above the fish. For
	// display only: origin + D·(sin, cos)(yaw + Phi) when that is water,
	// otherwise the water point nearest to it (fishview.go). Not finite
	// when the fight is not (the session then resets the angler).
	FishX, FishZ   float64
	TensionN       float64
	BreakN         float64
	LineOutM       float64
	SpoolCapacityM float64
	SlipSpeedMs    float64
	ReelSpeedMs    float64
	Wearing        bool
	Exhausted      bool
	// Thrashing: the fish is on the surface just before a run.
	Thrashing bool
}

// Config is the read-only setup shared by every angler of one zone at one
// tick rate.
type Config struct {
	world     gamedata.World
	zone      *gamedata.ZoneFishing
	species   []*gamedata.Species
	gear      *gamedata.Gear
	fishing   *gamedata.Fishing
	tickRate  float64
	subSteps  int
	dt        float64
	castTicks uint32
	// cooldownTicks is cast.cooldownS in ticks, rounded up; zero for none.
	cooldownTicks uint32
	// maxFightTicks is limits.maxFightS in ticks.
	maxFightTicks uint32
	// methods are the fishing methods the zone offers, in file order.
	methods []gamedata.Method
}

// NewConfig prepares a zone for fishing. It fails when the zone is unknown or
// cannot be fished, when the fight step rate is not a whole multiple of the
// tick rate, when the zone lists no fishing method, or when the zone offers
// bottom fishing and a species has no rod tip signal or one with a segment
// too short for the tick rate.
func NewConfig(data *gamedata.Data, zoneID string, tickRateHz int) (*Config, error) {
	if data == nil || data.Gear == nil || data.Fishing == nil {
		return nil, fmt.Errorf("fishing: game data is incomplete")
	}
	zone := data.Zones[zoneID]
	if zone == nil {
		return nil, fmt.Errorf("fishing: unknown zone %q", zoneID)
	}
	if zone.Fishing == nil || len(zone.Fishing.Species) == 0 {
		return nil, fmt.Errorf("fishing: zone %q has no fishing data", zoneID)
	}
	subSteps, err := data.Fishing.SubSteps(tickRateHz)
	if err != nil {
		return nil, err
	}
	cfg := &Config{
		world:    zone.World,
		zone:     zone.Fishing,
		gear:     data.Gear,
		fishing:  data.Fishing,
		tickRate: float64(tickRateHz),
		subSteps: subSteps,
		dt:       1 / float64(data.Fishing.StepHz),
	}
	for _, id := range zone.Fishing.Species {
		sp := data.SpeciesByID(id)
		if sp == nil {
			return nil, fmt.Errorf("fishing: zone %q lists unknown species %q", zoneID, id)
		}
		cfg.species = append(cfg.species, sp)
	}
	if len(zone.Methods) == 0 {
		// A nil list would refuse every cast, the float included.
		return nil, fmt.Errorf("fishing: zone %q lists no fishing method", zoneID)
	}
	cfg.methods = append([]gamedata.Method(nil), zone.Methods...)
	for _, sp := range cfg.species {
		if err := sp.Bite.CheckFloatTicks(tickRateHz, data.Fishing.SettleS); err != nil {
			return nil, fmt.Errorf("fishing: species %q: %w", sp.ID, err)
		}
	}
	if cfg.Allows(gamedata.MethodBottom) {
		for _, sp := range cfg.species {
			if sp.BottomBite == nil {
				return nil, fmt.Errorf("fishing: zone %q offers bottom fishing but species %q has no bottomBite", zoneID, sp.ID)
			}
			if err := sp.BottomBite.CheckBottomTicks(tickRateHz, data.Fishing.SettleS); err != nil {
				return nil, fmt.Errorf("fishing: species %q: %w", sp.ID, err)
			}
		}
	}
	cfg.castTicks = ticksRounded(data.Fishing.CastFlightS * cfg.tickRate)
	cfg.maxFightTicks = ticksCeil(data.Fishing.MaxFightS * cfg.tickRate)
	if data.Fishing.CastCooldownS > 0 {
		cfg.cooldownTicks = ticksCeil(data.Fishing.CastCooldownS * cfg.tickRate)
	}
	return cfg, nil
}

// Allows reports whether the zone offers the fishing method. The empty
// method is never offered.
func (c *Config) Allows(m gamedata.Method) bool {
	for _, allowed := range c.methods {
		if m == allowed {
			return true
		}
	}
	return false
}

// SubSteps returns how many fight steps one Tick runs.
func (c *Config) SubSteps() int { return c.subSteps }

// MaxDragSteps returns how many clicks one AdjustDrag call can turn the drag
// knob (input.maxDragStepsPerMessage).
func (c *Config) MaxDragSteps() int { return c.fishing.MaxDragStepsPerMessage }

// MaxFightTicks returns the longest a fight may last, in ticks.
func (c *Config) MaxFightTicks() uint32 { return c.maxFightTicks }

// CooldownTicks returns the minimum spacing between the end of a cast and
// the next cast, in ticks.
func (c *Config) CooldownTicks() uint32 { return c.cooldownTicks }

// CastTicks returns how long the float is in the air, in ticks.
func (c *Config) CastTicks() uint32 { return c.castTicks }

// maxPhaseTicks caps any duration turned into ticks, so that absurd data can
// never overflow a counter. It is far beyond any real phase.
const maxPhaseTicks = 1 << 30

func ticksRounded(ticks float64) uint32 {
	return clampTicks(math.Round(ticks))
}

func ticksCeil(ticks float64) uint32 {
	return clampTicks(math.Ceil(ticks))
}

func clampTicks(ticks float64) uint32 {
	if !(ticks >= 1) { // also catches NaN
		return 1
	}
	if ticks > maxPhaseTicks {
		return maxPhaseTicks
	}
	return uint32(ticks)
}

// Angler is the fishing session of one player. It is not safe for concurrent
// use; the room goroutine owns it.
type Angler struct {
	cfg *Config
	rng Rand

	phase      Phase
	phaseTicks uint32

	// Player settings. The drag persists across casts.
	dragN   float64
	reeling bool

	// frozen holds a fight still while nobody is at the controls (see
	// SetFrozen). The caller sets it every tick; it has no effect outside
	// PhaseFighting.
	frozen bool

	// cooldownLeft counts down the ticks during which a new cast is still
	// refused. Zero from the start: the first cast is never delayed.
	cooldownLeft uint32

	// Commands waiting for the next Tick.
	strikePending   bool
	retrievePending bool

	// The cast. method is set when a cast is accepted and cleared when it
	// ends.
	method           gamedata.Method
	originX, originZ float64
	yaw              float64
	distanceM        float64
	floatX, floatZ   float64

	// The fish. Server knowledge only.
	species  *gamedata.Species
	weightKg float64
	script   BiteScript
	fight    Fight
}

// NewAngler returns an idle angler that draws all its randomness from rng,
// which it keeps for its whole life. A live game passes NewSecureRand();
// tests pass a fixed stream.
func NewAngler(cfg *Config, rng Rand) *Angler {
	return &Angler{cfg: cfg, rng: rng, dragN: cfg.gear.InitialDragN}
}

// Cast starts a cast from (originX, originZ) in direction yaw, where forward
// is (sin yaw, cos yaw), with the given fishing method. power in [0, 1] maps
// onto the zone's cast distance range and is clamped. The caller has already
// checked that the player stands still. The checks run in a fixed order:
// already fishing, too soon, invalid input, method not allowed (the empty
// method included), target not water.
func (a *Angler) Cast(originX, originZ, yaw, power float64, method gamedata.Method) CastResult {
	if a.phase != PhaseIdle {
		return CastAlreadyFishing
	}
	if a.cooldownLeft > 0 {
		return CastTooSoon
	}
	if !finite(originX) || !finite(originZ) || !finite(yaw) || !finite(power) {
		return CastInvalidInput
	}
	if !a.cfg.Allows(method) {
		return CastMethodNotAllowed
	}
	power = clamp(power, 0, 1)
	span := a.cfg.zone.CastDistanceM
	distance := span[0] + float64(power*(span[1]-span[0]))
	x := originX + float64(math.Sin(yaw)*distance)
	z := originZ + float64(math.Cos(yaw)*distance)
	if !a.cfg.world.InWater(x, z) {
		return CastTargetNotWater
	}
	a.method = method
	a.originX, a.originZ, a.yaw = originX, originZ, yaw
	a.distanceM = distance
	a.floatX, a.floatZ = x, z
	a.reeling = false
	a.strikePending, a.retrievePending = false, false
	a.enter(PhaseCasting)
	return CastAccepted
}

// CastCooldown returns for how many more ticks a cast would be refused as
// CastTooSoon. Zero means a cast may be made now.
func (a *Angler) CastCooldown() uint32 { return a.cooldownLeft }

// Strike asks to set the hook. It is judged in the next Tick. With no fish at
// the bait it simply ends the cast. Ignored when idle or already fighting.
func (a *Angler) Strike() {
	if a.phase == PhaseCasting || a.phase == PhaseWaiting || a.phase == PhaseBiting {
		a.strikePending = true
	}
}

// Retrieve asks to reel in and stop fishing. Ignored when idle and while a
// fish is hooked.
func (a *Angler) Retrieve() {
	if a.phase == PhaseCasting || a.phase == PhaseWaiting || a.phase == PhaseBiting {
		a.retrievePending = true
	}
}

// SetReeling records whether the reel handle is being turned. The flag is
// remembered until changed or until the cast ends. Ignored when idle.
func (a *Angler) SetReeling(reeling bool) {
	if a.phase != PhaseIdle {
		a.reeling = reeling
	}
}

// AdjustDrag turns the drag knob by steps clicks of the reel's dragStepN;
// positive tightens. steps is clamped to +-input.maxDragStepsPerMessage and the
// setting to [0, maxDragN]. During a fight the new setting applies from the
// next Tick. Ignored when idle.
func (a *Angler) AdjustDrag(steps int) {
	if a.phase == PhaseIdle || steps == 0 {
		return
	}
	limit := a.cfg.fishing.MaxDragStepsPerMessage
	steps = max(-limit, min(limit, steps))
	gear := a.cfg.gear
	a.dragN = clamp(a.dragN+float64(float64(steps)*gear.DragStepN), 0, gear.MaxDragN)
}

// SetFrozen holds a fight still while the player is not at the controls
// (no recent PlayerMove: hidden tab, lost connection). While frozen in
// PhaseFighting, Tick changes nothing at all: the fish, the tension, the
// stamina, every counter of the fight, the fight clock (limits.maxFightS)
// and the random stream all stay where they are, so the fight resumes from
// exactly the same state and plays out exactly as if it had never stopped.
// The other phases are not affected: a waiting float can still get a bite,
// and a bite nobody strikes still ends as MISS_LATE or BAIT_STOLEN. The
// flag outlives the cast; the caller sets it every tick.
func (a *Angler) SetFrozen(frozen bool) { a.frozen = frozen }

// Frozen reports the last value given to SetFrozen.
func (a *Angler) Frozen() bool { return a.frozen }

// Abandon ends the cast at once because the player has left or lost their
// seat. A hooked fish ends as OutcomeAbandoned (species, no weight); a float
// in the air, on the water or under a bite is simply retrieved; an idle
// angler produces EventNone. A bite in progress is the caller's to end in
// the fish AI, as for any other result.
func (a *Angler) Abandon() Event {
	// A strike or retrieve still pending dies with the cast: the next Tick
	// finds the angler idle, and an idle Tick drops pending commands.
	switch a.phase {
	case PhaseCasting, PhaseWaiting, PhaseBiting:
		return a.finish(Result{Outcome: OutcomeRetrieved})
	case PhaseFighting:
		return a.finish(Result{Outcome: OutcomeAbandoned, SpeciesID: a.species.ID, FightTicks: a.phaseTicks})
	}
	return Event{}
}

// Tick advances the angler by one server tick and returns what happened.
func (a *Angler) Tick() Event {
	strike, retrieve := a.strikePending, a.retrievePending
	a.strikePending, a.retrievePending = false, false

	switch a.phase {
	case PhaseIdle:
		if a.cooldownLeft > 0 {
			a.cooldownLeft--
		}

	case PhaseCasting, PhaseWaiting:
		if strike || retrieve {
			return a.finish(Result{Outcome: OutcomeRetrieved})
		}
		a.phaseTicks++
		// The float lands; from here the angler waits, for as long as it
		// takes, until the fish AI offers a bite (OfferBite) or the player
		// gives up.
		if a.phase == PhaseCasting && a.phaseTicks >= a.cfg.castTicks {
			a.enter(PhaseWaiting)
		}

	case PhaseBiting:
		// A strike wins over a retrieve that arrives in the same tick: both
		// mean "pull", and the strike is the one with a verdict.
		if strike {
			return a.judgeStrike()
		}
		if retrieve {
			return a.finish(Result{Outcome: OutcomeRetrieved})
		}
		a.phaseTicks++
		if a.biteTime() > a.script.Duration {
			return a.finish(Result{Outcome: OutcomeBaitStolen})
		}

	case PhaseFighting:
		if a.frozen {
			return Event{}
		}
		return a.stepFight()
	}
	return Event{}
}

// View returns the public state. See the package comment for what it hides.
func (a *Angler) View() View {
	if a.phase == PhaseIdle {
		return View{Phase: PhaseIdle, PhaseTicks: a.phaseTicks, DragN: a.dragN}
	}
	v := View{
		Phase:      a.phase,
		PhaseTicks: a.phaseTicks,
		FloatX:     a.floatX,
		FloatZ:     a.floatZ,
		DragN:      a.dragN,
		Reeling:    a.reeling,
		Method:     a.method,
	}
	if a.phase == PhaseBiting {
		pose := a.script.PoseAt(a.biteTime())
		if a.method == gamedata.MethodBottom {
			// A rod tip script moves Dy only; nothing goes into the float.
			v.TipDy = pose.Dy
		} else {
			v.FloatDy, v.FloatDx, v.FloatTilt = pose.Dy, pose.Dx, pose.Tilt
		}
	}
	if a.phase == PhaseFighting {
		f := &a.fight
		v.FishX, v.FishZ, _ = a.fishOnWater()
		v.TensionN = f.Tension
		v.BreakN = f.BreakN
		v.LineOutM = f.LineOut
		v.SpoolCapacityM = a.cfg.gear.SpoolCapacityM
		// A frozen fight shows nothing moving: no reel turning, no drag
		// slipping, no wear warning. Speeds of the last step would claim a
		// motion that is not happening.
		if !a.frozen {
			v.SlipSpeedMs = f.SlipSpeed
			v.ReelSpeedMs = f.ReelSpeed
			v.Wearing = f.Wearing
		}
		v.Exhausted = f.Exhausted
		v.Thrashing = f.Behavior.Name == gamedata.BehaviorTell
	}
	return v
}

// rawFish is where the fight puts the fish: origin + D·(sin, cos)(yaw + Phi),
// computed exactly as View always has.
func (a *Angler) rawFish() (x, z float64) {
	f := &a.fight
	angle := a.yaw + f.Phi
	return a.originX + float64(f.D*math.Sin(angle)), a.originZ + float64(f.D*math.Cos(angle))
}

// fishOnWater is where View shows the fish of the fight: rawFish, or the
// water nearest to it when it is not water (fishview.go). It reads the
// angler and changes nothing.
func (a *Angler) fishOnWater() (x, z float64, how fishPlacement) {
	rx, rz := a.rawFish()
	return fishOnWater(a.cfg.world, rx, rz, a.floatX, a.floatZ)
}

func (a *Angler) enter(phase Phase) {
	a.phase = phase
	a.phaseTicks = 0
}

// biteTime is the time into the bite script, seconds. It is computed from the
// tick count rather than accumulated, so it never drifts.
func (a *Angler) biteTime() float64 {
	return float64(a.phaseTicks) / a.cfg.tickRate
}

func (a *Angler) params() FightParams {
	return FightParams{Species: a.species, Gear: a.cfg.gear, Tuning: &a.cfg.fishing.Fight}
}

// OfferBite is how the fish AI hands a fish to the angler: an individual of
// the given species and weight has taken the bait. It starts that species'
// signal for the cast's method (float signal, or rod tip signal when bottom
// fishing) and reports true. It reports false, and changes nothing, when the
// angler is not waiting with its bait in the water, when the species is not
// one of the zone's, when bottom fishing and the species has no rod tip
// signal, or when the weight is not a finite number; the caller then lets
// the fish go.
//
// It is called after the angler's Tick of the same server tick, so the tick
// of the offer is bite time 0 and View().PhaseTicks is 0 in it. The weight is
// clamped to the species' range. The only randomness the angler adds is the
// shape of the signal, from its own stream.
func (a *Angler) OfferBite(speciesID string, weightKg float64) bool {
	if a.phase != PhaseWaiting || !finite(weightKg) {
		return false
	}
	var species *gamedata.Species
	for _, sp := range a.cfg.species {
		if sp.ID == speciesID {
			species = sp
		}
	}
	if species == nil {
		return false
	}
	bottom := a.method == gamedata.MethodBottom
	if bottom && species.BottomBite == nil {
		return false
	}
	a.species = species
	a.weightKg = clamp(weightKg, species.WeightKg[0], species.WeightKg[1])
	if bottom {
		a.script = MakeBottomBiteScript(a.species, a.cfg.fishing.BiteLeadInS, a.cfg.fishing.SettleS, a.rng)
	} else {
		a.script = MakeBiteScript(a.species, a.cfg.fishing.BiteLeadInS, a.cfg.fishing.SettleS, a.rng)
	}
	a.enter(PhaseBiting)
	return true
}

// BiteWindow returns the strike window and the length of the bite in
// progress, in seconds of bite time (View().PhaseTicks divided by the tick
// rate, the time judgeStrike reads): a strike judged at bite time t hooks
// when startS <= t <= endS + bite.strikeGraceS, and the bite ends as
// OutcomeBaitStolen once t passes durationS. ok is false outside
// PhaseBiting. It reads the angler and changes nothing; it draws nothing
// from the random stream. For the playtest recorder only: the window is
// server knowledge and never goes to a client.
func (a *Angler) BiteWindow() (startS, endS, durationS float64, ok bool) {
	if a.phase != PhaseBiting {
		return 0, 0, 0, false
	}
	return a.script.WindowStart, a.script.WindowEnd, a.script.Duration, true
}

// BiteSignalStart returns the bite time, in seconds, at which the float (or
// the rod tip) of the bite in progress first leaves rest: the end of the
// quiet lead-in. For a snakehead's plunge it is the moment the float starts
// going under, so a strike before it was made before the plunge and one
// between it and the window start while the float was under. ok is false
// outside PhaseBiting. Like BiteWindow it reads the script, changes nothing
// and draws nothing; for the playtest recorder only.
func (a *Angler) BiteSignalStart() (float64, bool) {
	if a.phase != PhaseBiting {
		return 0, false
	}
	return a.script.signalStart(), true
}

// judgeStrike decides a strike at the current bite time. The grace extends
// the end of the window only: it forgives a strike that left the client in
// time and arrived late, and gives nothing to a strike that came too early.
func (a *Angler) judgeStrike() Event {
	t := a.biteTime()
	verdict := a.script.StrikeAt(t)
	if verdict == StrikeLate && t <= a.script.WindowEnd+a.cfg.fishing.StrikeGraceS {
		verdict = StrikeHooked
	}
	switch verdict {
	case StrikeEarly:
		return a.finish(Result{Outcome: OutcomeMissEarly, MissedSpeciesID: a.species.ID})
	case StrikeLate:
		return a.finish(Result{Outcome: OutcomeMissLate, MissedSpeciesID: a.species.ID})
	}
	a.fight = NewFight(a.params(), a.weightKg, a.distanceM, a.rng)
	a.fight.DragN = a.dragN
	a.enter(PhaseFighting)
	return Event{}
}

func (a *Angler) stepFight() Event {
	a.phaseTicks++
	p := a.params()
	// The angler owns the drag setting; the fight follows it.
	a.fight.DragN = a.dragN
	in := FightInput{Reel: a.reeling}
	for i := 0; i < a.cfg.subSteps && a.fight.Phase == FightFighting; i++ {
		a.fight = StepFight(a.fight, in, a.cfg.dt, a.rng, p)
	}
	result := Result{SpeciesID: a.species.ID, FightTicks: a.phaseTicks}
	switch a.fight.Phase {
	case FightLanded:
		result.Outcome = OutcomeLanded
		result.WeightG = uint32(math.Round(a.weightKg * 1000))
	case FightLineBreak:
		result.Outcome = OutcomeLineBreak
		result.BreakCause = a.fight.BreakCause
	case FightHookLost:
		result.Outcome = OutcomeHookLost
	default:
		// The fight model has no clock of its own and has states that never
		// end (a spent heavy fish that nobody reels in holds the line just
		// taut for ever). limits.maxFightS ends them here, outside the fight
		// maths: after that long the fish works itself free.
		if a.phaseTicks < a.cfg.maxFightTicks {
			return Event{}
		}
		result.Outcome = OutcomeHookLost
	}
	return a.finish(result)
}

// finish ends the cast and forgets the fish. Only the drag setting survives.
// The result carries the method of the cast that ended.
func (a *Angler) finish(result Result) Event {
	result.Method = a.method
	a.method = ""
	a.species = nil
	a.weightKg = 0
	a.script = BiteScript{}
	a.fight = Fight{}
	a.reeling = false
	a.originX, a.originZ, a.yaw, a.distanceM = 0, 0, 0, 0
	a.floatX, a.floatZ = 0, 0
	// The result is reported in this tick, R. Counting from the next tick,
	// a cast is accepted again in tick R + cooldownTicks.
	if a.cfg.cooldownTicks > 0 {
		a.cooldownLeft = a.cfg.cooldownTicks - 1
	}
	a.enter(PhaseIdle)
	return Event{Kind: EventResult, Result: result}
}
