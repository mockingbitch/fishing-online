import { Constants } from '@babylonjs/core/Engines/constants';
import type { DirectionalLight } from '@babylonjs/core/Lights/directionalLight';
import type { HemisphericLight } from '@babylonjs/core/Lights/hemisphericLight';
import '@babylonjs/core/Materials/Textures/baseTexture.polynomial';
import type { BaseTexture } from '@babylonjs/core/Materials/Textures/baseTexture';
import { RawCubeTexture } from '@babylonjs/core/Materials/Textures/rawCubeTexture';
import { RenderTargetTexture } from '@babylonjs/core/Materials/Textures/renderTargetTexture';
import type { ReflectionProbe } from '@babylonjs/core/Probes/reflectionProbe';
import type { Camera } from '@babylonjs/core/Cameras/camera';
import type { FreeCamera as FreeCameraType } from '@babylonjs/core/Cameras/freeCamera';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { Scene } from '@babylonjs/core/scene';
import type { HdrFilterHold } from './hdrFilterHold';
import fishingFile from '@ufj/game-data/fishing';
import { Color3 } from '@babylonjs/core/Maths/math.color';
import { adaptationTarget, adaptStep, environmentIntensityBetweenProbes, horizontalIlluminance, luminance, meanIrradiance, type SceneLights } from './adaptation';
import { environmentLight, readProbeSphericalPolynomial } from './probeHarmonics';
import { ProbeSchedule } from './probeSchedule';
import { createSkyState, DECK_ALPHA, DECK_DIMS_LIGHT, PROBE_LAYER, type SkyDome, type SkyState } from './skyDome';
import { cloudNightWeight, nightWeight, periodWeights, sampleColor, sampleNumber, skyConfig, type PeriodLook, type WeatherLook } from './skyConfig';
import { createWeatherMix, moonDir, noonFrac, sunDir, WEATHER_IDS, type SkyDirection, type WeatherMix } from './worldTime';

/** Periods of the day as game-data defines them; when each starts is the server's data, not the client's. */
export const PERIODS: readonly { id: string; startFrac: number }[] = fishingFile.worldClock.periods.map((period) => ({ id: period.id, startFrac: period.startFrac }));

/** ln(1 / 0.02): exponential fog of this density over a distance d leaves 2 % contrast at d = 3.912 / density. */
const KOSCHMIEDER = 3.912;

/** Parts of the probe's sky whose radiance follows its own curve, not skyConfig.skyRadiance (environmentIntensityBetweenProbes). */
const PART_DECK = 0;
const PART_GLOW = 1;
const PART_NIGHT = 2;
/** Mean irradiance of the probe per unit of each part's radiance (skyConfig.probe: why the mean). */
const PART_SHARES: readonly number[] = [skyConfig.probe.deckMeanShare, skyConfig.probe.glowMeanShare, skyConfig.probe.nightMeanShare];
/** Radiance as lit (after the overlay's gain and environmentIntensity) per unit of the overlay's colour. */
const OVERLAY_LIT = skyConfig.probeOverlayScale * skyConfig.environmentIntensity;
const GLOW_LUMINANCE = luminance(...skyConfig.twilightGlow);
const NIGHT_LUMINANCE = luminance(...skyConfig.nightHorizon);

/** Midday of the drawn sun path: what is shown before the server says what time it is. */
export const NOON_FRAC = noonFrac(skyConfig.sun);

/** The probe's modules, loaded once per page; started as soon as a SkyLighting exists (in parallel with the sky materials). */
let probeModules: Promise<[typeof import('@babylonjs/core/Probes/reflectionProbe'), typeof import('@babylonjs/core/Materials/Textures/Filtering/hdrFiltering'), typeof import('@babylonjs/core/Cameras/freeCamera'), typeof import('./hdrFilterHold')]> | null = null;
function loadProbeModules() {
  probeModules ??= Promise.all([import('@babylonjs/core/Probes/reflectionProbe'), import('@babylonjs/core/Materials/Textures/Filtering/hdrFiltering'), import('@babylonjs/core/Cameras/freeCamera'), import('./hdrFilterHold')]);
  return probeModules;
}

export interface SkyLightingOptions {
  /** Side of one face of the sky probe, pixels (quality preset). */
  probeSize: number;
  /** Seconds between two probes. */
  refreshS: number;
  /** A probe or its filtering failed: the lake is lit by a flat environment until a later probe works. */
  onProblem: (what: string, detail: unknown) => void;
  /** A probe worked again after a failure: the problem is over. */
  onRecovered?: (what: string) => void;
}

