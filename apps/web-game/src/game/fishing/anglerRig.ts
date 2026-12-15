import { VertexBuffer } from '@babylonjs/core/Buffers/buffer';
import { Constants } from '@babylonjs/core/Engines/constants';
import { PBRMaterial } from '@babylonjs/core/Materials/PBR/pbrMaterial';
import { StandardMaterial } from '@babylonjs/core/Materials/standardMaterial';
import { RawTexture } from '@babylonjs/core/Materials/Textures/rawTexture';
import { Texture } from '@babylonjs/core/Materials/Textures/texture';
import { Color3 } from '@babylonjs/core/Maths/math.color';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { AbstractMesh } from '@babylonjs/core/Meshes/abstractMesh';
import { CreateBox } from '@babylonjs/core/Meshes/Builders/boxBuilder';
import { CreateCylinder } from '@babylonjs/core/Meshes/Builders/cylinderBuilder';
import { CreateDisc } from '@babylonjs/core/Meshes/Builders/discBuilder';
import { CreateLines } from '@babylonjs/core/Meshes/Builders/linesBuilder';
import { CreatePlane } from '@babylonjs/core/Meshes/Builders/planeBuilder';
import { CreateSphere } from '@babylonjs/core/Meshes/Builders/sphereBuilder';
import { CreateTorus } from '@babylonjs/core/Meshes/Builders/torusBuilder';
import type { LinesMesh } from '@babylonjs/core/Meshes/linesMesh';
import { Mesh } from '@babylonjs/core/Meshes/mesh';
import { TransformNode } from '@babylonjs/core/Meshes/transformNode';
import type { Scene } from '@babylonjs/core/scene';
import { FishingPhase } from '@ufj/game-protocol';
import type { Mannequin } from '../player/mannequin';
import { angleDelta } from '../player/walkCycle';
import { reelTurning, type RigFrame } from '../remote/remoteFishing';
import { DynamicTube } from './dynamicTube';
import { fishingConfig } from './fishingConfig';
import { isOnWater } from './frame';
import { floatTopM, haloVisible, ringsFor } from './floatPose';
import { fillRodPath, rodBend } from './rodShape';
import { RopeSolver, tautness, type Point3 } from './rope';
import { BottomTackle } from './bottomTackle';

export interface AnglerRigOptions {
  scene: Scene;
  /** Used to tell this rig's meshes and materials apart in the inspector. */
  name: string;
  mannequin: Mannequin;
  /** Feet of the character this frame, and the way it is drawn facing. */
  player: { readonly position: Point3; readonly facing: number };
  /** Rod power and the tension under which the line counts as slack, from game-data. */
  gear: { rodPowerN: number; slackTensionN: number };
  groundHeight: (x: number, z: number) => number;
  waterLevel: number;
  /** Segments of the drawn line: many for the own line, about 8 for someone else's. */
  lineSegments: number;
  /** Ripple rings this rig can show at once. */
  ripples: number;
  /**
   * Layer of the rod, its reel handle, rests, painted tip and bell (the float inset of the local
   * player leaves its own rod out; the rod tip inset draws it).
   */
  rodLayerMask?: number;
}


/** The light of this frame that the rig is drawn with (SkyLook from SkyLighting). */
export interface RigLight {
  /** 0 by day, 1 at night: the glow stick is on. */
  readonly night: number;
  /** Mean light falling on a thin thing, linear RGB (what the line is drawn with). */
  readonly skyLight: readonly [number, number, number];
  /** Horizontal illuminance (the float's fluorescent paint glows in proportion to daylight). */
  readonly illuminance: number;
  /** Direct light (sun or moon) with its colour, linear RGB: what the facets of broken water glint with. */
  readonly keyLight: readonly [number, number, number];
  /** Luminance of the sky the calm water mirrors. */
  readonly skyRadiance: number;
  /** Cloud cover, 0 clear to 1 overcast: a deck scatters the direct beam, so broken water under it does not glint. */
  readonly weather: { readonly cover: number };
}

interface Ripple {
  mesh: Mesh;
  age: number;
  life: number;
  size: number;
}

/**
 * Rod, line, float, ripples, the hooked fish's shadow and a fish held up after landing,
 * for any angler: the local player (fed by FishingFrame) or another player (fed by
 * RemoteFishingTrack). It draws a RigFrame and nothing else.
 *
 * The rod bends by the tension in the frame over the rod's power; the line is a
 * RopeSolver fed with end positions and that same tension. Neither result goes
 * anywhere but to the GPU. The reel is drawn turning while the frame's reelSpeedMs is
 * above 0: the server reports 0 while a fight is frozen, whatever the reeling flag says.
 */
export class AnglerRig {
  /** Rod meshes, for the shadow generator. */
  readonly casters: AbstractMesh[];

