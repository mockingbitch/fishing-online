package session

import (
	"context"
	"time"

	"github.com/ufj/server/internal/progress"
	ufjv1 "github.com/ufj/server/internal/protocol/ufj/v1"
	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/uuid"
)

// The fish journal of a seat (docs/design/phase-5-journal.md section 5 and
// section 11, items 2 to 5).
//
// A seat loads its player's journal off the tick when it is created. Until
// the journal is loaded, landed fish wait in a backlog; once it is, the
// backlog is added and whatever it made new goes out as late CatchNews.
// Loads are shared per account (one flight per user id at a time) and
// cancelled when no seat waits for them any more.

// JournalSource returns every landed fish of an account, sorted by
// (caught_at, catch_id), including records still waiting to be written.
// store.JournalReader implements it.
type JournalSource interface {
	Catches(ctx context.Context, userID uuid.UUID) ([]progress.Catch, error)
}

type journalState uint8

const (
	journalNone journalState = iota
	journalLoading
	journalLoaded
	journalFailed
)

// MaxLastNews is how many CatchNews a seat keeps to send again on resume.
const MaxLastNews = 8

// journalFlight is one load of an account's journal. It lives on the session
// goroutine; the loader goroutine only reads userID, cutoff and its context.
type journalFlight struct {
	userID uuid.UUID
	// cutoff is when the seat that started the flight was created. Fish
	// caught before it cannot be in any backlog, so the loader adds them to
	// the journal off the tick; the rest are handed back for the tick to
	// merge with the backlog.
	cutoff time.Time
	// waiters counts seats in journalLoading on this flight.
	waiters int
	// cancelled: nobody waited any more and the context was cancelled. A
	// seat that comes back meanwhile waits on it and gets a new flight when
	// it reports; its result, even a successful one, is never applied.
	cancelled bool
	cancel    context.CancelFunc
}

// journalResult is what a loader hands back through cmdJournal.
type journalResult struct {
	flight  *journalFlight
	journal *progress.Journal // nil when err is set
	// rest are the account's fish caught at or after flight.cutoff, sorted.
	rest []progress.Catch
	err  error
}

type backlogCatch struct {
	c    progress.Catch
	tick uint64 // the tick the fish landed
}

type sentNews struct {
	tick  uint64 // the tick the frame was sent
	frame []byte
}

type queuedNews struct {
	playerID uint32
	frame    []byte
}

func (r *room) journalEnabled() bool { return r.rules != nil && r.launch != nil }

// wantJournal starts loading a seat's journal if it has none yet.
func (r *room) wantJournal(p *player) {
	if !r.journalEnabled() {
		return
	}
	if p.jstate == journalNone || p.jstate == journalFailed {
		r.startJournal(p)
	}
}

// startJournal puts the seat in journalLoading on the account's flight,
// starting one if none runs.
func (r *room) startJournal(p *player) {
	p.jstate = journalLoading
	if f := r.flights[p.userID]; f != nil {
		f.waiters++
		p.flight = f
		return
	}
	f := &journalFlight{userID: p.userID, cutoff: p.seatSince, waiters: 1}
	if r.flights == nil {
		r.flights = map[uuid.UUID]*journalFlight{}
	}
	r.flights[p.userID] = f
	p.flight = f
	r.counters.journalLoads++
	r.launch(f)
}

// releaseJournal is called when a seat goes away: its flight loses a waiter
// and is cancelled when nobody waits any more.
func (r *room) releaseJournal(p *player) {
	f := p.flight
	p.flight = nil
	if f == nil {
		return
	}
	f.waiters--
	if f.waiters <= 0 && !f.cancelled {
		f.cancelled = true
		if f.cancel != nil {
			f.cancel()
		}
	}
}

// applyJournal takes a loader's result. It does not look at connection
// generations: the journal belongs to the seat, not to a connection. It
// applies only to the seat of the flight's account that is loading on that
// very flight.
func (r *room) applyJournal(res journalResult) {
	f := res.flight
	if r.flights[f.userID] == f {
		delete(r.flights, f.userID)
	}
	p := r.findUser(f.userID)
	if p == nil || p.jstate != journalLoading || p.flight != f {
		return
	}
	p.flight = nil
	if f.cancelled {
		// The flight was cancelled when an earlier seat of the account left,
		// and this seat came back while it still ran. Its result is never
		// used, even a successful one: it may have read the history before
		// the earlier seat's last fish were stored, and those fish left with
		// that seat's backlog. Load again for the seat that waits now.
		p.jstate = journalNone
		r.startJournal(p)
		return
	}
	if res.err != nil || res.journal == nil {
		p.jstate = journalFailed
		p.journalFailedTick = r.tick
		r.counters.journalFailures++
		r.logger.Error("journal load failed; personal bests and stamps wait for the next try",
			"player_id", p.id, "user_id", p.userID.String(), "backlog", len(p.backlog), "err", res.err)
		return
	}
	j := res.journal
	inBacklog := make(map[uuid.UUID]bool, len(p.backlog))
	for _, b := range p.backlog {
		if b.c.CatchID != uuid.Nil {
			inBacklog[b.c.CatchID] = true
		}
	}
	// 1. History caught since the cutoff that is not in the backlog (the
	// backlog has fresher, tick-ordered copies of the others).
	for _, c := range res.rest {
		if c.CatchID != uuid.Nil && inBacklog[c.CatchID] {
			continue
		}
		j.Add(c)
	}
	// 2. The backlog, each fish a late CatchNews if it made something new.
	for _, b := range p.backlog {
		if ch := j.Add(b.c); !ch.Empty() {
			r.queueNews(p, b, ch)
		}
	}
	// 3.
	p.backlog = nil
	p.journal = j
	p.jstate = journalLoaded
	r.sendNews()
	r.flushSlow()
}

