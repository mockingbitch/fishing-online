/**
 * Light of the scene as plain numbers, and the eye's adaptation to it (design
 * phase-6-readability.md sections 2.2 and 2.3). Pure, so it can be tested without a GPU.
 *
 * Units are Babylon's: a light of intensity 1 lights a white surface facing it to 1. The
 * environment's diffuse light is its spherical harmonics as PBR draws them (probeHarmonics.ts
 * environmentLight) times scene.environmentIntensity.
 */

type RGB = readonly [number, number, number];

/** Relative luminance of a linear RGB colour (Rec. 709). */
export function luminance(r: number, g: number, b: number): number {
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** The lights of one frame, as SkyLighting set them. */
export interface SceneLights {
  /** Direct light (sun or moon): intensity, colour and the height of its source, degrees. */
  keyIntensity: number;
  keyColor: RGB;
  keyElevationDeg: number;
  /** Hemispheric fill: intensity, sky and ground colours. */
  fillIntensity: number;
  fillSky: RGB;
  fillGround: RGB;
  /** scene.environmentIntensity. */
  environmentIntensity: number;
  /** The environment's diffuse light on a surface facing up, and its mean over all directions (linear RGB, before environmentIntensity). */
  envUp: RGB;
  envMean: RGB;
}

/**
 * Illuminance on the level ground (luminance units): the direct light by the sine of its height,
 * the fill's sky colour, the environment seen from a surface facing up. This is what the eye adapts to.
 */
export function horizontalIlluminance(l: SceneLights): number {
  const sinKey = Math.max(0, Math.sin((l.keyElevationDeg * Math.PI) / 180));
  return (
    l.keyIntensity * luminance(l.keyColor[0], l.keyColor[1], l.keyColor[2]) * sinKey +
    l.fillIntensity * luminance(l.fillSky[0], l.fillSky[1], l.fillSky[2]) +
    l.environmentIntensity * luminance(l.envUp[0], l.envUp[1], l.envUp[2])
  );
}

/**
 * Mean light falling on a thin thing of any orientation (a fishing line), linear RGB, written into
 * `out`: a quarter of the direct light (the mean of max(0, cos) over the sphere), the mean of
 * the fill's sky and ground colours, and the environment's mean diffuse light.
 */
export function meanIrradiance(l: SceneLights, out: [number, number, number]): [number, number, number] {
  for (let i = 0; i < 3; i++) {
    out[i] =
      0.25 * l.keyIntensity * (l.keyColor[i] as number) +
      0.5 * l.fillIntensity * ((l.fillSky[i] as number) + (l.fillGround[i] as number)) +
      l.environmentIntensity * (l.envMean[i] as number);
  }
  return out;
}

/**
 * Exposure multiplier the eye settles on: it makes up `share` of the difference in log
 * illuminance between the scene now and the same sun height under a clear sky.
 * 1 when they are equal; above 1 when the weather darkens the scene.
 */
export function adaptationTarget(illuminanceNow: number, illuminanceClear: number, share: number): number {
  if (!(illuminanceNow > 0) || !(illuminanceClear > 0)) return 1;
  return Math.pow(illuminanceClear / illuminanceNow, share);
}

/** One step of a first-order filter in log space, time constant `timeConstantS`. */
export function adaptStep(current: number, target: number, frameSeconds: number, timeConstantS: number): number {
  if (!(current > 0)) return target;
  if (!(frameSeconds > 0)) return current;
  const k = 1 - Math.exp(-frameSeconds / Math.max(1e-3, timeConstantS));
  return Math.exp(Math.log(current) + (Math.log(target) - Math.log(current)) * k);
}

/**
 * scene.environmentIntensity between two sky probes, with each part of the probe's sky that follows its
 * own curve kept at its radiance now.
 *
 * The probe holds the sky divided by the sky's brightness when it was rendered (skyConfig.skyRadiance),
 * and `base` (∝ that brightness now) multiplies it back, which keeps the Preetham sky and the ground
 * right between probes. Three parts of the probe change on curves of their own and were scaled by the
 * wrong one: the cloud deck (under cloud at sunrise and sunset it takes over from the night fill much
 * faster than the sky brightens), the twilight glow on the horizon (full from −3° to −1°, gone by +3°,
 * while the sky's brightness doubles) and the night sky with the moon (gone between −8° and −1°). A probe
 * 0.01 of the day old (24 s of the real day) left the lake too dark or too bright and the next probe
 * changed it at once (measured 2026-12-16 on SwiftShader, view brightness at a landing: under cloud
 * ×0.5 to ×2.3 from the deck; under a clear sky ×0.68 to ×2.0, the glow, which the water mirrors).
 * For each part the difference between its radiance now and as the probe drew it (scaled by `base`) is
 * added to the probe's light (SkyLighting passes its mean irradiance: skyConfig.probe says why).
 *
 * Allocation-free: the parts are parallel arrays of the same length.
 *
 * @param base environmentIntensity that keeps the probe's sky part right now
 * @param radianceNow the sky's brightness now (skyConfig.skyRadiance), the same curve `base` follows
 * @param radianceThen the sky's brightness when the probe was rendered
 * @param partsThen radiance of each part in the probe when it was rendered (as lit: after environmentIntensity)
 * @param partsNow radiance of each part now
 * @param probeLight luminance of the probe's light (SkyLighting: its mean irradiance, the constant harmonic), before environmentIntensity
 * @param shares the same light per unit of each part's radiance (skyConfig.probe)
 */
export function environmentIntensityBetweenProbes(
  base: number,
  radianceNow: number,
  radianceThen: number,
  partsThen: ArrayLike<number>,
  partsNow: ArrayLike<number>,
  probeLight: number,
  shares: ArrayLike<number>,
): number {
  if (!(probeLight > 0) || !(radianceThen > 0) || !Number.isFinite(radianceNow)) return base;
  const scale = radianceNow / radianceThen;
  let missing = 0;
  for (let i = 0; i < shares.length; i++) {
    const then = partsThen[i] as number;
    const now = partsNow[i] as number;
    if (!Number.isFinite(then) || !Number.isFinite(now)) return base;
    missing += (shares[i] as number) * (now - then * scale);
  }
  const corrected = base + missing / probeLight;
  return Number.isFinite(corrected) ? Math.max(0, corrected) : base;
}
