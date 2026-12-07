import { useSyncExternalStore } from 'react';
import type { PersonalNotice } from '../game/journal/personalNews';
import type { Readable } from '../game/startGame';

const NONE: readonly PersonalNotice[] = [];
const noSubscription = () => () => {};
const none = () => NONE;

/**
 * Lines only the local player sees, from the server's CatchNews: "New personal best: …
 * (was …)" and "Journal stamp: …". Updated on events only: a line arrives with the news
 * and leaves after a few seconds.
 */
export function PersonalNotices({ notices }: { notices: Readable<readonly PersonalNotice[]> | null }) {
  const lines = useSyncExternalStore(notices?.subscribe ?? noSubscription, notices?.get ?? none);
  if (lines.length === 0) return null;
  return (
    <ul className="personal-notices" aria-live="polite" data-testid="personal-notices">
      {lines.map((line) => (
        <li key={line.id} data-kind={line.kind}>
          {line.text}
        </li>
      ))}
    </ul>
  );
}
