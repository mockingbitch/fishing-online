import { useSyncExternalStore, type RefObject } from 'react';
import type { RendererInfo } from '../game/engine/GameEngine';
import { QUALITY_LEVELS, type QualityLevel } from '../game/quality';
import type { GameNet } from '../game/startGame';
import { RTT_SAMPLES, type NetView } from '../net/gameClient';
import type { ReconnectStatus } from '../net/reconnect';
import type { ServerStatus } from '../net/serverStatus';
import { sessionLabel } from './bannerContent';

interface StatusPanelProps {
  clientVersion: string;
  buildMode: string;
  renderer: RendererInfo | null;
  server: ServerStatus;
  /** The game's connection, or null while no game is running. */
  net: GameNet | null;
  /** Filled by the game, not by React. */
  fpsRef: RefObject<HTMLElement | null>;
  positionRef: RefObject<HTMLElement | null>;
  pendingRef: RefObject<HTMLElement | null>;
  correctionRef: RefObject<HTMLElement | null>;
  cameraRef: RefObject<HTMLElement | null>;
  quality: QualityLevel;
  onQuality: (level: QualityLevel) => void;
  muted: boolean;
  onMuted: (muted: boolean) => void;
  debugOpen: boolean;
  onDebugOpen: (open: boolean) => void;
}

const NO_GAME: NetView = { state: { kind: 'idle' }, playerCount: 0, rttMs: null };
const noSubscription = () => () => {};
const noView = () => NO_GAME;

/** Connection state for React. It changes on joins, leaves and a ping every two seconds, never per frame. */
export function useNetView(net: GameNet | null): NetView {
  return useSyncExternalStore(net?.subscribe ?? noSubscription, net?.getView ?? noView);
}

const IDLE: ReconnectStatus = { kind: 'idle' };
const idleReconnect = () => IDLE;

/** What automatic reconnection is doing. Changes on attempts, never per frame. */
export function useReconnect(net: GameNet | null): ReconnectStatus {
  return useSyncExternalStore(net?.reconnect.subscribe ?? noSubscription, net?.reconnect.get ?? idleReconnect);
}

function serverText(server: ServerStatus): { label: string; detail: string } {
  switch (server.kind) {
    case 'checking':
      return { label: 'Checking…', detail: '' };
    case 'online':
      return {
        label: 'Online',
        detail: server.version
          ? `v${server.version.version} · phase ${server.version.phase} · ${server.version.goVersion}`
          : 'version unknown',
      };
    case 'db-unavailable':
      return { label: 'Database unavailable', detail: server.detail };
    case 'offline':
      return { label: 'Server offline', detail: server.reason };
  }
}

export function StatusPanel(props: StatusPanelProps) {
  const { clientVersion, buildMode, renderer, server, net, quality, onQuality, muted, onMuted, debugOpen, onDebugOpen } = props;
  const { fpsRef, positionRef, pendingRef, correctionRef, cameraRef } = props;
  const serverInfo = serverText(server);
  const view = useNetView(net);
  const connection = sessionLabel(view.state, useReconnect(net));
  const joined = view.state.kind === 'joined' ? view.state : null;

  return (
    <aside className="status-panel" aria-label="Status">
      <h1>Ultimate Fishing Journey</h1>
      <dl>
        <dt>Session</dt>
        <dd data-testid="connection" data-state={connection.state} aria-live="polite">
          <span className="status-dot" aria-hidden="true" />
          {connection.label}
          {joined && <small>{joined.tickRateHz} Hz tick</small>}
        </dd>
        <dt>Players</dt>
        <dd data-testid="players">{joined ? `${view.playerCount} / ${joined.maxPlayers}` : '–'}</dd>
        <dt title={`Smallest round trip of the last ${RTT_SAMPLES} pings, measured in this page`}>Ping (best)</dt>
        <dd data-testid="rtt">{view.rttMs === null ? '–' : `${view.rttMs} ms`}</dd>
        <dt>FPS</dt>
        <dd>
          <span ref={fpsRef} data-testid="fps">
            –
          </span>
        </dd>
        <dt>Quality</dt>
        <dd>
          <span className="segmented" role="group" aria-label="Graphics quality">
            {QUALITY_LEVELS.map((level) => (
              <button
                key={level}
                type="button"
                data-testid={`quality-${level}`}
                aria-pressed={quality === level}
                onClick={(event) => {
                  onQuality(level);
                  if (event.detail > 0) event.currentTarget.blur();
                }}
              >
                {level === 'low' ? 'Low' : 'High'}
              </button>
            ))}
          </span>
        </dd>
        <dt>Sound</dt>
        <dd>
          <button
            type="button"
            className="icon-toggle"
            data-testid="sound-toggle"
            aria-pressed={!muted}
            onClick={(event) => {
              onMuted(!muted);
              // Keep Space for the game after a mouse click on the button.
              if (event.detail > 0) event.currentTarget.blur();
            }}
          >
            {muted ? 'Off' : 'On'}
          </button>
        </dd>
      </dl>
      <button
        type="button"
        className="link-button"
        data-testid="debug-toggle"
        aria-expanded={debugOpen}
        aria-controls="debug-readout"
        onClick={() => onDebugOpen(!debugOpen)}
      >
        {debugOpen ? 'Hide details' : 'Show details'}
      </button>
      {/* Always in the DOM so the game can write into it; hidden, not unmounted. */}
      <dl id="debug-readout" data-testid="debug-readout" hidden={!debugOpen}>
        <dt>Position</dt>
        <dd>
          <span ref={positionRef} data-testid="debug-position">
            –
          </span>
        </dd>
        <dt>Pending inputs</dt>
        <dd>
          <span ref={pendingRef} data-testid="debug-pending">
            –
          </span>
        </dd>
        <dt>Last correction</dt>
        <dd>
          <span ref={correctionRef} data-testid="debug-correction">
            –
          </span>
        </dd>
        <dt>Camera</dt>
        <dd>
          <span ref={cameraRef} data-testid="debug-camera">
            –
          </span>
        </dd>
        <dt>Client</dt>
        <dd>
          v{clientVersion} ({buildMode})
        </dd>
        <dt>Renderer</dt>
        <dd data-testid="renderer">
          {renderer ? (
            <>
              {renderer.api} · Babylon.js {renderer.babylonVersion}
              <small>{renderer.gpu}</small>
            </>
          ) : (
            'Starting…'
          )}
        </dd>
        <dt>Server</dt>
        <dd data-testid="server-status" data-status={server.kind}>
          <span className="status-dot" aria-hidden="true" />
          {serverInfo.label}
          {serverInfo.detail !== '' && <small>{serverInfo.detail}</small>}
        </dd>
      </dl>
    </aside>
  );
}
