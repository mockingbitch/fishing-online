import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { App, REMOUNT_EVENT } from './app/App';
import './app/app.css';
import { installPreloadRecovery } from './app/preloadRecovery';
import { listZones, loadZone, resolveZoneId } from './game/world/zone';
import { GAME_DATA_SHA256 } from './net/gameDataVersion';
import type { TransportFactory } from './net/transport';
import type { JournalSource } from './ui/JournalPanel';

/**
 * Development only: `?fake` (optionally `&lag=80`, `&bots=3` for other players, `&dayFrac=0.6` for the time of day,
 * `&weather=overcast`, `&rain=0.8` for rain of that intensity) connects the game to a fake server
 * running in the page instead of the real one, so fishing can be played before the
 * Go server has it. In a production build this whole branch, and the import, is removed.
 */
/** The zone this page opens: `?zone=<id>` when game-data has it, otherwise the default (the lake). */
const zoneId = resolveZoneId(window.location.search);

let fakeTransport: TransportFactory | undefined;
let fakeJournal: JournalSource | undefined;
let fakeControl: unknown = null;
if (import.meta.env.DEV) {
  const params = new URLSearchParams(window.location.search);
  if (params.has('fake')) {
    const [{ createFakeLink }, { loadZone }, zones] = await Promise.all([
      import('./net/testing/fakeLink'),
      import('./game/world/zone'),
      import('@ufj/game-data/zones'),
    ]);
    const castDistanceM = zones.default.zones.find((zone) => zone.id === zoneId)?.castDistanceM ?? [10, 25];
    const link = createFakeLink({
      zone: loadZone(zoneId),
      castDistanceM: [castDistanceM[0] ?? 10, castDistanceM[1] ?? 25],
      lagMs: Math.min(2000, Math.max(0, Number(params.get('lag')) || 0)),
      bots: Math.min(7, Math.max(0, Math.trunc(Number(params.get('bots')) || 0))),
      dayFrac: params.has('dayFrac') && Number.isFinite(Number(params.get('dayFrac'))) ? Number(params.get('dayFrac')) : undefined,
      // `&rain=` alone means rain.
      weather: (['clear', 'overcast', 'rain'] as const).find((kind) => kind === params.get('weather')) ?? (params.has('rain') ? 'rain' : undefined),
      rain: params.has('rain') ? Math.min(1, Math.max(0, Number(params.get('rain')) || 0)) : undefined,
    });
    fakeTransport = link.transport;
    fakeJournal = link.journal;
    fakeControl = link.control;
    console.info('[dev] ?fake: using the in-page fake server; nothing here talks to the real game server.');
  }
}

