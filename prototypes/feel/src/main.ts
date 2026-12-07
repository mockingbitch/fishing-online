/**
 * Presenter: Babylon.js scene, input, audio and HUD around the pure game logic.
 * Grey-box on purpose. Nothing here decides an outcome.
 */
import {
  Color3,
  Color4,
  DirectionalLight,
  DynamicTexture,
  Engine,
  HemisphericLight,
  MeshBuilder,
  Scene,
  StandardMaterial,
  TransformNode,
  UniversalCamera,
  Vector3,
  Viewport,
  type LinesMesh,
  type Mesh,
} from '@babylonjs/core';
import { GameAudio } from './audio';
import { gear, session, SIM_DT, species, type SpeciesId } from './config';
import { Game, type GameInput } from './game';
import { Hud, statsJson } from './hud';
import { applyLook, type Look } from './look';
import { clamp, createRng } from './sim/rng';

// ---------------------------------------------------------------- debug parameters
const params = new URLSearchParams(location.search);
const debug = {
  bot: params.get('bot') === '1',
  autostart: params.get('autostart') === '1' || params.get('bot') === '1',
  speed: clamp(Number(params.get('speed')) || 1, 0.1, 20),
  wait: params.has('wait') ? Math.max(0, Number(params.get('wait')) || 0) : null,
  seed: params.has('seed') ? Number(params.get('seed')) || 1 : (Date.now() & 0xffffffff) >>> 0,
  species: params.get('species') as SpeciesId | null,
  /** Look-dev layer (lighting, water, props). ?look=0 gives the grey-box scene. */
  look: params.get('look') !== '0',
};

const game = new Game(createRng(debug.seed));
if (debug.wait !== null) game.waitOverrideS = debug.wait;
if (debug.species && debug.species in species) game.forcedSpecies = debug.species;

const audio = new GameAudio();
const hud = new Hud();
const options = { blind: false, revealed: false, hints: true, showStats: false };

// ---------------------------------------------------------------- scene
const canvas = document.getElementById('view') as HTMLCanvasElement;
const engine = new Engine(canvas, true);
const scene = new Scene(engine);
const SKY = new Color3(0.63, 0.78, 0.87);
scene.clearColor = new Color4(SKY.r, SKY.g, SKY.b, 1);
scene.fogMode = Scene.FOGMODE_LINEAR;
scene.fogColor = SKY;
scene.fogStart = 50;
scene.fogEnd = 150;

const hemi = new HemisphericLight('hemi', new Vector3(0.2, 1, -0.3), scene);
hemi.intensity = 0.85;
const sun = new DirectionalLight('sun', new Vector3(-0.4, -1, 0.5), scene);
sun.intensity = 0.5;

function flatMaterial(name: string, color: Color3, alpha = 1): StandardMaterial {
  const mat = new StandardMaterial(name, scene);
  mat.diffuseColor = color;
  mat.specularColor = new Color3(0.05, 0.05, 0.05);
  mat.alpha = alpha;
  return mat;
}

// Water with a blotchy texture, so sideways float movement has a visible reference.
const water = MeshBuilder.CreateGround('water', { width: 400, height: 400 }, scene);
water.position.z = 180;
const waterTex = new DynamicTexture('waterTex', 256, scene, true);
{
  const ctx = waterTex.getContext();
  ctx.fillStyle = '#2c6f7c';
  ctx.fillRect(0, 0, 256, 256);
  const blotch = createRng(11);
  for (let i = 0; i < 90; i++) {
    ctx.fillStyle = blotch() < 0.5 ? 'rgba(150, 205, 212, 0.5)' : 'rgba(14, 62, 74, 0.5)';
    // Tall in v: the water is seen at a grazing angle, which squashes that axis.
    ctx.fillRect(blotch() * 256, blotch() * 256, 3 + blotch() * 9, 14 + blotch() * 40);
  }
  waterTex.update();
}
waterTex.anisotropicFilteringLevel = 16;
waterTex.uScale = 130;
waterTex.vScale = 130;
const waterMat = flatMaterial('waterMat', new Color3(1, 1, 1));
waterMat.diffuseTexture = waterTex;
waterMat.specularColor = new Color3(0.25, 0.25, 0.25);
water.material = waterMat;

