// Bottom fishing on the client (docs/design/phase-6-bottom-fishing.md sections 6 and 7): the
// method choice is intent only, drawing follows the server's FishingState.method, the bell rings
// from the server's ticks whatever the frame rate, other players' rods move without a bell.
import { create, fromBinary, toBinary } from '@bufbuild/protobuf';
import { bellEvents, type BellEvent } from '@ufj/game-data/bell';
import { ClientMessageSchema, FishingMethod, FishingPhase, FishingStateSchema, type FishingState } from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import type { FishingEvent, GameClient } from '../../net/gameClient';
import { FISHING_LIMITS, fishingStateProblem } from '../../net/fishingMessages';
import { bottomWaitFraming, wantsBottomWait } from '../camera/bottomWait';
import { RemoteFishingTrack, createRigFrame } from '../remote/remoteFishing';
import { BellTrack } from './bellTrack';
import { fishingConfig } from './fishingConfig';
import { createIntents } from './fishingInput';
import { FishingSession } from './fishingSession';
import { loadDefaultGear } from './gear';
import { createHudModel, fillHudModel } from './hudModel';
import { methodFromWire, methodToWire, nextMethod, zoneMethods } from './method';

const gear = loadDefaultGear();
const HZ = 30;
const P = FishingPhase;

/** A GameClient as far as FishingSession needs it: joined, records what is sent, events pushed by hand. */
function stubClient() {
  const casts: Array<{ yaw: number; power: number; method: FishingMethod }> = [];
  const client = {
    onFishing: null as ((event: FishingEvent) => void) | null,
    getView: () => ({ state: { kind: 'joined', playerId: 1, tickRateHz: HZ, maxPlayers: 8 }, playerCount: 1, rttMs: null }),
    sendCast: (yaw: number, power: number, method: FishingMethod) => casts.push({ yaw, power, method }),
    sendStrike: () => {},
    sendReel: () => {},
    sendRetrieve: () => {},
  };
  return { client: client as unknown as GameClient, casts, raw: client };
}

function setup(options: { methods?: Array<'float' | 'bottom'>; still?: () => number } = {}) {
  const { client, casts, raw } = stubClient();
  const intents = createIntents();
  let nowMs = 100_000;
  const session = new FishingSession({
    client,
    intents,
    gear,
    cameraYaw: () => 0.25,
    methods: options.methods ?? ['float', 'bottom'],
    stillInputsAcknowledged: options.still,
    now: () => nowMs,
  });
  const step = (n = 1) => {
    for (let i = 0; i < n; i++) {
      nowMs += 1000 / 60;
      session.fixedUpdate(1 / 60);
      session.frameUpdate();
    }
  };
  const press = (...events: Array<Parameters<typeof intents.events.push>[0]>) => {
    intents.events.push(...events);
    step();
  };
  let tick = 1000;
  const snapshot = (self: FishingState | null) => {
    tick++;
    raw.onFishing?.({ kind: 'snapshot', serverTick: tick, atMs: nowMs, self });
  };
  return { session, intents, casts, raw, step, press, snapshot, advance: (ms: number) => (nowMs += ms) };
}

const state = (fields: Omit<Partial<FishingState>, '$typeName' | '$unknown'>): FishingState => create(FishingStateSchema, { phase: P.WAITING, floatX: 3, floatZ: 12, ...fields });

describe('method.ts', () => {
  it('keeps the zone order, drops unknown methods, never returns an empty list', () => {
    expect(zoneMethods(['float', 'bottom'])).toEqual(['float', 'bottom']);
    expect(zoneMethods(['float', 'spin', 'bottom', 'float'])).toEqual(['float', 'bottom']);
    expect(zoneMethods([])).toEqual(['float']);
    expect(zoneMethods(undefined)).toEqual(['float']);
  });
  it('maps to and from the wire; UNSPECIFIED and unknown values draw as float', () => {
    expect(methodToWire('float')).toBe(FishingMethod.FLOAT);
    expect(methodToWire('bottom')).toBe(FishingMethod.BOTTOM);
    expect(methodFromWire(FishingMethod.BOTTOM)).toBe('bottom');
    expect(methodFromWire(FishingMethod.FLOAT)).toBe('float');
    expect(methodFromWire(FishingMethod.UNSPECIFIED)).toBe('float');
    expect(methodFromWire(7)).toBe('float');
    expect(nextMethod(['float', 'bottom'], 'bottom')).toBe('float');
  });
});

