import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { Frustum } from '@babylonjs/core/Maths/math.frustum';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { Scene } from '@babylonjs/core/scene';
import { afterAll, describe, expect, it } from 'vitest';
import { cameraConfig } from './cameraConfig';
import { fightLook, type FightLookConfig } from './firstPerson';
import { ThirdPersonCamera, type PointerSurface } from './thirdPersonCamera';

const config: FightLookConfig = {
  ...cameraConfig.firstPerson.fight,
  baseFovRad: cameraConfig.fovRadians,
  minPitch: cameraConfig.firstPerson.minPitch,
  maxPitch: cameraConfig.firstPerson.maxPitch,
};

/** Angle above the horizon seen from the eye looking along +z. */
const up = (eye: { y: number; z: number }, point: { y: number; z: number }) => Math.atan2(point.y - eye.y, point.z - eye.z);

describe('first-person fight framing', () => {
  const eye = { x: 0, y: 1.6, z: 0 };
  // A raised rod: its tip 2.2 m ahead of and 1.8 m above the eye (about 39 degrees up).
  const tipStraight = { x: 0.3, y: 3.4, z: 2.2 };

  it('puts the unbent tip under the top edge and the line entry above the bottom share, far fish', () => {
    const entry = { x: 0, y: -0.4, z: 26 };
    const tipBent = { x: 0.3, y: 3.4, z: 3.4 };
    const look = fightLook({ pitch: 0, fov: 0 }, eye, 0, tipStraight, tipBent, entry, config);
    const top = look.fov / 2 - look.pitch;
    const bottom = -look.fov / 2 - look.pitch;
    expect(look.fov).toBeGreaterThanOrEqual(cameraConfig.fovRadians);
    expect(look.fov).toBeLessThanOrEqual(config.maxFovRad);
    expect(up(eye, tipStraight) + config.topMarginRad).toBeLessThanOrEqual(top + 1e-9);
    expect(up(eye, entry)).toBeGreaterThanOrEqual(bottom + config.bottomShare * look.fov - 1e-9);
    // Looking up at the rod, not down at the bank.
    expect(look.pitch).toBeLessThan(0);
  });

  it('keeps the normal field of view when everything fits in it', () => {
    const low = { x: 0.3, y: 2.2, z: 2.5 };
    const look = fightLook({ pitch: 0, fov: 0 }, eye, 0, low, low, { x: 0, y: 1.2, z: 30 }, config);
    expect(look.fov).toBe(cameraConfig.fovRadians);
  });

  it('a close fish: the bent tip stays in even when the entry point cannot keep its share', () => {
    const entry = { x: 0, y: -0.4, z: 2 };
    const tipBent = { x: 0.3, y: 2.6, z: 2.6 };
    const look = fightLook({ pitch: 0, fov: 0 }, eye, 0, tipStraight, tipBent, entry, config);
    expect(look.fov).toBeCloseTo(config.maxFovRad);
    expect(up(eye, tipBent) + config.topMarginRad).toBeLessThanOrEqual(look.fov / 2 - look.pitch + 1e-9);
  });

  it('gives finite numbers for a degenerate rod', () => {
    const look = fightLook({ pitch: 0, fov: 0 }, eye, 0, eye, eye, eye, config);
    expect(Number.isFinite(look.pitch)).toBe(true);
    expect(Number.isFinite(look.fov)).toBe(true);
  });
});

const engine = new NullEngine();
const scene = new Scene(engine);
afterAll(() => {
  scene.dispose();
  engine.dispose();
});

const surface: PointerSurface = { addEventListener() {}, removeEventListener() {} };

describe('first-person camera in a fight', () => {
  // Character at the origin facing +z, fish 20 m out, rod raised over the right hand.
  const rod = { tip: { x: 0.6, y: 3.2, z: 3.0 }, tipStraight: { x: 0.5, y: 3.5, z: 2.3 }, lineEnd: { x: 0, y: -0.3, z: 20 } };
  const inView = (camera: ThirdPersonCamera, p: { x: number; y: number; z: number }) => {
    const c = camera.camera;
    c.getViewMatrix(true);
    const planes = Frustum.GetPlanes(c.getViewMatrix().multiply(c.getProjectionMatrix(true)));
    return Frustum.IsPointInFrustum(new Vector3(p.x, p.y, p.z), planes);
  };

  it('brings the rod tip and the line entry into view, then returns to the player pitch afterwards', () => {
    const camera = new ThirdPersonCamera(scene, surface, () => -0.3);
    camera.orbit.yaw = 0;
    camera.toggleView();
    for (let t = 0; t < 0.5; t += 1 / 60) camera.update(1 / 60, 0, 0, 0, 0);
    const idlePitch = camera.shownFirstPersonPitch;
    expect(idlePitch).toBeCloseTo(cameraConfig.firstPerson.initialPitch);
    expect(inView(camera, rod.tip)).toBe(false);
    for (let t = 0; t < 4; t += 1 / 60) {
      camera.setFight(rod.lineEnd.x, rod.lineEnd.z, 0.5, rod);
      camera.update(1 / 60, 0, 0, 0, 0);
    }
    expect(inView(camera, rod.tip)).toBe(true);
    expect(inView(camera, rod.tipStraight)).toBe(true);
    expect(inView(camera, rod.lineEnd)).toBe(true);
    camera.clearFight();
    for (let t = 0; t < 4; t += 1 / 60) camera.update(1 / 60, 0, 0, 0, 0);
    expect(camera.shownFirstPersonPitch).toBeCloseTo(idlePitch, 3);
    expect(camera.camera.fov).toBeCloseTo(cameraConfig.fovRadians, 3);
    camera.dispose();
  });

  it('third person keeps the normal field of view in a fight', () => {
    const camera = new ThirdPersonCamera(scene, surface, () => -0.3);
    for (let t = 0; t < 1; t += 1 / 60) {
      camera.setFight(rod.lineEnd.x, rod.lineEnd.z, 0.5, rod);
      camera.update(1 / 60, 0, 0, 0, 0);
    }
    expect(camera.camera.fov).toBe(cameraConfig.fovRadians);
    camera.dispose();
  });
});
