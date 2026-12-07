import { FishingPhase, type CatchNews, type FishingResult } from '@ufj/game-protocol';
import { restFloatPose, type FloatPose } from './floatPose';
import type { CastNotice, FishingCue, FishingStatus } from './viewState';

/** Cues that start on the client: feedback for a button, not news from the server. */
export type LocalCue =
  /** The player released a cast: the rod swings. Whether a float flies is the server's answer. */
  | 'cast-swing'
  /** The player struck: the rod flicks up. */
  | 'strike'
  /** The float, drawn from the pose in the server's states, went under the surface. */
  | 'plip';

export type FrameCue = FishingCue | LocalCue;

/**
 * Everything the rod, line, float, cameras, HUD and audio need for one rendered
 * frame. One object, filled in place by FishingSession; nobody else writes to it.
 * Numbers that come from the server are interpolated between its last two states.
 */
export interface FishingFrame {
  /** False while there is no session to fish in: the HUD shows nothing. */
  connected: boolean;
  status: FishingStatus;
  phase: FishingPhase;
  /** Winding up a cast (client input state, not a server phase). */
  charging: boolean;
  castPower: number;
  /** Direction the character should face while charging or fishing, or null. */
  facingYaw: number | null;
  /** 0..1 along the flight while the phase is CASTING. */
  castProgress: number;
  /** Where the float lands or sits. */
  floatX: number;
  floatZ: number;
  floatPose: FloatPose;
  /** The player's choice (Z). The inset shows while this is true and the float is on the water. */
  zoomEnabled: boolean;

  dragN: number;
  /** The fields below are zero or false outside a fight. */
  fishX: number;
  fishZ: number;
  tensionN: number;
  breakN: number;
  lineOutM: number;
  spoolCapacityM: number;
  slipSpeedMs: number;
  reelSpeedMs: number;
  /** What the server believes about the reel. */
  reeling: boolean;
  wearing: boolean;
  exhausted: boolean;
  thrashing: boolean;
  /** Tension over the current breaking strength, 0 when not fighting. */
  strain: number;

  /** The result to show, or null. */
  result: FishingResult | null;
  resultSerial: number;
  notice: CastNotice | null;
  noticeSerial: number;
  /** Seconds one server tick lasts, for turning fight_ticks into seconds. 0 while unknown. */
  tickSeconds: number;
  /** One-shot moments that happened since the previous frame. */
  readonly cues: FrameCue[];
  /** CatchNews that arrived since the previous frame, repeats included (PersonalNews drops them). */
  readonly news: CatchNews[];
}

export function createFishingFrame(): FishingFrame {
  return {
    connected: false,
    status: 'idle',
    phase: FishingPhase.UNSPECIFIED,
    charging: false,
    castPower: 0,
    facingYaw: null,
    castProgress: 0,
    floatX: 0,
    floatZ: 0,
    floatPose: restFloatPose(),
    zoomEnabled: true,
    dragN: 0,
    fishX: 0,
    fishZ: 0,
    tensionN: 0,
    breakN: 0,
    lineOutM: 0,
    spoolCapacityM: 0,
    slipSpeedMs: 0,
    reelSpeedMs: 0,
    reeling: false,
    wearing: false,
    exhausted: false,
    thrashing: false,
    strain: 0,
    result: null,
    resultSerial: 0,
    notice: null,
    noticeSerial: 0,
    tickSeconds: 0,
    cues: [],
    news: [],
  };
}

export const isOnWater = (phase: FishingPhase): boolean => phase === FishingPhase.WAITING || phase === FishingPhase.BITING;
