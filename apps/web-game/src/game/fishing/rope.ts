export interface RopeConfig {
  segments: number;
  stepSeconds: number;
  maxStepsPerFrame: number;
  iterations: number;
  gravity: number;
  airDamping: number;
  waterDamping: number;
  /** A line lying on the water is drawn this far above the surface: the water is opaque, anything under it is invisible. */
  waterClearanceM: number;
  groundClearanceM: number;
  resetJumpM: number;
  /** Share of gravity acting on a fully taut line (1 when slack): tension holds a tight line up. */
  weightTaut: number;
  /** Share of its distance to the straight line that a point of a fully taut line covers per step. */
  straightenPerStep: number;
}

export interface Point3 {
  x: number;
  y: number;
  z: number;
}

/**
 * The fishing line as it is drawn: a chain of points between the rod tip and the
 * float (or the fish), moved by Verlet integration and position-based distance
 * constraints (PBD, i.e. XPBD with zero compliance).
 *
 * This is decoration. Its only inputs are the two end positions and how much longer
 * than the straight distance the line should be (`slack`, which the caller derives
 * from the tension the server reported). Nothing is read back out of it except the
 * point positions for the line mesh: no force, no length, no tension. The fishing
 * model on the server does not know this exists (CLAUDE.md, invariant 3).
 *
 * Stability, whatever the frame rate and whatever the ends do:
 * - it advances in fixed steps, at most `maxStepsPerFrame` per call; a longer frame's
 *   extra time is dropped;
 * - what a point may move in one step is capped;
 * - an end that jumps further than `resetJumpM`, or any non-finite number, re-lays the
 *   rope straight between its ends instead of integrating through it;
 * - segments only resist stretching (a slack rope hangs, it is not pushed apart), and
 *   after every step each point is put back above the ground and above the water
 *   surface (a slack line floats on it).
 */
export class RopeSolver {
  /** x, y, z of every point, tip first. Rewritten in place by update(). */
  readonly positions: Float32Array;
  readonly pointCount: number;

  private readonly previous: Float32Array;
  private readonly lastA: Point3 = { x: 0, y: 0, z: 0 };
  private readonly lastB: Point3 = { x: 0, y: 0, z: 0 };
  private laid = false;
  private pendingSeconds = 0;
  /** Times the rope was re-laid instead of simulated. For tests and diagnostics. */
  resets = 0;
  /** Fixed steps run so far. For tests and diagnostics. */
  stepsRun = 0;

  /**
   * @param groundAt   terrain height at a ground position
   * @param waterLevel height of the water surface
   */
  constructor(
    private readonly config: RopeConfig,
    private readonly groundAt: (x: number, z: number) => number,
    private readonly waterLevel: number,
  ) {
    if (!Number.isInteger(config.segments) || config.segments < 2) throw new RangeError(`segments must be an integer >= 2, got ${config.segments}`);
    this.pointCount = config.segments + 1;
    this.positions = new Float32Array(this.pointCount * 3);
    this.previous = new Float32Array(this.pointCount * 3);
  }

  /** Lowest height a point may have at a ground position. */
  floorAt(x: number, z: number): number {
    return Math.max(this.groundAt(x, z) + this.config.groundClearanceM, this.waterLevel + this.config.waterClearanceM);
  }

  /** Straight from `a` to `b`, at rest. */
  reset(a: Point3, b: Point3): void {
    const { positions, previous, pointCount } = this;
    for (let i = 0; i < pointCount; i++) {
      const u = i / (pointCount - 1);
      positions[i * 3] = a.x + (b.x - a.x) * u;
      positions[i * 3 + 1] = a.y + (b.y - a.y) * u;
      positions[i * 3 + 2] = a.z + (b.z - a.z) * u;
    }
    this.collide();
    this.pin(a, b);
    previous.set(positions);
    this.copyEnds(a, b);
    this.laid = true;
    this.pendingSeconds = 0;
    this.resets++;
  }

