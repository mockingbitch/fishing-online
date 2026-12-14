import type { KeyEventSource } from '../player/keyboard';
import { fishingConfig } from './fishingConfig';
import { PressGesture } from './pressGesture';

/** What the player did, in order. The session decides what each one means in the current phase. */
export type FishingInputEvent =
  /** Left button went down on the game canvas. */
  | 'mouse-down'
  /** Left button released without the press having turned into a drag. */
  | 'mouse-click'
  /** The press turned into a camera drag: it is no longer a press. */
  | 'mouse-drag'
  /** Left button released after a drag. */
  | 'mouse-up'
  /** The press was interrupted (focus lost, pointer cancelled). */
  | 'mouse-cancel'
  | 'space-down'
  | 'space-up'
  | 'space-cancel'
  | 'retrieve'
  | 'toggle-zoom'
  /** B, or the HUD's method button: float or bottom for the next cast. Only takes effect while idle. */
  | 'toggle-method';

/** What the fishing session reads. FishingInput fills it from the DOM; tests fill it by hand. */
export interface FishingIntents {
  /** Events since the session last looked, oldest first. The session empties it. */
  readonly events: FishingInputEvent[];
  /**
   * When each event of `events` happened, same index: the DOM event's `timeStamp`, on the
   * performance.now() clock, in ms. NaN when unknown. Cast power is the real time between a
   * press and its release, whatever the frame rate; see `eventTime`. Fill both with
   * `pushIntent` and empty both with `clearIntents`. A queue whose two arrays differ in length
   * (events pushed by hand) has no times: every event counts as happening when it is read.
   */
  readonly eventTimes: number[];
  /** Left button is down, whether or not the press became a drag. */
  mouseDown: boolean;
  spaceDown: boolean;
  /** When false the wheel belongs to the camera and does not turn the drag knob. */
  wheelAdjustsDrag: boolean;
  /** Clicks of the drag knob since the last call; positive tightens. */
  takeDragSteps(): number;
}

export function createIntents(): FishingIntents & { dragSteps: number } {
  return {
    events: [],
    eventTimes: [],
    mouseDown: false,
    spaceDown: false,
    wheelAdjustsDrag: false,
    dragSteps: 0,
    takeDragSteps() {
      const steps = this.dragSteps;
      this.dragSteps = 0;
      return steps;
    },
  };
}

/** Queue length past which the oldest event is dropped: nothing reads the queue while the game is stopped. */
const MAX_QUEUED_EVENTS = 32;

/** Adds an event, and when it happened (performance.now() ms; NaN: when it is read). */
export function pushIntent(intents: FishingIntents, event: FishingInputEvent, atMs = Number.NaN): void {
  const { events, eventTimes } = intents;
  if (eventTimes.length !== events.length) eventTimes.length = 0;
  if (events.length >= MAX_QUEUED_EVENTS) {
    events.shift();
    eventTimes.shift();
  }
  events.push(event);
  if (eventTimes.length === events.length - 1) eventTimes.push(atMs);
}

export function clearIntents(intents: FishingIntents): void {
  intents.events.length = 0;
  intents.eventTimes.length = 0;
}

/** When `events[index]` happened, or NaN when the queue carries no time for it. */
export function eventTime(intents: FishingIntents, index: number): number {
  const { events, eventTimes } = intents;
  return eventTimes.length === events.length ? (eventTimes[index] ?? Number.NaN) : Number.NaN;
}

/** The part of the canvas this needs. */
export interface PointerEventSource {
  addEventListener(type: string, listener: (event: Event) => void, options?: AddEventListenerOptions): void;
  removeEventListener(type: string, listener: (event: Event) => void): void;
}

function isTextEntry(target: unknown): boolean {
  if (typeof target !== 'object' || target === null) return false;
  const element = target as { tagName?: unknown; isContentEditable?: unknown };
  if (element.isContentEditable === true) return true;
  return typeof element.tagName === 'string' && /^(INPUT|TEXTAREA|SELECT)$/.test(element.tagName);
}

/** Space on a focused button or link activates it; the game leaves that press alone. */
function isActivatable(target: unknown): boolean {
  if (typeof target !== 'object' || target === null) return false;
  const tagName = (target as { tagName?: unknown }).tagName;
  return typeof tagName === 'string' && /^(BUTTON|A)$/.test(tagName);
}

/**
 * Keyboard and mouse for fishing, without pointer lock.
 *
 * - Left mouse button on the canvas, or Space: the primary action.
 * - Mouse wheel while `wheelAdjustsDrag`, or E (tighten) and Q (loosen): the drag knob.
 * - R: reel in. Z: float zoom on or off. B: float or bottom fishing for the next cast.
 *
 * The left button also orbits the camera. PressGesture decides which it is: see
 * `fishingConfig.input.dragThresholdPx`. Wheel travel and key repeats are added up
 * into whole clicks here; ReelSender turns them into a bounded number of messages.
 */
export class FishingInput {
  readonly intents = createIntents();

  private readonly gesture = new PressGesture(fishingConfig.input.dragThresholdPx);
  private pointerId: number | null = null;
  private wheelPixels = 0;

