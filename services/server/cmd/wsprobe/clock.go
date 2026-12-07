package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"time"

	"github.com/ufj/server/internal/gamedata"
)

var dataDir = flag.String("data", "../../packages/game-data/data", "clock: game data directory, for the period names (only startFrac is used, so the real data also names the periods of the short-day fixture)")

// clockScenario joins one client that stands still and prints the world
// clock and the weather as a client sees them: the Welcome's WorldClock and
// WeatherState, every WorldClock re-anchor and WeatherChanged, and every
// change of period computed the way the client does it,
// (day_phase_ticks + (server_tick - ref_tick)) mod day_ticks. The server
// never sends the name of a period; the probe derives it from startFrac in
// the game data. Run it against `make server-short-day` with -duration 130s
// to see a whole day.
func clockScenario(ctx context.Context) error {
	data, err := gamedata.Load(*dataDir)
	if err != nil {
		return fmt.Errorf("game data for period names: %w", err)
	}
	periods := data.Fishing.WorldClock.Periods
	c, err := mustJoin(ctx, "Clock")
	if err != nil {
		return err
	}
	w := c.welcome
	clock := w.GetWorldClock()
	if clock == nil || clock.GetDayTicks() == 0 {
		return errors.New("the Welcome carries no world clock")
	}
	if w.GetWeather() == nil {
		return errors.New("the Welcome carries no weather")
	}
	hz := float64(w.GetTickRateHz())
	fmt.Printf("welcome: server_tick %d, world_clock %v (day %.0f s)\n", w.GetServerTick(), clock, float64(clock.GetDayTicks())/hz)
	fmt.Printf("welcome: weather %v\n", w.GetWeather())

	runCtx, stop := context.WithTimeout(ctx, *duration)
	defer stop()
	go sendInputs(runCtx, c, 0, 0, false)

	periodOf := func(tick uint64) (int, float64) {
		since := uint64(0)
		if tick > clock.GetRefTick() {
			since = tick - clock.GetRefTick()
		}
		phase := (uint64(clock.GetDayPhaseTicks()) + since%uint64(clock.GetDayTicks())) % uint64(clock.GetDayTicks())
		frac := float64(phase) / float64(clock.GetDayTicks())
		i := 0
		for j, p := range periods {
			if p.StartFrac <= frac {
				i = j
			}
		}
		return i, frac
	}
	began := time.Now()
	last := -1
	seen := map[string]bool{}
	resyncs, changes := 0, 0
	var lastTick uint64
	for {
		msg, err := c.recv(runCtx)
		if err != nil {
			if runCtx.Err() != nil {
				break
			}
			return err
		}
		switch {
		case msg.GetWorldClock() != nil:
			clock = msg.GetWorldClock()
			resyncs++
			fmt.Printf("%6.1f s  WorldClock re-anchor %v\n", time.Since(began).Seconds(), clock)
		case msg.GetWeatherChanged() != nil:
			changes++
			fmt.Printf("%6.1f s  WeatherChanged %v\n", time.Since(began).Seconds(), msg.GetWeatherChanged().GetState())
		case msg.GetSnapshot() != nil:
			lastTick = msg.GetSnapshot().GetServerTick()
			if i, frac := periodOf(lastTick); i != last {
				last = i
				seen[periods[i].ID] = true
				fmt.Printf("%6.1f s  tick %d phase %.4f of the day: %s\n", time.Since(began).Seconds(), lastTick, frac, periods[i].ID)
			}
		}
	}
	_, frac := periodOf(lastTick)
	fmt.Printf("done after %.0f s: last tick %d (phase %.4f), periods seen %d of %d, WorldClock re-anchors %d, WeatherChanged %d\n",
		time.Since(began).Seconds(), lastTick, frac, len(seen), len(periods), resyncs, changes)
	_ = c.ws.CloseNow()
	return nil
}
