package illustration

import (
	"bytes"
	"html"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db/dbtest"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/illustration/gallery"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
)

// app is step 2's routes on a new database, as the app registers them, with
// a project to work on.
type app struct {
	sut       http.Handler
	db        *sqlx.DB
	projectID string
}

// newApp builds step 2 with rembgPath as its rembg command.
func newApp(t *testing.T, rembgPath string) app {
	t.Helper()
	db := dbtest.Open(t)
	logger := slog.New(slog.DiscardHandler)
	projects := project.NewStore(db, logger)
	p, err := projects.Create(t.Context(), "Alice idle")
	if err != nil {
		t.Fatal(err)
	}
	images := gallery.NewStore(db, logger)
	step := New(projects, images, retouch.NewEditor(rembgPath))
	mux := http.NewServeMux()
	mux.Handle("GET /projects/{id}/images", step.NewPageHandler())
	mux.Handle("POST /projects/{id}/images/draft", step.NewPreviewHandler())
	mux.Handle("GET /projects/{id}/images/drafts/{draft}", NewDraftHandler(images))
	mux.Handle("DELETE /projects/{id}/images/upload", step.NewRemoveUploadHandler())
	mux.Handle("POST /projects/{id}/images", step.NewSaveHandler())
	mux.Handle("POST /projects/{id}/images/{image}/select", step.NewSelectHandler())
	mux.Handle("DELETE /projects/{id}/images/{image}", step.NewDeleteHandler())
	mux.Handle("GET /images/{image}", NewImageHandler(images))
	return app{sut: mux, db: db, projectID: p.ProjectID}
}

