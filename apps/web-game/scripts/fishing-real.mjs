// Development tool: plays full fishing cycles in a real browser against the REAL game
// server, through the real input path (pointer, wheel and key events), and records
// what went over the wire. Usage (dev server and Go server running):
//   node scripts/fishing-real.mjs <output-dir> [--plan=land,photo,early,idle,maxdrag,walkcast,bottom,...] [--url=http://localhost:5173/] [--account=real01]
// Plan step "bottom" (Phase 6): presses B to choose bottom fishing, casts, photographs the rod
// tip inset with the "waiting on the bottom" framing and in first person, strikes when the drawn
// rod tip is pulled down (what a player watching the tip sees), then fights as "land" does.
// Plan step "wait-surface" (Phase 6, the snakehead, docs/content/species/snakehead.md v2 section 2):
// a player who knows the plunge. A watcher inside the page reads the drawn float every frame: when
// it is dragged under the plunge cue depth (fishing.json methods.float.plungeCueDepthM) it does NOT
// strike; it waits for the client's 'surface' cue (the float back above surfaceCueM) and strikes
// --surface-delay ms later (default 250, inside the 1.4 s window). Pictures: the float under water
// and the float back up (inset and main view are in the same picture). A bite that never goes deep
// (another species) is struck as a player would: lying flat, or under 7 cm for 0.35 s.
// Plan step "plunge-early": the same watcher, but it strikes the moment the float goes under the
// plunge cue depth, to see the early-strike note of the snakehead (MISS_EARLY, missed_species_id).
// Phase 4: logs in first (scripts/lib/account.mjs; the account is created on first use).
// Exit code: 2 when a plan step did not show what it is there to show (no fight on "land" or
// "bottom" casts, no plunge on "wait-surface", ...); the list is in summary.json "unchecked".
//
// The player it simulates only reacts to what a player can see: the float pose the
// client renders and the fight state shown in the HUD. The one exception is the plan
// step "early", which strikes the moment the phase turns to BITING, on purpose, to
// produce a miss.
//
// Everything written to the log about the wire comes from the WebSocket frames
// themselves, decoded in the page by a small protobuf reader that knows only field
// numbers of game.proto: it does not go through the client's own decoding.
import fs from 'node:fs';
import fishingData from '@ufj/game-data/fishing' with { type: 'json' };
import zones from '@ufj/game-data/zones' with { type: 'json' };
import puppeteer from 'puppeteer-core';
import { findChrome } from './lib/chrome.mjs';
import { ensureLoggedIn } from './lib/account.mjs';
import { installWireTap } from './lib/wire-tap.mjs';

// The landing bay of the lake (Phase 3 habitats): casts from a spawn point should land in it.
const lake = zones.zones.find((zone) => zone.id === 'freshwater_lake_01');
const bay = lake?.habitats?.regions.find((region) => region.id === 'landing_bay')?.circle ?? null;
const inBay = (x, z) => (bay ? Math.hypot(x - bay.x, z - bay.z) < bay.radiusM : null);

const args = process.argv.slice(2);
const outDir = args.find((arg) => !arg.startsWith('--'));
if (!outDir) throw new Error('usage: node scripts/fishing-real.mjs <output-dir> [--plan=...] [--url=...]');
const option = (name, fallback) => args.find((arg) => arg.startsWith(`--${name}=`))?.slice(name.length + 3) ?? fallback;
const url = option('url', 'http://localhost:5173/');
const plan = option('plan', 'land,photo,early,walkcast,idle,maxdrag,land,maxdrag,land,land').split(',');
// Optional place to fish from (all default to the old behaviour: stay at the spawn point, cast
// straight out with yaw 0, charge for 800 ms on mouse casts and 900 ms on Space casts):
//   --walk=x,z   walk (running) to this point on the bank before the first cast
//   --yaw=rad    camera yaw to cast along (0 faces +z, positive turns towards +x)
//   --hold=ms    how long every non-photo cast is charged
const walkTo = option('walk', null)?.split(',').map(Number) ?? null;
const castYaw = Number(option('yaw', '0'));
const holdMs = option('hold', null) === null ? null : Number(option('hold', null));
// The account to play as; two runs at the same time need two accounts (one seat per account).
const account = option('account', 'real01');
const surfaceDelayMs = Number(option('surface-delay', '250'));
// --size=WxH: a smaller page draws faster on a software renderer (pointer positions assume 1280x720 and scale).
const [viewW, viewH] = option('size', '1280x720').split('x').map(Number);
const px = (x) => Math.round((x * viewW) / 1280);
const py = (y) => Math.round((y * viewH) / 720);
const floatMethod = fishingData.methods?.float ?? {};
const chromePath = findChrome();
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
fs.mkdirSync(outDir, { recursive: true });
const startedAt = Date.now();
const log = (...parts) => console.log(`[${((Date.now() - startedAt) / 1000).toFixed(1).padStart(6)}s]`, ...parts);

const SIGN = ['UNSPECIFIED', 'DIMPLES', 'BUBBLES', 'SWIRL'];
const PHASE = ['idle', 'CASTING', 'WAITING', 'BITING', 'FIGHTING'];
const OUTCOME = ['UNSPECIFIED', 'LANDED', 'LINE_BREAK', 'HOOK_LOST', 'MISS_EARLY', 'MISS_LATE', 'BAIT_STOLEN', 'RETRIEVED', 'ABANDONED'];
const CAUSE = ['-', 'OVERLOAD', 'WORN', 'SPOOL'];
const REJECT = ['UNSPECIFIED', 'ALREADY_FISHING', 'MOVING', 'TARGET_NOT_WATER', 'INVALID_INPUT', 'TOO_SOON', 'METHOD_NOT_ALLOWED', 'BAIT_NOT_ALLOWED'];

