package session

import (
	"log/slog"
	"math"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ufj/server/internal/fish"
	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/names"
	"github.com/ufj/server/internal/progress"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"
	"github.com/ufj/server/internal/weather"
	"github.com/ufj/server/internal/world"
)

// CatchSink receives the record of every landed fish. It must not block:
// the room calls it on the tick. *store.CatchWriter implements it.
type CatchSink interface {
	Submit(rec store.CatchRecord) bool
}

// CurrentProtocolVersion is the only protocol version this server speaks.
const CurrentProtocolVersion = uint32(ufjv1.ProtocolVersion_PROTOCOL_VERSION_V3)

// JoinRequest is a JoinSession message plus the identity the transport
// established for the connection. ProtocolVersion, ZoneID and NoTakeover
// are untrusted client input; UserID and DisplayName come from the
// authenticated account of the handshake, never from the JoinSession
// message. The name is still normalised here as a second line of defence.
type JoinRequest struct {
	ProtocolVersion uint32
	ZoneID          string
	UserID          uuid.UUID
	DisplayName     string
	// NoTakeover: do not take the account's seat while it is actively
	// played (a PlayerMove within awayAfterS). Set by automatic reconnects.
	NoTakeover bool
	// GameDataSHA256 is the game data hash the client declares
	// (JoinSession.game_data_sha256). Untrusted input: Manager.Join compares
	// it with its own and nothing else reads it.
	GameDataSHA256 string
	// SeatToken is set by the Manager, never from the client: the token of
	// the server-wide seat (seats.go) a new player of this join carries.
	SeatToken uint64
}

// MoveInput is the content of a PlayerMove message. The floats arrive as
// float32 on the wire and are widened unchanged.
type MoveInput struct {
	Seq        uint32
	DirX, DirZ float64
	Run        bool
	Yaw        float64
}

type queuedInput struct {
	seq   uint32
	input world.Input
}

type player struct {
	id     uint32
	userID uuid.UUID
	name   string
	// gen counts the connections that held this seat. Commands carry the
	// gen of their connection; the session drops those of an older one.
	gen uint64
	// peer is the current connection, nil while the player is detached
	// (connection lost, seat held).
	peer  *Peer
	spawn int // index into the zone's spawn points
	// seatToken is the account's entry in the Manager's seat book; remove
	// frees the seat only under this token.
	seatToken uint64

	// Presence (docs/design/phase-4-multiplayer.md section 7). The ticks
	// are stamped when a message arrives, not when the tick applies it.
	lastMoveTick uint64 // last PlayerMove
	lastMsgTick  uint64 // last PlayerMove, fishing message or Ping
	// joinedTick is the join or resume; until awayAfter after it the seat
	// counts as actively played (no_takeover is refused) although no
	// PlayerMove has arrived yet.
	joinedTick uint64
	// present: a PlayerMove within presentLease (fights run). notPresentSince
	// is the tick presence was last lost; valid while !present.
	present         bool
	notPresentSince uint64
	// lost: no message for lostAfter, or no live connection; lostSince is
	// the earliest tick that was noticed.
	lost      bool
	lostSince uint64
	// away goes to the other players in PlayerState.
	away bool
	// reelWanted is the last ReelInput flag; the angler gets it every tick.
	reelWanted bool
	// slowMarked: the player is already listed in room.slow.
	slowMarked bool
	// lastResult is the player's latest FishingResult frame and its tick,
	// sent again on resume if it may have been missed.
	lastResult     []byte
	lastResultTick uint64
	// lastNews are the latest CatchNews sent to the seat (at most
	// MaxLastNews), sent again on resume like lastResult.
	lastNews []sentNews

	// The fish journal (journal.go). seatSince is the wall clock when the
	// seat was created. journal is set once jstate is journalLoaded; until
	// then landed fish wait in backlog. flight is the load the seat waits
	// on while journalLoading.
	seatSince         time.Time
	jstate            journalState
	journal           *progress.Journal
	backlog           []backlogCatch
	flight            *journalFlight
	journalFailedTick uint64

	state world.State
	// queue holds accepted inputs not yet applied, oldest first.
	queue []queuedInput
	// lastAcceptedSeq is the highest seq ever queued; lower or equal seqs
	// are duplicates or arrive out of order and are ignored.
	lastAcceptedSeq uint32
	// lastAppliedSeq is what goes out as last_input_seq: the highest seq the
	// simulation has consumed or discarded as backlog.
	lastAppliedSeq uint32
	// backlogTicks counts consecutive ticks the queue stayed above the
	// target depth after the tick took its input.
	backlogTicks int
	// idleTicks counts consecutive ticks without an input to apply.
	idleTicks int

	// angler is the player's fishing session. It exists from join to leave.
	angler angler
	// fishIntent is what the fishing messages that arrived since the last
	// tick add up to; see fishIntent.
	fishIntent fishIntent
	// floatOut says whether the player's float was on the water at any
	// moment of the current tick (waiting, biting or fighting; not in the
	// air), and floatX, floatZ where. A player sees the surface signs
	// around their own float wherever they stand.
	floatOut       bool
	floatX, floatZ float64
	// baitMethod is the method of the cast whose bait made floatOut true,
	// taken from the same view (so on the tick a cast ends it is the method
	// of the cast that ended, not the idle view's empty one).
	baitMethod gamedata.Method
	// castBait is the bait kind (fish.Config.BaitKind) of the player's
	// cast in progress, or of the last one; castBaitID its id. Set only when
	// a cast is accepted, so a refused CastRequest never changes the bait of
	// the cast that is out, and kept by a resume like the angler.
	castBait   int
	castBaitID string

	// movedLastTick is true when the most recent tick changed the player's
	// position. Unlike the cosmetic moving flag it has no hold.
	movedLastTick bool

	// Playtest recording (playtest.go), used only while room.pt is set:
	// ptCast numbers the accepted casts of the seat (kept by a resume like
	// the angler); ptUID is userID as text, made once.
	ptCast uint32
	ptUID  string
}

