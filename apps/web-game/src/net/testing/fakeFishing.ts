import { CastRejected_Reason, FishingMethod, FishingPhase, FishingResult_BreakCause, FishingResult_Outcome, SurfaceSign_Kind } from '@ufj/game-protocol';

/**
 * Scripted fishing for the fake server. It follows the message semantics written in
 * game.proto (who may cast, what a strike means in each phase, what the fields of
 * FishingState mean) and nothing else: there is no fish, no force and no line model in
 * here. A fight is a list of stages with hand-written numbers that the fake plays
 * back, so tests and the smoke check can put every HUD state on screen on demand.
 * Whether a real fight can produce those numbers is the Go server's business.
 */

export interface FakeFloatKey {
  t: number;
  dy: number;
  dx: number;
  tilt: number;
}

export interface FakeBite {
  /** Ticks between sending the BiteSignal and its start_tick. May be negative: a start in the past. */
  leadTicks: number;
  /**
   * What the float does, as times after start_tick. This stays inside the fake: each
   * tick it works out the pose for that tick and puts only that into FishingState,
   * as the real server does. The client is never handed a future pose.
   */
  keys: FakeFloatKey[];
  /** A strike hooks the fish between these times after start_tick, seconds. Earlier is MISS_EARLY, later MISS_LATE. */
  windowStartS: number;
  windowEndS: number;
  /** With no strike the bait is gone this long after start_tick. */
  endS: number;
}

/** One stretch of a scripted fight. Numeric values are reached linearly at the end of the stage. */
export interface FakeFightStage {
  name: string;
  ticks: number;
  tensionN: number;
  breakN: number;
  /** Distance of the fish from the angler, and its bearing relative to the cast direction (radians). */
  distanceM: number;
  bearing: number;
  lineOutM: number;
  slipSpeedMs: number;
  /** Reported as reel_speed_ms while the player's reeling flag is set. */
  reelSpeedMs: number;
  /** Reported as `wearing` while the player's reeling flag is set. */
  wearIfReeling?: boolean;
  exhausted?: boolean;
  thrashing?: boolean;
}

export interface FakeFightEnd {
  outcome: FishingResult_Outcome;
  breakCause?: FishingResult_BreakCause;
  speciesId: string;
  weightG: number;
}

/**
 * The scripted fish coming to the bait (design rules B3 and G4, played back, not simulated):
 * it starts `fromM` from the float, swims straight at it, leaves a sign of its kind every
 * `signEveryTicks` on the way, and the bite begins when it is `arriveM` away.
 */
export interface FakeApproach {
  kind: SurfaceSign_Kind;
  intensity: number;
  fromM: number;
  speedMs: number;
  signEveryTicks: number;
  /** Direction it comes from, relative to the cast direction, radians. */
  bearing: number;
  arriveM: number;
}

/** A surface sign the fake wants sent; the server decides who is close enough to get it. */
export interface FakeSign {
  x: number;
  z: number;
  kind: SurfaceSign_Kind;
  intensity: number;
}

export interface FakeFishingScript {
  castFlightTicks: number;
  /** Ticks on the water before the fish starts towards the bait (or, with no approach, before the bite). */
  waitTicks: number;
  /** Null: the bite starts right after `waitTicks`, with no fish seen coming. */
  approach: FakeApproach | null;
  /** When a bite ends, a startled fish leaves a strong swirl this far from the float (design rule G5). 0: none. */
  spookSwirlAtM: number;
  /** Null: no fish ever comes; the player has to retrieve. */
  bite: FakeBite | null;
  stages: FakeFightStage[];
  end: FakeFightEnd;
}

export interface FakeFishingOptions {
  castDistanceM: readonly [number, number];
  /** True where a float may land. */
  isWater: (x: number, z: number) => boolean;
  initialDragN: number;
  dragStepN: number;
  maxDragN: number;
  spoolCapacityM: number;
  /** Most drag clicks honoured per ReelInput. */
  maxDragStepsPerMessage?: number;
}

/** What a tick of one angler produced, for the server to send. */
export interface FakeFishingOutput {
  bite?: { startTick: bigint };
  signs?: FakeSign[];
  result?: { outcome: FishingResult_Outcome; speciesId: string; weightG: number; breakCause: FishingResult_BreakCause; fightTicks: number };
}

