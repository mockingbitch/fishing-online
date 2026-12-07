// Package authtest provides an in-memory account store for tests of the
// packages that sit on top of internal/auth.
package authtest

import (
	"context"
	"sync"
	"time"

	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"
)

// MemStore implements auth.Store and httpapi.CatchLister in memory. Setting
// Err makes every call fail with it, like a database that is down.
type MemStore struct {
	mu      sync.Mutex
	byName  map[string]*row
	byID    map[uuid.UUID]*row
	catches map[uuid.UUID][]store.CatchSummary
	err     error
	// Calls counts the calls of each method.
	Calls map[string]int
}

type row struct {
	user store.User
	hash string
}

// NewMemStore returns an empty store.
func NewMemStore() *MemStore {
	return &MemStore{byName: map[string]*row{}, byID: map[uuid.UUID]*row{}, catches: map[uuid.UUID][]store.CatchSummary{}, Calls: map[string]int{}}
}

// SetErr makes every following call fail with err (nil: work again).
func (m *MemStore) SetErr(err error) {
	m.mu.Lock()
	m.err = err
	m.mu.Unlock()
}

func (m *MemStore) enter(name string) error {
	m.Calls[name]++
	return m.err
}

// CreateUser implements auth.Store.
func (m *MemStore) CreateUser(_ context.Context, username, displayName, hash string) (store.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.enter("CreateUser"); err != nil {
		return store.User{}, err
	}
	if _, ok := m.byName[username]; ok {
		return store.User{}, store.ErrUsernameTaken
	}
	id, err := uuid.New()
	if err != nil {
		return store.User{}, err
	}
	r := &row{user: store.User{ID: id, DisplayName: displayName}, hash: hash}
	m.byName[username] = r
	m.byID[id] = r
	return r.user, nil
}

// UserByUsername implements auth.Store.
func (m *MemStore) UserByUsername(_ context.Context, username string) (store.User, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.enter("UserByUsername"); err != nil {
		return store.User{}, "", err
	}
	r, ok := m.byName[username]
	if !ok {
		return store.User{}, "", store.ErrNotFound
	}
	return r.user, r.hash, nil
}

// UserByID implements auth.Store.
func (m *MemStore) UserByID(_ context.Context, id uuid.UUID) (store.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.enter("UserByID"); err != nil {
		return store.User{}, err
	}
	r, ok := m.byID[id]
	if !ok {
		return store.User{}, store.ErrNotFound
	}
	return r.user, nil
}

// BumpEpoch implements auth.Store.
func (m *MemStore) BumpEpoch(_ context.Context, id uuid.UUID, expect int32) (int32, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.enter("BumpEpoch"); err != nil {
		return 0, false, err
	}
	r, ok := m.byID[id]
	if !ok || r.user.Epoch != expect {
		return 0, false, nil
	}
	r.user.Epoch++
	return r.user.Epoch, true, nil
}

// AddCatch stores a catch for RecentCatches.
func (m *MemStore) AddCatch(id uuid.UUID, c store.CatchSummary) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.catches[id] = append([]store.CatchSummary{c}, m.catches[id]...)
}

// RecentCatches implements httpapi.CatchLister; limit is already clamped
// by the caller and clamped again here like the real store.
func (m *MemStore) RecentCatches(_ context.Context, id uuid.UUID, limit int) ([]store.CatchSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.enter("RecentCatches"); err != nil {
		return nil, err
	}
	m.Calls["limit"] = limit
	limit = min(max(limit, store.MinRecentCatches), store.MaxRecentCatches)
	cs := m.catches[id]
	if len(cs) > limit {
		cs = cs[:limit]
	}
	return append([]store.CatchSummary{}, cs...), nil
}

// FixedClock is a settable clock for auth.Config.Now.
type FixedClock struct {
	mu  sync.Mutex
	now time.Time
}

// NewClock starts a clock at t.
func NewClock(t time.Time) *FixedClock { return &FixedClock{now: t} }

// Now returns the clock's time.
func (c *FixedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock forward.
func (c *FixedClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}
