import { describe, expect, it } from 'vitest';
import { createRng } from '../world/rng';
import { fishingConfig } from './fishingConfig';
import { ReelSender } from './reelSender';

const cfg = fishingConfig.input;
const STEP = 1 / 60;

function run(sender: ReelSender, seconds: number, each?: (step: number) => void, serverReeling: boolean | null = null) {
  const sent: Array<{ reeling: boolean; dragSteps: number }> = [];
  const steps = Math.round(seconds / STEP);
  for (let i = 0; i < steps; i++) {
    each?.(i);
    const message = sender.step(STEP, serverReeling);
    if (message) sent.push({ ...message });
  }
  return sent;
}

describe('ReelSender', () => {
  it('sends nothing while nothing changes', () => {
    const sender = new ReelSender(cfg);
    expect(run(sender, 5)).toEqual([]);
    sender.setHeld(true);
    expect(run(sender, 5)).toEqual([{ reeling: true, dragSteps: 0 }]);
  });

  it('sends the reeling flag once per change, at once when the line is free', () => {
    const sender = new ReelSender(cfg);
    const sent: unknown[] = [];
    sender.setHeld(true);
    sent.push(sender.step(STEP) && 'on');
    for (let i = 0; i < 30; i++) sender.step(STEP);
    sender.setHeld(false);
    sent.push(sender.step(STEP) && 'off');
    expect(sent).toEqual(['on', 'off']);
  });

  it('a release and press again inside the minimum interval after a message sends nothing more', () => {
    const sender = new ReelSender(cfg);
    sender.setHeld(true);
    expect(sender.step(STEP)).toEqual({ reeling: true, dragSteps: 0 });
    // Inside the interval: let go and press again. The server already believes "reeling".
    sender.setHeld(false);
    expect(sender.step(STEP)).toBeNull();
    sender.setHeld(true);
    expect(run(sender, 1)).toEqual([]);
    // A release that lasts is sent as soon as the interval allows.
    sender.setHeld(false);
    expect(run(sender, 1)).toEqual([{ reeling: false, dragSteps: 0 }]);
  });

  it('carries several drag clicks per message and keeps the remainder for the next', () => {
    const sender = new ReelSender(cfg);
    sender.addDragSteps(7);
    const sent = run(sender, 1);
    expect(sent.map((m) => m.dragSteps)).toEqual([cfg.maxDragStepsPerMessage, 7 - cfg.maxDragStepsPerMessage]);
    expect(sent.every((m) => m.reeling === false)).toBe(true);
    sender.addDragSteps(-2);
    expect(run(sender, 1)).toEqual([{ reeling: false, dragSteps: -2 }]);
  });

  it('throws away clicks beyond the pending cap and ignores non-numbers', () => {
    const sender = new ReelSender(cfg);
    sender.addDragSteps(1000);
    sender.addDragSteps(Number.NaN);
    expect(sender.pendingDragSteps).toBe(cfg.maxPendingDragSteps);
    const total = run(sender, 3).reduce((sum, m) => sum + m.dragSteps, 0);
    expect(total).toBe(cfg.maxPendingDragSteps);
  });

  it('stays under 10 messages per second whatever the player does', () => {
    const rng = createRng(7);
    const sender = new ReelSender(cfg);
    const seconds = 20;
    const sent = run(sender, seconds, () => {
      // Worst case: the button flips and the wheel spins on every single step.
      sender.setHeld(rng() < 0.5);
      sender.addDragSteps(rng() < 0.5 ? 3 : -3);
    });
    const bound = Math.ceil(seconds / cfg.reelMinIntervalSeconds) + 1;
    expect(sent.length).toBeLessThanOrEqual(bound);
    expect(sent.length).toBeGreaterThan(bound / 2);
    for (const message of sent) expect(Math.abs(message.dragSteps)).toBeLessThanOrEqual(cfg.maxDragStepsPerMessage);
    // And in any one-second window.
    expect(1 / cfg.reelMinIntervalSeconds).toBeLessThanOrEqual(10);
  });

  it('sends the flag again when the server keeps believing something else', () => {
    const sender = new ReelSender(cfg);
    sender.setHeld(true);
    expect(run(sender, 0.5, undefined, true)).toHaveLength(1);
    // The server says "not reeling" although the client sent true and still holds.
    const resent = run(sender, cfg.reelResyncSeconds + 0.2, undefined, false);
    expect(resent).toEqual([{ reeling: true, dragSteps: 0 }]);
    // Agreement: nothing more.
    expect(run(sender, 3, undefined, true)).toEqual([]);
  });

  it('reset forgets the flag and the clicks, as a new fight requires', () => {
    const sender = new ReelSender(cfg);
    sender.setHeld(true);
    sender.addDragSteps(3);
    run(sender, 1);
    sender.addDragSteps(5);
    sender.reset();
    expect(sender.pendingDragSteps).toBe(0);
    // Still holding when the next fight starts: the flag must go out again.
    sender.setHeld(true);
    expect(run(sender, 1)).toEqual([{ reeling: true, dragSteps: 0 }]);
  });
});
