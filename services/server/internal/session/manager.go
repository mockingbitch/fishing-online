package session

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/ufj/server/internal/fish"
	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/progress"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/uuid"
)

// Manager owns the sessions of the process: at most one per zone, created
// the first time someone joins the zone and kept until shutdown. Sessions
// live in memory only.
type Manager struct {
	ctx    context.Context
	cfg    Config
	logger *slog.Logger
	zones  map[string]*gamedata.Zone
	// fishing holds one fishing setup per zone, built at startup so that
	// bad fishing data stops the process instead of the first join.
	fishing map[string]*fishing.Config
	// ponds holds the fish AI setup of each zone.
	ponds map[string]*fish.Config
	// seat is fishing.json's session block in ticks; gear the loadout of
	// catch records.
	seat gamedata.SessionTicks
	gear *gamedata.Gear
	// rules is the weight classes and stamps, checked at startup.
	rules *progress.Rules
	// world is the clock and the weather every room shares.
	world worldSetup
	// dataHash is the hash of the game data (gamedata.Data.Hash). A join
	// must declare exactly this value; catch records carry it.
	dataHash string
	// metrics holds the series of every zone, created here so a scrape
	// shows each zone (players 0) before anyone joins it. Empty when
	// cfg.Metrics is nil. Never changes after NewManager.
	metrics map[string]*roomMetrics

	// mu guards the sessions map and the seat book (seats.go): seats,
	// gates, nextSeatToken. Session state is never behind a lock; it belongs
	// to the session goroutine. mu is never held while waiting for anything.
	mu       sync.Mutex
	sessions map[string]*Session
	// seats is the account's one seat on the server; gates the accounts
	// whose Join is running (lockUser).
	seats         map[uuid.UUID]seatEntry
	gates         map[uuid.UUID]chan struct{}
	nextSeatToken uint64
	wg            sync.WaitGroup
}

// NewManager returns a manager whose sessions stop when ctx is cancelled.
func NewManager(ctx context.Context, data *gamedata.Data, cfg Config, logger *slog.Logger) (*Manager, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	// Never an empty hash: "" == "" would let every client without one in.
	if !gamedata.ValidHash(data.Hash) {
		return nil, fmt.Errorf("game data hash %q is not 64 lowercase hex characters (data not read by gamedata.Load?)", data.Hash)
	}
	// A step must be far smaller than the zone's geometry at this tick rate;
	// a zone that breaks this would let players cross water.
	for _, zone := range data.Zones {
		if err := zone.CheckTickRate(cfg.TickRateHz); err != nil {
			return nil, fmt.Errorf("game data does not fit the tick rate: %w", err)
		}
	}
	seat, err := data.Fishing.SessionTicks(cfg.TickRateHz)
	if err != nil {
		return nil, fmt.Errorf("game data does not fit the tick rate: %w", err)
	}
	rules, err := progress.NewRules(data)
	if err != nil {
		return nil, fmt.Errorf("game data progression: %w", err)
	}
	// The clock and the weather must be whole ticks at this rate (rule 6 of
	// docs/content/world/day-night-weather.md section 4) and the salt set.
	world, err := newWorldSetup(data, cfg)
	if err != nil {
		return nil, err
	}
	fishCfgs := make(map[string]*fishing.Config, len(data.Zones))
	pondCfgs := make(map[string]*fish.Config, len(data.Zones))
	for id := range data.Zones {
		fc, err := fishing.NewConfig(data, id, cfg.TickRateHz)
		if err != nil {
			return nil, fmt.Errorf("game data does not fit the tick rate: %w", err)
		}
		fishCfgs[id] = fc
		// The fish AI steps every tickRate/stepHz ticks, so the tick rate
		// must be a whole multiple of its step rate.
		if _, err := data.Fishing.AISteps(cfg.TickRateHz); err != nil {
			return nil, fmt.Errorf("game data does not fit the tick rate: %w", err)
		}
		pc, err := fish.NewConfig(data, id)
		if err != nil {
			return nil, err
		}
		pondCfgs[id] = pc
	}
	roomMetrics := map[string]*roomMetrics{}
	if cfg.Metrics != nil {
		ids := make([]string, 0, len(data.Zones))
		for id := range data.Zones {
			ids = append(ids, id)
		}
		slices.Sort(ids) // registration order is exposition order
		for _, id := range ids {
			roomMetrics[id] = newRoomMetrics(cfg.Metrics, id, data.Zones[id].MaxPlayers)
		}
	}
	return &Manager{
		metrics:  roomMetrics,
		dataHash: data.Hash,
		seat:     seat,
		gear:     data.Gear,
		rules:    rules,
		world:    world,
		fishing:  fishCfgs,
		ponds:    pondCfgs,
		ctx:      ctx,
		cfg:      cfg,
		logger:   logger,
		zones:    data.Zones,
		sessions: make(map[string]*Session),
		seats:    make(map[uuid.UUID]seatEntry),
		gates:    make(map[uuid.UUID]chan struct{}),
	}, nil
}

// NewPeer returns a peer with the configured outbound queue length.
func (m *Manager) NewPeer() *Peer { return NewPeer(m.cfg.OutboundQueueLen) }

// TickRateHz returns the tick rate of the sessions.
func (m *Manager) TickRateHz() int { return m.cfg.TickRateHz }

