import { create } from '@bufbuild/protobuf';
import { FishingPhase, FishingResult_Outcome, FishingResultSchema, FishingStateSchema, SurfaceSign_Kind } from '@ufj/game-protocol';
import { describe, expect, it } from 'vitest';
import { FishingViewState } from '../fishing/viewState';
import { createRng } from '../world/rng';
import { flatChannelZone, lakeWorldOf } from '../world/testing/zones';
import { SIGN_FLOAT_VIEW_M, SIGN_VIEW_M, signAudioConfig, signSilentBeyondM, signSound } from './signAudio';
import { alphaFor, ELEMENT, POOL_SIZES, SignField, signLook, sizeFor } from './signField';
import { SignIntake, type AcceptedSign, type SignKind } from './signIntake';

const world = lakeWorldOf();
const K = SurfaceSign_Kind;
/** A spot on the water in front of the spawn points. */
const water = { x: 0, z: 30 };

function intake(maxQueued = 8, maxPerFrame = 3) {
  const made = new SignIntake(world, { maxQueued, maxPerFrame, maxAgeS: 2 });
  const shown: AcceptedSign[] = [];
  const frame = () => made.drain((sign) => shown.push({ ...sign }));
  return { made, shown, frame };
}

describe('SignIntake', () => {
  it('hands a good sign to the renderer on the next frame, with its kind by name', () => {
    const { made, shown, frame } = intake();
    made.push({ ...water, kind: K.DIMPLES, intensity: 0.6, tick: 0n });
    made.push({ x: 5, z: 40, kind: K.BUBBLES, intensity: 0.6, tick: 0n });
    made.push({ x: -8, z: 35, kind: K.SWIRL, intensity: 1, tick: 0n });
    expect(shown).toEqual([]);
    frame();
    expect(shown.map((sign) => sign.kind)).toEqual(['dimples', 'bubbles', 'swirl']);
    expect(shown[0]).toMatchObject({ x: 0, z: 30 });
    expect(shown[0]!.intensity).toBeCloseTo(0.6, 6);
    expect(made.counts).toMatchObject({ received: 3, shown: 3 });
    frame();
    expect(shown).toHaveLength(3);
  });

  it('ignores and counts a sign whose numbers are not numbers', () => {
    const { made, shown, frame } = intake();
    made.push({ x: Number.NaN, z: 30, kind: K.DIMPLES, intensity: 0.6, tick: 0n });
    made.push({ x: 0, z: Number.POSITIVE_INFINITY, kind: K.DIMPLES, intensity: 0.6, tick: 0n });
    made.push({ x: 0, z: 30, kind: K.DIMPLES, intensity: Number.NaN, tick: 0n });
    frame();
    expect(shown).toEqual([]);
    expect(made.counts).toMatchObject({ received: 3, notANumber: 3, shown: 0 });
  });

  it('ignores and counts a sign that is not on the water: on the bank, far away, absurdly far away', () => {
    const { made, shown, frame } = intake();
    const spawn = world.spawnPoints[0]!;
    made.push({ x: spawn.x, z: spawn.z, kind: K.BUBBLES, intensity: 0.6, tick: 0n });
    made.push({ x: 500, z: 60, kind: K.BUBBLES, intensity: 0.6, tick: 0n });
    made.push({ x: 3e38, z: -3e38, kind: K.BUBBLES, intensity: 0.6, tick: 0n });
    // Exactly on the shoreline is not water either.
    made.push({ x: world.lake.centerX + world.lake.radiusX, z: world.lake.centerZ, kind: K.BUBBLES, intensity: 0.6, tick: 0n });
    frame();
    expect(shown).toEqual([]);
    expect(made.counts).toMatchObject({ notOnWater: 4, shown: 0 });
  });

  it('on a channel, takes signs on the open water and ignores those on the bank, past the ends or on a solid', async () => {
    const channel = await flatChannelZone();
    const { originX: x0, originZ: z0, lengthM, widthM } = channel.world.channel;
    const made = new SignIntake(channel.world, { maxQueued: 8, maxPerFrame: 8, maxAgeS: 2 });
    const shown: AcceptedSign[] = [];
    const at = (s: number, n: number) => made.push({ x: x0 + s, z: z0 + n, kind: K.DIMPLES, intensity: 0.6, tick: 0n });
    at(30, 5); // open water
    at(73.5, 12); // beyond the groyne, still water
    at(73.5, 3); // on the groyne (s 72..75, n 0..7)
    at(30, -3); // on the bank
    at(-2, 10); // past the upstream end
    at(lengthM + 2, 10); // past the downstream end
    at(30, widthM); // exactly on the far edge
    made.drain((sign) => shown.push({ ...sign }));
    expect(shown.map((sign) => [sign.x - x0, sign.z - z0])).toEqual([
      [30, 5],
      [73.5, 12],
    ]);
    expect(made.counts).toMatchObject({ notOnWater: 5, shown: 2 });
  });

  it('ignores and counts a kind it does not know, so a newer server does not break it', () => {
    const { made, shown, frame } = intake();
    made.push({ ...water, kind: K.UNSPECIFIED, intensity: 0.6, tick: 0n });
    made.push({ ...water, kind: 9, intensity: 0.6, tick: 0n });
    made.push({ ...water, kind: -1, intensity: 0.6, tick: 0n });
    frame();
    expect(shown).toEqual([]);
    expect(made.counts.unknownKind).toBe(3);
  });

  it('keeps intensity inside 0..1', () => {
    const { made, shown, frame } = intake();
    made.push({ ...water, kind: K.SWIRL, intensity: 7, tick: 0n });
    made.push({ ...water, kind: K.SWIRL, intensity: -2, tick: 0n });
    frame();
    expect(shown.map((sign) => sign.intensity)).toEqual([1, 0]);
  });

  it('spreads a burst over frames and drops what does not fit in the queue', () => {
    const { made, shown, frame } = intake(8, 3);
    for (let i = 0; i < 500; i++) made.push({ x: i % 5, z: 30, kind: K.BUBBLES, intensity: 0.6, tick: 0n });
    expect(made.queued).toBe(8);
    expect(made.counts).toMatchObject({ received: 500, dropped: 492 });
    frame();
    expect(shown).toHaveLength(3);
    frame();
    frame();
    frame();
    expect(shown).toHaveLength(8);
    // The newest are kept, in order: the oldest made room (signs 492..499).
    expect(shown.map((sign) => sign.x)).toEqual([2, 3, 4, 0, 1, 2, 3, 4]);
    // Room again afterwards.
    made.push({ ...water, kind: K.DIMPLES, intensity: 0.6, tick: 0n });
    frame();
    expect(shown).toHaveLength(9);
  });

  it('shows nothing after the game has stopped, and forgets what was waiting', () => {
    const { made, shown, frame } = intake();
    made.push({ ...water, kind: K.DIMPLES, intensity: 0.6, tick: 0n });
    made.stop();
    made.push({ ...water, kind: K.DIMPLES, intensity: 0.6, tick: 0n });
    frame();
    expect(shown).toEqual([]);
    expect(made.counts.whileStopped).toBe(1);
    expect(made.queued).toBe(0);
  });

  it('clear drops what is waiting but keeps accepting, as after a lost connection', () => {
    const { made, shown, frame } = intake();
    made.push({ ...water, kind: K.DIMPLES, intensity: 0.6, tick: 0n });
    made.clear();
    frame();
    expect(shown).toEqual([]);
    made.push({ ...water, kind: K.SWIRL, intensity: 0.6, tick: 0n });
    frame();
    expect(shown.map((sign) => sign.kind)).toEqual(['swirl']);
  });

  it('drops a sign older than maxAgeS against the newest server tick, on arrival and while waiting', () => {
    const { made, shown, frame } = intake(8, 3);
    const tickSeconds = 1 / 20;
    made.noteServerTick(1000, tickSeconds);
    // 2 s = 40 ticks. Exactly 40 old is still shown, 41 is not.
    made.push({ ...water, kind: K.DIMPLES, intensity: 0.6, tick: 960n });
    made.push({ ...water, kind: K.BUBBLES, intensity: 0.6, tick: 959n });
    made.push({ ...water, kind: K.SWIRL, intensity: 0.6, tick: 1000n });
    expect(made.counts.stale).toBe(1);
    expect(made.queued).toBe(2);
    // Time passes on the server before the next frame: the first sign goes stale while waiting.
    made.noteServerTick(1001, tickSeconds);
    frame();
    expect(shown.map((sign) => sign.kind)).toEqual(['swirl']);
    expect(made.counts).toMatchObject({ stale: 2, shown: 1 });
    // The server tick never goes backwards, and a sign is itself news of the newest tick.
    made.noteServerTick(10, tickSeconds);
    made.push({ ...water, kind: K.DIMPLES, intensity: 0.6, tick: 5000n });
    made.push({ ...water, kind: K.SWIRL, intensity: 0.6, tick: 1001n });
    frame();
    expect(shown.map((sign) => sign.kind)).toEqual(['swirl', 'dimples']);
    expect(made.counts.stale).toBe(3);
  });

  it('a tab hidden for minutes does not burst old signs on return', () => {
    const { made, shown, frame } = intake(32, 6);
    const tickSeconds = 1 / 20;
    made.noteServerTick(100, tickSeconds);
    made.push({ ...water, kind: K.DIMPLES, intensity: 0.6, tick: 100n });
    made.setHidden(true);
    expect(made.queued).toBe(0);
    // Three minutes of signs arrive while hidden: none are kept.
    for (let tick = 101; tick < 100 + 180 * 20; tick += 10) made.push({ ...water, kind: K.BUBBLES, intensity: 0.6, tick: BigInt(tick) });
    frame();
    expect(shown).toEqual([]);
    expect(made.queued).toBe(0);
    expect(made.counts.whileHidden).toBe(360);
    made.setHidden(false);
    made.noteServerTick(3700, tickSeconds);
    made.push({ ...water, kind: K.SWIRL, intensity: 0.6, tick: 3700n });
    frame();
    expect(shown.map((sign) => sign.kind)).toEqual(['swirl']);
  });

  it('clear forgets the newest tick: a restarted server counting from 1 again is not stale', () => {
    const { made, shown, frame } = intake(256, 256);
    made.noteServerTick(72000, 1 / 20);
    made.clear();
    // The new server's ticks, one sign per tick, each shown in the frame after it.
    for (let tick = 1; tick <= 200; tick++) {
      made.noteServerTick(tick, 1 / 20);
      made.push({ ...water, kind: K.DIMPLES, intensity: 0.6, tick: BigInt(tick) });
      frame();
    }
    expect(made.counts.stale).toBe(0);
    expect(shown).toHaveLength(200);
  });

  it('judges no sign too old until the tick length is known', () => {
    const { made, shown, frame } = intake();
    made.noteServerTick(100000, 0);
    made.push({ ...water, kind: K.DIMPLES, intensity: 0.6, tick: 1n });
    frame();
    expect(shown).toHaveLength(1);
  });
});

