export interface ReelSenderConfig {
  maxPendingDragSteps: number;
  maxDragStepsPerMessage: number;
  reelMinIntervalSeconds: number;
  reelResyncSeconds: number;
}

export interface ReelMessage {
  reeling: boolean;
  dragSteps: number;
}

/**
 * Decides when a ReelInput is worth sending. The protocol wants one when something
 * changes, not every tick: the server remembers the reeling flag.
 *
 * - The reeling flag is sent only when it differs from the last one sent.
 * - Drag clicks are added up. A trackpad swipe or key auto-repeat produces dozens of
 *   events; they leave as a few messages carrying several clicks each, and whatever
 *   exceeds `maxPendingDragSteps` is dropped.
 * - Two messages are never closer than `reelMinIntervalSeconds`, which bounds the
 *   rate whatever the player does with the mouse.
 */
export class ReelSender {
  private readonly out: ReelMessage = { reeling: false, dragSteps: 0 };
  private held = false;
  private sentReeling = false;
  private pendingSteps = 0;
  private cooldown = 0;
  private disagreeSeconds = 0;

  constructor(private readonly config: ReelSenderConfig) {}

  /** Forget everything: a new fight starts with the server believing "not reeling". */
  reset(): void {
    this.held = false;
    this.sentReeling = false;
    this.pendingSteps = 0;
    this.disagreeSeconds = 0;
    // The cooldown is kept: it limits the message rate across fights too.
  }

  /**
   * Lets go of the reel at once and returns the message that says so, ignoring the rate
   * limit: the tab is being hidden and may not run another step for a long time.
   * Pending drag clicks stay pending.
   */
  release(): ReelMessage {
    this.held = false;
    this.sentReeling = false;
    this.disagreeSeconds = 0;
    this.cooldown = this.config.reelMinIntervalSeconds;
    this.out.reeling = false;
    this.out.dragSteps = 0;
    return this.out;
  }

  setHeld(held: boolean): void {
    this.held = held;
  }

  /** Adds clicks of the drag knob; positive tightens. */
  addDragSteps(steps: number): void {
    if (!Number.isFinite(steps)) return;
    const max = this.config.maxPendingDragSteps;
    this.pendingSteps = Math.min(max, Math.max(-max, this.pendingSteps + Math.trunc(steps)));
  }

  get pendingDragSteps(): number {
    return this.pendingSteps;
  }

  /** Lets one fixed step pass without sending anything; what is pending stays pending. */
  wait(stepSeconds: number): void {
    this.cooldown = Math.max(0, this.cooldown - stepSeconds);
  }

  /**
   * Advances by one fixed step.
   * @param serverReeling what the newest FishingState says the server believes, or null when unknown
   * @returns the message to send now (the same object every time), or null
   */
  step(stepSeconds: number, serverReeling: boolean | null = null): ReelMessage | null {
    this.cooldown = Math.max(0, this.cooldown - stepSeconds);
    // Messages do not get lost on a WebSocket, but a server that restarts the fight state
    // or drops an input under its rate limit would otherwise keep reeling against the player.
    if (serverReeling !== null && serverReeling !== this.sentReeling && this.held === this.sentReeling) {
      this.disagreeSeconds += stepSeconds;
    } else {
      this.disagreeSeconds = 0;
    }
    const resync = this.disagreeSeconds >= this.config.reelResyncSeconds;
    const changed = this.held !== this.sentReeling;
    if (this.cooldown > 0 || (!changed && this.pendingSteps === 0 && !resync)) return null;
    const max = this.config.maxDragStepsPerMessage;
    const steps = Math.min(max, Math.max(-max, this.pendingSteps));
    this.pendingSteps -= steps;
    this.sentReeling = this.held;
    this.disagreeSeconds = 0;
    this.cooldown = this.config.reelMinIntervalSeconds;
    this.out.reeling = this.held;
    this.out.dragSteps = steps;
    return this.out;
  }
}
