import { Constants } from '@babylonjs/core/Engines/constants';
import { RawTexture } from '@babylonjs/core/Materials/Textures/rawTexture';
import { Texture } from '@babylonjs/core/Materials/Textures/texture';
import { Color4 } from '@babylonjs/core/Maths/math.color';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { GPUParticleSystem } from '@babylonjs/core/Particles/gpuParticleSystem';
import '@babylonjs/core/Particles/webgl2ParticleSystem';
import '@babylonjs/core/Particles/EmitterTypes/boxParticleEmitter';
import type { Scene } from '@babylonjs/core/scene';
import { rainConfig } from './rainConfig';

/** A soft vertical streak: narrow across, fading at both ends. */
function streakTexture(scene: Scene): RawTexture {
  const width = 8;
  const height = 32;
  const data = new Uint8Array(width * height * 4);
  for (let y = 0; y < height; y++) {
    const v = (y + 0.5) / height;
    const along = Math.sin(Math.PI * v) ** 0.7;
    for (let x = 0; x < width; x++) {
      const u = ((x + 0.5) / width) * 2 - 1;
      const across = Math.exp(-u * u * 4);
      const i = (y * width + x) * 4;
      data[i] = data[i + 1] = data[i + 2] = 255;
      data[i + 3] = Math.round(255 * along * across);
    }
  }
  const texture = RawTexture.CreateRGBATexture(data, width, height, scene, false, false, Texture.BILINEAR_SAMPLINGMODE);
  texture.name = 'rain-streak';
  return texture;
}

/**
 * Falling rain as GPU particles in a box that follows the player. High preset only
 * (decision 1); where GPU particles are not supported there are none, and the rain is
 * still on the water (RainRipplesPlugin) and in the ambience.
 */
export class RainParticles {
  private readonly system: GPUParticleSystem;
  private readonly texture: RawTexture;
  private readonly emitter = new Vector3();
  private readonly color = new Color4();
  private started = false;

  /**
   * Null when the device has no GPU particles, or they could not be made: rain is then on
   * the water and in the ambience only. Never throws.
   */
  static create(scene: Scene): RainParticles | null {
    if (!GPUParticleSystem.IsSupported) return null;
    try {
      return new RainParticles(scene);
    } catch (error) {
      console.warn('[rain] GPU particles could not be made; rain shows on the water only.', error);
      return null;
    }
  }

  private constructor(scene: Scene) {
    const c = rainConfig.particles;
    this.texture = streakTexture(scene);
    const system = new GPUParticleSystem('rain', { capacity: c.capacity }, scene);
    system.particleTexture = this.texture;
    system.emitter = this.emitter;
    const down = new Vector3(0, -c.fallSpeedMs, 0);
    system.createBoxEmitter(down, new Vector3(0.6, -c.fallSpeedMs, 0.3), new Vector3(-c.boxHalfWidthM, 0, -c.boxHalfWidthM), new Vector3(c.boxHalfWidthM, c.boxHeightM, c.boxHalfWidthM));
    system.minEmitPower = system.maxEmitPower = 1;
    const lifeS = (c.boxHeightM + 1) / c.fallSpeedMs;
    system.minLifeTime = lifeS * 0.8;
    system.maxLifeTime = lifeS;
    system.minSize = system.maxSize = c.widthM;
    system.minScaleX = system.maxScaleX = 1;
    system.minScaleY = system.maxScaleY = c.lengthM / c.widthM;
    system.billboardMode = Constants.PARTICLES_BILLBOARDMODE_STRETCHED;
    system.isBillboardBased = true;
    system.blendMode = GPUParticleSystem.BLENDMODE_STANDARD;
    system.gravity.set(0, 0, 0);
    system.emitRate = 0;
    system.updateSpeed = 1 / 60;
    this.system = system;
  }

  /**
   * @param amount rain drawn, 0..1
   * @param lightLevel brightness of the lake relative to midday: drops are dim at night
   * @param paused diagnostics (pictures): the drops stand still, so two renders of one moment match
   */
  update(amount: number, lightLevel: number, focusX: number, focusY: number, focusZ: number, paused = false): void {
    const c = rainConfig.particles;
    this.system.updateSpeed = paused ? 0 : 1 / 60;
    this.emitter.set(focusX, focusY, focusZ);
    this.system.emitRate = amount > 0.01 ? c.emitRatePerS * amount : 0;
    const light = Math.max(0.12, Math.min(1, lightLevel));
    this.color.set(c.color[0] * light, c.color[1] * light, c.color[2] * light, c.color[3]);
    this.system.color1.copyFrom(this.color);
    this.system.color2.copyFrom(this.color);
    this.system.colorDead.set(this.color.r, this.color.g, this.color.b, 0);
    if (amount > 0.01 && !this.started) {
      this.system.start();
      this.started = true;
    } else if (amount <= 0.01 && this.started && this.system.getActiveCount() === 0) {
      this.system.stop();
      this.started = false;
    }
  }

  get activeCount(): number {
    return this.started ? this.system.getActiveCount() : 0;
  }

  dispose(): void {
    try {
      this.system.dispose(false);
    } catch (error) {
      // A system disposed before its first frame has no draw wrappers yet (Babylon 9.38); nothing is left to free.
      console.warn('[rain] particle system dispose failed', error);
    }
    this.texture.dispose();
  }
}
