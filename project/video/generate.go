package video

import (
	"errors"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/video/studio"
	"github.com/ryotaro612/petshop/runpod"
	"github.com/starfederation/datastar-go/datastar"
)

// NewGenerateHandler sends a paid video request to Runpod with the posted
// prompts, resolution and seed, from the image selected in step 2, and shows
// the new video in the list while it is generated. Only the Generate button
// posts here (S3.2).
func (s Step) NewGenerateHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Read the form before the response starts.
		req, problem := postedRequest(r)
		p, ok := project.Load(w, r, s.projects)
		if !ok {
			return
		}
		sse := datastar.NewSSE(w, r)
		defer sse.MarshalAndPatchSignals(map[string]string{"videoStatus": ""})
		if problem != "" {
			sse.PatchElementTempl(formNotice(notice{generateFailed, problem}))
			return
		}
		switch err := s.generator.Generate(r.Context(), p.ProjectID, req); {
		case errors.Is(err, studio.ErrNoImage):
			sse.PatchElementTempl(formNotice(notice{generateFailed, "Select an image for the video in step 2 first."}))
			return
		case errors.Is(err, studio.ErrUpload):
			sse.PatchElementTempl(formNotice(notice{generateFailed, "Could not upload the image to R2 for Runpod. Check the R2 settings, then try again."}))
			return
		case errors.Is(err, studio.ErrRefused):
			sse.PatchElementTempl(formNotice(notice{generateFailed, "Runpod did not accept the request. Check the balance and the app's log, then try again."}))
			return
		case errors.Is(err, studio.ErrUnrecorded):
			sse.PatchElementTempl(formNotice(notice{generateFailed, "Runpod is generating the video, but the app could not record it. Check the app's log."}))
			return
		case err != nil:
			sse.PatchElementTempl(formNotice(notice{generateFailed, tryAgain}))
			return
		}
		sse.PatchElementTempl(formNotice(notice{}))
		s.patchNewest(sse, r, p)
	})
}

// generateFailed titles the form's error when a request is not sent.
const generateFailed = "Could not generate the video"

// tryAgain is what to do after a failure the user cannot fix.
const tryAgain = "Try again; if it keeps failing, check the app's log."

// postedRequest reads the form: the prompts, a resolution the model offers,
// and the seed, picked at random when the field is empty. problem tells the
// user what to fix, empty when the form is valid.
func postedRequest(r *http.Request) (req studio.Request, problem string) {
	req = studio.Request{
		Prompt:         strings.TrimSpace(r.FormValue("prompt")),
		NegativePrompt: strings.TrimSpace(r.FormValue("negative_prompt")),
		Resolution:     r.FormValue("resolution"),
		Duration:       studio.Duration,
	}
	if req.Prompt == "" {
		return req, "Enter a prompt."
	}
	if !slices.Contains(runpod.Resolutions, req.Resolution) {
		return req, "Choose 480p, 720p or 1080p."
	}
	seed := strings.TrimSpace(r.FormValue("seed"))
	if seed == "" {
		req.Seed = rand.Int64N(studio.MaxSeed + 1)
		return req, ""
	}
	n, err := strconv.ParseInt(seed, 10, 64)
	if err != nil || n < 0 || n > studio.MaxSeed {
		return req, "Enter a seed from 0 to 2147483647, or leave it empty for a random one."
	}
	req.Seed = n
	return req, ""
}
