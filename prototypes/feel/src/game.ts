/**
 * Session flow: cast -> wait -> bite -> strike -> fight -> result.
 * No rendering and no audio here; the presenter reads state and drains events.
 */
import {
  fightTuning,
  gear,
  session,
  species,
  speciesList,
  type SpeciesDef,
  type SpeciesId,
} from './config';
import { floatPose, makeBiteScript, strikeAt, type BiteScript, type FloatPose } from './sim/bite';
import { createFight, stepFight, type BreakCause, type FightState } from './sim/fight';
import { clamp, pickWeighted, randRange, type Rng } from './sim/rng';

export type GamePhase = 'IDLE' | 'CHARGING' | 'CASTING' | 'WAITING' | 'BITING' | 'FIGHTING' | 'RESULT';

export type Outcome =
  | 'LANDED'
  | 'LINE_BREAK'
  | 'HOOK_LOST'
  | 'MISS_EARLY'
  | 'MISS_LATE'
  | 'BAIT_STOLEN'
  | 'NO_FISH';

export type GameEvent =
  | 'cast'
  | 'splash'
  | 'hookset'
  | 'miss'
  | 'landed'
  | 'lineBreak'
  | 'hookLost'
  | 'boltTell'
  | 'bolt';

export interface GameInput {
  /** Primary button is held. */
  down: boolean;
  /** Primary button went down since the last step. */
  pressed: boolean;
  /** Primary button went up since the last step. */
  released: boolean;
  /** Drag change requested since the last step, newtons. */
  dragDelta: number;
}

export interface GameResult {
  outcome: Outcome;
  speciesId?: SpeciesId;
  weightKg?: number;
  fightS?: number;
  breakCause?: BreakCause | null;
}

export interface FightRecord {
  speciesId: SpeciesId;
  weightKg: number;
  outcome: Outcome;
  fightS: number;
}

export interface Stats {
  casts: number;
  bites: number;
  hooked: number;
  landed: Record<SpeciesId, number>;
  missEarly: number;
  missLate: number;
  baitStolen: number;
  noFish: number;
  lineBreaks: number;
  hookLost: number;
  /** Seconds from the first cast to the first landed fish. */
  timeToFirstCatchS: number | null;
  fights: FightRecord[];
}

const fightCfg = { gear, tuning: fightTuning };

export class Game {
  phase: GamePhase = 'IDLE';
  phaseTime = 0;
  /** Seconds of play since the first cast. */
  playTime = 0;
  castPower = 0;
  castDistance = 0;
  waitLeft = 0;
  dragN: number = gear.initialDragN;
  bite: BiteScript | null = null;
  biteTime = 0;
  hookedSpecies: SpeciesDef | null = null;
  hookedWeightKg = 0;
  fight: FightState | null = null;
  result: GameResult | null = null;
  events: GameEvent[] = [];
  forcedSpecies: SpeciesId | null = null;
  /** Overrides the configured waiting time. Debug only. */
  waitOverrideS: number | null = null;
  stats: Stats = {
    casts: 0,
    bites: 0,
    hooked: 0,
    landed: { tilapia: 0, common_carp: 0, grass_carp: 0 },
    missEarly: 0,
    missLate: 0,
    baitStolen: 0,
    noFish: 0,
    lineBreaks: 0,
    hookLost: 0,
    timeToFirstCatchS: null,
    fights: [],
  };

  private started = false;
  private lastBehavior = '';

  constructor(private readonly rng: Rng) {}

  floatPose(): FloatPose {
    if (this.phase === 'BITING' && this.bite) return floatPose(this.bite, this.biteTime);
    return { dy: 0, dx: 0, tilt: 0 };
  }

