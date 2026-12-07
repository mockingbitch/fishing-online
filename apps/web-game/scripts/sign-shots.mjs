// Development tool: screenshots for judging by eye how visible surface signs are, and
// where the reed beds stand. Runs against the in-page fake server (dev server, ?fake).
//   node scripts/sign-shots.mjs <output-dir> [url]
// For each quality preset and each kind of sign it shows one sign at half, three quarters and the edge of viewM (10, 15, 19.5 m)
// out from the player through the third-person camera, saves the whole screen and a crop
// around the sign, and builds one contact sheet per preset (crops enlarged 2x, not smoothed).
// It then walks along the bank to the nearest reed arc and photographs the bed.
import fs from 'node:fs';
import path from 'node:path';
import fishing from '@ufj/game-data/fishing' with { type: 'json' };
import puppeteer from 'puppeteer-core';
import { loginIfAsked } from './lib/account.mjs';

/** How far away the server still sends a sign to a player. */
const viewM = fishing.fishAi.signs.viewM;

const outDir = process.argv[2];
const base = process.argv[3] ?? 'http://localhost:5173/';
if (!outDir) throw new Error('usage: node scripts/sign-shots.mjs <output-dir> [url]');
fs.mkdirSync(outDir, { recursive: true });
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const chromePath = process.env.CHROME_PATH ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';
const CROP = { w: 260, h: 110 };
/**
 * Seconds into a sign at which its picture is taken. The sign's clock is stopped at exactly
 * this moment (a screenshot takes longer than a dimple lives), so the picture shows one real
 * instant of the effect, not its best one: dimples mid-cluster, bubbles mid-patch, a swirl
 * about half spread.
 */
const AT = { dimples: 0.45, bubbles: 1.0, swirl: 1.2 };

