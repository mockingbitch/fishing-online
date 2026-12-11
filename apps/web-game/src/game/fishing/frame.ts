import { FishingPhase, type CatchNews, type FishingResult } from '@ufj/game-protocol';
import type { BellEvent } from '@ufj/game-data/bell';
import { restFloatPose, type FloatPose } from './floatPose';
import type { MethodId } from './method';
import type { CastNotice, FishingCue, FishingStatus } from './viewState';

/** Cues that start on the client: feedback for a button, not news from the server. */
export type LocalCue =
  /** The player released a cast: the rod swings. Whether a float flies is the server's answer. */
  | 'cast-swing'
  /** The player struck: the rod flicks up. */
  | 'strike'
  /** The float, drawn from the pose in the server's states, went under the surface. */
  | 'plip'
  /**
   * The float, drawn from the server's states, was dragged deep under (fishing.json
   * methods.float.plungeCueDepthM): a deep "bloop" and a ring of bubbles. Only a plunge bite gets there.
   */
  | 'plunge'
  /** After a plunge, the float came back up (methods.float.surfaceCueM): a small "lóc" and a ring. */
  | 'surface'
  /**
   * The sinker of a bottom cast hit the water: the server's 'landing' of a cast whose
   * FishingState.method is bottom. Replaces 'landing' in the frame (heavier splash, a jet of water).
   */
  | 'sinker-landing';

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
  /**
   * What hangs on the line and how the rod is held: the server's FishingState.method while the
   * server describes a cast, otherwise the player's selection (so pressing B swaps float and
   * sinker on the idle rod). Never the selection while a cast is out.
   */
  method: MethodId;
  /** Rod tip deflection, metres, negative down: the server's tip_dy interpolated; 0 unless bottom fishing and BITING. */
  tipDy: number;
  /** The method the next cast will ask for (B or the HUD button). For the HUD. */
  selectedMethod: MethodId;
  /** Whether B would change the selection now: idle, not winding up, no cast held, the zone offers more than one. */
  methodChoosable: boolean;
  /** The zone offers more than one method: the HUD shows the selector. */
  methodsOffered: number;
  /**
   * Bell strokes of the own bottom cast that are due since the last frame, from the server's ticks
   * (bellTrack.ts). `t` is the delay from now, seconds, at which the stroke is to sound.
   */
  readonly bells: BellEvent[];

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
    method: 'float',
    tipDy: 0,
    selectedMethod: 'float',
    methodChoosable: false,
    methodsOffered: 1,
    bells: [],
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
