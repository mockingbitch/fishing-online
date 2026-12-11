package session

import (
	"context"

	"github.com/ufj/server/internal/uuid"
)

// The server-wide seat book (docs/design/phase-6-river-step0.md section 4;
// PLAN.md section 16, "Chỗ trong hồ"): every account has at most one seat
// on the whole server, not one per zone.
//
// seats[user] names the zone whose room holds the account's player and the
// token that player carries. The token tells one seat of an account from
// the next, so a room that frees an old seat never erases a newer one.
//
// Who writes the book:
//
//   - Manager.Join, holding the account's gate (lockUser): it reserves a
//     seat before the new room sees the player and drops the reservation
//     if the room refuses.
//   - A room, on its own goroutine: seatTaken when it admits or resumes the
//     account (only ever inside a gated Join), seatFreed in room.remove, the
//     one place every way out of a room goes through. detach keeps the seat
//     (the player is still in the room) and closeAll at shutdown leaves the
//     book as it is.
//
// Lock order and why it cannot deadlock: m.mu is only ever held for a few
// map operations and never while waiting for anything. The account gate is
// held while waiting for rooms, but a room never waits for a gate. So the
// wait-for graph has only gate -> room edges and no cycle.

// seatEntry is one entry of the seat book.
type seatEntry struct {
	zoneID string
	token  uint64
}

// lockUser takes the account's gate: Joins of one account run one at a
// time, so the book read at the start of a Join is still true when its
// room answers. It waits for an earlier Join of the account without holding
// m.mu and gives up when ctx or the manager's context ends. The returned
// function opens the gate again; call it exactly once.
func (m *Manager) lockUser(ctx context.Context, user uuid.UUID) (func(), error) {
	for {
		m.mu.Lock()
		if m.ctx.Err() != nil {
			m.mu.Unlock()
			return nil, ErrClosed
		}
		busy, held := m.gates[user]
		if !held {
			gate := make(chan struct{})
			m.gates[user] = gate
			m.mu.Unlock()
			return func() {
				m.mu.Lock()
				delete(m.gates, user)
				m.mu.Unlock()
				close(gate)
			}, nil
		}
		m.mu.Unlock()
		select {
		case <-busy:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-m.ctx.Done():
			return nil, ErrClosed
		}
	}
}

// seatOf returns the account's entry in the book.
func (m *Manager) seatOf(user uuid.UUID) (seatEntry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.seats[user]
	return s, ok
}

// reserveSeat allocates a token for a Join to zoneID and writes the entry
// unless the account already has one (then the seat is in zoneID itself:
// Join evicted any other zone first, and the room's resume keeps the
// existing token).
func (m *Manager) reserveSeat(user uuid.UUID, zoneID string) uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextSeatToken++
	token := m.nextSeatToken
	if _, ok := m.seats[user]; !ok {
		m.seats[user] = seatEntry{zoneID: zoneID, token: token}
	}
	return token
}

// takeSeat records that zoneID's room now holds the account with token.
// Called by the room goroutine on admit and on resume.
func (m *Manager) takeSeat(user uuid.UUID, zoneID string, token uint64) {
	m.mu.Lock()
	m.seats[user] = seatEntry{zoneID: zoneID, token: token}
	m.mu.Unlock()
}

// releaseSeat deletes the account's entry only if it still names zoneID and
// token: a late release of an old seat never erases a newer one.
func (m *Manager) releaseSeat(user uuid.UUID, zoneID string, token uint64) {
	m.mu.Lock()
	if s, ok := m.seats[user]; ok && s.zoneID == zoneID && s.token == token {
		delete(m.seats, user)
	}
	m.mu.Unlock()
}

// session returns the running session of a zone, if any.
func (m *Manager) session(zoneID string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[zoneID]
}
