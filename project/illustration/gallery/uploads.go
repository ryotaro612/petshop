package gallery

import (
	"context"
	"net/http"

	"github.com/jmoiron/sqlx"
)

// MaxImageBytes matches the largest input image the Runpod models document.
const MaxImageBytes = 20 << 20

// imageTypes are the input formats the video model accepts.
var imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true}

// Accepts reports whether data is an image the video model can take: a PNG,
// JPEG or WebP file of at most MaxImageBytes.
func Accepts(data []byte) bool {
	return len(data) <= MaxImageBytes && imageTypes[http.DetectContentType(data)]
}

// Upload is the file chosen in the uploader, kept while its edits are
// previewed.
type Upload struct {
	Name string `db:"name"`
	Data []byte `db:"data"`
}

// ReplaceUpload keeps u as the project's upload; the foreign key deletes the
// old upload's drafts.
func (s Store) ReplaceUpload(ctx context.Context, projectID string, u Upload) error {
	return s.logged(ctx, "store upload", s.inTx(ctx, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM image_uploads WHERE project_id = ?", projectID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			"INSERT INTO image_uploads (project_id, name, data) VALUES (?, ?, ?)", projectID, u.Name, u.Data)
		return err
	}))
}

// CurrentUpload returns the project's upload, or ErrNotFound.
func (s Store) CurrentUpload(ctx context.Context, projectID string) (Upload, error) {
	var u Upload
	err := s.db.GetContext(ctx, &u, "SELECT name, data FROM image_uploads WHERE project_id = ?", projectID)
	return u, s.found(ctx, "load upload", err)
}

// RemoveUpload deletes the project's upload and, through the foreign key,
// its drafts.
func (s Store) RemoveUpload(ctx context.Context, projectID string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM image_uploads WHERE project_id = ?", projectID)
	return s.logged(ctx, "remove upload", err)
}
