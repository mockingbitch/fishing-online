package session

import (
	"math"

	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"

	"github.com/ufj/server/internal/fish"
	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/world"
)

// FishKind is the type of a fishing message.
type FishKind uint8

const (
	FishCast FishKind = iota + 1
	FishStrike
	FishReel
	FishRetrieve
)

// FishCommand is the content of a CastRequest, StrikeRequest, ReelInput or
// RetrieveRequest. All of it is untrusted client input; the floats arrive as
// float32 and are widened unchanged.
type FishCommand struct {
	Kind FishKind
	// Yaw, Power, Method and BaitID belong to FishCast. Method is the wire
	// value as sent: the zero value (UNSPECIFIED) means float, so a literal
	// that does not set it casts a float; any value is checked in
	// room.cast. BaitID is the bait id as sent: empty is the zone's default
	// bait; any other value is checked in room.cast too.
	Yaw, Power float64
	Method     ufjv1.FishingMethod
	BaitID     string
	// Reeling and DragSteps belong to FishReel.
	Reeling   bool
	DragSteps int32
}

// angler is what the room needs from fishing.Angler. The interface exists so
// a test can stand in an angler that misbehaves; production code always uses
// *fishing.Angler.
type angler interface {
	Cast(originX, originZ, yaw, power float64, method gamedata.Method) fishing.CastResult
	CastCooldown() uint32
	Strike()
	Retrieve()
	SetReeling(reeling bool)
	SetFrozen(frozen bool)
	AdjustDrag(steps int)
	OfferBite(speciesID string, weightKg float64) bool
	Tick() fishing.Event
	Abandon() fishing.Event
	View() fishing.View
}

// fishIntent is everything a player's fishing messages of one tick add up
// to. Messages are merged into it as they arrive and it is applied once at
// the next tick, so the work per tick is the same whether a connection sent
// one message or a hundred, and no message is thrown away:
//
//   - ReelInput: the last reeling flag wins; drag_steps add up, each
//     message first clamped to what one message may turn.
//   - StrikeRequest, RetrieveRequest: remembered as "asked this tick".
//   - CastRequest: the last one of the tick is kept, yaw, power, method
//     and bait together (they all ask for the same thing; the newest aim
//     and the newest choice of method and bait are the player's current
//     ones).
type fishIntent struct {
	reelSet bool
	reeling bool
	// dragSteps is the sum of the tick's drag_steps, every message clamped
	// to +-maxDragSteps before it is added, so an out-of-range message
	// counts the same whether or not it shares its tick with another.
	dragSteps int64

	strike   bool
	retrieve bool

	castSet    bool
	yaw, power float64
	method     ufjv1.FishingMethod
	baitID     string
}

// fish merges one fishing message into the player's intent for the next
// tick.
func (r *room) fish(id uint32, cmd FishCommand) {
	p := r.find(id)
	if p == nil {
		return
	}
	p.lastMsgTick = r.tick
	in := &p.fishIntent
	switch cmd.Kind {
	case FishReel:
		if in.reelSet {
			r.counters.fishMerged++
		}
		in.reelSet = true
		in.reeling = cmd.Reeling
		limit := int64(r.maxDragSteps)
		in.dragSteps += max(-limit, min(limit, int64(cmd.DragSteps)))
	case FishStrike:
		if in.strike {
			r.counters.fishMerged++
		}
		in.strike = true
	case FishRetrieve:
		if in.retrieve {
			r.counters.fishMerged++
		}
		in.retrieve = true
	case FishCast:
		if in.castSet {
			r.counters.fishMerged++
		}
		in.castSet = true
		in.yaw, in.power, in.method, in.baitID = cmd.Yaw, cmd.Power, cmd.Method, cmd.BaitID
	}
}

