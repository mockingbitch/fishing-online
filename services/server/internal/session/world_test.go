package session

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/weather"
)

// worldRig is a lake room whose wall clock is start + its tick + skew, so a
// test can put it anywhere in the day and the weather, and push wall time
// away from the ticks.
type worldRig struct {
	data  *gamedata.Data
	ws    worldSetup
	r     *room
	start time.Time
	skew  time.Duration
}

func newWorldRig(t *testing.T, start time.Time, mutate func(*Config)) *worldRig {
	t.Helper()
	g := &worldRig{data: loadData(t), start: start}
	cfg := DefaultConfig()
	cfg.NewRand = countingStreams(1)
	if mutate != nil {
		mutate(&cfg)
	}
	cfg.Now = func() time.Time {
		var tick uint64
		if g.r != nil {
			tick = g.r.tick
		}
		return tickTime(g.start, tick).Add(g.skew)
	}
	fishCfg, err := fishing.NewConfig(g.data, lakeID, cfg.TickRateHz)
	if err != nil {
		t.Fatal(err)
	}
	g.ws = mustWorld(t, g.data, cfg)
	g.r = newRoom(g.data.Zones[lakeID], fishCfg, mustPond(g.data), g.ws, cfg, quietLogger)
	g.r.dataHash = g.data.Hash
	return g
}

func kindOf(m *weather.Model, s weather.Slot) ufjv1.WeatherKind { return weatherKind(m.Kind(s.State)) }

// findBoundary returns the start of the first weather slot at or after
// `from` whose state compared with the slot before satisfies want.
func findBoundary(t *testing.T, m *weather.Model, from int64, want func(prev, next weather.Slot) bool) int64 {
	t.Helper()
	s := m.At(lakeID, from)
	for i := 0; i < 144*30; i++ {
		next := m.Next(lakeID, s)
		if want(s, next) {
			return next.StartUnixS
		}
		s = next
	}
	t.Fatal("no such weather boundary in 30 days")
	return 0
}

func ofKind[T any](msgs []*ufjv1.ServerMessage, get func(*ufjv1.ServerMessage) *T) []*T {
	var out []*T
	for _, m := range msgs {
		if v := get(m); v != nil {
			out = append(out, v)
		}
	}
	return out
}

// Join and resume send the same clock and weather; a room created in the
// middle of a weather slot sends it as already reached.
func TestWelcomeCarriesClockAndWeather(t *testing.T) {
	data := loadData(t)
	start := testStart(t, data)
	g := newWorldRig(t, start, nil)
	ct := g.ws.clock
	req := joinReq("Ana")
	peer := NewPeer(256)
	if _, _, reason, ok := g.r.join(req, peer); !ok {
		t.Fatal(reason)
	}
	w := drain(t, peer)[0].GetWelcome()
	wantClock := &ufjv1.WorldClock{RefTick: 0, DayPhaseTicks: ct.Midday, DayTicks: ct.Day}
	if !proto.Equal(w.GetWorldClock(), wantClock) {
		t.Fatalf("world clock %v, want %v", w.GetWorldClock(), wantClock)
	}
	slot := g.ws.weather.At(lakeID, start.Unix())
	if start.Unix() == slot.StartUnixS {
		t.Fatal("test bug: testStart is on a slot boundary")
	}
	ws := w.GetWeather()
	if ws.GetKind() != kindOf(g.ws.weather, slot) || ws.GetIntensity() != float32(slot.Intensity) || ws.GetSinceTick() != 0 ||
		ws.GetBlendTicks() != 0 || ws.GetFromKind() != ws.GetKind() || ws.GetFromIntensity() != ws.GetIntensity() {
		t.Fatalf("weather of a room created mid-slot: %v (slot %+v)", ws, slot)
	}
	for i := 0; i < 90; i++ {
		g.r.step()
	}
	drain(t, peer)
	// The phase given to the pond turns with the ticks.
	if got, want := g.r.clock.phaseS(g.r.tick), float64(ct.Midday)/TickRateHz+3; got != want {
		t.Fatalf("phase after 90 ticks %g, want %g", got, want)
	}
	again := NewPeer(256)
	if _, _, reason, ok := g.r.join(req, again); !ok {
		t.Fatal(reason)
	}
	rw := drain(t, again)[0].GetWelcome()
	if !rw.GetResumed() || !proto.Equal(rw.GetWorldClock(), wantClock) || !proto.Equal(rw.GetWeather(), ws) {
		t.Fatalf("resume welcome: resumed %v clock %v weather %v", rw.GetResumed(), rw.GetWorldClock(), rw.GetWeather())
	}
}

