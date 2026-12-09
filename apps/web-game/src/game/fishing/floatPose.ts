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
 * The rod tip deflection between two server states (bottom fishing, tip_dy), on the same
 * clock as the float. With no earlier state the newest is drawn as it is. Never beyond what
 * the server sent.
 */
export function interpolateTipDy(previous: { tipDy: number } | null, current: { tipDy: number }, alpha: number): number {
  const from = previous ?? current;
  return from.tipDy + (current.tipDy - from.tipDy) * alpha;
}
