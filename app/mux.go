// Package app serves the pages and the Datastar endpoints. Domain logic lives
// here in Go; the RunPod API key is read from the environment on the server
// and never sent to the browser.
package app

import (
	"database/sql"
	"net/http"
)

// NewMux returns a mux that routes every request of the app to its handler.
// runpodAPIKey and db are for the handlers that call Runpod and store results;
// none uses them yet.
func NewMux(runpodAPIKey string, db *sql.DB) *http.ServeMux {
	mux := http.NewServeMux()
	// https://pkg.go.dev/net/http#hdr-Patterns-ServeMux
	mux.Handle("GET /static/", http.StripPrefix("/static/", NewStaticHandler()))
	// "example.com/{$}" matches requests with host "example.com" and path "/".
	mux.Handle("GET /{$}", NewVideoPageHandler())
	mux.Handle("GET /history", NewHistoryPageHandler())
	mux.Handle("GET /billing", NewBillingPageHandler())
	mux.Handle("GET /v1/health", NewHealthHandler())
	return mux
}
