import type { Scene } from '@babylonjs/core/scene';
import { Mannequin } from './mannequin';
import { playerConfig } from './playerConfig';
import type { RenderedPlayer } from './playerSimulation';
import { angleDelta, approach, computePose, restPose } from './walkCycle';

export interface PlayerViewOptions {
  /** Where to draw the character, written by PlayerSimulation. */
  rendered: RenderedPlayer;
  groundHeight: (x: number, z: number) => number;
  /** Shown until the first join gives the character a real position. */
  preview: { x: number; z: number; yaw: number };
}

/**
 * Draws the local player: puts the mannequin on the ground at the rendered position,
 * turns it smoothly towards its facing, and drives the walk cycle from the ground
 * speed of the simulation, so the feet match the distance covered.
 */
export class PlayerView {
  readonly mannequin: Mannequin;
  /** World position of the character's feet this frame; the camera follows it. */
  readonly position = { x: 0, y: 0, z: 0 };

  private readonly options: PlayerViewOptions;
  private readonly pose = restPose();
  private yaw: number;
  private phase = 0;
  private moveBlend = 0;
  private runBlend = 0;
  private clock = 0;
  private hadPosition = false;

  constructor(scene: Scene, options: PlayerViewOptions) {
    this.options = options;
    this.mannequin = new Mannequin(scene);
    this.yaw = options.preview.yaw;
    this.update(0);
  }

  update(frameSeconds: number): void {
    const { rendered, preview, groundHeight } = this.options;
    const cfg = playerConfig.mannequin;
    const source = rendered.hasPosition ? rendered : preview;
    if (rendered.hasPosition && !this.hadPosition) {
      // First real position: face the spawn direction at once instead of turning into it.
      this.yaw = rendered.yaw;
      this.hadPosition = true;
    }
    const speed = rendered.hasPosition ? rendered.speedMs : 0;
    const moving = speed > 0.05;

    this.clock += frameSeconds;
    this.yaw += angleDelta(this.yaw, source.yaw) * (1 - Math.exp(-playerConfig.turnRate * frameSeconds));
    this.moveBlend = approach(this.moveBlend, moving ? 1 : 0, cfg.blendRate, frameSeconds);
    this.runBlend = approach(this.runBlend, moving && rendered.running ? 1 : 0, cfg.blendRate, frameSeconds);
    const stride = cfg.walkStrideM + (cfg.runStrideM - cfg.walkStrideM) * this.runBlend;
    this.phase = (this.phase + (speed * frameSeconds * Math.PI * 2) / stride) % (Math.PI * 2);

    const position = this.position;
    position.x = source.x;
    position.z = source.z;
    position.y = groundHeight(source.x, source.z);
    this.mannequin.setPose(computePose(this.pose, this.phase, this.moveBlend, this.runBlend, this.clock));
    this.mannequin.setTransform(position.x, position.y, position.z, this.yaw);
  }

  /** The way the character is drawn facing this frame (it turns smoothly towards its target). */
  get facing(): number {
    return this.yaw;
  }

  dispose(): void {
    this.mannequin.dispose();
  }
}
