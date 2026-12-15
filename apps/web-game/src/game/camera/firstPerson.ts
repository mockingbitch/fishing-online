import { cameraConfig } from './cameraConfig';
import type { OrbitState, Vec3Like } from './orbit';

/** Which view the main camera shows. */
export type ViewMode = 'third' | 'first';

/**
 * First-person look state. The direction on the ground plane is the orbit's yaw, so
 * movement and the cast follow the view in both modes; only the pitch is separate,
 * so switching back finds the third-person tilt where it was left.
 */
export interface FirstPersonState {
  mode: ViewMode;
  /** Look pitch, radians, positive looks down. */
  pitch: number;
  /** Wheel travel towards the character collected at the closest third-person zoom. */
  wheelIn: number;
}

const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value));

const wrap = (yaw: number) => (yaw > Math.PI ? yaw - Math.PI * 2 : yaw < -Math.PI ? yaw + Math.PI * 2 : yaw);

export function createFirstPerson(): FirstPersonState {
  return { mode: 'third', pitch: cameraConfig.firstPerson.initialPitch, wheelIn: 0 };
}

/** V: the other view. Entering first person starts level-ish, not at the orbit's tilt. */
export function toggleView(view: FirstPersonState): ViewMode {
  view.mode = view.mode === 'first' ? 'third' : 'first';
  view.wheelIn = 0;
  if (view.mode === 'first') view.pitch = cameraConfig.firstPerson.initialPitch;
  return view.mode;
}

/** Mouse drag in first person: right turns right, down looks down (the same hand as the orbit). */
export function applyLookDrag(view: FirstPersonState, orbit: OrbitState, dxPixels: number, dyPixels: number): void {
  orbit.yaw = wrap(orbit.yaw + dxPixels * cameraConfig.dragSensitivity);
  view.pitch = clamp(view.pitch + dyPixels * cameraConfig.dragSensitivity, cameraConfig.firstPerson.minPitch, cameraConfig.firstPerson.maxPitch);
}

export type WheelOutcome = 'zoom' | 'enter-first' | 'leave-first' | 'none';

/**
 * What a wheel step means for the view. In third person it zooms, except that scrolling
 * further in at the closest zoom, by `enterWheelDelta` in total, enters first person.
 * In first person scrolling out returns to third person at the closest zoom; scrolling
 * in does nothing. Positive deltaY scrolls out. Updates `view` and `orbit` accordingly;
 * for 'zoom' the caller applies the zoom itself.
 */
export function wheelStep(view: FirstPersonState, orbit: OrbitState, deltaY: number): WheelOutcome {
  if (!Number.isFinite(deltaY) || deltaY === 0) return 'none';
  const { minDistanceM } = cameraConfig;
  if (view.mode === 'first') {
    if (deltaY < 0) return 'none';
    view.mode = 'third';
    view.wheelIn = 0;
    orbit.distance = minDistanceM;
    return 'leave-first';
  }
  if (deltaY > 0 || orbit.distance > minDistanceM + 1e-6) {
    view.wheelIn = 0;
    return 'zoom';
  }
  view.wheelIn += -deltaY;
  if (view.wheelIn < cameraConfig.firstPerson.enterWheelDelta) return 'none';
  view.mode = 'first';
  view.wheelIn = 0;
  view.pitch = cameraConfig.firstPerson.initialPitch;
  return 'enter-first';
}

/**
 * The eye: at head height above the feet, a little ahead of the head along the way the
 * character faces, and never closer to the ground or water than the camera clearance.
 */
export function firstPersonEye(
  out: Vec3Like,
  feetX: number,
  feetY: number,
  feetZ: number,
  facing: number,
  surfaceAt: (x: number, z: number) => number,
): Vec3Like {
  const { eyeHeightM, eyeForwardM } = cameraConfig.firstPerson;
  const usable = Number.isFinite(facing);
  out.x = feetX + (usable ? Math.sin(facing) * eyeForwardM : 0);
  out.z = feetZ + (usable ? Math.cos(facing) * eyeForwardM : 0);
  out.y = Math.max(feetY + eyeHeightM, surfaceAt(out.x, out.z) + cameraConfig.clearanceM);
  return out;
}

