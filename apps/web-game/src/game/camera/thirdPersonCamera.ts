import { TargetCamera } from '@babylonjs/core/Cameras/targetCamera';
import { Matrix, Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { Scene } from '@babylonjs/core/scene';
import { cameraConfig } from './cameraConfig';
import { fishingConfig } from '../fishing/fishingConfig';
import { angleDelta } from '../player/walkCycle';
import { applyDrag, applyZoom, boomPosition, clearBoomDistance, createOrbit, fightFraming, type FightFraming, type OrbitState } from './orbit';

/** The part of the canvas the camera listens to. */
export interface PointerSurface {
  addEventListener(type: string, listener: (event: Event) => void, options?: AddEventListenerOptions): void;
  removeEventListener(type: string, listener: (event: Event) => void): void;
  setPointerCapture?(pointerId: number): void;
  releasePointerCapture?(pointerId: number): void;
}

/**
 * Third-person camera: follows the character, orbits with a mouse drag, zooms with
 * the wheel. No pointer lock. The boom is shortened when ground would be in the way,
 * and the camera never goes below the terrain or the water surface.
 *
 * A drag only starts to orbit once the pointer has moved further than the press
 * threshold of the fishing input, so a press that casts or strikes does not also
 * nudge the camera.
 *
 * Fight mode (setFight): the camera turns to keep the character, the rod and the fish
 * in frame, pulls back with the fish's distance, and shakes as the line nears its
 * breaking point. The left button reels then, so only other buttons orbit, and the
 * wheel belongs to the drag knob.
 */
export class ThirdPersonCamera {
  readonly camera: TargetCamera;
  readonly orbit: OrbitState = createOrbit();
  /** True once the player has turned or zoomed the camera. */
  hasLooked = false;
  /** False while the left button means "reel": a left drag then does not orbit. */
  leftDragOrbits = true;
  /** False while the wheel turns the drag knob instead of zooming. */
  wheelZooms = true;

  private readonly target = new Vector3();
  private readonly position = new Vector3();
  private boom: number = cameraConfig.initialDistanceM;
  private zoom: number = cameraConfig.initialDistanceM;
  private dragging: number | null = null;
  private lastX = 0;
  private lastY = 0;
  private downX = 0;
  private downY = 0;
  /** The current drag has passed the press threshold and is turning the camera. */
  private orbiting = false;
  private fightActive = false;
  private fishX = 0;
  private fishZ = 0;
  private strain = 0;
  /** 0 normal framing .. 1 fight framing. */
  private fightBlend = 0;
  /** What the player added to the fight camera's direction by dragging. */
  private fightYawOffset = 0;
  private readonly framing: FightFraming = { yaw: 0, shiftX: 0, shiftZ: 0, distance: 0 };

  /**
   * @param surfaceAt height the camera must stay above: the higher of ground and water
   */
  constructor(
    scene: Scene,
    private readonly surface: PointerSurface,
    private readonly surfaceAt: (x: number, z: number) => number,
  ) {
    this.camera = new TargetCamera('thirdPerson', new Vector3(0, 5, -10), scene);
    this.camera.fov = cameraConfig.fovRadians;
    this.camera.minZ = cameraConfig.nearM;
    this.camera.maxZ = cameraConfig.farM;
    scene.activeCamera = this.camera;

    surface.addEventListener('pointerdown', this.onPointerDown);
    surface.addEventListener('pointermove', this.onPointerMove);
    surface.addEventListener('pointerup', this.onPointerUp);
    surface.addEventListener('pointercancel', this.onPointerUp);
    surface.addEventListener('wheel', this.onWheel, { passive: false });
    surface.addEventListener('contextmenu', this.onContextMenu);
  }

  /** Puts the camera behind a character facing `yaw`, at the default tilt and distance. */
  snapBehind(yaw: number): void {
    Object.assign(this.orbit, createOrbit(yaw));
    this.boom = this.zoom = this.orbit.distance;
  }

  /**
   * Frames a fight: call every frame while a fish is hooked, with where the line
   * enters the water and tension over breaking strength. Display values only.
   */
  setFight(fishX: number, fishZ: number, strain: number): void {
    if (!Number.isFinite(fishX) || !Number.isFinite(fishZ)) return;
    this.fightActive = true;
    this.fishX = fishX;
    this.fishZ = fishZ;
    this.strain = Number.isFinite(strain) ? strain : 0;
  }

  /** Back to the normal follow camera. The view stays where the fight left it. */
  clearFight(): void {
    this.fightActive = false;
    this.fightYawOffset = 0;
    this.strain = 0;
  }

  /** Call once per frame with the character's feet position. */
  update(frameSeconds: number, x: number, y: number, z: number): void {
    const { orbit, target, position } = this;
    const fight = fishingConfig.fightCamera;
    const blendTo = this.fightActive ? 1 : 0;
    this.fightBlend = blendTo + (this.fightBlend - blendTo) * Math.exp(-fight.blendRate * frameSeconds);
    if (Math.abs(this.fightBlend - blendTo) < 1e-3) this.fightBlend = blendTo;
    const blend = this.fightBlend;
    let wanted = orbit.distance;
    let pitch = orbit.pitch;
    target.set(x, y + cameraConfig.targetHeightM, z);
    if (blend > 0) {
      const framing = fightFraming(this.framing, x, z, this.fishX, this.fishZ, fight);
      if (this.fightActive && Number.isFinite(framing.yaw)) {
        // Turning the orbit itself: when the fight ends the camera simply stays where it is.
        orbit.yaw += angleDelta(orbit.yaw, framing.yaw + this.fightYawOffset) * (1 - Math.exp(-fight.turnRate * frameSeconds));
        if (orbit.yaw > Math.PI) orbit.yaw -= Math.PI * 2;
        else if (orbit.yaw < -Math.PI) orbit.yaw += Math.PI * 2;
      }
      target.x += framing.shiftX * blend;
      target.z += framing.shiftZ * blend;
      wanted += (Math.max(orbit.distance, framing.distance) - orbit.distance) * blend;
      pitch = Math.max(pitch, fight.minPitch * blend);
    }
    this.zoom += (wanted - this.zoom) * (1 - Math.exp(-cameraConfig.zoomRate * frameSeconds));
    const clear = clearBoomDistance(target, orbit.yaw, pitch, this.zoom, this.surfaceAt);
    // Pull in at once when something is in the way; ease back out afterwards.
    this.boom = clear < this.boom ? clear : this.boom + (clear - this.boom) * (1 - Math.exp(-cameraConfig.boomRelaxRate * frameSeconds));
    boomPosition(position, target, orbit.yaw, pitch, this.boom);
    // The line is about to break: the picture trembles, more the closer it gets.
    const shake = this.fightActive ? Math.min(1, Math.max(0, this.strain - fight.shakeFromStrain)) * fight.shakeM : 0;
    if (shake > 0) {
      position.x += (Math.random() - 0.5) * shake;
      position.y += (Math.random() - 0.5) * shake;
      position.z += (Math.random() - 0.5) * shake;
    }
    // Last resort for the minimum boom length on steep ground.
    position.y = Math.max(position.y, this.surfaceAt(position.x, position.z) + cameraConfig.clearanceM);
    this.camera.position.copyFrom(position);
    this.camera.setTarget(target);
  }

  /**
   * Where a world position appears on the canvas, in CSS pixels from its top-left
   * corner. For diagnostics; allocates.
   */
  projectToCanvas(x: number, y: number, z: number): { x: number; y: number } {
    const scene = this.camera.getScene();
    const engine = scene.getEngine();
    const viewport = this.camera.viewport.toGlobal(engine.getRenderWidth(), engine.getRenderHeight());
    // This camera's own matrices: the scene's are those of whichever camera rendered last (the float inset).
    const transform = this.camera.getViewMatrix().multiply(this.camera.getProjectionMatrix());
    const projected = Vector3.Project(new Vector3(x, y, z), Matrix.IdentityReadOnly, transform, viewport);
    const scale = engine.getHardwareScalingLevel();
    return { x: projected.x * scale, y: projected.y * scale };
  }

  dispose(): void {
    const { surface } = this;
    surface.removeEventListener('pointerdown', this.onPointerDown);
    surface.removeEventListener('pointermove', this.onPointerMove);
    surface.removeEventListener('pointerup', this.onPointerUp);
    surface.removeEventListener('pointercancel', this.onPointerUp);
    surface.removeEventListener('wheel', this.onWheel);
    surface.removeEventListener('contextmenu', this.onContextMenu);
    this.camera.dispose();
  }

  private readonly onPointerDown = (raw: Event): void => {
    const event = raw as PointerEvent;
    if (this.dragging !== null) return;
    // Capture in every case, so the release reaches the page even outside the canvas.
    try {
      this.surface.setPointerCapture?.(event.pointerId);
    } catch {
      // A synthetic or already released pointer cannot be captured; dragging inside the canvas still works.
    }
    if (event.button === 0 && !this.leftDragOrbits) return;
    this.dragging = event.pointerId;
    this.orbiting = false;
    this.lastX = this.downX = event.clientX;
    this.lastY = this.downY = event.clientY;
  };

  private readonly onPointerMove = (raw: Event): void => {
    const event = raw as PointerEvent;
    if (event.pointerId !== this.dragging) return;
    if (!this.orbiting) {
      // Still a press, as far as the fishing input is concerned (same threshold, same measure).
      if (Math.hypot(event.clientX - this.downX, event.clientY - this.downY) <= fishingConfig.input.dragThresholdPx) return;
      this.orbiting = true;
      this.lastX = event.clientX;
      this.lastY = event.clientY;
      this.hasLooked = true;
      return;
    }
    const dx = event.clientX - this.lastX;
    const dy = event.clientY - this.lastY;
    if (this.fightActive) {
      // The fight camera steers the yaw; a drag moves the player's offset from it.
      this.fightYawOffset = Math.min(1.4, Math.max(-1.4, this.fightYawOffset + dx * cameraConfig.dragSensitivity));
      applyDrag(this.orbit, 0, dy);
    } else {
      applyDrag(this.orbit, dx, dy);
    }
    this.lastX = event.clientX;
    this.lastY = event.clientY;
  };

  private readonly onPointerUp = (raw: Event): void => {
    const event = raw as PointerEvent;
    try {
      this.surface.releasePointerCapture?.(event.pointerId);
    } catch {
      // The pointer was not captured, or is already gone.
    }
    if (event.pointerId !== this.dragging) return;
    this.dragging = null;
    this.orbiting = false;
  };

  private readonly onWheel = (event: Event): void => {
    event.preventDefault();
    if (!this.wheelZooms) return;
    applyZoom(this.orbit, (event as WheelEvent).deltaY);
    this.hasLooked = true;
  };

  private readonly onContextMenu = (event: Event): void => {
    // Dragging with the right button must not open the browser menu.
    event.preventDefault();
  };
}
