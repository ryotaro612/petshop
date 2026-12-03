// Package app serves the pages and the Datastar endpoints. Domain logic lives
// here in Go; the RunPod API key is read from the environment on the server
// and never sent to the browser.
package app

import (
	"context"
	"net/http"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/billing"
	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/runpod"
)

// NewMux returns a handler that routes every request of the app to its
// handler. ctx is the app's context, which ends at the shutdown deadline:
// every request's context also ends then, so open Datastar streams stop.
// runpodAPIKey is for the handlers that call Runpod (empty disables them),
// and db stores the sessions and uploaded images.
func NewMux(ctx context.Context, runpodAPIKey string, db *sqlx.DB) http.Handler {
	mux := http.NewServeMux()
	// https://pkg.go.dev/net/http#hdr-Patterns-ServeMux
	mux.Handle("GET /static/", http.StripPrefix("/static/", NewStaticHandler()))
	// "example.com/{$}" matches requests with host "example.com" and path "/".
	mux.Handle("GET /{$}", NewSessionsPageHandler())
	mux.Handle("GET /sessions", NewSessionListHandler(db))
	mux.Handle("POST /sessions", NewSessionCreateHandler(db))
	mux.Handle("GET /sessions/new", NewNewSessionPageHandler())
	mux.Handle("GET /sessions/{id}", NewSessionPageHandler(db))
	mux.Handle("POST /sessions/{id}/name", NewSessionRenameHandler(db))
	mux.Handle("DELETE /sessions/{id}", NewSessionDeleteHandler(db))
	mux.Handle("GET /balance", NewBalancePageHandler())
	mux.Handle("GET /v1/health", NewHealthHandler())
	mux.Handle("POST /generate/image", NewImageUploadHandler(db))
	mux.Handle("GET /generate/estimate", NewEstimateHandler())
	mux.Handle("GET /images/{id}", NewImageHandler(db))
	client := runpod.New(runpodAPIKey)
	mux.Handle("GET /balance/amount", billing.NewBalanceHandler(client))
	return withLifetime(ctx, errorpage.Handler(mux))
}

// withLifetime cancels each request's context when ctx ends, as well as when
// the request ends.
func withLifetime(ctx context.Context, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		stop := context.AfterFunc(ctx, cancel)
		defer stop()
		h.ServeHTTP(w, r.WithContext(rctx))
	})
}
