import fishingFile from '@ufj/game-data/fishing';
import { describe, expect, it } from 'vitest';
import { ambienceMix } from '../../audio/ambience';
import { nightWeight, periodWeights, sampleColor, sampleNumber, skyConfig, type ElevationKey } from './skyConfig';
import { WEATHER_IDS, createWeatherMix, sunDir } from './worldTime';

const periods = fishingFile.worldClock.periods;
const weathers = fishingFile.weather.states;

describe('skyConfig covers game-data', () => {
  it('has a look for every period of the day in game-data', () => {
    for (const period of periods) expect(skyConfig.periods[period.id], period.id).toBeDefined();
  });

  it('has a look for every weather in game-data, and draws exactly the protocol’s set', () => {
    for (const state of weathers) expect((skyConfig.weather as Record<string, unknown>)[state.id], state.id).toBeDefined();
    expect([...WEATHER_IDS].sort()).toEqual(weathers.map((state) => state.id).sort());
  });

  it('keeps dawn mist thin: at least 1 km of visibility, and rain within 4-10 km at the measured 0.7 (design phase-6-readability 2.6)', () => {
    const ext = (m: number) => 3.912 / m;
    for (const period of periods) {
      const p = skyConfig.periods[period.id];
      expect(p, period.id).toBeDefined();
      expect(p?.visibilityM ?? 0, period.id).toBeGreaterThanOrEqual(1000);
    }
    const rainOnly = 3.912 / (ext(skyConfig.weather.rain.visibilityM) + ext(skyConfig.rainVisibilityM) * 0.7);
    expect(rainOnly).toBeGreaterThanOrEqual(4000);
    expect(rainOnly).toBeLessThanOrEqual(10000);
    // Dawn mist and rain together: no closer than about 800 m.
    const dawnRain = 3.912 / (ext(skyConfig.periods.dawn?.visibilityM ?? 1) + ext(skyConfig.weather.rain.visibilityM) + ext(skyConfig.rainVisibilityM));
    expect(dawnRain).toBeGreaterThan(700);
  });

  it('puts sunrise in dawn and sunset in dusk', () => {
    const start = (id: string) => periods.find((p) => p.id === id)?.startFrac ?? Number.NaN;
    expect(skyConfig.sun.riseFrac).toBeGreaterThanOrEqual(start('dawn'));
    expect(skyConfig.sun.riseFrac).toBeLessThan(start('day'));
    expect(skyConfig.sun.setFrac).toBeGreaterThanOrEqual(start('dusk'));
    expect(skyConfig.sun.setFrac).toBeLessThan(start('night'));
  });

  it('has every elevation curve sorted, so sampling is well defined', () => {
    const curves = Object.entries(skyConfig).filter(([, value]) => Array.isArray(value) && (value as unknown[]).every((k) => typeof k === 'object' && k !== null && 'elevationDeg' in k));
    expect(curves.length).toBeGreaterThan(8);
    for (const [name, keys] of curves) {
      const list = keys as ElevationKey<unknown>[];
      for (let i = 1; i < list.length; i++) expect((list[i] as ElevationKey<unknown>).elevationDeg, name).toBeGreaterThan((list[i - 1] as ElevationKey<unknown>).elevationDeg);
    }
  });
});

