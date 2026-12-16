import type { Camera } from '@babylonjs/core/Cameras/camera';
import { DirectionalLight } from '@babylonjs/core/Lights/directionalLight';
import { HemisphericLight } from '@babylonjs/core/Lights/hemisphericLight';
import { ShadowGenerator } from '@babylonjs/core/Lights/Shadows/shadowGenerator';
import '@babylonjs/core/Lights/Shadows/shadowGeneratorSceneComponent';
import { ImageProcessingConfiguration } from '@babylonjs/core/Materials/imageProcessingConfiguration';
import { PBRMaterial } from '@babylonjs/core/Materials/PBR/pbrMaterial';
import { RawTexture } from '@babylonjs/core/Materials/Textures/rawTexture';
import { Texture } from '@babylonjs/core/Materials/Textures/texture';
import { Color3, Color4 } from '@babylonjs/core/Maths/math.color';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { AbstractMesh } from '@babylonjs/core/Meshes/abstractMesh';
import { CreateGround } from '@babylonjs/core/Meshes/Builders/groundBuilder';
import { Mesh } from '@babylonjs/core/Meshes/mesh';
import { VertexData } from '@babylonjs/core/Meshes/mesh.vertexData';
import type { DefaultRenderingPipeline } from '@babylonjs/core/PostProcesses/RenderPipeline/Pipelines/defaultRenderingPipeline';
import { Scene } from '@babylonjs/core/scene';
import { isLakeWorld, worldBounds } from '@ufj/game-data/geometry';
import type { ChannelWorld, ZoneWorld } from '@ufj/game-data/movement';
import { CreateBox } from '@babylonjs/core/Meshes/Builders/boxBuilder';
import { QUALITY_PRESETS, type QualityLevel } from '../quality';
import { placeReeds, placeTrees } from './placement';
import { loadProps, type PropSet } from './props';
import { buildChannelTerrainGeometry, buildTerrainGeometry, WATER_LEVEL } from './terrain';
import { buildVegetation, TREE_VARIANTS, type Vegetation } from './vegetation';
import type { RainParticles } from './rain/rainParticles';
import { RainRipplesPlugin } from './rain/rainRipples';
import { SkyDome } from './sky/skyDome';
import { SkyLighting, type SkyLook } from './sky/skyLighting';
import type { WeatherMix } from './sky/worldTime';
import { generateWaterNormals } from './waterNormals';
import { worldConfig } from './worldConfig';

const GROUND_DIFFUSE_URL = '/env/ground_diff.jpg';
const GROUND_NORMAL_URL = '/env/ground_nor.jpg';

const TERRAIN_SEGMENTS = 256;

/** What the UI is told about the scene. A new object is published on every change. */
export interface WorldStatus {
  /** True once the terrain has been drawn at least once. Until then the screen shows no world. */
  readonly ready: boolean;
  /** Parts of the scenery that failed to load, in words a player can read. The game goes on without them. */
  readonly problems: readonly string[];
}
const HORIZON = new Color3(0.5, 0.6, 0.68);

/**
 * The lake as the player sees it: terrain, water, sky, light, trees, reeds and props,
 * all derived from the zone's `world` in game-data. Presentation only.
 *
 * A channel zone (Phase 6 river infrastructure) is drawn as a graybox: its own terrain
 * (terrain.ts), a water rectangle over the channel, a grey box per solid, the same sky and
 * light, and no trees, reeds or props (their placement only knows a lake).
 *
 * Geometry that needs no download is built in the constructor and is drawn at once.
 * The sky is procedural (SkyDome) and so is its light (SkyLighting): sun or moon by the
 * time of day the server announced, and image-based light from a probe of that sky,
 * assigned as the environment only once it exists (a PBR material does not draw while
 * its environment is pending). loadAssets() starts the downloads (ground textures,
 * props); each improves the picture when it arrives and none is needed to play.
 * A failed download, or a sky probe that cannot be made, is logged and reported
 * through `onStatus`.
 *
 * Time of day and weather are set with setTimeOfDay / setWeather and drawn by update(),
 * every frame, without React.
 *
 * A scene that is thrown away at once (React StrictMode) never starts a download.
 *
 * Everything created here belongs to the scene and is released by scene.dispose();
 * dispose() releases what the scene does not own and stops pending loads from
 * touching it.
 */
