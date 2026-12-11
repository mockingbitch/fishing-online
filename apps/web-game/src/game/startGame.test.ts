import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { TransportFactory } from '../net/transport';

interface FakeSystem {
  fixedUpdate?: (step: number) => void;
  frameUpdate?: (frameSeconds: number, alpha: number) => void;
}
interface FakeEngine {
  disposed: boolean;
  started: boolean;
  registered: number;
  systems: FakeSystem[];
}
interface FakeLake {
  status: { ready: boolean; problems: string[] };
  onStatus: ((status: { ready: boolean; problems: string[] }) => void) | null;
}

const fakes = vi.hoisted(() => ({
  engines: [] as FakeEngine[],
  log: [] as string[],
  lakes: [] as FakeLake[],
  cameras: [] as Array<{ hasLooked: boolean }>,
  constructorError: null as Error | null,
  sceneError: null as Error | null,
  cameraError: null as Error | null,
  startError: null as Error | null,
  onFatal: undefined as ((error: Error) => void) | undefined,
  gearZones: [] as Array<string | undefined>,
}));

// The real gear, with the zone each loadout was made for recorded: the zone picks the float inset
// width and the notes of a missed strike (earlyMissNote), so startGame must pass the zone it loads.
vi.mock('./fishing/gear', async (importOriginal) => {
  const actual = await importOriginal<typeof import('./fishing/gear')>();
  return {
    ...actual,
    loadDefaultGear: (zoneId?: string) => {
      fakes.gearZones.push(zoneId);
      return actual.loadDefaultGear(zoneId);
    },
  };
});

vi.mock('./engine/GameEngine', () => ({
  GameEngine: class implements FakeEngine {
    disposed = false;
    started = false;
    registered = 0;
    systems: FakeSystem[] = [];
    scene = {};
    info = { api: 'WebGL2', gpu: 'fake', babylonVersion: 'fake' };
    loop = {
      truncatedSeconds: 0,
      register: (system: FakeSystem) => {
        this.systems.push(system);
        this.registered++;
      },
    };
    constructor(_canvas: unknown, options: { onFatal?: (error: Error) => void } = {}) {
      fakes.onFatal = options.onFatal;
      if (fakes.constructorError) throw fakes.constructorError;
      fakes.engines.push(this);
    }
    start() {
      if (fakes.startError) throw fakes.startError;
      this.started = true;
    }
    dispose() {
      this.disposed = true;
      fakes.log.push('engine.dispose');
    }
  },
}));

