import { FishingMethod } from '@ufj/game-protocol';

/**
 * Fishing methods as game-data names them (zones.json `methods`, fishing.json `methods`).
 * The choice is intent, like the cast's yaw: the server refuses a method the zone does not
 * offer and decides everything that follows (docs/design/phase-6-bottom-fishing.md section 6).
 */
export type MethodId = 'float' | 'bottom';

const KNOWN: readonly MethodId[] = ['float', 'bottom'];

/**
 * The methods a zone offers, in game-data order, keeping only those this client can draw.
 * The first is the default when entering the room (game-data requires it to be `float`).
 * Never empty: a zone with nothing known falls back to float.
 */
export function zoneMethods(methods: readonly string[] | undefined): MethodId[] {
  const out: MethodId[] = [];
  for (const m of methods ?? []) {
    if ((KNOWN as readonly string[]).includes(m) && !out.includes(m as MethodId)) out.push(m as MethodId);
  }
  return out.length > 0 ? out : ['float'];
}

export function methodToWire(method: MethodId): FishingMethod {
  return method === 'bottom' ? FishingMethod.BOTTOM : FishingMethod.FLOAT;
}

/** The method of a FishingState. UNSPECIFIED (an older server) or a value this client does not know is drawn as float. */
export function methodFromWire(method: FishingMethod | number | undefined): MethodId {
  return method === FishingMethod.BOTTOM ? 'bottom' : 'float';
}

/** The method after `current` in the zone's list, wrapping round. */
export function nextMethod(methods: readonly MethodId[], current: MethodId): MethodId {
  const i = methods.indexOf(current);
  return methods[(i + 1) % methods.length] ?? current;
}
