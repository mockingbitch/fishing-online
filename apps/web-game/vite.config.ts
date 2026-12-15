import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';
import pkg from './package.json' with { type: 'json' };
import { gameDataHashPlugin } from './scripts/gameDataHashPlugin.mjs';

/** The Go server (services/server). The client only ever talks to it through this proxy in dev. */
const SERVER_ORIGIN = 'http://localhost:8080';

export default defineConfig({
  // gameDataHashPlugin: virtual:ufj-game-data-hash and dist/game-data.sha256 (docs/design/phase-7-game-data-version.md).
  plugins: [react(), gameDataHashPlugin()],
  define: {
    __APP_VERSION__: JSON.stringify(pkg.version),
  },
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      '/healthz': SERVER_ORIGIN,
      '/readyz': SERVER_ORIGIN,
      '/api': SERVER_ORIGIN,
      // The realtime connection (packages/game-protocol): binary WebSocket frames.
      '/ws': { target: SERVER_ORIGIN, ws: true },
    },
  },
  build: {
    // The game chunk (GameCanvas: Babylon core with PBR, shadows and post-processing) is ~1.65 MB
    // minified (~450 kB gzip); the entry chunk (React, protobuf, login, HUD) ~335 kB. The game chunk
    // is loaded lazily and prefetched by App. Warn if any chunk grows past 2000 kB.
    chunkSizeWarningLimit: 2000,
  },
  test: {
    include: ['src/**/*.test.ts'],
    // A few tests simulate hundreds of thousands of frames; the 5 s default fails
    // spuriously when the machine is busy.
    testTimeout: 30000,
  },
});
