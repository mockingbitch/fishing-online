import { fromBinary } from '@bufbuild/protobuf';
import { CastRejected_Reason, ClientMessageSchema, FishingPhase, FishingResult_BreakCause, FishingResult_Outcome } from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import { GameClient } from '../../net/gameClient';
import { demoScript } from '../../net/testing/fakeFishing';
import { FakeServer, type FakeAccount } from '../../net/testing/fakeServer';
import { SimNetwork } from '../../net/testing/simNetwork';
import { engineConfig } from '../engine/config';
import { GameLoop } from '../engine/GameLoop';
import { noKeys } from '../player/inputMapping';
import { PlayerSimulation } from '../player/playerSimulation';
import { loadZone, DEFAULT_ZONE_ID } from '../world/zone';
import { Reconnector } from '../../net/reconnect';
import { sessionTiming } from '../../net/sessionTiming';
import { reelTurning } from '../remote/remoteFishing';
import { fishingConfig } from './fishingConfig';
import { fightHint } from './hudModel';
import { createIntents, pushIntent } from './fishingInput';
import { FishingSession } from './fishingSession';
import { loadDefaultGear } from './gear';

const zone = loadZone(DEFAULT_ZONE_ID);
const gear = loadDefaultGear();
const STEP_MS = engineConfig.fixedStepSeconds * 1000;
const P = FishingPhase;
/** How long after a cast ended the primary button stays dead: the server's cooldown from game-data plus the client's margin. */
const COOLDOWN_MS = (gear.castCooldownSeconds + fishingConfig.input.castCooldownMarginSeconds) * 1000;

/**
 * The real GameLoop, FishingSession, PlayerSimulation and GameClient against the
 * in-process fake server with its scripted fishing, on virtual time. One frame is one fixed step.
 */
function world(options: { latencyMs?: number; server?: FakeServer; net?: SimNetwork; snapshotTimeoutMs?: number; noStillGuard?: boolean; enforcePresence?: boolean; account?: FakeAccount } = {}) {
  const tickRateHz = 30;
  const net = options.net ?? new SimNetwork();
  const server = options.server ?? new FakeServer({ zone, tickRateHz, maxPlayers: 8, enforcePresence: options.enforcePresence ?? true });
  const latency = options.latencyMs ?? 0;
  net.uplinkDelayMs = () => latency;
  net.downlinkDelayMs = () => latency;
  const client = new GameClient({
    transport: net.transportTo(server, 0, options.account),
    zoneId: zone.id,
    joinTimeoutMs: 6000,
    snapshotTimeoutMs: options.snapshotTimeoutMs ?? 60_000,
    pingIntervalMs: 2000,
    housekeepingIntervalMs: 500,
    now: net.now,
    timers: net.timers,
  });
  const keys = noKeys();
  const intents = createIntents();
  let cameraYaw = 0;
  let stillInputs: () => number = () => Number.POSITIVE_INFINITY;
  const session = new FishingSession({
    client,
    intents,
    gear,
    stillInputsAcknowledged: options.noStillGuard ? undefined : () => stillInputs(),
    cameraYaw: () => cameraYaw,
    movementKeysHeld: () => keys.forward || keys.back || keys.left || keys.right,
    now: net.now,
  });
  const sim = new PlayerSimulation({
    client,
    zone,
    stepSeconds: engineConfig.fixedStepSeconds,
    keys,
    cameraYaw: () => cameraYaw,
    fishing: session,
  });
  stillInputs = () => sim.stillInputsAcknowledged;
  const loop = new GameLoop(engineConfig.fixedStepSeconds, engineConfig.maxFrameSeconds);
  loop.register(session);
  loop.register(sim);

  const tickMs = 1000 / tickRateHz;
  let nextServerTickMs = 7;
  const cueLog: string[] = [];
  /** One frame of this client without moving time: for a second client on the same clock. */
  const frameOnly = () => {
    loop.tick(engineConfig.fixedStepSeconds);
    cueLog.push(...session.frame.cues);
  };
  /**
   * One slow rendered frame of `frameMs`: the loop runs several fixed steps in it, and
   * everything they send leaves at the same instant. `perStep` runs before each fixed step.
   */
  const slowFrame = (frameMs: number, perStep?: () => void) => {
    const frameEnd = net.nowMs + frameMs;
    while (!options.server && nextServerTickMs <= frameEnd) {
      net.advance(nextServerTickMs - net.nowMs);
      server.step();
      nextServerTickMs += tickMs;
    }
    net.advance(frameEnd - net.nowMs);
    const unregister = perStep ? loop.register({ fixedUpdate: perStep }) : null;
    loop.tick(frameMs / 1000);
    unregister?.();
    cueLog.push(...session.frame.cues);
  };
  const run = (ms: number, perFrame?: () => void) => {
    const frames = Math.round(ms / STEP_MS);
    for (let i = 0; i < frames; i++) {
      const frameEnd = net.nowMs + STEP_MS;
      // With a shared server the first world to run a frame ticks it.
      while (!options.server && nextServerTickMs <= frameEnd) {
        net.advance(nextServerTickMs - net.nowMs);
        server.step();
        nextServerTickMs += tickMs;
      }
      net.advance(frameEnd - net.nowMs);
      frameOnly();
      perFrame?.();
    }
  };
  /** Time passes for the server and the network, but this page runs no frame: a hidden tab (no requestAnimationFrame; timers still run). */
  const idle = (ms: number) => {
    const end = net.nowMs + ms;
    while (!options.server && nextServerTickMs <= end) {
      net.advance(nextServerTickMs - net.nowMs);
      server.step();
      nextServerTickMs += tickMs;
    }
    net.advance(end - net.nowMs);
  };
  const runUntil = (done: () => boolean, maxMs = 30_000) => {
    let waited = 0;
    while (!done()) {
      run(STEP_MS);
      waited += STEP_MS;
      if (waited > maxMs) throw new Error(`condition not reached in ${maxMs} ms (status ${session.view.status}, phase ${session.view.phase})`);
    }
  };
  const payloads = (from = 0) => net.sentByClient.slice(from).map((frame) => fromBinary(ClientMessageSchema, frame).payload);
  /** Fishing requests the client sent, as short strings. */
  const fishingSent = (from = 0) =>
    payloads(from).flatMap((payload) => {
      switch (payload.case) {
        case 'castRequest':
          return [`cast yaw=${payload.value.yaw} power=${payload.value.power.toFixed(3)}`];
        case 'strikeRequest':
          return ['strike'];
        case 'retrieveRequest':
          return ['retrieve'];
        case 'reelInput':
          return [`reel ${payload.value.reeling ? 'on' : 'off'} ${payload.value.dragSteps}`];
        default:
          return [];
      }
    });
  const moves = (from = 0) => payloads(from).flatMap((payload) => (payload.case === 'playerMove' ? [payload.value] : []));
  const playerId = () => {
    const state = client.getView().state;
    if (state.kind !== 'joined') throw new Error(`not joined: ${state.kind}`);
    return state.playerId;
  };
  const press = (source: 'mouse' | 'space') => {
    if (source === 'mouse') intents.mouseDown = true;
    else intents.spaceDown = true;
    intents.events.push(source === 'mouse' ? 'mouse-down' : 'space-down');
  };
  const release = (source: 'mouse' | 'space') => {
    if (source === 'mouse') intents.mouseDown = false;
    else intents.spaceDown = false;
    intents.events.push(source === 'mouse' ? 'mouse-click' : 'space-up');
  };
  /** Holds the button for `holdMs`, then releases: a cast when idle. */
  const cast = (holdMs = 300, source: 'mouse' | 'space' = 'mouse') => {
    press(source);
    run(holdMs);
    release(source);
    run(STEP_MS);
  };
  const join = () => {
    client.connect();
    run(200 + latency * 2);
    playerId();
  };
  return {
    net, server, client, session, sim, keys, intents, run, idle, runUntil, frameOnly, slowFrame, payloads, fishingSent, moves, playerId, press, release, cast, join, cueLog,
    frame: session.frame,
    view: session.view,
    setCameraYaw: (yaw: number) => (cameraYaw = yaw),
    sentCount: () => net.sentByClient.length,
  };
}

