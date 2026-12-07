import type { QualityLevel } from '../quality';
import type { AcceptedSign } from './signIntake';

/** The shapes a sign is built from. Each has its own fixed pool of slots. */
export const ELEMENT = { smallRing: 0, wideRing: 1, bubble: 2, foam: 3, crescent: 4 } as const;
export type ElementType = (typeof ELEMENT)[keyof typeof ELEMENT];

/** Slots per shape: the hard cap on what can be on screen at once, whatever arrives. */
export const POOL_SIZES: readonly number[] = [28, 12, 72, 6, 6];

export const signLook = {
  /** Intensity at or above this is a startled fish: the swirl gets a second ring and a splash of small ones. */
  violentFrom: 0.85,
  dimples: { ringsHigh: 5, ringsLow: 3, clusterM: 0.45, spreadS: 0.7, lifeS: 0.55, fromM: 0.08, toM: 0.4 },
  bubbles: { bubblesHigh: 14, bubblesLow: 8, patchM: 0.42, spreadS: 1.8, lifeS: [0.5, 0.9], sizeM: [0.07, 0.11], foamLifeS: 2.6, foamAlpha: 0.42 },
  /**
   * The signs are lit like the water they are made of (sun, sky fill, environment), with no light of
   * their own: day or night they are as bright as the light on them (design phase-6-readability 2.5,
   * review: the spec's small emissive is not used, the lit material alone is measured first).
   */
  /** Surface roughness of the lit signs: wet, a little rough. `assumed`. */
  roughness: 0.4,
  swirl: { lifeS: 2.8, fromM: 0.5, toM: 2.4, spinRadS: 1.5, crescentFromM: 0.7, crescentToM: 1.5, secondRingDelayS: 0.25, secondRingToM: 3.6, splashRings: 4 },
} as const;

/** Size multiplier for an intensity: 1 at the server's normal 0.6, 1.3 at 1. */
export const sizeFor = (intensity: number): number => 0.55 + 0.75 * intensity;
/** Opacity multiplier for an intensity. */
export const alphaFor = (intensity: number): number => 0.45 + 0.55 * intensity;

/**
 * The state of every element of every surface sign on the water: pure numbers in
 * fixed arrays, advanced once per frame. The renderer copies `scale`, `visibility`
 * and `rotation` of each slot onto one mesh; nothing is allocated after construction.
 *
 * What the three kinds look like, so they can be told apart from the bank:
 * - dimples: a few tiny rings popping up within half a metre of each other, each
 *   gone in half a second (small fish feeding at the surface);
 * - bubbles: a pale patch on which small bubbles appear and burst for a couple of
 *   seconds (a fish rooting on the bottom);
 * - swirl: one wide ring spreading slowly with a turning crescent inside (a big fish
 *   rolling); at high intensity a second, wider ring and a burst of small rings: a
 *   fish bolting.
 * Intensity makes everything larger and brighter.
 *
 * Every pool is a ring buffer: when a pool is full the oldest element is reused, so
 * a burst of signs can never use more than POOL_SIZES of anything.
 */
export class SignField {
  readonly slotCount: number;
  /** First slot of each element type. */
  readonly offsets: number[] = [];
  readonly type: Uint8Array;
  readonly active: Uint8Array;
  readonly x: Float32Array;
  readonly z: Float32Array;
  /** Current diameter in metres, opacity 0..1 and rotation about the up axis, per slot. */
  readonly scale: Float32Array;
  readonly visibility: Float32Array;
  readonly rotation: Float32Array;

  private readonly age: Float32Array;
  private readonly delay: Float32Array;
  private readonly life: Float32Array;
  private readonly from: Float32Array;
  private readonly to: Float32Array;
  private readonly alpha: Float32Array;
  private readonly spin: Float32Array;
  private readonly next: number[] = [];
  private readonly random: () => number;
  private level: QualityLevel;

  constructor(level: QualityLevel, random: () => number = Math.random) {
    this.level = level;
    this.random = random;
    let total = 0;
    for (const size of POOL_SIZES) {
      this.offsets.push(total);
      this.next.push(0);
      total += size;
    }
    this.slotCount = total;
    this.type = new Uint8Array(total);
    POOL_SIZES.forEach((size, type) => this.type.fill(type, this.offsets[type] as number, (this.offsets[type] as number) + size));
    this.active = new Uint8Array(total);
    this.x = new Float32Array(total);
    this.z = new Float32Array(total);
    this.scale = new Float32Array(total);
    this.visibility = new Float32Array(total);
    this.rotation = new Float32Array(total);
    this.age = new Float32Array(total);
    this.delay = new Float32Array(total);
    this.life = new Float32Array(total);
    this.from = new Float32Array(total);
    this.to = new Float32Array(total);
    this.alpha = new Float32Array(total);
    this.spin = new Float32Array(total);
  }

  setQuality(level: QualityLevel): void {
    this.level = level;
  }

  /** Number of elements currently alive (waiting to appear or visible). */
  get activeCount(): number {
    let count = 0;
    for (let i = 0; i < this.slotCount; i++) count += this.active[i] as number;
    return count;
  }

  activeOf(type: ElementType): number {
    let count = 0;
    const start = this.offsets[type] as number;
    for (let i = start; i < start + (POOL_SIZES[type] as number); i++) count += this.active[i] as number;
    return count;
  }

  clear(): void {
    this.active.fill(0);
    this.visibility.fill(0);
  }

