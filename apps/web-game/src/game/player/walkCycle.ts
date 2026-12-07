/** Joint angles (radians) and body offsets (metres) of the mannequin for one frame. */
export interface Pose {
  /** Thigh swing at the hip; positive swings the leg forward. */
  hipLeft: number;
  hipRight: number;
  /** Knee bend; 0 is a straight leg, positive folds the shin back. */
  kneeLeft: number;
  kneeRight: number;
  /** Upper-arm swing; positive swings the arm forward. */
  shoulderLeft: number;
  shoulderRight: number;
  /** Elbow bend; positive folds the forearm forward. */
  elbow: number;
  /** Vertical offset of the hips. */
  bob: number;
  /** Forward lean of the torso. */
  lean: number;
}

export function restPose(): Pose {
  return { hipLeft: 0, hipRight: 0, kneeLeft: 0, kneeRight: 0, shoulderLeft: 0, shoulderRight: 0, elbow: 0, bob: 0, lean: 0 };
}

const lerp = (a: number, b: number, t: number) => a + (b - a) * t;

/**
 * Procedural walk and run cycle.
 *
 * @param phase     cycle position in radians; one full turn is two steps
 * @param moveBlend 0 standing .. 1 moving
 * @param runBlend  0 walking .. 1 running
 * @param idleTime  seconds, drives the breathing of the standing pose
 */
export function computePose(out: Pose, phase: number, moveBlend: number, runBlend: number, idleTime: number): Pose {
  const sin = Math.sin(phase);
  const cos = Math.cos(phase);
  const hip = lerp(0.42, 0.78, runBlend) * moveBlend;
  const knee = lerp(0.75, 1.45, runBlend) * moveBlend;
  const arm = lerp(0.38, 0.85, runBlend) * moveBlend;

  out.hipLeft = hip * sin;
  out.hipRight = -hip * sin;
  // A knee folds while its leg swings forward (hip angle rising), and stays straight on the ground.
  out.kneeLeft = knee * Math.max(0, cos) ** 1.3 + 0.08 * moveBlend;
  out.kneeRight = knee * Math.max(0, -cos) ** 1.3 + 0.08 * moveBlend;
  // Arms swing against the legs.
  out.shoulderLeft = -arm * sin;
  out.shoulderRight = arm * sin;
  out.elbow = lerp(0.12, lerp(0.35, 1.35, runBlend), moveBlend);
  // Lowest when the feet are furthest apart, twice per cycle.
  const stride = lerp(0.022, 0.055, runBlend) * moveBlend;
  const breathing = 0.006 * Math.sin(idleTime * 1.7) * (1 - moveBlend);
  out.bob = stride * Math.cos(2 * phase) - stride + breathing;
  out.lean = lerp(0.03, 0.2, runBlend) * moveBlend;
  return out;
}

/** Moves `current` towards `target` by an exponential blend that is frame-rate independent. */
export function approach(current: number, target: number, rate: number, seconds: number): number {
  return target + (current - target) * Math.exp(-rate * seconds);
}

/** Shortest signed difference between two angles, in [-PI, PI). */
export function angleDelta(from: number, to: number): number {
  const tau = Math.PI * 2;
  let d = (to - from + Math.PI) % tau;
  if (d < 0) d += tau;
  return d - Math.PI;
}
