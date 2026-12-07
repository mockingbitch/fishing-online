import { describe, expect, it } from 'vitest';
import { fishingConfig } from './fishingConfig';
import { createIntents, FishingInput, type FishingInputEvent } from './fishingInput';
import { PressGesture } from './pressGesture';

const T = fishingConfig.input.dragThresholdPx;

describe('PressGesture', () => {
  it('is a click when the pointer stays within the threshold', () => {
    const g = new PressGesture(T);
    g.begin(100, 100);
    expect(g.move(100 + T, 100)).toBe(false);
    expect(g.pressed).toBe(true);
    expect(g.end()).toBe('click');
    expect(g.down).toBe(false);
  });

  it('becomes a drag just past the threshold, once, and stays one', () => {
    const g = new PressGesture(T);
    g.begin(100, 100);
    expect(g.move(100, 100 + T + 0.01)).toBe(true);
    expect(g.dragging).toBe(true);
    // Coming back to the start does not make it a press again.
    expect(g.move(100, 100)).toBe(false);
    expect(g.end()).toBe('drag');
  });

  it('measures straight-line distance from where the button went down, not path length', () => {
    const g = new PressGesture(T);
    g.begin(0, 0);
    // A trembling hand: 200 px of travel, never more than 3 px from the start.
    for (let i = 0; i < 100; i++) expect(g.move(i % 2 === 0 ? 2 : -1, i % 3 === 0 ? 2 : 0)).toBe(false);
    expect(g.end()).toBe('click');
    g.begin(0, 0);
    // Diagonal: each axis is under the threshold, the distance is not.
    expect(g.move(T * 0.8, T * 0.8)).toBe(true);
  });

  it('reports nothing for a release without a press, and a cancel is not a click', () => {
    const g = new PressGesture(T);
    expect(g.end()).toBe('none');
    expect(g.cancel()).toBe(false);
    g.begin(5, 5);
    expect(g.cancel()).toBe(true);
    expect(g.end()).toBe('none');
  });
});

/** Minimal event targets: listeners by type, fired by hand. */
function sources() {
  const make = () => {
    const listeners = new Map<string, Set<(event: Event) => void>>();
    return {
      listeners,
      addEventListener: (type: string, listener: (event: Event) => void) => {
        if (!listeners.has(type)) listeners.set(type, new Set());
        listeners.get(type)!.add(listener);
      },
      removeEventListener: (type: string, listener: (event: Event) => void) => void listeners.get(type)?.delete(listener),
      fire(type: string, event: object) {
        const full = { preventDefault() {}, target: null, ...event };
        for (const listener of [...(listeners.get(type) ?? [])]) listener(full as unknown as Event);
        return full;
      },
      count: () => [...listeners.values()].reduce((sum, set) => sum + set.size, 0),
    };
  };
  return { canvas: make(), win: make() };
}

function input() {
  const { canvas, win } = sources();
  const fishing = new FishingInput(canvas, win);
  const take = (): FishingInputEvent[] => fishing.intents.events.splice(0);
  const down = (x: number, y: number, button = 0) => canvas.fire('pointerdown', { pointerId: 1, button, clientX: x, clientY: y });
  const move = (x: number, y: number) => win.fire('pointermove', { pointerId: 1, clientX: x, clientY: y });
  const up = (button = 0) => win.fire('pointerup', { pointerId: 1, button });
  return { canvas, win, fishing, take, down, move, up };
}

describe('FishingInput: press or drag', () => {
  it('a press and release in place is a click', () => {
    const i = input();
    i.down(300, 200);
    expect(i.fishing.intents.mouseDown).toBe(true);
    i.move(303, 204);
    i.up();
    expect(i.take()).toEqual(['mouse-down', 'mouse-click']);
    expect(i.fishing.intents.mouseDown).toBe(false);
  });

  it('a press that moves past the threshold is a drag and never a click', () => {
    const i = input();
    i.down(300, 200);
    i.move(300 + T + 1, 200);
    i.move(300, 200);
    // The button is still down (a fight reels on that), but it is not a press any more.
    expect(i.fishing.intents.mouseDown).toBe(true);
    i.up();
    expect(i.take()).toEqual(['mouse-down', 'mouse-drag', 'mouse-up']);
  });

  it('exactly the threshold is still a press', () => {
    const i = input();
    i.down(0, 0);
    i.move(T, 0);
    i.up();
    expect(i.take()).toEqual(['mouse-down', 'mouse-click']);
  });

  it('ignores other buttons and other pointers', () => {
    const i = input();
    i.down(10, 10, 2);
    expect(i.take()).toEqual([]);
    i.down(10, 10);
    i.win.fire('pointermove', { pointerId: 7, clientX: 500, clientY: 500 });
    i.win.fire('pointerup', { pointerId: 7, button: 0 });
    expect(i.fishing.intents.mouseDown).toBe(true);
    i.up();
    expect(i.take()).toEqual(['mouse-down', 'mouse-click']);
  });

  it('losing focus releases the button and Space without a click', () => {
    const i = input();
    i.down(10, 10);
    i.win.fire('keydown', { code: 'Space' });
    i.win.fire('blur', {});
    expect(i.fishing.intents.mouseDown).toBe(false);
    expect(i.fishing.intents.spaceDown).toBe(false);
    expect(i.take()).toEqual(['mouse-down', 'space-down', 'mouse-cancel', 'space-cancel']);
    i.up();
    expect(i.take()).toEqual([]);
  });
});

