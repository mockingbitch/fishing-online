import { isWalkable } from '@ufj/game-data/validate';
import { describe, expect, it } from 'vitest';
import { createRng } from './rng';
import { buildChannelTerrainGeometry, buildTerrainGeometry, groundHeight, shorePosition, shoreRadiusAt, terrainRingOffsets, WATER_LEVEL } from './terrain';
import { worldConfig } from './worldConfig';
import { flatChannelZone, lakeWorldOf } from './testing/zones';
import { inWater } from '@ufj/game-data/geometry';
import { VertexData } from '@babylonjs/core/Meshes/mesh.vertexData';

const world = lakeWorldOf();
const { centerX, centerZ, radiusX, radiusZ } = world.lake;

/** Point `fromShore` metres from the shoreline along the ray at `angle`. */
function onRay(angle: number, fromShore: number) {
  const r = shoreRadiusAt(world, angle) + fromShore;
  return { x: centerX + Math.cos(angle) * r, z: centerZ + Math.sin(angle) * r };
}

describe('shorePosition', () => {
  it('agrees with game-data about what is walkable', () => {
    const rng = createRng(3);
    const out = { fromShore: 0, bandWidth: 0 };
    let walkable = 0;
    for (let i = 0; i < 20000; i++) {
      const x = centerX + (rng() - 0.5) * 2 * (radiusX + 40);
      const z = centerZ + (rng() - 0.5) * 2 * (radiusZ + 40);
      shorePosition(world, x, z, out);
      // Skip points within a hair of an edge, where rounding may differ.
      if (Math.abs(out.fromShore) < 1e-6 || Math.abs(out.fromShore - out.bandWidth) < 1e-6) continue;
      const inBand = out.fromShore >= 0 && out.fromShore <= out.bandWidth;
      expect(inBand).toBe(isWalkable(world, x, z));
      if (inBand) walkable++;
    }
    expect(walkable).toBeGreaterThan(1000);
  });

  it('handles the lake centre', () => {
    expect(shorePosition(world, centerX, centerZ, { fromShore: 0, bandWidth: 0 }).fromShore).toBeLessThan(0);
    expect(Number.isFinite(groundHeight(world, centerX, centerZ))).toBe(true);
  });
});

describe('groundHeight', () => {
  it('keeps every walkable point above the water', () => {
    const rng = createRng(11);
    let lowest = Infinity;
    let checked = 0;
    for (let i = 0; i < 40000; i++) {
      const point = onRay(rng() * Math.PI * 2, rng() * (world.shoreBandM + 1));
      if (!isWalkable(world, point.x, point.z)) continue;
      lowest = Math.min(lowest, groundHeight(world, point.x, point.z));
      checked++;
    }
    expect(checked).toBeGreaterThan(30000);
    expect(lowest).toBeGreaterThanOrEqual(WATER_LEVEL + worldConfig.terrain.shoreLipM - 1e-9);
  });

  it('keeps the spawn points on dry ground', () => {
    for (const spawn of world.spawnPoints) {
      expect(groundHeight(world, spawn.x, spawn.z)).toBeGreaterThan(0.3);
    }
  });

  it('puts the lake bed under water a short step from the shoreline, and deep in the middle', () => {
    for (let a = 0; a < 6.28; a += 0.1) {
      const shallow = onRay(a, -0.6);
      expect(groundHeight(world, shallow.x, shallow.z)).toBeLessThan(WATER_LEVEL);
      const deep = onRay(a, -worldConfig.terrain.lakeSlopeLengthM - 1);
      expect(groundHeight(world, deep.x, deep.z)).toBeCloseTo(-worldConfig.terrain.lakeDepthM, 6);
    }
  });

  it('slopes gently enough across the band to walk on', () => {
    // Steepest allowed: 35 % grade over any half metre along a ray.
    for (let a = 0; a < 6.28; a += 0.05) {
      for (let d = 0; d < world.shoreBandM - 0.5; d += 0.5) {
        const p = onRay(a, d);
        const q = onRay(a, d + 0.5);
        const grade = Math.abs(groundHeight(world, q.x, q.z) - groundHeight(world, p.x, p.z)) / 0.5;
        expect(grade).toBeLessThan(0.35);
      }
    }
  });

  it('is continuous across the shoreline and the outer edge of the band', () => {
    const out = { fromShore: 0, bandWidth: 0 };
    for (let a = 0; a < 6.28; a += 0.2) {
      const shore = onRay(a, 0);
      shorePosition(world, shore.x, shore.z, out);
      for (const edge of [0, out.bandWidth]) {
        const inner = onRay(a, edge - 0.01);
        const outer = onRay(a, edge + 0.01);
        expect(Math.abs(groundHeight(world, inner.x, inner.z) - groundHeight(world, outer.x, outer.z))).toBeLessThan(0.03);
      }
    }
  });

  it('rises into hills beyond the band so the edge of the world is not a cliff', () => {
    for (let a = 0; a < 6.28; a += 0.1) {
      const edge = onRay(a, world.shoreBandM);
      const far = onRay(a, world.shoreBandM + worldConfig.terrain.hillLengthM + 5);
      expect(groundHeight(world, far.x, far.z)).toBeGreaterThan(groundHeight(world, edge.x, edge.z) + 2.5);
    }
  });
});

