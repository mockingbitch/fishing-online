package playtest

import (
	"runtime/debug"
	"slices"

	"github.com/ufj/server/internal/gamedata"
)

// FormatVersion is the "v" of the header. Bump it when a field changes
// meaning; cmd/ptreport refuses versions it does not know.
const FormatVersion = 1

// Event is one line of the file. Every event of a room carries Zone and Sess
// (the game_sessions id of the room's run); events of a player carry PID,
// UID (the account id) and Cast, the number of the player's latest accepted
// cast in this room (1, 2, ...; kept across a resume). D is the payload of
// the kind, one of the *Data types below.
type Event struct {
	Ev   string `json:"ev"`
	TMs  int64  `json:"t_ms"`
	Tick uint64 `json:"tick,omitempty"`
	Zone string `json:"zone,omitempty"`
	Sess string `json:"sess,omitempty"`
	PID  uint32 `json:"pid,omitempty"`
	UID  string `json:"uid,omitempty"`
	Cast uint32 `json:"cast,omitempty"`
	D    any    `json:"d,omitempty"`
}

// Event kinds.
const (
	EvHeader       = "header"
	EvRoomStart    = "room_start"
	EvJoin         = "join"
	EvLeave        = "leave"
	EvCast         = "cast"
	EvCastRejected = "cast_rejected"
	EvFloatLanded  = "float_landed"
	EvBite         = "bite"
	EvStrike       = "strike"
	EvResult       = "result"
	EvTrack        = "track"
	EvSign         = "sign"
	EvWeather      = "weather"
	EvDropped      = "dropped"
)

// Header is the first line of every file. It embeds what the report needs
// from the game data (periods, regions, species), because the facilitator
// may wipe the data directory between configurations.
type Header struct {
	V           int    `json:"v"`
	VCSRevision string `json:"vcs_revision"`
	VCSModified bool   `json:"vcs_modified"`
	// Version and Commit are the server's build info (main.version and
	// main.commit, set by the Makefile and the Dockerfile); the caller
	// fills them in.
	Version  string `json:"version"`
	Commit   string `json:"commit"`
	GameData struct {
		Dir      string   `json:"dir"`
		SHA256   string   `json:"sha256"`
		Fixtures []string `json:"fixtures"`
	} `json:"game_data"`
	TickHz int `json:"tick_hz"`
	// StrikeGraceS extends the end of every strike window (fishing.json
	// bite.strikeGraceS): a strike at bite time t hooks when
	// win_start_s <= t <= win_end_s + strike_grace_s.
	StrikeGraceS float64    `json:"strike_grace_s"`
	Clock        ClockInfo  `json:"clock"`
	Species      []string   `json:"species"`
	Zones        []ZoneInfo `json:"zones"`
	Weather      []string   `json:"weather"`
}

// ClockInfo is the shared day of fishing.json.
type ClockInfo struct {
	DayLengthS  int          `json:"day_length_s"`
	OriginUnixS int64        `json:"origin_unix_s"`
	BlendS      float64      `json:"blend_s"`
	Periods     []PeriodInfo `json:"periods"`
}

// PeriodInfo is one part of the day.
type PeriodInfo struct {
	ID        string  `json:"id"`
	StartFrac float64 `json:"start_frac"`
}

// ZoneInfo is one zone of zones.json.
type ZoneInfo struct {
	ID         string   `json:"id"`
	MaxPlayers int      `json:"max_players"`
	Species    []string `json:"species"`
	Baits      []string `json:"baits"`
	Regions    []string `json:"regions"`
	Methods    []string `json:"methods"`
}

// NewHeader describes the game data the server runs on.
func NewHeader(data *gamedata.Data, dataDir string, tickHz int) Header {
	h := Header{V: FormatVersion, TickHz: tickHz}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				h.VCSRevision = s.Value
			case "vcs.modified":
				h.VCSModified = s.Value == "true"
			}
		}
	}
	h.GameData.Dir = dataDir
	h.GameData.SHA256 = data.Hash
	h.GameData.Fixtures = append([]string{}, data.Fixtures...)
	for _, sp := range data.Species {
		h.Species = append(h.Species, sp.ID)
	}
	if f := data.Fishing; f != nil {
		h.StrikeGraceS = f.StrikeGraceS
		c := f.WorldClock
		h.Clock = ClockInfo{DayLengthS: c.DayLengthS, OriginUnixS: c.OriginUnixS, BlendS: c.BlendS}
		for _, p := range c.Periods {
			h.Clock.Periods = append(h.Clock.Periods, PeriodInfo{ID: p.ID, StartFrac: p.StartFrac})
		}
		for _, w := range f.Weather.States {
			h.Weather = append(h.Weather, w.ID)
		}
	}
	ids := make([]string, 0, len(data.Zones))
	for id := range data.Zones {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		z := data.Zones[id]
		zi := ZoneInfo{ID: z.ID, MaxPlayers: z.MaxPlayers, Baits: append([]string{}, data.ZoneBaits(z)...)}
		if z.Fishing != nil {
			zi.Species = append([]string{}, z.Fishing.Species...)
		}
		if z.Habitats != nil {
			for _, r := range z.Habitats.Regions {
				zi.Regions = append(zi.Regions, r.ID)
			}
		}
		for _, m := range z.Methods {
			zi.Methods = append(zi.Methods, string(m))
		}
		h.Zones = append(h.Zones, zi)
	}
	return h
}

