import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { arcContains, bellCadenceProblems, bottomWindowS, checkProgressionLock, classFloorG, classIndexOf, densityIn, floatWindowS, isWalkable, progressionLock, pullHeavyProblem, speciesRangeG, validateAll } from './validate.mjs';

const load = (name) => JSON.parse(readFileSync(new URL(`./data/${name}.json`, import.meta.url), 'utf8'));
const data = () => ({ species: load('species'), gear: load('gear'), zones: load('zones'), fishing: load('fishing'), progression: load('progression') });

/** Applies a mutation to fresh data and returns the problems. */
function problemsAfter(mutate) {
  const d = data();
  mutate(d);
  return validateAll(d);
}

/** Asserts that a mutation is rejected with a message mentioning every given fragment. */
function rejects(name, mutate, ...fragments) {
  test(`rejects: ${name}`, () => {
    const problems = problemsAfter(mutate);
    assert.ok(problems.length > 0, 'expected at least one problem');
    for (const fragment of fragments) {
      assert.ok(
        problems.some((p) => p.includes(fragment)),
        `no problem mentions "${fragment}". Got:\n${problems.join('\n')}`,
      );
    }
  });
}

const sp = (d, id) => d.species.species.find((s) => s.id === id);

test('the shipped data files are valid', () => {
  assert.deepEqual(validateAll(data()), []);
});

test('scope is what PLAN.md says: three species in one eight-player lake with float and, from Phase 6, bottom fishing; the snakehead is data but in no zone yet', () => {
  const { species, zones } = data();
  // PLAN.md 16 "Cá lóc (Phase 6)", branch (a): the fourth species is in species.json but reaches the lake only through a fixture.
  assert.deepEqual(species.species.map((s) => s.id).sort(), ['common_carp', 'grass_carp', 'snakehead', 'tilapia']);
  assert.deepEqual(zones.zones.flatMap((z) => z.species).sort(), ['common_carp', 'grass_carp', 'tilapia']);
  assert.equal(zones.zones.length, 1);
  assert.equal(zones.zones[0].inMvp, true);
  assert.equal(zones.zones[0].maxPlayers, 8);
  assert.deepEqual(zones.zones[0].methods, ['float', 'bottom']);
});

// ---- bottom fishing (docs/design/phase-6-bottom-fishing.md section 3)
test('bottom bite windows match the float windows of the same species (0.6 / 2.0 / 1.8 s)', () => {
  const d = data();
  const want = { tilapia: 0.6, common_carp: 2.0, grass_carp: 1.8 };
  for (const [id, w] of Object.entries(want)) {
    assert.ok(Math.abs(bottomWindowS(sp(d, id).bottomBite) - w) < 1e-9, `${id} bottom window`);
    assert.ok(Math.abs(floatWindowS(sp(d, id).bite) - w) < 1e-9, `${id} float window`);
  }
  assert.deepEqual(['tilapia', 'common_carp', 'grass_carp'].map((id) => sp(d, id).bottomBite.kind), ['tap', 'pull', 'dropback']);
});
test('the common carp reaches the heavy bell between windowStart - 0.2 s and windowStart, two ticks clear of both', () => {
  const d = data();
  assert.equal(pullHeavyProblem(sp(d, 'common_carp').bottomBite, d.fishing.methods.bottom.bell.heavyM), null);
});
test('the bell cadence holds for the three species: quiet moves stay light and slow, clunks are fast', () => {
  const d = data();
  for (const id of ['tilapia', 'common_carp', 'grass_carp']) {
    assert.deepEqual(bellCadenceProblems(sp(d, id).bottomBite, d.fishing.methods.bottom.bell), [], id);
  }
});
// The two mutations an adversarial review regenerated vectors for and passed every test with
// (2026-12-09): a common carp knock that rings "keng" and a grass carp rise too slow to clunk.
rejects('reviewer mutation: common carp knock rings heavy', (d) => (sp(d, 'common_carp').bottomBite.knockDepthM = 0.035), 'common_carp.bottomBite: knockDepthM 0.035 m reaches bell.heavyM');
rejects('reviewer mutation: grass carp rise too slow to clunk', (d) => (sp(d, 'grass_carp').bottomBite.riseS = 0.2), 'grass_carp.bottomBite: riseM / riseS = 0.2500 m/s is no clunk');
// A tap exactly at heavyM rings heavy (bell.mjs: dy <= -heavyM), so the rule is strict.
rejects('tilapia tap rings heavy', (d) => (sp(d, 'tilapia').bottomBite.tapDepthM = [0.012, 0.03]), 'tilapia.bottomBite: tapDepthM[1] 0.03 m reaches bell.heavyM');
rejects('grass carp twitch rings heavy', (d) => { sp(d, 'grass_carp').bottomBite.twitchM = 0.031; sp(d, 'grass_carp').bottomBite.twitchS = 0.6; }, 'grass_carp.bottomBite: twitchM 0.031 m reaches bell.heavyM');
// With heavyM 0.03 and segments of >= 3 ticks a quiet move can rise at most 0.03 / 0.1 = 0.3 m/s,
// exactly clunkSpeedMs; the slow rule bites when clunkSpeedMs is lowered.
rejects('tilapia tap rises fast enough to clunk', (d) => (d.fishing.methods.bottom.bell.clunkSpeedMs = 0.18), 'tilapia.bottomBite: tapDepthM[1] / tapUpS = 0.1800 m/s would clunk');
rejects('common carp knock rises fast enough to clunk', (d) => (d.fishing.methods.bottom.bell.clunkSpeedMs = 0.12), 'common_carp.bottomBite: knockDepthM / (knockS / 2) = 0.1333 m/s would clunk');
rejects('grass carp twitch rises fast enough to clunk', (d) => { sp(d, 'grass_carp').bottomBite.twitchM = 0.02; d.fishing.methods.bottom.bell.clunkSpeedMs = 0.12; }, 'grass_carp.bottomBite: twitchM / (twitchS / 2) = 0.1333 m/s would clunk');
rejects('tilapia release too slow to clunk', (d) => (sp(d, 'tilapia').bottomBite.releaseS = 0.2), '(takeDepthM + releaseKickM) / releaseS = 0.3000 m/s is no clunk');
rejects('common carp release too slow to clunk', (d) => (sp(d, 'common_carp').bottomBite.releaseS = 0.6), 'runDepthM / releaseS = 0.3667 m/s is no clunk');
rejects('grass carp release too slow to clunk', (d) => (sp(d, 'grass_carp').bottomBite.releaseS = 0.3), 'pullDepthM / releaseS = 0.3333 m/s is no clunk');
rejects('a shallower heavy bell makes the common carp knock ring heavy', (d) => (d.fishing.methods.bottom.bell.heavyM = 0.02), 'knockDepthM 0.02 m reaches bell.heavyM');
test('bell cadence: the bounds are exact', () => {
  const bell = { strokeM: 0.004, heavyM: 0.03, clunkSpeedMs: 0.3, maxStrokesPerS: 45 };
  // 0.02998 m < heavyM, 0.2998 m/s < clunkSpeedMs, (0.0275 + 0.01) / 0.1 = 0.375 m/s = 0.3 * 1.25
  const tap = { kind: 'tap', tapDepthM: [0.01, 0.02998], tapUpS: 0.1, takeDepthM: 0.0275, releaseKickM: 0.01, releaseS: 0.1 };
  assert.deepEqual(bellCadenceProblems(tap, bell), []);
  // At heavyM the tap rings heavy (and rises at clunkSpeedMs): both rules.
  assert.equal(bellCadenceProblems({ ...tap, tapDepthM: [0.01, 0.03] }, bell).length, 2);
  assert.equal(bellCadenceProblems({ ...tap, tapDepthM: [0.01, 0.03], tapUpS: 0.2 }, bell).length, 1);
  assert.equal(bellCadenceProblems({ ...tap, takeDepthM: 0.027 }, bell).length, 1);
  assert.deepEqual(bellCadenceProblems({ ...tap, kind: 'wobble' }, bell), []);
  assert.deepEqual(bellCadenceProblems(tap, undefined), []);
  assert.deepEqual(bellCadenceProblems({ ...tap, tapUpS: 0 }, bell).length, 0); // the zero duration is reported by the per-kind checks
});
rejects('first method is not float', (d) => (zone0(d).methods = ['bottom', 'float']), 'first method must be "float"');
rejects('bottom without float', (d) => (zone0(d).methods = ['bottom']), 'first method must be "float"');
rejects('method listed twice', (d) => (zone0(d).methods = ['float', 'float']), 'methods: has duplicates');
rejects('no method', (d) => (zone0(d).methods = []), 'methods: must be a non-empty list');
rejects('zone method not described in fishing.methods', (d) => delete d.fishing.methods.bottom, '"bottom" is not described in fishing.methods');
rejects('fishing.methods missing', (d) => delete d.fishing.methods, 'fishing.methods: must be an object');
rejects('fishing.methods without float', (d) => delete d.fishing.methods.float, 'fishing.methods.float: is required');
rejects('unknown method in fishing.methods', (d) => (d.fishing.methods.spinning = { nameVi: 'x' }), 'fishing.methods: unknown key "spinning"');
rejects('zero tip deflection bound', (d) => (d.fishing.methods.bottom.maxTipDeflectM = 0), 'maxTipDeflectM');
rejects('bell missing a number', (d) => delete d.fishing.methods.bottom.bell.heavyM, 'bell.heavyM');
rejects('bell with a negative number', (d) => (d.fishing.methods.bottom.bell.strokeM = -1), 'bell.strokeM');
rejects('bell with an unknown key', (d) => (d.fishing.methods.bottom.bell.volume = 1), 'unknown key "volume"');
rejects('species of a bottom zone without bottomBite', (d) => delete sp(d, 'grass_carp').bottomBite, 'grass_carp.bottomBite: is required');
rejects('unknown bottom bite kind', (d) => (sp(d, 'tilapia').bottomBite.kind = 'wobble'), 'bottomBite.kind');
rejects('bottom bite with a key of another kind', (d) => (sp(d, 'tilapia').bottomBite.knockS = 0.3), 'unknown key "knockS"');
rejects('bottom bite missing a key', (d) => delete sp(d, 'common_carp').bottomBite.runDepthM, 'bottomBite.runDepthM');
rejects('fractional tap count', (d) => (sp(d, 'tilapia').bottomBite.taps = [1.5, 3]), 'bottomBite.taps');
rejects('negative release kick', (d) => (sp(d, 'tilapia').bottomBite.releaseKickM = -0.01), 'releaseKickM');
rejects('tap shorter than three ticks', (d) => (sp(d, 'tilapia').bottomBite.tapDownS = 0.09), 'tapDownS: 0.09 s is shorter than 3 ticks');
rejects('knock half shorter than three ticks', (d) => (sp(d, 'common_carp').bottomBite.knockS = 0.15), 'knockS/2');
rejects('pause shorter than three ticks', (d) => (sp(d, 'grass_carp').bottomBite.pauseS = [0.05, 1.0]), 'pauseS[0]');
rejects('settle shorter than three ticks', (d) => (d.fishing.bite.settleS = 0.05), 'settleS: 0.05 s is shorter than 3 ticks');
// Go's Bite.CheckFloatTicks checks settleS for a plunge species; the JS rule holds with one present.
test('a plunge species with a settle of 2.7 ticks is rejected, 3 ticks accepted (as Go CheckFloatTicks)', () => {
  const plunge = (d) => d.species.species.filter((s) => s.bite?.kind === 'plunge');
  assert.ok(plunge(data()).length > 0, 'the real data has a plunge species');
  const short = problemsAfter((d) => (d.fishing.bite.settleS = 0.09));
  assert.ok(short.some((p) => p.includes('fishing.bite.settleS: 0.09 s is shorter than 3 ticks at 30 Hz')), short.join('\n'));
  assert.deepEqual(problemsAfter((d) => (d.fishing.bite.settleS = 0.1)), []);
});
rejects('tip deflection beyond the bound', (d) => (sp(d, 'common_carp').bottomBite.runDepthM = 0.35), 'runDepthM: 0.35 m exceeds');
rejects('tip kick beyond the bound', (d) => (sp(d, 'grass_carp').bottomBite.riseM = 0.31), 'riseM: 0.31 m exceeds');
rejects('bottom window longer than the float window', (d) => (sp(d, 'tilapia').bottomBite.takeHoldS = 0.6), 'they must match within 0.05 s');
rejects('pull window shorter than the float window', (d) => (sp(d, 'common_carp').bottomBite.runS = 0.5), 'they must match within 0.05 s');
rejects('pull window opening after the take', (d) => (sp(d, 'common_carp').bottomBite.windowDelayS = 2.4), 'the strike window would open after the take has ended');
rejects('two species with the same rod tip signal', (d) => (sp(d, 'grass_carp').bottomBite = structuredClone(sp(d, 'common_carp').bottomBite)), 'own rod tip signal');
rejects('pull reaching the heavy bell too early', (d) => (sp(d, 'common_carp').bottomBite.pullDepthM = 0.16), 'reaches the heavy bell');
rejects('pull reaching the heavy bell too late', (d) => (sp(d, 'common_carp').bottomBite.pullDepthM = 0.1), 'reaches the heavy bell');
rejects('pull that never reaches the heavy bell', (d) => (sp(d, 'common_carp').bottomBite.pullDepthM = 0.02), 'never reaches the heavy bell');
test('accepts: a species outside every bottom zone without bottomBite', () => {
  assert.deepEqual(problemsAfter((d) => { zone0(d).methods = ['float']; delete sp(d, 'tilapia').bottomBite; }), []);
});
test('accepts: a float-only zone', () => {
  assert.deepEqual(problemsAfter((d) => { zone0(d).methods = ['float']; }), []);
});

