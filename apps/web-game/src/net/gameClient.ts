import { create, fromBinary, toBinary, type MessageInitShape } from '@bufbuild/protobuf';
import type { MoveInput, MoveState } from '@ufj/game-data/movement';
import {
  ClientMessageSchema,
  FishingMethod,
  JoinRejected_Reason,
  ProtocolVersion,
  ServerMessageSchema,
  type BiteSignal,
  type CastRejected_Reason,
  type CatchNews,
  type ClientMessage,
  type FishingResult,
  type FishingState,
  type PlayerState,
  type ServerMessage,
  type SurfaceSign,
  type Welcome,
} from '@ufj/game-protocol';
import { isValidTickRate } from '../game/player/inputRate';
import { checkWorldClock, weatherFromWire } from '../game/world/sky/worldTime';
import { fishingStateProblem } from './fishingMessages';
import { GAME_DATA_SHA256 } from './gameDataVersion';
import { WorldState } from './worldState';
import type { Transport, TransportFactory } from './transport';

export type RejectReason =
  | 'session-full'
  | 'protocol-version'
  | 'unknown-zone'
  | 'invalid-name'
  /** The account's seat is being played elsewhere and the join asked not to take it (no_takeover). */
  | 'already-playing'
  /** This client was built with other game data than the server runs (docs/design/phase-7-game-data-version.md). */
  | 'game-data-mismatch'
  | 'unspecified';

export type DisconnectReason =
  /** The connection ended, or never opened, before the server answered the join. */
  | 'connect-failed'
  /** No Welcome or JoinRejected arrived in time. */
  | 'join-timeout'
  /** The connection closed after a successful join. */
  | 'closed'
  /** Joined, but the server stopped sending this player's state. */
  | 'timeout'
  /** The server sent something this client cannot accept. */
  | 'protocol-error'
  /** The server is shutting down or restarting (close code 1001). */
  | 'server-shutdown'
  /** The server dropped this client because it could not keep up with the updates (4002). */
  | 'slow-connection'
  /** The server heard nothing from this client for too long (4003). */
  | 'idle'
  /** The server refused what this client sent: malformed (1007), too many messages (1008) or too large (1009). */
  | 'refused-by-server'
  /** Another tab or device joined with this account and took the seat (4004). */
  | 'replaced'
  /** The account logged out somewhere; every connection of it is closed (4005). */
  | 'logged-out'
  /** The seat was held too long without the player and was given up (4006). */
  | 'seat-released';

export type ConnectionState =
  | { kind: 'idle' }
  | { kind: 'connecting' }
  | { kind: 'joined'; playerId: number; tickRateHz: number; maxPlayers: number }
  | { kind: 'rejected'; reason: RejectReason }
  /** `code` is the WebSocket close code when the connection ended with one, else null. */
  | { kind: 'disconnected'; reason: DisconnectReason; detail: string; code: number | null };

/** What the UI shows. A new object is published only when something in it changed. */
export interface NetView {
  readonly state: ConnectionState;
  readonly playerCount: number;
  /**
   * Smallest round trip among the last few Pings, or null before the first Pong.
   * A single sample includes however long the Pong waited for the page to get to
   * it (up to a frame), so the smallest of several is the closest to the network's share.
   */
  readonly rttMs: number | null;
}

/** Authoritative state of the local player from Welcome or a snapshot. */
export interface SelfUpdate {
  state: MoveState;
  lastInputSeq: number;
  serverTick: bigint;
}

/** A player in the session, the local one included. */
export interface KnownPlayer {
  playerId: number;
  displayName: string;
  state: PlayerState | null;
}

export interface JoinedInfo {
  playerId: number;
  tickRateHz: number;
  self: MoveState;
  /** The server gave back a seat this account still held (Welcome.resumed): a fight may be under way. */
  resumed: boolean;
}

