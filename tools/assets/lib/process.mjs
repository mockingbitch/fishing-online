// Clean and optimise a source model into game-ready .glb files, in pure Node.
// Output: assets/_work/<id>/out/<id>.glb (+ .lod1.glb, .lod2.glb) and process.json.
//
// Hard constraint: output must load in Babylon.js with @babylonjs/loaders without fetching a
// decoder, so no Draco, no Meshopt compression, no KTX2/Basis. Textures are WebP.
import fs from 'node:fs';
import path from 'node:path';
import sharp from 'sharp';
import { Logger, NodeIO } from '@gltf-transform/core';
import { ALL_EXTENSIONS } from '@gltf-transform/extensions';
import {
  cloneDocument,
  dedup,
  getBounds,
  join,
  normals,
  prune,
  compactPrimitive,
  textureCompress,
  transformMesh,
  weld,
} from '@gltf-transform/functions';
import { MeshoptSimplifier } from 'meshoptimizer';
import { outDir, targetSize, writeJson } from './manifest.mjs';
import { sourceEntry } from './providers.mjs';

export const lodFileName = (id, level) => (level === 0 ? `${id}.glb` : `${id}.lod${level}.glb`);

export function countTriangles(doc) {
  let n = 0;
  for (const mesh of doc.getRoot().listMeshes()) {
    for (const prim of mesh.listPrimitives()) {
      const idx = prim.getIndices();
      const pos = prim.getAttribute('POSITION');
      n += Math.floor((idx ? idx.getCount() : pos ? pos.getCount() : 0) / 3);
    }
  }
  return n;
}

export function countVertices(doc) {
  let n = 0;
  for (const mesh of doc.getRoot().listMeshes()) {
    for (const prim of mesh.listPrimitives()) n += prim.getAttribute('POSITION')?.getCount() ?? 0;
  }
  return n;
}

export function sceneBounds(doc) {
  const scene = doc.getRoot().getDefaultScene() ?? doc.getRoot().listScenes()[0];
  const { min, max } = getBounds(scene);
  return { min, max, size: [max[0] - min[0], max[1] - min[1], max[2] - min[2]] };
}

/** Bake every node transform into its mesh and rebuild the scene as flat identity nodes. */
function bakeTransforms(doc) {
  const root = doc.getRoot();
  const scene = root.getDefaultScene() ?? root.listScenes()[0];
  if (!scene) throw new Error('File nguồn không có scene');
  for (const s of root.listScenes()) if (s !== scene) s.dispose();
  for (const a of root.listAnimations()) a.dispose();
  for (const s of root.listSkins()) s.dispose();
  for (const c of root.listCameras()) c.dispose();

  const items = [];
  scene.traverse((node) => {
    const mesh = node.getMesh();
    if (mesh) items.push({ mesh, matrix: node.getWorldMatrix(), name: node.getName() });
  });
  const used = new Set();
  const baked = items.map(({ mesh, matrix, name }) => {
    const m = used.has(mesh) ? mesh.clone() : mesh;
    used.add(mesh);
    transformMesh(m, matrix);
    return { mesh: m, name };
  });
  for (const node of root.listNodes()) node.dispose();
  for (const { mesh, name } of baked) scene.addChild(doc.createNode(name).setMesh(mesh));
  root.setDefaultScene(scene);
  return scene;
}

/** Uniform scale so the longest side matches the target, then origin at bottom centre. */
function fitToSize(doc, longestTarget) {
  const b = sceneBounds(doc);
  const longest = Math.max(...b.size);
  if (!(longest > 0)) throw new Error('Lưới rỗng: kích thước bao bằng 0');
  const s = longestTarget / longest;
  const cx = (b.min[0] + b.max[0]) / 2;
  const cz = (b.min[2] + b.max[2]) / 2;
  // Column-major: scale then translate.
  const m = [s, 0, 0, 0, 0, s, 0, 0, 0, 0, s, 0, -cx * s, -b.min[1] * s, -cz * s, 1];
  for (const mesh of doc.getRoot().listMeshes()) transformMesh(mesh, m);
  return { scale: s, sourceSizeM: b.size };
}

/**
 * Weld vertices that share a position and (within tolerance) UV and normal. Exporters split
 * vertices on float noise in normals or UVs; exact-match welding keeps those splits, and the
 * simplifier then treats half the mesh as locked seams and stalls far above the target.
 * Real UV seams and real hard edges stay split.
 */