// applyFishIntent hands the tick's merged fishing messages to the angler.
// They take effect in the angler's Tick later in this tick. The order is
// fixed and does not depend on the order of arrival within the tick:
//
//  1. Reel: the last flag becomes the player's reelWanted (the room hands
//     it to the angler every tick, after this), then the summed drag
//     steps go to the angler. The sum is clamped
//     to the per-message bound of the data (input.maxDragStepsPerMessage),
//     so a burst cannot turn the drag further in one tick than one message
//     could.
//  2. Strike and retrieve. They refer to the cast that was out before this
//     tick; with both, the angler judges the strike and drops the retrieve.
//     Nothing sent alongside can make a strike disappear.
//  3. Cast. If it is accepted, reelWanted is cleared, so a new cast never
//     starts with the reel of the previous one turning, and then the reel
//     input of step 1 is applied again to the new cast (step 1 itself had
//     no effect on an idle angler).
//     It starts a new cast, so it comes last: a strike or retrieve of
//     the same tick never ends the cast that the same tick started. While
//     the earlier cast is still out it is refused as ALREADY_FISHING, also
//     when a strike or retrieve of this tick is about to end it.
func (r *room) applyFishIntent(p *player) {
	in := p.fishIntent
	p.fishIntent = fishIntent{}

	applyReel := func() {
		if in.reelSet {
			p.reelWanted = in.reeling
			limit := int64(r.maxDragSteps)
			p.angler.AdjustDrag(int(max(-limit, min(limit, in.dragSteps))))
		}
	}
	applyReel()
	if in.strike {
		if r.pt != nil {
			r.ptStrike(p)
		}
		p.angler.Strike()
	}
	if in.retrieve {
		p.angler.Retrieve()
	}
	if in.castSet {
		if reason, rejected := r.cast(p, in.yaw, in.power, in.method, in.baitID); rejected {
			if r.pt != nil {
				r.ptCastRejected(p, reason, in.method, in.baitID)
			}
			r.send(p, r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_CastRejected{
				CastRejected: &ufjv1.CastRejected{Reason: reason},
			}}))
		} else {
			p.reelWanted = false
			// The cast was accepted, so the player was idle until now and
			// the reel input above fell on an idle angler, which ignores
			// it. Apply it to the new cast: a ReelInput sent with the cast
			// must count whether or not the two share a tick.
			applyReel()
		}
	}
}

// cast applies a CastRequest. The checks run in a fixed order so a request
// with several problems always gets the same reason: already fishing, too
// soon after the previous cast, moving, a method value the server does not
// know (invalid input), a bait the zone does not offer (bait not allowed),
// then the angler's own order: invalid input, method not allowed in the
// zone, target not water. Only an accepted cast sets the player's bait, so
// a refused request never changes the bait of the cast that is out.
func (r *room) cast(p *player, yaw, power float64, wireMethod ufjv1.FishingMethod, baitID string) (ufjv1.CastRejected_Reason, bool) {
	if p.angler.View().Phase != fishing.PhaseIdle {
		return ufjv1.CastRejected_REASON_ALREADY_FISHING, true
	}
	if p.angler.CastCooldown() > 0 {
		return ufjv1.CastRejected_REASON_TOO_SOON, true
	}
	if r.isMoving(p) {
		return ufjv1.CastRejected_REASON_MOVING, true
	}
	method, known := methodFromWire(wireMethod)
	if !known {
		return ufjv1.CastRejected_REASON_INVALID_INPUT, true
	}
	// The bait (rule B1', docs/content/equipment/species-baits.md): one of
	// the zone's baits, empty for the default one.
	kind, offered := r.pondCfg.BaitKind(baitID)
	if !offered {
		return ufjv1.CastRejected_REASON_BAIT_NOT_ALLOWED, true
	}
	switch p.angler.Cast(p.state.X, p.state.Z, yaw, power, method) {
	case fishing.CastAccepted:
		p.castBait, p.castBaitID = kind, r.pondCfg.BaitID(kind)
		if r.pt != nil {
			r.ptCastAccepted(p, yaw, power, string(method))
		}
		if r.logsBaits() {
			r.logger.Info("cast accepted", "player_id", p.id, "user_id", p.userID.String(), "method", string(method), "bait_id", p.castBaitID, "server_tick", r.tick)
		}
		return 0, false
	case fishing.CastAlreadyFishing:
		return ufjv1.CastRejected_REASON_ALREADY_FISHING, true
	case fishing.CastTooSoon:
		return ufjv1.CastRejected_REASON_TOO_SOON, true
	case fishing.CastTargetNotWater:
		return ufjv1.CastRejected_REASON_TARGET_NOT_WATER, true
	case fishing.CastInvalidInput:
		return ufjv1.CastRejected_REASON_INVALID_INPUT, true
	case fishing.CastMethodNotAllowed:
		return ufjv1.CastRejected_REASON_METHOD_NOT_ALLOWED, true
	default:
		r.logger.Error("unknown cast result", "player_id", p.id)
		return ufjv1.CastRejected_REASON_UNSPECIFIED, true
	}
}

