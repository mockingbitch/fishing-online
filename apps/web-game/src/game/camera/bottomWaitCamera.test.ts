import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { Scene } from '@babylonjs/core/scene';
import { afterAll, describe, expect, it } from 'vitest';
import { fishingConfig } from '../fishing/fishingConfig';
import { ThirdPersonCamera, type PointerSurface } from './thirdPersonCamera';

const engine = new NullEngine();
const scene = new Scene(engine);
afterAll(() => {
  scene.dispose();
  engine.dispose();
});

class Surface implements PointerSurface {
  private readonly listeners = new Map<string, ((event: Event) => void)[]>();
  addEventListener(type: string, listener: (event: Event) => void): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), listener]);
  }
  removeEventListener(type: string, listener: (event: Event) => void): void {
    this.listeners.set(type, (this.listeners.get(type) ?? []).filter((l) => l !== listener));
  }
  fire(type: string, init: Record<string, unknown>): void {
    const event = { type, button: 0, pointerId: 1, preventDefault() {}, ...init } as unknown as Event;
    for (const listener of this.listeners.get(type) ?? []) listener(event);
  }
}

const angle = (a: number, b: number) => Math.abs(Math.atan2(Math.sin(a - b), Math.cos(a - b)));

function run(camera: ThirdPersonCamera, seconds: number, resting: boolean, castYaw: number) {
  for (let t = 0; t < seconds; t += 1 / 60) {
    if (resting) camera.setBottomWait(castYaw, 0, 0, Math.sin(castYaw) * 2.6, Math.cos(castYaw) * 2.6);
    camera.update(1 / 60, 0, 0, 0);
  }
}

describe('"waiting on the bottom" camera', () => {
  it('turns to the side of the resting rod, then back to the cast direction when the rod no longer rests', () => {
    const camera = new ThirdPersonCamera(scene, new Surface(), () => 0);
    const castYaw = 0.4;
    camera.orbit.yaw = castYaw;
    run(camera, 4, true, castYaw);
    expect(angle(camera.orbit.yaw, castYaw - fishingConfig.bottom.waitView.yawOffsetRad)).toBeLessThan(0.02);
    expect(camera.bottomWait.blend).toBeGreaterThan(0.99);
    camera.clearBottomWait();
    expect(camera.bottomWait.returning).toBe(true);
    run(camera, 4, false, castYaw);
    expect(angle(camera.orbit.yaw, castYaw)).toBeLessThan(0.02);
    expect(camera.bottomWait.returning).toBe(false);
    expect(camera.bottomWait.blend).toBe(0);
    camera.dispose();
  });

  it('in first person looks along the cast while the rod rests (the rod lies ahead), not to the side', () => {
    const camera = new ThirdPersonCamera(scene, new Surface(), () => 0);
    const castYaw = -0.3;
    camera.orbit.yaw = castYaw;
    run(camera, 3, true, castYaw);
    expect(angle(camera.orbit.yaw, castYaw)).toBeGreaterThan(1);
    expect(camera.toggleView()).toBe('first');
    run(camera, 3, true, castYaw);
    expect(angle(camera.orbit.yaw, castYaw)).toBeLessThan(0.02);
    camera.dispose();
  });

  it('leaves the camera where the player turned it', () => {
    const surface = new Surface();
    const camera = new ThirdPersonCamera(scene, surface, () => 0);
    camera.orbit.yaw = 0;
    run(camera, 1, true, 0);
    surface.fire('pointerdown', { clientX: 100, clientY: 100 });
    surface.fire('pointermove', { clientX: 200, clientY: 100 });
    surface.fire('pointerup', { clientX: 200, clientY: 100 });
    expect(camera.bottomWait.taken).toBe(true);
    const turned = camera.orbit.yaw;
    run(camera, 2, true, 0);
    expect(camera.orbit.yaw).toBeCloseTo(turned, 9);
    camera.clearBottomWait();
    run(camera, 2, false, 0);
    expect(camera.orbit.yaw).toBeCloseTo(turned, 9);
    expect(camera.bottomWait.returning).toBe(false);
    camera.dispose();
  });
});
