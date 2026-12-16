package session

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/ufj/server/internal/fish"
	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/progress"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/uuid"
)

// ErrClosed is returned when a session has stopped (server shutdown).
var ErrClosed = errors.New("session closed")

type commandKind uint8

const (
	cmdJoin commandKind = iota + 1
	cmdLeave
	cmdMove
	cmdPing
	cmdFish
	// cmdJournal carries a journal loader's result. It is not tied to a
	// connection and skips the generation check.
	cmdJournal
	// cmdEvict takes an account out of the room because it joined another
	// zone (Manager.Join). Like cmdJournal it is not tied to a connection.
	cmdEvict
	// cmdRun runs a function on the session goroutine. Tests use it to read
	// room state without a race.
	cmdRun
)

// command is one message from a connection to the session goroutine.
type command struct {
	kind     commandKind
	playerID uint32
	// gen is the connection's hold on the seat; commands of a connection
	// that was replaced are dropped.
	gen uint64

	fish         FishCommand   // cmdFish
	move         MoveInput     // cmdMove
	clientTimeMs uint64        // cmdPing
	reason       CloseReason   // cmdLeave
	join         JoinRequest   // cmdJoin
	peer         *Peer         // cmdJoin
	reply        chan joinOut  // cmdJoin, buffered so the session never waits
	journal      journalResult // cmdJournal
	evictUser    uuid.UUID     // cmdEvict
	noTakeover   bool          // cmdEvict
	evictReply   chan bool     // cmdEvict, buffered; true when refused
	run          func(*room)   // cmdRun
	ran          chan struct{} // cmdRun, closed after run returns
}

type joinOut struct {
	playerID uint32
	gen      uint64
	reason   ufjv1.JoinRejected_Reason
	ok       bool
}

// Session runs one room on one goroutine. Every other goroutine reaches the
// room only by sending a command; nothing else touches room state.
type Session struct {
	zoneID string
	cfg    Config
	logger *slog.Logger
	room   *room // owned by run
	rules  *progress.Rules

	// ctx is run's context, set before the loop; journal loaders derive
	// theirs from it. loaders counts them; run waits for them before done.
	ctx     context.Context
	loaders sync.WaitGroup

	cmds chan command
	done chan struct{} // closed when run returns

	// metrics are the zone's Prometheus series; nil when metrics are off.
	// Set before run starts.
	metrics *roomMetrics
}

func newSession(zone *gamedata.Zone, fishCfg *fishing.Config, pondCfg *fish.Config, ws worldSetup, rules *progress.Rules, cfg Config, logger *slog.Logger) *Session {
	logger = logger.With("zone", zone.ID)
	s := &Session{
		zoneID: zone.ID,
		cfg:    cfg,
		logger: logger,
		room:   newRoom(zone, fishCfg, pondCfg, ws, cfg, logger),
		rules:  rules,
		cmds:   make(chan command, cfg.CommandQueueLen),
		done:   make(chan struct{}),
	}
	s.room.rules = rules
	if cfg.Journal != nil && rules != nil {
		s.room.launch = s.launch
	}
	return s
}

// run is the session goroutine. It returns when ctx is cancelled, after
// closing every peer with ReasonShutdown.
//
// Nothing in the loop blocks: outbound frames go to bounded queues with a
// non-blocking send, and there is no I/O and no database access.
func (s *Session) run(ctx context.Context) {
	defer close(s.done)
	s.ctx = ctx

	newTicker := s.cfg.NewTicker
	if newTicker == nil {
		newTicker = realTicker
	}
	period := time.Second / time.Duration(s.cfg.TickRateHz)
	ticks, stop := newTicker(period)
	defer stop()

	stats := newTickStats(period, s.cfg.StatsInterval)
	summary := newRoomSummary(s.cfg.SummaryInterval, period, s.room.zone.MaxPlayers)
	s.logger.Info("session started", "tick_rate_hz", s.cfg.TickRateHz, "max_players", s.room.zone.MaxPlayers)
	// idleBusy is the time spent on commands taken between two ticks (the
	// first case below). It is added to the next tick's busy time, so the
	// metrics and the summary count every moment the goroutine worked in
	// that period, not only the commands still queued when the tick came.
	var idleBusy time.Duration
	for {
		select {
		case <-ctx.Done():
			s.room.closeAll(ReasonShutdown)
			// Loaders end on ctx; done closes only after the last one.
			s.loaders.Wait()
			s.logger.Info("session stopped", "server_tick", s.room.tick)
			return
		case cmd := <-s.cmds:
			c0 := time.Now()
			s.handle(cmd)
			idleBusy += time.Since(c0)
		case <-ticks:
			// Apply everything that arrived before this tick first, so an
			// input received before a tick is never left for the next one.
			// Only this goroutine receives from cmds, so len is a safe
			// count, and the channel capacity bounds the work.
			t0 := time.Now()
			for n := len(s.cmds); n > 0; n-- {
				s.handle(<-s.cmds)
			}
			start := time.Now()
			s.room.step()
			end := time.Now()
			// Busy time for the metrics and the summary: the commands
			// handled since the previous tick (between ticks and in the
			// drain above) plus room.step. Tick stats keep measuring
			// room.step alone.
			busy, players := idleBusy+end.Sub(t0), len(s.room.players)
			idleBusy = 0
			s.metrics.observeTick(busy, players, &s.room.counters)
			if line, ok := summary.tick(t0, busy, players, &s.room.counters); ok {
				line.log(s.logger)
			}
			if stats.record(start, end.Sub(start)) {
				stats.log(s.logger, players, s.room.counters, s.room.pond.Counters)
			}
		}
	}
}