/** What other parts of the scene follow from the sky this frame (read-only for them). */
export interface SkyLook {
  /** 0 by day, 1 at night. */
  night: number;
  /** Brightness of the falling rain drops relative to midday (rainParticles); nothing else uses it. */
  lightLevel: number;
  /** For the sun's ShadowGenerator. */
  shadowDarkness: number;
  /** Each weather's share and the rain drawn (from the server's WeatherState). */
  weather: WeatherMix;
  /** Each period's share of the look (ambience follows it). */
  periods: Record<string, number>;
  /**
   * Mean light falling on a thin thing of any orientation, linear RGB (adaptation.ts meanIrradiance):
   * what a fishing line, which mirrors the sky around it, is drawn with.
   */
  skyLight: [number, number, number];
  /** Horizontal illuminance of the scene (adaptation.ts horizontalIlluminance, environment included). */
  illuminance: number;
  /** The same sun height under a clear sky (direct light and fill, no weather), and with this weather (cloud included). */
  illuminanceClear: number;
  illuminanceWeather: number;
  /** Radiance of the cloud deck the water mirrors (Babylon units: a white surface lit by a uniform sky of it is that bright). */
  cloudRadiance: number;
  /** Direct light (sun or moon) on the water, linear RGB: intensity × colour, weather included. */
  keyLight: [number, number, number];
  /** Luminance of the sky the water mirrors (the environment seen from a surface facing up). */
  skyRadiance: number;
  /** Exposure multiplier of the adaptation to the weather (skyConfig.adaptation), as settled so far. */
  adaptation: number;
  sunElevationDeg: number;
  dayFrac: number;
}

function smooth(t: number): number {
  const c = Math.min(1, Math.max(0, t));
  return c * c * (3 - 2 * c);
}

/**
 * Light of the lake through the day: sun (and moon below −4°) as the one DirectionalLight,
 * a hemispheric fill with a moon-coloured floor, exposure, fog, and image-based light
 * from a probe that sees only the sky.
 *
 * The probe, as the Phase 6 spike settled it: every refresh makes a NEW ReflectionProbe
 * whose render list is the probe sky only, renders it once (through customRenderTargets:
 * nothing else would render it), prefilters it in place with HDRFiltering (which releases
 * the probe's own render texture, so it can never render again; its shader is kept compiled
 * from one probe to the next by HdrFilterHold), makes it the scene's
 * environment and disposes the previous one. A new texture each time also recomputes the
 * diffuse spherical harmonics, so night light is not left with noon colours. The
 * environment is assigned only once a probe exists: a PBR material waits for a pending
 * environment, so an early one would hide the world. If a probe or its filtering fails,
 * a flat-colour cube takes its place and the problem is reported; everything still draws.
 *
 * The probe is rendered with the sky's expected brightness divided out (SkyState.probeSkyGain
 * and probeOverlayGain: skyConfig scale / skyRadiance) and environmentIntensity multiplies it back every frame, so the
 * light follows the sun smoothly between two probes instead of stepping every 30 s. The cloud deck, the
 * twilight glow and the night sky follow curves of their own, so environmentIntensity also makes up the
 * difference between each as the probe holds it and as it is now (adaptation.ts environmentIntensityBetweenProbes).
 */
export class SkyLighting {
  readonly state: SkyState = createSkyState();
  readonly look: SkyLook;

  private readonly scene: Scene;
  private readonly key: DirectionalLight;
  private readonly fill: HemisphericLight;
  private readonly dome: SkyDome;
  private readonly options: SkyLightingOptions;
  private readonly sun: SkyDirection = { x: 0, y: 1, z: 0, elevationDeg: 90 };
  private readonly moon: SkyDirection = { x: 0, y: -1, z: 0, elevationDeg: -90 };
  private readonly color: [number, number, number] = [0, 0, 0];
  private readonly weatherLook = { keyLightScale: 1, transmission: 1, turbidity: 3, extinction: 0, shadowDarkness: 0.1, wind: 0 };
  private readonly lights: { -readonly [K in keyof SceneLights]: SceneLights[K] extends readonly number[] ? [number, number, number] : SceneLights[K] } = {
    keyIntensity: 0,
    keyColor: [1, 1, 1],
    keyElevationDeg: 90,
    fillIntensity: 0,
    fillSky: [1, 1, 1],
    fillGround: [0, 0, 0],
    environmentIntensity: 0,
    envUp: [0, 0, 0],
    envMean: [0, 0, 0],
  };
  /** Which environment texture envUp/envMean were read from (its uniqueId), -1 for none yet. */
  private envReadFrom = -1;
  private lastAdaptFrac = Number.NaN;
  private lastAdaptCover = Number.NaN;
  /** After a jump the adaptation snaps until this many environments (probes or fallbacks) have been made: the jump's own probe changes the light once more. */
  private adaptSnapUntilProbes = 0;
  /** Environments made so far, probes and flat fallbacks alike (a failing probe still ends the snap). */
  private environmentsMade = 0;
  private readonly keyScratch = new Color3();
  /**
   * This frame's sky brightness (skyConfig.skyRadiance) and the radiance (as lit) of the parts of the probe's
   * sky that follow their own curves (PART_*): what a probe rendered now holds.
   */
  private frameRadiance = Number.NaN;
  private readonly frameParts = new Float64Array(PART_SHARES.length).fill(Number.NaN);
  /** The same for the probe that is the environment (NaN for none or the flat fallback). */
  private envRadiance = Number.NaN;
  private readonly envParts = new Float64Array(PART_SHARES.length).fill(Number.NaN);
  /** environmentIntensity over what the sky's curve alone gives this frame (1: no correction). */
  private correction = 1;

