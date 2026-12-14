/**
 * Validation for the game data files. No dependencies, so the build, the tests
 * and any consumer can run it. Every field is checked for type and domain,
 * unknown keys are rejected, and bad input is reported rather than thrown on.
 *
 * validateAll() returns a list of human-readable problems; empty means valid.
 */
import { inWater, isWalkable } from './geometry.mjs';

// The world geometry moved to geometry.mjs (Phase 6); re-exported so existing importers keep working.
export { channelCoords, inWater, isLakeWorld, isWalkable, worldBounds } from './geometry.mjs';

const isObj = (v) => typeof v === 'object' && v !== null && !Array.isArray(v);
const isNum = (v) => typeof v === 'number' && Number.isFinite(v);

/** Field checkers. Each returns an error string or null. */
const str = (v) => (typeof v === 'string' && v.trim() !== '' ? null : 'must be a non-empty string');
const snakeId = (v) => (typeof v === 'string' && /^[a-z][a-z0-9_]*$/.test(v) ? null : 'must be a snake_case id');
const bool = (v) => (typeof v === 'boolean' ? null : 'must be a boolean');
const pos = (v) => (isNum(v) && v > 0 ? null : 'must be a number > 0');
const nonNeg = (v) => (isNum(v) && v >= 0 ? null : 'must be a number >= 0');
const atLeast = (min) => (v) => (isNum(v) && v >= min ? null : `must be a number >= ${min}`);
const unit = (v) => (isNum(v) && v >= 0 && v <= 1 ? null : 'must be a number in [0, 1]');
const fraction = (v) => (isNum(v) && v > 0 && v <= 1 ? null : 'must be a number in (0, 1]');
const intIn = (min, max) => (v) =>
  Number.isInteger(v) && v >= min && v <= max ? null : `must be an integer in [${min}, ${max}]`;
const oneOf = (values) => (v) => (values.includes(v) ? null : `must be one of ${values.join(', ')}`);
const range = (min, { exclusiveMin = false, integer = false, max = Infinity } = {}) => (v) => {
  const bad = `must be a [low, high] range with low ${exclusiveMin ? '>' : '>='} ${min}${integer ? ', integers' : ''}`;
  if (!Array.isArray(v) || v.length !== 2 || !isNum(v[0]) || !isNum(v[1])) return bad;
  if (v[0] > v[1] || v[1] > max) return bad;
  if (exclusiveMin ? v[0] <= min : v[0] < min) return bad;
  if (integer && !(Number.isInteger(v[0]) && Number.isInteger(v[1]))) return bad;
  return null;
};
const posRange = range(0, { exclusiveMin: true });

/** Checks an object against a spec of field checkers; rejects unknown keys. */
function checkObject(value, where, spec, problems) {
  if (!isObj(value)) {
    problems.push(`${where}: must be an object`);
    return false;
  }
  for (const key of Object.keys(value)) {
    if (!(key in spec)) problems.push(`${where}: unknown key "${key}"`);
  }
  for (const [key, check] of Object.entries(spec)) {
    if (typeof check !== 'function') continue;
    const error = check(value[key]);
    if (error) problems.push(`${where}.${key}: ${error}`);
  }
  return true;
}

/** Checks a list of objects with ids; reports missing and duplicate ids. Returns the id set. */
function checkList(list, where, problems, each, { min = 1 } = {}) {
  const ids = new Set();
  if (!Array.isArray(list)) {
    problems.push(`${where}: must be a list`);
    return ids;
  }
  if (list.length < min) problems.push(`${where}: needs at least ${min} entr${min === 1 ? 'y' : 'ies'}`);
  list.forEach((item, index) => {
    const label = isObj(item) && typeof item.id === 'string' ? item.id : `#${index}`;
    const itemWhere = `${where}.${label}`;
    if (!isObj(item)) {
      problems.push(`${itemWhere}: must be an object`);
      return;
    }
    if (ids.has(item.id)) problems.push(`${itemWhere}: duplicate id`);
    ids.add(item.id);
    each(item, itemWhere);
  });
  return ids;
}

const STATUSES = ['assumed', 'playtested'];
const SKIP = true; // marks keys that are allowed but checked separately

function checkHeader(file, name, problems) {
  if (!isObj(file)) {
    problems.push(`${name}: file must be an object`);
    return false;
  }
  const statusError = oneOf(STATUSES)(file.balanceStatus);
  if (statusError) problems.push(`${name}.balanceStatus: ${statusError}`);
  if (file.balanceStatus === 'playtested' && !/^\d{4}-\d{2}-\d{2}$/.test(file.playtestedOn ?? '')) {
    problems.push(`${name}: balanceStatus "playtested" needs playtestedOn as YYYY-MM-DD`);
  }
  return true;
}

// ---------------------------------------------------------------- species
// ---- fish AI (pre-bite behaviour), see docs/content/fish-ai/phase-3-fish-ai.md
// "none" (Phase 6, docs/design/phase-6-snakehead.md section 2): the species shows no surface sign
// of its own; it needs ambientPerFishPerMin 0 and approach mode none, and may share the kind.
export const SIGN_NONE = 'none';
const SIGN_KINDS = ['dimples', 'bubbles', 'swirl', SIGN_NONE];
const inRange = (lo, hi, { openLo = false } = {}) => (v) =>
  isNum(v) && (openLo ? v > lo : v >= lo) && v <= hi ? null : `must be a number in ${openLo ? '(' : '['}${lo}, ${hi}]`;
const boundedRange = (lo, hi, { openLo = false } = {}) => (v) => {
  const bad = `must be a [low, high] range within ${openLo ? '(' : '['}${lo}, ${hi}]`;
  if (!Array.isArray(v) || v.length !== 2 || !isNum(v[0]) || !isNum(v[1])) return bad;
  if (v[0] > v[1] || v[1] > hi || (openLo ? v[0] <= lo : v[0] < lo)) return bad;
  return null;
};

function checkAi(ai, w, problems) {
  if (!checkObject(ai, w, { cruiseSpeedMs: inRange(0, 2, { openLo: true }), notice: SKIP, approachSpeedMs: inRange(0, 2, { openLo: true }), inspect: SKIP, spook: SKIP, signs: SKIP }, problems)) return;
  checkObject(ai.notice, `${w}.notice`, { radiusM: pos, chancePerS: fraction }, problems);
  if (checkObject(ai.inspect, `${w}.inspect`, { durationS: boundedRange(0, 30, { openLo: true }), takeChance: fraction, stillBait: SKIP }, problems)) {
    if (ai.inspect.stillBait !== undefined) {
      checkObject(ai.inspect.stillBait, `${w}.inspect.stillBait`, { minFactor: fraction, fullAfterS: inRange(0, 300, { openLo: true }) }, problems);
    }
  }
  const spookOk = checkObject(ai.spook, `${w}.spook`, { splashRadiusM: inRange(0, 25), strikeRadiusM: inRange(0, 25) }, problems);
  // A fish that survives a float landing must still be able to get close enough to notice the bait.
  if (spookOk && isObj(ai.notice) && isNum(ai.spook.splashRadiusM) && isNum(ai.notice.radiusM) && ai.spook.splashRadiusM >= ai.notice.radiusM) {
    problems.push(`${w}.spook.splashRadiusM: must be below notice.radiusM`);
  }
  if (!checkObject(ai.signs, `${w}.signs`, { kind: oneOf(SIGN_KINDS), ambientPerFishPerMin: inRange(0, 2), approach: SKIP }, problems)) return;
  const approach = ai.signs.approach;
  const aw = `${w}.signs.approach`;
  if (ai.signs.kind === SIGN_NONE) {
    if (ai.signs.ambientPerFishPerMin !== 0) problems.push(`${w}.signs.ambientPerFishPerMin: must be 0 when kind is "${SIGN_NONE}"`);
    if (isObj(approach) && approach.mode !== 'none') problems.push(`${aw}.mode: must be none when kind is "${SIGN_NONE}"`);
  }
  if (!isObj(approach)) {
    problems.push(`${aw}: must be an object`);
  } else if (approach.mode === 'none') {
    checkObject(approach, aw, { mode: SKIP }, problems);
  } else if (approach.mode === 'once') {
    checkObject(approach, aw, { mode: SKIP, chance: unit, distM: range(0) }, problems);
    if (Array.isArray(approach.distM) && isObj(ai.notice) && isNum(approach.distM[1]) && isNum(ai.notice.radiusM) && approach.distM[1] >= ai.notice.radiusM) {
      problems.push(`${aw}.distM: must stay below notice.radiusM`);
    }
  } else if (approach.mode === 'trail') {
    checkObject(approach, aw, { mode: SKIP, everyS: range(1) }, problems);
  } else {
    problems.push(`${aw}.mode: must be one of none, once, trail`);
  }
}

/** Behaviour names the fight model assigns itself; data must not reuse them. */
const RESERVED_BEHAVIORS = ['INIT', 'EXHAUSTED', 'BOLT', 'TELL'];

/** Stable text form of a value, independent of key order. */
function canonical(value) {
  if (Array.isArray(value)) return `[${value.map(canonical).join(',')}]`;
  if (isObj(value)) return `{${Object.keys(value).sort().map((k) => `${k}:${canonical(value[k])}`).join(',')}}`;
  return JSON.stringify(value);
}

const behaviorSpec = {
  name: str,
  weight: pos,
  mult: range(0),
  durS: posRange,
  toward: bool,
  lateral: oneOf(['none', 'random', 'flip']),
};

const biteSpecs = {
  nibble: {
    kind: SKIP,
    nibbles: range(1, { integer: true }),
    gapS: posRange,
    nibbleDepthM: posRange,
    nibbleWidthS: pos,
    takeDepthM: pos,
    takeHoldS: pos,
    takeRampS: pos,
    releasePopDelayS: pos,
    releasePopHeightM: nonNeg,
  },
  lift: {
    kind: SKIP,
    touches: range(0, { integer: true }),
    touchGapS: posRange,
    touchDepthM: pos,
    liftHeightM: pos,
    liftS: pos,
    holdS: pos,
    runS: pos,
    runDistM: pos,
    windowDelayS: pos,
    touchS: pos,
    holdSideM: nonNeg,
    runDepthM: pos,
    runTilt: unit,
  },
  drift: {
    kind: SKIP,
    twitchM: pos,
    pauseS: posRange,
    driftS: pos,
    driftDistM: pos,
    sinkStartS: pos,
    sinkDepthM: pos,
    windowDelayS: pos,
    twitchS: pos,
    twitchTilt: unit,
    sinkStartDepthM: nonNeg,
    sinkStartTilt: unit,
    endTilt: unit,
    // Exponent of the ease-in of the sideways drift; 1 is linear.
    driftCurve: atLeast(1),
  },
  // Phase 6, docs/design/phase-6-snakehead.md section 4: the float is dragged under (plungeS to
  // plungeDepthM), stays under for a drawn underS, rises (riseS) and only then runs (runS, the
  // strike window). The sideways shift underDriftM happens during the plunge, never while under.
  plunge: {
    kind: SKIP,
    plungeS: pos,
    plungeDepthM: pos,
    underS: posRange,
    underDriftM: nonNeg,
    riseS: pos,
    runS: pos,
    runDistM: pos,
    runDepthM: pos,
    runTilt: unit,
  },
};

// The shortest a plunge stays under, seconds (assumed, docs/design/phase-6-snakehead.md section 2):
// long enough that "do not strike yet" is a decision a player can make.
export const PLUNGE_MIN_UNDER_S = 0.6;
// The plunge must clear the "plunge" cue threshold by at least this, metres.
export const PLUNGE_CUE_MARGIN_M = 0.1;

/**
 * The segments of a plunge that last at least BOTTOM_MIN_SEGMENT_TICKS ticks, as [name, seconds].
 * The settle after the take (fishing.bite.settleS), which Go's Bite.CheckFloatTicks also checks for
 * a plunge, is checked in validateFishing for every species (rule 4 of the bottom bite), so it holds
 * whenever a plunge species exists too.
 */
