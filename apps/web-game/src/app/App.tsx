import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { QualityLevel } from '../game/quality';
import type { GameHandle } from '../game/startGame';
import { createAuthApi, logoutOutcome, type AccountUser, type LogoutOutcome } from '../net/auth';
import { meFailure } from './accountCheck';
import type { AuthCheck } from '../net/reconnect';
import { useServerStatus } from '../net/useServerStatus';
import { AccountBar } from '../ui/AccountBar';
import { ConnectionBanner } from '../ui/ConnectionBanner';
import type { TransportFactory } from '../net/transport';
import { ControlsHint } from '../ui/ControlsHint';
import { FishingHud, type FishingHudRefs } from '../ui/FishingHud';
import { JournalPanel, type JournalSource } from '../ui/JournalPanel';
import { GameLoadBoundary } from '../ui/GameLoadBoundary';
import { LoginScreen } from '../ui/LoginScreen';
import { isJournalKey } from '../ui/journalKey';
import { PersonalNotices } from '../ui/PersonalNotices';
import type { HudRefs } from '../ui/GameCanvas';
import { LakeNotices } from '../ui/LakeNotices';
import { loadMuted, saveMuted } from '../ui/soundSetting';
import { loadQuality, saveQuality } from '../ui/qualitySetting';
import { StatusPanel } from '../ui/StatusPanel';
import { WorldNotice } from '../ui/WorldNotice';
import { ZonePicker } from '../ui/ZonePicker';
import { DEFAULT_ZONE_ID, listZones, loadZone } from '../game/world/zone';
import { changeZone } from './changeZone';

// The game (Babylon and everything drawn) is its own chunk, fetched once the player is logged in,
// while the HUD and the status panel, which the game writes into, are already mounted. This keeps
// the main chunk under 2000 kB. App starts fetching it as soon as it mounts, so the download
// overlaps the session check and the login form. A failed fetch is caught by GameLoadBoundary
// (message and reload button) and, in a build, first by installPreloadRecovery (one reload).
// The journal and the login screen are small and stay in the main chunk: nothing else can fail
// to load once the page is up.
const loadGameCanvas = () => import('../ui/GameCanvas');
const GameCanvas = lazy(() => loadGameCanvas().then((m) => ({ default: m.GameCanvas })));

/** Shown while the session is checked. */
function CheckingScreen() {
  return (
    <main className="login-screen" data-testid="auth-checking">
      <p>Checking your session…</p>
    </main>
  );
}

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
  const zoomLabel = useRef<HTMLSpanElement>(null);
  const method = useRef<HTMLButtonElement>(null);
  return useMemo(
    () => ({ root, prompt, hint, notice, gauge, fill, slack, dragMarker, breakZone, dragText, lineText, power, powerFill, result, retrieve, zoomFrame, zoomLabel, method }),
    [],
  );
}

