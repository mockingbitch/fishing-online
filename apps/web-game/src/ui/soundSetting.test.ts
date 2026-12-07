import { describe, expect, it } from 'vitest';
import { loadMuted, saveMuted } from './soundSetting';

function store(initial: Record<string, string> = {}) {
  const data = new Map(Object.entries(initial));
  return { getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => void data.set(key, value), data };
}

describe('sound setting', () => {
  it('is on by default and for anything unexpected in storage', () => {
    expect(loadMuted(store())).toBe(false);
    expect(loadMuted(store({ 'ufj.muted': 'yes' }))).toBe(false);
    expect(loadMuted(null)).toBe(false);
  });

  it('remembers mute and unmute', () => {
    const s = store();
    saveMuted(true, s);
    expect(s.data.get('ufj.muted')).toBe('1');
    expect(loadMuted(s)).toBe(true);
    saveMuted(false, s);
    expect(loadMuted(s)).toBe(false);
  });

  it('survives storage that throws', () => {
    const broken = {
      getItem: () => {
        throw new Error('blocked');
      },
      setItem: () => {
        throw new Error('full');
      },
    };
    expect(loadMuted(broken)).toBe(false);
    expect(() => saveMuted(true, broken)).not.toThrow();
  });
});