export function floatSegments(b) {
  if (b?.kind !== 'plunge') return [];
  return [['plungeS', b.plungeS], ['underS[0]', b.underS?.[0]], ['riseS', b.riseS], ['runS', b.runS]];
}

/**
 * The deepest the float goes (metres, positive is down) at any time of a float bite, the end
 * of the take included; NaN when unknown. Used by the rule that only a plunge crosses the
 * client's "plunge" cue threshold.
 */
export function floatMaxDepthM(b) {
  switch (b?.kind) {
    case 'nibble':
      return Math.max(b.nibbleDepthM?.[1], b.takeDepthM);
    case 'lift':
      return Math.max(b.touchDepthM, b.runDepthM);
    case 'drift':
      return Math.max(b.sinkStartDepthM, b.sinkDepthM);
    case 'plunge':
      return Math.max(b.plungeDepthM, b.runDepthM);
    default:
      return Number.NaN;
  }
}

// Rod tip signal of bottom fishing (docs/design/phase-6-bottom-fishing.md section 3,
// docs/content/techniques/bottom-fishing.md section 3.2). Only Dy moves: the tip deflection in
// metres, negative is down. The server builds the keyframes (fishing.MakeBottomBiteScript).
const bottomBiteSpecs = {
  tap: {
    kind: SKIP,
    taps: range(1, { integer: true }),
    tapDownS: pos,
    tapUpS: pos,
    tapDepthM: posRange,
    gapS: posRange,
    takeRampS: pos,
    takeDepthM: pos,
    takeHoldS: pos,
    releaseS: pos,
    releaseKickM: nonNeg,
  },
  pull: {
    kind: SKIP,
    knocks: range(0, { integer: true }),
    knockS: pos,
    knockDepthM: pos,
    knockGapS: posRange,
    pullS: pos,
    pullDepthM: pos,
    holdS: pos,
    runS: pos,
    runDepthM: pos,
    windowDelayS: pos,
    releaseS: pos,
  },
  dropback: {
    kind: SKIP,
    twitchS: pos,
    twitchM: pos,
    pauseS: posRange,
    riseS: pos,
    riseM: pos,
    slackS: pos,
    pullS: pos,
    pullDepthM: pos,
    holdS: pos,
    releaseS: pos,
  },
};

// Every segment of a rod tip signal lasts at least this many server ticks (rule 4), so the
// tick sampling cannot cut a tap or a pull away.
export const BOTTOM_MIN_SEGMENT_TICKS = 3;
// The bottom strike window equals the float window of the same species within this (rule 6).
export const BOTTOM_WINDOW_TOLERANCE_S = 0.05;

/** The segments of a bottom bite that rule 4 bounds, as [name, seconds]. */
export function bottomSegments(b) {
  switch (b.kind) {
    case 'tap':
      return [['tapDownS', b.tapDownS], ['tapUpS', b.tapUpS], ['gapS[0]', b.gapS?.[0]], ['takeRampS', b.takeRampS], ['takeHoldS', b.takeHoldS], ['releaseS', b.releaseS]];
    case 'pull':
      return [['knockS/2', b.knockS / 2], ['knockGapS[0]', b.knockGapS?.[0]], ['pullS', b.pullS], ['holdS', b.holdS], ['runS', b.runS], ['releaseS', b.releaseS]];
    case 'dropback':
      return [['twitchS/2', b.twitchS / 2], ['pauseS[0]', b.pauseS?.[0]], ['riseS', b.riseS], ['slackS', b.slackS], ['pullS', b.pullS], ['holdS', b.holdS], ['releaseS', b.releaseS]];
    default:
      return [];
  }
}

/** The largest |Dy| each amplitude of a bottom bite reaches (rule 5), as [name, metres]. */
export function bottomAmplitudes(b) {
  switch (b.kind) {
    case 'tap':
      return [['tapDepthM[1]', b.tapDepthM?.[1]], ['takeDepthM', b.takeDepthM], ['releaseKickM', b.releaseKickM]];
    case 'pull':
      return [['knockDepthM', b.knockDepthM], ['pullDepthM', b.pullDepthM], ['runDepthM', b.runDepthM]];
    case 'dropback':
      return [['twitchM', b.twitchM], ['riseM', b.riseM], ['pullDepthM', b.pullDepthM]];
    default:
      return [];
  }
}

/** Length of the strike window of a bottom bite, before the grace (rule 6); NaN when unknown. */
export function bottomWindowS(b) {
  switch (b?.kind) {
    case 'tap':
      return b.takeRampS + b.takeHoldS;
    case 'pull':
      return b.pullS + b.holdS + b.runS - b.windowDelayS;
    case 'dropback':
      return b.pullS + b.holdS;
    default:
      return Number.NaN;
  }
}

/** Length of the strike window of a float bite, before the grace (rule 6); NaN when unknown. */
export function floatWindowS(b) {
  switch (b?.kind) {
    case 'nibble':
      return b.takeRampS + b.takeHoldS;
    case 'lift':
      return b.liftS + b.holdS + b.runS - b.windowDelayS;
    case 'drift':
      return b.driftS - b.windowDelayS;
    case 'plunge':
      return b.runS;
    default:
      return Number.NaN;
  }
}

/** True when seconds lasts at least BOTTOM_MIN_SEGMENT_TICKS ticks at SESSION_TICK_HZ (rounding error forgiven). */
function atLeastMinTicks(seconds) {
  return isNum(seconds) && seconds * SESSION_TICK_HZ >= BOTTOM_MIN_SEGMENT_TICKS - TICK_EPS;
}

const speciesSpec = {
  id: snakeId,
  nameVi: str,
  nameEn: str,
  // Upper bound is a typo guard: no freshwater fish in this game weighs a tonne.
  weightKg: range(0, { exclusiveMin: true, max: 200 }),
  forcePerKgN: pos,
  enduranceS: pos,
  hookHoldS: pos,
  boltDistanceM: pos,
  bolt: SKIP,
  docileUntilBolt: bool,
  docileBehaviors: SKIP,
  behaviors: SKIP,
  bite: SKIP,
  // Optional: the rod tip signal when bottom fishing. Required for a species of a zone that offers bottom.
  bottomBite: SKIP,
  ai: SKIP,
};

export function validateSpecies(file) {
  const problems = [];
  if (!checkHeader(file, 'species', problems)) return problems;
  for (const key of Object.keys(file)) {
    if (!['balanceStatus', 'playtestedOn', 'source', 'note', 'species'].includes(key)) problems.push(`species: unknown key "${key}"`);
  }
  const bites = new Map();
  const bottomBites = new Map();
  checkList(file.species, 'species', problems, (sp, w) => {
    checkObject(sp, w, speciesSpec, problems);
    checkObject(sp.bolt, `${w}.bolt`, { mult: posRange, durS: posRange, tellS: nonNeg }, problems);

    const checkBehaviors = (list, name, min) => {
      if (!Array.isArray(list)) {
        problems.push(`${w}.${name}: must be a list`);
        return;
      }
      if (list.length < min) problems.push(`${w}.${name}: needs at least ${min} behaviour`);
      const names = new Set();
      list.forEach((b, i) => {
        const bw = `${w}.${name}.${isObj(b) && typeof b.name === 'string' ? b.name : `#${i}`}`;
        if (checkObject(b, bw, behaviorSpec, problems)) {
          if (RESERVED_BEHAVIORS.includes(b.name)) problems.push(`${bw}: "${b.name}" is a name the fight model uses for its own states`);
          if (names.has(b.name)) problems.push(`${bw}: duplicate behaviour name`);
          names.add(b.name);
        }
      });
    };
    checkBehaviors(sp.behaviors, 'behaviors', 1);
    checkBehaviors(sp.docileBehaviors, 'docileBehaviors', sp.docileUntilBolt === true ? 1 : 0);

    checkAi(sp.ai, `${w}.ai`, problems);

    if (!isObj(sp.bite) || !biteSpecs[sp.bite.kind]) {
      problems.push(`${w}.bite.kind: must be one of ${Object.keys(biteSpecs).join(', ')}`);
    } else {
      checkObject(sp.bite, `${w}.bite`, biteSpecs[sp.bite.kind], problems);
      // Each species must be recognisable by its float signal (PLAN.md 3.2).
      const b = sp.bite;
      // The strike window must be reachable: it opens windowDelayS into the take and must open before the take ends.
      if (b.kind === 'lift' && [b.windowDelayS, b.liftS, b.holdS, b.runS].every(isNum) && b.windowDelayS >= b.liftS + b.holdS + b.runS) {
        problems.push(`${w}.bite.windowDelayS: the strike window would open after the take has ended`);
      }
      if (b.kind === 'drift' && [b.windowDelayS, b.driftS].every(isNum) && b.windowDelayS >= b.driftS) {
        problems.push(`${w}.bite.windowDelayS: the strike window would open after the take has ended`);
      }
      if (b.kind === 'drift' && [b.sinkStartS, b.driftS].every(isNum) && b.sinkStartS >= b.driftS) {
        problems.push(`${w}.bite.sinkStartS: must be before the end of the drift`);
      }
      for (const [name, seconds] of floatSegments(b)) {
        if (!atLeastMinTicks(seconds)) problems.push(`${w}.bite.${name}: ${seconds} s is shorter than ${BOTTOM_MIN_SEGMENT_TICKS} ticks at ${SESSION_TICK_HZ} Hz`);
      }
      if (b.kind === 'plunge' && Array.isArray(b.underS) && isNum(b.underS[0]) && b.underS[0] < PLUNGE_MIN_UNDER_S - TICK_EPS) {
        problems.push(`${w}.bite.underS: must start at ${PLUNGE_MIN_UNDER_S} s or later`);
      }
      const signature = canonical(sp.bite);
      if (bites.has(signature)) problems.push(`${w}.bite: identical to ${bites.get(signature)}; each species needs its own float signal`);
      bites.set(signature, w);
    }

    if (sp.bottomBite !== undefined) checkBottomBite(sp, w, bottomBites, problems);
  });
  return problems;
}

/** Rules 3, 4 (segments), 6, 7 and 8 of docs/design/phase-6-bottom-fishing.md section 3. */
function checkBottomBite(sp, w, bottomBites, problems) {
  const b = sp.bottomBite;
  const bw = `${w}.bottomBite`;
  if (!isObj(b) || !bottomBiteSpecs[b.kind]) {
    problems.push(`${bw}.kind: must be one of ${Object.keys(bottomBiteSpecs).join(', ')}`);
    return;
  }
  const before = problems.length;
  checkObject(b, bw, bottomBiteSpecs[b.kind], problems);
  if (problems.length > before) return; // the rules below need every field
  for (const [name, seconds] of bottomSegments(b)) {
    if (!atLeastMinTicks(seconds)) {
      problems.push(`${bw}.${name}: ${seconds} s is shorter than ${BOTTOM_MIN_SEGMENT_TICKS} ticks at ${SESSION_TICK_HZ} Hz`);
    }
  }
  if (b.kind === 'pull' && b.windowDelayS >= b.pullS + b.holdS + b.runS) {
    problems.push(`${bw}.windowDelayS: the strike window would open after the take has ended`);
  }
  const bottomWindow = bottomWindowS(b);
  const floatWindow = floatWindowS(sp.bite);
  if (isNum(floatWindow) && !(Math.abs(bottomWindow - floatWindow) <= BOTTOM_WINDOW_TOLERANCE_S + TICK_EPS)) {
    problems.push(`${bw}: the strike window lasts ${bottomWindow} s, the float window ${floatWindow} s; they must match within ${BOTTOM_WINDOW_TOLERANCE_S} s`);
  }
  const signature = canonical(b);
  if (bottomBites.has(signature)) problems.push(`${bw}: identical to ${bottomBites.get(signature)}; each species needs its own rod tip signal`);
  bottomBites.set(signature, w);
}