// methodFromWire maps the method of a CastRequest. UNSPECIFIED is float
// (clients from before Phase 6); a value the server does not know, negative
// ones included, is not a method at all.
func methodFromWire(m ufjv1.FishingMethod) (gamedata.Method, bool) {
	switch m {
	case ufjv1.FishingMethod_FISHING_METHOD_UNSPECIFIED, ufjv1.FishingMethod_FISHING_METHOD_FLOAT:
		return gamedata.MethodFloat, true
	case ufjv1.FishingMethod_FISHING_METHOD_BOTTOM:
		return gamedata.MethodBottom, true
	default:
		return "", false
	}
}

// wireMethod maps the method of a cast in progress. It never gives
// UNSPECIFIED: a view without a method that the wire can carry is not sent.
func wireMethod(m gamedata.Method) (ufjv1.FishingMethod, bool) {
	switch m {
	case gamedata.MethodFloat:
		return ufjv1.FishingMethod_FISHING_METHOD_FLOAT, true
	case gamedata.MethodBottom:
		return ufjv1.FishingMethod_FISHING_METHOD_BOTTOM, true
	default:
		return ufjv1.FishingMethod_FISHING_METHOD_UNSPECIFIED, false
	}
}

// isMoving is the rule behind REASON_MOVING. A player is moving when
//
//   - the previous tick changed their position, or
//   - an input that would move them is waiting in their queue: one whose
//     direction, after the clamp of the movement rule, is not zero.
//
// The cosmetic moving flag of the snapshot is deliberately not used: it
// stays set for a few ticks after a stop.
func (r *room) isMoving(p *player) bool {
	if p.movedLastTick {
		return true
	}
	for _, q := range p.queue {
		if dx, dz := world.ClampDirection(q.input.DirX, q.input.DirZ); dx != 0 || dz != 0 {
			return true
		}
	}
	return false
}

// tickAngler runs the player's angler for this tick and returns the frames
// for its event, or a zero outFrame. before is the angler's phase before
// this Tick.
func (r *room) tickAngler(p *player, before fishing.Phase) outFrame {
	ev := p.angler.Tick()
	if ev.Kind != fishing.EventResult {
		return outFrame{}
	}
	if r.pt != nil {
		r.ptResult(p, ev.Result, before)
	}
	if ev.Result.Outcome != fishing.OutcomeLanded {
		return r.resultOut(p, ev.Result)
	}
	rec := r.recordCatch(p, ev.Result)
	out := r.resultOut(p, ev.Result)
	r.journalCatch(p, landedCatch(rec))
	return out
}

// resultOut is resultFrames packed as an outFrame for the player.
func (r *room) resultOut(p *player, res fishing.Result) outFrame {
	public, own := r.resultFrames(p, res)
	return outFrame{all: public, owner: p.id, own: own}
}

