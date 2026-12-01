package app

import (
	"io/fs"
	"net/http"
)

// NewStaticHandler serves the files in files.
func NewStaticHandler(files fs.FS) http.Handler {
	return http.FileServerFS(files)
}
