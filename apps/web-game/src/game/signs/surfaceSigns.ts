import { PBRMaterial } from '@babylonjs/core/Materials/PBR/pbrMaterial';
import { Color3 } from '@babylonjs/core/Maths/math.color';
import { CreateDisc } from '@babylonjs/core/Meshes/Builders/discBuilder';
import { CreateSphere } from '@babylonjs/core/Meshes/Builders/sphereBuilder';
import { CreateTorus } from '@babylonjs/core/Meshes/Builders/torusBuilder';
import { Mesh } from '@babylonjs/core/Meshes/mesh';
import { VertexData } from '@babylonjs/core/Meshes/mesh.vertexData';
import type { Scene } from '@babylonjs/core/scene';
import type { QualityLevel } from '../quality';
import { ELEMENT, POOL_SIZES, SignField, signLook } from './signField';
import type { AcceptedSign } from './signIntake';

/** Part of a flat ring, `sweep` radians long, outer diameter 1: the turning mark inside a swirl. */
function crescentData(sweep: number, innerRadius: number): VertexData {
  const steps = 24;
  const positions: number[] = [];
  const normals: number[] = [];
  const indices: number[] = [];
  for (let i = 0; i <= steps; i++) {
    const u = i / steps;
    const angle = u * sweep;
    // Tapers to a point at both ends, like a comma.
    const width = (0.5 - innerRadius) * Math.sin(Math.PI * u);
    const outer = 0.5;
    const inner = outer - width;
    positions.push(Math.cos(angle) * inner, 0, Math.sin(angle) * inner, Math.cos(angle) * outer, 0, Math.sin(angle) * outer);
    normals.push(0, 1, 0, 0, 1, 0);
    if (i < steps) {
      const a = i * 2;
      indices.push(a, a + 2, a + 1, a + 1, a + 2, a + 3);
    }
  }
  const data = new VertexData();
  data.positions = positions;
  data.normals = normals;
  data.indices = indices;
  return data;
}

/**
 * Draws surface signs: one small mesh per slot of the SignField, positioned and
 * faded every frame from its arrays. Meshes are ordinary scene meshes on the default
 * layer, so the float inset camera shows whatever happens inside its view.
 *
 * Everything is created once; a sign only switches meshes on. dispose() releases the
 * meshes and both materials.
 */
export class SurfaceSigns {
  readonly field: SignField;
  private readonly meshes: Mesh[] = [];
  private readonly materials: PBRMaterial[] = [];
  private readonly waterLevel: number;

  constructor(scene: Scene, waterLevel: number, quality: QualityLevel) {
    this.waterLevel = waterLevel;
    this.field = new SignField(quality);

    // Lit like the water (sun, fill, environment), no light of their own: no factor per hour or weather.
    const material = (name: string, color: Color3) => {
      const made = new PBRMaterial(`sign-${name}`, scene);
      made.albedoColor = color;
      made.metallic = 0;
      made.roughness = signLook.roughness;
      made.transparencyMode = PBRMaterial.PBRMATERIAL_ALPHABLEND;
      made.disableDepthWrite = true;
      made.backFaceCulling = false;
      this.materials.push(made);
      return made;
    };
    const bright = material('ring', new Color3(0.9, 0.97, 1));
    const pale = material('foam', new Color3(0.72, 0.84, 0.86));

    // One source mesh per shape; every other slot is a clone that shares its geometry.
    const sources: Mesh[] = [];
    // Small rings are thick for their size, or they would be thinner than a pixel from the bank.
    sources[ELEMENT.smallRing] = CreateTorus('sign-small-ring', { diameter: 1, thickness: 0.16, tessellation: 20 }, scene);
    sources[ELEMENT.wideRing] = CreateTorus('sign-wide-ring', { diameter: 1, thickness: 0.035, tessellation: 40 }, scene);
    sources[ELEMENT.bubble] = CreateSphere('sign-bubble', { diameter: 1, segments: 6 }, scene);
    sources[ELEMENT.foam] = CreateDisc('sign-foam', { radius: 0.5, tessellation: 20 }, scene);
    const crescent = new Mesh('sign-crescent', scene);
    crescentData(Math.PI * 1.3, 0.4).applyToMesh(crescent);
    sources[ELEMENT.crescent] = crescent;
    // The disc is built facing the camera axis; lay it on the water.
    (sources[ELEMENT.foam] as Mesh).rotation.x = Math.PI / 2;

    POOL_SIZES.forEach((size, type) => {
      const source = sources[type] as Mesh;
      for (let i = 0; i < size; i++) {
        const mesh = i === 0 ? source : source.clone(`${source.name}-${i}`);
        mesh.material = type === ELEMENT.foam ? pale : bright;
        mesh.isPickable = false;
        mesh.isVisible = false;
        mesh.receiveShadows = false;
        this.meshes.push(mesh);
      }
    });
  }

  setQuality(level: QualityLevel): void {
    this.field.setQuality(level);
  }

  spawn(sign: AcceptedSign): void {
    this.field.spawn(sign);
  }

  /** Call once per frame. */
  update(frameSeconds: number): void {
    const field = this.field;
    field.update(frameSeconds);
    for (let i = 0; i < field.slotCount; i++) {
      const mesh = this.meshes[i] as Mesh;
      const visibility = field.visibility[i] as number;
      if (field.active[i] === 0 || visibility <= 0.003) {
        if (mesh.isVisible) mesh.isVisible = false;
        continue;
      }
      const type = field.type[i];
      const scale = field.scale[i] as number;
      mesh.isVisible = true;
      mesh.visibility = visibility;
      if (type === ELEMENT.foam) {
        mesh.position.set(field.x[i] as number, this.waterLevel + 0.012, field.z[i] as number);
        mesh.scaling.set(scale, scale, 1);
      } else if (type === ELEMENT.bubble) {
        // Half out of the water, a little squashed.
        mesh.position.set(field.x[i] as number, this.waterLevel + 0.01, field.z[i] as number);
        mesh.scaling.set(scale, scale * 0.7, scale);
      } else {
        mesh.position.set(field.x[i] as number, this.waterLevel + (type === ELEMENT.crescent ? 0.02 : 0.025), field.z[i] as number);
        mesh.scaling.set(scale, type === ELEMENT.crescent ? 1 : Math.min(1, scale), scale);
        mesh.rotation.y = field.rotation[i] as number;
      }
    }
  }

  /** Takes every sign off the water at once. */
  clear(): void {
    this.field.clear();
    for (const mesh of this.meshes) mesh.isVisible = false;
  }

  dispose(): void {
    for (const mesh of this.meshes) mesh.dispose();
    this.meshes.length = 0;
    for (const material of this.materials) material.dispose();
    this.materials.length = 0;
  }
}
