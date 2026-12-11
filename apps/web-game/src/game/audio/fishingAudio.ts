import { fishingConfig } from '../fishing/fishingConfig';
import type { FrameCue } from '../fishing/frame';
import type { JournalSound } from '../journal/personalNews';
import { audioConfig, createSynthTargets, journalAudio, scheduleJournal, synthTargets, type AudioFrame } from './audioParams';

/** The part of `window` used to wait for the first user gesture. */
export interface GestureSource {
  addEventListener(type: string, listener: (event: Event) => void, options?: AddEventListenerOptions): void;
  removeEventListener(type: string, listener: (event: Event) => void, options?: EventListenerOptions): void;
}

export interface FishingAudioOptions {
  gestures: GestureSource;
  muted: boolean;
  /** Creates the context; defaults to `new AudioContext()`. Tests pass a fake. */
  createContext?: () => AudioContext;
}

const GESTURES = ['pointerdown', 'keydown'] as const;

/**
 * Every sound of fishing, synthesised with Web Audio: there are no audio files.
 * The drag clicker is the main channel that tells the player the fish is taking line.
 *
 * Nothing exists and nothing plays before the first user gesture (pointer or key):
 * browsers do not allow it, and a page that makes noise by itself is rude. While
 * muted no AudioContext is created at all; unmuting (a click, so a gesture) starts it.
 * dispose() stops every source, cancels the pending notes and closes the context.
 */
export class FishingAudio {
  private readonly options: FishingAudioOptions;
  private ctx: AudioContext | null = null;
  private master: GainNode | null = null;
  private noise: AudioBuffer | null = null;
  private strainOsc: OscillatorNode | null = null;
  private strainGain: GainNode | null = null;
  private grindGain: GainNode | null = null;
  private readonly loops: AudioBufferSourceNode[] = [];
  private readonly timers = new Set<ReturnType<typeof setTimeout>>();
  private readonly targets = createSynthTargets();
  private dragPhase = 0;
  private reelPhase = 0;
  private isMuted: boolean;
  private gestureSeen = false;
  private disposed = false;
  private failed = false;
  /** Context time until which journal sounds are scheduled. */
  private journalBusyUntil = 0;
  private readonly journalStarts: number[] = [];
  /** The last plip, so that the plunge of the same dive can cut it (fishingConfig.float.plipSuppressS). */
  private plipVoice: { osc: OscillatorNode; gain: GainNode; at: number } | null = null;

  constructor(options: FishingAudioOptions) {
    this.options = options;
    this.isMuted = options.muted;
    for (const type of GESTURES) options.gestures.addEventListener(type, this.onGesture, { capture: true });
  }

  get muted(): boolean {
    return this.isMuted;
  }

  /** True once an AudioContext exists. */
  get started(): boolean {
    return this.ctx !== null;
  }

  /**
   * The context, the master gain (muting acts on it) and the shared noise buffer, for the
   * other voices of the game (the ambience). Null until the first gesture has started the
   * context, and again after dispose().
   */
  get output(): { ctx: AudioContext; master: GainNode; noise: AudioBuffer } | null {
    return this.ctx && this.master && this.noise ? { ctx: this.ctx, master: this.master, noise: this.noise } : null;
  }

  /** Call from a user gesture when unmuting, so the context may start. */
  setMuted(muted: boolean): void {
    this.isMuted = muted;
    if (this.master) this.master.gain.value = muted ? 0 : audioConfig.masterGain;
    if (!muted && this.gestureSeen) this.start();
  }

