package video

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db/dbtest"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/video/studio"
	"github.com/ryotaro612/petshop/project/video/videotest"
)

// app is step 3's routes on a new database, as the app registers them, with
// a project to work on, a fake Runpod and a fake R2.
type app struct {
	sut       http.Handler
	db        *sqlx.DB
	projectID string
	runpod    *videotest.Runpod
	uploader  videotest.Uploader
	worker    studio.Worker
}

func newApp(t *testing.T) app {
	t.Helper()
	db := dbtest.Open(t)
	logger := slog.New(slog.DiscardHandler)
	projects := project.NewStore(db, logger)
	p, err := projects.Create(t.Context(), "Alice idle")
	if err != nil {
		t.Fatal(err)
	}
	fake := videotest.NewRunpod(t)
	client := fake.Client()
	uploader := videotest.NewUploader("https://r2.example")
	videos := studio.NewStore(db, logger)
	step := New(projects, videos, client, uploader)
	mux := http.NewServeMux()
	mux.Handle("GET /projects/{id}/videos", step.NewPageHandler())
	mux.Handle("POST /projects/{id}/videos", step.NewGenerateHandler())
	mux.Handle("GET /projects/{id}/videos/{video}", step.NewTileHandler())
	mux.Handle("POST /projects/{id}/videos/{video}/select", step.NewSelectHandler())
	mux.Handle("DELETE /projects/{id}/videos/{video}", step.NewDeleteHandler())
	mux.Handle("GET /videos/{video}", NewVideoHandler(videos))
	return app{sut: mux, db: db, projectID: p.ProjectID, runpod: fake, uploader: uploader, worker: studio.NewWorker(db, logger, client, uploader, videotest.FFmpeg(t, videotest.MP4))}
}

// selectImage saves data as an image of the project and selects it, as step
// 2 does, and returns its id.
func (a app) selectImage(t *testing.T, data []byte) string {
	t.Helper()
	const id = "0193a7c0-0000-7000-8000-0000000000a1"
	if _, err := a.db.Exec("INSERT INTO images (image_id, project_id, name, data) VALUES (?, ?, 'alice.png', ?)", id, a.projectID, data); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("INSERT INTO selected_images (project_id, image_id) VALUES (?, ?)", a.projectID, id); err != nil {
		t.Fatal(err)
	}
	return id
}

// do sends one request and returns the recorder.
func (a app) do(t *testing.T, method, target string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, body).WithContext(t.Context())
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	a.sut.ServeHTTP(rec, req)
	return rec
}

// generate posts the form with fields and returns the response.
func (a app) generate(t *testing.T, fields url.Values) string {
	t.Helper()
	return a.do(t, http.MethodPost, Path(a.projectID), strings.NewReader(fields.Encode()), "application/x-www-form-urlencoded").Body.String()
}

// form is a valid form: a prompt at 720p with a random seed.
func form() url.Values {
	return url.Values{"prompt": {"She waves"}, "negative_prompt": {"blur"}, "resolution": {"720p"}, "seed": {""}}
}

// generated generates a video from a selected image and returns its id.
func (a app) generated(t *testing.T) string {
	t.Helper()
	a.selectImage(t, videotest.PNG)
	return videoID(t, a.generate(t, form()))
}

