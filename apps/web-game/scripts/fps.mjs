// Frame rate of the client in the scenes that cost the most to draw, on this machine's GPU.
//
//   node scripts/fps.mjs <output-dir> [--base=http://localhost:5173/] [--quality=low,high] [--seconds=20]
//        [--size=1920x1080] [--fps-min=N] [--mode=headed|headless-gpu|swiftshader] [--angle=gl|vulkan]
//        [--ignore-gpu-blocklist]
//
// Needs `make web` (the page runs on the in-page fake server, `?fake`, so no game server is needed).
// --mode:
//   headed        (default) Chrome opens a window on the desktop and draws on the hardware GPU. Keep the
//                 window in view: a compositor stops drawing a hidden window (seen on Wayland, frames of
//                 14-130 s), and such a scene is reported as stalled, not measured.
//   headless-gpu  no window, still the hardware GPU (--enable-gpu --ignore-gpu-blocklist, ANGLE on
//                 --angle, default gl). Not throttled by the desktop; no display refresh cap either.
//   swiftshader   headless on SwiftShader: says nothing about the frame rate on a real GPU.
//
// Scenes, each measured for --seconds after a short settle, per quality level:
//   shore     standing on the bank, third person, nothing cast
//   waiting   float on the water with the float inset on (a second render of the scene)
//   fight     a hooked fish near the breaking point, Space held (rod bend, line, fight camera)
//   night-rain the waiting scene at night in heavy rain (rain particles, glow stick, moon)
//
// Frame times come from requestAnimationFrame in the page, so they are what the browser shows: a 60 Hz
// display caps the rate at 60. Reported per scene: mean FPS, median, p95 and p99 frame time, longest
// frame. With --fps-min the worst scene's mean FPS is the verdict (exit 1 below it). The WebGL renderer
// string is recorded; if it names SwiftShader or llvmpipe while a GPU was asked for, Chrome fell back to
// software and the run is not a GPU measurement (exit 2).
//
// PLAN.md 11.1: desktop 60 FPS, common laptop 30-60 FPS.

import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import puppeteer from 'puppeteer-core';
import { findChrome } from './lib/chrome.mjs';
import { loginIfAsked } from './lib/account.mjs';

const args = process.argv.slice(2);
const option = (name, fallback) => {
  const hit = args.find((a) => a.startsWith(`--${name}=`));
  return hit ? hit.slice(name.length + 3) : fallback;
};
const outDir = args.find((a) => !a.startsWith('--'));
if (!outDir) throw new Error('usage: node scripts/fps.mjs <output-dir> [--base=url] [--quality=low,high] [--seconds=20] [--size=1920x1080] [--fps-min=N] [--swiftshader] [--ignore-gpu-blocklist]');
const base = option('base', 'http://localhost:5173/');
const qualities = option('quality', 'low,high').split(',');
const seconds = Number(option('seconds', '20'));
const [width, height] = option('size', '1920x1080').split('x').map(Number);
const fpsMin = option('fps-min', null) === null ? null : Number(option('fps-min', null));
const mode = args.includes('--swiftshader') ? 'swiftshader' : option('mode', 'headed');
if (!['headed', 'headless-gpu', 'swiftshader'].includes(mode)) throw new Error(`unknown --mode ${mode}`);
const software = mode === 'swiftshader';
const angle = option('angle', mode === 'headless-gpu' ? 'gl' : '');
if (!(seconds >= 3)) throw new Error('--seconds must be at least 3');
if (!(width > 0 && height > 0)) throw new Error('--size must look like 1920x1080');
for (const q of qualities) if (q !== 'low' && q !== 'high') throw new Error(`unknown quality ${q}`);
fs.mkdirSync(outDir, { recursive: true });

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const log = (line) => console.log(`[fps] ${line}`);

const chromeArgs = [
  `--window-size=${width},${height}`,
  '--mute-audio',
  // A window behind others or a timer in the background must not slow the page down.
  '--disable-background-timer-throttling',
  '--disable-renderer-backgrounding',
  '--disable-backgrounding-occluded-windows',
];
if (software) chromeArgs.push('--use-angle=swiftshader', '--enable-unsafe-swiftshader');
if (mode === 'headless-gpu') chromeArgs.push('--enable-gpu', '--ignore-gpu-blocklist');
else if (args.includes('--ignore-gpu-blocklist')) chromeArgs.push('--ignore-gpu-blocklist');
if (angle === 'vulkan') chromeArgs.push('--use-angle=vulkan', '--enable-features=Vulkan');
else if (angle) chromeArgs.push(`--use-angle=${angle}`);
// A fresh Chrome per quality level: on nouveau the GPU process did not survive a second page load.
const launch = () => puppeteer.launch({ executablePath: findChrome(), headless: mode !== 'headed', defaultViewport: null, args: chromeArgs });
let browser = await launch();
let currentPage = null;
let currentRun = null;
/** A frame longer than this is the page not being drawn (hidden window, a driver hang), not a frame rate. */
const STALL_MS = 1000;

