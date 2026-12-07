import { StandardMaterial } from '@babylonjs/core/Materials/standardMaterial';
import { DynamicTexture } from '@babylonjs/core/Materials/Textures/dynamicTexture';
import { Color3 } from '@babylonjs/core/Maths/math.color';
import { CreatePlane } from '@babylonjs/core/Meshes/Builders/planeBuilder';
import type { Mesh } from '@babylonjs/core/Meshes/mesh';
import { TransformNode } from '@babylonjs/core/Meshes/transformNode';
import type { Scene } from '@babylonjs/core/scene';
import { AnglerRig } from '../fishing/anglerRig';
import { Mannequin } from '../player/mannequin';
import { playerConfig } from '../player/playerConfig';
import { approach, computePose, restPose } from '../player/walkCycle';
import { nameplateAlpha, remoteConfig } from './remoteConfig';
import type { LandedShow } from './remoteActivity';
import type { RigFrame } from './remoteFishing';
import type { RemotePose } from './snapshotBuffer';

/** A line of text on a plane that always faces the camera. The texture is redrawn only when the text changes. */
class Billboard {
  readonly mesh: Mesh;
  private readonly texture: DynamicTexture;
  private readonly material: StandardMaterial;
  private text = '';
  private readonly heightM: number;

  constructor(scene: Scene, name: string, heightM: number, private readonly color: string) {
    this.heightM = heightM;
    const px = remoteConfig.nameplate.textureHeightPx;
    this.texture = new DynamicTexture(`${name}-text`, { width: px * 8, height: px }, scene, true);
    this.texture.hasAlpha = true;
    this.material = new StandardMaterial(`${name}-material`, scene);
    this.material.diffuseTexture = this.texture;
    this.material.emissiveColor = new Color3(1, 1, 1);
    this.material.disableLighting = true;
    this.material.useAlphaFromDiffuseTexture = true;
    this.material.backFaceCulling = false;
    this.mesh = CreatePlane(name, { width: 1, height: 1 }, scene);
    this.mesh.material = this.material;
    this.mesh.isPickable = false;
    this.mesh.billboardMode = TransformNode.BILLBOARDMODE_ALL;
    this.mesh.setEnabled(false);
  }

  setText(text: string): void {
    if (text === this.text) return;
    this.text = text;
    const px = remoteConfig.nameplate.textureHeightPx;
    const ctx = this.texture.getContext() as CanvasRenderingContext2D;
    const font = `600 ${Math.round(px * 0.62)}px system-ui, sans-serif`;
    ctx.font = font;
    const textWidth = Math.ceil(ctx.measureText(text).width) + px * 0.6;
    const size = this.texture.getSize();
    const width = Math.min(size.width, Math.max(px, textWidth));
    ctx.clearRect(0, 0, size.width, size.height);
    ctx.fillStyle = 'rgba(10, 18, 22, 0.55)';
    ctx.fillRect((size.width - width) / 2, 0, width, size.height);
    ctx.font = font;
    ctx.fillStyle = this.color;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    ctx.fillText(text, size.width / 2, size.height / 2, size.width - px * 0.3);
    this.texture.update();
    // The plane is as wide as the whole texture; the text sits in its middle.
    this.mesh.scaling.set((size.width / size.height) * this.heightM, this.heightM, 1);
  }

  dispose(): void {
    this.mesh.dispose();
    this.material.dispose();
    this.texture.dispose();
  }
}

export interface RemotePlayerViewOptions {
  scene: Scene;
  playerId: number;
  gear: { rodPowerN: number; slackTensionN: number };
  groundHeight: (x: number, z: number) => number;
  waterLevel: number;
}

/**
 * Another player as drawn: a mannequin walking where the server says they are, a name
 * over their head (faded while they are away), their rod, line and float (AnglerRig),
 * and for a few seconds after they land a fish, the fish in their hand and a line saying
 * what it was. No inset, no gauge, no fight sound: those belong to the angler alone.
 */
export class RemotePlayerView {
  readonly mannequin: Mannequin;
  readonly rig: AnglerRig;
  readonly position = { x: 0, y: 0, z: 0 };

  private readonly options: RemotePlayerViewOptions;
  private readonly nameplate: Billboard;
  private readonly catchLine: Billboard;
  private readonly pose = restPose();
  private yaw = 0;
  private phase = 0;
  private moveBlend = 0;
  private runBlend = 0;
  private clock = 0;
  private speed = 0;
  private placed = false;
  private visible = false;
  private away = false;
  private shownLanded: LandedShow | null = null;

