package reel

import (
	"context"
	"image"
)

// Progress is how far a video's frames are cut out.
type Progress struct {
	// Requested reports whether step 4 was opened with the video selected.
	Requested bool `db:"requested"`
	// FrameCount is how many frames the video has, 0 until ffmpeg has taken
	// them out.
	FrameCount int `db:"frame_count"`
	// CutOut is how many frames are cut out and stored.
	CutOut int `db:"cut_out"`
	// FramesPerSecond is the video's own frame rate, which the preview plays
	// at; Width and Height are its frames' size. All are 0 until FrameCount
	// is known.
	FramesPerSecond float64 `db:"frames_per_second"`
	Width           int     `db:"width"`
	Height          int     `db:"height"`
	// Failed reports whether the extraction stopped because ffmpeg or rembg
	// failed; the app's log says which.
	Failed bool `db:"failed"`
}

// Done reports whether every frame is cut out.
func (p Progress) Done() bool {
	return p.FrameCount > 0 && p.CutOut == p.FrameCount
}

// SelectedVideo returns the id of the video the project selected in step 3,
// or ErrNotFound when it selected none.
func (s Store) SelectedVideo(ctx context.Context, projectID string) (string, error) {
	var id string
	err := s.db.GetContext(ctx, &id, "SELECT video_id FROM selected_videos WHERE project_id = ?", projectID)
	return id, s.found(ctx, "load the selected video", err)
}

// Request asks for the video's frames to be cut out; the Extractor does it
// in the background. Asking again changes nothing.
func (s Store) Request(ctx context.Context, videoID string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO frame_extractions (video_id) VALUES (?) ON CONFLICT DO NOTHING", videoID)
	return s.logged(ctx, "request frames", err)
}

// Retry clears the video's failure, so the Extractor tries again; the frames
// already cut out are kept.
func (s Store) Retry(ctx context.Context, videoID string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM failed_frame_extractions WHERE video_id = ?", videoID)
	return s.logged(ctx, "retry frames", err)
}

// Progress returns how far the video's frames are cut out.
func (s Store) Progress(ctx context.Context, videoID string) (Progress, error) {
	var p Progress
	err := s.db.GetContext(ctx, &p, `SELECT
		EXISTS (SELECT 1 FROM frame_extractions e WHERE e.video_id = $1) AS requested,
		COALESCE((SELECT frame_count FROM frame_sets f WHERE f.video_id = $1), 0) AS frame_count,
		COALESCE((SELECT frames_per_second FROM frame_sets f WHERE f.video_id = $1), 0) AS frames_per_second,
		COALESCE((SELECT width FROM frame_sets f WHERE f.video_id = $1), 0) AS width,
		COALESCE((SELECT height FROM frame_sets f WHERE f.video_id = $1), 0) AS height,
		(SELECT count(*) FROM video_frames v WHERE v.video_id = $1) AS cut_out,
		EXISTS (SELECT 1 FROM failed_frame_extractions x WHERE x.video_id = $1) AS failed`, videoID)
	return p, s.logged(ctx, "load frame progress", err)
}

// Frame returns the PNG of the video's cut-out frame at index, from 0, or
// ErrNotFound.
func (s Store) Frame(ctx context.Context, videoID string, index int) ([]byte, error) {
	var data []byte
	err := s.db.GetContext(ctx, &data, "SELECT data FROM video_frames WHERE video_id = ? AND frame_index = ?", videoID, index)
	return data, s.found(ctx, "load frame", err)
}

// pending returns the videos whose requested extraction is neither done nor
// failed, oldest request first, so the Extractor resumes them after a
// restart.
func (s Store) pending(ctx context.Context) ([]string, error) {
	var ids []string
	err := s.db.SelectContext(ctx, &ids, `SELECT e.video_id FROM frame_extractions e
		LEFT JOIN frame_sets f ON f.video_id = e.video_id
		WHERE NOT EXISTS (SELECT 1 FROM failed_frame_extractions x WHERE x.video_id = e.video_id)
		AND (f.video_id IS NULL OR (SELECT count(*) FROM video_frames v WHERE v.video_id = e.video_id) < f.frame_count)
		ORDER BY e.created_at, e.video_id`)
	return ids, s.logged(ctx, "list pending frame extractions", err)
}

// video returns the bytes of the video with id.
func (s Store) video(ctx context.Context, id string) ([]byte, error) {
	var data []byte
	err := s.db.GetContext(ctx, &data, "SELECT data FROM videos WHERE video_id = ?", id)
	return data, s.found(ctx, "load video", err)
}

// describe records what ffmpeg found in the video; an extraction that resumes
// keeps what the first attempt recorded.
func (s Store) describe(ctx context.Context, videoID string, count int, fps float64, size image.Point) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO frame_sets (video_id, frame_count, frames_per_second, width, height) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING`, videoID, count, fps, size.X, size.Y)
	return s.logged(ctx, "store frame set", err)
}

// stored returns the indexes of the video's frames that are already cut
// out, so a resumed extraction skips them.
func (s Store) stored(ctx context.Context, videoID string) (map[int]bool, error) {
	var indexes []int
	if err := s.db.SelectContext(ctx, &indexes, "SELECT frame_index FROM video_frames WHERE video_id = ?", videoID); err != nil {
		return nil, s.logged(ctx, "list stored frames", err)
	}
	done := make(map[int]bool, len(indexes))
	for _, i := range indexes {
		done[i] = true
	}
	return done, nil
}

// add stores the video's cut-out frame at index, with box, the smallest
// rectangle that holds the character.
func (s Store) add(ctx context.Context, videoID string, index int, data []byte, box image.Rectangle) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO video_frames (video_id, frame_index, data, box_left, box_top, box_right, box_bottom)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		videoID, index, data, box.Min.X, box.Min.Y, box.Max.X, box.Max.Y)
	return s.logged(ctx, "store frame", err)
}

// fail records that the video's extraction stopped.
func (s Store) fail(ctx context.Context, videoID string) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO failed_frame_extractions (video_id) VALUES (?) ON CONFLICT DO NOTHING", videoID)
	return s.logged(ctx, "store frame failure", err)
}
