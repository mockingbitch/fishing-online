// Package session holds the authoritative state of game sessions (rooms).
//
// Layers, from the inside out:
//
//   - room: plain single-threaded state machine. No goroutines, no clock, no
//     network. All gameplay rules of a session live here.
//   - Session: one goroutine that owns a room, runs its tick and feeds it
//     commands that connections send through a channel.
//   - Manager: finds or lazily creates the Session of a zone.
//
// Outbound messages leave through a Peer, a bounded queue that never blocks
// the session goroutine.
package session

import (
	"fmt"
	"time"

	"github.com/ufj/server/internal/config"
	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/metrics"
	"github.com/ufj/server/internal/uuid"
)

// TickRateHz is the simulation rate of every session. This constant is the
// one place the rate is defined; it reaches clients in Welcome.tick_rate_hz.
const TickRateHz = 30

// Jitter buffer and animation constants. They sit next to the tick rate
// because they are counted in ticks.
const (
	// InputTargetDepth is how many inputs may wait in a player's queue,
	// after the tick has taken its one input, without the server treating it
	// as backlog. Each waiting input is one tick of input latency. Two lets
	// an input arrive up to two ticks late without the player missing a tick
	// (which would show as a stutter and a prediction correction), at a cost
	// of at most 67 ms of added latency at 30 Hz.
	InputTargetDepth = 2

	// InputDrainAfterTicks is how many consecutive ticks the queue must stay
	// above InputTargetDepth before the oldest inputs are discarded down to
	// the target. It is longer than the hard cap (InputQueueLen = 10 ticks):
	// a backlog caused by inputs merely arriving early empties by itself in
	// at most InputQueueLen ticks, so anything still above target after 15
	// ticks (0.5 s at 30 Hz) is real latency that would otherwise last for
	// the rest of the session.
	InputDrainAfterTicks = 15

	// MovingHoldTicks is for how many consecutive ticks without an input a
	// player's moving/running flags keep their last value in snapshots. The
	// position does not change on those ticks; the hold only keeps network
	// jitter from flickering other players' animation. Three ticks (100 ms)
	// covers the gaps the jitter buffer is sized for; a player who really
	// stops sends a zero direction and the flags drop on that very tick.
	MovingHoldTicks = 3
)

// Config holds the tunables of a session. They are engineering limits, not
// game balance; balance and world numbers come from game data.
type Config struct {
	// TickRateHz is the number of simulation ticks per second.
	TickRateHz int

	// InputQueueLen bounds the PlayerMove inputs waiting per player. The
	// session applies one input per tick, so a queue of n inputs is n ticks
	// of input latency. 10 is a third of a second at 30 Hz: enough to absorb
	// a normal network burst, short enough that buffered inputs are not felt
	// as lag. On overflow the oldest queued input is dropped, which keeps
	// the player's most recent intent.
	InputQueueLen int

	// InputTargetDepth and InputDrainAfterTicks turn the queue into a jitter
	// buffer; see the constants of the same names.
	InputTargetDepth     int
	InputDrainAfterTicks int

	// MovingHoldTicks: see the constant of the same name.
	MovingHoldTicks int

	// NewRand returns the random stream of one angler; it is called once per
	// player, at join. Nil means fishing.NewSecureRand: ChaCha8 keyed with
	// 32 bytes from the operating system, so nothing a client observes lets
	// it predict a fish. Tests inject fixed streams. No 32-bit seed exists
	// anywhere on the production path.
	NewRand func() fishing.Rand

	// OutboundQueueLen bounds the frames waiting to be written to one
	// connection. 64 frames is about two seconds of snapshots at 30 Hz. A
	// peer whose queue is full is removed from the session (ReasonSlow)
	// rather than allowed to hold the tick back.
	OutboundQueueLen int

	// CommandQueueLen is the buffer of the channel connections use to reach
	// the session goroutine. When it is full the sending connection waits,
	// which pushes back on that connection's socket only.
	CommandQueueLen int

	// StatsInterval is how often tick timing is logged at debug level.
	StatsInterval time.Duration

	// SummaryInterval is how often a room may log its Info-level
	// "room summary" line (metrics.go); 0 turns the line off.
	SummaryInterval time.Duration

	// Metrics receives the Prometheus series of every zone
	// (ufj_room_*). Nil turns them off.
	Metrics *metrics.Registry

	// Catches receives the record of every landed fish. Nil means landings
	// are not stored (logged at WARN); the server always sets it.
	Catches CatchSink

	// Now is the wall clock of catch records and game sessions; nil means
	// time.Now. NewUUID makes catch and game session ids; nil means
	// uuid.New. Tests inject both.
	Now     func() time.Time
	NewUUID func() (uuid.UUID, error)

	// Journal reads a player's landed fish for the fish journal. Nil means
	// no journal: no CatchNews and no personal bests (DATABASE_OPTIONAL,
	// tests). The FishingResult still carries the weight class.
	Journal JournalSource
	// JournalAttempts, JournalAttemptTimeout and JournalBackoffMin/Max
	// bound one journal load: that many tries, each with that timeout,
	// waiting from min doubling to max in between.
	JournalAttempts       int
	JournalAttemptTimeout time.Duration
	JournalBackoffMin     time.Duration
	JournalBackoffMax     time.Duration
	// JournalRetryAfter: a seat whose load gave up tries again when its next
	// fish lands, at most this often.
	JournalRetryAfter time.Duration
	// JournalBacklogLen bounds the fish a seat keeps while its journal is
	// not loaded; the oldest is dropped (and logged) beyond it.
	JournalBacklogLen int

	// WeatherSalt keys the weather chain (internal/weather); the server sets
	// it from WEATHER_SALT. DefaultConfig holds config.DevWeatherSalt.
	WeatherSalt []byte
	// ClockCheckEvery is how often a room compares its world clock with
	// wall time and re-anchors it when they have drifted apart.
	ClockCheckEvery time.Duration

	// Playtest receives the playtest events of every room (playtest.go,
	// internal/playtest). Nil (the default) turns recording off: the rooms
	// then build no event at all. The server sets it only with
	// PLAYTEST_RECORD_DIR.
	Playtest PlaytestSink

	// NewTicker creates the tick source. Nil means a real time.Ticker; tests
	// inject a channel they step by hand.
	NewTicker func(period time.Duration) (ticks <-chan time.Time, stop func())
}