  constructor(options: RemotePlayerViewOptions) {
    this.options = options;
    const scene = options.scene;
    const name = `remote-${options.playerId}`;
    this.mannequin = new Mannequin(scene);
    // eslint-disable-next-line @typescript-eslint/no-this-alias -- the rig reads the drawn facing through this getter every frame
    const view = this;
    this.rig = new AnglerRig({
      scene,
      name,
      mannequin: this.mannequin,
      player: {
        position: this.position,
        get facing() {
          return view.yaw;
        },
      },
      gear: options.gear,
      groundHeight: options.groundHeight,
      waterLevel: options.waterLevel,
      lineSegments: remoteConfig.lineSegments,
      ripples: remoteConfig.ripples,
    });
    this.nameplate = new Billboard(scene, `${name}-name`, remoteConfig.nameplate.planeHeightM, '#ffffff');
    this.catchLine = new Billboard(scene, `${name}-catch`, remoteConfig.nameplate.catchPlaneHeightM, '#ffe28a');
    this.setVisible(false);
  }

  setName(name: string): void {
    this.nameplate.setText(name || '…');
  }

  /**
   * @param pose     where the server says the player is, at the delayed tick, or null when nothing is known yet
   * @param fishing  their rod and line for this frame
   * @param landed   the fish they just landed, while it is shown
   */
  update(pose: RemotePose | null, fishing: RigFrame, landed: LandedShow | undefined, frameSeconds: number): void {
    if (!pose) {
      this.setVisible(false);
      return;
    }
    this.setVisible(true);
    const cfg = playerConfig.mannequin;
    const groundY = this.options.groundHeight(pose.x, pose.z);
    // Speed from how far the drawn position moved: the walk matches the ground covered.
    const moved = this.placed ? Math.hypot(pose.x - this.position.x, pose.z - this.position.z) : 0;
    const measured = frameSeconds > 0 ? Math.min(12, moved / frameSeconds) : 0;
    this.speed = approach(this.speed, measured, remoteConfig.speedSmoothing, frameSeconds);
    if (!this.placed) this.yaw = pose.yaw;
    this.placed = true;
    this.yaw = pose.yaw;
    this.position.x = pose.x;
    this.position.y = groundY;
    this.position.z = pose.z;
    const moving = pose.moving && this.speed > remoteConfig.walkFromMs;
    this.clock += frameSeconds;
    this.moveBlend = approach(this.moveBlend, moving ? 1 : 0, cfg.blendRate, frameSeconds);
    this.runBlend = approach(this.runBlend, moving && pose.running ? 1 : 0, cfg.blendRate, frameSeconds);
    const stride = cfg.walkStrideM + (cfg.runStrideM - cfg.walkStrideM) * this.runBlend;
    this.phase = (this.phase + (this.speed * frameSeconds * Math.PI * 2) / stride) % (Math.PI * 2);
    this.mannequin.setPose(computePose(this.pose, this.phase, this.moveBlend, this.runBlend, this.clock));
    this.mannequin.setTransform(pose.x, groundY, pose.z, this.yaw);

    if (pose.away !== this.away) {
      this.away = pose.away;
      this.nameplate.mesh.visibility = nameplateAlpha(pose.away);
      for (const mesh of this.mannequin.meshes) mesh.visibility = pose.away ? 0.55 : 1;
    }
    this.nameplate.mesh.position.set(pose.x, groundY + remoteConfig.nameplate.heightM, pose.z);

    if (landed !== this.shownLanded) {
      this.shownLanded = landed ?? null;
      if (landed) {
        this.catchLine.setText(landed.text);
        this.rig.holdFish(remoteConfig.landedShowSeconds - landed.ageSeconds, remoteConfig.fishLengthPerCbrtGram * Math.cbrt(Math.max(0, landed.weightG)));
      }
      this.catchLine.mesh.setEnabled(landed !== undefined);
    }
    if (landed) this.catchLine.mesh.position.set(pose.x, groundY + remoteConfig.nameplate.catchHeightM, pose.z);

    this.rig.update(fishing, frameSeconds);
  }

  dispose(): void {
    this.rig.dispose();
    this.nameplate.dispose();
    this.catchLine.dispose();
    this.mannequin.dispose();
  }

  private setVisible(visible: boolean): void {
    if (visible === this.visible) return;
    this.visible = visible;
    this.mannequin.root.setEnabled(visible);
    this.nameplate.mesh.setEnabled(visible);
    if (!visible) {
      this.catchLine.mesh.setEnabled(false);
      this.shownLanded = null;
      this.rig.hide();
    }
  }
}
