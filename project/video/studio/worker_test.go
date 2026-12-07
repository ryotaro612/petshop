package studio

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/ryotaro612/petshop/project/video/videotest"
)

func TestWorkerCollectsVideo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.generated(t)
	f.runpod.Complete(0.3)

	f.worker.Poll(t.Context())

	data, err := f.store.Data(t.Context(), id)
	if err != nil || !bytes.Equal(data, silentMP4) {
		t.Errorf("Data(%s) after the job completed = %d bytes, %v; want Runpod's video without its sound, as ffmpeg wrote it", id, len(data), err)
	}
	if v, _ := f.store.Get(t.Context(), f.projectID, id); !v.Done || v.Running() || v.CostMicroUSD != 300000 {
		t.Errorf("Get(%s) after the job completed = %+v, want done, costing 300000 µUSD", id, v)
	}
}

func TestWorkerKeepsVideoWhenSoundCannotBeRemoved(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.generated(t)
	f.runpod.Complete(0.3)
	sut := NewWorker(f.db, slog.New(slog.DiscardHandler), f.runpod.Client(), f.uploader, "/nonexistent/ffmpeg")

	sut.Poll(t.Context())

	data, err := f.store.Data(t.Context(), id)
	if err != nil || !bytes.Equal(data, videotest.MP4) {
		t.Errorf("Data(%s) after ffmpeg failed = %d bytes, %v; want Runpod's video as it came", id, len(data), err)
	}
}

func TestWorkerRemovesImage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		status  string
		removed bool
	}{
		// A job in progress may not have downloaded its image yet.
		{name: "queued job", status: `{"status": "IN_QUEUE"}`, removed: false},
		{name: "started job", status: `{"status": "IN_PROGRESS"}`, removed: false},
		{name: "failed job", status: `{"status": "FAILED", "error": "Invalid image URL"}`, removed: true},
		{name: "job Runpod no longer keeps", status: "", removed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			key := "videos/" + f.generated(t) + "/source"
			f.runpod.Answer(tt.status)

			f.worker.Poll(t.Context())

			if _, uploaded := f.uploader.Uploaded(key); uploaded == tt.removed {
				t.Errorf("after a poll of a %s, the bucket has %s: %v, want %v", tt.name, key, uploaded, !tt.removed)
			}
		})
	}
}

func TestWorkerRemovesImageOfRefusedRequest(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		age     string
		removed bool
	}{
		// The request may still be on its way to Runpod.
		{name: "just uploaded", age: "-1 minute", removed: false},
		// Its URL has expired, so Runpod can no longer read it.
		{name: "uploaded two hours ago", age: "-2 hours", removed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.runpod.Refuse()
			f.generator.Generate(t.Context(), f.projectID, request)
			var key string
			if err := f.db.Get(&key, "SELECT object_key FROM r2_objects"); err != nil {
				t.Fatal(err)
			}
			if _, err := f.db.Exec("UPDATE r2_objects SET created_at = datetime('now', ?)", tt.age); err != nil {
				t.Fatal(err)
			}

			f.worker.Poll(t.Context())

			if _, uploaded := f.uploader.Uploaded(key); uploaded == tt.removed {
				t.Errorf("after a poll, the image of a request Runpod refused, %s, is in the bucket: %v, want %v", tt.name, uploaded, !tt.removed)
			}
		})
	}
}

func TestWorkerRemovesImageOfCompletedJob(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	key := "videos/" + f.generated(t) + "/source"
	f.runpod.Complete(0.3)

	f.worker.Poll(t.Context())

	if _, uploaded := f.uploader.Uploaded(key); uploaded {
		t.Errorf("after the job completed, the bucket still has %s", key)
	}
}

func TestWorkerRemovesImageOnceItsURLExpired(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	key := "videos/" + f.generated(t) + "/source"
	f.runpod.Answer(`{"status": "IN_QUEUE"}`)
	// Runpod can no longer read it, whatever the job's state.
	if _, err := f.db.Exec("UPDATE r2_objects SET created_at = datetime('now', '-2 hours')"); err != nil {
		t.Fatal(err)
	}

	f.worker.Poll(t.Context())

	if _, uploaded := f.uploader.Uploaded(key); uploaded {
		t.Errorf("two hours after it was uploaded, the bucket still has %s", key)
	}
}
