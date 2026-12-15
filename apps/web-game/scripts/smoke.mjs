// Headless browser smoke check for the dev server. Usage:
//   npm run dev            (in another terminal)
//   npm run smoke -- [url] [screenshot.png]
// Exit code: 0 OK, 1 a check failed, 2 (--bottom, --zone) nothing failed but the fight it is
// there to check did not happen within its time limit.
// Checks: one canvas, one live engine and one live WebGL context under React
// StrictMode, the scene is actually drawn, FPS is written, no console errors.
// Phase 1: the character is drawn, the quality presets switch and persist, a
// remount leaks no engine, context or socket; with a game server reachable the
// player joins and walks by real key presses and the server-acknowledged position
// moves by the expected distance; without one the player cannot move and is told why.
// (Phase 1 also checked a blocked and a slow HDR lighting file; Phase 6 removed that file.)
// Phase 2: one full fishing cycle (cast, wait, bite, strike, fight, land) on a second page
// that uses the in-page FAKE server (`?fake`, development builds only). The Go server had
// no fishing when this was written; against the real server the check only makes sure a
// cast that gets no answer does not leave the player stuck.
// Phase 4: before the game loads, the browser logs in as the fixed account smoke01 with a
// cookie (scripts/lib/account.mjs). Without a server, or with one that has no account API,
// there is no login: if the client then shows the game anyway, the offline checks apply as
// before; if it holds the game behind its account screen (as the Phase 4 client does), only
// that screen is checked on the main page, and the fake-server fishing cycle and the world
// cases below run on `?fake` pages instead (they never needed the real server).
// Phase 6: the world draws with its ground photo blocked and says so (ground-texture-blocked);
// the sky probe becomes the environment within ~2 s with no problem and PBR drawing (sky-probe);
// a failed probe leaves the flat fallback environment, PBR still drawn, the problem reported,
// and a later probe brings the sky back and withdraws the problem (sky-probe-failure). --day-cycle (only that case, after logging in), against a server on the
// short-day fixture: all four periods drawn within ~130 s, night above a brightness floor, and
// the ground's diffuse colour at night not the day's.
// --first-person (only that case, on a `?fake` page): V switches to first person, the own body is
// left out while the rod is drawn, a click casts along the view, a fight turns the view to the fish
// and keeps first person with the rod tip in view and the line's entry into the water above the
// tension gauge, the wheel leaves and re-enters it, V returns to third person.
// --bottom (only that case, after logging in, against the real Phase 6 server): B selects bottom
// fishing (HUD button follows), the cast goes out as bottom, the rod rests with the rod tip inset
// and the "waiting on the bottom" framing, the tip moves and the bell rings on a bite, a strike on the
// pulled-down tip, then the fight is reeled in to a result. No console errors.
// --zone=<id> (only that case, after logging in; Phase 6 river step 0): opens ?zone=<id> against a server and a
// client on game data that has it (fixture: make server-fixture FIXTURE=flat-channel and vite-alt with
// UFJ_GAME_DATA_DIR); on a channel walks to the edge and both ends, casts onto the groyne (refused), fishes
// one float and one bottom cast, then, with more than one zone, switches zone through "Change spot" and
// checks that a second tab back in <id> closes the first with 4004. The main run checks that "Change spot"
// is absent with the shipped data (one zone).
// --expect-reject=<reason> (only that case, after logging in; Phase 7, docs/design/phase-7-game-data-version.md): the
// server must refuse the join with that reason (game-data-mismatch, protocol-version, ...): the session ends
// rejected with it, the banner says so and offers Reload and no Retry, and Reload loads the same page with
// v=<time> added and the other query parameters kept. Exit 0 when all of that holds, 1 otherwise.
// Phase 7: every case that waits for the real server stops at once with exit 1 and the reason when the join
// is refused (a refusal is not retried in a loop, so waiting out the timeout would tell nothing more).
// Needs Google Chrome; set CHROME_PATH if it is not in a usual macOS or Linux location (lib/chrome.mjs).
import zones from '@ufj/game-data/zones' with { type: 'json' };
import os from 'node:os';
import puppeteer from 'puppeteer-core';
import { findChrome } from './lib/chrome.mjs';
import { ensureLoggedIn } from './lib/account.mjs';
import { readClientV2 } from './lib/client-adapter.mjs';

const zone = zones.zones.find((candidate) => candidate.id === 'freshwater_lake_01');
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

const args = process.argv.slice(2);
// Production builds have no window.__ufjDebug. Pass this flag to say that is expected.
const allowNoDebugHook = args.includes('--no-debug-hook');
// --cpu-throttle=N slows the page's CPU N times (Chrome DevTools throttling), to see how the
// walk behaves at a very low frame rate without waiting for the machine to be busy.
const cpuThrottle = Number(args.find((arg) => arg.startsWith('--cpu-throttle='))?.split('=')[1] ?? 1);
const dayCycle = args.includes('--day-cycle');
const firstPerson = args.includes('--first-person');
const bottomOnly = args.includes('--bottom');
// --zone=<id>: only the zone case (zoneCase), after logging in.
const zoneOnly = args.find((arg) => arg.startsWith('--zone='))?.slice('--zone='.length) ?? null;
// Only the case where the game's chunk cannot be fetched (runs on the in-page fake server).
const gameChunkFailure = args.includes('--game-chunk-failure');
// --expect-reject=<reason>: only the refused-join case (expectRejectCase).
const expectReject = args.find((arg) => arg.startsWith('--expect-reject='))?.slice('--expect-reject='.length) ?? null;
const positional = args.filter((arg) => !arg.startsWith('--'));
const url = positional[0] ?? 'http://localhost:5173/';
const screenshotPath = positional[1];
const chromePath =
  findChrome();

/** Pixels of a rectangle of a PNG screenshot, decoded inside the page. */
const pixelsOf = (page, base64, rect) =>
  page.evaluate(
    async (data, r) => {
      const image = new Image();
      image.src = `data:image/png;base64,${data}`;
      await image.decode();
      const c = document.createElement('canvas');
      c.width = image.width;
      c.height = image.height;
      const ctx = c.getContext('2d');
      ctx.drawImage(image, 0, 0);
      const x = Math.max(0, Math.floor(r.left));
      const y = Math.max(0, Math.floor(r.top));
      const w = Math.max(1, Math.min(image.width, Math.ceil(r.right)) - x);
      const h = Math.max(1, Math.min(image.height, Math.ceil(r.bottom)) - y);
      return { w, h, data: Array.from(ctx.getImageData(x, y, w, h).data) };
    },
    base64,
    rect,
  );

/**
 * Is the character drawn? The pixels where it should be change when it is hidden, in renders of
 * one moment (characterCheckAtThisTime). The character is PBR like the terrain, water and trees,
 * so this also shows that PBR materials are being rendered at all.
 */
async function characterCheck(page, screenshotPath, { restoreDayFrac = null } = {}) {
  // Phase 6: the check is about PBR being drawn, not about seeing at night. The drawn time is pinned to a clear
  // midday (debug override; nothing is sent to the server) and given back afterwards.
  const pinned = await page.evaluate(() => {
    const sky = window.__ufjDebug.sky?.();
    if (!sky || !window.__ufjDebug.skyClock) return null;
    // Clocks paused too: falling rain left over from the server's weather would otherwise move between the renders.
    window.__ufjDebug.skyClock({ dayFrac: 0.3625, weather: 'clear', paused: true });
    return { probesMade: sky.probesMade, fallback: sky.fallback, period: sky.period, weather: sky.weather.clear };
  });
  if (pinned && !pinned.fallback && (pinned.period !== 'day' || pinned.weather < 0.99)) {
    await page.waitForFunction((n) => window.__ufjDebug.sky().probesMade > n || window.__ufjDebug.sky().fallback, { timeout: 20000, polling: 100 }, pinned.probesMade).catch(() => {});
  }
  if (pinned) await sleep(800);
  try {
    return await characterCheckAtThisTime(page, screenshotPath);
  } finally {
    if (pinned) await page.evaluate((dayFrac) => window.__ufjDebug.skyClock({ dayFrac, weather: null, paused: false }), restoreDayFrac);
  }
}

/**
 * Design phase-6-readability.md section 2.9: the render loop is stopped and the same moment is
 * rendered three times, read back from the canvas in the same task: with the character, without
 * it, and without it again. A pixel counts as changed when |delta L*| >= 2 (CIELAB, white Y = 1).
 * Drawn when at least CHARACTER_MIN_SHARE of its rectangle changes, while the two renders without
 * it differ in at most CHARACTER_NOISE_MAX of it (otherwise the comparison itself is not
 * trustworthy), and every character mesh is ready with its PBR material.
 */
const CHARACTER_MIN_SHARE = 0.3;
const CHARACTER_NOISE_MAX = 0.02;
const CHARACTER_DELTA_L = 2;

async function characterCheckAtThisTime(page, screenshotPath) {
  const rect = await page.evaluate(() => window.__ufjDebug.characterRect());
  const materialsReady = await page
    .waitForFunction(() => window.__ufjDebug.characterReady?.() === true, { timeout: 30000, polling: 100 })
    .then(() => true, () => false);
  if (screenshotPath) await page.screenshot({ type: 'png', path: screenshotPath });
  const measured = await page.evaluate(
    async (r, deltaL) => {
      const { liveEngineList } = await import('/src/game/engine/GameEngine.ts');
      const ge = liveEngineList()[0];
      const canvas = ge.engine.getRenderingCanvas();
      const ratio = canvas.width / canvas.clientWidth;
      const x = Math.max(0, Math.floor(r.left * ratio));
      const y = Math.max(0, Math.floor(r.top * ratio));
      const w = Math.max(1, Math.min(canvas.width, Math.ceil(r.right * ratio)) - x);
      const h = Math.max(1, Math.min(canvas.height, Math.ceil(r.bottom * ratio)) - y);
      const copy = document.createElement('canvas');
      copy.width = canvas.width;
      copy.height = canvas.height;
      const ctx = copy.getContext('2d', { willReadFrequently: true });
      const lin = (v) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
      const lstar = (yy) => (yy > 216 / 24389 ? 116 * Math.cbrt(yy) - 16 : (24389 / 27) * yy);
      const grab = () => {
        ge.scene.render(true, true);
        ctx.drawImage(canvas, 0, 0);
        const d = ctx.getImageData(x, y, w, h).data;
        const L = new Float32Array(w * h);
        for (let i = 0; i < L.length; i++) L[i] = lstar(0.2126 * lin(d[4 * i] / 255) + 0.7152 * lin(d[4 * i + 1] / 255) + 0.0722 * lin(d[4 * i + 2] / 255));
        return L;
      };
      const share = (a, b) => {
        let n = 0;
        for (let i = 0; i < a.length; i++) if (Math.abs(a[i] - b[i]) >= deltaL) n++;
        return n / a.length;
      };
      ge.engine.stopRenderLoop(ge.renderFrame);
      try {
        const shown = grab();
        window.__ufjDebug.setCharacterVisible(false);
        const hidden = grab();
        const hiddenAgain = grab();
        return { pixels: w * h, changedShare: share(shown, hidden), noiseShare: share(hidden, hiddenAgain) };
      } finally {
        window.__ufjDebug.setCharacterVisible(true);
        ge.lastFrameMs = -1;
        ge.engine.runRenderLoop(ge.renderFrame);
      }
    },
    rect,
    CHARACTER_DELTA_L,
  );
  return { rect, materialsReady, pixels: measured.pixels, changedShare: +measured.changedShare.toFixed(3), noiseShare: +measured.noiseShare.toFixed(4) };
}

/** Why the character check failed, or null when it passed. */
function characterProblem(check) {
  if (!check.materialsReady) return 'the character\'s PBR materials never became ready';
  if (check.noiseShare > CHARACTER_NOISE_MAX) return `two renders of the same moment without the character differ in ${check.noiseShare} of its area (limit ${CHARACTER_NOISE_MAX}): the comparison is not valid`;
  if (check.changedShare < CHARACTER_MIN_SHARE) return `only ${check.changedShare} of its area changes when it is hidden (|dL*| >= ${CHARACTER_DELTA_L}; at least ${CHARACTER_MIN_SHARE})`;
  return null;
}

/** Ground photo of the terrain (lakeScene.ts GROUND_DIFFUSE_URL). */
const GROUND_PHOTO_PATH = '/env/ground_diff.jpg';

/** Opens a game page, waits until the world is ready, returns the page and its console errors. */
async function openWorld(browser, url, { intercept } = {}) {
  const page = await browser.newPage();
  const errors = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (error) => errors.push(`pageerror: ${error.message}`));
  if (intercept) {
    await page.setRequestInterception(true);
    page.on('request', (request) => intercept(request));
  }
  // Timeline of the start, sampled in the page every animation frame: when the world first
  // drew, when it became ready, when the sky probe became the environment.
  await page.evaluateOnNewDocument(() => {
    const t = { firstFrame: null, ready: null, environment: null, readyBeforeEnvironment: null };
    const tick = (now) => {
      const debug = window.__ufjDebug;
      const game = debug?.game?.();
      if (game) {
        if (t.firstFrame === null && game.frames > 0) t.firstFrame = now;
        if (t.ready === null && game.world.ready) t.ready = now;
        const sky = debug.sky?.();
        if (t.environment === null && sky?.environmentReady) {
          t.environment = now;
          t.readyBeforeEnvironment = t.ready !== null;
          t.skyAtEnvironment = { fallback: sky.fallback, failed: sky.failed, probesMade: sky.probesMade, lastProbeMs: sky.lastProbeMs };
        }
      }
      if (t.environment === null || t.ready === null) requestAnimationFrame(tick);
    };
    requestAnimationFrame(tick);
    window.__startTimeline = t;
  });
  const startedAt = Date.now();
  await page.goto(url, { waitUntil: 'load' });
  await page.waitForSelector('[data-testid="world-loading"]', { timeout: 15000 }).catch(() => {});
  // 60 s: under heavy load (software WebGL at 1.6 FPS) the world was seen ready only after 30 s.
  const ready = await page
    .waitForFunction(() => window.__ufjDebug?.game()?.world.ready === true && !document.querySelector('[data-testid="world-loading"]'), { timeout: 60000 })
    .then(() => true, () => false);
  return { page, errors, ready, readyAfterMs: Date.now() - startedAt };
}