  private readonly options: AnglerRigOptions;
  private readonly scene: Scene;
  private readonly rod: DynamicTube;
  private readonly rodPath: Float32Array;
  private readonly line: LinesMesh;
  readonly rope: RopeSolver;
  private readonly floatRoot: TransformNode;
  private readonly ripples: Ripple[] = [];
  private readonly fishShadow: Mesh;
  private readonly fishStreak: Mesh;
  private readonly streakMaterial: PBRMaterial;
  private readonly lineMaterial: StandardMaterial;
  private readonly crank: TransformNode;
  private readonly heldFish: Mesh;
  private readonly materials: PBRMaterial[] = [];
  private readonly glowStick: Mesh;
  private readonly glowHalo: Mesh;
  private readonly haloTexture: RawTexture;
  private readonly emissives: { material: PBRMaterial; base: Color3 }[] = [];
  private readonly hand: Point3 = { x: 0, y: 0, z: 0 };
  readonly tip: Point3 = { x: 0, y: 0, z: 0 };
  /** Where the tip would be without the bend (the first-person fight framing fits the picture to it). */
  readonly tipStraight: Point3 = { x: 0, y: 0, z: 0 };
  readonly lineEnd: Point3 = { x: 0, y: 0, z: 0 };
  /** Bottom fishing, rod on its rests: the rear rest's fork (where the rod lies) and the tip without its deflection. */
  readonly restHand: Point3 = { x: 0, y: 0, z: 0 };
  readonly tipAtRest: Point3 = { x: 0, y: 0, z: 0 };
  /** True while the rod lies on its rests (bottom fishing, WAITING or BITING). */
  resting = false;

  /** Painted tip, sinker, rests, bell, tip glow, splash; null once disposed. */
  private tackle: BottomTackle | null;
  private nightGlowing = false;
  private armResting = false;
  private lastTipDy = 0;

  private rodYawOffset = 0;
  rodElevation: number = fishingConfig.rod.carryElevation;
  private strikeTimer = 0;
  private swingTimer = 0;
  private rippleIndex = 0;
  private wakeTimer = 0;
  private lastFishX = 0;
  private lastFishZ = 0;
  private hideLineSeconds = 0;
  private crankAngle = 0;
  private holdFishSeconds = 0;
  /** Bend drawn this frame, 0..1. For diagnostics. */
  bend = 0;
  floatTilt = 0;

