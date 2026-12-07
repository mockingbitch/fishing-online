// Package progress derives a player's fish journal from their landed fish and
// the game data: weight classes, personal bests, stamps and totals
// (docs/design/phase-5-journal.md section 3).
//
// It is pure: no I/O, no clock, no goroutines. The room and the journal
// endpoint share this code, so the journal a player sees after a landing and
// the one recomputed from catch_records agree. Nothing here is stored: a
// catch's class is recomputed from its weight_g and the current game data.
package progress

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/ufj/server/internal/gamedata"
	"github.com/ufj/server/internal/uuid"
)

// Rules is the game data the journal is computed from.
type Rules struct {
	prog *gamedata.Progression
	// species in file order; byID indexes it.
	species []*gamedata.Species
	byID    map[string]*gamedata.Species
	// minRank is the rank of each stamp's MinClass, by stamp index.
	minRank []int
}

// NewRules checks that every reference of progression resolves against the
// species of d. Load already checks this; NewRules refuses rather than
// panics on data built some other way.
func NewRules(d *gamedata.Data) (*Rules, error) {
	if d == nil || d.Progression == nil {
		return nil, errors.New("progress: game data has no progression")
	}
	if len(d.Progression.WeightClasses) == 0 {
		return nil, errors.New("progress: progression has no weight classes")
	}
	r := &Rules{prog: d.Progression, species: d.Species, byID: make(map[string]*gamedata.Species, len(d.Species))}
	for _, sp := range d.Species {
		r.byID[sp.ID] = sp
	}
	var errs []error
	for _, st := range d.Progression.Stamps {
		rank := d.Progression.ClassIndex(st.When.MinClass)
		if rank < 0 {
			errs = append(errs, fmt.Errorf("progress: stamp %s: unknown weight class %q", st.ID, st.When.MinClass))
		}
		r.minRank = append(r.minRank, rank)
		if st.When.MinCount < 1 {
			errs = append(errs, fmt.Errorf("progress: stamp %s: minCount %d must be >= 1", st.ID, st.When.MinCount))
		}
		if (st.When.Species == "") == (len(st.When.SpeciesAll) == 0) {
			errs = append(errs, fmt.Errorf("progress: stamp %s: needs exactly one of species, speciesAll", st.ID))
		}
		for _, id := range stampSpecies(st.When) {
			if r.byID[id] == nil {
				errs = append(errs, fmt.Errorf("progress: stamp %s: unknown species %q", st.ID, id))
			}
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return r, nil
}

func stampSpecies(w gamedata.StampRule) []string {
	if w.Species != "" {
		return []string{w.Species}
	}
	return w.SpeciesAll
}

// ClassID returns the weight class id of a fish, or "" if the species is
// unknown.
func (r *Rules) ClassID(speciesID string, weightG uint32) string {
	sp := r.byID[speciesID]
	if sp == nil {
		return ""
	}
	return r.prog.ClassOf(sp, weightG)
}

// Highlight reports whether the class gets the badge and sound on the
// client. Unknown ids are not highlighted.
func (r *Rules) Highlight(classID string) bool {
	i := r.prog.ClassIndex(classID)
	return i >= 0 && r.prog.WeightClasses[i].Highlight
}

// Catch is one landed fish as the journal sees it.
type Catch struct {
	// CatchID deduplicates a fish seen twice (history and backlog). The nil
	// UUID is never deduplicated.
	CatchID   uuid.UUID
	SpeciesID string
	WeightG   uint32
	CaughtAt  time.Time
}

// Change is what one catch made new for its player.
type Change struct {
	// PersonalBest is true when the species already had at least one fish
	// and this one is strictly heavier than the best of them. A species'
	// first fish is never a personal best.
	PersonalBest bool
	// PreviousBestG is the best before this fish; set only with PersonalBest.
	PreviousBestG uint32
	// NewStamps are stamp ids earned by this fish, in progression.json order.
	NewStamps []string
}

// Empty reports whether the change has nothing to tell the player.
func (c Change) Empty() bool {
	return !c.PersonalBest && len(c.NewStamps) == 0
}

type speciesEntry struct {
	count   int
	bestG   uint32
	bestAt  time.Time
	firstAt time.Time
	// byClass counts fish by class rank.
	byClass []int
}

// Journal is one player's journal. It is not safe for concurrent use; the
// room goroutine or one request owns it.
type Journal struct {
	rules   *Rules
	species map[string]*speciesEntry
	stamps  map[string]time.Time
	total   int
	totalG  uint64
	seen    map[uuid.UUID]struct{}
}

// NewJournal returns an empty journal.
func NewJournal(r *Rules) *Journal {
	return &Journal{
		rules:   r,
		species: map[string]*speciesEntry{},
		stamps:  map[string]time.Time{},
		seen:    map[uuid.UUID]struct{}{},
	}
}

// Add records a catch and returns what it made new. Catches should be added
// in (caught_at, catch_id) order: firstAt, ties for the best and the time of
// a stamp all follow the order of Add.
//
// A catch whose CatchID was already added changes nothing. A catch of a
// species the game data no longer has is ignored (no class can be given to
// it) and is not counted in the totals.
func (j *Journal) Add(c Catch) Change {
	if c.CatchID != uuid.Nil {
		if _, dup := j.seen[c.CatchID]; dup {
			return Change{}
		}
	}
	class := j.rules.prog.ClassIndex(j.rules.ClassID(c.SpeciesID, c.WeightG))
	if class < 0 {
		return Change{}
	}
	if c.CatchID != uuid.Nil {
		j.seen[c.CatchID] = struct{}{}
	}
	var change Change
	e := j.species[c.SpeciesID]
	if e == nil {
		e = &speciesEntry{firstAt: c.CaughtAt, byClass: make([]int, len(j.rules.prog.WeightClasses))}
		j.species[c.SpeciesID] = e
	}
	if e.count > 0 && c.WeightG > e.bestG {
		change.PersonalBest = true
		change.PreviousBestG = e.bestG
	}
	if e.count == 0 || c.WeightG > e.bestG {
		e.bestG = c.WeightG
		e.bestAt = c.CaughtAt
	}
	e.count++
	e.byClass[class]++
	j.total++
	j.totalG += uint64(c.WeightG)

	for i, st := range j.rules.prog.Stamps {
		if _, earned := j.stamps[st.ID]; earned {
			continue
		}
		if j.holds(st.When, j.rules.minRank[i]) {
			j.stamps[st.ID] = c.CaughtAt
			change.NewStamps = append(change.NewStamps, st.ID)
		}
	}
	return change
}

// holds reports whether every species of the rule has at least MinCount
// fish of class rank minRank or better.
func (j *Journal) holds(w gamedata.StampRule, minRank int) bool {
	for _, id := range stampSpecies(w) {
		e := j.species[id]
		if e == nil {
			return false
		}
		n := 0
		for _, k := range e.byClass[minRank:] {
			n += k
		}
		if n < w.MinCount {
			return false
		}
	}
	return true
}

// View is the journal as GET /api/v1/me/journal returns it (design
// section 6).
type View struct {
	// Species lists only species with at least one fish, in species.json
	// order. The client draws the empty slots from zones.json journalHints.
	Species []SpeciesView `json:"species"`
	// Stamps are the earned stamps, by time earned, ties in
	// progression.json order.
	Stamps []StampView `json:"stamps"`
	Stats  Stats       `json:"stats"`
}

// SpeciesView is one filled journal slot.
type SpeciesView struct {
	ID        string    `json:"id"`
	Count     int       `json:"count"`
	BestG     uint32    `json:"bestG"`
	BestClass string    `json:"bestClass"`
	BestAt    time.Time `json:"bestAt"`
	FirstAt   time.Time `json:"firstAt"`
	// ClassesSeen lists the classes landed at least once, in class order.
	ClassesSeen []string `json:"classesSeen"`
}

// StampView is one earned stamp.
type StampView struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

// Stats are totals over every counted catch.
type Stats struct {
	TotalCatches int    `json:"totalCatches"`
	TotalG       uint64 `json:"totalG"`
}

// View returns a snapshot of the journal. Times are in UTC. Lists are never
// nil, so they encode as [] rather than null.
func (j *Journal) View() View {
	v := View{Species: []SpeciesView{}, Stamps: []StampView{}, Stats: Stats{TotalCatches: j.total, TotalG: j.totalG}}
	classes := j.rules.prog.WeightClasses
	for _, sp := range j.rules.species {
		e := j.species[sp.ID]
		if e == nil {
			continue
		}
		seen := []string{}
		for rank, n := range e.byClass {
			if n > 0 {
				seen = append(seen, classes[rank].ID)
			}
		}
		v.Species = append(v.Species, SpeciesView{
			ID:          sp.ID,
			Count:       e.count,
			BestG:       e.bestG,
			BestClass:   j.rules.prog.ClassOf(sp, e.bestG),
			BestAt:      e.bestAt.UTC(),
			FirstAt:     e.firstAt.UTC(),
			ClassesSeen: seen,
		})
	}
	for _, st := range j.rules.prog.Stamps {
		if at, ok := j.stamps[st.ID]; ok {
			v.Stamps = append(v.Stamps, StampView{ID: st.ID, At: at.UTC()})
		}
	}
	sort.SliceStable(v.Stamps, func(a, b int) bool { return v.Stamps[a].At.Before(v.Stamps[b].At) })
	return v
}
