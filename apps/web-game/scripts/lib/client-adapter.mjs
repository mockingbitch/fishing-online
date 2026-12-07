// The one place where the browser scripts read Phase 4 client features whose test hooks
// did not exist yet when the scripts were written (2026-12-03). Everything else the scripts
// read is either the WebSocket wire (lib/wire-tap.mjs) or debug hooks that already existed.
//
// TODO(phase-4 client): when the client is finished, confirm each hook below and delete the
// fallbacks that turned out wrong. State seen in src/ on 2026-12-03 (client still being edited):
//   1. Other players as drawn: window.__ufjDebug.remotes() -> RemotePlayers.debug()
//      (src/main.tsx, src/game/remote/remotePlayers.ts). SEEN. Fallbacks: game().remote(s).
//   2. Lake-wide notices: <ul data-testid="lake-notices"><li>… (src/ui/LakeNotices.tsx). SEEN.
//      The list is not rendered at all while empty, so "absent while the game runs" = no notice.
//   3. Login screen [data-testid="login-screen"] (src/ui/LoginScreen.tsx) SEEN; account check
//      [data-testid="auth-checking"] and "cannot reach the server" [data-testid="auth-offline"]
//      (src/app/App.tsx) SEEN.
//   4. "Already playing elsewhere" prompt: [data-testid="already-playing"]. GUESS, not seen.

/**
 * What the client of `page` shows of the Phase 4 features, as plain data.
 * Fields are null when the client offers no way to read them (then the caller must report
 * the check as not verifiable, never as passed).
 *
 * @returns {Promise<{
 *   loginScreen: boolean,
 *   authGate: null | 'login-screen' | 'auth-checking' | 'auth-offline',
 *   alreadyPlayingPrompt: boolean,
 *   remotePlayers: null | Array<{ playerId: number, name: string, x: number, z: number, away: boolean | null,
 *     phase: number | null, fishing: string | null, lineVisible: boolean | null, floatVisible: boolean | null,
 *     fishHeld: boolean | null, landed: string | null }>,
 *   remoteSource: string | null,
 *   lakeNotices: null | string[],
 *   noticeSource: string | null,
 * }>}
 */
export async function readClientV2(page) {
  return page.evaluate(extractClientV2);
}

/** Runs in the page; self-contained (it is also serialized into the page by startClientRecorder). */
function extractClientV2() {
  {
    const debug = window.__ufjDebug;
    let game = null;
    try {
      game = debug?.game?.() ?? null;
    } catch {
      game = null;
    }
    const out = { loginScreen: false, authGate: null, alreadyPlayingPrompt: false, remotePlayers: null, remoteSource: null, lakeNotices: null, noticeSource: null };

    out.loginScreen = !!document.querySelector('[data-testid="login-screen"]') || (!document.querySelector('canvas') && !!document.querySelector('form input[type="password"]'));
    for (const id of ['login-screen', 'auth-checking', 'auth-offline']) if (!out.authGate && document.querySelector(`[data-testid="${id}"]`)) out.authGate = id;
    out.alreadyPlayingPrompt = !!document.querySelector('[data-testid="already-playing"]');

    // 1. Other players as drawn.
    const candidates = [
      ['__ufjDebug.remotes()', () => (typeof debug?.remotes === 'function' ? debug.remotes() : undefined)],
      ['game().remote', () => game?.remote],
      ['game().remotes', () => game?.remotes],
      ['game().remotePlayers', () => game?.remotePlayers],
      ['__ufjDebug.remotePlayers()', () => (typeof debug?.remotePlayers === 'function' ? debug.remotePlayers() : undefined)],
    ];
    for (const [name, get] of candidates) {
      let value;
      try {
        value = get();
      } catch {
        value = undefined;
      }
      if (Array.isArray(value)) {
        out.remoteSource = name;
        out.remotePlayers = value.map((entry) => ({
          playerId: Number(entry.playerId),
          name: String(entry.name ?? entry.displayName ?? ''),
          x: Number(entry.x),
          z: Number(entry.z),
          away: typeof entry.away === 'boolean' ? entry.away : null,
          phase: typeof entry.phase === 'number' ? entry.phase : null,
          fishing: typeof entry.fishing === 'string' ? entry.fishing : null,
          lineVisible: typeof entry.rig?.lineVisible === 'boolean' ? entry.rig.lineVisible : null,
          floatVisible: typeof entry.rig?.floatVisible === 'boolean' ? entry.rig.floatVisible : null,
          fishHeld: typeof entry.rig?.fishHeld === 'boolean' ? entry.rig.fishHeld : null,
          landed: typeof entry.landed === 'string' ? entry.landed : null,
        }));
        break;
      }
    }

    // 2. Lake-wide notices.
    const toTexts = (list) => list.map((item) => (typeof item === 'string' ? item : String(item?.text ?? ''))).filter((text) => text !== '');
    for (const [name, get] of [
      ['game().lakeNotices', () => game?.lakeNotices],
      ['game().notices', () => game?.notices],
    ]) {
      let value;
      try {
        value = get();
      } catch {
        value = undefined;
      }
      if (Array.isArray(value)) {
        out.noticeSource = name;
        out.lakeNotices = toTexts(value);
        break;
      }
    }
    if (out.lakeNotices === null) {
      const board = document.querySelector('[data-testid="lake-notices"]');
      if (board) {
        out.noticeSource = 'dom [data-testid="lake-notices"] li';
        out.lakeNotices = [...board.querySelectorAll('li')].map((el) => (el.textContent ?? '').trim()).filter((text) => text !== '');
      } else if (game) {
        // LakeNotices renders nothing while the board is empty.
        out.noticeSource = 'dom [data-testid="lake-notices"] (absent: empty)';
        out.lakeNotices = [];
      }
    }
    return out;
  }
}

