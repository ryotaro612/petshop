package illustration

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
)

// Store reads and writes a project's images and which one is selected, so
// the handlers deal only with requests and templates. It logs each failure.
type Store struct {
	db     *sqlx.DB
	logger *slog.Logger
}

// NewStore returns a Store on db, whose migrations created the images table.
func NewStore(db *sqlx.DB, logger *slog.Logger) Store {
	return Store{db: db, logger: logger}
}

// storedImage is a stored image without its bytes, for the list.
type storedImage struct {
	ImageID string `db:"image_id"`
	Name    string `db:"name"`
}

// logged logs err, when there is one, as op's failure and returns it.
func (s Store) logged(ctx context.Context, op string, err error) error {
	if err != nil {
		s.logger.ErrorContext(ctx, op, "err", err)
	}
	return err
}

// list returns the project's images, newest first, and the selected one's id,
// empty when none is selected.
func (s Store) list(ctx context.Context, projectID string) ([]storedImage, string, error) {
	var images []storedImage
	err := s.db.SelectContext(ctx, &images,
		`SELECT image_id, name FROM images WHERE project_id = ?
		ORDER BY created_at DESC, image_id DESC`, projectID)
	if err != nil {
		return nil, "", s.logged(ctx, "list images", err)
	}
	var selected string
	err = s.db.GetContext(ctx, &selected,
		"SELECT image_id FROM selected_images WHERE project_id = ?", projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return images, "", nil
	}
	return images, selected, s.logged(ctx, "load the selected image", err)
}

// data returns the bytes of the image with id; ok is false when there is none.
func (s Store) data(ctx context.Context, id string) (data []byte, ok bool, err error) {
	err = s.db.GetContext(ctx, &data, "SELECT data FROM images WHERE image_id = ?", id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, s.logged(ctx, "load image", err)
	}
	return data, true, nil
}

// choose selects the project's image with id as the input of step 3; the
// foreign key rejects an image of another project.
func (s Store) choose(ctx context.Context, projectID, id string) error {
	return s.logged(ctx, "select image", s.inTx(ctx, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO selected_images (project_id, image_id) VALUES (?, ?)
			ON CONFLICT (project_id) DO UPDATE SET image_id = excluded.image_id`,
			projectID, id); err != nil {
			return err
		}
		return touch(ctx, tx, projectID)
	}))
}

// delete removes the project's image with id; the foreign key clears the
// selection when it was this image.
func (s Store) delete(ctx context.Context, projectID, id string) error {
	_, err := s.db.ExecContext(ctx,
		"DELETE FROM images WHERE image_id = ? AND project_id = ?", id, projectID)
	return s.logged(ctx, "delete image", err)
}

// upload is the file chosen in the uploader, kept while its edits are
// previewed.
type upload struct {
	Name string `db:"name"`
	Data []byte `db:"data"`
}

// replaceUpload keeps data as the project's upload; the foreign key deletes
// the old upload's drafts.
func (s Store) replaceUpload(ctx context.Context, projectID string, u upload) error {
	return s.logged(ctx, "store upload", s.inTx(ctx, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM image_uploads WHERE project_id = ?", projectID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			"INSERT INTO image_uploads (project_id, name, data) VALUES (?, ?, ?)", projectID, u.Name, u.Data)
		return err
	}))
}

// currentUpload returns the project's upload; ok is false when there is none.
func (s Store) currentUpload(ctx context.Context, projectID string) (u upload, ok bool, err error) {
	err = s.db.GetContext(ctx, &u, "SELECT name, data FROM image_uploads WHERE project_id = ?", projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return upload{}, false, nil
	}
	return u, err == nil, s.logged(ctx, "load upload", err)
}

// removeUpload deletes the project's upload and, through the foreign key,
// its drafts.
func (s Store) removeUpload(ctx context.Context, projectID string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM image_uploads WHERE project_id = ?", projectID)
	return s.logged(ctx, "remove upload", err)
}

// draftColumns are the columns a draft is read from, with its upload's name.
const draftColumns = `d.image_draft_id, u.name, d.transparent, COALESCE(d.key_color, '') AS key_color
	FROM image_drafts d JOIN image_uploads u ON u.project_id = d.project_id`

// draftFor returns the project's draft with the edits e; ok is false when
// there is none yet.
func (s Store) draftFor(ctx context.Context, projectID string, e retouch.Edits) (dr draft, ok bool, err error) {
	err = s.db.GetContext(ctx, &dr, "SELECT "+draftColumns+`
		WHERE d.project_id = ? AND d.transparent = ? AND (d.key_color IS NOT NULL) = ?`,
		projectID, e.Transparent, e.Fill)
	if errors.Is(err, sql.ErrNoRows) {
		return draft{}, false, nil
	}
	return dr, err == nil, s.logged(ctx, "load draft", err)
}

// latestDraft returns the project's newest draft, which the page shows after
// a reload; ok is false when there is none.
func (s Store) latestDraft(ctx context.Context, projectID string) (dr draft, ok bool, err error) {
	err = s.db.GetContext(ctx, &dr, "SELECT "+draftColumns+`
		WHERE d.project_id = ? ORDER BY d.image_draft_id DESC LIMIT 1`, projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return draft{}, false, nil
	}
	return dr, err == nil, s.logged(ctx, "load draft", err)
}

// addDraft keeps data as the project's draft with the edits e and key, the
// fill's "#RRGGBB", empty when it was not filled.
func (s Store) addDraft(ctx context.Context, projectID string, e retouch.Edits, key string, data []byte) error {
	var keyColor *string
	if key != "" {
		keyColor = &key
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO image_drafts (image_draft_id, project_id, transparent, key_color, data)
		VALUES (?, ?, ?, ?, ?)`, uuid.NewV7().String(), projectID, e.Transparent, keyColor, data)
	return s.logged(ctx, "store draft", err)
}

// draftData returns the bytes of the project's draft with id; ok is false
// when there is none.
func (s Store) draftData(ctx context.Context, projectID, id string) (data []byte, ok bool, err error) {
	err = s.db.GetContext(ctx, &data,
		"SELECT data FROM image_drafts WHERE image_draft_id = ? AND project_id = ?", id, projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return data, err == nil, s.logged(ctx, "load draft", err)
}

// save stores the project's draft with the edits e as a new image and deletes
// the upload with its drafts, so the same draft cannot be saved twice; ok is
// false when there is no such draft.
func (s Store) save(ctx context.Context, projectID string, e retouch.Edits) (ok bool, err error) {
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
