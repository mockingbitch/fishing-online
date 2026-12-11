import { fromBinary } from '@bufbuild/protobuf';
import { ClientMessageSchema } from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import { GameClient } from '../../net/gameClient';
import { FakeServer } from '../../net/testing/fakeServer';
import { SimNetwork } from '../../net/testing/simNetwork';
import { engineConfig } from '../engine/config';
import { GameLoop } from '../engine/GameLoop';
import { createRng } from '../world/rng';
import { loadZone, DEFAULT_ZONE_ID } from '../world/zone';
import { noKeys } from './inputMapping';
import { playerConfig } from './playerConfig';
import { PlayerSimulation } from './playerSimulation';

const zone = loadZone(DEFAULT_ZONE_ID);
const STEP_MS = engineConfig.fixedStepSeconds * 1000;

/**
 * The real GameLoop, PlayerSimulation and GameClient against the in-process fake
 * server, on virtual time. One frame is one fixed step.
 */
function world(options: { tickRateHz?: number; serverPhaseMs?: number } = {}) {
  const tickRateHz = options.tickRateHz ?? 30;
  const net = new SimNetwork();
  // Queue of 10 inputs with drop-oldest, like the Go server.
  const server = new FakeServer({ zone, tickRateHz, maxPlayers: 8, inputQueueCapacity: 10 });
  const client = new GameClient({
    transport: net.transportTo(server),
    zoneId: zone.id,
    joinTimeoutMs: 6000,
    snapshotTimeoutMs: 60_000,
    pingIntervalMs: 2000,
    housekeepingIntervalMs: 500,
    now: net.now,
    timers: net.timers,
  });
  const keys = noKeys();
  let cameraYaw = 0;
  const sim = new PlayerSimulation({
    client,
    zone,
    stepSeconds: engineConfig.fixedStepSeconds,
    keys,
    cameraYaw: () => cameraYaw,
  });
  const loop = new GameLoop(engineConfig.fixedStepSeconds, engineConfig.maxFrameSeconds);
  loop.register(sim);

  const tickMs = 1000 / tickRateHz;
  let nextServerTickMs = options.serverPhaseMs ?? 7;
  let maxRenderJumpM = 0;
  let lastRendered: { x: number; z: number } | null = null;

  /** Runs frames for `ms` of virtual time; the server ticks on its own clock in between. */
  const run = (ms: number, perFrame?: () => void) => {
    const frames = Math.round(ms / STEP_MS);
    for (let i = 0; i < frames; i++) {
      const frameEnd = net.nowMs + STEP_MS;
      while (nextServerTickMs <= frameEnd) {
        net.advance(nextServerTickMs - net.nowMs);
        server.step();
        nextServerTickMs += tickMs;
      }
      net.advance(frameEnd - net.nowMs);
      perFrame?.();
      loop.tick(engineConfig.fixedStepSeconds);
      if (sim.rendered.hasPosition) {
        if (lastRendered) {
          maxRenderJumpM = Math.max(maxRenderJumpM, Math.hypot(sim.rendered.x - lastRendered.x, sim.rendered.z - lastRendered.z));
        }
        lastRendered = { x: sim.rendered.x, z: sim.rendered.z };
      }
    }
  };
  const playerId = () => {
    const state = client.getView().state;
    if (state.kind !== 'joined') throw new Error(`not joined: ${state.kind}`);
    return state.playerId;
  };
  /**
   * Asserts the simulated position is exactly what the server sent for it. Call it
   * with no key held: idle inputs are still in flight (one per tick, always), but
   * replaying them does not move the player.
   */
  const expectConverged = () => {
    const authoritative = server.stateOf(playerId())!;
    const simulated = sim.simulated!;
    expect(simulated.x).toBe(Math.fround(authoritative.x));
    expect(simulated.z).toBe(Math.fround(authoritative.z));
  };
  return {
    net,
    server,
    client,
    sim,
    keys,
    run,
    playerId,
    expectConverged,
    setCameraYaw: (yaw: number) => (cameraYaw = yaw),
    maxRenderJump: () => maxRenderJumpM,
    resetRenderJump: () => (maxRenderJumpM = 0),
  };
}