const unexpectedErrors = (errors) => errors.filter((text) => !/Failed to load resource/.test(text) && !/WebSocket connection to .*\/ws' failed/.test(text));

/**
 * The connection state once it is joined, or refused for a reason the client does not retry by itself
 * (already-playing is retried once, so it is waited through); null on timeout.
 */
const joinedOrRejected = (page, timeout) =>
  page
    .waitForFunction(
      () => {
        const state = window.__ufjDebug?.game?.()?.net.state;
        return state && (state.kind === 'joined' || (state.kind === 'rejected' && state.reason !== 'already-playing')) ? state : null;
      },
      { timeout, polling: 200 },
    )
    .then((handle) => handle.jsonValue(), () => null);

/**
 * Phase 7: a join the server refused is final for this build, so there is nothing to wait for. Prints the
 * reason and exits 1 at once. Left alone: anything but rejected, and already-playing (retried once).
 */
async function exitIfRejected(state, where) {
  if (state?.kind !== 'rejected' || state.reason === 'already-playing') return;
  const hint =
    state.reason === 'game-data-mismatch'
      ? ": the client embeds other game data than the server runs (a fixture server needs vite-alt with UFJ_GAME_DATA_DIR=<the server's data directory, absolute>)"
      : '';
  console.error(`SMOKE FAILED\n- ${where}: the server rejected the join, reason ${state.reason}${hint}`);
  await browser.close().catch(() => {});
  process.exit(1);
}

/**
 * Phase 6: the ground photo is blocked. The world still draws (loading cover gone, character
 * and terrain drawn, engine running) and the missing photo is reported to the player.
 */
async function groundTextureBlockedCase(browser, url, screenshotPath, failures) {
  const fail = (text) => failures.push(`ground-texture-blocked: ${text}`);
  const { page, errors, ready, readyAfterMs } = await openWorld(browser, url, {
    intercept: (request) => (new URL(request.url()).pathname === GROUND_PHOTO_PATH ? void request.abort('failed') : void request.continue()),
  });
  const result = { readyAfterMs };
  try {
    if (!ready) fail('the world never became ready; the loading cover is still up');
    await page.waitForFunction(() => window.__ufjDebug.game()?.assetsSettled === true, { timeout: 40000 }).catch(() => fail('assets never settled'));
    await sleep(1500);
    result.character = await characterCheck(page, screenshotPath);
    if (characterProblem(result.character)) fail(`PBR materials are not drawn: ${characterProblem(result.character)}`);
    // The ground in front of the character, away from every HUD element: drawn, not one flat colour or black.
    const png = await page.screenshot({ type: 'png' });
    const ground = await pixelsOf(page, Buffer.from(png).toString('base64'), { left: 60, top: 440, right: 560, bottom: 590 });
    const colours = new Set();
    let sum = 0;
    for (let i = 0; i < ground.data.length; i += 4) {
      colours.add(`${ground.data[i] >> 3},${ground.data[i + 1] >> 3},${ground.data[i + 2] >> 3}`);
      sum += ground.data[i] + ground.data[i + 1] + ground.data[i + 2];
    }
    result.ground = { distinctColours: colours.size, meanRgb: +(sum / (ground.data.length / 4) / 3).toFixed(1) };
    if (result.ground.meanRgb < 10) fail(`the ground is black where it should be drawn: ${JSON.stringify(result.ground)}`);
    const late = await page.evaluate(() => ({
      world: window.__ufjDebug.game().world,
      notice: document.querySelector('[data-testid="world-notice"]')?.textContent ?? null,
      engineStates: window.__ufjDebug.engineStates(),
    }));
    Object.assign(result, late);
    if (String(late.engineStates) !== 'running') fail(`engine is ${late.engineStates}`);
    if (!late.world.problems.includes('ground texture')) fail(`the blocked ground photo is not reported: ${JSON.stringify(late.world.problems)}`);
    if (!late.notice?.includes('ground texture')) fail(`no notice tells the player: ${late.notice}`);
    result.consoleErrors = unexpectedErrors(errors);
    if (result.consoleErrors.length > 0) fail(`console errors: ${result.consoleErrors.join(' | ')}`);
  } finally {
    await page.close();
  }
  return result;
}

/** Longest the sky probe may take to become the environment, from the first drawn frame (design phase-6 section 4, Smoke). */
const SKY_PROBE_MAX_MS = 2000;

/**
 * Phase 6: the sky probe becomes the scene's environment within about 2 s of the first frame,
 * no problem is reported, and PBR draws from the start (the world is ready without waiting for it).
 */
async function skyProbeCase(browser, url, failures) {
  const fail = (text) => failures.push(`sky-probe: ${text}`);
  const { page, errors, ready, readyAfterMs } = await openWorld(browser, url);
  const result = { readyAfterMs };
  try {
    if (!ready) fail('the world never became ready');
    await page.waitForFunction(() => window.__startTimeline.environment !== null, { timeout: 30000 }).catch(() => fail('no environment after 30 s'));
    const t = await page.evaluate(() => window.__startTimeline);
    result.timeline = t;
    result.environmentAfterFirstFrameMs = t.environment !== null && t.firstFrame !== null ? Math.round(t.environment - t.firstFrame) : null;
    result.readyAfterFirstFrameMs = t.ready !== null && t.firstFrame !== null ? Math.round(t.ready - t.firstFrame) : null;
    if (result.environmentAfterFirstFrameMs === null || result.environmentAfterFirstFrameMs > SKY_PROBE_MAX_MS) {
      fail(`the sky probe became the environment ${result.environmentAfterFirstFrameMs} ms after the first frame (limit ${SKY_PROBE_MAX_MS} ms; probe took ${t.skyAtEnvironment?.lastProbeMs} ms; load average ${os.loadavg().map((v) => v.toFixed(2)).join(' ')}; the final evidence is on a real GPU)`);
    }
    if (t.skyAtEnvironment?.fallback || t.skyAtEnvironment?.failed) fail(`the first environment is the fallback: ${JSON.stringify(t.skyAtEnvironment)}`);
    // PBR must not wait for the environment: the terrain (PBR) was ready no later than the probe arrived.
    if (t.ready === null || (t.environment !== null && t.ready > t.environment + 1)) {
      // The probe arriving first is not a failure in itself, but then this run did not show PBR drawing without it.
      result.note = 'the probe arrived before the world was ready; PBR-without-environment not shown by this run';
    }
    await sleep(1500);
    result.character = await characterCheck(page);
    if (characterProblem(result.character)) fail(`PBR materials are not drawn: ${characterProblem(result.character)}`);
    const late = await page.evaluate(() => ({ world: window.__ufjDebug.game().world, sky: window.__ufjDebug.sky() }));
    result.world = late.world;
    result.sky = { environmentReady: late.sky.environmentReady, fallback: late.sky.fallback, failed: late.sky.failed, probesMade: late.sky.probesMade, lastProbeMs: late.sky.lastProbeMs, probeSize: late.sky.probeSize, environmentType: late.sky.environmentType, sh: late.sky.sh };
    if (late.world.problems.length > 0) fail(`problems reported: ${JSON.stringify(late.world.problems)}`);
    if (!late.sky.environmentReady || late.sky.fallback || late.sky.failed) fail(`sky: ${JSON.stringify(result.sky)}`);
    result.consoleErrors = unexpectedErrors(errors);
    if (result.consoleErrors.length > 0) fail(`console errors: ${result.consoleErrors.join(' | ')}`);
  } finally {
    await page.close();
  }
  return result;
}

/**
 * Phase 6 (design section 9): a sky probe that fails leaves the lake lit by the flat fallback
 * environment, PBR still draws, and the problem is reported. The failure is requested through
 * the debug hook; a jump of the drawn time then makes the next probe at once.
 */
async function skyProbeFailureCase(browser, url, screenshotPath, failures) {
  const fail = (text) => failures.push(`sky-probe-failure: ${text}`);
  const { page, errors, ready } = await openWorld(browser, url);
  const result = {};
  try {
    if (!ready) fail('the world never became ready');
    await page.waitForFunction(() => window.__ufjDebug.sky()?.environmentReady === true, { timeout: 30000 }).catch(() => fail('no environment after 30 s'));
    const before = await page.evaluate(() => window.__ufjDebug.sky());
    await page.evaluate((dayFrac) => {
      window.__ufjDebug.failNextSkyProbe();
      // Half a day on: far more than the jump that refreshes the probe at once.
      window.__ufjDebug.skyClock({ dayFrac });
    }, (before.dayFrac + 0.5) % 1);
    const fellBack = await page.waitForFunction(() => window.__ufjDebug.sky().fallback === true, { timeout: 30000, polling: 50 }).then(() => true, () => false);
    if (!fellBack) fail(`the flat fallback did not replace the failed probe: ${JSON.stringify(await page.evaluate(() => window.__ufjDebug.sky()))}`);
    await sleep(1500);
    const late = await page.evaluate(() => ({
      world: window.__ufjDebug.game().world,
      notice: document.querySelector('[data-testid="world-notice"]')?.textContent ?? null,
      engineStates: window.__ufjDebug.engineStates(),
      sky: window.__ufjDebug.sky(),
    }));
    result.world = late.world;
    result.notice = late.notice;
    result.sky = { environmentReady: late.sky.environmentReady, fallback: late.sky.fallback, failed: late.sky.failed, probesMade: late.sky.probesMade, sh: late.sky.sh };
    if (!late.sky.environmentReady) fail('no environment at all after the failed probe');
    if (String(late.engineStates) !== 'running') fail(`engine is ${late.engineStates}`);
    if (late.world.problems.length === 0) fail('the failed probe is not reported');
    if (!late.notice) fail('no notice tells the player');
    result.character = await characterCheck(page, screenshotPath, { restoreDayFrac: (before.dayFrac + 0.5) % 1 });
    if (characterProblem(result.character)) fail(`PBR materials are not drawn after the probe failed: ${characterProblem(result.character)}`);
    // Recovery: after skyConfig.probe.retryAfterRefreshes refreshes (a jump of the drawn time counts
    // as one) a probe is tried again; once it works the problem is withdrawn.
    const problemsWhileFailed = late.world.problems;
    let recovered = false;
    for (let i = 1; i <= 8 && !recovered; i++) {
      await page.evaluate((dayFrac) => window.__ufjDebug.skyClock({ dayFrac }), (before.dayFrac + 0.5 + 0.05 * i) % 1);
      recovered = await page
        .waitForFunction((gone) => window.__ufjDebug.sky().fallback === false && window.__ufjDebug.sky().environmentReady && !gone.some((p) => window.__ufjDebug.game().world.problems.includes(p)), { timeout: 4000, polling: 100 }, problemsWhileFailed)
        .then(() => true, () => false);
      result.retryJumps = i;
    }
    const after = await page.evaluate(() => ({ world: window.__ufjDebug.game().world, notice: document.querySelector('[data-testid="world-notice"]')?.textContent ?? null, sky: window.__ufjDebug.sky() }));
    result.recovered = { ok: recovered, problems: after.world.problems, notice: after.notice, fallback: after.sky.fallback, probesMade: after.sky.probesMade };
    if (!recovered) fail(`no working probe again after ${result.retryJumps} refreshes: ${JSON.stringify(result.recovered)}`);
    await page.evaluate(() => window.__ufjDebug.skyClock({ dayFrac: null }));
    // The fallback's own log line is a warning, not an error.
    result.consoleErrors = unexpectedErrors(errors);
    if (result.consoleErrors.length > 0) fail(`console errors: ${result.consoleErrors.join(' | ')}`);
  } finally {
    await page.close();
  }
  return result;
}

/**
 * Night may not be black: the mean relative luminance (linear) of the lake-and-bank part of the
 * canvas must be at least this. Fixed before measuring, same reasoning as contrast-shots.mjs
 * BG_FLOOR: it is sRGB code 34/255, where one 8-bit step is 5 % of the value; darker than that
 * the picture is down in the quantisation steps and reads as black.
 */
const NIGHT_FLOOR_Y = 0.016;
/** Blue over green of the environment's diffuse light (SH constant term) must differ between day and night by at least this (noon 1.1, night 2.2 when measured on 2026-12-03). */
const SH_BLUE_GREEN_MIN_CHANGE = 0.2;

/**
 * Phase 6, --day-cycle: against a server on the short-day fixture (make server-short-day,
 * 120 s day), every period is drawn within about 130 s, the night is brighter than the floor,
 * and the diffuse colour of the ground at night differs from the day's (design section 9:
 * diffuse SH cached on the texture would keep noon colours at night).
 */
async function dayCycleCase(browser, url, screenshotPath, failures) {
  const fail = (text) => failures.push(`day-cycle: ${text}`);
  const { page, errors, ready } = await openWorld(browser, url);
  const result = {};
  try {
    if (!ready) fail('the world never became ready');
    const joinState = await joinedOrRejected(page, 30000);
    await exitIfRejected(joinState, 'day-cycle');
    if (joinState?.kind !== 'joined') fail('did not join the server');
    const first = await page.evaluate(() => window.__ufjDebug.sky());
    result.hasClock = first.hasClock;
    if (!first.hasClock) fail('the server sent no world clock (is it the Phase 6 server?)');
    // Samples in the page: the canvas read right after the frame is drawn, so the HUD is not in it.
    await page.evaluate(async () => {
      const engines = await import('/src/game/engine/GameEngine.ts');
      const engine = engines.liveEngineList()[0];
      const canvas = engine.scene.getEngine().getRenderingCanvas();
      const copy = document.createElement('canvas');
      const toLinear = (v) => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
      const stats = (ctx, x, y, w, h) => {
        const d = ctx.getImageData(x, y, w, h).data;
        let r = 0, g = 0, b = 0, n = 0;
        for (let i = 0; i < d.length; i += 16) {
          r += toLinear(d[i]);
          g += toLinear(d[i + 1]);
          b += toLinear(d[i + 2]);
          n++;
        }
        r /= n; g /= n; b /= n;
        return { r, g, b, y: 0.2126 * r + 0.7152 * g + 0.0722 * b };
      };
      const samples = (window.__dayCycle = []);
      let last = 0;
      engine.scene.onAfterRenderObservable.add(() => {
        const now = performance.now();
        if (now - last < 500) return;
        last = now;
        copy.width = canvas.width;
        copy.height = canvas.height;
        const ctx = copy.getContext('2d', { willReadFrequently: true });
        ctx.drawImage(canvas, 0, 0);
        const sky = window.__ufjDebug.sky();
        samples.push({
          t: now,
          dayFrac: sky.dayFrac,
          period: sky.period,
          night: sky.night,
          lightLevel: sky.lightLevel,
          weather: sky.serverWeather,
          sh: sky.sh,
          probesMade: sky.probesMade,
          fallback: sky.fallback,
          // Lake and bank (the middle of the view, character included); the ground in front, left of the character.
          view: stats(ctx, 160, 180, 960, 420),
          ground: stats(ctx, 60, 440, 500, 150),
        });
      });
    });
    const deadline = Date.now() + 150000;
    let seen = {};
    while (Date.now() < deadline) {
      await sleep(2000);
      seen = await page.evaluate(() => {
        const out = {};
        for (const s of window.__dayCycle) out[s.period] = (out[s.period] ?? 0) + 1;
        return out;
      });
      if (['dawn', 'day', 'dusk', 'night'].every((p) => seen[p] >= 3)) {
        await sleep(2000);
        break;
      }
    }
    const samples = await page.evaluate(() => window.__dayCycle);
    const wire = await page.evaluate(() => ({ clockFrames: window.__ufjDebug.sky().clockFrames, weatherFrames: window.__ufjDebug.sky().weatherFrames }));
    const spanS = samples.length > 1 ? (samples[samples.length - 1].t - samples[0].t) / 1000 : 0;
    const order = [];
    for (const s of samples) if (order[order.length - 1] !== s.period) order.push(s.period);
    result.samples = samples.length;
    result.spanS = +spanS.toFixed(1);
    result.periodsSeen = seen;
    result.periodOrder = order;
    result.wire = wire;
    for (const p of ['dawn', 'day', 'dusk', 'night']) if (!(seen[p] > 0)) fail(`period ${p} never drawn in ${result.spanS} s`);
    // Night: samples with the night look fully on. Day: the sun up and no night at all.
    const nights = samples.filter((s) => s.period === 'night' && s.night > 0.99);
    const days = samples.filter((s) => s.period === 'day' && s.night < 0.01);
    const mean = (list, f) => list.reduce((a, s) => a + f(s), 0) / Math.max(1, list.length);
    result.night = { samples: nights.length, viewY: mean(nights, (s) => s.view.y), minViewY: Math.min(...nights.map((s) => s.view.y)), lightLevel: mean(nights, (s) => s.lightLevel), floorY: NIGHT_FLOOR_Y };
    result.day = { samples: days.length, viewY: mean(days, (s) => s.view.y) };
    if (nights.length === 0) fail('no sample with the full night look');
    else if (!(result.night.minViewY > NIGHT_FLOOR_Y)) fail(`night is darker than the floor: view Y ${result.night.minViewY.toFixed(4)} <= ${NIGHT_FLOOR_Y}`);
    // Diffuse colour of the ground: the environment's SH, and the drawn ground's chromaticity.
    const shBG = (s) => (s.sh ? s.sh.yy[2] / s.sh.yy[1] : NaN);
    const chroma = (s) => s.ground.b / (s.ground.r + s.ground.g + s.ground.b);
    if (nights.length > 0 && days.length > 0) {
      result.groundColour = {
        // Samples taken while the environment had no SH yet (a probe being swapped) are left out.
        dayShBlueOverGreen: +mean(days.filter((x) => x.sh), shBG).toFixed(3),
        nightShBlueOverGreen: +mean(nights.filter((x) => x.sh), shBG).toFixed(3),
        samplesWithoutSh: samples.filter((x) => !x.sh).length,
      };
      const g = result.groundColour;
      if (!(Math.abs(g.nightShBlueOverGreen - g.dayShBlueOverGreen) >= SH_BLUE_GREEN_MIN_CHANGE)) fail(`the environment's diffuse colour at night is the day's: SH blue/green ${g.dayShBlueOverGreen} by day, ${g.nightShBlueOverGreen} at night`);
      // The drawn ground's colour depends on the weather as much as on the hour (an overcast day is
      // grey-blue), so only day and night samples under the same weather are compared, clear first.
      // A sample whose ground read pure black is a frame caught mid-stall, not a colour, and is left out.
      const drawn = (s) => s.ground.r + s.ground.g + s.ground.b > 0;
      const weatherOf = (s) => s.weather ?? 'unknown';
      const kinds = [...new Set(days.filter(drawn).map(weatherOf))].filter((k) => nights.some((s) => drawn(s) && weatherOf(s) === k));
      const kind = kinds.includes('clear') ? 'clear' : kinds[0];
      g.samplesBlack = samples.filter((s) => !drawn(s)).length;
      g.weatherByPeriod = { day: [...new Set(days.map(weatherOf))], night: [...new Set(nights.map(weatherOf))] };
      if (kind === undefined) {
        g.groundBlueShare = 'unverified: no day and night samples under the same weather';
        console.warn(`day-cycle: ground colour not compared (day weather ${g.weatherByPeriod.day.join(',')}, night weather ${g.weatherByPeriod.night.join(',')})`);
      } else {
        const d = days.filter((s) => drawn(s) && weatherOf(s) === kind);
        const n = nights.filter((s) => drawn(s) && weatherOf(s) === kind);
        g.comparedWeather = kind;
        g.dayGroundBlueShare = +mean(d, chroma).toFixed(4);
        g.nightGroundBlueShare = +mean(n, chroma).toFixed(4);
        g.dayGroundRgb = [mean(d, (s) => s.ground.r), mean(d, (s) => s.ground.g), mean(d, (s) => s.ground.b)].map((v) => +v.toFixed(4));
        g.nightGroundRgb = [mean(n, (s) => s.ground.r), mean(n, (s) => s.ground.g), mean(n, (s) => s.ground.b)].map((v) => +v.toFixed(4));
        if (!(g.nightGroundBlueShare > g.dayGroundBlueShare)) fail(`the ground is not bluer at night (${kind}): blue share ${g.dayGroundBlueShare} by day, ${g.nightGroundBlueShare} at night`);
      }
    } else fail(`not enough full-day (${days.length}) and full-night (${nights.length}) samples to compare the ground colour`);
    if (!(wire.clockFrames >= 0)) fail('no clock information in the debug hook');
    if (screenshotPath) await page.screenshot({ type: 'png', path: screenshotPath });
    result.consoleErrors = unexpectedErrors(errors);
    if (result.consoleErrors.length > 0) fail(`console errors: ${result.consoleErrors.join(' | ')}`);
  } finally {
    await page.close();
  }
  return result;
}

/**
 * One fishing cycle against the in-page fake server (dev only): real mouse and key
 * events in, and what the client sent, believed and drew out.
 */
async function fishingCase(browser, url, screenshotPath, failures) {
  const page = await browser.newPage();
  const errors = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (error) => errors.push(`pageerror: ${error.message}`));
  await page.evaluateOnNewDocument(() => {
    const sockets = { created: 0 };
    const NativeWebSocket = window.WebSocket;
    window.WebSocket = class extends NativeWebSocket {
      constructor(target, protocols) {
        super(target, protocols);
        if (new URL(String(target), location.href).pathname === '/ws') sockets.created++;
      }
    };
    window.__socketStats = sockets;
    // The AudioContext must not exist before a gesture.
    const audio = { created: 0 };
    const NativeAudioContext = window.AudioContext;
    window.AudioContext = class extends NativeAudioContext {
      constructor(...args) {
        super(...args);
        audio.created++;
      }
    };
    window.__audioStats = audio;
  });
  const result = {};
  const fail = (text) => failures.push(`fishing: ${text}`);
  const fishing = () => page.evaluate(() => window.__ufjDebug.game().fishing);
  const fake = (call, ...args) => page.evaluate((name, list) => window.__ufjDebug.fake[name](...list), call, args);
  const until = (what, predicate, timeout = 60000) =>
    page.waitForFunction(predicate, { timeout, polling: 100 }).then(
      () => true,
      async () => {
        fail(`timed out waiting for ${what}: ${JSON.stringify(await fishing().catch(() => null))}`);
        return false;
      },
    );
  const shot = async (name) => {
    if (screenshotPath) await page.screenshot({ type: 'png', path: screenshotPath.replace(/\.png$/, `-fishing-${name}.png`) });
  };
  // Reads the fishing HUD from the DOM. Installed in the page so a predicate can read it in the same evaluation.
  const installHudReader = () =>
    page.evaluate(() => {
      window.__smokeReadHud = () => {
        const text = (id) => document.querySelector(`[data-testid="${id}"]`)?.textContent ?? null;
        const el = (id) => document.querySelector(`[data-testid="${id}"]`);
        const gauge = el('tension-gauge');
        const fill = gauge?.querySelector('.tension-fill');
        const frame = el('zoom-frame');
        const rect = frame?.getBoundingClientRect();
        return {
          hudHidden: el('fishing-hud')?.hidden,
          prompt: text('fishing-prompt'),
          hint: text('fishing-hint'),
          notice: el('fishing-notice')?.hidden ? null : text('fishing-notice'),
          result: el('fishing-result')?.hidden ? null : text('fishing-result'),
          gaugeActive: gauge?.dataset.active,
          fillWidth: fill?.style.width,
          level: fill?.dataset.level,
          dragText: text('drag-text'),
          lineText: text('line-text'),
          powerHidden: el('cast-power')?.hidden,
          retrieveHidden: el('fishing-retrieve')?.hidden,
          zoomFrame: frame?.hidden ? null : [rect.left, rect.top, rect.width, rect.height].map(Math.round),
        };
      };
    });
  const hud = () => page.evaluate(() => window.__smokeReadHud());
  try {
    const fakeUrl = new URL(url);
    fakeUrl.searchParams.set('fake', '');
    await page.goto(fakeUrl.href, { waitUntil: 'load' });
    if (!(await until('the fake session and the world', () => window.__ufjDebug?.fake && window.__ufjDebug.game()?.net.state.kind === 'joined' && window.__ufjDebug.game().world.ready && window.__ufjDebug.game().assetsSettled))) return result;
    await installHudReader();
    await sleep(1000);
    result.gameSockets = await page.evaluate(() => window.__socketStats.created);
    if (result.gameSockets !== 0) fail(`the fake page opened ${result.gameSockets} real game sockets`);
    result.audioBeforeGesture = await page.evaluate(() => ({ contexts: window.__audioStats.created, ...window.__ufjDebug.game().fishing.audio }));
    if (result.audioBeforeGesture.contexts !== 0 || result.audioBeforeGesture.started) fail('an AudioContext exists before any user gesture');
    result.idle = await hud();
    if (result.idle.hudHidden || !/wind up/.test(result.idle.prompt ?? '')) fail(`idle prompt is wrong: ${JSON.stringify(result.idle)}`);

    // A press that turns into a drag orbits the camera and must not cast.
    await page.mouse.move(700, 250);
    await page.mouse.down();
    await sleep(400);
    await page.mouse.move(780, 262, { steps: 8 });
    await sleep(300);
    await page.mouse.up();
    await sleep(600);
    result.afterDrag = (await fishing()).sent;
    if (result.afterDrag.cast !== 0) fail('a press that became a drag sent a CastRequest');
    await page.mouse.down();
    await page.mouse.move(700, 250, { steps: 8 });
    await page.mouse.up();
    await sleep(600);

    // Cast: hold the button in place, release.
    await fake('holdAt', 'waiting');
    await page.mouse.move(640, 260);
    await page.mouse.down();
    // A short cast: the float must stay within sight of surface signs (viewM, 20 m), or the sign
    // sent next to it below would not be delivered to this player at all.
    await until('the cast to wind up', () => window.__ufjDebug.game().fishing.castPower > 0.15);
    result.charging = await hud();
    if (result.charging.powerHidden) fail('the cast power bar is not shown while winding up');
    result.audioAfterGesture = await page.evaluate(() => ({ contexts: window.__audioStats.created, ...window.__ufjDebug.game().fishing.audio }));
    if (result.audioAfterGesture.contexts !== 1 || !result.audioAfterGesture.started) fail(`audio did not start on the first gesture: ${JSON.stringify(result.audioAfterGesture)}`);
    await page.mouse.up();
    await until('the float on the water', () => window.__ufjDebug.game().fishing.phase === 2);
    await sleep(1500);
    const waiting = await fishing();
    result.waiting = { hud: await hud(), sent: waiting.sent, float: waiting.float, drawn: waiting.drawn, movementLocked: waiting.movementLocked };
    if (waiting.sent.cast !== 1) fail(`expected exactly 1 CastRequest, sent ${waiting.sent.cast}`);
    if (!waiting.drawn.zoomActive || !result.waiting.hud.zoomFrame) fail('the float inset is not shown while waiting');
    else {
      const [left, top, width, height] = result.waiting.hud.zoomFrame;
      if (left < 640 || top > 120 || width < 250 || height < 150) fail(`the float inset frame is not top-right: ${result.waiting.hud.zoomFrame}`);
    }
    if (!waiting.drawn.floatVisible || Math.hypot(waiting.drawn.float.x - waiting.float.x, waiting.drawn.float.z - waiting.float.z) > 0.01) fail('the float is not drawn where the server put it');
    if (!waiting.drawn.lineFinite || waiting.drawn.lineMinClearanceM < -0.001) fail(`the line is under the ground or water: ${waiting.drawn.lineMinClearanceM}`);
    if (!waiting.movementLocked) fail('movement is not locked while fishing');
    if (result.waiting.hud.retrieveHidden) fail('the reel-in button is not offered while waiting');
    await shot('waiting');

    // Surface signs: one from the fake next to the float is drawn (also in the inset's view), and
    // signs the client cannot draw are counted and ignored without ending the session.
    const signsBefore = (await page.evaluate(() => window.__ufjDebug.game().signs)).counts;
    await fake('emitSign', 'bubbles', waiting.float.x + 0.7, waiting.float.z, 0.6);
    await until('the sign to be drawn', () => window.__ufjDebug.game().signs.active > 0 && window.__ufjDebug.game().signs.activeByShape[2] > 0);
    await sleep(700);
    await shot('sign');
    // The position is good, so the fake's distance filter lets it through; the intensity is not a number.
    // (Written inside the page: NaN does not survive being passed as an argument.)
    await page.evaluate((x, z) => window.__ufjDebug.fake.emitRawSign(2, x, z, Number.NaN), waiting.float.x, waiting.float.z);
    await fake('emitRawSign', 9, waiting.float.x, waiting.float.z, 0.6);
    // On the bank, two metres behind the player: in view of the fake, not on the water.
    const self = (await fishing()).player;
    await fake('emitRawSign', 1, self.x, self.z - 2, 0.6);
    await sleep(1200);
    const signsAfter = await page.evaluate(() => ({ signs: window.__ufjDebug.game().signs, net: window.__ufjDebug.game().net.state.kind }));
    result.signs = {
      shown: signsAfter.signs.counts.shown - signsBefore.shown,
      notANumber: signsAfter.signs.counts.notANumber - signsBefore.notANumber,
      unknownKind: signsAfter.signs.counts.unknownKind - signsBefore.unknownKind,
      notOnWater: signsAfter.signs.counts.notOnWater - signsBefore.notOnWater,
      net: signsAfter.net,
    };
    if (result.signs.shown < 1) fail('the sign from the fake was not shown');
    if (result.signs.notANumber !== 1 || result.signs.unknownKind !== 1 || result.signs.notOnWater !== 1) fail(`bad signs were not counted and ignored one by one: ${JSON.stringify(result.signs)}`);
    if (result.signs.net !== 'joined') fail('a sign the client could not draw ended the session');

    // Holding a movement key while fishing must not move the player.
    const before = await page.evaluate(() => window.__ufjDebug.game().rendered);
    await page.keyboard.down('KeyS');
    await sleep(1200);
    await page.keyboard.up('KeyS');
    const after = await page.evaluate(() => window.__ufjDebug.game().rendered);
    result.walkedWhileFishingM = Math.hypot(after.x - before.x, after.z - before.z);
    if (result.walkedWhileFishingM > 1e-6) fail(`the player moved ${result.walkedWhileFishingM} m while fishing`);

    // Bite: the float is drawn from the pose in each state.
    await fake('holdAt', 'biting');
    await until('the bite', () => window.__ufjDebug.game().fishing.phase === 3 && window.__ufjDebug.game().fishing.float.dy < -0.1, 90000);
    await sleep(800);
    const biting = await fishing();
    result.biting = { float: biting.float, drawnFloat: biting.drawn.float, prompt: (await hud()).prompt };
    if (!(biting.drawn.float.y < -0.1)) fail(`the float is not drawn dipped: y ${biting.drawn.float.y}`);
    if (!(biting.drawn.float.tilt > 0.1)) fail('the float is not drawn tilted');
    if (result.biting.prompt !== result.waiting.hud.prompt) fail('the prompt changes when a fish bites; it must not give the bite away');
    await shot('bite');

    // Strike with Space and keep it held: hooked, then reeling.
    await fake('holdAt', 'near-break');
    await page.keyboard.down('Space');
    await until('the fight', () => window.__ufjDebug.game().fishing.phase === 4);
    await until('high tension', () => window.__ufjDebug.game().fishing.fight.strain > 0.95, 90000);
    await sleep(1500);
    const fight = await fishing();
    result.fight = { hud: await hud(), sent: fight.sent, fight: fight.fight, bend: fight.drawn.bend, lineSagM: fight.drawn.lineSagM, zoomActive: fight.drawn.zoomActive };
    if (fight.sent.strike !== 1) fail(`expected exactly 1 StrikeRequest, sent ${fight.sent.strike}`);
    if (!fight.fight.reeling) fail('holding Space in the fight did not make the server reel');
    if (fight.sent.reel < 1 || fight.sent.reel > 3) fail(`expected ReelInput only on change, sent ${fight.sent.reel}`);
    if (!(fight.drawn.bend > 0.7)) fail(`the rod is hardly bent at ${fight.fight.tensionN} N: ${fight.drawn.bend}`);
    if (!(fight.drawn.lineSagM < 0.8)) fail(`the line sags ${fight.drawn.lineSagM} m under ${fight.fight.tensionN} N`);
    if (fight.drawn.zoomActive || result.fight.hud.zoomFrame) fail('the float inset is still on during the fight');
    if (result.fight.hud.gaugeActive !== 'true' || result.fight.hud.level !== 'danger') fail(`gauge near the breaking point: ${JSON.stringify(result.fight.hud)}`);
    if (!/snap/.test(result.fight.hud.hint ?? '')) fail(`no near-break hint: ${result.fight.hud.hint}`);
    if (!/Line out/.test(result.fight.hud.lineText ?? '')) fail('line out is not shown');
    await shot('near-break');

    // Drag knob: Q loosens. A burst of key presses becomes few messages.
    const reelBefore = fight.sent.reel;
    for (let i = 0; i < 6; i++) await page.keyboard.press('KeyQ');
    await until('the drag to loosen', () => window.__ufjDebug.game().fishing.fight.dragN <= 4.5);
    const loosened = await fishing();
    result.drag = { dragN: loosened.fight.dragN, messages: loosened.sent.reel - reelBefore, text: (await hud()).dragText };
    if (result.drag.messages > 3) fail(`6 drag clicks took ${result.drag.messages} messages`);
    await page.keyboard.up('Space');

    // Let the script run to the end: landed.
    await fake('holdAt', null);
    await until('the result', () => window.__ufjDebug.game().fishing.result !== null && window.__ufjDebug.game().fishing.status === 'idle', 120000);
    await sleep(800);
    const landed = await fishing();
    result.landed = { hud: await hud(), result: landed.result, movementLocked: landed.movementLocked, sent: landed.sent, received: (await fake('received')).length };
    if (landed.result.outcome !== 1 || !/Landed: Common Carp, 2\.35 kg/.test(result.landed.hud.result ?? '')) fail(`result card: ${result.landed.hud.result}`);
    if (landed.movementLocked) fail('movement is still locked after the result');
    await shot('landed');

    // Free to walk again.
    const stand = await page.evaluate(() => window.__ufjDebug.game().rendered);
    await page.keyboard.down('KeyS');
    await sleep(1500);
    await page.keyboard.up('KeyS');
    await sleep(800);
    const walked = await page.evaluate(() => window.__ufjDebug.game().rendered);
    result.walkedAfterM = Math.hypot(walked.x - stand.x, walked.z - stand.z);
    if (!(result.walkedAfterM > 0.2)) fail(`the player cannot walk after fishing (${result.walkedAfterM} m)`);

    // A rejected cast is explained and does not lock the player.
    await fake('rejectNextCast', 3);
    await page.keyboard.down('Space');
    await sleep(700);
    await page.keyboard.up('Space');
    await until('the rejection', () => window.__ufjDebug.game().fishing.noticeKind === 'rejected');
    await sleep(400);
    result.rejected = { notice: (await hud()).notice, movementLocked: (await fishing()).movementLocked };
    if (!/water/.test(result.rejected.notice ?? '') || result.rejected.movementLocked) fail(`rejected cast: ${JSON.stringify(result.rejected)}`);

    // Mute is remembered.
    await page.click('[data-testid="sound-toggle"]');
    await sleep(300);
    result.mute = await page.evaluate(() => ({ saved: localStorage.getItem('ufj.muted'), ...window.__ufjDebug.game().fishing.audio }));
    if (result.mute.saved !== '1' || !result.mute.muted) fail(`mute was not applied and saved: ${JSON.stringify(result.mute)}`);
    await page.click('[data-testid="sound-toggle"]');
    await sleep(200);

    // Losing the connection in the middle of fishing takes everything fishing off the screen.
    await fake('holdAt', 'waiting');
    await sleep(1000);
    await page.keyboard.down('Space');
    await sleep(500);
    await page.keyboard.up('Space');
    await until('the second cast on the water', () => window.__ufjDebug.game().fishing.phase === 2);
    await fake('muteSnapshots', true);
    // Phase 4: the client reconnects by itself 0.5 s after the loss (design section 7), so the
    // screen is read while it is still disconnected, 200 ms into it, not after a fixed wait.
    // The client takes fishing off the screen in its next frame. On a loaded machine (software
    // WebGL at 2 FPS, one frame every 400+ ms) 200 ms can pass without any frame, so the read
    // also waits for a game frame that began after the disconnect was seen. If the client
    // reconnects first, snapshots are still muted: the next loss comes, with a longer retry delay.
    await until('the disconnect and a frame after it', () => {
      const game = window.__ufjDebug.game();
      if (game.net.state.kind !== 'disconnected') {
        window.__smokeDisconnectedAt = null;
        return false;
      }
      if (window.__smokeDisconnectedAt == null) {
        window.__smokeDisconnectedAt = performance.now();
        window.__smokeFramesAtLoss = game.frames;
      }
      if (!(performance.now() - window.__smokeDisconnectedAt >= 200 && game.frames > window.__smokeFramesAtLoss)) return false;
      // Read the screen here, in the same evaluation: at 2 FPS the client may reconnect between two evaluations.
      window.__smokeLostRead = { hud: window.__smokeReadHud(), fishing: game.fishing, net: game.net.state.kind };
      return true;
    }, 30000);
    const lostRead = await page.evaluate(() => window.__smokeLostRead ?? null);
    const lost = lostRead?.fishing ?? (await fishing());
    result.disconnected = { hud: lostRead?.hud ?? (await hud()), status: lost.status, zoomActive: lost.drawn.zoomActive, movementLocked: lost.movementLocked };
    result.disconnected.netWhenRead = lostRead?.net ?? (await page.evaluate(() => window.__ufjDebug.game().net.state.kind));
    if (result.disconnected.netWhenRead !== 'disconnected') fail(`the client had already reconnected (${result.disconnected.netWhenRead}) when the screen was read; the disconnect check proves nothing`);
    if (!result.disconnected.hud.hudHidden || result.disconnected.hud.zoomFrame || lost.drawn.zoomActive || lost.status !== 'idle') fail(`fishing is still shown after a disconnect: ${JSON.stringify(result.disconnected)}`);

    const unexpected = errors.filter((text) => !/Failed to load resource/.test(text));
    result.consoleErrors = unexpected;
    if (unexpected.length > 0) fail(`console errors: ${unexpected.join(' | ')}`);
  } finally {
    await page.close();
  }
  return result;
}

