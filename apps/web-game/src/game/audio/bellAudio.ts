import type { BellEvent } from '@ufj/game-data/bell';
import { fishingConfig } from '../fishing/fishingConfig';
import type { AudioOutput } from './ambience';

/** What the bell ducks while it rings. Ambience.duck. */
export interface DuckTarget {
  duck(until: number, db: number): void;
}

/**
 * The bite bell of the own bottom cast, synthesised with Web Audio (no files): a light stroke
 * (about 1.1 kHz, short ring), a heavy one (about 0.7 kHz, long ring), both with inharmonic
 * partials like a real bell, and a dull clunk. Not positioned: it plays centred straight into
 * the master gain, while the ambience keeps its stereo. Each stroke ducks the ambience for a
 * moment (fishingConfig.bottom.bell). Strokes are scheduled on the AudioContext's clock at the
 * delay bellTrack gave them, never at "this frame", so the frame rate changes nothing.
 *
 * Plays through FishingAudio's context and master gain: nothing before the first gesture, muted
 * with everything else. Other players' bells never reach here (fishingConfig.bottom.otherBellsEnabled).
 */
export class BellAudio {
  /** Strokes scheduled, by kind. For diagnostics. */
  readonly played = { light: 0, heavy: 0, clunk: 0 };
  private disposed = false;

  constructor(
    private readonly source: () => AudioOutput | null,
    private readonly duckTarget: DuckTarget | null,
  ) {}

  /** Schedules this frame's strokes (FishingFrame.bells: `t` is the delay from now, seconds). */
  play(strokes: readonly BellEvent[]): void {
    if (this.disposed || strokes.length === 0) return;
    const output = this.source();
    if (!output) return;
    const cfg = fishingConfig.bottom.bell;
    const now = output.ctx.currentTime;
    for (let i = 0; i < strokes.length; i++) {
      const e = strokes[i] as BellEvent;
      const at = now + Math.min(cfg.maxLeadS, Math.max(0, Number.isFinite(e.t) ? e.t : 0)) + 0.005;
      const share = Math.min(1, Math.max(cfg.minShare, (Number.isFinite(e.speedMs) ? e.speedMs : 0) / cfg.fullSpeedMs));
      if (e.kind === 'clunk') this.clunk(output, at);
      else this.stroke(output, at, e.kind === 'heavy' ? cfg.heavyHz : cfg.lightHz, e.kind === 'heavy' ? cfg.heavyDecayS : cfg.lightDecayS, cfg.gain * share);
      this.played[e.kind]++;
      this.duckTarget?.duck(at + cfg.duckS, cfg.duckDb);
    }
  }

  dispose(): void {
    this.disposed = true;
  }

  /** One stroke: a few inharmonic partials, each a sine with a sharp attack and an exponential ring. */
  private stroke({ ctx, master }: AudioOutput, at: number, hz: number, decayS: number, gain: number): void {
    const cfg = fishingConfig.bottom.bell;
    for (let k = 0; k < cfg.partials.length; k++) {
      const ratio = cfg.partials[k] as number;
      const share = cfg.partialGains[k] ?? 0;
      if (share <= 0) continue;
      // Higher partials die away sooner, as on a real bell.
      const ring = decayS / Math.sqrt(ratio);
      const osc = ctx.createOscillator();
      osc.type = 'sine';
      osc.frequency.value = hz * ratio;
      const env = ctx.createGain();
      env.gain.setValueAtTime(0, at);
      env.gain.linearRampToValueAtTime(gain * share, at + 0.002);
      env.gain.exponentialRampToValueAtTime(0.0001, at + ring);
      osc.connect(env).connect(master);
      osc.start(at);
      osc.stop(at + ring + 0.03);
    }
  }

  /** The clunk: a low knock (a falling tone) with a puff of filtered noise. */
  private clunk({ ctx, master, noise }: AudioOutput, at: number): void {
    const cfg = fishingConfig.bottom.bell;
    const osc = ctx.createOscillator();
    osc.type = 'triangle';
    osc.frequency.setValueAtTime(cfg.clunkHz, at);
    osc.frequency.exponentialRampToValueAtTime(cfg.clunkHz * 0.6, at + cfg.clunkS);
    const env = ctx.createGain();
    env.gain.setValueAtTime(0, at);
    env.gain.linearRampToValueAtTime(cfg.clunkGain, at + 0.003);
    env.gain.exponentialRampToValueAtTime(0.0001, at + cfg.clunkS);
    osc.connect(env).connect(master);
    osc.start(at);
    osc.stop(at + cfg.clunkS + 0.02);
    const puff = ctx.createBufferSource();
    puff.buffer = noise;
    const band = ctx.createBiquadFilter();
    band.type = 'lowpass';
    band.frequency.value = 900;
    const penv = ctx.createGain();
    penv.gain.setValueAtTime(cfg.clunkGain * 0.6, at);
    penv.gain.exponentialRampToValueAtTime(0.0001, at + cfg.clunkS * 0.6);
    puff.connect(band).connect(penv).connect(master);
    puff.start(at, Math.random() * Math.max(0, noise.duration - 0.2), cfg.clunkS);
  }
}
