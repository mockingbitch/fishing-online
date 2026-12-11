// Bell rules of bottom fishing (docs/design/phase-6-bottom-fishing.md section 5, proposal
// docs/content/techniques/bottom-fishing.md 3.3): unit tests on synthetic series, then M1 (which
// segments ring and which stay silent) and M2 (a simple classifier reads the species from the bell)
// on the rod tip vectors written by the Go server.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { bellEvents, bellStep, createBellState } from './bell.mjs';

const fishing = JSON.parse(readFileSync(new URL('./data/fishing.json', import.meta.url), 'utf8'));
const species = JSON.parse(readFileSync(new URL('./data/species.json', import.meta.url), 'utf8')).species;
const vectors = JSON.parse(readFileSync(new URL('./testdata/bottom-tip-vectors.json', import.meta.url), 'utf8'));
const P = fishing.methods.bottom.bell;
const bottomOf = Object.fromEntries(species.map((s) => [s.id, s.bottomBite]));

/** Linear series from (t0, dy0) to (t1, dy1) sampled every dt, end included. */
function ramp(t0, dy0, t1, dy1, dt) {
  const out = [];
  const n = Math.round((t1 - t0) / dt);
  for (let k = 0; k <= n; k++) out.push({ t: t0 + k * dt, dy: dy0 + ((dy1 - dy0) * k) / n });
  return out;
}
const join = (...parts) => parts.reduce((acc, p) => acc.concat(acc.length ? p.slice(1) : p), []);
const count = (ev, kind) => ev.filter((e) => !kind || e.kind === kind).length;

// ---------------------------------------------------------------- unit

test('one stroke per strokeM of travel, timed inside the segment', () => {
  const ev = bellEvents(ramp(0, 0, 1, -0.02, 1 / 30), P); // 2 cm at 2 cm/s
  assert.equal(ev.length, 5);
  for (let i = 0; i < ev.length; i++) {
    assert.ok(Math.abs(ev[i].t - (i + 1) * 0.2) < 1e-9, `stroke ${i} at ${ev[i].t}`);
    assert.equal(ev[i].kind, 'light');
    assert.ok(Math.abs(ev[i].speedMs - 0.02) < 1e-9);
  }
});

test('a still tip is silent even when bent', () => {
  const ev = bellEvents(join(ramp(0, 0, 0.2, -0.1, 1 / 30), ramp(0.2, -0.1, 3, -0.1, 1 / 30)), P);
  const late = ev.filter((e) => e.t > 0.2 + 1e-9);
  assert.equal(late.length, 0);
});

test('heavy is decided by dy interpolated at the stroke, not at the segment end', () => {
  // One coarse segment from -2.6 cm to -3.4 cm: travel 0.8 cm = two strokes, at -3.0 cm and -3.4 cm.
  const ev = bellEvents([{ t: 0, dy: -0.026 }, { t: 0.1, dy: -0.034 }], { ...P, maxStrokesPerS: 1000 });
  assert.deepEqual(ev.map((e) => e.kind), ['heavy', 'heavy']);
  // From -2.2 cm to -3.0 cm: the first stroke lies at -2.6 cm (light), the second at -3.0 cm (heavy).
  const ev2 = bellEvents([{ t: 0, dy: -0.022 }, { t: 0.1, dy: -0.03 }], { ...P, maxStrokesPerS: 1000 });
  assert.deepEqual(ev2.map((e) => e.kind), ['light', 'heavy']);
  assert.ok(Math.abs(ev2[0].t - 0.05) < 1e-9);
});

test('a fast rise is one clunk at its start and adds no travel', () => {
  const s = join(ramp(0, -0.05, 0.1, -0.05, 1 / 30), ramp(0.1, -0.05, 0.2, 0.01, 1 / 30), ramp(0.2, 0.01, 1, 0.01, 1 / 30));
  const ev = bellEvents(s, P);
  assert.deepEqual(ev.map((e) => e.kind), ['clunk']);
  assert.ok(Math.abs(ev[0].t - 0.1) < 1e-9);
  assert.ok(ev[0].speedMs >= P.clunkSpeedMs);
});