// fakeRembg writes a rembg stand-in that copies its input to its output,
// as `rembg i in out` does after removing the background.
func fakeRembg(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rembg")
	if err := os.WriteFile(path, []byte("#!/bin/sh\ncp \"$2\" \"$3\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// do sends one request and returns the recorder.
func (a app) do(t *testing.T, method, target string, body *bytes.Buffer, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	if body == nil {
		body = &bytes.Buffer{}
	}
	req := httptest.NewRequest(method, target, body).WithContext(t.Context())
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	a.sut.ServeHTTP(rec, req)
	return rec
}

// preview posts content as the image with the given edit fields set to on,
// and returns the response.
func (a app) preview(t *testing.T, content []byte, editFields ...string) string {
	t.Helper()
	return a.postForm(t, Path(a.projectID)+"/draft", content, editFields...)
}

// edit posts the given edit fields set to on without a file, as the form does
// once the upload is kept, and returns the response.
func (a app) edit(t *testing.T, editFields ...string) string {
	t.Helper()
	return a.postForm(t, Path(a.projectID)+"/draft", nil, editFields...)
}

// postForm posts a multipart form to target, with content as the image when
// it is not nil and the given fields set to on.
func (a app) postForm(t *testing.T, target string, content []byte, fields ...string) string {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if content != nil {
		part, err := w.CreateFormFile("image", "alice.png")
		if err != nil {
			t.Fatal(err)
		}
		part.Write(content)
	}
	for _, f := range fields {
		w.WriteField(f, "on")
	}
	w.Close()
	return a.do(t, http.MethodPost, target, &body, w.FormDataContentType()).Body.String()
}

// draftPath is the path of the draft image a preview response shows.
func draftPath(t *testing.T, body string) string {
	t.Helper()
	m := regexp.MustCompile(`/projects/[0-9a-f-]{36}/images/drafts/[0-9a-f-]{36}`).FindString(body)
	if m == "" {
		t.Fatalf("the response shows no draft:\n%s", body)
	}
	return m
}

// draft returns the draft image a preview response shows, as served.
func (a app) draft(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	return a.do(t, http.MethodGet, draftPath(t, body), nil, "")
}

// page returns step 2's page.
func (a app) page(t *testing.T) string {
	t.Helper()
	return a.do(t, http.MethodGet, Path(a.projectID), nil, "").Body.String()
}

// saved previews content without edits, saves it, and returns its id.
func (a app) saved(t *testing.T, content []byte) string {
	t.Helper()
	a.preview(t, content)
	a.postForm(t, "/projects/"+a.projectID+"/images", nil)
	m := regexp.MustCompile(`/images/([0-9a-f-]{36})`).FindStringSubmatch(a.page(t))
	if m == nil {
		t.Fatal("the page lists no saved image")
	}
	return m[1]
}

// halfTransparentPNG is a 4x2 PNG whose left half is transparent and right
// half opaque red, like a character cut out of its background.
func halfTransparentPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		for x := 2; x < 4; x++ {
			img.Set(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPage(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))

	body := a.page(t)

	for _, want := range []string{"Alice idle", `label="Image" state="current"`, "No images yet.", `href="` + project.NamePath(a.projectID) + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("GET %s: body is missing %q:\n%s", Path(a.projectID), want, body)
		}
	}
}

func TestPageNotFound(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	path := Path("0193a7c0-0000-7000-8000-000000000000")

	rec := a.do(t, http.MethodGet, path, nil, "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("GET %s = %d, want 404", path, rec.Code)
	}
}

func TestSave(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	upload := halfTransparentPNG(t)
	shown := draftPath(t, a.preview(t, upload))

	body := a.postForm(t, "/projects/"+a.projectID+"/images", nil)

	m := regexp.MustCompile(`/images/([0-9a-f-]{36})`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("POST /projects/%s/images lists no saved image:\n%s", a.projectID, body)
	}
	if got := a.do(t, http.MethodGet, "/images/"+m[1], nil, "").Body.Bytes(); !bytes.Equal(got, upload) {
		t.Errorf("GET /images/%s = %d bytes, want the %d saved bytes", m[1], len(got), len(upload))
	}
	// Saving deletes the upload and its drafts, so the image is not saved twice.
	if rec := a.do(t, http.MethodGet, shown, nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET %s after saving = %d, want 404", shown, rec.Code)
	}
}

func TestDiscard(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	shown := draftPath(t, a.preview(t, halfTransparentPNG(t)))
	target := Path(a.projectID) + "/upload"

	body := a.do(t, http.MethodDelete, target, nil, "").Body.String()

	if rec := a.do(t, http.MethodGet, shown, nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET %s after DELETE %s = %d, want 404", shown, target, rec.Code)
	}
	// The uploader's file item hides once $imageFile is empty.
	if !strings.Contains(body, `"imageFile":""`) {
		t.Errorf("DELETE %s does not clear $imageFile:\n%s", target, body)
	}
}

func TestPageShowsKeptDraft(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	shown := draftPath(t, a.preview(t, halfTransparentPNG(t), "fill"))

	body := html.UnescapeString(a.page(t))

	// A reload or restart keeps the upload, its newest draft and its edits.
	for _, want := range []string{shown, `"imageFile":"alice.png"`, `id="image-fill" name="fill" checked`} {
		if !strings.Contains(body, want) {
			t.Errorf("GET %s after a preview: body is missing %q", Path(a.projectID), want)
		}
	}
}

func TestSaveWithoutDraft(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	target := "/projects/" + a.projectID + "/images"

	body := a.do(t, http.MethodPost, target, nil, "").Body.String()

	for _, want := range []string{`id="image-draft"`, `title="Could not save the image"`, "Add the image again."} {
		if !strings.Contains(body, want) {
			t.Errorf("POST %s without a draft: body is missing %q:\n%s", target, want, body)
		}
	}
	if !strings.Contains(body, `<cds-button kind="primary" disabled`) {
		t.Errorf("POST %s without a draft leaves Save enabled:\n%s", target, body)
	}
}

func TestSelect(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	id := a.saved(t, halfTransparentPNG(t))

	body := a.do(t, http.MethodPost, "/projects/"+a.projectID+"/images/"+id+"/select", nil, "").Body.String()

	if want := "Selected for the video"; !strings.Contains(body, want) {
		t.Errorf("POST /projects/%s/images/%s/select: body = %s, want %q", a.projectID, id, body, want)
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	id := a.saved(t, halfTransparentPNG(t))

	a.do(t, http.MethodDelete, "/projects/"+a.projectID+"/images/"+id, nil, "")

	if rec := a.do(t, http.MethodGet, "/images/"+id, nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET /images/%s after deleting it = %d, want 404", id, rec.Code)
	}
}

func TestDeletingTheProjectDeletesItsImages(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	id := a.saved(t, halfTransparentPNG(t))

	if _, err := a.db.Exec("DELETE FROM projects WHERE project_id = ?", a.projectID); err != nil {
		t.Fatal(err)
	}

	if rec := a.do(t, http.MethodGet, "/images/"+id, nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET /images/%s after deleting its project = %d, want 404", id, rec.Code)
	}
}

// countingRembg writes a rembg stand-in like fakeRembg that also appends a
// line to the returned file on each run.
func countingRembg(t *testing.T) (path, runs string) {
	t.Helper()
	dir := t.TempDir()
	path, runs = filepath.Join(dir, "rembg"), filepath.Join(dir, "runs")
	script := "#!/bin/sh\necho run >> '" + runs + "'\ncp \"$2\" \"$3\"\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, runs
}

// otherProject creates a second project in a's database and returns its id.
func (a app) otherProject(t *testing.T) string {
	t.Helper()
	p, err := project.NewStore(a.db, slog.New(slog.DiscardHandler)).Create(t.Context(), "Bob walk")
	if err != nil {
		t.Fatal(err)
	}
	return p.ProjectID
}

func TestSaveChosenEdits(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	a.preview(t, halfTransparentPNG(t))
	a.edit(t, "fill")

	body := a.postForm(t, Path(a.projectID), nil, "fill")

	m := regexp.MustCompile(`/images/([0-9a-f-]{36})`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("POST %s with fill lists no saved image:\n%s", Path(a.projectID), body)
	}
	img, err := png.Decode(a.do(t, http.MethodGet, "/images/"+m[1], nil, "").Body)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{0, 255, 255, 255}) {
		t.Errorf("the image saved with fill has transparent pixel %v, want the filled draft's opaque cyan", got)
	}
}

func TestPageShowsSelection(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	id := a.saved(t, halfTransparentPNG(t))
	a.do(t, http.MethodPost, Path(a.projectID)+"/"+id+"/select", nil, "")

	body := a.page(t)

	if want := "Selected for the video"; !strings.Contains(body, want) {
		t.Errorf("GET %s after selecting %s: body is missing %q", Path(a.projectID), id, want)
	}
}

func TestSelectOtherProjectsImage(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	id := a.saved(t, halfTransparentPNG(t))
	target := Path(a.otherProject(t)) + "/" + id + "/select"

	body := a.do(t, http.MethodPost, target, nil, "").Body.String()

	if want := "Could not change the images."; !strings.Contains(body, want) {
		t.Errorf("POST %s with another project's image: body = %s, want %q", target, body, want)
	}
}

func TestDeleteImageWithVideos(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	id := a.saved(t, halfTransparentPNG(t))
	// Step 3 sent a video request from the image.
	if _, err := a.db.Exec(`INSERT INTO video_jobs (video_job_id, project_id, image_id, model)
		VALUES ('0193a7c0-0000-7000-8000-0000000000b1', ?, ?, 'wan-2-5')`, a.projectID, id); err != nil {
		t.Fatal(err)
	}
	target := Path(a.projectID) + "/" + id

	body := a.do(t, http.MethodDelete, target, nil, "").Body.String()

	if want := "Delete those videos first"; !strings.Contains(body, want) || !strings.Contains(body, "/images/"+id) {
		t.Errorf("DELETE %s with videos: body = %s, want %q above the list that still shows the image", target, body, want)
	}
	if rec := a.do(t, http.MethodGet, "/images/"+id, nil, ""); rec.Code != http.StatusOK {
		t.Errorf("GET /images/%s after a refused delete = %d, want 200", id, rec.Code)
	}
}

func TestPageClosesVideoStepWithoutSelection(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	a.saved(t, halfTransparentPNG(t))

	body := a.page(t)

	// Step 3 needs a selected image, so neither the indicator nor Next opens it.
	if strings.Contains(body, project.VideoPath(a.projectID)) {
		t.Errorf("GET %s with no selected image links to step 3:\n%s", Path(a.projectID), body)
	}
	// The disabled Next link has no click handler, so clicking it does not
	// navigate to an empty path.
	if strings.Contains(html.UnescapeString(body), "$path = ''") {
		t.Errorf("GET %s with no selected image: the disabled Next link still navigates", Path(a.projectID))
	}
}

func TestSelectOpensVideoStep(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	id := a.saved(t, halfTransparentPNG(t))

	body := a.do(t, http.MethodPost, Path(a.projectID)+"/"+id+"/select", nil, "").Body.String()

	for _, want := range []string{`id="project-steps"`, `id="project-step-nav"`, `href="` + project.VideoPath(a.projectID) + `"`, `label="Image" state="current"`} {
		if !strings.Contains(body, want) {
			t.Errorf("POST %s/%s/select: body is missing %q", Path(a.projectID), id, want)
		}
	}
}

func TestDeleteSelectedImageClosesVideoStep(t *testing.T) {
	t.Parallel()
	a := newApp(t, fakeRembg(t))
	id := a.saved(t, halfTransparentPNG(t))
	a.do(t, http.MethodPost, Path(a.projectID)+"/"+id+"/select", nil, "")

	body := a.do(t, http.MethodDelete, Path(a.projectID)+"/"+id, nil, "").Body.String()

	if !strings.Contains(body, `id="project-step-nav"`) || strings.Contains(body, project.VideoPath(a.projectID)) {
		t.Errorf("DELETE %s/%s of the selected image should show the steps without a link to step 3:\n%s", Path(a.projectID), id, body)
	}
}
