import { create } from '@bufbuild/protobuf';
import fightVectors from '@ufj/game-data/fight-vectors';
import fishingFile from '@ufj/game-data/fishing';
import speciesFile from '@ufj/game-data/species';
import { SESSION_TICK_HZ } from '@ufj/game-data/validate';
import { FishingPhase, FishingStateSchema, type FishingState } from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import type { FishingEvent, GameClient } from '../../net/gameClient';
import { RemoteFishingTrack, createRigFrame } from '../remote/remoteFishing';
import { fishingConfig } from './fishingConfig';
import { FloatCueTrack } from './floatCueTrack';
import { createIntents } from './fishingInput';
import { FishingSession } from './fishingSession';
import { floatTopM, haloVisible, ringsFor, type FloatCue } from './floatPose';
import { loadDefaultGear, loadFloatCueParams } from './gear';

/** [t, dy] keyframes of a float bite, seconds and metres. */
type Keys = ReadonlyArray<readonly [number, number]>;

const params = loadFloatCueParams();
const HZ = SESSION_TICK_HZ;
const TICK_S = 1 / HZ;
const P = FishingPhase;
const GRACE_S = (fishingFile as { bite: { strikeGraceS: number } }).bite.strikeGraceS;

function dyAt(keys: Keys, t: number): number {
  const first = keys[0]!;
  if (t <= first[0]) return first[1];
  for (let i = 1; i < keys.length; i++) {
    const [t1, d1] = keys[i]!;
    const [t0, d0] = keys[i - 1]!;
    if (t <= t1) return t1 > t0 ? d0 + ((d1 - d0) * (t - t0)) / (t1 - t0) : d1;
  }
  return keys.at(-1)![1];
}

interface Bite {
  keys: Keys;
  /** Server seconds; BITING from 0 until the first tick at or after `bitingUntilS`, then WAITING. */
  bitingUntilS: number;
}

interface Heard {
  cue: FloatCue;
  /** Wall seconds of the frame it came in. */
  t: number;
  /** Wall seconds of the frame before. */
  previousT: number;
}

/** The phase and dy the server sends for tick k. */
function serverSample(bite: Bite, k: number): { phase: FishingPhase; floatDy: number } {
  const t = k * TICK_S;
  return t < bite.bitingUntilS ? { phase: P.BITING, floatDy: dyAt(bite.keys, t) } : { phase: P.WAITING, floatDy: 0 };
}

/**
 * The own float: the server's state of tick k arrives at k / HZ seconds and goes to the track as it
 * comes; frames `frameS` apart drain it at the drawn tick (one behind the clock). `stallEvery`: now
 * and then a frame comes 0.25 s late (a stalled tab).
 */
function ownCues(bite: Bite, frameS: number, stallEvery = 0): { heard: Heard[]; exitArrivesS: number } {
  const track = new FloatCueTrack(params, fishingConfig.float);
  const end = bite.bitingUntilS + 1.5;
  const heard: Heard[] = [];
  const out: FloatCue[] = [];
  let pushed = -1;
  let frame = 0;
  let previousT = 0;
  for (let t = 0; t <= end; t += frameS) {
    frame++;
    if (stallEvery > 0 && frame % stallEvery === 0) t += 0.25;
    for (; (pushed + 1) * TICK_S <= t + 1e-9; pushed++) track.push(pushed + 1, HZ, serverSample(bite, pushed + 1));
    out.length = 0;
    track.drain(t * HZ - 1, HZ, out);
    for (const cue of out) heard.push({ cue, t, previousT });
    previousT = t;
  }
  return { heard, exitArrivesS: Math.ceil(bite.bitingUntilS * HZ - 1e-9) * TICK_S };
}