  private dayFrac = NOON_FRAC;
  private weather: WeatherMix = createWeatherMix();
  private probe: ReflectionProbe | null = null;
  private fallback: RawCubeTexture | null = null;
  private refreshing = false;
  private readonly schedule: ProbeSchedule;
  private disposed = false;
  private probeSize: number;
  refreshS: number;
  /** Diagnostics. */
  probesMade = 0;
  lastProbeMs = 0;
  /** While true no probe is started (the time drawn is not yet the server's). */
  probesHeld = false;
  /** Diagnostics (pictures): while true no probe is started either, so two renders of one moment see the same environment. */
  probesPaused = false;
  /** Diagnostics: the next probe fails, as if filtering were unavailable. */
  failNextProbe = false;

  constructor(scene: Scene, key: DirectionalLight, fill: HemisphericLight, dome: SkyDome, options: SkyLightingOptions) {
    this.scene = scene;
    this.key = key;
    this.fill = fill;
    this.dome = dome;
    this.options = options;
    this.probeSize = options.probeSize;
    this.refreshS = options.refreshS;
    // Start fetching the probe's code now, not when the first probe is due.
    void loadProbeModules().catch(() => {});
    const { jumpDayFrac, jumpCover, retryAfterRefreshes, earlyCorrection, earlyMinS } = skyConfig.probe;
    this.schedule = new ProbeSchedule({ refreshS: options.refreshS, jumpDayFrac, jumpCover, retryAfterRefreshes, earlyCorrection, earlyMinS });
    const periods: Record<string, number> = {};
    for (const period of PERIODS) periods[period.id] = 0;
    this.look = { night: 0, lightLevel: 1, shadowDarkness: 0.1, weather: this.weather, periods, skyLight: [1, 1, 1], illuminance: 1, illuminanceClear: 1, illuminanceWeather: 1, cloudRadiance: 0, keyLight: [0, 0, 0], skyRadiance: 0, adaptation: 1, sunElevationDeg: 90, dayFrac: NOON_FRAC };
  }

  /** True while no probe is being made: the environment will not change until the next one starts. */
  get idle(): boolean {
    return !this.refreshing;
  }

  /** True once a probe (or the flat fallback) is the scene's environment. */
  get environmentReady(): boolean {
    return this.scene.environmentTexture !== null && this.scene.environmentTexture !== undefined;
  }

  get usingFallback(): boolean {
    return this.fallback !== null && this.scene.environmentTexture === this.fallback;
  }

  setProbeSize(size: number, refreshS: number): void {
    this.refreshS = refreshS;
    this.schedule.config.refreshS = refreshS;
    if (size === this.probeSize) return;
    this.probeSize = size;
    this.schedule.forceDue();
  }

  setTime(dayFrac: number): void {
    if (Number.isFinite(dayFrac)) this.dayFrac = dayFrac;
  }

  setWeather(mix: WeatherMix): void {
    const w = this.weather;
    w.clear = mix.clear;
    w.overcast = mix.overcast;
    w.rain = mix.rain;
    w.rainAmount = mix.rainAmount;
    w.cover = mix.cover;
  }

