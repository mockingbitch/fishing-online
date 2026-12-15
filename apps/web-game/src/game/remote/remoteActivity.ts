import { FishingResult_Outcome, type FishingResult, type FishingState } from '@ufj/game-protocol';
import type { RemoteEvent } from '../../net/gameClient';
import { speciesName } from '../fishing/gear';
import { weightClass } from '../journal/progression';
import { remoteConfig } from './remoteConfig';
import { RemoteFishingTrack } from './remoteFishing';
import { RemoteSnapshotBuffer } from './snapshotBuffer';

/** One line of the lake-wide board. */
export interface LakeNotice {
  id: number;
  text: string;
  /** Name of the fish's weight class when that class is highlighted (a trophy), else null. Shown as a badge; never a sound. */
  badge: string | null;
}

/** A fish someone just landed, shown in their hand and over their head for a while. */
export interface LandedShow {
  text: string;
  weightG: number;
  ageSeconds: number;
}

/**
 * A player's name wrapped in Unicode bidi isolates (FSI … PDI), so a right-to-left name
 * cannot reorder the text around it, e.g. to make a fake "– Species 9.9 kg" read as part
 * of someone else's catch (security review N3).
 */
export function isolateName(name: string): string {
  return `\u2068${name}\u2069`;
}

/**
 * "Name – Common Carp 2.3 kg" for a landed fish, or null for every other outcome: a
 * broken line, a lost fish or a missed bite is nobody else's news (decision b).
 */
export function landedText(result: FishingResult, displayName: string): string | null {
  if (result.outcome !== FishingResult_Outcome.LANDED) return null;
  const species = speciesName(result.speciesId) ?? 'a fish';
  const kg = (result.weightG / 1000).toFixed(1);
  return `${displayName ? isolateName(displayName) : 'Someone'} – ${species} ${kg} kg`;
}

/** The badge for a landed fish: the name of its weight class when game-data highlights it, else null. */
export function landedBadge(result: FishingResult): string | null {
  if (result.outcome !== FishingResult_Outcome.LANDED) return null;
  const cls = weightClass(result.weightClass);
  return cls?.highlight ? cls.nameEn : null;
}

/** A value React can follow with useSyncExternalStore; changes only on events, never per frame. */
export interface NoticeBoard {
  subscribe(listener: () => void): () => void;
  get(): readonly LakeNotice[];
}

/**
 * What the other players do, kept from server messages only, without rendering:
 * their positions (RemoteSnapshotBuffer), their fishing (RemoteFishingTrack per
 * player), the fish they land, and the lake-wide board of landed fish.
 * The Babylon side (RemotePlayers) reads this every frame; React reads the board.
 */
export class RemoteActivity implements NoticeBoard {
  /** Recreated when the session's tick rate changes. */
  positions: RemoteSnapshotBuffer;
  private tickRateHz = 0;
  readonly fishing = new Map<number, RemoteFishingTrack>();
  readonly landed = new Map<number, LandedShow>();
  /** Snapshot ticks with their local arrival time, for the caller's tick clock. */
  onSnapshot: ((serverTick: number, atMs: number) => void) | null = null;

  private notices: readonly LakeNotice[] = [];
  private noticeAges = new Map<number, number>();
  private nextNoticeId = 1;
  private readonly listeners = new Set<() => void>();
  private readonly seen = new Set<number>();

  constructor(
    /** Display name of a player in the session, '' when unknown. */
    private readonly nameOf: (playerId: number) => string,
    tickRateHz = 30,
  ) {
    this.positions = this.makeBuffer(tickRateHz);
  }

  /** History kept follows the tick rate of the session (bufferSeconds of it). */
  setTickRate(tickRateHz: number): void {
    if (tickRateHz === this.tickRateHz) return;
    this.positions = this.makeBuffer(tickRateHz);
  }

