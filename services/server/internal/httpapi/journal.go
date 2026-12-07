package httpapi

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/ufj/server/internal/auth"
	"github.com/ufj/server/internal/progress"
	"github.com/ufj/server/internal/uuid"
)

// GET /api/v1/me/journal (docs/design/phase-5-journal.md section 6 and
// section 11, item 1).

const (
	// journalTimeout bounds one read of an account's catches.
	journalTimeout = 2 * time.Second
	// JournalCacheTTL is how long a computed journal is served again. A
	// landed fish of the account drops it at once (Invalidate).
	JournalCacheTTL = 5 * time.Second
	// journalSweepAt: above this many cached accounts, expired entries are
	// swept on the next request.
	journalSweepAt = 1024
)

// JournalSource returns every landed fish of an account, records still
// waiting to be written included. store.JournalReader implements it.
type JournalSource interface {
	Catches(ctx context.Context, userID uuid.UUID) ([]progress.Catch, error)
}

// Journal computes journals for the endpoint: one read at a time per
// account (later requests wait for the running one), and the result
// served again for JournalCacheTTL unless a fish of the account landed.
type Journal struct {
	source JournalSource
	rules  *progress.Rules
	ttl    time.Duration
	now    func() time.Time

	mu      sync.Mutex
	entries map[uuid.UUID]*journalEntry
}

type journalEntry struct {
	// gen counts invalidations; a read started under an older gen is not
	// cached.
	gen    uint64
	view   *progress.View
	viewAt time.Time
	call   *journalCall
}

type journalCall struct {
	done chan struct{}
	gen  uint64
	view progress.View
	err  error
}

// NewJournal returns the journal service of the endpoint.
func NewJournal(source JournalSource, rules *progress.Rules) *Journal {
	return &Journal{source: source, rules: rules, ttl: JournalCacheTTL, now: time.Now, entries: map[uuid.UUID]*journalEntry{}}
}

// Invalidate drops the cached journal of an account and keeps a read that
// is running now from being cached. The rooms call it (through the catch
// sink) when a fish of the account lands; it never blocks for long.
func (j *Journal) Invalidate(userID uuid.UUID) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if e := j.entries[userID]; e != nil {
		e.gen++
		e.view = nil
	}
}

// View returns the account's journal.
func (j *Journal) View(ctx context.Context, userID uuid.UUID) (progress.View, error) {
	j.mu.Lock()
	if len(j.entries) > journalSweepAt {
		j.sweepLocked()
	}
	e := j.entries[userID]
	if e == nil {
		e = &journalEntry{}
		j.entries[userID] = e
	}
	if e.view != nil && j.now().Sub(e.viewAt) < j.ttl {
		v := *e.view
		j.mu.Unlock()
		return v, nil
	}
	// A running read is shared only if it started after the last
	// Invalidate: one that started before may miss the fish that caused it.
	call := e.call
	if call == nil || call.gen != e.gen {
		call = &journalCall{done: make(chan struct{}), gen: e.gen}
		e.call = call
		// The read runs on its own clock, not the first caller's: a caller
		// that gives up must not fail the others waiting on it.
		go j.read(context.WithoutCancel(ctx), userID, e, call)
	}
	j.mu.Unlock()

	select {
	case <-call.done:
		return call.view, call.err
	case <-ctx.Done():
		return progress.View{}, ctx.Err()
	}
}

func (j *Journal) read(ctx context.Context, userID uuid.UUID, e *journalEntry, call *journalCall) {
	ctx, cancel := context.WithTimeout(ctx, journalTimeout)
	defer cancel()
	catches, err := j.source.Catches(ctx, userID)
	if err == nil {
		jr := progress.NewJournal(j.rules)
		for _, c := range catches {
			jr.Add(c)
		}
		call.view = jr.View()
	}
	call.err = err

	j.mu.Lock()
	if e.call == call {
		e.call = nil
	}
	if err == nil && call.gen == e.gen {
		v := call.view
		e.view, e.viewAt = &v, j.now()
	}
	j.mu.Unlock()
	close(call.done)
}

// sweepLocked removes entries with nothing cached worth keeping and no read
// running.
func (j *Journal) sweepLocked() {
	now := j.now()
	for id, e := range j.entries {
		if e.call == nil && (e.view == nil || now.Sub(e.viewAt) >= j.ttl) {
			delete(j.entries, id)
		}
	}
}

func (h *accountsAPI) journal(w http.ResponseWriter, r *http.Request, u auth.User) {
	if h.a.Journal == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorBody{Error: "unavailable"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), journalTimeout)
	defer cancel()
	v, err := h.a.Journal.View(ctx, u.ID)
	if err != nil {
		h.api.logger.ErrorContext(r.Context(), "journal", "err", err, "user_id", u.ID.String())
		writeJSON(w, http.StatusServiceUnavailable, errorBody{Error: "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, v)
}
