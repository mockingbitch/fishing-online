import { describe, expect, it } from 'vitest';
import { angleDelta, approach, computePose, restPose } from './walkCycle';

describe('computePose', () => {
  it('stands with straight legs and hanging arms when not moving', () => {
    const pose = computePose(restPose(), 1.3, 0, 0, 0);
    expect(pose.hipLeft).toBeCloseTo(0, 12);
    expect(pose.hipRight).toBeCloseTo(0, 12);
    expect(pose.kneeLeft).toBeCloseTo(0, 12);
    expect(pose.shoulderLeft).toBeCloseTo(0, 12);
    expect(pose.lean).toBe(0);
  });

  it('breathes a little while standing', () => {
    const a = computePose(restPose(), 0, 0, 0, 0.5).bob;
    const b = computePose(restPose(), 0, 0, 0, 1.4).bob;
    expect(a).not.toBe(b);
    expect(Math.abs(a)).toBeLessThan(0.01);
  });

  it('swings the legs against each other and the arms against the legs', () => {
    for (let phase = 0; phase < 6.28; phase += 0.3) {
      const pose = computePose(restPose(), phase, 1, 0, 0);
      expect(pose.hipLeft).toBeCloseTo(-pose.hipRight, 12);
      expect(pose.shoulderLeft).toBeCloseTo(-pose.shoulderRight, 12);
      expect(pose.shoulderLeft * pose.hipLeft).toBeLessThanOrEqual(0);
    }
  });

  it('bends a knee only while its leg swings forward', () => {
    // Left hip angle rises while cos(phase) > 0.
    const swinging = computePose(restPose(), 0, 1, 0, 0);
    expect(swinging.kneeLeft).toBeGreaterThan(0.5);
    expect(swinging.kneeRight).toBeLessThan(0.15);
    const other = computePose(restPose(), Math.PI, 1, 0, 0);
    expect(other.kneeRight).toBeGreaterThan(0.5);
    expect(other.kneeLeft).toBeLessThan(0.15);
  });

  it('repeats every full turn of the phase', () => {
    const a = computePose(restPose(), 0.7, 1, 0.5, 0);
    const b = computePose(restPose(), 0.7 + Math.PI * 2, 1, 0.5, 0);
    for (const key of Object.keys(a) as (keyof typeof a)[]) expect(a[key]).toBeCloseTo(b[key], 9);
  });

  it('runs with a longer stride, more bend and more lean than it walks', () => {
    const walk = computePose(restPose(), Math.PI / 2, 1, 0, 0);
    const run = computePose(restPose(), Math.PI / 2, 1, 1, 0);
    expect(run.hipLeft).toBeGreaterThan(walk.hipLeft * 1.5);
    expect(run.elbow).toBeGreaterThan(walk.elbow * 2);
    expect(run.lean).toBeGreaterThan(walk.lean * 2);
  });

  it('never lifts the hips above standing height', () => {
    for (let phase = 0; phase < 6.28; phase += 0.1) {
      expect(computePose(restPose(), phase, 1, 1, 0).bob).toBeLessThanOrEqual(1e-12);
    }
  });
});

describe('angle helpers', () => {
  it('finds the short way round', () => {
    expect(angleDelta(3, -3)).toBeCloseTo(2 * Math.PI - 6, 9);
    expect(angleDelta(-3, 3)).toBeCloseTo(6 - 2 * Math.PI, 9);
    expect(angleDelta(0.2, 0.5)).toBeCloseTo(0.3, 9);
  });

  it('approaches a target at the same pace whatever the frame rate', () => {
    let a = 0;
    let b = 0;
    for (let i = 0; i < 10; i++) a = approach(a, 1, 8, 1 / 30);
    for (let i = 0; i < 40; i++) b = approach(b, 1, 8, 1 / 120);
    expect(a).toBeCloseTo(b, 9);
    expect(a).toBeGreaterThan(0.9);
  });
});
