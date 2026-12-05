package illustration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io"
	"net/http"

	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
	"github.com/starfederation/datastar-go/datastar"
)

// maxImageBytes matches the largest input image the Runpod models document.
const maxImageBytes = 20 << 20

// imageTypes are the input formats the video model accepts.
var imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true}

// NewPreviewHandler shows the project's upload with the posted edits as its
// draft, or why it could not. A posted file replaces the upload and its
// drafts; without one, the edits apply to the kept upload, and a combination
// tried before is shown from its stored draft.
func (s Step) NewPreviewHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Read the upload before the response starts.
		u, uploadErr := readUpload(w, r)
		e := postedEdits(r)
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		sse := datastar.NewSSE(w, r)
		defer sse.MarshalAndPatchSignals(map[string]string{"imageStatus": ""})
		if errors.Is(uploadErr, errBadUpload) {
			sse.PatchElementTempl(draftSection(p, draft{}, false, notice{previewFailed, "Choose a PNG, JPEG or WebP image of up to 20 MB."}))
			return
		}
		if uploadErr == nil {
			if err := s.images.replaceUpload(r.Context(), p.ProjectID, u); err != nil {
				sse.PatchElementTempl(draftSection(p, draft{}, false, notice{previewFailed, tryAgain}))
				return
			}
			// The file is kept now; the edits that follow post without it.
			sse.ExecuteScript(clearFileInput)
		}
		dr, err := s.previews.preview(r.Context(), p.ProjectID, e)
		switch {
		case errors.Is(err, errEdit):
			sse.PatchElementTempl(draftSection(p, draft{}, false, notice{previewFailed, editProblem(e)}))
		case errors.Is(err, errNotFound):
			sse.PatchElementTempl(draftSection(p, draft{}, false, notice{previewFailed, "Add an image first."}))
			sse.MarshalAndPatchSignals(clearedUpload)
		case err != nil:
			sse.PatchElementTempl(draftSection(p, draft{}, false, notice{previewFailed, tryAgain}))
		default:
			sse.PatchElementTempl(draftSection(p, dr, true, notice{}))
		}
	})
}

// previewer makes and keeps the drafts of a project's upload.
type previewer struct {
	images Store
	editor retouch.Editor
}

// errEdit marks a failure of the edits themselves, such as rembg failing.
var errEdit = errors.New("edit image")

// preview returns the project's draft with the edits e, making and storing
// it from the upload when it is new, or errNotFound when there is no upload.
// A filled transparent draft starts from the transparent one when it exists,
// so rembg runs at most once per upload.
func (p previewer) preview(ctx context.Context, projectID string, e retouch.Edits) (draft, error) {
	if dr, err := p.images.draftFor(ctx, projectID, e); !errors.Is(err, errNotFound) {
		return dr, err
	}
	u, err := p.images.currentUpload(ctx, projectID)
	if err != nil {
		return draft{}, err
	}
	data, todo := u.Data, e
	if e.Transparent && e.Fill {
		t, err := p.images.draftFor(ctx, projectID, retouch.Edits{Transparent: true})
		switch {
		case err == nil:
			if data, err = p.images.draftData(ctx, projectID, t.ID); err != nil {
				return draft{}, err
			}
			todo = retouch.Edits{Fill: true}
		case !errors.Is(err, errNotFound):
			return draft{}, err
		}
	}
	out, err := p.editor.Apply(ctx, data, todo)
	if err != nil {
		p.images.logged(ctx, "edit image", err)
		return draft{}, fmt.Errorf("%w: %w", errEdit, err)
	}
	keyHex := ""
	if out.Key != nil {
		keyHex = hex(*out.Key)
	}
	if err := p.images.addDraft(ctx, projectID, e, keyHex, out.Data); err != nil {
		return draft{}, err
	}
	return p.images.draftFor(ctx, projectID, e)
}

// hex writes c as #RRGGBB.
func hex(c color.NRGBA) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// previewFailed titles the form's error when a preview fails.
const previewFailed = "Could not preview the image"

// editProblem tells the user what failed and what to do.
func editProblem(e retouch.Edits) string {
	if e.Transparent {
		return "Could not make the image transparent. Check that rembg is installed (make dev sets it up), then try again."
	}
	return "Could not read the image. Try another PNG, JPEG or WebP file."
}

// errBadUpload is readUpload's answer to a file that is too large or not a
// PNG, JPEG or WebP image.
var errBadUpload = errors.New("bad upload")

// readUpload reads the form's "image" file. It returns http.ErrMissingFile
// when the form carries none, and errBadUpload for a file the video model
// cannot take.
func readUpload(w http.ResponseWriter, r *http.Request) (upload, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImageBytes+1<<20)
	file, header, err := r.FormFile("image")
	if errors.Is(err, http.ErrMissingFile) {
		return upload{}, err
	}
	if err != nil {
		return upload{}, errBadUpload
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
	if err != nil || len(data) > maxImageBytes || !imageTypes[http.DetectContentType(data)] {
		return upload{}, errBadUpload
	}
	return upload{Name: header.Filename, Data: data}, nil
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
