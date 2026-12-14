import { wrapYaw } from '@ufj/game-data/movement';
import { FishingPhase } from '@ufj/game-protocol';
import type { FishingEvent, GameClient } from '../../net/gameClient';
import type { GameSystem } from '../engine/GameLoop';
import { fishingConfig } from './fishingConfig';
import { clearIntents, eventTime, pushIntent, type FishingIntents } from './fishingInput';
import { BellTrack } from './bellTrack';
import { FloatCueTrack } from './floatCueTrack';
import { interpolateFloatPose, interpolateTipDy, snapshotAlpha } from './floatPose';
import { createFishingFrame, isOnWater, type FishingFrame, type LocalCue } from './frame';
import { loadFloatCueParams, type FishingGear } from './gear';
import { methodFromWire, methodToWire, nextMethod, type MethodId } from './method';
import { ReelSender } from './reelSender';
import { ServerTickClock } from './serverClock';
import { FishingViewState } from './viewState';

export interface FishingSessionOptions {
  client: GameClient;
  intents: FishingIntents;
  gear: FishingGear;
  /** Direction the camera looks on the ground plane: a cast goes that way. */
  cameraYaw: () => number;
  /** True while a movement key is held. The server only accepts a cast from a player who stands still. */
  movementKeysHeld?: () => boolean;
  /**
   * Inputs the server has acknowledged since the last directional one
   * (PlayerSimulation.stillInputsAcknowledged). Absent: a cast never waits.
   */
  stillInputsAcknowledged?: () => number;
  /**
   * Milliseconds on the same monotonic clock the GameClient stamps snapshots with, and the
   * input events are stamped with (FishingIntents.eventTimes): performance.now() in the game.
   */
  now?: () => number;
  /** Fishing methods the zone offers (zones.json), the default first. Absent: float only. */
  methods?: readonly MethodId[];
}

const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value));
const lerp = (a: number, b: number, t: number) => a + (b - a) * t;

/**
 * The local player's fishing, without any rendering: turns input into the four
 * fishing requests, keeps what the server said (FishingViewState), and fills one
 * FishingFrame per rendered frame for everything that draws or makes a sound.
 *
 * It never works out what happens. Whether a cast lands, a fish bites, a strike
 * hooks, the line holds: each of those is read from a server message. The only
 * things decided here are input matters: how long the button was held (cast power),
 * and when a request is worth sending.
 *
 * Cast power is the real time between the press and the release, from the input events'
 * timestamps, not counted in fixed steps: at a low frame rate a press and its release are
 * read in the same step, and the loop drops time beyond `maxFrameSeconds` per frame.
 *
 * Movement: `movementLocked` is true from the moment a cast is released until the
 * server says the player is idle again; PlayerSimulation sends inputs without a
 * direction meanwhile and predicts no movement.
 * While the cast is being wound up, `facingYaw` turns the character the way the cast will go.
 *
 * Register it before PlayerSimulation, so a cast and the lock take effect in the same step.
 */
export class FishingSession implements GameSystem {
  readonly frame: FishingFrame = createFishingFrame();
  readonly view = new FishingViewState();
  /** Fishing requests sent since the game started, by kind. For diagnostics and tests. */
  readonly sent = { cast: 0, strike: 0, reel: 0, retrieve: 0 };
  /** Float cues of the own float made since the game started (floatCues), with when the last of each came (performance.now() ms). For diagnostics and tests. */
  readonly floatCueCounts = { plip: 0, plunge: 0, surface: 0, lastPlungeMs: 0, lastSurfaceMs: 0 };
  /** The own bite bell (bottom fishing), fed tick by tick from the server's states. */
  readonly bell: BellTrack;

  private readonly options: FishingSessionOptions;
  private readonly now: () => number;
  private readonly reel = new ReelSender(fishingConfig.input);
  private readonly inbox: FishingEvent[] = [];
  private readonly localCues: LocalCue[] = [];
  private clock: ServerTickClock | null = null;
  private tickRateHz = 0;
  private wasJoined = false;

