package reel

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Progress is how far a video's frames are cut out.
type Progress struct {
	// Requested reports whether step 4 was opened with the video selected.
	Requested bool `db:"requested"`
	// FrameCount is how many frames the video has, 0 until they are cut out.
	FrameCount int `db:"frame_count"`
	// FramesPerSecond is the video's own frame rate, which the preview plays
	// at; Width and Height are its frames' size. All are 0 until the frames
	// are cut out.
	FramesPerSecond float64 `db:"frames_per_second"`
	Width           int     `db:"width"`
	Height          int     `db:"height"`
	// Failed reports whether the extraction stopped, because ffmpeg failed
	// or the video has no chroma key background; the app's log says which.
	Failed bool `db:"failed"`
	// Version changes whenever the frames are made again: it is when ffmpeg
	// wrote them, in Unix seconds, 0 until they are cut out. A frame's URL
	// carries it, so a browser does not show a frame it kept from an
	// earlier extraction.
	Version int64 `db:"-"`
}

// Done reports whether the frames are cut out.
func (p Progress) Done() bool {
	return p.FrameCount > 0
}

// SelectedVideo returns the id of the video the project selected in step 3,
// or ErrNotFound when it selected none.
func (s Store) SelectedVideo(ctx context.Context, projectID string) (string, error) {
	var id string
	err := s.db.GetContext(ctx, &id, "SELECT video_id FROM selected_videos WHERE project_id = ?", projectID)
	return id, s.found(ctx, "load the selected video", err)
}

// Request asks for the video's frames to be cut out; the Extractor does it
// in the background. Asking again changes nothing while the frames' files
// are in the cache; once any of them is gone, it forgets the frames, so the
// Extractor makes them again.
func (s Store) Request(ctx context.Context, videoID string) error {
	if _, err := s.db.ExecContext(ctx, "INSERT INTO frame_extractions (video_id) VALUES (?) ON CONFLICT DO NOTHING", videoID); err != nil {
		return s.logged(ctx, "request frames", err)
	}
	var count int
	if err := s.db.GetContext(ctx, &count, "SELECT count(*) FROM video_frames WHERE video_id = ?", videoID); err != nil {
		return s.logged(ctx, "count frames", err)
	}
	if names, _ := pngs(filepath.Join(s.dir, videoID)); len(names) == count {
		return nil
	}
	// Deleting the set deletes its frames' boxes with it.
	_, err := s.db.ExecContext(ctx, "DELETE FROM frame_sets WHERE video_id = ?", videoID)
	return s.logged(ctx, "forget frames", err)
}

// Retry clears the video's failure, so the Extractor tries again.
func (s Store) Retry(ctx context.Context, videoID string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM failed_frame_extractions WHERE video_id = ?", videoID)
	return s.logged(ctx, "retry frames", err)
}

// Progress returns how far the video's frames are cut out.
func (s Store) Progress(ctx context.Context, videoID string) (Progress, error) {
	var p Progress
	err := s.db.GetContext(ctx, &p, `SELECT
		EXISTS (SELECT 1 FROM frame_extractions e WHERE e.video_id = $1) AS requested,
		(SELECT count(*) FROM video_frames v WHERE v.video_id = $1) AS frame_count,
		COALESCE((SELECT frames_per_second FROM frame_sets f WHERE f.video_id = $1), 0) AS frames_per_second,
		COALESCE((SELECT width FROM frame_sets f WHERE f.video_id = $1), 0) AS width,
		COALESCE((SELECT height FROM frame_sets f WHERE f.video_id = $1), 0) AS height,
		EXISTS (SELECT 1 FROM failed_frame_extractions x WHERE x.video_id = $1) AS failed`, videoID)
	if err != nil {
		return p, s.logged(ctx, "load frame progress", err)
	}
	if info, err := os.Stat(filepath.Join(s.dir, videoID)); err == nil && p.Done() {
		p.Version = info.ModTime().Unix()
	}
	return p, nil
}

// Frame returns the PNG of the video's cut-out frame at index, from 0, or
// ErrNotFound.
func (s Store) Frame(ctx context.Context, videoID string, index int) ([]byte, error) {
	// videoID comes from a URL: opening within the cache folder refuses a
	// name that would lead out of it.
	file, err := os.OpenInRoot(s.dir, filepath.Join(videoID, fmt.Sprintf("%05d.png", index+1)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, s.logged(ctx, "open frame", err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	return data, s.logged(ctx, "read frame", err)
}

// keep moves the folder of a video's cut-out frames into the cache, in
// place of what the cache had for the video.
func (s Store) keep(ctx context.Context, videoID, frames string) error {
	target := filepath.Join(s.dir, videoID)
	if err := os.RemoveAll(target); err != nil {
		return s.logged(ctx, "clear cached frames", err)
	}
	return s.logged(ctx, "cache frames", os.Rename(frames, target))
}

// pending returns the videos whose requested extraction is neither done nor
// failed, oldest request first, so the Extractor resumes them after a
// restart.
func (s Store) pending(ctx context.Context) ([]string, error) {
	var ids []string
	err := s.db.SelectContext(ctx, &ids, `SELECT e.video_id FROM frame_extractions e
		WHERE NOT EXISTS (SELECT 1 FROM failed_frame_extractions x WHERE x.video_id = e.video_id)
		AND NOT EXISTS (SELECT 1 FROM frame_sets f WHERE f.video_id = e.video_id)
		ORDER BY e.created_at, e.video_id`)
	return ids, s.logged(ctx, "list pending frame extractions", err)
}

// video returns the bytes of the video with id.
func (s Store) video(ctx context.Context, id string) ([]byte, error) {
	var data []byte
	err := s.db.GetContext(ctx, &data, "SELECT data FROM videos WHERE video_id = ?", id)
	return data, s.found(ctx, "load video", err)
}

// record stores that the video's frames are cut out and in the cache: the
// frame rate and size ffmpeg found, and each frame's box, the smallest
// rectangle that holds the character, in frame order. One transaction, so
// the frames are either all known or not at all.
func (s Store) record(ctx context.Context, videoID string, fps float64, size image.Point, boxes []image.Rectangle) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return s.logged(ctx, "store frames", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO frame_sets (video_id, frames_per_second, width, height) VALUES (?, ?, ?, ?)",
		videoID, fps, size.X, size.Y); err != nil {
		return s.logged(ctx, "store frame set", err)
	}
	for i, box := range boxes {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO video_frames (video_id, frame_index, box_left, box_top, box_right, box_bottom)
			VALUES (?, ?, ?, ?, ?, ?)`, videoID, i, box.Min.X, box.Min.Y, box.Max.X, box.Max.Y); err != nil {
			return s.logged(ctx, "store frame", err)
		}
	}
	return s.logged(ctx, "store frames", tx.Commit())
}

// fail records that the video's extraction stopped.
func (s Store) fail(ctx context.Context, videoID string) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO failed_frame_extractions (video_id) VALUES (?) ON CONFLICT DO NOTHING", videoID)
	return s.logged(ctx, "store frame failure", err)
}