export class LakeScene {
  private readonly scene: Scene;
  private readonly world: ZoneWorld;
  /** Called whenever the status changes. */
  onStatus: ((status: WorldStatus) => void) | null = null;

  private readonly sun: DirectionalLight;
  private readonly fill: HemisphericLight;
  private currentStatus: WorldStatus = { ready: false, problems: [] };
  /** Downloads started by loadAssets() that have neither finished nor failed. */
  private pendingDownloads = 0;
  private readonly terrain: Mesh;
  private readonly water: Mesh;
  private readonly waterMaterial: PBRMaterial;
  /** Null in a channel: trees and reeds are placed around a lake only. */
  private readonly vegetation: Vegetation | null;
  /** Grey boxes of a channel's solids; empty for a lake. */
  private readonly solids: Mesh[] = [];
  /** Where every reed clump stands, in drawing order. For diagnostics. */
  readonly reedPlacements: readonly { x: number; z: number }[];
  private readonly characterCasters: AbstractMesh[] = [];

  private level: QualityLevel;
  private cameras: Camera[] = [];
  private shadows: ShadowGenerator | null = null;
  private pipeline: DefaultRenderingPipeline | null = null;
  /** The pipeline compiling its shaders without cameras, before the real one is attached (applyPostProcessing). */
  private pipelineWarmup: { pipeline: DefaultRenderingPipeline; attach: () => DefaultRenderingPipeline; waitedS: number } | null = null;
  /** Counts pipeline loads; one that is no longer the newest is dropped. */
  private pipelineRequest = 0;
  private ripples: RawTexture | null = null;
  private props: PropSet | null = null;
  private readonly dome: SkyDome;
  private readonly sky: SkyLighting;
  private readonly rainRipples: RainRipplesPlugin;
  private rainParticles: RainParticles | null = null;
  private rainParticlesTried = false;
  /** Counts particle loads; one that is no longer the newest is dropped. */
  private rainRequest = 0;
  private readonly sunOffset = new Vector3();
  /** Diagnostics: the water's clocks (ripple scroll, rain rings, falling drops) stand still, for pictures. */
  clockPaused = false;
  /** Shadows and post-processing wait for the first sky probe (worldConfig.heavyEffectsAfterS). */
  private heavyDeferred = true;
  private heavyWaitS = 0;
  /** Counts prop loads; a load that is no longer the newest discards its result. */
  private propsRequest = 0;
  private assetsRequested = false;
  private propsSettled = false;
  private disposed = false;

