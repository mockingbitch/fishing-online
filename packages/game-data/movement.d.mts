export interface MoveState {
  x: number;
  z: number;
  yaw: number;
  moving: boolean;
  running: boolean;
}
export interface MoveInput {
  dirX: number;
  dirZ: number;
  run: boolean;
  yaw: number;
}
export interface LakeWorld {
  lake: { centerX: number; centerZ: number; radiusX: number; radiusZ: number };
  shoreBandM: number;
  spawnPoints: { x: number; z: number; yaw: number }[];
}
export interface MoveZone {
  world: LakeWorld;
  movement: { walkSpeedMs: number; runSpeedMs: number };
}
export function wrapYaw(yaw: number): number;
export function clampDirection(dirX: number, dirZ: number): { dirX: number; dirZ: number };
export function stepMovement(state: MoveState, input: MoveInput, zone: MoveZone, dt: number): MoveState;