  private chargeSource: 'mouse' | 'space' | null = null;
  private chargePower = 0;
  /** When the press that winds the cast up happened, on the `now` clock. */
  private chargeStartMs = 0;
  private castYaw: number | null = null;
  /** A released cast waiting for the player to have stood still long enough for the server. Keeps the method chosen at release. */
  private heldCast: { yaw: number; power: number; method: MethodId } | null = null;
  private readonly methods: readonly MethodId[];
  /** The method the next cast asks for (B, the HUD button). Intent only. */
  private selected: MethodId;
  /**
   * After a join or a resume the selection follows the method of the cast the server says is out,
   * so a reload in the middle of a bottom cast does not flip the choice back to float.
   */
  private adoptServerMethod = true;
  private castPendingSeconds = 0;
  private requestCooldown = 0;
  private requestSentThisFrame = false;
  private reelSentThisFrame = false;
  private zoomEnabled = true;
  /** The tab is hidden: the reel is let go and stays let go until it shows again. */
  private hidden = false;
  /** When the last cast ended or was refused; a cast before the server's cooldown is over would be refused. */
  private idleSinceMs = Number.NEGATIVE_INFINITY;
  private wasIdle = true;

  private shownResultSerial = 0;
  private resultAge = Number.POSITIVE_INFINITY;
  private shownNoticeSerial = 0;
  private noticeAge = Number.POSITIVE_INFINITY;
  /** The own float's cues, fed tick by tick from the server's states (FloatCueTrack). */
  readonly floatCueTrack = new FloatCueTrack(loadFloatCueParams(), fishingConfig.float);

  constructor(options: FishingSessionOptions) {
    this.options = options;
    this.now = options.now ?? (() => performance.now());
    this.methods = options.methods && options.methods.length > 0 ? [...options.methods] : ['float'];
    this.selected = this.methods[0] as MethodId;
    this.bell = new BellTrack(options.gear.bell);
    options.client.onFishing = this.receive;
  }

  dispose(): void {
    if (this.options.client.onFishing === this.receive) this.options.client.onFishing = null;
    this.stop();
  }

  /** True while the player must not move (and PlayerSimulation must send no movement). */
  get movementLocked(): boolean {
    return this.view.movementLocked || this.heldCast !== null;
  }

  /** The way the character must face: the cast direction while winding up and while fishing. */
  get facingYaw(): number | null {
    if (this.chargeVisible) return wrapYaw(this.options.cameraYaw());
    return this.movementLocked ? this.castYaw : null;
  }

  private get chargeVisible(): boolean {
    return this.chargeSource !== null && this.now() - this.chargeStartMs >= fishingConfig.input.chargeShowAfterSeconds * 1000;
  }

  /** Power of a cast released at `atMs`: the real time held, over the time to full power. */
  private chargePowerAt(atMs: number): number {
    const heldMs = Math.max(0, atMs - this.chargeStartMs);
    return Math.min(1, heldMs / (fishingConfig.input.castChargeSeconds * 1000));
  }

  /**
   * Seconds since the last cast ended or was refused, on the wall clock. Not counted in
   * simulated steps: the server's cooldown runs in real time, and at a very low frame
   * rate simulated time falls behind it, which made a press after the cooldown do nothing.
   */
  private get idleSeconds(): number {
    return (this.now() - this.idleSinceMs) / 1000;
  }

  /** The server's cast cooldown from game-data, plus a margin for the request's own travel time. */
  private get castCooldownSeconds(): number {
    return this.options.gear.castCooldownSeconds + fishingConfig.input.castCooldownMarginSeconds;
  }

  /**
   * The tab became hidden or visible. Hidden: the reel is let go and ReelInput(false)
   * leaves at once, whatever the rate limit, so the server does not keep reeling for a
   * player who cannot see the fight (design section 7, decision f). A press held while
   * the tab hides must be pressed again.
   */
  setHidden(hidden: boolean): void {
    if (hidden === this.hidden) return;
    this.hidden = hidden;
    if (!hidden) return;
    const { client, intents } = this.options;
    intents.mouseDown = false;
    intents.spaceDown = false;
    this.cancelCharge();
    const message = this.reel.release();
    if (client.getView().state.kind === 'joined' && this.wasJoined) {
      client.sendReel(message.reeling, message.dragSteps);
      this.sent.reel++;
    }
  }

  /** The reel-in button of the HUD. Same as pressing R. */
  requestRetrieve(): void {
    pushIntent(this.options.intents, 'retrieve', this.now());
  }

  /** The method button of the HUD. Same as pressing B. */
  requestToggleMethod(): void {
    pushIntent(this.options.intents, 'toggle-method', this.now());
  }