// A room created exactly at the start of a slot blends from the slot before.
func TestRoomCreatedAtSlotStart(t *testing.T) {
	data := loadData(t)
	ws := mustWorld(t, data, DefaultConfig())
	at := findBoundary(t, ws.weather, testStart(t, data).Unix(), func(p, n weather.Slot) bool { return p.State != n.State })
	g := newWorldRig(t, time.Unix(at, 0), nil)
	prev, cur := ws.weather.At(lakeID, at-1), ws.weather.At(lakeID, at)
	_, peer := mustJoin(t, g.r, "Ana")
	w := drain(t, peer)[0].GetWelcome().GetWeather()
	if w.GetSinceTick() != 0 || w.GetBlendTicks() != ws.weatherBlend || w.GetKind() != kindOf(ws.weather, cur) || w.GetFromKind() != kindOf(ws.weather, prev) ||
		w.GetFromIntensity() != float32(prev.Intensity) {
		t.Fatalf("weather at a slot start: %v, want from %v to %v over %d ticks", w, kindOf(ws.weather, prev), kindOf(ws.weather, cur), ws.weatherBlend)
	}
}

// At a slot boundary that changes the weather, WeatherChanged is the first
// message of the tick, says when the slot began and what it blends from;
// a boundary that changes nothing sends nothing; an empty room moves on too.
func TestWeatherChangesAtSlotBoundary(t *testing.T) {
	data := loadData(t)
	ws := mustWorld(t, data, DefaultConfig())
	m := ws.weather
	from := testStart(t, data).Unix()
	change := findBoundary(t, m, from, func(p, n weather.Slot) bool { return p.State != n.State })
	same := findBoundary(t, m, from, func(p, n weather.Slot) bool { return p.State == n.State && p.Intensity == n.Intensity })

	t.Run("change", func(t *testing.T) {
		g := newWorldRig(t, time.Unix(change-10, 0), nil)
		_, peer := mustJoin(t, g.r, "Ana")
		drain(t, peer)
		for tick := 1; tick <= 300; tick++ {
			g.r.step()
			msgs := drain(t, peer)
			got := ofKind(msgs, (*ufjv1.ServerMessage).GetWeatherChanged)
			if tick < 300 {
				if len(got) != 0 {
					t.Fatalf("tick %d: weather changed before the boundary", tick)
				}
				continue
			}
			if len(got) != 1 || msgs[0].GetWeatherChanged() == nil {
				t.Fatalf("boundary tick: %d WeatherChanged, first message %v", len(got), msgs[0])
			}
			s, prev := m.At(lakeID, change), m.At(lakeID, change-1)
			want := &ufjv1.WeatherState{Kind: kindOf(m, s), Intensity: float32(s.Intensity), SinceTick: 300, BlendTicks: ws.weatherBlend,
				FromKind: kindOf(m, prev), FromIntensity: float32(prev.Intensity)}
			if !proto.Equal(got[0].GetState(), want) {
				t.Fatalf("WeatherChanged %v, want %v", got[0].GetState(), want)
			}
		}
		// A late joiner gets the same state.
		_, late := mustJoin(t, g.r, "Bea")
		if w := drain(t, late)[0].GetWelcome().GetWeather(); w.GetSinceTick() != 300 || w.GetFromKind() == w.GetKind() {
			t.Fatalf("late joiner's weather %v", w)
		}
	})

	t.Run("no change", func(t *testing.T) {
		g := newWorldRig(t, time.Unix(same-10, 0), nil)
		_, peer := mustJoin(t, g.r, "Ana")
		drain(t, peer)
		for tick := 1; tick <= 330; tick++ {
			g.r.step()
			if got := ofKind(drain(t, peer), (*ufjv1.ServerMessage).GetWeatherChanged); len(got) != 0 {
				t.Fatalf("tick %d: WeatherChanged %v although the state did not change", tick, got[0])
			}
		}
		if g.r.wslotAbs != m.AbsAt(same) {
			t.Fatalf("slot %d, want %d", g.r.wslotAbs, m.AbsAt(same))
		}
	})

	t.Run("empty room", func(t *testing.T) {
		g := newWorldRig(t, time.Unix(change-10, 0), nil)
		for tick := 1; tick <= 330; tick++ {
			g.r.step()
		}
		_, peer := mustJoin(t, g.r, "Ana")
		w := drain(t, peer)[0].GetWelcome().GetWeather()
		if w.GetKind() != kindOf(m, m.At(lakeID, change)) || w.GetSinceTick() != 300 {
			t.Fatalf("joiner of an empty room got %v", w)
		}
	})
}

