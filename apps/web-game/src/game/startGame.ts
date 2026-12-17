import { Frustum } from '@babylonjs/core/Maths/math.frustum';
import { Vector3 } from '@babylonjs/core/Maths/math.vector';
import type { AbstractMesh } from '@babylonjs/core/Meshes/abstractMesh';
import { gameClientConfig } from '../net/config';
import { GameClient, type KnownPlayer, type NetView, type SelfUpdate } from '../net/gameClient';
import { Reconnector, type AuthCheck, type ReconnectStatus } from '../net/reconnect';
import { sessionTiming } from '../net/sessionTiming';
import { gameSocketUrl, webSocketTransport, type TransportFactory } from '../net/transport';
import { Ambience, ambienceMix, createAmbienceMix } from './audio/ambience';
import { audioFrameFrom, createAudioFrame } from './audio/audioParams';
import { FishingAudio } from './audio/fishingAudio';
import { BellAudio } from './audio/bellAudio';
import { wantsBottomWait } from './camera/bottomWait';
import { ThirdPersonCamera } from './camera/thirdPersonCamera';
import type { ViewMode } from './camera/firstPerson';
import { listenViewToggle } from './camera/viewToggle';
import { createDebugReadout, type DebugTargets } from './debugReadout';
import { engineConfig } from './engine/config';
import { createFpsReadout, type TextTarget } from './engine/fpsReadout';
import { GameEngine, type RendererInfo } from './engine/GameEngine';
import { createFishingHud, type FishingHudTargets } from './fishing/fishingHud';
import { FishingInput } from './fishing/fishingInput';
import { FishingScene } from './fishing/fishingScene';
import { FishingSession } from './fishing/fishingSession';
import { collectJournalSounds, PersonalNews, type JournalSound, type PersonalNotice } from './journal/personalNews';
import { loadDefaultGear } from './fishing/gear';
import { Keyboard } from './player/keyboard';
import { playerConfig } from './player/playerConfig';
import { PlayerSimulation } from './player/playerSimulation';
import { PlayerView } from './player/playerView';
import { DEFAULT_QUALITY, type QualityLevel } from './quality';
import type { NoticeBoard } from './remote/remoteActivity';
import { RemotePlayers } from './remote/remotePlayers';
import { signSound, type SignSound } from './signs/signAudio';
import { signLook } from './signs/signField';
import { SignIntake, signIntakeConfig, type AcceptedSign } from './signs/signIntake';
import { SurfaceSigns } from './signs/surfaceSigns';
import { lakeAngleDeg } from './world/placement';
import { arcContains } from '@ufj/game-data/validate';
import { LakeScene, type WorldStatus } from './world/lakeScene';
import { NOON_FRAC, PERIODS } from './world/sky/skyLighting';
import { SkyClock } from './world/sky/skyClock';
import { periodAt, weatherMix, type WeatherId, type WeatherMix } from './world/sky/worldTime';
import { groundHeight, WATER_LEVEL } from './world/terrain';
import { DEFAULT_ZONE_ID, loadZone } from './world/zone';
import { isLakeWorld } from '@ufj/game-data/geometry';
import { FishingPhase } from '@ufj/game-protocol';

/** Height of the mannequin, for the diagnostics rectangle only. */
const CHARACTER_HEIGHT_M = 1.75;

/** Shown in the FPS readout once the game has stopped. */
export const FPS_STOPPED_TEXT = '–';

/** The connection as the UI sees it. */
export interface GameNet {
  /** Compatible with React's useSyncExternalStore. */
  subscribe(listener: () => void): () => void;
  getView(): NetView;
  /** Automatic reconnection: what it is doing, for the banner. */
  readonly reconnect: Readable<ReconnectStatus>;
  /** Opens a new connection after a rejection or a disconnect, without taking a seat that is being played. */
  retry(): void;
  /** Takes the account's seat over from another tab or device. */
  playHere(): void;
}

/** A value the UI can follow with React's useSyncExternalStore. */
export interface Readable<T> {
  subscribe(listener: () => void): () => void;
  get(): T;
}

function createStore<T>(initial: T): Readable<T> & { set(value: T): void; clear(): void } {
  let current = initial;
  const listeners = new Set<() => void>();
  return {
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    get: () => current,
    set: (value) => {
      if (Object.is(value, current)) return;
      current = value;
      for (const listener of [...listeners]) listener();
    },
    clear: () => listeners.clear(),
  };
}

