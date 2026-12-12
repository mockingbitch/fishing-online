import type { MethodId } from './method';
import { CastRejected_Reason, FishingPhase, FishingResult_BreakCause, FishingResult_Outcome, type FishingResult } from '@ufj/game-protocol';
import { fishingConfig } from './fishingConfig';
import { isOnWater, type FishingFrame } from './frame';
import { weightClass } from '../journal/progression';
import { earlyMissNote, speciesName, type FishingGear } from './gear';
import { weightText } from './weightText';
import type { CastNotice } from './viewState';

/**
 * What the fishing HUD shows for one frame. A pure mapping from the FishingFrame
 * (server state as interpolated for this frame, plus the wind-up of a cast) to
 * texts and percentages. All interface text is English, like the rest of the UI;
 * species names are game-data's nameEn.
 */
export interface HudModel {
  /** False: the whole fishing HUD is hidden (no session). */
  visible: boolean;
  prompt: string;
  hint: HintId | null;
  /** Gauge is fully lit only in a fight. */
  gaugeActive: boolean;
  /** Percent of the gauge's width. */
  fillPercent: number;
  slackPercent: number;
  dragPercent: number;
  /** Left edge of the break zone; it reaches to the right end, so it grows as break_n drops. */
  breakPercent: number;
  level: 'ok' | 'caution' | 'danger';
  dragText: string;
  lineText: string;
  powerVisible: boolean;
  powerPercent: number;
  retrieveVisible: boolean;
  zoomVisible: boolean;
  /** What the inset frame is labelled: the float or the rod tip (bottom fishing). */
  zoomLabel: string;
  /** The method selector (B): shown in zones with more than one method; enabled only while it can change. */
  methodVisible: boolean;
  methodEnabled: boolean;
  methodText: string;
  /** Changes whenever the result card must be rewritten. Empty: no card. */
  resultKey: string;
  resultText: string;
  resultTone: 'good' | 'bad' | 'neutral';
  /** The landed fish's weight class has a highlight (a trophy): the card is marked. */
  resultHighlight: boolean;
  noticeText: string;
}

export type HintId = 'spool' | 'break' | 'wearing' | 'slack' | 'exhausted' | 'heavy';

/** Coaching lines, in the order of their priority: the first that applies is shown. */
export const HINT_TEXT: Record<HintId, string> = {
  spool: 'Almost out of line: tighten the drag!',
  break: 'About to snap: loosen the drag!',
  wearing: 'The fish is taking line: stop reeling, it wears the line!',
  slack: 'Slack line: reel in now!',
  exhausted: 'The fish is spent: bring it in!',
  heavy: 'Heavy fish, the drag is slipping: tighten the drag to gain line',
};

/** English names of the methods for the HUD (game-data has the Vietnamese ones, fishing.json methods.*.nameVi). */
export const METHOD_NAMES: Record<MethodId, string> = { float: 'Float fishing', bottom: 'Bottom fishing' };

export const PROMPTS = {
  idle: 'Hold the left mouse button or Space to wind up, release to cast',
  charging: 'Release to cast',
  casting: 'Casting…',
  // The same line while WAITING and BITING: the float is the only bite indicator.
  // No word about whether anything is there: fish come and go under the surface, and the water shows it.
  onWater: 'Watch the float and the water · Click or Space to strike · R to reel in',
  // Bottom fishing: the rod rests; the bite comes through the bell and the rod tip.
  onBottom: 'Listen for the bell, watch the rod tip · Click or Space to strike · R to reel in',
  fighting: 'Hold the left mouse button or Space to reel · Wheel or Q / E: drag',
  result: 'Hold the left mouse button or Space to cast again',
} as const;

export function createHudModel(): HudModel {
  return {
    visible: false,
    prompt: '',
    hint: null,
    gaugeActive: false,
    fillPercent: 0,
    slackPercent: 0,
    dragPercent: 0,
    breakPercent: 100,
    level: 'ok',
    dragText: '',
    lineText: '',
    powerVisible: false,
    powerPercent: 0,
    retrieveVisible: false,
    zoomVisible: false,
    zoomLabel: 'Float',
    methodVisible: false,
    methodEnabled: false,
    methodText: '',
    resultKey: '',
    resultText: '',
    resultTone: 'neutral',
    resultHighlight: false,
    noticeText: '',
  };
}

