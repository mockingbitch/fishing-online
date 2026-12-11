import fishingFile from '@ufj/game-data/fishing';
import gearFile from '@ufj/game-data/gear';
import speciesFile from '@ufj/game-data/species';
import zonesFile from '@ufj/game-data/zones';
import type { BellParams } from '@ufj/game-data/bell';
import { fishingConfig } from './fishingConfig';
import type { FloatCueParams } from './floatPose';

/**
 * The numbers of the default loadout that the client needs to draw things: how far
 * the rod bends, where the gauge ends, how big a drag click is. They are read from
 * game-data; the server reads the same files and is the one that applies them.
 */
export interface FishingGear {
  /** The zone being fished (loadDefaultGear's zoneId); null when none was given. Picks the zone's notes (earlyMissNote). */
  zoneId: string | null;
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
  /** Furthest any species of the zone carries the float sideways during a bite (species.json), metres. */
  maxFloatDriftM: number;
  /**
   * The bite bell of bottom fishing (fishing.json methods.bottom.bell): presentation only, the
   * server ignores it. Null when game-data offers no bottom fishing.
   */
  bell: BellParams | null;
  /** Largest rod tip deflection the server may send (fishing.json methods.bottom.maxTipDeflectM), metres; 0 without bottom fishing. */
  maxTipDeflectM: number;
}

/**
 * @param zoneId the zone being fished: only its species (zones.json `species`) widen the float inset.
 *   A zone game-data does not have counts every species.
 * @throws if game-data's default loadout names gear that does not exist.
 */
export function loadDefaultGear(zoneId?: string): FishingGear {
  const loadout = gearFile.defaultLoadout;
  const rod = gearFile.rods.find((item) => item.id === loadout.rod);
  const reel = gearFile.reels.find((item) => item.id === loadout.reel);
  const line = gearFile.lines.find((item) => item.id === loadout.line);
  if (!rod || !reel || !line) throw new Error('game-data default loadout refers to gear that does not exist');
  const bottom = (fishingFile as { methods?: { bottom?: { maxTipDeflectM: number; bell: BellParams } } }).methods?.bottom;
  return {
    zoneId: zoneId ?? null,
    rodPowerN: rod.powerN,
    maxDragN: reel.maxDragN,
    initialDragN: reel.initialDragN,
    dragStepN: reel.dragStepN,
    spoolCapacityM: reel.spoolCapacityM,
    breakingStrengthN: line.breakingStrengthN,
    slackTensionN: fishingFile.fight.slackTensionN,
    castFlightSeconds: fishingFile.cast.flightS,
    castCooldownSeconds: fishingFile.cast.cooldownS,
    maxFloatDriftM: maxFloatDriftM(zoneId),
    bell: bottom?.bell ?? null,
    maxTipDeflectM: bottom?.maxTipDeflectM ?? 0,
  };
}

/** Furthest sideways travel of the float in a bite of any species of the zone (all species if the zone is unknown). */
export function maxFloatDriftM(zoneId?: string): number {
  const zone = zoneId === undefined ? undefined : zonesFile.zones.find((z) => z.id === zoneId);
  const ids = zone ? new Set<string>(zone.species) : null;
  const species = ids ? speciesFile.species.filter((item) => ids.has(item.id)) : speciesFile.species;
  return Math.max(0, ...species.map((item) => sidewaysTravel(item.bite)));
}

/**
 * Thresholds of the float cues (floatPose.floatCues): the plip depth is presentation
 * (fishingConfig), the plunge and surface ones are game-data's (fishing.json methods.float),
 * which validate.mjs checks against every species' bite.
 * @throws if fishing.json has no float method thresholds.
 */
export function loadFloatCueParams(): FloatCueParams {
  const float = (fishingFile as { methods?: { float?: { plungeCueDepthM?: unknown; surfaceCueM?: unknown } } }).methods?.float;
  const plunge = float?.plungeCueDepthM;
  const surface = float?.surfaceCueM;
  if (typeof plunge !== 'number' || typeof surface !== 'number' || !(surface < plunge)) {
    throw new Error('game-data fishing.json methods.float needs plungeCueDepthM and surfaceCueM (surface below plunge)');
  }
  return { plipDepthM: fishingConfig.float.plipDepthM, plungeCueDepthM: plunge, surfaceCueM: surface };
}

/** English name of a species from game-data, or null for an id this client does not know. */
export function speciesName(speciesId: string): string | null {
  return speciesFile.species.find((item) => item.id === speciesId)?.nameEn ?? null;
}

/**
 * The note shown when the player struck too early at this species (zones.json
 * journalHints.<species>.earlyMissEn, optional) in the zone being fished. Null when that zone has
 * none, or no zone is known: a note of another zone never shows.
 */
export function earlyMissNote(speciesId: string, zoneId: string | null | undefined): string | null {
  if (!zoneId) return null;
  for (const zone of zonesFile.zones) {
    if (zone.id !== zoneId) continue;
    const hint = (zone.journalHints as Record<string, { earlyMissEn?: unknown } | undefined>)[speciesId];
    if (hint && typeof hint.earlyMissEn === 'string' && hint.earlyMissEn !== '') return hint.earlyMissEn;
  }
  return null;
}

/** Sideways travel of the float in a bite script: a carp's run, a grass carp's drift, a snakehead's shift under water. */
function sidewaysTravel(bite: object): number {
  const fields = bite as { runDistM?: unknown; driftDistM?: unknown; underDriftM?: unknown };
  const n = (value: unknown) => (typeof value === 'number' && Number.isFinite(value) ? value : 0);
  return Math.max(n(fields.runDistM), n(fields.driftDistM), n(fields.underDriftM));
}

/**
 * Width of water the float inset must show so that the float stays inside it,
 * with a margin, however far a fish carries it sideways.
 */
export function floatInsetWidthM(maxFloatDriftM: number, leastWidthM: number, marginM: number): number {
  const drift = Number.isFinite(maxFloatDriftM) ? Math.max(0, maxFloatDriftM) : 0;
  return Math.max(leastWidthM, 2 * (drift + marginM));
}