/** A plunge bite's keyframes as the server writes them (services/server/internal/fishing/bite.go, docs/design/phase-6-snakehead.md section 4). */
function plungeBite(bite: PlungeBite, underS: number): { bite: Bite; riseEnd: number } {
  const t0 = 0.3;
  const pe = t0 + bite.plungeS;
  const ue = pe + underS;
  const riseEnd = ue + bite.riseS;
  const runEnd = riseEnd + bite.runS;
  const keys: Keys = [
    [0, 0],
    [t0, 0],
    [pe, -bite.plungeDepthM],
    [ue, -bite.plungeDepthM],
    [riseEnd, 0],
    [runEnd, -bite.runDepthM],
    [runEnd + 0.25, 0],
  ];
  return { bite: { keys, bitingUntilS: runEnd + GRACE_S }, riseEnd };
}

interface PlungeBite {
  plungeS: number;
  plungeDepthM: number;
  underS: [number, number];
  riseS: number;
  runS: number;
  runDepthM: number;
}

const plungeSpecies = speciesFile.species.filter((s) => s.bite.kind === 'plunge');
const FPS = [144, 60, 24, 6, 3, 2];
const olderBites = (fightVectors as { bites: Array<{ speciesId: string; keys: number[][]; windowEnd: number }> }).bites;

const state = (fields: Omit<Partial<FishingState>, '$typeName' | '$unknown'>): FishingState => create(FishingStateSchema, { phase: P.WAITING, floatX: 3, floatZ: 12, ...fields });

describe('FloatCueTrack', () => {
  const limits = fishingConfig.float;

  it('makes the cues from the tick samples, placed where the line between two ticks crosses the threshold', () => {
    const track = new FloatCueTrack(params, limits);
    const out: FloatCue[] = [];
    track.push(10, HZ, { phase: P.BITING, floatDy: 0 });
    track.push(11, HZ, { phase: P.BITING, floatDy: -0.05 });
    track.drain(10.2, HZ, out);
    expect(out).toEqual([]); // crosses 0.015 at 10.3
    track.drain(10.3, HZ, out);
    expect(out).toEqual(['plip']);
    out.length = 0;
    track.push(12, HZ, { phase: P.BITING, floatDy: 0 });
    // A plunge with no plip pending (the plip went out more than plipSuppressS before).
    track.push(20, HZ, { phase: P.BITING, floatDy: 0 });
    track.push(21, HZ, { phase: P.BITING, floatDy: -0.5 });
    track.push(22, HZ, { phase: P.BITING, floatDy: -0.5 });
    track.push(23, HZ, { phase: P.BITING, floatDy: -params.surfaceCueM - 0.001 });
    track.push(24, HZ, { phase: P.BITING, floatDy: 0 });
    track.drain(24, HZ, out);
    expect(out).toEqual(['plunge', 'surface']);
    out.length = 0;
    // Coming up again without a plunge before it is no surfacing.
    track.push(25, HZ, { phase: P.BITING, floatDy: -0.1 });
    track.push(26, HZ, { phase: P.BITING, floatDy: 0 });
    track.drain(26, HZ, out);
    expect(out).toEqual(['plip']);
  });

  it('drops a plip of the same dive that has not gone out when the plunge comes, keeps an older one', () => {
    const track = new FloatCueTrack(params, limits);
    const out: FloatCue[] = [];
    track.push(0, HZ, { phase: P.BITING, floatDy: 0 });
    track.push(1, HZ, { phase: P.BITING, floatDy: -0.2 }); // plip at ~0.075
    track.push(2, HZ, { phase: P.BITING, floatDy: -0.5 }); // plunge at ~1.33, 0.04 s later
    track.drain(2, HZ, out);
    expect(out).toEqual(['plunge']);
    expect(track.dropped).toBe(1);
  });

  it('never hands out a surfacing once a sample is not BITING (the window closed), whatever the frame rate', () => {
    for (const next of [{ phase: P.WAITING, floatDy: 0 }, null]) {
      const track = new FloatCueTrack(params, limits);
      const out: FloatCue[] = [];
      track.push(0, HZ, { phase: P.BITING, floatDy: 0 });
      track.push(1, HZ, { phase: P.BITING, floatDy: -0.5 });
      track.push(2, HZ, { phase: P.BITING, floatDy: 0 });
      track.push(3, HZ, next);
      track.drain(3, HZ, out);
      expect(out).toEqual(['plunge']);
    }
  });

  it('keeps the newest late surfacing (and plunge while biting); drops late plips', () => {
    const track = new FloatCueTrack(params, limits);
    const out: FloatCue[] = [];
    track.push(0, HZ, { phase: P.BITING, floatDy: 0 });
    track.push(1, HZ, { phase: P.BITING, floatDy: -0.01 });
    track.push(2, HZ, { phase: P.BITING, floatDy: -0.02 }); // plip
    track.push(10, HZ, { phase: P.BITING, floatDy: -0.5 }); // plunge
    track.push(11, HZ, { phase: P.BITING, floatDy: 0 }); // surface
    track.drain(100, HZ, out);
    expect(out).toEqual(['plunge', 'surface']);
    expect(track.dropped).toBe(1);
    expect(track.counts).toEqual({ plip: 0, plunge: 1, surface: 1 });
  });

  it('starts afresh on a phase change and after reset', () => {
    const track = new FloatCueTrack(params, limits);
    const out: FloatCue[] = [];
    track.push(0, HZ, { phase: P.WAITING, floatDy: 0 });
    track.push(1, HZ, { phase: P.BITING, floatDy: -0.5 });
    track.drain(1, HZ, out);
    expect(out).toEqual([]);
    track.push(2, HZ, { phase: P.BITING, floatDy: 0 });
    track.reset();
    track.push(3, HZ, { phase: P.BITING, floatDy: -0.5 });
    track.drain(3, HZ, out);
    expect(out).toEqual([]);
  });
});

