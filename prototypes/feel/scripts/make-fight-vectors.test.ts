/**
 * Writes packages/game-data/testdata/fight-vectors.json from the prototype's
 * fight and bite code, running on the values in packages/game-data.
 *
 * The Go server ports this model once; its tests replay these vectors and must
 * match every number exactly. After that the Go code is the only implementation
 * and this prototype is reference material.
 *
 * Run:  GEN_VECTORS=1 npx vitest run scripts/make-fight-vectors.test.ts
 * Without GEN_VECTORS it only checks that the file on disk is current.
 */
import { readFileSync, writeFileSync } from 'node:fs';
import { expect, it } from 'vitest';
import * as proto from '../src/config';
import { makeBiteScript } from '../src/sim/bite';
import { createFight, stepFight, type FightInput, type FightState } from '../src/sim/fight';
import { createRng } from '../src/sim/rng';

const dataDir = new URL('../../../packages/game-data/', import.meta.url);
const load = (name: string) => JSON.parse(readFileSync(new URL(`data/${name}.json`, dataDir), 'utf8'));
const out = new URL('testdata/fight-vectors.json', dataDir);

const speciesFile = load('species');
const gearFile = load('gear');
const fishing = load('fishing');

// Build the prototype-shaped configuration from game-data, so the vectors
// describe the data the server will actually load.
const loadout = gearFile.defaultLoadout;
const rod = gearFile.rods.find((r: { id: string }) => r.id === loadout.rod);
const reel = gearFile.reels.find((r: { id: string }) => r.id === loadout.reel);
const line = gearFile.lines.find((l: { id: string }) => l.id === loadout.line);
const gear = {
  rodPowerN: rod.powerN,
  maxDragN: reel.maxDragN,
  initialDragN: reel.initialDragN,
  dragStepN: reel.dragStepN,
  breakingStrengthN: line.breakingStrengthN,
  lineStiffnessNm: line.stiffnessNm,
  minStiffnessLengthM: line.minStiffnessLengthM,
  rodStiffnessNpm: rod.stiffnessNpm,
  retrieveSpeedMs: reel.retrieveSpeedMs,
  reelStallN: reel.reelStallN,
  spoolCapacityM: reel.spoolCapacityM,
  dragStiction: reel.dragStiction,
  dragSlipGain: reel.dragSlipGain,
  maxSlipSpeedMs: reel.maxSlipSpeedMs,
  reelWearPerS: line.reelWearPerS,
  wearMinFishSpeedMs: line.wearMinFishSpeedMs,
  slackRetrieveBoost: reel.slackRetrieveBoost,
  minLineOutM: line.minLineOutM,
  wornStrength: line.wornStrength,
};
// Constants that are literals inside the prototype's fight.ts and bite.ts. game-data
// now carries them so the server has no balance number in code; this generator only
// proves that game-data states the same values the prototype has baked in.
const PROTOTYPE_FIGHT_LITERALS = { hookSetMarginM: 0.5, tellCooldownMarginS: 0.1, lateralMinRadiusM: 3 };
const PROTOTYPE_BITE_LITERALS: Record<string, Record<string, number>> = {
  nibble: { releasePopDelayS: 0.15, releasePopHeightM: 0.02 },
  lift: { touchS: 0.4, holdSideM: 0.05, runDepthM: 0.2, runTilt: 0.6 },
  drift: { twitchS: 0.3, twitchTilt: 0.15, sinkStartDepthM: 0.01, sinkStartTilt: 0.4, endTilt: 0.6, driftCurve: 2 },
};
const PROTOTYPE_SETTLE_S = 0.4;
const tuning = Object.fromEntries(
  Object.entries(fishing.fight).filter(([key]) => !(key in PROTOTYPE_FIGHT_LITERALS)),
);
// eslint-disable-next-line @typescript-eslint/no-explicit-any
const species: any[] = speciesFile.species.map((sp: any) => ({
  ...sp,
  boltTellS: sp.bolt.tellS,
  bolt: { mult: sp.bolt.mult, durS: sp.bolt.durS },
}));
// eslint-disable-next-line @typescript-eslint/no-explicit-any
const cfg = { gear, tuning } as any;
const DT = 1 / fishing.simulation.stepHz;
const MAX_STEPS = 2400;
const SAMPLE_EVERY = 30;

