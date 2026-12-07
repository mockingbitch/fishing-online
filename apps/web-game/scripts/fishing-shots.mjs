// Drives one fishing cycle against the in-page fake server (dev server, ?fake) and
// saves screenshots of each stage for a human to look at. Usage:
//   node scripts/fishing-shots.mjs <output-dir> [low|high] [url]
import puppeteer from 'puppeteer-core';
import { loginIfAsked } from './lib/account.mjs';

const outDir = process.argv[2];
const quality = process.argv[3] ?? 'high';
const base = process.argv[4] ?? 'http://localhost:5173/';
if (!outDir) throw new Error('usage: node scripts/fishing-shots.mjs <output-dir> [low|high] [url]');
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const chromePath = process.env.CHROME_PATH ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome';

const browser = await puppeteer.launch({
  executablePath: chromePath,
  headless: true,
  args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--window-size=1280,720', '--mute-audio'],
  defaultViewport: { width: 1280, height: 720 },
});
const errors = [];
try {
  const page = await browser.newPage();
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });
  page.on('pageerror', (error) => errors.push(`pageerror: ${error.message}`));
  await page.evaluateOnNewDocument((level) => {
    localStorage.setItem('ufj.quality', level);
    localStorage.setItem('ufj.controlsHintDone.2', '1');
  }, quality);
  await page.goto(`${base}?fake`, { waitUntil: 'load' });
  // Phase 4: only the fake server is used, so no login is needed; should the client put up its
  // login screen anyway, log in with a cookie (needs the Go server) and reload.
  await loginIfAsked(page, `${base}?fake`, 'shots01');
  const fishing = () => page.evaluate(() => window.__ufjDebug.game()?.fishing ?? null);
  const until = (predicate, arg, timeout = 60000) =>
    page.waitForFunction(predicate, { timeout, polling: 100 }, arg).catch(async (error) => {
      console.log('TIMED OUT waiting for', String(predicate), JSON.stringify(await page.evaluate(() => window.__ufjDebug.game().net)), JSON.stringify(await fishing()), 'errors', JSON.stringify(errors));
      throw error;
    });
  const shot = async (name) => {
    await sleep(600);
    await page.screenshot({ type: 'png', path: `${outDir}/${quality}-${name}.png` });
    const f = await fishing();
    console.log(name, JSON.stringify({ status: f.status, phase: f.phase, float: f.float, fight: f.fight, drawn: f.drawn, result: f.result }));
  };
  await until(() => window.__ufjDebug?.game()?.net.state.kind === 'joined' && window.__ufjDebug.game().assetsSettled && window.__ufjDebug.game().world.ready);
  await sleep(1500);
  await shot('0-idle');

  await page.evaluate(() => window.__ufjDebug.fake.holdAt('waiting'));
  await page.mouse.move(640, 300);
  await page.mouse.down();
  await until(() => window.__ufjDebug.game().fishing.castPower > 0.55);
  await shot('1-charging');
  await page.mouse.up();
  await until(() => window.__ufjDebug.game().fishing.phase === 2);
  await sleep(2500);
  await shot('2-waiting');

  await page.evaluate(() => window.__ufjDebug.fake.holdAt('biting'));
  await until(() => window.__ufjDebug.game().fishing.phase === 3);
  await until(() => window.__ufjDebug.game().fishing.float.dy < -0.1);
  await shot('3-bite');

  await page.evaluate(() => window.__ufjDebug.fake.holdAt('run'));
  await page.keyboard.down('Space');
  await until(() => window.__ufjDebug.game().fishing.phase === 4);
  await until(() => window.__ufjDebug.game().fishing.fight.tensionN > 21);
  await sleep(1500);
  await shot('4-fight');

  await page.evaluate(() => window.__ufjDebug.fake.holdAt('near-break'));
  await until(() => window.__ufjDebug.game().fishing.fight.strain > 0.95);
  await sleep(1500);
  await shot('5-near-break');
  await page.keyboard.up('Space');

  await page.evaluate(() => window.__ufjDebug.fake.holdAt('slack'));
  await until(() => window.__ufjDebug.game().fishing.fight.tensionN < 1);
  await sleep(1500);
  await shot('6-slack');

  await page.evaluate(() => window.__ufjDebug.fake.holdAt('landing'));
  await until(() => window.__ufjDebug.game().fishing.fight.exhausted && window.__ufjDebug.game().fishing.fight.lineOutM < 7);
  await sleep(1500);
  await shot('7-close');

  await page.evaluate(() => window.__ufjDebug.fake.holdAt(null));
  await until(() => window.__ufjDebug.game().fishing.result !== null);
  await shot('8-landed');
  console.log('console errors:', JSON.stringify(errors));
} finally {
  await browser.close();
}
