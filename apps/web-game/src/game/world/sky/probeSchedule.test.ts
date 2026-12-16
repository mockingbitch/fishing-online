import { describe, expect, it } from 'vitest';
import { ProbeSchedule } from './probeSchedule';

const config = () => ({ refreshS: 30, jumpDayFrac: 0.01, jumpCover: 0.25, retryAfterRefreshes: 4, earlyCorrection: 2, earlyMinS: 6 });

describe('ProbeSchedule', () => {
  it('makes the first probe at once, then every refreshS, and at once on a jump', () => {
    const s = new ProbeSchedule(config());
    expect(s.due(0.016, 0.3, 0, false)).toBe(true);
    expect(s.due(10, 0.301, 0, false)).toBe(false);
    expect(s.due(20.5, 0.302, 0, false)).toBe(true);
    expect(s.due(1, 0.33, 0, false)).toBe(true);
    expect(s.due(1, 0.33, 0.5, false)).toBe(true);
    // A jump across midnight is measured the short way round.
    const t = new ProbeSchedule(config());
    t.due(0, 0.995, 0, false);
    expect(t.due(1, 0.002, 0, false)).toBe(false);
  });

  it('makes no probe while blocked (sky held after a reconnect, or one being made), and catches up after', () => {
    const s = new ProbeSchedule(config());
    for (let i = 0; i < 100; i++) expect(s.due(1, 0.1 + i * 0.05, 0, true)).toBe(false);
    expect(s.due(0.016, 0.7, 0, false)).toBe(true);
  });

  it('after a failure keeps the fallback for retryAfterRefreshes refreshes, then tries again; never locks for good', () => {
    const s = new ProbeSchedule(config());
    expect(s.due(0, 0.3, 0, false)).toBe(true);
    s.failure();
    expect(s.failing).toBe(true);
    const tries: boolean[] = [];
    for (let i = 0; i < 8; i++) {
      const due = s.due(30, 0.3, 0, false);
      tries.push(due);
      // The retry fails again: the count starts over.
      if (due) s.failure();
    }
    expect(tries).toEqual([false, false, false, true, false, false, false, true]);
    s.success();
    expect(s.failing).toBe(false);
    expect(s.due(30, 0.3, 0, false)).toBe(true);
  });

  it('remakes the probe early once the correction between probes is past earlyCorrection either way, not sooner than earlyMinS', () => {
    const s = new ProbeSchedule(config());
    expect(s.due(0, 0.05, 1, false)).toBe(true);
    // Past the factor, but too soon after the last probe.
    expect(s.due(3, 0.0513, 1, false, 2.5)).toBe(false);
    expect(s.due(2.9, 0.0525, 1, false, 2.5)).toBe(false);
    expect(s.due(0.2, 0.0526, 1, false, 2.5)).toBe(true);
    // Within the factor: only the day's jump or the refresh make one.
    expect(s.due(10, 0.056, 1, false, 1.9)).toBe(false);
    expect(s.due(10, 0.06, 1, false, 0.55)).toBe(false);
    // Darker by more than the factor counts the same; 0 (black) too; NaN tells nothing.
    expect(s.due(0.5, 0.06, 1, false, 0.45)).toBe(true);
    expect(s.due(6, 0.0625, 1, false, 0)).toBe(true);
    expect(s.due(6, 0.065, 1, false, Number.NaN)).toBe(false);
    // Blocked (a probe being made) stays blocked whatever the correction.
    expect(s.due(30, 0.07, 1, true, 10)).toBe(false);
  });

  it('keeps probes to one per earlyMinS at worst over a real day (40 min), about one per jumpDayFrac when nothing needs correcting', () => {
    const dayS = 2400;
    const count = (correction: (frac: number) => number) => {
      const s = new ProbeSchedule(config());
      let n = 0;
      // 30 frames a second; a probe takes 1.5 s (SwiftShader), blocked meanwhile.
      let busyS = 0;
      for (let t = 0; t < dayS; t += 1 / 30) {
        busyS = Math.max(0, busyS - 1 / 30);
        if (s.due(1 / 30, t / dayS, 0, busyS > 0, correction(t / dayS))) {
          n++;
          busyS = 1.5;
        }
      }
      return n;
    };
    const steady = count(() => 1);
    expect(steady).toBeGreaterThanOrEqual(99);
    expect(steady).toBeLessThanOrEqual(101);
    // Always far off (no probe can fix it): bounded by earlyMinS.
    expect(count(() => 3)).toBeLessThanOrEqual(dayS / 6 + 1);
    // Far off only in the two twilights (0.10 of the day each): the extra probes stay there.
    const twilight = (f: number) => (f < 0.1 || (f > 0.55 && f < 0.65) ? 3 : 1);
    expect(count(twilight)).toBeLessThanOrEqual(steady * 0.8 + (0.2 * dayS) / 6 + 2);
  });
});
