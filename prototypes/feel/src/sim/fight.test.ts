import { describe, expect, it } from 'vitest';
import { fightTuning, gear, SIM_DT, species, speciesList, type SpeciesDef } from '../config';
import { createFight, stepFight, stiffness, tensionOf, type FightInput, type FightState } from './fight';
import { createRng } from './rng';

const cfg = { gear, tuning: fightTuning };
const idle: FightInput = { reel: false, dragDelta: 0 };
const reel: FightInput = { reel: true, dragDelta: 0 };

/** A fish that never pulls, so tests can isolate line mechanics. */
function passive(base: SpeciesDef): SpeciesDef {
  const still = [{ name: 'STILL', weight: 1, mult: [0, 0] as const, durS: [999, 999] as const, lateral: 'none' as const }];
  return { ...base, docileUntilBolt: false, behaviors: still, boltDistanceM: 0, hookHoldS: 1e9 };
}

/** A fish that pulls away at a constant fraction of its maximum thrust. */
function puller(base: SpeciesDef, mult: number, enduranceS = 1e9): SpeciesDef {
  const run = [{ name: 'PULL', weight: 1, mult: [mult, mult] as const, durS: [999, 999] as const, lateral: 'none' as const }];
  return { ...base, docileUntilBolt: false, behaviors: run, boltDistanceM: 0, enduranceS };
}

function run(state: FightState, sp: SpeciesDef, input: FightInput, seconds: number, seed = 1) {
  const rng = createRng(seed);
  let s = state;
  const steps = Math.round(seconds / SIM_DT);
  for (let i = 0; i < steps && s.phase === 'FIGHTING'; i++) s = stepFight(s, input, SIM_DT, rng, sp, cfg);
  return s;
}

function assertFinite(s: FightState) {
  for (const v of [s.d, s.v, s.phi, s.lineOut, s.tension, s.stamina, s.dragN, s.slipSpeed, s.reelSpeed, s.lineHealth, s.breakN]) {
    expect(Number.isFinite(v)).toBe(true);
  }
}