describe('FishingInput: keys and wheel', () => {
  it('Space is one press however long it is held, and is left to a focused button', () => {
    const i = input();
    let prevented = 0;
    const preventDefault = () => void prevented++;
    i.win.fire('keydown', { code: 'Space', preventDefault });
    expect(prevented).toBe(1);
    i.win.fire('keydown', { code: 'Space', repeat: true });
    i.win.fire('keydown', { code: 'Space', repeat: true });
    i.win.fire('keyup', { code: 'Space' });
    expect(i.take()).toEqual(['space-down', 'space-up']);
    i.win.fire('keydown', { code: 'Space', target: { tagName: 'BUTTON' }, preventDefault });
    i.win.fire('keydown', { code: 'Space', target: { tagName: 'INPUT' }, preventDefault });
    expect(i.take()).toEqual([]);
    // The browser's own handling of Space on those elements is left alone.
    expect(prevented).toBe(1);
  });

  it('E tightens, Q loosens, R reels in, Z toggles the zoom', () => {
    const i = input();
    i.win.fire('keydown', { code: 'KeyE' });
    i.win.fire('keydown', { code: 'KeyE', repeat: true });
    i.win.fire('keydown', { code: 'KeyQ' });
    expect(i.fishing.intents.takeDragSteps()).toBe(1);
    expect(i.fishing.intents.takeDragSteps()).toBe(0);
    i.win.fire('keydown', { code: 'KeyR' });
    i.win.fire('keydown', { code: 'KeyR', repeat: true });
    i.win.fire('keydown', { code: 'KeyZ' });
    expect(i.take()).toEqual(['retrieve', 'toggle-zoom']);
  });

  it('adds wheel travel up into whole clicks, only while the wheel belongs to the drag', () => {
    const i = input();
    const per = fishingConfig.input.wheelPixelsPerDragStep;
    i.canvas.fire('wheel', { deltaY: -per * 3, deltaMode: 0 });
    expect(i.fishing.intents.takeDragSteps()).toBe(0);
    i.fishing.intents.wheelAdjustsDrag = true;
    // A trackpad swipe: 60 small events that add up to 2.5 clicks, upwards.
    for (let n = 0; n < 60; n++) i.canvas.fire('wheel', { deltaY: (-per * 2.5) / 60, deltaMode: 0 });
    expect(i.fishing.intents.takeDragSteps()).toBe(2);
    // The half click is kept and completed by the next swipe.
    i.canvas.fire('wheel', { deltaY: -per * 0.6, deltaMode: 0 });
    expect(i.fishing.intents.takeDragSteps()).toBe(1);
    // Scrolling down loosens; a wheel that reports lines counts 40 px per line.
    // (0.1 click upwards is still pending, so 2.2 clicks down leave 2 whole ones.)
    i.canvas.fire('wheel', { deltaY: (per / fishingConfig.input.wheelPixelsPerLine) * 2.2, deltaMode: 1 });
    expect(i.fishing.intents.takeDragSteps()).toBe(-2);
    i.canvas.fire('wheel', { deltaY: Number.NaN, deltaMode: 0 });
    expect(i.fishing.intents.takeDragSteps()).toBe(0);
  });

  it('never lets pending clicks exceed the cap', () => {
    const i = input();
    i.fishing.intents.wheelAdjustsDrag = true;
    for (let n = 0; n < 500; n++) i.canvas.fire('wheel', { deltaY: -500, deltaMode: 0 });
    expect(i.fishing.intents.takeDragSteps()).toBe(fishingConfig.input.maxPendingDragSteps);
  });

  it('removes every listener on dispose', () => {
    const i = input();
    expect(i.canvas.count() + i.win.count()).toBe(8);
    i.down(1, 1);
    i.fishing.dispose();
    expect(i.canvas.count() + i.win.count()).toBe(0);
    expect(i.fishing.intents.mouseDown).toBe(false);
    expect(i.fishing.intents.events).toEqual([]);
  });

  it('createIntents gives an empty, inert source', () => {
    const intents = createIntents();
    expect(intents.takeDragSteps()).toBe(0);
    expect(intents.events).toEqual([]);
  });
});
