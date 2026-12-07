import { describe, expect, it } from 'vitest';
import { species, speciesList } from '../config';
import { floatPose, makeBiteScript, strikeAt } from './bite';
import { createRng } from './rng';

function sample(id: keyof typeof species, seed: number) {
  const script = makeBiteScript(species[id], createRng(seed));
  let minDy = 0;
  let maxDy = 0;
  let maxDx = 0;
  let maxTilt = 0;
  let dips = 0;
  let wasDown = false;
  for (let t = 0; t <= script.duration; t += 1 / 120) {
    const p = floatPose(script, t);
    minDy = Math.min(minDy, p.dy);
    maxDy = Math.max(maxDy, p.dy);
    maxDx = Math.max(maxDx, Math.abs(p.dx));
    maxTilt = Math.max(maxTilt, p.tilt);
    const down = p.dy < -0.02;
    if (down && !wasDown) dips++;
    wasDown = down;
  }
  return { script, minDy, maxDy, maxDx, maxTilt, dips };
}

describe('bite scripts', () => {
  it('every script has a strike window inside its duration', () => {
    for (const sp of speciesList) {
      for (let seed = 1; seed <= 50; seed++) {
        const s = makeBiteScript(sp, createRng(seed));
        expect(s.windowStart).toBeGreaterThan(0);
        expect(s.windowEnd).toBeGreaterThan(s.windowStart);
        expect(s.windowEnd).toBeLessThanOrEqual(s.duration);
        for (let i = 1; i < s.keys.length; i++) expect(s.keys[i][0]).toBeGreaterThanOrEqual(s.keys[i - 1][0]);
      }
    }
  });

  it('strike timing is judged against the window', () => {
    const s = makeBiteScript(species.common_carp, createRng(3));
    expect(strikeAt(s, s.windowStart - 0.01)).toBe('EARLY');
    expect(strikeAt(s, (s.windowStart + s.windowEnd) / 2)).toBe('HOOKED');
    expect(strikeAt(s, s.windowEnd + 0.01)).toBe('LATE');
  });

  it('tilapia: several quick dips, no lift, no sideways travel, short window', () => {
    for (let seed = 1; seed <= 20; seed++) {
      const r = sample('tilapia', seed);
      expect(r.dips).toBeGreaterThanOrEqual(4);
      expect(r.maxDx).toBe(0);
      expect(r.maxTilt).toBe(0);
      expect(r.script.windowEnd - r.script.windowStart).toBeLessThan(0.8);
    }
  });

  it('common carp: the float lifts and lies flat before it runs', () => {
    for (let seed = 1; seed <= 20; seed++) {
      const r = sample('common_carp', seed);
      expect(r.maxDy).toBeGreaterThan(0.05);
      expect(r.maxTilt).toBe(1);
      expect(r.script.windowEnd - r.script.windowStart).toBeGreaterThan(1.5);
    }
  });

  it('grass carp: the float travels sideways the most and never lifts', () => {
    for (let seed = 1; seed <= 20; seed++) {
      const grass = sample('grass_carp', seed);
      const carp = sample('common_carp', seed);
      expect(grass.maxDx).toBeGreaterThan(carp.maxDx);
      expect(grass.maxDy).toBeLessThan(0.01);
      expect(grass.dips).toBeLessThanOrEqual(1);
    }
  });

  it('same seed gives the same script', () => {
    for (const sp of speciesList) {
      expect(makeBiteScript(sp, createRng(9))).toEqual(makeBiteScript(sp, createRng(9)));
    }
  });
});
