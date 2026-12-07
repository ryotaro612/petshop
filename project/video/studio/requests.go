package studio

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/runpod"
)

// Model is the video model step 3 uses, WAN 2.5, the only one the app offers.
var Model, _ = runpod.ModelBySlug("wan-2-5")

// Duration is every video's length in seconds: the shortest WAN 2.5 makes,
// since clips are trimmed afterwards.
const Duration = 3

// MaxSeed bounds the seeds the app sends, to stay within a 32-bit integer,
// which every model takes.
const MaxSeed = 1<<31 - 1

// Request is what the user asked WAN 2.5 for; Generate fills it in, and
// wan25_jobs keeps it.
type Request struct {
	Prompt         string `db:"prompt"`
	NegativePrompt string `db:"negative_prompt"`
	Resolution     string `db:"resolution"`
	Duration       int    `db:"duration"`
	Seed           int64  `db:"seed"`
}

// recordTimeout bounds sending a request to Runpod and recording it, once
// they no longer follow the page's request.
const recordTimeout = 30 * time.Second

// Generator sends video requests to Runpod.
type Generator struct {
	videos   Store
	runpod   runpod.Client
	uploader Uploader
}

// NewGenerator returns a Generator that records requests in videos, sends
// them through client, and uploads each source image for Runpod through uploader.
func NewGenerator(videos Store, client runpod.Client, uploader Uploader) Generator {
	return Generator{videos: videos, runpod: client, uploader: uploader}
}

// The reasons Generate sends or records nothing.
var (
	// ErrNoImage means step 2 has no selected image to generate from.
	ErrNoImage = errors.New("no selected image")
	// ErrUpload means the image could not be put where Runpod reads it.
	ErrUpload = errors.New("upload image")
	// ErrRefused means Runpod did not accept the request.
	ErrRefused = errors.New("request refused")
	// ErrUnrecorded means Runpod accepted the request, which is billed, but
	// the app could not record it.
	ErrUnrecorded = errors.New("request not recorded")
)

// Generate sends one paid request for a video of the image the project
// selected in step 2, and records it so the Worker collects the video. It
// uploads the image for Runpod first, recording the file before it is put, so it
// is removed even if the request then fails.
func (g Generator) Generate(ctx context.Context, projectID string, req Request) error {
	img, err := g.videos.SelectedImage(ctx, projectID)
	if errors.Is(err, ErrNotFound) {
		return ErrNoImage
	}
	if err != nil {
		return err
	}
	id := newID()
	key := "videos/" + id + "/source"
	if err := g.videos.uploading(ctx, key, id); err != nil {
		return err
	}
	url, err := g.uploader.Upload(ctx, key, http.DetectContentType(img.Data), img.Data, UploadTTL)
	if err != nil {
		g.videos.logged(ctx, "upload image", err)
		return fmt.Errorf("%w: %w", ErrUpload, err)
	}
	// From here the request is billed, so it no longer follows the page's
	// request: a closed tab or a reload must not cancel recording the job.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	job, err := g.runpod.StartVideo(ctx, Model.Slug, runpod.VideoInput{
		Prompt: req.Prompt, NegativePrompt: req.NegativePrompt, Image: url,
		Duration: req.Duration, Resolution: req.Resolution, Seed: req.Seed,
	})
	if err != nil {
		g.videos.logged(ctx, "start video", err)
		return fmt.Errorf("%w: %w", ErrRefused, err)
	}
	if err := g.videos.add(ctx, projectID, id, img.ImageID, req, job); err != nil {
		return fmt.Errorf("%w: %w", ErrUnrecorded, err)
	}
	return nil
}

// SourceImage is the image step 2 selected, which a video is generated from.
type SourceImage struct {
	ImageID string `db:"image_id"`
	Data    []byte `db:"data"`
}

// SelectedImage returns the image the project selected in step 2, or
// ErrNotFound when it selected none.
func (s Store) SelectedImage(ctx context.Context, projectID string) (SourceImage, error) {
	var img SourceImage
	err := s.db.GetContext(ctx, &img,
		`SELECT i.image_id, i.data FROM selected_images s JOIN images i ON i.image_id = s.image_id
		WHERE s.project_id = ?`, projectID)
	return img, s.found(ctx, "load the selected image", err)
}

// add records the request with id for the project's image imageID, which
// Runpod accepted as job.
func (s Store) add(ctx context.Context, projectID, id, imageID string, req Request, job runpod.Job) error {
	return s.logged(ctx, "store video request", s.inTx(ctx, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO video_jobs (video_job_id, project_id, image_id, model) VALUES (?, ?, ?, ?)",
			id, projectID, imageID, Model.Slug); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO wan25_jobs (video_job_id, prompt, negative_prompt, resolution, duration, seed, runpod_job_id, response)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, req.Prompt, req.NegativePrompt, req.Resolution, req.Duration, req.Seed, job.ID, string(job.Raw)); err != nil {
			return err
		}
		return touch(ctx, tx, projectID)
	}))
}

// newID returns the id of a request about to be sent; the image is uploaded
// for Runpod under it before the row exists.
func newID() string {
	return uuid.NewV7().String()
}