test('two fast rises split by a slow segment are two clunks', () => {
  const s = join(ramp(0, -0.1, 0.1, -0.05, 1 / 30), ramp(0.1, -0.05, 0.5, -0.05, 1 / 30), ramp(0.5, -0.05, 0.6, 0, 1 / 30));
  assert.equal(count(bellEvents(s, P), 'clunk'), 2);
});

test('a slow rise rings like a fall', () => {
  assert.equal(count(bellEvents(ramp(0, -0.02, 1, 0, 1 / 30), P), 'light'), 5);
});

test('a clunk right after a stroke is kept', () => {
  // A slow partial tick of the rise rings a stroke at its end, the next (fast) tick starts a clunk.
  const ev = bellEvents([{ t: 0, dy: -0.004 }, { t: 0.02, dy: 0 }, { t: 0.03, dy: 0.005 }], P);
  assert.deepEqual(ev.map((e) => e.kind), ['light', 'clunk']);
});

test('a stroke right after a clunk is capped like one after a stroke', () => {
  // Clunk at t = 0 (fast rise), then a fall of exactly strokeM ending 0.02 s later: closer than
  // 1 / maxStrokesPerS (0.0222 s) to the clunk, so it is dropped. Without the clunk counting as the
  // last stroke the two would sound as one smeared knock.
  assert.ok(0.02 < 1 / P.maxStrokesPerS);
  const ev = bellEvents([{ t: 0, dy: -0.05 }, { t: 0.01, dy: 0 }, { t: 0.02, dy: -P.strokeM }], P);
  assert.deepEqual(ev.map((e) => e.kind), ['clunk']);
});

test('strokes closer than 1 / maxStrokesPerS are dropped', () => {
  const ev = bellEvents(ramp(0, 0, 0.1, -0.2, 0.1 / 3), P); // 50 strokes over 0.1 s, cap 45/s
  assert.ok(ev.length <= Math.floor(0.1 * P.maxStrokesPerS) + 1, `${ev.length} strokes`);
  for (let i = 1; i < ev.length; i++) assert.ok(ev[i].t - ev[i - 1].t >= 1 / P.maxStrokesPerS - 1e-12);
});

test('samples with dt <= 0 or non-finite values are ignored', () => {
  const st = createBellState();
  const out = [];
  bellStep(st, 0, 0, P, out);
  bellStep(st, Number.NaN, -1, P, out);
  bellStep(st, 0.1, Number.POSITIVE_INFINITY, P, out);
  bellStep(st, 0, -0.1, P, out);
  bellStep(st, -1, -0.1, P, out);
  assert.equal(out.length, 0);
  assert.equal(st.dy, 0);
  bellStep(st, 0.1, -0.008, P, out);
  assert.equal(out.length, 2);
});

test('the same series fed in one go or sample by sample gives the same strokes', () => {
  const s = join(ramp(0, 0, 0.5, -0.06, 1 / 30), ramp(0.5, -0.06, 0.6, 0.01, 1 / 30), ramp(0.6, 0.01, 1.2, -0.03, 1 / 30));
  const st = createBellState();
  const out = [];
  for (const x of s) bellStep(st, x.t, x.dy, P, out);
  assert.deepEqual(out, bellEvents(s, P));
});

// ---------------------------------------------------------------- M1, M2 on Go vectors

const TICK = 1 / vectors.tickRateHz;
const bites = vectors.bites.map((b) => {
  const samples = b.dyUm.map((um, k) => ({ t: k * TICK, dy: um / 1e6 }));
  return { ...b, samples, events: bellEvents(samples, P) };
});

test('the vectors cover 500 bites of each species with a rod tip signal', () => {
  const per = {};
  for (const b of bites) per[b.species] = (per[b.species] ?? 0) + 1;
  // Every species with a bottomBite, the snakehead included (in species.json, in a zone only
  // through fixtures until the three-species playtest: PLAN.md 16, "Cá lóc (Phase 6)").
  assert.deepEqual(per, Object.fromEntries(species.filter((s) => s.bottomBite).map((s) => [s.id, 500])));
  assert.deepEqual(Object.keys(per).sort(), ['common_carp', 'grass_carp', 'snakehead', 'tilapia']);
  assert.equal(vectors.tickRateHz, fishing.tickRateHz ?? vectors.tickRateHz);
  assert.equal(vectors.leadInS, fishing.bite.leadInS);
  assert.equal(vectors.settleS, fishing.bite.settleS);
});

