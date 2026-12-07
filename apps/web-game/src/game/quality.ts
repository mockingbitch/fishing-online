export type QualityLevel = 'low' | 'high';

export const QUALITY_LEVELS: readonly QualityLevel[] = ['low', 'high'];

export const DEFAULT_QUALITY: QualityLevel = 'high';

export interface QualityPreset {
  /** Sun shadows from the character, trees and props. */
  shadows: boolean;
  shadowMapSize: number;
  /** Bloom and FXAA. Tone mapping stays on in every preset so colours do not change. */
  postProcessing: boolean;
  /** Side of the generated ripple normal map, pixels. */
  waterNormalSize: number;
  waterAnisotropy: number;
  /** Share of the placed trees and reed clumps that is drawn. */
  vegetationShare: number;
  /** Which file of a prop is loaded: 0 is the full model, 1 its first reduced level. */
  propLod: 0 | 1;
  /** Upper bound for devicePixelRatio. */
  maxDeviceRatio: number;
  /** Side of one face of the sky probe that lights the lake (image-based light), pixels. Every preset has one: the water is seen almost only through it. */
  skyProbeSize: number;
  /** Seconds between two sky probes. */
  probeRefreshS: number;
  /** Falling rain drops (GPU particles). Ripples on the water and the sound of rain are in every preset. */
  rainParticles: boolean;
}

export const QUALITY_PRESETS: Record<QualityLevel, QualityPreset> = {
  low: {
    shadows: false,
    shadowMapSize: 0,
    postProcessing: false,
    waterNormalSize: 128,
    waterAnisotropy: 1,
    vegetationShare: 0.5,
    propLod: 1,
    maxDeviceRatio: 1,
    skyProbeSize: 32,
    probeRefreshS: 30,
    rainParticles: false,
  },
  high: {
    shadows: true,
    shadowMapSize: 2048,
    postProcessing: true,
    waterNormalSize: 256,
    waterAnisotropy: 16,
    vegetationShare: 1,
    propLod: 0,
    maxDeviceRatio: 2,
    skyProbeSize: 64,
    probeRefreshS: 30,
    rainParticles: true,
  },
};

export function isQualityLevel(value: unknown): value is QualityLevel {
  return value === 'low' || value === 'high';
}