// ---- species
rejects('zero force', (d) => (sp(d, 'tilapia').forcePerKgN = 0), 'tilapia', 'forcePerKgN');
rejects('missing endurance', (d) => delete sp(d, 'common_carp').enduranceS, 'common_carp', 'enduranceS');
rejects('reversed weight range', (d) => (sp(d, 'tilapia').weightKg = [2, 1]), 'weightKg');
rejects('absurd weight', (d) => (sp(d, 'tilapia').weightKg = [0.3, 1e9]), 'weightKg');
rejects('negative bolt thrust', (d) => (sp(d, 'grass_carp').bolt.mult = [-5, -1]), 'bolt.mult');
rejects('zero bolt duration', (d) => (sp(d, 'grass_carp').bolt.durS = [0, 0]), 'bolt.durS');
rejects('negative bolt warning', (d) => (sp(d, 'grass_carp').bolt.tellS = -1), 'bolt.tellS');
rejects('fractional and negative nibble count', (d) => (sp(d, 'tilapia').bite.nibbles = [-3, 0.5]), 'bite.nibbles');
rejects('zero nibble gap', (d) => (sp(d, 'tilapia').bite.gapS = [0, 0]), 'bite.gapS');
rejects('negative nibble depth', (d) => (sp(d, 'tilapia').bite.nibbleDepthM = [-0.05, -0.03]), 'bite.nibbleDepthM');
rejects('missing bite field', (d) => delete sp(d, 'tilapia').bite.takeRampS, 'bite.takeRampS');
rejects('unknown bite kind', (d) => (sp(d, 'common_carp').bite.kind = 'teleport'), 'bite.kind');
rejects('two species with the same float signal', (d) => (sp(d, 'grass_carp').bite = structuredClone(sp(d, 'common_carp').bite)), 'own float signal');
rejects('boolean given as a string', (d) => (sp(d, 'tilapia').docileUntilBolt = 'false'), 'docileUntilBolt');
rejects('docile species without docile behaviours', (d) => (sp(d, 'grass_carp').docileBehaviors = []), 'docileBehaviors');
rejects('species without behaviours', (d) => (sp(d, 'tilapia').behaviors = []), 'behaviors');
rejects('behaviour with a negative weight', (d) => (sp(d, 'tilapia').behaviors[0].weight = -1), 'weight');
rejects('behaviour with an unknown lateral mode', (d) => (sp(d, 'tilapia').behaviors[0].lateral = 'spin'), 'lateral');
rejects('duplicate species id', (d) => (sp(d, 'grass_carp').id = 'tilapia'), 'duplicate id');
rejects('misspelt key', (d) => (sp(d, 'tilapia').forcePerKg = 16), 'unknown key "forcePerKg"');
rejects('no species at all', (d) => (d.species.species = []), 'species: needs at least 1');

// ---- gear
rejects('missing line stiffness', (d) => delete d.gear.lines[0].stiffnessNm, 'stiffnessNm');
rejects('missing reel stall force', (d) => delete d.gear.reels[0].reelStallN, 'reelStallN');
rejects('missing initial drag', (d) => delete d.gear.reels[0].initialDragN, 'initialDragN');
rejects('negative initial drag', (d) => (d.gear.reels[0].initialDragN = -4), 'initialDragN');
rejects('initial drag above the maximum', (d) => (d.gear.reels[0].initialDragN = 999), 'exceeds maxDragN');
rejects('negative drag step', (d) => (d.gear.reels[0].dragStepN = -2), 'dragStepN');
rejects('stiction below one', (d) => (d.gear.reels[0].dragStiction = 0.5), 'dragStiction');
rejects('worn strength as a string', (d) => (d.gear.lines[0].wornStrength = '0.5'), 'wornStrength');
rejects('worn strength above one', (d) => (d.gear.lines[0].wornStrength = 1.5), 'wornStrength');
rejects('duplicate gear id', (d) => d.gear.rods.push(structuredClone(d.gear.rods[0])), 'duplicate id');
rejects('gear without an id', (d) => delete d.gear.rods[0].id, 'gear.rods', '.id');
rejects('bait attracting nothing', (d) => (d.gear.baits[0].attraction = { tilapia: 0 }), 'attracts no species');
rejects('bait for an unknown species', (d) => (d.gear.baits[0].attraction.shark = 1), 'shark');
rejects('loadout pointing at a missing item', (d) => (d.gear.defaultLoadout.reel = 'nope'), 'defaultLoadout.reel');
rejects('unknown gear group', (d) => (d.gear.nets = []), 'unknown key "nets"');

// ---- zones
rejects('the removed biteWaitS key', (d) => (d.zones.zones[0].biteWaitS = [20, 60]), 'unknown key "biteWaitS"');
rejects('the removed spawnWeight key', (d) => (sp(d, 'tilapia').spawnWeight = 4), 'unknown key "spawnWeight"');
rejects('zero cast distance', (d) => (d.zones.zones[0].castDistanceM = [0, 0]), 'castDistanceM');
rejects('unknown fishing method', (d) => (d.zones.zones[0].methods = ['dynamite']), 'dynamite');
rejects('zero player cap', (d) => (d.zones.zones[0].maxPlayers = 0), 'maxPlayers');
rejects('absurd player cap', (d) => (d.zones.zones[0].maxPlayers = 5000), 'maxPlayers');
rejects('zone without an id', (d) => delete d.zones.zones[0].id, '.id');
rejects('species listed twice', (d) => d.zones.zones[0].species.push('tilapia'), 'duplicates');
rejects('unknown species in a zone', (d) => d.zones.zones[0].species.push('shark'), 'shark');
rejects('no MVP zone', (d) => (d.zones.zones[0].inMvp = false), 'exactly one zone');
rejects(
  'two MVP zones',
  (d) => d.zones.zones.push({ ...structuredClone(d.zones.zones[0]), id: 'second_lake' }),
  'exactly one zone',
);

// ---- world and movement
const zone0 = (d) => d.zones.zones[0];
rejects('missing world', (d) => delete zone0(d).world, 'world');
rejects('zero lake radius', (d) => (zone0(d).world.lake.radiusX = 0), 'radiusX');
rejects('negative shore band', (d) => (zone0(d).world.shoreBandM = -1), 'shoreBandM');
rejects('spawn point in the water', (d) => (zone0(d).world.spawnPoints[0] = { x: 0, z: 60, yaw: 0 }), 'not on the walkable shore band');
rejects('spawn point beyond the band', (d) => (zone0(d).world.spawnPoints[0] = { x: 0, z: -40, yaw: 0 }), 'not on the walkable shore band');
rejects('duplicate spawn point', (d) => (zone0(d).world.spawnPoints[1] = { ...zone0(d).world.spawnPoints[0] }), 'duplicate position');
rejects('fewer spawn points than players', (d) => (zone0(d).world.spawnPoints.length = 3), 'at least maxPlayers');
rejects('spawn point with a NaN coordinate', (d) => (zone0(d).world.spawnPoints[0].x = Number.NaN), 'spawnPoints');
rejects('missing movement', (d) => delete zone0(d).movement, 'movement');
rejects('zero walk speed', (d) => (zone0(d).movement.walkSpeedMs = 0), 'walkSpeedMs');
rejects('running slower than walking', (d) => (zone0(d).movement.runSpeedMs = 1), 'runSpeedMs');
rejects('absurd run speed', (d) => (zone0(d).movement.runSpeedMs = 300), 'runSpeedMs');

