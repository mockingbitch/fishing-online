import { useSyncExternalStore } from 'react';
import type { LakeNotice, NoticeBoard } from '../game/remote/remoteActivity';

const NONE: readonly LakeNotice[] = [];
const noSubscription = () => () => {};
const none = () => NONE;

/**
 * The lake-wide lines about fish other players landed ("Lan – Common Carp 2.3 kg").
 * Updated on events only: a line arrives with a FishingResult LANDED and leaves after
 * a few seconds. A highlighted weight class (a trophy) adds a badge, never a sound:
 * another player's fish is not this player's news. Nothing else anybody does is announced.
 */
export function LakeNotices({ board }: { board: NoticeBoard | null }) {
  const notices = useSyncExternalStore(board?.subscribe ?? noSubscription, board?.get ?? none);
  if (notices.length === 0) return null;
  return (
    <ul className="lake-notices" aria-live="polite" data-testid="lake-notices">
      {notices.map((notice) => (
        <li key={notice.id}>
          {notice.text}
          {notice.badge && (
            <span className="class-badge" data-testid="class-badge">
              {notice.badge}
            </span>
          )}
        </li>
      ))}
    </ul>
  );
}