const bank = MeshBuilder.CreateBox('bank', { width: 80, height: 1, depth: 12 }, scene);
bank.position.set(0, -0.1, -5);
bank.material = flatMaterial('bankMat', new Color3(0.36, 0.42, 0.24));

const farBank = MeshBuilder.CreateBox('farBank', { width: 400, height: 3, depth: 8 }, scene);
farBank.position.set(0, 1, 112);
farBank.material = flatMaterial('farMat', new Color3(0.2, 0.32, 0.2));
const treeMat = flatMaterial('treeMat', new Color3(0.14, 0.28, 0.16));
const trees: Mesh[] = [];
{
  const treeRng = createRng(3);
  for (let i = 0; i < 26; i++) {
    const height = 7 + treeRng() * 9;
    const tree = MeshBuilder.CreateCylinder(`tree${i}`, { diameterTop: 0, diameterBottom: 5 + treeRng() * 4, height }, scene);
    tree.position.set(-150 + i * 12 + treeRng() * 6, 2 + height / 2, 110 + treeRng() * 3);
    tree.material = treeMat;
    trees.push(tree);
  }
}

// ---------------------------------------------------------------- cameras
const MAIN_POS = new Vector3(-0.9, 2.5, -4.6);
const REST_TARGET = new Vector3(0.6, 0.9, 14);
const mainCam = new UniversalCamera('main', MAIN_POS.clone(), scene);
mainCam.fov = 0.95;
mainCam.minZ = 0.05;
mainCam.setTarget(REST_TARGET);
const camTarget = REST_TARGET.clone();

// Zoom camera on the float, shown as an inset. Must match #zoom-frame in index.html.
const ZOOM_VIEW = { x: 0.68, y: 0.62, w: 0.3, h: 0.34 };
const ZOOM_WIDTH_M = 2.4;
const zoomCam = new UniversalCamera('zoom', new Vector3(0.35, 2.3, -0.5), scene);
zoomCam.minZ = 0.5;
// The rod and the hand sit between this camera and the float, so it does not render them.
const ROD_LAYER = 0x1;
zoomCam.layerMask = 0x0ffffffe;
zoomCam.viewport = new Viewport(ZOOM_VIEW.x, ZOOM_VIEW.y, ZOOM_VIEW.w, ZOOM_VIEW.h);
let zoomOn = false;
scene.activeCameras = [mainCam];

// ---------------------------------------------------------------- rod, line, float
const ORIGIN = new Vector3(0.35, 0, 0.8);
const HAND = new Vector3(0.35, 1.5, 0.2);
const ROD_LEN = 3.2;
const ROD_POINTS = 12;
const LINE_POINTS = 20;

const hand = MeshBuilder.CreateBox('hand', { size: 0.12 }, scene);
hand.position.copyFrom(HAND);
hand.material = flatMaterial('handMat', new Color3(0.75, 0.6, 0.5));
hand.layerMask = ROD_LAYER;

const rodPath: Vector3[] = Array.from({ length: ROD_POINTS }, (_, i) => new Vector3(0, i * 0.1, 0));
let rod: Mesh = MeshBuilder.CreateTube('rod', { path: rodPath, radius: 0.018, tessellation: 6, updatable: true }, scene);
rod.material = flatMaterial('rodMat', new Color3(0.12, 0.12, 0.14));
rod.layerMask = ROD_LAYER;

const linePath: Vector3[] = Array.from({ length: LINE_POINTS }, (_, i) => new Vector3(0, 0, i * 0.1));
let line: LinesMesh = MeshBuilder.CreateLines('line', { points: linePath, updatable: true }, scene);
line.color = new Color3(0.95, 0.95, 0.9);