describe('choosing the method (B)', () => {
  it('starts on the zone default and toggles only while idle', () => {
    const w = setup();
    w.step();
    expect(w.session.selectedMethod).toBe('float');
    w.press('toggle-method');
    expect(w.session.selectedMethod).toBe('bottom');
    expect(w.session.frame.selectedMethod).toBe('bottom');
    expect(w.session.frame.method).toBe('bottom'); // idle: the selection hangs on the line
    w.press('toggle-method');
    expect(w.session.selectedMethod).toBe('float');
  });

  it('ignores B while winding up a cast, while a cast is pending and while fishing', () => {
    const w = setup();
    w.step();
    w.advance(5000);
    w.press('mouse-down');
    w.step(10);
    expect(w.session.methodChoosable).toBe(false);
    w.press('toggle-method');
    expect(w.session.selectedMethod).toBe('float');
    w.press('mouse-click');
    expect(w.casts).toHaveLength(1);
    expect(w.session.view.status).toBe('cast-pending');
    w.press('toggle-method');
    expect(w.session.selectedMethod).toBe('float');
    w.snapshot(state({ phase: P.CASTING, method: FishingMethod.FLOAT }));
    w.step();
    w.press('toggle-method');
    expect(w.session.selectedMethod).toBe('float');
    expect(w.session.frame.methodChoosable).toBe(false);
  });

  it('ignores B in a zone with a single method', () => {
    const w = setup({ methods: ['float'] });
    w.step();
    w.press('toggle-method');
    expect(w.session.selectedMethod).toBe('float');
    expect(w.session.frame.methodsOffered).toBe(1);
  });

  it('sends the chosen method with the cast (sendCast encodes it)', () => {
    const w = setup();
    w.step();
    w.press('toggle-method');
    w.advance(5000);
    w.press('mouse-down');
    w.step(20);
    w.press('mouse-click');
    expect(w.casts).toHaveLength(1);
    expect(w.casts[0]?.method).toBe(FishingMethod.BOTTOM);
  });

  it('a held cast keeps the method of the moment it was released', () => {
    let still = 0;
    const w = setup({ still: () => still });
    w.step();
    w.press('toggle-method'); // bottom
    w.advance(5000);
    w.press('mouse-down');
    w.step(20);
    w.press('mouse-click');
    expect(w.casts).toHaveLength(0); // still walking: held
    expect(w.session.methodChoosable).toBe(false);
    w.press('toggle-method'); // refused while a cast is held
    still = 5;
    w.step();
    expect(w.casts).toHaveLength(1);
    expect(w.casts[0]?.method).toBe(FishingMethod.BOTTOM);
  });

  it('after a resume the selection follows the method of the cast that is out', () => {
    const w = setup();
    w.step();
    expect(w.session.selectedMethod).toBe('float');
    w.raw.onFishing?.({ kind: 'resumed' });
    w.snapshot(state({ phase: P.WAITING, method: FishingMethod.BOTTOM }));
    w.step();
    expect(w.session.selectedMethod).toBe('bottom');
    expect(w.session.frame.method).toBe('bottom');
  });
});

describe('GameClient.sendCast', () => {
  it('round-trips the method through the wire format', () => {
    const bytes = toBinary(ClientMessageSchema, create(ClientMessageSchema, { payload: { case: 'castRequest', value: { yaw: 1, power: 0.5, method: FishingMethod.BOTTOM } } }));
    const back = fromBinary(ClientMessageSchema, bytes);
    expect(back.payload.case === 'castRequest' && back.payload.value.method).toBe(FishingMethod.BOTTOM);
  });
});

