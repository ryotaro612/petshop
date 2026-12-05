package gallery

import (
	"context"
	"database/sql"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
)

// Draft is one combination of edits applied to the project's upload, shown
// for checking before it is saved; only the saved result is kept (S2.6).
type Draft struct {
	ID string `db:"image_draft_id"`
	// Name is the upload's file name.
	Name        string `db:"name"`
	Transparent bool   `db:"transparent"`
	// Key is the fill's "#RRGGBB", empty when the draft was not filled.
	Key string `db:"key_color"`
}

// draftColumns are the columns a draft is read from, with its upload's name.
const draftColumns = `d.image_draft_id, u.name, d.transparent, COALESCE(d.key_color, '') AS key_color
	FROM image_drafts d JOIN image_uploads u ON u.project_id = d.project_id`

// DraftFor returns the project's draft with the edits e, or ErrNotFound when
// there is none yet.
func (s Store) DraftFor(ctx context.Context, projectID string, e retouch.Edits) (Draft, error) {
	var dr Draft
	err := s.db.GetContext(ctx, &dr, "SELECT "+draftColumns+`
		WHERE d.project_id = ? AND d.transparent = ? AND (d.key_color IS NOT NULL) = ?`,
		projectID, e.Transparent, e.Fill)
	return dr, s.found(ctx, "load draft", err)
}

// LatestDraft returns the project's newest draft, which the page shows after
// a reload, or ErrNotFound.
func (s Store) LatestDraft(ctx context.Context, projectID string) (Draft, error) {
	var dr Draft
	err := s.db.GetContext(ctx, &dr, "SELECT "+draftColumns+`
		WHERE d.project_id = ? ORDER BY d.image_draft_id DESC LIMIT 1`, projectID)
	return dr, s.found(ctx, "load draft", err)
}

// AddDraft keeps out as the project's draft with the edits e; a zero key
// color is stored as NULL, since the draft was not filled.
func (s Store) AddDraft(ctx context.Context, projectID string, e retouch.Edits, out retouch.Result) error {
	key := sql.NullString{String: out.Key.Hex(), Valid: out.Key != retouch.KeyColor{}}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO image_drafts (image_draft_id, project_id, transparent, key_color, data)
		VALUES (?, ?, ?, ?, ?)`, uuid.NewV7().String(), projectID, e.Transparent, key, out.Data)
	return s.logged(ctx, "store draft", err)
}

// DraftData returns the bytes of the project's draft with id, or
// ErrNotFound.
func (s Store) DraftData(ctx context.Context, projectID, id string) ([]byte, error) {
	var data []byte
	err := s.db.GetContext(ctx, &data,
		"SELECT data FROM image_drafts WHERE image_draft_id = ? AND project_id = ?", id, projectID)
	return data, s.found(ctx, "load draft", err)
}

// Save stores the project's draft with the edits e as a new image and
// deletes the upload with its drafts, so the same draft cannot be saved
// twice; ok is false when there is no such draft.
func (s Store) Save(ctx context.Context, projectID string, e retouch.Edits) (ok bool, err error) {
	err = s.inTx(ctx, func(tx *sqlx.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO images (image_id, project_id, name, data)
			SELECT ?, d.project_id, u.name, d.data FROM image_drafts d JOIN image_uploads u ON u.project_id = d.project_id
			WHERE d.project_id = ? AND d.transparent = ? AND (d.key_color IS NOT NULL) = ?`,
			uuid.NewV7().String(), projectID, e.Transparent, e.Fill)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		ok = true
		if _, err := tx.ExecContext(ctx, "DELETE FROM image_uploads WHERE project_id = ?", projectID); err != nil {
			return err
		}
		return touch(ctx, tx, projectID)
	})
	return ok, s.logged(ctx, "save image", err)
}
