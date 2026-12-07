// Source providers. Each provider puts raw files into assets/_work/<id>/source/
// and returns { entry, paidCalls, downloaded }, where entry is the model file to process.
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { sourceDir, writeJson, readJson } from './manifest.mjs';

const USER_AGENT = 'asset-pipeline/0.1';

/** fetch with a few retries: transient network failures should not fail a whole batch. */
async function request(url) {
  let lastError = null;
  for (let attempt = 1; attempt <= 3; attempt++) {
    try {
      const res = await fetch(url, { headers: { 'User-Agent': USER_AGENT } });
      if (res.ok) return res;
      lastError = new Error(`GET ${url} -> HTTP ${res.status}`);
      if (res.status < 500 && res.status !== 429) break;
    } catch (e) {
      lastError = new Error(`GET ${url} -> ${e.cause?.code ?? e.cause?.message ?? e.message}`);
    }
    await new Promise((r) => setTimeout(r, 1500 * attempt));
  }
  throw lastError;
}

async function getJson(url) {
  return (await request(url)).json();
}

const md5 = (buf) => crypto.createHash('md5').update(buf).digest('hex');

async function download(url, dest, expectedMd5) {
  if (fs.existsSync(dest) && expectedMd5 && md5(fs.readFileSync(dest)) === expectedMd5) return false;
  const res = await request(url);
  const buf = Buffer.from(await res.arrayBuffer());
  if (expectedMd5 && md5(buf) !== expectedMd5) throw new Error(`Sai md5 khi tải ${url}`);
  fs.mkdirSync(path.dirname(dest), { recursive: true });
  fs.writeFileSync(dest, buf);
  return true;
}

/** Keep downloaded paths inside the source directory. */
function safeJoin(base, rel) {
  const dest = path.resolve(base, rel);
  if (dest !== base && !dest.startsWith(base + path.sep)) throw new Error(`Đường dẫn không an toàn: ${rel}`);
  return dest;
}

/**
 * Poly Haven (CC0). Response shape of /files/<id>, checked against the live API on 2026-12-01:
 *   { gltf: { "1k"|"2k"|"4k"|"8k": { gltf: { url, size, md5,
 *       include: { "<relative path>": { url, size, md5 } } } } }, ... }
 */
async function fetchPolyhaven(asset, ctx) {
  const api = ctx.manifest.providers?.polyhaven?.api ?? 'https://api.polyhaven.com';
  const ref = asset.source.ref;
  const want = asset.source.resolution ?? (ctx.budget.textureSize >= 2048 ? '2k' : '1k');
  const dir = sourceDir(asset.id);
  fs.mkdirSync(dir, { recursive: true });

  const files = await getJson(`${api}/files/${encodeURIComponent(ref)}`);
  const variant = files?.gltf?.[want]?.gltf;
  if (!variant?.url) {
    const have = Object.keys(files?.gltf ?? {}).join(', ') || 'không có';
    throw new Error(`${asset.id}: Poly Haven không có glTF ${want} cho "${ref}" (có: ${have})`);
  }
  const info = await getJson(`${api}/info/${encodeURIComponent(ref)}`);
  writeJson(path.join(dir, 'info.json'), {
    ref,
    name: info.name,
    authors: info.authors,
    polycount: info.polycount,
    dimensionsMm: info.dimensions,
    resolution: want,
    licence: 'CC0-1.0',
  });

  const entry = safeJoin(dir, path.basename(new URL(variant.url).pathname));
  let downloaded = 0;
  let bytes = 0;
  if (await download(variant.url, entry, variant.md5)) downloaded++;
  bytes += variant.size ?? 0;
  for (const [rel, f] of Object.entries(variant.include ?? {})) {
    if (await download(f.url, safeJoin(dir, rel), f.md5)) downloaded++;
    bytes += f.size ?? 0;
  }
  writeJson(path.join(dir, 'source.json'), { provider: 'polyhaven', entry: path.basename(entry), bytes });
  return { entry, downloaded, bytes, paidCalls: 0 };
}

/**
 * AI generation provider. Interface only: no service has been chosen, so no API call is written.
 * A real implementation must be written against the current API documentation of the chosen
 * service, read the key from the environment variable named in manifest.providers.ai.apiKeyEnv,
 * prepend manifest.style to every prompt, save raw output under source/, and return
 * { entry, downloaded, bytes, paidCalls }.
 */
async function fetchAi(asset, ctx) {
  const cfg = ctx.manifest.providers?.ai ?? {};
  const envName = cfg.apiKeyEnv ?? 'ASSET_GEN_API_KEY';
  const hasKey = Boolean(process.env[envName]);
  throw new Error(
    `${asset.id}: chưa cấu hình dịch vụ sinh model bằng AI. ` +
      `manifest.providers.ai.service đang là ${cfg.service ?? 'null'}; ` +
      `biến môi trường ${envName} ${hasKey ? 'đã có giá trị' : 'chưa được đặt'}. ` +
      `Cần người dùng chọn dịch vụ, rồi viết lời gọi API theo tài liệu hiện hành của dịch vụ đó ` +
      `trong tools/assets/lib/providers.mjs (hàm fetchAi). Không có lần gọi trả phí nào được thực hiện.`,
  );
}

const PROVIDERS = { polyhaven: fetchPolyhaven, ai: fetchAi };

export async function fetchSource(asset, ctx) {
  const fn = PROVIDERS[asset.source?.provider];
  if (!fn) throw new Error(`${asset.id}: provider không được hỗ trợ: ${asset.source?.provider}`);
  return fn(asset, ctx);
}

/** Entry model file recorded by the last fetch, or null if nothing was fetched. */
export function sourceEntry(id) {
  const meta = readJson(path.join(sourceDir(id), 'source.json'));
  if (!meta?.entry) return null;
  const p = path.join(sourceDir(id), meta.entry);
  return fs.existsSync(p) ? p : null;
}
