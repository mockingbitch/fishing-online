import { TargetCamera } from '@babylonjs/core/Cameras/targetCamera';
import { Matrix, Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { Scene } from '@babylonjs/core/scene';
import { cameraConfig } from './cameraConfig';
import { fishingConfig } from '../fishing/fishingConfig';
import { angleDelta } from '../player/walkCycle';
import { DEFAULT_CAMERA_LAYERS, OWN_BODY_LAYER } from '../layers';
import { applyLookDrag, bearingTo, createFirstPerson, easeYaw, fightLook, firstPersonEye, lookTarget, toggleView, wheelStep, type FightLook, type FightLookConfig, type ViewMode } from './firstPerson';
import { bottomWaitFraming, type BottomWaitFraming } from './bottomWait';
import { applyDrag, applyZoom, boomPosition, clearBoomDistance, createOrbit, fightFraming, type FightFraming, type OrbitState, type Vec3Like } from './orbit';

/** The drawn rod and line in a fight, for the first-person framing. Display values only. */
export interface FightRodView {
  /** The tip as drawn (bent) and where it would be unbent. */
  tip: Vec3Like;
  tipStraight: Vec3Like;
  /** Where the line enters the water. */
  lineEnd: Vec3Like;
}

const FIGHT_LOOK: FightLookConfig = {
  ...cameraConfig.firstPerson.fight,
  baseFovRad: cameraConfig.fovRadians,
  minPitch: cameraConfig.firstPerson.minPitch,
  maxPitch: cameraConfig.firstPerson.maxPitch,
};

/** The part of the canvas the camera listens to. */
export interface PointerSurface {
  addEventListener(type: string, listener: (event: Event) => void, options?: AddEventListenerOptions): void;
  removeEventListener(type: string, listener: (event: Event) => void): void;
  setPointerCapture?(pointerId: number): void;
  releasePointerCapture?(pointerId: number): void;
}

/**
 * The main camera. Third person by default; first person is a mode of the same camera
 * (V, or the wheel past the closest zoom), so everything that looks the camera up by
 * object or by its name 'thirdPerson' keeps working in both views.
 *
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
 *
 * First person: the eye at the character's head, looking along the orbit's yaw (so
 * movement and the cast follow the view as in third person) with its own pitch. The
 * main camera leaves out the own body and head by layer (they still cast shadows);
 * the rod and the hand holding it stay drawn. In a fight the view turns towards the
 * fish at the fight camera's rate, plus the player's drag offset, without pulling back,
 * and trembles near the breaking point; it also tilts up (and widens when needed) so the
 * raised rod's tip and the water where the line goes in are both in the picture.
 */
const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value));

