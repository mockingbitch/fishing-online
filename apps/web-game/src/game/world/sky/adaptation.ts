/**
 * Light of the scene as plain numbers, and the eye's adaptation to it (design
 * phase-6-readability.md sections 2.2 and 2.3). Pure, so it can be tested without a GPU.
 *
 * Units are Babylon's: a light of intensity 1 lights a white surface facing it to 1. The
 * environment's diffuse light is its spherical polynomial (as PBR uses it) times
 * scene.environmentIntensity.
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
