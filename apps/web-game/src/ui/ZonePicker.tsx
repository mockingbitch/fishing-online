import { useState } from 'react';
import type { ZoneSummary } from '../game/world/zone';

interface ZonePickerProps {
  zones: readonly ZoneSummary[];
  /** The zone the player is in now. */
  currentId: string;
  /** Goes to another zone: the caller leaves the session and loads the page for it. */
  onChoose: (zoneId: string) => void;
  onClose: () => void;
}

/**
 * Where to fish (docs/design/phase-6-river-step0.md section 5): the zones of game-data, the
 * current one marked. Choosing another leaves this zone and reloads the page for the new one;
 * nothing about the zone is decided here (the server takes the seat, or refuses it). Event-driven only.
 */
export function ZonePicker({ zones, currentId, onChoose, onClose }: ZonePickerProps) {
  const [leaving, setLeaving] = useState<string | null>(null);
  const choose = (zoneId: string) => {
    if (leaving !== null) return;
    setLeaving(zoneId);
    onChoose(zoneId);
  };
  return (
    <section className="zone-picker" aria-label="Fishing spots" data-testid="zone-picker">
      <header className="journal-header">
        <h2>Fishing spots</h2>
        <button type="button" className="link-button" onClick={onClose} data-testid="zone-picker-close">
          Close
        </button>
      </header>
      <ul className="zone-list">
        {zones.map((zone) => {
          const here = zone.id === currentId;
          return (
            <li key={zone.id}>
              <button
                type="button"
                className="zone-option"
                disabled={here || leaving !== null}
                aria-current={here ? 'location' : undefined}
                onClick={() => choose(zone.id)}
                data-testid={`zone-option-${zone.id}`}
              >
                {zone.name}
                {here ? ' (you are here)' : leaving === zone.id ? ' (going…)' : ''}
              </button>
            </li>
          );
        })}
      </ul>
      <p className="zone-note">Going to another spot leaves this one; a fish on the line is lost.</p>
    </section>
  );
}
