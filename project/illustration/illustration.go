// Package illustration serves step 2 of a project: uploading an image,
// optionally making it transparent and filling the transparent area with a
// key color, saving the result, and choosing a stored image for step 3.
package illustration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io"
	"log/slog"
	"net/http"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/layout"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
	"github.com/starfederation/datastar-go/datastar"
)

// maxImageBytes matches the largest input image the Runpod models document.
const maxImageBytes = 20 << 20

// imageTypes are the input formats the video model accepts.
var imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true}

// Step serves step 2's page and requests.
type Step struct {
	projects project.Store
	images   Store
	editor   retouch.Editor
}

// New returns step 2 on db, applying the edits with editor.
func New(db *sqlx.DB, logger *slog.Logger, projects project.Store, editor retouch.Editor) Step {
	return Step{projects: projects, images: NewStore(db, logger), editor: editor}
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
		images, selected, err := s.images.list(r.Context(), p.ProjectID)
		if err != nil {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		u, _, err := s.images.currentUpload(r.Context(), p.ProjectID)
		if err != nil {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		dr, hasDraft, err := s.images.latestDraft(r.Context(), p.ProjectID)
		if err != nil {
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		layout.Serve(w, r, Path(p.ProjectID), p.Name, body(p, images, selected, u.Name, dr, hasDraft))
	})
}

// NewPreviewHandler shows the project's upload with the posted edits as its
// draft, or why it could not. A posted file replaces the upload and its
// drafts; without one, the edits apply to the kept upload, and a combination
// tried before is shown from its stored draft.
func (s Step) NewPreviewHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Read the upload before the response starts.
		u, hasFile, problem := readUpload(w, r)
		e := postedEdits(r)
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		sse := datastar.NewSSE(w, r)
		defer sse.MarshalAndPatchSignals(map[string]string{"imageStatus": ""})
		if problem != "" {
			sse.PatchElementTempl(draftSection(p, draft{}, false, notice{previewFailed, problem}))
			return
		}
		if hasFile {
			if err := s.images.replaceUpload(r.Context(), p.ProjectID, u); err != nil {
				sse.PatchElementTempl(draftSection(p, draft{}, false, notice{previewFailed, tryAgain}))
				return
			}
			// The file is kept now; the edits that follow post without it.
			sse.ExecuteScript(clearFileInput)
		}
		dr, ok, err := s.preview(r.Context(), p.ProjectID, e)
		switch {
		case errors.Is(err, errEdit):
			sse.PatchElementTempl(draftSection(p, draft{}, false, notice{previewFailed, editProblem(e)}))
		case err != nil:
			sse.PatchElementTempl(draftSection(p, draft{}, false, notice{previewFailed, tryAgain}))
		case !ok:
			sse.PatchElementTempl(draftSection(p, draft{}, false, notice{previewFailed, "Add an image first."}))
			sse.MarshalAndPatchSignals(clearedUpload)
		default:
			sse.PatchElementTempl(draftSection(p, dr, true, notice{}))
		}
	})
}

// errEdit marks a failure of the edits themselves, such as rembg failing.
var errEdit = errors.New("edit image")

// preview returns the project's draft with the edits e, making and storing
// it from the upload when it is new; ok is false when there is no upload. A
// filled transparent draft starts from the transparent one when it exists,
// so rembg runs at most once per upload.
func (s Step) preview(ctx context.Context, projectID string, e retouch.Edits) (draft, bool, error) {
	if dr, ok, err := s.images.draftFor(ctx, projectID, e); err != nil || ok {
		return dr, ok, err
	}
	u, ok, err := s.images.currentUpload(ctx, projectID)
	if err != nil || !ok {
		return draft{}, ok, err
	}
	data, todo := u.Data, e
	if e.Transparent && e.Fill {
		t, ok, err := s.images.draftFor(ctx, projectID, retouch.Edits{Transparent: true})
		if err != nil {
			return draft{}, false, err
		}
		if ok {
			if data, _, err = s.images.draftData(ctx, projectID, t.ID); err != nil {
				return draft{}, false, err
			}
			todo = retouch.Edits{Fill: true}
		}
	}
	out, key, err := s.editor.Apply(ctx, data, todo)
	if err != nil {
		s.images.logged(ctx, "edit image", err)
		return draft{}, false, fmt.Errorf("%w: %w", errEdit, err)
	}
	keyHex := ""
	if key != nil {
		keyHex = hex(*key)
	}
	if err := s.images.addDraft(ctx, projectID, e, keyHex, out); err != nil {
		return draft{}, false, err
	}
	return s.images.draftFor(ctx, projectID, e)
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

// previewFailed titles the form's error when a preview fails.
const previewFailed = "Could not preview the image"

// editProblem tells the user what failed and what to do.
func editProblem(e retouch.Edits) string {
	if e.Transparent {
		return "Could not make the image transparent. Check that rembg is installed (make dev sets it up), then try again."
	}
	return "Could not read the image. Try another PNG, JPEG or WebP file."
}

// readUpload reads the form's "image" file; hasFile is false when the form
// carries none, and problem is a message for the user when the file is too
// large or not a PNG, JPEG or WebP image.
func readUpload(w http.ResponseWriter, r *http.Request) (u upload, hasFile bool, problem string) {
	const msg = "Choose a PNG, JPEG or WebP image of up to 20 MB."
	r.Body = http.MaxBytesReader(w, r.Body, maxImageBytes+1<<20)
	file, header, err := r.FormFile("image")
	if errors.Is(err, http.ErrMissingFile) {
		return upload{}, false, ""
	}
	if err != nil {
		return upload{}, false, msg
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
	if err != nil || len(data) > maxImageBytes || !imageTypes[http.DetectContentType(data)] {
		return upload{}, false, msg
	}
	return upload{Name: header.Filename, Data: data}, true, ""
}

// NewDraftHandler serves the project's draft named by {draft}.
func (s Step) NewDraftHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok, err := s.images.draftData(r.Context(), r.PathValue("id"), r.PathValue("draft"))
		serveBytes(w, r, data, ok, err)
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
			dr, ok, _ := s.images.draftFor(r.Context(), p.ProjectID, e)
			sse.PatchElementTempl(draftSection(p, dr, ok, notice{"Could not save the image", tryAgain}))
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
	images, selected, err := s.images.list(r.Context(), p.ProjectID)
	if err != nil {
		sse.PatchElementTempl(listMessage("Could not load the images. Reload the page."))
		return
	}
	sse.PatchElementTempl(imageList(p, images, selected))
}

// NewImageHandler serves a stored image at /images/{image}.
func (s Step) NewImageHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok, err := s.images.data(r.Context(), r.PathValue("image"))
		serveBytes(w, r, data, ok, err)
	})
}

// serveBytes answers with image bytes, or the 404 or 500 page.
func serveBytes(w http.ResponseWriter, r *http.Request, data []byte, ok bool, err error) {
	switch {
	case err != nil:
		errorpage.Serve(w, r, http.StatusInternalServerError)
	case !ok:
		errorpage.Serve(w, r, http.StatusNotFound)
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

// hex writes c as #RRGGBB.
func hex(c color.NRGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}
