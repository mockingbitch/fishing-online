import { create } from '@bufbuild/protobuf';
import { FishingPhase, FishingResult_Outcome, FishingResultSchema } from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import { createFishingHud, type FishingHudTargets, type HudElement } from './fishingHud';
import { createFishingFrame } from './frame';
import { loadDefaultGear } from './gear';
import { HINT_TEXT, PROMPTS } from './hudModel';

const gear = loadDefaultGear();

/** A stand-in element that counts how often it is written to. */
function element() {
  let writes = 0;
  const count = <T extends object>(target: T): T =>
    new Proxy(target, {
      set(obj, key, value) {
        writes++;
        return Reflect.set(obj, key, value);
      },
    });
  const el = count({ textContent: '' as string | null, hidden: false, style: count({ width: '', left: '', top: '', height: '', opacity: '' }), dataset: count({} as Record<string, string | undefined>) });
  return { el: el as HudElement, writes: () => writes };
}

function hud() {
  const names = ['root', 'prompt', 'hint', 'notice', 'gauge', 'fill', 'slack', 'dragMarker', 'breakZone', 'dragText', 'lineText', 'power', 'powerFill', 'result', 'retrieve', 'zoomFrame'] as const;
  const made = Object.fromEntries(names.map((name) => [name, element()])) as Record<(typeof names)[number], ReturnType<typeof element>>;
  const targets = Object.fromEntries(names.map((name) => [name, made[name].el])) as unknown as FishingHudTargets & Record<(typeof names)[number], HudElement>;
  const frame = Object.assign(createFishingFrame(), { connected: true, dragN: 16, tickSeconds: 1 / 30 });
  const zoom = { zoomRect: { x: 0.68, y: 0.6, w: 0.3, h: 0.34 } };
  const system = createFishingHud(targets, frame, gear, zoom);
  const totalWrites = () => names.reduce((sum, name) => sum + made[name].writes(), 0);
  return { targets, frame, zoom, system, totalWrites, update: () => system.frameUpdate!(1 / 60, 0) };
}

describe('fishing HUD writer', () => {
  it('writes a fight into the DOM nodes', () => {
    const h = hud();
    Object.assign(h.frame, { status: 'fishing', phase: FishingPhase.FIGHTING, tensionN: 30, breakN: 34, strain: 30 / 34, lineOutM: 20, spoolCapacityM: 50, dragN: 18 });
    h.update();
    const t = h.targets;
    expect(t.root.hidden).toBe(false);
    expect(t.root.dataset.cast).toBe('out');
    expect(t.prompt.textContent).toBe(PROMPTS.fighting);
    expect(t.hint.textContent).toBe(HINT_TEXT.break);
    expect(t.gauge.dataset.active).toBe('true');
    expect(t.fill.dataset.level).toBe('danger');
    expect(parseFloat(t.fill.style.width)).toBeCloseTo((30 / (45 * 1.08)) * 100, 1);
    expect(parseFloat(t.breakZone.style.left)).toBeCloseTo((34 / (45 * 1.08)) * 100, 1);
    expect(parseFloat(t.dragMarker.style.left)).toBeCloseTo((18 / (45 * 1.08)) * 100, 1);
    expect(t.dragText.textContent).toBe('Drag 18 N');
    expect(t.lineText.textContent).toBe('Line out 20.0 / 50 m');
    expect(t.power.hidden).toBe(true);
    expect(t.zoomFrame.hidden).toBe(true);
    expect(t.retrieve.hidden).toBe(true);
    expect(t.result.hidden).toBe(true);
  });

  it('touches nothing on a frame where nothing changed', () => {
    const h = hud();
    h.update();
    const after = h.totalWrites();
    for (let i = 0; i < 100; i++) h.update();
    expect(h.totalWrites()).toBe(after);
    h.frame.castPower = 0.5;
    h.frame.charging = true;
    h.update();
    expect(h.totalWrites()).toBeGreaterThan(after);
  });

  it('places the zoom frame over the inset, top-right, and follows a change of its size', () => {
    const h = hud();
    Object.assign(h.frame, { status: 'fishing', phase: FishingPhase.WAITING });
    h.update();
    const z = h.targets.zoomFrame;
    expect(z.hidden).toBe(false);
    expect([z.style.left, z.style.top, z.style.width, z.style.height]).toEqual(['68.0%', '6.0%', '30.0%', '34.0%']);
    expect(h.targets.retrieve.hidden).toBe(false);
    h.zoom.zoomRect = { x: 0.74, y: 0.66, w: 0.24, h: 0.27 };
    h.update();
    expect([z.style.left, z.style.top, z.style.width, z.style.height]).toEqual(['74.0%', '7.0%', '24.0%', '27.0%']);
  });

  it('shows the result card and the cast feedback, and hides them again', () => {
    const h = hud();
    h.frame.result = create(FishingResultSchema, { outcome: FishingResult_Outcome.LANDED, speciesId: 'tilapia', weightG: 700, fightTicks: 300 });
    h.frame.resultSerial = 1;
    h.frame.notice = { kind: 'timeout' };
    h.update();
    expect(h.targets.result.hidden).toBe(false);
    expect(h.targets.result.textContent).toBe('Landed: Tilapia, 0.70 kg, after 10 s');
    expect(h.targets.result.dataset.tone).toBe('good');
    expect(h.targets.notice.hidden).toBe(false);
    h.frame.result = null;
    h.frame.notice = null;
    h.update();
    expect(h.targets.result.hidden).toBe(true);
    expect(h.targets.notice.hidden).toBe(true);
  });

  it('hides everything without a session and when cleared', () => {
    const h = hud();
    Object.assign(h.frame, { status: 'fishing', phase: FishingPhase.WAITING });
    h.update();
    h.frame.connected = false;
    h.update();
    expect([h.targets.root.hidden, h.targets.zoomFrame.hidden, h.targets.result.hidden]).toEqual([true, true, true]);
    h.frame.connected = true;
    h.update();
    expect(h.targets.root.hidden).toBe(false);
    h.system.clear();
    expect([h.targets.root.hidden, h.targets.zoomFrame.hidden, h.targets.retrieve.hidden]).toEqual([true, true, true]);
    // After a clear the next frame writes everything again.
    h.update();
    expect(h.targets.root.hidden).toBe(false);
  });

  it('works with nodes missing', () => {
    const frame = Object.assign(createFishingFrame(), { connected: true });
    const system = createFishingHud({}, frame, gear, { zoomRect: { x: 0, y: 0, w: 1, h: 1 } });
    expect(() => system.frameUpdate!(1 / 60, 0)).not.toThrow();
    expect(() => system.clear()).not.toThrow();
  });
});
