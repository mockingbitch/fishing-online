import { CLEAR_WEATHER, WorldClockView, type ClockAnchor, type WeatherAnchor } from '../game/world/sky/worldTime';

/**
 * Time of day and weather of the joined zone, as the server announced them (Welcome,
 * WorldClock, WeatherChanged). The scene reads it every frame; nothing here goes
 * through React. Kept after a disconnect, so the sky does not jump back to noon while
 * reconnecting; a new Welcome replaces it.
 */
export class WorldState {
  readonly clock = new WorldClockView();
  weather: WeatherAnchor = CLEAR_WEATHER;
  /** Counts announcements, for diagnostics. */
  clockFrames = 0;
  weatherFrames = 0;
  /** Counts Welcomes: a new count means a new room (perhaps a restarted server with its own ticks). */
  resets = 0;

  /** A Welcome: the zone's clock (null from an older server: noon) and weather. */
  reset(clock: ClockAnchor | null, weather: WeatherAnchor): void {
    this.clock.reset(clock);
    this.weather = weather;
    this.resets++;
  }

  clockChanged(clock: ClockAnchor): void {
    this.clock.update(clock);
    this.clockFrames++;
  }

  weatherChanged(weather: WeatherAnchor): void {
    this.weather = weather;
    this.weatherFrames++;
  }
}