const floatRoot = new TransformNode('float', scene);
const stem = MeshBuilder.CreateCylinder('stem', { diameter: 0.05, height: 0.26 }, scene);
stem.position.y = 0.13;
stem.parent = floatRoot;
const stemMat = flatMaterial('stemMat', new Color3(0.9, 0.12, 0.1));
stemMat.emissiveColor = new Color3(0.35, 0.03, 0.03);
stem.material = stemMat;
const floatTip = MeshBuilder.CreateSphere('floatTip', { diameter: 0.08 }, scene);
floatTip.position.y = 0.28;
floatTip.parent = floatRoot;
const tipMat = flatMaterial('tipMat', new Color3(1, 0.75, 0.1));
tipMat.emissiveColor = new Color3(0.4, 0.28, 0.02);
floatTip.material = tipMat;
const floatBody = MeshBuilder.CreateCylinder('floatBody', { diameter: 0.07, height: 0.14 }, scene);
floatBody.position.y = -0.07;
floatBody.parent = floatRoot;
floatBody.material = flatMaterial('bodyMat', new Color3(0.95, 0.95, 0.95));

const fishShadow = MeshBuilder.CreateDisc('fishShadow', { radius: 0.5, tessellation: 20 }, scene);
fishShadow.rotation.x = Math.PI / 2;
const shadowMat = flatMaterial('shadowMat', new Color3(0.03, 0.08, 0.09), 0);
fishShadow.material = shadowMat;
fishShadow.isVisible = false;

// ---------------------------------------------------------------- look-dev layer
const look: Look | null = debug.look
  ? applyLook({
      scene,
      cameras: [mainCam, zoomCam],
      sun,
      hemi,
      water,
      bank,
      farBank,
      trees,
      hand,
      rod: () => rod,
      bankTopY: 0.4,
      bankEdgeZ: 1,
    }, params.has('skyrot') ? Number(params.get('skyrot')) || 0 : undefined)
  : null;

// ---------------------------------------------------------------- ripples
interface Ripple {
  mesh: Mesh;
  mat: StandardMaterial;
  age: number;
  life: number;
  size: number;
}
const ripples: Ripple[] = [];
for (let i = 0; i < 14; i++) {
  const mesh = MeshBuilder.CreateTorus(`ripple${i}`, { diameter: 1, thickness: 0.035, tessellation: 28 }, scene);
  const mat = flatMaterial(`rippleMat${i}`, new Color3(0.9, 0.97, 1), 0);
  mat.emissiveColor = new Color3(0.5, 0.6, 0.65);
  mesh.material = mat;
  mesh.isVisible = false;
  ripples.push({ mesh, mat, age: 0, life: 0, size: 1 });
}
let rippleIndex = 0;

function spawnRipple(at: Vector3, size: number, life = 1.1): void {
  const r = ripples[rippleIndex];
  rippleIndex = (rippleIndex + 1) % ripples.length;
  r.mesh.position.set(at.x, 0.02, at.z);
  r.age = 0;
  r.life = life;
  r.size = size;
  r.mesh.isVisible = true;
}

function updateRipples(dt: number): void {
  for (const r of ripples) {
    if (!r.mesh.isVisible) continue;
    r.age += dt;
    const u = r.age / r.life;
    if (u >= 1) {
      r.mesh.isVisible = false;
      continue;
    }
    const scale = 0.15 + r.size * u;
    r.mesh.scaling.set(scale, 1, scale);
    r.mat.alpha = 0.75 * (1 - u);
  }
}

// ---------------------------------------------------------------- input
const latched = { down: false, pressed: false, released: false, dragDelta: 0 };
let running = false;
let wheelAccum = 0;
const WHEEL_STEP = 80;

function primary(down: boolean): void {
  if (!running || debug.bot || down === latched.down) return;
  latched.down = down;
  if (down) latched.pressed = true;
  else latched.released = true;
}

canvas.addEventListener('pointerdown', (e) => {
  if (e.button === 0) primary(true);
});
window.addEventListener('pointerup', (e) => {
  if (e.button === 0) primary(false);
});
window.addEventListener('blur', () => primary(false));
canvas.addEventListener('contextmenu', (e) => e.preventDefault());
canvas.addEventListener(
  'wheel',
  (e) => {
    e.preventDefault();
    if (!running) return;
    // Accumulate so a trackpad swipe (dozens of small events) moves the drag a few steps, not all the way.
    const unit = e.deltaMode === WheelEvent.DOM_DELTA_PIXEL ? e.deltaY : e.deltaY * 40;
    wheelAccum += unit;
    while (Math.abs(wheelAccum) >= WHEEL_STEP) {
      latched.dragDelta += wheelAccum < 0 ? gear.dragStepN : -gear.dragStepN;
      wheelAccum -= Math.sign(wheelAccum) * WHEEL_STEP;
    }
  },
  { passive: false },
);

