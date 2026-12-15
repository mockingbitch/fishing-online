import { create, fromBinary, toBinary } from '@bufbuild/protobuf';
import {
  SurfaceSign_Kind,
  CastRejected_Reason,
  ClientMessageSchema,
  FishingPhase,
  FishingResult_BreakCause,
  FishingResult_Outcome,
  ProtocolVersion,
  ServerMessageSchema,
  type ServerMessage,
} from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import { loadZone, DEFAULT_ZONE_ID } from '../../game/world/zone';
import fishingData from '@ufj/game-data/fishing';
import { FakeServer } from './fakeServer';
import { flatChannelZone } from '../../game/world/testing/zones';

// The fake stands in for the Go server in every movement test, so the behaviours it
// copies from services/server/internal/session (room.go, config.go) are pinned here.
const zone = loadZone(DEFAULT_ZONE_ID);

function connect(server: FakeServer, name = 'Tester') {
  const received: ServerMessage['payload'][] = [];
  const connection = server.accept(
    (frame) => received.push(fromBinary(ServerMessageSchema, frame).payload),
    () => {},
    { userId: `user-${name}`, displayName: name },
  );
  const send = (payload: NonNullable<Parameters<typeof create<typeof ClientMessageSchema>>[1]>['payload']) =>
    connection.receive(toBinary(ClientMessageSchema, create(ClientMessageSchema, { payload })));
  send({ case: 'joinSession', value: { protocolVersion: ProtocolVersion.V3, zoneId: zone.id } });
  const move = (seq: number, dirX = 1) => send({ case: 'playerMove', value: { seq, dirX, dirZ: 0, run: false, yaw: 0 } });
  return { received, move };
}

describe('FakeServer', () => {
  it('lists everyone in Welcome, the joiner included, and sends the joiner no PlayerJoined about itself', () => {
    const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
    const first = connect(server, 'First');
    const second = connect(server, 'Second');
    const welcome = second.received[0];
    expect(welcome?.case).toBe('welcome');
    expect(welcome?.case === 'welcome' && welcome.value.players.map((p) => p.playerId)).toEqual([1, 2]);
    expect(second.received.some((payload) => payload.case === 'playerJoined')).toBe(false);
    expect(first.received.filter((payload) => payload.case === 'playerJoined')).toHaveLength(1);
  });

  it('applies one input per tick and trims a lasting backlog to the target depth, skipping last_input_seq past it', () => {
    const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8, inputTargetDepth: 2, inputDrainAfterTicks: 15 });
    const player = connect(server);
    for (let seq = 1; seq <= 8; seq++) player.move(seq);
    const start = server.stateOf(1)!.x;
    // A steady client: one new input per tick keeps the queue at 7 after each tick.
    for (let tick = 1; tick <= 14; tick++) {
      server.step();
      player.move(8 + tick);
    }
    expect(server.stateOf(1)).toMatchObject({ lastInputSeq: 14, queued: 8 });
    expect(server.drainedInputs).toBe(0);
    server.step(); // 15th tick in a row above target: applies seq 15, then discards down to 2
    expect(server.drainedInputs).toBe(5);
    expect(server.stateOf(1)).toMatchObject({ lastInputSeq: 20, queued: 2 });
    // Discarded inputs were never applied: 15 steps of movement, not 20.
    expect(server.stateOf(1)!.x - start).toBeCloseTo((15 * zone.movement.walkSpeedMs) / 30, 9);
    expect(server.appliedSeqs.get(1)).toEqual(Array.from({ length: 15 }, (_, i) => i + 1));
  });

  it('does not trim a queue that dips to the target in between', () => {
    const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
    const player = connect(server);
    let seq = 0;
    for (let round = 0; round < 10; round++) {
      // Bursts of 5 every 5 ticks: depth swings between 4 and 0.
      for (let i = 0; i < 5; i++) player.move(++seq);
      for (let i = 0; i < 5; i++) server.step();
    }
    expect(server.drainedInputs).toBe(0);
    expect(server.appliedSeqs.get(1)).toHaveLength(50);
  });

  it('drops the oldest input when the queue overflows', () => {
    const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8, inputQueueCapacity: 10 });
    const player = connect(server);
    for (let seq = 1; seq <= 13; seq++) player.move(seq);
    expect(server.droppedInputs).toBe(3);
    server.step();
    expect(server.stateOf(1)!.lastInputSeq).toBe(4);
  });

  it('ignores seq 0 and any seq that does not increase', () => {
    const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
    const player = connect(server);
    player.move(0);
    player.move(3);
    player.move(3);
    player.move(2);
    expect(server.stateOf(1)!.queued).toBe(1);
  });

  it('keeps the cosmetic moving flag for three ticks without input, while the position stays put', () => {
    const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8, movingHoldTicks: 3 });
    const player = connect(server);
    player.move(1);
    server.step();
    const x = server.stateOf(1)!.x;
    for (let tick = 0; tick < 3; tick++) {
      server.step();
      expect(server.stateOf(1)).toMatchObject({ moving: true, x });
    }
    server.step();
    expect(server.stateOf(1)).toMatchObject({ moving: false, x });
  });
});

