import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { QualityLevel } from '../game/quality';
import type { GameHandle } from '../game/startGame';
import { createAuthApi, logoutOutcome, type AccountUser, type LogoutOutcome } from '../net/auth';
import type { AuthCheck } from '../net/reconnect';
import { useServerStatus } from '../net/useServerStatus';
import { AccountBar } from '../ui/AccountBar';
import { ConnectionBanner } from '../ui/ConnectionBanner';
import type { TransportFactory } from '../net/transport';
import { ControlsHint } from '../ui/ControlsHint';
import { FishingHud, type FishingHudRefs } from '../ui/FishingHud';
import { JournalPanel, type JournalSource } from '../ui/JournalPanel';
import { isJournalKey } from '../ui/journalModel';
import { PersonalNotices } from '../ui/PersonalNotices';
import { GameCanvas, type HudRefs } from '../ui/GameCanvas';
import { LakeNotices } from '../ui/LakeNotices';
import { LoginScreen } from '../ui/LoginScreen';
import { loadMuted, saveMuted } from '../ui/soundSetting';
import { loadQuality, saveQuality } from '../ui/qualitySetting';
import { StatusPanel } from '../ui/StatusPanel';
import { WorldNotice } from '../ui/WorldNotice';

/** Fired by the dev-only debug hook to unmount and remount the game (leak check in scripts/smoke.mjs). */
export const REMOUNT_EVENT = 'ufj:remount-game';

/** Refs for every node of the fishing HUD. */
function useFishingHudRefs(): FishingHudRefs {
  const root = useRef<HTMLDivElement>(null);
  const prompt = useRef<HTMLParagraphElement>(null);
  const hint = useRef<HTMLParagraphElement>(null);
  const notice = useRef<HTMLParagraphElement>(null);
  const gauge = useRef<HTMLDivElement>(null);
  const fill = useRef<HTMLDivElement>(null);
  const slack = useRef<HTMLDivElement>(null);
  const dragMarker = useRef<HTMLDivElement>(null);
  const breakZone = useRef<HTMLDivElement>(null);
  const dragText = useRef<HTMLSpanElement>(null);
  const lineText = useRef<HTMLSpanElement>(null);
  const power = useRef<HTMLDivElement>(null);
  const powerFill = useRef<HTMLDivElement>(null);
  const result = useRef<HTMLDivElement>(null);
  const retrieve = useRef<HTMLButtonElement>(null);
  const zoomFrame = useRef<HTMLDivElement>(null);
  return useMemo(
    () => ({ root, prompt, hint, notice, gauge, fill, slack, dragMarker, breakZone, dragText, lineText, power, powerFill, result, retrieve, zoomFrame }),
    [],
  );
}

interface AppProps {
  /** Replaces the connection to the game server. Only the development fake server passes one; it has no accounts. */
  transport?: TransportFactory;
  /** The journal without accounts: only the development fake server passes one. */
  journal?: JournalSource;
}

/**
 * Who is playing:
 * - dev        the development fake server: no accounts, straight into the game
 * - checking   asking /auth/me
 * - anonymous  not logged in (401): the login screen
 * - offline    /auth/me could not answer (503, network): say so and offer to try again
 * - user       logged in: the game
 */
type Account =
  | { kind: 'dev' }
  | { kind: 'checking' }
  /** `retryLogout`: the last logout did not reach the server; trying again from here may still revoke the session. */
  | { kind: 'anonymous'; notice: string | null; retryLogout?: boolean }
  | { kind: 'offline'; message: string }
  | { kind: 'user'; user: AccountUser };

export function App({ transport, journal }: AppProps = {}) {
  const api = useMemo(() => createAuthApi(), []);
  const [account, setAccount] = useState<Account>(() => (transport ? { kind: 'dev' } : { kind: 'checking' }));

  // Page load (and after a login whose answer did not name the account): who is logged in?
  useEffect(() => {
    if (account.kind !== 'checking') return;
    let live = true;
    void api.me().then((result) => {
      if (!live) return;
      if (result.ok) setAccount({ kind: 'user', user: result.value });
      else if (result.error.kind === 'unauthorized') setAccount({ kind: 'anonymous', notice: null });
      else setAccount({ kind: 'offline', message: result.error.kind === 'unavailable' ? 'The server is not available right now.' : 'Cannot reach the server.' });
    });
    return () => {
      live = false;
    };
  }, [account.kind, api]);

  const onLoggedIn = useCallback(
    (user: AccountUser | null) => {
      if (user) setAccount({ kind: 'user', user });
      else setAccount({ kind: 'checking' });
    },
    [],
  );
  // Without accounts (development fake server) there is no login screen to go back to; the banner says it.
  const onLoggedOut = useCallback(() => {
    if (!transport) setAccount({ kind: 'anonymous', notice: 'You were logged out. Log in again to keep fishing.' });
  }, [transport]);
  const onLogoutDone = useCallback((outcome: LogoutOutcome) => {
    setAccount({ kind: 'anonymous', notice: outcome.kind === 'done' ? null : outcome.text, retryLogout: outcome.kind === 'failed' && outcome.retry });
  }, []);
  const retryLogout = useCallback(() => {
    void api.logout().then((result) => {
      const outcome = logoutOutcome(result);
      setAccount({ kind: 'anonymous', notice: outcome.text, retryLogout: outcome.kind === 'failed' && outcome.retry });
    });
  }, [api]);
  const authCheck = useMemo<AuthCheck | null>(
    () =>
      transport
        ? null
        : async () => {
            const result = await api.me();
            if (result.ok) return 'ok';
            return result.error.kind === 'unauthorized' ? 'unauthorized' : 'unavailable';
          },
    [api, transport],
  );

  switch (account.kind) {
    case 'checking':
      return (
        <main className="login-screen" data-testid="auth-checking">
          <p>Checking your session…</p>
        </main>
      );
    case 'anonymous':
      return (
        <LoginScreen
          api={api}
          onLoggedIn={onLoggedIn}
          notice={account.notice}
          noticeAction={account.retryLogout ? { label: 'Try logging out again', run: retryLogout } : null}
        />
      );
    case 'offline':
      return (
        <main className="login-screen" data-testid="auth-offline">
          <div className="login-card">
            <p className="login-error">{account.message}</p>
            <button type="button" className="login-submit" onClick={() => setAccount({ kind: 'checking' })}>
              Try again
            </button>
          </div>
        </main>
      );
    case 'dev':
    case 'user':
      return (
        <Game
          transport={transport}
          authCheck={authCheck}
          onLoggedOut={onLoggedOut}
          account={account.kind === 'user' ? { api, user: account.user, onLogout: onLogoutDone } : null}
          journal={account.kind === 'user' ? api : (journal ?? null)}
        />
      );
  }
}

