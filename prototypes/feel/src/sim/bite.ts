/**
 * Bite signals. Pure: builds a keyframed float motion per species and tells
 * whether a strike at a given time hooks the fish.
 *
 * Each species has its own signature so players can tell them apart by the float:
 *   tilapia     - fast nibbles, then a short take
 *   common carp - a touch or two, the float lifts and lies flat, then runs off
 *   grass carp  - the float slides sideways steadily and sinks slowly
 */
import { session, type SpeciesDef, type SpeciesId } from '../config';
import { randInt, randRange, type Rng } from './rng';

/** time, vertical offset (m, negative is down), sideways offset (m), tilt 0..1 */
export type Keyframe = readonly [t: number, dy: number, dx: number, tilt: number];

export interface BiteScript {
  speciesId: SpeciesId;
  keys: Keyframe[];
  /** Strike inside [start, end] hooks the fish. */
  windowStart: number;
  windowEnd: number;
  duration: number;
}

export interface FloatPose {
  dy: number;
  dx: number;
  tilt: number;
}

export type StrikeResult = 'EARLY' | 'HOOKED' | 'LATE';

export function makeBiteScript(sp: SpeciesDef, rng: Rng): BiteScript {
  const keys: Keyframe[] = [[0, 0, 0, 0]];
  const side = rng() < 0.5 ? -1 : 1;
  const b = sp.bite;
  let windowStart = 0;
  let windowEnd = 0;
  let t = session.biteLeadInS;

  if (b.kind === 'nibble') {
    const count = randInt(rng, b.nibbles);
    const half = b.nibbleWidthS / 2;
    for (let i = 0; i < count; i++) {
      const depth = randRange(rng, b.nibbleDepthM);
      keys.push([t, 0, 0, 0], [t + half, -depth, 0, 0], [t + 2 * half, 0, 0, 0]);
      t += b.nibbleWidthS + randRange(rng, b.gapS);
    }
    windowStart = t;
    windowEnd = t + b.takeRampS + b.takeHoldS;
    keys.push([t, 0, 0, 0], [t + b.takeRampS, -b.takeDepthM, 0, 0], [windowEnd, -b.takeDepthM, 0, 0]);
    // The fish lets go: the float pops back up and the bait is gone.
    keys.push([windowEnd + 0.15, 0.02, 0, 0], [windowEnd + 0.4, 0, 0, 0]);
  } else if (b.kind === 'lift') {
    const count = randInt(rng, b.touches);
    for (let i = 0; i < count; i++) {
      keys.push([t, 0, 0, 0], [t + 0.2, -b.touchDepthM, 0, 0], [t + 0.4, 0, 0, 0]);
      t += 0.4 + randRange(rng, b.touchGapS);
    }
    const liftEnd = t + b.liftS;
    const holdEnd = liftEnd + b.holdS;
    const runEnd = holdEnd + b.runS;
    windowStart = t + b.windowDelayS;
    windowEnd = runEnd;
    keys.push(
      [t, 0, 0, 0],
      [liftEnd, b.liftHeightM, 0, 1],
      [holdEnd, b.liftHeightM, 0.05 * side, 1],
      [runEnd, -0.2, b.runDistM * side, 0.6],
      [runEnd + 0.4, 0, b.runDistM * side, 0],
    );
  } else {
    keys.push([t, 0, 0, 0], [t + 0.15, 0, b.twitchM * side, 0.15], [t + 0.3, 0, 0, 0]);
    t += 0.3 + randRange(rng, b.pauseS);
    const sinkStart = t + b.sinkStartS;
    const driftEnd = t + b.driftS;
    const sinkAtStart = b.driftDistM * side * Math.pow(b.sinkStartS / b.driftS, 2);
    windowStart = t + b.windowDelayS;
    windowEnd = driftEnd;
    keys.push(
      [t, 0, 0, 0],
      [sinkStart, -0.01, sinkAtStart, 0.4],
      [driftEnd, -b.sinkDepthM, b.driftDistM * side, 0.6],
      [driftEnd + 0.4, 0, b.driftDistM * side, 0],
    );
  }

  keys.sort((a, c) => a[0] - c[0]);
  return {
    speciesId: sp.id,
    keys,
    windowStart,
    windowEnd,
    duration: keys[keys.length - 1][0],
  };
}

export function floatPose(script: BiteScript, t: number): FloatPose {
  const keys = script.keys;
  if (t <= keys[0][0]) return { dy: keys[0][1], dx: keys[0][2], tilt: keys[0][3] };
  for (let i = 1; i < keys.length; i++) {
    const b = keys[i];
    if (t <= b[0]) {
      const a = keys[i - 1];
      const span = b[0] - a[0];
      const u = span > 0 ? (t - a[0]) / span : 1;
      return {
        dy: a[1] + (b[1] - a[1]) * u,
        dx: a[2] + (b[2] - a[2]) * u,
        tilt: a[3] + (b[3] - a[3]) * u,
      };
    }
  }
  const last = keys[keys.length - 1];
  return { dy: last[1], dx: last[2], tilt: last[3] };
}

export function strikeAt(script: BiteScript, t: number): StrikeResult {
  if (t < script.windowStart) return 'EARLY';
  if (t > script.windowEnd) return 'LATE';
  return 'HOOKED';
}
