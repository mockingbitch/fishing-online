import type { LakeWorld } from '@ufj/game-data/movement';
import { arcContains, isWalkable } from '@ufj/game-data/validate';
import { createRng } from './rng';
import { groundHeight, shoreRadiusAt, WATER_LEVEL } from './terrain';
import { worldConfig } from './worldConfig';

/**
 * Deterministic placement of scenery. The server has no collision with scenery, so
 * nothing solid-looking may stand where the player can walk: every prop and tree is
 * placed either in the water or beyond the outer edge of the walkable band, and its
 * whole footprint is checked against game-data's isWalkable().
 */

export interface Placement {
  x: number;
  y: number;
  z: number;
  /** Rotation around the up axis, radians. */
  yaw: number;
  scale: number;
}

export interface TreePlacement extends Placement {
  /** Index of the tree shape; the scene decides how many shapes exist. */
  variant: number;
  /** Brightness multiplier, so a stand of trees is not one flat colour. */
  shade: number;
}

export interface PropPlacement extends Placement {
  assetId: string;
  /** Radius of the circle the prop covers on the ground, metres, after scaling. */
  footprintM: number;
  where: 'water-edge' | 'beyond-band';
}

/** What placement needs to know about a prop; the shape of an entry of the asset index. */
export interface PropSource {
  id: string;
  /** Bounding box in metres: x, y (up), z. */
  sizeM: readonly [number, number, number];
}

const FOOTPRINT_SAMPLES = 16;

/** True if no part of a circle of this radius is on walkable ground. */
export function footprintClearOfBand(world: LakeWorld, x: number, z: number, radius: number): boolean {
  if (isWalkable(world, x, z)) return false;
  for (let ring = 1; ring <= 2; ring++) {
    const r = (radius * ring) / 2;
    for (let i = 0; i < FOOTPRINT_SAMPLES; i++) {
      const angle = (i / FOOTPRINT_SAMPLES) * Math.PI * 2;
      if (isWalkable(world, x + Math.cos(angle) * r, z + Math.sin(angle) * r)) return false;
    }
  }
  return true;
}

export function distanceToNearestSpawn(world: LakeWorld, x: number, z: number): number {
  let nearest = Infinity;
  for (const spawn of world.spawnPoints) {
    nearest = Math.min(nearest, Math.hypot(spawn.x - x, spawn.z - z));
  }
  return nearest;
}

/** World position `fromShore` metres from the shoreline along the ray at `angle`. */
function pointOnRay(world: LakeWorld, angle: number, fromShore: number): { x: number; z: number } {
  const radius = shoreRadiusAt(world, angle) + fromShore;
  return { x: world.lake.centerX + Math.cos(angle) * radius, z: world.lake.centerZ + Math.sin(angle) * radius };
}

function propKind(id: string): 'rock' | 'wood' | 'small' {
  if (/rock|boulder|stone/.test(id)) return 'rock';
  if (/stump|log|trunk|root|branch/.test(id)) return 'wood';
  return 'small';
}

/**
 * Rocks alternate between the water's edge and the far side of the band; wood lies
 * beyond the band with the odd piece of driftwood in the shallows; small props sit
 * just behind the band near the spawn points, where a player would put them down.
 */