// The Babylon-facing parts need a GPU; these record how startGame treats them.
vi.mock('./world/lakeScene', () => ({
  LakeScene: class implements FakeLake {
    assetsSettled = true;
    reedPlacements = [];
    reedsDrawn = 0;
    status = { ready: false, problems: [] as string[] };
    onStatus: FakeLake['onStatus'] = null;
    constructor() {
      if (fakes.sceneError) throw fakes.sceneError;
      fakes.log.push('lake');
      fakes.lakes.push(this);
    }
    attachCameras() {}
    addCharacter() {}
    update() {}
    clockPaused = false;
    skyLook = { night: 0, lightLevel: 1, shadowDarkness: 0.1, weather: { clear: 1, overcast: 0, rain: 0, rainAmount: 0, cover: 0 }, periods: { day: 1 }, skyLight: [1, 1, 1], illuminance: 3.8, illuminanceClear: 3.8, illuminanceWeather: 3.8, cloudRadiance: 0, keyLight: [4, 4, 4], skyRadiance: 0.06, adaptation: 1, sunElevationDeg: 60, dayFrac: 0.34 };
    setTimeOfDay(dayFrac: number) {
      this.skyLook.dayFrac = dayFrac;
    }
    setWeather() {}
    skyDebug() {
      return {};
    }
    failNextSkyProbe() {}
    setQuality(level: string) {
      fakes.log.push(`lake.setQuality:${level}`);
    }
    loadAssets() {
      fakes.log.push('lake.loadAssets');
    }
    dispose() {
      fakes.log.push('lake.dispose');
    }
  },
}));
vi.mock('./camera/thirdPersonCamera', () => ({
  ThirdPersonCamera: class {
    camera = {};
    orbit = { yaw: 0 };
    hasLooked = false;
    constructor() {
      if (fakes.cameraError) throw fakes.cameraError;
      fakes.cameras.push(this);
    }
    leftDragOrbits = true;
    wheelZooms = true;
    snapBehind() {}
    setFight() {}
    clearFight() {}
    setBottomWait() {}
    clearBottomWait() {}
    bottomWait = { active: false, taken: false, blend: 0 };
    update() {}
    dispose() {
      fakes.log.push('camera.dispose');
    }
  },
}));
vi.mock('./signs/surfaceSigns', () => ({
  SurfaceSigns: class {
    field = { activeCount: 0, activeOf: () => 0 };
    spawn() {
      fakes.log.push('signs.spawn');
    }
    update() {}
    setQuality(level: string) {
      fakes.log.push(`signs.setQuality:${level}`);
    }
    clear() {
      fakes.log.push('signs.clear');
    }
    dispose() {
      fakes.log.push('signs.dispose');
    }
  },
}));
vi.mock('./fishing/fishingScene', () => ({
  FishingScene: class {
    casters = [];
    zoomCamera = {};
    rig = { resting: false, restHand: { x: 0, y: 0, z: 0 }, tipAtRest: { x: 0, y: 0, z: 0 } };
    zoomRect = { x: 0.68, y: 0.6, w: 0.3, h: 0.34 };
    update() {}
    setLight() {}
    reset() {
      fakes.log.push('fishingScene.reset');
    }
    setQuality(level: string) {
      fakes.log.push(`fishingScene.setQuality:${level}`);
    }
    debug() {
      return {};
    }
    dispose() {
      fakes.log.push('fishingScene.dispose');
    }
  },
}));
vi.mock('./remote/remotePlayers', () => ({
  RemotePlayers: class {
    activity = { subscribe: () => () => {}, get: () => [] };
    frameUpdate() {}
    setLight() {}
    debug() {
      return [];
    }
    dispose() {
      fakes.log.push('remotes.dispose');
    }
  },
}));
vi.mock('./player/playerView', () => ({
  PlayerView: class {
    mannequin = { meshes: [] };
    facing = 0;
    position = { x: 0, y: 0, z: 0 };
    update() {}
    dispose() {
      fakes.log.push('view.dispose');
    }
  },
}));

import { FPS_STOPPED_TEXT, liveGameList, startGame } from './startGame';
import { DEFAULT_ZONE_ID } from './world/zone';

/** Minimal host and window: track attached canvases and key listeners. */
function fakeDom() {
  const attached = new Set<object>();
  const listeners = new Set<unknown>();
  const canvasListeners = new Set<unknown>();
  const documentListeners = new Set<unknown>();
  const byType = new Map<string, (event: unknown) => void>();
  const host = { appendChild: (node: object) => attached.add(node) };
  vi.stubGlobal('document', {
    visibilityState: 'visible',
    // The surface signs forget what is waiting when the tab is hidden.
    addEventListener: (_type: string, listener: unknown) => documentListeners.add(listener),
    removeEventListener: (_type: string, listener: unknown) => documentListeners.delete(listener),
    createElement: () => {
      const canvas = {
        className: '',
        remove: () => attached.delete(canvas),
        addEventListener: (_type: string, listener: unknown) => canvasListeners.add(listener),
        removeEventListener: (_type: string, listener: unknown) => canvasListeners.delete(listener),
      };
      return canvas;
    },
  });
  vi.stubGlobal('window', {
    addEventListener: (type: string, listener: (event: unknown) => void) => {
      listeners.add(listener);
      const earlier = byType.get(type);
      // Several parts listen to the same key events; the test fires all of them.
      byType.set(type, earlier ? (event) => (earlier(event), listener(event)) : listener);
    },
    removeEventListener: (_type: string, listener: unknown) => listeners.delete(listener),
  });
  const key = (type: 'keydown' | 'keyup', code: string) => byType.get(type)?.({ code, preventDefault() {} });
  return { host: host as unknown as HTMLElement, attached, listeners, canvasListeners, documentListeners, key };
}