describe('drawing follows the server', () => {
  it('draws the method of FishingState, not the selection', () => {
    const w = setup();
    w.step();
    w.snapshot(null); // the first snapshot after the join: nothing out, the selection stays
    w.step();
    expect(w.session.selectedMethod).toBe('float');
    w.snapshot(state({ phase: P.WAITING, method: FishingMethod.BOTTOM }));
    w.step();
    expect(w.session.frame.method).toBe('bottom');
    expect(w.session.frame.selectedMethod).toBe('float');
    w.snapshot(state({ phase: P.WAITING, method: FishingMethod.FLOAT }));
    w.step();
    expect(w.session.frame.method).toBe('float');
  });

  it('interpolates tip_dy and turns the landing of a bottom cast into a sinker landing', () => {
    const w = setup();
    w.step();
    w.snapshot(state({ phase: P.CASTING, method: FishingMethod.BOTTOM }));
    w.step();
    w.snapshot(state({ phase: P.WAITING, method: FishingMethod.BOTTOM }));
    w.step();
    const cues = [...w.session.frame.cues];
    expect(cues).toContain('sinker-landing');
    expect(cues).not.toContain('landing');
    w.snapshot(state({ phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: -0.04 }));
    w.step(6);
    expect(w.session.frame.tipDy).toBeLessThan(0);
    expect(w.session.frame.tipDy).toBeGreaterThanOrEqual(-0.04);
    w.snapshot(state({ phase: P.FIGHTING, method: FishingMethod.BOTTOM }));
    w.step(4);
    expect(w.session.frame.tipDy).toBe(0);
  });

  it('the HUD shows the selection and labels the inset by the drawn method', () => {
    const w = setup();
    w.step();
    const m = fillHudModel(createHudModel(), w.session.frame, gear);
    expect(m.methodVisible).toBe(true);
    expect(m.methodEnabled).toBe(true);
    expect(m.methodText).toContain('Float');
    w.snapshot(state({ phase: P.WAITING, method: FishingMethod.BOTTOM }));
    w.step();
    const m2 = fillHudModel(createHudModel(), w.session.frame, gear);
    expect(m2.methodEnabled).toBe(false);
    expect(m2.zoomLabel).toBe('Rod tip');
  });
});

describe('fishingStateProblem', () => {
  it('rejects a non-finite or absurd tip_dy and accepts a normal one', () => {
    expect(fishingStateProblem(state({ tipDy: -0.05 }))).toBeNull();
    expect(fishingStateProblem(state({ tipDy: Number.NaN }))).toMatch(/tip_dy/);
    expect(fishingStateProblem(state({ tipDy: Number.POSITIVE_INFINITY }))).toMatch(/tip_dy/);
    expect(fishingStateProblem(state({ tipDy: -1e5 }))).toMatch(/tip_dy/);
  });

  it('bounds tip_dy by game-data maxTipDeflectM with a margin of two', () => {
    expect(gear.maxTipDeflectM).toBeGreaterThan(0);
    expect(FISHING_LIMITS.maxTipDy).toBeCloseTo(2 * gear.maxTipDeflectM, 12);
    expect(fishingStateProblem(state({ tipDy: -gear.maxTipDeflectM }))).toBeNull();
    expect(fishingStateProblem(state({ tipDy: -1.5 * gear.maxTipDeflectM }))).toBeNull();
    expect(fishingStateProblem(state({ tipDy: -2.01 * gear.maxTipDeflectM }))).toMatch(/tip_dy/);
    expect(fishingStateProblem(state({ tipDy: 2.01 * gear.maxTipDeflectM }))).toMatch(/tip_dy/);
  });
});

/** A bite of a pull (carp-like) on tip_dy, sampled per server tick. */
function biteTicks(): number[] {
  const dy: number[] = [];
  for (let k = 0; k < 15; k++) dy.push(0);
  for (let k = 0; k < 36; k++) dy.push((-0.12 * k) / 36);
  for (let k = 0; k < 18; k++) dy.push(-0.12);
  for (let k = 0; k < 18; k++) dy.push(-0.12 - (0.1 * k) / 18);
  for (let k = 0; k < 5; k++) dy.push(-0.22 + (0.22 * k) / 4);
  return dy;
}

const LIMITS = fishingConfig.bottom.bell;