test('isWalkable: shore band only, both edges inclusive', () => {
  const world = data().zones.zones[0].world; // lake centre (0,60), radii 70/50, band 14
  assert.equal(isWalkable(world, 0, 60), false, 'centre of the lake');
  assert.equal(isWalkable(world, 0, 10.5), false, 'just inside the water');
  assert.equal(isWalkable(world, 0, 10), true, 'on the shoreline');
  assert.equal(isWalkable(world, 0, 6), true, 'on the band');
  assert.equal(isWalkable(world, 0, -4), true, 'on the outer edge');
  assert.equal(isWalkable(world, 0, -4.5), false, 'beyond the outer edge');
  assert.equal(isWalkable(world, 84, 60), true, 'outer edge on the east side');
  assert.equal(isWalkable(world, 69, 60), false, 'water on the east side');
});

// ---- fishing
rejects('missing fishing file', (d) => delete d.fishing, 'fishing');
rejects('zero slack threshold', (d) => (d.fishing.fight.slackTensionN = 0), 'slackTensionN');
rejects('missing fight constant', (d) => delete d.fishing.fight.hookGraceS, 'hookGraceS');
rejects('misspelt fight constant', (d) => (d.fishing.fight.slackTension = 2), 'unknown key "slackTension"');
rejects('revive threshold not above the landing threshold', (d) => (d.fishing.fight.reviveStamina = 0.1), 'reviveStamina');
rejects('landing distance inside the minimum distance', (d) => (d.fishing.fight.landDistanceM = 0.5), 'landDistanceM');
rejects('stamina floor above one', (d) => (d.fishing.fight.staminaFloor = 1.5), 'staminaFloor');
rejects('coarse simulation step', (d) => (d.fishing.simulation.stepHz = 10), 'stepHz');
rejects('fractional simulation step', (d) => (d.fishing.simulation.stepHz = 59.9), 'stepHz');
rejects('zero cast flight time', (d) => (d.fishing.cast.flightS = 0), 'flightS');
rejects('negative bite lead-in', (d) => (d.fishing.bite.leadInS = -1), 'leadInS');
rejects('huge strike grace', (d) => (d.fishing.bite.strikeGraceS = 3), 'strikeGraceS');
rejects('null fight block', (d) => (d.fishing.fight = null), 'fishing.fight');

// ---- review findings, Phase 2
rejects('behaviour using a reserved name', (d) => (sp(d, 'tilapia').behaviors[0].name = 'BOLT'), 'uses for its own states');
rejects('lift window opening after the take', (d) => (sp(d, 'common_carp').bite.windowDelayS = 3), 'after the take has ended');
rejects('drift window opening after the take', (d) => (sp(d, 'grass_carp').bite.windowDelayS = 3), 'after the take has ended');
rejects('sink starting after the drift', (d) => (sp(d, 'grass_carp').bite.sinkStartS = 5), 'sinkStartS');
rejects('missing float shape constant', (d) => delete sp(d, 'common_carp').bite.touchS, 'touchS');
rejects('tilt above one', (d) => (sp(d, 'grass_carp').bite.endTilt = 2), 'endTilt');
rejects(
  'same float signal with keys in another order',
  (d) => {
    const bite = sp(d, 'common_carp').bite;
    sp(d, 'grass_carp').bite = Object.fromEntries(Object.entries(bite).reverse());
  },
  'own float signal',
);
rejects('strike grace longer than the settle time', (d) => { d.fishing.bite.strikeGraceS = 0.5; d.fishing.bite.settleS = 0.4; }, 'must not exceed settleS');
rejects('missing settle time', (d) => delete d.fishing.bite.settleS, 'settleS');
rejects('cast longer than the spool', (d) => (d.zones.zones[0].castDistanceM = [10, 60]), 'spoolCapacityM');
rejects('missing drag step bound', (d) => delete d.fishing.input, 'fishing.input');
rejects('zero drag step bound', (d) => (d.fishing.input.maxDragStepsPerMessage = 0), 'maxDragStepsPerMessage');
rejects('missing fight time limit', (d) => delete d.fishing.limits, 'fishing.limits');
rejects('fight time limit too short to land a big fish', (d) => (d.fishing.limits.maxFightS = 10), 'maxFightS');
rejects('missing hook-set margin', (d) => delete d.fishing.fight.hookSetMarginM, 'hookSetMarginM');

rejects('missing cast cooldown', (d) => delete d.fishing.cast.cooldownS, 'cooldownS');
rejects('negative cast cooldown', (d) => (d.fishing.cast.cooldownS = -1), 'cooldownS');
rejects('missing drift curve', (d) => delete sp(d, 'grass_carp').bite.driftCurve, 'driftCurve');
rejects('drift curve below one', (d) => (sp(d, 'grass_carp').bite.driftCurve = 0.5), 'driftCurve');

// ---- fish AI: features, habitats, species.ai, fishing.fishAi
const zoneOf = (d) => d.zones.zones[0];
const region = (d, id) => zoneOf(d).habitats.regions.find((r) => r.id === id);
rejects('missing habitats', (d) => delete zoneOf(d).habitats, 'habitats');
rejects('missing features', (d) => delete zoneOf(d).features, 'features');
rejects('reed arc angle out of range', (d) => (zoneOf(d).features.reedArcs[1].toDeg = 400), 'toDeg');
rejects('reed arc with no length', (d) => (zoneOf(d).features.reedArcs[1].toDeg = 40), 'must differ');
rejects('overlapping reed arcs', (d) => (zoneOf(d).features.reedArcs[1].fromDeg = 10), 'overlaps');
rejects('overlapping reed arcs across zero', (d) => (zoneOf(d).features.reedArcs[5].toDeg = 350), 'overlaps');
rejects('duplicate reed arc id', (d) => (zoneOf(d).features.reedArcs[1].id = 'reeds_east'), 'duplicate id');
rejects('region with two shapes', (d) => (region(d, 'margin').circle = { x: 0, z: 30, radiusM: 5 }), 'exactly one of circle, shoreBand');
rejects('region with no shape', (d) => delete region(d, 'margin').shoreBand, 'exactly one of circle, shoreBand');
rejects('circle centred on land', (d) => (region(d, 'landing_bay').circle.z = 0), 'centre must be in the water');
rejects('circle too large', (d) => (region(d, 'landing_bay').circle.radiusM = 500), 'radiusM');
rejects('reversed shore band', (d) => (region(d, 'shelf').shoreBand.distM = [22, 8]), 'distM');
rejects('open-ended band that is not last', (d) => (region(d, 'shelf').shoreBand.distM = [8, null]), 'only the last region');
rejects('last region not open-ended', (d) => (region(d, 'open_water').shoreBand.distM = [22, 40]), 'last region must be');
rejects('last region limited to reeds', (d) => (region(d, 'open_water').shoreBand.reedArcsOnly = true), 'last region must be');
rejects('reed-only region without reeds', (d) => (zoneOf(d).features.reedArcs = []), 'reedArcsOnly needs');
rejects('density missing a species', (d) => delete region(d, 'shelf').density.tilapia, 'density.tilapia');
rejects('density for an unknown species', (d) => (region(d, 'shelf').density.shark = 1), 'shark');
rejects('absurd density', (d) => (region(d, 'shelf').density.common_carp = 50), 'density.common_carp');
rejects(
  'a species with no fish anywhere',
  (d) => zoneOf(d).habitats.regions.forEach((r) => (r.density.grass_carp = 0)),
  'grass_carp has no density above zero',
);
// First match wins: nothing listed before reed_edge may take part of a reed arc's band.
const southeast = (d) => zoneOf(d).features.reedArcs.find((a) => a.id === 'reeds_southeast');
rejects('the bay circle covering the reed band (data before 2026-12-03)', (d) => (southeast(d).fromDeg = 296), 'landing_bay is listed first', 'reeds_southeast');
rejects('the bay circle covering the reed band by a little', (d) => (southeast(d).fromDeg = 308), 'landing_bay is listed first', 'reeds_southeast');
rejects('a larger bay reaching the southwest reeds', (d) => (region(d, 'landing_bay').circle.radiusM = 40), 'reeds_southwest');
rejects(
  'a shore band listed before reed_edge that overlaps it',
  (d) => {
    const regions = zoneOf(d).habitats.regions;
    const margin = regions.splice(regions.findIndex((r) => r.id === 'margin'), 1)[0];
    regions.splice(1, 0, margin);
  },
  'margin is listed first',
);

test('the reed band check matches a brute-force point test at the bay edge', () => {
  // Independent reference: points of the reeds_southeast band on a fine polar grid, tested
  // against the landing_bay circle. The band is clear from about 308.37 deg on.
  const d = data();
  const { centerX, centerZ, radiusX: rx, radiusZ: rz } = zoneOf(d).world.lake;
  const bay = region(d, 'landing_bay').circle;
  const [from, to] = region(d, 'reed_edge').shoreBand.distM;
  const covered = (deg) => {
    const t = (deg * Math.PI) / 180;
    const s = (rx * rz) / Math.hypot(rz * Math.cos(t), rx * Math.sin(t));
    for (let k = 0; k <= 1400; k++) {
      const r = s - from - ((to - from) * k) / 1400;
      if (Math.hypot(centerX + r * Math.cos(t) - bay.x, centerZ + r * Math.sin(t) - bay.z) < bay.radiusM) return true;
    }
    return false;
  };
  assert.equal(covered(308.3), true);
  assert.equal(covered(308.45), false);
  for (const fromDeg of [308, 308.3]) {
    assert.ok(problemsAfter((x) => (southeast(x).fromDeg = fromDeg)).some((p) => p.includes('landing_bay is listed first')), `${fromDeg}`);
  }
  assert.deepEqual(problemsAfter((x) => (southeast(x).fromDeg = 309)), []);
  assert.ok(southeast(d).fromDeg >= 309, 'shipped reeds_southeast must start clear of the bay');
});