// Fishing in the fake follows game.proto and what the server's author said it does;
// the client's tests rely on these, so they are pinned here.
describe('FakeServer fishing', () => {
  type Payload = ServerMessage['payload'];
  function angler(server: FakeServer) {
    const received: Payload[] = [];
    const connection = server.accept((frame) => received.push(fromBinary(ServerMessageSchema, frame).payload), () => {});
    const send = (payload: NonNullable<Parameters<typeof create<typeof ClientMessageSchema>>[1]>['payload']) =>
      connection.receive(toBinary(ClientMessageSchema, create(ClientMessageSchema, { payload })));
    send({ case: 'joinSession', value: { protocolVersion: ProtocolVersion.V3, zoneId: zone.id } });
    const fishing = () => {
      const last = [...received].reverse().find((payload) => payload.case === 'snapshot');
      return last?.case === 'snapshot' ? (last.value.fishing[0] ?? null) : null;
    };
    const steps = (n: number) => {
      for (let i = 0; i < n; i++) server.step();
    };
    const cast = (yaw = 0, power = 1) => send({ case: 'castRequest', value: { yaw, power } });
    const cases = (from = 0) => received.slice(from).map((payload) => payload.case);
    return { received, send, fishing, steps, cast, cases };
  }
  /**
   * A server whose bite starts right after the wait: these tests are about what follows, not about the fish coming.
   * They drive the script tick by tick without the PlayerMove a real client sends every tick, so the presence
   * rules (fight frozen without input, seat lost without messages) are off here; they have their own tests below.
   */
  const fresh = () => {
    const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8, enforcePresence: false });
    server.fishing.script.approach = null;
    server.fishing.script.spookSwirlAtM = 0;
    return server;
  };

  it('accepts a cast on the next tick, shows phase_ticks 1 first and WAITING 26 snapshots later, as the real server does', () => {
    const server = fresh();
    const a = angler(server);
    a.steps(1);
    a.cast(0, 1);
    expect(a.fishing()).toBeNull();
    a.steps(1);
    expect(a.fishing()).toMatchObject({ phase: FishingPhase.CASTING, phaseTicks: 1 });
    const spawn = zone.world.spawnPoints[0]!;
    expect(a.fishing()!.floatX).toBeCloseTo(spawn.x, 4);
    expect(a.fishing()!.floatZ).toBeCloseTo(spawn.z + 25, 4);
    // Seen on the wire of the real server (scripts/fishing-real.mjs): CASTING 1..26, then WAITING 0.
    a.steps(25);
    expect(a.fishing()).toMatchObject({ phase: FishingPhase.CASTING, phaseTicks: 26 });
    a.steps(1);
    expect(a.fishing()).toMatchObject({ phase: FishingPhase.WAITING, phaseTicks: 0 });
  });

  it('rejects a cast that is invalid, would land ashore, or comes from a moving or fishing player', () => {
    const server = fresh();
    const a = angler(server);
    const reasons = () => a.received.flatMap((payload) => (payload.case === 'castRejected' ? [payload.value.reason] : []));
    a.cast(Number.NaN, 1);
    a.steps(1);
    a.cast(0, Number.POSITIVE_INFINITY);
    a.steps(1);
    a.cast(Math.PI, 1);
    a.steps(1);
    // Moved on the previous tick.
    a.send({ case: 'playerMove', value: { seq: 1, dirX: 1, dirZ: 0, run: false, yaw: 0 } });
    a.steps(1);
    a.cast(0, 1);
    a.steps(1);
    // A directional input still queued.
    a.steps(3);
    a.send({ case: 'playerMove', value: { seq: 2, dirX: 0, dirZ: 0, run: false, yaw: 0 } });
    a.send({ case: 'playerMove', value: { seq: 3, dirX: 1, dirZ: 0, run: false, yaw: 0 } });
    a.cast(0, 1);
    a.steps(1);
    expect(reasons()).toEqual([
      CastRejected_Reason.INVALID_INPUT,
      CastRejected_Reason.INVALID_INPUT,
      CastRejected_Reason.TARGET_NOT_WATER,
      CastRejected_Reason.MOVING,
      CastRejected_Reason.MOVING,
    ]);
    a.steps(3);
    a.cast(0, 0.5);
    a.steps(1);
    expect(a.fishing()?.phase).toBe(FishingPhase.CASTING);
    a.cast(0, 0.5);
    a.steps(1);
    expect(reasons().at(-1)).toBe(CastRejected_Reason.ALREADY_FISHING);
  });

  it('sends the rejection, then the events of a tick, then its snapshot; and after a result the entry is gone', () => {
    const server = fresh();
    server.fishing.holdAt = 'waiting';
    const a = angler(server);
    a.cast();
    a.steps(30);
    const from = a.received.length;
    a.send({ case: 'strikeRequest', value: {} });
    a.cast();
    a.steps(1);
    // The strike ends the cast as RETRIEVED; the cast in the same tick is refused (still fishing when it was looked at).
    expect(a.cases(from)).toEqual(['castRejected', 'fishingResult', 'snapshot']);
    expect(a.fishing()).toBeNull();
    const result = a.received.find((payload) => payload.case === 'fishingResult');
    expect(result?.case === 'fishingResult' && result.value).toMatchObject({ outcome: FishingResult_Outcome.RETRIEVED, speciesId: '', weightG: 0, fightTicks: 0 });
  });

  it('sends a bite signal without any pose, and the pose one tick at a time in the state', () => {
    const server = fresh();
    server.fishing.script.waitTicks = 3;
    const a = angler(server);
    a.cast();
    while (!a.received.some((payload) => payload.case === 'biteSignal')) a.steps(1);
    const signal = a.received.find((payload) => payload.case === 'biteSignal');
    expect(signal?.case === 'biteSignal' && Object.keys(signal.value).filter((key) => !key.startsWith('$')).sort()).toEqual(['playerId', 'startTick']);
    // The signal comes before the snapshot that first shows BITING.
    const cases = a.cases();
    expect(cases.at(-1)).toBe('snapshot');
    expect(cases.at(-2)).toBe('biteSignal');
    expect(a.fishing()).toMatchObject({ phase: FishingPhase.BITING, phaseTicks: 0, floatDy: 0 });
    const depths: number[] = [];
    for (let i = 0; i < 80; i++) {
      a.steps(1);
      if (a.fishing()?.phase === FishingPhase.BITING) depths.push(a.fishing()!.floatDy);
    }
    // Two nibbles and the take of the demo script, each value belonging to its own tick.
    expect(Math.min(...depths)).toBeCloseTo(-0.14, 5);
    expect(depths.filter((dy) => dy === 0).length).toBeGreaterThan(10);
    for (let i = 1; i < depths.length; i++) expect(Math.abs(depths[i]! - depths[i - 1]!)).toBeLessThan(0.02);
  });

  it('judges a strike by its own clock: early, hooked, late; and a retrieve while biting just reels in', () => {
    const run = (strikeAfterTicks: number, request: 'strikeRequest' | 'retrieveRequest' = 'strikeRequest') => {
      const server = fresh();
      server.fishing.script.waitTicks = 1;
      const a = angler(server);
      a.cast();
      a.steps(28 + 1 + strikeAfterTicks);
      a.send({ case: request, value: {} });
      a.steps(1);
      const result = a.received.find((payload) => payload.case === 'fishingResult');
      return { phase: a.fishing()?.phase ?? null, outcome: result?.case === 'fishingResult' ? result.value.outcome : null };
    };
    expect(run(10)).toEqual({ phase: null, outcome: FishingResult_Outcome.MISS_EARLY });
    expect(run(80)).toEqual({ phase: FishingPhase.FIGHTING, outcome: null });
    expect(run(135)).toEqual({ phase: null, outcome: FishingResult_Outcome.MISS_LATE });
    expect(run(80, 'retrieveRequest')).toEqual({ phase: null, outcome: FishingResult_Outcome.RETRIEVED });
    expect(run(200).outcome).toBe(FishingResult_Outcome.BAIT_STOLEN);
  });

  it('ends a cast as RETRIEVED on a strike while the float is still in the air', () => {
    const server = fresh();
    const a = angler(server);
    a.cast();
    a.steps(5);
    a.send({ case: 'strikeRequest', value: {} });
    a.steps(1);
    const result = a.received.find((payload) => payload.case === 'fishingResult');
    expect(result?.case === 'fishingResult' && result.value.outcome).toBe(FishingResult_Outcome.RETRIEVED);
  });

  function hooked(server: FakeServer) {
    server.fishing.script.waitTicks = 1;
    server.fishing.holdAt = 'steady';
    const a = angler(server);
    a.cast();
    a.steps(28 + 1 + 80);
    a.send({ case: 'strikeRequest', value: {} });
    a.steps(2);
    expect(a.fishing()?.phase).toBe(FishingPhase.FIGHTING);
    return a;
  }

  it('remembers the reeling flag, clamps drag clicks to 5 per message, ignores a retrieve in a fight', () => {
    const server = fresh();
    const a = hooked(server);
    expect(a.fishing()).toMatchObject({ reeling: false, dragN: 16, spoolCapacityM: 50 });
    a.send({ case: 'reelInput', value: { reeling: true, dragSteps: 40 } });
    a.steps(1);
    expect(a.fishing()).toMatchObject({ reeling: true, dragN: 26 });
    a.steps(5);
    expect(a.fishing()?.reeling).toBe(true);
    a.send({ case: 'reelInput', value: { reeling: true, dragSteps: -100 } });
    a.send({ case: 'retrieveRequest', value: {} });
    a.steps(1);
    expect(a.fishing()).toMatchObject({ phase: FishingPhase.FIGHTING, dragN: 16 });
  });

  it('keeps the drag setting across casts, resets the reeling flag, and ignores ReelInput while idle', () => {
    const server = fresh();
    const a = hooked(server);
    a.send({ case: 'reelInput', value: { reeling: true, dragSteps: 3 } });
    a.steps(1);
    server.fishing.forceEnd = { outcome: FishingResult_Outcome.HOOK_LOST, speciesId: 'tilapia', weightG: 0 };
    a.steps(1);
    expect(a.fishing()).toBeNull();
    a.send({ case: 'reelInput', value: { reeling: true, dragSteps: 5 } });
    a.steps(1);
    server.fishing.holdAt = 'waiting';
    a.cast();
    a.steps(2);
    expect(a.fishing()).toMatchObject({ phase: FishingPhase.CASTING, reeling: false, dragN: 22 });
  });

  it('merges the ReelInputs of one tick: last flag wins, clicks add up and the sum is clamped; a strike is never lost behind them', () => {
    const server = fresh();
    const a = hooked(server);
    a.send({ case: 'reelInput', value: { reeling: true, dragSteps: 1 } });
    a.send({ case: 'reelInput', value: { reeling: false, dragSteps: 1 } });
    a.send({ case: 'reelInput', value: { reeling: true, dragSteps: 1 } });
    a.steps(1);
    expect(a.fishing()).toMatchObject({ reeling: true, dragN: 16 + 3 * 2 });
    for (let i = 0; i < 9; i++) a.send({ case: 'reelInput', value: { reeling: false, dragSteps: 1 } });
    a.steps(1);
    expect(a.fishing()).toMatchObject({ reeling: false, dragN: 22 + 5 * 2 });
    expect(server.fishingDropped).toBe(0);

    const waiting = fresh();
    waiting.fishing.holdAt = 'waiting';
    const b = angler(waiting);
    b.cast();
    b.steps(30);
    for (let i = 0; i < 9; i++) b.send({ case: 'reelInput', value: { reeling: false, dragSteps: 1 } });
    b.send({ case: 'strikeRequest', value: {} });
    b.steps(1);
    expect(b.fishing()).toBeNull();
    expect(b.received.some((payload) => payload.case === 'fishingResult')).toBe(true);
  });

  it('can behave like the first Phase 2 build: at most 4 fishing messages per tick, the rest dropped for good', () => {
    const server = fresh();
    server.dropExcessFishingMessages = true;
    const a = hooked(server);
    for (let i = 0; i < 9; i++) a.send({ case: 'reelInput', value: { reeling: false, dragSteps: 1 } });
    a.steps(1);
    expect(a.fishing()?.dragN).toBe(16 + 4 * 2);
    expect(server.fishingDropped).toBe(5);
    a.steps(3);
    expect(a.fishing()?.dragN).toBe(24);
  });

  it('applies a tick\u2019s messages in a fixed order: reel, then strike or retrieve, then cast', () => {
    // Idle: a cast and a strike in one tick keep the new cast.
    const idle = fresh();
    idle.fishing.holdAt = 'waiting';
    const a = angler(idle);
    a.steps(1);
    a.send({ case: 'strikeRequest', value: {} });
    a.cast();
    a.send({ case: 'strikeRequest', value: {} });
    a.steps(1);
    expect(a.fishing()).toMatchObject({ phase: FishingPhase.CASTING, phaseTicks: 1 });
    expect(a.received.some((payload) => payload.case === 'fishingResult')).toBe(false);
    // Several casts in a tick count as one: the last.
    const twice = fresh();
    const b = angler(twice);
    b.steps(1);
    b.cast(0, 0);
    b.cast(0, 1);
    b.steps(1);
    expect(b.fishing()!.floatZ).toBeCloseTo(zone.world.spawnPoints[0]!.z + 25, 4);
    expect(b.received.filter((payload) => payload.case === 'castRejected')).toHaveLength(0);
  });

  it('checks a cast in the server\u2019s order: already fishing, too soon, moving, invalid input, not water', () => {
    const server = fresh();
    server.fishing.castCooldownS = 1;
    server.fishing.holdAt = 'waiting';
    const a = angler(server);
    const reasons = () => a.received.flatMap((payload) => (payload.case === 'castRejected' ? [payload.value.reason] : []));
    a.cast();
    a.steps(30);
    // Fishing, and everything else wrong too.
    a.send({ case: 'playerMove', value: { seq: 1, dirX: 1, dirZ: 0, run: false, yaw: 0 } });
    a.cast(Number.NaN, 1);
    a.steps(1);
    a.send({ case: 'retrieveRequest', value: {} });
    a.steps(1);
    // Just ended, moving (the fake treats a fishing player's input as standing, so walk now), invalid.
    a.send({ case: 'playerMove', value: { seq: 2, dirX: 1, dirZ: 0, run: false, yaw: 0 } });
    a.steps(1);
    a.cast(Number.NaN, 1);
    a.steps(1);
    // The cooldown is over; moved on the previous tick and invalid.
    a.steps(30);
    a.send({ case: 'playerMove', value: { seq: 3, dirX: 1, dirZ: 0, run: false, yaw: 0 } });
    a.steps(1);
    a.cast(Number.NaN, 1);
    a.steps(1);
    a.steps(3);
    a.cast(Number.NaN, 1);
    a.steps(1);
    a.cast(Math.PI, 1);
    a.steps(1);
    expect(reasons()).toEqual([
      CastRejected_Reason.ALREADY_FISHING,
      CastRejected_Reason.TOO_SOON,
      CastRejected_Reason.MOVING,
      CastRejected_Reason.INVALID_INPUT,
      CastRejected_Reason.TARGET_NOT_WATER,
    ]);
  });

  it('accepts the first cast exactly one cooldown after a result: result on tick R, cast accepted on tick R + 30', () => {
    const server = fresh();
    server.fishing.castCooldownS = 1;
    server.fishing.holdAt = 'waiting';
    const a = angler(server);
    // The first cast after joining is not delayed.
    a.cast();
    a.steps(1);
    expect(a.fishing()?.phase).toBe(FishingPhase.CASTING);
    a.steps(29);
    a.send({ case: 'retrieveRequest', value: {} });
    a.steps(1);
    const resultTick = Number(server.serverTick);
    a.steps(28);
    a.cast();
    a.steps(1); // tick R + 29
    expect(a.fishing()).toBeNull();
    a.cast();
    a.steps(1); // tick R + 30
    expect(Number(server.serverTick)).toBe(resultTick + 30);
    expect(a.fishing()?.phase).toBe(FishingPhase.CASTING);
  });

  it('refuses a cast sent too soon after the previous one ended, when the cooldown rule is on', () => {
    const server = fresh();
    server.fishing.castCooldownS = 1;
    server.fishing.holdAt = 'waiting';
    const a = angler(server);
    a.cast();
    a.steps(30);
    a.send({ case: 'retrieveRequest', value: {} });
    a.steps(1);
    expect(a.fishing()).toBeNull();
    a.steps(28);
    a.cast();
    a.steps(1);
    const rejected = a.received.flatMap((payload) => (payload.case === 'castRejected' ? [payload.value.reason] : []));
    expect(rejected).toEqual([CastRejected_Reason.TOO_SOON]);
    a.cast();
    a.steps(1);
    expect(a.fishing()?.phase).toBe(FishingPhase.CASTING);
  });

  it('takes one input per tick from a fishing player without moving them, following the yaw', () => {
    const server = fresh();
    server.fishing.holdAt = 'waiting';
    const a = angler(server);
    a.cast();
    a.steps(2);
    const before = server.stateOf(1)!;
    a.send({ case: 'playerMove', value: { seq: 1, dirX: 1, dirZ: 0, run: true, yaw: 0.7 } });
    a.send({ case: 'playerMove', value: { seq: 2, dirX: 1, dirZ: 0, run: true, yaw: 0.7 } });
    a.steps(1);
    expect(server.stateOf(1)).toMatchObject({ x: before.x, z: before.z, lastInputSeq: 1, moving: false, queued: 1 });
    expect(server.stateOf(1)!.yaw).toBeCloseTo(0.7, 6);
  });

  it('holds the script where a test asks, and ends a fight on demand with what the result must carry', () => {
    const server = fresh();
    const a = hooked(server);
    a.steps(300);
    expect(a.fishing()).toMatchObject({ phase: FishingPhase.FIGHTING, tensionN: 14 });
    server.fishing.forceEnd = { outcome: FishingResult_Outcome.LINE_BREAK, breakCause: FishingResult_BreakCause.WORN, speciesId: 'grass_carp', weightG: 5000 };
    a.steps(1);
    const result = [...a.received].reverse().find((payload) => payload.case === 'fishingResult');
    expect(result?.case === 'fishingResult' && result.value).toMatchObject({
      outcome: FishingResult_Outcome.LINE_BREAK,
      breakCause: FishingResult_BreakCause.WORN,
      speciesId: 'grass_carp',
      weightG: 0,
    });
    expect(result?.case === 'fishingResult' && result.value.fightTicks).toBeGreaterThan(300);
  });

  it('gives a landed fish its weight class and sends CatchNews to its player only, after the result and before the snapshot', () => {
    const server = fresh();
    const a = hooked(server);
    const watcher = connect(server, 'Watcher');
    a.steps(1);
    const from = a.received.length;
    const watcherFrom = watcher.received.length;
    // Grass carp weighs 3 to 7 kg in game-data: 6.9 kg is past the trophy threshold (0.929 of the range).
    server.fishing.forceEnd = { outcome: FishingResult_Outcome.LANDED, speciesId: 'grass_carp', weightG: 6900 };
    a.steps(1);
    expect(a.cases(from)).toEqual(['fishingResult', 'catchNews', 'snapshot']);
    const result = a.received[from];
    expect(result?.case === 'fishingResult' && result.value.weightClass).toBe('trophy');
    const news = a.received[from + 1];
    expect(news?.case === 'catchNews' && news.value).toMatchObject({
      speciesId: 'grass_carp',
      weightG: 6900,
      personalBest: false,
      newStamps: ['first_grass_carp', 'trophy_grass_carp'],
      catchTick: server.serverTick,
    });
    // The other player sees the result with its class, never the news.
    const seen = watcher.received.slice(watcherFrom);
    expect(seen.some((payload) => payload?.case === 'fishingResult' && payload.value.weightClass === 'trophy')).toBe(true);
    expect(seen.some((payload) => payload?.case === 'catchNews')).toBe(false);
  });

  describe('surface signs', () => {
    /** How far a player sees signs: the data value the fake takes its limit from. */
    const viewM = fishingData.fishAi.signs.viewM;
    const [castNearM, castFarM] = [10, 25];
    /** Cast power that puts the float `metres` from the angler (the fake's default 10..25 m range). */
    const powerFor = (metres: number) => (metres - castNearM) / (castFarM - castNearM);
    const signsOf = (received: Payload[]) => received.flatMap((payload) => (payload.case === 'surfaceSign' ? [payload.value] : []));

    it('lets a fish be seen coming: a trail of signs closing in on the float, then the bite', () => {
      const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
      server.fishing.script.waitTicks = 20;
      const a = angler(server);
      // Near enough that the whole approach, which starts 5 m beyond the float, is within view.
      const approachFromM = server.fishing.script.approach!.fromM;
      a.cast(0, powerFor(viewM - approachFromM - 1));
      let biteAt = -1;
      for (let i = 0; i < 400 && biteAt < 0; i++) {
        a.steps(1);
        if (a.received.some((payload) => payload.case === 'biteSignal')) biteAt = i;
      }
      expect(biteAt).toBeGreaterThan(27 + 20 + 100);
      const signs = signsOf(a.received);
      const float = a.fishing()!;
      const distances = signs.map((sign) => Math.hypot(sign.x - float.floatX, sign.z - float.floatZ));
      expect(signs.length).toBeGreaterThanOrEqual(4);
      expect(signs.every((sign) => sign.kind === SurfaceSign_Kind.BUBBLES && Math.abs(sign.intensity - 0.6) < 1e-6)).toBe(true);
      // Each one nearer than the last, from 5 m down to just outside arrival.
      for (let i = 1; i < distances.length; i++) expect(distances[i]!).toBeLessThan(distances[i - 1]!);
      expect(distances[0]).toBeCloseTo(5, 3);
      expect(distances.at(-1)!).toBeGreaterThan(0.6);
      // No sign is sent with or after the bite signal by the approach.
      const order = a.cases().filter((kind) => kind === 'surfaceSign' || kind === 'biteSignal');
      expect(order.at(-1)).toBe('biteSignal');
      // Every sign carries the tick it was sent in.
      expect(signs.every((sign) => sign.tick > 0n)).toBe(true);
    });

    it('holds the fish back while a test holds the script at waiting', () => {
      const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
      server.fishing.holdAt = 'waiting';
      const a = angler(server);
      a.cast();
      a.steps(600);
      expect(signsOf(a.received)).toEqual([]);
      expect(a.fishing()?.phase).toBe(FishingPhase.WAITING);
    });

    it('leaves a strong swirl when a bite ends, and none when a cast ends without a bite', () => {
      const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
      server.fishing.script.approach = null;
      server.fishing.script.waitTicks = 5;
      const a = angler(server);
      const floatM = viewM - 5;
      a.cast(0, powerFor(floatM));
      a.steps(40);
      expect(a.fishing()?.phase).toBe(FishingPhase.BITING);
      a.send({ case: 'strikeRequest', value: {} });
      a.steps(1);
      const swirls = signsOf(a.received);
      expect(swirls).toHaveLength(1);
      expect(swirls[0]).toMatchObject({ kind: SurfaceSign_Kind.SWIRL, intensity: 1 });
      const float = server.fishing.script.spookSwirlAtM;
      expect(Math.hypot(swirls[0]!.x - zone.world.spawnPoints[0]!.x, swirls[0]!.z - (zone.world.spawnPoints[0]!.z + floatM))).toBeCloseTo(float, 3);

      const quiet = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
      quiet.fishing.holdAt = 'waiting';
      const b = angler(quiet);
      b.cast();
      b.steps(40);
      b.send({ case: 'retrieveRequest', value: {} });
      b.steps(2);
      expect(signsOf(b.received)).toEqual([]);
    });

    it('sends a sign only to players within view of it', () => {
      const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
      const near = angler(server);
      const far = angler(server);
      const first = zone.world.spawnPoints[0]!;
      const second = zone.world.spawnPoints[1]!;
      // Just inside the view of the first player; the second stands 4 m further along the bank.
      const sign = { x: first.x - 5, z: first.z + Math.sqrt((viewM - 0.1) ** 2 - 25), kind: SurfaceSign_Kind.DIMPLES, intensity: 0.6 };
      expect(Math.hypot(sign.x - first.x, sign.z - first.z)).toBeLessThan(viewM);
      expect(Math.hypot(sign.x - second.x, sign.z - second.z)).toBeGreaterThan(viewM);
      expect(server.signs.viewM).toBe(viewM);
      server.signs.pending.push(sign);
      server.step();
      expect(signsOf(near.received)).toHaveLength(1);
      expect(signsOf(far.received)).toHaveLength(0);
      expect(server.signs).toMatchObject({ delivered: 1, withheld: 1 });
      // Just out of view of both: nobody gets it.
      server.signs.pending.push({ ...sign, z: first.z + viewM + 10 });
      server.step();
      expect(signsOf(near.received)).toHaveLength(1);
    });

    it('also sends a sign near the own float on the water, even when the float is beyond view; not while it flies', () => {
      const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
      server.fishing.holdAt = 'waiting';
      const floatViewM = fishingData.fishAi.signs.floatViewM;
      expect(server.signs.floatViewM).toBe(floatViewM);
      const caster = angler(server);
      const watcher = angler(server);
      const first = zone.world.spawnPoints[0]!;
      // The longest cast the fake allows: further than viewM.
      caster.cast(0, 1);
      server.step();
      expect(caster.fishing()?.phase).toBe(FishingPhase.CASTING);
      const castM = castFarM;
      expect(castM).toBeGreaterThan(viewM);
      // 2 m beyond where the float lands: out of view of the caster, close to the float.
      const sign = { x: first.x, z: first.z + castM + 2, kind: SurfaceSign_Kind.BUBBLES, intensity: 0.6 };
      // While the float is still in the air it does not count.
      server.signs.pending.push(sign);
      server.step();
      expect(signsOf(caster.received)).toHaveLength(0);
      for (let i = 0; i < 120 && caster.fishing()?.phase !== FishingPhase.WAITING; i++) server.step();
      expect(caster.fishing()?.phase).toBe(FishingPhase.WAITING);
      const float = caster.fishing()!;
      expect(Math.hypot(float.floatX - first.x, float.floatZ - first.z)).toBeGreaterThan(viewM);
      expect(Math.hypot(sign.x - first.x, sign.z - first.z)).toBeGreaterThan(viewM);
      expect(Math.hypot(sign.x - float.floatX, sign.z - float.floatZ)).toBeLessThan(floatViewM);
      server.signs.pending.push(sign);
      server.step();
      expect(signsOf(caster.received)).toHaveLength(1);
      // The other player has no float there and is out of view: nothing.
      expect(signsOf(watcher.received)).toHaveLength(0);
      // Out of reach of both the caster and their float: nothing.
      server.signs.pending.push({ ...sign, z: float.floatZ + floatViewM + 0.5 });
      server.step();
      expect(signsOf(caster.received)).toHaveLength(1);
    });

    it('counts the own float in a fight, and at its place before the step on the tick the cast ends', () => {
      const server = fresh();
      const a = hooked(server);
      const floatViewM = fishingData.fishAi.signs.floatViewM;
      const spawn = zone.world.spawnPoints[0]!;
      const float = a.fishing()!;
      expect(Math.hypot(float.floatX - spawn.x, float.floatZ - spawn.z)).toBeGreaterThan(viewM);
      const before = signsOf(a.received).length;
      const sign = { x: float.floatX, z: float.floatZ + 1, kind: SurfaceSign_Kind.BUBBLES, intensity: 0.6 };
      expect(Math.hypot(sign.x - spawn.x, sign.z - spawn.z)).toBeGreaterThan(viewM);
      expect(Math.hypot(sign.x - float.floatX, sign.z - float.floatZ)).toBeLessThan(floatViewM);
      server.signs.pending.push(sign);
      a.steps(1);
      expect(signsOf(a.received).length).toBe(before + 1);
      // The tick the fight ends: the float still counts. The tick after: it does not.
      server.fishing.forceEnd = { outcome: FishingResult_Outcome.LINE_BREAK, breakCause: FishingResult_BreakCause.WORN, speciesId: 'grass_carp', weightG: 0 };
      server.signs.pending.push(sign);
      a.steps(1);
      expect(a.cases().filter((kind) => kind === 'fishingResult')).toHaveLength(1);
      expect(signsOf(a.received).length).toBe(before + 2);
      server.signs.pending.push(sign);
      a.steps(1);
      expect(signsOf(a.received).length).toBe(before + 2);
    });

    it('cycles through its ambient spots on a timer, and sends none unless asked', () => {
      const silent = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
      const a = angler(silent);
      a.steps(300);
      expect(signsOf(a.received)).toEqual([]);

      const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
      const spawn = zone.world.spawnPoints[0]!;
      server.signs.ambient.push(
        { x: spawn.x, z: spawn.z + 10, kind: SurfaceSign_Kind.DIMPLES, intensity: 0.6 },
        { x: spawn.x + 3, z: spawn.z + 18, kind: SurfaceSign_Kind.BUBBLES, intensity: 0.6 },
        { x: spawn.x + 300, z: spawn.z + 18, kind: SurfaceSign_Kind.SWIRL, intensity: 0.6 },
      );
      server.signs.ambientEveryTicks = 30;
      const b = angler(server);
      b.steps(30 * 6);
      const kinds = signsOf(b.received).map((sign) => sign.kind);
      // The third spot is out of view every time it comes up.
      expect(kinds).toEqual([SurfaceSign_Kind.DIMPLES, SurfaceSign_Kind.BUBBLES, SurfaceSign_Kind.DIMPLES, SurfaceSign_Kind.BUBBLES]);
      expect(server.signs.withheld).toBe(2);
    });
  });
});

