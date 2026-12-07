import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { Scene } from '@babylonjs/core/scene';
import { afterAll, describe, expect, it } from 'vitest';
import { Mannequin } from '../player/mannequin';
import { AnglerRig, fishLayerIsBright, type RigLight } from './anglerRig';
import { fishingConfig } from './fishingConfig';

const engine = new NullEngine();
const scene = new Scene(engine);
const mannequin = new Mannequin(scene);
const rig = new AnglerRig({
  scene,
  name: 'test',
  mannequin,
  player: { position: { x: 0, y: 0, z: 0 }, facing: 0 },
  gear: { rodPowerN: 40, slackTensionN: 1 },
  groundHeight: () => 0,
  waterLevel: 0,
  lineSegments: 8,
  ripples: 2,
});
afterAll(() => {
  rig.dispose();
  mannequin.dispose();
  scene.dispose();
  engine.dispose();
});

const noon: RigLight = { night: 0, skyLight: [1.2, 1.2, 1.1], illuminance: fishingConfig.look.fluorescenceFullAt, keyLight: [4.2, 4, 3.8], skyRadiance: 0.06 };
const overcastNoon: RigLight = { night: 0, skyLight: [0.5, 0.5, 0.5], illuminance: 1.1, keyLight: [0.08, 0.08, 0.08], skyRadiance: 0.35 };
const night: RigLight = { night: 1, skyLight: [0.2, 0.24, 0.37], illuminance: 0.5, keyLight: [0.35, 0.39, 0.53], skyRadiance: 0.014 };

describe('AnglerRig.setLight', () => {
  it('switches the glow stick on once night passes glowFrom, and off by day', () => {
    rig.setLight(noon);
    expect(rig.glowStickOn).toBe(false);
    rig.setLight({ ...night, night: fishingConfig.night.glowFrom + 0.01 });
    expect(rig.glowStickOn).toBe(true);
    rig.setLight({ ...night, night: fishingConfig.night.glowFrom - 0.01 });
    expect(rig.glowStickOn).toBe(false);
  });

  it('chooses the hooked fish layer by glints against the mirrored sky, not by the hour', () => {
    rig.setLight(noon);
    expect(rig.fishLayer).toBe('bright');
    rig.setLight(overcastNoon);
    expect(rig.fishLayer).toBe('dark');
    rig.setLight(night);
    expect(rig.fishLayer).toBe('bright');
    // Night under a bright mirrored sky and no direct light: dark, whatever the hour says.
    rig.setLight({ ...night, keyLight: [0, 0, 0], skyRadiance: 0.05 });
    expect(rig.fishLayer).toBe('dark');
    expect(fishLayerIsBright(0.2, 0.1)).toBe(true);
    expect(fishLayerIsBright(0.1, 0.2)).toBe(false);
  });

  it('lets the fluorescent paint glow in proportion to daylight and not at all at night', () => {
    rig.setLight(noon);
    const full = rig.fluorescence;
    expect(full).toBeGreaterThan(0);
    rig.setLight({ ...noon, illuminance: fishingConfig.look.fluorescenceFullAt / 2 });
    expect(rig.fluorescence).toBeCloseTo(full / 2, 6);
    rig.setLight(night);
    expect(rig.fluorescence).toBe(0);
  });

  it('gives the white float body no glow of its own', () => {
    rig.setLight(noon);
    const body = scene.getMaterialByName('test-float-body');
    expect(body).not.toBeNull();
    const emissive = (body as unknown as { emissiveColor: { r: number; g: number; b: number } }).emissiveColor;
    expect(emissive.r + emissive.g + emissive.b).toBe(0);
  });
});
