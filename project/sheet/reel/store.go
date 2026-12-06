// Package reel is step 4's internal logic, apart from its page: the frames
// of a project's selected video with the character cut out, the worker that
// makes them with ffmpeg and rembg, and the sprite sheet laid out from a
// range of them. Package sheet serves it over HTTP.
package reel

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/jmoiron/sqlx"
)

// ErrNotFound is what a lookup returns when the row does not exist; it is
// not logged, since it is an answer rather than a failure.
var ErrNotFound = errors.New("not found")

// Store reads and writes the cut-out frames of videos and how far each
// video's extraction is. It logs each failure, so callers only report it.
type Store struct {
	db     *sqlx.DB
	logger *slog.Logger
}

// NewStore returns a Store on db, whose migrations created the frame tables.
func NewStore(db *sqlx.DB, logger *slog.Logger) Store {
	return Store{db: db, logger: logger}
}

// found returns ErrNotFound for a missing row, and otherwise err, logged as
// op's failure when there is one.
func (s Store) found(ctx context.Context, op string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return s.logged(ctx, op, err)
}

// logged logs err, when there is one, as op's failure and returns it.
func (s Store) logged(ctx context.Context, op string, err error) error {
	if err != nil {
		s.logger.ErrorContext(ctx, op, "err", err)
	}
	return err
}