  /** Continuous voices: drag clicks, reel ticks, strain tone, grind. Call once per frame. */
  update(frameSeconds: number, frame: AudioFrame): void {
    const ctx = this.ctx;
    if (!ctx || !this.strainGain || !this.strainOsc || !this.grindGain) return;
    const t = synthTargets(frame, this.targets);
    const now = ctx.currentTime;
    // At most a few clicks per frame, so a long frame cannot schedule a burst of hundreds.
    this.dragPhase += Math.min(t.dragClicksPerSecond * frameSeconds, 3);
    while (this.dragPhase >= 1) {
      this.dragPhase -= 1;
      this.burst(t.dragClickHz, 0.22, 0.018, 9);
    }
    this.reelPhase += Math.min(t.reelTicksPerSecond * frameSeconds, 3);
    while (this.reelPhase >= 1) {
      this.reelPhase -= 1;
      this.burst(950, 0.07, 0.022, 5);
    }
    this.strainGain.gain.setTargetAtTime(t.strainGain, now, 0.05);
    this.strainOsc.frequency.setTargetAtTime(t.strainHz, now, 0.05);
    this.grindGain.gain.setTargetAtTime(t.grindGain, now, 0.04);
  }

  /** One-shot sounds for this frame's cues. */
  play(cues: readonly FrameCue[]): void {
    if (!this.ctx) return;
    for (let i = 0; i < cues.length; i++) {
      switch (cues[i]) {
        case 'landing':
          this.splash(0.5);
          break;
        case 'sinker-landing':
          // A lead sinker: a heavier, deeper plop than the float's.
          this.splash(0.75);
          this.tone(170, 70, 0.18, 0.22, 'sine');
          break;
        case 'hook-set':
          this.splash(0.9);
          break;
        case 'thrash':
          this.splash(1);
          break;
        case 'plip':
          this.plip();
          break;
        case 'plunge':
          this.plunge();
          break;
        case 'surface':
          this.surface();
          break;
        case 'cast-swing':
          this.whoosh();
          break;
        case 'landed':
          this.splash(0.7);
          this.success();
          break;
        case 'line-break':
          this.burst(4200, 0.5, 0.03, 2);
          this.tone(900, 90, 0.22, 0.3, 'triangle');
          break;
        case 'hook-lost':
          this.tone(320, 140, 0.35, 0.16, 'sine');
          break;
        case 'miss':
          this.tone(260, 200, 0.16, 0.12, 'square');
          break;
        case 'bait-stolen':
          this.tone(300, 220, 0.2, 0.09, 'sine');
          break;
        default:
          break;
      }
    }
  }

  /**
   * Journal sounds of the local player's own fish (trophy, personal best, stamp), in order,
   * spaced so that the sounds of one fish do not run into each other. Never called for
   * another player's fish. While muted nothing is scheduled at all.
   */
  playJournal(sounds: readonly JournalSound[]): void {
    const ctx = this.ctx;
    if (!ctx || this.isMuted || sounds.length === 0) return;
    const now = ctx.currentTime;
    this.journalBusyUntil = now + scheduleJournal(sounds.length, Math.max(0, this.journalBusyUntil - now), this.journalStarts);
    for (let i = 0; i < sounds.length; i++) {
      const at = this.journalStarts[i] ?? 0;
      for (const note of journalAudio.notes[sounds[i] as JournalSound]) this.tone(note.fromHz, note.toHz, note.seconds, note.gain, note.type, at + note.atS);
    }
  }

