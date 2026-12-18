import type { SunPath, WeatherId } from './worldTime';

/**
 * How the sky, the light and the ambience look through the day and in each weather.
 * Presentation only: when each period starts and what weather there is come from the
 * server (game-data fishing.json worldClock / weather). Every number here is `assumed`
 * (visual look-dev, not playtested). Readability (spec day-night-weather.md section 7) is
 * checked with scripts/contrast-shots.mjs, not tuned per hour or weather: nothing here is
 * fitted to that measurement (design phase-6-readability.md section 1).
 */

type RGB = readonly [number, number, number];

/** One value of a curve over the sun's elevation (degrees). Keys are sorted by `elevationDeg`. */
export interface ElevationKey<T> {
  readonly elevationDeg: number;
  readonly value: T;
}

/** What a period of the day adds that the sun's height does not decide. */
export interface PeriodLook {
  /**
   * Meteorological visibility of the period's air, metres: dawn mist is at least 1 km (thin mist,
   * spec section 2). Drawn as exponential fog with density 3.912 / visibility (Koschmieder: 2 %
   * contrast left at that distance); the weather's extinction adds to it.
   */
  readonly visibilityM: number;
  /** Loudness 0..1 of each synthesised voice of the ambience (spec section 2). */
  readonly ambience: { readonly birds: number; readonly cicadas: number; readonly frogs: number; readonly crickets: number };
}

/** What a weather does to the picture and the sound. */
export interface WeatherLook {
  /** Share of the direct sun (or moon) light that gets through. */
  readonly keyLightScale: number;
  /**
   * Share of the clear sky's horizontal illuminance that gets through at the same sun height
   * (1 clear). Under cloud the direct light (keyLightScale) and the cloud deck's diffuse light
   * share it; the deck the water mirrors is exactly as bright as that diffuse light (SkyLighting).
   * `assumed`: Kasten and Czeplak (1980) give E/E_clear = 1 - 0.75 (N/8)^3.4, so 0.25 under a full
   * deck (8/8); thick overcast in the literature is about 0.2-0.4 and rain clouds are darker.
   */
  readonly transmission: number;
  /** Haze of the Preetham sky. */
  readonly turbidity: number;
  /** Visibility through this weather alone, metres (Infinity: it adds no haze). Rain adds more with its intensity (skyConfig.rainVisibilityM). */
  readonly visibilityM: number;
  /** ShadowGenerator.darkness: 0 is black shadows, 1 none. Overcast has no shadows (spec section 2). */
  readonly shadowDarkness: number;
  /** Wind noise 0..1. */
  readonly wind: number;
}