describe('line mechanics', () => {
  it('short line is stiffer than long line', () => {
    expect(stiffness(4, gear)).toBeGreaterThan(stiffness(20, gear));
  });

  it('slack line has zero tension and does not pull the fish', () => {
    const sp = passive(species.common_carp);
    const start = { ...createFight(sp, 3, 15, cfg, createRng(1)), lineOut: 18 };
    const end = run(start, sp, idle, 2);
    expect(tensionOf(start.d, start.lineOut, gear)).toBe(0);
    expect(end.tension).toBe(0);
    expect(end.d).toBeCloseTo(15, 5);
  });

  it('tension below the drag setting does not release line', () => {
    const sp = puller(species.common_carp, 0.2); // 3 kg * 15 N/kg * 0.2 = 9 N, drag is 16 N
    const start = createFight(sp, 3, 15, cfg, createRng(1));
    const end = run(start, sp, idle, 5);
    expect(end.lineOut).toBeCloseTo(start.lineOut, 6);
    expect(end.slipSpeed).toBe(0);
    expect(end.tension).toBeLessThan(gear.initialDragN);
  });

  it('a fish pulling harder than the drag takes line, and tension settles just above the drag', () => {
    const sp = puller(species.common_carp, 1); // 45 N against a 16 N drag
    const start = createFight(sp, 3, 15, cfg, createRng(1));
    const end = run(start, sp, idle, 4);
    expect(end.phase).toBe('FIGHTING');
    expect(end.lineOut).toBeGreaterThan(start.lineOut + 3);
    expect(end.slipSpeed).toBeGreaterThan(0.5);
    expect(end.tension).toBeGreaterThan(gear.initialDragN);
    expect(end.tension).toBeLessThan(gear.breakingStrengthN);
  });

  it('the line breaks when drag is set too high for a strong run', () => {
    const sp = puller(species.grass_carp, 1.5); // 7 kg * 13 * 1.5 = 136 N
    const start = { ...createFight(sp, 7, 8, cfg, createRng(1)), dragN: gear.maxDragN };
    const end = run(start, sp, idle, 5);
    expect(end.phase).toBe('LINE_BREAK');
  });

  it('the same run is survivable with a light drag', () => {
    const sp = puller(species.grass_carp, 1.5);
    const start = { ...createFight(sp, 7, 8, cfg, createRng(1)), dragN: 12 };
    const end = run(start, sp, idle, 3);
    expect(end.phase).toBe('FIGHTING');
  });

  it('an empty spool stops the drag from slipping and the line breaks', () => {
    const sp = puller(species.common_carp, 1);
    const start = createFight(sp, 5, 15, cfg, createRng(1));
    const end = run(start, sp, idle, 120);
    expect(end.lineOut).toBeCloseTo(gear.spoolCapacityM, 3);
    expect(end.phase).toBe('LINE_BREAK');
  });

  it('reeling against a passive fish brings it in', () => {
    const sp = passive(species.common_carp);
    const start = createFight(sp, 3, 15, cfg, createRng(1));
    const end = run(start, sp, reel, 5);
    expect(end.d).toBeLessThan(start.d - 3);
    expect(end.reelSpeed).toBeGreaterThan(0);
  });

  it('reeling while the drag slips wears the line; waiting does not', () => {
    const sp = puller(species.common_carp, 1);
    const start = createFight(sp, 3, 15, cfg, createRng(1));
    const waited = run(start, sp, idle, 3);
    const cranked = run(start, sp, reel, 3);
    expect(waited.lineHealth).toBe(1);
    expect(waited.breakN).toBe(gear.breakingStrengthN);
    expect(cranked.lineHealth).toBeLessThan(0.8);
    expect(cranked.breakN).toBeLessThan(gear.breakingStrengthN);
  });

  it('hauling a heavy fish that does not run may slip the drag but never wears the line', () => {
    const sp = passive(species.grass_carp);
    const start = createFight(sp, 7, 20, cfg, createRng(1));
    const end = run(start, sp, reel, 20);
    expect(end.lineHealth).toBe(1);
    expect(end.d).toBeLessThan(start.d);
  });

  it('a break reports its cause', () => {
    const strong = puller(species.grass_carp, 1.5);
    const overload = run({ ...createFight(strong, 7, 8, cfg, createRng(1)), dragN: gear.maxDragN }, strong, idle, 5);
    expect(overload.breakCause).toBe('overload');
    const runner = puller(species.common_carp, 1);
    const spool = run(createFight(runner, 5, 15, cfg, createRng(1)), runner, idle, 120);
    expect(spool.breakCause).toBe('spool');
    const worn = run(createFight(runner, 3, 15, cfg, createRng(1)), runner, reel, 60);
    expect(worn.phase).toBe('LINE_BREAK');
    expect(worn.breakCause).toBe('worn');
  });

  it('a small fish is not yanked into slack by the hook set, and early slack is forgiven', () => {
    const sp = species.tilapia;
    for (let seed = 1; seed <= 40; seed++) {
      const rng = createRng(seed);
      let s = createFight(sp, sp.weightKg[0], 20, cfg, rng);
      // Stiffness is evaluated at slightly different lengths, hence the small margin.
      expect(s.tension).toBeLessThanOrEqual(sp.forcePerKgN * sp.weightKg[0] * fightTuning.hookSetMaxForceFraction * 1.05);
      for (let i = 0; i < 60 * fightTuning.hookGraceS; i++) s = stepFight(s, reel, SIM_DT, rng, sp, cfg);
      expect(s.phase).toBe('FIGHTING');
      expect(s.slackTimer).toBe(0);
    }
  });

  it('drag input is clamped and bad input is ignored', () => {
    const sp = passive(species.common_carp);
    const start = createFight(sp, 3, 15, cfg, createRng(1));
    const rng = createRng(1);
    const up = stepFight(start, { reel: false, dragDelta: 1e9 }, SIM_DT, rng, sp, cfg);
    const down = stepFight(start, { reel: false, dragDelta: -1e9 }, SIM_DT, rng, sp, cfg);
    const bad = stepFight(start, { reel: false, dragDelta: Number.NaN }, SIM_DT, rng, sp, cfg);
    expect(up.dragN).toBe(gear.maxDragN);
    expect(down.dragN).toBe(0);
    expect(bad.dragN).toBe(start.dragN);
    assertFinite(up);
    assertFinite(down);
    assertFinite(bad);
  });
});

