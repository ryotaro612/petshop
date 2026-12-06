// Package sheet serves step 4 of a project: cutting the character out of
// every frame of the selected video, choosing a range of the frames,
// previewing it as a loop and as a sprite sheet, and downloading the sheet.
package sheet

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/layout"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/sheet/reel"
	"github.com/starfederation/datastar-go/datastar"
)

// Step serves step 4's page and requests.
type Step struct {
	projects project.Store
	frames   reel.Store
}

// New returns step 4, reading the cut-out frames from frames.
func New(projects project.Store, frames reel.Store) Step {
	return Step{projects: projects, frames: frames}
}

// Path is step 4's page for the project with id.
func Path(projectID string) string {
	return project.SheetPath(projectID)
}

// work is what step 4 shows for a project: the selected video and how far
// its frames are cut out, with the whole range's layout once they are.
type work struct {
	// videoID is empty when step 3 has no selected video.
	videoID  string
	progress reel.Progress
	sheet    reel.Layout
}

// load asks for the frames of the project's selected video, which starts
// their extraction the first time (S4.2), and returns how far they are.
func (s Step) load(r *http.Request, p project.Project) (work, error) {
	videoID, err := s.frames.SelectedVideo(r.Context(), p.ProjectID)
	if errors.Is(err, reel.ErrNotFound) {
		return work{}, nil
	}
	if err != nil {
		return work{}, err
	}
	if err := s.frames.Request(r.Context(), videoID); err != nil {
		return work{}, err
	}
	w := work{videoID: videoID}
	if w.progress, err = s.frames.Progress(r.Context(), videoID); err != nil {
		return work{}, err
	}
	if w.progress.Done() {
		if w.sheet, err = s.frames.Layout(r.Context(), videoID, 0, w.progress.FrameCount-1, false); err != nil {
			return work{}, err
		}
	}
	return w, nil
}

// NewPageHandler serves step 4's page at /projects/{id}/sheet. Opening it
// with a selected video starts cutting out that video's frames.
func (s Step) NewPageHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		got, err := s.load(r, p)
		if err != nil {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		layout.Serve(w, r, Path(p.ProjectID), p.Name, body(p, got))
	})
}

// NewProgressHandler shows how far the frames are cut out; the page asks
// every few seconds while they are, and gets the editor once they are done.
func (s Step) NewProgressHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		got, err := s.load(r, p)
		if err != nil {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		datastar.NewSSE(w, r).PatchElementTempl(workSection(p, got))
	})
}

// NewRetryHandler clears a failed extraction, so the Extractor tries again.
func (s Step) NewRetryHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		videoID, err := s.frames.SelectedVideo(r.Context(), p.ProjectID)
		if err == nil {
			err = s.frames.Retry(r.Context(), videoID)
		}
		var got work
		if err == nil {
			got, err = s.load(r, p)
		}
		if err != nil {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		datastar.NewSSE(w, r).PatchElementTempl(workSection(p, got))
	})
}

// frameRange is the range the slider chose, as the page counts frames: from
// 1, both ends included.
type frameRange struct {
	First int `json:"first"`
	Last  int `json:"last"`
	// PingPong is the "Ping-pong loop" checkbox.
	PingPong bool `json:"pingPong"`
}

// NewLayoutHandler shows the numbers of the sheet of the frames in the
// $first to $last signals, as a ping-pong loop when $pingPong is set (S4.7).
func (s Step) NewLayoutHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var chosen frameRange
		if err := datastar.ReadSignals(r, &chosen); err != nil {
			errorpage.Serve(w, r, http.StatusBadRequest)
			return
		}
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		videoID, err := s.frames.SelectedVideo(r.Context(), p.ProjectID)
		var sheet reel.Layout
		if err == nil {
			sheet, err = s.frames.Layout(r.Context(), videoID, chosen.First-1, chosen.Last-1, chosen.PingPong)
		}
		switch {
		case errors.Is(err, reel.ErrNotFound), errors.Is(err, reel.ErrRange):
			errorpage.Serve(w, r, http.StatusNotFound)
		case err != nil:
			errorpage.Serve(w, r, http.StatusInternalServerError)
		default:
			datastar.NewSSE(w, r).PatchElementTempl(sheetNumbers(sheet))
		}
	})
}

// NewDownloadHandler builds the sprite sheet of the frames from the first to
// the last query value, counted from 1, forward and then backward when
// pingPong is "true", and sends it as a PNG file named after the project
// (S4.8). Sheets are not stored.
func (s Step) NewDownloadHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		first, errFirst := strconv.Atoi(r.URL.Query().Get("first"))
		last, errLast := strconv.Atoi(r.URL.Query().Get("last"))
		if errFirst != nil || errLast != nil {
			errorpage.Serve(w, r, http.StatusNotFound)
			return
		}
		videoID, err := s.frames.SelectedVideo(r.Context(), p.ProjectID)
		var data []byte
		if err == nil {
			data, err = s.frames.Sheet(r.Context(), videoID, first-1, last-1, r.URL.Query().Get("pingPong") == "true")
		}
		switch {
		case errors.Is(err, reel.ErrNotFound), errors.Is(err, reel.ErrRange):
			errorpage.Serve(w, r, http.StatusNotFound)
		case err != nil:
			errorpage.Serve(w, r, http.StatusInternalServerError)
		default:
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", fileName(p.Name)))
			w.Write(data)
		}
	})
}

// NewFrameHandler serves a video's cut-out frame at /frames/{video}/{index},
// counted from 0. The page asks with the frames' version in the query, and
// a version's frame never changes, so the browser may keep it, which lets
// the preview loop without asking again.
func NewFrameHandler(frames reel.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index, err := strconv.Atoi(r.PathValue("index"))
		if err != nil {
			errorpage.Serve(w, r, http.StatusNotFound)
			return
		}
		data, err := frames.Frame(r.Context(), r.PathValue("video"), index)
		switch {
		case errors.Is(err, reel.ErrNotFound):
			errorpage.Serve(w, r, http.StatusNotFound)
		case err != nil:
			errorpage.Serve(w, r, http.StatusInternalServerError)
		default:
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
			w.Write(data)
		}
	})
}
