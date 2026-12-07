import { describe, expect, it, vi } from 'vitest';
import { GameLoop, type GameSystem } from './GameLoop';

const STEP = 0.02;

describe('GameLoop truncated time', () => {
  it('reports the clock time that frames longer than the clamp did not simulate', () => {
    const loop = new GameLoop(1 / 60, 0.25);
    let steps = 0;
    loop.register({ fixedUpdate: () => void steps++ });
    loop.tick(0.2);
    expect(loop.truncatedSeconds).toBe(0);
    loop.tick(0.5);
    loop.tick(0.33);
    expect(loop.truncatedSeconds).toBeCloseTo(0.25 + 0.08, 12);
    // 0.2 + 0.25 + 0.25 s were simulated: 42 steps of 1/60 s.
    expect(steps).toBe(42);
  });
});

describe('GameLoop', () => {
  it('runs fixed updates before frame updates, in registration order', () => {
    const loop = new GameLoop(STEP, 0.25);
    const log: string[] = [];
    const make = (name: string): GameSystem => ({
      fixedUpdate: () => log.push(`${name}.fixed`),
      frameUpdate: () => log.push(`${name}.frame`),
    });
    loop.register(make('a'));
    loop.register(make('b'));

    expect(loop.tick(STEP * 2.5)).toBe(2);
    expect(log).toEqual(['a.fixed', 'b.fixed', 'a.fixed', 'b.fixed', 'a.frame', 'b.frame']);
  });

  it('calls frameUpdate exactly once per tick even when no fixed step is due', () => {
    const loop = new GameLoop(STEP, 0.25);
    const frames: Array<[number, number]> = [];
    let fixed = 0;
    loop.register({
      fixedUpdate: () => fixed++,
      frameUpdate: (frameSeconds, alpha) => frames.push([frameSeconds, alpha]),
    });

    expect(loop.tick(STEP * 0.25)).toBe(0);
    expect(fixed).toBe(0);
    expect(frames).toHaveLength(1);
    expect(frames[0]?.[0]).toBe(STEP * 0.25);
    expect(frames[0]?.[1]).toBeCloseTo(0.25, 9);
  });

  it('passes the fixed step length, not the frame length, to fixedUpdate', () => {
    const loop = new GameLoop(STEP, 0.25);
    const seen: number[] = [];
    loop.register({ fixedUpdate: (dt) => seen.push(dt) });
    loop.tick(STEP * 3.2);
    expect(seen).toEqual([STEP, STEP, STEP]);
  });

  it('stops calling a system after it is unregistered', () => {
    const loop = new GameLoop(STEP, 0.25);
    let calls = 0;
    const unregister = loop.register({ fixedUpdate: () => calls++, frameUpdate: () => calls++ });
    loop.tick(STEP);
    expect(calls).toBe(2);
    unregister();
    expect(loop.systemCount).toBe(0);
    loop.tick(STEP);
    expect(calls).toBe(2);
  });

  it('lets a system unregister itself mid-frame without skipping the others', () => {
    const loop = new GameLoop(STEP, 0.25);
    let otherFrames = 0;
    const once: GameSystem = { frameUpdate: () => removeOnce() };
    const removeOnce = loop.register(once);
    loop.register({ frameUpdate: () => otherFrames++ });

    loop.tick(STEP);
    loop.tick(STEP);
    expect(otherFrames).toBe(2);
    expect(loop.systemCount).toBe(1);
  });

  it('refuses to register the same system twice', () => {
    const loop = new GameLoop(STEP, 0.25);
    const system: GameSystem = {};
    loop.register(system);
    expect(() => loop.register(system)).toThrow();
  });

  it('does not call a system that another system removed earlier in the same pass', () => {
    const loop = new GameLoop(STEP, 0.25);
    const log: string[] = [];
    let removeB: () => void = () => {};
    loop.register({
      fixedUpdate: () => {
        log.push('a.fixed');
        removeB(); // e.g. A disposes B's resources
      },
      frameUpdate: () => log.push('a.frame'),
    });
    removeB = loop.register({
      fixedUpdate: () => log.push('b.fixed'),
      frameUpdate: () => log.push('b.frame'),
    });
    loop.register({ fixedUpdate: () => log.push('c.fixed') });

    loop.tick(STEP);
    expect(log).toEqual(['a.fixed', 'c.fixed', 'a.frame']);
  });

  it('does not call a system removed by another system during the frame pass', () => {
    const loop = new GameLoop(STEP, 0.25);
    let bFrames = 0;
    let removeB: () => void = () => {};
    loop.register({ frameUpdate: () => removeB() });
    removeB = loop.register({ frameUpdate: () => bFrames++ });
    loop.tick(STEP);
    expect(bFrames).toBe(0);
  });

  it('unregistering twice is harmless and a removed system can be registered again', () => {
    const loop = new GameLoop(STEP, 0.25);
    let calls = 0;
    const system: GameSystem = { frameUpdate: () => calls++ };
    const remove = loop.register(system);
    remove();
    remove();
    loop.register(system);
    loop.tick(STEP);
    expect(calls).toBe(1);
    expect(loop.systemCount).toBe(1);
  });

  it('passes the clamped frame time to frameUpdate after a long pause', () => {
    const loop = new GameLoop(STEP, 0.25);
    const frames: number[] = [];
    let fixed = 0;
    loop.register({ fixedUpdate: () => fixed++, frameUpdate: (dt) => frames.push(dt) });
    loop.tick(60); // tab hidden for a minute
    loop.tick(Number.NaN);
    loop.tick(-5);
    expect(frames).toEqual([0.25, 0, 0]);
    // Fixed steps and frameUpdate were given the same amount of time.
    expect(fixed * STEP).toBeLessThanOrEqual(0.25 + 1e-9);
    expect(fixed).toBeGreaterThanOrEqual(11);
  });
});

