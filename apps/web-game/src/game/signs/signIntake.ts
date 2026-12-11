import { inWater } from '@ufj/game-data/geometry';
import type { ZoneWorld } from '@ufj/game-data/movement';
import { SurfaceSign_Kind } from '@ufj/game-protocol';

export type SignKind = 'dimples' | 'bubbles' | 'swirl';

/** A sign that passed the checks, ready to be drawn. Objects of the queue are reused. */
export interface AcceptedSign {
  kind: SignKind;
  x: number;
  z: number;
  /** 0..1. */
  intensity: number;
  /** Server tick the sign happened on. */
  tick: number;
}

/** The fields of a SurfaceSign message that matter here; the generated type has them. */
export interface IncomingSign {
  x: number;
  z: number;
  kind: number;
  intensity: number;
  /** Server tick the sign happened on. */
  tick: bigint;
}

const KINDS: Partial<Record<number, SignKind>> = {
  [SurfaceSign_Kind.DIMPLES]: 'dimples',
  [SurfaceSign_Kind.BUBBLES]: 'bubbles',
  [SurfaceSign_Kind.SWIRL]: 'swirl',
};

export interface SignIntakeConfig {
  /** Signs that may wait for the next frame; when more arrive the oldest waiting one makes room. */
  maxQueued: number;
  /** Signs started in one rendered frame. */
  maxPerFrame: number;
  /**
   * A sign older than this, measured against the newest server tick the client knows, is
   * not drawn: the fish that made it has moved on, so rings there would point at empty
   * water. See signIntakeConfig for the value and why.
   */
  maxAgeS: number;
}

export const signIntakeConfig: SignIntakeConfig = {
  // Assumption, not playtested. Generous for one frame of queueing plus network jitter,
  // short against how fast a sign goes stale: a carp at cruise covers a few metres in
  // 2 s, which is the distance at which a sign stops pointing at the fish.
  maxAgeS: 2,
  // A burst larger than this cannot be read anyway; 6 a frame clears it in about 5 frames.
  maxQueued: 32,
  maxPerFrame: 6,
};

/**
 * Takes SurfaceSign messages as they arrive and hands the usable ones to the renderer,
 * a few per frame. Signs are passing decoration: nothing is remembered about them,
 * nothing is derived from them and nothing goes back to the server.
 *
 * A sign that cannot be drawn is counted and ignored, never an error: one with a
 * position that is not a number or not on the water, an unknown kind (a newer
 * server), one that arrives while the game is stopped or the tab is hidden, or one
 * that is older than `maxAgeS` against the newest server tick known. A burst larger
 * than the queue loses its oldest signs; the game does not stall to draw hundreds of rings.
 */
export class SignIntake {
  readonly counts = { received: 0, shown: 0, notANumber: 0, notOnWater: 0, unknownKind: 0, dropped: 0, stale: 0, whileStopped: 0, whileHidden: 0 };

  private readonly queue: AcceptedSign[] = [];
  private head = 0;
  private size = 0;
  private stopped = false;
  private hidden = false;
  private newestTick = Number.NEGATIVE_INFINITY;
  private maxAgeTicks = Number.POSITIVE_INFINITY;

  constructor(
    private readonly world: ZoneWorld,
    private readonly config: SignIntakeConfig,
  ) {
    for (let i = 0; i < config.maxQueued; i++) this.queue.push({ kind: 'dimples', x: 0, z: 0, intensity: 0, tick: 0 });
  }

  get queued(): number {
    return this.size;
  }

  /** After this nothing is accepted and nothing is handed out: the game has stopped. */
  stop(): void {
    this.stopped = true;
    this.size = 0;
  }

  /**
   * Forgets what is waiting and the newest server tick: the connection is gone, or a new
   * one began. A restarted server counts its ticks from 1 again, so the old newest tick
   * must not make every new sign look hours old.
   */
  clear(): void {
    this.size = 0;
    this.newestTick = Number.NEGATIVE_INFINITY;
  }

  /**
   * While the page is hidden nothing is drawn, so nothing is kept: what is waiting is
   * forgotten and what arrives is ignored until the page is visible again.
   */
  setHidden(hidden: boolean): void {
    this.hidden = hidden;
    if (hidden) this.size = 0;
  }

  /**
   * The newest server tick the client has heard of (from snapshots), and how long a tick
   * lasts. Until a tick length above zero is known no sign is judged too old.
   */
  noteServerTick(tick: number, tickSeconds: number): void {
    if (Number.isFinite(tick) && tick > this.newestTick) this.newestTick = tick;
    this.maxAgeTicks = Number.isFinite(tickSeconds) && tickSeconds > 0 ? this.config.maxAgeS / tickSeconds : Number.POSITIVE_INFINITY;
  }

  private isStale(tick: number): boolean {
    return this.newestTick - tick > this.maxAgeTicks;
  }

  push(sign: IncomingSign): void {
    const counts = this.counts;
    counts.received++;
    if (this.stopped) {
      counts.whileStopped++;
      return;
    }
    if (this.hidden) {
      counts.whileHidden++;
      return;
    }
    if (!Number.isFinite(sign.x) || !Number.isFinite(sign.z) || !Number.isFinite(sign.intensity)) {
      counts.notANumber++;
      return;
    }
    const kind = KINDS[sign.kind];
    if (!kind) {
      counts.unknownKind++;
      return;
    }
    // game-data's water test (a lake's ellipse, or a channel less its solids); also catches
    // absurdly large coordinates: they are not on the water.
    if (!inWater(this.world, sign.x, sign.z)) {
      counts.notOnWater++;
      return;
    }
    const tick = Number(sign.tick);
    if (!Number.isFinite(tick)) {
      counts.notANumber++;
      return;
    }
    // A sign is itself news of the server's tick.
    if (tick > this.newestTick) this.newestTick = tick;
    if (this.isStale(tick)) {
      counts.stale++;
      return;
    }
    if (this.size >= this.queue.length) {
      // The oldest waiting sign is the one closest to being stale: it makes room.
      this.head = (this.head + 1) % this.queue.length;
      this.size--;
      counts.dropped++;
    }
    const slot = this.queue[(this.head + this.size) % this.queue.length] as AcceptedSign;
    slot.tick = tick;
    slot.kind = kind;
    slot.x = sign.x;
    slot.z = sign.z;
    slot.intensity = Math.min(1, Math.max(0, sign.intensity));
    this.size++;
  }

  /**
   * Hands out the signs to start this frame, oldest first, at most `maxPerFrame`. Signs
   * that went stale while waiting are skipped and do not use up the budget.
   * The object passed to `show` is reused; do not keep it.
   */
  drain(show: (sign: AcceptedSign) => void): void {
    if (this.stopped || this.hidden) return;
    let budget = this.config.maxPerFrame;
    while (this.size > 0 && budget > 0) {
      const sign = this.queue[this.head] as AcceptedSign;
      this.head = (this.head + 1) % this.queue.length;
      this.size--;
      if (this.isStale(sign.tick)) {
        this.counts.stale++;
        continue;
      }
      budget--;
      this.counts.shown++;
      show(sign);
    }
  }
}
