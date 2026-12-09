import { isTextEntry, type KeyEventSource } from '../player/keyboard';

/** The key that switches between third and first person. */
export const VIEW_TOGGLE_CODE = 'KeyV';

/**
 * Calls `onToggle` when V is pressed: not while typing in a field, not on key repeat,
 * and not with Ctrl, Alt or Meta (Ctrl+V pastes). Returns the function that stops listening.
 */
export function listenViewToggle(source: KeyEventSource, onToggle: () => void): () => void {
  const onKeyDown = (raw: Event): void => {
    const event = raw as KeyboardEvent;
    if (event.code !== VIEW_TOGGLE_CODE || event.repeat || event.ctrlKey || event.altKey || event.metaKey) return;
    if (isTextEntry(event.target)) return;
    onToggle();
  };
  source.addEventListener('keydown', onKeyDown);
  return () => source.removeEventListener('keydown', onKeyDown);
}