type Actor = (s: FightState, step: number) => FightInput;
const policies: Record<string, (seed: number) => Actor> = {
  hold: () => () => ({ reel: true, dragDelta: 0 }),
  idle: () => () => ({ reel: false, dragDelta: 0 }),
  // Stops reeling a moment after the fish starts taking line; works the drag in whole steps.
  human: () => {
    let reeling = true;
    let screamFor = 0;
    let quietFor = 0;
    let cooldown = 0;
    return (s) => {
      const taking = s.slipping && s.v > gear.wearMinFishSpeedMs;
      if (taking) {
        screamFor += DT;
        quietFor = 0;
      } else {
        quietFor += DT;
        screamFor = 0;
      }
      if (reeling && screamFor > 0.3) reeling = false;
      if (!reeling && quietFor > 0.3) reeling = true;
      let dragDelta = 0;
      cooldown -= DT;
      if (cooldown <= 0) {
        const strain = s.tension / s.breakN;
        if (strain > 0.8) dragDelta = -gear.dragStepN;
        else if (s.slipping && !taking && reeling && s.dragN < 30) dragDelta = gear.dragStepN;
        if (dragDelta !== 0) cooldown = 0.3;
      }
      return { reel: reeling, dragDelta };
    };
  },
  // Erratic input from its own generator: exercises clamping and odd sequences.
  chaos: (seed) => {
    const rnd = createRng(seed * 7919 + 13);
    return () => {
      const roll = rnd();
      const dragDelta = roll < 0.03 ? gear.dragStepN * 3 : roll < 0.06 ? -gear.dragStepN * 3 : 0;
      return { reel: rnd() < 0.6, dragDelta };
    };
  },
};

function snapshot(s: FightState) {
  return {
    phase: s.phase,
    d: s.d,
    v: s.v,
    phi: s.phi,
    lineOut: s.lineOut,
    tension: s.tension,
    stamina: s.stamina,
    dragN: s.dragN,
    behavior: s.behavior.name,
    behaviorMult: s.behavior.mult,
    behaviorDir: s.behavior.dir,
    behaviorLateral: s.behavior.lateral,
    behaviorTimeLeft: s.behavior.timeLeft,
    exhausted: s.exhausted,
    awake: s.awake,
    boltCooldown: s.boltCooldown,
    slackTimer: s.slackTimer,
    lineHealth: s.lineHealth,
    breakN: s.breakN,
    breakCause: s.breakCause,
    wearing: s.wearing,
    slipping: s.slipping,
    slipSpeed: s.slipSpeed,
    reelSpeed: s.reelSpeed,
    time: s.time,
  };
}