/** Counts animation frames for `ms` in the page and returns the frame times. */
async function measure(page, ms) {
  return page.evaluate(
    (duration) =>
      new Promise((resolve) => {
        const times = [];
        let hidden = 0;
        let last = null;
        let start = null;
        const step = (now) => {
          if (start === null) start = now;
          if (last !== null) times.push(now - last);
          if (document.visibilityState !== 'visible') hidden++;
          last = now;
          if (now - start < duration) requestAnimationFrame(step);
          else resolve({ times, spanMs: now - start, hidden });
        };
        requestAnimationFrame(step);
      }),
    ms,
  );
}

function summarize({ times, spanMs, hidden }) {
  const sorted = [...times].sort((a, b) => a - b);
  const at = (q) => sorted[Math.min(sorted.length - 1, Math.floor(q * sorted.length))];
  return {
    frames: times.length,
    seconds: +(spanMs / 1000).toFixed(2),
    fps: +((times.length * 1000) / spanMs).toFixed(1),
    medianMs: +at(0.5).toFixed(2),
    p95Ms: +at(0.95).toFixed(2),
    p99Ms: +at(0.99).toFixed(2),
    maxMs: +sorted[sorted.length - 1].toFixed(2),
    over33ms: times.filter((t) => t > 33.4).length,
    stalled: hidden > 0 || times.length === 0 || sorted[sorted.length - 1] > STALL_MS,
  };
}

const summary = {
  machine: { cpu: os.cpus()[0]?.model, cores: os.cpus().length, memoryGb: +(os.totalmem() / 2 ** 30).toFixed(1), platform: `${os.platform()} ${os.release()}`, chrome: await browser.version() },
  options: { base, qualities, seconds, size: [width, height], fpsMin, mode, angle: angle || null, chromeArgs },
  runs: [],
};
let fellBack = false;
let openDriver = false;
let failed = false;

