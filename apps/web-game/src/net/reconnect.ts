import { reconnectConfig } from './config';
import type { ConnectionState, NetView, RejectReason } from './gameClient';
import type { SessionTiming } from './sessionTiming';

/**
 * What to do when a connection ends (docs/design/phase-4-multiplayer.md, section 7):
 * - auto            try again by itself, with no_takeover
 * - manual          tell the player and offer Retry
 * - login           the account is logged out: back to the login screen
 * - already-playing the seat is played elsewhere (REASON_ALREADY_PLAYING)
 * - elsewhere       another tab or device took the seat (4004): offer "Play here"
 */
export type LossKind = 'auto' | 'manual' | 'login' | 'already-playing' | 'elsewhere';

/** Close codes that end with no automatic attempt. */
const MANUAL_CODES = new Set([1000, 1007, 1008, 1009, 4000, 4003, 4006]);
/** Close codes after which the connection is tried again by itself. */
const AUTO_CODES = new Set([1001, 1006, 4001, 4002]);

/**
 * Refusals that say this build and the server's differ (docs/design/phase-7-game-data-version.md
 * section 13.2): Reload cures them, or the server finishing its own update.
 */
export type UpdateReason = Extract<RejectReason, 'protocol-version' | 'game-data-mismatch'>;

/** The update reason of a refused join, or null for any other state. */
export function updateReasonOf(state: ConnectionState): UpdateReason | null {
  if (state.kind !== 'rejected') return null;
  return state.reason === 'protocol-version' || state.reason === 'game-data-mismatch' ? state.reason : null;
}

/**
 * The kind of loss. A refused join is manual (no reconnect loop), except REASON_ALREADY_PLAYING;
 * the two update reasons are manual too, and the Reconnector adds only its sparse update retry.
 */
export function classifyLoss(state: ConnectionState): LossKind | null {
  if (state.kind === 'rejected') return state.reason === 'already-playing' ? 'already-playing' : 'manual';
  if (state.kind !== 'disconnected') return null;
  const code = state.code;
  if (code === 4005) return 'login';
  if (code === 4004) return 'elsewhere';
  if (code !== null && MANUAL_CODES.has(code)) return 'manual';
  if (code !== null && AUTO_CODES.has(code)) return 'auto';
  switch (state.reason) {
    case 'timeout':
    case 'connect-failed':
    case 'join-timeout':
      return 'auto';
    case 'closed':
      // A close without a code: the connection simply died.
      return code === null ? 'auto' : 'manual';
    default:
      return 'manual';
  }
}

export type ReconnectStatus =
  /** Joined, or nothing to do. */
  | { kind: 'idle' }
  /** The next automatic attempt is due at `atMs` (on the `now` clock). */
  | { kind: 'waiting'; attempt: number; atMs: number }
  /** An automatic attempt is under way. */
  | { kind: 'trying'; attempt: number }
  /** The tab is hidden: attempts wait until it shows again. */
  | { kind: 'paused' }
  /**
   * No more automatic attempts: the window is over, or the loss is not one to retry by itself. Offer Retry.
   * `update`: the attempts were the sparse retry after the server refused this build; offer Reload
   * whatever the last attempt ran into (the server may have been down at that moment).
   */
  | { kind: 'gave-up'; update?: UpdateReason }
  /** The seat is played elsewhere. Offer "Play here", which takes it over. */
  | { kind: 'elsewhere' }
  /** The account is no longer logged in. */
  | { kind: 'logged-out' }
  /**
   * The server refused this build (`reason`). Offer Reload; meanwhile the join is tried again every
   * updateRetryMs for updateRetryWindowMs after the first refusal, in case the server is the side
   * being updated, then the status becomes gave-up. `atMs`: when the next attempt is due, null while
   * one is under way or while the tab is hidden (the attempt then waits until it shows).
   */
  | { kind: 'update-wait'; reason: UpdateReason; attempt: number; atMs: number | null };

export type AuthCheck = () => Promise<'ok' | 'unauthorized' | 'unavailable'>;

export interface ReconnectClient {
  connect(options?: { noTakeover?: boolean }): void;
  subscribe(listener: () => void): () => void;
  getView(): NetView;
}

export interface ReconnectorOptions {
  client: ReconnectClient;
  timing: SessionTiming;
  backoffMs?: readonly number[];
  alreadyPlayingMarginMs?: number;
  /** Interval of the retry after an update refusal (reconnectConfig.updateRetryMs). */
  updateRetryMs?: number;
  /** How long after the first update refusal the retry goes on (reconnectConfig.updateRetryWindowMs). */
  updateRetryWindowMs?: number;
  /** Milliseconds on a monotonic clock. */
  now: () => number;
  setTimeout: (callback: () => void, ms: number) => unknown;
  clearTimeout: (handle: unknown) => void;
  isVisible: () => boolean;
  /** Registers a listener for the tab becoming visible or hidden; returns the unsubscribe. */
  onVisibilityChange: (listener: () => void) => () => void;
  /**
   * Asked after a failed handshake: a refused WebSocket upgrade looks the same as a
   * server that is down. Null where there are no accounts (the development fake server).
   */
  checkAuth: AuthCheck | null;
  /** Called once when the account turned out to be logged out. */
  onLoggedOut: () => void;
}

