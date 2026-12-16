import type { AbstractEngine } from '@babylonjs/core/Engines/abstractEngine';
import { EffectWrapper } from '@babylonjs/core/Materials/effectRenderer.pure';

/**
 * Keeps Babylon's HDRFiltering shader compiled between two sky probes.
 *
 * HDRFiltering.prefilter() builds an EffectWrapper for its shader and disposes it when it is done.
 * The engine shares compiled effects by name and defines, counting references, so the last
 * dispose releases the program and the next probe compiles and links it again (on SwiftShader
 * a 450–550 ms wait for the link, once per probe). Holding one reference to an effect with the
 * same name and defines keeps the program alive: prefilter() then finds it in the engine's cache
 * and its own dispose only drops its reference. Nothing internal is touched; if a Babylon update
 * changed the shader's name or defines, the held effect would simply not be found and every
 * probe would compile as before (hdrFilterHold.test.ts checks that it is found).
 *
 * The defines mirror HDRFiltering._createEffect (Babylon 9.38): GAMMA_INPUT for a texture in
 * gamma space, then NUM_SAMPLES as an unsigned literal.
 */
export class HdrFilterHold {
  private held: EffectWrapper | null = null;
  private heldKey = '';

  constructor(private readonly engine: AbstractEngine) {}

  /** The defines HDRFiltering compiles its shader with for this quality and input. */
  static defines(quality: number, gammaSpace: boolean): string[] {
    const defines: string[] = [];
    if (gammaSpace) defines.push('#define GAMMA_INPUT');
    defines.push(`#define NUM_SAMPLES ${quality}u`);
    return defines;
  }

  /**
   * Holds the shader HDRFiltering will use for this quality and input; a different one replaces
   * the one held. Call before prefilter(): the first call starts the compile that prefilter() then waits for.
   */
  hold(quality: number, gammaSpace: boolean): void {
    if (this.engine.isWebGPU) return;
    const defines = HdrFilterHold.defines(quality, gammaSpace);
    const key = defines.join('\n');
    if (this.held && this.heldKey === key && !this.held.effect.isDisposed) return;
    this.release();
    this.held = new EffectWrapper({
      engine: this.engine,
      name: 'hdrFiltering',
      vertexShader: 'hdrFiltering',
      fragmentShader: 'hdrFiltering',
      samplerNames: ['inputTexture'],
      uniformNames: ['vSampleDirections', 'vWeights', 'up', 'right', 'front', 'vFilteringInfo', 'hdrScale', 'alphaG'],
      useShaderStore: true,
      defines,
      extraInitializationsAsync: async () => {
        await Promise.all([import('@babylonjs/core/Shaders/hdrFiltering.vertex'), import('@babylonjs/core/Shaders/hdrFiltering.fragment')]);
      },
    });
    this.heldKey = key;
  }

  /** The effect held, for tests and diagnostics. */
  get effect() {
    return this.held?.effect ?? null;
  }

  /** Drops the reference: the program is released once no prefilter uses it. */
  release(): void {
    this.held?.dispose(true);
    this.held = null;
    this.heldKey = '';
  }
}