// roomCounters count events that are worth seeing in logs and tests.
type roomCounters struct {
	inputsStale   uint64 // seq not greater than the last accepted one
	inputsDropped uint64 // pushed out of a full input queue
	inputsDrained uint64 // discarded to bring a lasting backlog back to target
	fishMerged    uint64 // fishing messages merged into an earlier one of the same tick
	fishResets    uint64 // anglers reset because their state was not finite
	bitesRefused  uint64 // bites the pond offered that an angler could not take
	signsCut      uint64 // surface signs beyond the per-tick bound
	peersSlow     uint64 // closed because their outbound queue was full
	seatsReleased uint64 // seats of hidden or lost players that expired
	resumes       uint64 // joins that took an existing seat over
	catchesQueued uint64 // landings handed to the catch sink
	catchesLost   uint64 // landings the sink refused or that had no record
	clockResyncs  uint64 // world clock re-anchored to wall time

	journalLoads          uint64 // journal loads started
	journalFailures       uint64 // journal loads that gave up
	journalBacklogDropped uint64 // fish pushed out of a full journal backlog
}

// room is the complete state of one session. It is not safe for concurrent
// use: exactly one goroutine (Session.run) calls its methods.
type room struct {
	zone   *gamedata.Zone
	cfg    Config
	dt     float64 // seconds per tick
	logger *slog.Logger

	tick    uint64
	nextID  uint32 // id for the next player; ids are never reused
	players []*player
	// spawnTaken[i] is true while a player occupies spawn point i.
	spawnTaken []bool
	// slow lists players whose outbound queue overflowed during the current
	// operation; flushSlow removes them once it is safe to edit r.players.
	slow     []uint32
	counters roomCounters

	// newRand makes the random stream of one angler; newAngler builds the
	// angler on it. Both are fixed at creation; tests replace them.
	newRand   func() fishing.Rand
	newAngler func(rng fishing.Rand) angler
	// maxDragSteps is input.maxDragStepsPerMessage: the most clicks the
	// drag turns in one tick.
	maxDragSteps int

	// pond is the fish of the session, shared by everyone in it. It is
	// stepped every aiEveryTicks ticks.
	pond         *fish.Pond
	pondCfg      *fish.Config
	aiEveryTicks int
	viewM        float64
	floatViewM   float64
	viewers      []fish.Point
	// signs are the surface signs of the current tick, waiting to be sent
	// to the players who can see them.
	signs []fish.Sign

	// seat holds the presence and seat-keeping durations in ticks. newRoom
	// sets values that never expire; the Manager puts in the game data's.
	seat gamedata.SessionTicks
	// gear is the loadout written into catch records.
	gear *gamedata.Gear
	// dataHash is the game data hash written into catch records (the
	// game_sessions row); the Manager sets it.
	dataHash string
	// sessionID and startedAt identify this run of the room in
	// game_sessions.
	sessionID uuid.UUID
	startedAt time.Time
	now       func() time.Time
	newUUID   func() (uuid.UUID, error)
	catches   CatchSink

	// Time of day and weather (world.go, worldclock.go). The clock is
	// compared with wall time every clockEvery ticks. wslot is the weather
	// slot the room is in and wslotAbs its absolute number, which only
	// grows; wstate is the weather the clients draw (nil without weather).
	clock          worldClock
	clockEvery     uint64
	clockCheckedAt uint64
	weather        *weather.Model
	weatherBlend   uint32
	wslot          weather.Slot
	wslotAbs       int64
	wstate         *ufjv1.WeatherState

	// The fish journal (journal.go). It is on when rules and launch are
	// both set; launch starts a loader goroutine and belongs to the Session.
	rules             *progress.Rules
	launch            func(f *journalFlight)
	flights           map[uuid.UUID]*journalFlight
	news              []queuedNews
	journalBacklogLen int
	journalRetryTicks uint64

	// The server-wide seat book (seats.go), set by the Manager; nil in
	// tests that build a room on its own. onSeatTaken is called when the
	// room admits or resumes an account, onSeatFreed from remove only.
	// Both take the Manager's lock for a moment and never wait.
	onSeatTaken func(user uuid.UUID, token uint64)
	onSeatFreed func(user uuid.UUID, token uint64)

	// Playtest recording (playtest.go); nil pt is off. ptNowMs is the wall
	// time of the events being recorded, ptSess the game session id as text.
	pt      PlaytestSink
	ptNowMs int64
	ptSess  string
}

