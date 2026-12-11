// Tests of geometry.mjs (lake and channel worlds) and of the world rules of the validator for a
// channel, docs/design/phase-6-river-step0.md sections 1 and 2. Each validator rule has a case
// that breaks it and the flat-channel fixture as the case that passes.
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { applyFixture, loadData } from './fixtures.mjs';
import { channelCoords, inWater, isLakeWorld, isWalkable, worldBounds } from './geometry.mjs';
import * as validate from './validate.mjs';
import { validateAll } from './validate.mjs';

const CHANNEL = 'channel_flat_01';
const withChannel = () => applyFixture(loadData(), 'flat-channel');
const channelOf = (d) => d.zones.zones.find((z) => z.id === CHANNEL);
const lakeOf = (d) => d.zones.zones.find((z) => z.id === 'freshwater_lake_01');

// ---- geometry.mjs
test('validate.mjs re-exports the geometry', () => {
  assert.equal(validate.isWalkable, isWalkable);
  assert.equal(validate.inWater, inWater);
  assert.equal(validate.worldBounds, worldBounds);
  assert.equal(validate.channelCoords, channelCoords);
  assert.equal(validate.isLakeWorld, isLakeWorld);
});

test('isLakeWorld tells the two worlds apart', () => {
  const d = withChannel();
  assert.equal(isLakeWorld(lakeOf(d).world), true);
  assert.equal(isLakeWorld(channelOf(d).world), false);
});

test('channel: coordinates, walkable band and water', () => {
  const w = channelOf(withChannel()).world; // origin (-100, 10), 200 x 28, walkNM [-14, -0.5], groyne s 72-75, n 0-7
  assert.deepEqual(channelCoords(w.channel, -100, 10), { s: 0, n: 0 });
  assert.deepEqual(channelCoords(w.channel, 0, 8), { s: 100, n: -2 });
  // Walkable: s in [0, 200], n in [-14, -0.5], ends inclusive.
  assert.equal(isWalkable(w, 0, 8), true, 'on the bank');
  assert.equal(isWalkable(w, 0, 9.5), true, 'bank edge, inclusive');
  assert.equal(isWalkable(w, 0, 9.6), false, 'between the bank and the water');
  assert.equal(isWalkable(w, 0, -4), true, 'outer edge, inclusive');
  assert.equal(isWalkable(w, 0, -4.1), false, 'beyond the outer edge');
  assert.equal(isWalkable(w, -100, 8), true, 'upstream end, inclusive');
  assert.equal(isWalkable(w, -100.01, 8), false, 'beyond the upstream end');
  assert.equal(isWalkable(w, 100, 8), true, 'downstream end, inclusive');
  assert.equal(isWalkable(w, 100.01, 8), false, 'beyond the downstream end');
  assert.equal(isWalkable(w, 0, 20), false, 'in the water');
  // Water: 0 < s < 200, 0 < n < 28, not in the groyne (closed).
  assert.equal(inWater(w, 0, 20), true, 'mid channel');
  assert.equal(inWater(w, 0, 10), false, 'near bank line is not water');
  assert.equal(inWater(w, 0, 38), false, 'far bank line is not water');
  assert.equal(inWater(w, -100, 20), false, 'upstream end is not water');
  assert.equal(inWater(w, 100, 20), false, 'downstream end is not water');
  assert.equal(inWater(w, 101, 20), false, 'beyond the downstream end');
  assert.equal(inWater(w, -28.01, 12), true, 'just upstream of the groyne');
  assert.equal(inWater(w, -28, 12), false, 'groyne upstream face, closed');
  assert.equal(inWater(w, -26.5, 13), false, 'inside the groyne');
  assert.equal(inWater(w, -25, 17), false, 'groyne corner, closed');
  assert.equal(inWater(w, -24.99, 17), true, 'just past the groyne');
  assert.equal(inWater(w, -26.5, 17.01), true, 'just beyond the groyne tip');
  for (const [x, z] of [[NaN, 20], [0, NaN], [Infinity, 20], [0, -Infinity]]) {
    assert.equal(inWater(w, x, z), false, `inWater(${x}, ${z})`);
    assert.equal(isWalkable(w, x, z), false, `isWalkable(${x}, ${z})`);
  }
  assert.deepEqual(worldBounds(w), { minX: -100, minZ: 10, sizeX: 200, sizeZ: 28 });
});

