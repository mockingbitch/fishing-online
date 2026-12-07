export type PressOutcome = 'click' | 'drag' | 'none';

/**
 * Tells a press from a camera drag. The left mouse button does both: a press casts,
 * strikes or reels, a drag orbits the camera. A press becomes a drag when the
 * pointer has moved further than `thresholdPx` from where it went down (straight-line
 * distance, so a hand that trembles around the spot does not add up). Once a drag,
 * always a drag until the button is released.
 */
export class PressGesture {
  private state: 'idle' | 'pressed' | 'dragging' = 'idle';
  private startX = 0;
  private startY = 0;

  constructor(readonly thresholdPx: number) {}

  /** The button is down and the press has not turned into a drag. */
  get pressed(): boolean {
    return this.state === 'pressed';
  }

  get dragging(): boolean {
    return this.state === 'dragging';
  }

  get down(): boolean {
    return this.state !== 'idle';
  }

  begin(x: number, y: number): void {
    this.state = 'pressed';
    this.startX = x;
    this.startY = y;
  }

  /** @returns true exactly once per gesture: on the move that turns the press into a drag */
  move(x: number, y: number): boolean {
    if (this.state !== 'pressed') return false;
    if (Math.hypot(x - this.startX, y - this.startY) <= this.thresholdPx) return false;
    this.state = 'dragging';
    return true;
  }

  /** The button was released: a clean press is a click. */
  end(): PressOutcome {
    const outcome: PressOutcome = this.state === 'pressed' ? 'click' : this.state === 'dragging' ? 'drag' : 'none';
    this.state = 'idle';
    return outcome;
  }

  /** The gesture was interrupted (window lost focus, pointer cancelled): nothing was clicked. */
  cancel(): boolean {
    const was = this.state !== 'idle';
    this.state = 'idle';
    return was;
  }
}
