#!/usr/bin/env node
/**
 * Writes, from the reference implementation:
 *   - testdata/movement-vectors.json: movement on the lake (zone freshwater_lake_01 of the real data);
 *   - testdata/movement-vectors-channel.json: movement on a channel (zone channel_flat_01 of the
 *     flat-channel fixture, docs/design/phase-6-river-step0.md section 3);
 *   - testdata/geometry-vectors.json: isWalkable, inWater, worldBounds and channelCoords
 *     (geometry.mjs) on both worlds.
 * The Go server replays these vectors in its tests, which is what keeps the
 * two implementations identical. Run with --check to verify without writing: the check
 * recomputes every expectation from the stored inputs (see the comment at --check).
 * Without --check a file whose stored vectors still pass the check is left as it is, byte for
 * byte, so adding one file never rewrites another (the lake vectors are pinned by R0).
 */
import { readFileSync, writeFileSync } from 'node:fs';
import { applyFixture, loadData } from './fixtures.mjs';
import { channelCoords, inWater, isWalkable, worldBounds } from './geometry.mjs';
import { clampDirection, stepMovement } from './movement.mjs';

const LAKE_ZONE_ID = 'freshwater_lake_01';
const CHANNEL_ZONE_ID = 'channel_flat_01';
const CHANNEL_FIXTURE = 'flat-channel';
const zoneById = (data, id) => {
  const z = data.zones.zones.find((zz) => zz.id === id);
  if (!z) throw new Error(`zone ${id} not found`);
  return z;
};
const zone = zoneById(loadData(), LAKE_ZONE_ID);
const channelZone = zoneById(applyFixture(loadData(), CHANNEL_FIXTURE), CHANNEL_ZONE_ID);
const DT = 1 / 30;
const out = new URL('./testdata/movement-vectors.json', import.meta.url);
const outChannel = new URL('./testdata/movement-vectors-channel.json', import.meta.url);
const outGeometry = new URL('./testdata/geometry-vectors.json', import.meta.url);

/** Small deterministic generator so the random-walk case is reproducible. */
function lcg(seed) {
  let s = seed >>> 0;
  return () => ((s = (Math.imul(s, 1664525) + 1013904223) >>> 0) / 4294967296);
}

const repeat = (input, n) => Array.from({ length: n }, () => ({ ...input }));
const input = (dirX, dirZ, run = false, yaw = 0) => ({ dirX, dirZ, run, yaw });

const cases = [
  { name: 'stand still', start: { x: 0, z: 6 }, inputs: repeat(input(0, 0), 5) },
  { name: 'walk east along the bank', start: { x: 0, z: 6 }, inputs: repeat(input(1, 0), 30) },
  { name: 'run west', start: { x: 0, z: 6 }, inputs: repeat(input(-1, 0, true, 1.5), 30) },
  { name: 'diagonal input is normalised', start: { x: 0, z: 6 }, inputs: repeat(input(1, -1), 20) },
  { name: 'over-long direction is clamped', start: { x: 0, z: 6 }, inputs: repeat(input(5, 0), 10) },
  { name: 'half-speed analogue input', start: { x: 0, z: 6 }, inputs: repeat(input(0.5, 0), 10) },
  { name: 'walk into the water and stop at the shoreline', start: { x: 0, z: 6 }, inputs: repeat(input(0, 1, true), 60) },
  { name: 'slide along the shoreline', start: { x: 20, z: 6 }, inputs: repeat(input(0.7, 0.7, true), 90) },
  { name: 'walk off the outer edge and stop', start: { x: 0, z: 6 }, inputs: repeat(input(0, -1, true), 120) },
  { name: 'slide along the outer edge', start: { x: 10, z: -2 }, inputs: repeat(input(0.7, -0.7, true), 90) },
  // Locks the slide order: from this point both the x-only and the z-only step are walkable,
  // while the full step is not. The rule takes x.
  { name: 'slide prefers the x axis when both axes are open', start: { x: 0, z: 9.97 }, inputs: repeat(input(0.7, 0.7, true), 6) },
  // Starts within a fraction of a millimetre of the shoreline, where rounding decides walkability.
  { name: 'walk along the exact shoreline', start: { x: 0, z: 10 }, inputs: repeat(input(1, 0.02), 40) },
  { name: 'walk along the exact outer edge', start: { x: 0, z: -4 }, inputs: repeat(input(-1, -0.02), 40) },
  { name: 'non-finite input does nothing', start: { x: 0, z: 6 }, inputs: [input(NaN, 1), input(1, Infinity), input(0, 0, false, NaN)] },
  { name: 'yaw wraps', start: { x: 0, z: 6 }, inputs: [input(0, 0, false, 7), input(0, 0, false, -7), input(0, 0, false, Math.PI)] },
  (() => {
    const rnd = lcg(42);
    const inputs = Array.from({ length: 400 }, () => input(rnd() * 2 - 1, rnd() * 2 - 1, rnd() < 0.5, rnd() * 8 - 4));
    return { name: 'random walk, 400 ticks', start: { x: -30, z: 14 }, inputs };
  })(),
];