export function placeProps(world: LakeWorld, sources: readonly PropSource[], seed: number): PropPlacement[] {
  const rng = createRng(seed);
  const cfg = worldConfig.props;
  const placed: PropPlacement[] = [];
  const firstSpawn = world.spawnPoints[0];
  const spawnAngle = firstSpawn
    ? Math.atan2(firstSpawn.z - world.lake.centerZ, firstSpawn.x - world.lake.centerX)
    : 0;

  for (const source of sources) {
    const kind = propKind(source.id);
    const copies = cfg.copies[source.id] ?? cfg.defaultCopies;
    for (let copy = 0; copy < copies; copy++) {
      for (let attempt = 0; attempt < 200; attempt++) {
        const scale = kind === 'rock' ? 0.8 + rng() * 0.9 : kind === 'wood' ? 0.9 + rng() * 0.3 : 1;
        const footprintM = 0.5 * Math.hypot(source.sizeM[0], source.sizeM[2]) * scale;
        const inWater = kind === 'rock' ? copy % 2 === 0 : kind === 'wood' ? copy % 4 === 3 : false;
        // Small props stay within a few degrees of the spawn points; the rest go anywhere.
        const angle = kind === 'small' ? spawnAngle + (rng() - 0.5) * 0.25 : rng() * Math.PI * 2;
        const gap = footprintM + cfg.bandMarginM + rng() * (kind === 'small' ? 0.8 : inWater ? 1.5 : 4);
        const point = pointOnRay(world, angle, inWater ? -gap : world.shoreBandM * 1.06 + gap);
        if (!footprintClearOfBand(world, point.x, point.z, footprintM + cfg.bandMarginM)) continue;
        if (distanceToNearestSpawn(world, point.x, point.z) < footprintM + (inWater ? cfg.waterSpawnClearanceM : cfg.spawnClearanceM)) continue;
        if (placed.some((other) => Math.hypot(other.x - point.x, other.z - point.z) < other.footprintM + footprintM + 0.4)) continue;
        // Sunk a little so the base is hidden on sloping ground.
        const sink = (kind === 'rock' ? 0.22 : kind === 'wood' ? 0.12 : 0.02) * source.sizeM[1] * scale;
        const height = source.sizeM[1] * scale;
        const resting = groundHeight(world, point.x, point.z) - sink;
        placed.push({
          assetId: source.id,
          x: point.x,
          // The water is opaque, so a prop in it only has to show enough of itself:
          // at least 45 % of its height stays above the surface.
          y: inWater ? Math.max(resting, WATER_LEVEL - height * 0.55) : resting,
          z: point.z,
          yaw: rng() * Math.PI * 2,
          scale,
          footprintM,
          where: inWater ? 'water-edge' : 'beyond-band',
        });
        break;
      }
    }
  }
  return placed;
}

/** Trees stand beyond the band, sparse near it and dense further out. */
export function placeTrees(world: LakeWorld, variants: number, seed: number): TreePlacement[] {
  const rng = createRng(seed);
  const cfg = worldConfig.trees;
  const trees: TreePlacement[] = [];
  const cell = cfg.minSpacingM;
  const grid = new Map<string, TreePlacement[]>();
  const key = (x: number, z: number) => `${Math.floor(x / cell)},${Math.floor(z / cell)}`;

  for (let attempt = 0; attempt < cfg.count * 30 && trees.length < cfg.count; attempt++) {
    const angle = rng() * Math.PI * 2;
    // Squaring the sample thins the trees next to the band, where they would block the camera.
    const spread = 1 - (1 - rng()) ** 1.6;
    const beyond = cfg.minBeyondBandM + spread * (cfg.maxBeyondBandM - cfg.minBeyondBandM);
    const point = pointOnRay(world, angle, world.shoreBandM * 1.06 + beyond);
    if (!footprintClearOfBand(world, point.x, point.z, 1)) continue;
    let crowded = false;
    const cx = Math.floor(point.x / cell);
    const cz = Math.floor(point.z / cell);
    for (let ix = cx - 1; ix <= cx + 1 && !crowded; ix++) {
      for (let iz = cz - 1; iz <= cz + 1 && !crowded; iz++) {
        for (const other of grid.get(`${ix},${iz}`) ?? []) {
          if (Math.hypot(other.x - point.x, other.z - point.z) < cfg.minSpacingM) {
            crowded = true;
            break;
          }
        }
      }
    }
    if (crowded) continue;
    const tree: TreePlacement = {
      x: point.x,
      // Roots slightly below the surface, so a trunk on a slope has no gap under it.
      y: groundHeight(world, point.x, point.z) - 0.15,
      z: point.z,
      yaw: rng() * Math.PI * 2,
      scale: 0.75 + rng() * 0.7,
      variant: Math.floor(rng() * variants),
      shade: 0.72 + rng() * 0.4,
    };
    trees.push(tree);
    const k = key(point.x, point.z);
    const bucket = grid.get(k);
    if (bucket) bucket.push(tree);
    else grid.set(k, [tree]);
  }
  return trees;
}

