/**
 * Look-dev layer: image-based lighting, PBR materials, shadows, post-processing,
 * reflective water and scanned props from the asset pipeline.
 *
 * Presentation only. Nothing here touches the simulation. Disable with ?look=0
 * to get the original grey-box scene.
 */
import {
  Color3,
  DefaultRenderingPipeline,
  HDRCubeTexture,
  ImageProcessingConfiguration,
  LoadAssetContainerAsync,
  PBRMaterial,
  PhotoDome,
  RawTexture,
  ShadowGenerator,
  Texture,
  type Camera,
  type DirectionalLight,
  type HemisphericLight,
  type Mesh,
  type Scene,
} from '@babylonjs/core';
import '@babylonjs/loaders/glTF';
import { createRng } from './sim/rng';

export interface LookTargets {
  scene: Scene;
  cameras: Camera[];
  sun: DirectionalLight;
  hemi: HemisphericLight;
  water: Mesh;
  bank: Mesh;
  farBank: Mesh;
  trees: Mesh[];
  hand: Mesh;
  /** Returns the current rod mesh; the rod is rebuilt in place every frame. */
  rod: () => Mesh;
  /** Top of the bank and the water line, in world units. */
  bankTopY: number;
  bankEdgeZ: number;
}

export interface Look {
  update(dt: number): void;
}

const ENV_URL = '/env/delta_2_1k.hdr';
const SKY_URL = '/env/delta_2_sky.jpg';
const SKY_ALIGN_DEG = 90;
const ASSET_ROOT = '/assets/';

interface AssetEntry {
  id: string;
  type: string;
  status: string;
  file: string;
  lods: string[];
  sizeM: [number, number, number];
  triangles: number;
}

/** Tileable water normal map from a few octaves of wrapped value noise. */
function createWaterNormals(scene: Scene, size = 256): RawTexture {
  const rng = createRng(21);
  const octaves = [
    { cells: 6, amp: 1 },
    { cells: 13, amp: 0.55 },
    { cells: 29, amp: 0.28 },
  ].map((o) => ({ ...o, grid: Array.from({ length: o.cells * o.cells }, () => rng()) }));
  const smooth = (u: number) => u * u * (3 - 2 * u);
  const height = new Float32Array(size * size);
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      let h = 0;
      for (const o of octaves) {
        // Waves are stretched across the view direction, like wind ripples.
        const fx = (x / size) * o.cells;
        const fy = (y / size) * o.cells;
        const x0 = Math.floor(fx) % o.cells;
        const y0 = Math.floor(fy) % o.cells;
        const x1 = (x0 + 1) % o.cells;
        const y1 = (y0 + 1) % o.cells;
        const ux = smooth(fx - Math.floor(fx));
        const uy = smooth(fy - Math.floor(fy));
        const top = o.grid[y0 * o.cells + x0] * (1 - ux) + o.grid[y0 * o.cells + x1] * ux;
        const bottom = o.grid[y1 * o.cells + x0] * (1 - ux) + o.grid[y1 * o.cells + x1] * ux;
        h += (top * (1 - uy) + bottom * uy) * o.amp;
      }
      height[y * size + x] = h;
    }
  }
  const data = new Uint8Array(size * size * 4);
  const strength = 14;
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const left = height[y * size + ((x + size - 1) % size)];
      const right = height[y * size + ((x + 1) % size)];
      const up = height[((y + size - 1) % size) * size + x];
      const down = height[((y + 1) % size) * size + x];
      let nx = (left - right) * strength;
      let ny = (up - down) * strength;
      const inv = 1 / Math.hypot(nx, ny, 1);
      nx *= inv;
      ny *= inv;
      const i = (y * size + x) * 4;
      data[i] = Math.round((nx * 0.5 + 0.5) * 255);
      data[i + 1] = Math.round((ny * 0.5 + 0.5) * 255);
      data[i + 2] = Math.round((inv * 0.5 + 0.5) * 255);
      data[i + 3] = 255;
    }
  }
  const tex = RawTexture.CreateRGBATexture(data, size, size, scene, true, false, Texture.TRILINEAR_SAMPLINGMODE);
  tex.wrapU = Texture.WRAP_ADDRESSMODE;
  tex.wrapV = Texture.WRAP_ADDRESSMODE;
  tex.anisotropicFilteringLevel = 16;
  return tex;
}

