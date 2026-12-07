package studio

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/ryotaro612/petshop/project/video/videotest"
)

func TestGenerate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	err := f.generator.Generate(t.Context(), f.projectID, request)

	if err != nil {
		t.Fatalf("Generate = %v, want no error", err)
	}
	sent := f.runpod.Sent()
	if len(sent) != 1 || sent[0].Prompt != "She waves" || sent[0].Seed != 42 || sent[0].Duration != Duration || sent[0].EnableSafetyChecker {
		t.Fatalf("Generate sent %+v, want one job with the request's prompt and seed, the safety checker off", sent)
	}
	list, _ := f.store.List(t.Context(), f.projectID)
	if len(list.Videos) != 1 || !list.Videos[0].Running() || list.Videos[0].ImageID != f.imageID {
		t.Fatalf("List after Generate = %+v, want one running video of the selected image", list.Videos)
	}
	key := "videos/" + list.Videos[0].VideoID + "/source"
	if uploaded, ok := f.uploader.Uploaded(key); !ok || !bytes.Equal(uploaded, videotest.PNG) || sent[0].Image != "https://r2.example/"+key {
		t.Errorf("Generate sent image %q, want the selected image uploaded at %s", sent[0].Image, key)
	}
}

func TestGenerateKeepsFirstAnswer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	id := f.generated(t)

	var response string
	if err := f.db.Get(&response, "SELECT response FROM wan25_jobs WHERE video_job_id = ?", id); err != nil {
		t.Fatal(err)
	}
	if response != `{"id": "job-1", "status": "IN_QUEUE"}` {
		t.Errorf("after Generate: response = %s, want /run's raw answer", response)
	}
}

func TestGenerateWithoutImage(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if _, err := f.db.Exec("DELETE FROM selected_images"); err != nil {
		t.Fatal(err)
	}

	err := f.generator.Generate(t.Context(), f.projectID, request)

	if !errors.Is(err, ErrNoImage) || len(f.runpod.Sent()) != 0 {
		t.Errorf("Generate without a selected image = %v with %d paid requests, want ErrNoImage and none", err, len(f.runpod.Sent()))
	}
}

func TestGenerateRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.runpod.Refuse()

	err := f.generator.Generate(t.Context(), f.projectID, request)

	if !errors.Is(err, ErrRefused) {
		t.Errorf("Generate refused by Runpod = %v, want ErrRefused", err)
	}
	if list, _ := f.store.List(t.Context(), f.projectID); len(list.Videos) != 0 {
		t.Errorf("Generate refused by Runpod recorded %d videos, want 0", len(list.Videos))
	}
}

func TestGenerateRecordsJobWhenThePageLeaves(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// The browser closes the tab while Runpod accepts the job.
	ctx, leave := context.WithCancel(t.Context())
	f.runpod.OnRun(leave)

	err := f.generator.Generate(ctx, f.projectID, request)

	// The job is billed, so it must be recorded for the worker to collect.
	if err != nil {
		t.Errorf("Generate with a page that left = %v, want the job recorded", err)
	}
	if list, _ := f.store.List(t.Context(), f.projectID); len(list.Videos) != 1 {
		t.Errorf("Generate with a page that left recorded %d videos, want 1", len(list.Videos))
	}
}