  /** The method the next cast asks for. */
  get selectedMethod(): MethodId {
    return this.selected;
  }

  /**
   * Whether B changes the selection now: only while idle, not winding up a cast, with no released
   * cast waiting to be sent, and in a zone that offers more than one method. Changing method while
   * a line is out would need a new cast anyway (cooldown and landing settle apply).
   */
  get methodChoosable(): boolean {
    return this.methods.length > 1 && this.view.status === 'idle' && this.chargeSource === null && this.heldCast === null;
  }

  /**
   * Forgets everything about the current cast: the game stopped or the connection is
   * gone. The next frame shows no line in the water, no gauge, no result.
   */
  stop(): void {
    this.view.reset();
    this.inbox.length = 0;
    this.localCues.length = 0;
    this.cancelCharge();
    this.castYaw = null;
    this.heldCast = null;
    this.bell.reset();
    this.floatCueTrack.reset();
    this.adoptServerMethod = true;
    this.idleSinceMs = Number.NEGATIVE_INFINITY;
    this.wasIdle = true;
    this.reel.reset();
    this.options.intents.wheelAdjustsDrag = false;
    clearIntents(this.options.intents);
    this.options.intents.takeDragSteps();
  }

  fixedUpdate(stepSeconds: number): void {
    const { client, intents } = this.options;
    const state = client.getView().state;
    if (state.kind !== 'joined') {
      if (this.wasJoined) {
        this.wasJoined = false;
        this.clock = null;
        this.stop();
      }
      // Input from before the join must not fire the moment the session starts.
      clearIntents(intents);
      intents.takeDragSteps();
      return;
    }
    if (!this.wasJoined || state.tickRateHz !== this.tickRateHz) {
      if (!this.wasJoined) this.adoptServerMethod = true;
      this.wasJoined = true;
      this.tickRateHz = state.tickRateHz;
      this.clock = new ServerTickClock(state.tickRateHz, fishingConfig.clock);
    }
    this.drain();
    const view = this.view;
    this.requestCooldown = Math.max(0, this.requestCooldown - stepSeconds);
    const idle = view.status === 'idle';
    if (!idle || !this.wasIdle) this.idleSinceMs = this.now();
    this.wasIdle = idle;
    if (view.resultSerial !== this.shownResultSerial) {
      this.shownResultSerial = view.resultSerial;
      this.resultAge = 0;
    } else {
      this.resultAge += stepSeconds;
    }
    if (view.noticeSerial !== this.shownNoticeSerial) {
      this.shownNoticeSerial = view.noticeSerial;
      this.noticeAge = 0;
    } else {
      this.noticeAge += stepSeconds;
    }

    const stepNowMs = this.now();
    for (let i = 0; i < intents.events.length; i++) {
      // An event without a time happened as far as anyone knows when it is read.
      const stamp = eventTime(intents, i);
      const atMs = Number.isFinite(stamp) ? Math.min(stamp, stepNowMs) : stepNowMs;
      switch (intents.events[i]) {
        case 'mouse-down':
          this.beginCharge('mouse', atMs);
          break;
        case 'space-down':
          if (!this.beginCharge('space', atMs)) this.strike();
          break;
        case 'mouse-click':
          if (this.chargeSource === 'mouse') this.releaseCast(atMs);
          else this.strike();
          break;
        case 'space-up':
          if (this.chargeSource === 'space') this.releaseCast(atMs);
          break;
        case 'mouse-drag':
        case 'mouse-cancel':
        case 'mouse-up':
          // The press became a camera drag, or was interrupted: no cast.
          if (this.chargeSource === 'mouse') this.cancelCharge();
          break;
        case 'space-cancel':
          if (this.chargeSource === 'space') this.cancelCharge();
          break;
        case 'retrieve':
          if (view.status === 'fishing' && isOnWater(view.phase) && this.requestCooldown === 0) {
            client.sendRetrieve();
            this.requestSentThisFrame = true;
            this.sent.retrieve++;
            this.requestCooldown = fishingConfig.input.requestRepeatSeconds;
          }
          break;
        case 'toggle-zoom':
          this.zoomEnabled = !this.zoomEnabled;
          break;
        case 'toggle-method':
          if (this.methodChoosable) this.selected = nextMethod(this.methods, this.selected);
          break;
      }
    }
    clearIntents(intents);

    if (this.chargeSource !== null) {
      // The server may have put the player into a cast meanwhile (see viewState: late answer).
      if (view.status !== 'idle') this.cancelCharge();
      else this.chargePower = this.chargePowerAt(stepNowMs);
    }

    // A cast released right after walking waits here, a few ticks, until the server will take it.
    const held = this.heldCast;
    if (held) {
      if (view.status !== 'idle') this.heldCast = null;
      else if ((this.options.stillInputsAcknowledged?.() ?? Number.POSITIVE_INFINITY) >= fishingConfig.input.castStillInputs && this.idleSeconds >= this.castCooldownSeconds) {
        this.heldCast = null;
        this.sendCast(held.yaw, held.power, held.method);
      }
    }

    if (view.status === 'cast-pending') {
      this.castPendingSeconds += stepSeconds;
      if (this.castPendingSeconds >= fishingConfig.input.castAckTimeoutSeconds) view.castTimedOut();
    }

    // Reel and drag. The wheel turns the drag knob only in a fight; otherwise it zooms the camera.
    const fighting = view.status === 'fishing' && view.phase === FishingPhase.FIGHTING;
    intents.wheelAdjustsDrag = fighting;
    const steps = intents.takeDragSteps();
    if (view.status === 'fishing') {
      this.reel.addDragSteps(steps);
      this.reel.setHeld(!this.hidden && fighting && (intents.mouseDown || intents.spaceDown));
      // Everything sent during one rendered frame reaches the server in the same tick, however
      // many fixed steps the frame ran (a slow frame runs up to fifteen). So per frame: a strike,
      // a retrieve or a cast goes alone, and at most one ReelInput goes out; the rest waits.
      const blocked = this.requestSentThisFrame || this.reelSentThisFrame;
      if (blocked) this.reel.wait(stepSeconds);
      const message = blocked ? null : this.reel.step(stepSeconds, fighting ? (view.current?.reeling ?? null) : null);
      if (message) {
        this.reelSentThisFrame = true;
        client.sendReel(message.reeling, message.dragSteps);
        this.sent.reel++;
      }
    } else {
      this.reel.reset();
      this.reel.step(stepSeconds);
    }

  }

