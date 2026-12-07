/** When the sky probe is remade; pure, so it can be tested without a GPU. */
export interface ProbeScheduleConfig {
  /** Seconds between two probes. */
  refreshS: number;
  /** A jump of the day (share) or of the cloud cover this large remakes the probe at once. */
  jumpDayFrac: number;
  jumpCover: number;
  /** After a failure, refreshes to wait (with the flat fallback) before a probe is tried again. */
  retryAfterRefreshes: number;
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
   */
  due(frameSeconds: number, dayFrac: number, cover: number, blocked: boolean): boolean {
    this.sinceRefreshS += Number.isFinite(frameSeconds) && frameSeconds > 0 ? frameSeconds : 0;
    if (blocked) return false;
    const first = Number.isNaN(this.lastFrac);
    const dayJump = first ? 0 : Math.abs(dayFrac - this.lastFrac);
    const jumped = Math.min(dayJump, 1 - dayJump) > this.config.jumpDayFrac || Math.abs(cover - this.lastCover) > this.config.jumpCover;
    if (!first && !jumped && this.sinceRefreshS < this.config.refreshS) return false;
    this.sinceRefreshS = 0;
    this.lastFrac = dayFrac;
    this.lastCover = cover;
    // After a failure, the flat fallback stays for a few refreshes before a probe is tried again.
    if (this.failed && ++this.refreshesSinceFailure < this.config.retryAfterRefreshes) return false;
    return true;
  }
}