  constructor(options: AnglerRigOptions) {
    this.options = options;
    const scene = (this.scene = options.scene);
    const rodCfg = fishingConfig.rod;
    const name = options.name;

    options.mannequin.setRodArm(rodCfg.armShoulder, rodCfg.armElbow);

    this.rodPath = new Float32Array(rodCfg.points * 3);
    this.rod = new DynamicTube(`${name}-rod`, scene, rodCfg.points, 6, (ring) => {
      const u = ring / (rodCfg.points - 1);
      return rodCfg.radiusButtM + (rodCfg.radiusTipM - rodCfg.radiusButtM) * u;
    });
    this.rod.mesh.material = this.material('rod', new Color3(0.05, 0.05, 0.06), 0.45);
    if (options.rodLayerMask !== undefined) this.rod.mesh.layerMask = options.rodLayerMask;
    this.rod.mesh.receiveShadows = false;
    this.casters = [this.rod.mesh];

    this.rope = new RopeSolver({ ...fishingConfig.line, segments: options.lineSegments }, options.groundHeight, options.waterLevel);
    const points: Vector3[] = [];
    for (let i = 0; i < this.rope.pointCount; i++) points.push(new Vector3(0, i * 0.01, 0));
    // The line goes through the same exposure, tone mapping and fog as the rest of the scene in
    // every preset (design phase-6-readability 2.2): a material with image processing, not the
    // default colour shader. Its colour is the light around it times a fixed reflectance (setLight).
    const lineMaterial = (this.lineMaterial = new StandardMaterial(`${name}-line`, scene));
    lineMaterial.diffuseColor.set(0, 0, 0);
    lineMaterial.specularColor.set(0, 0, 0);
    lineMaterial.emissiveColor.set(...fishingConfig.look.lineTint);
    this.line = CreateLines(`${name}-line`, { points, updatable: true, material: lineMaterial }, scene);
    this.line.isPickable = false;
    this.line.alwaysSelectAsActiveMesh = true;

    // Float: red stem, yellow tip, white body under the surface. Lit; the paint's fluorescent glow follows the daylight (setLight).
    this.floatRoot = new TransformNode(`${name}-float`, scene);
    const floatCfg = fishingConfig.float;
    const stem = CreateCylinder(`${name}-float-stem`, { diameter: 0.05, height: floatCfg.stemHeightM, tessellation: 10 }, scene);
    stem.position.y = floatCfg.stemHeightM / 2;
    stem.material = this.material('float-stem', new Color3(0.9, 0.1, 0.08), 0.5, new Color3(0.45, 0.04, 0.03));
    const tip = CreateSphere(`${name}-float-tip`, { diameter: floatCfg.tipDiameterM, segments: 8 }, scene);
    tip.position.y = floatCfg.tipCentreM;
    tip.material = this.material('float-tip', new Color3(1, 0.75, 0.1), 0.5, new Color3(0.5, 0.36, 0.03));
    const bodyMesh = CreateCylinder(`${name}-float-body`, { diameter: 0.07, height: 0.14, tessellation: 10 }, scene);
    bodyMesh.position.y = -0.07;
    bodyMesh.material = this.material('float-body', new Color3(0.95, 0.95, 0.95), 0.6);
    for (const mesh of [stem, tip, bodyMesh]) {
      mesh.parent = this.floatRoot;
      mesh.isPickable = false;
    }

    // Night: a glow stick on the tip, a real light source (unlit, fixed brightness), with an additive halo that reads without bloom.
    const night = fishingConfig.night;
    const stickMaterial = this.material('glow-stick', new Color3(...night.stickColor), 1);
    stickMaterial.unlit = true;
    this.glowStick = CreateCylinder(`${name}-glow-stick`, { diameter: night.stickDiameterM, height: night.stickHeightM, tessellation: 8 }, scene);
    this.glowStick.position.y = floatTopM(false) + night.stickHeightM / 2;
    this.glowStick.material = stickMaterial;
    this.haloTexture = haloTexture(scene);
    const haloMaterial = this.material('glow-halo', new Color3(...night.haloColor), 1);
    haloMaterial.unlit = true;
    haloMaterial.albedoTexture = this.haloTexture;
    haloMaterial.useAlphaFromAlbedoTexture = true;
    haloMaterial.transparencyMode = PBRMaterial.PBRMATERIAL_ALPHABLEND;
    haloMaterial.alphaMode = Constants.ALPHA_ADD;
    haloMaterial.disableDepthWrite = true;
    haloMaterial.backFaceCulling = false;
    this.glowHalo = CreatePlane(`${name}-glow-halo`, { size: night.haloSizeM }, scene);
    this.glowHalo.billboardMode = Mesh.BILLBOARDMODE_ALL;
    this.glowHalo.position.y = this.glowStick.position.y;
    this.glowHalo.material = haloMaterial;
    for (const mesh of [this.glowStick, this.glowHalo]) {
      mesh.parent = this.floatRoot;
      mesh.isPickable = false;
      mesh.setEnabled(false);
    }

    // Ripples: one torus, cloned; each fades through its own visibility. Lit like the water's surface it is.
    const rippleMaterial = this.material('ripple', new Color3(0.86, 0.95, 1), 0.35);
    rippleMaterial.transparencyMode = PBRMaterial.PBRMATERIAL_ALPHABLEND;
    rippleMaterial.disableDepthWrite = true;
    const firstRing = CreateTorus(`${name}-ripple-0`, { diameter: 1, thickness: 0.035, tessellation: 28 }, scene);
    for (let i = 0; i < Math.max(1, options.ripples); i++) {
      const mesh = i === 0 ? firstRing : firstRing.clone(`${name}-ripple-${i}`);
      mesh.material = rippleMaterial;
      mesh.isPickable = false;
      mesh.isVisible = false;
      this.ripples.push({ mesh, age: 0, life: 1, size: 1 });
    }

    // The water is opaque, so a hooked fish only shows when it is close in: a dark back (fixed
    // opacity) ringed by broken water that catches the moon (additive, in proportion to the
    // moonlight; nothing by day). Two layers that do not overlap, so neither cancels the other.
    const shadowMaterial = this.material('fish-shadow', new Color3(...night.shadowColor), 1);
    shadowMaterial.unlit = true;
    shadowMaterial.transparencyMode = PBRMaterial.PBRMATERIAL_ALPHABLEND;
    shadowMaterial.disableDepthWrite = true;
    this.fishShadow = CreateDisc(`${name}-fish-shadow`, { radius: 0.5, tessellation: 20 }, scene);
    this.fishShadow.rotation.x = Math.PI / 2;
    this.fishShadow.material = shadowMaterial;
    this.fishShadow.isPickable = false;
    this.fishShadow.isVisible = false;
    const streakMaterial = (this.streakMaterial = this.material('fish-streak', new Color3(0, 0, 0), 1));
    streakMaterial.unlit = true;
    streakMaterial.transparencyMode = PBRMaterial.PBRMATERIAL_ALPHABLEND;
    streakMaterial.alphaMode = Constants.ALPHA_ADD;
    streakMaterial.disableDepthWrite = true;
    streakMaterial.backFaceCulling = false;
    this.fishStreak = CreateDisc(`${name}-fish-streak`, { radius: 0.5, tessellation: 20 }, scene);
    this.fishStreak.rotation.x = Math.PI / 2;
    this.fishStreak.material = streakMaterial;
    this.fishStreak.isPickable = false;
    this.fishStreak.isVisible = false;

    // Reel handle at the hand: a short arm with a knob that turns while the reel gains line.
    this.crank = new TransformNode(`${name}-crank`, scene);
    const crankMaterial = this.material('crank', new Color3(0.55, 0.55, 0.58), 0.35);
    const arm = CreateBox(`${name}-crank-arm`, { width: 0.012, height: 0.07, depth: 0.012 }, scene);
    arm.position.y = 0.035;
    const knob = CreateCylinder(`${name}-crank-knob`, { diameter: 0.022, height: 0.03, tessellation: 8 }, scene);
    knob.rotation.z = Math.PI / 2;
    knob.position.set(0.02, 0.07, 0);
    for (const mesh of [arm, knob]) {
      mesh.parent = this.crank;
      mesh.material = crankMaterial;
      mesh.isPickable = false;
      if (options.rodLayerMask !== undefined) mesh.layerMask = options.rodLayerMask;
    }

    // A landed fish, held up for a few seconds. Unit length along z, scaled per catch.
    this.heldFish = CreateSphere(`${name}-held-fish`, { diameterX: 0.22, diameterY: 0.3, diameterZ: 1, segments: 10 }, scene);
    this.heldFish.material = this.material('held-fish', new Color3(0.55, 0.47, 0.25), 0.4, new Color3(0.08, 0.07, 0.03));
    this.heldFish.isPickable = false;
    this.heldFish.setEnabled(false);

    // Bottom fishing (Phase 6): the sinker, the painted tip, the bell and the splash. Built with the
    // rig (same chunk as the game), so there is no load that could fail or arrive late.
    this.tackle = new BottomTackle({ scene, name, rodLayerMask: options.rodLayerMask, groundHeight: options.groundHeight, waterLevel: options.waterLevel });
  }

