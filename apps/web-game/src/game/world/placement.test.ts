import { arcContains, isWalkable } from '@ufj/game-data/validate';
import { describe, expect, it } from 'vitest';
import { arcShoreLengthM, arcSpanDeg, distanceToNearestSpawn, footprintClearOfBand, lakeAngleDeg, placeProps, placeReeds, placeTrees, type PropSource } from './placement';
import { groundHeight, shoreRadiusAt, WATER_LEVEL } from './terrain';
import { worldConfig } from './worldConfig';
import { loadZone, DEFAULT_ZONE_ID } from './zone';
import { lakeWorldOf } from './testing/zones';

const world = lakeWorldOf();

// Sizes of the published assets (apps/web-game/public/assets/index.json).
const sources: PropSource[] = [
  { id: 'boulder-01', sizeM: [1.272, 1.003, 1.825] },
  { id: 'boulder-02', sizeM: [1.36, 0.537, 0.746] },
  { id: 'tree-stump-01', sizeM: [1.425, 0.57, 1.589] },
  { id: 'fallen-log-01', sizeM: [3.05, 0.29, 0.277] },
  { id: 'wooden-bucket-01', sizeM: [0.366, 0.55, 0.342] },
];

/** Dense check of a disc, independent of the sampling placement itself uses. */
function anyWalkableWithin(x: number, z: number, radius: number): boolean {
  for (let dx = -radius; dx <= radius; dx += radius / 12) {
    for (let dz = -radius; dz <= radius; dz += radius / 12) {
      if (dx * dx + dz * dz <= radius * radius && isWalkable(world, x + dx, z + dz)) return true;
    }
  }
  return false;
}

describe('footprintClearOfBand', () => {
  it('rejects a footprint that reaches into the band from either side', () => {
    const spawn = world.spawnPoints[0]!;
    expect(footprintClearOfBand(world, spawn.x, spawn.z, 0.5)).toBe(false);
    // Centre in the water, 0.5 m from the shoreline (the shoreline is at z = 10 for x = 0).
    expect(footprintClearOfBand(world, 0, 10.5, 1)).toBe(false);
    expect(footprintClearOfBand(world, 0, 10.5, 0.3)).toBe(true);
    // Centre beyond the outer edge (z = -4 for x = 0).
    expect(footprintClearOfBand(world, 0, -4.5, 1)).toBe(false);
    expect(footprintClearOfBand(world, 0, -4.5, 0.3)).toBe(true);
  });
});

describe('placeProps', () => {
  const props = placeProps(world, sources, worldConfig.seed);

  it('places every requested copy', () => {
    for (const source of sources) {
      const wanted = worldConfig.props.copies[source.id] ?? worldConfig.props.defaultCopies;
      expect(props.filter((p) => p.assetId === source.id)).toHaveLength(wanted);
    }
  });

  it('puts no part of any prop on walkable ground', () => {
    for (const prop of props) {
      expect(anyWalkableWithin(prop.x, prop.z, prop.footprintM), `${prop.assetId} at ${prop.x.toFixed(1)}, ${prop.z.toFixed(1)}`).toBe(false);
    }
  });

  it('keeps every prop away from every spawn point', () => {
    for (const prop of props) {
      expect(distanceToNearestSpawn(world, prop.x, prop.z)).toBeGreaterThanOrEqual(prop.footprintM + worldConfig.props.spawnClearanceM);
    }
    for (const spawn of world.spawnPoints) {
      expect(props.some((p) => Math.hypot(p.x - spawn.x, p.z - spawn.z) < p.footprintM + 1)).toBe(false);
    }
  });

  it('does not stack props on each other', () => {
    for (const a of props) {
      for (const b of props) {
        if (a !== b) expect(Math.hypot(a.x - b.x, a.z - b.z)).toBeGreaterThan(a.footprintM + b.footprintM);
      }
    }
  });

  it('uses both sides of the band, and water-edge rocks break the surface', () => {
    const inWater = props.filter((p) => p.where === 'water-edge');
    expect(inWater.length).toBeGreaterThan(5);
    expect(props.length - inWater.length).toBeGreaterThan(5);
    for (const prop of inWater) {
      expect(groundHeight(world, prop.x, prop.z)).toBeLessThan(WATER_LEVEL);
      const source = sources.find((s) => s.id === prop.assetId)!;
      if (/boulder/.test(prop.assetId)) expect(prop.y + source.sizeM[1] * prop.scale).toBeGreaterThan(WATER_LEVEL);
    }
  });

  it('is deterministic for a seed and different for another', () => {
    expect(placeProps(world, sources, worldConfig.seed)).toEqual(props);
    expect(placeProps(world, sources, worldConfig.seed + 1)).not.toEqual(props);
  });
});