/** Joined, cast out and waiting on the water. */
function waiting(options: Parameters<typeof world>[0] = {}) {
  const w = world(options);
  w.server.fishing.holdAt = 'waiting';
  w.join();
  w.cast();
  w.runUntil(() => w.view.phase === P.WAITING);
  return w;
}

/** Hooked: in the first stage of the scripted fight, held there. */
function fighting(options: Parameters<typeof world>[0] = {}) {
  const w = waiting(options);
  w.server.fishing.holdAt = 'biting';
  w.runUntil(() => w.view.phase === P.BITING);
  w.run(2500);
  w.server.fishing.holdAt = 'steady';
  w.intents.events.push('space-down', 'space-up');
  w.runUntil(() => w.view.phase === P.FIGHTING);
  w.run(200);
  return w;
}

describe('FishingSession: casting', () => {
  it('holding winds the cast up and releasing sends exactly one CastRequest, towards where the camera looks', () => {
    const w = world();
    w.join();
    w.setCameraYaw(0.3);
    const before = w.sentCount();
    w.press('mouse');
    w.run(550);
    expect(w.frame.charging).toBe(true);
    expect(w.frame.castPower).toBeCloseTo(0.55 / fishingConfig.input.castChargeSeconds, 1);
    expect(w.fishingSent(before)).toEqual([]);
    w.release('mouse');
    w.run(STEP_MS);
    const sent = w.fishingSent(before);
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatch(new RegExp(`^cast yaw=${Math.fround(0.3)} power=0\\.5[0-9]+$`));
    expect(w.view.status).toBe('cast-pending');
    expect(w.cueLog).toContain('cast-swing');
    w.runUntil(() => w.view.status === 'fishing');
    expect(w.fishingSent(before)).toHaveLength(1);
    expect(w.cueLog).toContain('cast');
  });

  it('power stops at 1 however long the button is held, and Space casts as well', () => {
    const w = world();
    w.join();
    const before = w.sentCount();
    w.cast(4000, 'space');
    expect(w.fishingSent(before)).toEqual([`cast yaw=0 power=1.000`]);
  });

  it('does not show a wind-up, or turn the character, for a press shorter than the grace time', () => {
    const w = world();
    w.join();
    w.setCameraYaw(1);
    w.press('mouse');
    w.run(fishingConfig.input.chargeShowAfterSeconds * 1000 - 2 * STEP_MS);
    expect(w.frame.charging).toBe(false);
    expect(w.session.facingYaw).toBeNull();
    w.run(4 * STEP_MS);
    expect(w.frame.charging).toBe(true);
    expect(w.session.facingYaw).toBeCloseTo(1, 9);
  });

  it('a press that turns into a camera drag casts nothing', () => {
    const w = world();
    w.join();
    const before = w.sentCount();
    w.press('mouse');
    w.run(400);
    w.intents.events.push('mouse-drag');
    w.run(STEP_MS);
    expect(w.frame.charging).toBe(false);
    w.intents.mouseDown = false;
    w.intents.events.push('mouse-up');
    w.run(500);
    expect(w.fishingSent(before)).toEqual([]);
    expect(w.view.status).toBe('idle');
    expect(w.session.movementLocked).toBe(false);
  });

  it('does not wind up while a movement key is held: the same button orbits the camera on the move', () => {
    const w = world();
    w.join();
    const before = w.sentCount();
    w.keys.back = true;
    w.cast(500);
    expect(w.frame.charging).toBe(false);
    expect(w.fishingSent(before)).toEqual([]);
    expect(w.moves(before).some((move) => move.dirZ !== 0)).toBe(true);
  });

  it('an interrupted press casts nothing', () => {
    const w = world();
    w.join();
    const before = w.sentCount();
    w.press('space');
    w.run(300);
    w.intents.spaceDown = false;
    w.intents.events.push('space-cancel');
    w.run(300);
    expect(w.fishingSent(before)).toEqual([]);
  });

  it('cannot cast before the join or while already fishing', () => {
    const w = world();
    w.cast();
    expect(w.fishingSent()).toEqual([]);
    w.join();
    w.server.fishing.holdAt = 'waiting';
    const before = w.sentCount();
    w.cast();
    w.runUntil(() => w.view.phase === P.WAITING);
    // Holding and releasing again now is a strike attempt, never a second cast.
    w.cast(600);
    expect(w.fishingSent(before).filter((line) => line.startsWith('cast'))).toHaveLength(1);
  });

  it('follows the flight from the server state and reports the landing', () => {
    const w = world();
    w.server.fishing.holdAt = 'waiting';
    w.join();
    w.cast(1100);
    const progress: number[] = [];
    w.runUntil(() => {
      if (w.view.phase === P.CASTING) progress.push(w.frame.castProgress);
      return w.view.phase === P.WAITING;
    });
    expect(progress.length).toBeGreaterThan(20);
    for (let i = 1; i < progress.length; i++) expect(progress[i]!).toBeGreaterThanOrEqual(progress[i - 1]!);
    expect(progress.at(-1)).toBeGreaterThan(0.9);
    w.run(100);
    expect(w.cueLog.filter((cue) => cue === 'landing')).toHaveLength(1);
    // The float is where the server put it: 25 m out at full power, straight ahead.
    const spawn = zone.world.spawnPoints[0]!;
    expect(w.frame.floatX).toBeCloseTo(spawn.x, 4);
    expect(w.frame.floatZ).toBeCloseTo(spawn.z + 25, 4);
  });
});

describe('FishingSession: rejected and unanswered casts', () => {
  for (const reason of [CastRejected_Reason.MOVING, CastRejected_Reason.TARGET_NOT_WATER, CastRejected_Reason.ALREADY_FISHING, CastRejected_Reason.INVALID_INPUT, CastRejected_Reason.UNSPECIFIED]) {
    it(`shows why the server refused the cast (reason ${reason}) and lets the player move again`, () => {
      const w = world({ latencyMs: 60 });
      w.join();
      w.server.fishing.rejectNextCast = reason;
      w.cast();
      expect(w.session.movementLocked).toBe(true);
      w.runUntil(() => w.view.status === 'idle');
      w.run(STEP_MS);
      expect(w.frame.notice).toEqual({ kind: 'rejected', reason });
      expect(w.session.movementLocked).toBe(false);
      w.run(fishingConfig.hud.noticeSeconds * 1000 + 100);
      expect(w.frame.notice).toBeNull();
    });
  }

  it('is really refused by the fake when the float would land on the shore', () => {
    const w = world();
    w.join();
    w.setCameraYaw(Math.PI); // away from the lake
    w.cast(1000);
    w.runUntil(() => w.view.status === 'idle');
    expect(w.view.notice).toEqual({ kind: 'rejected', reason: CastRejected_Reason.TARGET_NOT_WATER });
  });

  it('never sends a cast with a direction that is not a number', () => {
    const w = world();
    w.join();
    w.setCameraYaw(Number.NaN);
    w.cast(300);
    expect(w.fishingSent()).toEqual([]);
    expect(w.session.movementLocked).toBe(false);
  });

  it('gives up after a few seconds when the server does not answer at all', () => {
    const w = world();
    w.server.fishing.ignoreCasts = true;
    w.join();
    w.cast();
    w.run(fishingConfig.input.castAckTimeoutSeconds * 1000 - 200);
    expect(w.session.movementLocked).toBe(true);
    w.run(400);
    expect(w.view.status).toBe('idle');
    expect(w.frame.notice).toEqual({ kind: 'timeout' });
    expect(w.session.movementLocked).toBe(false);
  });
});