const sign = (kind: SignKind, intensity = 0.6, x = 0, z = 30): AcceptedSign => ({ kind, x, z, intensity, tick: 0 });
const field = (level: 'low' | 'high' = 'high') => new SignField(level, createRng(5));
const shapes = (f: SignField) => [0, 1, 2, 3, 4].map((type) => f.activeOf(type as 0 | 1 | 2 | 3 | 4));
/** Runs the field for `seconds` at `fps`, calling `each` after every frame. */
function run(f: SignField, seconds: number, fps = 60, each?: () => void) {
  for (let t = 0; t < seconds; t += 1 / fps) {
    f.update(1 / fps);
    each?.();
  }
}

describe('SignField: what each kind is made of', () => {
  it('builds the three kinds from different shapes, in both quality presets', () => {
    for (const level of ['high', 'low'] as const) {
      const dimples = field(level);
      dimples.spawn(sign('dimples'));
      const bubbles = field(level);
      bubbles.spawn(sign('bubbles'));
      const swirl = field(level);
      swirl.spawn(sign('swirl'));
      const low = level === 'low';
      // [small rings, wide rings, bubbles, foam, crescents]
      expect(shapes(dimples)).toEqual([low ? 3 : 5, 0, 0, 0, 0]);
      expect(shapes(bubbles)).toEqual([0, 0, low ? 8 : 14, 1, 0]);
      expect(shapes(swirl)).toEqual([0, 1, 0, 0, 1]);
      // No shape is shared between two kinds, so they cannot be mistaken for one another.
      const used = [dimples, bubbles, swirl].map((f) => shapes(f).map((count) => count > 0));
      for (let type = 0; type < 5; type++) expect(used.filter((kind) => kind[type]).length).toBeLessThanOrEqual(1);
    }
  });

  it('dimples: tiny rings in a small cluster, each gone within about half a second, all within a second and a half', () => {
    const f = field();
    f.spawn(sign('dimples', 0.6, 10, 40));
    const start = f.offsets[ELEMENT.smallRing]!;
    let largest = 0;
    let lastVisibleAt = 0;
    let time = 0;
    run(f, 3, 60, () => {
      time += 1 / 60;
      for (let i = start; i < start + POOL_SIZES[ELEMENT.smallRing]!; i++) {
        if (f.active[i] && f.visibility[i]! > 0) {
          largest = Math.max(largest, f.scale[i]!);
          lastVisibleAt = time;
          expect(Math.hypot(f.x[i]! - 10, f.z[i]! - 40)).toBeLessThanOrEqual(signLook.dimples.clusterM * sizeFor(0.6) + 1e-6);
        }
      }
    });
    expect(largest).toBeLessThan(0.45);
    expect(largest).toBeGreaterThan(0.3);
    expect(lastVisibleAt).toBeGreaterThan(0.9);
    expect(lastVisibleAt).toBeLessThan(1.4);
    expect(f.activeCount).toBe(0);
  });

  it('bubbles: a patch that keeps producing small bubbles for a couple of seconds', () => {
    const f = field();
    f.spawn(sign('bubbles'));
    const start = f.offsets[ELEMENT.bubble]!;
    const visibleAt: number[] = [];
    let time = 0;
    let largest = 0;
    run(f, 4, 60, () => {
      time += 1 / 60;
      let visible = 0;
      for (let i = start; i < start + POOL_SIZES[ELEMENT.bubble]!; i++) {
        if (f.active[i] && f.visibility[i]! > 0.05) {
          visible++;
          largest = Math.max(largest, f.scale[i]!);
        }
      }
      if (visible > 0) visibleAt.push(time);
    });
    // Bubbles are on the water from the start until past two seconds, never as one flash.
    expect(visibleAt[0]).toBeLessThan(0.3);
    expect(visibleAt.at(-1)!).toBeGreaterThan(2);
    expect(visibleAt.at(-1)!).toBeLessThan(2.9);
    expect(largest).toBeLessThan(0.12);
    expect(f.activeCount).toBe(0);
  });

  it('swirl: one ring that spreads slowly and wide, with a crescent that turns', () => {
    const f = field();
    f.spawn(sign('swirl'));
    const ring = f.offsets[ELEMENT.wideRing]!;
    const crescent = f.offsets[ELEMENT.crescent]!;
    const startRotation = f.rotation[crescent]!;
    run(f, 1.4);
    expect(f.scale[ring]).toBeGreaterThan(1.5);
    expect(f.scale[ring]).toBeLessThan(2.4);
    expect(Math.abs(f.rotation[crescent]! - startRotation)).toBeCloseTo(signLook.swirl.spinRadS * 1.4, 1);
    // Still there when dimples would long be gone.
    expect(f.active[ring]).toBe(1);
    run(f, 1.6);
    expect(f.activeCount).toBe(0);
  });
});