test('channel without solids: everything inside the rectangle is water', () => {
  const w = structuredClone(channelOf(withChannel()).world);
  delete w.solids;
  assert.equal(inWater(w, -26.5, 13), true);
});

test('lake: geometry unchanged by the move', () => {
  const w = lakeOf(loadData()).world; // centre (0, 60), radii 70/50, band 14
  assert.equal(inWater(w, 0, 60), true);
  assert.equal(inWater(w, 0, 10), false, 'shoreline is ground');
  assert.equal(inWater(w, 0, 10.001), true);
  assert.equal(inWater(w, NaN, 60), false);
  assert.equal(isWalkable(w, 0, 10), true);
  assert.equal(isWalkable(w, NaN, 6), false);
  assert.deepEqual(worldBounds(w), { minX: -70, minZ: 10, sizeX: 140, sizeZ: 100 });
});

// ---- validator rules on a channel
test('the flat-channel fixture is valid and adds only channel_flat_01', () => {
  const real = loadData();
  const d = withChannel();
  assert.deepEqual(validateAll(d), []);
  assert.deepEqual(d.zones.zones.map((z) => z.id), [...real.zones.zones.map((z) => z.id), CHANNEL]);
  assert.deepEqual(lakeOf(d), lakeOf(real));
  assert.equal(channelOf(d).inMvp, false);
});

function rejects(name, mutate, ...fragments) {
  test(`channel rejects: ${name}`, () => {
    const d = withChannel();
    mutate(d);
    const problems = validateAll(d);
    assert.ok(problems.length > 0, 'expected at least one problem');
    for (const fragment of fragments) {
      assert.ok(problems.some((p) => p.includes(fragment)), `no problem mentions "${fragment}". Got:\n${problems.join('\n')}`);
    }
  });
}
function accepts(name, mutate) {
  test(`channel accepts: ${name}`, () => {
    const d = withChannel();
    mutate(d);
    assert.deepEqual(validateAll(d), []);
  });
}
const cz = (d) => channelOf(d);

