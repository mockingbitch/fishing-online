/** The part of Storage used here; lets tests pass a fake. */
export interface KeyValueStore {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

export function browserStore(): KeyValueStore | null {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    // Reading the property itself throws when storage is blocked.
    return null;
  }
}

/** Reads a saved setting. Null when nothing is saved or storage is unavailable or throws. */
export function readSetting(key: string, store: KeyValueStore | null = browserStore()): string | null {
  try {
    return store?.getItem(key) ?? null;
  } catch {
    return null;
  }
}

/**
 * Saves a setting. Failing to save (private window, full or blocked storage) is not
 * an error: the value still applies for this session.
 * @returns whether it was saved
 */
export function writeSetting(key: string, value: string, store: KeyValueStore | null = browserStore()): boolean {
  try {
    if (!store) return false;
    store.setItem(key, value);
    return true;
  } catch {
    return false;
  }
}