describe('placeTrees', () => {
  const trees = placeTrees(world, 3, worldConfig.seed);

  it('places the configured number of trees', () => {
    expect(trees).toHaveLength(worldConfig.trees.count);
  });

  it('keeps every trunk off the walkable band with room to spare', () => {
    for (const tree of trees) {
      expect(anyWalkableWithin(tree.x, tree.z, 1)).toBe(false);
      expect(groundHeight(world, tree.x, tree.z)).toBeGreaterThan(WATER_LEVEL);
    }
  });

  it('keeps trees apart and uses every variant', () => {
    for (let i = 0; i < trees.length; i++) {
      for (let j = i + 1; j < trees.length; j++) {
        expect(Math.hypot(trees[i]!.x - trees[j]!.x, trees[i]!.z - trees[j]!.z)).toBeGreaterThanOrEqual(worldConfig.trees.minSpacingM);
      }
    }
    expect(new Set(trees.map((t) => t.variant))).toEqual(new Set([0, 1, 2]));
  });

  it('is deterministic', () => {
    expect(placeTrees(world, 3, worldConfig.seed)).toEqual(trees);
  });
});

describe('placeReeds', () => {
  const { reedArcs } = loadZone(DEFAULT_ZONE_ID);
  const reeds = placeReeds(world, reedArcs, worldConfig.seed);
  const angleOf = (reed: { x: number; z: number }) => lakeAngleDeg(world, reed.x, reed.z);
  /** Metres along the shoreline from the arc's start to the reed. */
  const along = (arc: { fromDeg: number; toDeg: number }, reed: { x: number; z: number }) => {
    const offset = (((angleOf(reed) - arc.fromDeg) % 360) + 360) % 360;
    return arcShoreLengthM(world, { fromDeg: arc.fromDeg, toDeg: (arc.fromDeg + offset) % 360 });
  };
  /** Largest stretch of an arc's shoreline without a reed, counting both ends. */
  const longestGapM = (arc: { fromDeg: number; toDeg: number }, list: readonly { x: number; z: number }[]) => {
    const positions = list.filter((reed) => arcContains(arc, angleOf(reed))).map((reed) => along(arc, reed)).sort((a, b) => a - b);
    const marks = [0, ...positions, arcShoreLengthM(world, arc)];
    return Math.max(...marks.slice(1).map((mark, i) => mark - marks[i]!));
  };

  it('reads six reed arcs from game-data, one of them through 0 degrees', () => {
    expect(reedArcs.map((arc) => arc.id)).toEqual(['reeds_east', 'reeds_northeast', 'reeds_north', 'reeds_northwest', 'reeds_southwest', 'reeds_southeast']);
    expect(reedArcs[0]).toMatchObject({ fromDeg: 347, toDeg: 19 });
    expect(arcSpanDeg(reedArcs[0]!)).toBe(32);
    expect(arcSpanDeg({ fromDeg: 40, toDeg: 60 })).toBe(20);
  });

  it('measures angles the way the data does: 0 along +x, growing towards +z', () => {
    const { centerX, centerZ } = world.lake;
    expect(lakeAngleDeg(world, centerX + 10, centerZ)).toBeCloseTo(0, 9);
    expect(lakeAngleDeg(world, centerX, centerZ + 10)).toBeCloseTo(90, 9);
    expect(lakeAngleDeg(world, centerX - 10, centerZ)).toBeCloseTo(180, 9);
    // The spawn points are on the south shore.
    expect(lakeAngleDeg(world, centerX, centerZ - 10)).toBeCloseTo(270, 9);
    expect(lakeAngleDeg(world, centerX + 10, centerZ - 0.001)).toBeGreaterThan(359);
  });

  it('puts every reed inside some arc, and none outside', () => {
    expect(reeds.length).toBeGreaterThan(80);
    for (const reed of reeds) {
      const inside = reedArcs.filter((arc) => arcContains(arc, angleOf(reed)));
      expect(inside, `reed at ${reed.x.toFixed(1)}, ${reed.z.toFixed(1)} (${angleOf(reed).toFixed(1)} deg)`).toHaveLength(1);
    }
  });

  it('fills every arc along its whole length, without a long gap', () => {
    for (const arc of reedArcs) {
      const count = reeds.filter((reed) => arcContains(arc, angleOf(reed))).length;
      const length = arcShoreLengthM(world, arc);
      // About one clump per 1.1 m of shoreline.
      expect(count).toBeGreaterThanOrEqual(Math.floor(length * worldConfig.reeds.clumpsPerMetre) - 1);
      // Slots are 1.1 m; two neighbours jittered apart are at most 2 slots from each other.
      expect(longestGapM(arc, reeds), `${arc.id}`).toBeLessThan(2.3);
    }
  });

  it('still covers every arc evenly when only the first half is drawn (low quality)', () => {
    const half = reeds.slice(0, Math.round(reeds.length * 0.5));
    for (const arc of reedArcs) {
      expect(half.filter((reed) => arcContains(arc, angleOf(reed))).length).toBeGreaterThan(5);
      expect(longestGapM(arc, half), `${arc.id}`).toBeLessThan(4.6);
    }
  });

  it('is the same every time for one seed, and differs with another', () => {
    expect(placeReeds(world, reedArcs, worldConfig.seed)).toEqual(reeds);
    expect(placeReeds(world, reedArcs, worldConfig.seed + 1)).not.toEqual(reeds);
  });

  it('follows the data: other arcs, other beds; no arcs, no reeds', () => {
    expect(placeReeds(world, [], worldConfig.seed)).toEqual([]);
    const other = [{ fromDeg: 120, toDeg: 140 }, { fromDeg: 350, toDeg: 5 }];
    const placed = placeReeds(world, other, worldConfig.seed);
    expect(placed.length).toBeGreaterThan(20);
    for (const reed of placed) expect(other.some((arc) => arcContains(arc, angleOf(reed)))).toBe(true);
    for (const arc of other) expect(longestGapM(arc, placed)).toBeLessThan(2.3);
  });

  it('grows reeds only in shallow water, never on the band', () => {
    // "A few metres" as a number of its own, not read from the config, so that a config
    // that pushes beds out into open water fails here. Most clumps are already rooted at
    // maxRootDepthM (the bed falls away faster than that), so depth alone cannot catch it.
    const FEW_METRES = 4;
    expect(worldConfig.reeds.maxInsideShoreM).toBeLessThanOrEqual(FEW_METRES);
    for (const reed of reeds) {
      expect(isWalkable(world, reed.x, reed.z)).toBe(false);
      expect(reed.y).toBeLessThan(WATER_LEVEL);
      expect(reed.y).toBeGreaterThanOrEqual(-worldConfig.reeds.maxRootDepthM);
      // In the water, within a few metres of the shoreline: measured along the ray from the
      // lake centre, as far inside the shore as the config allows and no further.
      const { centerX, centerZ, radiusX, radiusZ } = world.lake;
      expect(((reed.x - centerX) / radiusX) ** 2 + ((reed.z - centerZ) / radiusZ) ** 2).toBeLessThan(1);
      const angle = Math.atan2(reed.z - centerZ, reed.x - centerX);
      const insideShoreM = shoreRadiusAt(world, angle) - Math.hypot(reed.x - centerX, reed.z - centerZ);
      expect(insideShoreM).toBeGreaterThanOrEqual(worldConfig.reeds.minInsideShoreM - 1e-6);
      expect(insideShoreM).toBeLessThanOrEqual(worldConfig.reeds.maxInsideShoreM + 1e-6);
      expect(insideShoreM).toBeLessThanOrEqual(FEW_METRES);
    }
  });

  it('leaves open water in front of the spawn points, also for an arc that the data puts right there', () => {
    for (const reed of reeds) {
      expect(distanceToNearestSpawn(world, reed.x, reed.z)).toBeGreaterThanOrEqual(worldConfig.reeds.spawnClearanceM);
    }
    // An arc over the spawn points (they are at about 255..285 degrees): the bed is cut back, not drawn over them.
    const overSpawns = placeReeds(world, [{ fromDeg: 235, toDeg: 305 }], worldConfig.seed);
    expect(overSpawns.length).toBeGreaterThan(0);
    for (const reed of overSpawns) expect(distanceToNearestSpawn(world, reed.x, reed.z)).toBeGreaterThanOrEqual(worldConfig.reeds.spawnClearanceM);
  });
});