test('the reed band check catches a circle that touches the band only between two sweep samples', () => {
  // The sweep samples reeds_southeast (310-326 deg) every 0.05 deg. Put a 2 m circle on the
  // deep side of the band, on the normal of the band's inner edge (shore distance 14 m)
  // half-way between two samples, cutting into the band by p = 0.03 mm. At every sample the
  // exact distance to the band is more than the radius, so only the safety margin can
  // reject it (a check with `gap < 0` would accept it).
  const d = data();
  const arc = southeast(d);
  assert.deepEqual([arc.fromDeg, arc.toDeg], [310, 326]);
  const { centerX, centerZ, radiusX: rx, radiusZ: rz } = zoneOf(d).world.lake;
  const to = region(d, 'reed_edge').shoreBand.distM[1];
  const shoreR = (deg) => {
    const t = (deg * Math.PI) / 180;
    return (rx * rz) / Math.hypot(rz * Math.cos(t), rx * Math.sin(t));
  };
  const edge = (deg) => {
    const t = (deg * Math.PI) / 180;
    const r = shoreR(deg) - to;
    return [centerX + r * Math.cos(t), centerZ + r * Math.sin(t)];
  };
  const mid = 310 + (16 * 100.5) / 320; // between samples 100 and 101
  const h = 1e-4;
  const [ax, az] = edge(mid - h);
  const [bx, bz] = edge(mid + h);
  const [ex, ez] = edge(mid);
  let nx = -(bz - az);
  let nz = bx - ax;
  if (nx * (centerX - ex) + nz * (centerZ - ez) < 0) [nx, nz] = [-nx, -nz];
  const len = Math.hypot(nx, nz);
  const radiusM = 2;
  const p = 3e-5;
  const circle = { x: ex + (nx / len) * (radiusM - p), z: ez + (nz / len) * (radiusM - p), radiusM };
  // Exact distance from the circle to the band's radial segment at an angle.
  const segGap = (deg) => {
    const t = (deg * Math.PI) / 180;
    const ux = Math.cos(t);
    const uz = Math.sin(t);
    const px = circle.x - centerX;
    const pz = circle.z - centerZ;
    const along = Math.min(shoreR(deg), Math.max(shoreR(deg) - to, px * ux + pz * uz));
    return Math.hypot(px - along * ux, pz - along * uz) - radiusM;
  };
  assert.ok(segGap(mid) < 0 && segGap(mid) > -0.03, `cuts in by ${-segGap(mid)} m`);
  for (let k = 0; k <= 320; k++) assert.ok(segGap(310 + (16 * k) / 320) > 0, `sample ${k} already touches`);
  const problems = problemsAfter((x) => (region(x, 'landing_bay').circle = circle));
  assert.ok(
    problems.some((m) => m.includes('landing_bay is listed first') && m.includes('reeds_southeast')),
    `not rejected. Got:\n${problems.join('\n')}`,
  );
});

rejects('missing ai block', (d) => delete sp(d, 'common_carp').ai, 'common_carp.ai');
rejects('zero cruise speed', (d) => (sp(d, 'tilapia').ai.cruiseSpeedMs = 0), 'cruiseSpeedMs');
rejects('notice chance above one', (d) => (sp(d, 'tilapia').ai.notice.chancePerS = 1.5), 'chancePerS');
rejects('notice radius beyond the active radius', (d) => (sp(d, 'grass_carp').ai.notice.radiusM = 20), 'activeRadiusM');
rejects('inspect time above the cap', (d) => (sp(d, 'grass_carp').ai.inspect.durationS = [6, 90]), 'durationS');
rejects('take chance of zero', (d) => (sp(d, 'common_carp').ai.inspect.takeChance = 0), 'takeChance');
rejects('still-bait factor of zero', (d) => (sp(d, 'grass_carp').ai.inspect.stillBait.minFactor = 0), 'minFactor');
rejects('splash radius reaching the notice radius', (d) => (sp(d, 'common_carp').ai.spook.splashRadiusM = 7), 'below notice.radiusM');
rejects('unknown sign kind', (d) => (sp(d, 'tilapia').ai.signs.kind = 'fireworks'), 'signs.kind');
rejects('two species with the same sign', (d) => (sp(d, 'tilapia').ai.signs.kind = 'bubbles'), 'share the surface sign');
rejects('unknown approach mode', (d) => (sp(d, 'tilapia').ai.signs.approach = { mode: 'teleport' }), 'approach.mode');
rejects('approach keys of another mode', (d) => (sp(d, 'common_carp').ai.signs.approach.chance = 0.5), 'unknown key "chance"');
rejects('approach sign beyond the notice radius', (d) => (sp(d, 'tilapia').ai.signs.approach.distM = [0, 9]), 'below notice.radiusM');
rejects('approach sign closer than a fish ever comes', (d) => (sp(d, 'tilapia').ai.signs.approach.distM = [0.5, 2]), 'at or beyond fishing.fishAi.inspectDistM');
rejects('inspect distance beyond the start of an approach sign', (d) => (d.fishing.fishAi.inspectDistM = 0.7), 'tilapia.ai.signs.approach.distM');
rejects('trail interval below one second', (d) => (sp(d, 'common_carp').ai.signs.approach.everyS = [0.2, 5]), 'everyS');
rejects('bait with no attraction for a species', (d) => delete d.gear.baits[0].attraction.grass_carp, 'attraction.grass_carp');
rejects('bait attraction above one', (d) => (d.gear.baits[0].attraction.tilapia = 1.5), 'attraction.tilapia: must be a number in [0, 1]');

// ---- baits of a zone (rule 10, docs/content/equipment/species-baits.md section 4; the Go loader has the same cases)
const corn = (attraction = { tilapia: 0.4, common_carp: 0.7, grass_carp: 0.5, snakehead: 0.1 }) => ({ id: 'corn', nameVi: 'Ngô hạt', attraction });
const withCorn = (d, attraction, baits = ['basic_bait', 'corn']) => {
  d.gear.baits.push(corn(attraction));
  if (baits !== undefined) d.zones.zones[0].baits = baits;
};
test('zone baits: the shipped data offers the default bait only', () => {
  const d = data();
  assert.deepEqual(d.gear.baits.map((b) => b.id), [d.gear.defaultLoadout.bait]);
  for (const z of d.zones.zones) assert.equal(z.baits, undefined, `${z.id} lists baits; only the bait-probe fixture may (PLAN.md 16)`);
});
test('zone baits: a second bait after the default one, attraction 0 and 1 included, is valid', () => {
  assert.deepEqual(problemsAfter((d) => withCorn(d)), []);
  assert.deepEqual(problemsAfter((d) => withCorn(d, { tilapia: 0, common_carp: 1, grass_carp: 0, snakehead: 0 })), []);
  assert.deepEqual(problemsAfter((d) => withCorn(d, undefined, undefined)), [], 'a bait no zone offers');
});
rejects('zone baits: empty list', (d) => (d.zones.zones[0].baits = []), 'freshwater_lake_01.baits: must be a non-empty list');
rejects('zone baits: null', (d) => (d.zones.zones[0].baits = null), 'freshwater_lake_01.baits: must be a non-empty list');
rejects('zone baits: duplicate', (d) => withCorn(d, undefined, ['basic_bait', 'corn', 'corn']), 'freshwater_lake_01.baits: has duplicates');
rejects('zone baits: unknown bait', (d) => (d.zones.zones[0].baits = ['basic_bait', 'corn']), 'zones.freshwater_lake_01.baits: unknown bait "corn"');
rejects('zone baits: the first is not the default', (d) => withCorn(d, undefined, ['corn', 'basic_bait']), 'the first bait must be gear.defaultLoadout.bait (basic_bait)');
rejects('zone baits: the default bait below 1', (d) => (d.gear.baits[0].attraction.common_carp = 0.9), 'the first bait basic_bait must have attraction 1 for common_carp');
rejects('zone baits: attraction above 1', (d) => withCorn(d, { tilapia: 1.2, common_carp: 1, grass_carp: 1, snakehead: 1 }), 'corn.attraction.tilapia: must be a number in [0, 1]');
rejects('zone baits: attraction below 0', (d) => withCorn(d, { tilapia: -0.1, common_carp: 1, grass_carp: 1, snakehead: 1 }), 'corn.attraction.tilapia: must be a number in [0, 1]');
rejects('zone baits: missing a species of the zone', (d) => withCorn(d, { tilapia: 0.4, common_carp: 0.7, snakehead: 0.1 }, undefined), 'gear.baits.corn.attraction.grass_carp: must be a number in [0, 1]');
rejects('zone baits: attracts no species of the zone', (d) => withCorn(d, { tilapia: 0, common_carp: 0, grass_carp: 0, snakehead: 1 }), 'zones.freshwater_lake_01.baits: corn attracts no species of the zone');

test('bait-probe fixture adds corn to the lake after the default bait, changes nothing else, and composes with long-day-clear (K6)', async () => {
  const { applyFixture, applyFixtures, loadData } = await import('./fixtures.mjs');
  const real = loadData();
  const probe = applyFixture(real, 'bait-probe');
  assert.deepEqual(validateAll(probe), []);
  assert.deepEqual(probe.gear.baits, [real.gear.baits[0], { id: 'corn', nameVi: 'Ngô hạt', attraction: { tilapia: 0.4, common_carp: 0.7, grass_carp: 0.5, snakehead: 0.1 } }]);
  assert.deepEqual(probe.gear.defaultLoadout, real.gear.defaultLoadout);
  const lake = probe.zones.zones.find((z) => z.id === 'freshwater_lake_01');
  assert.deepEqual(lake.baits, ['basic_bait', 'corn']);
  const { baits, ...rest } = lake;
  assert.deepEqual(rest, real.zones.zones.find((z) => z.id === 'freshwater_lake_01'), 'the lake changes only by its bait list');
  for (const file of ['species', 'fishing', 'progression']) assert.deepEqual(probe[file], real[file], file);
  const k6 = applyFixtures(real, 'bait-probe,long-day-clear');
  assert.deepEqual(validateAll(k6), []);
  assert.equal(k6.fishing.worldClock.dayLengthS, 7200);
  assert.deepEqual(k6.zones, probe.zones);
  assert.deepEqual(k6.gear, probe.gear);
});
rejects('missing fishAi block', (d) => delete d.fishing.fishAi, 'fishing.fishAi');
rejects('fractional AI step rate', (d) => (d.fishing.fishAi.stepHz = 2.5), 'stepHz');
rejects('active radius too small', (d) => (d.fishing.fishAi.activeRadiusM = 3), 'activeRadiusM');
rejects('normal sign as strong as a spooked one', (d) => (d.fishing.fishAi.signs.normalIntensity = 1), 'normalIntensity');
rejects('missing float view radius', (d) => delete d.fishing.fishAi.signs.floatViewM, 'floatViewM');
rejects('float view radius too large', (d) => (d.fishing.fishAi.signs.floatViewM = 40), 'floatViewM');
rejects('misspelt fishAi key', (d) => (d.fishing.fishAi.landingSettle = 6), 'unknown key "landingSettle"');
rejects('missing crowd balance time constant', (d) => delete d.fishing.fishAi.crowdBalanceTauS, 'crowdBalanceTauS');
rejects('crowd balance time constant of zero', (d) => (d.fishing.fishAi.crowdBalanceTauS = 0), 'crowdBalanceTauS: must be a number in [1, 600]');
rejects('negative crowd balance time constant', (d) => (d.fishing.fishAi.crowdBalanceTauS = -20), 'crowdBalanceTauS');
rejects('crowd balance time constant above ten minutes', (d) => (d.fishing.fishAi.crowdBalanceTauS = 601), 'crowdBalanceTauS');
rejects('crowd balance time constant as a string', (d) => (d.fishing.fishAi.crowdBalanceTauS = '20'), 'crowdBalanceTauS');