describe('FishingSession: striking and retrieving', () => {
  it('sends one StrikeRequest for a Space press and one for a clean click', () => {
    const w = waiting();
    const before = w.sentCount();
    w.intents.events.push('space-down');
    w.run(STEP_MS);
    expect(w.fishingSent(before)).toEqual(['strike']);
    expect(w.cueLog).toContain('strike');
    w.runUntil(() => w.view.status === 'idle');
    expect(w.view.result?.outcome).toBe(FishingResult_Outcome.RETRIEVED);

    const again = waiting();
    const from = again.sentCount();
    again.press('mouse');
    again.run(80);
    again.release('mouse');
    again.run(STEP_MS);
    expect(again.fishingSent(from)).toEqual(['strike']);
  });

  it('does not strike when the press became a camera drag', () => {
    const w = waiting();
    const before = w.sentCount();
    w.press('mouse');
    w.run(100);
    w.intents.events.push('mouse-drag');
    w.run(300);
    w.intents.mouseDown = false;
    w.intents.events.push('mouse-up');
    w.run(300);
    expect(w.fishingSent(before)).toEqual([]);
    expect(w.view.phase).toBe(P.WAITING);
  });

  it('does not repeat a strike faster than the repeat time', () => {
    // 300 ms each way: the server's reaction to the first strike is not back yet.
    const w = waiting({ latencyMs: 300 });
    const before = w.sentCount();
    // Ten presses in a third of a second.
    for (let i = 0; i < 10; i++) {
      w.intents.events.push('space-down', 'space-up');
      w.run(2 * STEP_MS);
    }
    expect(w.fishingSent(before)).toEqual(['strike']);
  });

  it('does not throw the next cast with the presses that follow a result', () => {
    const w = waiting();
    const before = w.sentCount();
    // The player mashes Space: the first press strikes (and ends the cast), the rest must not cast.
    for (let i = 0; i < 20; i++) {
      w.intents.events.push('space-down', 'space-up');
      w.run(2 * STEP_MS);
    }
    expect(w.fishingSent(before)).toEqual(['strike']);
    expect(w.view.result?.outcome).toBe(FishingResult_Outcome.RETRIEVED);
    // A deliberate press a moment later casts again.
    w.run(COOLDOWN_MS);
    w.cast(300, 'space');
    expect(w.fishingSent(before).filter((line) => line.startsWith('cast'))).toHaveLength(1);
  });

  it('sends a strike alone: a drag change made in the same step waits for the next one', () => {
    // With 200 ms each way the cast is still on when the next step comes round.
    const w = waiting({ latencyMs: 200 });
    const before = w.sentCount();
    w.intents.dragSteps += 3;
    w.intents.events.push('space-down');
    w.run(STEP_MS);
    expect(w.fishingSent(before)).toEqual(['strike']);
    w.run(4 * STEP_MS);
    expect(w.fishingSent(before)).toEqual(['strike', 'reel off 3']);
    expect(w.server.fishingDropped).toBe(0);
  });

  it('waits out the server\u2019s cast cooldown from game-data, so a quick second cast is not refused as too soon', () => {
    expect(gear.castCooldownSeconds).toBe(1);
    for (const latencyMs of [0, 120]) {
      const w = waiting({ latencyMs });
      w.server.fishing.castCooldownS = gear.castCooldownSeconds;
      const before = w.sentCount();
      w.intents.events.push('retrieve');
      w.runUntil(() => w.view.status === 'idle');
      // The player goes straight for the next cast: presses during the cooldown do nothing...
      w.cast(200);
      w.cast(200);
      expect(w.fishingSent(before).filter((line) => line.startsWith('cast'))).toEqual([]);
      // ...and one after it is accepted.
      w.run(COOLDOWN_MS);
      w.cast(300);
      w.runUntil(() => w.view.status === 'fishing');
      expect(w.view.notice).toBeNull();
      expect(w.server.fishingReceived.filter((message) => message.case === 'castRequest')).toHaveLength(2);
    }
  });

  it('counts the cooldown on the wall clock: at 3 frames per second a press after it still casts', () => {
    // A 400 ms frame simulates only 250 ms (the loop's clamp). Counted in simulated time the
    // cooldown would still be running long after the server's is over, and the press would be lost.
    const w = waiting();
    w.server.fishing.castCooldownS = gear.castCooldownSeconds;
    w.intents.events.push('retrieve');
    w.runUntil(() => w.view.status === 'idle');
    for (let i = 0; i < 3; i++) w.slowFrame(400);
    w.intents.events.push('space-down');
    w.slowFrame(400);
    w.intents.events.push('space-up');
    for (let i = 0; i < 6 && w.view.status !== 'fishing'; i++) w.slowFrame(400);
    expect(w.view.status).toBe('fishing');
    expect(w.view.notice).toBeNull();
    expect(w.server.fishingReceived.filter((message) => message.case === 'castRequest')).toHaveLength(2);
  });

  it('explains a TOO_SOON rejection should one arrive anyway', () => {
    const w = world();
    w.join();
    w.server.fishing.rejectNextCast = CastRejected_Reason.TOO_SOON;
    w.cast();
    w.runUntil(() => w.view.status === 'idle');
    expect(w.view.notice).toEqual({ kind: 'rejected', reason: CastRejected_Reason.TOO_SOON });
    expect(w.session.movementLocked).toBe(false);
  });

  it('R, or the button, reels in while waiting and is not sent during a fight or when idle', () => {
    const w = waiting();
    const before = w.sentCount();
    w.session.requestRetrieve();
    w.run(STEP_MS);
    expect(w.fishingSent(before)).toEqual(['retrieve']);
    w.runUntil(() => w.view.status === 'idle');
    expect(w.view.result?.outcome).toBe(FishingResult_Outcome.RETRIEVED);
    w.intents.events.push('retrieve');
    w.run(500);
    expect(w.fishingSent(before)).toEqual(['retrieve']);

    const f = fighting();
    const from = f.sentCount();
    f.intents.events.push('retrieve');
    f.run(500);
    expect(f.fishingSent(from)).toEqual([]);
  });

  it('a strike inside the window hooks the fish; the session only relays what the server decided', () => {
    for (const [afterMs, outcome] of [[400, FishingResult_Outcome.MISS_EARLY], [6000, FishingResult_Outcome.BAIT_STOLEN]] as const) {
      const w = waiting();
      w.server.fishing.holdAt = null;
      w.runUntil(() => w.view.phase === P.BITING);
      w.run(afterMs);
      w.intents.events.push('space-down', 'space-up');
      w.runUntil(() => w.view.status === 'idle');
      expect(w.view.result?.outcome).toBe(outcome);
      expect(w.cueLog).toContain(outcome === FishingResult_Outcome.MISS_EARLY ? 'miss' : 'bait-stolen');
    }
    const hooked = fighting();
    expect(hooked.cueLog).toContain('hook-set');
  });
});