// newRoom builds the room of one zone. fishCfg is the zone's fishing setup
// at the session tick rate; ws the shared clock and weather (newWorldSetup).
// The clock is set from cfg.Now at creation.
func newRoom(zone *gamedata.Zone, fishCfg *fishing.Config, pondCfg *fish.Config, ws worldSetup, cfg Config, logger *slog.Logger) *room {
	newRand := cfg.NewRand
	if newRand == nil {
		newRand = fishing.NewSecureRand
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	newUUID := cfg.NewUUID
	if newUUID == nil {
		newUUID = uuid.New
	}
	sessionID, err := newUUID()
	if err != nil {
		// Only catch records need it; recordCatch refuses a nil id.
		logger.Error("game session id", "err", err)
	}
	r := &room{
		seat: gamedata.SessionTicks{
			PresentLease: math.MaxUint32, AwayAfter: math.MaxUint32, LostAfter: math.MaxUint32,
			ReconnectGrace: math.MaxUint32, HiddenSeat: math.MaxUint32,
		},
		sessionID: sessionID,
		startedAt: now(),

		journalBacklogLen: max(1, cfg.JournalBacklogLen),
		journalRetryTicks: uint64(cfg.JournalRetryAfter.Seconds() * float64(cfg.TickRateHz)),

		now:          now,
		newUUID:      newUUID,
		catches:      cfg.Catches,
		zone:         zone,
		cfg:          cfg,
		dt:           1.0 / float64(cfg.TickRateHz),
		logger:       logger,
		nextID:       1,
		spawnTaken:   make([]bool, len(zone.World.SpawnPoints)),
		newRand:      newRand,
		maxDragSteps: fishCfg.MaxDragSteps(),
		pondCfg:      pondCfg,
		aiEveryTicks: cfg.TickRateHz / pondCfg.StepHz(),
		viewM:        pondCfg.ViewM(),
		floatViewM:   pondCfg.FloatViewM(),
		newAngler:    func(rng fishing.Rand) angler { return fishing.NewAngler(fishCfg, rng) },
	}
	r.startWorld(ws)
	// The pond has a stream of its own, from the same source as the
	// anglers': unpredictable in a live session. It never reads the clock;
	// the room hands it the phase of the day.
	r.pond = fish.NewPond(pondCfg, newRand(), r.clock.phaseS(r.tick))
	if cfg.Playtest != nil {
		r.pt = cfg.Playtest
		r.ptSess = sessionID.String()
		r.ptStamp()
		r.ptRoomStart()
	}
	return r
}

// join validates a JoinSession and seats the account: a new player at a
// spawn point, or the account's existing seat taken over (resume). On
// success the Welcome is queued on peer before anything else. On rejection
// the room does not touch peer or any state.
//
// Checks run in a fixed order so a request with several problems always
// gets the same reason: protocol version, zone, name, account, then
// already playing (existing seat) or capacity (new seat).
func (r *room) join(req JoinRequest, peer *Peer) (uint32, uint64, ufjv1.JoinRejected_Reason, bool) {
	if req.ProtocolVersion != CurrentProtocolVersion {
		return 0, 0, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION, false
	}
	if req.ZoneID != r.zone.ID {
		return 0, 0, ufjv1.JoinRejected_REASON_UNKNOWN_ZONE, false
	}
	name, ok := names.NormalizeDisplayName(req.DisplayName)
	if !ok {
		return 0, 0, ufjv1.JoinRejected_REASON_INVALID_NAME, false
	}
	if req.UserID == uuid.Nil {
		// The transport always sets the account; nil is a bug there.
		r.logger.Error("join without an account")
		return 0, 0, ufjv1.JoinRejected_REASON_UNSPECIFIED, false
	}
	if p := r.findUser(req.UserID); p != nil {
		return r.resume(p, req, peer)
	}

	spawn := r.freeSpawn()
	// nextID == 0 means the uint32 id space wrapped; refusing keeps ids unique.
	if len(r.players) >= r.zone.MaxPlayers || spawn < 0 || r.nextID == 0 {
		return 0, 0, ufjv1.JoinRejected_REASON_SESSION_FULL, false
	}

	sp := r.zone.World.SpawnPoints[spawn]
	p := &player{
		id:     r.nextID,
		userID: req.UserID,
		name:   name,
		gen:    1,
		peer:   peer,
		spawn:  spawn,
		state:  world.State{X: sp.X, Z: sp.Z, Yaw: world.WrapYaw(sp.Yaw)},

		seatToken: req.SeatToken,
		queue:     make([]queuedInput, 0, r.cfg.InputQueueLen),

		lastMsgTick:     r.tick,
		joinedTick:      r.tick,
		notPresentSince: r.tick,

		angler: r.newAngler(r.newRand()),
		// The default bait until a cast says otherwise.
		castBaitID: r.pondCfg.BaitID(0),

		seatSince: r.now(),
	}

	infos := make([]*ufjv1.PlayerInfo, 0, len(r.players)+1)
	for _, other := range r.players {
		infos = append(infos, other.info())
	}
	infos = append(infos, p.info())
	welcome := r.welcome(p, p.wireState(), infos, false)
	// A peer that cannot even take its Welcome is not added at all.
	if welcome == nil || !peer.Send(welcome) {
		return 0, 0, ufjv1.JoinRejected_REASON_UNSPECIFIED, false
	}

	r.nextID++
	r.spawnTaken[spawn] = true
	joined := r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_PlayerJoined{PlayerJoined: &ufjv1.PlayerJoined{
		Player: p.info(),
		State:  p.wireState(),
	}}})
	r.broadcast(joined) // before appending: the joiner does not get its own PlayerJoined
	r.players = append(r.players, p)
	r.seatTaken(p)
	r.wantJournal(p)
	if r.pt != nil {
		r.ptJoin(p, false)
	}
	r.flushSlow()
	r.logger.Info("player joined", "player_id", p.id, "user_id", p.userID.String(), "name", p.name, "players", len(r.players))
	return p.id, p.gen, ufjv1.JoinRejected_REASON_UNSPECIFIED, true
}