test('arcContains handles arcs that pass through zero degrees', () => {
  const arc = { fromDeg: 347, toDeg: 19 };
  for (const deg of [347, 359.9, 0, 10, 19, 370]) assert.equal(arcContains(arc, deg), true, `${deg}`);
  for (const deg of [19.1, 180, 346.9, -20]) assert.equal(arcContains(arc, deg), false, `${deg}`);
  assert.equal(arcContains({ fromDeg: 40, toDeg: 60 }, 50), true);
  assert.equal(arcContains({ fromDeg: 40, toDeg: 60 }, 61), false);
});

test('the lean fishing fixture described in the design stays valid', () => {
  // Used by end-to-end tests to force a quick bite: one region, dense tilapia, no settle time.
  const problems = problemsAfter((d) => {
    zoneOf(d).habitats.regions = [
      { id: 'everywhere', nameVi: 'Fixture', shoreBand: { distM: [0, null], reedArcsOnly: false }, density: { tilapia: 5, common_carp: 0.01, grass_carp: 0.01 } },
    ];
    for (const hint of Object.values(zoneOf(d).journalHints)) hint.region = 'everywhere';
    d.fishing.fishAi.landingSettleS = 0;
    Object.assign(sp(d, 'tilapia').ai, { notice: { radiusM: 13, chancePerS: 1 }, approachSpeedMs: 2 });
    Object.assign(sp(d, 'tilapia').ai.inspect, { durationS: [0.1, 0.2], takeChance: 1 });
    // The one region has no density sets, so every period uses base (as gamedatatest.FastBiteDir does).
    for (const period of d.fishing.worldClock.periods) period.fish = 'base';
  });
  assert.deepEqual(problems, []);
});

// ---- file headers
rejects('unknown balance status', (d) => (d.zones.balanceStatus = 'vibes'), 'balanceStatus');
rejects('playtested without a date', (d) => (d.species.balanceStatus = 'playtested'), 'playtestedOn');

test('accepts playtested with a date', () => {
  assert.deepEqual(
    problemsAfter((d) => {
      d.species.balanceStatus = 'playtested';
      d.species.playtestedOn = '2026-12-20';
    }),
    [],
  );
});

// ---- malformed input is reported, never thrown on
for (const [name, mutate] of [
  ['a null species entry', (d) => (d.species.species[0] = null)],
  ['species given as an object', (d) => (d.species.species = { tilapia: {} })],
  ['a missing file', (d) => delete d.gear],
  ['a file that is a string', (d) => (d.zones = 'zones')],
  ['null bite', (d) => (sp(d, 'tilapia').bite = null)],
  ['null bolt', (d) => (sp(d, 'tilapia').bolt = null)],
  ['null loadout', (d) => (d.gear.defaultLoadout = null)],
  ['null world', (d) => (d.zones.zones[0].world = null)],
  ['spawn points given as a string', (d) => (d.zones.zones[0].world.spawnPoints = 'here')],
  ['null lake', (d) => (d.zones.zones[0].world.lake = null)],
  ['zones given as a number', (d) => (d.zones.zones = 3)],
]) {
  test(`reports instead of throwing: ${name}`, () => {
    let problems;
    assert.doesNotThrow(() => (problems = problemsAfter(mutate)));
    assert.ok(problems.length > 0);
  });
}

test('validateAll reports a non-object argument', () => {
  assert.ok(validateAll(null).length > 0);
  assert.ok(validateAll('x').length > 0);
});

// ---- fishing.session (presence and seat keeping)
test('session block holds the values chosen on 2026-12-03', () => {
  assert.deepEqual(load('fishing').session, { presentLeaseS: 0.5, awayAfterS: 3, lostAfterS: 5, reconnectGraceS: 20, hiddenSeatS: 300 });
});
rejects('missing session block', (d) => delete d.fishing.session, 'fishing.session');
rejects('missing present lease', (d) => delete d.fishing.session.presentLeaseS, 'presentLeaseS');
rejects('misspelt session key', (d) => (d.fishing.session.reconnectGrace = 20), 'unknown key "reconnectGrace"');
rejects('zero present lease', (d) => (d.fishing.session.presentLeaseS = 0), 'presentLeaseS');
rejects('negative away time', (d) => (d.fishing.session.awayAfterS = -3), 'awayAfterS');
rejects('present lease too long', (d) => (d.fishing.session.presentLeaseS = 2.5), 'presentLeaseS');
rejects('away time too long', (d) => (d.fishing.session.awayAfterS = 11), 'awayAfterS');
rejects('lost time too long', (d) => (d.fishing.session.lostAfterS = 31), 'lostAfterS');
rejects('reconnect grace too short', (d) => (d.fishing.session.reconnectGraceS = 4), 'reconnectGraceS');
rejects('reconnect grace too long', (d) => (d.fishing.session.reconnectGraceS = 301), 'reconnectGraceS');
rejects('hidden seat too short', (d) => (d.fishing.session.hiddenSeatS = 29), 'hiddenSeatS');
rejects('hidden seat too long', (d) => (d.fishing.session.hiddenSeatS = 3601), 'hiddenSeatS');
rejects('string duration', (d) => (d.fishing.session.lostAfterS = '5'), 'lostAfterS');
rejects('lease not below away', (d) => (d.fishing.session.presentLeaseS = 1, d.fishing.session.awayAfterS = 1), 'presentLeaseS: must be below awayAfterS');
rejects('away not below lost', (d) => (d.fishing.session.awayAfterS = 5), 'awayAfterS: must be below lostAfterS');
rejects('lease not a whole tick', (d) => (d.fishing.session.presentLeaseS = 0.51), 'presentLeaseS', 'whole number of ticks');
rejects('grace not a whole tick', (d) => (d.fishing.session.reconnectGraceS = 20.01), 'reconnectGraceS', 'whole number of ticks');
test('accepts session durations that are whole ticks only after rounding error', () => {
  // 4.1 * 30 is 122.99999999999999 in floating point and is still 123 ticks.
  assert.equal(4.1 * 30 === 123, false);
  assert.deepEqual(problemsAfter((d) => (d.fishing.session.awayAfterS = 4.1)), []);
});

// ---- progression (docs/design/phase-5-journal.md section 2)
const stamp = (d, id) => d.progression.stamps.find((s) => s.id === id);
const cls = (d, id) => d.progression.weightClasses.find((c) => c.id === id);

test('progression holds the classes and stamps of the design', () => {
  const { progression } = data();
  assert.deepEqual(progression.weightClasses.map((c) => [c.id, c.fromFrac, c.highlight]), [['normal', 0, false], ['good', 0.73, false], ['trophy', 0.929, true]]);
  assert.deepEqual(progression.stamps.map((s) => s.id), ['first_tilapia', 'first_common_carp', 'first_grass_carp', 'journal_complete', 'trophy_tilapia', 'trophy_common_carp', 'trophy_grass_carp', 'first_snakehead', 'trophy_snakehead', 'journal_complete_snakehead']);
  assert.deepEqual(stamp({ progression }, 'journal_complete').when.speciesAll, ['tilapia', 'common_carp', 'grass_carp']);
  assert.deepEqual(stamp({ progression }, 'journal_complete_snakehead').when.speciesAll, ['tilapia', 'common_carp', 'grass_carp', 'snakehead']);
});

rejects('missing progression file', (d) => delete d.progression, 'progression');
rejects('unknown progression key', (d) => (d.progression.levels = []), 'unknown key "levels"');
rejects('progression without balance status', (d) => delete d.progression.balanceStatus, 'progression.balanceStatus');
rejects('a single weight class', (d) => (d.progression.weightClasses = [cls(d, 'normal')]), 'weightClasses: needs at least 2');
rejects('first class not starting at 0', (d) => (cls(d, 'normal').fromFrac = 0.1), 'normal.fromFrac', 'start at 0');
rejects('classes not strictly increasing', (d) => (cls(d, 'trophy').fromFrac = 0.73), 'trophy.fromFrac', 'above the previous');
rejects('fromFrac of 1', (d) => (cls(d, 'trophy').fromFrac = 1), 'trophy.fromFrac', '[0, 1)');
rejects('duplicate class id', (d) => (cls(d, 'good').id = 'normal'), 'duplicate id');
rejects('class id not snake_case', (d) => (cls(d, 'good').id = 'Good'), 'snake_case');
rejects('class without an English name', (d) => delete cls(d, 'good').nameEn, 'good.nameEn');
rejects('highlight as a string', (d) => (cls(d, 'trophy').highlight = 'yes'), 'trophy.highlight');
rejects('unknown class key', (d) => (cls(d, 'trophy').sound = 'ding'), 'unknown key "sound"');
rejects('duplicate stamp id', (d) => (stamp(d, 'first_grass_carp').id = 'first_tilapia'), 'duplicate id');
rejects('stamp without a Vietnamese name', (d) => delete stamp(d, 'first_tilapia').nameVi, 'first_tilapia.nameVi');
rejects('stamp with an unknown species', (d) => (stamp(d, 'first_tilapia').when.species = 'pike'), 'first_tilapia.when.species', 'pike');
rejects('stamp with both species and speciesAll', (d) => (stamp(d, 'first_tilapia').when.speciesAll = ['tilapia']), 'exactly one of species, speciesAll');
rejects('stamp with neither species nor speciesAll', (d) => delete stamp(d, 'first_tilapia').when.species, 'exactly one of species, speciesAll');
rejects('the old allSpecies flag', (d) => (stamp(d, 'journal_complete').when = { allSpecies: true, minCount: 1 }), 'unknown key "allSpecies"');
rejects('empty speciesAll', (d) => (stamp(d, 'journal_complete').when.speciesAll = []), 'speciesAll: must be a non-empty list');
rejects('speciesAll with an unknown species', (d) => stamp(d, 'journal_complete').when.speciesAll.push('pike'), 'speciesAll: unknown species "pike"');
rejects('speciesAll with duplicates', (d) => stamp(d, 'journal_complete').when.speciesAll.push('tilapia'), 'speciesAll: has duplicates');
rejects('minCount of zero', (d) => (stamp(d, 'first_tilapia').when.minCount = 0), 'first_tilapia.when.minCount');
rejects('fractional minCount', (d) => (stamp(d, 'first_tilapia').when.minCount = 1.5), 'first_tilapia.when.minCount');
rejects('unknown minClass', (d) => (stamp(d, 'trophy_tilapia').when.minClass = 'monster'), 'trophy_tilapia.when.minClass', 'monster');
rejects('a species range of one gram', (d) => (sp(d, 'tilapia').weightKg = [0.5, 0.5]), 'tilapia.weightKg', 'more than one gram');