  /** Starts the effect of one sign. */
  spawn(sign: AcceptedSign): void {
    const size = sizeFor(sign.intensity);
    const alpha = alphaFor(sign.intensity);
    const low = this.level === 'low';
    const random = this.random;
    switch (sign.kind) {
      case 'dimples': {
        const look = signLook.dimples;
        const rings = (low ? look.ringsLow : look.ringsHigh) + (sign.intensity >= signLook.violentFrom ? 2 : 0);
        for (let i = 0; i < rings; i++) {
          const angle = random() * Math.PI * 2;
          const radius = Math.sqrt(random()) * look.clusterM * size;
          this.add(ELEMENT.smallRing, sign.x + Math.cos(angle) * radius, sign.z + Math.sin(angle) * radius, (i / rings) * look.spreadS, look.lifeS, look.fromM, look.toM * size, 0.85 * alpha, 0);
        }
        return;
      }
      case 'bubbles': {
        const look = signLook.bubbles;
        this.add(ELEMENT.foam, sign.x, sign.z, 0, look.foamLifeS, look.patchM * 1.6 * size, look.patchM * 2.3 * size, look.foamAlpha * alpha, 0);
        const bubbles = low ? look.bubblesLow : look.bubblesHigh;
        for (let i = 0; i < bubbles; i++) {
          const angle = random() * Math.PI * 2;
          const radius = Math.sqrt(random()) * look.patchM * size;
          const diameter = (look.sizeM[0] + random() * (look.sizeM[1] - look.sizeM[0])) * size;
          const life = look.lifeS[0] + random() * (look.lifeS[1] - look.lifeS[0]);
          this.add(ELEMENT.bubble, sign.x + Math.cos(angle) * radius, sign.z + Math.sin(angle) * radius, random() * look.spreadS, life, diameter * 0.6, diameter, 0.95 * alpha, 0);
        }
        return;
      }
      case 'swirl': {
        const look = signLook.swirl;
        const violent = sign.intensity >= signLook.violentFrom;
        const turn = (random() < 0.5 ? -1 : 1) * look.spinRadS * (violent ? 2.2 : 1);
        this.add(ELEMENT.wideRing, sign.x, sign.z, 0, look.lifeS, look.fromM * size, look.toM * size, 0.75 * alpha, 0);
        this.add(ELEMENT.crescent, sign.x, sign.z, 0, look.lifeS, look.crescentFromM * size, look.crescentToM * size, 0.8 * alpha, turn);
        if (violent) {
          // A fish bolting: the water is thrown outwards, not just turned.
          this.add(ELEMENT.wideRing, sign.x, sign.z, look.secondRingDelayS, look.lifeS * 0.8, look.fromM * size, look.secondRingToM * size, 0.85 * alpha, 0);
          for (let i = 0; i < look.splashRings; i++) {
            const angle = random() * Math.PI * 2;
            const radius = (0.3 + random() * 0.7) * size;
            this.add(ELEMENT.smallRing, sign.x + Math.cos(angle) * radius, sign.z + Math.sin(angle) * radius, random() * 0.3, 0.6, 0.1, 0.7 * size, 0.9 * alpha, 0);
          }
        }
        return;
      }
    }
  }

  /** Advances every element by one rendered frame. */
  update(frameSeconds: number): void {
    const dt = Number.isFinite(frameSeconds) && frameSeconds > 0 ? frameSeconds : 0;
    for (let i = 0; i < this.slotCount; i++) {
      if (this.active[i] === 0) continue;
      let wait = this.delay[i] as number;
      if (wait > 0) {
        wait -= dt;
        this.delay[i] = wait;
        if (wait > 0) continue;
        // The part of the frame after the delay ran out counts towards the element's age.
        this.age[i] = -wait;
      } else {
        this.age[i] = (this.age[i] as number) + dt;
      }
      const u = (this.age[i] as number) / (this.life[i] as number);
      if (u >= 1) {
        this.active[i] = 0;
        this.visibility[i] = 0;
        continue;
      }
      // Fast at first, slowing down: how a ring on water spreads.
      const eased = u * (2 - u);
      this.scale[i] = (this.from[i] as number) + ((this.to[i] as number) - (this.from[i] as number)) * eased;
      let fade: number;
      switch (this.type[i]) {
        case ELEMENT.bubble:
          // Appears, sits, bursts.
          fade = u < 0.15 ? u / 0.15 : u > 0.8 ? (1 - u) / 0.2 : 1;
          break;
        case ELEMENT.foam:
          fade = Math.sin(Math.PI * u);
          break;
        default:
          fade = 1 - u;
      }
      this.visibility[i] = (this.alpha[i] as number) * fade;
      this.rotation[i] = (this.rotation[i] as number) + (this.spin[i] as number) * dt;
    }
  }

  private add(type: ElementType, x: number, z: number, delay: number, life: number, from: number, to: number, alpha: number, spin: number): void {
    const size = POOL_SIZES[type] as number;
    const cursor = this.next[type] as number;
    this.next[type] = (cursor + 1) % size;
    const i = (this.offsets[type] as number) + cursor;
    this.active[i] = 1;
    this.x[i] = x;
    this.z[i] = z;
    this.delay[i] = delay;
    this.age[i] = 0;
    this.life[i] = life;
    this.from[i] = from;
    this.to[i] = to;
    this.alpha[i] = Math.min(1, alpha);
    this.spin[i] = spin;
    this.rotation[i] = this.random() * Math.PI * 2;
    this.scale[i] = from;
    this.visibility[i] = 0;
  }
}