// JSON cannot carry NaN or Infinity; they are written as strings and decoded by the reader.
const encode = (v) => (Number.isFinite(v) ? v : String(v));

// ---- boundary probes
// Points within a few units-in-the-last-place of the shoreline and of the outer
// edge, where one rounding difference (for example a fused multiply-add) flips
// the answer. These pin isWalkable itself, not just the paths players happen to walk.
const f64 = new Float64Array(1);
const u64 = new BigUint64Array(f64.buffer);
function nudge(value, ulps) {
  f64[0] = value;
  u64[0] += BigInt(value >= 0 ? ulps : -ulps);
  return f64[0];
}
const walkable = [];
{
  const { centerX, centerZ, radiusX, radiusZ } = zone.world.lake;
  const rnd = lcg(7);
  for (const grow of [0, zone.world.shoreBandM]) {
    for (let i = 0; i < 1500; i++) {
      const angle = rnd() * Math.PI * 2;
      const bx = centerX + (radiusX + grow) * Math.cos(angle);
      const bz = centerZ + (radiusZ + grow) * Math.sin(angle);
      const x = nudge(bx, Math.floor(rnd() * 9) - 4);
      const z = nudge(bz, Math.floor(rnd() * 9) - 4);
      walkable.push({ x, z, expect: isWalkable(zone.world, x, z) });
    }
  }
}
// Directions whose length is within a few ulps of 1, where the clamp decision is sensitive.
const clamp = [];
{
  const rnd = lcg(11);
  for (let i = 0; i < 600; i++) {
    const angle = rnd() * Math.PI * 2;
    const dirX = nudge(Math.cos(angle), Math.floor(rnd() * 9) - 4);
    const dirZ = nudge(Math.sin(angle), Math.floor(rnd() * 9) - 4);
    const out = clampDirection(dirX, dirZ);
    clamp.push({ dirX, dirZ, expectX: out.dirX, expectZ: out.dirZ });
  }
}

function replay(z, list) {
  return list.map((c) => {
    let state = { x: c.start.x, z: c.start.z, yaw: 0, moving: false, running: false };
    const steps = c.inputs.map((inp) => {
      state = stepMovement(state, inp, z, DT);
      return {
        input: { dirX: encode(inp.dirX), dirZ: encode(inp.dirZ), run: inp.run, yaw: encode(inp.yaw) },
        expect: { ...state },
      };
    });
    return { name: c.name, start: c.start, steps };
  });
}

const vectors = {
  note: 'Generated by make-movement-vectors.mjs from movement.mjs. Do not edit by hand. Non-finite numbers are the strings "NaN", "Infinity", "-Infinity".',
  zoneId: zone.id,
  dt: DT,
  walkable,
  clamp,
  cases: replay(zone, cases),
};