// ---- journal hints
const hints = (d) => zoneOf(d).journalHints;
test('journal hints name the regions of the design', () => {
  assert.deepEqual(Object.fromEntries(Object.entries(hints(data())).map(([id, h]) => [id, h.region])), { tilapia: 'landing_bay', common_carp: 'shelf', grass_carp: 'reed_edge' });
});
rejects('zone without journal hints', (d) => delete zoneOf(d).journalHints, 'journalHints: must be an object');
rejects('a species without a hint', (d) => delete hints(d).grass_carp, 'journalHints: missing a hint for grass_carp');
rejects('a hint for a species not in the zone', (d) => (hints(d).pike = { hintVi: 'x', hintEn: 'x', region: 'shelf' }), 'pike is not a species of this zone');
rejects('a hint in an unknown region', (d) => (hints(d).tilapia.region = 'harbour'), 'tilapia.region', 'harbour');
rejects('an empty English hint', (d) => (hints(d).tilapia.hintEn = ' '), 'tilapia.hintEn');
rejects('a hint with an unknown key', (d) => (hints(d).tilapia.icon = 'fish'), 'unknown key "icon"');

// ---- weight classes in grams (mirrored by gamedata.ClassOf and ClassFloorG)
test('classIndexOf clamps and picks the highest class reached', () => {
  const { progression } = data();
  const c = progression.weightClasses;
  const range = [300, 900];
  assert.equal(classIndexOf(c, range, 0), 0);
  assert.equal(classIndexOf(c, range, 737), 0);
  assert.equal(classIndexOf(c, range, 738), 1);
  assert.equal(classIndexOf(c, range, 857), 1);
  assert.equal(classIndexOf(c, range, 858), 2);
  assert.equal(classIndexOf(c, range, 5000), 2);
});

test('classFloorG is the smallest gram of each class', () => {
  const d = data();
  const c = d.progression.weightClasses;
  for (const s of d.species.species) {
    const range = speciesRangeG(s);
    for (let i = 0; i < c.length; i++) {
      const floor = classFloorG(c, range, i);
      assert.ok(classIndexOf(c, range, floor) >= i, `${s.id} ${c[i].id} floor ${floor}`);
      if (floor > range[0]) assert.ok(classIndexOf(c, range, floor - 1) < i, `${s.id} ${c[i].id} floor ${floor} not smallest`);
    }
  }
});

// ---- progression.lock.json: conditions may only be loosened
test('the shipped lock matches the shipped data exactly', () => {
  const lock = JSON.parse(readFileSync(new URL('./progression.lock.json', import.meta.url), 'utf8'));
  assert.deepEqual(checkProgressionLock(lock, data()), []);
  assert.deepEqual({ ...progressionLock(data()), note: lock.note }, lock);
});

/** The lock of the shipped data, then the problems after mutating the data. */
function lockProblemsAfter(mutate) {
  const lock = progressionLock(data());
  const d = data();
  mutate(d);
  assert.deepEqual(validateAll(d), [], 'the mutated data must still be valid');
  return checkProgressionLock(lock, d);
}

for (const [name, mutate, fragment] of [
  ['a stamp disappears', (d) => d.progression.stamps.splice(d.progression.stamps.indexOf(stamp(d, 'trophy_grass_carp')), 1), 'stamp trophy_grass_carp disappeared'],
  ['a class disappears', (d) => {
    d.progression.weightClasses.splice(1, 1);
  }, 'weight class good disappeared'],
  ['class order changes', (d) => {
    const [n, g, t] = d.progression.weightClasses;
    d.progression.weightClasses = [n, t, g];
    t.fromFrac = 0.73;
    g.fromFrac = 0.929;
  }, 'moved'],
  ['a stamp changes species', (d) => (stamp(d, 'first_tilapia').when.species = 'grass_carp'), 'first_tilapia now needs grass_carp'],
  ['a stamp moves to a wider speciesAll', (d) => (stamp(d, 'first_tilapia').when = { speciesAll: ['tilapia', 'common_carp'] }), 'first_tilapia now needs common_carp'],
  ['minCount rises', (d) => (stamp(d, 'first_tilapia').when.minCount = 2), 'minCount rose'],
  ['minClass rises', (d) => (stamp(d, 'first_tilapia').when.minClass = 'good'), 'minClass rose'],
  ['a class threshold rises', (d) => (cls(d, 'trophy').fromFrac = 0.95), 'tilapia needs'],
  ['a species range moves up (species.json)', (d) => (sp(d, 'grass_carp').weightKg = [3, 7.5]), 'grass_carp needs'],
]) {
  test(`lock rejects tightening: ${name}`, () => {
    const problems = lockProblemsAfter(mutate);
    assert.ok(problems.some((p) => p.includes(fragment)), `no problem mentions "${fragment}". Got:\n${problems.join('\n')}`);
  });
}

test('lock rejects tightening: speciesAll gains a species', () => {
  const lock = progressionLock(data());
  lock.stamps.journal_complete.speciesAll = ['tilapia', 'common_carp'];
  const problems = checkProgressionLock(lock, data());
  assert.ok(problems.some((p) => p.includes('journal_complete now needs grass_carp')), problems.join('\n'));
});

test('lock rejects tightening: speciesAll becomes a species it did not have', () => {
  const lock = progressionLock(data());
  lock.stamps.journal_complete.speciesAll = ['tilapia', 'common_carp'];
  const problems = checkProgressionLock(lock, (() => {
    const d = data();
    stamp(d, 'journal_complete').when = { species: 'grass_carp' };
    return d;
  })());
  assert.ok(problems.some((p) => p.includes('journal_complete now needs grass_carp')), problems.join('\n'));
});

test('lock rejects tightening: a non-lowest class rises after a class is inserted below it', () => {
  const problems = lockProblemsAfter((d) => {
    d.progression.weightClasses.unshift({ id: 'tiny', nameVi: 'Nhỏ', nameEn: 'Tiny', fromFrac: 0, highlight: false });
    cls(d, 'normal').fromFrac = 0.1;
  });
  assert.ok(problems.some((p) => p.includes('tilapia needs 360 g for normal')), problems.join('\n'));
});

test('lock rejects a lock without its sections', () => {
  assert.ok(checkProgressionLock({}, data()).length > 0);
  assert.ok(checkProgressionLock(null, data()).length > 0);
});

for (const [name, mutate] of [
  ['speciesAll loses a species', (d) => (stamp(d, 'journal_complete').when.speciesAll = ['tilapia', 'common_carp'])],
  ['minCount stays at its default when written out', (d) => (stamp(d, 'trophy_tilapia').when.minCount = 1)],
  ['minClass falls', (d) => (stamp(d, 'trophy_tilapia').when.minClass = 'good')],
  ['a class threshold falls', (d) => (cls(d, 'trophy').fromFrac = 0.9)],
  ['a species range moves down', (d) => (sp(d, 'grass_carp').weightKg = [2.5, 7])],
  ['a stamp is added', (d) => d.progression.stamps.push({ id: 'ten_tilapia', nameVi: 'Mười con rô phi', nameEn: 'Ten Tilapia', when: { species: 'tilapia', minCount: 10 } })],
  ['a class is inserted between two others', (d) => d.progression.weightClasses.splice(2, 0, { id: 'great', nameVi: 'To', nameEn: 'Great', fromFrac: 0.85, highlight: false })],
  ['names change', (d) => (stamp(d, 'first_tilapia').nameEn = 'Tilapia, at last')],
  ['species: X becomes speciesAll: [X]', (d) => (stamp(d, 'first_tilapia').when = { speciesAll: ['tilapia'] })],
  ['speciesAll shrinks to a single species', (d) => (stamp(d, 'journal_complete').when = { species: 'tilapia' })],
]) {
  test(`lock accepts loosening: ${name}`, () => {
    assert.deepEqual(lockProblemsAfter(mutate), []);
  });
}

test('lock ignores the lowest class floor; a higher weightKg[0] is blocked only through the higher classes', () => {
  // Raising weightKg[0] raises minG (the floor of the lowest class, which every fish reaches anyway)
  // and, through the span, the good and trophy floors. Only the latter are reported.
  const problems = lockProblemsAfter((d) => (sp(d, 'tilapia').weightKg = [0.35, 0.9]));
  assert.ok(!problems.some((p) => p.includes('for normal')), problems.join('\n'));
  assert.ok(problems.some((p) => p.includes('tilapia needs 752 g for good')), problems.join('\n'));
  // With the classes widened to compensate, the change passes.
  assert.deepEqual(lockProblemsAfter((d) => {
    sp(d, 'tilapia').weightKg = [0.35, 0.9];
    cls(d, 'good').fromFrac = 0.7;
    cls(d, 'trophy').fromFrac = 0.9;
  }).filter((p) => p.includes('tilapia')), []);
});

test('lock blocks a higher weightKg[1], which raises the good and trophy floors', () => {
  const problems = lockProblemsAfter((d) => (sp(d, 'tilapia').weightKg = [0.3, 1.0]));
  assert.ok(problems.some((p) => p.includes('tilapia needs') && p.includes('for trophy')), problems.join('\n'));
});