describe('buildTerrainGeometry', () => {
  const segments = 96;
  const geometry = buildTerrainGeometry(world, segments);
  const rings = terrainRingOffsets(world);

  it('takes every vertex height from groundHeight', () => {
    for (let i = 0; i < geometry.positions.length; i += 3) {
      const [x, y, z] = [geometry.positions[i]!, geometry.positions[i + 1]!, geometry.positions[i + 2]!];
      expect(y).toBeCloseTo(groundHeight(world, x, z), 4);
    }
  });

  it('has a ring exactly on the shoreline and one exactly on the outer edge', () => {
    const shoreRing = rings.indexOf(0);
    const outerRing = rings.indexOf(world.shoreBandM);
    expect(shoreRing).toBeGreaterThan(0);
    expect(outerRing).toBeGreaterThan(shoreRing);
    for (let j = 0; j < segments; j += 5) {
      const s = (shoreRing * segments + j) * 3;
      const sx = geometry.positions[s]! - centerX;
      const sz = geometry.positions[s + 2]! - centerZ;
      expect((sx / radiusX) ** 2 + (sz / radiusZ) ** 2).toBeCloseTo(1, 5);
      const o = (outerRing * segments + j) * 3;
      const ox = geometry.positions[o]! - centerX;
      const oz = geometry.positions[o + 2]! - centerZ;
      expect((ox / (radiusX + world.shoreBandM)) ** 2 + (oz / (radiusZ + world.shoreBandM)) ** 2).toBeCloseTo(1, 5);
    }
  });

  it('is a closed surface without degenerate or out-of-range triangles', () => {
    const vertexCount = geometry.positions.length / 3;
    expect(geometry.indices.length % 3).toBe(0);
    expect(geometry.indices.length).toBe((rings.length - 1) * segments * 6 + segments * 3);
    for (let i = 0; i < geometry.indices.length; i += 3) {
      const [a, b, c] = [geometry.indices[i]!, geometry.indices[i + 1]!, geometry.indices[i + 2]!];
      expect(Math.max(a, b, c)).toBeLessThan(vertexCount);
      expect(a !== b && b !== c && a !== c).toBe(true);
    }
  });

  it('matches groundHeight between vertices to within 3 cm on the walkable band', () => {
    // The character stands on groundHeight() while the eye sees the mesh. Compare the
    // two at the midpoint of every edge between neighbouring band vertices of a full-resolution mesh.
    const full = buildTerrainGeometry(world, 256);
    const first = rings.indexOf(0);
    const last = rings.indexOf(world.shoreBandM);
    let worst = 0;
    const at = (ring: number, j: number) => {
      const i = (ring * 256 + (j % 256)) * 3;
      return { x: full.positions[i]!, y: full.positions[i + 1]!, z: full.positions[i + 2]! };
    };
    for (let ring = first; ring < last; ring++) {
      for (let j = 0; j < 256; j++) {
        const p = at(ring, j);
        for (const q of [at(ring + 1, j), at(ring, j + 1), at(ring + 1, j + 1)]) {
          const mx = (p.x + q.x) / 2;
          const mz = (p.z + q.z) / 2;
          worst = Math.max(worst, Math.abs((p.y + q.y) / 2 - groundHeight(world, mx, mz)));
        }
      }
    }
    expect(worst).toBeLessThan(0.03);
  });
});

