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
	// PingPong puts the range in the sheet forward and then backward, so a
	// player that only plays a sheet's cells in order shows a loop without
	// a jump. The two end frames are not repeated.
	PingPong bool
	// Crop is the part of every frame that a cell shows: the smallest
	// rectangle that holds the character in every frame of the range, plus
	// the margin, within the frame.
	Crop image.Rectangle
	// Columns and Rows are the grid, as close to square as possible.
	Columns, Rows int
	// Frame is the size of the video's frames.
	Frame image.Point
}

// Count is the number of cells: the range's frames, and the frames between
// its ends once more when it is a ping-pong loop.
func (l Layout) Count() int { return len(l.frames()) }

// frames are the frame indexes of the cells, in order.
func (l Layout) frames() []int {
	var frames []int
	for i := l.First; i <= l.Last; i++ {
		frames = append(frames, i)
	}
	if l.PingPong {
		for i := l.Last - 1; i > l.First; i-- {
			frames = append(frames, i)
		}
	}
	return frames
}

// Cell is the size of one cell.
func (l Layout) Cell() image.Point { return l.Crop.Size() }

// Size is the size of the whole sheet.
func (l Layout) Size() image.Point {
	return image.Pt(l.Columns*l.Crop.Dx(), l.Rows*l.Crop.Dy())
}

// Layout returns how the video's frames from first to last are laid out,
// forward and then backward when ping-pong, or ErrRange when the video's
// frames do not cover that range. It reads the boxes measured when the
// frames were stored, so it decodes nothing.
func (s Store) Layout(ctx context.Context, videoID string, first, last int, pingPong bool) (Layout, error) {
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
	layout := Layout{First: first, Last: last, PingPong: pingPong, Crop: crop, Frame: frame.Size()}
	count := layout.Count()
	layout.Columns = int(math.Ceil(math.Sqrt(float64(count))))
	layout.Rows = (count + layout.Columns - 1) / layout.Columns
	return layout, nil
}

// Sheet returns the sprite sheet of the video's frames from first to last
// as a PNG: the frames cropped to one cell size, left to right and top to
// bottom, forward and then backward when ping-pong (S4.7). It returns
// ErrRange when the frames do not cover the range.
func (s Store) Sheet(ctx context.Context, videoID string, first, last int, pingPong bool) ([]byte, error) {
	layout, err := s.Layout(ctx, videoID, first, last, pingPong)
	if err != nil {
		return nil, err
	}
	sheet := image.NewNRGBA(image.Rectangle{Max: layout.Size()})
	cell := layout.Cell()
	// A ping-pong range shows a frame twice; it is decoded once.
	decoded := map[int]image.Image{}
	for n, i := range layout.frames() {
		frame, ok := decoded[i]
		if !ok {
			data, err := s.Frame(ctx, videoID, i)
			if err != nil {
				return nil, err
			}
			if frame, err = png.Decode(bytes.NewReader(data)); err != nil {
				return nil, s.logged(ctx, "decode frame", fmt.Errorf("frame %d: %w", i, err))
			}
			decoded[i] = frame
		}
		at := image.Pt(n%layout.Columns*cell.X, n/layout.Columns*cell.Y)
		draw.Draw(sheet, image.Rectangle{Min: at, Max: at.Add(cell)}, frame, layout.Crop.Min, draw.Src)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, sheet); err != nil {
		return nil, s.logged(ctx, "encode sheet", err)
	}
	return buf.Bytes(), nil
}