describe('SignField: intensity', () => {
  it('makes a sign larger and brighter', () => {
    expect(sizeFor(0.6)).toBeCloseTo(1, 9);
    expect(sizeFor(1)).toBeGreaterThan(sizeFor(0.6) * 1.25);
    expect(alphaFor(1)).toBe(1);
    expect(alphaFor(0.6)).toBeLessThan(0.8);
    for (const kind of ['dimples', 'bubbles', 'swirl'] as const) {
      const peak = (intensity: number) => {
        const f = field();
        f.spawn(sign(kind, intensity));
        let scale = 0;
        let visibility = 0;
        run(f, 3, 60, () => {
          for (let i = 0; i < f.slotCount; i++) {
            if (!f.active[i]) continue;
            scale = Math.max(scale, f.scale[i]!);
            visibility = Math.max(visibility, f.visibility[i]!);
          }
        });
        return { scale, visibility };
      };
      const weak = peak(0.2);
      const normal = peak(0.6);
      const strong = peak(1);
      expect(normal.scale).toBeGreaterThan(weak.scale);
      expect(strong.scale).toBeGreaterThan(normal.scale);
      expect(normal.visibility).toBeGreaterThan(weak.visibility);
      expect(strong.visibility).toBeGreaterThan(normal.visibility);
    }
  });

  it('a startled fish is clearly more violent than a normal swirl: wider, faster, with a second ring and a splash of small ones', () => {
    for (const level of ['high', 'low'] as const) {
      const normal = field(level);
      normal.spawn(sign('swirl', 0.6));
      const spooked = field(level);
      spooked.spawn(sign('swirl', 1));
      expect(shapes(normal)).toEqual([0, 1, 0, 0, 1]);
      expect(shapes(spooked)).toEqual([signLook.swirl.splashRings, 2, 0, 0, 1]);
      const widest = (f: SignField) => {
        let widest = 0;
        const ring = f.offsets[ELEMENT.wideRing]!;
        run(f, 3, 60, () => {
          for (let i = ring; i < ring + 2; i++) if (f.active[i]) widest = Math.max(widest, f.scale[i]!);
        });
        return widest;
      };
      const turn = (f: SignField) => {
        const crescent = f.offsets[ELEMENT.crescent]!;
        const before = f.rotation[crescent]!;
        f.update(0.5);
        return Math.abs(f.rotation[crescent]! - before);
      };
      expect(turn(spooked)).toBeGreaterThan(turn(normal) * 2);
      expect(widest(spooked)).toBeGreaterThan(widest(normal) * 1.8);
    }
    // Just under the threshold it is still a normal swirl.
    const almost = field();
    almost.spawn(sign('swirl', signLook.violentFrom - 0.01));
    expect(shapes(almost)).toEqual([0, 1, 0, 0, 1]);
  });
});

