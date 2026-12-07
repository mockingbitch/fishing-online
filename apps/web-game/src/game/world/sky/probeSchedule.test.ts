import { describe, expect, it } from 'vitest';
import { ProbeSchedule } from './probeSchedule';

const config = () => ({ refreshS: 30, jumpDayFrac: 0.01, jumpCover: 0.25, retryAfterRefreshes: 4 });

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
});