// ---------------------------------------------------------------- gear
const gearSpecs = {
  rods: { id: snakeId, nameVi: str, powerN: pos, stiffnessNpm: pos },
  reels: {
    id: snakeId,
    nameVi: str,
    maxDragN: pos,
    initialDragN: nonNeg,
    dragStepN: pos,
    retrieveSpeedMs: pos,
    reelStallN: pos,
    spoolCapacityM: pos,
    dragStiction: atLeast(1),
    dragSlipGain: pos,
    maxSlipSpeedMs: pos,
    slackRetrieveBoost: atLeast(1),
  },
  lines: {
    id: snakeId,
    nameVi: str,
    breakingStrengthN: pos,
    stiffnessNm: pos,
    minStiffnessLengthM: pos,
    minLineOutM: pos,
    reelWearPerS: nonNeg,
    wearMinFishSpeedMs: nonNeg,
    wornStrength: fraction,
  },
  hooks: { id: snakeId, nameVi: str, size: intIn(1, 20) },
  baits: { id: snakeId, nameVi: str, attraction: SKIP },
};

export function validateGear(file, speciesIds) {
  const problems = [];
  if (!checkHeader(file, 'gear', problems)) return problems;
  const allowed = ['balanceStatus', 'playtestedOn', 'source', 'note', 'defaultLoadout', ...Object.keys(gearSpecs)];
  for (const key of Object.keys(file)) if (!allowed.includes(key)) problems.push(`gear: unknown key "${key}"`);

  const ids = {};
  for (const [group, spec] of Object.entries(gearSpecs)) {
    ids[group] = checkList(file[group], `gear.${group}`, problems, (item, w) => {
      checkObject(item, w, spec, problems);
      if (group === 'reels' && isNum(item.initialDragN) && isNum(item.maxDragN) && item.initialDragN > item.maxDragN) {
        problems.push(`${w}.initialDragN: exceeds maxDragN`);
      }
      if (group === 'baits') {
        if (!isObj(item.attraction)) {
          problems.push(`${w}.attraction: must be an object of species id to weight`);
          return;
        }
        // The chance that a fish of the species is willing to eat this bait (rule B1' of
        // docs/content/fish-ai/phase-3-fish-ai.md): 1 lets every fish through.
        let attractsSomething = false;
        for (const [sp, weight] of Object.entries(item.attraction)) {
          if (!speciesIds.has(sp)) problems.push(`${w}.attraction: unknown species ${sp}`);
          if (!isNum(weight) || weight < 0 || weight > 1) problems.push(`${w}.attraction.${sp}: must be a number in [0, 1]`);
          else if (weight > 0) attractsSomething = true;
        }
        if (!attractsSomething) problems.push(`${w}.attraction: attracts no species`);
      }
    });
  }

  const slots = { rod: 'rods', reel: 'reels', line: 'lines', hook: 'hooks', bait: 'baits' };
  if (checkObject(file.defaultLoadout, 'gear.defaultLoadout', Object.fromEntries(Object.keys(slots).map((k) => [k, str])), problems)) {
    for (const [slot, group] of Object.entries(slots)) {
      if (!ids[group].has(file.defaultLoadout[slot])) problems.push(`gear.defaultLoadout.${slot}: unknown id`);
    }
  }
  return problems;
}

// ---------------------------------------------------------------- zones
const METHODS = ['float', 'bottom'];
const ZONE_KINDS = ['natural_lake', 'stream', 'river', 'service_pond', 'competition', 'sea'];
const zoneSpec = {
  id: snakeId,
  nameVi: str,
  kind: oneOf(ZONE_KINDS),
  inMvp: bool,
  // Upper bound follows the largest room in PLAN.md (24), with headroom.
  maxPlayers: intIn(1, 64),
  methods: SKIP,
  // Optional (docs/content/equipment/species-baits.md section 4): the bait ids a cast may carry,
  // the default bait first. Absent: the default bait only. Checked against gear in validateAll.
  baits: SKIP,
  species: SKIP,
  castDistanceM: posRange,
  world: SKIP,
  movement: SKIP,
  features: SKIP,
  habitats: SKIP,
  journalHints: SKIP,
};

/**
 * Journal hints of a zone (docs/design/phase-5-journal.md section 2): one entry per species
 * of the zone, keyed by species id, each naming a habitat region of the same zone.
 */
function checkJournalHints(zone, w, problems) {
  const hw = `${w}.journalHints`;
  if (!isObj(zone.journalHints)) {
    problems.push(`${hw}: must be an object of species id to hint`);
    return;
  }
  const zoneSpecies = Array.isArray(zone.species) ? zone.species : [];
  const regions = isObj(zone.habitats) && Array.isArray(zone.habitats.regions) ? zone.habitats.regions.filter(isObj).map((r) => r.id) : [];
  for (const id of zoneSpecies) {
    if (!(id in zone.journalHints)) problems.push(`${hw}: missing a hint for ${id}`);
  }
  for (const [id, hint] of Object.entries(zone.journalHints)) {
    if (!zoneSpecies.includes(id)) problems.push(`${hw}: ${id} is not a species of this zone`);
    // periodHintVi/En (Phase 6, docs/content/world/day-night-weather.md section 4) are optional, both
    // or neither (the UI is English, docs/design/phase-5-journal.md section 2); when present not empty.
    const optionalStr = (v) => (v === undefined ? null : str(v));
    // earlyMissVi/En (Phase 6, docs/design/phase-6-snakehead.md section 2): the note shown when a
    // strike came too early for this species; optional, both or neither.
    if (!checkObject(hint, `${hw}.${id}`, { hintVi: str, hintEn: str, region: snakeId, periodHintVi: optionalStr, periodHintEn: optionalStr, earlyMissVi: optionalStr, earlyMissEn: optionalStr }, problems)) continue;
    if ((hint.periodHintVi === undefined) !== (hint.periodHintEn === undefined)) {
      problems.push(`${hw}.${id}: periodHintVi and periodHintEn come together or not at all`);
    }
    if ((hint.earlyMissVi === undefined) !== (hint.earlyMissEn === undefined)) {
      problems.push(`${hw}.${id}: earlyMissVi and earlyMissEn come together or not at all`);
    }
    if (typeof hint.region === 'string' && !regions.includes(hint.region)) {
      problems.push(`${hw}.${id}.region: ${hint.region} is not a habitat region of this zone`);
    }
  }
}

const finite = (v) => (isNum(v) ? null : 'must be a finite number');

/** True when the angle lies on the arc that runs from fromDeg to toDeg in increasing angle (it may pass 0). */
export function arcContains(arc, deg) {
  const a = ((deg % 360) + 360) % 360;
  return arc.fromDeg <= arc.toDeg ? a >= arc.fromDeg && a <= arc.toDeg : a >= arc.fromDeg || a <= arc.toDeg;
}

const degree = (v) => (isNum(v) && v >= 0 && v < 360 ? null : 'must be a number in [0, 360)');

function checkHabitats(zone, w, problems) {
  const arcs = [];
  const kind = worldKind(zone.world);
  // Rule 4 of docs/design/phase-6-river-step0.md section 2: reed arcs are angles around a lake
  // centre, so a lake needs them (possibly empty) and a channel may not have them.
  if (kind === 'channel') {
    if (zone.features !== undefined && checkObject(zone.features, `${w}.features`, { reedArcs: SKIP }, problems) && zone.features.reedArcs !== undefined) {
      problems.push(`${w}.features.reedArcs: a channel has no reed arcs (lake only)`);
    }
  } else if (checkObject(zone.features, `${w}.features`, { reedArcs: SKIP }, problems)) {
    checkList(zone.features.reedArcs, `${w}.features.reedArcs`, problems, (arc, aw) => {
      if (!checkObject(arc, aw, { id: snakeId, fromDeg: degree, toDeg: degree }, problems)) return;
      if (degree(arc.fromDeg) || degree(arc.toDeg)) return;
      if (arc.fromDeg === arc.toDeg) problems.push(`${aw}: fromDeg and toDeg must differ`);
      for (const other of arcs) {
        if (arcContains(other, arc.fromDeg) || arcContains(other, arc.toDeg) || arcContains(arc, other.fromDeg)) {
          problems.push(`${aw}: overlaps ${other.id}`);
        }
      }
      arcs.push(arc);
    }, { min: 0 });
  }

  if (!checkObject(zone.habitats, `${w}.habitats`, { regions: SKIP }, problems)) return;
  const zoneSpecies = Array.isArray(zone.species) ? zone.species : [];
  const present = new Set();
  const regions = [];
  checkList(zone.habitats.regions, `${w}.habitats.regions`, problems, (region, rw) => {
    regions.push(region);
    checkObject(region, rw, { id: snakeId, nameVi: str, density: SKIP, densityAt: SKIP, circle: SKIP, shoreBand: SKIP, strip: SKIP, rect: SKIP }, problems);
    // Rule 5: a lake uses circle and shoreBand, a channel strip and rect.
    const allowed = kind === 'channel' ? CHANNEL_SHAPES : kind === 'lake' ? LAKE_SHAPES : [...LAKE_SHAPES, ...CHANNEL_SHAPES];
    for (const key of [...LAKE_SHAPES, ...CHANNEL_SHAPES]) {
      if (region[key] !== undefined && !allowed.includes(key)) problems.push(`${rw}.${key}: a ${kind} region uses ${allowed.join(' or ')}`);
    }
    const shapes = allowed.filter((key) => region[key] !== undefined);
    if (shapes.length !== 1) problems.push(`${rw}: needs exactly one of ${allowed.join(', ')}`);
    checkChannelShape(zone, region, rw, problems);
    if (region.circle !== undefined && checkObject(region.circle, `${rw}.circle`, { x: finite, z: finite, radiusM: inRange(2, 60) }, problems)) {
      const world = zone.world;
      const worldOk = isObj(world) && isObj(world.lake) && [world.lake.centerX, world.lake.centerZ].every(isNum) && pos(world.lake.radiusX) === null && pos(world.lake.radiusZ) === null;
      if (worldOk && isNum(region.circle.x) && isNum(region.circle.z) && !inWater(world, region.circle.x, region.circle.z)) {
        problems.push(`${rw}.circle: the centre must be in the water`);
      }
    }
    if (region.shoreBand !== undefined && checkObject(region.shoreBand, `${rw}.shoreBand`, { distM: SKIP, reedArcsOnly: bool }, problems)) {
      const d = region.shoreBand.distM;
      const ok = Array.isArray(d) && d.length === 2 && isNum(d[0]) && d[0] >= 0 && (d[1] === null || (isNum(d[1]) && d[1] > d[0]));
      if (!ok) problems.push(`${rw}.shoreBand.distM: must be [from, to] with 0 <= from < to, or to = null`);
      if (region.shoreBand.reedArcsOnly === true && arcs.length === 0) problems.push(`${rw}.shoreBand: reedArcsOnly needs features.reedArcs`);
    }
    if (!isObj(region.density)) {
      problems.push(`${rw}.density: must be an object of species id to fish per 100 square metres`);
      return;
    }
    for (const id of zoneSpecies) {
      const error = inRange(0, 10)(region.density[id]);
      if (error) problems.push(`${rw}.density.${id}: ${error}`);
      else if (region.density[id] > 0) present.add(id);
    }
    for (const id of Object.keys(region.density)) {
      if (!zoneSpecies.includes(id)) problems.push(`${rw}.density: ${id} is not a species of this zone`);
    }
    checkDensityAt(region, rw, zoneSpecies, problems);
  });
  checkDensitySetsPresent(regions, zoneSpecies, w, problems);
  if (kind === 'channel') {
    checkChannelRegions(zone, regions, w, problems);
  } else regions.forEach((region, i) => {
    // The last region must catch every remaining point in the water, and only the last one may be open-ended.
    const band = isObj(region.shoreBand) ? region.shoreBand : null;
    const openEnded = band !== null && Array.isArray(band.distM) && band.distM[1] === null;
    const isLast = i === regions.length - 1;
    if (isLast && !(openEnded && band.reedArcsOnly === false && band.distM[0] !== undefined)) {
      problems.push(`${w}.habitats.regions: the last region must be a shoreBand with reedArcsOnly false and distM ending in null`);
    }
    if (!isLast && openEnded) problems.push(`${w}.habitats.regions.${region.id}: only the last region may end in null`);
  });
  for (const id of zoneSpecies) {
    if (!present.has(id)) problems.push(`${w}.habitats: ${id} has no density above zero anywhere, so it could never bite`);
  }
  checkReedBandsNotShadowed(zone, arcs, regions, w, problems);
}