interface AppProps {
  /** The zone to open (main.tsx: resolveZoneId of the page's `?zone=`). */
  zoneId?: string;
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
 * - offline    /auth/me could not answer (503, 429, network): say so and offer to try again (429: also by itself)
 * - user       logged in: the game
 */
type Account =
  | { kind: 'dev' }
  | { kind: 'checking' }
  /** `retryLogout`: the last logout did not reach the server; trying again from here may still revoke the session. */
  | { kind: 'anonymous'; notice: string | null; retryLogout?: boolean }
  | { kind: 'offline'; message: string; retryInMs: number | null }
  | { kind: 'user'; user: AccountUser };

export function App({ zoneId = DEFAULT_ZONE_ID, transport, journal }: AppProps = {}) {
  const api = useMemo(() => createAuthApi(), []);
  const [account, setAccount] = useState<Account>(() => (transport ? { kind: 'dev' } : { kind: 'checking' }));

  // Prefetch the game's chunk; a failure here shows up when GameCanvas itself loads.
  useEffect(() => {
    loadGameCanvas().catch(() => {});
  }, []);

  // Page load (and after a login whose answer did not name the account): who is logged in?
  useEffect(() => {
    if (account.kind !== 'checking') return;
    let live = true;
    void api.me().then((result) => {
      if (!live) return;
      if (result.ok) setAccount({ kind: 'user', user: result.value });
      else if (result.error.kind === 'unauthorized') setAccount({ kind: 'anonymous', notice: null });
      else setAccount({ kind: 'offline', ...meFailure(result.error) });
    });
    return () => {
      live = false;
    };
  }, [account.kind, api]);

  // A 429 on /auth/me checks again by itself once Retry-After has passed (a separate effect:
  // the check above is cleaned up as soon as the account leaves 'checking').
  const retryInMs = account.kind === 'offline' ? account.retryInMs : null;
  useEffect(() => {
    if (retryInMs === null) return;
    const timer = setTimeout(() => setAccount({ kind: 'checking' }), retryInMs);
    return () => clearTimeout(timer);
  }, [retryInMs, account]);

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
      return <CheckingScreen />;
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
          zoneId={zoneId}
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
  zoneId: string;
  transport?: TransportFactory;
  authCheck: AuthCheck | null;
  onLoggedOut: () => void;
  account: { api: ReturnType<typeof createAuthApi>; user: AccountUser; onLogout: (outcome: LogoutOutcome) => void } | null;
  /** Where the journal is read from; null: no journal (development without the fake's stand-in). */
  journal: JournalSource | null;
}

function Game({ zoneId, transport, authCheck, onLoggedOut, account, journal }: GameProps) {
  const fps = useRef<HTMLElement>(null);
  const position = useRef<HTMLElement>(null);
  const pending = useRef<HTMLElement>(null);
  const correction = useRef<HTMLElement>(null);
  const cameraView = useRef<HTMLElement>(null);
  const fishing = useFishingHudRefs();
  const hud = useMemo<HudRefs>(() => ({ fps, position, pending, correction, camera: cameraView, fishing }), [fishing]);

  const [game, setGame] = useState<GameHandle | null>(null);
  const [quality, setQuality] = useState<QualityLevel>(loadQuality);
  const [muted, setMuted] = useState(loadMuted);
  const [debugOpen, setDebugOpen] = useState(false);
  const [journalOpen, setJournalOpen] = useState(false);
  const toggleJournal = useCallback(() => setJournalOpen((open) => !open), []);
  const closeJournal = useCallback(() => setJournalOpen(false), []);
  // Other zones to go to: only when game-data has more than one (the real data has one, so no button).
  const zones = useMemo(() => listZones(), []);
  const [pickerOpen, setPickerOpen] = useState(false);
  const openPicker = useCallback(() => setPickerOpen(true), []);
  const closePicker = useCallback(() => setPickerOpen(false), []);
  // Another zone is another page (changeZone.ts): LeaveSession first, then ?zone=<id>.
  const chooseZone = useCallback((next: string) => changeZone(next, game ? () => game.leaveSession() : null, window.location), [game]);
  // The controls hint says "by the reeds" only where the zone has reed beds.
  const hasReeds = useMemo(() => zones.some((z) => z.id === zoneId) && loadZone(zoneId).reedArcs.length > 0, [zones, zoneId]);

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
  const toggleMethod = useCallback(() => game?.fishing.toggleMethod(), [game]);

  useEffect(() => {
    if (!import.meta.env.DEV) return;
    const remount = () => setGeneration((n) => n + 1);
    window.addEventListener(REMOUNT_EVENT, remount);
    return () => window.removeEventListener(REMOUNT_EVENT, remount);
  }, []);

  return (
    <>
      <GameLoadBoundary key={generation}>
        <Suspense fallback={null}>
          <GameCanvas
            hud={hud}
            zoneId={zoneId}
            quality={quality}
            muted={muted}
            transport={transport}
            authCheck={authCheck}
            onLoggedOut={onLoggedOut}
            onGame={setGame}
          />
        </Suspense>
      </GameLoadBoundary>
      <FishingHud nodes={fishing} onRetrieve={retrieve} onToggleMethod={toggleMethod} />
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
        cameraRef={cameraView}
        quality={quality}
        onQuality={chooseQuality}
        muted={muted}
        onMuted={chooseMuted}
        debugOpen={debugOpen}
        onDebugOpen={setDebugOpen}
      />
      {account && <AccountBar api={account.api} user={account.user} journalOpen={journalOpen} onJournal={toggleJournal} onChangeSpot={zones.length > 1 ? openPicker : null} onLogout={account.onLogout} />}
      {pickerOpen && zones.length > 1 && <ZonePicker zones={zones} currentId={zoneId} onChoose={chooseZone} onClose={closePicker} />}
      {journal && journalOpen && <JournalPanel source={journal} zoneId={zoneId} changes={game?.journalChanges ?? null} onClose={closeJournal} />}
      <LakeNotices board={game?.notices ?? null} />
      <PersonalNotices notices={game?.personalNotices ?? null} />
      <WorldNotice world={game?.world ?? null} />
      <ControlsHint controlsUsed={game?.controlsUsed ?? null} hasReeds={hasReeds} />
      <ConnectionBanner net={game?.net ?? null} />
    </>
  );
}
