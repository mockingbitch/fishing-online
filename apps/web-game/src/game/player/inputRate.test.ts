import { describe, expect, it } from 'vitest';
import { InputPacer, isValidTickRate } from './inputRate';

function pattern(pacer: InputPacer, steps: number): number[] {
  return Array.from({ length: steps }, () => pacer.step());
}

describe('InputPacer', () => {
  it('produces one input every second step for 30 Hz on a 1/60 s loop', () => {
    expect(pattern(new InputPacer(1 / 60, 30), 8)).toEqual([0, 1, 0, 1, 0, 1, 0, 1]);
  });

  it('produces one input per step when the rates match', () => {
    expect(pattern(new InputPacer(1 / 60, 60), 4)).toEqual([1, 1, 1, 1]);
  });

  it('produces one input every third step for 20 Hz', () => {
    expect(pattern(new InputPacer(1 / 60, 20), 9)).toEqual([0, 0, 1, 0, 0, 1, 0, 0, 1]);
  });

  it('spreads a rate that does not divide the loop rate without losing or adding inputs', () => {
    // 25 Hz on 60 Hz: 5 inputs every 12 steps.
    const pacer = new InputPacer(1 / 60, 25);
    const first = pattern(pacer, 12);
    expect(first.reduce((a, b) => a + b, 0)).toBe(5);
    expect(Math.max(...first)).toBe(1);
    expect(pattern(pacer, 12)).toEqual(first);
  });

  it('produces several inputs in one step when the server ticks faster than the loop', () => {
    expect(pattern(new InputPacer(1 / 60, 120), 3)).toEqual([2, 2, 2]);
    const uneven = pattern(new InputPacer(1 / 60, 90), 4);
    expect(uneven).toEqual([1, 2, 1, 2]);
  });

  it.each([30, 25, 20, 7, 45, 90, 144])('produces exactly tickRate inputs per second over an hour at %i Hz', (rate) => {
    const pacer = new InputPacer(1 / 60, rate);
    let total = 0;
    for (let i = 0; i < 60 * 3600; i++) total += pacer.step();
    expect(total).toBe(rate * 3600);
  });

  it('reports the length of one tick', () => {
    expect(new InputPacer(1 / 60, 30).tickSeconds).toBeCloseTo(1 / 30, 15);
  });

  it('interpolates across the whole tick, not across one loop step', () => {
    const pacer = new InputPacer(1 / 60, 30);
    pacer.step();
    pacer.step(); // input produced here: the tick starts
    expect(pacer.tickAlpha(0)).toBeCloseTo(0, 6);
    expect(pacer.tickAlpha(0.5)).toBeCloseTo(0.25, 6);
    pacer.step();
    expect(pacer.tickAlpha(0)).toBeCloseTo(0.5, 6);
    expect(pacer.tickAlpha(0.99)).toBeCloseTo(0.995, 6);
    expect(pacer.tickAlpha(5)).toBe(1);
  });

  it('rejects rates it cannot pace', () => {
    for (const bad of [0, -30, 0.5, 29.97, NaN, Infinity, 241]) {
      expect(isValidTickRate(bad)).toBe(false);
      expect(() => new InputPacer(1 / 60, bad)).toThrow(RangeError);
    }
    expect(() => new InputPacer(0, 30)).toThrow(RangeError);
  });
});
