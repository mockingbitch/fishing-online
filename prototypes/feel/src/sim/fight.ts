/**
 * Scalar fight model. Pure: no DOM, no Babylon, no clock, no global randomness.
 * This module is the part of the prototype meant to be ported to Go in Phase 2.
 *
 * One dimension matters for the outcome: distance along the line.
 *   d  = distance from rod tip to fish
 *   L  = line out of the reel
 *   stretch = d - L  ->  tension = stiffness(L) * max(0, stretch)
 */
import type { FightTuning, Gear, SpeciesDef, SpeciesId } from '../config';
import { clamp, pickWeighted, randRange, type Rng } from './rng';

export type BreakCause = 'overload' | 'worn' | 'spool';

export type FightPhase = 'FIGHTING' | 'LANDED' | 'LINE_BREAK' | 'HOOK_LOST';

export interface Behavior {
  name: string;
  mult: number;
  /** +1 swims away from the angler, -1 swims toward. */
  dir: 1 | -1;
  /** -1 left, 0 none, +1 right. */
  lateral: -1 | 0 | 1;
  timeLeft: number;
}

export interface FightState {
  phase: FightPhase;
  speciesId: SpeciesId;
  weightKg: number;
  /** Distance rod tip -> fish, metres. */
  d: number;
  /** Fish speed along the line, m/s. Positive is away from the angler. */
  v: number;
  /** Angle of the fish left/right of straight ahead, radians. */
  phi: number;
  /** Line out, metres. */
  lineOut: number;
  tension: number;
  /** 1 = fresh, 0 = spent. */
  stamina: number;
  dragN: number;
  behavior: Behavior;
  /** Spent fish stay spent until stamina climbs back above reviveStamina. */
  exhausted: boolean;
  /** False while a docile species has not bolted yet. */
  awake: boolean;
  boltCooldown: number;
  slackTimer: number;
  /** 1 = new line, 0 = fully worn. */
  lineHealth: number;
  /** Tension at which the line breaks right now, after wear. */
  breakN: number;
  /** Why the line broke, once it has. */
  breakCause: BreakCause | null;
  /** The player is reeling against a running fish, which is weakening the line. */
  wearing: boolean;
  slipping: boolean;
  /** Line leaving the reel through the drag, m/s. Drives the drag sound. */
  slipSpeed: number;
  /** Line gained by reeling, m/s. */
  reelSpeed: number;
  time: number;
}

export interface FightInput {
  reel: boolean;
  /** Change of the drag setting during this step, newtons. */
  dragDelta: number;
}

export interface FightConfig {
  gear: Gear;
  tuning: FightTuning;
}

const EXHAUSTED = 'EXHAUSTED';
const BOLT = 'BOLT';
const TELL = 'TELL';

export function stiffness(lineOut: number, gear: Gear): number {
  const lineK = gear.lineStiffnessNm / Math.max(lineOut, gear.minStiffnessLengthM);
  return 1 / (1 / lineK + 1 / gear.rodStiffnessNpm);
}

export function tensionOf(d: number, lineOut: number, gear: Gear): number {
  return stiffness(lineOut, gear) * Math.max(0, d - lineOut);
}

function pickBehavior(state: FightState, sp: SpeciesDef, rng: Rng): Behavior {
  const set = sp.docileUntilBolt && !state.awake ? sp.docileBehaviors : sp.behaviors;
  const def = pickWeighted(rng, set);
  let lateral: -1 | 0 | 1 = 0;
  if (def.lateral === 'random') lateral = rng() < 0.5 ? -1 : 1;
  else if (def.lateral === 'flip') lateral = state.behavior.lateral >= 0 ? -1 : 1;
  return {
    name: def.name,
    mult: randRange(rng, def.mult),
    dir: def.toward ? -1 : 1,
    lateral,
    timeLeft: randRange(rng, def.durS),
  };
}

/** Starts a bolt. Mutates the awake flag and the cooldown on the given state. */
function makeBolt(s: FightState, sp: SpeciesDef, tuning: FightTuning, rng: Rng): Behavior {
  const dur = randRange(rng, sp.bolt.durS);
  s.awake = true;
  s.boltCooldown = dur + tuning.boltCooldownS;
  return {
    name: BOLT,
    mult: randRange(rng, sp.bolt.mult),
    dir: 1,
    lateral: rng() < 0.5 ? -1 : 1,
    timeLeft: dur,
  };
}