if (import.meta.env.DEV) {
  // Diagnostics for the smoke check (scripts/smoke.mjs). Not present in production builds. Imported
  // here, not at the top, so that the production entry chunk does not pull the game (and Babylon)
  // in: App loads the game canvas lazily.
  const [{ liveEngineCount, liveEngineList }, { liveGameList }] = await Promise.all([import('./game/engine/GameEngine'), import('./game/startGame')]);
  // Which game data this build embeds: a server on other data refuses the join (REASON_GAME_DATA_MISMATCH);
  // compare with GET /api/v1/version .gameDataSha256. vite-alt then needs UFJ_GAME_DATA_DIR set to the server's data.
  console.warn(`[dev] game data sha256 ${GAME_DATA_SHA256}`);
  Object.defineProperty(window, '__ufjDebug', {
    value: {
      /** Hash of the game data this build embeds (sent in JoinSession.game_data_sha256). */
      gameDataSha256: GAME_DATA_SHA256,
      liveEngineCount,
      liveGameCount: () => liveGameList().length,
      engineStates: () => liveEngineList().map((engine) => engine.state),
      /** State of the running game, as plain data. */
      game: () => {
        const game = liveGameList()[0];
        if (!game) return null;
        const self = game.debug.serverSelf();
        return {
          zoneId: game.zoneId,
          net: game.debug.net(),
          serverSelf: self ? { ...self.state, lastInputSeq: self.lastInputSeq, serverTick: Number(self.serverTick) } : null,
          rendered: game.debug.rendered(),
          pendingInputs: game.debug.pendingInputs(),
          corrections: game.debug.corrections(),
          players: game.debug.players().length,
          assetsSettled: game.debug.assetsSettled(),
          movement: game.debug.movement(),
          world: game.world.get(),
          controlsUsed: game.controlsUsed.get(),
          fishing: game.debug.fishing(),
          signs: game.debug.signs(),
          cameraYaw: game.debug.cameraYaw(),
          camera: game.debug.cameraView(),
          frames: game.debug.frames(),
        };
      },
      /** Stops the clock of the surface signs, and optionally moves them on by a number of seconds, for pictures. */
      signClock: (paused: boolean, advanceSeconds?: number) => liveGameList()[0]?.debug.signClock(paused, advanceSeconds),
      /** The zones of the page's game data, and the opened zone's world (Phase 6 river step 0). */
      zoneInfo: () => ({ id: zoneId, zones: listZones(), world: loadZone(zoneId).world }),
      /** Time of day, period, weather, sky probe and light as drawn (Phase 6). */
      sky: () => liveGameList()[0]?.debug.sky() ?? null,
      /**
       * For pictures: `{ paused, dayFrac, weather, rain }` draws that time and weather instead of the
       * server's (null gives it back) and stops the water's clocks. Nothing is sent to the server.
       */
      skyClock: (settings: Parameters<NonNullable<ReturnType<typeof liveGameList>[number]>['debug']['skyClock']>[0]) => liveGameList()[0]?.debug.skyClock(settings),
      /** The next sky probe fails: the flat environment should replace it and everything still draw. */
      failNextSkyProbe: () => liveGameList()[0]?.debug.failNextSkyProbe(),
      /** No sky probe is being made (with skyClock `holdProbes` none will start): two renders of one moment see the same light. */
      skyIdle: () => liveGameList()[0]?.debug.skyIdle() ?? false,
      /** Switches the sun's shadows or the post-processing pipeline off and on (finding render-to-render noise). */
      debugEffects: (settings: { shadows?: boolean; pipeline?: boolean }) => liveGameList()[0]?.debug.debugEffects(settings),
      /** True when every character mesh is ready to draw with its PBR material. */
      characterReady: () => liveGameList()[0]?.debug.characterReady() ?? false,
      /** Reed clumps as placed, checked against the zone's reed arcs. */
      reeds: () => liveGameList()[0]?.debug.reeds() ?? null,
      /** Where a world position is on the canvas, in CSS pixels. */
      project: (x: number, y: number, z: number) => liveGameList()[0]?.debug.project(x, y, z) ?? null,
      /** The float as drawn this frame: [phase, dy, dx, tilt]. Cheap enough to call every frame. */
      floatSample: () => liveGameList()[0]?.debug.floatSample() ?? null,
      /** Other players as drawn: position, away, fishing phase, rig numbers, the catch line shown. */
      remotes: () => liveGameList()[0]?.debug.remotes() ?? null,
      /** Controls of the in-page fake server, or null when the real server is used. */

      fake: fakeControl,
      setCharacterVisible: (visible: boolean) => liveGameList()[0]?.debug.setCharacterVisible(visible),
      characterRect: () => liveGameList()[0]?.debug.characterRect() ?? null,
      /** Unmounts the game and mounts a new one, as navigating away and back would. */
      remountGame: () => window.dispatchEvent(new Event(REMOUNT_EVENT)),
      /** Registers a system that throws on its next frame, to exercise the fatal-error path. */
      injectFault: (message: string) => {
        for (const engine of liveEngineList()) {
          engine.loop.register({
            frameUpdate() {
              throw new Error(message);
            },
          });
        }
      },
    },
  });
}

// A chunk of the game that cannot be fetched (usually a new deploy removed the old files): reload
// once; a second failure is shown by GameLoadBoundary.
installPreloadRecovery(
  window,
  (() => {
    try {
      return window.sessionStorage;
    } catch {
      return null;
    }
  })(),
  () => window.location.reload(),
);

const root = document.getElementById('root');
if (!root) throw new Error('#root element is missing from index.html');
createRoot(root).render(
  <StrictMode>
    <App zoneId={zoneId} transport={fakeTransport} journal={fakeJournal} />
  </StrictMode>,
);