/** A point straight ahead of the eye along yaw and pitch (positive pitch looks down). */
export function lookTarget(out: Vec3Like, eye: Vec3Like, yaw: number, pitch: number, distance: number = cameraConfig.firstPerson.lookDistanceM): Vec3Like {
  const horizontal = Math.cos(pitch) * distance;
  out.x = eye.x + Math.sin(yaw) * horizontal;
  out.y = eye.y - Math.sin(pitch) * distance;
  out.z = eye.z + Math.cos(yaw) * horizontal;
  return out;
}

/** Settings of fightLook; cameraConfig.firstPerson.fight plus the normal field of view. */
export interface FightLookConfig {
  topMarginRad: number;
  bottomShare: number;
  maxFovRad: number;
  baseFovRad: number;
  minPitch: number;
  maxPitch: number;
}

/** Pitch (positive looks down) and vertical field of view, radians. */
export interface FightLook {
  pitch: number;
  fov: number;
}

/** Points closer than this ahead of the eye count as this far ahead, so a point beside the eye has a finite angle. */
const MIN_DEPTH_M = 0.3;

/** Angle of a point above the horizon as a camera looking along `yaw` sees it (vertical plane of the view). */
function elevationSeen(eye: Vec3Like, yaw: number, point: Vec3Like): number {
  const depth = (point.x - eye.x) * Math.sin(yaw) + (point.z - eye.z) * Math.cos(yaw);
  return Math.atan2(point.y - eye.y, Math.max(MIN_DEPTH_M, depth));
}

/**
 * First-person framing of a fight: the rod's unbent tip under the top edge, and the point where the line
 * enters the water `bottomShare` of the picture above the bottom edge (clear of the tension bar), widening
 * the field of view up to `maxFovRad` to fit both. When they cannot both fit, the entry point keeps its
 * place unless that would push the bent tip out of the top; then the bent tip stays in and the entry
 * point sinks lower. Angles are spread linearly over the picture, close enough for margins.
 */
export function fightLook(
  out: FightLook,
  eye: Vec3Like,
  yaw: number,
  tipStraight: Vec3Like,
  tipBent: Vec3Like,
  entry: Vec3Like,
  config: FightLookConfig,
): FightLook {
  const straightTop = elevationSeen(eye, yaw, tipStraight) + config.topMarginRad;
  const bentTop = Math.min(straightTop, elevationSeen(eye, yaw, tipBent) + config.topMarginRad);
  const water = elevationSeen(eye, yaw, entry);
  const above = 1 - config.bottomShare;
  const wanted = (straightTop - water) / above;
  const fov = Math.min(config.maxFovRad, Math.max(config.baseFovRad, wanted));
  // Highest top edge that keeps the entry point at its share above the bottom edge.
  const entryTop = water + above * fov;
  // Room for both: midway between the tip's limit and the entry point's. Otherwise the entry point's
  // limit, unless the bent tip would leave the picture.
  const top = wanted <= fov ? (straightTop + entryTop) / 2 : Math.max(bentTop, entryTop);
  out.fov = fov;
  out.pitch = clamp(fov / 2 - top, config.minPitch, config.maxPitch);
  if (!Number.isFinite(out.pitch) || !Number.isFinite(out.fov)) {
    out.pitch = 0;
    out.fov = config.baseFovRad;
  }
  return out;
}

/** Direction from the player to the fish on the ground plane, NaN when they coincide. Same convention as yaw. */
export function bearingTo(playerX: number, playerZ: number, fishX: number, fishZ: number): number {
  const dx = fishX - playerX;
  const dz = fishZ - playerZ;
  const distance = Math.hypot(dx, dz);
  return Number.isFinite(distance) && distance > 1e-6 ? Math.atan2(dx, dz) : Number.NaN;
}

/**
 * Turns `yaw` part of the way to `target` for a frame of `frameSeconds` at `rate` (1/s),
 * by the shorter way round. Returns the new yaw within (-π, π]. A NaN target leaves it.
 */
export function easeYaw(yaw: number, target: number, rate: number, frameSeconds: number): number {
  if (!Number.isFinite(target)) return yaw;
  const tau = Math.PI * 2;
  let delta = (target - yaw + Math.PI) % tau;
  if (delta < 0) delta += tau;
  delta -= Math.PI;
  return wrap(yaw + delta * (1 - Math.exp(-rate * frameSeconds)));
}
