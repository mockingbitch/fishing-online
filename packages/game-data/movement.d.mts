import type { ZoneWorld } from './geometry.mjs';
export type { ChannelWorld, LakeWorld, ZoneWorld } from './geometry.mjs';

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
export interface MoveZone {
  world: ZoneWorld;
  movement: { walkSpeedMs: number; runSpeedMs: number };
}
export function wrapYaw(yaw: number): number;
export function clampDirection(dirX: number, dirZ: number): { dirX: number; dirZ: number };
export function stepMovement(state: MoveState, input: MoveInput, zone: MoveZone, dt: number): MoveState;