describe('FishingSession: the fight', () => {
  it('sends ReelInput only when the held state changes', () => {
    const w = fighting();
    const before = w.sentCount();
    w.run(1000);
    expect(w.fishingSent(before)).toEqual([]);
    w.intents.mouseDown = true;
    w.run(2000);
    expect(w.fishingSent(before)).toEqual(['reel on 0']);
    expect(w.frame.reeling).toBe(true);
    w.intents.mouseDown = false;
    w.run(2000);
    expect(w.fishingSent(before)).toEqual(['reel on 0', 'reel off 0']);
    expect(w.frame.reeling).toBe(false);
    // Space reels too.
    w.intents.spaceDown = true;
    w.run(500);
    expect(w.fishingSent(before).at(-1)).toBe('reel on 0');
  });

  it('sends its reel state again when the server believes something else for more than a few ticks', () => {
    for (const latencyMs of [0, 100]) {
      const w = fighting({ latencyMs });
      w.intents.mouseDown = true;
      w.run(1000);
      const before = w.sentCount();
      expect(w.frame.reeling).toBe(true);
      // The server loses it (a dropped input, a restarted fight state): it believes "not reeling".
      w.server.forceReeling(w.playerId(), false);
      w.run(250);
      // Not yet: a few ticks of disagreement are normal while a message is on its way.
      expect(w.fishingSent(before)).toEqual([]);
      w.run(600 + 2 * latencyMs);
      expect(w.fishingSent(before)).toEqual(['reel on 0']);
      expect(w.frame.reeling).toBe(true);
      // Agreement again: nothing more is sent, however long the button is held.
      w.run(3000);
      expect(w.fishingSent(before)).toEqual(['reel on 0']);
      // The other way round: released, but the server thinks the reel is turning.
      w.intents.mouseDown = false;
      w.run(1000);
      const released = w.sentCount();
      w.server.forceReeling(w.playerId(), true);
      w.run(1000 + 2 * latencyMs);
      expect(w.fishingSent(released)).toEqual(['reel off 0']);
      expect(w.frame.reeling).toBe(false);
    }
  });

  it('does not resend while its own change is still on its way, even on a slow connection', () => {
    // 300 ms each way: the server's flag lags every change by 0.6 s, longer than the resync time.
    const w = fighting({ latencyMs: 300 });
    const before = w.sentCount();
    w.intents.mouseDown = true;
    w.run(3000);
    w.intents.mouseDown = false;
    w.run(3000);
    const sent = w.fishingSent(before);
    // The changes themselves, plus at most one repeat of each; never a stream of them.
    expect(sent.filter((line) => line === 'reel on 0').length).toBeLessThanOrEqual(2);
    expect(sent.filter((line) => line === 'reel off 0').length).toBeLessThanOrEqual(2);
    expect(w.frame.reeling).toBe(false);
  });

  it('keeps reeling when the held button wanders: in a fight a drag is still a hold', () => {
    const w = fighting();
    const before = w.sentCount();
    w.press('mouse');
    w.run(300);
    w.intents.events.push('mouse-drag');
    w.run(1000);
    expect(w.fishingSent(before)).toEqual(['reel on 0']);
  });

  it('adds drag clicks up: a burst of wheel events becomes a few messages, and the server moves the drag', () => {
    const w = fighting();
    expect(w.intents.wheelAdjustsDrag).toBe(true);
    const before = w.sentCount();
    const startDrag = w.frame.dragN;
    // 6 clicks arriving as 6 separate events within 100 ms.
    for (let i = 0; i < 6; i++) {
      w.intents.dragSteps += 1;
      w.run(STEP_MS);
    }
    w.run(1000);
    const sent = w.fishingSent(before);
    expect(sent.length).toBeLessThanOrEqual(3);
    const total = sent.reduce((sum, line) => sum + Number(line.split(' ')[2]), 0);
    expect(total).toBe(6);
    expect(w.frame.dragN).toBeCloseTo(startDrag + 6 * gear.dragStepN, 4);
  });

  it('stays far below the 60 messages per second limit however wild the input', () => {
    const w = fighting();
    const before = w.sentCount();
    const seconds = 10;
    let i = 0;
    w.run(seconds * 1000, () => {
      // Every frame: the button flips, the wheel spins, keys are mashed.
      w.intents.mouseDown = i++ % 2 === 0;
      w.intents.dragSteps += i % 3 === 0 ? 5 : -4;
      w.intents.events.push('space-down', 'space-up', 'retrieve');
    });
    const all = w.payloads(before);
    const fishing = w.fishingSent(before).length;
    expect(fishing).toBeLessThanOrEqual(seconds * 10 + 1);
    // One standing-still input per tick, at most 10 reel inputs and a ping every 2 s: about 40 of the 60 allowed.
    expect(w.moves(before).length).toBe(seconds * 30);
    expect(w.moves(before).every((move) => move.dirX === 0 && move.dirZ === 0)).toBe(true);
    expect(all.length / seconds).toBeLessThanOrEqual(41);
    // The server's own limit (4 fishing messages per tick) was never reached.
    expect(w.server.fishingDropped).toBe(0);
    // In no single second either.
    const strikes = w.fishingSent(before).filter((line) => line === 'strike' || line === 'retrieve');
    expect(strikes).toEqual([]);
  });

  it('at 4 frames per second still sends at most one ReelInput per frame, and never one next to a strike', () => {
    // A 250 ms frame runs 15 fixed steps; whatever they send arrives in one server tick.
    const w = fighting();
    w.server.dropExcessFishingMessages = true;
    let step = 0;
    for (let frame = 0; frame < 40; frame++) {
      const before = w.sentCount();
      w.slowFrame(250, () => {
        // The button flips and the knob turns on every single step.
        w.intents.mouseDown = step++ % 2 === 0;
        w.intents.dragSteps += 2;
      });
      expect(w.fishingSent(before).length).toBeLessThanOrEqual(1);
    }
    expect(w.server.fishingDropped).toBe(0);

    const waitingWorld = waiting({ latencyMs: 200 });
    const before = waitingWorld.sentCount();
    let first = true;
    waitingWorld.slowFrame(250, () => {
      waitingWorld.intents.dragSteps += 3;
      if (first) waitingWorld.intents.events.push('space-down');
      first = false;
    });
    // The strike went alone in that frame; the drag change follows in the next one.
    expect(waitingWorld.fishingSent(before)).toEqual(['strike']);
    waitingWorld.slowFrame(250);
    expect(waitingWorld.fishingSent(before).slice(0, 2)).toEqual(['strike', 'reel off 4']);
  });

  it('interpolates the gauge between two server states instead of stepping', () => {
    const w = fighting();
    w.server.fishing.holdAt = 'near-break';
    const seen: number[] = [];
    w.run(1500, () => seen.push(w.frame.tensionN));
    const distinct = new Set(seen.map((value) => value.toFixed(4))).size;
    // 45 server ticks in 1.5 s; 90 frames. More distinct values than ticks means in-between values were drawn.
    expect(distinct).toBeGreaterThan(60);
    for (let k = 1; k < seen.length; k++) expect(seen[k]!).toBeGreaterThanOrEqual(seen[k - 1]! - 1e-6);
    expect(w.frame.strain).toBeGreaterThan(0);
    expect(w.frame.strain).toBeLessThanOrEqual(2);
  });

  it('plays the whole scripted fight to a landed fish, with a thrash on the way', () => {
    const w = fighting();
    w.server.fishing.holdAt = null;
    w.intents.mouseDown = true;
    const flags = { wearing: false, exhausted: false, thrashing: false, slack: false, spool: false };
    w.runUntil(() => {
      flags.wearing ||= w.frame.wearing;
      flags.exhausted ||= w.frame.exhausted;
      flags.thrashing ||= w.frame.thrashing;
      flags.slack ||= w.frame.status === 'fishing' && w.frame.tensionN > 0 && w.frame.tensionN < gear.slackTensionN;
      flags.spool ||= w.frame.lineOutM > 0.85 * gear.spoolCapacityM;
      return w.view.status === 'idle';
    }, 60_000);
    expect(flags).toEqual({ wearing: true, exhausted: true, thrashing: true, slack: true, spool: true });
    w.run(STEP_MS);
    expect(w.frame.result).toMatchObject({ outcome: FishingResult_Outcome.LANDED, speciesId: 'common_carp', weightG: 2350 });
    expect(w.cueLog.filter((cue) => cue === 'thrash')).toHaveLength(1);
    expect(w.cueLog.at(-1)).toBe('landed');
    expect(w.intents.wheelAdjustsDrag).toBe(false);
    // The result goes away when the player starts the next cast, or by itself after a while.
    w.intents.mouseDown = false;
    w.run(COOLDOWN_MS + 50);
    expect(w.frame.result).not.toBeNull();
    w.press('mouse');
    w.run(300);
    expect(w.frame.result).toBeNull();
  });

  it('relays every other way a fight can end', () => {
    const ends = [
      { outcome: FishingResult_Outcome.LINE_BREAK, breakCause: FishingResult_BreakCause.OVERLOAD, cue: 'line-break' },
      { outcome: FishingResult_Outcome.LINE_BREAK, breakCause: FishingResult_BreakCause.WORN, cue: 'line-break' },
      { outcome: FishingResult_Outcome.LINE_BREAK, breakCause: FishingResult_BreakCause.SPOOL, cue: 'line-break' },
      { outcome: FishingResult_Outcome.HOOK_LOST, breakCause: undefined, cue: 'hook-lost' },
    ];
    for (const end of ends) {
      const w = fighting();
      w.server.fishing.forceEnd = { outcome: end.outcome, breakCause: end.breakCause, speciesId: 'grass_carp', weightG: 4000 };
      w.runUntil(() => w.view.status === 'idle');
      expect(w.view.result).toMatchObject({
        outcome: end.outcome,
        speciesId: 'grass_carp',
        weightG: 0,
        breakCause: end.breakCause ?? FishingResult_BreakCause.UNSPECIFIED,
      });
      w.run(STEP_MS);
      expect(w.cueLog.at(-1)).toBe(end.cue);
    }
  });

  it('shows the result whichever side of the snapshot the server sends it on', () => {
    for (const before of [true, false]) {
      const w = fighting({ latencyMs: 40 });
      w.server.resultBeforeSnapshot = before;
      w.server.fishing.forceEnd = { outcome: FishingResult_Outcome.HOOK_LOST, speciesId: 'tilapia', weightG: 0 };
      w.runUntil(() => w.view.status === 'idle');
      w.run(300);
      expect(w.view.status).toBe('idle');
      expect(w.frame.result?.outcome).toBe(FishingResult_Outcome.HOOK_LOST);
      expect(w.view.resultSerial).toBe(1);
    }
  });
});

