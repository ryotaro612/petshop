package fake_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/ryotaro612/petshop/runpod"
	"github.com/ryotaro612/petshop/runpod/fake"
)

// start starts a fake whose jobs stay queued for queued and in progress for
// running, with a client pointed at it, and returns the video it serves.
func start(t *testing.T, queued, running time.Duration) (runpod.Client, []byte) {
	t.Helper()
	video := filepath.Join(t.TempDir(), "video.mp4")
	data := []byte("\x00\x00\x00\x18ftypmp42")
	if err := os.WriteFile(video, data, 0o600); err != nil {
		t.Fatal(err)
	}
	sut, err := fake.Start(t.Context(), video, queued, running)
	if err != nil {
		t.Fatal(err)
	}
	client := runpod.New("unused", http.DefaultClient)
	client.PublicURL = sut.URL
	return client, data
}

var input = runpod.VideoInput{Prompt: "She waves", Duration: 3, Resolution: "720p", Seed: 1}

// fields decodes a raw answer, to check the fields Runpod sends that the
// app does not read.
func fields(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestQueuedJob(t *testing.T) {
	t.Parallel()
	client, _ := start(t, time.Hour, time.Hour)
	job, err := client.StartVideo(t.Context(), "wan-2-5", input)
	if err != nil {
		t.Fatal(err)
	}

	got, err := client.Status(t.Context(), "wan-2-5", job.ID)

	if err != nil || got.Status != "IN_QUEUE" {
		t.Errorf("Status of a new job = %+v, %v; want IN_QUEUE", got, err)
	}
	// A real id is a UUID with a suffix, as outputs/wan25-*.jsonl recorded.
	if !regexp.MustCompile(`^[0-9a-f-]{36}-e1$`).MatchString(job.ID) {
		t.Errorf("StartVideo id = %q, want a UUID followed by -e1, like Runpod's", job.ID)
	}
}

func TestRunningJob(t *testing.T) {
	t.Parallel()
	client, _ := start(t, 0, time.Hour)
	job, err := client.StartVideo(t.Context(), "wan-2-5", input)
	if err != nil {
		t.Fatal(err)
	}

	got, err := client.Status(t.Context(), "wan-2-5", job.ID)

	if err != nil || got.Status != "IN_PROGRESS" {
		t.Fatalf("Status of a job past its queue time = %+v, %v; want IN_PROGRESS", got, err)
	}
	f := fields(t, got.Raw)
	if f["delayTime"] != float64(0) || !regexp.MustCompile(`^[a-z0-9]{14}$`).MatchString(fmt.Sprint(f["workerId"])) {
		t.Errorf("Status of a running job = %s, want delayTime 0 and a 14-character workerId, as Runpod sends", got.Raw)
	}
}

func TestCompletedJob(t *testing.T) {
	t.Parallel()
	client, data := start(t, 0, 0)
	job, err := client.StartVideo(t.Context(), "wan-2-5", input)
	if err != nil {
		t.Fatal(err)
	}

	got, err := client.Status(t.Context(), "wan-2-5", job.ID)

	if err != nil || got.Status != "COMPLETED" || got.Output.Cost != 0.30 {
		t.Fatalf("Status of a finished job = %+v, %v; want COMPLETED costing the 720p estimate, 0.30", got, err)
	}
	if f := fields(t, got.Raw); f["delayTime"] == nil || f["executionTime"] == nil || f["workerId"] == nil {
		t.Errorf("Status of a finished job = %s, want delayTime, executionTime and workerId, as Runpod sends", got.Raw)
	}
	video, err := client.Download(t.Context(), got.Output.Result)
	if err != nil || !bytes.Equal(video, data) {
		t.Errorf("Download(%s) = %d bytes, %v; want the fake video", got.Output.Result, len(video), err)
	}
}

func TestForgottenJob(t *testing.T) {
	t.Parallel()
	client, _ := start(t, 0, 0)

	_, err := client.Status(t.Context(), "wan-2-5", "d5401530-93f7-4595-8611-f8007a26cd37-e1")

	if status, ok := errors.AsType[runpod.StatusError](err); !ok || status.Code != http.StatusNotFound {
		t.Errorf("Status of a job the fake never accepted = %v, want 404, as after a restart", err)
	}
}

func TestStartWithoutVideo(t *testing.T) {
	t.Parallel()

	_, err := fake.Start(t.Context(), filepath.Join(t.TempDir(), "missing.mp4"), 0, 0)

	if err == nil {
		t.Error("Start with a missing video = nil error, want one, so the app does not start")
	}
}