const browser = await puppeteer.launch({
  executablePath: chromePath,
  headless: true,
  args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', `--window-size=${viewW},${viewH}`, '--mute-audio'],
  defaultViewport: { width: viewW, height: viewH },
});
const consoleErrors = [];
const summary = { casts: [], checks: {} };
try {
  const page = await browser.newPage();
  page.on('console', (msg) => {
    if (msg.type() === 'error' && !/Failed to load resource/.test(msg.text())) consoleErrors.push(msg.text());
  });
  page.on('pageerror', (error) => consoleErrors.push(`pageerror: ${error.message}`));
  await page.evaluateOnNewDocument(installWireTap);
  // Phase 6: what time of day and weather the client draws, once a second.
  await page.evaluateOnNewDocument(() => {
    window.__skyTrail = [];
    setInterval(() => {
      const sky = window.__ufjDebug?.sky?.();
      if (sky) window.__skyTrail.push({ t: performance.now(), dayFrac: sky.dayFrac, period: sky.period, weather: sky.serverWeather, rain: sky.weather.rainAmount, night: sky.night, hasClock: sky.hasClock, overridden: sky.overridden });
    }, 1000);
  });
  await page.evaluateOnNewDocument(() => {
    localStorage.setItem('ufj.controlsHintDone.2', '1');
    localStorage.setItem('ufj.quality', 'low');
  });
  await ensureLoggedIn(page, url, account);
  await page.goto(url, { waitUntil: 'load' });
  await page.waitForFunction(() => window.__ufjDebug?.game() != null, { timeout: 60000 });

  /** What a player can see, plus the client's own bookkeeping, in one round trip. */
  const look = () =>
    page.evaluate(() => {
      const game = window.__ufjDebug.game();
      const f = game.fishing;
      const text = (id) => {
        const el = document.querySelector(`[data-testid="${id}"]`);
        return el && !el.hidden ? el.textContent : null;
      };
      return {
        net: game.net.state.kind,
        status: f.status,
        phase: f.phase,
        float: f.float,
        fight: f.fight,
        movementLocked: f.movementLocked,
        sent: f.sent,
        floatCues: f.floatCues,
        result: f.result,
        noticeKind: f.noticeKind,
        drawn: f.drawn,
        bottom: f.bottom,
        methodButton: text('fishing-method'),
        player: f.player,
        clientTick: f.serverTick,
        hud: { result: text('fishing-result'), notice: text('fishing-notice'), hint: text('fishing-hint'), prompt: text('fishing-prompt'), drag: text('drag-text'), line: text('line-text') },
        wire: { tick: window.__wire.lastTick, fishing: window.__wire.fishing, self: window.__wire.self, events: window.__wire.events.length, signs: window.__wire.signs.length, lastSign: window.__wire.signs[window.__wire.signs.length - 1] ?? null },
        cameraYaw: game.cameraYaw,
        signsDrawn: game.signs,
        fps: Number(document.querySelector('[data-testid="fps"]')?.textContent) || 0,
      };
    });
  const until = async (what, test, timeoutMs, pollMs = 80) => {
    const deadline = Date.now() + timeoutMs;
    for (;;) {
      const seen = await look();
      if (test(seen)) return seen;
      if (Date.now() > deadline) {
        log(`TIMEOUT waiting for ${what}`, JSON.stringify({ status: seen.status, phase: seen.phase, net: seen.net }));
        return null;
      }
      await sleep(pollMs);
    }
  };
  const shot = async (name) => {
    const started = Date.now();
    await page.screenshot({ type: 'png', path: `${outDir}/${name}.png` });
    return Date.now() - started;
  };
  let printed = 0;
  /** Prints the wire events that arrived since the last call. */
  const flushWire = async () => {
    const events = await page.evaluate((from) => window.__wire.events.slice(from), printed);
    printed += events.length;
    for (const event of events) {
      const at = `page ${(event.t / 1000).toFixed(2)}s`;
      if (event.kind === 'phase') {
        log(`  WIRE tick ${event.tick}: ${PHASE[event.from]} -> ${PHASE[event.to]}`, `phase_ticks ${event.lastPhaseTicks} -> ${event.phaseTicks}`, event.to ? `drag ${event.dragN} reeling ${event.reeling}` : `(last drag ${event.lastDragN}, reeling ${event.lastReeling})`, at);
      } else if (event.kind === 'result') {
        log(`  WIRE after snapshot ${event.afterSnapshotTick}: FishingResult ${OUTCOME[event.outcome]}`, event.speciesId || '-', event.missedSpeciesId ? `missed ${event.missedSpeciesId}` : '', `${event.weightG} g`, `cause ${CAUSE[event.breakCause]}`, `fight_ticks ${event.fightTicks}`, at);
      } else if (event.kind === 'bite') {
        log(`  WIRE after snapshot ${event.afterSnapshotTick}: BiteSignal start_tick ${event.startTick}`, event.extraFields.length ? `EXTRA FIELDS ${event.extraFields}` : '(no other fields)', at);
      } else if (event.kind === 'castRejected') {
        log(`  WIRE after snapshot ${event.afterSnapshotTick}: CastRejected ${REJECT[event.reason]}`, at);
      } else if (event.kind === 'sign') {
        const distance = (value) => (value === null || !Number.isFinite(value) ? '-' : `${value.toFixed(1)} m`);
        log(`  SIGN tick ${event.tick} (after snapshot ${event.afterSnapshotTick}, ${PHASE[event.phase]}): ${SIGN[event.signKind] ?? `kind ${event.signKind}`} intensity ${Number(event.intensity).toFixed(2)} at (${Number(event.x).toFixed(1)}, ${Number(event.z).toFixed(1)}); to player ${distance(event.toPlayerM)}, to float ${distance(event.toFloatM)}`, at);
      } else if (event.kind.startsWith('send:')) {
        const detail = event.kind === 'send:cast' ? `yaw ${event.yaw.toFixed(3)} power ${event.power.toFixed(3)} bait_id "${event.baitId ?? ''}"; ${event.stillMovesBefore} still inputs sent since the last directional one (${event.msSinceDirectionalMove} ms, ${event.ticksSinceDirectionalMove} ticks ago)` : event.kind === 'send:reel' ? `reeling ${event.reeling} drag_steps ${event.dragSteps}` : '';
        log(`  SEND after snapshot ${event.afterSnapshotTick} (${PHASE[event.phaseBefore]}): ${event.kind.slice(5)}`, detail, at);
      } else {
        log(`  WIRE ${JSON.stringify(event)}`);
      }
    }
    return events;
  };

  // Phase 7: a refused join is final for this build (no reconnect loop): stop at once with the reason
  // instead of waiting out the 60 s (already-playing is retried once by the client, so it is waited through).
  const joinState = await page
    .waitForFunction(
      () => {
        const state = window.__ufjDebug.game()?.net.state;
        return state && (state.kind === 'joined' || (state.kind === 'rejected' && state.reason !== 'already-playing')) ? state : null;
      },
      { timeout: 60000, polling: 300 },
    )
    .then((handle) => handle.jsonValue(), () => null);
  if (joinState?.kind === 'rejected') {
    log(`REJECTED: the server refused the join, reason ${joinState.reason}`);
    throw new Error(`the server rejected the join (reason ${joinState.reason})${joinState.reason === 'game-data-mismatch' ? ': the client embeds other game data than the server runs; vite-alt needs UFJ_GAME_DATA_DIR=<the server data directory>' : ''}`);
  }
  const ready = await until('the session', (s) => s.net === 'joined', 5000, 300);
  if (!ready) throw new Error('could not join the real server');
  await page.waitForFunction(() => window.__ufjDebug.game().world.ready, { timeout: 60000 });
  await sleep(1500);
  await flushWire();
  log(`joined; client FPS readout ${ready.fps}`);

  const pressed = { space: false };
  const holdSpace = async (down) => {
    if (down === pressed.space) return;
    pressed.space = down;
    if (down) await page.keyboard.down('Space');
    else await page.keyboard.up('Space');
  };
  const angle = (from, to) => {
    let d = (to - from + Math.PI) % (Math.PI * 2);
    if (d < 0) d += Math.PI * 2;
    return d - Math.PI;
  };

  /** Turns the camera to a yaw with right-button drags, as a player would. */
  const turnCamera = async (target) => {
    for (let i = 0; i < 8; i++) {
      const yaw = (await look()).cameraYaw;
      const pixels = Math.round(angle(yaw, target) / 0.0055);
      if (Math.abs(pixels) < 6) break;
      const step = Math.sign(pixels) * (Math.min(500, Math.abs(pixels)) + 8);
      await page.mouse.move(px(640), py(330));
      await page.mouse.down({ button: 'right' });
      await page.mouse.move(px(640) + step, py(330), { steps: 6 });
      await page.mouse.up({ button: 'right' });
      await sleep(300);
    }
  };
  if (walkTo) {
    const deadline = Date.now() + 120000;
    for (;;) {
      const self = (await look()).wire.self;
      const dx = walkTo[0] - self.x;
      const dz = walkTo[1] - self.z;
      const left = Math.hypot(dx, dz);
      if (left < 1 || Date.now() > deadline) {
        log(`walk: at (${self.x.toFixed(2)}, ${self.z.toFixed(2)}), ${left.toFixed(2)} m from (${walkTo.join(', ')})${left < 1 ? '' : ' - GAVE UP'}`);
        summary.walk = { target: walkTo, reached: [self.x, self.z], leftM: left };
        break;
      }
      await turnCamera(Math.atan2(dx, dz));
      const run = left > 4;
      if (run) await page.keyboard.down('ShiftLeft');
      await page.keyboard.down('KeyW');
      await sleep(Math.min(1500, Math.max(150, (left / (run ? 3.6 : 1.6)) * 1000 * 0.7)));
      await page.keyboard.up('KeyW');
      if (run) await page.keyboard.up('ShiftLeft');
      await sleep(400);
    }
    await sleep(800);
  }

  let castIndex = 0;
  for (const policy of plan) {
    castIndex++;
    const cast = { n: castIndex, policy, notes: [] };
    summary.casts.push(cast);
    // Where this cast's wire events start: its FishingResult is read from there when the HUD no longer has it.
    const wireFrom = await page.evaluate(() => window.__wire.events.length);
    log(`=== cast ${castIndex}: plan "${policy}"`);
    if (policy === 'journal') {
      // Not a cast: open the journal (J), photograph it and list its cells and stamps, close it.
      await page.keyboard.press('KeyJ');
      await page.waitForSelector('[data-testid="journal-panel"]', { timeout: 15000 }).catch(() => {});
      await sleep(1500);
      const journal = await page.evaluate(() => ({
        cells: [...document.querySelectorAll('[data-testid^="journal-cell-"]')].map((el) => ({ id: el.getAttribute('data-testid').slice('journal-cell-'.length), caught: el.getAttribute('data-caught'), text: el.textContent.replace(/\s+/g, ' ').trim() })),
        stamps: [...document.querySelectorAll('[data-testid="journal-stamps"] li')].map((el) => el.textContent.replace(/\s+/g, ' ').trim()),
        stats: document.querySelector('[data-testid="journal-stats"]')?.textContent ?? null,
      }));
      cast.journal = journal;
      log(`journal: ${journal.cells.length} cells ${JSON.stringify(journal.cells.map((c) => [c.id, c.caught]))}; stamps ${journal.stamps.length}: ${JSON.stringify(journal.stamps)}; stats "${journal.stats}"`);
      await shot(`cast${castIndex}-journal`);
      await page.keyboard.press('KeyJ');
      await sleep(500);
      continue;
    }
    const before = await look();
    if (before.net !== 'joined') {
      log('not connected any more; stopping');
      break;
    }
    if (before.status !== 'idle') {
      log(`not idle before the cast (${before.status}); waiting`);
      await until('idle', (s) => s.status === 'idle', 60000);
    }
    // Leave the result of the previous cast on screen long enough for the cast-again delay.
    await sleep(1200);
    // A fight leaves the camera where it turned to; a cast goes where the camera looks. Turn it
    // back to straight out from the bank (right-button drag), so every cast lands in the landing bay.
    for (let i = 0; i < 6; i++) {
      const yaw = (await look()).cameraYaw;
      const pixels = Math.round((castYaw === 0 ? -yaw : angle(yaw, castYaw)) / 0.0055);
      if (Math.abs(pixels) < 6) break;
      const step = Math.sign(pixels) * (Math.min(500, Math.abs(pixels)) + 8);
      await page.mouse.move(px(640), py(330));
      await page.mouse.down({ button: 'right' });
      await page.mouse.move(px(640) + step, py(330), { steps: 6 });
      await page.mouse.up({ button: 'right' });
      await sleep(300);
    }

    // ---- method: B before a bottom cast, and back to float before any other.
    {
      const want = policy === 'bottom' ? 'bottom' : 'float';
      // One press at a time, then wait for the readout to change: at a few FPS it lags, and a second
      // press before it shows the first would toggle back.
      for (let i = 0; i < 3 && (await look()).bottom.selected !== want; i++) {
        await page.keyboard.press('KeyB');
        await page.waitForFunction((w) => window.__ufjDebug.game().fishing.bottom.selected === w, { timeout: 4000, polling: 100 }, want).catch(() => {});
      }
      const chosen = await look();
      cast.method = chosen.bottom.selected;
      if (chosen.bottom.selected !== want) cast.notes.push(`could not select ${want} with B (still ${chosen.bottom.selected})`);
      log(`method selected: ${chosen.bottom.selected}; HUD button "${chosen.methodButton}"`);
    }

    // ---- cast
    if (policy === 'walkcast' || policy === 'walktap') {
      // Walk away from the water, let go and press cast in the same breath.
      const startZ = before.wire.self?.z;
      await page.keyboard.down('KeyS');
      await sleep(900);
      // Let go of the movement key and tap cast at once: a press as short as a tap can be.
      await page.keyboard.up('KeyS');
      await page.keyboard.down('Space');
      await sleep(policy === 'walktap' ? 30 : 650);
      await page.keyboard.up('Space');
      const releasedAt = await page.evaluate(() => performance.now());
      cast.castKeyReleasedAtPageMs = Math.round(releasedAt);
      cast.notes.push(`walked back from z ${startZ?.toFixed(2)} and cast at once (Space released at page ${(releasedAt / 1000).toFixed(2)} s)`);
    } else if (castIndex % 2 === 1) {
      await page.mouse.move(px(640), py(250));
      await page.mouse.down();
      await sleep(policy === 'photo' ? 1300 : (holdMs ?? 800));
      await page.mouse.up();
    } else {
      await page.keyboard.down('Space');
      await sleep(holdMs ?? 900);
      await page.keyboard.up('Space');
    }
    // The request itself may be held back by the client for a few ticks; wait for it to leave,
    // then for the server's answer. (A notice from an earlier cast may still be set.)
    const castsBefore = before.sent.cast;
    await until('the CastRequest to be sent', (s) => s.sent.cast > castsBefore, 10000);
    const answered = await until('the cast to be answered', (s) => s.sent.cast > castsBefore && (s.status === 'fishing' || (s.status === 'idle' && s.noticeKind !== null)), 15000);
    await flushWire();
    if (!answered || answered.status !== 'fishing') {
      cast.outcome = `cast not accepted: ${answered?.hud.notice ?? 'no answer'}`;
      log(cast.outcome);
      await sleep(4500);
      continue;
    }
    const waiting = await until('the float on the water', (s) => s.phase >= 2 || s.status === 'idle', 20000);
    await flushWire();
    if (!waiting || waiting.phase < 2) {
      cast.outcome = 'no WAITING phase';
      continue;
    }
    cast.float = [waiting.float.x, waiting.float.z];
    cast.player = waiting.player;
    cast.dragAtStart = waiting.wire.fishing?.dragN;
    cast.reelingAtStart = waiting.wire.fishing?.reeling;
    cast.inLandingBay = inBay(waiting.float.x, waiting.float.z);
    cast.onWaterAtMs = Date.now();
    log(`float on the water at (${waiting.float.x.toFixed(2)}, ${waiting.float.z.toFixed(2)}), ${Math.hypot(waiting.float.x - waiting.player.x, waiting.float.z - waiting.player.z).toFixed(1)} m out, ${cast.inLandingBay === null ? 'no habitat data' : cast.inLandingBay ? 'in the landing bay' : 'OUTSIDE the landing bay'}; drag ${cast.dragAtStart} N, reeling ${cast.reelingAtStart}; inset ${waiting.drawn.zoomActive ? 'on' : 'OFF'}`);
    if (castIndex <= 2) await shot(`cast${castIndex}-waiting`);
    if (policy === 'bottom') {
      const b = waiting.bottom;
      cast.bottom = { drawnMethod: b.method, resting: waiting.drawn.bottom.resting, insetKind: waiting.drawn.insetKind, sinkerVisible: waiting.drawn.bottom.sinkerVisible };
      log(`bottom: drawn method ${b.method}, rod resting ${waiting.drawn.bottom.resting}, inset ${waiting.drawn.insetKind}, prompt "${waiting.hud.prompt}"`);
      if (!cast.bottomShots) {
        cast.bottomShots = true;
        // The "waiting on the bottom" framing eases in over a second or two.
        await sleep(2500);
        const framed = await look();
        log(`waiting framing: ${JSON.stringify(framed.bottom.waitView)}; inset ${framed.drawn.zoomActive ? framed.drawn.insetKind : 'off'} at ${JSON.stringify(framed.drawn.inset)}`);
        if (framed.phase === 2) await shot(`cast${castIndex}-bottom-third-person`);
        await page.keyboard.press('KeyV');
        await sleep(2000);
        const first = await look();
        if (first.phase === 2) await shot(`cast${castIndex}-bottom-first-person`);
        log(`first person while the rod rests: phase ${PHASE[first.phase]}`);
        await page.keyboard.press('KeyV');
        await sleep(400);
      }
    }
    if (policy === 'walktap') {
      // This cast was only about being accepted: reel in with R and go on.
      await sleep(500);
      await page.keyboard.press('KeyR');
      const reeled = await until('the retrieve', (s) => s.status === 'idle' && s.result !== null, 10000);
      await sleep(500);
      const end = await look();
      cast.outcome = reeled?.result ? OUTCOME[reeled.result.outcome] : 'no result';
      cast.card = end.hud.result;
      log(`reeled in with R: ${cast.outcome}; card: "${cast.card}"`);
      await shot(`cast${castIndex}-result-${cast.outcome}`);
      await flushWire();
      continue;
    }

    // Leaning on a movement key while fishing must not move the player.
    // (Not on a bottom cast: there the bot must be watching the tip when the bite comes.)
    if ((castIndex === 1 && policy !== 'bottom') || policy === 'walkcast') {
      const from = waiting.wire.self;
      await page.keyboard.down('KeyW');
      await sleep(1200);
      await page.keyboard.up('KeyW');
      const after = await look();
      cast.heldWWhileFishingMovedM = from && after.wire.self ? Math.hypot(after.wire.self.x - from.x, after.wire.self.z - from.z) : null;
      log(`held W for 1.2 s while fishing: server position moved ${cast.heldWWhileFishingMovedM} m`);
    }

    // ---- wait for the bite and strike
    let struckAt = 0;
    // Bottom casts after the tip-bite photo: the drawn tip is watched inside the page every frame and
    // Space is dispatched there (a synthetic key event), because a round trip through puppeteer at a few
    // FPS is slower than a tilapia's half-second take. What it reacts to is still the drawn tip only.
    const pageStrike = policy === 'bottom' && summary.tipBiteShot;
    if (pageStrike) {
      await page.evaluate(() => {
        window.__bfStrike = null;
        const watch = () => {
          const f = window.__ufjDebug.game().fishing;
          if (f.status !== 'fishing') return;
          if (f.phase === 3 && f.bottom.tipDy < -0.035) {
            window.__bfStrike = { tipDy: f.bottom.tipDy, bell: f.bottom.bellRung, at: performance.now() };
            window.dispatchEvent(new KeyboardEvent('keydown', { code: 'Space', key: ' ' }));
            setTimeout(() => window.dispatchEvent(new KeyboardEvent('keyup', { code: 'Space', key: ' ' })), 60);
            return;
          }
          requestAnimationFrame(watch);
        };
        requestAnimationFrame(watch);
      });
    }
    // wait-surface: the in-page watcher (see the header). It never strikes on the plunge itself.
    const watched = policy === 'wait-surface' || policy === 'plunge-early';
    if (watched) {
      await page.evaluate(
        (cueDepth, delayMs, onPlunge) => {
          window.__wsStrike = { plunged: null, surfaced: null, struck: null, other: null, frames: 0, bitingFrames: 0, minDy: 0, maxTilt: 0, error: null };
          let deepSince = 0;
          const strike = (why) => {
            window.__wsStrike.struck = { why, at: performance.now(), dy: window.__ufjDebug.game().fishing.float.dy };
            window.dispatchEvent(new KeyboardEvent('keydown', { code: 'Space', key: ' ' }));
            setTimeout(() => window.dispatchEvent(new KeyboardEvent('keyup', { code: 'Space', key: ' ' })), 60);
          };
          const watch = () => {
            const st = window.__wsStrike;
            try {
              watchFrame(st);
            } catch (error) {
              st.error = String(error);
            }
          };
          const watchFrame = (st) => {
            st.frames++;
            const f = window.__ufjDebug.game().fishing;
            if (f.status !== 'fishing' || f.phase === 4 || st.struck) return;
            const { dy, tilt } = f.float;
            const now = performance.now();
            if (f.phase === 3) {
              st.bitingFrames++;
              st.minDy = Math.min(st.minDy, dy);
              st.maxTilt = Math.max(st.maxTilt, tilt);
              if (!st.plunged && dy < -cueDepth) {
                st.plunged = { at: now, dy, cues: { ...f.floatCues } };
                // plunge-early: the reflex the snakehead punishes, strike the moment the float goes under.
                if (onPlunge) {
                  strike('the float went under (deliberately early)');
                  return;
                }
              }
              if (st.plunged && !st.surfaced && f.floatCues.surface > st.plunged.cues.surface) {
                st.surfaced = { at: now, dy, cues: { ...f.floatCues } };
                setTimeout(() => strike(`${delayMs} ms after the float came back up`), delayMs);
              }
              if (!st.plunged) {
                if (dy < -0.07) deepSince ||= now;
                else deepSince = 0;
                if (tilt > 0.85 || (deepSince && now - deepSince > 350)) {
                  st.other = { dy, tilt };
                  strike(`not a plunge: dy ${dy.toFixed(3)} tilt ${tilt.toFixed(2)}`);
                  return;
                }
              }
            }
            requestAnimationFrame(watch);
          };
          requestAnimationFrame(watch);
        },
        floatMethod.plungeCueDepthM ?? 0.3,
        surfaceDelayMs,
        policy === 'plunge-early',
      );
      // Pictures as soon as the watcher sees the moment: waiting on the page's own frames, not on the
      // polling loop below (each of its round trips takes a frame, and at a few FPS that is too slow).
      cast.photos = (async () => {
        const seen = (what) =>
          page
            .waitForFunction((w) => window.__wsStrike?.[w] || window.__wsStrike?.struck || window.__ufjDebug.game().fishing.status !== 'fishing', { polling: 'raf', timeout: 120000 }, what)
            .then(() => page.evaluate((w) => window.__wsStrike?.[w] ?? null, what))
            .catch(() => null);
        if (await seen('plunged')) {
          await shot(`cast${castIndex}-plunge-under`);
          const f = await page.evaluate(() => window.__ufjDebug.game().fishing);
          log(`picture of the float under water: drawn dy ${f.float.dy.toFixed(3)}, phase ${PHASE[f.phase]}, rings ${f.drawn.ripplesVisible}`);
        }
        if (policy === 'wait-surface' && (await seen('surfaced'))) {
          await shot(`cast${castIndex}-plunge-surfaced`);
          const f = await page.evaluate(() => window.__ufjDebug.game().fishing);
          log(`picture of the float back up: drawn dy ${f.float.dy.toFixed(3)}, phase ${PHASE[f.phase]}, rings ${f.drawn.ripplesVisible}`);
        }
      })();
    }
    const signsAtCast = waiting.wire.signs;
    let trigger = null;
    let previousDy = 0;
    const biteDeadline = Date.now() + 100000;
    let hooked = null;
    for (;;) {
      const s = await look();
      if (s.status === 'idle' || s.phase === 4) {
        hooked = s;
        break;
      }
      // A sign close to the float: the picture a player would have of a fish coming.
      if (!cast.signShot && policy !== 'bottom' && !watched && s.wire.lastSign && s.wire.signs > signsAtCast && s.wire.lastSign.toFloatM !== null && s.wire.lastSign.toFloatM < 6 && s.signsDrawn.active > 0) {
        // Only while something is still on screen: a dimple lives about a second, and a late picture proves nothing.
        cast.signShot = true;
        await shot(`cast${castIndex}-sign-near-float`);
        const then = await look();
        cast.signShotAlive = { before: s.signsDrawn.activeByShape, after: then.signsDrawn.activeByShape };
        log(`sign near the float: ${SIGN[s.wire.lastSign.signKind]} ${s.wire.lastSign.toFloatM.toFixed(1)} m from it; elements alive just before the picture ${JSON.stringify(s.signsDrawn.activeByShape)}, just after ${JSON.stringify(then.signsDrawn.activeByShape)}`);
      }
      if (s.phase === 3 && !cast.biteAfterS) cast.biteAfterS = (Date.now() - cast.onWaterAtMs) / 1000;
      if (Date.now() > biteDeadline) {
        cast.outcomeNote = 'no bite within 100 s of the float landing';
        log('no bite in 100 s; reeling in');
        await page.keyboard.press('KeyR');
        hooked = await until('idle', (x) => x.status === 'idle', 10000);
        break;
      }
      if (watched) {
        const st = await page.evaluate(() => window.__wsStrike);
        if (st?.plunged && !cast.plunge) {
          cast.plunge = st.plunged;
          log(`float dragged under: drawn dy ${st.plunged.dy.toFixed(3)}; cues ${JSON.stringify(st.plunged.cues)}`);
        }
        if (st?.surfaced && !cast.surfaced) {
          cast.surfaced = st.surfaced;
          log(`float back up after ${((st.surfaced.at - st.plunged.at) / 1000).toFixed(2)} s under: drawn dy ${st.surfaced.dy.toFixed(3)}; cues ${JSON.stringify(st.surfaced.cues)}`);
        }
        if (st?.struck && !struckAt) {
          struckAt = Date.now();
          trigger = { why: st.struck.why, dy: st.struck.dy, wireTick: s.wire.tick };
          cast.trigger = trigger;
          log(`strike (in page): ${st.struck.why}; drawn dy ${st.struck.dy.toFixed(3)}`);
        }
      }
      if (!struckAt && pageStrike) {
        const hit = await page.evaluate(() => window.__bfStrike);
        if (hit) {
          struckAt = Date.now();
          trigger = { why: `rod tip down ${(-hit.tipDy * 100).toFixed(1)} cm (in-page watcher; bell ${JSON.stringify(hit.bell)})`, wireTick: s.wire.tick };
          cast.trigger = trigger;
          log(`strike (in page): ${trigger.why}`);
        }
      }
      if (!struckAt && !pageStrike && !watched) {
        const { dy, dx, tilt } = s.float;
        let why = null;
        if (policy === 'drift' && !cast.driftPhoto && Math.abs(dx) > 0.25) {
          // The float is being carried sideways: take the picture that shows which way, then play on.
          cast.driftPhoto = { poseDx: dx, wireDx: s.wire.fishing?.dx, drawnFloat: s.drawn.float, anchor: [s.float.x, s.float.z], player: s.player };
          await shot(`cast${castIndex}-drift`);
          log(`drift photo: drawn pose dx ${dx.toFixed(3)} m (wire ${s.wire.fishing?.dx?.toFixed(3)}); positive means to the angler's right`);
        }
        if (policy === 'bottom') {
          // A player watching the rod tip: strike once it is pulled well down (the bell turns heavy at 3 cm).
          const tip = s.bottom.tipDy;
          if (tip < -0.035) why = `rod tip down ${(-tip * 100).toFixed(1)} cm (bell: ${JSON.stringify(s.bottom.bellRung)})`;
        } else if (policy === 'early') {
          if (s.phase === 3) why = 'phase is BITING (deliberately early)';
        } else if (dy < -0.07) why = `under by ${(-dy * 100).toFixed(1)} cm`;
        else if (tilt > 0.85) why = `lying flat (tilt ${tilt.toFixed(2)})`;
        else if (tilt > 0.25 && dy < previousDy - 0.004 && dy < -0.015) why = `tilted ${tilt.toFixed(2)} and sinking`;
        previousDy = dy;
        if (why) {
          trigger = { why, dy, dx, tilt, wireTick: s.wire.tick, wire: s.wire.fishing ? [s.wire.fishing.dy, s.wire.fishing.dx, s.wire.fishing.tilt] : null, drawnFloat: s.drawn.float };
          if (policy === 'photo') cast.photoMs = await shot(`cast${castIndex}-bite`);
          else if (policy === 'bottom' && !summary.tipBiteShot) {
            summary.tipBiteShot = true;
            cast.photoMs = await shot(`cast${castIndex}-bottom-tipbite`);
          }
          else await sleep(policy === 'early' ? 0 : 180);
          // On a slow page the picture or the reaction delay can outlast the bite: the server has sent
          // its result and the client is idle, where the same press would cast again. A player who
          // pressed that late would cast; this script would then count a cast it did not plan.
          const still = await page.evaluate(() => window.__ufjDebug.game().fishing.status);
          if (still === 'idle' && policy === 'bottom' && cast.photoMs !== undefined) {
            // The picture took longer than the bite: it shows the end of the cast, not the pulled tip.
            cast.tipBiteShotAfterEnd = true;
            cast.notes.push('tip-bite picture taken after the cast had ended: it does not show the pulled tip');
          }
          if (still === 'idle') {
            cast.strikeTooLate = `the cast had ended before the strike (${why}); not pressed`;
            log(`no strike: ${cast.strikeTooLate}`);
            struckAt = Date.now();
            cast.trigger = trigger;
            continue;
          }
          const castsBefore = s.sent.cast;
          const strikesBefore = s.sent.strike;
          // Strike: Space on even casts, a mouse click on odd ones.
          if (castIndex % 2 === 0 || policy === 'early') {
            await page.keyboard.down('Space');
            await sleep(60);
            await page.keyboard.up('Space');
          } else {
            await page.mouse.move(px(640), py(250));
            await page.mouse.down();
            await sleep(60);
            await page.mouse.up();
          }
          struckAt = Date.now();
          log(`strike: float ${why}; drawn pose dy ${dy.toFixed(3)} dx ${dx.toFixed(3)} tilt ${tilt.toFixed(2)}; wire tick ${s.wire.tick}`);
          cast.trigger = trigger;
          // The cast can still end between that check and the press: then the press was a cast.
          // The client may handle the press only at its next frame: wait for a send, up to 1.5 s.
          let afterPress = await look();
          for (const until1500 = Date.now() + 1500; afterPress.sent.strike === strikesBefore && afterPress.sent.cast === castsBefore && Date.now() < until1500; ) {
            await sleep(50);
            afterPress = await look();
          }
          if (afterPress.sent.cast > castsBefore) {
            cast.unplannedCast = 'the strike arrived after the cast had ended and cast again; reeled back in';
            log(`UNPLANNED CAST: ${cast.unplannedCast}`);
            await until('the unplanned cast to land', (x) => x.phase >= 2 || x.status === 'idle', 20000);
            await page.keyboard.press('KeyR');
            await until('idle after reeling the unplanned cast in', (x) => x.status === 'idle', 15000);
            hooked = await look();
            break;
          }
          if (afterPress.sent.strike === strikesBefore) {
            cast.strikeNotSent = 'the press sent no StrikeRequest: the cast ended as it was pressed';
            log(`no strike sent: ${cast.strikeNotSent}`);
          }
        }
      }
      await sleep(40);
    }
    await flushWire();
    if (watched) {
      await cast.photos;
      delete cast.photos;
      const st = await page.evaluate(() => window.__wsStrike);
      cast.watcher = st;
      log(`watcher: ${st.frames} frames (${st.bitingFrames} while BITING), deepest drawn dy ${st.minDy.toFixed(3)}, most tilt ${st.maxTilt.toFixed(2)}, plunged ${!!st.plunged}, surfaced ${!!st.surfaced}, struck ${st.struck ? st.struck.why : 'no'}${st.error ? `, ERROR ${st.error}` : ''}`);
    }
    if (!hooked || hooked.phase !== 4) {
      const done = await until('the result', (s) => s.result !== null || s.status === 'idle', 8000);
      await sleep(600);
      const end = await look();
      // The first FishingResult of this cast on the wire is its outcome (after an unplanned cast the HUD
      // shows that one's instead); the HUD's is used when the wire has none.
      const wired = await page.evaluate((from) => window.__wire.events.slice(from).find((e) => e.kind === 'result') ?? null, wireFrom);
      cast.outcome = wired ? OUTCOME[wired.outcome] : end.result ? OUTCOME[end.result.outcome] : 'no result';
      cast.card = end.hud.result;
      log(`cast ended without a fight: ${cast.outcome}; card: "${end.hud.result}"`);
      await shot(`cast${castIndex}-result-${cast.outcome}`);
      void done;
      await flushWire();
      continue;
    }

    // ---- fight
    log(`hooked; fish at (${hooked.fight.fishX.toFixed(2)}, ${hooked.fight.fishZ.toFixed(2)})`);
    const fightStarted = Date.now();
    let lastKnob = 0;
    let restUntil = 0;
    let shots = { mid: false, near: false };
    let knobUse = 0;
    let samples = 0;
    let worstLineEnd = 0;
    let rodChecks = { agree: 0, disagree: 0 };
    let maxStrain = 0;
    let end = null;
    if (policy === 'maxdrag') {
      // Crank the drag to the maximum, half with the wheel, half with the key.
      await page.mouse.move(px(640), py(300));
      for (let i = 0; i < 8; i++) await page.mouse.wheel({ deltaY: -100 });
      for (let i = 0; i < 10; i++) await page.keyboard.press('KeyE');
    }
    for (;;) {
      const s = await look();
      if (s.status !== 'fishing' || s.phase !== 4) {
        end = s;
        break;
      }
      if (Date.now() - fightStarted > 240000) {
        log('fight still on after 240 s; giving up on this cast');
        end = s;
        break;
      }
      const f = s.fight;
      // Fight profile as received from the server: [s since hook, tension N, line out m, slip m/s, fish x, fish z].
      (cast.fightTrace ??= []).push([+((Date.now() - fightStarted) / 1000).toFixed(2), +f.tensionN.toFixed(1), +f.lineOutM.toFixed(2), +f.slipSpeedMs.toFixed(2), +f.fishX.toFixed(2), +f.fishZ.toFixed(2)]);
      samples++;
      maxStrain = Math.max(maxStrain, f.strain);
      // Where the line is drawn to, against where the server says the fish is (both this frame).
      worstLineEnd = Math.max(worstLineEnd, Math.hypot(s.drawn.lineEnd.x - f.fishX, s.drawn.lineEnd.z - f.fishZ));
      const bearing = Math.atan2(f.fishX - s.player.x, f.fishZ - s.player.z);
      const off = angle(s.player.facing, bearing);
      const rodOff = angle(s.player.facing, s.drawn.rodYaw);
      if (Math.abs(off) > 0.15 && samples > 8) {
        if (Math.sign(off) === Math.sign(rodOff) && Math.abs(rodOff) > 0.02) rodChecks.agree++;
        else rodChecks.disagree++;
      }
      // Reel, but let go for a moment whenever the server says the line is wearing (the fish is running).
      if (f.wearing) restUntil = Date.now() + 1200;
      let reel = true;
      if (policy === 'idle') reel = false;
      else if (policy !== 'maxdrag' && Date.now() < restUntil) reel = false;
      await holdSpace(reel);
      const now = Date.now();
      if (policy !== 'idle' && policy !== 'maxdrag' && now - lastKnob > 350) {
        if (f.strain > 0.8) {
          // Ease the drag: wheel down or Q, alternately.
          if (knobUse++ % 2 === 0) await page.mouse.wheel({ deltaY: 100 });
          else await page.keyboard.press('KeyQ');
          lastKnob = now;
        } else if (f.reeling && f.slipSpeedMs > 0.05 && !f.wearing && f.strain < 0.55 && f.dragN < 40) {
          if (knobUse++ % 2 === 0) await page.mouse.wheel({ deltaY: -100 });
          else await page.keyboard.press('KeyE');
          lastKnob = now;
        }
      }
      if (!shots.mid && now - fightStarted > 5000 && castIndex <= 6) {
        shots.mid = true;
        await shot(`cast${castIndex}-fight`);
        log(`  fight: tension ${f.tensionN.toFixed(1)} / break ${f.breakN.toFixed(1)} N, drag ${f.dragN} N, line ${f.lineOutM.toFixed(1)} m, slip ${f.slipSpeedMs.toFixed(2)} m/s, wearing ${f.wearing}, bend ${s.drawn.bend.toFixed(2)}, sag ${s.drawn.lineSagM.toFixed(2)} m, hint "${s.hud.hint}"`);
      }
      if (!shots.near && f.strain > 0.8) {
        shots.near = true;
        await shot(`cast${castIndex}-near-break`);
        // The screenshot takes a few hundred milliseconds; say what was on screen right after it.
        const then = await look();
        log(`  near break: strain ${f.strain.toFixed(2)} when triggered (tension ${f.tensionN.toFixed(1)} / ${f.breakN.toFixed(1)} N, bend ${s.drawn.bend.toFixed(2)}, hint "${s.hud.hint}"); right after the screenshot: phase ${PHASE[then.phase]}, strain ${then.fight.strain.toFixed(2)}, hint "${then.hud.hint}"`);
      }
      await sleep(60);
    }
    const heldAtEnd = pressed.space;
    // Keep the button as it was for a moment: the reeling flag must not survive the cast anyway.
    await sleep(700);
    const after = await look();
    cast.outcome = after.result ? `${OUTCOME[after.result.outcome]}${after.result.breakCause ? `/${CAUSE[after.result.breakCause]}` : ''}` : 'no result';
    cast.species = after.result?.speciesId;
    cast.weightG = after.result?.weightG;
    cast.card = after.hud.result;
    cast.fightSeconds = (Date.now() - fightStarted) / 1000;
    cast.maxStrain = maxStrain;
    cast.worstLineEndToFishM = worstLineEnd;
    cast.rodTurnsTowardsFish = rodChecks;
    cast.spaceHeldAtResult = heldAtEnd;
    cast.movementLockedAfterResult = after.movementLocked;
    cast.dragAtEnd = end?.fight?.dragN;
    await shot(`cast${castIndex}-result-${cast.outcome.replace('/', '-')}`);
    log(`result: ${cast.outcome} ${cast.species ?? ''} ${cast.weightG ?? 0} g after ${cast.fightSeconds.toFixed(0)} s; card: "${cast.card}"; max strain ${maxStrain.toFixed(2)}; line end to fish at most ${worstLineEnd.toFixed(2)} m; rod towards fish ${rodChecks.agree}/${rodChecks.agree + rodChecks.disagree}`);
    await holdSpace(false);
    await flushWire();

    // Free to move again right after the result.
    const from = (await look()).wire.self;
    await page.keyboard.down('KeyW');
    await sleep(700);
    await page.keyboard.up('KeyW');
    await sleep(400);
    const moved = (await look()).wire.self;
    cast.walkedAfterResultM = from && moved ? Math.hypot(moved.x - from.x, moved.z - from.z) : null;
    // And back, so the next cast starts from about the same place.
    await page.keyboard.down('KeyS');
    await sleep(700);
    await page.keyboard.up('KeyS');
    log(`walked ${cast.walkedAfterResultM?.toFixed(2)} m right after the result`);
  }

  // ---- evidence from the wire
  await sleep(1000);
  await flushWire();
  const wire = await page.evaluate(() => {
    const w = window.__wire;
    return {
      events: w.events,
      floatWire: w.floatWire,
      signs: w.signs,
      floatDrawn: w.floatDrawn,
      sentPerSecond: w.sentPerSecond,
      maxFishingSendsBetweenSnapshots: w.maxFishingSendsBetweenSnapshots,
      movedWhileFishing: w.movedWhileFishing,
      directionalMovesWhileFishing: w.directionalMovesWhileFishing,
      snapshots: w.snapshots,
      snapshotGaps: w.snapshotGaps,
      frames: w.frames,
      pageSeconds: performance.now() / 1000,
      tickRate: w.tickRate,
      worldClocks: w.worldClocks,
      weather: w.weather,
      results: w.results,
      skyTrail: window.__skyTrail,
    };
  });
  fs.writeFileSync(`${outDir}/wire.json`, JSON.stringify(wire));
  const checks = summary.checks;
  const events = wire.events;

  // 1. Order within a tick.
  const order = { biteBeforeSnapshot: 0, biteAfter: 0, resultBeforeSnapshot: 0, resultAfter: 0, rejectedBeforeSnapshot: 0, problems: [] };
  for (const event of events) {
    if (event.kind === 'bite') {
      // Before: the snapshot before it is not BITING yet and the next one, one tick on, is.
      if (event.phaseBefore !== 3 && event.nextSnapshotPhase === 3 && event.nextSnapshotTick === event.afterSnapshotTick + 1) order.biteBeforeSnapshot++;
      else {
        order.biteAfter++;
        order.problems.push(event);
      }
    } else if (event.kind === 'result') {
      if (event.phaseBefore !== 0 && event.nextSnapshotPhase === 0 && event.nextSnapshotTick === event.afterSnapshotTick + 1) order.resultBeforeSnapshot++;
      else {
        order.resultAfter++;
        order.problems.push(event);
      }
    } else if (event.kind === 'castRejected') {
      if (event.nextSnapshotPhase === 0) order.rejectedBeforeSnapshot++;
      else order.problems.push(event);
    }
  }
  order.problems = order.problems.map((event) => ({ kind: event.kind, afterSnapshotTick: event.afterSnapshotTick, phaseBefore: event.phaseBefore, nextSnapshotTick: event.nextSnapshotTick, nextSnapshotPhase: event.nextSnapshotPhase }));
  checks.orderWithinTick = order;

  // 2. phase_ticks at each transition, flight length, bite start tick.
  const transitions = {};
  const flights = [];
  let castingTick = 0;
  let lastBite = null;
  const biteStart = [];
  for (const event of events) {
    if (event.kind === 'bite') lastBite = event;
    if (event.kind !== 'phase') continue;
    const key = `${PHASE[event.from]}->${PHASE[event.to]}`;
    (transitions[key] ??= {})[String(event.phaseTicks)] = ((transitions[key] ??= {})[String(event.phaseTicks)] ?? 0) + 1;
    if (event.to === 1) castingTick = event.tick;
    if (event.from === 1 && event.to === 2) flights.push(event.tick - castingTick);
    if (event.to === 3 && lastBite) biteStart.push({ bitingSnapshotTick: event.tick, startTick: lastBite.startTick });
  }
  checks.phaseTicksAtTransition = transitions;
  checks.castingSnapshotToWaitingSnapshotTicks = flights;
  checks.biteStartTickVsFirstBitingSnapshot = biteStart;

  // 3. Casts: every one answered; the walk-and-cast one delayed and accepted.
  const casts = [];
  for (let i = 0; i < events.length; i++) {
    const event = events[i];
    if (event.kind !== 'send:cast') continue;
    const answer = events.slice(i + 1).find((next) => next.kind === 'castRejected' || (next.kind === 'phase' && next.to === 1));
    casts.push({ sentAfterSnapshot: event.afterSnapshotTick, stillInputsBefore: event.stillMovesBefore, ticksSinceDirectionalMove: event.ticksSinceDirectionalMove, answer: !answer ? 'none' : answer.kind === 'castRejected' ? `REJECTED ${REJECT[answer.reason]}` : `accepted, CASTING in snapshot ${answer.tick}`, ticksToAnswer: answer ? (answer.tick ?? answer.nextSnapshotTick) - event.afterSnapshotTick : null });
  }
  checks.casts = casts;

  // 4. Strikes are never dropped; at most a few fishing requests between two snapshots.
  const strikes = [];
  for (let i = 0; i < events.length; i++) {
    const event = events[i];
    if (event.kind !== 'send:strike') continue;
    const answer = events.slice(i + 1).find((next) => next.kind === 'result' || (next.kind === 'phase' && next.to === 4));
    const others = events.filter((other) => other.kind.startsWith('send:') && other !== event && other.afterSnapshotTick === event.afterSnapshotTick).map((other) => other.kind);
    strikes.push({
      sentAfterSnapshot: event.afterSnapshotTick,
      phase: PHASE[event.phaseBefore],
      sameTickRequests: others,
      answer: !answer ? 'NONE' : answer.kind === 'result' ? `result ${OUTCOME[answer.outcome]} after snapshot ${answer.afterSnapshotTick}` : `FIGHTING in snapshot ${answer.tick}`,
      ticksToAnswer: answer ? (answer.kind === 'result' ? answer.afterSnapshotTick + 1 : answer.tick) - event.afterSnapshotTick : null,
    });
  }
  checks.strikes = strikes;
  checks.maxFishingRequestsBetweenTwoSnapshots = wire.maxFishingSendsBetweenSnapshots;

  // 5. Message rate.
  let worst = { total: 0 };
  const totals = {};
  for (const [second, bucket] of Object.entries(wire.sentPerSecond)) {
    const total = Object.entries(bucket).reduce((sum, [kind, count]) => (kind === 'moveWithDirection' ? sum : sum + count), 0);
    if (total > worst.total) worst = { total, second: Number(second), ...bucket };
    for (const [kind, count] of Object.entries(bucket)) totals[kind] = (totals[kind] ?? 0) + count;
  }
  checks.messagesSent = { totals, busiestSecond: worst, averagePerSecond: +(Object.entries(totals).reduce((sum, [kind, count]) => (kind === 'moveWithDirection' ? sum : sum + count), 0) / wire.pageSeconds).toFixed(1) };

  // 6. Movement while fishing; drag and reeling across casts.
  checks.movement = { ticksWithMovementWhileFishing: wire.movedWhileFishing.length, directionalMovesSentWhileFishing: wire.directionalMovesWhileFishing };
  const across = [];
  let lastEnd = null;
  for (const event of events) {
    if (event.kind !== 'phase') continue;
    if (event.to === 0) lastEnd = event;
    if (event.to === 1 && lastEnd) across.push({ dragAtEndOfPreviousCast: lastEnd.lastDragN, dragAtStartOfThisCast: event.dragN, reelingAtEndOfPrevious: lastEnd.lastReeling, reelingAtStart: event.reeling });
  }
  checks.acrossCasts = across;

  // 7. How late the player sees the float go under. For every bite: when the first snapshot
  //    with the float 7 cm under arrived, and when the first rendered frame showed that.
  const latency = [];
  const depth = -0.07;
  let wasAbove = true;
  for (const sample of wire.floatWire) {
    const under = sample[2] < depth;
    if (under && wasAbove) {
      const drawn = wire.floatDrawn.find((frame) => frame[0] >= sample[0] - 1 && frame[2] < depth);
      const framesAround = wire.floatDrawn.filter((frame) => frame[0] >= sample[0] - 1000 && frame[0] <= sample[0] + 1000);
      const gaps = framesAround.slice(1).map((frame, i) => frame[0] - framesAround[i][0]);
      latency.push({
        wireTick: sample[1],
        msFromSnapshotArrivalToFirstFrameShowingIt: drawn ? Math.round(drawn[0] - sample[0]) : null,
        typicalFrameMs: gaps.length ? Math.round(gaps.sort((a, b) => a - b)[Math.floor(gaps.length / 2)]) : null,
      });
    }
    wasAbove = !under;
  }
  checks.floatLatency = latency;
  checks.clientFps = +(wire.frames / wire.pageSeconds).toFixed(1);
  checks.snapshots = { received: wire.snapshots, gapsInTickNumbers: wire.snapshotGaps };

  // 8. Sign of float_dx: wire dx against where the client drew the float, along the angler's right.
  const dxChecks = summary.casts
    .filter((cast) => cast.trigger && cast.trigger.wire && Math.abs(cast.trigger.dx) > 0.02 && cast.float && cast.player)
    .map((cast) => {
      const sx = cast.float[0] - cast.player.x;
      const sz = cast.float[1] - cast.player.z;
      const d = Math.hypot(sx, sz);
      const right = [sz / d, -sx / d];
      const drawnAlongRight = (cast.trigger.drawnFloat.x - cast.float[0]) * right[0] + (cast.trigger.drawnFloat.z - cast.float[1]) * right[1];
      return { cast: cast.n, drawnPoseDx: cast.trigger.dx, wireDxAtThatMoment: cast.trigger.wire[1], drawnMetresToAnglersRight: +drawnAlongRight.toFixed(4), anglersRightInWorld: right.map((v) => +v.toFixed(3)) };
    });
  checks.floatDx = dxChecks;
  const allDx = wire.floatWire.map((sample) => sample[3]);
  checks.floatDxRangeOnWire = allDx.length ? [Math.min(...allDx), Math.max(...allDx)] : null;
  // 9. Surface signs: how many, of what kind, how far away; and how long each cast waited for its bite.
  const byKind = {};
  for (const sign of wire.signs) byKind[SIGN[sign.signKind] ?? `kind ${sign.signKind}`] = (byKind[SIGN[sign.signKind] ?? `kind ${sign.signKind}`] ?? 0) + 1;
  const distances = wire.signs.map((sign) => sign.toPlayerM).filter((value) => value !== null);
  checks.surfaceSigns = {
    received: wire.signs.length,
    byKind,
    perMinute: +(wire.signs.length / (wire.pageSeconds / 60)).toFixed(1),
    furthestFromPlayerM: distances.length ? +Math.max(...distances).toFixed(1) : null,
    nearFloatWithin6M: wire.signs.filter((sign) => sign.toFloatM !== null && sign.toFloatM < 6).length,
    strong: wire.signs.filter((sign) => sign.intensity >= 0.85).length,
    drawn: (await look()).signsDrawn.counts,
  };
  checks.waits = summary.casts.map((cast) => ({ cast: cast.n, inLandingBay: cast.inLandingBay ?? null, secondsToBite: cast.biteAfterS ? +cast.biteAfterS.toFixed(1) : null, note: cast.outcomeNote ?? null }));
  // Phase 6: the time of day at every result, as the server's clock says (from the WorldClock
  // frames on the wire) and as the client drew it; which periods were drawn; clock and weather frames.
  {
    const periods = fishingData.worldClock.periods;
    const periodOf = (frac) => {
      let id = periods[0].id;
      for (const period of periods) if (period.startFrac <= frac) id = period.id;
      return id;
    };
    const serverFracAt = (tick) => {
      const clocks = wire.worldClocks.filter((clock) => clock.refTick <= tick);
      const clock = clocks[clocks.length - 1] ?? wire.worldClocks[0];
      if (!clock || !clock.dayTicks) return null;
      const phase = (((clock.dayPhaseTicks + tick - clock.refTick) % clock.dayTicks) + clock.dayTicks) % clock.dayTicks;
      return phase / clock.dayTicks;
    };
    const resultEvents = wire.events.filter((event) => event.kind === 'result');
    const order = [];
    for (const sample of wire.skyTrail ?? []) if (order[order.length - 1] !== sample.period) order.push(sample.period);
    checks.dayNight = {
      worldClockFrames: wire.worldClocks.map((clock) => ({ via: clock.via, atS: +(clock.t / 1000).toFixed(1), refTick: clock.refTick, dayPhaseTicks: clock.dayPhaseTicks, dayTicks: clock.dayTicks })),
      weatherFrames: wire.weather.map((w) => ({ via: w.via, atS: +(w.t / 1000).toFixed(1), kind: ['?', 'clear', 'overcast', 'rain'][w.kind] ?? w.kind, intensity: w.intensity, sinceTick: w.sinceTick, blendTicks: w.blendTicks, from: ['?', 'clear', 'overcast', 'rain'][w.fromKind] ?? w.fromKind })),
      periodsDrawnInOrder: order,
      weatherDrawn: [...new Set((wire.skyTrail ?? []).map((sample) => sample.weather))],
      overriddenSamples: (wire.skyTrail ?? []).filter((sample) => sample.overridden).length,
      results: resultEvents.map((event) => {
        const tick = event.afterSnapshotTick + 1;
        const frac = serverFracAt(tick);
        return {
          outcome: OUTCOME[event.outcome],
          species: event.speciesId || null,
          tick,
          serverDayFrac: frac === null ? null : +frac.toFixed(4),
          serverPeriod: frac === null ? null : periodOf(frac),
          drawnDayFrac: event.drawnDayFrac === null ? null : +event.drawnDayFrac.toFixed(4),
          drawnPeriod: event.drawnPeriod,
        };
      }),
    };
    log('=== time of day at each result (server clock from the wire / drawn by the client)');
    for (const r of checks.dayNight.results) log(`  ${r.outcome} ${r.species ?? ''} tick ${r.tick}: server ${r.serverPeriod} (${r.serverDayFrac}) / drawn ${r.drawnPeriod} (${r.drawnDayFrac})`);
    log(`  periods drawn in order: ${order.join(' > ')}; WorldClock frames ${wire.worldClocks.length}, weather frames ${wire.weather.length}`);
  }
  checks.consoleErrors = consoleErrors;

  fs.writeFileSync(`${outDir}/summary.json`, JSON.stringify(summary, null, 2));
  log('=== summary of casts');
  for (const cast of summary.casts) {
    log(`cast ${cast.n} [${cast.policy}]: ${cast.outcome}${cast.species ? ` ${cast.species} ${cast.weightG} g` : ''} | card "${cast.card ?? ''}"${cast.notes.length ? ` | ${cast.notes.join('; ')}` : ''}`);
  }
  log('=== checks');
  console.log(JSON.stringify(checks, null, 1));
  // What a plan step is there to show, and whether it happened. A run where it did not is not a
  // pass: it exits with 2 (as two-players.mjs does), so nobody reads exit 0 as "checked".
  const fought = (cast) => /^(LANDED|LINE_BREAK|HOOK_LOST)/.test(cast.outcome ?? '');
  const ofPolicy = (name) => summary.casts.filter((cast) => cast.policy === name);
  const unchecked = [];
  if (ofPolicy('land').length && !ofPolicy('land').some(fought)) unchecked.push('float fight (no "land" cast was fought)');
  if (ofPolicy('bottom').length && !ofPolicy('bottom').some(fought)) unchecked.push('bottom fight (no "bottom" cast was fought)');
  if (ofPolicy('bottom').some((cast) => cast.tipBiteShotAfterEnd)) unchecked.push('tip-bite picture (taken after the cast had ended)');
  if (ofPolicy('early').length && !ofPolicy('early').some((cast) => /^MISS_EARLY/.test(cast.outcome ?? ''))) unchecked.push('early strike (no MISS_EARLY)');
  for (const name of ['wait-surface', 'plunge-early']) {
    if (ofPolicy(name).length && !ofPolicy(name).some((cast) => cast.plunge)) unchecked.push(`${name} (no plunge seen)`);
  }
  summary.unchecked = unchecked;
  fs.writeFileSync(`${outDir}/summary.json`, JSON.stringify(summary, null, 2));
  if (unchecked.length) {
    log(`=== NOT checked: ${unchecked.join('; ')}`);
    process.exitCode = 2;
  } else log('=== every plan step showed what it is there to show');
} finally {
  await browser.close();
}
