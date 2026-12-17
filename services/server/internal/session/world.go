package session

import (
	"fmt"
	"math"

	"github.com/ufj/server/internal/gamedata"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/weather"
)

// worldSetup is what every room of the process shares about time of day and
// weather (docs/design/phase-6-day-night-weather.md section 3): the clock in
// ticks, the origin of the day and the weather chain. The Manager builds it
// once from the game data; tests build it with the same function.
type worldSetup struct {
	clock       gamedata.ClockTicks
	originUnixS int64
	// weather is nil only in a room built without one (never by the
	// Manager); such a room sends no weather.
	weather      *weather.Model
	weatherBlend uint32
}

// newWorldSetup checks that the clock and the weather of the game data fit
// the tick rate and builds the weather model with the configured salt.
func newWorldSetup(data *gamedata.Data, cfg Config) (worldSetup, error) {
	clock, err := data.Fishing.WorldClock.Ticks(cfg.TickRateHz)
	if err != nil {
		return worldSetup{}, fmt.Errorf("game data does not fit the tick rate: %w", err)
	}
	wt, err := data.Fishing.Weather.Ticks(cfg.TickRateHz)
	if err != nil {
		return worldSetup{}, fmt.Errorf("game data does not fit the tick rate: %w", err)
	}
	model, err := weather.New(&data.Fishing.Weather, cfg.WeatherSalt)
	if err != nil {
		return worldSetup{}, err
	}
	for i := 0; i < model.States(); i++ {
		if weatherKind(model.Kind(i)) == ufjv1.WeatherKind_WEATHER_KIND_UNSPECIFIED {
			return worldSetup{}, fmt.Errorf("weather state %q has no WeatherKind in the protocol", model.Kind(i))
		}
	}
	return worldSetup{clock: clock, originUnixS: data.Fishing.WorldClock.OriginUnixS, weather: model, weatherBlend: wt.Blend}, nil
}

// weatherKind maps a weather state id of the game data onto the protocol.
func weatherKind(id string) ufjv1.WeatherKind {
	switch id {
	case "clear":
		return ufjv1.WeatherKind_WEATHER_KIND_CLEAR
	case "overcast":
		return ufjv1.WeatherKind_WEATHER_KIND_OVERCAST
	case "rain":
		return ufjv1.WeatherKind_WEATHER_KIND_RAIN
	}
	return ufjv1.WeatherKind_WEATHER_KIND_UNSPECIFIED
}

// startWorld sets the clock and the weather of a new room from wall time
// (r.now). Called once by newRoom, at tick 0, before the pond is built.
func (r *room) startWorld(ws worldSetup) {
	r.clock = newWorldClock(ws.clock, ws.originUnixS, r.cfg.TickRateHz, r.now(), r.tick)
	r.clockEvery = uint64(max(1, math.Round(r.cfg.ClockCheckEvery.Seconds()*float64(r.cfg.TickRateHz))))
	r.clockCheckedAt = r.tick
	r.weather, r.weatherBlend = ws.weather, ws.weatherBlend
	if r.weather == nil || r.clock.wire() == nil {
		return
	}
	unixNs := r.clock.unixNs(r.tick)
	s := r.weather.At(r.zone.ID, floorDiv(unixNs, nsPerSecond))
	prev := r.weather.At(r.zone.ID, s.StartUnixS-1)
	r.wslot, r.wslotAbs = s, r.weather.Abs(s)
	r.wstate = r.weatherWire(s, prev, unixNs)
}

// stepWorld runs at the top of every tick, rooms without players included:
// it re-anchors the clock to wall time every clockEvery ticks and moves the
// weather on when its slot number grows. It returns the frames to broadcast
// before anything else of the tick: WorldClock when the clock was
// re-anchored, WeatherChanged when the weather the client draws changed.
func (r *room) stepWorld() [][]byte {
	var frames [][]byte
	if r.tick-r.clockCheckedAt >= r.clockEvery {
		r.clockCheckedAt = r.tick
		if r.clock.check(r.now(), r.tick) {
			r.counters.clockResyncs++
			frames = append(frames, r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_WorldClock{WorldClock: r.clock.wire()}}))
		}
	}
	if r.weather == nil || r.wstate == nil {
		return frames
	}
	unixNs := r.clock.unixNs(r.tick)
	unixS := floorDiv(unixNs, nsPerSecond)
	// The slot number never goes back, even when a re-anchor moved the
	// clock back by a fraction of a second across a slot boundary. Several
	// slots at once (a stalled room) take the weather of the slot now: At
	// is a function of time alone.
	abs := r.weather.AbsAt(unixS)
	if abs <= r.wslotAbs {
		return frames
	}
	s := r.weather.At(r.zone.ID, unixS)
	prev := r.wslot
	r.wslot, r.wslotAbs = s, abs
	if s.State == prev.State && s.Intensity == prev.Intensity {
		return frames
	}
	r.wstate = r.weatherWire(s, prev, unixNs)
	if r.pt != nil {
		r.ptWeatherChanged()
	}
	return append(frames, r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_WeatherChanged{
		WeatherChanged: &ufjv1.WeatherChanged{State: r.wstate},
	}}))
}

// weatherWire is slot s as sent to clients, blending from the state the
// clients drew before (from). since_tick is the server tick at which the
// slot began, clamped at 0: in a room younger than the slot the blend is
// long over, so the state is sent as already reached (from = s, blend 0).
func (r *room) weatherWire(s, from weather.Slot, unixNs int64) *ufjv1.WeatherState {
	elapsedNs := max(0, unixNs-s.StartUnixS*nsPerSecond)
	elapsed := elapsedNs / nsPerSecond * int64(r.cfg.TickRateHz)
	elapsed += elapsedNs % nsPerSecond * int64(r.cfg.TickRateHz) / nsPerSecond
	w := &ufjv1.WeatherState{
		Kind:          weatherKind(r.weather.Kind(s.State)),
		Intensity:     float32(s.Intensity),
		BlendTicks:    r.weatherBlend,
		FromKind:      weatherKind(r.weather.Kind(from.State)),
		FromIntensity: float32(from.Intensity),
	}
	if since := int64(r.tick) - elapsed; since >= 0 {
		w.SinceTick = uint64(since)
		return w
	}
	w.SinceTick, w.BlendTicks = 0, 0
	w.FromKind, w.FromIntensity = w.Kind, w.Intensity
	return w
}

// floorDiv is a / b rounded towards minus infinity, for b > 0.
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}