// welcome encodes the Welcome of a join (resumed false) or a resume: the
// same frame on both paths, with the world clock and the weather of now.
func (r *room) welcome(p *player, self *ufjv1.PlayerState, infos []*ufjv1.PlayerInfo, resumed bool) []byte {
	return r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_Welcome{Welcome: &ufjv1.Welcome{
		PlayerId:   p.id,
		ZoneId:     r.zone.ID,
		TickRateHz: uint32(r.cfg.TickRateHz),
		MaxPlayers: uint32(r.zone.MaxPlayers),
		ServerTick: r.tick,
		Self:       self,
		Players:    infos,
		Resumed:    resumed,
		WorldClock: r.clock.wire(),
		Weather:    r.wstate,
	}}})
}

// activelyPlayed is the seat state no_takeover respects: a live connection
// and a PlayerMove (or the join itself) within awayAfter.
func (r *room) activelyPlayed(p *player) bool {
	return p.peer != nil && p.peer.Reason() == ReasonNone && !p.lost &&
		r.tick-max(p.lastMoveTick, p.joinedTick) < uint64(r.seat.AwayAfter)
}

// resume gives an existing seat to a new connection of the same account
// (section 4): replacement when the seat is played, resume when it is
// hidden, lost or detached. Nobody else is told; the seat never left.
func (r *room) resume(p *player, req JoinRequest, peer *Peer) (uint32, uint64, ufjv1.JoinRejected_Reason, bool) {
	if req.NoTakeover && r.activelyPlayed(p) {
		return 0, 0, ufjv1.JoinRejected_REASON_ALREADY_PLAYING, false
	}
	// Taken before the seat changes hands: the tick the player stopped
	// being present (now, if they still are).
	notPresentSince := r.tick
	if !p.present && p.notPresentSince != 0 {
		notPresentSince = p.notPresentSince
	}

	// 1. The Welcome first; a peer that cannot take it changes nothing.
	self := p.wireState()
	self.LastInputSeq = 0 // the new connection numbers its inputs from 1
	infos := make([]*ufjv1.PlayerInfo, 0, len(r.players))
	for _, other := range r.players {
		infos = append(infos, other.info())
	}
	welcome := r.welcome(p, self, infos, true)
	if welcome == nil || !peer.Send(welcome) {
		return 0, 0, ufjv1.JoinRejected_REASON_UNSPECIFIED, false
	}
	// 2. The old connection ends with 4004.
	if p.peer != nil {
		p.peer.Close(ReasonReplaced)
	}
	// 3. The seat changes hands. lastMoveTick is left alone: a frozen fight
	// goes on only once a real PlayerMove arrives on the new connection.
	p.gen++
	p.peer = peer
	p.lost, p.lostSince = false, 0
	p.lastMsgTick = r.tick
	p.joinedTick = r.tick
	p.slowMarked = false
	// 4. Nothing of the old connection carries over.
	p.queue = p.queue[:0]
	p.fishIntent = fishIntent{}
	p.lastAcceptedSeq, p.lastAppliedSeq = 0, 0
	p.backlogTicks = 0
	p.reelWanted = false
	// 5. The last result again, if it may have been lost with the old
	// connection: it happened while away, or up to lostAfter before (the
	// frames a dead socket swallowed before it was noticed).
	if p.lastResult != nil {
		threshold := uint64(0)
		if notPresentSince > uint64(r.seat.LostAfter) {
			threshold = notPresentSince - uint64(r.seat.LostAfter)
		}
		if p.lastResultTick >= threshold {
			r.send(p, p.lastResult)
		}
		// The CatchNews of the same window, oldest first. The client drops
		// those whose catch_tick it has shown.
		for _, n := range p.lastNews {
			if n.tick >= threshold {
				r.send(p, n.frame)
			}
		}
	}
	r.counters.resumes++
	r.seatTaken(p)
	if r.pt != nil {
		r.ptJoin(p, true)
	}
	r.flushSlow()
	r.logger.Info("player resumed", "player_id", p.id, "user_id", p.userID.String(), "gen", p.gen)
	return p.id, p.gen, ufjv1.JoinRejected_REASON_UNSPECIFIED, true
}

