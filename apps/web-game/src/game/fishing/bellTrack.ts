import { bellStep, createBellState, type BellEvent, type BellParams } from '@ufj/game-data/bell';
import { FishingPhase, type FishingMethod } from '@ufj/game-protocol';
import { methodFromWire } from './method';

/** The fields of a FishingState the bell reads. */
export interface BellSample {
  phase: FishingPhase;
  method: FishingMethod;
  tipDy: number;
}

/**
 * The local player's bite bell (bottom fishing). It is fed the server's states one tick at a
 * time, exactly as they arrive (one snapshot, one sample), never the per-frame interpolated
 * tip: how many strokes ring therefore does not depend on the frame rate
 * (docs/design/phase-6-bottom-fishing.md section 6). The strokes come from bell.mjs, the same
 * function the bell rules are tested with on the server's vectors.
 *
 * Presentation only: the bell is worked out from tip_dy, which the server already decided.
 */
export class BellTrack {
  /** Strokes rung since the track was created, by kind. For diagnostics and the smoke check. */
  readonly counts = { light: 0, heavy: 0, clunk: 0 };
  /** Strokes rung but never handed to the audio: too late (staleS) or over the per-frame cap. */
  dropped = 0;
  private readonly state = createBellState();
  /** Strokes with `t` in server seconds (tick / tick rate), not yet handed to the audio. */
  private readonly pending: BellEvent[] = [];

  constructor(private readonly params: BellParams | null) {}

  /**
   * One server state of the own cast, in tick order. A state that is not a bottom cast on the
   * water (or none at all) ends the run: the next bite starts from a fresh sample. Strokes rung
   * before it (the tick the fish took, the same batch of snapshots) still go to the next drain.
   */
  push(tick: number, tickRateHz: number, state: BellSample | null): void {
    const p = this.params;
    const ringing = p !== null && state !== null && tickRateHz > 0 && methodFromWire(state.method) === 'bottom' && (state.phase === FishingPhase.WAITING || state.phase === FishingPhase.BITING);
    if (!ringing || !p || !state) {
      this.endRun();
      return;
    }
    const before = this.pending.length;
    bellStep(this.state, tick / tickRateHz, state.tipDy, p, this.pending);
    for (let i = before; i < this.pending.length; i++) this.counts[(this.pending[i] as BellEvent).kind]++;
  }

  /** Forgets the current run and its pending strokes (game stopped, session resumed). */
  reset(): void {
    this.endRun();
    this.pending.length = 0;
  }

  /** Ends the current run; strokes already rung stay pending. */
  private endRun(): void {
    const s = this.state;
    s.t = 0;
    s.dy = 0;
    s.travelM = 0;
    s.lastStrokeT = Number.NEGATIVE_INFINITY;
    s.inClunk = false;
    s.started = false;
  }

  /**
   * Moves the pending strokes into `out`, each `t` turned into the delay from now (seconds) at
   * which it sounds. The tip is drawn one tick behind the newest state (snapshotAlpha); a stroke
   * at server time t sounds when the drawing clock reaches it (tick t * rate + 1), so the bell and
   * the tip move together. A stroke due up to `staleS` ago sounds at once; one later than that is
   * dropped (a hidden tab or a long frame: no burst on return). At most `maxPerDrain` strokes go
   * out, the newest. An unknown clock sounds the (capped) strokes at once.
   * @param tickNow the server tick clock's reading for this frame (FishingSession.serverTickNow)
   */
  drain(tickNow: number, tickRateHz: number, limits: BellDrainLimits, out: BellEvent[]): void {
    const pending = this.pending;
    const known = tickRateHz > 0 && Number.isFinite(tickNow);
    const from = out.length;
    // The "keng" and the "cạch" are the cues to strike or to wait (review 2026-12-09: on a slow
    // machine staleS dropped the only "keng" of a bite). A late one is never lost: the newest late
    // stroke of each of these kinds still sounds, at once; late light strokes are dropped.
    let lateHeavy: BellEvent | null = null;
    let lateClunk: BellEvent | null = null;
    for (let i = 0; i < pending.length; i++) {
      const e = pending[i] as BellEvent;
      const delay = known ? (e.t * tickRateHz + 1 - tickNow) / tickRateHz : 0;
      if (delay < -limits.staleS) {
        if (e.kind === 'heavy') {
          if (lateHeavy) this.dropped++;
          lateHeavy = e;
        } else if (e.kind === 'clunk') {
          if (lateClunk) this.dropped++;
          lateClunk = e;
        } else this.dropped++;
        continue;
      }
      e.t = delay > 0 ? Math.min(delay, limits.maxLeadS) : 0;
      out.push(e);
    }
    pending.length = 0;
    const late = [lateClunk, lateHeavy].filter((e): e is BellEvent => e !== null);
    for (const e of late) e.t = 0;
    if (late.length > 0) out.splice(from, 0, ...late);
    const over = out.length - from - Math.max(0, limits.maxPerDrain);
    if (over > 0) {
      // Keep the newest "keng" and the newest "cạch" (the cues), then the newest strokes up to the cap.
      const kept = out.slice(from);
      const cap = Math.max(0, limits.maxPerDrain);
      const must = new Set<BellEvent>();
      for (const kind of ['heavy', 'clunk'] as const) {
        for (let i = kept.length - 1; i >= 0; i--) {
          const e = kept[i] as BellEvent;
          if (e.kind === kind) {
            must.add(e);
            break;
          }
        }
      }
      const keep = new Set<BellEvent>(must);
      for (let i = kept.length - 1; i >= 0 && keep.size < Math.max(cap, must.size); i--) keep.add(kept[i] as BellEvent);
      const ordered = kept.filter((e) => keep.has(e));
      this.dropped += kept.length - ordered.length;
      out.length = from;
      out.push(...ordered);
    }
  }
}

/** fishingConfig.bottom.bell's limits on handing strokes to the audio. */
export interface BellDrainLimits {
  /** A delay longer than this is cut to it (a clock that jumped). */
  maxLeadS: number;
  /** A stroke due longer ago than this is dropped. */
  staleS: number;
  /** At most this many strokes per drain. */
  maxPerDrain: number;
}
