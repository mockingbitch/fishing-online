package session

import (
	"math"

	"github.com/ufj/server/internal/fish"
	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/playtest"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
)

// PlaytestSink receives the playtest events of the rooms. Record must not
// block: it is called on the tick. *playtest.Recorder implements it.
//
// Every hook below runs only when the room's sink is set (r.pt != nil), so
// a server without PLAYTEST_RECORD_DIR builds no event. The hooks only read
// room state: they never draw from a random stream, never make an id and
// never change what is sent to a client. Tests run with the recorder on and
// off and compare every frame: TestPlaytestRecorderGolden (the float golden
// trace) and TestPlaytestRecorderLeavesFramesAlone (bottom fishing, and the
// snakehead fixture with its owner-only missed species).
type PlaytestSink interface {
	Record(ev playtest.Event) bool
}

// ptTrackEveryS is how often every player's position is recorded.
const ptTrackEveryS = 5

// ptMaxClientString bounds a client-supplied string put into an event.
const ptMaxClientString = 64

// biteWindower is the optional part of an angler the recorder reads after a
// bite starts (*fishing.Angler has it; test anglers need not).
type biteWindower interface {
	BiteWindow() (startS, endS, durationS float64, ok bool)
	BiteSignalStart() (float64, bool)
}

// ptStamp takes the wall time of the events that follow. step calls it
// once per tick; joins and leaves outside the tick call it themselves.
func (r *room) ptStamp() { r.ptNowMs = r.now().UnixMilli() }

// ptEvent records one event of the room, of player p when p is not nil.
func (r *room) ptEvent(ev string, p *player, d any) {
	e := playtest.Event{Ev: ev, TMs: r.ptNowMs, Tick: r.tick, Zone: r.zone.ID, Sess: r.ptSess, D: d}
	if p != nil {
		if p.ptUID == "" {
			p.ptUID = p.userID.String()
		}
		e.PID, e.UID, e.Cast = p.id, p.ptUID, p.ptCast
	}
	r.pt.Record(e)
}

// ptDayFrac is the phase of the shared day in [0, 1), -1 without a clock.
func (r *room) ptDayFrac() float64 {
	if r.clock.dayTicks == 0 {
		return -1
	}
	return float64(r.clock.phaseTicks(r.tick)) / float64(r.clock.dayTicks)
}

// ptWeather is the weather slot the room is in: its state id and
// intensity; "" without weather.
func (r *room) ptWeather() (string, float64) {
	if r.weather == nil || r.wstate == nil {
		return "", 0
	}
	return r.weather.Kind(r.wslot.State), r.wslot.Intensity
}

func (r *room) ptRoomStart() {
	w, wi := r.ptWeather()
	r.ptEvent(playtest.EvRoomStart, nil, playtest.RoomStartData{
		MaxPlayers: r.zone.MaxPlayers, DayFrac: r.ptDayFrac(), Weather: w, WeatherInt: wi,
	})
}

func (r *room) ptJoin(p *player, resumed bool) {
	r.ptStamp()
	r.ptEvent(playtest.EvJoin, p, playtest.JoinData{Resumed: resumed, X: p.state.X, Z: p.state.Z, Players: len(r.players)})
}

func (r *room) ptLeave(p *player, reason CloseReason, removed bool) {
	r.ptEvent(playtest.EvLeave, p, playtest.LeaveData{Reason: reason.String(), Removed: removed})
}

func (r *room) ptCastAccepted(p *player, yaw, power float64, method string) {
	p.ptCast++
	w, wi := r.ptWeather()
	r.ptEvent(playtest.EvCast, p, playtest.CastData{
		Method: method, Bait: p.castBaitID, Yaw: yaw, Power: power, X: p.state.X, Z: p.state.Z,
		DayFrac: r.ptDayFrac(), Weather: w, WeatherInt: wi,
	})
}

func (r *room) ptCastRejected(p *player, reason ufjv1.CastRejected_Reason, method ufjv1.FishingMethod, baitID string) {
	if len(baitID) > ptMaxClientString {
		baitID = baitID[:ptMaxClientString]
	}
	r.ptEvent(playtest.EvCastRejected, p, playtest.CastRejectedData{
		Reason: reason.String(), Method: method.String(), Bait: baitID, X: p.state.X, Z: p.state.Z,
	})
}