// DataHash returns the game data hash a join must declare.
func (m *Manager) DataHash() string { return m.dataHash }

// Join handles a JoinSession. Exactly one of the results is meaningful:
// a Member on success (the Welcome is then already queued on peer), a
// rejection reason when member is nil and err is nil, or an error when the
// server is shutting down or ctx ended.
//
// An account has one seat on the whole server (seats.go). Join:
//
//  1. takes the account's gate, so Joins of one account run one at a time;
//  2. if the book puts the seat in another zone, asks that room to evict
//     it: with no_takeover and the seat actively played the room refuses
//     and so does Join (ALREADY_PLAYING); otherwise the player is removed
//     as replaced (a hooked fish ends ABANDONED and is not saved, the old
//     connection closes with 4004, the others get PlayerLeft) and the room
//     frees the seat;
//  3. reserves the seat in the new zone before its room sees the player;
//  4. lets the room admit or resume the player, which records the seat;
//  5. drops the reservation if the room refused.
//
// If the new zone is full after step 2, the old seat is gone all the same
// (the accepted cost of design section 4).
//
// Before step 1 the request itself is checked, in this order, so a request
// with several problems always gets the same reason and a refused one never
// touches the account's seat: protocol version (PROTOCOL_VERSION), then the
// declared game data hash (GAME_DATA_MISMATCH; empty is a mismatch), then
// the zone (UNKNOWN_ZONE). The room does not check the hash again.
// docs/design/phase-7-game-data-version.md section 5.
func (m *Manager) Join(ctx context.Context, req JoinRequest, peer *Peer) (*Member, ufjv1.JoinRejected_Reason, error) {
	// Version first: a client from another protocol version may not agree
	// with us on what a zone id is.
	if req.ProtocolVersion != CurrentProtocolVersion {
		return nil, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION, nil
	}
	// Then the data: a client built with other data may not agree with us
	// on the zones either. Compared exactly; a client hash in another case
	// or with spaces is a mismatch too.
	if req.GameDataSHA256 != m.dataHash {
		client := req.GameDataSHA256
		if !gamedata.ValidHash(client) {
			client = fmt.Sprintf("invalid (%d bytes)", len(req.GameDataSHA256))
		}
		m.logger.InfoContext(ctx, "join rejected: game data mismatch", "user_id", req.UserID,
			"server_sha256", m.dataHash, "client_sha256", client)
		return nil, ufjv1.JoinRejected_REASON_GAME_DATA_MISMATCH, nil
	}
	if _, ok := m.zones[req.ZoneID]; !ok {
		return nil, ufjv1.JoinRejected_REASON_UNKNOWN_ZONE, nil
	}
	unlock, err := m.lockUser(ctx, req.UserID)
	if err != nil {
		return nil, 0, err
	}
	defer unlock()

	s, ok, err := m.sessionFor(req.ZoneID)
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		return nil, ufjv1.JoinRejected_REASON_UNKNOWN_ZONE, nil
	}

	if prev, had := m.seatOf(req.UserID); had && prev.zoneID != req.ZoneID {
		old := m.session(prev.zoneID)
		if old != nil {
			refused, err := old.evict(ctx, req.UserID, req.NoTakeover)
			if err != nil {
				return nil, 0, err
			}
			if refused {
				return nil, ufjv1.JoinRejected_REASON_ALREADY_PLAYING, nil
			}
		}
		// The room freed the seat if it held the player; this only clears
		// an entry whose player was already gone.
		m.releaseSeat(req.UserID, prev.zoneID, prev.token)
	}

	req.SeatToken = m.reserveSeat(req.UserID, req.ZoneID)
	member, reason, err := s.join(ctx, req, peer)
	if member == nil {
		// Only our own reservation: a seat the room kept (refused resume)
		// carries an older token and stays.
		m.releaseSeat(req.UserID, req.ZoneID, req.SeatToken)
	}
	return member, reason, err
}

func (m *Manager) sessionFor(zoneID string) (*Session, bool, error) {
	zone, ok := m.zones[zoneID]
	if !ok {
		return nil, false, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[zoneID]; ok {
		return s, true, nil
	}
	// Checked under the lock so Wait cannot miss a session started late.
	if m.ctx.Err() != nil {
		return nil, false, ErrClosed
	}
	s := newSession(zone, m.fishing[zoneID], m.ponds[zoneID], m.world, m.rules, m.cfg, m.logger)
	s.metrics = m.metrics[zoneID] // nil when metrics are off
	s.room.seat = m.seat
	s.room.gear = m.gear
	s.room.dataHash = m.dataHash
	s.room.onSeatTaken = func(user uuid.UUID, token uint64) { m.takeSeat(user, zoneID, token) }
	s.room.onSeatFreed = func(user uuid.UUID, token uint64) { m.releaseSeat(user, zoneID, token) }
	m.sessions[zoneID] = s
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		s.run(m.ctx)
	}()
	return s, true, nil
}

// Wait blocks until every session goroutine has returned. Call it after
// cancelling the manager's context.
func (m *Manager) Wait() {
	// Taking the lock orders Wait after any sessionFor that saw a live
	// context and is about to call wg.Add.
	m.mu.Lock()
	m.mu.Unlock() //nolint:staticcheck // empty critical section is the point
	m.wg.Wait()
}
