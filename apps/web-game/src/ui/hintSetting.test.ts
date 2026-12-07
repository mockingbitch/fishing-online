import { describe, expect, it } from 'vitest';
import { CONTROL_HINTS, isControlsHintDone, markControlsHintDone } from './hintSetting';

function store(initial: Record<string, string> = {}) {
  const data = new Map(Object.entries(initial));
  return { getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => void data.set(key, value), data };
}

describe('controls hint', () => {
  it('has one line about reading the water: what each sign means, and nothing about where signs are', () => {
    const lines = CONTROL_HINTS.filter((hint) => /water/i.test(hint.keys));
    expect(lines).toHaveLength(1);
    const text = lines[0]!.action;
    expect(text).toMatch(/bubbles: carp/);
    expect(text).toMatch(/tiny rings: tilapia/);
    expect(text).toMatch(/swirl by the reeds: grass carp/);
    // ("arrows" are the arrow keys of the movement line.)
    expect(CONTROL_HINTS.some((hint) => /marker|indicator|minimap|compass|points? to/i.test(`${hint.keys} ${hint.action}`))).toBe(false);
  });

  it('is shown once more to a player who dismissed the hint before this line existed, then never again', () => {
    const s = store({ 'ufj.controlsHintDone': '1' });
    expect(isControlsHintDone(s)).toBe(false);
    markControlsHintDone(s);
    expect(isControlsHintDone(s)).toBe(true);
    expect(isControlsHintDone(null)).toBe(false);
  });
});
