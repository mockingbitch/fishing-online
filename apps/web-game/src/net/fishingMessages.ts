import fishingFile from '@ufj/game-data/fishing';
import type { FishingState } from '@ufj/game-protocol';

/** fishing.json methods.bottom.maxTipDeflectM: the server's data never moves the tip further (gamedata validates it). */
const maxTipDeflectM = (fishingFile as { methods?: { bottom?: { maxTipDeflectM?: number } } }).methods?.bottom?.maxTipDeflectM;

/**
 * Sanity limits for fishing messages. The client renders these numbers (positions,
 * a gauge, a rope); a NaN or an absurd value would break the picture, so it is
 * treated like every other malformed frame: a protocol error that ends the connection.
 */
export const FISHING_LIMITS = {
  /** Largest magnitude accepted for any float field of a FishingState: metres, newtons, m/s. */
  maxAbs: 1e6,
  /** Largest float offset accepted (float_dy, float_dx), metres, and largest float_tilt. */
  maxFloatOffset: 100,
  /**
   * Largest rod tip deflection accepted (tip_dy), metres: twice game-data's methods.bottom.maxTipDeflectM
   * (0.3 m, so 0.6 m), never below 0.05 m. The server's data never goes past maxTipDeflectM; the
   * factor two leaves room for float32 rounding and for a client whose game-data is a little behind
   * the server's, so a slightly deeper pull does not end the connection, while an absurd value
   * still cannot bend the rod into the ground.
   */
  maxTipDy: Math.max(0.05, 2 * (typeof maxTipDeflectM === 'number' && Number.isFinite(maxTipDeflectM) ? maxTipDeflectM : 0)),
} as const;

const sane = (value: number, max: number = FISHING_LIMITS.maxAbs): boolean => Number.isFinite(value) && Math.abs(value) <= max;

/** Why this state cannot be used, or null when it is fine. */
export function fishingStateProblem(state: FishingState): string | null {
  const fields: Array<[string, number]> = [
    ['float_x', state.floatX],
    ['float_z', state.floatZ],
    ['drag_n', state.dragN],
    ['fish_x', state.fishX],
    ['fish_z', state.fishZ],
    ['tension_n', state.tensionN],
    ['break_n', state.breakN],
    ['line_out_m', state.lineOutM],
    ['spool_capacity_m', state.spoolCapacityM],
    ['slip_speed_ms', state.slipSpeedMs],
    ['reel_speed_ms', state.reelSpeedMs],
  ];
  for (const [name, value] of fields) {
    if (!sane(value)) return `${name} is ${value}`;
  }
  const float: Array<[string, number]> = [
    ['float_dy', state.floatDy],
    ['float_dx', state.floatDx],
    ['float_tilt', state.floatTilt],
  ];
  for (const [name, value] of float) {
    if (!sane(value, FISHING_LIMITS.maxFloatOffset)) return `${name} is ${value}`;
  }
  if (!sane(state.tipDy, FISHING_LIMITS.maxTipDy)) return `tip_dy is ${state.tipDy}`;
  return null;
}