export interface FakeAngler {
  phase: FishingPhase;
  phaseTicks: number;
  originX: number;
  originZ: number;
  yaw: number;
  floatX: number;
  floatZ: number;
  reeling: boolean;
  biteStartTick: bigint;
  /** Seconds into the bite at the last tick, for the float pose of that tick. */
  biteSeconds: number;
  /** Ticks the scripted fish has been on its way to the bait. */
  approachTicks: number;
  stage: number;
  stageTicks: number;
  fightTicks: number;
  /** A strike or retrieve received since the last tick. */
  strike: boolean;
  retrieve: boolean;
  /** FLOAT or BOTTOM (UNSPECIFIED is read as FLOAT, as the server does). */
  method: FishingMethod;
}

/** A fight that walks through every state the HUD has a reaction for, then lands the fish. */
export function demoScript(): FakeFishingScript {
  const stage = (name: string, ticks: number, values: Partial<FakeFightStage>): FakeFightStage => ({
    name,
    ticks,
    tensionN: 12,
    breakN: 42,
    distanceM: 14,
    bearing: 0,
    lineOutM: 14,
    slipSpeedMs: 0,
    reelSpeedMs: 1.5,
    ...values,
  });
  return {
    castFlightTicks: 27,
    waitTicks: 90,
    // A carp: a trail of bubble patches closing in on the float for a few seconds, then the bite.
    approach: { kind: SurfaceSign_Kind.BUBBLES, intensity: 0.6, fromM: 5, speedMs: 1.1, signEveryTicks: 30, bearing: 0.5, arriveM: 0.6 },
    spookSwirlAtM: 2,
    bite: {
      leadTicks: 3,
      keys: [
        { t: 0, dy: 0, dx: 0, tilt: 0 },
        { t: 0.3, dy: 0, dx: 0, tilt: 0 },
        { t: 0.4, dy: -0.04, dx: 0, tilt: 0 },
        { t: 0.5, dy: 0, dx: 0, tilt: 0 },
        { t: 1.0, dy: 0, dx: 0, tilt: 0 },
        { t: 1.1, dy: -0.05, dx: 0.02, tilt: 0.1 },
        { t: 1.2, dy: 0, dx: 0.04, tilt: 0 },
        { t: 1.8, dy: 0.05, dx: 0.1, tilt: 0.7 },
        { t: 2.2, dy: -0.14, dx: 0.3, tilt: 0.2 },
        { t: 4.2, dy: -0.14, dx: 0.6, tilt: 0.2 },
        { t: 4.5, dy: 0.02, dx: 0.6, tilt: 0 },
        { t: 4.8, dy: 0, dx: 0.6, tilt: 0 },
      ],
      windowStartS: 1.8,
      windowEndS: 4.2,
      endS: 4.8,
    },
    stages: [
      stage('steady', 45, { tensionN: 14, distanceM: 15, lineOutM: 15 }),
      stage('run', 60, { tensionN: 22, distanceM: 21, bearing: 0.35, lineOutM: 21, slipSpeedMs: 2.2, reelSpeedMs: 0, wearIfReeling: true }),
      stage('thrash', 30, { tensionN: 26, breakN: 36, distanceM: 21.5, bearing: 0.4, lineOutM: 21.5, thrashing: true }),
      stage('near-break', 60, { tensionN: 33, breakN: 34, distanceM: 26, bearing: 0.1, lineOutM: 26, slipSpeedMs: 4, reelSpeedMs: 0, wearIfReeling: true }),
      stage('slack', 45, { tensionN: 0.6, breakN: 34, distanceM: 22, bearing: -0.2, lineOutM: 26 }),
      stage('heavy', 60, { tensionN: 17, breakN: 34, distanceM: 21, bearing: -0.4, lineOutM: 21.5, slipSpeedMs: 0.6, reelSpeedMs: 0.9 }),
      stage('spool', 60, { tensionN: 20, breakN: 34, distanceM: 40, bearing: -0.1, lineOutM: 45, slipSpeedMs: 6, reelSpeedMs: 0 }),
      stage('exhausted', 60, { tensionN: 9, breakN: 34, distanceM: 12, bearing: 0, lineOutM: 12.5, exhausted: true }),
      stage('landing', 60, { tensionN: 7, breakN: 34, distanceM: 6, bearing: 0, lineOutM: 6.2, exhausted: true }),
    ],
    end: { outcome: FishingResult_Outcome.LANDED, speciesId: 'common_carp', weightG: 2350 },
  };
}

