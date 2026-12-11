import { describe, expect, it } from 'vitest';
import { CONTROL_HINTS, controlHints, isControlsHintDone, markControlsHintDone } from './hintSetting';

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

  it('says "by the reeds" only where the zone has reed beds', () => {
    const water = (hasReeds: boolean) => controlHints(hasReeds).find((hint) => /water/i.test(hint.keys))!.action;
    expect(water(true)).toMatch(/swirl by the reeds: grass carp/);
    expect(water(false)).not.toMatch(/reed/i);
    expect(water(false)).toMatch(/a slow swirl: grass carp/);
    expect(water(false)).toMatch(/bubbles: carp/);
    expect(controlHints(false)).toHaveLength(CONTROL_HINTS.length);
  });

  it('is shown once more to a player who dismissed the hint before this line existed, then never again', () => {
    const s = store({ 'ufj.controlsHintDone': '1' });
    expect(isControlsHintDone(s)).toBe(false);
    markControlsHintDone(s);
    expect(isControlsHintDone(s)).toBe(true);
    expect(isControlsHintDone(null)).toBe(false);
  });
});
