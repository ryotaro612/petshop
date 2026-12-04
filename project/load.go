package project

import (
	"errors"
	"net/http"

	"github.com/ryotaro612/petshop/errorpage"
)

// Load reads the project named by the request's {id} path value. When it
// cannot, it answers with the 404 page for a malformed or unknown id and the
// 500 page for a store failure, and ok is false so the handler stops.
func Load(w http.ResponseWriter, r *http.Request, store Store) (p Project, ok bool) {
	p, err := store.Get(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, ErrNotFound):
		errorpage.Serve(w, r, http.StatusNotFound)
		return p, false
	case err != nil:
		errorpage.Serve(w, r, http.StatusInternalServerError)
		return p, false
	}
	return p, true
}
