// Machine checks on processed .glb files. Writes assets/_work/<id>/report.json.
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import sharp from 'sharp';
import { NodeIO } from '@gltf-transform/core';
import { ALL_EXTENSIONS } from '@gltf-transform/extensions';
import { outDir, readJson, targetSize, workDir, writeJson } from './manifest.mjs';
import { countTriangles, countVertices, lodFileName, sceneBounds } from './process.mjs';

const require = createRequire(import.meta.url);
const validator = require('gltf-validator');

// Extensions that would force Babylon to fetch a decoder.
const FORBIDDEN_EXTENSIONS = ['KHR_draco_mesh_compression', 'EXT_meshopt_compression', 'KHR_texture_basisu'];

const round = (v, d = 4) => Number(v.toFixed(d));

async function inspectFile(io, file) {
  const bytes = fs.readFileSync(file);
  const report = await validator.validateBytes(new Uint8Array(bytes), {
    uri: path.basename(file),
    format: 'glb',
    maxIssues: 200,
  });
  const doc = await io.readBinary(new Uint8Array(bytes));
  const root = doc.getRoot();
  const textures = [];
  for (const tex of root.listTextures()) {
    const image = tex.getImage();
    const meta = image ? await sharp(Buffer.from(image)).metadata() : {};
    textures.push({
      name: tex.getName(),
      mimeType: tex.getMimeType(),
      width: meta.width ?? 0,
      height: meta.height ?? 0,
      bytes: image?.byteLength ?? 0,
    });
  }
  const b = sceneBounds(doc);
  // Share of vertices within 3% of the height above the lowest point: how well the base sits.
  let low = 0;
  let total = 0;
  const band = b.min[1] + 0.03 * b.size[1];
  for (const mesh of root.listMeshes()) {
    for (const prim of mesh.listPrimitives()) {
      const p = prim.getAttribute('POSITION');
      const el = [0, 0, 0];
      for (let i = 0; i < p.getCount(); i++) {
        if (p.getElement(i, el)[1] <= band) low++;
        total++;
      }
    }
  }
  return {
    groundContact: total ? round(low / total) : 0,
    file: path.basename(file),
    bytes: bytes.byteLength,
    triangles: countTriangles(doc),
    vertices: countVertices(doc),
    meshes: root.listMeshes().length,
    materials: root.listMaterials().length,
    textures,
    extensionsUsed: root.listExtensionsUsed().map((e) => e.extensionName),
    extensionsRequired: root.listExtensionsRequired().map((e) => e.extensionName),
    bounds: { min: b.min.map((v) => round(v)), max: b.max.map((v) => round(v)), size: b.size.map((v) => round(v)) },
    validator: {
      version: report.validatorVersion,
      errors: report.issues.numErrors,
      warnings: report.issues.numWarnings,
      infos: report.issues.numInfos,
      hints: report.issues.numHints,
      messages: report.issues.messages
        .filter((m) => m.severity <= 1)
        .slice(0, 20)
        .map((m) => ({ severity: m.severity, code: m.code, message: m.message, pointer: m.pointer })),
    },
  };
}

