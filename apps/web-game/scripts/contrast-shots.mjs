// Phase 6 contrast measurement (design docs/design/phase-6-readability.md section 3,
// docs/design/phase-6-day-night-weather.md section 9; spec docs/content/world/day-night-weather.md section 7, v2.2).
//
//   node scripts/contrast-shots.mjs <output-dir> [--quality=low,high] [--base=http://localhost:5173/] [--objects=float,bite,dimples,bubbles,swirl,shadow,tip,tipbite,plunge,surface]
//        [--conditions=day/clear,night/rain]   only these calibration conditions (day/clear is always kept)
//        [--dayfracs=0.05,0.12] [--weathers=clear,overcast,rain:0.4]   these times and weathers instead of the calibration set
//        [--seed=N]   held-out set drawn from seed N (8 times of day, 2 weathers; see heldOutSet below)
//        [--tip-hold=0.05]   tipbite: hold the drawn rod tip this many metres down (a bite of the fake server's demo
//                            timing, its deep part at -tip-hold); default: the shallowest bottom take in game-data
//                            (bottomBite.takeDepthM or pullDepthM; the tilapia's 0.05 m), the hardest bite to see
//
// Objects plunge and surface (Phase 6, R1 of the snakehead, docs/content/species/snakehead.md v2
// section 8; not in the default set, gated like the other objects): the fake server plays a plunge
// bite built from the first `plunge` species of species.json. plunge: the float dragged under (held
// there) with the boiling rings, 0.25 s after the client's 'plunge' cue; surface: the float back up
// with its ring, 0.25 s after the 'surface' cue. Each is compared with the SAME instant and pose with
// the water rings hidden, so what is measured is the cue on the water, not the float having moved
// (review 2026-12-09: against the float at rest the surface row measured the 0.17 m the float had
// drifted). Noise pair: the ring-less frame rendered twice. In the inset and the main view. A new
// cast per condition (each cue fires once per dive).
//
// Calibration set (default): 8 times (middle of each period and of each blend window) x clear, overcast, rain 0.7.
// Runs against the in-page fake server (dev server, ?fake), 1280x720, with the water's clocks,
// the sign clock and the render loop stopped while a pair is taken. For every time of day
// (middle of each period and middle of each visual blend window) x weather (clear, overcast,
// rain 0.7) x object (float at 25 m, bite motion, the three surface signs at 20 m, the hooked
// fish's shadow during the fight) it renders a pair of frames, with and without the object,
// reads the canvas back and measures a fixed region of interest (ROI) projected from the
// object's world geometry. Output: <dir>/contrast.json, one contact sheet per preset and
// object, and full frames of a few conditions.
//
// Method (chosen BEFORE measuring; design section 9):
//   Y      = relative luminance of the displayed sRGB pixel, linearised (IEC 61966-2-1),
//            Y = 0.2126 R + 0.7152 G + 0.0722 B.
//   C      = mean over the ROI of |Y_with - Y_without|  /  max(mean over the ROI of Y_without, BG_FLOOR)
//            (per-pixel absolute difference, so the light and dark halves of a normal-mapped
//            ripple do not cancel; Weber-like, against the water behind the object).
//   GATE (spec v2.4 section 7, user decision 2026-12-08, `assumed`):
//            n3 = number of ROI pixels with |L*_with - L*_without| >= 3 (CIELAB of the displayed sRGB),
//            PASS when n3 - noiseN3 >= 20, FAIL when n3 + noiseN3 < 20, otherwise UNVERIFIED; noiseN3 is
//            the same count between the noise pair. A pixel count does not depend on the ROI's size, so a
//            ROI sized for the night halo does not dilute a small object (the p95 gate of v2.3 did: the
//            first full run, 2026-12-08, had inset rows with 149-684 such pixels and p95 = 0).
//            Gated: float in the inset (the float-zoom camera, PLAN.md 2.3), the bite in the inset and in
//            the main view (the inset can be turned off), dimples, bubbles, swirl at every time and
//            weather; the fish's shadow except in the dark: at full night (sky.night >= 1) or on water
//            darker than BG_FLOOR (user decision 2026-12-09: a fish back cannot show on near-black water,
//            as at dusk under cloud; daylight rows stay gated). The float at rest in the main view (25 m,
//            4-24 px at 720p even by day) and the shadow in the dark are reported only. p95 of |dL*| is reported too. A gated row with
//            20-40 such pixels is flagged "near the floor": two runs of the same code differ by up to
//            2x there (fish and sign positions are drawn anew), which the noise pair does not see.
//   ratio  = C(condition) / C(day, clear), same object, same preset, same ROI: reported, NOT gated since v2.3
//            (it was: one-sided ratio >= 0.8, spec v2.2). Rows above 2 are listed.
//   noise  = noiseC: C between two frames that should be identical (see report.method.noise). The ratio's
//            uncertainty is noiseC/C_ref + ratio * noiseC_ref/C_ref. A row PASSES when ratio - uncertainty >= 0.8,
//            FAILS when ratio + uncertainty < 0.8 (checked first), and is UNVERIFIED otherwise, or when its
//            noiseC or the reference's exceeds 10 % of its C (design phase-6-readability.md section 2.8): such a row counts
//            neither as passing nor as failing.
//   Also reported, not gated: mean |delta L*| (CIELAB, D65 white = 1), which needs no floor.
//   The ROI is the bounding rectangle (+2 px) of the object's world-space box projected through
//   the camera that draws it, computed once per object and preset and reused for every time
//   and weather; the script records how far the projection moved and flags > 1.5 px.
//
// BG_FLOOR = 0.016 (linear Y), fixed before any measurement. Reason: it is the luminance of
// sRGB code 34/255, the level at which one 8-bit code step changes Y by 5 %
// (dY/Y per step = 2.4 / (255 (V + 0.055))). Below it the Weber denominator of near-black
// water is dominated by 8-bit quantisation and the ratio stops meaning anything; at and
// above it quantisation moves C by at most ~5 %, well inside the 0.8-1.25 band.
import fs from 'node:fs';
import path from 'node:path';
import puppeteer from 'puppeteer-core';
import { findChrome } from './lib/chrome.mjs';
import { loginIfAsked } from './lib/account.mjs';
import speciesData from '@ufj/game-data/species' with { type: 'json' };

const BG_FLOOR = 0.016;
const BG_FLOOR_REASON =
  'sRGB code 34/255: one 8-bit step changes Y by 5 % there (dY/Y = 2.4/(255(V+0.055))); below it quantisation dominates the Weber denominator. Fixed before measuring.';
const PASS_MIN = 0.8;
/** Gate (spec v2.4 section 7, `assumed`): a pixel counts as changed when |dL*| between the pair is at least this. */
const DL_MIN = 3;
/** Gate (spec v2.4 section 7, `assumed`): at least this many changed pixels in the ROI (720p), minus the noise pair's count. */
const PIXELS_MIN = 20;
/** p95 of |dL*| in the ROI: the v2.3 gate, now reported only. */
const P95_REPORT = 3;
/** Object/view pairs gated at every time and weather; the fish's shadow is gated except in the dark (shadowExempt). */
// tipbite/main and tipbite/first: the bottom fishing bite in the "waiting on the bottom" framing and in first
// person, gated since 2026-12-15 (PLAN.md 16, row "Câu đáy"; M4 of docs/content/techniques/bottom-fishing.md).
const GATED = new Set(['tipbite/main', 'tipbite/first', 'float/inset', 'bite/inset', 'bite/main', 'dimples/main', 'bubbles/main', 'swirl/main', 'plunge/main', 'plunge/inset', 'surface/main', 'surface/inset']);
/** Gated rows with fewer changed pixels than this are flagged near the floor (run-to-run spread, review 2026-12-08). */
const NEAR_FLOOR = 40;
/** noiseC above this share of C makes a row UNVERIFIED (design phase-6-readability.md section 2.8). */
const NOISE_MAX_SHARE = 0.1;
/** Rows above this ratio are listed (night is allowed to read better than noon; not gated). */
const REPORT_ABOVE = 2;
const RAIN = 0.7;
/**
 * Times of day already looked at before this version (calibration times and the first held-out
 * run, scratchpad tune/contrast-heldout.mjs); a seeded held-out time closer than HELD_OUT_GAP to any
 * of them, or to another drawn time, is drawn again.
 */
const CALIB_DAYFRACS = [0.0125, 0.0875, 0.1625, 0.3625, 0.5625, 0.6375, 0.7125, 0.8625];
const SEEN_DIRECT = [
  0.0125, 0.0875, 0.1625, 0.3625, 0.5625, 0.6375, 0.7125, 0.8625, 0.05, 0.12, 0.45, 0.6, 0.67, 0.78,
  // held-out seed 1 (looked at 2026-12-04)
  0.1909, 0.2475, 0.2811, 0.4037, 0.4258, 0.4888, 0.5274, 0.9811,
];
/** Held-out seed 4 (looked at 2026-12-08; it found the twilight hole under cloud at 0.0585). Excluded from seed 5 on. */
const SEEN_SEED4 = [0.0585, 0.184, 0.2443, 0.3905, 0.4434, 0.5013, 0.7295, 0.7747];
/** Held-out seed 5 (looked at 2026-12-08; it found the shadow failing on rainy days at High). Excluded from seed 6 on. */
const SEEN_SEED5 = [0.0305, 0.1291, 0.2681, 0.3368, 0.5494, 0.7647, 0.8482, 0.8741];
/** Held-out seed 6 (looked at 2026-12-09; it found the dark fish back as bright as dull morning water). Excluded from seed 7 on. */
const SEEN_SEED6 = [0.1041, 0.1484, 0.4712, 0.4844, 0.578, 0.6081, 0.9795, 0.9998];
/**
 * The sun's path is symmetric about noon (sunrise 0.06, sunset 0.62 of the day, skyConfig.sun), so
 * 0.68 - t (mod 1) has the same sun height as t: those mirror images count as seen too.
 */
const SUN_MIRROR = 0.68;
const SEEN_DAYFRACS = [...SEEN_DIRECT, ...SEEN_DIRECT.map((t) => (((SUN_MIRROR - t) % 1) + 1) % 1)];
const HELD_OUT_GAP = 0.02;
/**
 * Least spacing between two drawn times: above skyConfig.probe.jumpDayFrac (0.01), so every
 * condition makes its own probe. Smaller than HELD_OUT_GAP because the seen times (with their
 * mirror images) leave only about 6.5 % of the day free.
 */
