/**
 * Presentation timing of the journal news. All values are assumptions (not playtested);
 * none of them changes what happens in the game, only how long a line stays and how
 * the sounds of one landed fish are spaced.
 */
export const journalConfig = {
  /** Seconds a personal line ("New personal best", "Journal stamp") stays on screen. Assumed. */
  personalNoticeSeconds: 7,
  /** Personal lines shown at once; the oldest goes first. Assumed. */
  personalNoticeMax: 4,
  /** Catch ticks remembered to drop CatchNews the server sends again after a resume (it keeps up to 8). */
  dedupeMemory: 64,
} as const;