export async function checkAsset(asset, ctx) {
  const { budget, manifest } = ctx;
  const failures = [];
  const warnings = [];
  const dir = outDir(asset.id);
  const expected = budget.lods ? [0, ...(manifest.lodRatios ?? [0.5, 0.2]).map((_, i) => i + 1)] : [0];
  const io = new NodeIO().registerExtensions(ALL_EXTENSIONS);

  const lods = [];
  for (const level of expected) {
    const file = path.join(dir, lodFileName(asset.id, level));
    if (!fs.existsSync(file)) {
      failures.push(`Thiếu file LOD${level}: ${path.basename(file)}`);
      continue;
    }
    lods.push({ level, ...(await inspectFile(io, file)) });
  }

  for (const lod of lods) {
    const tag = `LOD${lod.level}`;
    if (lod.validator.errors > 0) failures.push(`${tag}: glTF validator báo ${lod.validator.errors} lỗi`);
    if (lod.validator.warnings > 0) {
      const codes = [...new Set(lod.validator.messages.filter((m) => m.severity === 1).map((m) => m.code))];
      warnings.push(`${tag}: glTF validator báo ${lod.validator.warnings} cảnh báo (${codes.join(', ')})`);
    }
    const bad = lod.extensionsUsed.filter((e) => FORBIDDEN_EXTENSIONS.includes(e));
    if (bad.length) failures.push(`${tag}: dùng extension cần bộ giải mã ngoài: ${bad.join(', ')}`);
    for (const t of lod.textures) {
      if (Math.max(t.width, t.height) > budget.textureSize) {
        failures.push(`${tag}: texture ${t.name} ${t.width}x${t.height} vượt ngân sách ${budget.textureSize}`);
      }
    }
    if (lod.triangles === 0) failures.push(`${tag}: không có tam giác`);
  }

  const lod0 = lods.find((l) => l.level === 0);
  if (lod0) {
    if (lod0.triangles > budget.triangles) {
      failures.push(`LOD0: ${lod0.triangles} tam giác vượt ngân sách ${budget.triangles}`);
    }
    if (lod0.bytes > budget.fileSizeKB * 1024) {
      failures.push(`LOD0: ${Math.round(lod0.bytes / 1024)} KB vượt ngân sách ${budget.fileSizeKB} KB`);
    }

    // Real-world size.
    const tol = manifest.sizeTolerance ?? 0.05;
    const target = targetSize(asset);
    const size = lod0.bounds.size;
    const longest = Math.max(...size);
    if (Math.abs(longest - target.longest) > tol * target.longest) {
      failures.push(`Cạnh dài nhất ${longest.toFixed(3)} m lệch khai báo ${target.longest} m quá ${tol * 100}%`);
    }
    if (target.box) {
      ['x', 'y', 'z'].forEach((axis, i) => {
        // Tolerance relative to the axis, with a 2 cm floor for thin dimensions.
        const allowed = Math.max(tol * target.box[i], 0.02);
        if (Math.abs(size[i] - target.box[i]) > allowed) {
          failures.push(`Kích thước trục ${axis}: ${size[i].toFixed(3)} m, khai báo ${target.box[i]} m`);
        }
      });
    }

    if (lod0.groundContact < 0.01) {
      warnings.push(
        `Đáy không phẳng: chỉ ${(lod0.groundContact * 100).toFixed(1)}% đỉnh nằm sát mặt đất, vật sẽ trông lơ lửng nếu không vùi xuống nền`,
      );
    }

    // Origin at bottom centre.
    const eps = Math.max(0.005, longest * 0.005);
    const { min, max } = lod0.bounds;
    if (Math.abs(min[1]) > eps) failures.push(`Gốc tọa độ không ở đáy: min y = ${min[1]} m`);
    if (Math.abs((min[0] + max[0]) / 2) > eps || Math.abs((min[2] + max[2]) / 2) > eps) {
      failures.push('Gốc tọa độ không ở giữa vật theo x/z');
    }
  }

  // LOD chain.
  const ratios = manifest.lodRatios ?? [0.5, 0.2];
  for (let i = 1; i < lods.length; i++) {
    const prev = lods[i - 1];
    const cur = lods[i];
    if (cur.triangles >= prev.triangles) {
      failures.push(`LOD${cur.level} (${cur.triangles}) không ít tam giác hơn LOD${prev.level} (${prev.triangles})`);
    } else if (lod0) {
      const actual = cur.triangles / lod0.triangles;
      const want = ratios[cur.level - 1];
      if (Math.abs(actual - want) > 0.1) {
        warnings.push(`LOD${cur.level} bằng ${(actual * 100).toFixed(0)}% LOD0, mục tiêu ${want * 100}%`);
      }
    }
  }

  const proc = readJson(path.join(dir, 'process.json'));
  if (proc?.levels?.[0] && proc.levels[0].textureSize < budget.textureSize) {
    warnings.push(
      `Texture LOD0 phải hạ xuống ${proc.levels[0].textureSize}px (WebP q${proc.levels[0].webpQuality}) để vừa ngân sách dung lượng`,
    );
  }
  for (const l of proc?.levels ?? []) {
    if (l.simplifyStage === 'permissive') {
      warnings.push(`LOD${l.level}: giảm lưới phải gộp qua đường nối UV (permissive): texture dễ bị kéo vệt ở đường nối`);
    } else if (l.simplifyStage === 'sloppy') {
      warnings.push(`LOD${l.level}: giảm lưới phải dùng chế độ sloppy (bỏ qua topology): xem kỹ hình khối và UV`);
    } else if (l.simplifyError > 0.05) {
      warnings.push(`LOD${l.level}: sai số giảm lưới ${(l.simplifyError * 100).toFixed(1)}% kích thước vật: xem kỹ hình khối`);
    }
  }

  const report = {
    id: asset.id,
    checkedAt: new Date().toISOString(),
    pass: failures.length === 0,
    failures,
    warnings,
    budget,
    declaredSizeM: asset.sizeM,
    sizeM: lod0?.bounds.size ?? null,
    lods,
    process: proc,
    deviations: manifest.deviations ?? [],
  };
  writeJson(path.join(workDir(asset.id), 'report.json'), report);
  return report;
}
