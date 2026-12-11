// Test-only helpers for zones: the shipped lake as a LakeWorld, and zones that exist only in a
// game-data fixture (packages/game-data/fixtures.mjs), read the way the fixture server reads them.
import { isLakeWorld } from '@ufj/game-data/geometry';
import type { ChannelWorld, LakeWorld } from '@ufj/game-data/movement';
import { DEFAULT_ZONE_ID, loadZone, zoneDefFrom, type RawZone, type ZoneDef } from '../zone';

/** The shipped lake's world; throws if the default zone is not a lake. */
export function lakeWorldOf(id: string = DEFAULT_ZONE_ID): LakeWorld {
  const { world } = loadZone(id);
  if (!isLakeWorld(world)) throw new Error(`zone "${id}" is not a lake`);
  return world;
}

interface FixturesModule {
  loadData(): { zones: { zones: RawZone[] } };
  applyFixtures(data: unknown, names: string): { zones: { zones: RawZone[] } };
}

// fixtures.mjs is not exported by @ufj/game-data and has no types; it reads files with node:fs,
// so only tests (vitest, under Node) may load it.
const FIXTURES_URL = new URL('../../../../../../packages/game-data/fixtures.mjs', import.meta.url).href;

/** Every zone of game-data with fixtures `names` ("a,b") applied, as the fixture server sees them. */
export async function fixtureZones(names: string): Promise<RawZone[]> {
  const fixtures = (await import(/* @vite-ignore */ FIXTURES_URL)) as FixturesModule;
  return fixtures.applyFixtures(fixtures.loadData(), names).zones.zones;
}

/** One zone of a fixture, as the client loads it. */
export async function fixtureZone(names: string, id: string): Promise<ZoneDef> {
  const zone = (await fixtureZones(names)).find((candidate) => candidate.id === id);
  if (!zone) throw new Error(`fixture ${names} has no zone "${id}"`);
  return zoneDefFrom(zone);
}

/** The flat channel of the flat-channel fixture (docs/design/phase-6-river-step0.md section 3). */
export async function flatChannelZone(): Promise<ZoneDef & { world: ChannelWorld }> {
  const zone = await fixtureZone('flat-channel', 'channel_flat_01');
  if (isLakeWorld(zone.world)) throw new Error('channel_flat_01 is not a channel');
  return zone as ZoneDef & { world: ChannelWorld };
}