  /** Works out this frame's light and sky. Call once per frame, before rendering. */
  update(frameSeconds: number): void {
    if (this.disposed) return;
    const { sun, moon, color, state, look } = this;
    sunDir(this.dayFrac, skyConfig.sun, sun);
    moonDir(sun, skyConfig.moon.liftDeg, moon);
    const elevation = sun.elevationDeg;
    periodWeights(this.dayFrac, PERIODS, skyConfig.periodBlendFrac, look.periods);
    const wl = this.blendWeather();
    const cover = this.weather.cover;

    // Key light: the sun, or the moon once the sun is far enough down. Both are 0 at the switch.
    const takeover = skyConfig.moonTakesOverBelowDeg;
    const lights = this.lights;
    // The key light without the weather's share: the clear-sky reference of the adaptation.
    let keyClear: number;
    if (elevation >= takeover) {
      this.key.direction.set(-sun.x, -sun.y, -sun.z);
      keyClear = sampleNumber(skyConfig.sunIntensity, elevation);
      this.key.intensity = keyClear * wl.keyLightScale;
      sampleColor(skyConfig.sunColor, elevation, color);
      this.key.diffuse.set(color[0], color[1], color[2]);
      lights.keyElevationDeg = elevation;
    } else {
      this.key.direction.set(-moon.x, -moon.y, -moon.z);
      const moonUp = smooth(moon.elevationDeg / 8);
      keyClear = skyConfig.moon.intensity * smooth((takeover - elevation) / 6) * moonUp;
      this.key.intensity = keyClear * wl.keyLightScale;
      this.key.diffuse.set(...skyConfig.moon.color);
      lights.keyElevationDeg = moon.elevationDeg;
    }
    this.key.specular.copyFrom(this.key.diffuse);

    // Fill: the clear sky's diffuse light by day, a moon-coloured floor at night. Under cloud by day
    // the cloud deck (in the probe) is the diffuse light instead; the night floor stays (spec section 7).
    // Brighter until the probe exists.
    const fillBoost = this.environmentReady ? 1 : 4;
    const night = nightWeight(elevation);
    const fillClear = sampleNumber(skyConfig.fillIntensity, elevation) * fillBoost;
    this.fill.intensity = fillClear * (1 - cover * (1 - night));
    sampleColor(skyConfig.fillSky, elevation, color);
    this.fill.diffuse.set(color[0], color[1], color[2]);
    sampleColor(skyConfig.fillGround, elevation, color);
    this.fill.groundColor.set(color[0], color[1], color[2]);

    // Fog.
    sampleColor(skyConfig.fogColor, elevation, color);
    // Under cloud the horizon is the cloud's grey.
    const cloud = state.cloudColor;
    sampleColor(skyConfig.cloudColor, elevation, cloud);
    this.scene.fogColor.set(color[0] + (cloud[0] - color[0]) * cover, color[1] + (cloud[1] - color[1]) * cover, color[2] + (cloud[2] - color[2]) * cover);
    if (this.scene.clearColor) this.scene.clearColor.set(this.scene.fogColor.r, this.scene.fogColor.g, this.scene.fogColor.b, 1);
    // Exponential fog from the air's visibility (Koschmieder: density 3.912 / visibility); the
    // period's and the weather's extinctions add.
    let extinction = wl.extinction + (KOSCHMIEDER / skyConfig.rainVisibilityM) * this.weather.rainAmount;
    for (const period of PERIODS) {
      const weight = look.periods[period.id] ?? 0;
      const periodLook = skyConfig.periods[period.id] as PeriodLook | undefined;
      if (!periodLook || weight <= 0) continue;
      extinction += (KOSCHMIEDER / periodLook.visibilityM) * weight;
    }
    this.scene.fogDensity = extinction;

    // The dome.
    state.sun.set(sun.x, sun.y, sun.z);
    state.moon.set(moon.x, moon.y, moon.z);
    state.sunElevationDeg = elevation;
    state.moonElevationDeg = moon.elevationDeg;
    state.night = nightWeight(elevation);
    state.stars = smooth((-elevation - 6) / 8);
    state.twilight = smooth((elevation + 12) / 9) * smooth((3 - elevation) / 4) * (1 - 0.8 * cover);
    state.cover = cover;
    state.turbidity = wl.turbidity;
    const radiance = sampleNumber(skyConfig.skyRadiance, elevation);
    state.probeSkyGain = skyConfig.probeSkyScale / Math.max(radiance, 1e-3);
    state.probeOverlayGain = skyConfig.probeOverlayScale / Math.max(radiance, 1e-3);
    // The ground half follows the daylight: after the overlay's gain and environmentIntensity it is probeGround × radiance.
    state.probeGround[0] = skyConfig.probeGround[0] / state.probeOverlayGain;
    state.probeGround[1] = skyConfig.probeGround[1] / state.probeOverlayGain;
    state.probeGround[2] = skyConfig.probeGround[2] / state.probeOverlayGain;

    // Light under cloud (design phase-6-readability 2.3, review): at the same sun height the weather
    // lets through `transmission` of the clear sky's horizontal illuminance, never more. What the
    // direct light and the fill do not bring is the cloud's diffuse light, and the cloud deck the
    // water mirrors has that radiance (a uniform sky of radiance L lights a white surface facing up
    // to L in Babylon's units: E = pi L, Lambert divides by pi). The environment's own share of a
    // clear sky is left out of the clear reference (under 2 % of it by day).
    sampleColor(skyConfig.fillSky, elevation, color);
    const fillSkyLum = luminance(color[0], color[1], color[2]);
    const keyLum = luminance(this.key.diffuse.r, this.key.diffuse.g, this.key.diffuse.b);
    const sinKey = Math.max(0, Math.sin((lights.keyElevationDeg * Math.PI) / 180));
    const illuminanceClear = keyClear * keyLum * sinKey + fillClear * fillSkyLum;
    const direct = this.key.intensity * keyLum * sinKey;
    const budget = wl.transmission * illuminanceClear;
    // Twilight floor: the scene never gets darker than the night of the same weather. The game's night is
    // lit far above the real moon for readability (spec section 7), while the sun's and the sky's light
    // fade out below the horizon and the moon's comes in only as the sun sinks, so around sunrise and
    // sunset the scene fell below the night next to it: under cloud to nothing at all (seed-4 held-out set,
    // 2026-12-08: horizontal illuminance 0.000 at −0.4° under overcast), under a clear sky to about half
    // the night. A real twilight is always brighter than moonlight, so what is missing is made up: under
    // cloud by the cloud deck (the deck's radiance keeps matching the diffuse light, spec section 7), under
    // a clear sky by the fill (the sky's diffuse light), split by cover in between. The night's light is
    // taken as the full night begins (sun at nightFullDeg, the moon opposite it, liftDeg higher) with this
    // weather's key scale; a cloudy night is never brighter than a clear one, so the scene is still never
    // brighter under cloud than under a clear sky. By day the light is far above it and nothing changes.
    sampleColor(skyConfig.fillSky, skyConfig.nightFullDeg, color);
    const nightFill = sampleNumber(skyConfig.fillIntensity, skyConfig.nightFullDeg) * fillBoost * luminance(color[0], color[1], color[2]);
    const moonAtNight = skyConfig.moon.intensity * luminance(...skyConfig.moon.color) * Math.sin(((skyConfig.moon.liftDeg - skyConfig.nightFullDeg) * Math.PI) / 180);
    const floorWeather = nightFill + moonAtNight * wl.keyLightScale;
    const floorClear = nightFill + moonAtNight;
    let fillPart = this.fill.intensity * fillSkyLum;
    let cloudRadiance = cover > 0 ? Math.max(0, budget - direct - fillPart) : 0;
    const missing = floorWeather - (direct + fillPart + cloudRadiance * cover);
    if (missing > 0) {
      cloudRadiance += cover > 0 ? missing : 0;
      fillPart += missing * (1 - cover);
      this.fill.intensity = fillPart / Math.max(fillSkyLum, 1e-6);
    }
    // Under cloud the night fill hands its light to the deck from skyConfig.cloudTakeoverFromDeg on, not only
    // from nightFullDeg (the night weight): the same light (the model's illuminance does not change, so
    // neither does the adaptation), but it now comes from the deck, which the water mirrors, as an overcast
    // sky brightens in nautical twilight. Without it the deck stayed black until the sun was 8° down while
    // the exposure already fell towards the day's, and the lake under cloud at −8° to −10° was darker than
    // the night next to it (backlog row "Ánh sáng nhảy bậc ...", item b). Nothing moves by day (both weights
    // 0 from nightFromDeg up) or at night (both 1 below cloudTakeoverFromDeg), nor under a clear sky.
    const handed = cover > 0 ? fillClear * cover * Math.max(0, night - cloudNightWeight(elevation)) : 0;
    if (handed > 0) {
      this.fill.intensity -= handed;
      fillPart -= handed * fillSkyLum;
      cloudRadiance += (handed * fillSkyLum) / cover;
    }
    look.cloudRadiance = cloudRadiance;
    // The clear-sky reference of the adaptation has the same floor, so a twilight is not read as bad weather.
    look.illuminanceClear = Math.max(illuminanceClear, floorClear);
    look.illuminanceWeather = direct + fillPart + cloudRadiance * cover;
    // The deck in the probe: its colour curve (also what the display sky shows) scaled to that radiance.
    const deckLum = luminance(cloud[0], cloud[1], cloud[2]) * DECK_ALPHA * Math.max(cover, skyConfig.probe.deckMinCover) * OVERLAY_LIT;
    state.probeCloudGain = deckLum > 1e-6 ? cloudRadiance / deckLum : 0;
    this.dome.apply(state);
    // What a probe rendered this frame holds: the deck at this radiance (fading below deckMinCover), and
    // the glow and the night sky as the overlay draws them (under the deck they lose DECK_DIMS_LIGHT of its opacity).
    this.frameRadiance = radiance;
    const underDeck = 1 - DECK_ALPHA * DECK_DIMS_LIGHT * cover;
    this.frameParts[PART_DECK] = deckLum > 1e-6 ? cloudRadiance * Math.min(1, cover / skyConfig.probe.deckMinCover) : 0;
    this.frameParts[PART_GLOW] = OVERLAY_LIT * GLOW_LUMINANCE * state.twilight * underDeck;
    this.frameParts[PART_NIGHT] = OVERLAY_LIT * NIGHT_LUMINANCE * state.night * underDeck;
    // The probe holds sky × scale / radiance(when rendered); multiplying by radiance(now) gives the
    // sky's real brightness, and between two probes it follows the sun smoothly instead of in steps.
    // The deck, the glow and the night sky follow their own radiance, not the sky's (environmentIntensityBetweenProbes).
    this.readEnvironmentLight();
    const base = skyConfig.environmentIntensity * radiance * (this.usingFallback ? sampleNumber(skyConfig.fallbackLevel, elevation) : 1);
    this.scene.environmentIntensity = this.usingFallback
      ? base
      : environmentIntensityBetweenProbes(base, radiance, this.envRadiance, this.envParts, this.frameParts, luminance(lights.envMean[0], lights.envMean[1], lights.envMean[2]), PART_SHARES);
    // How far the probe in use is from the sky now: far enough, and the next probe comes early (ProbeSchedule).
    this.correction = base > 0 ? this.scene.environmentIntensity / base : 1;

    // The light as numbers: what a line mirrors, and what the eye adapts to.
    this.key.diffuse.toArray(lights.keyColor);
    lights.keyIntensity = this.key.intensity;
    this.fill.diffuse.toArray(lights.fillSky);
    this.fill.groundColor.toArray(lights.fillGround);
    lights.fillIntensity = this.fill.intensity;
    lights.environmentIntensity = this.scene.environmentIntensity;
    meanIrradiance(lights, look.skyLight);
    look.illuminance = horizontalIlluminance(lights);
    this.key.diffuse.scaleToRef(this.key.intensity, this.keyScratch).toArray(look.keyLight);
    look.skyRadiance = this.scene.environmentIntensity * luminance(lights.envUp[0], lights.envUp[1], lights.envUp[2]);
    // Exposure: the sun-height curve times the adaptation to what the weather takes away (the
    // budget above, so the same number the lights follow), never below 1: bad weather never
    // darkens the picture. A jump of the drawn time or weather (the probe's thresholds) settles at
    // once, as a cut would, until a new environment (probe or fallback) is in; otherwise it eases.
    const target = Math.max(1, adaptationTarget(look.illuminanceWeather, look.illuminanceClear, skyConfig.adaptation.share));
    const dayJump = Math.abs(this.dayFrac - this.lastAdaptFrac);
    const jumped = Number.isNaN(this.lastAdaptFrac) || Math.min(dayJump, 1 - dayJump) > skyConfig.probe.jumpDayFrac || Math.abs(cover - this.lastAdaptCover) > skyConfig.probe.jumpCover;
    if (jumped) this.adaptSnapUntilProbes = this.environmentsMade + 1;
    look.adaptation = jumped || this.environmentsMade < this.adaptSnapUntilProbes ? target : adaptStep(look.adaptation, target, frameSeconds, skyConfig.adaptation.timeConstantS);
    this.lastAdaptFrac = this.dayFrac;
    this.lastAdaptCover = cover;
    this.scene.imageProcessingConfiguration.exposure = sampleNumber(skyConfig.exposure, elevation) * look.adaptation;

    look.night = night;
    look.lightLevel = sampleNumber(skyConfig.lightLevel, elevation) * (1 + (skyConfig.overcastLightLevel - 1) * cover);
    // Moonlight casts faint shadows only.
    look.shadowDarkness = Math.max(wl.shadowDarkness, 0.1 + 0.6 * state.night);
    look.sunElevationDeg = elevation;
    look.dayFrac = this.dayFrac;

    this.scheduleProbe(frameSeconds);
  }

