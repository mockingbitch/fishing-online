import { skyConfig, type PeriodLook } from '../world/sky/skyConfig';
import type { WeatherMix } from '../world/sky/worldTime';

/**
 * Loudness of each ambient voice, synthesised (no recordings in v1, decision of 2026-12-03).
 * Levels are `assumed`; the mix of voices per period is skyConfig.periods[*].ambience.
 */
export const ambienceConfig = {
  /** Gain of each voice at weight 1, before the master gain. */
  gains: { birds: 0.05, cicadas: 0.022, frogs: 0.06, crickets: 0.03, rain: 0.11, wind: 0.07 },
  /** Seconds to cross-fade a continuous voice to a new level. */
  fadeS: 1.5,
  /** Mean seconds between two phrases at weight 1. */
  birdEveryS: 1.6,
  frogEveryS: 1.4,
  cricketEveryS: 0.55,
  /** Drops heard per second at rain 1. */
  dropsPerS: 26,
  /** Cicadas and birds go quiet in rain. */
  rainHushes: 0.85,
} as const;

/** How loud each voice is now, 0..1. */
export interface AmbienceMix {
  birds: number;
  cicadas: number;
  frogs: number;
  crickets: number;
  rain: number;
  wind: number;
}

export function createAmbienceMix(): AmbienceMix {
  return { birds: 0, cicadas: 0, frogs: 0, crickets: 0, rain: 0, wind: 0 };
}

/**
 * The ambience for a blend of periods (skyLighting periodWeights) and the weather on screen:
 * each period's voices weighted by its share, hushed by rain; rain and wind from the weather.
 */
export function ambienceMix(periods: Readonly<Record<string, number>>, weather: WeatherMix, out: AmbienceMix = createAmbienceMix()): AmbienceMix {
  out.birds = out.cicadas = out.frogs = out.crickets = 0;
  for (const id in periods) {
    const weight = periods[id] ?? 0;
    const look = skyConfig.periods[id] as PeriodLook | undefined;
    if (!look || !(weight > 0)) continue;
    out.birds += look.ambience.birds * weight;
    out.cicadas += look.ambience.cicadas * weight;
    out.frogs += look.ambience.frogs * weight;
    out.crickets += look.ambience.crickets * weight;
  }
  const hush = 1 - ambienceConfig.rainHushes * weather.rain;
  out.birds *= hush;
  out.cicadas *= hush;
  out.rain = Math.min(1, Math.max(0, weather.rainAmount));
  out.wind = skyConfig.weather.clear.wind * weather.clear + skyConfig.weather.overcast.wind * weather.overcast + skyConfig.weather.rain.wind * weather.rain;
  return out;
}

export interface AudioOutput {
  ctx: AudioContext;
  master: GainNode;
  noise: AudioBuffer;
}

interface Voices {
  ctx: AudioContext;
  /** Every voice goes through this bus to the master gain, so the bell can duck the ambience. */
  bus: GainNode;
  output: AudioOutput;
  cicadas: GainNode;
  wind: GainNode;
  rain: GainNode;
  sources: AudioScheduledSourceNode[];
}

/**
 * The lake's ambience: birds, cicadas, frogs, crickets, rain and wind, cross-faded with
 * the time of day and the weather. It plays through the AudioContext and master gain of
 * FishingAudio, so it starts with the first gesture and is muted with everything else;
 * until then update() does nothing.
 */
export class Ambience {
  private readonly source: () => AudioOutput | null;
  private voices: Voices | null = null;
  private nextBirdAt = 0;
  private nextFrogAt = 0;
  private nextCricketAt = 0;
  private dropDebt = 0;
  private disposed = false;
  /** Context time until which the ambience is ducked, and by how much (a gain factor). */
  private duckUntil = 0;
  private duckGain = 1;
  readonly mix = createAmbienceMix();

  constructor(source: () => AudioOutput | null) {
    this.source = source;
  }

  /** True once the voices exist. */
  get playing(): boolean {
    return this.voices !== null;
  }

  /**
   * Lowers the whole ambience by `db` (negative) until context time `until`: the bottom-fishing
   * bell's mixing help (fishingConfig.bottom.bell.duckDb, duckS). Applied on the next update, at
   * frame precision. A later or deeper duck extends it; nothing else changes.
   */
  duck(until: number, db: number): void {
    if (!Number.isFinite(until) || !Number.isFinite(db)) return;
    const gain = Math.pow(10, Math.min(0, db) / 20);
    this.duckUntil = Math.max(this.duckUntil, until);
    this.duckGain = Math.min(this.duckGain, gain);
  }

  /** Gain the ambience bus is heading for now (1 when not ducked). For diagnostics and tests. */
  duckLevel(now: number): number {
    return now < this.duckUntil ? this.duckGain : 1;
  }

