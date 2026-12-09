import { browserStore, readSetting, writeSetting, type KeyValueStore } from './storage';

/** The number is raised when a line is added, so players who dismissed the old hint see the new one once. */
const STORAGE_KEY = 'ufj.controlsHintDone.2';

/** The controls, as shown once to a new player. */
export const CONTROL_HINTS: readonly { keys: string; action: string }[] = [
  { keys: 'W A S D / arrows', action: 'move' },
  { keys: 'Shift', action: 'run' },
  { keys: 'Drag', action: 'look around' },
  { keys: 'Wheel', action: 'zoom · drag knob in a fight' },
  { keys: 'V', action: 'first / third person (or zoom all the way in)' },
  { keys: 'Hold click / Space', action: 'wind up, release to cast' },
  { keys: 'Click / Space', action: 'strike · hold to reel' },
  { keys: 'Q / E', action: 'loosen / tighten the drag' },
  { keys: 'R', action: 'reel in' },
  { keys: 'Z', action: 'float zoom on / off' },
  // The only help with reading the water: what each sign means. Where they are is for the player to see.
  { keys: 'Reading the water', action: 'bubbles: carp · tiny rings: tilapia · a slow swirl by the reeds: grass carp' },
];

/** Whether the hint was already used up or dismissed on this browser. */
export function isControlsHintDone(store: KeyValueStore | null = browserStore()): boolean {
  return readSetting(STORAGE_KEY, store) === '1';
}

/** Remembers that the hint must not be shown again. */
export function markControlsHintDone(store: KeyValueStore | null = browserStore()): void {
  writeSetting(STORAGE_KEY, '1', store);
}