const HELD_OUT_SPACING = 0.011;
/** The server sends a sign only to players nearer than fishAi.signs.viewM (20 m), so the far edge is measured half a metre inside it (as sign-shots.mjs does). */
const SIGN_DISTANCE_M = 19.5;
const SIGN_INTENSITY = 0.6;
/** Seconds into a sign at which the picture is taken (same as sign-shots.mjs). */
/** The hooked fish as drawn: its dark back and the broken-water ring round it (AnglerRig). */
const SHADOW_MESHES = ['fishing-fish-shadow', 'fishing-fish-streak'];
const SIGN_AT = { dimples: 0.45, bubbles: 1.0, swirl: 1.2 };
/** Half sizes of the sign ROIs on the water, metres (signField signLook: dimples cluster 0.45 + rings to 0.4, bubbles patch 0.42, swirl ring to 2.4 diameter). */
const SIGN_HALF_M = { dimples: 0.5, bubbles: 0.5, swirl: 1.3 };

const args = process.argv.slice(2);
const outDir = args.find((arg) => !arg.startsWith('--'));
const option = (name, fallback) => args.find((arg) => arg.startsWith(`--${name}=`))?.slice(name.length + 3) ?? fallback;
if (!outDir) throw new Error('usage: node scripts/contrast-shots.mjs <output-dir> [--quality=low,high] [--base=url] [--objects=...] [--conditions=...] [--dayfracs=...] [--weathers=...] [--seed=N]');

/** Small seeded generator (mulberry32), so a held-out set is fixed by its seed before anything is measured. */
function rng(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}
const circular = (a, b) => {
  const d = Math.abs(a - b) % 1;
  return Math.min(d, 1 - d);
};
/**
 * Held-out set of a seed: 8 times of day, uniform over the day, each at least HELD_OUT_GAP from every
 * seen time (and its mirror image) and HELD_OUT_SPACING from each other, and 2 of the 3 weathers (rain at an intensity drawn in 0.2-1).
 */
/** The fish's shadow is not gated in the dark: full night, or the water around it darker than BG_FLOOR (user decision 2026-12-09). */
function shadowExempt(row) {
  return row.sky?.night >= 1 || row.bgY < BG_FLOOR;
}

function heldOutSet(seed) {
  const random = rng(seed);
  // From seed 3 on (attempt 3, 2026-12-04): nothing is tuned per hour any more (the readability curves
  // are gone and the gate is absolute), so only the calibration times and their mirror images are
  // excluded, within 0.01; the weathers are overcast and rain (random intensity), the clear sky being
  // what the calibration covers best. Seeds 1-2 keep the older, stricter rule so they stay reproducible.
  // From seed 5 on (after the twilight fix, 2026-12-08) the times of seed 4 and their mirrors are excluded too;
  // from seed 6 on (after the glint-under-cloud fix, 2026-12-09) those of seed 5 as well; from seed 7 on
  // (after the black fish back, 2026-12-09) those of seed 6.
  const v3 = seed >= 3;
  const looked = seed >= 7 ? [...CALIB_DAYFRACS, ...SEEN_SEED4, ...SEEN_SEED5, ...SEEN_SEED6] : seed >= 6 ? [...CALIB_DAYFRACS, ...SEEN_SEED4, ...SEEN_SEED5] : seed >= 5 ? [...CALIB_DAYFRACS, ...SEEN_SEED4] : CALIB_DAYFRACS;
  const seen = v3 ? looked.flatMap((t) => [t, (((SUN_MIRROR - t) % 1) + 1) % 1]) : SEEN_DAYFRACS;
  const gap = v3 ? 0.01 : HELD_OUT_GAP;
  const dayFracs = [];
  // Every free time on a 0.0001 grid, in an order fixed by the seed; taken greedily while it keeps the spacing.
  const free = [];
  for (let i = 0; i < 10000; i++) {
    const f = i / 10000;
    if (seen.every((t) => circular(f, t) >= gap)) free.push(f);
  }
  for (let i = free.length - 1; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    [free[i], free[j]] = [free[j], free[i]];
  }
  for (const f of free) {
    if (dayFracs.length >= 8) break;
    if (dayFracs.every((other) => circular(f, other) >= HELD_OUT_SPACING)) dayFracs.push(f);
  }
  if (dayFracs.length < 8) console.log(`WARNING seed ${seed}: only ${dayFracs.length} held-out times fit away from the seen ones (free share of the day ${(free.length / 10000).toFixed(3)})`);
  dayFracs.sort((a, b) => a - b);
  if (v3) {
    dayFracs.sort((a, b) => a - b);
    const rainAt3 = Math.round((0.2 + 0.8 * random()) * 20) / 20;
    return { dayFracs, weathers: ['overcast', `rain:${rainAt3}`], rule: seed >= 7 ? 'v7: calibration and seed-4 to seed-6 times and mirrors excluded within 0.01' : seed >= 6 ? 'v6: calibration, seed-4 and seed-5 times and mirrors excluded within 0.01' : seed >= 5 ? 'v5: calibration and seed-4 times and mirrors excluded within 0.01' : 'v3: calibration times and mirrors excluded within 0.01' };
  }
  const kinds = ['clear', 'overcast', 'rain'];
  const first = kinds.splice(Math.floor(random() * 3), 1)[0];
  const second = kinds[Math.floor(random() * 2)];
  const rainAt = Math.round((0.2 + 0.8 * random()) * 20) / 20;
  const weathers = [first, second].sort((a, b) => ['clear', 'overcast', 'rain'].indexOf(a) - ['clear', 'overcast', 'rain'].indexOf(b)).map((kind) => (kind === 'rain' ? `rain:${rainAt}` : kind));
  return { dayFracs, weathers };
}
const seedOption = option('seed', '');
const heldOut = seedOption ? heldOutSet(Number(seedOption)) : null;
if (heldOut) console.log(`held-out set of seed ${seedOption}: dayFracs ${heldOut.dayFracs.join(', ')}; weathers ${heldOut.weathers.join(', ')}`);
const dayFracsWanted = heldOut ? heldOut.dayFracs : option('dayfracs', '').split(',').filter(Boolean).map(Number);
/** Weathers measured: id ('rain' or 'rain:0.4' for rain at that intensity). */
const weathersWanted = (heldOut ? heldOut.weathers : option('weathers', 'clear,overcast,rain').split(',')).map((spec) => {
  const [kind, amount] = spec.split(':');
  if (!['clear', 'overcast', 'rain'].includes(kind)) throw new Error(`unknown weather ${spec}`);
  return { kind, rain: kind === 'rain' ? Number(amount ?? RAIN) : 0, id: kind === 'rain' && amount !== undefined ? `rain${amount}` : kind };
});
const base = option('base', 'http://localhost:5173/');
const qualities = option('quality', 'low,high').split(',');
const objectsWanted = new Set(option('objects', 'float,bite,dimples,bubbles,swirl,shadow').split(','));
/** The shallowest take of any species on the bottom (a tap's takeDepthM, a pull's or dropback's pullDepthM):
 * the bite a gated tipbite row must show. */
