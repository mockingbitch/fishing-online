import { FishingPhase, FishingResult_Outcome, type BiteSignal, type CastRejected_Reason, type CatchNews, type FishingResult, type FishingState } from '@ufj/game-protocol';
import type { FishingEvent } from '../../net/gameClient';

/**
 * idle          not fishing
 * cast-pending  a CastRequest was sent and the server has not answered yet
 * fishing       the newest snapshot has a fishing entry for the local player
 */
export type FishingStatus = 'idle' | 'cast-pending' | 'fishing';

/** One-shot moments for sound and animation, derived from what the server sent. */
export type FishingCue =
  /** The float left the rod (first CASTING state). */
  | 'cast'
  /** The float landed on the water. */
  | 'landing'
  /** A fish is hooked: the fight began. */
  | 'hook-set'
  /** The fish started thrashing on the surface. */
  | 'thrash'
  | 'landed'
  | 'line-break'
  | 'hook-lost'
  | 'miss'
  | 'bait-stolen'
  | 'retrieved';

/** Why the last cast did not happen. `timeout` is the client's own: the server never answered. */
export type CastNotice = { kind: 'rejected'; reason: CastRejected_Reason } | { kind: 'timeout' };

const RESULT_CUES: Partial<Record<FishingResult_Outcome, FishingCue>> = {
  [FishingResult_Outcome.LANDED]: 'landed',
  [FishingResult_Outcome.LINE_BREAK]: 'line-break',
  [FishingResult_Outcome.HOOK_LOST]: 'hook-lost',
  [FishingResult_Outcome.MISS_EARLY]: 'miss',
  [FishingResult_Outcome.MISS_LATE]: 'miss',
  [FishingResult_Outcome.BAIT_STOLEN]: 'bait-stolen',
  [FishingResult_Outcome.RETRIEVED]: 'retrieved',
  // ABANDONED is only ever seen after a resume, as the result resent for a seat that ran out; no cue of its own.
};

/**
 * What the client knows about the local player's fishing, derived only from server
 * messages plus the one thing the client knows first: that it has just asked to cast.
 * No rule of the fishing model lives here. It never decides that a fish bit, was
 * hooked, was landed or got away; it records that the server said so.
 *
 * Message orders it has to survive (all covered by viewState.test.ts):
 * - FishingResult before or after the snapshot that drops the fishing entry;
 * - a snapshot that still carries the entry right after the result;
 * - a result or a rejection arriving twice;
 * - a BiteSignal before the snapshot that shows BITING (the documented order), an older or a repeated one;
 * - snapshots without an entry while the cast is still on its way to the server;
 * - an entry appearing with no cast pending (a cast answered after the client gave up).
 */
export class FishingViewState {
  status: FishingStatus = 'idle';
  /** Newest fishing state of the local player while `status` is fishing. */
  current: FishingState | null = null;
  currentTick = 0;
  /** The state before it in this cast, for interpolation; null for the first state of a cast. */
  previous: FishingState | null = null;
  previousTick = 0;
  /** Whether `previous` is in the same phase as `current`. Fight numbers are only interpolated within the fight. */
  previousSamePhase = false;
  /**
   * The newest marker that a fish came to the bait, or null. It carries nothing to
   * draw: the float's movement arrives in every FishingState. Kept until the cast
   * ends or a fish is hooked.
   */
  bite: BiteSignal | null = null;
  /** How the last cast ended, and a counter that changes with every new result. */
  result: FishingResult | null = null;
  resultSerial = 0;
  notice: CastNotice | null = null;
  noticeSerial = 0;
  /** Cues since the last drain, oldest first. */
  readonly cues: FishingCue[] = [];
  /** CatchNews since the last drain, oldest first, as the server sent them (repeats included). */
  readonly news: CatchNews[] = [];

  /** Counts casts, so that one cast produces at most one result. */
  private castSerial = 0;
  private resultCastSerial = 0;
  /**
   * After a resume (resync): the first state is what was already going on, not news, so it
   * plays no cue; and the server may resend the last result before any state, with no cast
   * known to this page (it may have just been loaded), which must still be shown.
   */
  private quietNextState = false;
  private acceptResultWithoutCast = false;
  /** The last result shown, to recognise it when the server resends it after a resume. */
  private lastResultKey = '';
  /** Tick of the newest snapshot seen, with or without an entry. */
  private lastSnapshotTick = Number.NEGATIVE_INFINITY;
  /**
   * Entries from snapshots up to this tick are the tail of a cast that already has its
   * result: the result may arrive just before the snapshot of the tick it was decided in.
   * Later snapshots count again, so a server that keeps saying "fishing" is believed.
   */
  private ignoreEntriesThroughTick = Number.NEGATIVE_INFINITY;