// The clock is compared with wall time every ClockCheckEvery; a drift of
// 0.5 s re-anchors it and WorldClock is the first message of that tick. The
// weather slot number never goes back, even when the clock does.
func TestClockResyncAndWeatherNeverGoesBack(t *testing.T) {
	data := loadData(t)
	ws := mustWorld(t, data, DefaultConfig())
	change := findBoundary(t, ws.weather, testStart(t, data).Unix(), func(p, n weather.Slot) bool { return p.State != n.State })
	g := newWorldRig(t, time.Unix(change-1, 0), func(c *Config) { c.ClockCheckEvery = time.Second })
	_, peer := mustJoin(t, g.r, "Ana")
	drain(t, peer)
	step := func() []*ufjv1.ServerMessage {
		g.r.step()
		return drain(t, peer)
	}
	for i := 0; i < 30; i++ { // tick 30: the slot changes, and the clock is checked (in step)
		msgs := step()
		if i == 29 && len(ofKind(msgs, (*ufjv1.ServerMessage).GetWeatherChanged)) != 1 {
			t.Fatal("no WeatherChanged at the boundary")
		}
		if len(ofKind(msgs, (*ufjv1.ServerMessage).GetWorldClock)) != 0 {
			t.Fatal("WorldClock without drift")
		}
	}
	// Wall time falls 2 s behind the ticks: the next check re-anchors.
	g.skew = -2 * time.Second
	var resync *ufjv1.WorldClock
	for i := 0; i < 30 && resync == nil; i++ {
		msgs := step()
		if wc := ofKind(msgs, (*ufjv1.ServerMessage).GetWorldClock); len(wc) > 0 {
			if msgs[0].GetWorldClock() == nil {
				t.Fatalf("WorldClock is not the first message of its tick: %v", msgs[0])
			}
			resync = wc[0]
		}
		if len(ofKind(msgs, (*ufjv1.ServerMessage).GetWeatherChanged)) != 0 {
			t.Fatal("the weather went back with the clock")
		}
	}
	if resync == nil || resync.GetRefTick() != g.r.tick {
		t.Fatalf("no re-anchor after a 2 s drift: %v", resync)
	}
	if want := newWorldClock(ws.clock, 0, TickRateHz, tickTime(g.start, g.r.tick).Add(g.skew), g.r.tick).phaseTicks(g.r.tick); resync.GetDayPhaseTicks() != want {
		t.Fatalf("re-anchored at phase %d, wall time says %d", resync.GetDayPhaseTicks(), want)
	}
	// Back over the boundary: the slot is the same one, nothing is sent.
	for i := 0; i < 90; i++ {
		if msgs := step(); len(ofKind(msgs, (*ufjv1.ServerMessage).GetWeatherChanged)) != 0 {
			t.Fatal("WeatherChanged again for a slot already reached")
		}
	}
	if g.r.counters.clockResyncs != 1 {
		t.Fatalf("%d re-anchors, want 1", g.r.counters.clockResyncs)
	}
}