// ---- channel movement (no trigonometry anywhere: every input is exact)
const ch = channelZone.world.channel;
const [n0, n1] = channelZone.world.walkNM;
const bankZ = (n) => ch.originZ + n;
const sX = (s) => ch.originX + s;
const midZ = bankZ((n0 + n1) / 2);
const channelCases = [
  { name: 'stand still', start: { x: 0, z: 8 }, inputs: repeat(input(0, 0), 5) },
  { name: 'walk downstream along the bank', start: { x: 0, z: 8 }, inputs: repeat(input(1, 0), 30) },
  { name: 'run upstream', start: { x: 0, z: 8 }, inputs: repeat(input(-1, 0, true, 1.5), 30) },
  { name: 'diagonal input is normalised', start: { x: 0, z: 8 }, inputs: repeat(input(1, -1), 20) },
  { name: 'walk into the water and stop at the bank', start: { x: 0, z: 8 }, inputs: repeat(input(0, 1, true), 60) },
  { name: 'slide along the bank', start: { x: 20, z: 8 }, inputs: repeat(input(0.7, 0.7, true), 90) },
  { name: 'walk off the outer edge and stop', start: { x: 0, z: 8 }, inputs: repeat(input(0, -1, true), 200) },
  { name: 'run past the downstream end and stop', start: { x: sX(ch.lengthM) - 3, z: midZ }, inputs: repeat(input(1, 0, true), 60) },
  { name: 'run past the upstream end and stop', start: { x: sX(0) + 3, z: midZ }, inputs: repeat(input(-1, 0, true), 60) },
  { name: 'slide into the downstream corner', start: { x: sX(ch.lengthM) - 4, z: bankZ(n1) - 1 }, inputs: repeat(input(0.7, 0.7, true), 90) },
  { name: 'walk along the exact bank edge', start: { x: 0, z: bankZ(n1) }, inputs: repeat(input(1, 0.02), 40) },
  { name: 'walk along the exact outer edge', start: { x: 0, z: bankZ(n0) }, inputs: repeat(input(-1, -0.02), 40) },
  { name: 'walk in front of the groyne', start: { x: sX(70), z: bankZ(n1) }, inputs: repeat(input(1, 1), 120) },
  { name: 'non-finite input does nothing', start: { x: 0, z: 8 }, inputs: [input(NaN, 1), input(1, Infinity), input(0, 0, false, NaN)] },
  (() => {
    const rnd = lcg(43);
    const inputs = Array.from({ length: 400 }, () => input(rnd() * 2 - 1, rnd() * 2 - 1, rnd() < 0.5, rnd() * 8 - 4));
    return { name: 'random walk, 400 ticks', start: { x: -30, z: 2 }, inputs };
  })(),
];
// Points a few ulps either side of every edge of the walkable band, built from the edges by
// nudging, so the inputs are exact in any JavaScript engine.
const channelWalkable = [];
{
  const rnd = lcg(17);
  const edges = [
    ...[0, ch.lengthM].map((s) => () => ({ x: sX(s), z: bankZ(n0 + (n1 - n0) * rnd()) })),
    ...[n0, n1].map((n) => () => ({ x: sX(ch.lengthM * rnd()), z: bankZ(n) })),
  ];
  for (const edge of edges) {
    for (let i = 0; i < 200; i++) {
      const p = edge();
      const x = nudge(p.x, Math.floor(rnd() * 9) - 4);
      const z = nudge(p.z, Math.floor(rnd() * 9) - 4);
      channelWalkable.push({ x, z, expect: isWalkable(channelZone.world, x, z) });
    }
  }
}
const channelVectors = {
  note: vectors.note,
  zoneId: channelZone.id,
  fixture: CHANNEL_FIXTURE,
  dt: DT,
  walkable: channelWalkable,
  clamp: [],
  cases: replay(channelZone, channelCases),
};