describe('float cues at any frame rate (own float, one tick behind)', () => {
  it('ring the three older species with plips only, never a plunge or a surfacing (fight-vectors keyframes)', () => {
    expect(new Set(olderBites.map((b) => b.speciesId))).toEqual(new Set(['tilapia', 'common_carp', 'grass_carp']));
    for (const b of olderBites) {
      const bite: Bite = { keys: b.keys.map((k) => [k[0]!, k[1]!] as const), bitingUntilS: b.windowEnd + GRACE_S };
      for (const fps of FPS) {
        for (const stall of [0, 7]) {
          const cues = ownCues(bite, 1 / fps, stall).heard.map((c) => c.cue);
          expect(cues.filter((c) => c !== 'plip'), `${b.speciesId} at ${fps} FPS`).toEqual([]);
          if (fps >= 6 && stall === 0) expect(cues.length, `${b.speciesId} plips at ${fps} FPS`).toBeGreaterThan(0);
        }
      }
    }
  });

  it('give a plunge bite one plunge, then one surfacing in [WindowStart - 1 tick, WindowStart + 0.1 s + 1 tick] or the first frame after, never after the window closed', () => {
    expect(plungeSpecies.length).toBeGreaterThan(0);
    for (const s of plungeSpecies) {
      const b = s.bite as unknown as PlungeBite;
      const unders = [b.underS[0], (b.underS[0] + b.underS[1]) / 2, b.underS[1], b.underS[0] + 0.0123];
      for (const underS of unders) {
        const { bite, riseEnd } = plungeBite(b, underS);
        for (const fps of FPS) {
          for (const stall of [0, 7]) {
            const { heard, exitArrivesS } = ownCues(bite, 1 / fps, stall);
            const label = `${s.id} under ${underS} at ${fps} FPS stall ${stall}`;
            const kinds = heard.map((c) => c.cue).filter((c) => c !== 'plip');
            expect(kinds, label).toEqual(['plunge', 'surface']);
            const surface = heard.find((c) => c.cue === 'surface')!;
            expect(surface.t, label).toBeLessThan(exitArrivesS);
            if (stall === 0) {
              const lo = riseEnd - TICK_S;
              const hi = riseEnd + 0.1 + TICK_S;
              const inside = surface.t >= lo - 1e-9 && surface.t <= hi + 1e-9;
              const firstFrameAfter = surface.previousT < hi && surface.t > hi;
              expect(inside || firstFrameAfter, `${label}: surface at ${surface.t}, window ${riseEnd}`).toBe(true);
              expect(surface.t, label).toBeGreaterThanOrEqual(lo - 1e-9);
            }
            // A plip of the dive that went out before the plunge did so within plipSuppressS, so the audio cuts it.
            const plunge = heard.find((c) => c.cue === 'plunge')!;
            for (const c of heard) {
              if (c.cue === 'plip' && c.t <= plunge.t) expect(plunge.t - c.t, label).toBeLessThanOrEqual(fishingConfig.float.plipSuppressS + 1e-9);
            }
          }
        }
      }
    }
  });

  it('say nothing of the surfacing when the strike ended the bite while the float was under (MISS_EARLY)', () => {
    for (const s of plungeSpecies) {
      const b = s.bite as unknown as PlungeBite;
      const { bite, riseEnd } = plungeBite(b, b.underS[0]);
      // The server ends the bite one tick before the float is back up.
      const early: Bite = { keys: bite.keys, bitingUntilS: riseEnd - 0.5 * TICK_S };
      for (const fps of FPS) {
        const kinds = ownCues(early, 1 / fps).heard.map((c) => c.cue);
        expect(kinds, `${s.id} at ${fps} FPS`).not.toContain('surface');
        expect(kinds, `${s.id} at ${fps} FPS`).toContain('plunge');
      }
    }
  });
});

