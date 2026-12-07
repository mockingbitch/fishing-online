/**
 * All sound is synthesised with Web Audio so the prototype needs no audio files.
 * The drag clicker is the main channel that tells the player the fish is taking line.
 */
export interface AudioFrame {
  /** Line leaving through the drag, m/s. */
  slipSpeed: number;
  /** Line gained by reeling, m/s. */
  reelSpeed: number;
  /** Tension divided by the current breaking strength, 0..1+. */
  strain: number;
  /** Player is reeling while the drag slips. */
  wearing: boolean;
}

const CLICKS_PER_M = 14;
const REEL_TICKS_PER_M = 7;

export class GameAudio {
  private ctx: AudioContext | null = null;
  private master!: GainNode;
  private noise!: AudioBuffer;
  private strainOsc!: OscillatorNode;
  private strainGain!: GainNode;
  private grindGain!: GainNode;
  private dragPhase = 0;
  private reelPhase = 0;
  muted = false;

  /** Must be called from a user gesture. */
  start(): void {
    if (this.ctx) return;
    const ctx = new AudioContext();
    this.ctx = ctx;
    this.master = ctx.createGain();
    this.master.gain.value = 0.9;
    this.master.connect(ctx.destination);

    const length = ctx.sampleRate * 2;
    this.noise = ctx.createBuffer(1, length, ctx.sampleRate);
    const data = this.noise.getChannelData(0);
    for (let i = 0; i < length; i++) data[i] = Math.random() * 2 - 1;

    // Water ambience: low filtered noise, always on.
    const water = this.loopNoise();
    const waterFilter = ctx.createBiquadFilter();
    waterFilter.type = 'lowpass';
    waterFilter.frequency.value = 420;
    const waterGain = ctx.createGain();
    waterGain.gain.value = 0.05;
    water.connect(waterFilter).connect(waterGain).connect(this.master);

    // Strain tone: rises in pitch and volume as the line nears breaking.
    this.strainOsc = ctx.createOscillator();
    this.strainOsc.type = 'sawtooth';
    this.strainOsc.frequency.value = 200;
    const strainFilter = ctx.createBiquadFilter();
    strainFilter.type = 'lowpass';
    strainFilter.frequency.value = 900;
    this.strainGain = ctx.createGain();
    this.strainGain.gain.value = 0;
    this.strainOsc.connect(strainFilter).connect(this.strainGain).connect(this.master);
    this.strainOsc.start();

    // Grind: reeling against a slipping drag.
    const grind = this.loopNoise();
    const grindFilter = ctx.createBiquadFilter();
    grindFilter.type = 'bandpass';
    grindFilter.frequency.value = 520;
    grindFilter.Q.value = 3;
    this.grindGain = ctx.createGain();
    this.grindGain.gain.value = 0;
    grind.connect(grindFilter).connect(this.grindGain).connect(this.master);
  }

  setMuted(muted: boolean): void {
    this.muted = muted;
    if (this.ctx) this.master.gain.value = muted ? 0 : 0.9;
  }

  update(dt: number, frame: AudioFrame): void {
    const ctx = this.ctx;
    if (!ctx) return;
    const now = ctx.currentTime;

    this.dragPhase += Math.min(frame.slipSpeed * CLICKS_PER_M * dt, 3);
    while (this.dragPhase >= 1) {
      this.dragPhase -= 1;
      this.burst(2600 + Math.min(frame.slipSpeed, 5) * 260, 0.22, 0.018, 9);
    }

    this.reelPhase += frame.reelSpeed * REEL_TICKS_PER_M * dt;
    while (this.reelPhase >= 1) {
      this.reelPhase -= 1;
      this.burst(950, 0.07, 0.022, 5);
    }

    const over = Math.max(0, Math.min(1, (frame.strain - 0.65) / 0.35));
    this.strainGain.gain.setTargetAtTime(over * 0.09, now, 0.05);
    this.strainOsc.frequency.setTargetAtTime(170 + 330 * Math.min(frame.strain, 1.1), now, 0.05);
    this.grindGain.gain.setTargetAtTime(frame.wearing ? 0.16 : 0, now, 0.04);
  }

  splash(size: number): void {
    const ctx = this.ctx;
    if (!ctx) return;
    const now = ctx.currentTime;
    const src = ctx.createBufferSource();
    src.buffer = this.noise;
    const filter = ctx.createBiquadFilter();
    filter.type = 'lowpass';
    filter.frequency.setValueAtTime(1800, now);
    filter.frequency.exponentialRampToValueAtTime(220, now + 0.45);
    const gain = ctx.createGain();
    gain.gain.setValueAtTime(0.0001, now);
    gain.gain.exponentialRampToValueAtTime(0.35 * size, now + 0.02);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + 0.5);
    src.connect(filter).connect(gain).connect(this.master);
    src.start(now, Math.random());
    src.stop(now + 0.55);
  }

  /** Small sound for a float dip. */
  plip(): void {
    this.tone(720, 300, 0.09, 0.1, 'sine');
  }

  snap(): void {
    this.burst(4200, 0.5, 0.03, 2);
    this.tone(900, 90, 0.22, 0.3, 'triangle');
  }

  lost(): void {
    this.tone(320, 140, 0.35, 0.16, 'sine');
  }

  miss(): void {
    this.tone(260, 200, 0.16, 0.12, 'square');
  }

  success(): void {
    const ctx = this.ctx;
    if (!ctx) return;
    [523, 659, 784].forEach((freq, i) => {
      window.setTimeout(() => this.tone(freq, freq, 0.22, 0.16, 'sine'), i * 110);
    });
  }

  private loopNoise(): AudioBufferSourceNode {
    const src = this.ctx!.createBufferSource();
    src.buffer = this.noise;
    src.loop = true;
    src.start();
    return src;
  }

  private burst(freq: number, gainValue: number, dur: number, q: number): void {
    const ctx = this.ctx;
    if (!ctx) return;
    const now = ctx.currentTime;
    const src = ctx.createBufferSource();
    src.buffer = this.noise;
    const filter = ctx.createBiquadFilter();
    filter.type = 'bandpass';
    filter.frequency.value = freq;
    filter.Q.value = q;
    const gain = ctx.createGain();
    gain.gain.setValueAtTime(gainValue, now);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + dur);
    src.connect(filter).connect(gain).connect(this.master);
    src.start(now, Math.random());
    src.stop(now + dur + 0.01);
  }

  private tone(from: number, to: number, dur: number, gainValue: number, type: OscillatorType): void {
    const ctx = this.ctx;
    if (!ctx) return;
    const now = ctx.currentTime;
    const osc = ctx.createOscillator();
    osc.type = type;
    osc.frequency.setValueAtTime(from, now);
    osc.frequency.exponentialRampToValueAtTime(Math.max(to, 1), now + dur);
    const gain = ctx.createGain();
    gain.gain.setValueAtTime(gainValue, now);
    gain.gain.exponentialRampToValueAtTime(0.0001, now + dur);
    osc.connect(gain).connect(this.master);
    osc.start(now);
    osc.stop(now + dur + 0.01);
  }
}
