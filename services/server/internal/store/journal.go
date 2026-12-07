package store

import (
	"bytes"
	"context"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ufj/server/internal/progress"
	"github.com/ufj/server/internal/uuid"
)

// PlayerCatches returns every landed fish of the player, oldest first, in the
// form the journal needs (docs/design/phase-5-journal.md section 6). One
// query; the index catch_records_player_caught_idx serves it.
func (s *Store) PlayerCatches(ctx context.Context, userID uuid.UUID) ([]progress.Catch, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT catch_id, fish_species_id, weight_g, caught_at
		FROM catch_records
		WHERE player_id = $1
		ORDER BY caught_at, id`,
		pgUUID(userID))
	if err != nil {
		return nil, fmt.Errorf("select player catches: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (progress.Catch, error) {
		var (
			c      progress.Catch
			id     pgtype.UUID
			weight int32
		)
		if err := row.Scan(&id, &c.SpeciesID, &weight, &c.CaughtAt); err != nil {
			return c, err
		}
		if weight < 0 {
			return c, fmt.Errorf("catch %x has a negative weight %d", id.Bytes, weight)
		}
		c.CatchID, c.WeightG = uuid.UUID(id.Bytes), uint32(weight)
		return c, nil
	})
	if err != nil {
		return nil, fmt.Errorf("read player catches: %w", err)
	}
	return out, nil
}

// PlayerCatchLister is what JournalReader needs from the database. *Store
// implements it; tests substitute it.
type PlayerCatchLister interface {
	PlayerCatches(ctx context.Context, userID uuid.UUID) ([]progress.Catch, error)
}

// JournalReader returns a player's catches from the database plus those
// still waiting in the CatchWriter, so a slow database loses no personal
// best or stamp.
type JournalReader struct {
	DB PlayerCatchLister
	// Writer may be nil: then only the database is read.
	Writer *CatchWriter

	// betweenReads, if set, runs after Pending is taken and before the
	// database is queried. Tests use it to commit a record in between.
	betweenReads func()
}

// Catches returns the union of the pending records and the stored ones,
// each catch id once, sorted by (caught_at, catch_id).
//
// Pending is read BEFORE the database: a record leaves Pending only after
// its write has ended, so one committed between the two reads is in the
// database read. The other order could miss it in both.
func (j JournalReader) Catches(ctx context.Context, userID uuid.UUID) ([]progress.Catch, error) {
	var pending []CatchRecord
	if j.Writer != nil {
		pending = j.Writer.Pending(userID)
	}
	if j.betweenReads != nil {
		j.betweenReads()
	}
	stored, err := j.DB.PlayerCatches(ctx, userID)
	if err != nil {
		return nil, err
	}
	return mergeCatches(stored, pending), nil
}

func mergeCatches(stored []progress.Catch, pending []CatchRecord) []progress.Catch {
	seen := make(map[uuid.UUID]bool, len(stored)+len(pending))
	out := make([]progress.Catch, 0, len(stored)+len(pending))
	for _, c := range stored {
		if c.CatchID != uuid.Nil && seen[c.CatchID] {
			continue
		}
		seen[c.CatchID] = true
		out = append(out, c)
	}
	for _, r := range pending {
		if seen[r.CatchID] {
			continue
		}
		seen[r.CatchID] = true
		out = append(out, progress.Catch{CatchID: r.CatchID, SpeciesID: r.SpeciesID, WeightG: r.WeightG, CaughtAt: r.CaughtAt})
	}
	SortCatches(out)
	return out
}

// SortCatches sorts catches by (caught_at, catch_id), the order the journal
// adds them in.
func SortCatches(cs []progress.Catch) {
	sort.SliceStable(cs, func(a, b int) bool {
		if !cs[a].CaughtAt.Equal(cs[b].CaughtAt) {
			return cs[a].CaughtAt.Before(cs[b].CaughtAt)
		}
		return bytes.Compare(cs[a].CatchID[:], cs[b].CatchID[:]) < 0
	})
}

var _ PlayerCatchLister = (*Store)(nil)

// RecentCatchLister is what RecentReader needs from the database. *Store
// implements it; tests substitute it.
type RecentCatchLister interface {
	RecentCatches(ctx context.Context, userID uuid.UUID, limit int) ([]CatchSummary, error)
}

// RecentReader serves a player's latest catches like Store.RecentCatches,
// plus the records still waiting in the CatchWriter, so the fish that just
// landed is listed even while the database is slow.
type RecentReader struct {
	DB RecentCatchLister
	// Writer may be nil: then only the database is read.
	Writer *CatchWriter
}

// RecentCatches returns at most limit catches (clamped like
// Store.RecentCatches), newest first, each catch id once. Pending is read
// before the database, as in JournalReader.
func (r RecentReader) RecentCatches(ctx context.Context, userID uuid.UUID, limit int) ([]CatchSummary, error) {
	limit = min(max(limit, MinRecentCatches), MaxRecentCatches)
	var pending []CatchRecord
	if r.Writer != nil {
		pending = r.Writer.Pending(userID)
	}
	stored, err := r.DB.RecentCatches(ctx, userID, limit)
	if err != nil {
		return nil, err
	}
	seen := make(map[uuid.UUID]bool, len(stored)+len(pending))
	out := make([]CatchSummary, 0, len(stored)+len(pending))
	for _, c := range stored {
		if c.CatchID != uuid.Nil {
			seen[c.CatchID] = true
		}
		out = append(out, c)
	}
	for _, p := range pending {
		if seen[p.CatchID] {
			continue
		}
		seen[p.CatchID] = true
		out = append(out, CatchSummary{CatchID: p.CatchID, SpeciesID: p.SpeciesID, WeightG: int32(p.WeightG), CaughtAt: p.CaughtAt, LocationID: p.LocationID})
	}
	sort.SliceStable(out, func(a, b int) bool {
		if !out[a].CaughtAt.Equal(out[b].CaughtAt) {
			return out[a].CaughtAt.After(out[b].CaughtAt)
		}
		return bytes.Compare(out[a].CatchID[:], out[b].CatchID[:]) > 0
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

var _ RecentCatchLister = (*Store)(nil)
