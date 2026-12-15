import { create, fromBinary, toBinary, type MessageInitShape } from '@bufbuild/protobuf';
import fishingData from '@ufj/game-data/fishing' with { type: 'json' };
import { inWater } from '@ufj/game-data/geometry';
import { stepMovement, type MoveInput, type MoveState, type MoveZone, type ZoneWorld } from '@ufj/game-data/movement';
import {
  ClientMessageSchema,
  FishingMethod,
  FishingPhase,
  FishingResult_BreakCause,
  FishingResult_Outcome,
  JoinRejected_Reason,
  ProtocolVersion,
  ServerMessageSchema,
  WeatherKind,
  type ClientMessage,
} from '@ufj/game-protocol';
import { sessionTiming, type SessionTiming } from '../sessionTiming';
import { FakeFishing, type FakeAngler, type FakeSign } from './fakeFishing';
import { fakeClassOf, FakeJournal } from './fakeJournal';

/**
 * In-process stand-in for the Go server, for tests only. It follows the semantics
 * written in game.proto: the first message must be JoinSession, one PlayerMove is
 * applied per tick in sequence order with game-data's reference stepMovement, and a
 * WorldSnapshot with last_input_seq goes to everyone every tick. Frames are real
 * protobuf binary, so positions lose precision to float32 exactly as on the wire.
 *
 * Beyond that it copies what the Go server does (services/server/internal/session):
 * - Welcome.players lists everyone including the joiner; the joiner gets no PlayerJoined.
 * - Protocol V2: the player is the account of the connection (`accept`'s `account`, the
 *   stand-in for the session cookie); the display name is the account's. One seat per
 *   account: a join of an account that has a seat takes it over (the old connection is
 *   closed with 4004) and gets Welcome.resumed, unless no_takeover is set and the seat is
 *   actively played (PlayerMove within awayAfterS, or joined within it), which is answered
 *   REASON_ALREADY_PLAYING. A resume clears the input queue and the reel flag, restarts
 *   input numbering, and sends the last FishingResult again if it happened at most
 *   lostAfterS before the player stopped being present (design section 4 and 7).
 * - Join checks run in the order version, zone, seat of the account, capacity; a rejection
 *   is followed by a close with code 4000. The version is V3; the server's game data hash check
 *   (REASON_GAME_DATA_MISMATCH) is not copied: the fake runs in the page on the client's own data.
 * - With `enforcePresence` (the Phase 4 server): a fight is frozen while no PlayerMove came
 *   within presentLeaseS (no fishing step; reel and slip speed 0, not wearing); `away` is
 *   set after awayAfterS without PlayerMove; a connection that closes or stays silent for
 *   lostAfterS is detached and its seat held reconnectGraceS; a live connection without
 *   PlayerMove keeps its seat hiddenSeatS. A seat that runs out is abandoned (FIGHTING:
 *   ABANDONED; on the water: RETRIEVED), PlayerLeft goes out and the peer is closed with 4006.
 *   This is the default. Switched off (tests that drive the server without sending PlayerMove
 *   every tick), a connection that closes takes its player with it, as the Phase 2 server did.
 * - LeaveSession closes with 1000 and removes the player at once; `logout` closes every
 *   connection of an account with 4005.
 * - The input queue is a jitter buffer. On overflow the oldest input is dropped.
 *   When it has stayed deeper than `inputTargetDepth` for `inputDrainAfterTicks`
 *   ticks in a row, the oldest inputs are discarded down to the target. A discarded
 *   input is never applied and last_input_seq skips past it.
 * - `moving` and `running` are cosmetic and hold for `movingHoldTicks` ticks without input.
 *
 * Fishing is scripted (fakeFishing.ts). The Go server had no fishing when this was
 * written, so this part follows game.proto and what its author said the server will do:
 * a command takes effect on the next tick; several ReelInputs in one tick are merged (last
 * flag wins, clicks add up, the sum is clamped) and a strike is never lost behind them; a
 * cast sent within `fishing.castCooldownS` of the previous cast's end is refused as TOO_SOON
 * (0 by default: the build without that rule); a cast is refused
 * as MOVING when the player moved on the previous tick or still has a directional
 * input queued; within a tick CastRejected goes out first, then BiteSignal and
 * FishingResult, then the snapshot; the float's pose travels in FishingState one tick
 * at a time; a cast flies for round(flightS * tickRate) ticks; after a result the player is idle at once and their entry is gone from that
 * tick's snapshot; a tick emits at most one fishing event per player; ReelInput is
 * ignored while idle, the reeling flag does not survive a cast, the drag setting does;
 * drag changes are clamped to 5 clicks per message; a strike while casting or waiting
 * and a retrieve while biting both end the cast as RETRIEVED. While a player is fishing their
 * movement inputs are taken from the queue and acknowledged but not applied.
 */

type ServerPayload = NonNullable<MessageInitShape<typeof ServerMessageSchema>['payload']>;

