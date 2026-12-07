import { create } from '@bufbuild/protobuf';
import { WeatherKind, WeatherStateSchema, WorldClockSchema } from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import { skyConfig } from './skyConfig';
import {
  checkWorldClock,
  dayFracAt,
  moonDir,
  noonFrac,
  periodAt,
  sunDir,
  weatherFromWire,
  weatherIdOf,
  weatherMix,
  WorldClockView,
  CLEAR_WEATHER,
  type ClockAnchor,
} from './worldTime';

const NOON = 0.34;
const clock = (refTick: bigint, dayPhaseTicks: number, dayTicks = 72000): ClockAnchor => ({ refTick, dayPhaseTicks, dayTicks });

describe('checkWorldClock', () => {
  it('reads no clock as noon (an older server), not as an error', () => {
    expect(checkWorldClock(undefined)).toEqual({ ok: true, clock: null });
  });

  it('refuses a day of 0 ticks: it cannot be drawn and would divide by zero', () => {
    const result = checkWorldClock(create(WorldClockSchema, { refTick: 5n, dayPhaseTicks: 0, dayTicks: 0 }));
    expect(result.ok).toBe(false);
  });

  it('refuses a phase outside the day', () => {
    expect(checkWorldClock(create(WorldClockSchema, { refTick: 5n, dayPhaseTicks: 100, dayTicks: 100 })).ok).toBe(false);
  });

  it('keeps a valid clock as it is', () => {
    expect(checkWorldClock(create(WorldClockSchema, { refTick: 7n, dayPhaseTicks: 3, dayTicks: 100 }))).toEqual({ ok: true, clock: clock(7n, 3, 100) });
  });
});

describe('dayFracAt', () => {
  it('is noon without a clock', () => {
    expect(dayFracAt(null, 12345, NOON)).toBe(NOON);
  });

  it('is (phase + (tick − ref)) mod day, over the day', () => {
    const c = clock(1000n, 500, 1000);
    expect(dayFracAt(c, 1000, NOON)).toBeCloseTo(0.5);
    expect(dayFracAt(c, 1250, NOON)).toBeCloseTo(0.75);
    // Wraps past midnight.
    expect(dayFracAt(c, 1600, NOON)).toBeCloseTo(0.1);
    expect(dayFracAt(c, 1000 + 1000 * 37 + 1, NOON)).toBeCloseTo(0.501);
  });

  it('keeps the fraction of a tick (the drawing clock runs between ticks)', () => {
    const c = clock(10n, 0, 100);
    expect(dayFracAt(c, 10.5, NOON)).toBeCloseTo(0.005);
    expect(dayFracAt(c, 109.75, NOON)).toBeCloseTo(0.9975);
    // A fraction that crosses midnight wraps too.
    expect(dayFracAt(clock(10n, 99, 100), 10.5, NOON)).toBeCloseTo(0.995);
    expect(dayFracAt(clock(10n, 99, 100), 11.25, NOON)).toBeCloseTo(0.0025);
  });

  it('holds the phase at ref_tick when the drawing clock is still before it (never negative)', () => {
    const c = clock(5000n, 300, 1000);
    expect(dayFracAt(c, 4000, NOON)).toBeCloseTo(0.3);
    expect(dayFracAt(c, 4999.9, NOON)).toBeCloseTo(0.3);
    expect(dayFracAt(c, 0, NOON)).toBeCloseTo(0.3);
    expect(dayFracAt(c, Number.NaN, NOON)).toBeCloseTo(0.3);
    expect(dayFracAt(c, -50, NOON)).toBeCloseTo(0.3);
  });

  it('is exact for ticks past 2^53: only the whole part goes through BigInt', () => {
    const ref = 2n ** 60n;
    const c = clock(ref, 0, 1000);
    // A tick that Number cannot hold exactly still lands on its tick of the day, given the drawing clock's value.
    const tick = Number(ref + 250n);
    const expected = Number((BigInt(tick) - ref) % 1000n) / 1000;
    expect(dayFracAt(c, tick, NOON)).toBeCloseTo(expected);
    expect(dayFracAt(c, tick, NOON)).toBeGreaterThanOrEqual(0);
  });
});

describe('WorldClockView', () => {
  it('keeps the old clock until the drawing clock reaches a new clock’s ref_tick', () => {
    const view = new WorldClockView();
    view.reset(clock(0n, 0, 1000));
    expect(view.dayFrac(100, NOON)).toBeCloseTo(0.1);
    // Re-anchored 7 ticks ahead of where the old clock is, at a tick the drawing clock has not reached.
    view.update(clock(200n, 207, 1000));
    expect(view.dayFrac(150, NOON)).toBeCloseTo(0.15);
    expect(view.dayFrac(199.5, NOON)).toBeCloseTo(0.1995);
    expect(view.dayFrac(200, NOON)).toBeCloseTo(0.207);
    // From then on the new one stands, even if the drawing clock steps back a little.
    expect(view.dayFrac(199, NOON)).toBeCloseTo(0.207);
  });

  it('takes the first clock at once, and a reset forgets a pending one', () => {
    const view = new WorldClockView();
    expect(view.hasClock).toBe(false);
    expect(view.dayFrac(10, NOON)).toBe(NOON);
    view.update(clock(50n, 10, 100));
    expect(view.dayFrac(0, NOON)).toBeCloseTo(0.1);
    view.update(clock(500n, 0, 100));
    view.reset(null);
    expect(view.dayFrac(600, NOON)).toBe(NOON);
  });
});