/**
 * A fishing message about the local player, in arrival order. Everything the client
 * shows about fishing comes from these; it never works out an outcome itself.
 * Messages about other players go to `onRemote` instead.
 */
export type FishingEvent =
  /** The join resumed a held seat: what is known about fishing must be rebuilt from what follows. Comes before every other event of the connection. */
  | { kind: 'resumed' }
  /** One per accepted snapshot. `self` is null when the local player has no fishing entry, i.e. is idle. */
  | { kind: 'snapshot'; serverTick: number; atMs: number; self: FishingState | null }
  | { kind: 'cast-rejected'; reason: CastRejected_Reason }
  | { kind: 'bite'; signal: BiteSignal }
  | { kind: 'result'; result: FishingResult }
  /** What one of the local player's landed fish made new in their journal. Only ever sent to its own player. */
  | { kind: 'news'; news: CatchNews };

/**
 * What other players do, in arrival order. Only drawn, never judged: the client
 * interpolates their positions and shows their fishing as the server describes it.
 */
export type RemoteEvent =
  /** Every accepted snapshot. The arrays are the decoded message's; read them during the call, do not keep them. */
  | { kind: 'snapshot'; serverTick: number; atMs: number; selfId: number; players: readonly PlayerState[]; fishing: readonly FishingState[] }
  | { kind: 'bite'; signal: BiteSignal }
  | { kind: 'result'; result: FishingResult }
  /** The player list changed (Welcome, PlayerJoined, PlayerLeft); read `players`. */
  | { kind: 'roster' };

export interface Timers {
  setInterval(callback: () => void, ms: number): unknown;
  clearInterval(handle: unknown): void;
}

export interface GameClientOptions {
  transport: TransportFactory;
  zoneId: string;
  joinTimeoutMs: number;
  /** How long a joined session may go without a snapshot that contains the local player. */
  snapshotTimeoutMs: number;
  pingIntervalMs: number;
  housekeepingIntervalMs: number;
  /** Milliseconds on a monotonic clock. */
  now?: () => number;
  timers?: Timers;
  /**
   * Bait id sent with every CastRequest (intent; the server checks it against the zone's baits).
   * Empty or absent: the zone's default bait. Only the development build sets it (`?bait=`, src/app/devBait.ts).
   */
  baitId?: string;
  /**
   * Hash of the game data sent in JoinSession (V3). Absent: the hash of the data this client was
   * built with (gameDataVersion.ts). Tests set another value.
   */
  gameDataSha256?: string;
}

/** How many Ping round trips the displayed value is the minimum of. */
export const RTT_SAMPLES = 5;

type ClientPayload = NonNullable<MessageInitShape<typeof ClientMessageSchema>['payload']>;

/** Close codes of the game server (services/server/internal/wsapi) and what they mean here. */
const CLOSE_CODES: Record<number, { reason: DisconnectReason; detail: string }> = {
  1000: { reason: 'closed', detail: 'the server ended the session' },
  1001: { reason: 'server-shutdown', detail: 'the server is shutting down' },
  1007: { reason: 'refused-by-server', detail: 'the server could not read a message from this client' },
  1008: { reason: 'refused-by-server', detail: 'this client sent messages too fast' },
  1009: { reason: 'refused-by-server', detail: 'this client sent a message that is too large' },
  4004: { reason: 'replaced', detail: 'this account joined from another tab, device or fishing spot' },
  4005: { reason: 'logged-out', detail: 'this account logged out' },
  4006: { reason: 'seat-released', detail: 'the seat was given up after the player was away for too long' },
  4000: { reason: 'connect-failed', detail: 'the server closed the connection without saying why it refused the join' },
  4001: { reason: 'join-timeout', detail: 'the server did not receive the join request in time' },
  4002: { reason: 'slow-connection', detail: 'this connection was too slow to keep up with the server' },
  4003: { reason: 'idle', detail: 'the server heard nothing from this tab for 30 seconds, as happens when it stays in the background' },
};

