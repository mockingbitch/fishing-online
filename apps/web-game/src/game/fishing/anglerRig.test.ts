import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { Scene } from '@babylonjs/core/scene';
import { FishingPhase } from '@ufj/game-protocol';
import { createRigFrame } from '../remote/remoteFishing';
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

const noon: RigLight = { night: 0, skyLight: [1.2, 1.2, 1.1], illuminance: fishingConfig.look.fluorescenceFullAt, keyLight: [4.2, 4, 3.8], skyRadiance: 0.06, weather: { cover: 0 } };
const overcastNoon: RigLight = { night: 0, skyLight: [0.5, 0.5, 0.5], illuminance: 1.1, keyLight: [0.08, 0.08, 0.08], skyRadiance: 0.35, weather: { cover: 1 } };
const night: RigLight = { night: 1, skyLight: [0.2, 0.24, 0.37], illuminance: 0.5, keyLight: [0.35, 0.39, 0.53], skyRadiance: 0.014, weather: { cover: 0 } };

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
    // Cloudy and rainy days as the sky actually lights them (2026-12-08: overcast noon keeps a key of
    // about 0.84 against a mirrored sky near 0.35): the deck scatters the beam, so the back is dark.
    rig.setLight({ ...overcastNoon, keyLight: [0.84, 0.84, 0.84] });
    expect(rig.fishLayer).toBe('dark');
    rig.setLight({ ...overcastNoon, keyLight: [0.5, 0.5, 0.5], weather: { cover: 1 } });
    expect(rig.fishLayer).toBe('dark');
    // A clear sky with the same key glints.
    rig.setLight({ ...overcastNoon, keyLight: [0.84, 0.84, 0.84], weather: { cover: 0 } });
    expect(rig.fishLayer).toBe('bright');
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

describe('AnglerRig, bottom fishing', () => {
  const frameOf = (fields: Partial<ReturnType<typeof createRigFrame>>) => Object.assign(createRigFrame(), fields);
  it('rests the rod on its rests in WAITING, hides the float, bends the tip by tipDy', () => {
    rig.update(frameOf({ status: 'fishing', phase: FishingPhase.WAITING, method: 'bottom', floatX: 0, floatZ: 14 }), 1 / 60);
    const rest = rig.debug();
    expect(rest.bottom.resting).toBe(true);
    expect(rest.floatVisible).toBe(false);
    expect(rest.bottom.sinkerVisible).toBe(false);
    expect(rest.bottom.paintedTipVisible).toBe(true);
    expect(rest.bottom.bellVisible).toBe(true);
    expect(rest.rodElevation).toBeCloseTo(fishingConfig.bottom.restElevationRad, 9);
    // The tip about 2.5 m ahead and 2 m up (proposal 3.4).
    expect(rest.tip.z).toBeGreaterThan(2.3);
    expect(rest.tip.z).toBeLessThan(3);
    expect(rest.tip.y).toBeGreaterThan(1.8);
    expect(rest.tip.y).toBeLessThan(2.3);
    rig.update(frameOf({ status: 'fishing', phase: FishingPhase.BITING, method: 'bottom', floatX: 0, floatZ: 14, tipDy: -0.05 }), 1 / 60);
    const bent = rig.debug();
    expect(bent.tip.y).toBeCloseTo(rest.tip.y - 0.05, 6);
    expect(bent.bottom.tipAtRest.y).toBeCloseTo(rest.tip.y, 6);
  });

  it('hangs a sinker instead of the float while the bottom rod is idle, and keeps the float for float fishing', () => {
    rig.update(frameOf({ status: 'idle', method: 'bottom' }), 1 / 60);
    expect(rig.debug().bottom.sinkerVisible).toBe(true);
    expect(rig.debug().floatVisible).toBe(false);
    expect(rig.debug().bottom.resting).toBe(false);
    rig.update(frameOf({ status: 'idle', method: 'float' }), 1 / 60);
    expect(rig.debug().bottom.sinkerVisible).toBe(false);
    expect(rig.debug().bottom.paintedTipVisible).toBe(false);
    expect(rig.debug().floatVisible).toBe(true);
  });

  it('splashes when the sinker lands', () => {
    const f = frameOf({ status: 'fishing', phase: FishingPhase.WAITING, method: 'bottom', floatX: 0, floatZ: 14 });
    f.cues.push('sinker-landing');
    rig.update(f, 1 / 60);
    expect(rig.debug().bottom.splashVisible).toBe(true);
    f.cues.length = 0;
    for (let i = 0; i < 60; i++) rig.update(f, 1 / 60);
    expect(rig.debug().bottom.splashVisible).toBe(false);
  });
});