const LAKE_SHAPES = ['circle', 'shoreBand'];
const CHANNEL_SHAPES = ['strip', 'rect'];

/**
 * strip { nM: [from, to] } and rect { sM, nM } regions of a channel (docs/design/phase-6-river-step0.md
 * section 1): half-open ranges, inside the channel.
 */
function checkChannelShape(zone, region, rw, problems) {
  const c = validChannel(zone.world);
  if (region.strip !== undefined && checkObject(region.strip, `${rw}.strip`, { nM: SKIP }, problems)) {
    const err = spanIn(0, c ? c.widthM : Infinity)(region.strip.nM);
    if (err) problems.push(`${rw}.strip.nM: ${err}`);
  }
  if (region.rect !== undefined && checkObject(region.rect, `${rw}.rect`, { sM: SKIP, nM: SKIP }, problems)) {
    const sErr = spanIn(0, c ? c.lengthM : Infinity)(region.rect.sM);
    const nErr = spanIn(0, c ? c.widthM : Infinity)(region.rect.nM);
    if (sErr) problems.push(`${rw}.rect.sM: ${sErr}`);
    if (nErr) problems.push(`${rw}.rect.nM: ${nErr}`);
  }
}

/** Rule 5 for a channel: the strips cover [0, widthM] and the last region is a strip. */
function checkChannelRegions(zone, regions, w, problems) {
  const last = regions[regions.length - 1];
  if (!isObj(last) || last.strip === undefined) problems.push(`${w}.habitats.regions: the last region of a channel must be a strip`);
  const c = validChannel(zone.world);
  if (!c) return;
  const spans = regions
    .filter((r) => isObj(r) && isObj(r.strip) && spanIn(0, c.widthM)(r.strip.nM) === null)
    .map((r) => r.strip.nM)
    .sort((a, b) => a[0] - b[0]);
  let covered = 0;
  for (const [from, to] of spans) {
    if (from > covered) break;
    covered = Math.max(covered, to);
  }
  if (covered < c.widthM) problems.push(`${w}.habitats.regions: the strips must cover nM [0, ${c.widthM}] of the channel; nM ${covered} is not covered`);
}

// ---- density sets by time of day (Phase 6), docs/content/world/day-night-weather.md section 4, rule 3
/** The density set every period may use: the plain `density` of each region. */
export const DENSITY_SET_BASE = 'base';

/**
 * regions[].densityAt overrides the density of some species in a named set; a species a set does
 * not list keeps its plain density. Set ids are snake_case and not "base"; species are the zone's;
 * values are in [0, 10].
 */
function checkDensityAt(region, rw, zoneSpecies, problems) {
  if (region.densityAt === undefined) return;
  const dw = `${rw}.densityAt`;
  if (!isObj(region.densityAt)) {
    problems.push(`${dw}: must be an object of density set id to densities`);
    return;
  }
  for (const [set, densities] of Object.entries(region.densityAt)) {
    if (snakeId(set) || set === DENSITY_SET_BASE) problems.push(`${dw}: "${set}" is not a valid density set id (snake_case, not "${DENSITY_SET_BASE}")`);
    if (!isObj(densities)) {
      problems.push(`${dw}.${set}: must be an object of species id to fish per 100 square metres`);
      continue;
    }
    for (const [id, v] of Object.entries(densities)) {
      if (!zoneSpecies.includes(id)) problems.push(`${dw}.${set}: ${id} is not a species of this zone`);
      const error = inRange(0, 10)(v);
      if (error) problems.push(`${dw}.${set}.${id}: ${error}`);
    }
  }
}

/** Density of a species in a set, as the server reads it: the override if the set has one, else the plain density. */
export function densityIn(region, set, speciesId) {
  const override = set === DENSITY_SET_BASE || !isObj(region.densityAt) || !isObj(region.densityAt[set]) ? undefined : region.densityAt[set][speciesId];
  return override !== undefined ? override : isObj(region.density) ? region.density[speciesId] : undefined;
}

/** Density set ids of a zone's regions other than base, sorted. */
export function densitySetsOf(zone) {
  const sets = new Set();
  const regions = isObj(zone) && isObj(zone.habitats) && Array.isArray(zone.habitats.regions) ? zone.habitats.regions : [];
  for (const r of regions) if (isObj(r) && isObj(r.densityAt)) for (const set of Object.keys(r.densityAt)) sets.add(set);
  return [...sets].sort();
}

/** In every set, every species of the zone lives somewhere, or it could never bite in that period. */
function checkDensitySetsPresent(regions, zoneSpecies, w, problems) {
  const sets = new Set();
  for (const r of regions) if (isObj(r) && isObj(r.densityAt)) for (const set of Object.keys(r.densityAt)) sets.add(set);
  for (const set of [...sets].sort()) {
    for (const id of zoneSpecies) {
      const somewhere = regions.some((r) => {
        const v = isObj(r) ? densityIn(r, set, id) : undefined;
        return isNum(v) && v > 0;
      });
      if (!somewhere) problems.push(`${w}.habitats: ${id} has no density above zero anywhere in density set ${set}, so it could never bite then`);
    }
  }
}

/** Step of the angle sweep in checkReedBandsNotShadowed, degrees. Mirrored by the server loader. */
export const REED_SHADOW_STEP_DEG = 0.05;

/**
 * Regions are matched first-match-wins, so a region listed before a reed-only band takes
 * whatever part of the band it overlaps. Reject data where that happens: the whole band
 * [from, to) of every reed arc must belong to the reed band.
 *
 * Earlier shore bands are checked exactly (their distance ranges must not overlap). Earlier
 * circles are checked by sweeping the arc's angle in REED_SHADOW_STEP_DEG steps; at each angle
 * the band is a straight radial segment and its distance to the circle centre is computed
 * exactly. Between two samples a point of the segment moves about as far as the chord between
 * them, and the chord is largest at one of the two ends (it is affine in the shore distance),
 * so the segment must clear the circle by that larger end chord as well (about 0.06 m for the
 * MVP lake). The check can only err towards rejecting.
 */
function checkReedBandsNotShadowed(zone, arcs, regions, w, problems) {
  const world = zone.world;
  const lakeOk = isObj(world) && isObj(world.lake) && [world.lake.centerX, world.lake.centerZ].every(isNum) && pos(world.lake.radiusX) === null && pos(world.lake.radiusZ) === null;
  if (!lakeOk || arcs.length === 0) return;
  const { centerX, centerZ, radiusX: rx, radiusZ: rz } = world.lake;
  const shoreRadius = (t) => (rx * rz) / Math.hypot(rz * Math.cos(t), rx * Math.sin(t));
  const bandOf = (r) => {
    const d = isObj(r) && isObj(r.shoreBand) ? r.shoreBand.distM : null;
    if (!Array.isArray(d) || d.length !== 2 || !isNum(d[0]) || !(d[1] === null || isNum(d[1]))) return null;
    return { from: d[0], to: d[1] === null ? Infinity : d[1], reedArcsOnly: r.shoreBand.reedArcsOnly === true };
  };
  // Ends of the radial segment of the band at angle deg, as [inner, outer] points.
  const segment = (deg, band) => {
    const t = (deg * Math.PI) / 180;
    const s = shoreRadius(t);
    const r1 = Math.max(0, s - band.to);
    const r2 = Math.max(0, s - band.from);
    const ux = Math.cos(t), uz = Math.sin(t);
    return { ux, uz, r1, r2, a: [centerX + r1 * ux, centerZ + r1 * uz], b: [centerX + r2 * ux, centerZ + r2 * uz] };
  };
  regions.forEach((region, i) => {
    const band = bandOf(region);
    if (!band || !band.reedArcsOnly) return;
    for (const earlier of regions.slice(0, i)) {
      const other = bandOf(earlier);
      if (other && other.from < band.to && band.from < other.to) {
        problems.push(`${w}.habitats.regions.${region.id}: ${earlier.id} is listed first and its shoreBand overlaps distM ${band.from}-${band.to}, so it takes the reed band`);
        continue;
      }
      const c = isObj(earlier) ? earlier.circle : null;
      if (!isObj(c) || !isNum(c.x) || !isNum(c.z) || !isNum(c.radiusM)) continue;
      for (const arc of arcs) {
        const span = (((arc.toDeg - arc.fromDeg) % 360) + 360) % 360;
        const steps = Math.max(1, Math.ceil(span / REED_SHADOW_STEP_DEG));
        let prev = null;
        let hit = null;
        for (let k = 0; k <= steps && hit === null; k++) {
          const deg = arc.fromDeg + (span * k) / steps;
          const seg = segment(deg, band);
          let slack = 0;
          if (prev) slack = Math.max(Math.hypot(seg.a[0] - prev.a[0], seg.a[1] - prev.a[1]), Math.hypot(seg.b[0] - prev.b[0], seg.b[1] - prev.b[1]));
          prev = seg;
          const px = c.x - centerX, pz = c.z - centerZ;
          const along = Math.min(seg.r2, Math.max(seg.r1, px * seg.ux + pz * seg.uz));
          const gap = Math.hypot(px - along * seg.ux, pz - along * seg.uz) - c.radiusM;
          if (gap < slack) hit = deg % 360;
        }
        if (hit !== null) {
          problems.push(`${w}.habitats.regions.${region.id}: ${earlier.id} is listed first and its circle covers part of the reed band of ${arc.id} (near ${hit.toFixed(2)} deg, distM ${band.from}-${band.to})`);
        }
      }
    }
  });
}

/**
 * Which geometry a world has: 'lake', 'channel', or null when it does not have exactly one of the
 * two keys (rule 1 of docs/design/phase-6-river-step0.md section 2; checkWorld reports it).
 */
function worldKind(world) {
  if (!isObj(world)) return null;
  const kinds = ['lake', 'channel'].filter((key) => world[key] !== undefined);
  return kinds.length === 1 ? kinds[0] : null;
}

/** [lo, hi] with min <= lo < hi <= max; an error string or null. */
const spanIn = (min, max) => (v) =>
  Array.isArray(v) && v.length === 2 && isNum(v[0]) && isNum(v[1]) && v[0] >= min && v[0] < v[1] && v[1] <= max
    ? null
    : `must be [from, to] with ${min} <= from < to <= ${max}`;

/** The channel shape when it is valid enough to measure against, else null. */
function validChannel(world) {
  const c = isObj(world) ? world.channel : undefined;
  return isObj(c) && isNum(c.originX) && isNum(c.originZ) && pos(c.lengthM) === null && pos(c.widthM) === null ? c : null;
}