/** A transport that only counts: how many connections were opened and closed. */
function countingTransport() {
  const counts = { opened: 0, closed: 0 };
  const transport: TransportFactory = () => {
    counts.opened++;
    return { send() {}, close: () => void counts.closed++ };
  };
  return { counts, transport };
}

beforeEach(() => {
  vi.useFakeTimers();
  fakes.engines.length = 0;
  fakes.log.length = 0;
  fakes.lakes.length = 0;
  fakes.cameras.length = 0;
  fakes.gearZones.length = 0;
  fakes.constructorError = fakes.sceneError = fakes.cameraError = fakes.startError = null;
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('startGame', () => {
  it('attaches a canvas, starts the engine and cleans everything up on dispose', () => {
    const { host, attached, listeners, canvasListeners, documentListeners } = fakeDom();
    const { counts, transport } = countingTransport();
    const game = startGame(host, { fpsTarget: { textContent: null }, debugTargets: {}, transport });
    expect(attached.size).toBe(1);
    // fishing session, movement, drawing, fishing HUD, FPS readout, debug readout
    expect(fakes.engines[0]).toMatchObject({ started: true, disposed: false, registered: 6 });
    // movement keys (3), fishing input (6), audio waiting for a gesture (one function for both gesture events), view toggle (1)
    expect(listeners.size).toBe(11);
    // fishing input: pointerdown and wheel (the camera is a stand-in here)
    expect(canvasListeners.size).toBe(2);
    // visibilitychange, for the surface signs
    expect(documentListeners.size).toBe(1);
    expect(liveGameList()).toEqual([game]);
    vi.runOnlyPendingTimers();
    expect(counts.opened).toBe(1);

    game.dispose();
    expect(attached.size).toBe(0);
    expect(listeners.size).toBe(0);
    expect(canvasListeners.size).toBe(0);
    expect(documentListeners.size).toBe(0);
    expect(counts.closed).toBe(1);
    expect(liveGameList()).toEqual([]);
    // Everything that draws is released before the engine that owns the scene.
    expect(fakes.log.slice(-5)).toEqual(['fishingScene.dispose', 'view.dispose', 'camera.dispose', 'lake.dispose', 'engine.dispose']);
    expect(fakes.log).toContain('signs.dispose');
    expect(vi.getTimerCount()).toBe(0);
    game.dispose();
    expect(fakes.log.filter((entry) => entry === 'engine.dispose')).toHaveLength(1);
  });

  it('loads the gear for the zone it opens (the zone the notes and the float inset come from)', () => {
    const { host } = fakeDom();
    const { transport } = countingTransport();
    const game = startGame(host, { transport });
    expect(fakes.gearZones).toEqual([DEFAULT_ZONE_ID]);
    game.dispose();
  });

  it('opens the zone it is given, and refuses one game-data does not have, leaving nothing behind', () => {
    const { host } = fakeDom();
    const { counts, transport } = countingTransport();
    const game = startGame(host, { transport, zoneId: DEFAULT_ZONE_ID });
    expect(game.zoneId).toBe(DEFAULT_ZONE_ID);
    game.dispose();
    const before = fakes.engines.length;
    expect(() => startGame(host, { transport, zoneId: 'nowhere' })).toThrow(/no zone "nowhere"/);
    expect(fakes.engines.length - before).toBe(1);
    expect(fakes.engines.at(-1)?.disposed).toBe(true);
    expect(liveGameList()).toEqual([]);
    expect(counts.opened).toBe(0);
  });

  it('opens no connection and starts no download when it is disposed in the task that started it', () => {
    // React StrictMode mounts, unmounts and mounts again without yielding.
    const { host } = fakeDom();
    const { counts, transport } = countingTransport();
    const thrownAway = startGame(host, { transport });
    thrownAway.dispose();
    const kept = startGame(host, { transport });
    vi.runOnlyPendingTimers();
    expect(counts.opened).toBe(1);
    expect(fakes.log.filter((entry) => entry === 'lake.loadAssets')).toHaveLength(1);
    kept.dispose();
    expect(counts.closed).toBe(1);
  });

  it('offers the connection to the UI and retries on request', () => {
    const { host } = fakeDom();
    const { counts, transport } = countingTransport();
    const failing: TransportFactory = (handlers) => {
      const made = transport(handlers);
      queueMicrotask(() => handlers.close());
      return made;
    };
    const game = startGame(host, { transport: failing });
    expect(game.net.getView().state.kind).toBe('idle');
    const seen: string[] = [];
    game.net.subscribe(() => seen.push(game.net.getView().state.kind));
    vi.runOnlyPendingTimers();
    expect(seen).toEqual(['connecting']);
    game.dispose();
    expect(counts.opened).toBe(1);
  });

  it('passes quality changes to the scene', () => {
    const { host } = fakeDom();
    const game = startGame(host, { transport: countingTransport().transport });
    game.setQuality('low');
    expect(fakes.log).toContain('lake.setQuality:low');
    // The float inset shrinks on the low preset.
    expect(fakes.log).toContain('fishingScene.setQuality:low');
    // Surface signs use fewer elements on the low preset.
    expect(fakes.log).toContain('signs.setQuality:low');
    game.dispose();
  });

  it('takes fishing off the screen on a fatal error: HUD hidden, inset and effects reset', () => {
    const { host } = fakeDom();
    const node = () => ({ textContent: 'x', hidden: false, style: { width: '', left: '', top: '', height: '', opacity: '' }, dataset: {} });
    const fishingHud = { root: node(), zoomFrame: node(), result: node(), power: node(), retrieve: node(), notice: node() };
    const game = startGame(host, { transport: countingTransport().transport, fishingHud });
    fakes.engines[0]!.systems.forEach((system) => system.frameUpdate?.(1 / 60, 0));
    fishingHud.zoomFrame.hidden = false;
    fishingHud.result.hidden = false;
    fakes.onFatal?.(new Error('boom'));
    expect(Object.values(fishingHud).map((el) => el.hidden)).toEqual([true, true, true, true, true, true]);
    expect(fakes.log).toContain('fishingScene.reset');
    // Signs are taken off the water, and none that still arrives is counted as shown.
    expect(fakes.log).toContain('signs.clear');
    expect(game.debug.signs()).toMatchObject({ queued: 0, counts: { shown: 0 } });
    expect(game.debug.fishing()).toMatchObject({ status: 'idle', movementLocked: false });
    game.dispose();
  });

  it('keeps the fishing HUD hidden while there is no session', () => {
    const { host } = fakeDom();
    const root = { textContent: '', hidden: false, style: { width: '', left: '', top: '', height: '', opacity: '' }, dataset: {} };
    const game = startGame(host, { transport: countingTransport().transport, fishingHud: { root } });
    fakes.engines[0]!.systems.forEach((system) => system.frameUpdate?.(1 / 60, 0));
    expect(root.hidden).toBe(true);
    game.dispose();
  });

  it('starts muted when asked and creates no audio before a gesture', () => {
    const { host } = fakeDom();
    const game = startGame(host, { transport: countingTransport().transport, muted: true });
    expect(game.debug.fishing().audio).toEqual({ started: false, muted: true });
    game.setMuted(false);
    // Unmuted, but still no gesture: nothing may start.
    expect(game.debug.fishing().audio).toEqual({ started: false, muted: false });
    game.dispose();
  });

  it('removes the canvas when the engine cannot be created', () => {
    const { host, attached } = fakeDom();
    fakes.constructorError = new Error('no webgl2');
    expect(() => startGame(host)).toThrow('no webgl2');
    expect(attached.size).toBe(0);
  });

  it('disposes the engine and removes the canvas when the scene cannot be built', () => {
    const { host, attached } = fakeDom();
    fakes.sceneError = new Error('bad scene');
    expect(() => startGame(host)).toThrow('bad scene');
    expect(fakes.engines[0]?.disposed).toBe(true);
    expect(attached.size).toBe(0);
  });

  it('releases what was already built when a later part fails', () => {
    const { host, attached, listeners } = fakeDom();
    fakes.cameraError = new Error('no camera');
    expect(() => startGame(host)).toThrow('no camera');
    expect(fakes.log).toEqual(['lake', 'lake.dispose', 'engine.dispose']);
    expect(attached.size).toBe(0);
    expect(listeners.size).toBe(0);
    expect(liveGameList()).toEqual([]);
  });

  it('disposes the engine and closes nothing twice when the engine cannot start', () => {
    const { host, attached, listeners } = fakeDom();
    fakes.startError = new Error('cannot start');
    expect(() => startGame(host, { transport: countingTransport().transport })).toThrow('cannot start');
    expect(fakes.engines[0]?.disposed).toBe(true);
    expect(attached.size).toBe(0);
    expect(listeners.size).toBe(0);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('stops the FPS readout and reports a fatal error', () => {
    const { host } = fakeDom();
    const fpsTarget = { textContent: '60' as string | null };
    const onFatal = vi.fn();
    const game = startGame(host, { fpsTarget, onFatal, transport: countingTransport().transport });
    const error = new Error('boom');
    fakes.onFatal?.(error);
    expect(fpsTarget.textContent).toBe(FPS_STOPPED_TEXT);
    expect(onFatal).toHaveBeenCalledWith(error);
    game.dispose();
  });

  it('gives up its place in the session on a fatal error: socket closed, no timer left, not shown as connected', () => {
    const { host } = fakeDom();
    const { counts, transport } = countingTransport();
    const seenAtFatal: string[] = [];
    const game = startGame(host, { transport, onFatal: () => seenAtFatal.push(game.net.getView().state.kind) });
    vi.runOnlyPendingTimers();
    expect(game.net.getView().state.kind).toBe('connecting');
    expect(vi.getTimerCount()).toBe(1); // the connection's housekeeping
    fakes.onFatal?.(new Error('boom'));
    expect(counts.closed).toBe(1);
    expect(vi.getTimerCount()).toBe(0);
    expect(game.net.getView().state.kind).toBe('idle');
    // The connection is already gone when the error is shown.
    expect(seenAtFatal).toEqual(['idle']);
    game.dispose();
    expect(counts.closed).toBe(1);
  });

  it('passes the scene status on to the UI', () => {
    const { host } = fakeDom();
    const game = startGame(host, { transport: countingTransport().transport });
    expect(game.world.get()).toEqual({ ready: false, problems: [] });
    const seen: unknown[] = [];
    game.world.subscribe(() => seen.push(game.world.get()));
    const next = { ready: true, problems: ['lighting'] };
    fakes.lakes[0]!.onStatus?.(next);
    expect(game.world.get()).toBe(next);
    expect(seen).toEqual([next]);
    game.dispose();
  });

  it('reports the controls as used once the player has both moved and looked, and only once', () => {
    const { host, key } = fakeDom();
    const game = startGame(host, { transport: countingTransport().transport });
    const frame = () => fakes.engines[0]!.systems.forEach((system) => system.frameUpdate?.(1 / 60, 0));
    let notified = 0;
    game.controlsUsed.subscribe(() => notified++);
    frame();
    expect(game.controlsUsed.get()).toBe(false);
    key('keydown', 'KeyW');
    frame();
    key('keyup', 'KeyW');
    expect(game.controlsUsed.get()).toBe(false); // moved, not looked
    fakes.cameras[0]!.hasLooked = true;
    frame();
    expect(game.controlsUsed.get()).toBe(true);
    frame();
    expect(notified).toBe(1);
    game.dispose();
  });

  it('does not count looking alone as using the controls', () => {
    const { host } = fakeDom();
    const game = startGame(host, { transport: countingTransport().transport });
    fakes.cameras[0]!.hasLooked = true;
    fakes.engines[0]!.systems.forEach((system) => system.frameUpdate?.(1 / 60, 0));
    expect(game.controlsUsed.get()).toBe(false);
    game.dispose();
  });
});
