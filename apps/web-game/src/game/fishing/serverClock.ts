export interface ServerClockConfig {
  smoothing: number;
  snapMs: number;
}

/**
 * Estimates the server's tick count between snapshots, as a fraction, so that things
 * the server schedules by tick (BiteSignal.start_tick) happen at the right moment on
 * screen and move smoothly at any frame rate.
 *
 * Every snapshot is one sample: "tick T was the newest when I received this". The
 * clock keeps the offset between server time (tick * tick length) and the local
 * clock. Samples jitter with the network, so a new one only nudges the offset, unless
 * it is far off (first sample, a tab that slept), in which case it replaces it.
 *
 * The clock therefore runs behind the real server by the network delay. That is the
 * right clock for drawing: it is the time of the newest state the client can know.
 */
export class ServerTickClock {
  private readonly tickMs: number;
  private offsetMs = 0;
  private hasSample = false;

  constructor(
    tickRateHz: number,
    private readonly config: ServerClockConfig,
  ) {
    if (!(tickRateHz > 0) || !Number.isFinite(tickRateHz)) throw new RangeError(`tickRateHz must be positive, got ${tickRateHz}`);
    this.tickMs = 1000 / tickRateHz;
  }

  get synced(): boolean {
    return this.hasSample;
  }

  /** @param localMs when the snapshot with `serverTick` arrived, on the local monotonic clock */
  sample(serverTick: number, localMs: number): void {
    if (!Number.isFinite(serverTick) || !Number.isFinite(localMs)) return;
    const offset = serverTick * this.tickMs - localMs;
    if (!this.hasSample || Math.abs(offset - this.offsetMs) > this.config.snapMs) {
      this.offsetMs = offset;
      this.hasSample = true;
      return;
    }
    this.offsetMs += (offset - this.offsetMs) * this.config.smoothing;
  }

  /** The server tick at local time `localMs`, with a fractional part. 0 before the first sample. */
  tickAt(localMs: number): number {
    return this.hasSample ? (localMs + this.offsetMs) / this.tickMs : 0;
  }

  /** Seconds from server tick `fromTick` to local time `localMs`; negative while `fromTick` is still ahead. */
  secondsSince(fromTick: number, localMs: number): number {
    return ((this.tickAt(localMs) - fromTick) * this.tickMs) / 1000;
  }
}
