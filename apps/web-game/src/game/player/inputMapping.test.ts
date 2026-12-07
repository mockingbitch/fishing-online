import { describe, expect, it } from 'vitest';
import { mapInput, noKeys, yawToDirection, type MoveKeys } from './inputMapping';

const keys = (held: Partial<MoveKeys>): MoveKeys => ({ ...noKeys(), ...held });

describe('mapInput', () => {
  it('moves along the camera direction when forward is held', () => {
    const input = mapInput(keys({ forward: true }), 0, 1.2);
    expect(input.dirX).toBeCloseTo(0, 6);
    expect(input.dirZ).toBeCloseTo(1, 6);
    expect(input.yaw).toBeCloseTo(0, 6);
  });

  it('strafes to the right-hand side of the camera', () => {
    // Camera looks along +z: its right is +x.
    const right = mapInput(keys({ right: true }), 0, 0);
    expect(right.dirX).toBeCloseTo(1, 6);
    expect(right.dirZ).toBeCloseTo(0, 6);
    // Camera looks along +x: its right is -z.
    const turned = mapInput(keys({ right: true }), Math.PI / 2, 0);
    expect(turned.dirX).toBeCloseTo(0, 6);
    expect(turned.dirZ).toBeCloseTo(-1, 6);
    const left = mapInput(keys({ left: true }), Math.PI / 2, 0);
    expect(left.dirZ).toBeCloseTo(1, 6);
  });

  it('follows the camera as it turns', () => {
    for (const cameraYaw of [-2.5, -0.7, 0.3, 1.9, 3.1]) {
      const input = mapInput(keys({ forward: true }), cameraYaw, 0);
      const facing = yawToDirection(cameraYaw);
      expect(input.dirX).toBeCloseTo(facing.x, 6);
      expect(input.dirZ).toBeCloseTo(facing.z, 6);
      const back = mapInput(keys({ back: true }), cameraYaw, 0);
      expect(back.dirX).toBeCloseTo(-facing.x, 6);
      expect(back.dirZ).toBeCloseTo(-facing.z, 6);
    }
  });

  it('keeps diagonals at length 1', () => {
    const input = mapInput(keys({ forward: true, right: true }), 0.4, 0);
    expect(Math.hypot(input.dirX, input.dirZ)).toBeCloseTo(1, 6);
  });

  it('faces the direction of movement', () => {
    const input = mapInput(keys({ back: true, left: true }), 0.9, 0);
    const facing = yawToDirection(input.yaw);
    expect(facing.x).toBeCloseTo(input.dirX, 6);
    expect(facing.z).toBeCloseTo(input.dirZ, 6);
  });

  it('stands still and keeps its facing when no key or opposite keys are held', () => {
    for (const held of [{}, { forward: true, back: true }, { left: true, right: true }, { run: true }]) {
      expect(mapInput(keys(held), 0.5, 1.25)).toEqual({ dirX: 0, dirZ: 0, run: false, yaw: Math.fround(1.25) });
    }
  });

  it('passes run through only while moving', () => {
    expect(mapInput(keys({ forward: true, run: true }), 0, 0).run).toBe(true);
    expect(mapInput(keys({ forward: true }), 0, 0).run).toBe(false);
  });

  it('produces values that survive the float32 wire format unchanged', () => {
    const input = mapInput(keys({ forward: true, right: true }), 1.2345, 0);
    expect(Math.fround(input.dirX)).toBe(input.dirX);
    expect(Math.fround(input.dirZ)).toBe(input.dirZ);
    expect(Math.fround(input.yaw)).toBe(input.yaw);
  });
});
