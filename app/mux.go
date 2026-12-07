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
	"github.com/ryotaro612/petshop/project/illustration/gallery"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
	"github.com/ryotaro612/petshop/project/naming"
	"github.com/ryotaro612/petshop/project/sheet"
	"github.com/ryotaro612/petshop/project/sheet/reel"
	"github.com/ryotaro612/petshop/project/video"
	"github.com/ryotaro612/petshop/project/video/studio"
	"github.com/ryotaro612/petshop/runpod"
)

// NewMux returns a handler that routes every request of the app to its
// handler. client calls Runpod's API (tests point it at a fake server),
// uploader uploads step 3's source images for Runpod, db stores the projects and
// their images and videos, logger records their failures, and rembgPath is
// the rembg command that makes images transparent; frameDir is the folder
// step 4 keeps the frames' files in.
func NewMux(client runpod.Client, uploader studio.Uploader, db *sqlx.DB, logger *slog.Logger, rembgPath, frameDir string) http.Handler {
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
	imageStore := gallery.NewStore(db, logger)
	images := illustration.New(projects, imageStore, retouch.NewEditor(rembgPath))
	mux.Handle("GET /projects/{id}/images", images.NewPageHandler())
	mux.Handle("POST /projects/{id}/images/draft", images.NewPreviewHandler())
	mux.Handle("GET /projects/{id}/images/drafts/{draft}", illustration.NewDraftHandler(imageStore))
	mux.Handle("DELETE /projects/{id}/images/upload", images.NewRemoveUploadHandler())
	mux.Handle("POST /projects/{id}/images", images.NewSaveHandler())
	mux.Handle("POST /projects/{id}/images/{image}/select", images.NewSelectHandler())
	mux.Handle("DELETE /projects/{id}/images/{image}", images.NewDeleteHandler())
	mux.Handle("GET /images/{image}", illustration.NewImageHandler(imageStore))
	videoStore := studio.NewStore(db, logger)
	videos := video.New(projects, videoStore, client, uploader)
	mux.Handle("GET /projects/{id}/videos", videos.NewPageHandler())
	mux.Handle("POST /projects/{id}/videos", videos.NewGenerateHandler())
	mux.Handle("GET /projects/{id}/videos/{video}", videos.NewTileHandler())
	mux.Handle("POST /projects/{id}/videos/{video}/select", videos.NewSelectHandler())
	mux.Handle("DELETE /projects/{id}/videos/{video}", videos.NewDeleteHandler())
	mux.Handle("GET /videos/{video}", video.NewVideoHandler(videoStore))
	frames := reel.NewStore(db, logger, frameDir)
	sheets := sheet.New(projects, frames)
	mux.Handle("GET /projects/{id}/sheet", sheets.NewPageHandler())
	mux.Handle("GET /projects/{id}/sheet/progress", sheets.NewProgressHandler())
	mux.Handle("POST /projects/{id}/sheet/retry", sheets.NewRetryHandler())
	mux.Handle("GET /projects/{id}/sheet/layout", sheets.NewLayoutHandler())
	mux.Handle("GET /projects/{id}/sheet.png", sheets.NewDownloadHandler())
	mux.Handle("GET /frames/{video}/{index}", sheet.NewFrameHandler(frames))
	mux.Handle("GET /balance", NewBalancePageHandler())
	mux.Handle("GET /v1/health", NewHealthHandler())
	mux.Handle("GET /generate/estimate", NewEstimateHandler())
	mux.Handle("GET /balance/amount", billing.NewBalanceHandler(client))
	return errorpage.Handler(mux)
}