  /** Numbers of what is drawn, for the smoke check. Allocates. */
  debug() {
    const p = this.rope.positions;
    const last = (this.rope.pointCount - 1) * 3;
    let sag = 0;
    let minClearance = Number.POSITIVE_INFINITY;
    let finite = true;
    for (let i = 0; i < this.rope.pointCount; i++) {
      const u = i / (this.rope.pointCount - 1);
      const y = p[i * 3 + 1] as number;
      sag = Math.max(sag, (p[1] as number) + ((p[last + 1] as number) - (p[1] as number)) * u - y);
      if (i > 0 && i < this.rope.pointCount - 1) minClearance = Math.min(minClearance, y - this.rope.floorAt(p[i * 3] as number, p[i * 3 + 2] as number));
      if (!Number.isFinite(y)) finite = false;
    }
    return {
      bend: this.bend,
      rodElevation: this.rodElevation,
      /** Direction the rod points on the ground plane (the character's facing plus its turn towards the fish). */
      rodYaw: this.options.player.facing + this.rodYawOffset,
      tip: { ...this.tip },
      lineEnd: { ...this.lineEnd },
      lineSagM: sag,
      lineMinClearanceM: minClearance,
      lineFinite: finite,
      lineVisible: this.line.isEnabled(),
      floatVisible: this.floatRoot.isEnabled(),
      float: { x: this.floatRoot.position.x, y: this.floatRoot.position.y, z: this.floatRoot.position.z, tilt: this.floatTilt },
      ripplesVisible: this.ripples.filter((ripple) => ripple.mesh.isVisible).length,
      fishShadowVisible: this.fishShadow.isVisible,
      fishStreakVisible: this.fishStreak.isVisible,
      crankTurning: this.crankTurning,
      fishHeld: this.heldFish.isEnabled(),
      ropeResets: this.rope.resets,
      bottom: {
        resting: this.resting,
        tipDy: this.lastTipDy,
        tipAtRest: { ...this.tipAtRest },
        restHand: { ...this.restHand },
        loaded: this.tackle !== null,
        ...(this.tackle?.debug() ?? { sinkerVisible: false, paintedTipVisible: false, bellVisible: false, bellAngle: 0, tipGlowOn: false, splashVisible: false }),
      },
    };
  }

  private crankTurning = false;

  /** Shows a landed fish in the hand for `seconds`. */
  holdFish(seconds: number, lengthM: number): void {
    this.holdFishSeconds = seconds;
    const length = Math.min(1.2, Math.max(0.15, lengthM));
    this.heldFish.scaling.set(length, length, length);
  }

