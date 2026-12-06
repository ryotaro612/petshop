package reel

import (
	"bytes"
	"image"
	"image/color"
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
		t.Errorf("Frame(%d) = %d bytes, %v; want the frame ffmpeg wrote", frameCount-1, len(frame), err)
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
		t.Errorf("ffmpeg wrote the frames %d times over two polls of a finished video, want 1", n)
	}
}

func TestExtractorRecordsFailure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		broke func(*Tools, string)
	}{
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
	broken.FFmpeg = failing(t)
	f.extractor(broken).Poll(t.Context())
	if err := f.store.Retry(t.Context(), videoID); err != nil {
		t.Fatal(err)
	}

	f.extractor(f.tools).Poll(t.Context())

	if got, _ := f.store.Progress(t.Context(), videoID); !got.Done() || got.Failed {
		t.Errorf("Progress after Retry and a working ffmpeg = %+v, want all frames cut out and no failure", got)
	}
}

func TestExtractorNeedsAChromaKeyBackground(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		background color.NRGBA
	}{
		// A gray key would also remove the character's unsaturated colors.
		{name: "gray", background: color.NRGBA{128, 128, 128, 255}},
		{name: "white", background: color.NRGBA{255, 255, 255, 255}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			if err := f.store.Request(t.Context(), videoID); err != nil {
				t.Fatal(err)
			}
			tools := f.tools
			tools.FFmpeg = fakeFFmpeg(t, keyed(t, tt.background), f.runs)

			f.extractor(tools).Poll(t.Context())

			got, _ := f.store.Progress(t.Context(), videoID)
			if got.Done() || !got.Failed {
				t.Errorf("Progress of a video on a %s background = %+v, want it marked as failed", tt.name, got)
			}
		})
	}
}

func TestRequestMakesFramesAgainOnceTheCacheIsCleared(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := f.store.Request(t.Context(), videoID); err != nil {
		t.Fatal(err)
	}
	sut := f.extractor(f.tools)
	sut.Poll(t.Context())
	// The system clears the cache, here one frame of it.
	if err := os.Remove(filepath.Join(f.dir, videoID, "00002.png")); err != nil {
		t.Fatal(err)
	}

	err := f.store.Request(t.Context(), videoID)

	if got, _ := f.store.Progress(t.Context(), videoID); err != nil || got.Done() || got.Failed {
		t.Fatalf("Progress after Request without the cached frames = %+v, %v; want the frames not done, to be made again", got, err)
	}
	sut.Poll(t.Context())
	frame, err := f.store.Frame(t.Context(), videoID, 1)
	if got, _ := f.store.Progress(t.Context(), videoID); !got.Done() || err != nil || !bytes.Equal(frame, character(t, image.Rect(2, 1, 5, 4))) {
		t.Errorf("after the next Poll, Progress = %+v and Frame(1) = %d bytes, %v; want every frame made again", got, len(frame), err)
	}
}

func TestFrameStaysInsideTheCache(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.frames(t, image.Rect(2, 1, 5, 4))
	// A PNG beside the cache folder, where "../00001.png" would lead.
	if err := os.WriteFile(filepath.Join(filepath.Dir(f.dir), "00001.png"), character(t, image.Rect(0, 0, 1, 1)), 0o600); err != nil {
		t.Fatal(err)
	}

	data, err := f.store.Frame(t.Context(), "..", 0)

	if err == nil {
		t.Errorf(`Frame("..", 0) = %d bytes, want an error for a file outside the cache`, len(data))
	}
}