// ---- world clock, weather and density sets (Phase 6), docs/content/world/day-night-weather.md section 4.
// Each rule has a rejecting case and an accepted boundary.
const clock = (d) => d.fishing.worldClock;
const period = (d, id) => clock(d).periods.find((p) => p.id === id);
const weather = (d) => d.fishing.weather;
const wstate = (d, id) => weather(d).states.find((s) => s.id === id);
const regionById = (d, id) => zoneOf(d).habitats.regions.find((r) => r.id === id);

/** Asserts that a mutation leaves the data valid. */
function accepts(name, mutate) {
  test(`accepts: ${name}`, () => assert.deepEqual(problemsAfter(mutate), []));
}

test('worldClock, weather and density sets hold the values of the content spec v2.1', () => {
  const { fishing, zones } = data();
  assert.equal(fishing.worldClock.dayLengthS, 2400);
  assert.deepEqual(fishing.worldClock.periods.map((p) => [p.id, p.startFrac, p.fish]), [['dawn', 0, 'twilight'], ['day', 0.15, 'base'], ['dusk', 0.55, 'twilight'], ['night', 0.7, 'night']]);
  assert.deepEqual(fishing.weather.states.map((s) => s.id), ['clear', 'overcast', 'rain']);
  const regions = Object.fromEntries(zones.zones[0].habitats.regions.map((r) => [r.id, r.densityAt]));
  assert.deepEqual(regions.shelf, { twilight: { common_carp: 0.75 }, night: { tilapia: 0.04, common_carp: 0.8 } });
  assert.deepEqual(regions.margin.twilight, { tilapia: 1.0, common_carp: 1.6 });
  assert.equal(zones.zones[0].journalHints.common_carp.periodHintVi, 'Chạng vạng và ban đêm hay vào sát bờ');
});

test('densityIn falls back to the plain density for a species the set does not list', () => {
  const r = regionById(data(), 'shelf');
  assert.equal(densityIn(r, 'twilight', 'common_carp'), 0.75);
  assert.equal(densityIn(r, 'twilight', 'tilapia'), 0.08);
  assert.equal(densityIn(r, 'base', 'common_carp'), 1.0);
  assert.equal(densityIn(r, 'nosuchset', 'common_carp'), 1.0);
});

// Rule 1.
rejects('missing worldClock', (d) => delete d.fishing.worldClock, 'fishing.worldClock');
rejects('misspelt worldClock key', (d) => (clock(d).dayLength = 2400), 'unknown key "dayLength"');
rejects('day too short', (d) => (clock(d).dayLengthS = 119), 'worldClock.dayLengthS');
rejects('day too long', (d) => (clock(d).dayLengthS = 7201), 'worldClock.dayLengthS');
rejects('fractional day', (d) => (clock(d).dayLengthS = 2400.5), 'worldClock.dayLengthS');
accepts('day of 7200 s', (d) => (clock(d).dayLengthS = 7200));
rejects('clock blend too short', (d) => (clock(d).blendS = 4), 'worldClock.blendS');
rejects('clock blend too long', (d) => (clock(d).blendS = 601), 'worldClock.blendS');
rejects('resync drift zero', (d) => (clock(d).resyncDriftS = 0), 'worldClock.resyncDriftS');
rejects('resync drift above 5', (d) => (clock(d).resyncDriftS = 5.1), 'worldClock.resyncDriftS');
accepts('resync drift 5 s', (d) => (clock(d).resyncDriftS = 5));
rejects('fractional origin', (d) => (clock(d).originUnixS = 0.5), 'worldClock.originUnixS');
accepts('origin in 2026', (d) => (clock(d).originUnixS = 1796256000));
// Rule 2.
rejects('duplicate period id', (d) => (period(d, 'dusk').id = 'dawn'), 'duplicate id');
rejects('first period not at 0', (d) => (period(d, 'dawn').startFrac = 0.05), 'the first period must start at 0');
rejects('periods out of order', (d) => (period(d, 'dusk').startFrac = 0.1), "above the previous period's startFrac");
rejects('equal period starts', (d) => (period(d, 'dusk').startFrac = 0.15), "above the previous period's startFrac");
rejects('period start at 1', (d) => (period(d, 'night').startFrac = 1), 'startFrac: must be a number in [0, 1)');
rejects('period shorter than two blends', (d) => (period(d, 'dusk').startFrac = 0.61), 'dusk: lasts 216.000 s, less than twice worldClock.blendS');
rejects('last period shorter than two blends (wraps to the end of the day)', (d) => (period(d, 'night').startFrac = 0.95), 'night: lasts 120.000 s');
// dusk 0.6-0.7 of 2400 s is 240 s, exactly twice the 120 s blend.
accepts('period exactly two blends long', (d) => (period(d, 'dusk').startFrac = 0.6));
rejects('period fish not a snake_case id', (d) => (period(d, 'day').fish = 'Base'), 'periods.day.fish');
rejects('period fish names no density set', (d) => (period(d, 'day').fish = 'dusk_feed'), 'periods.day.fish: "dusk_feed" is neither base nor a density set');
accepts('every period on base, once the sets are gone', (d) => {
  for (const r of zoneOf(d).habitats.regions) delete r.densityAt;
  for (const p of clock(d).periods) p.fish = 'base';
});
rejects('no periods', (d) => (clock(d).periods = []), 'worldClock.periods: needs at least 1');
accepts('a single period, all day', (d) => {
  clock(d).periods = [{ id: 'day', nameVi: 'Ngày', startFrac: 0, fish: 'base' }];
  for (const r of zoneOf(d).habitats.regions) delete r.densityAt;
});
// Rule 3.
rejects('density set called base', (d) => (regionById(d, 'shelf').densityAt.base = { tilapia: 1 }), 'densityAt: "base" is not a valid density set id');
rejects('density set id not snake_case', (d) => (regionById(d, 'shelf').densityAt.Night = { tilapia: 1 }), 'densityAt: "Night" is not a valid density set id');
rejects('density set of a foreign species', (d) => (regionById(d, 'shelf').densityAt.night.pike = 1), 'shelf.densityAt.night: pike is not a species of this zone');
rejects('density set value above 10', (d) => (regionById(d, 'shelf').densityAt.night.tilapia = 10.5), 'shelf.densityAt.night.tilapia: must be a number in [0, 10]');
rejects('negative density set value', (d) => (regionById(d, 'shelf').densityAt.night.tilapia = -0.1), 'shelf.densityAt.night.tilapia');
rejects('density set given as a list', (d) => (regionById(d, 'shelf').densityAt.night = [1]), 'shelf.densityAt.night: must be an object');
rejects('densityAt given as a list', (d) => (regionById(d, 'shelf').densityAt = []), 'shelf.densityAt: must be an object');
accepts('density set values 0 and 10', (d) => {
  regionById(d, 'shelf').densityAt.night.tilapia = 0;
  regionById(d, 'shelf').densityAt.night.common_carp = 10;
});
rejects('species absent everywhere in one set', (d) => {
  for (const r of zoneOf(d).habitats.regions) (r.densityAt ??= {}).night = { ...r.densityAt?.night, grass_carp: 0 };
}, 'grass_carp has no density above zero anywhere in density set night');
accepts('a species absent from every override but present in base still lives in the set', (d) => {
  for (const r of zoneOf(d).habitats.regions) if (r.densityAt?.night) delete r.densityAt.night.grass_carp;
});
// Rule 4.
rejects('density set used by no period', (d) => (regionById(d, 'shelf').densityAt.storm = { tilapia: 1 }), 'density set storm is used by no period');
accepts('a new density set once a period uses it', (d) => {
  regionById(d, 'shelf').densityAt.small_hours = { tilapia: 0.5 };
  clock(d).periods.push({ id: 'small_hours', nameVi: 'Gần sáng', startFrac: 0.9, fish: 'small_hours' });
});
// Rule 5.
rejects('missing weather', (d) => delete d.fishing.weather, 'fishing.weather');
rejects('weather state the client cannot draw', (d) => (wstate(d, 'rain').id = 'snow'), 'states.snow.id: must be one of clear, overcast, rain');
rejects('duplicate weather state', (d) => (wstate(d, 'overcast').id = 'clear'), 'duplicate id');
rejects('transition to an unknown state', (d) => (wstate(d, 'clear').next = { clear: 0.6, fog: 0.4 }), 'fog is not a state of the weather');
rejects('zero transition weight', (d) => (wstate(d, 'clear').next = { clear: 1, overcast: 0 }), 'clear.next.overcast: must be a number > 0');
rejects('weights not summing to 1', (d) => (wstate(d, 'clear').next.clear = 0.61), 'weights sum to');
accepts('weights summing to 1 within rounding', (d) => (wstate(d, 'overcast').next = { clear: 0.1, overcast: 0.2, rain: 0.7 }));
rejects('a state nobody can reach', (d) => (wstate(d, 'overcast').next = { clear: 0.6, overcast: 0.4 }), 'every state must be reachable from every other one');
rejects('a state that cannot leave', (d) => (wstate(d, 'rain').next = { rain: 1 }), 'every state must be reachable');
rejects('slot shorter than four blends', (d) => (weather(d).blendS = 151), 'weather.slotS: must be at least 4 times blendS');
accepts('slot exactly four blends', (d) => (weather(d).blendS = 150));
rejects('slot that does not divide a day', (d) => (weather(d).slotS = 700), 'weather.slotS: must be a whole number of seconds that divides 86400');
rejects('fractional slot', (d) => (weather(d).slotS = 600.5), 'weather.slotS');
rejects('intensity of 0', (d) => (wstate(d, 'rain').intensity = [0, 1]), 'rain.intensity');
rejects('intensity above 1', (d) => (wstate(d, 'rain').intensity = [0.3, 1.1]), 'rain.intensity');
rejects('reversed intensity', (d) => (wstate(d, 'rain').intensity = [0.8, 0.3]), 'rain.intensity');
accepts('intensity at its bounds, and on another state', (d) => {
  wstate(d, 'rain').intensity = [0.001, 1];
  wstate(d, 'overcast').intensity = [1, 1];
});
accepts('weather with two states only', (d) => {
  weather(d).states = [
    { id: 'clear', nameVi: 'Quang', next: { clear: 0.5, overcast: 0.5 } },
    { id: 'overcast', nameVi: 'Âm u', next: { clear: 1 } },
  ];
});
// Rule 6 (30 Hz).
rejects('clock blend not whole ticks', (d) => (clock(d).blendS = 120.01), 'worldClock.blendS: 120.01 s is not a whole number of ticks');
rejects('resync drift not whole ticks', (d) => (clock(d).resyncDriftS = 0.51), 'worldClock.resyncDriftS');
rejects('period start not whole ticks', (d) => (period(d, 'dusk').startFrac = 0.5500001), 'dusk.startFrac: starts at');
accepts('period start whole ticks only after rounding error', (d) => (period(d, 'dusk').startFrac = 0.55 + 1e-17));
rejects('weather blend not whole ticks', (d) => (weather(d).blendS = 90.01), 'weather.blendS');
accepts('blends of one tick', (d) => {
  weather(d).blendS = 1 / 30;
});
// periodHintVi.
rejects('empty period hint', (d) => (zoneOf(d).journalHints.tilapia.periodHintVi = ' '), 'journalHints.tilapia.periodHintVi');
rejects('empty English period hint', (d) => (zoneOf(d).journalHints.tilapia.periodHintEn = ' '), 'journalHints.tilapia.periodHintEn');
rejects('periodHintVi without periodHintEn', (d) => delete zoneOf(d).journalHints.tilapia.periodHintEn, 'journalHints.tilapia', 'periodHintVi and periodHintEn');
accepts('no period hint for a species', (d) => {
  delete zoneOf(d).journalHints.common_carp.periodHintVi;
  delete zoneOf(d).journalHints.common_carp.periodHintEn;
});

