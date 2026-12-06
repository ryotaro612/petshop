// Package video serves step 3 of a project: generating videos on Runpod from
// the image selected in step 2, listing them with their prompts and source
// images, and choosing one for step 4.
package video

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/layout"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/video/studio"
	"github.com/ryotaro612/petshop/runpod"
	"github.com/starfederation/datastar-go/datastar"
)

// Step serves step 3's page and requests.
type Step struct {
	projects  project.Store
	videos    studio.Store
	generator studio.Generator
}

// New returns step 3, keeping its videos in videos, generating them through
// client, and lending the source image to Runpod through lender.
func New(projects project.Store, videos studio.Store, client runpod.Client, lender studio.Lender) Step {
	return Step{projects: projects, videos: videos, generator: studio.NewGenerator(videos, client, lender)}
}

// Path is step 3's page for the project with id.
func Path(projectID string) string {
	return project.VideoPath(projectID)
}

// NewPageHandler serves step 3's page at /projects/{id}/videos.
func (s Step) NewPageHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		g, err := s.videos.List(r.Context(), p.ProjectID)
		if err != nil {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		img, err := s.videos.SelectedImage(r.Context(), p.ProjectID)
		if err != nil && !errors.Is(err, studio.ErrNotFound) {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		layout.Serve(w, r, Path(p.ProjectID), p.Name, body(p, img.ImageID, g))
	})
}

// NewTileHandler shows the video named by {video} as it is now: its media
// and actions, which a running video's tile requests every few seconds until
// the job finishes. The rest of the tile, with its tabs, stays, so the tab
// the user chose stays chosen.
func (s Step) NewTileHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		v, err := s.videos.Get(r.Context(), p.ProjectID, r.PathValue("video"))
		switch {
		case errors.Is(err, studio.ErrNotFound):
			errorpage.Serve(w, r, http.StatusNotFound)
			return
		case err != nil:
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		g, err := s.videos.List(r.Context(), p.ProjectID)
		if err != nil {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		sse := datastar.NewSSE(w, r)
		sse.PatchElementTempl(videoMedia(p, v))
		sse.PatchElementTempl(videoActions(p, v, g.Selected))
	})
}

// NewSelectHandler selects the video named by {video} as step 4's input.
func (s Step) NewSelectHandler() http.Handler {
	return s.listChange(func(r *http.Request, p project.Project) error {
		return s.videos.Choose(r.Context(), p.ProjectID, r.PathValue("video"))
	})
}

// NewDeleteHandler deletes the video named by {video}.
func (s Step) NewDeleteHandler() http.Handler {
	return s.listChange(func(r *http.Request, p project.Project) error {
		return s.videos.Delete(r.Context(), p.ProjectID, r.PathValue("video"))
	})
}

// listChange runs change on the project and shows the updated list, with a
// message in the list when change failed.
func (s Step) listChange(change func(*http.Request, project.Project) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		sse := datastar.NewSSE(w, r)
		if err := change(r, p); err != nil {
			sse.PatchElementTempl(listMessage("Could not change the videos. Reload the page, then try again."))
			return
		}
		s.patchList(sse, r, p)
	})
}

// patchList shows the project's videos.
func (s Step) patchList(sse *datastar.ServerSentEventGenerator, r *http.Request, p project.Project) {
	g, err := s.videos.List(r.Context(), p.ProjectID)
	if err != nil {
		sse.PatchElementTempl(listMessage("Could not load the videos. Reload the page."))
		return
	}
	sse.PatchElementTempl(videoList(p, g))
}

// estimates is each resolution's estimated price for one video, as "0.30".
func estimates() map[string]string {
	prices := make(map[string]string, len(runpod.Resolutions))
	for _, res := range runpod.Resolutions {
		price, _ := studio.Model.VideoPrice(res, studio.Duration)
		prices[res] = fmt.Sprintf("%.2f", price)
	}
	return prices
}

// jsString writes s as a JavaScript string literal; JSON's escaping is valid
// JavaScript, and templ escapes the attribute it goes in.
func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
