import type { LakeWorld } from './movement.mjs';
export function arcContains(arc: { fromDeg: number; toDeg: number }, deg: number): boolean;
export function isWalkable(world: LakeWorld, x: number, z: number): boolean;
export function validateAll(data: { species: unknown; gear: unknown; zones: unknown; fishing: unknown; progression: unknown }): string[];
export function validateFishing(file: unknown): string[];
export function validateSpecies(file: unknown): string[];
export function validateGear(file: unknown, speciesIds: Set<string>): string[];
export function validateZones(file: unknown, speciesIds: Set<string>): string[];
export function validateProgression(file: unknown, speciesIds: Set<string>): string[];
export function speciesRangeG(species: { weightKg: [number, number] }): [number, number];
export function classIndexOf(classes: ReadonlyArray<{ fromFrac: number }>, rangeG: [number, number], weightG: number): number;
export function classFloorG(classes: ReadonlyArray<{ fromFrac: number }>, rangeG: [number, number], classIndex: number): number;
export interface ProgressionLock {
  note: string;
  classOrder: string[];
  floorsG: Record<string, Record<string, number>>;
  stamps: Record<string, { species?: string; speciesAll?: string[]; minCount: number; minClass: string }>;
}
export function progressionLock(data: { species: unknown; progression: unknown }): ProgressionLock;
export function checkProgressionLock(lock: unknown, data: { species: unknown; progression: unknown }): string[];
export const SESSION_TICK_HZ: number;
export const WEATHER_KINDS: readonly string[];
export const DENSITY_SET_BASE: string;
export function densityIn(region: unknown, set: string, speciesId: string): number | undefined;
export function densitySetsOf(zone: unknown): string[];
