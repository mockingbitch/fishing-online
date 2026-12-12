// Package fish is the fish AI of a session: where fish are, how one of them
// finds a bait and decides to take it, and what shows on the water surface
// meanwhile. It implements docs/content/fish-ai/phase-3-fish-ai.md (v3),
// rules P1-P6, B1-B8, S1-S5 and G1-G7; the rule numbers in the comments are
// that document's. Phase 6 adds the time of day
// (docs/content/world/day-night-weather.md v2.1 section 3.2, and
// docs/design/phase-6-day-night-weather.md section 2): the densities follow
// the density set of the period of the day, blended over blendS seconds at
// the start of each period, and rule P7 makes the fish around the baits
// follow a change. The pond does not read a clock: the room passes the phase
// of the day to NewPond and to every Step. Rule P8, the shared water
// (docs/content/fish-ai/crowding.md), keeps a crowd from emptying the water
// it shares.
//
// The package is pure: no I/O, no clock, no goroutine, no protocol. All
// randomness comes from one Rand handed to the Pond, and every number comes
// from game data. The same Config, stream and sequence of calls give the
// same bites and signs, bit for bit.
//
// # Model
//
// Away from any bait there are no fish, only densities per habitat. When a
// float lands, individuals are sampled in a disc around it (P1) and from
// then on flow in over its edge (P3), roam (P4) and are dropped when they
// leave every disc (P5). When the densities change with the time of day, P7
// removes roaming fish where they fell and adds some where they rose. In
// water under the discs of two or more settled baits, P8 brings the number
// of fish of each species back to its density integral with the time
// constant fishAi.crowdBalanceTauS: it creates fish where there are too few
// and silently removes roaming ones where there are too many; with one
// settled disc, or none overlapping, it does nothing and draws no random
// number. A roaming fish near a settled bait may notice it,
// swim to it, look at it and take it or turn away (B1-B6). The fish are
// shared by everyone in the session.
//
// # Driving a Pond from a room
//
// One Pond per session, called from the session goroutine only:
//
//	AddBait(owner, x, z)   the tick a float lands (Casting -> Waiting)
//	Step(viewers, phaseS)  once per AI step: every tickRate/stepHz ticks
//	EndBite(owner)         a bite ended: hooked, missed, stolen, or the
//	                       player retrieved during it (S2, then B7)
//	RemoveBait(owner)      the cast ended without a bite, or the player
//	                       left (B7 only; S3, S5)
//	RejectBite(owner)      the angler could not take an offered bite
//
// Step returns the bites to offer (fishing.Angler.OfferBite) and the surface
// signs of the step; AddBait and EndBite return the signs of the fish they
// scared. The room sends each sign only to players closer than
// fishAi.signs.viewM to it (G1).
//
// # What must never leave the server
//
// A Sign carries the id and species of the fish behind it so that tests can
// check it against the population. Only its position, kind and intensity
// may be sent. Nothing else in a Pond is for clients: not the habitat of a
// point, not the number of fish, not their states (D1).
//
// # Rulings and choices where the design is silent
//
// Rulings given with the task:
//
//   - S2 does not remove a fish that is approaching, inspecting or feeding
//     on another player's bait. It removes roaming fish and fish locked to
//     the bait whose bite ended, within the species' strikeRadiusM.
//
// Choices made here, each the simplest deterministic reading:
//
//   - Time is counted in AI steps. A bait's age grows by dt at the start of
//     every Step after it landed, so it is settled in the first Step in
//     which that age is >= landingSettleS. A float that lands between two
//     steps is treated as having landed at the earlier one's end.
//   - Order inside a Step: the densities of the new phase, and P7 if they
//     differ from the last step's (removals first, then additions for each
//     bait in landing order and each species in zone order); baits age; inflow (P3) for each bait in landing
//     order and each species in zone order; P8 for each species in zone
//     order (births for each bait of a cluster in landing order, or
//     removals in creation order); then every fish in creation
//     order (fish that flowed in this step included) does its state's work;
//     then P5; then the ambient signs (G2). A roaming fish first rolls for
//     its own sign (G3), then for noticing (B1), and only moves (P4) if it
//     did not lock.
//   - "In the disc" means strictly closer than activeRadiusM; "within a
//     radius" (notice, splash, strike, view) is also strict, so a radius of
//     0 affects nothing.
//   - P4 at a point of zero density (cannot arise from P1 or P3, which only
//     create fish where the density is positive): the move is accepted.
//   - A fish that stops being locked because its bait left the water (B7)
//     becomes ROAMING heading the way it was going, toward where the bait
//     was; no random number is drawn for it.
//   - A hooked fish is removed from the pond when the bite ends, not when
//     the fight ends: nothing in the pond can observe it in between (S4).
//   - G4 "once": the sign is given on the first step, while APPROACHING
//     (the step of arrival included), in which the fish is within the drawn
//     distance. A fish that stops at inspectDistM without having come that
//     close gives none.
//   - G4 "trail": the wait runs only in steps that end with the fish still
//     APPROACHING.
//   - B5 when the bait already has a feeding fish: the take roll is still
//     drawn, then the fish turns away as in B6.
//   - One bait per owner: AddBait for an owner who has one removes the old
//     one first, as RemoveBait would.
//   - P2 counts the fish whose position is in the bait's disc. Besides it,
//     the pond never holds more than maxFishPerBait fish per bait in the
//     water in total; both refusals are counted (Counters).
//   - Work per Step is bounded: the ambient candidates of G2 are capped at
//     64 per species and the signs of one Step at 64 in total; what is cut
//     is counted. These two numbers (and the 96 signs a session sends per
//     tick, session.MaxSignsPerTick) are constants in Go on purpose: they
//     limit the work of the server and are far above anything valid data
//     produces, so they are not balance values and are not in game data. A
//     session reports the counters in its "tick stats" debug line.
//   - P8 counts a bait from the step it is settled (the same age as B1)
//     until it leaves the water. Its shared water is measured on a grid of
//     sharedCellM (1 m) cells, a technical constant; the measurement is
//     cached and redone, cluster by cluster, only when the set of counted
//     baits changes. A fish counts as in the shared water by its exact
//     position. P8's work is counted (Counters.Shared*).
//   - Floats on the very same spot (distances equal within 1e-9 m): the
//     edge their discs share takes inflow (P3) once, for the float that
//     landed first, and a fish that notices (B1) goes for the bait number
//     (fish id mod the number of tied baits) in landing order. No random
//     number is drawn for either.
package fish
