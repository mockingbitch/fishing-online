/** Tick rates the client accepts from a Welcome. Outside this range the join is treated as a protocol error. */
export const MIN_TICK_RATE_HZ = 1;
export const MAX_TICK_RATE_HZ = 240;

export function isValidTickRate(tickRateHz: number): boolean {
  return Number.isInteger(tickRateHz) && tickRateHz >= MIN_TICK_RATE_HZ && tickRateHz <= MAX_TICK_RATE_HZ;
}

/**
 * Decides on which fixed steps of the game loop an input is due, so the client
 * produces exactly one input per server tick whatever the two rates are.
 *
 * It counts whole steps and derives the number of ticks elapsed from the count, so
 * no rounding error accumulates: after N steps exactly floor(N * stepSeconds * tickRate)
 * inputs have been due. With a 1/60 s step and 30 Hz that is every second step; with
 * 20 Hz every third; with 25 Hz the pattern 3-2-3-2-2 steps; above 60 Hz several per step.
 */
export class InputPacer {
  readonly tickSeconds: number;
  private readonly ticksPerStep: number;
  private steps = 0;
  private produced = 0;

  constructor(stepSeconds: number, tickRateHz: number) {
    if (!(stepSeconds > 0) || !Number.isFinite(stepSeconds)) {
      throw new RangeError(`stepSeconds must be a positive finite number, got ${stepSeconds}`);
    }
    if (!isValidTickRate(tickRateHz)) {
      throw new RangeError(`tickRateHz must be an integer in [${MIN_TICK_RATE_HZ}, ${MAX_TICK_RATE_HZ}], got ${tickRateHz}`);
    }
    this.tickSeconds = 1 / tickRateHz;
    this.ticksPerStep = stepSeconds * tickRateHz;
  }

  /** Advances by one fixed step. Returns how many inputs are due in it (usually 0 or 1). */
  step(): number {
    this.steps++;
    // The epsilon absorbs the rounding of ticksPerStep itself (1/60 * 30 is not exactly 0.5 in general).
    const due = Math.floor(this.steps * this.ticksPerStep + 1e-9) - this.produced;
    this.produced += due;
    return due;
  }

  /**
   * How far the current tick has progressed, in [0, 1], for interpolating between
   * the previous and the current simulated position.
   * @param loopAlpha the game loop's interpolation factor between fixed steps
   */
  tickAlpha(loopAlpha: number): number {
    const elapsed = this.steps * this.ticksPerStep + 1e-9 - this.produced + loopAlpha * this.ticksPerStep;
    return Math.min(1, Math.max(0, elapsed));
  }
}