describe('float cues of another player (RemoteFishingTrack)', () => {
  it('come from their states: plunge, then surfacing on the delayed clock, at any frame rate', () => {
    for (const s of plungeSpecies) {
      const b = s.bite as unknown as PlungeBite;
      const { bite, riseEnd } = plungeBite(b, b.underS[1]);
      for (const fps of FPS) {
        const track = new RemoteFishingTrack(HZ);
        const frame = createRigFrame();
        const delayTicks = 4;
        const heard: Heard[] = [];
        let pushed = 0;
        track.push(0, state({ phase: P.WAITING }));
        // They were seen waiting before the bite (a player first seen mid-bite shows no cues of it).
        track.fill(0, 27, frame);
        let previousT = 0;
        for (let t = delayTicks * TICK_S; t <= bite.bitingUntilS + 2; t += 1 / fps) {
          for (; (pushed + 1) * TICK_S <= t + 1e-9; pushed++) {
            const sample = serverSample(bite, pushed + 1);
            track.push(pushed + 1, state({ phase: sample.phase, floatDy: sample.floatDy }));
          }
          track.fill(t * HZ - delayTicks, 27, frame);
          for (const cue of frame.cues) heard.push({ cue: cue as FloatCue, t: t - delayTicks * TICK_S, previousT });
          previousT = t - delayTicks * TICK_S;
        }
        const label = `${s.id} at ${fps} FPS`;
        const kinds = heard.map((c) => c.cue).filter((c) => c === 'plunge' || c === 'surface');
        expect(kinds, label).toEqual(['plunge', 'surface']);
        const surface = heard.find((c) => c.cue === 'surface')!;
        const hi = riseEnd + 0.1;
        expect(surface.t, label).toBeGreaterThanOrEqual(riseEnd - TICK_S - 1e-9);
        expect(surface.t <= hi + 1e-9 || surface.previousT < hi, label).toBe(true);
      }
    }
  });

  it('carry no surfacing once their result ended the bite', () => {
    const track = new RemoteFishingTrack(HZ);
    const frame = createRigFrame();
    track.push(10, state({ phase: P.BITING, floatDy: 0 }));
    track.push(11, state({ phase: P.BITING, floatDy: -0.5 }));
    track.push(12, state({ phase: P.BITING, floatDy: -0.5 }));
    track.fill(11.5, 27, frame); // first sight: quiet
    track.fill(12, 27, frame);
    track.push(13, state({ phase: P.BITING, floatDy: 0 }));
    track.end();
    const cues: string[] = [];
    for (const tick of [12.5, 13, 13.5, 14, 15]) {
      track.fill(tick, 27, frame);
      cues.push(...frame.cues);
    }
    expect(cues).toEqual([]);
  });
});

