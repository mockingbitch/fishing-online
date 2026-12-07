/**
 * Every balance number of the prototype lives in this file.
 *
 * Status of all values: ASSUMED. None of them has been through a playtest yet.
 * Change numbers here; do not put balance numbers in the logic.
 */

export const SIM_DT = 1 / 60;

export type SpeciesId = 'tilapia' | 'common_carp' | 'grass_carp';

export interface BehaviorDef {
  name: string;
  weight: number;
  /** Fraction of the fish's maximum thrust. */
  mult: readonly [number, number];
  durS: readonly [number, number];
  /** Swim toward the angler, which creates slack line. */
  toward?: boolean;
  lateral: 'none' | 'random' | 'flip';
}

export type BiteDef =
  | {
      kind: 'nibble';
      nibbles: readonly [number, number];
      gapS: readonly [number, number];
      nibbleDepthM: readonly [number, number];
      nibbleWidthS: number;
      takeDepthM: number;
      takeHoldS: number;
      takeRampS: number;
    }
  | {
      kind: 'lift';
      touches: readonly [number, number];
      touchGapS: readonly [number, number];
      touchDepthM: number;
      liftHeightM: number;
      liftS: number;
      holdS: number;
      runS: number;
      runDistM: number;
      windowDelayS: number;
    }
  | {
      kind: 'drift';
      twitchM: number;
      pauseS: readonly [number, number];
      driftS: number;
      driftDistM: number;
      sinkStartS: number;
      sinkDepthM: number;
      windowDelayS: number;
    };

export interface SpeciesDef {
  id: SpeciesId;
  nameVi: string;
  spawnWeight: number;
  weightKg: readonly [number, number];
  /** Maximum thrust per kg of body weight. */
  forcePerKgN: number;
  /** Rough number of seconds of hard fighting before exhaustion. */
  enduranceS: number;
  /** Seconds of slack line before the hook falls out. */
  hookHoldS: number;
  /** Distance at which a fish that still has stamina bolts away from the bank. */
  boltDistanceM: number;
  bolt: { mult: readonly [number, number]; durS: readonly [number, number] };
  /** Seconds of thrashing on the surface that warn the player before a bolt. */
  boltTellS: number;
  /** Fish stays passive until its first bolt (grass carp signature). */
  docileUntilBolt: boolean;
  docileBehaviors: readonly BehaviorDef[];
  behaviors: readonly BehaviorDef[];
  bite: BiteDef;
}

export const gear = {
  /** Tension at which the rod is fully bent (display only). */
  rodPowerN: 42,
  maxDragN: 45,
  initialDragN: 16,
  dragStepN: 2,
  breakingStrengthN: 42,
  /** Line stiffness is lineStiffnessNm / length: short line is stiffer. */
  lineStiffnessNm: 600,
  minStiffnessLengthM: 3,
  /** Rod flex acts as a spring in series with the line. */
  rodStiffnessNpm: 120,
  retrieveSpeedMs: 1.5,
  /** Tension at which the reel can no longer gain line. */
  reelStallN: 45,
  spoolCapacityM: 50,
  /** Drag must be exceeded by this factor before it starts to slip. */
  dragStiction: 1.2,
  /** Slip speed in m/s per newton above the drag setting. */
  dragSlipGain: 0.22,
  maxSlipSpeedMs: 12,
  /** Reeling while the drag slips twists and weakens the line, per second. */
  reelWearPerS: 0.1,
  /** Wear only counts while the fish is actually running away faster than this. */
  wearMinFishSpeedMs: 0.3,
  /** A slack line comes in faster because the reel has no load. */
  slackRetrieveBoost: 1.8,
  minLineOutM: 0.5,
  /** Fraction of the breaking strength left on a fully worn line. */
  wornStrength: 0.5,
} as const;

export const fightTuning = {
  slackTensionN: 2,
  landDistanceM: 2.2,
  minDistanceM: 1,
  /** Fish can be landed once stamina is at or below this. */
  landStaminaMax: 0.12,
  /** A spent fish fights again only after recovering to this stamina. */
  reviveStamina: 0.3,
  /** Thrust left when stamina is zero, as a fraction. */
  staminaFloor: 0.15,
  exhaustedMult: 0.08,
  /** A fish only tires when it fights: drain = effort * (base + pressure * tension / maxForce). */
  effortDrain: 0.3,
  tensionDrain: 1.4,
  recoverPerS: 0.03,
  /** Linear water resistance: N per (m/s), per kg, plus a base. */
  waterDragPerKg: 4,
  waterDragBase: 1,
  addedMassFactor: 1.3,
  addedMassBase: 0.2,
  boltCooldownS: 3,
  lateralSpeedMs: 1.6,
  maxPhiRad: 0.85,
  /** Line tension right after the hook is set. */
  hookSetTensionN: 8,
  /** The hook set never pulls harder than this fraction of the fish's own strength. */
  hookSetMaxForceFraction: 0.35,
  /** Slack right after the hook set does not count against the player. */
  hookGraceS: 1.5,
  /** How fast the slack timer runs back down once the line is tight, relative to real time. */
  slackDecay: 2,
  /** Thrust while thrashing on the surface before a bolt. */
  tellMult: 0.3,
} as const;

