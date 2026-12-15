import type { WorldState } from '../../../net/worldState';
import { createWeatherMix, weatherMix, type WeatherMix } from './worldTime';

/**
 * Which time of day and weather the sky draws this frame, from the server's WorldState and
 * the drawing clock of the server's ticks.
 *
 * After a new Welcome (a reconnect, perhaps to a restarted server whose ticks start again
 * at 1) the last known tick belongs to the old room: put against the new clock it gives
 * any phase at all. So from a Welcome on, the sky stays where it was drawn (`settled`
 * false: no new sky probe either) until the drawing clock has a tick of the new room.
 * Without a session the sky also stays as it was.
 */
export class SkyClock {
  dayFrac: number;
  readonly weather: WeatherMix = createWeatherMix();
  /** False while the drawing clock has no tick of the current room: hold the sky and its probe. */
  settled = false;
  private tick = Number.NaN;
  private resets = -1;

  constructor(initialDayFrac: number) {
    this.dayFrac = initialDayFrac;
  }

  /**
   * @param tickNow the server tick now on the drawing clock, NaN while it has no sample of this session
   * @param noonFrac what to draw before any clock
   */
  update(world: WorldState, tickNow: number, noonFrac: number): void {
    if (world.resets !== this.resets) {
      this.resets = world.resets;
      // The old room's tick means nothing against the new clock.
      this.tick = Number.NaN;
    }
    // Within one room the server's tick only grows, but the drawing clock may step back a little
    // (a late snapshot nudges or snaps its offset, a loaded server most of all). The sky holds
    // until the clock catches up, so a period boundary does not flip back and forth.
    if (Number.isFinite(tickNow) && !(tickNow < this.tick)) this.tick = tickNow;
    if (!Number.isFinite(this.tick)) {
      // Before any clock at all (first start, older server) noon is right; otherwise hold what is drawn.
      if (!world.clock.hasClock && world.resets === 0) this.dayFrac = noonFrac;
      this.settled = world.resets === 0;
      return;
    }
    this.settled = true;
    this.dayFrac = world.clock.dayFrac(this.tick, noonFrac);
    weatherMix(world.weather, this.tick, this.weather);
  }
}
