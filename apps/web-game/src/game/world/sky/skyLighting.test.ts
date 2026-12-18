import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { DirectionalLight } from '@babylonjs/core/Lights/directionalLight';
import { HemisphericLight } from '@babylonjs/core/Lights/hemisphericLight';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { Scene } from '@babylonjs/core/scene';
import { afterAll, describe, expect, it } from 'vitest';
import { fishingConfig } from '../../fishing/fishingConfig';
import { SkyDome } from './skyDome';
import { adaptationTarget } from './adaptation';
import { sampleNumber, skyConfig } from './skyConfig';
import { SkyLighting } from './skyLighting';
import { sunDir, weatherMix, type WeatherId } from './worldTime';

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

  it('keeps the twilight at least as light as the night of the same weather, the cloud deck lit, and no jumps (seed-4 held-out set, review)', () => {
    // As in play: an environment is in, so the fill is not boosted as it is before the first probe.
    const readyEngine = new NullEngine();
    const readyScene = new Scene(readyEngine);
    const readySky = new SkyLighting(readyScene, new DirectionalLight('k', new Vector3(0, -1, 0), readyScene), new HemisphericLight('f', new Vector3(0, 1, 0), readyScene), new SkyDome(readyScene), {
      probeSize: 16,
      refreshS: 30,
      onProblem: () => {},
    });
    readyScene.environmentTexture = { sphericalPolynomial: null, dispose: () => {} } as never;
    expect(readySky.environmentReady).toBe(true);
    // 'half' is half-way from a clear sky to overcast (cover 0.5), as during a weather change.
    const at = (f: number, w: WeatherId | 'half') => {
      const kind = w === 'half' ? 'overcast' : w;
      const amount = w === 'rain' ? 0.7 : 0;
      readySky.setTime(f);
      readySky.setWeather(weatherMix({ kind, intensity: amount, sinceTick: 0, blendTicks: w === 'half' ? 100 : 0, fromKind: w === 'half' ? 'clear' : kind, fromIntensity: amount }, w === 'half' ? 50 : 0));
      readySky.update(1 / 60);
      const l = readySky.look;
      return { weather: l.illuminanceWeather, cloud: l.cloudRadiance, night: l.night, elevation: l.sunElevationDeg };
    };
    const fine = Array.from({ length: 4000 }, (_, i) => i / 4000);
    try {
      for (const w of ['clear', 'overcast', 'rain', 'half'] as const) {
        const looks = fine.map((f) => ({ f, ...at(f, w) }));
        const darkestNight = Math.min(...looks.filter((l) => l.night >= 1).map((l) => l.weather));
        // Before: under cloud no light at all around sunrise (horizontal illuminance 0.000 at −0.4°),
        // and a clear twilight about half the moonlit night.
        for (const l of looks) expect(l.weather, `${w} at ${l.f} (${l.elevation.toFixed(1)}°)`).toBeGreaterThanOrEqual(darkestNight * 0.999);
        // Under cloud the diffuse light is the deck's, so the deck the water mirrors is lit whenever the
        // sun is up (review: the first fix put the missing light in the fill and left the deck dark).
        if (w !== 'clear') for (const l of looks.filter((x) => x.elevation > 0)) expect(l.cloud, `${w} deck at ${l.f}`).toBeGreaterThan(0);
        // No step: 4000 samples a day are 0.6 s of a 40-minute day apart.
        for (let i = 1; i < looks.length; i++) {
          const a = looks[i - 1]!, b = looks[i]!;
          expect(Math.abs(b.weather - a.weather), `${w} light step at ${b.f}`).toBeLessThan(0.02 * Math.max(a.weather, b.weather) + 1e-3);
          expect(Math.abs(b.cloud - a.cloud), `${w} deck step at ${b.f}`).toBeLessThan(0.02 * Math.max(a.cloud, b.cloud, a.weather) + 1e-3);
        }
      }
    } finally {
      readySky.dispose();
      readyScene.dispose();
      readyEngine.dispose();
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

describe('SkyLighting twilight under cloud as seen (backlog row "Ánh sáng nhảy bậc ...", item b, 2026-12-17)', () => {
  // View brightness of the ?fake page's lake view, linear Y over exposure, fitted on fresh probes (Low, SwiftShader,
  // dawn, overcast, rain and half cover, sun −14° to +10°; refitted 2026-12-17 after the probe's harmonics were
  // computed the right way up, before: A 0.0234, B 0.0595 with the deck bringing 0.5): A per unit of the diffuse
  // light the scene actually gets (the deck brings DECK_UP of its radiance to a surface facing up, measured
  // 0.89–0.92 from −12° to +10°), B per unit of the deck's radiance, which the water mirrors. Rough (±38 % over
  // the whole range) but right in the trend from −14° to −7°, where before the cloudTakeoverFromDeg fix the deck
  // was black and the lake fell from 0.0171 to 0.0134 (overcast). Checked from the night's end to sunrise; above
  // it the measured lake is far above the night (overcast 0.030–0.037 at dawn) and the proxy is not good enough
  // to say more.
  const A = 0.0254;
  const B = 0.0591;
  const DECK_UP = 0.9;

  it('never lets the lake under cloud get darker in twilight than at the end of the night (−14°), dawn and dusk', () => {
    const readyEngine = new NullEngine();
    const readyScene = new Scene(readyEngine);
    const readySky = new SkyLighting(readyScene, new DirectionalLight('k', new Vector3(0, -1, 0), readyScene), new HemisphericLight('f', new Vector3(0, 1, 0), readyScene), new SkyDome(readyScene), {
      probeSize: 16,
      refreshS: 30,
      onProblem: () => {},
    });
    readyScene.environmentTexture = { sphericalPolynomial: null, dispose: () => {} } as never;
    const seen = (f: number, w: WeatherId | 'half') => {
      const kind = w === 'half' ? 'overcast' : w;
      const amount = w === 'rain' ? 0.7 : 0;
      const cover = w === 'half' ? 0.5 : 1;
      readySky.setTime(f);
      readySky.setWeather(weatherMix({ kind, intensity: amount, sinceTick: 0, blendTicks: w === 'half' ? 100 : 0, fromKind: w === 'half' ? 'clear' : kind, fromIntensity: amount }, w === 'half' ? 50 : 0));
      readySky.update(1 / 60);
      const l = readySky.look;
      // The settled exposure: the sun-height curve times the adaptation's target.
      const exposure = sampleNumber(skyConfig.exposure, l.sunElevationDeg) * Math.max(1, adaptationTarget(l.illuminanceWeather, l.illuminanceClear, skyConfig.adaptation.share));
      const deck = l.cloudRadiance * Math.min(1, cover / skyConfig.probe.deckMinCover);
      const diffuse = l.illuminanceWeather - l.cloudRadiance * cover + DECK_UP * deck;
      return { y: exposure * (A * diffuse + B * deck), elevation: l.sunElevationDeg, deck: l.cloudRadiance };
    };
    const elevationAt = (f: number) => sunDir(f, skyConfig.sun).elevationDeg;
    try {
      for (const w of ['overcast', 'rain', 'half'] as const) {
        for (const [from, to] of [
          [0.9, 1.1],
          [0.58, 0.72],
        ] as const) {
          const samples = Array.from({ length: 800 }, (_, i) => (from + ((to - from) * i) / 799) % 1).filter((f) => {
            const e = elevationAt(f);
            return e >= -14 && e <= 0;
          });
          const edge = samples.reduce((a, b) => (Math.abs(elevationAt(a) + 14) < Math.abs(elevationAt(b) + 14) ? a : b));
          const night = seen(edge, w);
          for (const f of samples) {
            const s = seen(f, w);
            // Before: overcast at −9° 0.88 of the night's end (rain 0.87), the deck black (radiance 0) below −8°.
            expect(s.y, `${w} at ${s.elevation.toFixed(1)}° (deck ${s.deck.toFixed(3)})`).toBeGreaterThanOrEqual(night.y * 0.99);
          }
          // The −8° regression itself: the deck is already lit there.
          const minus8 = samples.reduce((a, b) => (Math.abs(elevationAt(a) + 8) < Math.abs(elevationAt(b) + 8) ? a : b));
          expect(seen(minus8, w).deck, `${w} deck at −8°`).toBeGreaterThan(0.05);
        }
      }
    } finally {
      readySky.dispose();
      readyScene.dispose();
      readyEngine.dispose();
    }
  });

  it('moves no light at night, by day or under a clear sky (cloudTakeoverFromDeg)', () => {
    expect(skyConfig.cloudTakeoverFromDeg).toBeLessThan(skyConfig.nightFullDeg);
    for (const f of [0.34, 0.8625, 0.7125]) {
      const clear = lookAt(f, 'clear');
      expect(clear.cloud).toBe(0);
    }
  });
});