export interface FakeZone extends MoveZone {
  id: string;
  /** A lake or a channel: where a float may land is game-data's inWater, as on the Go server. */
  world: ZoneWorld;
}

export interface FakeServerOptions {
  zone: FakeZone;
  tickRateHz: number;
  maxPlayers: number;
  /** Inputs a player may have queued; on overflow the oldest is dropped. The Go server uses 10. */
  inputQueueCapacity?: number;
  /** Queue depth the server tolerates for good. The Go server uses 2 (InputTargetDepth). */
  inputTargetDepth?: number;
  /** Consecutive ticks above the target before the queue is trimmed. The Go server uses 15 (InputDrainAfterTicks). */
  inputDrainAfterTicks?: number;
  /** Ticks without input for which `moving` stays true. The Go server uses 3 (MovingHoldTicks). */
  movingHoldTicks?: number;
  /** Zone's cast distance range; defaults to 10-25 m. */
  castDistanceM?: readonly [number, number];
  /** Reel numbers of the default loadout; the defaults match game-data's basic reel. */
  reel?: { initialDragN: number; dragStepN: number; maxDragN: number; spoolCapacityM: number };
  /** Seat timing; defaults to the client's sessionTiming (game-data). */
  session?: SessionTiming;
  /** Apply leases, away, lost and seat release (see above). Default true, as the Phase 4 server does. */
  enforcePresence?: boolean;
}

/** Who a connection belongs to: what the session cookie stands for. */
export interface FakeAccount {
  userId: string;
  displayName: string;
}

export interface FakeConnection {
  /** A frame from the client. */
  receive(frame: Uint8Array): void;
  /** The client went away. */
  close(): void;
}

interface Peer {
  deliver: (frame: Uint8Array) => void;
  /** Closes the connection from the server side with a close code. */
  kick: (code: number) => void;
}

interface FakePlayer {
  id: number;
  name: string;
  userId: string;
  /** The live connection, or null while the seat is held for a player who lost it. */
  peer: Peer | null;
  /** Tick of the newest PlayerMove, counted on arrival. */
  lastMoveTick: bigint;
  /** Tick of the newest message of any kind. */
  lastMsgTick: bigint;
  /** Tick of the last join or resume; the seat counts as played for awayAfterS after it. */
  joinedTick: bigint;
  /** First tick the player was found lost, or null. */
  lostSince: bigint | null;
  lastResult: Uint8Array | null;
  lastResultTick: bigint;
  state: MoveState;
  lastInputSeq: number;
  queue: Array<{ seq: number; input: MoveInput }>;
  idleTicks: number;
  backlogTicks: number;
  dragN: number;
  angler: FakeAngler | null;
  pendingCast: { yaw: number; power: number; method: FishingMethod } | null;
  /** Tick in which the player last actually moved. */
  movedTick: bigint;
  /** Fishing messages taken since the last tick. */
  fishingThisTick: number;
  /** ReelInputs of this tick merged into one: the last flag, the sum of the clicks. */
  pendingReel: { reeling: boolean; dragSteps: number } | null;
  /** Tick in which the last cast ended. */
  castEndedTick: bigint;
  /** The newest CatchNews sent to this player (at most 8), with their catch ticks, to send again on a resume. */
  recentNews: Array<{ tick: bigint; frame: Uint8Array }>;
}

export class FakeServer {
  serverTick = 0n;
  /** Test hook: replaces the movement rule for the next applied input of every player, once. */
  overrideNextStep: ((state: MoveState, input: MoveInput) => MoveState) | null = null;
  /** Test hook: while true the server keeps simulating but sends no snapshots. */
  muteSnapshots = false;
  /** Test hook: whether a tick's BiteSignal and FishingResult go out before or after its snapshot. game.proto does not say. */
  resultBeforeSnapshot = true;
  /**
   * Test hook: behave like the first Phase 2 server build, which applied at most
   * `maxFishingMessagesPerTick` fishing messages per player per tick and dropped the rest.
   * The current rule is to merge ReelInputs and never lose a strike.
   */
  dropExcessFishingMessages = false;
  maxFishingMessagesPerTick = 4;
  /** Fishing messages thrown away because of that limit. */
  fishingDropped = 0;
  /** Inputs thrown away because a player's queue was full. */
  droppedInputs = 0;
  /** Inputs thrown away to bring a lasting backlog back to the target depth. */
  drainedInputs = 0;
  /** Every PlayerMove.seq applied, in order, per player id. */
  readonly appliedSeqs = new Map<number, number[]>();
  /** Scripted fishing and its test hooks. */
  readonly fishing: FakeFishing;
  /**
   * Surface signs. A sign is delivered only to players within `viewM` of it, or within
   * `floatViewM` of their own float while it is on the water (design rule G1; fishing.json
   * fishAi.signs). A flying float does not count; one in WAITING, BITING or FIGHTING does,
   * and it still counts on the tick its cast ended. `ambient` is a list of spots the fake cycles through,
   * one every `ambientEveryTicks` (0: none), standing in for the fish that are simply there.
   */
  readonly signs = {
    viewM: fishingData.fishAi.signs.viewM,
    floatViewM: fishingData.fishAi.signs.floatViewM,
    ambientEveryTicks: 0,
    ambient: [] as FakeSign[],
    /** Signs to send at the next tick; tests and the dev page push here. */
    pending: [] as FakeSign[],
    /** How many copies were delivered, and how many were withheld because the player was too far. */
    delivered: 0,
    withheld: 0,
  };
  private ambientIndex = 0;
  /**
   * The zone's clock, as the Phase 6 server keeps it: at tick `refTick` the day was
   * `dayPhaseTicks` old. Null plays an older server: Welcome carries no clock.
   */
  world: { refTick: bigint; dayPhaseTicks: number; dayTicks: number } | null = null;
  /** The zone's weather; null plays an older server. */
  weather: { kind: WeatherKind; intensity: number; sinceTick: bigint; blendTicks: number; fromKind: WeatherKind; fromIntensity: number } | null = null;
  /** WorldClock and WeatherChanged frames to send at the start of the next tick, before its events. */
  private readonly worldFrames: Uint8Array[] = [];
  /** Fishing messages received, in order, for assertions. */
  readonly fishingReceived: Array<{ playerId: number; case: string; reeling?: boolean; dragSteps?: number; yaw?: number; power?: number }> = [];

