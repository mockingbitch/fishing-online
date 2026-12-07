// Copy game-ready files flat into a target directory and write its index.json.
// Only files promoted to assets/<type>/<id>/ (i.e. that passed the machine checks) are published.
import fs from 'node:fs';
import path from 'node:path';
import { gameDir, outDir, readJson, workDir, writeJson } from './manifest.mjs';
import { lodFileName } from './process.mjs';

/** Copy checked output from _work into assets/<type>/<id>/. Raw files never go there. */
export function promote(asset) {
  const src = outDir(asset.id);
  const dest = gameDir(asset);
  fs.rmSync(dest, { recursive: true, force: true });
  fs.mkdirSync(dest, { recursive: true });
  const files = fs.readdirSync(src).filter((f) => f.endsWith('.glb'));
  for (const f of files) fs.copyFileSync(path.join(src, f), path.join(dest, f));
  return files;
}

export function demote(asset) {
  fs.rmSync(gameDir(asset), { recursive: true, force: true });
}

export function publish(data, toDir, { includeChecked = false } = {}) {
  const allowed = includeChecked ? ['approved', 'checked'] : ['approved'];
  fs.mkdirSync(toDir, { recursive: true });
  const assets = [];
  const skipped = [];
  let bytes = 0;
  for (const asset of data.assets) {
    if (!allowed.includes(asset.status)) {
      skipped.push({ id: asset.id, reason: `status ${asset.status}` });
      continue;
    }
    const report = readJson(path.join(workDir(asset.id), 'report.json'));
    const dir = gameDir(asset);
    const main = lodFileName(asset.id, 0);
    if (!report?.pass || !fs.existsSync(path.join(dir, main))) {
      skipped.push({ id: asset.id, reason: 'thiếu file game hoặc báo cáo kiểm tra đạt' });
      continue;
    }
    const lods = report.lods.filter((l) => l.level > 0).map((l) => l.file);
    if (lods.some((f) => !fs.existsSync(path.join(dir, f)))) {
      skipped.push({ id: asset.id, reason: 'thiếu file LOD' });
      continue;
    }
    for (const f of [main, ...lods]) {
      fs.copyFileSync(path.join(dir, f), path.join(toDir, f));
      bytes += fs.statSync(path.join(toDir, f)).size;
    }
    assets.push({
      id: asset.id,
      type: asset.type,
      status: asset.status,
      file: main,
      lods,
      sizeM: report.sizeM.map((v) => Number(v.toFixed(3))),
      triangles: report.lods.find((l) => l.level === 0).triangles,
    });
  }
  writeJson(path.join(toDir, 'index.json'), { assets });
  return { assets, skipped, bytes, index: path.join(toDir, 'index.json') };
}
