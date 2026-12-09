import { describe, expect, it } from 'vitest';
import { installPreloadRecovery, PRELOAD_RELOAD_KEY, PRELOAD_RELOAD_WINDOW_MS } from './preloadRecovery';

function setup(stored: Record<string, string> = {}) {
  const listeners: ((event: Event) => void)[] = [];
  const target = {
    addEventListener: (_: 'vite:preloadError', l: (event: Event) => void) => listeners.push(l),
    removeEventListener: (_: 'vite:preloadError', l: (event: Event) => void) => listeners.splice(listeners.indexOf(l), 1),
  };
  const store = { getItem: (k: string) => stored[k] ?? null, setItem: (k: string, v: string) => void (stored[k] = v) };
  let reloads = 0;
  let clock = 1_000_000;
  const remove = installPreloadRecovery(target, store, () => reloads++, () => clock);
  const fire = () => {
    const event = { defaultPrevented: false, preventDefault() { this.defaultPrevented = true; } };
    for (const l of [...listeners]) l(event as unknown as Event);
    return event.defaultPrevented;
  };
  return { fire, remove, stored, reloads: () => reloads, advance: (ms: number) => (clock += ms), listeners };
}

describe('installPreloadRecovery', () => {
  it('reloads once on the first failed chunk and swallows the error', () => {
    const s = setup();
    expect(s.fire()).toBe(true);
    expect(s.reloads()).toBe(1);
    expect(s.stored[PRELOAD_RELOAD_KEY]).toBe('1000000');
  });

  it('does not reload again soon after: the error reaches the error boundary', () => {
    const s = setup({ [PRELOAD_RELOAD_KEY]: '1000000' });
    s.advance(PRELOAD_RELOAD_WINDOW_MS - 1);
    expect(s.fire()).toBe(false);
    expect(s.reloads()).toBe(0);
  });

  it('reloads again once the window has passed (a later deploy)', () => {
    const s = setup({ [PRELOAD_RELOAD_KEY]: '1000000' });
    s.advance(PRELOAD_RELOAD_WINDOW_MS);
    expect(s.fire()).toBe(true);
    expect(s.reloads()).toBe(1);
  });

  it('without storage never reloads (no loop guard)', () => {
    const listeners: ((event: Event) => void)[] = [];
    let reloads = 0;
    installPreloadRecovery({ addEventListener: (_, l) => listeners.push(l), removeEventListener: () => {} }, null, () => reloads++);
    const event = { preventDefault: () => { throw new Error('must not prevent'); } };
    listeners[0]?.(event as unknown as Event);
    expect(reloads).toBe(0);
  });

  it('removes its listener', () => {
    const s = setup();
    s.remove();
    expect(s.listeners.length).toBe(0);
  });
});
