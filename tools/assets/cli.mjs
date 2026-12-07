#!/usr/bin/env node
// Asset pipeline CLI. Usage: node tools/assets/cli.mjs <command> [<id|all>] [options]
import fs from 'node:fs';
import path from 'node:path';
import {
  budgetFor,
  loadManifest,
  readJson,
  selectAssets,
  today,
  updateAsset,
  workDir,
} from './lib/manifest.mjs';

const USAGE = `Dùng: node tools/assets/cli.mjs <lệnh> [<id|all>] [tùy chọn]

  fetch <id|all>      Tải file nguồn vào assets/_work/<id>/source/
  process <id|all>    Dọn, giảm lưới, tạo LOD, nén texture -> assets/_work/<id>/out/
  check <id|all>      Kiểm tra máy -> assets/_work/<id>/report.json
  render <id|all>     Chụp ảnh xem trước -> assets/_review/<id>/
  all <id|all>        fetch -> process -> check -> render, rồi cập nhật trạng thái
  review              Dựng assets/_review/index.html
  publish --to <dir> [--include-checked]
                      Chép file game của asset approved (và checked nếu có cờ) vào <dir>, ghi index.json
`;

const ctxFor = (data, asset) => ({ manifest: data, budget: budgetFor(data, asset) });
const fresh = (id) => loadManifest().data.assets.find((a) => a.id === id);

async function stepFetch(asset, data) {
  const { fetchSource } = await import('./lib/providers.mjs');
  const r = await fetchSource(asset, ctxFor(data, asset));
  const patch = { 'source.fetched': today() };
  if (r.downloaded > 0 || !asset.attempts) patch.attempts = (asset.attempts ?? 0) + 1;
  updateAsset(asset.id, patch);
  console.log(`  fetch: ${r.downloaded} file mới, ${(r.bytes / 1048576).toFixed(1)} MB nguồn, ${r.paidCalls} lần gọi trả phí`);
}

async function stepProcess(asset, data) {
  const { processAsset } = await import('./lib/process.mjs');
  const r = await processAsset(asset, ctxFor(data, asset));
  // New geometry invalidates earlier checks, renders and any earlier human decision.
  fs.rmSync(path.join(workDir(asset.id), 'report.json'), { force: true });
  fs.rmSync(path.join(workDir(asset.id), 'render.json'), { force: true });
  const { demote } = await import('./lib/publish.mjs');
  demote(asset);
  updateAsset(asset.id, { status: 'generated' });
  console.log(
    `  process: ${r.sourceTriangles} tam giác nguồn -> ` +
      r.levels.map((l) => `LOD${l.level} ${l.triangles} (${Math.round(l.bytes / 1024)} KB, ${l.textureSize}px q${l.webpQuality})`).join(', '),
  );
}

async function stepCheck(asset, data) {
  const { checkAsset } = await import('./lib/check.mjs');
  const r = await checkAsset(asset, ctxFor(data, asset));
  console.log(`  check: ${r.pass ? 'ĐẠT' : 'KHÔNG ĐẠT'}`);
  for (const f of r.failures) console.log(`    lỗi: ${f}`);
  for (const w of r.warnings) console.log(`    cảnh báo: ${w}`);
}

async function stepRender(asset, data, renderer) {
  const { renderAsset } = await import('./lib/render.mjs');
  const r = await renderAsset(asset, ctxFor(data, asset), renderer);
  console.log(`  render: ${r.ok ? 'xong' : 'CÓ LỖI'}, ${r.images.length} ảnh`);
  for (const e of r.errors) console.log(`    lỗi: ${e}`);
  for (const u of r.externalRequests) console.log(`    gọi ra ngoài (đã chặn): ${u}`);
}

/**
 * generated -> checked when both the machine check and the render are clean; back to
 * generated when not. Human decisions (approved, rejected) are never changed here.
 */
async function settleStatus(id) {
  const asset = fresh(id);
  const report = readJson(path.join(workDir(id), 'report.json'));
  const render = readJson(path.join(workDir(id), 'render.json'));
  const good = Boolean(report?.pass && render?.ok);
  if (asset.status === 'approved' || asset.status === 'rejected') {
    if (!good) console.log(`  CẢNH BÁO: ${id} đang ${asset.status} nhưng kiểm tra hoặc render không sạch`);
    return;
  }
  if (asset.status === 'draft') return;
  const { promote, demote } = await import('./lib/publish.mjs');
  if (good) {
    promote(asset);
    updateAsset(id, { status: 'checked' });
  } else {
    demote(asset);
    updateAsset(id, { status: 'generated' });
  }
  console.log(`  trạng thái: ${good ? 'checked' : 'generated'}`);
}

async function main() {
  const [command, ...rest] = process.argv.slice(2);
  const flags = new Set(rest.filter((a) => a.startsWith('--')));
  const toIdx = rest.indexOf('--to');
  const toDir = toIdx >= 0 ? rest[toIdx + 1] : null;
  const positional = rest.filter((a, i) => !a.startsWith('--') && !(toIdx >= 0 && i === toIdx + 1));

  if (!command || command === 'help' || flags.has('--help')) {
    console.log(USAGE);
    return 0;
  }
  const { data } = loadManifest();

  if (command === 'review') {
    const { buildReview } = await import('./lib/review.mjs');
    const r = buildReview(data);
    console.log(`Trang duyệt: ${r.file} (${r.cards} asset, ${r.failed} không đạt)`);
    return 0;
  }
  if (command === 'publish') {
    if (!toDir) throw new Error('publish cần --to <dir>');
    const { publish } = await import('./lib/publish.mjs');
    const r = publish(data, path.resolve(toDir), { includeChecked: flags.has('--include-checked') });
    console.log(`Đã xuất ${r.assets.length} asset, ${(r.bytes / 1048576).toFixed(2)} MB -> ${r.index}`);
    for (const s of r.skipped) console.log(`  bỏ qua ${s.id}: ${s.reason}`);
    return 0;
  }

  const steps = {
    fetch: ['fetch'],
    process: ['process'],
    check: ['check'],
    render: ['render'],
    all: ['fetch', 'process', 'check', 'render'],
  }[command];
  if (!steps) {
    console.error(`Lệnh không hợp lệ: ${command}\n\n${USAGE}`);
    return 2;
  }
  const assets = selectAssets(data, positional[0]);
  let renderer = null;
  if (steps.includes('render')) {
    const { openRenderer } = await import('./lib/render.mjs');
    renderer = await openRenderer();
  }
  let failed = 0;
  try {
    for (const listed of assets) {
      console.log(`${listed.id}`);
      try {
        for (const step of steps) {
          const asset = fresh(listed.id);
          const current = loadManifest().data;
          if (step === 'fetch') await stepFetch(asset, current);
          if (step === 'process') await stepProcess(asset, current);
          if (step === 'check') await stepCheck(asset, current);
          if (step === 'render') await stepRender(asset, current, renderer);
        }
        if (steps.includes('check') || steps.includes('render')) await settleStatus(listed.id);
      } catch (e) {
        failed++;
        console.error(`  DỪNG: ${e.message}`);
      }
    }
  } finally {
    if (renderer) await renderer.close();
  }
  return failed ? 1 : 0;
}

main().then(
  (code) => process.exit(code),
  (e) => {
    console.error(e.message);
    process.exit(1);
  },
);
