/**
 * Balance report: plays many fights with scripted players and prints the
 * outcomes. This is a sanity check on the assumed numbers in config.ts, not a
 * substitute for a playtest.
 *
 * The "human" players react late on purpose. A player that reacts within one
 * simulation step says nothing about a person holding a mouse.
 */
import { describe, expect, it } from 'vitest';
import { fightTuning, gear, SIM_DT, speciesList, type SpeciesDef } from '../config';
import { createFight, stepFight, type FightInput, type FightState } from './fight';
import { createRng, randRange } from './rng';

const cfg = { gear, tuning: fightTuning };
const FIGHTS = 200;
const MAX_SECONDS = 300;
const HUMAN_DELAY_S = 0.3;

type Actor = (s: FightState) => FightInput;
interface Policy {
  name: string;
  startDrag?: number;
  /** Returns a fresh actor per fight, because human actors keep reaction state. */
  make: () => Actor;
}

const holdReel = (): Actor => () => ({ reel: true, dragDelta: 0 });

/**
 * Stops reeling a moment after the fish starts taking line, resumes a moment
 * after it stops. Optionally works the drag in whole steps, also late.
 */
function human(delayS: number, worksDrag: boolean): () => Actor {
  return () => {
    let reeling = true;
    let screamFor = 0;
    let quietFor = 0;
    let dragCooldown = 0;
    return (s) => {
      const fishTakingLine = s.slipping && s.v > gear.wearMinFishSpeedMs;
      if (fishTakingLine) {
        screamFor += SIM_DT;
        quietFor = 0;
      } else {
        quietFor += SIM_DT;
        screamFor = 0;
      }
      if (reeling && screamFor > delayS) reeling = false;
      if (!reeling && quietFor > delayS) reeling = true;

      let dragDelta = 0;
      dragCooldown -= SIM_DT;
      if (worksDrag && dragCooldown <= 0) {
        const strain = s.tension / s.breakN;
        const hauling = s.slipping && !fishTakingLine && reeling;
        if (strain > 0.8) dragDelta = -gear.dragStepN;
        else if (hauling && s.dragN < 30) dragDelta = gear.dragStepN;
        if (dragDelta !== 0) dragCooldown = delayS;
      }
      return { reel: reeling, dragDelta };
    };
  };
}

const policies: Policy[] = [
  { name: 'never reels', make: () => () => ({ reel: false, dragDelta: 0 }) },
  { name: 'holds reel', make: holdReel },
  { name: 'holds reel, max drag', make: holdReel, startDrag: gear.maxDragN },
  { name: 'human, reel only', make: human(HUMAN_DELAY_S, false) },
  { name: 'human, reel only, max drag', make: human(HUMAN_DELAY_S, false), startDrag: gear.maxDragN },
  { name: 'human, reel + drag', make: human(HUMAN_DELAY_S, true) },
];

function play(sp: SpeciesDef, policy: Policy, seed: number) {
  const rng = createRng(seed);
  const weight = randRange(rng, sp.weightKg);
  let s = createFight(sp, weight, randRange(rng, [10, 25]), cfg, rng);
  if (policy.startDrag !== undefined) s = { ...s, dragN: policy.startDrag };
  const act = policy.make();
  const maxSteps = MAX_SECONDS / SIM_DT;
  for (let i = 0; i < maxSteps && s.phase === 'FIGHTING'; i++) {
    s = stepFight(s, act(s), SIM_DT, rng, sp, cfg);
  }
  return s;
}

describe('balance report', () => {
  const rows: Record<string, string | number>[] = [];
  const result = new Map<string, { landed: number; broke: number; lost: number; timeout: number; seconds: number }>();
  const get = (id: string, policy: string) => result.get(`${id}/${policy}`)!;

  for (const sp of speciesList) {
    for (const policy of policies) {
      const r = { landed: 0, broke: 0, lost: 0, timeout: 0, seconds: 0 };
      for (let seed = 1; seed <= FIGHTS; seed++) {
        const end = play(sp, policy, seed);
        if (end.phase === 'LANDED') {
          r.landed++;
          r.seconds += end.time;
        } else if (end.phase === 'LINE_BREAK') r.broke++;
        else if (end.phase === 'HOOK_LOST') r.lost++;
        else r.timeout++;
      }
      result.set(`${sp.id}/${policy.name}`, r);
      rows.push({
        species: sp.id,
        player: policy.name,
        'landed %': Math.round((r.landed / FIGHTS) * 100),
        'line break %': Math.round((r.broke / FIGHTS) * 100),
        'hook lost %': Math.round((r.lost / FIGHTS) * 100),
        'timeout %': Math.round((r.timeout / FIGHTS) * 100),
        'avg landed s': r.landed ? Math.round(r.seconds / r.landed) : '-',
      });
    }
  }

  it('prints the report', () => {
    console.table(rows);
    expect(rows.length).toBe(speciesList.length * policies.length);
  });

  it('doing nothing never lands a fish', () => {
    for (const sp of speciesList) expect(get(sp.id, 'never reels').landed).toBe(0);
  });

  it('a human who only works the reel, at the default drag, lands most fish of every species', () => {
    for (const sp of speciesList) {
      expect(get(sp.id, 'human, reel only').landed / FIGHTS).toBeGreaterThan(0.7);
    }
  });

  it('a human who also works the drag does not do worse', () => {
    for (const sp of speciesList) {
      const both = get(sp.id, 'human, reel + drag');
      const reelOnly = get(sp.id, 'human, reel only');
      expect(both.landed).toBeGreaterThanOrEqual(reelOnly.landed * 0.9);
    }
  });

  it('holding the reel through every run loses more carp than reeling in rhythm', () => {
    for (const id of ['common_carp', 'grass_carp']) {
      expect(get(id, 'holds reel').landed).toBeLessThan(get(id, 'human, reel only').landed * 0.8);
    }
  });

  it('maximum drag is worse than the default drag on the two carp species', () => {
    for (const id of ['common_carp', 'grass_carp']) {
      expect(get(id, 'human, reel only, max drag').landed).toBeLessThan(get(id, 'human, reel only').landed * 0.8);
      expect(get(id, 'holds reel, max drag').broke / FIGHTS).toBeGreaterThan(0.5);
    }
  });

  it('a tilapia is not lost by a player who keeps reeling', () => {
    expect(get('tilapia', 'holds reel').lost / FIGHTS).toBeLessThan(0.03);
  });

  it('fights that are landed take a reasonable time', () => {
    for (const sp of speciesList) {
      const r = get(sp.id, 'human, reel + drag');
      const avg = r.seconds / Math.max(1, r.landed);
      expect(avg).toBeGreaterThan(3);
      expect(avg).toBeLessThan(120);
    }
  });
});