describe('the session hands its own float cues to the frame', () => {
  it('plunge and surfacing from the snapshots, counted in floatCueCounts', () => {
    const casts: unknown[] = [];
    const raw = {
      onFishing: null as ((event: FishingEvent) => void) | null,
      getView: () => ({ state: { kind: 'joined', playerId: 1, tickRateHz: HZ, maxPlayers: 8 }, playerCount: 1, rttMs: null }),
      sendCast: () => casts.push(1),
      sendStrike: () => {},
      sendReel: () => {},
      sendRetrieve: () => {},
    };
    let nowMs = 100_000;
    const session = new FishingSession({ client: raw as unknown as GameClient, intents: createIntents(), gear: loadDefaultGear(), cameraYaw: () => 0, methods: ['float'], now: () => nowMs });
    const heard: string[] = [];
    let tick = 1000;
    const dys = [0, 0, -0.25, -0.5, -0.5, -0.5, -0.25, 0, 0, 0, 0];
    for (const dy of dys) {
      tick++;
      raw.onFishing?.({ kind: 'snapshot', serverTick: tick, atMs: nowMs, self: state({ phase: P.BITING, floatDy: dy }) });
      for (let f = 0; f < 2; f++) {
        nowMs += 1000 / 60;
        session.fixedUpdate(1 / 60);
        session.frameUpdate();
        heard.push(...session.frame.cues.filter((c) => c === 'plunge' || c === 'surface' || c === 'plip'));
      }
    }
    // The plip of the dive went out a tick before the plunge came in (the audio cuts it: plipSuppressS).
    expect(heard).toEqual(['plip', 'plunge', 'surface']);
    expect(session.floatCueCounts).toMatchObject({ plip: 1, plunge: 1, surface: 1 });
  });
});

describe('a plunge takes the whole float under', () => {
  it('the top of the float and of the night glow stick stay below the least plungeDepthM of every plunge species', () => {
    const cue = (fishingFile as { methods: { float: { plungeCueDepthM: number } } }).methods.float.plungeCueDepthM;
    expect(params.plungeCueDepthM).toBe(cue);
    expect(floatTopM(true)).toBeGreaterThan(floatTopM(false));
    for (const s of plungeSpecies) {
      const depth = (s.bite as unknown as { plungeDepthM: number }).plungeDepthM;
      expect(floatTopM(true), s.id).toBeLessThan(depth);
    }
  });
});

describe('what the rig draws for the float cues', () => {
  const widest = (cue: FloatCue) => Math.max(0, ...ringsFor(cue).map(([size]) => size));

  it('a plunge boils (several rings, the widest of the float cues), a surfacing rings once, wider than a plip', () => {
    expect(ringsFor('plunge').length).toBeGreaterThanOrEqual(2);
    expect(widest('plunge')).toBeGreaterThan(widest('surface'));
    expect(ringsFor('surface').length).toBeGreaterThanOrEqual(1);
    expect(widest('surface')).toBeGreaterThan(widest('plip'));
    expect(ringsFor('plip').length).toBeGreaterThanOrEqual(1);
    for (const cue of ['plip', 'plunge', 'surface'] as const) for (const [size, life] of ringsFor(cue)) expect(size > 0 && life > 0, cue).toBe(true);
  });

  it('hides the glow stick halo only once the top of the stick is under, and on every plunge', () => {
    const water = 0.4;
    expect(haloVisible(water, water)).toBe(true);
    // Only the tip of the stick is still above: the halo stays (a check on the stick's centre would hide it).
    expect(haloVisible(water - floatTopM(true) + 0.005, water)).toBe(true);
    expect(haloVisible(water - floatTopM(true) - 0.005, water)).toBe(false);
    for (const s of plungeSpecies) {
      const depth = (s.bite as unknown as { plungeDepthM: number }).plungeDepthM;
      expect(haloVisible(water - depth, water), s.id).toBe(false);
    }
  });
});