describe('FishingSession: movement lock', () => {
  const walkedZ = (w: ReturnType<typeof world>) => w.server.stateOf(w.playerId())!.z;

  it('asks for no movement from the cast until the server says idle again, with latency, and walks on afterwards', () => {
    const w = world({ latencyMs: 80 });
    w.server.fishing.holdAt = 'waiting';
    w.join();
    // Walk away from the water first: movement works.
    w.keys.back = true;
    w.run(1000);
    w.keys.back = false;
    w.run(600);
    const z0 = walkedZ(w);
    expect(z0).toBeLessThan(zone.world.spawnPoints[0]!.z - 1);

    // Wind up: still one input per tick, standing, facing the cast.
    w.setCameraYaw(0.2);
    w.press('mouse');
    w.run(200);
    const chargeFrom = w.sentCount();
    w.keys.forward = true; // from here on the player leans on W the whole time
    w.run(600);
    const whileCharging = w.moves(chargeFrom);
    expect(whileCharging.length).toBeGreaterThan(8);
    for (const move of whileCharging) expect([move.dirX, move.dirZ, move.yaw]).toEqual([0, 0, Math.fround(0.2)]);

    w.release('mouse');
    w.run(STEP_MS);
    expect(w.session.movementLocked).toBe(true);
    const lockedFrom = w.sentCount();
    w.runUntil(() => w.view.phase === P.WAITING);
    w.run(2000);
    // Although W is held, every input since the cast asks for no movement and faces the cast:
    // the server keeps taking one per tick from a fishing player.
    const locked = w.moves(lockedFrom);
    expect(locked.length).toBeGreaterThan(60);
    for (const move of locked) expect([move.dirX, move.dirZ, move.run, move.yaw]).toEqual([0, 0, false, Math.fround(0.2)]);
    expect(w.sim.lockedTicks).toBeGreaterThan(60);
    expect(walkedZ(w)).toBe(z0);
    expect(w.sim.rendered.yaw).toBe(Math.fround(0.2));
    expect(w.sim.simulated!.z).toBe(Math.fround(walkedZ(w)));
    // The server acknowledges them, so the buffer of unconfirmed inputs stays short.
    expect(w.sim.pendingInputs).toBeLessThan(12);
    expect(w.sim.stalledTicks).toBe(0);

    // Reel in. The lock holds until the server's answer arrives, then W works again.
    w.intents.events.push('retrieve');
    w.run(STEP_MS);
    expect(w.session.movementLocked).toBe(true);
    w.runUntil(() => w.view.status === 'idle');
    const corrections = w.sim.correctionCount;
    const releasedFrom = w.sentCount();
    w.run(1500);
    expect(w.session.movementLocked).toBe(false);
    const after = w.moves(releasedFrom);
    expect(after.length).toBeGreaterThan(40);
    expect(after.every((move) => move.dirX !== 0 || move.dirZ !== 0)).toBe(true);
    expect(walkedZ(w)).toBeGreaterThan(z0 + 1);
    // Sequence numbers carried on without a gap, and nothing had to be corrected.
    const seqs = w.moves().map((move) => move.seq);
    for (let i = 1; i < seqs.length; i++) expect(seqs[i]).toBe(seqs[i - 1]! + 1);
    expect(w.sim.correctionCount).toBe(corrections);
    w.keys.forward = false;
    w.run(800);
    expect(w.sim.simulated!.z).toBe(Math.fround(walkedZ(w)));
  });

  it('releases the lock when the cast is rejected, with latency', () => {
    const w = world({ latencyMs: 120 });
    w.join();
    w.server.fishing.rejectNextCast = CastRejected_Reason.MOVING;
    const z0 = walkedZ(w);
    w.cast(200);
    w.keys.back = true;
    const lockedFrom = w.sentCount();
    expect(w.session.movementLocked).toBe(true);
    // The rejection takes a round trip; no directional input is sent while it is in flight.
    w.run(200);
    expect(w.session.movementLocked).toBe(true);
    expect(w.moves(lockedFrom).every((move) => move.dirX === 0 && move.dirZ === 0)).toBe(true);
    w.runUntil(() => !w.session.movementLocked);
    expect(w.view.notice).toEqual({ kind: 'rejected', reason: CastRejected_Reason.MOVING });
    w.run(1500);
    expect(w.moves(lockedFrom).filter((move) => move.dirZ !== 0).length).toBeGreaterThan(30);
    expect(walkedZ(w)).toBeLessThan(z0 - 1);
    w.keys.back = false;
    w.run(800);
    expect(w.sim.simulated!.z).toBe(Math.fround(walkedZ(w)));
  });

  it('holds a cast released right after walking until the server will take it, instead of getting it refused', () => {
    for (const latencyMs of [0, 30, 150]) {
      const w = world({ latencyMs });
      w.join();
      w.keys.back = true;
      w.run(500);
      // Let go of the key and click in the same frame.
      w.keys.back = false;
      const from = w.sentCount();
      w.intents.events.push('mouse-down', 'mouse-click');
      w.run(STEP_MS);
      // Not sent yet, but the press is not lost: the rod swings and the player is held in place.
      expect(w.fishingSent(from)).toEqual([]);
      expect(w.session.movementLocked).toBe(true);
      expect(w.cueLog).toContain('cast-swing');
      w.runUntil(() => w.view.status === 'fishing');
      expect(w.view.notice).toBeNull();
      // Exactly one request, behind at least `castStillInputs` standing-still inputs.
      const sent = w.payloads(from);
      const castAt = sent.findIndex((payload) => payload.case === 'castRequest');
      const still = sent.slice(0, castAt).filter((payload) => payload.case === 'playerMove' && payload.value.dirX === 0 && payload.value.dirZ === 0);
      expect(still.length).toBeGreaterThanOrEqual(fishingConfig.input.castStillInputs);
      expect(w.server.fishingReceived.some((message) => message.case === 'castRequest')).toBe(true);
      expect(w.fishingSent(from).filter((line) => line.startsWith('cast'))).toHaveLength(1);
      expect(w.server.fishingReceived.filter((message) => message.case === 'castRequest')).toHaveLength(1);
    }
  });

  it('at 4 frames per second, a tap right after walking is still accepted: the cast waits for the server to have stood still', () => {
    // What the real server did to the first version of this rule (scripts/fishing-real.mjs,
    // "walktap"): a slow frame sends its inputs in one burst, the server applies one per tick,
    // and a cast sent after "4 still inputs" arrived while directional ones were still queued.
    for (const latencyMs of [0, 60]) {
      const w = world({ latencyMs });
      w.join();
      w.keys.back = true;
      for (let i = 0; i < 6; i++) w.slowFrame(250);
      // The key goes up and Space is tapped between two frames.
      w.keys.back = false;
      w.intents.events.push('space-down', 'space-up');
      for (let i = 0; i < 12 && w.view.status !== 'fishing'; i++) w.slowFrame(250);
      expect(w.view.notice).toBeNull();
      expect(w.view.status).toBe('fishing');
      expect(w.server.fishingReceived.filter((message) => message.case === 'castRequest')).toHaveLength(1);
    }
  });

  it('without that wait the fake really refuses the same cast as MOVING', () => {
    const w = world({ latencyMs: 30, noStillGuard: true });
    w.join();
    w.keys.back = true;
    w.run(500);
    w.keys.back = false;
    w.intents.events.push('mouse-down', 'mouse-click');
    w.run(STEP_MS);
    w.runUntil(() => w.view.status === 'idle');
    expect(w.view.notice).toEqual({ kind: 'rejected', reason: CastRejected_Reason.MOVING });
  });

  it('a cast from standing still is sent in the step the button is released', () => {
    const w = world();
    w.join();
    w.run(500);
    const from = w.sentCount();
    w.press('mouse');
    w.run(300);
    w.release('mouse');
    w.run(STEP_MS);
    expect(w.fishingSent(from)).toHaveLength(1);
  });
});