const shallowestTakeM = Math.min(...speciesData.species.map((sp) => sp.bottomBite?.takeDepthM ?? sp.bottomBite?.pullDepthM).filter((d) => Number.isFinite(d)));
/** --tip-hold: the depth (m, positive) the tipbite object holds the rod tip at. */
const tipHoldM = option('tip-hold', '') === '' ? shallowestTakeM : Number(option('tip-hold', ''));
if (!(tipHoldM > 0 && tipHoldM <= 0.3)) throw new Error(`--tip-hold must be in (0, 0.3] m, got ${option('tip-hold', '') || tipHoldM}`);
const chromePath = findChrome();
fs.mkdirSync(path.join(outDir, 'crops'), { recursive: true });
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/** Installed in the page: render on demand, read the canvas back, measure ROIs. */
function installHelper() {
  const srgbToLinear = new Float32Array(256);
  for (let i = 0; i < 256; i++) {
    const v = i / 255;
    srgbToLinear[i] = v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  }
  const lstar = (y) => (y > 216 / 24389 ? 116 * Math.cbrt(y) - 16 : (24389 / 27) * y);
  window.__cs = {
    store: {},
    async init() {
      const engines = await import('/src/game/engine/GameEngine.ts');
      const sky = await import('/src/game/world/sky/skyConfig.ts');
      const lighting = await import('/src/game/world/sky/skyLighting.ts');
      const fishingConfig = await import('/src/game/fishing/fishingConfig.ts');
      this.ge = engines.liveEngineList()[0];
      this.scene = this.ge.scene;
      this.engine = this.ge.engine;
      this.canvas = this.engine.getRenderingCanvas();
      this.c2 = document.createElement('canvas');
      return {
        periods: lighting.PERIODS,
        blendFrac: sky.skyConfig.periodBlendFrac,
        night: fishingConfig.fishingConfig.night,
        width: this.engine.getRenderWidth(),
        height: this.engine.getRenderHeight(),
        gpu: this.engine.getGlInfo().renderer,
      };
    },
    pause() {
      this.engine.stopRenderLoop(this.ge.renderFrame);
    },
    resume() {
      this.ge.lastFrameMs = -1;
      this.engine.runRenderLoop(this.ge.renderFrame);
    },
    frames(n) {
      return new Promise((resolve) => {
        const step = () => (n-- <= 0 ? resolve() : requestAnimationFrame(step));
        requestAnimationFrame(step);
      });
    },
    camera(name) {
      return this.scene.activeCameras?.find((c) => c.name === name) ?? this.scene.cameras.find((c) => c.name === name) ?? null;
    },
    /** Screen rectangle (canvas pixels, top-left origin) of world points through a camera, padded and clamped to its viewport. */
    rect(cameraName, points, pad = 2) {
      const camera = this.camera(cameraName);
      if (!camera) return null;
      const W = this.engine.getRenderWidth();
      const H = this.engine.getRenderHeight();
      const m = camera.getViewMatrix().multiply(camera.getProjectionMatrix()).m;
      const vp = camera.viewport;
      let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
      for (const [x, y, z] of points) {
        const cx = x * m[0] + y * m[4] + z * m[8] + m[12];
        const cy = x * m[1] + y * m[5] + z * m[9] + m[13];
        const cw = x * m[3] + y * m[7] + z * m[11] + m[15];
        const sx = (vp.x + ((cx / cw + 1) / 2) * vp.width) * W;
        const sy = H - (vp.y + ((cy / cw + 1) / 2) * vp.height) * H;
        x0 = Math.min(x0, sx); x1 = Math.max(x1, sx); y0 = Math.min(y0, sy); y1 = Math.max(y1, sy);
      }
      const vx0 = vp.x * W, vx1 = (vp.x + vp.width) * W, vy0 = H - (vp.y + vp.height) * H, vy1 = H - vp.y * H;
      const r = {
        x: Math.max(Math.ceil(vx0), Math.floor(x0) - pad),
        y: Math.max(Math.ceil(vy0), Math.floor(y0) - pad),
        x2: Math.min(Math.floor(vx1), Math.ceil(x1) + pad),
        y2: Math.min(Math.floor(vy1), Math.ceil(y1) + pad),
        cx: (x0 + x1) / 2,
        cy: (y0 + y1) / 2,
      };
      return { x: r.x, y: r.y, w: Math.max(1, r.x2 - r.x), h: Math.max(1, r.y2 - r.y), cx: r.cx, cy: r.cy };
    },
    box(cx, cz, half, yFrom, yTo) {
      const out = [];
      for (const dx of [-half, half]) for (const dz of [-half, half]) for (const y of [yFrom, yTo]) out.push([cx + dx, y, cz + dz]);
      return out;
    },
    floatRoot() {
      const node = this.scene.getTransformNodeByName('fishing-float');
      const p = node.getAbsolutePosition();
      return { x: p.x, y: p.y, z: p.z, enabled: node.isEnabled() };
    },
    shadowPos() {
      const mesh = this.scene.getMeshByName('fishing-fish-shadow');
      const p = mesh.getAbsolutePosition();
      return { x: p.x, y: p.y, z: p.z, visible: mesh.isVisible, visibility: mesh.visibility };
    },
    meshNames(pattern) {
      return this.scene.meshes.filter((m) => pattern.test(m.name)).map((m) => m.name);
    },
    setVisible(names, visible) {
      for (const name of names) {
        const mesh = this.scene.getMeshByName(name);
        if (!mesh) continue;
        if (!visible) {
          mesh.__csWas = mesh.isVisible;
          mesh.isVisible = false;
        } else if (mesh.__csWas !== undefined) {
          mesh.isVisible = mesh.__csWas;
          delete mesh.__csWas;
        }
      }
    },
    /**
     * Renders one frame now (render loop must be paused), reads the canvas back in the same task,
     * keeps Y and L* of each ROI under `key`, and returns PNG crops of each ROI's surroundings.
     */
    grab(key, rois, wantCrops = true, wantFull = false) {
      this.scene.render(true, true);
      const W = this.canvas.width, H = this.canvas.height;
      this.c2.width = W;
      this.c2.height = H;
      const ctx = this.c2.getContext('2d', { willReadFrequently: true });
      ctx.drawImage(this.canvas, 0, 0);
      const crops = {};
      for (const roi of rois) {
        const data = ctx.getImageData(roi.x, roi.y, roi.w, roi.h).data;
        const n = roi.w * roi.h;
        const Y = new Float32Array(n);
        const L = new Float32Array(n);
        for (let i = 0; i < n; i++) {
          const y = 0.2126 * srgbToLinear[data[4 * i]] + 0.7152 * srgbToLinear[data[4 * i + 1]] + 0.0722 * srgbToLinear[data[4 * i + 2]];
          Y[i] = y;
          L[i] = lstar(y);
        }
        this.store[`${key}|${roi.id}`] = { Y, L };
        if (wantCrops) {
          // Context around the ROI: at least 64 px each way.
          const cw = Math.min(W, Math.max(64, roi.w + 24)), ch = Math.min(H, Math.max(64, roi.h + 24));
          const cx = Math.min(W - cw, Math.max(0, Math.round(roi.x + roi.w / 2 - cw / 2)));
          const cy = Math.min(H - ch, Math.max(0, Math.round(roi.y + roi.h / 2 - ch / 2)));
          const crop = document.createElement('canvas');
          crop.width = cw;
          crop.height = ch;
          crop.getContext('2d').drawImage(this.c2, cx, cy, cw, ch, 0, 0, cw, ch);
          crops[roi.id] = { png: crop.toDataURL('image/png'), x: cx, y: cy, w: cw, h: ch, roi: { x: roi.x - cx, y: roi.y - cy, w: roi.w, h: roi.h } };
        }
      }
      return { crops, full: wantFull ? this.c2.toDataURL('image/png') : null };
    },
    compare(keyWith, keyWithout, roiId, floor, dlMin) {
      const a = this.store[`${keyWith}|${roiId}`];
      const b = this.store[`${keyWithout}|${roiId}`];
      if (!a || !b) return null;
      let dY = 0, bg = 0, dL = 0, maxDY = 0, n3 = 0;
      const n = a.Y.length;
      const absL = new Float32Array(n);
      for (let i = 0; i < n; i++) {
        const d = Math.abs(a.Y[i] - b.Y[i]);
        dY += d;
        maxDY = Math.max(maxDY, d);
        bg += b.Y[i];
        absL[i] = Math.abs(a.L[i] - b.L[i]);
        dL += absL[i];
        if (absL[i] >= dlMin) n3++;
      }
      absL.sort();
      const p95DL = absL[Math.min(n - 1, Math.floor(0.95 * n))];
      dY /= n;
      bg /= n;
      dL /= n;
      return { pixels: n, meanAbsDY: dY, bgY: bg, C: dY / Math.max(bg, floor), floorUsed: bg < floor, meanAbsDL: dL, p95DL, n3, maxDY };
    },
    /** What the water and the lights are at this moment, for the report (and to catch a frame drawn in a different state). */
    state() {
      const s = this.scene;
      const w = s.getMaterialByName('water');
      const env = s.environmentTexture;
      return {
        env: env ? `${env.name}#${env.uniqueId}` : null,
        envIntensity: s.environmentIntensity,
        exposure: s.imageProcessingConfiguration.exposure,
        lights: s.lights.map((l) => `${l.name}:${l.intensity.toFixed(3)}${l.isEnabled() ? '' : '(off)'}`).join(','),
        water: w ? { bump: w.bumpTexture?.level ?? null, u: w.bumpTexture?.uOffset ?? null, v: w.bumpTexture?.vOffset ?? null, roughness: w.roughness, metallic: w.metallic, alpha: w.alpha } : null,
        cameras: (s.activeCameras ?? []).map((c) => `${c.name}@${c.position.x.toFixed(2)},${c.position.y.toFixed(2)},${c.position.z.toFixed(2)}`).join(' '),
        fogMode: s.fogMode,
        fogDensity: s.fogDensity,
      };
    },
    drop(prefix) {
      for (const key of Object.keys(this.store)) if (key.startsWith(prefix)) delete this.store[key];
    },
  };
}

const browser = await puppeteer.launch({
  executablePath: chromePath,
  // CHROME_PATH may point at Puppeteer's chrome-headless-shell (npx @puppeteer/browsers install chrome-headless-shell@<version>),
  // which does not change under the script the way an auto-updating system Chrome does.
  headless: chromePath.includes('chrome-headless-shell') ? 'shell' : true,
  // CS_DUMPIO=1: Chrome's own stderr in the log (why the browser went away, GPU process restarts).
  dumpio: process.env.CS_DUMPIO === '1',
  // One evaluate may wait minutes for a probe on a loaded machine.
  protocolTimeout: 900000,
  args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--window-size=1280,720', '--mute-audio'],
  defaultViewport: { width: 1280, height: 720 },
});

const report = {
  createdAt: new Date().toISOString(),
  method: {
    luminance: 'sRGB (8-bit canvas read-back, after tone mapping) -> linear (IEC 61966-2-1) -> Y = 0.2126R + 0.7152G + 0.0722B',
    contrast: 'C = mean_ROI |Y_with - Y_without| / max(mean_ROI Y_without, BG_FLOOR)',
    ratio: 'C / C(day middle, clear), same object, preset and ROI',
    gate: `spec v2.5 section 7 (2026-12-09): n3 = ROI pixels with |dL*| >= ${DL_MIN}; PASS when n3 - noiseN3 >= ${PIXELS_MIN}, FAIL when n3 + noiseN3 < ${PIXELS_MIN}, otherwise UNVERIFIED. Gated: ${[...GATED].join(', ')}, shadow/main unless dark (sky.night >= 1 or ROI bgY < BG_FLOOR); rows under ${NEAR_FLOOR} px flagged near the floor`,
    ratioReported: `not gated since v2.3 (was: ratio - uncertainty >= ${PASS_MIN}); uncertainty = noiseC/C_ref + ratio * noiseC_ref/C_ref`,
    p95Reported: `p95 of |dL*| in the ROI, the v2.3 gate (>= ${P95_REPORT}), reported only`,
    seed: seedOption || null,
    heldOut,
    informational: 'mean_ROI |L*_with - L*_without| (CIELAB, white Y = 1), ratio against day-clear; not gated',
    roi: 'bounding rectangle (+2 px) of the object world box projected through the camera that draws it; fixed per object and preset',
    BG_FLOOR,
    BG_FLOOR_REASON,
    rainIntensity: `${RAIN} unless the weather says otherwise (rain:0.4)`,
    viewport: '1280x720, device ratio 1, headless Chrome + SwiftShader (WebGL2)',
    stopped: 'skyClock paused (water ripple scroll and rain rings stopped), signClock paused, Babylon render loop stopped; each frame rendered with scene.render(true, true)',
    probes: 'no new sky probe is started while a condition is measured (skyClock holdProbes); the falling rain stands still with the water clocks',
    noise: 'noiseC: the same metric between two frames that should be identical. Same-instant pairs (float, shadow): the object-less frame rendered twice with no time passing. Cross-pass pairs (signs, bite): two object-less (signs) or float-at-rest (bite) frames of the same condition 0.3 s apart with the render loop running in between, which catches what moves on its own (wake rings, rain particles, the character).',
  },
  presets: {},
};