describe('channel terrain (flat-channel fixture)', async () => {
  const { world } = await flatChannelZone();
  const { originX, originZ, lengthM, widthM } = world.channel;
  const [n0, n1] = world.walkNM;
  const at = (s: number, n: number) => groundHeight(world, originX + s, originZ + n);

  it('keeps the whole walkable band above the water and every water point that is not near an edge below it', () => {
    const rng = createRng(7);
    for (let i = 0; i < 4000; i++) {
      const s = rng() * lengthM;
      const n = n0 + rng() * (n1 - n0);
      expect(isWalkable(world, originX + s, originZ + n)).toBe(true);
      expect(at(s, n)).toBeGreaterThan(WATER_LEVEL + worldConfig.terrain.shoreLipM - 1e-9);
    }
    for (let i = 0; i < 4000; i++) {
      const s = 0.6 + rng() * (lengthM - 1.2);
      const n = 0.6 + rng() * (widthM - 1.2);
      expect(at(s, n)).toBeLessThan(WATER_LEVEL);
    }
    // Full depth in the middle of the channel.
    expect(at(lengthM / 2, widthM / 2)).toBeCloseTo(-worldConfig.channel.depthM, 6);
  });

  it('is flat across the bank after its edge, and rises into hills past the ends and behind the band', () => {
    const c = worldConfig.channel;
    const bank = worldConfig.terrain.shoreLipM + c.bankRiseM;
    expect(at(lengthM / 2, -3)).toBeCloseTo(bank, 9);
    expect(at(lengthM / 2, -10)).toBeCloseTo(bank, 9);
    expect(at(lengthM / 2, n0)).toBeCloseTo(bank, 9);
    // The edge of the bank is a smoothstep from the lip up.
    expect(at(lengthM / 2, -c.bankEdgeM / 2)).toBeCloseTo(worldConfig.terrain.shoreLipM + c.bankRiseM / 2, 9);
    expect(at(lengthM / 2, n0 - c.hillLengthM)).toBeCloseTo(bank + c.hillHeightM, 9);
    expect(at(-c.hillLengthM, widthM / 2)).toBeGreaterThan(bank + c.hillHeightM * 0.9);
    expect(at(lengthM + c.hillLengthM, widthM / 2)).toBeGreaterThan(bank + c.hillHeightM * 0.9);
    // Just past an end the ground is above the water: the water plane (2 m beyond) hides under it.
    expect(at(-0.5, widthM / 2)).toBeGreaterThan(WATER_LEVEL);
    expect(at(lengthM + 0.5, widthM / 2)).toBeGreaterThan(WATER_LEVEL);
  });

  it('agrees with game-data about the water: wherever inWater holds away from the edges, the ground is under the water', () => {
    // inWater also excludes the groyne; the terrain does not draw it (the grey box does), so only the open water is checked.
    const rng = createRng(11);
    for (let i = 0; i < 2000; i++) {
      const x = originX - 20 + rng() * (lengthM + 40);
      const z = originZ + n0 - 5 + rng() * (widthM - n0 + 10);
      if (groundHeight(world, x, z) >= WATER_LEVEL) {
        const s = x - originX;
        const n = z - originZ;
        const nearEdge = Math.min(Math.abs(s), Math.abs(lengthM - s), Math.abs(n), Math.abs(widthM - n)) < 0.6;
        expect(inWater(world, x, z) && !nearEdge, `dry ground in the water at s ${s}, n ${n}`).toBe(false);
      }
    }
  });

  it('builds a mesh that faces up, has valid indices, and matches groundHeight within 3 cm between vertices on the band', () => {
    const geometry = buildChannelTerrainGeometry(world);
    const vertexCount = geometry.positions.length / 3;
    expect(vertexCount).toBeLessThan(65000);
    for (const index of geometry.indices) expect(index).toBeLessThan(vertexCount);
    const normals = new Float32Array(geometry.positions.length);
    VertexData.ComputeNormals(geometry.positions, geometry.indices, normals);
    let down = 0;
    for (let v = 0; v < vertexCount; v++) if (normals[v * 3 + 1]! <= 0) down++;
    expect(down).toBe(0);
    let worst = 0;
    const { indices, positions } = geometry;
    for (let t = 0; t < indices.length; t += 3) {
      for (let e = 0; e < 3; e++) {
        const a = indices[t + e]! * 3;
        const b = indices[t + ((e + 1) % 3)]! * 3;
        const mx = (positions[a]! + positions[b]!) / 2;
        const mz = (positions[a + 2]! + positions[b + 2]!) / 2;
        if (!isWalkable(world, mx, mz)) continue;
        worst = Math.max(worst, Math.abs((positions[a + 1]! + positions[b + 1]!) / 2 - groundHeight(world, mx, mz)));
      }
    }
    expect(worst).toBeLessThan(0.03);
  });
});
