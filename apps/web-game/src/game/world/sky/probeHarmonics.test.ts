import { CubeMapToSphericalPolynomialTools } from '@babylonjs/core/Misc/HighDynamicRange/cubemapToSphericalPolynomial';
import type { SphericalPolynomial } from '@babylonjs/core/Maths/sphericalPolynomial';
import { describe, expect, it } from 'vitest';
import { environmentLight, probeSphericalPolynomial } from './probeHarmonics';

type Dir = readonly [number, number, number];
type Radiance = (x: number, y: number, z: number) => number;

const SIZE = 32;

/**
 * Direction of the centre of texel (col, row) of a WebGL cube face, as the OpenGL ES 3.0 spec lays the
 * faces out (section 3.8.10, table 3.21: major axis, sc, tc; s and t run with column and row, and readPixels
 * returns row t = 0 first). Independent of Babylon's own face table.
 */
function glDirection(face: number, col: number, row: number, size: number): Dir {
  const sc = (2 * (col + 0.5)) / size - 1;
  const tc = (2 * (row + 0.5)) / size - 1;
  switch (face) {
    case 0:
      return [1, -tc, -sc];
    case 1:
      return [-1, -tc, sc];
    case 2:
      return [sc, 1, tc];
    case 3:
      return [sc, -1, -tc];
    case 4:
      return [sc, -tc, 1];
    default:
      return [-sc, -tc, -1];
  }
}

/**
 * The faces a ReflectionProbe stores for a sky of this radiance (world directions): the world mirrored in y
 * (found with a probe of a synthetic sphere on SwiftShader and on the GPU, 2026-12-17: for a sky bright above
 * the horizon the side faces' rows t < 0.5 are dark and the +Y face is dark, the −Y face bright).
 */
function probeFaces(radiance: Radiance, size = SIZE, bytes = false): (Float32Array | Uint8Array)[] {
  const faces: (Float32Array | Uint8Array)[] = [];
  for (let face = 0; face < 6; face++) {
    const data = bytes ? new Uint8Array(size * size * 4) : new Float32Array(size * size * 4);
    for (let row = 0; row < size; row++) {
      for (let col = 0; col < size; col++) {
        const [x, y, z] = glDirection(face, col, row, size);
        const n = Math.hypot(x, y, z);
        const v = radiance(x / n, -y / n, z / n);
        const i = (row * size + col) * 4;
        const stored = bytes ? Math.round(v * 255) : v;
        data[i] = data[i + 1] = data[i + 2] = stored;
        data[i + 3] = bytes ? 255 : 1;
      }
    }
    faces.push(data);
  }
  return faces;
}

/**
 * Order-2 spherical-harmonic irradiance / π of a radiance (what an ideal probe's diffuse light gives a
 * white Lambert surface facing `n`), by integrating on a fine latitude-longitude grid: no cube, no Babylon.
 */
function reference(radiance: Radiance, n: Dir): number {
  const basis = (x: number, y: number, z: number) => [0.282095, 0.488603 * y, 0.488603 * z, 0.488603 * x, 1.092548 * x * y, 1.092548 * y * z, 0.315392 * (3 * z * z - 1), 1.092548 * x * z, 0.546274 * (x * x - y * y)];
  const lobe = [Math.PI, (2 * Math.PI) / 3, (2 * Math.PI) / 3, (2 * Math.PI) / 3, Math.PI / 4, Math.PI / 4, Math.PI / 4, Math.PI / 4, Math.PI / 4];
  const coefficients = new Array<number>(9).fill(0);
  const N = 240;
  for (let i = 0; i < N; i++) {
    const theta = ((i + 0.5) / N) * Math.PI;
    for (let j = 0; j < 2 * N; j++) {
      const phi = ((j + 0.5) / (2 * N)) * 2 * Math.PI;
      const x = Math.sin(theta) * Math.cos(phi);
      const y = Math.cos(theta);
      const z = Math.sin(theta) * Math.sin(phi);
      const v = radiance(x, y, z);
      if (v === 0) continue;
      const w = v * Math.sin(theta) * (Math.PI / N) * (Math.PI / N);
      const b = basis(x, y, z);
      for (let k = 0; k < 9; k++) coefficients[k] = (coefficients[k] as number) + w * (b[k] as number);
    }
  }
  const b = basis(...n);
  let e = 0;
  for (let k = 0; k < 9; k++) e += (lobe[k] as number) * (coefficients[k] as number) * (b[k] as number);
  return e / Math.PI;
}

/** What PBR draws (pre-scaled harmonics, harmonicsFunctions) for a surface facing `n`, green channel. */
function drawn(p: SphericalPolynomial, n: Dir): number {
  const h = p.preScaledHarmonics;
  const [x, y, z] = n;
  return h.l00.y + h.l1_1.y * y + h.l10.y * z + h.l11.y * x + h.l2_2.y * y * x + h.l2_1.y * y * z + h.l20.y * (3 * z * z - 1) + h.l21.y * z * x + h.l22.y * (x * x - y * y);
}

const AXES: Record<string, Dir> = { up: [0, 1, 0], down: [0, -1, 0], east: [1, 0, 0], west: [-1, 0, 0], north: [0, 0, 1], south: [0, 0, -1], upEast: [Math.SQRT1_2, Math.SQRT1_2, 0], upSouth: [0, Math.SQRT1_2, -Math.SQRT1_2] };

function expectMatches(radiance: Radiance, tolerance: number) {
  const p = probeSphericalPolynomial(probeFaces(radiance), SIZE, false);
  for (const [name, n] of Object.entries(AXES)) expect(drawn(p, n), name).toBeCloseTo(reference(radiance, n), tolerance);
}