describe('SignField: limits', () => {
  it('never uses more than its pools, whatever arrives', () => {
    const rng = createRng(9);
    const f = field();
    const kinds = ['dimples', 'bubbles', 'swirl'] as const;
    for (let frame = 0; frame < 600; frame++) {
      // Far more than the intake would ever pass on: 20 signs every frame.
      for (let i = 0; i < 20; i++) f.spawn(sign(kinds[Math.floor(rng() * 3)]!, rng(), rng() * 40 - 20, 20 + rng() * 40));
      f.update(1 / 60);
      const counts = shapes(f);
      for (let type = 0; type < 5; type++) expect(counts[type]).toBeLessThanOrEqual(POOL_SIZES[type]!);
      expect(f.activeCount).toBeLessThanOrEqual(f.slotCount);
    }
    expect(f.slotCount).toBe(POOL_SIZES.reduce((sum, size) => sum + size, 0));
    // Everything ends by itself.
    run(f, 4);
    expect(f.activeCount).toBe(0);
    for (let i = 0; i < f.slotCount; i++) expect(f.visibility[i]).toBe(0);
  });

  it('keeps every number finite and every opacity inside 0..1, at any frame rate and for nonsense frame times', () => {
    for (const fps of [144, 60, 4]) {
      const f = field();
      f.spawn(sign('dimples'));
      f.spawn(sign('bubbles', 1));
      f.spawn(sign('swirl', 1));
      run(f, 4, fps, () => {
        for (let i = 0; i < f.slotCount; i++) {
          expect(Number.isFinite(f.scale[i]!) && Number.isFinite(f.rotation[i]!)).toBe(true);
          expect(f.visibility[i]).toBeGreaterThanOrEqual(0);
          expect(f.visibility[i]).toBeLessThanOrEqual(1);
        }
      });
      expect(f.activeCount).toBe(0);
    }
    const odd = field();
    odd.spawn(sign('swirl'));
    for (const dt of [Number.NaN, -1, 0, Number.POSITIVE_INFINITY]) odd.update(dt);
    expect(odd.activeOf(ELEMENT.wideRing)).toBe(1);
    odd.update(60);
    expect(odd.activeCount).toBe(0);
  });

  it('clear takes everything off the water at once', () => {
    const f = field();
    f.spawn(sign('bubbles'));
    f.spawn(sign('swirl', 1));
    f.update(0.5);
    expect(f.activeCount).toBeGreaterThan(10);
    f.clear();
    expect(f.activeCount).toBe(0);
    expect(Array.from(f.visibility).every((value) => value === 0)).toBe(true);
  });

  it('a trail of bubble signs is several separate patches alive at once, not one', () => {
    // A carp coming to the float: a patch every 3 to 5 s would never overlap; the fake sends one a second.
    const f = field();
    const foam = f.offsets[ELEMENT.foam]!;
    for (let i = 0; i < 3; i++) {
      f.spawn(sign('bubbles', 0.6, i * 1.1, 30));
      run(f, i < 2 ? 1 : 0.3);
    }
    const patches: number[] = [];
    for (let i = foam; i < foam + POOL_SIZES[ELEMENT.foam]!; i++) if (f.active[i]) patches.push(f.x[i]!);
    expect(patches.map((x) => +x.toFixed(1))).toEqual([0, 1.1, 2.2]);
  });
});

