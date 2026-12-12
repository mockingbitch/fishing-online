/** The parts of `window.location` that changing zone uses. */
export interface ZoneLocation {
  readonly search: string;
  assign(url: string): void;
}

/**
 * Another zone is another page: leave this session first (LeaveSession, socket closed), so the
 * server frees the seat before the new page joins, then load the same page with `?zone=<next>`.
 * Other parameters of the URL (quality, debug flags, a test server) are kept, except the dev bait probe
 * `bait`: a bait belongs to one zone's bait list, and the playtest switches bait by reloading on purpose.
 */
export function changeZone(next: string, leaveSession: (() => void) | null, location: ZoneLocation): void {
  leaveSession?.();
  const params = new URLSearchParams(location.search);
  params.set('zone', next);
  params.delete('bait');
  location.assign(`?${params.toString()}`);
}
