import { describe, expect, it } from 'vitest';
import { session, SIM_DT } from './config';
import { Game, type GameInput } from './game';
import { createRng } from './sim/rng';

const none: GameInput = { down: false, pressed: false, released: false, dragDelta: 0 };
const press: GameInput = { down: true, pressed: true, released: false, dragDelta: 0 };
const hold: GameInput = { down: true, pressed: false, released: false, dragDelta: 0 };
const release: GameInput = { down: false, pressed: false, released: true, dragDelta: 0 };

function newGame(speciesId: 'tilapia' | 'common_carp' | 'grass_carp' = 'common_carp', seed = 3) {
  const game = new Game(createRng(seed));
  game.forcedSpecies = speciesId;
  game.waitOverrideS = 0.5;
  return game;
}

function run(game: Game, input: GameInput, seconds: number, until?: () => boolean) {
  const steps = Math.round(seconds / SIM_DT);
  for (let i = 0; i < steps; i++) {
    if (until?.()) return;
    game.step(input, SIM_DT);
  }
}

/** Casts and steps until the float is in the water. */
function cast(game: Game) {
  game.step(press, SIM_DT);
  run(game, hold, 0.6);
  game.step(release, SIM_DT);
  expect(game.phase).toBe('CASTING');
  run(game, none, session.castFlightS + 0.1, () => game.phase === 'WAITING');
  expect(game.phase).toBe('WAITING');
}

function toBite(game: Game) {
  cast(game);
  run(game, none, 5, () => game.phase === 'BITING');
  expect(game.phase).toBe('BITING');
}

describe('session flow', () => {
  it('cast power sets the distance and the cast is counted', () => {
    const game = newGame();
    cast(game);
    expect(game.stats.casts).toBe(1);
    expect(game.castDistance).toBeGreaterThan(session.castDistanceM[0]);
    expect(game.castDistance).toBeLessThanOrEqual(session.castDistanceM[1]);
  });

  it('striking with no fish ends the cast', () => {
    const game = newGame();
    game.waitOverrideS = 30;
    cast(game);
    game.step(press, SIM_DT);
    expect(game.phase).toBe('RESULT');
    expect(game.result?.outcome).toBe('NO_FISH');
    expect(game.stats.noFish).toBe(1);
  });

  it('striking before the window is a miss', () => {
    const game = newGame();
    toBite(game);
    game.step(press, SIM_DT);
    expect(game.result?.outcome).toBe('MISS_EARLY');
    expect(game.stats.missEarly).toBe(1);
    expect(game.fight).toBeNull();
  });

  it('striking after the window is a miss', () => {
    const game = newGame();
    toBite(game);
    run(game, none, 20, () => game.biteTime > game.bite!.windowEnd + 0.05);
    expect(game.phase).toBe('BITING');
    game.step(press, SIM_DT);
    expect(game.result?.outcome).toBe('MISS_LATE');
    expect(game.stats.missLate).toBe(1);
  });

  it('never striking loses the bait', () => {
    const game = newGame();
    toBite(game);
    run(game, none, 20, () => game.phase === 'RESULT');
    expect(game.result?.outcome).toBe('BAIT_STOLEN');
    expect(game.stats.baitStolen).toBe(1);
  });

  it('striking inside the window starts a fight with the chosen drag', () => {
    const game = newGame();
    game.step({ ...none, dragDelta: 4 }, SIM_DT);
    const drag = game.dragN;
    toBite(game);
    run(game, none, 20, () => game.biteTime >= game.bite!.windowStart + 0.05);
    game.step(press, SIM_DT);
    expect(game.phase).toBe('FIGHTING');
    expect(game.fight?.dragN).toBe(drag);
    expect(game.stats.hooked).toBe(1);
    expect(game.events).toContain('hookset');
  });

  it('a fight that is abandoned ends, is recorded, and the next cast works', () => {
    const game = newGame('tilapia');
    toBite(game);
    run(game, none, 20, () => game.biteTime >= game.bite!.windowStart + 0.05);
    game.step(press, SIM_DT);
    expect(game.phase).toBe('FIGHTING');
    run(game, none, 60, () => game.phase === 'RESULT');
    expect(game.result?.outcome).toBe('HOOK_LOST');
    expect(game.stats.hookLost).toBe(1);
    expect(game.stats.fights).toHaveLength(1);
    expect(game.stats.timeToFirstCatchS).toBeNull();

    // The result screen ignores a press that comes too early, then returns to idle.
    game.step(press, SIM_DT);
    expect(game.phase).toBe('RESULT');
    run(game, none, session.resultMinS + 0.1);
    game.step(press, SIM_DT);
    expect(game.phase).toBe('IDLE');
    expect(game.result).toBeNull();
  });

  it('landing a fish records the time to the first catch', () => {
    const game = newGame('tilapia', 4);
    for (let attempt = 0; attempt < 6 && game.stats.timeToFirstCatchS === null; attempt++) {
      toBite(game);
      run(game, none, 20, () => game.biteTime >= game.bite!.windowStart + 0.05);
      game.step(press, SIM_DT);
      run(game, hold, 120, () => game.phase === 'RESULT');
      run(game, none, session.resultMinS + 0.1);
      game.step(press, SIM_DT);
      game.step(release, SIM_DT);
      run(game, none, 0.1);
    }
    expect(game.stats.landed.tilapia).toBeGreaterThan(0);
    expect(game.stats.timeToFirstCatchS).toBeGreaterThan(0);
    expect(game.stats.timeToFirstCatchS!).toBeLessThanOrEqual(game.playTime);
  });
});
