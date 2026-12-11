import { useState } from 'react';
import { logoutOutcome, type AccountUser, type AuthApi, type LogoutOutcome } from '../net/auth';

interface AccountBarProps {
  api: AuthApi;
  user: AccountUser;
  /** Whether the journal is open, and how to open or close it (also the J key). */
  journalOpen: boolean;
  onJournal: () => void;
  /**
   * Opens the zone picker; null hides the "Change spot" button. The caller passes it only when
   * game-data has more than one zone (listZones), so with the real data it is hidden.
   */
  onChangeSpot: (() => void) | null;
  /** Called after the logout request with what it achieved; this device leaves the game whatever it was. */
  onLogout: (outcome: LogoutOutcome) => void;
}

/** Who is logged in, the Journal button (the journal itself is JournalPanel), and Log out. Event-driven only. */
export function AccountBar({ api, user, journalOpen, onJournal, onChangeSpot, onLogout }: AccountBarProps) {
  const [leaving, setLeaving] = useState(false);

  const logout = async () => {
    if (leaving) return;
    setLeaving(true);
    // Every HTTP answer clears this device's cookie, so the page goes back to the login screen in any case;
    // whether the other devices were logged out too is only known from a 204, and the login screen says which.
    const outcome = logoutOutcome(await api.logout());
    setLeaving(false);
    onLogout(outcome);
  };

  return (
    <div className="account-bar" data-testid="account-bar">
      <span className="account-name" title="Your display name">
        {user.displayName}
      </span>
      <button type="button" className="link-button" aria-expanded={journalOpen} onClick={onJournal} data-testid="journal-button">
        Journal (J)
      </button>
      {onChangeSpot && (
        <button type="button" className="link-button" onClick={onChangeSpot} data-testid="change-spot">
          Change spot
        </button>
      )}
      <button type="button" className="link-button" onClick={logout} disabled={leaving} data-testid="logout">
        Log out
      </button>
    </div>
  );
}
