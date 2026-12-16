import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { HDRFiltering } from '@babylonjs/core/Materials/Textures/Filtering/hdrFiltering';
import type { EffectWrapper } from '@babylonjs/core/Materials/effectRenderer';
import { afterEach, describe, expect, it } from 'vitest';
import { HdrFilterHold } from './hdrFilterHold';

/** HDRFiltering builds its effect in _createEffect(texture), called by prefilter(); reached here only to check that the held effect is the one it gets. */
type FilterInternals = { _createEffect(texture: { gammaSpace: boolean }): EffectWrapper };

const engines: NullEngine[] = [];
afterEach(() => {
  for (const engine of engines.splice(0)) engine.dispose();
});

function compiled(engine: NullEngine): string[] {
  return Object.keys((engine as unknown as { _compiledEffects: Record<string, unknown> })._compiledEffects).filter((key) => key.startsWith('hdrFiltering'));
}

describe('HdrFilterHold (sky probe filter shader kept between probes)', () => {
  for (const gammaSpace of [false, true]) {
    it(`hands HDRFiltering the effect it holds, so a probe does not compile it again (gammaSpace ${gammaSpace})`, () => {
      const engine = new NullEngine();
      engines.push(engine);
      const hold = new HdrFilterHold(engine);
      hold.hold(256, gammaSpace);
      const held = hold.effect;
      expect(held).not.toBeNull();
      // Three probes in a row, each with a new HDRFiltering as skyLighting.makeProbe does.
      for (let probe = 0; probe < 3; probe++) {
        const wrapper = (new HDRFiltering(engine, { quality: 256 }) as unknown as FilterInternals)._createEffect({ gammaSpace });
        expect(wrapper.effect, `probe ${probe}`).toBe(held);
        wrapper.dispose();
        expect(held!.isDisposed, `probe ${probe}`).toBe(false);
      }
      expect(compiled(engine)).toHaveLength(1);
      // Released with the sky: the program goes with the last reference.
      hold.release();
      expect(held!.isDisposed).toBe(true);
      expect(compiled(engine)).toHaveLength(0);
    });
  }

  it('replaces the held effect when the quality changes, without leaving the old one compiled', () => {
    const engine = new NullEngine();
    engines.push(engine);
    const hold = new HdrFilterHold(engine);
    hold.hold(32, false);
    const first = hold.effect;
    hold.hold(32, false);
    expect(hold.effect).toBe(first);
    hold.hold(256, false);
    expect(first!.isDisposed).toBe(true);
    expect(hold.effect).not.toBe(first);
    expect(compiled(engine)).toHaveLength(1);
    hold.release();
    expect(compiled(engine)).toHaveLength(0);
  });

  it('without a hold, the effect goes with each probe (what the hold prevents)', () => {
    const engine = new NullEngine();
    engines.push(engine);
    const wrapper = (new HDRFiltering(engine, { quality: 256 }) as unknown as FilterInternals)._createEffect({ gammaSpace: false });
    const effect = wrapper.effect;
    wrapper.dispose();
    expect(effect.isDisposed).toBe(true);
    expect(compiled(engine)).toHaveLength(0);
  });
});
