import { Constants } from '@babylonjs/core/Engines/constants';
import type { ShaderMaterial } from '@babylonjs/core/Materials/shaderMaterial';
import { Color3 } from '@babylonjs/core/Maths/math.color';
import { Vector3, Vector4 } from '@babylonjs/core/Maths/math.vector';
import { CreateSphere } from '@babylonjs/core/Meshes/Builders/sphereBuilder';
import type { Mesh } from '@babylonjs/core/Meshes/mesh';
import type { Scene } from '@babylonjs/core/scene';
import type { SkyMaterial } from '@babylonjs/materials/sky/skyMaterial';
import { skyConfig } from './skyConfig';
import { installSkyShaderFix } from './skyShaderFix';

/** Layer of the meshes only the sky probe sees. No camera of the game has this bit. */
export const PROBE_LAYER = 0x10000000;

type RGB = [number, number, number];

/**
 * The cloud deck's opacity at full cover, and how much of the overlay's own light (night sky, glow,
 * stars, moon) it takes away at that opacity: the overlay shader's numbers, also used by SkyLighting to
 * know how bright each part of the probe is.
 */
export const DECK_ALPHA = 0.94;
export const DECK_DIMS_LIGHT = 0.6;

/** Everything the dome needs for one frame. Filled by SkyLighting, read by SkyDome.apply. */
export interface SkyState {
  /** Unit vectors towards the sun and the moon. */
  sun: Vector3;
  moon: Vector3;
  sunElevationDeg: number;
  moonElevationDeg: number;
  /** 0..1: night base colour, stars, moon. */
  night: number;
  stars: number;
  /** Glow on the horizon around the sun, 0..1. */
  twilight: number;
  /** Cloud deck, 0..1. */
  cover: number;
  cloudColor: RGB;
  turbidity: number;
  /** Gains of the probe's sky and overlay: their scale over the sky's expected brightness (skyConfig.skyRadiance). */
  probeSkyGain: number;
  probeOverlayGain: number;
  /** Brightness of the cloud deck in the probe relative to cloudColor (SkyLighting: the light under cloud). */
  probeCloudGain: number;
  /** Colour under the horizon in the probe. */
  probeGround: RGB;
}

export function createSkyState(): SkyState {
  return {
    sun: new Vector3(0, 1, 0),
    moon: new Vector3(0, -1, 0),
    sunElevationDeg: 90,
    moonElevationDeg: -90,
    night: 0,
    stars: 0,
    twilight: 0,
    cover: 0,
    cloudColor: [0.6, 0.62, 0.65],
    turbidity: 3,
    probeSkyGain: 1,
    probeOverlayGain: 1,
    probeCloudGain: 0.4,
    probeGround: [0.05, 0.05, 0.045],
  };
}

const OVERLAY_VERTEX = `precision highp float;
attribute vec3 position;
uniform mat4 world;
uniform mat4 viewProjection;
varying vec3 vDir;
void main(void) {
  vDir = position;
  gl_Position = viewProjection * world * vec4(position, 1.0);
}`;

/**
 * Night, stars, moon, twilight glow and cloud deck, drawn over the Preetham sky with
 * premultiplied alpha: light is added with alpha 0, the cloud deck covers with alpha.
 * PROBE draws in linear HDR scaled by `gain` and paints the lower half as ground.
 * DISPLAY writes what the screen shows; `linearOut` says whether a post-process pipeline
 * will tone-map it (then linear), or the canvas takes it directly (then gamma-encoded).
 */
