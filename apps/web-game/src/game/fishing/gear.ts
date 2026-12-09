import fishingFile from '@ufj/game-data/fishing';
import gearFile from '@ufj/game-data/gear';
import speciesFile from '@ufj/game-data/species';
import type { BellParams } from '@ufj/game-data/bell';

/**
 * The numbers of the default loadout that the client needs to draw things: how far
 * the rod bends, where the gauge ends, how big a drag click is. They are read from
 * game-data; the server reads the same files and is the one that applies them.
 */
export interface FishingGear {
  rodPowerN: number;
  maxDragN: number;
  initialDragN: number;
  dragStepN: number;
  spoolCapacityM: number;
  breakingStrengthN: number;
  /** Below this tension the line counts as slack (fishing.json). Used for the gauge's slack zone and a hint. */
  slackTensionN: number;
  /** Time the float is in the air (fishing.json), to place it along its arc from phase_ticks. */
  castFlightSeconds: number;
  /** The server refuses a cast sent sooner than this after the previous cast ended (fishing.json, REASON_TOO_SOON). */
  castCooldownSeconds: number;
  /** Furthest any species carries the float sideways during a bite (species.json), metres. */
  maxFloatDriftM: number;
  /**
   * The bite bell of bottom fishing (fishing.json methods.bottom.bell): presentation only, the
   * server ignores it. Null when game-data offers no bottom fishing.
   */
  bell: BellParams | null;
  /** Largest rod tip deflection the server may send (fishing.json methods.bottom.maxTipDeflectM), metres; 0 without bottom fishing. */
  maxTipDeflectM: number;
}

/** @throws if game-data's default loadout names gear that does not exist. */
export function loadDefaultGear(): FishingGear {
  const loadout = gearFile.defaultLoadout;
  const rod = gearFile.rods.find((item) => item.id === loadout.rod);
  const reel = gearFile.reels.find((item) => item.id === loadout.reel);
  const line = gearFile.lines.find((item) => item.id === loadout.line);
  if (!rod || !reel || !line) throw new Error('game-data default loadout refers to gear that does not exist');
  const bottom = (fishingFile as { methods?: { bottom?: { maxTipDeflectM: number; bell: BellParams } } }).methods?.bottom;
  return {
    rodPowerN: rod.powerN,
    maxDragN: reel.maxDragN,
    initialDragN: reel.initialDragN,
    dragStepN: reel.dragStepN,
    spoolCapacityM: reel.spoolCapacityM,
    breakingStrengthN: line.breakingStrengthN,
    slackTensionN: fishingFile.fight.slackTensionN,
    castFlightSeconds: fishingFile.cast.flightS,
    castCooldownSeconds: fishingFile.cast.cooldownS,
    maxFloatDriftM: Math.max(0, ...speciesFile.species.map((item) => sidewaysTravel(item.bite))),
    bell: bottom?.bell ?? null,
    maxTipDeflectM: bottom?.maxTipDeflectM ?? 0,
  };
}

/** English name of a species from game-data, or null for an id this client does not know. */
export function speciesName(speciesId: string): string | null {
  return speciesFile.species.find((item) => item.id === speciesId)?.nameEn ?? null;
}

/** Sideways travel of the float in a bite script: a carp's run, a grass carp's drift. */
function sidewaysTravel(bite: object): number {
  const fields = bite as { runDistM?: unknown; driftDistM?: unknown };
  return Math.max(typeof fields.runDistM === 'number' ? fields.runDistM : 0, typeof fields.driftDistM === 'number' ? fields.driftDistM : 0);
}

/**
 * Width of water the float inset must show so that the float stays inside it,
 * with a margin, however far a fish carries it sideways.
 */
export function floatInsetWidthM(maxFloatDriftM: number, leastWidthM: number, marginM: number): number {
  const drift = Number.isFinite(maxFloatDriftM) ? Math.max(0, maxFloatDriftM) : 0;
  return Math.max(leastWidthM, 2 * (drift + marginM));
}
