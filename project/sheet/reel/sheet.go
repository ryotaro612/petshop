package reel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
)

// margin is added around the character in a cell, so soft edges are not
// clipped (S4.6).
const margin = 4

// ErrRange means a range of frames is not within the video's frames.
var ErrRange = errors.New("frame range out of bounds")

// Layout is how a range of a video's frames is laid out as a sprite sheet.
type Layout struct {
	// First and Last are the range's frame indexes, from 0, both included.
	First, Last int
	// Crop is the part of every frame that a cell shows: the smallest
	// rectangle that holds the character in every frame of the range, plus
	// the margin, within the frame.
	Crop image.Rectangle
	// Columns and Rows are the grid, as close to square as possible.
	Columns, Rows int
	// Frame is the size of the video's frames.
	Frame image.Point
}

// Count is the number of frames in the range.
func (l Layout) Count() int { return l.Last - l.First + 1 }

// Cell is the size of one cell.
func (l Layout) Cell() image.Point { return l.Crop.Size() }

// Size is the size of the whole sheet.
func (l Layout) Size() image.Point {
	return image.Pt(l.Columns*l.Crop.Dx(), l.Rows*l.Crop.Dy())
}

// Layout returns how the video's frames from first to last are laid out, or
// ErrRange when the video's frames do not cover that range. It reads the
// boxes measured when the frames were stored, so it decodes nothing.
func (s Store) Layout(ctx context.Context, videoID string, first, last int) (Layout, error) {
	var got struct {
		Count  int `db:"frames"`
		Left   int `db:"box_left"`
		Top    int `db:"box_top"`
		Right  int `db:"box_right"`
		Bottom int `db:"box_bottom"`
		Width  int `db:"width"`
		Height int `db:"height"`
	}
	// An empty frame's box is all zeros, which must not pull the union to
	// the corner.
	err := s.db.GetContext(ctx, &got, `SELECT count(*) AS frames,
		COALESCE(min(CASE WHEN v.box_right > v.box_left THEN v.box_left END), 0) AS box_left,
		COALESCE(min(CASE WHEN v.box_bottom > v.box_top THEN v.box_top END), 0) AS box_top,
		COALESCE(max(v.box_right), 0) AS box_right, COALESCE(max(v.box_bottom), 0) AS box_bottom,
		COALESCE(max(f.width), 0) AS width, COALESCE(max(f.height), 0) AS height
		FROM video_frames v JOIN frame_sets f ON f.video_id = v.video_id
		WHERE v.video_id = ? AND v.frame_index BETWEEN ? AND ?`, videoID, first, last)
	if err != nil {
		return Layout{}, s.logged(ctx, "measure sheet", err)
	}
	if first < 0 || last < first || got.Count != last-first+1 {
		return Layout{}, ErrRange
	}
	frame := image.Rect(0, 0, got.Width, got.Height)
	crop := image.Rect(got.Left, got.Top, got.Right, got.Bottom).Inset(-margin).Intersect(frame)
	if crop.Empty() {
		// Nothing but transparent frames: keep whole frames.
		crop = frame
	}
	count := last - first + 1
	columns := int(math.Ceil(math.Sqrt(float64(count))))
	return Layout{First: first, Last: last, Crop: crop, Columns: columns, Rows: (count + columns - 1) / columns, Frame: frame.Size()}, nil
}

// Sheet returns the sprite sheet of the video's frames from first to last
// as a PNG: the frames cropped to one cell size, left to right and top to
// bottom (S4.7). It returns ErrRange when the frames do not cover the range.
func (s Store) Sheet(ctx context.Context, videoID string, first, last int) ([]byte, error) {
	layout, err := s.Layout(ctx, videoID, first, last)
	if err != nil {
		return nil, err
	}
	sheet := image.NewNRGBA(image.Rectangle{Max: layout.Size()})
	cell := layout.Cell()
	for i := first; i <= last; i++ {
		data, err := s.Frame(ctx, videoID, i)
		if err != nil {
			return nil, err
		}
		frame, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, s.logged(ctx, "decode frame", fmt.Errorf("frame %d: %w", i, err))
		}
		at := image.Pt((i-first)%layout.Columns*cell.X, (i-first)/layout.Columns*cell.Y)
		draw.Draw(sheet, image.Rectangle{Min: at, Max: at.Add(cell)}, frame, layout.Crop.Min, draw.Src)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		return nil, s.logged(ctx, "encode sheet", err)
	}
	return buf.Bytes(), nil
}