/** Read-only view of the running game for diagnostics (scripts/smoke.mjs). */
export interface GameDebug {
  net(): NetView;
  /** The newest authoritative state of the local player. */
  serverSelf(): SelfUpdate | null;
  /** Where the character is drawn. */
  rendered(): { hasPosition: boolean; x: number; y: number; z: number };
  pendingInputs(): number;
  corrections(): { count: number; lastM: number };
  players(): KnownPlayer[];
  /** Other players as drawn. */
  remotes(): ReturnType<RemotePlayers['debug']>;
  /** Counters since the join that explain how far the player got and why. */
  movement(): {
    tickRateHz: number;
    inputsSent: number;
    movingInputsSent: number;
    /** Moving inputs no longer waiting for the server: applied, or discarded by it. */
    movingInputsAcked: number;
    ackedSeq: number;
    /** Lower bound, from last_input_seq advancing faster than the server ticks. */
    inputsDiscardedByServer: number;
    /** Ticks without an input because the unacknowledged-input buffer was full. */
    stalledTicks: number;
    /** Clock time the loop did not simulate because frames were longer than the frame clamp. */
    truncatedSeconds: number;
  };
  /** What the client believes and draws about fishing, as plain data. */
  fishing(): {
    connected: boolean;
    status: string;
    phase: number;
    charging: boolean;
    castPower: number;
    movementLocked: boolean;
    lockedTicks: number;
    sent: { cast: number; strike: number; reel: number; retrieve: number };
    float: { x: number; z: number; dy: number; dx: number; tilt: number };
    fight: {
      fishX: number;
      fishZ: number;
      tensionN: number;
      breakN: number;
      strain: number;
      dragN: number;
      lineOutM: number;
      slipSpeedMs: number;
      reelSpeedMs: number;
      reeling: boolean;
      wearing: boolean;
      exhausted: boolean;
      thrashing: boolean;
    };
    /** Tick of the newest fishing state the client holds, and its phase_ticks. */
    serverTick: number;
    phaseTicks: number;
    /** Where the character is drawn and the way it faces. */
    player: { x: number; z: number; facing: number };
    result: { outcome: number; speciesId: string; weightG: number; breakCause: number } | null;
    noticeKind: string | null;
    drawn: ReturnType<FishingScene['debug']>;
    audio: { started: boolean; muted: boolean };
    /** Bottom fishing (Phase 6): the selection, the drawn method, the tip, the bell and the camera framing. */
    bottom: {
      selected: string;
      choosable: boolean;
      method: string;
      tipDy: number;
      bellRung: { light: number; heavy: number; clunk: number };
      bellPlayed: { light: number; heavy: number; clunk: number };
      /** Strokes rung but not played: later than staleS when the frame came, or over maxPerDrain. */
      bellDropped: number;
      waitView: { active: boolean; taken: boolean; blend: number; returning: boolean };
    };
  };
  /** Surface signs: what arrived, what was ignored and why, and what is on the water now. */
  signs(): { counts: SignIntake['counts']; queued: number; active: number; activeByShape: number[] };
  /**
   * For taking pictures of signs: stops their clock (`paused`), then `advanceSeconds`
   * moves every sign on the water forward by exactly that much. Diagnostics only.
   */
  signClock(paused: boolean, advanceSeconds?: number): void;
  /** Reed clumps as placed: how many, how many lie in each reed arc of the zone, and how many in none. */
  reeds(): { count: number; drawn: number; outsideArcs: number; perArc: Array<{ id: string; fromDeg: number; toDeg: number; count: number }>; nearest: { x: number; z: number; distanceM: number; arcId: string | null } | null };
  /** Where a point of the world is on the canvas (CSS pixels), through the third-person camera. */
  project(x: number, y: number, z: number): { x: number; y: number };
  /** Direction the third-person camera looks on the ground plane. */
  cameraYaw(): number;
  /**
   * The main camera's view (V switches it) and, for the own character, what that camera would
   * draw this frame: enabled, visible, sharing a layer with the camera and inside its frustum.
   */
  cameraView(): {
    mode: ViewMode;
    pitch: number;
    /** Vertical field of view of the main camera, radians. */
    fov: number;
    /** First person: the pitch shown this frame (the fight framing included), radians, positive looks down. */
    shownPitch: number;
    nearM: number;
    layerMask: number;
    bodyMeshes: number;
    bodyDrawn: number;
    rodHandDrawn: number;
    rodDrawn: boolean;
    rodTipInView: boolean;
    rodGripInView: boolean;
    bodyCastsShadow: boolean;
  };
  /** Frames the game loop has run. */
  frames(): number;
  /** The float as drawn this frame, cheaply: [phase, dy, dx, tilt]. For sampling every frame. */
  floatSample(): [number, number, number, number];
  /** True once lighting, sky, ground textures and props have finished loading (or failed). */
  assetsSettled(): boolean;
  /**
   * Time of day and weather as drawn: the share of the day, its period, the weather mix, how many
   * clock and weather frames came from the server, and the sky probe and light as numbers.
   */
  sky(): Record<string, unknown>;
  /**
   * For pictures (scripts/contrast-shots.mjs): draws this time of day and weather instead of the
   * server's (null gives it back), and with `paused` stops the water's own clocks (ripple drift,
   * rain rings). `share` (0..1, default 1) draws that weather blended from a clear sky, as halfway through
   * a weather change (light cloud: overcast at 0.5). Diagnostics only; nothing is sent to the server.
   */
  skyClock(options: { paused?: boolean; dayFrac?: number | null; weather?: WeatherId | null; rain?: number; share?: number; holdProbes?: boolean }): void;
  /** True while no sky probe is being made (with skyClock holdProbes, none will start): the environment stays as it is. */
  skyIdle(): boolean;
  /** Switches the sun's shadows or the post-processing pipeline off and on, to find what differs between two renders of one moment. */
  debugEffects(settings: { shadows?: boolean; pipeline?: boolean }): void;
  /** True when every mesh of the character is ready to draw with its (PBR) material. */
  characterReady(): boolean;
  /** The next sky probe fails, to check that the flat environment replaces it and PBR still draws. */
  failNextSkyProbe(): void;
  /** Hides or shows the character, so a screenshot comparison can prove it is drawn. */
  setCharacterVisible(visible: boolean): void;
  /** Canvas rectangle (CSS pixels) that the character covers, from feet to hat. */
  characterRect(): { left: number; top: number; right: number; bottom: number };
}