/**
 * First person (--first-person, only this case), on a `?fake` page: V switches the view, the own
 * body and head are left out by the main camera while the rod is drawn, a click still casts and
 * the cast follows the view's yaw after a drag-to-look, a fight turns the view towards the fish
 * and keeps first person, the wheel leaves and re-enters first person, and V returns.
 */
async function firstPersonCase(browser, url, screenshotPath, failures) {
  const page = await browser.newPage();
  const errors = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (error) => errors.push(`pageerror: ${error.message}`));
  const result = {};
  const fail = (text) => failures.push(`first-person: ${text}`);
  const game = () => page.evaluate(() => window.__ufjDebug.game());
  const fake = (call, ...list) => page.evaluate((name, values) => window.__ufjDebug.fake[name](...values), call, list);
  const until = (what, predicate, timeout = 60000, arg = null) =>
    page.waitForFunction(predicate, { timeout, polling: 100 }, arg).then(
      () => true,
      async () => {
        fail(`timed out waiting for ${what}: ${JSON.stringify(await page.evaluate(() => ({ camera: window.__ufjDebug.game()?.camera, phase: window.__ufjDebug.game()?.fishing.phase })).catch(() => null))}`);
        return false;
      },
    );
  // Frames, not milliseconds: headless Chrome draws 2-12 frames a second.
  const frames = async (n) => {
    const start = (await game()).frames;
    await page.waitForFunction((from, count) => window.__ufjDebug.game().frames >= from + count, { timeout: 60000, polling: 50 }, start, n);
  };
  const shot = async (name) => {
    if (!screenshotPath) return;
    const path = screenshotPath.replace(/\.png$/, `-first-person-${name}.png`);
    await page.screenshot({ type: 'png', path });
    (result.screenshots ??= []).push(path);
  };
  const angle = (a, b) => {
    let d = (b - a + Math.PI) % (Math.PI * 2);
    if (d < 0) d += Math.PI * 2;
    return Math.abs(d - Math.PI);
  };
  try {
    const fakeUrl = new URL(url);
    fakeUrl.searchParams.set('fake', '');
    await page.goto(fakeUrl.href, { waitUntil: 'load' });
    await page.evaluate(() => localStorage.setItem('ufj.controlsHintDone.2', '1'));
    await page.reload({ waitUntil: 'load' });
    if (!(await until('the fake session and the world', () => window.__ufjDebug?.fake && window.__ufjDebug.game()?.net.state.kind === 'joined' && window.__ufjDebug.game().world.ready && window.__ufjDebug.game().assetsSettled))) return result;
    await frames(3);
    result.third = (await game()).camera;
    if (result.third.mode !== 'third') fail(`the game does not start in third person: ${result.third.mode}`);
    if (result.third.bodyDrawn === 0) fail('in third person the own body is not drawn');

    // V: first person.
    await page.mouse.move(640, 400);
    await page.keyboard.press('KeyV');
    if (!(await until('first person after V', () => window.__ufjDebug.game().camera.mode === 'first'))) return result;
    await frames(3);
    const first = await game();
    result.first = first.camera;
    result.readout = await page.evaluate(() => document.querySelector('[data-testid="debug-camera"]')?.textContent ?? null);
    if (first.camera.bodyDrawn !== 0) fail(`${first.camera.bodyDrawn} of ${first.camera.bodyMeshes} own body meshes are still drawn in first person`);
    if (!first.camera.rodDrawn) fail('the rod is not drawn in first person');
    if (!(first.camera.nearM <= 0.1)) fail(`near plane ${first.camera.nearM} m would clip the rod`);
    if (result.readout !== 'first person') fail(`the debug readout says "${result.readout}"`);
    await shot('idle');

    // Drag to look: turns the view, sends no cast.
    const yawBefore = first.cameraYaw;
    const pitchBefore = first.camera.pitch;
    await page.mouse.move(640, 400);
    await page.mouse.down();
    await page.mouse.move(730, 430, { steps: 10 });
    await frames(2);
    await page.mouse.up();
    await frames(2);
    const looked = await game();
    result.look = { yawTurned: angle(yawBefore, looked.cameraYaw), pitchFrom: pitchBefore, pitchTo: looked.camera.pitch, casts: looked.fishing.sent.cast };
    if (!(result.look.yawTurned > 0.2)) fail(`a drag turned the first-person view only ${result.look.yawTurned} rad`);
    if (!(looked.camera.pitch > pitchBefore)) fail('a downward drag did not tilt the first-person view down');
    if (looked.fishing.sent.cast !== 0) fail('a drag to look sent a CastRequest');

    // Click to cast: along the view's yaw.
    await fake('holdAt', 'waiting');
    const castYaw = (await game()).cameraYaw;
    await page.mouse.move(640, 400);
    await page.mouse.down();
    await until('the cast to wind up', () => window.__ufjDebug.game().fishing.castPower > 0.15);
    await page.mouse.up();
    if (!(await until('the float on the water', () => window.__ufjDebug.game().fishing.phase === 2))) return result;
    await frames(4);
    const waiting = await game();
    const floatBearing = Math.atan2(waiting.fishing.float.x - waiting.fishing.player.x, waiting.fishing.float.z - waiting.fishing.player.z);
    result.cast = { castYaw, floatBearing, offRad: angle(castYaw, floatBearing), mode: waiting.camera.mode, zoomActive: waiting.fishing.drawn.zoomActive, rodDrawn: waiting.camera.rodDrawn, bodyDrawn: waiting.camera.bodyDrawn };
    if (waiting.fishing.sent.cast !== 1) fail(`expected 1 CastRequest, sent ${waiting.fishing.sent.cast}`);
    if (!(result.cast.offRad < 0.05)) fail(`the float landed ${result.cast.offRad} rad off the view's yaw`);
    if (waiting.camera.mode !== 'first') fail('casting left first person');
    if (!waiting.fishing.drawn.zoomActive) fail('the float inset is not shown while waiting in first person');
    await shot('waiting');

    // Look away from the float (a drag while waiting is not a strike), so the fight has to turn the view.
    await page.mouse.move(640, 400);
    await page.mouse.down();
    await page.mouse.move(790, 400, { steps: 12 });
    await frames(2);
    await page.mouse.up();
    await frames(2);
    const away = await game();
    result.lookedAway = { cameraYaw: away.cameraYaw, offFloatRad: angle(away.cameraYaw, floatBearing), strikes: away.fishing.sent.strike };
    if (!(result.lookedAway.offFloatRad > 0.5)) fail(`could not look away from the float: ${JSON.stringify(result.lookedAway)}`);
    if (away.fishing.sent.strike !== 0) fail('a drag to look while waiting sent a StrikeRequest');

    // Bite, strike, fight: the view turns towards the fish and stays first person.
    await fake('holdAt', 'biting');
    // Strike on the dip, as a player would (an early strike misses).
    if (!(await until('the bite', () => window.__ufjDebug.game().fishing.phase === 3 && window.__ufjDebug.game().fishing.float.dy < -0.1, 90000))) return result;
    await fake('holdAt', 'near-break');
    await page.keyboard.down('Space');
    if (!(await until('the fight', () => window.__ufjDebug.game().fishing.phase === 4))) return result;
    // About three seconds of game time at the fight camera's turn rate.
    await page.waitForFunction(
      () => {
        const g = window.__ufjDebug.game();
        const bearing = Math.atan2(g.fishing.fight.fishX - g.fishing.player.x, g.fishing.fight.fishZ - g.fishing.player.z);
        let d = (bearing - g.cameraYaw + Math.PI) % (Math.PI * 2);
        if (d < 0) d += Math.PI * 2;
        return Math.abs(d - Math.PI) < 0.15;
      },
      { timeout: 60000, polling: 100 },
    ).catch(() => {});
    await until('high tension', () => window.__ufjDebug.game().fishing.fight.strain > 0.95, 90000);
    await frames(3);
    const fight = await game();
    const fishBearing = Math.atan2(fight.fishing.fight.fishX - fight.fishing.player.x, fight.fishing.fight.fishZ - fight.fishing.player.z);
    // Where the line enters the water, on the canvas, against the top of the tension gauge.
    const entry = fight.fishing.drawn.lineEnd;
    const onCanvas = await page.evaluate(
      (p) => {
        const at = window.__ufjDebug.project(p.x, p.y, p.z);
        const canvas = document.querySelector('canvas')?.getBoundingClientRect();
        const gauge = document.querySelector('[data-testid="tension-gauge"]')?.getBoundingClientRect();
        return { x: at.x, y: at.y, width: canvas?.width ?? 0, height: canvas?.height ?? 0, gaugeTop: gauge ? gauge.top - (canvas?.top ?? 0) : null };
      },
      entry,
    );
    result.fight = {
      mode: fight.camera.mode,
      cameraYaw: fight.cameraYaw,
      fishBearing,
      offRad: angle(fight.cameraYaw, fishBearing),
      strain: fight.fishing.fight.strain,
      rodDrawn: fight.camera.rodDrawn,
      bodyDrawn: fight.camera.bodyDrawn,
      rodTipInView: fight.camera.rodTipInView,
      rodGripInView: fight.camera.rodGripInView,
      shownPitch: fight.camera.shownPitch,
      fov: fight.camera.fov,
      bend: fight.fishing.drawn.bend,
      lineEntryOnCanvas: onCanvas,
    };
    if (fight.camera.mode !== 'first') fail('the fight left first person');
    if (!(result.fight.offRad < 0.15)) fail(`the first-person fight view is ${result.fight.offRad} rad off the fish`);
    if (fight.camera.bodyDrawn !== 0) fail('the own body is drawn in the first-person fight');
    // PLAN.md 2.3: the rod bend must be readable in the fight, first person included.
    if (!fight.camera.rodTipInView) fail('the rod tip is out of view in the first-person fight (the bend cannot be read)');
    // The direction of the fish: the water where the line goes in stays on the canvas, above the tension gauge.
    const entryShown = onCanvas.x >= 0 && onCanvas.x <= onCanvas.width && onCanvas.y >= 0 && onCanvas.y <= (onCanvas.gaugeTop ?? onCanvas.height);
    if (!entryShown) fail(`the line's entry into the water is off the canvas or under the tension gauge in the first-person fight: ${JSON.stringify(onCanvas)}`);
    await shot('fight');
    await page.keyboard.up('Space');
    await fake('holdAt', null);
    await until('the result', () => window.__ufjDebug.game().fishing.result !== null && window.__ufjDebug.game().fishing.status === 'idle', 120000);
    await frames(3);
    result.afterFight = (await game()).camera.mode;
    if (result.afterFight !== 'first') fail('first person was not kept after the fight');
    await shot('landed');

    // Wheel out: third person at the closest zoom; wheel in from there: first person again.
    await page.mouse.move(640, 400);
    await page.mouse.wheel({ deltaY: 100 });
    await until('third person after the wheel out', () => window.__ufjDebug.game().camera.mode === 'third');
    await frames(3);
    result.wheelOut = await game().then((g) => g.camera);
    if (result.wheelOut.bodyDrawn === 0) fail('back in third person the own body is not drawn');
    await page.mouse.wheel({ deltaY: -100 });
    await until('first person after the wheel in at the closest zoom', () => window.__ufjDebug.game().camera.mode === 'first');
    // V: back to third person, as everything else expects.
    await page.keyboard.press('KeyV');
    await until('third person after V', () => window.__ufjDebug.game().camera.mode === 'third');
    await frames(2);
    result.back = (await game()).camera;
    if (Math.abs(result.back.nearM - result.third.nearM) > 1e-9 || result.back.layerMask !== result.third.layerMask) fail(`third person is not as before: ${JSON.stringify(result.back)}`);
    await shot('back-third');

    result.consoleErrors = errors.filter((text) => !/Failed to load resource/.test(text));
    if (result.consoleErrors.length > 0) fail(`console errors: ${result.consoleErrors.join(' | ')}`);
  } finally {
    await page.close();
  }
  return result;
}


