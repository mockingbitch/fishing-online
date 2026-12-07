import { describe, expect, it } from 'vitest';
import { Keyboard } from './keyboard';

function source() {
  const listeners = new Map<string, Set<(event: Event) => void>>();
  return {
    addEventListener: (type: string, listener: (event: Event) => void) => {
      if (!listeners.has(type)) listeners.set(type, new Set());
      listeners.get(type)!.add(listener);
    },
    removeEventListener: (type: string, listener: (event: Event) => void) => {
      listeners.get(type)?.delete(listener);
    },
    fire: (type: string, event: object = {}) => {
      for (const listener of listeners.get(type) ?? []) listener({ preventDefault() {}, ...event } as unknown as Event);
    },
    count: () => [...listeners.values()].reduce((n, set) => n + set.size, 0),
  };
}

describe('Keyboard', () => {
  it('maps WASD, arrows and Shift', () => {
    const src = source();
    const keyboard = new Keyboard(src);
    src.fire('keydown', { code: 'KeyW' });
    src.fire('keydown', { code: 'ArrowLeft' });
    src.fire('keydown', { code: 'ShiftRight' });
    expect(keyboard.keys).toEqual({ forward: true, back: false, left: true, right: false, run: true });
    src.fire('keyup', { code: 'KeyW' });
    expect(keyboard.keys.forward).toBe(false);
    src.fire('keydown', { code: 'KeyS' });
    src.fire('keydown', { code: 'KeyD' });
    expect(keyboard.keys).toMatchObject({ back: true, right: true });
  });

  it('keeps an action held while either of its two keys is down', () => {
    const src = source();
    const keyboard = new Keyboard(src);
    src.fire('keydown', { code: 'KeyW' });
    src.fire('keydown', { code: 'ArrowUp' });
    src.fire('keyup', { code: 'KeyW' });
    expect(keyboard.keys.forward).toBe(true);
    src.fire('keyup', { code: 'ArrowUp' });
    expect(keyboard.keys.forward).toBe(false);
  });

  it('releases everything when the window loses focus', () => {
    const src = source();
    const keyboard = new Keyboard(src);
    src.fire('keydown', { code: 'KeyW' });
    src.fire('keydown', { code: 'ShiftLeft' });
    src.fire('blur');
    expect(keyboard.keys).toEqual({ forward: false, back: false, left: false, right: false, run: false });
  });

  it('ignores keys typed into a text field and keys it does not know', () => {
    const src = source();
    const keyboard = new Keyboard(src);
    src.fire('keydown', { code: 'KeyW', target: { tagName: 'INPUT' } });
    src.fire('keydown', { code: 'KeyQ' });
    expect(keyboard.keys.forward).toBe(false);
    src.fire('keydown', { code: 'KeyW', target: { tagName: 'BUTTON' } });
    expect(keyboard.keys.forward).toBe(true);
  });

  it('stops arrow keys from scrolling the page', () => {
    const src = source();
    new Keyboard(src);
    let prevented = 0;
    src.fire('keydown', { code: 'ArrowDown', preventDefault: () => prevented++ });
    src.fire('keydown', { code: 'KeyS', preventDefault: () => prevented++ });
    expect(prevented).toBe(1);
  });

  it('removes its listeners and releases keys on dispose', () => {
    const src = source();
    const keyboard = new Keyboard(src);
    src.fire('keydown', { code: 'KeyD' });
    expect(src.count()).toBe(3);
    keyboard.dispose();
    expect(src.count()).toBe(0);
    expect(keyboard.keys.right).toBe(false);
  });
});