export const skyConfig = {
  /**
   * The sun rises in the first half of dawn and sets in the middle of dusk (periods start
   * at 0, 0.15, 0.55, 0.70 of the day, game-data). Midday faces the old look-dev sun
   * (from +x, −z), so sunset is over the lake as seen from the spawn point.
   */
  sun: {
    riseFrac: 0.06,
    setFrac: 0.62,
    noonElevationDeg: 62,
    midnightElevationDeg: -34,
    riseBearingDeg: -132,
  } satisfies SunPath,
  /** Below this the key light follows the moon instead of the sun (design section 4). */
  moonTakesOverBelowDeg: -4,
  moon: {
    /** The full moon stands opposite the sun, this much higher. */
    liftDeg: 14,
    /** Drawn larger than the real 0.26° so it reads at 720p. */
    discRadiusDeg: 0.9,
    haloRadiusDeg: 7,
    color: [0.62, 0.7, 0.95] as RGB,
    /**
     * Key light at full night, moon well up. With the hemispheric floor (fillIntensity below −8°) it keeps the
     * night lake and bank at mean linear Y >= 0.016 (spec section 7 night floor); `assumed`, measured 2026-12-03
     * under a clear sky; the floor under cloud is the fill's (see fillIntensity).
     */
    intensity: 0.56,
  },
  stars: {
    /** Grid cells per unit of direction: more cells, more and smaller stars. */
    density: 140,
    /** Share of cells that hold a star. */
    share: 0.11,
    brightness: 1.1,
  },
  /** Seconds of day over which the look of one period blends into the next (60 s of a 40 min day). */
  periodBlendFrac: 0.025,
  /** Seconds between two sky probes (also in quality.ts), and the jumps that refresh it at once. */
  probe: {
    /** Samples per texel of HDRFiltering; the sky is smooth, so few are enough (spike: 140–800 ms on SwiftShader at 64 px). */
    filterQuality: 256,
    /** A jump of the clock or weather this large refreshes the probe at once instead of waiting. */
    jumpDayFrac: 0.01,
    jumpCover: 0.25,
    /** The first probe of a scene: small and cheaply filtered, so the lake is lit within the design's 2 s; the full probe follows. */
    firstSize: 16,
    firstFilterQuality: 32,
    /** After a failed probe the flat fallback lights the lake; a new probe is tried after this many refreshes (2 min). */
    retryAfterRefreshes: 4,
    /**
     * Mean irradiance of the probe over all directions (luminance of its constant harmonic, probeHarmonics.ts
     * environmentLight) per unit of cloud-deck radiance: how much of the probe's light the deck brings, so the deck
     * can be kept at its radiance now between two probes (adaptation.ts environmentIntensityBetweenProbes).
     * Measured on SwiftShader 2026-12-17 (?fake, Low and High alike, fresh probes under full cover, the deck's
     * emission zeroed in the probe for the difference, so the sky is not counted twice): 0.451–0.463 from −12° to
     * +10° (the twilight, where the correction matters), 0.470 at 25°, 0.485 at noon; `assumed` on other GPUs. A
     * uniform sky above the horizon brings half its radiance to the mean over the sphere.
     *
     * Why the mean and not the up irradiance: one environmentIntensity cannot keep both right when one part of the
     * probe's sky changes between two probes, and what the picture shows at sunrise and sunset is mostly the water,
     * which mirrors the sky near the horizon. Keyed on the up irradiance (measured shares 0.9, 0.0225, 0.5, and a
     * fourth part for the Preetham sky, which skyRadiance does not follow near the horizon) the lake jumped more
     * when a probe landed under a clear sky than keyed on the mean (static landings on ?fake, Low, 2026-12-17; the
     * numbers are in docs/content/backlog.md, row "Ánh sáng nhảy bậc ...", item b). Until 2026-12-17 the shares
     * were 0.5 / 0.029 / 0.28 of an "up" irradiance that was close to the mean anyway, because Babylon's harmonics
     * read the probe's side faces upside down. The scene's light model (SkyLook.illuminance, skyRadiance) still
     * reads the up irradiance; only this correction uses the mean.
     */
    deckMeanShare: 0.455,
    /** Below this cover the deck in the probe fades with the cover (its gain is divided by at least this). */
    deckMinCover: 0.05,
    /**
     * The same for the twilight glow on the horizon (per unit of its peak radiance as lit: twilightGlow ×
     * twilight × probeOverlayScale × environmentIntensity) and for the night sky with the moon (per unit of
     * nightHorizon × night, as lit). Measured on SwiftShader 2026-12-17 (?fake, clear sky, fresh probes, the part
     * zeroed in the probe for the difference): glow 0.0390 (Low) and 0.0392 (High) at every sun height from −11°
     * to +2°, night 0.301–0.308 (Low) and 0.302–0.304 (High) from −34° to −2° (the moon's share moves a little with it).
     * They follow from the shapes the overlay shader draws, not from the GPU, but are `assumed` on other GPUs. The
     * stars bring at most about 1 % of the probe's light (−8°) and are left to the sky's curve.
     */
    glowMeanShare: 0.039,
    nightMeanShare: 0.30,
    /**
     * A probe is made early, before the day has moved jumpDayFrac, once environmentIntensity has to be
     * corrected by more than this factor either way between probes (environmentIntensityBetweenProbes):
     * the light still adds up, but the sky the water mirrors is the old one (the twilight glow coming in at
     * sunset is mirrored by the water far more than it adds to the mean irradiance the correction keeps; at
     * the start of sunrise under cloud the water mirrors a night sky ~30 % brighter and bluer than the grey
     * deck). Never
     * sooner than earlyMinS after the last probe started, so at worst one probe in that many seconds (a probe
     * blocks the main thread ~1–2 s on SwiftShader). Both `assumed`. Measured 2026-12-16 (?fake, SwiftShader,
     * clock at the real day's speed through 0.13 of the day around sunrise and around sunset, clear and
     * overcast): 12 probes per window without it, 13–14 with 2, 14 with 1.5; the largest step at a landing
     * under a clear sky at sunset ×1.57 with 2, ×1.31 with 1.5.
     */
    earlyCorrection: 1.5,
    earlyMinS: 6,
  },
  /**
   * The flat fallback cube (probe failed) is one grey; its brightness is matched to what a real probe
   * gives at each sun height on a surface facing up, as environmentIntensity × up irradiance of the
   * harmonics (green), so the scene's light model (SkyLook.illuminance, skyRadiance, the adaptation) does
   * not jump when a probe fails. Measured on SwiftShader 2026-12-17 (?fake, clear sky, fresh probes, mean of
   * Low and High, which differ by up to 4 % at night): probe's up irradiance (green) / the fallback's (0.1975).
   * `assumed` beyond those points and on other GPUs; the probe stays the reference. Until 2026-12-17 the match
   * was on the polynomial's yy (2.38 at night to 0.379 at noon); yy did not change with the harmonics fix (it is
   * even in y), but a surface facing up now gets 1.6× that at night and 1.3× at noon.
   */
  fallbackColor: [0.42, 0.48, 0.55] as RGB,
  fallbackLevel: [
    { elevationDeg: -33.9, value: 3.93 },
    { elevationDeg: -22.3, value: 3.87 },
    { elevationDeg: -14.1, value: 3.19 },
    { elevationDeg: -9.6, value: 2.88 },
    { elevationDeg: -4.8, value: 1.51 },
    { elevationDeg: -1.2, value: 0.43 },
    { elevationDeg: 3.5, value: 0.174 },
    { elevationDeg: 12.1, value: 0.234 },
    { elevationDeg: 23.7, value: 0.301 },
    { elevationDeg: 62, value: 0.503 },
  ] as ElevationKey<number>[],
  dome: {
    /** Display sky; inside the far plane of both cameras (3000 m). */
    displayDiameterM: 1800,
    overlayDiameterM: 1700,
    /** Probe sky, centred on the origin, seen only by the probe. */
    probeDiameterM: 1200,
  },

  /** Direct sun light by elevation. */
  sunIntensity: [
    { elevationDeg: -4, value: 0 },
    { elevationDeg: 0, value: 0.25 },
    { elevationDeg: 3, value: 1.2 },
    { elevationDeg: 8, value: 2.4 },
    { elevationDeg: 20, value: 3.6 },
    { elevationDeg: 40, value: 4.1 },
    { elevationDeg: 62, value: 4.2 },
  ] as ElevationKey<number>[],
  sunColor: [
    { elevationDeg: 0, value: [1, 0.48, 0.26] },
    { elevationDeg: 3, value: [1, 0.62, 0.38] },
    { elevationDeg: 8, value: [1, 0.78, 0.58] },
    { elevationDeg: 20, value: [1, 0.9, 0.8] },
    { elevationDeg: 40, value: [1, 0.96, 0.9] },
  ] as ElevationKey<RGB>[],
  /**
   * Hemispheric fill: at night the moon-coloured floor that keeps the lake from going black.
   * The two night keys (−20°, −8°) are what the spec's night floor rests on (section 7: mean linear Y
   * >= 0.016 of the lake and bank view in every night weather). Raised 2026-12-08 from 0.44 / 0.40,
   * one factor (×1.32) for every hour: since the light under cloud keeps to the weather's transmission
   * (2026-12-04) overcast and rain nights fell to 0.0150 / 0.0148. Measured after (?fake, High,
   * SwiftShader): rain, the darkest, 0.0164-0.0192 over the whole night (lowest at 0.99 of the day);
   * clear 0.0208 at 0.85. `assumed`.
   */
  fillIntensity: [
    { elevationDeg: -20, value: 0.58 },
    { elevationDeg: -8, value: 0.53 },
    { elevationDeg: -2, value: 0.3 },
    { elevationDeg: 2, value: 0.3 },
    { elevationDeg: 8, value: 0.24 },
    { elevationDeg: 16, value: 0.15 },
  ] as ElevationKey<number>[],
  fillSky: [
    { elevationDeg: -14, value: [0.42, 0.52, 0.85] },
    { elevationDeg: -5, value: [0.55, 0.5, 0.78] },
    { elevationDeg: 0, value: [0.85, 0.62, 0.6] },
    { elevationDeg: 6, value: [0.85, 0.85, 0.92] },
    { elevationDeg: 15, value: [0.82, 0.9, 1] },
  ] as ElevationKey<RGB>[],
  fillGround: [
    { elevationDeg: -10, value: [0.06, 0.07, 0.09] },
    { elevationDeg: 5, value: [0.22, 0.2, 0.17] },
    { elevationDeg: 15, value: [0.3, 0.32, 0.26] },
  ] as ElevationKey<RGB>[],
  /**
   * Adaptation of the eye (or a camera's auto exposure) to what the weather takes away
   * (design phase-6-readability.md section 2.3). The exposure curve below is the adaptation to
   * the sun's height; on top of it the exposure follows the scene's horizontal illuminance
   * relative to a clear sky at the same sun height, making up `share` of the difference in log
   * illuminance (0 none, 1 all), never below 1 (bad weather never darkens the picture), and settles
   * with time constant `timeConstantS` so it never flickers. One value for every hour and weather;
   * `assumed`, not fitted to a measurement. A/B 2026-12-04 (contrast-shots, Low, share 0.5 vs 0):
   * by day under cloud it lowers the contrast ratios a little (water nearer white: bite 0.24 vs 0.36
   * at day/overcast), at dusk under cloud it raises them (bite 0.54 vs 0.40); kept for the eye's sake,
   * it is not what makes daytime cloud fail.
   */
  adaptation: { share: 0.5, timeConstantS: 3 },
  /** Tone-mapping exposure: night is brightened so it reads as moonlight, not black. */
  exposure: [
    { elevationDeg: -20, value: 1.85 },
    { elevationDeg: -10, value: 1.75 },
    { elevationDeg: -4, value: 1.45 },
    { elevationDeg: 0, value: 1.1 },
    { elevationDeg: 6, value: 0.98 },
    { elevationDeg: 20, value: 0.92 },
  ] as ElevationKey<number>[],
  /** Scene environment intensity, before it is divided by the brightness of the probe. */
  environmentIntensity: 0.85,
  /**
   * What the probe sees, in units where a clear noon sky is about 1. Raw Preetham output is
   * around 50–100 at noon, and SkyMaterial clamps it to 1 when drawn into the probe's cube
   * (its clamp reads the bound render target, which is not set for a cube face): left
   * unscaled the lake mirrors a white sky. The overlay (night, moon, stars, cloud deck) is
   * in display units; at night it is all the water reflects, so it is weighted up.
   */
  probeSkyScale: 0.012,
  probeOverlayScale: 1.6,

  /**
   * How bright the sky the probe sees is, relative to midday. The probe is rendered divided
   * by this and the environment multiplied by it every frame, so the light changes smoothly
   * between two probes (design section 4: environmentIntensity continuous).
   */
  skyRadiance: [
    { elevationDeg: -20, value: 0.035 },
    { elevationDeg: -8, value: 0.05 },
    { elevationDeg: -3, value: 0.09 },
    { elevationDeg: 0, value: 0.16 },
    { elevationDeg: 4, value: 0.32 },
    { elevationDeg: 12, value: 0.6 },
    { elevationDeg: 30, value: 0.9 },
    { elevationDeg: 60, value: 1 },
  ] as ElevationKey<number>[],
  /** Fog and horizon colour (linear), matched to the sky near the horizon. */
  fogColor: [
    { elevationDeg: -14, value: [0.03, 0.045, 0.085] },
    { elevationDeg: -6, value: [0.08, 0.08, 0.13] },
    { elevationDeg: -2, value: [0.18, 0.14, 0.16] },
    { elevationDeg: 0, value: [0.3, 0.21, 0.18] },
    { elevationDeg: 4, value: [0.36, 0.3, 0.28] },
    { elevationDeg: 10, value: [0.46, 0.49, 0.53] },
    { elevationDeg: 25, value: [0.5, 0.6, 0.68] },
  ] as ElevationKey<RGB>[],
  /**
   * Colour of a cloud deck (overcast sky) as the display sky and the fog show it. In the probe (what
   * the water mirrors and what lights things) its brightness is set from the light under cloud instead
   * (WeatherLook.transmission), only its colour is taken from here.
   */
  cloudColor: [
    { elevationDeg: -14, value: [0.022, 0.026, 0.04] },
    { elevationDeg: -4, value: [0.08, 0.08, 0.1] },
    { elevationDeg: 2, value: [0.3, 0.28, 0.28] },
    { elevationDeg: 12, value: [0.52, 0.54, 0.57] },
    { elevationDeg: 30, value: [0.62, 0.64, 0.67] },
  ] as ElevationKey<RGB>[],
  /** Night sky added over the Preetham sky (which goes black once the sun is 2° down). */
  nightZenith: [0.006, 0.011, 0.03] as RGB,
  nightHorizon: [0.02, 0.032, 0.065] as RGB,
  /** Glow on the horizon around the sun just after sunset and before sunrise. */
  twilightGlow: [0.55, 0.26, 0.2] as RGB,
  /** Colour of the ground half of the probe: what the water reflects under the horizon and what lights things from below. */
  probeGround: [0.05, 0.05, 0.045] as RGB,
  /** Brightness of the falling rain drops (GPU particles) relative to midday; nothing else uses it. */
  lightLevel: [
    { elevationDeg: -14, value: 0.11 },
    { elevationDeg: -6, value: 0.14 },
    { elevationDeg: -2, value: 0.22 },
    { elevationDeg: 0, value: 0.36 },
    { elevationDeg: 6, value: 0.7 },
    { elevationDeg: 20, value: 1 },
  ] as ElevationKey<number>[],
  /** Under cloud the drops are this much dimmer. */
  overcastLightLevel: 0.72,
  /** 0 by day, 1 at night: when the glow stick is on and the fish shows as a moonlit streak. */
  nightFromDeg: -1,
  nightFullDeg: -8,
  /**
   * Under cloud the night fill hands its light over to the cloud deck between this sun height and
   * nightFromDeg (SkyLighting; the light adds up to the same, only where it comes from changes). −14° is
   * where the dawn period starts (day share 0) and the end of nautical twilight, when a real overcast sky
   * starts to brighten above the moonlit night. `assumed`. Before (handover from nightFullDeg, −8°) the
   * lake under overcast and rain was darker at −8° to −10° than the night next to it: view Y 0.0134 /
   * 0.0131 at −9° at dawn against 0.0171 / 0.0168 at −14° (?fake, Low, SwiftShader, fresh probes,
   * 2026-12-17); the floor of the night (0.016) was crossed. Measured after, same page: overcast 0.0170 at
   * −12°, 0.0189 at −9°, rising to 0.0308 at −4° at dawn (rain 0.0166 / 0.0184 / 0.0283); clear sky, noon
   * and night unchanged (docs/content/backlog.md, row "Ánh sáng nhảy bậc ...", item b).
   */
  cloudTakeoverFromDeg: -14,

  periods: {
    dawn: { visibilityM: 1000, ambience: { birds: 1, cicadas: 0, frogs: 0.25, crickets: 0.2 } },
    day: { visibilityM: 20000, ambience: { birds: 0.35, cicadas: 1, frogs: 0, crickets: 0 } },
    dusk: { visibilityM: 12000, ambience: { birds: 0.25, cicadas: 0.75, frogs: 0.35, crickets: 0.3 } },
    night: { visibilityM: 10000, ambience: { birds: 0, cicadas: 0, frogs: 1, crickets: 1 } },
  } as Record<string, PeriodLook>,

  weather: {
    clear: { keyLightScale: 1, transmission: 1, turbidity: 3, visibilityM: Number.POSITIVE_INFINITY, shadowDarkness: 0.1, wind: 0.06 },
    overcast: { keyLightScale: 0.2, transmission: 0.3, turbidity: 12, visibilityM: 20000, shadowDarkness: 1, wind: 0.5 },
    rain: { keyLightScale: 0.12, transmission: 0.2, turbidity: 18, visibilityM: 10000, shadowDarkness: 1, wind: 0.35 },
  } satisfies Record<WeatherId, WeatherLook>,

  /**
   * Visibility through rain at full intensity, metres, on top of the rain weather's own: light rain
   * leaves 4-10 km (design phase-6-readability.md section 2.6). Extinction adds: 3.912 / this × rain amount.
   */
  rainVisibilityM: 6000,
} as const;

