import type { Scene } from '@babylonjs/core/scene';
import type { GameClient, RemoteEvent } from '../../net/gameClient';
import type { GameSystem } from '../engine/GameLoop';
import type { RigLight } from '../fishing/anglerRig';
import { fishingConfig } from '../fishing/fishingConfig';
import { ServerTickClock } from '../fishing/serverClock';
import { RemoteActivity } from './remoteActivity';
import { remoteConfig } from './remoteConfig';
import { createRigFrame, type RigFrame } from './remoteFishing';
import { RemotePlayerView } from './remotePlayerView';
import { createRemotePose, type RemotePose } from './snapshotBuffer';

export interface RemotePlayersOptions {
  scene: Scene;
  client: GameClient;
  gear: { rodPowerN: number; slackTensionN: number; castFlightSeconds: number };
  groundHeight: (x: number, z: number) => number;
  waterLevel: number;
  /** Milliseconds on the clock the GameClient stamps snapshots with. */
  now?: () => number;
}

interface Entry {
  view: RemotePlayerView;
  pose: RemotePose;
  rig: RigFrame;
}

/**
 * Draws everyone else in the session: one RemotePlayerView per player, created on
 * Welcome or PlayerJoined and disposed on PlayerLeft or when the connection goes.
 * Each frame every view is placed at server tick `now − interpDelayTicks` from the
 * snapshot buffer. The lake-wide board of landed fish is `activity`, for React.
 */
export class RemotePlayers implements GameSystem {
  readonly activity: RemoteActivity;

  private readonly options: RemotePlayersOptions;
  private readonly now: () => number;
  private readonly views = new Map<number, Entry>();
  private clock: ServerTickClock | null = null;
  private tickRateHz = 0;
  private rosterDirty = true;
  private readonly idleRig = createRigFrame();
  private light: RigLight = { night: 0, skyLight: [1, 1, 1], illuminance: 1, keyLight: [0, 0, 0], skyRadiance: 0, weather: { cover: 0 } };

  constructor(options: RemotePlayersOptions) {
    this.options = options;
    this.now = options.now ?? (() => performance.now());
    this.activity = new RemoteActivity((id) => options.client.players.get(id)?.displayName ?? '');
    this.activity.onSnapshot = (tick, atMs) => this.clock?.sample(tick, atMs);
    options.client.onRemote = this.receive;
  }

  /** The light every other player's line, float and fish are drawn with (AnglerRig.setLight), from the sky. Call once per frame. */
  setLight(light: RigLight): void {
    this.light = light;
  }

  /** Players drawn now, for diagnostics. */
  get count(): number {
    return this.views.size;
  }

  /** Where each other player is drawn and what their rig shows, as plain data. Allocates; diagnostics only. */
  debug() {
    return [...this.views].map(([playerId, entry]) => ({
      playerId,
      name: this.options.client.players.get(playerId)?.displayName ?? '',
      x: entry.view.position.x,
      z: entry.view.position.z,
      away: entry.pose.away,
      fishing: entry.rig.status,
      phase: entry.rig.phase,
      rig: entry.view.rig.debug(),
      landed: this.activity.landed.get(playerId)?.text ?? null,
    }));
  }

  frameUpdate(frameSeconds: number): void {
    const client = this.options.client;
    const state = client.getView().state;
    if (state.kind !== 'joined') {
      if (this.views.size > 0) this.removeAll();
      this.clock = null;
      this.activity.update(frameSeconds);
      return;
    }
    if (!this.clock || state.tickRateHz !== this.tickRateHz) {
      this.tickRateHz = state.tickRateHz;
      this.clock = new ServerTickClock(state.tickRateHz, fishingConfig.clock);
      this.activity.setTickRate(state.tickRateHz);
    }
    if (this.rosterDirty) this.syncRoster(state.playerId);
    const tick = this.clock.synced ? this.clock.tickAt(this.now()) - remoteConfig.interpDelayTicks : Number.NEGATIVE_INFINITY;
    const flightTicks = this.options.gear.castFlightSeconds * state.tickRateHz;
    for (const [playerId, entry] of this.views) {
      const known = Number.isFinite(tick) && this.activity.positions.sample(playerId, tick, entry.pose);
      const track = this.activity.fishing.get(playerId);
      let rig = this.idleRig;
      if (track && Number.isFinite(tick)) {
        track.fill(tick, flightTicks, entry.rig);
        rig = entry.rig;
      }
      entry.view.rig.setLight(this.light);
      entry.view.update(known ? entry.pose : null, rig, this.activity.landed.get(playerId), frameSeconds);
    }
    this.activity.update(frameSeconds);
  }

  dispose(): void {
    if (this.options.client.onRemote === this.receive) this.options.client.onRemote = null;
    this.removeAll();
    this.activity.dispose();
  }

  private readonly receive = (event: RemoteEvent): void => {
    if (event.kind === 'roster') this.rosterDirty = true;
    this.activity.receive(event);
  };

  private syncRoster(selfId: number): void {
    this.rosterDirty = false;
    const players = this.options.client.players;
    for (const [playerId, entry] of this.views) {
      if (players.has(playerId) && playerId !== selfId) continue;
      entry.view.dispose();
      this.views.delete(playerId);
      this.activity.forget(playerId);
    }
    for (const [playerId, player] of players) {
      if (playerId === selfId) continue;
      let entry = this.views.get(playerId);
      if (!entry) {
        entry = {
          view: new RemotePlayerView({
            scene: this.options.scene,
            playerId,
            gear: this.options.gear,
            groundHeight: this.options.groundHeight,
            waterLevel: this.options.waterLevel,
          }),
          pose: createRemotePose(),
          rig: createRigFrame(),
        };
        this.views.set(playerId, entry);
      }
      entry.view.setName(player.displayName);
    }
  }

  private removeAll(): void {
    for (const entry of this.views.values()) entry.view.dispose();
    this.views.clear();
    this.activity.clear();
    this.rosterDirty = true;
  }
}