  /** The server tick now, with a fraction, on the drawing clock; NaN before the first snapshot of a session. */
  serverTickNow(): number {
    const clock = this.clock;
    return clock && clock.synced ? clock.tickAt(this.now()) : Number.NaN;
  }

  frameUpdate(): void {
    const f = this.frame;
    const view = this.view;
    const joined = this.options.client.getView().state.kind === 'joined';
    if (joined && this.wasJoined) this.drain();
    const clock = this.clock;
    const nowMs = this.now();
    const tickNow = clock ? clock.tickAt(nowMs) : 0;

    f.connected = joined && this.wasJoined;
    f.status = view.status;
    f.phase = view.phase;
    // The bar and the rod follow the real time held, between fixed steps as well.
    if (this.chargeSource !== null) this.chargePower = this.chargePowerAt(nowMs);
    f.charging = this.chargeVisible;
    f.castPower = this.chargePower;
    f.facingYaw = this.facingYaw;
    f.zoomEnabled = this.zoomEnabled;
    f.tickSeconds = this.tickRateHz > 0 ? 1 / this.tickRateHz : 0;
    f.selectedMethod = this.selected;
    f.methodChoosable = this.methodChoosable;
    f.methodsOffered = this.methods.length;

    const current = view.current;
    // Draw one tick behind the newest state, moving from the one before it towards it.
    const alpha = view.previous ? snapshotAlpha(view.previousTick, view.currentTick, tickNow) : 1;
    // Numbers of the fight only make sense between two states of the fight.
    const previous = view.previousSamePhase ? view.previous : null;
    const u = previous ? alpha : 1;
    const from = previous ?? current;
    if (current && from) {
      const fighting = current.phase === FishingPhase.FIGHTING;
      f.floatX = current.floatX;
      f.floatZ = current.floatZ;
      f.dragN = current.dragN;
      f.reeling = current.reeling;
      f.fishX = fighting ? lerp(from.fishX, current.fishX, u) : 0;
      f.fishZ = fighting ? lerp(from.fishZ, current.fishZ, u) : 0;
      f.tensionN = fighting ? Math.max(0, lerp(from.tensionN, current.tensionN, u)) : 0;
      f.breakN = fighting ? Math.max(0, lerp(from.breakN, current.breakN, u)) : 0;
      f.lineOutM = fighting ? Math.max(0, lerp(from.lineOutM, current.lineOutM, u)) : 0;
      f.spoolCapacityM = fighting ? Math.max(0, current.spoolCapacityM) : 0;
      f.slipSpeedMs = fighting ? Math.max(0, lerp(from.slipSpeedMs, current.slipSpeedMs, u)) : 0;
      f.reelSpeedMs = fighting ? Math.max(0, lerp(from.reelSpeedMs, current.reelSpeedMs, u)) : 0;
      f.wearing = fighting && current.wearing;
      f.exhausted = fighting && current.exhausted;
      f.thrashing = fighting && current.thrashing;
      f.strain = fighting && f.breakN > 0 ? Math.min(2, f.tensionN / f.breakN) : 0;
      const flightTicks = this.options.gear.castFlightSeconds * this.tickRateHz;
      f.castProgress =
        current.phase === FishingPhase.CASTING && flightTicks > 0
          ? clamp((current.phaseTicks + clamp(tickNow - view.currentTick, 0, 2)) / flightTicks, 0, 1)
          : 0;
    } else {
      f.fishX = f.fishZ = f.tensionN = f.breakN = f.lineOutM = f.spoolCapacityM = f.slipSpeedMs = f.reelSpeedMs = f.strain = f.castProgress = 0;
      f.reeling = f.wearing = f.exhausted = f.thrashing = false;
      // The drag setting is the server's; before the first cast the reel's default is shown.
      if (f.dragN === 0) f.dragN = this.options.gear.initialDragN;
    }

    // What the server says is out decides what is drawn; with nothing out, what the player chose hangs on the line.
    f.method = current ? methodFromWire(current.method) : this.selected;

    // The float (or the rod tip) is where the server says it is, tick by tick; nothing about its future is known here.
    f.cues.length = 0;
    if (current && isOnWater(current.phase)) {
      const earlier = view.previous && isOnWater(view.previous.phase) ? view.previous : null;
      interpolateFloatPose(earlier, current, earlier ? alpha : 1, f.floatPose);
      f.tipDy = interpolateTipDy(earlier, current, earlier ? alpha : 1);
    } else {
      f.floatPose.dy = f.floatPose.dx = f.floatPose.tilt = 0;
      f.tipDy = 0;
    }
    // Float cues made from the server's ticks, handed out when the drawn float (one tick behind) reaches them.
    this.floatCueTrack.drain(clock && clock.synced ? tickNow - 1 : Number.NaN, this.tickRateHz, f.cues);
    for (let i = 0; i < f.cues.length; i++) this.countFloatCue(f.cues[i]);
    // Bell strokes rung from the server's ticks, timed against the drawing clock.
    f.bells.length = 0;
    this.bell.drain(clock && clock.synced ? tickNow : Number.NaN, this.tickRateHz, fishingConfig.bottom.bell, f.bells);

    f.result = view.result && !f.charging && this.resultAge < fishingConfig.hud.resultSeconds ? view.result : null;
    f.resultSerial = view.resultSerial;
    f.notice = view.notice && this.noticeAge < fishingConfig.hud.noticeSeconds ? view.notice : null;
    f.noticeSerial = view.noticeSerial;

    for (let i = 0; i < this.localCues.length; i++) f.cues.push(this.localCues[i] as LocalCue);
    this.localCues.length = 0;
    for (let i = 0; i < view.cues.length; i++) {
      const cue = view.cues[i];
      if (!cue) continue;
      // A new fight starts with the server believing the reel is still.
      if (cue === 'hook-set') this.reel.reset();
      // The sinker of a bottom cast hits the water harder than a float.
      f.cues.push(cue === 'landing' && f.method === 'bottom' ? 'sinker-landing' : cue);
    }
    view.cues.length = 0;
    f.news.length = 0;
    for (let i = 0; i < view.news.length; i++) f.news.push(view.news[i] as (typeof f.news)[number]);
    view.news.length = 0;
    // The next frame's fixed steps start with a clean slate.
    this.requestSentThisFrame = false;
    this.reelSentThisFrame = false;
  }

