package illustration

import (
	"errors"
	"net/http"

	"github.com/ryotaro612/petshop/errorpage"
)

// NewDraftHandler serves the project's draft named by {draft}.
func (s Step) NewDraftHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := s.images.draftData(r.Context(), r.PathValue("id"), r.PathValue("draft"))
		serveBytes(w, r, data, err)
	})
}

// NewImageHandler serves a stored image at /images/{image}.
func (s Step) NewImageHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := s.images.data(r.Context(), r.PathValue("image"))
		serveBytes(w, r, data, err)
	})
}

// serveBytes answers with image bytes, or the 404 or 500 page.
func serveBytes(w http.ResponseWriter, r *http.Request, data []byte, err error) {
	switch {
	case errors.Is(err, errNotFound):
		errorpage.Serve(w, r, http.StatusNotFound)
	case err != nil:
		errorpage.Serve(w, r, http.StatusInternalServerError)
	default:
		w.Header().Set("Content-Type", http.DetectContentType(data))
		w.Write(data)
	}
}
