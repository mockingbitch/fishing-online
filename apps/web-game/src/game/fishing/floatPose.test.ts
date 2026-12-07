import { describe, expect, it } from 'vitest';
import { fishingConfig } from './fishingConfig';
import { crossedBelow, interpolateFloatPose, restFloatPose, snapshotAlpha, type FloatSample } from './floatPose';
import { ServerTickClock } from './serverClock';

const sample = (floatDy: number, floatDx = 0, floatTilt = 0): FloatSample => ({ floatDy, floatDx, floatTilt });
const pose = (previous: FloatSample | null, current: FloatSample, alpha: number) => ({ ...interpolateFloatPose(previous, current, alpha, restFloatPose()) });

describe('snapshotAlpha: one tick behind the newest state', () => {
  it('shows the earlier state when the newest arrives and reaches the newest one tick later', () => {
    expect(snapshotAlpha(10, 11, 11)).toBe(0);
    expect(snapshotAlpha(10, 11, 11.25)).toBeCloseTo(0.25, 12);
    expect(snapshotAlpha(10, 11, 11.5)).toBeCloseTo(0.5, 12);
    expect(snapshotAlpha(10, 11, 12)).toBe(1);
  });

  it('waits at the newest state when the next snapshot is late: it never runs on', () => {
    expect(snapshotAlpha(10, 11, 12.7)).toBe(1);
    expect(snapshotAlpha(10, 11, 500)).toBe(1);
    expect(snapshotAlpha(10, 11, Number.POSITIVE_INFINITY)).toBe(1);
  });

  it('holds the earlier state while the clock is still behind it', () => {
    expect(snapshotAlpha(10, 11, 10.2)).toBe(0);
    expect(snapshotAlpha(10, 11, -50)).toBe(0);
  });

  it('spreads the motion over the gap when a snapshot was missed', () => {
    // States of ticks 10 and 13: 11 and 12 never arrived. Drawing at tick 12 (clock 13) starts two thirds in.
    expect(snapshotAlpha(10, 13, 13)).toBeCloseTo(2 / 3, 12);
    expect(snapshotAlpha(10, 13, 13.5)).toBeCloseTo(2.5 / 3, 12);
    expect(snapshotAlpha(10, 13, 14)).toBe(1);
  });

  it('draws the newest state as it is when the two ticks are not in order or not numbers', () => {
    expect(snapshotAlpha(11, 11, 11.5)).toBe(1);
    expect(snapshotAlpha(12, 11, 11.5)).toBe(1);
    expect(snapshotAlpha(Number.NaN, 11, 11.5)).toBe(1);
    expect(snapshotAlpha(10, 11, Number.NaN)).toBe(1);
  });
});

describe('interpolateFloatPose', () => {
  it('is linear between two states in all three values', () => {
    const from = sample(0, 0, 0);
    const to = sample(-0.1, 0.4, 0.8);
    expect(pose(from, to, 0)).toEqual({ dy: 0, dx: 0, tilt: 0 });
    const mid = pose(from, to, 0.5);
    expect(mid.dy).toBeCloseTo(-0.05, 12);
    expect(mid.dx).toBeCloseTo(0.2, 12);
    expect(mid.tilt).toBeCloseTo(0.4, 12);
    expect(pose(from, to, 1)).toEqual({ dy: -0.1, dx: 0.4, tilt: 0.8 });
  });

  it('never draws a dip deeper than either state says', () => {
    const from = sample(-0.02);
    const to = sample(-0.14);
    for (let alpha = 0; alpha <= 1.0001; alpha += 0.05) {
      const dy = pose(from, to, Math.min(1, alpha)).dy;
      expect(dy).toBeLessThanOrEqual(-0.02 + 1e-12);
      expect(dy).toBeGreaterThanOrEqual(-0.14 - 1e-12);
    }
  });

  it('draws a lone state as it is, and keeps tilt inside 0..1', () => {
    expect(pose(null, sample(-0.07, 0.1, 0.3), 0.4)).toEqual({ dy: -0.07, dx: 0.1, tilt: 0.3 });
    expect(pose(sample(0, 0, 0), sample(0, 0, 9), 1).tilt).toBe(1);
    expect(pose(sample(0, 0, -4), sample(0, 0, -4), 0.5).tilt).toBe(0);
  });
});