  /** Diagnostics: what the environment is and how the last probe went. */
  debug() {
    const env = this.scene.environmentTexture;
    const sh = env?.sphericalPolynomial ?? null;
    return {
      environmentReady: this.environmentReady,
      fallback: this.usingFallback,
      failed: this.schedule.failing,
      probesMade: this.probesMade,
      lastProbeMs: Math.round(this.lastProbeMs),
      probeSize: this.probeSize,
      environmentIntensity: this.scene.environmentIntensity,
      /** Radiance of the cloud deck in the probe that is the environment, and now (environmentIntensityBetweenProbes). */
      probeDeck: this.envParts[PART_DECK],
      deckNow: this.frameParts[PART_DECK],
      /** The same for the twilight glow and the night sky. */
      probeGlow: this.envParts[PART_GLOW],
      glowNow: this.frameParts[PART_GLOW],
      probeNight: this.envParts[PART_NIGHT],
      nightNow: this.frameParts[PART_NIGHT],
      /** environmentIntensity over the sky's curve alone; beyond skyConfig.probe.earlyCorrection the next probe comes early. */
      correction: this.correction,
      exposure: this.scene.imageProcessingConfiguration.exposure,
      keyIntensity: this.key.intensity,
      fillIntensity: this.fill.intensity,
      fogDensity: this.scene.fogDensity,
      /** Meteorological visibility drawn, metres. */
      visibilityM: this.scene.fogDensity > 0 ? KOSCHMIEDER / this.scene.fogDensity : null,
      night: this.look.night,
      lightLevel: this.look.lightLevel,
      illuminance: this.look.illuminance,
      illuminanceClear: this.look.illuminanceClear,
      illuminanceWeather: this.look.illuminanceWeather,
      cloudRadiance: this.look.cloudRadiance,
      skyRadiance: this.look.skyRadiance,
      keyLight: [...this.look.keyLight],
      skyLight: [...this.look.skyLight],
      adaptation: this.look.adaptation,
      probeIdle: !this.refreshing,
      probesPaused: this.probesPaused,
      sunElevationDeg: this.sun.elevationDeg,
      /** The environment's spherical polynomial (linear RGB): its yy and y fields, as Babylon stores them. */
      sh: sh ? { yy: [sh.yy.x, sh.yy.y, sh.yy.z], y: [sh.y.x, sh.y.y, sh.y.z] } : null,
      /** Diffuse light of the environment as PBR draws it (harmonics, before environmentIntensity, linear RGB): facing up, and the mean over all directions. */
      envUp: [...this.lights.envUp],
      envMean: [...this.lights.envMean],
      textures: this.scene.getEngine().getLoadedTexturesCache().length,
      /** Constants.TEXTURETYPE_*: 0 byte (LDR, sky clamped to 1), 1 float, 2 half float. */
      environmentType: env?.textureType ?? null,
      halfFloatRender: this.scene.getEngine().getCaps().textureHalfFloatRender,
    };
  }

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    if (this.scene.environmentTexture === this.probe?.cubeTexture || this.scene.environmentTexture === this.fallback) this.scene.environmentTexture = null;
    this.probe?.dispose();
    this.probe = null;
    this.fallback?.dispose();
    this.fallback = null;
    this.camera?.dispose();
    this.camera = null;
    this.filterHold?.release();
    this.filterHold = null;
  }

  private blendWeather() {
    const out = this.weatherLook;
    out.keyLightScale = out.transmission = out.turbidity = out.extinction = out.shadowDarkness = out.wind = 0;
    for (const id of WEATHER_IDS) {
      const weight = this.weather[id];
      if (!(weight > 0)) continue;
      const w: WeatherLook = skyConfig.weather[id];
      out.keyLightScale += w.keyLightScale * weight;
      out.transmission += w.transmission * weight;
      out.turbidity += w.turbidity * weight;
      out.extinction += (KOSCHMIEDER / w.visibilityM) * weight;
      out.shadowDarkness += w.shadowDarkness * weight;
      out.wind += w.wind * weight;
    }
    return out;
  }

  private scheduleProbe(frameSeconds: number): void {
    if (this.schedule.due(frameSeconds, this.dayFrac, this.weather.cover, this.refreshing || this.probesHeld || this.probesPaused || !this.dome.ready, this.correction)) void this.makeProbe();
  }

  /**
   * The environment's diffuse light (its spherical harmonics, as PBR draws them: probeHarmonics.ts
   * environmentLight) on a surface facing up and averaged over all directions, read once per environment texture. The polynomial of a new probe is read
   * back before it becomes the environment (makeProbe); the fallback's arrives a few frames later.
   */
  private readEnvironmentLight(): void {
    const env = this.scene.environmentTexture;
    const lights = this.lights;
    if (!env) {
      this.envReadFrom = -1;
      lights.envUp.fill(0);
      lights.envMean.fill(0);
      return;
    }
    if (env.uniqueId === this.envReadFrom) return;
    const sh = env.sphericalPolynomial;
    if (!sh) return;
    this.envReadFrom = env.uniqueId;
    environmentLight(sh, lights.envUp, lights.envMean);
  }


  private async makeProbe(): Promise<void> {
    this.refreshing = true;
    const started = performance.now();
    const { scene } = this;
    let probe: ReflectionProbe | null = null;
    try {
      if (this.failNextProbe) {
        this.failNextProbe = false;
        throw new Error('sky probe failure requested for diagnostics');
      }
      // Loaded with the first probe, not at start-up: the world draws before any probe exists anyway.
      const [{ ReflectionProbe }, { HDRFiltering }, { FreeCamera }, { HdrFilterHold: Hold }] = await loadProbeModules();
      // The first probe is small and cheaply filtered so the lake gets its light quickly (design: within 2 s);
      // the full one follows on the next frame.
      const first = this.probesMade === 0 && !this.schedule.failing;
      const size = first ? Math.min(skyConfig.probe.firstSize, this.probeSize) : this.probeSize;
      const quality = first ? skyConfig.probe.firstFilterQuality : skyConfig.probe.filterQuality;
      if (this.disposed) return;
      probe = new ReflectionProbe('sky-probe', size, scene, true, true, true);
      // Not in the scene's probe list: nothing renders that list, and the probe outlives its render texture.
      scene.removeReflectionProbe(probe);
      probe.refreshRate = RenderTargetTexture.REFRESHRATE_RENDER_ONCE;
      probe.position.set(0, 0, 0);
      // The probe's own camera: without it the render target borrows scene.activeCamera, which
      // after a frame with the float inset is the inset camera with its small viewport, and the
      // faces come out as the clear colour only (found by the Phase 6 contrast measurement).
      probe.renderList?.push(...this.dome.probeMeshes);
      const texture = probe.cubeTexture;
      texture.activeCamera = this.probeCamera(FreeCamera);
      let rendered: { radiance: number; parts: Float64Array };
      try {
        rendered = await this.renderedOnce(texture);
      } finally {
        const index = scene.customRenderTargets.indexOf(texture);
        if (index !== -1) scene.customRenderTargets.splice(index, 1);
      }
      if (this.disposed) {
        probe.dispose();
        return;
      }
      const engine = scene.getEngine();
      if (!engine.getCaps().textureLOD || !(engine as unknown as { _features?: { allowTexturePrefiltering?: boolean } })._features?.allowTexturePrefiltering) {
        throw new Error('HDR prefiltering is not available on this device');
      }
      // The steady probes' filter shader stays compiled from one probe to the next (hdrFilterHold.ts);
      // the first, cheaper probe's is made once per scene and not kept.
      if (!first) (this.filterHold ??= new Hold(engine)).hold(quality, texture.gammaSpace);
      await new HDRFiltering(engine, { quality }).prefilter(texture);
      if (this.disposed) {
        probe.dispose();
        return;
      }
      // Diffuse light (spherical harmonics) is read back from the texture asynchronously. Assigning the
      // environment before it is there lights the scene without it for a few frames and then with it:
      // two renders of the same state differ (seen as noise by scripts/contrast-shots.mjs on High).
      // Computed here from the faces the right way up, not by Babylon (probeHarmonics.ts: its own reads the
      // probe's side faces upside down), and set before anything asks the texture for it, so Babylon's own
      // computation never starts.
      const harmonics = await readProbeSphericalPolynomial(texture);
      texture.sphericalPolynomial = harmonics;
      if (this.disposed) {
        probe.dispose();
        return;
      }
      const previous = this.probe;
      this.probe = probe;
      probe = null;
      scene.environmentTexture = this.probe.cubeTexture;
      this.envRadiance = rendered.radiance;
      this.envParts.set(rendered.parts);
      previous?.dispose();
      if (this.schedule.failing) {
        this.schedule.success();
        this.options.onRecovered?.('sky lighting');
      }
      this.probesMade++;
      this.environmentsMade++;
      if (first) this.schedule.forceDue();
      this.lastProbeMs = performance.now() - started;
    } catch (error) {
      probe?.dispose();
      if (!this.disposed) this.useFallback(error);
    } finally {
      this.refreshing = false;
    }
  }

  private camera: Camera | null = null;
  /** Keeps the probe filter's shader compiled between probes; released with the sky. */
  private filterHold: HdrFilterHold | null = null;

  private probeCamera(Free: typeof FreeCameraType): Camera {
    if (!this.camera) {
      const camera = new Free('sky-probe-camera', new Vector3(0, 0, 0), this.scene, false);
      camera.minZ = 0.5;
      camera.maxZ = 5000;
      camera.layerMask = PROBE_LAYER;
      this.camera = camera;
    }
    return this.camera;
  }

  /**
   * Renders the probe once and resolves when all six faces have been drawn with the sky in
   * them. Two traps (found with the float inset on, which makes Babylon check readiness):
   * RenderTargetTexture.isReadyForRendering() fires onAfterUnbindObservable without drawing,
   * and a RENDER_ONCE target whose meshes are not ready for its new render pass yet draws
   * only its clear colour. So the target joins the frame only once it reports ready, and
   * "done" is the sixth face's onAfterRender, not an unbind. Rejects after ~10 s of frames.
   */
  private renderedOnce(texture: RenderTargetTexture): Promise<{ radiance: number; parts: Float64Array }> {
    const { scene } = this;
    return new Promise((resolve, reject) => {
      let frames = 0;
      let queued = false;
      const finish = (error?: Error) => {
        scene.onBeforeRenderObservable.remove(watchdog);
        texture.onAfterRenderObservable.remove(faces);
        // The faces are drawn in one frame, after update(): its sky brightness and parts are what the probe holds.
        if (error) reject(error);
        else resolve({ radiance: this.frameRadiance, parts: this.frameParts.slice() });
      };
      const faces = texture.onAfterRenderObservable.add((face) => {
        if (face === 5) finish();
      });
      const watchdog = scene.onBeforeRenderObservable.add(() => {
        if (this.disposed) return finish(new Error('scene disposed'));
        if (++frames > 600) return finish(new Error('the sky probe did not render'));
        if (!queued && texture.isReadyForRendering()) {
          queued = true;
          texture.resetRefreshCounter();
          scene.customRenderTargets.push(texture);
        }
      });
    });
  }

  /**
   * A flat environment, so PBR keeps drawing and the water still reflects something. Its
   * brightness follows skyConfig.fallbackLevel, matched to real probes. A probe is tried
   * again after skyConfig.probe.retryAfterRefreshes refreshes.
   */
  private useFallback(error: unknown): void {
    this.schedule.failure();
    if (!this.fallback) {
      const [r, g, b] = skyConfig.fallbackColor;
      const face = new Uint8Array([r * 255, g * 255, b * 255, 255]);
      this.fallback = new RawCubeTexture(this.scene, [face, face, face, face, face, face], 1, Constants.TEXTUREFORMAT_RGBA, Constants.TEXTURETYPE_UNSIGNED_BYTE, false);
      this.fallback.name = 'sky-fallback';
    }
    const env: BaseTexture = this.fallback;
    this.scene.environmentTexture = env;
    this.envRadiance = Number.NaN;
    this.envParts.fill(Number.NaN);
    this.environmentsMade++;
    this.probe?.dispose();
    this.probe = null;
    this.options.onProblem('sky lighting', error);
  }
}
