import { ShaderStore } from '@babylonjs/core/Engines/shaderStore';

/**
 * Babylon's SkyMaterial (9.38) squares the Henyey-Greenstein asymmetry as `pow(g,2.0)`. With
 * `cloudiness > 0` (the probe's sky, skyDome.ts) it is called with the constant CLOUD_G_BACK = -0.5,
 * and GLSL leaves pow() of a negative base undefined. SwiftShader (headless Chromium) returns 0.25;
 * the GTX 1080 under Mesa nouveau returns NaN, through Firefox and through Chromium with the GPU
 * alike, and the raw-HDR clamp turns NaN into 0: the probe's whole sky came out black, so the far
 * water (which mirrors the horizon) lost its sky reflection and the lake's diffuse light dropped
 * (found 2026-12-15 as a "Firefox only" darker far lake; other hardware drivers were not checked).
 *
 * `pow(abs(g),2.0)` is the same operation for every g >= 0 (the Mie term, g = 0.8, is untouched)
 * and gives the 0.25 the forgiving drivers already computed for g = -0.5.
 */
const SQUARED_G = /pow\(g,2\.0\)/g;
const FIXED = 'pow(abs(g),2.0)';

/** The sky fragment shader with every `pow(g,2.0)` made defined for negative g; also how many there were. */
export function defineSkyPow(source: string): { source: string; replaced: number } {
  let replaced = 0;
  const fixed = source.replace(SQUARED_G, () => {
    replaced++;
    return FIXED;
  });
  return { source: fixed, replaced };
}

let warned = false;

/**
 * Puts the fixed sky fragment shader in Babylon's shader store, before any SkyMaterial compiles.
 * Built from the module's original text every time, so calling it again changes nothing.
 * @param shader the `skyPixelShader` export of `@babylonjs/materials/sky/sky.fragment`
 */
export function installSkyShaderFix(shader: { name: string; shader: string }): void {
  const { source, replaced } = defineSkyPow(shader.shader);
  if (replaced === 0) {
    // A Babylon update changed the shader; the sky still draws on most drivers (babylonVersions.test.ts pins the version).
    if (!warned) console.warn('[sky] SkyMaterial shader no longer has pow(g,2.0); the Firefox probe fix was not applied');
    warned = true;
    return;
  }
  ShaderStore.ShadersStore[shader.name] = source;
}