export function createFight(
  sp: SpeciesDef,
  weightKg: number,
  distanceM: number,
  cfg: FightConfig,
  rng: Rng,
): FightState {
  const d = Math.max(distanceM, cfg.tuning.minDistanceM + 0.5);
  // Start with the line already tight, as it is right after a hook set.
  const k0 = stiffness(d, cfg.gear);
  const setN = Math.min(
    cfg.tuning.hookSetTensionN,
    sp.forcePerKgN * weightKg * cfg.tuning.hookSetMaxForceFraction,
  );
  const lineOut = Math.max(cfg.gear.minLineOutM, d - setN / k0);
  const state: FightState = {
    phase: 'FIGHTING',
    speciesId: sp.id,
    weightKg,
    d,
    v: 0,
    phi: 0,
    lineOut,
    tension: tensionOf(d, lineOut, cfg.gear),
    stamina: 1,
    dragN: cfg.gear.initialDragN,
    behavior: { name: 'INIT', mult: 0, dir: 1, lateral: 1, timeLeft: 0 },
    exhausted: false,
    awake: !sp.docileUntilBolt,
    boltCooldown: 0,
    slackTimer: 0,
    lineHealth: 1,
    breakN: cfg.gear.breakingStrengthN,
    breakCause: null,
    wearing: false,
    slipping: false,
    slipSpeed: 0,
    reelSpeed: 0,
    time: 0,
  };
  state.behavior = pickBehavior(state, sp, rng);
  return state;
}