const OVERLAY_FRAGMENT = `precision highp float;
varying vec3 vDir;
uniform vec3 sunDir;
uniform vec3 moonDir;
uniform float night;
uniform float stars;
uniform float twilight;
uniform float cover;
uniform vec3 cloudColor;
uniform vec3 nightZenith;
uniform vec3 nightHorizon;
uniform vec3 glowColor;
uniform vec3 moonColor;
uniform vec4 moonShape;
uniform vec3 starShape;
uniform vec3 groundColor;
uniform float gain;
uniform float cloudProbe;
uniform float linearOut;

float hash13(vec3 p) {
  p = fract(p * 0.1031);
  p += dot(p, p.zyx + 31.32);
  return fract((p.x + p.y) * p.z);
}

void main(void) {
  vec3 d = normalize(vDir);
  float up = clamp(d.y, 0.0, 1.0);
  vec3 light = mix(nightHorizon, nightZenith, sqrt(up)) * night;

  // Twilight: a warm band on the horizon on the sun's side, fading upwards.
  vec2 flatD = normalize(d.xz + vec2(1e-5));
  vec2 flatS = normalize(sunDir.xz + vec2(1e-5));
  float side = 0.35 + 0.65 * max(dot(flatD, flatS), 0.0);
  light += glowColor * twilight * side * exp(-up * 9.0);

  // Stars: one per grid cell at most, fading towards the horizon.
  vec3 cell = floor(d * starShape.x);
  float h = hash13(cell);
  if (h < starShape.y) {
    vec3 at = (cell + 0.5 + (vec3(hash13(cell + 7.1), hash13(cell + 3.7), hash13(cell + 1.3)) - 0.5) * 0.6) / starShape.x;
    float dist = length(d - normalize(at)) * starShape.x;
    float size = 0.06 + 0.1 * hash13(cell + 11.0);
    float star = smoothstep(size, 0.0, dist) * (0.35 + 0.65 * hash13(cell + 5.0));
    light += vec3(0.9, 0.93, 1.0) * star * starShape.z * stars * smoothstep(0.02, 0.2, d.y) * (1.0 - cover);
  }

  // Full moon: a disc with a soft halo; through cloud only a dim glow is left.
  float cosM = dot(d, moonDir);
  float angle = acos(clamp(cosM, -1.0, 1.0));
  float disc = smoothstep(moonShape.x, moonShape.x * 0.85, angle);
  float mottling = 0.82 + 0.18 * hash13(floor(d * 900.0));
  float halo = exp(-angle / moonShape.y) * moonShape.z;
  float moonVisible = smoothstep(-0.02, 0.03, moonDir.y) * night;
  light += moonColor * (disc * mottling * moonShape.w * (1.0 - 0.85 * cover) + halo * (1.0 - 0.5 * cover)) * moonVisible;

  // Cloud deck: covers the Preetham sky (and its sun) with a flat grey, a little lighter on the sun's side.
  float sunSide = 0.85 + 0.25 * max(dot(d, sunDir), 0.0);
  vec3 cloud = cloudColor * sunSide * mix(0.9, 1.05, up);
  float alpha = cover * ${DECK_ALPHA.toFixed(3)};
  vec3 color = cloud * alpha + light * (1.0 - alpha * ${DECK_DIMS_LIGHT.toFixed(3)});

#ifdef PROBE
  color = cloud * alpha * cloudProbe + light * (1.0 - alpha * ${DECK_DIMS_LIGHT.toFixed(3)});
  // Ground under the horizon: the water reflects it, and it lights things from below.
  float below = smoothstep(0.0, -0.06, d.y);
  color = mix(color, groundColor, below);
  alpha = mix(alpha, 1.0, below);
  gl_FragColor = vec4(color * gain, alpha);
#else
  vec3 shown = linearOut > 0.5 ? color : pow(max(color, vec3(0.0)), vec3(1.0 / 2.2));
  gl_FragColor = vec4(shown, alpha);
#endif
}`;

const UNIFORMS = [
  'world',
  'viewProjection',
  'sunDir',
  'moonDir',
  'night',
  'stars',
  'twilight',
  'cover',
  'cloudColor',
  'nightZenith',
  'nightHorizon',
  'glowColor',
  'moonColor',
  'moonShape',
  'starShape',
  'groundColor',
  'gain',
  'cloudProbe',
  'linearOut',
];

const DEG = Math.PI / 180;