/**
 * Presses to cast again after a cast has ended. A press inside the client's cast cooldown does
 * nothing on purpose (fishingConfig.input.castCooldownMarginSeconds: the last press of a strike or
 * of reeling must not throw the next cast); at a very low frame rate the client starts that
 * cooldown a frame late, so a press the script times after the result can still fall inside it.
 * Like a player, it presses again (up to three times) when no CastRequest left.
 */
async function pressToCastAgain(page, game, holdMs) {
  for (let attempt = 0; attempt < 3; attempt++) {
    const before = (await game()).fishing.sent.cast;
    await page.mouse.down();
    await sleep(holdMs);
    await page.mouse.up();
    const deadline = Date.now() + 4000;
    while (Date.now() < deadline) {
      const g = await game();
      if (g.fishing.sent.cast > before || g.fishing.status !== 'idle') return;
      await sleep(200);
    }
  }
}

/**
 * Phase 6, --bottom: bottom fishing against the real server (docs/design/phase-6-bottom-fishing.md).
 * The player reacts only to what is drawn: the rod tip. Casts again after a cast that ends without a
 * strike or after a missed strike, until a fight or 300 s; without a fight it says what was not
 * checked and exits with 2.
 */
async function bottomCase(browser, url, screenshotPath, failures) {
  const fail = (text) => failures.push(`bottom: ${text}`);
  const { page, errors, ready } = await openWorld(browser, url);
  const result = {};
  const game = () => page.evaluate(() => window.__ufjDebug.game());
  const shot = async (name) => {
    if (!screenshotPath) return;
    const path = screenshotPath.replace(/\.png$/, `-bottom-${name}.png`);
    await page.screenshot({ type: 'png', path });
    (result.screenshots ??= []).push(path);
  };
  const until = async (what, test, timeoutMs) => {
    const deadline = Date.now() + timeoutMs;
    for (;;) {
      const g = await game();
      await exitIfRejected(g?.net?.state, `bottom (waiting for ${what})`);
      if (test(g)) return g;
      if (Date.now() > deadline) {
        fail(`timed out waiting for ${what} (status ${g?.fishing.status}, phase ${g?.fishing.phase})`);
        return null;
      }
      await sleep(60);
    }
  };
  const button = () => page.evaluate(() => {
    const el = document.querySelector('[data-testid="fishing-method"]');
    return el ? { hidden: el.hidden, text: el.textContent, enabled: el.dataset.enabled, method: el.dataset.method } : null;
  });
  try {
    if (!ready) fail('the world never became ready');
    if (!(await until('the session', (g) => g?.net.state.kind === 'joined', 30000))) return result;
    await sleep(1500);
    const start = await game();
    result.initial = { selected: start.fishing.bottom.selected, button: await button() };
    if (start.fishing.bottom.selected !== 'float') fail(`the session does not start on float: ${start.fishing.bottom.selected}`);
    await page.mouse.move(640, 300);
    await page.keyboard.press('KeyB');
    const chosen = await until('B to select bottom', (g) => g.fishing.bottom.selected === 'bottom', 5000);
    if (!chosen) return result;
    await sleep(300);
    result.afterB = { selected: chosen.fishing.bottom.selected, drawn: chosen.fishing.bottom.method, sinker: chosen.fishing.drawn.bottom.sinkerVisible, button: await button() };
    if (!result.afterB.button || result.afterB.button.hidden || !/Bottom/.test(result.afterB.button.text ?? '')) fail(`the HUD method button does not show bottom: ${JSON.stringify(result.afterB.button)}`);
    if (!chosen.fishing.drawn.bottom.loaded) fail('the bottom tackle chunk did not load');
    else if (!result.afterB.sinker) fail('no sinker hangs from the idle rod after B');
    await shot('idle-sinker');

    const sentBefore = chosen.fishing.sent.cast;
    await page.mouse.down();
    await sleep(800);
    await page.mouse.up();
    const waiting = await until('the sinker on the bottom', (g) => g.fishing.phase === 2 || (g.fishing.status === 'idle' && g.fishing.sent.cast > sentBefore && g.fishing.noticeKind), 20000);
    if (!waiting || waiting.fishing.phase !== 2) {
      fail(`the bottom cast did not reach WAITING: notice ${waiting?.fishing.noticeKind}`);
      return result;
    }
    // While the line is out, B does nothing.
    await page.keyboard.press('KeyB');
    await sleep(2500);
    const resting = await game();
    const f = resting.fishing;
    result.waiting = { drawn: f.bottom.method, selected: f.bottom.selected, resting: f.drawn.bottom.resting, inset: f.drawn.zoomActive, insetKind: f.drawn.insetKind, waitView: f.bottom.waitView, button: await button(), prompt: await page.evaluate(() => document.querySelector('[data-testid="fishing-prompt"]')?.textContent) };
    if (f.bottom.method !== 'bottom') fail(`the server's method is not drawn as bottom: ${f.bottom.method}`);
    if (f.bottom.selected !== 'bottom') fail('B changed the selection while the line was out');
    if (!f.drawn.bottom.resting) fail('the rod does not rest on its rests in WAITING');
    if (!f.drawn.zoomActive || f.drawn.insetKind !== 'tip') fail(`the rod tip inset is not on: ${f.drawn.zoomActive} ${f.drawn.insetKind}`);
    if (!(f.bottom.waitView.active && f.bottom.waitView.blend > 0.5)) fail(`the "waiting on the bottom" framing is not applied: ${JSON.stringify(f.bottom.waitView)}`);
    await shot('waiting');

    // The bite: a player watching the rod tip strikes when it is pulled well down. A cast can end
    // before a pulled-down tip is seen (a slow page misses a short bite, which then ends BAIT_STOLEN;
    // or the fish refused), and a strike can miss: the bottom rod is cast again, until a fight or the
    // deadline.
    let minTip = 0;
    const ended = [];
    const strikes = [];
    const waitS = 300;
    const deadline = Date.now() + waitS * 1000;
    let fought = false;
    while (!fought && Date.now() < deadline) {
      const g = await game();
      if (g.fishing.phase === 4) {
        fail('a fish was on before the script struck');
        break;
      }
      if (g.fishing.status === 'idle') {
        ended.push(g.fishing.result?.outcome ?? null);
        await sleep(1500);
        const before = g.fishing.sent.cast;
        await pressToCastAgain(page, game, 800);
        const again = await until('the next bottom cast to reach WAITING', (x) => x.fishing.phase === 2 || (x.fishing.status === 'idle' && x.fishing.sent.cast > before && x.fishing.noticeKind), 20000);
        if (!again || again.fishing.phase !== 2) break;
        continue;
      }
      if (g.fishing.phase !== 3) {
        await sleep(30);
        continue;
      }
      minTip = Math.min(minTip, g.fishing.bottom.tipDy);
      if (g.fishing.bottom.tipDy >= -0.035) {
        await sleep(30);
        continue;
      }
      await page.keyboard.down('Space');
      await sleep(60);
      await page.keyboard.up('Space');
      const rung = g.fishing.bottom.bellRung;
      const bite = { tipDy: g.fishing.bottom.tipDy, bellRung: rung, bellPlayed: g.fishing.bottom.bellPlayed, bellDropped: g.fishing.bottom.bellDropped, bellAngle: g.fishing.drawn.bottom.bellAngle };
      if (rung.light + rung.heavy + rung.clunk === 0) fail('the tip moved but the bell rang no stroke');
      const after = await until('the strike to be answered', (x) => x.fishing.phase === 4 || x.fishing.status === 'idle', 8000);
      if (!after) break;
      strikes.push({ bite, phase: after.fishing.phase, result: after.fishing.result });
      if (after.fishing.phase === 4) {
        fought = true;
        await shot('fight');
        // Reel it in: hold Space with the drag as it is, until a result.
        await page.keyboard.down('Space');
        const done = await until('the fight to end', (x) => x.fishing.status === 'idle' && x.fishing.result !== null, 180000);
        await page.keyboard.up('Space');
        result.outcome = done?.fishing.result ?? null;
        await sleep(800);
        await shot('result');
      } else {
        // The strike missed: the loop sees the idle rod (and records that outcome) and casts again.
        await shot(`missed-${strikes.length}`);
      }
    }
    result.castsWithoutFight = ended;
    result.strikes = strikes;
    if (!fought) {
      result.noFight = `no fight in ${waitS} s over ${ended.length + 1} casts and ${strikes.length} strikes (lowest tip seen ${minTip}; casts ended ${JSON.stringify(ended)})`;
      console.log(`NOTE: bottom: ${result.noFight}; ${strikes.length ? 'the fight was' : 'the strike and fight were'} NOT checked`);
    }
    result.consoleErrors = unexpectedErrors(errors);
    if (result.consoleErrors.length > 0) fail(`console errors: ${result.consoleErrors.join(' | ')}`);
  } finally {
    await page.close();
  }
  return result;
}