func (r *room) ptFloatLanded(p *player, view fishing.View) {
	region := ""
	if i := r.zone.RegionAt(view.FloatX, view.FloatZ); i >= 0 && r.zone.Habitats != nil && i < len(r.zone.Habitats.Regions) {
		region = r.zone.Habitats.Regions[i].ID
	}
	shore := 0.0
	if c := r.zone.World.Channel; c != nil {
		_, n := c.Coords(view.FloatX, view.FloatZ)
		shore = math.Min(n, c.WidthM-n)
	} else {
		shore = r.zone.World.ShoreDistM(view.FloatX, view.FloatZ)
	}
	r.ptEvent(playtest.EvFloatLanded, p, playtest.FloatLandedData{FX: view.FloatX, FZ: view.FloatZ, Region: region, ShoreM: shore})
}

// ptBite records a bite the angler has just taken.
func (r *room) ptBite(p *player, bite fish.Bite) {
	d := playtest.BiteData{
		Species: bite.SpeciesID,
		WeightG: uint32(math.Round(bite.WeightKg * 1000)),
		Method:  string(p.angler.View().Method),
		Bait:    p.castBaitID,
		DayFrac: r.ptDayFrac(),
	}
	if bw, ok := p.angler.(biteWindower); ok {
		d.WinStartS, d.WinEndS, d.DurationS, _ = bw.BiteWindow()
		if s, ok := bw.BiteSignalStart(); ok {
			d.SignalS = &s
		}
	}
	d.Weather, d.WeatherInt = r.ptWeather()
	r.ptEvent(playtest.EvBite, p, d)
}

// ptStrike records a StrikeRequest about to be handed to the angler. The
// bite time is the one judgeStrike will read in this tick's Tick: the
// angler's phase ticks do not change between here and there.
func (r *room) ptStrike(p *player) {
	v := p.angler.View()
	d := playtest.StrikeData{Phase: v.Phase.String()}
	if v.Phase == fishing.PhaseBiting {
		t := float64(v.PhaseTicks) / float64(r.cfg.TickRateHz)
		d.BiteTS = &t
	}
	r.ptEvent(playtest.EvStrike, p, d)
}

func (r *room) ptResult(p *player, res fishing.Result, before fishing.Phase) {
	d := playtest.ResultData{
		Outcome:       res.Outcome.String(),
		Species:       res.SpeciesID,
		MissedSpecies: res.MissedSpeciesID,
		WeightG:       res.WeightG,
		Class:         r.weightClass(res),
		FightS:        float64(res.FightTicks) / float64(r.cfg.TickRateHz),
		Method:        string(res.Method),
		Bait:          p.castBaitID,
		PhaseBefore:   before.String(),
	}
	if res.Outcome == fishing.OutcomeLineBreak {
		d.BreakCause = wireBreakCause(res.BreakCause).String()
	}
	r.ptEvent(playtest.EvResult, p, d)
}

// ptTrack records every player's position every ptTrackEveryS seconds.
func (r *room) ptTrack() {
	every := uint64(ptTrackEveryS * r.cfg.TickRateHz)
	if every == 0 || r.tick%every != 0 {
		return
	}
	w, wi := r.ptWeather()
	df := r.ptDayFrac()
	for _, p := range r.players {
		r.ptEvent(playtest.EvTrack, p, playtest.TrackData{
			X: p.state.X, Z: p.state.Z, Phase: p.angler.View().Phase.String(), Present: p.present,
			DayFrac: df, Weather: w, WeatherInt: wi,
		})
	}
}

func (r *room) ptSign(s fish.Sign, kind ufjv1.SurfaceSign_Kind, to []uint32) {
	name := "unknown"
	switch kind {
	case ufjv1.SurfaceSign_KIND_DIMPLES:
		name = "dimples"
	case ufjv1.SurfaceSign_KIND_BUBBLES:
		name = "bubbles"
	case ufjv1.SurfaceSign_KIND_SWIRL:
		name = "swirl"
	}
	r.ptEvent(playtest.EvSign, nil, playtest.SignData{Kind: name, X: s.X, Z: s.Z, Intensity: s.Intensity, To: to})
}

func (r *room) ptWeatherChanged() {
	w, wi := r.ptWeather()
	r.ptEvent(playtest.EvWeather, nil, playtest.WeatherData{Kind: w, Intensity: wi})
}