  /** While true the player must not move: the server ignores movement of a fishing player. */
  get movementLocked(): boolean {
    return this.status !== 'idle';
  }

  get phase(): FishingPhase {
    return this.current?.phase ?? FishingPhase.UNSPECIFIED;
  }

  /** Tick of the newest snapshot seen, with or without an entry for this player; -Infinity before any. */
  get newestSnapshotTick(): number {
    return this.lastSnapshotTick;
  }

  /**
   * The local player's float as the server counts it for surface signs (rule G1, the
   * room's floatOut in services/server/internal/session/room.go): out from the tick it
   * lands until the tick the cast ends, through WAITING, BITING and FIGHTING, and still
   * out on the tick it left the water, so the swirl of a fish that bolted is near it.
   * Kept by tick because signs of a tick are shown in the frame after that tick's
   * result already made the player idle. `untilTick` is +Infinity while the float is out.
   */
  private readonly float = { known: false, x: 0, z: 0, fromTick: 0, untilTick: Number.POSITIVE_INFINITY };
  private readonly floatPoint = { x: 0, z: 0 };

  /** Where the own float was for a sign of server tick `tick`, or null when it was not on the water then. The object is reused. */
  ownFloatAt(tick: number): { x: number; z: number } | null {
    const f = this.float;
    if (!f.known || !(tick >= f.fromTick && tick <= f.untilTick)) return null;
    this.floatPoint.x = f.x;
    this.floatPoint.z = f.z;
    return this.floatPoint;
  }

  /** The float left the water; it still counts on `tick` itself. */
  private endFloat(tick: number): void {
    if (this.float.known && this.float.untilTick === Number.POSITIVE_INFINITY) this.float.untilTick = tick;
  }

  /** The client has just sent a CastRequest. */
  castSent(): void {
    this.status = 'cast-pending';
    this.castSerial++;
    this.clearCast();
    this.result = null;
    this.notice = null;
  }

  /** The server answered the cast with neither a state nor a rejection in time. */
  castTimedOut(): void {
    if (this.status !== 'cast-pending') return;
    this.status = 'idle';
    this.notice = { kind: 'timeout' };
    this.noticeSerial++;
  }

  /** The connection is gone, or the game stopped: nothing the server said still holds. */
  reset(): void {
    this.status = 'idle';
    this.clearCast();
    this.result = null;
    this.notice = null;
    this.cues.length = 0;
    this.news.length = 0;
    this.lastSnapshotTick = Number.NEGATIVE_INFINITY;
    this.ignoreEntriesThroughTick = Number.NEGATIVE_INFINITY;
    this.float.known = false;
  }

  /**
   * The connection was resumed (Welcome.resumed): forget what was known and take the
   * server's word from here on, as for a fresh page, but without replaying the moments
   * that led to the current state.
   */
  resync(): void {
    this.reset();
    this.quietNextState = true;
    this.acceptResultWithoutCast = true;
  }

  apply(event: FishingEvent): void {
    switch (event.kind) {
      case 'resumed':
        this.resync();
        return;
      case 'snapshot':
        if (event.serverTick > this.lastSnapshotTick) this.lastSnapshotTick = event.serverTick;
        if (event.self) this.applyState(event.self, event.serverTick);
        // No entry means idle, except while the cast is still travelling to the server.
        else if (this.status === 'fishing') {
          this.endFloat(event.serverTick);
          this.becomeIdle();
        }
        return;
      case 'cast-rejected':
        // Only a pending cast can be rejected; anything else is a repeat or a stray.
        if (this.status !== 'cast-pending') return;
        this.status = 'idle';
        this.notice = { kind: 'rejected', reason: event.reason };
        this.noticeSerial++;
        return;
      case 'bite':
        this.applyBite(event.signal);
        return;
      case 'result':
        this.applyResult(event.result);
        return;
      case 'news':
        // Not part of the cast: a journal that loaded late may send news long after the fish.
        this.news.push(event.news);
        return;
    }
  }

