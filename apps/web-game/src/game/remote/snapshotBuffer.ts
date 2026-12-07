import { angleDelta } from '../player/walkCycle';

/** One state of another player as the server sent it. */
export interface RemoteSample {
  tick: number;
  x: number;
  z: number;
  yaw: number;
  moving: boolean;
  running: boolean;
  away: boolean;
}

/** Where to draw another player at one moment. Filled in place. */
export interface RemotePose {
  x: number;
  z: number;
  yaw: number;
  moving: boolean;
  running: boolean;
  away: boolean;
}

export interface RemoteBufferConfig {
  /** Ticks of history kept (at least 2 samples always are). */
  capacityTicks: number;
  maxExtrapolateTicks: number;
  teleportM: number;
}

export function createRemotePose(): RemotePose {
  return { x: 0, z: 0, yaw: 0, moving: false, running: false, away: false };
}

/** A ring of samples of one player, oldest first, preallocated. */
class Track {
  readonly samples: RemoteSample[];
  start = 0;
  count = 0;

  constructor(capacity: number) {
    this.samples = [];
    for (let i = 0; i < capacity; i++) this.samples.push({ tick: 0, x: 0, z: 0, yaw: 0, moving: false, running: false, away: false });
  }

  at(i: number): RemoteSample {
    return this.samples[(this.start + i) % this.samples.length] as RemoteSample;
  }
}

/**
 * Server states of the other players, kept per player_id for about a second, and the
 * pose to draw at a given (fractional) server tick: the caller asks for
 * `serverTick - interpDelayTicks`, so there is normally a state on each side.
 *
 * - Between two states: x and z linear, yaw along the shorter way round (across ±π).
 * - A gap of missing ticks is bridged the same way, between the states that did arrive.
 * - Two states further apart than `teleportM` are not slid between: the older one is
 *   held until the newer one's tick, then the newer one is shown.
 * - Past the newest state, motion carries on for at most `maxExtrapolateTicks`, then holds.
 * - Before the oldest state, the oldest is shown.
 *
 * No prediction, no rule of movement: only what the server said, spread over time.
 * Nothing is allocated per call once a player is known.
 */
export class RemoteSnapshotBuffer {
  private readonly tracks = new Map<number, Track>();
  private readonly capacity: number;

  constructor(private readonly config: RemoteBufferConfig) {
    this.capacity = Math.max(2, Math.ceil(config.capacityTicks) + 1);
  }

  has(playerId: number): boolean {
    return (this.tracks.get(playerId)?.count ?? 0) > 0;
  }

  /** Tick of the newest state of a player, or -Infinity. */
  newestTick(playerId: number): number {
    const track = this.tracks.get(playerId);
    return track && track.count > 0 ? track.at(track.count - 1).tick : Number.NEGATIVE_INFINITY;
  }

  /** Adds a state. One older than or equal to the newest is ignored (frames arrive in order on one connection). */
  push(playerId: number, tick: number, state: Omit<RemoteSample, 'tick'>): void {
    if (!Number.isFinite(tick) || !Number.isFinite(state.x) || !Number.isFinite(state.z) || !Number.isFinite(state.yaw)) return;
    let track = this.tracks.get(playerId);
    if (!track) {
      track = new Track(this.capacity);
      this.tracks.set(playerId, track);
    }
    if (track.count > 0 && tick <= track.at(track.count - 1).tick) return;
    // Drop what is older than the history to keep, but always at least one sample before the new one.
    while (track.count > 1 && tick - track.at(0).tick > this.config.capacityTicks) {
      track.start = (track.start + 1) % track.samples.length;
      track.count--;
    }
    if (track.count === track.samples.length) {
      track.start = (track.start + 1) % track.samples.length;
      track.count--;
    }
    const slot = track.samples[(track.start + track.count) % track.samples.length] as RemoteSample;
    slot.tick = tick;
    slot.x = state.x;
    slot.z = state.z;
    slot.yaw = state.yaw;
    slot.moving = state.moving;
    slot.running = state.running;
    slot.away = state.away;
    track.count++;
  }

  remove(playerId: number): void {
    this.tracks.delete(playerId);
  }

  clear(): void {
    this.tracks.clear();
  }

  /**
   * The pose of a player at server tick `tick` (fractional).
   * @returns false when nothing is known about the player
   */
  sample(playerId: number, tick: number, out: RemotePose): boolean {
    const track = this.tracks.get(playerId);
    if (!track || track.count === 0) return false;
    const first = track.at(0);
    const last = track.at(track.count - 1);
    if (track.count === 1 || tick <= first.tick) {
      copy(tick <= first.tick ? first : last, out);
      return true;
    }
    if (tick >= last.tick) {
      const before = track.at(track.count - 2);
      const ahead = Math.min(tick - last.tick, this.config.maxExtrapolateTicks);
      const span = last.tick - before.tick;
      copy(last, out);
      if (ahead > 0 && span > 0 && !this.jumps(before, last)) {
        const u = ahead / span;
        out.x = last.x + (last.x - before.x) * u;
        out.z = last.z + (last.z - before.z) * u;
        out.yaw = wrap(last.yaw + angleDelta(before.yaw, last.yaw) * u);
      }
      return true;
    }
    // Bracket: the last sample at or before `tick` and the one after it.
    let i = track.count - 2;
    while (i > 0 && track.at(i).tick > tick) i--;
    const a = track.at(i);
    const b = track.at(i + 1);
    if (this.jumps(a, b)) {
      copy(tick >= b.tick ? b : a, out);
      return true;
    }
    const u = (tick - a.tick) / (b.tick - a.tick);
    out.x = a.x + (b.x - a.x) * u;
    out.z = a.z + (b.z - a.z) * u;
    out.yaw = wrap(a.yaw + angleDelta(a.yaw, b.yaw) * u);
    // Flags switch at the newer state's tick, not halfway.
    const flags = u >= 1 ? b : a;
    out.moving = flags.moving;
    out.running = flags.running;
    out.away = b.away;
    return true;
  }

  private jumps(a: RemoteSample, b: RemoteSample): boolean {
    return Math.hypot(b.x - a.x, b.z - a.z) > this.config.teleportM;
  }
}

function copy(from: RemoteSample, out: RemotePose): void {
  out.x = from.x;
  out.z = from.z;
  out.yaw = from.yaw;
  out.moving = from.moving;
  out.running = from.running;
  out.away = from.away;
}

/** Into (-π, π]. */
function wrap(angle: number): number {
  const turn = Math.PI * 2;
  let a = angle % turn;
  if (a <= -Math.PI) a += turn;
  else if (a > Math.PI) a -= turn;
  return a;
}
