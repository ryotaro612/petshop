// Package app serves the pages and the Datastar endpoints. Domain logic lives
// here in Go; the RunPod API key is read from the environment on the server
// and never sent to the browser.
package app

import (
	"log/slog"
	"net/http"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/billing"
	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/create"
	"github.com/ryotaro612/petshop/project/step"
	"github.com/ryotaro612/petshop/runpod"
)

// NewMux returns a handler that routes every request of the app to its
// handler. client calls Runpod's API (tests point it at a fake server), db
// stores the projects and uploaded images, and logger records their failures.
func NewMux(client runpod.Client, db *sqlx.DB, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	// https://pkg.go.dev/net/http#hdr-Patterns-ServeMux
	mux.Handle("GET /static/", http.StripPrefix("/static/", NewStaticHandler()))
	// "example.com/{$}" matches requests with host "example.com" and path "/".
	projects := project.NewStore(db, logger)
	mux.Handle("GET /{$}", project.NewListPageHandler(projects))
	mux.Handle("GET /projects", project.NewSearchHandler(projects))
	mux.Handle("POST /projects", create.NewSubmitHandler(projects))
	mux.Handle("GET /projects/new", create.NewPageHandler())
	mux.Handle("GET /projects/{id}", step.NewPageHandler(projects))
	mux.Handle("POST /projects/{id}/name", step.NewRenameHandler(projects))
	mux.Handle("DELETE /projects/{id}", project.NewDeleteHandler(projects))
	mux.Handle("GET /balance", NewBalancePageHandler())
	mux.Handle("GET /v1/health", NewHealthHandler())
	mux.Handle("POST /generate/image", NewImageUploadHandler(db))
	mux.Handle("GET /generate/estimate", NewEstimateHandler())
	mux.Handle("GET /images/{id}", NewImageHandler(db))
	mux.Handle("GET /balance/amount", billing.NewBalanceHandler(client))
	return errorpage.Handler(mux)
}