  /** Call once per frame, after the character has been posed and placed. */
  update(frame: RigFrame, frameSeconds: number): void {
    const { gear, player, waterLevel } = this.options;
    const rodCfg = fishingConfig.rod;
    const lineCfg = fishingConfig.line;
    const fishing = frame.status === 'fishing';
    const fighting = fishing && frame.phase === FishingPhase.FIGHTING;
    const onWater = fishing && isOnWater(frame.phase);
    const casting = fishing && frame.phase === FishingPhase.CASTING;

    // One-shot moments.
    for (let i = 0; i < frame.cues.length; i++) {
      const cue = frame.cues[i];
      switch (cue) {
        case 'cast-swing':
          this.swingTimer = rodCfg.castSwingSeconds;
          break;
        case 'strike':
          this.strikeTimer = rodCfg.strikeSeconds;
          break;
        case 'landing':
          this.spawnRipple(frame.floatX, frame.floatZ, 1.6, 1.1);
          break;
        case 'sinker-landing':
          this.spawnRipple(frame.floatX, frame.floatZ, 2, 1.2);
          this.spawnRipple(frame.floatX, frame.floatZ, 1.1, 0.8);
          this.tackle?.splashAt(frame.floatX, frame.floatZ);
          break;
        case 'hook-set':
          this.spawnRipple(frame.floatX, frame.floatZ, 2.4, 1.1);
          break;
        case 'thrash':
          this.spawnRipple(frame.fishX, frame.fishZ, 3, 1.2);
          this.spawnRipple(frame.fishX, frame.fishZ, 1.8, 0.8);
          break;
        case 'plip':
        case 'plunge':
        case 'surface':
          // A plip; "bụp", the water boils where the float went down; "lóc", it pops back up.
          for (const [size, life] of ringsFor(cue)) this.spawnRipple(this.floatRoot.position.x, this.floatRoot.position.z, size, life);
          break;
        case 'line-break':
          this.hideLineSeconds = 2.5;
          break;
        default:
          break;
      }
    }
    if (fishing || frame.charging) this.hideLineSeconds = 0;
    this.hideLineSeconds = Math.max(0, this.hideLineSeconds - frameSeconds);

    const bottomCfg = fishingConfig.bottom;
    const bottom = frame.method === 'bottom';
    // Bottom fishing: on WAITING and BITING the rod lies on two rests, its tip bent by tip_dy.
    const resting = onWater && bottom;
    this.resting = resting;
    if (resting !== this.armResting) {
      this.armResting = resting;
      if (resting) this.options.mannequin.setRodArm(bottomCfg.restArmShoulder, bottomCfg.restArmElbow);
      else this.options.mannequin.setRodArm(rodCfg.armShoulder, rodCfg.armElbow);
    }

    // Rod direction: the character's facing, turned towards the fish in a fight.
    this.options.mannequin.gripPosition(this.hand);
    let hand = this.hand;
    const fwdX = Math.sin(player.facing);
    const fwdZ = Math.cos(player.facing);
    if (resting) {
      // The rear rest's fork, to the right of the cast line; the rod lies from there over the front rest.
      const r = this.restHand;
      r.x = player.position.x + fwdX * bottomCfg.rearRestM + fwdZ * bottomCfg.restSideM;
      r.z = player.position.z + fwdZ * bottomCfg.rearRestM - fwdX * bottomCfg.restSideM;
      r.y = Math.max(this.options.groundHeight(r.x, r.z), waterLevel) + bottomCfg.rearRestHeightM;
      hand = r;
    }
    this.bend = fighting ? rodBend(frame.tensionN, gear.rodPowerN) : 0;
    let yawTarget = 0;
    let elevationTarget: number = rodCfg.carryElevation;
    if (fighting) {
      const bearing = Math.atan2(frame.fishX - player.position.x, frame.fishZ - player.position.z);
      yawTarget = Math.min(rodCfg.maxFightYaw, Math.max(-rodCfg.maxFightYaw, angleDelta(player.facing, bearing) * rodCfg.fightYawFollow));
      elevationTarget = rodCfg.fightElevation - rodCfg.fightElevationDrop * this.bend;
    } else if (frame.charging) {
      elevationTarget = rodCfg.waitElevation + (rodCfg.chargeElevation - rodCfg.waitElevation) * frame.castPower;
    } else if (fishing || frame.status === 'cast-pending') {
      elevationTarget = rodCfg.waitElevation;
    }
    this.swingTimer = Math.max(0, this.swingTimer - frameSeconds);
    this.strikeTimer = Math.max(0, this.strikeTimer - frameSeconds);
    // The cast swing whips the rod forward and down, faster than any other move.
    const swinging = this.swingTimer > 0;
    if (swinging) elevationTarget = rodCfg.castElevation;
    const ease = 1 - Math.exp(-(swinging ? rodCfg.easeRate * 3 : rodCfg.easeRate) * frameSeconds);
    this.rodYawOffset += (yawTarget - this.rodYawOffset) * ease;
    this.rodElevation += (elevationTarget - this.rodElevation) * ease;
    if (resting) {
      // Laid on the rests: no easing, the rod lies where they hold it.
      this.rodYawOffset = 0;
      this.rodElevation = bottomCfg.restElevationRad;
    }
    const yaw = player.facing + this.rodYawOffset;
    const elevation = this.rodElevation + rodCfg.strikeFlick * (this.strikeTimer / rodCfg.strikeSeconds);

    // Where the line ends, and how the float sits.
    const end = this.lineEnd;
    let slack: number = lineCfg.slackIdle;
    let taut = 0;
    let floatVisible = true;
    this.floatTilt = 0;
    // Unbent tip first: the cast arc and the idle drop hang from it.
    fillRodPath(this.rodPath, this.tip, hand, yaw, elevation, 0, hand, rodCfg);
    this.tipStraight.x = this.tip.x;
    this.tipStraight.y = this.tip.y;
    this.tipStraight.z = this.tip.z;
    if (fighting) {
      end.x = frame.fishX;
      end.y = waterLevel;
      end.z = frame.fishZ;
      // One way only: the tension the server reported decides how the line is drawn.
      taut = tautness(frame.tensionN, gear.slackTensionN, lineCfg.tautTensionN);
      slack = lineCfg.slackFightLoose + (lineCfg.slackFightTaut - lineCfg.slackFightLoose) * taut;
      floatVisible = false;
    } else if (resting) {
      // The line runs from the tip into the water where the sinker went down, tightened to the bell.
      end.x = frame.floatX;
      end.y = waterLevel;
      end.z = frame.floatZ;
      slack = bottomCfg.lineSlack;
      floatVisible = false;
    } else if (onWater) {
      // dx is across the line of sight from the angler to the float; positive is to the angler's right.
      const sightX = frame.floatX - player.position.x;
      const sightZ = frame.floatZ - player.position.z;
      const sight = Math.hypot(sightX, sightZ) || 1;
      const rightX = sightZ / sight;
      const rightZ = -sightX / sight;
      end.x = frame.floatX + rightX * frame.floatPose.dx;
      end.y = waterLevel + frame.floatPose.dy;
      end.z = frame.floatZ + rightZ * frame.floatPose.dx;
      this.floatTilt = frame.floatPose.tilt * fishingConfig.float.maxTiltRad;
      // Lean sideways as the angler sees it, towards where the float is being pulled.
      const lean = frame.floatPose.dx < 0 ? 1 : -1;
      this.floatRoot.rotation.set((sightX / sight) * this.floatTilt * lean, 0, (sightZ / sight) * this.floatTilt * lean);
      slack = lineCfg.slackWaiting;
    } else if (casting) {
      const u = frame.castProgress;
      end.x = this.tip.x + (frame.floatX - this.tip.x) * u;
      end.z = this.tip.z + (frame.floatZ - this.tip.z) * u;
      end.y = this.tip.y + (waterLevel - this.tip.y) * u + lineCfg.castArcM * 4 * u * (1 - u);
      slack = lineCfg.slackCasting;
    } else {
      // Not fishing: a short length of line hangs from the tip with the float on it.
      end.x = this.tip.x + Math.sin(yaw) * 0.05;
      end.z = this.tip.z + Math.cos(yaw) * 0.05;
      end.y = this.tip.y - lineCfg.idleDropM;
    }
    if (!onWater) this.floatRoot.rotation.set(0, 0, 0);
    // The end of the line never goes under the ground, wherever the server puts it.
    const floor = this.rope.floorAt(end.x, end.z);
    if (!onWater && !fighting && end.y < floor + 0.05) end.y = floor + 0.05;

    // Rod: bent towards the line by tension over rod power; on the rests, its tip moved by tip_dy.
    const tipDy = resting && Number.isFinite(frame.tipDy) ? frame.tipDy : 0;
    if (resting) {
      this.tipAtRest.x = this.tip.x;
      this.tipAtRest.y = this.tip.y;
      this.tipAtRest.z = this.tip.z;
    }
    fillRodPath(this.rodPath, this.tip, hand, yaw, elevation, this.bend, end, rodCfg, tipDy);
    this.rod.update(this.rodPath, Math.cos(yaw), -Math.sin(yaw));
    this.rod.mesh.setEnabled(true);
    this.crank.setEnabled(true);

    // Reel handle: turns only while the server reports line coming in.
    this.crankTurning = reelTurning(frame);
    if (this.crankTurning) this.crankAngle = (this.crankAngle + frameSeconds * Math.min(30, 6 + frame.reelSpeedMs * 10)) % (Math.PI * 2);
    this.crank.position.set(hand.x, hand.y - 0.05, hand.z);
    this.crank.rotation.set(this.crankAngle, yaw, 0);

    // Line.
    const lineShown = this.hideLineSeconds === 0;
    this.line.setEnabled(lineShown);
    this.rope.update(frameSeconds, this.tip, end, slack, taut);
    if (lineShown) this.line.updateVerticesData(VertexBuffer.PositionKind, this.rope.positions, false, false);

    // Float, or the sinker in its place while it hangs from the rod or flies (under water once it lands).
    if (bottom) floatVisible = false;
    this.floatRoot.setEnabled(floatVisible && lineShown);
    this.floatRoot.position.set(end.x, end.y, end.z);
    // The halo is a light in the air: when the stick is dragged under (a plunge), it goes with it.
    this.glowHalo.isVisible = haloVisible(end.y, waterLevel);
    const sinkerShown = bottom && lineShown && !fighting && !resting;
    this.lastTipDy = tipDy;
    this.tackle?.update({
      resting,
      painted: bottom && this.rod.mesh.isEnabled(),
      sinkerAt: sinkerShown ? end : null,
      tipDy,
      yaw,
      rodPath: this.rodPath,
      restHand: this.restHand,
      night: this.nightGlowing,
      frameSeconds,
    });

    // A landed fish in the hand, hanging nose up beside the rod.
    this.holdFishSeconds = Math.max(0, this.holdFishSeconds - frameSeconds);
    const holding = this.holdFishSeconds > 0;
    if (holding !== this.heldFish.isEnabled()) this.heldFish.setEnabled(holding);
    if (holding) {
      const length = this.heldFish.scaling.z;
      this.heldFish.position.set(hand.x, hand.y - length * 0.35, hand.z);
      this.heldFish.rotation.set(-Math.PI / 2, yaw, 0);
    }

    // Fish shadow near the bank, and a wake where the line enters the water.
    const fx = fishingConfig.effects;
    if (fighting) {
      const distance = Math.hypot(frame.fishX - player.position.x, frame.fishZ - player.position.z);
      const near = Math.min(1, Math.max(0, (fx.shadowFromM - distance) / fx.shadowFadeM));
      // One of the two layers (setLight chose): the dark patch or the glinting one.
      this.fishShadow.isVisible = near > 0 && !this.streakLit;
      this.fishShadow.visibility = near * fx.shadowMaxAlpha;
      this.fishShadow.position.set(frame.fishX, waterLevel + 0.015, frame.fishZ);
      const moveX = frame.fishX - this.lastFishX;
      const moveZ = frame.fishZ - this.lastFishZ;
      const speed = frameSeconds > 0 ? Math.min(6, Math.hypot(moveX, moveZ) / frameSeconds) : 0;
      if (speed > 0.05) this.fishShadow.rotation.y = Math.atan2(moveX, moveZ);
      this.fishShadow.scaling.set(0.4, 1, 1);
      // The broken-water ring: the same place and shape, flat on the water.
      const streak = this.fishStreak;
      streak.isVisible = near > 0 && this.streakLit;
      streak.visibility = near * fishingConfig.night.streakMaxAlpha;
      streak.position.set(frame.fishX, waterLevel + 0.014, frame.fishZ);
      streak.rotation.y = this.fishShadow.rotation.y;
      streak.scaling.set(0.4, 1, 1);
      this.wakeTimer -= frameSeconds * (0.6 + speed + frame.slipSpeedMs);
      if (this.wakeTimer <= 0) {
        this.wakeTimer = fx.wakeIntervalSeconds;
        this.spawnRipple(frame.fishX, frame.fishZ, 0.5 + Math.min(speed, 3) * 0.4, 0.9);
      }
    } else {
      this.fishShadow.isVisible = false;
      this.fishStreak.isVisible = false;
      this.wakeTimer = 0;
    }
    this.lastFishX = frame.fishX;
    this.lastFishZ = frame.fishZ;
    this.updateRipples(frameSeconds);
  }

