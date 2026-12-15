// Vite plugin: the hash of the game data the client is built with (docs/design/phase-7-game-data-version.md
// sections 3.2 and 13.2). The client sends it in JoinSession.game_data_sha256; the server refuses a
// join whose hash differs from its own.
//
// - `import hash from 'virtual:ufj-game-data-hash'` gives the hash as a string (src/net/gameDataVersion.ts).
// - The five files are found with this.resolve('@ufj/game-data/<name>', <root>/src/main.tsx), the same
//   way the bundle imports them, so an alias (scripts/vite-alt.config.mjs with UFJ_GAME_DATA_DIR) makes
//   the plugin hash the fixture directory the bundle embeds.
// - In a build, the hash is also written to dist/game-data.sha256 (one line of hex), so a deploy step can
//   compare it with GET /api/v1/version .gameDataSha256 of the server before moving traffic.
//
// Registered once, in vite.config.ts; vite-alt inherits it through mergeConfig.
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { HASH_FILES, hashDataFiles } from '@ufj/game-data/datahash';

export const GAME_DATA_HASH_MODULE = 'virtual:ufj-game-data-hash';
const RESOLVED_ID = `\0${GAME_DATA_HASH_MODULE}`;
/** File name of the hash in the build output. */
export const GAME_DATA_HASH_FILE = 'game-data.sha256';

/** @returns {import('vite').Plugin} */
export function gameDataHashPlugin() {
  let root = process.cwd();
  /** @type {string | null} */
  let lastHash = null;

  /**
   * Hashes the five files the bundle imports, as raw bytes, and watches them (only while a build or
   * dev server can still add watch files: not in generateBundle).
   */
  const compute = async (ctx, watch) => {
    const importer = path.join(root, 'src/main.tsx');
    /** @type {Record<string, Uint8Array>} */
    const files = {};
    for (const name of HASH_FILES) {
      const resolved = await ctx.resolve(`@ufj/game-data/${name}`, importer, { skipSelf: true });
      if (!resolved || resolved.external) throw new Error(`[ufj-game-data-hash] cannot resolve @ufj/game-data/${name} from ${importer}`);
      const file = resolved.id.split('?')[0];
      files[name] = await readFile(file);
      if (watch) ctx.addWatchFile(file);
    }
    lastHash = hashDataFiles(files);
    return lastHash;
  };

  return {
    name: 'ufj-game-data-hash',
    configResolved(config) {
      root = config.root;
    },
    resolveId(id) {
      return id === GAME_DATA_HASH_MODULE ? RESOLVED_ID : null;
    },
    async load(id) {
      if (id !== RESOLVED_ID) return null;
      const hash = await compute(this, true);
      return `export default ${JSON.stringify(hash)};\n`;
    },
    async generateBundle() {
      // Normally the client imported the module and the hash is known; compute it otherwise, so the
      // file a deploy compares is never missing from a build.
      const hash = lastHash ?? (await compute(this, false));
      this.emitFile({ type: 'asset', fileName: GAME_DATA_HASH_FILE, source: `${hash}\n` });
    },
  };
}
