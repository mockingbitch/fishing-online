/**
 * Fixed-timestep accumulator (PLAN.md 10.2).
 *
 * Rendering runs at whatever rate the display gives us; updates always advance
 * in steps of exactly `stepSeconds`. The leftover time is exposed as `alpha`
 * so rendering can interpolate between the previous and the current step.
 */
export class FixedTimestep {
  readonly stepSeconds: number;
  readonly maxFrameSeconds: number;
  private accumulator = 0;
  private truncated = 0;

  /**
   * @param stepSeconds     Length of one update step.
   * @param maxFrameSeconds Longest frame that is simulated. A longer frame (tab in
   *                        background, debugger pause) is truncated to this length:
   *                        at most maxFrameSeconds / stepSeconds catch-up steps run
   *                        and the rest of the elapsed time is discarded.
   */
  constructor(stepSeconds: number, maxFrameSeconds: number) {
    if (!(stepSeconds > 0) || !Number.isFinite(stepSeconds)) {
      throw new RangeError(`stepSeconds must be a positive finite number, got ${stepSeconds}`);
    }
    if (!(maxFrameSeconds >= stepSeconds) || !Number.isFinite(maxFrameSeconds)) {
      throw new RangeError(
        `maxFrameSeconds must be finite and >= stepSeconds, got ${maxFrameSeconds}`,
      );
    }
    this.stepSeconds = stepSeconds;
    this.maxFrameSeconds = maxFrameSeconds;
  }

  /**
   * The part of a frame that is simulated: 0 for zero, negative and non-finite
   * values, otherwise the frame length truncated to maxFrameSeconds.
   */
  clampFrame(frameSeconds: number): number {
    if (!Number.isFinite(frameSeconds) || frameSeconds <= 0) return 0;
    return Math.min(frameSeconds, this.maxFrameSeconds);
  }

  /**
   * Total time cut off frames longer than maxFrameSeconds since the start: time that
   * passed on the clock but was never simulated. It grows steadily when the frame
   * rate is below 1 / maxFrameSeconds. For diagnostics.
   */
  get truncatedSeconds(): number {
    return this.truncated;
  }

  /**
   * Feeds one rendered frame into the accumulator (after clampFrame) and runs every step that is due.
   * @returns the number of steps that ran.
   */
  advance(frameSeconds: number, step: (stepSeconds: number) => void): number {
    const simulated = this.clampFrame(frameSeconds);
    if (Number.isFinite(frameSeconds) && frameSeconds > simulated) this.truncated += frameSeconds - simulated;
    this.accumulator += simulated;
    let steps = 0;
    while (this.accumulator >= this.stepSeconds) {
      this.accumulator -= this.stepSeconds;
      steps++;
      step(this.stepSeconds);
    }
    return steps;
  }

  /** Fraction of a step already elapsed since the last update, in [0, 1). */
  get alpha(): number {
    return this.accumulator / this.stepSeconds;
  }

  /** Drops leftover time, e.g. after a scene change. */
  reset(): void {
    this.accumulator = 0;
  }
}
