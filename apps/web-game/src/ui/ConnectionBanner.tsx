import { useSyncExternalStore } from 'react';
import type { GameNet } from '../game/startGame';
import type { ReconnectStatus } from '../net/reconnect';
import { connectionText } from './connectionText';
import { useNetView } from './StatusPanel';

const IDLE: ReconnectStatus = { kind: 'idle' };
const noSubscription = () => () => {};
const idle = () => IDLE;

/** What automatic reconnection is doing. Changes on attempts, never per frame. */
function useReconnect(net: GameNet | null): ReconnectStatus {
  return useSyncExternalStore(net?.reconnect.subscribe ?? noSubscription, net?.reconnect.get ?? idle);
}

/**
 * Tells the player why the character cannot move: positions come from the server, so
 * without a session there is nothing to play. While the connection is being restored
 * by itself it says so; when it gives up it offers Retry; when the seat is played in
 * another tab or device it offers "Play here".
 */
export function ConnectionBanner({ net }: { net: GameNet | null }) {
  const view = useNetView(net);
  const reconnect = useReconnect(net);
  if (view.state.kind === 'joined' || net === null) return null;
  const text = connectionText(view.state);

  if (reconnect.kind === 'logged-out') {
    // Normally the page has already gone back to the login screen; this is what is left without accounts (development fake server).
    return (
      <div className="connection-banner" role="status" data-testid="connection-banner" data-state="logged-out">
        <strong>You were logged out.</strong>
      </div>
    );
  }

  if (reconnect.kind === 'elsewhere') {
    return (
      <div className="connection-banner" role="status" data-testid="connection-banner" data-state="elsewhere">
        <strong>You are playing in another tab, on another device or at another fishing spot.</strong>
        <span>Only one place per account. Play here to move your seat to this tab.</span>
        <button type="button" data-testid="play-here" onClick={net.playHere}>
          Play here
        </button>
      </div>
    );
  }

  if (reconnect.kind === 'waiting' || reconnect.kind === 'trying' || reconnect.kind === 'paused') {
    return (
      <div className="connection-banner" role="status" data-testid="connection-banner" data-state="reconnecting">
        <strong>Connection lost. Reconnecting…</strong>
        <span>
          {reconnect.kind === 'paused'
            ? 'Waiting for this tab to be shown again.'
            : 'Your place at this fishing spot is held for a little while; a fight in progress waits for you.'}
        </span>
        {view.state.kind === 'disconnected' && view.state.detail !== '' && <small>{view.state.detail}</small>}
      </div>
    );
  }

  return (
    <div className="connection-banner" role="status" data-testid="connection-banner" data-state={view.state.kind}>
      <strong>{text.message ?? (view.state.kind === 'connecting' ? 'Connecting to the game server…' : 'Not connected.')}</strong>
      <span>You cannot move until you are connected: the server decides where every player is.</span>
      {view.state.kind === 'disconnected' && view.state.detail !== '' && <small>{view.state.detail}</small>}
      {text.canRetry && (
        <button type="button" data-testid="retry" onClick={net.retry}>
          Retry
        </button>
      )}
    </div>
  );
}
