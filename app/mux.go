// Package app serves the pages and the Datastar endpoints. Domain logic lives
// here in Go; the RunPod API key is read from the environment on the server
// and never sent to the browser.
package app

import (
	"io/fs"
	"net/http"
)

// New returns the whole app: every handler wired into the mux. static holds
// the files served under /static/ (the embedded tmp/ in the binary, the same
// directory on disk in the end-to-end tests).
func New(static fs.FS) http.Handler {
	return NewMux(
		NewStaticHandler(static),
		NewVideoPageHandler(),
		NewBillingPageHandler(),
		NewHealthHandler(),
	)
}

// NewMux returns a mux that routes every request of the app to one of the
// handlers. static receives paths with the /static/ prefix removed.
func NewMux(static, video, billing, health http.Handler) *http.ServeMux {
	mux := http.NewServeMux()
	// https://pkg.go.dev/net/http#hdr-Patterns-ServeMux
	mux.Handle("GET /static/", http.StripPrefix("/static/", static))
	// "example.com/{$}" matches requests with host "example.com" and path "/".
	mux.Handle("GET /{$}", video)
	mux.Handle("GET /billing", billing)
	mux.Handle("GET /v1/health", health)
	return mux
}