// resultFrames encodes a player's FishingResult twice: public for everyone
// else in the room, own for the player whose cast ended. They differ only in
// missed_species_id, which only the owner may learn (MISS_EARLY, MISS_LATE;
// docs/design/phase-6-snakehead.md section 1); otherwise own is public.
// public never carries that field, so it is byte for byte the frame this
// room sent before the field existed.
//
// It also does what every result does to the player: own becomes the last
// result (sent again on resume if it may have been missed) and the reel
// stops being wanted.
func (r *room) resultFrames(p *player, res fishing.Result) (public, own []byte) {
	msg := &ufjv1.FishingResult{
		PlayerId:    p.id,
		Outcome:     wireOutcome(res.Outcome),
		SpeciesId:   res.SpeciesID,
		WeightG:     res.WeightG,
		BreakCause:  wireBreakCause(res.BreakCause),
		FightTicks:  res.FightTicks,
		WeightClass: r.weightClass(res),
	}
	public = r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_FishingResult{FishingResult: msg}})
	own = public
	if missed := missedSpecies(res); missed != "" {
		msg.MissedSpeciesId = missed
		own = r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_FishingResult{FishingResult: msg}})
	}
	p.reelWanted = false
	if own != nil {
		p.lastResult, p.lastResultTick = own, r.tick
	}
	return public, own
}

// missedSpecies is the species the owner may learn from a result: set only
// for the two strike misses, whatever the angler put in the Result.
func missedSpecies(res fishing.Result) string {
	if res.Outcome == fishing.OutcomeMissEarly || res.Outcome == fishing.OutcomeMissLate {
		return res.MissedSpeciesID
	}
	return ""
}

// weightClass is the class id of a landed fish, "" for any other outcome or
// when the room has no rules.
func (r *room) weightClass(res fishing.Result) string {
	if res.Outcome != fishing.OutcomeLanded || r.rules == nil {
		return ""
	}
	return r.rules.ClassID(res.SpeciesID, res.WeightG)
}

// recordCatch hands the record of a landed fish to the catch sink and
// returns it (CatchID is nil when none could be made). Only OUTCOME_LANDED
// gets here; every field is server state.
func (r *room) recordCatch(p *player, res fishing.Result) store.CatchRecord {
	rec := store.CatchRecord{
		UserID:           p.userID,
		SessionID:        r.sessionID,
		SessionStartedAt: r.startedAt,
		SpeciesID:        res.SpeciesID,
		WeightG:          res.WeightG,
		LocationID:       r.zone.ID,
		CaughtAt:         r.now(),
		GameDataSHA256:   r.dataHash,
	}
	if g := r.gear; g != nil {
		rec.RodID, rec.ReelID, rec.LineID, rec.HookID = g.RodID, g.ReelID, g.LineID, g.HookID
	}
	// The bait is the one of the cast that ended, chosen when it was
	// accepted (it outlives a resume: the seat keeps it).
	rec.BaitID = p.castBaitID
	rec.Method = string(res.Method)
	if rec.Method == "" {
		// The column refuses an empty method (CHECK fishing_method <> '');
		// every result of a cast has one, so this is a bug, not a refusal.
		r.counters.catchesLost++
		r.logger.Error("catch not recorded: result without a fishing method", "player_id", p.id, "record", rec)
		return rec
	}
	if r.catches == nil {
		r.counters.catchesLost++
		r.logger.Warn("catch not recorded: no catch sink", "record", rec)
		return rec
	}
	id, err := r.newUUID()
	if err != nil || r.sessionID == uuid.Nil {
		r.counters.catchesLost++
		r.logger.Error("catch not recorded: no id", "err", err, "record", rec)
		return rec
	}
	rec.CatchID = id
	if r.catches.Submit(rec) { // Submit logs a refused record itself
		r.counters.catchesQueued++
	} else {
		r.counters.catchesLost++
	}
	return rec
}