describe('FishingSession: cast power is the real time held, whatever the frame rate', () => {
  const FULL_MS = fishingConfig.input.castChargeSeconds * 1000;
  const castPowers = (w: ReturnType<typeof world>) => w.server.fishingReceived.filter((message) => message.case === 'castRequest').map((message) => message.power);

  /** Joined and standing still long enough for a cast to go out in the step it is released. */
  const ready = () => {
    const w = world();
    w.join();
    w.run(500);
    return w;
  };

  it('a press and its release read in the same step, 400 ms apart, cast with 400 ms of power', () => {
    const w = ready();
    const t = w.net.nowMs;
    pushIntent(w.intents, 'mouse-down', t + 100);
    pushIntent(w.intents, 'mouse-click', t + 500);
    // One frame of 1.67 FPS: both events are read in its first fixed step.
    w.slowFrame(600);
    const expected = Math.fround(Math.min(1, 400 / FULL_MS));
    expect(expected).toBeGreaterThan(0.3);
    expect(w.fishingSent()).toContain(`cast yaw=0 power=${expected.toFixed(3)}`);
    for (let i = 0; i < 4; i++) w.slowFrame(400);
    expect(castPowers(w)).toEqual([expected]);
  });

  it('the same press and release with Space', () => {
    const w = ready();
    const t = w.net.nowMs;
    pushIntent(w.intents, 'space-down', t + 50);
    pushIntent(w.intents, 'space-up', t + 450);
    w.slowFrame(500);
    for (let i = 0; i < 4; i++) w.slowFrame(400);
    expect(castPowers(w)).toEqual([Math.fround(400 / FULL_MS)]);
  });

  it('a hold longer than castChargeSeconds read in one step is capped at 1', () => {
    const w = ready();
    const t = w.net.nowMs;
    pushIntent(w.intents, 'mouse-down', t + 10);
    pushIntent(w.intents, 'mouse-click', t + 10 + FULL_MS + 700);
    w.slowFrame(FULL_MS + 800);
    for (let i = 0; i < 4; i++) w.slowFrame(400);
    expect(castPowers(w)).toEqual([1]);
  });

  it('a 1000 ms hold across 400 ms frames (each clamped to 250 ms of simulation) casts with 1000 ms of power, and the bar follows real time', () => {
    const w = ready();
    const t = w.net.nowMs;
    pushIntent(w.intents, 'mouse-down', t + 50);
    w.intents.mouseDown = true;
    w.slowFrame(400);
    expect(w.frame.charging).toBe(true);
    expect(w.frame.castPower).toBeCloseTo(350 / FULL_MS, 6);
    w.slowFrame(400);
    // Counted in fixed steps this would be 500 ms; the hold is 750 ms.
    expect(w.frame.castPower).toBeCloseTo(750 / FULL_MS, 6);
    w.intents.mouseDown = false;
    pushIntent(w.intents, 'mouse-click', t + 1050);
    w.slowFrame(400);
    for (let i = 0; i < 4; i++) w.slowFrame(400);
    expect(castPowers(w)).toEqual([Math.fround(Math.min(1, 1000 / FULL_MS))]);
  });

  it('events without a time count from when they are read: a press read in one frame and released in a later one still casts', () => {
    const w = ready();
    w.press('mouse');
    w.slowFrame(400);
    w.slowFrame(400);
    w.release('mouse');
    w.slowFrame(400);
    for (let i = 0; i < 4; i++) w.slowFrame(400);
    // Read at the end of the first frame, released at the end of the third: 800 ms.
    expect(castPowers(w)).toEqual([Math.fround(Math.min(1, 800 / FULL_MS))]);
  });

  it('a press that became a camera drag, or was interrupted, casts nothing even when everything is read in one step', () => {
    for (const events of [
      ['mouse-down', 'mouse-drag', 'mouse-up'],
      ['mouse-down', 'mouse-cancel'],
      ['space-down', 'space-cancel'],
    ] as const) {
      const w = ready();
      const t = w.net.nowMs;
      events.forEach((event, i) => pushIntent(w.intents, event, t + 100 + 300 * i));
      w.slowFrame(1000);
      for (let i = 0; i < 4; i++) w.slowFrame(400);
      expect(castPowers(w)).toEqual([]);
      expect(w.fishingSent().filter((line) => line.startsWith('cast'))).toEqual([]);
      expect(w.view.status).toBe('idle');
    }
  });

  it('refuses a timed press during the cast cooldown and while a movement key is held', () => {
    const w = waiting();
    w.server.fishing.castCooldownS = gear.castCooldownSeconds;
    w.intents.events.push('retrieve');
    w.runUntil(() => w.view.status === 'idle');
    const t = w.net.nowMs;
    pushIntent(w.intents, 'mouse-down', t + 10);
    pushIntent(w.intents, 'mouse-click', t + 400);
    w.slowFrame(450);
    expect(castPowers(w)).toHaveLength(1);
    w.run(COOLDOWN_MS);
    w.keys.back = true;
    const t2 = w.net.nowMs;
    pushIntent(w.intents, 'space-down', t2 + 10);
    pushIntent(w.intents, 'space-up', t2 + 400);
    w.slowFrame(450);
    w.keys.back = false;
    w.run(500);
    expect(castPowers(w)).toHaveLength(1);
    expect(w.view.status).toBe('idle');
  });

  it('a timed tap right after walking is held until the server will take it, with its real power', () => {
    const w = world();
    w.join();
    w.keys.back = true;
    w.run(500);
    w.keys.back = false;
    const t = w.net.nowMs;
    pushIntent(w.intents, 'mouse-down', t + 5);
    pushIntent(w.intents, 'mouse-click', t + 305);
    w.slowFrame(310);
    expect(w.session.movementLocked).toBe(true);
    w.runUntil(() => w.view.status === 'fishing');
    expect(w.view.notice).toBeNull();
    expect(castPowers(w)).toEqual([Math.fround(300 / FULL_MS)]);
  });
});