const upperHemisphere: Radiance = (_x, y) => (y > 0 ? 1 : 0);

describe('probeSphericalPolynomial (the sky probe faces the right way up)', () => {
  it('a uniform sky lights every side alike', () => {
    expectMatches(() => 0.5, 3);
    const p = probeSphericalPolynomial(probeFaces(() => 0.5), SIZE, false);
    expect(drawn(p, [0, 1, 0])).toBeCloseTo(0.5, 3);
  });

  it('a sky bright above the horizon and black below lights a surface facing up fully and one facing down not at all', () => {
    const p = probeSphericalPolynomial(probeFaces(upperHemisphere), SIZE, false);
    expect(drawn(p, [0, 1, 0])).toBeCloseTo(1, 2);
    expect(drawn(p, [0, -1, 0])).toBeCloseTo(0, 2);
    expect(drawn(p, [1, 0, 0])).toBeCloseTo(0.5, 2);
    expectMatches(upperHemisphere, 2);
  });

  it("Babylon's render-target path (up and down swapped, side faces as stored) keeps only ~11 % of that gradient", () => {
    // What CubeMapToSphericalPolynomialTools.ConvertCubeMapTextureToSphericalPolynomial does with a render
    // target: if this starts to match the reference, Babylon has changed and probeHarmonics.ts can go.
    const [right, left, up, down, front, back] = probeFaces(upperHemisphere) as Float32Array[];
    const babylon = CubeMapToSphericalPolynomialTools.ConvertCubeMapToSphericalPolynomial({ size: SIZE, right, left, up: down, down: up, front, back, format: 5, type: 1, gammaSpace: false } as never);
    expect(drawn(babylon, [0, 1, 0])).toBeCloseTo(0.554, 2);
    expect(drawn(babylon, [0, -1, 0])).toBeCloseTo(0.446, 2);
  });

  it('one bright side face (the sky to the east) lights the east and leaves the west dark', () => {
    const east: Radiance = (x, y, z) => (x > Math.abs(y) && x > Math.abs(z) ? 1 : 0);
    expectMatches(east, 2);
    const p = probeSphericalPolynomial(probeFaces(east), SIZE, false);
    expect(drawn(p, [1, 0, 0])).toBeGreaterThan(0.5);
    expect(drawn(p, [-1, 0, 0])).toBeLessThan(0.01);
  });

  it('one bright face overhead (the zenith) lights a surface facing up, not one facing down', () => {
    const zenith: Radiance = (x, y, z) => (y > Math.abs(x) && y > Math.abs(z) ? 1 : 0);
    expectMatches(zenith, 2);
    const p = probeSphericalPolynomial(probeFaces(zenith), SIZE, false);
    expect(drawn(p, [0, 1, 0])).toBeGreaterThan(0.5);
    expect(drawn(p, [0, -1, 0])).toBeLessThan(0.01);
  });

  it('keeps the terms that mix height with direction (a bright sky low on the east, as at sunrise)', () => {
    const glow: Radiance = (x, y) => (x > 0 && y > 0 ? x * (1 - y) : 0);
    expectMatches(glow, 2);
  });

  it('reads byte faces as the tool does (0–255)', () => {
    const p = probeSphericalPolynomial(probeFaces(upperHemisphere, SIZE, true), SIZE, false);
    expect(drawn(p, [0, 1, 0])).toBeCloseTo(1, 2);
    expect(drawn(p, [0, -1, 0])).toBeCloseTo(0, 2);
  });

  it('refuses anything but six faces', () => {
    expect(() => probeSphericalPolynomial(probeFaces(upperHemisphere).slice(0, 5), SIZE, false)).toThrow();
  });
});

describe('environmentLight (what the scene model reads of the environment)', () => {
  it('is what PBR draws on a surface facing up, and the mean over all directions', () => {
    const glow: Radiance = (x, y) => (x > 0 && y > 0 ? 0.3 + x * (1 - y) : 0.05);
    const p = probeSphericalPolynomial(probeFaces(glow), SIZE, false);
    const up: [number, number, number] = [0, 0, 0];
    const mean: [number, number, number] = [0, 0, 0];
    environmentLight(p, up, mean);
    expect(up[1]).toBeCloseTo(drawn(p, [0, 1, 0]), 6);
    // Mean over the sphere of what is drawn: by a fine grid of normals.
    let sum = 0;
    let weight = 0;
    const N = 120;
    for (let i = 0; i < N; i++) {
      const theta = ((i + 0.5) / N) * Math.PI;
      for (let j = 0; j < 2 * N; j++) {
        const phi = ((j + 0.5) / (2 * N)) * 2 * Math.PI;
        const w = Math.sin(theta);
        sum += w * drawn(p, [Math.sin(theta) * Math.cos(phi), Math.cos(theta), Math.sin(theta) * Math.sin(phi)]);
        weight += w;
      }
    }
    expect(mean[1]).toBeCloseTo(sum / weight, 4);
  });

  it('gives the full radiance of a sky bright above the horizon on a surface facing up (the polynomial fields alone give 5/6)', () => {
    const p = probeSphericalPolynomial(probeFaces(upperHemisphere), SIZE, false);
    const up: [number, number, number] = [0, 0, 0];
    const mean: [number, number, number] = [0, 0, 0];
    environmentLight(p, up, mean);
    expect(up[1]).toBeCloseTo(1, 2);
    expect(mean[1]).toBeCloseTo(0.5, 3);
    expect(p.y.y + p.yy.y).toBeCloseTo(0.833, 2);
  });
});