const browser = await puppeteer.launch({
  executablePath: chromePath,
  headless: true,
  args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--window-size=1280,720', '--mute-audio', '--allow-file-access-from-files'],
  defaultViewport: { width: 1280, height: 720 },
});
try {
  for (const quality of ['high', 'low']) {
    const page = await browser.newPage();
    const errors = [];
    page.on('pageerror', (error) => errors.push(error.message));
    await page.evaluateOnNewDocument((level) => {
      localStorage.setItem('ufj.quality', level);
      localStorage.setItem('ufj.controlsHintDone.2', '1');
    }, quality);
    await page.goto(`${base}?fake`, { waitUntil: 'load' });
    // Phase 4: only the fake server is used, so no login is needed; should the client put up its
    // login screen anyway, log in with a cookie (needs the Go server) and reload.
    await loginIfAsked(page, `${base}?fake`, 'signs01');
    await page.waitForFunction(() => window.__ufjDebug?.game()?.net.state.kind === 'joined' && window.__ufjDebug.game().world.ready && window.__ufjDebug.game().assetsSettled, { timeout: 90000, polling: 200 });
    await page.evaluate(() => window.__ufjDebug.fake.setAmbientSignSeconds(0));
    await sleep(2000);
    const player = await page.evaluate(() => window.__ufjDebug.game().fishing.player);
    const crops = [];
    const cases = [];
    // Half a metre inside viewM: a sign is only sent to players nearer than that, so this is the far edge.
    const distances = [viewM * 0.5, viewM * 0.75, viewM - 0.5];
    for (const kind of ['dimples', 'bubbles', 'swirl']) for (const distance of distances) cases.push({ kind, distance, intensity: 0.6 });
    cases.push({ kind: 'swirl', distance: viewM * 0.75, intensity: 1 });
    cases.push({ kind: 'swirl', distance: viewM - 0.5, intensity: 1 });
    for (const item of cases) {
      // A little to the left of straight out, so the rod and the hanging float are not in front of it.
      const x = player.x - 0.2 * item.distance;
      const z = player.z + Math.sqrt(item.distance ** 2 - (0.2 * item.distance) ** 2);
      // Let the previous sign die away completely first, then stop the clock.
      await page.evaluate(() => window.__ufjDebug.signClock(false));
      await page.waitForFunction(() => window.__ufjDebug.game().signs.active === 0, { timeout: 15000, polling: 100 });
      await page.evaluate(() => window.__ufjDebug.signClock(true));
      const at = await page.evaluate((px, pz) => window.__ufjDebug.project(px, 0, pz), x, z);
      const shownBefore = await page.evaluate(() => window.__ufjDebug.game().signs.counts.shown);
      await page.evaluate((k, px, pz, i) => window.__ufjDebug.fake.emitSign(k, px, pz, i), item.kind, x, z, item.intensity);
      await page.waitForFunction((n) => window.__ufjDebug.game().signs.counts.shown > n, { timeout: 15000, polling: 20 }, shownBefore);
      await page.evaluate((seconds) => window.__ufjDebug.signClock(true, seconds), item.intensity >= 0.85 ? 0.7 : AT[item.kind]);
      // Two rendered frames, so the stopped state is what is on screen.
      await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => requestAnimationFrame(resolve)))));
      const name = `${quality}-${item.kind}${item.intensity >= 0.85 ? '-spooked' : ''}-${item.distance}m`;
      const clip = { x: Math.round(at.x - CROP.w / 2), y: Math.round(at.y - CROP.h / 2), width: CROP.w, height: CROP.h };
      await page.screenshot({ type: 'png', path: `${outDir}/${name}.png`, clip });
      const state = await page.evaluate(() => window.__ufjDebug.game().signs);
      if (item.distance === viewM - 0.5 || item.intensity >= 0.85) {
        // One whole screen per kind, to see the sign in context.
        await page.screenshot({ type: 'png', path: `${outDir}/${name}-full.png` });
      }
      crops.push({ name, label: `${item.kind}${item.intensity >= 0.85 ? ' (startled, 1.0)' : ''} at ${item.distance} m, ${item.intensity >= 0.85 ? 0.7 : AT[item.kind]} s in`, activeAtShot: state.activeByShape });
      console.log(`${name}: sign at screen (${Math.round(at.x)}, ${Math.round(at.y)}); elements alive right after the picture [small rings, wide rings, bubbles, foam, crescents] = ${JSON.stringify(state.activeByShape)}`);
    }
    // Contact sheet: every crop enlarged twice without smoothing, and an empty patch of water for comparison.
    const at20 = await page.evaluate((px, pz) => window.__ufjDebug.project(px, 0, pz), player.x + 4, player.z + viewM - 1);
    await page.evaluate(() => window.__ufjDebug.signClock(false));
    await page.waitForFunction(() => window.__ufjDebug.game().signs.active === 0, { timeout: 15000, polling: 100 });
    await page.screenshot({ type: 'png', path: `${outDir}/${quality}-empty-20m.png`, clip: { x: Math.round(at20.x - CROP.w / 2), y: Math.round(at20.y - CROP.h / 2), width: CROP.w, height: CROP.h } });
    crops.push({ name: `${quality}-empty-20m`, label: `no sign, water at ${viewM - 1} m` });
    const sheet = await browser.newPage();
    await sheet.setViewport({ width: 3 * (CROP.w * 2 + 16) + 16, height: 4 * (CROP.h * 2 + 44) + 16 });
    const cells = crops
      .map((crop) => `<figure><img src="data:image/png;base64,${fs.readFileSync(path.resolve(outDir, `${crop.name}.png`)).toString('base64')}"><figcaption>${quality}: ${crop.label}</figcaption></figure>`)
      .join('');
    await sheet.setContent(
      `<style>body{margin:8px;background:#222;color:#eee;font:15px system-ui;display:grid;grid-template-columns:repeat(3,auto);gap:8px}figure{margin:0}img{width:${CROP.w * 2}px;height:${CROP.h * 2}px;image-rendering:pixelated;display:block}figcaption{padding:3px 0}</style>${cells}`,
      { waitUntil: 'load' },
    );
    await sleep(500);
    await sheet.screenshot({ type: 'png', path: `${outDir}/${quality}-sheet.png` });
    await sheet.close();

    // The reed bed nearest to the spawn points: walk east along the bank, then look along the shore.
    const reedsAtSpawn = await page.evaluate(() => window.__ufjDebug.reeds());
    await page.keyboard.down('ShiftLeft');
    await page.keyboard.down('KeyD');
    await page.waitForFunction(() => window.__ufjDebug.game().fishing.player.x > 13, { timeout: 60000, polling: 100 }).catch(() => {});
    await page.keyboard.up('KeyD');
    await page.keyboard.up('ShiftLeft');
    await sleep(800);
    // Turn the camera to look along the shore towards the bed (right-button drag; 0.0055 rad per pixel).
    const turn = async (targetYaw) => {
      for (let i = 0; i < 6; i++) {
        const yaw = await page.evaluate(() => window.__ufjDebug.game().cameraYaw);
        const pixels = Math.round((targetYaw - yaw) / 0.0055);
        if (Math.abs(pixels) < 4) return;
        const step = Math.sign(pixels) * (Math.min(500, Math.abs(pixels)) + 8);
        await page.mouse.move(640, 330);
        await page.mouse.down({ button: 'right' });
        await page.mouse.move(640 + step, 330, { steps: 6 });
        await page.mouse.up({ button: 'right' });
        await sleep(300);
      }
    };
    const here = await page.evaluate(() => ({ player: window.__ufjDebug.game().fishing.player, reeds: window.__ufjDebug.reeds() }));
    const nearest = here.reeds.nearest;
    await turn(Math.atan2(nearest.x - here.player.x, nearest.z - here.player.z));
    await sleep(1200);
    const view = await page.evaluate((n) => ({ yaw: window.__ufjDebug.game().cameraYaw, nearestOnScreen: window.__ufjDebug.project(n.x, 0.6, n.z), reeds: window.__ufjDebug.reeds() }), nearest);
    await page.screenshot({ type: 'png', path: `${outDir}/${quality}-reeds.png` });
    console.log(
      `${quality}-reeds: player at (${here.player.x.toFixed(1)}, ${here.player.z.toFixed(1)}), camera yaw ${view.yaw.toFixed(2)}; nearest reed clump at (${nearest.x.toFixed(1)}, ${nearest.z.toFixed(1)}), ${view.reeds.nearest.distanceM.toFixed(1)} m away, in arc ${nearest.arcId}; it is at screen (${Math.round(view.nearestOnScreen.x)}, ${Math.round(view.nearestOnScreen.y)})`,
    );
    console.log(`${quality}-reeds: ${reedsAtSpawn.count} clumps placed, ${view.reeds.drawn} drawn, ${reedsAtSpawn.outsideArcs} outside every arc; per arc ${JSON.stringify(reedsAtSpawn.perArc.map((arc) => `${arc.id} ${arc.fromDeg}-${arc.toDeg}: ${arc.count}`))}`);
    if (errors.length > 0) console.log(`${quality}: page errors ${JSON.stringify(errors)}`);
    await page.close();
  }
} finally {
  await browser.close();
}
