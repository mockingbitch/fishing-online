import { describe, expect, it, vi } from 'vitest';
import { DEFAULT_ZONE_ID, listZones, loadZone, resolveZoneId, zoneDefFrom } from './zone';
import { fixtureZones, flatChannelZone } from './testing/zones';

describe('zones', () => {
  it('lists the one zone of the shipped data, so the zone picker stays hidden', () => {
    expect(listZones()).toEqual([{ id: DEFAULT_ZONE_ID, name: 'Hồ nước ngọt' }]);
  });

  it('opens ?zone= when game-data has it, and the default otherwise (saying so for an unknown id)', () => {
    const zones = [
      { id: DEFAULT_ZONE_ID, name: 'lake' },
      { id: 'channel_flat_01', name: 'channel' },
    ];
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    expect(resolveZoneId('', zones)).toBe(DEFAULT_ZONE_ID);
    expect(resolveZoneId('?zone=', zones)).toBe(DEFAULT_ZONE_ID);
    expect(warn).not.toHaveBeenCalled();
    expect(resolveZoneId('?zone=channel_flat_01', zones)).toBe('channel_flat_01');
    expect(resolveZoneId('?fake&zone=channel_flat_01&bots=2', zones)).toBe('channel_flat_01');
    expect(resolveZoneId('?zone=nowhere', zones)).toBe(DEFAULT_ZONE_ID);
    expect(warn).toHaveBeenCalledTimes(1);
    // Data without the default zone opens its first.
    expect(resolveZoneId('', [{ id: 'channel_flat_01', name: 'channel' }])).toBe('channel_flat_01');
    warn.mockRestore();
  });

  it('loads the lake with its reed arcs, and refuses an id game-data does not have', () => {
    const lake = loadZone(DEFAULT_ZONE_ID);
    expect(lake.reedArcs.length).toBeGreaterThan(0);
    expect(lake.methods).toEqual(['float', 'bottom']);
    expect(() => loadZone('channel_flat_01')).toThrow(/no zone "channel_flat_01"/);
  });

  it('loads a channel of a fixture: its world as given, no reed arcs, its methods', async () => {
    const channel = await flatChannelZone();
    expect(channel.world.channel).toEqual({ originX: -100, originZ: 10, lengthM: 200, widthM: 28 });
    expect(channel.world.solids?.map((solid) => solid.id)).toEqual(['groyne_01']);
    expect(channel.reedArcs).toEqual([]);
    expect(channel.methods).toEqual(['float', 'bottom']);
    // The fixture keeps the lake: two zones, so the picker would show.
    expect((await fixtureZones('flat-channel')).map((zone) => zoneDefFrom(zone).id)).toEqual([DEFAULT_ZONE_ID, 'channel_flat_01']);
  });
});