  /**
   * Journals by account (fakeJournal.ts). A LANDED result carries the weight class the fake
   * works out from game-data, and what the fish made new goes to its own player only, as
   * CatchNews, after the tick's results (phase-5 design, section 4).
   */
  readonly journals = new Map<string, FakeJournal>();
  private readonly players = new Map<number, FakePlayer>();
  private readonly peers = new Set<{ account: FakeAccount; peer: Peer }>();
  private nextId = 1;
  private nextAnonymous = 1;
  private readonly ticks: { presentLease: bigint; awayAfter: bigint; lostAfter: bigint; reconnectGrace: bigint; hiddenSeat: bigint };
  /** See FakeServerOptions.enforcePresence. Can be switched while running. */
  enforcePresence: boolean;
  /** Close codes sent by the server, in order, for assertions. */
  readonly closeCodes: number[] = [];
  private readonly queueCapacity: number;
  private readonly targetDepth: number;
  private readonly drainAfterTicks: number;
  private readonly movingHoldTicks: number;
  private readonly initialDragN: number;

  constructor(private readonly options: FakeServerOptions) {
    this.queueCapacity = options.inputQueueCapacity ?? 10;
    this.targetDepth = options.inputTargetDepth ?? 2;
    this.drainAfterTicks = options.inputDrainAfterTicks ?? 15;
    this.movingHoldTicks = options.movingHoldTicks ?? 3;
    this.enforcePresence = options.enforcePresence ?? true;
    const timing = options.session ?? sessionTiming;
    const toTicks = (seconds: number) => BigInt(Math.round(seconds * options.tickRateHz));
    this.ticks = {
      presentLease: toTicks(timing.presentLeaseS),
      awayAfter: toTicks(timing.awayAfterS),
      lostAfter: toTicks(timing.lostAfterS),
      reconnectGrace: toTicks(timing.reconnectGraceS),
      hiddenSeat: toTicks(timing.hiddenSeatS),
    };
    const reel = options.reel ?? { initialDragN: 16, dragStepN: 2, maxDragN: 45, spoolCapacityM: 50 };
    this.initialDragN = reel.initialDragN;
    const world = options.zone.world;
    this.fishing = new FakeFishing({
      castDistanceM: options.castDistanceM ?? [10, 25],
      isWater: (x, z) => inWater(world, x, z),
      ...reel,
    });
  }

  /** Test hook: makes the server believe something else about a player's reel, as after a lost or dropped ReelInput. */
  forceReeling(playerId: number, reeling: boolean): void {
    const angler = this.players.get(playerId)?.angler;
    if (angler) angler.reeling = reeling;
  }

  /** What the scripted fight of a player has got to, or null when idle. For assertions (a frozen fight does not move). */
  anglerOf(playerId: number): { phase: FishingPhase; fightTicks: number; stage: number; stageTicks: number; reeling: boolean } | null {
    const angler = this.players.get(playerId)?.angler;
    return angler ? { phase: angler.phase, fightTicks: angler.fightTicks, stage: angler.stage, stageTicks: angler.stageTicks, reeling: angler.reeling } : null;
  }

  /** The fishing phase of a player, or null when idle. For assertions. */
  fishingPhaseOf(playerId: number): FishingPhase | null {
    return this.players.get(playerId)?.angler?.phase ?? null;
  }

  get playerCount(): number {
    return this.players.size;
  }