/** Channel world rules 2 and 3: walkNM n0 < n1 <= 0, solids with unique ids inside the channel. Returns whether the geometry is usable. */
function checkChannelWorld(world, w, problems) {
  checkObject(world, `${w}.world`, { channel: SKIP, walkNM: SKIP, solids: SKIP, spawnPoints: SKIP }, problems);
  checkObject(world.channel, `${w}.world.channel`, { originX: finite, originZ: finite, lengthM: pos, widthM: pos }, problems);
  const c = validChannel(world);
  const walk = world.walkNM;
  const walkOk = Array.isArray(walk) && walk.length === 2 && isNum(walk[0]) && isNum(walk[1]) && walk[0] < walk[1] && walk[1] <= 0;
  if (!walkOk) problems.push(`${w}.world.walkNM: must be [n0, n1] with n0 < n1 <= 0`);
  let solidsOk = true;
  if (world.solids !== undefined) {
    const before = problems.length;
    checkList(world.solids, `${w}.world.solids`, problems, (solid, sw) => {
      if (!checkObject(solid, sw, { id: snakeId, rect: SKIP }, problems)) return;
      if (!checkObject(solid.rect, `${sw}.rect`, { sM: SKIP, nM: SKIP }, problems)) return;
      const sErr = c ? spanIn(0, c.lengthM)(solid.rect.sM) : null;
      const nErr = c ? spanIn(0, c.widthM)(solid.rect.nM) : null;
      if (sErr) problems.push(`${sw}.rect.sM: ${sErr} (inside the channel)`);
      if (nErr) problems.push(`${sw}.rect.nM: ${nErr} (inside the channel)`);
    }, { min: 0 });
    solidsOk = problems.length === before;
  }
  return c !== null && walkOk && solidsOk;
}

function checkWorld(zone, w, problems) {
  const world = zone.world;
  if (!isObj(world)) {
    problems.push(`${w}.world: must be an object`);
    return;
  }
  const kind = worldKind(world);
  if (kind === null) {
    problems.push(`${w}.world: needs exactly one of lake, channel`);
    return;
  }
  let geometryOk;
  if (kind === 'lake') {
    checkObject(world, `${w}.world`, { lake: SKIP, shoreBandM: pos, spawnPoints: SKIP }, problems);
    const lakeOk = checkObject(world.lake, `${w}.world.lake`, { centerX: finite, centerZ: finite, radiusX: pos, radiusZ: pos }, problems);
    geometryOk = lakeOk && pos(world.shoreBandM) === null && [world.lake.centerX, world.lake.centerZ].every(isNum) && pos(world.lake.radiusX) === null && pos(world.lake.radiusZ) === null;
  } else {
    geometryOk = checkChannelWorld(world, w, problems);
  }
  if (!Array.isArray(world.spawnPoints)) {
    problems.push(`${w}.world.spawnPoints: must be a list`);
    return;
  }
  if (Number.isInteger(zone.maxPlayers) && world.spawnPoints.length < zone.maxPlayers) {
    problems.push(`${w}.world.spawnPoints: needs at least maxPlayers (${zone.maxPlayers}) points`);
  }
  const seen = new Set();
  world.spawnPoints.forEach((point, i) => {
    const pw = `${w}.world.spawnPoints.#${i}`;
    if (!checkObject(point, pw, { x: finite, z: finite, yaw: finite }, problems)) return;
    if (!isNum(point.x) || !isNum(point.z)) return;
    const key = `${point.x},${point.z}`;
    if (seen.has(key)) problems.push(`${pw}: duplicate position`);
    seen.add(key);
    // Rule 6: every spawn point is walkable.
    if (geometryOk && !isWalkable(world, point.x, point.z)) problems.push(`${pw}: is not on the walkable shore band`);
  });
}

function checkMovement(zone, w, problems) {
  if (!checkObject(zone.movement, `${w}.movement`, { walkSpeedMs: pos, runSpeedMs: pos }, problems)) return;
  const { walkSpeedMs, runSpeedMs } = zone.movement;
  if (isNum(walkSpeedMs) && isNum(runSpeedMs) && runSpeedMs < walkSpeedMs) problems.push(`${w}.movement.runSpeedMs: must not be below walkSpeedMs`);
  // Typo guard: nobody runs faster than a sprinter.
  if (isNum(runSpeedMs) && runSpeedMs > 12) problems.push(`${w}.movement.runSpeedMs: must be <= 12`);
}

export function validateZones(file, speciesIds) {
  const problems = [];
  if (!checkHeader(file, 'zones', problems)) return problems;
  for (const key of Object.keys(file)) {
    if (!['balanceStatus', 'playtestedOn', 'source', 'note', 'zones'].includes(key)) problems.push(`zones: unknown key "${key}"`);
  }
  let mvpZones = 0;
  checkList(file.zones, 'zones', problems, (zone, w) => {
    checkObject(zone, w, zoneSpec, problems);
    if (zone.inMvp === true) mvpZones++;
    const checkSet = (list, name, isKnown) => {
      if (!Array.isArray(list) || list.length === 0) {
        problems.push(`${w}.${name}: must be a non-empty list`);
        return;
      }
      if (new Set(list).size !== list.length) problems.push(`${w}.${name}: has duplicates`);
      for (const entry of list) if (!isKnown(entry)) problems.push(`${w}.${name}: unknown value ${JSON.stringify(entry)}`);
    };
    checkSet(zone.methods, 'methods', (m) => METHODS.includes(m));
    // Joining a room always starts with the float (PLAN.md 16): the client picks methods[0].
    if (Array.isArray(zone.methods) && zone.methods.length > 0 && zone.methods[0] !== 'float') {
      problems.push(`${w}.methods: the first method must be "float", the default when a player joins`);
    }
    if (zone.baits !== undefined) checkSet(zone.baits, 'baits', (b) => snakeId(b) === null);
    checkSet(zone.species, 'species', (s) => speciesIds.has(s));
    checkWorld(zone, w, problems);
    checkMovement(zone, w, problems);
    checkHabitats(zone, w, problems);
    checkJournalHints(zone, w, problems);
  });
  // The MVP is exactly one freshwater lake (PLAN.md 3.2).
  if (mvpZones !== 1) problems.push(`zones: exactly one zone must be marked inMvp, found ${mvpZones}`);
  return problems;
}

// ---------------------------------------------------------------- fishing
const fightSpec = {
  slackTensionN: pos,
  landDistanceM: pos,
  minDistanceM: pos,
  landStaminaMax: fraction,
  reviveStamina: fraction,
  staminaFloor: fraction,
  exhaustedMult: nonNeg,
  effortDrain: nonNeg,
  tensionDrain: nonNeg,
  recoverPerS: nonNeg,
  waterDragPerKg: pos,
  waterDragBase: nonNeg,
  addedMassFactor: atLeast(1),
  addedMassBase: nonNeg,
  boltCooldownS: nonNeg,
  lateralSpeedMs: nonNeg,
  maxPhiRad: pos,
  hookSetTensionN: pos,
  hookSetMaxForceFraction: fraction,
  hookGraceS: nonNeg,
  slackDecay: pos,
  tellMult: nonNeg,
  hookSetMarginM: nonNeg,
  tellCooldownMarginS: nonNeg,
  lateralMinRadiusM: pos,
};

// The server's tick rate (services/server/internal/session TickRateHz). Every session duration must be a whole
// number of ticks at this rate; the server checks again against its real rate when it loads the data
// (gamedata.Fishing.SessionTicks).
export const SESSION_TICK_HZ = 30;

// Presence and seat keeping, docs/design/phase-4-multiplayer.md section 7.
const sessionSpec = {
  // A fight runs only while a PlayerMove arrived this recently. Above a few ticks, below a felt stall.
  presentLeaseS: inRange(0.2, 2),
  // After this long without a PlayerMove the player shows as away and may be taken over.
  awayAfterS: inRange(1, 10),
  // After this long without any message (Ping included; the client pings every second) the player is lost.
  lostAfterS: inRange(2, 30),
  // How long a lost player's seat is kept.
  reconnectGraceS: inRange(5, 300),
  // How long a connected player who sends no PlayerMove (hidden tab) keeps their seat.
  hiddenSeatS: inRange(30, 3600),
};

function checkSession(session, problems) {
  if (!checkObject(session, 'fishing.session', sessionSpec, problems)) return;
  for (const key of Object.keys(sessionSpec)) {
    const v = session[key];
    if (!isNum(v)) continue;
    const ticks = v * SESSION_TICK_HZ;
    if (Math.abs(ticks - Math.round(ticks)) > 1e-9) {
      problems.push(`fishing.session.${key}: ${v} s is not a whole number of ticks at ${SESSION_TICK_HZ} Hz`);
    }
  }
  const { presentLeaseS, awayAfterS, lostAfterS } = session;
  if (isNum(presentLeaseS) && isNum(awayAfterS) && presentLeaseS >= awayAfterS) {
    problems.push('fishing.session.presentLeaseS: must be below awayAfterS');
  }
  if (isNum(awayAfterS) && isNum(lostAfterS) && awayAfterS >= lostAfterS) {
    problems.push('fishing.session.awayAfterS: must be below lostAfterS');
  }
}

// ---- world clock and weather (Phase 6), docs/content/world/day-night-weather.md section 4.
// Rule numbers below are the ones of that section. Tick checks use SESSION_TICK_HZ; the server checks
// again against its real rate (gamedata.WorldClock.Ticks, gamedata.Weather.Ticks).

/** Weather states the client can draw; the same set as WeatherKind in packages/game-protocol. */
export const WEATHER_KINDS = ['clear', 'overcast', 'rain'];
/** Seconds in a UTC day; weather slots tile the day exactly. */
const SECONDS_PER_DAY = 86400;
const TICK_EPS = 1e-9;

/** Problem text when seconds is not a whole number of ticks at SESSION_TICK_HZ, else null. */
function wholeTicks(seconds) {
  const ticks = seconds * SESSION_TICK_HZ;
  return Math.abs(ticks - Math.round(ticks)) > TICK_EPS ? `${seconds} s is not a whole number of ticks at ${SESSION_TICK_HZ} Hz` : null;
}

function checkWorldClock(clock, problems) {
  const w = 'fishing.worldClock';
  const ok = checkObject(clock, w, {
    // Rule 1.
    dayLengthS: intIn(120, 7200),
    originUnixS: (v) => (Number.isSafeInteger(v) ? null : 'must be an integer'),
    blendS: inRange(5, 600),
    resyncDriftS: inRange(0, 5, { openLo: true }),
    periods: SKIP,
  }, problems);
  if (!ok) return;
  // Rule 6.
  for (const key of ['dayLengthS', 'blendS', 'resyncDriftS']) {
    if (!isNum(clock[key])) continue;
    const error = wholeTicks(clock[key]);
    if (error) problems.push(`${w}.${key}: ${error}`);
  }
  const day = Number.isInteger(clock.dayLengthS) ? clock.dayLengthS : null;
  const blend = isNum(clock.blendS) ? clock.blendS : null;
  // Rule 2.
  const fracs = [];
  checkList(clock.periods, `${w}.periods`, problems, (period, pw) => {
    checkObject(period, pw, { id: snakeId, nameVi: str, startFrac: (v) => (isNum(v) && v >= 0 && v < 1 ? null : 'must be a number in [0, 1)'), fish: snakeId }, problems);
    fracs.push({ pw, frac: isNum(period.startFrac) && period.startFrac >= 0 && period.startFrac < 1 ? period.startFrac : null });
  });
  if (fracs.length === 0) return;
  if (fracs[0].frac !== null && fracs[0].frac !== 0) problems.push(`${fracs[0].pw}.startFrac: the first period must start at 0`);
  fracs.forEach(({ pw, frac }, i) => {
    if (frac === null) return;
    const prev = i > 0 ? fracs[i - 1].frac : null;
    if (i > 0 && prev !== null && !(frac > prev)) problems.push(`${pw}.startFrac: must be above the previous period's startFrac`);
    if (day !== null) {
      const ticks = frac * day * SESSION_TICK_HZ;
      if (Math.abs(ticks - Math.round(ticks)) > TICK_EPS) problems.push(`${pw}.startFrac: starts at ${frac * day} s, not a whole number of ticks at ${SESSION_TICK_HZ} Hz`);
    }
    const next = i + 1 < fracs.length ? fracs[i + 1].frac : 1;
    if (day !== null && blend !== null && next !== null && next > frac && (next - frac) * day < 2 * blend - TICK_EPS) {
      problems.push(`${pw}: lasts ${((next - frac) * day).toFixed(3)} s, less than twice worldClock.blendS (${blend} s)`);
    }
  });
}