describe('FakeServer on a channel (flat-channel fixture)', async () => {
  const channel = await flatChannelZone();
  const { originX, originZ } = channel.world.channel;
  /** A server whose only spawn point is (s, n) of the channel. */
  const at = (s: number, n: number) =>
    new FakeServer({
      zone: { ...channel, world: { ...channel.world, spawnPoints: [{ x: originX + s, z: originZ + n, yaw: 0 }] } },
      tickRateHz: 30,
      maxPlayers: 8,
      castDistanceM: [6, 25],
      enforcePresence: false,
    });
  function castFrom(server: FakeServer, yaw: number, power: number) {
    const received: ServerMessage['payload'][] = [];
    const connection = server.accept((frame) => received.push(fromBinary(ServerMessageSchema, frame).payload), () => {});
    const send = (payload: NonNullable<Parameters<typeof create<typeof ClientMessageSchema>>[1]>['payload']) =>
      connection.receive(toBinary(ClientMessageSchema, create(ClientMessageSchema, { payload })));
    send({ case: 'joinSession', value: { protocolVersion: ProtocolVersion.V3, zoneId: channel.id } });
    server.step();
    send({ case: 'castRequest', value: { yaw, power } });
    server.step();
    const rejected = received.find((payload) => payload.case === 'castRejected');
    if (rejected?.case === 'castRejected') return rejected.value.reason;
    const last = [...received].reverse().find((payload) => payload.case === 'snapshot');
    return last?.case === 'snapshot' ? (last.value.fishing[0]?.phase ?? null) : null;
  }

  it('joins the channel at its spawn point and can cast from there', () => {
    const server = at(73.5, -2);
    expect(castFrom(server, 0, 1)).toBe(FishingPhase.CASTING);
    expect(server.stateOf(1)).toMatchObject({ x: originX + 73.5, z: originZ - 2 });
  });

  it('refuses a cast onto the groyne, past an end of the reach or onto the bank, and takes one into open water', () => {
    // From the bank in front of the groyne (s 72..75, n 0..7): 6 m straight out lands on it.
    expect(castFrom(at(73.5, -2), 0, 0)).toBe(CastRejected_Reason.TARGET_NOT_WATER);
    // 25 m straight out lands beyond it, in the water.
    expect(castFrom(at(73.5, -2), 0, 1)).toBe(FishingPhase.CASTING);
    // From one metre inside the upstream end, 6 m up and out lands beyond the end.
    expect(castFrom(at(1, -2), -Math.PI / 4, 0)).toBe(CastRejected_Reason.TARGET_NOT_WATER);
    // Behind the player: the bank.
    expect(castFrom(at(30, -2), Math.PI, 0.5)).toBe(CastRejected_Reason.TARGET_NOT_WATER);
  });
});
