import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { Scene } from '@babylonjs/core/scene';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { worldBounds } from '@ufj/game-data/geometry';
import { LakeScene } from './lakeScene';
import { WATER_LEVEL } from './terrain';
import { flatChannelZone } from './testing/zones';
import { worldConfig } from './worldConfig';

// The channel of the flat-channel fixture drawn by the real LakeScene on a NullEngine
// (docs/design/phase-6-river-step0.md section 5): a grey box per solid, exactly over its rectangle,
// a water surface over the channel, and nothing of the boxes left after dispose().
describe('LakeScene on a channel (flat-channel fixture)', async () => {
  const zone = await flatChannelZone();
  const world = zone.world;
  const solids = world.solids ?? [];
  let engine: NullEngine | null = null;
  let scene: Scene | null = null;
  afterEach(() => {
    scene?.dispose();
    engine?.dispose();
    scene = null;
    engine = null;
  });

  const build = () => {
    engine = new NullEngine();
    scene = new Scene(engine);
    // Downloads (ground photos, the sky probe) are not wanted here: no assets are requested.
    vi.spyOn(console, 'warn').mockImplementation(() => {});
    const lake = new LakeScene(scene, world, 'low', zone.reedArcs);
    return { lake, scene };
  };

  it('has at least one solid to draw (the groyne)', () => {
    expect(solids.length).toBeGreaterThan(0);
  });

  it('draws one solid-* box per solid, over its rectangle, and a water surface over the channel', () => {
    const { lake, scene } = build();
    const boxes = scene.meshes.filter((mesh) => mesh.name.startsWith('solid-'));
    expect(boxes.map((mesh) => mesh.name).sort()).toEqual(solids.map((solid) => `solid-${solid.id}`).sort());
    const { originX, originZ } = world.channel;
    for (const solid of solids) {
      const box = boxes.find((mesh) => mesh.name === `solid-${solid.id}`)!;
      box.computeWorldMatrix(true);
      const { minimumWorld: min, maximumWorld: max } = box.getBoundingInfo().boundingBox;
      expect(min.x).toBeCloseTo(originX + solid.rect.sM[0], 5);
      expect(max.x).toBeCloseTo(originX + solid.rect.sM[1], 5);
      expect(min.z).toBeCloseTo(originZ + solid.rect.nM[0], 5);
      expect(max.z).toBeCloseTo(originZ + solid.rect.nM[1], 5);
      expect(max.y).toBeCloseTo(WATER_LEVEL + worldConfig.channel.solidTopM, 5);
      expect(box.material?.name).toBe(`solid-${solid.id}`);
    }
    // No trees or reeds around a channel.
    expect(lake.reedPlacements).toHaveLength(0);

    const water = scene.getMeshByName('water');
    expect(water).not.toBeNull();
    water!.computeWorldMatrix(true);
    const { minimumWorld: wMin, maximumWorld: wMax } = water!.getBoundingInfo().boundingBox;
    const b = worldBounds(world);
    expect(wMin.y).toBeCloseTo(WATER_LEVEL, 6);
    expect(wMin.x).toBeLessThanOrEqual(originX);
    expect(wMax.x).toBeGreaterThanOrEqual(originX + world.channel.lengthM);
    expect(wMin.z).toBeLessThanOrEqual(originZ);
    expect(wMax.z).toBeGreaterThanOrEqual(originZ + world.channel.widthM);
    expect(wMax.x - wMin.x).toBeCloseTo(b.sizeX + 4, 5);
    lake.dispose();
  });

  it('leaves no solid mesh or material after dispose(), and the scene releases the water', () => {
    const { lake, scene } = build();
    lake.dispose();
    expect(scene.meshes.filter((mesh) => mesh.name.startsWith('solid-'))).toHaveLength(0);
    expect(scene.materials.filter((material) => material.name.startsWith('solid-'))).toHaveLength(0);
    // The terrain and the water belong to the scene (lakeScene.ts header): scene.dispose() frees them.
    expect(scene.getMeshByName('water')).not.toBeNull();
    scene.dispose();
    expect(scene.meshes).toHaveLength(0);
    expect(scene.materials).toHaveLength(0);
  });
});