/** True when every state can reach every other one through transitions of positive weight. */
function irreducible(states) {
  const ids = states.map((s) => s.id);
  const reach = (from) => {
    const seen = new Set([from]);
    const stack = [from];
    while (stack.length > 0) {
      const id = stack.pop();
      const s = states.find((x) => x.id === id);
      for (const [to, weight] of Object.entries(isObj(s?.next) ? s.next : {})) {
        if (isNum(weight) && weight > 0 && ids.includes(to) && !seen.has(to)) {
          seen.add(to);
          stack.push(to);
        }
      }
    }
    return seen;
  };
  return ids.every((id) => reach(id).size === ids.length);
}

function checkWeather(weather, problems) {
  const w = 'fishing.weather';
  const ok = checkObject(weather, w, {
    slotS: (v) => (Number.isInteger(v) && v > 0 && SECONDS_PER_DAY % v === 0 ? null : `must be a whole number of seconds that divides ${SECONDS_PER_DAY}`),
    blendS: inRange(0, 3600, { openLo: true }),
    states: SKIP,
  }, problems);
  if (!ok) return;
  // Rule 6.
  for (const key of ['slotS', 'blendS']) {
    if (!isNum(weather[key])) continue;
    const error = wholeTicks(weather[key]);
    if (error) problems.push(`${w}.${key}: ${error}`);
  }
  // Rule 5: a blend must finish well inside its slot.
  if (isNum(weather.slotS) && isNum(weather.blendS) && weather.slotS < 4 * weather.blendS) problems.push(`${w}.slotS: must be at least 4 times blendS`);
  const states = [];
  const ids = checkList(weather.states, `${w}.states`, problems, (state, sw) => {
    checkObject(state, sw, {
      id: oneOf(WEATHER_KINDS),
      nameVi: str,
      next: SKIP,
      intensity: (v) => (v === undefined ? null : boundedRange(0, 1, { openLo: true })(v)),
    }, problems);
    states.push(state);
  });
  states.forEach((state) => {
    const nw = `${w}.states.${state.id}.next`;
    if (!isObj(state.next) || Object.keys(state.next).length === 0) {
      problems.push(`${nw}: must be an object of state id to weight`);
      return;
    }
    let sum = 0;
    for (const [to, weight] of Object.entries(state.next)) {
      if (!ids.has(to)) problems.push(`${nw}: ${to} is not a state of the weather`);
      if (!isNum(weight) || !(weight > 0)) problems.push(`${nw}.${to}: must be a number > 0`);
      else sum += weight;
    }
    if (Math.abs(sum - 1) > TICK_EPS) problems.push(`${nw}: weights sum to ${sum}, not 1`);
  });
  if (states.length > 0 && !irreducible(states)) problems.push(`${w}.states: every state must be reachable from every other one`);
}

// Fishing methods (docs/design/phase-6-bottom-fishing.md section 3, rule 2). bell is read by the
// client's bell only (bell.mjs); the server ignores it.
const methodSpecs = {
  // plungeCueDepthM and surfaceCueM are read by the client only (docs/design/phase-6-snakehead.md
  // section 2): the float sounds "plunge" when its dy goes below -plungeCueDepthM and "surface"
  // when it comes back above -surfaceCueM after that. The server ignores them.
  float: { nameVi: str, plungeCueDepthM: pos, surfaceCueM: pos },
  bottom: { nameVi: str, maxTipDeflectM: pos, bell: SKIP },
};

function checkMethods(methods, problems) {
  if (!isObj(methods)) {
    problems.push('fishing.methods: must be an object');
    return;
  }
  for (const key of Object.keys(methods)) {
    if (!(key in methodSpecs)) problems.push(`fishing.methods: unknown key "${key}"`);
  }
  if (!isObj(methods.float)) problems.push('fishing.methods.float: is required; every other method comes on top of it');
  for (const [id, spec] of Object.entries(methodSpecs)) {
    if (methods[id] !== undefined) checkObject(methods[id], `fishing.methods.${id}`, spec, problems);
  }
  if (isObj(methods.float) && isNum(methods.float.plungeCueDepthM) && isNum(methods.float.surfaceCueM) && !(methods.float.surfaceCueM < methods.float.plungeCueDepthM)) {
    problems.push('fishing.methods.float.surfaceCueM: must be below plungeCueDepthM');
  }
  if (isObj(methods.bottom)) {
    checkObject(methods.bottom.bell, 'fishing.methods.bottom.bell', { strokeM: pos, heavyM: pos, clunkSpeedMs: pos, maxStrokesPerS: pos }, problems);
  }
}

export function validateFishing(file) {
  const problems = [];
  if (!checkHeader(file, 'fishing', problems)) return problems;
  for (const key of Object.keys(file)) {
    if (!['balanceStatus', 'playtestedOn', 'source', 'note', 'simulation', 'cast', 'bite', 'methods', 'fight', 'input', 'limits', 'fishAi', 'session', 'worldClock', 'weather'].includes(key)) {
      problems.push(`fishing: unknown key "${key}"`);
    }
  }
  // The fight model was tuned at 60 steps per second; much coarser steps make the line spring unstable.
  checkObject(file.simulation, 'fishing.simulation', { stepHz: intIn(30, 240) }, problems);
  // cooldownS is the minimum time between the end of one cast and the start of the next.
  checkObject(file.cast, 'fishing.cast', { flightS: pos, cooldownS: nonNeg }, problems);
  checkObject(file.bite, 'fishing.bite', { leadInS: nonNeg, strikeGraceS: nonNeg, settleS: pos }, problems);
  // The rod tip settles for settleS at the end of a bottom bite too (rule 4).
  if (isObj(file.bite) && isNum(file.bite.settleS) && !atLeastMinTicks(file.bite.settleS)) {
    problems.push(`fishing.bite.settleS: ${file.bite.settleS} s is shorter than ${BOTTOM_MIN_SEGMENT_TICKS} ticks at ${SESSION_TICK_HZ} Hz`);
  }
  checkMethods(file.methods, problems);
  // How far one ReelInput message may turn the drag, in clicks.
  checkObject(file.input, 'fishing.input', { maxDragStepsPerMessage: intIn(1, 50) }, problems);
  // A fight nobody is playing must end: after this long the hook is lost.
  checkObject(file.limits, 'fishing.limits', { maxFightS: atLeast(60) }, problems);
  checkSession(file.session, problems);
  checkWorldClock(file.worldClock, problems);
  checkWeather(file.weather, problems);
  if (checkObject(file.fishAi, 'fishing.fishAi', {
    stepHz: intIn(1, 10),
    activeRadiusM: inRange(8, 25),
    maxFishPerBait: intIn(8, 500),
    landingSettleS: inRange(0, 15),
    inspectDistM: inRange(0, 2, { openLo: true }),
    roamTurnEveryS: inRange(1, 60),
    // P8 (docs/content/fish-ai/crowding.md): the time constant with which the fish count in water
    // shared by two or more settled baits returns to its density integral. The server divides by
    // it; below 1 s it would create or remove most of that water's fish in one step.
    crowdBalanceTauS: inRange(1, 600),
    signs: SKIP,
  }, problems)) {
    const signsOk = checkObject(file.fishAi.signs, 'fishing.fishAi.signs', {
      viewM: inRange(10, 100),
      // A player also receives signs this close to their own float, however far they cast:
      // that water is what the float zoom shows.
      floatViewM: inRange(0, 15),
      jitterM: inRange(0, 3),
      normalIntensity: fraction,
      spookIntensity: fraction,
      maxSpookSignsPerEvent: intIn(0, 4),
    }, problems);
    if (signsOk && isNum(file.fishAi.signs.normalIntensity) && isNum(file.fishAi.signs.spookIntensity) && file.fishAi.signs.normalIntensity >= file.fishAi.signs.spookIntensity) {
      problems.push('fishing.fishAi.signs.normalIntensity: must be below spookIntensity');
    }
  }
  if (checkObject(file.fight, 'fishing.fight', fightSpec, problems)) {
    const f = file.fight;
    if (isNum(f.landStaminaMax) && isNum(f.reviveStamina) && f.reviveStamina <= f.landStaminaMax) {
      problems.push('fishing.fight.reviveStamina: must be above landStaminaMax');
    }
    if (isNum(f.landDistanceM) && isNum(f.minDistanceM) && f.landDistanceM <= f.minDistanceM) {
      problems.push('fishing.fight.landDistanceM: must be above minDistanceM');
    }
    if (isNum(f.maxPhiRad) && f.maxPhiRad >= Math.PI / 2) problems.push('fishing.fight.maxPhiRad: must be below a quarter turn');
  }
  if (isObj(file.bite) && isNum(file.bite.strikeGraceS) && file.bite.strikeGraceS > 0.5) {
    problems.push('fishing.bite.strikeGraceS: must be <= 0.5');
  }
  // The float settles for settleS after the take; a grace longer than that could never be used.
  if (isObj(file.bite) && isNum(file.bite.strikeGraceS) && isNum(file.bite.settleS) && file.bite.strikeGraceS > file.bite.settleS) {
    problems.push('fishing.bite.strikeGraceS: must not exceed settleS');
  }
  return problems;
}

// ---------------------------------------------------------------- progression
// Weight classes and journal stamps, docs/design/phase-5-journal.md section 2.
const MAX_STAMP_COUNT = 1_000_000;

const classSpec = {
  id: snakeId,
  nameVi: str,
  nameEn: str,
  fromFrac: (v) => (isNum(v) && v >= 0 && v < 1 ? null : 'must be a number in [0, 1)'),
  highlight: bool,
};

export function validateProgression(file, speciesIds) {
  const problems = [];
  if (!checkHeader(file, 'progression', problems)) return problems;
  for (const key of Object.keys(file)) {
    if (!['balanceStatus', 'playtestedOn', 'source', 'note', 'weightClasses', 'stamps'].includes(key)) problems.push(`progression: unknown key "${key}"`);
  }
  let previous = null;
  const classIds = checkList(file.weightClasses, 'progression.weightClasses', problems, (c, w) => {
    checkObject(c, w, classSpec, problems);
    if (!isNum(c.fromFrac)) return;
    if (previous === null && c.fromFrac !== 0) problems.push(`${w}.fromFrac: the first class must start at 0`);
    if (previous !== null && !(c.fromFrac > previous)) problems.push(`${w}.fromFrac: must be above the previous class's fromFrac`);
    previous = c.fromFrac;
  }, { min: 2 });

  checkList(file.stamps, 'progression.stamps', problems, (stamp, w) => {
    checkObject(stamp, w, { id: snakeId, nameVi: str, nameEn: str, when: SKIP }, problems);
    const when = stamp.when;
    const ww = `${w}.when`;
    if (!checkObject(when, ww, { species: SKIP, speciesAll: SKIP, minCount: SKIP, minClass: SKIP }, problems)) return;
    const hasOne = when.species !== undefined;
    const hasAll = when.speciesAll !== undefined;
    if (hasOne === hasAll) problems.push(`${ww}: needs exactly one of species, speciesAll`);
    if (hasOne && !(typeof when.species === 'string' && speciesIds.has(when.species))) {
      problems.push(`${ww}.species: unknown species ${JSON.stringify(when.species)}`);
    }
    if (hasAll) {
      if (!Array.isArray(when.speciesAll) || when.speciesAll.length === 0) {
        problems.push(`${ww}.speciesAll: must be a non-empty list of species ids`);
      } else {
        if (new Set(when.speciesAll).size !== when.speciesAll.length) problems.push(`${ww}.speciesAll: has duplicates`);
        for (const id of when.speciesAll) if (!speciesIds.has(id)) problems.push(`${ww}.speciesAll: unknown species ${JSON.stringify(id)}`);
      }
    }
    if (when.minCount !== undefined) {
      const error = intIn(1, MAX_STAMP_COUNT)(when.minCount);
      if (error) problems.push(`${ww}.minCount: ${error}`);
    }
    if (when.minClass !== undefined && !classIds.has(when.minClass)) {
      problems.push(`${ww}.minClass: unknown weight class ${JSON.stringify(when.minClass)}`);
    }
  }, { min: 0 });
  return problems;
}