// D7: the weather does not reach the fish. Two rooms with the same streams
// and different weather salts send the same frames apart from the weather.
func TestWeatherDoesNotChangeFish(t *testing.T) {
	data := loadData(t)
	ws := mustWorld(t, data, DefaultConfig())
	// Start just before a weather change, so the two salts really differ
	// during the run.
	start := time.Unix(findBoundary(t, ws.weather, testStart(t, data).Unix(), func(p, n weather.Slot) bool { return p.State != n.State })-30, 0)
	play := func(salt string) ([][]byte, []*ufjv1.WeatherState) {
		g := newWorldRig(t, start, func(c *Config) { c.WeatherSalt = []byte(salt) })
		ids := make([]uint32, 3)
		peers := make([]*Peer, 3)
		for i := range ids {
			ids[i], peers[i] = mustJoin(t, g.r, "Angler")
		}
		var frames [][]byte
		var weathers []*ufjv1.WeatherState
		for tick := 0; tick < 30*TickRateHz*4; tick++ {
			for i, id := range ids {
				if g.r.find(id).angler.View().Phase == fishing.PhaseIdle && tick%90 == 0 {
					g.r.fish(id, FishCommand{Kind: FishCast, Yaw: float64(i-1) * 0.4, Power: 0.3 + 0.3*float64(i)})
				}
				if g.r.find(id).angler.View().Phase == fishing.PhaseBiting {
					g.r.fish(id, FishCommand{Kind: FishStrike})
				}
			}
			g.r.step()
			for {
				select {
				case f := <-peers[0].Out():
					msg := &ufjv1.ServerMessage{}
					if err := proto.Unmarshal(f, msg); err != nil {
						t.Fatal(err)
					}
					switch {
					case msg.GetWeatherChanged() != nil:
						weathers = append(weathers, msg.GetWeatherChanged().GetState())
						continue
					case msg.GetWelcome() != nil:
						weathers = append(weathers, msg.GetWelcome().GetWeather())
						msg.GetWelcome().Weather = nil
						f, _ = proto.Marshal(msg)
					}
					frames = append(frames, f)
				default:
					goto drained
				}
			}
		drained:
			for _, p := range peers[1:] {
				drain(t, p)
			}
		}
		return frames, weathers
	}
	a, wa := play("salt-one")
	b, wb := play("salt-two")
	if reflect.DeepEqual(wa, wb) {
		t.Fatal("test bug: the two salts gave the same weather")
	}
	if len(a) != len(b) {
		t.Fatalf("%d frames with one salt, %d with the other", len(a), len(b))
	}
	bites := 0
	for i := range a {
		if string(a[i]) != string(b[i]) {
			t.Fatalf("frame %d differs between the salts", i)
		}
		msg := &ufjv1.ServerMessage{}
		_ = proto.Unmarshal(a[i], msg)
		if msg.GetBiteSignal() != nil {
			bites++
		}
	}
	if bites == 0 {
		t.Fatal("no bite in the run; the comparison says nothing about fish")
	}
}

func TestNewManagerChecksClockAndWeather(t *testing.T) {
	cases := []struct {
		name    string
		change  func(d *gamedata.Data, c *Config)
		wantErr string
	}{
		{"clock blend not whole ticks", func(d *gamedata.Data, _ *Config) { d.Fishing.WorldClock.BlendS = 120.01 }, "worldClock.blendS"},
		{"weather blend not whole ticks", func(d *gamedata.Data, _ *Config) { d.Fishing.Weather.BlendS = 90.01 }, "weather.blendS"},
		{"empty salt", func(_ *gamedata.Data, c *Config) { c.WeatherSalt = nil }, "WeatherSalt"},
		{"clock never checked", func(_ *gamedata.Data, c *Config) { c.ClockCheckEvery = 0 }, "ClockCheckEvery"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data := loadData(t)
			cfg := DefaultConfig()
			c.change(data, &cfg)
			_, err := NewManager(t.Context(), data, cfg, quietLogger)
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantErr)
			}
		})
	}
}

// Every weather state of the game data has a protocol kind.
func TestWeatherKindsMapOntoTheProtocol(t *testing.T) {
	for _, id := range gamedata.WeatherKinds {
		if weatherKind(id) == ufjv1.WeatherKind_WEATHER_KIND_UNSPECIFIED {
			t.Errorf("%s has no WeatherKind", id)
		}
	}
	if weatherKind("snow") != ufjv1.WeatherKind_WEATHER_KIND_UNSPECIFIED {
		t.Error("unknown state mapped")
	}
}
