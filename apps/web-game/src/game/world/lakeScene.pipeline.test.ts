import { FreeCamera } from '@babylonjs/core/Cameras/freeCamera';
import { NullEngine } from '@babylonjs/core/Engines/nullEngine';
import { Effect } from '@babylonjs/core/Materials/effect';
import { ImageProcessingPostProcess } from '@babylonjs/core/PostProcesses/imageProcessingPostProcess';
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

  /** A lake on High whose heavy effects have started and whose warm-up pipeline exists. */
  async function warmingLake(hdr: boolean) {
    engine = new NullEngine();
    // NullEngine cannot render to float textures; with hdr the pipeline believes it can.
    if (hdr) engine.getCaps().textureHalfFloatRender = true;
    scene = new Scene(engine);
    vi.spyOn(console, 'warn').mockImplementation(() => {});
    const camera = new FreeCamera('main', new Vector3(0, 2, -10), scene);
    scene.activeCamera = camera;
    const lake = new LakeScene(scene, zone.world, 'high');
    lake.attachCameras([camera]);
    // Heavy effects wait for the first environment, or heavyEffectsAfterS of frames.
    for (let t = 0; t <= worldConfig.heavyEffectsAfterS + step; t += step) lake.update(step, 0, 0);
    for (let i = 0; i < 20 && !pipelineNames(scene).includes('look-warmup'); i++) await settle();
    return { lake, camera, scene, engine };
  }
  const step = 0.1;
  const onCamera = (camera: FreeCamera) => camera._postProcesses.filter(Boolean);

  for (const hdr of [true, false]) {
    it(`compiles the pipeline without cameras first, then attaches it, and leaves nothing after dispose() (hdr ${hdr})`, async () => {
      const { lake, camera, scene, engine } = await warmingLake(hdr);

      // Warm-up: the shaders exist, nothing is on the camera, tone mapping stays in the materials.
      expect(pipelineNames(scene)).toEqual(['look-warmup']);
      expect(onCamera(camera)).toHaveLength(0);
      expect(scene.imageProcessingConfiguration.applyByPostProcess).toBe(false);
      expect(lake.skyDebug().pipelineOn).toBe(false);
      const onePipeline = engine.postProcesses.length;
      expect(onePipeline).toBeGreaterThan(0);

      // Ready at once on a NullEngine: the real pipeline takes over on the next frame.
      lake.update(step, 0, 0);
      expect(lake.skyDebug().pipelineOn).toBe(true);
      expect(pipelineNames(scene)).toEqual(['look']);
      expect(onCamera(camera).length).toBeGreaterThan(0);
      // Tone mapping is applied by the pipeline's pass exactly when that pass is on the camera: with
      // no float render target the pipeline leaves it to the materials, and it must stay there.
      const imageProcessingOnCamera = onCamera(camera).some((pp) => pp instanceof ImageProcessingPostProcess);
      expect(imageProcessingOnCamera).toBe(hdr);
      expect(scene.imageProcessingConfiguration.applyByPostProcess).toBe(imageProcessingOnCamera);
      // Only the attached pipeline's post-processes remain: the warm-up released its own.
      expect(engine.postProcesses).toHaveLength(onePipeline);

      lake.dispose();
      expect(pipelineNames(scene)).toHaveLength(0);
      expect(engine.postProcesses).toHaveLength(0);
      expect(scene.imageProcessingConfiguration.applyByPostProcess).toBe(false);
    });
  }

  it('waits while the shaders compile, and attaches after pipelineWarmupMaxS at most', async () => {
    const notReady = vi.spyOn(ImageProcessingPostProcess.prototype, 'isReady').mockReturnValue(false);
    const { lake, scene } = await warmingLake(true);
    let waited = 0;
    for (; waited + step < worldConfig.pipelineWarmupMaxS; waited += step) lake.update(step, 0, 0);
    expect(lake.skyDebug().pipelineOn).toBe(false);
    expect(pipelineNames(scene)).toEqual(['look-warmup']);
    lake.update(2 * step, 0, 0);
    expect(lake.skyDebug().pipelineOn).toBe(true);
    notReady.mockRestore();
    lake.dispose();
  });

  it('drops the pipeline and reports it when a shader failed to compile', async () => {
    vi.spyOn(Effect.prototype, 'getCompilationError').mockReturnValue('ERROR: 0:1: syntax error');
    const { lake, camera, scene, engine } = await warmingLake(true);
    lake.update(step, 0, 0);
    expect(lake.skyDebug().pipelineOn).toBe(false);
    expect(pipelineNames(scene)).toHaveLength(0);
    expect(engine.postProcesses).toHaveLength(0);
    expect(onCamera(camera)).toHaveLength(0);
    expect(scene.imageProcessingConfiguration.applyByPostProcess).toBe(false);
    expect(lake.status.problems).toContain('post-processing');
    for (let t = 0; t < worldConfig.pipelineWarmupMaxS + 1; t += step) lake.update(step, 0, 0);
    expect(lake.skyDebug().pipelineOn).toBe(false);
    lake.dispose();
  });

  it('drops a warm-up that is still compiling when the pipeline is switched off', async () => {
    const { lake, scene, engine } = await warmingLake(true);
    expect(pipelineNames(scene)).toEqual(['look-warmup']);
    lake.debugEffects({ pipeline: false });
    expect(pipelineNames(scene)).toHaveLength(0);
    expect(engine.postProcesses).toHaveLength(0);
    for (let i = 0; i < 5; i++) lake.update(step, 0, 0);
    expect(lake.skyDebug().pipelineOn).toBe(false);
    lake.dispose();
  });
});
