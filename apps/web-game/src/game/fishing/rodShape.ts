import type { Point3 } from './rope';

export interface RodShapeConfig {
  lengthM: number;
  buttM: number;
  points: number;
  maxTipPullM: number;
  /**
   * Part of the rod, from the tip, that bends with the bottom rod tip deflection (tipDropM), 0..1
   * of the curve from the hand to the tip. The rest of the blank stays still.
   */
  tipFlexFraction: number;
}

/**
 * How much of tipDropM the rod's curve point at parameter u (0 at the hand, 1 at the tip) takes:
 * 0 before the flexing tip section, then rising as the square of the distance into it, so the blank
 * leaves the still part without a kink (zero slope) and is bent most at the tip.
 */
export function tipFlexWeight(u: number, flexFraction: number): number {
  const f = Number.isFinite(flexFraction) ? Math.min(1, Math.max(0, flexFraction)) : 0;
  if (!(f > 0)) return u >= 1 ? 1 : 0;
  const s = (u - (1 - f)) / f;
  if (!(s > 0)) return 0;
  return s >= 1 ? 1 : s * s;
}

/**
 * How far the rod is bent, 0..1: the tension the server reported over the rod's
 * power from game-data. A function of server state only (client rules: rod bend).
 */
export function rodBend(tensionN: number, rodPowerN: number): number {
  if (!Number.isFinite(tensionN) || !(rodPowerN > 0)) return 0;
  return Math.min(1, Math.max(0, tensionN / rodPowerN));
}

/**
 * Writes the rod's centre line into `out` (x, y, z per point; first the butt, then a
 * curve from the hand to the tip) and the tip into `tip`.
 *
 * Unbent, the rod is a straight line from the hand along (yaw, elevation). Bent, the
 * tip is pulled towards `lineEnd` by `bend * maxTipPullM` and the blank follows as a
 * quadratic curve that leaves the hand in the rod's own direction, so the handle
 * stays put and the bend grows towards the tip.
 *
 * `tipDropM` moves the tip straight up or down (negative down) on top of that: the rod tip
 * deflection the server sends while bottom fishing (tip_dy). Only the tip section bends with it
 * (`tipFlexFraction` of the curve, weighted by tipFlexWeight); the rest of the blank, and the
 * handle on its rests, stay where they are. The fight bend (`bend`) is not changed by it.
 */
export function fillRodPath(
  out: Float32Array,
  tip: Point3,
  hand: Point3,
  yaw: number,
  elevation: number,
  bend: number,
  lineEnd: Point3,
  config: RodShapeConfig,
  tipDropM = 0,
): void {
  const cosE = Math.cos(elevation);
  const dx = Math.sin(yaw) * cosE;
  const dy = Math.sin(elevation);
  const dz = Math.cos(yaw) * cosE;
  const length = config.lengthM;
  let tx = hand.x + dx * length;
  let ty = hand.y + dy * length;
  let tz = hand.z + dz * length;
  const ex = lineEnd.x - tx;
  const ey = lineEnd.y - ty;
  const ez = lineEnd.z - tz;
  const toEnd = Math.hypot(ex, ey, ez);
  if (bend > 0 && toEnd > 1e-6 && Number.isFinite(toEnd)) {
    const pull = (Math.min(1, bend) * config.maxTipPullM) / toEnd;
    tx += ex * pull;
    ty += ey * pull;
    tz += ez * pull;
  }
  const drop = Number.isFinite(tipDropM) ? tipDropM : 0;
  const cx = hand.x + dx * length * 0.7;
  const cy = hand.y + dy * length * 0.7;
  const cz = hand.z + dz * length * 0.7;
  out[0] = hand.x - dx * config.buttM;
  out[1] = hand.y - dy * config.buttM;
  out[2] = hand.z - dz * config.buttM;
  const curve = config.points - 1;
  for (let i = 0; i < curve; i++) {
    const u = curve > 1 ? i / (curve - 1) : 1;
    const a = (1 - u) * (1 - u);
    const b = 2 * (1 - u) * u;
    const c = u * u;
    const o = (i + 1) * 3;
    out[o] = a * hand.x + b * cx + c * tx;
    out[o + 1] = a * hand.y + b * cy + c * ty + (drop !== 0 ? tipFlexWeight(u, config.tipFlexFraction) * drop : 0);
    out[o + 2] = a * hand.z + b * cz + c * tz;
  }
  tip.x = tx;
  tip.y = ty + drop;
  tip.z = tz;
}