  /**
   * Advances the rope by one rendered frame.
   * @param a     rod tip
   * @param b     float, or where the line enters the water
   * @param slack rope length over the straight distance, minus one; 0 is a straight line
   * @param taut  0 slack .. 1 fully taut, derived by the caller from the tension the server
   *              reported. A line under tension is held up and pulled straight by it, so a
   *              taut line weighs less here and is drawn towards the straight line between
   *              its ends. Without that, the chain's own give under gravity makes a tight
   *              line hang two to three times lower than its length allows, and at a low
   *              frame rate (few steps per second) it takes seconds to come straight.
   */
  update(frameSeconds: number, a: Point3, b: Point3, slack: number, taut = 0): void {
    if (!isFinitePoint(a) || !isFinitePoint(b)) return;
    const { config } = this;
    const jump = Math.max(distance(a, this.lastA), distance(b, this.lastB));
    if (!this.laid || jump > config.resetJumpM) {
      this.reset(a, b);
      return;
    }
    this.copyEnds(a, b);
    const seconds = Number.isFinite(frameSeconds) && frameSeconds > 0 ? frameSeconds : 0;
    this.pendingSeconds = Math.min(this.pendingSeconds + seconds, config.stepSeconds * config.maxStepsPerFrame);
    const span = distance(a, b);
    const safeSlack = Number.isFinite(slack) ? Math.min(1, Math.max(0, slack)) : 0;
    const segmentLength = Math.max(1e-4, (span * (1 + safeSlack)) / config.segments);
    const safeTaut = Number.isFinite(taut) ? Math.min(1, Math.max(0, taut)) : 0;
    while (this.pendingSeconds >= config.stepSeconds) {
      this.pendingSeconds -= config.stepSeconds;
      this.step(a, b, segmentLength, safeTaut);
      this.stepsRun++;
    }
    // Between steps the ends still follow the rod and the float exactly.
    this.pin(a, b);
    if (!this.allFinite()) this.reset(a, b);
  }

  private step(a: Point3, b: Point3, segmentLength: number, taut: number): void {
    const { positions, previous, pointCount, config } = this;
    const h = config.stepSeconds;
    const fall = config.gravity * (1 + (config.weightTaut - 1) * taut) * h * h;
    const straighten = config.straightenPerStep * taut;
    // No point travels further than a few segments in one step, whatever its history.
    const maxMove = Math.max(segmentLength * 2, 0.5);
    for (let i = 1; i < pointCount - 1; i++) {
      const o = i * 3;
      const x = positions[o] as number;
      const y = positions[o + 1] as number;
      const z = positions[o + 2] as number;
      const damping = y <= this.waterLevel + 0.01 ? config.waterDamping : config.airDamping;
      let vx = (x - (previous[o] as number)) * damping;
      let vy = (y - (previous[o + 1] as number)) * damping - fall;
      let vz = (z - (previous[o + 2] as number)) * damping;
      const speed = Math.hypot(vx, vy, vz);
      if (speed > maxMove) {
        const scale = maxMove / speed;
        vx *= scale;
        vy *= scale;
        vz *= scale;
      }
      // Tension pulls the point towards its place on the straight line between the ends.
      const u = i / (pointCount - 1);
      const sx = (a.x + (b.x - a.x) * u - x) * straighten;
      const sy = (a.y + (b.y - a.y) * u - y) * straighten;
      const sz = (a.z + (b.z - a.z) * u - z) * straighten;
      // Moved without gaining speed: the pull does not make the line swing.
      previous[o] = x + sx;
      previous[o + 1] = y + sy;
      previous[o + 2] = z + sz;
      positions[o] = x + sx + vx;
      positions[o + 1] = y + sy + vy;
      positions[o + 2] = z + sz + vz;
    }
    this.pin(a, b);
    const last = pointCount - 1;
    for (let iteration = 0; iteration < config.iterations; iteration++) {
      // Alternating direction spreads a correction along the whole chain in two passes.
      if (iteration % 2 === 0) for (let i = 0; i < last; i++) this.shorten(i, segmentLength, last);
      else for (let i = last - 1; i >= 0; i--) this.shorten(i, segmentLength, last);
    }
    this.collide();
    this.pin(a, b);
  }