// current reports whether a command of connection gen may act for player
// id: the player exists and no newer connection has taken the seat.
func (r *room) current(id uint32, gen uint64) bool {
	p := r.find(id)
	return p != nil && p.gen == gen
}

// leave applies the end of a player's connection, by reason:
//
//   - Gone, Slow, Idle (and anything unexpected): detach; the seat is kept
//     for reconnectGrace.
//   - Left, LoggedOut, RateLimited, Malformed: the player is removed at
//     once; a running cast is abandoned.
//
// Unknown ids are ignored.
func (r *room) leave(id uint32, reason CloseReason) {
	p := r.find(id)
	if p == nil {
		return
	}
	if r.pt != nil {
		r.ptStamp()
	}
	r.applyClose(p, reason)
	r.flushSlow()
}

func (r *room) applyClose(p *player, reason CloseReason) {
	switch reason {
	case ReasonLeft, ReasonLoggedOut, ReasonRateLimited, ReasonMalformed:
		r.remove(p.id, reason)
	default:
		r.detach(p, reason)
	}
}

// seatTaken records in the server-wide book that this room holds p.
func (r *room) seatTaken(p *player) {
	if r.onSeatTaken != nil {
		r.onSeatTaken(p.userID, p.seatToken)
	}
}

// evict takes the account out of this room because it joined another zone
// (Manager.Join). With noTakeover it refuses, and reports so, while the
// seat is actively played, exactly as a same-zone resume would. Otherwise
// the player is removed as replaced: a hooked fish ends ABANDONED and is
// not saved, the connection closes with 4004, the others get PlayerLeft
// and remove frees the seat. An account that is not here is nothing to do.
func (r *room) evict(user uuid.UUID, noTakeover bool) (refused bool) {
	p := r.findUser(user)
	if p == nil {
		return false
	}
	if noTakeover && r.activelyPlayed(p) {
		return true
	}
	if r.pt != nil {
		r.ptStamp()
	}
	r.remove(p.id, ReasonReplaced)
	r.flushSlow()
	return false
}

// detach drops the player's connection and keeps the seat.
func (r *room) detach(p *player, reason CloseReason) {
	if p.peer == nil {
		return
	}
	p.peer.Close(reason) // no-op when the connection closed it already
	p.peer = nil
	if !p.lost {
		p.lost, p.lostSince = true, r.tick
	}
	if r.pt != nil {
		r.ptLeave(p, reason, false)
	}
	r.logger.Info("player detached; seat held", "player_id", p.id, "reason", reason.String(), "grace_ticks", r.seat.ReconnectGrace)
}

