import { FreeCamera } from '@babylonjs/core/Cameras/freeCamera';
import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { Scene } from '@babylonjs/core/scene';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { LakeScene } from './lakeScene';
import { flatChannelZone } from './testing/zones';
import { worldConfig } from './worldConfig';

// The post-processing pipeline (High) is attached only once its shaders are compiled: attached at
// once, a pass whose shader is not ready draws nothing and the canvas kept no new picture for
// ~5 s on SwiftShader (docs/content/backlog.md, "Khung hình đứng khoảng 5 s"). Meanwhile the scene
// draws straight to the canvas with tone mapping in the materials.
describe('LakeScene post-processing warm-up', async () => {
  const zone = await flatChannelZone();
  let engine: NullEngine | null = null;
  let scene: Scene | null = null;
  afterEach(() => {
    scene?.dispose();
    engine?.dispose();
    scene = null;
    engine = null;
    vi.restoreAllMocks();
  });

  const settle = () => new Promise((resolve) => setTimeout(resolve, 0));
  // The manager exists once a pipeline module has registered its scene component.
  const pipelineNames = (s: Scene) => Object.keys((s as unknown as { _postProcessRenderPipelineManager?: { _renderPipelines: Record<string, unknown> } })._postProcessRenderPipelineManager?._renderPipelines ?? {});

  it('compiles the pipeline without cameras first, then attaches it, and leaves nothing after dispose()', async () => {
    engine = new NullEngine();
    scene = new Scene(engine);
    vi.spyOn(console, 'warn').mockImplementation(() => {});
    const camera = new FreeCamera('main', new Vector3(0, 2, -10), scene);
    scene.activeCamera = camera;
    const lake = new LakeScene(scene, zone.world, 'high');
    lake.attachCameras([camera]);
    // Heavy effects wait for the first environment, or heavyEffectsAfterS of frames.
    const step = 0.1;
    for (let t = 0; t <= worldConfig.heavyEffectsAfterS + step; t += step) lake.update(step, 0, 0);
    for (let i = 0; i < 20 && !pipelineNames(scene).includes('look-warmup'); i++) await settle();

    // Warm-up: the shaders exist, nothing is on the camera, tone mapping stays in the materials.
    expect(pipelineNames(scene)).toEqual(['look-warmup']);
    expect(camera._postProcesses.filter(Boolean)).toHaveLength(0);
    expect(scene.imageProcessingConfiguration.applyByPostProcess).toBe(false);
    expect(lake.skyDebug().pipelineOn).toBe(false);
    const onePipeline = engine.postProcesses.length;
    expect(onePipeline).toBeGreaterThan(0);

    // Once ready (at once on a NullEngine, or after pipelineWarmupMaxS) the real pipeline takes over.
    for (let t = 0; t <= worldConfig.pipelineWarmupMaxS + step && !lake.skyDebug().pipelineOn; t += step) {
      lake.update(step, 0, 0);
      await settle();
    }
    expect(lake.skyDebug().pipelineOn).toBe(true);
    expect(pipelineNames(scene)).toEqual(['look']);
    expect(camera._postProcesses.filter(Boolean).length).toBeGreaterThan(0);
    expect(scene.imageProcessingConfiguration.applyByPostProcess).toBe(true);
    // Only the attached pipeline's post-processes remain: the warm-up released its own.
    expect(engine.postProcesses).toHaveLength(onePipeline);

    lake.dispose();
    expect(pipelineNames(scene)).toHaveLength(0);
    expect(engine.postProcesses).toHaveLength(0);
    expect(scene.imageProcessingConfiguration.applyByPostProcess).toBe(false);
  });

  it('drops a warm-up that is still compiling when the pipeline is switched off', async () => {
    engine = new NullEngine();
    scene = new Scene(engine);
    vi.spyOn(console, 'warn').mockImplementation(() => {});
    const camera = new FreeCamera('main', new Vector3(0, 2, -10), scene);
    scene.activeCamera = camera;
    const lake = new LakeScene(scene, zone.world, 'high');
    lake.attachCameras([camera]);
    const step = 0.1;
    for (let t = 0; t <= worldConfig.heavyEffectsAfterS + step; t += step) lake.update(step, 0, 0);
    for (let i = 0; i < 20 && !pipelineNames(scene).includes('look-warmup'); i++) await settle();
    expect(pipelineNames(scene)).toEqual(['look-warmup']);
    lake.debugEffects({ pipeline: false });
    expect(pipelineNames(scene)).toHaveLength(0);
    expect(engine.postProcesses).toHaveLength(0);
    for (let i = 0; i < 5; i++) lake.update(step, 0, 0);
    expect(lake.skyDebug().pipelineOn).toBe(false);
    lake.dispose();
  });
});
