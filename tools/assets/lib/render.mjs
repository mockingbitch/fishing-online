// Preview renders: headless Chrome + a local Babylon page. Writes PNGs to assets/_review/<id>/
// and assets/_work/<id>/render.json. Any request that leaves localhost is blocked and recorded,
// which doubles as the proof that the .glb loads without a CDN decoder.
import fs from 'node:fs';
import http from 'node:http';
import path from 'node:path';
import sharp from 'sharp';
import { TOOLS_DIR, WORK_DIR, outDir, reviewDir, workDir, writeJson } from './manifest.mjs';
import { lodFileName } from './process.mjs';

const CHROME_CANDIDATES = [
  process.env.CHROME_PATH,
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/google-chrome',
  '/usr/bin/chromium',
].filter(Boolean);
const CHROME_ARGS = ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--window-size=1280,720', '--mute-audio'];
const VIEWS = ['front', 'left', 'right', 'back', 'top', 'close', 'scale'];

async function buildViewer() {
  const out = path.join(WORK_DIR, '.cache', 'viewer.bundle.js');
  const src = path.join(TOOLS_DIR, 'viewer', 'viewer.js');
  const lock = path.join(TOOLS_DIR, 'package-lock.json');
  const fresh =
    fs.existsSync(out) &&
    fs.statSync(out).mtimeMs > fs.statSync(src).mtimeMs &&
    (!fs.existsSync(lock) || fs.statSync(out).mtimeMs > fs.statSync(lock).mtimeMs);
  if (fresh) return out;
  const esbuild = await import('esbuild');
  fs.mkdirSync(path.dirname(out), { recursive: true });
  await esbuild.build({
    entryPoints: [src],
    bundle: true,
    format: 'iife',
    outfile: out,
    absWorkingDir: TOOLS_DIR,
    logLevel: 'error',
    target: 'es2022',
  });
  return out;
}

function startServer(bundle) {
  const types = { '.html': 'text/html', '.js': 'text/javascript', '.glb': 'model/gltf-binary' };
  const server = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://127.0.0.1');
    let file = null;
    if (url.pathname === '/favicon.ico') {
      res.writeHead(204).end();
      return;
    }
    if (url.pathname === '/') file = path.join(TOOLS_DIR, 'viewer', 'index.html');
    else if (url.pathname === '/viewer.bundle.js') file = bundle;
    else {
      const m = /^\/glb\/([a-z0-9-]+)\/([a-z0-9.-]+\.glb)$/.exec(url.pathname);
      if (m) file = path.join(outDir(m[1]), m[2]);
    }
    if (!file || !fs.existsSync(file)) {
      res.writeHead(404).end('not found');
      return;
    }
    res.writeHead(200, { 'Content-Type': types[path.extname(file)] ?? 'application/octet-stream' });
    fs.createReadStream(file).pipe(res);
  });
  return new Promise((resolve) => server.listen(0, '127.0.0.1', () => resolve(server)));
}

/** One browser and one local server shared by a batch of renders. */
export async function openRenderer() {
  const executablePath = CHROME_CANDIDATES.find((p) => fs.existsSync(p));
  if (!executablePath) throw new Error('Không tìm thấy Chrome. Đặt CHROME_PATH tới file chạy của Chrome/Chromium.');
  const puppeteer = (await import('puppeteer-core')).default;
  const bundle = await buildViewer();
  const server = await startServer(bundle);
  const origin = `http://127.0.0.1:${server.address().port}`;
  const browser = await puppeteer.launch({ executablePath, headless: true, args: CHROME_ARGS, protocolTimeout: 120000 });
  return {
    origin,
    browser,
    async close() {
      await browser.close();
      await new Promise((r) => server.close(r));
    },
  };
}

export async function renderAsset(asset, ctx, renderer) {
  const { budget, manifest } = ctx;
  const id = asset.id;
  if (!fs.existsSync(path.join(outDir(id), lodFileName(id, 0)))) {
    throw new Error(`${id}: chưa có file đã xử lý, chạy process trước`);
  }
  const lodLevels = budget.lods ? (manifest.lodRatios ?? [0.5, 0.2]).map((_, i) => i + 1) : [];
  const lodFiles = lodLevels.map((l) => lodFileName(id, l)).filter((f) => fs.existsSync(path.join(outDir(id), f)));
  const dir = reviewDir(id);
  fs.rmSync(dir, { recursive: true, force: true });
  fs.mkdirSync(dir, { recursive: true });

  const page = await renderer.browser.newPage();
  await page.setViewport({ width: 1280, height: 720, deviceScaleFactor: 1 });
  const externalRequests = [];
  const errors = [];
  await page.setRequestInterception(true);
  page.on('request', (req) => {
    const u = req.url();
    if (u.startsWith(renderer.origin) || u.startsWith('data:') || u.startsWith('blob:')) req.continue();
    else {
      externalRequests.push(u);
      req.abort();
    }
  });
  page.on('pageerror', (e) => errors.push(String(e?.message ?? e)));
  page.on('console', (msg) => {
    if (msg.type() === 'error') errors.push(msg.text());
  });

  const result = { id, renderedAt: new Date().toISOString(), ok: false, images: [], externalRequests, errors };
  try {
    await page.goto(renderer.origin + '/', { waitUntil: 'load' });
    await page.waitForFunction('window.__ready === true', { timeout: 60000 });
    result.babylon = await page.evaluate(
      (arg) => window.__load(arg),
      { url: `/glb/${id}/${lodFileName(id, 0)}`, lods: lodFiles.map((f) => `/glb/${id}/${f}`) },
    );
    const views = lodFiles.length ? [...VIEWS, 'lods'] : VIEWS;
    for (const view of views) {
      await page.evaluate((v) => window.__view(v), view);
      const file = path.join(dir, `${view}.png`);
      await page.screenshot({ path: file, type: 'png' });
      // A flat image means the render is empty: flag it instead of trusting the file exists.
      const stats = await sharp(file).stats();
      const contrast = Math.max(...stats.channels.slice(0, 3).map((c) => c.stdev));
      result.images.push({ view, file: `${view}.png`, contrast: Number(contrast.toFixed(2)) });
      if (contrast < 3) errors.push(`Ảnh ${view}.png gần như một màu (độ lệch chuẩn ${contrast.toFixed(2)}): render rỗng?`);
    }
  } catch (e) {
    errors.push(String(e?.message ?? e));
  } finally {
    await page.close();
  }
  result.ok = errors.length === 0 && externalRequests.length === 0 && result.images.length > 0;
  writeJson(path.join(workDir(id), 'render.json'), result);
  return result;
}
