import { fishingConfig } from './fishingConfig';

/** Offset of the float from where it rests. Filled in place. */
export interface FloatPose {
  /** Metres, negative is down. */
  dy: number;
  /** Metres across the player's line of sight. */
  dx: number;
  /** 0 upright .. 1 lying flat. */
  tilt: number;
}

/** The float fields of a FishingState: the generated message has exactly these. */
export interface FloatSample {
  floatDy: number;
  floatDx: number;
  floatTilt: number;
}

export function restFloatPose(): FloatPose {
  return { dy: 0, dx: 0, tilt: 0 };
}

/**
 * How far to draw between the two newest server states, 0..1.
 *
 * Rendering runs one tick behind the newest state, so there are always two samples
 * to move between: at the moment the state of `currentTick` arrives (the tick clock
 * reads `currentTick`) the previous one is shown, and the newest is reached one tick
 * later, which is when its successor is due.
 *
 * The result never leaves 0..1. When the next snapshot is late the drawing waits at
 * the newest state; it does not run on past it. A dip is only ever drawn as deep as
 * the server said it was.
 *
 * A missed snapshot makes the two ticks further apart; the motion is then spread
 * over the gap. A repeated snapshot never gets here (FishingViewState drops it).
 *
 * @param tickNow the server tick clock's reading for this frame
 */
export function snapshotAlpha(previousTick: number, currentTick: number, tickNow: number): number {
  const span = currentTick - previousTick;
  if (!(span > 0) || !Number.isFinite(span) || !Number.isFinite(tickNow)) return 1;
  const alpha = (tickNow - 1 - previousTick) / span;
  return alpha <= 0 ? 0 : alpha >= 1 ? 1 : alpha;
}

/**
 * The float's pose between two server states. With no earlier state the newest is
 * drawn as it is.
 */
export function interpolateFloatPose(previous: FloatSample | null, current: FloatSample, alpha: number, out: FloatPose): FloatPose {
  const from = previous ?? current;
  out.dy = from.floatDy + (current.floatDy - from.floatDy) * alpha;
  out.dx = from.floatDx + (current.floatDx - from.floatDx) * alpha;
  const tilt = from.floatTilt + (current.floatTilt - from.floatTilt) * alpha;
  out.tilt = tilt <= 0 ? 0 : tilt >= 1 ? 1 : tilt;
  return out;
}

/** True on the frame the float goes under `depthM` (a positive depth): time for a ripple and a plip. */
export function crossedBelow(previousDy: number, dy: number, depthM: number): boolean {
  return dy < -depthM && previousDy >= -depthM;
}

/**
 * The moments the drawn float makes (docs/design/phase-6-snakehead.md section 5), worked out tick
 * by tick from the server's float_dy (FloatCueTrack):
 * - 'plip': it dipped under `plipDepthM`;
 * - 'plunge': it was dragged under `plungeCueDepthM` (game-data fishing.json methods.float), the
 *   deep "bloop" that only a plunge bite reaches (validate.mjs forbids every other bite to go there).
 *   A plip of the same dive is dropped: the plunge stands for it;
 * - 'surface': after a plunge, it came back above `surfaceCueM`: the cue to strike.
 */
export type FloatCue = 'plip' | 'plunge' | 'surface';

/** Thresholds of the float cues, positive depths in metres. */
export interface FloatCueParams {
  plipDepthM: number;
  /** fishing.json methods.float.plungeCueDepthM. */
  plungeCueDepthM: number;
  /** fishing.json methods.float.surfaceCueM; below plungeCueDepthM. */
  surfaceCueM: number;
}

/**
 * The rod tip deflection between two server states (bottom fishing, tip_dy), on the same
 * clock as the float. With no earlier state the newest is drawn as it is. Never beyond what
 * the server sent.
 */
export function interpolateTipDy(previous: { tipDy: number } | null, current: { tipDy: number }, alpha: number): number {
  const from = previous ?? current;
  return from.tipDy + (current.tipDy - from.tipDy) * alpha;
}

/**
 * Height of the top of the drawn float above the water when it rests, metres: the ball's top, or
 * by night the glow stick's top (fishingConfig.float, fishingConfig.night).
 */
export function floatTopM(withGlowStick: boolean): number {
  const f = fishingConfig.float;
  const ballTop = f.tipCentreM + f.tipDiameterM / 2;
  return withGlowStick ? ballTop + fishingConfig.night.stickHeightM : ballTop;
}

/** The rings a float cue makes on the water at the float, [size m, life s] each (fishingConfig.float.rings). */
export function ringsFor(cue: FloatCue): ReadonlyArray<readonly [number, number]> {
  return fishingConfig.float.rings[cue];
}

/**
 * Whether the night glow stick's halo shows: while any of the stick is above the water, judged by
 * the top of the stick (floatTopM(true)), not its centre. A plunge drags the whole stick under and
 * the halo with it.
 * @param floatY height of the float's rest point (the drawn waterline of the float), world metres
 */
export function haloVisible(floatY: number, waterLevel: number): boolean {
  return floatY + floatTopM(true) > waterLevel;
}
