// Package project serves the Projects page, which lists the sprite-sheet
// projects as tiles to search and delete, and keeps them in a Store. Its
// subpackages serve the rest: create makes a project, and step shows one at
// its steps.
package project

import (
	"net/http"
	"time"

	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/layout"
	"github.com/starfederation/datastar-go/datastar"
)

// Project is a row of the projects table.
type Project struct {
	ProjectID string `db:"project_id"`
	Name      string `db:"name"`
	UpdatedAt string `db:"updated_at"`
}

// updated is the last update in local time, for the tile.
func (p Project) updated() string {
	t, err := time.ParseInLocation(time.DateTime, p.UpdatedAt, time.UTC)
	if err != nil {
		return p.UpdatedAt
	}
	return t.Local().Format("2006-01-02 15:04")
}

// NewListPageHandler serves the Projects page with the projects as
// tiles, rendered into the page so it shows no loading state.
func NewListPageHandler(store Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		layout.Serve(w, r, "/", "Projects", projectsBody(listTiles(r.Context(), store, "")))
	})
}

// loadProject reads the project named by the {id} path value; ok is false
// when the id is malformed or unknown, or the store failed.
func loadProject(store Store, r *http.Request) (Project, bool) {
	p, err := store.Get(r.Context(), r.PathValue("id"))
	return p, err == nil
}

// NewDeleteHandler deletes a project, removes its tile and closes the delete
// modal; a failure shows in the modal. Success needs no notification: the
// tile disappearing shows it.
func NewDeleteHandler(store Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := loadProject(store, r)
		if !ok {
			errorpage.Serve(w, r, http.StatusNotFound)
			return
		}
		sse := datastar.NewSSE(w, r)
		if err := store.delete(r.Context(), p.ProjectID); err != nil {
			sse.MarshalAndPatchSignals(map[string]string{
				"deleteError": "Try again. If it keeps failing, check the app's log.",
			})
			return
		}
		sse.RemoveElementByID(projectTileID(p.ProjectID))
		sse.MarshalAndPatchSignals(map[string]bool{"deleteOpen": false})
	})
}

func projectTileID(projectID string) string {
	return "project-" + projectID
}
