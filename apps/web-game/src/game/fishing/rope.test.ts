import { describe, expect, it } from 'vitest';
import { createRng } from '../world/rng';
import { groundHeight, WATER_LEVEL } from '../world/terrain';
import { loadZone, DEFAULT_ZONE_ID } from '../world/zone';
import { fishingConfig } from './fishingConfig';
import { loadDefaultGear } from './gear';
import { fillRodPath, rodBend, tipFlexWeight } from './rodShape';
import { fightSlack, RopeSolver, tautness, type Point3 } from './rope';

const zone = loadZone(DEFAULT_ZONE_ID);
const cfg = fishingConfig.line;
const ground = (x: number, z: number) => groundHeight(zone.world, x, z);
const spawn = zone.world.spawnPoints[3]!;

const make = (floor: (x: number, z: number) => number = ground) => new RopeSolver(cfg, floor, WATER_LEVEL);
/** Rod tip above an angler at the spawn point, and a float `distance` out on the water. */
const tipAt = (): Point3 => ({ x: spawn.x, y: ground(spawn.x, spawn.z) + 3.6, z: spawn.z + 1.5 });
const floatAt = (distance: number, sideways = 0): Point3 => ({ x: spawn.x + sideways, y: WATER_LEVEL, z: spawn.z + distance });

function segments(rope: RopeSolver): number[] {
  const p = rope.positions;
  const out: number[] = [];
  for (let i = 0; i < rope.pointCount - 1; i++) {
    out.push(Math.hypot(p[i * 3 + 3]! - p[i * 3]!, p[i * 3 + 4]! - p[i * 3 + 1]!, p[i * 3 + 5]! - p[i * 3 + 2]!));
  }
  return out;
}
const total = (rope: RopeSolver) => segments(rope).reduce((sum, length) => sum + length, 0);
const span = (a: Point3, b: Point3) => Math.hypot(a.x - b.x, a.y - b.y, a.z - b.z);
const allFinite = (rope: RopeSolver) => rope.positions.every((value) => Number.isFinite(value));

/** Every point is above the ground and on or above the water surface. */
function expectAboveFloor(rope: RopeSolver, floor: (x: number, z: number) => number = ground) {
  const p = rope.positions;
  for (let i = 1; i < rope.pointCount - 1; i++) {
    const x = p[i * 3]!;
    const y = p[i * 3 + 1]!;
    const z = p[i * 3 + 2]!;
    // Positions are float32; allow that much.
    expect(y).toBeGreaterThanOrEqual(Math.max(floor(x, z) + cfg.groundClearanceM, WATER_LEVEL + cfg.waterClearanceM) - 1e-4);
  }
}

function lowestBelowChord(rope: RopeSolver, a: Point3, b: Point3): number {
  const p = rope.positions;
  let sag = 0;
  for (let i = 0; i < rope.pointCount; i++) {
    const u = i / (rope.pointCount - 1);
    sag = Math.max(sag, a.y + (b.y - a.y) * u - p[i * 3 + 1]!);
  }
  return sag;
}

function settle(rope: RopeSolver, a: Point3, b: Point3, slack: number, seconds = 3, dt = 1 / 60, taut = 0) {
  for (let t = 0; t < seconds; t += dt) rope.update(dt, a, b, slack, taut);
}