export class FakeFishing {
  script: FakeFishingScript = demoScript();
  /** Test hook: the next CastRequest is answered with this rejection, whatever the player does. */
  rejectNextCast: CastRejected_Reason | null = null;
  /**
   * Test hook: the script stops advancing when it reaches this point and stays there
   * until the hook is cleared. A phase ('waiting', 'biting') or the name of a fight stage.
   * A held fight stage sits at its end values.
   */
  holdAt: string | null = null;
  /**
   * While holdAt is 'biting': the bite is held this many seconds after its start instead of in the
   * middle of the strike window (a plunge held under water, or just after it came back up). Null: the middle.
   */
  biteHoldS: number | null = null;
  /** Seconds after a cast ended during which a new cast is refused as TOO_SOON. 0: the server build without that rule. */
  castCooldownS = 0;
  /** Test hook: casts get no answer at all, as from a server built before fishing existed. */
  ignoreCasts = false;
  /** Test hook: ends the current fight of every angler at the next tick with this result. */
  forceEnd: FakeFightEnd | null = null;

  private readonly maxSteps: number;

  constructor(private readonly options: FakeFishingOptions) {
    this.maxSteps = options.maxDragStepsPerMessage ?? 5;
  }

  /** Why a cast is refused, or the new angler state. */
  cast(player: { x: number; z: number; standing: boolean; fishing: boolean; secondsSinceCastEnded: number }, yaw: number, power: number, method: FishingMethod = FishingMethod.UNSPECIFIED): FakeAngler | CastRejected_Reason {
    if (this.rejectNextCast !== null) {
      const reason = this.rejectNextCast;
      this.rejectNextCast = null;
      return reason;
    }
    // The server's order of checks.
    if (player.fishing) return CastRejected_Reason.ALREADY_FISHING;
    if (player.secondsSinceCastEnded < this.castCooldownS) return CastRejected_Reason.TOO_SOON;
    if (!player.standing) return CastRejected_Reason.MOVING;
    if (!Number.isFinite(yaw) || !Number.isFinite(power)) return CastRejected_Reason.INVALID_INPUT;
    // Not checked against the zone here: the fake offers both methods (the real server checks zones.json).
    if (method !== FishingMethod.UNSPECIFIED && method !== FishingMethod.FLOAT && method !== FishingMethod.BOTTOM) return CastRejected_Reason.INVALID_INPUT;
    const [near, far] = this.options.castDistanceM;
    const p = Math.min(1, Math.max(0, power));
    const distance = near + (far - near) * p;
    const floatX = player.x + Math.sin(yaw) * distance;
    const floatZ = player.z + Math.cos(yaw) * distance;
    if (!Number.isFinite(floatX) || !Number.isFinite(floatZ) || !this.options.isWater(floatX, floatZ)) return CastRejected_Reason.TARGET_NOT_WATER;
    return {
      phase: FishingPhase.CASTING,
      // The first snapshot of CASTING shows 1.
      phaseTicks: 1,
      originX: player.x,
      originZ: player.z,
      yaw,
      floatX,
      floatZ,
      reeling: false,
      biteStartTick: 0n,
      biteSeconds: 0,
      approachTicks: 0,
      stage: 0,
      stageTicks: 0,
      fightTicks: 0,
      strike: false,
      retrieve: false,
      method: method === FishingMethod.BOTTOM ? FishingMethod.BOTTOM : FishingMethod.FLOAT,
    };
  }

  /** Applies the ReelInputs of one tick, already merged. @returns the new drag setting */
  reel(angler: FakeAngler, dragN: number, reeling: boolean, dragSteps: number): number {
    angler.reeling = reeling;
    const steps = Math.min(this.maxSteps, Math.max(-this.maxSteps, dragSteps));
    return Math.min(this.options.maxDragN, Math.max(0, dragN + steps * this.options.dragStepN));
  }

