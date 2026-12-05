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
	"github.com/ryotaro612/petshop/project/illustration"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
	"github.com/ryotaro612/petshop/project/naming"
	"github.com/ryotaro612/petshop/runpod"
)

// NewMux returns a handler that routes every request of the app to its
// handler. client calls Runpod's API (tests point it at a fake server), db
// stores the projects and their images, logger records their failures, and
// rembgPath is the rembg command that makes images transparent.
func NewMux(client runpod.Client, db *sqlx.DB, logger *slog.Logger, rembgPath string) http.Handler {
	mux := http.NewServeMux()
	// https://pkg.go.dev/net/http#hdr-Patterns-ServeMux
	mux.Handle("GET /static/", http.StripPrefix("/static/", NewStaticHandler()))
	// "example.com/{$}" matches requests with host "example.com" and path "/".
	projects := project.NewStore(db, logger)
	mux.Handle("GET /{$}", project.NewListPageHandler(projects))
	mux.Handle("GET /projects", project.NewSearchHandler(projects))
	mux.Handle("POST /projects", naming.NewCreateHandler(projects))
	mux.Handle("GET /projects/new", naming.NewStartPageHandler())
	mux.Handle("GET /projects/{id}", naming.NewPageHandler(projects))
	mux.Handle("POST /projects/{id}/name", naming.NewRenameHandler(projects))
	mux.Handle("DELETE /projects/{id}", project.NewDeleteHandler(projects))
	imageStore := illustration.NewStore(db, logger)
	images := illustration.New(projects, imageStore, retouch.NewEditor(rembgPath))
	mux.Handle("GET /projects/{id}/images", images.NewPageHandler())
	mux.Handle("POST /projects/{id}/images/draft", images.NewPreviewHandler())
	mux.Handle("GET /projects/{id}/images/drafts/{draft}", illustration.NewDraftHandler(imageStore))
	mux.Handle("DELETE /projects/{id}/images/upload", images.NewRemoveUploadHandler())
	mux.Handle("POST /projects/{id}/images", images.NewSaveHandler())
	mux.Handle("POST /projects/{id}/images/{image}/select", images.NewSelectHandler())
	mux.Handle("DELETE /projects/{id}/images/{image}", images.NewDeleteHandler())
	mux.Handle("GET /images/{image}", illustration.NewImageHandler(imageStore))
	mux.Handle("GET /balance", NewBalancePageHandler())
	mux.Handle("GET /v1/health", NewHealthHandler())
	mux.Handle("GET /generate/estimate", NewEstimateHandler())
	mux.Handle("GET /balance/amount", billing.NewBalanceHandler(client))
	return errorpage.Handler(mux)
}