  step(input: GameInput, dt: number): void {
    this.phaseTime += dt;
    if (this.started) this.playTime += dt;
    if (this.phase !== 'FIGHTING' && Number.isFinite(input.dragDelta)) {
      this.dragN = clamp(this.dragN + input.dragDelta, 0, gear.maxDragN);
    }

    switch (this.phase) {
      case 'IDLE':
        if (input.pressed) this.enter('CHARGING');
        break;

      case 'CHARGING':
        this.castPower = Math.min(1, this.phaseTime / session.castChargeS);
        if (input.released || !input.down) {
          this.castDistance =
            session.castDistanceM[0] + (session.castDistanceM[1] - session.castDistanceM[0]) * this.castPower;
          this.started = true;
          this.stats.casts++;
          this.events.push('cast');
          this.enter('CASTING');
        }
        break;

      case 'CASTING':
        if (this.phaseTime >= session.castFlightS) {
          this.waitLeft = this.waitOverrideS ?? randRange(this.rng, session.waitS);
          this.events.push('splash');
          this.enter('WAITING');
        }
        break;

      case 'WAITING':
        if (input.pressed) {
          this.stats.noFish++;
          this.finish({ outcome: 'NO_FISH' });
          break;
        }
        this.waitLeft -= dt;
        if (this.waitLeft <= 0) this.startBite();
        break;

      case 'BITING':
        this.biteTime += dt;
        if (!this.bite || !this.hookedSpecies) break;
        if (input.pressed) {
          const strike = strikeAt(this.bite, this.biteTime);
          if (strike === 'HOOKED') this.startFight();
          else {
            if (strike === 'EARLY') this.stats.missEarly++;
            else this.stats.missLate++;
            this.events.push('miss');
            this.finish({ outcome: strike === 'EARLY' ? 'MISS_EARLY' : 'MISS_LATE' });
          }
        } else if (this.biteTime > this.bite.duration) {
          this.stats.baitStolen++;
          this.finish({ outcome: 'BAIT_STOLEN' });
        }
        break;

      case 'FIGHTING':
        this.stepFightPhase(input, dt);
        break;

      case 'RESULT':
        if (input.pressed && this.phaseTime >= session.resultMinS) {
          this.result = null;
          this.enter('IDLE');
        }
        break;
    }
  }

  private enter(phase: GamePhase): void {
    this.phase = phase;
    this.phaseTime = 0;
  }

  private finish(result: GameResult): void {
    this.result = result;
    this.fight = null;
    this.bite = null;
    this.enter('RESULT');
  }

  private startBite(): void {
    const sp = this.forcedSpecies
      ? species[this.forcedSpecies]
      : pickWeighted(
          this.rng,
          speciesList.map((s) => ({ weight: s.spawnWeight, sp: s })),
        ).sp;
    this.hookedSpecies = sp;
    this.hookedWeightKg = randRange(this.rng, sp.weightKg);
    this.bite = makeBiteScript(sp, this.rng);
    this.biteTime = 0;
    this.stats.bites++;
    this.enter('BITING');
  }

  private startFight(): void {
    const sp = this.hookedSpecies!;
    const fight = createFight(sp, this.hookedWeightKg, this.castDistance, fightCfg, this.rng);
    this.fight = { ...fight, dragN: this.dragN };
    this.lastBehavior = this.fight.behavior.name;
    this.stats.hooked++;
    this.events.push('hookset');
    this.enter('FIGHTING');
  }

  private stepFightPhase(input: GameInput, dt: number): void {
    const sp = this.hookedSpecies;
    if (!this.fight || !sp) return;
    const next = stepFight(this.fight, { reel: input.down, dragDelta: input.dragDelta }, dt, this.rng, sp, fightCfg);
    this.fight = next;
    this.dragN = next.dragN;

    if (next.behavior.name !== this.lastBehavior) {
      if (next.behavior.name === 'TELL') this.events.push('boltTell');
      if (next.behavior.name === 'BOLT') this.events.push('bolt');
      this.lastBehavior = next.behavior.name;
    }

    if (next.phase === 'FIGHTING') return;

    const outcome: Outcome = next.phase;
    const record: FightRecord = {
      speciesId: sp.id,
      weightKg: next.weightKg,
      outcome,
      fightS: next.time,
    };
    this.stats.fights.push(record);
    if (outcome === 'LANDED') {
      this.stats.landed[sp.id]++;
      if (this.stats.timeToFirstCatchS === null) this.stats.timeToFirstCatchS = this.playTime;
      this.events.push('landed');
    } else if (outcome === 'LINE_BREAK') {
      this.stats.lineBreaks++;
      this.events.push('lineBreak');
    } else {
      this.stats.hookLost++;
      this.events.push('hookLost');
    }
    const last = next;
    this.finish({
      outcome,
      speciesId: sp.id,
      weightKg: last.weightKg,
      fightS: last.time,
      breakCause: last.breakCause,
    });
    // Keep the final fight state around so the presenter can show where it ended.
    this.fight = last;
  }
}