  /**
   * @param reedArcs where the zone's data says reed beds are; they are drawn there and nowhere else
   */
  constructor(scene: Scene, world: ZoneWorld, level: QualityLevel, reedArcs: readonly { fromDeg: number; toDeg: number }[] = []) {
    this.scene = scene;
    this.world = world;
    this.level = level;

    scene.clearColor = new Color4(HORIZON.r, HORIZON.g, HORIZON.b, 1);
    // Exponential fog: its density follows the air's visibility (SkyLighting).
    scene.fogMode = Scene.FOGMODE_EXP;
    scene.fogColor = HORIZON.clone();
    scene.fogDensity = 3.912 / 20000;

    // Filmic tone mapping, in every quality preset.
    const image = scene.imageProcessingConfiguration;
    image.toneMappingEnabled = true;
    image.toneMappingType = ImageProcessingConfiguration.TONEMAPPING_ACES;
    image.exposure = 0.92;
    image.contrast = 1.12;

    // The sun (the moon at night) does the shadows; the sky light fills. SkyLighting sets both every frame.
    const fill = new HemisphericLight('fill', new Vector3(0, 1, 0), scene);
    fill.diffuse = new Color3(0.82, 0.9, 1);
    fill.groundColor = new Color3(0.3, 0.32, 0.26);
    this.fill = fill;
    this.sun = new DirectionalLight('sun', new Vector3(-0.45, -0.8, 0.4).normalize(), scene);
    this.sun.intensity = 4.2;
    this.sun.direction.scaleToRef(-worldConfig.shadows.lightDistanceM, this.sunOffset);
    this.sun.position.copyFrom(this.sunOffset);

    const preset = QUALITY_PRESETS[level];
    this.dome = new SkyDome(scene);
    this.sky = new SkyLighting(scene, this.sun, this.fill, this.dome, {
      probeSize: preset.skyProbeSize,
      refreshS: preset.probeRefreshS,
      onProblem: (what, detail) => this.reportProblem(what, detail),
      onRecovered: (what) => this.clearProblem(what),
    });

    this.terrain = this.buildTerrain();
    this.waterMaterial = new PBRMaterial('water', scene);
    this.water = this.buildWater();
    this.rainRipples = new RainRipplesPlugin(this.waterMaterial);
    // Drawn noon, clear, until the server says otherwise.
    this.sky.update(0);

    if (isLakeWorld(world)) {
      const trees = placeTrees(world, TREE_VARIANTS, worldConfig.seed + 1);
      const reeds = placeReeds(world, reedArcs, worldConfig.seed + 2);
      this.reedPlacements = reeds;
      this.vegetation = buildVegetation(scene, trees, reeds);
    } else {
      this.reedPlacements = [];
      this.vegetation = null;
      this.buildSolids(world);
    }

    this.applyQuality();
  }

  /**
   * The cameras the post-processing pipeline renders through: the main camera and the
   * float inset. With the pipeline on, tone mapping happens in it, so a camera left out
   * would draw the same scene in different colours.
   */
  attachCameras(cameras: readonly Camera[]): void {
    this.cameras = [...cameras];
    this.applyPostProcessing();
  }

  /** Meshes of the player's character, so they cast shadows. */
  addCharacter(meshes: readonly AbstractMesh[]): void {
    this.characterCasters.push(...meshes);
    for (const mesh of meshes) this.shadows?.addShadowCaster(mesh);
  }

  /** Whether the sun's shadow map draws this mesh now (false with shadows off). For diagnostics. */
  castsShadow(mesh: AbstractMesh | null): boolean {
    return mesh !== null && (this.shadows?.getShadowMap()?.renderList?.includes(mesh) ?? false);
  }

  setQuality(level: QualityLevel): void {
    if (level === this.level || this.disposed) return;
    this.level = level;
    this.applyQuality();
    if (this.assetsRequested) this.reloadProps();
  }

  /** How many of the placed reed clumps the current quality preset draws. For diagnostics. */
  get reedsDrawn(): number {
    if (this.reedPlacements.length === 0) return 0;
    return Math.max(1, Math.round(this.reedPlacements.length * QUALITY_PRESETS[this.level].vegetationShare));
  }

  /** True once nothing requested by loadAssets() is still on its way. For diagnostics. */
  get assetsSettled(): boolean {
    return this.assetsRequested && this.propsSettled && this.pendingDownloads === 0;
  }

  get status(): WorldStatus {
    return this.currentStatus;
  }

