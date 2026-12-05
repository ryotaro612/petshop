// Package retouch applies step 2's optional edits to an uploaded image:
// removing its background with rembg and filling the transparent area with
// a chroma key color.
package retouch

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // registers JPEG for image.Decode
	"image/png"

	_ "golang.org/x/image/webp" // registers WebP for image.Decode
)

// Edits are step 2's optional changes to an upload before it is saved.
type Edits struct {
	// Transparent removes the background with rembg.
	Transparent bool
	// Fill paints the transparent area with a key color, so the video model
	// gets an opaque image whose background can be removed exactly later.
	Fill bool
}

// keyCandidates are the flat colors the fill chooses from; each is a common
// chroma key, far from skin and most hair.
var keyCandidates = []color.NRGBA{
	{0, 255, 0, 255}, {255, 0, 255, 255}, {0, 0, 255, 255},
	{0, 255, 255, 255}, {255, 255, 0, 255}, {255, 0, 0, 255},
}

// BackgroundRemover makes an image's background transparent. Rembg is the
// app's; tests pass a fake, so they run without the rembg command.
type BackgroundRemover interface {
	// RemoveBackground returns data as a PNG with the background transparent.
	RemoveBackground(ctx context.Context, data []byte) ([]byte, error)
}

// Editor applies Edits.
type Editor struct {
	// Remover removes the background for Edits.Transparent.
	Remover BackgroundRemover
}

// NewEditor returns an Editor that removes backgrounds with the rembg
// command at rembgPath.
func NewEditor(rembgPath string) Editor {
	return Editor{Remover: NewRembg(rembgPath)}
}

// KeyColor is the flat color the fill paints. Every candidate is opaque, so
// the zero value, transparent black, means that no fill ran.
type KeyColor color.NRGBA

// Hex writes k as "#RRGGBB", or "" for the zero value.
func (k KeyColor) Hex() string {
	if k == (KeyColor{}) {
		return ""
	}
	return fmt.Sprintf("#%02X%02X%02X", k.R, k.G, k.B)
}

// Result is an image after Apply.
type Result struct {
	// Data is the edited image.
	Data []byte
	// Key is the color the fill painted, the zero value when it did not run.
	Key KeyColor
}

// Apply returns data with the edits e applied. Without edits it returns data
// unchanged, in its own format.
func (ed Editor) Apply(ctx context.Context, data []byte, e Edits) (Result, error) {
	if e.Transparent {
		out, err := ed.Remover.RemoveBackground(ctx, data)
		if err != nil {
			return Result{}, err
		}
		data = out
	}
	if !e.Fill {
		return Result{Data: data}, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Result{}, fmt.Errorf("decode: %w", err)
	}
	rgba := image.NewNRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	key := keyColor(rgba)
	fill(rgba, key)
	var buf bytes.Buffer
	if err := png.Encode(&buf, rgba); err != nil {
		return Result{}, fmt.Errorf("encode: %w", err)
	}
	return Result{Data: buf.Bytes(), Key: KeyColor(key)}, nil
}

// keyColor returns the candidate farthest from every color in the
// character, its mostly opaque pixels.
func keyColor(img *image.NRGBA) color.NRGBA {
	best, bestDistance := keyCandidates[0], -1
	for _, c := range keyCandidates {
		nearest := 3 * 255 * 255
		for i := 0; i+3 < len(img.Pix); i += 4 {
			if img.Pix[i+3] < 128 {
				continue
			}
			dr, dg, db := int(img.Pix[i])-int(c.R), int(img.Pix[i+1])-int(c.G), int(img.Pix[i+2])-int(c.B)
			nearest = min(nearest, dr*dr+dg*dg+db*db)
		}
		if nearest > bestDistance {
			best, bestDistance = c, nearest
		}
	}
	return best
}

// fill composites img over key, so every pixel becomes opaque and the
// semi-transparent edges blend into the key color.
func fill(img *image.NRGBA, key color.NRGBA) {
	for i := 0; i+3 < len(img.Pix); i += 4 {
		a := int(img.Pix[i+3])
		img.Pix[i] = uint8((int(img.Pix[i])*a + int(key.R)*(255-a)) / 255)
		img.Pix[i+1] = uint8((int(img.Pix[i+1])*a + int(key.G)*(255-a)) / 255)
		img.Pix[i+2] = uint8((int(img.Pix[i+2])*a + int(key.B)*(255-a)) / 255)
		img.Pix[i+3] = 255
	}
}