// RoomStartData: a room started (first join into the zone since the server
// started). Its Sess is the game_sessions id of catch records.
type RoomStartData struct {
	MaxPlayers int     `json:"max_players"`
	DayFrac    float64 `json:"day_frac"`
	Weather    string  `json:"weather"`
	WeatherInt float64 `json:"weather_int"`
}

// JoinData: a player entered the room (resumed false) or a new connection
// took over the account's seat (resumed true). X, Z: where the player
// stands.
type JoinData struct {
	Resumed bool    `json:"resumed"`
	X       float64 `json:"x"`
	Z       float64 `json:"z"`
	Players int     `json:"players"`
}

// LeaveData: the connection ended (removed false: the seat is held for a
// reconnect) or the player left the room (removed true).
type LeaveData struct {
	Reason  string `json:"reason"`
	Removed bool   `json:"removed"`
}

// CastData: an accepted cast. X, Z: where the player stands; yaw and power
// as the client sent them (power is clamped by the simulation). DayFrac is
// the phase of the shared day in [0, 1), -1 without a clock.
type CastData struct {
	Method     string  `json:"method"`
	Bait       string  `json:"bait"`
	Yaw        float64 `json:"yaw"`
	Power      float64 `json:"power"`
	X          float64 `json:"x"`
	Z          float64 `json:"z"`
	DayFrac    float64 `json:"day_frac"`
	Weather    string  `json:"weather"`
	WeatherInt float64 `json:"weather_int"`
}

// CastRejectedData: a refused CastRequest. Method is the wire enum name;
// Bait the requested bait id, cut to 64 bytes (client input).
type CastRejectedData struct {
	Reason string  `json:"reason"`
	Method string  `json:"method"`
	Bait   string  `json:"bait"`
	X      float64 `json:"x"`
	Z      float64 `json:"z"`
}

// FloatLandedData: the float (or the lead) reached the water. Region is the
// habitat region id there ("" when none); ShoreM the distance to the bank.
type FloatLandedData struct {
	FX     float64 `json:"fx"`
	FZ     float64 `json:"fz"`
	Region string  `json:"region"`
	ShoreM float64 `json:"shore_m"`
}

// BiteData: a fish took the bait. WeightG is the fish AI's weight (the
// simulation clamps it to the species range); WinStartS, WinEndS and
// DurationS are the strike window and the length of the signal in bite time
// (a strike at bite time t hooks when WinStartS <= t <= WinEndS + the
// header's strike_grace_s; the bite ends as BAIT_STOLEN after DurationS).
type BiteData struct {
	Species   string  `json:"species"`
	WeightG   uint32  `json:"weight_g"`
	Method    string  `json:"method"`
	Bait      string  `json:"bait"`
	WinStartS float64 `json:"win_start_s"`
	WinEndS   float64 `json:"win_end_s"`
	DurationS float64 `json:"duration_s"`
	// SignalS is the bite time at which the float (rod tip) first moves,
	// the end of the quiet lead-in; for a snakehead the start of the
	// plunge. Absent when the angler cannot tell.
	SignalS    *float64 `json:"signal_s,omitempty"`
	DayFrac    float64  `json:"day_frac"`
	Weather    string   `json:"weather"`
	WeatherInt float64  `json:"weather_int"`
}

// StrikeData: a StrikeRequest applied in this tick. Phase is the angler's
// phase when it arrived; BiteTS the bite time the strike is judged at, set
// only in BITING.
type StrikeData struct {
	Phase  string   `json:"phase"`
	BiteTS *float64 `json:"bite_t_s"`
}

// ResultData: how a cast ended. Species is the hooked fish (landed, line
// break, hook lost, abandoned); MissedSpecies the fish of a strike miss.
type ResultData struct {
	Outcome       string  `json:"outcome"`
	Species       string  `json:"species"`
	MissedSpecies string  `json:"missed_species"`
	WeightG       uint32  `json:"weight_g"`
	Class         string  `json:"class"`
	BreakCause    string  `json:"break_cause"`
	FightS        float64 `json:"fight_s"`
	Method        string  `json:"method"`
	Bait          string  `json:"bait"`
	PhaseBefore   string  `json:"phase_before"`
}

// TrackData: every 5 s, where each player is.
type TrackData struct {
	X          float64 `json:"x"`
	Z          float64 `json:"z"`
	Phase      string  `json:"phase"`
	Present    bool    `json:"present"`
	DayFrac    float64 `json:"day_frac"`
	Weather    string  `json:"weather"`
	WeatherInt float64 `json:"weather_int"`
}

// SignData: a surface sign and the players it was sent to. Signs nobody
// was sent are not recorded.
type SignData struct {
	Kind      string   `json:"kind"`
	X         float64  `json:"x"`
	Z         float64  `json:"z"`
	Intensity float64  `json:"intensity"`
	To        []uint32 `json:"to"`
}

// WeatherData: the weather slot changed what clients draw.
type WeatherData struct {
	Kind      string  `json:"kind"`
	Intensity float64 `json:"intensity"`
}

// DroppedData: n events are missing here because the queue was full.
type DroppedData struct {
	N uint64 `json:"n"`
}