/**
 * Phase 6 river step 0, --zone=<id> (only that case, after logging in; docs/design/phase-6-river-step0.md
 * section 5). Against a server whose game data has that zone, and a client that sees the same data
 * (scripts/vite-alt.config.mjs with UFJ_GAME_DATA_DIR): the page opens `?zone=<id>`, joins that zone
 * (the client refuses a Welcome for another), and is drawn. On a channel: walks to the water's edge and
 * to both ends of the reach and stays on the bank; a cast onto the first solid (the groyne) is refused
 * as not water; float and then bottom are fished, casting again after a cast without a strike or a
 * missed strike, until a fight or 300 s each (a method without a fight is reported in the OK line, not
 * failed: the bite depends on the fish). With more than one zone the "Change spot" button
 * shows, and choosing the default zone reloads the page there; a second tab back in <id> takes the seat
 * and the first tab is closed with 4004. With one zone the button must be absent.
 */
async function zoneCase(browser, url, zoneId, screenshotPath, failures) {
  const fail = (text) => failures.push(`zone ${zoneId}: ${text}`);
  const zoneUrl = new URL(url);
  zoneUrl.searchParams.set('zone', zoneId);
  const { page, errors, ready } = await openWorld(browser, zoneUrl.href);
  const result = { url: zoneUrl.href, screenshots: [] };
  const game = () => page.evaluate(() => window.__ufjDebug.game());
  const shot = async (name, on = page) => {
    if (!screenshotPath) return;
    const path = screenshotPath.replace(/\.png$/, `-zone-${name}.png`);
    await on.screenshot({ type: 'png', path });
    result.screenshots.push(path);
  };
  const until = async (what, test, timeoutMs, on = page) => {
    const deadline = Date.now() + timeoutMs;
    for (;;) {
      const g = await on.evaluate(() => window.__ufjDebug?.game?.() ?? null);
      await exitIfRejected(g?.net?.state, `zone (waiting for ${what})`);
      if (g && test(g)) return g;
      if (Date.now() > deadline) {
        fail(`timed out waiting for ${what} (net ${JSON.stringify(g?.net?.state)}, status ${g?.fishing?.status}, phase ${g?.fishing?.phase})`);
        return null;
      }
      await sleep(60);
    }
  };
  const self = async () => (await game()).serverSelf;
  try {
    if (!ready) fail('the world never became ready');
    const joined = await until('the session', (g) => g.net.state.kind === 'joined', 30000);
    if (!joined) return result;
    result.zoneId = joined.zoneId;
    if (joined.zoneId !== zoneId) fail(`the game opened ${joined.zoneId}`);
    const info = await page.evaluate(() => window.__ufjDebug.zoneInfo());
    const zoneData = info.zones;
    if (info.id !== zoneId) {
      fail(`the page opened ${info.id}: its game data has no zone ${zoneId} (is the client on the fixture data?)`);
      return result;
    }
    const zoneDef = { id: info.id, world: info.world };
    result.zonesInPage = zoneData.map((z) => z.id);
    const changeSpot = (await page.$('[data-testid="change-spot"]')) !== null;
    result.changeSpotShown = changeSpot;
    if (changeSpot !== zoneData.length > 1) fail(`"Change spot" is ${changeSpot ? 'shown' : 'hidden'} with ${zoneData.length} zone(s)`);
    await sleep(1500);
    await shot('start');
    const world = zoneDef.world;
    if (world.channel) {
      const { originX, originZ, lengthM, widthM } = world.channel;
      const [n0, n1] = world.walkNM;
      const sn = (p) => ({ s: +(p.x - originX).toFixed(3), n: +(p.z - originZ).toFixed(3) });
      result.spawn = sn(await self());
      result.cameraYaw = (await game()).cameraYaw;
      // Holds keys until `done` says so, or the player is blocked: the server's position has not changed
      // for 1.5 s while the page went on drawing at least STILL_FRAMES frames. On SwiftShader the page can
      // stall for 1 to 2.5 s (long tasks, the lake too); a still position over a stall is not a wall.
      const STILL_MS = 1500;
      const STILL_FRAMES = 30;
      const probe = async () => {
        const g = await game();
        return { p: g.serverSelf, frames: g.frames };
      };
      const hold = async (keys, done, timeoutMs) => {
        for (const key of keys) await page.keyboard.down(key);
        const deadline = Date.now() + timeoutMs;
        let { p: last, frames: stillFrames } = await probe();
        let still = Date.now();
        try {
          for (;;) {
            await sleep(60);
            const { p, frames } = await probe();
            if (done?.(sn(p))) return sn(p);
            if (Math.hypot(p.x - last.x, p.z - last.z) > 0.01) {
              last = p;
              still = Date.now();
              stillFrames = frames;
            } else if (Date.now() - still > STILL_MS && frames - stillFrames >= STILL_FRAMES) return sn(p);
            if (Date.now() > deadline) return sn(p);
          }
        } finally {
          for (const key of [...keys].reverse()) await page.keyboard.up(key);
          await sleep(400);
        }
      };
      const walkable = (p) => p.s >= -1e-6 && p.s <= lengthM + 1e-6 && p.n >= n0 - 1e-6 && p.n <= n1 + 1e-6;
      // 1. To the water's edge.
      result.edge = await hold(['KeyW'], null, 30000);
      if (!(Math.abs(result.edge.n - n1) < 0.25)) fail(`W did not reach the water's edge: ${JSON.stringify(result.edge)} (edge n ${n1})`);
      if (!walkable(result.edge)) fail(`the player left the bank: ${JSON.stringify(result.edge)}`);
      await shot('edge');
      // 2. Both ends: A and D, running.
      result.endA = await hold(['ShiftLeft', 'KeyA'], null, 150000);
      result.endD = await hold(['ShiftLeft', 'KeyD'], null, 240000);
      const ends = [result.endA.s, result.endD.s].sort((a, b) => a - b);
      if (!(ends[0] < 0.3 && ends[1] > lengthM - 0.3)) fail(`A and D did not reach both ends (0 and ${lengthM}): ${JSON.stringify([result.endA, result.endD])}`);
      for (const p of [result.endA, result.endD]) if (!walkable(p)) fail(`the player left the bank: ${JSON.stringify(p)}`);
      await shot('end');
      const towardsZero = result.endA.s < result.endD.s ? 'KeyA' : 'KeyD';
      const towardsEnd = towardsZero === 'KeyA' ? 'KeyD' : 'KeyA';
      // 3. In front of the first solid, 5 m back from the water: a short cast (6 to 12 m) lands on it.
      const solid = (world.solids ?? [])[0];
      if (solid) {
        const target = (solid.rect.sM[0] + solid.rect.sM[1]) / 2;
        const here = sn(await self());
        const key = target < here.s ? towardsZero : towardsEnd;
        const keys = Math.abs(target - here.s) > 8 ? ['ShiftLeft', key] : [key];
        let at = await hold(keys, (p) => (key === towardsZero ? p.s <= target + 4 : p.s >= target - 4), 150000);
        at = await hold([key], (p) => (key === towardsZero ? p.s <= target + 0.3 : p.s >= target - 0.3), 30000);
        at = await hold(['KeyS'], (p) => p.n <= n1 - 4.5, 15000);
        result.atSolid = at;
        const g = await game();
        result.cameraYawAtSolid = g.cameraYaw;
        const facing = Math.abs(Math.atan2(Math.sin(g.cameraYaw), Math.cos(g.cameraYaw)));
        if (facing > 0.1) fail(`the camera does not face the water (+z) for the solid check: yaw ${g.cameraYaw}`);
        if (!(at.s > solid.rect.sM[0] + 0.3 && at.s < solid.rect.sM[1] - 0.3)) fail(`could not stand in front of ${solid.id}: ${JSON.stringify(at)}`);
        await sleep(1500);
        const before = (await game()).fishing.sent.cast;
        await page.mouse.move(640, 300);
        await page.mouse.down();
        await sleep(40);
        await page.mouse.up();
        const refused = await until('the cast onto the solid to be answered', (x) => x.fishing.sent.cast > before && (x.fishing.noticeKind !== null || x.fishing.phase !== 0), 10000);
        const notice = await page.evaluate(() => document.querySelector('[data-testid="fishing-notice"]')?.textContent ?? null);
        result.solidCast = { castPower: refused?.fishing.castPower, phase: refused?.fishing.phase, noticeKind: refused?.fishing.noticeKind, notice };
        if (!refused || refused.fishing.noticeKind !== 'rejected' || !/not reach the water/.test(notice ?? '')) fail(`a cast onto ${solid.id} was not refused as not water: ${JSON.stringify(result.solidCast)}`);
        await shot('solid-refused');
        await sleep(3000);
        // Away from the solid, so the casts below land in open water whatever their power.
        result.fishingFrom = await hold([towardsZero], (p) => p.s <= solid.rect.sM[0] - 10, 30000);
        await sleep(1500);
      }
      void widthM;
    }
    // 4. One float cast and one bottom cast.
    const fishOnce = async (method) => {
      const out = { method };
      const g0 = await game();
      if (method === 'bottom' && g0.fishing.bottom.selected !== 'bottom') {
        await page.mouse.move(640, 300);
        await page.keyboard.press('KeyB');
        if (!(await until('B to select bottom', (x) => x.fishing.bottom.selected === 'bottom', 5000))) return out;
      }
      if (method === 'float' && g0.fishing.bottom.selected !== 'float') {
        await page.keyboard.press('KeyB');
        if (!(await until('B to select float', (x) => x.fishing.bottom.selected === 'float', 5000))) return out;
      }
      const sent = (await game()).fishing.sent.cast;
      await page.mouse.move(640, 300);
      await page.mouse.down();
      await sleep(600);
      await page.mouse.up();
      const waiting = await until(`the ${method} cast to reach WAITING`, (x) => x.fishing.phase === 2 || (x.fishing.sent.cast > sent && x.fishing.noticeKind !== null), 20000);
      out.float = waiting?.fishing.phase === 2 ? { x: waiting.fishing.float.x, z: waiting.fishing.float.z } : null;
      out.drawnMethod = waiting?.fishing.bottom.method;
      if (!waiting || waiting.fishing.phase !== 2) {
        fail(`the ${method} cast did not reach WAITING (notice ${waiting?.fishing.noticeKind}: ${await page.evaluate(() => document.querySelector('[data-testid="fishing-notice"]')?.textContent)})`);
        return out;
      }
      if (waiting.fishing.bottom.method !== method) fail(`the server's method is ${waiting.fishing.bottom.method}, not ${method}`);
      await sleep(1500);
      await shot(`${method}-waiting`);
      // A cast that ends before a bite is seen (refused, or a short bite missed by a slow page and
      // then stolen), or a strike that misses, is followed by another cast, until a fight or the
      // deadline.
      const waitS = 300;
      const deadline = Date.now() + waitS * 1000;
      const ended = [];
      const strikes = [];
      let fought = false;
      while (!fought && Date.now() < deadline) {
        const x = await game();
        if (x.fishing.phase === 4) {
          fail(`${method}: a fish was on before the script struck`);
          break;
        }
        if (x.fishing.status === 'idle') {
          ended.push(x.fishing.result?.outcome ?? null);
          await sleep(1500);
          const before = x.fishing.sent.cast;
          await pressToCastAgain(page, game, 600);
          const again = await until(`the next ${method} cast to reach WAITING`, (y) => y.fishing.phase === 2 || (y.fishing.sent.cast > before && y.fishing.noticeKind !== null), 20000);
          if (!again || again.fishing.phase !== 2) break;
          continue;
        }
        // Strike on what a player would: the float pulled under, or the rod tip pulled well down.
        if (!(x.fishing.phase === 3 && (method === 'float' ? x.fishing.float.dy < -0.1 : x.fishing.bottom.tipDy < -0.035))) {
          await sleep(30);
          continue;
        }
        await page.keyboard.down('Space');
        await sleep(60);
        await page.keyboard.up('Space');
        const after = await until('the strike to be answered', (y) => y.fishing.phase === 4 || y.fishing.status === 'idle', 8000);
        if (!after) break;
        strikes.push({ phase: after.fishing.phase, result: after.fishing.result });
        if (after.fishing.phase === 4) {
          fought = true;
          await shot(`${method}-fight`);
          await page.keyboard.down('Space');
          const done = await until('the fight to end', (y) => y.fishing.status === 'idle' && y.fishing.result !== null, 180000);
          await page.keyboard.up('Space');
          out.result = done?.fishing.result ?? null;
          await sleep(1000);
          await shot(`${method}-result`);
        }
      }
      out.castsWithoutFight = ended;
      out.strikes = strikes;
      if (!fought) {
        out.noFight = `no fight in ${waitS} s over ${ended.length + 1} casts and ${strikes.length} strikes (casts ended ${JSON.stringify(ended)})`;
        out.struck = strikes.length > 0;
        console.log(`NOTE: zone ${zoneId}: ${method}: ${out.noFight}; ${strikes.length ? 'fight' : 'strike and fight'} NOT checked`);
        await page.keyboard.press('KeyR');
      }
      await sleep(3000);
      return out;
    };
    result.float = await fishOnce('float');
    result.bottom = await fishOnce('bottom');
    // 5. Another zone through the picker, then a second tab back here: the first tab gets 4004.
    if (changeSpot) {
      const other = zoneData.find((z) => z.id !== zoneId);
      await page.click('[data-testid="change-spot"]');
      await page.waitForSelector('[data-testid="zone-picker"]', { timeout: 5000 }).catch(() => fail('the zone picker did not open'));
      result.pickerOptions = await page.$$eval('[data-testid^="zone-option-"]', (els) => els.map((el) => ({ id: el.dataset.testid, text: el.textContent, disabled: el.disabled })));
      await shot('picker');
      await Promise.all([page.waitForNavigation({ waitUntil: 'load', timeout: 30000 }), page.click(`[data-testid="zone-option-${other.id}"]`)]);
      result.afterSwitchUrl = page.url();
      const there = await until(`the session in ${other.id}`, (g) => g.net.state.kind === 'joined' && g.world.ready, 60000);
      result.afterSwitchZone = there?.zoneId ?? null;
      if (there?.zoneId !== other.id) fail(`after the switch the game is in ${there?.zoneId}, not ${other.id}`);
      await sleep(2000);
      await shot('switched');
      const second = await browser.newPage();
      const secondErrors = [];
      second.on('console', (msg) => msg.type() === 'error' && secondErrors.push(msg.text()));
      try {
        await second.goto(zoneUrl.href, { waitUntil: 'load' });
        const back = await until(`the second tab's session in ${zoneId}`, (g) => g.net.state.kind === 'joined', 60000, second);
        result.secondTabZone = back?.zoneId ?? null;
        const replaced = await until('the first tab to be replaced', (g) => g.net.state.kind === 'disconnected', 15000);
        result.firstTabState = replaced?.net.state ?? null;
        if (!replaced || replaced.net.state.reason !== 'replaced' || replaced.net.state.code !== 4004) fail(`the first tab was not closed with 4004: ${JSON.stringify(replaced?.net.state)}`);
        result.firstTabBanner = await page.evaluate(() => document.querySelector('.connection-banner')?.textContent ?? null);
        await shot('replaced');
        await shot('second-tab', second);
        result.secondTabErrors = unexpectedErrors(secondErrors);
        if (result.secondTabErrors.length > 0) fail(`console errors in the second tab: ${result.secondTabErrors.join(' | ')}`);
      } finally {
        await second.close();
      }
    }
    result.consoleErrors = unexpectedErrors(errors);
    if (result.consoleErrors.length > 0) fail(`console errors: ${result.consoleErrors.join(' | ')}`);
  } finally {
    await page.close();
  }
  return result;
}