  /**
   * The sound of a surface sign, already attenuated and panned by the caller
   * (signs/signAudio.ts). All three are quiet and short.
   * @param violent a startled fish: the swirl comes with a splash
   */
  playSign(kind: 'dimples' | 'bubbles' | 'swirl', gain: number, pan: number, violent: boolean): void {
    const { ctx, master, noise } = this;
    if (!ctx || !master || !noise || !(gain > 0.0005)) return;
    const now = ctx.currentTime;
    // One output per sign: its level and its place between the ears.
    const out = ctx.createGain();
    out.gain.value = gain;
    if (typeof ctx.createStereoPanner === 'function') {
      const panner = ctx.createStereoPanner();
      panner.pan.value = Math.min(1, Math.max(-1, pan));
      out.connect(panner).connect(master);
    } else {
      out.connect(master);
    }
    const blip = (at: number, from: number, to: number, seconds: number) => {
      const osc = ctx.createOscillator();
      osc.type = 'sine';
      osc.frequency.setValueAtTime(from, now + at);
      osc.frequency.exponentialRampToValueAtTime(to, now + at + seconds);
      const envelope = ctx.createGain();
      envelope.gain.setValueAtTime(0.0001, now + at);
      envelope.gain.exponentialRampToValueAtTime(1, now + at + 0.008);
      envelope.gain.exponentialRampToValueAtTime(0.0001, now + at + seconds);
      osc.connect(envelope).connect(out);
      osc.start(now + at);
      osc.stop(now + at + seconds + 0.02);
    };
    switch (kind) {
      case 'dimples':
        // A few light, high ticks close together.
        for (let i = 0; i < 4; i++) blip(i * 0.16 + Math.random() * 0.05, 1500 + Math.random() * 500, 900, 0.05);
        break;
      case 'bubbles':
        // Soft low pops, spread over the time the bubbles keep coming.
        for (let i = 0; i < 7; i++) blip(i * 0.27 + Math.random() * 0.12, 320 + Math.random() * 260, 620 + Math.random() * 300, 0.07);
        break;
      case 'swirl': {
        // Water turning over: low, slow, no pitch.
        const seconds = violent ? 0.7 : 1.1;
        const source = ctx.createBufferSource();
        source.buffer = noise;
        const filter = ctx.createBiquadFilter();
        filter.type = 'lowpass';
        filter.frequency.setValueAtTime(violent ? 1600 : 520, now);
        filter.frequency.exponentialRampToValueAtTime(180, now + seconds);
        const envelope = ctx.createGain();
        envelope.gain.setValueAtTime(0.0001, now);
        envelope.gain.exponentialRampToValueAtTime(violent ? 1.6 : 1, now + (violent ? 0.03 : 0.3));
        envelope.gain.exponentialRampToValueAtTime(0.0001, now + seconds);
        source.connect(filter).connect(envelope).connect(out);
        source.start(now, Math.random());
        source.stop(now + seconds + 0.05);
        break;
      }
    }
  }

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    for (const type of GESTURES) this.options.gestures.removeEventListener(type, this.onGesture, { capture: true });
    for (const timer of this.timers) clearTimeout(timer);
    this.timers.clear();
    for (const source of this.loops) {
      try {
        source.stop();
      } catch {
        // Already stopped.
      }
    }
    this.loops.length = 0;
    try {
      this.strainOsc?.stop();
    } catch {
      // Already stopped.
    }
    const ctx = this.ctx;
    this.ctx = null;
    this.master = null;
    this.noise = null;
    this.strainOsc = null;
    this.strainGain = null;
    this.grindGain = null;
    this.plipVoice = null;
    // close() rejects on a context that is already closed; nothing to do about it.
    void ctx?.close().catch(() => {});
  }

  private readonly onGesture = (): void => {
    this.gestureSeen = true;
    if (!this.isMuted) this.start();
    // A context created earlier may have been suspended by the browser.
    if (this.ctx?.state === 'suspended') void this.ctx.resume().catch(() => {});
  };

  private start(): void {
    if (this.ctx || this.disposed || this.failed) return;
    let ctx: AudioContext;
    try {
      ctx = this.options.createContext ? this.options.createContext() : new AudioContext();
    } catch (error) {
      // No audio device, or the browser refuses: the game is playable in silence.
      console.warn('[audio] could not start; the game goes on without sound.', error);
      this.failed = true;
      return;
    }
    this.ctx = ctx;
    const master = ctx.createGain();
    master.gain.value = this.isMuted ? 0 : audioConfig.masterGain;
    master.connect(ctx.destination);
    this.master = master;

    const length = ctx.sampleRate * 2;
    const noise = ctx.createBuffer(1, length, ctx.sampleRate);
    const data = noise.getChannelData(0);
    for (let i = 0; i < length; i++) data[i] = Math.random() * 2 - 1;
    this.noise = noise;

    // Water ambience: low filtered noise, always on.
    const waterFilter = ctx.createBiquadFilter();
    waterFilter.type = 'lowpass';
    waterFilter.frequency.value = 420;
    const waterGain = ctx.createGain();
    waterGain.gain.value = audioConfig.ambienceGain;
    this.loopNoise(ctx, noise).connect(waterFilter).connect(waterGain).connect(master);

    // Strain tone: rises in pitch and volume as the line nears breaking.
    const strainOsc = ctx.createOscillator();
    strainOsc.type = 'sawtooth';
    strainOsc.frequency.value = audioConfig.strainBaseHz;
    const strainFilter = ctx.createBiquadFilter();
    strainFilter.type = 'lowpass';
    strainFilter.frequency.value = 900;
    const strainGain = ctx.createGain();
    strainGain.gain.value = 0;
    strainOsc.connect(strainFilter).connect(strainGain).connect(master);
    strainOsc.start();
    this.strainOsc = strainOsc;
    this.strainGain = strainGain;

    // Grind: reeling against a slipping drag.
    const grindFilter = ctx.createBiquadFilter();
    grindFilter.type = 'bandpass';
    grindFilter.frequency.value = 520;
    grindFilter.Q.value = 3;
    const grindGain = ctx.createGain();
    grindGain.gain.value = 0;
    this.loopNoise(ctx, noise).connect(grindFilter).connect(grindGain).connect(master);
    this.grindGain = grindGain;
  }

  private loopNoise(ctx: AudioContext, noise: AudioBuffer): AudioBufferSourceNode {
    const source = ctx.createBufferSource();
    source.buffer = noise;
    source.loop = true;
    source.start();
    this.loops.push(source);
    return source;
  }

  private splash(size: number): void {
    const { ctx, master, noise } = this;
    if (!ctx || !master || !noise) return;
    const now = ctx.currentTime;
    const source = ctx.createBufferSource();
    source.buffer = noise;
    const filter = ctx.createBiquadFilter();
    filter.type = 'lowpass';
    filter.frequency.setValueAtTime(1800, now);
    filter.frequency.exponentialRampToValueAtTime(220, now + 0.45);
    const gain = ctx.createGain();
    gain.gain.setValueAtTime(0.0001, now);
    gain.gain.exponentialRampToValueAtTime(0.35 * size, now + 0.02);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + 0.5);
    source.connect(filter).connect(gain).connect(master);
    source.start(now, Math.random());
    source.stop(now + 0.55);
  }

  /** The rod cutting the air on a cast. */
  private whoosh(): void {
    const { ctx, master, noise } = this;
    if (!ctx || !master || !noise) return;
    const now = ctx.currentTime;
    const source = ctx.createBufferSource();
    source.buffer = noise;
    const filter = ctx.createBiquadFilter();
    filter.type = 'bandpass';
    filter.Q.value = 1.2;
    filter.frequency.setValueAtTime(500, now);
    filter.frequency.exponentialRampToValueAtTime(2600, now + 0.16);
    filter.frequency.exponentialRampToValueAtTime(700, now + 0.34);
    const gain = ctx.createGain();
    gain.gain.setValueAtTime(0.0001, now);
    gain.gain.exponentialRampToValueAtTime(0.16, now + 0.14);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + 0.36);
    source.connect(filter).connect(gain).connect(master);
    source.start(now, Math.random());
    source.stop(now + 0.4);
  }

  private success(): void {
    [523, 659, 784].forEach((frequency, index) => {
      const timer = setTimeout(() => {
        this.timers.delete(timer);
        this.tone(frequency, frequency, 0.22, 0.16, 'sine');
      }, index * 110);
      this.timers.add(timer);
    });
  }

  private plip(): void {
    const ctx = this.ctx;
    const voice = this.tone(720, 300, 0.09, 0.1, 'sine');
    if (ctx && voice) this.plipVoice = { ...voice, at: ctx.currentTime };
  }

  /**
   * "Bụp": the float dragged deep under at once. A low, hollow thump (a falling sine and a dull
   * knock of filtered noise) and a few deep bubbles after it. A plip of the same dive that is still
   * sounding is cut: the plunge stands for it. Synthesised, `assumed`; nobody has listened to it yet.
   */
  private plunge(): void {
    const { ctx, master, noise } = this;
    if (!ctx || !master || !noise) return;
    const now = ctx.currentTime;
    const plip = this.plipVoice;
    if (plip && now - plip.at <= fishingConfig.float.plipSuppressS) {
      plip.gain.gain.cancelScheduledValues(now);
      plip.gain.gain.setTargetAtTime(0.0001, now, 0.004);
      try {
        plip.osc.stop(now + 0.02);
      } catch {
        // Already stopped.
      }
    }
    this.plipVoice = null;
    this.tone(190, 52, 0.32, 0.34, 'sine');
    this.tone(95, 40, 0.22, 0.2, 'triangle');
    const source = ctx.createBufferSource();
    source.buffer = noise;
    const filter = ctx.createBiquadFilter();
    filter.type = 'lowpass';
    filter.frequency.setValueAtTime(700, now);
    filter.frequency.exponentialRampToValueAtTime(120, now + 0.3);
    const gain = ctx.createGain();
    gain.gain.setValueAtTime(0.0001, now);
    gain.gain.exponentialRampToValueAtTime(0.4, now + 0.012);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + 0.32);
    source.connect(filter).connect(gain).connect(master);
    source.start(now, Math.random());
    source.stop(now + 0.36);
    // Bubbles rising from where it went down: low, soft, spread over half a second.
    for (let i = 0; i < 5; i++) {
      const from = 220 + Math.random() * 160;
      this.tone(from, from * 1.8, 0.06, 0.05, 'sine', 0.12 + i * 0.09 + Math.random() * 0.05);
    }
  }

  /** "Lóc": the float pops back up. Small and quick, a rising cork pop. Synthesised, `assumed`. */
  private surface(): void {
    this.tone(420, 1050, 0.07, 0.13, 'sine');
    this.tone(1300, 900, 0.035, 0.04, 'triangle', 0.012);
  }

  private burst(frequency: number, gainValue: number, seconds: number, q: number): void {
    const { ctx, master, noise } = this;
    if (!ctx || !master || !noise) return;
    const now = ctx.currentTime;
    const source = ctx.createBufferSource();
    source.buffer = noise;
    const filter = ctx.createBiquadFilter();
    filter.type = 'bandpass';
    filter.frequency.value = frequency;
    filter.Q.value = q;
    const gain = ctx.createGain();
    gain.gain.setValueAtTime(gainValue, now);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + seconds);
    source.connect(filter).connect(gain).connect(master);
    source.start(now, Math.random());
    source.stop(now + seconds + 0.01);
  }

  private tone(from: number, to: number, seconds: number, gainValue: number, type: OscillatorType, delayS = 0): { osc: OscillatorNode; gain: GainNode } | null {
    const { ctx, master } = this;
    if (!ctx || !master) return null;
    const now = ctx.currentTime + delayS;
    const osc = ctx.createOscillator();
    osc.type = type;
    osc.frequency.setValueAtTime(from, now);
    osc.frequency.exponentialRampToValueAtTime(Math.max(to, 1), now + seconds);
    const gain = ctx.createGain();
    gain.gain.setValueAtTime(gainValue, now);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + seconds);
    osc.connect(gain).connect(master);
    osc.start(now);
    osc.stop(now + seconds + 0.01);
    return { osc, gain };
  }
}