/** Runs a rule on every bite, collects the failures, and reports the first few. */
function everyBite(filter, rule) {
  const failures = [];
  let n = 0;
  for (const b of bites) {
    if (!filter(b)) continue;
    n++;
    const why = rule(b);
    if (why) failures.push(`${b.species} seed ${b.seed}: ${why}`);
  }
  assert.ok(n > 0, 'no bite matched');
  assert.equal(failures.length, 0, `${failures.length}/${n} bites fail:\n${failures.slice(0, 8).join('\n')}`);
}
const inRange = (ev, a, b) => ev.filter((e) => e.t >= a && e.t <= b);

test('M1 rule 4: no stroke during leadInS, every species', () => {
  everyBite(() => true, (b) => {
    const early = b.events.filter((e) => e.t < vectors.leadInS);
    return early.length ? `${early.length} strokes before ${vectors.leadInS} s, first at ${early[0].t.toFixed(3)}` : '';
  });
});

test('M1 rule 1: tilapia and every pull (common carp, snakehead), no heavy before windowStart - 0.2 s, a heavy in the first 0.3 s', () => {
  everyBite((b) => b.species === 'tilapia' || bottomOf[b.species].kind === 'pull', (b) => {
    // One tick of tolerance at every boundary: a 30 Hz sample cuts across the segment edges, so an
    // interpolated stroke can fall up to one tick early.
    const early = b.events.find((e) => e.kind === 'heavy' && e.t < b.windowStartS - 0.2 - TICK);
    if (early) return `heavy at ${early.t.toFixed(3)} s, window ${b.windowStartS.toFixed(3)}`;
    const opened = inRange(b.events, b.windowStartS, b.windowStartS + 0.3).some((e) => e.kind === 'heavy');
    return opened ? '' : `no heavy in [${b.windowStartS.toFixed(3)}, +0.3]`;
  });
});

test('M1 rule 1: tilapia taps stay below heavyM', () => {
  everyBite((b) => b.species === 'tilapia', (b) => {
    const deep = b.samples.find((s) => s.t < b.windowStartS && s.dy <= -P.heavyM);
    return deep ? `tap reaches ${deep.dy} m at ${deep.t.toFixed(3)} s` : '';
  });
});

test('M1 rule 2: grass carp, one clunk before the window, silence before it, rings at opening, silent hold', () => {
  const holdS = bottomOf.grass_carp.holdS;
  everyBite((b) => b.species === 'grass_carp', (b) => {
    const clunks = b.events.filter((e) => e.kind === 'clunk' && e.t < b.windowStartS).length;
    if (clunks !== 1) return `${clunks} clunks before the window`;
    // The server samples whole ticks: the pull that starts at windowStart already moves the sample of
    // the tick before it, so the silence is checked up to one tick before windowStart.
    const before = inRange(b.events, b.windowStartS - 0.4, b.windowStartS - TICK);
    if (before.length) return `${before.length} strokes in the 0.4 s before the window, first at ${before[0].t.toFixed(3)}`;
    const opening = inRange(b.events, b.windowStartS, b.windowStartS + 0.3).length;
    if (opening < 3) return `${opening} strokes in the first 0.3 s of the window`;
    // The pull ends inside a tick and the release starts inside a tick: the sampled series moves for
    // up to one tick at both ends of the hold.
    const hold = inRange(b.events, b.windowEndS - holdS + TICK, b.windowEndS - TICK);
    return hold.length ? `${hold.length} strokes in the final hold, first at ${hold[0].t.toFixed(3)}` : '';
  });
});

test('M1 rule 3: common carp run >= 30 strokes/s, all heavy', () => {
  const runS = bottomOf.common_carp.runS;
  everyBite((b) => b.species === 'common_carp', (b) => {
    // Interior of the run, one tick away from both ends (the ends fall inside ticks).
    const a = b.windowEndS - runS + TICK;
    const e = b.windowEndS - TICK;
    const run = inRange(b.events, a, e);
    const rate = run.length / (e - a);
    if (rate < 30) return `${rate.toFixed(1)} strokes/s during the run`;
    const notHeavy = run.find((x) => x.kind !== 'heavy');
    return notHeavy ? `${notHeavy.kind} at ${notHeavy.t.toFixed(3)} s in the run` : '';
  });
});

