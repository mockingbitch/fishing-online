import type { MoveZone } from '@ufj/game-data/movement';
import type { GameClient, JoinedInfo } from '../../net/gameClient';
import type { GameSystem } from '../engine/GameLoop';
import { mapInput, type MoveKeys } from './inputMapping';
import { InputPacer } from './inputRate';
import { playerConfig } from './playerConfig';
import { CorrectionSmoother, MovementPredictor } from './prediction';

export interface PlayerSimulationOptions {
  client: GameClient;
  zone: MoveZone;
  /** Length of one fixed step of the game loop this system is registered in. */
  stepSeconds: number;
  /** Held movement keys, read when an input is due. */
  keys: MoveKeys;
  /** Direction the camera looks on the ground plane, read when an input is due. */
  cameraYaw: () => number;
  /** Called after every join with the spawn state, e.g. to put the camera behind the character. */
  onSpawn?: (info: JoinedInfo) => void;
  /** Fishing's say in movement, read every tick. Absent: the player can always move. */
  fishing?: MovementLock;
}

/**
 * While a player is fishing the server ignores their movement (game.proto, FishingState).
 * The client mirrors that instead of predicting steps the server will not take.
 */
export interface MovementLock {
  /** True from the moment a cast is released until the server says the player is idle again. */
  readonly movementLocked: boolean;
  /** Direction the character must face, or null to leave it to the movement keys. */
  readonly facingYaw: number | null;
}

/** Where to draw the local player this frame. Mutated in place; never reallocated. */
export interface RenderedPlayer {
  /** False until the first join: there is no authoritative position to show yet. */
  hasPosition: boolean;
  x: number;
  z: number;
  /** Facing chosen by the newest input. */
  yaw: number;
  /** Ground speed of the simulation in m/s, for the animation. */
  speedMs: number;
  running: boolean;
}

/**
 * The local player's movement, without any rendering: samples one input per server
 * tick, predicts it, sends it, reconciles with every authoritative state, and works
 * out where to draw the character between ticks.
 *
 * The player only moves while the connection is joined. Offline, or when the server
 * stops acknowledging and the input buffer fills up, the character stands still.
 *
 * Exactly one input is sent per tick, always. Trimming a backlog of inputs is the
 * server's job (game.proto, PlayerMove); the client only has to tolerate the gaps
 * that leaves in last_input_seq.
 */
export class PlayerSimulation implements GameSystem {
  readonly rendered: RenderedPlayer = { hasPosition: false, x: 0, z: 0, yaw: 0, speedMs: 0, running: false };
  /** Size of the latest correction that was more than float32 rounding, metres. */
  lastCorrectionM = 0;
  /** Number of such corrections since the join. */
  correctionCount = 0;
  /** Ticks since the join in which no input could be produced because the buffer was full. */
  stalledTicks = 0;
  /** Inputs sent since the join, and how many of them asked for movement. For diagnostics. */
  inputsSent = 0;
  movingInputsSent = 0;
  /** Ticks since the join in which the input was forced to "stand still" because the player was fishing. */
  lockedTicks = 0;
  /** Inputs without a direction sent in a row, up to now. For diagnostics. */
  stillInputs = 0;
  /** Sequence number of the last input sent that asked for movement; 0 if none since the join. */
  private lastDirectionalSeq = 0;

  private readonly options: PlayerSimulationOptions;
  private readonly smoother = new CorrectionSmoother(playerConfig.correctionSmoothingSeconds, playerConfig.correctionSnapM);
  private predictor: MovementPredictor | null = null;
  private pacer: InputPacer | null = null;
  private wasJoined = false;

  constructor(options: PlayerSimulationOptions) {
    this.options = options;
    options.client.onJoined = this.begin;
  }

  dispose(): void {
    if (this.options.client.onJoined === this.begin) this.options.client.onJoined = null;
  }

  /** Inputs sent and not yet acknowledged by the server. */
  get pendingInputs(): number {
    return this.predictor?.pendingCount ?? 0;
  }

  /**
   * How many inputs the server has acknowledged since the last one that asked for
   * movement: the ticks it is known to have spent standing still, with nothing
   * directional left in its queue. Infinity when the player has not moved since the join.
   *
   * The server only accepts a cast from a player who did not move on the previous tick
   * and has no directional input queued. Counting inputs SENT is not enough: after a
   * slow frame a burst of inputs sits in the server's queue, one applied per tick, and
   * a cast right behind them arrives while the player is still walking there.
   */
  get stillInputsAcknowledged(): number {
    if (this.lastDirectionalSeq === 0) return Number.POSITIVE_INFINITY;
    return Math.max(0, this.ackedSeq - this.lastDirectionalSeq);
  }