// fishingState returns the snapshot entry of a player, or nil when the
// player is idle. A view with a value that cannot go on the wire (a number
// that is not finite, or no method) is never sent: the entry is left out and
// the angler is reset.
func (r *room) fishingState(p *player) *ufjv1.FishingState {
	view := p.angler.View()
	if view.Phase == fishing.PhaseIdle {
		return nil
	}
	fs, ok := wireFishingState(p.id, view)
	if !ok {
		r.resetAngler(p, "fishing view cannot be sent (not finite, or no method)")
		return nil
	}
	return fs
}

// resetAngler replaces a player's angler after it produced a value that must
// not be sent. It should never happen; when it does, the player is idle
// again without a FishingResult and the error log says why.
func (r *room) resetAngler(p *player, why string) {
	view := p.angler.View()
	r.logger.Error("angler reset", "why", why, "player_id", p.id, "server_tick", r.tick,
		"phase", view.Phase.String(), "phase_ticks", view.PhaseTicks,
		"tension_n", view.TensionN, "break_n", view.BreakN, "line_out_m", view.LineOutM,
		"fish_x", view.FishX, "fish_z", view.FishZ, "drag_n", view.DragN)
	r.counters.fishResets++
	r.pond.RemoveBait(p.id)
	p.angler = r.newAngler(r.newRand())
}

// wireFloat narrows a float64 to the float32 wire format. ok is false when
// the value is NaN or infinite, or too large to be a finite float32.
func wireFloat(v float64) (float32, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > math.MaxFloat32 {
		return 0, false
	}
	return float32(v), true
}

// wireFishingState maps every field of a view onto the wire. ok is false
// when any number in it is not finite, or when the view of a cast in
// progress has no method the wire can carry.
func wireFishingState(playerID uint32, v fishing.View) (*ufjv1.FishingState, bool) {
	phase, ok := wirePhase(v.Phase)
	if !ok {
		return nil, false
	}
	method, ok := wireMethod(v.Method)
	if !ok {
		return nil, false
	}
	fs := &ufjv1.FishingState{
		PlayerId:   playerID,
		Phase:      phase,
		PhaseTicks: v.PhaseTicks,
		Reeling:    v.Reeling,
		Wearing:    v.Wearing,
		Exhausted:  v.Exhausted,
		Thrashing:  v.Thrashing,
		Method:     method,
	}
	fields := []struct {
		dst *float32
		src float64
	}{
		{&fs.FloatX, v.FloatX}, {&fs.FloatZ, v.FloatZ}, {&fs.DragN, v.DragN},
		{&fs.FishX, v.FishX}, {&fs.FishZ, v.FishZ},
		{&fs.TensionN, v.TensionN}, {&fs.BreakN, v.BreakN},
		{&fs.LineOutM, v.LineOutM}, {&fs.SpoolCapacityM, v.SpoolCapacityM},
		{&fs.SlipSpeedMs, v.SlipSpeedMs}, {&fs.ReelSpeedMs, v.ReelSpeedMs},
		{&fs.FloatDy, v.FloatDy}, {&fs.FloatDx, v.FloatDx}, {&fs.FloatTilt, v.FloatTilt},
		{&fs.TipDy, v.TipDy},
	}
	for _, f := range fields {
		value, ok := wireFloat(f.src)
		if !ok {
			return nil, false
		}
		*f.dst = value
	}
	return fs, true
}

// wirePhase maps a non-idle phase. Idle has no wire value: an idle player
// has no entry in the snapshot.
func wirePhase(p fishing.Phase) (ufjv1.FishingPhase, bool) {
	switch p {
	case fishing.PhaseCasting:
		return ufjv1.FishingPhase_FISHING_PHASE_CASTING, true
	case fishing.PhaseWaiting:
		return ufjv1.FishingPhase_FISHING_PHASE_WAITING, true
	case fishing.PhaseBiting:
		return ufjv1.FishingPhase_FISHING_PHASE_BITING, true
	case fishing.PhaseFighting:
		return ufjv1.FishingPhase_FISHING_PHASE_FIGHTING, true
	default:
		return ufjv1.FishingPhase_FISHING_PHASE_UNSPECIFIED, false
	}
}

