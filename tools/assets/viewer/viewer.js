// Standalone preview scene. Bundled with esbuild and served locally; nothing comes from a CDN.
// Lighting mirrors the game scene (prototypes/feel/src/main.ts): sky colour, hemispheric 0.85,
// directional sun 0.5. Right-handed so coordinates equal the glTF file.
import {
  ArcRotateCamera,
  Color3,
  Color4,
  DirectionalLight,
  DynamicTexture,
  Engine,
  HemisphericLight,
  MeshBuilder,
  Scene,
  ShadowGenerator,
  PBRMaterial,
  Texture,
  Vector3,
} from '@babylonjs/core';
import { LoadAssetContainerAsync } from '@babylonjs/core/Loading/sceneLoader.js';
import '@babylonjs/loaders/glTF/2.0/index.js';

const canvas = document.getElementById('c');
const engine = new Engine(canvas, true, { preserveDrawingBuffer: true, stencil: false });
const scene = new Scene(engine);
scene.useRightHandedSystem = true;
scene.clearColor = new Color4(0.63, 0.78, 0.87, 1);

const hemi = new HemisphericLight('hemi', new Vector3(0.2, 1, -0.3), scene);
hemi.intensity = 0.85;
// Not in the game scene: a little fill from below so faces turned away from the sun stay readable.
hemi.groundColor = new Color3(0.3, 0.3, 0.3);
const sunDir = new Vector3(-0.4, -1, 0.5).normalize();
const sun = new DirectionalLight('sun', sunDir, scene);
sun.intensity = 0.5;

const camera = new ArcRotateCamera('cam', 0, 1, 5, Vector3.Zero(), scene);
camera.fov = 0.6;
camera.minZ = 0.02;
camera.maxZ = 500;

// Neutral ground with a 1 m grid.
const ground = MeshBuilder.CreateGround('ground', { width: 60, height: 60 }, scene);
// 2 x 2 checker, repeated so one square is 1 m.
const grid = new DynamicTexture('grid', { width: 64, height: 64 }, scene, true);
const g2d = grid.getContext();
g2d.fillStyle = '#9a9a94';
g2d.fillRect(0, 0, 64, 64);
g2d.fillStyle = '#86867f';
g2d.fillRect(0, 0, 32, 32);
g2d.fillRect(32, 32, 32, 32);
grid.update();
grid.anisotropicFilteringLevel = 8;
grid.uScale = 30;
grid.vScale = 30;
grid.wrapU = Texture.WRAP_ADDRESSMODE;
grid.wrapV = Texture.WRAP_ADDRESSMODE;
// PBR, not StandardMaterial: the latter clamps summed light to 1, which hides the sun's shadow
// under the 0.85 hemispheric light.
const groundMat = new PBRMaterial('groundMat', scene);
groundMat.albedoTexture = grid;
groundMat.albedoColor = new Color3(0.8, 0.8, 0.8);
groundMat.metallic = 0;
groundMat.roughness = 1;
ground.material = groundMat;
ground.receiveShadows = true;

let shadows = null;
try {
  // Plain shadow map: filtered modes are too slow on the software rasteriser used headless.
  shadows = new ShadowGenerator(1024, sun);
  shadows.bias = 0.003;
  shadows.darkness = 0.4;
} catch (e) {
  console.warn('shadow generator unavailable: ' + e.message);
}

// 1.7 m reference box.
const ref = MeshBuilder.CreateBox('ref', { width: 0.45, height: 1.7, depth: 0.25 }, scene);
const refMat = new PBRMaterial('refMat', scene);
refMat.albedoColor = new Color3(0.85, 0.4, 0.1);
refMat.metallic = 0;
refMat.roughness = 1;
ref.material = refMat;
if (shadows) shadows.addShadowCaster(ref);
ref.setEnabled(false);

const state = { main: null, lods: [] };

function boundsOf(meshes) {
  let min = new Vector3(Infinity, Infinity, Infinity);
  let max = new Vector3(-Infinity, -Infinity, -Infinity);
  for (const m of meshes) {
    if (!m.getTotalVertices || m.getTotalVertices() === 0) continue;
    m.computeWorldMatrix(true);
    const bb = m.getBoundingInfo().boundingBox;
    min = Vector3.Minimize(min, bb.minimumWorld);
    max = Vector3.Maximize(max, bb.maximumWorld);
  }
  return { min, max };
}

