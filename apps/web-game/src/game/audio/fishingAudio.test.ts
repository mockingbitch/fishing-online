import { describe, expect, it, vi } from 'vitest';
import { journalAudio } from './audioParams';
import { FishingAudio } from './fishingAudio';

/** Counts what a FishingAudio asks of Web Audio. Nothing makes a sound. */
function fakeAudio() {
  const stats = { contexts: 0, closed: 0, sourcesStarted: 0, sourcesStopped: 0, oscStarted: 0, oscStopped: 0, resumed: 0, cancels: 0, masterGain: Number.NaN };
  const param = () => ({ value: 0, setValueAtTime() {}, setTargetAtTime() {}, exponentialRampToValueAtTime() {}, cancelScheduledValues: () => void stats.cancels++ });
  /** The newest context, to move its clock. */
  let newest: { currentTime: number } | null = null;
  /** The pan parameter of every stereo panner created, in order. */
  const pans: Array<{ value: number }> = [];
  const node = () => {
    const self = { connect: (next: unknown) => next, frequency: param(), Q: param(), gain: param(), type: '' };
    return self;
  };
  const createContext = (withPanner = true) => {
    stats.contexts++;
    let first = true;
    const context = {
      state: 'running',
      currentTime: 0,
      sampleRate: 100,
      destination: {},
      createGain: () => {
        const gain = node();
        if (first) {
          first = false;
          Object.defineProperty(gain.gain, 'value', { get: () => stats.masterGain, set: (v: number) => (stats.masterGain = v) });
        }
        return gain;
      },
      createBiquadFilter: node,
      createBuffer: (_channels: number, length: number) => ({ getChannelData: () => new Float32Array(length) }),
      createBufferSource: () => ({ ...node(), buffer: null, loop: false, start: () => void stats.sourcesStarted++, stop: () => void stats.sourcesStopped++ }),
      createOscillator: () => ({ ...node(), start: () => void stats.oscStarted++, stop: () => void stats.oscStopped++ }),
      ...(withPanner ? { createStereoPanner: () => ({ ...node(), pan: (pans.push(param()), pans.at(-1)!) }) } : {}),
      resume: () => (stats.resumed++, Promise.resolve()),
      close: () => (stats.closed++, Promise.resolve()),
    };
    newest = context;
    return context as unknown as AudioContext;
  };
  const listeners = new Map<string, Set<(event: Event) => void>>();
  const gestures = {
    addEventListener: (type: string, listener: (event: Event) => void) => {
      if (!listeners.has(type)) listeners.set(type, new Set());
      listeners.get(type)!.add(listener);
    },
    removeEventListener: (type: string, listener: (event: Event) => void) => void listeners.get(type)?.delete(listener),
  };
  const gesture = (type = 'pointerdown') => [...(listeners.get(type) ?? [])].forEach((listener) => listener({} as Event));
  const listenerCount = () => [...listeners.values()].reduce((sum, set) => sum + set.size, 0);
  const setTime = (seconds: number) => void (newest && (newest.currentTime = seconds));
  return { stats, createContext, gestures, gesture, listenerCount, pans, setTime };
}

const loud = { slipSpeed: 3, reelSpeed: 1, strain: 0.9, wearing: true };

