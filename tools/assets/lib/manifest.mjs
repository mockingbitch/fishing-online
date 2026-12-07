// Manifest access and shared paths. assets/manifest.yaml is the source of truth.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import YAML from 'yaml';

const here = path.dirname(fileURLToPath(import.meta.url));
export const TOOLS_DIR = path.resolve(here, '..');
export const ROOT = path.resolve(TOOLS_DIR, '..', '..');
export const ASSETS_DIR = path.join(ROOT, 'assets');
export const MANIFEST_PATH = path.join(ASSETS_DIR, 'manifest.yaml');
export const WORK_DIR = path.join(ASSETS_DIR, '_work');
export const REVIEW_DIR = path.join(ASSETS_DIR, '_review');

export const STATUSES = ['draft', 'generated', 'checked', 'approved', 'rejected'];
export const ASSET_TYPES = ['environments', 'fish', 'equipment', 'characters'];

export const workDir = (id) => path.join(WORK_DIR, id);
export const sourceDir = (id) => path.join(WORK_DIR, id, 'source');
export const outDir = (id) => path.join(WORK_DIR, id, 'out');
export const reviewDir = (id) => path.join(REVIEW_DIR, id);
export const gameDir = (asset) => path.join(ASSETS_DIR, asset.type, asset.id);

export function loadManifest() {
  if (!fs.existsSync(MANIFEST_PATH)) {
    throw new Error(`Không tìm thấy manifest: ${MANIFEST_PATH}`);
  }
  const doc = YAML.parseDocument(fs.readFileSync(MANIFEST_PATH, 'utf8'));
  if (doc.errors.length) throw new Error(`Manifest lỗi cú pháp: ${doc.errors[0].message}`);
  const data = doc.toJS();
  validateManifest(data);
  return { doc, data };
}

function validateManifest(data) {
  const seen = new Set();
  for (const a of data.assets ?? []) {
    if (!/^[a-z0-9]+(-[a-z0-9]+)*$/.test(a.id ?? '')) throw new Error(`id không phải kebab-case: ${a.id}`);
    if (seen.has(a.id)) throw new Error(`id trùng: ${a.id}`);
    seen.add(a.id);
    if (!ASSET_TYPES.includes(a.type)) throw new Error(`${a.id}: type không hợp lệ: ${a.type}`);
    if (!data.budgets?.[a.class]) throw new Error(`${a.id}: class không có trong budgets: ${a.class}`);
    if (!STATUSES.includes(a.status)) throw new Error(`${a.id}: status không hợp lệ: ${a.status}`);
  }
}

/** Resolve "all" or a single id to a list of manifest assets. */
export function selectAssets(data, selector) {
  if (!selector) throw new Error('Thiếu tham số: <id|all>');
  if (selector === 'all') return data.assets;
  const a = data.assets.find((x) => x.id === selector);
  if (!a) throw new Error(`Không có asset "${selector}" trong manifest`);
  return [a];
}

/** Default budget of the asset class, merged with the per-asset override. */
export function budgetFor(data, asset) {
  return { ...data.budgets[asset.class], ...(asset.budget ?? {}) };
}

/** Target box or longest dimension. Returns { box: [x,y,z] | null, longest }. */
export function targetSize(asset) {
  const s = asset.sizeM;
  if (Array.isArray(s) && s.length === 3) return { box: s, longest: Math.max(...s) };
  if (typeof s === 'number') return { box: null, longest: s };
  if (s && typeof s.longest === 'number') return { box: null, longest: s.longest };
  throw new Error(`${asset.id}: sizeM phải là [x, y, z] hoặc { longest: n } theo mét`);
}

/**
 * Patch fields of one asset and write the manifest back, keeping comments.
 * `approved` can never be written by the tools: only a human reviewer sets it.
 */
export function updateAsset(id, patch) {
  if (patch.status === 'approved') {
    throw new Error('Công cụ không được tự chuyển asset sang approved. Người duyệt sửa manifest.');
  }
  const { doc, data } = loadManifest();
  const idx = data.assets.findIndex((a) => a.id === id);
  if (idx < 0) throw new Error(`Không có asset "${id}" trong manifest`);
  for (const [key, value] of Object.entries(patch)) {
    doc.setIn(['assets', idx, ...key.split('.')], value);
  }
  fs.writeFileSync(MANIFEST_PATH, doc.toString({ lineWidth: 0 }));
}

export function readJson(file, fallback = null) {
  try {
    return JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch {
    return fallback;
  }
}

export function writeJson(file, value) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify(value, null, 2) + '\n');
}

export const today = () => new Date().toISOString().slice(0, 10);