  /**
   * @param now The clock event timestamps are on (performance.now()). Stands in for an event
   *   that carries no usable `timeStamp`, and bounds one that lies in the future.
   */
  constructor(
    private readonly canvas: PointerEventSource,
    private readonly keys: KeyEventSource,
    private readonly now: () => number = () => performance.now(),
  ) {
    canvas.addEventListener('pointerdown', this.onPointerDown);
    canvas.addEventListener('wheel', this.onWheel, { passive: false });
    keys.addEventListener('pointermove', this.onPointerMove);
    keys.addEventListener('pointerup', this.onPointerUp);
    keys.addEventListener('pointercancel', this.onPointerCancel);
    keys.addEventListener('keydown', this.onKeyDown);
    keys.addEventListener('keyup', this.onKeyUp);
    keys.addEventListener('blur', this.onBlur);
  }

  dispose(): void {
    const { canvas, keys } = this;
    canvas.removeEventListener('pointerdown', this.onPointerDown);
    canvas.removeEventListener('wheel', this.onWheel);
    keys.removeEventListener('pointermove', this.onPointerMove);
    keys.removeEventListener('pointerup', this.onPointerUp);
    keys.removeEventListener('pointercancel', this.onPointerCancel);
    keys.removeEventListener('keydown', this.onKeyDown);
    keys.removeEventListener('keyup', this.onKeyUp);
    keys.removeEventListener('blur', this.onBlur);
    this.onBlur();
    clearIntents(this.intents);
  }

  /**
   * @param source The DOM event behind it. Its `timeStamp` is on the performance.now() clock in
   *   every browser the game supports; one that is missing, not a number, or later than now
   *   (an old browser's epoch time) is replaced by now.
   */
  private push(event: FishingInputEvent, source?: Event): void {
    const now = this.now();
    const stamp = source?.timeStamp;
    const atMs = typeof stamp === 'number' && Number.isFinite(stamp) && stamp > 0 && stamp <= now ? stamp : now;
    pushIntent(this.intents, event, atMs);
  }

  private addDragSteps(steps: number): void {
    const max = fishingConfig.input.maxPendingDragSteps;
    this.intents.dragSteps = Math.min(max, Math.max(-max, this.intents.dragSteps + steps));
  }

  private readonly onPointerDown = (raw: Event): void => {
    const event = raw as PointerEvent;
    if (event.button !== 0 || this.pointerId !== null) return;
    this.pointerId = event.pointerId;
    this.gesture.begin(event.clientX, event.clientY);
    this.intents.mouseDown = true;
    this.push('mouse-down', raw);
  };

  private readonly onPointerMove = (raw: Event): void => {
    const event = raw as PointerEvent;
    if (event.pointerId !== this.pointerId) return;
    if (this.gesture.move(event.clientX, event.clientY)) this.push('mouse-drag', raw);
  };

  private readonly onPointerUp = (raw: Event): void => {
    const event = raw as PointerEvent;
    if (event.pointerId !== this.pointerId || event.button !== 0) return;
    this.pointerId = null;
    this.intents.mouseDown = false;
    this.push(this.gesture.end() === 'click' ? 'mouse-click' : 'mouse-up', raw);
  };

  private readonly onPointerCancel = (raw: Event): void => {
    if ((raw as PointerEvent).pointerId === this.pointerId) this.cancelMouse();
  };

  private cancelMouse(): void {
    this.pointerId = null;
    this.intents.mouseDown = false;
    if (this.gesture.cancel()) this.push('mouse-cancel');
  }

  private readonly onWheel = (raw: Event): void => {
    if (!this.intents.wheelAdjustsDrag) return;
    const event = raw as WheelEvent;
    event.preventDefault();
    if (!Number.isFinite(event.deltaY)) return;
    // deltaMode 0 is pixels; lines and pages are converted so one notch is about one click.
    this.wheelPixels += event.deltaMode === 0 ? event.deltaY : event.deltaY * fishingConfig.input.wheelPixelsPerLine;
    const perStep = fishingConfig.input.wheelPixelsPerDragStep;
    const steps = Math.trunc(this.wheelPixels / perStep);
    if (steps === 0) return;
    this.wheelPixels -= steps * perStep;
    // Scrolling up tightens.
    this.addDragSteps(-steps);
  };

  private readonly onKeyDown = (raw: Event): void => {
    const event = raw as KeyboardEvent;
    if (isTextEntry(event.target)) return;
    switch (event.code) {
      case 'Space':
        if (isActivatable(event.target)) return;
        // Space would otherwise scroll the page.
        event.preventDefault();
        if (event.repeat || this.intents.spaceDown) return;
        this.intents.spaceDown = true;
        this.push('space-down', raw);
        return;
      case 'KeyE':
        this.addDragSteps(1);
        return;
      case 'KeyQ':
        this.addDragSteps(-1);
        return;
      case 'KeyR':
        if (!event.repeat) this.push('retrieve', raw);
        return;
      case 'KeyZ':
        if (!event.repeat) this.push('toggle-zoom', raw);
        return;
      case 'KeyB':
        // Not Ctrl/Cmd+B (the browser's bookmarks) nor Alt+B.
        if (!event.repeat && !event.ctrlKey && !event.metaKey && !event.altKey) this.push('toggle-method', raw);
        return;
    }
  };

  private readonly onKeyUp = (raw: Event): void => {
    if ((raw as KeyboardEvent).code !== 'Space' || !this.intents.spaceDown) return;
    this.intents.spaceDown = false;
    this.push('space-up', raw);
  };

  /** The release of anything held while the window loses focus never arrives. */
  private readonly onBlur = (): void => {
    this.cancelMouse();
    this.wheelPixels = 0;
    if (this.intents.spaceDown) {
      this.intents.spaceDown = false;
      this.push('space-cancel');
    }
  };
}
