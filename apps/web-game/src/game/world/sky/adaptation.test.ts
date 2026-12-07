import { describe, expect, it } from 'vitest';
import { adaptationTarget, adaptStep, horizontalIlluminance, meanIrradiance, type SceneLights } from './adaptation';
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
