// Phase 4 end-to-end check with two real browsers against the REAL game server
// (docs/design/phase-4-multiplayer.md, section 8, "E2E two-players.mjs"). Usage (Go server and
// dev server running, PostgreSQL up):
//   node scripts/two-players.mjs <output-dir> [--url=http://localhost:5173/] [--offline-s=8] [--hidden-s=30]
//        [--max-casts=6] [--skip=offline,hidden] [--fps-min=N] [--gpu] [--one-browser] [--viewport-a=800x450]
//
// Two browser contexts (separate cookie jars) log in as pa01 (A) and pb01 (B), see
// scripts/lib/account.mjs. A plays; B watches. Checks, each printed as ĐẠT / KHÔNG ĐẠT /
// CHƯA KIỂM CHỨNG ĐƯỢC:
//   - each sees the other in the room; the server never sends A's user name to B;
//   - B draws A's character, line and float (screenshots + the client's own rig state);
//   - A reels in a cast (RETRIEVED): B gets no notice and no species or weight;
//   - A's network goes silent mid-fight (CDP offline: the open WebSocket stops carrying
//     frames without closing, measured 2026-12-03) for --offline-s, then comes back: the client
//     reconnects inside the seat hold, Welcome.resumed is set, no ABANDONED, the fight was
//     frozen in B's snapshots while A was gone and runs again afterwards;
//   - A's tab is hidden mid-fight for --hidden-s by minimizing A's window over CDP
//     (Browser.setWindowBounds). Measured 2026-12-03 on headless Chrome: this sets
//     visibilityState to "hidden", requestAnimationFrame stops completely and setInterval
//     keeps running, which is what a real hidden tab does. (Dispatching a fake
//     visibilitychange event does not stop requestAnimationFrame; Page.setWebLifecycleState
//     "frozen" stops timers too, so the pings stop and the server would see "lost", not
//     "hidden".) Checked: ReelInput(false) on hide, pings go on, no moves, B sees `away`
//     and a frozen fight, and the fight runs again when the tab is shown;
//   - A lands a fish: B gets the lake notice (and not for other outcomes), it goes away by
//     itself, A's /api/v1/me/catches has the fish and B's does not;
//   - B's frame rate while A plays (reported; a verdict only with --fps-min).
// Machine load matters: with software WebGL at ~1 FPS the strike comes too late and every bite
// ends BAIT_STOLEN (measured 2026-12-03 with load average ~21). Each player runs in its own Chrome.
// The script exits 1 if any check is KHÔNG ĐẠT, 2 if none failed but some could not be
// verified, 0 if all passed.
//
// What the client draws of other players and the lake notices is read through ONE adapter,
// scripts/lib/client-adapter.mjs, because the client's hooks for them were not finished when
// this was written; see the TODO there.
import fs from 'node:fs';
import os from 'node:os';
import fishingData from '@ufj/game-data/fishing' with { type: 'json' };
import puppeteer from 'puppeteer-core';
import { findChrome } from './lib/chrome.mjs';
import { ACCOUNTS, ensureLoggedIn } from './lib/account.mjs';
import { gameSecondsBetween, intervalsOf, readClientRecord, readClientV2, startClientRecorder } from './lib/client-adapter.mjs';
import { installWireTap } from './lib/wire-tap.mjs';

const args = process.argv.slice(2);
const outDir = args.find((arg) => !arg.startsWith('--'));
if (!outDir) throw new Error('usage: node scripts/two-players.mjs <output-dir> [--url=...] [--offline-s=8] [--hidden-s=30] [--max-casts=6] [--skip=offline,hidden] [--fps-min=N] [--gpu]');
const option = (name, fallback) => args.find((arg) => arg.startsWith(`--${name}=`))?.slice(name.length + 3) ?? fallback;
const url = option('url', 'http://localhost:5173/');
const offlineS = Number(option('offline-s', '8'));
const hiddenS = Number(option('hidden-s', '30'));
const maxCasts = Number(option('max-casts', '6'));
const skip = new Set(option('skip', '').split(',').filter(Boolean));
const fpsMin = option('fps-min', null) === null ? null : Number(option('fps-min', null));
const useGpu = args.includes('--gpu');
const chromePath = findChrome();
const session = fishingData.session ?? { presentLeaseS: 0.5, awayAfterS: 3, lostAfterS: 5, reconnectGraceS: 20, hiddenSeatS: 300 };
const USER_A = 'pa01';
const USER_B = 'pb01';
const NAME_A = ACCOUNTS[USER_A];
const OUTCOME = ['UNSPECIFIED', 'LANDED', 'LINE_BREAK', 'HOOK_LOST', 'MISS_EARLY', 'MISS_LATE', 'BAIT_STOLEN', 'RETRIEVED', 'ABANDONED'];
const FIGHTING = 4;
/** Design section 6 (and src/game/remote/remoteConfig.ts): how long a lake notice and the fish in the hand are shown. */
const LAKE_NOTICE_S = 5;
const LANDED_SHOW_S = 3;
/**
 * Tolerances: a notice must show within APPEAR_MS of the result reaching B. Durations are judged in
 * the client's game time (frame time capped at 0.25 s per frame), within +-DURATION_TOL_MS; at a
 * few frames per second that is much shorter than the wall time, by design of the loop.
 */
const APPEAR_MS = 1500;
const DURATION_TOL_MS = 1500;
/** Not reeling for this long before a disruption, so the fish takes line instead of being landed during it. */
const REST_BEFORE_MS = 1500;

fs.mkdirSync(outDir, { recursive: true });
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const startedAt = Date.now();
const runStartIso = new Date(startedAt - 5000).toISOString();
const log = (...parts) => console.log(`[${((Date.now() - startedAt) / 1000).toFixed(1).padStart(6)}s]`, ...parts);

// ---------------------------------------------------------------- report
const report = [];
/** Records one check. verdict: 'ĐẠT' | 'KHÔNG ĐẠT' | 'CHƯA KIỂM CHỨNG ĐƯỢC'. */
function check(name, verdict, how, evidence, note = '') {
  report.push({ name, verdict, how, evidence, note });
  log(`${verdict}: ${name} -- ${typeof evidence === 'string' ? evidence : JSON.stringify(evidence)}`);
}
const pass = (ok) => (ok ? 'ĐẠT' : 'KHÔNG ĐẠT');

// ---------------------------------------------------------------- browser helpers
const look = (page) =>
  page.evaluate(() => {
    const w = window.__wire;
    let game;
    try {
      game = window.__ufjDebug?.game?.() ?? null;
    } catch {
      game = null;
    }
    const f = game?.fishing ?? null;
    return {
      net: game?.net?.state?.kind ?? null,
      status: f?.status ?? null,
      phase: f?.phase ?? null,
      float: f?.float ?? null,
      fight: f?.fight ?? null,
      result: f?.result ?? null,
      sent: f?.sent ?? null,
      cameraYaw: game?.cameraYaw ?? null,
      visibility: document.visibilityState,
      now: performance.now(),
      wire: { selfId: w.selfId, tick: w.lastTick, self: w.self, fishing: w.fishing, frames: w.frames, players: Object.keys(w.players).length, sentTotals: { ...w.sentTotals } },
    };
  });

const angle = (from, to) => {
  let d = (to - from + Math.PI) % (Math.PI * 2);
  if (d < 0) d += Math.PI * 2;
  return d - Math.PI;
};

/** Turns the camera to a yaw with right-button drags, as a player would (as in fishing-real.mjs). */
async function turnCamera(page, target) {
  for (let i = 0; i < 8; i++) {
    const yaw = (await look(page)).cameraYaw ?? 0;
    const pixels = Math.round(angle(yaw, target) / 0.0055);
    if (Math.abs(pixels) < 6) break;
    const step = Math.sign(pixels) * (Math.min(500, Math.abs(pixels)) + 8);
    await page.mouse.move(640, 330);
    await page.mouse.down({ button: 'right' });
    await page.mouse.move(640 + step, 330, { steps: 6 });
    await page.mouse.up({ button: 'right' });
    await sleep(300);
  }
}

