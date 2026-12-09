// Package fishing is the authoritative fishing simulation: the only code that
// decides what a cast, a strike and a fight lead to. It is pure. It imports no
// protocol, does no I/O, reads no clock, starts no goroutine, and draws all
// randomness from a Rand that the caller hands in. Every balance and shape
// number comes from packages/game-data through internal/gamedata. Two numbers
// remain in code, neither of them tuning: spoolEpsilonM, a floating-point
// tolerance, and the even chance (0.5) with which a fish picks left or right.
//
// # Layers
//
//   - Rand: the source of randomness. NewSecureRand (ChaCha8 keyed from the
//     operating system) for a live game; RNG (mulberry32, identical to the
//     reference generator) for the recorded vectors and for tests.
//   - NewFight / StepFight: the scalar fight model (tension, drag with
//     stiction, line wear, stamina, exhaustion, bolt with a warning, slack and
//     hook loss, landing). One call is one fixed step of 1/stepHz seconds.
//   - MakeBiteScript / PoseAt / StrikeAt: the float signal of each species and
//     the strike window.
//   - MakeBottomBiteScript: the rod tip signal of each species when bottom
//     fishing (Phase 6). Go only: it has no counterpart in the prototype and
//     is checked against packages/game-data/testdata/bottom-tip-vectors.json,
//     which this package writes.
//   - Angler: the fishing session of one player, counted in server ticks. This
//     is what a room drives.
//
// The fight and bite code is a port of prototypes/feel/src/sim. It must stay
// equal to packages/game-data/testdata/fight-vectors.json number for number;
// the tests replay that file. Change the model and the vectors together.
//
// # Driving an Angler from a room
//
// Build one Config per zone when the room starts (it fails if the fight step
// rate is not a whole multiple of the tick rate) and one Angler per player,
// each with its own unpredictable stream:
//
//	cfg, err := fishing.NewConfig(data, zone.ID, tickRateHz)
//	angler := fishing.NewAngler(cfg, fishing.NewSecureRand())
//
// All methods must be called from the room goroutine. Within one server tick:
//
//  1. Apply the player's messages, in arrival order:
//     CastRequest      -> angler.Cast(player.X, player.Z, yaw, power, method)
//     the room first checks angler.CastCooldown() (REASON_TOO_SOON) and
//     that the player stands still (REASON_MOVING), in that order;
//     a CastResult other than CastAccepted becomes a CastRejected.
//     StrikeRequest    -> angler.Strike()
//     ReelInput        -> angler.SetReeling(reeling); angler.AdjustDrag(steps)
//     RetrieveRequest  -> angler.Retrieve()
//     When a strike and a retrieve reach the same Tick during a bite, the
//     strike is judged and the retrieve is dropped.
//  2. Call angler.Tick() exactly once, for every angler, fishing or not.
//  3. Handle the returned Event:
//     EventResult      -> FishingResult from ev.Result; write the catch record
//     outside the tick when Outcome is OutcomeLanded.
//  4. Tell the fish AI (internal/fish) what the Tick did to the bait: the
//     float landed (Casting -> Waiting), a bite ended, or the cast ended
//     with nothing at the bait.
//  5. When the fish AI reports that a fish took this angler's bait, call
//     angler.OfferBite(speciesID, weightKg): the bite begins in this tick
//     (BiteSignal{start_tick: this tick}). If it reports false, give the
//     fish back to the fish AI.
//  6. Put angler.View() into the snapshot unless View().Phase is PhaseIdle.
//     While the phase is not PhaseIdle the room ignores the player's movement.
//
// The angler decides nothing about fish: not when one bites, not which
// species, not how heavy. All of that comes from the fish AI through
// OfferBite. From the bite on, everything is the angler's.
//
// A player who disconnects is handled by dropping the Angler: nothing is left
// running and no result is produced.
//
// # Timing rules
//
//   - Commands take effect in the next Tick, never in between, so events come
//     out of Tick only. At most one event per Tick.
//   - A Tick that changes the phase does nothing else. After the Tick that
//     reports a bite, View().PhaseTicks is 0 and bite time 0 is that tick.
//   - Casting lasts cast.flightS rounded to ticks (at least one). Waiting
//     has no length of its own: it lasts until the fish AI (internal/fish)
//     offers a bite through OfferBite, or the player strikes or retrieves.
//     The angler draws neither a waiting time nor a species.
//   - A strike is judged at the bite time the player had when it was applied:
//     PhaseTicks / tickRate. bite.strikeGraceS is added to the END of the
//     window only, to forgive network delay; striking early is never forgiven.
//   - A fighting Tick runs stepHz / tickRate fight steps with the reel flag
//     and the drag setting held.
//   - A fight ends at the latest after limits.maxFightS: the fight model has
//     states that never end by themselves, so the Angler reports HOOK_LOST
//     when the limit is reached. The fight maths know nothing of it.
//   - The reel flag is cleared when a cast ends; the drag setting is kept.
//   - After a cast ends, however it ends, the next one is refused
//     (CastTooSoon) until cast.cooldownS, rounded up to ticks, has passed:
//     with a result in tick R and a cooldown of n ticks, the first tick in
//     which a cast is accepted is R + n. The first cast of an angler is
//     never delayed.
//
// # What may be shown
//
// View and Event are safe to broadcast as they are. View never contains the
// species, the weight, the stamina or the strike window, and it describes the
// current tick only: the bite script is never handed out, so a client learns
// what the float does when it does it and not before.
//
// That is not the same as revealing nothing. What is shown is physics, and
// physics can be inverted: the tension and line-out of the first fight ticks
// let a client estimate the weight of a light fish closely (a reviewer
// recovered the weight of tilapia to within 5 g from the first fight View),
// and the shape of the float's motion identifies the species to anyone who
// has seen each signal once. This is accepted: a player learns the same from
// the rod. What must hold is narrower: nothing is sent before it has
// happened, and the stream cannot be predicted (see Rand).
//
// Since Phase 3 there is one more source, outside this package: the surface
// signs of the fish AI (internal/fish). A sign near a bait comes from a real
// fish on its way to it, and each species has its own kind of sign, so a
// trail of bubbles closing in on the float tells an attentive player that a
// carp is coming, well before the float moves. That is intended (design rule
// G7, "reading the water"); it is also something a bot can read, and it is
// recorded as bot debt, not as a leak to fix.
//
// A Result carries the
// species only when a fish was hooked and the weight only when it was landed.
// Nothing else in an Angler should reach a client.
//
// # Determinism
//
// The same Config, the same stream and the same sequence of calls give the
// same events and views, bit for bit. With NewSecureRand no two anglers ever
// share a stream and nothing a client observes lets it compute what comes
// next. Inputs are validated at the Angler boundary: non-finite cast
// input is rejected, power is clamped to [0, 1], drag steps are clamped per
// call, and the drag setting stays in [0, maxDragN].
package fishing
