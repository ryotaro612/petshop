package reel

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestLayout(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// The character moves right over five frames; the last frame is empty.
	f.frames(t, image.Rect(1, 2, 2, 3), image.Rect(2, 2, 3, 3), image.Rect(3, 2, 4, 3), image.Rect(4, 2, 5, 3), image.Rectangle{})
	tests := []struct {
		name        string
		first, last int
		crop        image.Rectangle
		columns     int
		rows        int
	}{
		// The margin of 4 reaches the frame's edges on every side but the right.
		{name: "one frame", first: 0, last: 0, crop: image.Rect(0, 0, 6, 6), columns: 1, rows: 1},
		{name: "four frames hold the character everywhere it goes", first: 0, last: 3, crop: image.Rect(0, 0, 8, 6), columns: 2, rows: 2},
		{name: "an empty frame does not widen the cell", first: 3, last: 4, crop: image.Rect(0, 0, 8, 6), columns: 2, rows: 1},
		{name: "five frames need a third column", first: 0, last: 4, crop: image.Rect(0, 0, 8, 6), columns: 3, rows: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := f.store.Layout(t.Context(), videoID, tt.first, tt.last, false)

			if err != nil {
				t.Fatalf("Layout(%d, %d) = %v, want no error", tt.first, tt.last, err)
			}
			if got.Crop != tt.crop || got.Columns != tt.columns || got.Rows != tt.rows || got.Count() != tt.last-tt.first+1 {
				t.Errorf("Layout(%d, %d) = crop %v in %d columns x %d rows of %d frames; want crop %v in %d x %d",
					tt.first, tt.last, got.Crop, got.Columns, got.Rows, got.Count(), tt.crop, tt.columns, tt.rows)
			}
		})
	}
}

func TestLayoutOutOfRange(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.frames(t, image.Rect(1, 2, 2, 3), image.Rect(2, 2, 3, 3))
	tests := []struct {
		name        string
		first, last int
	}{
		{name: "past the last frame", first: 0, last: 2},
		{name: "before the first frame", first: -1, last: 1},
		{name: "last before first", first: 1, last: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := f.store.Layout(t.Context(), videoID, tt.first, tt.last, false)

			if !errors.Is(err, ErrRange) {
				t.Errorf("Layout(%d, %d) = %v, want ErrRange", tt.first, tt.last, err)
			}
		})
	}
}

func TestSheet(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// Frames 1 and 2 of three: the character sits at x 6 then 7, so the cell
	// is columns 2 to 8 of the frame, and the sheet has one cell per frame.
	f.frames(t, image.Rect(0, 0, 1, 1), image.Rect(6, 2, 7, 3), image.Rect(7, 2, 8, 3))

	data, err := f.store.Sheet(t.Context(), videoID, 1, 2, false)

	if err != nil {
		t.Fatalf("Sheet(1, 2) = %v, want no error", err)
	}
	sheet, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Sheet(1, 2) is not a PNG: %v", err)
	}
	if got := sheet.Bounds().Size(); got != image.Pt(12, 6) {
		t.Fatalf("Sheet(1, 2) is %v, want two 6x6 cells side by side, 12x6", got)
	}
	red := color.NRGBA{255, 0, 0, 255}
	// In its cell, each frame's character is 2 columns left of where it was.
	for _, at := range []image.Point{{4, 2}, {6 + 5, 2}} {
		if got := color.NRGBAModel.Convert(sheet.At(at.X, at.Y)); got != red {
			t.Errorf("Sheet(1, 2) pixel %v = %v, want the character's red", at, got)
		}
	}
	if got := color.NRGBAModel.Convert(sheet.At(5, 2)).(color.NRGBA); got.A != 0 {
		t.Errorf("Sheet(1, 2) pixel (5, 2) = %v, want transparent", got)
	}
}

func TestLayoutPingPong(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.frames(t, image.Rect(1, 2, 2, 3), image.Rect(2, 2, 3, 3), image.Rect(3, 2, 4, 3), image.Rect(4, 2, 5, 3))
	tests := []struct {
		name        string
		first, last int
		count       int
		columns     int
		rows        int
	}{
		{name: "one frame is shown once", first: 0, last: 0, count: 1, columns: 1, rows: 1},
		{name: "two frames have nothing between them to play backward", first: 0, last: 1, count: 2, columns: 2, rows: 1},
		{name: "four frames add the two between the ends", first: 0, last: 3, count: 6, columns: 3, rows: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := f.store.Layout(t.Context(), videoID, tt.first, tt.last, true)

			if err != nil {
				t.Fatalf("Layout(%d, %d, ping-pong) = %v, want no error", tt.first, tt.last, err)
			}
			if got.Count() != tt.count || got.Columns != tt.columns || got.Rows != tt.rows {
				t.Errorf("Layout(%d, %d, ping-pong) = %d cells in %d columns x %d rows; want %d in %d x %d",
					tt.first, tt.last, got.Count(), got.Columns, got.Rows, tt.count, tt.columns, tt.rows)
			}
		})
	}
}

func TestSheetPingPong(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// The character moves right: x 1, 2, 3. The cell is the whole 8x6 frame,
	// and the cells are frames 0, 1, 2 and then 1 again, in a 2x2 grid.
	f.frames(t, image.Rect(1, 2, 2, 3), image.Rect(2, 2, 3, 3), image.Rect(3, 2, 4, 3))

	data, err := f.store.Sheet(t.Context(), videoID, 0, 2, true)

	if err != nil {
		t.Fatalf("Sheet(0, 2, ping-pong) = %v, want no error", err)
	}
	sheet, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Sheet(0, 2, ping-pong) is not a PNG: %v", err)
	}
	if got := sheet.Bounds().Size(); got != image.Pt(16, 12) {
		t.Fatalf("Sheet(0, 2, ping-pong) is %v, want four 8x6 cells in a 2x2 grid, 16x12", got)
	}
	red := color.NRGBA{255, 0, 0, 255}
	// The character of frames 0, 1, 2 and 1, each in its cell.
	for _, at := range []image.Point{{1, 2}, {8 + 2, 2}, {3, 6 + 2}, {8 + 2, 6 + 2}} {
		if got := color.NRGBAModel.Convert(sheet.At(at.X, at.Y)); got != red {
			t.Errorf("Sheet(0, 2, ping-pong) pixel %v = %v, want the character's red", at, got)
		}
	}
}
