import type { Camera } from '@babylonjs/core/Cameras/camera';
import { TargetCamera } from '@babylonjs/core/Cameras/targetCamera';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import { Viewport } from '@babylonjs/core/Maths/math.viewport';
import type { AbstractMesh } from '@babylonjs/core/Meshes/abstractMesh';
import type { Scene } from '@babylonjs/core/scene';
import type { Mannequin } from '../player/mannequin';
import type { QualityLevel } from '../quality';
import { AnglerRig, type RigLight } from './anglerRig';
import { fishingConfig } from './fishingConfig';
import { isOnWater, type FishingFrame } from './frame';
import { floatInsetWidthM, type FishingGear } from './gear';
import type { Point3 } from './rope';

/** Meshes with this layer are not drawn by the float inset: the angler and the rod would be in its way. */
export const ANGLER_LAYER = 0x1;
const ALL_BUT_ANGLER = 0x0ffffffe;

export interface FishingSceneOptions {
  scene: Scene;
  mainCamera: Camera;
  frame: FishingFrame;
  gear: FishingGear;
  mannequin: Mannequin;
  /** Feet of the character this frame, and the way it is drawn facing. */
  player: { readonly position: Point3; readonly facing: number };
  groundHeight: (x: number, z: number) => number;
  waterLevel: number;
  quality: QualityLevel;
}

/** Inset rectangle as shares of the canvas, x from the left and y from the bottom. */
export interface ZoomRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

/**
 * The local player's fishing in the 3D scene: their AnglerRig (rod, line, float,
 * ripples, fish shadow), plus what only the player themself gets, the float inset camera.
 * Other players' rigs are drawn by RemotePlayers, without an inset.
 */
export class FishingScene {
  readonly zoomCamera: TargetCamera;
  /** Rod meshes, for the shadow generator. */
  readonly casters: AbstractMesh[];
  readonly rig: AnglerRig;

  private readonly options: FishingSceneOptions;
  private readonly scene: Scene;
  private readonly anchor = new Vector3();
  private level: QualityLevel;
  /** Width of water the inset shows: wide enough for the furthest drift in game-data. */
  private readonly insetWidthM: number;
  private zoomOn = false;

  constructor(options: FishingSceneOptions) {
    this.options = options;
    this.scene = options.scene;
    this.level = options.quality;
    this.insetWidthM = floatInsetWidthM(options.gear.maxFloatDriftM, fishingConfig.zoom.widthM, fishingConfig.zoom.driftMarginM);

    // The angler is on its own layer so the float inset can leave it out.
    for (const mesh of options.mannequin.meshes) mesh.layerMask = ANGLER_LAYER;
    this.rig = new AnglerRig({
      scene: options.scene,
      name: 'fishing',
      mannequin: options.mannequin,
      player: options.player,
      gear: options.gear,
      groundHeight: options.groundHeight,
      waterLevel: options.waterLevel,
      lineSegments: fishingConfig.line.segments,
      ripples: fishingConfig.effects.ripples,
      rodLayerMask: ANGLER_LAYER,
    });
    this.casters = this.rig.casters;

    this.zoomCamera = new TargetCamera('float-zoom', new Vector3(0, 3, 0), options.scene);
    this.zoomCamera.minZ = 0.5;
    this.zoomCamera.maxZ = 3000;
    this.zoomCamera.layerMask = ALL_BUT_ANGLER;
    this.applyZoomRect();
    options.scene.activeCameras = [options.mainCamera];
  }

  /** Bend drawn this frame, 0..1. For diagnostics. */
  get bend(): number {
    return this.rig.bend;
  }

  /** Where the inset is on the canvas, for the frame the HUD draws around it. */
  get zoomRect(): ZoomRect {
    return fishingConfig.zoom[this.level];
  }

  get zoomActive(): boolean {
    return this.zoomOn;
  }

  setQuality(level: QualityLevel): void {
    this.level = level;
    this.applyZoomRect();
  }

  /** The light the own line, float and fish are drawn with (AnglerRig.setLight), from the sky. */
  setLight(light: RigLight): void {
    this.rig.setLight(light);
  }

  /** Numbers of what is drawn, for the smoke check. Allocates. */
  debug() {
    return { ...this.rig.debug(), zoomActive: this.zoomOn };
  }

  /** Call once per frame, after the character has been posed and placed. */
  update(frameSeconds: number): void {
    const { frame, player, waterLevel } = this.options;
    this.rig.update(frame, frameSeconds);

    // Float inset: while the float is on the water, unless the player turned it off.
    const wantZoom = frame.status === 'fishing' && isOnWater(frame.phase) && frame.zoomEnabled;
    if (wantZoom !== this.zoomOn) {
      this.zoomOn = wantZoom;
      this.scene.activeCameras = wantZoom ? [this.options.mainCamera, this.zoomCamera] : [this.options.mainCamera];
    }
    if (wantZoom) {
      const zoom = fishingConfig.zoom;
      const sightX = frame.floatX - player.position.x;
      const sightZ = frame.floatZ - player.position.z;
      const sight = Math.hypot(sightX, sightZ) || 1;
      this.zoomCamera.position.set(
        player.position.x + (sightX / sight) * zoom.forwardM,
        player.position.y + zoom.heightM,
        player.position.z + (sightZ / sight) * zoom.forwardM,
      );
      // Aimed at where the float rests, not at the float: drifting sideways must show.
      this.anchor.set(frame.floatX, waterLevel + 0.1, frame.floatZ);
      const distance = Vector3.Distance(this.zoomCamera.position, this.anchor);
      const engine = this.scene.getEngine();
      const rect = this.zoomRect;
      const aspect = (rect.w * engine.getRenderWidth()) / Math.max(1, rect.h * engine.getRenderHeight());
      this.zoomCamera.fov = 2 * Math.atan(this.insetWidthM / aspect / 2 / Math.max(1, distance));
      this.zoomCamera.setTarget(this.anchor);
    }
  }

  /** Back to "not fishing" at once: the game stopped or the connection is gone. */
  reset(): void {
    this.rig.reset();
    if (this.zoomOn) {
      this.zoomOn = false;
      this.scene.activeCameras = [this.options.mainCamera];
    }
  }

  dispose(): void {
    const scene = this.scene;
    scene.activeCameras = null;
    scene.activeCamera = this.options.mainCamera;
    this.zoomCamera.dispose();
    this.rig.dispose();
  }

  private applyZoomRect(): void {
    const rect = this.zoomRect;
    this.zoomCamera.viewport = new Viewport(rect.x, rect.y, rect.w, rect.h);
  }
}