/**
 * Phase 7, --expect-reject=<reason>: against a server that refuses this build (for example a short-day server
 * with a client built from the shipped data). The join ends rejected with `expected`, the banner shows the
 * neutral update sentence with Reload and without Retry, no reconnect loop starts, and Reload loads the same
 * page with v=<time> added (other query parameters kept), where the same build is refused again.
 */
async function expectRejectCase(browser, url, expected, screenshotPath, failures) {
  const fail = (text) => failures.push(`expect-reject: ${text}`);
  const page = await browser.newPage();
  const errors = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (error) => errors.push(`pageerror: ${error.message}`));
  // Every game socket that opens sends one JoinSession: one join attempt (performance.now() of the open).
  await page.evaluateOnNewDocument(() => {
    window.__joinSockets = [];
    const Native = window.WebSocket;
    window.WebSocket = class extends Native {
      constructor(target, protocols) {
        super(target, protocols);
        if (new URL(String(target), location.href).pathname === '/ws') this.addEventListener('open', () => window.__joinSockets.push(Math.round(performance.now())));
      }
    };
  });
  const result = { expected };
  const settle = () =>
    page
      .waitForFunction(
        () => {
          const state = window.__ufjDebug?.game?.()?.net.state;
          return state && ['joined', 'rejected', 'disconnected'].includes(state.kind) ? state : null;
        },
        { timeout: 60000, polling: 200 },
      )
      .then((handle) => handle.jsonValue(), () => null);
  const banner = () =>
    page.evaluate(() => {
      const el = document.querySelector('[data-testid="connection-banner"]');
      return el
        ? { state: el.dataset.state ?? null, reason: el.dataset.reason ?? null, text: el.querySelector('strong')?.textContent ?? null, reload: el.querySelector('[data-testid="reload"]') !== null, retry: el.querySelector('[data-testid="retry"]') !== null, dev: el.querySelector('[data-testid="dev-game-data"]')?.textContent ?? null }
        : null;
    });
  try {
    await page.goto(url, { waitUntil: 'load' });
    result.state = await settle();
    result.clientHash = await page.evaluate(() => window.__ufjDebug?.gameDataSha256 ?? null);
    result.serverVersion = await page.evaluate(() => fetch('/api/v1/version').then((r) => r.json(), () => null)).catch(() => null);
    if (result.state?.kind !== 'rejected' || result.state.reason !== expected) {
      // Nothing else of this case can hold: stop here.
      fail(`the join ended ${JSON.stringify(result.state)}, not rejected for ${expected}`);
      return result;
    }
    // 60 s: on software WebGL under load the main thread can be busy compiling shaders for many seconds.
    await page
      .waitForFunction(() => document.querySelector('[data-testid="connection-banner"] [data-testid="reload"]') !== null, { timeout: 60000, polling: 250 })
      .catch(() => fail('no banner with a Reload button within 60 s'));
    await sleep(1500);
    result.banner = await banner();
    if (result.banner?.state !== 'rejected' || result.banner.reason !== expected) fail(`banner: ${JSON.stringify(result.banner)}`);
    if (!/Reload the page/.test(result.banner?.text ?? '')) fail(`banner text: ${result.banner?.text}`);
    if (!result.banner?.reload) fail('the banner has no Reload button');
    if (result.banner?.retry) fail('the banner offers Retry, which the same build cannot pass');
    // Development builds name the hash they embed, to compare with the server's.
    if (expected === 'game-data-mismatch' && result.clientHash && !result.banner?.dev?.includes(result.clientHash)) fail(`no development line with this build's hash: ${result.banner?.dev}`);
    // The world loads whether or not the server lets the player in; picture the banner over it.
    result.worldReady = await page.waitForFunction(() => window.__ufjDebug.game()?.world.ready === true, { timeout: 60000, polling: 250 }).then(() => true, () => false);
    if (screenshotPath) await page.screenshot({ type: 'png', path: screenshotPath });
    // No reconnect loop: the join is tried again only every 20 s (src/net/config.ts updateRetryMs). Watch the
    // attempts for 45 s after the first one: two or three retries, each 19-25 s after the previous attempt.
    await page
      .waitForFunction(() => window.__joinSockets.length > 0 && performance.now() - window.__joinSockets[0] >= 45000, { timeout: 120000, polling: 500 })
      .catch(() => fail('no join attempt seen, or the page stopped'));
    const opens = await page.evaluate(() => window.__joinSockets.filter((at) => at - window.__joinSockets[0] <= 45000));
    result.joinRetriesIn45s = opens.length - 1;
    result.joinAttemptGapsMs = opens.slice(1).map((at, i) => at - opens[i]);
    if (result.joinRetriesIn45s < 2 || result.joinRetriesIn45s > 3) fail(`${result.joinRetriesIn45s} retries within 45 s of the first join attempt, expected 2 or 3 (one every 20 s)`);
    const offBeat = result.joinAttemptGapsMs.filter((gap) => gap < 19000 || gap > 25000);
    if (offBeat.length > 0) fail(`join attempts ${result.joinAttemptGapsMs.join(', ')} ms apart; each must be 19-25 s (${offBeat.some((gap) => gap < 19000) ? 'a reconnect loop' : 'the retry is late or stalled'})`);
    result.bannerAfterRetries = await banner();
    if (result.bannerAfterRetries?.reason !== expected || !result.bannerAfterRetries.reload) fail(`banner after the retries: ${JSON.stringify(result.bannerAfterRetries)}`);
    // Reload: the same page with v=<time>; the other query parameters stay.
    const before = new URL(page.url());
    await Promise.all([page.waitForNavigation({ waitUntil: 'load', timeout: 30000 }), page.click('[data-testid="reload"]')]);
    const after = new URL(page.url());
    result.reloadUrl = after.href;
    const others = (u) => [...u.searchParams].filter(([key]) => key !== 'v').map((pair) => pair.join('=')).join('&');
    if (!after.searchParams.get('v')) fail(`Reload went to ${after.href}, without v=`);
    if (after.pathname !== before.pathname || others(after) !== others(before)) fail(`Reload changed the page: ${before.href} -> ${after.href}`);
    result.afterReload = await settle();
    if (result.afterReload?.kind !== 'rejected' || result.afterReload.reason !== expected) fail(`after Reload the join ended ${JSON.stringify(result.afterReload)}`);
    result.consoleErrors = unexpectedErrors(errors);
    if (result.consoleErrors.length > 0) fail(`console errors: ${result.consoleErrors.join(' | ')}`);
  } finally {
    await page.close();
  }
  return result;
}

const browser = await puppeteer.launch({
  executablePath: chromePath,
  headless: true,
  args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--window-size=1280,720', '--mute-audio'],
  defaultViewport: { width: 1280, height: 720 },
});

/**
 * No login was possible. Does the client hold the game behind its account screen? If so,
 * checks that screen and runs the cases that need no real server on `?fake` pages, and
 * returns the state to print; returns null when the client shows the game (old behaviour).
 */
async function authGateCase(browser, url, screenshotPath, failures, login) {
  const page = await browser.newPage();
  const errors = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (error) => errors.push(`pageerror: ${error.message}`));
  let gate;
  try {
    await page.goto(url, { waitUntil: 'load' });
    const deadline = Date.now() + 20000;
    for (;;) {
      const seen = await readClientV2(page);
      const fps = await page.evaluate(() => /^\d+$/.test(document.querySelector('[data-testid="fps"]')?.textContent ?? ''));
      if (fps) return null;
      if (seen.authGate && seen.authGate !== 'auth-checking') {
        gate = seen.authGate;
        break;
      }
      if (Date.now() > deadline) {
        failures.push(`without a server the client shows neither the game nor an account screen (last: ${seen.authGate})`);
        return { login, authGate: seen.authGate };
      }
      await sleep(250);
    }
    await sleep(500);
    const state = await page.evaluate((id) => {
      const root = document.querySelector(`[data-testid="${id}"]`);
      return { text: root?.innerText ?? null, buttons: [...(root?.querySelectorAll('button') ?? [])].map((b) => b.textContent), canvases: document.querySelectorAll('canvas').length };
    }, gate);
    if (screenshotPath) await page.screenshot({ type: 'png', path: screenshotPath.replace(/\.png$/, '-auth-gate.png') });
    const result = { login, authGate: gate, ...state };
    console.log(`NOTE: no login possible (${login.why}); the client shows its account screen "${gate}". The in-game main-page checks (engine, walk, quality, remount, fatal error) were NOT run.`);
    if (gate === 'auth-offline' && state.buttons.length === 0) failures.push('the "cannot reach the server" screen offers no way to try again');
    if (gate === 'login-screen') failures.push('without a server the client shows the login form instead of saying the server cannot be reached');
    const unexpected = errors.filter((text) => !/Failed to load resource/.test(text));
    result.consoleErrors = unexpected;
    if (unexpected.length > 0) failures.push(`console errors on the account screen: ${unexpected.join(' | ')}`);
    return result;
  } finally {
    await page.close();
  }
}

/**
 * The game's lazily loaded chunk (GameCanvas) cannot be fetched: the page must say so in
 * Vietnamese with a reload button, not go blank (GameLoadBoundary). Dev serves the module at
 * /src/ui/GameCanvas.tsx, a build at /assets/GameCanvas-<hash>.js; both are blocked.
 */
async function gameChunkFailureCase(browser, url, screenshotPath, failures) {
  const fail = (text) => failures.push(`game-chunk-failure: ${text}`);
  const page = await browser.newPage();
  const errors = [];
  const blocked = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (error) => errors.push(`pageerror: ${error.message}`));
  await page.setRequestInterception(true);
  page.on('request', (request) => {
    const path = new URL(request.url()).pathname;
    if (path === '/src/ui/GameCanvas.tsx' || /\/assets\/GameCanvas-[^/]*\.js$/.test(path)) {
      blocked.push(path);
      void request.abort('failed');
    } else void request.continue();
  });
  const result = {};
  try {
    const fakeUrl = new URL(url);
    fakeUrl.searchParams.set('fake', '');
    await page.goto(fakeUrl.href, { waitUntil: 'load' });
    const shown = await page.waitForSelector('[data-testid="game-load-error"]', { timeout: 20000 }).then(() => true, () => false);
    Object.assign(
      result,
      await page.evaluate(() => ({
        rootChildren: document.getElementById('root')?.childElementCount ?? 0,
        message: document.querySelector('[data-testid="game-load-error"] .login-error')?.textContent ?? null,
        button: document.querySelector('[data-testid="game-load-error"] button')?.textContent ?? null,
        statusPanel: document.querySelector('[data-testid="fps"]') !== null,
        canvas: document.querySelector('canvas') !== null,
      })),
    );
    result.blocked = [...new Set(blocked)];
    result.errors = errors;
    if (blocked.length === 0) fail('the GameCanvas chunk was never requested, so nothing was blocked');
    if (!shown) fail('no game-load-error message after the chunk failed');
    if (result.rootChildren === 0) fail('#root is empty: the page went blank');
    if (!result.message?.includes('Không tải được trò chơi')) fail(`message: ${result.message}`);
    if (result.button !== 'Tải lại trang') fail(`button: ${result.button}`);
    if (screenshotPath) await page.screenshot({ path: screenshotPath });
    // The reload button reloads; with the block lifted the game comes up.
    blocked.length = 0;
    page.removeAllListeners('request');
    await page.setRequestInterception(false);
    await Promise.all([page.waitForNavigation({ waitUntil: 'load' }), page.click('[data-testid="game-load-error"] button')]);
    result.afterReload = await page
      .waitForFunction(() => window.__ufjDebug?.game()?.world.ready === true, { timeout: 60000 })
      .then(() => 'world ready', () => 'world not ready');
    if (result.afterReload !== 'world ready') fail('after the reload button the game did not come up');
  } finally {
    await page.close();
  }
  return result;
}