describe('fish state', () => {
  it('a fish held under tension runs out of stamina and can be landed', () => {
    const sp = puller(species.common_carp, 1, 10);
    const start = createFight(sp, 2, 12, cfg, createRng(1));
    const rng = createRng(1);
    let s = start;
    for (let i = 0; i < 60 * 30 && !s.exhausted; i++) s = stepFight(s, idle, SIM_DT, rng, sp, cfg);
    expect(s.exhausted).toBe(true);
    expect(s.phase).toBe('FIGHTING');
    s = run(s, sp, reel, 60);
    expect(s.phase).toBe('LANDED');
  });

  it('a spent fish left on a slack line still throws the hook', () => {
    const sp = puller(species.common_carp, 1, 10);
    const end = run(createFight(sp, 2, 12, cfg, createRng(1)), sp, idle, 60);
    expect(end.phase).toBe('HOOK_LOST');
  });

  it('a fresh fish cannot be landed just because it is close', () => {
    const sp = puller(species.common_carp, 0.3);
    const start = createFight(sp, 3, 2, cfg, createRng(1));
    const end = run(start, sp, idle, 0.5);
    expect(end.phase).toBe('FIGHTING');
  });

  it('slack line for too long loses the hook', () => {
    const sp = { ...passive(species.tilapia), hookHoldS: 1.6 };
    const start = { ...createFight(sp, 0.5, 10, cfg, createRng(1)), lineOut: 14 };
    const early = run(start, sp, idle, fightTuning.hookGraceS + 1.6 - 0.2);
    expect(early.phase).toBe('FIGHTING');
    const end = run(start, sp, idle, fightTuning.hookGraceS + 1.6 + 0.2);
    expect(end.phase).toBe('HOOK_LOST');
  });

  it('a grass carp is hauled in without wear and without a fight, then warns and bolts', () => {
    const sp = species.grass_carp;
    const rng = createRng(7);
    let s = createFight(sp, 5, 18, cfg, rng);
    let maxDocileTension = 0;
    let sawTell = false;
    let bolted = false;
    // The player simply holds the reel the whole way in.
    for (let i = 0; i < 60 * 180 && s.phase === 'FIGHTING'; i++) {
      s = stepFight(s, reel, SIM_DT, rng, sp, cfg);
      if (s.behavior.name === 'TELL') sawTell = true;
      if (s.behavior.name === 'BOLT') {
        bolted = true;
        break;
      }
      maxDocileTension = Math.max(maxDocileTension, s.tension);
      expect(s.awake).toBe(false);
      expect(s.wearing).toBe(false);
    }
    expect(sawTell).toBe(true);
    expect(bolted).toBe(true);
    expect(s.d).toBeLessThan(sp.boltDistanceM + 1);
    // Docile means the line was never near its limit and took no wear on the way in.
    expect(s.lineHealth).toBe(1);
    expect(maxDocileTension).toBeLessThan(gear.breakingStrengthN * 0.6);
    expect(s.stamina).toBeGreaterThan(0.7);
  });
});

describe('species and determinism', () => {
  function trace(sp: SpeciesDef, seed: number) {
    const rng = createRng(seed);
    const weight = (sp.weightKg[0] + sp.weightKg[1]) / 2;
    let s = createFight(sp, weight, 15, cfg, rng);
    const tensions: number[] = [];
    let changes = 0;
    let lastName = s.behavior.name;
    let wearTime = 0;
    for (let i = 0; i < 60 * 12 && s.phase === 'FIGHTING'; i++) {
      s = stepFight(s, reel, SIM_DT, rng, sp, cfg);
      assertFinite(s);
      tensions.push(s.tension);
      if (s.behavior.name !== lastName) {
        changes++;
        lastName = s.behavior.name;
      }
      if (s.wearing) wearTime += SIM_DT;
    }
    const mean = tensions.reduce((a, b) => a + b, 0) / tensions.length;
    return { tensions, mean, changes, wearTime, end: s };
  }

  it('same seed and same input give the same result', () => {
    for (const sp of speciesList) {
      const a = trace(sp, 42);
      const b = trace(sp, 42);
      expect(a.tensions).toEqual(b.tensions);
      expect(a.end).toEqual(b.end);
    }
  });

  it('different seeds give different fights', () => {
    const a = trace(species.common_carp, 1);
    const b = trace(species.common_carp, 2);
    expect(a.tensions).not.toEqual(b.tensions);
  });

  it('the three species produce clearly different fights when the player just holds the reel', () => {
    const tilapia = trace(species.tilapia, 5);
    const carp = trace(species.common_carp, 5);
    const grass = trace(species.grass_carp, 5);
    // Tilapia: weak and twitchy. Changes behaviour often and never takes line.
    expect(tilapia.mean).toBeLessThan(carp.mean * 0.6);
    expect(tilapia.changes).toBeGreaterThan(carp.changes * 2);
    expect(tilapia.wearTime).toBe(0);
    // Carp: runs against the drag, so holding the reel wears the line.
    expect(carp.wearTime).toBeGreaterThan(1);
    expect(carp.end.lineHealth).toBeLessThan(1);
    // Grass carp: comes in quietly for the first seconds. No runs, no wear, still docile.
    expect(grass.wearTime).toBe(0);
    expect(grass.end.lineHealth).toBe(1);
    expect(grass.end.awake).toBe(false);
    expect(grass.changes).toBeLessThan(tilapia.changes / 2);
  });

  it('no value becomes NaN or infinite across many random fights', () => {
    for (const sp of speciesList) {
      for (let seed = 1; seed <= 30; seed++) {
        const rng = createRng(seed);
        let s = createFight(sp, sp.weightKg[1], 20, cfg, rng);
        for (let i = 0; i < 60 * 60 && s.phase === 'FIGHTING'; i++) {
          const input: FightInput = { reel: rng() < 0.7, dragDelta: (rng() - 0.5) * 4 };
          s = stepFight(s, input, SIM_DT, rng, sp, cfg);
          assertFinite(s);
          expect(s.lineOut).toBeLessThanOrEqual(gear.spoolCapacityM + 1e-9);
          expect(s.stamina).toBeGreaterThanOrEqual(0);
          expect(s.stamina).toBeLessThanOrEqual(1);
        }
      }
    }
  });
});
