import { FishingPhase, type FishingState } from '@ufj/game-protocol';
import { SESSION_TICK_HZ } from '@ufj/game-data/validate';
import { fishingConfig } from '../fishing/fishingConfig';
import { FloatCueTrack } from '../fishing/floatCueTrack';
import { interpolateFloatPose, interpolateTipDy, restFloatPose, type FloatPose } from '../fishing/floatPose';
import { loadFloatCueParams } from '../fishing/gear';
import { isOnWater, type FrameCue } from '../fishing/frame';
import { methodFromWire, type MethodId } from '../fishing/method';
import type { FishingStatus } from '../fishing/viewState';

/**
 * What an AnglerRig draws for one frame: the part of FishingFrame that describes rod,
 * line, float and fish. The local FishingFrame has all of it; another player's is
 * filled by RemoteFishingTrack.
 */
export interface RigFrame {
  status: FishingStatus;
  phase: FishingPhase;
  /** Winding up a cast. Only ever true for the local player: nobody else's button is known. */
  charging: boolean;
  castPower: number;
  castProgress: number;
  floatX: number;
  floatZ: number;
  floatPose: FloatPose;
  /** What hangs on the line and how the rod is held (the server's FishingState.method; float while idle). */
  method: MethodId;
  /** Rod tip deflection, metres, negative down (tip_dy interpolated); 0 unless bottom fishing and BITING. */
  tipDy: number;
  fishX: number;
  fishZ: number;
  tensionN: number;
  slipSpeedMs: number;
  /** Line gained by the reel, m/s. The reel is drawn turning when this is above 0, whatever the reeling flag says. */
  reelSpeedMs: number;
  readonly cues: FrameCue[];
}

/**
 * Whether the reel is drawn turning: only while a fight runs and the server reports line
 * coming in. Not the reeling flag (what the player wants) and not the button: while a
 * fight is frozen the server reports 0, and nothing turns however the button is held.
 */
export function reelTurning(frame: Pick<RigFrame, 'status' | 'phase' | 'reelSpeedMs'>): boolean {
  return frame.status === 'fishing' && frame.phase === FishingPhase.FIGHTING && frame.reelSpeedMs > 0;
}

export function createRigFrame(): RigFrame {
  return {
    status: 'idle',
    phase: FishingPhase.UNSPECIFIED,
    charging: false,
    castPower: 0,
    castProgress: 0,
    floatX: 0,
    floatZ: 0,
    floatPose: restFloatPose(),
    method: 'float',
    tipDy: 0,
    fishX: 0,
    fishZ: 0,
    tensionN: 0,
    slipSpeedMs: 0,
    reelSpeedMs: 0,
    cues: [],
  };
}

interface Entry {
  tick: number;
  /** null: the snapshot of this tick had no entry, the player was idle. */
  state: FishingState | null;
}

const lerp = (a: number, b: number, t: number) => a + (b - a) * t;
const HISTORY = 8;
/** Thresholds of the float cues, from game-data; the same for every remote angler. */
const FLOAT_CUES = loadFloatCueParams();

/**
 * Another player's fishing as the server described it, drawn at the same delayed tick
 * as their body. Every number comes from a FishingState; between two of them it is
 * interpolated, within one phase. Nothing is predicted and no outcome is worked out:
 * a cast ends when the server's states stop, or when its FishingResult arrives.
 *
 * Cues are what the rig needs to show a moment: the rod swings when a cast appears,
 * a ring when the float lands, a splash on the hook-set and on a thrash, a plip on a dip, a
 * plunge and a surfacing (FloatCueTrack: fed the states tick by tick as the delayed clock reaches
 * them, so the cues do not depend on the frame rate).
 */
export class RemoteFishingTrack {
  private readonly entries: Entry[] = [];
  /** States from this tick on are ignored as the tail of a finished cast (the result came first). */
  private endedFromTick = Number.NEGATIVE_INFINITY;
  private lastDrawnPhase = FishingPhase.UNSPECIFIED;
  private lastDrawnThrashing = false;
  /** The float cues; fed each entry once, when the delayed clock starts drawing towards it. */
  readonly floatCueTrack = new FloatCueTrack(FLOAT_CUES, fishingConfig.float);
  private fedTick = Number.NEGATIVE_INFINITY;
  private newestTick = Number.NEGATIVE_INFINITY;
  /** Nothing drawn yet: a player seen first in the middle of a cast shows it without the moments that led there. */
  private fresh = true;

  constructor(private readonly tickRateHz: number = SESSION_TICK_HZ) {}

  /** One snapshot: the player's entry, or null when they had none. */
  push(tick: number, state: FishingState | null): void {
    if (!(tick > this.newestTick)) return;
    this.newestTick = tick;
    if (state && tick <= this.endedFromTick) state = null;
    const last = this.entries.at(-1);
    // A run of idle snapshots is one entry: nothing to interpolate in it.
    if (!state && last && !last.state) return;
    if (this.entries.length >= HISTORY) this.entries.shift();
    this.entries.push({ tick, state });
  }

