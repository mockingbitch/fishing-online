/**
 * Development only: the bait probe of the three-species playtest (docs/content/equipment/species-baits.md
 * section 12.1). `?bait=<id>` sends that bait id with every CastRequest; the server checks it against the
 * zone's baits and refuses one it does not offer (REASON_BAIT_NOT_ALLOWED), so a mistyped id shows as a
 * refused cast rather than silently fishing with the default bait. No parameter, or an empty one: '' (the
 * zone's default bait). There is no UI for it; a production build never reads it (startGame passes '').
 */
export const MAX_DEV_BAIT_LENGTH = 64;

/** The bait id of `?bait=` in a URL search string, '' when there is none. Overlong values are cut. */
export function devBaitFromSearch(search: string): string {
  const value = new URLSearchParams(search).get('bait');
  return value === null ? '' : value.trim().slice(0, MAX_DEV_BAIT_LENGTH);
}
