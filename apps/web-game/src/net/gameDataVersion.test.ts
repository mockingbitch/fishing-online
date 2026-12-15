import { hashDataDir } from '@ufj/game-data/datahash';
import { describe, expect, it } from 'vitest';
import builtHash from 'virtual:ufj-game-data-hash';
import { GAME_DATA_SHA256 } from './gameDataVersion';

describe('game data version (scripts/gameDataHashPlugin.mjs)', () => {
  it('is the hash of the shipped packages/game-data/data, the same value the server computes', () => {
    // vitest runs with vite.config.ts and no alias: the plugin resolves @ufj/game-data/<name> to the shipped files.
    const dataDir = decodeURIComponent(new URL('../../../../packages/game-data/data', import.meta.url).pathname);
    expect(builtHash).toMatch(/^[0-9a-f]{64}$/);
    expect(builtHash).toBe(hashDataDir(dataDir));
    expect(GAME_DATA_SHA256).toBe(builtHash);
  });
});