  /** True while the broken water round a hooked fish glints brighter than the calm water mirrors the sky (setLight). */
  private streakLit = false;

  /**
   * The light this frame (design phase-6-readability.md section 2). Nothing here changes with the
   * hour or the weather by itself: the glow stick (a real light, fixed brightness) is on at night;
   * the float's fluorescent paint glows in proportion to daylight; the line is drawn with the light
   * around it times one reflectance (chosen once against the clear-midday bite, see fishingConfig);
   * the hooked fish shows as one of two layers. The rings and the float's body are lit by the
   * scene's lights and need nothing here.
   */
  setLight(light: RigLight): void {
    const w = Math.min(1, Math.max(0, light.night));
    const cfg = fishingConfig.night;
    const look = fishingConfig.look;
    const glowing = w > cfg.glowFrom;
    this.nightGlowing = glowing;
    if (this.glowStick.isEnabled() !== glowing) {
      this.glowStick.setEnabled(glowing);
      this.glowHalo.setEnabled(glowing);
    }
    this.glowHalo.visibility = cfg.haloAlpha;
    // Fluorescence needs daylight (its ultraviolet): in proportion to it, none under the moon.
    const glow = (1 - w) * Math.min(1, Math.max(0, light.illuminance / look.fluorescenceFullAt));
    for (const { material, base } of this.emissives) material.emissiveColor.set(base.r * glow, base.g * glow, base.b * glow);
    this.tackle?.setGlow(glow);
    const sky = light.skyLight;
    const k = look.lineReflectance;
    this.lineMaterial.emissiveColor.set(look.lineTint[0] * k * sky[0], look.lineTint[1] * k * sky[1], look.lineTint[2] * k * sky[2]);
    // The hooked fish breaks the surface (design 2.4): its facets glint with the direct light (sun or
    // moon), while the calm water around mirrors the sky. Whichever is brighter decides the layer:
    // glints brighter than the mirrored sky show as a light patch (additive, in proportion to the
    // direct light), otherwise the broken mirror shows as a dark patch (fixed opacity).
    // Glints are mirror images of the sun or moon disc, so only the share of the direct light that comes
    // through the deck as a beam can make them. The key light under cloud stands for the light the deck
    // lets through, not a beam (overcast noon keeps about 0.2 of the clear key: without this the glints
    // won under every cloudy and rainy day, a +5 sRGB code patch that High's lighter rainy water hid,
    // contrast run 2026-12-08). `assumed`: the beam falls linearly with cover.
    const key = light.keyLight;
    const beam = 1 - Math.min(1, Math.max(0, light.weather.cover));
    const glint = beam * cfg.glintShare * (0.2126 * key[0] + 0.7152 * key[1] + 0.0722 * key[2]);
    this.streakLit = fishLayerIsBright(glint, cfg.waterReflectance * light.skyRadiance);
    this.streakMaterial.albedoColor.set(cfg.glintShare * key[0], cfg.glintShare * key[1], cfg.glintShare * key[2]);
  }

