// Package studio is step 3's internal logic, apart from its pages: the video
// requests a project sends to Runpod, the worker that collects their videos,
// the videos themselves with the one selected for step 4, and the images uploaded
// for Runpod. Package video serves it over HTTP.
package studio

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

// Store reads and writes a project's video requests, their videos, and
// which video is selected, so the handlers and the worker deal only with
// requests and Runpod. It logs each failure.
type Store struct {
	db     *sqlx.DB
	logger *slog.Logger
}

// NewStore returns a Store on db, whose migrations created the videos tables.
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

// touch marks the project as changed, so its tile moves to the front.
func touch(ctx context.Context, tx *sqlx.Tx, projectID string) error {
	_, err := tx.ExecContext(ctx, "UPDATE projects SET updated_at = CURRENT_TIMESTAMP WHERE project_id = ?", projectID)
	return err
}

// inTx runs f in a transaction, committed when f returns nil.
func (s Store) inTx(ctx context.Context, f func(*sqlx.Tx) error) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}