export const session = {
  /** PLAN.md targets 20-60 s. Shortened here so a playtest fits in a few minutes. */
  waitS: [10, 25] as const,
  castDistanceM: [10, 25] as const,
  castChargeS: 1.1,
  castFlightS: 0.9,
  resultMinS: 0.8,
  /** Quiet time before a bite script starts moving the float. */
  biteLeadInS: 0.3,
  /** A float dip deeper than this makes a sound and a ripple. */
  plipDepthM: 0.015,
};

export const species: Record<SpeciesId, SpeciesDef> = {
  tilapia: {
    id: 'tilapia',
    nameVi: 'Cá rô phi',
    spawnWeight: 4,
    weightKg: [0.3, 0.9],
    forcePerKgN: 16,
    enduranceS: 8,
    hookHoldS: 1.8,
    boltDistanceM: 3.2,
    bolt: { mult: [0.8, 1.0], durS: [0.4, 0.7] },
    boltTellS: 0,
    docileUntilBolt: false,
    docileBehaviors: [],
    behaviors: [
      { name: 'DART', weight: 3, mult: [0.8, 1.0], durS: [0.3, 0.7], lateral: 'flip' },
      { name: 'DART_IN', weight: 1.5, mult: [0.7, 1.0], durS: [0.3, 0.6], toward: true, lateral: 'flip' },
      { name: 'PAUSE', weight: 2, mult: [0.05, 0.15], durS: [0.2, 0.5], lateral: 'none' },
    ],
    bite: {
      kind: 'nibble',
      nibbles: [3, 6],
      gapS: [0.25, 0.55],
      nibbleDepthM: [0.03, 0.05],
      nibbleWidthS: 0.14,
      takeDepthM: 0.14,
      takeHoldS: 0.5,
      takeRampS: 0.1,
    },
  },
  common_carp: {
    id: 'common_carp',
    nameVi: 'Cá chép',
    spawnWeight: 3.5,
    weightKg: [1.5, 5],
    forcePerKgN: 15,
    enduranceS: 28,
    hookHoldS: 3.5,
    boltDistanceM: 4,
    bolt: { mult: [1.0, 1.15], durS: [2, 3.5] },
    boltTellS: 0.4,
    docileUntilBolt: false,
    docileBehaviors: [],
    behaviors: [
      { name: 'RUN', weight: 4, mult: [0.85, 1.0], durS: [3, 6], lateral: 'random' },
      { name: 'RESIST', weight: 3, mult: [0.4, 0.6], durS: [2, 4], lateral: 'random' },
      { name: 'REST', weight: 1.5, mult: [0.05, 0.15], durS: [1, 2.5], lateral: 'none' },
    ],
    bite: {
      kind: 'lift',
      touches: [1, 2],
      touchGapS: [0.8, 1.5],
      touchDepthM: 0.035,
      liftHeightM: 0.07,
      liftS: 0.7,
      holdS: 0.5,
      runS: 1.2,
      runDistM: 0.8,
      windowDelayS: 0.4,
    },
  },
  grass_carp: {
    id: 'grass_carp',
    nameVi: 'Cá trắm cỏ',
    spawnWeight: 2.5,
    weightKg: [3, 7],
    forcePerKgN: 13,
    enduranceS: 28,
    hookHoldS: 3,
    boltDistanceM: 6,
    bolt: { mult: [1.4, 1.6], durS: [2.5, 4] },
    boltTellS: 0.8,
    docileUntilBolt: true,
    docileBehaviors: [
      { name: 'FOLLOW', weight: 1, mult: [0.12, 0.25], durS: [2, 4], lateral: 'random' },
    ],
    behaviors: [
      { name: 'RUN', weight: 4, mult: [1.0, 1.3], durS: [2.5, 4.5], lateral: 'random' },
      { name: 'RESIST', weight: 2, mult: [0.5, 0.7], durS: [1.5, 3], lateral: 'random' },
      { name: 'REST', weight: 1.5, mult: [0.05, 0.15], durS: [1, 2], lateral: 'none' },
    ],
    bite: {
      kind: 'drift',
      twitchM: 0.06,
      pauseS: [0.6, 1.0],
      driftS: 2.4,
      driftDistM: 1.0,
      sinkStartS: 1.4,
      sinkDepthM: 0.2,
      windowDelayS: 0.6,
    },
  },
};

export const speciesList: readonly SpeciesDef[] = [
  species.tilapia,
  species.common_carp,
  species.grass_carp,
];

export type Gear = typeof gear;
export type FightTuning = typeof fightTuning;
