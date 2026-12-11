import type { ChannelWorld, LakeWorld, ZoneWorld } from '@ufj/game-data/movement';
import { isLakeWorld } from '@ufj/game-data/geometry';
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
export function groundHeight(world: ZoneWorld, x: number, z: number): number {
  return isLakeWorld(world) ? lakeGroundHeight(world, x, z) : channelGroundHeight(world, x, z);
}

function lakeGroundHeight(world: LakeWorld, x: number, z: number): number {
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

/** max(a - x, 0, x - b): how far x lies outside [a, b]. */
function outside(x: number, a: number, b: number): number {
  return Math.max(a - x, 0, x - b);
}

/**
 * Terrain height of a channel (graybox, docs/design/phase-6-river-step0.md section 5).
 * In (s, n) of the channel: the bed under the water rectangle drops from the lip at its
 * edges to `depthM`; outside it the bank rises from the lip by `bankRiseM` over a smoothstep
 * edge and is flat after that; beyond the area a player can see into (the walkable band, the
 * water and a strip of far bank) hills rise and close the two ends of the reach. No noise:
 * the bank is flat by design until the river has its own look.
 */
function channelGroundHeight(world: ChannelWorld, x: number, z: number): number {
  const c = worldConfig.channel;
  const lip = worldConfig.terrain.shoreLipM;
  const { lengthM: L, widthM: W } = world.channel;
  const s = x - world.channel.originX;
  const n = z - world.channel.originZ;
  const ds = outside(s, 0, L);
  const dn = outside(n, 0, W);
  if (ds === 0 && dn === 0) {
    const inside = Math.min(s, L - s, n, W - n);
    return lip - (c.depthM + lip) * smoothstep(0, c.bedSlopeM, inside);
  }
  const fromWater = Math.sqrt(ds * ds + dn * dn);
  const ps = outside(s, 0, L);
  const pn = outside(n, world.walkNM[0], W + c.farBankFlatM);
  const beyond = Math.sqrt(ps * ps + pn * pn);
  return lip + c.bankRiseM * smoothstep(0, c.bankEdgeM, fromWater) + c.hillHeightM * smoothstep(0, c.hillLengthM, beyond);
}

/**
 * Grid lines along one axis: every `step` metres across [from, to], every `outerStep` outside
 * [inFrom, inTo], and every `edgeStep` within `edgeHalfM` of each edge, sorted and without duplicates.
 */
export function channelAxisLines(from: number, to: number, inFrom: number, inTo: number, edges: readonly number[]): number[] {
  const m = worldConfig.channel.mesh;
  const lines: number[] = [from, to];
  const fill = (a: number, b: number, step: number) => {
    const count = Math.max(1, Math.ceil((b - a) / step));
    for (let i = 0; i <= count; i++) lines.push(a + ((b - a) * i) / count);
  };
  fill(from, inFrom, m.outerStepM);
  fill(inFrom, inTo, m.stepM);
  fill(inTo, to, m.outerStepM);
  for (const edge of edges) fill(Math.max(from, edge - m.edgeHalfM), Math.min(to, edge + m.edgeHalfM), m.edgeStepM);
  lines.sort((a, b) => a - b);
  const out: number[] = [];
  for (const line of lines) if (out.length === 0 || line - (out[out.length - 1] ?? 0) > 1e-6) out.push(line);
  return out;
}

/**
 * Terrain of a channel as a rectilinear grid (x along the flow, z across it), dense at the
 * water's edges and at the ends, so the mesh matches groundHeight() closely where it matters.
 */
export function buildChannelTerrainGeometry(world: ChannelWorld): TerrainGeometry {
  const c = worldConfig.channel;
  const { originX, originZ, lengthM: L, widthM: W } = world.channel;
  const [n0, n1] = world.walkNM;
  const xs = channelAxisLines(originX - c.skirtM, originX + L + c.skirtM, originX, originX + L, [originX, originX + L]);
  const zs = channelAxisLines(originZ + n0 - c.skirtM, originZ + W + c.farBankFlatM + c.skirtM, originZ + n0, originZ + W + c.farBankFlatM, [originZ, originZ + W, originZ + n1]);
  const nx = xs.length;
  const nz = zs.length;
  const positions = new Float32Array(nx * nz * 3);
  const uvs = new Float32Array(nx * nz * 2);
  const colors = new Float32Array(nx * nz * 4);
  const tile = worldConfig.terrain.textureTileM;
  for (let j = 0; j < nz; j++) {
    const z = zs[j] ?? 0;
    const n = z - originZ;
    for (let i = 0; i < nx; i++) {
      const x = xs[i] ?? 0;
      const s = x - originX;
      const index = j * nx + i;
      positions[index * 3] = x;
      positions[index * 3 + 1] = groundHeight(world, x, z);
      positions[index * 3 + 2] = z;
      uvs[index * 2] = x / tile;
      uvs[index * 2 + 1] = z / tile;
      let other: readonly [number, number, number] = BAND_TINT;
      let mix = 0;
      const wet = Math.min(s, L - s, n, W - n);
      if (wet > 0) {
        other = WET_TINT;
        mix = smoothstep(0, 0.5, wet);
      } else {
        const ws = outside(s, 0, L);
        const wn = outside(n, n0, n1);
        const offWalk = Math.sqrt(ws * ws + wn * wn);
        if (offWalk > 0) {
          other = BEYOND_TINT;
          mix = smoothstep(0, 1.5, offWalk);
        }
      }
      for (let k = 0; k < 3; k++) {
        const base = BAND_TINT[k] ?? 1;
        colors[index * 4 + k] = base + ((other[k] ?? 1) - base) * mix;
      }
      colors[index * 4 + 3] = 1;
    }
  }
  const indices = new Uint32Array((nx - 1) * (nz - 1) * 6);
  let k = 0;
  for (let j = 0; j < nz - 1; j++) {
    for (let i = 0; i < nx - 1; i++) {
      // Same winding as the lake's grid: (origin, +x, +z) faces up for Babylon.
      const a = j * nx + i;
      const b = (j + 1) * nx + i; // +z
      const cc = j * nx + i + 1; // +x
      const d = (j + 1) * nx + i + 1;
      indices[k++] = a;
      indices[k++] = cc;
      indices[k++] = b;
      indices[k++] = b;
      indices[k++] = cc;
      indices[k++] = d;
    }
  }
  return { positions, uvs, colors, indices };
}