func wireOutcome(o fishing.Outcome) ufjv1.FishingResult_Outcome {
	switch o {
	case fishing.OutcomeLanded:
		return ufjv1.FishingResult_OUTCOME_LANDED
	case fishing.OutcomeLineBreak:
		return ufjv1.FishingResult_OUTCOME_LINE_BREAK
	case fishing.OutcomeHookLost:
		return ufjv1.FishingResult_OUTCOME_HOOK_LOST
	case fishing.OutcomeMissEarly:
		return ufjv1.FishingResult_OUTCOME_MISS_EARLY
	case fishing.OutcomeMissLate:
		return ufjv1.FishingResult_OUTCOME_MISS_LATE
	case fishing.OutcomeBaitStolen:
		return ufjv1.FishingResult_OUTCOME_BAIT_STOLEN
	case fishing.OutcomeRetrieved:
		return ufjv1.FishingResult_OUTCOME_RETRIEVED
	case fishing.OutcomeAbandoned:
		return ufjv1.FishingResult_OUTCOME_ABANDONED
	default:
		return ufjv1.FishingResult_OUTCOME_UNSPECIFIED
	}
}

func wireBreakCause(c fishing.BreakCause) ufjv1.FishingResult_BreakCause {
	switch c {
	case fishing.BreakOverload:
		return ufjv1.FishingResult_BREAK_CAUSE_OVERLOAD
	case fishing.BreakWorn:
		return ufjv1.FishingResult_BREAK_CAUSE_WORN
	case fishing.BreakSpool:
		return ufjv1.FishingResult_BREAK_CAUSE_SPOOL
	default:
		return ufjv1.FishingResult_BREAK_CAUSE_UNSPECIFIED
	}
}

// MaxSignsPerTick bounds the surface signs one tick sends. The pond already
// bounds a step to 64; with the handful that landings and bite endings add,
// a tick that reaches this is a tick in which something is wrong, and what
// is cut is counted.
const MaxSignsPerTick = 96

// syncBait keeps the pond's baits in step with a player's angler. before is
// the phase before the angler's Tick of this tick, view its state after.
func (r *room) syncBait(p *player, before fishing.Phase, view fishing.View) {
	switch {
	case before == fishing.PhaseCasting && view.Phase == fishing.PhaseWaiting:
		// The float has landed.
		if r.pt != nil {
			r.ptFloatLanded(p, view)
		}
		r.addSigns(r.pond.AddBaitKind(p.id, view.FloatX, view.FloatZ, p.castBait))
	case before == fishing.PhaseBiting && view.Phase != fishing.PhaseBiting:
		// The bite is over: hooked, missed, stolen or retrieved (S2).
		r.addSigns(r.pond.EndBite(p.id))
	case before == fishing.PhaseWaiting && view.Phase != fishing.PhaseWaiting:
		// The cast ended with nothing at the bait (S3).
		r.pond.RemoveBait(p.id)
	}
}

// logsBaits reports whether the zone offers more than the default bait. Only
// then are accepted casts and bites logged with their bait: on a zone with
// one bait the lines would say nothing, at up to a line a second per
// player, from the tick goroutine.
func (r *room) logsBaits() bool { return r.pondCfg.BaitCount() > 1 }

