// Package app serves the pages and the Datastar endpoints. Domain logic lives
// here in Go; the RunPod API key is read from the environment on the server
// and never sent to the browser.
package app

import (
	"net/http"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/runpod"
)

// NewMux returns a mux that routes every request of the app to its handler.
// runpodAPIKey is for the handlers that call Runpod (empty disables them), and
// db stores uploaded images.
func NewMux(runpodAPIKey string, db *sqlx.DB) *http.ServeMux {
	mux := http.NewServeMux()
	// https://pkg.go.dev/net/http#hdr-Patterns-ServeMux
	mux.Handle("GET /static/", http.StripPrefix("/static/", NewStaticHandler()))
	// "example.com/{$}" matches requests with host "example.com" and path "/".
	mux.Handle("GET /{$}", NewVideoPageHandler())
	mux.Handle("GET /history", NewHistoryPageHandler())
	mux.Handle("GET /billing", NewBillingPageHandler())
	mux.Handle("GET /v1/health", NewHealthHandler())
	mux.Handle("POST /generate/image", NewImageUploadHandler(db))
	mux.Handle("GET /generate/estimate", NewEstimateHandler())
	mux.Handle("GET /images/{id}", NewImageHandler(db))
	client := runpod.New(runpodAPIKey)
	mux.Handle("GET /billing/balance", NewBalanceHandler(client))
	mux.Handle("GET /billing/usage", NewUsageHandler(client))
	return mux
}