describe('periodAt', () => {
  const periods = [
    { id: 'dawn', startFrac: 0 },
    { id: 'day', startFrac: 0.15 },
    { id: 'dusk', startFrac: 0.55 },
    { id: 'night', startFrac: 0.7 },
  ];
  it('finds the period whose start is the last one at or before the time', () => {
    expect(periodAt(0, periods)).toBe('dawn');
    expect(periodAt(0.1499, periods)).toBe('dawn');
    expect(periodAt(0.15, periods)).toBe('day');
    expect(periodAt(0.6, periods)).toBe('dusk');
    expect(periodAt(0.7, periods)).toBe('night');
    expect(periodAt(0.9999, periods)).toBe('night');
  });
});

describe('sun and moon', () => {
  const path = skyConfig.sun;
  it('rises and sets on the path’s fractions and peaks at noon', () => {
    expect(sunDir(path.riseFrac, path).elevationDeg).toBeCloseTo(0);
    expect(sunDir(path.setFrac, path).elevationDeg).toBeCloseTo(0);
    expect(sunDir(noonFrac(path), path).elevationDeg).toBeCloseTo(path.noonElevationDeg);
    const midnight = (path.setFrac + 1 + path.riseFrac) / 2 - 1;
    expect(sunDir(midnight < 0 ? midnight + 1 : midnight, path).elevationDeg).toBeCloseTo(path.midnightElevationDeg);
  });

  it('is a unit vector whose height matches its elevation, and sets opposite where it rose', () => {
    for (let f = 0; f < 1; f += 0.037) {
      const sun = sunDir(f, path);
      expect(Math.hypot(sun.x, sun.y, sun.z)).toBeCloseTo(1);
      expect(Math.asin(sun.y) * (180 / Math.PI)).toBeCloseTo(sun.elevationDeg);
    }
    const rise = sunDir(path.riseFrac + 1e-6, path);
    const set = sunDir(path.setFrac - 1e-6, path);
    expect(rise.x).toBeCloseTo(-set.x, 3);
    expect(rise.z).toBeCloseTo(-set.z, 3);
  });

  it('is up during the day and down at night (including across midnight)', () => {
    expect(sunDir(0.3, path).y).toBeGreaterThan(0);
    expect(sunDir(0.8, path).y).toBeLessThan(0);
    expect(sunDir(0.01, path).y).toBeLessThan(0);
    expect(sunDir(1.3, path).elevationDeg).toBeCloseTo(sunDir(0.3, path).elevationDeg);
    expect(sunDir(-0.2, path).elevationDeg).toBeCloseTo(sunDir(0.8, path).elevationDeg);
  });

  it('puts the full moon opposite the sun, lifted, and up whenever the sun is well down', () => {
    for (const f of [0.7, 0.8, 0.9, 0.98]) {
      const sun = sunDir(f, path);
      const moon = moonDir(sun, skyConfig.moon.liftDeg);
      expect(Math.hypot(moon.x, moon.y, moon.z)).toBeCloseTo(1);
      expect(moon.elevationDeg).toBeGreaterThan(0);
      expect(moon.x * sun.x + moon.z * sun.z).toBeLessThanOrEqual(0);
    }
  });
});

describe('weather', () => {
  it('maps every wire kind, and an unknown or unspecified one to clear', () => {
    expect(weatherIdOf(WeatherKind.CLEAR)).toBe('clear');
    expect(weatherIdOf(WeatherKind.OVERCAST)).toBe('overcast');
    expect(weatherIdOf(WeatherKind.RAIN)).toBe('rain');
    expect(weatherIdOf(WeatherKind.UNSPECIFIED)).toBe('clear');
    expect(weatherIdOf(99 as WeatherKind)).toBe('clear');
  });

  it('reads no WeatherState as clear, and clamps intensities', () => {
    expect(weatherFromWire(undefined)).toBe(CLEAR_WEATHER);
    const w = weatherFromWire(create(WeatherStateSchema, { kind: WeatherKind.RAIN, intensity: 1.7, sinceTick: 10n, blendTicks: 30, fromKind: WeatherKind.OVERCAST, fromIntensity: Number.NaN }));
    expect(w).toEqual({ kind: 'rain', intensity: 1, sinceTick: 10, blendTicks: 30, fromKind: 'overcast', fromIntensity: 0 });
  });

  it('blends from the previous weather to the new one over blend_ticks', () => {
    const state = { kind: 'rain' as const, intensity: 0.8, sinceTick: 100, blendTicks: 100, fromKind: 'overcast' as const, fromIntensity: 0 };
    const before = weatherMix(state, 50);
    expect(before).toMatchObject({ overcast: 1, rain: 0, rainAmount: 0, cover: 1 });
    const half = weatherMix(state, 150);
    expect(half.overcast).toBeCloseTo(0.5);
    expect(half.rain).toBeCloseTo(0.5);
    expect(half.rainAmount).toBeCloseTo(0.4);
    const after = weatherMix(state, 400);
    expect(after).toMatchObject({ clear: 0, overcast: 0, rain: 1, cover: 1 });
    expect(after.rainAmount).toBeCloseTo(0.8);
    // Rain easing off into cloud carries its own intensity out.
    const easing = weatherMix({ kind: 'overcast', intensity: 0, sinceTick: 0, blendTicks: 10, fromKind: 'rain', fromIntensity: 0.6 }, 5);
    expect(easing.rainAmount).toBeCloseTo(0.3);
    // No blend: the new weather at once.
    expect(weatherMix({ ...state, blendTicks: 0 }, 100)).toMatchObject({ rain: 1 });
  });

  it('always sums to one', () => {
    for (let tick = 0; tick < 300; tick += 13) {
      const mix = weatherMix({ kind: 'clear', intensity: 0, sinceTick: 100, blendTicks: 90, fromKind: 'overcast', fromIntensity: 0 }, tick);
      expect(mix.clear + mix.overcast + mix.rain).toBeCloseTo(1);
    }
  });
});
