// Package video serves step 3 of a project: generating videos on Runpod from
// the image selected in step 2, listing them with their prompts and source
// images, and choosing one for step 4.
package video

import (
	"errors"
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
// client, and uploading the source image for Runpod through uploader.
func New(projects project.Store, videos studio.Store, client runpod.Client, uploader studio.Uploader) Step {
	return Step{projects: projects, videos: videos, generator: studio.NewGenerator(videos, client, uploader)}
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

// NewSelectHandler selects the video named by {video} as step 4's input, and
// shows every tile's actions again, since the selection moved.
func (s Step) NewSelectHandler() http.Handler {
	return s.listChange(func(r *http.Request, p project.Project) error {
		return s.videos.Choose(r.Context(), p.ProjectID, r.PathValue("video"))
	}, func(sse *datastar.ServerSentEventGenerator, r *http.Request, p project.Project, g studio.Listing) {
		for _, v := range g.Videos {
			sse.PatchElementTempl(videoActions(p, v, g.Selected))
		}
	})
}

// NewDeleteHandler deletes the video named by {video} and removes its tile,
// once the page's delete modal has confirmed it.
func (s Step) NewDeleteHandler() http.Handler {
	return s.listChange(func(r *http.Request, p project.Project) error {
		return s.videos.Delete(r.Context(), p.ProjectID, r.PathValue("video"))
	}, func(sse *datastar.ServerSentEventGenerator, r *http.Request, p project.Project, g studio.Listing) {
		sse.RemoveElementByID("video-" + r.PathValue("video"))
		sse.PatchElementTempl(noVideos(len(g.Videos) == 0))
	})
}

// listChange runs change on the project and then patch with the list as it
// is now, with a message in the list when either failed. patch replaces only
// what changed: replacing a tile would reset its tabs, which Carbon keeps in
// the browser, and hide the video.
func (s Step) listChange(change func(*http.Request, project.Project) error, patch func(*datastar.ServerSentEventGenerator, *http.Request, project.Project, studio.Listing)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		sse := datastar.NewSSE(w, r)
		// Closes the delete modal when the change came from it; what the
		// change did, or why it failed, shows in the list.
		sse.MarshalAndPatchSignals(map[string]bool{"deleteOpen": false})
		if err := change(r, p); err != nil {
			sse.PatchElementTempl(listMessage("Could not change the videos. Reload the page, then try again."))
			return
		}
		g, err := s.videos.List(r.Context(), p.ProjectID)
		if err != nil {
			sse.PatchElementTempl(listMessage("Could not load the videos. Reload the page."))
			return
		}
		patch(sse, r, p, g)
		s.patchSteps(sse, r, p)
	})
}

// patchSteps shows the step indicator and the Back and Next links again,
// since selecting a video, or deleting the selected one, opens or closes
// step 4. When the project cannot be read again, they stay as they were.
func (s Step) patchSteps(sse *datastar.ServerSentEventGenerator, r *http.Request, p project.Project) {
	p, err := s.projects.Get(r.Context(), p.ProjectID)
	if err != nil {
		return
	}
	sse.PatchElementTempl(project.StepIndicator(p, 3))
	sse.PatchElementTempl(project.StepNav(p, 3))
}

// patchNewest puts the project's newest video, the one just requested, at
// the top of the list, leaving the other tiles and their tabs as they are.
func (s Step) patchNewest(sse *datastar.ServerSentEventGenerator, r *http.Request, p project.Project) {
	g, err := s.videos.List(r.Context(), p.ProjectID)
	if err != nil || len(g.Videos) == 0 {
		sse.PatchElementTempl(listMessage("Could not load the videos. Reload the page."))
		return
	}
	sse.PatchElementTempl(videoTile(p, g.Videos[0], g.Selected), datastar.WithSelectorID("video-tiles"), datastar.WithModePrepend())
	sse.PatchElementTempl(noVideos(false))
}