describe('the bell rings from the server ticks', () => {
  /** Runs the bell like FishingSession does: snapshots every 1/30 s, frames at `fps`; returns strokes with absolute times. */
  function ringAt(fps: number): Array<{ at: number; kind: string }> {
    const params = gear.bell;
    if (!params) throw new Error('game-data has no bottom bell');
    const track = new BellTrack(params);
    const dy = biteTicks();
    const out: BellEvent[] = [];
    const heard: Array<{ at: number; kind: string }> = [];
    const startTick = 500;
    const endS = (dy.length + 3) / HZ;
    let next = 0;
    for (let frameS = 0; frameS <= endS; frameS += 1 / fps) {
      // Every snapshot that arrived by now (snapshot k arrives at k/HZ s), in order, one sample each.
      while (next < dy.length && next / HZ <= frameS) {
        track.push(startTick + next, HZ, { phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: dy[next] as number });
        next++;
      }
      const tickNow = startTick + frameS * HZ;
      out.length = 0;
      track.drain(tickNow, HZ, { maxLeadS: 10, staleS: 10, maxPerDrain: 1000 }, out);
      for (const e of out) heard.push({ at: frameS + e.t, kind: e.kind });
    }
    return heard;
  }

  it('the same strokes at 30, 60 and 144 FPS', () => {
    const at30 = ringAt(30);
    const at60 = ringAt(60);
    const at144 = ringAt(144);
    expect(at30.length).toBeGreaterThan(20);
    expect(at60.map((e) => e.kind)).toEqual(at30.map((e) => e.kind));
    expect(at144.map((e) => e.kind)).toEqual(at30.map((e) => e.kind));
    // Timed on the audio clock: within one frame of 30 FPS whatever the frame rate.
    for (let i = 0; i < at30.length; i++) {
      expect(Math.abs((at60[i]?.at ?? 0) - (at30[i]?.at ?? 0))).toBeLessThan(1 / 30 + 1e-9);
      expect(Math.abs((at144[i]?.at ?? 0) - (at30[i]?.at ?? 0))).toBeLessThan(1 / 30 + 1e-9);
    }
  });

  it('rings exactly what bell.mjs makes of the same ticks', () => {
    const params = gear.bell;
    if (!params) throw new Error('game-data has no bottom bell');
    const expected = bellEvents(biteTicks().map((dy, k) => ({ t: (500 + k) / HZ, dy })), params).map((e) => e.kind);
    expect(ringAt(60).map((e) => e.kind)).toEqual(expected);
  });

  it('stays silent for float casts, and rings nothing new once the cast ends', () => {
    const track = new BellTrack(gear.bell);
    const out: BellEvent[] = [];
    for (let k = 0; k < 30; k++) track.push(k, HZ, { phase: P.BITING, method: FishingMethod.FLOAT, tipDy: -0.01 * k });
    track.drain(30, HZ, LIMITS, out);
    expect(out).toHaveLength(0);
    // The strokes rung before the cast ended still sound (drained after the end, same batch of snapshots)...
    for (let k = 0; k < 5; k++) track.push(105 + k, HZ, { phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: -0.004 * k });
    track.push(110, HZ, null);
    const rung = track.counts.light + track.counts.heavy + track.counts.clunk;
    expect(rung).toBe(4);
    track.drain(110, HZ, LIMITS, out);
    expect(out).toHaveLength(4);
    // ...but nothing after: the next states of the ended cast ring nothing.
    out.length = 0;
    for (let k = 0; k < 10; k++) track.push(111 + k, HZ, { phase: P.FIGHTING, method: FishingMethod.BOTTOM, tipDy: -0.02 * k });
    track.drain(121, HZ, LIMITS, out);
    expect(out).toHaveLength(0);
  });

  it('a stroke sounds one tick after its server time: the tip is drawn one tick behind the newest state', () => {
    // Mutation guard for `+ 1` in BellTrack.drain: without it the bell leads the tip by a tick.
    const track = new BellTrack(gear.bell);
    const strokeM = gear.bell?.strokeM ?? 0;
    const out: BellEvent[] = [];
    track.push(100, HZ, { phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: 0 });
    track.push(101, HZ, { phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: -strokeM });
    track.drain(101, HZ, LIMITS, out);
    expect(out).toHaveLength(1);
    expect(out[0]?.t).toBeCloseTo(1 / HZ, 9);
  });

  it('after a hidden tab the piled-up strokes are dropped, not played in one burst', () => {
    const track = new BellTrack(gear.bell);
    const out: BellEvent[] = [];
    // 3 s of a hard run arrive at once (frames stopped while hidden), drained 3 s late.
    for (let k = 0; k <= 90; k++) track.push(1000 + k, HZ, { phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: -0.003 * k });
    const rung = track.counts.light + track.counts.heavy;
    expect(rung).toBeGreaterThan(50);
    const tickNow = 1090 + 0.5;
    // Exactly the strokes due within staleS, whatever the per-frame cap (lifted here).
    const events = bellEvents(
      Array.from({ length: 91 }, (_, k) => ({ t: (1000 + k) / HZ, dy: -0.003 * k })),
      gear.bell as NonNullable<typeof gear.bell>,
    );
    const late = (e: BellEvent) => (e.t * HZ + 1 - tickNow) / HZ < -LIMITS.staleS;
    const inTime = events.filter((e) => !late(e)).length;
    // Late cues: the newest late "keng" (and "cạch", none here) still sounds, never lost.
    const lateHeavy = events.some((e) => e.kind === 'heavy' && late(e)) ? 1 : 0;
    const expected = inTime + lateHeavy;
    expect(inTime).toBeGreaterThan(0);
    expect(lateHeavy).toBe(1);
    expect(expected).toBeLessThan(rung / 5);
    track.drain(tickNow, HZ, { ...LIMITS, maxPerDrain: 10_000 }, out);
    expect(out).toHaveLength(expected);
    for (const e of out) expect(e.t).toBe(0);
    expect(track.dropped).toBe(rung - out.length);
  });

  it('the cap keeps the newest "keng" even when newer light strokes fill it', () => {
    const track = new BellTrack(gear.bell);
    const out: BellEvent[] = [];
    // Down past heavyM (heavy strokes), then back up slowly above it (light strokes, more than the cap).
    const dys = [...Array.from({ length: 16 }, (_, k) => -0.0025 * k), ...Array.from({ length: 40 }, (_, k) => -0.0375 + 0.0009 * (k + 1))];
    dys.forEach((dy, k) => track.push(3000 + k, HZ, { phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: dy }));
    expect(track.counts.heavy).toBeGreaterThan(0);
    track.drain(Number.NaN, HZ, LIMITS, out);
    expect(out).toHaveLength(LIMITS.maxPerDrain);
    expect(out.filter((e) => e.kind === 'heavy')).toHaveLength(1);
  });

  it('a late "keng" is never dropped: the cue to strike still sounds on a slow frame (review 2026-12-09)', () => {
    const track = new BellTrack(gear.bell);
    const out: BellEvent[] = [];
    // A slow pull past heavyM, then the frames stall: every stroke is late by the time it drains.
    for (let k = 0; k <= 15; k++) track.push(2000 + k, HZ, { phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: -0.0025 * k });
    expect(track.counts.heavy).toBeGreaterThan(0);
    track.drain(2015 + 30, HZ, LIMITS, out);
    expect(out.filter((e) => e.kind === 'heavy')).toHaveLength(1);
    expect(out.filter((e) => e.kind === 'light')).toHaveLength(0);
    expect(out[0]?.t).toBe(0);
  });

  it('with no tick clock every stroke sounds at once, capped at maxPerDrain, the cues kept first', () => {
    const track = new BellTrack(gear.bell);
    const out: BellEvent[] = [];
    for (let k = 0; k <= 60; k++) track.push(k, HZ, { phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: -0.003 * k });
    const rung = track.counts.light + track.counts.heavy;
    const all: BellEvent[] = [];
    const copy = new BellTrack(gear.bell);
    for (let k = 0; k <= 60; k++) copy.push(k, HZ, { phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: -0.003 * k });
    copy.drain(Number.NaN, HZ, { ...LIMITS, maxPerDrain: 10_000 }, all);
    expect(all).toHaveLength(rung);
    track.drain(Number.NaN, HZ, LIMITS, out);
    expect(out).toHaveLength(LIMITS.maxPerDrain);
    // The newest "keng" is always kept; with the cap reached by heavy strokes these are the newest ones.
    expect(out.map((e) => `${e.kind}:${e.speedMs}`)).toEqual(all.slice(-LIMITS.maxPerDrain).map((e) => `${e.kind}:${e.speedMs}`));
    expect(out.some((e) => e.kind === 'heavy')).toBe(true);
    expect(out.every((e) => e.t === 0)).toBe(true);
    expect(track.dropped).toBe(rung - LIMITS.maxPerDrain);
  });

  it('a resume in the middle of a bite starts the bell afresh: no stroke from the jump across the gap', () => {
    // Mutation guard for `this.bell.reset()` on 'resumed' in FishingSession.
    const w = setup();
    w.step();
    w.snapshot(state({ phase: P.WAITING, method: FishingMethod.BOTTOM }));
    w.step();
    for (let k = 1; k <= 20; k++) {
      w.snapshot(state({ phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: -0.005 * k }));
      w.step(2);
    }
    const before = { ...w.session.bell.counts };
    w.raw.onFishing?.({ kind: 'resumed' });
    // The new connection: the tip is back at rest (the fish let go while we were away).
    w.snapshot(state({ phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: 0 }));
    w.step(2);
    w.snapshot(state({ phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: 0 }));
    w.step(2);
    expect(w.session.bell.counts).toEqual(before);
  });

  it('the session hands the own strokes to the frame', () => {
    const w = setup();
    w.step();
    w.snapshot(state({ phase: P.WAITING, method: FishingMethod.BOTTOM }));
    w.step();
    let rung = 0;
    for (let k = 1; k <= 20; k++) {
      w.snapshot(state({ phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: -0.005 * k }));
      for (let f = 0; f < 2; f++) {
        w.step();
        rung += w.session.frame.bells.length;
      }
    }
    const c = w.session.bell.counts;
    expect(rung).toBe(c.light + c.heavy + c.clunk);
    expect(rung).toBeGreaterThanOrEqual(20);
    expect(w.session.bell.counts.heavy).toBeGreaterThan(0);
  });
});

