// Package project serves the Projects page, which lists the sprite-sheet
// projects as tiles to search and delete, and keeps them in a Store. Its
// subpackages serve the rest: create makes a project, and step shows one at
// its steps.
package project

import (
	"net/http"
	"time"

	"github.com/ryotaro612/petshop/layout"
)

// NewPath is the page where step 1 starts a project: the projects page's
// New project button opens it, and package create serves it.
const NewPath = "/projects/new"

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

func projectTileID(projectID string) string {
	return "project-" + projectID
}
