import { WeatherKind, type WeatherState, type WorldClock } from '@ufj/game-protocol';

/**
 * Time of day and weather as the server announced them, turned into what the sky draws.
 * Pure functions: no Babylon, no clock of their own. The server decides the phase of
 * the day and the weather (design phase-6 section 3); the client only reads them.
 */

/** The server's clock: at server tick `refTick` the day was `dayPhaseTicks` ticks old. */
export interface ClockAnchor {
  readonly refTick: bigint;
  readonly dayPhaseTicks: number;
  readonly dayTicks: number;
}

export type ClockCheck = { ok: true; clock: ClockAnchor | null } | { ok: false; problem: string };

/**
 * Checks a WorldClock from the wire. Absent (an older server): null, and the sky shows
 * noon. A day of 0 ticks cannot be drawn and is a protocol error, as is a phase outside the day.
 */
export function checkWorldClock(wire: WorldClock | undefined): ClockCheck {
  if (!wire) return { ok: true, clock: null };
  if (!(wire.dayTicks > 0)) return { ok: false, problem: `WorldClock has day_ticks ${wire.dayTicks}` };
  if (!(wire.dayPhaseTicks >= 0 && wire.dayPhaseTicks < wire.dayTicks)) {
    return { ok: false, problem: `WorldClock has day_phase_ticks ${wire.dayPhaseTicks} outside [0, ${wire.dayTicks})` };
  }
  return { ok: true, clock: { refTick: wire.refTick, dayPhaseTicks: wire.dayPhaseTicks, dayTicks: wire.dayTicks } };
}

function floorMod(value: number, modulus: number): number {
  const rest = value % modulus;
  return rest < 0 ? rest + modulus : rest;
}

function floorModBig(value: bigint, modulus: bigint): bigint {
  const rest = value % modulus;
  return rest < 0n ? rest + modulus : rest;
}

/**
 * Share of the day, in [0, 1), at server tick `tick` (fractional: the drawing clock runs between ticks).
 * Only the whole part of the tick goes through BigInt, so the ticks of a long-lived room
 * (beyond 2^53) stay exact; the fraction is added afterwards. A tick before `refTick` is
 * held at `refTick`: the phase never runs backwards past the anchor.
 *
 * @param noonFrac what to show without a clock
 */
export function dayFracAt(clock: ClockAnchor | null, tick: number, noonFrac: number): number {
  if (!clock) return noonFrac;
  const safeTick = Number.isFinite(tick) && tick > 0 ? tick : 0;
  const whole = Math.floor(safeTick);
  let since = BigInt(whole) - clock.refTick;
  let fraction = safeTick - whole;
  if (since < 0n) {
    since = 0n;
    fraction = 0;
  }
  const day = BigInt(clock.dayTicks);
  const phase = Number(floorModBig(BigInt(clock.dayPhaseTicks) + since, day)) + fraction;
  return floorMod(phase, clock.dayTicks) / clock.dayTicks;
}

/**
 * Keeps the clock the sky follows. A re-anchored clock (sent when the room's clock drifted)
 * whose `refTick` the drawing clock has not reached yet is held back until it has, so the
 * phase never jumps back to the anchor and then forward again.
 */
export class WorldClockView {
  private active: ClockAnchor | null = null;
  private pending: ClockAnchor | null = null;

  /** A new connection: whatever came before belonged to another room. */
  reset(clock: ClockAnchor | null): void {
    this.active = clock;
    this.pending = null;
  }

  /** A WorldClock frame of the current connection. */
  update(clock: ClockAnchor): void {
    if (!this.active) this.active = clock;
    else this.pending = clock;
  }

  get hasClock(): boolean {
    return this.active !== null;
  }

  dayFrac(tick: number, noonFrac: number): number {
    const pending = this.pending;
    if (pending && Number.isFinite(tick) && BigInt(Math.max(0, Math.floor(tick))) >= pending.refTick) {
      this.active = pending;
      this.pending = null;
    }
    return dayFracAt(this.active, tick, noonFrac);
  }
}

/** A period of the day as in game-data (fishing.json worldClock.periods). */
export interface PeriodDef {
  readonly id: string;
  readonly startFrac: number;
}

/** Id of the period `dayFrac` falls in. Periods are sorted, the first starts at 0 (game-data checks both). */
export function periodAt(dayFrac: number, periods: readonly PeriodDef[]): string {
  let id = periods[0]?.id ?? '';
  for (const period of periods) {
    if (period.startFrac <= dayFrac) id = period.id;
    else break;
  }
  return id;
}

/** The path of the sun through the day, presentation only (skyConfig.sun). */
export interface SunPath {
  /** Share of the day at which the sun crosses the horizon going up, and going down. */
  readonly riseFrac: number;
  readonly setFrac: number;
  /** Highest elevation at midday, degrees. */
  readonly noonElevationDeg: number;
  /** Lowest elevation in the middle of the night, degrees (negative). */
  readonly midnightElevationDeg: number;
  /** Bearing of sunrise, degrees from +x towards +z; sunset is opposite, midday 90° further. */
  readonly riseBearingDeg: number;
}

export interface SkyDirection {
  x: number;
  y: number;
  z: number;
  /** Degrees above the horizon; negative below. */
  elevationDeg: number;
}

/** Midday on the sun path: halfway between sunrise and sunset. */
export function noonFrac(path: SunPath): number {
  return (path.riseFrac + path.setFrac) / 2;
}

