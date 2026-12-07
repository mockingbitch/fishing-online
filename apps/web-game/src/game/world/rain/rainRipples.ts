import type { Material } from '@babylonjs/core/Materials/material';
import { MaterialPluginBase } from '@babylonjs/core/Materials/materialPluginBase';
import type { MaterialDefines } from '@babylonjs/core/Materials/materialDefines';
import type { UniformBuffer } from '@babylonjs/core/Materials/uniformBuffer';
import { rainConfig } from './rainConfig';

/** ShaderLanguage.GLSL: the plugin is written for WebGL2 only. */
const GLSL = 0;

/**
 * Raindrops on the water, drawn in the water material's normals: on a grid of
 * `cellM`, each cell gets a drop now and then at a random point; its ring grows to
 * 5–15 cm in `lifeS` and fades. How many cells have a drop at once follows the rain's
 * strength. The rings are small, many and even, so they never look like the clustered,
 * repeating dimples of feeding tilapia (spec section 7: 0.3–0.6 m rings in clusters of 3–5).
 *
 * Each pixel looks at its own cell and the eight around it, so a ring is not cut off at
 * cell edges. Far from the camera the rings fade out, before they shimmer.
 * Only a uniform changes per frame; the shader is compiled once, rain or not.
 */
export class RainRipplesPlugin extends MaterialPluginBase {
  /** 0..1: share of the rain drawn (rain weight × intensity). */
  amount = 0;
  /** Seconds; advances with the frame clock unless paused for pictures. */
  time = 0;

  constructor(material: Material) {
    super(material, 'RainRipples', 210, { RAIN_RIPPLES: false });
    this._enable(true);
  }

  override getClassName(): string {
    return 'RainRipplesPlugin';
  }

  override isCompatible(shaderLanguage: number): boolean {
    return shaderLanguage === GLSL;
  }

  override prepareDefines(defines: MaterialDefines): void {
    defines['RAIN_RIPPLES'] = true;
  }

  override getUniforms() {
    return {
      ubo: [
        { name: 'rainRipple', size: 4, type: 'vec4' },
        { name: 'rainShape', size: 4, type: 'vec4' },
      ],
      fragment: `#ifdef RAIN_RIPPLES
uniform vec4 rainRipple;
uniform vec4 rainShape;
#endif`,
    };
  }

  override bindForSubMesh(uniformBuffer: UniformBuffer): void {
    const c = rainConfig.ripples;
    // amount, time, fade start, fade end; cell size, life, smallest and largest ring radius.
    uniformBuffer.updateFloat4('rainRipple', this.amount, this.time, c.fadeFromM, c.fadeToM);
    uniformBuffer.updateFloat4('rainShape', c.cellM, c.lifeS, c.minRadiusM, c.maxRadiusM);
  }

  override getCustomCode(shaderType: string) {
    if (shaderType !== 'fragment') return null;
    const c = rainConfig.ripples;
    return {
      CUSTOM_FRAGMENT_DEFINITIONS: `#ifdef RAIN_RIPPLES
float rainHash(vec2 p, float k) {
  vec3 q = fract(vec3(p.xyx) * 0.1031 + k * 0.137);
  q += dot(q, q.yzx + 33.33);
  return fract((q.x + q.y) * q.z);
}
// Slope of the rain rings at a point of the water: xz, to be added to the normal.
vec2 rainSlope(vec2 at, float amount, float time) {
  float cell = rainShape.x;
  float life = rainShape.y;
  // A cell may hold a drop once per cycle; the cycle is a little longer than a ring lives.
  float cycle = life * ${c.cycleOverLife.toFixed(3)};
  vec2 base = floor(at / cell);
  vec2 slope = vec2(0.0);
  for (int j = -1; j <= 1; j++) {
    for (int i = -1; i <= 1; i++) {
      vec2 id = base + vec2(float(i), float(j));
      float offset = rainHash(id, 1.0) * cycle;
      float t = time + offset;
      float cyc = floor(t / cycle);
      float age = t - cyc * cycle;
      if (age > life || rainHash(id, cyc + 2.0) > amount) continue;
      vec2 centre = (id + vec2(rainHash(id, cyc + 3.0), rainHash(id, cyc + 4.0))) * cell;
      float size = mix(rainShape.z, rainShape.w, rainHash(id, cyc + 5.0));
      float u = age / life;
      float radius = size * sqrt(u);
      vec2 delta = at - centre;
      float dist = length(delta);
      float x = (dist - radius) / ${c.ringWidthM.toFixed(4)};
      // A crest just outside a trough: the derivative of a narrow bump.
      float wave = -x * exp(-x * x) * (1.0 - u) * (1.0 - u);
      slope += wave * delta / max(dist, 1e-4);
    }
  }
  return slope;
}
#endif`,
      CUSTOM_FRAGMENT_BEFORE_LIGHTS: `#ifdef RAIN_RIPPLES
if (rainRipple.x > 0.001) {
  float rainDistance = length(vEyePosition.xyz - vPositionW);
  float rainFade = 1.0 - smoothstep(rainRipple.z, rainRipple.w, rainDistance);
  if (rainFade > 0.0) {
    vec2 rainS = rainSlope(vPositionW.xz, rainRipple.x, rainRipple.y) * ${c.strength.toFixed(3)} * rainFade;
    normalW = normalize(normalW + vec3(rainS.x, 0.0, rainS.y));
  }
}
#endif`,
    };
  }
}
