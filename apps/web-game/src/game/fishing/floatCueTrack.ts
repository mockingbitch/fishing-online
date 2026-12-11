import { FishingPhase } from '@ufj/game-protocol';
import { crossedBelow, type FloatCue, type FloatCueParams } from './floatPose';

/** The fields of a FishingState the float cues read. */
export interface FloatCueSample {
  phase: FishingPhase;
  floatDy: number;
}

/** fishingConfig.float's limits on the float cues. */
export interface FloatCueLimits {
  /** A plip this close before a plunge (server seconds) belongs to the same dive and is dropped. */
  plipSuppressS: number;
  /** A cue due longer ago than this is dropped, except the surfacing and, while the bite lasts, the plunge. */
  cueStaleS: number;
}

const isOnWater = (phase: FishingPhase): boolean => phase === FishingPhase.WAITING || phase === FishingPhase.BITING;

/**
 * The float cues of one angler ("plip", "bụp", "lóc"; docs/design/phase-6-snakehead.md section 5).
 *
 * It is fed the server's float_dy one tick at a time, exactly as the states come (one snapshot,
 * one sample), never the per-frame drawn pose: whether a cue is made does not depend on the frame
 * rate (review 2026-12-09: at 3 FPS a per-frame check missed the surfacing, at 2 FPS it said "lóc"
 * after the window had closed). A crossing between two ticks is placed where the straight line
 * between them meets the threshold, which is where the drawn float (interpolated the same way)
 * crosses it; `drain` hands each cue out on the first frame whose drawn tick has reached it.
 *
 * - A plip and a plunge of the same dive (the plip at most plipSuppressS before the plunge) make
 *   the plunge only, when the plip has not gone out yet. A plip already out is cut by the audio.
 * - A sample that is not BITING ends the bite: a surfacing not handed out yet is dropped then, so
 *   "lóc" never sounds once the server has closed the window.
 * - A cue late by more than cueStaleS is dropped, except the newest surfacing and, while the bite
 *   lasts, the newest plunge (the cues to strike and to wait), which go out at once.
 *
 * Presentation only: the cues are read off float_dy, which the server already decided.
 */
export class FloatCueTrack {
  /** Cues handed out since the track was created, by kind. For diagnostics and tests. */
  readonly counts = { plip: 0, plunge: 0, surface: 0 };
  /** Cues made but never handed out: stale, cut by a plunge or by the end of the bite. */
  dropped = 0;
  private inRun = false;
  private lastTick = 0;
  private lastDy = 0;
  private lastPhase = FishingPhase.UNSPECIFIED;
  private plunged = false;
  /** The newest sample was BITING. */
  private biting = false;
  /** Cues not handed out yet, oldest first, with when they are due in server ticks (fractional). */
  private readonly pendingCue: FloatCue[] = [];
  private readonly pendingT: number[] = [];

  constructor(
    private readonly params: FloatCueParams,
    private readonly limits: FloatCueLimits,
  ) {}

  /**
   * One server state of the angler, in tick order; null when they had none (idle, or the cast ended).
   * Anything but a float on the water in one phase ends the run: the next one starts afresh.
   */
  push(tick: number, tickRateHz: number, sample: FloatCueSample | null): void {
    const onWater = sample !== null && isOnWater(sample.phase) && Number.isFinite(sample.floatDy) && Number.isFinite(tick);
    this.biting = onWater && sample.phase === FishingPhase.BITING;
    if (!this.biting) this.dropPending('surface');
    if (!onWater || !sample) {
      this.inRun = false;
      this.plunged = false;
      return;
    }
    const dy = sample.floatDy;
    if (!this.inRun || sample.phase !== this.lastPhase || !(tick > this.lastTick)) {
      this.inRun = true;
      this.plunged = false;
      this.lastPhase = sample.phase;
      this.lastTick = tick;
      this.lastDy = dy;
      return;
    }
    const t0 = this.lastTick;
    const d0 = this.lastDy;
    this.lastTick = tick;
    this.lastDy = dy;
    const p = this.params;
    if (crossedBelow(d0, dy, p.plungeCueDepthM)) {
      const t = crossingTick(t0, d0, tick, dy, -p.plungeCueDepthM);
      this.plunged = true;
      // The plip of the same dive, made in this interval or not handed out yet, gives way to the plunge.
      const suppressTicks = tickRateHz > 0 ? this.limits.plipSuppressS * tickRateHz : 0;
      this.dropPending('plip', t - suppressTicks);
      this.add('plunge', t);
      return;
    }
    if (crossedBelow(d0, dy, p.plipDepthM)) this.add('plip', crossingTick(t0, d0, tick, dy, -p.plipDepthM));
    if (this.plunged && d0 < -p.surfaceCueM && dy >= -p.surfaceCueM) {
      this.plunged = false;
      this.add('surface', crossingTick(t0, d0, tick, dy, -p.surfaceCueM));
    }
  }

