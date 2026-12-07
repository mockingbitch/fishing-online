import { VertexBuffer } from '@babylonjs/core/Buffers/buffer';
import { PBRMaterial } from '@babylonjs/core/Materials/PBR/pbrMaterial';
import { Color3 } from '@babylonjs/core/Maths/math.color';
import { Matrix, Quaternion, Vector3 } from '@babylonjs/core/Maths/math.vector';
import { CreateCylinder } from '@babylonjs/core/Meshes/Builders/cylinderBuilder';
import { CreateIcoSphere } from '@babylonjs/core/Meshes/Builders/icoSphereBuilder';
import { Mesh } from '@babylonjs/core/Meshes/mesh';
import '@babylonjs/core/Meshes/thinInstanceMesh';
import type { Scene } from '@babylonjs/core/scene';
import type { Placement, TreePlacement } from './placement';
import { createRng } from './rng';

/**
 * Procedural stand-ins for vegetation: there are no tree or plant assets yet.
 * Each shape is one merged mesh with baked vertex colours, drawn many times with
 * thin instances, so the whole tree line costs a handful of draw calls.
 */

type Rgb = readonly [number, number, number];

/** Paints a part: `bottom` at its lowest vertex blending to `top` at its highest. */
function paint(mesh: Mesh, bottom: Rgb, top: Rgb): Mesh {
  const positions = mesh.getVerticesData(VertexBuffer.PositionKind);
  if (!positions) throw new Error('vegetation part has no geometry');
  let min = Infinity;
  let max = -Infinity;
  for (let i = 1; i < positions.length; i += 3) {
    min = Math.min(min, positions[i] ?? 0);
    max = Math.max(max, positions[i] ?? 0);
  }
  const colors = new Float32Array((positions.length / 3) * 4);
  for (let v = 0; v < positions.length / 3; v++) {
    const t = max > min ? ((positions[v * 3 + 1] ?? 0) - min) / (max - min) : 0;
    colors[v * 4] = bottom[0] + (top[0] - bottom[0]) * t;
    colors[v * 4 + 1] = bottom[1] + (top[1] - bottom[1]) * t;
    colors[v * 4 + 2] = bottom[2] + (top[2] - bottom[2]) * t;
    colors[v * 4 + 3] = 1;
  }
  mesh.setVerticesData(VertexBuffer.ColorKind, colors);
  return mesh;
}

function merge(name: string, parts: Mesh[]): Mesh {
  const merged = Mesh.MergeMeshes(parts, true, true);
  if (!merged) throw new Error(`could not merge the parts of ${name}`);
  merged.name = name;
  return merged;
}

const BARK: Rgb = [0.2, 0.15, 0.1];
const BARK_TOP: Rgb = [0.3, 0.23, 0.16];

function trunk(scene: Scene, height: number, bottom: number, top: number, from: Rgb = BARK, to: Rgb = BARK_TOP): Mesh {
  const mesh = CreateCylinder('trunk', { height, diameterBottom: bottom, diameterTop: top, tessellation: 7, cap: 0 }, scene);
  mesh.position.y = height / 2;
  return paint(mesh, from, to);
}

/** Spruce-like: a bare trunk and four overlapping cones. */
function buildConifer(scene: Scene): Mesh {
  const parts = [trunk(scene, 3, 0.42, 0.2)];
  const tiers = [
    { y: 2.2, height: 3.4, width: 3.6 },
    { y: 4.0, height: 3.0, width: 2.9 },
    { y: 5.6, height: 2.6, width: 2.1 },
    { y: 7.0, height: 2.2, width: 1.3 },
  ];
  for (const tier of tiers) {
    const cone = CreateCylinder('tier', { height: tier.height, diameterBottom: tier.width, diameterTop: 0, tessellation: 9, cap: 0 }, scene);
    cone.position.y = tier.y + tier.height / 2;
    parts.push(paint(cone, [0.05, 0.13, 0.07], [0.13, 0.27, 0.12]));
  }
  return merge('conifer', parts);
}

/** Squashed, roughened icosphere, so a crown is not a perfect ball. */
function blob(scene: Scene, rng: () => number, radius: number, x: number, y: number, z: number, bottom: Rgb, top: Rgb): Mesh {
  const mesh = CreateIcoSphere('blob', { radius, subdivisions: 2, flat: true }, scene);
  mesh.scaling.set(1 + (rng() - 0.5) * 0.3, 0.72 + rng() * 0.2, 1 + (rng() - 0.5) * 0.3);
  mesh.rotation.set(rng() * 3, rng() * 3, rng() * 3);
  mesh.position.set(x, y, z);
  return paint(mesh, bottom, top);
}

/** Broadleaf: a thick trunk and a crown of five blobs. */
function buildBroadleaf(scene: Scene): Mesh {
  const rng = createRng(101);
  const dark: Rgb = [0.09, 0.2, 0.07];
  const light: Rgb = [0.24, 0.4, 0.14];
  return merge('broadleaf', [
    trunk(scene, 3.6, 0.6, 0.32),
    blob(scene, rng, 2.3, 0, 5.2, 0, dark, light),
    blob(scene, rng, 1.7, 1.6, 4.4, 0.4, dark, light),
    blob(scene, rng, 1.6, -1.4, 4.5, -0.6, dark, light),
    blob(scene, rng, 1.5, 0.2, 4.3, 1.5, dark, light),
    blob(scene, rng, 1.5, -0.3, 6.5, -0.3, dark, light),
  ]);
}