const rows = [];
try {
  for (const quality of qualities) {
    const page = await browser.newPage();
    const errors = [];
    page.on('pageerror', (error) => errors.push(`pageerror: ${error.message}`));
    page.on('console', (msg) => {
      if (msg.type() === 'error') errors.push(msg.text());
    });
    page.on('error', (error) => console.log(`[${quality}] the page crashed: ${error.message}`));
    page.on('framenavigated', (frame) => frame === page.mainFrame() && console.log(`[${quality}] navigated to ${frame.url()} (a reload loses the helper)`));
    await page.evaluateOnNewDocument((level) => {
      localStorage.setItem('ufj.quality', level);
      localStorage.setItem('ufj.controlsHintDone.2', '1');
    }, quality);
    await page.goto(`${base}?fake`, { waitUntil: 'load' });
    await loginIfAsked(page, `${base}?fake`, 'shots01');
    await page.waitForFunction(() => window.__ufjDebug?.game()?.net.state.kind === 'joined' && window.__ufjDebug.game().world.ready && window.__ufjDebug.game().assetsSettled, { timeout: 180000, polling: 250 });
    await page.evaluate(installHelper);
    const env = await page.evaluate(() => window.__cs.init());
    // High: the post-processing pipeline (bloom, FXAA) is loaded on demand a few frames after the
    // scene starts; measuring before it is on would measure a different picture.
    if (quality === 'high') {
      env.pipeline = await page
        // The pipeline named 'look' is the attached one; 'look-warmup' only compiles shaders (lakeScene.ts).
        .waitForFunction(() => (window.__cs.scene.postProcessRenderPipelineManager?.supportedPipelines ?? []).some((p) => p.name === 'look'), { timeout: 60000, polling: 200 })
        .then(() => page.evaluate(() => window.__cs.scene.postProcessRenderPipelineManager.supportedPipelines.map((p) => p.name)))
        .catch(() => null);
      if (!env.pipeline) throw new Error('high: the rendering pipeline never came on');
    }
    if (env.width !== 1280 || env.height !== 720) throw new Error(`canvas is ${env.width}x${env.height}, expected 1280x720`);
    await page.evaluate(() => window.__ufjDebug.fake.setAmbientSignSeconds(0));

    // Times of day: the middle of each period (after its blend window) and the middle of each blend window.
    const periods = env.periods;
    const conditions = [];
    const times = [];
    for (let i = 0; i < periods.length; i++) {
      const p = periods[i];
      const next = periods[(i + 1) % periods.length];
      const prev = periods[(i - 1 + periods.length) % periods.length];
      const end = next.startFrac > p.startFrac ? next.startFrac : next.startFrac + 1;
      times.push({ id: `${prev.id}>${p.id}`, kind: 'blend', dayFrac: p.startFrac + env.blendFrac / 2 });
      times.push({ id: p.id, kind: 'middle', dayFrac: ((p.startFrac + env.blendFrac + end) / 2) % 1 });
    }
    if (dayFracsWanted.length > 0) {
      // Other times of day (held-out set): day/clear stays as the reference.
      const ref = times.find((t) => t.id === 'day');
      times.length = 0;
      times.push(ref);
      for (const f of dayFracsWanted) times.push({ id: `t${f.toFixed(4)}`, kind: heldOut ? 'held-out' : 'chosen', dayFrac: f });
    }
    for (const weather of weathersWanted)
      for (const time of times) conditions.push({ id: `${time.id}/${weather.id}`, time: time.id, kind: time.kind, dayFrac: time.dayFrac, weather: weather.kind, rain: weather.rain });
    const refId = 'day/clear';
    if (!conditions.some((c) => c.id === refId)) conditions.unshift({ id: refId, time: 'day', kind: 'middle', dayFrac: times.find((t) => t.id === 'day').dayFrac, weather: 'clear', rain: 0 });
    // --conditions=day/clear,night/clear limits the run (for trying the script out); day/clear is always kept.
    const only = option('conditions', '');
    if (only) for (let i = conditions.length - 1; i >= 0; i--) if (conditions[i].id !== refId && !only.split(',').includes(conditions[i].id)) conditions.splice(i, 1);
    console.log(`[${quality}] ${env.gpu}; ${conditions.length} conditions: ${times.map((t) => `${t.id}@${t.dayFrac.toFixed(4)}`).join(', ')}`);

    const setSky = async (condition) => {
      const prior = await page.evaluate(() => {
        const s = window.__ufjDebug.sky();
        return { probesMade: s.probesMade, dayFrac: s.dayFrac, cover: s.weather.cover };
      });
      const before = prior.probesMade;
      // SkyLighting re-probes at once only on a jump (skyConfig.probe: 0.01 of a day, 0.25 of cloud cover).
      const jump = Math.abs(condition.dayFrac - prior.dayFrac);
      const coverNext = condition.weather === 'clear' ? 0 : 1;
      // (skyClock below also lets probes start again: the previous condition held them.)
      const expectProbe = Math.min(jump, 1 - jump) > 0.01 || Math.abs(coverNext - prior.cover) > 0.25;
      await page.evaluate((c) => {
        window.__cs.resume();
        window.__ufjDebug.skyClock({ paused: true, dayFrac: c.dayFrac, weather: c.weather, rain: c.rain, holdProbes: false });
      }, condition);
      const ok = expectProbe
        ? await page
            .waitForFunction((n) => window.__ufjDebug.sky().probesMade > n, { timeout: 15000, polling: 50 }, before)
            .then(() => true)
            .catch(() => false)
        : null;
      await page.evaluate(() => window.__cs.frames(12));
      // No new probe while the pairs of this condition are taken (design phase-6-readability 2.8):
      // two renders of one moment must see the same environment.
      await page.evaluate(() => window.__ufjDebug.skyClock({ holdProbes: true }));
      const idleFrom = Date.now();
      await page.waitForFunction(() => window.__ufjDebug.skyIdle(), { timeout: 600000, polling: 50 });
      if (Date.now() - idleFrom > 20000) console.log(`  slow: ${condition.id} waited ${((Date.now() - idleFrom) / 1000).toFixed(0)} s for the sky probe to finish`);
      await page.evaluate(() => window.__cs.frames(4));
      const sky = await page.evaluate(() => {
        const s = window.__ufjDebug.sky();
        return { dayFrac: s.dayFrac, period: s.period, weather: s.weather, night: s.night, lightLevel: s.lightLevel, exposure: s.exposure, adaptation: s.adaptation, illuminance: s.illuminance, skyLight: s.skyLight, moonLight: s.moonLight, sunElevationDeg: s.sunElevationDeg, probesMade: s.probesMade, fallback: s.fallback, clockPaused: s.clockPaused, rainAmount: s.rainAmount };
      });
      if (ok === false) console.log(`  warning: no new sky probe after switching to ${condition.id} (probes before ${before}): ${JSON.stringify(await page.evaluate(() => window.__ufjDebug.sky()))}`);
      if (Math.abs(sky.dayFrac - condition.dayFrac) > 1e-6 || !sky.clockPaused) throw new Error(`sky not applied for ${condition.id}: ${JSON.stringify(sky)}`);
      return { ...sky, newProbe: ok, scene: await page.evaluate(() => window.__cs.state()) };
    };
    const pause = () => page.evaluate(() => window.__cs.pause());
    const resume = () => page.evaluate(() => window.__cs.resume());
    const grab = (key, rois, crops = true, full = false) => page.evaluate((k, r, c, f) => window.__cs.grab(k, r, c, f), key, rois, crops, full);
    const compare = (a, b, roi) => page.evaluate((x, y, r, floor, dlMin) => window.__cs.compare(x, y, r, floor, dlMin), a, b, roi, BG_FLOOR, DL_MIN);
    const saveCrop = (name, crop) => {
      fs.writeFileSync(path.join(outDir, 'crops', `${name}.png`), Buffer.from(crop.png.split(',')[1], 'base64'));
      return { file: `crops/${name}.png`, w: crop.w, h: crop.h, roi: crop.roi };
    };
    const saveFull = (name, dataUrl) => dataUrl && fs.writeFileSync(path.join(outDir, `${name}.png`), Buffer.from(dataUrl.split(',')[1], 'base64'));
    const FULL_AT = new Set(['day/clear', 'night/clear', 'dusk/overcast', 'day/rain', 'night/rain']);
    const results = [];
    const record = (object, view, condition, sky, metric, noise, crops, extra = {}) => {
      const row = { quality, object, view, condition: condition.id, time: condition.time, timeKind: condition.kind, weather: condition.weather, dayFrac: condition.dayFrac, sky, ...metric, noiseC: noise?.C ?? null, noiseP95DL: noise?.p95DL ?? null, noiseN3: noise?.n3 ?? null, crops, ...extra };
      results.push(row);
      rows.push(row);
      console.log(`  ${quality} ${object}/${view} ${condition.id.padEnd(18)} C=${metric.C.toFixed(4)} bgY=${metric.bgY.toFixed(4)} dL*=${metric.meanAbsDL.toFixed(3)} p95dL*=${metric.p95DL.toFixed(2)} n3=${metric.n3} noiseN3=${noise ? noise.n3 : '-'} noiseC=${noise ? noise.C.toFixed(4) : '-'} noiseP95=${noise ? noise.p95DL.toFixed(2) : '-'}`);
    };

    // ---- Signs at 20 m, third-person camera, nothing cast. -------------------------------------
    const signKinds = ['dimples', 'bubbles', 'swirl'].filter((kind) => objectsWanted.has(kind));
    if (signKinds.length > 0) {
      const player = await page.evaluate(() => window.__ufjDebug.game().fishing.player);
      const sx = player.x - 0.2 * SIGN_DISTANCE_M;
      const sz = player.z + Math.sqrt(SIGN_DISTANCE_M ** 2 - (0.2 * SIGN_DISTANCE_M) ** 2);
      await page.evaluate(() => window.__ufjDebug.signClock(false));
      await page.waitForFunction(() => window.__ufjDebug.game().signs.active === 0, { timeout: 20000, polling: 100 });
      await page.evaluate(() => window.__ufjDebug.signClock(true));
      await setSky(conditions.find((c) => c.id === refId));
      const rois = await page.evaluate(
        (kinds, x, z, half) => kinds.map((kind) => ({ id: kind, ...window.__cs.rect('thirdPerson', window.__cs.box(x, z, half[kind], 0, 0.05)) })),
        signKinds,
        sx,
        sz,
        SIGN_HALF_M,
      );
      const center = await page.evaluate((x, z) => window.__ufjDebug.project(x, 0, z), sx, sz);
      console.log(`[${quality}] signs at (${sx.toFixed(1)}, ${sz.toFixed(1)}), screen (${center.x.toFixed(1)}, ${center.y.toFixed(1)}); ROIs ${JSON.stringify(rois.map((r) => [r.id, r.x, r.y, r.w, r.h]))}`);
      const baseSky = {};
      const baseCrops = {};
      const noise = {};
      for (const condition of conditions) {
        const baseFrom = Date.now();
        baseSky[condition.id] = await setSky(condition);
        console.log(`  base ${condition.id} sky set in ${((Date.now() - baseFrom) / 1000).toFixed(1)} s`);
        await pause();
        const shot = await grab(`signs0|${condition.id}`, rois);
        baseCrops[condition.id] = shot.crops;
        await resume();
        await sleep(300);
        await pause();
        await grab(`signs0b|${condition.id}`, rois, false);
        noise[condition.id] = {};
        for (const roi of rois) noise[condition.id][roi.id] = await compare(`signs0b|${condition.id}`, `signs0|${condition.id}`, roi.id);
        const drift = await page.evaluate((x, z) => window.__ufjDebug.project(x, 0, z), sx, sz);
        baseSky[condition.id].driftPx = Math.hypot(drift.x - center.x, drift.y - center.y);
        await resume();
      }
      for (const kind of signKinds) {
        const roi = rois.find((r) => r.id === kind);
        await page.evaluate(() => window.__ufjDebug.signClock(false));
        await page.waitForFunction(() => window.__ufjDebug.game().signs.active === 0, { timeout: 20000, polling: 100 });
        await page.evaluate(() => window.__ufjDebug.signClock(true));
        const shownBefore = await page.evaluate(() => window.__ufjDebug.game().signs.counts.shown);
        await page.evaluate((k, x, z, i) => window.__ufjDebug.fake.emitSign(k, x, z, i), kind, sx, sz, SIGN_INTENSITY);
        await page.waitForFunction((n) => window.__ufjDebug.game().signs.counts.shown > n, { timeout: 20000, polling: 20 }, shownBefore).catch(async (error) => {
          console.log('sign not shown:', JSON.stringify(await page.evaluate(() => ({ signs: window.__ufjDebug.game().signs, stats: window.__ufjDebug.fake.signStats(), player: window.__ufjDebug.game().fishing.player }))));
          throw error;
        });
        await page.evaluate((seconds) => window.__ufjDebug.signClock(true, seconds), SIGN_AT[kind]);
        for (const condition of conditions) {
          const sky = await setSky(condition);
          await pause();
          const shot = await grab(`sign-${kind}|${condition.id}`, [roi], true, FULL_AT.has(condition.id));
          const drift = await page.evaluate((x, z) => window.__ufjDebug.project(x, 0, z), sx, sz);
          await resume();
          const metric = await compare(`sign-${kind}|${condition.id}`, `signs0|${condition.id}`, kind);
          const tag = `${quality}-${kind}-${condition.id.replace(/[/>]/g, '_')}`;
          saveFull(`${tag}-full`, shot.full);
          record(kind, 'main', condition, sky, metric, noise[condition.id][kind], { with: saveCrop(`${tag}-with`, shot.crops[kind]), without: saveCrop(`${tag}-without`, baseCrops[condition.id][kind]) }, {
            roi,
            driftPx: Math.max(Math.hypot(drift.x - center.x, drift.y - center.y), baseSky[condition.id].driftPx),
            pairing: 'sign frame vs object-less frame of the same condition taken in an earlier pass (water clocks stopped throughout)',
          });
        }
      }
      await page.evaluate(() => window.__ufjDebug.signClock(false));
      await page.evaluate(() => window.__cs.drop('sign'));
    }

    // ---- Bottom fishing (Phase 6 C'): the painted rod tip and its bite. ---------------------------
    // tip/inset: the painted tip in the rod-tip inset, same-instant pair (painted tip and its glow stick
    // hidden), reported only. tipbite: the tip as the fake server's scripted dip holds it (at -tipHoldM)
    // vs the tip at rest (earlier pass), in the inset (reported only), in the main view with the
    // "waiting on the bottom" framing and in first person (both gated).
    if (objectsWanted.has('tip') || objectsWanted.has('tipbite')) {
      await setSky(conditions.find((c) => c.id === refId));
      const TIP_MESHES = ['fishing-painted-tip', 'fishing-tip-glow'];
      const selected = () => page.evaluate(() => window.__ufjDebug.game().fishing.bottom.selected);
      for (let i = 0; i < 3 && (await selected()) !== 'bottom'; i++) {
        await page.keyboard.press('KeyB');
        await page.waitForFunction(() => window.__ufjDebug.game().fishing.bottom.selected === 'bottom', { timeout: 4000, polling: 100 }).catch(() => {});
      }
      if ((await selected()) !== 'bottom') throw new Error('bottom: B did not select bottom fishing');
      await page.evaluate(() => window.__ufjDebug.fake.holdAt('waiting'));
      await page.mouse.move(640, 300);
      await page.mouse.down();
      await page.waitForFunction(() => window.__ufjDebug.game().fishing.castPower > 0.995, { timeout: 30000, polling: 10 });
      await page.mouse.up();
      await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase === 2 && window.__ufjDebug.game().fishing.drawn.bottom.resting, { timeout: 30000, polling: 100 });
      await sleep(3500); // the waiting framing eases in
      const at = await page.evaluate(() => {
        const f = window.__ufjDebug.game().fishing;
        return { tip: f.drawn.bottom.tipAtRest, insetKind: f.drawn.insetKind, waitView: f.bottom.waitView, method: f.bottom.method };
      });
      console.log(`[${quality}] bottom: ${JSON.stringify(at)}`);
      if (at.insetKind !== 'tip' || at.method !== 'bottom') throw new Error(`bottom: not drawn as bottom fishing: ${JSON.stringify(at)}`);
      const t = at.tip;
      const maxDip = 0.3;
      const tipBox = await page.evaluate((p) => window.__cs.box(p.x, p.z, 0.2, p.y - 0.2, p.y + 0.06), t);
      const biteBox = await page.evaluate((p, d) => window.__cs.box(p.x, p.z, 0.25, p.y - 0.2 - d, p.y + 0.06), t, maxDip);
      const roisNow = (view) =>
        page.evaluate(
          (tb, bb, v) => [
            ...(v === 'third' ? [{ id: 'tip-inset', ...window.__cs.rect('float-zoom', tb) }, { id: 'tipbite-inset', ...window.__cs.rect('float-zoom', bb) }] : []),
            { id: `tipbite-${v === 'third' ? 'main' : 'first'}`, ...window.__cs.rect('thirdPerson', bb) },
          ],
          tipBox,
          biteBox,
          view,
        );
      const setView = async (want) => {
        if ((await page.evaluate(() => window.__ufjDebug.game().camera.mode)) !== want) await page.keyboard.press('KeyV');
        await sleep(2500);
        const mode = await page.evaluate(() => window.__ufjDebug.game().camera.mode);
        if (mode !== want) throw new Error(`bottom: camera is ${mode}, wanted ${want}`);
      };
      const views = { third: await roisNow('third') };
      await setView('first');
      views.first = await roisNow('first');
      await setView('third');
      console.log(`[${quality}] bottom ROIs ${JSON.stringify(Object.values(views).flat().map((r) => [r.id, r.x, r.y, r.w, r.h]))}`);
      const restNoise = {};
      const restCrops = {};
      // Rest passes: third person (inset + main), then first person.
      for (const view of ['third', 'first']) {
        if (view === 'first') await setView('first');
        for (const condition of conditions) {
          const sky = await setSky(condition);
          await pause();
          const rois = views[view];
          const shot = await grab(`tip1-${view}|${condition.id}`, rois, true, FULL_AT.has(condition.id));
          restCrops[`${view}|${condition.id}`] = shot.crops;
          if (view === 'third' && objectsWanted.has('tip')) {
            await page.evaluate((names) => window.__cs.setVisible(names, false), TIP_MESHES);
            const without = await grab(`tip0-${view}|${condition.id}`, rois);
            await grab(`tip0s-${view}|${condition.id}`, rois, false);
            await page.evaluate((names) => window.__cs.setVisible(names, true), TIP_MESHES);
            const tag = `${quality}-tip-${condition.id.replace(/[/>]/g, '_')}`;
            saveFull(`${tag}-full`, shot.full);
            const metric = await compare(`tip1-${view}|${condition.id}`, `tip0-${view}|${condition.id}`, 'tip-inset');
            const noise = await compare(`tip0s-${view}|${condition.id}`, `tip0-${view}|${condition.id}`, 'tip-inset');
            record('tip', 'inset', condition, sky, metric, noise, { with: saveCrop(`${tag}-inset-with`, shot.crops['tip-inset']), without: saveCrop(`${tag}-inset-without`, without.crops['tip-inset']) }, {
              roi: rois.find((r) => r.id === 'tip-inset'),
              pairing: 'same instant, painted tip and its glow stick hidden for the second frame',
            });
          }
          // 0.3 s later: what moves on its own between passes (noise of the tipbite pair).
          await resume();
          await sleep(300);
          await pause();
          await grab(`tip1b-${view}|${condition.id}`, rois, false);
          await resume();
          for (const r of rois.filter((x) => x.id.startsWith('tipbite'))) restNoise[`${r.id}|${condition.id}`] = await compare(`tip1b-${view}|${condition.id}`, `tip1-${view}|${condition.id}`, r.id);
        }
      }
      if (objectsWanted.has('tipbite')) {
        // The demo bite's timing (strike window 1.8-4.2 s, held in its middle), its deep part at -tipHoldM.
        const d = -tipHoldM;
        await page.evaluate(
          (bt) => window.__ufjDebug.fake.setBite(bt),
          {
            leadTicks: 3,
            keys: [
              { t: 0, dy: 0, dx: 0, tilt: 0 },
              { t: 1.8, dy: 0, dx: 0, tilt: 0 },
              { t: 2.2, dy: d, dx: 0, tilt: 0 },
              { t: 4.2, dy: d, dx: 0, tilt: 0 },
              { t: 4.5, dy: 0, dx: 0, tilt: 0 },
              { t: 4.8, dy: 0, dx: 0, tilt: 0 },
            ],
            windowStartS: 1.8,
            windowEndS: 4.2,
            endS: 4.8,
          },
        );
        await page.evaluate(() => window.__ufjDebug.fake.holdAt('biting'));
        await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase === 3, { timeout: 60000, polling: 50 });
        await page.waitForFunction((th) => window.__ufjDebug.game().fishing.bottom.tipDy < th, { timeout: 30000, polling: 20 }, -Math.min(0.035, tipHoldM * 0.7));
        await sleep(1500);
        const held = await page.evaluate(() => window.__ufjDebug.game().fishing.bottom.tipDy);
        console.log(`[${quality}] tipbite: tip held at ${held.toFixed(3)} m`);
        // Bite passes: first person first (the camera is there), then third person.
        for (const view of ['first', 'third']) {
          if (view === 'third') await setView('third');
          for (const condition of conditions) {
            const sky = await setSky(condition);
            await pause();
            const rois = views[view].filter((r) => r.id.startsWith('tipbite'));
            const shot = await grab(`tipb-${view}|${condition.id}`, rois, true, FULL_AT.has(condition.id));
            await resume();
            const tag = `${quality}-tipbite-${view}-${condition.id.replace(/[/>]/g, '_')}`;
            saveFull(`${tag}-full`, shot.full);
            for (const r of rois) {
              const metric = await compare(`tipb-${view}|${condition.id}`, `tip1-${view}|${condition.id}`, r.id);
              const viewName = r.id.slice('tipbite-'.length);
              record('tipbite', viewName, condition, sky, metric, restNoise[`${r.id}|${condition.id}`], { with: saveCrop(`${tag}-${viewName}-with`, shot.crops[r.id]), without: saveCrop(`${tag}-${viewName}-without`, restCrops[`${view}|${condition.id}`][r.id]) }, {
                roi: r,
                tipDy: held,
                pairing: 'rod tip as the scripted bite holds it vs the tip at rest (earlier pass, same condition, water clocks stopped)',
              });
            }
          }
        }
      }
      await setView('third');
      await page.keyboard.press('KeyR');
      await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase === 0, { timeout: 30000, polling: 100 });
      if (objectsWanted.has('tipbite')) await page.evaluate(() => window.__ufjDebug.fake.resetScript());
      await sleep(3000);
      for (let i = 0; i < 3 && (await selected()) !== 'float'; i++) {
        await page.keyboard.press('KeyB');
        await page.waitForFunction(() => window.__ufjDebug.game().fishing.bottom.selected === 'float', { timeout: 4000, polling: 100 }).catch(() => {});
      }
      await page.evaluate(() => window.__cs.drop('tip'));
    }

    // ---- Float at 25 m (and its bite), then the fish's shadow in the fight. ---------------------
    const needFishing = ['float', 'bite', 'shadow', 'plunge', 'surface'].some((o) => objectsWanted.has(o));
    if (needFishing) {
      await setSky(conditions.find((c) => c.id === refId));
      const castFull = async () => {
        await page.evaluate(() => window.__ufjDebug.fake.holdAt('waiting'));
        await page.mouse.move(640, 300);
        await page.mouse.down();
        await page.waitForFunction(() => window.__ufjDebug.game().fishing.castPower > 0.995, { timeout: 30000, polling: 10 });
        await page.mouse.up();
        await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase === 2, { timeout: 30000, polling: 100 });
        await sleep(3000);
      };
      const holdBite = async () => {
        await page.evaluate(() => window.__ufjDebug.fake.holdAt('biting'));
        await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase === 3, { timeout: 60000, polling: 50 });
        await page.waitForFunction(() => window.__ufjDebug.game().fishing.float.dy < -0.1, { timeout: 30000, polling: 20 });
        await sleep(1500);
        return page.evaluate(() => ({ root: window.__cs.floatRoot(), pose: window.__ufjDebug.game().fishing.float }));
      };
      // First cast: only to learn where the bite takes the float (the bite ROI must cover the motion), then reel in.
      await castFull();
      const learnRest = await page.evaluate(() => window.__cs.floatRoot());
      const learnBite = await holdBite();
      await page.keyboard.press('KeyR');
      await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase === 0, { timeout: 30000, polling: 100 });
      await sleep(4000);
      await castFull();
      const f = await page.evaluate(() => window.__ufjDebug.game().fishing);
      const castM = Math.hypot(f.float.x - f.player.x, f.float.z - f.player.z);
      const rest = await page.evaluate(() => window.__cs.floatRoot());
      if (Math.hypot(rest.x - learnRest.x, rest.z - learnRest.z) > 0.05) throw new Error(`second cast landed elsewhere: ${JSON.stringify([learnRest, rest])}`);
      const dip = { x: learnBite.root.x - learnRest.x, y: learnBite.root.y - learnRest.y, z: learnBite.root.z - learnRest.z, tilt: learnBite.pose.tilt };
      const n = env.night;
      const half = Math.max(n.haloSizeM / 2, 0.05);
      const top = 0.32 + n.stickHeightM / 2 + n.haloSizeM / 2;
      // Float: body bottom (-0.14) to halo top. Bite: the float at rest and where the bite takes it,
      // widened by how far its top leans over (tilt).
      const lean = (top + 0.14) * Math.abs(Math.sin(dip.tilt));
      const floatBox = await page.evaluate((r, h, t) => window.__cs.box(r.x, r.z, h, r.y - 0.14, r.y + t), rest, half, top);
      const biteBox = await page.evaluate(
        (r, d, h, t, l) => [...window.__cs.box(r.x, r.z, h, r.y - 0.14, r.y + t), ...window.__cs.box(r.x + d.x, r.z + d.z, h + l, r.y + d.y - 0.14, r.y + d.y + t)],
        rest,
        dip,
        half,
        top,
        lean,
      );
      console.log(`[${quality}] bite moves the float root by ${JSON.stringify(dip)} (pose ${JSON.stringify(learnBite.pose)})`);
      const floatRois = await page.evaluate(
        (fb, bb) => [
          { id: 'float-main', ...window.__cs.rect('thirdPerson', fb) },
          { id: 'float-inset', ...window.__cs.rect('float-zoom', fb) },
          { id: 'bite-main', ...window.__cs.rect('thirdPerson', bb) },
          { id: 'bite-inset', ...window.__cs.rect('float-zoom', bb) },
        ],
        floatBox,
        biteBox,
      );
      const anchorRois = () => page.evaluate((fb) => [window.__cs.rect('thirdPerson', fb), window.__cs.rect('float-zoom', fb)], floatBox);
      const anchor0 = await anchorRois();
      const driftOf = (a) => Math.max(Math.hypot(a[0].cx - anchor0[0].cx, a[0].cy - anchor0[0].cy), Math.hypot(a[1].cx - anchor0[1].cx, a[1].cy - anchor0[1].cy));
      console.log(`[${quality}] float cast ${castM.toFixed(2)} m, root ${JSON.stringify(rest)}; ROIs ${JSON.stringify(floatRois.map((r) => [r.id, r.x, r.y, r.w, r.h]))}`);
      const FLOAT_MESHES = ['fishing-float-stem', 'fishing-float-tip', 'fishing-float-body', 'fishing-glow-stick', 'fishing-glow-halo'];
      const restCrops = {};
      const restSky = {};
      const floatNoise = {};
      for (const condition of conditions) {
        const sky = await setSky(condition);
        restSky[condition.id] = sky;
        await pause();
        const withShot = await grab(`float1|${condition.id}`, floatRois, true, FULL_AT.has(condition.id));
        await page.evaluate((names) => window.__cs.setVisible(names, false), FLOAT_MESHES);
        const withoutShot = await grab(`float0|${condition.id}`, floatRois);
        await page.evaluate((names) => window.__cs.setVisible(names, true), FLOAT_MESHES);
        // Same instant again, object hidden: what changes between two renders with no time passing (noise of the float pair).
        await page.evaluate((names) => window.__cs.setVisible(names, false), FLOAT_MESHES);
        await grab(`float0s|${condition.id}`, floatRois, false);
        // Float AND line hidden: the reference for checking that nothing else moved before the bite pass.
        await page.evaluate(() => window.__cs.setVisible(['fishing-line'], false));
        await grab(`floatNL|${condition.id}`, floatRois, false);
        await page.evaluate(() => window.__cs.setVisible(['fishing-line'], true));
        await page.evaluate((names) => window.__cs.setVisible(names, true), FLOAT_MESHES);
        const drift = driftOf(await anchorRois());
        // 0.3 s later, float shown: what moves on its own between two passes (noise of the bite pair).
        await resume();
        await sleep(300);
        await pause();
        await grab(`float1b|${condition.id}`, floatRois, false);
        await resume();
        restCrops[condition.id] = withShot.crops;
        restSky[condition.id].driftPx = drift;
        floatNoise[condition.id] = {};
        for (const id of ['float-main', 'float-inset']) floatNoise[condition.id][id] = await compare(`float0s|${condition.id}`, `float0|${condition.id}`, id);
        floatNoise[condition.id].restBite = {};
        for (const id of ['bite-main', 'bite-inset']) floatNoise[condition.id].restBite[id] = await compare(`float1b|${condition.id}`, `float1|${condition.id}`, id);
        if (objectsWanted.has('float')) {
          const tag = `${quality}-float-${condition.id.replace(/[/>]/g, '_')}`;
          saveFull(`${tag}-full`, withShot.full);
          for (const view of ['main', 'inset']) {
            const id = `float-${view}`;
            const metric = await compare(`float1|${condition.id}`, `float0|${condition.id}`, id);
            record('float', view, condition, sky, metric, floatNoise[condition.id][id], { with: saveCrop(`${tag}-${view}-with`, withShot.crops[id]), without: saveCrop(`${tag}-${view}-without`, withoutShot.crops[id]) }, {
              roi: floatRois.find((r) => r.id === id),
              driftPx: drift,
              castM,
              pairing: 'same instant, float meshes (incl. glow stick and halo) hidden for the second frame',
            });
          }
        }
      }

      // Bite: the float pulled down (fake server holds the bite inside its strike window) vs the float at rest above.
      const dipped = await holdBite();
      console.log(`[${quality}] bite: float root ${JSON.stringify(dipped.root)} (rest y ${rest.y.toFixed(3)}), pose ${JSON.stringify(dipped.pose)}`);
      if (Math.hypot(dipped.root.x - rest.x - dip.x, dipped.root.y - rest.y - dip.y, dipped.root.z - rest.z - dip.z) > 0.03) console.log(`  warning: bite pose differs from the learnt one`);
      if (objectsWanted.has('bite')) {
        for (const condition of conditions) {
          const sky = await setSky(condition);
          await pause();
          const shot = await grab(`bite|${condition.id}`, floatRois.filter((r) => r.id.startsWith('bite')), true, FULL_AT.has(condition.id));
          // Validity of a cross-pass pair: the same frame with the float and its line hidden (both move
          // in a bite, and both are part of what the player sees) must match the same frame of the
          // rest pass; anything else that differs changed between the two passes.
          await page.evaluate((names) => window.__cs.setVisible([...names, 'fishing-line'], false), FLOAT_MESHES);
          await grab(`bite0|${condition.id}`, floatRois.filter((r) => r.id.startsWith('bite')), false);
          await page.evaluate((names) => window.__cs.setVisible([...names, 'fishing-line'], true), FLOAT_MESHES);
          saveFull(`${quality}-bite-${condition.id.replace(/[/>]/g, '_')}-full`, shot.full);
          const drift = driftOf(await anchorRois());
          await resume();
          const tag = `${quality}-bite-${condition.id.replace(/[/>]/g, '_')}`;
          for (const view of ['main', 'inset']) {
            const id = `bite-${view}`;
            const metric = await compare(`bite|${condition.id}`, `float1|${condition.id}`, id);
            const backgroundDrift = await compare(`bite0|${condition.id}`, `floatNL|${condition.id}`, id);
            record('bite', view, condition, sky, metric, floatNoise[condition.id].restBite[id], { with: saveCrop(`${tag}-${view}-with`, shot.crops[id]), without: saveCrop(`${tag}-${view}-without`, restCrops[condition.id][id]) }, {
              roi: floatRois.find((r) => r.id === id),
              driftPx: Math.max(drift, restSky[condition.id].driftPx),
              biteMoveM: { x: dipped.root.x - rest.x, y: dipped.root.y - rest.y, z: dipped.root.z - rest.z },
              backgroundDriftC: backgroundDrift?.C ?? null,
              pairing: 'float (and line) as the bite holds it vs the float at rest (earlier pass, same condition, water clocks stopped throughout); backgroundDriftC compares the two passes with float and line hidden',
            });
          }
        }
      }
      // ---- R1 (snakehead): the float dragged under, and back up, each with its rings. ----------
      const plungeObjects = ['plunge', 'surface'].filter((o) => objectsWanted.has(o));
      if (plungeObjects.length > 0) {
        const plunger = speciesData.species.find((sp) => sp.bite.kind === 'plunge');
        if (!plunger) throw new Error('species.json has no plunge species: nothing to show for plunge/surface');
        const b = plunger.bite;
        const underS = (b.underS[0] + b.underS[1]) / 2;
        const t0 = 0.3;
        const pe = t0 + b.plungeS;
        const ue = pe + underS;
        const riseEnd = ue + b.riseS;
        const runEnd = riseEnd + b.runS;
        const side = 1;
        const bite = {
          leadTicks: 3,
          keys: [
            { t: 0, dy: 0, dx: 0, tilt: 0 },
            { t: t0, dy: 0, dx: 0, tilt: 0 },
            { t: pe, dy: -b.plungeDepthM, dx: b.underDriftM * side, tilt: 0 },
            { t: ue, dy: -b.plungeDepthM, dx: b.underDriftM * side, tilt: 0 },
            { t: riseEnd, dy: 0, dx: b.underDriftM * side, tilt: 0 },
            { t: runEnd, dy: -b.runDepthM, dx: b.runDistM * side, tilt: b.runTilt },
            { t: runEnd + 0.25, dy: 0, dx: b.runDistM * side, tilt: 0 },
          ],
          windowStartS: riseEnd,
          windowEndS: runEnd,
          endS: runEnd + 0.25,
        };
        console.log(`[${quality}] plunge bite of ${plunger.id}: under ${underS.toFixed(2)} s at ${b.plungeDepthM} m, back up at ${riseEnd.toFixed(2)} s`);
        // From the float's bottom (and the plunge depth) to the halo's top; wide enough for the largest ring (2.2: radius 1.18 m).
        const ringHalf = 1.2;
        const plungeBox = await page.evaluate((r, h, t, d) => window.__cs.box(r.x, r.z, h, r.y - 0.14 - d, r.y + t), rest, ringHalf, top, b.plungeDepthM);
        const plungeRois = await page.evaluate((pb) => [{ id: 'plunge-main', ...window.__cs.rect('thirdPerson', pb) }, { id: 'plunge-inset', ...window.__cs.rect('float-zoom', pb) }], plungeBox);
        const retrieve = async () => {
          await page.evaluate(() => window.__ufjDebug.fake.holdAt(null));
          await page.keyboard.press('KeyR');
          await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase === 0, { timeout: 30000, polling: 100 });
          await sleep(4000);
        };
        const waitCue = async (kind, before) => {
          await page.waitForFunction((k, n) => window.__ufjDebug.game().fishing.floatCues[k] > n, { timeout: 30000, polling: 10 }, kind, before);
          await sleep(250);
        };
        await retrieve();
        await page.evaluate((bt) => window.__ufjDebug.fake.setBite(bt), bite);
        for (const condition of conditions) {
          const sky = await setSky(condition);
          await page.evaluate(() => window.__ufjDebug.fake.setBiteHoldS(null));
          await castFull();
          const here = await page.evaluate(() => window.__cs.floatRoot());
          if (Math.hypot(here.x - rest.x, here.z - rest.z) > 0.05) throw new Error(`plunge cast landed elsewhere: ${JSON.stringify([rest, here])}`);
          const tag = (o) => `${quality}-${o}-${condition.id.replace(/[/>]/g, '_')}`;
          const counts = await page.evaluate(() => window.__ufjDebug.game().fishing.floatCues);
          // The cue, then the same instant with the rings hidden (the reference), then again (the noise pair).
          const grabCue = async (object) => {
            await pause();
            const shot = await grab(`${object}|${condition.id}`, plungeRois, true, true);
            const state = await page.evaluate(() => ({ root: window.__cs.floatRoot(), pose: window.__ufjDebug.game().fishing.float, rig: window.__ufjDebug.game().fishing.drawn }));
            const rings = await page.evaluate(() => window.__cs.meshNames(/^fishing-ripple-\d+$/));
            await page.evaluate((names) => window.__cs.setVisible(names, false), rings);
            const without = await grab(`${object}0|${condition.id}`, plungeRois, true);
            await grab(`${object}0s|${condition.id}`, plungeRois, false);
            await page.evaluate((names) => window.__cs.setVisible(names, true), rings);
            await resume();
            return { shot, without, state };
          };
          // Under: hold half way through the time under water.
          await page.evaluate((hs) => {
            window.__ufjDebug.fake.setBiteHoldS(hs);
            window.__ufjDebug.fake.holdAt('biting');
          }, (pe + ue) / 2);
          await waitCue('plunge', counts.plunge);
          const under = await grabCue('plunge');
          // Back up: let the bite run on to just after the float surfaced, and hold it there.
          const counts2 = await page.evaluate(() => window.__ufjDebug.game().fishing.floatCues);
          await page.evaluate((hs) => window.__ufjDebug.fake.setBiteHoldS(hs), riseEnd + 1 / 30);
          await waitCue('surface', counts2.surface);
          const up = await grabCue('surface');
          console.log(`[${quality}] ${condition.id}: under ${JSON.stringify(under.state.pose)} rings ${under.state.rig.ripplesVisible}; surfaced ${JSON.stringify(up.state.pose)} rings ${up.state.rig.ripplesVisible}`);
          for (const [object, cue] of [['plunge', under], ['surface', up]]) {
            if (!objectsWanted.has(object)) continue;
            saveFull(`${tag(object)}-full`, cue.shot.full);
            for (const view of ['main', 'inset']) {
              const id = `plunge-${view}`;
              const metric = await compare(`${object}|${condition.id}`, `${object}0|${condition.id}`, id);
              const noise = await compare(`${object}0s|${condition.id}`, `${object}0|${condition.id}`, id);
              record(object, view, condition, sky, metric, noise, { with: saveCrop(`${tag(object)}-${view}-with`, cue.shot.crops[id]), without: saveCrop(`${tag(object)}-${view}-without`, cue.without.crops[id]) }, {
                roi: plungeRois.find((r) => r.id === id),
                floatRoot: cue.state.root,
                pose: cue.state.pose,
                ringsVisible: cue.state.rig.ripplesVisible,
                pairing: `${object === 'plunge' ? 'float held under water' : 'float just back up'}, 0.25 s after the client's '${object}' cue: the same instant with the water rings shown vs hidden (what is measured is the rings); noise: the ring-less frame rendered twice`,
              });
            }
          }
          await retrieve();
        }
        await page.evaluate(() => {
          window.__ufjDebug.fake.resetScript();
          for (const key of ['plunge', 'surface']) window.__cs.drop(key);
        });
        if (objectsWanted.has('shadow')) {
          // The shadow pass below strikes inside a held bite of the demo script.
          await castFull();
          await holdBite();
        }
      }
      await page.evaluate(() => window.__cs.drop('float'));

      if (objectsWanted.has('shadow')) {
        // Strike inside the held window, then hold the fight at its 'landing' stage (fish 6 m out, tired).
        await page.evaluate(() => window.__ufjDebug.fake.holdAt('landing'));
        await page.keyboard.press('Space');
        await page.waitForFunction(() => window.__ufjDebug.game().fishing.phase === 4, { timeout: 30000, polling: 50 });
        await page.waitForFunction(() => window.__ufjDebug.game().fishing.fight.exhausted && window.__ufjDebug.game().fishing.fight.lineOutM < 7, { timeout: 90000, polling: 200 });
        await sleep(2500);
        const shadow = await page.evaluate(() => window.__cs.shadowPos());
        const shadowBox = await page.evaluate((s) => window.__cs.box(s.x, s.z, 0.55, s.y - 0.01, s.y + 0.01), shadow);
        const shadowRoi = await page.evaluate((b) => ({ id: 'shadow', ...window.__cs.rect('thirdPerson', b) }), shadowBox);
        const shadowAnchor = shadowRoi;
        console.log(`[${quality}] fish shadow at ${JSON.stringify(shadow)}; ROI ${JSON.stringify([shadowRoi.x, shadowRoi.y, shadowRoi.w, shadowRoi.h])}`);
        for (const condition of conditions) {
          const sky = await setSky(condition);
          await pause();
          const pos = await page.evaluate(() => window.__cs.shadowPos());
          const withShot = await grab(`shadow1|${condition.id}`, [shadowRoi], true, FULL_AT.has(condition.id));
          await page.evaluate((names) => window.__cs.setVisible(names, false), SHADOW_MESHES);
          const withoutShot = await grab(`shadow0|${condition.id}`, [shadowRoi]);
          await page.evaluate((names) => window.__cs.setVisible(names, true), SHADOW_MESHES);
          const now = await page.evaluate((s) => window.__cs.rect('thirdPerson', window.__cs.box(s.x, s.z, 0.55, s.y - 0.01, s.y + 0.01)), pos);
          // Same instant again, shadow hidden: noise of a same-instant pair.
          await page.evaluate((names) => window.__cs.setVisible(names, false), SHADOW_MESHES);
          await grab(`shadow0b|${condition.id}`, [shadowRoi], false);
          await page.evaluate((names) => window.__cs.setVisible(names, true), SHADOW_MESHES);
          await resume();
          const metric = await compare(`shadow1|${condition.id}`, `shadow0|${condition.id}`, 'shadow');
          const noise = await compare(`shadow0b|${condition.id}`, `shadow0|${condition.id}`, 'shadow');
          const tag = `${quality}-shadow-${condition.id.replace(/[/>]/g, '_')}`;
          saveFull(`${tag}-full`, withShot.full);
          record('shadow', 'main', condition, sky, metric, noise, { with: saveCrop(`${tag}-with`, withShot.crops.shadow), without: saveCrop(`${tag}-without`, withoutShot.crops.shadow) }, {
            roi: shadowRoi,
            driftPx: Math.hypot(now.cx - shadowAnchor.cx, now.cy - shadowAnchor.cy),
            shadowVisibility: pos.visibility,
            pairing: 'same instant, fish shadow mesh hidden for the second frame',
          });
        }
        await page.evaluate(() => window.__cs.drop('shadow'));
      }
      await page.evaluate(() => window.__ufjDebug.fake.holdAt(null));
    }

    // Ratios against day/clear.
    for (const row of results) {
      const ref = results.find((r) => r.object === row.object && r.view === row.view && r.condition === refId);
      row.ratio = ref && ref.C > 0 ? row.C / ref.C : null;
      row.ratioL = ref && ref.meanAbsDL > 0 ? row.meanAbsDL / ref.meanAbsDL : null;
      row.flags = [];
      // Gate (spec day-night-weather.md v2.4 section 7, PLAN.md 16, 2026-12-08): at least PIXELS_MIN pixels
      // of the ROI change by DL_MIN or more between the pair, minus the noise pair's count. The Weber ratio
      // and p95 are reported, not gated. The float at rest in the main view, and the fish's shadow in the
      // dark (full night, or the ROI's water below BG_FLOOR; user decision 2026-12-09), are not gated.
      row.uncertainty = row.ratio === null || !ref ? null : (row.noiseC ?? 0) / ref.C + row.ratio * ((ref.noiseC ?? 0) / ref.C);
      if ((row.noiseC ?? 0) > NOISE_MAX_SHARE * row.C) row.flags.push(`Weber noise above ${NOISE_MAX_SHARE * 100} % of C`);
      const noiseN = row.noiseN3;
      row.gated = GATED.has(`${row.object}/${row.view}`) || (row.object === 'shadow' && !shadowExempt(row));
      if (!row.gated) row.verdict = 'NOT GATED';
      else if (noiseN === null) {
        row.verdict = 'UNVERIFIED';
        row.flags.push('no noise pair');
      } else if (row.n3 - noiseN >= PIXELS_MIN) row.verdict = 'PASS';
      else if (row.n3 + noiseN < PIXELS_MIN) row.verdict = 'FAIL';
      else row.verdict = 'UNVERIFIED';
      row.pass = row.verdict === 'PASS';
      if (row.gated && row.n3 < NEAR_FLOOR && row.verdict !== 'FAIL') row.flags.push(`near the floor: ${row.n3} px < ${NEAR_FLOOR}`);
      if (row.driftPx > 1.5) row.flags.push(`camera moved ${row.driftPx.toFixed(1)} px`);
      if (row.floorUsed) row.flags.push('BG_FLOOR applied');
      if (row.backgroundDriftC != null && row.backgroundDriftC > 0.25 * row.C) row.flags.push(`scene without the float changed between passes: ${row.backgroundDriftC.toFixed(4)} (pair not valid)`);
    }
    report.presets[quality] = { env, conditions, errors, results };
    fs.writeFileSync(path.join(outDir, 'contrast.json'), JSON.stringify(report, null, 1));

    // Contact sheets: one per object and view; rows = weather, columns = time of day.
    const groups = [...new Set(results.map((r) => `${r.object}|${r.view}`))];
    for (const group of groups) {
      const [object, view] = group.split('|');
      const cells = results.filter((r) => r.object === object && r.view === view);
      const scale = cells[0].crops.with.w <= 80 ? 3 : 2;
      const img = (crop) => {
        const src = `data:image/png;base64,${fs.readFileSync(path.join(outDir, crop.file)).toString('base64')}`;
        return `<div class="im" style="width:${crop.w * scale}px;height:${crop.h * scale}px"><img src="${src}" style="width:${crop.w * scale}px;height:${crop.h * scale}px"><i style="left:${crop.roi.x * scale}px;top:${crop.roi.y * scale}px;width:${crop.roi.w * scale - 2}px;height:${crop.roi.h * scale - 2}px"></i></div>`;
      };
      const html = cells
        .map(
          (r) =>
            `<figure class="${r.verdict === 'PASS' ? 'ok' : r.verdict === 'FAIL' ? 'bad' : r.verdict === 'NOT GATED' ? 'ng' : 'unv'}"><div class="pair">${img(r.crops.with)}${img(r.crops.without)}</div><figcaption><b>${r.condition}</b><br>C ${r.C.toFixed(3)} · px |ΔL*|≥${DL_MIN}: ${r.n3} ± ${r.noiseN3 ?? '-'} ${r.verdict}<br>p95 |ΔL*| ${r.p95DL.toFixed(2)}<br>Weber ratio ${r.ratio?.toFixed(2) ?? '-'}<br>bgY ${r.bgY.toFixed(4)} · ΔL* ratio ${r.ratioL?.toFixed(2) ?? '-'}${r.flags.length ? `<br><span class="fl">${r.flags.join('; ')}</span>` : ''}</figcaption></figure>`,
        )
        .join('');
      const sheet = await browser.newPage();
      await sheet.setViewport({ width: 1600, height: 900 });
      await sheet.setContent(
        `<style>body{margin:8px;background:#1b1b1b;color:#eee;font:13px system-ui}h1{font-size:16px;margin:4px 0 8px}.g{display:grid;grid-template-columns:repeat(8,auto);gap:6px}figure{margin:0;padding:4px;border:3px solid}figure.ok{border-color:#2e7d32}figure.bad{border-color:#c62828}figure.unv{border-color:#f9a825}figure.ng{border-color:#777}.pair{display:flex;gap:2px}.im{position:relative}.im img{image-rendering:pixelated;display:block}.im i{position:absolute;border:1px dashed #ff0}.fl{color:#ffb74d}</style><h1>${quality} · ${object} (${view}) · left: with, right: without · yellow: ROI · gate ≥ ${PIXELS_MIN} px with |ΔL*| ≥ ${DL_MIN} (minus noise) · green PASS, red FAIL, amber UNVERIFIED, grey not gated · Weber ratio vs day/clear reported · BG_FLOOR ${BG_FLOOR}</h1><div class="g">${html}</div>`,
        { waitUntil: 'load' },
      );
      await sleep(300);
      await sheet.screenshot({ type: 'png', path: path.join(outDir, `sheet-${quality}-${object}-${view}.png`), fullPage: true });
      await sheet.close();
    }
    if (errors.length > 0) console.log(`[${quality}] page errors: ${JSON.stringify(errors.slice(0, 10))}`);
    await page.close();
  }
} finally {
  await browser.close();
}

