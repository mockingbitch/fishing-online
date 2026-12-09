import { PBRMaterial } from '@babylonjs/core/Materials/PBR/pbrMaterial';
import { RawTexture } from '@babylonjs/core/Materials/Textures/rawTexture';
import { Texture } from '@babylonjs/core/Materials/Textures/texture';
import { Color3 } from '@babylonjs/core/Maths/math.color';
import { Quaternion, Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { AbstractMesh } from '@babylonjs/core/Meshes/abstractMesh';
import { CreateCylinder } from '@babylonjs/core/Meshes/Builders/cylinderBuilder';
import { CreateSphere } from '@babylonjs/core/Meshes/Builders/sphereBuilder';
import type { Mesh } from '@babylonjs/core/Meshes/mesh';
import { TransformNode } from '@babylonjs/core/Meshes/transformNode';
import type { Scene } from '@babylonjs/core/scene';
import { fishingConfig } from './fishingConfig';
import type { Point3 } from './rope';

export interface BottomTackleOptions {
  scene: Scene;
  name: string;
  /** Layer of the rod: the painted tip, rests, bell and tip glow share it (the rod tip inset draws them). */
  rodLayerMask?: number;
  groundHeight: (x: number, z: number) => number;
  waterLevel: number;
}

/** What AnglerRig hands over each frame, after it wrote the rod path. */
export interface BottomTackleFrame {
  /** The rod lies on its rests (bottom fishing, WAITING or BITING). */
  resting: boolean;
  /** The rod drawn is the bottom rod: its tip is painted. */
  painted: boolean;
  /** Where the sinker hangs or flies, or null when it is not shown (under water, in a fight, float fishing). */
  sinkerAt: Point3 | null;
  tipDy: number;
  /** The way the rod points on the ground plane. */
  yaw: number;
  /** The rod's centre line, AnglerRig's layout (butt, then hand to tip). */
  rodPath: Float32Array;
  /** The rear rest's fork. */
  restHand: Point3;
  /** Night: the glow stick goes on the tip. */
  night: boolean;
  frameSeconds: number;
}

const UP = new Vector3(0, 1, 0);

/**
 * The tackle of bottom fishing around an AnglerRig (Phase 6, docs/content/techniques/bottom-fishing.md
 * 3.4): the painted tip (orange and white bands), the sinker that replaces the float, the two rests,
 * the bell that swings with the tip, a glow stick on the tip at night and the sinker's splash.
 * Presentation only: everything it shows comes from the server's state through AnglerRig.
 *
 * In its own module so that it can be loaded as a separate chunk (the main chunk is near its size
 * budget); AnglerRig creates it as soon as the chunk arrives.
 */
export class BottomTackle {
  private readonly options: BottomTackleOptions;
  private readonly materials: PBRMaterial[] = [];
  private readonly paint: PBRMaterial;
  private readonly paintBase: Color3;
  private readonly paintTexture: RawTexture;
  private readonly paintedTip: Mesh;
  private readonly sinker: Mesh;
  private readonly rests: Mesh[] = [];
  private readonly bellRoot: TransformNode;
  private readonly tipGlow: Mesh;
  private readonly splash: Mesh;
  private splashAge = Number.POSITIVE_INFINITY;
  private bellAngle = 0;
  private bellSpeed = 0;
  private lastTipDy = 0;
  private readonly quat = new Quaternion();
  private readonly dir = new Vector3();

  constructor(options: BottomTackleOptions) {
    this.options = options;
    const { scene, name } = options;
    const bottom = fishingConfig.bottom;
    const rodLayer = (mesh: AbstractMesh) => {
      mesh.isPickable = false;
      if (options.rodLayerMask !== undefined) mesh.layerMask = options.rodLayerMask;
      mesh.setEnabled(false);
    };
    this.paintTexture = bandTexture(scene, bottom.paintedBands);
    const paint = (this.paint = this.material('painted-tip', new Color3(1, 1, 1), 0.5));
    paint.albedoTexture = this.paintTexture;
    // Fluorescent paint, like the float's: glows with the daylight (setGlow).
    paint.emissiveTexture = this.paintTexture;
    this.paintBase = new Color3(0.45, 0.45, 0.45);
    paint.emissiveColor = this.paintBase.clone();
    this.paintedTip = CreateCylinder(`${name}-painted-tip`, { diameter: bottom.paintedTipDiameterM, height: 1, tessellation: 8 }, scene);
    this.paintedTip.material = paint;
    this.paintedTip.rotationQuaternion = new Quaternion();
    rodLayer(this.paintedTip);

    this.sinker = CreateSphere(`${name}-sinker`, { diameterX: bottom.sinkerDiameterM * 0.8, diameterY: bottom.sinkerDiameterM, diameterZ: bottom.sinkerDiameterM * 0.8, segments: 8 }, scene);
    this.sinker.material = this.material('sinker', new Color3(0.28, 0.29, 0.3), 0.35);
    this.sinker.isPickable = false;
    this.sinker.setEnabled(false);

    const restMaterial = this.material('rest', new Color3(0.32, 0.24, 0.15), 0.8);
    for (let i = 0; i < 2; i++) {
      const rest = CreateCylinder(`${name}-rest-${i}`, { diameter: bottom.restDiameterM, height: 1, tessellation: 6 }, scene);
      rest.material = restMaterial;
      rodLayer(rest);
      this.rests.push(rest);
    }

    this.bellRoot = new TransformNode(`${name}-bell`, scene);
    const bellBody = CreateSphere(`${name}-bell-body`, { diameterX: bottom.bellDiameterM, diameterY: bottom.bellDiameterM * 1.15, diameterZ: bottom.bellDiameterM, segments: 8 }, scene);
    bellBody.position.y = -bottom.bellDropM;
    const bellMaterial = this.material('bell', new Color3(0.85, 0.68, 0.2), 0.25);
    bellMaterial.metallic = 0.8;
    bellBody.material = bellMaterial;
    const bellCord = CreateCylinder(`${name}-bell-cord`, { diameter: 0.002, height: bottom.bellDropM, tessellation: 4 }, scene);
    bellCord.position.y = -bottom.bellDropM / 2;
    bellCord.material = this.material('bell-cord', new Color3(0.1, 0.1, 0.1), 0.7);
    for (const mesh of [bellBody, bellCord]) {
      mesh.parent = this.bellRoot;
      rodLayer(mesh);
      mesh.setEnabled(true);
    }
    this.bellRoot.setEnabled(false);

    const tipGlowMaterial = this.material('tip-glow', new Color3(...fishingConfig.night.stickColor), 1);
    tipGlowMaterial.unlit = true;
    this.tipGlow = CreateCylinder(`${name}-tip-glow`, { diameter: bottom.tipGlowDiameterM, height: 1, tessellation: 6 }, scene);
    this.tipGlow.material = tipGlowMaterial;
    this.tipGlow.rotationQuaternion = new Quaternion();
    rodLayer(this.tipGlow);

    const splashMaterial = this.material('splash', new Color3(0.9, 0.95, 1), 0.3);
    splashMaterial.transparencyMode = PBRMaterial.PBRMATERIAL_ALPHABLEND;
    splashMaterial.disableDepthWrite = true;
    this.splash = CreateCylinder(`${name}-splash`, { diameterTop: bottom.splashDiameterM * 0.35, diameterBottom: bottom.splashDiameterM, height: 1, tessellation: 12 }, scene);
    this.splash.material = splashMaterial;
    this.splash.isPickable = false;
    this.splash.setEnabled(false);
  }

  /** The paint's fluorescent glow, 0..1 (AnglerRig.setLight: daylight only). */
  setGlow(glow: number): void {
    this.paint.emissiveColor.set(this.paintBase.r * glow, this.paintBase.g * glow, this.paintBase.b * glow);
  }

  /** The sinker hit the water here: a column of water rises and falls back. */
  splashAt(x: number, z: number): void {
    if (!Number.isFinite(x) || !Number.isFinite(z)) return;
    this.splash.position.set(x, this.options.waterLevel, z);
    this.splashAge = 0;
  }

  debug() {
    return {
      sinkerVisible: this.sinker.isEnabled(),
      paintedTipVisible: this.paintedTip.isEnabled(),
      bellVisible: this.bellRoot.isEnabled(),
      bellAngle: this.bellAngle,
      tipGlowOn: this.tipGlow.isEnabled(),
      splashVisible: this.splash.isEnabled(),
    };
  }

  /**
   * Painted tip (whenever the bottom rod is drawn), sinker, rests, bell and the tip's glow stick
   * (while the rod rests), and the sinker's splash. Reads the rod path AnglerRig just wrote.
   */
  update(f: BottomTackleFrame): void {
    const cfg = fishingConfig.bottom;
    const { resting, tipDy, yaw, frameSeconds } = f;
    const sinkerShown = f.sinkerAt !== null;
    if (this.sinker.isEnabled() !== sinkerShown) this.sinker.setEnabled(sinkerShown);
    if (f.sinkerAt) this.sinker.position.set(f.sinkerAt.x, f.sinkerAt.y, f.sinkerAt.z);

    const path = f.rodPath;
    const n = fishingConfig.rod.points;
    const tx = path[(n - 1) * 3] as number;
    const ty = path[(n - 1) * 3 + 1] as number;
    const tz = path[(n - 1) * 3 + 2] as number;
    // Direction of the rod's last segment, towards the tip.
    let dx = tx - (path[(n - 2) * 3] as number);
    let dy = ty - (path[(n - 2) * 3 + 1] as number);
    let dz = tz - (path[(n - 2) * 3 + 2] as number);
    const segment = Math.hypot(dx, dy, dz) || 1;
    dx /= segment;
    dy /= segment;
    dz /= segment;
    this.dir.set(dx, dy, dz);
    Quaternion.FromUnitVectorsToRef(UP, this.dir, this.quat);

    if (this.paintedTip.isEnabled() !== f.painted) this.paintedTip.setEnabled(f.painted);
    if (f.painted) {
      const length = Math.min(cfg.paintedTipM, segment);
      this.paintedTip.position.set(tx - (dx * length) / 2, ty - (dy * length) / 2, tz - (dz * length) / 2);
      this.paintedTip.scaling.set(1, length, 1);
      (this.paintedTip.rotationQuaternion as Quaternion).copyFrom(this.quat);
    }

    for (let i = 0; i < this.rests.length; i++) {
      const rest = this.rests[i] as Mesh;
      if (rest.isEnabled() !== resting) rest.setEnabled(resting);
    }
    if (resting) {
      const r = f.restHand;
      const fwdX = Math.sin(yaw);
      const fwdZ = Math.cos(yaw);
      const span = cfg.frontRestM - cfg.rearRestM;
      const lift = span * Math.tan(cfg.restElevationRad);
      for (let i = 0; i < 2; i++) {
        const x = r.x + fwdX * span * i;
        const y = r.y + lift * i;
        const z = r.z + fwdZ * span * i;
        const ground = Math.max(this.options.groundHeight(x, z), this.options.waterLevel) - 0.1;
        const height = Math.max(0.05, y - ground);
        const rest = this.rests[i] as Mesh;
        rest.position.set(x, ground + height / 2, z);
        rest.scaling.set(1, height, 1);
      }
    }

    // The bell hangs from a clip on the rod and swings with the tip's movement (a damped pendulum).
    if (this.bellRoot.isEnabled() !== resting) this.bellRoot.setEnabled(resting);
    const dt = Math.min(0.05, Math.max(0, frameSeconds));
    if (resting && dt > 0) {
      const tipSpeed = (tipDy - this.lastTipDy) / dt;
      const target = Math.max(-cfg.bellMaxSwingRad, Math.min(cfg.bellMaxSwingRad, -tipSpeed * cfg.bellSwingPerMs));
      const k = cfg.bellSpringRate * cfg.bellSpringRate;
      this.bellSpeed += (k * (target - this.bellAngle) - 2 * cfg.bellDamping * this.bellSpeed) * dt;
      this.bellAngle = Math.max(-cfg.bellMaxSwingRad, Math.min(cfg.bellMaxSwingRad, this.bellAngle + this.bellSpeed * dt));
      const back = Math.min(cfg.bellFromTipM, segment);
      this.bellRoot.position.set(tx - dx * back, ty - dy * back, tz - dz * back);
      // Swings in the vertical plane of the rod.
      this.bellRoot.rotation.set(this.bellAngle, yaw, 0);
    } else if (!resting) {
      this.bellAngle = this.bellSpeed = 0;
    }
    this.lastTipDy = resting ? tipDy : 0;

    const glow = resting && f.night;
    if (this.tipGlow.isEnabled() !== glow) this.tipGlow.setEnabled(glow);
    if (glow) {
      const half = cfg.tipGlowLengthM / 2;
      this.tipGlow.position.set(tx + dx * half, ty + dy * half, tz + dz * half);
      this.tipGlow.scaling.set(1, cfg.tipGlowLengthM, 1);
      (this.tipGlow.rotationQuaternion as Quaternion).copyFrom(this.quat);
    }

    // The sinker's splash: a column of water that rises and falls back.
    this.splashAge += frameSeconds;
    const u = this.splashAge / cfg.splashSeconds;
    const splashing = u < 1;
    if (this.splash.isEnabled() !== splashing) this.splash.setEnabled(splashing);
    if (splashing) {
      const h = Math.max(0.01, cfg.splashHeightM * Math.sin(Math.PI * Math.min(1, u * 1.3)));
      this.splash.scaling.set(1 + u, h, 1 + u);
      this.splash.position.y = this.options.waterLevel + h / 2;
      this.splash.visibility = 0.8 * (1 - u);
    }
  }

  /** Nothing of the tackle shows until the next update. */
  hide(): void {
    this.sinker.setEnabled(false);
    this.paintedTip.setEnabled(false);
    this.bellRoot.setEnabled(false);
    this.tipGlow.setEnabled(false);
    for (const rest of this.rests) rest.setEnabled(false);
  }

  reset(): void {
    this.splashAge = Number.POSITIVE_INFINITY;
    this.splash.setEnabled(false);
    this.bellAngle = this.bellSpeed = 0;
  }

  dispose(): void {
    this.paintedTip.dispose();
    this.sinker.dispose();
    for (const rest of this.rests) rest.dispose();
    this.rests.length = 0;
    this.bellRoot.dispose(false, false);
    this.tipGlow.dispose();
    this.splash.dispose();
    this.paintTexture.dispose();
    for (const material of this.materials) material.dispose();
    this.materials.length = 0;
  }

  private material(name: string, color: Color3, roughness: number): PBRMaterial {
    const material = new PBRMaterial(`${this.options.name}-${name}`, this.options.scene);
    material.albedoColor = color;
    material.metallic = 0;
    material.roughness = roughness;
    this.materials.push(material);
    return material;
  }
}

/** Orange and white bands along a cylinder's height (v), for the painted rod tip. */
function bandTexture(scene: Scene, bands: number): RawTexture {
  const count = Math.max(2, Math.round(bands));
  const data = new Uint8Array(2 * count * 4);
  for (let y = 0; y < count; y++) {
    const orange = y % 2 === 0;
    for (let x = 0; x < 2; x++) {
      const i = (y * 2 + x) * 4;
      data[i] = 255;
      data[i + 1] = orange ? 96 : 250;
      data[i + 2] = orange ? 16 : 245;
      data[i + 3] = 255;
    }
  }
  const texture = RawTexture.CreateRGBATexture(data, 2, count, scene, false, false, Texture.NEAREST_SAMPLINGMODE);
  texture.name = 'painted-tip-bands';
  return texture;
}
