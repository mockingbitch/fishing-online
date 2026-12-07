/**
 * Look of rain. Presentation only; whether it rains and how hard is the server's
 * WeatherState. Numbers are `assumed` (look-dev); ring size and life are from the
 * spec (docs/content/world/day-night-weather.md section 7).
 */
export const rainConfig = {
  ripples: {
    /** Grid of possible drops on the water (design section 4: 0.25 m). */
    cellM: 0.25,
    /** A ring lives this long (spec: about 0.4 s) and grows to 5–15 cm. */
    lifeS: 0.4,
    minRadiusM: 0.05,
    maxRadiusM: 0.15,
    ringWidthM: 0.012,
    /** A cell's cycle is this many ring lives: at full rain about 85 % of cells ring at any time. */
    cycleOverLife: 1.15,
    /** How much a ring tilts the water normal. */
    strength: 0.55,
    /** Rings fade out between these distances from the camera, before they shimmer. */
    fadeFromM: 14,
    fadeToM: 45,
  },
  particles: {
    /** Most drops in the air at once, full rain (High preset only, decision 1). */
    capacity: 9000,
    /** Drops per second at intensity 1. */
    emitRatePerS: 4500,
    /** Box around the player in which drops start, metres. */
    boxHalfWidthM: 16,
    boxHeightM: 12,
    fallSpeedMs: 9,
    /** Streak length and width, metres. */
    lengthM: 0.42,
    widthM: 0.012,
    /** Daylight colour of a drop; dimmed with the light level. */
    color: [0.72, 0.78, 0.85, 0.32] as const,
  },
} as const;