/**
 * Where the sun is, as a unit vector from the viewer towards it (y up). It rises at
 * `riseBearingDeg`, climbs to `noonElevationDeg` at the bearing 90° further, sets
 * opposite its rise, and below the horizon goes round to `midnightElevationDeg`.
 */
export function sunDir(dayFrac: number, path: SunPath, out: SkyDirection = { x: 0, y: 1, z: 0, elevationDeg: 90 }): SkyDirection {
  const f = floorMod(dayFrac, 1);
  const dayLength = path.setFrac - path.riseFrac;
  let along: number; // 0 at sunrise, 1 at sunset, 2 at the next sunrise
  let elevationDeg: number;
  if (f >= path.riseFrac && f <= path.setFrac) {
    along = (f - path.riseFrac) / dayLength;
    elevationDeg = path.noonElevationDeg * Math.sin(Math.PI * along);
  } else {
    const night = floorMod(f - path.setFrac, 1) / (1 - dayLength);
    along = 1 + night;
    elevationDeg = path.midnightElevationDeg * Math.sin(Math.PI * night);
  }
  const bearing = (path.riseBearingDeg * Math.PI) / 180 + Math.PI * along;
  const elevation = (elevationDeg * Math.PI) / 180;
  const flat = Math.cos(elevation);
  const x = Math.cos(bearing) * flat;
  const z = Math.sin(bearing) * flat;
  const y = Math.sin(elevation);
  out.x = x;
  out.y = y;
  out.z = z;
  out.elevationDeg = elevationDeg;
  return out;
}

/**
 * The moon is full every night (no phases in v1) and so stands opposite the sun, a little
 * higher (`liftDeg`) so it does not hug the horizon all night.
 */
export function moonDir(sun: SkyDirection, liftDeg: number, out: SkyDirection = { x: 0, y: 1, z: 0, elevationDeg: 90 }): SkyDirection {
  const sunElevation = (sun.elevationDeg * Math.PI) / 180;
  const elevation = Math.min(Math.PI / 2 - 0.01, -sunElevation + (liftDeg * Math.PI) / 180);
  const flat = Math.cos(elevation);
  const horizontal = Math.hypot(sun.x, sun.z);
  const hx = horizontal > 0 ? -sun.x / horizontal : 1;
  const hz = horizontal > 0 ? -sun.z / horizontal : 0;
  out.x = hx * flat;
  out.z = hz * flat;
  out.y = Math.sin(elevation);
  out.elevationDeg = (elevation * 180) / Math.PI;
  return out;
}

export type WeatherId = 'clear' | 'overcast' | 'rain';

export const WEATHER_IDS: readonly WeatherId[] = ['clear', 'overcast', 'rain'];

export function weatherIdOf(kind: WeatherKind): WeatherId {
  switch (kind) {
    case WeatherKind.OVERCAST:
      return 'overcast';
    case WeatherKind.RAIN:
      return 'rain';
    default:
      // CLEAR, UNSPECIFIED, and a kind added by a newer server: a clear sky.
      return 'clear';
  }
}

/** The weather the server announced, without wire types. */
export interface WeatherAnchor {
  readonly kind: WeatherId;
  readonly intensity: number;
  readonly sinceTick: number;
  readonly blendTicks: number;
  readonly fromKind: WeatherId;
  readonly fromIntensity: number;
}

/** Without a WeatherState (an older server): clear. */
export const CLEAR_WEATHER: WeatherAnchor = { kind: 'clear', intensity: 0, sinceTick: 0, blendTicks: 0, fromKind: 'clear', fromIntensity: 0 };

function unitIntensity(value: number): number {
  return Number.isFinite(value) ? Math.min(1, Math.max(0, value)) : 0;
}

export function weatherFromWire(wire: WeatherState | undefined): WeatherAnchor {
  if (!wire) return CLEAR_WEATHER;
  return {
    kind: weatherIdOf(wire.kind),
    intensity: unitIntensity(wire.intensity),
    sinceTick: Number(wire.sinceTick),
    blendTicks: wire.blendTicks,
    fromKind: weatherIdOf(wire.fromKind),
    fromIntensity: unitIntensity(wire.fromIntensity),
  };
}

/** How much of each weather is on screen now. The three weights add up to 1. */
export interface WeatherMix {
  clear: number;
  overcast: number;
  rain: number;
  /** Strength of the rain drawn, 0..1: the rain weight times its intensity. */
  rainAmount: number;
  /** Cloud over the sun, 0..1: overcast and rain both hide it. */
  cover: number;
}

export function createWeatherMix(): WeatherMix {
  return { clear: 1, overcast: 0, rain: 0, rainAmount: 0, cover: 0 };
}

/** The weather at server tick `tick`: blended linearly from `fromKind` into `kind` over `blendTicks`. */
export function weatherMix(state: WeatherAnchor, tick: number, out: WeatherMix = createWeatherMix()): WeatherMix {
  const t = state.blendTicks > 0 ? Math.min(1, Math.max(0, (tick - state.sinceTick) / state.blendTicks)) : 1;
  out.clear = 0;
  out.overcast = 0;
  out.rain = 0;
  out[state.fromKind] += 1 - t;
  out[state.kind] += t;
  out.rainAmount = (state.fromKind === 'rain' ? (1 - t) * state.fromIntensity : 0) + (state.kind === 'rain' ? t * state.intensity : 0);
  out.cover = out.overcast + out.rain;
  return out;
}
