import { stepMovement, type MoveInput, type MoveState, type MoveZone } from '@ufj/game-data/movement';

interface PendingInput {
  seq: number;
  input: MoveInput;
}

export interface Correction {
  /** How far the simulated position moved because of the server's state, metres. */
  dx: number;
  dz: number;
  distance: number;
}

const NO_CORRECTION: Correction = Object.freeze({ dx: 0, dz: 0, distance: 0 });

/**
 * Client-side prediction of the player's own movement, reconciled with the server.
 *
 * Every input is applied at once with game-data's reference stepMovement and kept
 * until the server acknowledges it. On each authoritative state the predictor starts
 * again from the server's position and replays the inputs the server has not applied
 * yet. With no misprediction the result equals what was already predicted; otherwise
 * the difference is returned so the renderer can blend it out. The simulated state
 * here is never smoothed.
 *
 * The buffer of unacknowledged inputs is bounded. When it is full, applyInput()
 * refuses new inputs: the character stands still until the server acknowledges
 * again. Nothing is dropped, so the replay always stays exact.
 */
export class MovementPredictor {
  private readonly pending: PendingInput[] = [];
  private state: MoveState;
  private before: MoveState;
  private nextSeq = 1;
  private acked = 0;

  /**
   * @param tickSeconds one server tick; every input moves the player for this long
   * @param maxPending  capacity of the unacknowledged-input buffer
   */
  constructor(
    private readonly zone: MoveZone,
    private readonly tickSeconds: number,
    readonly maxPending: number,
    initial: MoveState,
  ) {
    if (!Number.isInteger(maxPending) || maxPending < 1) {
      throw new RangeError(`maxPending must be a positive integer, got ${maxPending}`);
    }
    this.state = { ...initial };
    this.before = this.state;
  }

  /** The simulated state after the newest input. */
  get current(): MoveState {
    return this.state;
  }

  /** The simulated state one tick earlier; rendering interpolates from it to `current`. */
  get previous(): MoveState {
    return this.before;
  }

  get pendingCount(): number {
    return this.pending.length;
  }

  /** How many of the unacknowledged inputs ask for movement. */
  get pendingMovingCount(): number {
    let count = 0;
    for (const entry of this.pending) {
      if (entry.input.dirX !== 0 || entry.input.dirZ !== 0) count++;
    }
    return count;
  }

  /** Highest input sequence number the server has acknowledged. */
  get ackedSeq(): number {
    return this.acked;
  }

  /** False while the buffer is full, i.e. the server has stopped acknowledging. */
  get canAcceptInput(): boolean {
    return this.pending.length < this.maxPending;
  }

  /** Marks a tick in which no input is applied, so interpolation stops at the current position. */
  holdTick(): void {
    this.before = this.state;
  }

  /**
   * Applies one input for one tick and records it as unacknowledged.
   * @returns the sequence number to send with it, or 0 if the buffer is full and
   *          the input was not applied (it must not be sent either).
   */
  applyInput(input: MoveInput): number {
    if (!this.canAcceptInput) {
      this.holdTick();
      return 0;
    }
    const seq = this.nextSeq++;
    this.pending.push({ seq, input });
    this.before = this.state;
    this.state = stepMovement(this.state, input, this.zone, this.tickSeconds);
    return seq;
  }

  /**
   * Abandons every unacknowledged input and continues from `state`, e.g. the last
   * state the server confirmed when the connection is lost.
   * @returns how far the simulated position moved, for the renderer to blend out
   */
  rebase(state: MoveState): Correction {
    const dx = state.x - this.state.x;
    const dz = state.z - this.state.z;
    this.pending.length = 0;
    this.state = { ...state, yaw: this.state.yaw, moving: false, running: false };
    this.before = this.state;
    return dx === 0 && dz === 0 ? NO_CORRECTION : { dx, dz, distance: Math.hypot(dx, dz) };
  }

  /**
   * Takes the server's state for this player and replays every input it has not applied.
   * States older than one already processed are ignored.
   */
  reconcile(server: MoveState, lastInputSeq: number): Correction {
    if (lastInputSeq < this.acked) return NO_CORRECTION;
    this.acked = lastInputSeq;
    let drop = 0;
    while (drop < this.pending.length && (this.pending[drop]?.seq ?? Infinity) <= lastInputSeq) drop++;
    if (drop > 0) this.pending.splice(0, drop);

    let replayed: MoveState = server;
    for (const entry of this.pending) {
      replayed = stepMovement(replayed, entry.input, this.zone, this.tickSeconds);
    }
    if (this.pending.length === 0) {
      // Nothing to replay: keep the facing the player chose rather than the echo.
      replayed = { ...server, yaw: this.state.yaw };
    }

    const dx = replayed.x - this.state.x;
    const dz = replayed.z - this.state.z;
    this.state = replayed;
    if (dx === 0 && dz === 0) return NO_CORRECTION;
    // Shift the interpolation start by the same amount, so the correction is one
    // clean offset for the renderer to blend out instead of a kink in the path.
    this.before = { ...this.before, x: this.before.x + dx, z: this.before.z + dz };
    return { dx, dz, distance: Math.hypot(dx, dz) };
  }
}

/**
 * Hides corrections in the rendered position only. It holds the offset between where
 * the character is drawn and where the simulation says it is, and lets it decay.
 */
export class CorrectionSmoother {
  offsetX = 0;
  offsetZ = 0;

  constructor(
    private readonly timeConstantSeconds: number,
    private readonly snapDistance: number,
  ) {}

  /** Call with every correction: the drawn position stays where it was, then catches up. */
  absorb(correction: Correction): void {
    this.offsetX -= correction.dx;
    this.offsetZ -= correction.dz;
    if (Math.hypot(this.offsetX, this.offsetZ) > this.snapDistance) this.reset();
  }

  decay(frameSeconds: number): void {
    if (this.offsetX === 0 && this.offsetZ === 0) return;
    const keep = Math.exp(-frameSeconds / this.timeConstantSeconds);
    this.offsetX *= keep;
    this.offsetZ *= keep;
    if (Math.abs(this.offsetX) < 1e-5 && Math.abs(this.offsetZ) < 1e-5) this.reset();
  }

  reset(): void {
    this.offsetX = 0;
    this.offsetZ = 0;
  }
}