async function loadOne(url, offsetX) {
  const container = await LoadAssetContainerAsync(url, scene, { pluginExtension: '.glb' });
  container.addAllToScene();
  const rootNode = container.meshes[0];
  rootNode.position.x += offsetX;
  let triangles = 0;
  for (const m of container.meshes) {
    if (m.getTotalVertices() === 0) continue;
    triangles += m.getTotalIndices() / 3;
    m.receiveShadows = true;
    if (shadows) shadows.addShadowCaster(m);
  }
  const b = boundsOf(container.meshes);
  return {
    container,
    triangles,
    textures: container.textures.map((t) => ({ name: t.name, ...t.getSize() })),
    materials: container.materials.map((m) => m.getClassName()),
    min: b.min,
    max: b.max,
  };
}

// Rendered on demand, not in a loop: a continuous loop on the software rasteriser starves
// the screenshot call.
function frames(n) {
  for (let i = 0; i < n; i++) scene.render();
}

function frame(min, max, alpha, beta, zoom = 1) {
  const center = min.add(max).scale(0.5);
  const radius = max.subtract(min).length() / 2;
  const aspect = engine.getRenderWidth() / engine.getRenderHeight();
  const half = Math.min(camera.fov / 2, Math.atan(Math.tan(camera.fov / 2) * aspect));
  camera.setTarget(center);
  camera.alpha = alpha;
  camera.beta = beta;
  camera.radius = (radius / Math.sin(half)) * 0.9 * zoom;
  // Keep the shadow frustum tight around the subject.
  sun.position = center.subtract(sunDir.scale(radius * 4 + 5));
  sun.shadowMinZ = 0.1;
  sun.shadowMaxZ = radius * 8 + 12;
}

window.__load = async ({ url, lods }) => {
  const main = await loadOne(url, 0);
  state.main = main;
  const width = main.max.x - main.min.x;
  let x = main.max.x;
  for (const lodUrl of lods ?? []) {
    // Placed far away first, moved next to LOD0 only for the "lods" view.
    const lod = await loadOne(lodUrl, 0);
    x += width * 1.15;
    lod.offsetX = x - main.max.x;
    lod.container.meshes[0].setEnabled(false);
    state.lods.push(lod);
  }
  await scene.whenReadyAsync();
  const v = (p) => [p.x, p.y, p.z].map((n) => Number(n.toFixed(4)));
  return {
    engine: Engine.Version,
    webgl: engine.webGLVersion,
    triangles: main.triangles,
    lodTriangles: state.lods.map((l) => l.triangles),
    textures: main.textures,
    materials: main.materials,
    min: v(main.min),
    max: v(main.max),
  };
};

const H = Math.PI / 2;
window.__view = async (name) => {
  const { min, max } = state.main;
  ref.setEnabled(false);
  for (const lod of state.lods) lod.container.meshes[0].setEnabled(false);
  if (name === 'front') frame(min, max, H, 1.35);
  else if (name === 'left') frame(min, max, H + Math.PI / 4, 1.2);
  else if (name === 'right') frame(min, max, H - Math.PI / 4, 1.2);
  else if (name === 'back') frame(min, max, H + Math.PI, 1.35);
  else if (name === 'top') frame(min, max, H, 0.35);
  else if (name === 'close') frame(min, max, H - 0.6, 1.15, 0.45);
  else if (name === 'scale') {
    ref.position.set(max.x + 0.45, 0.85, 0);
    ref.setEnabled(true);
    const rmax = new Vector3(max.x + 0.7, Math.max(max.y, 1.7), Math.max(max.z, 0.125));
    frame(new Vector3(min.x, 0, Math.min(min.z, -0.125)), rmax, H - 0.35, 1.35, 1.15);
  } else if (name === 'lods') {
    let far = max.clone();
    for (const lod of state.lods) {
      const rootNode = lod.container.meshes[0];
      rootNode.position.x = lod.offsetX;
      rootNode.setEnabled(true);
      far = new Vector3(Math.max(far.x, lod.max.x + lod.offsetX), far.y, far.z);
    }
    frame(min, far, H, 1.3, 1.1);
  } else throw new Error('unknown view ' + name);
  await scene.whenReadyAsync();
  frames(3);
  return true;
};

window.__ready = true;