  /** Starts every download: ground textures, props. Call once. */
  loadAssets(): void {
    if (this.assetsRequested || this.disposed) return;
    this.assetsRequested = true;
    const { scene } = this;

    // Each download reports once, as loaded or failed.
    const track = (what: string) => {
      this.pendingDownloads++;
      let open = true;
      const close = () => {
        if (!open) return false;
        open = false;
        this.pendingDownloads--;
        return !this.disposed;
      };
      return {
        loaded: (apply: () => void) => () => {
          if (close()) apply();
        },
        failed: (onFailure: () => void) => (message?: string) => {
          if (!close()) return;
          onFailure();
          this.reportProblem(what, message);
        },
      };
    };

    const material = this.terrain.material as PBRMaterial;
    const groundPhoto = track('ground texture');
    const diffuse: Texture = new Texture(
      GROUND_DIFFUSE_URL,
      scene,
      undefined,
      undefined,
      undefined,
      groundPhoto.loaded(() => {
        // Until the photo arrives the ground is a flat earth colour instead of white.
        material.albedoColor = new Color3(1, 1, 1);
        material.albedoTexture = diffuse;
      }),
      groundPhoto.failed(() => diffuse.dispose()),
    );
    const groundRelief = track('ground relief');
    const normal: Texture = new Texture(
      GROUND_NORMAL_URL,
      scene,
      undefined,
      undefined,
      undefined,
      groundRelief.loaded(() => {
        material.bumpTexture = normal;
      }),
      groundRelief.failed(() => normal.dispose()),
    );
    for (const texture of [diffuse, normal]) texture.anisotropicFilteringLevel = 8;

    this.reloadProps();
  }

  /** Where the day is, as a share of it (worldTime.dayFrac). Drawn from the next update(). */
  setTimeOfDay(dayFrac: number): void {
    this.sky.setTime(dayFrac);
  }

  /** How much of each weather is on screen (worldTime.weatherMix). Drawn from the next update(). */
  setWeather(mix: WeatherMix): void {
    this.sky.setWeather(mix);
  }

  /** While true no new sky probe is made: the time drawn is not yet the server's (just after a reconnect). */
  set skyProbesHeld(held: boolean) {
    this.sky.probesHeld = held;
  }

  /** What the rest of the scene follows from the sky this frame: night, light level, weather. */
  get skyLook(): SkyLook {
    return this.sky.look;
  }

  /**
   * Per-frame work: sky and light for the time and weather, rain, ripples drift, and the
   * shadowed area follows the player.
   * @param focusX x of the point shadows and rain are centred on
   */
  update(frameSeconds: number, focusX: number, focusZ: number, focusY = WATER_LEVEL): void {
    if (!this.currentStatus.ready && this.terrain.isReady(true)) {
      // The terrain's shader has compiled: from the next frame on there is ground to stand on.
      this.publish({ ...this.currentStatus, ready: true });
    }
    const clockSeconds = this.clockPaused ? 0 : frameSeconds;
    // Before the sky: the dome reads where tone mapping is applied, and attaching the pipeline moves it.
    this.attachWarmPipeline(frameSeconds);
    this.sky.update(frameSeconds);
    if (this.heavyDeferred) {
      this.heavyWaitS += Number.isFinite(frameSeconds) && frameSeconds > 0 ? frameSeconds : 0;
      if (this.sky.environmentReady || this.heavyWaitS >= worldConfig.heavyEffectsAfterS) {
        this.heavyDeferred = false;
        const preset = QUALITY_PRESETS[this.level];
        this.applyShadows(preset.shadows, preset.shadowMapSize);
        this.applyPostProcessing();
      }
    }
    const look = this.sky.look;
    const ripples = this.ripples;
    if (ripples) {
      ripples.uOffset = (ripples.uOffset + clockSeconds * worldConfig.water.scrollU) % 1;
      ripples.vOffset = (ripples.vOffset + clockSeconds * worldConfig.water.scrollV) % 1;
    }
    this.rainRipples.amount = look.weather.rainAmount;
    // Wrapped well before float precision suffers in the shader.
    this.rainRipples.time = (this.rainRipples.time + clockSeconds) % 3600;
    if (look.weather.rainAmount > 0.01 && !this.rainParticlesTried && QUALITY_PRESETS[this.level].rainParticles) {
      // GPU particles are loaded only when it first rains on High: most sessions never need them.
      this.rainParticlesTried = true;
      const request = ++this.rainRequest;
      import('./rain/rainParticles').then(
        ({ RainParticles }) => {
          if (this.disposed || request !== this.rainRequest) return;
          this.rainParticles = RainParticles.create(this.scene);
        },
        (error: unknown) => console.warn('[rain] particles could not be loaded; rain shows on the water only.', error),
      );
    }
    this.rainParticles?.update(look.weather.rainAmount, look.lightLevel, focusX, focusY, focusZ, this.clockPaused);
    // The key light turns with the sun and the moon; the shadow camera follows it.
    this.sun.direction.scaleToRef(-worldConfig.shadows.lightDistanceM, this.sunOffset);
    if (this.shadows) {
      this.shadows.darkness = look.shadowDarkness;
      // Moving the light in whole-metre steps keeps shadow edges from crawling as the player walks.
      this.sun.position.set(Math.round(focusX) + this.sunOffset.x, this.sunOffset.y, Math.round(focusZ) + this.sunOffset.z);
    }
  }

