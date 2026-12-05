package illustration

import (
	"context"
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
		dr, ok, err := s.previews.preview(r.Context(), p.ProjectID, e)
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

// previewer makes and keeps the drafts of a project's upload.
type previewer struct {
	images Store
	editor retouch.Editor
}

// errEdit marks a failure of the edits themselves, such as rembg failing.
var errEdit = errors.New("edit image")

// preview returns the project's draft with the edits e, making and storing
// it from the upload when it is new; ok is false when there is no upload. A
// filled transparent draft starts from the transparent one when it exists,
// so rembg runs at most once per upload.
func (p previewer) preview(ctx context.Context, projectID string, e retouch.Edits) (draft, bool, error) {
	if dr, ok, err := p.images.draftFor(ctx, projectID, e); err != nil || ok {
		return dr, ok, err
	}
	u, ok, err := p.images.currentUpload(ctx, projectID)
	if err != nil || !ok {
		return draft{}, ok, err
	}
	data, todo := u.Data, e
	if e.Transparent && e.Fill {
		t, ok, err := p.images.draftFor(ctx, projectID, retouch.Edits{Transparent: true})
		if err != nil {
			return draft{}, false, err
		}
		if ok {
			if data, _, err = p.images.draftData(ctx, projectID, t.ID); err != nil {
				return draft{}, false, err
			}
			todo = retouch.Edits{Fill: true}
		}
	}
	out, key, err := p.editor.Apply(ctx, data, todo)
	if err != nil {
		p.images.logged(ctx, "edit image", err)
		return draft{}, false, fmt.Errorf("%w: %w", errEdit, err)
	}
	keyHex := ""
	if key != nil {
		keyHex = hex(*key)
	}
	if err := p.images.addDraft(ctx, projectID, e, keyHex, out); err != nil {
		return draft{}, false, err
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