/** Whole grams of a species' weight range, rounded the way the server rounds a landed fish. */
export function speciesRangeG(species) {
  return [Math.round(species.weightKg[0] * 1000), Math.round(species.weightKg[1] * 1000)];
}

/**
 * Index into classes of the class of a fish of weightG grams. Mirrored operation for operation
 * by gamedata.ClassOf in the server: frac = (w - min) / (max - min), clamped to [0, 1]; the
 * highest class whose fromFrac <= frac. A species whose range is a single gram is all lowest class.
 */
export function classIndexOf(classes, [minG, maxG], weightG) {
  let frac = 0;
  if (maxG > minG) frac = Math.min(1, Math.max(0, (weightG - minG) / (maxG - minG)));
  let index = 0;
  classes.forEach((c, i) => {
    if (c.fromFrac <= frac) index = i;
  });
  return index;
}

/** Smallest whole gram that reaches class index ci. Mirrored by gamedata.ClassFloorG. */
export function classFloorG(classes, rangeG, ci) {
  const [minG, maxG] = rangeG;
  if (ci <= 0 || maxG <= minG) return ci <= 0 ? minG : maxG + 1;
  let w = Math.min(maxG, Math.max(minG, Math.ceil(minG + classes[ci].fromFrac * (maxG - minG))));
  while (w > minG && classIndexOf(classes, rangeG, w - 1) >= ci) w--;
  while (w <= maxG && classIndexOf(classes, rangeG, w) < ci) w++;
  return w;
}

/** The stamp condition with its defaults filled in. */
function normalizeWhen(when, classes) {
  const out = {};
  if (when.species !== undefined) out.species = when.species;
  else out.speciesAll = [...when.speciesAll];
  out.minCount = when.minCount ?? 1;
  out.minClass = when.minClass ?? classes[0].id;
  return out;
}

/**
 * Snapshot of everything a stamp or a class depends on (design section 2, "only loosened").
 * Needs valid data.
 */
export function progressionLock(data) {
  const classes = data.progression.weightClasses;
  const floorsG = {};
  for (const sp of data.species.species) {
    const rangeG = speciesRangeG(sp);
    floorsG[sp.id] = Object.fromEntries(classes.map((c, i) => [c.id, classFloorG(classes, rangeG, i)]));
  }
  return {
    note: 'Generated by node packages/game-data/check.mjs --update-lock. Stamp and class conditions may only be loosened; tightening means editing this file by hand through /decision.',
    classOrder: classes.map((c) => c.id),
    floorsG,
    stamps: Object.fromEntries(data.progression.stamps.map((s) => [s.id, normalizeWhen(s.when, classes)])),
  };
}

/**
 * Problems where the current data is stricter than the lock: a player who earned a stamp or a
 * class under the locked data would lose it. Needs valid data; the lock is checked for shape.
 */
export function checkProgressionLock(lock, data) {
  if (!isObj(lock) || !Array.isArray(lock.classOrder) || !isObj(lock.floorsG) || !isObj(lock.stamps)) {
    return ['progression.lock: must have classOrder, floorsG and stamps'];
  }
  const problems = [];
  const now = progressionLock(data);
  const rank = new Map(now.classOrder.map((id, i) => [id, i]));
  // Locked classes must all remain, in the same relative order (new ones may be inserted).
  let last = -1;
  for (const id of lock.classOrder) {
    if (!rank.has(id)) {
      problems.push(`progression.lock: weight class ${id} disappeared`);
      continue;
    }
    if (rank.get(id) < last) problems.push(`progression.lock: weight class ${id} moved; the order of classes must not change`);
    last = Math.max(last, rank.get(id));
  }
  for (const [sp, floors] of Object.entries(lock.floorsG)) {
    if (!isObj(now.floorsG[sp])) {
      problems.push(`progression.lock: species ${sp} disappeared`);
      continue;
    }
    for (const [cls, g] of Object.entries(isObj(floors) ? floors : {})) {
      // The current lowest class is reached by every fish (weights below minG clamp into it), so
      // its floor, which is just minG, can rise without taking anything from anyone.
      if (cls === now.classOrder[0]) continue;
      const current = now.floorsG[sp][cls];
      if (current === undefined) continue; // reported as a missing class above
      if (current > g) problems.push(`progression.lock: ${sp} needs ${current} g for ${cls}, more than the locked ${g} g`);
    }
  }
  for (const [id, old] of Object.entries(lock.stamps)) {
    const cur = now.stamps[id];
    if (!cur) {
      problems.push(`progression.lock: stamp ${id} disappeared`);
      continue;
    }
    if (!isObj(old)) continue;
    // species: X is the same condition as speciesAll: [X]; the species a stamp needs may only shrink.
    const oldSet = old.species !== undefined ? [old.species] : Array.isArray(old.speciesAll) ? old.speciesAll : [];
    const curSet = cur.species !== undefined ? [cur.species] : cur.speciesAll;
    const extra = curSet.filter((s) => !oldSet.includes(s));
    if (extra.length > 0) {
      problems.push(`progression.lock: stamp ${id} now needs ${extra.join(', ')}, which the locked condition (${oldSet.join(', ')}) did not; the species of a stamp may only be removed`);
    }
    if (isNum(old.minCount) && cur.minCount > old.minCount) problems.push(`progression.lock: stamp ${id} minCount rose from ${old.minCount} to ${cur.minCount}`);
    if (typeof old.minClass === 'string' && rank.has(old.minClass) && rank.get(cur.minClass) > rank.get(old.minClass)) {
      problems.push(`progression.lock: stamp ${id} minClass rose from ${old.minClass} to ${cur.minClass}`);
    }
  }
  return problems;
}

/**
 * Bell boundary of a pull (docs/design/phase-6-bottom-fishing.md section 3): the bell turns heavy
 * when the pull reaches heavyM, which must happen in [windowStart - 0.2 s, windowStart] and at
 * least two ticks from both ends, so the heavy bell marks the opening of the window at every
 * sampling phase. Times are from the start of the pull; null when the rule holds.
 */
export const PULL_HEAVY_LEAD_S = 0.2;
export const PULL_HEAVY_MARGIN_TICKS = 2;
export function pullHeavyProblem(b, heavyM) {
  if (!(b.pullDepthM > heavyM)) return `pullDepthM ${b.pullDepthM} m never reaches the heavy bell (${heavyM} m) during the pull`;
  const touch = (b.pullS * heavyM) / b.pullDepthM;
  const lo = b.windowDelayS - PULL_HEAVY_LEAD_S;
  const hi = b.windowDelayS;
  const margin = PULL_HEAVY_MARGIN_TICKS / SESSION_TICK_HZ;
  if (touch < lo + margin - TICK_EPS || touch > hi - margin + TICK_EPS) {
    return `the pull reaches the heavy bell ${touch.toFixed(4)} s in, it must lie in [${(lo + margin).toFixed(4)}, ${(hi - margin).toFixed(4)}] (windowStart - ${PULL_HEAVY_LEAD_S} s .. windowStart, ${PULL_HEAVY_MARGIN_TICKS} ticks from each end)`;
  }
  return null;
}

/**
 * Bell cadence of a bottom bite (docs/content/techniques/bottom-fishing.md sections 2 and 3.3),
 * checked on the data alone so that `npm run validate` catches it before the Go vectors are
 * regenerated. bell.test.mjs checks the same rules on the sampled series (M1, M2); this is the
 * cheaper, earlier net. The Go loader ignores fishing.methods.bottom.bell, so these rules live here
 * only.
 *
 * - Quiet amplitude: the shallow moves before the window (tilapia taps, common carp knocks, grass
 *   carp twitch) stay light: their deepest point is below heavyM (by more than BELL_DEPTH_EPS_M), so
 *   no "keng" rings before the window opens. No margin is needed beyond that: the tip signal is
 *   linear between keyframes (BiteScript.PoseAt), so a tick sample is never deeper than the deepest
 *   keyframe; the client feeds the bell exactly the server's samples, one per tick (bellTrack.ts),
 *   never the per-frame interpolated tip; and bell.mjs decides heavy on dy interpolated linearly
 *   between two samples, which never goes past either sample. A lost snapshot only joins two
 *   segments, which is the same straight-line argument. BELL_DEPTH_EPS_M covers the rounding on
 *   the way: tip_dy is a float32 on the wire (about 2e-9 m at 3 cm) and the Go vectors store whole
 *   micrometres.
 * - Slow rise: the way back up of those moves rings strokes, it must not clunk: its speed is below
 *   clunkSpeedMs (by more than BELL_SPEED_EPS_MS). Sampling at the server tick never makes a slow
 *   segment faster (a tick across a corner averages two speeds), and a lost snapshot only averages
 *   more, so no margin is needed beyond the rounding.
 * - Clunk: the grass carp's slack rise (riseM / riseS) and the release of every species after the
 *   window (tilapia (takeDepthM + releaseKickM) / releaseS, common carp runDepthM / releaseS, grass
 *   carp pullDepthM / releaseS) are at least clunkSpeedMs * BELL_CLUNK_MARGIN. The rise is the
 *   grass carp's signature "cạch" (section 2). The release "cạch" is what the proposal tells for the
 *   tilapia ("giật muộn thì nghe cạch: mồi đã mất"); it is required of the two carps too, because a
 *   slow release would ring 25-55 strokes right after the window closes, which sounds like a new
 *   bite and invites a strike that can only miss.
 *
 * Why BELL_CLUNK_MARGIN (1.25, assumed): every segment lasts >= 3 ticks (rule 4), so a fast segment
 * keeps at least two whole ticks at its keyframe speed, and one lost snapshot still leaves one of
 * them whole. The server does drop frames to a peer whose queue is full (session/peer.go Send), and
 * the client then feeds the bell one longer segment that mixes fast ticks with the slower tick
 * next to them, at a lower speed. With the margin a merged segment of k fast ticks and one still
 * tick still clunks when k >= 4 (k / (k + 1) * 1.25 >= 1). It is a cushion for a few lost
 * snapshots in a row, not a bound derived from them; not playtested.
 * Returns the problems, empty when the rules hold.
 */
export const BELL_DEPTH_EPS_M = 1e-6;
export const BELL_SPEED_EPS_MS = 1e-4;
export const BELL_CLUNK_MARGIN = 1.25;
export function bellCadenceProblems(b, bell) {
  const problems = [];
  if (!isObj(b) || !isObj(bell) || !isNum(bell.heavyM) || !isNum(bell.clunkSpeedMs)) return problems;
  const quietBelow = bell.heavyM - BELL_DEPTH_EPS_M;
  const slowBelow = bell.clunkSpeedMs - BELL_SPEED_EPS_MS;
  const clunkMin = bell.clunkSpeedMs * BELL_CLUNK_MARGIN;
  /** @type {Array<[string, number]>} */ let quiet = [];
  /** @type {Array<[string, number]>} */ let slow = [];
  /** @type {Array<[string, number]>} */ let clunk = [];
  switch (b.kind) {
    case 'tap':
      quiet = [['tapDepthM[1]', b.tapDepthM?.[1]]];
      slow = [['tapDepthM[1] / tapUpS', b.tapDepthM?.[1] / b.tapUpS]];
      clunk = [['(takeDepthM + releaseKickM) / releaseS', (b.takeDepthM + b.releaseKickM) / b.releaseS]];
      break;
    case 'pull':
      quiet = [['knockDepthM', b.knockDepthM]];
      slow = [['knockDepthM / (knockS / 2)', b.knockDepthM / (b.knockS / 2)]];
      clunk = [['runDepthM / releaseS', b.runDepthM / b.releaseS]];
      break;
    case 'dropback':
      quiet = [['twitchM', b.twitchM]];
      slow = [['twitchM / (twitchS / 2)', b.twitchM / (b.twitchS / 2)]];
      clunk = [['riseM / riseS', b.riseM / b.riseS], ['pullDepthM / releaseS', b.pullDepthM / b.releaseS]];
      break;
    default:
      return problems;
  }
  // A NaN or infinite value (a missing key or a zero duration) is reported by the per-kind checks.
  for (const [name, m] of quiet) {
    if (Number.isFinite(m) && !(m < quietBelow)) problems.push(`${name} ${m} m reaches bell.heavyM (${bell.heavyM} m) before the window opens, so the bell would ring "keng" there; it must stay below ${bell.heavyM} m (by more than ${BELL_DEPTH_EPS_M} m)`);
  }
  for (const [name, v] of slow) {
    if (Number.isFinite(v) && !(v < slowBelow)) problems.push(`${name} = ${v.toFixed(4)} m/s would clunk on the way up; it must stay below bell.clunkSpeedMs = ${bell.clunkSpeedMs} m/s (by more than ${BELL_SPEED_EPS_MS} m/s)`);
  }
  for (const [name, v] of clunk) {
    if (Number.isFinite(v) && !(v >= clunkMin - TICK_EPS)) problems.push(`${name} = ${v.toFixed(4)} m/s is no clunk; it must be >= bell.clunkSpeedMs * ${BELL_CLUNK_MARGIN} = ${clunkMin.toFixed(4)} m/s`);
  }
  return problems;
}