  /**
   * One tick of one angler.
   * @returns what to send, and `done` when the angler stops fishing (their entry disappears from this tick's snapshot)
   */
  step(angler: FakeAngler, serverTick: bigint, tickRateHz: number): FakeFishingOutput & { done: boolean } {
    const script = this.script;
    const out: FakeFishingOutput & { done: boolean } = { done: false };
    const spook = () => {
      if (!(script.spookSwirlAtM > 0)) return;
      // A fish that was near the bait bolts: one strong swirl beside the float.
      const side = angler.yaw + Math.PI / 2;
      out.signs = [{ x: angler.floatX + Math.sin(side) * script.spookSwirlAtM, z: angler.floatZ + Math.cos(side) * script.spookSwirlAtM, kind: SurfaceSign_Kind.SWIRL, intensity: 1 }];
    };
    const finish = (outcome: FishingResult_Outcome, hooked: boolean, end: FakeFightEnd = script.end) => {
      // Every way a bite can end startles what was around it; ending a cast with no bite does not.
      if (angler.phase === FishingPhase.BITING) spook();
      out.done = true;
      out.result = {
        outcome,
        speciesId: hooked ? end.speciesId : '',
        weightG: outcome === FishingResult_Outcome.LANDED ? end.weightG : 0,
        breakCause: outcome === FishingResult_Outcome.LINE_BREAK ? (end.breakCause ?? FishingResult_BreakCause.OVERLOAD) : FishingResult_BreakCause.UNSPECIFIED,
        fightTicks: hooked ? angler.fightTicks : 0,
      };
    };
    const enter = (phase: FishingPhase) => {
      angler.phase = phase;
      angler.phaseTicks = 0;
    };
    const strike = angler.strike;
    const retrieve = angler.retrieve;
    angler.strike = angler.retrieve = false;

    switch (angler.phase) {
      case FishingPhase.CASTING:
        // A strike or a retrieve with the float still in the air ends the cast.
        if (strike || retrieve) return finish(FishingResult_Outcome.RETRIEVED, false), out;
        angler.phaseTicks++;
        // As seen on the real server: the first CASTING snapshot shows 1, the last castFlightTicks - 1,
        // and the snapshot castFlightTicks - 1 ticks after the first one is WAITING with 0.
        if (angler.phaseTicks >= script.castFlightTicks) enter(FishingPhase.WAITING);
        return out;
      case FishingPhase.WAITING: {
        // Striking with nothing on the line simply ends the cast.
        if (strike || retrieve) return finish(FishingResult_Outcome.RETRIEVED, false), out;
        angler.phaseTicks++;
        if (this.holdAt === 'waiting' || !script.bite) return out;
        if (angler.phaseTicks < script.waitTicks) return out;
        const approach = script.approach;
        if (approach) {
          const left = approach.fromM - (approach.speedMs * angler.approachTicks) / tickRateHz;
          if (left > approach.arriveM) {
            // On its way: a sign where the fish is now, every so often. Never on the tick it arrives.
            if (angler.approachTicks % approach.signEveryTicks === 0) {
              const from = angler.yaw + approach.bearing;
              out.signs = [{ x: angler.floatX + Math.sin(from) * left, z: angler.floatZ + Math.cos(from) * left, kind: approach.kind, intensity: approach.intensity }];
            }
            angler.approachTicks++;
            return out;
          }
        }
        enter(FishingPhase.BITING);
        angler.biteStartTick = BigInt(Math.max(0, Number(serverTick) + script.bite.leadTicks));
        out.bite = { startTick: angler.biteStartTick };
        return out;
      }
      case FishingPhase.BITING: {
        const bite = script.bite;
        if (!bite) return finish(FishingResult_Outcome.RETRIEVED, false), out;
        const seconds = (Number(serverTick) - Number(angler.biteStartTick)) / tickRateHz;
        angler.biteSeconds = seconds;
        if (retrieve) return finish(FishingResult_Outcome.RETRIEVED, false), out;
        if (strike) {
          if (seconds < bite.windowStartS) return finish(FishingResult_Outcome.MISS_EARLY, false), out;
          if (seconds > bite.windowEndS) return finish(FishingResult_Outcome.MISS_LATE, false), out;
          spook();
          enter(FishingPhase.FIGHTING);
          angler.stage = 0;
          angler.stageTicks = 0;
          angler.fightTicks = 0;
          angler.reeling = false;
          return out;
        }
        angler.phaseTicks++;
        if (this.holdAt === 'biting') {
          // Hold just inside the strike window (or at biteHoldS), so the float stays where the bite put it.
          const holdS = this.biteHoldS ?? (bite.windowStartS + bite.windowEndS) / 2;
          const holdTick = Number(angler.biteStartTick) + Math.round(holdS * tickRateHz);
          if (Number(serverTick) >= holdTick) angler.biteStartTick += 1n;
          return out;
        }
        angler.biteSeconds = (Number(serverTick) - Number(angler.biteStartTick)) / tickRateHz;
        if (seconds > bite.endS) return finish(FishingResult_Outcome.BAIT_STOLEN, false), out;
        return out;
      }
      case FishingPhase.FIGHTING: {
        // A retrieve is ignored while a fish is hooked; so is a strike.
        angler.phaseTicks++;
        angler.fightTicks++;
        if (this.forceEnd) return finish(this.forceEnd.outcome, true, this.forceEnd), out;
        const stage = script.stages[angler.stage];
        if (!stage) return finish(script.end.outcome, true), out;
        if (angler.stageTicks < stage.ticks) angler.stageTicks++;
        if (angler.stageTicks >= stage.ticks && this.holdAt !== stage.name) {
          angler.stage++;
          angler.stageTicks = 0;
          if (angler.stage >= script.stages.length) return finish(script.end.outcome, true), out;
        }
        return out;
      }
      default:
        return out;
    }
  }

