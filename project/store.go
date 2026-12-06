package project

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"uuid"

	"github.com/jmoiron/sqlx"
)

// ErrNotFound reports that no project has the id.
var ErrNotFound = errors.New("project not found")

// Project is a row of the projects table.
type Project struct {
	ProjectID string `db:"project_id"`
	Name      string `db:"name"`
	UpdatedAt string `db:"updated_at"`
	// ImageSelected reports whether step 2 has selected an image, which step
	// 3 needs; Get derives it from selected_images, and the list leaves it
	// false, since tiles do not show steps.
	ImageSelected bool `db:"image_selected"`
	// VideoSelected reports whether step 3 has selected a video, which step
	// 4 needs; Get derives it from selected_videos, like ImageSelected.
	VideoSelected bool `db:"video_selected"`
	// PreviewVideoID and PreviewImageID are the video selected in step 3 and
	// the image selected in step 2, empty when there is none; the list reads
	// them for the tile's preview, and Get leaves them empty.
	PreviewVideoID string `db:"preview_video_id"`
	PreviewImageID string `db:"preview_image_id"`
}

// Store reads and writes the projects table, so the handlers deal only with
// requests and templates. It logs each failure, so the handlers only show it.
type Store struct {
	db     *sqlx.DB
	logger *slog.Logger
}

// NewStore returns a Store on db, whose migrations created the projects
// table, logging failures to logger.
func NewStore(db *sqlx.DB, logger *slog.Logger) Store {
	return Store{db: db, logger: logger}
}

// logged logs err, when there is one, as op's failure and returns it.
func (s Store) logged(ctx context.Context, op string, err error) error {
	if err != nil {
		s.logger.ErrorContext(ctx, op, "err", err)
	}
	return err
}

// list returns the projects whose name contains q, most recently updated first.
func (s Store) list(ctx context.Context, q Query) ([]Project, error) {
	var projects []Project
	// A substring filter on short names; FTS5 would not match inside Japanese words.
	err := s.db.SelectContext(ctx, &projects,
		`SELECT p.project_id, p.name, p.updated_at,
			COALESCE((SELECT v.video_id FROM selected_videos v WHERE v.project_id = p.project_id), '') AS preview_video_id,
			COALESCE((SELECT i.image_id FROM selected_images i WHERE i.project_id = p.project_id), '') AS preview_image_id
		FROM projects p
		WHERE p.name LIKE '%' || ? || '%' ESCAPE '\'
		ORDER BY p.updated_at DESC, p.project_id DESC`, q.escapeLike())
	return projects, s.logged(ctx, "list projects", err)
}

// Get returns the project with id, or ErrNotFound when id is malformed or unknown.
func (s Store) Get(ctx context.Context, id string) (Project, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return Project{}, ErrNotFound
	}
	var found Project
	err = s.db.GetContext(ctx, &found,
		`SELECT p.project_id, p.name, p.updated_at,
			EXISTS (SELECT 1 FROM selected_images s WHERE s.project_id = p.project_id) AS image_selected,
			EXISTS (SELECT 1 FROM selected_videos v WHERE v.project_id = p.project_id) AS video_selected
		FROM projects p WHERE p.project_id = ?`, parsed.String())
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	return found, s.logged(ctx, "load project", err)
}

// Create stores a new project named name.
func (s Store) Create(ctx context.Context, name string) (Project, error) {
	created := Project{ProjectID: uuid.NewV7().String(), Name: name}
	_, err := s.db.NamedExecContext(ctx,
		"INSERT INTO projects (project_id, name) VALUES (:project_id, :name)", created)
	return created, s.logged(ctx, "create project", err)
}

// Rename gives the project with id a new name.
func (s Store) Rename(ctx context.Context, id, name string) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE projects SET name = ?, updated_at = CURRENT_TIMESTAMP WHERE project_id = ?", name, id)
	return s.logged(ctx, "rename project", err)
}

// delete removes the project with id.
func (s Store) delete(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM projects WHERE project_id = ?", id)
	return s.logged(ctx, "delete project", err)
}