  /** Authoritative state in full precision, for assertions. */
  stateOf(playerId: number): (MoveState & { lastInputSeq: number; queued: number }) | undefined {
    const player = this.players.get(playerId);
    return player ? { ...player.state, lastInputSeq: player.lastInputSeq, queued: player.queue.length } : undefined;
  }

  /**
   * A new connection.
   * @param deliver sends a frame to the client
   * @param closed  tells the client the server closed the connection
   * @param account who the connection belongs to (the session cookie); a fresh account when absent
   */
  accept(deliver: (frame: Uint8Array) => void, closed: (code: number) => void, account?: FakeAccount): FakeConnection {
    const who: FakeAccount = account ?? { userId: `anonymous-${this.nextAnonymous}`, displayName: `Angler ${this.nextAnonymous++}` };
    let player: FakePlayer | null = null;
    let open = true;
    const send = (payload: ServerPayload) => deliver(encode(payload));
    const entry = {
      account: who,
      peer: {
        deliver,
        kick: (code: number) => {
          if (!open) return;
          open = false;
          this.peers.delete(entry);
          player = null;
          this.closeCodes.push(code);
          closed(code);
        },
      } as Peer,
    };
    this.peers.add(entry);
    const peer = entry.peer;
    /** The player this connection plays, while it still does (a takeover moves the seat to another connection). */
    const own = (): FakePlayer | null => (player && player.peer === peer && this.players.get(player.id) === player ? player : null);
    const drop = (removeSeat: boolean) => {
      if (!open) return;
      open = false;
      this.peers.delete(entry);
      const mine = own();
      player = null;
      if (!mine) return;
      if (removeSeat || !this.enforcePresence) this.remove(mine);
      else {
        // Gone without a word: the seat is held for the player.
        mine.peer = null;
        if (mine.lostSince === null) mine.lostSince = this.serverTick;
      }
    };

    return {
      receive: (frame) => {
        if (!open) return;
        let message: ClientMessage;
        try {
          message = fromBinary(ClientMessageSchema, frame);
        } catch {
          drop(true);
          this.closeCodes.push(1007);
          closed(1007);
          return;
        }
        const payload = message.payload;
        if (!player) {
          // Anything else before a successful join is ignored.
          if (payload.case !== 'joinSession') return;
          const join = this.join(payload.value.protocolVersion, payload.value.zoneId, payload.value.noTakeover, who, peer);
          if (typeof join === 'number') {
            send({ case: 'joinRejected', value: { reason: join } });
            open = false;
            this.peers.delete(entry);
            this.closeCodes.push(4000);
            closed(4000);
            return;
          }
          player = join;
          return;
        }
        if (!own()) return;
        player.lastMsgTick = this.serverTick;
        if (this.dropExcessFishingMessages && (payload.case === 'castRequest' || payload.case === 'strikeRequest' || payload.case === 'retrieveRequest' || payload.case === 'reelInput')) {
          // The first Phase 2 server build: only a few fishing messages per tick, the rest dropped.
          if (player.fishingThisTick >= this.maxFishingMessagesPerTick) {
            this.fishingDropped++;
            return;
          }
          player.fishingThisTick++;
        }
        switch (payload.case) {
          case 'playerMove': {
            const move = payload.value;
            const newest = player.queue.at(-1)?.seq ?? player.lastInputSeq;
            // seq must be strictly increasing (so 0 is never valid); a full queue drops its oldest input.
            if (move.seq <= newest) return;
            if (player.queue.length >= this.queueCapacity) {
              player.queue.shift();
              this.droppedInputs++;
            }
            player.queue.push({ seq: move.seq, input: { dirX: move.dirX, dirZ: move.dirZ, run: move.run, yaw: move.yaw } });
            player.lastMoveTick = this.serverTick;
            return;
          }
          case 'castRequest': {
            const { yaw, power, method } = payload.value;
            this.fishingReceived.push({ playerId: player.id, case: 'castRequest', yaw, power });
            // Like every command, it takes effect on the next tick. A second cast before then replaces the first.
            if (!this.fishing.ignoreCasts) player.pendingCast = { yaw, power, method };
            return;
          }
          case 'strikeRequest':
            this.fishingReceived.push({ playerId: player.id, case: 'strikeRequest' });
            if (player.angler) player.angler.strike = true;
            return;
          case 'retrieveRequest':
            this.fishingReceived.push({ playerId: player.id, case: 'retrieveRequest' });
            if (player.angler) player.angler.retrieve = true;
            return;
          case 'reelInput':
            this.fishingReceived.push({ playerId: player.id, case: 'reelInput', reeling: payload.value.reeling, dragSteps: payload.value.dragSteps });
            // Several in one tick are merged, never dropped: the last flag wins, the clicks add up.
            player.pendingReel = { reeling: payload.value.reeling, dragSteps: (player.pendingReel?.dragSteps ?? 0) + payload.value.dragSteps };
            return;
          case 'ping':
            send({ case: 'pong', value: { clientTimeMs: payload.value.clientTimeMs, serverTick: this.serverTick } });
            return;
          case 'leaveSession':
            drop(true);
            this.closeCodes.push(1000);
            closed(1000);
            return;
          default:
            return;
        }
      },
      close: () => drop(false),
    };
  }