function weldLoose(doc, prim) {
  const position = prim.getAttribute('POSITION');
  const count = position.getCount();
  const pos = position.getArray();
  const uv = prim.getAttribute('TEXCOORD_0')?.getArray() ?? null;
  const nor = prim.getAttribute('NORMAL')?.getArray() ?? null;
  const src = prim.getIndices();
  const indices = src ? new Uint32Array(src.getArray()) : Uint32Array.from({ length: count }, (_, i) => i);
  if (prim.listTargets().length || position.getNormalized() || !(pos instanceof Float32Array)) return;

  const remap = new Uint32Array(count);
  const first = [];
  const seen = new Map();
  for (let i = 0; i < count; i++) {
    let key = `${pos[i * 3]},${pos[i * 3 + 1]},${pos[i * 3 + 2]}`;
    if (uv) key += `,${Math.round(uv[i * 2] * 1e4)},${Math.round(uv[i * 2 + 1] * 1e4)}`;
    if (nor) key += `,${Math.round(nor[i * 3] * 50)},${Math.round(nor[i * 3 + 1] * 50)},${Math.round(nor[i * 3 + 2] * 50)}`;
    let v = seen.get(key);
    if (v === undefined) {
      v = first.length;
      first.push(i);
      seen.set(key, v);
    }
    remap[i] = v;
  }
  if (first.length === count) return;

  for (const semantic of prim.listSemantics()) {
    const accessor = prim.getAttribute(semantic);
    const size = accessor.getElementSize();
    const from = accessor.getArray();
    const to = new from.constructor(first.length * size);
    for (let v = 0; v < first.length; v++) {
      for (let c = 0; c < size; c++) to[v * size + c] = from[first[v] * size + c];
    }
    prim.setAttribute(semantic, accessor.clone().setArray(to));
  }
  const out = first.length <= 65535 ? new Uint16Array(indices.length) : new Uint32Array(indices.length);
  for (let i = 0; i < indices.length; i++) out[i] = remap[indices[i]];
  const buffer = doc.getRoot().listBuffers()[0] ?? doc.createBuffer();
  prim.setIndices(doc.createAccessor().setType('SCALAR').setArray(out).setBuffer(buffer));
}

const SIMPLIFY_STAGES = [
  // UV seams and borders respected, UVs weighted in the error metric.
  { name: 'strict', flags: [], error: 0.05 },
  { name: 'strict-unbounded', flags: [], error: 1 },
  // Collapses across UV seams: reaches the target but smears the texture along seams.
  { name: 'permissive', flags: ['Permissive'], error: 1 },
  // Last resort: ignores topology completely. Shape and UVs degrade visibly.
  { name: 'sloppy', sloppy: true, error: 1 },
];

/**
 * Simplify to at most `target` triangles with meshoptimizer, called directly because the
 * glTF-Transform wrapper exposes neither attribute weights nor flags. Every stage starts again
 * from the input indices; the first stage that reaches the target wins.
 */
async function simplifyTo(doc, target) {
  const before = countTriangles(doc);
  if (before <= target) return { before, after: before, error: 0, stage: 'none' };
  const prims = doc.getRoot().listMeshes().flatMap((m) => m.listPrimitives());
  const inputs = prims.map((prim) => {
    const position = prim.getAttribute('POSITION');
    const n = position.getCount();
    const positions = new Float32Array(n * 3);
    const el = [0, 0, 0];
    for (let i = 0; i < n; i++) positions.set(position.getElement(i, el), i * 3);
    const uvAccessor = prim.getAttribute('TEXCOORD_0');
    let uvs = null;
    if (uvAccessor) {
      uvs = new Float32Array(n * 2);
      const e2 = [0, 0];
      for (let i = 0; i < n; i++) uvs.set(uvAccessor.getElement(i, e2), i * 2);
    }
    const src = prim.getIndices();
    const indices = src ? new Uint32Array(src.getArray()) : Uint32Array.from({ length: n }, (_, i) => i);
    return { prim, positions, uvs, indices };
  });

  let best = null;
  for (const stage of SIMPLIFY_STAGES) {
    let total = 0;
    let maxError = 0;
    const outputs = inputs.map(({ positions, uvs, indices }) => {
      // Each primitive gets a share of the target proportional to its triangle count.
      const share = Math.max(3, Math.floor((indices.length / 3 / before) * target * 0.98) * 3);
      if (share >= indices.length) {
        total += indices.length / 3;
        return indices;
      }
      let result;
      if (stage.sloppy) result = MeshoptSimplifier.simplifySloppy(indices, positions, 3, null, share, stage.error);
      else if (uvs) {
        result = MeshoptSimplifier.simplifyWithAttributes(indices, positions, 3, uvs, 2, [1, 1], null, share, stage.error, stage.flags);
      } else result = MeshoptSimplifier.simplify(indices, positions, 3, share, stage.error, stage.flags);
      total += result[0].length / 3;
      maxError = Math.max(maxError, result[1]);
      return result[0];
    });
    best = { outputs, total, stage: stage.name, error: maxError };
    if (total <= target) break;
  }

  const buffer = doc.getRoot().listBuffers()[0] ?? doc.createBuffer();
  inputs.forEach(({ prim }, i) => {
    prim.setIndices(doc.createAccessor().setType('SCALAR').setArray(best.outputs[i]).setBuffer(buffer));
    compactPrimitive(prim);
    const idx = prim.getIndices();
    if (prim.getAttribute('POSITION').getCount() <= 65535 && !(idx.getArray() instanceof Uint16Array)) {
      idx.setArray(new Uint16Array(idx.getArray()));
    }
  });
  await doc.transform(prune({ keepAttributes: true }));
  return { before, after: countTriangles(doc), error: Number(best.error.toFixed(5)), stage: best.stage };
}

