import { useEffect, useState } from 'react';
import type { Readable } from '../game/startGame';
import { controlHints, isControlsHintDone, markControlsHintDone } from './hintSetting';

/**
 * A short reminder of the controls for a new player. Static: it re-renders once,
 * when the player has moved and looked around (or dismisses it), then it is gone
 * and is never shown again on this browser. `hasReeds`: the zone has reed beds. "Done" is kept in this component, not
 * taken from the game, so a restarted game does not bring the hint back.
 */
export function ControlsHint({ controlsUsed, hasReeds = true }: { controlsUsed: Readable<boolean> | null; hasReeds?: boolean }) {
  const [done, setDone] = useState(isControlsHintDone);

  useEffect(() => {
    if (!controlsUsed) return;
    return controlsUsed.subscribe(() => {
      if (!controlsUsed.get()) return;
      markControlsHintDone();
      setDone(true);
    });
  }, [controlsUsed]);

  if (done) return null;
  return (
    <aside className="controls-hint" aria-label="Controls" data-testid="controls-hint">
      <dl>
        {controlHints(hasReeds).map((hint) => (
          <div key={hint.action}>
            <dt>{hint.keys}</dt>
            <dd>{hint.action}</dd>
          </div>
        ))}
      </dl>
      <button
        type="button"
        data-testid="controls-hint-dismiss"
        onClick={() => {
          markControlsHintDone();
          setDone(true);
        }}
      >
        Got it
      </button>
    </aside>
  );
}