const failures = [];
if (gameChunkFailure) {
  let result;
  try {
    result = await gameChunkFailureCase(browser, url, screenshotPath, failures);
  } finally {
    await browser.close();
  }
  console.log(JSON.stringify(result, null, 2));
  if (failures.length > 0) {
    console.error(`SMOKE FAILED\n- ${failures.join('\n- ')}`);
    process.exit(1);
  }
  console.log('SMOKE OK (--game-chunk-failure)');
  process.exit(0);
}
// The session cookie goes into the browser's default context, which every page below shares.
const login = await (async () => {
  const loginPage = await browser.newPage();
  try {
    return await ensureLoggedIn(loginPage, url, 'smoke01', undefined, undefined, { optional: true });
  } finally {
    await loginPage.close();
  }
})();
if (firstPerson) {
  // Only the first-person case: it runs on the in-page fake server and needs no login.
  let result;
  try {
    result = await firstPersonCase(browser, url, screenshotPath, failures);
  } finally {
    await browser.close();
  }
  console.log(JSON.stringify(result, null, 2));
  if (failures.length > 0) {
    console.error(`SMOKE FAILED\n- ${failures.join('\n- ')}`);
    process.exit(1);
  }
  console.log('SMOKE OK (--first-person)');
  process.exit(0);
}
if (expectReject) {
  let result = null;
  try {
    if (!login.loggedIn) failures.push(`expect-reject: could not log in (${login.why}); --expect-reject needs a game server`);
    else result = await expectRejectCase(browser, url, expectReject, screenshotPath, failures);
  } finally {
    await browser.close();
  }
  console.log(JSON.stringify(result, null, 2));
  if (failures.length > 0) {
    console.error(`SMOKE FAILED\n- ${failures.join('\n- ')}`);
    process.exit(1);
  }
  console.log(`SMOKE OK (--expect-reject=${expectReject})`);
  process.exit(0);
}
if (zoneOnly) {
  let result = null;
  try {
    if (!login.loggedIn) failures.push(`zone: could not log in (${login.why}); --zone needs a server with that zone`);
    else result = await zoneCase(browser, url, zoneOnly, screenshotPath, failures);
  } finally {
    await browser.close();
  }
  console.log(JSON.stringify(result, null, 2));
  if (failures.length > 0) {
    console.error(`SMOKE FAILED\n- ${failures.join('\n- ')}`);
    process.exit(1);
  }
  const unchecked = ['float', 'bottom'].filter((m) => result?.[m]?.noFight).map((m) => `${m} (${result[m].struck ? 'every strike missed' : 'no bite seen'})`);
  // A fight that did not happen is not a pass: exit 2, as two-players.mjs does for what it could not check.
  console.log(unchecked.length ? `SMOKE NOT FULLY CHECKED (--zone=${zoneOnly}; fight NOT checked for ${unchecked.join(', ')})` : `SMOKE OK (--zone=${zoneOnly})`);
  process.exit(unchecked.length ? 2 : 0);
}
if (bottomOnly) {
  let result = null;
  try {
    if (!login.loggedIn) failures.push(`bottom: could not log in (${login.why}); --bottom needs the real Phase 6 server`);
    else result = await bottomCase(browser, url, screenshotPath, failures);
  } finally {
    await browser.close();
  }
  console.log(JSON.stringify(result, null, 2));
  if (failures.length > 0) {
    console.error(`SMOKE FAILED\n- ${failures.join('\n- ')}`);
    process.exit(1);
  }
  console.log(!result?.noFight ? 'SMOKE OK (--bottom)' : result.strikes?.length ? 'SMOKE NOT FULLY CHECKED (--bottom; fight NOT checked: every strike missed)' : 'SMOKE NOT FULLY CHECKED (--bottom; strike and fight NOT checked: no bite seen)');
  process.exit(result?.noFight ? 2 : 0);
}
if (dayCycle) {
  // Only the day-cycle case: the rest of the smoke runs against the normal server.
  let result = null;
  try {
    if (!login.loggedIn) failures.push(`day-cycle: could not log in (${login.why}); --day-cycle needs a server on the short-day fixture`);
    else result = await dayCycleCase(browser, url, screenshotPath, failures);
  } finally {
    await browser.close();
  }
  console.log(JSON.stringify(result, null, 2));
  if (failures.length > 0) {
    console.error(`SMOKE FAILED\n- ${failures.join('\n- ')}`);
    process.exit(1);
  }
  console.log('SMOKE OK (--day-cycle)');
  process.exit(0);
}
const gated = login.loggedIn ? null : await authGateCase(browser, url, screenshotPath, failures, login).catch(async (error) => {
  await browser.close();
  throw error;
});
if (gated) {
  try {
    const fakeUrl = new URL(url);
    fakeUrl.searchParams.set('fake', '');
    const shot = (name) => (screenshotPath ? screenshotPath.replace(/\.png$/, `-${name}.png`) : undefined);
    gated.fishing = await fishingCase(browser, url, screenshotPath, failures);
    gated.groundTextureBlocked = await groundTextureBlockedCase(browser, fakeUrl.href, shot('ground-texture-blocked'), failures);
    gated.skyProbe = await skyProbeCase(browser, fakeUrl.href, failures);
    gated.skyProbeFailure = await skyProbeFailureCase(browser, fakeUrl.href, shot('sky-probe-failure'), failures);
    console.log(JSON.stringify(gated, null, 2));
  } finally {
    await browser.close();
  }
  if (failures.length > 0) {
    console.error(`SMOKE FAILED\n- ${failures.join('\n- ')}`);
    process.exit(1);
  }
  console.log('SMOKE OK (account screen + fake-server cases only; no game server)');
  process.exit(0);
}
try {
  const page = await browser.newPage();
  const consoleErrors = [];
  const failedRequests = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') consoleErrors.push(msg.text());
  });
  page.on('pageerror', (error) => consoleErrors.push(`pageerror: ${error.message}`));
  page.on('response', (response) => {
    if (response.status() >= 400) failedRequests.push(`${response.status()} ${new URL(response.url()).pathname}`);
  });

  // Count every WebGL context the page creates and every one it loses.
  await page.evaluateOnNewDocument(() => {
    const stats = { created: 0, lost: 0 };
    const seen = new WeakSet();
    const original = HTMLCanvasElement.prototype.getContext;
    HTMLCanvasElement.prototype.getContext = function (type, ...rest) {
      const context = original.call(this, type, ...rest);
      if (context && String(type).startsWith('webgl') && !seen.has(context)) {
        seen.add(context);
        stats.created++;
        this.addEventListener('webglcontextlost', () => stats.lost++);
      }
      return context;
    };
    window.__glStats = stats;

    // Count game sockets (not Vite's own HMR socket) that were opened and that ended.
    const sockets = { created: 0, ended: 0 };
    const NativeWebSocket = window.WebSocket;
    window.WebSocket = class extends NativeWebSocket {
      constructor(url, protocols) {
        super(url, protocols);
        if (new URL(String(url), location.href).pathname === '/ws') {
          sockets.created++;
          this.addEventListener('close', () => sockets.ended++);
        }
      }
    };
    window.__socketStats = sockets;
  });

  if (cpuThrottle > 1) {
    await (await page.createCDPSession()).send('Emulation.setCPUThrottlingRate', { rate: cpuThrottle });
    console.log(`NOTE: CPU throttled ${cpuThrottle}x for the main page.`);
  }
  await page.goto(url, { waitUntil: 'load' });
  await page.waitForFunction(() => document.querySelector('[data-testid="fps"]')?.textContent?.match(/^\d+$/), {
    timeout: 20000,
  });
  await page.waitForFunction(
    () => document.querySelector('[data-testid="server-status"]')?.dataset.status !== 'checking',
    { timeout: 20000 },
  );

  // The connection settles one way or the other: joined, rejected or disconnected.
  await page.waitForFunction(
    () => ['joined', 'rejected', 'disconnected'].includes(document.querySelector('[data-testid="connection"]')?.dataset.state),
    { timeout: 20000 },
  );
  await exitIfRejected(await page.evaluate(() => window.__ufjDebug?.game?.()?.net.state ?? null), 'main page');
  // Textures, lighting and props arrive after the first frames.
  await page
    .waitForFunction(() => !('__ufjDebug' in window) || window.__ufjDebug.game()?.assetsSettled === true, { timeout: 40000 })
    .catch(() => failures.push('assets were still loading after 40 s'));
  await sleep(2500);

  const state = await page.evaluate(() => {
    const canvas = document.querySelector('canvas');
    const gl = canvas?.getContext('webgl2');
    return {
      canvases: document.querySelectorAll('canvas').length,
      canvasSize: canvas ? [canvas.width, canvas.height] : null,
      contextLost: gl ? gl.isContextLost() : null,
      glStats: window.__glStats,
      debugHook: '__ufjDebug' in window,
      liveEngines: window.__ufjDebug?.liveEngineCount() ?? null,
      liveGames: window.__ufjDebug?.liveGameCount() ?? null,
      connection: document.querySelector('[data-testid="connection"]')?.dataset.state,
      banner: document.querySelector('[data-testid="connection-banner"]')?.textContent ?? null,
      sockets: { ...window.__socketStats },
      game: window.__ufjDebug?.game() ?? null,
      engineStates: window.__ufjDebug?.engineStates() ?? null,
      fps: document.querySelector('[data-testid="fps"]')?.textContent,
      renderer: document.querySelector('[data-testid="renderer"]')?.textContent,
      serverStatus: document.querySelector('[data-testid="server-status"]')?.dataset.status,
      serverText: document.querySelector('[data-testid="server-status"]')?.textContent,
    };
  });

  // Resize: the drawing buffer must follow the window.
  // The resize lands on the next rendered frame (ResizeObserver), and SwiftShader can take more than
  // 500 ms per frame, so wait for it with a deadline instead of a fixed sleep.
  await page.setViewport({ width: 900, height: 500 });
  const readCanvasSize = () =>
    page.evaluate(() => {
      const canvas = document.querySelector('canvas');
      return canvas ? [canvas.width, canvas.height] : null;
    });
  const resizeDeadline = Date.now() + 5000;
  do {
    await new Promise((resolve) => setTimeout(resolve, 250));
    state.canvasSizeAfterResize = await readCanvasSize();
  } while (String(state.canvasSizeAfterResize) !== '900,500' && Date.now() < resizeDeadline);
  await page.setViewport({ width: 1280, height: 720 });
  await new Promise((resolve) => setTimeout(resolve, 500));

  // Is something drawn? Count distinct colours in a screenshot of the canvas area away from the panel.
  const png = await page.screenshot({ type: 'png', ...(screenshotPath ? { path: screenshotPath } : {}) });
  state.distinctColours = await page.evaluate(async (base64) => {
    const image = new Image();
    image.src = `data:image/png;base64,${base64}`;
    await image.decode();
    const c = document.createElement('canvas');
    c.width = image.width;
    c.height = image.height;
    const ctx = c.getContext('2d');
    ctx.drawImage(image, 0, 0);
    const colours = new Set();
    for (let y = 20; y < image.height; y += 20) {
      const [r, g, b] = ctx.getImageData(image.width - 200, y, 1, 1).data;
      colours.add(`${r >> 4},${g >> 4},${b >> 4}`);
    }
    return colours.size;
  }, Buffer.from(png).toString('base64'));

  state.login = login.loggedIn ? { account: 'smoke01', displayName: login.user.displayName, created: login.created } : { account: null, why: login.why };
  const online = state.connection === 'joined';
  if (state.debugHook) {
    state.character = await characterCheck(page);
    const rect = state.character.rect;
    state.hint = { shownAtStart: (await page.$('[data-testid="controls-hint"]')) !== null };
    if (!state.hint.shownAtStart) failures.push('the controls hint is not shown to a new player');
    if (screenshotPath) await page.screenshot({ type: 'png', path: screenshotPath.replace(/\.png$/, '-hint.png') });
    if (!(rect.bottom - rect.top > 60)) failures.push(`character is too small or off screen: ${JSON.stringify(rect)}`);
    if (characterProblem(state.character)) failures.push(`character does not seem to be drawn: ${characterProblem(state.character)}`);

    // "Change spot" shows exactly when the page's game data has more than one zone (docs/design/phase-6-river-step0.md section 5).
    state.changeSpotShown = (await page.$('[data-testid="change-spot"]')) !== null;
    const pageZones = (await page.evaluate(() => window.__ufjDebug.zoneInfo?.().zones ?? null)) ?? zones.zones;
    state.zonesInPage = pageZones.map((z) => z.id);
    if (state.changeSpotShown !== pageZones.length > 1) failures.push(`"Change spot" is ${state.changeSpotShown ? 'shown' : 'hidden'} although the page's game data has ${pageZones.length} zone(s)`);
    if (login.loggedIn && (await page.$('[data-testid="account-bar"]')) === null) failures.push('the account bar is missing');
    // Reed beds are a habitat, so they must stand exactly where the zone's data says.
    state.reeds = await page.evaluate(() => window.__ufjDebug.reeds());
    if (!state.reeds || state.reeds.count < 60) failures.push(`too few reeds: ${state.reeds?.count}`);
    else {
      if (state.reeds.outsideArcs !== 0) failures.push(`${state.reeds.outsideArcs} reed clumps stand outside every reed arc of the zone`);
      for (const arc of state.reeds.perArc) if (arc.count < 8) failures.push(`reed arc ${arc.id} (${arc.fromDeg}-${arc.toDeg} deg) has only ${arc.count} clumps`);
      if (state.reeds.drawn < 1 || state.reeds.drawn > state.reeds.count) failures.push(`reeds drawn: ${state.reeds.drawn} of ${state.reeds.count}`);
    }

    // Movement goes through the server.
    const before = await page.evaluate(() => window.__ufjDebug.game());
    const holdMs = 2000;
    // Frame times during the walk, measured in the page: the game renders once per animation frame.
    await page.evaluate(() => {
      const probe = { times: [], running: true };
      const tick = (now) => {
        probe.times.push(now);
        if (probe.running) requestAnimationFrame(tick);
      };
      requestAnimationFrame(tick);
      window.__frameProbe = probe;
    });
    const startedAt = Date.now();
    await page.keyboard.down('KeyS'); // away from the water: 10 m of band behind every spawn point
    await sleep(holdMs);
    await page.keyboard.up('KeyS');
    const heldSeconds = (Date.now() - startedAt) / 1000;
    const { frameTimes, atRelease } = await page.evaluate(() => {
      window.__frameProbe.running = false;
      return { frameTimes: window.__frameProbe.times, atRelease: window.__ufjDebug.game().movement };
    });
    // Long enough for the last inputs to be applied and acknowledged, even at a few frames per second.
    await sleep(2500);
    const after = await page.evaluate(() => window.__ufjDebug.game());
    if (online) {
      const m0 = before.movement;
      const m1 = after.movement;
      const stepM = zone.movement.walkSpeedMs / m1.tickRateHz;
      const moved = Math.hypot(after.serverSelf.x - before.serverSelf.x, after.serverSelf.z - before.serverSelf.z);
      const drawnOff = Math.hypot(after.rendered.x - after.serverSelf.x, after.rendered.z - after.serverSelf.z);
      const deltas = frameTimes.slice(1).map((t, i) => t - frameTimes[i]);
      const probeSeconds = deltas.reduce((a, b) => a + b, 0) / 1000;
      const movingSent = m1.movingInputsSent - m0.movingInputsSent;
      const movingAcked = m1.movingInputsAcked - m0.movingInputsAcked;
      const discardedAtLeast = m1.inputsDiscardedByServer - m0.inputsDiscardedByServer;
      // Counted while the key was held, so it lines up with wallClockSeconds.
      const truncatedSeconds = (atRelease ?? m1).truncatedSeconds - m0.truncatedSeconds;
      const simulatedSeconds = movingSent / m1.tickRateHz;
      const impliedM = movingAcked * stepM;
      // Each applied moving input moves the player exactly one step on this straight walk, so
      // whatever is missing from the server's distance was discarded by the server.
      const discardedMoving = Math.round((impliedM - moved) / stepM);
      const simulatedShare = simulatedSeconds / heldSeconds;
      state.walk = {
        wallClockSeconds: heldSeconds,
        frames: {
          rendered: deltas.length,
          fps: +(deltas.length / probeSeconds).toFixed(1),
          minMs: +Math.min(...deltas).toFixed(0),
          avgMs: +((probeSeconds * 1000) / deltas.length).toFixed(0),
          maxMs: +Math.max(...deltas).toFixed(0),
          longerThanClamp: deltas.filter((d) => d > 250).length,
        },
        timeNotSimulatedSeconds: +truncatedSeconds.toFixed(3),
        inputsNotProducedBecauseOfClamp: Math.round(truncatedSeconds * m1.tickRateHz),
        stalledTicks: m1.stalledTicks - m0.stalledTicks,
        inputsSent: m1.inputsSent - m0.inputsSent,
        movingInputsSent: movingSent,
        movingInputsAcknowledged: movingAcked,
        seqAcknowledged: [m0.ackedSeq, m1.ackedSeq],
        inputsDiscardedByServerFromAckGaps: discardedAtLeast,
        movingInputsDiscardedByServerFromDistance: discardedMoving,
        stepM: +stepM.toFixed(6),
        distanceImpliedByAcknowledgedInputsM: +impliedM.toFixed(4),
        serverMovedM: +moved.toFixed(4),
        differenceM: +(impliedM - moved).toFixed(6),
        simulatedSeconds: +simulatedSeconds.toFixed(3),
        simulatedShareOfWallClock: +simulatedShare.toFixed(2),
        wallClockExpectationM: +(zone.movement.walkSpeedMs * heldSeconds).toFixed(2),
        serverFrom: [before.serverSelf.x, before.serverSelf.z],
        serverTo: [after.serverSelf.x, after.serverSelf.z],
        drawnVsServerM: +drawnOff.toFixed(4),
        // Since the join, including the seconds of loading before the walk.
        sessionTotals: {
          inputsSent: m1.inputsSent,
          inputsDiscardedByServer: m1.inputsDiscardedByServer,
          timeNotSimulatedSeconds: +m1.truncatedSeconds.toFixed(3),
          stalledTicks: m1.stalledTicks,
        },
        pendingInputs: after.pendingInputs,
        corrections: after.corrections,
        rttMs: after.net.rttMs,
        players: after.net.playerCount,
      };
      // What matters, exactly: every moving input the client sent was applied by the server, and
      // the server's position is those inputs times one step. Wall-clock time is not part of it:
      // a frame longer than the loop's 0.25 s clamp simulates only 0.25 s, by design, so a slow
      // machine sends fewer inputs than its clock suggests.
      if (movingSent < 5) failures.push(`only ${movingSent} moving inputs were sent in ${heldSeconds.toFixed(1)} s; the walk proves nothing`);
      if (movingAcked !== movingSent) failures.push(`${movingSent - movingAcked} moving inputs were still unacknowledged 2.5 s after stopping`);
      // The server trims its input queue after a hitch (see PlayerMove in the .proto). At a healthy
      // frame rate a steady walk must not trigger that: every acknowledged moving input must have
      // moved the player exactly one step, and the prediction must never be corrected.
      // Below about 15 FPS the client sends its inputs in bursts of several per frame and a long
      // frame leaves a backlog the server is right to trim. A trimmed input is acknowledged (the
      // sequence skips ahead) but not applied, and the prediction that had applied it is corrected.
      // So there the accounting is still exact, only with the trimmed inputs taken out: the gap must
      // be a whole number of steps, no more than the inputs the server reported trimming, and each
      // trim may cost at most one correction.
      const walkFps = deltas.length / probeSeconds;
      const healthy = walkFps >= 15;
      const corrected = after.corrections.count - before.corrections.count;
      const gapM = impliedM - moved;
      if (healthy || discardedAtLeast === 0) {
        if (Math.abs(gapM) > 0.002) {
          failures.push(
            `server moved ${moved.toFixed(4)} m but ${movingAcked} acknowledged moving inputs imply ${impliedM.toFixed(4)} m: the server discarded about ${discardedMoving} of them`,
          );
        }
        if (discardedAtLeast > 0) failures.push(`the server discarded at least ${discardedAtLeast} inputs during a steady walk at ${walkFps.toFixed(1)} FPS (last_input_seq skipped ahead)`);
        if (corrected !== 0) failures.push(`${corrected} corrections during a steady walk at ${walkFps.toFixed(1)} FPS`);
      } else {
        const wholeSteps = Math.abs(gapM - discardedMoving * stepM) <= 0.002;
        if (!wholeSteps || discardedMoving < 0 || discardedMoving > discardedAtLeast) {
          failures.push(
            `server moved ${moved.toFixed(4)} m but ${movingAcked} acknowledged moving inputs imply ${impliedM.toFixed(4)} m; ` +
              `the gap is ${(gapM / stepM).toFixed(3)} steps while the server trimmed ${discardedAtLeast} inputs`,
          );
        }
        if (corrected > discardedAtLeast) failures.push(`${corrected} corrections during a steady walk but only ${discardedAtLeast} trimmed inputs to explain them`);
        console.log(
          `WARNING: the steady-walk rule was NOT verified at this frame rate: ${walkFps.toFixed(1)} FPS (below 15), ` +
            `the server trimmed ${discardedAtLeast} inputs (${discardedMoving} moving ones), ${corrected} corrections, ` +
            `gap ${(gapM / stepM).toFixed(3)} steps. Only the weaker accounting (gap = trimmed moving inputs, corrections <= trims) was checked.`,
        );
      }
      if (simulatedShare < 0.9) {
        console.log(
          `WARNING: the walk simulated only ${(simulatedShare * 100).toFixed(0)} % of ${heldSeconds.toFixed(2)} s of wall-clock time ` +
            `(${state.walk.frames.fps} FPS, ${state.walk.frames.longerThanClamp} frames over the 250 ms clamp, ${truncatedSeconds.toFixed(2)} s cut). ` +
            'The frame rate is too low for speed-times-time to be meaningful; the exact input accounting above is what was checked.',
        );
      }
      if (!(after.serverSelf.z < before.serverSelf.z - impliedM * 0.9)) failures.push('walking back (S) did not move the player away from the lake');
      if (drawnOff > 0.05) failures.push(`character is drawn ${drawnOff.toFixed(3)} m from the server position after stopping`);
      // Other people may be in the lake (a developer's own tab, for one): only this page's own seat is required.
      const selfId = after.net.state.kind === 'joined' ? after.net.state.playerId : null;
      // serverSelf is the newest state the server sent for this page's own player id.
      if (!(after.net.playerCount >= 1) || selfId === null || !after.serverSelf) {
        failures.push(`this page is not in the session: ${after.net.playerCount} player(s), self ${selfId}, own server state ${after.serverSelf ? 'present' : 'missing'}`);
      }
    } else {
      const drifted = Math.hypot(after.rendered.x - before.rendered.x, after.rendered.z - before.rendered.z);
      state.offline = { connection: state.connection, drawnMovedM: drifted, banner: state.banner };
      console.log('NOTE: no game server reachable; the join-and-walk check was replaced by the offline check.');
      if (drifted !== 0) failures.push(`player moved ${drifted} m without a server`);
      if (!state.banner) failures.push('no banner tells the player why they cannot move');
      if (!(await page.$('[data-testid="retry"]'))) failures.push('no retry button while disconnected');
    }

    // Controls hint: still there after moving only; gone, for good, after looking around too.
    state.hint.afterMoving = (await page.$('[data-testid="controls-hint"]')) !== null;
    await page.mouse.move(640, 300);
    await page.mouse.down();
    await page.mouse.move(700, 310, { steps: 6 });
    await page.mouse.move(640, 300, { steps: 6 });
    await page.mouse.up();
    await sleep(1200);
    state.hint.afterMovingAndLooking = (await page.$('[data-testid="controls-hint"]')) !== null;
    state.hint.saved = await page.evaluate(() => localStorage.getItem('ufj.controlsHintDone.2'));
    if (!state.hint.afterMoving) failures.push('the controls hint went away before the player had looked around');
    if (state.hint.afterMovingAndLooking) failures.push('the controls hint is still shown after moving and looking');
    if (state.hint.saved !== '1') failures.push('the controls hint is not remembered as done');

    // Fishing against the real server. A server without fishing never answers a cast: the
    // client must give up after a few seconds, say so, and let the player walk again.
    // A server with fishing accepts it: then reel in and check the player is idle again.
    if (online) {
      await sleep(1000);
      await page.keyboard.down('Space');
      await sleep(600);
      await page.keyboard.up('Space');
      await page
        .waitForFunction(() => window.__ufjDebug.game().fishing.sent.cast === 1 && window.__ufjDebug.game().fishing.status !== 'cast-pending', { timeout: 20000, polling: 100 })
        .catch(() => failures.push('the cast against the real server was neither answered nor given up'));
      let real = await page.evaluate(() => window.__ufjDebug.game().fishing);
      state.realServerCast = { status: real.status, phase: real.phase, noticeKind: real.noticeKind, movementLocked: real.movementLocked };
      if (real.status === 'fishing') {
        console.log('NOTE: the real server answered the cast: it has fishing. Reeling in.');
        await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase >= 2, { timeout: 20000 }).catch(() => {});
        await page.keyboard.press('KeyR');
        await page.waitForFunction(() => window.__ufjDebug.game().fishing.status === 'idle', { timeout: 20000 }).catch(() => failures.push('could not reel in on the real server'));
        real = await page.evaluate(() => window.__ufjDebug.game().fishing);
        state.realServerCast.afterRetrieve = { status: real.status, result: real.result };
      } else {
        console.log(`NOTE: the real server did not start a cast (${real.noticeKind}); fishing was checked against the fake server only.`);
        state.realServerCast.notice = await page.evaluate(() => document.querySelector('[data-testid="fishing-notice"]')?.textContent ?? null);
        if (real.noticeKind === 'timeout' && !/did not answer/.test(state.realServerCast.notice ?? '')) failures.push('an unanswered cast is not explained to the player');
      }
      if (real.movementLocked) failures.push('the player is still locked after the cast on the real server ended');
      // The buffer of unacknowledged inputs must drain again, i.e. the server kept acknowledging.
      await sleep(1500);
      const pending = await page.evaluate(() => window.__ufjDebug.game().pendingInputs);
      if (pending > 20) failures.push(`${pending} inputs are still unacknowledged after the cast`);
    }

    // Quality presets: switch to low, check it is saved and the scene still draws, switch back.
    const qualityBefore = await page.evaluate(() => localStorage.getItem('ufj.quality'));
    const settle = async () => {
      await sleep(300);
      await page.waitForFunction(() => window.__ufjDebug.game()?.assetsSettled === true, { timeout: 30000 }).catch(() => failures.push('props did not finish reloading after a quality change'));
      await sleep(1500);
    };
    await page.click('[data-testid="quality-low"]');
    await settle();
    if (screenshotPath) await page.screenshot({ type: 'png', path: screenshotPath.replace(/\.png$/, '-low.png') });
    state.quality = await page.evaluate(() => ({
      saved: localStorage.getItem('ufj.quality'),
      lowPressed: document.querySelector('[data-testid="quality-low"]')?.getAttribute('aria-pressed'),
      engineStates: window.__ufjDebug.engineStates(),
      connection: document.querySelector('[data-testid="connection"]')?.dataset.state,
    }));
    if (state.quality.saved !== 'low' || state.quality.lowPressed !== 'true') failures.push(`low quality was not selected and saved: ${JSON.stringify(state.quality)}`);
    if (String(state.quality.engineStates) !== 'running') failures.push('engine stopped after a quality change');
    if (state.quality.connection !== state.connection) failures.push('changing quality changed the connection state');
    await page.click('[data-testid="quality-high"]');
    await settle();
    state.quality.restoredFrom = qualityBefore;

    // Remount: the old game must release its engine, context and socket.
    await page.evaluate(() => window.__ufjDebug.remountGame());
    await page.waitForFunction(
      () => ['joined', 'rejected', 'disconnected'].includes(document.querySelector('[data-testid="connection"]')?.dataset.state) && document.querySelector('[data-testid="fps"]')?.textContent?.match(/^\d+$/),
      { timeout: 20000 },
    );
    await sleep(1500);
    state.remount = await page.evaluate(() => ({
      canvases: document.querySelectorAll('canvas').length,
      liveEngines: window.__ufjDebug.liveEngineCount(),
      liveGames: window.__ufjDebug.liveGameCount(),
      liveContexts: window.__glStats.created - window.__glStats.lost,
      sockets: { ...window.__socketStats },
      connection: document.querySelector('[data-testid="connection"]')?.dataset.state,
    }));
    const r = state.remount;
    const liveSockets = r.sockets.created - r.sockets.ended;
    if (r.canvases !== 1 || r.liveEngines !== 1 || r.liveGames !== 1 || r.liveContexts !== 1) failures.push(`remount leaked: ${JSON.stringify(r)}`);
    if (liveSockets !== (r.connection === 'joined' ? 1 : 0)) failures.push(`expected ${r.connection === 'joined' ? 1 : 0} live game socket after remount, found ${liveSockets}`);
    if (online && r.connection !== 'joined') failures.push(`did not rejoin after remount: ${r.connection}`);
    state.hint.afterRemount = (await page.$('[data-testid="controls-hint"]')) !== null;
    if (state.hint.afterRemount) failures.push('the controls hint came back after a remount');

  }

  state.consoleErrors = [...consoleErrors];
  state.failedRequests = failedRequests;

  // Fatal-error path: a system that throws must stop the game visibly, not freeze it silently.
  let fault = null;
  if (state.debugHook) {
    const message = 'smoke: injected system failure';
    const errorsBefore = consoleErrors.length;
    await page.evaluate((text) => window.__ufjDebug.injectFault(text), message);
    await page.waitForSelector('.game-error[data-phase="run"]', { timeout: 5000 }).catch(() => null);
    const fpsAtFailure = await page.evaluate(() => document.querySelector('[data-testid="fps"]')?.textContent);
    await new Promise((resolve) => setTimeout(resolve, 1500));
    fault = await page.evaluate(() => ({
      alertText: document.querySelector('.game-error')?.innerText ?? null,
      engineStates: window.__ufjDebug.engineStates(),
      liveEngines: window.__ufjDebug.liveEngineCount(),
      canvases: document.querySelectorAll('canvas').length,
      panelStillThere: document.querySelector('.status-panel') !== null,
    }));
    fault.consoleErrors = consoleErrors.slice(errorsBefore);
    fault.pageErrors = fault.consoleErrors.filter((text) => text.startsWith('pageerror:'));
    if (!fault.alertText?.includes(message)) failures.push(`fatal error is not shown to the user (alert: ${fault.alertText})`);
    if (String(fault.engineStates) !== 'failed') failures.push(`expected engine state "failed" after a system threw, got ${fault.engineStates}`);
    if (fault.liveEngines !== 1 || fault.canvases !== 1) failures.push(`after failure: ${fault.liveEngines} engines, ${fault.canvases} canvases`);
    if (fault.pageErrors.length > 0) failures.push(`exception escaped the frame: ${fault.pageErrors.join(' | ')}`);
    if (!fault.consoleErrors.some((text) => text.includes('[GameEngine] fatal error'))) failures.push('fatal error was not logged to the console');
    if (screenshotPath) await page.screenshot({ type: 'png', path: screenshotPath.replace(/\.png$/, '-fault.png') });
    fault.fpsAtFailure = fpsAtFailure;
  }
  state.fault = fault;

  // The world must draw without its ground photo and with a failed sky probe. One page at a
  // time: the main page is closed first, so software rendering is not shared between pages.
  const debugHook = state.debugHook;
  await page.close();
  if (debugHook) {
    const shot = (name) => (screenshotPath ? screenshotPath.replace(/\.png$/, `-${name}.png`) : undefined);
    state.fishing = await fishingCase(browser, url, screenshotPath, failures);
    state.groundTextureBlocked = await groundTextureBlockedCase(browser, url, shot('ground-texture-blocked'), failures);
    state.skyProbe = await skyProbeCase(browser, url, failures);
    state.skyProbeFailure = await skyProbeFailureCase(browser, url, shot('sky-probe-failure'), failures);
  }
  console.log(JSON.stringify(state, null, 2));

  if (state.canvases !== 1) failures.push(`expected 1 canvas, found ${state.canvases}`);
  if (state.debugHook) {
    if (state.liveEngines !== 1) failures.push(`expected 1 live engine, found ${state.liveEngines}`);
    if (String(state.engineStates) !== 'running') failures.push(`expected engine state "running", got ${state.engineStates}`);
  } else if (allowNoDebugHook) {
    console.log('SKIPPED: engine-count and fatal-error checks (window.__ufjDebug is absent; --no-debug-hook given).');
  } else {
    failures.push(
      'window.__ufjDebug is absent, so the engine-count and fatal-error checks cannot run. ' +
        'It only exists on the dev server; pass --no-debug-hook when checking a production build.',
    );
  }
  const liveContexts = state.glStats.created - state.glStats.lost;
  if (liveContexts !== 1) failures.push(`expected 1 live WebGL context, found ${liveContexts}`);
  // StrictMode's throw-away mount must not have opened a socket of its own.
  if (state.sockets.created !== 1) failures.push(`expected 1 game socket to be opened at start, found ${state.sockets.created}`);
  if (state.debugHook && state.liveGames !== 1) failures.push(`expected 1 live game, found ${state.liveGames}`);
  if (state.connection === 'rejected') failures.push('the server rejected the join');
  if (state.contextLost !== false) failures.push('the visible canvas has no live WebGL2 context');
  if (state.distinctColours < 3) failures.push(`scene looks blank (${state.distinctColours} colours)`);
  if (String(state.canvasSizeAfterResize) !== '900,500') failures.push(`canvas did not follow resize: ${state.canvasSizeAfterResize}`);
  // The dev proxy answers 5xx for /readyz while the Go server is down, and the game socket
  // cannot open; Chrome logs both as console errors. With a server up neither is acceptable.
  const unexpected = state.consoleErrors.filter(
    (text) => !/Failed to load resource/.test(text) && !(state.connection !== 'joined' && /WebSocket connection to .*\/ws' failed/.test(text)),
  );
  if (unexpected.length > 0) failures.push(`console errors: ${unexpected.join(' | ')}`);
  // Without a server the client's account check (/api/v1/auth/me) fails too, as /readyz does.
  const badRequests = failedRequests.filter((line) => !/ \/(readyz|api\/v1\/version)$/.test(line) && !(state.connection !== 'joined' && / \/api\/v1\/auth\/me$/.test(line)));
  if (badRequests.length > 0) failures.push(`failed requests: ${badRequests.join(' | ')}`);
} finally {
  await browser.close();
}

if (failures.length > 0) {
  console.error(`SMOKE FAILED\n- ${failures.join('\n- ')}`);
  process.exit(1);
}
console.log('SMOKE OK');
