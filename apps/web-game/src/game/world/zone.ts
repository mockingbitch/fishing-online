import type { LakeWorld, MoveZone } from '@ufj/game-data/movement';
import zonesFile from '@ufj/game-data/zones';
import { zoneMethods, type MethodId } from '../fishing/method';

/** The only zone of the MVP (PLAN.md 3.2). */
export const MVP_ZONE_ID = 'freshwater_lake_01';

/** A stretch of shoreline with a reed bed: degrees around the lake centre, 0 along +x, growing towards +z. */
export interface ReedArc {
  id: string;
  fromDeg: number;
  /** Smaller than fromDeg when the arc passes through 0 degrees. */
  toDeg: number;
}

/** The part of a game-data zone the client needs. */
export interface ZoneDef extends MoveZone {
  id: string;
  world: LakeWorld;
  /**
   * Where reeds grow. This is gameplay data, not decoration: grass carp live in front
   * of reed beds, so the beds are drawn exactly in these arcs and nowhere else.
   */
  reedArcs: readonly ReedArc[];
  /** Fishing methods the zone offers (zones.json `methods`); the first is the default. Never empty. */
  methods: readonly MethodId[];
}

/** @throws if game-data has no zone with this id. */
export function loadZone(id: string): ZoneDef {
  const zone = zonesFile.zones.find((candidate) => candidate.id === id);
  if (!zone) throw new Error(`game-data has no zone "${id}"`);
  return { id: zone.id, world: zone.world, movement: zone.movement, reedArcs: zone.features.reedArcs, methods: zoneMethods((zone as { methods?: string[] }).methods) };
}