  /**
   * The cast ended (a FishingResult). It comes before the snapshot of the tick it was decided in;
   * the line is drawn until the delayed clock reaches that tick.
   */
  end(): void {
    const tick = this.newestTick + 1;
    this.endedFromTick = tick;
    if (this.entries.length >= HISTORY) this.entries.shift();
    this.entries.push({ tick, state: null });
    this.newestTick = tick;
  }

  /** Fills `out` for server tick `tick` (fractional). */
  fill(tick: number, flightTicks: number, out: RigFrame): void {
    out.cues.length = 0;
    out.charging = false;
    out.castPower = 0;
    let i = -1;
    for (let k = this.entries.length - 1; k >= 0; k--) {
      if ((this.entries[k] as Entry).tick <= tick) {
        i = k;
        break;
      }
    }
    const at = i >= 0 ? (this.entries[i] as Entry) : null;
    const current = at?.state ?? null;
    // The states drawn up to now and the one being drawn towards go to the float cues, once each, in order.
    for (let k = 0; k <= i + 1 && k < this.entries.length; k++) {
      const e = this.entries[k] as Entry;
      if (e.tick <= this.fedTick) continue;
      this.fedTick = e.tick;
      this.floatCueTrack.push(e.tick, this.tickRateHz, e.state);
    }
    this.floatCueTrack.drain(tick, this.tickRateHz, out.cues);
    if (!current || !at) {
      out.status = 'idle';
      out.phase = FishingPhase.UNSPECIFIED;
      out.castProgress = out.fishX = out.fishZ = out.tensionN = out.slipSpeedMs = out.reelSpeedMs = 0;
      out.floatPose.dy = out.floatPose.dx = out.floatPose.tilt = 0;
      out.method = 'float';
      out.tipDy = 0;
      this.lastDrawnPhase = FishingPhase.UNSPECIFIED;
      this.lastDrawnThrashing = false;
      return;
    }
    const nextEntry = this.entries[i + 1];
    const next = nextEntry?.state ?? null;
    const samePhase = next !== null && next.phase === current.phase;
    const u = nextEntry && samePhase ? Math.min(1, Math.max(0, (tick - at.tick) / (nextEntry.tick - at.tick))) : 0;
    const to = samePhase && next ? next : current;
    out.status = 'fishing';
    out.phase = current.phase;
    out.method = methodFromWire(current.method);
    out.floatX = current.floatX;
    out.floatZ = current.floatZ;
    const fighting = current.phase === FishingPhase.FIGHTING;
    out.fishX = fighting ? lerp(current.fishX, to.fishX, u) : 0;
    out.fishZ = fighting ? lerp(current.fishZ, to.fishZ, u) : 0;
    out.tensionN = fighting ? Math.max(0, lerp(current.tensionN, to.tensionN, u)) : 0;
    out.slipSpeedMs = fighting ? Math.max(0, lerp(current.slipSpeedMs, to.slipSpeedMs, u)) : 0;
    out.reelSpeedMs = fighting ? Math.max(0, lerp(current.reelSpeedMs, to.reelSpeedMs, u)) : 0;
    out.castProgress =
      current.phase === FishingPhase.CASTING && flightTicks > 0 ? Math.min(1, Math.max(0, (current.phaseTicks + (tick - at.tick)) / flightTicks)) : 0;
    if (isOnWater(current.phase)) {
      interpolateFloatPose(current, next && isOnWater(next.phase) ? next : current, next && isOnWater(next.phase) ? u : 0, out.floatPose);
      // Their rod tip moves as the server says; their bell stays silent (fishingConfig.bottom.otherBellsEnabled).
      out.tipDy = interpolateTipDy(current, next && isOnWater(next.phase) ? next : current, next && isOnWater(next.phase) ? u : 0);
    } else {
      out.floatPose.dy = out.floatPose.dx = out.floatPose.tilt = 0;
      out.tipDy = 0;
    }
    const from = this.lastDrawnPhase;
    const quiet = this.fresh && current.phase !== FishingPhase.CASTING;
    this.fresh = false;
    if (quiet) out.cues.length = 0;
    else if (current.phase !== from) {
      if (current.phase === FishingPhase.CASTING) out.cues.push('cast-swing');
      else if (from === FishingPhase.CASTING && isOnWater(current.phase)) out.cues.push(out.method === 'bottom' ? 'sinker-landing' : 'landing');
      else if (fighting) out.cues.push('hook-set');
    }
    if (!quiet && fighting && current.thrashing && !this.lastDrawnThrashing) out.cues.push('thrash');
    this.lastDrawnPhase = current.phase;
    this.lastDrawnThrashing = fighting && current.thrashing;
  }
}
