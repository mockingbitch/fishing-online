/**
 * The same page with `v=<nowMs>` in its query, every other query parameter (`?fake`, `?zone=`...) and
 * the fragment kept as they were. A cache between the browser and the server then has to serve
 * index.html afresh, which a plain location.reload() does not guarantee
 * (docs/design/phase-7-game-data-version.md section 13.2).
 */
export function cacheBustingUrl(href: string, nowMs: number): string {
  const url = new URL(href);
  const kept = url.search
    .slice(1)
    .split('&')
    .filter((part) => part !== '' && part.split('=')[0] !== 'v');
  kept.push(`v=${Math.trunc(nowMs)}`);
  url.search = `?${kept.join('&')}`;
  return url.href;
}

/** Reload pressed after the server refused this build: load the page again past any cache. */
export function reloadForUpdate(): void {
  window.location.assign(cacheBustingUrl(window.location.href, Date.now()));
}