// move queues one PlayerMove for a player.
func (r *room) move(id uint32, in MoveInput) {
	p := r.find(id)
	if p == nil {
		return
	}
	p.lastMoveTick, p.lastMsgTick = r.tick, r.tick
	if in.Seq <= p.lastAcceptedSeq {
		r.counters.inputsStale++
		return
	}
	p.lastAcceptedSeq = in.Seq
	if len(p.queue) >= r.cfg.InputQueueLen {
		// Drop the oldest: the newest inputs are the player's current intent,
		// and the queue never holds more latency than its length.
		copy(p.queue, p.queue[1:])
		p.queue = p.queue[:len(p.queue)-1]
		r.counters.inputsDropped++
	}
	p.queue = append(p.queue, queuedInput{
		seq:   in.Seq,
		input: world.Input{DirX: in.DirX, DirZ: in.DirZ, Run: in.Run, Yaw: in.Yaw},
	})
}

// ping answers a Ping from a joined player.
func (r *room) ping(id uint32, clientTimeMs uint64) {
	p := r.find(id)
	if p == nil {
		return
	}
	p.lastMsgTick = r.tick
	r.send(p, r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_Pong{Pong: &ufjv1.Pong{
		ClientTimeMs: clientTimeMs,
		ServerTick:   r.tick,
	}}}))
	r.flushSlow()
}

// step advances the session by one tick. For every player, in this order:
//
//  1. the fishing messages that arrived since the last tick, merged into
//     one intent, are applied;
//  2. at most one queued movement input is consumed (as "stand still" while
//     the player is fishing);
//  3. the angler ticks exactly once, and the pond is told if that put
//     the player's bait in the water or took it out.
//
// Then, every aiEveryTicks ticks, the fish AI steps once; a fish that takes
// a bait starts that player's bite in this tick.
//
// Then the tick's messages go out in a fixed order: CastRejected (already
// sent to its requester in step 1), then every BiteSignal and FishingResult
// of the tick, then the surface signs (each only to the players who can see
// it), then the one WorldSnapshot. A client that reads a snapshot
// has therefore already received the event that explains any change in it.
func (r *room) step() {
	r.tick++
	if r.pt != nil {
		r.ptStamp()
	}
	// The clock and the weather move on in an empty room too, so a player
	// who joins later gets the right time and a weather slot that never
	// went back. Their frames go out before every other message of the tick.
	worldFrames := r.stepWorld()
	if len(r.players) == 0 {
		return
	}
	for _, frame := range worldFrames {
		r.broadcast(frame)
	}
	r.updatePresence()
	if len(r.players) == 0 {
		r.flushSlow()
		return
	}
	states := make([]*ufjv1.PlayerState, 0, len(r.players))
	var fishStates []*ufjv1.FishingState
	var events []outFrame
	for _, p := range r.players {
		r.applyFishIntent(p)
		// (e): a fight runs only while the player is present; the reel
		// follows the latest ReelInput.
		p.angler.SetFrozen(!p.present)
		p.angler.SetReeling(p.reelWanted)

		before := p.state
		if len(p.queue) > 0 {
			next := p.queue[0]
			copy(p.queue, p.queue[1:])
			p.queue = p.queue[:len(p.queue)-1]
			input := next.input
			if p.angler.View().Phase != fishing.PhaseIdle {
				// Fishing: the input is consumed so last_input_seq keeps
				// advancing, but it is applied as "stand still".
				input.DirX, input.DirZ = 0, 0
			}
			p.state = world.Step(p.state, input, r.zone, r.dt)
			p.lastAppliedSeq = next.seq
			p.idleTicks = 0
		} else {
			// No input this tick: the player does not move. The moving and
			// running flags are cosmetic and keep their value for a few
			// ticks so jitter does not flicker the animation others see.
			p.idleTicks++
			if p.idleTicks > r.cfg.MovingHoldTicks {
				p.state.Moving = false
				p.state.Running = false
			}
		}
		p.movedLastTick = p.state.X != before.X || p.state.Z != before.Z
		r.drainBacklog(p)
		states = append(states, p.wireState())

		// The angler ticks, then the pond learns what that did to the
		// player's bait: it is in the water from the tick the float lands
		// until the tick the cast ends or a fish is hooked.
		viewBefore := p.angler.View()
		if out := r.tickAngler(p, viewBefore.Phase); out.all != nil || out.own != nil {
			events = append(events, out)
		}
		viewAfter := p.angler.View()
		r.syncBait(p, viewBefore.Phase, viewAfter)
		// The float counts as out for this tick if it was on the water
		// before the angler's Tick or is after it, so the player still gets
		// the swirl of the fish that bolted when their own bite ended.
		p.floatOut, p.baitMethod = false, ""
		for _, v := range []fishing.View{viewAfter, viewBefore} {
			if v.Phase == fishing.PhaseWaiting || v.Phase == fishing.PhaseBiting || v.Phase == fishing.PhaseFighting {
				p.floatOut, p.floatX, p.floatZ, p.baitMethod = true, v.FloatX, v.FloatZ, v.Method
			}
		}
	}

	// The fish AI runs on its own, slower beat. A fish that takes a bait is
	// offered to that player's angler, which starts the float signal in
	// this very tick.
	if r.tick%uint64(r.aiEveryTicks) == 0 {
		r.viewers = r.viewers[:0]
		for _, p := range r.players {
			r.viewers = append(r.viewers, fish.Point{X: p.state.X, Z: p.state.Z})
		}
		bites, signs := r.pond.Step(r.viewers, r.clock.phaseS(r.tick))
		r.addSigns(signs)
		for _, bite := range bites {
			if frame := r.offerBite(bite); frame != nil {
				events = append(events, outFrame{all: frame})
			}
		}
	}

	if r.pt != nil {
		r.ptTrack()
	}
	for _, p := range r.players {
		if fs := r.fishingState(p); fs != nil {
			fishStates = append(fishStates, fs)
		}
	}
	for _, out := range events {
		r.broadcastOut(out)
	}
	// CatchNews only to the players they belong to, after the results
	// they follow and before the signs and the snapshot.
	r.sendNews()
	r.sendSigns()
	r.broadcast(r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_Snapshot{Snapshot: &ufjv1.WorldSnapshot{
		ServerTick: r.tick,
		Players:    states,
		Fishing:    fishStates,
	}}}))
	r.flushSlow()
}