function pbr(scene: Scene, name: string, color: Color3, roughness: number, metallic = 0): PBRMaterial {
  const mat = new PBRMaterial(name, scene);
  mat.albedoColor = color;
  mat.roughness = roughness;
  mat.metallic = metallic;
  return mat;
}

/** Where props go, by kind. Positions are relative to the angler at the origin. */
const SLOTS = {
  rock: [
    { x: -3.4, z: 0.5, rot: 0.6, scale: 1, sink: 0.25 },
    { x: 7.4, z: 0.6, rot: 2.4, scale: 1.1, sink: 0.3 },
    { x: 3.9, z: 0.8, rot: 1.3, scale: 1, sink: 0.3 },
    { x: -6.6, z: 1.3, rot: 4.1, scale: 1.3, sink: 0.35 },
  ],
  wood: [
    { x: -6.2, z: -0.6, rot: 0.9, scale: 1, sink: 0.12 },
    { x: 3.4, z: -0.9, rot: 1.75, scale: 1, sink: 0.15 },
  ],
  prop: [
    { x: 1.5, z: -0.5, rot: 0.4, scale: 1, sink: 0 },
    { x: -1.2, z: -0.9, rot: 2.2, scale: 1, sink: 0 },
  ],
};

function kindOf(id: string): keyof typeof SLOTS {
  if (/rock|boulder|stone|cliff/.test(id)) return 'rock';
  if (/stump|log|trunk|root|branch|tree/.test(id)) return 'wood';
  return 'prop';
}

async function placeProps(t: LookTargets, shadows: ShadowGenerator): Promise<number> {
  let entries: AssetEntry[];
  try {
    const response = await fetch(`${ASSET_ROOT}index.json`);
    if (!response.ok) return 0;
    entries = ((await response.json()) as { assets: AssetEntry[] }).assets;
  } catch {
    return 0;
  }

  const used = { rock: 0, wood: 0, prop: 0 };
  let placed = 0;
  for (const entry of entries) {
    const kind = kindOf(entry.id);
    // Rocks are repeated along the shore; other props appear once.
    const copies = kind === 'rock' ? 2 : 1;
    let container;
    try {
      container = await LoadAssetContainerAsync(`${ASSET_ROOT}${entry.file}`, t.scene);
    } catch (error) {
      console.warn(`Asset ${entry.id} failed to load`, error);
      continue;
    }
    for (let i = 0; i < copies; i++) {
      const slot = SLOTS[kind][used[kind]];
      if (!slot) break;
      used[kind]++;
      const instance = container.instantiateModelsToScene((name) => `${entry.id}-${i}-${name}`, false);
      const onBank = slot.z < t.bankEdgeZ - 0.3;
      for (const root of instance.rootNodes) {
        const node = root as Mesh;
        node.position.set(slot.x, (onBank ? t.bankTopY : 0) - slot.sink * entry.sizeM[1], slot.z);
        node.rotation.set(0, slot.rot, 0);
        node.scaling.scaleInPlace(slot.scale);
        for (const mesh of node.getChildMeshes(false)) {
          shadows.addShadowCaster(mesh);
          mesh.receiveShadows = true;
        }
      }
      placed++;
    }
  }
  return placed;
}

