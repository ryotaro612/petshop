package studio

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

// Video is a listed request with its outcome, without the video's bytes. A
// request is running until it has a video or a failure.
type Video struct {
	Request
	VideoID string `db:"video_job_id"`
	// ImageID is the image the video is generated from.
	ImageID string `db:"image_id"`
	// RunpodStatus is the status in Runpod's latest answer.
	RunpodStatus string `db:"runpod_status"`
	Done         bool   `db:"done"`
	// Failure is why the job ended without a video, empty otherwise.
	Failure      string `db:"failure"`
	CostMicroUSD int64  `db:"cost_micro_usd"`
}

// Running reports whether the video's job has not finished yet.
func (v Video) Running() bool {
	return !v.Done && v.Failure == ""
}

// Listing is a project's videos and which one is selected.
type Listing struct {
	// Videos are newest first.
	Videos []Video
	// Selected is the selected video's id, empty when none is selected.
	Selected string
}

// videoColumns read a WAN 2.5 request with its outcome. The status and the
// cost come from Runpod's latest answer; the cost, which Runpod reports in
// USD with the video, is read in micro-dollars and is zero until then. A
// total must add these integers, not the USD values, so it does not round.
// A failed request's reason is Runpod's answer when it ended the job, and
// otherwise that Runpod forgot the job, since that is the only other way a
// request fails.
const videoColumns = `j.video_job_id, j.image_id, w.prompt, w.negative_prompt, w.resolution, w.duration, w.seed,
	COALESCE(json_extract(w.response, '$.status'), '') AS runpod_status,
	v.video_id IS NOT NULL AS done,
	CASE
		WHEN f.succeeded IS NOT 0 THEN ''
		WHEN json_extract(w.response, '$.status') IN ('FAILED', 'CANCELLED', 'TIMED_OUT')
			THEN COALESCE(NULLIF(json_extract(w.response, '$.error'), ''), 'Runpod ended the job as ' || json_extract(w.response, '$.status') || '.')
		ELSE '` + forgotten + `'
	END AS failure,
	CAST(ROUND(COALESCE(json_extract(w.response, '$.output.cost'), 0) * 1000000) AS INTEGER) AS cost_micro_usd
	FROM video_jobs j
	JOIN wan25_jobs w ON w.video_job_id = j.video_job_id
	LEFT JOIN videos v ON v.video_id = j.video_job_id
	LEFT JOIN finished_video_jobs f ON f.video_job_id = j.video_job_id`

// List returns the project's videos and the selection.
func (s Store) List(ctx context.Context, projectID string) (Listing, error) {
	var g Listing
	err := s.db.SelectContext(ctx, &g.Videos, "SELECT "+videoColumns+`
		WHERE j.project_id = ? ORDER BY j.created_at DESC, j.video_job_id DESC`, projectID)
	if err != nil {
		return Listing{}, s.logged(ctx, "list videos", err)
	}
	err = s.db.GetContext(ctx, &g.Selected,
		"SELECT video_id FROM selected_videos WHERE project_id = ?", projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return g, nil
	}
	return g, s.logged(ctx, "load the selected video", err)
}

// Get returns the project's video with id, or ErrNotFound.
func (s Store) Get(ctx context.Context, projectID, id string) (Video, error) {
	var v Video
	err := s.db.GetContext(ctx, &v, "SELECT "+videoColumns+`
		WHERE j.project_id = ? AND j.video_job_id = ?`, projectID, id)
	return v, s.found(ctx, "load video", err)
}

// forgotten is why a request failed whose job Runpod no longer keeps.
const forgotten = "Runpod no longer has this job''s result: it keeps a finished job for 30 minutes, and the app was not running to collect it."

// Data returns the bytes of the video with id, or ErrNotFound.
func (s Store) Data(ctx context.Context, id string) ([]byte, error) {
	var data []byte
	err := s.db.GetContext(ctx, &data, "SELECT data FROM videos WHERE video_id = ?", id)
	return data, s.found(ctx, "load video", err)
}

// Choose selects the project's video with id as the input of step 4; the
// keys reject a video of another project and one that has not come back. It
// returns ErrNotFound, changing nothing, when the project has no video with
// id.
func (s Store) Choose(ctx context.Context, projectID, id string) error {
	err := s.inTx(ctx, func(tx *sqlx.Tx) error {
		var ok bool
		if err := tx.GetContext(ctx, &ok,
			`SELECT EXISTS (SELECT 1 FROM videos v JOIN video_jobs j ON j.video_job_id = v.video_id
			WHERE v.video_id = ? AND j.project_id = ?)`, id, projectID); err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO selected_videos (project_id, video_id) VALUES (?, ?)
			ON CONFLICT (project_id) DO UPDATE SET video_id = excluded.video_id`, projectID, id); err != nil {
			return err
		}
		return touch(ctx, tx, projectID)
	})
	if errors.Is(err, ErrNotFound) {
		return err
	}
	return s.logged(ctx, "select video", err)
}

// Delete removes the project's request with id; the foreign keys delete its
// parameters and video, and with it the selection when it was this video.
func (s Store) Delete(ctx context.Context, projectID, id string) error {
	_, err := s.db.ExecContext(ctx,
		"DELETE FROM video_jobs WHERE video_job_id = ? AND project_id = ?", id, projectID)
	return s.logged(ctx, "delete video", err)
}