// DefaultConfig returns the production configuration.
func DefaultConfig() Config {
	return Config{
		TickRateHz:    TickRateHz,
		InputQueueLen: 10,

		InputTargetDepth:     InputTargetDepth,
		InputDrainAfterTicks: InputDrainAfterTicks,
		MovingHoldTicks:      MovingHoldTicks,

		OutboundQueueLen: 64,
		CommandQueueLen:  256,
		StatsInterval:    10 * time.Second,
		SummaryInterval:  time.Minute,

		JournalAttempts:       5,
		JournalAttemptTimeout: 5 * time.Second,
		JournalBackoffMin:     500 * time.Millisecond,
		JournalBackoffMax:     8 * time.Second,
		JournalRetryAfter:     60 * time.Second,
		JournalBacklogLen:     256,

		WeatherSalt:     []byte(config.DevWeatherSalt),
		ClockCheckEvery: time.Minute,
	}
}

func (c Config) validate() error {
	if c.TickRateHz < 1 || c.TickRateHz > 1000 {
		return fmt.Errorf("session config: TickRateHz %d out of range [1, 1000]", c.TickRateHz)
	}
	if c.InputQueueLen < 1 {
		return fmt.Errorf("session config: InputQueueLen %d must be >= 1", c.InputQueueLen)
	}
	if c.InputTargetDepth < 0 || c.InputTargetDepth >= c.InputQueueLen {
		return fmt.Errorf("session config: InputTargetDepth %d must be in [0, InputQueueLen)", c.InputTargetDepth)
	}
	if c.InputDrainAfterTicks < 1 {
		return fmt.Errorf("session config: InputDrainAfterTicks %d must be >= 1", c.InputDrainAfterTicks)
	}
	if c.MovingHoldTicks < 0 {
		return fmt.Errorf("session config: MovingHoldTicks %d must be >= 0", c.MovingHoldTicks)
	}
	// A join puts one Welcome in an empty queue, so 1 is the hard minimum.
	if c.OutboundQueueLen < 1 {
		return fmt.Errorf("session config: OutboundQueueLen %d must be >= 1", c.OutboundQueueLen)
	}
	if c.CommandQueueLen < 1 {
		return fmt.Errorf("session config: CommandQueueLen %d must be >= 1", c.CommandQueueLen)
	}
	if c.SummaryInterval < 0 {
		return fmt.Errorf("session config: SummaryInterval %v must be >= 0", c.SummaryInterval)
	}
	if len(c.WeatherSalt) == 0 {
		return fmt.Errorf("session config: WeatherSalt is empty")
	}
	if c.ClockCheckEvery <= 0 {
		return fmt.Errorf("session config: ClockCheckEvery %v must be > 0", c.ClockCheckEvery)
	}
	if c.JournalBacklogLen < 1 {
		return fmt.Errorf("session config: JournalBacklogLen %d must be >= 1", c.JournalBacklogLen)
	}
	if c.Journal != nil && (c.JournalAttempts < 1 || c.JournalAttemptTimeout <= 0 || c.JournalBackoffMin <= 0 ||
		c.JournalBackoffMax < c.JournalBackoffMin || c.JournalRetryAfter < 0) {
		return fmt.Errorf("session config: journal attempts %d, timeout %v, backoff %v-%v, retry %v out of range",
			c.JournalAttempts, c.JournalAttemptTimeout, c.JournalBackoffMin, c.JournalBackoffMax, c.JournalRetryAfter)
	}
	return nil
}

func realTicker(period time.Duration) (<-chan time.Time, func()) {
	t := time.NewTicker(period)
	return t.C, t.Stop
}
