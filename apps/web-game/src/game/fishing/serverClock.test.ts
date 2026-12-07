import { describe, expect, it } from 'vitest';
import { createRng } from '../world/rng';
import { fishingConfig } from './fishingConfig';
import { ServerTickClock } from './serverClock';

const cfg = fishingConfig.clock;

describe('ServerTickClock', () => {
  it('is unsynced, and reads 0, before the first snapshot', () => {
    const clock = new ServerTickClock(30, cfg);
    expect(clock.synced).toBe(false);
    expect(clock.tickAt(12345)).toBe(0);
  });

  it('advances one tick per tick length between snapshots, with a fraction', () => {
    const clock = new ServerTickClock(30, cfg);
    clock.sample(900, 5000);
    expect(clock.tickAt(5000)).toBeCloseTo(900, 9);
    expect(clock.tickAt(5000 + 1000 / 30)).toBeCloseTo(901, 9);
    expect(clock.tickAt(5000 + 50)).toBeCloseTo(901.5, 9);
    expect(clock.tickAt(6000)).toBeCloseTo(930, 9);
  });

  it('works for other tick rates and rejects a meaningless one', () => {
    const clock = new ServerTickClock(20, cfg);
    clock.sample(10, 0);
    expect(clock.tickAt(1000)).toBeCloseTo(30, 9);
    expect(() => new ServerTickClock(0, cfg)).toThrow(RangeError);
    expect(() => new ServerTickClock(Number.NaN, cfg)).toThrow(RangeError);
  });

  it('follows steady snapshots exactly and smooths jittery ones', () => {
    const steady = new ServerTickClock(30, cfg);
    for (let tick = 0; tick < 300; tick++) steady.sample(tick, 1000 + (tick * 1000) / 30);
    expect(steady.tickAt(1000 + 10000)).toBeCloseTo(300, 6);

    const rng = createRng(3);
    const jittery = new ServerTickClock(30, cfg);
    let previous = 0;
    let worstStepBack = Number.POSITIVE_INFINITY;
    let worstError = 0;
    for (let tick = 0; tick < 600; tick++) {
      // Each snapshot arrives 40 ms late plus up to 30 ms of jitter.
      const arrival = (tick * 1000) / 30 + 40 + rng() * 30;
      jittery.sample(tick, arrival);
      const now = jittery.tickAt(arrival);
      if (tick > 0) worstStepBack = Math.min(worstStepBack, now - previous);
      previous = now;
      if (tick > 60) worstError = Math.max(worstError, Math.abs(now - tick));
    }
    // The estimate keeps moving forward between samples about a tick apart...
    expect(worstStepBack).toBeGreaterThan(0);
    // ...and stays within the jitter (30 ms is 0.9 tick) of the newest tick.
    expect(worstError).toBeLessThan(0.9);
  });

  it('jumps to a snapshot that is far off instead of creeping there', () => {
    const clock = new ServerTickClock(30, cfg);
    clock.sample(100, 0);
    // The tab slept: the next snapshot is 2 s of ticks ahead of what the clock expects.
    clock.sample(160 + 60, 2000);
    expect(clock.tickAt(2000)).toBeCloseTo(220, 9);
    // A new session on a restarted server counts from a low tick again.
    clock.sample(3, 2100);
    expect(clock.tickAt(2100)).toBeCloseTo(3, 9);
  });

  it('ignores a sample that is not a number', () => {
    const clock = new ServerTickClock(30, cfg);
    clock.sample(100, 0);
    clock.sample(Number.NaN, 10);
    clock.sample(101, Number.POSITIVE_INFINITY);
    expect(clock.tickAt(0)).toBeCloseTo(100, 9);
  });

  it('measures seconds since a tick, negative while that tick is still ahead', () => {
    const clock = new ServerTickClock(30, cfg);
    clock.sample(300, 0);
    expect(clock.secondsSince(300, 0)).toBeCloseTo(0, 9);
    expect(clock.secondsSince(270, 0)).toBeCloseTo(1, 9);
    expect(clock.secondsSince(330, 0)).toBeCloseTo(-1, 9);
    expect(clock.secondsSince(330, 1500)).toBeCloseTo(0.5, 9);
  });
});