// Summary table.
const objects = [...new Set(rows.map((r) => `${r.object}/${r.view}`))];
const mark = { PASS: '', FAIL: '!', UNVERIFIED: '?', 'NOT GATED': '~' };
for (const quality of qualities) {
  const mine = rows.filter((r) => r.quality === quality);
  if (mine.length === 0) continue;
  const conds = [...new Set(mine.map((r) => r.condition))];
  const table = (title, cell) => {
    console.log(`\n${quality}${seedOption ? ` (seed ${seedOption})` : ''}: ${title}`);
    console.log(['condition'.padEnd(22), ...objects.map((o) => o.padEnd(15))].join(''));
    for (const c of conds) console.log([c.padEnd(22), ...objects.map((o) => { const r = mine.find((x) => `${x.object}/${x.view}` === o && x.condition === c); return (r ? cell(r) : '-').padEnd(15); })].join(''));
  };
  table(`pixels with |dL*| >= ${DL_MIN} (gate >= ${PIXELS_MIN}; '!' FAIL, '?' UNVERIFIED, '~' not gated)`, (r) => `${r.n3}${mark[r.verdict]}`);
  table(`p95 |dL*| (v2.3 gate >= ${P95_REPORT}, reported only)`, (r) => r.p95DL.toFixed(2));
  table('Weber ratio C/C(day/clear), not gated', (r) => (r.ratio === null ? '-' : r.ratio.toFixed(2)));
  const count = (v) => mine.filter((r) => r.verdict === v).length;
  console.log(`${quality}: ${count('PASS')} PASS, ${count('FAIL')} FAIL, ${count('UNVERIFIED')} UNVERIFIED, ${count('NOT GATED')} not gated, of ${mine.length} rows`);
  const near = mine.filter((x) => x.flags?.some((f) => f.startsWith('near the floor')));
  console.log(`${quality}: ${near.length} gated rows near the floor (< ${NEAR_FLOOR} px): ${near.map((x) => `${x.object}/${x.view} ${x.condition} ${x.n3}`).join('; ') || 'none'}`);
  for (const r of mine.filter((x) => x.verdict === 'FAIL' || x.verdict === 'UNVERIFIED')) console.log(`  ${r.verdict.padEnd(10)} ${r.object}/${r.view} ${r.condition}: ${r.n3} px with |dL*| >= ${DL_MIN} ± ${r.noiseN3 ?? '-'}, p95 |dL*| ${r.p95DL.toFixed(2)} (bgY ${r.bgY.toFixed(4)}) ${r.flags.join('; ')}`);
  const above = mine.filter((x) => x.ratio !== null && x.ratio > REPORT_ABOVE);
  console.log(`${quality}: ${above.length} rows with Weber ratio > ${REPORT_ABOVE} (not gated): ${above.map((x) => `${x.object}/${x.view} ${x.condition} ${x.ratio.toFixed(2)}`).join('; ') || 'none'}`);
  // Absolute floor of the bite at clear midday (design phase-6-readability 2.2): its mean |dL*| is reported here.
  for (const r of mine.filter((x) => x.object === 'bite' && x.condition === 'day/clear')) console.log(`${quality}: bite/${r.view} day/clear mean |dL*| = ${r.meanAbsDL.toFixed(3)}`);
}
console.log(`\nwritten ${path.join(outDir, 'contrast.json')}`);
