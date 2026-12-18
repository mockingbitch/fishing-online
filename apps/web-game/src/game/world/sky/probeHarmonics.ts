import type { BaseTexture } from '@babylonjs/core/Materials/Textures/baseTexture';
import { SphericalPolynomial } from '@babylonjs/core/Maths/sphericalPolynomial';
import { CubeMapToSphericalPolynomialTools } from '@babylonjs/core/Misc/HighDynamicRange/cubemapToSphericalPolynomial';

/**
 * Diffuse light (spherical harmonics) of the sky probe, computed from its faces the right way up.
 *
 * Why not Babylon's own (texture.sphericalPolynomial on a render target): a ReflectionProbe renders each
 * face with an ordinary projection into a WebGL cube face, so every face is stored upside down relative to
 * the cube-map layout, and it renders the −Y view into the +Y face and the +Y view into −Y. The cube as
 * stored is the world mirrored in y (reflections read it right because the render target is INVCUBIC_MODE:
 * the shaders flip y of the lookup direction). CubeMapToSphericalPolynomialTools, for a render target,
 * swaps +Y and −Y back but reads the four side faces as stored, so the harmonics mix the two frames: the
 * side faces' upper halves count as lower halves. They kept ~11 % of the sky's up-down gradient (a sky
 * bright above the horizon and black below gave up 0.554, down 0.446 instead of 1 and 0; probe of a
 * synthetic sphere, 2026-12-17, the same on SwiftShader and on the GPU through ANGLE/OpenGL: the layout is
 * WebGL's, not the driver's).
 *
 * Here the harmonics are taken of the cube as stored (faces in WebGL order, the layout the tool's face
 * table follows) and then mirrored in y: the terms odd in y (y, xy, yz) change sign. That is the world
 * frame, which PBR evaluates with the world normal in the vertex shader (USESPHERICALINVERTEX, what every
 * PBR material of the game uses: SH in the fragment shader, which flips y for INVCUBIC_MODE, is only taken
 * with two-sided lighting, real-time filtering, a diffuse roughness texture or ≤ 8 varying vectors, and
 * WebGL2 guarantees 15).
 */

type Face = Float32Array | Uint8Array | Uint16Array;

/** Probe faces as BaseTexture.readPixels returns them (rows in WebGL order), in WebGL face order +X, −X, +Y, −Y, +Z, −Z. */
export function probeSphericalPolynomial(faces: readonly Face[], size: number, gammaSpace: boolean): SphericalPolynomial {
  if (faces.length !== 6) throw new Error(`a cube has 6 faces, got ${faces.length}`);
  const [right, left, up, down, front, back] = faces as [Face, Face, Face, Face, Face, Face];
  const stored = CubeMapToSphericalPolynomialTools.ConvertCubeMapToSphericalPolynomial({
    size,
    right,
    left,
    up,
    down,
    front,
    back,
    format: 5, // Constants.TEXTUREFORMAT_RGBA: readPixels always returns RGBA.
    type: right instanceof Float32Array ? 1 : 0, // TEXTURETYPE_FLOAT or UNSIGNED_BYTE, as the tool decides it.
    gammaSpace,
  });
  // A new polynomial (no cached harmonics): PBR derives its harmonics from these fields (preScaledHarmonics).
  const world = new SphericalPolynomial();
  world.x.copyFrom(stored.x);
  world.y.copyFrom(stored.y).scaleInPlace(-1);
  world.z.copyFrom(stored.z);
  world.xx.copyFrom(stored.xx);
  world.yy.copyFrom(stored.yy);
  world.zz.copyFrom(stored.zz);
  world.xy.copyFrom(stored.xy).scaleInPlace(-1);
  world.yz.copyFrom(stored.yz).scaleInPlace(-1);
  world.zx.copyFrom(stored.zx);
  return world;
}

/**
 * Reads the six faces of a prefiltered probe (mip 0) back and computes its diffuse light. The same reads
 * Babylon's own computation makes (readPixels per face, renderer not flushed, data converted to float or
 * byte), so the readback is no more or less blocking than before.
 */
export async function readProbeSphericalPolynomial(texture: BaseTexture): Promise<SphericalPolynomial> {
  (texture.getScene()?.getEngine() as { flushFramebuffer?: () => void } | undefined)?.flushFramebuffer?.();
  const reads: Promise<ArrayBufferView>[] = [];
  for (let face = 0; face < 6; face++) {
    const read = texture.readPixels(face, 0, null, false);
    if (!read) throw new Error(`the sky probe's face ${face} could not be read back`);
    reads.push(read);
  }
  const faces = (await Promise.all(reads)) as Face[];
  return probeSphericalPolynomial(faces, texture.getSize().width, texture.gammaSpace);
}

/**
 * The diffuse light of an environment as PBR draws it (SPHERICAL_HARMONICS, Babylon's default: the
 * pre-scaled harmonics, not the polynomial's fields, which carry the cosine lobe a second time and would
 * give 2/3 of the linear terms and 1/4 of the quadratic ones), on a surface facing up and averaged over all
 * directions, linear RGB, written into the two arrays.
 */
export function environmentLight(polynomial: SphericalPolynomial, up: [number, number, number], mean: [number, number, number]): void {
  const h = polynomial.preScaledHarmonics;
  // Normal (0, 1, 0) in harmonicsFunctions: L00 + L1_1·y + L20·(3z² − 1) + L22·(x² − y²).
  up[0] = h.l00.x + h.l1_1.x - h.l20.x - h.l22.x;
  up[1] = h.l00.y + h.l1_1.y - h.l20.y - h.l22.y;
  up[2] = h.l00.z + h.l1_1.z - h.l20.z - h.l22.z;
  // Every term but L00 averages to 0 over the sphere.
  mean[0] = h.l00.x;
  mean[1] = h.l00.y;
  mean[2] = h.l00.z;
}