window.addEventListener('keydown', (e) => {
  if (!running) return;
  switch (e.code) {
    case 'Space':
      e.preventDefault();
      if (!e.repeat) primary(true);
      break;
    case 'KeyW':
    case 'ArrowUp':
      latched.dragDelta += gear.dragStepN;
      break;
    case 'KeyS':
    case 'ArrowDown':
      latched.dragDelta -= gear.dragStepN;
      break;
    case 'Tab':
      e.preventDefault();
      options.showStats = !options.showStats;
      break;
    case 'KeyB':
      options.blind = !options.blind;
      options.revealed = false;
      break;
    case 'KeyR':
      if (game.phase === 'RESULT') options.revealed = true;
      break;
    case 'KeyH':
      options.hints = !options.hints;
      break;
    case 'KeyM':
      audio.setMuted(!audio.muted);
      break;
    case 'KeyC':
      void navigator.clipboard?.writeText(statsJson(game));
      break;
    case 'Digit1':
      game.forcedSpecies = 'tilapia';
      break;
    case 'Digit2':
      game.forcedSpecies = 'common_carp';
      break;
    case 'Digit3':
      game.forcedSpecies = 'grass_carp';
      break;
    case 'Digit0':
      game.forcedSpecies = null;
      break;
  }
});
window.addEventListener('keyup', (e) => {
  if (e.code === 'Space') primary(false);
});

const startOverlay = document.getElementById('start')!;
function begin(withAudio: boolean): void {
  if (running) return;
  if (withAudio) audio.start();
  startOverlay.style.display = 'none';
  running = true;
  canvas.focus();
}
startOverlay.addEventListener('click', () => begin(true));
if (debug.autostart) begin(false);

// ---------------------------------------------------------------- scripted player (debug)
let botWasDown = false;
function botInput(): GameInput {
  let down = false;
  switch (game.phase) {
    case 'IDLE':
      down = game.phaseTime > 0.3;
      break;
    case 'CHARGING':
      down = game.castPower < 0.6;
      break;
    case 'BITING':
      down = game.bite !== null && game.biteTime >= game.bite.windowStart + 0.08;
      break;
    case 'FIGHTING':
      down = game.fight !== null && !game.fight.slipping;
      break;
    case 'RESULT':
      down = game.phaseTime > 1.2 && game.phaseTime < 1.3;
      break;
  }
  const input = { down, pressed: down && !botWasDown, released: !down && botWasDown, dragDelta: 0 };
  botWasDown = down;
  return input;
}

// ---------------------------------------------------------------- presentation
let rodYaw = 0;
let rodElev = 0.8;
let strikeTimer = 0;
let lastDy = 0;
let wakeTimer = 0;
let lastOutcomeHadFish = false;
const tmpEnd = new Vector3();

function fishPoint(d: number, phi: number, out: Vector3): Vector3 {
  return out.set(ORIGIN.x + Math.sin(phi) * d, 0.03, ORIGIN.z + Math.cos(phi) * d);
}

function handleEvents(): void {
  for (const event of game.events) {
    switch (event) {
      case 'cast':
        strikeTimer = 0.2;
        break;
      case 'splash':
        audio.splash(0.5);
        spawnRipple(fishPoint(game.castDistance, 0, tmpEnd), 1.6);
        break;
      case 'hookset':
        strikeTimer = 0.3;
        audio.splash(0.9);
        spawnRipple(fishPoint(game.castDistance, 0, tmpEnd), 2.4);
        break;
      case 'miss':
        strikeTimer = 0.3;
        audio.miss();
        break;
      case 'landed':
        audio.splash(0.7);
        audio.success();
        break;
      case 'lineBreak':
        audio.snap();
        break;
      case 'hookLost':
        audio.lost();
        break;
      case 'boltTell':
      case 'bolt':
        if (game.fight) {
          audio.splash(event === 'bolt' ? 1 : 0.6);
          spawnRipple(fishPoint(game.fight.d, game.fight.phi, tmpEnd), event === 'bolt' ? 3 : 1.8);
        }
        break;
    }
  }
  game.events.length = 0;
}

