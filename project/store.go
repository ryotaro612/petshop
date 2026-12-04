package project

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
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
func (s Store) list(ctx context.Context, q string) ([]Project, error) {
	var projects []Project
	// A substring filter on short names; FTS5 would not match inside Japanese words.
	err := s.db.SelectContext(ctx, &projects,
		`SELECT project_id, name, updated_at FROM projects
		WHERE name LIKE '%' || ? || '%' ESCAPE '\'
		ORDER BY updated_at DESC, project_id DESC`, escapeLike(q))
	return projects, s.logged(ctx, "list projects", err)
}

// escapeLike makes LIKE match s literally, with \ as the escape character.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// Get returns the project with id, or ErrNotFound when id is malformed or unknown.
func (s Store) Get(ctx context.Context, id string) (Project, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return Project{}, ErrNotFound
	}
	var found Project
	err = s.db.GetContext(ctx, &found,
		"SELECT project_id, name, updated_at FROM projects WHERE project_id = ?", parsed.String())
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