/** Linear interpolation of a curve over elevation; clamps outside the keys. */
export function sampleNumber(keys: readonly ElevationKey<number>[], elevationDeg: number): number {
  const first = keys[0];
  if (!first) return 0;
  if (elevationDeg <= first.elevationDeg) return first.value;
  for (let i = 1; i < keys.length; i++) {
    const b = keys[i] as ElevationKey<number>;
    if (elevationDeg <= b.elevationDeg) {
      const a = keys[i - 1] as ElevationKey<number>;
      const t = (elevationDeg - a.elevationDeg) / (b.elevationDeg - a.elevationDeg);
      return a.value + (b.value - a.value) * t;
    }
  }
  return (keys[keys.length - 1] as ElevationKey<number>).value;
}

/** As sampleNumber, for colours; writes into `out` (no allocation). */
export function sampleColor(keys: readonly ElevationKey<RGB>[], elevationDeg: number, out: [number, number, number]): [number, number, number] {
  const first = keys[0];
  if (!first) return out;
  let a = first;
  let b = first;
  let t = 0;
  if (elevationDeg > first.elevationDeg) {
    a = b = keys[keys.length - 1] as ElevationKey<RGB>;
    for (let i = 1; i < keys.length; i++) {
      const next = keys[i] as ElevationKey<RGB>;
      if (elevationDeg <= next.elevationDeg) {
        a = keys[i - 1] as ElevationKey<RGB>;
        b = next;
        t = (elevationDeg - a.elevationDeg) / (b.elevationDeg - a.elevationDeg);
        break;
      }
    }
  }
  out[0] = a.value[0] + (b.value[0] - a.value[0]) * t;
  out[1] = a.value[1] + (b.value[1] - a.value[1]) * t;
  out[2] = a.value[2] + (b.value[2] - a.value[2]) * t;
  return out;
}

