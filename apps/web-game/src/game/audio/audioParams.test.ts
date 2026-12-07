import { FishingPhase } from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import { createFishingFrame, type FishingFrame } from '../fishing/frame';
import { audioConfig as c, audioFrameFrom, createAudioFrame, createSynthTargets, synthTargets, type AudioFrame } from './audioParams';

const fight = (changes: Partial<FishingFrame> = {}): FishingFrame =>
  Object.assign(createFishingFrame(), { connected: true, status: 'fishing', phase: FishingPhase.FIGHTING }, changes);
const audio = (frame: FishingFrame) => ({ ...audioFrameFrom(frame, createAudioFrame()) });
const targets = (frame: Partial<AudioFrame>) => ({ ...synthTargets({ slipSpeed: 0, reelSpeed: 0, strain: 0, wearing: false, ...frame }, createSynthTargets()) });

describe('audioFrameFrom', () => {
  it('passes the fight state of the server through', () => {
    expect(audio(fight({ slipSpeedMs: 2.5, reelSpeedMs: 1.2, strain: 0.7, wearing: true }))).toEqual({ slipSpeed: 2.5, reelSpeed: 1.2, strain: 0.7, wearing: true });
  });

  it('is silent outside a fight, whatever the numbers say', () => {
    const loud = { slipSpeedMs: 5, reelSpeedMs: 2, strain: 1.2, wearing: true };
    const silent = { slipSpeed: 0, reelSpeed: 0, strain: 0, wearing: false };
    expect(audio(fight({ ...loud, phase: FishingPhase.WAITING }))).toEqual(silent);
    expect(audio(fight({ ...loud, phase: FishingPhase.BITING }))).toEqual(silent);
    expect(audio(fight({ ...loud, status: 'idle' }))).toEqual(silent);
    expect(audio(fight({ ...loud, connected: false }))).toEqual(silent);
  });

  it('cleans up numbers that would break the synthesiser', () => {
    expect(audio(fight({ slipSpeedMs: Number.NaN, reelSpeedMs: -3, strain: Number.POSITIVE_INFINITY }))).toEqual({ slipSpeed: 0, reelSpeed: 0, strain: 0, wearing: false });
    expect(audio(fight({ strain: 50 })).strain).toBe(2);
  });
});

describe('synthTargets', () => {
  it('is silent with nothing happening', () => {
    expect(targets({})).toMatchObject({ dragClicksPerSecond: 0, reelTicksPerSecond: 0, strainGain: 0, grindGain: 0 });
  });

  it('clicks the drag in proportion to the line leaving, higher pitched the faster it goes', () => {
    expect(targets({ slipSpeed: 1 }).dragClicksPerSecond).toBeCloseTo(c.clicksPerMetre, 9);
    expect(targets({ slipSpeed: 3 }).dragClicksPerSecond).toBeCloseTo(3 * c.clicksPerMetre, 9);
    expect(targets({ slipSpeed: 1000 }).dragClicksPerSecond).toBe(c.maxClicksPerSecond);
    expect(targets({ slipSpeed: 0 }).dragClickHz).toBe(c.clickBaseHz);
    expect(targets({ slipSpeed: 2 }).dragClickHz).toBeCloseTo(c.clickBaseHz + 2 * c.clickHzPerMs, 9);
    expect(targets({ slipSpeed: 99 }).dragClickHz).toBeCloseTo(c.clickBaseHz + c.clickMaxSpeedMs * c.clickHzPerMs, 9);
  });

  it('ticks the reel in proportion to the line gained', () => {
    expect(targets({ reelSpeed: 1.5 }).reelTicksPerSecond).toBeCloseTo(1.5 * c.reelTicksPerMetre, 9);
    expect(targets({ reelSpeed: 500 }).reelTicksPerSecond).toBe(c.maxReelTicksPerSecond);
    // Reeling makes no drag clicks and the other way round.
    expect(targets({ reelSpeed: 1.5 }).dragClicksPerSecond).toBe(0);
    expect(targets({ slipSpeed: 1.5 }).reelTicksPerSecond).toBe(0);
  });

  it('keeps the strain tone silent until the line is loaded, then raises it to full at breaking point', () => {
    expect(targets({ strain: 0.3 }).strainGain).toBe(0);
    expect(targets({ strain: c.strainFrom }).strainGain).toBe(0);
    const mid = targets({ strain: (c.strainFrom + 1) / 2 }).strainGain;
    expect(mid).toBeCloseTo(c.strainMaxGain / 2, 9);
    expect(targets({ strain: 1 }).strainGain).toBeCloseTo(c.strainMaxGain, 9);
    expect(targets({ strain: 1.8 }).strainGain).toBeCloseTo(c.strainMaxGain, 9);
    // Pitch rises with strain and stops rising just past the breaking point.
    expect(targets({ strain: 0.9 }).strainHz).toBeGreaterThan(targets({ strain: 0.7 }).strainHz);
    expect(targets({ strain: 1 }).strainHz).toBeCloseTo(c.strainBaseHz + c.strainHzRange, 9);
    expect(targets({ strain: 2 }).strainHz).toBeCloseTo(c.strainBaseHz + c.strainHzRange * c.strainPitchCap, 9);
  });

  it('grinds only while the line is wearing', () => {
    expect(targets({ wearing: true }).grindGain).toBe(c.grindGain);
    expect(targets({ wearing: false, slipSpeed: 3, reelSpeed: 1 }).grindGain).toBe(0);
  });

  it('gives finite, bounded values across the whole input range', () => {
    for (const slipSpeed of [0, 0.01, 1, 12, 1e6]) {
      for (const strain of [0, 0.5, 0.99, 1, 2]) {
        const t = targets({ slipSpeed, reelSpeed: slipSpeed, strain, wearing: strain > 0.5 });
        for (const value of Object.values(t)) expect(Number.isFinite(value)).toBe(true);
        expect(t.strainGain).toBeLessThanOrEqual(c.strainMaxGain);
        expect(t.dragClickHz).toBeLessThanOrEqual(c.clickBaseHz + c.clickMaxSpeedMs * c.clickHzPerMs);
      }
    }
  });
});