// ---- fixtures
test('short-day fixture is valid and only shortens the clock and the weather', async () => {
  const { applyFixture, loadData, mergePatch } = await import('./fixtures.mjs');
  const real = loadData();
  const short = applyFixture(real, 'short-day');
  assert.deepEqual(validateAll(short), []);
  assert.equal(short.fishing.worldClock.dayLengthS, 120);
  assert.equal(short.fishing.worldClock.blendS, 5);
  assert.equal(short.fishing.weather.slotS, 40);
  assert.deepEqual(short.fishing.worldClock.periods, real.fishing.worldClock.periods);
  assert.deepEqual(short.zones, real.zones);
  assert.equal(real.fishing.worldClock.dayLengthS, 2400, 'the real data is not changed');
  assert.deepEqual(mergePatch({ a: 1, b: { c: 2, d: 3 } }, { b: { c: null, e: 4 }, f: [1] }), { a: 1, b: { d: 3, e: 4 }, f: [1] });
  assert.throws(() => applyFixture(real, { zonez: {} }), /unknown data file/);
});

test('merge patch: the shared cases (Go runs the same file)', async () => {
  const { mergePatch } = await import('./fixtures.mjs');
  const { cases } = JSON.parse(readFileSync(new URL('./testdata/merge-patch-cases.json', import.meta.url), 'utf8'));
  assert.ok(cases.length >= 10);
  for (const c of cases) {
    const before = structuredClone(c.target);
    if (c.error) {
      assert.throws(() => mergePatch(c.target, c.patch), Error, c.name);
    } else {
      assert.deepEqual(mergePatch(c.target, c.patch), c.want, c.name);
      assert.deepEqual(c.target, before, `${c.name}: the target is not changed`);
    }
  }
});

test('snakehead-lake fixture is valid and only adds the snakehead to the lake, at the densities of the proposal', async () => {
  const { applyFixture, applyFixtures, loadData } = await import('./fixtures.mjs');
  const real = loadData();
  const lake = applyFixture(real, 'snakehead-lake');
  assert.deepEqual(validateAll(lake), []);
  const z = lake.zones.zones[0];
  assert.deepEqual(z.species, ['tilapia', 'common_carp', 'grass_carp', 'snakehead']);
  const region = (id) => z.habitats.regions.find((r) => r.id === id);
  assert.deepEqual(z.habitats.regions.map((r) => r.id), real.zones.zones[0].habitats.regions.map((r) => r.id), 'region order kept');
  for (const r of z.habitats.regions) {
    const want = r.id === 'reed_edge' ? { base: 0.015, twilight: 0.24, night: 0.12 } : { base: 0, twilight: 0, night: 0 };
    for (const [set, v] of Object.entries(want)) assert.equal(densityIn(r, set, 'snakehead'), v, `${r.id} ${set}`);
    // The three species keep every density they had.
    const old = real.zones.zones[0].habitats.regions.find((o) => o.id === r.id);
    for (const id of ['tilapia', 'common_carp', 'grass_carp']) {
      for (const set of ['base', 'twilight', 'night']) assert.equal(densityIn(r, set, id), densityIn(old, set, id), `${r.id} ${set} ${id}`);
    }
  }
  assert.equal(densityIn(region('reed_edge'), 'night', 'grass_carp'), 2.4);
  const hint = z.journalHints.snakehead;
  for (const key of ['hintVi', 'hintEn', 'periodHintVi', 'periodHintEn', 'earlyMissVi', 'earlyMissEn']) assert.equal(typeof hint[key], 'string', key);
  assert.equal(hint.region, 'reed_edge');
  assert.deepEqual(lake.species, real.species);
  assert.deepEqual(lake.fishing, real.fishing);
  // Composes with the ten-minute day.
  const both = applyFixtures(real, 'snakehead-lake,ten-minute-day');
  assert.deepEqual(validateAll(both), []);
  assert.equal(both.fishing.worldClock.dayLengthS, 600);
  assert.deepEqual(both.zones, lake.zones);
  const dusk = both.fishing.worldClock.periods.find((p) => p.id === 'dusk');
  const night = both.fishing.worldClock.periods.find((p) => p.id === 'night');
  assert.ok(Math.abs((night.startFrac - dusk.startFrac) * 600 - 90) < 1e-9, 'dusk lasts 90 s');
  assert.throws(() => applyFixtures(real, 'snakehead-lake,'), /empty name/);
});

// ---- snakehead (docs/design/phase-6-snakehead.md section 2)
const lakeWithSnakehead = (d) => {
  const z = zoneOf(d);
  z.species.push('snakehead');
  for (const r of z.habitats.regions) r.density.snakehead = r.id === 'reed_edge' ? 0.015 : 0;
  z.journalHints.snakehead = { hintVi: 'x', hintEn: 'x', region: 'reed_edge' };
};
test('the snakehead float window is runS (1.4 s) and matches its bottom window', () => {
  const d = data();
  assert.equal(floatWindowS(sp(d, 'snakehead').bite), 1.4);
  assert.ok(Math.abs(bottomWindowS(sp(d, 'snakehead').bottomBite) - 1.4) < 1e-9);
});
accepts('the snakehead in the lake (as the fixture does)', lakeWithSnakehead);
rejects('a plunge segment shorter than three ticks', (d) => (sp(d, 'snakehead').bite.riseS = 0.09), 'snakehead.bite.riseS', '3 ticks');
rejects('a plunge that stays under less than 0.6 s', (d) => (sp(d, 'snakehead').bite.underS = [0.5, 1.3]), 'snakehead.bite.underS', '0.6');
accepts('a plunge that stays under exactly 0.6 s', (d) => (sp(d, 'snakehead').bite.underS = [0.6, 1.3]));
rejects('a plunge too shallow for the cue', (d) => (sp(d, 'snakehead').bite.plungeDepthM = 0.39), 'snakehead.bite.plungeDepthM', 'plungeCueDepthM');
rejects('a plunge whose run crosses the cue again', (d) => (sp(d, 'snakehead').bite.runDepthM = 0.3), 'snakehead.bite.runDepthM');
rejects('a plunge without underS', (d) => delete sp(d, 'snakehead').bite.underS, 'snakehead.bite.underS');
rejects('unknown plunge key', (d) => (sp(d, 'snakehead').bite.windowDelayS = 0.2), 'snakehead.bite: unknown key "windowDelayS"');
rejects('a drift that sinks to the cue', (d) => (sp(d, 'grass_carp').bite.sinkDepthM = 0.3), 'grass_carp.bite: goes 0.3 m down');
rejects('a nibble take that sinks past the cue', (d) => (sp(d, 'tilapia').bite.takeDepthM = 0.31), 'tilapia.bite: goes 0.31 m down');
rejects('a lift run that sinks past the cue', (d) => (sp(d, 'common_carp').bite.runDepthM = 0.35), 'common_carp.bite: goes 0.35 m down');
rejects('a lift touch that sinks past the cue', (d) => (sp(d, 'common_carp').bite.touchDepthM = 0.3), 'common_carp.bite: goes 0.3 m down');
rejects('missing plungeCueDepthM', (d) => delete d.fishing.methods.float.plungeCueDepthM, 'fishing.methods.float.plungeCueDepthM');
rejects('missing surfaceCueM', (d) => delete d.fishing.methods.float.surfaceCueM, 'fishing.methods.float.surfaceCueM');
rejects('surfaceCueM at the plunge cue', (d) => (d.fishing.methods.float.surfaceCueM = 0.3), 'surfaceCueM: must be below plungeCueDepthM');
rejects('sign kind none with ambient signs', (d) => (sp(d, 'snakehead').ai.signs.ambientPerFishPerMin = 0.1), 'snakehead.ai.signs.ambientPerFishPerMin', 'none');
rejects('sign kind none with an approach sign', (d) => (sp(d, 'snakehead').ai.signs.approach = { mode: 'trail', everyS: [2, 4] }), 'snakehead.ai.signs.approach.mode');
accepts('two species with sign kind none share a zone (rule 9 skips none)', (d) => {
  lakeWithSnakehead(d);
  const ai = sp(d, 'grass_carp').ai;
  ai.signs = { kind: 'none', ambientPerFishPerMin: 0, approach: { mode: 'none' } };
  ai.spook.splashRadiusM = Math.min(ai.spook.splashRadiusM, 2.5);
});
rejects('earlyMissVi without earlyMissEn', (d) => {
  lakeWithSnakehead(d);
  zoneOf(d).journalHints.snakehead.earlyMissVi = 'Giật sớm';
}, 'journalHints.snakehead', 'earlyMissVi and earlyMissEn');
rejects('empty earlyMissEn', (d) => {
  lakeWithSnakehead(d);
  Object.assign(zoneOf(d).journalHints.snakehead, { earlyMissVi: 'x', earlyMissEn: ' ' });
}, 'journalHints.snakehead.earlyMissEn');
accepts('earlyMiss hints on an old species', (d) => Object.assign(zoneOf(d).journalHints.tilapia, { earlyMissVi: 'x', earlyMissEn: 'y' }));
