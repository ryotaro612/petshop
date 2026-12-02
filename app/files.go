package app

import (
	"embed"
	"io/fs"
	"net/http"
)

// Datastar, the Carbon Web Components bundle and theme, and the page styles, written to
// app/static/ by make.
//
//go:embed static/datastar.js static/carbon.js static/carbon.css static/app.css
var embedded embed.FS

// NewStaticHandler serves the embedded files of app/static/, with paths
// relative to that directory.
func NewStaticHandler() http.Handler {
	static, err := fs.Sub(embedded, "static")
	if err != nil {
		// fs.Sub fails only for an invalid path, and "static" is a constant.
		panic(err)
	}
	return http.FileServerFS(static)
}
