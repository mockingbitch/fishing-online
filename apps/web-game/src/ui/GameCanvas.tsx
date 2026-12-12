import { useEffect, useRef, useState, type RefObject } from 'react';
import type { QualityLevel } from '../game/quality';
import { devBaitFromSearch } from '../app/devBait';
import { startGame, type GameHandle } from '../game/startGame';
import type { AuthCheck } from '../net/reconnect';
import type { TransportFactory } from '../net/transport';
import type { FishingHudRefs } from './FishingHud';

/** DOM nodes the game writes into every frame or so. Filled by the HUD, read by the game. */
export interface HudRefs {
  fps: RefObject<HTMLElement | null>;
  position: RefObject<HTMLElement | null>;
  pending: RefObject<HTMLElement | null>;
  correction: RefObject<HTMLElement | null>;
  camera: RefObject<HTMLElement | null>;
  fishing: FishingHudRefs;
}

interface GameCanvasProps {
  hud: HudRefs;
  /** The zone to open (zones.json id). Fixed for the life of the page: another zone is another page load. */
  zoneId: string;
  quality: QualityLevel;
  muted: boolean;
  /** Replaces the WebSocket to /ws. Only the development fake server uses it. */
  transport?: TransportFactory;
  /** Called with the running game, and with null when it stops. */
  onGame: (game: GameHandle | null) => void;
  /** Asked after a failed handshake; null without accounts (development fake server). Keep it stable. */
  authCheck?: AuthCheck | null;
  /** The account was logged out while playing. Keep it stable. */
  onLoggedOut?: () => void;
}

type GameError = { phase: 'start' | 'run'; message: string };

/**
 * The only bridge between React and the game. React mounts and unmounts the game;
 * it never takes part in a frame. The game creates and removes its own canvas, so
 * StrictMode's mount -> unmount -> mount leaves exactly one engine and one context.
 */
export function GameCanvas({ hud, zoneId, quality, muted, transport, onGame, authCheck = null, onLoggedOut }: GameCanvasProps) {
  const hostRef = useRef<HTMLDivElement>(null);
  const gameRef = useRef<GameHandle | null>(null);
  // The game starts with the quality current at mount; later changes are applied below without a restart.
  const initialQuality = useRef(quality);
  const initialMuted = useRef(muted);
  const [error, setError] = useState<GameError | null>(null);

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;
    let mounted = true;
    try {
      const game = startGame(host, {
        zoneId,
        fpsTarget: hud.fps.current,
        debugTargets: {
          position: hud.position.current,
          pending: hud.pending.current,
          correction: hud.correction.current,
          camera: hud.camera.current,
        },
        quality: initialQuality.current,
        muted: initialMuted.current,
        transport,
        authCheck,
        onLoggedOut,
        // The bait probe (Phase 6): `?bait=<id>` in the development build only; a production build sends ''.
        baitId: import.meta.env.DEV ? devBaitFromSearch(window.location.search) : '',
        fishingHud: Object.fromEntries(Object.entries(hud.fishing).map(([name, ref]) => [name, ref.current])),
        onFatal: (cause) => {
          if (mounted) setError({ phase: 'run', message: cause.message });
        },
      });
      gameRef.current = game;
      onGame(game);
      return () => {
        mounted = false;
        gameRef.current = null;
        onGame(null);
        game.dispose();
      };
    } catch (cause) {
      // eslint-disable-next-line react-hooks/set-state-in-effect -- one-off failure report, not per-frame state
      setError({ phase: 'start', message: cause instanceof Error ? cause.message : String(cause) });
    }
  }, [hud, zoneId, onGame, transport, authCheck, onLoggedOut]);

  useEffect(() => {
    initialQuality.current = quality;
    gameRef.current?.setQuality(quality);
  }, [quality]);

  useEffect(() => {
    initialMuted.current = muted;
  }, [muted]);

  return (
    <div ref={hostRef} className="game-host">
      {error !== null && (
        <p className="game-error" role="alert" data-phase={error.phase}>
          <span>
            {error.phase === 'start'
              ? 'Cannot start the 3D renderer: '
              : 'The game stopped because of an error: '}
            {error.message}
            {error.phase === 'run' && <small>Reload the page to start again.</small>}
          </span>
        </p>
      )}
    </div>
  );
}
