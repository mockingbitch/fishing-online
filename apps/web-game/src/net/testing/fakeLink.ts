import { FishingResult_BreakCause, FishingResult_Outcome, SurfaceSign_Kind, WeatherKind, type CastRejected_Reason } from '@ufj/game-protocol';
import fishingData from '@ufj/game-data/fishing' with { type: 'json' };
import type { JournalSource } from '../../ui/JournalPanel';
import type { TransportFactory } from '../transport';
import { FakeBot } from './fakeBot';
import { demoScript, type FakeBite } from './fakeFishing';
import { FakeServer, type FakeConnection, type FakeZone } from './fakeServer';
import { worldBounds } from '@ufj/game-data/geometry';
import type { ZoneWorld } from '@ufj/game-data/movement';

/** The middle of the water's bounding box: where the bots cast towards, in a lake or a channel. */
function waterCentre(world: ZoneWorld): { x: number; z: number } {
  const { minX, minZ, sizeX, sizeZ } = worldBounds(world);
  return { x: minX + sizeX / 2, z: minZ + sizeZ / 2 };
}

export interface FakeLinkOptions {
  zone: FakeZone;
  castDistanceM: readonly [number, number];
  /** One-way delay of every frame, milliseconds. */
  lagMs?: number;
  tickRateHz?: number;
  /** Seconds between two ambient surface signs; 0 turns them off. Default 15. */
  ambientSignSeconds?: number;
  /** Other players run by the page (FakeBot), to see how others are drawn. Default 0. */
  bots?: number;
  /** Where the day starts, 0..1; default: where wall time puts it, as on the real server. */
  dayFrac?: number;
  /** Weather at the start; default clear. */
  weather?: 'clear' | 'overcast' | 'rain';
  /** Rain intensity 0..1 (only for rain); default 0.7. */
  rain?: number;
}

const WEATHER_KINDS = { clear: WeatherKind.CLEAR, overcast: WeatherKind.OVERCAST, rain: WeatherKind.RAIN } as const;

/** The account of the page's own player on the fake server: the same on every connection, so a reconnect resumes the seat. */
const LOCAL_ACCOUNT = { userId: 'dev-local', displayName: 'You' };
const BOT_NAMES = ['Lan', 'Minh', 'Hoa', 'Tuấn', 'Mai', 'Khoa', 'Linh'];

/**
 * Runs the fake server inside the page, ticking on a real timer, so the fishing
 * client can be driven end to end before the Go server has fishing. Development
 * only: main.tsx imports this behind `import.meta.env.DEV` and the `?fake` query
 * flag, so it is not part of a production build.
 */
