// The key that toggles the journal. Kept apart from journalModel.ts and JournalPanel.tsx, which App
// loads lazily, so the main bundle carries only this check.

/** True when this key press should toggle the journal: J, no modifier, not typing in a field, not a repeat. */
export function isJournalKey(event: Pick<KeyboardEvent, 'code' | 'repeat' | 'ctrlKey' | 'metaKey' | 'altKey'> & { target: EventTarget | null }): boolean {
  if (event.code !== 'KeyJ' || event.repeat || event.ctrlKey || event.metaKey || event.altKey) return false;
  return !isTypingTarget(event.target);
}

function isTypingTarget(target: EventTarget | null): boolean {
  if (!target || typeof target !== 'object') return false;
  const el = target as { tagName?: unknown; isContentEditable?: unknown };
  const tag = typeof el.tagName === 'string' ? el.tagName.toUpperCase() : '';
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable === true;
}
