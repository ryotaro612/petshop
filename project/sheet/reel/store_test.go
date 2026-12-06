package reel

import (
	"bytes"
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
// video has frames of 8x6 pixels, and stand-ins for ffmpeg and rembg.
type fixture struct {
	store     Store
	db        *sqlx.DB
	projectID string
	// tools are scripts: ffprobe reports 8x6 at 24 fps, ffmpeg writes
	// frameCount copies of a frame whose character is the red square of
	// character(), and rembg copies its input folder to its output.
	tools Tools
	// runs counts rembg's runs, one line each.
	runs string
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
	dir := t.TempDir()
	frame := filepath.Join(dir, "frame.png")
	if err := os.WriteFile(frame, character(t, image.Rect(2, 1, 5, 4)), 0o600); err != nil {
		t.Fatal(err)
	}
	runs := filepath.Join(dir, "runs")
	script := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/bash\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	tools := Tools{
		FFprobe: script("ffprobe", `echo "8,6,24/1"`),
		// ffmpeg's last argument is the output pattern, dir/%05d.png.
		FFmpeg: script("ffmpeg", `out=$(dirname "${@: -1}"); for i in $(seq `+strconv.Itoa(frameCount)+`); do cp '`+frame+`' "$out/$(printf %05d $i).png"; done`),
		// rembg p -dc in out
		Rembg: script("rembg", `echo run >> '`+runs+`'; cp "$3"/*.png "$4"/`),
	}
	return fixture{store: NewStore(db, logger), db: db, projectID: p.ProjectID, tools: tools, runs: runs}
}

// extractor returns an Extractor on the fixture's database with tools.
func (f fixture) extractor(tools Tools) Extractor {
	return NewExtractor(f.db, slog.New(slog.DiscardHandler), tools)
}

// failing is a command that fails.
func failing(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "failing")
	if err := os.WriteFile(path, []byte("#!/bin/bash\necho broken >&2; exit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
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
	if err := f.store.describe(ctx, videoID, len(boxes), 24, image.Pt(8, 6)); err != nil {
		t.Fatal(err)
	}
	for i, box := range boxes {
		if err := f.store.add(ctx, videoID, i, character(t, box), box); err != nil {
			t.Fatal(err)
		}
	}
}