describe('FishingAudio', () => {
  it('creates nothing and plays nothing before a user gesture', () => {
    const f = fakeAudio();
    const audio = new FishingAudio({ gestures: f.gestures, muted: false, createContext: () => f.createContext() });
    audio.update(1 / 60, loud);
    audio.play(['landing', 'hook-set', 'landed', 'line-break', 'plip']);
    expect(audio.started).toBe(false);
    expect(f.stats).toMatchObject({ contexts: 0, sourcesStarted: 0, oscStarted: 0 });
    audio.dispose();
  });

  it('starts on the first gesture, pointer or key, and only once', () => {
    for (const type of ['pointerdown', 'keydown']) {
      const f = fakeAudio();
      const audio = new FishingAudio({ gestures: f.gestures, muted: false, createContext: () => f.createContext() });
      f.gesture(type);
      f.gesture(type);
      f.gesture('pointerdown');
      expect(audio.started).toBe(true);
      expect(f.stats.contexts).toBe(1);
      // Ambience and grind loops, and the strain oscillator.
      expect(f.stats).toMatchObject({ sourcesStarted: 2, oscStarted: 1 });
      expect(f.stats.masterGain).toBeGreaterThan(0);
      audio.dispose();
    }
  });

  it('makes drag clicks while line slips and one-shots for cues once started', () => {
    const f = fakeAudio();
    const audio = new FishingAudio({ gestures: f.gestures, muted: false, createContext: () => f.createContext() });
    f.gesture();
    const before = f.stats.sourcesStarted;
    for (let i = 0; i < 60; i++) audio.update(1 / 60, { slipSpeed: 1, reelSpeed: 0, strain: 0, wearing: false });
    // 14 clicks per metre at 1 m/s for one second.
    expect(f.stats.sourcesStarted - before).toBe(14);
    audio.update(1 / 60, { slipSpeed: 0, reelSpeed: 0, strain: 0, wearing: false });
    expect(f.stats.sourcesStarted - before).toBe(14);
    audio.play(['landing']);
    expect(f.stats.sourcesStarted - before).toBe(15);
    // A very long frame cannot schedule hundreds of clicks at once.
    audio.update(30, { slipSpeed: 12, reelSpeed: 0, strain: 0, wearing: false });
    expect(f.stats.sourcesStarted - before).toBeLessThanOrEqual(18);
    audio.dispose();
  });

  it('creates no context while muted, not even on a gesture, and starts when unmuted', () => {
    const f = fakeAudio();
    const audio = new FishingAudio({ gestures: f.gestures, muted: true, createContext: () => f.createContext() });
    f.gesture();
    expect(audio.started).toBe(false);
    expect(f.stats.contexts).toBe(0);
    audio.setMuted(false);
    expect(audio.started).toBe(true);
    audio.setMuted(true);
    expect(f.stats.masterGain).toBe(0);
    expect(audio.muted).toBe(true);
    audio.setMuted(false);
    expect(f.stats.masterGain).toBeGreaterThan(0);
    expect(f.stats.contexts).toBe(1);
    audio.dispose();
  });

  it('plays the journal sounds (one oscillator per note) and none while muted', () => {
    const f = fakeAudio();
    const audio = new FishingAudio({ gestures: f.gestures, muted: false, createContext: () => f.createContext() });
    f.gesture();
    const before = f.stats.oscStarted;
    audio.playJournal(['trophy', 'personalBest', 'stamp']);
    const notes = journalAudio.notes.trophy.length + journalAudio.notes.personalBest.length + journalAudio.notes.stamp.length;
    expect(f.stats.oscStarted - before).toBe(notes);
    audio.setMuted(true);
    audio.playJournal(['trophy']);
    expect(f.stats.oscStarted - before).toBe(notes);
    audio.dispose();
  });

  it('does not start by unmuting alone when no gesture has happened yet', () => {
    const f = fakeAudio();
    const audio = new FishingAudio({ gestures: f.gestures, muted: true, createContext: () => f.createContext() });
    audio.setMuted(false);
    expect(audio.started).toBe(false);
    f.gesture('keydown');
    expect(audio.started).toBe(true);
    audio.dispose();
  });

  it('dispose stops every source, cancels pending notes, closes the context and stops listening', () => {
    vi.useFakeTimers();
    try {
      const f = fakeAudio();
      const audio = new FishingAudio({ gestures: f.gestures, muted: false, createContext: () => f.createContext() });
      expect(f.listenerCount()).toBe(2);
      f.gesture();
      audio.play(['landed']); // three notes on timers
      expect(vi.getTimerCount()).toBe(3);
      const oscBefore = f.stats.oscStarted;
      audio.dispose();
      expect(vi.getTimerCount()).toBe(0);
      expect(f.stats.closed).toBe(1);
      expect(f.stats.sourcesStopped).toBeGreaterThanOrEqual(2);
      expect(f.stats.oscStopped).toBeGreaterThanOrEqual(1);
      expect(f.listenerCount()).toBe(0);
      vi.runAllTimers();
      audio.play(['landing']);
      audio.update(1, loud);
      f.gesture();
      expect(f.stats.oscStarted).toBe(oscBefore);
      expect(f.stats.contexts).toBe(1);
      audio.dispose();
      expect(f.stats.closed).toBe(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it('plays a surface sign only after a gesture, panned, and each kind with its own sound', () => {
    const f = fakeAudio();
    const audio = new FishingAudio({ gestures: f.gestures, muted: false, createContext: () => f.createContext() });
    audio.playSign('bubbles', 0.05, 0.4, false);
    expect(f.stats).toMatchObject({ contexts: 0, oscStarted: 0 });
    f.gesture();
    const osc = () => f.stats.oscStarted;
    const noise = () => f.stats.sourcesStarted;
    let before = [osc(), noise()];
    audio.playSign('dimples', 0.04, -0.7, false);
    // Four ticks, no noise.
    expect([osc() - before[0]!, noise() - before[1]!]).toEqual([4, 0]);
    expect(f.pans.at(-1)!.value).toBeCloseTo(-0.7, 9);
    before = [osc(), noise()];
    audio.playSign('bubbles', 0.05, 5, false);
    // Seven pops; the pan is kept inside -1..1.
    expect([osc() - before[0]!, noise() - before[1]!]).toEqual([7, 0]);
    expect(f.pans.at(-1)!.value).toBe(1);
    before = [osc(), noise()];
    audio.playSign('swirl', 0.08, 0, true);
    // Turning water: noise, no pitch.
    expect([osc() - before[0]!, noise() - before[1]!]).toEqual([0, 1]);
    // Too quiet to hear: nothing is created at all.
    before = [osc(), noise()];
    audio.playSign('swirl', 0, 0, false);
    audio.playSign('swirl', Number.NaN, 0, false);
    expect([osc() - before[0]!, noise() - before[1]!]).toEqual([0, 0]);
    audio.dispose();
    audio.playSign('dimples', 0.04, 0, false);
    expect(osc()).toBe(before[0]);
  });

  it('plays signs in the middle on a browser without a stereo panner, and nothing while muted', () => {
    const f = fakeAudio();
    const audio = new FishingAudio({ gestures: f.gestures, muted: false, createContext: () => f.createContext(false) });
    f.gesture();
    const before = f.stats.oscStarted;
    expect(() => audio.playSign('dimples', 0.04, 0.9, false)).not.toThrow();
    expect(f.stats.oscStarted - before).toBe(4);
    expect(f.pans).toEqual([]);
    audio.dispose();

    const muted = fakeAudio();
    const quiet = new FishingAudio({ gestures: muted.gestures, muted: true, createContext: () => muted.createContext() });
    muted.gesture();
    quiet.playSign('bubbles', 0.05, 0, false);
    expect(muted.stats).toMatchObject({ contexts: 0, oscStarted: 0 });
    quiet.dispose();
  });

  it('plays the plunge and the surfacing, and the plunge cuts a plip of the same dive only (plipSuppressS)', () => {
    const f = fakeAudio();
    const audio = new FishingAudio({ gestures: f.gestures, muted: false, createContext: () => f.createContext() });
    f.gesture();
    let osc = f.stats.oscStarted;
    let noise = f.stats.sourcesStarted;
    audio.play(['surface']);
    expect([f.stats.oscStarted - osc, f.stats.sourcesStarted - noise]).toEqual([2, 0]);
    osc = f.stats.oscStarted;
    noise = f.stats.sourcesStarted;
    f.setTime(10);
    audio.play(['plip']);
    f.setTime(10.06);
    audio.play(['plunge']);
    // The plip is cut; the plunge is two low tones, a thump of noise and five bubbles.
    expect(f.stats.cancels).toBe(1);
    expect([f.stats.oscStarted - osc, f.stats.sourcesStarted - noise]).toEqual([1 + 7, 1]);
    // A plip long before the plunge is left to ring out.
    f.setTime(20);
    audio.play(['plip']);
    f.setTime(20.3);
    audio.play(['plunge']);
    expect(f.stats.cancels).toBe(1);
    // A plunge without a plip before it cuts nothing.
    f.setTime(30);
    audio.play(['plunge']);
    expect(f.stats.cancels).toBe(1);
    audio.dispose();
  });

  it('keeps the game going in silence when the browser refuses a context', () => {
    const f = fakeAudio();
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    const audio = new FishingAudio({
      gestures: f.gestures,
      muted: false,
      createContext: () => {
        throw new Error('no audio device');
      },
    });
    expect(() => f.gesture()).not.toThrow();
    expect(audio.started).toBe(false);
    expect(warn).toHaveBeenCalledOnce();
    audio.update(1 / 60, loud);
    audio.dispose();
    warn.mockRestore();
  });
});
