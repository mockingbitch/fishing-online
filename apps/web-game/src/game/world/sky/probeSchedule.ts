/** When the sky probe is remade; pure, so it can be tested without a GPU. */
export interface ProbeScheduleConfig {
  /** Seconds between two probes. */
  refreshS: number;
  /** A jump of the day (share) or of the cloud cover this large remakes the probe at once. */
  jumpDayFrac: number;
  jumpCover: number;
  /** After a failure, refreshes to wait (with the flat fallback) before a probe is tried again. */
  retryAfterRefreshes: number;
  /**
   * The probe is remade early once the correction between probes (environmentIntensity over what the sky's
   * curve alone gives) is this far from 1 either way: the probe's sky no longer looks like the sky now (the
   * water mirrors a night sky under the morning's grey deck), whatever the light adds up to.
   */
  earlyCorrection: number;
  /** ... but not sooner than this many seconds after the last probe started. */
  earlyMinS: number;
}

export class ProbeSchedule {
  private sinceRefreshS = 0;
  private lastFrac = Number.NaN;
  private lastCover = Number.NaN;
  private failed = false;
  private refreshesSinceFailure = 0;

  constructor(readonly config: ProbeScheduleConfig) {}

  /** The next frame is due a probe whatever happened (a new probe size). */
  forceDue(): void {
    this.sinceRefreshS = Number.POSITIVE_INFINITY;
  }

  get failing(): boolean {
    return this.failed;
  }

  failure(): void {
    this.failed = true;
    this.refreshesSinceFailure = 0;
  }

  success(): void {
    this.failed = false;
  }

  /**
   * Whether to start a probe this frame.
   * @param blocked a probe is being made, the drawn time is not the server's yet, or the sky has not loaded
   * @param correction environmentIntensity over what the sky's curve alone gives for the probe in use (1: none)
   */
  due(frameSeconds: number, dayFrac: number, cover: number, blocked: boolean, correction = 1): boolean {
    this.sinceRefreshS += Number.isFinite(frameSeconds) && frameSeconds > 0 ? frameSeconds : 0;
    if (blocked) return false;
    const first = Number.isNaN(this.lastFrac);
    const dayJump = first ? 0 : Math.abs(dayFrac - this.lastFrac);
    const jumped = Math.min(dayJump, 1 - dayJump) > this.config.jumpDayFrac || Math.abs(cover - this.lastCover) > this.config.jumpCover;
    // A correction of 0 (the lake black between probes) is as far off as it gets; NaN tells nothing.
    const off = correction > 0 ? Math.abs(Math.log(correction)) : correction === 0 ? Number.POSITIVE_INFINITY : 0;
    const early = off > Math.log(this.config.earlyCorrection) && this.sinceRefreshS >= this.config.earlyMinS;
    if (!first && !jumped && !early && this.sinceRefreshS < this.config.refreshS) return false;
    this.sinceRefreshS = 0;
    this.lastFrac = dayFrac;
    this.lastCover = cover;
    // After a failure, the flat fallback stays for a few refreshes before a probe is tried again.
    if (this.failed && ++this.refreshesSinceFailure < this.config.retryAfterRefreshes) return false;
    return true;
  }
}