  private countFloatCue(cue: string | undefined): void {
    const counts = this.floatCueCounts;
    if (cue === 'plip') counts.plip++;
    else if (cue === 'plunge') {
      counts.plunge++;
      counts.lastPlungeMs = performance.now();
    } else if (cue === 'surface') {
      counts.surface++;
      counts.lastSurfaceMs = performance.now();
    }
  }

  private readonly receive = (event: FishingEvent): void => {
    this.inbox.push(event);
  };

  private drain(): void {
    const inbox = this.inbox;
    if (inbox.length === 0) return;
    for (let i = 0; i < inbox.length; i++) {
      const event = inbox[i];
      if (!event) continue;
      if (event.kind === 'snapshot') this.clock?.sample(event.serverTick, event.atMs);
      if (event.kind === 'resumed') {
        // The server forgot the reel flag on resume; so does the sender. The press must be made again.
        this.reel.reset();
        this.cancelCharge();
        this.heldCast = null;
        this.castYaw = null;
        this.bell.reset();
        this.floatCueTrack.reset();
        this.adoptServerMethod = true;
      }
      this.view.apply(event);
      if (event.kind === 'snapshot') {
        const view = this.view;
        const current = view.current && view.currentTick === event.serverTick ? view.current : null;
        // One server tick, one sample of the bell; anything but a bottom cast on the water ends its run.
        if (current || view.status !== 'cast-pending') this.bell.push(event.serverTick, this.tickRateHz, current);
        // The float cues likewise: one tick, one sample of float_dy.
        this.floatCueTrack.push(event.serverTick, this.tickRateHz, current);
        if (this.adoptServerMethod) {
          this.adoptServerMethod = false;
          const method = current ? methodFromWire(current.method) : null;
          if (method && this.methods.includes(method)) this.selected = method;
        }
      }
    }
    inbox.length = 0;
  }