describe('light through the day', () => {
  it('never goes black at night: fill, exposure and environment keep a floor', () => {
    for (let f = 0; f < 1; f += 0.01) {
      const elevation = sunDir(f, skyConfig.sun).elevationDeg;
      expect(sampleNumber(skyConfig.fillIntensity, elevation)).toBeGreaterThan(0.1);
      expect(sampleNumber(skyConfig.skyRadiance, elevation)).toBeGreaterThan(0.02);
      expect(sampleNumber(skyConfig.lightLevel, elevation)).toBeGreaterThan(0.05);
    }
  });

  it('has no sun light once the moon takes over, so switching the key light does not jump', () => {
    expect(sampleNumber(skyConfig.sunIntensity, skyConfig.moonTakesOverBelowDeg)).toBe(0);
  });

  it('interpolates and clamps', () => {
    const keys = [
      { elevationDeg: 0, value: 1 },
      { elevationDeg: 10, value: 3 },
    ];
    expect(sampleNumber(keys, -5)).toBe(1);
    expect(sampleNumber(keys, 5)).toBe(2);
    expect(sampleNumber(keys, 50)).toBe(3);
    const out: [number, number, number] = [0, 0, 0];
    expect(sampleColor([{ elevationDeg: 0, value: [0, 0, 0] }, { elevationDeg: 2, value: [1, 2, 4] }], 1, out)).toEqual([0.5, 1, 2]);
  });

  it('turns night on below the horizon only', () => {
    expect(nightWeight(30)).toBe(0);
    expect(nightWeight(0)).toBe(0);
    expect(nightWeight(-20)).toBe(1);
  });
});

describe('periodWeights', () => {
  it('is the current period, blended in from the one before after its start, and sums to 1', () => {
    const out: Record<string, number> = {};
    periodWeights(0.4, periods, 0.025, out);
    expect(out).toMatchObject({ day: 1, dawn: 0, dusk: 0, night: 0 });
    periodWeights(0.55, periods, 0.025, out);
    expect(out.day).toBeCloseTo(1);
    periodWeights(0.5625, periods, 0.025, out);
    expect(out.day).toBeCloseTo(0.5);
    expect(out.dusk).toBeCloseTo(0.5);
    // Dawn blends in from the night before it, across midnight.
    periodWeights(0.001, periods, 0.025, out);
    expect((out.night ?? 0) + (out.dawn ?? 0)).toBeCloseTo(1);
    expect(out.night ?? 0).toBeGreaterThan(0.5);
    for (let f = 0; f < 1; f += 0.013) {
      periodWeights(f, periods, 0.025, out);
      expect(Object.values(out).reduce((a, b) => a + b, 0)).toBeCloseTo(1);
    }
  });
});

describe('ambience', () => {
  it('has cicadas by day, frogs and crickets at night, birds at dawn, and rain only when it rains', () => {
    const clear = createWeatherMix();
    const day = ambienceMix({ day: 1 }, clear);
    expect(day.cicadas).toBeGreaterThan(0.5);
    expect(day.frogs).toBe(0);
    const night = ambienceMix({ night: 1 }, clear);
    expect(night.frogs).toBeGreaterThan(0.5);
    expect(night.crickets).toBeGreaterThan(0.5);
    expect(night.cicadas).toBe(0);
    expect(ambienceMix({ dawn: 1 }, clear).birds).toBeGreaterThan(0.5);
    expect(day.rain).toBe(0);
    const rain = ambienceMix({ day: 1 }, { clear: 0, overcast: 0, rain: 1, rainAmount: 0.8, cover: 1 });
    expect(rain.rain).toBeCloseTo(0.8);
    expect(rain.cicadas).toBeLessThan(day.cicadas);
    expect(ambienceMix({ day: 1 }, { clear: 0, overcast: 1, rain: 0, rainAmount: 0, cover: 1 }).wind).toBeGreaterThan(day.wind);
  });
});

describe('fallback light', () => {
  it('is matched to the probe at noon and at night, not one grey for every hour (measured up irradiance)', () => {
    // The fallback's up irradiance (green) 0.1975, the same in every direction; the probe's (harmonics as PBR
    // draws them, green) measured at the same heights (?fake, Low, clear, fresh probes, 2026-12-17).
    const fallbackUp = 0.1975;
    for (const [elevation, probeUp] of [
      [62, 0.0994],
      [12.1, 0.0463],
      [-1.2, 0.0845],
      [-14.1, 0.6377],
      [-33.9, 0.7918],
    ] as const) {
      const ratio = (sampleNumber(skyConfig.fallbackLevel, elevation) * fallbackUp) / probeUp;
      expect(ratio, `${elevation}°`).toBeGreaterThan(0.9);
      expect(ratio, `${elevation}°`).toBeLessThan(1.1);
    }
  });
});