export function createFakeLink(options: FakeLinkOptions) {
  const tickRateHz = options.tickRateHz ?? 30;
  const lagMs = options.lagMs ?? 0;
  // The Phase 4 server's rules: a fight freezes without its player, seats are held and released.
  const server = new FakeServer({ zone: options.zone, tickRateHz, maxPlayers: 8, castDistanceM: options.castDistanceM, enforcePresence: true });
  const bots: FakeBot[] = [];
  for (let i = 0; i < Math.min(7, Math.max(0, options.bots ?? 0)); i++) {
    bots.push(
      new FakeBot({
        server,
        zoneId: options.zone.id,
        aim: waterCentre(options.zone.world),
        userId: `dev-bot-${i + 1}`,
        displayName: BOT_NAMES[i] ?? `Bot ${i + 1}`,
        tickRateHz,
        walkTicks: 45 + i * 20,
        walkYaw: (i % 2 === 0 ? 1 : -1) * (1.2 + i * 0.2),
      }),
    );
  }
  // Ambient signs, as a player standing at the spawn points would get them: tilapia dimples in
  // the shallows of the landing bay, carp bubbles further out, and a grass carp swirl in front of
  // the nearest reed bed. One every 15 s is the middle of the design's 2 to 6 a minute.
  const spawn = options.zone.world.spawnPoints[0] ?? { x: 0, z: 0 };
  const kinds = { dimples: SurfaceSign_Kind.DIMPLES, bubbles: SurfaceSign_Kind.BUBBLES, swirl: SurfaceSign_Kind.SWIRL };
  server.signs.ambient.push(
    // As shares of how far a player sees signs (viewM), so every spot is in view from the spawn point.
    ...[
      { right: 0.3, out: 0.45, kind: kinds.dimples },
      { right: -0.2, out: 0.8, kind: kinds.bubbles },
      { right: 0.5, out: 0.6, kind: kinds.dimples },
      { right: 0.35, out: 0.85, kind: kinds.bubbles },
      { right: -0.6, out: 0.65, kind: kinds.swirl },
    ].map((spot) => ({ x: spawn.x + spot.right * server.signs.viewM, z: spawn.z + spot.out * server.signs.viewM, kind: spot.kind, intensity: 0.6 })),
  );
  server.signs.ambientEveryTicks = (options.ambientSignSeconds ?? 15) * tickRateHz;
  // Time of day and weather, as the Phase 6 server sends them.
  const { dayLengthS, originUnixS } = fishingData.worldClock;
  const wallFrac = (((Date.now() / 1000 - originUnixS) % dayLengthS) + dayLengthS) % dayLengthS / dayLengthS;
  server.setDayFrac(options.dayFrac ?? wallFrac, dayLengthS * tickRateHz);
  server.setWeather(WEATHER_KINDS[options.weather ?? 'clear'], options.rain ?? 0.7);
  const tickMs = 1000 / tickRateHz;
  let last = performance.now();
  let owed = 0;
  const timer = setInterval(() => {
    const now = performance.now();
    // Catch up after a slow frame, but never more than a third of a second at once.
    owed = Math.min(owed + (now - last), tickMs * 10);
    last = now;
    while (owed >= tickMs) {
      owed -= tickMs;
      server.step();
      for (const bot of bots) bot.tick();
    }
  }, tickMs / 2);

  const transport: TransportFactory = (handlers) => {
    let live = true;
    let connection: FakeConnection | null = null;
    // Frames keep their order: every one is delayed by the same amount.
    const later = (run: () => void) => setTimeout(() => live && run(), lagMs);
    const opening = setTimeout(() => {
      if (!live) return;
      connection = server.accept(
        (frame) => {
          const copy = frame.buffer.slice(frame.byteOffset, frame.byteOffset + frame.byteLength);
          later(() => handlers.message(copy));
        },
        (code) => later(() => handlers.close(code)),
        LOCAL_ACCOUNT,
      );
      handlers.open();
    }, lagMs);
    return {
      send: (frame) => {
        const target = connection;
        if (!live || !target) return;
        setTimeout(() => target.receive(frame), lagMs);
      },
      close: () => {
        if (!live) return;
        live = false;
        clearTimeout(opening);
        connection?.close();
      },
    };
  };

  /** Controls for scripts/smoke.mjs, as plain functions on plain data. */
  const control = {
    serverTick: () => Number(server.serverTick),
    /** 'waiting', 'biting', the name of a fight stage, or null to let the script run. */
    holdAt: (point: string | null) => void (server.fishing.holdAt = point),
    rejectNextCast: (reason: CastRejected_Reason) => void (server.fishing.rejectNextCast = reason),
    ignoreCasts: (ignore: boolean) => void (server.fishing.ignoreCasts = ignore),
    setWaitTicks: (ticks: number) => void (server.fishing.script.waitTicks = ticks),
    resetScript: () => {
      server.fishing.script = demoScript();
      server.fishing.biteHoldS = null;
    },
    /** Replaces the scripted bite (plain data, FakeBite), for pictures of a bite of another kind (a snakehead's plunge). */
    setBite: (bite: FakeBite) => void (server.fishing.script.bite = { ...bite, keys: bite.keys.map((key) => ({ ...key })) }),
    /** With holdAt('biting'): hold the bite this many seconds after its start; null holds it in the middle of the window. */
    setBiteHoldS: (seconds: number | null) => void (server.fishing.biteHoldS = seconds),
    /** Ends the fight at the next tick. outcome: 'landed' | 'line_break' | 'hook_lost'; cause: 'overload' | 'worn' | 'spool'. */
    endFight: (outcome: 'landed' | 'line_break' | 'hook_lost', cause: 'overload' | 'worn' | 'spool' = 'overload', speciesId = 'common_carp', weightG = 2350) => {
      server.fishing.forceEnd = {
        outcome: { landed: FishingResult_Outcome.LANDED, line_break: FishingResult_Outcome.LINE_BREAK, hook_lost: FishingResult_Outcome.HOOK_LOST }[outcome],
        breakCause: { overload: FishingResult_BreakCause.OVERLOAD, worn: FishingResult_BreakCause.WORN, spool: FishingResult_BreakCause.SPOOL }[cause],
        speciesId,
        weightG,
      };
    },
    stages: () => server.fishing.script.stages.map((stage) => stage.name),
    received: () => server.fishingReceived.map((message) => ({ ...message })),
    phaseOf: (playerId: number) => server.fishingPhaseOf(playerId),
    stateOf: (playerId: number) => server.stateOf(playerId) ?? null,
    muteSnapshots: (mute: boolean) => void (server.muteSnapshots = mute),
    /**
     * Sends a surface sign at the next tick, to whoever is within view of it.
     * kind: 'dimples' | 'bubbles' | 'swirl'; intensity 0.6 is normal, 1 a startled fish.
     */
    emitSign: (kind: 'dimples' | 'bubbles' | 'swirl', x: number, z: number, intensity = 0.6) => void server.signs.pending.push({ x, z, kind: kinds[kind], intensity }),
    /** Sends a sign with exactly these fields, including ones no sane server would send. */
    emitRawSign: (kind: number, x: number, z: number, intensity: number) => void server.signs.pending.push({ x, z, kind, intensity }),
    setAmbientSignSeconds: (seconds: number) => void (server.signs.ambientEveryTicks = Math.round(seconds * tickRateHz)),
    signStats: () => ({ delivered: server.signs.delivered, withheld: server.signs.withheld }),
    /** No fish seen coming: the bite starts right after the wait, as before Phase 3. */
    setApproach: (on: boolean) => void (server.fishing.script.approach = on ? demoScript().approach : null),
    /** The page's account logs out: its connection is closed with 4005. */
    logout: () => server.logout(LOCAL_ACCOUNT.userId),
    /** Where the server holds the page's seat, or null. */
    seat: () => server.seatOf(LOCAL_ACCOUNT.userId),
    /** Close codes the server sent, in order. */
    closeCodes: () => [...server.closeCodes],
    /** Starts the day at this share of it, now; everyone gets the new WorldClock at the next tick. */
    setDayFrac: (dayFrac: number) => server.setDayFrac(dayFrac),
    /** Where the server's day is now, 0..1. */
    dayFrac: () => server.dayFrac(),
    /** Changes the weather now: 'clear' | 'overcast' | 'rain', rain intensity 0..1, blended over `blendS` seconds. */
    setWeather: (kind: 'clear' | 'overcast' | 'rain', intensity = 0.7, blendS = 0) => server.setWeather(WEATHER_KINDS[kind], intensity, Math.round(blendS * tickRateHz)),
    /** The page account's journal as the fake keeps it. */
    journal: () => server.journalOf(LOCAL_ACCOUNT.userId).view(),
  };

  /** The journal panel's source on the fake server: what /me/journal and /me/catches would answer for the page's account. */
  const journal: JournalSource = {
    journal: async () => ({ ok: true, value: server.journalOf(LOCAL_ACCOUNT.userId).view() }),
    catches: async () => ({ ok: true, value: server.journalOf(LOCAL_ACCOUNT.userId).recent() }),
  };

  return {
    transport,
    journal,
    control,
    dispose: () => {
      clearInterval(timer);
      for (const bot of bots) bot.dispose();
    },
  };
}
