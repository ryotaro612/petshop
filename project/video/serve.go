package video

import (
	"bytes"
	"errors"
	"net/http"
	"time"

	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/project/video/studio"
)

// NewVideoHandler serves a finished video from videos at /videos/{video}.
func NewVideoHandler(videos studio.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := videos.Data(r.Context(), r.PathValue("video"))
		serveBytes(w, r, data, err)
	})
}

// serveBytes answers with the bytes, or the 404 or 500 page. ServeContent
// answers range requests, which browsers use to seek in a video.
func serveBytes(w http.ResponseWriter, r *http.Request, data []byte, err error) {
	switch {
	case errors.Is(err, studio.ErrNotFound):
		errorpage.Serve(w, r, http.StatusNotFound)
	case err != nil:
		errorpage.Serve(w, r, http.StatusInternalServerError)
	default:
		w.Header().Set("Content-Type", http.DetectContentType(data))
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}
}