/**
 * Keeps a GameClient connected the way section 7 of the design says:
 * - after a loss that allows it, tries again by itself, always with no_takeover, after
 *   0.5, 1, 2, 4, 8, 8 ... s, while the tab is visible and for lostAfterS + reconnectGraceS
 *   from the moment the connection was lost (the seat is held no longer than that);
 * - after REASON_ALREADY_PLAYING tries once more, awayAfterS + 0.5 s later (a link that
 *   only lost the server-to-client direction still looks like playing for that long);
 *   refused again, it offers "Play here";
 * - after a failed handshake asks /auth/me: 401 means logged out, 503 means keep trying;
 * - after REASON_PROTOCOL_VERSION or REASON_GAME_DATA_MISMATCH tries again only every 20 s, for
 *   5 minutes (phase-7-game-data-version.md section 13.2); a lost connection in between (a server
 *   restarting during its deploy) keeps that pace instead of the backoff.
 * It decides nothing about the game; it only calls connect().
 */
export class Reconnector {
  private readonly options: ReconnectorOptions;
  private readonly backoff: readonly number[];
  private readonly listeners = new Set<() => void>();
  private current: ReconnectStatus = { kind: 'idle' };
  private lastState: ConnectionState | null = null;
  private lostAtMs: number | null = null;
  private attempt = 0;
  private alreadyPlayingRetried = false;
  /** When the first update refusal of this loss arrived; null outside the update retry. */
  private updateSinceMs: number | null = null;
  private updateReason: UpdateReason = 'game-data-mismatch';
  private updateAttempt = 0;
  /** An update attempt fell due while the tab was hidden. */
  private updateDue = false;
  private timer: unknown = null;
  private authToken = 0;
  private disposed = false;
  private readonly unsubscribe: () => void;
  private readonly unwatchVisibility: () => void;

  constructor(options: ReconnectorOptions) {
    this.options = options;
    this.backoff = options.backoffMs ?? reconnectConfig.backoffMs;
    this.unsubscribe = options.client.subscribe(() => this.onState());
    this.unwatchVisibility = options.onVisibilityChange(() => this.onVisibility());
  }