describe('float drawn from snapshots on the tick clock', () => {
  /** Plays server states through the clock and the two functions, as the session does, at a given frame rate. */
  function play(states: Array<{ tick: number; dy: number }>, arrivals: (tick: number) => number, frameMs: number) {
    const clock = new ServerTickClock(30, fishingConfig.clock);
    // The clock is already running when the bite starts.
    for (let tick = states[0]!.tick - 60; tick < states[0]!.tick; tick++) clock.sample(tick, arrivals(tick));
    const queue = states.map((state) => ({ ...state, at: arrivals(state.tick) }));
    let previous: { tick: number; sample: FloatSample } | null = null;
    let current: { tick: number; sample: FloatSample } | null = null;
    const drawn: Array<{ ms: number; dy: number }> = [];
    const end = queue.at(-1)!.at + 300;
    for (let now = queue[0]!.at - 100; now <= end; now += frameMs) {
      while (queue.length > 0 && queue[0]!.at <= now) {
        const next = queue.shift()!;
        // A repeated or older snapshot is dropped, as FishingViewState does.
        if (current && next.tick <= current.tick) continue;
        clock.sample(next.tick, next.at);
        previous = current;
        current = { tick: next.tick, sample: sample(next.dy) };
      }
      if (!current) continue;
      const alpha = previous ? snapshotAlpha(previous.tick, current.tick, clock.tickAt(now)) : 1;
      drawn.push({ ms: now, dy: pose(previous?.sample ?? null, current.sample, alpha).dy });
    }
    return drawn;
  }
  const tickMs = 1000 / 30;
  const onTime = (tick: number) => tick * tickMs + 50;
  // A dip: down to -0.12 over 6 ticks, held 3 ticks, back up over 3.
  const dip = [0, -0.02, -0.04, -0.06, -0.08, -0.1, -0.12, -0.12, -0.12, -0.12, -0.08, -0.04, 0].map((dy, i) => ({ tick: 100 + i, dy }));

  it('moves smoothly at 144, 60 and 7 frames per second and never deeper than the server said', () => {
    for (const fps of [144, 60, 7]) {
      const drawn = play(dip, onTime, 1000 / fps);
      expect(Math.min(...drawn.map((d) => d.dy))).toBeGreaterThanOrEqual(-0.12 - 1e-9);
      expect(drawn.at(-1)!.dy).toBeCloseTo(0, 9);
      if (fps >= 60) {
        // More distinct depths on the way down than the server sent states: in-between values were drawn.
        const descending = drawn.filter((d) => d.ms < onTime(107));
        expect(new Set(descending.map((d) => d.dy.toFixed(5))).size).toBeGreaterThan(8);
        // And no frame-to-frame step larger than one tick's worth of movement.
        for (let i = 1; i < drawn.length; i++) expect(Math.abs(drawn[i]!.dy - drawn[i - 1]!.dy)).toBeLessThanOrEqual(0.04 + 1e-9);
      }
    }
  });

  it('shows each state one tick after it arrived', () => {
    const drawn = play(dip, onTime, 1);
    // The state of tick 106 (-0.12, the bottom) arrives at onTime(106) and is fully shown one tick later.
    const at = (ms: number) => drawn.reduce((best, d) => (Math.abs(d.ms - ms) < Math.abs(best.ms - ms) ? d : best)).dy;
    expect(at(onTime(106))).toBeCloseTo(-0.1, 2);
    expect(at(onTime(106) + tickMs)).toBeCloseTo(-0.12, 2);
  });

  it('bridges a missed snapshot without a jump and without overshooting', () => {
    const missing = dip.filter((state) => state.tick !== 103 && state.tick !== 104);
    const drawn = play(missing, onTime, 1000 / 60);
    expect(Math.min(...drawn.map((d) => d.dy))).toBeGreaterThanOrEqual(-0.12 - 1e-9);
    // While nothing new arrives the float waits at the last known depth (-0.04); it does not keep sinking.
    const waiting = drawn.filter((d) => d.ms > onTime(103) && d.ms < onTime(105));
    for (const d of waiting) expect(d.dy).toBeCloseTo(-0.04, 9);
    // When tick 105 arrives it moves on from there, in steps no larger than the gap allows per frame.
    const resumed = drawn.filter((d) => d.ms >= onTime(105) && d.ms <= onTime(106));
    for (let i = 1; i < resumed.length; i++) {
      expect(resumed[i]!.dy).toBeLessThanOrEqual(resumed[i - 1]!.dy + 1e-9);
      expect(resumed[i - 1]!.dy - resumed[i]!.dy).toBeLessThanOrEqual(0.04);
    }
  });

  it('is not disturbed by a snapshot that arrives twice or out of order', () => {
    const clean = play(dip, onTime, 1000 / 60);
    const repeated = [...dip.slice(0, 5), dip[4]!, dip[2]!, ...dip.slice(5)];
    // Same arrival time for a repeat as for the original; the stale ones arrive with the next tick.
    const arrivals = new Map<number, number[]>();
    const noisy = play(
      repeated,
      (tick) => {
        const seen = arrivals.get(tick) ?? [];
        arrivals.set(tick, [...seen, 1]);
        return onTime(tick) + (tick < 100 ? 0 : seen.length > 0 ? tickMs * (tick === 102 ? 3 : 1) : 0);
      },
      1000 / 60,
    );
    expect(noisy.map((d) => d.dy.toFixed(6))).toEqual(clean.map((d) => d.dy.toFixed(6)));
  });

  it('does not run ahead when snapshots stop mid-dip', () => {
    const cut = dip.slice(0, 4);
    const drawn = play(cut, onTime, 1000 / 60);
    expect(Math.min(...drawn.map((d) => d.dy))).toBeCloseTo(-0.06, 9);
    expect(drawn.at(-1)!.dy).toBeCloseTo(-0.06, 9);
  });
});

describe('crossedBelow', () => {
  const depth = fishingConfig.float.plipDepthM;
  it('fires once on the way down past the depth, not while under and not on the way up', () => {
    expect(crossedBelow(0, -depth - 0.001, depth)).toBe(true);
    expect(crossedBelow(-depth, -depth - 0.001, depth)).toBe(true);
    expect(crossedBelow(-depth - 0.001, -depth - 0.05, depth)).toBe(false);
    expect(crossedBelow(-0.1, 0, depth)).toBe(false);
    expect(crossedBelow(0, -depth, depth)).toBe(false);
    expect(crossedBelow(0, 0.05, depth)).toBe(false);
  });
});