const copy = (out: Vec3Like, from: Vec3Like) => {
  out.x = from.x;
  out.y = from.y;
  out.z = from.z;
};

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
  /** First-person fight framing: the player's vertical drag from it, the rod and line it fits, and where it has eased to. */
  private fightPitchOffset = 0;
  private fightRodKnown = false;
  private readonly fightTip: Vec3Like = { x: 0, y: 0, z: 0 };
  private readonly fightTipStraight: Vec3Like = { x: 0, y: 0, z: 0 };
  private readonly fightLineEnd: Vec3Like = { x: 0, y: 0, z: 0 };
  /** The fight framing was applied last frame; it still has an effect (easing back after the fight). */
  private fightLookFraming = false;
  private fightLookLive = false;
  private fightLookShare = 0;
  /** Pitch and field of view shown last frame in first person, before any tremble. */
  private shownPitch: number = cameraConfig.firstPerson.initialPitch;
  private shownFov: number = cameraConfig.fovRadians;
  private readonly fightLookNow: FightLook = { pitch: 0, fov: cameraConfig.fovRadians };
  private readonly fightLookGoal: FightLook = { pitch: 0, fov: cameraConfig.fovRadians };
  private readonly framing: FightFraming = { yaw: 0, shiftX: 0, shiftZ: 0, distance: 0 };
  private readonly view = createFirstPerson();
  /** "Waiting on the bottom" (bottom fishing, rod on its rests): requested this frame, handed back to the player, blend 0..1. */
  private waitActive = false;
  private waitTaken = false;
  private waitBlend = 0;
  private readonly wait: BottomWaitFraming = { yaw: Number.NaN, targetX: 0, targetZ: 0 };
  /** Cast direction of the last bottom framing, turned back to once the rod no longer rests (NaN: nothing to undo). */
  private waitCastYaw = Number.NaN;
  private returnYaw = Number.NaN;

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
    this.applyMode();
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
    // The view the player chose is kept; first person looks ahead again.
    if (this.view.mode === 'first') this.view.pitch = cameraConfig.firstPerson.initialPitch;
  }

  /** Which view the camera shows. */
  get mode(): ViewMode {
    return this.view.mode;
  }

  /** First-person look pitch, radians, positive looks down. For diagnostics. */
  get firstPersonPitch(): number {
    return this.view.pitch;
  }

  /** First-person pitch shown last frame, the fight framing included, before any tremble. For diagnostics. */
  get shownFirstPersonPitch(): number {
    return this.shownPitch;
  }

  /** V: switches between third and first person. */
  toggleView(): ViewMode {
    toggleView(this.view);
    this.applyMode();
    return this.view.mode;
  }

  /**
   * Frames a fight: call every frame while a fish is hooked, with where the line
   * enters the water and tension over breaking strength. Display values only.
   * `rod` (the drawn tip and line end) lets first person keep the rod tip in view.
   */
  setFight(fishX: number, fishZ: number, strain: number, rod?: FightRodView): void {
    if (!Number.isFinite(fishX) || !Number.isFinite(fishZ)) return;
    this.fightActive = true;
    this.fishX = fishX;
    this.fishZ = fishZ;
    this.strain = Number.isFinite(strain) ? strain : 0;
    const known = rod !== undefined && [rod.tip, rod.tipStraight, rod.lineEnd].every((p) => Number.isFinite(p.x) && Number.isFinite(p.y) && Number.isFinite(p.z));
    this.fightRodKnown = known;
    if (known) {
      copy(this.fightTip, rod.tip);
      copy(this.fightTipStraight, rod.tipStraight);
      copy(this.fightLineEnd, rod.lineEnd);
    }
  }

  /**
   * Frames the resting rod of a bottom cast (WAITING, BITING): call every frame while it rests, with the
   * cast direction, the rear rest and the tip. The camera eases to the side of the rod, closer and
   * level (fishingConfig.bottom.waitView); in first person the look eases up a little. Any drag or
   * zoom hands the camera back to the player until the rod rests again after another cast.
   */
  setBottomWait(castYaw: number, restX: number, restZ: number, tipX: number, tipZ: number): void {
    if (![castYaw, restX, restZ, tipX, tipZ].every(Number.isFinite)) return;
    if (!this.waitActive) {
      this.waitActive = true;
      this.waitTaken = false;
    }
    this.returnYaw = Number.NaN;
    this.waitCastYaw = castYaw;
    bottomWaitFraming(this.wait, castYaw, restX, restZ, tipX, tipZ, fishingConfig.bottom.waitView);
  }

  /**
   * The rod no longer rests: the framing eases away and, unless the player took the camera, the orbit
   * turns back to the cast direction (the next cast is aimed where the camera looks; left turned to the
   * side, it would land on the bank).
   */
  clearBottomWait(): void {
    if (this.waitActive && !this.waitTaken && Number.isFinite(this.waitCastYaw)) this.returnYaw = this.waitCastYaw;
    this.waitActive = false;
    this.waitTaken = false;
  }

  /** How far the "waiting on the bottom" framing is applied, 0..1, and whether the player took the camera. For diagnostics. */
  get bottomWait(): { active: boolean; taken: boolean; blend: number; returning: boolean } {
    return { active: this.waitActive, taken: this.waitTaken, blend: this.waitBlend, returning: Number.isFinite(this.returnYaw) };
  }

  /** Back to the normal follow camera. The view stays where the fight left it. */
  clearFight(): void {
    this.fightActive = false;
    this.fightYawOffset = 0;
    this.fightPitchOffset = 0;
    this.fightRodKnown = false;
    this.strain = 0;
  }

  /**
   * Call once per frame with the character's feet position and the way it is drawn
   * facing (first person puts the eye in front of the face).
   */
  update(frameSeconds: number, x: number, y: number, z: number, facing: number = this.orbit.yaw): void {
    const { orbit, target, position } = this;
    const fight = fishingConfig.fightCamera;
    const blendTo = this.fightActive ? 1 : 0;
    this.fightBlend = blendTo + (this.fightBlend - blendTo) * Math.exp(-fight.blendRate * frameSeconds);
    if (Math.abs(this.fightBlend - blendTo) < 1e-3) this.fightBlend = blendTo;
    const waitCfg = fishingConfig.bottom.waitView;
    const steering = this.waitActive && !this.waitTaken && !this.fightActive;
    const waitTo = steering ? 1 : 0;
    this.waitBlend = waitTo + (this.waitBlend - waitTo) * Math.exp(-waitCfg.blendRate * frameSeconds);
    if (Math.abs(this.waitBlend - waitTo) < 1e-3) this.waitBlend = waitTo;
    // Third person: to the side of the rod. First person: along the cast (the rod lies ahead and a little
    // to the right; looking 70 degrees to the side would leave it out of view).
    const steerYaw = this.view.mode === 'first' ? this.waitCastYaw : this.wait.yaw;
    const yawGoal = steering ? steerYaw : !this.waitActive && !this.fightActive ? this.returnYaw : Number.NaN;
    if (Number.isFinite(yawGoal)) {
      const delta = angleDelta(orbit.yaw, yawGoal);
      orbit.yaw += delta * (1 - Math.exp(-waitCfg.turnRate * frameSeconds));
      if (orbit.yaw > Math.PI) orbit.yaw -= Math.PI * 2;
      else if (orbit.yaw < -Math.PI) orbit.yaw += Math.PI * 2;
      if (!steering && Math.abs(delta) < waitCfg.returnDoneRad) this.returnYaw = Number.NaN;
    }
    if (steering && this.view.mode === 'first') {
      const pitchTo = fishingConfig.bottom.firstPersonWaitPitch;
      this.view.pitch += (pitchTo - this.view.pitch) * (1 - Math.exp(-fishingConfig.bottom.firstPersonPitchRate * frameSeconds));
    }
    if (this.view.mode === 'first') {
      this.updateFirstPerson(frameSeconds, x, y, z, facing);
      return;
    }
    this.camera.fov = cameraConfig.fovRadians;
    const blend = this.fightBlend;
    let wanted = orbit.distance;
    let pitch = orbit.pitch;
    target.set(x, y + cameraConfig.targetHeightM, z);
    const wb = this.waitBlend;
    if (wb > 0) {
      target.x += (this.wait.targetX - x) * wb;
      target.y += (waitCfg.targetHeightM - cameraConfig.targetHeightM) * wb;
      target.z += (this.wait.targetZ - z) * wb;
      wanted += (waitCfg.distanceM - wanted) * wb;
      pitch += (waitCfg.pitch - pitch) * wb;
    }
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

  private updateFirstPerson(frameSeconds: number, x: number, y: number, z: number, facing: number): void {
    const { orbit, target, position, view } = this;
    const fight = fishingConfig.fightCamera;
    if (this.fightActive) {
      // Straight at the fish (no side offset: no own body to keep clear of), plus the player's drag.
      const bearing = bearingTo(x, z, this.fishX, this.fishZ);
      if (Number.isFinite(bearing)) orbit.yaw = easeYaw(orbit.yaw, bearing + this.fightYawOffset, fight.turnRate, frameSeconds);
    }
    firstPersonEye(position, x, y, z, Number.isFinite(facing) ? facing : orbit.yaw, this.surfaceAt);
    let yaw = orbit.yaw;
    let pitch = view.pitch;
    let fov: number = cameraConfig.fovRadians;
    const now = this.fightLookNow;
    if (this.fightActive && this.fightRodKnown) {
      // Tilt (and widen) to the raised rod and the water where the line goes in, plus the player's drag.
      const goal = fightLook(this.fightLookGoal, position, yaw, this.fightTipStraight, this.fightTip, this.fightLineEnd, FIGHT_LOOK);
      if (!this.fightLookFraming) {
        // From what is shown now: the player's pitch, or where an earlier fight framing was easing back from.
        this.fightLookFraming = true;
        now.pitch = this.fightLookLive ? this.shownPitch : view.pitch;
        now.fov = this.fightLookLive ? this.shownFov : cameraConfig.fovRadians;
        this.fightLookLive = true;
      }
      const ease = 1 - Math.exp(-cameraConfig.firstPerson.fight.followRate * frameSeconds);
      const pitchGoal = clamp(goal.pitch + this.fightPitchOffset, cameraConfig.firstPerson.minPitch, cameraConfig.firstPerson.maxPitch);
      now.pitch += (pitchGoal - now.pitch) * ease;
      now.fov += (goal.fov - now.fov) * ease;
      pitch = now.pitch;
      fov = now.fov;
      this.fightLookShare = 1;
    } else {
      this.fightLookFraming = false;
      if (this.fightLookLive) {
        // After the fight: back to the player's own pitch and the normal field of view at the fight blend's rate.
        this.fightLookShare *= Math.exp(-fight.blendRate * frameSeconds);
        if (this.fightLookShare < 1e-3) this.fightLookLive = false;
        else {
          pitch += (now.pitch - pitch) * this.fightLookShare;
          fov += (now.fov - fov) * this.fightLookShare;
        }
      }
    }
    this.shownPitch = pitch;
    this.shownFov = fov;
    this.camera.fov = fov;
    // The line is about to break: the view trembles, more the closer it gets.
    const shake = this.fightActive ? Math.min(1, Math.max(0, this.strain - fight.shakeFromStrain)) * cameraConfig.firstPerson.shakeRad : 0;
    if (shake > 0) {
      yaw += (Math.random() - 0.5) * shake;
      pitch += (Math.random() - 0.5) * shake;
    }
    lookTarget(target, position, yaw, pitch);
    this.camera.position.copyFrom(position);
    this.camera.setTarget(target);
  }

  /** Near plane and what the camera draws for the current view. */
  private applyMode(): void {
    const first = this.view.mode === 'first';
    // A new view starts from the player's own first-person pitch, not from an old fight framing.
    this.fightLookFraming = false;
    this.fightLookLive = false;
    this.camera.minZ = first ? cameraConfig.firstPerson.nearM : cameraConfig.nearM;
    this.camera.layerMask = first ? DEFAULT_CAMERA_LAYERS & ~OWN_BODY_LAYER : DEFAULT_CAMERA_LAYERS;
    // Back in third person the boom starts from the zoom asked for, not from where it was before.
    if (!first) this.boom = this.zoom = this.orbit.distance;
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
      // The player turns the camera: the bottom framing lets go.
      if (this.waitActive) this.waitTaken = true;
      this.returnYaw = Number.NaN;
      return;
    }
    const dx = event.clientX - this.lastX;
    const dy = event.clientY - this.lastY;
    const first = this.view.mode === 'first';
    if (this.fightActive) {
      // The fight camera steers the yaw; a drag moves the player's offset from it.
      this.fightYawOffset = Math.min(1.4, Math.max(-1.4, this.fightYawOffset + dx * cameraConfig.dragSensitivity));
      if (first) {
        const limit = cameraConfig.firstPerson.fight.dragPitchLimitRad;
        this.fightPitchOffset = clamp(this.fightPitchOffset + dy * cameraConfig.dragSensitivity, -limit, limit);
      } else applyDrag(this.orbit, 0, dy);
    } else if (first) {
      applyLookDrag(this.view, this.orbit, dx, dy);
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
    const wheel = event as WheelEvent;
    const deltaY = wheel.deltaY;
    // Lines (Firefox) count as pixels for the first-person threshold, as for the drag knob.
    const outcome = wheelStep(this.view, this.orbit, wheel.deltaMode === 1 ? deltaY * fishingConfig.input.wheelPixelsPerLine : deltaY);
    if (this.waitActive && outcome !== 'none') this.waitTaken = true;
    if (outcome !== 'none') this.returnYaw = Number.NaN;
    if (outcome === 'zoom') applyZoom(this.orbit, deltaY);
    else if (outcome !== 'none') this.applyMode();
    this.hasLooked = true;
  };

  private readonly onContextMenu = (event: Event): void => {
    // Dragging with the right button must not open the browser menu.
    event.preventDefault();
  };
}