  /** Diagnostics: the sky probe, the light and the rain as plain numbers. */
  skyDebug() {
    return {
      ...this.sky.debug(),
      rainAmount: this.rainRipples.amount,
      rainParticles: this.rainParticles ? this.rainParticles.activeCount : null,
      clockPaused: this.clockPaused,
      shadowsOn: this.shadows !== null,
      pipelineOn: this.pipeline !== null,
      heavyDeferred: this.heavyDeferred,
    };
  }

  /** Diagnostics (pictures): no new sky probe starts while true. */
  set skyProbesPaused(paused: boolean) {
    this.sky.probesPaused = paused;
  }

  /** Diagnostics: no sky probe is being made right now. */
  get skyIdle(): boolean {
    return this.sky.idle;
  }

  /** Diagnostics (finding what differs between two renders of one moment): switches the sun's shadows or the pipeline off and on. */
  debugEffects(settings: { shadows?: boolean; pipeline?: boolean }): void {
    if (settings.shadows !== undefined) {
      const preset = QUALITY_PRESETS[this.level];
      this.applyShadows(settings.shadows && preset.shadows, preset.shadowMapSize);
    }
    if (settings.pipeline !== undefined) {
      if (settings.pipeline) this.applyPostProcessing();
      else this.dropPipeline();
    }
  }

