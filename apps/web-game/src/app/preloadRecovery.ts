/** sessionStorage key: when the page last reloaded itself after a failed chunk fetch (ms since epoch). */
export const PRELOAD_RELOAD_KEY = 'ufj:preload-reload-at';
/** A second failure within this long of the last self-reload is not reloaded again (no loop). */
export const PRELOAD_RELOAD_WINDOW_MS = 30_000;

interface Target {
  addEventListener(type: 'vite:preloadError', listener: (event: Event) => void): void;
  removeEventListener(type: 'vite:preloadError', listener: (event: Event) => void): void;
}

interface Store {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

/**
 * Vite fires `vite:preloadError` when a dynamic import's chunk (or a CSS/JS it preloads) cannot be
 * fetched, typically because a new deploy removed the old hashed files. The first time, reload the
 * page once so the new index.html and its chunks are used. A second failure soon after is let
 * through: the import rejects and GameLoadBoundary shows the message with a reload button.
 * @returns removes the listener
 */
export function installPreloadRecovery(target: Target, store: Store | null, reload: () => void, now: () => number = Date.now): () => void {
  const onError = (event: Event) => {
    // Without storage there is no guard against a reload loop: let the error through.
    if (!store) return;
    let last: number;
    try {
      last = Number(store.getItem(PRELOAD_RELOAD_KEY));
    } catch {
      return;
    }
    const t = now();
    if (Number.isFinite(last) && t - last >= 0 && t - last < PRELOAD_RELOAD_WINDOW_MS) return;
    try {
      store.setItem(PRELOAD_RELOAD_KEY, String(t));
    } catch {
      return;
    }
    event.preventDefault();
    reload();
  };
  target.addEventListener('vite:preloadError', onError);
  return () => target.removeEventListener('vite:preloadError', onError);
}
