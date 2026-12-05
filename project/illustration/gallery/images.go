package gallery

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

// Image is a saved image without its bytes, as the list shows it.
type Image struct {
	ImageID string `db:"image_id"`
	Name    string `db:"name"`
}

// Saved is a project's saved images and which one is selected.
type Saved struct {
	// Images are newest first.
	Images []Image
	// Selected is the selected image's id, empty when none is selected.
	Selected string
}

// Saved returns the project's saved images and the selection.
func (s Store) Saved(ctx context.Context, projectID string) (Saved, error) {
	var saved Saved
	err := s.db.SelectContext(ctx, &saved.Images,
		`SELECT image_id, name FROM images WHERE project_id = ?
		ORDER BY created_at DESC, image_id DESC`, projectID)
	if err != nil {
		return Saved{}, s.logged(ctx, "list images", err)
	}
	err = s.db.GetContext(ctx, &saved.Selected,
		"SELECT image_id FROM selected_images WHERE project_id = ?", projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return saved, nil
	}
	return saved, s.logged(ctx, "load the selected image", err)
}

// Data returns the bytes of the image with id, or ErrNotFound.
func (s Store) Data(ctx context.Context, id string) ([]byte, error) {
	var data []byte
	err := s.db.GetContext(ctx, &data, "SELECT data FROM images WHERE image_id = ?", id)
	return data, s.found(ctx, "load image", err)
}

// Choose selects the project's image with id as the input of step 3; the
// foreign key rejects an image of another project.
func (s Store) Choose(ctx context.Context, projectID, id string) error {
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

// ErrImageInUse is Delete's answer for an image that videos were generated
// from.
var ErrImageInUse = errors.New("image has videos")

// Delete removes the project's image with id; the foreign key clears the
// selection when it was this image.
//
// It returns ErrImageInUse, unlogged, when step 3 generated videos from the
// image: they cost money, so the foreign key keeps the image while they exist.
func (s Store) Delete(ctx context.Context, projectID, id string) error {
	var used bool
	if err := s.db.GetContext(ctx, &used,
		"SELECT EXISTS (SELECT 1 FROM video_jobs WHERE image_id = ?)", id); err != nil {
		return s.logged(ctx, "delete image", err)
	}
	if used {
		return ErrImageInUse
	}
	_, err := s.db.ExecContext(ctx,
		"DELETE FROM images WHERE image_id = ? AND project_id = ?", id, projectID)
	return s.logged(ctx, "delete image", err)
}