  /** Diagnostics: the next sky probe fails, to show the flat environment that replaces it. */
  failNextSkyProbe(): void {
    this.sky.failNextProbe = true;
  }

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    this.onStatus = null;
    this.propsRequest++;
    this.props?.dispose();
    this.props = null;
    this.dropPipeline();
    this.shadows?.dispose();
    this.shadows = null;
    this.ripples?.dispose();
    this.ripples = null;
    for (const solid of this.solids) {
      solid.material?.dispose();
      solid.dispose();
    }
    this.solids.length = 0;
    this.dropRainParticles();
    this.sky.dispose();
    this.dome.dispose();
  }

  private reportProblem(what: string, detail?: unknown): void {
    console.warn(`[lake] ${what} failed to load; the game goes on without it.`, detail ?? '');
    if (this.currentStatus.problems.includes(what)) return;
    this.publish({ ...this.currentStatus, problems: [...this.currentStatus.problems, what] });
  }

  /** A part that failed works again (the sky probe): it is no longer listed. */
  private clearProblem(what: string): void {
    if (!this.currentStatus.problems.includes(what)) return;
    this.publish({ ...this.currentStatus, problems: this.currentStatus.problems.filter((problem) => problem !== what) });
  }

  private publish(status: WorldStatus): void {
    this.currentStatus = status;
    this.onStatus?.(status);
  }

  private buildTerrain(): Mesh {
    const geometry = isLakeWorld(this.world) ? buildTerrainGeometry(this.world, TERRAIN_SEGMENTS) : buildChannelTerrainGeometry(this.world);
    const normals = new Float32Array(geometry.positions.length);
    VertexData.ComputeNormals(geometry.positions, geometry.indices, normals);
    const data = new VertexData();
    data.positions = geometry.positions;
    data.indices = geometry.indices;
    data.normals = normals;
    data.uvs = geometry.uvs;
    data.colors = geometry.colors;
    const mesh = new Mesh('terrain', this.scene);
    data.applyToMesh(mesh);
    mesh.receiveShadows = true;
    mesh.isPickable = false;
    mesh.freezeWorldMatrix();

    const material = new PBRMaterial('ground', this.scene);
    material.albedoColor = new Color3(0.36, 0.3, 0.22);
    material.metallic = 0;
    material.roughness = 0.92;
    // The scanned normal map is OpenGL-style; Babylon is left-handed.
    material.invertNormalMapX = true;
    mesh.material = material;
    return mesh;
  }

  private buildWater(): Mesh {
    let water: Mesh;
    if (isLakeWorld(this.world)) {
      const { centerX, centerZ, radiusX, radiusZ } = this.world.lake;
      // The shoreline lip is above the water level, so a rectangle around the lake is enough:
      // everything outside the lake is hidden under the terrain.
      water = CreateGround('water', { width: (radiusX + 2) * 2, height: (radiusZ + 2) * 2, subdivisions: 1 }, this.scene);
      water.position.set(centerX, WATER_LEVEL, centerZ);
    } else {
      // The channel's rectangle and 2 m around it; the banks and the hills at the ends are above the water.
      const { minX, minZ, sizeX, sizeZ } = worldBounds(this.world);
      water = CreateGround('water', { width: sizeX + 4, height: sizeZ + 4, subdivisions: 1 }, this.scene);
      water.position.set(minX + sizeX / 2, WATER_LEVEL, minZ + sizeZ / 2);
    }
    water.isPickable = false;
    water.freezeWorldMatrix();
    // Dark, smooth and opaque: the water is murky by design, fish are not visible from above.
    const material = this.waterMaterial;
    material.albedoColor = new Color3(0.012, 0.05, 0.062);
    material.metallic = 0;
    material.roughness = 0.06;
    material.environmentIntensity = 1.1;
    water.material = material;
    return water;
  }

  private applyQuality(): void {
    const preset = QUALITY_PRESETS[this.level];
    const engine = this.scene.getEngine();
    const deviceRatio = typeof window === 'undefined' ? 1 : window.devicePixelRatio || 1;
    engine.setHardwareScalingLevel(1 / Math.min(deviceRatio, preset.maxDeviceRatio));

    this.vegetation?.setShare(preset.vegetationShare);
    this.applyRipples(preset.waterNormalSize, preset.waterAnisotropy);
    this.applyShadows(preset.shadows, preset.shadowMapSize);
    this.applyPostProcessing();
    this.sky.setProbeSize(preset.skyProbeSize, preset.probeRefreshS);
    // Falling drops are made the first time it rains (High only), and dropped with the preset.
    if (!preset.rainParticles) this.dropRainParticles();
  }

  private dropRainParticles(): void {
    this.rainRequest++;
    this.rainParticles?.dispose();
    this.rainParticles = null;
    this.rainParticlesTried = false;
  }

  private applyRipples(size: number, anisotropy: number): void {
    const { scene, water } = this;
    this.ripples?.dispose();
    const data = generateWaterNormals(size, worldConfig.seed);
    const ripples = RawTexture.CreateRGBATexture(data, size, size, scene, true, false, Texture.TRILINEAR_SAMPLINGMODE);
    ripples.wrapU = Texture.WRAP_ADDRESSMODE;
    ripples.wrapV = Texture.WRAP_ADDRESSMODE;
    ripples.anisotropicFilteringLevel = anisotropy;
    const bounds = water.getBoundingInfo().boundingBox.extendSize;
    ripples.uScale = (bounds.x * 2) / worldConfig.water.rippleTileM;
    ripples.vScale = (bounds.z * 2) / worldConfig.water.rippleTileM;
    ripples.level = worldConfig.water.rippleStrength;
    this.waterMaterial.bumpTexture = ripples;
    this.ripples = ripples;
  }

  private applyShadows(enabled: boolean, mapSize: number): void {
    this.shadows?.dispose();
    this.shadows = null;
    if (!enabled || this.heavyDeferred) return;
    const { sun } = this;
    sun.autoUpdateExtends = false;
    sun.shadowFrustumSize = worldConfig.shadows.frustumSizeM;
    sun.shadowMinZ = 1;
    sun.shadowMaxZ = worldConfig.shadows.lightDistanceM * 2;
    const shadows = new ShadowGenerator(mapSize, sun);
    shadows.usePercentageCloserFiltering = true;
    shadows.bias = 0.002;
    shadows.normalBias = 0.02;
    shadows.darkness = 0.1;
    for (const mesh of this.vegetation?.shadowCasters ?? []) shadows.addShadowCaster(mesh);
    for (const mesh of this.solids) shadows.addShadowCaster(mesh);
    for (const mesh of this.characterCasters) shadows.addShadowCaster(mesh);
    for (const mesh of this.props?.meshes ?? []) shadows.addShadowCaster(mesh);
    this.shadows = shadows;
  }

  private dropPipeline(): void {
    this.pipelineRequest++;
    this.pipeline?.dispose();
    this.pipeline = null;
    if (this.pipelineWarmup) releaseWarmPipeline(this.pipelineWarmup.pipeline);
    this.pipelineWarmup = null;
  }

  /** Attaches the pipeline once the warm-up has compiled its shaders (or waited long enough). */
  private attachWarmPipeline(frameSeconds: number): void {
    const warmup = this.pipelineWarmup;
    if (!warmup) return;
    warmup.waitedS += Number.isFinite(frameSeconds) && frameSeconds > 0 ? frameSeconds : 0;
    const warm = warmup.pipeline;
    // A shader that failed to compile never becomes ready: attached, its pass would leave the canvas
    // without a picture for good. The scene goes on without post-processing (materials tone map).
    const broken = [warm.imageProcessing?.getEffect(), warm.fxaa?.getEffect()].find((effect) => effect?.getCompilationError());
    if (broken) {
      const error = broken.getCompilationError();
      this.dropPipeline();
      this.reportProblem('post-processing', error);
      return;
    }
    // `bloom` is private in the typings; its post-processes are created in the constructor.
    const bloom = (warm as unknown as { bloom?: { _isReady(): boolean } }).bloom;
    const ready = (bloom?._isReady() ?? true) && (warm.imageProcessing?.isReady() ?? true) && (warm.fxaa?.isReady() ?? true);
    if (!ready && warmup.waitedS < worldConfig.pipelineWarmupMaxS) return;
    this.pipelineWarmup = null;
    const pipeline = warmup.attach();
    this.pipeline = pipeline;
    // Released after the real pipeline exists, so the shaders they share stay compiled. The real
    // pipeline has just decided where tone mapping is applied (by its pass when it renders HDR, by
    // the materials when the device cannot render to float textures) and whether the scene clears;
    // releasing the warm-up resets both, so they are put back in the same frame.
    const byPostProcess = this.scene.imageProcessingConfiguration.applyByPostProcess;
    const autoClear = this.scene.autoClear;
    releaseWarmPipeline(warm);
    this.scene.imageProcessingConfiguration.applyByPostProcess = byPostProcess;
    this.scene.autoClear = autoClear;
  }

  private applyPostProcessing(): void {
    this.dropPipeline();
    const request = this.pipelineRequest;
    if (this.cameras.length === 0 || !QUALITY_PRESETS[this.level].postProcessing || this.heavyDeferred) return;
    // Bloom and FXAA (High only) are loaded when first needed, so they stay out of the start-up chunk.
    // Tone mapping does not wait for them: materials apply it until the pipeline takes over.
    Promise.all([
      import('@babylonjs/core/PostProcesses/RenderPipeline/Pipelines/defaultRenderingPipeline'),
      import('@babylonjs/core/PostProcesses/RenderPipeline/postProcessRenderPipelineManagerSceneComponent'),
    ]).then(
      ([{ DefaultRenderingPipeline }]) => {
        if (this.disposed || request !== this.pipelineRequest) return;
        const make = (name: string, cameras: Camera[]) => {
          const pipeline = new DefaultRenderingPipeline(name, true, this.scene, cameras, false);
          pipeline.fxaaEnabled = true;
          pipeline.bloomEnabled = true;
          pipeline.bloomThreshold = 0.82;
          pipeline.bloomWeight = 0.22;
          pipeline.bloomKernel = 48;
          pipeline.bloomScale = 0.5;
          pipeline.prepare();
          return pipeline;
        };
        // A post-process whose shader has not compiled draws nothing (PostProcess.apply), so a
        // pipeline attached at once left the canvas without a new picture until all of its shaders
        // were ready: about 5 s on SwiftShader. The same pipeline is first made without cameras,
        // which compiles those shaders while the scene still draws straight to the canvas; the real
        // one is attached once they are ready (update) and finds them compiled.
        this.pipelineWarmup = { pipeline: make('look-warmup', []), attach: () => make('look', this.cameras), waitedS: 0 };
      },
      (error: unknown) => {
        if (!this.disposed && request === this.pipelineRequest) this.reportProblem('post-processing', error);
      },
    );
  }

  /**
   * A grey box per solid of a channel (a groyne): from the bed to `solidTopM` above the water,
   * over the solid's closed rectangle in (s, n). It is where a cast is refused, so it is drawn
   * exactly there. Released in dispose().
   */
  private buildSolids(world: ChannelWorld): void {
    const { originX, originZ } = world.channel;
    const top = WATER_LEVEL + worldConfig.channel.solidTopM;
    const bottom = WATER_LEVEL - worldConfig.channel.depthM - 0.2;
    for (const solid of world.solids ?? []) {
      const [s0, s1] = solid.rect.sM;
      const [n0, n1] = solid.rect.nM;
      const box = CreateBox(`solid-${solid.id}`, { width: s1 - s0, height: top - bottom, depth: n1 - n0 }, this.scene);
      box.position.set(originX + (s0 + s1) / 2, (top + bottom) / 2, originZ + (n0 + n1) / 2);
      const material = new PBRMaterial(`solid-${solid.id}`, this.scene);
      material.albedoColor = new Color3(0.42, 0.42, 0.4);
      material.metallic = 0;
      material.roughness = 0.95;
      box.material = material;
      box.receiveShadows = true;
      box.isPickable = false;
      box.freezeWorldMatrix();
      this.solids.push(box);
    }
  }

  private reloadProps(): void {
    if (!isLakeWorld(this.world)) {
      // Props are placed around a lake only (placement.ts); a channel has none to wait for.
      this.propsSettled = true;
      return;
    }
    const world = this.world;
    const request = ++this.propsRequest;
    const cancelled = () => this.disposed || request !== this.propsRequest;
    this.propsSettled = false;
    const settled = () => {
      if (request === this.propsRequest) this.propsSettled = true;
    };
    loadProps(this.scene, world, QUALITY_PRESETS[this.level].propLod, cancelled).then(
      (set) => {
        settled();
        if (!set) return;
        if (set.failed > 0) this.reportProblem('some scenery objects');
        this.props?.dispose();
        this.props = set;
        for (const mesh of set.meshes) this.shadows?.addShadowCaster(mesh);
      },
      (error: unknown) => {
        // The lake is complete without the scanned props; say so and carry on.
        settled();
        if (!cancelled()) this.reportProblem('scenery objects', error);
      },
    );
  }
}

/**
 * Disposes a pipeline made without cameras. DefaultRenderingPipeline.dispose() releases its
 * post-processes per attached camera only, so with none they (and their shaders) would stay.
 */
function releaseWarmPipeline(pipeline: DefaultRenderingPipeline): void {
  // `bloom` is private in the typings; disposeEffects takes the camera to detach from, none here.
  const bloom = (pipeline as unknown as { bloom?: { disposeEffects(camera?: Camera): void } | null }).bloom;
  bloom?.disposeEffects();
  (pipeline.depthOfField as unknown as { disposeEffects(camera?: Camera): void } | null)?.disposeEffects();
  pipeline.imageProcessing?.dispose();
  pipeline.fxaa?.dispose();
  pipeline.sharpen?.dispose();
  pipeline.grain?.dispose();
  pipeline.chromaticAberration?.dispose();
  pipeline.dispose();
}
