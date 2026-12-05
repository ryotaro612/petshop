// Package gallery is step 2's internal logic, apart from its pages: the file
// a project uploads, the previews of its edits, the images it saves, and the
// one it selects for step 3. Package illustration serves it over HTTP.
package gallery

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/jmoiron/sqlx"
)

// Store reads and writes a project's upload, drafts, saved images and
// selection. It logs each failure, so callers only report it.
type Store struct {
	db     *sqlx.DB
	logger *slog.Logger
}

// NewStore returns a Store on db, whose migrations created the images tables.
func NewStore(db *sqlx.DB, logger *slog.Logger) Store {
	return Store{db: db, logger: logger}
}

// ErrNotFound is what a lookup returns when the row does not exist; it is
// not logged, since it is an answer rather than a failure.
var ErrNotFound = errors.New("not found")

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
