import { describe, expect, it } from 'vitest';
import { cameraConfig } from './cameraConfig';
import { applyDrag, applyZoom, boomPosition, clearBoomDistance, createOrbit } from './orbit';

const target = { x: 10, y: 2, z: -4 };
const flat = () => 0;

describe('orbit input', () => {
  it('starts behind a character that faces the given way', () => {
    const orbit = createOrbit(1.1);
    const position = boomPosition({ x: 0, y: 0, z: 0 }, target, orbit.yaw, orbit.pitch, orbit.distance);
    // Behind: on the opposite side of the facing direction (sin, cos).
    const behind = (position.x - target.x) * Math.sin(1.1) + (position.z - target.z) * Math.cos(1.1);
    expect(behind).toBeLessThan(-5);
    expect(position.y).toBeGreaterThan(target.y);
  });

  it('turns with horizontal drag and tilts with vertical drag', () => {
    const orbit = createOrbit(0);
    applyDrag(orbit, 100, 0);
    expect(orbit.yaw).toBeCloseTo(100 * cameraConfig.dragSensitivity, 9);
    const pitch = orbit.pitch;
    applyDrag(orbit, 0, 40);
    expect(orbit.pitch).toBeGreaterThan(pitch);
  });

  it('keeps the pitch inside its limits', () => {
    const orbit = createOrbit(0);
    applyDrag(orbit, 0, 100000);
    expect(orbit.pitch).toBe(cameraConfig.maxPitch);
    applyDrag(orbit, 0, -100000);
    expect(orbit.pitch).toBe(cameraConfig.minPitch);
  });

  it('keeps the yaw bounded however long the player drags', () => {
    const orbit = createOrbit(0);
    for (let i = 0; i < 5000; i++) applyDrag(orbit, 37, 0);
    expect(Math.abs(orbit.yaw)).toBeLessThanOrEqual(Math.PI + 1e-9);
  });

  it('zooms within its limits', () => {
    const orbit = createOrbit(0);
    const start = orbit.distance;
    applyZoom(orbit, 100);
    expect(orbit.distance).toBeCloseTo(start * cameraConfig.zoomStep, 9);
    applyZoom(orbit, -100);
    expect(orbit.distance).toBeCloseTo(start, 9);
    for (let i = 0; i < 100; i++) applyZoom(orbit, 500);
    expect(orbit.distance).toBe(cameraConfig.maxDistanceM);
    for (let i = 0; i < 100; i++) applyZoom(orbit, -500);
    expect(orbit.distance).toBe(cameraConfig.minDistanceM);
    applyZoom(orbit, Number.NaN);
    expect(orbit.distance).toBe(cameraConfig.minDistanceM);
  });
});

describe('boomPosition', () => {
  it('is always `distance` away from the target', () => {
    for (const [yaw, pitch, distance] of [[0, 0.3, 6], [2, 1.2, 14], [-1.5, 0.05, 3]] as const) {
      const p = boomPosition({ x: 0, y: 0, z: 0 }, target, yaw, pitch, distance);
      expect(Math.hypot(p.x - target.x, p.y - target.y, p.z - target.z)).toBeCloseTo(distance, 9);
    }
  });
});

describe('clearBoomDistance', () => {
  it('leaves the boom alone over open ground', () => {
    expect(clearBoomDistance(target, 0, 0.3, 8, flat)).toBe(8);
  });

  it('shortens the boom in front of rising ground', () => {
    // A wall 4 m behind the target (the camera looks along +z, so it sits at smaller z).
    const wall = (_x: number, z: number) => (z < target.z - 4 ? 50 : 0);
    const distance = clearBoomDistance(target, 0, 0.3, 10, wall);
    const camera = boomPosition({ x: 0, y: 0, z: 0 }, target, 0, 0.3, distance);
    expect(camera.z).toBeGreaterThanOrEqual(target.z - 4);
    expect(camera.z).toBeLessThan(target.z - 3.5);
    expect(camera.y).toBeGreaterThanOrEqual(wall(camera.x, camera.z) + cameraConfig.clearanceM);
  });

  it('finds ground that only a point in the middle of the boom would hit', () => {
    const ridge = (_x: number, z: number) => (z < target.z - 2 && z > target.z - 3 ? 50 : 0);
    expect(clearBoomDistance(target, 0, 0.3, 10, ridge)).toBeLessThanOrEqual(cameraConfig.minDistanceM);
  });

  it('keeps the camera above the water when the target stands at its edge', () => {
    // Target low over the surface, camera pitched almost level: clearance decides.
    const low = { x: 0, y: 0.3, z: 0 };
    const distance = clearBoomDistance(low, 0, cameraConfig.minPitch, 10, flat);
    const camera = boomPosition({ x: 0, y: 0, z: 0 }, low, 0, cameraConfig.minPitch, distance);
    expect(camera.y).toBeGreaterThanOrEqual(cameraConfig.clearanceM - 1e-9);
  });

  it('never returns less than the minimum distance, and never more than wanted', () => {
    const everywhere = () => 100;
    expect(clearBoomDistance(target, 0, 0.3, 10, everywhere)).toBe(cameraConfig.minDistanceM);
    expect(clearBoomDistance(target, 0, 0.3, 1, everywhere)).toBe(1);
  });
});
