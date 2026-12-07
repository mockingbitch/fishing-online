import type { LakeWorld } from '@ufj/game-data/movement';
import { valueNoise } from './rng';
import { worldConfig } from './worldConfig';

/** Height of the water surface. */
export const WATER_LEVEL = 0;

export interface ShorePosition {
  /** Metres from the shoreline along the ray from the lake centre; negative inside the lake. */
  fromShore: number;
  /** Width of the walkable band along that ray. */
  bandWidth: number;
}

function smoothstep(edge0: number, edge1: number, x: number): number {
  const t = Math.min(1, Math.max(0, (x - edge0) / (edge1 - edge0)));
  return t * t * (3 - 2 * t);
}

/** Starts steep, ends flat: u in [0, 1] -> [0, 1]. */
function easeOut(u: number): number {
  const t = Math.min(1, Math.max(0, u));
  return t * (2 - t);
}

/**
 * Where a point lies relative to the shoreline. The walkable band of game-data's
 * isWalkable() is exactly 0 <= fromShore <= bandWidth (up to rounding).
 */
export function shorePosition(world: LakeWorld, x: number, z: number, out: ShorePosition): ShorePosition {
  const { centerX, centerZ, radiusX, radiusZ } = world.lake;
  const dx = x - centerX;
  const dz = z - centerZ;
  const r = Math.sqrt(dx * dx + dz * dz);
  if (r < 1e-9) {
    out.fromShore = -Math.min(radiusX, radiusZ);
    out.bandWidth = world.shoreBandM;
    return out;
  }
  const shore = Math.sqrt((dx / radiusX) ** 2 + (dz / radiusZ) ** 2);
  const outer = Math.sqrt((dx / (radiusX + world.shoreBandM)) ** 2 + (dz / (radiusZ + world.shoreBandM)) ** 2);
  const shoreRadius = r / shore;
  out.fromShore = r - shoreRadius;
  out.bandWidth = r / outer - shoreRadius;
  return out;
}

/** Distance from the lake centre to the shoreline along the direction (cos a, sin a). */
export function shoreRadiusAt(world: LakeWorld, angle: number): number {
  const c = Math.cos(angle) / world.lake.radiusX;
  const s = Math.sin(angle) / world.lake.radiusZ;
  return 1 / Math.sqrt(c * c + s * s);
}

const scratch: ShorePosition = { fromShore: 0, bandWidth: 0 };

/**
 * Terrain height at a world position. The one function behind both the terrain mesh
 * and the character's y, so feet and ground cannot disagree.
 *
 * Profile along a ray from the lake centre: lake bed below the water, a lip just above
 * the water at the shoreline, a beach that rises and flattens across the walkable band,
 * then low hills beyond the band.
 */
export function groundHeight(world: LakeWorld, x: number, z: number): number {
  const t = worldConfig.terrain;
  const { fromShore: d, bandWidth } = shorePosition(world, x, z, scratch);

  if (d <= 0) {
    return t.shoreLipM - (t.lakeDepthM + t.shoreLipM) * easeOut(-d / t.lakeSlopeLengthM);
  }

  const beach = t.shoreLipM + t.beachRiseM * easeOut(d / t.beachLengthM);
  // Bumps fade out towards the shoreline so the band always stays above the lip.
  const bumps =
    (valueNoise(x / t.bumpCellM, z / t.bumpCellM, worldConfig.seed) - 0.5) * 2 * t.bumpAmplitudeM * smoothstep(0.5, 3, d);
  if (d <= bandWidth) {
    const plateau = t.plateauRiseM * smoothstep(t.beachLengthM, bandWidth, d);
    return beach + plateau + bumps;
  }

  const beyond = d - bandWidth;
  const rise = smoothstep(0, t.hillLengthM, beyond);
  const shape = 0.45 + 0.75 * valueNoise(x / t.hillNoiseCellM, z / t.hillNoiseCellM, worldConfig.seed + 1);
  // Past the band the small bumps grow with the hill, so the slope does not look machined.
  return beach + t.plateauRiseM + bumps * (1 + 4 * rise) + t.hillHeightM * rise * shape;
}

export interface TerrainGeometry {
  positions: Float32Array;
  uvs: Float32Array;
  /** RGBA tint per vertex: plain in the walkable band, greener beyond it, darker under water. */
  colors: Float32Array;
  indices: Uint32Array;
}

const BAND_TINT = [1, 1, 1] as const;
const BEYOND_TINT = [0.5, 0.78, 0.42] as const;
const WET_TINT = [0.5, 0.47, 0.42] as const;