// ---- geometry: isWalkable, inWater, worldBounds, channelCoords on both worlds
const probe = (world, x, z) => ({ x: encode(x), z: encode(z), walkable: isWalkable(world, x, z), inWater: inWater(world, x, z) });
const decode = (v) => (typeof v === 'string' ? Number(v) : v);
const nonFinite = [[NaN, 0], [0, NaN], [Infinity, 0], [0, -Infinity], [NaN, NaN]];
const lakeProbes = [];
{
  const { centerX, centerZ, radiusX, radiusZ } = zone.world.lake;
  const rnd = lcg(23);
  // Near the shoreline (inWater flips there) and the outer edge of the band.
  for (const grow of [0, zone.world.shoreBandM]) {
    for (let i = 0; i < 500; i++) {
      const angle = rnd() * Math.PI * 2;
      const x = nudge(centerX + (radiusX + grow) * Math.cos(angle), Math.floor(rnd() * 9) - 4);
      const z = nudge(centerZ + (radiusZ + grow) * Math.sin(angle), Math.floor(rnd() * 9) - 4);
      lakeProbes.push(probe(zone.world, x, z));
    }
  }
  for (let i = 0; i < 200; i++) lakeProbes.push(probe(zone.world, centerX + (rnd() * 2 - 1) * 1.3 * (radiusX + zone.world.shoreBandM), centerZ + (rnd() * 2 - 1) * 1.3 * (radiusZ + zone.world.shoreBandM)));
  for (const [x, z] of nonFinite) lakeProbes.push(probe(zone.world, x, z));
}
const channelProbes = [];
const coords = [];
{
  const w = channelZone.world;
  const rnd = lcg(29);
  const solids = w.solids ?? [];
  // Every edge of the water (both ends, both banks) and of every solid, a few ulps either side.
  const sEdges = [0, ch.lengthM, ...solids.flatMap((sd) => sd.rect.sM)];
  const nEdges = [0, ch.widthM, n0, n1, ...solids.flatMap((sd) => sd.rect.nM)];
  for (const s of sEdges) {
    for (let i = 0; i < 100; i++) {
      const x = nudge(sX(s), Math.floor(rnd() * 9) - 4);
      const z = bankZ(n0 + (ch.widthM - n0) * rnd());
      channelProbes.push(probe(w, x, z));
    }
  }
  for (const n of nEdges) {
    for (let i = 0; i < 100; i++) {
      const x = sX(-2 + (ch.lengthM + 4) * rnd());
      const z = nudge(bankZ(n), Math.floor(rnd() * 9) - 4);
      channelProbes.push(probe(w, x, z));
    }
  }
  // Corners of every solid, exactly and a few ulps around.
  for (const sd of solids) {
    for (const s of sd.rect.sM) for (const n of sd.rect.nM) {
      for (const k of [-2, -1, 0, 1, 2]) channelProbes.push(probe(w, nudge(sX(s), k), nudge(bankZ(n), -k)));
    }
  }
  for (let i = 0; i < 300; i++) channelProbes.push(probe(w, sX(-10 + (ch.lengthM + 20) * rnd()), bankZ(n0 - 5 + (ch.widthM - n0 + 10) * rnd())));
  for (const [x, z] of nonFinite) channelProbes.push(probe(w, x, z));
  for (let i = 0; i < 50; i++) {
    const x = -300 + 600 * rnd();
    const z = -300 + 600 * rnd();
    coords.push({ x, z, ...channelCoords(ch, x, z) });
  }
}
const geometry = {
  note: 'Generated by make-movement-vectors.mjs from geometry.mjs. Do not edit by hand. Non-finite numbers are the strings "NaN", "Infinity", "-Infinity".',
  worlds: [
    { zoneId: zone.id, fixture: null, bounds: worldBounds(zone.world), probes: lakeProbes },
    { zoneId: channelZone.id, fixture: CHANNEL_FIXTURE, bounds: worldBounds(channelZone.world), probes: channelProbes, coords },
  ],
};

