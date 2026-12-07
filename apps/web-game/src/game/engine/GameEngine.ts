import { Engine } from '@babylonjs/core/Engines/engine';
import { Scene } from '@babylonjs/core/scene';
import { engineConfig } from './config';
import { GameLoop } from './GameLoop';

export interface RendererInfo {
  /** Graphics API in use. Phase 0-6 only support WebGL2 (PLAN.md 11.4). */
  api: 'WebGL2';
  /** GPU/driver string reported by the browser. */
  gpu: string;
  babylonVersion: string;
}

export interface GameEngineOptions {
  /**
   * Called once if a system or the renderer throws during a frame. By then the
   * render loop has stopped; the engine stays allocated until dispose().
   */
  onFatal?: (error: Error) => void;
}

/** idle -> running -> failed (terminal) ; any -> disposed (terminal). */
export type GameEngineState = 'idle' | 'running' | 'failed' | 'disposed';

const liveEngines = new Set<GameEngine>();

/** Number of GameEngine instances that were created and not yet disposed. Used to detect leaks. */
export function liveEngineCount(): number {
  return liveEngines.size;
}

/** The engines counted by liveEngineCount(). For diagnostics only. */
export function liveEngineList(): readonly GameEngine[] {
  return [...liveEngines];
}

/**
 * Owns the Babylon engine, the scene and the render loop for one canvas.
 * Nothing in here depends on React; the UI only calls the constructor, start() and dispose().
 */
export class GameEngine {
  readonly scene: Scene;
  readonly loop: GameLoop;
  readonly info: RendererInfo;

  private readonly engine: Engine;
  private readonly resizeObserver: ResizeObserver;
  private readonly onFatal: ((error: Error) => void) | undefined;
  private lastFrameMs = -1;
  private currentState: GameEngineState = 'idle';

  /** @throws if the browser cannot provide a WebGL2 context. Nothing is left allocated in that case. */
  constructor(canvas: HTMLCanvasElement, options: GameEngineOptions = {}) {
    const engine = new Engine(canvas, true, {
      adaptToDeviceRatio: true,
      limitDeviceRatio: engineConfig.maxDeviceRatio,
      // Free the GPU context as soon as we are disposed instead of waiting for GC.
      loseContextOnDispose: true,
    });
    let scene: Scene | undefined;
    let resizeObserver: ResizeObserver | undefined;
    try {
      if (engine.webGLVersion < 2) {
        throw new Error('WebGL2 is required but this browser only provides WebGL1.');
      }
      scene = new Scene(engine);
      this.info = {
        api: 'WebGL2',
        gpu: engine.getGlInfo().renderer || 'unknown',
        babylonVersion: Engine.Version,
      };
      resizeObserver = new ResizeObserver(() => engine.resize());
      resizeObserver.observe(canvas);
    } catch (error) {
      resizeObserver?.disconnect();
      scene?.dispose();
      engine.dispose();
      throw error;
    }
    this.engine = engine;
    this.scene = scene;
    this.resizeObserver = resizeObserver;
    this.onFatal = options.onFatal;
    this.loop = new GameLoop(engineConfig.fixedStepSeconds, engineConfig.maxFrameSeconds);
    this.loop.onFatal = this.handleFatal;
    liveEngines.add(this);
  }

  get state(): GameEngineState {
    return this.currentState;
  }

  /**
   * Starts the render loop. Does nothing if it is already running.
   * @throws if the engine failed or was disposed: those states are terminal, and a
   *         start() that silently did nothing would look like a frozen game.
   */
  start(): void {
    switch (this.currentState) {
      case 'running':
        return;
      case 'failed':
        throw new Error(
          `GameEngine cannot be restarted after a fatal error: ${this.loop.fatalError?.message ?? 'unknown'}`,
        );
      case 'disposed':
        throw new Error('GameEngine cannot be started after dispose()');
      case 'idle':
        this.currentState = 'running';
        this.lastFrameMs = -1;
        this.engine.runRenderLoop(this.renderFrame);
    }
  }

  /** Stops rendering and releases the scene, every GPU resource and the WebGL context. */
  dispose(): void {
    if (this.currentState === 'disposed') return;
    this.currentState = 'disposed';
    this.loop.onFatal = null;
    this.engine.stopRenderLoop(this.renderFrame);
    this.resizeObserver.disconnect();
    this.scene.dispose();
    this.engine.dispose();
    liveEngines.delete(this);
  }

  private readonly renderFrame = (): void => {
    const nowMs = performance.now();
    const frameSeconds = this.lastFrameMs < 0 ? 0 : (nowMs - this.lastFrameMs) / 1000;
    this.lastFrameMs = nowMs;
    // Never throws: Babylon only schedules the next frame when this callback
    // returns normally, so an escaping exception would freeze the game silently.
    this.loop.runFrame(frameSeconds, this.renderScene);
  };

  private readonly renderScene = (): void => {
    if (this.scene.activeCamera) this.scene.render();
  };

  private readonly handleFatal = (error: Error): void => {
    if (this.currentState !== 'running') return;
    this.currentState = 'failed';
    this.engine.stopRenderLoop(this.renderFrame);
    console.error('[GameEngine] fatal error in frame; render loop stopped:', error);
    this.onFatal?.(error);
  };
}
