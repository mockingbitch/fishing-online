import type { MoveInput } from '@ufj/game-data/movement';

/** Which movement keys are held. Opposite keys cancel. */
export interface MoveKeys {
  forward: boolean;
  back: boolean;
  left: boolean;
  right: boolean;
  run: boolean;
}

export function noKeys(): MoveKeys {
  return { forward: false, back: false, left: false, right: false, run: false };
}

/** Yaw convention shared with the mannequin and the camera: 0 faces +z, positive turns towards +x. */
export function yawToDirection(yaw: number): { x: number; z: number } {
  return { x: Math.sin(yaw), z: Math.cos(yaw) };
}

/**
 * Turns held keys into one movement input, relative to where the camera looks.
 *
 * The result is rounded to float32 because that is what PlayerMove carries: predicting
 * with exactly the numbers the server receives keeps the two simulations in step.
 *
 * @param cameraYaw   direction the camera looks on the ground plane
 * @param currentYaw  the character's facing; kept when there is no movement
 */
export function mapInput(keys: MoveKeys, cameraYaw: number, currentYaw: number): MoveInput {
  const forward = (keys.forward ? 1 : 0) - (keys.back ? 1 : 0);
  const strafe = (keys.right ? 1 : 0) - (keys.left ? 1 : 0);
  if (forward === 0 && strafe === 0) {
    return { dirX: 0, dirZ: 0, run: false, yaw: Math.fround(currentYaw) };
  }
  const sin = Math.sin(cameraYaw);
  const cos = Math.cos(cameraYaw);
  // Camera forward is (sin, cos); its right-hand side is (cos, -sin).
  let dirX = sin * forward + cos * strafe;
  let dirZ = cos * forward - sin * strafe;
  const length = Math.hypot(dirX, dirZ);
  dirX /= length;
  dirZ /= length;
  return {
    dirX: Math.fround(dirX),
    dirZ: Math.fround(dirZ),
    run: keys.run,
    yaw: Math.fround(Math.atan2(dirX, dirZ)),
  };
}
