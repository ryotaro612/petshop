// Package illustration serves step 2 of a project: uploading an image,
// optionally making it transparent and filling the transparent area with a
// key color, saving the result, and choosing a stored image for step 3.
package illustration

import (
	"errors"
	"net/http"

	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/layout"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/illustration/gallery"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
	"github.com/starfederation/datastar-go/datastar"
)

// Step serves step 2's page and requests.
type Step struct {
	projects project.Store
	images   gallery.Store
	previews gallery.Previewer
}

// New returns step 2, keeping its images in images and applying the edits
// with editor.
func New(projects project.Store, images gallery.Store, editor retouch.Editor) Step {
	return Step{projects: projects, images: images, previews: gallery.NewPreviewer(images, editor)}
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
		g, err := s.images.Saved(r.Context(), p.ProjectID)
		if err != nil {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		u, err := s.images.CurrentUpload(r.Context(), p.ProjectID)
		if err != nil && !errors.Is(err, gallery.ErrNotFound) {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		dr, err := s.images.LatestDraft(r.Context(), p.ProjectID)
		if err != nil && !errors.Is(err, gallery.ErrNotFound) {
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

// NewRemoveUploadHandler deletes the project's upload and its drafts, for
// the uploader's remove icon and Discard.
func (s Step) NewRemoveUploadHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		sse := datastar.NewSSE(w, r)
		if err := s.images.RemoveUpload(r.Context(), p.ProjectID); err != nil {
			sse.PatchElementTempl(draftSection(p, gallery.Draft{}, false, notice{"Could not discard the image", tryAgain}))
			return
		}
		sse.PatchElementTempl(draftSection(p, gallery.Draft{}, false, notice{}))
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
		saved, err := s.images.Save(r.Context(), p.ProjectID, e)
		switch {
		case err != nil:
			dr, err := s.images.DraftFor(r.Context(), p.ProjectID, e)
			sse.PatchElementTempl(draftSection(p, dr, err == nil, notice{"Could not save the image", tryAgain}))
			return
		case !saved:
			sse.PatchElementTempl(draftSection(p, gallery.Draft{}, false, notice{"Could not save the image", "The preview is no longer available. Add the image again."}))
		default:
			sse.PatchElementTempl(draftSection(p, gallery.Draft{}, false, notice{}))
			s.patchList(sse, r, p, "")
		}
		sse.MarshalAndPatchSignals(clearedUpload)
		sse.ExecuteScript(clearFileInput)
	})
}

// NewSelectHandler selects the image named by {image} as step 3's input.
func (s Step) NewSelectHandler() http.Handler {
	return s.listChange(func(r *http.Request, p project.Project) error {
		return s.images.Choose(r.Context(), p.ProjectID, r.PathValue("image"))
	})
}

// NewDeleteHandler deletes the image named by {image}, once the page's
// delete modal has confirmed it.
func (s Step) NewDeleteHandler() http.Handler {
	return s.listChange(func(r *http.Request, p project.Project) error {
		return s.images.Delete(r.Context(), p.ProjectID, r.PathValue("image"))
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
		// Closes the delete modal when the change came from it; what the
		// change did, or why it was refused, shows in the list.
		sse.MarshalAndPatchSignals(map[string]bool{"deleteOpen": false})
		err := change(r, p)
		switch {
		case errors.Is(err, gallery.ErrImageInUse):
			s.patchList(sse, r, p, "Videos in step 3 were generated from this image. Delete those videos first, then delete the image.")
		case err != nil:
			sse.PatchElementTempl(listMessage("Could not change the images. Reload the page, then try again."))
		default:
			s.patchList(sse, r, p, "")
			s.patchSteps(sse, r, p)
		}
	})
}

// patchSteps shows the step indicator and the Back and Next links again,
// since selecting an image, or deleting the selected one, opens or closes
// step 3. When the project cannot be read again, they stay as they were.
func (s Step) patchSteps(sse *datastar.ServerSentEventGenerator, r *http.Request, p project.Project) {
	p, err := s.projects.Get(r.Context(), p.ProjectID)
	if err != nil {
		return
	}
	sse.PatchElementTempl(project.StepIndicator(p, 2))
	sse.PatchElementTempl(project.StepNav(p, 2))
}

// patchList shows the project's stored images, with problem above them when
// it is not empty.
func (s Step) patchList(sse *datastar.ServerSentEventGenerator, r *http.Request, p project.Project, problem string) {
	g, err := s.images.Saved(r.Context(), p.ProjectID)
	if err != nil {
		sse.PatchElementTempl(listMessage("Could not load the images. Reload the page."))
		return
	}
	sse.PatchElementTempl(imageList(p, g.Images, g.Selected, problem))
}