/** Walks the player of `page` to a point with the keyboard (as in fishing-real.mjs). */
async function walkTo(page, target) {
  const deadline = Date.now() + 90000;
  for (;;) {
    const self = (await look(page)).wire.self;
    if (!self) return null;
    const dx = target[0] - self.x;
    const dz = target[1] - self.z;
    const left = Math.hypot(dx, dz);
    if (left < 1 || Date.now() > deadline) return { reached: [self.x, self.z], leftM: left };
    await turnCamera(page, Math.atan2(dx, dz));
    const run = left > 4;
    if (run) await page.keyboard.down('ShiftLeft');
    await page.keyboard.down('KeyW');
    await sleep(Math.min(1500, Math.max(150, (left / (run ? 3.6 : 1.6)) * 1000 * 0.7)));
    await page.keyboard.up('KeyW');
    if (run) await page.keyboard.up('ShiftLeft');
    await sleep(400);
  }
}

async function openPlayer(browser, username, label, viewport) {
  const context = await browser.createBrowserContext();
  const page = await context.newPage();
  await page.setViewport(viewport);
  const errors = [];
  /** Date.now() of every page load and every console line of Vite (a reload during a test wipes window.__wire). */
  const loads = [];
  const vite = [];
  page.on('load', () => loads.push(Date.now()));
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
    if (/\[vite\]/.test(msg.text())) vite.push({ t: Date.now(), text: msg.text() });
  });
  page.on('pageerror', (error) => errors.push(`pageerror: ${error.message}`));
  await page.evaluateOnNewDocument(installWireTap);
  await page.evaluateOnNewDocument(() => {
    localStorage.setItem('ufj.controlsHintDone.2', '1');
    localStorage.setItem('ufj.quality', 'low');
    // Does any frame from the server carry this text? (The other player's user name must never be sent.)
    window.__textSeen = { needle: '', hits: 0 };
    const Native = window.WebSocket;
    window.WebSocket = class extends Native {
      constructor(target, protocols) {
        super(target, protocols);
        this.addEventListener('message', (event) => {
          if (!window.__textSeen.needle || !(event.data instanceof ArrayBuffer)) return;
          if (new TextDecoder('latin1').decode(event.data).includes(window.__textSeen.needle)) window.__textSeen.hits++;
        });
      }
    };
  });
  const login = await ensureLoggedIn(page, url, username);
  await page.goto(url, { waitUntil: 'load' });
  // Phase 7: a refused join (other than already-playing, which the client retries once) is final for this
  // build: stop waiting at once and say why, instead of a generic timeout after 60 s.
  const settled = await page
    .waitForFunction(
      () => {
        const game = window.__ufjDebug?.game?.();
        const state = game?.net.state;
        if (state?.kind === 'rejected' && state.reason !== 'already-playing') return state;
        return state?.kind === 'joined' && game.world.ready ? state : null;
      },
      { timeout: 60000, polling: 300 },
    )
    .then((handle) => handle.jsonValue(), () => null);
  const joined = settled?.kind === 'joined';
  const rejected = settled?.kind === 'rejected' ? settled.reason : null;
  if (rejected) log(`${label}: the server REJECTED the join, reason ${rejected}`);
  const cdp = await page.createCDPSession();
  return { label, username, context, page, errors, login, joined, rejected, cdp, loads, vite };
}

// ---------------------------------------------------------------- A's angler (condensed from fishing-real.mjs)
function makeAngler(page) {
  const pressed = { space: false };
  let restUntil = 0;
  let lastKnob = 0;
  const holdSpace = async (down) => {
    if (down === pressed.space) return;
    pressed.space = down;
    if (down) await page.keyboard.down('Space');
    else await page.keyboard.up('Space');
  };
  return {
    pressed,
    holdSpace,
    /** Casts straight out; resolves with the look once the float is on the water, or null. */
    async cast() {
      await turnCamera(page, 0);
      const before = await look(page);
      await holdSpace(false);
      await page.keyboard.down('Space');
      await sleep(900);
      await page.keyboard.up('Space');
      const deadline = Date.now() + 25000;
      for (;;) {
        const s = await look(page);
        if (s.sent && before.sent && s.sent.cast > before.sent.cast && s.status === 'fishing' && s.phase >= 2) return s;
        if (Date.now() > deadline) {
          log('cast: no float on the water', JSON.stringify({ status: s.status, phase: s.phase }));
          return null;
        }
        await sleep(100);
      }
    },
    /** Waits for the bite as a player would see it and strikes. Resolves with the look at FIGHTING, or with the end state. */
    async strike() {
      let previousDy = 0;
      const deadline = Date.now() + 100000;
      for (;;) {
        const s = await look(page);
        if (s.status !== 'fishing' || s.phase === FIGHTING) return s;
        if (Date.now() > deadline) {
          log('no bite in 100 s; reeling in');
          await page.keyboard.press('KeyR');
          await sleep(1500);
          return look(page);
        }
        const { dy, tilt } = s.float ?? { dy: 0, tilt: 0 };
        // The float as the server sends it (A's wire) too: at a few frames per second the drawn
        // pose is sampled too rarely to catch a dip inside the strike window.
        const wireDy = s.wire.fishing?.phase === 3 ? s.wire.fishing.dy : 0;
        if (wireDy < -0.07 || dy < -0.07 || tilt > 0.85 || (tilt > 0.25 && dy < previousDy - 0.004 && dy < -0.015)) {
          await sleep(180);
          await page.keyboard.down('Space');
          await sleep(60);
          await page.keyboard.up('Space');
          const until = Date.now() + 4000;
          for (;;) {
            const t = await look(page);
            if (t.phase === FIGHTING || t.status !== 'fishing' || Date.now() > until) return t;
            await sleep(60);
          }
        }
        previousDy = dy;
        await sleep(40);
      }
    },
    /**
     * Fights for up to `ms` (reel, rest while the line wears, ease or tighten the drag with Q/E).
     * With `reel: false` it does not reel at all (the fish takes line against the drag) and only
     * eases the drag near the breaking point: used before a disruption so the fish is not landed
     * in the middle of it.
     */
    async fight(ms, { reel = true } = {}) {
      const until = Date.now() + ms;
      for (;;) {
        const s = await look(page);
        if (s.status !== 'fishing' || s.phase !== FIGHTING) return { s, over: true };
        if (Date.now() > until) return { s, over: false };
        const f = s.fight;
        if (f.wearing) restUntil = Date.now() + 1200;
        await holdSpace(reel && Date.now() >= restUntil);
        const now = Date.now();
        if (now - lastKnob > 350) {
          if (f.strain > 0.8) {
            await page.keyboard.press('KeyQ');
            lastKnob = now;
          } else if (reel && f.reeling && f.slipSpeedMs > 0.05 && !f.wearing && f.strain < 0.55 && f.dragN < 40) {
            await page.keyboard.press('KeyE');
            lastKnob = now;
          }
        }
        await sleep(60);
      }
    },
  };
}

// ---------------------------------------------------------------- B's view of A
const watchSince = (page, fromMs) => page.evaluate((from) => window.__wire.watch.filter((sample) => sample[0] >= from), fromMs);
const pageNow = (page) => page.evaluate(() => performance.now());
const W = { t: 0, tick: 1, phase: 2, phaseTicks: 3, fishX: 4, fishZ: 5, tension: 6, lineOut: 7, reel: 8, slip: 9, wearing: 10, away: 11 };

