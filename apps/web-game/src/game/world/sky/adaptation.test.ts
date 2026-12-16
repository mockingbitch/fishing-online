import { describe, expect, it } from 'vitest';
import { adaptationTarget, adaptStep, environmentIntensityBetweenProbes, horizontalIlluminance, meanIrradiance, type SceneLights } from './adaptation';
import { skyConfig } from './skyConfig';

const noon: SceneLights = {
  keyIntensity: 4.2,
  keyColor: [1, 1, 1],
  keyElevationDeg: 90,
  fillIntensity: 0.2,
  fillSky: [1, 1, 1],
  fillGround: [0.2, 0.2, 0.2],
  environmentIntensity: 1,
  envUp: [0.1, 0.1, 0.1],
  envMean: [0.05, 0.05, 0.05],
};

describe('scene light', () => {
  it('adds the direct light by the sine of its height, the fill sky and the environment facing up', () => {
    expect(horizontalIlluminance(noon)).toBeCloseTo(4.2 + 0.2 + 0.1, 6);
    expect(horizontalIlluminance({ ...noon, keyElevationDeg: 30 })).toBeCloseTo(2.1 + 0.2 + 0.1, 6);
    // A source under the horizon lights nothing directly.
    expect(horizontalIlluminance({ ...noon, keyElevationDeg: -5 })).toBeCloseTo(0.3, 6);
  });

  it('gives a thin thing a quarter of the direct light, the mean of the fill and the environment mean', () => {
    const out: [number, number, number] = [0, 0, 0];
    meanIrradiance(noon, out);
    expect(out[0]).toBeCloseTo(1.05 + 0.12 + 0.05, 6);
  });
});

describe('adaptation to the weather', () => {
  it('is 1 under a clear sky and makes up the configured share of the log difference otherwise', () => {
    expect(adaptationTarget(4, 4, 0.5)).toBe(1);
    expect(adaptationTarget(1, 4, 0.5)).toBeCloseTo(2, 6);
    expect(adaptationTarget(1, 4, 1)).toBeCloseTo(4, 6);
    expect(adaptationTarget(0, 4, 0.5)).toBe(1);
  });

  it('settles with the time constant, without overshoot', () => {
    const tau = skyConfig.adaptation.timeConstantS;
    let e = 1;
    e = adaptStep(e, 2, tau, tau);
    // One time constant covers 1 - 1/e of the way in log space.
    expect(Math.log(e) / Math.log(2)).toBeCloseTo(1 - Math.exp(-1), 6);
    for (let i = 0; i < 100; i++) e = adaptStep(e, 2, 1, tau);
    expect(e).toBeLessThanOrEqual(2);
    expect(e).toBeCloseTo(2, 3);
    expect(adaptStep(1.5, 2, 0, tau)).toBe(1.5);
  });

  it('is one share and a time constant slow enough not to flicker', () => {
    expect(skyConfig.adaptation.share).toBeGreaterThan(0);
    expect(skyConfig.adaptation.share).toBeLessThan(1);
    expect(skyConfig.adaptation.timeConstantS).toBeGreaterThanOrEqual(1);
  });
});

describe('environmentIntensityBetweenProbes (cloud deck kept at its radiance between probes)', () => {
  const g = 0.5;
  const config = 0.85;
  // A probe as SkyLighting renders it: sky part and deck, both divided by config × radiance(then);
  // returns its up irradiance (probe units) and what it lights now with a given environmentIntensity.
  const probe = (skyUpThen: number, deckThen: number, radianceThen: number) => ({
    up: (skyUpThen + g * deckThen) / (config * radianceThen),
    radianceThen,
    deckThen,
  });

  it('changes nothing while the deck follows the sky (or there is none)', () => {
    const p = probe(0.2, 0.3, 0.5);
    expect(environmentIntensityBetweenProbes(config * 0.5, 0.5, 0.5, 0.3, 0.3, p.up, g)).toBeCloseTo(config * 0.5, 12);
    // Deck and sky both doubled: the sky's curve already brings the deck along.
    expect(environmentIntensityBetweenProbes(config * 1, 1, 0.5, 0.3, 0.6, p.up, g)).toBeCloseTo(config * 1, 12);
    const clear = probe(0.2, 0, 0.5);
    expect(environmentIntensityBetweenProbes(config * 0.8, 0.8, 0.5, 0, 0, clear.up, g)).toBeCloseTo(config * 0.8, 12);
  });

  it('lights the lake with the deck of now, not the deck of the probe (sunrise under cloud: the deck takes over from the night fill)', () => {
    // Measured case 2026-12-16 (overcast, a probe 0.01 of the day old): deck 0.004 at radiance 0.049 then, 0.107 at 0.066 now.
    const p = probe(0.01, 0.004, 0.049);
    const radianceNow = 0.066;
    const env = environmentIntensityBetweenProbes(config * radianceNow, radianceNow, 0.049, 0.004, 0.107, p.up, g);
    // What it lights: the sky part scaled by the sky's curve, the deck at its radiance now.
    const expected = (0.01 * radianceNow) / 0.049 + g * 0.107;
    expect(env * p.up).toBeCloseTo(expected, 9);
    // Without the correction the deck stays at 0.004 × 0.066 / 0.049 and the lake gets about a quarter of the light.
    expect(config * radianceNow * p.up).toBeLessThan(expected / 3);
  });

  it('takes the deck away again at sunset, and a probe made at night (no deck) still gets the deck of the morning', () => {
    const dusk = probe(0.01, 0.18, 0.075);
    const env = environmentIntensityBetweenProbes(config * 0.056, 0.056, 0.075, 0.18, 0.038, dusk.up, g);
    expect(env * dusk.up).toBeCloseTo((0.01 * 0.056) / 0.075 + g * 0.038, 9);
    const night = probe(0.02, 0, 0.045);
    const morning = environmentIntensityBetweenProbes(config * 0.048, 0.048, 0.045, 0, 0.05, night.up, g);
    expect(morning * night.up).toBeCloseTo((0.02 * 0.048) / 0.045 + g * 0.05, 9);
  });

  it('never goes negative and falls back to the sky curve when it cannot tell', () => {
    const p = probe(0, 0.3, 0.5);
    // The deck now far darker than the probe can take away: black, not negative.
    expect(environmentIntensityBetweenProbes(config * 0.5, 0.5, 0.5, 0.3, 0, p.up, 2)).toBe(0);
    for (const bad of [Number.NaN, 0, -1]) expect(environmentIntensityBetweenProbes(0.4, 0.5, 0.5, 0.3, 0.1, bad, g)).toBe(0.4);
    expect(environmentIntensityBetweenProbes(0.4, 0.5, Number.NaN, 0.3, 0.1, p.up, g)).toBe(0.4);
    expect(environmentIntensityBetweenProbes(0.4, 0.5, 0.5, Number.NaN, 0.1, p.up, g)).toBe(0.4);
  });

  it('has its probe numbers in range', () => {
    expect(skyConfig.probe.deckUpShare).toBeGreaterThan(0);
    expect(skyConfig.probe.deckUpShare).toBeLessThanOrEqual(1);
    expect(skyConfig.probe.deckMinCover).toBeGreaterThan(0);
  });
});