// ---------------------------------------------------------------- all
/**
 * The rest of rule 10 for one zone (docs/content/fish-ai/phase-3-fish-ai.md section 6): every bait
 * the zone offers exists and attracts at least one of its species; the first is
 * gear.defaultLoadout.bait with attraction 1 for every species of the zone, so that a cast
 * without a bait id is never filtered by rule B1'. A zone without `baits` offers the default
 * bait alone. Same rules and messages as the Go loader (checkZoneBaits).
 */
function zoneBaitProblems(zone, gear, baits) {
  const problems = [];
  const defaultBait = isObj(gear) && isObj(gear.defaultLoadout) ? gear.defaultLoadout.bait : undefined;
  if (typeof defaultBait !== 'string') return problems;
  const list = Array.isArray(zone.baits) && zone.baits.length > 0 ? zone.baits : [defaultBait];
  const species = Array.isArray(zone.species) ? zone.species : [];
  if (list[0] !== defaultBait) problems.push(`zones.${zone.id}.baits: the first bait must be gear.defaultLoadout.bait (${defaultBait})`);
  list.forEach((id, i) => {
    const bait = baits.find((b) => b.id === id);
    if (!bait) {
      problems.push(`zones.${zone.id}.baits: unknown bait ${JSON.stringify(id)}`);
      return;
    }
    const table = isObj(bait.attraction) ? bait.attraction : {};
    let attracts = false;
    for (const sp of species) {
      const v = isNum(table[sp]) ? table[sp] : 0;
      if (v > 0) attracts = true;
      if (i === 0 && v !== 1) problems.push(`zones.${zone.id}.baits: the first bait ${id} must have attraction 1 for ${sp}, has ${v}`);
    }
    if (!attracts) problems.push(`zones.${zone.id}.baits: ${id} attracts no species of the zone`);
  });
  return problems;
}

export function validateAll(data) {
  if (!isObj(data)) return ['data: must be an object with species, gear, zones, fishing and progression'];
  const speciesList = isObj(data.species) && Array.isArray(data.species.species) ? data.species.species : [];
  const speciesIds = new Set(speciesList.filter(isObj).map((s) => s.id));
  const cross = [];
  // A cast must never need more line than the default reel holds.
  const reels = isObj(data.gear) && Array.isArray(data.gear.reels) ? data.gear.reels.filter(isObj) : [];
  const reel = reels.find((r) => r.id === data.gear?.defaultLoadout?.reel);
  const zones = isObj(data.zones) && Array.isArray(data.zones.zones) ? data.zones.zones.filter(isObj) : [];
  for (const zone of zones) {
    if (reel && isNum(reel.spoolCapacityM) && Array.isArray(zone.castDistanceM) && isNum(zone.castDistanceM[1]) && zone.castDistanceM[1] >= reel.spoolCapacityM) {
      cross.push(`zones.${zone.id}.castDistanceM: the longest cast must be shorter than the default reel's spoolCapacityM`);
    }
  }
  // Fish AI cross-references: every species of a zone has distinct surface signs, notices
  // within the active radius, and every bait says how attractive it is to that species.
  const speciesById = new Map(speciesList.filter(isObj).map((sp) => [sp.id, sp]));
  const activeRadiusM = isObj(data.fishing) && isObj(data.fishing.fishAi) ? data.fishing.fishAi.activeRadiusM : undefined;
  const inspectDistM = isObj(data.fishing) && isObj(data.fishing.fishAi) ? data.fishing.fishAi.inspectDistM : undefined;
  const baits = isObj(data.gear) && Array.isArray(data.gear.baits) ? data.gear.baits.filter(isObj) : [];
  for (const zone of zones) {
    const kinds = new Map();
    for (const id of Array.isArray(zone.species) ? zone.species : []) {
      const ai = speciesById.get(id)?.ai;
      if (!isObj(ai)) continue;
      const kind = isObj(ai.signs) && ai.signs.kind !== SIGN_NONE ? ai.signs.kind : undefined;
      if (kind !== undefined && kinds.has(kind)) cross.push(`zones.${zone.id}: ${id} and ${kinds.get(kind)} share the surface sign "${kind}"`);
      if (kind !== undefined) kinds.set(kind, id);
      if (isNum(activeRadiusM) && isObj(ai.notice) && isNum(ai.notice.radiusM) && ai.notice.radiusM >= activeRadiusM) {
        cross.push(`species.${id}.ai.notice.radiusM: must be below fishing.fishAi.activeRadiusM`);
      }
      // A fish stops inspectDistM short of the bait. A "once" approach sign drawn for a
      // distance closer than that would never be shown, and `chance` would not mean what it says.
      const approach = isObj(ai.signs) ? ai.signs.approach : undefined;
      if (isNum(inspectDistM) && isObj(approach) && approach.mode === 'once' && Array.isArray(approach.distM) && isNum(approach.distM[0]) && approach.distM[0] < inspectDistM) {
        cross.push(`species.${id}.ai.signs.approach.distM: must start at or beyond fishing.fishAi.inspectDistM`);
      }
      // Rule 10: every bait says how attractive it is to every species of every zone, in [0, 1].
      for (const bait of baits) {
        const value = isObj(bait.attraction) ? bait.attraction[id] : undefined;
        if (!isNum(value) || value < 0 || value > 1) cross.push(`gear.baits.${bait.id}.attraction.${id}: must be a number in [0, 1]`);
      }
    }
    cross.push(...zoneBaitProblems(zone, data.gear, baits));
  }
  // Density sets (rules 2 and 4 of docs/content/world/day-night-weather.md section 4): a period
  // names base or a set some zone defines, and every set some zone defines is used by a period.
  const periods = isObj(data.fishing) && isObj(data.fishing.worldClock) && Array.isArray(data.fishing.worldClock.periods) ? data.fishing.worldClock.periods.filter(isObj) : [];
  const sets = new Set(zones.flatMap(densitySetsOf));
  for (const period of periods) {
    if (typeof period.fish === 'string' && period.fish !== DENSITY_SET_BASE && !sets.has(period.fish)) {
      cross.push(`fishing.worldClock.periods.${period.id}.fish: "${period.fish}" is neither ${DENSITY_SET_BASE} nor a density set of any zone (regions[].densityAt)`);
    }
  }
  if (isObj(data.fishing) && isObj(data.fishing.worldClock)) {
    for (const set of [...sets].sort()) {
      if (!periods.some((p) => p.fish === set)) cross.push(`zones: density set ${set} is used by no period of fishing.worldClock`);
    }
  }
  // Fishing methods (docs/design/phase-6-bottom-fishing.md section 3, rules 1, 5 and 9, the bell
  // boundary of the common carp, and the bell cadence of every species).
  const methods = isObj(data.fishing) && isObj(data.fishing.methods) ? data.fishing.methods : undefined;
  const bottom = methods && isObj(methods.bottom) ? methods.bottom : undefined;
  for (const zone of zones) {
    if (!methods || !Array.isArray(zone.methods)) continue;
    for (const m of zone.methods) {
      if (METHODS.includes(m) && !isObj(methods[m])) cross.push(`zones.${zone.id}.methods: "${m}" is not described in fishing.methods`);
    }
    if (!zone.methods.includes('bottom')) continue;
    for (const id of Array.isArray(zone.species) ? zone.species : []) {
      const s = speciesById.get(id);
      if (s && s.bottomBite === undefined) cross.push(`species.${id}.bottomBite: is required, zone ${zone.id} offers bottom fishing`);
    }
  }
  // The "plunge" cue (docs/design/phase-6-snakehead.md section 2): a plunge clears the threshold by
  // PLUNGE_CUE_MARGIN_M and runs above it; no other float signal goes below it at any time, since
  // the client sounds "plunge" whenever dy crosses it.
  const cueM = methods && isObj(methods.float) && isNum(methods.float.plungeCueDepthM) ? methods.float.plungeCueDepthM : undefined;
  if (cueM !== undefined) {
    for (const s of speciesList.filter(isObj)) {
      const b = s.bite;
      if (!isObj(b) || !biteSpecs[b.kind]) continue;
      if (b.kind === 'plunge') {
        if (isNum(b.plungeDepthM) && b.plungeDepthM < cueM + PLUNGE_CUE_MARGIN_M - TICK_EPS) {
          cross.push(`species.${s.id}.bite.plungeDepthM: must be at least fishing.methods.float.plungeCueDepthM + ${PLUNGE_CUE_MARGIN_M} m`);
        }
        if (isNum(b.runDepthM) && !(b.runDepthM < cueM)) cross.push(`species.${s.id}.bite.runDepthM: must stay above fishing.methods.float.plungeCueDepthM`);
        continue;
      }
      const deepest = floatMaxDepthM(b);
      if (isNum(deepest) && !(deepest < cueM)) {
        cross.push(`species.${s.id}.bite: goes ${deepest} m down; only a plunge may reach fishing.methods.float.plungeCueDepthM (${cueM} m)`);
      }
    }
  }
  for (const s of speciesList.filter(isObj)) {
    const b = s.bottomBite;
    if (!isObj(b) || !bottomBiteSpecs[b.kind]) continue;
    if (bottom && isNum(bottom.maxTipDeflectM)) {
      for (const [name, metres] of bottomAmplitudes(b)) {
        if (isNum(metres) && metres > bottom.maxTipDeflectM) cross.push(`species.${s.id}.bottomBite.${name}: ${metres} m exceeds fishing.methods.bottom.maxTipDeflectM`);
      }
    }
    const heavyM = bottom && isObj(bottom.bell) ? bottom.bell.heavyM : undefined;
    if (b.kind === 'pull' && isNum(heavyM)) {
      const problem = pullHeavyProblem(b, heavyM);
      if (problem) cross.push(`species.${s.id}.bottomBite: ${problem}`);
    }
    if (bottom) for (const problem of bellCadenceProblems(b, bottom.bell)) cross.push(`species.${s.id}.bottomBite: ${problem}`);
  }
  // Weight classes split each species' range in whole grams, so the range must span at least two.
  for (const sp of speciesList.filter(isObj)) {
    if (Array.isArray(sp.weightKg) && isNum(sp.weightKg[0]) && isNum(sp.weightKg[1])) {
      const [minG, maxG] = speciesRangeG(sp);
      if (!(maxG > minG)) cross.push(`species.${sp.id}.weightKg: must span more than one gram for weight classes`);
    }
  }
  return [
    ...cross,
    ...validateSpecies(data.species),
    ...validateGear(data.gear, speciesIds),
    ...validateZones(data.zones, speciesIds),
    ...validateFishing(data.fishing),
    ...validateProgression(data.progression, speciesIds),
  ];
}
