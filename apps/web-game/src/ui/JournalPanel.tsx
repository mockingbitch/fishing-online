import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { speciesName } from '../game/fishing/gear';
import { weightText } from '../game/fishing/weightText';
import type { Readable } from '../game/startGame';
import { authErrorText, type AuthResult, type CatchEntry, type JournalView } from '../net/auth';
import { buildJournalModel, zoneHints, zoneStamps, type JournalCell } from './journalModel';

/** Where the journal comes from: the account endpoints, or the fake server's stand-in in development. */
export interface JournalSource {
  journal(): Promise<AuthResult<JournalView>>;
  catches(): Promise<AuthResult<CatchEntry[]>>;
}

interface JournalPanelProps {
  source: JournalSource;
  /** Moves when the player lands a fish or gets journal news; the panel fetches again. */
  changes: Readable<number> | null;
  onClose: () => void;
  /** The zone the player is in: its species and stamps are the journal's cells. */
  zoneId: string;
}

const zero = () => 0;
const noSubscription = () => () => {};

function day(iso: string): string {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? iso : date.toLocaleDateString(undefined, { dateStyle: 'medium' });
}

function when(iso: string): string {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? iso : date.toLocaleString(undefined, { dateStyle: 'short', timeStyle: 'short' });
}

/** A fish outline: dark until the species is caught. */
function Silhouette() {
  return (
    <svg className="journal-silhouette" viewBox="0 0 120 44" aria-hidden="true">
      <path d="M6 22 C24 4 62 2 86 22 C62 42 24 40 6 22 Z M84 22 L114 6 L106 22 L114 38 Z" />
    </svg>
  );
}

const kg = weightText;

function Cell({ cell }: { cell: JournalCell }) {
  if (!cell.caught) {
    return (
      <li className="journal-cell" data-caught="false" data-testid={`journal-cell-${cell.speciesId}`}>
        <Silhouette />
        <p className="journal-name">???</p>
        <p className="journal-hint">{cell.hint}</p>
        {cell.periodHint && <p className="journal-period-hint">{cell.periodHint}</p>}
      </li>
    );
  }
  return (
    <li className="journal-cell" data-caught="true" data-testid={`journal-cell-${cell.speciesId}`}>
      <Silhouette />
      <p className="journal-name">{cell.name}</p>
      {cell.periodHint && <p className="journal-period-hint">{cell.periodHint}</p>}
      <dl className="journal-facts">
        <dt>Caught</dt>
        <dd>{cell.count}</dd>
        <dt>Best</dt>
        <dd>
          {kg(cell.bestG)}
          {cell.bestClass && ` · ${cell.bestClass.nameEn}`}
        </dd>
        <dt>First</dt>
        <dd>{day(cell.firstAt)}</dd>
      </dl>
      {cell.badges.length > 0 && (
        <p className="journal-badges">
          {cell.badges.map((badge) => (
            <span key={badge.id} className="class-badge" data-highlight={badge.highlight ? 'true' : 'false'}>
              {badge.nameEn}
            </span>
          ))}
        </p>
      )}
    </li>
  );
}

/**
 * The player's journal (phase-5 design, section 7): one cell per species of the zone the player is in,
 * the stamps, totals, and the most recent catches. Static React: it fetches when opened
 * and again after each fish the player lands or each piece of journal news, never per frame.
 * Everything in it is the server's; the client only turns ids into names.
 */
export function JournalPanel({ source, changes, onClose, zoneId }: JournalPanelProps) {
  const [journal, setJournal] = useState<JournalView | null>(null);
  const [recent, setRecent] = useState<CatchEntry[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const changed = useSyncExternalStore(changes?.subscribe ?? noSubscription, changes?.get ?? zero);

  useEffect(() => {
    let live = true;
    // The server writes catches asynchronously; one just landed may take a moment to appear.
    void Promise.all([source.journal(), source.catches()]).then(([j, c]) => {
      if (!live) return;
      if (j.ok) {
        setJournal(j.value);
        setError(null);
      } else {
        setError(authErrorText(j.error, 'other'));
      }
      if (c.ok) setRecent(c.value);
    });
    return () => {
      live = false;
    };
  }, [source, changed]);

  // The cells and stamps are those of the zone the player stands in; the totals are the account's.
  const model = useMemo(() => (journal ? buildJournalModel(journal, zoneHints(zoneId), zoneStamps(zoneId)) : null), [journal, zoneId]);

  return (
    <section className="journal-panel" aria-label="Journal" data-testid="journal-panel">
      <header className="journal-header">
        <h2>Journal</h2>
        <button type="button" className="link-button" onClick={onClose} data-testid="journal-close">
          Close (J)
        </button>
      </header>
      {error && <p className="login-error">{error}</p>}
      {!error && model === null && <p>Loading…</p>}
      {model && (
        <>
          <ul className="journal-cells">
            {model.cells.map((cell) => (
              <Cell key={cell.speciesId} cell={cell} />
            ))}
          </ul>
          <p className="journal-stats" data-testid="journal-stats">
            {model.stats.speciesCaught} / {model.stats.speciesTotal} species · {model.stats.totalCatches} fish · {kg(model.stats.totalG)} in all
          </p>
          <h3>Stamps</h3>
          <ul className="journal-stamps" data-testid="journal-stamps">
            {model.stamps.map((s) => (
              <li key={s.id} data-earned={s.earned ? 'true' : 'false'}>
                <span className="journal-stamp-mark" aria-hidden="true">
                  {s.earned ? '●' : '○'}
                </span>
                {s.name}
                {s.at && <small> {day(s.at)}</small>}
                <span className="visually-hidden">{s.earned ? ' (earned)' : ' (not yet)'}</span>
              </li>
            ))}
          </ul>
        </>
      )}
      {recent !== null && (
        <>
          <h3>Recent</h3>
          {recent.length === 0 ? (
            <p>No fish yet. Land one and it will be listed here.</p>
          ) : (
            <table className="journal-recent">
              <thead>
                <tr>
                  <th>Fish</th>
                  <th>Weight</th>
                  <th>When</th>
                </tr>
              </thead>
              <tbody>
                {recent.map((c, i) => (
                  <tr key={`${c.caughtAt}-${i}`}>
                    <td>{speciesName(c.speciesId) ?? c.speciesId}</td>
                    <td>{kg(c.weightG)}</td>
                    <td>{when(c.caughtAt)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </>
      )}
    </section>
  );
}