  /** The FishingState fields of an angler, as game.proto defines them. */
  state(angler: FakeAngler, playerId: number, dragN: number) {
    const base = {
      playerId,
      phase: angler.phase,
      phaseTicks: angler.phaseTicks,
      floatX: angler.floatX,
      floatZ: angler.floatZ,
      dragN,
      reeling: angler.reeling,
      method: angler.method,
    };
    if (angler.phase === FishingPhase.BITING && this.script.bite) {
      // Only the pose of this tick leaves the server.
      const pose = poseAt(this.script.bite.keys, angler.biteSeconds);
      // Bottom fishing: the scripted dip moves the rod tip instead (a stand-in for the server's
      // bottomBite signal, enough to draw it), within game-data's 0.3 m.
      if (angler.method === FishingMethod.BOTTOM) return { ...base, tipDy: Math.max(-0.3, Math.min(0.3, pose.dy)) };
      return { ...base, floatDy: pose.dy, floatDx: pose.dx, floatTilt: pose.tilt };
    }
    if (angler.phase !== FishingPhase.FIGHTING) return base;
    const stages = this.script.stages;
    const stage = stages[Math.min(angler.stage, stages.length - 1)];
    if (!stage) return base;
    const castDistance = Math.hypot(angler.floatX - angler.originX, angler.floatZ - angler.originZ);
    const from: FakeFightStage =
      stages[angler.stage - 1] ?? { ...stage, tensionN: 8, distanceM: castDistance, bearing: 0, lineOutM: castDistance, slipSpeedMs: 0 };
    const u = stage.ticks > 0 ? Math.min(1, angler.stageTicks / stage.ticks) : 1;
    const mix = (a: number, b: number) => a + (b - a) * u;
    const distance = mix(from.distanceM, stage.distanceM);
    const bearing = angler.yaw + mix(from.bearing, stage.bearing);
    return {
      ...base,
      fishX: angler.originX + Math.sin(bearing) * distance,
      fishZ: angler.originZ + Math.cos(bearing) * distance,
      tensionN: mix(from.tensionN, stage.tensionN),
      breakN: mix(from.breakN, stage.breakN),
      lineOutM: mix(from.lineOutM, stage.lineOutM),
      spoolCapacityM: this.options.spoolCapacityM,
      slipSpeedMs: mix(from.slipSpeedMs, stage.slipSpeedMs),
      reelSpeedMs: angler.reeling ? stage.reelSpeedMs : 0,
      wearing: angler.reeling && stage.wearIfReeling === true,
      exhausted: stage.exhausted === true,
      thrashing: stage.thrashing === true,
    };
  }
}

/** The scripted float pose at one moment: linear between keys, at rest before the first, held after the last. */
function poseAt(keys: readonly FakeFloatKey[], seconds: number): { dy: number; dx: number; tilt: number } {
  let before: FakeFloatKey | null = null;
  for (const key of keys) {
    if (key.t > seconds) {
      if (!before) return { dy: 0, dx: 0, tilt: 0 };
      const u = (seconds - before.t) / (key.t - before.t);
      return { dy: before.dy + (key.dy - before.dy) * u, dx: before.dx + (key.dx - before.dx) * u, tilt: before.tilt + (key.tilt - before.tilt) * u };
    }
    before = key;
  }
  return before ? { dy: before.dy, dx: before.dx, tilt: before.tilt } : { dy: 0, dx: 0, tilt: 0 };
}
