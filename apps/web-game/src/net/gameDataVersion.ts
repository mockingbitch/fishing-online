import builtHash from 'virtual:ufj-game-data-hash';

/**
 * Hash of the game data this client was built with (docs/design/phase-7-game-data-version.md):
 * species, gear, zones, fishing and progression as bytes, hashed at build time by
 * scripts/gameDataHashPlugin.mjs. Sent in JoinSession.game_data_sha256; the server refuses a join
 * whose hash is not its own (REASON_GAME_DATA_MISMATCH). A declaration of what this client draws
 * and predicts with, not a result and not an anti-cheat measure: every result is the server's.
 */
export const GAME_DATA_SHA256: string = builtHash;