// ---- check and write
// The boundary probes of the lake are drawn with Math.cos/Math.sin, which V8 does not promise to
// round the same way in every Node release (Node 24.21 differs from the generating release by one
// ulp on a few angles). So the probes are not regenerated here: the stored inputs are kept and only
// the expectations are recomputed from them. The walking cases use no trigonometry to build inputs
// and are compared whole.
function movementStale(text, fresh, z) {
  let stored;
  try {
    stored = JSON.parse(text);
  } catch {
    return 'missing or unreadable';
  }
  const { walkable: storedWalkable, clamp: storedClamp, ...storedRest } = stored;
  const { walkable: freshWalkable, clamp: freshClamp, ...rest } = fresh;
  if (JSON.stringify(storedRest) !== JSON.stringify(rest)) return 'walking cases differ';
  if (!Array.isArray(storedWalkable) || storedWalkable.length !== freshWalkable.length) return 'walkable probe count differs';
  if (!Array.isArray(storedClamp) || storedClamp.length !== freshClamp.length) return 'clamp probe count differs';
  for (const [i, w] of storedWalkable.entries()) {
    if (isWalkable(z.world, w.x, w.z) !== w.expect) return `walkable[${i}] expectation differs`;
  }
  for (const [i, c] of storedClamp.entries()) {
    const r = clampDirection(c.dirX, c.dirZ);
    if (!Object.is(r.dirX, c.expectX) || !Object.is(r.dirZ, c.expectZ)) return `clamp[${i}] expectation differs`;
  }
  return null;
}

function geometryStale(text) {
  let stored;
  try {
    stored = JSON.parse(text);
  } catch {
    return 'missing or unreadable';
  }
  if (stored.note !== geometry.note || !Array.isArray(stored.worlds) || stored.worlds.length !== geometry.worlds.length) return 'layout differs';
  for (const [i, fresh] of geometry.worlds.entries()) {
    const old = stored.worlds[i];
    const world = fresh.zoneId === zone.id ? zone.world : channelZone.world;
    if (old.zoneId !== fresh.zoneId || old.fixture !== fresh.fixture) return `worlds[${i}] names another zone`;
    if (JSON.stringify(old.bounds) !== JSON.stringify(fresh.bounds)) return `worlds[${i}].bounds differ`;
    if (JSON.stringify(old.coords) !== JSON.stringify(fresh.coords)) return `worlds[${i}].coords differ`;
    if (!Array.isArray(old.probes) || old.probes.length !== fresh.probes.length) return `worlds[${i}] probe count differs`;
    for (const [k, p] of old.probes.entries()) {
      const x = decode(p.x);
      const z = decode(p.z);
      if (isWalkable(world, x, z) !== p.walkable || inWater(world, x, z) !== p.inWater) return `worlds[${i}].probes[${k}] expectation differs`;
    }
  }
  return null;
}

const files = [
  { url: out, text: `${JSON.stringify(vectors)}\n`, stale: (t) => movementStale(t, vectors, zone) },
  { url: outChannel, text: `${JSON.stringify(channelVectors)}\n`, stale: (t) => movementStale(t, channelVectors, channelZone) },
  { url: outGeometry, text: `${JSON.stringify(geometry)}\n`, stale: geometryStale },
];
const read = (url) => {
  try {
    return readFileSync(url, 'utf8');
  } catch {
    return '';
  }
};
const name = (url) => url.pathname.split('/').slice(-2).join('/');
if (process.argv.includes('--check')) {
  let failed = false;
  for (const f of files) {
    const stale = f.stale(read(f.url));
    if (stale) {
      console.error(`${name(f.url)} is out of date (${stale}); run: node make-movement-vectors.mjs`);
      failed = true;
    }
  }
  if (failed) process.exit(1);
  console.log('movement vectors: up to date');
} else {
  for (const f of files) {
    if (f.stale(read(f.url)) === null) {
      console.log(`${name(f.url)}: up to date, left as it is`);
      continue;
    }
    writeFileSync(f.url, f.text);
    console.log(`${name(f.url)}: written`);
  }
}
