import { PBRMaterial } from '@babylonjs/core/Materials/PBR/pbrMaterial';
import { Color3 } from '@babylonjs/core/Maths/math.color';
import { CreateBox } from '@babylonjs/core/Meshes/Builders/boxBuilder';
import { CreateCapsule } from '@babylonjs/core/Meshes/Builders/capsuleBuilder';
import { CreateCylinder } from '@babylonjs/core/Meshes/Builders/cylinderBuilder';
import { CreateSphere } from '@babylonjs/core/Meshes/Builders/sphereBuilder';
import type { Mesh } from '@babylonjs/core/Meshes/mesh';
import { TransformNode } from '@babylonjs/core/Meshes/transformNode';
import type { Scene } from '@babylonjs/core/scene';
import type { Pose } from './walkCycle';

/** Proportions in metres. Standing height is about 1.78 with the hat. */
const body = {
  hipHeight: 0.9,
  hipHalfWidth: 0.095,
  thigh: 0.45,
  shin: 0.45,
  torso: 0.6,
  shoulderHalfWidth: 0.235,
  shoulderHeight: 0.52,
  upperArm: 0.3,
  forearm: 0.28,
} as const;

/**
 * Stand-in for the player's character, built from primitives because no character
 * model has been chosen yet. Joints are transform nodes, posed every frame from a
 * procedural walk cycle (walkCycle.ts). The origin is between the feet; yaw 0 faces +z.
 */
export class Mannequin {
  readonly root: TransformNode;
  readonly meshes: Mesh[] = [];
  /** Forearm and hand of the arm that holds the rod: still drawn in first person. */
  readonly rodHandMeshes: Mesh[] = [];

  private readonly hips: TransformNode;
  private readonly torso: TransformNode;
  private readonly legs: { hip: TransformNode; knee: TransformNode }[] = [];
  private readonly arms: { shoulder: TransformNode; elbow: TransformNode }[] = [];
  private readonly materials: PBRMaterial[] = [];
  /** At the right hand, where the rod is held. */
  private readonly grip: TransformNode;
  /** Root to grip, in order: their world matrices are refreshed along this chain. */
  private readonly gripChain: TransformNode[];
  private rodArm: { shoulder: number; elbow: number } | null = null;

  constructor(scene: Scene) {
    const skin = this.material(scene, 'skin', new Color3(0.72, 0.5, 0.38), 0.6);
    const shirt = this.material(scene, 'shirt', new Color3(0.2, 0.33, 0.24), 0.85);
    const trousers = this.material(scene, 'trousers', new Color3(0.2, 0.19, 0.17), 0.9);
    const boots = this.material(scene, 'boots', new Color3(0.09, 0.07, 0.05), 0.7);
    const hat = this.material(scene, 'hat', new Color3(0.55, 0.47, 0.3), 0.9);

    this.root = new TransformNode('player', scene);
    this.hips = this.node('hips', this.root, 0, body.hipHeight, 0);
    this.torso = this.node('torso', this.hips, 0, 0, 0);

    const chest = CreateCapsule('chest', { height: body.torso + 0.1, radius: 0.17, tessellation: 12 }, scene);
    chest.scaling.set(1.12, 1, 0.78);
    this.add(chest, this.torso, shirt, 0, body.torso / 2, 0);
    const head = CreateSphere('head', { diameter: 0.23, segments: 12 }, scene);
    this.add(head, this.torso, skin, 0, body.torso + 0.15, 0);
    const brim = CreateCylinder('brim', { height: 0.02, diameter: 0.44, tessellation: 20 }, scene);
    this.add(brim, this.torso, hat, 0, body.torso + 0.22, 0.02);
    const crown = CreateCylinder('crown', { height: 0.1, diameterBottom: 0.25, diameterTop: 0.2, tessellation: 16 }, scene);
    this.add(crown, this.torso, hat, 0, body.torso + 0.27, 0);

    for (const side of [-1, 1]) {
      const name = side < 0 ? 'Left' : 'Right';
      const hip = this.node(`hip${name}`, this.hips, side * body.hipHalfWidth, 0, 0);
      const thigh = CreateCapsule(`thigh${name}`, { height: body.thigh + 0.1, radius: 0.078, tessellation: 10 }, scene);
      this.add(thigh, hip, trousers, 0, -body.thigh / 2, 0);
      const knee = this.node(`knee${name}`, hip, 0, -body.thigh, 0);
      const shin = CreateCapsule(`shin${name}`, { height: body.shin + 0.06, radius: 0.062, tessellation: 10 }, scene);
      this.add(shin, knee, trousers, 0, -body.shin / 2, 0);
      const foot = CreateBox(`foot${name}`, { width: 0.1, height: 0.08, depth: 0.26 }, scene);
      this.add(foot, knee, boots, 0, -body.shin + 0.04, 0.06);
      this.legs.push({ hip, knee });

      const shoulder = this.node(`shoulder${name}`, this.torso, side * body.shoulderHalfWidth, body.shoulderHeight, 0);
      // Arms hang slightly away from the body.
      shoulder.rotation.z = side * 0.08;
      const upper = CreateCapsule(`upperArm${name}`, { height: body.upperArm + 0.08, radius: 0.052, tessellation: 10 }, scene);
      this.add(upper, shoulder, shirt, 0, -body.upperArm / 2, 0);
      const elbow = this.node(`elbow${name}`, shoulder, 0, -body.upperArm, 0);
      const lower = CreateCapsule(`forearm${name}`, { height: body.forearm + 0.06, radius: 0.044, tessellation: 10 }, scene);
      this.add(lower, elbow, skin, 0, -body.forearm / 2, 0);
      const hand = CreateSphere(`hand${name}`, { diameter: 0.095, segments: 8 }, scene);
      this.add(hand, elbow, skin, 0, -body.forearm - 0.02, 0);
      this.arms.push({ shoulder, elbow });
    }
    const right = this.arms[1];
    if (!right) throw new Error('mannequin has no right arm');
    this.rodHandMeshes.push(...this.meshes.filter((mesh) => mesh.name === 'forearmRight' || mesh.name === 'handRight'));
    this.grip = this.node('grip', right.elbow, 0, -body.forearm - 0.02, 0);
    this.gripChain = [this.root, this.hips, this.torso, right.shoulder, right.elbow, this.grip];
  }