/** Angle around the lake centre in degrees, [0, 360): 0 along +x, growing towards +z (the zone's reed arcs use it). */
export function lakeAngleDeg(world: LakeWorld, x: number, z: number): number {
  const deg = (Math.atan2(z - world.lake.centerZ, x - world.lake.centerX) * 180) / Math.PI;
  return ((deg % 360) + 360) % 360;
}

/** Angular size of an arc in degrees; an arc with fromDeg > toDeg passes through 0. */
export function arcSpanDeg(arc: { fromDeg: number; toDeg: number }): number {
  return arc.fromDeg <= arc.toDeg ? arc.toDeg - arc.fromDeg : 360 - arc.fromDeg + arc.toDeg;
}

/** Length of the shoreline inside an arc, metres. */
export function arcShoreLengthM(world: LakeWorld, arc: { fromDeg: number; toDeg: number }): number {
  const steps = 64;
  const span = (arcSpanDeg(arc) * Math.PI) / 180;
  const start = (arc.fromDeg * Math.PI) / 180;
  let length = 0;
  let previous = pointOnRay(world, start, 0);
  for (let i = 1; i <= steps; i++) {
    const point = pointOnRay(world, start + (span * i) / steps, 0);
    length += Math.hypot(point.x - previous.x, point.z - previous.z);
    previous = point;
  }
  return length;
}

/** Radical inverse in base 2: 0, 1/2, 1/4, 3/4, 1/8 ... Any prefix of a list sorted by it is evenly spread. */
function vanDerCorput(index: number): number {
  let result = 0;
  let fraction = 0.5;
  for (let i = index; i > 0; i = Math.floor(i / 2)) {
    if (i % 2 === 1) result += fraction;
    fraction /= 2;
  }
  return result;
}

/**
 * Reed beds exactly where the zone's data says: clumps in the shallows along the
 * shoreline of every reed arc, and nowhere else. The beds mark a habitat (grass carp
 * live in front of them), so their position is not the scenery's to choose; only the
 * jitter inside an arc is, and that comes from the seed, so it never changes.
 *
 * Each arc is cut into equal slots with one clump per slot, so a bed has no gap along
 * its length. The result is ordered so that any leading share of it (the low quality
 * preset draws half) still covers every arc evenly.
 *
 * A clump is left out only if it would stand on walkable ground or within
 * `spawnClearanceM` of a spawn point.
 */
export function placeReeds(world: LakeWorld, arcs: readonly { fromDeg: number; toDeg: number }[], seed: number): Placement[] {
  const rng = createRng(seed);
  const cfg = worldConfig.reeds;
  const ordered: Array<{ key: number; reed: Placement }> = [];
  arcs.forEach((arc, arcIndex) => {
    const span = arcSpanDeg(arc);
    const slots = Math.max(2, Math.round(arcShoreLengthM(world, arc) * cfg.clumpsPerMetre));
    for (let slot = 0; slot < slots; slot++) {
      // Jittered inside its slot, and never on the slot's edge, so it is inside the arc.
      const deg = arc.fromDeg + (span * (slot + 0.1 + 0.8 * rng())) / slots;
      const inside = cfg.minInsideShoreM + rng() * (cfg.maxInsideShoreM - cfg.minInsideShoreM);
      const yaw = rng() * Math.PI * 2;
      const scale = 0.7 + rng() * 0.6;
      const point = pointOnRay(world, (deg * Math.PI) / 180, -inside);
      if (!arcContains(arc, lakeAngleDeg(world, point.x, point.z))) continue;
      if (isWalkable(world, point.x, point.z)) continue;
      if (distanceToNearestSpawn(world, point.x, point.z) < cfg.spawnClearanceM) continue;
      // Rooted on the bed, but never so deep that only the tips show above the opaque water.
      const y = Math.max(groundHeight(world, point.x, point.z), WATER_LEVEL - cfg.maxRootDepthM);
      ordered.push({ key: vanDerCorput(slot) + arcIndex * 1e-6, reed: { x: point.x, y, z: point.z, yaw, scale } });
    }
  });
  ordered.sort((a, b) => a.key - b.key);
  return ordered.map((entry) => entry.reed);
}