/** Offsets of every ring from the shoreline, in order from the lake outwards. */
export function terrainRingOffsets(world: LakeWorld): number[] {
  const rings: number[] = [...worldConfig.terrainRingsBeforeBandM];
  const step = worldConfig.terrainBandRingStepM;
  const count = Math.round(world.shoreBandM / step);
  for (let i = 0; i <= count; i++) rings.push((world.shoreBandM * i) / count);
  for (const beyond of worldConfig.terrainRingsBeyondBandM) rings.push(world.shoreBandM + beyond);
  return rings;
}

/**
 * Terrain as a polar grid around the lake centre: one ring per offset from the
 * shoreline, `segments` vertices per ring, plus a centre vertex closing the lake bed.
 *
 * The band width along a ray is not exactly shoreBandM (the outer edge is an ellipse
 * with larger radii, not an offset curve), so ring offsets inside and beyond the band
 * are scaled by the true width along each ray. The outer-edge ring therefore lies
 * exactly on the edge of the walkable area.
 */
export function buildTerrainGeometry(world: LakeWorld, segments: number): TerrainGeometry {
  const rings = terrainRingOffsets(world);
  const ringCount = rings.length;
  const vertexCount = ringCount * segments + 1;
  const positions = new Float32Array(vertexCount * 3);
  const uvs = new Float32Array(vertexCount * 2);
  const colors = new Float32Array(vertexCount * 4);
  const tile = worldConfig.terrain.textureTileM;
  const { centerX, centerZ, radiusX, radiusZ } = world.lake;
  const band = world.shoreBandM;

  const put = (index: number, x: number, z: number, fromShore: number, bandWidth: number) => {
    positions[index * 3] = x;
    positions[index * 3 + 1] = groundHeight(world, x, z);
    positions[index * 3 + 2] = z;
    uvs[index * 2] = x / tile;
    uvs[index * 2 + 1] = z / tile;
    let other: readonly [number, number, number] = BAND_TINT;
    let mix = 0;
    if (fromShore < 0) {
      other = WET_TINT;
      mix = smoothstep(0, 0.5, -fromShore);
    } else if (fromShore > bandWidth) {
      other = BEYOND_TINT;
      mix = smoothstep(0, 1.5, fromShore - bandWidth);
    }
    for (let channel = 0; channel < 3; channel++) {
      const base = BAND_TINT[channel] ?? 1;
      colors[index * 4 + channel] = base + ((other[channel] ?? 1) - base) * mix;
    }
    colors[index * 4 + 3] = 1;
  };

  for (let j = 0; j < segments; j++) {
    const angle = (j / segments) * Math.PI * 2;
    const cos = Math.cos(angle);
    const sin = Math.sin(angle);
    const shoreRadius = shoreRadiusAt(world, angle);
    const outerRadius = 1 / Math.sqrt((cos / (radiusX + band)) ** 2 + (sin / (radiusZ + band)) ** 2);
    const bandWidth = outerRadius - shoreRadius;
    for (let k = 0; k < ringCount; k++) {
      const nominal = rings[k] ?? 0;
      let fromShore = nominal;
      if (nominal > band) fromShore = bandWidth + (nominal - band);
      else if (nominal > 0) fromShore = (nominal / band) * bandWidth;
      const radius = Math.max(0.5, shoreRadius + fromShore);
      put(k * segments + j, centerX + cos * radius, centerZ + sin * radius, radius - shoreRadius, bandWidth);
    }
  }
  const centre = ringCount * segments;
  put(centre, centerX, centerZ, -Math.min(radiusX, radiusZ), band);

  const indices = new Uint32Array((ringCount - 1) * segments * 6 + segments * 3);
  let n = 0;
  for (let j = 0; j < segments; j++) {
    const next = (j + 1) % segments;
    // Wound so the faces point up for Babylon: seen from above, every triangle runs
    // a -> b -> c with (b - a) x (c - a) pointing up.
    indices[n++] = centre;
    indices[n++] = j;
    indices[n++] = next;
    for (let k = 0; k < ringCount - 1; k++) {
      const a = k * segments + j;
      const b = k * segments + next;
      const c = (k + 1) * segments + j;
      const d = (k + 1) * segments + next;
      indices[n++] = a;
      indices[n++] = c;
      indices[n++] = b;
      indices[n++] = b;
      indices[n++] = c;
      indices[n++] = d;
    }
  }
  return { positions, uvs, colors, indices };
}