  /** Milliseconds during which automatic attempts are made after a loss. */
  get windowMs(): number {
    return (this.options.timing.lostAfterS + this.options.timing.reconnectGraceS) * 1000;
  }

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };

  readonly get = (): ReconnectStatus => this.current;

  /** The first connection of a page: a fresh start may take the seat over. */
  start(): void {
    this.resetLoss();
    this.options.client.connect({ noTakeover: false });
  }

  /** The player pressed Retry. It does not take a seat that is being played. */
  retry(): void {
    if (this.disposed) return;
    this.cancelTimer();
    this.resetLoss();
    this.lostAtMs = this.options.now();
    this.setStatus({ kind: 'trying', attempt: 0 });
    this.options.client.connect({ noTakeover: true });
  }

  /** The player pressed "Play here": take the seat over from the other tab or device. */
  playHere(): void {
    if (this.disposed) return;
    this.cancelTimer();
    this.resetLoss();
    this.setStatus({ kind: 'idle' });
    this.options.client.connect({ noTakeover: false });
  }

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    this.cancelTimer();
    this.authToken++;
    this.unsubscribe();
    this.unwatchVisibility();
    this.listeners.clear();
  }

  private onState(): void {
    if (this.disposed) return;
    const state = this.options.client.getView().state;
    if (state === this.lastState) return;
    this.lastState = state;
    if (state.kind === 'joined') {
      this.cancelTimer();
      this.resetLoss();
      this.setStatus({ kind: 'idle' });
      return;
    }
    if (state.kind === 'connecting' || state.kind === 'idle') return;
    this.handleLoss(state);
  }

  private handleLoss(state: ConnectionState): void {
    const update = updateReasonOf(state);
    if (update !== null) {
      if (this.updateSinceMs === null) this.updateSinceMs = this.options.now();
      this.updateReason = update;
      this.scheduleUpdate();
      return;
    }
    const kind = classifyLoss(state);
    if (kind === 'auto' && this.updateSinceMs !== null) {
      // The server went away while this page waited for it to be updated: keep the sparse pace.
      this.askAuth(state);
      this.scheduleUpdate();
      return;
    }
    switch (kind) {
      case null:
        return;
      case 'login':
        this.loggedOut();
        return;
      case 'elsewhere':
        this.cancelTimer();
        this.setStatus({ kind: 'elsewhere' });
        return;
      case 'manual':
        this.cancelTimer();
        this.setStatus({ kind: 'gave-up' });
        return;
      case 'already-playing':
        if (this.alreadyPlayingRetried) {
          this.cancelTimer();
          this.setStatus({ kind: 'elsewhere' });
          return;
        }
        this.alreadyPlayingRetried = true;
        if (this.lostAtMs === null) this.lostAtMs = this.options.now();
        this.schedule(this.options.timing.awayAfterS * 1000 + (this.options.alreadyPlayingMarginMs ?? reconnectConfig.alreadyPlayingMarginMs));
        return;
      case 'auto': {
        if (this.lostAtMs === null) this.lostAtMs = this.options.now();
        this.askAuth(state);
        this.scheduleBackoff();
        return;
      }
    }
  }

  /** After a failed handshake, asks whether the account is still logged in; attempts go on meanwhile. */
  private askAuth(state: ConnectionState): void {
    const checkAuth = this.options.checkAuth;
    if (state.kind !== 'disconnected' || state.reason !== 'connect-failed' || !checkAuth) return;
    const token = ++this.authToken;
    void checkAuth().then(
      (answer) => {
        if (token === this.authToken && !this.disposed && answer === 'unauthorized') this.loggedOut();
      },
      () => {},
    );
  }

  /** The next attempt of the update retry, or gave-up when it would fall outside the window. */
  private scheduleUpdate(): void {
    this.cancelTimer();
    this.updateDue = false;
    const since = this.updateSinceMs ?? this.options.now();
    const interval = this.options.updateRetryMs ?? reconnectConfig.updateRetryMs;
    const windowMs = this.options.updateRetryWindowMs ?? reconnectConfig.updateRetryWindowMs;
    const atMs = this.options.now() + interval;
    if (atMs - since > windowMs) {
      this.setStatus({ kind: 'gave-up', update: this.updateReason });
      return;
    }
    this.updateAttempt++;
    const attempt = this.updateAttempt;
    this.setStatus({ kind: 'update-wait', reason: this.updateReason, attempt, atMs });
    this.timer = this.options.setTimeout(() => {
      this.timer = null;
      if (!this.disposed) this.updateAttemptNow(attempt);
    }, interval);
  }

  private updateAttemptNow(attempt: number): void {
    const windowMs = this.options.updateRetryWindowMs ?? reconnectConfig.updateRetryWindowMs;
    if (this.updateSinceMs !== null && this.options.now() - this.updateSinceMs > windowMs) {
      this.setStatus({ kind: 'gave-up', update: this.updateReason });
      return;
    }
    this.setStatus({ kind: 'update-wait', reason: this.updateReason, attempt, atMs: null });
    if (!this.options.isVisible()) {
      this.updateDue = true;
      return;
    }
    this.options.client.connect({ noTakeover: true });
  }

  private scheduleBackoff(): void {
    const delay = this.backoff[Math.min(this.attempt, this.backoff.length - 1)] ?? 1000;
    this.schedule(delay);
  }

  private schedule(delayMs: number): void {
    this.cancelTimer();
    if (this.windowOver()) {
      this.setStatus({ kind: 'gave-up' });
      return;
    }
    if (!this.options.isVisible()) {
      this.setStatus({ kind: 'paused' });
      return;
    }
    this.attempt++;
    const attempt = this.attempt;
    this.setStatus({ kind: 'waiting', attempt, atMs: this.options.now() + delayMs });
    this.timer = this.options.setTimeout(() => {
      this.timer = null;
      if (this.disposed) return;
      if (this.windowOver()) {
        this.setStatus({ kind: 'gave-up' });
        return;
      }
      if (!this.options.isVisible()) {
        this.setStatus({ kind: 'paused' });
        return;
      }
      this.setStatus({ kind: 'trying', attempt });
      this.options.client.connect({ noTakeover: true });
    }, delayMs);
  }

  private onVisibility(): void {
    if (this.disposed) return;
    const visible = this.options.isVisible();
    if (visible && this.updateDue && this.current.kind === 'update-wait') {
      this.updateDue = false;
      this.updateAttemptNow(this.current.attempt);
      return;
    }
    if (!visible && this.current.kind === 'waiting') {
      this.cancelTimer();
      this.setStatus({ kind: 'paused' });
    } else if (visible && this.current.kind === 'paused') {
      if (this.windowOver()) this.setStatus({ kind: 'gave-up' });
      else this.schedule(0);
    }
  }

  private windowOver(): boolean {
    return this.lostAtMs !== null && this.options.now() - this.lostAtMs >= this.windowMs;
  }

  private loggedOut(): void {
    this.cancelTimer();
    if (this.current.kind === 'logged-out') return;
    this.setStatus({ kind: 'logged-out' });
    this.options.onLoggedOut();
  }

  private resetLoss(): void {
    this.lostAtMs = null;
    this.attempt = 0;
    this.alreadyPlayingRetried = false;
    this.updateSinceMs = null;
    this.updateAttempt = 0;
    this.updateDue = false;
    this.authToken++;
  }

  private cancelTimer(): void {
    if (this.timer !== null) {
      this.options.clearTimeout(this.timer);
      this.timer = null;
    }
  }

  private setStatus(status: ReconnectStatus): void {
    this.current = status;
    for (const listener of [...this.listeners]) listener();
  }
}