/** The coaching hint for a fight, by priority, or null. */
export function fightHint(frame: FishingFrame, gear: FishingGear): HintId | null {
  if (frame.status !== 'fishing' || frame.phase !== FishingPhase.FIGHTING) return null;
  const cfg = fishingConfig.hud;
  const spool = frame.spoolCapacityM > 0 ? frame.spoolCapacityM : gear.spoolCapacityM;
  if (frame.lineOutM > spool * cfg.spoolWarnShare) return 'spool';
  if (frame.strain > cfg.strainWarn) return 'break';
  if (frame.wearing) return 'wearing';
  if (frame.tensionN < gear.slackTensionN) return 'slack';
  if (frame.exhausted) return 'exhausted';
  // Reeling, yet line still leaves through the drag: the fish is too heavy for this setting.
  if (frame.reeling && frame.slipSpeedMs > 0) return 'heavy';
  return null;
}

/** @param zoneId the zone being fished (FishingGear.zoneId): its notes name the fish of a missed strike. */
export function resultText(result: FishingResult, tickSeconds: number, zoneId: string | null = null): string {
  const name = speciesName(result.speciesId);
  const fish = name ?? 'fish';
  const The = name ? `The ${name}` : 'The fish';
  switch (result.outcome) {
    case FishingResult_Outcome.LANDED: {
      const kg = weightText(result.weightG);
      const seconds = Math.round(result.fightTicks * tickSeconds);
      // The class is the server's word (weight_class); an id this build does not know shows nothing.
      const cls = weightClass(result.weightClass);
      return `Landed: ${fish === 'fish' ? 'a fish' : name}, ${kg}${cls ? ` · ${cls.nameEn}` : ''}${seconds > 0 ? `, after ${seconds} s` : ''}`;
    }
    case FishingResult_Outcome.LINE_BREAK: {
      const why =
        result.breakCause === FishingResult_BreakCause.SPOOL
          ? 'Out of line, and the line snapped.'
          : result.breakCause === FishingResult_BreakCause.WORN
            ? 'The line snapped: it was worn from reeling against the runs.'
            : 'The line snapped: the drag was too tight for this fish.';
      return `${why} ${The} got away.`;
    }
    case FishingResult_Outcome.HOOK_LOST:
      return `${The} came off: the line was slack for too long.`;
    // missed_species_id: the fish that just left the bait, only in the owner's own copy of the result
    // (docs/design/phase-6-snakehead.md section 1). The species is named only when the zone being
    // fished has an earlyMiss note for it (zones.json journalHints; today only the snakehead, only on
    // the snakehead-lake fixture): a lake without such a note reads exactly as before.
    case FishingResult_Outcome.MISS_EARLY: {
      const note = result.missedSpeciesId ? earlyMissNote(result.missedSpeciesId, zoneId) : null;
      return note ?? 'Too early: the fish had not taken the bait.';
    }
    case FishingResult_Outcome.MISS_LATE: {
      const noted = result.missedSpeciesId && earlyMissNote(result.missedSpeciesId, zoneId) !== null ? speciesName(result.missedSpeciesId) : null;
      return noted ? `Too late: the ${noted} let go of the bait.` : 'Too late: the fish let go of the bait.';
    }
    case FishingResult_Outcome.BAIT_STOLEN:
      return 'The fish stole the bait.';
    case FishingResult_Outcome.RETRIEVED:
      return 'Reeled in. No fish this time.';
    case FishingResult_Outcome.ABANDONED:
      return `You were away too long: the fight was given up and ${name ? `the ${name}` : 'the fish'} was not kept.`;
    default:
      return 'The cast is over.';
  }
}

export function resultTone(outcome: FishingResult_Outcome): HudModel['resultTone'] {
  if (outcome === FishingResult_Outcome.LANDED) return 'good';
  if (outcome === FishingResult_Outcome.RETRIEVED || outcome === FishingResult_Outcome.UNSPECIFIED) return 'neutral';
  return 'bad';
}