// drainBacklog is the jitter-buffer policy. Called once per tick after the
// player's one input was taken. A queue that stays above the target depth
// for InputDrainAfterTicks ticks in a row is cut back to the target by
// discarding its oldest inputs. Discarded inputs are never applied, so this
// cannot move the player; last_input_seq skips past them so the client stops
// replaying them.
func (r *room) drainBacklog(p *player) {
	if len(p.queue) <= r.cfg.InputTargetDepth {
		p.backlogTicks = 0
		return
	}
	p.backlogTicks++
	if p.backlogTicks < r.cfg.InputDrainAfterTicks {
		return
	}
	excess := len(p.queue) - r.cfg.InputTargetDepth
	p.lastAppliedSeq = p.queue[excess-1].seq
	copy(p.queue, p.queue[excess:])
	p.queue = p.queue[:len(p.queue)-excess]
	p.backlogTicks = 0
	r.counters.inputsDrained += uint64(excess)
}

// updatePresence classifies every player (present, not controlling,
// hidden, lost) and releases the seats that expired: the cast is
// abandoned, the result and PlayerLeft are broadcast and a remaining
// connection is closed with 4006. Expired players are collected first and
// removed after the loop over r.players.
func (r *room) updatePresence() {
	seat := r.seat
	var expired []uint32
	for _, p := range r.players {
		p.present = r.tick-p.lastMoveTick <= uint64(seat.PresentLease)
		if p.present {
			p.notPresentSince = 0
		} else if p.notPresentSince == 0 {
			p.notPresentSince = r.tick
		}
		dead := p.peer == nil || p.peer.Reason() != ReasonNone
		silent := r.tick-p.lastMsgTick >= uint64(seat.LostAfter)
		switch lost := dead || silent; {
		case lost && !p.lost:
			p.lost, p.lostSince = true, r.tick
		case !lost && p.lost:
			p.lost = false
		}
		moveAge := r.tick - max(p.lastMoveTick, p.joinedTick)
		p.away = p.lost || moveAge >= uint64(seat.AwayAfter)
		if p.lost {
			if r.tick-p.lostSince >= uint64(seat.ReconnectGrace) {
				expired = append(expired, p.id)
			}
		} else if moveAge >= uint64(seat.HiddenSeat) {
			expired = append(expired, p.id)
		}
	}
	for _, id := range expired {
		r.counters.seatsReleased++
		r.remove(id, ReasonSeatReleased)
	}
}

// closeAll removes every player, for shutdown. Detached players have no
// connection to close.
func (r *room) closeAll(reason CloseReason) {
	if r.pt != nil {
		r.ptStamp()
	}
	for _, p := range r.players {
		if r.pt != nil {
			r.ptLeave(p, reason, true)
		}
		if p.peer != nil {
			p.peer.Close(reason)
		}
		r.releaseJournal(p)
	}
	r.players = nil
	r.slow = nil
	for i := range r.spawnTaken {
		r.spawnTaken[i] = false
	}
}