describe('RopeSolver', () => {
  it('rejects a rope with too few segments', () => {
    expect(() => new RopeSolver({ ...cfg, segments: 1 }, ground, WATER_LEVEL)).toThrow(RangeError);
  });

  it('keeps its ends exactly on the rod tip and the float', () => {
    const rope = make();
    const a = tipAt();
    const b = floatAt(18);
    settle(rope, a, b, 0.05, 1);
    const p = rope.positions;
    const last = (rope.pointCount - 1) * 3;
    expect([p[0], p[1], p[2]]).toEqual([Math.fround(a.x), Math.fround(a.y), Math.fround(a.z)]);
    expect([p[last], p[last + 1], p[last + 2]]).toEqual([Math.fround(b.x), Math.fround(b.y), Math.fround(b.z)]);
  });

  it('sags when slack and straightens when taut', () => {
    const a = tipAt();
    const b = floatAt(18);
    const loose = make();
    settle(loose, a, b, cfg.slackFightLoose);
    // As the scene draws a tight line: almost no extra length, fully taut.
    const taut = make();
    settle(taut, a, b, cfg.slackFightTaut, 3, 1 / 60, 1);
    // A rope 0.2 % longer than its 18 m span can hang about 0.5 m at most (span * sqrt(3 * slack / 8)).
    const geometric = span(a, b) * Math.sqrt((3 * cfg.slackFightTaut) / 8);
    expect(lowestBelowChord(taut, a, b)).toBeLessThan(geometric * 1.5);
    const looseSag = lowestBelowChord(loose, a, b);
    const tautSag = lowestBelowChord(taut, a, b);
    expect(looseSag).toBeGreaterThan(0.8);
    expect(tautSag).toBeLessThan(looseSag / 2.5);
    // More slack, more sag, all the way.
    let previous = tautSag;
    for (const slack of [0.01, 0.03, 0.05]) {
      const rope = make();
      settle(rope, a, b, slack);
      const sag = lowestBelowChord(rope, a, b);
      expect(sag).toBeGreaterThan(previous);
      previous = sag;
    }
  });

  it('a line that goes taut comes straight within a second, also at 5 frames per second', () => {
    for (const fps of [60, 5]) {
      const rope = make();
      const a = tipAt();
      const b = floatAt(22);
      // Slack and lying on the water first, as while waiting for a bite.
      settle(rope, a, b, 0.07, 4, 1 / fps);
      expect(lowestBelowChord(rope, a, b)).toBeGreaterThan(1.5);
      // The fish is hooked and pulls: tension well above the taut threshold.
      settle(rope, a, b, cfg.slackFightTaut, 1, 1 / fps, 1);
      expect(lowestBelowChord(rope, a, b)).toBeLessThan(0.6);
    }
    // Without tension the same second leaves it hanging: the straightening comes from `taut` alone.
    const rope = make();
    const a = tipAt();
    const b = floatAt(22);
    settle(rope, a, b, 0.07, 4);
    settle(rope, a, b, 0.07, 1, 1 / 60, 0);
    expect(lowestBelowChord(rope, a, b)).toBeGreaterThan(1.5);
  });

  it('keeps a taut line close to straight while the fish runs and swerves, at 60 and at 4 frames per second', () => {
    for (const fps of [60, 10, 4]) {
      const rope = make();
      const a = tipAt();
      settle(rope, a, floatAt(20), 0.07, 3, 1 / fps);
      let worst = 0;
      for (let t = 0; t < 4; t += 1 / fps) {
        // 2 m/s away and swinging 4 m to either side.
        const b = floatAt(20 + t * 2, Math.sin(t) * 4);
        rope.update(1 / fps, a, b, cfg.slackFightTaut, 1);
        if (t <= 1) continue;
        const p = rope.positions;
        for (let i = 0; i < rope.pointCount; i++) {
          const u = i / (rope.pointCount - 1);
          // Below the straight line (sag) or above it (left behind where the line used to be).
          worst = Math.max(worst, Math.abs(a.y + (b.y - a.y) * u - p[i * 3 + 1]!));
        }
      }
      expect(worst).toBeLessThan(0.6);
    }
  });

  it('runs at most `maxStepsPerFrame` steps for one frame, however long the frame was', () => {
    const rope = make();
    const a = tipAt();
    const b = floatAt(15);
    rope.update(1 / 60, a, b, 0.05);
    const before = rope.stepsRun;
    rope.update(3600, a, b, 0.05);
    expect(rope.stepsRun - before).toBe(cfg.maxStepsPerFrame);
    // The time that was dropped is not made up later.
    rope.update(1 / 60, a, b, 0.05);
    expect(rope.stepsRun - before).toBe(cfg.maxStepsPerFrame + 1);
    // And frames shorter than a step add up to steps.
    const start = rope.stepsRun;
    for (let i = 0; i < 240; i++) rope.update(1 / 240, a, b, 0.05);
    expect(rope.stepsRun - start).toBeGreaterThanOrEqual(59);
    expect(rope.stepsRun - start).toBeLessThanOrEqual(61);
  });

  it('settles with every segment at most a little over its rest length', () => {
    for (const [distance, slack] of [[12, 0.05], [25, 0.002], [25, 0.07], [3, 0.02], [45, 0.01]] as const) {
      const rope = make();
      const a = tipAt();
      const b = floatAt(distance);
      // 3 m from the spawn point is still beach: an end there lies on the ground, not at water level under it.
      b.y = Math.max(b.y, ground(b.x, b.z) + cfg.groundClearanceM);
      settle(rope, a, b, slack, 4);
      const rest = (span(a, b) * (1 + slack)) / cfg.segments;
      const longest = Math.max(...segments(rope));
      expect(longest).toBeLessThanOrEqual(rest * 1.1);
      expect(total(rope)).toBeLessThanOrEqual(span(a, b) * (1 + slack) * 1.03);
      expect(total(rope)).toBeGreaterThanOrEqual(span(a, b) - 1e-3);
    }
  });

  it('never goes under the ground or under the water, over the beach and over open water', () => {
    const rope = make();
    const a = tipAt();
    // A very slack line across the beach: it lies on the ground and on the water.
    for (const [distance, slack] of [[8, 0.5], [20, 0.3], [6, 1]] as const) {
      settle(rope, a, floatAt(distance), slack, 3);
      expectAboveFloor(rope);
    }
    // And along the bank, where the ground is above the water all the way.
    const along = { x: spawn.x + 12, y: ground(spawn.x + 12, spawn.z - 3) + 0.1, z: spawn.z - 3 };
    settle(rope, a, along, 0.6, 3);
    expectAboveFloor(rope);
  });

  it('stays finite and inside a sane volume when the ends jump', () => {
    const rng = createRng(11);
    const rope = make();
    let a = tipAt();
    let b = floatAt(15);
    for (let frame = 0; frame < 1500; frame++) {
      if (frame % 7 === 0) {
        // Jumps of every size: under the reset threshold (whip) and over it (teleport).
        const reach = frame % 3 === 0 ? 60 : cfg.resetJumpM * 0.9;
        b = floatAt(5 + rng() * 40 + (rng() - 0.5) * reach, (rng() - 0.5) * reach);
        b.y = WATER_LEVEL;
        a = { ...tipAt(), x: spawn.x + (rng() - 0.5) * (frame % 5 === 0 ? 8 : 1) };
      }
      rope.update(1 / 60, a, b, rng() * 0.1);
      expect(allFinite(rope)).toBe(true);
      const p = rope.positions;
      const reach = span(a, b) * 1.2 + 30;
      for (let i = 0; i < rope.pointCount; i++) {
        expect(Math.hypot(p[i * 3]! - a.x, p[i * 3 + 1]! - a.y, p[i * 3 + 2]! - a.z)).toBeLessThan(reach);
      }
      expectAboveFloor(rope);
    }
    expect(rope.resets).toBeGreaterThan(10);
    // Left alone afterwards it settles back to a proper rope.
    settle(rope, a, b, 0.03, 4);
    const rest = (span(a, b) * 1.03) / cfg.segments;
    expect(Math.max(...segments(rope))).toBeLessThanOrEqual(rest * 1.1);
  });

  it('re-lays the rope when an end teleports, instead of whipping across the lake', () => {
    const rope = make();
    const a = tipAt();
    settle(rope, a, floatAt(10), 0.05, 1);
    const before = rope.resets;
    const far = floatAt(40, 20);
    rope.update(1 / 60, a, far, 0.05);
    expect(rope.resets).toBe(before + 1);
    // Straight between the new ends at once: nothing is left behind at the old place.
    const longest = Math.max(...segments(rope));
    expect(longest).toBeLessThanOrEqual((span(a, far) / cfg.segments) * 1.05);
  });

  it('gives the same shape at 240, 60, 20 and 5 frames per second, and survives absurd frame times', () => {
    const a = tipAt();
    const b = floatAt(16);
    const sags: number[] = [];
    for (const fps of [240, 60, 20, 5]) {
      const rope = make();
      settle(rope, a, b, 0.05, 6, 1 / fps);
      expect(allFinite(rope)).toBe(true);
      sags.push(lowestBelowChord(rope, a, b));
      const rest = (span(a, b) * 1.05) / cfg.segments;
      expect(Math.max(...segments(rope))).toBeLessThanOrEqual(rest * 1.1);
    }
    for (const sag of sags) expect(sag).toBeCloseTo(sags[1]!, 1);

    const rope = make();
    for (const dt of [0, -1, 5, 3600, Number.NaN, Number.POSITIVE_INFINITY, 1e-9, 0.25]) {
      rope.update(dt, a, b, 0.05);
      expect(allFinite(rope)).toBe(true);
      expectAboveFloor(rope);
    }
  });

  it('follows a moving end without stretching far', () => {
    // A fish running at 4 m/s and a rod tip that sweeps: the ends move every frame.
    const rope = make();
    const a = tipAt();
    let worst = 0;
    for (let frame = 0; frame < 600; frame++) {
      const t = frame / 60;
      const b = floatAt(10 + t * 4, Math.sin(t * 1.3) * 5);
      const tip = { ...a, x: a.x + Math.sin(t * 2) * 0.6, y: a.y + Math.cos(t * 3) * 0.3 };
      rope.update(1 / 60, tip, b, 0.01);
      const rest = (span(tip, b) * 1.01) / cfg.segments;
      if (frame > 30) worst = Math.max(worst, Math.max(...segments(rope)) / rest);
    }
    expect(worst).toBeLessThan(1.25);
  });

  it('ignores non-finite ends and a nonsense slack', () => {
    const rope = make();
    const a = tipAt();
    const b = floatAt(12);
    settle(rope, a, b, 0.05, 1);
    const snapshot = Array.from(rope.positions);
    rope.update(1 / 60, { ...a, y: Number.NaN }, b, 0.05);
    rope.update(1 / 60, a, { ...b, x: Number.POSITIVE_INFINITY }, 0.05);
    expect(Array.from(rope.positions)).toEqual(snapshot);
    for (const slack of [Number.NaN, -5, 1e9, Number.POSITIVE_INFINITY]) {
      settle(rope, a, b, slack, 0.5);
      expect(allFinite(rope)).toBe(true);
      expect(total(rope)).toBeLessThanOrEqual(span(a, b) * 2.1);
    }
  });

  it('recovers when its own state is corrupted', () => {
    const rope = make();
    const a = tipAt();
    const b = floatAt(12);
    settle(rope, a, b, 0.05, 1);
    rope.positions[13] = Number.NaN;
    rope.update(1 / 60, a, b, 0.05);
    rope.update(1 / 60, a, b, 0.05);
    expect(allFinite(rope)).toBe(true);
  });
});