const REJECT_REASONS: Record<number, RejectReason> = {
  [JoinRejected_Reason.SESSION_FULL]: 'session-full',
  [JoinRejected_Reason.PROTOCOL_VERSION]: 'protocol-version',
  [JoinRejected_Reason.UNKNOWN_ZONE]: 'unknown-zone',
  [JoinRejected_Reason.INVALID_NAME]: 'invalid-name',
  [JoinRejected_Reason.ALREADY_PLAYING]: 'already-playing',
  [JoinRejected_Reason.GAME_DATA_MISMATCH]: 'game-data-mismatch',
};

function toMoveState(state: PlayerState): MoveState {
  return { x: state.x, z: state.z, yaw: state.yaw, moving: state.moving, running: state.running };
}

function isFinitePlayerState(state: PlayerState): boolean {
  return Number.isFinite(state.x) && Number.isFinite(state.z) && Number.isFinite(state.yaw);
}

/**
 * The realtime connection of one player: joins a session over a Transport, keeps the
 * session's player list, hands the local player's authoritative state to the game,
 * and measures round-trip time.
 *
 * States: idle -> connecting -> joined | rejected | disconnected. The last two are
 * final for a connection; connect() starts a new one. Reconnecting automatically is
 * the Reconnector's job (reconnect.ts); this class keeps the close code for it.
 *
 * Messages are the generated types of @ufj/game-protocol; nothing is redeclared here.
 */
export class GameClient {
  /** Called on every successful join, before the state change is published. */
  onJoined: ((info: JoinedInfo) => void) | null = null;
  /** Called for every fishing message about the local player, as it arrives. */
  onFishing: ((event: FishingEvent) => void) | null = null;
  /**
   * Called for every SurfaceSign while joined, unchecked: a sign is decoration, so one
   * the game cannot draw is the game's to ignore, not a reason to end the connection.
   */
  onSurfaceSign: ((sign: SurfaceSign) => void) | null = null;
  /** Called for what other players do; see RemoteEvent. */
  onRemote: ((event: RemoteEvent) => void) | null = null;
  /** Time of day and weather of the zone, as the server announced them. The scene reads it every frame. */
  readonly world = new WorldState();

  private readonly options: GameClientOptions;
  private readonly now: () => number;
  private readonly timers: Timers;
  private readonly listeners = new Set<() => void>();
  private readonly known = new Map<number, KnownPlayer>();
  private view: NetView = { state: { kind: 'idle' }, playerCount: 0, rttMs: null };
  private transport: Transport | null = null;
  /** Identifies the current connection; callbacks of an earlier one are ignored. */
  private epoch = 0;
  private housekeeping: unknown = null;
  private connectStartedMs = 0;
  private lastHousekeepingMs = 0;
  /** When the local player's own state last arrived. A snapshot without it does not count. */
  private lastSelfStateMs = 0;
  private readonly rttSamples: number[] = [];
  private lastPingMs = 0;
  private lastServerTick = -1n;
  private pendingSelf: SelfUpdate | null = null;
  private skippedAcks = 0;
  private latestSelf: SelfUpdate | null = null;
  private disposed = false;
  private noTakeover = false;

  constructor(options: GameClientOptions) {
    this.options = options;
    this.now = options.now ?? (() => performance.now());
    this.timers = options.timers ?? {
      setInterval: (callback, ms) => setInterval(callback, ms),
      clearInterval: (handle) => clearInterval(handle as ReturnType<typeof setInterval>),
    };
  }