export interface GameHandle {
  readonly info: RendererInfo;
  readonly net: GameNet;
  /** Whether the scene can be drawn yet, and which downloads failed. Changes a handful of times, never per frame. */
  readonly world: Readable<WorldStatus>;
  /** Becomes true, once, when the player has both moved and turned or zoomed the camera. */
  readonly controlsUsed: Readable<boolean>;
  readonly debug: GameDebug;
  /** Fishing actions the UI offers as buttons. */
  readonly fishing: { retrieve(): void; toggleMethod(): void };
  /** Lake-wide lines about fish other players landed. Changes on events only. */
  readonly notices: NoticeBoard;
  /** Moves when the local player lands a fish or gets new CatchNews, so the journal can fetch again. */
  readonly journalChanges: Readable<number>;
  /** The zone this game opened (game-data id); the server's Welcome must name the same one. */
  readonly zoneId: string;
  /**
   * Leaves the session for good (LeaveSession, then the socket closes) and stops reconnecting,
   * before the page goes to another zone. The scene keeps drawing until dispose().
   */
  leaveSession(): void;
  /** Lines only the local player sees: new personal best, journal stamps. Changes on events only. */
  readonly personalNotices: Readable<readonly PersonalNotice[]>;
  setQuality(level: QualityLevel): void;
  /** Call from the click that toggles it: unmuting may start the audio. */
  setMuted(muted: boolean): void;
  /** Stops the game and releases everything it created, including its canvas and its connection. */
  dispose(): void;
}

export interface GameOptions {
  /** The zone to open (zones.json id); DEFAULT_ZONE_ID when absent. */
  zoneId?: string;
  /** DOM node that receives the FPS number, written directly every refresh window. */
  fpsTarget?: TextTarget | null;
  /** DOM nodes of the movement debug readout. */
  debugTargets?: DebugTargets;
  quality?: QualityLevel;
  /** DOM nodes of the fishing HUD, written directly every frame. */
  fishingHud?: FishingHudTargets;
  /** Start with the sound off. */
  muted?: boolean;
  /**
   * Asked after a failed WebSocket handshake to tell "logged out" from "server down".
   * Null or absent where there are no accounts (the development fake server).
   */
  authCheck?: AuthCheck | null;
  /** The account turned out to be logged out (close code 4005, or /auth/me said 401). */
  onLoggedOut?: () => void;
  /** Connection to the server; defaults to a WebSocket to /ws on the page's origin. */
  transport?: TransportFactory;
  /**
   * Bait id sent with every CastRequest (the Phase 6 bait probe, `?bait=` of the development build,
   * src/app/devBait.ts). Empty or absent: the zone's default bait.
   */
  baitId?: string;
  /**
   * Called once if the game hits an unrecoverable error while running. The game
   * has stopped rendering by then; the caller should tell the player and may dispose().
   */
  onFatal?: (error: Error) => void;
}

const liveGames = new Set<GameHandle>();

/** Games that were started and not yet disposed. For diagnostics only. */
export function liveGameList(): readonly GameHandle[] {
  return [...liveGames];
}

/**
 * Composition root of the game layer. Creates its own canvas inside `host`, so
 * every start gets a fresh WebGL context and dispose() leaves nothing behind.
 *
 * Downloads and the connection to the server start one task later, not here. React
 * StrictMode mounts, unmounts and mounts again in one task; the game that is thrown
 * away must not open a socket or start loading textures.
 *
 * @throws if WebGL2 is unavailable or the scene cannot be built. Nothing is left
 *         allocated or attached to `host` in that case.
 */
