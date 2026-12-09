export interface BellParams {
  strokeM: number;
  heavyM: number;
  clunkSpeedMs: number;
  maxStrokesPerS: number;
}
export type BellKind = 'light' | 'heavy' | 'clunk';
export interface BellEvent {
  t: number;
  kind: BellKind;
  speedMs: number;
}
export interface BellState {
  t: number;
  dy: number;
  travelM: number;
  lastStrokeT: number;
  inClunk: boolean;
  started: boolean;
}
export function createBellState(): BellState;
export function bellStep(state: BellState, t: number, dy: number, p: BellParams, out: BellEvent[]): void;
export function bellEvents(samples: ReadonlyArray<{ t: number; dy: number }>, p: BellParams): BellEvent[];
