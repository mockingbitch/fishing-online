/**
 * Reference movement step for a player on the shore band.
 *
 * The server (Go) is authoritative and implements the same rule; the client
 * uses this module to predict its own movement. Both must produce the same
 * positions for the same inputs: testdata/movement-vectors.json pins that.
 *
 * All arithmetic is in double precision.
 */
import { isWalkable } from './validate.mjs';

/** @typedef {{ x: number, z: number, yaw: number, moving: boolean, running: boolean }} MoveState */
/** @typedef {{ dirX: number, dirZ: number, run: boolean, yaw: number }} MoveInput */

/** Wraps an angle to [-PI, PI). Non-finite input gives 0. */
export function wrapYaw(yaw) {
  if (!Number.isFinite(yaw)) return 0;
  const tau = Math.PI * 2;
  let wrapped = (yaw + Math.PI) % tau;
  if (wrapped < 0) wrapped += tau;
  return wrapped - Math.PI;
}

/** Clamps a direction to length <= 1. Non-finite components give a zero vector. */
export function clampDirection(dirX, dirZ) {
  if (!Number.isFinite(dirX) || !Number.isFinite(dirZ)) return { dirX: 0, dirZ: 0 };
  const length = Math.sqrt(dirX * dirX + dirZ * dirZ);
  if (length > 1) return { dirX: dirX / length, dirZ: dirZ / length };
  return { dirX, dirZ };
}

/**
 * Applies one input for one tick.
 *
 * 1. Clamp the direction to length <= 1.
 * 2. Step = direction * speed * dt, where speed is the run or walk speed.
 * 3. Take the full step if it ends on walkable ground; otherwise the x part
 *    alone; otherwise the z part alone; otherwise stay. This slides the
 *    player along the shoreline and the outer edge instead of sticking.
 * 4. yaw is taken from the input (wrapped); it never affects the position.
 *
 * @param {MoveState} state
 * @param {MoveInput} input
 * @param {{ world: object, movement: { walkSpeedMs: number, runSpeedMs: number } }} zone
 * @param {number} dt seconds, one server tick
 * @returns {MoveState} a new state
 */
export function stepMovement(state, input, zone, dt) {
  const { dirX, dirZ } = clampDirection(input.dirX, input.dirZ);
  const run = input.run === true;
  const speed = run ? zone.movement.runSpeedMs : zone.movement.walkSpeedMs;
  const stepX = dirX * speed * dt;
  const stepZ = dirZ * speed * dt;

  let x = state.x;
  let z = state.z;
  if (stepX !== 0 || stepZ !== 0) {
    if (isWalkable(zone.world, state.x + stepX, state.z + stepZ)) {
      x = state.x + stepX;
      z = state.z + stepZ;
    } else if (stepX !== 0 && isWalkable(zone.world, state.x + stepX, state.z)) {
      x = state.x + stepX;
    } else if (stepZ !== 0 && isWalkable(zone.world, state.x, state.z + stepZ)) {
      z = state.z + stepZ;
    }
  }
  const moving = x !== state.x || z !== state.z;
  return { x, z, yaw: wrapYaw(input.yaw), moving, running: moving && run };
}
