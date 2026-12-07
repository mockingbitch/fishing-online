import fishingFile from '@ufj/game-data/fishing';
import type { SignKind } from './signIntake';

/** How far away the server still sends a sign to a player (fishing.json, fishAi.signs.viewM). */
export const SIGN_VIEW_M: number = fishingFile.fishAi.signs.viewM;
/** How far from the player's own float on the water the server also sends a sign (fishAi.signs.floatViewM). */
export const SIGN_FLOAT_VIEW_M: number = fishingFile.fishAi.signs.floatViewM;

/**
 * Beyond this distance from the listener a sign is not played. It follows rule G1 of
 * docs/content/fish-ai/phase-3-fish-ai.md: the server sends a sign within `viewM` of the
 * player, or within `floatViewM` of their own float while it is on the water. A sign
 * next to a float cast further than `viewM` is therefore at most
 * (distance to the float + floatViewM) away, and must still be heard.
 *
 * @param ownFloatM distance from the listener to their own float on the water, or null
 *                  when there is none (not fishing, or the float is still flying)
 */
export function signSilentBeyondM(ownFloatM: number | null): number {
  if (ownFloatM === null || !Number.isFinite(ownFloatM)) return SIGN_VIEW_M;
  return Math.max(SIGN_VIEW_M, ownFloatM + SIGN_FLOAT_VIEW_M);
}

export const signAudioConfig = {
  /** Gain of each kind at intensity 1 right next to the listener. All of them are quiet: they are hints, not alarms. */
  baseGain: { dimples: 0.05, bubbles: 0.06, swirl: 0.09 } as Record<SignKind, number>,
  /** Distance at which a sign is at half its gain. */
  halfGainM: 9,
  /** A sign this far to one side is fully in that ear. */
  fullPanM: 12,
} as const;

export interface SignSound {
  /** 0 means: do not play. */
  gain: number;
  /** -1 left .. 1 right. */
  pan: number;
}

/**
 * How loud and where in the stereo field a sign sounds for a listener standing at
 * the player's position and looking where the camera looks.
 *
 * @param dx, dz    from the listener to the sign, metres
 * @param cameraYaw direction the camera looks on the ground plane (0 looks along +z, growing towards +x)
 * @param ownFloatM distance from the listener to their own float on the water, or null (see signSilentBeyondM)
 */
export function signSound(
  kind: SignKind,
  intensity: number,
  dx: number,
  dz: number,
  cameraYaw: number,
  ownFloatM: number | null,
  out: SignSound,
): SignSound {
  const c = signAudioConfig;
  const distance = Math.hypot(dx, dz);
  out.gain = 0;
  out.pan = 0;
  if (!Number.isFinite(distance) || !Number.isFinite(cameraYaw) || !Number.isFinite(intensity) || distance > signSilentBeyondM(ownFloatM)) return out;
  const level = Math.min(1, Math.max(0, intensity));
  // Inverse-square beyond the half-gain distance, flat close by.
  const attenuation = 1 / (1 + (distance / c.halfGainM) ** 2);
  out.gain = c.baseGain[kind] * (0.35 + 0.65 * level) * attenuation;
  // The camera's right-hand side on the ground plane is (cos yaw, -sin yaw).
  const right = dx * Math.cos(cameraYaw) - dz * Math.sin(cameraYaw);
  out.pan = Math.min(1, Math.max(-1, right / c.fullPanM));
  return out;
}