export function applyLook(t: LookTargets, skyRotationDeg = 180): Look {
  const { scene } = t;

  // Image-based lighting and sky from one HDR panorama.
  const env = new HDRCubeTexture(ENV_URL, scene, 256, false, true, false, true);
  scene.environmentTexture = env;
  scene.environmentIntensity = 1;
  // The 1k HDR lights the scene; a sharper tone-mapped copy of the same panorama is the visible sky.
  const sky = new PhotoDome('sky', SKY_URL, { resolution: 48, size: 3000 }, scene);
  sky.mesh.applyFog = false;
  sky.mesh.isPickable = false;
  // At 90 degrees the dome lines up with the unrotated HDR. The default view looks across open
  // water, so both are turned by the same extra angle to keep light and sky in agreement.
  sky.mesh.rotation.y = ((SKY_ALIGN_DEG + skyRotationDeg) * Math.PI) / 180;
  env.rotationY = (skyRotationDeg * Math.PI) / 180;
  sky.texture.level = 1.25;
  // The panorama already has a far shore and trees, so the grey-box ones are hidden
  // and the fog fades the water into the panorama's horizon colour.
  t.farBank.isVisible = false;
  for (const tree of t.trees) tree.isVisible = false;
  scene.fogColor = new Color3(0.5, 0.6, 0.68);
  scene.fogStart = 90;
  scene.fogEnd = 420;

  // Filmic tone mapping.
  const ip = scene.imageProcessingConfiguration;
  ip.toneMappingEnabled = true;
  ip.toneMappingType = ImageProcessingConfiguration.TONEMAPPING_ACES;
  ip.exposure = 1.05;
  ip.contrast = 1.12;
  ip.vignetteEnabled = true;
  ip.vignetteWeight = 1.1;

  // Lights: the environment does the fill, the sun does the shadows.
  t.hemi.intensity = 0.15;
  t.sun.intensity = 2.6;
  t.sun.direction.set(-0.45, -0.8, 0.4).normalize();
  t.sun.position.copyFrom(t.sun.direction.scale(-40));
  const shadows = new ShadowGenerator(2048, t.sun);
  shadows.usePercentageCloserFiltering = true;
  shadows.bias = 0.002;
  shadows.normalBias = 0.02;
  shadows.darkness = 0.25;
  t.sun.shadowMinZ = 1;
  t.sun.shadowMaxZ = 90;
  t.sun.autoUpdateExtends = true;

  // Water: dark, smooth, reflects the sky with Fresnel; ripples from a moving normal map.
  const normals = createWaterNormals(scene);
  // Wider than deep, so ripples read as long wind streaks rather than a grid.
  normals.uScale = 34;
  normals.vScale = 70;
  const waterMat = pbr(scene, 'waterPbr', new Color3(0.012, 0.05, 0.062), 0.06);
  waterMat.bumpTexture = normals;
  waterMat.bumpTexture.level = 0.4;
  waterMat.environmentIntensity = 1.1;
  t.water.material = waterMat;

  // Bank: scanned ground.
  const ground = pbr(scene, 'groundPbr', new Color3(1, 1, 1), 0.92);
  const diff = new Texture('/env/ground_diff.jpg', scene);
  const nor = new Texture('/env/ground_nor.jpg', scene);
  for (const tex of [diff, nor]) {
    // The box's top face maps u along its depth (12 m) and v along its width (80 m).
    tex.uScale = 5;
    tex.vScale = 34;
    tex.anisotropicFilteringLevel = 8;
  }
  ground.albedoTexture = diff;
  ground.bumpTexture = nor;
  // The normal map is OpenGL-style; Babylon is left-handed.
  ground.invertNormalMapX = true;
  t.bank.material = ground;
  t.bank.receiveShadows = true;


  t.hand.material = pbr(scene, 'handPbr', new Color3(0.62, 0.42, 0.33), 0.6);
  shadows.addShadowCaster(t.hand);
  const rodMat = pbr(scene, 'rodPbr', new Color3(0.02, 0.02, 0.025), 0.3);
  let lastRod: Mesh | null = null;

  // Post-processing.
  const pipeline = new DefaultRenderingPipeline('look', true, scene, t.cameras);
  pipeline.fxaaEnabled = true;
  pipeline.bloomEnabled = true;
  pipeline.bloomThreshold = 0.82;
  pipeline.bloomWeight = 0.22;
  pipeline.bloomKernel = 48;
  pipeline.bloomScale = 0.5;

  void placeProps(t, shadows).then((count) => {
    if (count > 0) console.info(`Look: placed ${count} props from the asset pipeline`);
  });

  return {
    update(dt: number) {
      normals.uOffset += dt * 0.012;
      normals.vOffset += dt * 0.02;
      const rod = t.rod();
      if (rod !== lastRod) {
        rod.material = rodMat;
        shadows.addShadowCaster(rod);
        lastRod = rod;
      }
    },
  };
}