  /** Highest input sequence number the server has acknowledged, applied or discarded. */
  get ackedSeq(): number {
    return this.predictor?.ackedSeq ?? 0;
  }

  /**
   * Moving inputs the server has accounted for: sent, and no longer waiting for an
   * acknowledgement. On a straight walk over open ground each one that was applied
   * moved the player one tick's distance, so comparing this with the distance the
   * server reports tells how many the server discarded.
   */
  get movingInputsAcked(): number {
    return this.movingInputsSent - (this.predictor?.pendingMovingCount ?? 0);
  }

  /** The simulated (not smoothed, not interpolated) position, or null before the first join. */
  get simulated(): { x: number; z: number } | null {
    return this.predictor ? this.predictor.current : null;
  }

  /** Visual offset still being blended out after a correction. */
  get smoothingOffsetM(): number {
    return Math.hypot(this.smoother.offsetX, this.smoother.offsetZ);
  }

  fixedUpdate(): void {
    const { client } = this.options;
    const predictor = this.predictor;
    const pacer = this.pacer;
    if (!predictor || !pacer) return;
    if (client.getView().state.kind !== 'joined') {
      if (this.wasJoined) {
        // Connection lost. Inputs the server never confirmed did not happen: go back
        // to the last position the server sent, and let the drawn character ease there.
        this.wasJoined = false;
        const confirmed = client.serverSelf;
        this.smoother.absorb(confirmed ? predictor.rebase(confirmed.state) : predictor.rebase(predictor.current));
      }
      return;
    }

    const update = client.takeSelfUpdate();
    if (update) {
      const correction = predictor.reconcile(update.state, update.lastInputSeq);
      if (correction.distance > 0) {
        this.smoother.absorb(correction);
        if (correction.distance >= playerConfig.correctionNoiseM) {
          this.lastCorrectionM = correction.distance;
          this.correctionCount++;
        }
      }
    }

    const due = pacer.step();
    const fishing = this.options.fishing;
    for (let i = 0; i < due; i++) {
      if (!predictor.canAcceptInput) {
        predictor.holdTick();
        this.stalledTicks++;
        continue;
      }
      // Fishing, or winding up a cast: feet planted, facing where the cast goes. The server
      // still takes one input per tick from a fishing player (direction ignored, yaw followed),
      // so the inputs keep flowing; they just ask for no movement, and none is predicted.
      const locked = fishing?.movementLocked === true;
      const facing = fishing?.facingYaw ?? null;
      const input =
        locked || facing !== null
          ? { dirX: 0, dirZ: 0, run: false, yaw: Math.fround(facing ?? predictor.current.yaw) }
          : mapInput(this.options.keys, this.options.cameraYaw(), predictor.current.yaw);
      if (locked) this.lockedTicks++;
      const seq = predictor.applyInput(input);
      client.sendMove(seq, input);
      this.inputsSent++;
      if (input.dirX !== 0 || input.dirZ !== 0) {
        this.movingInputsSent++;
        this.stillInputs = 0;
        this.lastDirectionalSeq = seq;
      } else {
        this.stillInputs++;
      }
    }
  }

  frameUpdate(frameSeconds: number, alpha: number): void {
    const predictor = this.predictor;
    const pacer = this.pacer;
    if (!predictor || !pacer) return;
    this.smoother.decay(frameSeconds);
    const from = predictor.previous;
    const to = predictor.current;
    const t = pacer.tickAlpha(alpha);
    const out = this.rendered;
    out.x = from.x + (to.x - from.x) * t + this.smoother.offsetX;
    out.z = from.z + (to.z - from.z) * t + this.smoother.offsetZ;
    out.yaw = to.yaw;
    out.speedMs = Math.hypot(to.x - from.x, to.z - from.z) / pacer.tickSeconds;
    out.running = to.running;
  }

  private readonly begin = (info: JoinedInfo): void => {
    const maxPending = Math.max(1, Math.round(playerConfig.maxPendingSeconds * info.tickRateHz));
    this.pacer = new InputPacer(this.options.stepSeconds, info.tickRateHz);
    this.predictor = new MovementPredictor(this.options.zone, this.pacer.tickSeconds, maxPending, info.self);
    this.smoother.reset();
    this.lastCorrectionM = 0;
    this.correctionCount = 0;
    this.stalledTicks = 0;
    this.inputsSent = 0;
    this.movingInputsSent = 0;
    this.lockedTicks = 0;
    this.stillInputs = 0;
    this.lastDirectionalSeq = 0;
    this.wasJoined = true;
    const out = this.rendered;
    out.hasPosition = true;
    out.x = info.self.x;
    out.z = info.self.z;
    out.yaw = info.self.yaw;
    out.speedMs = 0;
    out.running = false;
    this.options.onSpawn?.(info);
  };
}
