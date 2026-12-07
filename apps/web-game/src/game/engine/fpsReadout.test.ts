import { describe, expect, it } from 'vitest';
import { createFpsReadout, FpsCounter, type TextTarget } from './fpsReadout';

describe('FpsCounter', () => {
  it('reports the average frame rate once per window', () => {
    const counter = new FpsCounter(0.5, 0.25);
    let updates = 0;
    // 1/64 s is exact in binary, so 32 frames fill a 0.5 s window exactly.
    for (let i = 0; i < 64; i++) {
      if (counter.push(1 / 64)) updates++;
    }
    expect(updates).toBe(2);
    expect(counter.fps).toBe(64);
  });

  it('averages uneven frames by time, not by frame count', () => {
    const counter = new FpsCounter(1, 2);
    counter.push(0.9); // one long frame
    expect(counter.push(0.1)).toBe(true); // one short frame
    expect(counter.fps).toBeCloseTo(2, 9); // 2 frames in 1 s, not mean(1.1, 10)
  });

  it('does not measure a pause: frames at or above the threshold are skipped', () => {
    const counter = new FpsCounter(0.5, 0.25);
    for (let i = 0; i < 16; i++) counter.push(1 / 64); // half a window at 64 fps
    // Tab was hidden: the loop reports the truncated frame (exactly the threshold).
    expect(counter.push(0.25)).toBe(false);
    expect(counter.push(60)).toBe(false);
    let updated = false;
    for (let i = 0; i < 16; i++) updated = counter.push(1 / 64);
    expect(updated).toBe(true);
    expect(counter.fps).toBe(64); // not dragged towards 0 by the pause
  });

  it('ignores invalid frame times', () => {
    const counter = new FpsCounter(0.5, 0.25);
    expect(counter.push(0)).toBe(false);
    expect(counter.push(-1)).toBe(false);
    expect(counter.push(Number.NaN)).toBe(false);
    expect(counter.fps).toBe(0);
  });
});

describe('createFpsReadout', () => {
  /** Stands in for a DOM node and counts writes. */
  function fakeTarget(): TextTarget & { writes: number } {
    let text: string | null = null;
    return {
      writes: 0,
      get textContent() {
        return text;
      },
      set textContent(value) {
        text = value;
        this.writes++;
      },
    };
  }

  it('writes the rounded frame rate into the target', () => {
    const target = fakeTarget();
    const readout = createFpsReadout(target, 0.5, 0.25);
    for (let i = 0; i < 30; i++) readout.frameUpdate?.(1 / 30, 0);
    expect(target.textContent).toBe('30');
  });

  it('does not touch the DOM before the first window or when the number is unchanged', () => {
    const target = fakeTarget();
    const readout = createFpsReadout(target, 0.5, 0.25);
    for (let i = 0; i < 10; i++) readout.frameUpdate?.(1 / 64, 0);
    expect(target.writes).toBe(0);
    for (let i = 0; i < 54 + 640; i++) readout.frameUpdate?.(1 / 64, 0);
    expect(target.textContent).toBe('64');
    expect(target.writes).toBe(1); // 22 windows, one write
    for (let i = 0; i < 16; i++) readout.frameUpdate?.(1 / 16, 0);
    expect(target.textContent).toBe('16');
    expect(target.writes).toBe(2);
  });

  it('never shows a collapsed number after a resumed tab', () => {
    const target = fakeTarget();
    const readout = createFpsReadout(target, 0.5, 0.25);
    for (let i = 0; i < 64; i++) readout.frameUpdate?.(1 / 64, 0);
    readout.frameUpdate?.(0.25, 0); // what GameLoop passes for a 60 s gap
    for (let i = 0; i < 64; i++) readout.frameUpdate?.(1 / 64, 0);
    expect(target.textContent).toBe('64');
    expect(target.writes).toBe(1);
  });
});
