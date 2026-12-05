package illustration

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
)

func TestImage(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	upload := halfTransparentPNG(t)
	id := a.saved(t, upload)
	target := "/images/" + id

	rec := a.do(t, http.MethodGet, target, nil, "")

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("GET %s = %d %q, want 200 image/png", target, rec.Code, rec.Header().Get("Content-Type"))
	}
	if !bytes.Equal(rec.Body.Bytes(), upload) {
		t.Errorf("GET %s = %d bytes, want the %d saved bytes", target, rec.Body.Len(), len(upload))
	}
}

func TestImageNotFound(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	target := "/images/0193a7c0-0000-7000-8000-000000000000"

	rec := a.do(t, http.MethodGet, target, nil, "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("GET %s = %d, want 404", target, rec.Code)
	}
}

func TestDraft(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	upload := halfTransparentPNG(t)
	target := draftPath(t, a.preview(t, upload))

	rec := a.do(t, http.MethodGet, target, nil, "")

	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), upload) {
		t.Errorf("GET %s = %d with %d bytes, want 200 with the %d uploaded bytes", target, rec.Code, rec.Body.Len(), len(upload))
	}
}

func TestDraftNotFound(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	target := Path(a.projectID) + "/drafts/0193a7c0-0000-7000-8000-000000000000"

	rec := a.do(t, http.MethodGet, target, nil, "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("GET %s = %d, want 404", target, rec.Code)
	}
}

func TestDraftOfOtherProject(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	shown := draftPath(t, a.preview(t, halfTransparentPNG(t)))
	target := Path(a.otherProject(t)) + "/drafts/" + shown[strings.LastIndex(shown, "/")+1:]

	rec := a.do(t, http.MethodGet, target, nil, "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("GET %s with another project's draft = %d, want 404", target, rec.Code)
	}
}
