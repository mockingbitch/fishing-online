import { describe, expect, it } from 'vitest';
import { FixedTimestep } from './FixedTimestep';

const STEP = 1 / 60;
const MAX_FRAME = 0.25;

function countSteps(timestep: FixedTimestep, frameSeconds: number): number {
  let calls = 0;
  const reported = timestep.advance(frameSeconds, () => calls++);
  expect(reported).toBe(calls);
  return calls;
}

describe('FixedTimestep truncated time', () => {
  it('counts the time cut off long frames, and nothing else', () => {
    const timestep = new FixedTimestep(1 / 60, 0.25);
    const noop = () => {};
    timestep.advance(0.1, noop);
    timestep.advance(0.25, noop);
    expect(timestep.truncatedSeconds).toBe(0);
    timestep.advance(0.4, noop);
    timestep.advance(1, noop);
    expect(timestep.truncatedSeconds).toBeCloseTo(0.15 + 0.75, 12);
    timestep.advance(Number.NaN, noop);
    timestep.advance(-1, noop);
    timestep.advance(Infinity, noop);
    expect(timestep.truncatedSeconds).toBeCloseTo(0.9, 12);
  });
});

describe('FixedTimestep', () => {
  it('runs no step until a full step has accumulated', () => {
    const t = new FixedTimestep(STEP, MAX_FRAME);
    expect(countSteps(t, STEP * 0.4)).toBe(0);
    expect(countSteps(t, STEP * 0.4)).toBe(0);
    expect(countSteps(t, STEP * 0.4)).toBe(1);
    expect(t.alpha).toBeCloseTo(0.2, 9);
  });

  it('runs several steps for a slow frame and always passes the fixed step length', () => {
    const t = new FixedTimestep(STEP, MAX_FRAME);
    const seen: number[] = [];
    const steps = t.advance(STEP * 3.5, (dt) => seen.push(dt));
    expect(steps).toBe(3);
    expect(seen).toEqual([STEP, STEP, STEP]);
    expect(t.alpha).toBeCloseTo(0.5, 9);
  });

  it('runs one step per two frames on a 120 Hz display', () => {
    const t = new FixedTimestep(STEP, MAX_FRAME);
    let total = 0;
    for (let i = 0; i < 240; i++) total += countSteps(t, 1 / 120);
    expect(Math.abs(total - 120)).toBeLessThanOrEqual(1);
  });

  it('clamps a huge frame delta instead of spiralling', () => {
    const t = new FixedTimestep(STEP, MAX_FRAME);
    const steps = countSteps(t, 30); // tab was in the background for 30 s
    expect(steps).toBeLessThanOrEqual(Math.ceil(MAX_FRAME / STEP));
    expect(steps).toBeGreaterThanOrEqual(Math.floor(MAX_FRAME / STEP) - 1);
    expect(t.alpha).toBeLessThan(1);
    // The dropped time must not come back on the next frame.
    expect(countSteps(t, STEP)).toBeLessThanOrEqual(2);
  });

  it('ignores zero, negative and non-finite frame deltas', () => {
    const t = new FixedTimestep(STEP, MAX_FRAME);
    for (const bad of [0, -1, Number.NaN, Number.POSITIVE_INFINITY, Number.NEGATIVE_INFINITY]) {
      expect(countSteps(t, bad)).toBe(0);
    }
    expect(t.alpha).toBe(0);
  });

  it('does not drift: simulated time tracks real time over a long irregular run', () => {
    const t = new FixedTimestep(STEP, MAX_FRAME);
    // Deterministic jittery frame times between 4 ms and 30 ms.
    let seed = 12345;
    const nextFrame = () => {
      seed = (seed * 1664525 + 1013904223) >>> 0;
      return 0.004 + (seed / 2 ** 32) * 0.026;
    };
    let realTime = 0;
    let steps = 0;
    for (let i = 0; i < 200_000; i++) {
      const frame = nextFrame();
      realTime += frame;
      steps += countSteps(t, frame);
      expect(t.alpha).toBeGreaterThanOrEqual(0);
      expect(t.alpha).toBeLessThan(1);
    }
    const simulated = steps * STEP + t.alpha * STEP;
    // ~56 minutes of play; the two clocks must agree to well under a millisecond.
    expect(realTime).toBeGreaterThan(3000);
    expect(Math.abs(simulated - realTime)).toBeLessThan(1e-6);
    expect(Math.abs(steps - Math.floor(realTime / STEP))).toBeLessThanOrEqual(1);
  });

  it('clampFrame reports the simulated part of a frame', () => {
    const t = new FixedTimestep(STEP, MAX_FRAME);
    expect(t.clampFrame(0.01)).toBe(0.01);
    expect(t.clampFrame(MAX_FRAME)).toBe(MAX_FRAME);
    expect(t.clampFrame(60)).toBe(MAX_FRAME);
    for (const bad of [0, -1, Number.NaN, Number.POSITIVE_INFINITY, Number.NEGATIVE_INFINITY]) {
      expect(t.clampFrame(bad)).toBe(0);
    }
  });

  it('reset() drops leftover time', () => {
    const t = new FixedTimestep(STEP, MAX_FRAME);
    countSteps(t, STEP * 0.9);
    t.reset();
    expect(t.alpha).toBe(0);
    expect(countSteps(t, STEP * 0.9)).toBe(0);
  });

  it('rejects invalid configuration', () => {
    expect(() => new FixedTimestep(0, MAX_FRAME)).toThrow(RangeError);
    expect(() => new FixedTimestep(-STEP, MAX_FRAME)).toThrow(RangeError);
    expect(() => new FixedTimestep(Number.NaN, MAX_FRAME)).toThrow(RangeError);
    expect(() => new FixedTimestep(STEP, STEP / 2)).toThrow(RangeError);
    expect(() => new FixedTimestep(STEP, Number.POSITIVE_INFINITY)).toThrow(RangeError);
  });
});
