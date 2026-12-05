package illustration

import (
	"bytes"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewWithoutEdits(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	upload := halfTransparentPNG(t)

	body := a.preview(t, upload)

	if got := a.draft(t, body).Body.Bytes(); !bytes.Equal(got, upload) {
		t.Errorf("GET %s/draft after a preview without edits = %d bytes, want the %d uploaded bytes unchanged", Path(a.projectID), len(got), len(upload))
	}
}

func TestPreviewFill(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))

	body := a.preview(t, halfTransparentPNG(t), "fill")

	// Cyan is the candidate farthest from the red character.
	if want := "Key color #00FFFF"; !strings.Contains(body, want) {
		t.Errorf("POST %s/draft with fill: body is missing %q:\n%s", Path(a.projectID), want, body)
	}
	img, err := png.Decode(a.draft(t, body).Body)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{0, 255, 255, 255}) {
		t.Errorf("the filled draft's transparent pixel = %v, want opaque cyan", got)
	}
}

func TestPreviewTransparent(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))

	body := a.preview(t, halfTransparentPNG(t), "transparent")

	if rec := a.draft(t, body); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("GET %s/draft after a transparent preview = %d %q, want 200 image/png", Path(a.projectID), rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestPreviewTransparentWithoutRembg(t *testing.T) {
	t.Parallel()
	a := newApp(t, filepath.Join(t.TempDir(), "missing-rembg"))

	body := a.preview(t, halfTransparentPNG(t), "transparent")

	if want := "Could not make the image transparent"; !strings.Contains(body, want) {
		t.Errorf("POST %s/draft with transparent and no rembg: body = %s, want %q", Path(a.projectID), body, want)
	}
}

func TestPreviewRejectsOtherFiles(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))

	body := a.preview(t, []byte("hello"))

	if want := "Choose a PNG, JPEG or WebP image of up to 20 MB."; !strings.Contains(body, want) {
		t.Errorf("POST %s/draft with a text file: body = %s, want %q", Path(a.projectID), body, want)
	}
}

func TestEditKeptUpload(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	a.preview(t, halfTransparentPNG(t))

	body := a.edit(t, "fill")

	if want := "Key color #00FFFF"; !strings.Contains(body, want) {
		t.Errorf("POST %s/draft with fill and no file: body is missing %q:\n%s", Path(a.projectID), want, body)
	}
}

func TestEditReusesDraft(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	first := draftPath(t, a.preview(t, halfTransparentPNG(t)))
	a.edit(t, "fill")

	again := draftPath(t, a.edit(t))

	if again != first {
		t.Errorf("POST %s/draft back to no edits shows %s, want the stored %s", Path(a.projectID), again, first)
	}
}

func TestNewUploadReplacesDrafts(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	old := draftPath(t, a.preview(t, halfTransparentPNG(t)))

	a.preview(t, halfTransparentPNG(t))

	if rec := a.do(t, http.MethodGet, old, nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET %s after a new upload = %d, want 404", old, rec.Code)
	}
}

func TestEditWithoutUpload(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))

	body := a.edit(t, "fill")

	if want := "Add an image first."; !strings.Contains(body, want) {
		t.Errorf("POST %s/draft with no upload: body = %s, want %q", Path(a.projectID), body, want)
	}
	// The uploader's file item hides once $imageFile is empty.
	if !strings.Contains(body, `"imageFile":""`) {
		t.Errorf("POST %s/draft with no upload does not clear $imageFile:\n%s", Path(a.projectID), body)
	}
}

func TestFillReusesTransparentDraft(t *testing.T) {
	t.Parallel()
	rembg, runs := countingRembg(t)
	a := newApp(t, rembg)
	a.preview(t, halfTransparentPNG(t), "transparent")

	a.edit(t, "transparent", "fill")

	got, err := os.ReadFile(runs)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(got), "run"); n != 1 {
		t.Errorf("POST %s/draft with transparent and fill after a transparent preview ran rembg %d times in all, want 1", Path(a.projectID), n)
	}
}

func TestPreviewProjectNotFound(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	target := Path("0193a7c0-0000-7000-8000-000000000000") + "/draft"

	rec := a.do(t, http.MethodPost, target, nil, "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("POST %s = %d, want 404", target, rec.Code)
	}
}

func TestPreviewEndsBusyState(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content []byte
	}{
		{name: "a preview", content: halfTransparentPNG(t)},
		{name: "a rejected file", content: []byte("hello")},
		{name: "no upload", content: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t, fakeRembg(t))

			body := a.preview(t, tt.content)

			// The form sets $imageStatus to 'active' when it posts; every answer
			// ends it, so the loading state and the locked controls do not stick.
			if !strings.Contains(body, `"imageStatus":""`) {
				t.Errorf("POST %s/draft with %s does not reset $imageStatus:\n%s", Path(a.projectID), tt.name, body)
			}
		})
	}
}

func TestPreviewKeepsFile(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))

	body := a.preview(t, halfTransparentPNG(t))

	// The upload is stored, so the hidden input is emptied and the edits that
	// follow post without the file.
	if !strings.Contains(body, clearFileInput) {
		t.Errorf("POST %s/draft with a file does not clear the file input:\n%s", Path(a.projectID), body)
	}
}

func TestPreviewRejectsLargeFile(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	// A PNG signature, so only the size is wrong.
	large := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 20<<20)...)

	body := a.preview(t, large)

	if want := "Choose a PNG, JPEG or WebP image of up to 20 MB."; !strings.Contains(body, want) {
		t.Errorf("POST %s/draft with a %d-byte file: body = %s, want %q", Path(a.projectID), len(large), body, want)
	}
}