interface GameProps {
  transport?: TransportFactory;
  authCheck: AuthCheck | null;
  onLoggedOut: () => void;
  account: { api: ReturnType<typeof createAuthApi>; user: AccountUser; onLogout: (outcome: LogoutOutcome) => void } | null;
  /** Where the journal is read from; null: no journal (development without the fake's stand-in). */
  journal: JournalSource | null;
}

function Game({ transport, authCheck, onLoggedOut, account, journal }: GameProps) {
  const fps = useRef<HTMLElement>(null);
  const position = useRef<HTMLElement>(null);
  const pending = useRef<HTMLElement>(null);
  const correction = useRef<HTMLElement>(null);
  const fishing = useFishingHudRefs();
  const hud = useMemo<HudRefs>(() => ({ fps, position, pending, correction, fishing }), [fishing]);

  const [game, setGame] = useState<GameHandle | null>(null);
  const [quality, setQuality] = useState<QualityLevel>(loadQuality);
  const [muted, setMuted] = useState(loadMuted);
  const [debugOpen, setDebugOpen] = useState(false);
  const [journalOpen, setJournalOpen] = useState(false);
  const toggleJournal = useCallback(() => setJournalOpen((open) => !open), []);
  const closeJournal = useCallback(() => setJournalOpen(false), []);

  // J opens and closes the journal, except while typing in a field.
  useEffect(() => {
    if (!journal) return;
    const onKey = (event: KeyboardEvent) => {
      if (isJournalKey(event)) toggleJournal();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [journal, toggleJournal]);
  const [generation, setGeneration] = useState(0);
  const server = useServerStatus();

  const chooseQuality = useCallback((level: QualityLevel) => {
    setQuality(level);
    saveQuality(level);
  }, []);

  // Called from the button's click, which is the user gesture that lets audio start.
  const chooseMuted = useCallback(
    (next: boolean) => {
      setMuted(next);
      saveMuted(next);
      game?.setMuted(next);
    },
    [game],
  );
  const retrieve = useCallback(() => game?.fishing.retrieve(), [game]);

  useEffect(() => {
    if (!import.meta.env.DEV) return;
    const remount = () => setGeneration((n) => n + 1);
    window.addEventListener(REMOUNT_EVENT, remount);
    return () => window.removeEventListener(REMOUNT_EVENT, remount);
  }, []);

  return (
    <>
      <GameCanvas
        key={generation}
        hud={hud}
        quality={quality}
        muted={muted}
        transport={transport}
        authCheck={authCheck}
        onLoggedOut={onLoggedOut}
        onGame={setGame}
      />
      <FishingHud nodes={fishing} onRetrieve={retrieve} />
      <StatusPanel
        clientVersion={__APP_VERSION__}
        buildMode={import.meta.env.MODE}
        renderer={game?.info ?? null}
        server={server}
        net={game?.net ?? null}
        fpsRef={fps}
        positionRef={position}
        pendingRef={pending}
        correctionRef={correction}
        quality={quality}
        onQuality={chooseQuality}
        muted={muted}
        onMuted={chooseMuted}
        debugOpen={debugOpen}
        onDebugOpen={setDebugOpen}
      />
      {account && <AccountBar api={account.api} user={account.user} journalOpen={journalOpen} onJournal={toggleJournal} onLogout={account.onLogout} />}
      {journal && journalOpen && <JournalPanel source={journal} changes={game?.journalChanges ?? null} onClose={closeJournal} />}
      <LakeNotices board={game?.notices ?? null} />
      <PersonalNotices notices={game?.personalNotices ?? null} />
      <WorldNotice world={game?.world ?? null} />
      <ControlsHint controlsUsed={game?.controlsUsed ?? null} />
      <ConnectionBanner net={game?.net ?? null} />
    </>
  );
}