// videoID is the id of the first video a response lists.
func videoID(t *testing.T, body string) string {
	t.Helper()
	m := regexp.MustCompile(`id="video-([0-9a-f-]{36})"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("the response lists no video:\n%s", body)
	}
	return m[1]
}

// tile returns the video's tile as the page polls it.
func (a app) tile(t *testing.T, id string) string {
	t.Helper()
	return a.do(t, http.MethodGet, Path(a.projectID)+"/"+id, nil, "").Body.String()
}

// page returns step 3's page.
func (a app) page(t *testing.T) string {
	t.Helper()
	return a.do(t, http.MethodGet, Path(a.projectID), nil, "").Body.String()
}

func TestPage(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	imageID := a.selectImage(t, videotest.PNG)

	body := a.page(t)

	for _, want := range []string{"Alice idle", `label="Video" state="current"`, `src="/images/` + imageID + `"`, "No videos yet."} {
		if !strings.Contains(body, want) {
			t.Errorf("GET %s: body is missing %q", Path(a.projectID), want)
		}
	}
}

func TestPageWithoutImage(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	body := a.page(t)

	if !strings.Contains(body, "Select an image in step 2") || !strings.Contains(body, `kind="primary" disabled`) {
		t.Errorf("GET %s without a selected image: want the hint and Generate disabled:\n%s", Path(a.projectID), body)
	}
}

func TestPageNotFound(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	target := Path("0193a7c0-0000-7000-8000-000000000000")

	rec := a.do(t, http.MethodGet, target, nil, "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("GET %s = %d, want 404", target, rec.Code)
	}
}

func TestTileOfRunningVideoPolls(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id := a.generated(t)

	body := a.tile(t, id)

	if !strings.Contains(body, "data-on-interval") {
		t.Errorf("GET %s/%s while running: the tile does not poll:\n%s", Path(a.projectID), id, body)
	}
}

func TestSelect(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id := a.generated(t)
	a.runpod.Complete(0.3)
	a.worker.Poll(t.Context())

	body := a.do(t, http.MethodPost, Path(a.projectID)+"/"+id+"/select", nil, "").Body.String()

	if want := "Selected for the sprite sheet"; !strings.Contains(body, want) {
		t.Errorf("POST %s/%s/select: body is missing %q", Path(a.projectID), id, want)
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id := a.generated(t)
	a.runpod.Complete(0.3)
	a.worker.Poll(t.Context())

	body := a.do(t, http.MethodDelete, Path(a.projectID)+"/"+id, nil, "").Body.String()

	if !strings.Contains(body, "No videos yet.") {
		t.Errorf("DELETE %s/%s: the list still shows videos:\n%s", Path(a.projectID), id, body)
	}
	if rec := a.do(t, http.MethodGet, "/videos/"+id, nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET /videos/%s after deleting it = %d, want 404", id, rec.Code)
	}
}

func TestTileShowsSourceImageInItsTab(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	imageID := a.selectImage(t, videotest.PNG)

	body := a.generate(t, form())

	id := videoID(t, body)
	panel := regexp.MustCompile(`(?s)<div id="video-` + id + `-panel-image"[^>]*hidden[^>]*>.*?</div>`).FindString(body)
	if !strings.Contains(panel, `src="/images/`+imageID+`"`) {
		t.Errorf("POST %s: the tile's Image tab does not show the source image %s:\n%s", Path(a.projectID), imageID, body)
	}
}

func TestTilePollKeepsTabs(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id := a.generated(t)

	body := a.tile(t, id)

	// The poll replaces the media and actions, not the tabs, so the
	// tab the user chose stays chosen while the video is generated.
	for _, want := range []string{`id="video-` + id + `-media"`, `id="video-` + id + `-actions"`} {
		if !strings.Contains(body, want) {
			t.Errorf("GET %s/%s: body is missing %q", Path(a.projectID), id, want)
		}
	}
	if strings.Contains(body, "<cds-tabs") {
		t.Errorf("GET %s/%s replaces the tabs, which resets the chosen tab:\n%s", Path(a.projectID), id, body)
	}
}

func TestTilePromptTab(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		negative string
		want     []string
		absent   []string
	}{
		{name: "with a negative prompt", negative: "blur",
			want: []string{">Copy prompt</cds-copy-button>", ">Copy negative prompt</cds-copy-button>", `data-text="blur"`}},
		{name: "without one", negative: "",
			want: []string{">Copy prompt</cds-copy-button>"}, absent: []string{"Negative prompt</p>"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			a.selectImage(t, videotest.PNG)
			fields := form()
			fields.Set("negative_prompt", tt.negative)

			body := a.generate(t, fields)

			for _, want := range tt.want {
				if !strings.Contains(body, want) {
					t.Errorf("POST %s %s: body is missing %q", Path(a.projectID), tt.name, want)
				}
			}
			for _, absent := range tt.absent {
				if strings.Contains(body, absent) {
					t.Errorf("POST %s %s: body has %q", Path(a.projectID), tt.name, absent)
				}
			}
		})
	}
}

func TestTilePropertiesTab(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.selectImage(t, videotest.PNG)

	body := a.generate(t, form())

	id := videoID(t, body)
	panel := regexp.MustCompile(`(?s)<div id="video-` + id + `-panel-properties".*?</dl>`).FindString(body)
	for _, want := range []string{"WAN 2.5", "3 s", "720p", ">Seed<"} {
		if !strings.Contains(panel, want) {
			t.Errorf("POST %s: the Properties tab is missing %q:\n%s", Path(a.projectID), want, panel)
		}
	}
	// The cost is left out of the tile.
	if strings.Contains(panel, "$") || strings.Contains(panel, "Cost") {
		t.Errorf("POST %s: the Properties tab shows a cost:\n%s", Path(a.projectID), panel)
	}
}
func TestSelectUnknownVideo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id := a.generated(t)
	a.runpod.Complete(0.3)
	a.worker.Poll(t.Context())
	a.do(t, http.MethodPost, Path(a.projectID)+"/"+id+"/select", nil, "")
	target := Path(a.projectID) + "/0193a7c0-0000-7000-8000-000000000000/select"

	body := a.do(t, http.MethodPost, target, nil, "").Body.String()

	if want := "Could not change the videos."; !strings.Contains(body, want) {
		t.Errorf("POST %s: body = %s, want %q", target, body, want)
	}
	if page := a.page(t); !strings.Contains(page, "Selected for the sprite sheet") {
		t.Errorf("POST %s cleared the selection of %s", target, id)
	}
}

func TestSelectMovesSelection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	first := a.generated(t)
	second := videoID(t, a.generate(t, form()))
	a.runpod.Complete(0.3)
	a.worker.Poll(t.Context())
	a.do(t, http.MethodPost, Path(a.projectID)+"/"+first+"/select", nil, "")

	body := a.do(t, http.MethodPost, Path(a.projectID)+"/"+second+"/select", nil, "").Body.String()

	if n := strings.Count(body, "Selected for the sprite sheet"); n != 1 {
		t.Errorf("POST %s/%s/select after selecting %s shows %d selected videos, want 1", Path(a.projectID), second, first, n)
	}
}

func TestTilePanelsTakeFocus(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.selectImage(t, videotest.PNG)

	body := a.generate(t, form())

	// Each of the four panels can be reached with the keyboard.
	if n := strings.Count(body, `role="tabpanel" tabindex="0"`); n != 4 {
		t.Errorf("POST %s: %d tab panels take keyboard focus, want 4", Path(a.projectID), n)
	}
}

func TestTileOfFinishedVideo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id := a.generated(t)
	a.runpod.Complete(0.3)

	a.worker.Poll(t.Context())

	rec := a.do(t, http.MethodGet, "/videos/"+id, nil, "")
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), videotest.MP4) || rec.Header().Get("Content-Type") != "video/mp4" {
		t.Errorf("GET /videos/%s after the job completed = %d %q with %d bytes, want 200 video/mp4 with Runpod's video", id, rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
	}
	if tile := a.tile(t, id); !strings.Contains(tile, "<video") || strings.Contains(tile, "data-on-interval") {
		t.Errorf("the finished video's tile should show the video and stop polling:\n%s", tile)
	}
}

func TestTileShowsProgress(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id := a.generated(t)
	a.runpod.Answer(`{"status": "IN_PROGRESS"}`)

	a.worker.Poll(t.Context())

	if tile := a.tile(t, id); !strings.Contains(tile, "Generating…") {
		t.Errorf("the tile of a job in progress should say Generating…:\n%s", tile)
	}
}

func TestTileShowsFailure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status string
		want   string
	}{
		{name: "failed job", status: `{"status": "FAILED", "error": "Invalid image URL"}`, want: "Invalid image URL"},
		{name: "timed out job", status: `{"status": "TIMED_OUT"}`, want: "TIMED_OUT"},
		// Runpod forgets a finished job after 30 minutes.
		{name: "job Runpod no longer keeps", status: "", want: "30 minutes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			id := a.generated(t)
			a.runpod.Answer(tt.status)

			a.worker.Poll(t.Context())

			if tile := a.tile(t, id); !strings.Contains(tile, tt.want) || strings.Contains(tile, "data-on-interval") {
				t.Errorf("after a %s, the tile should show %q and stop polling:\n%s", tt.name, tt.want, tile)
			}
		})
	}
}

func TestTileKeepsFailure(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.generated(t)
	a.runpod.Answer(`{"status": "FAILED", "error": "Invalid image URL"}`)
	a.worker.Poll(t.Context())
	// Runpod would now answer 404; a finished video is not polled again.
	a.runpod.Answer("")

	a.worker.Poll(t.Context())

	if page := a.page(t); !strings.Contains(page, "Invalid image URL") {
		t.Errorf("a failed video's message changed after another poll:\n%s", page)
	}
}

func TestSelectOpensSheetStep(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	id := a.generated(t)
	a.runpod.Complete(0.3)
	a.worker.Poll(t.Context())
	before := a.page(t)

	body := a.do(t, http.MethodPost, Path(a.projectID)+"/"+id+"/select", nil, "").Body.String()

	// Step 4 needs a selected video, so its links appear only with one.
	if strings.Contains(before, project.SheetPath(a.projectID)) {
		t.Errorf("GET %s with no selected video links to step 4", Path(a.projectID))
	}
	for _, want := range []string{`id="project-step-nav"`, `href="` + project.SheetPath(a.projectID) + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("POST %s/%s/select: body is missing %q", Path(a.projectID), id, want)
		}
	}
}