  private makeBuffer(tickRateHz: number): RemoteSnapshotBuffer {
    this.tickRateHz = tickRateHz;
    return new RemoteSnapshotBuffer({
      capacityTicks: Math.max(2, Math.round(remoteConfig.bufferSeconds * tickRateHz)),
      maxExtrapolateTicks: remoteConfig.maxExtrapolateTicks,
      teleportM: remoteConfig.teleportM,
    });
  }

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };

  readonly get = (): readonly LakeNotice[] => this.notices;

  receive(event: RemoteEvent): void {
    switch (event.kind) {
      case 'snapshot': {
        this.onSnapshot?.(event.serverTick, event.atMs);
        this.seen.clear();
        for (const state of event.players) {
          if (state.playerId === event.selfId) continue;
          this.positions.push(state.playerId, event.serverTick, state);
        }
        for (const fishing of event.fishing) {
          if (fishing.playerId === event.selfId) continue;
          this.track(fishing.playerId).push(event.serverTick, fishing as FishingState);
          this.seen.add(fishing.playerId);
        }
        // Everyone else without an entry is idle in this tick.
        for (const [playerId, track] of this.fishing) if (!this.seen.has(playerId)) track.push(event.serverTick, null);
        return;
      }
      case 'result': {
        const id = event.result.playerId;
        this.fishing.get(id)?.end();
        const text = landedText(event.result, this.nameOf(id));
        if (text === null) return;
        this.landed.set(id, { text, weightG: event.result.weightG, ageSeconds: 0 });
        this.addNotice(text, landedBadge(event.result));
        return;
      }
      case 'bite':
        // The float's movement is in every FishingState; the signal adds nothing to draw.
        return;
      case 'roster':
        return;
    }
  }

  /** Ages what is shown for a while. Publishes only when a notice goes away. */
  update(frameSeconds: number): void {
    for (const [id, show] of this.landed) {
      show.ageSeconds += frameSeconds;
      if (show.ageSeconds >= remoteConfig.landedShowSeconds) this.landed.delete(id);
    }
    if (this.notices.length === 0) return;
    let expired = false;
    for (const [id, age] of this.noticeAges) {
      const next = age + frameSeconds;
      this.noticeAges.set(id, next);
      if (next >= remoteConfig.lakeNoticeSeconds) expired = true;
    }
    if (!expired) return;
    this.notices = this.notices.filter((notice) => (this.noticeAges.get(notice.id) ?? 0) < remoteConfig.lakeNoticeSeconds);
    for (const id of [...this.noticeAges.keys()]) if (!this.notices.some((notice) => notice.id === id)) this.noticeAges.delete(id);
    this.publish();
  }

  /** A player left the session. */
  forget(playerId: number): void {
    this.positions.remove(playerId);
    this.fishing.delete(playerId);
    this.landed.delete(playerId);
  }

  /** The connection is gone: nothing about the others still holds. The board keeps its lines until they expire. */
  clear(): void {
    this.positions.clear();
    this.fishing.clear();
    this.landed.clear();
  }

  dispose(): void {
    this.clear();
    this.listeners.clear();
    this.onSnapshot = null;
  }

  private track(playerId: number): RemoteFishingTrack {
    let track = this.fishing.get(playerId);
    if (!track) {
      track = new RemoteFishingTrack(this.tickRateHz || undefined);
      this.fishing.set(playerId, track);
    }
    return track;
  }

  private addNotice(text: string, badge: string | null): void {
    const notice = { id: this.nextNoticeId++, text, badge };
    const kept = this.notices.slice(-(remoteConfig.lakeNoticeMax - 1));
    this.notices = [...kept, notice];
    for (const id of [...this.noticeAges.keys()]) if (!this.notices.some((n) => n.id === id)) this.noticeAges.delete(id);
    this.noticeAges.set(notice.id, 0);
    this.publish();
  }

  private publish(): void {
    for (const listener of [...this.listeners]) listener();
  }
}
