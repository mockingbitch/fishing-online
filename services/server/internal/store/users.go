package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ufj/server/internal/uuid"
)

var (
	// ErrUsernameTaken: CreateUser hit the unique constraint on username.
	ErrUsernameTaken = errors.New("store: username is taken")
	// ErrNotFound: no row matched.
	ErrNotFound = errors.New("store: not found")
)

// User is an account as the game sees it. The login name and the password
// hash are not part of it: the hash is returned by UserByUsername only, and
// the login name is never sent to other players.
type User struct {
	ID          uuid.UUID
	DisplayName string
	// Epoch is users.session_epoch. A session token carries the epoch it was
	// issued under and is valid only while it equals this value.
	Epoch int32
}

// CatchSummary is one entry of a player's catch history.
type CatchSummary struct {
	// CatchID identifies the landing; RecentReader deduplicates by it.
	CatchID    uuid.UUID
	SpeciesID  string
	WeightG    int32
	CaughtAt   time.Time
	LocationID string
}

// RecentCatches limits.
const (
	MinRecentCatches = 1
	MaxRecentCatches = 50
)

const (
	sqlStateUniqueViolation = "23505"
	usernameUniqueName      = "users_username_key"
)

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

// CreateUser inserts an account. username, displayName and hash must already
// be normalised and checked by the caller; the table's CHECK constraints are
// the last line of defence. A taken username returns ErrUsernameTaken.
func (s *Store) CreateUser(ctx context.Context, username, displayName, hash string) (User, error) {
	var (
		id pgtype.UUID
		u  = User{DisplayName: displayName}
	)
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (username, display_name, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, session_epoch`,
		username, displayName, hash).Scan(&id, &u.Epoch)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == sqlStateUniqueViolation && pgErr.ConstraintName == usernameUniqueName {
			return User{}, ErrUsernameTaken
		}
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	u.ID = id.Bytes
	return u, nil
}

// UserByUsername returns the account with the given (normalised) login name
// and its password hash, or ErrNotFound.
func (s *Store) UserByUsername(ctx context.Context, username string) (User, string, error) {
	var (
		id   pgtype.UUID
		u    User
		hash string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT id, display_name, session_epoch, password_hash FROM users WHERE username = $1`,
		username).Scan(&id, &u.DisplayName, &u.Epoch, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", ErrNotFound
	}
	if err != nil {
		return User{}, "", fmt.Errorf("select user by username: %w", err)
	}
	u.ID = id.Bytes
	return u, hash, nil
}

// UserByID returns the account, or ErrNotFound.
func (s *Store) UserByID(ctx context.Context, userID uuid.UUID) (User, error) {
	u := User{ID: userID}
	err := s.pool.QueryRow(ctx, `
		SELECT display_name, session_epoch FROM users WHERE id = $1`,
		pgUUID(userID)).Scan(&u.DisplayName, &u.Epoch)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("select user by id: %w", err)
	}
	return u, nil
}

// BumpEpoch moves the account's session epoch from expect to expect+1 and
// returns the new value. ok is false, with no error, when the epoch was not
// expect (already moved by another logout) or the account does not exist:
// then nothing changed.
func (s *Store) BumpEpoch(ctx context.Context, userID uuid.UUID, expect int32) (epoch int32, ok bool, err error) {
	err = s.pool.QueryRow(ctx, `
		UPDATE users SET session_epoch = session_epoch + 1
		WHERE id = $1 AND session_epoch = $2
		RETURNING session_epoch`,
		pgUUID(userID), expect).Scan(&epoch)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("bump session epoch: %w", err)
	}
	return epoch, true, nil
}

// RecentCatches returns the player's latest catches, newest first. limit is
// clamped to [MinRecentCatches, MaxRecentCatches].
func (s *Store) RecentCatches(ctx context.Context, userID uuid.UUID, limit int) ([]CatchSummary, error) {
	limit = min(max(limit, MinRecentCatches), MaxRecentCatches)
	rows, err := s.pool.Query(ctx, `
		SELECT catch_id, fish_species_id, weight_g, caught_at, location_id
		FROM catch_records
		WHERE player_id = $1
		ORDER BY caught_at DESC, id DESC
		LIMIT $2`,
		pgUUID(userID), limit)
	if err != nil {
		return nil, fmt.Errorf("select recent catches: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CatchSummary, error) {
		var (
			c  CatchSummary
			id pgtype.UUID
		)
		err := row.Scan(&id, &c.SpeciesID, &c.WeightG, &c.CaughtAt, &c.LocationID)
		c.CatchID = uuid.UUID(id.Bytes)
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("read recent catches: %w", err)
	}
	if out == nil {
		out = []CatchSummary{}
	}
	return out, nil
}
