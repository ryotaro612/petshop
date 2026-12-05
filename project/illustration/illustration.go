// Package illustration serves step 2 of a project: uploading an image,
// optionally making it transparent and filling the transparent area with a
// key color, saving the result, and choosing a stored image for step 3.
package illustration

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/layout"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
	"github.com/starfederation/datastar-go/datastar"
)

// Step serves step 2's page and requests.
type Step struct {
	projects project.Store
	images   Store
	previews previewer
}

// New returns step 2 on db, applying the edits with editor.
func New(db *sqlx.DB, logger *slog.Logger, projects project.Store, editor retouch.Editor) Step {
	images := NewStore(db, logger)
	return Step{projects: projects, images: images, previews: previewer{images: images, editor: editor}}
}

// Path is step 2's page for the project with id.
func Path(projectID string) string {
	return project.ImagePath(projectID)
}

// NewPageHandler serves step 2's page at /projects/{id}/images.
func (s Step) NewPageHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		g, err := s.images.list(r.Context(), p.ProjectID)
		if err != nil {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		u, err := s.images.currentUpload(r.Context(), p.ProjectID)
		if err != nil && !errors.Is(err, errNotFound) {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		dr, err := s.images.latestDraft(r.Context(), p.ProjectID)
		if err != nil && !errors.Is(err, errNotFound) {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		layout.Serve(w, r, Path(p.ProjectID), p.Name, body(p, g.Images, g.Selected, u.Name, dr, err == nil))
	})
}

// postedEdits are the edits the form's checkboxes ask for.
func postedEdits(r *http.Request) retouch.Edits {
	return retouch.Edits{Transparent: r.FormValue("transparent") != "", Fill: r.FormValue("fill") != ""}
}

// clearFileInput empties the form's hidden file input, so the next post
// carries only the edits.
const clearFileInput = "document.getElementById('image-file').value = ''"

// tryAgain is what to do after a failure the user cannot fix.
const tryAgain = "Try again; if it keeps failing, check the app's log."

// clearedUpload empties the uploader's file item once its draft is
// discarded or saved; the next file chosen replaces the hidden input's file.
var clearedUpload = map[string]string{"imageFile": ""}

// NewDraftHandler serves the project's draft named by {draft}.
func (s Step) NewDraftHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := s.images.draftData(r.Context(), r.PathValue("id"), r.PathValue("draft"))
		serveBytes(w, r, data, err)
	})
}

// NewRemoveUploadHandler deletes the project's upload and its drafts, for
// the uploader's remove icon and Discard.
func (s Step) NewRemoveUploadHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		sse := datastar.NewSSE(w, r)
		if err := s.images.removeUpload(r.Context(), p.ProjectID); err != nil {
			sse.PatchElementTempl(draftSection(p, draft{}, false, notice{"Could not discard the image", tryAgain}))
			return
		}
		sse.PatchElementTempl(draftSection(p, draft{}, false, notice{}))
		sse.MarshalAndPatchSignals(clearedUpload)
		sse.ExecuteScript(clearFileInput)
	})
}

// NewSaveHandler stores the draft with the posted edits as a new image,
// deletes the upload and its drafts so it is not saved twice, and shows the
// updated list.
func (s Step) NewSaveHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e := postedEdits(r)
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		sse := datastar.NewSSE(w, r)
		saved, err := s.images.save(r.Context(), p.ProjectID, e)
		switch {
		case err != nil:
			dr, err := s.images.draftFor(r.Context(), p.ProjectID, e)
			sse.PatchElementTempl(draftSection(p, dr, err == nil, notice{"Could not save the image", tryAgain}))
			return
		case !saved:
			sse.PatchElementTempl(draftSection(p, draft{}, false, notice{"Could not save the image", "The preview is no longer available. Add the image again."}))
		default:
			sse.PatchElementTempl(draftSection(p, draft{}, false, notice{}))
			s.patchList(sse, r, p)
		}
		sse.MarshalAndPatchSignals(clearedUpload)
		sse.ExecuteScript(clearFileInput)
	})
}

// NewSelectHandler selects the image named by {image} as step 3's input.
func (s Step) NewSelectHandler() http.Handler {
	return s.listChange(func(r *http.Request, p project.Project) error {
		return s.images.choose(r.Context(), p.ProjectID, r.PathValue("image"))
	})
}

// NewDeleteHandler deletes the image named by {image}. An image is cheap to
// upload again, so Carbon's low-impact delete needs no confirmation.
func (s Step) NewDeleteHandler() http.Handler {
	return s.listChange(func(r *http.Request, p project.Project) error {
		return s.images.delete(r.Context(), p.ProjectID, r.PathValue("image"))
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
			sse.PatchElementTempl(listMessage("Could not change the images. Reload the page, then try again."))
			return
		}
		s.patchList(sse, r, p)
	})
}

// patchList shows the project's stored images.
func (s Step) patchList(sse *datastar.ServerSentEventGenerator, r *http.Request, p project.Project) {
	g, err := s.images.list(r.Context(), p.ProjectID)
	if err != nil {
		sse.PatchElementTempl(listMessage("Could not load the images. Reload the page."))
		return
	}
	sse.PatchElementTempl(imageList(p, g.Images, g.Selected))
}

// NewImageHandler serves a stored image at /images/{image}.
func (s Step) NewImageHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := s.images.data(r.Context(), r.PathValue("image"))
		serveBytes(w, r, data, err)
	})
}

// serveBytes answers with image bytes, or the 404 or 500 page.
func serveBytes(w http.ResponseWriter, r *http.Request, data []byte, err error) {
	switch {
	case errors.Is(err, errNotFound):
		errorpage.Serve(w, r, http.StatusNotFound)
	case err != nil:
		errorpage.Serve(w, r, http.StatusInternalServerError)
	default:
		w.Header().Set("Content-Type", http.DetectContentType(data))
		w.Write(data)
	}
}

// draftBusy is the Datastar expression that disables the draft's buttons:
// always without a draft, and while the form's edits run.
func draftBusy(hasDraft bool) string {
	if !hasDraft {
		return "true"
	}
	return "$imageStatus == 'active'"
}

// draftURL is the draft's image; each draft has its own id, so the browser
// loads a new image for each preview.
func draftURL(p project.Project, dr draft) string {
	return Path(p.ProjectID) + "/drafts/" + dr.ID
}

// uploadSignals are the form's initial signals, with the kept upload's file
// name for the uploader's file item, empty when there is none.
func uploadSignals(name string) string {
	b, _ := json.Marshal(map[string]string{"imageStatus": "", "imageFile": name})
	return string(b)
}