  /**
   * @param atMs When the press happened, on the `now` clock.
   * @returns whether a cast is now being wound up
   */
  private beginCharge(source: 'mouse' | 'space', atMs: number): boolean {
    if (this.chargeSource !== null) return true;
    if (this.view.status !== 'idle' || this.heldCast !== null) return false;
    // Walking and orbiting the camera with the same button must not wind up a cast.
    if (this.options.movementKeysHeld?.()) return false;
    if (this.idleSeconds < this.castCooldownSeconds) return false;
    this.chargeSource = source;
    this.chargeStartMs = atMs;
    this.chargePower = 0;
    return true;
  }

  private cancelCharge(): void {
    this.chargeSource = null;
    this.chargePower = 0;
    this.chargeStartMs = 0;
  }

  /** @param atMs When the button was released, on the `now` clock. */
  private releaseCast(atMs: number): void {
    // float32, because that is what CastRequest carries: the character faces exactly what was sent.
    const cameraYaw = this.options.cameraYaw();
    const yaw = Math.fround(wrapYaw(cameraYaw));
    const power = Math.fround(this.chargePowerAt(atMs));
    this.cancelCharge();
    if (this.view.status !== 'idle') return;
    // The server refuses non-finite values (REASON_INVALID_INPUT); never send them, and never
    // let wrapYaw turn a broken camera angle into a cast in some arbitrary direction.
    if (!Number.isFinite(cameraYaw) || !Number.isFinite(yaw) || !Number.isFinite(power)) return;
    this.castYaw = yaw;
    // The rod swings on release; the request follows as soon as the server will accept it.
    this.localCues.push('cast-swing');
    const still = this.options.stillInputsAcknowledged?.() ?? Number.POSITIVE_INFINITY;
    const method = this.selected;
    if (still >= fishingConfig.input.castStillInputs) this.sendCast(yaw, power, method);
    else this.heldCast = { yaw, power, method };
  }

  private sendCast(yaw: number, power: number, method: MethodId): void {
    this.options.client.sendCast(yaw, power, methodToWire(method));
    this.requestSentThisFrame = true;
    this.sent.cast++;
    this.castPendingSeconds = 0;
    this.view.castSent();
  }

  private strike(): void {
    const view = this.view;
    if (view.status !== 'fishing' || !isOnWater(view.phase) || this.requestCooldown > 0) return;
    this.options.client.sendStrike();
    this.requestSentThisFrame = true;
    this.sent.strike++;
    this.requestCooldown = fishingConfig.input.requestRepeatSeconds;
    this.localCues.push('strike');
  }
}