  /** Test hook: the account logged out. Every connection of it is closed with 4005 and its seat is given up. */
  logout(userId: string): void {
    for (const player of [...this.players.values()]) if (player.userId === userId) this.remove(player);
    for (const entry of [...this.peers]) if (entry.account.userId === userId) entry.peer.kick(4005);
  }

  /** The seat of an account, for assertions. */
  seatOf(userId: string): { playerId: number; connected: boolean; away: boolean; lost: boolean } | null {
    for (const player of this.players.values()) {
      if (player.userId !== userId) continue;
      return { playerId: player.id, connected: player.peer !== null, away: this.isAway(player), lost: this.isLost(player) };
    }
    return null;
  }

  /**
   * Starts the zone's day at `dayFrac` of it, now. With a session running, the new clock
   * goes to everyone at the next tick (as the server's re-anchoring does).
   */
  setDayFrac(dayFrac: number, dayTicks = this.world?.dayTicks ?? fishingData.worldClock.dayLengthS * this.options.tickRateHz): void {
    const frac = ((dayFrac % 1) + 1) % 1;
    this.world = { refTick: this.serverTick, dayPhaseTicks: Math.min(dayTicks - 1, Math.floor(frac * dayTicks)), dayTicks };
    this.worldFrames.push(encode({ case: 'worldClock', value: this.world }));
  }

  /** Where the day is at the current tick, as a share of it; null without a clock. */
  dayFrac(): number | null {
    const world = this.world;
    if (!world) return null;
    const phase = (BigInt(world.dayPhaseTicks) + (this.serverTick - world.refTick)) % BigInt(world.dayTicks);
    return Number(phase) / world.dayTicks;
  }

  /** The weather changes now, blending from the current one over `blendTicks`, sent to everyone at the next tick. */
  setWeather(kind: WeatherKind, intensity = 0, blendTicks = 0): void {
    const from = this.weather;
    this.weather = {
      kind,
      intensity: kind === WeatherKind.RAIN ? intensity : 0,
      sinceTick: this.serverTick,
      blendTicks,
      fromKind: blendTicks > 0 && from ? from.kind : kind,
      fromIntensity: blendTicks > 0 && from ? from.intensity : kind === WeatherKind.RAIN ? intensity : 0,
    };
    this.worldFrames.push(encode({ case: 'weatherChanged', value: { state: this.weather } }));
  }