// remove takes a player out without flushing slow peers; it reports whether
// the player existed. A running cast is abandoned first (a hooked fish ends
// as ABANDONED, a float is retrieved) and its result goes to everyone,
// the player included, through the same resultFrames as a tick's results
// (each recipient gets their copy); then the bait leaves the pond, the connection (if
// any) is closed with reason and the others get PlayerLeft.
func (r *room) remove(id uint32, reason CloseReason) bool {
	p := r.find(id)
	if p == nil {
		return false
	}
	before := p.angler.View().Phase
	if ev := p.angler.Abandon(); ev.Kind == fishing.EventResult {
		r.broadcastOut(r.resultOut(p, ev.Result))
		if r.pt != nil {
			r.ptResult(p, ev.Result, before)
		}
	}
	r.syncBait(p, before, p.angler.View())
	r.pond.RemoveBait(p.id)
	r.releaseJournal(p)
	for i, other := range r.players {
		if other == p {
			r.players = append(r.players[:i], r.players[i+1:]...)
			break
		}
	}
	r.spawnTaken[p.spawn] = false
	// Every way out of the room comes here, so every one frees the seat.
	if r.onSeatFreed != nil {
		r.onSeatFreed(p.userID, p.seatToken)
	}
	if p.peer != nil {
		p.peer.Close(reason)
	}
	if r.pt != nil {
		r.ptLeave(p, reason, true)
	}
	r.broadcast(r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_PlayerLeft{PlayerLeft: &ufjv1.PlayerLeft{PlayerId: id}}}))
	r.logger.Info("player left", "player_id", id, "reason", reason.String(), "players", len(r.players))
	return true
}

// flushSlow deals with the players whose send failed during the operation:
// a full queue (closed now as slow) or a connection that closed itself.
// The close reason decides between detach and removal (see leave).
// Removing a player sends PlayerLeft, which can fail further sends, hence
// the loop; it ends because each player is listed at most once at a time
// and every entry leaves it without a live peer.
func (r *room) flushSlow() {
	for len(r.slow) > 0 {
		id := r.slow[0]
		r.slow = r.slow[1:]
		p := r.find(id)
		if p == nil {
			continue
		}
		p.slowMarked = false
		if p.peer == nil {
			continue
		}
		reason := p.peer.Reason()
		if reason == ReasonNone {
			p.peer.Close(ReasonSlow)
			reason = ReasonSlow
			r.counters.peersSlow++
		}
		r.applyClose(p, reason)
	}
	r.slow = nil
}

func (r *room) broadcast(frame []byte) {
	for _, p := range r.players {
		r.send(p, frame)
	}
}

// outFrame is one event of a tick as each player receives it: own goes to
// the player owner, all to everyone else (and to owner too when own is nil).
type outFrame struct {
	all   []byte
	owner uint32
	own   []byte
}

// broadcastOut sends an outFrame to every player, each getting their copy.
func (r *room) broadcastOut(out outFrame) {
	for _, p := range r.players {
		if out.own != nil && p.id == out.owner {
			r.send(p, out.own)
		} else {
			r.send(p, out.all)
		}
	}
}

// send queues a frame for one player and notes the player as slow if the
// queue is full. It never blocks and never edits r.players.
func (r *room) send(p *player, frame []byte) {
	if frame == nil || p.peer == nil {
		return
	}
	if !p.peer.Send(frame) && !p.slowMarked {
		p.slowMarked = true
		r.slow = append(r.slow, p.id)
	}
}

// encode marshals a message. An error here means a bug in how the message
// was built, so it is logged and the message is skipped.
func (r *room) encode(msg *ufjv1.ServerMessage) []byte {
	frame, err := proto.Marshal(msg)
	if err != nil {
		r.logger.Error("encode server message", "err", err, "zone", r.zone.ID)
		return nil
	}
	return frame
}

func (r *room) find(id uint32) *player {
	for _, p := range r.players {
		if p.id == id {
			return p
		}
	}
	return nil
}

func (r *room) findUser(userID uuid.UUID) *player {
	for _, p := range r.players {
		if p.userID == userID {
			return p
		}
	}
	return nil
}

func (r *room) freeSpawn() int {
	for i, taken := range r.spawnTaken {
		if !taken {
			return i
		}
	}
	return -1
}

func (p *player) info() *ufjv1.PlayerInfo {
	return &ufjv1.PlayerInfo{PlayerId: p.id, DisplayName: p.name}
}

// wireState narrows the float64 simulation state to the float32 wire format.
// The simulation keeps the float64 values.
func (p *player) wireState() *ufjv1.PlayerState {
	return &ufjv1.PlayerState{
		PlayerId:     p.id,
		X:            float32(p.state.X),
		Z:            float32(p.state.Z),
		Yaw:          float32(p.state.Yaw),
		LastInputSeq: p.lastAppliedSeq,
		Moving:       p.state.Moving,
		Running:      p.state.Running,
		Away:         p.away,
	}
}
