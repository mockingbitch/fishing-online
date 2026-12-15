import { describe, expect, it } from 'vitest';
import { WorldState } from '../../../net/worldState';
import { SkyClock } from './skyClock';
import { CLEAR_WEATHER } from './worldTime';

const NOON = 0.34;

describe('SkyClock', () => {
  it('draws noon, settled, before any session', () => {
    const world = new WorldState();
    const sky = new SkyClock(NOON);
    sky.update(world, Number.NaN, NOON);
    expect(sky.dayFrac).toBe(NOON);
    expect(sky.settled).toBe(true);
  });

  it('holds the drawn sky after a Welcome until the drawing clock has a tick of the new room', () => {
    const world = new WorldState();
    const sky = new SkyClock(NOON);
    world.reset({ refTick: 1000n, dayPhaseTicks: 600, dayTicks: 1000 }, CLEAR_WEATHER);
    // Welcome arrived, no snapshot sampled yet.
    sky.update(world, Number.NaN, NOON);
    expect(sky.settled).toBe(false);
    expect(sky.dayFrac).toBe(NOON);
    sky.update(world, 1100, NOON);
    expect(sky.settled).toBe(true);
    expect(sky.dayFrac).toBeCloseTo(0.7);
  });

  it('after a reconnect to a restarted server never puts the old room’s tick against the new clock', () => {
    const world = new WorldState();
    const sky = new SkyClock(NOON);
    // Old room: tick 50 000, evening.
    world.reset({ refTick: 49_000n, dayPhaseTicks: 0, dayTicks: 2000 }, CLEAR_WEATHER);
    sky.update(world, 50_000, NOON);
    expect(sky.dayFrac).toBeCloseTo(0.5);
    // Disconnected: the session's clock is gone, the sky stays.
    sky.update(world, Number.NaN, NOON);
    expect(sky.dayFrac).toBeCloseTo(0.5);
    expect(sky.settled).toBe(true);
    // Restarted server: ticks start again near 1, its clock says 0.8 of the day.
    world.reset({ refTick: 5n, dayPhaseTicks: 1600, dayTicks: 2000 }, { ...CLEAR_WEATHER, kind: 'rain', fromKind: 'rain', intensity: 0.9 });
    for (let frame = 0; frame < 3; frame++) {
      // No sample of the new room yet: the old tick 50 000 against the new clock would give 0.3; it is not used.
      sky.update(world, Number.NaN, NOON);
      expect(sky.dayFrac).toBeCloseTo(0.5);
      expect(sky.settled).toBe(false);
      // The weather of the new room waits too.
      expect(sky.weather.clear).toBe(1);
    }
    sky.update(world, 7, NOON);
    expect(sky.settled).toBe(true);
    expect(sky.dayFrac).toBeCloseTo(0.801);
    expect(sky.weather.rain).toBe(1);
  });

  it('never runs back when the drawing clock steps back, and follows again once it catches up', () => {
    const world = new WorldState();
    const sky = new SkyClock(NOON);
    // A 120 s day at 30 Hz; tick 2600 is 0.7 of the day, on the dusk/night boundary of a short day.
    world.reset({ refTick: 0n, dayPhaseTicks: 0, dayTicks: 3600 }, CLEAR_WEATHER);
    sky.update(world, 2520, NOON);
    const before = sky.dayFrac;
    // A snapped clock offset: 14 ticks (0.47 s) back, as seen on a loaded server.
    sky.update(world, 2506, NOON);
    expect(sky.dayFrac).toBe(before);
    sky.update(world, 2515, NOON);
    expect(sky.dayFrac).toBe(before);
    sky.update(world, 2530, NOON);
    expect(sky.dayFrac).toBeCloseTo(2530 / 3600);
    // A new room starts again from its own ticks, which may be smaller.
    world.reset({ refTick: 5n, dayPhaseTicks: 0, dayTicks: 3600 }, CLEAR_WEATHER);
    sky.update(world, 10, NOON);
    expect(sky.dayFrac).toBeCloseTo(5 / 3600);
  });

  it('keeps the last tick while not joined, so the sky does not jump back to noon', () => {
    const world = new WorldState();
    const sky = new SkyClock(NOON);
    world.reset({ refTick: 0n, dayPhaseTicks: 0, dayTicks: 1000 }, CLEAR_WEATHER);
    sky.update(world, 900, NOON);
    sky.update(world, Number.NaN, NOON);
    expect(sky.dayFrac).toBeCloseTo(0.9);
  });
});