  /** One server tick: one input per player, then a snapshot to everyone. */
  step(): void {
    this.serverTick++;
    // Clock and weather first, before anything else of the tick (design phase-6 section 3).
    for (const frame of this.worldFrames) this.broadcast(frame);
    this.worldFrames.length = 0;
    if (this.enforcePresence) this.releaseSeats();
    const dt = 1 / this.options.tickRateHz;
    const override = this.overrideNextStep;
    let overrideUsed = false;
    for (const player of this.players.values()) {
      player.fishingThisTick = 0;
      // Within a tick the order of application is fixed, whatever order the messages arrived
      // in: reel and drag first, then strike and retrieve, then cast.
      const pendingReel = player.pendingReel;
      player.pendingReel = null;
      // Ignored while the player is not fishing. The merged clicks are clamped as one message would be.
      if (pendingReel && player.angler) player.dragN = this.fishing.reel(player.angler, player.dragN, pendingReel.reeling, pendingReel.dragSteps);
      const next = player.queue.shift();
      if (!next) {
        // No input: the player does not move; the cosmetic flags hold for a few ticks.
        player.idleTicks++;
        if (player.idleTicks > this.movingHoldTicks) player.state = { ...player.state, moving: false, running: false };
      } else if (player.angler) {
        // A fishing player does not move: the input is consumed, its direction treated as zero, the yaw followed.
        player.lastInputSeq = next.seq;
        player.state = { ...player.state, yaw: next.input.yaw, moving: false, running: false };
      } else {
        if (override) {
          player.state = override(player.state, next.input);
          overrideUsed = true;
        } else {
          player.state = stepMovement(player.state, next.input, this.options.zone, dt);
        }
        player.lastInputSeq = next.seq;
        player.idleTicks = 0;
        if (next.input.dirX !== 0 || next.input.dirZ !== 0) player.movedTick = this.serverTick;
        this.appliedSeqs.get(player.id)?.push(next.seq);
      }
      this.drainBacklog(player);
    }
    if (overrideUsed) this.overrideNextStep = null;

    // Fishing: advance every angler (this is where a strike or a retrieve takes effect);
    // bite signals and results go to everyone in the session.
    const events: Uint8Array[] = [];
    const privateNews: Array<{ player: FakePlayer; frame: Uint8Array }> = [];
    const wasFishing = new Set<number>();
    // Where each player's own float lies on the water in this tick, for the sign rule G1.
    const floatsOnWater = new Map<number, { x: number; z: number }>();
    for (const player of this.players.values()) {
      const angler = player.angler;
      if (!angler) continue;
      wasFishing.add(player.id);
      // As room.go: the float counts if it was out before the angler's step or is after it,
      // at its position before the step when that one counts.
      const before = { out: floatOnWater(angler.phase), x: angler.floatX, z: angler.floatZ };
      // A fight without its player is frozen; waiting and biting go on (design 7, decision e).
      const out = this.isFrozen(player) ? { done: false } as ReturnType<FakeFishing['step']> : this.fishing.step(angler, this.serverTick, this.options.tickRateHz);
      if (before.out) floatsOnWater.set(player.id, { x: before.x, z: before.z });
      else if (floatOnWater(angler.phase)) floatsOnWater.set(player.id, { x: angler.floatX, z: angler.floatZ });
      if (out.signs) this.signs.pending.push(...out.signs);
      if (out.bite) events.push(encode({ case: 'biteSignal', value: { playerId: player.id, startTick: out.bite.startTick } }));
      if (out.result) {
        const landed = out.result.outcome === FishingResult_Outcome.LANDED;
        const weightClass = landed ? fakeClassOf(out.result.speciesId, out.result.weightG) : '';
        const frame = encode({ case: 'fishingResult', value: { playerId: player.id, ...out.result, weightClass } });
        events.push(frame);
        player.lastResult = frame;
        player.lastResultTick = this.serverTick;
        if (landed) {
          const change = this.journalOf(player.userId).add(out.result.speciesId, out.result.weightG, new Date(), this.options.zone.id);
          if (change.personalBest || change.newStamps.length > 0) {
            const news = encode({
              case: 'catchNews',
              value: { speciesId: out.result.speciesId, weightG: out.result.weightG, ...change, catchTick: this.serverTick },
            });
            privateNews.push({ player, frame: news });
            player.recentNews.push({ tick: this.serverTick, frame: news });
            if (player.recentNews.length > 8) player.recentNews.shift();
          }
        }
      }
      if (out.done) {
        player.angler = null;
        player.castEndedTick = this.serverTick;
      }
    }
    // Casts last. A cast from a player who was fishing when the tick began is refused even if
    // that cast ended in this very tick. A rejection goes to the requester only, before the events.
    for (const player of this.players.values()) {
      const pendingCast = player.pendingCast;
      if (!pendingCast) continue;
      player.pendingCast = null;
      const standing = player.movedTick < this.serverTick - 1n && !player.queue.some((entry) => entry.input.dirX !== 0 || entry.input.dirZ !== 0);
      const secondsSinceCastEnded = Number(this.serverTick - player.castEndedTick) / this.options.tickRateHz;
      const cast = this.fishing.cast({ x: player.state.x, z: player.state.z, standing, fishing: wasFishing.has(player.id), secondsSinceCastEnded }, pendingCast.yaw, pendingCast.power, pendingCast.method);
      if (typeof cast === 'number') {
        player.peer?.deliver(encode({ case: 'castRejected', value: { reason: cast } }));
      } else {
        player.angler = cast;
        player.state = { ...player.state, yaw: pendingCast.yaw, moving: false, running: false };
      }
    }
    if (this.fishing.forceEnd) this.fishing.forceEnd = null;
    const broadcast = (frame: Uint8Array) => this.broadcast(frame);
    const sendNews = () => privateNews.forEach(({ player, frame }) => player.peer?.deliver(frame));
    if (this.resultBeforeSnapshot) {
      events.forEach(broadcast);
      sendNews();
    }
    // Surface signs: ambient ones on a timer, plus whatever the fishing script produced.
    const signs = this.signs;
    if (signs.ambientEveryTicks > 0 && signs.ambient.length > 0 && Number(this.serverTick) % signs.ambientEveryTicks === 0) {
      signs.pending.push(signs.ambient[this.ambientIndex++ % signs.ambient.length] as FakeSign);
    }
    for (const sign of signs.pending) {
      const frame = encode({ case: 'surfaceSign', value: { x: sign.x, z: sign.z, kind: sign.kind, intensity: sign.intensity, tick: this.serverTick } });
      for (const player of this.players.values()) {
        // Each player only gets what they are close enough to see: near where they stand, or near their own float.
        const float = floatsOnWater.get(player.id);
        const nearPlayer = Math.hypot(player.state.x - sign.x, player.state.z - sign.z) < signs.viewM;
        const nearFloat = float !== undefined && Math.hypot(float.x - sign.x, float.z - sign.z) < signs.floatViewM;
        if ((nearPlayer || nearFloat) && player.peer) {
          player.peer.deliver(frame);
          signs.delivered++;
        } else {
          signs.withheld++;
        }
      }
    }
    signs.pending.length = 0;
    if (!this.muteSnapshots) {
      const fishing = [];
      for (const player of this.players.values()) {
        if (!player.angler) continue;
        const state = this.fishing.state(player.angler, player.id, player.dragN);
        // Frozen: nobody sees or hears the reel turn, line slip or wear while the fight stands still.
        fishing.push(this.isFrozen(player) ? { ...state, reelSpeedMs: 0, slipSpeedMs: 0, wearing: false } : state);
      }
      broadcast(encode({ case: 'snapshot', value: { serverTick: this.serverTick, players: [...this.players.values()].map((p) => this.wireState(p)), fishing } }));
    }
    if (!this.resultBeforeSnapshot) {
      events.forEach(broadcast);
      sendNews();
    }
  }