async function encode(io, doc, { textureSize, quality }) {
  const copy = cloneDocument(doc);
  copy.setLogger(doc.getLogger());
  await copy.transform(
    textureCompress({ encoder: sharp, targetFormat: 'webp', resize: [textureSize, textureSize], quality, effort: 4 }),
    prune({ keepAttributes: true }),
  );
  return io.writeBinary(copy);
}

/** Lower WebP quality, then texture size, until the file fits the size budget. */
async function encodeWithinBudget(io, doc, textureSize, maxBytes) {
  const steps = [];
  for (let size = textureSize; size >= Math.max(256, textureSize / 4); size /= 2) {
    for (const quality of [85, 75, 65]) steps.push({ textureSize: size, quality });
  }
  let last = null;
  for (const step of steps) {
    const bytes = await encode(io, doc, step);
    last = { bytes, ...step };
    if (bytes.byteLength <= maxBytes) break;
  }
  return last;
}

export async function processAsset(asset, ctx) {
  const { budget, manifest } = ctx;
  const entry = sourceEntry(asset.id);
  if (!entry) throw new Error(`${asset.id}: chưa có file nguồn, chạy fetch trước`);

  await MeshoptSimplifier.ready;
  const io = new NodeIO().registerExtensions(ALL_EXTENSIONS);
  const doc = await io.read(entry);
  doc.setLogger(new Logger(Logger.Verbosity.WARN));

  const sourceTriangles = countTriangles(doc);
  bakeTransforms(doc);

  // Source units. Poly Haven and glTF are metres; other sources can declare a factor.
  const unitScale = asset.source?.unitToMetre ?? 1;
  if (unitScale !== 1) {
    const u = unitScale;
    for (const mesh of doc.getRoot().listMeshes()) transformMesh(mesh, [u, 0, 0, 0, 0, u, 0, 0, 0, 0, u, 0, 0, 0, 0, 1]);
  }
  const target = targetSize(asset);
  const fit = fitToSize(doc, target.longest);

  const missingNormals = doc
    .getRoot()
    .listMeshes()
    .some((m) => m.listPrimitives().some((p) => !p.getAttribute('NORMAL')));
  await doc.transform(dedup(), join({ keepNamed: false }), weld());
  for (const mesh of doc.getRoot().listMeshes()) for (const prim of mesh.listPrimitives()) weldLoose(doc, prim);
  await doc.transform(prune({ keepAttributes: true }));
  if (missingNormals) await doc.transform(normals({ overwrite: false }));

  const lod0 = await simplifyTo(doc, budget.triangles);
  await doc.transform(prune({ keepAttributes: true }), dedup());

  const assetInfo = doc.getRoot().getAsset();
  assetInfo.generator = 'ufj-asset-tools 0.1 (glTF-Transform)';
  if (asset.source?.licence) {
    assetInfo.copyright = `${asset.source.licence} ${asset.source.url ?? asset.source.provider}`;
  }

  const dir = outDir(asset.id);
  fs.rmSync(dir, { recursive: true, force: true });
  fs.mkdirSync(dir, { recursive: true });

  const levels = [];
  const main = await encodeWithinBudget(io, doc, budget.textureSize, budget.fileSizeKB * 1024);
  fs.writeFileSync(path.join(dir, lodFileName(asset.id, 0)), main.bytes);
  levels.push({
    level: 0,
    file: lodFileName(asset.id, 0),
    triangles: lod0.after,
    simplifyError: lod0.error,
    simplifyStage: lod0.stage,
    textureSize: main.textureSize,
    webpQuality: main.quality,
    bytes: main.bytes.byteLength,
  });

  if (budget.lods) {
    const ratios = manifest.lodRatios ?? [0.5, 0.2];
    // Each LOD is simplified from LOD0 and gets half the texture size of the level above.
    for (let i = 0; i < ratios.length; i++) {
      const lodDoc = cloneDocument(doc);
      lodDoc.setLogger(doc.getLogger());
      const r = await simplifyTo(lodDoc, Math.round(lod0.after * ratios[i]));
      await lodDoc.transform(prune({ keepAttributes: true }));
      const textureSize = Math.max(256, main.textureSize / 2 ** (i + 1));
      const bytes = await encode(io, lodDoc, { textureSize, quality: main.quality });
      const file = lodFileName(asset.id, i + 1);
      fs.writeFileSync(path.join(dir, file), bytes);
      levels.push({
        level: i + 1,
        file,
        triangles: r.after,
        simplifyError: r.error,
        simplifyStage: r.stage,
        textureSize,
        webpQuality: main.quality,
        bytes: bytes.byteLength,
      });
    }
  }

  const result = {
    id: asset.id,
    processedAt: new Date().toISOString(),
    source: path.basename(entry),
    sourceTriangles,
    sourceSizeM: fit.sourceSizeM,
    appliedScale: fit.scale,
    normals: missingNormals ? 'computed' : 'kept from source',
    levels,
  };
  writeJson(path.join(dir, 'process.json'), result);
  return result;
}