function smooth(t: number): number {
  const c = Math.min(1, Math.max(0, t));
  return c * c * (3 - 2 * c);
}

/**
 * Weight of each period's look at `dayFrac`: the current period, blended in from the one
 * before over `blendFrac` after its start. Writes into `out`, keyed by period id; sums to 1.
 */
export function periodWeights(dayFrac: number, periods: readonly { id: string; startFrac: number }[], blendFrac: number, out: Record<string, number>): Record<string, number> {
  for (const period of periods) out[period.id] = 0;
  const n = periods.length;
  if (n === 0) return out;
  let index = 0;
  for (let i = 0; i < n; i++) if ((periods[i] as { startFrac: number }).startFrac <= dayFrac) index = i;
  const current = periods[index] as { id: string; startFrac: number };
  const previous = periods[(index - 1 + n) % n] as { id: string; startFrac: number };
  const t = blendFrac > 0 ? smooth((dayFrac - current.startFrac) / blendFrac) : 1;
  out[current.id] = (out[current.id] ?? 0) + t;
  out[previous.id] = (out[previous.id] ?? 0) + (1 - t);
  return out;
}

/** 0 by day, 1 at night, from the sun's elevation. */
export function nightWeight(elevationDeg: number): number {
  return smooth((skyConfig.nightFromDeg - elevationDeg) / (skyConfig.nightFromDeg - skyConfig.nightFullDeg));
}

/** As nightWeight, but full from cloudTakeoverFromDeg: how much of the night fill is left under cloud (never above nightWeight). */
export function cloudNightWeight(elevationDeg: number): number {
  return smooth((skyConfig.nightFromDeg - elevationDeg) / (skyConfig.nightFromDeg - skyConfig.cloudTakeoverFromDeg));
}
