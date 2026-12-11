import type { ConnectionState, DisconnectReason, RejectReason } from '../net/gameClient';

const REJECTED: Record<RejectReason, string> = {
  'session-full': 'This fishing spot is full. Try again in a moment.',
  'protocol-version': 'This client is out of date. Reload the page to update.',
  'unknown-zone': 'The server does not know this fishing spot.',
  'invalid-name': 'The server did not accept the player name.',
  'already-playing': 'You are playing in another tab or on another device.',
  unspecified: 'The server refused the connection.',
};

const DISCONNECTED: Record<DisconnectReason, string> = {
  // A browser does not say why a socket failed to open: server down, or refusing new connections (HTTP 429/503).
  'connect-failed': 'Cannot connect to the game server. It may be down or busy; try again in a moment.',
  'join-timeout': 'The game server did not answer.',
  closed: 'The connection to the game server was closed.',
  timeout: 'The game server stopped responding.',
  'protocol-error': 'The game server sent something this client does not understand.',
  'server-shutdown': 'The game server is restarting.',
  'slow-connection': 'Your connection was too slow to keep up with the game server.',
  idle: 'You were away for a while and the server freed your place. Press Retry to come back.',
  'refused-by-server': 'The game server refused a message from this client.',
  replaced: 'You are now playing in another tab, on another device or at another fishing spot.',
  'logged-out': 'You were logged out.',
  'seat-released': 'You were away too long and your place at this fishing spot was given up. Your last fight, if any, was not saved.',
};

export interface ConnectionText {
  /** Short label for the status panel. */
  label: string;
  /** Sentence for the banner, or null while there is nothing to tell the player. */
  message: string | null;
  /** Whether a retry makes sense. */
  canRetry: boolean;
}

export function connectionText(state: ConnectionState): ConnectionText {
  switch (state.kind) {
    case 'idle':
      return { label: 'Not connected', message: null, canRetry: false };
    case 'connecting':
      return { label: 'Connecting…', message: null, canRetry: false };
    case 'joined':
      return { label: 'Connected', message: null, canRetry: false };
    case 'rejected':
      return { label: 'Rejected', message: REJECTED[state.reason], canRetry: true };
    case 'disconnected':
      return { label: 'Disconnected', message: DISCONNECTED[state.reason], canRetry: true };
  }
}
