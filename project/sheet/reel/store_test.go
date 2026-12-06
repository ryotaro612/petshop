package reel

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db/dbtest"
	"github.com/ryotaro612/petshop/project"
)

// videoID is the selected video every fixture has.
const videoID = "0193a7c0-0000-7000-8000-0000000000b1"

// fixture is step 4's logic on a new database: a project whose selected
// video has frames of 8x6 pixels, and stand-ins for ffmpeg and ffprobe.
type fixture struct {
	store     Store
	db        *sqlx.DB
	projectID string
	// tools are scripts: ffprobe reports 8x6 at 24 fps, and ffmpeg writes
	// the first frame, the red square of character() on a green key, or
	// frameCount copies of the frame keyed out, the square alone.
	tools Tools
	// runs counts ffmpeg's runs that write every frame, one line each.
	runs string
	// dir is the folder the store keeps the frames' files in.
	dir string
}

// frameCount is how many frames the fake ffmpeg writes.
const frameCount = 3

func newFixture(t *testing.T) fixture {
	t.Helper()
	db := dbtest.Open(t)
	logger := slog.New(slog.DiscardHandler)
	p, err := project.NewStore(db, logger).Create(t.Context(), "Alice idle")
	if err != nil {
		t.Fatal(err)
	}
	const imageID = "0193a7c0-0000-7000-8000-0000000000a1"
	for _, q := range []string{
		"INSERT INTO images (image_id, project_id, name, data) VALUES ('" + imageID + "', $1, 'alice.png', x'00')",
		"INSERT INTO video_jobs (video_job_id, project_id, image_id, model) VALUES ('" + videoID + "', $1, '" + imageID + "', 'wan-2-5')",
		"INSERT INTO finished_video_jobs (video_job_id, succeeded) VALUES ('" + videoID + "', 1)",
		"INSERT INTO videos (video_id, data) VALUES ('" + videoID + "', x'00')",
		"INSERT INTO selected_videos (project_id, video_id) VALUES ($1, '" + videoID + "')",
	} {
		args := []any{}
		if bytes.Contains([]byte(q), []byte("$1")) {
			args = append(args, p.ProjectID)
		}
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	runs := filepath.Join(t.TempDir(), "runs")
	tools := Tools{
		FFprobe: script(t, `echo "8,6,24/1"`),
		FFmpeg:  fakeFFmpeg(t, keyed(t, color.NRGBA{0, 255, 0, 255}), runs),
	}
	dir := filepath.Join(t.TempDir(), "cache")
	return fixture{store: NewStore(db, logger, dir), db: db, projectID: p.ProjectID, tools: tools, runs: runs, dir: dir}
}

// script is an executable bash script with body.
func script(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "script")
	if err := os.WriteFile(path, []byte("#!/bin/bash\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// fakeFFmpeg stands in for ffmpeg, whose last argument is its output: asked
// for one file, it writes first, the video's first frame; asked for the
// pattern dir/%05d.png, it writes frameCount cut-out frames and adds a line
// to runs.
func fakeFFmpeg(t *testing.T, first []byte, runs string) string {
	t.Helper()
	dir := t.TempDir()
	source, frame := filepath.Join(dir, "first.png"), filepath.Join(dir, "frame.png")
	if err := os.WriteFile(source, first, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(frame, character(t, image.Rect(2, 1, 5, 4)), 0o600); err != nil {
		t.Fatal(err)
	}
	return script(t, `out="${@: -1}"
if [[ "$out" != *%* ]]; then cp '`+source+`' "$out"; exit; fi
echo run >> '`+runs+`'
for i in $(seq `+strconv.Itoa(frameCount)+`); do cp '`+frame+`' "$(dirname "$out")/$(printf %05d $i).png"; done`)
}

// keyed is an 8x6 PNG of the red square of character() on background.
func keyed(t *testing.T, background color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 6))
	for y := range 6 {
		for x := range 8 {
			img.Set(x, y, background)
		}
	}
	for y := 1; y < 4; y++ {
		for x := 2; x < 5; x++ {
			img.Set(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// extractor returns an Extractor on the fixture's database with tools.
func (f fixture) extractor(tools Tools) Extractor {
	return NewExtractor(f.db, slog.New(slog.DiscardHandler), tools, f.dir)
}

// failing is a command that fails.
func failing(t *testing.T) string {
	t.Helper()
	return script(t, "echo broken >&2; exit 1")
}

// character is an 8x6 transparent PNG with an opaque red rectangle at box.
func character(t *testing.T, box image.Rectangle) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 6))
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			img.Set(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// frames stores cut-out frames of 8x6 pixels for the fixture's video, one
// per box, as an Extractor would.
func (f fixture) frames(t *testing.T, boxes ...image.Rectangle) {
	t.Helper()
	ctx := t.Context()
	if err := f.store.Request(ctx, videoID); err != nil {
		t.Fatal(err)
	}
	frames := filepath.Join(f.dir, videoID)
	if err := os.MkdirAll(frames, 0o700); err != nil {
		t.Fatal(err)
	}
	for i, box := range boxes {
		if err := os.WriteFile(filepath.Join(frames, fmt.Sprintf("%05d.png", i+1)), character(t, box), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.store.record(ctx, videoID, 24, image.Pt(8, 6), boxes); err != nil {
		t.Fatal(err)
	}
}
