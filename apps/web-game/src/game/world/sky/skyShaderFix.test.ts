import { ShaderStore } from '@babylonjs/core/Engines/shaderStore';
import { skyPixelShader } from '@babylonjs/materials/sky/sky.fragment';
import { describe, expect, it } from 'vitest';
import { defineSkyPow, installSkyShaderFix } from './skyShaderFix';

describe('SkyMaterial pow fix', () => {
  it('finds both squares of g in the installed SkyMaterial shader (a Babylon update that moves them fails here)', () => {
    const { source, replaced } = defineSkyPow(skyPixelShader.shader);
    expect(replaced).toBe(2);
    expect(source).not.toContain('pow(g,2.0)');
    expect(source).toContain('pow(abs(g),2.0)');
    // The negative asymmetry that made the probe NaN is still what the cloud phase uses.
    expect(source).toContain('hgPhase(cosTheta,CLOUD_G_BACK)');
  });

  it('changes nothing else in the shader', () => {
    const { source } = defineSkyPow(skyPixelShader.shader);
    expect(source.replaceAll('pow(abs(g),2.0)', 'pow(g,2.0)')).toBe(skyPixelShader.shader);
  });

  it('puts the fixed shader in the store, and is idempotent', () => {
    installSkyShaderFix(skyPixelShader);
    const once = ShaderStore.ShadersStore[skyPixelShader.name];
    installSkyShaderFix(skyPixelShader);
    expect(ShaderStore.ShadersStore[skyPixelShader.name]).toBe(once);
    expect(once).toBe(defineSkyPow(skyPixelShader.shader).source);
  });

  it('leaves the store alone when the shader has nothing to fix', () => {
    const name = 'skyFixTestPixelShader';
    ShaderStore.ShadersStore[name] = 'untouched';
    installSkyShaderFix({ name, shader: 'void main(void) {}' });
    expect(ShaderStore.ShadersStore[name]).toBe('untouched');
    delete ShaderStore.ShadersStore[name];
  });
});