  /**
   * Holds the right arm in a fixed pose (the hand that carries the rod) instead of
   * swinging it with the walk; null gives it back to the walk cycle.
   * @param shoulder forward swing of the upper arm, radians
   * @param elbow    bend of the forearm, radians
   */
  setRodArm(shoulder: number, elbow: number): void {
    if (this.rodArm) {
      this.rodArm.shoulder = shoulder;
      this.rodArm.elbow = elbow;
    } else {
      this.rodArm = { shoulder, elbow };
    }
  }

  /**
   * World position of the right hand for the pose and transform set this frame.
   * The scene only refreshes world matrices when it renders, so the chain is refreshed here.
   */
  gripPosition(out: { x: number; y: number; z: number }): void {
    for (const node of this.gripChain) node.computeWorldMatrix(true);
    const m = this.grip.getWorldMatrix().m;
    out.x = m[12] as number;
    out.y = m[13] as number;
    out.z = m[14] as number;
  }

  /**
   * Applies joint angles. In Babylon's left-handed frame a positive rotation about x
   * swings a hanging limb backwards, hence the signs.
   */
  setPose(pose: Pose): void {
    const [left, right] = this.legs;
    const [armLeft, armRight] = this.arms;
    if (!left || !right || !armLeft || !armRight) return;
    this.hips.position.y = body.hipHeight + pose.bob;
    this.torso.rotation.x = pose.lean;
    left.hip.rotation.x = -pose.hipLeft;
    right.hip.rotation.x = -pose.hipRight;
    left.knee.rotation.x = pose.kneeLeft;
    right.knee.rotation.x = pose.kneeRight;
    armLeft.shoulder.rotation.x = -pose.shoulderLeft;
    armRight.shoulder.rotation.x = -(this.rodArm?.shoulder ?? pose.shoulderRight);
    armLeft.elbow.rotation.x = -pose.elbow;
    armRight.elbow.rotation.x = -(this.rodArm?.elbow ?? pose.elbow);
  }

  setTransform(x: number, y: number, z: number, yaw: number): void {
    this.root.position.set(x, y, z);
    this.root.rotation.y = yaw;
  }

  dispose(): void {
    this.root.dispose(false, false);
    for (const material of this.materials) material.dispose();
    this.meshes.length = 0;
    this.rodHandMeshes.length = 0;
  }

  private material(scene: Scene, name: string, color: Color3, roughness: number): PBRMaterial {
    const material = new PBRMaterial(`player-${name}`, scene);
    material.albedoColor = color;
    material.metallic = 0;
    material.roughness = roughness;
    this.materials.push(material);
    return material;
  }

  private node(name: string, parent: TransformNode, x: number, y: number, z: number): TransformNode {
    const node = new TransformNode(name, parent.getScene());
    node.parent = parent;
    node.position.set(x, y, z);
    return node;
  }

  private add(mesh: Mesh, parent: TransformNode, material: PBRMaterial, x: number, y: number, z: number): void {
    mesh.parent = parent;
    mesh.position.set(x, y, z);
    mesh.material = material;
    mesh.receiveShadows = true;
    mesh.isPickable = false;
    this.meshes.push(mesh);
  }
}