  update(frameSeconds: number, mix: AmbienceMix): void {
    if (this.disposed) return;
    Object.assign(this.mix, mix);
    let output = this.source();
    if (!output) {
      this.voices = null;
      return;
    }
    if (!this.voices || this.voices.ctx !== output.ctx || this.voices.output.noise !== output.noise) this.voices = this.build(output);
    const voices = this.voices;
    const { ctx } = output;
    const now = ctx.currentTime;
    if (now >= this.duckUntil) this.duckGain = 1;
    voices.bus.gain.setTargetAtTime(this.duckLevel(now), now, 0.04);
    // The voices below play into the bus, not straight into the master gain.
    output = voices.output;
    const g = ambienceConfig.gains;
    const fade = ambienceConfig.fadeS / 3;
    voices.cicadas.gain.setTargetAtTime(g.cicadas * mix.cicadas, now, fade);
    voices.wind.gain.setTargetAtTime(g.wind * mix.wind, now, fade);
    voices.rain.gain.setTargetAtTime(g.rain * mix.rain, now, fade);

    // Scheduled voices: one phrase at a time, at random intervals that shorten with the weight.
    if (mix.birds > 0.03) {
      if (now >= this.nextBirdAt) {
        this.bird(output, g.birds * Math.sqrt(mix.birds));
        this.nextBirdAt = now + (ambienceConfig.birdEveryS * (0.4 + Math.random() * 1.2)) / mix.birds;
      }
    } else this.nextBirdAt = now;
    if (mix.frogs > 0.03) {
      if (now >= this.nextFrogAt) {
        this.frog(output, g.frogs * Math.sqrt(mix.frogs));
        this.nextFrogAt = now + (ambienceConfig.frogEveryS * (0.5 + Math.random())) / mix.frogs;
      }
    } else this.nextFrogAt = now;
    if (mix.crickets > 0.03) {
      if (now >= this.nextCricketAt) {
        this.cricket(output, g.crickets * Math.sqrt(mix.crickets));
        this.nextCricketAt = now + (ambienceConfig.cricketEveryS * (0.8 + Math.random() * 0.4)) / Math.sqrt(mix.crickets);
      }
    } else this.nextCricketAt = now;
    if (mix.rain > 0.02) {
      // Single heavier drops on leaves and water over the hiss; at most a few per frame.
      this.dropDebt += Math.min(ambienceConfig.dropsPerS * mix.rain * Math.max(0, frameSeconds), 4);
      while (this.dropDebt >= 1) {
        this.dropDebt -= 1;
        this.drop(output, g.rain * 0.9 * (0.4 + Math.random() * 0.6));
      }
    }
  }

  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    for (const node of this.voices?.sources ?? []) {
      try {
        node.stop();
      } catch {
        // Already stopped.
      }
    }
    try {
      this.voices?.bus.disconnect();
    } catch {
      // Already disconnected, or the context is closed.
    }
    this.voices = null;
  }

  private build({ ctx, master: out, noise }: AudioOutput): Voices {
    const sources: AudioScheduledSourceNode[] = [];
    const bus = ctx.createGain();
    bus.gain.value = 1;
    bus.connect(out);
    const master = bus;
    const loop = () => {
      const node = ctx.createBufferSource();
      node.buffer = noise;
      node.loop = true;
      // Different start points so the voices do not share one noise pattern.
      node.start(0, Math.random() * noise.duration);
      sources.push(node);
      return node;
    };

    // Cicadas: a band of noise high up, buzzing at ~50 Hz and swelling slowly.
    const cicadaBand = ctx.createBiquadFilter();
    cicadaBand.type = 'bandpass';
    cicadaBand.frequency.value = 5200;
    cicadaBand.Q.value = 5;
    const buzz = ctx.createGain();
    buzz.gain.value = 0.5;
    const buzzOsc = ctx.createOscillator();
    buzzOsc.type = 'square';
    buzzOsc.frequency.value = 52;
    const buzzDepth = ctx.createGain();
    buzzDepth.gain.value = 0.5;
    buzzOsc.connect(buzzDepth).connect(buzz.gain);
    buzzOsc.start();
    sources.push(buzzOsc);
    const swell = ctx.createGain();
    swell.gain.value = 0.7;
    const swellOsc = ctx.createOscillator();
    swellOsc.frequency.value = 0.07;
    const swellDepth = ctx.createGain();
    swellDepth.gain.value = 0.3;
    swellOsc.connect(swellDepth).connect(swell.gain);
    swellOsc.start();
    sources.push(swellOsc);
    const cicadas = ctx.createGain();
    cicadas.gain.value = 0;
    loop().connect(cicadaBand).connect(buzz).connect(swell).connect(cicadas).connect(master);

    // Wind: low rumble with slow gusts.
    const windLow = ctx.createBiquadFilter();
    windLow.type = 'lowpass';
    windLow.frequency.value = 380;
    const gust = ctx.createGain();
    gust.gain.value = 0.65;
    const gustOsc = ctx.createOscillator();
    gustOsc.frequency.value = 0.11;
    const gustDepth = ctx.createGain();
    gustDepth.gain.value = 0.35;
    gustOsc.connect(gustDepth).connect(gust.gain);
    gustOsc.start();
    sources.push(gustOsc);
    const wind = ctx.createGain();
    wind.gain.value = 0;
    loop().connect(windLow).connect(gust).connect(wind).connect(master);

    // Rain: steady hiss on the water.
    const rainHigh = ctx.createBiquadFilter();
    rainHigh.type = 'highpass';
    rainHigh.frequency.value = 900;
    const rainLow = ctx.createBiquadFilter();
    rainLow.type = 'lowpass';
    rainLow.frequency.value = 7500;
    const rain = ctx.createGain();
    rain.gain.value = 0;
    loop().connect(rainHigh).connect(rainLow).connect(rain).connect(master);

    return { ctx, bus, output: { ctx, master: bus, noise }, cicadas, wind, rain, sources };
  }

  /** A short phrase of 2–5 rising whistles. */
  private bird({ ctx, master }: AudioOutput, gain: number): void {
    const notes = 2 + Math.floor(Math.random() * 4);
    const base = 2600 + Math.random() * 1400;
    let t = ctx.currentTime + 0.02;
    for (let i = 0; i < notes; i++) {
      const length = 0.06 + Math.random() * 0.08;
      const osc = ctx.createOscillator();
      osc.type = 'sine';
      osc.frequency.setValueAtTime(base * (0.9 + Math.random() * 0.2), t);
      osc.frequency.exponentialRampToValueAtTime(base * (1.2 + Math.random() * 0.5), t + length);
      const env = ctx.createGain();
      env.gain.setValueAtTime(0, t);
      env.gain.linearRampToValueAtTime(gain, t + 0.01);
      env.gain.exponentialRampToValueAtTime(0.0001, t + length);
      osc.connect(env).connect(master);
      osc.start(t);
      osc.stop(t + length + 0.02);
      t += length + 0.03 + Math.random() * 0.08;
    }
  }

  /** A frog's croak: a few low, buzzy pulses. */
  private frog({ ctx, master }: AudioOutput, gain: number): void {
    const pulses = 3 + Math.floor(Math.random() * 5);
    const pitch = 150 + Math.random() * 140;
    const filter = ctx.createBiquadFilter();
    filter.type = 'lowpass';
    filter.frequency.value = 650;
    filter.connect(master);
    let t = ctx.currentTime + 0.02;
    for (let i = 0; i < pulses; i++) {
      const osc = ctx.createOscillator();
      osc.type = 'sawtooth';
      osc.frequency.setValueAtTime(pitch, t);
      osc.frequency.linearRampToValueAtTime(pitch * 0.85, t + 0.05);
      const env = ctx.createGain();
      env.gain.setValueAtTime(0, t);
      env.gain.linearRampToValueAtTime(gain, t + 0.008);
      env.gain.exponentialRampToValueAtTime(0.0001, t + 0.05);
      osc.connect(env).connect(filter);
      osc.start(t);
      osc.stop(t + 0.07);
      t += 0.075 + Math.random() * 0.02;
    }
  }

  /** A cricket's chirp: three quick high pulses. */
  private cricket({ ctx, master }: AudioOutput, gain: number): void {
    const pitch = 4200 + Math.random() * 400;
    let t = ctx.currentTime + 0.01;
    for (let i = 0; i < 3; i++) {
      const osc = ctx.createOscillator();
      osc.type = 'sine';
      osc.frequency.value = pitch;
      const env = ctx.createGain();
      env.gain.setValueAtTime(0, t);
      env.gain.linearRampToValueAtTime(gain, t + 0.004);
      env.gain.exponentialRampToValueAtTime(0.0001, t + 0.022);
      osc.connect(env).connect(master);
      osc.start(t);
      osc.stop(t + 0.03);
      t += 0.032;
    }
  }

  /** One raindrop: a tiny bright tick of noise. */
  private drop({ ctx, master, noise }: AudioOutput, gain: number): void {
    const t = ctx.currentTime + Math.random() * 0.03;
    const node = ctx.createBufferSource();
    node.buffer = noise;
    const band = ctx.createBiquadFilter();
    band.type = 'bandpass';
    band.frequency.value = 1800 + Math.random() * 3500;
    band.Q.value = 4;
    const env = ctx.createGain();
    env.gain.setValueAtTime(gain, t);
    env.gain.exponentialRampToValueAtTime(0.0001, t + 0.03);
    node.connect(band).connect(env).connect(master);
    node.start(t, Math.random() * (noise.duration - 0.1), 0.05);
  }
}
