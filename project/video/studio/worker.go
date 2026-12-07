package studio

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/runpod"
)

// Worker collects the videos Runpod generates in the background, so the user
// can leave the page, and resumes after a restart from the jobs in the
// database (S3.7). It also removes the images uploaded for Runpod once their jobs
// have finished.
type Worker struct {
	videos   Store
	runpod   runpod.Client
	uploader Uploader
	// ffmpeg is the ffmpeg command, which takes the sound out of a video.
	ffmpeg string
	logger *slog.Logger
}

// NewWorker returns a Worker that polls Runpod through client for the videos
// in db, takes their sound out with the ffmpeg command, and removes the
// images uploader uploaded.
func NewWorker(db *sqlx.DB, logger *slog.Logger, client runpod.Client, uploader Uploader, ffmpeg string) Worker {
	return Worker{videos: NewStore(db, logger), runpod: client, uploader: uploader, ffmpeg: ffmpeg, logger: logger}
}

// Run polls every interval until ctx is canceled.
func (w Worker) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		w.Poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Poll checks each running video's job once, storing Runpod's answer and a
// finished video, then removes the uploaded images Runpod no longer needs.
func (w Worker) Poll(ctx context.Context) {
	jobs, err := w.videos.running(ctx)
	if err != nil {
		return
	}
	for _, j := range jobs {
		w.check(ctx, j)
	}
	w.removeRead(ctx)
}

// removeRead removes from the bucket each uploaded image Runpod no longer
// needs. A failed removal is logged and retried on the next poll.
func (w Worker) removeRead(ctx context.Context) {
	keys, err := w.videos.readKeys(ctx)
	if err != nil {
		return
	}
	for _, key := range keys {
		if err := w.uploader.Remove(ctx, key); err != nil {
			w.logger.WarnContext(ctx, "remove uploaded image", "key", key, "err", err)
			continue
		}
		w.videos.removed(ctx, key)
	}
}

// check polls one job, storing a finished video without its sound. A
// failure to reach Runpod or to download is logged and retried on the next
// poll.
func (w Worker) check(ctx context.Context, j job) {
	got, err := w.runpod.Status(ctx, j.Model, j.JobID)
	var status runpod.StatusError
	if errors.As(err, &status) && status.Code == http.StatusNotFound {
		w.videos.fail(ctx, j.VideoID, runpod.Job{})
		return
	}
	if err != nil {
		w.logger.WarnContext(ctx, "poll video", "video", j.VideoID, "err", err)
		return
	}
	switch got.Status {
	case "COMPLETED":
	case "FAILED", "CANCELLED", "TIMED_OUT":
		w.videos.fail(ctx, j.VideoID, got)
		return
	default:
		w.videos.answered(ctx, j.VideoID, got)
		return
	}
	data, err := w.runpod.Download(ctx, got.Output.Result)
	if err != nil {
		w.logger.WarnContext(ctx, "download video", "video", j.VideoID, "err", err)
		return
	}
	// A paid video is kept even when its sound cannot be taken out.
	if silent, err := silence(ctx, w.ffmpeg, data); err != nil {
		w.logger.WarnContext(ctx, "silence video; stored with its sound", "video", j.VideoID, "err", err)
	} else {
		data = silent
	}
	w.videos.complete(ctx, j.VideoID, got, data)
}
