import { FishingPhase } from '@ufj/game-protocol';
import type { FishingFrame } from '../fishing/frame';

/**
 * What the synthesiser is driven by, per frame. Every value comes from the
 * FishingFrame, i.e. from the server's fight state; the sound decides nothing.
 */
export interface AudioFrame {
  /** Line leaving through the drag, m/s. */
  slipSpeed: number;
  /** Line gained by reeling, m/s. */
  reelSpeed: number;
  /** Tension over the current breaking strength, 0..2. */
  strain: number;
  /** Reeling against a running fish. */
  wearing: boolean;
}

/** Where the synthesiser's continuous voices should be heading. */
export interface SynthTargets {
  /** Drag clicker: clicks per second and the centre frequency of each click. */
  dragClicksPerSecond: number;
  dragClickHz: number;
  /** Reel: ticks per second. */
  reelTicksPerSecond: number;
  /** Strain tone: gain and pitch. Silent until the line is well loaded. */
  strainGain: number;
  strainHz: number;
  /** Grinding of the reel while the line wears. */
  grindGain: number;
}

export const audioConfig = {
  masterGain: 0.9,
  ambienceGain: 0.05,
  clicksPerMetre: 14,
  /** The clicker cannot tick faster than this, however fast the line runs. */
  maxClicksPerSecond: 90,
  clickBaseHz: 2600,
  clickHzPerMs: 260,
  clickMaxSpeedMs: 5,
  reelTicksPerMetre: 7,
  maxReelTicksPerSecond: 40,
  /** The strain tone fades in from this strain and is at full gain at strain 1. */
  strainFrom: 0.65,
  strainMaxGain: 0.09,
  strainBaseHz: 170,
  strainHzRange: 330,
  strainPitchCap: 1.1,
  grindGain: 0.16,
} as const;

/** One note of a journal sound: when it starts after the sound starts, its pitch glide, length and level. */
export interface JournalNote {
  atS: number;
  fromHz: number;
  toHz: number;
  seconds: number;
  gain: number;
  type: OscillatorType;
}

/**
 * Sounds of the journal, for the local player's own fish only (design section 7). All
 * numbers are assumptions, not playtested. The sounds of one landed fish never overlap:
 * the first waits `leadS` (the landing chime is playing), the next ones `gapS` apart.
 */
export const journalAudio = {
  leadS: 0.35,
  gapS: 0.25,
  notes: {
    // A bright rising triad: this fish is a trophy.
    trophy: [
      { atS: 0, fromHz: 659, toHz: 659, seconds: 0.22, gain: 0.14, type: 'triangle' },
      { atS: 0.09, fromHz: 880, toHz: 880, seconds: 0.22, gain: 0.14, type: 'triangle' },
      { atS: 0.18, fromHz: 1175, toHz: 1175, seconds: 0.4, gain: 0.15, type: 'triangle' },
    ],
    // Two quick notes going up: better than before.
    personalBest: [
      { atS: 0, fromHz: 784, toHz: 784, seconds: 0.14, gain: 0.13, type: 'sine' },
      { atS: 0.1, fromHz: 1047, toHz: 1047, seconds: 0.3, gain: 0.13, type: 'sine' },
    ],
    // A soft bell: something was written in the journal.
    stamp: [
      { atS: 0, fromHz: 1319, toHz: 1300, seconds: 0.5, gain: 0.09, type: 'sine' },
      { atS: 0, fromHz: 659, toHz: 655, seconds: 0.5, gain: 0.06, type: 'sine' },
    ],
  } satisfies Record<'trophy' | 'personalBest' | 'stamp', JournalNote[]>,
} as const;

/**
 * Start times, in seconds from `now`, of journal sounds requested together, after any still
 * scheduled (`busyUntilS`, also seconds from now; 0 when nothing is). Returns the new busy time.
 */
export function scheduleJournal(count: number, busyUntilS: number, out: number[]): number {
  out.length = 0;
  let at = Math.max(journalAudio.leadS, busyUntilS);
  for (let i = 0; i < count; i++) {
    out.push(at);
    at += journalAudio.gapS;
  }
  return count > 0 ? at : busyUntilS;
}

const finite = (value: number) => (Number.isFinite(value) ? value : 0);

export function createAudioFrame(): AudioFrame {
  return { slipSpeed: 0, reelSpeed: 0, strain: 0, wearing: false };
}

/** Silent unless a fight is on. */
export function audioFrameFrom(frame: FishingFrame, out: AudioFrame): AudioFrame {
  const fighting = frame.connected && frame.status === 'fishing' && frame.phase === FishingPhase.FIGHTING;
  out.slipSpeed = fighting ? Math.max(0, finite(frame.slipSpeedMs)) : 0;
  out.reelSpeed = fighting ? Math.max(0, finite(frame.reelSpeedMs)) : 0;
  out.strain = fighting ? Math.min(2, Math.max(0, finite(frame.strain))) : 0;
  out.wearing = fighting && frame.wearing;
  return out;
}

export function createSynthTargets(): SynthTargets {
  return { dragClicksPerSecond: 0, dragClickHz: audioConfig.clickBaseHz, reelTicksPerSecond: 0, strainGain: 0, strainHz: audioConfig.strainBaseHz, grindGain: 0 };
}

export function synthTargets(frame: AudioFrame, out: SynthTargets): SynthTargets {
  const c = audioConfig;
  out.dragClicksPerSecond = Math.min(c.maxClicksPerSecond, frame.slipSpeed * c.clicksPerMetre);
  out.dragClickHz = c.clickBaseHz + Math.min(frame.slipSpeed, c.clickMaxSpeedMs) * c.clickHzPerMs;
  out.reelTicksPerSecond = Math.min(c.maxReelTicksPerSecond, frame.reelSpeed * c.reelTicksPerMetre);
  const over = Math.min(1, Math.max(0, (frame.strain - c.strainFrom) / (1 - c.strainFrom)));
  out.strainGain = over * c.strainMaxGain;
  out.strainHz = c.strainBaseHz + c.strainHzRange * Math.min(frame.strain, c.strainPitchCap);
  out.grindGain = frame.wearing ? c.grindGain : 0;
  return out;
}