function overlayMaterial(Shader: typeof ShaderMaterial, name: string, scene: Scene, probe: boolean): ShaderMaterial {
  const material = new Shader(
    name,
    scene,
    { vertexSource: OVERLAY_VERTEX, fragmentSource: OVERLAY_FRAGMENT },
    { attributes: ['position'], uniforms: UNIFORMS, defines: probe ? ['#define PROBE'] : [], needAlphaBlending: true },
  );
  material.alphaMode = Constants.ALPHA_PREMULTIPLIED;
  material.backFaceCulling = false;
  material.disableDepthWrite = true;
  const { moon, stars } = skyConfig;
  material.setVector3('nightZenith', new Vector3(...skyConfig.nightZenith));
  material.setVector3('nightHorizon', new Vector3(...skyConfig.nightHorizon));
  material.setVector3('glowColor', new Vector3(...skyConfig.twilightGlow));
  material.setVector3('moonColor', new Vector3(...moon.color));
  // Disc radius and halo width in radians, halo strength, disc brightness.
  material.setVector4('moonShape', new Vector4(moon.discRadiusDeg * DEG, moon.haloRadiusDeg * DEG * 0.35, 0.05, 2.2));
  material.setVector3('starShape', new Vector3(stars.density, stars.share, stars.brightness));
  material.setFloat('gain', 1);
  material.setFloat('cloudProbe', 0.4);
  material.setFloat('linearOut', 0);
  return material;
}

/**
 * The sky: a Preetham SkyMaterial dome (sun, blue sky, sunset colours) with an overlay
 * dome for what Preetham does not do (night, stars, moon, twilight glow, cloud deck),
 * and a second pair the sky probe renders: the same sky in linear HDR without the sun
 * disc (the DirectionalLight already lights with the sun) and with ground below the
 * horizon. Only the probe pair is in the probe's render list (PROBE_LAYER); the cameras
 * never see it.
 */
export class SkyDome {
  readonly probeMeshes: readonly Mesh[];
  private readonly meshes: Mesh[] = [];
  private displaySky: SkyMaterial | null = null;
  private probeSky: SkyMaterial | null = null;
  private disposed = false;
  /** Set once the Preetham material has loaded; the probe needs it. */
  onReady: (() => void) | null = null;
  private displayOverlay: ShaderMaterial | null = null;
  private probeOverlay: ShaderMaterial | null = null;
  private readonly scene: Scene;
  private readonly sunPosition = new Vector3();

