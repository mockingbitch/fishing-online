export interface SpawnPoint {
  x: number;
  z: number;
  yaw: number;
}
export interface LakeShape {
  centerX: number;
  centerZ: number;
  radiusX: number;
  radiusZ: number;
}
export interface ChannelShape {
  originX: number;
  originZ: number;
  lengthM: number;
  widthM: number;
}
export interface ChannelSolid {
  id: string;
  rect: { sM: [number, number]; nM: [number, number] };
}
/** A lake world: an ellipse with a walkable shore band around it. */
export interface LakeWorld {
  lake: LakeShape;
  shoreBandM: number;
  spawnPoints: SpawnPoint[];
}
/** A channel world: a straight reach in (s, n) coordinates (docs/design/phase-6-river-step0.md section 1). */
export interface ChannelWorld {
  channel: ChannelShape;
  walkNM: [number, number];
  solids?: ChannelSolid[];
  spawnPoints: SpawnPoint[];
}
export type ZoneWorld = LakeWorld | ChannelWorld;
export function isLakeWorld(world: ZoneWorld): world is LakeWorld;
export function channelCoords(channel: ChannelShape, x: number, z: number): { s: number; n: number };
export function isWalkable(world: ZoneWorld, x: number, z: number): boolean;
export function inWater(world: ZoneWorld, x: number, z: number): boolean;
export function worldBounds(world: ZoneWorld): { minX: number; minZ: number; sizeX: number; sizeZ: number };
