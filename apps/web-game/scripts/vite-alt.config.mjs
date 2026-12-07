// A second dev server for the browser scripts, pointed at another game server (for example
// `SERVER_ADDR=127.0.0.1:18089 make server-short-day`) without touching the one on :5173.
// Its own port and its own dependency cache, so the main dev server's node_modules/.vite is
// never rewritten. Run from apps/web-game:
//   UFJ_SERVER=http://127.0.0.1:18089 UFJ_PORT=5199 npx vite --config scripts/vite-alt.config.mjs
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { mergeConfig } from 'vite';
import base from '../vite.config.ts';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const target = process.env.UFJ_SERVER ?? 'http://127.0.0.1:18089';
const port = Number(process.env.UFJ_PORT ?? 5199);

// The proxy is replaced, not merged: mergeConfig would keep the :8080 targets.
const server = { ...base.server };
delete server.proxy;
export default mergeConfig(
  { ...base, server },
  {
    root,
    cacheDir: path.join(root, `node_modules/.vite-alt-${port}`),
    server: {
      port,
      strictPort: true,
      proxy: {
        '/healthz': target,
        '/readyz': target,
        '/api': target,
        '/ws': { target, ws: true },
      },
    },
  },
);
