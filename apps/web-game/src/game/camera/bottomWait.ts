import { FishingPhase } from '@ufj/game-protocol';
import type { MethodId } from '../fishing/method';

/**
 * Where the "waiting on the bottom" framing looks from (docs/content/techniques/bottom-fishing.md
 * 3.4): turned `yawOffsetRad` from the cast towards its left, so the camera stands on the right of
 * the rod and sees it side-on, looking at the point halfway between the rest and the tip.
 */
export interface BottomWaitFraming {
  /** Orbit yaw (the way the camera looks on the ground plane). */
  yaw: number;
  /** Look-at point on the ground plane. */
  targetX: number;
  targetZ: number;
}

export interface BottomWaitConfig {
  yawOffsetRad: number;
}

/** Fills `out`. Non-finite input leaves the yaw NaN (the camera then does not turn). */
export function bottomWaitFraming(out: BottomWaitFraming, castYaw: number, restX: number, restZ: number, tipX: number, tipZ: number, cfg: BottomWaitConfig): BottomWaitFraming {
  out.yaw = Number.isFinite(castYaw) ? wrap(castYaw - cfg.yawOffsetRad) : Number.NaN;
  out.targetX = (restX + tipX) / 2;
  out.targetZ = (restZ + tipZ) / 2;
  return out;
}

/** The framing applies only while the own rod rests: bottom fishing in WAITING or BITING (not a fight, not a float). */
export function wantsBottomWait(frame: { status: string; phase: FishingPhase; method: MethodId }): boolean {
  return frame.status === 'fishing' && frame.method === 'bottom' && (frame.phase === FishingPhase.WAITING || frame.phase === FishingPhase.BITING);
}

const wrap = (yaw: number) => {
  const tau = Math.PI * 2;
  let y = (yaw + Math.PI) % tau;
  if (y < 0) y += tau;
  return y - Math.PI;
};