  // Bound, so they can be passed straight to React's useSyncExternalStore.
  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };

  readonly getView = (): NetView => this.view;

  /** Everyone in the session, including the local player. */
  get players(): ReadonlyMap<number, KnownPlayer> {
    return this.known;
  }

  /** The newest authoritative state of the local player, whether or not the game consumed it. */
  get serverSelf(): SelfUpdate | null {
    return this.latestSelf;
  }

  /**
   * Inputs the server must have discarded since the join, at the least. The server
   * applies at most one input per tick, so when last_input_seq advances by more than
   * the number of ticks between two snapshots, the difference was thrown away
   * unapplied (queue overflow or backlog trimming). For diagnostics.
   */
  get inputsDiscardedByServer(): number {
    return this.skippedAcks;
  }

  /**
   * The newest authoritative state of the local player that the game has not taken
   * yet, or null. Only the newest matters: an older snapshot is superseded.
   */
  takeSelfUpdate(): SelfUpdate | null {
    const update = this.pendingSelf;
    this.pendingSelf = null;
    return update;
  }

  /**
   * Opens a new connection and joins. Allowed from every state except connecting and joined.
   * @param noTakeover set by automatic reconnects: do not take the account's seat while
   *        another connection is actively playing it (the server answers ALREADY_PLAYING)
   */
  connect(options: { noTakeover?: boolean } = {}): void {
    if (this.disposed) throw new Error('GameClient is disposed');
    const kind = this.view.state.kind;
    if (kind === 'connecting' || kind === 'joined') return;
    this.teardown();
    this.noTakeover = options.noTakeover ?? false;
    const epoch = ++this.epoch;
    this.known.clear();
    this.onRemote?.({ kind: 'roster' });
    this.pendingSelf = null;
    this.latestSelf = null;
    this.lastServerTick = -1n;
    this.connectStartedMs = this.lastHousekeepingMs = this.now();
    this.publish({ state: { kind: 'connecting' }, playerCount: 0, rttMs: null });
    this.housekeeping = this.timers.setInterval(() => this.keepHouse(epoch), this.options.housekeepingIntervalMs);
    try {
      this.transport = this.options.transport({
        open: () => {
          if (epoch === this.epoch) this.sendJoin();
        },
        message: (data) => {
          if (epoch === this.epoch) this.receive(data);
        },
        close: (code) => {
          if (epoch === this.epoch) this.handleClose(code);
        },
      });
    } catch (cause) {
      this.fail('connect-failed', cause instanceof Error ? cause.message : String(cause));
    }
  }

  /** Sends one movement input. Dropped unless joined. */
  sendMove(seq: number, input: MoveInput): void {
    if (this.view.state.kind !== 'joined') return;
    this.send({
      case: 'playerMove',
      value: { seq, dirX: input.dirX, dirZ: input.dirZ, run: input.run, yaw: input.yaw },
    });
  }

  /**
   * Asks the server to cast. Intent only: where the float lands is the server's answer. Dropped unless joined.
   * @param method the fishing method chosen for this cast (intent, like the yaw); UNSPECIFIED is read as float
   */
  sendCast(yaw: number, power: number, method: FishingMethod = FishingMethod.UNSPECIFIED): void {
    if (this.view.state.kind !== 'joined') return;
    this.send({ case: 'castRequest', value: { yaw, power, method, baitId: this.options.baitId ?? '' } });
  }

  sendStrike(): void {
    if (this.view.state.kind !== 'joined') return;
    this.send({ case: 'strikeRequest', value: {} });
  }

  /** @param dragSteps clicks of the drag knob in this message, positive tightens */
  sendReel(reeling: boolean, dragSteps: number): void {
    if (this.view.state.kind !== 'joined') return;
    this.send({ case: 'reelInput', value: { reeling, dragSteps } });
  }

  sendRetrieve(): void {
    if (this.view.state.kind !== 'joined') return;
    this.send({ case: 'retrieveRequest', value: {} });
  }

  /** Leaves the session and closes the connection. The state returns to idle. */
  leave(): void {
    if (this.view.state.kind === 'joined') this.send({ case: 'leaveSession', value: {} });
    this.teardown();
    this.publish({ state: { kind: 'idle' }, playerCount: 0, rttMs: null });
  }

  dispose(): void {
    if (this.disposed) return;
    this.leave();
    this.disposed = true;
    this.listeners.clear();
    this.onJoined = null;
    this.onFishing = null;
    this.onSurfaceSign = null;
    this.onRemote = null;
  }

  private send(payload: ClientPayload): void {
    const message: ClientMessage = create(ClientMessageSchema, { payload });
    this.transport?.send(toBinary(ClientMessageSchema, message));
  }

  private sendJoin(): void {
    this.send({
      case: 'joinSession',
      value: {
        protocolVersion: ProtocolVersion.V3,
        zoneId: this.options.zoneId,
        noTakeover: this.noTakeover,
        gameDataSha256: this.options.gameDataSha256 ?? GAME_DATA_SHA256,
      },
    });
  }

  private receive(data: unknown): void {
    if (!(data instanceof ArrayBuffer) && !(data instanceof Uint8Array)) {
      this.fail('protocol-error', 'the server sent a text frame; only binary frames are valid');
      return;
    }
    let message: ServerMessage;
    try {
      message = fromBinary(ServerMessageSchema, data instanceof Uint8Array ? data : new Uint8Array(data));
    } catch (cause) {
      this.fail('protocol-error', `undecodable frame: ${cause instanceof Error ? cause.message : String(cause)}`);
      return;
    }
    const payload = message.payload;
    const joined = this.view.state.kind === 'joined';
    switch (payload.case) {
      case 'welcome':
        // A second Welcome on one connection has no meaning; the first one stands.
        if (!joined) this.handleWelcome(payload.value);
        return;
      case 'joinRejected':
        if (joined) return;
        this.teardown();
        this.publish({
          state: { kind: 'rejected', reason: REJECT_REASONS[payload.value.reason] ?? 'unspecified' },
          playerCount: 0,
          rttMs: null,
        });
        return;
      case 'snapshot': {
        if (!joined) return;
        // Frames arrive in order on one connection; anything older is a server fault and is skipped.
        if (payload.value.serverTick <= this.lastServerTick) return;
        this.lastServerTick = payload.value.serverTick;
        const selfId = this.view.state.kind === 'joined' ? this.view.state.playerId : -1;
        for (const state of payload.value.players) {
          if (!isFinitePlayerState(state)) {
            this.fail('protocol-error', `snapshot has a non-finite state for player ${state.playerId}`);
            return;
          }
          const known = this.known.get(state.playerId);
          if (known) known.state = state;
          if (state.playerId === selfId) {
            const previous = this.latestSelf;
            if (previous) {
              const ticks = Number(payload.value.serverTick - previous.serverTick);
              this.skippedAcks += Math.max(0, state.lastInputSeq - previous.lastInputSeq - ticks);
            }
            this.lastSelfStateMs = this.now();
            this.latestSelf = this.pendingSelf = {
              state: toMoveState(state),
              lastInputSeq: state.lastInputSeq,
              serverTick: payload.value.serverTick,
            };
          }
        }
        let ownFishing: FishingState | null = null;
        for (const fishing of payload.value.fishing) {
          const problem = fishingStateProblem(fishing);
          if (problem !== null) {
            this.fail('protocol-error', `snapshot has an unusable fishing state for player ${fishing.playerId}: ${problem}`);
            return;
          }
          if (fishing.playerId === selfId) ownFishing = fishing;
        }
        const atMs = this.now();
        this.onFishing?.({ kind: 'snapshot', serverTick: Number(payload.value.serverTick), atMs, self: ownFishing });
        this.onRemote?.({ kind: 'snapshot', serverTick: Number(payload.value.serverTick), atMs, selfId, players: payload.value.players, fishing: payload.value.fishing });
        return;
      }
      case 'castRejected':
        // Only the player who asked is told, so this is always about the local player.
        if (joined) this.onFishing?.({ kind: 'cast-rejected', reason: payload.value.reason });
        return;
      case 'biteSignal':
        if (!joined || this.view.state.kind !== 'joined') return;
        // Sent to everyone in the session.
        if (payload.value.playerId === this.view.state.playerId) this.onFishing?.({ kind: 'bite', signal: payload.value });
        else this.onRemote?.({ kind: 'bite', signal: payload.value });
        return;
      case 'fishingResult':
        if (!joined || this.view.state.kind !== 'joined') return;
        if (payload.value.playerId === this.view.state.playerId) this.onFishing?.({ kind: 'result', result: payload.value });
        else this.onRemote?.({ kind: 'result', result: payload.value });
        return;
      case 'catchNews':
        // The server sends it only to the player who landed the fish.
        if (joined) this.onFishing?.({ kind: 'news', news: payload.value });
        return;
      case 'surfaceSign':
        if (joined) this.onSurfaceSign?.(payload.value);
        return;
      case 'worldClock': {
        if (!joined) return;
        const checked = checkWorldClock(payload.value);
        if (!checked.ok) {
          this.fail('protocol-error', checked.problem);
          return;
        }
        if (checked.clock) this.world.clockChanged(checked.clock);
        return;
      }
      case 'weatherChanged':
        // A WeatherChanged without a state says nothing; the weather on screen stays.
        if (joined && payload.value.state) this.world.weatherChanged(weatherFromWire(payload.value.state));
        return;
      case 'playerJoined': {
        if (!joined || !payload.value.player) return;
        const { playerId, displayName } = payload.value.player;
        this.known.set(playerId, { playerId, displayName, state: payload.value.state ?? null });
        this.onRemote?.({ kind: 'roster' });
        this.publish({ ...this.view, playerCount: this.known.size });
        return;
      }
      case 'playerLeft':
        if (!joined) return;
        if (this.known.delete(payload.value.playerId)) {
          this.onRemote?.({ kind: 'roster' });
          this.publish({ ...this.view, playerCount: this.known.size });
        }
        return;
      case 'pong': {
        if (!joined) return;
        const sample = Math.round(this.now() - Number(payload.value.clientTimeMs));
        if (sample < 0 || sample >= 60_000) return;
        this.rttSamples.push(sample);
        if (this.rttSamples.length > RTT_SAMPLES) this.rttSamples.shift();
        const best = Math.min(...this.rttSamples);
        if (best !== this.view.rttMs) this.publish({ ...this.view, rttMs: best });
        return;
      }
      case undefined:
        // A payload added by a newer server. Ignoring it is what keeps old clients working.
        return;
    }
  }

  private handleWelcome(welcome: Welcome): void {
    const self = welcome.self;
    if (!isValidTickRate(welcome.tickRateHz)) {
      this.fail('protocol-error', `Welcome has an unusable tick rate: ${welcome.tickRateHz}`);
      return;
    }
    if (!self || !isFinitePlayerState(self) || self.playerId !== welcome.playerId) {
      this.fail('protocol-error', 'Welcome has no usable state for the joining player');
      return;
    }
    if (welcome.zoneId !== this.options.zoneId) {
      this.fail('protocol-error', `joined zone "${welcome.zoneId}" instead of "${this.options.zoneId}"`);
      return;
    }
    // Without a clock (an older server) the sky shows noon; a clock that cannot be drawn is the server's fault.
    const clock = checkWorldClock(welcome.worldClock);
    if (!clock.ok) {
      this.fail('protocol-error', clock.problem);
      return;
    }
    this.world.reset(clock.clock, weatherFromWire(welcome.weather));
    // Welcome.players is everyone in the session including the joining player. Keyed
    // by id, so a repeated entry cannot be counted twice; and should a server leave
    // the joiner out, it is added here, because the count shown must include it.
    this.known.clear();
    for (const player of welcome.players) {
      this.known.set(player.playerId, { playerId: player.playerId, displayName: player.displayName, state: null });
    }
    const own = this.known.get(welcome.playerId);
    if (own) own.state = self;
    else this.known.set(welcome.playerId, { playerId: welcome.playerId, displayName: '', state: self });
    const now = this.now();
    this.lastSelfStateMs = now;
    this.rttSamples.length = 0;
    this.skippedAcks = 0;
    this.lastPingMs = now - this.options.pingIntervalMs;
    this.lastServerTick = -1n;
    const selfState = toMoveState(self);
    this.latestSelf = { state: selfState, lastInputSeq: self.lastInputSeq, serverTick: welcome.serverTick };
    this.pendingSelf = null;
    // Before anything else of this connection reaches the fishing view.
    if (welcome.resumed) this.onFishing?.({ kind: 'resumed' });
    this.onJoined?.({ playerId: welcome.playerId, tickRateHz: welcome.tickRateHz, self: selfState, resumed: welcome.resumed });
    this.onRemote?.({ kind: 'roster' });
    this.publish({
      state: { kind: 'joined', playerId: welcome.playerId, tickRateHz: welcome.tickRateHz, maxPlayers: welcome.maxPlayers },
      playerCount: this.known.size,
      rttMs: null,
    });
    this.ping(now);
  }

  private handleClose(code?: number): void {
    const kind = this.view.state.kind;
    if (kind !== 'connecting' && kind !== 'joined') {
      // Already rejected or disconnected: the close adds nothing.
      this.teardown();
      return;
    }
    const known = code === undefined ? undefined : CLOSE_CODES[code];
    const suffix = code === undefined ? '' : ` (close code ${code})`;
    const closeCode = code ?? null;
    if (known) {
      this.fail(known.reason, known.detail + suffix, closeCode);
    } else if (kind === 'connecting') {
      this.fail('connect-failed', `the connection closed before the server answered${suffix}`, closeCode);
    } else {
      this.fail('closed', `the server closed the connection${suffix}`, closeCode);
    }
  }

  private keepHouse(epoch: number): void {
    if (epoch !== this.epoch) return;
    const now = this.now();
    // If this timer itself ran late, the page was not running (a stalled tab, a long frame,
    // a debugger): frames that arrived meanwhile are still queued behind this callback, so
    // the silence proves nothing. The time the page lost does not count towards a timeout.
    const lost = now - this.lastHousekeepingMs - this.options.housekeepingIntervalMs;
    this.lastHousekeepingMs = now;
    if (lost > this.options.housekeepingIntervalMs) {
      this.connectStartedMs += lost;
      this.lastSelfStateMs += lost;
    }
    const kind = this.view.state.kind;
    if (kind === 'connecting' && now - this.connectStartedMs >= this.options.joinTimeoutMs) {
      this.fail('join-timeout', 'the server did not answer the join request');
    } else if (kind === 'joined') {
      if (now - this.lastSelfStateMs >= this.options.snapshotTimeoutMs) {
        this.fail('timeout', 'the server stopped sending updates for this player');
      } else if (now - this.lastPingMs >= this.options.pingIntervalMs) {
        this.ping(now);
      }
    }
  }

  private ping(now: number): void {
    this.lastPingMs = now;
    this.send({ case: 'ping', value: { clientTimeMs: BigInt(Math.max(0, Math.round(now))) } });
  }

  private fail(reason: DisconnectReason, detail: string, code: number | null = null): void {
    this.teardown();
    this.publish({ state: { kind: 'disconnected', reason, detail, code }, playerCount: 0, rttMs: null });
  }

  /** Releases the socket and the timer of the current connection. */
  private teardown(): void {
    if (this.housekeeping !== null) {
      this.timers.clearInterval(this.housekeeping);
      this.housekeeping = null;
    }
    const transport = this.transport;
    this.transport = null;
    // Anything the old connection still delivers is ignored from here on.
    this.epoch++;
    transport?.close();
    this.pendingSelf = null;
  }

  private publish(view: NetView): void {
    this.view = view;
    for (const listener of [...this.listeners]) listener();
  }
}