// offerBite hands a fish that took a bait to its owner's angler and returns
// the BiteSignal to broadcast. If the angler cannot take it the fish is let
// go; with the order of a tick that cannot happen (a bait is in the pond
// exactly while its angler waits), so it is counted and logged.
func (r *room) offerBite(bite fish.Bite) []byte {
	p := r.find(bite.Owner)
	if p == nil || !p.angler.OfferBite(bite.SpeciesID, bite.WeightKg) {
		r.pond.RejectBite(bite.Owner)
		r.counters.bitesRefused++
		r.logger.Warn("bite refused by the angler", "player_id", bite.Owner, "server_tick", r.tick)
		return nil
	}
	if r.pt != nil {
		r.ptBite(p, bite)
	}
	if r.logsBaits() {
		// Which species took which bait, for the bait playtest (P-B1):
		// server log only, never sent. A bite the player then misses or
		// lets be stolen is here too.
		r.logger.Info("bite", "player_id", p.id, "user_id", p.userID.String(), "species", bite.SpeciesID, "bait_id", p.castBaitID, "server_tick", r.tick)
	}
	// Only the moment. What the float does is in each tick's FishingState,
	// one pose at a time; which fish it is stays on the server.
	return r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_BiteSignal{BiteSignal: &ufjv1.BiteSignal{
		PlayerId:  p.id,
		StartTick: r.tick,
	}}})
}

// addSigns queues surface signs for this tick. The slice belongs to the
// pond and is only valid until its next call, so the signs are copied.
func (r *room) addSigns(signs []fish.Sign) {
	for _, s := range signs {
		if len(r.signs) >= MaxSignsPerTick {
			r.counters.signsCut++
			continue
		}
		r.signs = append(r.signs, s)
	}
}

// sendSigns sends each sign of the tick to the players who can see it (G1)
// and to nobody else. A player sees a sign that is
//
//   - closer than fishAi.signs.viewM to where the player stands, or
//   - closer than fishAi.signs.floatViewM to the player's OWN float, while
//     that float is on the water (from landing until the cast ends), and
//     only when float fishing: that water is what the float zoom shows. A
//     bottom angler has no view of the water around the lead and gets signs
//     there only through the first rule (PLAN.md 16, G1). This is a cost in
//     feel, not an anti-cheat measure.
//
// Another player's float never counts. Each sign goes to a player at most
// once, whichever of the two holds. Only the position, the kind and the
// intensity leave the server: not the fish, not its species.
func (r *room) sendSigns() {
	for _, s := range r.signs {
		x, okX := wireFloat(s.X)
		z, okZ := wireFloat(s.Z)
		intensity, okI := wireFloat(s.Intensity)
		kind, okK := wireSignKind(s.Kind)
		if !(okX && okZ && okI && okK) {
			r.logger.Error("surface sign cannot be sent", "x", s.X, "z", s.Z, "kind", s.Kind, "intensity", s.Intensity, "server_tick", r.tick)
			continue
		}
		var frame []byte
		var to []uint32 // recipients, kept only for the playtest recorder
		for _, p := range r.players {
			inSight := math.Hypot(p.state.X-s.X, p.state.Z-s.Z) < r.viewM
			byOwnFloat := p.floatOut && p.baitMethod == gamedata.MethodFloat && math.Hypot(p.floatX-s.X, p.floatZ-s.Z) < r.floatViewM
			if !inSight && !byOwnFloat {
				continue
			}
			if frame == nil {
				frame = r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_SurfaceSign{SurfaceSign: &ufjv1.SurfaceSign{
					X: x, Z: z, Kind: kind, Intensity: intensity, Tick: r.tick,
				}}})
			}
			r.send(p, frame)
			if r.pt != nil {
				to = append(to, p.id)
			}
		}
		if r.pt != nil && len(to) > 0 {
			r.ptSign(s, kind, to)
		}
	}
	r.signs = r.signs[:0]
}

func wireSignKind(k fish.SignKind) (ufjv1.SurfaceSign_Kind, bool) {
	switch k {
	case fish.SignDimples:
		return ufjv1.SurfaceSign_KIND_DIMPLES, true
	case fish.SignBubbles:
		return ufjv1.SurfaceSign_KIND_BUBBLES, true
	case fish.SignSwirl:
		return ufjv1.SurfaceSign_KIND_SWIRL, true
	default:
		return ufjv1.SurfaceSign_KIND_UNSPECIFIED, false
	}
}
