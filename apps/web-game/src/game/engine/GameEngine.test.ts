import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

// Babylon needs a GPU. These fakes record what GameEngine asks of it, so the
// lifecycle and the failure policy can be checked without one.
const babylon = vi.hoisted(() => ({
  engines: [] as FakeEngine[],
  scenes: [] as FakeScene[],
  webGLVersion: 2,
  sceneConstructorError: null as Error | null,
}));

interface FakeEngine {
  webGLVersion: number;
  disposed: boolean;
  loops: Array<() => void>;
  frame(): void;
}
interface FakeScene {
  disposed: boolean;
  activeCamera: object | null;
  render: ReturnType<typeof vi.fn>;
}

vi.mock('@babylonjs/core/Engines/engine', () => ({
  Engine: class implements FakeEngine {
    static Version = 'fake';
    webGLVersion = babylon.webGLVersion;
    disposed = false;
    loops: Array<() => void> = [];
    constructor() {
      babylon.engines.push(this);
    }
    getGlInfo() {
      return { renderer: 'fake gpu' };
    }
    resize() {}
    runRenderLoop(fn: () => void) {
      this.loops.push(fn);
    }
    stopRenderLoop(fn: () => void) {
      this.loops = this.loops.filter((f) => f !== fn);
    }
    dispose() {
      this.disposed = true;
      this.loops = [];
    }
    /** One animation frame, as Babylon would run it. */
    frame() {
      for (const fn of [...this.loops]) fn();
    }
  },
}));

vi.mock('@babylonjs/core/scene', () => ({
  Scene: class implements FakeScene {
    disposed = false;
    activeCamera: object | null = {};
    render = vi.fn();
    constructor() {
      if (babylon.sceneConstructorError) throw babylon.sceneConstructorError;
      babylon.scenes.push(this);
    }
    dispose() {
      this.disposed = true;
    }
  },
}));

import { GameEngine, liveEngineCount } from './GameEngine';

const observers: Array<{ disconnected: boolean }> = [];
const canvas = {} as HTMLCanvasElement;

function lastEngine(): FakeEngine {
  const engine = babylon.engines.at(-1);
  if (!engine) throw new Error('no fake engine was created');
  return engine;
}

beforeEach(() => {
  babylon.engines.length = 0;
  babylon.scenes.length = 0;
  babylon.webGLVersion = 2;
  babylon.sceneConstructorError = null;
  observers.length = 0;
  vi.stubGlobal(
    'ResizeObserver',
    class {
      disconnected = false;
      constructor() {
        observers.push(this);
      }
      observe() {}
      disconnect() {
        this.disconnected = true;
      }
    },
  );
  vi.spyOn(console, 'error').mockImplementation(() => {});
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  expect(liveEngineCount(), 'a test leaked a GameEngine').toBe(0);
});

describe('GameEngine lifecycle', () => {
  it('renders each frame while running and releases everything on dispose', () => {
    const engine = new GameEngine(canvas);
    expect(engine.state).toBe('idle');
    expect(liveEngineCount()).toBe(1);

    engine.start();
    engine.start(); // idempotent while running
    expect(engine.state).toBe('running');
    expect(lastEngine().loops).toHaveLength(1);
    lastEngine().frame();
    lastEngine().frame();
    expect(babylon.scenes[0]?.render).toHaveBeenCalledTimes(2);

    engine.dispose();
    engine.dispose();
    expect(engine.state).toBe('disposed');
    expect(lastEngine().disposed).toBe(true);
    expect(babylon.scenes[0]?.disposed).toBe(true);
    expect(observers[0]?.disconnected).toBe(true);
    expect(liveEngineCount()).toBe(0);
    expect(() => engine.start()).toThrow(/dispose/);
  });
});

describe('GameEngine constructor failure', () => {
  it('disposes the Babylon engine when only WebGL1 is available', () => {
    babylon.webGLVersion = 1;
    expect(() => new GameEngine(canvas)).toThrow(/WebGL2 is required/);
    expect(lastEngine().disposed).toBe(true);
    expect(liveEngineCount()).toBe(0);
  });

  it('disposes the Babylon engine when the scene cannot be created', () => {
    babylon.sceneConstructorError = new Error('scene failed');
    expect(() => new GameEngine(canvas)).toThrow('scene failed');
    expect(lastEngine().disposed).toBe(true);
    expect(liveEngineCount()).toBe(0);
  });

  it('disposes engine and scene when ResizeObserver is unavailable', () => {
    vi.stubGlobal('ResizeObserver', undefined);
    expect(() => new GameEngine(canvas)).toThrow();
    expect(lastEngine().disposed).toBe(true);
    expect(babylon.scenes[0]?.disposed).toBe(true);
    expect(liveEngineCount()).toBe(0);
  });
});

describe('GameEngine fatal error in a frame', () => {
  it('a throwing system stops the loop, reports once and leaves a consistent failed engine', () => {
    const onFatal = vi.fn();
    const engine = new GameEngine(canvas, { onFatal });
    let frames = 0;
    engine.loop.register({
      frameUpdate: () => {
        if (++frames === 5) throw new Error('system exploded');
      },
    });
    engine.start();

    for (let i = 0; i < 10; i++) expect(() => lastEngine().frame()).not.toThrow();

    expect(frames).toBe(5);
    expect(engine.state).toBe('failed');
    expect(lastEngine().loops).toHaveLength(0); // unscheduled, not just stuck
    expect(babylon.scenes[0]?.render).toHaveBeenCalledTimes(4);
    expect(onFatal).toHaveBeenCalledTimes(1);
    expect((onFatal.mock.calls[0]?.[0] as Error).message).toBe('system exploded');
    expect(console.error).toHaveBeenCalledTimes(1);

    // start() must not pretend to work.
    expect(() => engine.start()).toThrow(/fatal error: system exploded/);
    expect(engine.state).toBe('failed');

    // Still owns its resources until disposed, then releases them normally.
    expect(liveEngineCount()).toBe(1);
    expect(lastEngine().disposed).toBe(false);
    engine.dispose();
    expect(lastEngine().disposed).toBe(true);
  });

  it('a throwing scene.render() is fatal too', () => {
    const onFatal = vi.fn();
    const engine = new GameEngine(canvas, { onFatal });
    babylon.scenes[0]?.render.mockImplementation(() => {
      throw new Error('render failed');
    });
    engine.start();
    expect(() => lastEngine().frame()).not.toThrow();
    expect(engine.state).toBe('failed');
    expect(onFatal).toHaveBeenCalledTimes(1);
    engine.dispose();
  });

  it('does not report a failure after dispose', () => {
    const onFatal = vi.fn();
    const engine = new GameEngine(canvas, { onFatal });
    engine.loop.register({
      frameUpdate: () => {
        throw new Error('late');
      },
    });
    engine.start();
    const frame = lastEngine().loops[0];
    engine.dispose();
    frame?.(); // a frame Babylon had already queued
    expect(onFatal).not.toHaveBeenCalled();
    expect(engine.state).toBe('disposed');
  });
});
