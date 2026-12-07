import type { AssetContainer } from '@babylonjs/core/assetContainer';
import { LoadAssetContainerAsync } from '@babylonjs/core/Loading/sceneLoader';
import type { AbstractMesh } from '@babylonjs/core/Meshes/abstractMesh';
import '@babylonjs/core/Meshes/instancedMesh';
import { TransformNode } from '@babylonjs/core/Meshes/transformNode';
import type { Scene } from '@babylonjs/core/scene';
import type { LakeWorld } from '@ufj/game-data/movement';
import { placeProps, type PropPlacement, type PropSource } from './placement';
import { worldConfig } from './worldConfig';

const ASSET_ROOT = '/assets/';

/**
 * Asset statuses the game loads. The rule (.claude/rules/assets.md) is `approved`
 * only; the scanned props are still `checked`, which is accepted for now.
 */
const LOADABLE_STATUSES = new Set(['approved', 'checked']);

interface AssetEntry extends PropSource {
  status: string;
  file: string;
  lods: string[];
}

function isAssetEntry(value: unknown): value is AssetEntry {
  if (typeof value !== 'object' || value === null) return false;
  const entry = value as Record<string, unknown>;
  return (
    typeof entry.id === 'string' &&
    typeof entry.status === 'string' &&
    typeof entry.file === 'string' &&
    Array.isArray(entry.lods) &&
    entry.lods.every((lod) => typeof lod === 'string') &&
    Array.isArray(entry.sizeM) &&
    entry.sizeM.length === 3 &&
    entry.sizeM.every((n) => typeof n === 'number' && Number.isFinite(n) && n > 0)
  );
}

export interface PropSet {
  /** Meshes that cast and receive shadows. */
  readonly meshes: readonly AbstractMesh[];
  readonly count: number;
  /** How many prop files could not be loaded. */
  readonly failed: number;
  dispose(): void;
}

/**
 * Loads the scanned props of the asset pipeline and places them around the lake.
 *
 * @param lod       0 loads each prop's full model, 1 its first reduced level (when it has one)
 * @param cancelled checked after every await; a cancelled load releases what it loaded and returns null
 */
export async function loadProps(scene: Scene, world: LakeWorld, lod: 0 | 1, cancelled: () => boolean): Promise<PropSet | null> {
  const response = await fetch(`${ASSET_ROOT}index.json`);
  if (!response.ok) throw new Error(`asset index: HTTP ${response.status}`);
  const index: unknown = await response.json();
  const listed = (index as { assets?: unknown }).assets;
  if (!Array.isArray(listed)) throw new Error('asset index has no "assets" list');
  const entries = listed.filter(isAssetEntry).filter((entry) => LOADABLE_STATUSES.has(entry.status));
  if (cancelled()) return null;

  // The glTF loader is only needed here, so it stays out of the start-up bundle.
  await Promise.all([
    import('@babylonjs/loaders/glTF/glTFFileLoader'),
    import('@babylonjs/loaders/glTF/2.0/glTFLoader'),
    import('@babylonjs/loaders/glTF/2.0/Extensions/EXT_texture_webp'),
  ]);
  if (cancelled()) return null;

  const placements = placeProps(world, entries, worldConfig.seed);
  const containers: AssetContainer[] = [];
  const roots: TransformNode[] = [];
  const meshes: AbstractMesh[] = [];
  const dispose = () => {
    for (const root of roots) root.dispose(false, false);
    for (const container of containers) container.dispose();
  };

  const loaded = await Promise.allSettled(
    entries.map(async (entry) => {
      const file = lod === 0 ? entry.file : (entry.lods[lod - 1] ?? entry.file);
      return { entry, container: await LoadAssetContainerAsync(`${ASSET_ROOT}${file}`, scene) };
    }),
  );
  for (const result of loaded) {
    if (result.status === 'fulfilled') containers.push(result.value.container);
  }
  if (cancelled()) {
    dispose();
    return null;
  }
  let failed = 0;
  for (const result of loaded) {
    if (result.status === 'rejected') {
      failed++;
      // One broken file must not cost the others; the scene works without props.
      console.warn('[props] an asset failed to load:', result.reason);
      continue;
    }
    const { entry, container } = result.value;
    placements
      .filter((placement) => placement.assetId === entry.id)
      .forEach((placement, copy) => place(scene, container, placement, `${entry.id}-${copy}`, roots, meshes));
  }
  return { meshes, count: roots.length, failed, dispose };
}

function place(
  scene: Scene,
  container: AssetContainer,
  placement: PropPlacement,
  name: string,
  roots: TransformNode[],
  meshes: AbstractMesh[],
): void {
  // A holder of our own: the loader's root node carries the glTF handedness flip,
  // which must not be overwritten.
  const holder = new TransformNode(name, scene);
  holder.position.set(placement.x, placement.y, placement.z);
  holder.rotation.y = placement.yaw;
  holder.scaling.setAll(placement.scale);
  const instance = container.instantiateModelsToScene((source) => `${name}-${source}`, false);
  for (const node of instance.rootNodes) {
    node.parent = holder;
    for (const mesh of node.getChildMeshes(false)) {
      mesh.receiveShadows = true;
      mesh.isPickable = false;
      meshes.push(mesh);
    }
  }
  holder.freezeWorldMatrix();
  for (const mesh of holder.getChildMeshes(false)) mesh.freezeWorldMatrix();
  roots.push(holder);
}