  /** The journal of an account, created empty on first use. */
  journalOf(userId: string): FakeJournal {
    let journal = this.journals.get(userId);
    if (!journal) {
      journal = new FakeJournal();
      this.journals.set(userId, journal);
    }
    return journal;
  }

  /** The jitter-buffer policy of the Go server's room.drainBacklog, run after the tick took its input. */
  private drainBacklog(player: FakePlayer): void {
    if (player.queue.length <= this.targetDepth) {
      player.backlogTicks = 0;
      return;
    }
    player.backlogTicks++;
    if (player.backlogTicks < this.drainAfterTicks) return;
    const discarded = player.queue.splice(0, player.queue.length - this.targetDepth);
    player.lastInputSeq = discarded.at(-1)?.seq ?? player.lastInputSeq;
    player.backlogTicks = 0;
    this.drainedInputs += discarded.length;
  }

  private anchoredWorld(world: { refTick: bigint; dayPhaseTicks: number; dayTicks: number }) {
    const since = this.serverTick >= world.refTick ? this.serverTick - world.refTick : 0n;
    return { refTick: this.serverTick, dayTicks: world.dayTicks, dayPhaseTicks: Number((BigInt(world.dayPhaseTicks) + since) % BigInt(world.dayTicks)) };
  }

  private broadcast(frame: Uint8Array): void {
    for (const player of this.players.values()) player.peer?.deliver(frame);
  }

  private isPresent(player: FakePlayer): boolean {
    return this.serverTick - player.lastMoveTick <= this.ticks.presentLease;
  }

  private isFrozen(player: FakePlayer): boolean {
    return this.enforcePresence && player.angler?.phase === FishingPhase.FIGHTING && !this.isPresent(player);
  }

  private isAway(player: FakePlayer): boolean {
    return this.serverTick - player.lastMoveTick >= this.ticks.awayAfter;
  }

  private isLost(player: FakePlayer): boolean {
    return player.peer === null || this.serverTick - player.lastMsgTick > this.ticks.lostAfter;
  }

  /** Whether the seat is being played: a live connection and movement (or a join) within awayAfterS. */
  private isActive(player: FakePlayer): boolean {
    if (player.peer === null) return false;
    const since = player.lastMoveTick > player.joinedTick ? player.lastMoveTick : player.joinedTick;
    return this.serverTick - since <= this.ticks.awayAfter && !(this.enforcePresence && this.isLost(player));
  }

  /** Lost and hidden seats that ran out, collected first and removed after the loop. */
  private releaseSeats(): void {
    const released: FakePlayer[] = [];
    for (const player of this.players.values()) {
      if (this.isLost(player)) {
        if (player.lostSince === null) player.lostSince = this.serverTick;
        if (this.serverTick - player.lostSince >= this.ticks.reconnectGrace) released.push(player);
      } else {
        player.lostSince = null;
        if (this.serverTick - player.lastMoveTick >= this.ticks.hiddenSeat) released.push(player);
      }
    }
    for (const player of released) {
      const peer = player.peer;
      this.remove(player);
      peer?.kick(4006);
    }
  }

  private join(version: number, zoneId: string, noTakeover: boolean, account: FakeAccount, peer: Peer): FakePlayer | JoinRejected_Reason {
    // Only the version is checked: the fake runs in the page, on the same game data as the client.
    if (version !== ProtocolVersion.V3) return JoinRejected_Reason.PROTOCOL_VERSION;
    if (zoneId !== this.options.zone.id) return JoinRejected_Reason.UNKNOWN_ZONE;
    for (const player of this.players.values()) {
      if (player.userId !== account.userId) continue;
      if (noTakeover && this.isActive(player)) return JoinRejected_Reason.ALREADY_PLAYING;
      return this.resume(player, peer);
    }
    if (this.players.size >= this.options.maxPlayers) return JoinRejected_Reason.SESSION_FULL;
    return this.admit(account, peer);
  }