  /** Pulls points i and i+1 together when they are further apart than a segment. The ends do not move. */
  private shorten(i: number, segmentLength: number, last: number): void {
    const p = this.positions;
    const a = i * 3;
    const b = a + 3;
    const dx = (p[b] as number) - (p[a] as number);
    const dy = (p[b + 1] as number) - (p[a + 1] as number);
    const dz = (p[b + 2] as number) - (p[a + 2] as number);
    const length = Math.hypot(dx, dy, dz);
    if (length <= segmentLength || length < 1e-9) return;
    const excess = (length - segmentLength) / length;
    const shareA = i === 0 ? 0 : i + 1 === last ? 1 : 0.5;
    const shareB = i + 1 === last ? 0 : i === 0 ? 1 : 0.5;
    p[a] = (p[a] as number) + dx * excess * shareA;
    p[a + 1] = (p[a + 1] as number) + dy * excess * shareA;
    p[a + 2] = (p[a + 2] as number) + dz * excess * shareA;
    p[b] = (p[b] as number) - dx * excess * shareB;
    p[b + 1] = (p[b + 1] as number) - dy * excess * shareB;
    p[b + 2] = (p[b + 2] as number) - dz * excess * shareB;
  }

  private collide(): void {
    const p = this.positions;
    for (let i = 1; i < this.pointCount - 1; i++) {
      const o = i * 3;
      const floor = this.floorAt(p[o] as number, p[o + 2] as number);
      if ((p[o + 1] as number) < floor) p[o + 1] = floor;
    }
  }

  private pin(a: Point3, b: Point3): void {
    const p = this.positions;
    const o = (this.pointCount - 1) * 3;
    p[0] = a.x;
    p[1] = a.y;
    p[2] = a.z;
    p[o] = b.x;
    p[o + 1] = b.y;
    p[o + 2] = b.z;
  }

  private copyEnds(a: Point3, b: Point3): void {
    this.lastA.x = a.x;
    this.lastA.y = a.y;
    this.lastA.z = a.z;
    this.lastB.x = b.x;
    this.lastB.y = b.y;
    this.lastB.z = b.z;
  }

  private allFinite(): boolean {
    const p = this.positions;
    for (let i = 0; i < p.length; i++) {
      if (!Number.isFinite(p[i] as number)) return false;
    }
    return true;
  }
}

function isFinitePoint(p: Point3): boolean {
  return Number.isFinite(p.x) && Number.isFinite(p.y) && Number.isFinite(p.z);
}

function distance(a: Point3, b: Point3): number {
  return Math.hypot(a.x - b.x, a.y - b.y, a.z - b.z);
}

/**
 * How much longer than straight the line is drawn in a fight, from the tension the
 * server reported: loose below the slack threshold, straight from `tautTensionN` up.
 * One-way: tension goes in, a drawing parameter comes out.
 */
/** 0 at or below the slack threshold, 1 from `tautTensionN` up. Display only. */
export function tautness(tensionN: number, slackTensionN: number, tautTensionN: number): number {
  if (!Number.isFinite(tensionN)) return 0;
  return Math.min(1, Math.max(0, (tensionN - slackTensionN) / Math.max(1e-6, tautTensionN - slackTensionN)));
}

export function fightSlack(tensionN: number, slackTensionN: number, tautTensionN: number, loose: number, taut: number): number {
  if (!Number.isFinite(tensionN)) return loose;
  const span = Math.max(1e-6, tautTensionN - slackTensionN);
  const u = Math.min(1, Math.max(0, (tensionN - slackTensionN) / span));
  return loose + (taut - loose) * u;
}
