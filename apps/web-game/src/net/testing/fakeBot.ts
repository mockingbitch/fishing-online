import { create, fromBinary, toBinary, type MessageInitShape } from '@bufbuild/protobuf';
import { ClientMessageSchema, FishingPhase, ProtocolVersion, ServerMessageSchema } from '@ufj/game-protocol';
import { GAME_DATA_SHA256 } from '../gameDataVersion';
import type { FakeServer } from './fakeServer';

type ClientPayload = NonNullable<MessageInitShape<typeof ClientMessageSchema>['payload']>;

export interface FakeBotOptions {
  server: FakeServer;
  zoneId: string;
  /** Where to cast towards: the middle of the water (worldBounds of the zone). */
  aim: { x: number; z: number };
  userId: string;
  displayName: string;
  tickRateHz: number;
  /** Ticks to walk before the first cast, so other players are seen walking. */
  walkTicks?: number;
  /** Direction of the first walk, radians. */
  walkYaw?: number;
}

/**
 * Another player for the development page (`?fake&bots=N`): joins the in-page fake
 * server with its own account and does what a player does, through the same messages
 * a real client sends: walks a little, casts towards the lake, strikes during the bite,
 * reels through the fight, waits, casts again. It reads only what the server sends it.
 * Development only, so the client's drawing of other players can be seen without a
 * second browser.
 */
export class FakeBot {
  private readonly options: FakeBotOptions;
  private readonly send: (payload: ClientPayload) => void;
  private readonly close: () => void;
  private seq = 0;
  private ticks = 0;
  private playerId = 0;
  private x = 0;
  private z = 0;
  private phase: FishingPhase | null = null;
  private phaseSinceTick = 0;
  private idleSinceTick = 0;
  private struck = false;
  private reeling = false;
  private castPending = false;

  constructor(options: FakeBotOptions) {
    this.options = options;
    const connection = options.server.accept((frame) => this.receive(frame), () => {}, { userId: options.userId, displayName: options.displayName });
    this.send = (payload) => connection.receive(toBinary(ClientMessageSchema, create(ClientMessageSchema, { payload })));
    this.close = () => connection.close();
    this.send({ case: 'joinSession', value: { protocolVersion: ProtocolVersion.V3, zoneId: options.zoneId, gameDataSha256: GAME_DATA_SHA256 } });
  }

  /** Call once per server tick, after it. */
  tick(): void {
    if (this.playerId === 0) return;
    this.ticks++;
    const { walkTicks = 60, walkYaw = 0, aim, tickRateHz } = this.options;
    const walking = this.ticks < walkTicks;
    const toLake = Math.atan2(aim.x - this.x, aim.z - this.z);
    // One input every tick, as a client in the foreground does: that is what keeps a fight running.
    this.send({
      case: 'playerMove',
      value: { seq: ++this.seq, dirX: walking ? Math.sin(walkYaw) : 0, dirZ: walking ? Math.cos(walkYaw) : 0, run: false, yaw: walking ? walkYaw : toLake },
    });
    if (walking) return;
    const since = this.ticks - this.phaseSinceTick;
    switch (this.phase) {
      case null:
        if (!this.castPending && this.ticks - this.idleSinceTick > 3 * tickRateHz && this.ticks - walkTicks > tickRateHz / 2) {
          this.castPending = true;
          this.send({ case: 'castRequest', value: { yaw: toLake, power: 0.55 } });
        }
        return;
      case FishingPhase.BITING:
        // Inside the scripted strike window (1.8 to 4.2 s after the bite starts).
        if (!this.struck && since > 2.6 * tickRateHz) {
          this.struck = true;
          this.send({ case: 'strikeRequest', value: {} });
        }
        return;
      case FishingPhase.FIGHTING:
        if (!this.reeling) {
          this.reeling = true;
          this.send({ case: 'reelInput', value: { reeling: true, dragSteps: 0 } });
        }
        return;
      default:
        return;
    }
  }

  dispose(): void {
    this.close();
  }

  private receive(frame: Uint8Array): void {
    const payload = fromBinary(ServerMessageSchema, frame).payload;
    switch (payload.case) {
      case 'welcome':
        this.playerId = payload.value.playerId;
        this.x = payload.value.self?.x ?? 0;
        this.z = payload.value.self?.z ?? 0;
        return;
      case 'castRejected':
        this.castPending = false;
        this.idleSinceTick = this.ticks;
        return;
      case 'snapshot': {
        const own = payload.value.players.find((p) => p.playerId === this.playerId);
        if (own) {
          this.x = own.x;
          this.z = own.z;
        }
        const fishing = payload.value.fishing.find((f) => f.playerId === this.playerId);
        const phase = fishing ? fishing.phase : null;
        if (phase !== this.phase) {
          if (phase === null) {
            this.idleSinceTick = this.ticks;
            this.struck = false;
            this.reeling = false;
          }
          this.castPending = false;
          this.phase = phase;
          this.phaseSinceTick = this.ticks;
        }
        return;
      }
      default:
        return;
    }
  }
}