  private welcome(player: FakePlayer, resumed: boolean): Uint8Array {
    return encode({
      case: 'welcome',
      value: {
        playerId: player.id,
        zoneId: this.options.zone.id,
        tickRateHz: this.options.tickRateHz,
        maxPlayers: this.options.maxPlayers,
        serverTick: this.serverTick,
        self: this.wireState(player),
        // Everyone, including the joiner.
        players: [...this.players.values()].map((p) => ({ playerId: p.id, displayName: p.name })),
        resumed,
        // The clock re-anchored at this tick, so its ref_tick is never ahead of the Welcome.
        worldClock: this.world ? this.anchoredWorld(this.world) : undefined,
        weather: this.weather ?? undefined,
      },
    });
  }

  /** The account's seat moves to a new connection (design section 4, in its order). */
  private resume(player: FakePlayer, peer: Peer): FakePlayer {
    const notPresentSince = player.lastMoveTick + this.ticks.presentLease;
    peer.deliver(this.welcome(player, true));
    const old = player.peer;
    player.peer = null;
    old?.kick(4004);
    player.peer = peer;
    player.lostSince = null;
    player.lastMsgTick = this.serverTick;
    player.joinedTick = this.serverTick;
    player.queue.length = 0;
    player.pendingReel = null;
    player.pendingCast = null;
    player.lastInputSeq = 0;
    if (player.angler) player.angler.reeling = false;
    if (player.lastResult && player.lastResultTick >= notPresentSince - this.ticks.lostAfter) peer.deliver(player.lastResult);
    // Recent news goes again too; the client drops what it already showed (by catch_tick).
    for (const news of player.recentNews) if (news.tick >= notPresentSince - this.ticks.lostAfter) peer.deliver(news.frame);
    return player;
  }

  private admit(account: FakeAccount, peer: Peer): FakePlayer {
    const id = this.nextId++;
    const taken = this.players.size;
    const spawn = this.options.zone.world.spawnPoints[taken % this.options.zone.world.spawnPoints.length];
    if (!spawn) throw new Error('zone has no spawn points');
    const player: FakePlayer = {
      id,
      name: account.displayName,
      userId: account.userId,
      peer,
      lastMoveTick: this.serverTick,
      lastMsgTick: this.serverTick,
      joinedTick: this.serverTick,
      lostSince: null,
      lastResult: null,
      lastResultTick: -1000n,
      recentNews: [],
      state: { x: spawn.x, z: spawn.z, yaw: spawn.yaw, moving: false, running: false },
      lastInputSeq: 0,
      queue: [],
      idleTicks: 0,
      backlogTicks: 0,
      dragN: this.initialDragN,
      angler: null,
      pendingCast: null,
      movedTick: -10n,
      fishingThisTick: 0,
      pendingReel: null,
      castEndedTick: -1000n,
    };
    const joined = encode({ case: 'playerJoined', value: { player: { playerId: id, displayName: player.name }, state: this.wireState(player) } });
    this.broadcast(joined);
    this.players.set(id, player);
    this.appliedSeqs.set(id, []);
    peer.deliver(this.welcome(player, false));
    return player;
  }

  /**
   * Removes a player, abandoning what they were doing: a fight ends ABANDONED, a float on its way or
   * on the water RETRIEVED. The result goes to everyone, the player included, before PlayerLeft.
   */
  private remove(player: FakePlayer): void {
    if (this.players.get(player.id) !== player) return;
    const angler = player.angler;
    if (angler) {
      const fighting = angler.phase === FishingPhase.FIGHTING;
      const result = encode({
        case: 'fishingResult',
        value: {
          playerId: player.id,
          outcome: fighting ? FishingResult_Outcome.ABANDONED : FishingResult_Outcome.RETRIEVED,
          // The species is known once hooked; the weight only on the bank.
          speciesId: fighting ? this.fishing.script.end.speciesId : '',
          weightG: 0,
          breakCause: FishingResult_BreakCause.UNSPECIFIED,
          fightTicks: fighting ? angler.fightTicks : 0,
        },
      });
      player.angler = null;
      this.broadcast(result);
    }
    this.players.delete(player.id);
    const left = encode({ case: 'playerLeft', value: { playerId: player.id } });
    this.broadcast(left);
  }

  private wireState(player: FakePlayer) {
    return {
      playerId: player.id,
      x: player.state.x,
      z: player.state.z,
      yaw: player.state.yaw,
      lastInputSeq: player.lastInputSeq,
      moving: player.state.moving,
      running: player.state.running,
      away: this.enforcePresence && this.isAway(player),
    };
  }
}

export function encode(payload: ServerPayload): Uint8Array {
  return toBinary(ServerMessageSchema, create(ServerMessageSchema, { payload }));
}

/** The float counts as out for surface signs in these phases (room.go, floatOut). */
function floatOnWater(phase: FishingPhase): boolean {
  return phase === FishingPhase.WAITING || phase === FishingPhase.BITING || phase === FishingPhase.FIGHTING;
}
