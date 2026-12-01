// Package app serves the pages and the Datastar endpoints. Domain logic lives
// here in Go; the RunPod API key is read from the environment on the server
// and never sent to the browser.
package app

import (
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/a-h/templ"
	"github.com/starfederation/datastar-go/datastar"
)

// NewMux returns a mux that routes every request of the app. static holds the
// files served under /static/.
func NewMux(static fs.FS) *http.ServeMux {
	mux := http.NewServeMux()
	// https://pkg.go.dev/net/http#hdr-Patterns-ServeMux
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	// "example.com/{$}" matches requests with host "example.com" and path "/".
	mux.Handle("GET /{$}", templ.Handler(page()))

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		sse := datastar.NewSSE(w, r)
		if err := sse.PatchElementTempl(health("ok")); err != nil {
			slog.Error("patch health", "err", err)
		}
	})

	return mux
}
