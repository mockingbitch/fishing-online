import type { GameSystem } from './GameLoop';

/** Averages frame times over a window so the number is readable instead of flickering. */
export class FpsCounter {
  private elapsed = 0;
  private frames = 0;
  private value = 0;

  /**
   * @param windowSeconds   How much frame time one average covers.
   * @param maxFrameSeconds Frames at least this long are not measured. They are
   *                        pauses (hidden tab, debugger), not a frame rate, and the
   *                        loop reports them truncated to exactly this value.
   */
  constructor(
    private readonly windowSeconds: number,
    private readonly maxFrameSeconds: number,
  ) {}

  /** Records one frame. Returns true when a new average became available. */
  push(frameSeconds: number): boolean {
    if (!(frameSeconds > 0) || !(frameSeconds < this.maxFrameSeconds)) return false;
    this.elapsed += frameSeconds;
    this.frames++;
    if (this.elapsed < this.windowSeconds) return false;
    this.value = this.frames / this.elapsed;
    this.elapsed = 0;
    this.frames = 0;
    return true;
  }

  get fps(): number {
    return this.value;
  }
}

/** The part of a DOM node the readout writes to. */
export interface TextTarget {
  textContent: string | null;
}

/**
 * Writes the frame rate straight into a DOM node. This is the pattern for every
 * HUD element that changes per frame: no React state involved (CLAUDE.md invariant 9).
 */
export function createFpsReadout(
  target: TextTarget,
  windowSeconds: number,
  maxFrameSeconds: number,
): GameSystem {
  const counter = new FpsCounter(windowSeconds, maxFrameSeconds);
  let shown = -1;
  return {
    frameUpdate(frameSeconds) {
      if (!counter.push(frameSeconds)) return;
      const rounded = Math.round(counter.fps);
      if (rounded === shown) return;
      shown = rounded;
      target.textContent = String(rounded);
    },
  };
}