  /** Which layer of the hooked fish is drawn: 'bright' (glints) or 'dark'. For tests and diagnostics. */
  get fishLayer(): 'bright' | 'dark' {
    return this.streakLit ? 'bright' : 'dark';
  }

  /** Emissive luminance of the float's fluorescent paint (stem), for tests. */
  get fluorescence(): number {
    const first = this.emissives[0];
    return first ? first.material.emissiveColor.r : 0;
  }

  /** Whether the glow stick is on. */
  get glowStickOn(): boolean {
    return this.glowStick.isEnabled();
  }

  /** Hides rod, line and float until the next update (another player whose position is not known). */
  hide(): void {
    this.reset();
    this.rod.mesh.setEnabled(false);
    this.crank.setEnabled(false);
    this.line.setEnabled(false);
    this.floatRoot.setEnabled(false);
    this.tackle?.hide();
  }

  /** Back to "not fishing" at once: the game stopped or the connection is gone. */
  reset(): void {
    for (const ripple of this.ripples) ripple.mesh.isVisible = false;
    this.fishShadow.isVisible = false;
    this.fishStreak.isVisible = false;
    this.hideLineSeconds = 0;
    this.strikeTimer = this.swingTimer = 0;
    this.holdFishSeconds = 0;
    this.heldFish.setEnabled(false);
    this.tackle?.reset();
  }