describe('GameLoop failure policy (runFrame)', () => {
  it('runs systems, then render, and reports success', () => {
    const loop = new GameLoop(STEP, 0.25);
    const log: string[] = [];
    loop.register({ fixedUpdate: () => log.push('fixed'), frameUpdate: () => log.push('frame') });
    expect(loop.runFrame(STEP, () => log.push('render'))).toBe(true);
    expect(log).toEqual(['fixed', 'frame', 'render']);
    expect(loop.fatalError).toBeNull();
  });

  it('halts on a throwing system: no throw, one report, no render, nothing runs afterwards', () => {
    const loop = new GameLoop(STEP, 0.25);
    const onFatal = vi.fn();
    loop.onFatal = onFatal;
    let frame = 0;
    let laterSystemCalls = 0;
    const render = vi.fn();
    loop.register({
      frameUpdate: () => {
        if (++frame === 5) throw new Error('boom on frame 5');
      },
    });
    loop.register({ frameUpdate: () => laterSystemCalls++ });

    for (let i = 0; i < 4; i++) expect(loop.runFrame(STEP, render)).toBe(true);
    expect(loop.runFrame(STEP, render)).toBe(false);
    expect(render).toHaveBeenCalledTimes(4);
    expect(laterSystemCalls).toBe(4);
    expect(loop.fatalError?.message).toBe('boom on frame 5');
    expect(onFatal).toHaveBeenCalledTimes(1);
    expect(onFatal).toHaveBeenCalledWith(loop.fatalError);

    // Halted for good: further frames do nothing and do not report again.
    for (let i = 0; i < 3; i++) expect(loop.runFrame(STEP, render)).toBe(false);
    expect(frame).toBe(5);
    expect(laterSystemCalls).toBe(4);
    expect(render).toHaveBeenCalledTimes(4);
    expect(onFatal).toHaveBeenCalledTimes(1);
  });

  it('halts when a fixedUpdate throws', () => {
    const loop = new GameLoop(STEP, 0.25);
    const onFatal = vi.fn();
    loop.onFatal = onFatal;
    loop.register({
      fixedUpdate: () => {
        throw new Error('fixed failed');
      },
    });
    expect(loop.runFrame(STEP * 0.5)).toBe(true); // no step due yet
    expect(loop.runFrame(STEP)).toBe(false);
    expect(onFatal).toHaveBeenCalledTimes(1);
    expect(loop.fatalError?.message).toBe('fixed failed');
  });

  it('halts when rendering throws', () => {
    const loop = new GameLoop(STEP, 0.25);
    const onFatal = vi.fn();
    loop.onFatal = onFatal;
    const ok = loop.runFrame(STEP, () => {
      throw new Error('shader compile failed');
    });
    expect(ok).toBe(false);
    expect(onFatal).toHaveBeenCalledTimes(1);
    expect(loop.fatalError?.message).toBe('shader compile failed');
  });

  it('wraps non-Error throws and survives a throwing reporter', () => {
    const loop = new GameLoop(STEP, 0.25);
    loop.onFatal = () => {
      throw new Error('reporter is broken too');
    };
    loop.register({
      frameUpdate: () => {
        throw 'plain string';
      },
    });
    expect(() => loop.runFrame(STEP)).not.toThrow();
    expect(loop.fatalError).toBeInstanceOf(Error);
    expect(loop.fatalError?.message).toBe('plain string');
  });

  it('halts without a reporter set', () => {
    const loop = new GameLoop(STEP, 0.25);
    loop.register({
      frameUpdate: () => {
        throw new Error('x');
      },
    });
    expect(loop.runFrame(STEP)).toBe(false);
    expect(loop.runFrame(STEP)).toBe(false);
  });
});