// Rule 1: exactly one of lake, channel.
rejects('both lake and channel', (d) => (cz(d).world.lake = structuredClone(lakeOf(d).world.lake)), 'needs exactly one of lake, channel');
rejects('neither lake nor channel', (d) => delete cz(d).world.channel, 'needs exactly one of lake, channel');
rejects('a lake with neither', (d) => delete lakeOf(d).world.lake, 'needs exactly one of lake, channel');
// Rule 2: what each geometry needs.
rejects('a lake without shoreBandM', (d) => delete lakeOf(d).world.shoreBandM, 'shoreBandM');
rejects('a channel with shoreBandM', (d) => (cz(d).world.shoreBandM = 14), 'unknown key "shoreBandM"');
rejects('a lake with walkNM', (d) => (lakeOf(d).world.walkNM = [-14, -0.5]), 'unknown key "walkNM"');
rejects('a channel without walkNM', (d) => delete cz(d).world.walkNM, 'walkNM');
rejects('walkNM reaching into the water', (d) => (cz(d).world.walkNM = [-14, 0.5]), 'walkNM');
rejects('walkNM reversed', (d) => (cz(d).world.walkNM = [-0.5, -14]), 'walkNM');
rejects('zero lengthM', (d) => (cz(d).world.channel.lengthM = 0), 'lengthM');
rejects('negative widthM', (d) => (cz(d).world.channel.widthM = -1), 'widthM');
rejects('non-finite originX', (d) => (cz(d).world.channel.originX = 'x'), 'originX');
accepts('no solids (defaults to none)', (d) => delete cz(d).world.solids);
accepts('walkNM ending exactly on the bank line', (d) => (cz(d).world.walkNM = [-14, 0]));
// Rule 3: solids.
rejects('duplicate solid id', (d) => cz(d).world.solids.push({ id: 'groyne_01', rect: { sM: [120, 122], nM: [0, 5] } }), 'duplicate id');
rejects('solid past the downstream end', (d) => (cz(d).world.solids[0].rect.sM = [190, 210]), 'rect.sM', 'inside the channel');
rejects('solid on the bank', (d) => (cz(d).world.solids[0].rect.nM = [-2, 7]), 'rect.nM');
rejects('solid with an empty span', (d) => (cz(d).world.solids[0].rect.sM = [72, 72]), 'rect.sM');
rejects('solid with an unknown key', (d) => (cz(d).world.solids[0].height = 2), 'unknown key "height"');
// Rule 4: reed arcs belong to a lake.
rejects('a channel with reed arcs', (d) => (cz(d).features = { reedArcs: [] }), 'a channel has no reed arcs');
rejects('a lake without features', (d) => delete lakeOf(d).features, 'features');
accepts('a channel with empty features', (d) => (cz(d).features = {}));
// Rule 5: region shapes, strip cover, last region.
rejects('a circle in a channel', (d) => (cz(d).habitats.regions[0] = { ...cz(d).habitats.regions[0], rect: undefined, circle: { x: -20, z: 14, radiusM: 5 } }), 'circle: a channel region uses strip or rect');
rejects('a strip in a lake', (d) => (lakeOf(d).habitats.regions[0].strip = { nM: [0, 4] }), 'strip: a lake region uses circle or shoreBand');
rejects('a region with both strip and rect', (d) => (cz(d).habitats.regions[0].strip = { nM: [0, 4] }), 'needs exactly one of strip, rect');
rejects('strips leaving a gap', (d) => (cz(d).habitats.regions[2].strip.nM = [5, 10]), 'the strips must cover nM [0, 28]', 'nM 4.6 is not covered');
rejects('strips not reaching the far bank', (d) => (cz(d).habitats.regions[4].strip.nM = [23, 27]), 'nM 27 is not covered');
rejects('a strip beyond the far bank', (d) => (cz(d).habitats.regions[4].strip.nM = [23, 29]), 'strip.nM');
rejects('a rect outside the channel', (d) => (cz(d).habitats.regions[0].rect.sM = [190, 201]), 'rect.sM');
rejects('the last region a rect', (d) => cz(d).habitats.regions.push({ ...structuredClone(cz(d).habitats.regions[0]), id: 'tail' }), 'the last region of a channel must be a strip');
rejects('a lake shoreBand region in a channel', (d) => (cz(d).habitats.regions[4] = { ...cz(d).habitats.regions[4], strip: undefined, shoreBand: { distM: [0, null], reedArcsOnly: false } }), 'shoreBand: a channel region uses strip or rect');
accepts('overlapping strips', (d) => (cz(d).habitats.regions[2].strip.nM = [4, 10]));
accepts('strips in any order', (d) => {
  const r = cz(d).habitats.regions;
  [r[1], r[3]] = [r[3], r[1]];
});
// Rule 6: every spawn point is walkable.
rejects('a spawn point in the water', (d) => (cz(d).world.spawnPoints[0] = { x: -70, z: 20, yaw: 0 }), 'is not on the walkable shore band');
rejects('a spawn point past the end', (d) => (cz(d).world.spawnPoints[0] = { x: 101, z: 8, yaw: 0 }), 'is not on the walkable shore band');
rejects('a spawn point between bank and water', (d) => (cz(d).world.spawnPoints[0] = { x: -70, z: 9.8, yaw: 0 }), 'is not on the walkable shore band');

test('validator does not throw on broken channel shapes', () => {
  for (const mutate of [
    (d) => (cz(d).world.channel = null),
    (d) => (cz(d).world.solids = 'groyne'),
    (d) => (cz(d).world.solids[0].rect = null),
    (d) => (cz(d).habitats.regions[1].strip = null),
    (d) => (cz(d).habitats.regions[0].rect = 3),
    (d) => (cz(d).world.walkNM = null),
  ]) {
    const d = withChannel();
    mutate(d);
    let problems;
    assert.doesNotThrow(() => (problems = validateAll(d)));
    assert.ok(problems.length > 0);
  }
});