describe('tautness', () => {
  it('runs from 0 at the slack threshold to 1 at the taut tension and ignores nonsense', () => {
    expect(tautness(0, 2, 10)).toBe(0);
    expect(tautness(2, 2, 10)).toBe(0);
    expect(tautness(6, 2, 10)).toBeCloseTo(0.5, 12);
    expect(tautness(10, 2, 10)).toBe(1);
    expect(tautness(1e9, 2, 10)).toBe(1);
    expect(tautness(Number.NaN, 2, 10)).toBe(0);
    expect(tautness(5, 10, 10)).toBe(0);
  });
});

describe('fightSlack', () => {
  const g = loadDefaultGear();
  const slack = (tension: number) => fightSlack(tension, g.slackTensionN, cfg.tautTensionN, cfg.slackFightLoose, cfg.slackFightTaut);

  it('is loose below the slack threshold, straight from the taut tension up, monotonic between', () => {
    expect(slack(0)).toBe(cfg.slackFightLoose);
    expect(slack(g.slackTensionN)).toBe(cfg.slackFightLoose);
    expect(slack(cfg.tautTensionN)).toBeCloseTo(cfg.slackFightTaut, 12);
    expect(slack(500)).toBeCloseTo(cfg.slackFightTaut, 12);
    let previous = slack(0);
    for (let tension = 0.5; tension <= 15; tension += 0.5) {
      expect(slack(tension)).toBeLessThanOrEqual(previous);
      previous = slack(tension);
    }
    expect(slack(Number.NaN)).toBe(cfg.slackFightLoose);
    expect(slack(-3)).toBe(cfg.slackFightLoose);
  });
});

