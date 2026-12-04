// Package app serves the pages and the Datastar endpoints. Domain logic lives
// here in Go; the RunPod API key is read from the environment on the server
// and never sent to the browser.
package app

import (
	"net/http"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/billing"
	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/runpod"
	"github.com/ryotaro612/petshop/session"
)

// NewMux returns a handler that routes every request of the app to its
// handler. client calls Runpod's API (tests point it at a fake server), and
// db stores the sessions and uploaded images.
func NewMux(client runpod.Client, db *sqlx.DB) http.Handler {
	mux := http.NewServeMux()
	// https://pkg.go.dev/net/http#hdr-Patterns-ServeMux
	mux.Handle("GET /static/", http.StripPrefix("/static/", NewStaticHandler()))
	// "example.com/{$}" matches requests with host "example.com" and path "/".
	mux.Handle("GET /{$}", session.NewListPageHandler())
	mux.Handle("GET /sessions", session.NewTilesHandler(db))
	mux.Handle("POST /sessions", session.NewCreateHandler(db))
	mux.Handle("GET /sessions/new", session.NewStartPageHandler())
	mux.Handle("GET /sessions/{id}", session.NewPageHandler(db))
	mux.Handle("POST /sessions/{id}/name", session.NewRenameHandler(db))
	mux.Handle("DELETE /sessions/{id}", session.NewDeleteHandler(db))
	mux.Handle("GET /balance", NewBalancePageHandler())
	mux.Handle("GET /v1/health", NewHealthHandler())
	mux.Handle("POST /generate/image", NewImageUploadHandler(db))
	mux.Handle("GET /generate/estimate", NewEstimateHandler())
	mux.Handle("GET /images/{id}", NewImageHandler(db))
	mux.Handle("GET /balance/amount", billing.NewBalanceHandler(client))
	return errorpage.Handler(mux)
}
