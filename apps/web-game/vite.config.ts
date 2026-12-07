import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';
import pkg from './package.json' with { type: 'json' };

/** The Go server (services/server). The client only ever talks to it through this proxy in dev. */
const SERVER_ORIGIN = 'http://localhost:8080';

export default defineConfig({
  plugins: [react()],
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
    // The start-up chunk (Babylon core with PBR, shadows and post-processing, React, protobuf)
    // is ~1.9 MB minified (~500 kB gzip). Warn only if it grows past that.
    chunkSizeWarningLimit: 2000,
  },
  test: {
    include: ['src/**/*.test.ts'],
    // A few tests simulate hundreds of thousands of frames; the 5 s default fails
    // spuriously when the machine is busy.
    testTimeout: 30000,
  },
});