export function startGame(host: HTMLElement, options: GameOptions = {}): GameHandle {
  const canvas = document.createElement('canvas');
  canvas.className = 'game-canvas';
  host.appendChild(canvas);

  // Undo steps, newest last. Run in reverse on failure and on dispose.
  const cleanup: Array<() => void> = [() => canvas.remove()];
  const release = () => {
    while (cleanup.length > 0) {
      try {
        cleanup.pop()?.();
      } catch (error) {
        // One failing step must not keep the rest allocated.
        console.error('[startGame] cleanup step failed:', error);
      }
    }
  };

  try {
    // Set once the connection exists; a fatal error can only happen after start().
    let stopNetworking: () => void = () => {};
    // Set once fishing exists: a stopped game must not keep reeling sounds, the inset or the gauge.
    let stopFishing: () => void = () => {};
    const engine = new GameEngine(canvas, {
      onFatal: (error) => {
        // Nothing is rendering any more; a frozen number would claim otherwise.
        if (options.fpsTarget) options.fpsTarget.textContent = FPS_STOPPED_TEXT;
        // A stopped game must not keep its place in the session: leave, which also stops the pings.
        stopNetworking();
        stopFishing();
        options.onFatal?.(error);
      },
    });
    cleanup.push(() => engine.dispose());

    const zone = loadZone(options.zoneId ?? DEFAULT_ZONE_ID);
    const heightAt = (x: number, z: number) => groundHeight(zone.world, x, z);
    const surfaceAt = (x: number, z: number) => Math.max(heightAt(x, z), WATER_LEVEL);

    const lake = new LakeScene(engine.scene, zone.world, options.quality ?? DEFAULT_QUALITY, zone.reedArcs);
    cleanup.push(() => lake.dispose());
    const world = createStore<WorldStatus>(lake.status);
    lake.onStatus = world.set;
    const controlsUsed = createStore(false);
    cleanup.push(() => {
      world.clear();
      controlsUsed.clear();
    });

    const camera = new ThirdPersonCamera(engine.scene, canvas, surfaceAt);
    cleanup.push(() => camera.dispose());

    const keyboard = new Keyboard(window);
    cleanup.push(() => keyboard.dispose());
    // V: first or third person. Presentation only; nothing is sent.
    cleanup.push(listenViewToggle(window, () => camera.toggleView()));
    const fishingInput = new FishingInput(canvas, window);
    cleanup.push(() => fishingInput.dispose());
    const gear = loadDefaultGear(zone.id);

    // The display name is the account's: the server takes it from the session cookie.
    const client = new GameClient({
      transport:
        options.transport ??
        ((handlers) => webSocketTransport(gameSocketUrl(window.location, gameClientConfig.path))(handlers)),
      zoneId: zone.id,
      joinTimeoutMs: gameClientConfig.joinTimeoutMs,
      snapshotTimeoutMs: gameClientConfig.snapshotTimeoutMs,
      pingIntervalMs: gameClientConfig.pingIntervalMs,
      housekeepingIntervalMs: gameClientConfig.housekeepingIntervalMs,
      baitId: options.baitId ?? '',
    });
    cleanup.push(() => client.dispose());
    const visibilityListeners = new Set<() => void>();
    const reconnector = new Reconnector({
      client,
      timing: sessionTiming,
      now: () => performance.now(),
      setTimeout: (callback, ms) => setTimeout(callback, ms),
      clearTimeout: (handle) => clearTimeout(handle as ReturnType<typeof setTimeout>),
      isVisible: () => document.visibilityState !== 'hidden',
      onVisibilityChange: (listener) => {
        visibilityListeners.add(listener);
        return () => visibilityListeners.delete(listener);
      },
      checkAuth: options.authCheck ?? null,
      onLoggedOut: () => options.onLoggedOut?.(),
    });
    cleanup.push(() => reconnector.dispose());
    stopNetworking = () => {
      reconnector.dispose();
      client.leave();
    };

    // The session is created before the simulation it reads from; this is filled in just below.
    let stillInputs: () => number = () => Number.POSITIVE_INFINITY;
    const session = new FishingSession({
      client,
      stillInputsAcknowledged: () => stillInputs(),
      intents: fishingInput.intents,
      gear,
      cameraYaw: () => camera.orbit.yaw,
      methods: zone.methods,
      movementKeysHeld: () => keyboard.keys.forward || keyboard.keys.back || keyboard.keys.left || keyboard.keys.right,
    });
    cleanup.push(() => session.dispose());
    const frame = session.frame;

    const sim = new PlayerSimulation({
      client,
      zone,
      stepSeconds: engineConfig.fixedStepSeconds,
      keys: keyboard.keys,
      cameraYaw: () => camera.orbit.yaw,
      onSpawn: (info) => camera.snapBehind(info.self.yaw),
      fishing: session,
    });
    cleanup.push(() => sim.dispose());
    stillInputs = () => sim.stillInputsAcknowledged;

    // Before the first join there is no authoritative position. The character is
    // shown at a spawn point so the scene is not empty; it cannot be moved.
    const preview = zone.world.spawnPoints[0] ?? { x: 0, z: 0, yaw: 0 };
    const view = new PlayerView(engine.scene, { rendered: sim.rendered, groundHeight: heightAt, preview });
    cleanup.push(() => view.dispose());
    lake.addCharacter(view.mannequin.meshes);
    camera.snapBehind(preview.yaw);

    const fishingScene = new FishingScene({
      scene: engine.scene,
      mainCamera: camera.camera,
      frame,
      gear,
      mannequin: view.mannequin,
      player: view,
      groundHeight: heightAt,
      waterLevel: WATER_LEVEL,
      quality: options.quality ?? DEFAULT_QUALITY,
    });
    cleanup.push(() => fishingScene.dispose());
    lake.addCharacter(fishingScene.casters);
    lake.attachCameras([camera.camera, fishingScene.zoomCamera]);

    const remotes = new RemotePlayers({
      scene: engine.scene,
      client,
      gear,
      groundHeight: heightAt,
      waterLevel: WATER_LEVEL,
    });
    cleanup.push(() => remotes.dispose());
    const journalChanges = createStore(0);
    cleanup.push(() => journalChanges.clear());
    const personalNews = new PersonalNews();
    cleanup.push(() => personalNews.dispose());
    const journalSounds: JournalSound[] = [];

    // Surface signs: transient decoration from the server. Nothing is kept, nothing is sent back.
    const signIntake = new SignIntake(zone.world, signIntakeConfig);
    const onVisibility = () => {
      const hidden = document.visibilityState === 'hidden';
      // A hidden tab draws nothing; signs kept from then would burst out where the fish no longer are.
      signIntake.setHidden(hidden);
      // A hidden tab lets go of the reel at once (design section 7, decision f).
      session.setHidden(hidden);
      for (const listener of [...visibilityListeners]) listener();
    };
    onVisibility();
    document.addEventListener('visibilitychange', onVisibility);
    cleanup.push(() => document.removeEventListener('visibilitychange', onVisibility));
    // Joining or leaving a session starts a new count of server ticks (a restarted server begins at 1).
    let signsJoined = false;
    cleanup.push(
      client.subscribe(() => {
        const joined = client.getView().state.kind === 'joined';
        if (joined !== signsJoined) signIntake.clear();
        signsJoined = joined;
      }),
    );
    const surfaceSigns = new SurfaceSigns(engine.scene, WATER_LEVEL, options.quality ?? DEFAULT_QUALITY);
    cleanup.push(() => surfaceSigns.dispose());
    client.onSurfaceSign = (sign) => signIntake.push(sign);
    cleanup.push(() => {
      client.onSurfaceSign = null;
    });
    const sound: SignSound = { gain: 0, pan: 0 };
    let signsPaused = false;

    const audio = new FishingAudio({ gestures: window, muted: options.muted ?? false });
    cleanup.push(() => audio.dispose());
    // Birds, cicadas, frogs, crickets, rain, wind: through the same context and master gain.
    const ambience = new Ambience(() => audio.output);
    cleanup.push(() => ambience.dispose());
    const ambienceNow = createAmbienceMix();
    // The own bite bell (bottom fishing); other players' bells stay silent.
    const bellAudio = new BellAudio(() => audio.output, ambience);
    cleanup.push(() => bellAudio.dispose());
    // Time of day and weather: the server's, unless a diagnostics override is set.
    const skyClock = new SkyClock(NOON_FRAC);
    const skyOverride: { dayFrac: number | null; weather: WeatherMix | null } = { dayFrac: null, weather: null };
    let drawnDayFrac = NOON_FRAC;
    const audioFrame = createAudioFrame();
    const hud = createFishingHud(options.fishingHud ?? {}, frame, gear, fishingScene);
    cleanup.push(() => hud.clear());
    const showSign = (sign: AcceptedSign) => {
      surfaceSigns.spawn(sign);
      const at = view.position;
      // G1 as the server counts it: the own float on the water at the sign's tick (not while it flies,
      // still on the tick the cast ended, through the fight) widens what is heard.
      const float = frame.connected ? session.view.ownFloatAt(sign.tick) : null;
      const ownFloatM = float ? Math.hypot(float.x - at.x, float.z - at.z) : null;
      signSound(sign.kind, sign.intensity, sign.x - at.x, sign.z - at.z, camera.orbit.yaw, ownFloatM, sound);
      audio.playSign(sign.kind, sound.gain, sound.pan, sign.intensity >= signLook.violentFrom);
    };
    stopFishing = () => {
      signIntake.stop();
      surfaceSigns.clear();
      session.stop();
      fishingScene.reset();
      ambience.dispose();
      bellAudio.dispose();
      audio.dispose();
      hud.clear();
    };

    let hasMoved = false;
    // Order within a frame: fishing input and state, movement (which fishing may lock),
    // then everything that draws or sounds from them.
    engine.loop.register(session);
    engine.loop.register(sim);
    engine.loop.register({
      frameUpdate(frameSeconds) {
        view.update(frameSeconds);
        const at = view.position;
        fishingScene.update(frameSeconds);
        // In a fight the left button reels and the wheel is the drag knob; the camera frames the fish.
        const fighting = frame.status === 'fishing' && frame.phase === FishingPhase.FIGHTING;
        camera.leftDragOrbits = !fighting;
        camera.wheelZooms = !fighting;
        const rig = fishingScene.rig;
        if (fighting) camera.setFight(frame.fishX, frame.fishZ, frame.strain, rig);
        else camera.clearFight();
        // The rod rests on the bottom: the camera frames it side-on until the player turns away.
        if (wantsBottomWait(frame) && rig.resting) camera.setBottomWait(view.facing, rig.restHand.x, rig.restHand.z, rig.tipAtRest.x, rig.tipAtRest.z);
        else camera.clearBottomWait();
        camera.update(frameSeconds, at.x, at.y, at.z, view.facing);
        // The sky follows the server's clock and weather on the drawing clock; held while there is no tick of the current room.
        skyClock.update(client.world, session.serverTickNow(), NOON_FRAC);
        drawnDayFrac = skyOverride.dayFrac ?? skyClock.dayFrac;
        lake.setTimeOfDay(drawnDayFrac);
        lake.setWeather(skyOverride.weather ?? skyClock.weather);
        lake.skyProbesHeld = !skyClock.settled && skyOverride.dayFrac === null;
        lake.update(frameSeconds, at.x, at.z, at.y);
        const sky = lake.skyLook;
        fishingScene.setLight(sky);
        remotes.setLight(sky);
        // Signs that arrived without a session are not shown: there is no water to read offline.
        if (!frame.connected) signIntake.clear();
        else signIntake.noteServerTick(session.view.newestSnapshotTick, frame.tickSeconds);
        signIntake.drain(showSign);
        surfaceSigns.update(signsPaused ? 0 : frameSeconds);
        remotes.frameUpdate(frameSeconds);
        // Journal: the trophy sound for the own fish whose class the server highlighted, then the
        // news of the journal (personal best, stamps). The class is the server's (weight_class).
        const journalMoved = collectJournalSounds(frame.cues, session.view.result, frame.news, personalNews, journalSounds);
        if (journalMoved) journalChanges.set(journalChanges.get() + 1);
        personalNews.update(frameSeconds);
        audio.play(frame.cues);
        bellAudio.play(frame.bells);
        audio.playJournal(journalSounds);
        audio.update(frameSeconds, audioFrameFrom(frame, audioFrame));
        ambience.update(frameSeconds, ambienceMix(sky.periods, sky.weather, ambienceNow));
        if (!controlsUsed.get()) {
          const keys = keyboard.keys;
          if (keys.forward || keys.back || keys.left || keys.right) hasMoved = true;
          if (hasMoved && camera.hasLooked) controlsUsed.set(true);
        }
      },
    });
    engine.loop.register(hud);
    if (options.fpsTarget) {
      engine.loop.register(createFpsReadout(options.fpsTarget, engineConfig.fpsWindowSeconds, engineConfig.maxFrameSeconds));
    }
    if (options.debugTargets) {
      engine.loop.register(createDebugReadout(options.debugTargets, sim, playerConfig.debugRefreshSeconds, () => camera.mode));
    }
    engine.start();

    const deferred = setTimeout(() => {
      lake.loadAssets();
      reconnector.start();
    }, 0);
    cleanup.push(() => clearTimeout(deferred));

    const handle: GameHandle = {
      info: engine.info,
      net: {
        subscribe: client.subscribe,
        getView: client.getView,
        reconnect: { subscribe: reconnector.subscribe, get: reconnector.get },
        retry: () => reconnector.retry(),
        playHere: () => reconnector.playHere(),
      },
      notices: remotes.activity,
      journalChanges,
      zoneId: zone.id,
      leaveSession: () => stopNetworking(),
      personalNotices: personalNews,
      world,
      controlsUsed,
      debug: {
        net: client.getView,
        serverSelf: () => client.serverSelf,
        rendered: () => ({ hasPosition: sim.rendered.hasPosition, ...view.position }),
        pendingInputs: () => sim.pendingInputs,
        corrections: () => ({ count: sim.correctionCount, lastM: sim.lastCorrectionM }),
        players: () => [...client.players.values()],
        remotes: () => remotes.debug(),
        movement: () => {
          const state = client.getView().state;
          return {
            tickRateHz: state.kind === 'joined' ? state.tickRateHz : 0,
            inputsSent: sim.inputsSent,
            movingInputsSent: sim.movingInputsSent,
            movingInputsAcked: sim.movingInputsAcked,
            ackedSeq: sim.ackedSeq,
            inputsDiscardedByServer: client.inputsDiscardedByServer,
            stalledTicks: sim.stalledTicks,
            truncatedSeconds: engine.loop.truncatedSeconds,
          };
        },
        fishing: () => ({
          connected: frame.connected,
          status: frame.status,
          phase: frame.phase,
          charging: frame.charging,
          castPower: frame.castPower,
          movementLocked: session.movementLocked,
          lockedTicks: sim.lockedTicks,
          sent: { ...session.sent },
          floatCues: { ...session.floatCueCounts },
          float: { x: frame.floatX, z: frame.floatZ, ...frame.floatPose },
          fight: {
            fishX: frame.fishX,
            fishZ: frame.fishZ,
            tensionN: frame.tensionN,
            breakN: frame.breakN,
            strain: frame.strain,
            dragN: frame.dragN,
            lineOutM: frame.lineOutM,
            slipSpeedMs: frame.slipSpeedMs,
            reelSpeedMs: frame.reelSpeedMs,
            reeling: frame.reeling,
            wearing: frame.wearing,
            exhausted: frame.exhausted,
            thrashing: frame.thrashing,
          },
          result: session.view.result
            ? {
                outcome: session.view.result.outcome,
                speciesId: session.view.result.speciesId,
                missedSpeciesId: session.view.result.missedSpeciesId,
                weightG: session.view.result.weightG,
                breakCause: session.view.result.breakCause,
              }
            : null,
          serverTick: session.view.currentTick,
          phaseTicks: session.view.current?.phaseTicks ?? 0,
          player: { x: view.position.x, z: view.position.z, facing: view.facing },
          noticeKind: session.view.notice?.kind ?? null,
          drawn: fishingScene.debug(),
          audio: { started: audio.started, muted: audio.muted },
          bottom: {
            selected: session.selectedMethod,
            choosable: session.methodChoosable,
            method: frame.method,
            tipDy: frame.tipDy,
            bellRung: { ...session.bell.counts },
            bellPlayed: { ...bellAudio.played },
            bellDropped: session.bell.dropped,
            waitView: camera.bottomWait,
          },
        }),
        signs: () => ({
          counts: { ...signIntake.counts },
          queued: signIntake.queued,
          active: surfaceSigns.field.activeCount,
          activeByShape: [0, 1, 2, 3, 4].map((type) => surfaceSigns.field.activeOf(type as 0 | 1 | 2 | 3 | 4)),
        }),
        signClock: (paused, advanceSeconds = 0) => {
          signsPaused = paused;
          if (advanceSeconds > 0) surfaceSigns.update(advanceSeconds);
        },
        reeds: () => {
          const placed = lake.reedPlacements;
          const lakeWorld = isLakeWorld(zone.world) ? zone.world : null;
          // A channel has no reed arcs and no reeds.
          const arcOf = (reed: { x: number; z: number }) => (lakeWorld ? (zone.reedArcs.find((arc) => arcContains(arc, lakeAngleDeg(lakeWorld, reed.x, reed.z))) ?? null) : null);
          const at = view.position;
          let nearest: { x: number; z: number; distanceM: number; arcId: string | null } | null = null;
          for (const reed of placed) {
            const distanceM = Math.hypot(reed.x - at.x, reed.z - at.z);
            if (!nearest || distanceM < nearest.distanceM) nearest = { x: reed.x, z: reed.z, distanceM, arcId: arcOf(reed)?.id ?? null };
          }
          return {
            count: placed.length,
            drawn: lake.reedsDrawn,
            outsideArcs: placed.filter((reed) => arcOf(reed) === null).length,
            perArc: zone.reedArcs.map((arc) => ({ id: arc.id, fromDeg: arc.fromDeg, toDeg: arc.toDeg, count: placed.filter((reed) => arcOf(reed) === arc).length })),
            nearest,
          };
        },
        project: (x, y, z) => camera.projectToCanvas(x, y, z),
        cameraYaw: () => camera.orbit.yaw,
        cameraView: () => {
          const main = camera.camera;
          const shown = (mesh: AbstractMesh) => mesh.isEnabled() && mesh.isVisible && (mesh.layerMask & main.layerMask) !== 0;
          const drawn = (mesh: AbstractMesh) => shown(mesh) && main.isInFrustum(mesh);
          const rodHand = new Set<AbstractMesh>(view.mannequin.rodHandMeshes);
          const body = view.mannequin.meshes.filter((mesh) => !rodHand.has(mesh));
          // The rod is always selected (its bounds are not refreshed), so points from the hand to the tip
          // are tested against the frustum instead (a straight line: the bend is ignored).
          const rod = fishingScene.casters[0];
          const planes = Frustum.GetPlanes(main.getViewMatrix().multiply(main.getProjectionMatrix()));
          const grip = { x: 0, y: 0, z: 0 };
          view.mannequin.gripPosition(grip);
          const tip = fishingScene.rig.tip;
          const along = (u: number) => new Vector3(grip.x + (tip.x - grip.x) * u, grip.y + (tip.y - grip.y) * u, grip.z + (tip.z - grip.z) * u);
          const tipInView = Frustum.IsPointInFrustum(along(1), planes);
          const gripInView = Frustum.IsPointInFrustum(along(0), planes);
          const rodInView = [0, 0.125, 0.25, 0.375, 0.5, 0.625, 0.75, 0.875, 1].some((u) => Frustum.IsPointInFrustum(along(u), planes));
          return {
            mode: camera.mode,
            pitch: camera.mode === 'first' ? camera.firstPersonPitch : camera.orbit.pitch,
            fov: main.fov,
            shownPitch: camera.shownFirstPersonPitch,
            nearM: main.minZ,
            layerMask: main.layerMask,
            bodyMeshes: body.length,
            bodyDrawn: body.filter(drawn).length,
            rodHandDrawn: view.mannequin.rodHandMeshes.filter(drawn).length,
            rodDrawn: rod !== undefined && shown(rod) && rodInView,
            rodTipInView: tipInView,
            rodGripInView: gripInView,
            bodyCastsShadow: lake.castsShadow(body[0] ?? null),
          };
        },
        frames: () => engine.loop.frameCount,
        floatSample: () => [frame.phase, frame.floatPose.dy, frame.floatPose.dx, frame.floatPose.tilt],
        assetsSettled: () => lake.assetsSettled,
        sky: () => ({
          dayFrac: drawnDayFrac,
          period: periodAt(drawnDayFrac, PERIODS),
          overridden: skyOverride.dayFrac !== null || skyOverride.weather !== null,
          weather: { ...lake.skyLook.weather },
          serverWeather: client.world.weather.kind,
          hasClock: client.world.clock.hasClock,
          clockFrames: client.world.clockFrames,
          weatherFrames: client.world.weatherFrames,
          ambience: { ...ambienceNow, playing: ambience.playing },
          ...lake.skyDebug(),
        }),
        skyClock: (settings) => {
          if (settings.paused !== undefined) lake.clockPaused = settings.paused;
          if (settings.holdProbes !== undefined) lake.skyProbesPaused = settings.holdProbes;
          if (settings.dayFrac !== undefined) skyOverride.dayFrac = settings.dayFrac === null || !Number.isFinite(settings.dayFrac) ? null : settings.dayFrac;
          if (settings.weather !== undefined) {
            if (settings.weather === null) skyOverride.weather = null;
            else {
              const rain = settings.weather === 'rain' ? Math.min(1, Math.max(0, settings.rain ?? 0.7)) : 0;
              const share = Number.isFinite(settings.share) ? Math.min(1, Math.max(0, settings.share as number)) : 1;
              skyOverride.weather = weatherMix({ kind: settings.weather, intensity: rain, sinceTick: 0, blendTicks: 1000, fromKind: share < 1 ? 'clear' : settings.weather, fromIntensity: 0 }, share * 1000);
            }
          }
        },
        failNextSkyProbe: () => lake.failNextSkyProbe(),
        skyIdle: () => lake.skyIdle,
        debugEffects: (settings) => lake.debugEffects(settings),
        characterReady: () => view.mannequin.meshes.every((mesh) => mesh.material !== null && mesh.material.isReady(mesh)),
        setCharacterVisible: (visible) => view.mannequin.root.setEnabled(visible),
        characterRect: () => {
          const at = view.position;
          const feet = camera.projectToCanvas(at.x, at.y, at.z);
          const head = camera.projectToCanvas(at.x, at.y + CHARACTER_HEIGHT_M, at.z);
          const halfWidth = Math.abs(feet.y - head.y) * 0.16;
          return { left: feet.x - halfWidth, right: feet.x + halfWidth, top: head.y, bottom: feet.y };
        },
      },
      fishing: { retrieve: () => session.requestRetrieve(), toggleMethod: () => session.requestToggleMethod() },
      setQuality: (level) => {
        lake.setQuality(level);
        fishingScene.setQuality(level);
        surfaceSigns.setQuality(level);
      },
      setMuted: (muted) => audio.setMuted(muted),
      dispose() {
        liveGames.delete(handle);
        release();
      },
    };
    liveGames.add(handle);
    return handle;
  } catch (error) {
    release();
    throw error;
  }
}