describe('PlayerSimulation against the fake server', () => {
  it('does not move before the join and takes its position from Welcome', () => {
    const w = world();
    w.keys.forward = true;
    expect(w.sim.rendered.hasPosition).toBe(false);
    w.client.connect();
    w.run(100);
    const spawn = zone.world.spawnPoints[0]!;
    expect(w.sim.rendered.hasPosition).toBe(true);
    expect(w.server.stateOf(w.playerId())!.x).toBe(spawn.x);
  });

  it('sends exactly one input per server tick, numbered from 1 without gaps', () => {
    const w = world();
    w.client.connect();
    w.run(100);
    const before = w.net.sentByClient.length;
    w.run(2000);
    const moves = w.net.sentByClient
      .slice(before)
      .map((frame) => fromBinary(ClientMessageSchema, frame).payload)
      .filter((payload) => payload.case === 'playerMove');
    expect(moves.length).toBe(60);
    const all = w.net.sentByClient
      .map((frame) => fromBinary(ClientMessageSchema, frame).payload)
      .flatMap((payload) => (payload.case === 'playerMove' ? [payload.value.seq] : []));
    expect(all).toEqual(all.map((_, i) => i + 1));
  });

  it('walks the expected distance and ends exactly on the server position', () => {
    const w = world();
    w.client.connect();
    w.run(200);
    const start = { ...w.sim.simulated! };
    w.keys.forward = true;
    w.run(2000);
    w.keys.forward = false;
    w.run(500);
    const moved = Math.hypot(w.sim.simulated!.x - start.x, w.sim.simulated!.z - start.z);
    expect(moved).toBeCloseTo(zone.movement.walkSpeedMs * 2, 1);
    w.expectConverged();
    expect(w.sim.correctionCount).toBe(0);
    // The diagnostic counters account for the distance exactly: every moving input
    // was applied, each for one tick.
    expect(w.sim.movingInputsSent).toBe(60);
    expect(w.sim.movingInputsAcked).toBe(60);
    expect(w.client.inputsDiscardedByServer).toBe(0);
    const authoritative = w.server.stateOf(w.playerId())!;
    expect(Math.hypot(authoritative.x - start.x, authoritative.z - start.z)).toBeCloseTo((60 * zone.movement.walkSpeedMs) / 30, 9);
  });

  it('predicts without visible corrections under latency and jitter', () => {
    const w = world({ serverPhaseMs: 13 });
    const rng = createRng(7);
    w.net.uplinkDelayMs = () => 60 + rng() * 80;
    w.net.downlinkDelayMs = () => 60 + rng() * 80;
    w.client.connect();
    w.run(500);
    let maxPending = 0;
    // Walk a path that turns, runs, and slides along the shoreline.
    const legs: Array<[number, Partial<typeof w.keys>, number]> = [
      [1500, { forward: true }, 0],
      [1500, { forward: true, run: true }, 0.4],
      [1200, { right: true, run: true }, 0.4],
      [1500, { forward: true, left: true }, -1.1],
      [800, {}, 2],
      [2000, { back: true, run: true }, 2],
    ];
    for (const [ms, held, yaw] of legs) {
      Object.assign(w.keys, noKeys(), held);
      w.setCameraYaw(yaw);
      w.run(ms, () => (maxPending = Math.max(maxPending, w.sim.pendingInputs)));
    }
    Object.assign(w.keys, noKeys());
    w.run(1000);
    // Same rule on both sides: the only differences are float32 rounding of the snapshots.
    expect(w.sim.correctionCount).toBe(0);
    expect(maxPending).toBeGreaterThan(6); // ~270 ms round trip at 30 Hz
    expect(maxPending).toBeLessThan(playerConfig.maxPendingSeconds * 30);
    w.expectConverged();
    const applied = w.server.appliedSeqs.get(w.playerId())!;
    expect(applied).toEqual(applied.map((_, i) => i + 1));
  });

  it('survives a window of lost snapshots while walking', () => {
    const w = world();
    w.net.uplinkDelayMs = () => 40;
    w.net.downlinkDelayMs = () => 40;
    w.client.connect();
    w.run(300);
    w.keys.forward = true;
    w.run(500);
    w.net.dropDownlink = true;
    w.run(1000);
    expect(w.sim.pendingInputs).toBeGreaterThan(25);
    w.net.dropDownlink = false;
    w.run(500);
    expect(w.sim.pendingInputs).toBeLessThan(6);
    w.keys.forward = false;
    w.run(500);
    w.expectConverged();
    expect(w.sim.correctionCount).toBe(0);
  });

  it('stops moving when the server stops acknowledging, never exceeds the buffer bound, and recovers', () => {
    const w = world();
    w.client.connect();
    w.run(300);
    w.keys.right = true;
    w.run(300);
    w.server.muteSnapshots = true;
    const capacity = playerConfig.maxPendingSeconds * 30;
    let maxPending = 0;
    w.run(4000, () => (maxPending = Math.max(maxPending, w.sim.pendingInputs)));
    expect(maxPending).toBe(capacity);
    expect(w.sim.stalledTicks).toBeGreaterThan(30);
    // Standing still: the simulated position no longer changes although the key is held.
    const stuck = { ...w.sim.simulated! };
    w.run(500);
    expect(w.sim.simulated).toEqual(stuck);
    expect(w.sim.rendered.speedMs).toBe(0);

    w.server.muteSnapshots = false;
    w.run(1000);
    expect(w.sim.pendingInputs).toBeLessThan(5);
    w.keys.right = false;
    w.run(500);
    w.expectConverged();
  });

  it('adopts a position the server forces, and hides the jump in the rendered position only', () => {
    const w = world();
    w.net.uplinkDelayMs = () => 50;
    w.net.downlinkDelayMs = () => 50;
    w.client.connect();
    w.run(300);
    w.keys.forward = true;
    w.run(700);
    w.resetRenderJump();
    // For one tick the server applies a different rule: it pushes the player 0.6 m sideways.
    const predictedBefore = { ...w.sim.simulated! };
    w.server.overrideNextStep = (state) => ({ ...state, x: state.x + 0.6 });
    w.run(260);
    expect(w.sim.correctionCount).toBe(1);
    expect(w.sim.lastCorrectionM).toBeCloseTo(0.6, 2);
    // The simulation took the whole correction at once (walking forward does not change x)...
    expect(w.sim.simulated!.x - predictedBefore.x).toBeCloseTo(0.6, 5);
    // ...but no frame moved the drawn character by more than a fraction of it.
    const walkPerFrame = zone.movement.walkSpeedMs * engineConfig.fixedStepSeconds;
    expect(w.maxRenderJump()).toBeLessThan(walkPerFrame + 0.15);
    w.run(1000);
    expect(w.sim.smoothingOffsetM).toBe(0);
    w.keys.forward = false;
    w.run(500);
    w.expectConverged();
  });

  it('converges when the server ignores an input the client predicted', () => {
    const w = world();
    w.net.downlinkDelayMs = () => 80;
    w.client.connect();
    w.run(300);
    w.keys.forward = true;
    w.keys.run = true;
    w.run(400);
    w.server.overrideNextStep = (state) => ({ ...state, moving: false, running: false });
    w.run(800);
    w.keys.forward = false;
    w.run(500);
    expect(w.sim.correctionCount).toBe(1);
    expect(w.sim.lastCorrectionM).toBeCloseTo(zone.movement.runSpeedMs / 30, 3);
    w.expectConverged();
  });

  it('converges exactly after the server trims a backlog, and keeps sending one input per tick meanwhile', () => {
    const w = world();
    w.net.downlinkDelayMs = () => 40;
    w.client.connect();
    w.run(300);
    w.keys.forward = true;
    w.run(300);
    // The uplink stalls for 0.7 s, then delivers 21 inputs at once: the queue overflows
    // (the newest 10 stay), and stays far above the server's target depth of 2.
    let stalledUntil = w.net.nowMs + 700;
    w.net.uplinkDelayMs = () => Math.max(0, stalledUntil - w.net.nowMs);
    w.run(700);
    stalledUntil = 0;
    const sentBefore = w.net.sentByClient.length;
    w.run(1000);
    expect(w.server.droppedInputs).toBeGreaterThan(5);
    // After 15 ticks above target the server discards the oldest inputs itself.
    expect(w.server.drainedInputs).toBeGreaterThanOrEqual(6);
    // The client can see that from the acknowledgements alone.
    expect(w.client.inputsDiscardedByServer).toBe(w.server.droppedInputs + w.server.drainedInputs);
    expect(w.server.stateOf(w.playerId())!.queued).toBeLessThanOrEqual(2);
    const applied = w.server.appliedSeqs.get(w.playerId())!;
    expect(applied.some((seq, i) => i > 0 && seq > applied[i - 1]! + 1)).toBe(true);
    // Discarded inputs were predicted but never applied: the client is pulled back.
    expect(w.sim.correctionCount).toBeGreaterThan(0);
    // The client did not withhold anything to help: still exactly one PlayerMove per tick.
    const moves = w.net.sentByClient
      .slice(sentBefore)
      .filter((frame) => fromBinary(ClientMessageSchema, frame).payload.case === 'playerMove');
    expect(moves.length).toBe(30);
    expect(w.sim.pendingInputs).toBeLessThan(7);
    w.keys.forward = false;
    w.run(600);
    w.expectConverged();
    // Once trimmed, the queue stays trimmed.
    const drained = w.server.drainedInputs;
    w.run(2000);
    expect(w.server.drainedInputs).toBe(drained);
  });

  it('is left alone by the server while it sends steadily over a jittery link', () => {
    const w = world({ serverPhaseMs: 5 });
    const rng = createRng(21);
    // +-15 ms around 80 ms: less than one tick of jitter, as on an ordinary connection.
    w.net.uplinkDelayMs = () => 65 + rng() * 30;
    w.net.downlinkDelayMs = () => 65 + rng() * 30;
    w.client.connect();
    w.run(500);
    w.keys.forward = true;
    w.keys.run = true;
    w.setCameraYaw(Math.PI);
    w.run(2500);
    w.setCameraYaw(Math.PI / 2);
    w.run(2500);
    w.keys.forward = false;
    w.run(800);
    expect(w.server.drainedInputs).toBe(0);
    expect(w.server.droppedInputs).toBe(0);
    expect(w.sim.correctionCount).toBe(0);
    const applied = w.server.appliedSeqs.get(w.playerId())!;
    expect(applied).toEqual(applied.map((_, i) => i + 1));
    w.expectConverged();
  });

  it.each([20, 25, 60])('stays in step with a %i Hz server', (tickRateHz) => {
    const w = world({ tickRateHz });
    w.net.downlinkDelayMs = () => 30;
    w.client.connect();
    w.run(300);
    const start = { ...w.sim.simulated! };
    w.keys.forward = true;
    w.run(2000);
    w.keys.forward = false;
    w.run(500);
    expect(Math.hypot(w.sim.simulated!.x - start.x, w.sim.simulated!.z - start.z)).toBeCloseTo(zone.movement.walkSpeedMs * 2, 0);
    expect(w.sim.correctionCount).toBe(0);
    expect(w.sim.pendingInputs).toBeLessThan(playerConfig.maxPendingSeconds * tickRateHz);
    w.expectConverged();
  });

  it('interpolates the drawn position between ticks', () => {
    const w = world();
    w.client.connect();
    w.run(200);
    w.keys.right = true;
    w.run(500);
    w.resetRenderJump();
    w.run(500);
    // 30 Hz simulation drawn at 60 Hz: every frame moves, by half a tick's distance.
    const perFrame = zone.movement.walkSpeedMs * engineConfig.fixedStepSeconds;
    expect(w.maxRenderJump()).toBeLessThan(perFrame * 1.05);
    expect(w.maxRenderJump()).toBeGreaterThan(perFrame * 0.95);
  });

  it('returns to the last server-confirmed position when the connection is lost, and starts over on the next join', () => {
    const w = world();
    w.net.uplinkDelayMs = () => 120;
    w.net.downlinkDelayMs = () => 120;
    w.client.connect();
    w.run(600);
    w.keys.forward = true;
    w.run(800);
    // Several predicted inputs are still unconfirmed: the prediction is ahead of the server.
    expect(w.sim.pendingInputs).toBeGreaterThan(5);
    expect(Math.abs(w.sim.simulated!.z - w.client.serverSelf!.state.z)).toBeGreaterThan(0.2);
    w.resetRenderJump();
    // Latency, so that several predicted inputs are unconfirmed when the connection goes.
    const confirmed = { ...w.client.serverSelf!.state };
    w.client.leave();
    w.run(1500);
    expect(w.sim.simulated).toMatchObject({ x: confirmed.x, z: confirmed.z });
    expect(w.sim.pendingInputs).toBe(0);
    expect(w.sim.rendered.speedMs).toBe(0);
    // The drawn character has eased onto the confirmed position.
    expect(w.sim.smoothingOffsetM).toBe(0);
    expect(w.sim.rendered.x).toBe(confirmed.x);
    expect(w.sim.rendered.z).toBe(confirmed.z);
    // ...without a visible jump: no frame moved it by more than a few centimetres.
    expect(w.maxRenderJump()).toBeLessThan(0.08);

    w.keys.forward = false;
    w.client.connect();
    w.run(300);
    const seqs = w.net.sentByClient
      .map((frame) => fromBinary(ClientMessageSchema, frame).payload)
      .flatMap((payload) => (payload.case === 'playerMove' ? [payload.value.seq] : []));
    // Numbering restarts at 1 on the new connection.
    expect(seqs.lastIndexOf(1)).toBeGreaterThan(10);
    w.run(300);
    w.expectConverged();
  });
});