function build() {
  const fights = [];
  for (const sp of species) {
    for (const seed of [1, 2, 3]) {
      for (const [policyName, makeActor] of Object.entries(policies)) {
        const rng = createRng(seed * 1000 + sp.id.length);
        const weightKg = sp.weightKg[0] + ((sp.weightKg[1] - sp.weightKg[0]) * (seed - 1)) / 2;
        const distanceM = 9 + seed * 4;
        let s = createFight(sp, weightKg, distanceM, cfg, rng);
        const start = snapshot(s);
        const act = makeActor(seed);
        let reel = '';
        const drag: Record<string, number> = {};
        const samples: Array<{ step: number } & ReturnType<typeof snapshot>> = [];
        let steps = 0;
        while (steps < MAX_STEPS && s.phase === 'FIGHTING') {
          const input = act(s, steps);
          reel += input.reel ? '1' : '0';
          if (input.dragDelta !== 0) drag[String(steps)] = input.dragDelta;
          s = stepFight(s, input, DT, rng, sp, cfg);
          steps++;
          if (steps % SAMPLE_EVERY === 0) samples.push({ step: steps, ...snapshot(s) });
        }
        fights.push({
          speciesId: sp.id,
          rngSeed: seed * 1000 + sp.id.length,
          policy: policyName,
          weightKg,
          distanceM,
          start,
          // One character per step: '1' reel held, '0' released.
          reel,
          // Step index -> drag change requested on that step, newtons.
          drag,
          steps,
          samples,
          final: snapshot(s),
        });
      }
    }
  }

  const bites = [];
  for (const sp of species) {
    for (let seed = 1; seed <= 8; seed++) {
      const script = makeBiteScript(sp, createRng(seed));
      bites.push({
        speciesId: sp.id,
        rngSeed: seed,
        keys: script.keys,
        windowStart: script.windowStart,
        windowEnd: script.windowEnd,
        duration: script.duration,
      });
    }
  }

  const rngStreams = [1, 42, 4004, 4294967295].map((seed) => {
    const rng = createRng(seed);
    return { seed, values: Array.from({ length: 12 }, () => rng()) };
  });

  return {
    note: 'Generated by prototypes/feel/scripts/make-fight-vectors.test.ts from the prototype fight and bite code running on packages/game-data. Do not edit by hand. Numbers are IEEE doubles; a port must match them exactly.',
    dt: DT,
    sampleEvery: SAMPLE_EVERY,
    loadout,
    rngStreams,
    fights,
    bites,
  };
}

it('game-data matches the configuration the prototype was tuned with', () => {
  expect(gear).toEqual({ ...proto.gear });
  expect(tuning).toEqual({ ...proto.fightTuning });
  for (const [key, value] of Object.entries(PROTOTYPE_FIGHT_LITERALS)) expect(fishing.fight[key]).toBe(value);
  expect(fishing.bite.settleS).toBe(PROTOTYPE_SETTLE_S);
  expect(fishing.bite.leadInS).toBe(proto.session.biteLeadInS);
  expect(fishing.cast.flightS).toBe(proto.session.castFlightS);
  for (const sp of species) {
    const original = proto.species[sp.id as proto.SpeciesId];
    // `ai` (pre-bite behaviour) and `bottomBite` (rod tip signal of bottom fishing, Phase 6, Go only)
    // are not part of the prototype; `spawnWeight` is no longer part of game-data.
    const { nameEn: _nameEn, ai: _ai, bottomBite: _bottomBite, behaviors, docileBehaviors, bite, ...restWithoutBite } = sp;
    const literals = PROTOTYPE_BITE_LITERALS[bite.kind];
    for (const [key, value] of Object.entries(literals)) expect(bite[key]).toBe(value);
    const rest = {
      ...restWithoutBite,
      bite: Object.fromEntries(Object.entries(bite).filter(([key]) => !(key in literals))),
    };
    const strip = (list: Array<Record<string, unknown>>) =>
      list.map((b) => {
        const copy = { ...b };
        if (copy.toward === false) delete copy.toward;
        return copy;
      });
    expect({ ...rest, behaviors: strip(behaviors), docileBehaviors: strip(docileBehaviors) }).toEqual(
      (() => {
        const { spawnWeight: _spawnWeight, ...prototypeSpecies } = JSON.parse(JSON.stringify(original));
        return prototypeSpecies;
      })(),
    );
  }
});

it('fight vectors are current', () => {
  const text = `${JSON.stringify(build())}\n`;
  if (process.env.GEN_VECTORS) {
    writeFileSync(out, text);
    return;
  }
  let current = '';
  try {
    current = readFileSync(out, 'utf8');
  } catch {
    /* reported by the assertion below */
  }
  expect(current === text, 'fight vectors are out of date; run GEN_VECTORS=1 npx vitest run scripts/make-fight-vectors.test.ts').toBe(true);
});