// journalCatch is called for every landed fish of a seat, after its
// FishingResult was built.
func (r *room) journalCatch(p *player, c progress.Catch) {
	if !r.journalEnabled() {
		return
	}
	b := backlogCatch{c: c, tick: r.tick}
	if p.jstate == journalLoaded {
		if ch := p.journal.Add(c); !ch.Empty() {
			r.queueNews(p, b, ch)
		}
		return
	}
	if len(p.backlog) >= r.journalBacklogLen {
		dropped := p.backlog[0]
		p.backlog = append(p.backlog[:0], p.backlog[1:]...)
		r.counters.journalBacklogDropped++
		r.logger.Error("journal backlog full; oldest fish dropped from this seat's news",
			"player_id", p.id, "user_id", p.userID.String(), "catch_id", dropped.c.CatchID.String(), "backlog_len", r.journalBacklogLen)
	}
	p.backlog = append(p.backlog, b)
	if p.jstate == journalFailed && r.tick-p.journalFailedTick >= r.journalRetryTicks {
		r.startJournal(p)
	}
}

// queueNews encodes a CatchNews for the seat; sendNews sends it.
func (r *room) queueNews(p *player, b backlogCatch, ch progress.Change) {
	frame := r.encode(&ufjv1.ServerMessage{Payload: &ufjv1.ServerMessage_CatchNews{CatchNews: &ufjv1.CatchNews{
		SpeciesId:     b.c.SpeciesID,
		WeightG:       b.c.WeightG,
		PersonalBest:  ch.PersonalBest,
		PreviousBestG: ch.PreviousBestG,
		NewStamps:     ch.NewStamps,
		CatchTick:     b.tick,
	}}})
	if frame != nil {
		r.news = append(r.news, queuedNews{playerID: p.id, frame: frame})
	}
}

// sendNews sends the queued CatchNews, each to its own player only, and
// keeps the last MaxLastNews of each seat for resume.
func (r *room) sendNews() {
	for _, n := range r.news {
		p := r.find(n.playerID)
		if p == nil {
			continue
		}
		r.send(p, n.frame)
		p.lastNews = append(p.lastNews, sentNews{tick: r.tick, frame: n.frame})
		if extra := len(p.lastNews) - MaxLastNews; extra > 0 {
			p.lastNews = append(p.lastNews[:0], p.lastNews[extra:]...)
		}
	}
	r.news = r.news[:0]
}

// landedCatch is the journal's view of a landed fish: the record's id and
// time when one was made, otherwise the tick's clock and no id.
func landedCatch(rec store.CatchRecord) progress.Catch {
	return progress.Catch{CatchID: rec.CatchID, SpeciesID: rec.SpeciesID, WeightG: rec.WeightG, CaughtAt: rec.CaughtAt}
}

// launch starts the loader goroutine of a flight. It runs on the session
// goroutine; the result comes back as cmdJournal.
func (s *Session) launch(f *journalFlight) {
	ctx, cancel := context.WithCancel(s.ctx)
	f.cancel = cancel
	userID, cutoff := f.userID, f.cutoff
	s.loaders.Add(1)
	go func() {
		defer s.loaders.Done()
		defer cancel()
		j, rest, err := s.loadJournal(ctx, userID, cutoff)
		res := journalResult{flight: f, journal: j, rest: rest, err: err}
		select {
		case s.cmds <- command{kind: cmdJournal, journal: res}:
		case <-s.ctx.Done():
		}
	}()
}

// loadJournal reads the account's catches with retries and builds the
// journal of those caught before cutoff. It never touches room state.
func (s *Session) loadJournal(ctx context.Context, userID uuid.UUID, cutoff time.Time) (*progress.Journal, []progress.Catch, error) {
	delay := s.cfg.JournalBackoffMin
	var (
		catches []progress.Catch
		err     error
	)
	for attempt := 1; ; attempt++ {
		actx, cancel := context.WithTimeout(ctx, s.cfg.JournalAttemptTimeout)
		catches, err = s.cfg.Journal.Catches(actx, userID)
		cancel()
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if attempt >= s.cfg.JournalAttempts {
			return nil, nil, err
		}
		s.logger.Warn("journal load failed; retrying", "user_id", userID.String(), "attempt", attempt, "retry_in", delay, "err", err)
		t := time.NewTimer(delay)
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return nil, nil, ctx.Err()
		}
		delay = min(delay*2, s.cfg.JournalBackoffMax)
	}
	j, rest := buildJournal(s.rules, catches, cutoff)
	return j, rest, nil
}

// buildJournal adds the catches caught before cutoff to a new journal, in
// (caught_at, catch_id) order, and returns the others in the same order.
func buildJournal(rules *progress.Rules, catches []progress.Catch, cutoff time.Time) (*progress.Journal, []progress.Catch) {
	catches = append([]progress.Catch(nil), catches...)
	store.SortCatches(catches)
	j := progress.NewJournal(rules)
	var rest []progress.Catch
	for _, c := range catches {
		if c.CaughtAt.Before(cutoff) {
			j.Add(c)
		} else {
			rest = append(rest, c)
		}
	}
	return j, rest
}
