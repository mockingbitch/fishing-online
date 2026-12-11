import { inWater } from '@ufj/game-data/geometry';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { flatChannelZone } from '../../game/world/testing/zones';
import { loadZone, DEFAULT_ZONE_ID } from '../../game/world/zone';
import type { FakeBotOptions } from './fakeBot';

// The bots of `?fake&bots=N` are made with an aim: where they cast towards. It must be the middle of
// the zone's water, so in a channel (whose water is far from the origin) they cast into the water.
const made: FakeBotOptions[] = [];
vi.mock('./fakeBot', () => ({
  FakeBot: class {
    constructor(options: FakeBotOptions) {
      made.push(options);
    }
    tick() {}
    dispose() {}
  },
}));

const { createFakeLink } = await import('./fakeLink');

describe('createFakeLink bots aim at the middle of the water', () => {
  afterEach(() => void (made.length = 0));

  it('in the flat channel: the middle of the channel, in the water', async () => {
    const zone = await flatChannelZone();
    const link = createFakeLink({ zone, castDistanceM: [10, 25], bots: 2, ambientSignSeconds: 0 });
    link.dispose();
    expect(made).toHaveLength(2);
    const { originX, originZ, lengthM, widthM } = zone.world.channel;
    for (const bot of made) {
      expect(bot.aim.x).toBeCloseTo(originX + lengthM / 2, 6);
      expect(bot.aim.z).toBeCloseTo(originZ + widthM / 2, 6);
      expect(inWater(zone.world, bot.aim.x, bot.aim.z)).toBe(true);
    }
  });

  it('at the lake: the lake centre', () => {
    const zone = loadZone(DEFAULT_ZONE_ID);
    const link = createFakeLink({ zone, castDistanceM: [10, 25], bots: 1, ambientSignSeconds: 0 });
    link.dispose();
    expect(made).toHaveLength(1);
    expect(inWater(zone.world, made[0]!.aim.x, made[0]!.aim.z)).toBe(true);
  });
});