/** Advances the fight by one fixed step and returns a new state. */
export function stepFight(
  prev: FightState,
  input: FightInput,
  dt: number,
  rng: Rng,
  sp: SpeciesDef,
  cfg: FightConfig,
): FightState {
  if (prev.phase !== 'FIGHTING') return prev;
  const { gear, tuning } = cfg;
  const s: FightState = { ...prev, behavior: { ...prev.behavior } };
  s.time += dt;

  // 1. Player input, clamped. Never trust the raw value.
  const dragDelta = Number.isFinite(input.dragDelta) ? input.dragDelta : 0;
  s.dragN = clamp(s.dragN + dragDelta, 0, gear.maxDragN);

  // 2. Behaviour selection.
  s.boltCooldown = Math.max(0, s.boltCooldown - dt);
  if (s.stamina <= tuning.landStaminaMax) s.exhausted = true;
  else if (s.stamina >= tuning.reviveStamina) s.exhausted = false;
  if (s.exhausted) {
    if (s.behavior.name !== EXHAUSTED) {
      s.behavior = { name: EXHAUSTED, mult: tuning.exhaustedMult, dir: 1, lateral: 0, timeLeft: 0 };
    }
  } else if (s.behavior.name === TELL) {
    s.behavior.timeLeft -= dt;
    if (s.behavior.timeLeft <= 0) s.behavior = makeBolt(s, sp, tuning, rng);
  } else if (s.d < sp.boltDistanceM && s.boltCooldown <= 0 && s.behavior.name !== BOLT) {
    if (sp.boltTellS > 0) {
      // Thrash on the surface first so the player gets a warning.
      s.behavior = { name: TELL, mult: tuning.tellMult, dir: 1, lateral: rng() < 0.5 ? -1 : 1, timeLeft: sp.boltTellS };
      s.boltCooldown = sp.boltTellS + 0.1;
    } else {
      s.behavior = makeBolt(s, sp, tuning, rng);
    }
  } else {
    s.behavior.timeLeft -= dt;
    if (s.behavior.timeLeft <= 0 || s.behavior.name === EXHAUSTED) {
      s.behavior = pickBehavior(s, sp, rng);
    }
  }

  // 3. Fish thrust.
  const maxForce = sp.forcePerKgN * s.weightKg;
  const staminaFactor = tuning.staminaFloor + (1 - tuning.staminaFloor) * s.stamina;
  const thrust = maxForce * s.behavior.mult * staminaFactor * s.behavior.dir;

  // 4. Fish motion along the line (semi-implicit Euler).
  const mass = s.weightKg * tuning.addedMassFactor + tuning.addedMassBase;
  const waterDrag = tuning.waterDragPerKg * s.weightKg + tuning.waterDragBase;
  const tensionBefore = tensionOf(s.d, s.lineOut, gear);
  const accel = (thrust - tensionBefore - waterDrag * s.v) / mass;
  s.v += accel * dt;
  s.d += s.v * dt;
  if (s.d < tuning.minDistanceM) {
    s.d = tuning.minDistanceM;
    if (s.v < 0) s.v = 0;
  }

  // 5. Reel.
  s.reelSpeed = 0;
  if (input.reel) {
    const t = tensionOf(s.d, s.lineOut, gear);
    const boost = t < tuning.slackTensionN ? gear.slackRetrieveBoost : 1;
    const speed = gear.retrieveSpeedMs * boost * clamp(1 - t / gear.reelStallN, 0, 1);
    const next = Math.max(gear.minLineOutM, s.lineOut - speed * dt);
    s.reelSpeed = (s.lineOut - next) / dt;
    s.lineOut = next;
  }

  // 6. Drag: slips once tension beats the setting (with stiction on start-up).
  let tension = tensionOf(s.d, s.lineOut, gear);
  const threshold = s.slipping ? s.dragN : s.dragN * gear.dragStiction;
  s.slipSpeed = 0;
  if (tension > threshold && s.lineOut < gear.spoolCapacityM) {
    const want = Math.min((tension - s.dragN) * gear.dragSlipGain, gear.maxSlipSpeedMs);
    const next = Math.min(s.lineOut + want * dt, gear.spoolCapacityM);
    s.slipSpeed = (next - s.lineOut) / dt;
    s.lineOut = next;
    tension = tensionOf(s.d, s.lineOut, gear);
  }
  s.slipping = s.slipSpeed > 0;
  s.tension = tension;

  // 7. Line wear and break. Reeling while the fish is running weakens the line.
  // Hauling a heavy fish that is not running may slip the drag, but does not wear.
  s.wearing = input.reel && s.slipping && s.v > gear.wearMinFishSpeedMs;
  if (s.wearing) s.lineHealth = Math.max(0, s.lineHealth - gear.reelWearPerS * dt);
  s.breakN = gear.breakingStrengthN * (gear.wornStrength + (1 - gear.wornStrength) * s.lineHealth);
  if (tension > s.breakN) {
    s.phase = 'LINE_BREAK';
    s.breakCause =
      s.lineOut >= gear.spoolCapacityM - 1e-6
        ? 'spool'
        : tension <= gear.breakingStrengthN
          ? 'worn'
          : 'overload';
    s.wearing = false;
    s.slipSpeed = 0;
    s.reelSpeed = 0;
    return s;
  }

  // 8. Stamina: effort and tension tire the fish, slack lets it recover.
  const drain =
    (Math.abs(s.behavior.mult) * (tuning.effortDrain + tuning.tensionDrain * (tension / maxForce))) /
    sp.enduranceS;
  s.stamina -= drain * dt;
  if (tension < tuning.slackTensionN) s.stamina += tuning.recoverPerS * dt;
  s.stamina = clamp(s.stamina, 0, 1);

  // 9. Slack line lets the hook fall out.
  if (tension < tuning.slackTensionN) {
    if (s.time > tuning.hookGraceS) s.slackTimer += dt;
  } else {
    s.slackTimer = Math.max(0, s.slackTimer - tuning.slackDecay * dt);
  }
  if (s.slackTimer > sp.hookHoldS) {
    s.phase = 'HOOK_LOST';
    s.wearing = false;
    s.slipSpeed = 0;
    s.reelSpeed = 0;
    return s;
  }

  // 10. Landing: close to the bank and spent.
  if (s.d <= tuning.landDistanceM && s.exhausted) {
    s.phase = 'LANDED';
    s.wearing = false;
    s.slipSpeed = 0;
    s.reelSpeed = 0;
    return s;
  }

  // 11. Sideways movement. Does not affect the outcome; the server would still own it.
  if (s.behavior.lateral !== 0) {
    const effort = Math.min(1, Math.abs(s.behavior.mult));
    s.phi += (s.behavior.lateral * tuning.lateralSpeedMs * effort * dt) / Math.max(s.d, 3);
    if (Math.abs(s.phi) > tuning.maxPhiRad) {
      s.phi = clamp(s.phi, -tuning.maxPhiRad, tuning.maxPhiRad);
      s.behavior.lateral = s.behavior.lateral === 1 ? -1 : 1;
    }
  }

  return s;
}