  constructor(scene: Scene) {
    this.scene = scene;
    const { dome } = skyConfig;
    const sphere = (name: string, diameter: number) => {
      // Seen from inside: BACKSIDE.
      const mesh = CreateSphere(name, { diameter, segments: 24, sideOrientation: 1 }, scene);
      mesh.isPickable = false;
      mesh.applyFog = false;
      mesh.doNotSyncBoundingInfo = true;
      mesh.alwaysSelectAsActiveMesh = true;
      this.meshes.push(mesh);
      return mesh;
    };

    // Until the sky materials have loaded the domes are hidden and the clear colour (the horizon's)
    // is the sky. They are loaded on their own so they stay out of the start-up chunk.
    const display = sphere('sky-display', dome.displayDiameterM);
    display.infiniteDistance = true;
    display.receiveShadows = false;
    display.isVisible = false;
    const overlay = sphere('sky-overlay', dome.overlayDiameterM);
    overlay.infiniteDistance = true;
    overlay.isVisible = false;

    const probeSky = sphere('sky-probe', dome.probeDiameterM);
    probeSky.layerMask = PROBE_LAYER;
    probeSky.isVisible = false;
    const probeOverlay = sphere('sky-probe-overlay', dome.probeDiameterM * 0.95);
    probeOverlay.layerMask = PROBE_LAYER;
    probeOverlay.isVisible = false;
    this.probeMeshes = [probeSky, probeOverlay];

    Promise.all([import('@babylonjs/materials/sky/skyMaterial'), import('@babylonjs/core/Materials/shaderMaterial'), import('@babylonjs/materials/sky/sky.fragment')]).then(
      ([{ SkyMaterial }, { ShaderMaterial }, { skyPixelShader }]) => {
        // Before any SkyMaterial compiles: otherwise the probe's cloudy sky is NaN (black) on GPUs whose pow(negative) is NaN.
        installSkyShaderFix(skyPixelShader);
        if (this.disposed) return;
        this.displayOverlay = overlayMaterial(ShaderMaterial, 'sky-overlay', scene, false);
        overlay.material = this.displayOverlay;
        overlay.isVisible = true;
        this.probeOverlay = overlayMaterial(ShaderMaterial, 'sky-probe-overlay', scene, true);
        probeOverlay.material = this.probeOverlay;
        probeOverlay.isVisible = true;
        const displaySky = new SkyMaterial('sky-display', scene);
        displaySky.backFaceCulling = false;
        displaySky.useSunPosition = true;
        displaySky.dithering = true;
        display.material = displaySky;
        display.isVisible = true;
        // The probe's own sky: raw HDR, the sun disc hidden behind a full cloud over the sun only
        // (SkyMaterial.cloudiness softens the disc, not the sky), no fog.
        const probeMaterial = new SkyMaterial('sky-probe', scene);
        probeMaterial.backFaceCulling = false;
        probeMaterial.useSunPosition = true;
        probeMaterial.rawHdrOutput = true;
        probeMaterial.cloudiness = 1;
        probeSky.material = probeMaterial;
        probeSky.isVisible = true;
        this.displaySky = displaySky;
        this.probeSky = probeMaterial;
        if (this.lastState) this.apply(this.lastState);
        this.loaded = true;
        this.onReady?.();
      },
      (error: unknown) => {
        // Without them the clear colour is the sky; the probe falls back to flat light.
        console.warn('[sky] the sky material could not be loaded', error);
        this.loaded = true;
        if (!this.disposed) this.onReady?.();
      },
    );
  }

  /** True once the Preetham sky has loaded (or failed to): a probe may be made. */
  get ready(): boolean {
    return this.loaded;
  }

  private loaded = false;

  private lastState: SkyState | null = null;

  /** Copies the state into the materials. Call once per frame. */
  apply(state: SkyState): void {
    // Preetham reads the sun as a point far away along this direction.
    this.lastState = state;
    state.sun.scaleToRef(1000, this.sunPosition);
    for (const sky of [this.displaySky, this.probeSky]) {
      if (!sky) continue;
      sky.sunPosition.copyFrom(this.sunPosition);
      sky.turbidity = state.turbidity;
    }
    if (this.probeSky) this.probeSky.luminance = state.probeSkyGain;
    const linearOut = this.scene.imageProcessingConfiguration.applyByPostProcess ? 1 : 0;
    for (const material of [this.displayOverlay, this.probeOverlay]) {
      if (!material) continue;
      material.setVector3('sunDir', state.sun);
      material.setVector3('moonDir', state.moon);
      material.setFloat('night', state.night);
      material.setFloat('stars', state.stars);
      material.setFloat('twilight', state.twilight);
      material.setFloat('cover', state.cover);
      material.setColor3('cloudColor', this.cloud.set(...state.cloudColor));
    }
    this.displayOverlay?.setFloat('linearOut', linearOut);
    this.probeOverlay?.setFloat('gain', state.probeOverlayGain);
    this.probeOverlay?.setFloat('cloudProbe', state.probeCloudGain);
    this.probeOverlay?.setColor3('groundColor', this.ground.set(...state.probeGround));
  }

  private readonly cloud = new Color3();
  private readonly ground = new Color3();

  dispose(): void {
    for (const mesh of this.meshes) mesh.dispose(false, false);
    this.meshes.length = 0;
    this.disposed = true;
    this.onReady = null;
    this.displaySky?.dispose();
    this.probeSky?.dispose();
    this.displayOverlay?.dispose();
    this.probeOverlay?.dispose();
  }
}
