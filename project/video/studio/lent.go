package studio

import (
	"context"
	"fmt"
	"time"
)

// LendTTL is how long Runpod may download a lent image; a queued job can
// wait a while before it starts.
const LendTTL = time.Hour

// Lender stores an image where Runpod can download it and returns a
// time-limited URL to it (S3.5), and removes it once Runpod has read it;
// r2.Bucket is the app's, and tests pass a fake.
type Lender interface {
	Lend(ctx context.Context, key, contentType string, data []byte, ttl time.Duration) (string, error)
	// Remove deletes the file under key; a missing key is not an error.
	Remove(ctx context.Context, key string) error
}

// lending records that key is about to be put in the bucket for the request
// with id, before it is put, so a file is never left there untracked.
func (s Store) lending(ctx context.Context, key, id string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO r2_objects (object_key, video_job_id) VALUES (?, ?)", key, id)
	return s.logged(ctx, "record lent image", err)
}

// readKeys returns the keys of the lent files Runpod no longer needs: those
// whose job has left the queue, so Runpod has downloaded the image, or has
// failed, and those whose request was never stored, once their URL has
// expired.
func (s Store) readKeys(ctx context.Context) ([]string, error) {
	var keys []string
	err := s.db.SelectContext(ctx, &keys,
		`SELECT o.object_key FROM r2_objects o
		LEFT JOIN wan25_jobs w ON w.video_job_id = o.video_job_id
		WHERE (w.video_job_id IS NOT NULL AND COALESCE(json_extract(w.response, '$.status'), '') <> 'IN_QUEUE')
		OR EXISTS (SELECT 1 FROM finished_video_jobs f WHERE f.video_job_id = o.video_job_id)
		OR (w.video_job_id IS NULL AND o.created_at <= datetime('now', ?))
		ORDER BY o.object_key`, fmt.Sprintf("-%d seconds", int(LendTTL.Seconds())))
	return keys, s.logged(ctx, "list lent images", err)
}

// removed forgets the lent file under key, once the bucket no longer has it.
func (s Store) removed(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM r2_objects WHERE object_key = ?", key)
	return s.logged(ctx, "forget lent image", err)
}
