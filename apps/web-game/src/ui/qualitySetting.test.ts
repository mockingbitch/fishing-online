import { describe, expect, it } from 'vitest';
import { DEFAULT_QUALITY } from '../game/quality';
import { loadQuality, saveQuality, type KeyValueStore } from './qualitySetting';

function memoryStore(initial: Record<string, string> = {}): KeyValueStore & { data: Record<string, string> } {
  const data = { ...initial };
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

describe('quality setting', () => {
  it('round-trips a preset through storage', () => {
    const store = memoryStore();
    saveQuality('low', store);
    expect(loadQuality(store)).toBe('low');
    saveQuality('high', store);
    expect(loadQuality(store)).toBe('high');
  });

  it('falls back to the default when nothing or something invalid is saved', () => {
    expect(loadQuality(memoryStore())).toBe(DEFAULT_QUALITY);
    expect(loadQuality(memoryStore({ 'ufj.quality': 'ultra' }))).toBe(DEFAULT_QUALITY);
    expect(loadQuality(null)).toBe(DEFAULT_QUALITY);
  });

  it('survives storage that throws', () => {
    expect(loadQuality(broken)).toBe(DEFAULT_QUALITY);
    expect(() => saveQuality('low', broken)).not.toThrow();
  });
});