function present(dt: number): void {
  const phase = game.phase;
  const fight = game.fight;
  const fighting = phase === 'FIGHTING' && fight !== null;
  const afterFight = phase === 'RESULT' && fight !== null;
  if (phase === 'RESULT') lastOutcomeHadFish = fight !== null;

  // Rod orientation.
  const tension = fighting ? fight.tension : 0;
  const bend = clamp(tension / gear.rodPowerN, 0, 1);
  const targetYaw = fighting ? fight.phi * 0.8 : 0;
  const targetElev = fighting ? 0.95 - 0.15 * bend : phase === 'CHARGING' ? 1.2 : 0.8;
  const ease = 1 - Math.exp(-8 * dt);
  rodYaw += (targetYaw - rodYaw) * ease;
  rodElev += (targetElev - rodElev) * ease;
  strikeTimer = Math.max(0, strikeTimer - dt);
  const elev = rodElev + 0.45 * (strikeTimer / 0.3);
  const dir = new Vector3(Math.sin(rodYaw) * Math.cos(elev), Math.sin(elev), Math.cos(rodYaw) * Math.cos(elev));
  const tipRest = HAND.add(dir.scale(ROD_LEN));

  // Where the line ends.
  const end = new Vector3();
  let slack = 0.4;
  let floatVisible = true;
  let floatTilt = 0;
  if (fighting || afterFight) {
    fishPoint(fight!.d, fight!.phi, end);
    slack = Math.max(0, fight!.lineOut - fight!.d);
    floatVisible = false;
  } else if (phase === 'WAITING' || phase === 'BITING') {
    const pose = game.floatPose();
    fishPoint(game.castDistance, 0, end);
    end.x += pose.dx;
    end.y = pose.dy;
    floatTilt = pose.tilt * 1.4 * (pose.dx < 0 ? 1 : -1);
    if (pose.dy < -session.plipDepthM && lastDy >= -session.plipDepthM) {
      audio.plip();
      spawnRipple(end, 0.7, 0.8);
    }
    lastDy = pose.dy;
  } else if (phase === 'CASTING') {
    const u = clamp(game.phaseTime / session.castFlightS, 0, 1);
    const target = fishPoint(game.castDistance, 0, tmpEnd);
    Vector3.LerpToRef(tipRest, target, u, end);
    end.y += 4 * 3 * u * (1 - u);
    slack = 0;
  } else {
    end.copyFrom(tipRest);
    end.y -= 1.7;
    end.z += 0.1;
    slack = 0;
    if (phase === 'RESULT' && lastOutcomeHadFish) floatVisible = false;
  }

  // Rod bends toward the line under tension.
  const toEnd = end.subtract(tipRest);
  if (toEnd.lengthSquared() > 1e-6) toEnd.normalize();
  const tip = tipRest.add(toEnd.scale(bend * 1.5));
  const control = HAND.add(dir.scale(ROD_LEN * 0.7));
  for (let i = 0; i < ROD_POINTS; i++) {
    const u = i / (ROD_POINTS - 1);
    const a = (1 - u) * (1 - u);
    const b = 2 * (1 - u) * u;
    const c = u * u;
    rodPath[i].set(
      a * HAND.x + b * control.x + c * tip.x,
      a * HAND.y + b * control.y + c * tip.y,
      a * HAND.z + b * control.z + c * tip.z,
    );
  }
  rod = MeshBuilder.CreateTube('rod', { path: rodPath, instance: rod });

  // Line: sags when slack, straight when tight. Hidden after a break.
  const broken = afterFight && game.result?.outcome === 'LINE_BREAK';
  const span = Vector3.Distance(tip, end);
  const sag = Math.min(0.9 * Math.sqrt(slack) + span * 0.008, 3);
  for (let i = 0; i < LINE_POINTS; i++) {
    const u = i / (LINE_POINTS - 1);
    Vector3.LerpToRef(tip, end, u, linePath[i]);
    linePath[i].y = Math.max(Math.min(tip.y, end.y), linePath[i].y - sag * 4 * u * (1 - u));
  }
  line = MeshBuilder.CreateLines('line', { points: linePath, instance: line });
  line.isVisible = !broken;

  // Float.
  floatRoot.setEnabled(floatVisible);
  floatRoot.position.copyFrom(end);
  floatRoot.rotation.z = floatTilt;

  // Fish shadow near the bank and wake ripples where the line enters the water.
  if (fighting) {
    const near = clamp((9 - fight.d) / 6, 0, 1);
    shadowMat.alpha = near * 0.55;
    fishShadow.isVisible = near > 0;
    fishShadow.position.set(end.x, 0.015, end.z);
    const size = 0.5 + fight.weightKg * 0.16;
    fishShadow.scaling.set(size * 0.45, size, 1);
    fishShadow.rotation.y = fight.phi;
    wakeTimer -= dt * (0.6 + Math.abs(fight.v) + fight.slipSpeed);
    if (wakeTimer <= 0) {
      wakeTimer = 0.5;
      spawnRipple(end, 0.5 + Math.min(Math.abs(fight.v), 3) * 0.4, 0.9);
    }
  } else {
    fishShadow.isVisible = false;
  }
  updateRipples(dt);

  // Main camera follows the fish and shakes near the breaking point.
  const follow = 1 - Math.exp(-3 * dt);
  if (fighting) tmpEnd.set(end.x * 0.6, 0.7, clamp(end.z * 0.8, 6, 22));
  else tmpEnd.copyFrom(REST_TARGET);
  Vector3.LerpToRef(camTarget, tmpEnd, follow, camTarget);
  const strain = fighting ? fight.tension / fight.breakN : 0;
  const shake = Math.max(0, strain - 0.8) * 0.2;
  mainCam.position.set(
    MAIN_POS.x + (Math.random() - 0.5) * shake,
    MAIN_POS.y + (Math.random() - 0.5) * shake,
    MAIN_POS.z,
  );
  mainCam.setTarget(camTarget);

  // Zoom camera on the float while waiting.
  const wantZoom = phase === 'WAITING' || phase === 'BITING';
  if (wantZoom !== zoomOn) {
    zoomOn = wantZoom;
    scene.activeCameras = zoomOn ? [mainCam, zoomCam] : [mainCam];
  }
  if (zoomOn) {
    const anchor = fishPoint(game.castDistance, 0, tmpEnd);
    anchor.y = 0.1;
    const dist = Vector3.Distance(zoomCam.position, anchor);
    const aspect = (ZOOM_VIEW.w * engine.getRenderWidth()) / (ZOOM_VIEW.h * engine.getRenderHeight());
    zoomCam.fov = 2 * Math.atan(ZOOM_WIDTH_M / aspect / 2 / dist);
    zoomCam.setTarget(anchor);
  }

  look?.update(dt);
  waterTex.uOffset += dt * 0.004;
  waterTex.vOffset += dt * 0.002;

  audio.update(dt, {
    slipSpeed: fighting ? fight.slipSpeed : 0,
    reelSpeed: fighting ? fight.reelSpeed : 0,
    strain,
    wearing: fighting && fight.wearing,
  });
  hud.update(game, options);
}

// ---------------------------------------------------------------- loop
let accumulator = 0;
const MAX_STEPS_PER_FRAME = 60;

engine.runRenderLoop(() => {
  const frameDt = Math.min(engine.getDeltaTime() / 1000, 0.1);
  if (running) {
    accumulator += frameDt * debug.speed;
    let steps = 0;
    while (accumulator >= SIM_DT && steps < MAX_STEPS_PER_FRAME) {
      const input: GameInput = debug.bot ? botInput() : { ...latched };
      const wasResult = game.phase === 'RESULT';
      game.step(input, SIM_DT);
      if (wasResult && game.phase !== 'RESULT') options.revealed = false;
      latched.pressed = false;
      latched.released = false;
      latched.dragDelta = 0;
      handleEvents();
      accumulator -= SIM_DT;
      steps++;
    }
    if (steps === MAX_STEPS_PER_FRAME) accumulator = 0;
  }
  present(frameDt);
  scene.render();
});

window.addEventListener('resize', () => engine.resize());

// Handles for debugging from the browser console.
Object.assign(window, { __game: game, __options: options, __debug: debug });