describe('other players', () => {
  it('draw a resting rod with tip_dy; nothing about their bell reaches the frame', () => {
    const track = new RemoteFishingTrack();
    const out = createRigFrame();
    track.push(10, state({ phase: P.CASTING, method: FishingMethod.BOTTOM }));
    track.push(11, state({ phase: P.WAITING, method: FishingMethod.BOTTOM }));
    track.push(12, state({ phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: -0.03 }));
    track.push(13, state({ phase: P.BITING, method: FishingMethod.BOTTOM, tipDy: -0.06 }));
    track.fill(10, 27, out);
    track.fill(11, 27, out);
    expect(out.cues).toContain('sinker-landing');
    track.fill(12.5, 27, out);
    expect(out.method).toBe('bottom');
    expect(out.tipDy).toBeCloseTo(-0.045, 6);
    expect(Object.keys(out)).not.toContain('bells');
    expect(fishingConfig.bottom.otherBellsEnabled).toBe(false);
  });
});

describe('"waiting on the bottom" framing', () => {
  it('applies only to a bottom cast in WAITING or BITING', () => {
    for (const phase of [P.WAITING, P.BITING]) expect(wantsBottomWait({ status: 'fishing', phase, method: 'bottom' })).toBe(true);
    for (const phase of [P.CASTING, P.FIGHTING, P.UNSPECIFIED]) expect(wantsBottomWait({ status: 'fishing', phase, method: 'bottom' })).toBe(false);
    expect(wantsBottomWait({ status: 'fishing', phase: P.WAITING, method: 'float' })).toBe(false);
    expect(wantsBottomWait({ status: 'idle', phase: P.WAITING, method: 'bottom' })).toBe(false);
  });

  it('turns 70 degrees from the cast towards the left (camera on the right) and looks between rest and tip', () => {
    const f = bottomWaitFraming({ yaw: 0, targetX: 0, targetZ: 0 }, 0.3, 0, 0, 0, 2.6, fishingConfig.bottom.waitView);
    expect(f.yaw).toBeCloseTo(0.3 - 1.22, 9);
    expect(f.targetZ).toBeCloseTo(1.3, 9);
    expect(Number.isNaN(bottomWaitFraming({ yaw: 0, targetX: 0, targetZ: 0 }, Number.NaN, 0, 0, 0, 0, fishingConfig.bottom.waitView).yaw)).toBe(true);
  });
});
