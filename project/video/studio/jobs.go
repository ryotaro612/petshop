package studio

import (
	"context"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/runpod"
)

// job is a request whose Runpod job has not finished.
type job struct {
	VideoID string `db:"video_job_id"`
	Model   string `db:"model"`
	JobID   string `db:"runpod_job_id"`
}

// running returns every project's requests whose jobs have not finished,
// oldest first, so the worker resumes them after a restart (S3.7).
func (s Store) running(ctx context.Context) ([]job, error) {
	var jobs []job
	err := s.db.SelectContext(ctx, &jobs,
		`SELECT j.video_job_id, j.model, w.runpod_job_id
		FROM video_jobs j JOIN wan25_jobs w ON w.video_job_id = j.video_job_id
		WHERE NOT EXISTS (SELECT 1 FROM finished_video_jobs f WHERE f.video_job_id = j.video_job_id)
		ORDER BY j.video_job_id`)
	return jobs, s.logged(ctx, "list running videos", err)
}

// answered keeps Runpod's latest answer about the request's job.
func (s Store) answered(ctx context.Context, id string, job runpod.Job) error {
	_, err := s.db.ExecContext(ctx, "UPDATE wan25_jobs SET response = ? WHERE video_job_id = ?", string(job.Raw), id)
	return s.logged(ctx, "store Runpod's answer", err)
}

// complete keeps Runpod's final answer, which says what it billed, and the
// video it generated.
func (s Store) complete(ctx context.Context, id string, job runpod.Job, data []byte) error {
	return s.logged(ctx, "store video", s.inTx(ctx, func(tx *sqlx.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"UPDATE wan25_jobs SET response = ? WHERE video_job_id = ?", string(job.Raw), id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO finished_video_jobs (video_job_id, succeeded) VALUES (?, 1)", id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO videos (video_id, data) VALUES (?, ?)", id, data)
		return err
	}))
}

// fail records that the request's job ended without a video, with Runpod's
// answer, which says why, when it sent one.
func (s Store) fail(ctx context.Context, id string, job runpod.Job) error {
	return s.logged(ctx, "store video failure", s.inTx(ctx, func(tx *sqlx.Tx) error {
		if len(job.Raw) > 0 {
			if _, err := tx.ExecContext(ctx, "UPDATE wan25_jobs SET response = ? WHERE video_job_id = ?", string(job.Raw), id); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO finished_video_jobs (video_job_id, succeeded) VALUES (?, 0)", id)
		return err
	}))
}
