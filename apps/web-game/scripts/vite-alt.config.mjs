// A second dev server for the browser scripts, pointed at another game server (for example
// `SERVER_ADDR=127.0.0.1:18089 make server-short-day`) without touching the one on :5173.
// Its own port and its own dependency cache, so the main dev server's node_modules/.vite is
// never rewritten. Run from apps/web-game:
//   UFJ_SERVER=http://127.0.0.1:18089 UFJ_PORT=5199 npx vite --config scripts/vite-alt.config.mjs
//
// UFJ_GAME_DATA_DIR (optional): a directory written by packages/game-data/make-fixture.mjs, the same
// one the fixture server reads (GAME_DATA_DIR). The client then imports species, gear, zones, fishing
// and progression from there instead of packages/game-data/data, so it sees the fixture's data
// (docs/design/phase-6-snakehead.md section 3).
//
// Phase 7 (docs/design/phase-7-game-data-version.md): the client sends the hash of the data it embeds
// (scripts/gameDataHashPlugin.mjs, inherited from vite.config.ts) and the server refuses a join whose hash
// is not its own (REASON_GAME_DATA_MISMATCH: banner "The game was updated..." with Reload). So
// UFJ_GAME_DATA_DIR must point at exactly the directory the server reads, as an absolute path:
// `make server-short-day` and `make server-fixture FIXTURE=...` write it to <repo>/.cache/game-data/<name>
// and print the line to use. Without UFJ_GAME_DATA_DIR the client embeds packages/game-data/data and only
// joins a server on the shipped data (`make server`). A fixture directory written by the Go tests
// (gamedatatest) differs byte for byte from make-fixture.mjs's, so it never matches. From the repo root:
//   SERVER_ADDR=127.0.0.1:18096 WS_ALLOWED_ORIGINS=http://localhost:5212,http://127.0.0.1:5212 make server-fixture FIXTURE=snakehead-lake
//   cd apps/web-game && UFJ_GAME_DATA_DIR=$PWD/../../.cache/game-data/snakehead-lake UFJ_SERVER=http://127.0.0.1:18096 UFJ_PORT=5212 npx vite --config scripts/vite-alt.config.mjs
// Compare: window.__ufjDebug.gameDataSha256 (development builds; also logged as a warning) with
// GET /api/v1/version .gameDataSha256 of the server.
import { existsSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { mergeConfig, searchForWorkspaceRoot } from 'vite';
import base from '../vite.config.ts';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const target = process.env.UFJ_SERVER ?? 'http://127.0.0.1:18089';
const port = Number(process.env.UFJ_PORT ?? 5199);

const DATA_FILES = ['species', 'gear', 'zones', 'fishing', 'progression'];
const dataDir = process.env.UFJ_GAME_DATA_DIR ? path.resolve(process.env.UFJ_GAME_DATA_DIR) : null;
if (dataDir) {
  const missing = DATA_FILES.filter((file) => !existsSync(path.join(dataDir, `${file}.json`)));
  if (missing.length > 0) throw new Error(`UFJ_GAME_DATA_DIR=${dataDir} lacks ${missing.map((f) => `${f}.json`).join(', ')}`);
  console.log(`[vite-alt] game data from ${dataDir}`);
}
const dataAlias = dataDir ? [{ find: new RegExp(`^@ufj/game-data/(${DATA_FILES.join('|')})$`), replacement: `${dataDir}/$1.json` }] : [];

// The proxy is replaced, not merged: mergeConfig would keep the :8080 targets.
const server = { ...base.server };
delete server.proxy;
export default mergeConfig(
  { ...base, server },
  {
    root,
    cacheDir: path.join(root, `node_modules/.vite-alt-${port}`),
    resolve: { alias: dataAlias },
    server: {
      port,
      strictPort: true,
      // The fixture directory lies outside the workspace; the dev server must be allowed to serve it.
      ...(dataDir ? { fs: { allow: [searchForWorkspaceRoot(root), dataDir] } } : {}),
      proxy: {
        '/healthz': target,
        '/readyz': target,
        '/api': target,
        '/ws': { target, ws: true },
      },
    },
  },
);
