import { cameraConfig } from './cameraConfig';

/** Orbit of the third-person camera around its target. */
export interface OrbitState {
  /** Direction the camera looks on the ground plane; 0 looks along +z. Same convention as the character's yaw. */
  yaw: number;
  /** Elevation of the camera above the target, radians. */
  pitch: number;
  /** Boom length the player asked for. */
  distance: number;
}

export interface Vec3Like {
  x: number;
  y: number;
  z: number;
}

const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value));

export function createOrbit(yaw = 0): OrbitState {
  return { yaw, pitch: cameraConfig.initialPitch, distance: cameraConfig.initialDistanceM };
}

/** Mouse drag: right turns the view right, down tilts the camera up over the character. */
export function applyDrag(orbit: OrbitState, dxPixels: number, dyPixels: number): void {
  orbit.yaw += dxPixels * cameraConfig.dragSensitivity;
  // Keep yaw bounded so it never loses precision after a long session.
  if (orbit.yaw > Math.PI) orbit.yaw -= Math.PI * 2;
  else if (orbit.yaw < -Math.PI) orbit.yaw += Math.PI * 2;
  orbit.pitch = clamp(orbit.pitch + dyPixels * cameraConfig.dragSensitivity, cameraConfig.minPitch, cameraConfig.maxPitch);
}

/** Mouse wheel: positive deltaY (scrolling down) zooms out. */
export function applyZoom(orbit: OrbitState, deltaY: number): void {
  if (!Number.isFinite(deltaY)) return;
  const notches = clamp(deltaY / 100, -5, 5);
  orbit.distance = clamp(orbit.distance * cameraConfig.zoomStep ** notches, cameraConfig.minDistanceM, cameraConfig.maxDistanceM);
}

/** Camera position for a boom of `distance` behind and above `target`. */
export function boomPosition(out: Vec3Like, target: Vec3Like, yaw: number, pitch: number, distance: number): Vec3Like {
  const horizontal = Math.cos(pitch) * distance;
  out.x = target.x - Math.sin(yaw) * horizontal;
  out.y = target.y + Math.sin(pitch) * distance;
  out.z = target.z - Math.cos(yaw) * horizontal;
  return out;
}

const probe: Vec3Like = { x: 0, y: 0, z: 0 };

/**
 * Longest boom, up to `wanted`, that keeps the whole line from the target to the
 * camera at least `clearance` above the surface (ground or water, whichever is higher).
 * Shortening the boom pulls the camera in front of a hill instead of through it.
 *
 * @param surfaceAt height of the surface the camera must stay above
 */
export function clearBoomDistance(
  target: Vec3Like,
  yaw: number,
  pitch: number,
  wanted: number,
  surfaceAt: (x: number, z: number) => number,
): number {
  const { boomSamples, clearanceM, minDistanceM } = cameraConfig;
  const blocked = (distance: number) => {
    boomPosition(probe, target, yaw, pitch, distance);
    return probe.y < surfaceAt(probe.x, probe.z) + clearanceM;
  };
  let clear = 0;
  for (let i = 1; i <= boomSamples; i++) {
    const distance = (wanted * i) / boomSamples;
    if (!blocked(distance)) {
      clear = distance;
      continue;
    }
    // Narrow down where between the last clear sample and this one the ground starts.
    let low = clear;
    let high = distance;
    for (let step = 0; step < 6; step++) {
      const mid = (low + high) / 2;
      if (blocked(mid)) high = mid;
      else low = mid;
    }
    return Math.max(Math.min(minDistanceM, wanted), low);
  }
  return wanted;
}

export interface FightFramingConfig {
  targetShare: number;
  maxShiftM: number;
  sideAngle: number;
  distanceBaseM: number;
  distancePerM: number;
}

export interface FightFraming {
  /** Direction the camera should look on the ground plane. */
  yaw: number;
  /** How far the look-at point moves from the character towards the fish, on each axis. */
  shiftX: number;
  shiftZ: number;
  /** Boom length that keeps the character, the rod and the fish in view. */
  distance: number;
}

/**
 * Where the fight camera wants to be: behind the character, a little to one side of
 * the line to the fish, looking at a point part of the way out, and further back the
 * further the fish is. Positions only; no fishing state is involved.
 */
export function fightFraming(out: FightFraming, playerX: number, playerZ: number, fishX: number, fishZ: number, config: FightFramingConfig): FightFraming {
  const dx = fishX - playerX;
  const dz = fishZ - playerZ;
  const distance = Math.hypot(dx, dz);
  const usable = Number.isFinite(distance) && distance > 1e-6;
  const shift = usable ? Math.min(distance * config.targetShare, config.maxShiftM) : 0;
  out.yaw = usable ? Math.atan2(dx, dz) + config.sideAngle : Number.NaN;
  out.shiftX = usable ? (dx / distance) * shift : 0;
  out.shiftZ = usable ? (dz / distance) * shift : 0;
  out.distance = clamp(config.distanceBaseM + config.distancePerM * (usable ? distance : 0), cameraConfig.minDistanceM, cameraConfig.maxDistanceM);
  return out;
}
