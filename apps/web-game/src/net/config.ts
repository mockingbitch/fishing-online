/** Timing of the server status check shown in the status panel. */
export const serverStatusConfig = {
  intervalMs: 5000,
  timeoutMs: 3000,
} as const;

/** Settings of the realtime connection. Engineering values, not gameplay. */
export const gameClientConfig = {
  /** Path of the WebSocket endpoint on the page's own origin (the dev server proxies it). */
  path: '/ws',
  /** How long to wait for Welcome or JoinRejected after starting to connect. */
  joinTimeoutMs: 6000,
  /** A joined session with no snapshot for this long is treated as lost. */
  snapshotTimeoutMs: 5000,
  /**
   * Pings run on setInterval, which keeps running in a hidden tab (throttled to about
   * once a second by browsers): they are what tells the server a hidden tab is still
   * there (design section 7, hidden seat). 1000 ms stays well inside lostAfterS.
   */
  pingIntervalMs: 1000,
  /** How often timeouts are checked. */
  housekeepingIntervalMs: 500,
} as const;

/** Automatic reconnection (design section 7). Engineering values. */
export const reconnectConfig = {
  /** Delay before each automatic attempt; the last value repeats. */
  backoffMs: [500, 1000, 2000, 4000, 8000] as readonly number[],
  /** Added to awayAfterS before the one retry after REASON_ALREADY_PLAYING. */
  alreadyPlayingMarginMs: 500,
  /**
   * After REASON_PROTOCOL_VERSION or REASON_GAME_DATA_MISMATCH the join is tried again this often,
   * in case the server is the side being updated (a new client met an old server during a deploy).
   * Assumed (docs/design/phase-7-game-data-version.md section 13.2), not measured: sparse enough
   * that a page left open puts no load on a server, short enough that the player does not wait long.
   */
  updateRetryMs: 20_000,
  /** ... and for this long after the first such refusal; then the page stays on Reload. Assumed, as above. */
  updateRetryWindowMs: 300_000,
} as const;

/** HTTP endpoints of the account API (design section 2.1). */
export const authConfig = {
  base: '/api/v1',
  /** How many of the player's own catches "My catches" asks for. The server clamps to 1..50. */
  catchesLimit: 20,
} as const;
