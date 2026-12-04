package project

import (
	"context"
	"net/http"
	"strings"

	"github.com/a-h/templ"
	"github.com/starfederation/datastar-go/datastar"
)

// Query is the text the search box filters project names by.
type Query string

// escapeLike makes LIKE match q literally, with \ as the escape character.
func (q Query) escapeLike() string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(string(q))
}

// NewSearchHandler answers with the #projects fragment: the projects
// whose name contains the $q signal, most recently updated first.
func NewSearchHandler(store Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var signals struct {
			Q string `json:"q"`
		}
		datastar.ReadSignals(r, &signals)
		datastar.NewSSE(w, r).PatchElementTempl(listTiles(r.Context(), store, Query(strings.TrimSpace(signals.Q))))
	})
}

// listTiles is the #projects fragment for the projects whose name contains
// q, most recently updated first, or a message when they cannot be read.
func listTiles(ctx context.Context, store Store, q Query) templ.Component {
	projects, err := store.list(ctx, q)
	if err != nil {
		return projectTilesMessage("Could not load the projects.")
	}
	return projectTiles(projects, string(q))
}