describe('signSound', () => {
  const sound = (kind: SignKind, intensity: number, dx: number, dz: number, yaw = 0, ownFloatM: number | null = null) => ({
    ...signSound(kind, intensity, dx, dz, yaw, ownFloatM, { gain: 0, pan: 0 }),
  });

  it('is quiet even right next to the player, and quieter with distance', () => {
    for (const kind of ['dimples', 'bubbles', 'swirl'] as const) {
      const near = sound(kind, 1, 0, 0.1).gain;
      expect(near).toBeLessThanOrEqual(0.1);
      expect(near).toBeCloseTo(signAudioConfig.baseGain[kind], 3);
      let previous = near;
      for (const distance of [0.25, 0.5, 0.75, 1].map((share) => share * SIGN_VIEW_M)) {
        const gain = sound(kind, 1, 0, distance).gain;
        expect(gain).toBeLessThan(previous);
        previous = gain;
      }
      expect(sound(kind, 1, 0, signAudioConfig.halfGainM).gain).toBeCloseTo(near / 2, 3);
    }
  });

  it('is heard wherever rule G1 sends a sign: near the player, or near their own float on the water', () => {
    // These numbers are from fishing.json; the cases below rely on viewM 20 and floatViewM 6 only loosely.
    expect(SIGN_FLOAT_VIEW_M).toBeGreaterThan(2);
    expect(SIGN_VIEW_M).toBeLessThan(28);
    // Float cast 27 m straight ahead; the sign is 28 m away but 2 m beyond the float. 28 m is past viewM.
    const floatM = 27;
    const signAhead = { dx: 1, dz: Math.sqrt(28 * 28 - 1) };
    expect(Math.hypot(signAhead.dx, signAhead.dz - floatM)).toBeLessThan(SIGN_FLOAT_VIEW_M);
    expect(sound('bubbles', 0.6, signAhead.dx, signAhead.dz, 0, floatM).gain).toBeGreaterThan(0);
    // Without a float on the water (not fishing, or the float still flying) the same sign is silent.
    expect(sound('bubbles', 0.6, signAhead.dx, signAhead.dz, 0, null).gain).toBe(0);
    // Far from both the player and the float: silent.
    const farM = floatM + SIGN_FLOAT_VIEW_M + 0.5;
    expect(sound('bubbles', 0.6, 0, farM, 0, floatM).gain).toBe(0);
    // Within viewM of the player is heard whether or not there is a float, and wherever it is.
    expect(sound('bubbles', 0.6, 0, SIGN_VIEW_M - 0.1, 0, null).gain).toBeGreaterThan(0);
    expect(sound('bubbles', 0.6, 0, SIGN_VIEW_M - 0.1, 0, 3).gain).toBeGreaterThan(0);
    expect(sound('bubbles', 0.6, 0, SIGN_VIEW_M + 0.1, 0, null).gain).toBe(0);
    // The limit itself.
    expect(signSilentBeyondM(null)).toBe(SIGN_VIEW_M);
    expect(signSilentBeyondM(3)).toBe(SIGN_VIEW_M);
    expect(signSilentBeyondM(floatM)).toBe(floatM + SIGN_FLOAT_VIEW_M);
    expect(signSilentBeyondM(Number.NaN)).toBe(SIGN_VIEW_M);
  });

  it('hears a sign near a float beyond view on the tick its result arrived, and through the fight, as the server sends them', () => {
    // A float 24 m out, beyond viewM. The swirl of a fish that bolted is sent after the result of that tick.
    const view = new FishingViewState();
    const at = (phase: FishingPhase) => create(FishingStateSchema, { playerId: 1, phase, floatX: 0, floatZ: 24 });
    view.castSent();
    view.apply({ kind: 'snapshot', serverTick: 9, atMs: 0, self: at(FishingPhase.CASTING) });
    view.apply({ kind: 'snapshot', serverTick: 10, atMs: 0, self: at(FishingPhase.BITING) });
    view.apply({ kind: 'result', result: create(FishingResultSchema, { playerId: 1, outcome: FishingResult_Outcome.MISS_EARLY }) });
    view.apply({ kind: 'snapshot', serverTick: 11, atMs: 0, self: null });
    // The swirl, 2.5 m beyond the float: 26.5 m from the player at the origin.
    const heard = (tick: number) => {
      const float = view.ownFloatAt(tick);
      return sound('swirl', 1, 0, 26.5, 0, float ? Math.hypot(float.x, float.z) : null).gain;
    };
    expect(view.status).toBe('idle');
    expect(heard(11)).toBeGreaterThan(0);
    expect(heard(12)).toBe(0);
    // In a fight the float still counts.
    const fight = new FishingViewState();
    fight.castSent();
    fight.apply({ kind: 'snapshot', serverTick: 30, atMs: 0, self: at(FishingPhase.FIGHTING) });
    const float = fight.ownFloatAt(30)!;
    expect(sound('bubbles', 0.6, 0, 26.5, 0, Math.hypot(float.x, float.z)).gain).toBeGreaterThan(0);
  });

  it('is louder for a stronger sign', () => {
    expect(sound('swirl', 1, 0, 10).gain).toBeGreaterThan(sound('swirl', 0.6, 0, 10).gain * 1.3);
    expect(sound('swirl', 0, 0, 10).gain).toBeGreaterThan(0);
  });

  it('pans to the side the sign is on, as the camera sees it', () => {
    // Camera looks along +z: +x is to the right.
    expect(sound('bubbles', 0.6, 12, 10).pan).toBe(1);
    expect(sound('bubbles', 0.6, -6, 10).pan).toBeCloseTo(-0.5, 9);
    expect(sound('bubbles', 0.6, 0, 20).pan).toBeCloseTo(0, 9);
    // Camera turned to look along +x: +z is now to the left.
    expect(sound('bubbles', 0.6, 0, 6, Math.PI / 2).pan).toBeCloseTo(-0.5, 9);
    expect(sound('bubbles', 0.6, 10, 0, Math.PI / 2).pan).toBeCloseTo(0, 9);
    // Looking back along -z: +x is to the left.
    expect(sound('bubbles', 0.6, 6, -10, Math.PI).pan).toBeCloseTo(-0.5, 9);
  });

  it('plays nothing for numbers that are not numbers', () => {
    expect(sound('swirl', Number.NaN, 0, 5)).toEqual({ gain: 0, pan: 0 });
    expect(sound('swirl', 1, Number.NaN, 5)).toEqual({ gain: 0, pan: 0 });
    expect(sound('swirl', 1, 0, 5, Number.NaN)).toEqual({ gain: 0, pan: 0 });
  });
});