describe('rod shape', () => {
  const g = loadDefaultGear();
  const rod = fishingConfig.rod;
  const hand: Point3 = { x: 1, y: 1.4, z: 2 };
  const path = () => new Float32Array(rod.points * 3);

  it('bends in proportion to tension over rod power, within 0..1', () => {
    expect(rodBend(0, g.rodPowerN)).toBe(0);
    expect(rodBend(g.rodPowerN / 2, g.rodPowerN)).toBeCloseTo(0.5, 12);
    expect(rodBend(g.rodPowerN, g.rodPowerN)).toBe(1);
    expect(rodBend(g.rodPowerN * 9, g.rodPowerN)).toBe(1);
    expect(rodBend(-4, g.rodPowerN)).toBe(0);
    expect(rodBend(Number.NaN, g.rodPowerN)).toBe(0);
    expect(rodBend(10, 0)).toBe(0);
  });

  it('is straight and of the configured length with no tension', () => {
    const out = path();
    const tip: Point3 = { x: 0, y: 0, z: 0 };
    fillRodPath(out, tip, hand, 0.4, 0.9, 0, { x: 5, y: 0, z: 30 }, rod);
    expect(Math.hypot(tip.x - hand.x, tip.y - hand.y, tip.z - hand.z)).toBeCloseTo(rod.lengthM, 9);
    // Every point lies on the line from the butt to the tip.
    const bx = out[0]!, by = out[1]!, bz = out[2]!;
    const full = Math.hypot(tip.x - bx, tip.y - by, tip.z - bz);
    expect(full).toBeCloseTo(rod.lengthM + rod.buttM, 5);
    for (let i = 1; i < rod.points; i++) {
      const d1 = Math.hypot(out[i * 3]! - bx, out[i * 3 + 1]! - by, out[i * 3 + 2]! - bz);
      const d2 = Math.hypot(tip.x - out[i * 3]!, tip.y - out[i * 3 + 1]!, tip.z - out[i * 3 + 2]!);
      expect(d1 + d2).toBeCloseTo(full, 4);
    }
    expect([out[(rod.points - 1) * 3], out[(rod.points - 1) * 3 + 1]]).toEqual([Math.fround(tip.x), Math.fround(tip.y)]);
  });

  it('pulls the tip towards the line, further the harder the fish pulls, and never past the limit', () => {
    const end: Point3 = { x: 8, y: 0, z: 25 };
    const straight: Point3 = { x: 0, y: 0, z: 0 };
    fillRodPath(path(), straight, hand, 0, 0.95, 0, end, rod);
    let previous = 0;
    for (const bend of [0.25, 0.5, 0.75, 1, 3]) {
      const tip: Point3 = { x: 0, y: 0, z: 0 };
      fillRodPath(path(), tip, hand, 0, 0.95, bend, end, rod);
      const moved = Math.hypot(tip.x - straight.x, tip.y - straight.y, tip.z - straight.z);
      expect(moved).toBeCloseTo(Math.min(1, bend) * rod.maxTipPullM, 9);
      expect(moved).toBeGreaterThanOrEqual(previous);
      previous = moved;
      // Towards the line's far end: closer to it than the straight tip was.
      expect(Math.hypot(end.x - tip.x, end.y - tip.y, end.z - tip.z)).toBeLessThan(Math.hypot(end.x - straight.x, end.y - straight.y, end.z - straight.z));
    }
  });

  it('bends only the tip section with the bottom tip deflection: the blank and the handle stay still', () => {
    const end: Point3 = { x: 0, y: 0, z: 8 };
    const still = path();
    const stillTip: Point3 = { x: 0, y: 0, z: 0 };
    fillRodPath(still, stillTip, hand, 0.3, 0.6, 0, end, rod);
    for (const drop of [-0.22, -0.05, 0.05]) {
      const out = path();
      const tip: Point3 = { x: 0, y: 0, z: 0 };
      fillRodPath(out, tip, hand, 0.3, 0.6, 0, end, rod, drop);
      // The tip moves by exactly the deflection, straight up or down.
      expect(tip.y - stillTip.y).toBeCloseTo(drop, 9);
      expect([tip.x, tip.z]).toEqual([stillTip.x, stillTip.z]);
      const curve = rod.points - 1;
      let previous = 0;
      let previousStep = 0;
      for (let i = 0; i < rod.points; i++) {
        // x and z never move; y moves only in the flexing tip section.
        expect(out[i * 3]).toBe(still[i * 3]);
        expect(out[i * 3 + 2]).toBe(still[i * 3 + 2]);
        const moved = (out[i * 3 + 1]! - still[i * 3 + 1]!) / drop;
        if (i === 0) {
          expect(Math.abs(moved)).toBe(0); // the butt
          continue;
        }
        const u = (i - 1) / (curve - 1);
        if (u <= 1 - rod.tipFlexFraction) expect(Math.abs(moved)).toBe(0);
        // Growing towards the tip, and growing faster (no kink where the still part ends).
        expect(moved).toBeGreaterThanOrEqual(previous - 1e-6);
        expect(moved - previous).toBeGreaterThanOrEqual(previousStep - 1e-6);
        previousStep = moved - previous;
        previous = moved;
      }
      expect(previous).toBeCloseTo(1, 4); // Float32 path
      // More than half of the drop happens in the last tenth of the curve: the painted tip dips,
      // the blank behind it does not.
      const second = (out[(rod.points - 2) * 3 + 1]! - still[(rod.points - 2) * 3 + 1]!) / drop;
      expect(second).toBeLessThan(0.6);
    }
  });

  it('tipFlexWeight: 0 before the flexing section, 1 at the tip, finite for odd inputs', () => {
    expect(tipFlexWeight(0, 0.35)).toBe(0);
    expect(tipFlexWeight(0.65, 0.35)).toBe(0);
    expect(tipFlexWeight(1, 0.35)).toBe(1);
    expect(tipFlexWeight(0.825, 0.35)).toBeCloseTo(0.25, 12);
    expect(tipFlexWeight(1, 0)).toBe(1);
    expect(tipFlexWeight(0.9, 0)).toBe(0);
    expect(tipFlexWeight(0.5, Number.NaN)).toBe(0);
    expect(tipFlexWeight(0.5, 2)).toBeCloseTo(0.25, 12);
  });

  it('the tip deflection does not change the fight bend', () => {
    const end: Point3 = { x: 8, y: 0, z: 25 };
    const a = path();
    const b = path();
    const ta: Point3 = { x: 0, y: 0, z: 0 };
    const tb: Point3 = { x: 0, y: 0, z: 0 };
    fillRodPath(a, ta, hand, 0, 0.95, 0.7, end, rod);
    fillRodPath(b, tb, hand, 0, 0.95, 0.7, end, rod, 0);
    expect(b).toEqual(a);
    expect(tb).toEqual(ta);
    fillRodPath(b, tb, hand, 0, 0.95, 0.7, end, rod, Number.NaN);
    expect(b).toEqual(a);
  });

  it('keeps the handle where the hand is, and stays finite when the line end is the tip itself', () => {
    const out = path();
    const tip: Point3 = { x: 0, y: 0, z: 0 };
    fillRodPath(out, tip, hand, 1.2, 0.8, 1, { x: 9, y: 0, z: -4 }, rod);
    expect([out[3], out[4], out[5]]).toEqual([Math.fround(hand.x), Math.fround(hand.y), Math.fround(hand.z)]);
    const same: Point3 = { x: 0, y: 0, z: 0 };
    fillRodPath(out, same, hand, 0, 0.8, 0, { x: 0, y: 0, z: 0 }, rod);
    fillRodPath(out, tip, hand, 0, 0.8, 1, same, rod);
    expect(out.every((value) => Number.isFinite(value))).toBe(true);
    fillRodPath(out, tip, hand, 0, 0.8, 1, { x: Number.NaN, y: 0, z: 0 }, rod);
    expect(out.every((value) => Number.isFinite(value))).toBe(true);
  });
});
