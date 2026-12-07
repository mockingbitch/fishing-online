import { useEffect, useState } from 'react';
import type { Readable } from '../game/startGame';
import { CONTROL_HINTS, isControlsHintDone, markControlsHintDone } from './hintSetting';

/**
 * A short reminder of the controls for a new player. Static: it re-renders once,
 * when the player has moved and looked around (or dismisses it), then it is gone
 * and is never shown again on this browser. "Done" is kept in this component, not
 * taken from the game, so a restarted game does not bring the hint back.
 */
export function ControlsHint({ controlsUsed }: { controlsUsed: Readable<boolean> | null }) {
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
        {CONTROL_HINTS.map((hint) => (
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
