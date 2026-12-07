import { describe, expect, it } from 'vitest';
import { CONTROL_HINTS, isControlsHintDone, markControlsHintDone } from './hintSetting';
import { worldNoticeText } from './noticeText';
import { readSetting, writeSetting, type KeyValueStore } from './storage';

function memoryStore(): KeyValueStore & { data: Record<string, string> } {
  const data: Record<string, string> = {};
  return { data, getItem: (key) => data[key] ?? null, setItem: (key, value) => void (data[key] = value) };
}
const broken: KeyValueStore = {
  getItem() {
    throw new Error('SecurityError');
  },
  setItem() {
    throw new Error('QuotaExceededError');
  },
};

describe('settings storage', () => {
  it('reads back what it wrote', () => {
    const store = memoryStore();
    expect(readSetting('k', store)).toBeNull();
    expect(writeSetting('k', 'v', store)).toBe(true);
    expect(readSetting('k', store)).toBe('v');
  });

  it('never throws when storage is missing or broken', () => {
    expect(readSetting('k', broken)).toBeNull();
    expect(writeSetting('k', 'v', broken)).toBe(false);
    expect(readSetting('k', null)).toBeNull();
    expect(writeSetting('k', 'v', null)).toBe(false);
  });
});

describe('controls hint', () => {
  it('is shown until it is marked done, and never again afterwards', () => {
    const store = memoryStore();
    expect(isControlsHintDone(store)).toBe(false);
    markControlsHintDone(store);
    expect(isControlsHintDone(store)).toBe(true);
    // A new page load reads the same storage.
    expect(isControlsHintDone({ ...store })).toBe(true);
  });

  it('is shown again rather than failing when storage is broken', () => {
    expect(() => markControlsHintDone(broken)).not.toThrow();
    expect(isControlsHintDone(broken)).toBe(false);
  });

  it('names every control the game has', () => {
    const text = CONTROL_HINTS.map((hint) => `${hint.keys} ${hint.action}`).join(' | ');
    for (const word of ['W A S D', 'arrows', 'Shift', 'run', 'Drag', 'look', 'Wheel', 'zoom']) expect(text).toContain(word);
  });
});

describe('worldNoticeText', () => {
  it('says nothing when everything loaded', () => {
    expect(worldNoticeText([])).toBeNull();
  });

  it('names what failed and that the game goes on', () => {
    expect(worldNoticeText(['lighting'])).toBe('Could not load: lighting. You can keep playing; reload the page to try again.');
    expect(worldNoticeText(['lighting', 'sky'])).toContain('lighting and sky.');
    expect(worldNoticeText(['lighting', 'sky', 'ground texture'])).toContain('lighting, sky and ground texture.');
  });
});
