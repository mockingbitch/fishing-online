import { FixedTimestep } from './FixedTimestep';

/**
 * A unit of per-frame work owned by the game layer (never by React).
 * Later phases register input, interpolation of server state, cameras, etc.
 */
export interface GameSystem {
  /** Runs zero or more times per frame, always with the same step length. */
  fixedUpdate?(stepSeconds: number): void;
  /**
   * Runs once per rendered frame, after the fixed updates and before the scene renders.
   * @param frameSeconds Time since the previous frame, truncated to the loop's
   *                     maxFrameSeconds (and 0 for an invalid delta). It is the same
   *                     amount of time the fixed updates were given, so a tab that
   *                     was hidden for a minute never shows up here as a 60 s frame.
   * @param alpha        Interpolation factor between the last two fixed steps, in [0, 1).
   */
  frameUpdate?(frameSeconds: number, alpha: number): void;
}

function toError(cause: unknown): Error {
  return cause instanceof Error ? cause : new Error(String(cause));
}

/**
 * Orders the work of one frame: fixed updates, then frame updates, then rendering.
 * It knows nothing about Babylon, so it can be tested without a GPU.
 *
 * Failure policy: an exception from a system or from rendering is fatal. The loop
 * halts, reports the error once through `onFatal`, and runs nothing afterwards.
 * It does not skip the failing system and carry on, because the remaining systems
 * would then run on state that is no longer trustworthy.
 */
export class GameLoop {
  /** Receives the error that halted the loop. Called at most once. */
  onFatal: ((error: Error) => void) | null = null;

  private readonly timestep: FixedTimestep;
  // The array is replaced, never mutated, so registering during a pass is safe.
  private systems: readonly GameSystem[] = [];
  // Checked before every call, so a system removed mid-pass (by itself or by
  // another system) is not called again in that pass.
  private readonly registered = new Set<GameSystem>();
  private fatal: Error | null = null;
  private frames = 0;

  constructor(stepSeconds: number, maxFrameSeconds: number) {
    this.timestep = new FixedTimestep(stepSeconds, maxFrameSeconds);
  }

  /** Adds a system. Systems run in registration order. Returns a function that removes it. */
  register(system: GameSystem): () => void {
    if (this.registered.has(system)) {
      throw new Error('GameSystem is already registered');
    }
    this.registered.add(system);
    this.systems = [...this.systems, system];
    return () => {
      if (!this.registered.delete(system)) return;
      this.systems = this.systems.filter((s) => s !== system);
    };
  }

  get systemCount(): number {
    return this.systems.length;
  }

  /** Frames run since the loop was created. For diagnostics: proves a frame ran after some event. */
  get frameCount(): number {
    return this.frames;
  }

  /** Clock time the loop did not simulate because frames were longer than maxFrameSeconds. */
  get truncatedSeconds(): number {
    return this.timestep.truncatedSeconds;
  }

  /** The error that halted the loop, or null while it is healthy. */
  get fatalError(): Error | null {
    return this.fatal;
  }

  /**
   * Runs one whole frame under the failure policy: systems, then `render`.
   * Never throws. Returns false if the loop is halted (now or earlier); in that
   * case the caller must stop scheduling frames.
   */
  runFrame(frameSeconds: number, render?: () => void): boolean {
    if (this.fatal) return false;
    try {
      this.tick(frameSeconds);
      render?.();
      return true;
    } catch (cause) {
      this.fatal = toError(cause);
      try {
        this.onFatal?.(this.fatal);
      } catch {
        // The reporter failing must not turn a halt into an uncaught exception.
      }
      return false;
    }
  }

  /**
   * Advances the systems by one rendered frame without the failure policy:
   * exceptions propagate. Returns the number of fixed steps that ran.
   */
  tick(frameSeconds: number): number {
    this.frames++;
    const clamped = this.timestep.clampFrame(frameSeconds);
    // The unclamped length goes in, so the timestep can count what it cuts off.
    const steps = this.timestep.advance(frameSeconds, this.runFixedStep);
    const alpha = this.timestep.alpha;
    const systems = this.systems;
    for (let i = 0; i < systems.length; i++) {
      const system = systems[i];
      if (system && this.registered.has(system)) system.frameUpdate?.(clamped, alpha);
    }
    return steps;
  }

  // Bound once so tick() does not allocate a closure every frame.
  private readonly runFixedStep = (stepSeconds: number): void => {
    const systems = this.systems;
    for (let i = 0; i < systems.length; i++) {
      const system = systems[i];
      if (system && this.registered.has(system)) system.fixedUpdate?.(stepSeconds);
    }
  };
}
