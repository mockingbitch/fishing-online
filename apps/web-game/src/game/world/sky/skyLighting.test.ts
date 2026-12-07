import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { DirectionalLight } from '@babylonjs/core/Lights/directionalLight';
import { HemisphericLight } from '@babylonjs/core/Lights/hemisphericLight';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { Scene } from '@babylonjs/core/scene';
import { afterAll, describe, expect, it } from 'vitest';
import { fishingConfig } from '../../fishing/fishingConfig';
import { SkyDome } from './skyDome';
import { SkyLighting } from './skyLighting';
import { weatherMix, type WeatherId } from './worldTime';

const engine = new NullEngine();
const scene = new Scene(engine);
const key = new DirectionalLight('key', new Vector3(0, -1, 0), scene);
const fill = new HemisphericLight('fill', new Vector3(0, 1, 0), scene);
const dome = new SkyDome(scene);
const sky = new SkyLighting(scene, key, fill, dome, { probeSize: 16, refreshS: 30, onProblem: () => {} });
afterAll(() => {
  sky.dispose();
  dome.dispose();
  scene.dispose();
  engine.dispose();
});

function lookAt(dayFrac: number, weather: WeatherId) {
  const amount = weather === 'rain' ? 0.7 : 0;
  sky.setTime(dayFrac);
  sky.setWeather(weatherMix({ kind: weather, intensity: amount, sinceTick: 0, blendTicks: 0, fromKind: weather, fromIntensity: amount }, 0));
  sky.update(1 / 60);
  const l = sky.look;
  return { weather: l.illuminanceWeather, clear: l.illuminanceClear, cloud: l.cloudRadiance, adaptation: l.adaptation, exposure: scene.imageProcessingConfiguration.exposure, night: l.night };
}

const FRACS = Array.from({ length: 100 }, (_, i) => i / 100);

describe('SkyLighting light under cloud (design phase-6-readability 2.3, review)', () => {
  it('never lights the scene more under cloud or rain than under a clear sky at the same sun height', () => {
    for (const f of FRACS) {
      const clear = lookAt(f, 'clear');
      for (const w of ['overcast', 'rain'] as const) {
        const cloudy = lookAt(f, w);
        expect(cloudy.weather, `${w} at ${f}`).toBeLessThanOrEqual(clear.weather + 1e-9);
      }
    }
  });

  it('never lowers the exposure for bad weather: the adaptation is at least 1', () => {
    for (const f of FRACS) for (const w of ['clear', 'overcast', 'rain'] as const) expect(lookAt(f, w).adaptation, `${w} at ${f}`).toBeGreaterThanOrEqual(1);
  });

  it('by day keeps calm water mirroring the cloud deck darker than a white diffuse surface under it', () => {
    for (const f of FRACS) {
      for (const w of ['overcast', 'rain'] as const) {
        const l = lookAt(f, w);
        if (l.night > 0.01) continue;
        // A white surface facing up gets the whole budget; calm water mirrors waterReflectance of the deck.
        expect(fishingConfig.night.waterReflectance * l.cloud, `${w} at ${f}`).toBeLessThan(l.weather);
      }
    }
  });
});
