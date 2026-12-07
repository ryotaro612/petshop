package sheet

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db/dbtest"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/sheet/reel"
)

// videoID is the video the app's project selects.
const videoID = "0193a7c0-0000-7000-8000-0000000000b1"

// app is step 4's routes on a new database, as the app registers them, with
// a project to work on.
type app struct {
	sut       http.Handler
	db        *sqlx.DB
	projectID string
	// frameDir is the folder the frames' files are kept in.
	frameDir string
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
	frameDir := t.TempDir()
	frames := reel.NewStore(db, logger, frameDir)
	step := New(projects, frames)
	mux := http.NewServeMux()
	mux.Handle("GET /projects/{id}/sheet", step.NewPageHandler())
	mux.Handle("GET /projects/{id}/sheet/progress", step.NewProgressHandler())
	mux.Handle("POST /projects/{id}/sheet/retry", step.NewRetryHandler())
	mux.Handle("GET /projects/{id}/sheet/layout", step.NewLayoutHandler())
	mux.Handle("GET /projects/{id}/sheet.png", step.NewDownloadHandler())
	mux.Handle("GET /frames/{video}/{index}", NewFrameHandler(frames))
	return app{sut: mux, db: db, projectID: p.ProjectID, frameDir: frameDir}
}

// exec runs each query, with the project's id as $1 where it is used.
func (a app) exec(t *testing.T, queries ...string) {
	t.Helper()
	for _, q := range queries {
		args := []any{}
		if strings.Contains(q, "$1") {
			args = append(args, a.projectID)
		}
		if _, err := a.db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// selectVideo gives the project a finished, selected video, as steps 2 and
// 3 do.
func (a app) selectVideo(t *testing.T) {
	t.Helper()
	const imageID = "0193a7c0-0000-7000-8000-0000000000a1"
	a.exec(t,
		"INSERT INTO images (image_id, project_id, name, data) VALUES ('"+imageID+"', $1, 'alice.png', x'00')",
		"INSERT INTO video_jobs (video_job_id, project_id, image_id, model) VALUES ('"+videoID+"', $1, '"+imageID+"', 'wan-2-5')",
		"INSERT INTO finished_video_jobs (video_job_id, succeeded) VALUES ('"+videoID+"', 1)",
		"INSERT INTO videos (video_id, data) VALUES ('"+videoID+"', x'00')",
		"INSERT INTO selected_videos (project_id, video_id) VALUES ($1, '"+videoID+"')",
	)
}

// frame is an 8x6 PNG, transparent but for a red pixel at (3, 2).
func frame(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 6))
	img.Set(3, 2, color.NRGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// cutOut puts the selected video's four frames in the cache and records
// them, as the Extractor does.
func (a app) cutOut(t *testing.T) {
	t.Helper()
	a.selectVideo(t)
	a.exec(t,
		"INSERT INTO frame_extractions (video_id) VALUES ('"+videoID+"')",
		"INSERT INTO frame_sets (video_id, frames_per_second, width, height) VALUES ('"+videoID+"', 24, 8, 6)",
	)
	dir := filepath.Join(a.frameDir, videoID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%05d.png", i+1)), frame(t), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := a.db.Exec("INSERT INTO video_frames VALUES (?, ?, 3, 2, 4, 3)", videoID, i); err != nil {
			t.Fatal(err)
		}
	}
}

// do sends one request and returns the recorder.
func (a app) do(t *testing.T, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	a.sut.ServeHTTP(rec, httptest.NewRequest(method, target, nil).WithContext(t.Context()))
	return rec
}

func TestPageWithoutVideo(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	body := a.do(t, http.MethodGet, Path(a.projectID)).Body.String()

	for _, want := range []string{"Alice idle", `label="Sprite sheet" state="current"`, "Select a video in step 3"} {
		if !strings.Contains(body, want) {
			t.Errorf("GET %s without a selected video: body is missing %q", Path(a.projectID), want)
		}
	}
}

func TestPageStartsCuttingOut(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.selectVideo(t)

	body := a.do(t, http.MethodGet, Path(a.projectID)).Body.String()

	// Opening the step asks for the selected video's frames (S4.2), and the
	// page asks for progress while they are cut out.
	var requested bool
	if err := a.db.Get(&requested, "SELECT EXISTS (SELECT 1 FROM frame_extractions WHERE video_id = ?)", videoID); err != nil {
		t.Fatal(err)
	}
	if !requested {
		t.Errorf("GET %s did not ask for the selected video's frames", Path(a.projectID))
	}
	for _, want := range []string{"Extracting the frames from the video", "data-on-interval", Path(a.projectID) + "/progress"} {
		if !strings.Contains(body, want) {
			t.Errorf("GET %s with a selected video: body is missing %q", Path(a.projectID), want)
		}
	}
}

func TestProgress(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.selectVideo(t)
	a.exec(t, "INSERT INTO frame_extractions (video_id) VALUES ('"+videoID+"')")
	target := Path(a.projectID) + "/progress"

	body := a.do(t, http.MethodGet, target).Body.String()

	if want := "Extracting the frames from the video"; !strings.Contains(body, want) || !strings.Contains(body, "data-on-interval") {
		t.Errorf("GET %s while the frames are cut out: body = %s, want %q and another poll", target, body, want)
	}
}

func TestProgressWhenDone(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cutOut(t)
	target := Path(a.projectID) + "/progress"

	body := a.do(t, http.MethodGet, target).Body.String()

	// The editor replaces the progress: a slider over all frames, the loop's
	// rate starting at the video's, the sheet of the whole range, and no
	// more polling for progress.
	for _, want := range []string{`max="4"`, ` value="4"`, `label-text="Frames per second"`, `_fps: 24`, "2 columns × 2 rows", Path(a.projectID) + ".png?first=1&amp;last=4"} {
		if !strings.Contains(body, want) {
			t.Errorf("GET %s with every frame cut out: body is missing %q", target, want)
		}
	}
	if strings.Contains(body, "/progress") {
		t.Errorf("GET %s with every frame cut out still polls for progress", target)
	}
}

func TestFailureAndRetry(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.selectVideo(t)
	a.exec(t,
		"INSERT INTO frame_extractions (video_id) VALUES ('"+videoID+"')",
		"INSERT INTO failed_frame_extractions (video_id) VALUES ('"+videoID+"')",
	)
	failed := a.do(t, http.MethodGet, Path(a.projectID)).Body.String()
	target := Path(a.projectID) + "/retry"

	body := a.do(t, http.MethodPost, target).Body.String()

	if !strings.Contains(failed, "flat chroma key color") || !strings.Contains(failed, "Try again") {
		t.Errorf("GET %s after a failure should show why and offer Try again:\n%s", Path(a.projectID), failed)
	}
	if want := "Extracting the frames from the video"; !strings.Contains(body, want) {
		t.Errorf("POST %s: body = %s, want the extraction running again, %q", target, body, want)
	}
}

func TestLayout(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cutOut(t)
	// Datastar sends the signals of a GET in the datastar query value.
	target := Path(a.projectID) + `/layout?datastar=%7B%22first%22%3A2%2C%22last%22%3A3%7D`

	body := a.do(t, http.MethodGet, target).Body.String()

	for _, want := range []string{`id="sheet-layout"`, "2 (2 to 3)", "8 × 6 px", "2 columns × 1 rows", "16 × 6 px"} {
		if !strings.Contains(body, want) {
			t.Errorf("GET %s: body is missing %q:\n%s", target, want, body)
		}
	}
}

func TestLayoutPingPong(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cutOut(t)
	// {"first":1,"last":4,"pingPong":true}
	target := Path(a.projectID) + `/layout?datastar=%7B%22first%22%3A1%2C%22last%22%3A4%2C%22pingPong%22%3Atrue%7D`

	body := a.do(t, http.MethodGet, target).Body.String()

	for _, want := range []string{"6 (1 to 4, ping-pong)", "3 columns × 2 rows", "24 × 12 px"} {
		if !strings.Contains(body, want) {
			t.Errorf("GET %s: body is missing %q:\n%s", target, want, body)
		}
	}
}

func TestDownloadPingPong(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cutOut(t)
	target := Path(a.projectID) + ".png?first=1&last=4&pingPong=true"

	rec := a.do(t, http.MethodGet, target)

	sheet, err := png.Decode(rec.Body)
	if err != nil {
		t.Fatalf("GET %s = %d, not a PNG: %v", target, rec.Code, err)
	}
	// Frames 1 to 4 and then 3 and 2: six 8x6 cells in three columns.
	if got := sheet.Bounds().Size(); got != image.Pt(24, 12) {
		t.Errorf("GET %s is %v, want 24x12", target, got)
	}
}

func TestDownload(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cutOut(t)
	target := Path(a.projectID) + ".png?first=2&last=3"

	rec := a.do(t, http.MethodGet, target)

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || !strings.Contains(rec.Header().Get("Content-Disposition"), "Alice%20idle.png") {
		t.Fatalf("GET %s = %d %q %q, want 200 image/png as Alice idle.png", target, rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Content-Disposition"))
	}
	sheet, err := png.Decode(rec.Body)
	if err != nil {
		t.Fatalf("GET %s is not a PNG: %v", target, err)
	}
	// Each cell is the red pixel with a margin of 4, within the 8x6 frame:
	// 8x6, and two of them side by side.
	if got := sheet.Bounds().Size(); got != image.Pt(16, 6) {
		t.Errorf("GET %s is %v, want 16x6", target, got)
	}
}

func TestDownloadOutOfRange(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cutOut(t)
	tests := []struct {
		name  string
		query string
	}{
		{name: "past the last frame", query: "first=1&last=5"},
		{name: "last before first", query: "first=3&last=2"},
		{name: "not numbers", query: "first=a&last=b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			target := Path(a.projectID) + ".png?" + tt.query

			rec := a.do(t, http.MethodGet, target)

			if rec.Code != http.StatusNotFound {
				t.Errorf("GET %s = %d, want 404", target, rec.Code)
			}
		})
	}
}

func TestFrameURLsChangeWhenFramesAreMadeAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cutOut(t)
	first := a.do(t, http.MethodGet, Path(a.projectID)).Body.String()
	// The frames are made again later, as after the cache was cleared.
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(a.frameDir, videoID), later, later); err != nil {
		t.Fatal(err)
	}

	second := a.do(t, http.MethodGet, Path(a.projectID)).Body.String()

	url := regexp.MustCompile(`/frames/` + videoID + `/0\?v=\d+`)
	if got, was := url.FindString(second), url.FindString(first); got == "" || got == was {
		t.Errorf("GET %s after the frames were made again links frame 0 as %q, before as %q; want a new URL, since the browser keeps the old one's image", Path(a.projectID), got, was)
	}
}

func TestFrame(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cutOut(t)
	target := "/frames/" + videoID + "/3"

	rec := a.do(t, http.MethodGet, target)

	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), frame(t)) || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Errorf("GET %s = %d with %d bytes, Cache-Control %q; want 200 with the frame, kept by the browser", target, rec.Code, rec.Body.Len(), rec.Header().Get("Cache-Control"))
	}
}

func TestFrameNotFound(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.cutOut(t)
	target := "/frames/" + videoID + "/4"

	rec := a.do(t, http.MethodGet, target)

	if rec.Code != http.StatusNotFound {
		t.Errorf("GET %s = %d, want 404", target, rec.Code)
	}
}