// A zone unlike the MVP lake: a long thin lake, where the band is much wider along a
// ray than shoreBandM, with spawn points right at both edges of the band. Sampling
// positions alone is not enough here; the footprint and spawn checks have to work.
describe('placement on an awkward zone', () => {
  const thin = {
    lake: { centerX: 5, centerZ: -3, radiusX: 40, radiusZ: 9 },
    shoreBandM: 6,
    spawnPoints: [
      { x: 5, z: -17.95, yaw: 0 },
      { x: 5, z: -12.05, yaw: 0 },
      { x: 44, z: 2, yaw: 0 },
    ],
  };
  const walkableNear = (x: number, z: number, radius: number) => {
    for (let dx = -radius; dx <= radius; dx += radius / 12) {
      for (let dz = -radius; dz <= radius; dz += radius / 12) {
        if (dx * dx + dz * dz <= radius * radius && isWalkable(thin, x + dx, z + dz)) return true;
      }
    }
    return false;
  };

  it('is a valid test zone: its spawn points are walkable', () => {
    for (const spawn of thin.spawnPoints) expect(isWalkable(thin, spawn.x, spawn.z)).toBe(true);
  });

  it('still keeps every prop off the band and away from the spawn points', () => {
    for (const seed of [1, 2, 3, 4, 5]) {
      const props = placeProps(thin, sources, seed);
      expect(props.length).toBeGreaterThan(10);
      for (const prop of props) {
        expect(walkableNear(prop.x, prop.z, prop.footprintM), `${prop.assetId} seed ${seed}`).toBe(false);
        expect(distanceToNearestSpawn(thin, prop.x, prop.z), `${prop.assetId} seed ${seed}`).toBeGreaterThanOrEqual(
          prop.footprintM + worldConfig.props.spawnClearanceM,
        );
      }
    }
  });

  it('still keeps every tree off the band', () => {
    const trees = placeTrees(thin, 3, 9);
    expect(trees.length).toBeGreaterThan(100);
    for (const tree of trees) expect(walkableNear(tree.x, tree.z, 1)).toBe(false);
  });
});
