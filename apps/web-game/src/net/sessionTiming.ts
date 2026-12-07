import fishingData from '@ufj/game-data/fishing' with { type: 'json' };

/**
 * Seat timing of the game server (docs/design/phase-4-multiplayer.md, section 7), in
 * seconds, from game-data fishing.json `session` (validated there, read by the server
 * too). The server counts these in ticks; the client only needs them to decide how
 * long to keep reconnecting and when to retry after REASON_ALREADY_PLAYING.
 */
export interface SessionTiming {
  /** A fight runs only while a PlayerMove arrived within this long; otherwise it is frozen. */
  presentLeaseS: number;
  /** Without PlayerMove for this long the player shows as away, and a no_takeover join may take the seat. */
  awayAfterS: number;
  /** Without any message for this long the server treats the connection as lost. */
  lostAfterS: number;
  /** How long a lost player's seat is held. */
  reconnectGraceS: number;
  /** How long a hidden tab's seat is held while its connection lives. */
  hiddenSeatS: number;
}

const block = fishingData.session;

export const sessionTiming: SessionTiming = {
  presentLeaseS: block.presentLeaseS,
  awayAfterS: block.awayAfterS,
  lostAfterS: block.lostAfterS,
  reconnectGraceS: block.reconnectGraceS,
  hiddenSeatS: block.hiddenSeatS,
};