export function noticeText(notice: CastNotice): string {
  if (notice.kind === 'timeout') return 'The server did not answer the cast. Fishing may not be available on this server yet.';
  switch (notice.reason) {
    case CastRejected_Reason.MOVING:
      return 'Stand still to cast.';
    case CastRejected_Reason.TARGET_NOT_WATER:
      return 'That cast would not reach the water. Face the water and try again.';
    case CastRejected_Reason.ALREADY_FISHING:
      return 'Your line is already out.';
    case CastRejected_Reason.TOO_SOON:
      return 'Too soon after the last cast. Wait a moment and cast again.';
    case CastRejected_Reason.INVALID_INPUT:
      return 'The server could not read that cast. Try again.';
    case CastRejected_Reason.METHOD_NOT_ALLOWED:
      return 'That fishing method is not allowed here. Press B to switch.';
    case CastRejected_Reason.BAIT_NOT_ALLOWED:
      return 'That bait is not offered here.';
    default:
      return 'The server refused the cast.';
  }
}

const percent = (value: number, max: number) => (Number.isFinite(value) && max > 0 ? Math.min(100, Math.max(0, (value / max) * 100)) : 0);

/** Fills `out` for this frame. */
export function fillHudModel(out: HudModel, frame: FishingFrame, gear: FishingGear): HudModel {
  const cfg = fishingConfig.hud;
  const fishing = frame.status === 'fishing';
  const fighting = fishing && frame.phase === FishingPhase.FIGHTING;
  const onWater = fishing && isOnWater(frame.phase);
  out.visible = frame.connected;

  if (frame.charging) out.prompt = PROMPTS.charging;
  else if (fighting) out.prompt = PROMPTS.fighting;
  else if (onWater) out.prompt = frame.method === 'bottom' ? PROMPTS.onBottom : PROMPTS.onWater;
  else if (fishing || frame.status === 'cast-pending') out.prompt = PROMPTS.casting;
  else out.prompt = frame.result ? PROMPTS.result : PROMPTS.idle;

  out.hint = fightHint(frame, gear);

  const gaugeMax = Math.max(gear.breakingStrengthN, gear.maxDragN) * cfg.gaugeHeadroom;
  const breakN = fighting && frame.breakN > 0 ? frame.breakN : gear.breakingStrengthN;
  out.gaugeActive = fighting;
  out.fillPercent = fighting ? percent(frame.tensionN, gaugeMax) : 0;
  out.slackPercent = percent(gear.slackTensionN, gaugeMax);
  out.dragPercent = percent(frame.dragN, gaugeMax);
  out.breakPercent = percent(breakN, gaugeMax);
  out.level = !fighting ? 'ok' : frame.strain > cfg.strainWarn ? 'danger' : frame.strain > cfg.strainCaution ? 'caution' : 'ok';
  out.dragText = `Drag ${frame.dragN.toFixed(0)} N`;
  const spool = frame.spoolCapacityM > 0 ? frame.spoolCapacityM : gear.spoolCapacityM;
  out.lineText = fighting ? `Line out ${frame.lineOutM.toFixed(1)} / ${spool.toFixed(0)} m` : '';

  out.powerVisible = frame.charging;
  out.powerPercent = percent(frame.castPower, 1);
  out.retrieveVisible = onWater;
  out.zoomVisible = onWater && frame.zoomEnabled;
  out.zoomLabel = frame.method === 'bottom' ? 'Rod tip' : 'Float';
  out.methodVisible = frame.methodsOffered > 1;
  out.methodEnabled = frame.methodChoosable;
  out.methodText = `${METHOD_NAMES[frame.selectedMethod]} (B)`;

  const result = frame.result;
  out.resultKey = result ? `${frame.resultSerial}` : '';
  out.resultText = result ? resultText(result, frame.tickSeconds, gear.zoneId) : '';
  out.resultTone = result ? resultTone(result.outcome) : 'neutral';
  out.resultHighlight = !!result && result.outcome === FishingResult_Outcome.LANDED && (weightClass(result.weightClass)?.highlight ?? false);
  out.noticeText = frame.notice ? noticeText(frame.notice) : '';
  return out;
}