/** Is A's fight standing still in these samples of B's snapshots? */
function frozenIn(samples) {
  if (samples.length < 5) return { ok: false, why: `only ${samples.length} samples`, samples: samples.length };
  const first = samples[0];
  const moved = [];
  for (const [name, index] of Object.entries({ phase: W.phase, fishX: W.fishX, fishZ: W.fishZ, tensionN: W.tension, lineOutM: W.lineOut })) {
    if (samples.some((sample) => sample[index] !== first[index])) moved.push(name);
  }
  const reeling = samples.filter((sample) => sample[W.reel] !== 0 || sample[W.slip] !== 0 || sample[W.wearing]).length;
  return {
    ok: moved.length === 0 && reeling === 0 && first[W.phase] === FIGHTING,
    samples: samples.length,
    ticks: [first[W.tick], samples[samples.length - 1][W.tick]],
    phase: first[W.phase],
    changed: moved,
    samplesWithReelSlipOrWear: reeling,
    phaseTicks: [first[W.phaseTicks], samples[samples.length - 1][W.phaseTicks]],
    frozenAt: { fish: [first[W.fishX], first[W.fishZ]], tensionN: first[W.tension], lineOutM: first[W.lineOut] },
  };
}

/**
 * After a freeze: did A's fight run again within `ms`? Yes when B sees the fight still FIGHTING
 * with the fish, tension or line different from the frozen sample, or when a result of A
 * arrives after `from` (the fight went on to its end). A fight that had already ended before
 * is not "running again".
 */
// since: B page time the player came back; results from then count (a fight may end in the
// first ticks after it resumes, before this helper is called).
async function runsAgain(b, frozenSample, idA, ms, since = null) {
  const from = since ?? (await pageNow(b.page));
  const deadline = Date.now() + ms;
  for (;;) {
    await sleep(250);
    const samples = await watchSince(b.page, from);
    const changed = samples.find(
      (sample) => sample[W.phase] === FIGHTING && frozenSample[W.phase] === FIGHTING && (sample[W.fishX] !== frozenSample[W.fishX] || sample[W.fishZ] !== frozenSample[W.fishZ] || sample[W.tension] !== frozenSample[W.tension] || sample[W.lineOut] !== frozenSample[W.lineOut]),
    );
    if (changed) return { ok: true, afterMs: Math.round(changed[W.t] - from), phase: changed[W.phase] };
    const ended = await b.page.evaluate((id, t) => window.__wire.results.some((r) => r.playerId === id && r.t >= t), idA, from);
    if (ended) return { ok: true, afterMs: null, phase: 0, note: 'fight ended with a result' };
    if (Date.now() > deadline) return { ok: false, samples: samples.length };
  }
}

const shotOf = (page, name) => page.screenshot({ type: 'png', path: `${outDir}/${name}.png` }).then(() => `${outDir}/${name}.png`);

// ---------------------------------------------------------------- run
// One Chrome process per player unless --one-browser: with SwiftShader all WebGL of a Chrome runs
// in its single GPU process, so two pages in one Chrome render one after the other. Each player
// still has its own browser context (cookie jar). A only plays, so it gets a small viewport
// (--viewport-a=WxH, default 800x450); B is photographed and keeps 1280x720.
const oneBrowser = args.includes('--one-browser');
const [viewAW, viewAH] = option('viewport-a', '800x450').split('x').map(Number);
const launch = () =>
  puppeteer.launch({
    executablePath: chromePath,
    headless: !useGpu,
    args: useGpu ? ['--window-size=1280,800', '--mute-audio'] : ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--window-size=1280,720', '--mute-audio'],
    defaultViewport: { width: 1280, height: 720 },
  });
