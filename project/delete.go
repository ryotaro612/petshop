package project

import (
	"net/http"

	"github.com/starfederation/datastar-go/datastar"
)

// NewDeleteHandler deletes a project, removes its tile and closes the delete
// modal; a failure shows in the modal. Success needs no notification: the
// tile disappearing shows it.
func NewDeleteHandler(store Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := Load(w, r, store)
		if !ok {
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
