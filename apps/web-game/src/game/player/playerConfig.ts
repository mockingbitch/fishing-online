/**
 * Client-side settings for the player's own character. Engineering and presentation
 * values only: movement speeds come from game-data and the server decides positions.
 */
export const playerConfig = {
  /**
   * Most inputs that may wait for the server's acknowledgement, in seconds of input.
   * When the buffer is full the client stops producing inputs (the character stands
   * still) until the server acknowledges again.
   */
  maxPendingSeconds: 2,
  /** Time constant with which a server correction is blended out of the rendered position. */
  correctionSmoothingSeconds: 0.1,
  /** Corrections larger than this are shown at once: blending them would look like sliding. */
  correctionSnapM: 3,
  /** Corrections below this are float32 rounding of the wire format, not mispredictions. */
  correctionNoiseM: 1e-4,
  /** How fast the character turns towards its movement direction, 1/seconds. */
  turnRate: 12,
  /** How often the debug readout is rewritten. */
  debugRefreshSeconds: 0.2,
  mannequin: {
    /** Distance covered by one full walk cycle (two steps). */
    walkStrideM: 1.45,
    runStrideM: 2.4,
    /** How fast the pose blends between standing, walking and running, 1/seconds. */
    blendRate: 9,
  },
} as const;