// A listener hears the first heavy stroke "at once" when nothing rang longer than this before it
// (assumed: the snakehead's pull rings about 3 light strokes in the 0.07 s before its first heavy).
const AT_ONCE_S = 0.15;

/**
 * A listener's classifier: decides at the first heavy stroke + 0.3 s, from what it has heard so far.
 * Clunk before the first heavy: grass carp (the slack bite). Else a continuous burst (gaps <= 0.1 s)
 * lasting >= 0.5 s: common carp (the slow pull). Else the bell was silent until AT_ONCE_S before
 * the first heavy: snakehead (no knock, a sudden pull). Else tilapia (short taps).
 */
function classify(events) {
  const firstHeavy = events.find((e) => e.kind === 'heavy');
  if (!firstHeavy) return 'unknown';
  const heard = events.filter((e) => e.t <= firstHeavy.t + 0.3);
  if (heard.some((e) => e.kind === 'clunk' && e.t < firstHeavy.t)) return 'grass_carp';
  let longest = 0;
  let start = heard[0].t;
  for (let i = 1; i < heard.length; i++) {
    if (heard[i].t - heard[i - 1].t > 0.1) start = heard[i].t;
    longest = Math.max(longest, heard[i].t - start);
  }
  if (longest >= 0.5) return 'common_carp';
  return firstHeavy.t - heard[0].t <= AT_ONCE_S ? 'snakehead' : 'tilapia';
}

test('M2 (L4): a simple classifier names the species from the bell in >= 95 % of 2 000 bites, four species', (t) => {
  const confusion = {};
  let right = 0;
  for (const b of bites) {
    const got = classify(b.events);
    confusion[`${b.species}->${got}`] = (confusion[`${b.species}->${got}`] ?? 0) + 1;
    if (got === b.species) right++;
  }
  const rate = right / bites.length;
  assert.equal(bites.length, 2000);
  for (const id of ['tilapia', 'common_carp', 'grass_carp', 'snakehead']) {
    const n = bites.filter((b) => b.species === id).length;
    const ok = confusion[`${id}->${id}`] ?? 0;
    assert.ok(ok >= 0.95 * n, `${id}: ${ok}/${n} right: ${JSON.stringify(confusion)}`);
  }
  assert.ok(rate >= 0.95, `classifier ${(rate * 100).toFixed(1)} %: ${JSON.stringify(confusion)}`);
  t.diagnostic(`classifier ${(rate * 100).toFixed(1)} % right: ${JSON.stringify(confusion)}`);
});

// ---------------------------------------------------------------- reflex budget by the bell

// The least time a listener has between the bell telling them to strike and the end of the strike
// window, grace included. assumed: a target from docs/content/techniques/bottom-fishing.md section 8,
// not playtested; human reaction time to a sound is about 0.15-0.3 s before network delay.
//
// Measured in SERVER time: from the tick whose sample rings the call to the end of the window +
// grace on the server's clock. What the player really has is less: the client draws (and rings) the
// tip one tick behind the newest state (snapshotAlpha, bellTrack.drain), the state takes half a
// round trip to arrive and the strike half a round trip to come back. The diagnostic also prints
// the budget after subtracting DRAW_LAG_TICKS ticks and ASSUMED_RTT_S. Measured 2026-12-09 on the
// 500-bite vectors (min over bites, server time -> after lag and RTT):
//   tilapia     0.588 s -> 0.405 s
//   common_carp 2.132 s -> 1.949 s
//   grass_carp  1.840 s -> 1.656 s
// The test gates on the server-time budget only; the lagged figure is reported, not gated.
const MIN_REFLEX_BUDGET_S = 0.4;
// assumed: a round trip of 150 ms (a far player on a home connection); not measured.
const ASSUMED_RTT_S = 0.15;
// The tip and the bell are drawn one tick behind the newest state (bellTrack.drain, `+ 1`).
const DRAW_LAG_TICKS = 1;
// A pause in the bell a listener hears as silence; assumed, below the grass carp's slackS (0.5 s).
const NOTICED_SILENCE_S = 0.3;

