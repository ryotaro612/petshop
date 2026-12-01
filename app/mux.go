// Package app serves the pages and the Datastar endpoints. Domain logic lives
// here in Go; the RunPod API key is read from the environment on the server
// and never sent to the browser.
package app

import (
	"net/http"

	"github.com/a-h/templ"
)

// NewMux returns a mux that routes every request of the app to one of the
// handlers. static receives paths with the /static/ prefix removed.
func NewMux(static, page, health http.Handler) *http.ServeMux {
	mux := http.NewServeMux()
	// https://pkg.go.dev/net/http#hdr-Patterns-ServeMux
	mux.Handle("GET /static/", http.StripPrefix("/static/", static))
	// "example.com/{$}" matches requests with host "example.com" and path "/".
	mux.Handle("GET /{$}", page)
	mux.Handle("GET /v1/health", health)
	return mux
}

// NewPageHandler renders the main page.
func NewPageHandler() http.Handler {
	return templ.Handler(page())
}
