import { describe, expect, it } from 'vitest';
import { createRemotePose, RemoteSnapshotBuffer } from './snapshotBuffer';

const config = { capacityTicks: 30, maxExtrapolateTicks: 1, teleportM: 2 };
const state = (x: number, z: number, yaw = 0, more: Partial<{ moving: boolean; running: boolean; away: boolean }> = {}) => ({
  x,
  z,
  yaw,
  moving: false,
  running: false,
  away: false,
  ...more,
});

describe('RemoteSnapshotBuffer', () => {
  it('interpolates x and z linearly between the two states around the asked tick', () => {
    const buffer = new RemoteSnapshotBuffer(config);
    buffer.push(1, 10, state(0, 0));
    buffer.push(1, 11, state(1, -0.5));
    const pose = createRemotePose();
    expect(buffer.sample(1, 10.25, pose)).toBe(true);
    expect(pose.x).toBeCloseTo(0.25);
    expect(pose.z).toBeCloseTo(-0.125);
    expect(buffer.sample(2, 10.25, pose)).toBe(false);
  });

  it('bridges missing ticks between the states that did arrive', () => {
    const buffer = new RemoteSnapshotBuffer(config);
    buffer.push(1, 10, state(0, 0));
    buffer.push(1, 14, state(1.6, 0)); // ticks 11-13 lost
    buffer.push(1, 15, state(2, 0));
    const pose = createRemotePose();
    buffer.sample(1, 12, pose);
    expect(pose.x).toBeCloseTo(0.8);
    buffer.sample(1, 14.5, pose);
    expect(pose.x).toBeCloseTo(1.8);
  });

  it('turns along the shorter way round, across ±π', () => {
    const buffer = new RemoteSnapshotBuffer(config);
    buffer.push(1, 10, state(0, 0, Math.PI - 0.1));
    buffer.push(1, 11, state(0, 0, -Math.PI + 0.1));
    const pose = createRemotePose();
    buffer.sample(1, 10.5, pose);
    // Halfway is ±π, not 0.
    expect(Math.abs(Math.abs(pose.yaw) - Math.PI)).toBeLessThan(1e-9);
    buffer.sample(1, 10.25, pose);
    expect(pose.yaw).toBeCloseTo(Math.PI - 0.05);
    buffer.sample(1, 10.75, pose);
    expect(pose.yaw).toBeCloseTo(-Math.PI + 0.05);
  });

  it('does not slide across a jump of more than 2 m: holds the old place, then shows the new one', () => {
    const buffer = new RemoteSnapshotBuffer(config);
    buffer.push(1, 10, state(0, 0));
    buffer.push(1, 11, state(5, 0));
    const pose = createRemotePose();
    buffer.sample(1, 10.9, pose);
    expect(pose.x).toBe(0);
    buffer.sample(1, 11, pose);
    expect(pose.x).toBe(5);
    // And no extrapolation from a jump.
    buffer.sample(1, 12, pose);
    expect(pose.x).toBe(5);
  });

  it('carries motion on for at most one tick past the newest state, then holds', () => {
    const buffer = new RemoteSnapshotBuffer(config);
    buffer.push(1, 10, state(0, 0, 0));
    buffer.push(1, 11, state(0.2, 0, 0.1));
    const pose = createRemotePose();
    buffer.sample(1, 11.5, pose);
    expect(pose.x).toBeCloseTo(0.3);
    expect(pose.yaw).toBeCloseTo(0.15);
    buffer.sample(1, 20, pose);
    expect(pose.x).toBeCloseTo(0.4);
    expect(pose.yaw).toBeCloseTo(0.2);
  });

  it('shows the oldest state before it, and a lone state as it is', () => {
    const buffer = new RemoteSnapshotBuffer(config);
    buffer.push(1, 10, state(3, 4));
    const pose = createRemotePose();
    buffer.sample(1, 50, pose);
    expect(pose).toMatchObject({ x: 3, z: 4 });
    buffer.push(1, 11, state(3.1, 4));
    buffer.sample(1, 2, pose);
    expect(pose).toMatchObject({ x: 3, z: 4 });
  });

  it('keeps about a second of history and ignores states that are not newer', () => {
    const buffer = new RemoteSnapshotBuffer(config);
    for (let tick = 1; tick <= 100; tick++) buffer.push(1, tick, state(tick * 0.01, 0));
    buffer.push(1, 50, state(99, 99));
    const pose = createRemotePose();
    buffer.sample(1, 0, pose);
    // Older than about 30 ticks is gone: the oldest kept is near tick 70.
    expect(pose.x).toBeGreaterThanOrEqual(0.69);
    expect(buffer.newestTick(1)).toBe(100);
    buffer.sample(1, 99.5, pose);
    expect(pose.x).toBeCloseTo(0.995);
  });

  it('switches the away and moving flags with the states, and forgets a player on remove', () => {
    const buffer = new RemoteSnapshotBuffer(config);
    buffer.push(1, 10, state(0, 0, 0, { moving: true }));
    buffer.push(1, 11, state(0.1, 0, 0, { moving: false, away: true }));
    const pose = createRemotePose();
    buffer.sample(1, 10.5, pose);
    expect(pose.moving).toBe(true);
    expect(pose.away).toBe(true);
    buffer.remove(1);
    expect(buffer.sample(1, 10.5, pose)).toBe(false);
  });

  it('ignores non-finite states', () => {
    const buffer = new RemoteSnapshotBuffer(config);
    buffer.push(1, 10, state(Number.NaN, 0));
    expect(buffer.has(1)).toBe(false);
  });
});
