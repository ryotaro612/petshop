package illustration

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/illustration/gallery"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
	"github.com/starfederation/datastar-go/datastar"
)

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
			sse.PatchElementTempl(draftSection(p, gallery.Draft{}, false, notice{previewFailed, "Choose a PNG, JPEG or WebP image of up to 20 MB."}))
			return
		}
		if uploadErr == nil {
			if err := s.images.ReplaceUpload(r.Context(), p.ProjectID, u); err != nil {
				sse.PatchElementTempl(draftSection(p, gallery.Draft{}, false, notice{previewFailed, tryAgain}))
				return
			}
			// The file is kept now; the edits that follow post without it.
			sse.ExecuteScript(clearFileInput)
		}
		dr, err := s.previews.Preview(r.Context(), p.ProjectID, e)
		switch {
		case errors.Is(err, gallery.ErrEdit):
			sse.PatchElementTempl(draftSection(p, gallery.Draft{}, false, notice{previewFailed, editProblem(e)}))
		case errors.Is(err, gallery.ErrNotFound):
			sse.PatchElementTempl(draftSection(p, gallery.Draft{}, false, notice{previewFailed, "Add an image first."}))
			sse.MarshalAndPatchSignals(clearedUpload)
		case err != nil:
			sse.PatchElementTempl(draftSection(p, gallery.Draft{}, false, notice{previewFailed, tryAgain}))
		default:
			sse.PatchElementTempl(draftSection(p, dr, true, notice{}))
		}
	})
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
// cannot take (gallery.Accepts).
func readUpload(w http.ResponseWriter, r *http.Request) (gallery.Upload, error) {
	r.Body = http.MaxBytesReader(w, r.Body, gallery.MaxImageBytes+1<<20)
	file, header, err := r.FormFile("image")
	if errors.Is(err, http.ErrMissingFile) {
		return gallery.Upload{}, err
	}
	if err != nil {
		return gallery.Upload{}, errBadUpload
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, gallery.MaxImageBytes+1))
	if err != nil || !gallery.Accepts(data) {
		return gallery.Upload{}, errBadUpload
	}
	return gallery.Upload{Name: header.Filename, Data: data}, nil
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
func draftURL(p project.Project, dr gallery.Draft) string {
	return Path(p.ProjectID) + "/drafts/" + dr.ID
}

// uploadSignals are the form's initial signals, with the kept upload's file
// name for the uploader's file item, empty when there is none.
func uploadSignals(name string) string {
	b, _ := json.Marshal(map[string]string{"imageStatus": "", "imageFile": name})
	return string(b)
}