try {
  for (const quality of qualities) {
    if (quality !== qualities[0]) {
      await browser.close();
      browser = await launch();
    }
    const page = (await browser.pages())[0] ?? (await browser.newPage());
    currentPage = page;
    const errors = [];
    page.on('pageerror', (error) => errors.push(`pageerror: ${error.message}`));
    // /api has no server behind it on ?fake (the page asks anyway); those 502s are not the game's errors.
    page.on('console', (msg) => msg.type() === 'error' && !/status of 502/.test(msg.text()) && errors.push(msg.text()));
    await page.evaluateOnNewDocument((level) => {
      localStorage.setItem('ufj.quality', level);
      localStorage.setItem('ufj.controlsHintDone.2', '1');
    }, quality);
    await page.goto(`${base}?fake`, { waitUntil: 'load' });
    await loginIfAsked(page, `${base}?fake`, 'fps01');
    await page.waitForFunction(() => window.__ufjDebug?.fake && window.__ufjDebug.game()?.net.state.kind === 'joined' && window.__ufjDebug.game().world.ready && window.__ufjDebug.game().assetsSettled, { timeout: 180000, polling: 250 });
    const env = await page.evaluate(() => {
      const gl = document.createElement('canvas').getContext('webgl2');
      const info = gl?.getExtension('WEBGL_debug_renderer_info');
      const canvas = document.querySelector('canvas');
      return {
        renderer: info ? gl.getParameter(info.UNMASKED_RENDERER_WEBGL) : (gl?.getParameter(gl.RENDERER) ?? 'no webgl2'),
        vendor: info ? gl.getParameter(info.UNMASKED_VENDOR_WEBGL) : null,
        canvas: canvas ? [canvas.width, canvas.height] : null,
        devicePixelRatio: window.devicePixelRatio,
      };
    });
    log(`${quality}: ${env.renderer} (${env.vendor}); canvas ${env.canvas?.join('x')} at DPR ${env.devicePixelRatio}`);
    if (env.renderer === 'no webgl2' || env.renderer == null) throw new Error(`${quality}: the page has no WebGL2 (the GPU process failed?)`);
    if (!software && /swiftshader|llvmpipe|software/i.test(env.renderer)) {
      fellBack = true;
      log('Chrome fell back to software rendering; this is not a GPU measurement (try --ignore-gpu-blocklist)');
    }
    // nouveau and NVK cannot raise the clocks of NVIDIA cards from the GTX 900 series on (no signed
    // firmware for reclocking): the card runs at its boot clocks, far below what NVIDIA's driver gives.
    if (/\bNV1[0-9]{2}\b|NVK|nouveau/i.test(env.renderer)) {
      openDriver = true;
      log('open-source NVIDIA driver (nouveau/NVK): the card may run at its boot clocks; the numbers are a floor, not the card');
    }
    const run = { quality, env, scenes: {}, errors };
    summary.runs.push(run);
    currentRun = run;
    const fake = (method, ...rest) => page.evaluate((m, r) => window.__ufjDebug.fake[m](...r), method, rest);
    const phase = () => page.evaluate(() => window.__ufjDebug.game().fishing.phase);
    const scene = async (id, settleMs = 3000) => {
      await sleep(settleMs);
      const result = summarize(await measure(page, seconds * 1000));
      run.scenes[id] = result;
      log(`${quality} ${id.padEnd(10)}${result.stalled ? ' STALLED' : ''} ${String(result.fps).padStart(6)} FPS  median ${result.medianMs} ms  p95 ${result.p95Ms} ms  p99 ${result.p99Ms} ms  max ${result.maxMs} ms  (${result.frames} frames)`);
    };

    await scene('shore', 5000);

    // Cast and wait: the float inset is drawn.
    await fake('holdAt', 'waiting');
    await page.mouse.move(Math.round(width / 2), Math.round(height * 0.35));
    await page.mouse.down();
    await page.waitForFunction(() => window.__ufjDebug.game().fishing.castPower > 0.15, { timeout: 20000, polling: 50 });
    await page.mouse.up();
    await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase === 2, { timeout: 30000, polling: 100 });
    await scene('waiting');

    // Night and heavy rain, still waiting.
    // 0.8625: the middle of the night period (contrast-shots prints it as night@0.8625). The water's
    // clocks keep running; only the drawn time and weather are overridden.
    await page.evaluate(() => window.__ufjDebug.skyClock({ paused: false, dayFrac: 0.8625, weather: 'rain', rain: 1 }));
    await scene('night-rain', 5000);
    run.nightRainSky = await page.evaluate(() => {
      const s = window.__ufjDebug.sky();
      return { period: s?.period ?? null, dayFrac: s?.dayFrac ?? null, weather: s?.weather ?? null };
    });
    await page.evaluate(() => window.__ufjDebug.skyClock({ dayFrac: null, weather: null }));

    // Bite, strike, fight near the breaking point with Space held.
    await fake('holdAt', 'biting');
    // As smoke.mjs does: strike once the float is down (the strike window is open), not at the first tick of the bite.
    await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase === 3 && window.__ufjDebug.game().fishing.float.dy < -0.1, { timeout: 90000, polling: 50 });
    await sleep(800);
    await fake('holdAt', 'near-break');
    await page.keyboard.down('Space');
    await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase === 4, { timeout: 30000, polling: 50 });
    await scene('fight', 1500);
    run.fightStillOn = (await phase()) === 4;
    await page.keyboard.up('Space');
    await fake('holdAt', null);
    if (errors.length) log(`${quality}: page errors: ${errors.slice(0, 5).join(' | ')}`);
  }
} catch (error) {
  // A wait that timed out (the page stopped drawing, so the in-page fake server stopped too): keep
  // what was measured, the verdict says the rest was not.
  summary.error = String(error?.message ?? error);
  log(`stopped: ${summary.error}`);
  if (currentPage) {
    summary.atError = await currentPage
      .evaluate(() => ({ engines: window.__ufjDebug?.engineStates?.() ?? null, net: window.__ufjDebug?.game?.()?.net?.state?.kind ?? null, fishing: window.__ufjDebug?.game?.()?.fishing?.status ?? null }))
      .catch((e) => ({ evaluate: String(e) }));
    summary.atError.pageErrors = currentRun?.errors.slice(0, 10) ?? null;
    await currentPage.screenshot({ path: path.join(outDir, 'at-error.png') }).catch(() => {});
    log(`at the error: ${JSON.stringify(summary.atError)}`);
  }
} finally {
  await browser.close();
}

const scenes = summary.runs.flatMap((r) => Object.entries(r.scenes).map(([id, s]) => ({ id: `${r.quality}/${id}`, ...s })));
const stalled = scenes.filter((s) => s.stalled).map((s) => s.id);
const expected = qualities.length * 4;
const worst = Math.min(...scenes.map((s) => s.fps));
summary.worstFps = worst;
summary.stalled = stalled;
summary.openDriver = openDriver;
if (fellBack) summary.verdict = 'CHƯA KIỂM CHỨNG ĐƯỢC: Chrome vẽ bằng phần mềm, không phải GPU';
else if (scenes.length < expected) summary.verdict = `CHƯA KIỂM CHỨNG ĐƯỢC: chỉ đo được ${scenes.length}/${expected} cảnh`;
else if (stalled.length) summary.verdict = `CHƯA KIỂM CHỨNG ĐƯỢC: trang ngừng vẽ trong ${stalled.join(', ')} (cửa sổ bị che hoặc driver treo)`;
else if (fpsMin === null) summary.verdict = `chỉ đo (không có --fps-min); thấp nhất ${worst} FPS`;
else {
  failed = worst < fpsMin;
  summary.verdict = `${failed ? 'KHÔNG ĐẠT' : 'ĐẠT'}: thấp nhất ${worst} FPS so với ngưỡng ${fpsMin}`;
}
fs.writeFileSync(path.join(outDir, 'fps.json'), JSON.stringify(summary, null, 2));
log(summary.verdict);
log(`written ${path.join(outDir, 'fps.json')}`);
if (openDriver) log('driver: nouveau/NVK, numbers are a floor for this card');
process.exit(fellBack || stalled.length || scenes.length < expected ? 2 : failed ? 1 : 0);