  /** Forgets the run and every cue not handed out (game stopped, session resumed). */
  reset(): void {
    this.inRun = false;
    this.plunged = false;
    this.biting = false;
    this.pendingCue.length = 0;
    this.pendingT.length = 0;
  }

  /**
   * Moves the cues due by `drawnTick` (the server tick the float is drawn at this frame) into
   * `out`, oldest first. Late ones are dropped after cueStaleS, except the newest surfacing and,
   * while the bite lasts, the newest plunge. An unknown clock (NaN) hands everything out at once.
   */
  drain(drawnTick: number, tickRateHz: number, out: { push(cue: FloatCue): unknown }): void {
    const cues = this.pendingCue;
    const ts = this.pendingT;
    const known = tickRateHz > 0 && Number.isFinite(drawnTick);
    const staleTicks = this.limits.cueStaleS * tickRateHz;
    // The newest late surfacing and plunge, by index: older ones of the same kind are dropped.
    let lateSurface = -1;
    let latePlunge = -1;
    if (known) {
      for (let i = 0; i < cues.length; i++) {
        const t = ts[i] as number;
        if (t > drawnTick || drawnTick - t <= staleTicks) continue;
        const cue = cues[i];
        if (cue === 'surface') {
          if (lateSurface >= 0) this.dropped++;
          lateSurface = i;
        } else if (cue === 'plunge' && this.biting) {
          if (latePlunge >= 0) this.dropped++;
          latePlunge = i;
        }
      }
    }
    let kept = 0;
    for (let i = 0; i < cues.length; i++) {
      const cue = cues[i] as FloatCue;
      const t = ts[i] as number;
      if (known && t > drawnTick) {
        cues[kept] = cue;
        ts[kept] = t;
        kept++;
        continue;
      }
      const late = known && drawnTick - t > staleTicks;
      if (late && i !== lateSurface && i !== latePlunge) {
        this.dropped++;
        continue;
      }
      this.counts[cue]++;
      out.push(cue);
    }
    cues.length = kept;
    ts.length = kept;
  }

  private add(cue: FloatCue, t: number): void {
    this.pendingCue.push(cue);
    this.pendingT.push(t);
  }

  /** Drops the pending cues of one kind due at `fromTick` or later. */
  private dropPending(kind: FloatCue, fromTick = Number.NEGATIVE_INFINITY): void {
    const cues = this.pendingCue;
    const ts = this.pendingT;
    let kept = 0;
    for (let i = 0; i < cues.length; i++) {
      const cue = cues[i] as FloatCue;
      const t = ts[i] as number;
      if (cue === kind && t >= fromTick) {
        this.dropped++;
        continue;
      }
      cues[kept] = cue;
      ts[kept] = t;
      kept++;
    }
    cues.length = kept;
    ts.length = kept;
  }
}

/** The tick, between two samples, at which the straight line from (t0, d0) to (t1, d1) meets `level`. */
function crossingTick(t0: number, d0: number, t1: number, d1: number, level: number): number {
  const span = d1 - d0;
  const f = span !== 0 ? (level - d0) / span : 1;
  return t0 + (t1 - t0) * (f <= 0 ? 0 : f >= 1 ? 1 : f);
}