  dispose(): void {
    this.rod.mesh.dispose();
    this.line.dispose();
    this.floatRoot.dispose(false, false);
    this.crank.dispose(false, false);
    this.heldFish.dispose();
    for (const ripple of this.ripples) ripple.mesh.dispose();
    this.ripples.length = 0;
    this.fishShadow.dispose();
    this.fishStreak.dispose();
    this.tackle?.dispose();
    this.tackle = null;
    this.lineMaterial.dispose();
    this.haloTexture.dispose();
    for (const material of this.materials) material.dispose();
    this.materials.length = 0;
    this.casters.length = 0;
  }

  private spawnRipple(x: number, z: number, size: number, life: number): void {
    const ripple = this.ripples[this.rippleIndex];
    if (!ripple || !Number.isFinite(x) || !Number.isFinite(z)) return;
    this.rippleIndex = (this.rippleIndex + 1) % this.ripples.length;
    ripple.mesh.position.set(x, this.options.waterLevel + 0.02, z);
    ripple.age = 0;
    ripple.life = life;
    ripple.size = size;
    ripple.mesh.scaling.set(0.15, 1, 0.15);
    ripple.mesh.visibility = 0.75;
    ripple.mesh.isVisible = true;
  }

  private updateRipples(frameSeconds: number): void {
    for (let i = 0; i < this.ripples.length; i++) {
      const ripple = this.ripples[i];
      if (!ripple || !ripple.mesh.isVisible) continue;
      ripple.age += frameSeconds;
      const u = ripple.age / ripple.life;
      if (u >= 1) {
        ripple.mesh.isVisible = false;
        continue;
      }
      const scale = 0.15 + ripple.size * u;
      ripple.mesh.scaling.set(scale, 1, scale);
      ripple.mesh.visibility = 0.75 * (1 - u);
    }
  }

  private material(name: string, color: Color3, roughness: number, emissive?: Color3): PBRMaterial {
    const material = new PBRMaterial(`${this.options.name}-${name}`, this.scene);
    material.albedoColor = color;
    material.metallic = 0;
    material.roughness = roughness;
    if (emissive) {
      material.emissiveColor = emissive;
      // Only the painted stem and tip are fluorescent; the white plastic body is not.
      if (name === 'float-stem' || name === 'float-tip') this.emissives.push({ material, base: emissive.clone() });
    }
    this.materials.push(material);
    return material;
  }
}

/** Bright layer (glints of the direct light) when they outshine the calm water's mirrored sky. */
export function fishLayerIsBright(glintLuminance: number, mirroredSkyLuminance: number): boolean {
  return glintLuminance > mirroredSkyLuminance;
}

/** A soft round spot, white with alpha falling off from the centre: the glow stick's halo. */
function haloTexture(scene: Scene): RawTexture {
  const size = 32;
  const data = new Uint8Array(size * size * 4);
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const dx = (x + 0.5) / size - 0.5;
      const dy = (y + 0.5) / size - 0.5;
      const r = Math.min(1, Math.hypot(dx, dy) * 2);
      const a = Math.pow(1 - r, 2.2);
      const i = (y * size + x) * 4;
      data[i] = data[i + 1] = data[i + 2] = 255;
      data[i + 3] = Math.round(255 * a);
    }
  }
  const texture = RawTexture.CreateRGBATexture(data, size, size, scene, false, false, Texture.BILINEAR_SAMPLINGMODE);
  texture.name = 'glow-halo';
  texture.hasAlpha = true;
  return texture;
}

