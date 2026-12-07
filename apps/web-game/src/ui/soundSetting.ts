import { browserStore, readSetting, writeSetting, type KeyValueStore } from './storage';

const STORAGE_KEY = 'ufj.muted';

/** Whether the player turned the sound off on this browser. Sound is on by default. */
export function loadMuted(store: KeyValueStore | null = browserStore()): boolean {
  return readSetting(STORAGE_KEY, store) === '1';
}

/** Saves the choice. Failing to save is not an error: it still applies for this session. */
export function saveMuted(muted: boolean, store: KeyValueStore | null = browserStore()): void {
  writeSetting(STORAGE_KEY, muted ? '1' : '0', store);
}