  private applyState(state: FishingState, serverTick: number): void {
    if (serverTick <= this.ignoreEntriesThroughTick) return;
    if (this.current && serverTick <= this.currentTick) return;
    if (this.status !== 'fishing' && this.status !== 'cast-pending') {
      // An entry without a pending cast: the server accepted a cast this client had given up on.
      this.castSerial++;
      this.result = null;
      this.notice = null;
    }
    const cueStart = this.cues.length;
    const before = this.current;
    const samePhase = before !== null && before.phase === state.phase;
    this.previous = before;
    this.previousSamePhase = samePhase;
    this.previousTick = this.currentTick;
    this.current = state;
    this.currentTick = serverTick;
    this.status = 'fishing';

    const f = this.float;
    if (floatIsOut(state.phase)) {
      if (!f.known || f.untilTick !== Number.POSITIVE_INFINITY) {
        f.known = true;
        f.fromTick = serverTick;
        f.untilTick = Number.POSITIVE_INFINITY;
      }
      f.x = state.floatX;
      f.z = state.floatZ;
    } else {
      // Its state before this tick had it on the water, so the server still counts it here.
      this.endFloat(serverTick);
    }

    if (!samePhase) {
      const from = before?.phase ?? FishingPhase.UNSPECIFIED;
      if (state.phase === FishingPhase.CASTING) this.cues.push('cast');
      else if (from === FishingPhase.CASTING && (state.phase === FishingPhase.WAITING || state.phase === FishingPhase.BITING)) this.cues.push('landing');
      else if (state.phase === FishingPhase.FIGHTING) {
        this.cues.push('hook-set');
        // The float went under with the fish; its animation is over.
        this.bite = null;
      }
    }
    if (state.phase === FishingPhase.FIGHTING && state.thrashing && !(samePhase && before?.thrashing)) this.cues.push('thrash');
    if (this.quietNextState) {
      // Picked up in the middle of a cast after a resume: none of these moments just happened.
      this.cues.length = cueStart;
      this.quietNextState = false;
      if (state.phase === FishingPhase.FIGHTING) this.bite = null;
    }
    this.acceptResultWithoutCast = false;
  }

  private applyBite(signal: BiteSignal): void {
    const canBite =
      this.status === 'cast-pending' ||
      (this.status === 'fishing' && this.phase !== FishingPhase.FIGHTING);
    if (!canBite) return;
    // start_tick only grows within a cast: an older or equal one is a repeat or arrived out of order.
    if (this.bite && signal.startTick <= this.bite.startTick) return;
    this.bite = signal;
  }

  private applyResult(result: FishingResult): void {
    // One result per cast: a second one is a repeat, and one with no cast at all is a stray,
    // except right after a resume, when the server resends the last result of a cast this page may never have seen.
    const key = `${result.outcome}:${result.speciesId}:${result.weightG}:${result.breakCause}:${result.fightTicks}`;
    if (this.acceptResultWithoutCast && this.status !== 'fishing' && this.status !== 'cast-pending') {
      this.acceptResultWithoutCast = false;
      // Already shown before the connection dropped: the resend is a repeat.
      if (key === this.lastResultKey) return;
    } else {
      if (this.castSerial === 0 || this.resultCastSerial === this.castSerial) return;
      this.acceptResultWithoutCast = false;
    }
    this.resultCastSerial = this.castSerial;
    this.lastResultKey = key;
    this.quietNextState = false;
    this.result = result;
    this.resultSerial++;
    const cue = RESULT_CUES[result.outcome];
    if (cue) this.cues.push(cue);
    this.ignoreEntriesThroughTick = this.lastSnapshotTick + 1;
    // The result comes before the snapshot of the tick it was decided in.
    this.endFloat(this.lastSnapshotTick + 1);
    this.becomeIdle();
  }

  private becomeIdle(): void {
    this.status = 'idle';
    this.clearCast();
  }

  private clearCast(): void {
    this.current = null;
    this.previous = null;
    this.previousSamePhase = false;
    this.currentTick = 0;
    this.previousTick = 0;
    this.bite = null;
  }
}

/** Phases in which the server counts the float as on the water for surface signs. */
function floatIsOut(phase: FishingPhase): boolean {
  return phase === FishingPhase.WAITING || phase === FishingPhase.BITING || phase === FishingPhase.FIGHTING;
}