describe('FishingSession: the float and the server clock', () => {
  it('draws the float from the pose in each server state, one tick behind, and makes a plip on each dip', () => {
    const latencyMs = 60;
    const w = waiting({ latencyMs });
    const script = demoScript();
    script.waitTicks = 15;
    w.server.fishing.script = script;
    w.server.fishing.holdAt = null;
    const drawn: number[] = [];
    let deepestFromServer = 0;
    let sawMarker = false;
    w.runUntil(() => {
      if (w.view.phase === P.BITING) {
        drawn.push(w.frame.floatPose.dy);
        deepestFromServer = Math.min(deepestFromServer, w.view.current?.floatDy ?? 0);
        sawMarker ||= w.view.bite !== null;
      }
      return w.view.status === 'idle';
    });
    expect(sawMarker).toBe(true);
    // The scripted bite: two nibbles of 4 and 5 cm, then the float goes 14 cm under.
    expect(deepestFromServer).toBeCloseTo(-0.14, 5);
    // Never drawn deeper than the server reported, and it got all the way down.
    expect(Math.min(...drawn)).toBeGreaterThanOrEqual(deepestFromServer - 1e-9);
    expect(Math.min(...drawn)).toBeCloseTo(-0.14, 3);
    // Two frames per tick: in-between depths were drawn, without jumps.
    expect(new Set(drawn.map((dy) => dy.toFixed(5))).size).toBeGreaterThan(40);
    for (let i = 1; i < drawn.length; i++) expect(Math.abs(drawn[i]! - drawn[i - 1]!)).toBeLessThan(0.03);
    expect(w.cueLog.filter((cue) => cue === 'plip')).toHaveLength(3);
    expect(w.view.result?.outcome).toBe(FishingResult_Outcome.BAIT_STOLEN);
    w.run(STEP_MS);
    expect(w.frame.floatPose).toEqual({ dy: 0, dx: 0, tilt: 0 });
  });

  it('passes sideways drift and tilt through, and shows nothing of the pose outside WAITING and BITING', () => {
    const w = waiting();
    w.server.fishing.holdAt = 'biting';
    w.runUntil(() => w.view.phase === P.BITING);
    w.run(4000);
    // Held in the middle of the take: under water, pulled to the side, leaning.
    expect(w.frame.floatPose.dy).toBeCloseTo(-0.14, 4);
    expect(w.frame.floatPose.dx).toBeGreaterThan(0.3);
    expect(w.frame.floatPose.tilt).toBeCloseTo(0.2, 4);
    w.server.fishing.holdAt = 'steady';
    w.intents.events.push('space-down', 'space-up');
    w.runUntil(() => w.view.phase === P.FIGHTING);
    w.run(100);
    expect(w.frame.floatPose).toEqual({ dy: 0, dx: 0, tilt: 0 });
  });

  it('ignores bite signals and results of other players', () => {
    const net = new SimNetwork();
    const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
    const me = world({ net, server });
    const other = world({ net, server });
    let nextTickMs = 7;
    const run = (ms: number) => {
      const end = net.nowMs + ms;
      while (net.nowMs < end) {
        while (nextTickMs <= net.nowMs + STEP_MS) {
          net.advance(Math.max(0, nextTickMs - net.nowMs));
          server.step();
          nextTickMs += 1000 / 30;
        }
        me.run(STEP_MS);
        other.frameOnly();
      }
    };
    me.client.connect();
    other.client.connect();
    run(300);
    const script = demoScript();
    script.waitTicks = 10;
    script.approach = null;
    server.fishing.script = script;
    other.intents.events.push('mouse-down');
    run(300);
    other.intents.events.push('mouse-click');
    run(8000);
    expect(server.fishingReceived.some((message) => message.case === 'castRequest' && message.playerId === other.playerId())).toBe(true);
    expect(other.view.result?.outcome).toBe(FishingResult_Outcome.BAIT_STOLEN);
    expect(me.view.status).toBe('idle');
    expect(me.view.bite).toBeNull();
    expect(me.view.result).toBeNull();
    expect(me.cueLog).toEqual([]);
    expect(me.frame.floatPose).toEqual({ dy: 0, dx: 0, tilt: 0 });
    expect(me.session.movementLocked).toBe(false);
  });
});

describe('FishingSession: losing the connection', () => {
  it('cleans up when the server goes silent in the middle of a fight', () => {
    const w = fighting({ snapshotTimeoutMs: 2000 });
    w.intents.mouseDown = true;
    w.run(300);
    expect(w.frame.tensionN).toBeGreaterThan(0);
    w.server.muteSnapshots = true;
    w.runUntil(() => w.client.getView().state.kind === 'disconnected');
    w.run(2 * STEP_MS);
    expect(w.frame).toMatchObject({ connected: false, status: 'idle', phase: P.UNSPECIFIED, tensionN: 0, strain: 0, reeling: false, result: null, notice: null });
    expect(w.session.movementLocked).toBe(false);
    expect(w.intents.wheelAdjustsDrag).toBe(false);
    expect(w.frame.cues).toEqual([]);
    // Nothing is sent into the void.
    const before = w.sentCount();
    w.intents.events.push('space-down', 'retrieve');
    w.intents.dragSteps = 5;
    w.run(1000);
    expect(w.sentCount()).toBe(before);
  });

  it('cleans up when the game leaves the session (fatal error) and starts clean after a new join', () => {
    const w = fighting();
    w.client.leave();
    w.run(2 * STEP_MS);
    expect(w.frame.status).toBe('idle');
    expect(w.frame.connected).toBe(false);
    w.server.fishing.holdAt = 'waiting';
    w.join();
    expect(w.frame.connected).toBe(true);
    expect(w.view.status).toBe('idle');
    // Server ticks went on; the new session casts and is acknowledged.
    w.cast();
    w.runUntil(() => w.view.phase === P.WAITING);
  });

  it('takes fishing off the frame in the first frame after a lost connection, however slow that frame is', () => {
    const w = waiting({ snapshotTimeoutMs: 1000 });
    w.server.muteSnapshots = true;
    // No frame runs while the connection is lost: the page is starved (2 FPS on software WebGL).
    for (let i = 0; i < 100 && w.client.getView().state.kind !== 'disconnected'; i++) {
      w.net.advance(50);
      w.server.step();
    }
    expect(w.client.getView().state.kind).toBe('disconnected');
    expect(w.frame.status).toBe('fishing'); // nothing has run since: the frame still shows the last one
    w.slowFrame(435);
    expect(w.frame.connected).toBe(false);
    expect(w.frame.status).toBe('idle');
    expect(w.session.movementLocked).toBe(false);
  });

  it('a press made while offline does not cast the moment the session starts', () => {
    const w = world();
    w.intents.events.push('mouse-down', 'mouse-click', 'space-down', 'space-up');
    w.intents.dragSteps = 4;
    w.run(100);
    w.join();
    w.run(500);
    expect(w.fishingSent()).toEqual([]);
  });

  it('dispose detaches from the connection', () => {
    const w = fighting();
    w.session.dispose();
    expect(w.client.onFishing).toBeNull();
    expect(w.view.status).toBe('idle');
  });
});

