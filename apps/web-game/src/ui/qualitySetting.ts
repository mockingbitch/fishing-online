import { DEFAULT_QUALITY, isQualityLevel, type QualityLevel } from '../game/quality';
import { browserStore, readSetting, writeSetting, type KeyValueStore } from './storage';

export type { KeyValueStore } from './storage';

const STORAGE_KEY = 'ufj.quality';

/** The saved quality preset, or the default when nothing valid is saved or storage is unavailable. */
export function loadQuality(store: KeyValueStore | null = browserStore()): QualityLevel {
  const saved = readSetting(STORAGE_KEY, store);
  return isQualityLevel(saved) ? saved : DEFAULT_QUALITY;
}

/** Saves the preset. Failing to save is not an error. */
export function saveQuality(level: QualityLevel, store: KeyValueStore | null = browserStore()): void {
  writeSetting(STORAGE_KEY, level, store);
}
