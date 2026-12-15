import { reconnectConfig } from '../net/config';
import type { ConnectionState } from '../net/gameClient';
import type { ReconnectStatus, UpdateReason } from '../net/reconnect';
import { connectionText, UPDATE_MESSAGE } from './connectionText';

/** A button of the connection banner. */
export type BannerAction = 'retry' | 'reload' | 'play-here';

/** What the connection banner shows, as plain data (ConnectionBanner.tsx draws it). */
export interface BannerContent {
  /** data-state of the banner. */
  state: 'logged-out' | 'elsewhere' | 'reconnecting' | 'connecting' | 'idle' | 'rejected' | 'disconnected';
  /** data-reason of the banner: the refusal or disconnect reason, when there is one. */
  reason: string | null;
  title: string;
  /** The line under the title, or null. */
  line: string | null;
  /** A small technical detail (the close reason), or null. */
  detail: string | null;
  /** Development builds only: which game data this build embeds, after a game data refusal. */
  devLine: string | null;
  actions: BannerAction[];
}

/** After the sparse retry after an update refusal has stopped: no promise that waiting helps any more. */
export const UPDATE_STOPPED_MESSAGE = 'The game and the server are on different versions.';
export const UPDATE_STOPPED_LINE = 'Stopped trying by itself. Reload the page.';

export interface BannerOptions {
  /** Development builds: the hash of the game data this build embeds, for the developer line. Null in production. */
  devGameDataSha256: string | null;
}

function devLine(reason: UpdateReason | string | null, options: BannerOptions): string | null {
  if (options.devGameDataSha256 === null || reason !== 'game-data-mismatch') return null;
  return `Development: this build embeds game data sha256 ${options.devGameDataSha256}. Compare GET /api/v1/version gameDataSha256 of the server; a fixture server needs vite-alt with UFJ_GAME_DATA_DIR=<the server's data directory>.`;
}

/**
 * The banner for a connection state and what automatic reconnection is doing, or null when there is
 * nothing to tell (joined). Pure: the banner changes only when one of the two changes, never per frame.
 */
export function bannerContent(state: ConnectionState, reconnect: ReconnectStatus, options: BannerOptions): BannerContent | null {
  if (state.kind === 'joined') return null;

  if (reconnect.kind === 'logged-out') {
    // Normally the page has already gone back to the login screen; this is what is left without accounts (development fake server).
    return { state: 'logged-out', reason: null, title: 'You were logged out.', line: null, detail: null, devLine: null, actions: [] };
  }

  if (reconnect.kind === 'elsewhere') {
    return {
      state: 'elsewhere',
      reason: null,
      title: 'You are playing in another tab, on another device or at another fishing spot.',
      line: 'Only one place per account. Play here to move your seat to this tab.',
      detail: null,
      devLine: null,
      actions: ['play-here'],
    };
  }

  if (reconnect.kind === 'update-wait') {
    // The server refused this build. Between two sparse attempts the connection is briefly "connecting":
    // the banner stays the same through it.
    return {
      state: 'rejected',
      reason: reconnect.reason,
      title: UPDATE_MESSAGE,
      line: `Trying again by itself every ${Math.round(reconnectConfig.updateRetryMs / 1000)} seconds.`,
      detail: null,
      devLine: devLine(reconnect.reason, options),
      actions: ['reload'],
    };
  }

  if (reconnect.kind === 'gave-up' && reconnect.update !== undefined) {
    // The sparse retry is over. Reload stays whatever the last attempt ran into; Retry too when that was
    // a connection that failed (the server may simply have been down at that moment).
    const failed = state.kind === 'disconnected';
    return {
      state: state.kind === 'disconnected' ? 'disconnected' : 'rejected',
      reason: state.kind === 'rejected' || state.kind === 'disconnected' ? state.reason : reconnect.update,
      title: UPDATE_STOPPED_MESSAGE,
      line: UPDATE_STOPPED_LINE,
      detail: state.kind === 'disconnected' && state.detail !== '' ? state.detail : null,
      devLine: devLine(reconnect.update, options),
      actions: failed ? ['reload', 'retry'] : ['reload'],
    };
  }

  if (reconnect.kind === 'waiting' || reconnect.kind === 'trying' || reconnect.kind === 'paused') {
    return {
      state: 'reconnecting',
      reason: null,
      title: 'Connection lost. Reconnecting…',
      line: reconnect.kind === 'paused' ? 'Waiting for this tab to be shown again.' : 'Your place at this fishing spot is held for a little while; a fight in progress waits for you.',
      detail: state.kind === 'disconnected' && state.detail !== '' ? state.detail : null,
      devLine: null,
      actions: [],
    };
  }

  const text = connectionText(state);
  const actions: BannerAction[] = [];
  if (text.canRetry) actions.push('retry');
  if (text.canReload) actions.push('reload');
  return {
    state: state.kind,
    reason: state.kind === 'rejected' || state.kind === 'disconnected' ? state.reason : null,
    title: text.message ?? (state.kind === 'connecting' ? 'Connecting to the game server…' : 'Not connected.'),
    line: 'You cannot move until you are connected: the server decides where every player is.',
    detail: state.kind === 'disconnected' && state.detail !== '' ? state.detail : null,
    devLine: state.kind === 'rejected' ? devLine(state.reason, options) : null,
    actions,
  };
}

/**
 * The Session line of the status panel. While the server refuses this build and the join is retried
 * every 20 s it stays "Waiting for update" (data-state rejected) instead of flashing "Connecting…" at
 * each attempt, so a screen reader on its aria-live region does not read every attempt.
 */
export function sessionLabel(state: ConnectionState, reconnect: ReconnectStatus): { label: string; state: ConnectionState['kind'] } {
  if (state.kind !== 'joined' && reconnect.kind === 'update-wait') return { label: 'Waiting for update', state: 'rejected' };
  return { label: connectionText(state).label, state: state.kind };
}
