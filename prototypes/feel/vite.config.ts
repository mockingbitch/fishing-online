import { defineConfig } from 'vitest/config';

export default defineConfig({
  test: {
    // The fuzz and balance tests simulate thousands of fights and take a few
    // seconds; the 5 s default fails spuriously when the machine is busy.
    testTimeout: 30000,
  },
});