/** Birch-like: a thin pale trunk and a narrow, lighter crown. */
function buildBirch(scene: Scene): Mesh {
  const rng = createRng(202);
  const dark: Rgb = [0.16, 0.28, 0.08];
  const light: Rgb = [0.36, 0.48, 0.16];
  return merge('birch', [
    trunk(scene, 5.2, 0.26, 0.12, [0.55, 0.53, 0.47], [0.72, 0.7, 0.64]),
    blob(scene, rng, 1.3, 0, 5.6, 0, dark, light),
    blob(scene, rng, 1.0, 0.5, 4.5, 0.3, dark, light),
    blob(scene, rng, 1.0, -0.4, 6.8, -0.2, dark, light),
    blob(scene, rng, 0.8, -0.5, 4.2, -0.4, dark, light),
  ]);
}

/** A clump of reed stems, a few of them with a seed head. */
function buildReedClump(scene: Scene): Mesh {
  const rng = createRng(303);
  const parts: Mesh[] = [];
  for (let i = 0; i < 11; i++) {
    const height = 1.5 + rng() * 1.1;
    const stem = CreateCylinder('stem', { height, diameterBottom: 0.05, diameterTop: 0.012, tessellation: 3, cap: 0 }, scene);
    // Move the pivot to the foot of the stem, then lean it outwards from the clump.
    stem.position.y = height / 2;
    stem.bakeCurrentTransformIntoVertices();
    const lean = 0.05 + rng() * 0.16;
    const around = rng() * Math.PI * 2;
    const offset = rng() * 0.45;
    const baseX = Math.cos(around) * offset;
    const baseZ = Math.sin(around) * offset;
    stem.rotation.set(Math.sin(around) * lean, 0, -Math.cos(around) * lean);
    stem.position.set(baseX, 0, baseZ);
    parts.push(paint(stem, [0.2, 0.27, 0.1], [0.5, 0.52, 0.22]));
    if (i % 3 === 0) {
      const head = CreateCylinder('head', { height: 0.22, diameter: 0.07, tessellation: 5 }, scene);
      head.position.set(baseX, height * 0.9, baseZ);
      parts.push(paint(head, [0.22, 0.13, 0.07], [0.28, 0.17, 0.09]));
    }
  }
  return merge('reeds', parts);
}

function foliageMaterial(scene: Scene): PBRMaterial {
  const material = new PBRMaterial('foliage', scene);
  material.albedoColor = new Color3(1, 1, 1);
  material.metallic = 0;
  material.roughness = 0.95;
  // Leaves scatter light; without this the shaded side of a crown goes black.
  material.environmentIntensity = 0.9;
  return material;
}

function instance(mesh: Mesh, placements: readonly (Placement & { shade?: number })[]): void {
  const matrices = new Float32Array(placements.length * 16);
  const colors = new Float32Array(placements.length * 4);
  const scale = new Vector3();
  const rotation = new Quaternion();
  const position = new Vector3();
  const matrix = new Matrix();
  placements.forEach((placement, i) => {
    scale.setAll(placement.scale);
    Quaternion.RotationYawPitchRollToRef(placement.yaw, 0, 0, rotation);
    position.set(placement.x, placement.y, placement.z);
    Matrix.ComposeToRef(scale, rotation, position, matrix);
    matrix.copyToArray(matrices, i * 16);
    const shade = placement.shade ?? 1;
    colors.set([shade, shade, shade * 0.96, 1], i * 4);
  });
  mesh.thinInstanceSetBuffer('matrix', matrices, 16, true);
  mesh.thinInstanceSetBuffer('color', colors, 4, true);
  mesh.thinInstanceRefreshBoundingInfo();
  // The instances ring the whole lake; a per-mesh frustum test would only cost time.
  mesh.alwaysSelectAsActiveMesh = true;
  mesh.isPickable = false;
}

export interface Vegetation {
  /** Meshes that should cast shadows. */
  readonly shadowCasters: readonly Mesh[];
  /** Draws only this share (0..1) of the placed instances. */
  setShare(share: number): void;
}

export const TREE_VARIANTS = 3;

/** Builds the tree line and the reeds. Everything is owned by the scene. */
export function buildVegetation(scene: Scene, trees: readonly TreePlacement[], reeds: readonly Placement[]): Vegetation {
  const material = foliageMaterial(scene);
  const shapes = [buildConifer(scene), buildBroadleaf(scene), buildBirch(scene)];
  const groups = shapes.map((shape, variant) => {
    shape.material = material;
    shape.receiveShadows = true;
    const own = trees.filter((tree) => tree.variant === variant);
    instance(shape, own);
    return { mesh: shape, total: own.length };
  });
  const reedMesh = buildReedClump(scene);
  reedMesh.material = material;
  instance(reedMesh, reeds);
  groups.push({ mesh: reedMesh, total: reeds.length });

  return {
    shadowCasters: shapes,
    setShare(share) {
      for (const group of groups) {
        // Placement order is random (trees) or evenly interleaved (reeds), so dropping the tail thins evenly.
        group.mesh.thinInstanceCount = Math.max(1, Math.round(group.total * share));
      }
    },
  };
}
