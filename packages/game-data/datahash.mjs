/**
 * Version hash of the game data (docs/design/phase-7-game-data-version.md section 2).
 *
 * The hash covers exactly the five files the server reads, in a fixed order, byte for byte as
 * they are on disk (no JSON normalisation, so documentation fields such as "note" count too):
 *
 *   manifest = "ufj-game-data/1\n" + for each f in order: f + ".json " + hex(sha256(bytes_f)) + "\n"
 *   game_data_sha256 = hex(sha256(manifest))      // lowercase, 64 characters
 *
 * The client sends it in JoinSession.game_data_sha256 and the server refuses a join whose hash
 * differs from its own. The Go side (services/server/internal/gamedata/datahash.go) computes the
 * same value; testdata/datahash-vectors.json is the shared set of cases both sides run.
 *
 * Node only (the Vite plugin and tests); the browser never computes the hash.
 */
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

/** The data files in hash order, without .json. Same order as DATA_FILES in fixtures.mjs. */
export const HASH_FILES = Object.freeze(['species', 'gear', 'zones', 'fishing', 'progression']);

/** First line of the manifest; a change of the formula changes it. */
export const MANIFEST_HEADER = 'ufj-game-data/1\n';

const sha256Hex = (bytes) => createHash('sha256').update(bytes).digest('hex');

/**
 * Hash of the five files given as raw bytes, keyed by name without .json. Throws when one is
 * missing or not bytes; other keys are ignored.
 */
export function hashDataFiles(files) {
  let manifest = MANIFEST_HEADER;
  for (const name of HASH_FILES) {
    const bytes = files?.[name];
    if (!(bytes instanceof Uint8Array)) throw new Error(`game data hash: ${name}.json is missing`);
    manifest += `${name}.json ${sha256Hex(bytes)}\n`;
  }
  return sha256Hex(Buffer.from(manifest, 'utf8'));
}

/** Hash of the five files in a directory (the shipped data/ or a fixture directory). */
export function hashDataDir(dir) {
  return hashDataFiles(Object.fromEntries(HASH_FILES.map((name) => [name, readFileSync(join(dir, `${name}.json`))])));
}
