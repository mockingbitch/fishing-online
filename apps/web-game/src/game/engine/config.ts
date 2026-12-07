/**
 * Engine timing constants. These are engineering settings, not gameplay balance.
 */
export const engineConfig = {
  /** Client update rate. The server ticks at 30 Hz (PLAN.md 11.1); the client steps at twice that. */
  fixedStepSeconds: 1 / 60,
  /** Frames longer than this are truncated instead of simulated (background tab, debugger pause). */
  maxFrameSeconds: 0.25,
  /** How often the FPS readout is refreshed. */
  fpsWindowSeconds: 0.5,
  /** Upper bound for devicePixelRatio; rendering at 3x on phones costs more than it shows. */
  maxDeviceRatio: 2,
} as const;