func (s *Session) handle(cmd command) {
	switch cmd.kind {
	case cmdJournal:
		s.room.applyJournal(cmd.journal)
		return
	case cmdEvict:
		cmd.evictReply <- s.room.evict(cmd.evictUser, cmd.noTakeover)
		return
	case cmdRun:
		cmd.run(s.room)
		close(cmd.ran)
		return
	}
	if cmd.kind != cmdJoin && !s.room.current(cmd.playerID, cmd.gen) {
		return // the player left, or a newer connection holds the seat
	}
	switch cmd.kind {
	case cmdJoin:
		id, gen, reason, ok := s.room.join(cmd.join, cmd.peer)
		cmd.reply <- joinOut{playerID: id, gen: gen, reason: reason, ok: ok}
	case cmdLeave:
		s.room.leave(cmd.playerID, cmd.reason)
	case cmdMove:
		s.room.move(cmd.playerID, cmd.move)
	case cmdPing:
		s.room.ping(cmd.playerID, cmd.clientTimeMs)
	case cmdFish:
		s.room.fish(cmd.playerID, cmd.fish)
	}
}

// submit hands a command to the session goroutine. It waits while the
// command channel is full, which slows down only the calling connection.
func (s *Session) submit(ctx context.Context, cmd command) error {
	// Checked first: with room in the buffer the select below could pick the
	// send even though nobody will ever read it.
	select {
	case <-s.done:
		return ErrClosed
	default:
	}
	select {
	case s.cmds <- cmd:
		return nil
	case <-s.done:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// join asks the session to admit a player. On success the session owns
// sending to peer and the Welcome is already queued on it.
func (s *Session) join(ctx context.Context, req JoinRequest, peer *Peer) (*Member, ufjv1.JoinRejected_Reason, error) {
	reply := make(chan joinOut, 1)
	if err := s.submit(ctx, command{kind: cmdJoin, join: req, peer: peer, reply: reply}); err != nil {
		return nil, 0, err
	}
	select {
	case out := <-reply:
		if !out.ok {
			return nil, out.reason, nil
		}
		return &Member{session: s, id: out.playerID, gen: out.gen}, 0, nil
	case <-s.done:
		return nil, 0, ErrClosed
	}
}

// evict asks the session to take the account out because it joined another
// zone; refused is true when noTakeover kept an actively played seat (see
// room.evict). It returns once the room has acted, so the seat book is
// already updated, or ErrClosed if the session stopped first.
func (s *Session) evict(ctx context.Context, user uuid.UUID, noTakeover bool) (refused bool, err error) {
	reply := make(chan bool, 1)
	if err := s.submit(ctx, command{kind: cmdEvict, evictUser: user, noTakeover: noTakeover, evictReply: reply}); err != nil {
		return false, err
	}
	select {
	case refused := <-reply:
		return refused, nil
	case <-s.done:
		return false, ErrClosed
	}
}

// runOnRoom runs fn on the session goroutine and waits for it to return.
// It is for tests: fn may read anything in the room.
func (s *Session) runOnRoom(ctx context.Context, fn func(*room)) error {
	ran := make(chan struct{})
	if err := s.submit(ctx, command{kind: cmdRun, run: fn, ran: ran}); err != nil {
		return err
	}
	select {
	case <-ran:
		return nil
	case <-s.done:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Member is a connection's handle on its player in a session.
type Member struct {
	session *Session
	id      uint32
	gen     uint64
}

// PlayerID returns the session-unique id of the player.
func (m *Member) PlayerID() uint32 { return m.id }

// Move queues a movement input.
func (m *Member) Move(ctx context.Context, in MoveInput) error {
	return m.session.submit(ctx, command{kind: cmdMove, playerID: m.id, gen: m.gen, move: in})
}

// Fish queues a fishing message (cast, strike, reel, retrieve). It takes
// effect at the next tick.
func (m *Member) Fish(ctx context.Context, cmd FishCommand) error {
	return m.session.submit(ctx, command{kind: cmdFish, playerID: m.id, gen: m.gen, fish: cmd})
}

// Ping asks the session for a Pong.
func (m *Member) Ping(ctx context.Context, clientTimeMs uint64) error {
	return m.session.submit(ctx, command{kind: cmdPing, playerID: m.id, gen: m.gen, clientTimeMs: clientTimeMs})
}

// Leave reports the end of the connection with the reason its peer was
// closed for: depending on it the seat is held (lost connection) or the
// player removed (see room.leave). It is safe to call more than once,
// after the session removed the player itself and after another
// connection took the seat over (then it does nothing). It
// does not take a context: a departing connection must always be cleaned up,
// and the call ends as soon as the session accepts it or has stopped.
func (m *Member) Leave(reason CloseReason) {
	select {
	case m.session.cmds <- command{kind: cmdLeave, playerID: m.id, gen: m.gen, reason: reason}:
	case <-m.session.done:
	}
}

// tickStats aggregates tick timing between two log lines.
type tickStats struct {
	every int // ticks per report

	last                             time.Time
	n                                int
	intervalMin, intervalMax, intSum time.Duration
	workMin, workMax, workSum        time.Duration
}

func newTickStats(period, interval time.Duration) *tickStats {
	every := int(interval / period)
	if every < 1 {
		every = 1
	}
	return &tickStats{every: every}
}

// record adds one tick and reports whether a full window is ready to log.
func (t *tickStats) record(start time.Time, work time.Duration) bool {
	if !t.last.IsZero() {
		interval := start.Sub(t.last)
		if t.n == 0 || interval < t.intervalMin {
			t.intervalMin = interval
		}
		if interval > t.intervalMax {
			t.intervalMax = interval
		}
		t.intSum += interval
		if t.n == 0 || work < t.workMin {
			t.workMin = work
		}
		if work > t.workMax {
			t.workMax = work
		}
		t.workSum += work
		t.n++
	}
	t.last = start
	return t.n >= t.every
}

func (t *tickStats) log(logger *slog.Logger, players int, c roomCounters, pond fish.Counters) {
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	n := time.Duration(t.n)
	logger.Debug("tick stats",
		"ticks", t.n,
		"players", players,
		"interval_min_ms", ms(t.intervalMin),
		"interval_avg_ms", ms(t.intSum/n),
		"interval_max_ms", ms(t.intervalMax),
		"work_min_ms", ms(t.workMin),
		"work_avg_ms", ms(t.workSum/n),
		"work_max_ms", ms(t.workMax),
		"inputs_stale_total", c.inputsStale,
		"inputs_dropped_total", c.inputsDropped,
		"inputs_drained_total", c.inputsDrained,
		"fish_merged_total", c.fishMerged,
		"fish_resets_total", c.fishResets,
		"bites_refused_total", c.bitesRefused,
		"signs_cut_total", c.signsCut,
		"pond_cap_hits_total", pond.CapHits,
		"pond_total_cap_hits_total", pond.TotalCapHits,
		"pond_signs_cut_total", pond.SignsCut,
		"pond_shared_recomputes_total", pond.SharedRecomputes,
		"pond_shared_disc_tests_total", pond.SharedDiscTests,
		"pond_shared_born_total", pond.SharedBorn,
		"pond_shared_removed_total", pond.SharedRemoved,
		"peers_slow_total", c.peersSlow,
		"seats_released_total", c.seatsReleased,
		"resumes_total", c.resumes,
		"catches_queued_total", c.catchesQueued,
		"catches_lost_total", c.catchesLost,
	)
	t.n = 0
	t.intervalMin, t.intervalMax, t.intSum = 0, 0, 0
	t.workMin, t.workMax, t.workSum = 0, 0, 0
}