/**
 * Starts recording, inside the page, what the client shows of other players' catches:
 * the lake notices and, for `playerId`, the fish in the hand and the line over the head.
 * One entry per change, stamped with performance.now() of that page (the clock the wire tap
 * uses too). Sampled every 50 ms on a timer; a timer cannot run faster than the page's main
 * thread, so at a low frame rate the resolution is one frame.
 */
export async function startClientRecorder(page, playerId) {
  await page.evaluate(`window.__ufjExtractV2 = ${extractClientV2.toString()};`);
  await page.evaluate((id) => {
    if (window.__ufjRecorder) clearInterval(window.__ufjRecorder.timer);
    // rAF times too: the client ages notices by frame time capped at 0.25 s per frame (maxFrameSeconds),
    // so at a few frames per second their life in wall time is longer than in game time.
    const rec = { playerId: id, entries: [], last: '', samples: 0, timer: 0, frames: [] };
    const onFrame = (now) => {
      rec.frames.push(now);
      if (rec.frames.length > 20000) rec.frames.splice(0, 10000);
      if (window.__ufjRecorder === rec) requestAnimationFrame(onFrame);
    };
    requestAnimationFrame(onFrame);
    rec.timer = setInterval(() => {
      let seen;
      try {
        seen = window.__ufjExtractV2();
      } catch (error) {
        seen = { lakeNotices: null, remotePlayers: null, error: String(error) };
      }
      rec.samples++;
      const entry = seen.remotePlayers?.find((e) => e.playerId === rec.playerId) ?? null;
      const value = { notices: seen.lakeNotices, fishHeld: entry ? entry.fishHeld : null, landed: entry ? entry.landed : null, present: !!entry };
      const key = JSON.stringify(value);
      if (key !== rec.last) {
        rec.last = key;
        rec.entries.push({ t: performance.now(), ...value });
      }
    }, 50);
    window.__ufjRecorder = rec;
  }, playerId);
}

/** The recorder's entries (see startClientRecorder), and how many samples it took. */
export async function readClientRecord(page) {
  return page.evaluate(() => ({ entries: window.__ufjRecorder?.entries ?? null, samples: window.__ufjRecorder?.samples ?? 0, frames: window.__ufjRecorder?.frames ?? [], now: performance.now() }));
}

/**
 * Game time between two page times: the sum over rendered frames of min(frame length, capS),
 * the way the client's loop advances its clocks (src/game/engine/config.ts maxFrameSeconds 0.25).
 */
export function gameSecondsBetween(record, from, to, capS = 0.25) {
  let total = 0;
  const frames = record.frames ?? [];
  for (let i = 1; i < frames.length; i++) {
    if (frames[i] <= from || frames[i - 1] >= to) continue;
    total += Math.min((Math.min(frames[i], to) - Math.max(frames[i - 1], from)) / 1000, capS);
  }
  return +total.toFixed(2);
}

/**
 * When a predicate over recorder entries held: [{ from, to }] intervals (to = null if still true at `now`).
 * Each entry holds until the next one.
 */
export function intervalsOf(record, predicate) {
  const out = [];
  let open = null;
  for (const entry of record.entries ?? []) {
    const on = predicate(entry);
    if (on && open === null) open = entry.t;
    if (!on && open !== null) {
      out.push({ from: open, to: entry.t });
      open = null;
    }
  }
  if (open !== null) out.push({ from: open, to: null });
  return out;
}

/** Whether the client is showing its login screen (see TODO 3). */
export async function loginScreenShown(page) {
  return (await readClientV2(page).catch(() => ({ loginScreen: false }))).loginScreen;
}