describe('FishingSession: hidden tab and resume', () => {
  it('lets go of the reel the moment the tab hides, inside the rate limit, and the server stops reeling', () => {
    const w = fighting();
    const before = w.sentCount();
    w.intents.mouseDown = true;
    w.run(STEP_MS);
    expect(w.fishingSent(before)).toEqual(['reel on 0']);
    // Within reelMinIntervalSeconds of that message: the release still leaves at once, with no frame run.
    w.session.setHidden(true);
    expect(w.fishingSent(before)).toEqual(['reel on 0', 'reel off 0']);
    expect(w.intents.mouseDown).toBe(false);
    w.run(300);
    expect(w.server.fishingPhaseOf(w.playerId())).toBe(P.FIGHTING);
    expect(w.frame.reeling).toBe(false);
    // Hidden, a held button does not reel; nothing more is sent.
    w.intents.mouseDown = true;
    w.run(500);
    expect(w.fishingSent(before)).toEqual(['reel on 0', 'reel off 0']);
    // Visible again, holding reels again.
    w.session.setHidden(false);
    w.run(300);
    expect(w.fishingSent(before).at(-1)).toBe('reel on 0');
  });

  it('sends nothing when the tab hides while not connected', () => {
    const w = world();
    w.session.setHidden(true);
    expect(w.sentCount()).toBe(0);
  });

  it('resumes a held seat in the middle of a fight: the fight stood still, no hook-set is replayed, and it goes on', () => {
    const w = fighting({ enforcePresence: true, account: { userId: 'u-1', displayName: 'Me' }, snapshotTimeoutMs: 2000 });
    const id = w.playerId();
    w.intents.mouseDown = true;
    w.run(300);
    // The link from the server dies; the client times out and closes its end; the server holds the seat.
    w.net.dropDownlink = true;
    w.runUntil(() => w.client.getView().state.kind === 'disconnected');
    w.net.dropDownlink = false;
    w.intents.mouseDown = false;
    w.run(1000);
    expect(w.server.seatOf('u-1')).toMatchObject({ playerId: id, connected: false, lost: true });
    expect(w.server.fishingPhaseOf(id)).toBe(P.FIGHTING);
    expect(w.frame.status).toBe('idle');
    w.cueLog.length = 0;
    w.client.connect({ noTakeover: true });
    w.run(300);
    expect(w.client.getView().state).toMatchObject({ kind: 'joined', playerId: id });
    expect(w.view.status).toBe('fishing');
    expect(w.view.phase).toBe(P.FIGHTING);
    expect(w.cueLog).not.toContain('hook-set');
    expect(w.cueLog).not.toContain('cast');
    // The fight goes on and still ends the way the server decides.
    w.server.fishing.holdAt = null;
    w.runUntil(() => w.view.result !== null, 60_000);
    expect(w.view.result?.outcome).toBe(FishingResult_Outcome.LANDED);
    expect(w.cueLog).toContain('landed');
  });
});

// The Phase 4 server's presence rules (design section 7), which the fake applies by default.
describe('FishingSession: presence rules of the server', () => {
  it('a fight without PlayerMove freezes: reel speed 0, nothing drawn turning though the button is held; it goes on afterwards', () => {
    const w = fighting();
    const id = w.playerId();
    w.intents.mouseDown = true;
    w.run(400);
    expect(w.frame.reelSpeedMs).toBeGreaterThan(0);
    expect(reelTurning(w.frame)).toBe(true);
    // Nothing from this page reaches the server for a second: no PlayerMove, so the fight stands still.
    w.net.dropUplink = true;
    // The last PlayerMove arrived just now; after presentLeaseS without another the fight is frozen.
    w.run(sessionTiming.presentLeaseS * 1000 + 200);
    const frozen = w.server.anglerOf(id)!;
    w.run(700);
    expect(w.server.anglerOf(id)).toEqual(frozen);
    expect(w.server.anglerOf(id)?.reeling).toBe(true); // the server still knows the player wants to reel
    expect(w.intents.mouseDown).toBe(true);
    expect(w.frame.reeling).toBe(true);
    expect(w.frame.reelSpeedMs).toBe(0);
    expect(w.frame.slipSpeedMs).toBe(0);
    expect(w.frame.wearing).toBe(false);
    expect(reelTurning(w.frame)).toBe(false);
    expect(fightHint(w.frame, gear)).not.toBe('heavy');
    expect(w.frame.phase).toBe(P.FIGHTING);
    // Inputs flow again: the fight runs on from where it stood.
    w.net.dropUplink = false;
    w.run(500);
    expect(w.server.anglerOf(id)!.fightTicks).toBeGreaterThan(frozen.fightTicks);
    expect(reelTurning(w.frame)).toBe(true);
  });

  it('a tab hidden for 30 s in a fight: the reel is let go, the fight freezes, the seat is kept (away, not lost); shown again, it goes on to the end', () => {
    const w = fighting();
    const id = w.playerId();
    w.intents.mouseDown = true;
    w.run(400);
    const before = w.sentCount();
    w.session.setHidden(true);
    expect(w.fishingSent(before)).toEqual(['reel off 0']);
    w.idle(500);
    const frozen = w.server.anglerOf(id)!;
    expect(frozen.reeling).toBe(false);
    w.idle(30_000);
    // Pings kept the connection alive; no PlayerMove, so the fight did not move.
    expect(w.server.anglerOf(id)).toEqual(frozen);
    expect(w.server.seatOf('anonymous-1')).toMatchObject({ playerId: id, connected: true, away: true, lost: false });
    expect(w.client.getView().state.kind).toBe('joined');
    w.session.setHidden(false);
    w.cueLog.length = 0;
    w.run(500);
    expect(w.server.anglerOf(id)!.fightTicks).toBeGreaterThan(frozen.fightTicks);
    expect(w.server.seatOf('anonymous-1')?.away).toBe(false);
    expect(w.cueLog).not.toContain('hook-set');
    w.server.fishing.holdAt = null;
    w.runUntil(() => w.view.result !== null, 60_000);
    expect(w.view.result?.outcome).toBe(FishingResult_Outcome.LANDED);
  });

  it('a seat lost for longer than the grace ends ABANDONED, the server closes with 4006, and the client does not reconnect by itself', () => {
    const w = fighting();
    const id = w.playerId();
    let connects = 0;
    const connect = w.client.connect.bind(w.client);
    w.client.connect = (options) => {
      connects++;
      connect(options);
    };
    const reconnector = new Reconnector({
      client: w.client,
      timing: sessionTiming,
      now: w.net.now,
      setTimeout: (callback, ms) => {
        const handle = w.net.timers.setInterval(() => {
          w.net.timers.clearInterval(handle);
          callback();
        }, ms);
        return handle;
      },
      clearTimeout: (handle) => w.net.timers.clearInterval(handle),
      isVisible: () => true,
      onVisibilityChange: () => () => {},
      checkAuth: null,
      onLoggedOut: () => {},
    });
    const results: number[] = [];
    const deliver = w.client.onFishing!;
    w.client.onFishing = (event) => {
      if (event.kind === 'result') results.push(event.result.outcome);
      deliver(event);
    };
    // Everything this page sends is lost (pings too); snapshots still arrive, so the client itself sees nothing wrong.
    w.net.dropUplink = true;
    w.runUntil(() => w.client.getView().state.kind === 'disconnected', 40_000);
    const state = w.client.getView().state;
    expect(state).toMatchObject({ kind: 'disconnected', reason: 'seat-released', code: 4006 });
    // Lost after lostAfterS, released reconnectGraceS later: about 25 s after the last message.
    expect(w.net.nowMs).toBeGreaterThan(24_000);
    expect(w.server.closeCodes).toEqual([4006]);
    expect(w.server.seatOf('anonymous-1')).toBeNull();
    expect(w.server.anglerOf(id)).toBeNull();
    // The client was told how the fight ended, just before the close; there is no catch. (The view then
    // resets with the connection; the banner says the seat and the fight were given up.)
    expect(results).toEqual([FishingResult_Outcome.ABANDONED]);
    w.net.dropUplink = false;
    w.run(30_000);
    expect(connects).toBe(0);
    expect(reconnector.get().kind).toBe('gave-up');
    expect(w.client.getView().state.kind).toBe('disconnected');
    reconnector.dispose();
  });
});
