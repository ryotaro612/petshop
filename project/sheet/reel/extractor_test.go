package reel

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractorCutsOutFrames(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := f.store.Request(t.Context(), videoID); err != nil {
		t.Fatal(err)
	}

	f.extractor(f.tools).Poll(t.Context())

	got, err := f.store.Progress(t.Context(), videoID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Done() || got.FrameCount != frameCount || got.FramesPerSecond != 24 || got.Width != 8 || got.Height != 6 || got.Failed {
		t.Errorf("Progress after Poll = %+v, want %d frames of 8x6 at 24 fps, all cut out", got, frameCount)
	}
	frame, err := f.store.Frame(t.Context(), videoID, frameCount-1)
	if err != nil || !bytes.Equal(frame, character(t, image.Rect(2, 1, 5, 4))) {
		t.Errorf("Frame(%d) = %d bytes, %v; want the frame rembg wrote", frameCount-1, len(frame), err)
	}
}

func TestExtractorLeavesUnrequestedVideos(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	f.extractor(f.tools).Poll(t.Context())

	// Only opening step 4 with the video selected asks for its frames.
	if got, _ := f.store.Progress(t.Context(), videoID); got.Requested || got.FrameCount != 0 {
		t.Errorf("Progress of a video nobody asked for = %+v, want nothing done", got)
	}
}

func TestExtractorDoesNotRepeatFinishedVideos(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := f.store.Request(t.Context(), videoID); err != nil {
		t.Fatal(err)
	}
	sut := f.extractor(f.tools)
	sut.Poll(t.Context())

	sut.Poll(t.Context())

	runs, err := os.ReadFile(f.runs)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(runs), "run"); n != 1 {
		t.Errorf("rembg ran %d times over two polls of a finished video, want 1", n)
	}
}

func TestExtractorRecordsFailure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		broke func(*Tools, string)
	}{
		{name: "rembg fails", broke: func(tools *Tools, cmd string) { tools.Rembg = cmd }},
		{name: "ffmpeg fails", broke: func(tools *Tools, cmd string) { tools.FFmpeg = cmd }},
		{name: "ffprobe fails", broke: func(tools *Tools, cmd string) { tools.FFprobe = cmd }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			if err := f.store.Request(t.Context(), videoID); err != nil {
				t.Fatal(err)
			}
			tools := f.tools
			tt.broke(&tools, failing(t))

			f.extractor(tools).Poll(t.Context())

			got, _ := f.store.Progress(t.Context(), videoID)
			if got.Done() || !got.Failed {
				t.Errorf("Progress when %s = %+v, want it marked as failed", tt.name, got)
			}
		})
	}
}

func TestExtractorRetries(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := f.store.Request(t.Context(), videoID); err != nil {
		t.Fatal(err)
	}
	broken := f.tools
	broken.Rembg = failing(t)
	f.extractor(broken).Poll(t.Context())
	if err := f.store.Retry(t.Context(), videoID); err != nil {
		t.Fatal(err)
	}

	f.extractor(f.tools).Poll(t.Context())

	if got, _ := f.store.Progress(t.Context(), videoID); !got.Done() || got.Failed {
		t.Errorf("Progress after Retry and a working rembg = %+v, want all frames cut out and no failure", got)
	}
}

func TestExtractorWaitsForHalfWrittenFrames(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := f.store.Request(t.Context(), videoID); err != nil {
		t.Fatal(err)
	}
	// rembg writes the start of frame 1 and all of frame 2, pauses past the
	// extractor's next look at the folder, then writes every frame in full.
	tools := f.tools
	slow := filepath.Join(t.TempDir(), "rembg")
	script := "#!/bin/bash\nhead -c 20 \"$3/00001.png\" > \"$4/00001.png\"; cp \"$3/00002.png\" \"$4/\"; cp \"$3/00003.png\" \"$4/\"; sleep 2.5; cp \"$3\"/*.png \"$4\"/\n"
	if err := os.WriteFile(slow, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	tools.Rembg = slow

	f.extractor(tools).Poll(t.Context())

	if got, _ := f.store.Progress(t.Context(), videoID); !got.Done() || got.Failed {
		t.Errorf("Progress after rembg wrote a frame in two steps = %+v, want every frame cut out and no failure", got)
	}
}
