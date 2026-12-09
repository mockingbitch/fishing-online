// Bite bell of bottom fishing: turns the rod tip deflection the server sends (tip_dy, metres,
// negative down) into bell strokes. Presentation only: the server decides the bite and the strike
// window, the client only rings. Pure functions, shared by the client (bellTrack.ts) and the bell
// rules test (bell.test.mjs, run on vectors the Go server writes).
//
// Rules (docs/design/phase-6-bottom-fishing.md section 3, docs/content/techniques/bottom-fishing.md 3.3):
// - A segment going up at v >= clunkSpeedMs is a clunk: one 'clunk' at the start of each run of
//   consecutive fast rising segments. It adds no travel.
// - Any other segment adds |delta dy| to the travel; every strokeM of travel is one stroke, timed by
//   linear interpolation inside the segment. The stroke is 'heavy' when the tip deflection
//   interpolated at the moment of the stroke is <= -heavyM, otherwise 'light'.
// - A light or heavy stroke closer than 1 / maxStrokesPerS to the previous one is dropped. A clunk
//   is never dropped (at most one per run of fast rising segments).
// - A sample with dt <= 0 or a non-finite value is ignored.

/** @returns {import('./bell.d.mts').BellState} */
export function createBellState() {
  return { t: 0, dy: 0, travelM: 0, lastStrokeT: -Infinity, inClunk: false, started: false };
}

/**
 * Feeds one sample. Strokes are appended to out (never allocated otherwise), in time order.
 * @param {import('./bell.d.mts').BellState} state
 * @param {number} t seconds
 * @param {number} dy metres, negative down
 * @param {import('./bell.d.mts').BellParams} p
 * @param {import('./bell.d.mts').BellEvent[]} out
 */
export function bellStep(state, t, dy, p, out) {
  if (!Number.isFinite(t) || !Number.isFinite(dy)) return;
  if (!state.started) {
    state.started = true;
    state.t = t;
    state.dy = dy;
    return;
  }
  const dt = t - state.t;
  if (!(dt > 0)) return;
  const t0 = state.t;
  const dy0 = state.dy;
  const ddy = dy - dy0;
  const v = ddy / dt;
  state.t = t;
  state.dy = dy;
  const minGap = 1 / p.maxStrokesPerS;

  if (v >= p.clunkSpeedMs) {
    if (!state.inClunk) {
      state.inClunk = true;
      // A clunk is never dropped by the cap: there is at most one per run of fast rising segments,
      // and losing it (to a stroke a sampling tick earlier) would hide the grass carp's slack bite.
      state.lastStrokeT = t0;
      out.push({ t: t0, kind: 'clunk', speedMs: v });
    }
    return;
  }
  state.inClunk = false;

  const dist = Math.abs(ddy);
  if (dist === 0) return;
  const speed = dist / dt;
  // Travel already accumulated before this segment; the k-th stroke of the segment lands where the
  // running travel reaches strokeM.
  let need = p.strokeM - state.travelM;
  state.travelM += dist;
  while (state.travelM >= p.strokeM) {
    state.travelM -= p.strokeM;
    const f = Math.min(1, Math.max(0, need / dist));
    const ts = t0 + f * dt;
    const dys = dy0 + f * ddy;
    need += p.strokeM;
    if (ts - state.lastStrokeT < minGap) continue;
    state.lastStrokeT = ts;
    out.push({ t: ts, kind: dys <= -p.heavyM ? 'heavy' : 'light', speedMs: speed });
  }
}

/**
 * Bell strokes of a whole series of samples.
 * @param {ReadonlyArray<{ t: number; dy: number }>} samples
 * @param {import('./bell.d.mts').BellParams} p
 * @returns {import('./bell.d.mts').BellEvent[]}
 */
export function bellEvents(samples, p) {
  const state = createBellState();
  const out = [];
  for (const s of samples) bellStep(state, s.t, s.dy, p, out);
  return out;
}
