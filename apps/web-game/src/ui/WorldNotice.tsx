import { useState, useSyncExternalStore } from 'react';
import type { Readable } from '../game/startGame';
import type { WorldStatus } from '../game/world/lakeScene';
import { worldNoticeText } from './noticeText';

const NO_WORLD: WorldStatus = { ready: false, problems: [] };
const noSubscription = () => () => {};
const noWorld = () => NO_WORLD;

/**
 * Covers the canvas until the terrain can be drawn, so an empty sky is never shown
 * as if it were the world, and afterwards says, without stopping the game, which
 * parts of the scenery failed to load.
 */
export function WorldNotice({ world }: { world: Readable<WorldStatus> | null }) {
  const status = useSyncExternalStore(world?.subscribe ?? noSubscription, world?.get ?? noWorld);
  const [dismissed, setDismissed] = useState('');
  const text = worldNoticeText(status.problems);
  if (world === null) return null;
  return (
    <>
      {!status.ready && (
        <div className="world-loading" role="status" data-testid="world-loading">
          Loading the lake…
        </div>
      )}
      {text !== null && text !== dismissed && (
        <div className="world-notice" role="status" data-testid="world-notice">
          <span>{text}</span>
          <button type="button" aria-label="Dismiss" onClick={() => setDismissed(text)}>
            ×
          </button>
        </div>
      )}
    </>
  );
}
