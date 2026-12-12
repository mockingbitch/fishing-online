// Bite logger for the 2026-12-09 playtests (docs/playtests/2026-12-09-facilitator-checklist.md, step 5).
// Paste into the DevTools console of the player's tab AFTER the lake has loaded (dev build only:
// window.__ufjDebug does not exist in a production build). It only reads window.__ufjDebug; it sends
// nothing to the server and changes nothing in the game.
//
// One record per cast that ends in a result (catch, loss, miss, stolen bait, retrieve), in
// window.__ptlog.casts; phase changes in window.__ptlog.events; every 5 s the player's position,
// phase, period and weather in window.__ptlog.track (for who stands where at dusk, and recasts).
// Every record (casts, events, track) carries `bait`, the page's ?bait= (null: none, the default bait; part I, K6). It is
// what the page asked for; what the server used is in its log (msg="cast accepted", msg=bite).
// At the end of a part:   copy(JSON.stringify(window.__ptlog, null, 1))
// then paste into docs/playtests/2026-12-09-results/<session>/<player>-<part>.json. Stop with window.__ptlog.stop().
(() => {
  if (!window.__ufjDebug) throw new Error('no window.__ufjDebug: open the dev server (make web or the Vite alt), not a build');
  if (window.__ptlog?.stop) window.__ptlog.stop();
  const PHASE = ['idle', 'CASTING', 'WAITING', 'BITING', 'FIGHTING'];
  const OUTCOME = ['UNSPECIFIED', 'LANDED', 'LINE_BREAK', 'HOOK_LOST', 'MISS_EARLY', 'MISS_LATE', 'BAIT_STOLEN', 'RETRIEVED', 'ABANDONED'];
  const t0 = performance.now();
  const ms = () => Math.round(performance.now() - t0);
  const bait = () => new URLSearchParams(location.search).get('bait');
  const log = { startedAt: new Date().toISOString(), player: null, part: null, bait: bait(), events: [], casts: [], track: [] };
  let lastTrack = -Infinity;
  let last = null;
  let cast = null;
  let lastResult = null;
  const read = () => {
    const g = window.__ufjDebug.game();
    if (!g || !g.fishing) return null;
    const f = g.fishing;
    const sky = window.__ufjDebug.sky?.() ?? null;
    return {
      phase: PHASE[f.phase] ?? String(f.phase),
      method: f.bottom?.method ?? null,
      selected: f.bottom?.selected ?? null,
      inset: f.drawn?.zoomActive ?? null,
      insetKind: f.drawn?.insetKind ?? null,
      tipInView: g.camera?.rodTipInView ?? null,
      cameraMode: g.camera?.mode ?? null,
      strikes: f.sent?.strike ?? 0,
      bell: { ...(f.bottom?.bellRung ?? {}) },
      cues: { ...(f.floatCues ?? {}) },
      result: f.result,
      muted: f.audio?.muted ?? null,
      period: sky?.period ?? null,
      dayFrac: sky ? Math.round(sky.dayFrac * 1000) / 1000 : null,
      weather: sky?.serverWeather ?? null,
      player: f.player ? { x: Math.round(f.player.x * 10) / 10, z: Math.round(f.player.z * 10) / 10 } : null,
      fps: Number(document.querySelector('[data-testid="fps"]')?.textContent) || null,
    };
  };
  const tick = () => {
    let s;
    try {
      s = read();
    } catch (error) {
      log.events.push({ t: ms(), error: String(error) });
      return;
    }
    if (!s) return;
    const now = ms();
    if (now - lastTrack >= 5000) {
      lastTrack = now;
      log.track.push({ t: now, bait: bait(), phase: s.phase, method: s.method, x: s.player?.x ?? null, z: s.player?.z ?? null, period: s.period, dayFrac: s.dayFrac, weather: s.weather, fps: s.fps });
    }
    if (!last || s.phase !== last.phase) {
      log.events.push({ t: now, bait: bait(), phase: s.phase, method: s.method, inset: s.inset, tipInView: s.tipInView, period: s.period, weather: s.weather });
      if (s.phase === 'WAITING' && (!last || last.phase !== 'BITING')) {
        cast = { tCast: now, method: s.method, period: s.period, dayFrac: s.dayFrac, weather: s.weather, player: s.player, fps: s.fps, muted: s.muted };
      }
      if (s.phase === 'BITING' && cast) {
        cast.tBite = now;
        cast.bellAtBite = s.bell;
      }
    }
    if (cast && last) {
      // Bottom fishing: the first heavy bell stroke ("keng") of this bite.
      if (cast.tBite !== undefined && cast.tFirstHeavy === undefined && (s.bell.heavy ?? 0) > (last.bell.heavy ?? 0)) cast.tFirstHeavy = now;
      // Float: the plunge ("bụp") and the surfacing ("lóc") of the snakehead.
      if (cast.tPlunge === undefined && (s.cues.plunge ?? 0) > (last.cues.plunge ?? 0)) cast.tPlunge = now;
      if (cast.tSurface === undefined && (s.cues.surface ?? 0) > (last.cues.surface ?? 0)) cast.tSurface = now;
      if (s.strikes > last.strikes && cast.tStrike === undefined) {
        cast.tStrike = now;
        cast.insetAtStrike = s.inset;
        cast.tipInViewAtStrike = s.tipInView;
        cast.cameraModeAtStrike = s.cameraMode;
      }
    }
    const key = s.result ? JSON.stringify(s.result) : null;
    if (key && key !== lastResult) {
      const r = s.result;
      const rec = { ...(cast ?? { tCast: null }), bait: bait(), tResult: now, outcome: OUTCOME[r.outcome] ?? String(r.outcome), speciesId: r.speciesId || null, missedSpeciesId: r.missedSpeciesId || null, weightG: r.weightG || null };
      if (rec.tFirstHeavy !== undefined && rec.tStrike !== undefined) rec.heavyToStrikeMs = rec.tStrike - rec.tFirstHeavy;
      if (rec.tSurface !== undefined && rec.tStrike !== undefined) rec.surfaceToStrikeMs = rec.tStrike - rec.tSurface;
      if (rec.tBite !== undefined) rec.waitS = Math.round((rec.tBite - rec.tCast) / 100) / 10;
      log.casts.push(rec);
      cast = null;
    }
    lastResult = key;
    last = s;
  };
  const timer = setInterval(tick, 30);
  log.stop = () => clearInterval(timer);
  log.summary = () => log.casts.map((c) => `${c.method ?? '?'} bait=${c.bait ?? '-'} ${c.outcome} ${c.speciesId ?? c.missedSpeciesId ?? ''} wait=${c.waitS ?? '-'}s inset=${c.insetAtStrike ?? '-'} tip=${c.tipInViewAtStrike ?? '-'} keng->strike=${c.heavyToStrikeMs ?? '-'}ms ${c.period ?? ''}/${c.weather ?? ''}`).join('\n');
  window.__ptlog = log;
  console.info('[ptlog] logging; window.__ptlog.summary() for a table, copy(JSON.stringify(window.__ptlog, null, 1)) to save');
})();