/**
 * The time of the server tick whose sample makes the bell ring the stroke that tells the player to
 * strike, or undefined if it never rings. The bell is fed one sample per tick, as the client does
 * (bellTrack.ts): a stroke is heard when the sample that produces it arrives, not at the moment
 * interpolated inside the segment.
 * - tilapia, common carp: the first 'heavy'.
 * - grass carp: the first stroke after the clunk and the silence that follows it (the bell rings
 *   again: section 2, "lúc chuông kêu lại sau khoảng im").
 */
function actionTickS(b) {
  const st = createBellState();
  const out = [];
  let clunkSeen = false;
  let lastT = -Infinity;
  for (const s of b.samples) {
    const from = out.length;
    bellStep(st, s.t, s.dy, P, out);
    for (let i = from; i < out.length; i++) {
      const e = out[i];
      if (b.species === 'grass_carp') {
        // The tick that ends the rise is part slow and may ring a stroke right after the clunk; that
        // belongs to the clunk. The call is the first stroke after a silence a listener notices.
        if (clunkSeen && e.kind !== 'clunk' && e.t - lastT >= NOTICED_SILENCE_S) return s.t;
        if (e.kind === 'clunk') clunkSeen = true;
        lastT = e.t;
      } else if (e.kind === 'heavy') {
        return s.t;
      }
    }
  }
  return undefined;
}

test('reflex budget: from the stroke that calls the strike to the end of the window + grace, >= 0.4 s for every species', (t) => {
  const graceS = fishing.bite.strikeGraceS;
  const stats = {};
  const failures = [];
  for (const b of bites) {
    const at = actionTickS(b);
    if (at === undefined) {
      failures.push(`${b.species} seed ${b.seed}: the bell never calls the strike`);
      continue;
    }
    const budget = b.windowEndS + graceS - at;
    const st = (stats[b.species] ??= { min: Infinity, max: -Infinity, sum: 0, n: 0, lead: Infinity });
    st.min = Math.min(st.min, budget);
    st.max = Math.max(st.max, budget);
    st.sum += budget;
    st.n++;
    // How early the call comes relative to the window opening (negative: before it opens).
    st.lead = Math.min(st.lead, at - b.windowStartS);
    if (!(budget >= MIN_REFLEX_BUDGET_S)) failures.push(`${b.species} seed ${b.seed}: budget ${budget.toFixed(3)} s`);
  }
  for (const [id, st] of Object.entries(stats)) {
    const lag = DRAW_LAG_TICKS * TICK + ASSUMED_RTT_S;
    t.diagnostic(`${id}: budget (server time) min ${st.min.toFixed(3)} s, mean ${(st.sum / st.n).toFixed(3)} s, max ${st.max.toFixed(3)} s over ${st.n} bites; call at windowStart ${st.lead >= 0 ? '+' : ''}${st.lead.toFixed(3)} s at the earliest; after ${DRAW_LAG_TICKS} tick of drawing lag and an assumed RTT of ${ASSUMED_RTT_S} s: min ${(st.min - lag).toFixed(3)} s, mean ${(st.sum / st.n - lag).toFixed(3)} s`);
  }
  assert.deepEqual(Object.keys(stats).sort(), ['common_carp', 'grass_carp', 'snakehead', 'tilapia']);
  assert.equal(failures.length, 0, `${failures.length} bites fail:\n${failures.slice(0, 8).join('\n')}`);
});

test('reflex budget: the call never comes before the window opens by more than one tick', () => {
  // A strike before windowStart is early (a miss), so the stroke that calls the strike must not lead
  // the window. The heavy bell of a pull (common carp, snakehead) leads by design (windowStart - 0.2 s
  // .. windowStart, pullHeavyProblem); the others ring at or after the opening.
  everyBite(() => true, (b) => {
    const at = actionTickS(b);
    if (at === undefined) return 'no call';
    const lead = bottomOf[b.species].kind === 'pull' ? 0.2 + TICK : TICK;
    return at < b.windowStartS - lead - 1e-9 ? `call at ${at.toFixed(3)} s, window opens at ${b.windowStartS.toFixed(3)} s` : '';
  });
});
