package session

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/ufj/server/internal/fish"
	"github.com/ufj/server/internal/fishing"
	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/progress"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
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

	// mu guards the sessions map only. Session state is never behind a lock;
	// it belongs to the session goroutine.
	mu       sync.Mutex
	sessions map[string]*Session
	wg       sync.WaitGroup
}

// NewManager returns a manager whose sessions stop when ctx is cancelled.
func NewManager(ctx context.Context, data *gamedata.Data, cfg Config, logger *slog.Logger) (*Manager, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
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
	return &Manager{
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
	}, nil
}

// NewPeer returns a peer with the configured outbound queue length.
func (m *Manager) NewPeer() *Peer { return NewPeer(m.cfg.OutboundQueueLen) }

// TickRateHz returns the tick rate of the sessions.
func (m *Manager) TickRateHz() int { return m.cfg.TickRateHz }

// Join handles a JoinSession. Exactly one of the results is meaningful:
// a Member on success (the Welcome is then already queued on peer), a
// rejection reason when member is nil and err is nil, or an error when the
// server is shutting down or ctx ended.
func (m *Manager) Join(ctx context.Context, req JoinRequest, peer *Peer) (*Member, ufjv1.JoinRejected_Reason, error) {
	// Version first: a client from another protocol version may not agree
	// with us on what a zone id is.
	if req.ProtocolVersion != CurrentProtocolVersion {
		return nil, ufjv1.JoinRejected_REASON_PROTOCOL_VERSION, nil
	}
	s, ok, err := m.sessionFor(req.ZoneID)
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		return nil, ufjv1.JoinRejected_REASON_UNKNOWN_ZONE, nil
	}
	return s.join(ctx, req, peer)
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
	s.room.seat = m.seat
	s.room.gear = m.gear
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