const browser = await launch();
const browserA = oneBrowser ? browser : await launch();
const machine = { cpu: os.cpus()[0]?.model, cores: os.cpus().length, memoryGb: +(os.totalmem() / 2 ** 30).toFixed(1), platform: `${os.platform()} ${os.release()}`, chrome: await browser.version(), rendering: useGpu ? 'headed Chrome, hardware GPU' : 'headless Chrome, SwiftShader (software WebGL)' };
log('machine', JSON.stringify(machine));
machine.loadAverage = os.loadavg().map((v) => +v.toFixed(1));
machine.browsers = oneBrowser ? 'one Chrome, two contexts' : 'one Chrome per player';
machine.viewports = { A: `${viewAW}x${viewAH}`, B: '1280x720' };
const summary = { machine, options: { url, offlineS, hiddenS, maxCasts, skip: [...skip], session }, casts: [], fps: {} };
let a = null;
let b = null;
try {
  a = await openPlayer(browserA, USER_A, 'A', { width: viewAW, height: viewAH });
  b = await openPlayer(browser, USER_B, 'B', { width: 1280, height: 720 });
  check('Hai người chơi vào phòng bằng cookie', pass(a.joined && b.joined), 'ensureLoggedIn (fetch trong page) rồi mở game; chờ net.state.kind === "joined"', { A: a.joined, B: b.joined, rejectedA: a.rejected, rejectedB: b.rejected, displayNameA: a.login.user.displayName, displayNameB: b.login.user.displayName });
  if (!a.joined || !b.joined) throw new Error(`both players must be in the session to go on${a.rejected || b.rejected ? ` (server rejected the join: A ${a.rejected ?? '-'}, B ${b.rejected ?? '-'})` : ''}`);
  await sleep(2500);

  const idA = (await look(a.page)).wire.selfId;
  const idB = (await look(b.page)).wire.selfId;
  await b.page.evaluate((id, needle) => {
    window.__wire.watchId = id;
    window.__textSeen.needle = needle;
  }, idA, USER_A);
  const seen = await b.page.evaluate((ida) => ({ aInB: !!window.__wire.players[ida], count: Object.keys(window.__wire.players).length }), idA);
  const seenByA = await a.page.evaluate((idb) => !!window.__wire.players[idb], idB);
  check('Mỗi người thấy người kia trong snapshot', pass(seen.aInB && seenByA), 'đọc WorldSnapshot trên dây ở cả hai trang', { idA, idB, aInB: seen.aInB, bInA: seenByA, playersInB: seen.count });

  // B walks to a spot on the bank a few metres behind and beside A, and looks at the lake.
  const selfA = (await look(a.page)).wire.self;
  const walked = await walkTo(b.page, [selfA.x + 2.5, selfA.z - 3]);
  await turnCamera(b.page, 0);
  await sleep(1500);
  summary.bPosition = walked;
  const fpsIdle = await (async () => {
    const s0 = await look(b.page);
    await sleep(8000);
    const s1 = await look(b.page);
    return { fps: +(((s1.wire.frames - s0.wire.frames) * 1000) / (s1.now - s0.now)).toFixed(1), othersInSnapshot: s1.wire.players - 1, seconds: 8 };
  })();
  summary.fps.idle = fpsIdle;
  log(`B FPS with A standing still: ${fpsIdle.fps} (${fpsIdle.othersInSnapshot} other players in B's snapshot)`);

  const onScreen = await b.page.evaluate((x, z) => window.__ufjDebug.project?.(x, 1.0, z) ?? null, selfA.x, selfA.z);
  const remoteIdle = await readClientV2(b.page);
  const aDrawn = remoteIdle.remotePlayers?.find((entry) => entry.playerId === idA) ?? null;
  const idleShot = await shotOf(b.page, 'b-sees-a-idle');
  if (remoteIdle.remotePlayers === null) {
    check('B vẽ nhân vật của A', 'CHƯA KIỂM CHỨNG ĐƯỢC', 'adapter readClientV2 (scripts/lib/client-adapter.mjs) + ảnh', { screenshot: idleShot, aOnBScreen: onScreen }, 'client chưa có hook liệt kê người chơi khác; xem ảnh bằng mắt');
  } else {
    const inView = onScreen && onScreen.x >= 0 && onScreen.x <= 1280 && onScreen.y >= 0 && onScreen.y <= 720;
    const nearServer = aDrawn ? Math.hypot(aDrawn.x - selfA.x, aDrawn.z - selfA.z) : null;
    check('B vẽ nhân vật của A', pass(!!aDrawn && nearServer < 0.5 && inView), `adapter ${remoteIdle.remoteSource} + project() + ảnh`, { drawn: aDrawn, serverPosA: [selfA.x, selfA.z], drawnVsServerM: nearServer, aOnBScreen: onScreen, screenshot: idleShot });
    check('B thấy tên hiển thị của A, không thấy tên đăng nhập', pass(!!aDrawn && aDrawn.name === NAME_A), 'adapter: tên trên bảng tên', { name: aDrawn?.name, expected: NAME_A });
  }

  // B records, every 50 ms, the lake notices and A's fish-in-hand and overhead line, with B's clock.
  await startClientRecorder(b.page, idA);
  // A reload of B wipes what was armed in the page: arm it again (the reload itself is reported by the tests it spoils).
  b.page.on('load', () => {
    log('B page loaded again');
    b.page
      .evaluate((id, needle) => {
        window.__wire.watchId = id;
        window.__textSeen.needle = needle;
      }, idA, USER_A)
      .then(() => startClientRecorder(b.page, idA))
      .catch(() => {});
  });
  a.page.on('load', () => log('A page loaded again'));
  const tickRate = (await a.page.evaluate(() => window.__wire.tickRate)) || 30;
  const angler = makeAngler(a.page);
  const done = { retrieved: false, offline: skip.has('offline'), hidden: skip.has('hidden'), landed: false };
  let nonLandedSeen = null;
  const isNoticeOfA = (text) => text.includes(NAME_A) && /kg/.test(text);
  /** The first FishingResult of A that reached B at or after B time `tB`. */
  const resultOfASince = (tB) => b.page.evaluate((id, t) => window.__wire.results.find((r) => r.playerId === id && r.t >= t) ?? null, idA, tB);
  /** Is A fighting, by the server (A's wire) and by A's client? */
  const aFighting = async () => {
    const s = await look(a.page);
    return s.wire.fishing?.phase === FIGHTING && s.phase === FIGHTING && s.status === 'fishing';
  };
  /** Before a disruption: stop reeling for a moment, then confirm the fight is still on. */
  const prepare = async (what) => {
    const rested = await angler.fight(REST_BEFORE_MS, { reel: false });
    const ok = !rested.over && (await aFighting());
    if (!ok) log(`${what}: the fight ended before it could start; it will be done on a later fight`);
    return ok;
  };
  /** Waits until B's clock passes `tB`. */
  const untilB = async (tB) => {
    for (;;) {
      const now = await pageNow(b.page);
      if (now >= tB) return;
      await sleep(Math.min(1000, tB - now));
    }
  };
  /** No notice about A in B's record from tB to tB + ms. */
  const noNoticeAfter = async (tB, ms) => {
    await untilB(tB + ms);
    const record = await readClientRecord(b.page);
    if (record.entries === null) return null;
    const shown = intervalsOf(record, (e) => Array.isArray(e.notices) && e.notices.some(isNoticeOfA)).filter((iv) => (iv.to ?? record.now) >= tB && iv.from <= tB + ms);
    return { ok: shown.length === 0, shown, samples: record.samples };
  };

  for (let castNo = 1; castNo <= maxCasts; castNo++) {
    if (done.retrieved && done.offline && done.hidden && done.landed) break;
    const cast = { n: castNo };
    summary.casts.push(cast);
    await sleep(1500);
    const pre = await look(a.page);
    if (pre.net !== 'joined') {
      log(`A is not joined (${pre.net}); stopping`);
      break;
    }
    if (pre.status !== 'idle') await a.page.waitForFunction(() => window.__ufjDebug.game().fishing.status === 'idle', { timeout: 30000 }).catch(() => {});
    log(`=== cast ${castNo}${done.retrieved ? '' : ' (reel straight in)'}`);
    const waiting = await angler.cast();
    if (!waiting) {
      cast.outcome = 'cast failed';
      continue;
    }
    await sleep(1500);

    if (!done.retrieved) {
      // ---- B sees A's line and float; A reels in; B gets no notice.
      const rv = await readClientV2(b.page);
      const entry = rv.remotePlayers?.find((e) => e.playerId === idA) ?? null;
      const wireB = await b.page.evaluate((id) => window.__wire.players[id]?.fishing ?? null, idA);
      const waitShot = await shotOf(b.page, 'b-sees-a-waiting');
      check('B nhận FishingState của A (phao trên mặt nước)', pass(wireB?.phase === 2 || wireB?.phase === 3), 'WorldSnapshot trên dây của B', { phase: wireB?.phase, float: wireB ? [wireB.floatX, wireB.floatZ] : null });
      if (rv.remotePlayers === null) check('B vẽ dây và phao của A', 'CHƯA KIỂM CHỨNG ĐƯỢC', 'adapter + ảnh', { screenshot: waitShot }, 'client chưa có hook; xem ảnh bằng mắt');
      else check('B vẽ dây và phao của A', pass(!!entry && entry.lineVisible === true && entry.floatVisible === true), `adapter ${rv.remoteSource} + ảnh`, { entry, screenshot: waitShot });
      const tB = await pageNow(b.page);
      await a.page.keyboard.press('KeyR');
      await a.page.waitForFunction(() => window.__ufjDebug.game().fishing.status === 'idle', { timeout: 15000 }).catch(() => {});
      // B's page handles frames on its main thread; at a low frame rate the result reaches its tap late.
      await b.page.waitForFunction((id, t) => window.__wire.results.some((r) => r.playerId === id && r.t >= t), { timeout: 6000, polling: 100 }, idA, tB).catch(() => {});
      const resultsB = await b.page.evaluate((id, t) => window.__wire.results.filter((r) => r.playerId === id && r.t >= t), idA, tB);
      cast.outcome = resultsB.map((r) => OUTCOME[r.outcome]).join(',');
      // On a slow machine the bite can run out before KeyR reaches the server: the cast then ends
      // BAIT_STOLEN (or another non-LANDED outcome), which must carry no species or weight either.
      const retrieved = resultsB.find((r) => r.outcome === 7) ?? resultsB.find((r) => r.outcome !== 1) ?? null;
      check(
        'B không nhận loài/cân nặng khi A thu dây (RETRIEVED)',
        retrieved ? pass(retrieved.speciesId === '' && retrieved.weightG === 0) : 'KHÔNG ĐẠT',
        'FishingResult trên dây của B',
        { results: resultsB },
        retrieved && retrieved.outcome !== 7 ? `lần ném kết thúc ${OUTCOME[retrieved.outcome]} trước khi lệnh thu dây tới server; kiểm trên kết quả đó` : '',
      );
      const quiet = retrieved ? await noNoticeAfter(retrieved.t, 3000) : null;
      if (quiet === null) check('Không có thông báo hồ khi kết quả khác LANDED', retrieved ? 'CHƯA KIỂM CHỨNG ĐƯỢC' : 'KHÔNG ĐẠT', 'bộ ghi trong trang B', { retrieved: !!retrieved }, retrieved ? 'client không cho đọc dòng thông báo' : 'B không nhận được FishingResult nào khác LANDED');
      else check('Không có thông báo hồ khi kết quả khác LANDED', pass(quiet.ok), `bộ ghi trong trang B (50 ms), 3 s sau khi FishingResult ${OUTCOME[retrieved.outcome]} tới B`, quiet);
      done.retrieved = true;
      continue;
    }

    // ---- bite, strike, fight with the disruptions that are still to do
    const struck = await angler.strike();
    if (struck.phase !== FIGHTING) {
      await sleep(1500);
      const end = await look(a.page);
      cast.outcome = end.result ? OUTCOME[end.result.outcome] : 'no fight';
      log(`cast ended without a fight: ${cast.outcome}`);
      continue;
    }
    log('A hooked a fish');
    // B's clock at the start of the fight: the result may come during any step below.
    const tFightB = await pageNow(b.page);
    const fightFpsStart = await look(b.page);
    let fought = await angler.fight(1500, { reel: false });
    if (!cast.fightChecked && !fought.over && (await aFighting())) {
      const fightShot = await shotOf(b.page, `b-sees-a-fight-${castNo}`);
      const rv = await readClientV2(b.page);
      // B draws A ~3 ticks late (interpolation): the fight must still be on at A after the read.
      const fightingAfter = (await aFighting()) && (await b.page.evaluate((id) => window.__wire.players[id]?.fishing?.phase ?? 0, idA)) === FIGHTING;
      const entry = rv.remotePlayers?.find((e) => e.playerId === idA) ?? null;
      if (rv.remotePlayers === null) check('B vẽ A đang kéo cá (dây căng, cần cong)', 'CHƯA KIỂM CHỨNG ĐƯỢC', 'adapter + ảnh', { screenshot: fightShot }, 'client chưa có hook; xem ảnh bằng mắt');
      else if (!fightingAfter) log('fight drawing check skipped: the fight ended around the read; tried again on a later fight');
      else if (!report.some((item) => item.name === 'B vẽ A đang kéo cá (dây căng, cần cong)')) check('B vẽ A đang kéo cá (dây căng, cần cong)', pass(!!entry && entry.phase === FIGHTING && entry.lineVisible === true), `adapter ${rv.remoteSource} + ảnh`, { entry, screenshot: fightShot });
      if (fightingAfter || rv.remotePlayers === null) cast.fightChecked = true;
    }

    // ---- A's network goes silent
    if (!fought.over && !done.offline && (await prepare('offline'))) {
      // The server must hold A's newest PlayerMove before the network goes (it acknowledges with last_input_seq).
      const seqAtOff = await a.page.evaluate(() => window.__wire.lastMoveSeq);
      const acked = await a.page.waitForFunction((n) => (window.__wire.self?.lastInputSeq ?? 0) >= n, { timeout: 3000, polling: 100 }, seqAtOff).then(() => true, () => false);
      // In A's page: a 200 ms timer that logs the connection state on every change and counts its own runs (timer health).
      await a.page.evaluate(() => {
        if (window.__netRec) clearInterval(window.__netRec.timer);
        const rec = { log: [], ticks: 0, last: '', timer: 0 };
        rec.timer = setInterval(() => {
          rec.ticks++;
          let kind;
          try {
            kind = window.__ufjDebug?.game?.()?.net?.state?.kind ?? 'none';
          } catch {
            kind = 'error';
          }
          if (kind !== rec.last) {
            rec.last = kind;
            rec.log.push([performance.now(), kind]);
          }
        }, 200);
        window.__netRec = rec;
      });
      log(`A goes offline for ${offlineS} s (server acknowledged move ${seqAtOff}: ${acked})`);
      const welcomesBefore = await a.page.evaluate(() => window.__wire.welcomes.length);
      const resultsBefore = await a.page.evaluate(() => window.__wire.results.length);
      const wallOff = Date.now();
      const offA = await look(a.page);
      const offAtB = await pageNow(b.page);
      const offTick = offA.wire.tick;
      await a.page.setOfflineMode(true);
      await sleep(offlineS * 1000);
      const onAtB = await pageNow(b.page);
      const atOn = await a.page.evaluate(() => ({ rec: window.__netRec ? { ticks: window.__netRec.ticks, log: window.__netRec.log } : null, frames: window.__wire.frames, now: performance.now(), loadedAt: window.__wire.loadedAt }));
      await a.page.setOfflineMode(false);
      const back = await a.page
        .waitForFunction((n) => window.__wire.welcomes.length > n && window.__ufjDebug.game().net.state.kind === 'joined', { timeout: (session.lostAfterS + session.reconnectGraceS + 5) * 1000, polling: 200 }, welcomesBefore)
        .then(() => true, () => false);
      await sleep(600);
      const reloads = { A: a.loads.filter((t) => t >= wallOff).map((t) => t - wallOff), B: b.loads.filter((t) => t >= wallOff).map((t) => t - wallOff), vite: [...a.vite, ...b.vite].filter((line) => line.t >= wallOff) };
      const early = await resultOfASince(offAtB - 200);
      if (reloads.A.length > 0 || reloads.B.length > 0) {
        done.offline = true;
        check('Mất mạng giữa fight (phép thử)', 'CHƯA KIỂM CHỨNG ĐƯỢC', 'sự kiện load của page A/B trong lúc thử', { msAfterOfflineReloadA: reloads.A, msAfterOfflineReloadB: reloads.B, viteConsole: reloads.vite }, 'một trang tự tải lại giữa phép thử; số liệu trên dây bị xóa, không kết luận được');
      } else if (early && early.tick < offTick + tickRate * (session.presentLeaseS + 0.5)) {
        // A result decided before the lease ran out (judged by server tick; B's arrival time lags at a low frame rate).
        log(`offline: A's fight ended (${OUTCOME[early.outcome]}) just as the network went; the test is repeated on a later fight`);
        cast.offlineRace = early;
      } else {
        done.offline = true;
        const expectedTicks = (offlineS * 1000) / 200;
        const timerShare = atOn.rec ? +(atOn.rec.ticks / expectedTicks).toFixed(2) : null;
        const fpsA = +(((atOn.frames - offA.wire.frames) * 1000) / (atOn.now - offA.now)).toFixed(2);
        const lostAt = atOn.rec?.log.find(([t, kind]) => t >= offA.now && kind !== 'joined') ?? null;
        const timersOk = timerShare !== null && timerShare >= 0.5;
        const health = { timerRunsOf200ms: atOn.rec?.ticks ?? null, expected: expectedTicks, timerShare, fpsA, netLog: atOn.rec?.log.map(([t, kind]) => [Math.round(t - offA.now), kind]) ?? null, serverAckedLastMove: acked };
        let detectVerdict;
        if (!acked) detectVerdict = 'CHƯA KIỂM CHỨNG ĐƯỢC';
        else if (lostAt) detectVerdict = 'ĐẠT';
        else detectVerdict = timersOk ? 'KHÔNG ĐẠT' : 'CHƯA KIỂM CHỨNG ĐƯỢC';
        check(
          'Mất mạng giữa fight: client phát hiện mất kết nối',
          detectVerdict,
          `net.state.kind đọc mỗi 200 ms trong page A suốt ${offlineS} s offline (snapshotTimeoutMs 5 s)`,
          { msAfterOffline: lostAt ? Math.round(lostAt[0] - offA.now) : null, state: lostAt?.[1] ?? null, ...health },
          !acked ? 'server chưa xác nhận PlayerMove cuối trước khi mất mạng' : !lostAt && !timersOk ? 'timer của trang A chạy dưới 50 % số lần mong đợi (máy quá tải): không phân biệt được lỗi client với timer bị bỏ đói' : '',
        );
        const clientSide = detectVerdict === 'ĐẠT' ? null : 'CHƯA KIỂM CHỨNG ĐƯỢC';
        const aWire = await a.page.evaluate((nw, nr) => ({ welcomes: window.__wire.welcomes.slice(nw), results: window.__wire.results.slice(nr), closes: window.__wire.closes, fishing: window.__wire.fishing }), welcomesBefore, resultsBefore);
        const aView = await look(a.page);
        check('Mất mạng giữa fight: tự kết nối lại trong thời gian giữ chỗ, Welcome.resumed', clientSide ?? pass(back && aWire.welcomes.some((w) => w.resumed)), `page.setOfflineMode(true) ${offlineS} s rồi false; đọc Welcome trên dây của A`, { reconnected: back, welcomes: aWire.welcomes, closes: aWire.closes.slice(-3) }, clientSide ? 'phụ thuộc vào việc client phát hiện mất kết nối (xem kiểm trên)' : '');
        check('Mất mạng giữa fight: không ABANDONED, trận vẫn FIGHTING sau khi vào lại', clientSide ?? pass(back && !aWire.results.some((r) => r.playerId === idA) && aWire.fishing?.phase === FIGHTING && aView.phase === FIGHTING), 'FishingResult và FishingState trên dây của A; trạng thái client của A', { resultsDuringGap: aWire.results, wirePhase: aWire.fishing?.phase, clientPhase: aView.phase, clientStatus: aView.status });
        const frozen = frozenIn(await b.page.evaluate((from, to) => window.__wire.watch.filter((s) => s[0] >= from && s[0] <= to), offAtB + (session.presentLeaseS + 1) * 1000, onAtB));
        check('Mất mạng giữa fight: B thấy trận của A đóng băng', pass(frozen.ok), `mẫu FishingState của A trong snapshot của B, từ ${session.presentLeaseS + 1} s sau khi mất mạng tới lúc có mạng lại`, frozen, 'phaseTicks chỉ để tham khảo');
        const awaySamples = await b.page.evaluate((from, to) => window.__wire.watch.filter((s) => s[0] >= from && s[0] <= to).map((s) => s[11]), offAtB + (session.awayAfterS + 1) * 1000, onAtB);
        check('Mất mạng: B thấy A "away" và chỗ của A vẫn giữ', pass(awaySamples.length > 0 && awaySamples.every(Boolean)), `cờ away (PlayerState field 8) từ ${session.awayAfterS + 1} s sau khi mất mạng`, { samples: awaySamples.length, away: awaySamples.filter(Boolean).length });
        if (back) {
          const lastFrozen = (await b.page.evaluate((to) => window.__wire.watch.filter((s) => s[0] <= to).slice(-1)[0], onAtB)) ?? null;
          const again = lastFrozen ? await runsAgain(b, lastFrozen, idA, 6000) : { ok: false, why: 'no sample' };
          check('Mất mạng: trận chạy tiếp sau khi vào lại', pass(again.ok), 'B thấy trận vẫn FIGHTING với cá/lực căng/dây khác lúc đóng băng, hoặc kết quả tới sau khi vào lại', { ...again, frozenPhase: lastFrozen?.[W.phase] });
        }
      }
      fought = { s: await look(a.page), over: !(await aFighting()) };
    }

    // ---- A's tab is hidden
    if (!fought.over && !done.hidden && (await prepare('hidden'))) {
      // Reeling when the tab goes away: the client must let go by itself. Space is held until A's
      // wire shows ReelInput(reeling=true) (at a low frame rate a short press may never register).
      const eventsAtPress = await a.page.evaluate(() => window.__wire.events.length);
      await angler.holdSpace(true);
      const reelOn = await a.page
        .waitForFunction((n) => window.__wire.events.slice(n).some((e) => e.kind === 'send:reel' && e.reeling), { timeout: 5000, polling: 50 }, eventsAtPress)
        .then(() => true, () => false);
      const stillOn = await aFighting();
      const { windowId } = await a.cdp.send('Browser.getWindowForTarget');
      const before = await look(a.page);
      const eventsBefore = await a.page.evaluate(() => window.__wire.events.length);
      const wallHide = Date.now();
      const hideAtB = await pageNow(b.page);
      const hideTick = before.wire.tick;
      if (!stillOn) {
        await angler.holdSpace(false);
        log('hidden: the fight ended while the reel was pressed; the test is repeated on a later fight');
      } else {
        await a.cdp.send('Browser.setWindowBounds', { windowId, bounds: { windowState: 'minimized' } });
        await sleep(1500);
        const hidden1 = await look(a.page);
        const bWhile = await look(b.page);
        const method = { aVisibility: hidden1.visibility, aFramesIn1500ms: hidden1.wire.frames - before.wire.frames, bVisibility: bWhile.visibility, reelConfirmedBeforeHide: reelOn };
        log(`A hidden: ${JSON.stringify(method)}`);
        const valid = hidden1.visibility === 'hidden' && method.aFramesIn1500ms <= 2 && bWhile.visibility === 'visible';
        await sleep(Math.max(0, hiddenS * 1000 - 1500));
        const hidden2 = await look(a.page);
        const showAtB = await pageNow(b.page);
        await a.cdp.send('Browser.setWindowBounds', { windowId, bounds: { windowState: 'normal' } });
        await a.page.bringToFront();
        await angler.holdSpace(false);
        await sleep(800);
        const early = await resultOfASince(hideAtB - 200);
        const reloads = { A: a.loads.filter((t) => t >= wallHide).map((t) => t - wallHide), B: b.loads.filter((t) => t >= wallHide).map((t) => t - wallHide), vite: [...a.vite, ...b.vite].filter((line) => line.t >= wallHide) };
        if (reloads.A.length > 0 || reloads.B.length > 0) {
          done.hidden = true;
          check('Ẩn tab giữa fight (phép thử)', 'CHƯA KIỂM CHỨNG ĐƯỢC', 'sự kiện load của page A/B trong lúc thử', { msAfterHideReloadA: reloads.A, msAfterHideReloadB: reloads.B, viteConsole: reloads.vite }, 'một trang tự tải lại giữa phép thử; số liệu trên dây bị xóa, không kết luận được');
        } else if (!valid) {
          check('Ẩn tab giữa fight (phép thử)', 'CHƯA KIỂM CHỨNG ĐƯỢC', 'CDP Browser.setWindowBounds minimized', method, 'tab A không thật sự ẩn hoặc B cũng bị ẩn; không kết luận được');
          done.hidden = true;
        } else if (early && early.tick < hideTick + tickRate * (session.presentLeaseS + 0.5)) {
          log(`hidden: A's fight ended (${OUTCOME[early.outcome]}) just as the tab was hidden; the test is repeated on a later fight`);
          cast.hiddenRace = early;
        } else {
          done.hidden = true;
          const sends = await a.page.evaluate((n) => window.__wire.events.slice(n).filter((e) => e.kind === 'send:reel'), eventsBefore);
          const firstReel = sends[0] ?? null;
          check(
            'Ẩn tab: client gửi ReelInput(false) ngay',
            reelOn ? pass(!!firstReel && firstReel.reeling === false && firstReel.t - before.now < 1000) : 'CHƯA KIỂM CHỨNG ĐƯỢC',
            'ReelInput trên dây của A sau khi ẩn, khi dây đã xác nhận ReelInput(true) trước đó',
            { reelConfirmedBeforeHide: reelOn, firstReelAfterHide: firstReel && { reeling: firstReel.reeling, msAfterHide: Math.round(firstReel.t - before.now) } },
            reelOn ? '' : 'trong 5 s giữ Space, client không gửi ReelInput(true) (máy quá tải); không có gì để nhả',
          );
          const pings = (hidden2.wire.sentTotals.ping ?? 0) - (hidden1.wire.sentTotals.ping ?? 0);
          const moves = (hidden2.wire.sentTotals.move ?? 0) - (hidden1.wire.sentTotals.move ?? 0);
          check('Ẩn tab: Ping vẫn chạy, không có PlayerMove', pass(pings >= (hiddenS - 2) * 0.5 && moves === 0), `đếm message gửi đi trong ${hiddenS - 1.5} s ẩn`, { pings, moves, rafFrames: hidden2.wire.frames - hidden1.wire.frames });
          const frozen = frozenIn(await b.page.evaluate((from, to) => window.__wire.watch.filter((s) => s[0] >= from && s[0] <= to), hideAtB + (session.presentLeaseS + 1) * 1000, showAtB));
          check(`Ẩn tab ${hiddenS} s giữa fight: B thấy trận của A đóng băng`, pass(frozen.ok), 'mẫu FishingState của A trong snapshot của B', frozen);
          const awaySamples = await b.page.evaluate((from, to) => window.__wire.watch.filter((s) => s[0] >= from && s[0] <= to).map((s) => s[11]), hideAtB + (session.awayAfterS + 1) * 1000, showAtB);
          check('Ẩn tab: B thấy A "away"', pass(awaySamples.length > 0 && awaySamples.every(Boolean)), 'cờ away trên dây của B', { samples: awaySamples.length, away: awaySamples.filter(Boolean).length });
          const aBack = await look(a.page);
          const duringHide = await b.page.evaluate((id, from, to) => window.__wire.results.filter((r) => r.playerId === id && r.t >= from && r.t <= to), idA, hideAtB, showAtB);
          // A fight that ends in the first ticks after the tab shows again (slack already near the
          // species' hookHoldS when it froze) leaves nothing to compare: not a failure, not a pass.
          const afterShow = await b.page.evaluate((id, from) => window.__wire.results.filter((r) => r.playerId === id && r.t > from), idA, showAtB);
          check(
            'Ẩn tab: hiện lại vẫn đúng trận đó',
            duringHide.length > 0 ? 'KHÔNG ĐẠT' : afterShow.length > 0 && aBack.phase !== FIGHTING ? 'CHƯA KIỂM CHỨNG ĐƯỢC' : pass(aBack.phase === FIGHTING && aBack.wire.fishing?.phase === FIGHTING && aBack.visibility === 'visible'),
            'không có FishingResult của A trong lúc ẩn; A vẫn FIGHTING (dây và client)',
            { resultsWhileHidden: duringHide, resultsAfterShow: afterShow, clientPhase: aBack.phase, wirePhase: aBack.wire.fishing?.phase, visibility: aBack.visibility },
            afterShow.length > 0 && aBack.phase !== FIGHTING ? 'trận đã kết thúc ngay sau khi hiện lại, trước lúc đọc trạng thái client' : '',
          );
          const lastFrozen = (await b.page.evaluate((to) => window.__wire.watch.filter((s) => s[0] <= to).slice(-1)[0], showAtB)) ?? null;
          const again = lastFrozen ? await runsAgain(b, lastFrozen, idA, 6000, showAtB) : { ok: false };
          check('Ẩn tab: trận chạy tiếp khi hiện lại', pass(again.ok), 'B thấy trận vẫn FIGHTING với cá/lực căng/dây khác lúc đóng băng, hoặc kết quả tới sau khi hiện lại', { ...again, frozenPhase: lastFrozen?.[W.phase] });
          const awayAfter = await b.page.evaluate((id) => window.__wire.players[id]?.state?.away ?? null, idA);
          check('Ẩn tab: hết "away" khi hiện lại', pass(awayAfter === false), 'cờ away trên dây của B sau khi hiện lại', { away: awayAfter });
        }
      }
      fought = { s: await look(a.page), over: !(await aFighting()) };
    }

    // ---- finish the fight
    if (!fought.over) fought = await angler.fight(240000);
    await angler.holdSpace(false);
    // The fish is in A's hand on B's screen for about LANDED_SHOW_S: take the picture at once.
    const landedShot = await shotOf(b.page, `b-after-fight-${castNo}`);
    const fightFpsEnd = await look(b.page);
    const fightFps = { fps: +(((fightFpsEnd.wire.frames - fightFpsStart.wire.frames) * 1000) / (fightFpsEnd.now - fightFpsStart.now)).toFixed(1), seconds: +((fightFpsEnd.now - fightFpsStart.now) / 1000).toFixed(1), othersInSnapshot: fightFpsEnd.wire.players - 1, note: 'includes the offline/hidden windows if they ran in this fight' };
    (summary.fps.duringFight ??= []).push(fightFps);
    await b.page.waitForFunction((id, t) => window.__wire.results.some((r) => r.playerId === id && r.t >= t), { timeout: 6000, polling: 100 }, idA, tFightB).catch(() => {});
    const result = await resultOfASince(tFightB);
    cast.outcome = result ? OUTCOME[result.outcome] : 'no result';
    cast.species = result?.speciesId;
    cast.weightG = result?.weightG;
    cast.resultTick = result?.tick;
    log(`fight over: ${cast.outcome} ${cast.species ?? ''} ${cast.weightG ?? ''} g (tick ${result?.tick})`);

    if (result?.outcome === 1 && !done.landed) {
      // ---- landed: graded against the moment the result reached B, from B's record
      const resultsA = await a.page.evaluate((id) => window.__wire.results.filter((r) => r.playerId === id && r.outcome === 1).slice(-1)[0] ?? null, idA);
      check('B nhận FishingResult LANDED của A kèm loài và cân nặng', pass(!!resultsA && resultsA.speciesId === result.speciesId && resultsA.weightG === result.weightG && result.speciesId !== '' && result.weightG > 0), 'dây của A và của B', { atA: resultsA, atB: result });
      // Wait until the notice and the fish are gone (or 30 s): at a low frame rate they live longer in wall time.
      await untilB(result.t + (LAKE_NOTICE_S + 1) * 1000);
      let record = await readClientRecord(b.page);
      for (let i = 0; i < 25 && record.entries !== null; i++) {
        const last = record.entries[record.entries.length - 1];
        if (last && !(last.notices ?? []).some(isNoticeOfA) && last.fishHeld !== true) break;
        await sleep(1000);
        record = await readClientRecord(b.page);
      }
      const kg = (result.weightG / 1000).toFixed(1);
      if (record.entries === null) check('B thấy dòng thông báo hồ khi A LANDED', 'CHƯA KIỂM CHỨNG ĐƯỢC', 'bộ ghi trong trang B', { screenshot: landedShot }, 'client không cho đọc dòng thông báo');
      else {
        const rel = (t) => (t === null ? null : Math.round(t - result.t));
        const after = (iv) => (iv.to ?? record.now) >= result.t - 200;
        const noticeIv = intervalsOf(record, (e) => Array.isArray(e.notices) && e.notices.some(isNoticeOfA)).filter(after);
        const noticeText = record.entries.flatMap((e) => e.notices ?? []).find(isNoticeOfA) ?? null;
        const n = noticeIv[0] ?? null;
        const appearMs = n ? rel(n.from) : null;
        const noticeMs = n && n.to !== null ? Math.round(n.to - n.from) : null;
        const noticeGameS = n && n.to !== null ? gameSecondsBetween(record, n.from, n.to) : null;
        check('B thấy dòng thông báo hồ khi A LANDED', pass(!!n && appearMs >= -200 && appearMs <= APPEAR_MS && noticeText.includes(kg)), `bộ ghi trong trang B (50 ms); xuất hiện trong ${APPEAR_MS} ms sau khi FishingResult LANDED tới B, có tên "${NAME_A}" và "${kg} kg"`, { text: noticeText, appearMsAfterResult: appearMs, screenshot: landedShot, recorderSamples: record.samples });
        check(
          `Dòng thông báo tự tắt (sau ~${LAKE_NOTICE_S} s)`,
          pass(noticeGameS !== null && Math.abs(noticeGameS * 1000 - LAKE_NOTICE_S * 1000) <= DURATION_TOL_MS),
          `bộ ghi trong trang B; thời gian hiện tính theo thời gian game của client (mỗi frame tối đa 0,25 s), ${LAKE_NOTICE_S} s ± ${DURATION_TOL_MS} ms`,
          { shownGameS: noticeGameS, shownWallMs: noticeMs, intervalsMsAfterResult: noticeIv.map((iv) => [rel(iv.from), rel(iv.to)]) },
          'thời gian thật dài hơn khi FPS < 4 vì vòng lặp giới hạn mỗi frame 0,25 s (đúng thiết kế)',
        );
        const fishIv = intervalsOf(record, (e) => e.fishHeld === true).filter(after);
        const labelIv = intervalsOf(record, (e) => typeof e.landed === 'string' && e.landed !== '').filter(after);
        const labelText = record.entries.find((e) => typeof e.landed === 'string' && e.landed !== '' && e.t >= result.t - 200)?.landed ?? null;
        const f = fishIv[0] ?? null;
        const l = labelIv[0] ?? null;
        const fishMs = f && f.to !== null ? Math.round(f.to - f.from) : null;
        const fishGameS = f && f.to !== null ? gameSecondsBetween(record, f.from, f.to) : null;
        check(
          'B thấy cá trong tay A và dòng chữ trên đầu',
          pass(!!f && rel(f.from) <= APPEAR_MS && fishGameS !== null && Math.abs(fishGameS * 1000 - LANDED_SHOW_S * 1000) <= DURATION_TOL_MS && !!l && rel(l.from) <= APPEAR_MS && !!labelText && labelText.includes(NAME_A)),
          `bộ ghi trong trang B: rig.fishHeld và nhãn "landed" của A; xuất hiện trong ${APPEAR_MS} ms, cá trong tay ${LANDED_SHOW_S} s ± ${DURATION_TOL_MS} ms thời gian game`,
          { fish: f && { appearMs: rel(f.from), shownGameS: fishGameS, shownWallMs: fishMs }, label: l && { appearMs: rel(l.from), shownMs: l.to === null ? null : Math.round(l.to - l.from), text: labelText }, screenshot: landedShot },
        );
      }
      const fetchCatches = (page) => page.evaluate(async () => {
        const response = await fetch('/api/v1/me/catches?limit=10', { credentials: 'same-origin' });
        return { status: response.status, body: response.status === 200 ? await response.json() : await response.text() };
      });
      let mine = null;
      for (let i = 0; i < 20; i++) {
        mine = await fetchCatches(a.page);
        if (mine.status === 200 && mine.body.some((c) => c.speciesId === result.speciesId && c.weightG === result.weightG && c.caughtAt >= runStartIso)) break;
        await sleep(500);
      }
      const stored = mine?.status === 200 ? mine.body.find((c) => c.speciesId === result.speciesId && c.weightG === result.weightG && c.caughtAt >= runStartIso) : null;
      check('/api/v1/me/catches của A có con cá vừa lên bờ', pass(!!stored), 'fetch trong page A (cookie của A), thử lại tối đa 10 s vì ghi DB là bất đồng bộ', { status: mine?.status, stored, newest: mine?.status === 200 ? mine.body.slice(0, 3) : mine?.body });
      const theirs = await fetchCatches(b.page);
      const leaked = theirs.status === 200 ? theirs.body.filter((c) => c.caughtAt >= runStartIso) : null;
      check('/api/v1/me/catches của B không có cá của A', pass(theirs.status === 200 && leaked.length === 0), 'fetch trong page B', { status: theirs.status, sinceRunStart: leaked });
      done.landed = true;
    } else if (result && result.outcome !== 1 && result.outcome !== 8) {
      nonLandedSeen = result;
      const quiet = await noNoticeAfter(result.t, 2500);
      if (quiet) check(`Không có thông báo hồ khi A ra ${OUTCOME[result.outcome]}`, pass(quiet.ok), 'bộ ghi trong trang B, 2,5 s sau kết quả', quiet);
    } else if (result?.outcome === 8) {
      check('Trận không bị ABANDONED khi người chơi quay lại kịp', 'KHÔNG ĐẠT', 'FishingResult trên dây', { result });
    }
    await sleep(1000);
  }

  // ---------------------------------------------------------------- what could not be done
  if (!done.retrieved) check('B không thấy thông báo khi A thu dây', 'CHƯA KIỂM CHỨNG ĐƯỢC', '', {}, 'không ném được lần nào');
  if (!done.offline) check('Mất mạng giữa fight', 'CHƯA KIỂM CHỨNG ĐƯỢC', '', {}, `không có trận kéo cá đủ dài trong ${maxCasts} lần ném`);
  if (!done.hidden) check('Ẩn tab giữa fight', 'CHƯA KIỂM CHỨNG ĐƯỢC', '', {}, `không có trận kéo cá đủ dài trong ${maxCasts} lần ném`);
  if (!done.landed) check('A kéo được cá lên bờ (thông báo, /me/catches)', 'CHƯA KIỂM CHỨNG ĐƯỢC', '', { casts: summary.casts.map((c) => c.outcome) }, `không có con cá nào lên bờ trong ${maxCasts} lần ném; chạy lại hoặc tăng --max-casts`);
  summary.nonLandedSeen = nonLandedSeen;

  const leaks = await b.page.evaluate(() => window.__textSeen.hits);
  check('Server không gửi tên đăng nhập của A cho B', pass(leaks === 0), `tìm chuỗi "${USER_A}" trong mọi frame server gửi B`, { framesContainingIt: leaks });

  // ---------------------------------------------------------------- frame rate of B
  const fpsAll = [summary.fps.idle, ...(summary.fps.duringFight ?? [])];
  const worst = Math.min(...fpsAll.map((entry) => entry.fps));
  check(
    'FPS phía B khi A chơi',
    fpsMin === null ? 'CHƯA KIỂM CHỨNG ĐƯỢC' : pass(worst >= fpsMin),
    'đếm requestAnimationFrame trong trang B (wire.frames) theo performance.now()',
    { idle: summary.fps.idle, duringFight: summary.fps.duringFight, machine },
    `${fpsMin === null ? 'chỉ đo, không có ngưỡng (--fps-min); ' : ''}${useGpu ? 'GPU thật' : 'SwiftShader trên CPU: không phản ánh FPS trên GPU thật'}; hai trang cùng một Chrome; cổng phase cần 7 người khác (chạy thêm wsprobe song song) — số người khác trong snapshot đã ghi ở trên`,
  );

  // ---------------------------------------------------------------- console errors
  for (const player of [a, b]) {
    const bad = player.errors.filter((text) => !/Failed to load resource/.test(text) && !(player === a && /WebSocket/.test(text)));
    check(`Không có lỗi console ở trang ${player.label}`, pass(bad.length === 0), 'console error + pageerror (bỏ qua lỗi tải tài nguyên, và lỗi WebSocket của A lúc mất mạng)', bad.slice(0, 5));
  }
} catch (error) {
  check('Kịch bản chạy hết', 'KHÔNG ĐẠT', '', String(error?.stack ?? error));
} finally {
  if (b) summary.wireB = await b.page.evaluate(() => ({ results: window.__wire.results, welcomes: window.__wire.welcomes, closes: window.__wire.closes, watchSamples: window.__wire.watch.length })).catch(() => null);
  if (a) summary.wireA = await a.page.evaluate(() => ({ results: window.__wire.results, welcomes: window.__wire.welcomes, closes: window.__wire.closes, sentTotals: window.__wire.sentTotals })).catch(() => null);
  summary.report = report;
  fs.writeFileSync(`${outDir}/two-players.json`, JSON.stringify(summary, null, 2));
  await browser.close();
  if (browserA !== browser) await browserA.close();
}

console.log('\n==== two-players: kết quả');
for (const item of report) {
  console.log(`${item.name}: ${item.verdict}`);
  if (item.how) console.log(`  Cách kiểm tra: ${item.how}`);
  console.log(`  Bằng chứng: ${typeof item.evidence === 'string' ? item.evidence : JSON.stringify(item.evidence)}`);
  if (item.note) console.log(`  Ghi chú: ${item.note}`);
}
const failed = report.filter((item) => item.verdict === 'KHÔNG ĐẠT').length;
const unverified = report.filter((item) => item.verdict === 'CHƯA KIỂM CHỨNG ĐƯỢC').length;
console.log(`\n${report.length} kiểm tra: ${report.length - failed - unverified} ĐẠT, ${failed} KHÔNG ĐẠT, ${unverified} CHƯA KIỂM CHỨNG ĐƯỢC. Chi tiết: ${outDir}/two-players.json`);
process.exit(failed > 0 ? 1 : unverified > 0 ? 2 : 0);
