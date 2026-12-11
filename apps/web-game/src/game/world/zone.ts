import type { MoveZone, ZoneWorld } from '@ufj/game-data/movement';
import zonesFile from '@ufj/game-data/zones';
import { zoneMethods, type MethodId } from '../fishing/method';

/**
 * The zone a page opens when its address names none (or names one game-data does not have):
 * the lake of the MVP (PLAN.md 3.2).
 */
export const DEFAULT_ZONE_ID = 'freshwater_lake_01';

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
  /** A lake (ellipse and shore band) or a channel (straight reach); game-data's geometry.mjs reads both. */
  world: ZoneWorld;
  /**
   * Where reeds grow. This is gameplay data, not decoration: grass carp live in front
   * of reed beds, so the beds are drawn exactly in these arcs and nowhere else. Only a
   * lake has them (game-data forbids them on a channel); empty otherwise.
   */
  reedArcs: readonly ReedArc[];
  /** Fishing methods the zone offers (zones.json `methods`); the first is the default. Never empty. */
  methods: readonly MethodId[];
}

/** A zone as the picker lists it. */
export interface ZoneSummary {
  id: string;
  /** game-data's `nameVi`; the data has no other name. */
  name: string;
}

/** The fields of a zones.json entry this file reads. Anything else is ignored. */
export interface RawZone {
  id: string;
  nameVi?: string;
  world: unknown;
  movement: MoveZone['movement'];
  features?: { reedArcs?: readonly ReedArc[] };
  methods?: readonly string[];
}

const rawZones = (): readonly RawZone[] => zonesFile.zones as unknown as readonly RawZone[];

/**
 * The zones of game-data, in its order. The real data has one (the lake); a fixture
 * directory served by the alternative dev server (UFJ_GAME_DATA_DIR) can have more.
 */
export function listZones(): ZoneSummary[] {
  return rawZones().map((zone) => ({ id: zone.id, name: zone.nameVi ?? zone.id }));
}

/**
 * The zone a page should open, from its query string (`?zone=<id>`). An id game-data does not
 * have is not passed on to the server: the page opens the default zone and says so in the console.
 */
export function resolveZoneId(search: string, zones: readonly ZoneSummary[] = listZones()): string {
  const fallback = zones.some((zone) => zone.id === DEFAULT_ZONE_ID) ? DEFAULT_ZONE_ID : (zones[0]?.id ?? DEFAULT_ZONE_ID);
  const asked = new URLSearchParams(search).get('zone');
  if (asked === null || asked === '') return fallback;
  if (zones.some((zone) => zone.id === asked)) return asked;
  console.warn(`[zone] game-data has no zone "${asked}"; opening "${fallback}" instead.`);
  return fallback;
}

/** The client's view of one zones.json entry. */
export function zoneDefFrom(zone: RawZone): ZoneDef {
  return {
    id: zone.id,
    world: zone.world as ZoneWorld,
    movement: zone.movement,
    reedArcs: zone.features?.reedArcs ?? [],
    methods: zoneMethods(zone.methods),
  };
}

/** @throws if game-data has no zone with this id. */
export function loadZone(id: string): ZoneDef {
  const zone = rawZones().find((candidate) => candidate.id === id);
  if (!zone) throw new Error(`game-data has no zone "${id}"`);
  return zoneDefFrom(zone);
}
